package pickUpList

import (
	"auto-bgi/bgiStatus"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const (
	// 自动拾取配置和名单均位于 BetterGI 的 User 目录中。
	autoPickConfigFileName = "config.json"
	autoPickBlacklistFile  = "pick_black_lists.txt"
	autoPickFuzzyFile      = "pick_fuzzy_black_lists.txt"
	autoPickWhiteFile      = "pick_white_lists.txt"
	autoPickWhitelistFile  = "pick_whitelist_mode_pick_lists.txt"
	autoPickExcludeFile    = "pick_whitelist_mode_do_not_pick_lists.txt"
)

// AutoPickLists 描述 BetterGI 自动拾取使用的五份用户名单。
type AutoPickLists struct {
	Blacklist          []string `json:"blacklist"`
	FuzzyBlacklist     []string `json:"fuzzyBlacklist"`
	BlacklistWhitelist []string `json:"blacklistWhitelist"`
	WhitelistPick      []string `json:"whitelistPick"`
	WhitelistDoNotPick []string `json:"whitelistDoNotPick"`
}

// AutoPickSettings 描述 User/config.json 中允许网页编辑的自动拾取字段。
type AutoPickSettings struct {
	Enabled                       bool   `json:"enabled"`
	Mode                          string `json:"mode"`
	BlacklistModePickEnabled      bool   `json:"blacklistModePickEnabled"`
	WhitelistModeDoNotPickEnabled bool   `json:"whitelistModeDoNotPickEnabled"`
}

// AutoPickData 是自动拾取管理接口的统一数据结构。
type AutoPickData struct {
	Lists           AutoPickLists    `json:"lists"`
	Settings        AutoPickSettings `json:"settings"`
	BetterGIRunning bool             `json:"betterGIRunning"`
}

// autoPickPayload 用于兼容直接提交和 data 包装提交两种请求格式。
type autoPickPayload struct {
	Lists    *AutoPickLists    `json:"lists"`
	Settings *AutoPickSettings `json:"settings"`
}

// autoPickUserDir 动态计算当前 BetterGI 的 User 目录，避免服务启动时缓存旧路径。
var autoPickUserDir = func() (string, error) {
	return bgipath.ResolveBetterGIUserDir(strings.TrimSpace(config.Cfg.BetterGIAddress))
}

// autoPickWriteMu 防止多个保存请求交错写入五份名单和 config.json。
var autoPickWriteMu sync.Mutex

// autoPickFileNames 保持名单键名和 BetterGI 原生文件名之间的固定映射。
var autoPickFileNames = map[string]string{
	"blacklist":          autoPickBlacklistFile,
	"fuzzyBlacklist":     autoPickFuzzyFile,
	"blacklistWhitelist": autoPickWhiteFile,
	"whitelistPick":      autoPickWhitelistFile,
	"whitelistDoNotPick": autoPickExcludeFile,
}

// ReadAutoPickData 读取五份名单、自动拾取设置和当前 BetterGI 运行状态。
func ReadAutoPickData() (AutoPickData, error) {
	userDir, err := autoPickUserDir()
	if err != nil {
		return AutoPickData{}, err
	}
	lists, err := readAutoPickLists(userDir)
	if err != nil {
		return AutoPickData{}, err
	}
	settings, err := readAutoPickSettings(autoPickConfigPath(userDir))
	if err != nil {
		return AutoPickData{}, err
	}
	return AutoPickData{
		Lists:           lists,
		Settings:        settings,
		BetterGIRunning: bgiStatus.CheckBetterGIRunning(),
	}, nil
}

// WriteAutoPickData 规范化并写回名单及自动拾取设置，覆盖策略由最后一次写入决定。
func WriteAutoPickData(data AutoPickData) (AutoPickData, error) {
	autoPickWriteMu.Lock()
	defer autoPickWriteMu.Unlock()

	userDir, err := autoPickUserDir()
	if err != nil {
		return AutoPickData{}, err
	}
	if err := os.MkdirAll(userDir, 0755); err != nil {
		return AutoPickData{}, fmt.Errorf("创建 BetterGI User 目录失败: %w", err)
	}

	data.Lists = normalizeAutoPickLists(data.Lists)
	settings, err := normalizeAutoPickSettings(data.Settings)
	if err != nil {
		return AutoPickData{}, err
	}
	data.Settings = settings

	// 先写名单，再写配置；每个文件都先落临时文件后原子替换目标。
	for key, fileName := range autoPickFileNames {
		items := autoPickListByKey(data.Lists, key)
		if err := writeAutoPickListFile(filepath.Join(userDir, fileName), items); err != nil {
			return AutoPickData{}, fmt.Errorf("写入 %s 失败: %w", fileName, err)
		}
	}
	if err := writeAutoPickSettings(autoPickConfigPath(userDir), data.Settings); err != nil {
		return AutoPickData{}, err
	}

	data.BetterGIRunning = bgiStatus.CheckBetterGIRunning()
	return data, nil
}

// autoPickConfigPath 优先使用标准小写文件名，并兼容旧环境中的首字母大写文件名。
func autoPickConfigPath(userDir string) string {
	path := filepath.Join(userDir, autoPickConfigFileName)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	legacyPath := filepath.Join(userDir, "Config.json")
	if _, err := os.Stat(legacyPath); err == nil {
		return legacyPath
	}
	return path
}

// GetAutoPick 读取当前自动拾取名单与配置。
func GetAutoPick(context *gin.Context) {
	data, err := ReadAutoPickData()
	if err != nil {
		writeAutoPickError(context, http.StatusInternalServerError, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

// PutAutoPick 保存自动拾取名单与配置，运行中的 BetterGI 也允许写入文件。
func PutAutoPick(context *gin.Context) {
	var raw map[string]json.RawMessage
	if err := context.ShouldBindJSON(&raw); err != nil {
		writeAutoPickError(context, http.StatusBadRequest, fmt.Errorf("请求参数格式错误: %w", err))
		return
	}
	if wrapped, ok := raw["data"]; ok && len(wrapped) > 0 && string(wrapped) != "null" {
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(wrapped, &envelope); err != nil {
			writeAutoPickError(context, http.StatusBadRequest, fmt.Errorf("data 参数格式错误: %w", err))
			return
		}
		raw = envelope
	}

	current, err := ReadAutoPickData()
	if err != nil {
		writeAutoPickError(context, http.StatusInternalServerError, err)
		return
	}
	var payload autoPickPayload
	if listsRaw, ok := raw["lists"]; ok {
		if err := json.Unmarshal(listsRaw, &payload.Lists); err != nil {
			writeAutoPickError(context, http.StatusBadRequest, fmt.Errorf("lists 参数格式错误: %w", err))
			return
		}
	}
	// 兼容旧客户端将自动拾取字段直接放在 autoPickConfig 下的提交格式。
	settingsRaw, settingsOK := raw["settings"]
	if !settingsOK {
		settingsRaw, settingsOK = raw["autoPickConfig"]
	}
	if settingsOK {
		if err := json.Unmarshal(settingsRaw, &payload.Settings); err != nil {
			writeAutoPickError(context, http.StatusBadRequest, fmt.Errorf("settings 参数格式错误: %w", err))
			return
		}
	}
	if payload.Lists == nil && payload.Settings == nil {
		writeAutoPickError(context, http.StatusBadRequest, errors.New("请求至少需要包含 lists 或 settings"))
		return
	}
	if payload.Lists != nil {
		current.Lists = *payload.Lists
	}
	if payload.Settings != nil {
		current.Settings = *payload.Settings
	}

	data, err := WriteAutoPickData(current)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "autoPickConfig.mode") {
			status = http.StatusBadRequest
		}
		writeAutoPickError(context, status, err)
		return
	}
	message := "自动拾取配置保存成功"
	if data.BetterGIRunning {
		message += "；BetterGI 正在运行，名单缓存可能需要重启 BetterGI 或切换拾取模式后生效"
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": data, "message": message})
}

// writeAutoPickError 统一返回自动拾取接口的错误结构。
func writeAutoPickError(context *gin.Context, status int, err error) {
	message := "自动拾取配置操作失败"
	if err != nil {
		message = err.Error()
	}
	context.JSON(status, gin.H{"success": false, "code": "BGI_AUTO_PICK_ERROR", "error_code": "BGI_AUTO_PICK_ERROR", "message": message, "error": message})
}

// readAutoPickLists 逐个读取名单文件，缺失文件按空名单处理。
func readAutoPickLists(userDir string) (AutoPickLists, error) {
	var result AutoPickLists
	for key, fileName := range autoPickFileNames {
		items, err := readAutoPickListFile(filepath.Join(userDir, fileName))
		if err != nil {
			return AutoPickLists{}, fmt.Errorf("读取 %s 失败: %w", fileName, err)
		}
		setAutoPickListByKey(&result, key, items)
	}
	return result, nil
}

// readAutoPickListFile 兼容 CRLF、LF 和 CR 换行，并按首次出现顺序去重。
func readAutoPickListFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return normalizeAutoPickLines(string(data)), nil
}

// normalizeAutoPickLines 将文本拆成干净的去重名单。
func normalizeAutoPickLines(content string) []string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	return normalizeAutoPickItems(strings.Split(content, "\n"))
}

// normalizeAutoPickItems 支持批量粘贴时一个数组元素包含多行文本的情况。
func normalizeAutoPickItems(items []string) []string {
	result := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.ReplaceAll(item, "\r\n", "\n")
		item = strings.ReplaceAll(item, "\r", "\n")
		for _, line := range strings.Split(item, "\n") {
			line = strings.TrimPrefix(line, "\uFEFF")
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if _, exists := seen[line]; exists {
				continue
			}
			seen[line] = struct{}{}
			result = append(result, line)
		}
	}
	return result
}

