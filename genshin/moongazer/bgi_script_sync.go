package moongazer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"auto-bgi/genshin/internal/userpath"
)

const (
	bgiPlannerFolderName        = "MoongazerDailyPlanner"
	bgiPlannerDisplayName       = "ABGI每日智能规划"
	bgiPlannerLegacyDisplayName = "望月每日智能规划"
	defaultAutoUIDOption        = "自动选择最新快照"
	defaultCombatStrategyOpt    = "使用 BetterGI 默认策略"
	defaultPlannerHTTPHash      = "http://127.0.0.1:*/*|http://localhost:*/*"
)

// SyncBgiPlannerScript 在 ABGI 启动时将本机服务地址、密钥与可选项同步到 BetterGI 脚本及配置组。
func SyncBgiPlannerScript(ctx context.Context, db *sql.DB, bgiRoot, sourceScriptDir, baseURL, apiKey string, domainOptions []string, logf func(string, ...any)) error {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)
	bgiRoot = strings.TrimSpace(bgiRoot)
	sourceScriptDir = strings.TrimSpace(sourceScriptDir)

	uidOptions := collectMoongazerUIDOptions(ctx, db)
	strategyOptions := collectAutoFightStrategies(bgiRoot, logf)

	var errs []string
	if sourceScriptDir != "" {
		sourceSettings := filepath.Join(sourceScriptDir, "settings.json")
		if _, err := os.Stat(sourceSettings); err == nil {
			if err := updatePlannerSettingsJSON(sourceSettings, baseURL, apiKey, uidOptions, strategyOptions, domainOptions, logf); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}

	if bgiRoot == "" {
		if logf != nil {
			logf("未配置 BetterGI 路径，跳过同步 ABGI 每日智能规划脚本配置")
		}
		return combineSyncErrors(errs)
	}

	httpHash := defaultPlannerHTTPHash
	jsRoot, err := userpath.Path(bgiRoot, "JsScript")
	if err != nil {
		return fmt.Errorf("解析 BetterGI JS 脚本目录失败：%w", err)
	}
	if info, err := os.Stat(jsRoot); err != nil || !info.IsDir() {
		if logf != nil {
			logf("BetterGI JS 脚本目录不存在，跳过同步 ABGI 每日智能规划脚本配置: %s", jsRoot)
		}
	} else {
		targetDirs, err := findPlannerScriptDirs(jsRoot)
		if err != nil {
			errs = append(errs, fmt.Sprintf("扫描 BetterGI JS 脚本目录 %s 失败：%v", jsRoot, err))
		} else if len(targetDirs) == 0 {
			if logf != nil {
				logf("BetterGI 中未检测到 ABGI每日智能规划（兼容旧名称：望月每日智能规划），跳过自动填写")
			}
		} else {
			for _, targetDir := range targetDirs {
				// 清单权限独立同步，避免缺少设置文件时跳过已安装脚本。
				allowedURLs, err := syncPlannerManifestHTTP(filepath.Join(targetDir, "manifest.json"), baseURL, logf)
				if err != nil {
					errs = append(errs, err.Error())
				} else if len(allowedURLs) > 0 {
					httpHash = strings.Join(allowedURLs, "|")
				}
				targetSettings := filepath.Join(targetDir, "settings.json")
				if _, err := os.Stat(targetSettings); err != nil {
					continue
				}
				if err := updatePlannerSettingsJSON(targetSettings, baseURL, apiKey, uidOptions, strategyOptions, domainOptions, logf); err != nil {
					errs = append(errs, err.Error())
				}
			}
			// 仅在检测到已安装规划脚本时开启 BetterGI 已有的 JS HTTP 开关。
			if err := syncBetterGIJSHTTPPermissions(bgiRoot, logf); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}

	// 未检测到规划脚本目录时仍同步配置组，并使用稳定的本机 HTTP 白名单哈希。
	if err := syncScriptGroupsPlannerAuth(bgiRoot, baseURL, apiKey, httpHash, logf); err != nil {
		errs = append(errs, err.Error())
	}

	return combineSyncErrors(errs)
}

func combineSyncErrors(errs []string) error {
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "；"))
	}
	return nil
}

