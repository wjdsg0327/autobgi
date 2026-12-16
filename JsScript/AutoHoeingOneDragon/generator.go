package AutoHoeingOneDragon // 提供 ABGI 原生生成锄地调试路线目录的服务。

import (
	"auto-bgi/bgipath" // 导入调试路线生成所需的标准库。
	"encoding/json"    // 解析配置组和脚本配置 JSON。
	"errors"           // 识别文件不存在和业务错误。
	"fmt"              // 构造生成结果和错误文本。
	"math"             // 计算路线效率和目标迭代值。
	"net/http"         // 返回生成参数业务错误状态码。
	"os"               // 读取路线并替换调试目录。
	"path/filepath"    // 安全拼接配置、路线和输出路径。
	"sort"             // 保证配置组、路线和输出顺序稳定。
	"strings"          // 处理配置文本、标签和路径。
	"time"             // 生成调试结果时间和临时目录名称。
) // 结束标准库导入。

const generatorRouteLimit = 10000 // 限制单次参与生成的路线数量。

const generatorRunRecordLimit = 7 // 与脚本保持最近七次运行记录限制。

const generatorEliteTargetReserve = 5 // 与脚本保持精英目标预留数量。

const generatorMonsterTargetReserve = 25 // 与脚本保持小怪目标预留数量。

const generatorEliteSelectionMargin = 2 // 与脚本保持精英单轮选择余量。

const generatorMonsterSelectionMargin = 5 // 与脚本保持小怪单轮选择余量。

const generatorMaxIterations = 100 // 与脚本保持目标迭代上限。

const generatorEliteToleranceDivisor = 20 // 与脚本保持精英容差除数。

const generatorMonsterToleranceDivisor = 4 // 与脚本保持小怪容差除数。

type GeneratorField struct { // 描述手动生成表单中的一个参数。
	Name    string `json:"name"`    // 返回参数名称。
	Label   string `json:"label"`   // 返回参数中文标签。
	Type    string `json:"type"`    // 返回 input、checkbox 或 textarea。
	Default any    `json:"default"` // 返回脚本默认值。
} // 结束生成参数定义。

type GeneratorProjectOption struct { // 描述配置组中的锄地 JS 项目。
	ArrayPosition int                    `json:"arrayPosition"` // 返回 projects 数组位置。
	Index         int                    `json:"index"`         // 返回 BetterGI 原始项目索引。
	Name          string                 `json:"name"`          // 返回项目名称。
	AccountName   string                 `json:"accountName"`   // 返回项目配置中的账户名称。
	Settings      map[string]interface{} `json:"settings"`      // 返回路线选择相关配置。
} // 结束配置组项目定义。

type GeneratorGroupOption struct { // 描述一个可关联的 BetterGI 配置组。
	GroupName string                   `json:"groupName"` // 返回配置组名称。
	Projects  []GeneratorProjectOption `json:"projects"`  // 返回其中的锄地 JS 项目。
} // 结束配置组选项定义。

type GeneratorOptions struct { // 描述生成器初始化所需选项。
	Groups   []GeneratorGroupOption `json:"groups"`   // 返回可选配置组。
	Defaults map[string]interface{} `json:"defaults"` // 返回脚本默认参数。
	Fields   []GeneratorField       `json:"fields"`   // 返回手动表单字段定义。
} // 结束生成器选项定义。

type GeneratorRequest struct { // 描述调试路线生成请求。
	Mode          string                 `json:"mode"`          // 返回 group 或 manual。
	GroupName     string                 `json:"groupName"`     // 返回关联配置组名称。
	ArrayPosition int                    `json:"arrayPosition"` // 返回 JS 项目数组位置。
	AccountName   string                 `json:"accountName"`   // 返回手动模式账户名称。
	Settings      map[string]interface{} `json:"settings"`      // 返回手动模式参数。
} // 结束生成请求定义。

type GeneratorSummary struct { // 描述本次生成的路线统计。
	TotalRoutes      int     `json:"totalRoutes"`      // 返回选中路线总数。
	EliteCount       int     `json:"eliteCount"`       // 返回选中精英数量。
	MonsterCount     int     `json:"monsterCount"`     // 返回选中小怪数量。
	ExpectedMora     float64 `json:"expectedMora"`     // 返回选中路线预计摩拉。
	ExpectedDuration float64 `json:"expectedDuration"` // 返回选中路线预计耗时。
} // 结束生成统计定义。

type GeneratorResult struct { // 描述调试路线生成结果。
	DebugSelection DebugSelection   `json:"debugSelection"` // 返回新的调试结果范围。
	Summary        GeneratorSummary `json:"summary"`        // 返回新的调试统计。
	Warnings       []string         `json:"warnings"`       // 返回非阻断解析警告。
	InputTime      int64            `json:"inputTime"`      // 返回本次读取输入快照的毫秒时间。
} // 结束生成结果定义。

type generatorGroupFile struct { // 保存配置组文件中需要读取的字段。
	Name     string                 `json:"name"`     // 读取配置组名称。
	Projects []generatorProjectFile `json:"projects"` // 读取配置组项目。
} // 结束配置组文件定义。

type generatorProjectFile struct { // 保存配置组中一个项目的字段。
	Name                   string                 `json:"name"`                   // 读取项目名称。
	FolderName             string                 `json:"folderName"`             // 读取脚本文件夹名称。
	Index                  int                    `json:"index"`                  // 读取 BetterGI 原始索引。
	Type                   string                 `json:"type"`                   // 读取项目类型。
	JsScriptSettingsObject map[string]interface{} `json:"jsScriptSettingsObject"` // 读取脚本参数。
} // 结束配置组项目定义。

type generatorSettings struct { // 保存算法需要的规范化配置。
	AccountName             string                 // 保存记录账户名称。
	GroupIndex              string                 // 保存脚本执行组选择。
	TargetEliteNum          float64                // 保存目标精英数量。
	TargetMonsterNum        float64                // 保存目标小怪数量。
	PriorityTags            []string               // 保存优先标签。
	ExcludeTags             []string               // 保存排除标签。
	EfficiencyIndex         float64                // 保存摩拉和耗时权衡系数。
	CuriosityFactor         float64                // 保存好奇系数。
	IgnoreRate              float64                // 保存精英忽略比例。
	DisableSelfOptimization bool                   // 保存自我优化开关。
	PickupMode              string                 // 保存拾取模式。
	SortMode                string                 // 保存最终路线排序模式。
	GroupTags               [10][]string           // 保存路径组二至十标签。
	Raw                     map[string]interface{} // 保存原始配置供汇总展示。
} // 结束规范化配置定义。

type generatorCandidate struct { // 保存一条候选路线的算法状态。
	Path          routePath // 保存静态路线元数据。
	Time          float64   // 保存算法预计耗时。
	Ordinary      float64   // 保存脚本算法中的普通怪数量。
	Elite         float64   // 保存脚本算法中的精英怪数量。
	OriginalElite float64   // 保存忽略比例处理前精英数量。
	MoraOrdinary  float64   // 保存普通怪预计摩拉。
	MoraElite     float64   // 保存精英怪预计摩拉。
	Tags          []string  // 保存脚本动态标签。
	Available     bool      // 保存是否允许参与路线选择。
	Prioritized   bool      // 保存是否为优先路线。
	E1            float64   // 保存精英效率指标。
	E2            float64   // 保存小怪效率指标。
	Selected      bool      // 保存是否被算法选中。
	Group         int       // 保存最终执行组编号。
} // 结束候选路线定义。

