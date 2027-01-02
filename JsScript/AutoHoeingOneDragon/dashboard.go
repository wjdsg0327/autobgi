package AutoHoeingOneDragon // 提供锄地一条龙脚本的只读数据看板。

import (
	"auto-bgi/bgipath" // 导入构建看板所需的标准库。
	"bytes"            // 去除 JSON 文件可能存在的 UTF-8 BOM。
	"encoding/json"    // 解析脚本 JSON 数据。
	"errors"           // 定义可识别的请求参数错误。
	"fmt"              // 生成可读的警告和错误文本。
	"io"               // 限制外部文件读取大小。
	"math"             // 处理怪物数量和数值转换。
	"os"               // 读取 BetterGI 脚本目录。
	"path/filepath"    // 安全拼接和遍历脚本路径。
	"regexp"           // 解析路线描述中的时间和怪物。
	"sort"             // 保证看板输出顺序稳定。
	"strconv"          // 解析耗时、数量和收益。
	"strings"          // 处理脚本字段和路径文本。
	"time"             // 计算冷却状态和服务端时间。
) // 结束标准库导入。

const dashboardMaxFileSize int64 = 32 << 20 // 限制单个脚本文件最多读取三十二兆字节。

var ErrInvalidRoot = errors.New("请先配置有效的 BetterGI 绝对目录") // 供接口层识别无效的 BetterGI 根目录。
var ErrInvalidProfile = errors.New("账户名无效，请选择已存在的账户")    // 供接口层识别非法账户名。

type Dashboard struct { // 描述锄地一条龙看板的完整快照。
	Version              string          `json:"version"`              // 返回脚本清单中的版本号。
	ServerNow            int64           `json:"serverNow"`            // 返回服务端当前毫秒时间戳。
	Timezone             string          `json:"timezone"`             // 返回服务端当前时区偏移。
	Account              string          `json:"account"`              // 返回本次实际选择的账户。
	Accounts             []string        `json:"accounts"`             // 返回可选择的账户名称列表。
	Warnings             []string        `json:"warnings"`             // 返回不影响其他数据的兼容性提示。
	Summary              Summary         `json:"summary"`              // 返回路线和运行数据汇总。
	Routes               []Route         `json:"routes"`               // 返回按路径文件排序的路线明细。
	Settings             map[string]any  `json:"settings"`             // 返回当前账户的原始设置对象。
	Blacklist            []string        `json:"blacklist"`            // 返回当前账户的黑名单词条。
	BlacklistVersion     string          `json:"blacklistVersion"`     // 返回黑名单文件版本。
	PickupItems          PickupItemsData `json:"pickupItems"`          // 返回拾取模板源目录和保留目录。
	DebugSelection       DebugSelection  `json:"debugSelection"`       // 返回脚本调试结果选择范围。
	DebugReport          string          `json:"debugReport"`          // 返回路线分配结果文本。
	DebugReportUpdatedAt int64           `json:"debugReportUpdatedAt"` // 返回路线分配结果文件修改时间。
	Distributions        Distributions   `json:"distributions"`        // 返回图表所需的分布数据。
} // 结束看板结构定义。

type DebugSelection struct { // 描述脚本调试结果中的实际运行路线集合。
	Available   bool         `json:"available"`   // 标记是否存在有效调试结果路线。
	GeneratedAt int64        `json:"generatedAt"` // 返回调试结果文件最后修改时间。
	TotalRoutes int          `json:"totalRoutes"` // 返回调试结果中的路线总数。
	Groups      []DebugGroup `json:"groups"`      // 返回每个执行组的路线数量。
} // 结束调试结果定义。

type DebugGroup struct { // 描述一个脚本实际执行组。
	Name       string `json:"name"`       // 返回路径组一、路径组二等中文名称。
	RouteCount int    `json:"routeCount"` // 返回该执行组的路线数量。
} // 结束执行组定义。

type Summary struct { // 描述看板顶部的汇总指标。
	TotalRoutes      int     `json:"totalRoutes"`      // 返回路径全集数量。
	RouteCount       int     `json:"routeCount"`       // 返回路径全集数量的兼容别名。
	AvailableCount   int     `json:"availableCount"`   // 返回当前可运行路线数量。
	RunnableCount    int     `json:"runnableCount"`    // 返回按脚本规则当前可执行路线数量。
	CoolingCount     int     `json:"coolingCount"`     // 返回处于冷却中的路线数量。
	UnrecordedCount  int     `json:"unrecordedCount"`  // 返回没有运行记录的路线数量。
	InvalidCount     int     `json:"invalidCount"`     // 返回数据异常路线数量。
	RunCount         int     `json:"runCount"`         // 返回所有路线的有效运行次数。
	ExpectedDuration float64 `json:"expectedDuration"` // 返回所有路线预计耗时总秒数。
	AverageDuration  float64 `json:"averageDuration"`  // 返回所有有效历史耗时的平均秒数。
	RecentDuration   float64 `json:"recentDuration"`   // 返回有历史记录路线的最近一次平均秒数。
	EliteCount       int     `json:"eliteCount"`       // 返回路线描述中的精英怪数量。
	MonsterCount     int     `json:"monsterCount"`     // 返回路线描述中的普通怪数量。
	ExpectedMora     float64 `json:"expectedMora"`     // 返回所有路线预计摩拉总数。
} // 结束汇总结构定义。

type Route struct { // 描述一条路径及其账户记录的合并结果。
	Key              string    `json:"key"`              // 返回相对于 pathing 目录的稳定路径键。
	FileName         string    `json:"fileName"`         // 返回记录文件使用的路线文件名。
	Name             string    `json:"name"`             // 返回路线展示名称。
	PathGroup        string    `json:"pathGroup"`        // 返回路线所在的路径组目录。
	ExecutionGroup   string    `json:"executionGroup"`   // 返回调试结果中的实际执行组。
	SourceGroup      string    `json:"sourceGroup"`      // 返回原始 pathing 来源文件夹。
	Region           string    `json:"region"`           // 返回根据路线编号推断的地区。
	Tags             []string  `json:"tags"`             // 返回路线标签。
	Status           string    `json:"status"`           // 返回 available、cooling、unrecorded 或 invalid。
	CanRun           bool      `json:"canRun"`           // 返回脚本当前是否会执行该路线。
	CdTime           string    `json:"cdTime"`           // 返回脚本原始冷却时间文本。
	CooldownAt       *int64    `json:"cooldownAt"`       // 返回冷却结束的毫秒时间戳。
	CooldownEndsAt   *int64    `json:"cooldownEndsAt"`   // 返回冷却结束时间的兼容字段。
	ExpectedDuration float64   `json:"expectedDuration"` // 返回路线预计耗时秒数。
	AverageDuration  float64   `json:"averageDuration"`  // 返回路线历史平均耗时秒数。
	RecentDuration   float64   `json:"recentDuration"`   // 返回路线最近一次有效耗时秒数。
	RunCount         int       `json:"runCount"`         // 返回路线有效运行次数。
	Items            []string  `json:"items"`            // 返回路线最近拾取物名称列表。
	Monsters         []Monster `json:"monsters"`         // 返回路线描述中的怪物明细。
	EliteCount       int       `json:"eliteCount"`       // 返回路线精英怪数量。
	MonsterCount     int       `json:"monsterCount"`     // 返回路线普通怪数量。
	ExpectedMora     float64   `json:"expectedMora"`     // 返回路线预计收益摩拉。
} // 结束路线结构定义。

type Monster struct { // 描述路线中一种怪物的数量和收益。
	Name         string   `json:"name"`         // 返回怪物名称。
	Count        int      `json:"count"`        // 返回怪物数量。
	Type         string   `json:"type"`         // 返回普通、精英或首领类型。
	MoraRate     float64  `json:"moraRate"`     // 返回怪物摩拉倍率。
	Items        []string `json:"items"`        // 返回该怪物可能掉落的物品。
	ExpectedMora float64  `json:"expectedMora"` // 返回该怪物预计贡献的摩拉。
} // 结束怪物结构定义。

type DistributionItem struct { // 描述一个图表分类的数量。
	Name  string `json:"name"`  // 返回分类名称。
	Count int    `json:"count"` // 返回分类计数。
} // 结束分布项结构定义。

type DurationDistribution struct { // 描述路线预计耗时和历史耗时。
	Key      string  `json:"key"`      // 返回路线键。
	Name     string  `json:"name"`     // 返回路线名称。
	Expected float64 `json:"expected"` // 返回预计耗时秒数。
	Average  float64 `json:"average"`  // 返回历史平均耗时秒数。
	Recent   float64 `json:"recent"`   // 返回最近一次耗时秒数。
} // 结束耗时分布结构定义。

type Distributions struct { // 描述前端图表所需的全部分类数据。
	Status    []DistributionItem     `json:"status"`    // 返回路线状态分布。
	PathGroup []DistributionItem     `json:"pathGroup"` // 返回路径组分布。
	Region    []DistributionItem     `json:"region"`    // 返回地区分布。
	Tag       []DistributionItem     `json:"tag"`       // 返回标签分布。
	Item      []DistributionItem     `json:"item"`      // 返回拾取物分布。
	Duration  []DurationDistribution `json:"duration"`  // 返回路线耗时对比数据。
} // 结束分布结构定义。