// collectMoongazerUIDOptions 读取望月快照中出现过的有效 UID，供目标账号下拉框使用。
func collectMoongazerUIDOptions(ctx context.Context, db *sql.DB) []string {
	options := []string{defaultAutoUIDOption}
	if db == nil {
		return options
	}
	cfg := &projectConfig{db: db}
	location, err := cfg.configuredDir(ctx)
	if err != nil {
		return options
	}
	store, err := Open(ctx, location)
	if err != nil {
		return options
	}
	defer store.Close()
	snapshots, err := store.Snapshots(ctx)
	if err != nil {
		return options
	}
	seen := make(map[string]struct{})
	for _, snap := range snapshots {
		if !snap.HasRaw || snap.UID == nil || *snap.UID <= 0 {
			continue
		}
		uidText := strconv.FormatInt(*snap.UID, 10)
		if _, exists := seen[uidText]; exists {
			continue
		}
		seen[uidText] = struct{}{}
		options = append(options, uidText)
	}
	return options
}

// collectAutoFightStrategies 枚举 BetterGI 的战斗策略文件，供策略下拉框使用。
func collectAutoFightStrategies(bgiRoot string, logf func(string, ...any)) []string {
	options := []string{defaultCombatStrategyOpt}
	if bgiRoot == "" {
		return options
	}
	fightDir, err := userpath.Path(bgiRoot, "AutoFight")
	if err != nil {
		if logf != nil {
			logf("解析 BetterGI 战斗策略目录失败：%v", err)
		}
		return options
	}
	info, err := os.Stat(fightDir)
	if err != nil || !info.IsDir() {
		return options
	}
	var names []string
	if err := filepath.WalkDir(fightDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		// 文本与 JSON 格式的战斗策略共用相对路径选项。
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if !(ext == ".txt" || ext == ".json") {
			return nil
		}
		rel, relErr := filepath.Rel(fightDir, path)
		if relErr != nil {
			return nil
		}
		names = append(names, filepath.ToSlash(rel))
		return nil
	}); err != nil {
		if logf != nil {
			logf("扫描 BetterGI 战斗策略目录失败：%v", err)
		}
		return options
	}
	sort.Strings(names)
	return append(options, names...)
}

