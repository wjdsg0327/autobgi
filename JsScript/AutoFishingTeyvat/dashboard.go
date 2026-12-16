package AutoFishingTeyvat // 提瓦特自动钓鱼只读看板数据服务。

import (
	"auto-bgi/bgipath" // 导入文件读取、数据解析与日期计算所需标准库。
	"bytes"            // 去除 UTF-8 文件头。
	"encoding/json"    // 解码脚本清单和运行记录。
	"errors"           // 提供可识别的输入错误。
	"fmt"              // 生成可读错误消息。
	"io"               // 限制文件读取大小。
	"os"               // 读取本机脚本文件。
	"path/filepath"    // 安全拼接 BetterGI 目录。
	"sort"             // 稳定排序记录标识和历史点位。
	"strings"          // 拆分脚本中的点位信息。
	"time"             // 使用服务端本地日历计算刷新时间。
) // 结束标准库导入。

var ErrInvalidRoot = errors.New("请先配置有效的 BetterGI 绝对目录") // 供接口层识别尚未配置目录的情况。
var ErrInvalidProfile = errors.New("记录标识无效")             // 供接口层识别无效的记录标识。

type Period struct { // 一个点位的白天或夜晚记录状态。
	Status         string `json:"status"`         // 返回 ready、cooling、unrecorded 或 invalid。
	LastRecordedAt *int64 `json:"lastRecordedAt"` // 上次记录的毫秒时间戳，缺失时为 null。
	ReadyAt        *int64 `json:"readyAt"`        // 按脚本规则计算的恢复时间，缺失或异常时为 null。
} // 结束时段结构定义。

type Point struct { // 保留真实存档键的当前点位或历史点位。
	Key       string   `json:"key"`       // 存档中使用的地区、类型和地点原始键。
	Area      string   `json:"area"`      // 点位所属地区。
	Name      string   `json:"name"`      // 地点名称。
	RouteType string   `json:"routeType"` // 普通、战斗或 GCM 路线类型。
	Fish      []string `json:"fish"`      // 规范化别名后用于查询的鱼类名称。
	Baits     []string `json:"baits"`     // 此点位使用的鱼饵。
	Daytime   Period   `json:"daytime"`   // 白天独立记录。
	Nighttime Period   `json:"nighttime"` // 夜晚独立记录。
} // 结束点位结构定义。

type Fish struct { // 脚本定义的鱼类信息。
	Name string `json:"name"` // 鱼类名称。
	Bait string `json:"bait"` // 对应鱼饵名称。
	Time string `json:"time"` // 白天、夜晚或全天。
} // 结束鱼类结构定义。

type Material struct { // 脚本支持的兑换目标及其所需鱼类。
	Name string   `json:"name"` // 兑换目标名称。
	Fish []string `json:"fish"` // 所需鱼类名称列表。
} // 结束兑换目标结构定义。

type ScriptDiagnostics struct { // 返回当前脚本安装和元数据解析诊断。
	ManifestVersion    string `json:"manifestVersion"`    // 已安装脚本清单中的版本。
	RequiredBGIVersion string `json:"requiredBgiVersion"` // 脚本清单声明的最低 BetterGI 版本。
	PointFormat        string `json:"pointFormat"`        // 当前看板使用的点位格式说明。
	PointCount         int    `json:"pointCount"`         // 已成功解析的点位数量。
	MetadataSource     string `json:"metadataSource"`     // 元数据来源，便于排查脚本更新兼容性。
	ArchiveFile        string `json:"archiveFile"`        // 脚本使用的冷却记录相对路径。
} // 结束脚本诊断结构定义。

type Profile struct { // UID、自定义标识或多人房主标识。
	ID             string `json:"id"`             // 完整保留脚本存档标识。
	LastRecordedAt *int64 `json:"lastRecordedAt"` // 此标识最新一条有效记录的毫秒时间。
} // 结束记录标识结构定义。