func generatorFields() []GeneratorField { // 返回手动模式字段定义。
	return []GeneratorField{ // 按脚本设置顺序返回路线选择字段。
		{Name: "accountName", Label: "账户名称", Type: "input", Default: "默认账户"},                 // 返回账户字段。
		{Name: "targetEliteNum", Label: "目标精英数量", Type: "input", Default: "400"},             // 返回精英目标字段。
		{Name: "targetMonsterNum", Label: "目标小怪数量", Type: "input", Default: "2000"},          // 返回小怪目标字段。
		{Name: "priorityTags", Label: "优先关键词", Type: "input", Default: ""},                   // 返回优先标签字段。
		{Name: "excludeTags", Label: "排除关键词", Type: "input", Default: "蕈兽，传奇，狭窄地形"},          // 返回排除标签字段。
		{Name: "efficiencyIndex", Label: "摩拉/耗时权衡因数", Type: "input", Default: "0.25"},        // 返回效率字段。
		{Name: "curiosityFactor", Label: "好奇系数", Type: "input", Default: "0"},                // 返回好奇系数字段。
		{Name: "ignoreRate", Label: "忽略比例", Type: "input", Default: "-1"},                    // 返回忽略比例字段。
		{Name: "disableSelfOptimization", Label: "禁用自我优化", Type: "checkbox", Default: false}, // 返回自我优化字段。
		{Name: "tagsForGroup2", Label: "路径组二标签", Type: "input", Default: ""},                 // 返回组二标签字段。
		{Name: "tagsForGroup3", Label: "路径组三标签", Type: "input", Default: ""},                 // 返回组三标签字段。
		{Name: "tagsForGroup4", Label: "路径组四标签", Type: "input", Default: ""},                 // 返回组四标签字段。
		{Name: "tagsForGroup5", Label: "路径组五标签", Type: "input", Default: ""},                 // 返回组五标签字段。
		{Name: "tagsForGroup6", Label: "路径组六标签", Type: "input", Default: ""},                 // 返回组六标签字段。
		{Name: "tagsForGroup7", Label: "路径组七标签", Type: "input", Default: ""},                 // 返回组七标签字段。
		{Name: "tagsForGroup8", Label: "路径组八标签", Type: "input", Default: ""},                 // 返回组八标签字段。
		{Name: "tagsForGroup9", Label: "路径组九标签", Type: "input", Default: ""},                 // 返回组九标签字段。
		{Name: "tagsForGroup10", Label: "路径组十标签", Type: "input", Default: ""},                // 返回组十标签字段。
	} // 结束字段定义。
} // 结束手动字段定义。

func generatorOptions(root string) (GeneratorOptions, error) { // 读取配置组选项和脚本默认参数。
	directory, err := scriptDirectoryForManagement(root) // 计算目标脚本目录。
	if err != nil {                                      // 检查 BetterGI 根目录。
		return GeneratorOptions{}, err // 返回根目录错误。
	} // 结束根目录检查。
	defaults, err := loadGeneratorDefaults(filepath.Join(directory, "settings.json")) // 读取脚本 settings 默认值。
	if err != nil {                                                                   // 检查默认值文件。
		return GeneratorOptions{}, fmt.Errorf("读取锄地脚本默认配置失败: %w", err) // 返回默认配置错误。
	} // 结束默认值读取。
	groupDirectory, err := bgipath.ResolveBetterGIUserSubpath(root, "ScriptGroup") // 解析关联配置组目录。
	if err != nil {
		return GeneratorOptions{}, fmt.Errorf("解析配置组目录失败: %w", err)
	}
	groups, err := listGeneratorGroups(groupDirectory, defaults) // 枚举关联配置组。
	if err != nil {                                              // 检查配置组目录。
		return GeneratorOptions{}, fmt.Errorf("读取配置组失败: %w", err) // 返回配置组错误。
	} // 结束配置组读取。
	return GeneratorOptions{Groups: groups, Defaults: defaults, Fields: generatorFields()}, nil // 返回生成器初始化数据。
} // 结束生成器选项读取。

func loadGeneratorDefaults(path string) (map[string]interface{}, error) { // 读取脚本 settings.json 的默认字段。
	data, err := readLimitedFile(path, dashboardMaxFileSize) // 按大小限制读取默认配置。
	if err != nil {                                          // 检查文件读取结果。
		return nil, err // 返回底层读取错误。
	} // 结束文件读取。
	var fields []struct { // 定义脚本设置字段结构。
		Name    string      `json:"name"`    // 读取字段名称。
		Default interface{} `json:"default"` // 读取字段默认值。
	} // 结束字段结构定义。
	if err := json.Unmarshal(data, &fields); err != nil { // 解析设置字段数组。
		return nil, fmt.Errorf("settings.json 格式无效: %w", err) // 返回设置格式错误。
	} // 结束字段解析。
	defaults := make(map[string]interface{}, len(fields)) // 创建默认值映射。
	for _, field := range fields {                        // 遍历脚本字段。
		if field.Name != "" && field.Default != nil { // 只保留有名称和默认值的字段。
			defaults[field.Name] = field.Default // 保存字段默认值。
		} // 结束默认值检查。
	} // 结束字段遍历。
	return defaults, nil // 返回默认值映射。
} // 结束默认配置读取。

func listGeneratorGroups(directory string, defaults map[string]interface{}) ([]GeneratorGroupOption, error) { // 枚举包含锄地脚本项目的配置组。
	groups := []GeneratorGroupOption{}    // 初始化配置组选项。
	entries, err := os.ReadDir(directory) // 读取配置组目录。
	if err != nil {                       // 检查配置组目录读取结果。
		if errors.Is(err, os.ErrNotExist) { // 缺少配置组目录时返回空列表。
			return groups, nil // 允许手动生成模式继续使用。
		} // 结束目录缺失处理。
		return groups, err // 返回其他目录错误。
	} // 结束目录读取。
	for _, entry := range entries { // 遍历配置组文件。
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" { // 只读取 JSON 配置组文件。
			continue // 跳过目录和其他文件。
		} // 结束文件类型过滤。
		path := filepath.Join(directory, entry.Name())           // 计算配置组文件路径。
		data, err := readLimitedFile(path, dashboardMaxFileSize) // 读取配置组 JSON。
		if err != nil {                                          // 检查配置组文件读取。
			continue // 单个损坏配置组不阻断其他选项。
		} // 结束文件读取检查。
		var document generatorGroupFile                         // 创建配置组文档。
		if err := json.Unmarshal(data, &document); err != nil { // 解析配置组 JSON。
			continue // 跳过损坏配置组。
		} // 结束配置组解析。
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))                  // 使用文件名作为可回读的配置组路径。
		option := GeneratorGroupOption{GroupName: name, Projects: []GeneratorProjectOption{}} // 初始化配置组选项。
		for position, project := range document.Projects {                                    // 遍历配置组项目。
			if project.FolderName != "AutoHoeingOneDragon" || strings.EqualFold(project.Type, "Pathing") { // 只接受锄地 Javascript 项目。
				continue // 跳过其他脚本和地图路线项目。
			} // 结束项目类型过滤。
			settings := cloneGeneratorMap(project.JsScriptSettingsObject) // 复制项目设置避免共享数据。
			if len(settings) == 0 {                                       // 配置组没有保存脚本设置时使用默认值。
				settings = cloneGeneratorMap(defaults) // 复制脚本默认设置。
			} // 结束默认设置回退。
			account := generatorString(settings["accountName"], "默认账户")                                                                                                                    // 读取配置组账户名称。
			option.Projects = append(option.Projects, GeneratorProjectOption{ArrayPosition: position, Index: project.Index, Name: project.Name, AccountName: account, Settings: settings}) // 收集锄地项目选项。
		} // 结束配置组项目遍历。
		if len(option.Projects) > 0 { // 只返回包含锄地项目的配置组。
			sort.Slice(option.Projects, func(i, j int) bool { return option.Projects[i].ArrayPosition < option.Projects[j].ArrayPosition }) // 稳定排序项目。
			groups = append(groups, option)                                                                                                 // 收集配置组。
		} // 结束配置组有效性检查。
	} // 结束配置组文件遍历。
	sort.Slice(groups, func(i, j int) bool { return groups[i].GroupName < groups[j].GroupName }) // 按名称稳定排序配置组。
	return groups, nil                                                                           // 返回配置组列表。
} // 结束配置组枚举。