type routeRecord struct { // 保存 records 文件中的一条原始记录。
	FileName         string            `json:"fileName"` // 读取记录对应的路线文件名。
	Tags             []string          `json:"标签"`       // 读取脚本写入的动态标签。
	ExpectedDuration json.RawMessage   `json:"预计用时"`     // 读取脚本写入的预计耗时文本或数字。
	CdTime           string            `json:"cdTime"`   // 读取脚本写入的冷却时间文本。
	Records          []json.RawMessage `json:"records"`  // 读取脚本写入的历史耗时数组。
	Items            []string          `json:"items"`    // 读取脚本写入的拾取物历史。
} // 结束原始记录结构定义。

type pathInfo struct { // 保存路线 JSON 中需要展示的 info 字段。
	Name        string          `json:"name"`        // 读取路线名称。
	Description string          `json:"description"` // 读取包含预计时间和怪物的描述。
	Tags        json.RawMessage `json:"tags"`        // 读取路线标签原始 JSON 以区分缺失和非法值。
} // 结束路径 info 结构定义。

type pathDocument struct { // 保存路线 JSON 的最小校验结构。
	Info      *pathInfo       `json:"info"`      // 读取路线信息对象。
	Positions json.RawMessage `json:"positions"` // 读取路线点位以确认文件结构存在。
} // 结束路线文档结构定义。

type monsterInfo struct { // 保存怪物图鉴的一条数据。
	Name     string   `json:"name"`     // 读取怪物名称。
	MoraRate float64  `json:"moraRate"` // 读取摩拉倍率。
	Type     string   `json:"type"`     // 读取普通、精英或首领类型。
	Items    []string `json:"item"`     // 读取掉落物列表。
	Tags     []string `json:"tags"`     // 读取怪物附带标签。
} // 结束怪物图鉴结构定义。

var durationPattern = regexp.MustCompile(`预计用时\s*([0-9]+(?:\.[0-9]+)?)\s*秒`)         // 匹配路线描述中的预计时间。
var moraPattern = regexp.MustCompile(`预计收入\s*([0-9]+(?:\.[0-9]+)?)\s*摩拉`)            // 匹配路线描述中的显式摩拉收入。
var monsterPattern = regexp.MustCompile(`^\s*([0-9]+(?:\.[0-9]+)?)\s*只\s*(.+?)\s*$`) // 匹配路线描述中的怪物数量。

var monsterListPattern = regexp.MustCompile(`包含以下怪物：(.*?)。`) // 严格复刻脚本要求怪物列表以中文句号结束。

func LoadDashboard(root, profile string, now time.Time) (Dashboard, error) { // 从 BetterGI 根目录只读构建锄地看板。
	result := emptyDashboard()                                  // 先初始化所有切片和对象，保证错误响应前结构稳定。
	if strings.TrimSpace(root) == "" || !filepath.IsAbs(root) { // 拒绝空目录和相对目录。
		return result, ErrInvalidRoot // 返回可由接口层识别的根目录错误。
	} // 结束根目录校验。
	if strings.ContainsRune(profile, 0) || strings.ContainsAny(profile, `/\\`) || strings.TrimSpace(profile) != profile { // 拒绝路径穿越和隐藏空格账户名。
		return result, ErrInvalidProfile // 返回可由接口层识别的账户错误。
	} // 结束账户输入校验。
	if now.IsZero() { // 允许测试调用者传入零时间。
		now = time.Now() // 使用当前服务端时间完成状态计算。
	} // 结束零时间处理。
	now = now.In(time.Local)                                                                      // 使用 BetterGI 所在机器的本地时区计算本地日期。
	result.ServerNow = now.UnixMilli()                                                            // 保存前端倒计时校准时间。
	result.Timezone = "UTC" + now.Format("-07:00")                                                // 保存服务端当前时区偏移。
	directory, err := bgipath.ResolveBetterGIUserSubpath(root, "JsScript", "AutoHoeingOneDragon") // 限制读取范围为目标脚本目录。
	if err != nil {
		return result, fmt.Errorf("解析锄地一条龙脚本目录失败: %w", err)
	}
	manifestVersion, err := loadManifestVersion(filepath.Join(directory, "manifest.json")) // 读取脚本版本信息。
	if err != nil {                                                                        // 检查脚本清单是否存在且有效。
		return result, fmt.Errorf("读取锄地一条龙 manifest.json 失败: %w", err) // 脚本清单失败时阻止显示错误版本。
	} // 结束清单读取。
	result.Version = manifestVersion                                                 // 保存脚本版本号。
	accounts, accountFiles, err := listAccounts(filepath.Join(directory, "records")) // 枚举实际存在的账户记录文件。
	if err != nil {                                                                  // 检查账户目录是否可读取。
		return result, fmt.Errorf("读取锄地一条龙账户目录失败: %w", err) // 返回账户目录错误。
	} // 结束账户枚举。
	result.Accounts = accounts                        // 保存确定性排序后的账户名称。
	warnings := &result.Warnings                      // 后续加载过程统一追加兼容性警告。
	selected, err := selectAccount(profile, accounts) // 根据请求参数选择账户。
	if err != nil && profile != "" {                  // 账户文件被删除或重命名时回退到默认账户。
		*warnings = append(*warnings, fmt.Sprintf("账户 %s 不存在，已切换到默认账户", profile)) // 提示前端当前账户发生回退。
		selected, err = selectAccount("", accounts)                               // 使用确定性排序后的首个账户。
	} // 结束账户回退处理。
	if err != nil { // 检查回退后是否仍存在账户错误。
		return result, err // 返回无效账户错误。
	} // 结束账户选择。
	result.Account = selected                                                                            // 保存实际使用的账户名称。
	monsters, monsterWarnings := loadMonsterInfo(filepath.Join(directory, "assets", "monsterInfo.json")) // 读取怪物图鉴。
	*warnings = append(*warnings, monsterWarnings...)                                                    // 保留图鉴损坏但不阻断路线展示的提示。
	records := map[string]routeRecord{}                                                                  // 准备保存账户路线记录。
	if selected != "" {                                                                                  // 有账户时才读取对应的记录文件。
		records, err = loadRecords(accountFiles[selected], warnings) // 读取当前账户路线记录。
		if err != nil {                                              // 检查记录文件的文件系统错误。
			*warnings = append(*warnings, fmt.Sprintf("读取账户 %s 的记录失败: %v", selected, err)) // 将异常降级为看板警告。
			records = map[string]routeRecord{}                                             // 使用空记录继续展示全部路线。
		} // 结束记录文件读取。
	} // 结束账户记录处理。
	paths, debugSelection, pathWarnings, err := loadDebugPathDocuments(filepath.Join(directory, "调试结果"), monsters) // 只读取脚本调试结果中的选中路线。
	if err != nil {                                                                                                // 检查路线目录的系统错误。
		return result, fmt.Errorf("读取锄地一条龙路线目录失败: %w", err) // 路线全集不可枚举时返回错误。
	} // 结束路线目录读取。
	result.DebugSelection = debugSelection                                                                                      // 保存当前调试结果范围。
	*warnings = append(*warnings, pathWarnings...)                                                                              // 合并损坏路线和未知怪物提示。
	result.DebugReport, result.DebugReportUpdatedAt = loadDebugReport(filepath.Join(directory, "调试结果", "路线分配结果.txt"), warnings) // 读取调试结果汇总文本。
	routes := make([]Route, 0, len(paths))                                                                                      // 建立路线结果数组。
	for _, path := range paths {                                                                                                // 将每条静态路线与动态记录合并。
		record, found := records[path.FileName]                           // 按脚本使用的文件名匹配记录。
		route := mergeRoute(path, record, found, now, monsters, warnings) // 计算路线状态、收益和历史耗时。
		routes = append(routes, route)                                    // 收集合并后的路线结果。
	} // 结束路线合并。
	result.Routes = routes                                                                                         // 保存已经稳定排序的路线集合。
	result.Summary = summarizeRoutes(routes)                                                                       // 计算顶部汇总指标。
	result.Distributions = buildDistributions(routes)                                                              // 计算前端图表分布数据。
	result.Settings = loadSettings(filepath.Join(directory, "settings", selected+".json"), warnings)               // 读取当前账户设置对象。
	blacklistSnapshot := loadBlacklistSnapshot(filepath.Join(directory, "blacklists", selected+".json"), warnings) // 读取当前账户黑名单和版本。
	result.Blacklist = blacklistSnapshot.Items                                                                     // 保存当前账户黑名单。
	result.BlacklistVersion = blacklistSnapshot.Version                                                            // 保存黑名单文件版本。
	result.PickupItems, err = loadPickupItems(root)                                                                // 读取拾取模板源目录和保留目录。
	if err != nil {                                                                                                // 拾取模板目录读取失败时保留主看板。
		*warnings = append(*warnings, fmt.Sprintf("读取拾取模板目录失败: %v", err))                     // 保存拾取模板目录警告。
		result.PickupItems = PickupItemsData{Kept: []PickupItem{}, Available: []PickupItem{}} // 使用稳定空模板列表。
	} // 结束拾取模板读取。
	return result, nil // 返回完整只读快照。
} // 结束看板载入函数。