type Dashboard struct { // 看板完整快照，所有时间由服务端计算。
	Version       string            `json:"version"`       // 已安装脚本清单中的版本。
	Diagnostics   ScriptDiagnostics `json:"diagnostics"`   // 当前脚本安装和解析诊断。
	Profiles      []Profile         `json:"profiles"`      // 按最新记录倒序排列的可选记录标识。
	Profile       string            `json:"profile"`       // 本次快照实际使用的记录标识。
	ServerNow     int64             `json:"serverNow"`     // 服务端当前毫秒时间。
	Timezone      string            `json:"timezone"`      // 服务端本地时区的当前偏移说明。
	Warnings      []string          `json:"warnings"`      // 不影响主数据读取的兼容性提示。
	Points        []Point           `json:"points"`        // 当前脚本路径清单中的点位。
	HistoryPoints []Point           `json:"historyPoints"` // 仅存在于记录中的旧点位。
	Fish          []Fish            `json:"fish"`          // 供筛选使用的鱼类元数据。
	Baits         []string          `json:"baits"`         // 供筛选使用的鱼饵元数据。
	Materials     []Material        `json:"materials"`     // 供筛选使用的兑换目标元数据。
	Regions       []string          `json:"regions"`       // 当前点位实际出现的地区。
} // 结束看板结构定义。

type fishingArchive map[string]map[string]map[string]json.RawMessage // 以原始 JSON 保存时段值以区分缺失和异常类型。

