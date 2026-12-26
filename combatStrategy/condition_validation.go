package combatStrategy

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// conditionFunctions 是前后端共享语义的 BetterGI 函数集合，裸名称只允许零参数函数。
var conditionFunctions = map[string]bool{"last-exec": true, "q-ready": true, "e-ready": true, "e-cd": true, "low-hp": true, "battle-time": true, "in-party": true, "onfield": true, "t": true, "since": true, "count": true, "min": true, "max": true, "last-check": true}

// conditionNode 表示纯语法树，不读取角色面板、不运行游戏动作。
type conditionNode struct {
	kind        string
	text        string
	value       float64
	boolean     bool
	called      bool
	args        []*conditionNode
	left, right *conditionNode
}
type conditionToken struct{ kind, text string }
type conditionParser struct {
	tokens        []conditionToken
	cursor, depth int
}

// parseCondition 采用与 BetterGI 一致的运算符优先级，额外拒绝残留 token 和深度异常。
func parseCondition(expression string, names map[string]struct{}) (*conditionNode, error) {
	if len(expression) > 4000 {
		return nil, fmt.Errorf("条件表达式过长")
	}
	if strings.TrimSpace(expression) == "" {
		return &conditionNode{kind: "literal", value: 1, boolean: true}, nil
	}
	known := map[string]bool{}
	for name := range conditionFunctions {
		known[name] = true
	}
	for name := range names {
		known[strings.ToLower(name)] = true
	}
	source := []rune(expression)
	tokens := []conditionToken{}
	for i := 0; i < len(source); {
		c := source[i]
		if unicode.IsSpace(c) {
			i++
			continue
		}
		if i+1 < len(source) && (string(source[i:i+2]) == "&&" || string(source[i:i+2]) == "||") {
			tokens = append(tokens, conditionToken{"operator", string(source[i : i+2])})
			i += 2
			continue
		}
		if strings.ContainsRune("()+-*/<>=!,", c) {
			tokens = append(tokens, conditionToken{"operator", string(c)})
			i++
			continue
		}
		if unicode.IsDigit(c) || c == '.' {
			start := i
			i++
			for i < len(source) && (unicode.IsDigit(source[i]) || source[i] == '.') {
				i++
			}
			value := string(source[start:i])
			number, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
				return nil, fmt.Errorf("无效数字 %s", value)
			}
			tokens = append(tokens, conditionToken{"number", value})
			continue
		}
		if unicode.IsLetter(c) {
			start := i
			i++
			for i < len(source) && (unicode.IsLetter(source[i]) || unicode.IsDigit(source[i])) {
				i++
			}
			if i < len(source) && source[i] == '-' {
				end := i + 1
				for end < len(source) && (unicode.IsLetter(source[end]) || unicode.IsDigit(source[end]) || source[end] == '-') {
					end++
				}
				for end > i && !known[strings.ToLower(string(source[start:end]))] {
					end--
				}
				if end > i {
					i = end
				}
			}
			word := string(source[start:i])
			kind := "identifier"
			if word == "true" || word == "false" {
				kind = "boolean"
			}
			tokens = append(tokens, conditionToken{kind, word})
			continue
		}
		return nil, fmt.Errorf("条件表达式包含无法识别的字符：%c", c)
	}
	tokens = append(tokens, conditionToken{"end", ""})
	parser := conditionParser{tokens: tokens}
	node, err := parser.binary(0)
	if err != nil {
		return nil, err
	}
	if parser.peek().kind != "end" {
		return nil, fmt.Errorf("条件表达式存在多余内容：%s", parser.peek().text)
	}
	return node, nil
}

// peek 保证输入提前结束时返回结束标记，错误表达式不会引起越界崩溃。
func (p *conditionParser) peek() conditionToken {
	if p.cursor >= len(p.tokens) {
		return conditionToken{"end", ""}
	}
	return p.tokens[p.cursor]
}
func (p *conditionParser) take(text string) bool {
	if p.peek().kind != "end" && p.peek().text == text {
		p.cursor++
		return true
	}
	return false
}