func emptyDashboard() Dashboard { // 创建字段齐全的空看板。
	return Dashboard{Accounts: []string{}, Warnings: []string{}, Routes: []Route{}, Settings: map[string]any{}, Blacklist: []string{}, BlacklistVersion: "", PickupItems: PickupItemsData{Kept: []PickupItem{}, Available: []PickupItem{}}, DebugSelection: DebugSelection{Available: false, GeneratedAt: 0, TotalRoutes: 0, Groups: []DebugGroup{}}, DebugReport: "", DebugReportUpdatedAt: 0, Distributions: Distributions{Status: []DistributionItem{}, PathGroup: []DistributionItem{}, Region: []DistributionItem{}, Tag: []DistributionItem{}, Item: []DistributionItem{}, Duration: []DurationDistribution{}}} // 返回稳定数组结构。
} // 结束空看板创建。

func loadDebugReport(path string, warnings *[]string) (string, int64) { // 读取调试结果汇总文本和修改时间。
	data, err := readLimitedFile(path, dashboardMaxFileSize) // 使用统一外部文件大小限制读取报告。
	if err != nil {                                          // 处理报告缺失或读取错误。
		if !errors.Is(err, os.ErrNotExist) { // 缺少报告不提示，其他错误需要记录。
			*warnings = append(*warnings, fmt.Sprintf("读取路线分配结果失败: %v", err)) // 保存报告读取警告。
		} // 结束报告错误分类。
		return "", 0 // 返回稳定空报告。
	} // 结束报告读取。
	info, err := os.Stat(path) // 读取报告文件修改时间。
	if err != nil {            // 文件在读取后消失时仍返回正文。
		return string(data), 0 // 返回正文但不返回时间。
	} // 结束修改时间读取。
	return string(data), info.ModTime().UnixMilli() // 返回正文和毫秒修改时间。
} // 结束调试报告读取。

func loadManifestVersion(path string) (string, error) { // 读取并校验 manifest.json 的版本字段。
	data, err := readLimitedFile(path, dashboardMaxFileSize) // 按大小上限读取清单文件。
	if err != nil {                                          // 检查文件读取是否失败。
		return "", err // 返回底层文件错误。
	} // 结束文件读取。
	var raw struct { // 定义同时兼容大小写字段的清单结构。
		Version       string `json:"version"` // 读取脚本清单标准字段。
		LegacyVersion string `json:"Version"` // 读取旧版清单大写字段。
	} // 结束清单结构定义。
	if err := json.Unmarshal(data, &raw); err != nil { // 解析清单 JSON。
		return "", err // 返回 JSON 格式错误。
	} // 结束 JSON 解析。
	version := strings.TrimSpace(raw.Version) // 优先使用标准版本字段。
	if version == "" {                        // 检查标准字段是否为空。
		version = strings.TrimSpace(raw.LegacyVersion) // 兼容旧版大小写字段。
	} // 结束版本字段回退。
	if version == "" { // 检查清单是否确实提供版本。
		return "", errors.New("manifest.json 缺少 version 字段") // 返回可理解的清单错误。
	} // 结束版本校验。
	return version, nil // 返回脚本版本。
} // 结束清单读取。

func listAccounts(directory string) ([]string, map[string]string, error) { // 枚举 records 目录中的账户文件。
	entries, err := os.ReadDir(directory) // 读取账户目录项。
	if err != nil {                       // 检查目录是否存在或可读取。
		if errors.Is(err, os.ErrNotExist) { // 将缺少 records 目录视为空账户目录。
			return []string{}, map[string]string{}, nil // 允许没有运行记录时展示路线全集。
		} // 结束缺失目录处理。
		return nil, nil, err // 返回其他文件系统错误。
	} // 结束目录读取。
	accounts := []string{}          // 建立账户名称数组。
	files := map[string]string{}    // 建立账户名到文件路径的索引。
	for _, entry := range entries { // 遍历目录中的所有项目。
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" { // 只接受 JSON 普通文件。
			continue // 跳过目录、临时文件和其他扩展名。
		} // 结束文件类型筛选。
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))                 // 去掉账户文件扩展名。
		if name == "" || strings.ContainsAny(name, `/\\`) || strings.ContainsRune(name, 0) { // 再次确保账户名不能改变读取目录。
			continue // 跳过不安全的文件名。
		} // 结束账户名安全校验。
		accounts = append(accounts, name)                    // 收集有效账户名。
		files[name] = filepath.Join(directory, entry.Name()) // 保存已枚举的真实文件路径。
	} // 结束账户文件遍历。
	sort.Strings(accounts)      // 使用确定性顺序供默认账户选择和前端显示。
	return accounts, files, nil // 返回账户列表和文件索引。
} // 结束账户枚举。

func selectAccount(profile string, accounts []string) (string, error) { // 选择请求账户或确定性默认账户。
	if profile == "" { // 请求没有指定账户时选择默认账户。
		if len(accounts) == 0 { // 没有任何记录账户时返回空账户。
			return "", nil // 仍然允许显示未运行路线。
		} // 结束空账户列表处理。
		return accounts[0], nil // 使用排序后的第一个账户作为默认账户。
	} // 结束默认账户处理。
	for _, account := range accounts { // 在实际枚举到的账户中精确匹配。
		if account == profile { // 找到请求账户。
			return profile, nil // 返回安全的已枚举账户名。
		} // 结束账户匹配。
	} // 结束账户列表遍历。
	return "", ErrInvalidProfile // 禁止读取未枚举的账户路径。
} // 结束账户选择。

func loadMonsterInfo(path string) (map[string]monsterInfo, []string) { // 读取怪物图鉴并建立名称索引。
	warnings := []string{}                                   // 建立局部警告数组。
	data, err := readLimitedFile(path, dashboardMaxFileSize) // 按大小限制读取图鉴文件。
	if err != nil {                                          // 检查图鉴文件是否存在。
		warnings = append(warnings, fmt.Sprintf("读取怪物图鉴失败: %v", err)) // 图鉴不可用时保留路线但提示收益可能不完整。
		return map[string]monsterInfo{}, warnings                     // 返回空图鉴继续处理路线。
	} // 结束文件读取。
	var values []monsterInfo                              // 准备解析图鉴数组。
	if err := json.Unmarshal(data, &values); err != nil { // 解析图鉴 JSON 数组。
		warnings = append(warnings, fmt.Sprintf("怪物图鉴格式无效: %v", err)) // 记录格式错误而不阻断看板。
		return map[string]monsterInfo{}, warnings                     // 返回空图鉴继续处理路线。
	} // 结束图鉴解析。
	result := map[string]monsterInfo{} // 建立怪物名称索引。
	for _, value := range values {     // 遍历图鉴条目。
		name := strings.TrimSpace(value.Name) // 清理怪物名称两侧空白。
		if name == "" {                       // 跳过缺少名称的条目。
			continue // 不将空名称写入索引。
		} // 结束名称检查。
		if value.MoraRate <= 0 { // 兼容缺少倍率的旧条目。
			value.MoraRate = 1 // 使用脚本默认倍率一。
		} // 结束倍率默认值处理。
		value.Items = append([]string{}, value.Items...) // 复制掉落物切片避免后续共享。
		value.Tags = append([]string{}, value.Tags...)   // 复制怪物标签切片避免后续共享。
		result[name] = value                             // 保存名称到图鉴条目的映射。
	} // 结束图鉴索引构建。
	return result, warnings // 返回可查询的图鉴和警告。
} // 结束怪物图鉴读取。

type routePath struct { // 保存静态路线解析结果。
	Key              string    // 保存相对于 pathing 目录的路径键。
	FileName         string    // 保存记录文件使用的基础文件名。
	Name             string    // 保存路线展示名称。
	PathGroup        string    // 保存路线一级分组目录。
	ExecutionGroup   string    // 保存脚本调试结果中的实际执行组。
	SourceGroup      string    // 保存原始 pathing 来源文件夹。
	Description      string    // 保存路线描述供调试算法匹配标签。
	Region           string    // 保存路线地区。
	Tags             []string  // 保存路线原始标签。
	ExpectedDuration float64   // 保存描述中的预计秒数。
	ExplicitMora     *float64  // 保存描述中的显式收益。
	Monsters         []Monster // 保存描述中的怪物明细。
} // 结束静态路线结构定义。

// CatalogRoute 暴露完整路线库中用于收益分析的只读路线信息。
type CatalogRoute struct { // 保存路线匹配键和脚本预计收益分类。
	Key                   string  `json:"key"`                   // 保存相对于 pathing 根目录的规范路线键。
	FileName              string  `json:"fileName"`              // 保存路线 JSON 文件名。
	Name                  string  `json:"name"`                  // 保存 info.name 展示名。
	ExpectedMora          float64 `json:"expectedMora"`          // 保存路线图鉴预计摩拉。
	ExpectedSmall         int     `json:"expectedSmall"`         // 保存预计普通怪数量。
	ExpectedElite         int     `json:"expectedElite"`         // 保存预计精英数量，包含传奇档位。
	ExpectedLegendary3000 int     `json:"expectedLegendary3000"` // 保存预计单只掉落 3000 摩拉的传奇怪数量。
} // 结束只读路线信息定义。

