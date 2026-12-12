package AutoFishingTeyvat // 提瓦特钓鱼脚本的只读静态字面量解析。

import ( // 仅使用标准库解析字面量，禁止执行脚本。
	"fmt"           // 输出含位置的解析错误。
	"strconv"       // 解析数字与转义字符。
	"strings"       // 处理文本与注释边界。
	"unicode/utf16" // 合并脚本中的代理对转义。
) // 结束标准库导入。

type fishingLiteralObject struct { // 保留对象字段顺序以维持脚本元数据展示顺序。
	keys   []string       // 原始字段顺序。
	values map[string]any // 按名称读取字段值。
} // 结束有序对象定义。

type fishingLiteralParser struct { // 只接受静态字面量的解析游标。
	source   string // 原始脚本内容。
	position int    // 当前字节位置。
} // 结束解析器定义。

func fishingParseConstant(source, name string) (any, error) { // 查找声明并解析一个指定常量，不执行任何代码。
	p := &fishingLiteralParser{source: source} // 从源码开始扫描声明。
	for p.position < len(source) {             // 依次跳过非目标词法单元。
		if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
			return nil, err // 返回当前分支的处理结果。
		} // 忽略空白和注释并检查注释完整性。
		if p.position >= len(source) { // 校验当前数据或解析状态。
			break // 结束当前扫描循环。
		} // 到达文件末尾时停止搜索。
		current := source[p.position]                            // 读取当前位置字符。
		if current == '\'' || current == '"' || current == '`' { // 字符串中的声明文本不参与匹配。
			if _, err := p.parseString(); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 安全跳过引号内文本。
			continue // 从字符串结束处继续扫描。
		} // 结束字符串跳过处理。
		word := p.identifier()                                 // 读取当前标识符。
		if word == "const" || word == "let" || word == "var" { // 仅匹配真实变量声明。
			if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 允许声明关键字与变量名之间存在注释。
			if p.identifier() == name { // 找到需要读取的常量。
				if err := p.expect('='); err != nil { // 校验当前数据或解析状态。
					return nil, fmt.Errorf("常量 %s: %w", name, err) // 返回当前分支的处理结果。
				} // 要求明确的赋值表达式。
				value, err := p.parseValue(0) // 只解析受限的字面量语法。
				if err != nil {               // 校验当前数据或解析状态。
					return nil, fmt.Errorf("常量 %s: %w", name, err) // 返回当前分支的处理结果。
				} // 为解析错误补充常量名称。
				end := p.position                     // 保存字面量结束位置以验证自动分号边界。
				if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
					return nil, err // 返回当前分支的处理结果。
				} // 忽略字面量后的注释与空白。
				if p.position < len(source) && source[p.position] != ';' && source[p.position] != '}' { // 防止只读取动态表达式的静态前缀。
					next := p.identifier()                                                                                                                                     // 检查下一条语句是否是独立声明。
					if !strings.ContainsAny(source[end:p.position], "\r\n") || !(next == "const" || next == "let" || next == "var" || next == "function" || next == "class") { // 校验当前数据或解析状态。
						return nil, fmt.Errorf("常量 %s 包含不支持的动态表达式", name) // 返回当前分支的处理结果。
					} // 拒绝拼接、成员调用和其他运算。
				} // 结束完整静态表达式检查。
				return value, nil // 返回独立静态值。
			} // 结束目标声明检查。
		} // 结束变量声明处理。
		if word == "" { // 校验当前数据或解析状态。
			p.position++ // 执行当前步骤并保留校验结果。
		} // 非标识符字符按字节跳过。
	} // 结束声明扫描。
	return nil, fmt.Errorf("脚本缺少静态常量 %s", name) // 明确报告不兼容的脚本结构。
} // 结束常量读取函数。

