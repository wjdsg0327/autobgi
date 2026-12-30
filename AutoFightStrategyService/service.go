package AutoFightStrategyService

import (
	"auto-bgi/bgipath"
	"auto-bgi/characterDevelopment"
	"auto-bgi/combatStrategy"
	"auto-bgi/config"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/models"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// 默认 TXT 文件名保持历史接口兼容。
const generatedStrategyFileName = "ABGI生成策略.txt"

// ErrStrategyVersionConflict 允许 Handler 使用 errors.Is 稳定映射到 HTTP 409。
var ErrStrategyVersionConflict = errors.New("STRATEGY_VERSION_CONFLICT")

// strategySaveMutex 将本进程内的版本检查、备份及替换作为一个不可交错的操作。
var strategySaveMutex sync.Mutex

// generateRequest 保留原有字段，并为 JSON 保存提供可选乐观锁版本。
type generateRequest struct {
	CharacterName   string   `json:"characterName"`
	CharacterNames  []string `json:"characterNames"`
	Content         string   `json:"content"`
	Format          string   `json:"format"`
	FileName        string   `json:"fileName"`
	ExpectedVersion string   `json:"expectedVersion,omitempty"`
}

// StrategyFileItem 是战斗策略工作台统一文件列表中的一项。
type StrategyFileItem struct {
	Path         string `json:"path"`
	Name         string `json:"name"`
	Format       string `json:"format"`
	Size         int64  `json:"size"`
	UpdatedAt    string `json:"updatedAt"`
	HasTxtShadow bool   `json:"hasTxtShadow"`
}

// StrategyFileList 是统一文件列表响应的数据部分。
type StrategyFileList struct {
	Items []StrategyFileItem `json:"items"`
}

// Characters 返回合并 BetterGI 动态角色资产和内置策略数量的角色目录。
func Characters(c *gin.Context) {
	characters := autoFightCharacterCatalog()
	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   characters,
	})
}

// MoongazerPanel 返回望月最新完整角色快照，未配置或暂无角色数据时仍返回可识别的空结果。
func MoongazerPanel(c *gin.Context) {
	var db *sql.DB
	if models.DB != nil {
		db, _ = models.DB.DB()
	}
	data, err := moongazer.LoadCombatPanelSnapshot(c.Request.Context(), db, c.Query("uid"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "data": data})
}

// UniversalJSON 返回覆盖 BetterGI 标准角色表的万能 JSON 战斗策略。
func UniversalJSON(c *gin.Context) {
	strategy := combatStrategy.BuildUniversalJSONCombatStrategy()
	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"strategy":       strategy,
			"characterCount": len(combatStrategy.UniversalCharacterNames()),
			"actionCount":    len(strategy.Actions),
			"cooldowns":      combatStrategy.UniversalCombatCooldowns(),
			"profileStats":   combatStrategy.UniversalCombatProfileStats(),
		},
	})
}

// Candidates 返回指定内置角色的 AutoFight 候选策略。
func Candidates(c *gin.Context) {
	candidates, err := characterDevelopment.DefaultAutoFightCandidates(c.Query("name"))
	if err != nil {
		name := strings.TrimSpace(c.Query("name"))
		if _, exists := findAutoFightCharacter(name); !exists {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
			return
		}
		// 新角色暂时没有专属 TXT 候选时提供最小 E/Q 回退，保证动态目录角色仍可继续编辑。
		candidates = []characterDevelopment.DefaultAutoFightCandidate{{
			Index: 0, Actions: []string{"e", "q"}, Content: characterDevelopment.FormatDefaultAutoFightStrategyLine(name, []string{"e", "q"}),
		}}
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": candidates})
}

// Generated 返回已生成的 ABGI 战斗策略内容，不暴露本地文件地址。
func Generated(c *gin.Context) {
	strategyFormat, err := normalizeStrategyFormat(c.Query("format"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	strategyFileName, err := normalizeStrategyFileName(strategyFormat, c.Query("fileName"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	content, exists, err := readGeneratedStrategyFile(strategyFileName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"exists":   exists,
			"content":  content,
			"format":   strategyFormat,
			"fileName": strategyFileName,
			"version":  strategyContentVersionIfExists([]byte(content), exists),
		},
	})
}

// Generate 根据格式覆盖写入 BetterGI/User/AutoFight 下的 ABGI 生成策略文件。
func Generate(c *gin.Context) {
	var req generateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "请求参数错误: " + err.Error()})
		return
	}

	strategyFormat, err := normalizeStrategyFormat(req.Format)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	names := normalizeGenerateCharacterNames(req.CharacterNames, req.CharacterName)
	strategyFileName := generatedStrategyFileName
	var savedContent string
	if strategyFormat == "json" {
		strategyFileName, err = normalizeStrategyFileName(strategyFormat, req.FileName)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
			return
		}
		if _, savedContent, err = GenerateJSONStrategyFileWithVersion(strategyFileName, req.Content, req.ExpectedVersion); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, ErrStrategyVersionConflict) {
				status = http.StatusConflict
			}
			c.JSON(status, gin.H{"status": "error", "message": err.Error(), "code": strategySaveErrorCode(err)})
			return
		}
	} else if _, savedContent, err = GenerateStrategyFileForCharacters(names, req.Content); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "生成成功",
		"data": gin.H{
			"characterNames": names,
			"format":         strategyFormat,
			"fileName":       strategyFileName,
			"version":        strategyContentVersion([]byte(savedContent)),
		},
	})
}

