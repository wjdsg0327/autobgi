package hoeinganalysis // 提供锄地路线日志与摩拉明细的纯 Go 收益分析服务。

import (
	"errors"        // 识别日志和归档数据错误。
	"fmt"           // 构造可诊断的业务错误和提示。
	"os"            // 检查日志文件是否存在并区分文件系统错误。
	"path/filepath" // 规范日志文件名和路线相对路径。
	"regexp"        // 严格提取日志日期和路线名。
	"sort"          // 保证分析输出和明细分配稳定。
	"strings"       // 清理路线标识和日期文本。
	"time"          // 重建跨午夜的本地时间窗口。
) // 结束依赖导入。

const defaultRefreshHour = 4 // 使用原神每日刷新时刻作为默认游戏日边界。

var (
	ErrInvalidRequest = errors.New("锄地分析请求参数无效") // 表示请求字段或日志文件名不合法。
	ErrNotFound       = errors.New("锄地分析资源不存在")  // 表示日志文件或目标配置组不存在。
	ErrInternal       = errors.New("锄地分析服务错误")   // 表示依赖配置、文件系统、路线库或数据库读取失败。
) // 结束分析错误分类定义。

var logDatePattern = regexp.MustCompile(`([0-9]{8})`) // 提取日志文件名中的八位日期数字串。

var quotedRoutePattern = regexp.MustCompile(`"([^"]+)"`) // 从 JS 日志行中提取双引号内的路线标识。

// Request 描述一次配置组锄地收益分析请求。
type Request struct { // 保存日志、身份和刷新日参数。
	File             string // 保存 BetterGI 日志文件名。
	GroupName        string // 保存目标配置组名称。
	UID              string // 保存账户中心解析后的原神 UID。
	RefreshHour      int    // 保存游戏日刷新小时。
	EndBufferSeconds int    // 保存路线结束后的缓冲秒数。
} // 结束请求定义。

// GroupLog 是由宿主映射的配置组日志数据。
type GroupLog struct { // 保存配置组名称、分段和路线子任务。
	GroupName string       // 保存配置组名称。
	TaskType  string       // 保存解析器任务类型。
	Segments  []LogSegment // 保存配置组执行分段。
	Routes    []LogRoute   // 保存配置组内所有脚本路线任务。
} // 结束配置组日志定义。

// LogSegment 保存日志解析器提取的配置组边界。
type LogSegment struct { // 保存执行分段起止时间文本。
	StartTime string // 保存段开始时间。
	EndTime   string // 保存段结束时间。
} // 结束日志分段定义。

// LogRoute 保存日志解析器提取的路线子任务。
type LogRoute struct { // 保存路线标识和任务边界。
	JsonName  string // 保存日志解析器记录的原始路线名行。
	StartTime string // 保存路线开始时间。
	EndTime   string // 保存路线结束时间。
} // 结束日志路线定义。

// CatalogRoute 保存宿主调用 AutoHoeingOneDragon 路线解析器得到的目录信息。
type CatalogRoute struct { // 保存路线匹配键和收益预期。
	Key                   string  // 保存规范化 pathing 相对路径。
	FileName              string  // 保存路线 JSON 文件名。
	Name                  string  // 保存 info.name。
	ExpectedMora          float64 // 保存路线预计摩拉。
	ExpectedSmall         int     // 保存小怪数量。
	ExpectedElite         int     // 保存精英数量。
	ExpectedLegendary3000 int     // 保存预计 3000 摩拉传奇数量。
} // 结束路线目录定义。

// Record 保存模型归档还原后的一条原始摩拉记录。
type Record struct { // 保存用于分档和窗口分配的来源信息。
	UID      string // 保存原神 UID。
	Time     string // 保存来源记录时间。
	Num      int    // 保存单条摩拉数量。
	Action   string // 保存来源名称。
	ActionID int    // 保存札记来源 ID。
} // 结束摩拉记录定义。

// Dependencies 由根模块注入已有日志、路线目录和摩拉模型能力。
type Dependencies struct { // 保持分析包不反向依赖宿主模块。
	LogAnalysis     func(string) []GroupLog                        // 提供 BetterGI 配置组日志解析结果并保留原有依赖接口。
	ReadLogAnalysis func(string) ([]GroupLog, error)               // 可选提供能够传递读取错误的配置组日志解析器。
	LoadCatalog     func(string) ([]CatalogRoute, []string, error) // 提供完整锄地路线库和图鉴。
	QueryRefreshDay func(string, string) ([]Record, error)         // 提供按游戏刷新日还原的摩拉明细。
	ClassifyReward  func(int, string, int) (string, bool)          // 提供项目两档怪物摩拉分类。
	Watermark       func(string) string                            // 提供指定 UID 同步水位。
} // 结束宿主依赖定义。

// Response 是收益分析接口的稳定 JSON 数据结构。
type Response struct { // 保存分析元信息、同步状态、汇总和路线执行明细。
	File             string      `json:"file"`             // 保存输入日志文件名。
	LogDate          string      `json:"logDate"`          // 保存严格解析的日志日期。
	GroupName        string      `json:"groupName"`        // 保存目标配置组名称。
	UID              string      `json:"uid"`              // 保存显式解析后的原神 UID。
	RefreshHour      int         `json:"refreshHour"`      // 保存本次游戏日刷新小时。
	EndBufferSeconds int         `json:"endBufferSeconds"` // 保存路线结束缓冲秒数。
	AnalysisStatus   string      `json:"analysisStatus"`   // 保存 success 或 date_unknown。
	Sync             SyncStatus  `json:"sync"`             // 保存摩拉同步完整性判断。
	Summary          Summary     `json:"summary"`          // 保存所有路线的收益汇总。
	Executions       []Execution `json:"executions"`       // 保存按配置组分段排列的路线分析。
	Warnings         []string    `json:"warnings"`         // 保存不会改变响应结构的分析提示。
} // 结束响应定义。

// SyncStatus 描述本地摩拉明细的同步水位情况。
type SyncStatus struct { // 保存同步状态及可检查的最近数据时间。
	Status            string `json:"status"`            // 保存 missing、stale、unknown 或 insufficient_data。
	Watermark         string `json:"watermark"`         // 保存模型返回的最新同步水位。
	LatestMatchedTime string `json:"latestMatchedTime"` // 保存分配到路线的最近摩拉时间。
	Message           string `json:"message"`           // 保存同步状态说明。
} // 结束同步状态定义。

// Summary 保存路线和摩拉两档收益统计。
type Summary struct { // 保存路线数量、摩拉总量和缺失档位。
	TotalRoutes           int     `json:"totalRoutes"`           // 保存日志中识别的路线数。
	MatchedRoutes         int     `json:"matchedRoutes"`         // 保存唯一匹配路线库的路线数。
	NonHoeRoutes          int     `json:"nonHoeRoutes"`          // 保存未收录在锄地库中的路线数。
	AmbiguousRoutes       int     `json:"ambiguousRoutes"`       // 保存匹配到多个路线候选的路线数。
	MissRoutes            int     `json:"missRoutes"`            // 保存至少一个预计收益档位缺失的路线数。
	MissEliteRoutes       int     `json:"missEliteRoutes"`       // 保存精英档位缺失的路线数。
	MissSmallRoutes       int     `json:"missSmallRoutes"`       // 保存小怪档位缺失的路线数。
	ExpectedMora          float64 `json:"expectedMora"`          // 保存路线库预计摩拉总数。
	ActualMora            int64   `json:"actualMora"`            // 保存路线窗口内实际摩拉总数。
	ExpectedSmall         int     `json:"expectedSmall"`         // 保存预计小怪记录数。
	ActualSmall           int     `json:"actualSmall"`           // 保存实际小怪记录数。
	MissingSmall          int     `json:"missingSmall"`          // 保存缺少的小怪记录数。
	ExpectedElite         int     `json:"expectedElite"`         // 保存预计精英记录数，包含 3000 档位。
	ActualElite           int     `json:"actualElite"`           // 保存实际精英记录数，包含 3000 档位。
	MissingElite          int     `json:"missingElite"`          // 保存缺少的精英记录数。
	ExpectedLegendary3000 int     `json:"expectedLegendary3000"` // 保存预计 3000 摩拉传奇记录数。
	ActualLegendary3000   int     `json:"actualLegendary3000"`   // 保存实际 3000 摩拉记录数。
} // 结束汇总定义。

// Execution 保存一次配置组运行分段及其路线结果。
type Execution struct { // 保存配置组分段起止时间和路线分析数组。
	SegmentIndex int             `json:"segmentIndex"` // 保存分段在日志中的零起始位置。
	StartTime    string          `json:"startTime"`    // 保存重建后的分段开始时间。
	EndTime      string          `json:"endTime"`      // 保存重建后的分段结束时间。
	Routes       []RouteAnalysis `json:"routes"`       // 保存分段内路线分析结果。
} // 结束分段定义。

