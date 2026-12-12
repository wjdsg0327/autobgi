package abgiAi

import (
	"fmt"
	"strings"

	"auto-bgi/bgiStatus"
)

const bgiRuntimeLogLineLimit = 100

type bgiRuntimeLogAnalysis struct {
	RecentLine string
	Signals    []string
}

func tryHandleBgiRuntimeStatusPrompt(prompt string) (string, bool, error) {
	if !isBgiRuntimeStatusPrompt(prompt) {
		return "", false, nil
	}

	indexData := bgiStatus.GetIndexData()
	recent, err := bgiStatus.GetLatestLogLines(bgiRuntimeLogLineLimit)
	answer := buildBgiRuntimeStatusAnswer(indexData, recent)
	if err != nil {
		answer += "\n\n日志读取：没有成功读取最新日志，原因是：" + err.Error()
	}

	return answer, true, nil
}

func isBgiRuntimeStatusPrompt(prompt string) bool {
	compact := compactBgiPrompt(prompt)
	if compact == "" {
		return false
	}

	switch compact {
	case "什么情况", "现在什么情况", "啥情况", "咋回事", "怎么回事":
		return true
	}

	hasSubject := strings.Contains(compact, "bgi") ||
		strings.Contains(compact, "abgi") ||
		strings.Contains(compact, "bettergi")
	if !hasSubject {
		return false
	}

	for _, keyword := range []string{
		"在干嘛",
		"干嘛",
		"什么情况",
		"啥情况",
		"运行情况",
		"状态",
		"咋样",
		"怎么样",
		"怎么了",
		"卡住",
		"卡死",
		"正常吗",
	} {
		if strings.Contains(compact, keyword) {
			return true
		}
	}

	return false
}

func compactBgiPrompt(prompt string) string {
	replacer := strings.NewReplacer(
		" ", "",
		"\t", "",
		"\r", "",
		"\n", "",
		"？", "",
		"?", "",
		"。", "",
		"！", "",
		"!", "",
	)
	return strings.ToLower(replacer.Replace(strings.TrimSpace(prompt)))
}

func buildBgiRuntimeStatusAnswer(indexData map[string]interface{}, recent bgiStatus.LatestLogLines) string {
	analysis := analyzeBgiRecentLogLines(recent.Lines)

	running := indexBool(indexData, "running")
	statusText := "未运行"
	if running {
		statusText = "正在运行"
	}

	var builder strings.Builder
	builder.WriteString(buildBgiRuntimeStatusNarrative(indexData, recent, analysis, running))

	builder.WriteString("\n\n我看到的依据：")
	appendStatusLine(&builder, "状态", statusText)
	appendStatusLine(&builder, "配置组", indexString(indexData, "group"))
	appendStatusLine(&builder, "路线", indexString(indexData, "line"))
	appendStatusLine(&builder, "脚本", indexString(indexData, "scriptName"))
	appendStatusLine(&builder, "配置组进度", indexString(indexData, "progress"))
	appendStatusLine(&builder, "JS 进度", indexString(indexData, "jsProgress"))
	if expected := strings.TrimSpace(indexString(indexData, "ExpectedToEnd")); expected != "" {
		appendStatusLine(&builder, "时间估算", strings.ReplaceAll(expected, "\n", " "))
	}

	builder.WriteString("\n\n日志依据：")
	if strings.TrimSpace(recent.FileName) != "" {
		appendStatusLine(&builder, "日志文件", recent.FileName)
	}
	builder.WriteString(fmt.Sprintf("\n- 最近 %d 条日志：实际读取 %d 条", bgiRuntimeLogLineLimit, len(recent.Lines)))

	if len(analysis.Signals) == 0 {
		builder.WriteString("\n- 初步判断：最近日志里没有看到明显的错误、卡死、死亡或超时关键词。")
	} else {
		builder.WriteString("\n- 初步判断：最近日志里有这些需要注意的信号：")
		for _, signal := range analysis.Signals {
			builder.WriteString("\n  - ")
			builder.WriteString(signal)
		}
	}

	if analysis.RecentLine != "" {
		builder.WriteString("\n- 最近一条日志：")
		builder.WriteString(analysis.RecentLine)
	}

	return strings.TrimSpace(builder.String())
}