// LoadRouteCatalog 读取 BetterGI 用户脚本目录中的完整 pathing 路线库和 monsterInfo 图鉴。
func LoadRouteCatalog(root string) ([]CatalogRoute, []string, error) { // 提供分析服务复用的完整路线目录。
	directory, err := scriptDirectoryForManagement(root) // 沿用脚本管理入口解析 BetterGI 用户目录。
	if err != nil {                                      // 检查 BetterGI 根目录解析结果。
		return nil, nil, err // 返回目录配置错误。
	} // 结束根目录解析检查。
	monsters, warnings := loadMonsterInfo(filepath.Join(directory, "assets", "monsterInfo.json")) // 读取脚本怪物图鉴。
	paths, pathWarnings, err := loadPathDocuments(filepath.Join(directory, "pathing"), monsters)  // 递归解析完整路线库。
	warnings = append(warnings, pathWarnings...)                                                  // 保留图鉴和路线解析警告。
	if err != nil {                                                                               // 检查路线目录读取结果。
		return nil, warnings, fmt.Errorf("读取完整锄地路线库失败: %w", err) // 返回明确的路线库错误。
	} // 结束路线读取检查。
	result := make([]CatalogRoute, 0, len(paths)) // 初始化稳定路线结果。
	for _, path := range paths {                  // 转换脚本内部路线结构。
		item := CatalogRoute{Key: path.Key, FileName: path.FileName, Name: path.Name} // 保存路线基础字段。
		calculatedMora := 0.0                                                         // 初始化图鉴怪物公式预计收益。
		for _, monster := range path.Monsters {                                       // 按图鉴解析结果统计怪物档位。
			calculatedMora += monster.ExpectedMora // 累加路线怪物预计摩拉。
			switch monster.Type {                  // 复用路线解析器归一化后的怪物类型。
			case "普通": // 处理普通怪。
				item.ExpectedSmall += monster.Count // 累加预计小怪数量。
			case "精英": // 处理精英怪。
				item.ExpectedElite += monster.Count                                                        // 累加预计精英数量。
				if strings.Contains(monster.Name, "传奇") || int(math.Round(200*monster.MoraRate)) == 3000 { // 识别图鉴名称或倍率标记的传奇档位。
					item.ExpectedLegendary3000 += monster.Count // 单独累计预计 3000 摩拉数量。
				} // 结束传奇档位识别。
			} // 结束怪物类型分类。
		} // 结束怪物图鉴遍历。
		item.ExpectedMora = calculatedMora // 默认使用图鉴怪物公式预计摩拉。
		if path.ExplicitMora != nil {      // 路线描述提供预计收入时优先采用显式值。
			item.ExpectedMora = *path.ExplicitMora // 保存路线描述中的显式预计收益。
		} // 结束显式预计收益处理。
		result = append(result, item) // 添加完整路线条目。
	} // 结束路线结构转换。
	sort.Slice(result, func(i, j int) bool { return result[i].Key < result[j].Key }) // 按规范化路线键稳定排序。
	return result, warnings, nil                                                     // 返回完整路线目录及解析警告。
} // 结束完整路线库读取。

func loadPathDocuments(directory string, monsterMap map[string]monsterInfo) ([]routePath, []string, error) { // 遍历并解析 pathing 下的所有路线。
	paths := []routePath{}                        // 建立路线数组。
	warnings := []string{}                        // 建立路线级警告数组。
	if _, err := os.Stat(directory); err != nil { // 先检查路线目录存在性。
		return paths, warnings, err // 返回缺少或不可读取目录错误。
	} // 结束路线目录检查。
	filePaths, err := readPathFilesInScriptOrder(directory) // 按脚本 readFolder 的目录原始顺序收集路线文件。
	if err != nil {                                         // 检查路线目录遍历结果。
		return paths, warnings, err // 返回根目录遍历错误。
	} // 结束路线目录遍历检查。
	for _, path := range filePaths { // 按脚本顺序解析每一条路线。
		entryName := filepath.Base(path)                         // 保存路线文件基础名称。
		data, err := readLimitedFile(path, dashboardMaxFileSize) // 按大小限制读取路线文件。
		if err != nil {                                          // 检查路线文件是否可读。
			warnings = append(warnings, fmt.Sprintf("读取路线 %s 失败: %v", path, err)) // 记录单条路线读取错误。
			continue                                                              // 保留其他路线。
		} // 结束路线文件读取。
		var document pathDocument                                                       // 准备解析路线 JSON 结构。
		if err := json.Unmarshal(data, &document); err != nil || document.Info == nil { // 检查 JSON 和 info 对象。
			warnings = append(warnings, fmt.Sprintf("路线 %s JSON 无效或缺少 info", path)) // 记录单条路线格式错误。
			continue                                                                // 跳过损坏路线但继续看板。
		} // 结束路线结构校验。
		if len(document.Positions) == 0 || string(document.Positions) == "null" { // 识别脚本会跳过的缺少点位路线。
			warnings = append(warnings, fmt.Sprintf("路线 %s 缺少 positions，已跳过", path)) // 记录路线结构警告。
			continue                                                                 // 与 BGI 的结构校验保持一致。
		} // 结束点位缺失检查。
		var positions []json.RawMessage                                        // 准备校验点位数组结构。
		if err := json.Unmarshal(document.Positions, &positions); err != nil { // 检查 positions 是否为 JSON 数组。
			warnings = append(warnings, fmt.Sprintf("路线 %s positions 格式无效，已跳过", path)) // 记录路线结构警告。
			continue                                                                   // 与脚本 Array.isArray 校验保持一致。
		} // 结束点位数组校验。
		tags, validTags := parsePathTags(document.Info.Tags) // 解析可选标签并区分非法标签。
		if !validTags {                                      // 检查标签字段是否为数组。
			warnings = append(warnings, fmt.Sprintf("路线 %s 标签格式无效，info.tags 必须为数组", path)) // 记录标签警告。
			continue                                                                       // 跳过脚本不会处理的路线。
		} // 结束标签结构检查。
		relative, err := filepath.Rel(directory, path) // 计算路线相对于 pathing 的稳定键。
		if err != nil {                                // 检查相对路径计算是否失败。
			warnings = append(warnings, fmt.Sprintf("计算路线 %s 的相对路径失败: %v", path, err)) // 记录路径错误。
			continue                                                                   // 跳过无法生成键的路线。
		} // 结束相对路径计算。
		key := filepath.ToSlash(relative)                 // 统一使用斜杠作为 API 路线键。
		group := filepath.ToSlash(filepath.Dir(relative)) // 获取相对于 pathing 的目录路径。
		if group == "." || group == "" {                  // 处理直接放在 pathing 根目录的路线。
			group = "未分组" // 使用可读的默认分组名称。
		} else if index := strings.IndexByte(group, '/'); index >= 0 { // 只取一级路径组目录。
			group = group[:index] // 忽略更深层的实验路线子目录。
		} // 结束路径组标准化。
		name := strings.TrimSpace(document.Info.Name) // 优先使用 info.name 作为展示名称。
		if name == "" {                               // 检查路线是否缺少展示名称。
			name = strings.TrimSuffix(entryName, filepath.Ext(entryName)) // 使用文件名去扩展名作为回退。
		} // 结束名称回退。
		monsters, expected, explicit, monsterWarnings := parseDescription(document.Info.Description, monsterMap) // 解析时间、怪物和显式收益。
		for _, warning := range monsterWarnings {                                                                // 为每个未知怪物附加路线上下文。
			warnings = append(warnings, fmt.Sprintf("路线 %s: %s", key, warning)) // 保存精确警告位置。
		} // 结束怪物警告合并。
		paths = append(paths, routePath{Key: key, FileName: entryName, Name: name, PathGroup: group, SourceGroup: group, Description: document.Info.Description, Region: routeRegion(name), Tags: uniqueStrings(tags), ExpectedDuration: expected, ExplicitMora: explicit, Monsters: monsters}) // 收集静态路线。
	} // 结束路线文件解析循环。
	return paths, warnings, nil // 返回脚本顺序路线和兼容性警告。
} // 结束路线文件读取。

func readPathFilesInScriptOrder(directory string) ([]string, error) { // 复刻脚本 readFolder 的目录栈遍历顺序。
	files := []string{}          // 保存按脚本顺序发现的路线文件。
	stack := []string{directory} // 初始化待处理目录栈。
	for len(stack) > 0 {         // 持续处理尚未遍历的目录。
		last := len(stack) - 1          // 计算目录栈顶索引。
		current := stack[last]          // 取出当前目录路径。
		stack = stack[:last]            // 从目录栈移除当前目录。
		handle, err := os.Open(current) // 打开当前目录以读取原始目录顺序。
		if err != nil {                 // 检查当前目录是否可读取。
			return files, err // 返回目录读取错误。
		} // 结束当前目录打开检查。
		entries, err := handle.ReadDir(-1) // 使用文件句柄读取未排序的目录项顺序。
		closeErr := handle.Close()         // 及时关闭目录句柄。
		if err != nil {                    // 检查目录项读取结果。
			return files, err // 返回目录读取错误。
		} // 结束目录项读取检查。
		if closeErr != nil { // 检查目录句柄关闭结果。
			return files, closeErr // 返回目录关闭错误。
		} // 结束目录关闭检查。
		subFolders := []string{}        // 保存当前层级的子目录路径。
		for _, entry := range entries { // 按文件系统返回顺序处理当前层级项目。
			path := filepath.Join(current, entry.Name()) // 计算项目完整路径。
			if entry.IsDir() {                           // 记录子目录并延后处理。
				subFolders = append(subFolders, path) // 保存子目录顺序。
				continue                              // 继续检查同层其他项目。
			} // 结束子目录处理。
			if strings.ToLower(filepath.Ext(entry.Name())) == ".json" { // 只收集 JSON 路线文件。
				files = append(files, path) // 立即保存文件以匹配脚本行为。
			} // 结束 JSON 文件筛选。
		} // 结束当前目录项目遍历。
		for index := len(subFolders) - 1; index >= 0; index-- { // 逆序压入子目录以保持同层原顺序。
			stack = append(stack, subFolders[index]) // 将子目录加入待处理栈。
		} // 结束子目录入栈。
	} // 结束目录栈遍历。
	return files, nil // 返回脚本一致的路线文件顺序。
} // 结束脚本顺序目录读取。

