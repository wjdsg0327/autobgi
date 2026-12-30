package combatStrategy

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// ConditionFunctionSpec 是校验、诊断和提示词共同使用的内置函数契约。
type ConditionFunctionSpec struct {
	Name        string   `json:"name"`
	MinArgs     int      `json:"minArgs"`
	MaxArgs     int      `json:"maxArgs"`
	ArgRoles    []string `json:"argRoles"`
	ReturnType  string   `json:"returnType"`
	Signature   string   `json:"signature"`
	Example     string   `json:"example"`
	Description string   `json:"description"`
}

// conditionFunctionRegistry 是全部十四个函数的单一权威注册表，顺序也用于提示词输出。
var conditionFunctionRegistry = []ConditionFunctionSpec{
	{"low-hp", 0, 0, []string{}, "boolean", "low-hp()", "low-hp()", "仅检测当前在场角色低血量，不支持传入角色名或血量阈值"},
	{"onfield", 0, 0, []string{}, "boolean", "onfield()", "onfield()", "检测动作所属角色是否正在场上"},
	{"t", 0, 0, []string{}, "number", "t", "t > 5", "开战至今的秒数"},
	{"last-check", 0, 0, []string{}, "number", "last-check()", "last-check() > 3", "距离上次战斗结束检查的秒数"},
	{"q-ready", 0, 1, []string{"character"}, "boolean", "q-ready([角色名])", "q-ready()", "检测指定角色或本动作角色的元素爆发是否就绪"},
	{"e-ready", 0, 1, []string{"character"}, "boolean", "e-ready([角色名])", "e-ready()", "检测指定角色或本动作角色的元素战技是否就绪"},
	{"e-cd", 0, 1, []string{"character"}, "number", "e-cd([角色名])", "e-cd() < 1", "返回指定角色或本动作角色的元素战技剩余冷却秒数"},
	{"in-party", 1, 1, []string{"character"}, "boolean", "in-party(角色名)", "in-party(香菱)", "检测具体角色是否在队伍中"},
	{"since", 0, 1, []string{"target"}, "number", "since([动作名或Index])", "since() > 10", "距离目标动作执行的秒数，缺省为当前动作，从未执行返回正无穷"},
	{"count", 0, 3, []string{"target", "number", "number"}, "number", "count([动作名或Index], [起始秒], [结束秒])", "count() = 0", "统计目标动作在时间窗口内的执行次数，缺省为当前动作"},
	{"last-exec", 1, 3, []string{"number", "boolean", "target"}, "boolean", "last-exec(秒数, [是否排除当前动作布尔], [动作名或Index])", "last-exec(5, true)", "比较目标动作距上次执行的秒数，第二参 true 表示大于、false 表示小于；缺省目标为当前动作，并非排除当前动作"},
	{"battle-time", 1, 2, []string{"number", "boolean"}, "boolean", "battle-time(秒数, [布尔])", "battle-time(5, false)", "比较开战秒数，第二参缺省 true 表示大于，false 表示小于；获取秒数请使用 t"},
	{"min", 2, 2, []string{"number", "number"}, "number", "min(数值1, 数值2)", "min(since(), 5)", "返回两个数值表达式的较小值"},
	{"max", 2, 2, []string{"number", "number"}, "number", "max(数值1, 数值2)", "max(t, 5)", "返回两个数值表达式的较大值"},
}

// conditionFunctions 保留既有查询形式，内容完全从权威注册表派生。
var conditionFunctions = func() map[string]bool {
	functions := make(map[string]bool, len(conditionFunctionRegistry))
	for _, spec := range conditionFunctionRegistry {
		functions[spec.Name] = true
	}
	return functions
}()

// ConditionFunctionSpecs 返回副本，避免外部修改共享契约及参数角色切片。
func ConditionFunctionSpecs() []ConditionFunctionSpec {
	specs := make([]ConditionFunctionSpec, len(conditionFunctionRegistry))
	for index, spec := range conditionFunctionRegistry {
		spec.ArgRoles = append([]string{}, spec.ArgRoles...)
		specs[index] = spec
	}
	return specs
}