func LoadDashboard(root, profile string, now time.Time) (Dashboard, error) { // 从指定 BetterGI 根目录只读构建钓鱼看板。
	result := Dashboard{Profiles: []Profile{}, Warnings: []string{}, Points: []Point{}, HistoryPoints: []Point{}, Fish: []Fish{}, Baits: []string{}, Materials: []Material{}, Regions: []string{}} // 初始化空数组以保持接口形状稳定。
	if !filepath.IsAbs(root) || strings.TrimSpace(root) == "" {                                                                                                                                    // 校验当前数据或解析状态。
		return result, ErrInvalidRoot // 返回当前分支的处理结果。
	} // 禁止从工作目录误读相对路径。
	if len(profile) > 1024 || strings.ContainsRune(profile, 0) { // 校验当前数据或解析状态。
		return result, ErrInvalidProfile // 返回当前分支的处理结果。
	} // 拒绝不可用的记录标识输入。
	now = now.In(time.Local)                                                                    // 与本机 BGI 脚本的本地日期保持一致。
	result.ServerNow = now.UnixMilli()                                                          // 用于前端校准倒计时。
	result.Timezone = "UTC" + now.Format("-07:00")                                              // 明确展示服务端当前本地偏移。
	directory, err := bgipath.ResolveBetterGIUserSubpath(root, "JsScript", "AutoFishingTeyvat") // 只读取已配置 BetterGI 内的目标脚本目录。
	if err != nil {
		return result, fmt.Errorf("解析提瓦特自动钓鱼脚本目录失败: %w", err)
	}
	manifestBytes, err := dashboardReadLimitedFile(filepath.Join(directory, "manifest.json")) // 读取脚本版本元信息。
	if err != nil {                                                                           // 校验当前数据或解析状态。
		return result, fmt.Errorf("读取提瓦特自动钓鱼清单失败，请确认已安装脚本: %w", err) // 返回当前分支的处理结果。
	} // 缺少脚本时给出可操作提示。
	var manifest struct { // 准备当前步骤所需变量。
		Version    string `json:"version"`     // 执行当前步骤并保留校验结果。
		BGIVersion string `json:"bgi_version"` // 保留脚本声明的 BetterGI 版本。
	} // 仅解析看板需要的清单字段。
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil || manifest.Version == "" { // 校验当前数据或解析状态。
		return result, fmt.Errorf("提瓦特自动钓鱼 manifest.json 无效或缺少版本") // 返回当前分支的处理结果。
	} // 清单损坏时避免显示不可信元数据。
	result.Version = manifest.Version                                                                                                                                                                                                // 保留清单版本字符串。
	result.Diagnostics = ScriptDiagnostics{ManifestVersion: manifest.Version, RequiredBGIVersion: manifest.BGIVersion, PointFormat: "7段：编号-地区-类型-地点-鱼类-鱼饵-附加信息", MetadataSource: "main.js 静态常量", ArchiveFile: "assets/archive.json"} // 展示当前脚本兼容信息。
	source, err := dashboardReadLimitedFile(filepath.Join(directory, "main.js"))                                                                                                                                                     // 只读载入脚本源码。
	if err != nil {                                                                                                                                                                                                                  // 校验当前数据或解析状态。
		return result, fmt.Errorf("读取钓鱼脚本源码失败: %w", err) // 返回当前分支的处理结果。
	} // 源码不可读时中止快照。
	if err := dashboardLoadMetadata(string(source), &result); err != nil { // 校验当前数据或解析状态。
		return result, err // 返回当前分支的处理结果。
	} // 静态解析全部展示元数据。
	result.Diagnostics.PointCount = len(result.Points)                                       // 记录已成功解析的点位数量。
	archive, err := dashboardLoadArchive(filepath.Join(directory, "assets", "archive.json")) // 读取独立昼夜记录。
	if err != nil {                                                                          // 校验当前数据或解析状态。
		return result, err // 返回当前分支的处理结果。
	} // 存档损坏时让前端保留上一次成功数据。
	for id, entries := range archive { // 汇总每个存档标识的最新有效记录。
		item := Profile{ID: id}           // 原样保留 UID 或自定义字符串。
		for _, periods := range entries { // 遍历当前及历史点位。
			for _, name := range []string{"Daytime", "Nighttime"} { // 分别检查昼夜时间戳。
				period := dashboardPeriod(periods[name], now)                                                                                                    // 复用与点位相同的异常规则。
				if period.Status != "invalid" && period.LastRecordedAt != nil && (item.LastRecordedAt == nil || *period.LastRecordedAt > *item.LastRecordedAt) { // 校验当前数据或解析状态。
					item.LastRecordedAt = period.LastRecordedAt // 执行当前步骤并保留校验结果。
				} // 更新最新有效记录。
			} // 结束昼夜记录检查。
		} // 结束标识内点位遍历。
		result.Profiles = append(result.Profiles, item) // 收集可选择的标识。
	} // 结束存档标识遍历。
	sort.Slice(result.Profiles, func(i, j int) bool { // 最近有记录的标识默认排在前面。
		left, right := result.Profiles[i], result.Profiles[j]          // 获取待比较的标识。
		if left.LastRecordedAt == nil && right.LastRecordedAt != nil { // 校验当前数据或解析状态。
			return false // 返回当前分支的处理结果。
		} // 没有有效记录的标识排在后面。
		if left.LastRecordedAt != nil && right.LastRecordedAt == nil { // 校验当前数据或解析状态。
			return true // 返回当前分支的处理结果。
		} // 有有效记录的标识排在前面。
		if left.LastRecordedAt != nil && right.LastRecordedAt != nil && *left.LastRecordedAt != *right.LastRecordedAt { // 校验当前数据或解析状态。
			return *left.LastRecordedAt > *right.LastRecordedAt // 返回当前分支的处理结果。
		} // 按时间倒序排序。
		return left.ID < right.ID // 时间相同时保持稳定顺序。
	}) // 完成标识排序。
	if _, found := archive[profile]; profile != "" && !found { // 校验当前数据或解析状态。
		result.Warnings = append(result.Warnings, "上次选择的记录标识已不存在，已选择最近的记录") // 执行当前步骤并保留校验结果。
		profile = ""                                                        // 执行当前步骤并保留校验结果。
	} // 存档更新后自动恢复到有效标识。
	if profile == "" && len(result.Profiles) > 0 { // 校验当前数据或解析状态。
		profile = result.Profiles[0].ID // 执行当前步骤并保留校验结果。
	} // 首次访问选择最近有记录的标识。
	result.Profile = profile           // 返回实际选中的标识。
	entries := archive[profile]        // 后续只对所选标识附加记录。
	known := map[string]bool{}         // 用于区分当前点位与历史点位。
	for index := range result.Points { // 更新当前脚本点位的昼夜状态。
		point := &result.Points[index]                       // 直接更新本次独立快照。
		known[point.Key] = true                              // 记录当前脚本中仍有效的点位键。
		dashboardApplyRecord(point, entries[point.Key], now) // 按原始键匹配记录，避免异体字修改导致错配。
	} // 结束当前点位记录附加。
	for key, periods := range entries { // 单独收集未出现在当前脚本中的旧点位。
		if known[key] { // 校验当前数据或解析状态。
			continue // 继续处理下一个字符或成员。
		} // 当前点位不重复出现在历史列表。
		parts := strings.SplitN(key, "-", 3)                                                                      // 历史点位只尝试读取地区和名称。
		point := Point{Key: key, Area: "未知地区", Name: key, RouteType: "历史记录", Fish: []string{}, Baits: []string{}} // 历史记录不猜测鱼类和鱼饵。
		if len(parts) == 3 {                                                                                      // 校验当前数据或解析状态。
			point.Area = parts[0] // 执行当前步骤并保留校验结果。
			point.Name = parts[2] // 执行当前步骤并保留校验结果。
		} // 兼容旧版标准点位名称。
		dashboardApplyRecord(&point, periods, now)                 // 昼夜状态与当前点位使用同一规则。
		result.HistoryPoints = append(result.HistoryPoints, point) // 历史点位不计入当前点位数量。
	} // 结束历史点位收集。
	sort.Slice(result.HistoryPoints, func(i, j int) bool { return result.HistoryPoints[i].Key < result.HistoryPoints[j].Key }) // 保持历史表格顺序稳定。
	return result, nil                                                                                                         // 返回只读快照。
} // 结束看板载入函数。

