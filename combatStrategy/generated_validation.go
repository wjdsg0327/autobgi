package combatStrategy

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// priorityBranch 对应 BetterGI 展开后的独立调度路径。
type priorityBranch struct {
	action, branch, priority int
	expression               string
}
type BlockedAction struct{ Action, Blocker int }

// sortedPriorityBranches 在相同优先级时保留动作声明及分支声明次序。
func sortedPriorityBranches(strategy *JSONDocument) []priorityBranch {
	branches := []priorityBranch{}
	for index, action := range strategy.Actions {
		branches = append(branches, priorityBranch{index, -1, action.Index, action.Condition.Expression})
		for branch, item := range action.MorePriorities {
			branches = append(branches, priorityBranch{index, branch, item.Priority, item.Expression})
		}
	}
	sort.SliceStable(branches, func(i, j int) bool { return branches[i].priority < branches[j].priority })
	return branches
}

// FindBlockedActions 只报告全部可达路径均被恒真分支挡住的动作，不误报有提前调度路径的技能。
func FindBlockedActions(strategy *JSONDocument) []BlockedAction {
	blocked := []BlockedAction{}
	seen := map[int]bool{}
	blocker := -1
	for _, branch := range sortedPriorityBranches(strategy) {
		value, known := ConditionConstant(branch.expression)
		if known && !value {
			continue
		}
		if !seen[branch.action] {
			seen[branch.action] = true
			if blocker >= 0 {
				blocked = append(blocked, BlockedAction{branch.action, blocker})
			}
		}
		if blocker < 0 && known && value {
			blocker = branch.action
		}
	}
	return blocked
}

// legacyLastExecComparison 只匹配旧提示词产生的“last-exec = 已声明目标”形式。
var legacyLastExecComparison = regexp.MustCompile(`(?i)\blast-exec\s*=\s*([\p{L}][\p{L}\p{N}-]*|-?\d+)`)

// bareBattleTimePattern 匹配无参调用的 battle-time() 或未带括号的裸 battle-time，避免误伤 battle-time(5) 或带前缀/后缀的标识符。
var bareBattleTimePattern = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}_-])battle-time(\s*\(\s*\))?($|[^\p{L}\p{N}_(-])`)

// normalizeBareBattleTime 将无参 battle-time() / battle-time 替换为 BetterGI 的无参秒数函数 t。
func normalizeBareBattleTime(expression string) (string, bool) {
	changed := false
	current := expression
	for {
		replaced := bareBattleTimePattern.ReplaceAllStringFunc(current, func(match string) string {
			sub := bareBattleTimePattern.FindStringSubmatch(match)
			if len(sub) != 4 {
				return match
			}
			changed = true
			return sub[1] + "t" + sub[3]
		})
		if replaced == current {
			break
		}
		current = replaced
	}
	return current, changed
}

// RepairGeneratedStrategy 仅修复 AI 候选的已知生成错误，导入文件和手动保存不隐式改写。
func RepairGeneratedStrategy(strategy *JSONDocument) ([]string, error) {
	if strategy == nil || len(strategy.Actions) == 0 {
		return nil, fmt.Errorf("AI 策略不能为空")
	}
	names := map[string]int{}
	for index, action := range strategy.Actions {
		names[strings.ToLower(action.Name)] = index
		names[strconv.Itoa(action.Index)] = index
	}
	warnings := []string{}
	for index := range strategy.Actions {
		action := &strategy.Actions[index]
		expressions := []*string{&action.Condition.Expression}
		for branch := range action.MorePriorities {
			expressions = append(expressions, &action.MorePriorities[branch].Expression)
		}
		for _, expression := range expressions {
			if fixed, changed := normalizeBareBattleTime(*expression); changed {
				*expression = fixed
				warnings = append(warnings, fmt.Sprintf("已将「%s」中的无参 battle-time 自动修正为 t", action.Name))
			}
			matches := legacyLastExecComparison.FindAllStringSubmatchIndex(*expression, -1)
			// 从后向前替换保持偏移；未知目标和复杂比较保留原式交给严格校验。
			for matchIndex := len(matches) - 1; matchIndex >= 0; matchIndex-- {
				match := matches[matchIndex]
				suffix := strings.TrimSpace((*expression)[match[1]:])
				if suffix != "" && !strings.HasPrefix(suffix, "&&") && !strings.HasPrefix(suffix, "||") && !strings.HasPrefix(suffix, ")") {
					continue
				}
				target := (*expression)[match[2]:match[3]]
				targetIndex, ok := names[strings.ToLower(target)]
				if !ok || targetIndex == index {
					continue
				}
				replacement := fmt.Sprintf("(count(%s) > 0 && (count() = 0 || since(%s) < since()))", target, target)
				*expression = (*expression)[:match[0]] + replacement + (*expression)[match[1]:]
				warnings = append(warnings, fmt.Sprintf("已将「%s」的旧式动作衔接条件改为目标动作执行后仅衔接一次", action.Name))
			}
		}
	}
	// 只后移明确的攻击兜底，保留动作 Index，避免改变数字形式的历史引用。
	tail := 0
	for _, branch := range sortedPriorityBranches(strategy) {
		if branch.priority > tail {
			tail = branch.priority
		}
	}
	adjusted := map[int]bool{}
	for _, item := range FindBlockedActions(strategy) {
		candidate := item.Blocker
		if !isPureAttackFallback(strategy.Actions[candidate].Action) && isPureAttackFallback(strategy.Actions[item.Action].Action) {
			candidate = item.Action
		}
		action := &strategy.Actions[candidate]
		if adjusted[candidate] || !isPureAttackFallback(action.Action) {
			continue
		}
		if tail > 2147483637 {
			return nil, fmt.Errorf("无法调整攻击兜底：优先级超过 32 位整数范围")
		}
		tail += 10
		adjusted[candidate] = true
		value, known := ConditionConstant(action.Condition.Expression)
		if value && known {
			action.Condition.Expression = "false"
			action.MorePriorities = append(action.MorePriorities, JSONMorePriority{Expression: "true", Priority: tail})
		}
		for branch := range action.MorePriorities {
			value, known := ConditionConstant(action.MorePriorities[branch].Expression)
			if value && known {
				action.MorePriorities[branch].Priority = tail
			}
		}
		warnings = append(warnings, fmt.Sprintf("已将「%s」的无条件攻击兜底移至技能分支之后", action.Name))
	}
	return warnings, nil
}

// isPureAttackFallback 避免把技能、特殊键鼠或轮次标记当作普通攻击兜底调整。
func isPureAttackFallback(command string) bool {
	found := false
	for _, part := range strings.Split(command, ",") {
		name := strings.TrimSpace(strings.SplitN(part, "(", 2)[0])
		switch name {
		case "attack", "charge":
			found = true
		case "wait", "after", "ready", "check", "dash", "jump", "j":
		default:
			return false
		}
	}
	return found
}

// ValidateGeneratedScheduling 拦截修复后仍完全不可调度的动作，触发模型的自动修复流程。
func ValidateGeneratedScheduling(strategy *JSONDocument) error {
	for _, item := range FindBlockedActions(strategy) {
		return fmt.Errorf("动作「%s」的所有可达分支都被「%s」的恒真分支遮蔽，请为阻塞动作增加触发门槛或将纯攻击兜底后移", strategy.Actions[item.Action].Name, strategy.Actions[item.Blocker].Name)
	}
	return nil
}