// RouteAnalysis 保存单条路线的匹配、窗口、收益与缺失情况。
type RouteAnalysis struct { // 保存日志路线名及路线库统计。
	RouteLogName   string          `json:"routeLogName"`   // 保存日志引号中的路线标识。
	RouteKey       string          `json:"routeKey"`       // 保存规范化路线库键或日志标识。
	RouteName      string          `json:"routeName"`      // 保存路线库展示名。
	CatalogStatus  string          `json:"catalogStatus"`  // 保存 matched、ambiguous、non_hoe_route 或 not_recorded。
	Judgement      string          `json:"judgement"`      // 保存 match、miss 或目录状态。
	Window         RouteWindow     `json:"window"`         // 保存路线实际查询窗口和触及刷新日。
	ExpectedMora   float64         `json:"expectedMora"`   // 保存路线图鉴预计摩拉。
	ActualMora     int64           `json:"actualMora"`     // 保存已唯一分配的实际摩拉。
	ExpectedCounts ExpectedCounts  `json:"expectedCounts"` // 保存预计小怪、精英和传奇档位数量。
	ActualCounts   ActualCounts    `json:"actualCounts"`   // 保存实际两档数量和总记录数。
	MissingCounts  MissingCounts   `json:"missingCounts"`  // 保存路线缺失档位。
	Warnings       []string        `json:"warnings"`       // 保存路线级特别提示。
	start          time.Time       // 保存内部比较使用的路线开始时刻。
	end            time.Time       // 保存内部比较使用的路线原始结束时刻。
	assigned       map[string]bool // 保存已分配记录键，防止单路线重复计数。
	inProgress     bool            // 标记尚未记录结束时间的运行中路线。
} // 结束路线分析定义。

// RouteWindow 保存路线包含缓冲区的实际查询时间窗口。
type RouteWindow struct { // 保存标准化时间、缓冲秒数和刷新日数组。
	Start            string   `json:"start"`            // 保存路线核心窗口开始时间。
	End              string   `json:"end"`              // 保存含缓冲区的窗口结束时间。
	EndBufferSeconds int      `json:"endBufferSeconds"` // 保存路线结束缓冲秒数。
	RefreshDates     []string `json:"refreshDates"`     // 保存窗口触及的游戏刷新日日期键。
} // 结束时间窗口定义。

// ExpectedCounts 保存路线库预计怪物收益档位数量。
type ExpectedCounts struct { // 保存小怪、精英和传奇预期数。
	Small         int `json:"small"`         // 保存小怪预期数。
	Elite         int `json:"elite"`         // 保存精英预期数，包含传奇。
	Legendary3000 int `json:"legendary3000"` // 保存 3000 摩拉传奇预期数。
} // 结束预计数量定义。

// ActualCounts 保存路线上唯一分配的怪物收益记录数量。
type ActualCounts struct { // 保存两档数量、传奇档位数量和总记录数。
	Small         int `json:"small"`         // 保存小怪实际记录数。
	Elite         int `json:"elite"`         // 保存精英实际记录数，包含传奇。
	Legendary3000 int `json:"legendary3000"` // 保存实际 3000 摩拉记录数。
	Total         int `json:"total"`         // 保存所有有效怪物摩拉记录数。
} // 结束实际数量定义。

// MissingCounts 保存路线预期收益档位未命中的数量。
type MissingCounts struct { // 保存小怪、精英和 3000 摩拉档位缺口。
	Small            int `json:"small"`            // 保存缺少的小怪记录数。
	Elite            int `json:"elite"`            // 保存缺少的精英记录数。
	Legendary3000Gap int `json:"legendary3000Gap"` // 保存缺少的 3000 摩拉传奇记录数。
} // 结束缺失数量定义。

// Analyze 读取目标配置组、完整路线库和指定 UID 的归档还原摩拉明细。
func Analyze(root string, request Request, dependencies Dependencies) (Response, error) { // 执行一次只读锄地收益分析。
	if (dependencies.LogAnalysis == nil && dependencies.ReadLogAnalysis == nil) || dependencies.LoadCatalog == nil || dependencies.QueryRefreshDay == nil || dependencies.ClassifyReward == nil || dependencies.Watermark == nil { // 检查宿主注入的必要能力。
		return Response{}, fmt.Errorf("%w: 锄地分析宿主依赖未完整配置", ErrInternal) // 返回集成配置错误。
	} // 结束依赖检查。
	request.File = strings.TrimSpace(request.File)                          // 清理日志文件名前后空格。
	request.GroupName = strings.TrimSpace(request.GroupName)                // 清理配置组名前后空格。
	request.UID = strings.TrimSpace(request.UID)                            // 清理账户 UID 前后空格。
	if request.File == "" || request.GroupName == "" || request.UID == "" { // 校验不可缺少的请求字段。
		return Response{}, fmt.Errorf("%w: file、groupName 和 uid 均不能为空", ErrInvalidRequest) // 返回明确参数错误。
	} // 结束必要参数校验。
	if filepath.Base(request.File) != request.File || filepath.VolumeName(request.File) != "" || request.File == "." || request.File == ".." || strings.ContainsAny(request.File, `/\\:*?"<>|`) || strings.ContainsRune(request.File, 0) { // 防止路径穿越和操作系统非法字符。
		return Response{}, fmt.Errorf("%w: file 必须是日志目录中的文件名", ErrInvalidRequest) // 拒绝目录路径和非法字符。
	} // 结束日志路径检查。
	if request.RefreshHour < 0 || request.RefreshHour > 23 { // 检查游戏日刷新小时。
		return Response{}, fmt.Errorf("%w: refresh_hour 必须在 0 到 23 之间", ErrInvalidRequest) // 返回刷新时刻参数错误。
	} // 结束刷新时刻范围校验。
	if request.EndBufferSeconds < 0 || request.EndBufferSeconds > 300 { // 限制结束缓冲时间的范围。
		return Response{}, fmt.Errorf("%w: endBufferSeconds 必须在 0 到 300 之间", ErrInvalidRequest) // 返回缓冲参数错误。
	} // 结束缓冲范围校验。
	if strings.TrimSpace(root) == "" { // 检查 BetterGI 根目录配置是否存在。
		return Response{}, fmt.Errorf("%w: BetterGI 根目录未配置", ErrInternal) // 返回宿主配置错误。
	} // 结束根目录配置检查。
	logPath := filepath.Join(root, "log", request.File) // 拼接目标 BetterGI 日志文件路径。
	logFile, err := os.Open(logPath)                    // 以只读方式检查目标日志文件是否可访问。
	if err != nil {                                     // 区分缺失日志和服务端文件系统错误。
		if errors.Is(err, os.ErrNotExist) { // 检查日志文件或日志目录是否不存在。
			return Response{}, fmt.Errorf("%w: 日志文件 %q 不存在", ErrNotFound, request.File) // 返回日志资源不存在。
		} // 结束日志缺失判断。
		return Response{}, fmt.Errorf("%w: 检查日志文件失败: %v", ErrInternal, err) // 返回文件系统服务端错误。
	} // 结束日志文件状态检查。
	logInfo, err := logFile.Stat()     // 读取文件元信息以拒绝目录路径。
	closeErr := logFile.Close()        // 释放检查期间打开的日志文件。
	if err != nil || closeErr != nil { // 检查读取元信息或关闭文件是否失败。
		if err != nil { // 优先报告文件状态读取错误。
			return Response{}, fmt.Errorf("%w: 检查日志文件失败: %v", ErrInternal, err) // 返回文件系统服务端错误。
		} // 结束文件状态读取错误处理。
		return Response{}, fmt.Errorf("%w: 关闭日志文件失败: %v", ErrInternal, closeErr) // 返回文件系统服务端错误。
	} // 结束文件检查错误处理。
	if !logInfo.Mode().IsRegular() { // 确认目标路径是普通日志文件。
		return Response{}, fmt.Errorf("%w: 日志文件 %q 不存在", ErrNotFound, request.File) // 将非文件路径视作日志资源不存在。
	} // 结束日志文件类型检查。
	response := Response{File: request.File, GroupName: request.GroupName, UID: request.UID, RefreshHour: request.RefreshHour, EndBufferSeconds: request.EndBufferSeconds, AnalysisStatus: "success", Executions: []Execution{}, Warnings: []string{}} // 创建完整稳定响应。
	logDate, dateOK := parseLogDate(request.File)                                                                                                                                                                                                      // 严格解析文件名日期。
	var groups []GroupLog                                                                                                                                                                                                                              // 保存读取并适配后的配置组日志。
	var logErr error                                                                                                                                                                                                                                   // 保存配置组日志读取或解析错误。
	if dependencies.ReadLogAnalysis != nil {                                                                                                                                                                                                           // 优先使用可以报告错误的宿主日志解析器。
		groups, logErr = dependencies.ReadLogAnalysis(request.File) // 读取配置组日志并接收解析错误。
	} else { // 兼容已有只返回解析结果的依赖实现。
		groups = dependencies.LogAnalysis(request.File) // 即使日期未知也先尝试复用配置组日志分析结果。
	} // 结束日志解析器选择。
	if logErr != nil { // 检查配置组日志读取或解析是否失败。
		return Response{}, fmt.Errorf("%w: 解析配置组日志失败: %v", ErrInternal, logErr) // 将日志解析故障归类为服务端错误。
	} // 结束配置组日志错误检查。
	if dateOK { // 保存可确认日期。
		response.LogDate = logDate.Format("2006-01-02") // 返回标准本地日期。
	} else { // 文件名日期未知时保留结构化未知状态。
		response.AnalysisStatus = "date_unknown"                                               // 标记时间日期无法确认。
		response.Warnings = append(response.Warnings, "日志文件名没有唯一有效的 YYYYMMDD 日期，无法确认路线时间和刷新日") // 提示未知日期原因。
		response.Sync = SyncStatus{Status: "unknown", Message: "日志日期无法确认，未查询摩拉同步水位"}           // 未知日期时不查询无法安全关联的明细。
	} // 结束日期状态设置。
	var selected *GroupLog      // 保存精确匹配的目标配置组。
	for index := range groups { // 遍历日志解析结果。
		if groups[index].GroupName == request.GroupName && groups[index].TaskType == "group" { // 只选择同名配置组任务。
			selected = &groups[index] // 保存精确匹配结果。
			break                     // 结束配置组搜索。
		} // 结束配置组匹配判断。
	} // 结束日志配置组遍历。
	if selected == nil { // 目标配置组不存在时返回业务错误。
		return Response{}, fmt.Errorf("%w: 日志中没有配置组 %q", ErrNotFound, request.GroupName) // 返回配置组未记录错误。
	} // 结束目标配置组校验。
	catalog, catalogWarnings, err := dependencies.LoadCatalog(root) // 读取宿主解析的完整 pathing 路线库和怪物图鉴。
	if err != nil {                                                 // 检查完整路线目录读取结果。
		return Response{}, fmt.Errorf("%w: 读取锄地路线库失败: %v", ErrInternal, err) // 返回路线库读取错误。
	} // 结束路线库检查。
	response.Warnings = append(response.Warnings, catalogWarnings...) // 合并路线库解析警告。
	if !dateOK {                                                      // 未知文件日期不能创建摩拉查询窗口。
		response.Executions = unknownTimeline(*selected, request.EndBufferSeconds) // 保留原始日志时间与路线标识。
		if len(response.Executions) == 0 {                                         // 检查未知日期下是否识别到有效 JSON 路线。
			response.Warnings = append(response.Warnings, noJSONRoutesWarning()) // 说明没有可分析的 JSON 路线。
		} // 结束未知日期空结果提示。
		for executionIndex := range response.Executions { // 遍历未知日期分段。
			for routeIndex := range response.Executions[executionIndex].Routes { // 遍历路线标识。
				matchCatalogRoute(&response.Executions[executionIndex].Routes[routeIndex], catalog) // 执行严格路线库匹配。
			} // 结束路线目录匹配。
		} // 结束分段目录匹配。
		response.Summary = summarize(flattenRoutes(response.Executions)) // 汇总可确认的路线匹配状态。
		return response, nil                                             // 返回 date_unknown 且不查询摩拉明细。
	} // 结束未知日期处理。
	executions := rebuildTimeline(*selected, logDate, request.RefreshHour, request.EndBufferSeconds) // 修复跨午夜日期并构造路线窗口。
	response.Executions = executions                                                                 // 保存重建后的配置组分段。
	if len(response.Executions) == 0 {                                                               // 检查是否识别到有效 JSON 路线。
		response.Warnings = append(response.Warnings, noJSONRoutesWarning()) // 说明没有可分析的 JSON 路线。
	} // 结束空执行结果提示。
	for executionIndex := range response.Executions { // 逐段匹配路线库。
		for routeIndex := range response.Executions[executionIndex].Routes { // 遍历每条日志路线。
			route := &response.Executions[executionIndex].Routes[routeIndex] // 获取待匹配路线。
			matchCatalogRoute(route, catalog)                                // 依次按相对路径、info.name 和唯一 stem 精确匹配。
		} // 结束单段路线匹配。
	} // 结束全部路线匹配。
	allRoutes := flattenRoutes(response.Executions)                                                                // 建立全局路线窗口索引。
	queryDates := touchedRefreshDates(allRoutes, request.RefreshHour)                                              // 计算窗口触及的原神刷新日。
	records, err := loadRefreshRecords(request.UID, queryDates, request.RefreshHour, dependencies.QueryRefreshDay) // 按刷新日还原原始明细。
	if err != nil {                                                                                                // 检查日/月归档还原结果。
		return Response{}, fmt.Errorf("%w: 读取摩拉刷新日明细失败: %v", ErrInternal, err) // 不把不完整归档误报为零收益。
	} // 结束归档明细检查。
	assignRecords(allRoutes, records, request.EndBufferSeconds, dependencies.ClassifyReward, &response.Warnings)        // 核心窗口优先并对缓冲记录做最近结束时间唯一分配。
	response.Summary = summarize(allRoutes)                                                                             // 汇总路线库预期和实际收益。
	watermark := dependencies.Watermark(request.UID)                                                                    // 读取指定 UID 的摩拉同步水位。
	response.Sync = evaluateSync(watermark, latestMatchedTime(allRoutes), latestWindowEnd(allRoutes), response.Summary) // 保守判断同步完整性。
	addLegendaryWarnings(allRoutes, &response.Warnings)                                                                 // 单独提示 3000 摩拉档位预期和实得差异。
	return response, nil                                                                                                // 返回成功分析结果。
} // 结束收益分析。