func cloneGeneratorMap(values map[string]interface{}) map[string]interface{} { // 复制配置映射避免修改原始对象。
	result := make(map[string]interface{}, len(values)) // 创建结果映射。
	for key, value := range values {                    // 遍历输入字段。
		result[key] = value // 保存字段值。
	} // 结束字段复制。
	return result // 返回复制后的映射。
} // 结束配置映射复制。

func resolveGeneratorProject(root string, request GeneratorRequest, defaults map[string]interface{}) (map[string]interface{}, error) { // 根据请求解析配置组或手动参数。
	settings := cloneGeneratorMap(defaults)                          // 以脚本默认值作为基础。
	if strings.EqualFold(strings.TrimSpace(request.Mode), "group") { // 处理配置组生成模式。
		groupPath, err := resolveGeneratorGroupPath(root, request.GroupName) // 计算安全配置组路径。
		if err != nil {                                                      // 检查配置组路径。
			return nil, err // 返回配置组参数错误。
		} // 结束配置组路径检查。
		data, err := readLimitedFile(groupPath, dashboardMaxFileSize) // 读取配置组文件。
		if err != nil {                                               // 检查配置组文件读取。
			return nil, fmt.Errorf("读取配置组失败: %w", err) // 返回配置组读取错误。
		} // 结束配置组文件读取。
		var document generatorGroupFile                         // 创建配置组文档。
		if err := json.Unmarshal(data, &document); err != nil { // 解析配置组文档。
			return nil, fmt.Errorf("配置组 JSON 无效: %w", err) // 返回配置组格式错误。
		} // 结束配置组解析。
		if request.ArrayPosition < 0 || request.ArrayPosition >= len(document.Projects) { // 校验项目数组位置。
			return nil, newHoeingManagementError(http.StatusBadRequest, "配置组中的锄地脚本项目不存在") // 返回项目缺失错误。
		} // 结束项目位置校验。
		project := document.Projects[request.ArrayPosition]                                            // 读取选中的脚本项目。
		if project.FolderName != "AutoHoeingOneDragon" || strings.EqualFold(project.Type, "Pathing") { // 再次校验项目类型。
			return nil, newHoeingManagementError(http.StatusBadRequest, "选中的项目不是锄地一条龙脚本") // 返回项目类型错误。
		} // 结束项目类型校验。
		for key, value := range project.JsScriptSettingsObject { // 使用配置组项目设置覆盖默认值。
			settings[key] = value // 保存配置组字段。
		} // 结束配置组设置覆盖。
		account := generatorString(settings["accountName"], "默认账户")   // 确定配置组账户名称。
		if err := validateGeneratorAccountName(account); err != nil { // 校验配置组账户名不能改变记录目录。
			return nil, err // 返回账户参数错误。
		} // 结束配置组账户名校验。
		groupIndex := generatorString(settings["groupIndex"], "路径组一") // 确定脚本路径组选择。
		if groupIndex != "路径组一" {                                     // 复刻脚本其他路径组读取持久化路线配置的行为。
			persistedPath := filepath.Join(mustScriptDirectory(root), "settings", account+".json")              // 计算账户路线配置文件路径。
			persisted := map[string]interface{}{}                                                               // 初始化持久化配置。
			if persistedData, readErr := readLimitedFile(persistedPath, dashboardMaxFileSize); readErr == nil { // 读取已有持久化路线配置。
				if json.Unmarshal(persistedData, &persisted) == nil { // 解析持久化路线配置。
					for key, value := range persisted { // 用脚本持久化字段覆盖配置组路线选择字段。
						settings[key] = value // 保存持久化字段。
					} // 结束持久化字段覆盖。
				} // 结束持久化配置解析。
			} // 结束持久化文件读取。
		} // 结束非路径组一处理。
		return settings, nil // 返回配置组优先的算法参数。
	} // 结束配置组模式。
	if strings.TrimSpace(request.Mode) != "" && !strings.EqualFold(strings.TrimSpace(request.Mode), "manual") { // 拒绝未知生成模式。
		return nil, newHoeingManagementError(http.StatusBadRequest, "生成模式无效") // 返回模式参数错误。
	} // 结束模式校验。
	for key, value := range request.Settings { // 手动模式使用网页参数覆盖默认值。
		settings[key] = value // 保存手动字段。
	} // 结束手动参数覆盖。
	if strings.TrimSpace(request.AccountName) != "" { // 请求显式提供账户时覆盖表单字段。
		settings["accountName"] = strings.TrimSpace(request.AccountName) // 保存请求账户名称。
	} // 结束账户覆盖。
	if err := validateGeneratorAccountName(generatorString(settings["accountName"], "默认账户")); err != nil { // 校验手动模式账户名安全性。
		return nil, err // 返回账户参数错误。
	} // 结束手动账户名校验。
	return settings, nil // 返回手动模式算法参数。
} // 结束生成参数解析。

func resolveGeneratorGroupPath(root, name string) (string, error) { // 计算配置组 JSON 安全路径。
	if strings.TrimSpace(name) == "" || strings.ContainsRune(name, 0) { // 拒绝空名称和控制字符。
		return "", newHoeingManagementError(http.StatusBadRequest, "配置组名称无效") // 返回配置组参数错误。
	} // 结束名称校验。
	base, err := bgipath.ResolveBetterGIUserSubpath(root, "ScriptGroup") // 计算配置组根目录。
	if err != nil {
		return "", fmt.Errorf("解析配置组目录失败: %w", err)
	}
	cleaned := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(name, "\\", "/")))                                               // 规范配置组相对路径。
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) || filepath.IsAbs(cleaned) { // 拒绝路径穿越。
		return "", newHoeingManagementError(http.StatusBadRequest, "配置组路径无效") // 返回路径错误。
	} // 结束路径越界检查。
	return filepath.Join(base, cleaned+".json"), nil // 返回配置组 JSON 路径。
} // 结束配置组路径解析。

func mustScriptDirectory(root string) string { // 获取已校验的脚本目录。
	directory, _ := scriptDirectoryForManagement(root) // 根目录已经由主流程校验。
	return directory                                   // 返回脚本目录。
} // 结束脚本目录获取。

func validateGeneratorAccountName(name string) error { // 校验生成器账户名只能作为单个文件名使用。
	trimmed := strings.TrimSpace(name)                                                                                                                                // 清理账户名两侧空白。
	if trimmed == "" || trimmed != name || strings.ContainsRune(name, 0) || strings.ContainsAny(name, `/\\`) || filepath.IsAbs(name) || name == "." || name == ".." { // 拒绝空值、控制字符、路径分隔符和绝对路径。
		return newHoeingManagementError(http.StatusBadRequest, "生成账户名无效") // 返回账户参数错误。
	} // 结束账户名安全校验。
	return nil // 返回账户名校验通过。
} // 结束生成器账户名校验。

func generatorString(value interface{}, fallback string) string { // 将配置值转换为字符串并提供默认值。
	if text, ok := value.(string); ok && strings.TrimSpace(text) != "" { // 处理字符串配置。
		return strings.TrimSpace(text) // 返回清理后的字符串。
	} // 结束字符串配置处理。
	return fallback // 返回默认字符串。
} // 结束字符串转换。

