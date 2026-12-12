package AbundantOre

import (
	"auto-bgi/config"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// 矿石数据目录，硬编码为 BetterGI 脚本的本地路径
//const oreDataDir = config.Cfg.BetterGIAddress+`\User\JsScript\AbundantOre`

// statistics.json 中的 tags 字段值 → 内部矿石类型 key
var tagToOreType = map[string]string{
	"crystal chunk":       "crystal_chunks",
	"amethyst lump":       "amethyst_lumps",
	"condessence crystal": "condessence_crystals",
	"rainbowdrop crystal": "rainbowdrop_crystals",
}

// 矿石类型 key → 中文名
var oreTypeNames = map[string]string{
	"crystal_chunks":       "水晶块",
	"amethyst_lumps":       "紫晶块",
	"condessence_crystals": "萃凝晶",
	"rainbowdrop_crystals": "虹滴晶",
}

// statistics.json 中的区域 tag → 中文地区名
var regionTagNames = map[string]string{
	"mondstadt":                     "蒙德",
	"liyue":                         "璃月",
	"chasm underground":             "层岩巨渊",
	"inazuma":                       "稻妻",
	"enkanomiya":                    "渊下宫",
	"sumeru":                        "须弥",
	"fontaine terrestrial":          "枫丹地面",
	"fontaine underwater":           "枫丹水下",
	"sea of bygone eras underwater": "旧日之海水下",
	"natlan":                        "纳塔",
	"ancient sacred mountain":       "远古圣山",
	"nod-krai":                      "挪德卡莱",
}

// assets/statistics.json 的顶层结构
type statisticsFile struct {
	Data map[string]routeStatEntry `json:"data"` // key 为路线文件名（含 .json 后缀）
}

// 单条路线的统计元数据
type routeStatEntry struct {
	Statistics statValues `json:"statistics"`
	Tags       []string   `json:"tags"`  // 包含矿石类型和区域等标签
	Group      string     `json:"group"` // 所属脚本分组
}

// 路线历史运行统计值
type statValues struct {
	AvgTimeConsumed  float64 `json:"avg_time_consumed"`  // 平均耗时（秒）
	AvgYield         float64 `json:"avg_yield"`          // 平均产量
	AvgNumStucks     float64 `json:"avg_num_stucks"`     // 平均卡死次数
	AvgNumDefeats    float64 `json:"avg_num_defeats"`    // 平均被击败次数
	AvgAbnormalExits float64 `json:"avg_abnormal_exits"` // 平均异常退出次数
}

// local/persistent_data.json 的顶层结构：profile 名 → 该账号的路线运行记录
type persistentDataRoot map[string]persistentProfile

// 单个账号的路线运行记录：路线文件名 → 最后运行信息
type persistentProfile map[string]lastRunEntry

// 单条路线的最后运行记录
type lastRunEntry struct {
	LastRunTime int64 `json:"last_run_time"` // 毫秒时间戳，0 表示从未运行
}

// 返回给前端的单条路线状态
type RouteStatus struct {
	Name              string  `json:"name"`                // 路线显示名（去掉 .json 后缀）
	OreType           string  `json:"ore_type"`            // 矿石类型 key
	OreTypeName       string  `json:"ore_type_name"`       // 矿石类型中文名
	OreCount          int     `json:"ore_count"`           // 从文件名提取的矿石数量
	Region            string  `json:"region"`              // 地区中文名
	Status            string  `json:"status"`              // "available"（可挖）或 "waiting"（待刷新）
	LastRunTime       int64   `json:"last_run_time"`       // 最后运行时间（毫秒），0 表示从未运行
	NextRefreshTime   int64   `json:"next_refresh_time"`   // 下次可挖时间（毫秒），可挖时为 0
	HoursUntilRefresh float64 `json:"hours_until_refresh"` // 距刷新剩余小时数，可挖时为 0
	AvgYield          float64 `json:"avg_yield"`           // 平均产量
	AvgTimeConsumed   float64 `json:"avg_time_consumed"`   // 平均耗时（秒）
}

// 单种矿石类型的汇总统计
type OreTypeStats struct {
	Available       int `json:"available"`        // 可挖矿石总数
	Waiting         int `json:"waiting"`          // 待刷新矿石总数
	AvailableRoutes int `json:"available_routes"` // 可挖路线数
	WaitingRoutes   int `json:"waiting_routes"`   // 待刷新路线数
}

// 看板接口返回的完整数据结构
type DashboardData struct {
	Profiles          []string                `json:"profiles"`            // 所有账号列表
	TotalAvailable    int                     `json:"total_available"`     // 全部可挖路线总数
	TotalWaiting      int                     `json:"total_waiting"`       // 全部待刷新路线总数
	TotalAvailableOre int                     `json:"total_available_ore"` // 全部可挖矿石总数
	TotalWaitingOre   int                     `json:"total_waiting_ore"`   // 全部待刷新矿石总数
	ByType            map[string]OreTypeStats `json:"by_type"`             // 按矿石类型分组统计
	Routes            []RouteStatus           `json:"routes"`              // 所有路线状态列表
}

// 匹配文件名中形如 "6个" 或 "6个)" 的矿石数字，兼容括号结尾的命名
var oreCountRegex = regexp.MustCompile(`(\d+)个[^.]*\.json$`)

// parseOreCount 从路线文件名中提取矿石数量，匹配失败返回 0
func parseOreCount(filename string) int {
	m := oreCountRegex.FindStringSubmatch(filename)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// nextRefreshMs 计算路线的下次可挖时间（毫秒时间戳）。
// 算法复刻自 BetterGI 脚本的 is_ore_respawned 逻辑：
// 以 UTC+8 每天 00:00（unix 偏移 57600 秒）为锚点，矿石刷新周期为 3 天。
func nextRefreshMs(lastRunMs int64) int64 {
	t := float64(lastRunMs) / 1000.0
	// 找到最近一个 UTC+8 00:00 时刻（不超过 t）
	t0 := math.Floor(t/86400)*86400 + 57600
	if t0 > t {
		t0 -= 86400
	}
	return int64((t0 + 86400*3) * 1000)
}

// isAvailable 判断路线当前是否可挖：
// 从未运行（lastRunMs == 0）或已过下次刷新时间均视为可挖。
func isAvailable(lastRunMs int64) bool {
	if lastRunMs == 0 {
		return true
	}
	return nextRefreshMs(lastRunMs) < time.Now().UnixMilli()
}

// oreTypeFromTags 从路线 tags 中提取矿石类型 key，未匹配返回空字符串。
func oreTypeFromTags(tags []string) string {
	for _, tag := range tags {
		if t, ok := tagToOreType[tag]; ok {
			return t
		}
	}
	return ""
}

// regionFromTags 从路线 tags 中提取地区中文名，未匹配返回 "未知"。
func regionFromTags(tags []string) string {
	for _, tag := range tags {
		if name, ok := regionTagNames[tag]; ok {
			return name
		}
	}
	return "未知"
}

// GetDashboard 处理 GET /api/abundantOre/dashboard 请求。
// 查询参数 profile 指定账号（默认 "default-profile"）。
// 读取 statistics.json 和 persistent_data.json，计算每条路线的刷新状态后返回看板数据。
func GetDashboard(c *gin.Context) {
	profile := c.Query("profile")
	if profile == "" {
		profile = "default-profile"
	}
	oreDataDir := config.Cfg.BetterGIAddress + `\User\JsScript\AbundantOre`
	// 读取路线元数据
	statsBytes, err := os.ReadFile(oreDataDir + `/assets/statistics.json`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": "读取statistics.json失败: " + err.Error()})
		return
	}
	var stats statisticsFile
	if err := json.Unmarshal(statsBytes, &stats); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": "解析statistics.json失败: " + err.Error()})
		return
	}

	// 读取各账号的最后运行记录（文件不存在时视为空，不报错）
	var persist persistentDataRoot
	if b, err := os.ReadFile(oreDataDir + `/local/persistent_data.json`); err == nil {
		_ = json.Unmarshal(b, &persist)
	}
	if persist == nil {
		persist = make(persistentDataRoot)
	}

	// 收集所有账号名并排序
	profiles := make([]string, 0, len(persist))
	for k := range persist {
		profiles = append(profiles, k)
	}
	sort.Strings(profiles)
	if len(profiles) == 0 {
		profiles = []string{"default-profile"}
	}

	// 取当前账号的运行记录，账号不存在时用空 map
	profileData := persist[profile]
	if profileData == nil {
		profileData = make(persistentProfile)
	}

	// 初始化四种矿石的统计桶
	byType := map[string]OreTypeStats{
		"crystal_chunks":       {},
		"amethyst_lumps":       {},
		"condessence_crystals": {},
		"rainbowdrop_crystals": {},
	}
	routes := make([]RouteStatus, 0, len(stats.Data))

	for filename, entry := range stats.Data {
		oreType := oreTypeFromTags(entry.Tags)
		if oreType == "" {
			continue // 跳过无法识别矿石类型的路线
		}

		// 查询该路线在当前账号下的最后运行时间
		var lastRunMs int64
		if lr, ok := profileData[filename]; ok {
			lastRunMs = lr.LastRunTime
		}

		available := isAvailable(lastRunMs)
		var nextMs int64
		hoursUntil := 0.0
		status := "available"
		if !available {
			nextMs = nextRefreshMs(lastRunMs)
			hoursUntil = float64(nextMs-time.Now().UnixMilli()) / 3_600_000.0
			status = "waiting"
		}

		// 去掉文件名末尾的 .json 后缀作为显示名
		displayName := filename
		if len(displayName) > 5 {
			displayName = displayName[:len(displayName)-5]
		}

		routes = append(routes, RouteStatus{
			Name:              displayName,
			OreType:           oreType,
			OreTypeName:       oreTypeNames[oreType],
			OreCount:          parseOreCount(filename),
			Region:            regionFromTags(entry.Tags),
			Status:            status,
			LastRunTime:       lastRunMs,
			NextRefreshTime:   nextMs,
			HoursUntilRefresh: hoursUntil,
			AvgYield:          entry.Statistics.AvgYield,
			AvgTimeConsumed:   entry.Statistics.AvgTimeConsumed,
		})

		// 累加矿石类型统计
		s := byType[oreType]
		if available {
			s.AvailableRoutes++
			s.Available += parseOreCount(filename)
		} else {
			s.WaitingRoutes++
			s.Waiting += parseOreCount(filename)
		}
		byType[oreType] = s
	}

	// 排序：可挖路线优先；同为待刷新时按剩余时间升序；同为可挖时按名称升序
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Status != routes[j].Status {
			return routes[i].Status == "available"
		}
		if routes[i].Status == "waiting" {
			return routes[i].HoursUntilRefresh < routes[j].HoursUntilRefresh
		}
		return routes[i].Name < routes[j].Name
	})

	// 汇总全局统计数字
	totalAvailableOre, totalWaitingOre, totalAvailable, totalWaiting := 0, 0, 0, 0
	for _, s := range byType {
		totalAvailableOre += s.Available
		totalWaitingOre += s.Waiting
		totalAvailable += s.AvailableRoutes
		totalWaiting += s.WaitingRoutes
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": DashboardData{
			Profiles:          profiles,
			TotalAvailable:    totalAvailable,
			TotalWaiting:      totalWaiting,
			TotalAvailableOre: totalAvailableOre,
			TotalWaitingOre:   totalWaitingOre,
			ByType:            byType,
			Routes:            routes,
		},
	})
}