func dashboardLoadMetadata(source string, result *Dashboard) error { // 严格读取当前脚本的静态字面量元数据。
	values := map[string]any{}                                                                                         // 保存经过静态解析的常量。
	for _, name := range []string{"path_pathing", "fish_list", "bait_list", "area_list", "fish_msg", "material_msg"} { // 明确限定允许读取的常量名称。
		value, err := fishingParseConstant(source, name) // 使用受限解析器而非运行 JavaScript。
		if err != nil {                                  // 校验当前数据或解析状态。
			return fmt.Errorf("钓鱼脚本元数据解析失败: %w", err) // 返回当前分支的处理结果。
		} // 清晰报告脚本不兼容。
		values[name] = value // 缓存本次解析结果。
	} // 结束静态常量读取。
	fishNames, err := dashboardStringArray(values["fish_list"], "fish_list") // 保留脚本鱼类顺序。
	if err != nil {                                                          // 校验当前数据或解析状态。
		return err // 返回当前分支的处理结果。
	} // 拒绝非法鱼类列表。
	result.Baits, err = dashboardStringArray(values["bait_list"], "bait_list") // 保留脚本鱼饵顺序。
	if err != nil {                                                            // 校验当前数据或解析状态。
		return err // 返回当前分支的处理结果。
	} // 拒绝非法鱼饵列表。
	areas, err := dashboardStringArray(values["area_list"], "area_list") // 读取预期地区排序。
	if err != nil {                                                      // 校验当前数据或解析状态。
		return err // 返回当前分支的处理结果。
	} // 拒绝非法地区列表。
	paths, err := dashboardStringArray(values["path_pathing"], "path_pathing") // 读取实际支持的所有路径。
	if err != nil {                                                            // 校验当前数据或解析状态。
		return err // 返回当前分支的处理结果。
	} // 拒绝非法路径列表。
	fishObject, ok := values["fish_msg"].(fishingLiteralObject) // 获取鱼类详情对象。
	if !ok {                                                    // 校验当前数据或解析状态。
		return fmt.Errorf("钓鱼脚本 fish_msg 必须为静态对象") // 返回当前分支的处理结果。
	} // 明确报告字段类型不兼容。
	for _, name := range fishNames { // 使用 fish_list 顺序生成筛选元数据。
		info, ok := fishObject.values[name].(fishingLiteralObject) // 查找每一种鱼的详细信息。
		if !ok {                                                   // 校验当前数据或解析状态。
			return fmt.Errorf("钓鱼脚本缺少鱼类 %s 的详情", name) // 返回当前分支的处理结果。
		} // 不静默丢失鱼类信息。
		bait, baitOK := info.values["bait"].(string)            // 读取此鱼所需鱼饵。
		period, periodOK := info.values["time"].(string)        // 读取此鱼出现时段。
		if !baitOK || bait == "" || !periodOK || period == "" { // 校验当前数据或解析状态。
			return fmt.Errorf("钓鱼脚本鱼类 %s 的鱼饵或时段无效", name) // 返回当前分支的处理结果。
		} // 确保详情信息完整。
		result.Fish = append(result.Fish, Fish{Name: name, Bait: bait, Time: period}) // 输出可直接展示的鱼类信息。
	} // 结束鱼类元数据构建。
	materials, ok := values["material_msg"].(fishingLiteralObject) // 获取有序兑换目标对象。
	if !ok {                                                       // 校验当前数据或解析状态。
		return fmt.Errorf("钓鱼脚本 material_msg 必须为静态对象") // 返回当前分支的处理结果。
	} // 明确报告兑换目标不兼容。
	for _, name := range materials.keys { // 保持脚本中的兑换目标展示顺序。
		fish, err := dashboardStringArray(materials.values[name], "material_msg."+name) // 校验所需鱼类列表。
		if err != nil {                                                                 // 校验当前数据或解析状态。
			return err // 返回当前分支的处理结果。
		} // 拒绝异常兑换需求。
		result.Materials = append(result.Materials, Material{Name: name, Fish: dashboardNormalizeFish(fish)}) // 对查询用鱼名执行相同别名兼容。
	} // 结束兑换目标元数据构建。
	usedAreas, knownKeys := map[string]bool{}, map[string]bool{} // 记录实际地区和唯一的存档键。
	for _, path := range paths {                                 // 按脚本原始路径顺序生成当前点位。
		parts := strings.Split(path, "-") // 新版脚本使用七段连字符描述点位。
		if len(parts) != 7 {              // 校验当前数据或解析状态。
			return fmt.Errorf("钓鱼脚本点位格式无法识别: %s", path) // 返回当前分支的处理结果。
		} // 未知格式需要显式兼容而非错配记录。
		key := strings.Join(parts[1:4], "-") // 去掉新版路径编号，与脚本写入 archive 的 file_name 完全一致。
		if knownKeys[key] {                  // 校验当前数据或解析状态。
			return fmt.Errorf("钓鱼脚本点位键重复: %s", key) // 返回当前分支的处理结果。
		} // 防止重复点位造成统计重复。
		knownKeys[key], usedAreas[parts[1]] = true, true                                                                                                                                                             // 登记本点位与地区。
		result.Points = append(result.Points, Point{Key: key, Area: parts[1], Name: parts[3], RouteType: parts[6], Fish: dashboardNormalizeFish(strings.Split(parts[4], "_")), Baits: strings.Split(parts[5], "_")}) // 保留原始键，仅规范查询元数据。
	} // 结束当前点位构建。
	for _, area := range areas { // 按脚本地区表筛选实际存在的地区。
		if usedAreas[area] { // 校验当前数据或解析状态。
			result.Regions = append(result.Regions, area) // 执行当前步骤并保留校验结果。
			delete(usedAreas, area)                       // 执行当前步骤并保留校验结果。
		} // 未包含点位的地区不进入筛选。
	} // 结束已知地区排序。
	additionalAreas := []string{} // 收集新版脚本未同步加入地区表的地区。
	for area := range usedAreas { // 依次处理当前集合成员。
		additionalAreas = append(additionalAreas, area) // 执行当前步骤并保留校验结果。
	} // 确保新增地区仍能展示。
	sort.Strings(additionalAreas)                               // 新地区采用稳定排序。
	result.Regions = append(result.Regions, additionalAreas...) // 完成地区筛选列表。
	return nil                                                  // 全部静态元数据已完成校验。
} // 结束元数据载入函数。

