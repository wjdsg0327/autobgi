package AutoFightStrategyService

import (
	"auto-bgi/combatStrategy"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	// 动作名称允许为空，但填写后必须能作为 BetterGI 条件标识符使用。
	jsonStrategyActionNamePattern = regexp.MustCompile(`^[\p{L}][\p{L}\p{N}-]*$`)
	// 单条动作指令的基础语法。
	jsonStrategyCommandPattern = regexp.MustCompile(`^([A-Za-z]+)(?:\(([^()]*)\))?$`)
	// BetterGI 当前支持的战斗动作名称。
	jsonStrategyCommandNames = map[string]struct{}{
		"skill": {}, "e": {}, "burst": {}, "q": {}, "attack": {}, "charge": {},
		"wait": {}, "after": {}, "ready": {}, "dash": {}, "jump": {}, "j": {},
		"walk": {}, "w": {}, "a": {}, "s": {}, "d": {}, "check": {},
		"mousedown": {}, "mouseup": {}, "click": {}, "moveby": {}, "scroll": {},
		"verticalscroll": {}, "keydown": {}, "keyup": {}, "keypress": {},
	}
)

// validateJSONStrategyContent 在写入文件前执行服务端语义校验。
func validateJSONStrategyContent(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("JSON 战斗策略格式错误: %w", err)
	}
	infoRaw, exists := findJSONField(fields, "Info")
	if !exists || string(infoRaw) == "null" {
		return fmt.Errorf("JSON 战斗策略缺少 Info 节点")
	}
	var infoFields map[string]json.RawMessage
	if err := json.Unmarshal(infoRaw, &infoFields); err != nil {
		return fmt.Errorf("JSON 战斗策略的 Info 节点必须是对象")
	}
	if preActionsRaw, exists := findJSONField(infoFields, "PreActions"); exists {
		var preActions []string
		if err := json.Unmarshal(preActionsRaw, &preActions); err != nil {
			return fmt.Errorf("JSON 战斗策略的 PreActions 必须是字符串数组")
		}
		for index, preAction := range preActions {
			if err := validateJSONPreAction(preAction); err != nil {
				return fmt.Errorf("第 %d 条 PreActions 无效: %w", index+1, err)
			}
		}
	}
	actionsRaw, exists := findJSONField(fields, "Actions")
	if !exists {
		return fmt.Errorf("JSON 战斗策略缺少 Actions 节点")
	}
	var actions []json.RawMessage
	if err := json.Unmarshal(actionsRaw, &actions); err != nil || len(actions) == 0 {
		return fmt.Errorf("JSON 战斗策略的 Actions 节点必须是非空数组")
	}
	// 收集全部声明名称后校验引用，允许引用后面的动作但拒绝拼错名称。
	actionNames := make(map[string]struct{}, len(actions))
	for _, raw := range actions {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
			return fmt.Errorf("动作必须是对象")
		}
		if name := jsonStringField(fields, "Name"); name != "" {
			actionNames[strings.ToLower(name)] = struct{}{}
		}
		if rawIndex, exists := findJSONField(fields, "Index"); exists {
			var actionIndex int32
			if string(rawIndex) == "null" || json.Unmarshal(rawIndex, &actionIndex) != nil {
				return fmt.Errorf("动作的 Index 必须是 %d 至 %d 范围内的 32 位有符号整数", math.MinInt32, math.MaxInt32)
			}
			actionNames[strconv.FormatInt(int64(actionIndex), 10)] = struct{}{}
		}
	}
	// 只提取安全检查所需字段，避免给原本允许的状态节点增加无关结构约束。
	safetyDocument := &combatStrategy.JSONDocument{}
	for index, action := range actions {
		if err := validateJSONAction(action, index, actionNames); err != nil {
			return err
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(action, &fields)
		safetyDocument.Actions = append(safetyDocument.Actions, combatStrategy.JSONAction{Name: jsonStringField(fields, "Name"), Action: jsonStringField(fields, "Action")})
	}
	if issues := combatStrategy.ValidateActionInputSafety(safetyDocument); len(issues) > 0 {
		return fmt.Errorf("输入安全检查失败：%s", strings.Join(issues, "；"))
	}
	return nil
}