func buildBgiRuntimeStatusNarrative(indexData map[string]interface{}, recent bgiStatus.LatestLogLines, analysis bgiRuntimeLogAnalysis, running bool) string {
	group := indexString(indexData, "group")
	line := indexString(indexData, "line")
	scriptName := indexString(indexData, "scriptName")
	progress := indexString(indexData, "progress")
	jsProgress := indexString(indexData, "jsProgress")

	var builder strings.Builder
	builder.WriteString("我看了一下，")

	if running {
		builder.WriteString("它现在正在跑")
		if strings.TrimSpace(group) != "" {
			builder.WriteString("「")
			builder.WriteString(group)
			builder.WriteString("」")
		} else {
			builder.WriteString("任务")
		}
		appendInlineDetail(&builder, "路线", line)
		appendInlineDetail(&builder, "脚本", scriptName)
		appendInlineDetail(&builder, "配置组进度", progress)
		builder.WriteString("。")
	} else if hasBgiRuntimeProgress(group, line, scriptName, progress, jsProgress) {
		builder.WriteString("首页显示 BGI 目前未运行")
		if strings.TrimSpace(group) != "" {
			builder.WriteString("，但进度还停留在")
			builder.WriteString(group)
		} else {
			builder.WriteString("，但首页还留着上一次任务进度")
		}
		appendInlineDetail(&builder, "路线", line)
		appendInlineDetail(&builder, "脚本", scriptName)
		if strings.TrimSpace(jsProgress) != "" {
			builder.WriteString("，JS 进度显示：")
			builder.WriteString(jsProgress)
		}
		builder.WriteString("。这更像是刚停下、暂停后状态还没刷新，或者日志已经不再继续推进。")
	} else {
		builder.WriteString("首页显示 BGI 目前未运行，也没有看到当前路线或脚本进度，应该是空闲、刚退出，或者还没开始任务。")
	}

	if len(analysis.Signals) == 0 {
		builder.WriteString(fmt.Sprintf("\n\n最近 %d 条日志里没看到明显报错、卡死、死亡或超时。", bgiRuntimeLogLineLimit))
		if running {
			builder.WriteString("整体看更像是在正常推进。")
		} else {
			builder.WriteString("如果你预期它还在跑，优先看 BGI 窗口是不是被暂停/停止，或者日志是否已经停止刷新。")
		}
	} else {
		builder.WriteString(fmt.Sprintf("\n\n最近 %d 条日志里看到异常信号，先重点看这些：", bgiRuntimeLogLineLimit))
		limit := minInt(len(analysis.Signals), 3)
		for _, signal := range analysis.Signals[:limit] {
			builder.WriteString("\n- ")
			builder.WriteString(signal)
		}
		builder.WriteString("\n这说明它不是单纯在安静跑图，可能刚经历了识别失败、卡死恢复或路线异常。")
	}

	if analysis.RecentLine != "" {
		builder.WriteString("\n\n最后一条日志停在：")
		builder.WriteString(analysis.RecentLine)
	}
	if strings.TrimSpace(recent.FileName) != "" {
		builder.WriteString("\n日志文件：")
		builder.WriteString(recent.FileName)
	}

	return strings.TrimSpace(builder.String())
}

func analyzeBgiRecentLogLines(lines []string) bgiRuntimeLogAnalysis {
	result := bgiRuntimeLogAnalysis{
		Signals: make([]string, 0, 5),
	}

	seen := make(map[string]struct{})
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		result.RecentLine = shrinkMemoryText(line, 220)

		if !isNotableBgiLogLine(line) {
			continue
		}
		signal := shrinkMemoryText(line, 220)
		if _, ok := seen[signal]; ok {
			continue
		}
		seen[signal] = struct{}{}
		result.Signals = append(result.Signals, signal)
		if len(result.Signals) >= 5 {
			break
		}
	}

	return result
}

func isNotableBgiLogLine(line string) bool {
	lower := strings.ToLower(line)
	for _, keyword := range []string{
		"[err]",
		"[wrn]",
		"error",
		"warn",
		"错误",
		"失败",
		"异常",
		"出错",
		"未识别",
		"超时",
		"卡死",
		"卡住",
		"重试",
		"复苏界面",
		"被击败",
		"死亡",
	} {
		if strings.Contains(lower, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func hasBgiRuntimeProgress(values ...string) bool {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && value != "无" && value != "[]" {
			return true
		}
	}
	return false
}

func appendInlineDetail(builder *strings.Builder, label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	builder.WriteString("，")
	builder.WriteString(label)
	builder.WriteString("：")
	builder.WriteString(value)
}

func appendStatusLine(builder *strings.Builder, label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = "无"
	}
	builder.WriteString("\n- ")
	builder.WriteString(label)
	builder.WriteString("：")
	builder.WriteString(value)
}

func indexString(data map[string]interface{}, key string) string {
	if data == nil {
		return ""
	}
	value, ok := data[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	default:
		return fmt.Sprint(typed)
	}
}

func indexBool(data map[string]interface{}, key string) bool {
	if data == nil {
		return false
	}
	value, ok := data[key].(bool)
	return ok && value
}