func generatorFloat(value interface{}, fallback float64) float64 { // 将配置值转换为浮点数。
	switch typed := value.(type) { // 按 JSON 解码后的类型处理数值。
	case float64: // 处理 JSON 数字。
		return typed // 返回数字。
	case float32: // 处理浮点类型。
		return float64(typed) // 转换为 float64。
	case int: // 处理整型配置。
		return float64(typed) // 转换为 float64。
	case string: // 处理脚本常见的数字字符串。
		var parsed float64                                                             // 准备解析数字字符串。
		if _, err := fmt.Sscanf(strings.TrimSpace(typed), "%f", &parsed); err == nil { // 解析数字字符串。
			return parsed // 返回解析结果。
		} // 结束字符串解析。
	} // 结束类型处理。
	return fallback // 返回默认数值。
} // 结束浮点转换。

func generatorBool(value interface{}, fallback bool) bool { // 将配置值转换为布尔值。
	if typed, ok := value.(bool); ok { // 处理 JSON 布尔值。
		return typed // 返回布尔值。
	} // 结束布尔值处理。
	if text, ok := value.(string); ok { // 处理字符串布尔值。
		return strings.EqualFold(strings.TrimSpace(text), "true") // 按脚本常见文本规则解析。
	} // 结束字符串处理。
	return fallback // 返回默认布尔值。
} // 结束布尔转换。

func generatorTags(value interface{}) []string { // 将中文逗号标签配置转换为数组。
	text := generatorString(value, "")        // 读取标签文本。
	text = strings.ReplaceAll(text, ",", "，") // 兼容英文逗号输入。
	parts := strings.Split(text, "，")         // 按脚本中文逗号拆分。
	result := []string{}                      // 初始化标签数组。
	seen := map[string]struct{}{}             // 建立去重索引。
	for _, part := range parts {              // 遍历标签文本。
		part = strings.TrimSpace(part) // 清理标签空白。
		if part == "" {                // 跳过空标签。
			continue // 继续下一个标签。
		} // 结束空标签处理。
		if _, exists := seen[part]; exists { // 跳过重复标签。
			continue // 保持脚本去重行为。
		} // 结束重复检查。
		seen[part] = struct{}{}       // 记录标签。
		result = append(result, part) // 收集标签。
	} // 结束标签遍历。
	return result // 返回标签数组。
} // 结束标签转换。

func normalizeGeneratorSettings(values map[string]interface{}) generatorSettings { // 将原始配置转换为算法配置。
	settings := generatorSettings{AccountName: generatorString(values["accountName"], "默认账户"), GroupIndex: generatorString(values["groupIndex"], "路径组一"), TargetEliteNum: generatorFloat(values["targetEliteNum"], 400), TargetMonsterNum: generatorFloat(values["targetMonsterNum"], 2000), PriorityTags: generatorTags(values["priorityTags"]), ExcludeTags: generatorTags(values["excludeTags"]), EfficiencyIndex: generatorFloat(values["efficiencyIndex"], 0.25), CuriosityFactor: generatorFloat(values["curiosityFactor"], 0), IgnoreRate: generatorFloat(values["ignoreRate"], -1), DisableSelfOptimization: generatorBool(values["disableSelfOptimization"], false), PickupMode: generatorString(values["pickup_Mode"], "模板匹配拾取，拾取狗粮和怪物材料"), SortMode: generatorString(values["sortMode"], "原文件顺序"), Raw: cloneGeneratorMap(values)} // 读取全部算法字段。
	if settings.TargetEliteNum == 0 {                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         // 复刻脚本目标精英为零时使用默认值。
		settings.TargetEliteNum = 400 // 使用脚本默认精英目标。
	} // 结束精英目标处理。
	if settings.TargetMonsterNum < 0 { // 拒绝负的小怪目标。
		settings.TargetMonsterNum = 0 // 将负数限制为零后再加脚本预留。
	} // 结束小怪目标处理。
	if settings.CuriosityFactor < 0 { // 限制好奇系数下界。
		settings.CuriosityFactor = 0 // 使用脚本下界。
	} // 结束好奇系数下界。
	if settings.CuriosityFactor > 1 { // 限制好奇系数上界。
		settings.CuriosityFactor = 1 // 使用脚本上界。
	} // 结束好奇系数上界。
	for group := 2; group <= 10; group++ { // 读取路径组二至十标签。
		settings.GroupTags[group-1] = generatorTags(values[fmt.Sprintf("tagsForGroup%d", group)]) // 保存对应执行组标签。
	} // 结束执行组标签读取。
	if !strings.Contains(settings.PickupMode, "模板匹配") { // 复刻脚本非模板拾取时排除沙暴路线行为。
		settings.ExcludeTags = append(settings.ExcludeTags, "沙暴") // 追加沙暴排除标签。
	} // 结束拾取模式兼容处理。
	return settings // 返回规范化配置。
} // 结束算法配置转换。

func generateDebugRoutes(root string, request GeneratorRequest) (GeneratorResult, error) { // 执行一次完整的 ABGI 原生调试路线生成。
	options, err := generatorOptions(root) // 读取脚本默认值和配置组选项。
	if err != nil {                        // 检查生成选项读取结果。
		return GeneratorResult{}, err // 返回配置读取错误。
	} // 结束生成选项检查。
	rawSettings, err := resolveGeneratorProject(root, request, options.Defaults) // 解析配置组或手动参数。
	if err != nil {                                                              // 检查生成参数解析结果。
		return GeneratorResult{}, err // 返回生成参数错误。
	} // 结束生成参数解析检查。
	settings := normalizeGeneratorSettings(rawSettings) // 将参数规范化为算法配置。
	if settings.AccountName == "" {                     // 确保账户名称始终有值。
		settings.AccountName = "默认账户" // 使用脚本默认账户。
	} // 结束账户默认值处理。
	scriptDirectory, err := scriptDirectoryForManagement(root) // 计算目标脚本目录。
	if err != nil {                                            // 检查 BetterGI 根目录。
		return GeneratorResult{}, err // 返回根目录错误。
	} // 结束根目录检查。
	inputTime := time.Now().UnixMilli()                                                                   // 在读取路线、图鉴和记录前固定输入快照时间。
	monsterMap, warnings := loadMonsterInfo(filepath.Join(scriptDirectory, "assets", "monsterInfo.json")) // 读取怪物图鉴。
	paths, pathWarnings, err := loadPathDocuments(filepath.Join(scriptDirectory, "pathing"), monsterMap)  // 读取全部候选路线。
	if err != nil {                                                                                       // 检查候选路线目录读取。
		return GeneratorResult{}, fmt.Errorf("读取候选路线失败: %w", err) // 返回路线目录错误。
	} // 结束候选路线读取检查。
	warnings = append(warnings, pathWarnings...) // 合并候选路线解析警告。
	records := map[string]routeRecord{}          // 初始化账户运行记录。
	if settings.AccountName != "" {              // 有账户时读取历史记录。
		records, err = loadRecords(filepath.Join(scriptDirectory, "records", settings.AccountName+".json"), &warnings) // 读取账户历史记录。
		if err != nil && !errors.Is(err, os.ErrNotExist) {                                                             // 非缺失错误需要保留警告但不阻断算法。
			warnings = append(warnings, fmt.Sprintf("读取账户运行记录失败: %v", err)) // 保存运行记录警告。
			records = map[string]routeRecord{}                              // 使用空记录继续生成。
		} // 结束运行记录读取。
	} // 结束账户记录处理。
	candidates := generatorBuildCandidates(paths, records, monsterMap, settings) // 将路线元数据转换为算法候选。
	if len(candidates) == 0 {                                                    // 没有候选路线时拒绝覆盖旧结果。
		return GeneratorResult{}, newHoeingManagementError(http.StatusUnprocessableEntity, "没有可用于生成调试结果的路线") // 返回空路线错误。
	} // 结束候选路线检查。
	selected, summary := generatorSelectRoutes(candidates, settings) // 按脚本算法选择路线和分组。
	if len(selected) == 0 {                                          // 算法没有选出路线时拒绝覆盖旧结果。
		return GeneratorResult{}, newHoeingManagementError(http.StatusUnprocessableEntity, "当前参数没有选出任何路线，请检查目标和排除条件") // 返回选择为空错误。
	} // 结束选中路线检查。
	selection, err := writeGeneratedDebugResult(scriptDirectory, selected, settings, summary) // 原子写入新的调试目录。
	if err != nil {                                                                           // 检查调试结果写入。
		return GeneratorResult{}, err // 返回写入错误。
	} // 结束调试结果写入检查。
	return GeneratorResult{DebugSelection: selection, Summary: summary, Warnings: warnings, InputTime: inputTime}, nil // 返回生成统计、警告和输入时间。
} // 结束调试路线生成。

