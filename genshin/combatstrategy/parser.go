package combatstrategy

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Diagnostic 使用 UTF-16 偏移与浏览器编辑器对齐，同时提供一基行列号。
type Diagnostic struct {
	Severity string `json:"severity"`
	Message  string `json:"message"`
	From     int    `json:"from"`
	To       int    `json:"to"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
}

// span 记录原文区间，拆分时不破坏参数中的逗号和空格。
type span struct {
	text  string
	start int
}

var commandPattern = regexp.MustCompile(`^([\p{L}]+)(?:\(([^()]*)\))?$`)
var keyPattern = regexp.MustCompile(`^(?:VK_)?[A-Za-z0-9_]+$`)
var roundPattern = regexp.MustCompile(`^\d+(?:\s*-\s*\d+)?$`)
var numberPattern = regexp.MustCompile(`(?i)^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$`)

// splitTop 仅在括号外拆分语句、动作段或指令。
func splitTop(value string, separator rune) []span {
	result := []span{}
	start, depth := 0, 0
	for index, char := range value {
		if char == '(' || char == '（' {
			depth++
		}
		if char == ')' || char == '）' {
			depth--
		}
		if (char == separator || separator == ',' && char == '，') && depth <= 0 {
			result = append(result, span{value[start:index], start})
			start = index + utf8.RuneLen(char)
		}
	}
	return append(result, span{value[start:], start})
}

// Validate 按独立 TXT 文件规则检查正文；不把未知角色静默改成其他角色。
func Validate(content string, characters []Character) []Diagnostic {
	diagnostics := []Diagnostic{}
	add := func(severity, message string, start, end int) {
		start = max(0, min(start, len(content)))
		end = max(start, min(end, len(content)))
		prefix := content[:start]
		lineStart := strings.LastIndexAny(prefix, "\r\n") + 1
		diagnostics = append(diagnostics, Diagnostic{severity, message, len(utf16.Encode([]rune(prefix))), len(utf16.Encode([]rune(content[:end]))), strings.Count(strings.ReplaceAll(prefix, "\r\n", "\n"), "\n") + 1, len(utf16.Encode([]rune(prefix[lineStart:]))) + 1})
	}
	if len(content) > MaxBytes || !utf8.ValidString(content) {
		add("error", "正文必须为 UTF-8，且不能超过 128 KiB", 0, 0)
		return diagnostics
	}
	known := map[string]bool{}
	for _, character := range characters {
		known[character.Name] = true
		for _, alias := range character.Aliases {
			known[alias] = true
		}
	}
	methods := map[string]Action{}
	for _, action := range Actions() {
		methods[action.Method] = action
		for _, alias := range action.Aliases {
			methods[alias] = action
		}
	}
	// 按整份文档追踪显式按住输入；跨段释放属于合法写法。
	held := map[string]int{}
	active := 0
	offset := 0
	for _, raw := range strings.SplitAfter(content, "\n") {
		line := strings.TrimRight(raw, "\r\n")
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") {
			offset += len(raw)
			continue
		}
		if comment := strings.Index(line, "//"); comment >= 0 {
			add("error", "请把行尾注释移到独立的 // 注释行，BetterGI 不统一支持行尾注释", offset+comment, offset+len(line))
			line = line[:comment]
		}
		for _, statement := range splitTop(line, ';') {
			text := strings.TrimSpace(statement.text)
			if text == "" {
				continue
			}
			start := offset + statement.start + strings.Index(statement.text, text)
			separator := strings.IndexByte(text, ' ')
			if separator <= 0 {
				add("error", "请使用「角色名 空格 动作」格式", start, start+len(text))
				continue
			}
			name := text[:separator]
			if len(known) > 0 && !known[name] {
				add("warning", "角色目录中未找到「"+name+"」，请核对 BetterGI 支持的官方名称或别名", start, start+len(name))
			}
			actions := text[separator+1:]
			if strings.TrimSpace(actions) == "" {
				add("error", "角色后至少需要一个动作", start, start+len(text))
				continue
			}
			for _, segment := range splitTop(actions, '|') {
				segmentStart := start + separator + 1 + segment.start
				if strings.TrimSpace(segment.text) == "" {
					add("error", "动作段不能为空", segmentStart, segmentStart)
					continue
				}
				commands := splitTop(segment.text, ',')
				for index, token := range commands {
					command := strings.TrimSpace(token.text)
					pos := segmentStart + token.start + len(token.text) - len(strings.TrimLeft(token.text, " \t"))
					// 宿主接受全角逗号和左括号；全角右括号给出修正提示。
					command = strings.ReplaceAll(command, "（", "(")
					command = strings.ReplaceAll(command, "，", ",")
					match := commandPattern.FindStringSubmatch(command)
					if match == nil {
						add("error", "无法解析动作，请检查括号、英文逗号及指令名称", pos, pos+len(strings.TrimSpace(token.text)))
						continue
					}
					args := []string{}
					if strings.Contains(command, "(") {
						for _, arg := range strings.Split(match[2], ",") {
							args = append(args, strings.TrimSpace(arg))
						}
					}
					if match[1] == "round" {
						if index != 0 {
							add("error", "round 必须位于动作段开头，请用 | 分隔新的轮次段", pos, pos+len(command))
						}
						if err := validateRounds(args); err != "" {
							add("error", err, pos, pos+len(command))
						}
						if len(commands) == 1 {
							add("error", "round 后需要实际动作", pos, pos+len(command))
						}
						continue
					}
					action, ok := methods[match[1]]
					if !ok {
						add("error", "未知指令「"+match[1]+"」（指令区分大小写）", pos, pos+len(command))
						continue
					}
					active++
					if err := validateArguments(action, args); err != "" {
						add("error", action.Label+"："+err, pos, pos+len(command))
						continue
					}
					if action.Method == "attack" && len(args) == 1 {
						if seconds, _ := strconv.ParseFloat(args[0], 64); seconds > 5 {
							add("warning", "连续普攻超过 5 秒，可考虑分段插入 check 检查战斗结束", pos, pos+len(command))
						}
					}
					if action.Method == "keydown" || action.Method == "mousedown" {
						key := "left"
						if len(args) > 0 {
							key = args[0]
						}
						held[inputKey(action.Method, key)] = pos
					}
					if action.Method == "keyup" || action.Method == "mouseup" {
						key := "left"
						if len(args) > 0 {
							key = args[0]
						}
						delete(held, inputKey(action.Method, key))
					}
				}
			}
		}
		offset += len(raw)
	}
	if active == 0 {
		add("error", "策略至少需要一个可执行动作", 0, 0)
	}
	for key, pos := range held {
		add("warning", "显式按住的输入尚未释放："+key, pos, pos)
	}
	return diagnostics
}

// inputKey 归一键名和 VK_ 前缀，以配对按住及释放指令。
func inputKey(method, key string) string {
	prefix := "键盘 "
	if strings.HasPrefix(method, "mouse") {
		prefix = "鼠标 "
	}
	return prefix + strings.TrimPrefix(strings.ToUpper(key), "VK_")
}

// validateRounds 只解析有限正整数轮次，范围保持为区间，不展开为大数组。
func validateRounds(args []string) string {
	if len(args) == 0 {
		return "round 需要轮次，如 round(1,3-5)"
	}
	for _, arg := range args {
		if !roundPattern.MatchString(arg) {
			return "轮次必须为正整数或递增范围，如 1,3-5"
		}
		parts := strings.Split(arg, "-")
		first, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 32)
		if err != nil || first <= 0 {
			return "轮次必须为 32 位正整数"
		}
		if len(parts) == 2 {
			last, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 32)
			if err != nil || last < first {
				return "轮次范围必须从小到大，且不超过 32 位整数"
			}
		}
	}
	return ""
}

// validateArguments 校验已支持指令的参数，不执行任何键鼠操作。
func validateArguments(action Action, args []string) string {
	if len(args) < action.Min || len(args) > action.Max {
		return fmt.Sprintf("需要 %d～%d 个参数", action.Min, action.Max)
	}
	for _, arg := range args {
		if arg == "" {
			return "参数不能为空；无参数指令无需填写括号"
		}
	}
	seconds := func(value string, positive bool) bool {
		n, e := strconv.ParseFloat(value, 64)
		return numberPattern.MatchString(value) && e == nil && !math.IsInf(n, 0) && !math.IsNaN(n) && n >= 0 && (!positive || n > 0) && n <= 2147483.647
	}
	switch action.Kind {
	case "skill":
		seen := map[string]bool{}
		for _, arg := range args {
			if (arg != "hold" && arg != "wait" && arg != "fast") || seen[arg] {
				return "仅支持不重复的 hold、wait、fast"
			}
			seen[arg] = true
		}
		if seen["wait"] && seen["fast"] {
			return "wait 和 fast 不能同时使用"
		}
	case "seconds", "positiveSeconds":
		if len(args) > 0 && !seconds(args[0], action.Kind == "positiveSeconds") {
			return "时间必须为有效秒数，行走时间必须大于零"
		}
	case "walk":
		if !strings.Contains("|w|a|s|d|", "|"+args[0]+"|") || !seconds(args[1], true) {
			return "方向为 w/a/s/d，时间为大于零的秒数"
		}
	case "mouse":
		if len(args) > 0 && args[0] != "left" && args[0] != "right" && args[0] != "middle" {
			return "鼠标键为 left、right 或 middle"
		}
	case "integers":
		for _, arg := range args {
			if _, err := strconv.ParseInt(arg, 10, 32); err != nil {
				return "请输入 32 位有符号整数"
			}
		}
	case "key":
		if !keyPattern.MatchString(args[0]) {
			return "请输入虚拟按键名称，如 W、SPACE、VK_LSHIFT"
		}
		key := strings.TrimPrefix(strings.ToUpper(args[0]), "VK_")
		for _, known := range KeyNames() {
			if key == known {
				return ""
			}
		}
		return "未知虚拟按键，请使用 W、SPACE、VK_LSHIFT 等名称"
	}
	return ""
}

// HasErrors 供写入和连招校验使用，建议项不会阻止保存。
func HasErrors(items []Diagnostic) bool {
	for _, item := range items {
		if item.Severity == "error" {
			return true
		}
	}
	return false
}