// LookupConditionFunctionSpec 按大小写无关的函数名返回独立契约副本。
func LookupConditionFunctionSpec(name string) (ConditionFunctionSpec, bool) {
	for _, spec := range conditionFunctionRegistry {
		if strings.EqualFold(name, spec.Name) {
			spec.ArgRoles = append([]string{}, spec.ArgRoles...)
			return spec, true
		}
	}
	return ConditionFunctionSpec{}, false
}

// ConditionFunctionSignaturesPrompt 直接生成可复用的精确签名说明，不维护第二份函数清单。
func ConditionFunctionSignaturesPrompt() string {
	var prompt strings.Builder
	prompt.WriteString("仅支持以下 14 个条件函数；方括号表示可选参数，不是实际语法；角色名和动作名不加引号：\n")
	for _, spec := range conditionFunctionRegistry {
		fmt.Fprintf(&prompt, "- %s -> %s；%s；示例：%s\n", spec.Signature, spec.ReturnType, spec.Description, spec.Example)
	}
	return strings.TrimSpace(prompt.String())
}

// conditionNode 表示纯语法树，不读取角色面板、不运行游戏动作。
type conditionNode struct {
	kind        string
	text        string
	value       float64
	boolean     bool
	called      bool
	start, end  int // 源表达式中的字节偏移，结束位置不包含在节点内。
	nameEnd     int // 函数名结束位置，用于只纠正名称而保留调用空白。
	args        []*conditionNode
	left, right *conditionNode
}

// conditionToken 同时记录字节边界，确保中文及其他多字节名称可安全替换。
type conditionToken struct {
	kind, text string
	start, end int
}

// conditionParser 使用游标与深度限制解析纯语法树。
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
	offsets := make([]int, 0, len(source)+1)
	for offset := range expression {
		offsets = append(offsets, offset)
	}
	offsets = append(offsets, len(expression))
	tokens := []conditionToken{}
	// 所有词法分支均通过统一入口记录源代码边界。
	add := func(kind string, start, end int) {
		tokens = append(tokens, conditionToken{kind, string(source[start:end]), offsets[start], offsets[end]})
	}
	for i := 0; i < len(source); {
		c := source[i]
		if unicode.IsSpace(c) {
			i++
			continue
		}
		if i+1 < len(source) && (string(source[i:i+2]) == "&&" || string(source[i:i+2]) == "||") {
			add("operator", i, i+2)
			i += 2
			continue
		}
		if strings.ContainsRune("()+-*/<>=!,", c) {
			add("operator", i, i+1)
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
			add("number", start, i)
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
			add(kind, start, i)
			continue
		}
		if c == '_' {
			return nil, fmt.Errorf("条件表达式不支持下划线 _，角色名或动作名请使用字母、中文、数字及已声明名称中的连字符")
		}
		return nil, fmt.Errorf("条件表达式包含无法识别的字符：%c", c)
	}
	tokens = append(tokens, conditionToken{kind: "end", start: len(expression), end: len(expression)})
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
		return conditionToken{kind: "end"}
	}
	return p.tokens[p.cursor]
}

// take 仅消费匹配且非结束标记的词法单元。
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
		start := p.peek().start
		if p.take(op) {
			operand, err := p.primary()
			if err != nil {
				return nil, err
			}
			return &conditionNode{kind: "unary", text: op, left: operand, start: start, end: operand.end}, nil
		}
	}
	start := p.peek().start
	if p.take("(") {
		node, err := p.binary(0)
		if err != nil {
			return nil, err
		}
		if !p.take(")") {
			return nil, fmt.Errorf("条件表达式括号不匹配")
		}
		return &conditionNode{kind: "group", left: node, start: start, end: p.tokens[p.cursor-1].end}, nil
	}
	token := p.peek()
	if token.kind == "number" {
		p.cursor++
		value, _ := strconv.ParseFloat(token.text, 64)
		return &conditionNode{kind: "literal", value: value, start: token.start, end: token.end}, nil
	}
	if token.kind == "boolean" {
		p.cursor++
		value := 0.
		if token.text == "true" {
			value = 1
		}
		return &conditionNode{kind: "literal", value: value, boolean: true, start: token.start, end: token.end}, nil
	}
	if token.kind != "identifier" {
		return nil, fmt.Errorf("条件表达式缺少操作数：%s", token.text)
	}
	p.cursor++
	node := &conditionNode{kind: "call", text: token.text, start: token.start, end: token.end, nameEnd: token.end}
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
		node.end = p.tokens[p.cursor-1].end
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
		left = &conditionNode{kind: "binary", text: op, left: left, right: right, start: left.start, end: right.end}
	}
	return left, nil
}

