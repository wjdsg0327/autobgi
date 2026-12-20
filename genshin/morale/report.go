// Package morale 提供今日摩拉收益查询和海报生成所需的数据模型。
package morale

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// RefreshHour 是原神旅行札记的本地日切点，凌晨 4 点前仍归入前一个统计日。
const RefreshHour = 4

// Category 表示一个收益来源分类。
type Category struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Count  int     `json:"count"`
	Morale int     `json:"morale"`
	Share  float64 `json:"share"`
}

// MonsterStats 保存页面中常用的怪物分档统计。
type MonsterStats struct {
	TotalCount  int `json:"total_count"`
	TotalMorale int `json:"total_morale"`
	EliteCount  int `json:"elite_count"`
	EliteMorale int `json:"elite_morale"`
	SmallCount  int `json:"small_count"`
	SmallMorale int `json:"small_morale"`
}

// EliteBreakdown 对应 Morale.vue 中精英怪的六个固定收益档位。
type EliteBreakdown struct {
	Morale int `json:"morale"`
	Count  int `json:"count"`
}

// eliteMoraleValues 是页面固定展示的六个精英怪收益档位。
var eliteMoraleValues = []int{200, 400, 600, 800, 1200, 3000}

// Report 是独立于网页响应结构的收益海报数据。
type Report struct {
	Date        string           `json:"date"`
	Start       string           `json:"start"`
	End         string           `json:"end"`
	TotalCount  int              `json:"total_count"`
	TotalMorale int              `json:"total_morale"`
	Categories  []Category       `json:"categories"`
	Monsters    MonsterStats     `json:"monsters"`
	Elite       []EliteBreakdown `json:"elite_breakdown"`
	GeneratedAt time.Time        `json:"generated_at"`
}

// FetchOptions 描述本机收益 API 的查询参数。
type FetchOptions struct {
	BaseURL    string
	APIKey     string
	Date       string
	HTTPClient *http.Client
}

// TodayRefreshDate 根据本地时间返回当前 4 点刷新日对应的日期键。
func TodayRefreshDate(now time.Time) string {
	localNow := now.In(time.Local)
	if localNow.Hour() < RefreshHour {
		localNow = localNow.AddDate(0, 0, -1)
	}
	return localNow.Format("2006-01-02")
}

// FetchTodayReport 查询当前 4 点刷新日的两份收益数据并合并为海报数据。
func FetchTodayReport(ctx context.Context, options FetchOptions) (Report, error) {
	now := time.Now().In(time.Local)
	date := strings.TrimSpace(options.Date)
	if date == "" {
		date = TodayRefreshDate(now)
	}
	if parsed, err := time.ParseInLocation("2006-01-02", date, time.Local); err != nil || parsed.Format("2006-01-02") != date {
		return Report{}, fmt.Errorf("收益日期格式无效：%s", date)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(options.BaseURL), "/")
	if baseURL == "" {
		return Report{}, errors.New("收益接口地址未配置")
	}
	client := options.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}

	recordData, err := fetchEnvelope(ctx, client, baseURL+"/api/BagStatistics/Morale", options.APIKey, date)
	if err != nil {
		return Report{}, fmt.Errorf("读取今日摩拉记录失败：%w", err)
	}
	incomeData, err := fetchEnvelope(ctx, client, baseURL+"/api/BagStatistics/MoraleIncomeBook", options.APIKey, date)
	if err != nil {
		return Report{}, fmt.Errorf("读取收益来源统计失败：%w", err)
	}

	report, err := buildReport(date, recordData, incomeData)
	if err != nil {
		return Report{}, err
	}
	// 当前刷新日只统计到海报生成时刻，避免把尚未发生的未来时间展示出来。
	report.Start, report.End = formatRefreshRange(date, now)
	report.GeneratedAt = now
	return report, nil
}

