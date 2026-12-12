package bgiStatus

import (
	"auto-bgi/LogKeyword"
	"auto-bgi/autoLog"
	"strings"
	"time"
)

func LogKeywordLog(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}

	rules := LogKeyword.SnapshotTriggers()
	if len(rules) == 0 {
		return
	}

	for _, rule := range rules {
		if !logKeywordMatches(line, rule) {
			continue
		}

		autoLog.Sugar.Infof("日志自动化命中关键词: %s", rule.Keyword)
		info, _, _ := getStatusSnapshot()
		ctx := LogKeyword.ActionContext{
			Keyword: rule.Keyword,
			Line:    line,
			Group:   info.Group,
			Route:   info.MapTrackingLine,
			Time:    time.Now(),
		}
		// 含监控的规则在后台等待复查，日志线程可继续读取并匹配下一行。
		LogKeyword.DispatchRule(rule, ctx)
	}
}

// logKeywordMatches 根据规则模式执行包含匹配或预编译的正则匹配。
func logKeywordMatches(line string, rule LogKeyword.TriggerRule) bool {
	if strings.TrimSpace(rule.Keyword) == "" {
		return false
	}
	if rule.MatchMode == "regex" {
		if rule.Regex == nil {
			return false
		}
		return rule.Regex.MatchString(line)
	}
	return strings.Contains(line, rule.Keyword)
}
