package bgiStatus

import (
	"auto-bgi/Notice"
	"auto-bgi/abgiConstant"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin/dailyreport"
	"auto-bgi/models"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	dailyReportMaxMessageLen = 1500
	dailyReportSendInterval  = time.Second
)

type dailyReportGroupRow struct {
	order       int
	name        string
	executeTime time.Duration
	diff        time.Duration
	hasDiff     bool
}

type dailyReportEatSummary struct {
	total       int
	replenished int
	recordCount int
	items       map[string]dailyReportEatItem
}

// dailyReportEatItem 保存单个药品当天的库存减少和库存增加。
type dailyReportEatItem struct {
	consumed    int
	replenished int
}

// SendDailyReport 发送每日汇报。为了兼容微信等短消息渠道，每个章节会单独发送。
func SendDailyReport() {
	if config.Cfg.Notice.Type == "QQBot" {
		// QQBot 每日汇报使用专用 Markdown，并绕过用户配置的统一通知模板。
		messages := BuildQQBotDailyReportMessages(time.Now())
		for index, message := range messages {
			if err := Notice.SendQQMarkdownText(message); err != nil {
				autoLog.Sugar.Errorf("QQBot每日汇报第%d段发送失败: %v", index+1, err)
			}
			if index < len(messages)-1 {
				time.Sleep(dailyReportSendInterval)
			}
		}
		return
	}
	messages := BuildDailyReportMessages(time.Now())
	for i, message := range messages {
		Notice.SentText(message, config.Cfg.Notice.Type)
		if i < len(messages)-1 {
			time.Sleep(dailyReportSendInterval)
		}
	}
}

func BuildDailyReportMessages(now time.Time) []string {
	// 整份日报共用一次默认角色快照，生成期间切换默认不会混合两个账户。
	role, _ := config.CurrentGameRole()
	sections := []string{
		BuildDailyReportOverview(now),
		BuildDailyReportGroups(now),
		buildDailyReportMorale(now, role),
		buildDailyReportEatStatistics(now),
		buildDailyReportFocusedMaterials(now),
	}

	var messages []string
	for _, section := range sections {
		messages = append(messages, splitDailyReportMessage(section, dailyReportMaxMessageLen)...)
	}
	return messages
}

func BuildDailyReportOverview(now time.Time) string {
	return fmt.Sprintf("每日汇报(%s)\n今日数据已生成，下面分段发送。", now.Format("2006-01-02"))
}

func BuildDailyReportGroups(now time.Time) string {
	archiveRecordMap, err := ArchiveRecordList()
	if err != nil {
		autoLog.Sugar.Errorf("每日汇报-查询配置组归档失败: %v", err)
		archiveRecordMap = map[string]string{}
	}

	filename := fmt.Sprintf("better-genshin-impact%s.log", now.Format("20060102"))
	groupTime, groupNameOrder := GroupTime(filename)
	if len(groupTime) == 0 {
		return "每日汇报-配置组\n今日暂无配置组执行记录"
	}

	orderMap := make(map[string]int, len(groupNameOrder))
	for index, name := range groupNameOrder {
		if _, ok := orderMap[name]; !ok {
			orderMap[name] = index
		}
	}

	rows := make([]dailyReportGroupRow, 0, len(groupTime))
	sumExecuteTime := time.Duration(0)
	for _, groupMap := range groupTime {
		executeTime := sumGroupExecuteDuration(groupMap)
		sumExecuteTime += executeTime
		Archive(groupMap)

		row := dailyReportGroupRow{
			order:       len(groupNameOrder) + len(rows),
			name:        groupMap.GroupName,
			executeTime: executeTime,
		}
		if order, ok := orderMap[groupMap.GroupName]; ok {
			row.order = order
		}
		if archiveRecord, ok := archiveRecordMap[groupMap.GroupName]; ok {
			if duration, err := time.ParseDuration(archiveRecord); err == nil {
				row.diff = executeTime - duration
				row.hasDiff = true
			}
		}
		rows = append(rows, row)
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].order == rows[j].order {
			return rows[i].name < rows[j].name
		}
		return rows[i].order < rows[j].order
	})

	var builder strings.Builder
	builder.WriteString("每日汇报-配置组\n")
	for index, row := range rows {
		diffText := "--"
		if row.hasDiff {
			diffText = row.diff.String()
		}
		builder.WriteString(fmt.Sprintf("%d.【%s--%s】(%s)\n", index+1, row.name, row.executeTime, diffText))
	}
	builder.WriteString(fmt.Sprintf("【合计--%s】", sumExecuteTime))
	return builder.String()
}

