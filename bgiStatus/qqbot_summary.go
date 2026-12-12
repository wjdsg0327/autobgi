package bgiStatus

import (
	"auto-bgi/autoLog"
	"fmt"
	"sort"
	"strings"
	"time"
)

// qqBotGroupSummaryRow 保存一条配置组汇总，供不同 QQBot Markdown 样式复用。
type qqBotGroupSummaryRow struct {
	order       int
	name        string
	executeTime time.Duration
	diff        time.Duration
	hasDiff     bool
}

// qqBotGroupSummary 保存一次配置组汇总的日期、明细和总耗时。
type qqBotGroupSummary struct {
	date  time.Time
	rows  []qqBotGroupSummaryRow
	total time.Duration
}

// buildQQBotGroupSummary 统一计算配置组耗时、历史差值和原始顺序。
// archive 为 true 时保留每日汇总原有的归档副作用。
func buildQQBotGroupSummary(groups []LogAnalysis2Struct, archiveRecordMap map[string]string, groupNameOrder []string, archive bool, date time.Time) qqBotGroupSummary {
	orderMap := make(map[string]int, len(groupNameOrder))
	for index, name := range groupNameOrder {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, exists := orderMap[name]; !exists {
			orderMap[name] = index
		}
	}

	rows := make([]qqBotGroupSummaryRow, 0, len(groups))
	rowIndex := make(map[string]int, len(groups))
	nextFallbackOrder := len(groupNameOrder)
	total := time.Duration(0)
	for _, group := range groups {
		name := strings.TrimSpace(group.GroupName)
		if name == "" {
			continue
		}
		if archive {
			// 每日统计继续写入归档记录，QQBot 专用格式只改变发送内容。
			Archive(group)
		}

		executeTime := sumGroupExecuteDuration(group)
		total += executeTime
		index, exists := rowIndex[name]
		if !exists {
			// 未出现在原始顺序列表中的配置组，按日志首次出现顺序排在已知配置组之后。
			order := nextFallbackOrder
			nextFallbackOrder++
			if knownOrder, ok := orderMap[name]; ok {
				order = knownOrder
			}
			index = len(rows)
			rowIndex[name] = index
			rows = append(rows, qqBotGroupSummaryRow{
				order: order,
				name:  name,
			})
		}
		rows[index].executeTime += executeTime
	}

	for index := range rows {
		if archiveTime, ok := archiveRecordMap[rows[index].name]; ok {
			if duration, err := time.ParseDuration(archiveTime); err == nil {
				rows[index].diff = rows[index].executeTime - duration
				rows[index].hasDiff = true
			} else {
				autoLog.Sugar.Warnf("QQBot汇总-解析配置组[%s]历史耗时失败: %v", rows[index].name, err)
			}
		}
	}

	// 稳定排序保证同一条日志在不同通知入口中的配置组顺序一致。
	sort.SliceStable(rows, func(left, right int) bool {
		if rows[left].order == rows[right].order {
			return rows[left].name < rows[right].name
		}
		return rows[left].order < rows[right].order
	})
	return qqBotGroupSummary{date: date, rows: rows, total: total}
}

// buildQQBotDailyGroupSummary 读取当天日志并生成 QQBot 配置组汇总。
func buildQQBotDailyGroupSummary(now time.Time) qqBotGroupSummary {
	archiveRecordMap, err := ArchiveRecordList()
	if err != nil {
		autoLog.Sugar.Errorf("QQBot汇总-查询配置组归档失败: %v", err)
		archiveRecordMap = map[string]string{}
	}
	filename := fmt.Sprintf("better-genshin-impact%s.log", now.Format("20060102"))
	groups, groupNameOrder := GroupTime(filename)
	return buildQQBotGroupSummary(groups, archiveRecordMap, groupNameOrder, true, now)
}

// formatQQBotDurationDiff 将耗时差值转换为适合 Markdown 展示的文字。
func formatQQBotDurationDiff(row qqBotGroupSummaryRow) string {
	if !row.hasDiff {
		return "暂无历史对比"
	}
	if row.diff > 0 {
		return "+" + row.diff.String()
	}
	return row.diff.String()
}