// updatePlannerSettingsJSON 原地更新脚本 settings.json 的默认连接信息与动态下拉选项。
func updatePlannerSettingsJSON(settingsPath, baseURL, apiKey string, uidOptions, strategyOptions, domainOptions []string, logf func(string, ...any)) error {
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		return fmt.Errorf("读取脚本配置 %s 失败：%w", settingsPath, err)
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("解析脚本配置 %s 失败：%w", settingsPath, err)
	}

	changed := false
	for _, item := range items {
		name, _ := item["name"].(string)
		switch name {
		case "abgiBaseUrl":
			cur, _ := item["default"].(string)
			if baseURL != "" && strings.TrimSpace(cur) == "" {
				item["default"] = baseURL
				changed = true
			}
		case "abgiApiKey":
			cur, _ := item["default"].(string)
			if apiKey != "" && strings.TrimSpace(cur) == "" {
				item["default"] = apiKey
				changed = true
			}
		case "targetUid":
			if !sameStringSlice(item["options"], uidOptions) {
				item["options"] = uidOptions
				changed = true
			}
		case "combatStrategyPath":
			if !sameStringSlice(item["options"], strategyOptions) {
				item["options"] = strategyOptions
				changed = true
			}
		case "fallbackDomainName":
			// 未提供秘境列表时保留原有选项，避免读取异常导致下拉框被清空。
			if len(domainOptions) == 0 {
				continue
			}
			// 固定选项始终置顶，所有类别的有效秘境名称按传入顺序去重追加。
			options := []string{"不使用", "根据提升指南选择秘境"}
			seen := map[string]bool{"不使用": true, "根据提升指南选择秘境": true}
			for _, domainName := range domainOptions {
				domainName = strings.TrimSpace(domainName)
				if domainName == "" || seen[domainName] {
					continue
				}
				seen[domainName] = true
				options = append(options, domainName)
			}
			if !sameStringSlice(item["options"], options) {
				item["options"] = options
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	encoded, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化脚本配置 %s 失败：%w", settingsPath, err)
	}
	encoded = append(encoded, '\n')
	if bytes.Equal(raw, encoded) {
		return nil
	}
	if err := userpath.WriteFilePreserveHardlink(settingsPath, encoded, 0644); err != nil {
		return err
	}
	if logf != nil {
		logf("已更新 ABGI 每日智能规划脚本配置：%s", settingsPath)
	}
	return nil
}

// syncPlannerManifestHTTP 为已安装脚本规范化 HTTP 白名单，并返回最终生效的地址。
func syncPlannerManifestHTTP(manifestPath, baseURL string, logf func(string, ...any)) ([]string, error) {
	raw, err := os.ReadFile(manifestPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取脚本清单 %s 失败：%w", manifestPath, err)
	}
	// 使用原始 JSON 字段保留未知配置及其数值精度。
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &doc); err != nil {
		return nil, fmt.Errorf("解析脚本清单 %s 失败：%w", manifestPath, err)
	}
	if doc == nil {
		return nil, fmt.Errorf("脚本清单 %s 必须为 JSON 对象", manifestPath)
	}
	var allowedURLs []string
	if value, exists := doc["http_allowed_urls"]; exists {
		if err := json.Unmarshal(value, &allowedURLs); err != nil {
			return nil, fmt.Errorf("解析脚本 HTTP 白名单 %s 失败：%w", manifestPath, err)
		}
	}

	// 本机通配地址始终固定保留，避免服务端口变化导致重复请求 HTTP 权限。
	requiredURLs := []string{"http://127.0.0.1:*/*", "http://localhost:*/*"}
	var extraURLs []string
	if baseURL != "" {
		parsedURL, err := url.Parse(baseURL)
		if err != nil {
			return nil, fmt.Errorf("解析 ABGI 服务地址失败：%w", err)
		}
		if parsedURL.Hostname() == "" {
			return nil, fmt.Errorf("ABGI 服务地址缺少主机：%s", baseURL)
		}
		localhostURL := *parsedURL
		localhostURL.Host = "localhost"
		if port := parsedURL.Port(); port != "" {
			localhostURL.Host += ":" + port
		}
		localhostBaseURL := localhostURL.String()
		// 本机带端口地址已经由通配地址覆盖；外部地址或无端口地址仍需单独授权。
		hostname := strings.ToLower(parsedURL.Hostname())
		if (hostname != "127.0.0.1" && hostname != "localhost") || parsedURL.Port() == "" {
			extraURLs = append(extraURLs, baseURL+"/*", localhostBaseURL+"/*")
		}
	}
	seen := make(map[string]struct{})
	uniqueURLs := make([]string, 0, len(allowedURLs)+len(requiredURLs)+len(extraURLs))
	for _, address := range append(requiredURLs, allowedURLs...) {
		// 清理旧版本生成的本机显式端口地址，保留用户手动添加的其他域名。
		if isPlannerLocalPortURL(address) {
			continue
		}
		if _, exists := seen[address]; exists {
			continue
		}
		seen[address] = struct{}{}
		uniqueURLs = append(uniqueURLs, address)
	}
	for _, address := range extraURLs {
		if _, exists := seen[address]; exists {
			continue
		}
		seen[address] = struct{}{}
		uniqueURLs = append(uniqueURLs, address)
	}
	// 顺序与内容均未改变时不重写文件，以保持同步幂等。
	changed := len(uniqueURLs) != len(allowedURLs)
	if !changed {
		for i, address := range uniqueURLs {
			if address != allowedURLs[i] {
				changed = true
				break
			}
		}
	}
	if !changed {
		return uniqueURLs, nil
	}
	encodedURLs, err := json.Marshal(uniqueURLs)
	if err != nil {
		return nil, fmt.Errorf("序列化脚本 HTTP 白名单 %s 失败：%w", manifestPath, err)
	}
	doc["http_allowed_urls"] = encodedURLs
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化脚本清单 %s 失败：%w", manifestPath, err)
	}
	encoded = append(encoded, '\n')
	if bytes.Equal(raw, encoded) {
		return uniqueURLs, nil
	}
	if err := userpath.WriteFilePreserveHardlink(manifestPath, encoded, 0644); err != nil {
		return nil, err
	}
	if logf != nil {
		logf("已更新 ABGI 每日智能规划脚本 HTTP 白名单：%s", manifestPath)
	}
	return uniqueURLs, nil
}