func (p *fishingLiteralParser) skipSpace() error { // 跳过空白及两类 JavaScript 注释。
	for p.position < len(p.source) { // 连续消费可以忽略的内容。
		if strings.ContainsRune(" \t\r\n\v\f", rune(p.source[p.position])) { // 校验当前数据或解析状态。
			p.position++ // 执行当前步骤并保留校验结果。
			continue     // 继续处理下一个字符或成员。
		} // 忽略常见空白。
		if strings.HasPrefix(p.source[p.position:], "//") { // 检查单行注释。
			end := strings.IndexByte(p.source[p.position:], '\n') // 定位该行末尾。
			if end < 0 {                                          // 校验当前数据或解析状态。
				p.position = len(p.source) // 执行当前步骤并保留校验结果。
				return nil                 // 返回当前分支的处理结果。
			} // 文件末尾注释可直接结束。
			p.position += end + 1 // 跳过注释及换行。
			continue              // 继续检查后续空白。
		} // 结束单行注释处理。
		if strings.HasPrefix(p.source[p.position:], "/*") { // 检查块注释。
			end := strings.Index(p.source[p.position+2:], "*/") // 定位块注释结尾。
			if end < 0 {                                        // 校验当前数据或解析状态。
				return fmt.Errorf("字节 %d 存在未闭合注释", p.position) // 返回当前分支的处理结果。
			} // 拒绝截断的源码。
			p.position += end + 4 // 跳过完整块注释。
			continue              // 继续检查后续空白。
		} // 结束块注释处理。
		break // 下一个字符属于有效语法。
	} // 结束空白扫描。
	return nil // 空白与注释有效。
} // 结束空白跳过函数。

func (p *fishingLiteralParser) identifier() string { // 读取静态对象键及声明用的 ASCII 标识符。
	start := p.position              // 保存单词起始位置。
	for p.position < len(p.source) { // 连续消费标识符字符。
		c := p.source[p.position]                                                                                                  // 读取当前字节。
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$' || p.position > start && c >= '0' && c <= '9') { // 校验当前数据或解析状态。
			break // 结束当前扫描循环。
		} // 限制为脚本当前使用的安全标识符语法。
		p.position++ // 前进到下一个字节。
	} // 结束标识符扫描。
	return p.source[start:p.position] // 返回原始标识符。
} // 结束标识符读取函数。

func (p *fishingLiteralParser) expect(character byte) error { // 消费指定标点并给出清晰错误。
	if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
		return err // 返回当前分支的处理结果。
	} // 标点前允许空白与注释。
	if p.position >= len(p.source) || p.source[p.position] != character { // 校验当前数据或解析状态。
		return fmt.Errorf("字节 %d 应为 %q", p.position, character) // 返回当前分支的处理结果。
	} // 阻止动态表达式混入字面量。
	p.position++ // 消费已确认的标点。
	return nil   // 指定标点匹配成功。
} // 结束标点检查函数。