// parseLogDate 只接受文件名中唯一且能往返格式化的 YYYYMMDD 日期。
func parseLogDate(file string) (time.Time, bool) { // 返回文件日期和有效状态。
	base := filepath.Base(file)                               // 限定日期只从日志文件名中读取。
	matches := logDatePattern.FindAllStringSubmatch(base, -1) // 提取全部八位数字日期候选。
	if len(matches) != 1 || len(matches[0]) != 2 {            // 多个日期片段或未找到日期均不可确认。
		return time.Time{}, false // 返回未知日期。
	} // 结束日期片段数量检查。
	index := strings.Index(base, matches[0][1])                                                             // 查找唯一日期候选在文件名中的位置。
	if (index > 0 && isASCIIDigit(base[index-1])) || (index+8 < len(base) && isASCIIDigit(base[index+8])) { // 拒绝八位以上数字串中的部分匹配。
		return time.Time{}, false // 返回非独立日期候选。
	} // 结束数字边界校验。
	parsed, err := time.ParseInLocation("20060102", matches[0][1], time.Local) // 使用严格八位日期布局解析。
	if err != nil || parsed.Format("20060102") != matches[0][1] {              // 拒绝无效日历日期和宽松解析结果。
		return time.Time{}, false // 返回日期无效。
	} // 结束日期合法性校验。
	return parsed, true // 返回本地文件日期。
} // 结束日志日期解析。

// isASCIIDigit 判断文件名边界字符是否为 ASCII 数字。
func isASCIIDigit(value byte) bool { // 检查日期候选左右边界。
	return value >= '0' && value <= '9' // 返回数字字符判断结果。
} // 结束数字边界判断。

// unknownTimeline 在未知文件日期时保留原始时间文本但不构造可查询窗口。
func unknownTimeline(group GroupLog, buffer int) []Execution { // 构造不带推测日期的配置组响应。
	result := make([]Execution, len(group.Segments)) // 初始化配置组分段数组。
	openEnds := make([]bool, len(group.Segments))    // 保存原始未闭合分段标记。
	for index, segment := range group.Segments {     // 复制日志解析器返回的原始分段。
		openEnds[index] = strings.TrimSpace(segment.EndTime) == ""                                                                        // 记录原始结束时间是否为空。
		result[index] = Execution{SegmentIndex: index, StartTime: segment.StartTime, EndTime: segment.EndTime, Routes: []RouteAnalysis{}} // 保存未经日期重建的段边界。
	} // 结束分段复制。
	for _, logRoute := range group.Routes { // 遍历日志中的路线子任务。
		identifier, valid := jsonRouteIdentifier(logRoute.JsonName) // 仅提取有效的 JSON 路线标识。
		if !valid {                                                 // 跳过 JS 脚本及非 JSON 子任务。
			continue // 不将非路线项目放入分析结果。
		} // 结束路线标识回退。
		if len(result) == 0 { // 日志缺少段数据时为路线任务建立占位段。
			result = append(result, Execution{SegmentIndex: 0, Routes: []RouteAnalysis{}}) // 添加没有日期边界的分段。
		} // 结束占位段处理。
		index := 0                      // 默认归属第一个日志段。
		for candidate := range result { // 按时分秒近似选取所属分段。
			if parseClock(logRoute.StartTime) >= parseClock(result[candidate].StartTime) { // 只比较时分秒而不推断自然日期。
				index = candidate // 保存较近的分段位置。
			} // 结束分段候选比较。
		} // 结束分段候选搜索。
		inProgress := strings.TrimSpace(logRoute.EndTime) == "" // 检查路线是否仍在运行。
		judgement := "not_recorded"                             // 初始化目录匹配前的路线判定。
		windowEnd := logRoute.EndTime                           // 保留原始路线结束时间。
		warnings := []string{}                                  // 初始化路线级提示。
		if inProgress {                                         // 运行中路线暂不判断漏怪。
			windowEnd = ""                                // 留空尚未发生的窗口结束时间。
			judgement = "insufficient_data"               // 防止运行中路线被标记为漏怪。
			warnings = append(warnings, "路线正在执行中，暂不判定漏怪") // 说明当前路线尚未结束。
		} // 结束运行中路线提示。
		route := RouteAnalysis{RouteLogName: identifier, RouteKey: normalizeRouteIdentifier(identifier), CatalogStatus: "not_recorded", Judgement: judgement, Window: RouteWindow{Start: logRoute.StartTime, End: windowEnd, EndBufferSeconds: buffer, RefreshDates: []string{}}, ExpectedCounts: ExpectedCounts{}, ActualCounts: ActualCounts{}, MissingCounts: MissingCounts{}, Warnings: warnings, inProgress: inProgress, assigned: map[string]bool{}} // 创建无日期路线响应。
		result[index].Routes = append(result[index].Routes, route)                                                                                                                                                                                                                                                                                                                                                                                         // 添加路线到日志分段。
	} // 结束路线任务遍历。
	for index := range result { // 回填未知日期开放分段的展示结束时间。
		if index >= len(openEnds) || !openEnds[index] || len(result[index].Routes) == 0 { // 只处理原始未闭合且含路线的分段。
			continue // 跳过闭合或空分段。
		} // 结束开放分段筛选。
		lastRoute := result[index].Routes[len(result[index].Routes)-1] // 按日志顺序取最后一条路线。
		result[index].EndTime = lastRoute.Window.End                   // 优先采用最后路线的原始结束时间。
		if strings.TrimSpace(result[index].EndTime) == "" {            // 末条路线仍在运行时使用其开始时间。
			result[index].EndTime = lastRoute.Window.Start // 避免分段展示开始到开始的空值。
		} // 结束未知日期分段终点回填。
	} // 结束未知日期分段时间更新。
	return nonEmptyExecutions(result) // 丢弃没有 JSON 路线的执行分段。
} // 结束未知日期时间轴生成。