func generatorBuildCandidates(paths []routePath, records map[string]routeRecord, monsterMap map[string]monsterInfo, settings generatorSettings) []generatorCandidate { // 构造脚本算法候选路线。
	result := make([]generatorCandidate, 0, len(paths)) // 初始化候选数组。
	for _, path := range paths {                        // 遍历全部静态路线。
		candidate := generatorCandidate{Path: path, Time: path.ExpectedDuration, Tags: uniqueStrings(path.Tags), Available: true} // 初始化候选路线。
		if candidate.Time <= 0 {                                                                                                  // 兼容描述缺少预计时间。
			candidate.Time = 60 // 使用脚本默认路线耗时。
		} // 结束耗时默认处理。
		if record, ok := records[path.FileName]; ok { // 读取该路线历史记录。
			candidate.Time = generatorOptimizedTime(candidate.Time, record.Records, settings) // 复刻脚本自我优化耗时。
		} else if !settings.DisableSelfOptimization { // 脚本初始化缺少记录时也会生成补齐样本。
			candidate.Time = generatorOptimizedTime(candidate.Time, nil, settings) // 使用默认样本计算好奇系数。
		} // 结束耗时优化处理。
		for _, monster := range path.Monsters { // 遍历路线怪物。
			info, ok := monsterMap[monster.Name] // 查询怪物图鉴。
			if ok {                              // 图鉴存在时复制脚本动态标签。
				candidate.Tags = append(candidate.Tags, info.Tags...) // 添加怪物标签。
				if info.MoraRate > 1 {                                // 高倍率怪物添加高收益标签。
					candidate.Tags = append(candidate.Tags, "高收益") // 添加高收益标签。
					if info.Type == "精英" {                         // 高倍率精英添加精英高收益标签。
						candidate.Tags = append(candidate.Tags, "精英高收益") // 添加精英高收益标签。
					} // 结束精英高收益判断。
				} // 结束高收益标签处理。
			} // 结束图鉴标签处理。
			if monster.Type == "普通" { // 累计普通怪数量和收益。
				candidate.Ordinary += float64(monster.Count)   // 累加普通怪数量。
				candidate.MoraOrdinary += monster.ExpectedMora // 累加普通怪收益。
			} else if monster.Type == "精英" { // 累计精英数量和收益。
				candidate.Elite += float64(monster.Count)         // 累加精英怪数量。
				candidate.OriginalElite += float64(monster.Count) // 保存原始精英数量。
				candidate.MoraElite += monster.ExpectedMora       // 累加精英怪收益。
			} // 结束怪物类型统计。
		} // 结束怪物遍历。
		candidate.Tags = uniqueStrings(candidate.Tags)                                                                                                                                         // 复刻脚本去重标签。
		if settings.IgnoreRate >= 0 && candidate.Elite > 0 && !generatorHasAnyTag(candidate.Tags, []string{"精英高收益", "高危", "传奇"}) && candidate.Ordinary/candidate.Elite > settings.IgnoreRate { // 复刻脚本忽略比例。
			candidate.Elite = 0     // 忽略该路线中的精英数量。
			candidate.MoraElite = 0 // 忽略该路线中的精英收益。
		} // 结束忽略比例处理。
		textToMatch := path.Key + " " + path.Description           // 构造脚本标签匹配文本。
		for group := 1; group < len(settings.GroupTags); group++ { // 检查路径组二至十标签。
			for _, tag := range settings.GroupTags[group] { // 遍历当前分组标签。
				if strings.Contains(textToMatch, tag) { // 脚本按路径和描述包含关系添加标签。
					candidate.Tags = append(candidate.Tags, tag) // 保存分组标签。
				} // 结束标签包含判断。
			} // 结束当前组标签遍历。
		} // 结束分组标签处理。
		candidate.Tags = uniqueStrings(candidate.Tags)                                // 再次去重动态标签。
		candidate.Available = !generatorMatchesAny(candidate, settings.ExcludeTags)   // 按脚本排除词设置可用状态。
		candidate.Prioritized = generatorMatchesAny(candidate, settings.PriorityTags) // 按脚本优先词设置优先状态。
		result = append(result, candidate)                                            // 收集候选路线。
	} // 结束静态路线遍历。
	if len(result) > generatorRouteLimit { // 限制异常大量路线输入。
		result = result[:generatorRouteLimit] // 截断到安全上限。
	} // 结束路线数量限制。
	return result // 返回算法候选路线。
} // 结束候选路线构造。

func generatorOptimizedTime(defaultTime float64, values []json.RawMessage, settings generatorSettings) float64 { // 复刻脚本最近运行耗时优化。
	if settings.DisableSelfOptimization { // 禁用自我优化时保留描述耗时。
		return defaultTime // 返回原始预计耗时。
	} // 结束禁用优化处理。
	raw := []float64{}             // 初始化有效样本数组。
	for _, value := range values { // 遍历历史耗时样本。
		parsed, ok := rawFloat(value) // 兼容数字和数字字符串。
		if ok && parsed > 0 {         // 只保留有效正数样本。
			raw = append(raw, parsed) // 收集有效样本。
		} // 结束样本检查。
	} // 结束历史样本遍历。
	pool := make([]float64, generatorRunRecordLimit) // 创建脚本固定长度样本池。
	for index := range pool {                        // 填充样本池。
		if index < len(raw) { // 有历史样本时优先使用历史值。
			pool[index] = raw[index] // 保存历史耗时。
		} else { // 历史样本不足时使用好奇系数补齐值。
			pool[index] = defaultTime * (1 - settings.CuriosityFactor) // 复刻脚本补齐公式。
		} // 结束样本池填充。
	} // 结束样本池遍历。
	maxIndex, minIndex := 0, 0 // 初始化最大最小样本位置。
	for index := range pool {  // 查找最大最小样本。
		if pool[index] > pool[maxIndex] { // 更新最大值位置。
			maxIndex = index // 保存最大值位置。
		} // 结束最大值比较。
		if pool[index] < pool[minIndex] { // 更新最小值位置。
			minIndex = index // 保存最小值位置。
		} // 结束最小值比较。
	} // 结束最大最小查找。
	filtered := append([]float64{}, pool...)                         // 复制样本池用于删除极值。
	filtered = append(filtered[:maxIndex], filtered[maxIndex+1:]...) // 删除一次最大值。
	if minIndex == maxIndex {                                        // 最大值删除位置影响最小值位置时重新查找。
		minIndex = 0 // 从剩余样本首项重新开始查找。
	} else if minIndex > maxIndex { // 最大值位于最小值前时调整索引。
		minIndex-- // 修正最小值索引。
	} // 结束最小值索引调整。
	if len(filtered) > 0 { // 确保仍有样本可删除。
		filtered = append(filtered[:minIndex], filtered[minIndex+1:]...) // 删除一次最小值。
	} // 结束最小值删除。
	if len(filtered) == 0 { // 兼容异常样本池。
		return defaultTime // 返回原始预计耗时。
	} // 结束空样本处理。
	total := 0.0                     // 初始化样本总和。
	for _, value := range filtered { // 累加剩余样本。
		total += value // 更新样本总和。
	} // 结束样本求和。
	return total / float64(len(filtered)) // 返回脚本削峰填谷平均耗时。
} // 结束耗时优化。