func (p *fishingLiteralParser) parseValue(depth int) (any, error) { // 递归解析对象、数组、字符串及基本值。
	if depth > 64 { // 校验当前数据或解析状态。
		return nil, fmt.Errorf("静态字面量嵌套超过 64 层") // 返回当前分支的处理结果。
	} // 限制递归深度避免异常源码耗尽栈。
	if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
		return nil, err // 返回当前分支的处理结果。
	} // 跳过值前的注释和空白。
	if p.position >= len(p.source) { // 校验当前数据或解析状态。
		return nil, fmt.Errorf("脚本字面量意外结束") // 返回当前分支的处理结果。
	} // 拒绝缺失值。
	switch p.source[p.position] { // 按首字符选择安全解析器。
	case '\'', '"': // 双引号与单引号字符串都被支持。
		return p.parseString() // 返回解码后的字符串。
	case '[': // 解析数组字面量。
		p.position++      // 跳过数组开始标记。
		values := []any{} // 确保空数组序列化为数组。
		for {             // 依次读取数组成员。
			if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 成员前允许注释。
			if p.position < len(p.source) && p.source[p.position] == ']' { // 校验当前数据或解析状态。
				p.position++       // 执行当前步骤并保留校验结果。
				return values, nil // 返回当前分支的处理结果。
			} // 支持空数组与末尾逗号。
			value, err := p.parseValue(depth + 1) // 递归解析数组成员。
			if err != nil {                       // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 传播成员错误。
			values = append(values, value)        // 保留原始成员顺序。
			if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 忽略成员后的注释。
			if p.position < len(p.source) && p.source[p.position] == ']' { // 校验当前数据或解析状态。
				p.position++       // 执行当前步骤并保留校验结果。
				return values, nil // 返回当前分支的处理结果。
			} // 允许无尾逗号结束数组。
			if err := p.expect(','); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 数组成员必须使用逗号分隔。
		} // 结束数组成员解析循环。
	case '{': // 解析对象字面量。
		p.position++                                                               // 跳过对象开始标记。
		object := fishingLiteralObject{keys: []string{}, values: map[string]any{}} // 建立有序对象容器。
		for {                                                                      // 依次读取对象字段。
			if err := p.skipSpace(); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 字段前允许注释。
			if p.position < len(p.source) && p.source[p.position] == '}' { // 校验当前数据或解析状态。
				p.position++       // 执行当前步骤并保留校验结果。
				return object, nil // 返回当前分支的处理结果。
			} // 支持空对象与末尾逗号。
			key := ""                                                                                        // 保存待解析字段名。
			if p.position < len(p.source) && (p.source[p.position] == '\'' || p.source[p.position] == '"') { // 支持带引号的任意中文字段名。
				var err error              // 接收字符串解析错误。
				key, err = p.parseString() // 解码字段名。
				if err != nil {            // 校验当前数据或解析状态。
					return nil, err // 返回当前分支的处理结果。
				} // 传播字段名错误。
			} else { // 执行当前步骤并保留校验结果。
				key = p.identifier() // 执行当前步骤并保留校验结果。
			} // 兼容不带引号的简单字段名。
			if key == "" { // 校验当前数据或解析状态。
				return nil, fmt.Errorf("字节 %d 存在不支持的对象键", p.position) // 返回当前分支的处理结果。
			} // 拒绝计算属性与动态对象键。
			if err := p.expect(':'); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 字段名后必须是冒号。
			value, err := p.parseValue(depth + 1) // 递归解析字段值。
			if err != nil {                       // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 传播字段值错误。
			if _, duplicate := object.values[key]; duplicate { // 校验当前数据或解析状态。
				return nil, fmt.Errorf("字面量字段 %s 重复", key) // 返回当前分支的处理结果。
			} // 避免静态解析与脚本覆盖规则存在歧义。
			object.keys = append(object.keys, key) // 保留源码中的字段顺序。
			object.values[key] = value             // 建立按名称访问的映射。
			if err := p.skipSpace(); err != nil {  // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 忽略字段后的注释。
			if p.position < len(p.source) && p.source[p.position] == '}' { // 校验当前数据或解析状态。
				p.position++       // 执行当前步骤并保留校验结果。
				return object, nil // 返回当前分支的处理结果。
			} // 允许无尾逗号结束对象。
			if err := p.expect(','); err != nil { // 校验当前数据或解析状态。
				return nil, err // 返回当前分支的处理结果。
			} // 对象字段必须使用逗号分隔。
		} // 结束对象字段解析循环。
	default: // 处理基本字面量并拒绝函数调用等表达式。
		start := p.position                                                                                   // 保存基本值起始位置。
		for p.position < len(p.source) && !strings.ContainsRune(" \r\n\t,]}:/", rune(p.source[p.position])) { // 依次处理当前集合成员。
			p.position++ // 执行当前步骤并保留校验结果。
		} // 读取到下一个静态值边界。
		literal := p.source[start:p.position] // 取出完整基本值文本。
		switch literal {                      // 按当前值选择对应处理方式。
		case "true": // 处理当前字面量类别。
			return true, nil // 返回当前分支的处理结果。
		case "false": // 处理当前字面量类别。
			return false, nil // 返回当前分支的处理结果。
		case "null": // 处理当前字面量类别。
			return nil, nil // 返回当前分支的处理结果。
		} // 仅允许已知基本值关键字。
		number, err := strconv.ParseFloat(literal, 64)                          // 尝试解析普通数值。
		if err != nil || literal == "NaN" || strings.Contains(literal, "Inf") { // 校验当前数据或解析状态。
			return nil, fmt.Errorf("字节 %d 存在不支持的动态表达式", start) // 返回当前分支的处理结果。
		} // 拒绝变量、调用与非有限值。
		return number, nil // 返回静态数值。
	} // 结束字面量类别选择。
} // 结束递归值解析函数。

func (p *fishingLiteralParser) parseString() (string, error) { // 按 JavaScript 规则解码字符串转义。
	quote := p.source[p.position]    // 记住开头使用的引号类型。
	p.position++                     // 跳过起始引号。
	var value strings.Builder        // 累积解码后的 UTF-8 内容。
	for p.position < len(p.source) { // 扫描直到匹配的结束引号。
		current := p.source[p.position] // 获取下一字节。
		p.position++                    // 消费当前字符。
		if current == quote {           // 校验当前数据或解析状态。
			return value.String(), nil // 返回当前分支的处理结果。
		} // 返回完整解码内容。
		if current != '\\' { // 校验当前数据或解析状态。
			value.WriteByte(current) // 执行当前步骤并保留校验结果。
			continue                 // 继续处理下一个字符或成员。
		} // 普通 UTF-8 字节原样保存。
		if p.position >= len(p.source) { // 校验当前数据或解析状态。
			break // 结束当前扫描循环。
		} // 末尾反斜杠属于截断字符串。
		escaped := p.source[p.position] // 获取转义类型。
		p.position++                    // 消费转义类型字符。
		switch escaped {                // 处理常用脚本字符串转义。
		case '\n': // JavaScript 允许反斜杠换行续行。
		case '\r': // 兼容 Windows 续行。
			if p.position < len(p.source) && p.source[p.position] == '\n' { // 校验当前数据或解析状态。
				p.position++ // 执行当前步骤并保留校验结果。
			} // 同时消费回车后的换行。
		case 'n': // 处理当前字面量类别。
			value.WriteByte('\n') // 解码换行转义。
		case 'r': // 处理当前字面量类别。
			value.WriteByte('\r') // 解码回车转义。
		case 't': // 处理当前字面量类别。
			value.WriteByte('\t') // 解码制表符转义。
		case 'b': // 处理当前字面量类别。
			value.WriteByte('\b') // 解码退格转义。
		case 'f': // 处理当前字面量类别。
			value.WriteByte('\f') // 解码换页转义。
		case 'v': // 处理当前字面量类别。
			value.WriteByte('\v') // 解码垂直制表符。
		case '0': // 处理当前字面量类别。
			value.WriteByte(0) // 解码空字符转义。
		case 'x', 'u': // 支持十六进制和 Unicode 转义。
			length := 4         // Unicode 默认使用四位十六进制。
			if escaped == 'x' { // 校验当前数据或解析状态。
				length = 2 // 执行当前步骤并保留校验结果。
			} // 短十六进制转义使用两位。
			decoded, err := p.parseHex(length) // 读取固定长度的十六进制码点。
			if err != nil {                    // 校验当前数据或解析状态。
				return "", err // 返回当前分支的处理结果。
			} // 传播非法转义错误。
			if decoded >= 0xD800 && decoded <= 0xDBFF && strings.HasPrefix(p.source[p.position:], "\\u") { // 检查 Unicode 高代理项。
				p.position += 2                                 // 跳过低代理项前缀。
				low, err := p.parseHex(4)                       // 读取低代理项。
				if err != nil || low < 0xDC00 || low > 0xDFFF { // 校验当前数据或解析状态。
					return "", fmt.Errorf("无效的 Unicode 代理对") // 返回当前分支的处理结果。
				} // 拒绝不完整代理对。
				decoded = utf16.DecodeRune(decoded, low) // 合并完整的 Unicode 字符。
			} // 结束代理对处理。
			value.WriteRune(decoded) // 写入解码后的字符。
		default: // 执行当前步骤并保留校验结果。
			value.WriteByte(escaped) // 引号、反斜杠与 JavaScript 无特殊含义转义直接还原。
		} // 结束转义类型处理。
	} // 结束字符串字符扫描。
	return "", fmt.Errorf("脚本存在未闭合字符串") // 明确报告截断字符串。
} // 结束字符串解析函数。

func (p *fishingLiteralParser) parseHex(length int) (rune, error) { // 解析指定长度的十六进制转义。
	if p.position+length > len(p.source) { // 校验当前数据或解析状态。
		return 0, fmt.Errorf("脚本转义字符意外结束") // 返回当前分支的处理结果。
	} // 防止越界读取。
	number, err := strconv.ParseUint(p.source[p.position:p.position+length], 16, 32) // 解码十六进制数值。
	if err != nil {                                                                  // 校验当前数据或解析状态。
		return 0, fmt.Errorf("无效的十六进制转义: %w", err) // 返回当前分支的处理结果。
	} // 保留无效转义上下文。
	p.position += length     // 消费已确认的转义内容。
	return rune(number), nil // 返回 Unicode 码点。
} // 结束十六进制解析函数。