func dashboardNormalizeFish(names []string) []string { // 兼容脚本路径中已经存在的异体字和笔误。
	aliases := map[string]string{"錆假龙": "锖假龙", "花锵": "花鳉", "甜甜花锵": "甜甜花鳉", "流纹京紫鲽鱼": "流纹京紫蝶鱼"} // 仅映射已确认的源码别名，不修改存档键。
	result := make([]string, 0, len(names))                                                    // 建立独立查询名称数组。
	for _, name := range names {                                                               // 逐项保留原名或应用已知兼容映射。
		if normalized, ok := aliases[name]; ok { // 校验当前数据或解析状态。
			name = normalized // 执行当前步骤并保留校验结果。
		} // 让鱼类和兑换目标筛选能匹配旧拼写。
		result = append(result, name) // 保持原始鱼类顺序。
	} // 结束鱼名规范化。
	return result // 返回查询元数据名称。
} // 结束鱼名兼容函数。

func dashboardStringArray(value any, label string) ([]string, error) { // 校验元数据字段必须为非空字符串数组。
	array, ok := value.([]any) // 检查静态值类型。
	if !ok {                   // 校验当前数据或解析状态。
		return nil, fmt.Errorf("钓鱼脚本 %s 必须为字符串数组", label) // 返回当前分支的处理结果。
	} // 报告具体不兼容字段。
	result := make([]string, 0, len(array)) // 保留空数组语义。
	for _, item := range array {            // 逐项确认元素类型。
		text, ok := item.(string) // 只接受静态字符串。
		if !ok || text == "" {    // 校验当前数据或解析状态。
			return nil, fmt.Errorf("钓鱼脚本 %s 包含无效字符串", label) // 返回当前分支的处理结果。
		} // 拒绝混合类型或空名称。
		result = append(result, text) // 保存已确认字段。
	} // 结束数组校验。
	return result, nil // 返回安全字符串数组。
} // 结束字符串数组校验函数。

