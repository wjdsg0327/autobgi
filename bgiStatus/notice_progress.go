package bgiStatus

import (
	"auto-bgi/Notice"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// noticeProgressPercent 按首页同一采样点的时间优先规则计算进度；通知输出限制为百分之零到一百。
func noticeProgressPercent(info bgiLogStatus, detail BGIGroupRunDetail, now time.Time) int {
	if noticeProgressCompleted(info) {
		return 100
	}
	// 首页把历史耗时取整到秒；缺少历史耗时时，使用开始到预计结束的区间。
	total, totalErr := time.ParseDuration(strings.TrimSpace(detail.LastRunDuration))
	if totalErr != nil || total <= 0 {
		total = 0
	} else {
		total = total.Round(time.Second)
	}
	if total <= 0 && !detail.StartTime.IsZero() && !detail.ExpectedEndTime.IsZero() {
		total = detail.ExpectedEndTime.Sub(detail.StartTime)
	}
	if total > 0 {
		candidates := make([]float64, 0, 3)
		// 首页的“已经运行”包含历史分段和当前分段，不能仅取缓存的历史时长。
		_, alreadyErr := time.ParseDuration(strings.TrimSpace(detail.AlreadyRunTime))
		if alreadyErr == nil || !detail.StartTime.IsZero() {
			candidates = append(candidates, math.Max(0, dynamicAlreadyRunDuration(detail, now).Seconds()))
		}
		if !detail.ExpectedEndTime.IsZero() {
			candidates = append(candidates, total.Seconds()-detail.ExpectedEndTime.Sub(now).Seconds())
		}
		if !detail.StartTime.IsZero() {
			candidates = append(candidates, now.Sub(detail.StartTime).Seconds())
		}
		if len(candidates) > 0 {
			elapsed := candidates[0]
			for _, candidate := range candidates[1:] {
				if candidate > elapsed {
					elapsed = candidate
				}
			}
			// 先约束浮点比例再转为整数，避免极短耗时或超长运行时间溢出。
			return int(math.Round(math.Max(0, math.Min(100, elapsed/total.Seconds()*100))))
		}
	}
	// 回退顺序与首页一致；一条龙配置组数量不能代表当前配置组内的进度。
	for _, value := range []string{info.ConfigurationGroupExecutionProgress, info.JSProgress} {
		if percent, ok := parseNoticePercent(value); ok {
			return percent
		}
	}
	return 0
}

// noticeProgressCompleted 与首页一致，仅凭配置组明确结束标记判定完成，忽略上条路线的结束残留。
func noticeProgressCompleted(info bgiLogStatus) bool {
	return strings.Contains(info.Group, "==(已经结束)") ||
		strings.TrimSpace(info.ConfigurationGroupExecutionProgress) == "已经结束"
}

// parseNoticePercent 解析百分比或当前值/总值格式。
func parseNoticePercent(value string) (int, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return 0, false
	}
	percentPattern := regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%`)
	if match := percentPattern.FindStringSubmatch(text); len(match) == 2 {
		percent, err := strconv.ParseFloat(match[1], 64)
		if err == nil {
			return clampNoticePercent(int(math.Round(percent))), true
		}
	}
	fractionPattern := regexp.MustCompile(`(\d+)\s*/\s*(\d+)`)
	if match := fractionPattern.FindStringSubmatch(text); len(match) == 3 {
		current, currentErr := strconv.ParseFloat(match[1], 64)
		total, totalErr := strconv.ParseFloat(match[2], 64)
		if currentErr == nil && totalErr == nil && total > 0 {
			return clampNoticePercent(int(math.Round(current / total * 100))), true
		}
	}
	return 0, false
}

// clampNoticePercent 将百分比限制在进度条允许的范围内。
func clampNoticePercent(percent int) int {
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// formatNoticeProgressForStatus 将状态快照转换为通知模板使用的 Emoji 进度条。
func formatNoticeProgressForStatus(info bgiLogStatus, detail BGIGroupRunDetail, now time.Time) string {
	return Notice.FormatNoticeProgress(noticeProgressPercent(info, detail, now))
}
