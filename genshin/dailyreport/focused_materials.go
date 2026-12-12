// Package dailyreport 汇总旅行者札记关注材料，不依赖数据库、通知渠道或脚本目录。
package dailyreport

import (
	"strconv"
	"strings"
	"time"
)

// Focus 保存札记中的稳定关注键，来源与原始名称共同标识一项材料。
type Focus struct {
	Key    string
	Source string
	Name   string
}

// Record 接收数据库或脚本适配后的原始库存记录。
type Record struct {
	Source   string
	Name     string
	Time     string
	Quantity string
}

// MaterialRow 保留库存与日差的已知状态，避免将缺失记录误报成零。
type MaterialRow struct {
	Name        string
	SourceLabel string
	Current     int64
	Income      int64
	HasCurrent  bool
	HasIncome   bool
}

// materialSnapshot 保存同一来源材料的最新库存以及今日、昨日的末次库存。
type materialSnapshot struct {
	latestTime    time.Time
	latestNum     int64
	hasLatest     bool
	todayTime     time.Time
	todayNum      int64
	hasToday      bool
	yesterdayTime time.Time
	yesterdayNum  int64
	hasYesterday  bool
}

// ParseFocusKeys 清理重复关注并保留选择顺序，无效项返回原始键以便调用方记录日志。
func ParseFocusKeys(keys []string) ([]Focus, []string) {
	focuses := make([]Focus, 0, len(keys))
	invalidKeys := make([]string, 0)
	seen := make(map[string]struct{}, len(keys))
	for _, rawKey := range keys {
		// 仅接受页面使用的三种来源，材料名称中的其他冒号仍属于名称本身。
		source, name, found := strings.Cut(strings.TrimSpace(rawKey), ":")
		name = strings.TrimSpace(name)
		if !found || name == "" || (source != "game" && source != "notebook" && source != "bagscan") {
			invalidKeys = append(invalidKeys, rawKey)
			continue
		}
		key := source + ":" + name
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		focuses = append(focuses, Focus{Key: key, Source: source, Name: name})
	}
	return focuses, invalidKeys
}

// BuildFocusedMaterials 按关注顺序汇总最新有效库存，日差只比较本地自然日的今日与昨日。
func BuildFocusedMaterials(focuses []Focus, records []Record, now time.Time) []MaterialRow {
	// 与每日汇报的日期解析保持一致，全部日期均使用进程本地时区。
	today := now.In(time.Local)
	yesterday := today.AddDate(0, 0, -1)
	snapshots := make(map[string]materialSnapshot, len(focuses))
	for _, record := range records {
		name := strings.TrimSpace(record.Name)
		if name == "" {
			continue
		}
		// 损坏时间、非整数或负库存不参与最新值和日差，合法零库存必须保留。
		recordedAt, validTime := parseRecordTime(record.Time)
		quantity, err := strconv.ParseInt(strings.TrimSpace(record.Quantity), 10, 64)
		if !validTime || err != nil || quantity < 0 {
			continue
		}
		key := classifySource(record.Source, name) + ":" + name
		snapshot := snapshots[key]
		if !snapshot.hasLatest || !recordedAt.Before(snapshot.latestTime) {
			snapshot.latestTime = recordedAt
			snapshot.latestNum = quantity
			snapshot.hasLatest = true
		}
		// 输入可以乱序，同日始终选择最后时刻；相同时刻以最后输入的快照为准。
		if sameLocalDate(recordedAt, today) && (!snapshot.hasToday || !recordedAt.Before(snapshot.todayTime)) {
			snapshot.todayTime = recordedAt
			snapshot.todayNum = quantity
			snapshot.hasToday = true
		}
		if sameLocalDate(recordedAt, yesterday) && (!snapshot.hasYesterday || !recordedAt.Before(snapshot.yesterdayTime)) {
			snapshot.yesterdayTime = recordedAt
			snapshot.yesterdayNum = quantity
			snapshot.hasYesterday = true
		}
		snapshots[key] = snapshot
	}

	rows := make([]MaterialRow, 0, len(focuses))
	for _, focus := range focuses {
		// 显示名称只去除旧扫描键的内部前缀，记事本的账户前缀继续用于区分账户。
		_, displayName := parseBagScanName(focus.Name)
		row := MaterialRow{Name: displayName, SourceLabel: sourceLabel(focus.Source)}
		if snapshot, exists := snapshots[focus.Key]; exists {
			row.Current = snapshot.latestNum
			row.HasCurrent = snapshot.hasLatest
			if snapshot.hasToday && snapshot.hasYesterday {
				row.Income = snapshot.todayNum - snapshot.yesterdayNum
				row.HasIncome = true
			}
		}
		// 缺失记录也保留关注行，由通知层使用已知状态显示占位文字。
		rows = append(rows, row)
	}
	return rows
}

// classifySource 与札记前端保持同一优先级：记事本、背包扫描、游戏背包。
func classifySource(source, name string) string {
	if strings.EqualFold(strings.TrimSpace(source), "TeyvatNotebook") || isNotebookName(name) {
		return "notebook"
	}
	category, _ := parseBagScanName(name)
	if strings.EqualFold(strings.TrimSpace(source), "BagScan") || category != "" {
		return "bagscan"
	}
	return "game"
}

// isNotebookName 兼容旧脚本的账户前缀，同时避免把旧扫描前缀识别成记事本。
func isNotebookName(name string) bool {
	category, materialName := parseBagScanName(name)
	if category != "" {
		return false
	}
	// 顺序与 bagFormatters.js 一致，完整名称优先于较短的后缀名称。
	for _, knownName := range []string{"抽卡资源总价值", "圣遗物总经验", "小经验瓶", "大经验瓶", "纠缠之缘", "可用抽数", "原石", "摩拉"} {
		if materialName == knownName || strings.HasSuffix(materialName, knownName) {
			return name != knownName && strings.HasSuffix(name, knownName)
		}
	}
	return false
}

// parseBagScanName 解析历史 bagscan-分类-材料名，格式不完整时继续使用原始材料名。
func parseBagScanName(name string) (string, string) {
	name = strings.TrimSpace(name)
	const prefix = "bagscan-"
	if !strings.HasPrefix(strings.ToLower(name), prefix) {
		return "", name
	}
	payload := name[len(prefix):]
	category, materialName, found := strings.Cut(payload, "-")
	if !found || category == "" || materialName == "" {
		return "", name
	}
	return category, materialName
}

// sourceLabel 使用札记中已有的来源名称，方便同名材料在通知中保持可辨识。
func sourceLabel(source string) string {
	switch source {
	case "notebook":
		return "提瓦特记事本"
	case "bagscan":
		return "背包扫描"
	default:
		return "游戏背包"
	}
}

// parseRecordTime 沿用每日汇报支持的六种时间格式，拒绝损坏时间。
func parseRecordTime(value string) (time.Time, bool) {
	for _, layout := range []string{"2006/1/2 15:04:05", "2006/01/02 15:04:05", "2006-01-02 15:04:05", "2006/1/2", "2006/01/02", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, strings.TrimSpace(value), time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// sameLocalDate 比较已经转换到本地时区的自然日，不引入游戏日分界。
func sameLocalDate(left, right time.Time) bool {
	leftYear, leftMonth, leftDay := left.Date()
	rightYear, rightMonth, rightDay := right.Date()
	return leftYear == rightYear && leftMonth == rightMonth && leftDay == rightDay
}