// Files 递归扫描 BetterGI/User/AutoFight 下的 TXT 与 JSON 策略文件。
func Files(c *gin.Context) {
	items, err := listStrategyFiles()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": StrategyFileList{Items: items}})
}

// File 读取指定策略原始内容，路径校验后不会允许访问 AutoFight 目录之外。
func File(c *gin.Context) {
	path, err := normalizeUnifiedStrategyPath(c.Query("path"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	base, err := unifiedStrategyRoot()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if _, err = strategyPathWithinRoot(base, path); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		status := http.StatusBadRequest
		if os.IsNotExist(err) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"status": "error", "message": "战斗策略文件不存在或不可读取"})
		return
	}
	defer root.Close()
	file, err := root.Open(path)
	if err != nil {
		status := http.StatusBadRequest
		if os.IsNotExist(err) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"status": "error", "message": "战斗策略文件不存在或不可读取"})
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "策略路径不是普通文件"})
		return
	}
	content, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "读取战斗策略文件失败"})
		return
	}
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{"path": path, "format": format, "content": string(content), "version": strategyContentVersion(content)}})
}

// listStrategyFiles 通过物理根目录遍历，跳过链接文件，避免扫描越出 AutoFight。
func listStrategyFiles() ([]StrategyFileItem, error) {
	root, err := unifiedStrategyRoot()
	if err != nil {
		return nil, err
	}
	items := make([]StrategyFileItem, 0)
	if _, statErr := os.Stat(root); os.IsNotExist(statErr) {
		return items, nil
	} else if statErr != nil {
		return nil, fmt.Errorf("访问战斗策略目录失败: %w", statErr)
	}
	known := make(map[string]struct{})
	walkErr := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, statErr := entry.Info()
		if statErr != nil || !info.Mode().IsRegular() {
			return nil
		}
		extension := strings.ToLower(filepath.Ext(path))
		if extension != ".txt" && extension != ".json" {
			return nil
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		relative = filepath.ToSlash(relative)
		name := strings.TrimSuffix(filepath.Base(relative), filepath.Ext(relative))
		items = append(items, StrategyFileItem{Path: relative, Name: name, Format: strings.TrimPrefix(extension, "."), Size: info.Size(), UpdatedAt: info.ModTime().UTC().Format(time.RFC3339)})
		known[strings.ToLower(relative)] = struct{}{}
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("扫描战斗策略目录失败: %w", walkErr)
	}
	for index := range items {
		if items[index].Format != "json" {
			continue
		}
		shadow := strings.TrimSuffix(strings.ToLower(items[index].Path), ".json") + ".txt"
		_, items[index].HasTxtShadow = known[shadow]
	}
	sort.Slice(items, func(i, j int) bool { return strings.ToLower(items[i].Path) < strings.ToLower(items[j].Path) })
	return items, nil
}