// fetchEnvelope 请求接口并解包统一的 {data: ...} 响应。
func fetchEnvelope(ctx context.Context, client *http.Client, endpoint, apiKey, date string) (map[string]any, error) {
	query := url.Values{}
	query.Set("type", "day")
	query.Set("date", date)
	query.Set("refresh_hour", fmt.Sprintf("%d", RefreshHour))
	requestURL := endpoint + "?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("创建收益请求失败：%w", err)
	}
	if strings.TrimSpace(apiKey) != "" {
		request.Header.Set("apiKey", apiKey)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("收益接口请求失败：%w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("读取收益接口响应失败：%w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("收益接口返回 HTTP %d：%s", response.StatusCode, limitErrorText(body))
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("收益接口响应不是有效 JSON：%w", err)
	}
	rawData, ok := envelope["data"]
	if !ok || len(rawData) == 0 || string(rawData) == "null" {
		if rawError, exists := envelope["error"]; exists {
			return nil, fmt.Errorf("收益接口返回错误：%s", limitErrorText(rawError))
		}
		return nil, errors.New("收益接口响应缺少 data")
	}
	var data map[string]any
	if err := json.Unmarshal(rawData, &data); err != nil {
		return nil, fmt.Errorf("收益接口 data 结构异常：%w", err)
	}
	return data, nil
}

// formatRefreshRange 生成 4 点刷新日的显示范围，4 点前会自然显示为昨天 4 点到当前时刻。
func formatRefreshRange(date string, now time.Time) (string, string) {
	localDate, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return date + " 04:00", now.In(time.Local).Format("2006-01-02 15:04")
	}
	start := time.Date(localDate.Year(), localDate.Month(), localDate.Day(), RefreshHour, 0, 0, 0, time.Local)
	localNow := now.In(time.Local)
	// 历史日期仍展示完整的刷新日；当前刷新日结束于生成时刻。
	if date == TodayRefreshDate(localNow) && !localNow.Before(start) {
		return start.Format("2006-01-02 15:04"), localNow.Format("2006-01-02 15:04")
	}
	return start.Format("2006-01-02 15:04"), start.AddDate(0, 0, 1).Format("2006-01-02 15:04")
}

// buildReport 将主台账和来源账本的字段转换为稳定的报告结构。
func buildReport(date string, recordData, incomeData map[string]any) (Report, error) {
	items, _ := recordData["items"].([]any)
	total := 0
	count := 0
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		value := firstNumber(item, "num", "Num", "morale", "Morale")
		if value != 0 {
			total += value
			count++
		}
	}
	if total == 0 {
		total = firstNumber(recordData, "total_morale", "TotalMorale")
	}
	if total <= 0 {
		return Report{}, errors.New("今日暂无有效摩拉收益记录")
	}

	categories := parseCategories(incomeData, total)
	monster := MonsterStats{
		TotalCount:  firstNumber(incomeData, "monster_count"),
		TotalMorale: firstNumber(incomeData, "monster_morale"),
		EliteCount:  firstNumber(incomeData, "elite_count"),
		EliteMorale: firstNumber(incomeData, "elite_morale"),
		SmallCount:  firstNumber(incomeData, "small_count"),
		SmallMorale: firstNumber(incomeData, "small_morale"),
	}
	if monster.TotalCount == 0 {
		monster.TotalCount = monster.EliteCount + monster.SmallCount
	}
	if monster.TotalMorale == 0 {
		monster.TotalMorale = monster.EliteMorale + monster.SmallMorale
	}
	if count == 0 {
		count = firstNumber(incomeData, "total_count")
	}
	localDate, _ := time.ParseInLocation("2006-01-02", date, time.Local)
	nextDate := localDate.AddDate(0, 0, 1)
	return Report{
		Date:        date,
		Start:       date + " 04:00",
		End:         nextDate.Format("2006-01-02") + " 04:00",
		TotalCount:  count,
		TotalMorale: total,
		Categories:  categories,
		Monsters:    monster,
		Elite:       parseEliteBreakdown(items),
		GeneratedAt: time.Now().In(time.Local),
	}, nil
}