func dashboardLoadArchive(path string) (fishingArchive, error) { // 只读加载存档，缺失文件视为尚无记录。
	data, err := dashboardReadLimitedFile(path) // 使用统一大小限制避免异常文件耗尽内存。
	if errors.Is(err, os.ErrNotExist) {         // 校验当前数据或解析状态。
		return fishingArchive{}, nil // 返回当前分支的处理结果。
	} // 首次运行脚本前可能没有存档。
	if err != nil { // 校验当前数据或解析状态。
		return nil, fmt.Errorf("读取钓鱼 CD 存档失败: %w", err) // 返回当前分支的处理结果。
	} // 其他读取失败不能假装无记录。
	var archive fishingArchive                                               // 保留各时段的原始 JSON 类型。
	if err := json.Unmarshal(data, &archive); err != nil || archive == nil { // 校验当前数据或解析状态。
		return nil, fmt.Errorf("钓鱼 CD 存档不是有效的记录对象") // 返回当前分支的处理结果。
	} // 拒绝截断或错误形状的存档。
	for id, entries := range archive { // 检查中间层对象结构。
		if entries == nil { // 校验当前数据或解析状态。
			return nil, fmt.Errorf("钓鱼 CD 存档标识 %s 的记录不是对象", id) // 返回当前分支的处理结果。
		} // 不将损坏标识当作空档。
		for key, periods := range entries { // 检查各点位的记录结构。
			if periods == nil { // 校验当前数据或解析状态。
				return nil, fmt.Errorf("钓鱼 CD 存档点位 %s 的记录不是对象", key) // 返回当前分支的处理结果。
			} // 点位记录整体损坏时拒绝覆盖上次快照。
		} // 结束点位结构校验。
	} // 结束记录标识结构校验。
	return archive, nil // 返回通过结构校验的存档。
} // 结束存档加载函数。