// jsonRouteIdentifier 只接受非 JS 子任务中以 .json 结尾的路线标识。
func jsonRouteIdentifier(jsonName string) (string, bool) { // 返回有效 JSON 路线标识和校验状态。
	if strings.Contains(jsonName, "开始执行JS脚本") { // JS 脚本条目不属于地图路线。
		return "", false // 直接忽略脚本任务。
	} // 结束 JS 脚本筛选。
	identifier := quotedRouteIdentifier(jsonName) // 优先提取引号内的路线标识。
	if identifier == "" {                         // 兼容解析器直接提供 JSON 文件名的情况。
		identifier = strings.TrimSpace(jsonName)                                       // 将原始字段作为路线标识候选。
		if strings.Contains(identifier, "开始执行") || strings.Contains(identifier, "→") { // 原始日志描述文本不能作为文件名回退。
			return "", false // 只接受字段本身就是路径或文件名的情况。
		} // 结束原始路径形态检查。
	} // 结束原始字段回退。
	if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(identifier)), ".json") { // 只保留 JSON 路线文件。
		return "", false // 丢弃无效扩展名的子任务。
	} // 结束 JSON 扩展名检查。
	return strings.TrimSpace(identifier), true // 返回清理后的有效路线标识。
} // 结束 JSON 路线标识筛选。

// noJSONRoutesWarning 返回没有可分析路线时的稳定提示。
func noJSONRoutesWarning() string { // 提供清晰的空结果原因。
	return "未识别到有效的 .json 路线，执行分析结果为空" // 返回顶层诊断提示。
} // 结束空路线提示。

// nonEmptyExecutions 只保留至少包含一条 JSON 路线的配置组分段。
func nonEmptyExecutions(executions []Execution) []Execution { // 清理空执行分段并保持稳定顺序。
	result := make([]Execution, 0, len(executions)) // 创建非空分段结果数组。
	for _, execution := range executions {          // 遍历已构造的分段。
		if len(execution.Routes) == 0 { // 空分段不进入展示结果。
			continue // 跳过没有路线的分段。
		} // 结束空分段检查。
		result = append(result, execution) // 保留含路线的分段。
	} // 结束分段过滤。
	return result // 返回稳定的非空分段数组。
} // 结束执行分段过滤。

// parseClock 将时间文本转成当天秒数供未知日期展示排序。
func parseClock(value string) int { // 提取时分秒作为排序提示。
	parsed := parseTimestamp(value) // 先尝试完整日期时间格式。
	if !parsed.IsZero() {           // 完整时间解析成功时直接读取时分秒。
		return parsed.Hour()*3600 + parsed.Minute()*60 + parsed.Second() // 返回当天秒数。
	} // 结束完整时间解析。
	for _, layout := range []string{"15:04:05.999999999", "15:04:05"} { // 兼容不带日期的时间格式。
		if parsed, err := time.Parse(layout, strings.TrimSpace(value)); err == nil { // 尝试解析时分秒文本。
			return parsed.Hour()*3600 + parsed.Minute()*60 + parsed.Second() // 返回当天秒数。
		} // 结束时间格式尝试。
	} // 结束格式遍历。
	return -1 // 返回不可排序标记。
} // 结束时分秒读取。

// rebuildTimeline 根据日志文件日期恢复段和路线的跨午夜本地时刻。
func rebuildTimeline(group GroupLog, logDate time.Time, refreshHour, buffer int) []Execution { // 生成可分配路线窗口的分段列表。
	base := time.Date(logDate.Year(), logDate.Month(), logDate.Day(), 0, 0, 0, 0, time.Local) // 创建严格日志日期午夜锚点。
	segments := append([]LogSegment{}, group.Segments...)                                     // 复制日志分段避免改动调用方数据。
	executions := make([]Execution, len(segments))                                            // 按原始顺序创建执行结果。
	openEnds := make([]bool, len(segments))                                                   // 记录每个分段的原始开放结束状态。
	var cursor time.Time                                                                      // 保存上一分段结束时刻用于跨午夜递增。
	for index := range segments {                                                             // 重建每个配置组执行分段。
		start, startOK := timestampOnOrAfter(segments[index].StartTime, base, cursor) // 将段开始时间放置到文件日期或其后。
		if !startOK {                                                                 // 丢弃无法解析的开始时间。
			continue // 保留空时间段并继续处理。
		} // 结束开始时间检查。
		openEnds[index] = strings.TrimSpace(segments[index].EndTime) == ""      // 保存分段原始结束时间是否为空。
		end, endOK := timestampOnOrAfter(segments[index].EndTime, start, start) // 将段结束时间修正到开始之后。
		if openEnds[index] {                                                    // 开放分段不伪造结束边界。
			segments[index].EndTime = "" // 留空供归属逻辑使用开放区间。
		} else if !endOK || end.Before(start) { // 无效的非空结束时间沿用安全起点。
			end = start                                                 // 避免生成反向查询窗口。
			segments[index].EndTime = end.Format("2006-01-02 15:04:05") // 保存修正后的闭合边界。
		} else { // 保留正常闭合分段的标准化结束时间。
			segments[index].EndTime = end.Format("2006-01-02 15:04:05") // 保存修正后的闭合边界。
		} // 结束结束时间修正。
		segments[index].StartTime = start.Format("2006-01-02 15:04:05")                                                                                       // 保存修正后的开始时间。
		executions[index] = Execution{SegmentIndex: index, StartTime: segments[index].StartTime, EndTime: segments[index].EndTime, Routes: []RouteAnalysis{}} // 初始化分段响应。
		cursor = end                                                                                                                                          // 更新下一个配置组分段的日期下界。
		if openEnds[index] {                                                                                                                                  // 开放分段只用开始时间作为后续日期下界。
			cursor = start // 避免将未结束分段压成闭合的零长度区间。
		} // 结束开放分段日期锚点更新。
	} // 结束配置组分段日期重建。
	for _, subtask := range group.Routes { // 按日志中的路线子任务顺序处理。
		identifier, valid := jsonRouteIdentifier(subtask.JsonName) // 只解析有效的 JSON 路线标识。
		if !valid {                                                // 忽略 JS 脚本和其他非 JSON 项。
			continue // 非路线任务不进入执行结果。
		} // 结束路线标识回退。
		start, startOK := timestampOnOrAfter(subtask.StartTime, base, time.Time{}) // 先按文件日期解析路线开始时间。
		if !startOK {                                                              // 无有效开始时路线无法分配给执行分段。
			continue // 跳过无法建立窗口的子任务。
		} // 结束路线开始时间检查。
		segmentIndex := findContainingSegment(start, segments, openEnds) // 查找路线开始时刻所属的日志分段。
		if segmentIndex < 0 {                                            // 分段边界舍入时尝试跨午夜后再查找。
			for index := range segments { // 遍历配置组分段。
				candidate := start                                                // 复制路线开始候选。
				for candidate.Before(parseTimestamp(segments[index].StartTime)) { // 只对跨午夜候选递增自然日。
					candidate = candidate.AddDate(0, 0, 1) // 推进到后一个自然日。
				} // 结束候选日期推进。
				if findContainingSegment(candidate, segments, openEnds) == index { // 检查递增后的路线是否处于当前段。
					start, segmentIndex = candidate, index // 保存所属段和修正时刻。
					break                                  // 结束分段查找。
				} // 结束段归属检查。
			} // 结束跨午夜段查找。
		} // 结束初次分段匹配。
		if segmentIndex < 0 { // 无法关联日志分段则不虚构执行关系。
			continue // 跳过孤立子任务。
		} // 结束分段归属校验。
		segmentStart := parseTimestamp(segments[segmentIndex].StartTime)             // 获取当前段开始日期锚点。
		start, _ = timestampOnOrAfter(subtask.StartTime, segmentStart, segmentStart) // 按所属段日期校准路线开始时间。
		inProgress := strings.TrimSpace(subtask.EndTime) == ""                       // 记录路线原始结束时间是否为空。
		end, endOK := timestampOnOrAfter(subtask.EndTime, start, start)              // 修复路线结束时间跨午夜。
		if inProgress || !endOK || end.Before(start) {                               // 未结束或时间无效时不扩大统计窗口。
			end = start // 保持窗口为零长度而不扩大统计范围。
		} // 结束路线结束时间修正。
		judgement := "not_recorded"                                                                         // 初始化路线目录匹配前的判定。
		warnings := []string{}                                                                              // 初始化路线级提示。
		windowEnd := end                                                                                    // 初始化展示窗口结束时间。
		refreshDates := refreshDatesBetween(start, end.Add(time.Duration(buffer)*time.Second), refreshHour) // 计算已结束路线触及的刷新日。
		if inProgress {                                                                                     // 运行中路线不建立可查询的结束窗口。
			judgement = "insufficient_data"               // 保持路线暂未完成的判定。
			windowEnd = time.Time{}                       // 留空尚未发生的窗口结束时间。
			refreshDates = []string{}                     // 避免查询运行中路线的刷新日。
			warnings = append(warnings, "路线正在执行中，暂不判定漏怪") // 说明当前路线尚未结束。
		} // 结束运行中路线窗口处理。
		bufferEnd := end.Add(time.Duration(buffer) * time.Second) // 计算包含缓冲秒数的查询终点。
		windowText := ""                                          // 初始化路线窗口结束文本。
		if !windowEnd.IsZero() {                                  // 仅为已结束路线生成结束文本。
			windowText = bufferEnd.Format("2006-01-02 15:04:05") // 保存含缓冲区的窗口结束时间。
		} // 结束展示时间设置。
		route := RouteAnalysis{RouteLogName: identifier, RouteKey: normalizeRouteIdentifier(identifier), RouteName: "", CatalogStatus: "not_recorded", Judgement: judgement, ExpectedCounts: ExpectedCounts{}, ActualCounts: ActualCounts{}, MissingCounts: MissingCounts{}, Warnings: warnings, start: start, end: end, inProgress: inProgress, assigned: map[string]bool{}} // 初始化路线分析。
		route.Window = RouteWindow{Start: start.Format("2006-01-02 15:04:05"), End: windowText, EndBufferSeconds: buffer, RefreshDates: refreshDates}                                                                                                                                                                                                                         // 创建路线查询窗口。
		executions[segmentIndex].Routes = append(executions[segmentIndex].Routes, route)                                                                                                                                                                                                                                                                                      // 添加到所属配置组分段。
	} // 结束路线子任务处理。
	for index := range executions { // 回填运行中分段的展示结束时间。
		if !openEnds[index] || len(executions[index].Routes) == 0 { // 只处理包含路线的开放分段。
			continue // 跳过闭合或空分段。
		} // 结束开放分段筛选。
		lastRoute := executions[index].Routes[len(executions[index].Routes)-1] // 按日志顺序选取该段最后一条路线。
		latest := lastRoute.end                                                // 结束时间为空的路线内部以其开始时间作为展示边界。
		if !latest.IsZero() {                                                  // 检查是否存在可展示的路线时间。
			executions[index].EndTime = latest.Format("2006-01-02 15:04:05") // 避免展示开始到开始的零长度分段。
		} // 结束展示结束时间回填。
	} // 结束开放分段时间回填。
	return nonEmptyExecutions(executions) // 返回含 JSON 路线的分段。
} // 结束时间轴重建。