// unifiedStrategyRoot 解析 BetterGI User 目录下的 AutoFight 实际目录。
func unifiedStrategyRoot() (string, error) {
	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return "", fmt.Errorf("BetterGIAddress 为空，无法定位战斗策略目录")
	}
	userRoot, err := bgipath.ResolveBetterGIUserDir(betterGIRoot)
	if err != nil {
		return "", fmt.Errorf("无法定位 BetterGI User 目录: %w", err)
	}
	strategyRoot := filepath.Join(userRoot, "AutoFight")
	if _, err = os.Lstat(strategyRoot); os.IsNotExist(err) {
		if _, shortcutErr := os.Lstat(strategyRoot + ".lnk"); os.IsNotExist(shortcutErr) {
			// 尚未创建 AutoFight 目录时列表返回空数组，读取接口仍返回文件不存在。
			return filepath.Abs(filepath.Clean(strategyRoot))
		} else if shortcutErr != nil {
			return "", fmt.Errorf("检查战斗策略目录快捷方式失败: %w", shortcutErr)
		}
	} else if err != nil {
		return "", fmt.Errorf("检查战斗策略目录失败: %w", err)
	}
	root, err := bgipath.ResolveBetterGIUserSubpath(betterGIRoot, "AutoFight")
	if err != nil {
		return "", fmt.Errorf("无法定位战斗策略目录: %w", err)
	}
	return filepath.Abs(filepath.Clean(root))
}

// normalizeUnifiedStrategyPath 允许统一接口使用子目录，并严格限制扩展名。
func normalizeUnifiedStrategyPath(raw string) (string, error) {
	raw = strings.ReplaceAll(raw, "\\", "/")
	if raw == "" || len(raw) > 240 || strings.HasPrefix(raw, "/") || filepath.VolumeName(raw) != "" {
		return "", fmt.Errorf("策略路径不能为空、不能为绝对路径且不能超过 240 字节")
	}
	for _, part := range strings.Split(raw, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `<>:"|?*`) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return "", fmt.Errorf("策略路径包含不允许的目录或文件名")
		}
		for _, char := range part {
			if char < 32 {
				return "", fmt.Errorf("策略路径不能含控制字符")
			}
		}
		deviceName := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if deviceName == "CON" || deviceName == "PRN" || deviceName == "AUX" || deviceName == "NUL" || deviceName == "CONIN$" || deviceName == "CONOUT$" ||
			(len([]rune(deviceName)) == 4 && (strings.HasPrefix(deviceName, "COM") || strings.HasPrefix(deviceName, "LPT")) && strings.ContainsRune("123456789¹²³", []rune(deviceName)[3])) {
			return "", fmt.Errorf("策略路径不能使用 Windows 保留设备名称")
		}
	}
	clean := filepath.Clean(filepath.FromSlash(raw))
	if !filepath.IsLocal(clean) {
		return "", fmt.Errorf("策略路径必须是 AutoFight 目录内的安全相对路径")
	}
	extension := strings.ToLower(filepath.Ext(clean))
	if extension != ".txt" && extension != ".json" {
		return "", fmt.Errorf("战斗策略文件必须使用 .txt 或 .json 扩展名")
	}
	if strings.TrimSpace(strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean))) == "" {
		return "", fmt.Errorf("战斗策略文件名不能为空")
	}
	return clean, nil
}

// GenerateStrategyFile 校验角色和内容后，固定覆盖写入 ABGI 生成策略文件。
func GenerateStrategyFile(characterName string, rawContent string) (string, string, error) {
	return GenerateStrategyFileForCharacters([]string{characterName}, rawContent)
}

// ReadGeneratedStrategyFile 读取已生成的 ABGI 战斗策略文件；文件不存在不是错误。
func ReadGeneratedStrategyFile() (string, bool, error) {
	return readGeneratedStrategyFile(generatedStrategyFileName)
}

// ReadGeneratedJSONStrategyFile 按文件名读取 JSON 战斗策略；文件不存在不是错误。
func ReadGeneratedJSONStrategyFile(fileName string) (string, bool, error) {
	fileName, err := normalizeStrategyFileName("json", fileName)
	if err != nil {
		return "", false, err
	}
	return readGeneratedStrategyFile(fileName)
}

// readGeneratedStrategyFile 使用与统一读取接口相同的物理根目录及链接越界保护。
func readGeneratedStrategyFile(fileName string) (string, bool, error) {
	fileName, err := normalizeUnifiedStrategyPath(fileName)
	if err != nil {
		return "", false, err
	}
	base, err := unifiedStrategyRoot()
	if err != nil {
		return "", false, err
	}
	if _, err = strategyPathWithinRoot(base, fileName); err != nil {
		return "", false, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("打开战斗策略目录失败: %w", err)
	}
	defer root.Close()
	data, err := root.ReadFile(fileName)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("读取战斗策略文件失败: %w", err)
	}
	return string(data), true, nil
}