// parseEliteBreakdown 复刻 Morale.vue 的精英档位统计，兼容明细和汇总备注。
func parseEliteBreakdown(items []any) []EliteBreakdown {
	counts := make(map[int]int, len(eliteMoraleValues))
	for _, value := range eliteMoraleValues {
		counts[value] = 0
	}
	for _, raw := range items {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if mark, ok := parseMoraleMark(record); ok {
			consumeEliteMark(mark, counts)
			continue
		}
		morale := firstNumber(record, "single_morale", "SingleMorale", "num", "Num", "morale", "Morale")
		if isEliteMonsterReward(firstNumber(record, "action_id", "ActionID"), firstString(record, "action", "Action"), morale) {
			count := firstNumber(record, "detail_count", "DetailCount")
			if count <= 0 {
				count = 1
			}
			counts[morale] += count
		}
	}
	result := make([]EliteBreakdown, 0, len(eliteMoraleValues))
	for _, value := range eliteMoraleValues {
		result = append(result, EliteBreakdown{Morale: value, Count: counts[value]})
	}
	return result
}

// consumeEliteMark 按页面相同的 details、actions、days、sources 优先级解析汇总备注。
func consumeEliteMark(mark map[string]any, counts map[int]int) {
	if details, ok := mark["details"].([]any); ok && len(details) > 0 {
		for _, raw := range details {
			detail, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			morale := firstNumber(detail, "single_morale", "SingleMorale")
			if isEliteMonsterReward(0, firstString(detail, "action", "Action"), morale) {
				count := firstNumber(detail, "count", "Count")
				if count <= 0 {
					count = 1
				}
				counts[morale] += count
			}
		}
		return
	}
	if actions, ok := mark["actions"].([]any); ok && len(actions) > 0 {
		for _, raw := range actions {
			action, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			count := firstNumber(action, "count", "Count")
			average := roundedAverage(firstNumber(action, "morale", "Morale"), count)
			if average > 3000 {
				continue
			}
			actionText := firstString(action, "action", "Action")
			elite := normalizeMonsterType(actionText) == "精英怪" ||
				(normalizeMonsterType(actionText) == "" && isEliteMonsterReward(0, actionText, average))
			if elite && isEliteMorale(average) {
				if count > 0 {
					counts[average] += count
				}
			}
		}
		return
	}
	if days, ok := mark["days"].([]any); ok && len(days) > 0 {
		for _, raw := range days {
			if day, ok := raw.(map[string]any); ok {
				consumeEliteMark(day, counts)
			}
		}
		return
	}
	if sources, ok := mark["sources"].([]any); ok && len(sources) > 0 {
		for _, raw := range sources {
			source, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			morale := firstNumber(source, "morale", "Morale")
			if isEliteMonsterReward(firstNumber(source, "action_id", "actionID", "ActionID"), firstString(source, "action", "Action"), morale) {
				count := firstNumber(source, "count", "Count")
				if count <= 0 {
					count = 1
				}
				if count > 0 {
					counts[morale] += count
				}
			}
		}
	}
}

// parseMoraleMark 将记录备注解码为对象，兼容字符串和已解包对象。
func parseMoraleMark(record map[string]any) (map[string]any, bool) {
	raw, ok := record["mark"]
	if !ok {
		raw, ok = record["Mark"]
	}
	if !ok {
		return nil, false
	}
	switch value := raw.(type) {
	case map[string]any:
		return value, true
	case string:
		var mark map[string]any
		if json.Unmarshal([]byte(value), &mark) == nil && len(mark) > 0 {
			return mark, true
		}
	}
	return nil, false
}

// isEliteMonsterReward 判断动作和单次摩拉是否命中页面的精英怪规则。
func isEliteMonsterReward(actionID int, action string, morale int) bool {
	if morale <= 0 || morale > 3000 || !isEliteMorale(morale) {
		return false
	}
	if strings.Contains(strings.ToUpper(strings.TrimSpace(action)), "BBOSS") {
		return false
	}
	if actionID == 37 {
		return true
	}
	action = strings.TrimSpace(action)
	for _, keyword := range []string{"击杀怪物", "击杀", "杀怪", "怪物", "讨伐", "敌人", "锄地"} {
		if strings.Contains(action, keyword) {
			return true
		}
	}
	return normalizeMonsterType(action) == "精英怪"
}