func parsePathTags(raw json.RawMessage) ([]string, bool) { // 解析路线标签并兼容字段缺失。
	if len(bytes.TrimSpace(raw)) == 0 { // 缺少 tags 字段时脚本使用空数组。
		return []string{}, true // 返回空标签并标记有效。
	} // 结束缺失字段处理。
	trimmed := bytes.TrimSpace(raw)           // 去除标签 JSON 外层空白。
	if bytes.Equal(trimmed, []byte("null")) { // 脚本会拒绝显式 null 标签。
		return nil, false // 返回非法标签标记。
	} // 结束 null 标签处理。
	var tags []string                                                     // 准备解析字符串标签数组。
	if err := json.Unmarshal(trimmed, &tags); err != nil || tags == nil { // 拒绝非字符串数组和空值。
		return nil, false // 返回非法标签标记。
	} // 结束标签数组解析。
	return tags, true // 返回脚本兼容标签数组。
} // 结束路线标签解析。

func loadDebugPathDocuments(directory string, monsterMap map[string]monsterInfo) ([]routePath, DebugSelection, []string, error) { // 只读取调试结果中 selected 路线。
	paths := []routePath{}                                                                                // 初始化实际运行路线数组。
	warnings := []string{}                                                                                // 初始化调试结果警告数组。
	selection := DebugSelection{Available: false, GeneratedAt: 0, TotalRoutes: 0, Groups: []DebugGroup{}} // 初始化空调试结果。
	if _, err := os.Stat(directory); err != nil {                                                         // 检查调试结果目录。
		if errors.Is(err, os.ErrNotExist) { // 调试目录不存在表示用户尚未导出调试结果。
			warnings = append(warnings, "尚未生成调试路线分配结果，请先运行“调试路线分配”") // 提供明确操作提示。
			return paths, selection, warnings, nil                   // 保持成功响应但不回退到全部路线。
		} // 结束调试目录缺失处理。
		return paths, selection, warnings, err // 返回其他目录错误。
	} // 结束调试目录检查。
	latestTime := time.Time{}                                          // 保存调试文件的最新修改时间。
	resultFile := filepath.Join(directory, "路线分配结果.txt")               // 计算调试汇总文件路径。
	if info, err := os.Stat(resultFile); err == nil && !info.IsDir() { // 优先读取脚本生成的汇总文件时间。
		latestTime = info.ModTime() // 保存汇总文件时间。
	} // 结束汇总文件时间读取。
	for groupNumber := 1; groupNumber <= 10; groupNumber++ { // 按脚本支持的十个执行组读取调试文件。
		groupName := fmt.Sprintf("group%d", groupNumber)                   // 构造调试组目录名称。
		pathingDirectory := filepath.Join(directory, groupName, "pathing") // 计算调试组路线目录。
		if info, err := os.Stat(pathingDirectory); err != nil {            // 检查当前组目录。
			if errors.Is(err, os.ErrNotExist) { // 空组或未生成的组直接跳过。
				continue // 继续读取下一个执行组。
			} // 结束空组处理。
			return paths, selection, warnings, err // 返回不可读取目录错误。
		} else if !info.IsDir() { // 拒绝使用同名普通文件作为路线目录。
			warnings = append(warnings, fmt.Sprintf("调试结果 %s/pathing 不是目录", groupName)) // 保存目录结构警告。
			continue                                                                    // 继续读取下一个执行组。
		} // 结束组目录检查。
		groupPaths, groupWarnings, err := loadPathDocuments(pathingDirectory, monsterMap) // 复用路线元数据和怪物解析。
		warnings = append(warnings, groupWarnings...)                                     // 合并当前组路线警告。
		if err != nil {                                                                   // 检查当前组读取错误。
			return paths, selection, warnings, err // 返回路线目录错误。
		} // 结束当前组读取检查。
		if len(groupPaths) == 0 { // 空组不写入分组统计。
			continue // 继续读取下一个执行组。
		} // 结束空组判断。
		for index := range groupPaths { // 补充执行组和来源组信息。
			groupPaths[index].ExecutionGroup = debugGroupLabel(groupNumber)                                                                                       // 保存实际执行组中文名称。
			groupPaths[index].SourceGroup = groupPaths[index].PathGroup                                                                                           // 保留原始 pathing 来源文件夹。
			if info, err := os.Stat(filepath.Join(pathingDirectory, filepath.FromSlash(groupPaths[index].Key))); err == nil && info.ModTime().After(latestTime) { // 使用路线文件时间补充汇总时间。
				latestTime = info.ModTime() // 更新最新调试结果时间。
			} // 结束路线文件时间检查。
		} // 结束当前组路线遍历。
		paths = append(paths, groupPaths...)                                                                                     // 收集当前执行组的 selected 路线。
		selection.Groups = append(selection.Groups, DebugGroup{Name: debugGroupLabel(groupNumber), RouteCount: len(groupPaths)}) // 保存当前组统计。
	} // 结束十个执行组遍历。
	sort.Slice(paths, func(i, j int) bool { // 按执行组和路线键保持稳定顺序。
		if debugGroupRank(paths[i].ExecutionGroup) != debugGroupRank(paths[j].ExecutionGroup) { // 优先比较执行组编号。
			return debugGroupRank(paths[i].ExecutionGroup) < debugGroupRank(paths[j].ExecutionGroup) // 返回执行组排序结果。
		} // 结束执行组编号比较。
		if paths[i].ExecutionGroup != paths[j].ExecutionGroup { // 执行组编号相同时比较名称。
			return paths[i].ExecutionGroup < paths[j].ExecutionGroup // 返回执行组名称排序结果。
		} // 结束执行组比较。
		return paths[i].Key < paths[j].Key // 执行组相同时按路线键排序。
	}) // 结束路线排序。
	selection.TotalRoutes = len(paths)   // 保存调试结果路线总数。
	selection.Available = len(paths) > 0 // 只有存在 selected 路线时才标记可用。
	if !selection.Available {            // 调试目录存在但没有路线时提示用户重新生成。
		warnings = append(warnings, "调试路线分配结果为空，请先运行“调试路线分配”") // 保存空结果提示。
	} // 结束空调试结果提示。
	if !latestTime.IsZero() { // 有调试文件时返回最后修改时间。
		selection.GeneratedAt = latestTime.UnixMilli() // 转换为前端使用的毫秒时间戳。
	} // 结束调试时间设置。
	return paths, selection, warnings, nil // 返回严格筛选后的 selected 路线。
} // 结束调试结果路线读取。

func debugGroupLabel(groupNumber int) string { // 将调试目录编号转换为脚本中文执行组名称。
	labels := []string{"", "路径组一", "路径组二", "路径组三", "路径组四", "路径组五", "路径组六", "路径组七", "路径组八", "路径组九", "路径组十"} // 定义脚本使用的中文组名。
	if groupNumber >= 1 && groupNumber < len(labels) {                                                     // 检查组号是否在脚本范围内。
		return labels[groupNumber] // 返回对应中文组名。
	} // 结束组号检查。
	return fmt.Sprintf("路径组%d", groupNumber) // 对异常组号提供稳定回退。
} // 结束调试组名称转换。

func debugGroupRank(groupName string) int { // 将中文执行组名称转换为排序编号。
	for groupNumber := 1; groupNumber <= 10; groupNumber++ { // 遍历脚本支持的十个执行组。
		if debugGroupLabel(groupNumber) == groupName { // 匹配当前执行组名称。
			return groupNumber // 返回执行组编号。
		} // 结束执行组匹配。
	} // 结束执行组遍历。
	return 99 // 未知执行组排在最后。
} // 结束执行组排序编号。