func generatorHasAnyTag(tags []string, wanted []string) bool { // 检查路线是否包含任一保护标签。
	for _, item := range wanted { // 遍历保护标签。
		for _, tag := range tags { // 遍历路线标签。
			if tag == item { // 精确匹配脚本保护标签。
				return true // 返回存在保护标签。
			} // 结束标签匹配。
		} // 结束路线标签遍历。
	} // 结束保护标签遍历。
	return false // 返回没有保护标签。
} // 结束保护标签判断。

func generatorMatchesAny(candidate generatorCandidate, keywords []string) bool { // 检查路线是否命中任一关键词。
	for _, keyword := range keywords { // 遍历关键词。
		if keyword == "" { // 跳过空关键词。
			continue // 继续下一个关键词。
		} // 结束空关键词处理。
		if strings.Contains(candidate.Path.Key, keyword) { // 严格复刻脚本，仅检查路线完整路径文本。
			return true // 返回文本命中。
		} // 结束文本匹配。
		for _, tag := range candidate.Tags { // 检查路线动态标签。
			if strings.Contains(tag, keyword) { // 复刻脚本标签包含匹配。
				return true // 返回标签命中。
			} // 结束标签匹配。
		} // 结束标签遍历。
		for _, monster := range candidate.Path.Monsters { // 检查路线怪物名称。
			if strings.Contains(monster.Name, keyword) { // 复刻脚本怪物名称匹配。
				return true // 返回怪物命中。
			} // 结束怪物匹配。
		} // 结束怪物遍历。
	} // 结束关键词遍历。
	return false // 返回没有命中关键词。
} // 结束关键词匹配。

func generatorSelectRoutes(candidates []generatorCandidate, settings generatorSettings) ([]generatorCandidate, GeneratorSummary) { // 复刻脚本精英和小怪目标选择。
	targetElite := settings.TargetEliteNum + generatorEliteTargetReserve       // 加入脚本精英漏怪预留。
	targetMonster := settings.TargetMonsterNum + generatorMonsterTargetReserve // 加入脚本小怪漏怪预留。
	maxElite, minElite := math.Inf(-1), math.Inf(1)                            // 初始化精英效率范围。
	maxMonster, minMonster := math.Inf(-1), math.Inf(1)                        // 初始化小怪效率范围。
	for index := range candidates {                                            // 计算每条路线效率。
		candidate := &candidates[index] // 获取候选路线指针。
		if candidate.Elite > 0 {        // 计算有精英路线的 E1。
			candidate.E1 = (settings.EfficiencyIndex*candidate.MoraElite - candidate.Time) / candidate.Elite // 复刻脚本精英效率公式。
			maxElite = math.Max(maxElite, candidate.E1)                                                      // 更新精英最大效率。
			minElite = math.Min(minElite, candidate.E1)                                                      // 更新精英最小效率。
		} // 结束精英效率计算。
		if candidate.Ordinary > 0 { // 计算有小怪路线的 E2。
			candidate.E2 = (settings.EfficiencyIndex*candidate.MoraOrdinary - candidate.Time) / candidate.Ordinary // 复刻脚本小怪效率公式。
			maxMonster = math.Max(maxMonster, candidate.E2)                                                        // 更新小怪最大效率。
			minMonster = math.Min(minMonster, candidate.E2)                                                        // 更新小怪最小效率。
		} // 结束小怪效率计算。
	} // 结束效率计算。
	if math.IsInf(minElite, 1) { // 没有精英路线时提供稳定回退。
		minElite = -1 // 使用脚本等价的低优先级值。
		maxElite = 0  // 使用稳定最大效率值。
	} // 结束精英效率回退。
	if math.IsInf(minMonster, 1) { // 没有小怪路线时提供稳定回退。
		minMonster = -1 // 使用脚本等价的低优先级值。
		maxMonster = 0  // 使用稳定最大效率值。
	} // 结束小怪效率回退。
	for index := range candidates { // 调整零数量和优先路线效率。
		candidate := &candidates[index] // 获取候选路线指针。
		if candidate.Elite == 0 {       // 没有精英的路线降低 E1。
			candidate.E1 = minElite - 1 // 复刻脚本零精英回退。
		} // 结束零精英处理。
		if candidate.Ordinary == 0 { // 没有小怪的路线降低 E2。
			candidate.E2 = minMonster - 1 // 复刻脚本零小怪回退。
		} // 结束零小怪处理。
		if candidate.Prioritized { // 优先路线提升两个效率。
			candidate.E1 += maxElite - minElite + 2     // 提升精英效率。
			candidate.E2 += maxMonster - minMonster + 2 // 提升小怪效率。
		} // 结束优先路线提升。
	} // 结束效率调整。
	totalElite, totalMonster := 0.0, 0.0  // 初始化当前选择数量。
	nextTargetElite := targetElite        // 初始化迭代精英目标。
	selectElite := func(target float64) { // 定义脚本精英路线选择轮次。
		for index := range candidates { // 清除上一轮选择标记。
			candidates[index].Selected = false // 复刻脚本每轮重置选择。
		} // 结束选择标记清理。
		totalElite, totalMonster = 0, 0                                                                  // 重置当前数量。
		sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].E1 > candidates[j].E1 }) // 按 E1 降序。
		for index := range candidates {                                                                  // 遍历效率排序路线。
			candidate := &candidates[index]                                                                                       // 获取候选路线指针。
			if candidate.Elite > 0 && candidate.Available && totalElite+candidate.Elite <= target+generatorEliteSelectionMargin { // 选择满足精英目标的路线。
				candidate.Selected = true          // 标记路线已选择。
				totalElite += candidate.Elite      // 累加精英数量。
				totalMonster += candidate.Ordinary // 累加小怪数量。
			} // 结束精英路线选择。
		} // 结束精英路线遍历。
	} // 结束精英选择函数。
	selectMonster := func() { // 定义脚本小怪路线补足轮次。
		sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].E2 > candidates[j].E2 }) // 按 E2 降序。
		for index := range candidates {                                                                  // 遍历小怪效率路线。
			candidate := &candidates[index]                                                                                                                              // 获取候选路线指针。
			if candidate.Ordinary > 0 && candidate.Available && !candidate.Selected && totalMonster+candidate.Ordinary < targetMonster+generatorMonsterSelectionMargin { // 选择满足小怪目标的路线。
				candidate.Selected = true          // 标记路线已选择。
				totalElite += candidate.Elite      // 累加精英数量。
				totalMonster += candidate.Ordinary // 累加小怪数量。
			} // 结束小怪路线选择。
		} // 结束小怪路线遍历。
	} // 结束小怪选择函数。
	for iteration := 0; iteration < generatorMaxIterations; iteration++ { // 复刻脚本目标迭代。
		selectElite(nextTargetElite)                                                                                                                                                                                                        // 先选择精英路线。
		selectMonster()                                                                                                                                                                                                                     // 再补足小怪路线。
		if totalElite >= targetElite && totalElite <= targetElite+float64(iteration)/generatorEliteToleranceDivisor && totalMonster >= targetMonster && totalMonster <= targetMonster+float64(iteration)/generatorMonsterToleranceDivisor { // 检查双目标和容差。
			break // 达标后停止迭代。
		} // 结束达标检查。
		nextTargetElite += math.Round(0.7 * (targetElite - totalElite)) // 按脚本调整下一轮精英目标。
	} // 结束目标迭代。
	selectedList := make([]int, 0, len(candidates)) // 保存可尝试剔除的路线索引。
	for index := range candidates {                 // 收集非优先 selected 路线。
		candidate := candidates[index]                                                                              // 获取候选路线值。
		if candidate.Selected && !candidate.Prioritized && !generatorHasAnyTag(candidate.Tags, []string{"精英高收益"}) { // 复刻脚本剔除保护条件。
			selectedList = append(selectedList, index) // 收集剔除候选。
		} // 结束剔除候选检查。
	} // 结束剔除候选收集。
	sort.SliceStable(selectedList, func(i, j int) bool { // 按脚本效率从低到高保持稳定剔除顺序。
		return candidates[selectedList[i]].E1 < candidates[selectedList[j]].E1 || (candidates[selectedList[i]].E1 == candidates[selectedList[j]].E1 && candidates[selectedList[i]].E2 < candidates[selectedList[j]].E2) // 精英效率相同时比较小怪效率。
	}) // 按低效率优先剔除。
	for _, index := range selectedList { // 尝试移除低效路线。
		candidate := &candidates[index]                                                                    // 获取候选路线指针。
		if totalElite-candidate.Elite >= targetElite && totalMonster-candidate.Ordinary >= targetMonster { // 删除后仍满足目标时移除。
			candidate.Selected = false         // 取消路线选择。
			totalElite -= candidate.Elite      // 更新精英总数。
			totalMonster -= candidate.Ordinary // 更新小怪总数。
		} // 结束路线剔除判断。
	} // 结束路线剔除。
	for index := range candidates { // 分配最终执行组。
		candidate := &candidates[index] // 获取候选路线指针。
		if !candidate.Selected {        // 未选择路线不分组。
			continue // 继续下一个路线。
		} // 结束未选择处理。
		if candidate.Elite == 0 && !generatorHasAnyTag(candidate.Tags, []string{"传奇", "高危"}) { // 复刻脚本小怪标签。
			candidate.Tags = append(candidate.Tags, "小怪") // 添加小怪标签。
		} // 结束小怪标签处理。
		candidate.Group = 1                                        // 默认进入路径组一。
		for group := 1; group < len(settings.GroupTags); group++ { // 检查路径组二至十。
			if generatorHasAnyTag(candidate.Tags, settings.GroupTags[group]) { // 精确匹配脚本分组标签。
				candidate.Group = group + 1 // 分配实际执行组。
				break                       // 命中后停止继续匹配。
			} // 结束分组标签匹配。
		} // 结束执行组分配。
	} // 结束执行组分配。
	selected := make([]generatorCandidate, 0, len(candidates)) // 初始化最终选中路线。
	for _, candidate := range candidates {                     // 收集 selected 路线。
		if candidate.Selected { // 只保留脚本 selected 路线。
			selected = append(selected, candidate) // 收集最终路线。
		} // 结束 selected 判断。
	} // 结束 selected 收集。
	sort.SliceStable(selected, func(i, j int) bool { // 按脚本 sortMode 对最终路线排序。
		if settings.SortMode == "效率降序" { // 选择效率降序。
			return selected[i].E1 > selected[j].E1 // 按精英效率降序。
		} // 结束效率排序。
		if settings.SortMode == "高收益优先" { // 选择高收益优先。
			left := generatorHasAnyTag(selected[i].Tags, []string{"高收益"})  // 判断左路线高收益。
			right := generatorHasAnyTag(selected[j].Tags, []string{"高收益"}) // 判断右路线高收益。
			if left != right {                                             // 高收益标记不同时优先高收益。
				return left // 返回高收益排序结果。
			} // 结束高收益比较。
		} // 结束高收益排序。
		return selected[i].Path.Key < selected[j].Path.Key // 默认按路线键稳定排序。
	}) // 结束最终路线排序。
	summary := generatorSummary(selected) // 计算最终路线统计。
	return selected, summary              // 返回 selected 路线和统计。
} // 结束路线选择算法。