// normalizeAutoPickLists 规范化五份名单并确保空列表序列化为空数组。
func normalizeAutoPickLists(lists AutoPickLists) AutoPickLists {
	lists.Blacklist = normalizeAutoPickItems(lists.Blacklist)
	lists.FuzzyBlacklist = normalizeAutoPickItems(lists.FuzzyBlacklist)
	lists.BlacklistWhitelist = normalizeAutoPickItems(lists.BlacklistWhitelist)
	lists.WhitelistPick = normalizeAutoPickItems(lists.WhitelistPick)
	lists.WhitelistDoNotPick = normalizeAutoPickItems(lists.WhitelistDoNotPick)
	return lists
}

// normalizeAutoPickSettings 将模式统一为 BetterGI 原生的 Blacklist 或 Whitelist。
func normalizeAutoPickSettings(settings AutoPickSettings) (AutoPickSettings, error) {
	mode := strings.TrimSpace(settings.Mode)
	switch strings.ToLower(mode) {
	case "":
		// 缺少模式时沿用 BetterGI 当前默认的白名单模式。
		settings.Mode = "Whitelist"
	case "blacklist":
		settings.Mode = "Blacklist"
	case "whitelist":
		settings.Mode = "Whitelist"
	default:
		return AutoPickSettings{}, fmt.Errorf("autoPickConfig.mode 只能是 Blacklist 或 Whitelist")
	}
	return settings, nil
}