// isPlannerLocalPortURL 判断是否为需要清理的本机显式端口 HTTP 地址。
func isPlannerLocalPortURL(address string) bool {
	if address == "http://127.0.0.1:*/*" || address == "http://localhost:*/*" {
		return false
	}
	parsedURL, err := url.Parse(address)
	if err != nil || !strings.EqualFold(parsedURL.Scheme, "http") || parsedURL.Port() == "" {
		return false
	}
	hostname := strings.ToLower(parsedURL.Hostname())
	return hostname == "127.0.0.1" || hostname == "localhost"
}

// syncBetterGIJSHTTPPermissions 仅开启 BetterGI 配置中已有且为 false 的 JS HTTP 权限字段。
func syncBetterGIJSHTTPPermissions(bgiRoot string, logf func(string, ...any)) error {
	configPath, err := userpath.Path(bgiRoot, "config.json")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(configPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取 BetterGI 配置 %s 失败：%w", configPath, err)
	}
	// 两层对象均保留原始 JSON 值，避免修改未知字段或损失大整数精度。
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &doc); err != nil {
		return fmt.Errorf("解析 BetterGI 配置 %s 失败：%w", configPath, err)
	}
	changed := false
	for _, configKey := range []string{"scriptConfig", "ScriptConfig"} {
		var scriptConfig map[string]json.RawMessage
		if err := json.Unmarshal(doc[configKey], &scriptConfig); err != nil {
			continue
		}
		configChanged := false
		for _, field := range []string{"enableJsHttp", "EnableJsHttp", "allowJsHttp", "AllowJsHttp", "enableHttp", "EnableHttp"} {
			// 严格匹配布尔 false，缺失、null 或其他类型都原样保留。
			if bytes.Equal(bytes.TrimSpace(scriptConfig[field]), []byte("false")) {
				scriptConfig[field] = json.RawMessage("true")
				configChanged = true
			}
		}
		if configChanged {
			encodedConfig, err := json.Marshal(scriptConfig)
			if err != nil {
				return fmt.Errorf("序列化 BetterGI 脚本权限 %s 失败：%w", configPath, err)
			}
			doc[configKey] = encodedConfig
			changed = true
		}
	}
	if !changed {
		return nil
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 BetterGI 配置 %s 失败：%w", configPath, err)
	}
	encoded = append(encoded, '\n')
	if bytes.Equal(raw, encoded) {
		return nil
	}
	if err := userpath.WriteFilePreserveHardlink(configPath, encoded, 0644); err != nil {
		return err
	}
	if logf != nil {
		logf("已更新 BetterGI JS HTTP 权限：%s", configPath)
	}
	return nil
}