func parseDescription(description string, monsterMap map[string]monsterInfo) ([]Monster, float64, *float64, []string) { // 解析路线描述中的时间、怪物和收益。
	warnings := []string{}                                                         // 建立描述解析警告数组。
	expected := 60.0                                                               // 沿用脚本缺少描述时的默认预计耗时六十秒。
	if match := durationPattern.FindStringSubmatch(description); len(match) == 2 { // 查找预计用时。
		expected, _ = strconv.ParseFloat(match[1], 64) // 解析预计秒数。
	} // 结束预计时间解析。
	var explicit *float64                                                      // 保存可选的显式预计收益。
	if match := moraPattern.FindStringSubmatch(description); len(match) == 2 { // 查找显式摩拉收入。
		if value, err := strconv.ParseFloat(match[1], 64); err == nil { // 解析显式摩拉数字。
			explicit = &value // 保存显式收益供路线优先使用。
		} // 结束显式收益解析。
	} // 结束摩拉收入查找。
	matchList := monsterListPattern.FindStringSubmatch(description) // 按脚本正则查找完整怪物列表。
	if len(matchList) != 2 {                                        // 缺少标记或中文句号时脚本不会解析怪物。
		return []Monster{}, expected, explicit, warnings // 返回已解析的时间和收益。
	} // 结束怪物列表缺失处理。
	list := strings.TrimSpace(matchList[1]) // 截取脚本正则捕获的怪物列表文本。
	parts := strings.Split(list, "、")       // 严格使用脚本的中文顿号分隔。
	monsters := []Monster{}                 // 建立怪物明细数组。
	counts := map[string]int{}              // 按脚本对象语义保存每个怪物最后一次数量。
	order := []string{}                     // 保存怪物首次出现顺序。
	for _, part := range parts {            // 解析每个怪物片段。
		match := monsterPattern.FindStringSubmatch(part) // 提取数量和怪物名称。
		if len(match) != 3 {                             // 脚本对格式不合法片段直接跳过。
			continue // 继续解析下一个怪物。
		} // 结束片段解析失败处理。
		rawCount, _ := strconv.ParseFloat(match[1], 64) // 解析怪物数量。
		count := int(math.Ceil(rawCount))               // 与脚本一致向上取整数量。
		if count <= 0 {                                 // 拒绝零数量怪物。
			continue // 继续解析下一个片段。
		} // 结束数量校验。
		name := strings.TrimSpace(match[2])       // 清理怪物名称空白。
		if _, known := monsterMap[name]; !known { // BGI 对图鉴外怪物不计入路线统计。
			continue // 保持脚本未知怪物直接忽略的行为。
		} // 结束未知怪物处理。
		if _, exists := counts[name]; !exists { // 记录怪物首次出现顺序。
			order = append(order, name) // 保存名称顺序。
		} // 结束首次出现判断。
		counts[name] = count // 复刻脚本对象属性覆盖同名怪物数量。
	} // 结束怪物片段解析。
	for _, name := range order { // 按脚本对象属性顺序生成怪物明细。
		count := counts[name]                                                                                                                                                  // 读取怪物最后一次数量。
		info := monsterMap[name]                                                                                                                                               // 查询已知怪物图鉴。
		mora := monsterMora(info.Type, count, info.MoraRate)                                                                                                                   // 按脚本规则计算怪物收益。
		monsters = append(monsters, Monster{Name: name, Count: count, Type: info.Type, MoraRate: info.MoraRate, Items: append([]string{}, info.Items...), ExpectedMora: mora}) // 收集怪物明细。
	} // 结束怪物列表解析。
	return monsters, expected, explicit, warnings // 返回描述解析结果。
} // 结束描述解析。

func monsterMora(monsterType string, count int, rate float64) float64 { // 使用脚本中固定的怪物收益公式。
	if rate <= 0 { // 兼容图鉴中缺少倍率的条目。
		rate = 1 // 使用默认摩拉倍率。
	} // 结束倍率默认值。
	if monsterType == "精英" { // 精英怪物使用每只二百摩拉基数。
		return float64(count) * 200 * rate // 返回精英怪物收益。
	} // 结束精英收益计算。
	if monsterType == "普通" { // 普通怪物使用每只四十点五摩拉基数。
		return float64(count) * 40.5 * rate // 返回普通怪物收益。
	} // 结束普通收益计算。
	return 0 // 首领等脚本未纳入收益公式的类型返回零。
} // 结束怪物收益计算。

func routeRegion(name string) string { // 从路线编号和名称推断地区。
	upper := strings.ToUpper(name)                                                                                                                                  // 统一处理拉丁字母路线编号。
	prefixes := []struct{ Prefix, Region string }{{"ZA", "蒙德"}, {"ZB", "璃月"}, {"ZC", "稻妻"}, {"ZD", "须弥"}, {"ZE", "枫丹"}, {"ZF", "纳塔"}, {"ZG", "挪德卡莱"}, {"ZH", "至冬"}} // 定义地下路线编号映射。
	for _, item := range prefixes {                                                                                                                                 // 遍历地下路线编号。
		if strings.HasPrefix(upper, item.Prefix) { // 匹配二字母编号。
			return item.Region // 返回对应地区。
		} // 结束编号匹配。
	} // 结束地下编号遍历。
	if len(upper) > 0 { // 检查普通单字母编号。
		regions := map[byte]string{'A': "蒙德", 'B': "璃月", 'C': "稻妻", 'D': "须弥", 'E': "枫丹", 'F': "纳塔", 'G': "挪德卡莱", 'H': "至冬"} // 定义普通路线编号映射。
		if region, ok := regions[upper[0]]; ok {                                                                             // 查询首字母地区。
			return region // 返回对应地区。
		} // 结束首字母查询。
	} // 结束普通编号判断。
	for _, region := range []string{"蒙德", "璃月", "稻妻", "须弥", "枫丹", "纳塔", "挪德卡莱", "至冬"} { // 兼容无编号的自定义路线名。
		if strings.Contains(name, region) { // 检查名称是否包含地区词。
			return region // 返回名称中识别到的地区。
		} // 结束地区名称判断。
	} // 结束地区名称遍历。
	return "未知地区" // 无法推断时返回稳定的未知地区。
} // 结束地区推断。

func mergeRoute(path routePath, record routeRecord, found bool, now time.Time, monsterMap map[string]monsterInfo, warnings *[]string) Route { // 合并静态路线和动态记录。
	tags := uniqueStrings(path.Tags)   // 默认使用路线文件中的标签。
	if found && len(record.Tags) > 0 { // 记录中有动态标签时优先使用记录值。
		tags = uniqueStrings(record.Tags) // 使用脚本运行时计算的标签。
	} // 结束动态标签处理。
	route := Route{Key: path.Key, FileName: path.FileName, Name: path.Name, PathGroup: path.PathGroup, ExecutionGroup: path.ExecutionGroup, SourceGroup: path.SourceGroup, Region: path.Region, Tags: tags, Status: "unrecorded", CdTime: "", CooldownAt: nil, CooldownEndsAt: nil, ExpectedDuration: path.ExpectedDuration, AverageDuration: 0, RecentDuration: 0, RunCount: 0, Items: []string{}, Monsters: append([]Monster{}, path.Monsters...)} // 创建路线基础结果。
	if found {                                                                                                                                                                                                                                                                                                                                                                                                                                       // 动态记录存在时覆盖预计时间和拾取物。
		if value, ok := rawFloat(record.ExpectedDuration); ok && value > 0 { // 优先使用记录中的动态预计时间。
			route.ExpectedDuration = value // 保存账户个性化预计耗时。
		} // 结束动态预计时间处理。
		route.Items = uniqueStrings(record.Items)                                                   // 保存去重后的拾取物历史。
		route.RunCount, route.AverageDuration, route.RecentDuration = durationStats(record.Records) // 计算运行次数和耗时指标。
		route.CdTime = strings.TrimSpace(record.CdTime)                                             // 保留脚本原始冷却时间。
	} // 结束动态记录合并。
	ordinaryCount, eliteCount, calculatedMora := monsterStats(route.Monsters) // 统计路线普通和精英数量。
	route.MonsterCount = ordinaryCount                                        // 保存路线普通怪数量。
	route.EliteCount = eliteCount                                             // 保存路线精英怪数量。
	route.ExpectedMora = calculatedMora                                       // 默认使用怪物公式计算收益。
	if path.ExplicitMora != nil {                                             // 描述含有显式预计收入时优先使用。
		route.ExpectedMora = *path.ExplicitMora // 保存脚本作者提供的预计收入。
	} // 结束显式收益覆盖。
	if !found { // 缺少账户记录时视为未运行但脚本会执行。
		route.Status = "unrecorded" // 标记路线尚未成功运行。
		route.CanRun = true         // 没有记录时脚本使用 1970 哨兵并执行路线。
		return route                // 未运行路线不再解析冷却时间。
	} // 结束缺少记录判断。
	if route.CdTime == "" { // 有运行耗时但没有冷却字段时标记异常。
		if route.RunCount == 0 { // 没有运行耗时且没有冷却字段时是初始记录。
			route.Status = "unrecorded" // 标记路线尚未成功运行。
			route.CanRun = true         // 初始记录没有未来冷却，脚本会执行路线。
			return route                // 初始记录不产生异常警告。
		} // 结束初始记录判断。
		route.Status = "invalid"                                                 // 标记记录结构异常。
		*warnings = append(*warnings, fmt.Sprintf("路线 %s 缺少 cdTime", route.Key)) // 记录缺失字段警告。
		return route                                                             // 保留路线明细供前端查看。
	} // 结束空冷却时间判断。
	cd, ok := parseDate(route.CdTime, now.Location()) // 兼容本地化日期和 ISO 日期。
	if !ok {                                          // 无法解析冷却日期时保留路线并告警。
		route.Status = "invalid"                                                                       // 标记路线数据异常。
		*warnings = append(*warnings, fmt.Sprintf("路线 %s 的 cdTime 无法解析: %s", route.Key, route.CdTime)) // 记录原始值便于定位。
		return route                                                                                   // 返回不含错误时间戳的路线。
	} // 结束日期解析失败处理。
	if route.RunCount == 0 || isEpochText(route.CdTime) { // 没有运行耗时或 1970 哨兵都视为未运行。
		route.Status = "unrecorded" // 标记路线尚未成功运行。
		route.CanRun = true         // 1970 哨兵不会触发脚本的未来 CD 跳过条件。
		return route                // 未运行路线不进入冷却状态。
	} // 结束未运行状态判断。
	ms := cd.UnixMilli()       // 转换为前端使用的毫秒时间戳。
	route.CooldownAt = &ms     // 保存冷却结束时间。
	route.CooldownEndsAt = &ms // 同时保存兼容字段。
	if cd.After(now) {         // 冷却结束时间晚于当前时间时处于冷却。
		route.Status = "cooling" // 标记路线正在冷却。
		route.CanRun = false     // 未来 CD 会被脚本跳过。
	} else { // 冷却时间已到或早于当前时间。
		route.Status = "available" // 标记路线可以运行。
		route.CanRun = true        // 已到 CD 的路线会被脚本执行。
	} // 结束状态计算。
	_ = monsterMap // 保留参数以便未来扩展路线怪物校验。
	return route   // 返回合并后的路线。
} // 结束路线合并。