func generatorSummary(routes []generatorCandidate) GeneratorSummary { // 汇总 selected 路线数量、怪物、摩拉和耗时。
	result := GeneratorSummary{TotalRoutes: len(routes)} // 初始化路线总数。
	for _, route := range routes {                       // 遍历 selected 路线。
		result.EliteCount += int(route.Elite)                       // 累加精英数量。
		result.MonsterCount += int(route.Ordinary)                  // 累加小怪数量。
		result.ExpectedMora += route.MoraElite + route.MoraOrdinary // 累加预计摩拉。
		result.ExpectedDuration += route.Time                       // 累加预计耗时。
	} // 结束 selected 路线遍历。
	return result // 返回生成统计。
} // 结束生成统计。

func writeGeneratedDebugResult(scriptDirectory string, routes []generatorCandidate, settings generatorSettings, summary GeneratorSummary) (DebugSelection, error) { // 原子写入调试结果目录。
	debugDirectory := filepath.Join(scriptDirectory, "调试结果")               // 计算正式调试结果目录。
	temporaryDirectory, err := os.MkdirTemp(scriptDirectory, ".调试结果-new-") // 在同一父目录创建临时输出目录。
	if err != nil {                                                        // 检查临时目录创建。
		return DebugSelection{}, fmt.Errorf("创建调试结果临时目录失败: %w", err) // 返回临时目录错误。
	} // 结束临时目录创建。
	defer os.RemoveAll(temporaryDirectory) // 替换成功或失败后清理临时目录。
	groupCounts := make(map[int]int)       // 统计每个执行组路线数量。
	for _, route := range routes {         // 遍历所有 selected 路线。
		if route.Group < 1 || route.Group > 10 { // 拒绝异常执行组编号。
			return DebugSelection{}, fmt.Errorf("路线 %s 的执行组无效: %d", route.Path.Key, route.Group) // 返回分组错误。
		} // 结束执行组校验。
		sourcePath := filepath.Join(scriptDirectory, "pathing", filepath.FromSlash(route.Path.Key)) // 计算原始路线文件路径。
		data, err := readLimitedFile(sourcePath, dashboardMaxFileSize)                              // 读取原始路线文件内容。
		if err != nil {                                                                             // 检查原始路线文件读取。
			return DebugSelection{}, fmt.Errorf("读取路线 %s 失败: %w", route.Path.Key, err) // 返回路线读取错误。
		} // 结束路线读取检查。
		targetPath := filepath.Join(temporaryDirectory, fmt.Sprintf("group%d", route.Group), "pathing", filepath.FromSlash(route.Path.Key)) // 计算临时调试路线输出路径。
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {                                                                // 创建目标路线父目录。
			return DebugSelection{}, fmt.Errorf("创建调试路线目录失败: %w", err) // 返回目录创建错误。
		} // 结束目录创建。
		if err := os.WriteFile(targetPath, data, 0o644); err != nil { // 写入原始路线内容。
			return DebugSelection{}, fmt.Errorf("写入调试路线 %s 失败: %w", route.Path.Key, err) // 返回路线写入错误。
		} // 结束路线写入。
		groupCounts[route.Group]++ // 累加执行组路线数量。
	} // 结束 selected 路线写入。
	summaryText := generatorSummaryText(routes, settings, summary)                                                    // 构造脚本兼容的调试汇总文本。
	if err := os.WriteFile(filepath.Join(temporaryDirectory, "路线分配结果.txt"), []byte(summaryText), 0o644); err != nil { // 写入调试汇总文件。
		return DebugSelection{}, fmt.Errorf("写入调试结果汇总失败: %w", err) // 返回汇总写入错误。
	} // 结束汇总文件写入。
	backupDirectory := fmt.Sprintf("%s.backup-%d", debugDirectory, time.Now().UnixNano()) // 生成旧结果备份路径。
	oldExists := false                                                                    // 记录正式目录是否存在。
	if _, err := os.Stat(debugDirectory); err == nil {                                    // 检查正式目录存在性。
		oldExists = true                                                   // 标记需要先移动旧目录。
		if err := os.Rename(debugDirectory, backupDirectory); err != nil { // 将旧结果移动到备份路径。
			return DebugSelection{}, fmt.Errorf("准备替换旧调试结果失败: %w", err) // 返回旧目录移动错误。
		} // 结束旧目录移动。
	} else if !errors.Is(err, os.ErrNotExist) { // 其他检查错误不能继续替换。
		return DebugSelection{}, fmt.Errorf("检查旧调试结果失败: %w", err) // 返回目录检查错误。
	} // 结束旧目录检查。
	if err := os.Rename(temporaryDirectory, debugDirectory); err != nil { // 将完整临时目录替换为正式目录。
		if oldExists { // 替换失败时尝试恢复旧结果。
			_ = os.Rename(backupDirectory, debugDirectory) // 恢复旧调试结果目录。
		} // 结束旧结果恢复。
		return DebugSelection{}, fmt.Errorf("替换调试结果失败: %w", err) // 返回正式替换错误。
	} // 结束正式目录替换。
	if oldExists { // 正式替换成功后删除旧备份。
		_ = os.RemoveAll(backupDirectory) // 清理旧调试结果备份。
	} // 结束旧备份清理。
	groups := make([]DebugGroup, 0, len(groupCounts)) // 初始化分组统计数组。
	for group := 1; group <= 10; group++ {            // 按执行组编号稳定输出。
		if count := groupCounts[group]; count > 0 { // 只输出非空执行组。
			groups = append(groups, DebugGroup{Name: debugGroupLabel(group), RouteCount: count}) // 保存执行组统计。
		} // 结束空组判断。
	} // 结束执行组统计遍历。
	return DebugSelection{Available: true, GeneratedAt: time.Now().UnixMilli(), TotalRoutes: len(routes), Groups: groups}, nil // 返回生成后的调试选择范围。
} // 结束调试结果原子写入。