// isPlannerScript 判断脚本目录名或清单名称是否属于 ABGI 每日智能规划。
func isPlannerScript(folderName, displayName string) bool {
	if strings.EqualFold(folderName, bgiPlannerFolderName) {
		return true
	}
	return displayName == bgiPlannerDisplayName || displayName == bgiPlannerLegacyDisplayName
}

// findPlannerScriptDirs 读取 BetterGI JS 脚本根目录下的一级清单并收集匹配脚本目录。
func findPlannerScriptDirs(jsRoot string) ([]string, error) {
	entries, err := os.ReadDir(jsRoot)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(jsRoot, entry.Name())
		manifestPath := filepath.Join(dir, "manifest.json")
		var manifest struct {
			Name string `json:"name"`
		}
		if raw, readErr := os.ReadFile(manifestPath); readErr == nil {
			_ = json.Unmarshal(raw, &manifest)
		}
		if isPlannerScript(entry.Name(), manifest.Name) {
			dirs = append(dirs, dir)
		}
	}
	return dirs, nil
}

// syncScriptGroupsPlannerAuth 同步已有 BetterGI 配置组中望月脚本的 ABGI 地址、密钥与 HTTP 白名单哈希。
func syncScriptGroupsPlannerAuth(bgiRoot, baseURL, apiKey, httpHash string, logf func(string, ...any)) error {
	groupRoot, err := userpath.Path(bgiRoot, "ScriptGroup")
	if err != nil {
		return err
	}
	info, err := os.Stat(groupRoot)
	if err != nil || !info.IsDir() {
		return nil
	}
	var errs []string
	if err := filepath.WalkDir(groupRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".json") {
			return nil
		}
		if err := updateSingleScriptGroupAuth(path, baseURL, apiKey, httpHash, logf); err != nil {
			errs = append(errs, err.Error())
		}
		return nil
	}); err != nil {
		return err
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "；"))
	}
	return nil
}