// readAutoPickSettings 只读取自动拾取节点，其他 config.json 字段不会影响查询。
func readAutoPickSettings(path string) (AutoPickSettings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultAutoPickSettings(), nil
	}
	if err != nil {
		return AutoPickSettings{}, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return defaultAutoPickSettings(), nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return AutoPickSettings{}, fmt.Errorf("解析 config.json 失败: %w", err)
	}
	raw, ok := root["autoPickConfig"]
	if !ok || string(raw) == "null" {
		return defaultAutoPickSettings(), nil
	}
	settings := defaultAutoPickSettings()
	if err := json.Unmarshal(raw, &settings); err != nil {
		return AutoPickSettings{}, fmt.Errorf("解析 autoPickConfig 失败: %w", err)
	}
	settings, err = normalizeAutoPickSettings(settings)
	if err != nil {
		return AutoPickSettings{}, err
	}
	return settings, nil
}

// defaultAutoPickSettings 返回 BetterGI 自动拾取缺省设置，避免旧配置缺字段时被解析为全关闭。
func defaultAutoPickSettings() AutoPickSettings {
	return AutoPickSettings{
		Enabled:                       true,
		Mode:                          "Whitelist",
		BlacklistModePickEnabled:      false,
		WhitelistModeDoNotPickEnabled: true,
	}
}