// validateJSONAction 校验动作字段，允许官方状态节点使用空 Name 或空 Action。
func validateJSONAction(raw json.RawMessage, index int, actionNames map[string]struct{}) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("动作 %d 必须是对象", index+1)
	}
	if rawIndex, exists := findJSONField(fields, "Index"); exists {
		var actionIndex int32
		if string(rawIndex) == "null" || json.Unmarshal(rawIndex, &actionIndex) != nil {
			return fmt.Errorf("动作 %d 的 Index 必须是 32 位有符号整数", index+1)
		}
	}
	name := jsonStringField(fields, "Name")
	if name != "" && !jsonStrategyActionNamePattern.MatchString(name) {
		return fmt.Errorf("动作 %d 的 Name 无效: %s", index+1, name)
	}
	if actionRaw, exists := findJSONField(fields, "Action"); exists {
		var action string
		if err := json.Unmarshal(actionRaw, &action); err != nil {
			return fmt.Errorf("动作 %d 的 Action 必须是字符串", index+1)
		}
		if err := validateJSONCommandString(action, true); err != nil {
			return fmt.Errorf("动作 %d 的 Action 无效: %w", index+1, err)
		}
	}
	if conditionRaw, exists := findJSONField(fields, "Condition"); exists && string(conditionRaw) != "null" {
		var conditionFields map[string]json.RawMessage
		if err := json.Unmarshal(conditionRaw, &conditionFields); err != nil {
			return fmt.Errorf("动作 %d 的 Condition 必须是对象", index+1)
		}
		if expressionRaw, exists := findJSONField(conditionFields, "Expression"); exists {
			var expression string
			if err := json.Unmarshal(expressionRaw, &expression); err != nil {
				return fmt.Errorf("动作 %d 的 Condition.Expression 必须是字符串", index+1)
			}
			if err := combatStrategy.ValidateCondition(expression, actionNames); err != nil {
				return fmt.Errorf("动作 %d 的 Condition 无效: %w", index+1, err)
			}
		}
	}
	if prioritiesRaw, exists := findJSONField(fields, "MorePriorities"); exists {
		var priorities []json.RawMessage
		if err := json.Unmarshal(prioritiesRaw, &priorities); err != nil {
			return fmt.Errorf("动作 %d 的 MorePriorities 必须是数组", index+1)
		}
		if len(priorities) > 20 {
			return fmt.Errorf("动作 %d 的 MorePriorities 不能超过 20 条", index+1)
		}
		for priorityIndex, rawPriority := range priorities {
			var priorityFields map[string]json.RawMessage
			if err := json.Unmarshal(rawPriority, &priorityFields); err != nil {
				return fmt.Errorf("动作 %d 的第 %d 条 MorePriorities 必须是对象", index+1, priorityIndex+1)
			}
			if priorityRaw, exists := findJSONField(priorityFields, "Priority"); exists {
				var priority int32
				if string(priorityRaw) == "null" || json.Unmarshal(priorityRaw, &priority) != nil {
					return fmt.Errorf("动作 %d 的第 %d 条 MorePriorities.Priority 必须是 32 位有符号整数", index+1, priorityIndex+1)
				}
			}
			if err := combatStrategy.ValidateCondition(jsonStringField(priorityFields, "Expression"), actionNames); err != nil {
				return fmt.Errorf("动作 %d 的第 %d 条 MorePriorities 无效: %w", index+1, priorityIndex+1, err)
			}
		}
	}
	return nil
}

// validateJSONPreAction 去除可选角色前缀后复用指令校验。
func validateJSONPreAction(value string) error {
	text := strings.TrimSpace(value)
	if text == "" {
		return fmt.Errorf("内容不能为空")
	}
	commandText := text
	if space := strings.IndexAny(text, " \t\r\n"); space > 0 {
		commandText = strings.TrimSpace(text[space:])
	}
	return validateJSONCommandString(commandText, false)
}

// validateJSONCommandString 校验逗号分隔指令，允许空 Action 状态节点。
func validateJSONCommandString(value string, allowEmpty bool) error {
	text := strings.TrimSpace(value)
	if text == "" {
		if allowEmpty {
			return nil
		}
		return fmt.Errorf("指令不能为空")
	}
	commands, err := splitJSONCommands(text)
	if err != nil {
		return err
	}
	for _, command := range commands {
		match := jsonStrategyCommandPattern.FindStringSubmatch(command)
		if match == nil {
			return fmt.Errorf("无法解析指令 %q", command)
		}
		name := strings.ToLower(match[1])
		if _, exists := jsonStrategyCommandNames[name]; !exists {
			return fmt.Errorf("不支持的指令 %q", command)
		}
		if strings.Contains(command, "(") && strings.TrimSpace(match[2]) == "" {
			return fmt.Errorf("指令 %q 不能使用空括号调用，请填写参数或使用该指令允许的裸名称", command)
		}
		if err := validateJSONCommandArguments(name, match[2]); err != nil {
			return fmt.Errorf("指令 %q: %w", command, err)
		}
	}
	return nil
}