// timestampOnOrAfter 按日志文件日期读取时间，并在需要时递增到后续自然日。
func timestampOnOrAfter(value string, base, lowerBound time.Time) (time.Time, bool) { // 返回不早于下界的本地日志时刻。
	parsed := parseTimestamp(value)       // 解析日志时间字段。
	if parsed.IsZero() || base.IsZero() { // 拒绝空时间和空日期锚点。
		return time.Time{}, false // 返回解析失败。
	} // 结束时间锚点校验。
	result := time.Date(base.Year(), base.Month(), base.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), time.Local) // 使用文件日期保留时分秒。
	if !lowerBound.IsZero() {                                                                                                                    // 有先后约束时允许时间跨午夜递增。
		for result.Before(lowerBound) { // 直到候选时间不早于执行下界。
			result = result.AddDate(0, 0, 1) // 每次递增一天以修复跨午夜。
		} // 结束日期递增。
	} // 结束先后约束处理。
	return result, true // 返回本地标准时间。
} // 结束日志时间重建。

// parseTimestamp 兼容解析器输出的横线和斜线本地时间。
func parseTimestamp(value string) time.Time { // 解析 BetterGI 日志分析时间文本。
	text := strings.TrimSpace(value)                                  // 清理日志时间或同步水位两侧空白。
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} { // 兼容含明确时区的同步水位时间。
		if parsed, err := time.Parse(layout, text); err == nil { // 尝试解析 RFC3339 时间戳。
			return parsed.In(time.Local) // 统一转换成本地时间供窗口比较。
		} // 结束带时区格式解析。
	} // 结束 RFC3339 格式遍历。
	for _, layout := range []string{"2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05", "2006/01/02 15:04:05.999999999", "2006/01/02 15:04:05"} { // 按支持的本地时间格式解析。
		if parsed, err := time.ParseInLocation(layout, text, time.Local); err == nil { // 尝试本地时区解析。
			return parsed // 返回第一个成功结果。
		} // 结束单格式解析。
	} // 结束时间格式遍历。
	return time.Time{} // 返回零时间表示无效。
} // 结束日志时间解析。

// findContainingSegment 返回时间点所在的第一个配置组时间分段。
func findContainingSegment(at time.Time, segments []LogSegment, openEnds []bool) int { // 精确查找路线开始时间所属分段。
	for index, segment := range segments { // 遍历配置组执行分段。
		start, end := parseTimestamp(segment.StartTime), parseTimestamp(segment.EndTime) // 解析分段边界。
		if start.IsZero() || at.Before(start) {                                          // 忽略无效分段及开始时间之前的路线。
			continue // 继续查找其他分段。
		} // 结束分段开始时间检查。
		if index < len(openEnds) && openEnds[index] { // 开放分段上界取下一个有效分段开始时间。
			var nextStart time.Time                                              // 初始化后续分段开始时间。
			for nextIndex := index + 1; nextIndex < len(segments); nextIndex++ { // 查找紧随其后的有效分段。
				nextStart = parseTimestamp(segments[nextIndex].StartTime) // 读取后续分段开始时间。
				if !nextStart.IsZero() {                                  // 找到有效上界后结束查找。
					break // 使用最近的后续分段作为开放区间上界。
				} // 结束后续分段有效性检查。
			} // 结束开放区间上界搜索。
			if nextStart.IsZero() || at.Before(nextStart) { // 最后一段无上界，其他开放段不含下一段起点。
				return index // 返回开放分段归属。
			} // 结束开放分段范围判断。
			continue // 到达下一段后继续匹配后续分段。
		} // 结束开放分段判断。
		if !end.IsZero() && !at.After(end) { // 闭合分段的起止边界均包含。
			return index // 返回所属分段下标。
		} // 结束分段范围判断。
	} // 结束分段遍历。
	return -1 // 返回未找到标记。
} // 结束分段查找。

// quotedRouteIdentifier 从日志 JsonName 读取引号内的路线标识。
func quotedRouteIdentifier(value string) string { // 返回第一段双引号内的文本。
	matches := quotedRoutePattern.FindStringSubmatch(value) // 精确定位日志引号内容。
	if len(matches) != 2 {                                  // 没有完整引号时保持未记录状态。
		return "" // 返回空标识。
	} // 结束匹配检查。
	return strings.TrimSpace(matches[1]) // 返回清理后的路线相对路径或名称。
} // 结束日志路线名提取。

// normalizeRouteIdentifier 将路线标识转成适用于精确比较的斜杠相对路径。
func normalizeRouteIdentifier(value string) string { // 规范化日志路线标识。
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/")) // 统一 Windows 路径分隔符。
	if index := strings.LastIndex(value, "/pathing/"); index >= 0 { // 从绝对 BetterGI 路径提取 pathing 相对部分。
		value = value[index+len("/pathing/"):] // 丢弃 BetterGI 安装根路径。
	} else if strings.HasPrefix(strings.ToLower(value), "pathing/") { // 兼容以 pathing/ 开头的路线标识。
		value = value[len("pathing/"):] // 移除 pathing 根目录标记。
	} // 结束路线库根路径清理。
	value = strings.TrimPrefix(value, "./")                             // 去除当前目录标记。
	value = filepath.ToSlash(filepath.Clean(filepath.FromSlash(value))) // 规范相对路径组件。
	value = strings.TrimPrefix(value, "./")                             // 清理 Windows 文件系统返回的当前目录前缀。
	return value                                                        // 返回相对路径或路线名称。
} // 结束路线标识规范化。