// writeAutoPickSettings 只更新 autoPickConfig 指定字段并保留其他未知配置。
func writeAutoPickSettings(path string, settings AutoPickSettings) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data = []byte("{}")
	} else if err != nil {
		return fmt.Errorf("读取 config.json 失败: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		data = []byte("{}")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("解析 config.json 失败: %w", err)
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}
	var autoPick map[string]json.RawMessage
	if raw, ok := root["autoPickConfig"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &autoPick); err != nil {
			return fmt.Errorf("解析 autoPickConfig 失败: %w", err)
		}
	}
	if autoPick == nil {
		autoPick = make(map[string]json.RawMessage)
	}
	if autoPick["enabled"], err = json.Marshal(settings.Enabled); err != nil {
		return fmt.Errorf("编码 enabled 失败: %w", err)
	}
	if autoPick["mode"], err = json.Marshal(settings.Mode); err != nil {
		return fmt.Errorf("编码 mode 失败: %w", err)
	}
	if autoPick["blacklistModePickEnabled"], err = json.Marshal(settings.BlacklistModePickEnabled); err != nil {
		return fmt.Errorf("编码 blacklistModePickEnabled 失败: %w", err)
	}
	if autoPick["whitelistModeDoNotPickEnabled"], err = json.Marshal(settings.WhitelistModeDoNotPickEnabled); err != nil {
		return fmt.Errorf("编码 whitelistModeDoNotPickEnabled 失败: %w", err)
	}
	if root["autoPickConfig"], err = json.Marshal(autoPick); err != nil {
		return fmt.Errorf("编码 autoPickConfig 失败: %w", err)
	}
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("编码 config.json 失败: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeAutoPickFileAtomic(path, encoded); err != nil {
		return fmt.Errorf("写入 config.json 失败: %w", err)
	}
	return nil
}

// writeAutoPickListFile 以 CRLF 写回名单，保持 BetterGI 原生文件的兼容格式。
func writeAutoPickListFile(path string, items []string) error {
	items = normalizeAutoPickItems(items)
	return writeAutoPickFileAtomic(path, []byte(strings.Join(items, "\r\n")))
}

// writeAutoPickFileAtomic 先创建临时文件并刷盘，再通过平台原子替换接口提交。
func writeAutoPickFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".autopick-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(0644); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return replaceAutoPickFile(tempPath, path)
}

// autoPickListByKey 从统一结构中读取指定名单。
func autoPickListByKey(lists AutoPickLists, key string) []string {
	switch key {
	case "blacklist":
		return lists.Blacklist
	case "fuzzyBlacklist":
		return lists.FuzzyBlacklist
	case "blacklistWhitelist":
		return lists.BlacklistWhitelist
	case "whitelistPick":
		return lists.WhitelistPick
	case "whitelistDoNotPick":
		return lists.WhitelistDoNotPick
	default:
		return []string{}
	}
}

// setAutoPickListByKey 将读取到的名单写入统一结构。
func setAutoPickListByKey(lists *AutoPickLists, key string, items []string) {
	if lists == nil {
		return
	}
	switch key {
	case "blacklist":
		lists.Blacklist = items
	case "fuzzyBlacklist":
		lists.FuzzyBlacklist = items
	case "blacklistWhitelist":
		lists.BlacklistWhitelist = items
	case "whitelistPick":
		lists.WhitelistPick = items
	case "whitelistDoNotPick":
		lists.WhitelistDoNotPick = items
	}
}