func sumGroupExecuteDuration(group LogAnalysis2Struct) time.Duration {
	executeTime := time.Duration(0)
	for _, segment := range group.Segments {
		if segment.Consuming == "" {
			continue
		}
		duration, err := time.ParseDuration(segment.Consuming)
		if err != nil {
			autoLog.Sugar.Errorf("每日汇报-解析配置组耗时失败: %v", err)
			continue
		}
		executeTime += duration
	}
	return executeTime
}

func buildDailyReportMorale(now time.Time, roles ...config.GameRoleInfo) string {
	records, ok := queryDailyMoraleRecords(now, roles...)
	if !ok || len(records) == 0 {
		return "每日汇报-摩拉收益\n今日暂无摩拉记录"
	}

	today := now.Format("2006-01-02")
	book := models.BuildMoraleIncomeBook(records, "day", today)
	if book.TotalCount == 0 && book.TotalMorale == 0 {
		return "每日汇报-摩拉收益\n今日暂无摩拉记录"
	}

	return strings.Join([]string{
		"每日汇报-摩拉收益",
		fmt.Sprintf("今日总收益：%s", formatDailyReportInt(book.TotalMorale)),
		fmt.Sprintf("精英怪：%s", formatDailyReportInt(book.EliteMorale)),
		fmt.Sprintf("小怪：%s", formatDailyReportInt(book.SmallMorale)),
		fmt.Sprintf("宝箱：%s", formatDailyReportInt(book.ChestMorale)),
	}, "\n")
}

func queryDailyMoraleRecords(now time.Time, roles ...config.GameRoleInfo) ([]models.MoraleRecord, bool) {
	if models.DB == nil {
		return nil, false
	}
	role, ok := dailyReportRole(roles)
	if !ok {
		autoLog.Sugar.Errorf("每日汇报-摩拉统计失败: 未找到当前原神角色")
		return nil, false
	}

	today := now.Format("2006-01-02")
	uid := role.GameId
	var records []models.MoraleRecord
	err := models.DB.Model(&models.MoraleRecord{}).
		Where("uid = ? AND record_type = ? AND (period = ? OR time LIKE ?)", uid, models.MoraleRecordTypeDay, today, today+"%").
		Order("time DESC").
		Find(&records).Error
	if err != nil {
		autoLog.Sugar.Errorf("每日汇报-查询日摩拉汇总失败: %v", err)
		return nil, false
	}
	if len(records) > 0 {
		return records, true
	}

	err = models.DB.Model(&models.MoraleRecord{}).
		Where("uid = ? AND time LIKE ? AND (record_type = ? OR record_type = '' OR record_type IS NULL)", uid, today+"%", models.MoraleRecordTypeDetail).
		Order("time DESC").
		Find(&records).Error
	if err != nil {
		autoLog.Sugar.Errorf("每日汇报-查询摩拉明细失败: %v", err)
		return nil, false
	}
	return records, true
}

