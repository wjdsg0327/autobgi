package characterDevelopment

import (
	"auto-bgi/genshin/combatstrategy" // 旧生成接口复用括号感知的动作兼容处理。
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// 默认战斗策略相关常量集中放在这里，供内置数据缺省和在线数据兜底使用。
var (
	// defaultCharacterAutoFight 是没有专属战斗脚本时使用的最小动作序列。
	defaultCharacterAutoFight = [][]string{{"e", "q"}}
)

// DefaultAutoFightCharacterOption 是前端选择角色时需要的轻量角色信息。
type DefaultAutoFightCharacterOption struct {
	Name          string `json:"name"`
	StrategyCount int    `json:"strategyCount"`
}

// DefaultAutoFightCandidate 是单条可选战斗策略候选。
type DefaultAutoFightCandidate struct {
	Index   int      `json:"index"`
	Actions []string `json:"actions"`
	Content string   `json:"content"`
}

// defaultAutoFight 返回默认战斗策略的深拷贝，避免调用方修改全局默认值。
func defaultAutoFight() [][]string {
	return cloneAutoFight(defaultCharacterAutoFight)
}

// DefaultAutoFightCharacterOptions 返回内置角色战斗策略选择列表，只读取 DefaultCharacterList。
func DefaultAutoFightCharacterOptions() []DefaultAutoFightCharacterOption {
	options := make([]DefaultAutoFightCharacterOption, 0, len(DefaultCharacterList))
	for _, character := range DefaultCharacterList {
		character = enrichCharacterData(character)
		options = append(options, DefaultAutoFightCharacterOption{
			Name:          character.Name,
			StrategyCount: len(character.AutoFight),
		})
	}
	return options
}

// FindDefaultAutoFightCharacter 只从 DefaultCharacterList 查找角色，避免混入在线缓存数据。
func FindDefaultAutoFightCharacter(name string) (CharacterData, error) {
	target := strings.TrimSpace(name)
	if target == "" {
		return CharacterData{}, fmt.Errorf("角色名称不能为空")
	}
	for _, character := range DefaultCharacterList {
		if strings.TrimSpace(character.Name) != target {
			continue
		}
		return enrichCharacterData(character), nil
	}
	return CharacterData{}, fmt.Errorf("DefaultCharacterList 中未找到角色: %s", target)
}

// DefaultAutoFightCandidates 返回某个内置角色的全部战斗策略候选。
func DefaultAutoFightCandidates(name string) ([]DefaultAutoFightCandidate, error) {
	character, err := FindDefaultAutoFightCharacter(name)
	if err != nil {
		return nil, err
	}

	candidates := make([]DefaultAutoFightCandidate, 0, len(character.AutoFight))
	for index, actions := range character.AutoFight {
		copiedActions := append([]string(nil), actions...)
		candidates = append(candidates, DefaultAutoFightCandidate{
			Index:   index,
			Actions: copiedActions,
			Content: FormatDefaultAutoFightStrategyLine(character.Name, copiedActions),
		})
	}
	return candidates, nil
}

// FormatDefaultAutoFightStrategyLine 将动作切片转换为 BetterGI 战斗策略 txt 的单行格式。
func FormatDefaultAutoFightStrategyLine(characterName string, actions []string) string {
	name := strings.TrimSpace(characterName)
	actionParts := make([]string, 0, len(actions))
	for _, action := range actions {
		action = strings.TrimSpace(action)
		if action == "" {
			continue
		}
		actionParts = append(actionParts, action)
	}
	if len(actionParts) == 0 {
		return name
	}
	return name + " " + strings.Join(actionParts, ",")
}

// NormalizeDefaultAutoFightStrategyContent 将已知角色行中的空白动作分隔规范为 BetterGI 逗号分隔。
// 注释、空行和未知格式行会保留原样，避免破坏用户手写内容。
func NormalizeDefaultAutoFightStrategyContent(rawContent string) string {
	normalizedNewlines := strings.ReplaceAll(rawContent, "\r\n", "\n")
	normalizedNewlines = strings.ReplaceAll(normalizedNewlines, "\r", "\n")
	lines := strings.Split(normalizedNewlines, "\n")
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			result = append(result, trimmed)
			continue
		}
		if normalizedLine, ok := NormalizeDefaultAutoFightStrategyLine(trimmed); ok {
			result = append(result, normalizedLine)
			continue
		}
		result = append(result, trimmed)
	}
	return strings.TrimSpace(strings.Join(result, "\n"))
}

// NormalizeDefaultAutoFightStrategyLine 规范单行 BetterGI 战斗策略。
func NormalizeDefaultAutoFightStrategyLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	for _, name := range defaultAutoFightCharacterNamesByLength() {
		if !strings.HasPrefix(trimmed, name) {
			continue
		}
		rest := strings.TrimPrefix(trimmed, name)
		if rest == "" {
			return name, true
		}
		runes := []rune(rest)
		if len(runes) == 0 || !unicode.IsSpace(runes[0]) {
			continue
		}
		actionText := strings.TrimSpace(rest)
		comment := ""
		if commentIndex := strings.Index(actionText, "//"); commentIndex >= 0 {
			comment = strings.TrimSpace(actionText[commentIndex:])
			actionText = strings.TrimSpace(actionText[:commentIndex])
		}
		if actionText == "" {
			if comment != "" {
				return name + " " + comment, true
			}
			return name, true
		}
		normalized := name + " " + combatstrategy.NormalizeLegacyActions(actionText)
		if comment != "" {
			normalized += " " + comment
		}
		return normalized, true
	}
	return trimmed, false
}

func defaultAutoFightCharacterNamesByLength() []string {
	names := make([]string, 0, len(DefaultCharacterList))
	for _, character := range DefaultCharacterList {
		name := strings.TrimSpace(character.Name)
		if name != "" {
			names = append(names, name)
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		return len([]rune(names[i])) > len([]rune(names[j]))
	})
	return names
}

// cloneAutoFight 深拷贝二维战斗策略切片，防止共享底层数组造成数据串改。
func cloneAutoFight(source [][]string) [][]string {
	if len(source) == 0 {
		return nil
	}
	result := make([][]string, len(source))
	for i, candidate := range source {
		// 每套候选动作也单独复制，保证外层和内层切片都不会共享。
		result[i] = append([]string(nil), candidate...)
	}
	return result
}