// formatQQBotGroupSection 生成配置组 Markdown 分区，标题由调用方按通知类型指定。
func formatQQBotGroupSection(summary qqBotGroupSummary, title string) string {
	var builder strings.Builder
	builder.WriteString(title)
	builder.WriteString("\n\n")
	builder.WriteString(fmt.Sprintf("> 执行配置组：%d 个\n\n", len(summary.rows)))
	if len(summary.rows) == 0 {
		builder.WriteString("- 今日没有读取到配置组执行记录")
		return builder.String()
	}
	for _, row := range summary.rows {
		builder.WriteString(fmt.Sprintf("- **%s** · `%s` · 较上次 `%s`\n", row.name, row.executeTime, formatQQBotDurationDiff(row)))
	}
	builder.WriteString(fmt.Sprintf("\n**合计耗时：`%s`**", summary.total))
	return builder.String()
}

// formatPlainGroupSummary 恢复每个配置组一行、末尾合计的简洁通知格式。
func formatPlainGroupSummary(summary qqBotGroupSummary, title string) string {
	var builder strings.Builder
	builder.WriteString(title)
	builder.WriteByte('\n')
	// 沿用原始顺序编号和耗时差值，没有历史记录时差值显示为零。
	for _, row := range summary.rows {
		builder.WriteString(fmt.Sprintf("%d.【%s--%s】(%s)\n", row.order, row.name, row.executeTime, row.diff))
	}
	builder.WriteString(fmt.Sprintf("【合计--%s】\n", summary.total))
	return builder.String()
}

// formatQQBotGroupSummary 为 QQ 指令“汇总”和定时汇总生成专用 Markdown 通知。
func formatQQBotGroupSummary(summary qqBotGroupSummary) string {
	var builder strings.Builder
	builder.WriteString("# 📊 配置组执行汇总\n\n")
	builder.WriteString(fmt.Sprintf("> 日期：%s\n\n", summary.date.Format("2006-01-02")))
	builder.WriteString(formatQQBotGroupSection(summary, "## ⏱ 执行明细"))
	return builder.String()
}

// formatQQBotOneDragonCompletion 为一条龙结束生成原来的纯文本通知。
func formatQQBotOneDragonCompletion(summary qqBotGroupSummary) string {
	title := fmt.Sprintf("一条龙和配置组任务结束(%s)", summary.date.Format("2006-01-02"))
	return formatPlainGroupSummary(summary, title)
}

// formatQQBotDailySection 将旧版每日汇报分区转换为 QQBot Markdown 列表。
func formatQQBotDailySection(title, section string) string {
	lines := strings.Split(strings.TrimSpace(section), "\n")
	var builder strings.Builder
	builder.WriteString(title)
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		builder.WriteString("\n- ")
		builder.WriteString(line)
	}
	if len(lines) == 1 {
		builder.WriteString("\n- 暂无记录")
	}
	return builder.String()
}

// BuildQQBotOneDragonCompletion 生成自动一条龙结束通知，不读取或应用统一模板。
func BuildQQBotOneDragonCompletion(groups []LogAnalysis2Struct, archiveRecordMap map[string]string, groupNameOrder []string, now time.Time) string {
	summary := buildQQBotGroupSummary(groups, archiveRecordMap, groupNameOrder, false, now)
	return formatQQBotOneDragonCompletion(summary)
}

// BuildQQBotGroupSummary 生成 QQ 指令和定时配置组汇总使用的专用 Markdown。
func BuildQQBotGroupSummary(now time.Time) string {
	return formatQQBotGroupSummary(buildQQBotDailyGroupSummary(now))
}

// BuildQQBotDailyReportMessages 生成每日汇报的 QQBot Markdown 消息，并按消息长度安全分段。
func BuildQQBotDailyReportMessages(now time.Time) []string {
	// QQBot 同样固定整份汇报的默认角色，保留专用通知格式。
	role, _ := dailyReportRole(nil)
	summary := buildQQBotDailyGroupSummary(now)
	sections := []string{
		fmt.Sprintf("# 📊 每日汇报\n\n> 日期：%s\n\n%s", now.Format("2006-01-02"), formatQQBotGroupSection(summary, "## 🧭 配置组执行")),
		formatQQBotDailySection("## 💰 摩拉收益", buildDailyReportMorale(now, role)),
		formatQQBotDailySection("## 🧪 吃药统计", buildDailyReportEatStatistics(now)),
		formatQQBotDailySection("## 📦 关注材料", buildDailyReportFocusedMaterials(now)),
	}
	return splitDailyReportMessage(strings.Join(sections, "\n\n"), dailyReportMaxMessageLen)
}