func buildDailyReportEatStatistics(now time.Time) string {
	summary := readDailyReportEatStatistics(now)
	if summary.recordCount == 0 {
		return "每日汇报-吃药统计\n今日暂无吃药记录"
	}

	names := make([]string, 0, len(summary.items))
	for name, item := range summary.items {
		if item.consumed == 0 && item.replenished == 0 {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)

	var builder strings.Builder
	builder.WriteString("每日汇报-吃药统计\n")
	builder.WriteString(fmt.Sprintf("今日消耗：%d 份", summary.total))
	builder.WriteString(fmt.Sprintf("\n今日补充：%d 份", summary.replenished))
	for _, name := range names {
		item := summary.items[name]
		builder.WriteString(fmt.Sprintf("\n%s：消耗 %d，补充 %d", name, item.consumed, item.replenished))
	}
	if len(names) == 0 {
		builder.WriteString("\n今日没有库存变化")
	}
	return builder.String()
}

func readDailyReportEatStatistics(now time.Time) dailyReportEatSummary {
	summary := dailyReportEatSummary{items: map[string]dailyReportEatItem{}}
	directory := abgiConstant.JsPath("营养袋吃药统计", "assets")
	recordsByDate, err := readEatStatisticsAccount(directory, defaultEatStatisticsAccount, false, func(line int, parseErr error) {
		// 每条损坏记录单独跳过，保证同一文件中的有效库存快照仍能参与汇总。
		autoLog.Sugar.Warnf("每日汇报-吃药统计默认账户第%d行已跳过: %v", line, parseErr)
	})
	if err != nil {
		autoLog.Sugar.Errorf("每日汇报-读取吃药统计失败: %v", err)
		return summary
	}

	dayKey := now.In(time.Local).Format("2006-01-02")
	records := recordsByDate[dayKey]
	if len(records) == 0 {
		return summary
	}
	return summarizeDailyReportEatRecords(records)
}

// parseDailyReportEatLine 保留旧函数签名，统一转发到安全的吃药记录解析器。
func parseDailyReportEatLine(line string) (string, string, int, bool) {
	_, record, err := parseEatStatisticsLine(line)
	if err != nil {
		return "", "", 0, false
	}
	return record.Time, record.Name, record.Count, true
}

// summarizeDailyReportEatRecords 按库存快照计算消耗和补充，首条记录只建立基线。
func summarizeDailyReportEatRecords(records []EatStatistics) dailyReportEatSummary {
	summary := dailyReportEatSummary{items: map[string]dailyReportEatItem{}}
	records = append([]EatStatistics(nil), records...)
	// 文件顺序通常已经按时间写入，但排序可以避免追加记录后导致库存差值方向错误。
	sort.SliceStable(records, func(left, right int) bool {
		leftTime, leftOK := parseDailyReportTime(records[left].Time)
		rightTime, rightOK := parseDailyReportTime(records[right].Time)
		if leftOK != rightOK {
			// 有效时间始终排在异常时间前，避免比较器因异常值返回相互矛盾的结果。
			return leftOK
		}
		if !leftOK {
			// 两条时间都异常时保持文件原始顺序，由 Stable 排序保证结果稳定。
			return false
		}
		return leftTime.Before(rightTime)
	})

	previous := make(map[string]int)
	for _, record := range records {
		summary.recordCount++
		name := strings.TrimSpace(record.Name)
		if previousCount, exists := previous[name]; exists {
			diff := record.Count - previousCount
			item := summary.items[name]
			if diff < 0 {
				item.consumed -= diff
				summary.total -= diff
			} else if diff > 0 {
				item.replenished += diff
				summary.replenished += diff
			}
			summary.items[name] = item
		} else {
			// 当天第一条库存只建立基线，不把已有库存误计为当天消耗。
			summary.items[name] = dailyReportEatItem{}
		}
		previous[name] = record.Count
	}
	return summary
}

// buildDailyReportFocusedMaterials 将札记关注汇总为普通通知和 QQBot 共用的材料分区。
func buildDailyReportFocusedMaterials(now time.Time) string {
	rows, err := queryDailyReportFocusedMaterials(now)
	if err != nil {
		autoLog.Sugar.Errorf("每日汇报-读取关注材料失败: %v", err)
		return "每日汇报-关注材料\n读取关注材料失败"
	}
	if len(rows) == 0 {
		return "每日汇报-关注材料\n暂无关注材料"
	}

	var builder strings.Builder
	builder.WriteString("每日汇报-关注材料")
	for _, row := range rows {
		// 未知库存和缺失日差分别显示占位符，避免把缺记录误报为零。
		currentText, incomeText := "--", "--"
		if row.HasCurrent {
			currentText = formatDailyReportInt64(row.Current)
		}
		if row.HasIncome {
			incomeText = formatDailyReportSignedInt64(row.Income)
		}
		builder.WriteString(fmt.Sprintf("\n%s（%s）：当前 %s，今日 %s", row.Name, row.SourceLabel, currentText, incomeText))
	}
	return builder.String()
}

// BuildBagFocusedMaterials 生成“背包关注”机器人指令的当前库存文本。
func BuildBagFocusedMaterials(now time.Time) string {
	rows, err := queryDailyReportFocusedMaterials(now)
	if err != nil {
		// 关注配置读取失败时保留错误日志，并返回机器人可以直接展示的提示。
		autoLog.Sugar.Errorf("背包关注-读取关注材料失败: %v", err)
		return "背包关注\n读取关注材料失败"
	}
	return formatBagFocusedMaterials(rows)
}

// formatBagFocusedMaterials 按页面关注顺序输出材料来源和当前数量。
func formatBagFocusedMaterials(rows []dailyreport.MaterialRow) string {
	if len(rows) == 0 {
		return "背包关注\n暂无关注材料"
	}

	var builder strings.Builder
	builder.WriteString("背包关注")
	for _, row := range rows {
		currentText := "--"
		if row.HasCurrent {
			// 使用日报相同的数字格式，保证大数量库存容易阅读。
			currentText = formatDailyReportInt64(row.Current)
		}
		builder.WriteString(fmt.Sprintf("\n%s（%s）：当前 %s", row.Name, row.SourceLabel, currentText))
	}
	return builder.String()
}

func parseDailyReportTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006/1/2 15:04:05",
		"2006/01/02 15:04:05",
		"2006-01-02 15:04:05",
		"2006/1/2",
		"2006/01/02",
		"2006-01-02",
	}
	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, value, time.Local)
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func isDailyReportSameDate(timeText string, now time.Time) bool {
	if parsed, ok := parseDailyReportTime(timeText); ok {
		return sameDailyReportDay(parsed, now)
	}
	prefixes := []string{
		now.Format("2006/1/2"),
		now.Format("2006/01/02"),
		now.Format("2006-01-02"),
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(strings.TrimSpace(timeText), prefix) {
			return true
		}
	}
	return false
}

