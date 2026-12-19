package AutoFightStrategyService

import (
	"auto-bgi/bgipath"
	"auto-bgi/characterDevelopment"
	"auto-bgi/combatStrategy"
	"auto-bgi/config"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/models"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const generatedStrategyFileName = "ABGI生成策略.txt"

type generateRequest struct {
	CharacterName  string   `json:"characterName"`
	CharacterNames []string `json:"characterNames"`
	Content        string   `json:"content"`
	Format         string   `json:"format"`
	FileName       string   `json:"fileName"`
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
	if strategyFormat == "json" {
		strategyFileName, err = normalizeStrategyFileName(strategyFormat, req.FileName)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
			return
		}
		if _, _, err = GenerateJSONStrategyFile(strategyFileName, req.Content); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
			return
		}
	} else if _, _, err = GenerateStrategyFileForCharacters(names, req.Content); err != nil {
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
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{"path": path, "format": format, "content": string(content)}})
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
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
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
	}
	clean := filepath.Clean(filepath.FromSlash(raw))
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

func readGeneratedStrategyFile(fileName string) (string, bool, error) {
	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return "", false, fmt.Errorf("BetterGIAddress 为空，无法定位战斗策略目录")
	}

	data, err := os.ReadFile(generatedStrategyPath(betterGIRoot, fileName))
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
	fileName, err := normalizeStrategyFileName("json", fileName)
	if err != nil {
		return "", "", err
	}

	content, err := normalizeJSONStrategyContent(rawContent)
	if err != nil {
		return "", "", err
	}

	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return "", "", fmt.Errorf("BetterGIAddress 为空，无法定位战斗策略目录")
	}

	outputDir, err := bgipath.ResolveBetterGIUserSubpath(betterGIRoot, "AutoFight")
	if err != nil {
		return "", "", err
	}
	if err = os.MkdirAll(outputDir, 0755); err != nil {
		return "", "", fmt.Errorf("创建战斗策略目录失败: %w", err)
	}

	outputPath := generatedStrategyPath(betterGIRoot, fileName)
	if err = os.WriteFile(outputPath, []byte(content), 0644); err != nil {
		return "", "", fmt.Errorf("写入 JSON 战斗策略文件失败: %w", err)
	}

	return outputPath, content, nil
}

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

func findJSONField(fields map[string]json.RawMessage, target string) (json.RawMessage, bool) {
	for key, value := range fields {
		if strings.EqualFold(key, target) {
			return value, true
		}
	}
	return nil, false
}

func generatedStrategyPath(betterGIRoot string, fileName string) string {
	return filepath.Join(bgipath.UserDirOrDefault(betterGIRoot), "AutoFight", fileName)
}

func normalizeStrategyFileName(strategyFormat string, rawFileName string) (string, error) {
	if strategyFormat == "txt" {
		return generatedStrategyFileName, nil
	}

	fileName := strings.TrimSpace(rawFileName)
	if fileName == "" {
		return "", fmt.Errorf("JSON 战斗策略文件名不能为空")
	}
	if filepath.Base(fileName) != fileName || strings.ContainsAny(fileName, `<>:"/\|?*`) {
		return "", fmt.Errorf("JSON 战斗策略文件名不能包含路径或特殊字符")
	}
	for _, char := range fileName {
		if char < 32 {
			return "", fmt.Errorf("JSON 战斗策略文件名不能包含控制字符")
		}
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

	baseName := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	if strings.TrimSpace(baseName) == "" {
		return "", fmt.Errorf("JSON 战斗策略主文件名不能为空")
	}
	deviceName := strings.ToUpper(strings.SplitN(baseName, ".", 2)[0])
	if deviceName == "CON" || deviceName == "PRN" || deviceName == "AUX" || deviceName == "NUL" ||
		(len(deviceName) == 4 && (strings.HasPrefix(deviceName, "COM") || strings.HasPrefix(deviceName, "LPT")) && deviceName[3] >= '1' && deviceName[3] <= '9') {
		return "", fmt.Errorf("JSON 战斗策略文件名不能使用 Windows 保留名称")
	}
	return fileName, nil
}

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