// matchCatalogRoute 按路径、展示名、唯一文件 stem 的顺序执行精确匹配。
func matchCatalogRoute(route *RouteAnalysis, catalog []CatalogRoute) { // 设置路线库状态和预计档位。
	if strings.TrimSpace(route.RouteLogName) == "" { // 缺少日志路线标识时保留 not_recorded。
		route.CatalogStatus, route.Judgement = "not_recorded", "not_recorded" // 设置缺失日志状态。
		return                                                                // 结束未记录匹配。
	} // 结束空路线名处理。
	identifier := normalizeRouteIdentifier(route.RouteLogName) // 规范化日志路线相对路径。
	pathCandidates := []CatalogRoute{}                         // 建立精确相对路径候选。
	for _, candidate := range catalog {                        // 遍历完整路线库。
		if identifier == normalizeRouteIdentifier(candidate.Key) { // 规范化相对路径后区分大小写精确比较。
			pathCandidates = append(pathCandidates, candidate) // 保存完全相同的路线键。
		} // 结束相对路径相等判断。
	} // 结束路线库扫描。
	if resolveCatalogCandidates(route, pathCandidates) { // 路径层命中或产生歧义时停止降级。
		return // 返回最高优先级匹配结果。
	} // 结束路径层解析。
	nameCandidates := []CatalogRoute{}  // 建立 info.name 精确候选。
	for _, candidate := range catalog { // 遍历完整路线库。
		if candidate.Name == strings.TrimSpace(route.RouteLogName) { // info.name 使用区分大小写的精确匹配。
			nameCandidates = append(nameCandidates, candidate) // 保存展示名相等路线。
		} // 结束展示名比较。
	} // 结束展示名扫描。
	if resolveCatalogCandidates(route, nameCandidates) { // 展示名命中或歧义时不再降级。
		return // 返回展示名匹配结果。
	} // 结束展示名解析。
	stem := strings.TrimSuffix(filepath.Base(identifier), filepath.Ext(identifier)) // 提取唯一文件名 stem。
	if stem == "" {                                                                 // 没有有效文件 stem 时判定为非锄地路线。
		route.CatalogStatus, route.Judgement = "non_hoe_route", "non_hoe_route" // 设置未收录路线状态。
		return                                                                  // 结束文件名匹配。
	} // 结束 stem 校验。
	stemCandidates := []CatalogRoute{}  // 建立文件 stem 候选。
	for _, candidate := range catalog { // 遍历完整路线库。
		candidateStem := strings.TrimSuffix(filepath.Base(candidate.FileName), filepath.Ext(candidate.FileName)) // 提取路线库文件 stem。
		if candidateStem == stem {                                                                               // 文件 stem 必须完整相等。
			stemCandidates = append(stemCandidates, candidate) // 保存唯一键候选。
		} // 结束 stem 精确比较。
	} // 结束 stem 扫描。
	if !resolveCatalogCandidates(route, stemCandidates) { // 路径、info.name 和唯一 stem 均未命中。
		route.CatalogStatus, route.Judgement = "non_hoe_route", "non_hoe_route" // 明确标记未收录锄地路线。
	} // 结束无匹配处理。
} // 结束路线库精确匹配。

// resolveCatalogCandidates 处理某一精确匹配优先级的零个、一个或多个候选。
func resolveCatalogCandidates(route *RouteAnalysis, candidates []CatalogRoute) bool { // 返回当前匹配优先级是否结束查找。
	if len(candidates) == 0 { // 空候选允许尝试下一匹配优先级。
		return false // 返回继续查找。
	} // 结束候选为空判断。
	if len(candidates) > 1 { // 多个候选必须显式标记 ambiguous。
		route.CatalogStatus = "ambiguous" // 保存歧义目录状态。
		if !route.inProgress {            // 运行中路线的判定保持暂未完成。
			route.Judgement = "ambiguous" // 保存歧义判定。
		} // 结束运行中歧义判定保护。
		route.Warnings = append(route.Warnings, "路线标识精确匹配到多个路线库候选") // 记录不采用任意候选的原因。
		return true                                                 // 结束匹配并避免降级选择。
	} // 结束多候选处理。
	candidate := candidates[0]                                      // 读取唯一匹配路线。
	route.RouteKey, route.RouteName = candidate.Key, candidate.Name // 保存规范路线键和展示名。
	route.CatalogStatus = "matched"                                 // 设置唯一目录匹配状态。
	if !route.inProgress {                                          // 仅已结束路线可以得到完整收益判定。
		route.Judgement = "match" // 设置唯一目录匹配后的初始收益状态。
	} // 结束运行中路线判定保护。
	route.ExpectedMora = candidate.ExpectedMora                                                                                                           // 保存路线预计摩拉。
	route.ExpectedCounts = ExpectedCounts{Small: candidate.ExpectedSmall, Elite: candidate.ExpectedElite, Legendary3000: candidate.ExpectedLegendary3000} // 保存预计档位。
	return true                                                                                                                                           // 返回匹配完成。
} // 结束精确候选处理。

// flattenRoutes 返回所有分段中的路线指针。
func flattenRoutes(executions []Execution) []*RouteAnalysis { // 建立稳定的全局路线索引。
	result := []*RouteAnalysis{}             // 初始化路线指针集合。
	for executionIndex := range executions { // 遍历分段。
		for routeIndex := range executions[executionIndex].Routes { // 遍历当前段路线。
			result = append(result, &executions[executionIndex].Routes[routeIndex]) // 保存可更新路线指针。
		} // 结束当前分段路线遍历。
	} // 结束分段遍历。
	return result // 返回路线指针集合。
} // 结束路线展开。

// refreshDateKey 按 t 减刷新小时得到原神游戏日日期键。
func refreshDateKey(at time.Time, refreshHour int) string { // 计算一个本地时刻所属游戏日。
	return at.In(time.Local).Add(-time.Duration(refreshHour) * time.Hour).Format("2006-01-02") // 按刷新日偏移返回日期。
} // 结束刷新日计算。

// refreshDatesBetween 返回包含窗口两端的全部刷新日键。
func refreshDatesBetween(start, end time.Time, refreshHour int) []string { // 枚举路线窗口触及的游戏日。
	if start.IsZero() || end.IsZero() { // 无有效窗口时返回稳定空数组。
		return []string{} // 返回空日期列表。
	} // 结束时间有效性检查。
	first, _ := time.ParseInLocation("2006-01-02", refreshDateKey(start, refreshHour), time.Local) // 解析第一个刷新日日期。
	last, _ := time.ParseInLocation("2006-01-02", refreshDateKey(end, refreshHour), time.Local)    // 解析最后一个刷新日日期。
	result := []string{}                                                                           // 初始化日期列表。
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {                               // 按本地自然日枚举游戏日。
		result = append(result, day.Format("2006-01-02")) // 添加一个刷新日键。
	} // 结束日期枚举。
	return result // 返回触及日期。
} // 结束刷新日列表生成。

// touchedRefreshDates 聚合全部可匹配路线窗口触及的刷新日。
func touchedRefreshDates(routes []*RouteAnalysis, refreshHour int) []string { // 返回去重后的刷新日列表。
	seen := map[string]bool{}      // 建立刷新日去重集合。
	for _, route := range routes { // 遍历路线窗口。
		if route.CatalogStatus != "matched" || route.inProgress { // 未匹配或运行中路线不参与明细查询。
			continue // 跳过非锄地路线和歧义路线。
		} // 结束目录状态筛选。
		for _, date := range route.Window.RefreshDates { // 遍历路线触及日期。
			seen[date] = true // 保存去重日期。
		} // 结束路线刷新日遍历。
	} // 结束路线遍历。
	result := make([]string, 0, len(seen)) // 初始化排序结果。
	for date := range seen {               // 收集刷新日键。
		result = append(result, date) // 添加日期。
	} // 结束集合遍历。
	sort.Strings(result) // 保证刷新日顺序稳定。
	return result        // 返回日期集合。
} // 结束触及刷新日聚合。