// ConditionDiagnostic 为编辑器及定向修复提供稳定错误码与函数使用说明。
type ConditionDiagnostic struct {
	Code       string `json:"code"`
	Function   string `json:"function,omitempty"`
	Expression string `json:"expression,omitempty"`
	Signature  string `json:"signature,omitempty"`
	Example    string `json:"example,omitempty"`
	Message    string `json:"message"`
}

// ValidateCondition 保留旧入口，合并结构化诊断而不丢失同一条件的独立问题。
func ValidateCondition(expression string, actionNames map[string]struct{}) error {
	diagnostics := ValidateConditionDetailed(expression, actionNames)
	if len(diagnostics) == 0 {
		return nil
	}
	messages := make([]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		messages = append(messages, diagnostic.Message)
	}
	return fmt.Errorf("%s", strings.Join(messages, "；"))
}

// ValidateConditionDetailed 只解析一次、遍历一次语法树，收集相互独立的语义错误。
func ValidateConditionDetailed(expression string, actionNames map[string]struct{}) []ConditionDiagnostic {
	diagnostics := []ConditionDiagnostic{}
	ast, err := parseCondition(expression, actionNames)
	if err != nil {
		return append(diagnostics, ConditionDiagnostic{Code: "CONDITION_SYNTAX", Expression: expression, Message: err.Error()})
	}
	names := map[string]struct{}{}
	for name := range actionNames {
		names[strings.ToLower(name)] = struct{}{}
	}
	// 每条函数诊断都携带同一权威来源的签名和示例。
	add := func(code, message string, spec *ConditionFunctionSpec) {
		diagnostic := ConditionDiagnostic{Code: code, Expression: expression, Message: message}
		if spec != nil {
			diagnostic.Function, diagnostic.Signature, diagnostic.Example = spec.Name, spec.Signature, spec.Example
			diagnostic.Message += fmt.Sprintf("；正确签名 %s；示例 %s；%s", spec.Signature, spec.Example, spec.Description)
		}
		diagnostics = append(diagnostics, diagnostic)
	}
	var visit func(*conditionNode, string, *ConditionFunctionSpec) string
	visit = func(node *conditionNode, role string, owner *ConditionFunctionSpec) string {
		if node.kind == "group" {
			return visit(node.left, role, owner)
		}
		if role == "character" {
			if node.kind == "call" && !node.called {
				return "character"
			}
			add("CONDITION_ARGUMENT_TYPE", "角色参数必须为未加引号的具体角色名", owner)
			role = "value"
		}
		if role == "target" && node.kind == "call" && !node.called {
			if _, exists := names[strings.ToLower(node.text)]; !exists {
				add("CONDITION_UNKNOWN_TARGET", fmt.Sprintf("引用的动作「%s」不存在", node.text), owner)
			}
			return "target"
		}
		if role == "boolean" && (node.kind != "literal" || !node.boolean) {
			add("CONDITION_ARGUMENT_TYPE", "第二个参数必须为 true 或 false 布尔字面量", owner)
		}
		resultType := "number"
		switch node.kind {
		case "literal":
			if node.boolean {
				resultType = "boolean"
			}
		case "unary":
			operandRole := "value"
			if role == "number" && node.text == "-" {
				operandRole = "number"
			}
			visit(node.left, operandRole, owner)
			if node.text == "!" {
				resultType = "boolean"
			}
		case "binary":
			operandRole := "value"
			if strings.Contains("+-*/", node.text) && role == "number" {
				operandRole = "number"
			}
			visit(node.left, operandRole, owner)
			visit(node.right, operandRole, owner)
			if node.text == "&&" || node.text == "||" || node.text == "=" || node.text == "<" || node.text == ">" {
				resultType = "boolean"
			}
		case "call":
			spec, exists := LookupConditionFunctionSpec(node.text)
			if !exists {
				add("CONDITION_UNKNOWN_FUNCTION", fmt.Sprintf("未知条件函数 %s，请使用 ConditionFunctionSignaturesPrompt 所列内置签名", node.text), owner)
				for _, arg := range node.args {
					visit(arg, "value", nil)
				}
				return "unknown"
			}
			resultType = spec.ReturnType
			if len(node.args) < spec.MinArgs || len(node.args) > spec.MaxArgs {
				amount := fmt.Sprintf("%d 至 %d", spec.MinArgs, spec.MaxArgs)
				if spec.MinArgs == spec.MaxArgs {
					amount = strconv.Itoa(spec.MinArgs)
				}
				add("CONDITION_ARGUMENT_COUNT", fmt.Sprintf("条件函数 %s 需要 %s 个参数，当前传入 %d 个", spec.Name, amount, len(node.args)), &spec)
			}
			for index, arg := range node.args {
				argRole := "value"
				if index < len(spec.ArgRoles) {
					argRole = spec.ArgRoles[index]
				}
				visit(arg, argRole, &spec)
			}
		}
		if (role == "number" || role == "target") && resultType == "boolean" {
			add("CONDITION_ARGUMENT_TYPE", "参数必须为数值型表达式，不能使用布尔字面量、布尔比较或返回布尔值的函数", owner)
		}
		return resultType
	}
	visit(ast, "value", nil)
	return diagnostics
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
	return evaluateConditionNode(node, nil)
}