// GenerateStrategyFileForCharacters 校验多个角色和内容后，固定覆盖写入 ABGI 生成策略文件。
func GenerateStrategyFileForCharacters(characterNames []string, rawContent string) (string, string, error) {
	names := normalizeGenerateCharacterNames(characterNames, "")
	if len(names) == 0 {
		return "", "", fmt.Errorf("角色名称不能为空")
	}
	for _, name := range names {
		if _, err := characterDevelopment.FindDefaultAutoFightCharacter(name); err != nil {
			if _, exists := findAutoFightCharacter(name); !exists {
				return "", "", err
			}
		}
	}

	content := characterDevelopment.NormalizeDefaultAutoFightStrategyContent(rawContent)
	if content == "" {
		return "", "", fmt.Errorf("战斗策略内容不能为空")
	}
	content += "\n"

	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return "", "", fmt.Errorf("BetterGIAddress 为空，无法定位战斗策略目录")
	}

	outputDir, err := bgipath.ResolveBetterGIUserSubpath(betterGIRoot, "AutoFight")
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return "", "", fmt.Errorf("创建战斗策略目录失败: %w", err)
	}

	outputPath := generatedStrategyPath(betterGIRoot, generatedStrategyFileName)
	if err := os.WriteFile(outputPath, []byte(content), 0644); err != nil {
		return "", "", fmt.Errorf("写入战斗策略文件失败: %w", err)
	}

	return outputPath, content, nil
}

// GenerateJSONStrategyFile 校验文件名和 JSON 内容后写入指定策略文件。
func GenerateJSONStrategyFile(fileName string, rawContent string) (string, string, error) {
	return GenerateJSONStrategyFileWithVersion(fileName, rawContent, "")
}

// GenerateJSONStrategyFileWithVersion 在可选版本检查后，以单份备份和同目录临时文件替换 JSON。
func GenerateJSONStrategyFileWithVersion(fileName string, rawContent string, expectedVersion string) (string, string, error) {
	fileName, err := normalizeStrategyFileName("json", fileName)
	if err != nil {
		return "", "", err
	}

	content, err := normalizeJSONStrategyContent(rawContent)
	if err != nil {
		return "", "", err
	}

	outputDir, err := unifiedStrategyRoot()
	if err != nil {
		return "", "", err
	}
	outputPath, err := strategyPathWithinRoot(outputDir, fileName)
	if err != nil {
		return "", "", err
	}
	strategySaveMutex.Lock()
	defer strategySaveMutex.Unlock()
	if err = os.MkdirAll(outputDir, 0755); err != nil {
		return "", "", fmt.Errorf("创建战斗策略目录失败: %w", err)
	}
	root, err := os.OpenRoot(outputDir)
	if err != nil {
		return "", "", fmt.Errorf("打开战斗策略目录失败: %w", err)
	}
	defer root.Close()
	parent := filepath.Dir(fileName)
	if err = root.MkdirAll(parent, 0755); err != nil {
		return "", "", fmt.Errorf("创建策略子目录失败: %w", err)
	}
	directory, err := root.OpenRoot(parent)
	if err != nil {
		return "", "", fmt.Errorf("策略子目录不安全或无法访问: %w", err)
	}
	defer directory.Close()
	// CreateTemp 使用经物理路径核实的目录；后续文件访问与重命名仍受目录句柄约束。
	physicalRoot, err := filepath.EvalSymlinks(outputDir)
	if err != nil {
		return "", "", err
	}
	physicalParent, err := filepath.EvalSymlinks(filepath.Join(outputDir, parent))
	if err != nil {
		return "", "", err
	}
	relativeParent, err := filepath.Rel(physicalRoot, physicalParent)
	if err != nil || relativeParent == ".." || strings.HasPrefix(relativeParent, ".."+string(filepath.Separator)) || filepath.IsAbs(relativeParent) {
		return "", "", fmt.Errorf("策略子目录超出 AutoFight 根目录")
	}
	leaf := filepath.Base(fileName)
	existed := false
	mode := os.FileMode(0644)
	if info, statErr := directory.Lstat(leaf); statErr == nil {
		if !info.Mode().IsRegular() {
			return "", "", fmt.Errorf("策略路径不是普通文件，不能覆盖链接或目录")
		}
		existed, mode = true, info.Mode().Perm()
	} else if !os.IsNotExist(statErr) {
		return "", "", fmt.Errorf("读取策略文件属性失败: %w", statErr)
	}
	var previous []byte
	if existed {
		previous, err = directory.ReadFile(leaf)
		if err != nil {
			return "", "", fmt.Errorf("读取现有策略失败: %w", err)
		}
	}
	currentVersion := strategyContentVersionIfExists(previous, existed)
	if expectedVersion != "" && expectedVersion != currentVersion {
		return "", "", fmt.Errorf("%w：策略已被其他操作修改或删除，请重新读取后保存", ErrStrategyVersionConflict)
	}
	temporary, err := stageStrategyFile(directory, physicalParent, []byte(content), mode)
	if err != nil {
		return "", "", err
	}
	defer directory.Remove(temporary)
	if existed {
		backup, backupErr := stageStrategyFile(directory, physicalParent, previous, mode)
		if backupErr != nil {
			return "", "", fmt.Errorf("创建策略备份失败，未修改原文件: %w", backupErr)
		}
		defer directory.Remove(backup)
		if err = directory.Rename(backup, leaf+".bak"); err != nil {
			return "", "", fmt.Errorf("替换策略备份失败，未修改原文件: %w", err)
		}
	}
	// 使用目录约束的 Rename 覆盖替换：Windows os.Rename 支持 MOVEFILE_REPLACE_EXISTING，
	// 当前 os.Root.Rename 同样启用 REPLACE_IF_EXISTS，并额外防止目录链接越界。
	// 不先删除目标，替换失败时保留原文件，避免 Windows 文件占用造成数据丢失。
	if err = directory.Rename(temporary, leaf); err != nil {
		return "", "", fmt.Errorf("原子替换 JSON 战斗策略失败，原文件仍保留: %w", err)
	}

	return outputPath, content, nil
}