// loadRefreshRecords 通过刷新日还原函数查询原始明细，并适配自定义刷新小时。
func loadRefreshRecords(uid string, dates []string, refreshHour int, queryRefreshDay func(string, string) ([]Record, error)) ([]Record, error) { // 加载去重前的刷新日明细。
	if len(dates) == 0 { // 没有路线窗口时不触碰摩拉数据库。
		return []Record{}, nil // 返回稳定空记录。
	} // 结束空日期处理。
	seenDates := map[string]bool{} // 记录已查询的固定四点刷新日。
	result := []Record{}           // 初始化原始明细数组。
	for _, date := range dates {   // 遍历目标刷新日期。
		day, err := time.ParseInLocation("2006-01-02", date, time.Local) // 解析目标日期。
		if err != nil {                                                  // 检查刷新日格式。
			return nil, fmt.Errorf("刷新日格式无效 %q: %w", date, err) // 返回日期数据错误。
		} // 结束日期解析检查。
		customStart := time.Date(day.Year(), day.Month(), day.Day(), refreshHour, 0, 0, 0, time.Local) // 计算请求刷新日实际起点。
		customEnd := customStart.AddDate(0, 0, 1).Add(-time.Nanosecond)                                // 计算请求刷新日实际终点。
		fixedStartDate := refreshDateKey(customStart, defaultRefreshHour)                              // 映射到模型支持的四点刷新日。
		fixedEndDate := refreshDateKey(customEnd, defaultRefreshHour)                                  // 映射自定义刷新日终点覆盖的固定刷新日。
		queryDates := []string{fixedStartDate}                                                         // 初始化固定刷新日查询列表。
		if fixedEndDate != fixedStartDate {                                                            // 自定义边界横跨两个四点归档时补查终点归档。
			queryDates = append(queryDates, fixedEndDate) // 添加终点所在固定刷新日。
		} // 结束固定刷新日映射。
		for _, queryDate := range queryDates { // 遍历覆盖目标游戏日的归档日期。
			if seenDates[queryDate] { // 跳过已还原过的归档窗口。
				continue // 避免重复查询同一日期。
			} // 结束查询去重。
			seenDates[queryDate] = true                          // 标记日期已查询。
			records, queryErr := queryRefreshDay(uid, queryDate) // 使用宿主提供的按刷新日归档还原查询。
			if queryErr != nil {                                 // 归档不完整时不能误报零收益。
				return nil, queryErr // 返回归档错误。
			} // 结束归档读取检查。
			result = append(result, records...) // 合并还原出的原始明细。
		} // 结束相邻归档查询。
	} // 结束目标刷新日遍历。
	return result, nil // 保留归档展开的全部原始明细，包括字段相同的合法重复掉落。
} // 结束摩拉明细加载。

// assignRecords 先分配所有核心窗口，再将缓冲记录分给结束最近的唯一路线。
func assignRecords(routes []*RouteAnalysis, records []Record, buffer int, classify func(int, string, int) (string, bool), warnings *[]string) { // 保证每条原始记录最多计入一条路线。
	for recordIndex, record := range records { // 遍历原始摩拉明细并保留合法同字段重复掉落。
		at := parseTimestamp(record.Time) // 解析摩拉记录本地时间。
		if at.IsZero() {                  // 无法解析时间的记录不能安全归属。
			continue // 跳过未知时间记录。
		} // 结束记录时间检查。
		classified, ok := classify(record.ActionID, record.Action, record.Num) // 复用项目两档怪物摩拉分类和 BBOSS 排除规则。
		if !ok {                                                               // 排除非怪物来源、非正数和 BBOSS。
			continue // 继续处理有效怪物摩拉。
		} // 结束怪物来源分类。
		key := fmt.Sprintf("%s#%d", moraleRecordKey(record), recordIndex) // 组合来源字段与序号保证单次查询内记录唯一。
		core := []*RouteAnalysis{}                                        // 建立核心窗口候选路线。
		for _, route := range routes {                                    // 遍历路线窗口。
			if route.CatalogStatus == "matched" && !route.inProgress && !at.Before(route.start) && !at.After(route.end) { // 核心窗口包含开始和结束两端。
				core = append(core, route) // 保存核心命中路线。
			} // 结束核心窗口判断。
		} // 结束路线核心窗口扫描。
		if len(core) > 0 { // 核心窗口命中优先于任何缓冲区。
			target := nearestEndingRoute(core, at)     // 对重叠核心窗口选结束时间最近的路线。
			addRecord(target, record, classified, key) // 分配核心窗口记录。
			continue                                   // 核心记录不再进入缓冲分配。
		} // 结束核心优先逻辑。
		bufferCandidates := []*RouteAnalysis{} // 建立路线结束缓冲候选。
		for _, route := range routes {         // 遍历可匹配路线。
			if route.CatalogStatus != "matched" || route.inProgress || at.Before(route.end) { // 缓冲记录必须发生在已结束路线的核心结束之后。
				continue // 跳过非匹配路线或核心时间内记录。
			} // 结束缓冲起点判断。
			if at.Sub(route.end) <= time.Duration(buffer)*time.Second { // 只接受配置秒数内的结束缓冲。
				bufferCandidates = append(bufferCandidates, route) // 保存缓冲候选路线。
			} // 结束缓冲范围判断。
		} // 结束缓冲候选扫描。
		if len(bufferCandidates) == 0 { // 无路线窗口可接收该记录。
			continue // 不将窗口外收益计入锄地路线。
		} // 结束无候选处理。
		target, unique := uniqueNearestEndingRoute(bufferCandidates, at) // 选择最近结束且唯一领先的路线。
		if !unique {                                                     // 等距缓冲候选无法唯一归属。
			*warnings = append(*warnings, fmt.Sprintf("摩拉明细 %s 同时落在多条路线的等距缓冲区，未分配", record.Time)) // 提示为避免重复计数而跳过。
			continue                                                                              // 确保不重复计数。
		} // 结束等距候选处理。
		addRecord(target, record, classified, key) // 唯一分配结束缓冲记录。
	} // 结束摩拉记录分配。
	for _, route := range routes { // 按已分配记录计算每条路线差值。
		if route.CatalogStatus != "matched" || route.inProgress { // 目录未匹配或运行中路线不计算收益差值。
			continue // 保留相应目录状态。
		} // 结束目录匹配状态筛选。
		route.MissingCounts = MissingCounts{Small: maxInt(0, route.ExpectedCounts.Small-route.ActualCounts.Small), Elite: maxInt(0, route.ExpectedCounts.Elite-route.ActualCounts.Elite), Legendary3000Gap: maxInt(0, route.ExpectedCounts.Legendary3000-route.ActualCounts.Legendary3000)} // 计算各档缺失数量。
		if route.MissingCounts.Small > 0 || route.MissingCounts.Elite > 0 || route.MissingCounts.Legendary3000Gap > 0 {                                                                                                                                                                     // 检查是否至少有一档缺失。
			route.Judgement = "miss" // 标记路线收益缺失。
		} else { // 所有路线预计档位都达到。
			route.Judgement = "match" // 标记路线收益匹配。
		} // 结束路线收益判定。
	} // 结束路线差值计算。
} // 结束明细窗口分配。

// moraleRecordKey 返回一条原始摩拉记录的稳定来源键。
func moraleRecordKey(record Record) string { // 组合记录身份、时间、来源和金额。
	return record.UID + "\x00" + record.Time + "\x00" + fmt.Sprint(record.ActionID) + "\x00" + record.Action + "\x00" + fmt.Sprint(record.Num) // 返回来源键。
} // 结束来源键生成。

// nearestEndingRoute 选择核心候选中结束时间最接近明细的路线。
func nearestEndingRoute(candidates []*RouteAnalysis, at time.Time) *RouteAnalysis { // 返回最近结束候选。
	best := candidates[0]                      // 使用第一个候选初始化。
	for _, candidate := range candidates[1:] { // 比较剩余候选。
		if absoluteDuration(at.Sub(candidate.end)) < absoluteDuration(at.Sub(best.end)) { // 比较记录与路线结束时间的绝对距离。
			best = candidate // 保存当前最近候选。
		} // 结束最近时间比较。
	} // 结束候选遍历。
	return best // 返回稳定的核心窗口分配目标。
} // 结束核心窗口最近匹配。

// absoluteDuration 返回时间差的绝对值。
func absoluteDuration(value time.Duration) time.Duration { // 统一比较重叠核心窗口内最近结束路线。
	if value < 0 { // 检查记录是否早于路线结束。
		return -value // 返回正向时间距离。
	} // 结束负值处理。
	return value // 返回非负时间差。
} // 结束时间差绝对值计算。

// uniqueNearestEndingRoute 只有最近结束时间唯一时才接受缓冲区记录。
func uniqueNearestEndingRoute(candidates []*RouteAnalysis, at time.Time) (*RouteAnalysis, bool) { // 返回最近路线和是否唯一。
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].end.Before(candidates[j].end) }) // 按结束时刻升序排序。
	bestDistance := at.Sub(candidates[len(candidates)-1].end)                                                // 最近结束路线位于排序末尾。
	best := candidates[len(candidates)-1]                                                                    // 保存最近结束路线。
	if len(candidates) > 1 && at.Sub(candidates[len(candidates)-2].end) == bestDistance {                    // 多条路线结束时刻相等即无法唯一分配。
		return nil, false // 返回等距歧义。
	} // 结束唯一性判断。
	return best, true // 返回唯一最近结束路线。
} // 结束缓冲唯一匹配。

// addRecord 将一条已分类明细加入目标路线。
func addRecord(route *RouteAnalysis, record Record, classified, key string) { // 累加路线实际记录与金额。
	if route.assigned[key] { // 防止重复分配相同原始来源。
		return // 保持每条明细最多计数一次。
	} // 结束单路线重复判断。
	route.assigned[key] = true            // 记录已分配来源。
	route.ActualMora += int64(record.Num) // 累加摩拉实际收益。
	route.ActualCounts.Total++            // 累加怪物收益明细数。
	if record.Num == 3000 {               // 传奇档位独立计数且仍归入精英档位。
		route.ActualCounts.Elite++         // 累加精英收益条数。
		route.ActualCounts.Legendary3000++ // 累加 3000 摩拉记录数。
	} else if classified == "精英怪" { // 处理其余精英收益。
		route.ActualCounts.Elite++ // 累加精英收益条数。
	} else if classified == "小怪" { // 处理小怪收益。
		route.ActualCounts.Small++ // 累加小怪收益条数。
	} // 结束两档收益累计。
} // 结束路线实际收益累计。

