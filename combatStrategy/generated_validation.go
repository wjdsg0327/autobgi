package combatStrategy

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// priorityBranch 对应 BetterGI 展开后的独立调度路径。
type priorityBranch struct {
	action, branch, priority int
	expression               string
}

// BlockedAction 标记全部可达分支被恒真分支遮蔽的动作。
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
		// 当前动作的全部别名均排除，旧式衔接不能被错误修复成依赖自身。
		actionNames := map[string]struct{}{}
		for name, target := range names {
			if target != index && name != "" {
				actionNames[name] = struct{}{}
			}
		}
		expressions := []*string{&action.Condition.Expression}
		for branch := range action.MorePriorities {
			expressions = append(expressions, &action.MorePriorities[branch].Expression)
		}
		for _, expression := range expressions {
			fixed, notices, _ := NormalizeConditionExpression(*expression, action.Character, actionNames)
			*expression = fixed
			for _, notice := range notices {
				warnings = append(warnings, fmt.Sprintf("动作「%s」：%s", action.Name, notice))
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
	parts, err := splitActionInputCommands(command)
	if err != nil {
		return false
	}
	for _, part := range parts {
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
	if strategy == nil {
		return fmt.Errorf("策略不能为空")
	}
	if issues := ValidateActionInputSafety(strategy); len(issues) > 0 {
		return fmt.Errorf("输入安全检查失败：%s", strings.Join(issues, "；"))
	}
	for _, item := range FindBlockedActions(strategy) {
		return fmt.Errorf("动作「%s」的所有可达分支都被「%s」的恒真分支遮蔽，请为阻塞动作增加触发门槛或将纯攻击兜底后移", strategy.Actions[item.Action].Name, strategy.Actions[item.Blocker].Name)
	}
	return nil
}

// DiagnosticBranch 是按实际调度顺序展开的主条件或额外优先级分支，Branch=-1 表示主条件。
type DiagnosticBranch struct {
	Action             int    `json:"action"`
	Branch             int    `json:"branch"`
	Name               string `json:"name"`
	Character          string `json:"character"`
	Priority           int    `json:"priority"`
	Expression         string `json:"expression"`
	Classification     string `json:"classification"`
	Explanation        string `json:"explanation"`
	ConstantValue      *bool  `json:"constantValue,omitempty"`
	InitialValue       *bool  `json:"initialValue,omitempty"`
	ExcludedFromParty  bool   `json:"excludedFromParty"`
	BlockedBy          *int   `json:"blockedBy,omitempty"`
	PotentialBlockers  []int  `json:"potentialBlockers,omitempty"`
	PermanentlyBlocked bool   `json:"permanentlyBlocked"`
}

// SchedulingFinding 提供动作级问题及其关联动作，避免前端解析中文说明。
type SchedulingFinding struct {
	Code           string   `json:"code"`
	Severity       string   `json:"severity"`
	Action         int      `json:"action"`
	Character      string   `json:"character,omitempty"`
	RelatedActions []string `json:"relatedActions,omitempty"`
	Message        string   `json:"message"`
}

// SchedulingDiagnostic 汇总首轮分支状态、问题及每名角色首个可能可达动作；nil 表示无候选。
type SchedulingDiagnostic struct {
	Branches              []DiagnosticBranch           `json:"branches"`
	Findings              []SchedulingFinding          `json:"findings"`
	CharacterFirstActions map[string]*DiagnosticBranch `json:"characterFirstActions"`
	Warnings              []string                     `json:"warnings"`
}

// AnalyzeInitialScheduling 只做确定性静态诊断，不将未知 OCR 状态视为假或确定阻塞。
func AnalyzeInitialScheduling(strategy *JSONDocument, state DiagnosticInitialState) (*SchedulingDiagnostic, error) {
	if strategy == nil || len(strategy.Actions) == 0 {
		return nil, fmt.Errorf("策略不能为空")
	}
	result := &SchedulingDiagnostic{
		Branches: []DiagnosticBranch{}, Findings: []SchedulingFinding{},
		CharacterFirstActions: map[string]*DiagnosticBranch{},
		Warnings:              []string{"静态分析无法替代实时 OCR（e-ready/q-ready/low-hp/onfield）；BetterGI 在无分支命中时每轮约等待 200ms 空转重试。首个可达动作是首轮候选，不代表后续轮转一定可达。"},
	}
	names := map[string]struct{}{}
	byName := map[string][]int{}
	for index, action := range strategy.Actions {
		for _, name := range []string{action.Name, strconv.Itoa(action.Index)} {
			if name != "" {
				names[name] = struct{}{}
				key := strings.ToLower(name)
				byName[key] = append(byName[key], index)
			}
		}
	}
	party := append([]string{}, state.InParty...)
	if len(party) == 0 {
		for _, action := range strategy.Actions {
			if action.Character != "" {
				party = append(party, action.Character)
			}
		}
	}
	partyNames := map[string]string{}
	for _, character := range party {
		if character != "" {
			key := strings.ToLower(character)
			if _, exists := partyNames[key]; !exists {
				partyNames[key] = character
				result.CharacterFirstActions[character] = nil
			}
		}
	}
	// 默认队伍仅在调度入口补足，独立条件求值入口仍保留空队伍的未知语义。
	state.InParty = party
	branches := sortedPriorityBranches(strategy)
	asts := make([]*conditionNode, len(branches))
	constantBlocker, initialBlocker := -1, -1
	unknownBranches := []int{}
	for position, branch := range branches {
		action := strategy.Actions[branch.action]
		item := DiagnosticBranch{Action: branch.action, Branch: branch.branch, Name: action.Name, Character: action.Character, Priority: branch.priority, Expression: branch.expression}
		_, inParty := partyNames[strings.ToLower(action.Character)]
		item.ExcludedFromParty = action.Character != "" && !inParty
		diagnostics := ValidateConditionDetailed(branch.expression, names)
		ast, parseErr := parseCondition(branch.expression, names)
		asts[position] = ast
		if parseErr == nil && len(diagnostics) == 0 {
			if value, known := constantConditionNode(ast); known {
				truth := value > 0
				item.ConstantValue = &truth
			}
		}
		value, known, explanation := conditionInitialValue(branch.expression, names, state, action.Character, action.Name, strconv.Itoa(action.Index))
		item.Explanation = explanation
		if known {
			item.InitialValue = &value
		}
		switch {
		case item.ConstantValue != nil && *item.ConstantValue:
			item.Classification = "always_true"
		case item.ConstantValue != nil:
			item.Classification = "always_false"
		case known && value:
			item.Classification = "true_at_start"
		case known:
			item.Classification = "false_at_start"
		default:
			item.Classification = "unknown_runtime_state"
		}
		if len(diagnostics) > 0 {
			result.Findings = append(result.Findings, SchedulingFinding{Code: "INVALID_CONDITION", Severity: "error", Action: branch.action, Message: fmt.Sprintf("动作「%s」条件无效：%s", action.Name, diagnostics[0].Message)})
		}
		item.PermanentlyBlocked = !item.ExcludedFromParty && constantBlocker >= 0
		if item.ExcludedFromParty {
			item.Explanation += "；动作所属角色不在诊断队伍中，不参与遮蔽其他分支"
		} else if initialBlocker >= 0 && !(known && !value) {
			blocker := initialBlocker
			item.BlockedBy = &blocker
			item.Classification = "blocked_by_higher_priority"
			item.Explanation += fmt.Sprintf("；首轮被更高优先级动作「%s」的确定命中分支遮蔽", result.Branches[blocker].Name)
			result.Findings = append(result.Findings, SchedulingFinding{Code: "BLOCKED_BY_HIGHER_PRIORITY", Severity: "warning", Action: branch.action, RelatedActions: []string{result.Branches[blocker].Name}, Message: fmt.Sprintf("动作「%s」的优先级 %d 分支首轮被「%s」遮蔽", action.Name, branch.priority, result.Branches[blocker].Name)})
		} else if len(unknownBranches) > 0 && !(known && !value) {
			item.PotentialBlockers = append([]int{}, unknownBranches...)
			item.Explanation += "；前序分支依赖未知运行时状态，仅存在潜在遮蔽，不能判定为确定阻塞"
		}
		if item.Classification == "false_at_start" {
			result.Findings = append(result.Findings, SchedulingFinding{Code: "FALSE_AT_START", Severity: "warning", Action: branch.action, Message: fmt.Sprintf("动作「%s」的优先级 %d 分支首轮确定为假：%s", action.Name, branch.priority, explanation)})
		}
		result.Branches = append(result.Branches, item)
		if !item.ExcludedFromParty {
			if known && value && initialBlocker < 0 {
				initialBlocker = position
			}
			if item.ConstantValue != nil && *item.ConstantValue && constantBlocker < 0 {
				constantBlocker = position
			}
			if !known {
				unknownBranches = append(unknownBranches, position)
			}
		}
	}
	// 全部分支都展开后再取地址，避免切片扩容使首动作指针指向旧副本。
	neverExecutable := make([]bool, len(strategy.Actions))
	for index := range neverExecutable {
		neverExecutable[index] = true
	}
	for index := range result.Branches {
		branch := &result.Branches[index]
		if branch.Classification != "always_false" && !branch.PermanentlyBlocked {
			neverExecutable[branch.Action] = false
		}
		if branch.ExcludedFromParty || branch.Classification == "always_false" || branch.Classification == "false_at_start" || branch.Classification == "blocked_by_higher_priority" {
			continue
		}
		if character, exists := partyNames[strings.ToLower(branch.Character)]; exists && result.CharacterFirstActions[character] == nil {
			result.CharacterFirstActions[character] = branch
		}
	}
	for index, never := range neverExecutable {
		if never {
			result.Findings = append(result.Findings, SchedulingFinding{Code: "ACTION_NEVER_EXECUTABLE", Severity: "warning", Action: index, Message: fmt.Sprintf("动作「%s」的全部分支恒假或永久被更高优先级恒真分支遮蔽，无法执行", strategy.Actions[index].Name)})
		}
	}
	// 以稳定的角色顺序输出无首轮候选问题，不依赖 Go map 的迭代顺序。
	characters := make([]string, 0, len(result.CharacterFirstActions))
	for character := range result.CharacterFirstActions {
		characters = append(characters, character)
	}
	sort.Strings(characters)
	for _, character := range characters {
		if result.CharacterFirstActions[character] == nil {
			result.Findings = append(result.Findings, SchedulingFinding{Code: "CHARACTER_NO_EXECUTABLE_ACTION", Severity: "warning", Action: -1, Character: character, Message: fmt.Sprintf("角色「%s」首轮没有可执行动作：可能未声明动作、全部分支恒假、开场为假或被更高优先级分支遮蔽", character)})
		}
	}
	seenDependencies := map[string]bool{}
	for position, ast := range asts {
		source := branches[position].action
		walkConditionCalls(ast, func(node *conditionNode) {
			name := strings.ToLower(node.text)
			if name != "count" && name != "since" && name != "last-exec" {
				return
			}
			argument := 0
			if name == "last-exec" {
				argument = 2
			}
			targets := []int{source}
			if len(node.args) > argument {
				target, plain := conditionReference(node.args[argument])
				if !plain {
					return
				}
				targets = byName[strings.ToLower(target)]
			}
			for _, target := range targets {
				code, severity := "", "warning"
				if target == source {
					code, severity = "SELF_DEPENDENCY", "info"
				} else if neverExecutable[target] {
					code = "UNREACHABLE_DEPENDENCY"
				}
				key := fmt.Sprintf("%d/%d/%s", source, target, code)
				if code == "" || seenDependencies[key] {
					continue
				}
				seenDependencies[key] = true
				message := fmt.Sprintf("动作「%s」引用了恒假或永远被更高优先级恒真分支遮蔽的动作「%s」；需检查依赖方向，引用本身不代表条件必为假", strategy.Actions[source].Name, strategy.Actions[target].Name)
				if code == "SELF_DEPENDENCY" {
					message = fmt.Sprintf("动作「%s」包含自身历史引用；可用于自冷却，但 count() > 0 或 since() < N 等开场门槛可能无法启动，请结合首轮结果判断", strategy.Actions[source].Name)
				}
				result.Findings = append(result.Findings, SchedulingFinding{Code: code, Severity: severity, Action: source, RelatedActions: []string{strategy.Actions[target].Name}, Message: message})
			}
		})
	}
	return result, nil
}

// splitActionInputCommands 只在括号外按英文逗号拆分，避免误拆 moveby 等多参指令。
func splitActionInputCommands(value string) ([]string, error) {
	commands := []string{}
	depth, start := 0, 0
	for index, char := range value {
		switch char {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("指令括号不匹配")
			}
		case ',':
			if depth == 0 {
				commands = append(commands, strings.TrimSpace(value[start:index]))
				start = index + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("指令括号不匹配")
	}
	return append(commands, strings.TrimSpace(value[start:])), nil
}

// ValidateActionInputSafety 统一检查键鼠释放、check 中断点和禁止数字键模拟切人。
func ValidateActionInputSafety(strategy *JSONDocument) []string {
	issues := []string{}
	if strategy == nil {
		return issues
	}
	for index, action := range strategy.Actions {
		label := fmt.Sprintf("动作 %d「%s」", index+1, action.Name)
		commands, err := splitActionInputCommands(action.Action)
		if err != nil {
			issues = append(issues, label+"："+err.Error())
			continue
		}
		keys, buttons := map[string]bool{}, map[string]bool{}
		// 排序输出仍按下的输入，保证同一策略始终产生相同诊断顺序。
		pending := func() []string {
			items := []string{}
			for key := range keys {
				items = append(items, "键盘 "+key)
			}
			for button := range buttons {
				items = append(items, "鼠标 "+button)
			}
			sort.Strings(items)
			return items
		}
		for _, command := range commands {
			name, raw, called := strings.Cut(command, "(")
			name = strings.ToLower(strings.TrimSpace(name))
			argument := ""
			if called {
				argument = strings.ToUpper(strings.TrimSpace(strings.TrimSuffix(raw, ")")))
			}
			// 鼠标按下和释放未提供参数时统一按左键处理，保持两侧配对语义一致。
			if (name == "mousedown" || name == "mouseup") && argument == "" {
				argument = "LEFT"
			}
			if name == "keydown" || name == "keyup" || name == "keypress" {
				key := strings.TrimPrefix(argument, "VK_")
				if key == "1" || key == "2" || key == "3" || key == "4" {
					issues = append(issues, fmt.Sprintf("%s：禁止使用 %s(%s) 数字键模拟切人，应填写目标角色的 Character 字段", label, name, argument))
				}
			}
			switch name {
			case "keydown":
				if argument != "" {
					keys[argument] = true
				}
			case "keyup":
				delete(keys, argument)
			case "mousedown":
				if argument != "" {
					buttons[argument] = true
				}
			case "mouseup":
				delete(buttons, argument)
			case "check":
				if held := pending(); len(held) > 0 {
					issues = append(issues, label+"：check 之前必须释放当前所有按键/鼠标，尚未释放："+strings.Join(held, "、"))
				}
			}
		}
		if held := pending(); len(held) > 0 {
			issues = append(issues, label+"：存在未配对的 keydown/mousedown，必须后续使用对应 keyup/mouseup 释放："+strings.Join(held, "、"))
		}
	}
	return issues
}