// primary 解析一元表达式、括号和函数参数，并限制嵌套层数。
func (p *conditionParser) primary() (*conditionNode, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 64 {
		return nil, fmt.Errorf("条件表达式嵌套过深")
	}
	for _, op := range []string{"!", "-"} {
		if p.take(op) {
			operand, err := p.primary()
			return &conditionNode{kind: "unary", text: op, left: operand}, err
		}
	}
	if p.take("(") {
		node, err := p.binary(0)
		if err != nil {
			return nil, err
		}
		if !p.take(")") {
			return nil, fmt.Errorf("条件表达式括号不匹配")
		}
		return node, nil
	}
	token := p.peek()
	if token.kind == "number" {
		p.cursor++
		value, _ := strconv.ParseFloat(token.text, 64)
		return &conditionNode{kind: "literal", value: value}, nil
	}
	if token.kind == "boolean" {
		p.cursor++
		value := 0.
		if token.text == "true" {
			value = 1
		}
		return &conditionNode{kind: "literal", value: value, boolean: true}, nil
	}
	if token.kind != "identifier" {
		return nil, fmt.Errorf("条件表达式缺少操作数：%s", token.text)
	}
	p.cursor++
	node := &conditionNode{kind: "call", text: token.text}
	if p.take("(") {
		node.called = true
		if !p.take(")") {
			for {
				arg, err := p.binary(0)
				if err != nil {
					return nil, err
				}
				node.args = append(node.args, arg)
				if !p.take(",") {
					break
				}
			}
			if !p.take(")") {
				return nil, fmt.Errorf("函数 %s 缺少右括号", node.text)
			}
		}
	}
	return node, nil
}

// binary 的优先级顺序与 BetterGI 保持一致，所有二元运算按左结合解析。
func (p *conditionParser) binary(minimum int) (*conditionNode, error) {
	priorities := map[string]int{"||": 1, "&&": 2, ">": 3, "<": 3, "=": 3, "+": 4, "-": 4, "*": 5, "/": 5}
	left, err := p.primary()
	if err != nil {
		return nil, err
	}
	for priorities[p.peek().text] > minimum {
		op := p.peek().text
		p.cursor++
		right, err := p.binary(priorities[op])
		if err != nil {
			return nil, err
		}
		left = &conditionNode{kind: "binary", text: op, left: left, right: right}
	}
	return left, nil
}

// ValidateCondition 是 AI 生成和直接保存共同使用的条件语义校验入口。
func ValidateCondition(expression string, actionNames map[string]struct{}) error {
	ast, err := parseCondition(expression, actionNames)
	if err != nil {
		return err
	}
	names := map[string]struct{}{}
	for name := range actionNames {
		names[strings.ToLower(name)] = struct{}{}
	}
	return validateConditionNode(ast, "value", names)
}