// stageStrategyFile 将数据写入同目录随机临时文件，落盘、关闭后才允许调用方替换。
func stageStrategyFile(directory *os.Root, physicalParent string, data []byte, mode os.FileMode) (name string, err error) {
	file, err := os.CreateTemp(physicalParent, ".abgi-strategy-*")
	if err != nil {
		return "", fmt.Errorf("创建策略临时文件失败: %w", err)
	}
	name = filepath.Base(file.Name())
	defer func() {
		_ = file.Close()
		if err != nil {
			_ = directory.Remove(name)
		}
	}()
	if err = file.Chmod(mode); err != nil {
		return name, err
	}
	if _, err = file.Write(data); err != nil {
		return name, fmt.Errorf("写入策略临时文件失败: %w", err)
	}
	if err = file.Sync(); err != nil {
		return name, fmt.Errorf("持久化策略临时文件失败: %w", err)
	}
	if err = file.Close(); err != nil {
		return name, fmt.Errorf("关闭策略临时文件失败: %w", err)
	}
	return name, nil
}

// strategyContentVersion 仅标记文件内容版本，不承担任何加密或认证用途。
func strategyContentVersion(content []byte) string {
	sum := sha256.Sum256(content)
	return fmt.Sprintf("%x-%d", sum[:8], len(content))
}

// strategyContentVersionIfExists 将不存在与现存空文件区分开来。
func strategyContentVersionIfExists(content []byte, exists bool) string {
	if !exists {
		return ""
	}
	return strategyContentVersion(content)
}

// strategySaveErrorCode 保证冲突码可直接供前端识别。
func strategySaveErrorCode(err error) string {
	if errors.Is(err, ErrStrategyVersionConflict) {
		return "STRATEGY_VERSION_CONFLICT"
	}
	return "STRATEGY_SAVE_FAILED"
}

// strategyPathWithinRoot 验证清洗后仍处于根目录；实际读写再由 os.Root 防止符号链接越界。
func strategyPathWithinRoot(base, relative string) (string, error) {
	if !filepath.IsLocal(relative) {
		return "", fmt.Errorf("策略路径必须是 AutoFight 目录内的安全相对路径")
	}
	root, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, relative)
	checked, err := filepath.Rel(root, path)
	if err != nil || checked == ".." || strings.HasPrefix(checked, ".."+string(filepath.Separator)) || filepath.IsAbs(checked) {
		return "", fmt.Errorf("策略路径超出 AutoFight 根目录")
	}
	return path, nil
}