// summarize 根据路线结果生成契约中的汇总字段。
func summarize(routes []*RouteAnalysis) Summary { // 汇总路线库和实际收益。
	result := Summary{TotalRoutes: len(routes)} // 初始化路线总数。
	for _, route := range routes {              // 遍历所有日志路线。
		switch route.CatalogStatus { // 按目录匹配状态计数。
		case "matched": // 处理唯一匹配路线。
			result.MatchedRoutes++ // 累加匹配路线数。
			if route.inProgress {  // 运行中路线的预期收益和差额尚不可比较。
				continue // 不将运行中路线计入收益及缺失统计。
			} // 结束运行中路线统计保护。
			result.ExpectedMora += route.ExpectedMora                                                                       // 累加路线预计摩拉。
			result.ActualMora += route.ActualMora                                                                           // 累加路线实际摩拉。
			result.ExpectedSmall += route.ExpectedCounts.Small                                                              // 累加预计小怪数。
			result.ActualSmall += route.ActualCounts.Small                                                                  // 累加实际小怪数。
			result.MissingSmall += route.MissingCounts.Small                                                                // 累加缺少小怪数。
			result.ExpectedElite += route.ExpectedCounts.Elite                                                              // 累加预计精英数。
			result.ActualElite += route.ActualCounts.Elite                                                                  // 累加实际精英数。
			result.MissingElite += route.MissingCounts.Elite                                                                // 累加缺少精英数。
			result.ExpectedLegendary3000 += route.ExpectedCounts.Legendary3000                                              // 累加预计 3000 摩拉数。
			result.ActualLegendary3000 += route.ActualCounts.Legendary3000                                                  // 累加实际 3000 摩拉数。
			if route.MissingCounts.Small > 0 || route.MissingCounts.Elite > 0 || route.MissingCounts.Legendary3000Gap > 0 { // 检查路线是否有任何预期缺失。
				result.MissRoutes++ // 累加缺失路线数。
			} // 结束总路线缺失统计。
			if route.MissingCounts.Small > 0 { // 检查小怪档位缺口。
				result.MissSmallRoutes++ // 累加小怪缺失路线数。
			} // 结束小怪缺失统计。
			if route.MissingCounts.Elite > 0 || route.MissingCounts.Legendary3000Gap > 0 { // 检查精英及传奇缺口。
				result.MissEliteRoutes++ // 累加精英缺失路线数。
			} // 结束精英缺失统计。
		case "ambiguous": // 处理候选不唯一的日志路线。
			result.AmbiguousRoutes++ // 累加歧义路线数。
		case "non_hoe_route", "not_recorded": // 处理未收录或无法从日志中提取的路线标识。
			result.NonHoeRoutes++ // 将未收录标识并入非锄地路线数。
		} // 结束目录状态计数。
	} // 结束路线汇总遍历。
	return result // 返回稳定汇总字段。
} // 结束汇总统计。

// latestMatchedTime 返回分配到路线的最后一条有效怪物摩拉时间。
func latestMatchedTime(routes []*RouteAnalysis) string { // 查找最新一条实际匹配收益。
	var latest time.Time           // 初始化最新来源时间。
	for _, route := range routes { // 遍历路线分析。
		for key := range route.assigned { // 遍历路线已分配来源键。
			parts := strings.Split(key, "\x00") // 读取来源键中的原始时间。
			if len(parts) < 2 {                 // 忽略格式异常键。
				continue // 继续检查其他来源。
			} // 结束来源键结构检查。
			at := parseTimestamp(parts[1]) // 解析实际明细时间。
			if at.After(latest) {          // 保留时间最新的有效记录。
				latest = at // 更新最新时间。
			} // 结束最新记录比较。
		} // 结束路线来源遍历。
	} // 结束路线遍历。
	if latest.IsZero() { // 没有分配到记录时返回空文本。
		return "" // 表示尚无匹配明细。
	} // 结束无记录处理。
	return latest.Format("2006-01-02 15:04:05") // 返回标准本地时间。
} // 结束最新匹配时间查找。

// latestWindowEnd 返回所有匹配路线的最晚核心窗口终点。
func latestWindowEnd(routes []*RouteAnalysis) time.Time { // 计算同步水位覆盖检查边界。
	var latest time.Time           // 初始化窗口终点。
	for _, route := range routes { // 遍历路线窗口。
		if route.inProgress { // 运行中路线不影响同步水位的结束边界。
			continue // 跳过未结束窗口。
		} // 结束运行中路线筛选。
		windowEnd := route.end.Add(time.Duration(route.Window.EndBufferSeconds) * time.Second) // 把缓冲区也纳入水位覆盖检查。
		if route.CatalogStatus == "matched" && windowEnd.After(latest) {                       // 只考虑唯一匹配锄地路线。
			latest = windowEnd // 保存最晚完整统计窗口终点。
		} // 结束窗口比较。
	} // 结束路线遍历。
	return latest // 返回最晚窗口终点。
} // 结束窗口终点查找。

// evaluateSync 使用同步水位、窗口终点和实际收益差异保守判断明细完整性。
func evaluateSync(watermark, latestMatched string, latestWindow time.Time, summary Summary) SyncStatus { // 构造同步状态响应。
	result := SyncStatus{Status: "missing", Watermark: watermark, LatestMatchedTime: latestMatched} // 初始化缺少水位状态。
	if strings.TrimSpace(watermark) == "" {                                                         // 空水位表示从未成功同步或本地无可用明细。
		result.Message = "没有可用的摩拉同步水位" // 保存原因说明。
		return result                  // 返回缺失状态。
	} // 结束水位缺失处理。
	watermarkTime := parseTimestamp(watermark) // 解析模型水位时间。
	if watermarkTime.IsZero() {                // 无法解析水位时不推测完整性。
		result.Status, result.Message = "unknown", "摩拉同步水位格式无法识别" // 标记未知状态。
		return result                                             // 返回未知状态。
	} // 结束水位解析。
	if !latestWindow.IsZero() && watermarkTime.Before(latestWindow) { // 水位早于路线窗口终点意味着同步范围不足。
		result.Status, result.Message = "stale", "摩拉同步水位早于分析路线的结束时间" // 标记水位过旧。
		return result                                                // 返回过期状态。
	} // 结束水位覆盖范围检查。
	if summary.MissRoutes > 0 { // 水位已覆盖但预期档位仍有缺口。
		result.Status, result.Message = "insufficient_data", "同步水位已覆盖分析窗口，但实际怪物摩拉记录少于路线预期" // 提示数据可能不完整或路线有漏怪。
		return result                                                                      // 返回数据不足状态。
	} // 结束实际数量检查。
	result.Status, result.Message = "unknown", "同步水位覆盖分析窗口，当前记录未发现路线预期缺口" // 当前契约没有完整状态，使用保守未知状态。
	return result                                                         // 返回保守状态。
} // 结束同步状态评估。

// addLegendaryWarnings 将 3000 摩拉传奇档位的预计与实际差异单独提示。
func addLegendaryWarnings(routes []*RouteAnalysis, warnings *[]string) { // 追加全局及路线级传奇档位提示。
	for _, route := range routes { // 遍历所有路线。
		if route.CatalogStatus != "matched" || route.inProgress { // 未匹配和运行中路线没有可比较的完整预计值。
			continue // 跳过未匹配路线。
		} // 结束目录状态筛选。
		if route.ExpectedCounts.Legendary3000 == 0 && route.ActualCounts.Legendary3000 == 0 { // 没有预计或实际传奇记录时不生成噪声。
			continue // 继续检查下条路线。
		} // 结束零档位处理。
		if route.ExpectedCounts.Legendary3000 != route.ActualCounts.Legendary3000 { // 检查传奇实际数量是否符合预期。
			message := fmt.Sprintf("路线 %s 的 3000 摩拉传奇档位预期 %d 条，实际 %d 条，差值 %d", route.RouteName, route.ExpectedCounts.Legendary3000, route.ActualCounts.Legendary3000, route.MissingCounts.Legendary3000Gap) // 创建路线级差异说明。
			route.Warnings = append(route.Warnings, message)                                                                                                                                                // 保存路线级提示。
			*warnings = append(*warnings, message)                                                                                                                                                          // 同时保存全局提示。
		} else if route.ExpectedCounts.Legendary3000 > 0 { // 预期传奇档位有记录且实际已达到。
			message := fmt.Sprintf("路线 %s 的 3000 摩拉传奇档位已记录 %d 条", route.RouteName, route.ActualCounts.Legendary3000) // 创建实得提示。
			route.Warnings = append(route.Warnings, message)                                                         // 保存路线级实得信息。
			*warnings = append(*warnings, message)                                                                   // 同时保存全局传奇档位提示。
		} // 结束传奇档位判断。
	} // 结束路线遍历。
} // 结束 3000 摩拉提示。

// maxInt 返回两个整数中的较大值。
func maxInt(left, right int) int { // 将缺失数限制为非负值。
	if left > right { // 检查左侧是否较大。
		return left // 返回左侧数值。
	} // 结束左侧比较。
	return right // 返回右侧数值。
} // 结束整数最大值计算。