func monsterStats(monsters []Monster) (int, int, float64) { // 汇总路线怪物数量和公式收益。
	ordinary, elite := 0, 0            // 初始化普通和精英数量。
	total := 0.0                       // 初始化公式收益。
	for _, monster := range monsters { // 遍历路线怪物明细。
		if monster.Type == "精英" { // 精英类型计入精英数量。
			elite += monster.Count // 累加精英数量。
		} else if monster.Type == "普通" { // 普通类型计入小怪数量。
			ordinary += monster.Count // 累加普通怪数量。
		} // 结束怪物数量分类。
		total += monster.ExpectedMora // 累加怪物公式收益。
	} // 结束怪物统计。
	return ordinary, elite, total // 返回普通、精英和摩拉总数。
} // 结束怪物统计。

func durationStats(values []json.RawMessage) (int, float64, float64) { // 计算历史运行次数、平均值和最近一次值。
	valid := []float64{}         // 建立有效耗时数组。
	for _, raw := range values { // 遍历脚本历史耗时。
		value, ok := rawFloat(raw)                                                          // 兼容数字和数字文本。
		if ok && value > 0 && math.IsInf(value, 0) == false && math.IsNaN(value) == false { // 过滤无效耗时。
			valid = append(valid, value) // 收集有效耗时。
		} // 结束耗时校验。
	} // 结束耗时遍历。
	if len(valid) == 0 { // 没有有效历史时返回零值。
		return 0, 0, 0 // 返回空统计。
	} // 结束空统计处理。
	total := 0.0                  // 初始化耗时总和。
	for _, value := range valid { // 遍历有效耗时。
		total += value // 累加耗时。
	} // 结束耗时求和。
	return len(valid), total / float64(len(valid)), valid[0] // records 文件首项是脚本保存的最近一次运行。
} // 结束历史耗时统计。

func rawFloat(raw json.RawMessage) (float64, bool) { // 从 JSON 数字或字符串读取浮点数。
	trimmed := bytes.TrimSpace(raw)                                // 去除 JSON 值两侧空白。
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) { // 处理缺失或 null 值。
		return 0, false // 返回无效数值。
	} // 结束空值处理。
	var number float64                                       // 准备解析 JSON 数字。
	if err := json.Unmarshal(trimmed, &number); err == nil { // 优先解析标准数字。
		return number, true // 返回数字值。
	} // 结束数字解析。
	var text string                                        // 准备解析数字文本。
	if err := json.Unmarshal(trimmed, &text); err != nil { // 尝试解析 JSON 字符串。
		return 0, false // 返回无效值。
	} // 结束字符串解析。
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64) // 解析字符串中的数字。
	return value, err == nil                                      // 返回数字和解析状态。
} // 结束浮点读取。

func parseDate(value string, location *time.Location) (time.Time, bool) { // 兼容脚本本地日期和 ISO 日期。
	text := strings.TrimSpace(value) // 清理日期两侧空白。
	if text == "" {                  // 空字符串没有有效日期。
		return time.Time{}, false // 返回解析失败。
	} // 结束空日期处理。
	if number, err := strconv.ParseInt(text, 10, 64); err == nil { // 兼容脚本可能写入的数字时间戳。
		if len(text) >= 13 { // 十三位数字按毫秒处理。
			return time.UnixMilli(number).In(location), true // 返回毫秒时间戳对应的本地时间。
		} // 结束毫秒时间戳处理。
		return time.Unix(number, 0).In(location), true // 返回秒时间戳对应的本地时间。
	} // 结束数字时间戳处理。
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05", "2006/1/2 15:04:05.999999999", "2006/1/2 15:04:05", "2006/01/02 15:04:05.999999999", "2006/01/02 15:04:05", "2006-1-2 15:04:05", "2006-01-02 15:04:05"} // 定义脚本和 ISO 常见日期布局。
	for _, layout := range layouts {                                                                                                                                                                                                                                    // 依次尝试每个日期布局。
		if parsed, err := time.Parse(layout, text); err == nil { // 尝试直接解析含时区日期。
			if strings.Contains(layout, "Z07") || strings.Contains(layout, "-07") { // RFC3339 已含明确时区。
				return parsed.In(location), true // 转换为服务端本地时区。
			} // 结束明确时区处理。
			return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), location), true // 将本地布局绑定到服务端时区。
		} // 结束布局解析。
		if parsed, err := time.ParseInLocation(layout, text, location); err == nil { // 再尝试按本地时区解析。
			return parsed, true // 返回本地日期。
		} // 结束本地布局解析。
	} // 结束布局尝试。
	return time.Time{}, false // 所有布局均不匹配时返回失败。
} // 结束日期解析。

func isEpochText(value string) bool { // 判断脚本的 1970 年哨兵时间。
	text := strings.TrimSpace(value) // 清理时间文本。
	if text == "" {                  // 空文本不是有效记录。
		return true // 直接视为未运行。
	} // 结束空文本判断。
	parsed, ok := parseDate(text, time.Local) // 尝试解析哨兵时间。
	return ok && parsed.Year() == 1970        // 1970 年记录由脚本表示尚未运行。
} // 结束哨兵判断。

func buildDistributions(routes []Route) Distributions { // 汇总状态、分组、地区、标签、物品和耗时图表数据。
	distribution := Distributions{Status: []DistributionItem{}, PathGroup: []DistributionItem{}, Region: []DistributionItem{}, Tag: []DistributionItem{}, Item: []DistributionItem{}, Duration: []DurationDistribution{}} // 初始化稳定数组。
	status := map[string]int{}                                                                                                                                                                                            // 累计路线状态。
	groups := map[string]int{}                                                                                                                                                                                            // 累计路径组。
	regions := map[string]int{}                                                                                                                                                                                           // 累计地区。
	tags := map[string]int{}                                                                                                                                                                                              // 累计标签。
	items := map[string]int{}                                                                                                                                                                                             // 累计路线拾取物。
	for _, route := range routes {                                                                                                                                                                                        // 遍历路线统计各类分布。
		status[route.Status]++                          // 累计状态数量。
		groups[route.PathGroup]++                       // 累计路径组数量。
		regions[route.Region]++                         // 累计地区数量。
		for _, tag := range uniqueStrings(route.Tags) { // 每条路线的标签只计一次。
			tags[tag]++ // 累计标签路线数。
		} // 结束标签统计。
		for _, item := range uniqueStrings(route.Items) { // 每条路线的物品只计一次。
			items[item]++ // 累计物品路线数。
		} // 结束拾取物统计。
		distribution.Duration = append(distribution.Duration, DurationDistribution{Key: route.Key, Name: route.Name, Expected: route.ExpectedDuration, Average: route.AverageDuration, Recent: route.RecentDuration}) // 保存耗时对比点。
	} // 结束路线分布统计。
	distribution.Status = distributionItems(status)                                                                               // 转换状态映射并排序。
	distribution.PathGroup = distributionItems(groups)                                                                            // 转换路径组映射并排序。
	distribution.Region = distributionItems(regions)                                                                              // 转换地区映射并排序。
	distribution.Tag = distributionItems(tags)                                                                                    // 转换标签映射并排序。
	distribution.Item = distributionItems(items)                                                                                  // 转换物品映射并排序。
	sort.Slice(distribution.Duration, func(i, j int) bool { return distribution.Duration[i].Key < distribution.Duration[j].Key }) // 按路线键稳定排序耗时点。
	return distribution                                                                                                           // 返回全部图表数据。
} // 结束分布构建。