// splitJSONCommands 只在括号外拆分逗号，避免参数中的括号破坏指令边界。
func splitJSONCommands(value string) ([]string, error) {
	var commands []string
	var current strings.Builder
	depth := 0
	for _, char := range value {
		switch char {
		case '(':
			depth++
			if depth > 1 {
				return nil, fmt.Errorf("不支持嵌套括号")
			}
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("括号不匹配")
			}
		case ',':
			if depth == 0 {
				item := strings.TrimSpace(current.String())
				if item == "" {
					return nil, fmt.Errorf("指令之间不能出现空项")
				}
				commands = append(commands, item)
				current.Reset()
				continue
			}
		}
		current.WriteRune(char)
	}
	if depth != 0 {
		return nil, fmt.Errorf("括号不匹配")
	}
	item := strings.TrimSpace(current.String())
	if item == "" {
		return nil, fmt.Errorf("指令末尾不能使用逗号")
	}
	return append(commands, item), nil
}

// validateJSONCommandArguments 校验常用指令参数，保持与前端基础校验一致。
func validateJSONCommandArguments(name, rawArgs string) error {
	if strings.TrimSpace(rawArgs) == "" {
		switch name {
		case "wait", "after", "keydown", "keyup", "keypress", "mousedown", "mouseup", "moveby", "scroll", "verticalscroll":
			return fmt.Errorf("必须填写非空参数，不能使用裸指令或空括号")
		}
		return nil
	}
	args := strings.Split(rawArgs, ",")
	for index := range args {
		args[index] = strings.TrimSpace(args[index])
		if args[index] == "" {
			return fmt.Errorf("参数不能为空")
		}
	}
	switch name {
	case "skill", "e":
		if len(args) > 2 {
			return fmt.Errorf("最多只能填写两个参数")
		}
		seen := map[string]bool{}
		for _, arg := range args {
			if arg != "hold" && arg != "wait" && arg != "fast" {
				return fmt.Errorf("不支持参数 %q", arg)
			}
			if seen[arg] {
				return fmt.Errorf("参数 %q 不能重复", arg)
			}
			seen[arg] = true
		}
		if seen["fast"] && seen["wait"] {
			return fmt.Errorf("fast 与 wait 不能同时使用")
		}
	case "q", "burst", "ready", "check", "jump", "j":
		return fmt.Errorf("不能填写参数")
	case "wait", "after":
		if len(args) != 1 {
			return fmt.Errorf("必须填写一个等待秒数")
		}
		return validateJSONSeconds(args[0], true)
	case "attack", "charge", "dash":
		if len(args) > 1 {
			return fmt.Errorf("最多只能填写一个持续时间")
		}
		if len(args) == 1 {
			return validateJSONSeconds(args[0], true)
		}
	case "w", "a", "s", "d":
		if len(args) != 1 {
			return fmt.Errorf("必须填写一个持续秒数")
		}
		return validateJSONSeconds(args[0], false)
	case "walk":
		if len(args) != 2 || (args[0] != "w" && args[0] != "a" && args[0] != "s" && args[0] != "d") {
			return fmt.Errorf("必须填写方向和持续秒数")
		}
		return validateJSONSeconds(args[1], false)
	case "mousedown", "mouseup", "click":
		if len(args) > 1 || (len(args) == 1 && args[0] != "left" && args[0] != "right" && args[0] != "middle") {
			return fmt.Errorf("鼠标按键只能是 left、right、middle")
		}
	case "moveby":
		if len(args) != 2 {
			return fmt.Errorf("必须填写 x、y 两个整数")
		}
		for _, arg := range args {
			if _, err := strconv.ParseInt(arg, 10, 32); err != nil {
				return fmt.Errorf("坐标必须是 32 位整数")
			}
		}
	case "scroll", "verticalscroll":
		if len(args) != 1 {
			return fmt.Errorf("必须填写一个滚动格数")
		}
		if _, err := strconv.ParseInt(args[0], 10, 32); err != nil {
			return fmt.Errorf("滚动格数必须是 32 位整数")
		}
	case "keydown", "keyup", "keypress":
		if len(args) != 1 || !regexp.MustCompile(`^[A-Za-z0-9_]+$`).MatchString(args[0]) {
			return fmt.Errorf("按键名只能包含英文字母、数字和下划线")
		}
	}
	return nil
}

// validateJSONSeconds 校验动作时长的数值范围。
func validateJSONSeconds(value string, allowZero bool) error {
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || (!allowZero && seconds == 0) {
		return fmt.Errorf("持续时间必须是合法秒数")
	}
	return nil
}

// jsonStringField 读取大小写不敏感的 JSON 字符串字段。
func jsonStringField(fields map[string]json.RawMessage, name string) string {
	raw, exists := findJSONField(fields, name)
	if !exists {
		return ""
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return strings.TrimSpace(value)
}
