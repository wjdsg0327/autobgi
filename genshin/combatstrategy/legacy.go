package combatstrategy

import "strings"

// NormalizeLegacyActions 仅兼容历史的空格分隔动作，不拆开括号参数，不重排多角色或轮次语句。
func NormalizeLegacyActions(value string) string {
	if strings.ContainsAny(value, ";|") {
		return value
	}
	runes := []rune(value)
	var result strings.Builder
	depth := 0
	for index := 0; index < len(runes); index++ {
		char := runes[index]
		if char == '(' || char == '（' {
			depth++
		}
		if char == ')' || char == '）' {
			depth--
		}
		if depth == 0 && (char == ' ' || char == '\t') {
			end := index + 1
			for end < len(runes) && (runes[end] == ' ' || runes[end] == '\t') {
				end++
			}
			previous := rune(0)
			if index > 0 {
				previous = runes[index-1]
			}
			next := rune(0)
			if end < len(runes) {
				next = runes[end]
			}
			if previous != 0 && next != 0 && !strings.ContainsRune(",，", previous) && !strings.ContainsRune(",，(（", next) {
				result.WriteByte(',')
			} else {
				result.WriteString(string(runes[index:end]))
			}
			index = end - 1
			continue
		}
		result.WriteRune(char)
	}
	return result.String()
}