// evaluateConditionNode 共享运算和三值逻辑，运行时函数由调用方安全提供静态值。
func evaluateConditionNode(node *conditionNode, resolve func(*conditionNode) (float64, bool)) (float64, bool) {
	asNumber := func(v bool) float64 {
		if v {
			return 1
		}
		return 0
	}
	if node.kind == "literal" {
		return node.value, true
	}
	if node.kind == "group" {
		return evaluateConditionNode(node.left, resolve)
	}
	if node.kind == "call" {
		name := strings.ToLower(node.text)
		if (name == "min" || name == "max") && len(node.args) == 2 {
			a, ak := evaluateConditionNode(node.args[0], resolve)
			b, bk := evaluateConditionNode(node.args[1], resolve)
			if !ak || !bk {
				return 0, false
			}
			if name == "min" {
				return math.Min(a, b), true
			}
			return math.Max(a, b), true
		}
		if resolve != nil {
			return resolve(node)
		}
		return 0, false
	}
	a, ak := evaluateConditionNode(node.left, resolve)
	if node.kind == "unary" {
		if !ak {
			return 0, false
		}
		if node.text == "!" {
			return asNumber(!(a > 0)), true
		}
		return -a, true
	}
	// 左侧已能判定时真正短路，未知左侧仍允许由右侧确定逻辑结果。
	if node.text == "&&" && ak && !(a > 0) {
		return 0, true
	}
	if node.text == "||" && ak && a > 0 {
		return 1, true
	}
	b, bk := evaluateConditionNode(node.right, resolve)
	if node.text == "&&" && bk && !(b > 0) {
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

// conditionReplacement 记录互不重叠的精确源代码替换，禁止全文正则盲替。
type conditionReplacement struct {
	start, end int
	text       string
}

// conditionReference 只识别裸动作名与有符号整数 Index，不把表达式误当声明目标。
func conditionReference(node *conditionNode) (string, bool) {
	for node != nil && node.kind == "group" {
		node = node.left
	}
	if node == nil {
		return "", false
	}
	if node.kind == "call" && !node.called {
		return node.text, true
	}
	value := node.value
	if node.kind == "unary" && node.text == "-" && node.left.kind == "literal" && !node.left.boolean {
		value = -node.left.value
	} else if node.kind != "literal" || node.boolean {
		return "", false
	}
	if value != math.Trunc(value) || value < math.MinInt32 || value > math.MaxInt32 {
		return "", false
	}
	return strconv.FormatInt(int64(value), 10), true
}

// walkConditionCalls 不将角色/裸目标引用当成函数执行，供冷却与依赖分析共用。
func walkConditionCalls(node *conditionNode, visit func(*conditionNode)) {
	if node == nil {
		return
	}
	if node.kind != "call" {
		walkConditionCalls(node.left, visit)
		walkConditionCalls(node.right, visit)
		return
	}
	visit(node)
	spec, _ := LookupConditionFunctionSpec(node.text)
	for index, arg := range node.args {
		if index < len(spec.ArgRoles) {
			if spec.ArgRoles[index] == "character" {
				continue
			}
			if spec.ArgRoles[index] == "target" {
				if _, plain := conditionReference(arg); plain {
					continue
				}
			}
		}
		walkConditionCalls(arg, visit)
	}
}

// NormalizeConditionExpression 只采纳可解析的安全修复；目标集合可由调用方排除当前动作别名。
func NormalizeConditionExpression(expression string, actionCharacter string, actionNames map[string]struct{}) (normalized string, warnings []string, changed bool) {
	normalized, warnings = expression, []string{}
	if len(expression) > 4000 {
		return normalized, warnings, false
	}
	// 单字符逻辑运算符只扫描独立字符，双字符及异常连续字符保持不变。
	var candidate strings.Builder
	operatorChanged := false
	for index := 0; index < len(expression); index++ {
		char := expression[index]
		candidate.WriteByte(char)
		if (char == '&' || char == '|') && (index == 0 || expression[index-1] != char) && (index+1 == len(expression) || expression[index+1] != char) {
			candidate.WriteByte(char)
			operatorChanged = true
		}
	}
	if operatorChanged {
		if _, err := parseCondition(candidate.String(), actionNames); err == nil {
			normalized = candidate.String()
			warnings = append(warnings, "已将独立的 & / | 修正为 && / ||，并确认修正后的表达式可解析")
		}
	}
	ast, err := parseCondition(normalized, actionNames)
	if err != nil {
		return expression, []string{}, false
	}
	names := map[string]struct{}{}
	for name := range actionNames {
		names[strings.ToLower(name)] = struct{}{}
	}
	replacements := []conditionReplacement{}
	compact := func(text string) string { return strings.Join(strings.Fields(text), "") }
	var visit func(*conditionNode, string)
	visit = func(node *conditionNode, role string) {
		if node == nil || role == "character" {
			return
		}
		if role == "target" {
			if _, plain := conditionReference(node); plain {
				return
			}
		}
		// 旧衔接仅接受完整比较节点，拒绝链式比较和算术后缀。
		if node.kind == "binary" && node.text == "=" && node.left.kind == "call" && !node.left.called && strings.EqualFold(node.left.text, "last-exec") {
			target, plain := conditionReference(node.right)
			_, declared := names[strings.ToLower(target)]
			suffix := strings.TrimSpace(normalized[node.end:])
			boundary := suffix == "" || strings.HasPrefix(suffix, "&&") || strings.HasPrefix(suffix, "||") || strings.HasPrefix(suffix, ")")
			if plain && declared && boundary && !strings.EqualFold(compact(target), compact(actionCharacter)) {
				replacement := fmt.Sprintf("(count(%s) > 0 && (count() = 0 || since(%s) < since()))", target, target)
				replacements = append(replacements, conditionReplacement{node.start, node.end, replacement})
				warnings = append(warnings, fmt.Sprintf("已将旧式 last-exec = %s 改为目标执行后仅衔接一次的条件", target))
				return
			}
		}
		if node.kind == "call" {
			spec, exists := LookupConditionFunctionSpec(node.text)
			if !exists {
				return
			}
			if spec.Name == "battle-time" && len(node.args) == 0 {
				replacements = append(replacements, conditionReplacement{node.start, node.end, "t"})
				warnings = append(warnings, "已将无参 battle-time 修正为 t；带参数的 battle-time 时间比较保持不变")
				return
			}
			if spec.Name == "low-hp" && len(node.args) == 1 && node.args[0].kind == "call" && !node.args[0].called && actionCharacter != "" && strings.EqualFold(compact(node.args[0].text), compact(actionCharacter)) {
				replacements = append(replacements, conditionReplacement{node.start, node.end, "low-hp()"})
				warnings = append(warnings, fmt.Sprintf("已将 low-hp(%s) 修正为 low-hp()：该函数只检测当前在场角色，不接受角色参数", node.args[0].text))
				return
			}
			if node.text != spec.Name {
				replacements = append(replacements, conditionReplacement{node.start, node.nameEnd, spec.Name})
				warnings = append(warnings, fmt.Sprintf("已将内置条件函数 %s 的大小写修正为 %s", node.text, spec.Name))
			}
			for index, arg := range node.args {
				argRole := "value"
				if index < len(spec.ArgRoles) {
					argRole = spec.ArgRoles[index]
				}
				visit(arg, argRole)
			}
			return
		}
		visit(node.left, "value")
		visit(node.right, "value")
	}
	visit(ast, "value")
	sort.Slice(replacements, func(i, j int) bool { return replacements[i].start > replacements[j].start })
	for _, replacement := range replacements {
		normalized = normalized[:replacement.start] + replacement.text + normalized[replacement.end:]
	}
	return normalized, warnings, normalized != expression
}

// ExpressionHasSelfCooldown 基于函数参数节点识别自冷却，不对不可解析表达式进行猜测。
func ExpressionHasSelfCooldown(expression, actionName string) bool {
	names := map[string]struct{}{actionName: {}}
	ast, err := parseCondition(expression, names)
	if err != nil {
		return false
	}
	found := false
	walkConditionCalls(ast, func(node *conditionNode) {
		name := strings.ToLower(node.text)
		if (name == "since" || name == "count") && len(node.args) == 0 {
			found = true
		}
		index := -1
		if (name == "since" || name == "count") && len(node.args) > 0 {
			index = 0
		} else if name == "last-exec" && len(node.args) == 3 {
			index = 2
		}
		if index >= 0 {
			target, plain := conditionReference(node.args[index])
			found = found || (plain && strings.EqualFold(target, actionName))
		}
	})
	return found
}

// DiagnosticInitialState 只表达调用方显式提供的初始状态，空指针不等同于否。
type DiagnosticInitialState struct {
	TimeSeconds  float64            `json:"timeSeconds"`
	ActionCounts map[string]int     `json:"actionCounts,omitempty"`
	ActionSince  map[string]float64 `json:"actionSince,omitempty"`
	InParty      []string           `json:"inParty,omitempty"`
	EReady       map[string]*bool   `json:"eReady,omitempty"`
	QReady       map[string]*bool   `json:"qReady,omitempty"`
	OnField      *string            `json:"onField,omitempty"`
}

// ConditionInitialValue 保留未知运行时状态，并以正无穷表示从未执行动作的 since。
func ConditionInitialValue(expression string, actionNames map[string]struct{}, state DiagnosticInitialState) (value bool, known bool, reason string) {
	return conditionInitialValue(expression, actionNames, state, "", "", "")
}

// conditionStateLookup 按大小写无关的名称查询显式状态，优先使用完全相同的键。
func conditionStateLookup[T any](values map[string]T, name string) (T, bool) {
	if value, exists := values[name]; exists {
		return value, true
	}
	for key, value := range values {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	var zero T
	return zero, false
}

// conditionInitialValue 为调度分析补充当前动作上下文，公开入口不猜测当前角色或动作。
func conditionInitialValue(expression string, actionNames map[string]struct{}, state DiagnosticInitialState, character, actionName, actionIndex string) (bool, bool, string) {
	if strings.TrimSpace(expression) == "" {
		return true, true, "空条件默认为真"
	}
	if diagnostics := ValidateConditionDetailed(expression, actionNames); len(diagnostics) > 0 {
		return false, false, diagnostics[0].Message
	}
	ast, err := parseCondition(expression, actionNames)
	if err != nil {
		return false, false, err.Error()
	}
	unknowns := []string{}
	var resolve func(*conditionNode) (float64, bool)
	// 布尔值只在求值层转换成数值，未知状态始终通过 known 单独传递。
	boolean := func(value bool) (float64, bool) {
		if value {
			return 1, true
		}
		return 0, true
	}
	resolve = func(node *conditionNode) (float64, bool) {
		name := strings.ToLower(node.text)
		target := actionName
		if target == "" {
			target = actionIndex
		}
		argIndex := 0
		if name == "last-exec" {
			argIndex = 2
		}
		explicitTarget := (name == "since" || name == "count" || name == "last-exec") && len(node.args) > argIndex
		if explicitTarget {
			var plain bool
			target, plain = conditionReference(node.args[argIndex])
			if !plain {
				number, known := evaluateConditionNode(node.args[argIndex], resolve)
				if !known || math.IsInf(number, 0) || math.IsNaN(number) || number < math.MinInt32 || number > math.MaxInt32 {
					unknowns = append(unknowns, name+" 的动态目标")
					return 0, false
				}
				target = strconv.FormatInt(int64(number), 10)
			}
		}
		switch name {
		case "t":
			if !math.IsNaN(state.TimeSeconds) && !math.IsInf(state.TimeSeconds, 0) {
				return state.TimeSeconds, true
			}
		case "count":
			count, exists := conditionStateLookup(state.ActionCounts, target)
			if !explicitTarget && actionName == "" && actionIndex == "" {
				// 公开入口没有当前动作上下文，不能借空键臆测当前动作执行次数。
				count = 0
			}
			if !exists && !explicitTarget && actionIndex != "" {
				count, _ = conditionStateLookup(state.ActionCounts, actionIndex)
			}
			if len(node.args) <= 1 || count == 0 {
				return float64(count), true
			}
			unknowns = append(unknowns, "count 时间窗口缺少逐次执行历史")
			return 0, false
		case "since", "last-exec":
			elapsed, exists := conditionStateLookup(state.ActionSince, target)
			if !exists && !explicitTarget && actionIndex != "" {
				elapsed, exists = conditionStateLookup(state.ActionSince, actionIndex)
			}
			if !exists {
				elapsed = math.Inf(1)
			}
			if math.IsNaN(elapsed) {
				break
			}
			if name == "since" {
				return elapsed, true
			}
			if !exists {
				count, _ := conditionStateLookup(state.ActionCounts, target)
				if count > 0 {
					unknowns = append(unknowns, "last-exec 已有执行次数但缺少执行时间")
					return 0, false
				}
			}
			threshold, known := evaluateConditionNode(node.args[0], resolve)
			if !known {
				return 0, false
			}
			greater := len(node.args) < 2 || unwrapConditionNode(node.args[1]).value > 0
			if !exists {
				// BetterGI 无历史时直接返回比较方向，而不是把缺失状态当作 false。
				return boolean(greater)
			}
			return boolean((greater && elapsed > threshold) || (!greater && elapsed < threshold))
		case "battle-time":
			threshold, known := evaluateConditionNode(node.args[0], resolve)
			if !known || math.IsNaN(state.TimeSeconds) || math.IsInf(state.TimeSeconds, 0) {
				return 0, false
			}
			greater := len(node.args) < 2 || unwrapConditionNode(node.args[1]).value > 0
			return boolean((greater && state.TimeSeconds > threshold) || (!greater && state.TimeSeconds < threshold))
		case "in-party":
			if len(state.InParty) > 0 {
				for _, member := range state.InParty {
					if strings.EqualFold(member, unwrapConditionNode(node.args[0]).text) {
						return boolean(true)
					}
				}
				return boolean(false)
			}
		case "e-ready", "q-ready":
			characterName := character
			if len(node.args) > 0 {
				characterName = unwrapConditionNode(node.args[0]).text
			}
			values := state.EReady
			if name == "q-ready" {
				values = state.QReady
			}
			if ready, exists := conditionStateLookup(values, characterName); exists && ready != nil {
				return boolean(*ready)
			}
		case "onfield":
			if state.OnField != nil && character != "" {
				return boolean(strings.EqualFold(*state.OnField, character))
			}
		}
		unknowns = append(unknowns, node.text)
		return 0, false
	}
	result, known := evaluateConditionNode(ast, resolve)
	if !known {
		return false, false, "依赖未提供的运行时状态：" + strings.Join(unknowns, "、")
	}
	return result > 0, true, fmt.Sprintf("首轮条件确定为%t（t=%g 秒；未执行动作 count=0、since=正无穷；采用已提供的显式状态）", result > 0, state.TimeSeconds)
}

// unwrapConditionNode 只剥离分组，保留原节点及其源代码范围。
func unwrapConditionNode(node *conditionNode) *conditionNode {
	for node != nil && node.kind == "group" {
		node = node.left
	}
	return node
}