func generatorSummaryText(routes []generatorCandidate, settings generatorSettings, summary GeneratorSummary) string { // 构造调试结果汇总文本。
	var builder strings.Builder                            // 创建文本构造器。
	fmt.Fprintln(&builder, "路线分配结果汇总")                     // 写入标题。
	fmt.Fprintln(&builder, strings.Repeat("=", 50))        // 写入分隔线。
	fmt.Fprintln(&builder)                                 // 写入空行。
	fmt.Fprintf(&builder, "总选中路线数: %d 条\n\n", len(routes)) // 写入路线总数。
	for group := 1; group <= 10; group++ {                 // 遍历十个执行组。
		groupRoutes := make([]generatorCandidate, 0) // 初始化当前组路线。
		for _, route := range routes {               // 遍历 selected 路线。
			if route.Group == group { // 过滤当前执行组。
				groupRoutes = append(groupRoutes, route) // 收集当前组路线。
			} // 结束执行组过滤。
		} // 结束路线遍历。
		if len(groupRoutes) == 0 { // 跳过空执行组。
			continue // 继续下一个执行组。
		} // 结束空组判断。
		groupSummary := generatorSummary(groupRoutes)      // 计算当前组统计。
		ignoredElite := generatorIgnoredElite(groupRoutes) // 计算该组按忽略比例清除的精英数量。
		fmt.Fprintf(&builder, "第%d组 总计：\n", group)         // 写入组标题。
		if group == 1 {                                    // 写入路径组一说明。
			fmt.Fprintln(&builder, "  未能进入其他组的留在路径组一") // 写入组一说明。
		} else { // 写入其他组标签说明。
			fmt.Fprintf(&builder, "  选择的标签:【%s】\n", settings.Raw[fmt.Sprintf("tagsForGroup%d", group)]) // 写入分组标签。
		} // 结束组说明处理。
		fmt.Fprintf(&builder, "  路线条数: %d\n", groupSummary.TotalRoutes)                                 // 写入组路线数量。
		fmt.Fprintf(&builder, "  精英怪数: %d\n", groupSummary.EliteCount)                                  // 写入组精英数量。
		fmt.Fprintf(&builder, "  被忽视精英数: %d\n", ignoredElite)                                           // 写入组被忽视精英数量。
		fmt.Fprintf(&builder, "  小怪数  : %d\n", groupSummary.MonsterCount)                               // 写入组小怪数量。
		fmt.Fprintf(&builder, "  预计收益: %.0f 摩拉\n", groupSummary.ExpectedMora)                           // 写入组预计收益。
		fmt.Fprintf(&builder, "  预计用时: %s\n\n", formatGeneratorDuration(groupSummary.ExpectedDuration)) // 写入组预计耗时。
	} // 结束执行组汇总。
	fmt.Fprintln(&builder, strings.Repeat("=", 50))                                           // 写入总计分隔线。
	fmt.Fprintln(&builder, "总体统计：")                                                           // 写入总计标题。
	fmt.Fprintf(&builder, "  总路线数: %d 条\n", summary.TotalRoutes)                              // 写入总路线数。
	fmt.Fprintf(&builder, "  总精英怪: %d\n", summary.EliteCount)                                 // 写入总精英数。
	fmt.Fprintf(&builder, "  被忽视精英怪数: %d\n", generatorIgnoredElite(routes))                   // 写入总计被忽视精英数量。
	fmt.Fprintf(&builder, "  总小怪数: %d\n", summary.MonsterCount)                               // 写入总小怪数。
	fmt.Fprintf(&builder, "  总收益  : %.0f 摩拉\n", summary.ExpectedMora)                         // 写入总收益。
	fmt.Fprintf(&builder, "  总用时  : %s\n", formatGeneratorDuration(summary.ExpectedDuration)) // 写入总耗时。
	fmt.Fprintln(&builder, strings.Repeat("=", 50))                                           // 写入结束分隔线。
	fmt.Fprintln(&builder)                                                                    // 写入配置空行。
	fmt.Fprintln(&builder, "配置参数：")                                                           // 写入配置标题。
	fmt.Fprintf(&builder, "  摩拉/耗时权衡因数: %v\n", settings.Raw["efficiencyIndex"])               // 写入效率参数。
	fmt.Fprintf(&builder, "  好奇系数: %v\n", settings.Raw["curiosityFactor"])                    // 写入好奇系数。
	fmt.Fprintf(&builder, "  忽略比例: %v\n", settings.Raw["ignoreRate"])                         // 写入忽略比例。
	fmt.Fprintf(&builder, "  目标精英数: %v\n", settings.Raw["targetEliteNum"])                    // 写入精英目标。
	fmt.Fprintf(&builder, "  目标小怪数: %v\n", settings.Raw["targetMonsterNum"])                  // 写入小怪目标。
	fmt.Fprintf(&builder, "  优先级标签: %v\n", settings.Raw["priorityTags"])                      // 写入优先标签。
	fmt.Fprintf(&builder, "  排除标签: %v\n", settings.Raw["excludeTags"])                        // 写入排除标签。
	return builder.String()                                                                   // 返回汇总文本。
} // 结束汇总文本构造。

func generatorIgnoredElite(routes []generatorCandidate) int { // 统计忽略比例清除的精英数量。
	result := 0                    // 初始化被忽视精英数量。
	for _, route := range routes { // 遍历路线候选。
		ignored := route.OriginalElite - route.Elite // 计算该路线被清除的精英数量。
		if ignored > 0 {                             // 只累计正向清除数量。
			result += int(ignored) // 累加被忽视精英数量。
		} // 结束正向清除判断。
	} // 结束路线遍历。
	return result // 返回被忽视精英总数。
} // 结束被忽视精英统计。

func formatGeneratorDuration(seconds float64) string { // 将秒数格式化为脚本使用的时分秒文本。
	hours := int(seconds / 3600)                                      // 计算小时数。
	minutes := int(math.Mod(seconds, 3600) / 60)                      // 计算分钟数。
	remaining := math.Mod(seconds, 60)                                // 计算剩余秒数。
	return fmt.Sprintf("%d 时 %d 分 %.0f 秒", hours, minutes, remaining) // 返回中文时分秒文本。
} // 结束耗时格式化。