func sameDailyReportDay(left, right time.Time) bool {
	leftYear, leftMonth, leftDay := left.Date()
	rightYear, rightMonth, rightDay := right.Date()
	return leftYear == rightYear && leftMonth == rightMonth && leftDay == rightDay
}

func splitDailyReportMessage(message string, maxLen int) []string {
	if maxLen <= 0 || len([]rune(message)) <= maxLen {
		return []string{message}
	}

	var chunks []string
	var builder strings.Builder
	currentLen := 0
	for _, line := range strings.Split(message, "\n") {
		lineLen := len([]rune(line))
		addLen := lineLen
		if currentLen > 0 {
			addLen++
		}
		if currentLen > 0 && currentLen+addLen > maxLen {
			chunks = append(chunks, builder.String())
			builder.Reset()
			currentLen = 0
		}
		if lineLen > maxLen {
			// 单行内容保持完整，避免把标题、配置组名称或统计数字截成半行。
			if currentLen > 0 {
				chunks = append(chunks, builder.String())
				builder.Reset()
				currentLen = 0
			}
			chunks = append(chunks, line)
			continue
		}
		if currentLen > 0 {
			builder.WriteString("\n")
			currentLen++
		}
		builder.WriteString(line)
		currentLen += lineLen
	}
	if builder.Len() > 0 {
		chunks = append(chunks, builder.String())
	}
	if len(chunks) == 0 {
		return []string{message}
	}
	return chunks
}

func formatDailyReportInt(value int) string {
	return formatDailyReportInt64(int64(value))
}

func formatDailyReportInt64(value int64) string {
	negative := value < 0
	if negative {
		value = -value
	}
	digits := strconv.FormatInt(value, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	if negative {
		return "-" + digits
	}
	return digits
}

func formatDailyReportSignedInt64(value int64) string {
	if value > 0 {
		return "+" + formatDailyReportInt64(value)
	}
	return formatDailyReportInt64(value)
}

// dailyReportRole 显式空快照也不重读默认值，保证无账户时不会中途跳到另一账户。
func dailyReportRole(roles []config.GameRoleInfo) (config.GameRoleInfo, bool) {
	if len(roles) > 0 {
		return roles[0], roles[0].GameId != "" && roles[0].Region != ""
	}
	return config.CurrentGameRole()
}