// normalizeMonsterType 兼容页面和历史归档中的精英怪名称。
func normalizeMonsterType(action string) string {
	switch strings.TrimSpace(action) {
	case "精英怪", "普通精英怪", "中级精英怪", "高级精英怪":
		return "精英怪"
	case "小怪":
		return "小怪"
	default:
		return ""
	}
}

// isEliteMorale 判断收益是否属于页面固定的精英档位。
func isEliteMorale(morale int) bool {
	switch morale {
	case 200, 400, 600, 800, 1200, 3000:
		return true
	default:
		return false
	}
}

// roundedAverage 复刻 JavaScript Math.round 对正数收益的平均值计算。
func roundedAverage(total, count int) int {
	if count <= 0 {
		return 0
	}
	return int(float64(total)/float64(count) + 0.5)
}

// parseCategories 优先使用接口返回的 categories，缺失时由兼容字段恢复分类。
func parseCategories(data map[string]any, total int) []Category {
	result := make([]Category, 0)
	if raw, ok := data["categories"].([]any); ok {
		for _, item := range raw {
			row, ok := item.(map[string]any)
			if !ok {
				continue
			}
			morale := firstNumber(row, "morale", "total_morale")
			count := firstNumber(row, "count", "total_count")
			if morale == 0 && count == 0 {
				continue
			}
			result = append(result, Category{
				Key:    firstString(row, "key"),
				Label:  firstString(row, "label"),
				Count:  count,
				Morale: morale,
				Share:  firstFloat(row, "share"),
			})
		}
	}
	if len(result) == 0 {
		for _, item := range []struct {
			key, label, countKey, moraleKey string
		}{
			{"monster", "击杀怪物", "monster_count", "monster_morale"},
			{"chest", "宝箱", "chest_count", "chest_morale"},
			{"task", "任务", "task_count", "task_morale"},
			{"other", "其他收益", "other_count", "other_morale"},
		} {
			count := firstNumber(data, item.countKey)
			morale := firstNumber(data, item.moraleKey)
			if count != 0 || morale != 0 {
				result = append(result, Category{Key: item.key, Label: item.label, Count: count, Morale: morale})
			}
		}
	}
	sum := 0
	for index := range result {
		sum += result[index].Morale
	}
	if sum == 0 {
		sum = total
	}
	for index := range result {
		if result[index].Share == 0 && sum > 0 {
			result[index].Share = float64(result[index].Morale) * 100 / float64(sum)
		}
	}
	return result
}

// firstNumber 兼容本地接口中可能出现的数字、字符串和 json.Number。
func firstNumber(data map[string]any, keys ...string) int {
	for _, key := range keys {
		value, ok := data[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case int64:
			return int(typed)
		case int32:
			return int(typed)
		case uint:
			return int(typed)
		case uint64:
			return int(typed)
		case json.Number:
			if number, err := typed.Int64(); err == nil {
				return int(number)
			}
		case string:
			if number, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil {
				return number
			}
		}
	}
	return 0
}

// firstFloat 读取分类占比并兼容字符串数字。
func firstFloat(data map[string]any, keys ...string) float64 {
	for _, key := range keys {
		value, ok := data[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return typed
		case string:
			if number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64); err == nil {
				return number
			}
		}
	}
	return 0
}

// firstString 从 JSON 对象中读取文本字段。
func firstString(data map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := data[key].(string); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// limitErrorText 限制服务端错误回显长度，避免把整段 HTML 或堆栈发到机器人。
func limitErrorText(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len([]rune(text)) > 300 {
		return string([]rune(text)[:300]) + "..."
	}
	return text
}