func distributionItems(values map[string]int) []DistributionItem { // 将计数映射转换为稳定排序数组。
	result := make([]DistributionItem, 0, len(values)) // 建立结果数组。
	for name, count := range values {                  // 遍历计数映射。
		if strings.TrimSpace(name) == "" { // 忽略空标签和空物品。
			continue // 不输出无意义分类。
		} // 结束空名称处理。
		result = append(result, DistributionItem{Name: name, Count: count}) // 收集分布项。
	} // 结束计数映射遍历。
	sort.Slice(result, func(i, j int) bool { // 按数量降序、名称升序排序。
		if result[i].Count != result[j].Count { // 优先比较数量。
			return result[i].Count > result[j].Count // 数量较大的分类排在前面。
		} // 结束数量比较。
		return result[i].Name < result[j].Name // 数量相同时按名称稳定排序。
	}) // 结束分布排序。
	return result // 返回排序后的分布数组。
} // 结束分布转换。

func summarizeRoutes(routes []Route) Summary { // 汇总路线状态、耗时、怪物和摩拉。
	result := Summary{TotalRoutes: len(routes), RouteCount: len(routes)} // 初始化总路线数量及兼容字段。
	totalDuration, totalRecent, recentRoutes := 0.0, 0.0, 0              // 初始化历史耗时统计。
	for _, route := range routes {                                       // 遍历所有路线。
		switch route.Status { // 累计路线状态。
		case "available": // 处理可运行路线。
			result.AvailableCount++ // 增加可运行数量。
		case "cooling": // 处理冷却路线。
			result.CoolingCount++ // 增加冷却数量。
		case "unrecorded": // 处理未运行路线。
			result.UnrecordedCount++ // 增加未运行数量。
		case "invalid": // 处理异常路线。
			result.InvalidCount++ // 增加异常数量。
		} // 结束状态累计。
		if route.CanRun { // 按脚本执行规则累计可执行路线。
			result.RunnableCount++ // 增加可执行数量。
		} // 结束可执行数量累计。
		result.RunCount += route.RunCount                 // 累计有效运行次数。
		result.ExpectedDuration += route.ExpectedDuration // 累计预计耗时。
		result.EliteCount += route.EliteCount             // 累计精英数量。
		result.MonsterCount += route.MonsterCount         // 累计普通怪数量。
		result.ExpectedMora += route.ExpectedMora         // 累计预计摩拉。
		if route.RunCount > 0 {                           // 有历史运行时才纳入平均耗时。
			totalDuration += route.AverageDuration * float64(route.RunCount) // 累计该路线全部历史耗时。
			totalRecent += route.RecentDuration                              // 累计最近一次耗时。
			recentRoutes++                                                   // 累计有最近耗时的路线数。
		} // 结束历史耗时汇总。
	} // 结束路线汇总遍历。
	if result.RunCount > 0 { // 有有效运行样本时计算总体平均。
		result.AverageDuration = totalDuration / float64(result.RunCount) // 返回所有样本的平均耗时。
	} // 结束总体平均计算。
	if recentRoutes > 0 { // 有路线最近运行时计算最近均值。
		result.RecentDuration = totalRecent / float64(recentRoutes) // 返回最近一次运行的平均耗时。
	} // 结束最近平均计算。
	return result // 返回汇总结果。
} // 结束路线汇总。

func loadRecords(path string, warnings *[]string) (map[string]routeRecord, error) { // 读取指定账户的路线记录文件。
	result := map[string]routeRecord{} // 建立按文件名索引的记录映射。
	if path == "" {                    // 没有账户记录文件时返回空映射。
		return result, nil // 路线将被标记为未运行。
	} // 结束空路径处理。
	data, err := readLimitedFile(path, dashboardMaxFileSize) // 按大小限制读取记录文件。
	if err != nil {                                          // 检查记录文件是否可读。
		return result, err // 将文件错误交给调用层转为 warning。
	} // 结束记录文件读取。
	var values []routeRecord                              // 准备解析记录数组。
	if err := json.Unmarshal(data, &values); err != nil { // 解析记录 JSON 数组。
		return result, fmt.Errorf("记录 JSON 无效: %w", err) // 返回格式错误供调用层告警。
	} // 结束记录数组解析。
	for index, value := range values { // 遍历每一条路线记录。
		fileName := filepath.Base(strings.ReplaceAll(strings.TrimSpace(value.FileName), "\\", "/")) // 兼容脚本写入的斜杠和反斜杠。
		if fileName == "" || fileName == "." {                                                      // 跳过缺少路线文件名的条目。
			*warnings = append(*warnings, fmt.Sprintf("账户记录第 %d 项缺少 fileName", index+1)) // 记录坏数据位置。
			continue                                                                     // 继续处理其他条目。
		} // 结束文件名校验。
		value.FileName = fileName                  // 保存规范化后的路线文件名。
		if _, exists := result[fileName]; exists { // 检查重复路线记录。
			*warnings = append(*warnings, fmt.Sprintf("账户记录重复路线 %s，已使用后出现的记录", fileName)) // 记录覆盖行为。
		} // 结束重复记录检查。
		result[fileName] = value // 保存路线记录。
	} // 结束记录遍历。
	return result, nil // 返回路线记录索引。
} // 结束记录读取。

func loadSettings(path string, warnings *[]string) map[string]any { // 读取账户 settings JSON 对象。
	result := map[string]any{}         // 初始化空设置对象。
	if strings.TrimSpace(path) == "" { // 没有选中账户时不读取文件。
		return result // 返回空设置。
	} // 结束空路径处理。
	data, err := readLimitedFile(path, dashboardMaxFileSize) // 按大小限制读取设置文件。
	if err != nil {                                          // 设置文件不存在是可选状态。
		if !errors.Is(err, os.ErrNotExist) { // 仅对其他读取故障给出警告。
			*warnings = append(*warnings, fmt.Sprintf("读取设置失败: %v", err)) // 记录设置读取故障。
		} // 结束设置文件错误分类。
		return result // 返回空设置。
	} // 结束设置文件读取。
	if err := json.Unmarshal(data, &result); err != nil { // 解析设置对象。
		*warnings = append(*warnings, fmt.Sprintf("设置 JSON 无效: %v", err)) // 记录设置格式错误。
		return map[string]any{}                                           // 返回空设置继续显示路线。
	} // 结束设置解析。
	return result // 返回当前账户设置。
} // 结束设置读取。

func loadBlacklist(path string, warnings *[]string) []string { // 读取账户黑名单数组。
	result := []string{}               // 初始化空黑名单。
	if strings.TrimSpace(path) == "" { // 没有选中账户时不读取文件。
		return result // 返回空黑名单。
	} // 结束空路径处理。
	data, err := readLimitedFile(path, dashboardMaxFileSize) // 按大小限制读取黑名单文件。
	if err != nil {                                          // 黑名单文件不存在是可选状态。
		if !errors.Is(err, os.ErrNotExist) { // 仅对其他读取故障给出警告。
			*warnings = append(*warnings, fmt.Sprintf("读取黑名单失败: %v", err)) // 记录黑名单读取故障。
		} // 结束黑名单文件错误分类。
		return result // 返回空黑名单。
	} // 结束黑名单文件读取。
	if err := json.Unmarshal(data, &result); err != nil { // 解析黑名单数组。
		*warnings = append(*warnings, fmt.Sprintf("黑名单 JSON 无效: %v", err)) // 记录黑名单格式错误。
		return []string{}                                                  // 返回空黑名单继续显示路线。
	} // 结束黑名单解析。
	return uniqueStrings(result) // 返回去重后的黑名单词条。
} // 结束黑名单读取。

func readLimitedFile(path string, limit int64) ([]byte, error) { // 在内存安全上限内读取外部脚本文件。
	file, err := os.Open(path) // 打开目标文件。
	if err != nil {            // 检查文件是否可打开。
		return nil, err // 返回底层文件错误。
	} // 结束文件打开。
	defer file.Close()                      // 确保函数退出时关闭文件。
	reader := io.LimitReader(file, limit+1) // 多读取一个字节以检测超限。
	data, err := io.ReadAll(reader)         // 读取文件内容。
	if err != nil {                         // 检查读取过程是否失败。
		return nil, err // 返回底层读取错误。
	} // 结束文件读取。
	if int64(len(data)) > limit { // 检查文件是否超过允许大小。
		return nil, fmt.Errorf("文件超过 %d 字节限制", limit) // 拒绝过大的外部文件。
	} // 结束大小校验。
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), nil // 去除 UTF-8 BOM 后返回内容。
} // 结束限制读取。

func durationValue(raw json.RawMessage) float64 { // 保留一个可供未来兼容调用的耗时读取辅助函数。
	value, ok := rawFloat(raw) // 解析数字或数字文本。
	if !ok || value < 0 {      // 拒绝无效和负数耗时。
		return 0 // 返回安全的零值。
	} // 结束耗时校验。
	return value // 返回有效耗时。
} // 结束耗时辅助函数。

func uniqueStrings(values []string) []string { // 去重并清理字符串数组。
	seen := map[string]bool{}      // 建立已出现字符串集合。
	result := []string{}           // 建立去重后的结果数组。
	for _, value := range values { // 遍历输入字符串。
		value = strings.TrimSpace(value) // 清理两侧空白。
		if value == "" || seen[value] {  // 跳过空字符串和重复字符串。
			continue // 继续处理下一个值。
		} // 结束去重判断。
		seen[value] = true             // 标记字符串已经出现。
		result = append(result, value) // 保留原始顺序。
	} // 结束字符串遍历。
	return result // 返回清理后的字符串数组。
} // 结束字符串去重。