// normalizeJSONStrategyContent 保持字段内容不变，只校验并格式化 JSON。
func normalizeJSONStrategyContent(rawContent string) (string, error) {
	data := []byte(strings.TrimSpace(rawContent))
	if len(data) == 0 {
		return "", fmt.Errorf("JSON 战斗策略内容不能为空")
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return "", fmt.Errorf("JSON 战斗策略格式错误: %w", err)
	}

	info, infoExists := findJSONField(fields, "Info")
	if !infoExists || string(info) == "null" {
		return "", fmt.Errorf("JSON 战斗策略缺少 Info 节点")
	}
	var infoFields map[string]json.RawMessage
	if err := json.Unmarshal(info, &infoFields); err != nil {
		return "", fmt.Errorf("JSON 战斗策略的 Info 节点必须是对象")
	}
	// 服务端保存前复用 BetterGI 指令和条件规则，避免绕过前端写入明显无效策略。
	if err := validateJSONStrategyContent(data); err != nil {
		return "", err
	}

	actions, actionsExists := findJSONField(fields, "Actions")
	if !actionsExists {
		return "", fmt.Errorf("JSON 战斗策略缺少 Actions 节点")
	}
	var actionItems []json.RawMessage
	if err := json.Unmarshal(actions, &actionItems); err != nil || len(actionItems) == 0 {
		return "", fmt.Errorf("JSON 战斗策略的 Actions 节点必须是非空数组")
	}

	var formatted bytes.Buffer
	if err := json.Indent(&formatted, data, "", "  "); err != nil {
		return "", fmt.Errorf("JSON 战斗策略格式化失败: %w", err)
	}
	formatted.WriteByte('\n')
	return formatted.String(), nil
}

// findJSONField 按大小写不敏感方式读取官方 JSON 字段。
func findJSONField(fields map[string]json.RawMessage, target string) (json.RawMessage, bool) {
	for key, value := range fields {
		if strings.EqualFold(key, target) {
			return value, true
		}
	}
	return nil, false
}

// generatedStrategyPath 保留旧 TXT 写入路径拼接方式。
func generatedStrategyPath(betterGIRoot string, fileName string) string {
	return filepath.Join(bgipath.UserDirOrDefault(betterGIRoot), "AutoFight", fileName)
}

// normalizeStrategyFileName 允许 JSON 使用安全子目录，未填扩展名时保持自动补全行为。
func normalizeStrategyFileName(strategyFormat string, rawFileName string) (string, error) {
	if strategyFormat == "txt" {
		return generatedStrategyFileName, nil
	}

	fileName := strings.ReplaceAll(rawFileName, "\\", "/")
	if strings.TrimSpace(fileName) == "" {
		return "", fmt.Errorf("JSON 战斗策略文件名不能为空")
	}
	if strings.HasSuffix(fileName, ".") || strings.HasSuffix(fileName, " ") {
		return "", fmt.Errorf("JSON 战斗策略文件名不能以点或空格结尾")
	}

	extension := filepath.Ext(fileName)
	if extension == "" {
		fileName += ".json"
	} else if !strings.EqualFold(extension, ".json") {
		return "", fmt.Errorf("JSON 战斗策略文件必须使用 .json 扩展名")
	}

	return normalizeUnifiedStrategyPath(fileName)
}

// normalizeStrategyFormat 保持默认 TXT 与显式 JSON 的原有约定。
func normalizeStrategyFormat(rawFormat string) (string, error) {
	strategyFormat := strings.ToLower(strings.TrimSpace(rawFormat))
	if strategyFormat == "" || strategyFormat == "txt" {
		return "txt", nil
	}
	if strategyFormat == "json" {
		return "json", nil
	}
	return "", fmt.Errorf("不支持的战斗策略格式: %s", rawFormat)
}

// normalizeGenerateCharacterNames 去重并兼容旧版单角色字段。
func normalizeGenerateCharacterNames(characterNames []string, fallback string) []string {
	result := make([]string, 0, len(characterNames)+1)
	seen := make(map[string]struct{}, len(characterNames)+1)
	for _, name := range append(characterNames, fallback) {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, name)
	}
	return result
}