// validateConditionNode 仅在角色/动作引用参数中允许普通名称，避免把动作名当函数执行。
func validateConditionNode(node *conditionNode, role string, names map[string]struct{}) error {
	if role == "character" {
		if node.kind != "call" || node.called || len(node.args) > 0 {
			return fmt.Errorf("角色参数必须为未加引号的具体角色名")
		}
		return nil
	}
	if role == "target" && node.kind == "call" && !node.called {
		if _, ok := names[strings.ToLower(node.text)]; !ok {
			return fmt.Errorf("引用的动作「%s」不存在", node.text)
		}
		return nil
	}
	if node.kind == "literal" {
		if role == "target" && node.boolean {
			return fmt.Errorf("动作引用不能是布尔值")
		}
		return nil
	}
	if node.kind == "unary" {
		return validateConditionNode(node.left, "value", names)
	}
	if node.kind == "binary" {
		if err := validateConditionNode(node.left, "value", names); err != nil {
			return err
		}
		return validateConditionNode(node.right, "value", names)
	}
	name := strings.ToLower(node.text)
	if !conditionFunctions[name] {
		return fmt.Errorf("未知条件函数 %s", node.text)
	}
	if name == "last-exec" && len(node.args) == 0 {
		return fmt.Errorf("last-exec 是时间条件函数；动作衔接请使用 count(目标动作) > 0 && since(目标动作) < since()")
	}
	ranges := map[string][2]int{"q-ready": {0, 1}, "e-ready": {0, 1}, "e-cd": {0, 1}, "in-party": {1, 1}, "since": {0, 1}, "count": {0, 3}, "last-exec": {1, 3}, "battle-time": {1, 2}, "low-hp": {0, 0}, "onfield": {0, 0}, "t": {0, 0}, "last-check": {0, 0}}
	if bounds, ok := ranges[name]; ok && (len(node.args) < bounds[0] || len(node.args) > bounds[1]) {
		if name == "battle-time" {
			return fmt.Errorf("条件函数 battle-time 需要 1 至 2 个参数（如 battle-time(5) 或 battle-time(5, false)），获取开战秒数请使用 t")
		}
		if bounds[0] == bounds[1] {
			return fmt.Errorf("条件函数 %s 需要 %d 个参数，当前传入 %d 个", name, bounds[0], len(node.args))
		}
		return fmt.Errorf("条件函数 %s 需要 %d 至 %d 个参数，当前传入 %d 个", name, bounds[0], bounds[1], len(node.args))
	}
	for index, arg := range node.args {
		if (name == "last-exec" || name == "battle-time") && index == 1 && (arg.kind != "literal" || !arg.boolean) {
			return fmt.Errorf("%s 第二个参数必须为 true 或 false", name)
		}
		argumentRole := "value"
		if index == 0 && (name == "q-ready" || name == "e-ready" || name == "e-cd" || name == "in-party") {
			argumentRole = "character"
		}
		if (index == 0 && (name == "since" || name == "count")) || (index == 2 && name == "last-exec") {
			argumentRole = "target"
		}
		if err := validateConditionNode(arg, argumentRole, names); err != nil {
			return err
		}
	}
	return nil
}

// ConditionConstant 只折叠可证明的常量，不把冷却或计数等未知状态当作假值。
func ConditionConstant(expression string) (value, known bool) {
	ast, err := parseCondition(expression, nil)
	if err != nil {
		return false, false
	}
	result, known := constantConditionNode(ast)
	return result > 0, known
}

// constantConditionNode 使用浮点数表示布尔值，遵循 BetterGI 的除零及逻辑短路规则。
func constantConditionNode(node *conditionNode) (float64, bool) {
	asNumber := func(v bool) float64 {
		if v {
			return 1
		}
		return 0
	}
	if node.kind == "literal" {
		return node.value, true
	}
	if node.kind == "call" {
		return 0, false
	}
	a, ak := constantConditionNode(node.left)
	if node.kind == "unary" {
		if !ak {
			return 0, false
		}
		if node.text == "!" {
			return asNumber(a <= 0), true
		}
		return -a, true
	}
	b, bk := constantConditionNode(node.right)
	if node.text == "&&" && ((ak && a <= 0) || (bk && b <= 0)) {
		return 0, true
	}
	if node.text == "||" && ((ak && a > 0) || (bk && b > 0)) {
		return 1, true
	}
	if !ak || !bk {
		return 0, false
	}
	switch node.text {
	case "&&":
		return asNumber(a > 0 && b > 0), true
	case "||":
		return asNumber(a > 0 || b > 0), true
	case ">":
		return asNumber(a > b), true
	case "<":
		return asNumber(a < b), true
	case "=":
		return asNumber(math.Abs(a-b) < 0.0001), true
	case "+":
		return a + b, true
	case "-":
		return a - b, true
	case "*":
		return a * b, true
	case "/":
		if b == 0 {
			return 0, true
		}
		return a / b, true
	}
	return 0, false
}