func dashboardApplyRecord(point *Point, record map[string]json.RawMessage, now time.Time) { // 按互相独立的昼夜时间戳填充点位状态。
	point.Daytime = dashboardPeriod(record["Daytime"], now)     // 白天只读取白天记录。
	point.Nighttime = dashboardPeriod(record["Nighttime"], now) // 夜晚只读取夜晚记录。
} // 结束点位记录应用函数。

func dashboardPeriod(raw json.RawMessage, now time.Time) Period { // 与脚本一致使用记录当日本地零点加三个日历日。
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) { // 校验当前数据或解析状态。
		return Period{Status: "unrecorded"} // 返回当前分支的处理结果。
	} // 缺失和 null 都表示无记录。
	var timestamp int64                                                                                                                     // Date.now 写入的整数毫秒时间戳。
	if err := json.Unmarshal(raw, &timestamp); err != nil || timestamp <= 0 || timestamp > now.UnixMilli() || timestamp > 253401955199999 { // 校验当前数据或解析状态。
		return Period{Status: "invalid"} // 返回当前分支的处理结果。
	} // 标记非数字、非正值、未来时间和无法安全展示的日期。
	recorded := time.UnixMilli(timestamp).In(now.Location())                                                                       // 使用服务端本地时区确定记录日期。
	ready := time.Date(recorded.Year(), recorded.Month(), recorded.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 3).UnixMilli() // 按本地日历跨月跨年计算，避免直接增加 72 小时。
	status := "cooling"                                                                                                            // 恢复时刻之前仍在冷却。
	if now.UnixMilli() >= ready {                                                                                                  // 校验当前数据或解析状态。
		status = "ready" // 执行当前步骤并保留校验结果。
	} // 到达恢复时间这一毫秒即认为已刷新。
	return Period{Status: status, LastRecordedAt: &timestamp, ReadyAt: &ready} // 返回服务端已经计算的展示状态。
} // 结束冷却状态计算函数。

func dashboardReadLimitedFile(path string) ([]byte, error) { // 限制每个外部脚本文件最大为 8 MiB。
	file, err := os.Open(path) // 以只读模式打开文件。
	if err != nil {            // 校验当前数据或解析状态。
		return nil, err // 返回当前分支的处理结果。
	} // 保留可识别的文件不存在错误。
	defer file.Close()                                       // 所有返回路径都关闭文件句柄。
	const maximum = 8 * 1024 * 1024                          // 当前脚本和存档远低于此上限。
	data, err := io.ReadAll(io.LimitReader(file, maximum+1)) // 多读取一个字节以检测超限。
	if err != nil {                                          // 校验当前数据或解析状态。
		return nil, err // 返回当前分支的处理结果。
	} // 传播读取失败。
	if len(data) > maximum { // 校验当前数据或解析状态。
		return nil, fmt.Errorf("文件超过 8 MiB 读取上限: %s", filepath.Base(path)) // 返回当前分支的处理结果。
	} // 报告文件过大而不泄露完整路径。
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), nil // 兼容 Windows 编辑器保存的 UTF-8 BOM。
} // 结束受限文件读取函数。