// updateSingleScriptGroupAuth 仅更新包含规划脚本的配置组，并保留原有 JSON 字段大小写风格。
func updateSingleScriptGroupAuth(groupPath, baseURL, apiKey, httpHash string, logf func(string, ...any)) error {
	raw, err := os.ReadFile(groupPath)
	if err != nil {
		return fmt.Errorf("读取配置组 %s 失败：%w", groupPath, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	projectsValue, _, ok := mapValueWithStyle(doc, "projects", "Projects")
	if !ok {
		return nil
	}
	projects, ok := projectsValue.([]any)
	if !ok {
		return nil
	}
	changed := false
	hasPlannerProject := false
	for _, rawProject := range projects {
		project, ok := rawProject.(map[string]any)
		if !ok {
			continue
		}
		folderValue, _, _ := mapValueWithStyle(project, "folderName", "FolderName")
		nameValue, _, _ := mapValueWithStyle(project, "name", "Name")
		folderName, _ := folderValue.(string)
		name, _ := nameValue.(string)
		if !isPlannerScript(folderName, name) {
			continue
		}
		hasPlannerProject = true
		settingsValue, settingsKey, settingsExists := mapValueWithStyle(project, "jsScriptSettingsObject", "JsScriptSettingsObject")
		settingsObj, _ := settingsValue.(map[string]any)
		if settingsObj == nil {
			if !settingsExists {
				settingsKey = preferredJSONKey(project, "jsScriptSettingsObject", "JsScriptSettingsObject")
			}
			settingsObj = make(map[string]any)
			project[settingsKey] = settingsObj
			changed = true
		}
		curBaseURL, _ := settingsObj["abgiBaseUrl"].(string)
		if baseURL != "" && strings.TrimSpace(curBaseURL) == "" {
			settingsObj["abgiBaseUrl"] = baseURL
			changed = true
		}
		curApiKey, _ := settingsObj["abgiApiKey"].(string)
		if apiKey != "" && strings.TrimSpace(curApiKey) == "" {
			settingsObj["abgiApiKey"] = apiKey
			changed = true
		}
		curHTTPHashValue, httpHashKey, _ := mapValueWithStyle(project, "allowJsHTTPHash", "AllowJsHTTPHash")
		curHTTPHash, _ := curHTTPHashValue.(string)
		if curHTTPHash != httpHash {
			project[httpHashKey] = httpHash
			changed = true
		}
		if allowNotif, ok := project["allowJsNotification"].(bool); !ok || !allowNotif {
			if _, hasPascal := project["AllowJsNotification"]; hasPascal {
				project["AllowJsNotification"] = true
			} else {
				project["allowJsNotification"] = true
			}
			changed = true
		}
	}
	if hasPlannerProject && ensureGroupAutoFightSettings(doc) {
		changed = true
	}
	if !changed {
		return nil
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置组 %s 失败：%w", groupPath, err)
	}
	encoded = append(encoded, '\n')
	if err := userpath.WriteFilePreserveHardlink(groupPath, encoded, 0644); err != nil {
		return err
	}
	if logf != nil {
		logf("已更新 ABGI 每日智能规划配置组：%s", groupPath)
	}
	return nil
}

// mapValueWithStyle 同时读取 camelCase 和 PascalCase 字段，并返回文件中已有的键名。
func mapValueWithStyle(values map[string]any, camelKey, pascalKey string) (any, string, bool) {
	if value, ok := values[camelKey]; ok {
		return value, camelKey, true
	}
	if value, ok := values[pascalKey]; ok {
		return value, pascalKey, true
	}
	return nil, preferredJSONKey(values, camelKey, pascalKey), false
}

// preferredJSONKey 根据所在对象已存在的字段选择新增键名，避免混用两种大小写风格。
func preferredJSONKey(values map[string]any, camelKey, pascalKey string) string {
	if _, ok := values[camelKey]; ok {
		return camelKey
	}
	if _, ok := values[pascalKey]; ok {
		return pascalKey
	}
	for key := range values {
		if key != "" && key[:1] == strings.ToLower(key[:1]) {
			return camelKey
		}
	}
	return pascalKey
}

func firstMapKey(doc map[string]any, keys ...string) (map[string]any, bool) {
	for _, k := range keys {
		if m, ok := doc[k].(map[string]any); ok {
			return m, true
		}
	}
	return nil, false
}

func ensureBoolKey(m map[string]any, pascalKey, camelKey string) bool {
	if _, exists := m[camelKey]; exists {
		if v, ok := m[camelKey].(bool); !ok || !v {
			m[camelKey] = true
			return true
		}
		return false
	}
	if _, exists := m[pascalKey]; exists {
		if v, ok := m[pascalKey].(bool); !ok || !v {
			m[pascalKey] = true
			return true
		}
		return false
	}
	m[camelKey] = true
	return true
}

func ensureGroupAutoFightSettings(doc map[string]any) bool {
	cfg, ok := firstMapKey(doc, "Config", "config")
	if !ok {
		return false
	}
	pathingCfg, ok := firstMapKey(cfg, "PathingConfig", "pathingConfig")
	if !ok {
		return false
	}
	fightCfg, ok := firstMapKey(pathingCfg, "AutoFightConfig", "autoFightConfig")
	if !ok {
		return false
	}
	changed := ensureBoolKey(fightCfg, "FightFinishDetectEnabled", "fightFinishDetectEnabled")
	if ensureBoolKey(fightCfg, "PickDropsAfterFightEnabled", "pickDropsAfterFightEnabled") {
		changed = true
	}
	return changed
}

func sameStringSlice(raw any, target []string) bool {
	items, ok := raw.([]any)
	if !ok || len(items) != len(target) {
		return false
	}
	for i, item := range items {
		text, ok := item.(string)
		if !ok || text != target[i] {
			return false
		}
	}
	return true
}
