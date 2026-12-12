package ScriptGroup // 验证配置组增量并精确保留未知 JSON 内容。

import ( // 引入原始片段验证与更新依赖。
	"bytes"                    // 比较格式规范化后的叶子 JSON。
	"encoding/json"            // 读取原始嵌套配置补丁。
	"fmt"                      // 输出明确的配置错误。
	"github.com/tidwall/gjson" // 读取保留原始数字的 JSON 值。
	"github.com/tidwall/sjson" // 按已知路径替换原始叶子片段。
	"math"                     // 验证有符号整数及有限数值。
	"net/http"                 // 区分请求参数错误。
	"regexp"                   // 限制字符串数字为原生支持的十进制格式。
	"sort"                     // 按稳定顺序应用配置字段。
	"strconv"                  // 检查字符串数字和小时。
	"strings"                  // 校验配置路径及字符串内容。
) // 完成依赖声明。

var groupNumericStringPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`) // 排除十六进制和代码字面量形式的字符串数字。

func parseGroupConfigPatch(raw json.RawMessage) (map[string]json.RawMessage, error) { // 将嵌套配置增量转为已验证的叶子路径。
	patch := make(map[string]json.RawMessage) // 初始化空补丁以兼容旧版请求。
	if len(raw) == 0 {                        // 未提供组设置时只处理原有项目保存。
		return patch, nil // 保持旧请求行为。
	} // 完成可选配置判断。
	if !gjson.ValidBytes(raw) || !gjson.ParseBytes(raw).IsObject() { // 禁止空值、数组与其他非对象补丁。
		return nil, groupSettingsError(http.StatusBadRequest, "配置组设置增量必须是 JSON 对象") // 提供结构错误说明。
	} // 完成补丁根对象检查。
	var visit func(string, json.RawMessage) error               // 声明递归检查嵌套对象的函数。
	visit = func(prefix string, object json.RawMessage) error { // 逐层展开允许的字段路径。
		var values map[string]json.RawMessage                                    // 保留每个子值的原始 JSON 数字与类型。
		if err := json.Unmarshal(object, &values); err != nil || values == nil { // 只允许白名单容器使用对象类型。
			return groupSettingsError(http.StatusBadRequest, "配置项 "+prefix+" 必须是对象") // 拒绝错误容器类型。
		} // 完成当前对象检查。
		for key, value := range values { // 检查本层实际提交的属性。
			path := key       // 根对象下直接使用属性名。
			if prefix != "" { // 嵌套对象追加父路径。
				path = prefix + "." + key // 构造受控的配置路径。
			} // 完成路径构造。
			if strings.ContainsAny(key, ".\\") || key == "" { // 禁止通过属性名注入 JSON 路径。
				return groupSettingsError(http.StatusBadRequest, "配置项名称无效："+path) // 不解释客户端自造的路径语法。
			} // 完成路径属性校验。
			if _, exists := groupSettingRules[path]; exists { // 仅收集明确允许的叶子字段。
				patch[path] = value // 保留实际提交的 JSON 片段。
				continue            // 已知叶子交由类型校验处理。
			} // 完成字段白名单匹配。
			knownContainer := false                    // 记录该路径是否为已知字段的父对象。
			for candidate := range groupSettingRules { // 验证层级是否属于白名单结构。
				if strings.HasPrefix(candidate, path+".") { // 找到已知后代字段即可接受容器。
					knownContainer = true // 标记允许的配置对象。
					break                 // 无需继续查找后代。
				} // 完成后代路径检查。
			} // 完成已知容器查找。
			if !knownContainer { // 不允许客户端增写任何未知配置字段。
				return groupSettingsError(http.StatusBadRequest, "不支持修改配置项："+path) // 文件中原有未知字段仍保持原样。
			} // 完成未知字段拒绝。
			if err := visit(path, value); err != nil { // 对已知父对象继续验证。
				return err // 任意结构错误使整次请求失败。
			} // 完成嵌套对象递归验证。
		} // 完成本层字段遍历。
		return nil // 当前对象结构有效。
	} // 完成递归补丁解析定义。
	if err := visit("", raw); err != nil { // 从配置根开始验证整个请求。
		return nil, err // 不返回部分有效的补丁。
	} // 完成配置增量结构校验。
	return patch, nil // 返回完整叶子补丁。
} // 完成配置增量解析。

func sameGroupConfigValue(left, right []byte) bool { // 判断格式变化之外的叶子内容是否保持一致。
	var first, second bytes.Buffer                                                // 分别规范化两个 JSON 片段。
	if json.Compact(&first, left) != nil || json.Compact(&second, right) != nil { // 缺失值与无效片段视为不相同。
		return false // 新值仍须进行完整验证。
	} // 完成 JSON 片段格式检查。
	return bytes.Equal(first.Bytes(), second.Bytes()) // 保留未修改的历史异常值。
} // 完成原始叶子比较。

func validateGroupConfigValue(path string, raw json.RawMessage) error { // 对真实修改过的已知字段执行原生类型与范围校验。
	rule := groupSettingRules[path]         // 取得前后端一致的白名单规则。
	value := gjson.ParseBytes(raw)          // 避免通过浮点反序列化改变原始内容。
	invalid := func(message string) error { // 为当前字段创建统一中文错误。
		return groupSettingsError(http.StatusBadRequest, rule.label+message) // 将校验失败作为请求错误返回。
	} // 完成错误创建函数。
	if value.Type == gjson.Null && rule.nullable { // 明确可空的字段支持清空。
		return nil // 保留 JSON null 语义。
	} // 完成字段可空判断。
	validType := (rule.kind == "boolean" && (value.Type == gjson.True || value.Type == gjson.False)) || (rule.kind == "string" && value.Type == gjson.String) || (rule.kind == "number" && value.Type == gjson.Number) // 严格保持原生 JSON 类型。
	if !validType {                                                                                                                                                                                                    // 拒绝字符串数字冒充数值等错误类型。
		return invalid("的值类型不正确") // 提示修正表单值类型。
	} // 完成原始字段类型检查。
	if len(rule.options) > 0 { // 固定枚举只接受原生支持的值。
		matched := false                      // 记录是否匹配枚举值。
		for _, option := range rule.options { // 比较枚举的原始标量值。
			candidate := gjson.Parse(option)                                                                                                                                                                                    // 解析规则中的枚举标量。
			if (value.Type == gjson.Number && candidate.Type == gjson.Number && value.Float() == candidate.Float()) || (value.Type == gjson.String && candidate.Type == gjson.String && value.String() == candidate.String()) { // 保持枚举数字和字符串严格区分。
				matched = true // 标记有效枚举选择。
				break          // 停止重复比较。
			} // 完成单项枚举比较。
		} // 完成固定选项遍历。
		if !matched { // 拒绝未知或类型错误的枚举值。
			return invalid("不是有效选项") // 动态战斗策略未配置固定枚举限制。
		} // 完成枚举匹配检查。
	} // 完成固定枚举验证。
	if rule.kind == "number" { // 验证原生数值字段。
		number := value.Float()                          // 获取待验证数值。
		if math.IsNaN(number) || math.IsInf(number, 0) { // 拒绝溢出导致的非有限数字。
			return invalid("必须是有限数字") // 不保存不可执行的数值。
		} // 完成数值有效性检查。
		if rule.integer && (math.Trunc(number) != number || number < math.MinInt32 || number > math.MaxInt32) { // 与 BetterGI 有符号整数宽度一致。
			return invalid("必须是有效的整数") // 拒绝小数及整数溢出。
		} // 完成整数规则检查。
		if rule.hasMinimum && number < rule.minimum { // 检查配置项自己的有效下界。
			return invalid(fmt.Sprintf("不能小于 %g", rule.minimum)) // 明确提示最小值。
		} // 完成最小值检查。
		if rule.hasMaximum && number > rule.maximum { // 检查配置项自己的有效上界。
			return invalid(fmt.Sprintf("不能大于 %g", rule.maximum)) // 明确提示最大值。
		} // 完成最大值检查。
	} // 完成数值类型规则。
	if rule.numericString && value.String() != "" { // 字符串间隔允许明确留空。
		text := strings.TrimSpace(value.String())                                                                                               // 只忽略数字两端空白而不接受纯空白。
		number, err := strconv.ParseFloat(text, 64)                                                                                             // 仅用于校验而不改变序列化类型。
		if !groupNumericStringPattern.MatchString(text) || err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number < rule.minimum { // 拒绝非十进制格式、负数、无效文本及无限值。
			return invalid("请填写非负数字或留空") // 提供适合字符串数值的中文提示。
		} // 完成字符串数字验证。
	} // 完成可空数字字符串检查。
	if rule.hourString && value.String() != "" { // 单小时字符串允许留空禁用。
		hour := value.String()                                                                                                   // 保留原始小时表示。
		number, err := strconv.Atoi(hour)                                                                                        // 检查整数小时内容。
		if err != nil || len(hour) < 1 || len(hour) > 2 || strings.Trim(hour, "0123456789") != "" || number < 0 || number > 23 { // 只允许零到二十三点的一至两位数字。
			return invalid("请填写 0–23 的小时，或留空") // 拒绝复合时间表达式。
		} // 完成小时字符串规则检查。
	} // 完成小时配置校验。
	return nil // 当前叶子符合完整字段规则。
} // 完成配置叶子验证。

func applyGroupConfigPatch(data []byte, patch map[string]json.RawMessage) ([]byte, error) { // 以叶子粒度更新原始配置对象。
	paths := make([]string, 0, len(patch)) // 收集路径以保证稳定的应用顺序。
	for path := range patch {              // 枚举已通过白名单的路径。
		paths = append(paths, path) // 加入待应用字段。
	} // 完成字段路径收集。
	sort.Strings(paths)              // 保持输出在重复调用间可预测。
	changed := make(map[string]bool) // 记录真实修改以限制关联校验范围。
	for _, path := range paths {     // 逐个更新允许修改的配置叶子。
		value := patch[path]                                                               // 读取客户端实际提交的原始 JSON。
		if sameGroupConfigValue([]byte(gjson.GetBytes(data, "config."+path).Raw), value) { // 原样提交历史字段时不执行新版本限制。
			continue // 不修改未知旧值或无关配置。
		} // 完成未变字段筛选。
		if err := validateGroupConfigValue(path, value); err != nil { // 先验证字段再修改内存 JSON。
			return nil, err // 任一错误使整次组配置保存失败。
		} // 完成叶子字段校验。
		parts := strings.Split(path, ".")             // 获取配置中的父对象层级。
		for index := 1; index < len(parts); index++ { // 保留已有非对象的异常历史容器。
			parent := gjson.GetBytes(data, "config."+strings.Join(parts[:index], ".")) // 读取当前修改会经过的父节点。
			if parent.Exists() && parent.Type != gjson.Null && !parent.IsObject() {    // 禁止通过局部补丁覆盖整个异常父值。
				return nil, groupSettingsError(http.StatusBadRequest, "配置项 "+strings.Join(parts[:index], ".")+" 必须是对象") // 保留原始异常数据供用户处理。
			} // 完成父对象类型检查。
		} // 完成全部父对象检查。
		var err error                                              // 接收原始 JSON 更新错误。
		data, err = sjson.SetRawBytes(data, "config."+path, value) // 仅替换已验证叶子并保留所有其他原始片段。
		if err != nil {                                            // 检查本次内存修改结果。
			return nil, fmt.Errorf("更新配置项失败：%w", err) // 原始磁盘文件保持不变。
		} // 完成局部 JSON 更新检查。
		changed[path] = true // 后续仅验证与此字段有关的约束。
	} // 完成所有配置叶子应用。
	if err := validateGroupConfigRelations(data, changed); err != nil { // 校验本次编辑影响的跨字段规则。
		return nil, err // 关联错误也阻止脚本的部分保存。
	} // 完成关联配置验证。
	return data, nil // 返回完整且保留未知数据的配置。
} // 完成配置组增量合并。

func validateGroupConfigRelations(data []byte, changed map[string]bool) error { // 只验证本次修改相关的原生字段约束。
	read := func(path string) gjson.Result { // 提供缺失字段的原生有效值。
		value := gjson.GetBytes(data, "config."+path) // 优先读取已有或本次修改的值。
		if !value.Exists() {                          // 旧配置缺失字段时使用规则默认值。
			return gjson.Parse(groupSettingRules[path].defaultJSON) // 不将显示默认值自动写入磁盘。
		} // 完成缺省值判断。
		return value // 返回现有字段的真实值。
	} // 完成有效配置读取函数。
	checks := []struct { // 定义本次需要检查的二元数值关系。
		left    string // 保存关系左侧字段路径。
		right   string // 保存关系右侧字段路径。
		strict  bool   // 标记左侧是否必须严格小于右侧。
		message string // 保存对应的中文错误提示。
	}{ // 集中声明数值间的原生约束。
		{"pathingConfig.taskCycleConfig.index", "pathingConfig.taskCycleConfig.cycle", false, "执行序号不能大于周期天数"}, // 执行日不得超出周期。
		{"pathingConfig.approachStopDistance", "pathingConfig.distance", false, "接近停车距离不能大于赶路临界距离"},           // 接近停车距离不得超出临界距离。
		{"pathingConfig.distance", "pathingConfig.mwkJumpFlyDistance", true, "跳飞启用距离必须大于赶路临界距离"},              // 跳飞距离必须严格大于赶路临界距离。
	} // 完成关联数值规则定义。
	for _, check := range checks { // 逐项验证相关数值约束。
		if !changed[check.left] && !changed[check.right] { // 无关的历史异常不得阻止本次保存。
			continue // 保留未修改的关联配置。
		} // 完成关联变化判断。
		left, right := read(check.left), read(check.right)                                                                                                                                                             // 获取合并后的有效数值。
		if left.Type != gjson.Number || right.Type != gjson.Number || math.IsInf(left.Float(), 0) || math.IsInf(right.Float(), 0) || left.Float() > right.Float() || (check.strict && left.Float() == right.Float()) { // 拒绝错误类型、溢出或矛盾数值。
			return groupSettingsError(http.StatusBadRequest, check.message) // 返回最直接的中文关联错误。
		} // 完成单个数值关系检查。
	} // 完成全部关联数值验证。
	rotate := "pathingConfig.autoFightConfig.finishDetectConfig.rotateFindEnemyEnabled"                         // 定义旋转寻敌互斥字段。
	skip := "pathingConfig.autoFightConfig.finishDetectConfig.skipFightEndCheckWhenEnemyVisible"                // 定义可见敌人跳过检查字段。
	if (changed[rotate] || changed[skip]) && read(rotate).Type == gjson.True && read(skip).Type == gjson.True { // 防止绕过表单提交同时开启的互斥开关。
		return groupSettingsError(http.StatusBadRequest, "敌人可见时跳过检查与旋转寻找敌人不能同时开启") // 保持原生互斥行为。
	} // 完成战斗结束检测互斥验证。
	return nil // 所有受本次修改影响的规则均有效。
} // 完成关联字段验证。
