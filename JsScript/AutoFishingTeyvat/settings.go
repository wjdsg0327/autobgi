package AutoFishingTeyvat // 提供钓鱼脚本已有配置实例的安全读取和局部保存。

import (
	"auto-bgi/bgipath" // 引入配置处理所需的标准库。
	"bytes"            // 处理字节顺序标记及精确保留的 JSON 数字。
	"crypto/sha256"    // 为配置组和字段定义生成并发修改校验值。
	"encoding/hex"     // 输出可传输的版本摘要。
	"encoding/json"    // 解析和序列化配置文件。
	"fmt"              // 构造可展示的错误说明。
	"io"               // 限制配置文件读取大小。
	"os"               // 读取配置并写入同目录临时文件。
	"path/filepath"    // 构造和校验配置文件路径。
	"sort"             // 为实例列表提供稳定顺序。
	"strconv"          // 校验超时和定时停止值。
	"strings"          // 校验路径、字段名及字符串值。
	"sync"             // 串行处理本模块的配置写入。
) // 完成依赖声明。

type Configuration struct { // 表示配置组中一个已有钓鱼脚本实例。
	GroupName     string          `json:"groupName"`     // 配置组文件名，不含扩展名。
	ArrayPosition int             `json:"arrayPosition"` // 实例在 projects 数组中的真实位置。
	Name          string          `json:"name"`          // 配置实例的展示名称。
	Index         json.RawMessage `json:"index"`         // 保留原配置中的实例序号。
	Status        string          `json:"status"`        // 保留原配置中的启用状态。
} // 完成实例摘要定义。

type SettingsField struct { // 保留脚本字段定义的原始顺序。
	Name    string   `json:"name,omitempty"`    // 字段名称，分隔符可为空。
	Type    string   `json:"type"`              // 表单控件类型。
	Label   string   `json:"label,omitempty"`   // 脚本提供的字段说明。
	Options []string `json:"options,omitempty"` // 枚举字段可选值。
	Default any      `json:"default,omitempty"` // 脚本默认值，仅用于展示。
} // 完成字段定义。

type SettingsData struct { // 返回当前实例设置和并发保存依据。
	GroupName     string          `json:"groupName"`     // 当前配置组名称。
	ArrayPosition int             `json:"arrayPosition"` // 当前实例的数组位置。
	Revision      string          `json:"revision"`      // 配置组与字段定义的联合摘要。
	Schema        []SettingsField `json:"schema"`        // 有序的脚本字段定义。
	Settings      map[string]any  `json:"settings"`      // 实际保存的设置，不自动填充缺省值。
} // 完成设置响应定义。

type SaveSettingsRequest struct { // 仅接受当前实例的设置增量。
	GroupName     string         `json:"groupName"`     // 指定已有配置组。
	ArrayPosition int            `json:"arrayPosition"` // 指定已有数组位置。
	Revision      string         `json:"revision"`      // 客户端读取配置时取得的版本。
	SettingsPatch map[string]any `json:"settingsPatch"` // 仅包含用户实际修改的字段。
} // 完成保存请求定义。

type SettingsError struct { // 向接口层传递明确的状态码和说明。
	Status  int    // HTTP 状态码。
	Message string // 可直接展示的中文说明。
} // 完成错误定义。

func (err *SettingsError) Error() string { // 实现标准错误接口。
	return err.Message // 返回具体错误说明。
} // 完成错误接口实现。

var settingsWriteMutex sync.Mutex   // 同一进程中的钓鱼设置保存按顺序执行。
var settingsReplaceFile = os.Rename // 非 Windows 平台使用同目录原子重命名，Windows 初始化为原生替换。

type settingsDocument struct { // 保存原文件内容以避免丢失未知字段。
	path      string                     // 实际配置组文件路径。
	raw       []byte                     // 未修改的配置组字节。
	schemaRaw []byte                     // 未修改的字段定义字节。
	group     map[string]json.RawMessage // 保留所有组级原始字段。
	projects  []json.RawMessage          // 保留其他实例的完整内容。
	project   map[string]json.RawMessage // 保留当前实例的非设置字段。
	values    map[string]json.RawMessage // 保留未知设置和精确数字。
	data      SettingsData               // 供接口使用的可编辑数据。
} // 完成内部配置文档定义。

func settingsError(status int, message string) error { // 创建可被接口识别的业务错误。
	return &SettingsError{Status: status, Message: message} // 保留状态码及具体原因。
} // 完成业务错误构造。

func settingsReadFile(path string) ([]byte, error) { // 有上限地读取用户配置文件。
	file, err := os.Open(path) // 只读打开文件。
	if err != nil {            // 处理不存在或无法访问的文件。
		return nil, err // 将系统错误交给调用者包装。
	} // 完成打开检查。
	defer file.Close()                                       // 在所有返回路径关闭文件句柄。
	const maximum = 32 << 20                                 // 限制单个配置文件不超过三十二兆字节。
	data, err := io.ReadAll(io.LimitReader(file, maximum+1)) // 多读取一字节识别超出限制的文件。
	if err != nil {                                          // 处理实际读取错误。
		return nil, err // 返回文件读取失败原因。
	} // 完成读取检查。
	if len(data) > maximum { // 拒绝异常巨大的配置文件。
		return nil, fmt.Errorf("配置文件超过大小限制：%s", filepath.Base(path)) // 给出文件名以便排查。
	} // 完成大小检查。
	return data, nil // 返回原始字节以参与版本校验。
} // 完成受限文件读取。

func settingsJSON(data []byte) []byte { // 兼容带有 UTF-8 字节顺序标记的 BGI 配置。
	return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}) // 仅移除开头标记，不改变其他内容。
} // 完成 JSON 字节预处理。

func settingsGroupPath(root, groupName string) (string, error) { // 将组名限制在配置组目录中。
	if !filepath.IsAbs(root) || strings.TrimSpace(root) == "" { // 要求调用方提供已配置的绝对目录。
		return "", settingsError(400, "尚未配置有效的 BetterGI 目录") // 阻止相对路径写入。
	} // 完成根目录校验。
	if strings.TrimSpace(groupName) == "" || groupName != strings.TrimSpace(groupName) || strings.ContainsAny(groupName, "\\/:\x00") || groupName == "." || groupName == ".." || strings.HasSuffix(groupName, ".") { // 拒绝路径穿越及 Windows 路径歧义。
		return "", settingsError(400, "配置组名称无效") // 不将非法组名用于文件访问。
	} // 完成组名校验。
	directory, err := bgipath.ResolveBetterGIUserSubpath(root, "ScriptGroup") // 使用 BGI 的既有配置组目录。
	if err != nil {
		return "", fmt.Errorf("解析配置组目录失败：%w", err)
	}
	path := filepath.Join(directory, groupName+".json")      // 组名按文件名解析而非 JSON 展示名称。
	actualDirectory, err := filepath.EvalSymlinks(directory) // 解析配置组目录的真实位置。
	if err != nil {                                          // 处理配置组目录不存在等情况。
		return "", fmt.Errorf("读取配置组目录失败：%w", err) // 提供明确读取原因。
	} // 完成目录解析检查。
	actualPath, err := filepath.EvalSymlinks(path) // 确认目标文件已存在并解析符号链接。
	if os.IsNotExist(err) {                        // 不允许保存时自动新建配置组。
		return "", settingsError(404, "配置组不存在，请重新选择") // 要求前端刷新已有实例。
	} // 完成目标不存在检查。
	if err != nil { // 处理无法访问配置文件的情况。
		return "", fmt.Errorf("读取配置组失败：%w", err) // 返回系统错误。
	} // 完成目标解析检查。
	relative, err := filepath.Rel(actualDirectory, actualPath)                                                                                                       // 校验真实目标仍位于配置组目录下。
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.Dir(relative) != "." { // 拒绝指向目录外或下级目录的链接。
		return "", settingsError(400, "配置组文件必须位于 ScriptGroup 目录中") // 防止通过链接修改其他文件。
	} // 完成真实路径检查。
	return actualPath, nil // 返回经过验证的现存配置文件路径。
} // 完成配置组路径解析。

func settingsIsFishing(project map[string]json.RawMessage) bool { // 根据稳定标识识别钓鱼脚本实例。
	var scriptType, folder string                                      // 接收实例类型和脚本目录名。
	_ = json.Unmarshal(project["type"], &scriptType)                   // 读取类型，格式不符时保持空值。
	_ = json.Unmarshal(project["folderName"], &folder)                 // 读取脚本目录，格式不符时保持空值。
	return scriptType == "Javascript" && folder == "AutoFishingTeyvat" // 仅匹配目标脚本。
} // 完成钓鱼实例识别。

func ListConfigurations(root string) ([]Configuration, error) { // 枚举已有配置组内的全部钓鱼脚本实例。
	result := make([]Configuration, 0) // 即使没有实例也返回 JSON 空数组。
	if !filepath.IsAbs(root) {         // 避免读取未配置的相对目录。
		return nil, settingsError(400, "尚未配置有效的 BetterGI 目录") // 交由页面提示配置目录。
	} // 完成根路径检查。
	directory, err := bgipath.ResolveBetterGIUserSubpath(root, "ScriptGroup") // 解析配置组目录。
	if err != nil {
		return nil, fmt.Errorf("解析配置组目录失败：%w", err)
	}
	entries, err := os.ReadDir(directory) // 获取配置组目录下的文件。
	if os.IsNotExist(err) {               // 尚无配置组属于正常空状态。
		return result, nil // 页面可引导用户进入配置组管理。
	} // 完成空目录处理。
	if err != nil { // 处理访问配置目录失败。
		return nil, fmt.Errorf("读取配置组列表失败：%w", err) // 不伪装成没有实例。
	} // 完成目录读取检查。
	for _, entry := range entries { // 按目录条目枚举配置文件。
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") { // 忽略目录与非 JSON 文件。
			continue // 继续检查下一个配置文件。
		} // 完成文件类型筛选。
		groupName := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())) // 使用文件名定位配置组。
		path, err := settingsGroupPath(root, groupName)                           // 校验文件确实位于配置目录中。
		if err != nil {                                                           // 不跳过不可读配置而导致误导性列表。
			return nil, err // 返回具体配置问题。
		} // 完成文件路径校验。
		raw, err := settingsReadFile(path) // 读取配置组内容。
		if err != nil {                    // 处理单个配置组读取失败。
			return nil, fmt.Errorf("读取配置组 %s 失败：%w", groupName, err) // 标明失败的配置组。
		} // 完成配置读取检查。
		var group struct { // 仅解析实例列表需要的项目字段。
			Projects []map[string]json.RawMessage `json:"projects"` // 保留各实例用于筛选与展示的原始值。
		} // 只解析列表展示所需的实例数组。
		if err := json.Unmarshal(settingsJSON(raw), &group); err != nil || group.Projects == nil { // 验证配置组 JSON 结构并拒绝空对象或 null。
			return nil, fmt.Errorf("配置组 %s 格式错误：缺少有效的 projects 数组", groupName) // 提醒用户修复损坏文件。
		} // 完成组结构校验。
		for position, project := range group.Projects { // 使用真实数组位置处理重复序号和同名实例。
			if !settingsIsFishing(project) { // 排除其他脚本及其他任务类型。
				continue // 保持其他实例不受影响。
			} // 完成目标实例筛选。
			item := Configuration{GroupName: groupName, ArrayPosition: position, Index: project["index"]} // 保留定位信息与原始序号。
			_ = json.Unmarshal(project["name"], &item.Name)                                               // 读取可选展示名称。
			_ = json.Unmarshal(project["status"], &item.Status)                                           // 读取可选启用状态。
			result = append(result, item)                                                                 // 加入独立可选择的实例。
		} // 完成当前配置组实例遍历。
	} // 完成全部配置组遍历。
	sort.SliceStable(result, func(left, right int) bool { // 保持配置组和位置的稳定排序。
		if result[left].GroupName == result[right].GroupName { // 同组实例按实际位置排序。
			return result[left].ArrayPosition < result[right].ArrayPosition // 避免重复序号打乱列表。
		} // 完成同组比较。
		return result[left].GroupName < result[right].GroupName // 配置组按文件名排序。
	}) // 完成列表排序。
	return result, nil // 返回可编辑的现存实例。
} // 完成配置实例列表读取。

func settingsRevision(group, schema []byte) string { // 将配置和字段定义同时纳入版本校验。
	hash := sha256.New()                     // 创建新的摘要状态。
	hash.Write(group)                        // 纳入配置组的所有原始字节。
	hash.Write([]byte{0})                    // 用 JSON 不会包含的原始零字节分隔文档。
	hash.Write(schema)                       // 纳入字段定义以检测脚本更新。
	return hex.EncodeToString(hash.Sum(nil)) // 返回固定长度版本标识。
} // 完成联合版本摘要计算。

func settingsLoadDocument(root, groupName string, arrayPosition int) (*settingsDocument, error) { // 读取完整文档并确认目标实例。
	path, err := settingsGroupPath(root, groupName) // 解析安全的已有配置组路径。
	if err != nil {                                 // 处理路径校验或文件缺失。
		return nil, err // 保留错误的状态码。
	} // 完成路径检查。
	raw, err := settingsReadFile(path) // 读取完整配置组原始字节。
	if err != nil {                    // 处理配置读取错误。
		return nil, fmt.Errorf("读取配置组失败：%w", err) // 不继续使用不完整文件。
	} // 完成配置读取检查。
	document := &settingsDocument{path: path, raw: raw}                                                 // 初始化局部更新所需的原始文档。
	if err := json.Unmarshal(settingsJSON(raw), &document.group); err != nil || document.group == nil { // 要求配置组为 JSON 对象。
		return nil, settingsError(400, "配置组格式错误") // 拒绝覆盖损坏文件。
	} // 完成组结构检查。
	if err := json.Unmarshal(document.group["projects"], &document.projects); err != nil { // 保留整个实例数组。
		return nil, settingsError(400, "配置组缺少有效的 projects 数组") // 不自动修复或创建结构。
	} // 完成项目数组检查。
	if arrayPosition < 0 || arrayPosition >= len(document.projects) { // 防止数组越界或目标实例已删除。
		return nil, settingsError(409, "目标实例已变化，请重新加载配置") // 引导前端保留草稿并重载。
	} // 完成实例位置检查。
	if err := json.Unmarshal(document.projects[arrayPosition], &document.project); err != nil || !settingsIsFishing(document.project) { // 再次核对该位置仍是钓鱼脚本。
		return nil, settingsError(409, "目标位置不再是钓鱼脚本，请重新加载配置") // 阻止写入其他脚本。
	} // 完成目标实例身份检查。
	document.values = make(map[string]json.RawMessage)                                                  // 允许尚无设置的现存实例。
	if value := document.project["jsScriptSettingsObject"]; len(value) > 0 && string(value) != "null" { // 仅解析实际存在的设置对象。
		if err := json.Unmarshal(value, &document.values); err != nil || document.values == nil { // 确认设置为对象而非数组或标量。
			return nil, settingsError(400, "钓鱼脚本设置不是有效对象") // 避免覆盖意外数据。
		} // 完成设置结构检查。
	} // 完成现有设置读取。
	schemaPath, pathErr := bgipath.ResolveBetterGIUserSubpath(root, "JsScript", "AutoFishingTeyvat", "settings.json") // 解析当前脚本字段定义路径。
	if pathErr != nil {
		return nil, fmt.Errorf("解析钓鱼字段定义路径失败：%w", pathErr)
	}
	document.schemaRaw, err = settingsReadFile(schemaPath) // 读取当前脚本字段定义。
	if os.IsNotExist(err) {                                // 识别未安装或不完整的脚本目录。
		return nil, settingsError(404, "未找到提瓦特自动钓鱼的 settings.json，请确认脚本已安装") // 给出可操作的提示。
	} // 完成脚本存在检查。
	if err != nil { // 处理字段定义读取错误。
		return nil, fmt.Errorf("读取钓鱼字段定义失败：%w", err) // 保留底层错误。
	} // 完成字段读取检查。
	document.data = SettingsData{GroupName: groupName, ArrayPosition: arrayPosition, Revision: settingsRevision(raw, document.schemaRaw), Settings: make(map[string]any)} // 构造包含版本的响应。
	if err := json.Unmarshal(settingsJSON(document.schemaRaw), &document.data.Schema); err != nil || document.data.Schema == nil {                                        // 按脚本数组顺序解析表单定义。
		return nil, settingsError(400, "钓鱼脚本字段定义格式错误") // 拒绝不可靠的动态字段定义。
	} // 完成字段结构检查。
	for name, value := range document.values { // 解码展示值，同时保留原始字节用于保存。
		decoder := json.NewDecoder(bytes.NewReader(value)) // 为每个已有设置创建解码器。
		decoder.UseNumber()                                // 防止未知整数字段丢失精度。
		var decoded any                                    // 接收 JSON 支持的任意设置值。
		if err := decoder.Decode(&decoded); err != nil {   // 验证已有设置值可以解析。
			return nil, settingsError(400, "钓鱼脚本包含无法解析的设置") // 不覆盖损坏的设置对象。
		} // 完成设置值解码检查。
		document.data.Settings[name] = decoded // 仅返回实际存储的设置。
	} // 完成已有设置解码。
	return document, nil // 返回供加载与保存共用的完整文档。
} // 完成配置文档加载。

func LoadSettings(root, groupName string, arrayPosition int) (SettingsData, error) { // 加载指定已有实例的设置。
	document, err := settingsLoadDocument(root, groupName, arrayPosition) // 读取并核对实例和字段定义。
	if err != nil {                                                       // 处理加载失败。
		return SettingsData{}, err // 返回空响应与明确错误。
	} // 完成加载检查。
	return document.data, nil // 返回原始设置及展示用字段定义。
} // 完成设置读取接口。

func settingsContains(options []string, value string) bool { // 校验枚举值是否存在。
	for _, option := range options { // 检查脚本声明的所有选项。
		if option == value { // 使用原始字符串精确匹配保存值。
			return true // 允许合法选项。
		} // 完成当前选项比较。
	} // 完成所有选项检查。
	return false // 拒绝脚本未声明的值。
} // 完成枚举校验。

func settingsValidateValue(field SettingsField, value any) error { // 按脚本字段定义检查增量类型。
	invalid := func() error { return settingsError(400, "字段 "+field.Label+" 的类型或取值无效") } // 统一生成字段级错误。
	switch field.Type {                                                                  // 使用 BGI 原生控件类型决定值格式。
	case "checkbox": // 复选开关必须保持布尔值。
		if _, ok := value.(bool); !ok { // 不接受字符串或数字模拟布尔值。
			return invalid() // 返回类型错误。
		} // 完成开关类型检查。
	case "input-text": // 文本输入必须保持字符串。
		text, ok := value.(string) // 读取请求中的字符串值。
		if !ok {                   // 拒绝非字符串输入。
			return invalid() // 返回类型错误。
		} // 完成文本类型检查。
		if field.Name == "time_out_throw" || field.Name == "time_out_whole" { // 对脚本超时参数执行额外校验。
			value, err := strconv.ParseUint(text, 10, 32)                                                    // 仅接受可供脚本使用的正整数字符串。
			if err != nil || value == 0 || strings.TrimSpace(text) != text || strings.HasPrefix(text, "+") { // 拒绝零、负数、小数、空白及溢出。
				return settingsError(400, field.Label+"必须是正整数字符串") // 保留脚本所需的字符串格式。
			} // 完成超时值检查。
		} // 完成特定文本字段校验。
	case "select": // 单选值必须是脚本声明的枚举字符串。
		text, ok := value.(string)                         // 读取枚举字符串。
		if !ok || !settingsContains(field.Options, text) { // 同时验证类型和选项范围。
			return invalid() // 拒绝未知枚举值。
		} // 完成单选检查。
	case "multi-checkbox": // 多选值必须保持字符串数组，包括空数组。
		var values []string            // 收集需要验证的全部选项。
		switch items := value.(type) { // 兼容 HTTP 解码和内部调用的数组类型。
		case []string: // 直接调用可传入字符串数组。
			values = items // 保留调用方提供的选项。
		case []any: // 标准 JSON 解码得到通用数组。
			values = make([]string, 0, len(items)) // 确保空数组不是空值。
			for _, item := range items {           // 逐项验证字符串类型。
				text, ok := item.(string) // 获取当前多选值。
				if !ok {                  // 不允许数字、对象或空值混入。
					return invalid() // 返回非法数组错误。
				} // 完成数组元素检查。
				values = append(values, text) // 收集合规字符串。
			} // 完成数组元素遍历。
		default: // 其余类型不符合 BGI 的多选格式。
			return invalid() // 不将字符串或空值隐式转成数组。
		} // 完成数组类型判断。
		if values == nil { // 拒绝会被编码为 null 的内部空切片。
			return invalid() // 提醒调用者提交明确的空数组。
		} // 完成空值检查。
		for _, item := range values { // 校验所有选择仍存在于脚本定义。
			if !settingsContains(field.Options, item) { // 不允许新增未声明选项。
				return invalid() // 返回无效选项错误。
			} // 完成当前选项检查。
		} // 完成多选枚举校验。
	default: // 未知控件和装饰类型均不可编辑。
		return settingsError(400, "该字段不支持编辑："+field.Name) // 避免写入不理解的字段类型。
	} // 完成字段类型校验。
	return nil // 表示该增量设置可以安全保存。
} // 完成单字段校验。

func settingsValidateTimer(values map[string]any, fields []SettingsField) error { // 校验定时停止的小时和分钟成对设置。
	defaults := make(map[string]any) // 收集仅用于验证的默认值。
	for _, field := range fields {   // 遍历脚本字段定义。
		defaults[field.Name] = field.Default // 不将默认值写入配置。
	} // 完成默认值收集。
	read := func(name string) any { // 读取设置的有效展示值。
		if value, exists := values[name]; exists { // 优先使用实例已保存或本次修改的值。
			return value // 返回用户实际设置。
		} // 完成现存值检查。
		return defaults[name] // 使用脚本缺省值参与校验。
	} // 完成有效值读取函数。
	hour, minute := read("time_kill_hour"), read("time_kill_minute") // 读取定时停止的两个字段。
	unset := func(value any) bool {                                  // 兼容尚未设置和明确禁用的状态。
		if value == nil { // 缺省字段不启用定时停止。
			return true // 视为未设置。
		} // 完成空值检查。
		text, ok := value.(string)               // 避免对损坏的数组或对象值执行不可比较操作。
		return ok && (text == "无" || text == "") // 仅接受明确的禁用字符串。
	} // 完成未设置状态判断。
	if unset(hour) && unset(minute) { // 两个字段均未设置时不启用定时停止。
		return nil // 允许完全关闭定时停止。
	} // 完成禁用状态检查。
	valid := func(value any, maximum int) bool { // 检查数值枚举的具体范围。
		text, ok := value.(string) // BGI 使用字符串存储时间选择。
		if !ok {                   // 拒绝其他类型。
			return false // 返回时间类型无效。
		} // 完成时间类型检查。
		number, err := strconv.Atoi(text)                                                     // 解析小时或分钟。
		return err == nil && strconv.Itoa(number) == text && number >= 0 && number <= maximum // 只允许范围内的标准十进制数值。
	} // 完成时间范围校验函数。
	if !valid(hour, 23) || !valid(minute, 59) { // 要求小时和分钟都有效。
		return settingsError(400, "定时停止的小时和分钟必须同时设置，或同时选择无") // 给出成对设置提示。
	} // 完成有效时间检查。
	return nil // 定时停止配置符合脚本规则。
} // 完成定时停止校验。

func SaveSettings(root string, request SaveSettingsRequest) (SettingsData, error) { // 对已有钓鱼实例执行局部更新。
	settingsWriteMutex.Lock()                                                             // 串行处理本模块写入，避免内部并发覆盖。
	defer settingsWriteMutex.Unlock()                                                     // 保证任何错误都会释放写锁。
	document, err := settingsLoadDocument(root, request.GroupName, request.ArrayPosition) // 保存前重新读取并核对目标实例。
	if err != nil {                                                                       // 处理当前配置已经无法读取的情况。
		return SettingsData{}, err // 不修改任何文件。
	} // 完成最新配置读取。
	if request.Revision == "" || request.Revision != document.data.Revision { // 同时检测配置组和脚本字段变化。
		return SettingsData{}, settingsError(409, "配置组或脚本字段已变化，请保留草稿并重新加载") // 向页面返回并发冲突。
	} // 完成首次版本校验。
	fields := make(map[string]SettingsField)     // 创建允许编辑的字段索引。
	for _, field := range document.data.Schema { // 保持响应中的字段顺序不变。
		if field.Name != "" && field.Type != "separator" && !strings.HasPrefix(field.Name, "show_info_title_") { // 排除分隔符和装饰标题。
			fields[field.Name] = field // 仅允许脚本声明的可编辑字段。
		} // 完成可编辑字段筛选。
	} // 完成字段索引创建。
	for name, value := range request.SettingsPatch { // 仅验证和修改用户提交的增量。
		field, exists := fields[name] // 检查字段是否仍然允许编辑。
		if !exists {                  // 拒绝未知字段或装饰字段写入。
			return SettingsData{}, settingsError(400, "不能修改未知字段或标题："+name) // 保留已有未知字段而不允许新建。
		} // 完成字段白名单检查。
		if err := settingsValidateValue(field, value); err != nil { // 校验 BGI 所需的原始数据类型。
			return SettingsData{}, err // 任一字段失败时整次保存不生效。
		} // 完成单字段验证。
		encoded, err := json.Marshal(value) // 仅序列化经过验证的修改值。
		if err != nil {                     // 防御非 JSON 值造成意外编码失败。
			return SettingsData{}, settingsError(400, "设置值无法编码："+name) // 不写入不完整数据。
		} // 完成修改值编码检查。
		document.values[name] = encoded      // 局部替换目标设置的原始 JSON 值。
		document.data.Settings[name] = value // 同步用于跨字段验证的有效设置。
	} // 完成全部增量校验和内存更新。
	if err := settingsValidateTimer(document.data.Settings, document.data.Schema); err != nil { // 校验成对生效的定时停止选项。
		return SettingsData{}, err // 拒绝不完整时间配置。
	} // 完成跨字段验证。
	if len(request.SettingsPatch) == 0 { // 没有实际修改时不触碰配置文件。
		return document.data, nil // 返回当前版本与设置。
	} // 完成空增量处理。
	document.project["jsScriptSettingsObject"], err = json.Marshal(document.values) // 更新当前实例的设置对象。
	if err != nil {                                                                 // 检查设置对象编码结果。
		return SettingsData{}, fmt.Errorf("编码脚本设置失败：%w", err) // 不写入失败结果。
	} // 完成设置编码检查。
	document.projects[request.ArrayPosition], err = json.Marshal(document.project) // 保留当前实例全部其他字段。
	if err != nil {                                                                // 检查当前实例编码结果。
		return SettingsData{}, fmt.Errorf("编码脚本实例失败：%w", err) // 保留原始文件。
	} // 完成实例编码检查。
	document.group["projects"], err = json.Marshal(document.projects) // 保留其他实例原始数据。
	if err != nil {                                                   // 检查项目数组编码结果。
		return SettingsData{}, fmt.Errorf("编码实例列表失败：%w", err) // 保留原始文件。
	} // 完成实例列表编码检查。
	output, err := json.MarshalIndent(document.group, "", "  ") // 保留全部组级未知字段并输出可读 JSON。
	if err != nil {                                             // 检查整个配置组编码结果。
		return SettingsData{}, fmt.Errorf("编码配置组失败：%w", err) // 保留原始配置。
	} // 完成配置编码检查。
	output = append(output, '\n')           // 保持配置文本的末尾换行。
	fileInfo, err := os.Stat(document.path) // 保留原配置文件权限。
	if err != nil {                         // 处理保存前文件已丢失的情况。
		return SettingsData{}, fmt.Errorf("读取配置组文件信息失败：%w", err) // 不重建已删除配置。
	} // 完成文件信息检查。
	temporary, err := os.CreateTemp(filepath.Dir(document.path), ".autofishing-*.tmp") // 在同一文件系统创建替换文件。
	if err != nil {                                                                    // 处理目录不可写等情况。
		return SettingsData{}, fmt.Errorf("创建临时配置失败：%w", err) // 原始配置保持完整。
	} // 完成临时文件创建检查。
	temporaryPath := temporary.Name()                               // 记录待清理的临时文件路径。
	defer os.Remove(temporaryPath)                                  // 无论成功或失败均清理本次临时文件。
	defer temporary.Close()                                         // 确保失败路径也会关闭文件。
	if err := temporary.Chmod(fileInfo.Mode().Perm()); err != nil { // 沿用原文件权限。
		return SettingsData{}, fmt.Errorf("设置临时配置权限失败：%w", err) // 不降低或扩大权限。
	} // 完成权限设置检查。
	if _, err := temporary.Write(output); err != nil { // 写入完整的新配置内容。
		return SettingsData{}, fmt.Errorf("写入临时配置失败：%w", err) // 原文件不受写入失败影响。
	} // 完成临时内容写入检查。
	if err := temporary.Sync(); err != nil { // 确保替换前新内容已提交给文件系统。
		return SettingsData{}, fmt.Errorf("同步临时配置失败：%w", err) // 不替换未同步的文件。
	} // 完成同步检查。
	if err := temporary.Close(); err != nil { // Windows 替换前必须释放临时文件句柄。
		return SettingsData{}, fmt.Errorf("关闭临时配置失败：%w", err) // 不继续执行替换。
	} // 完成文件关闭检查。
	latest, err := settingsLoadDocument(root, request.GroupName, request.ArrayPosition) // 紧邻替换再次读取外部程序可能修改的文件。
	if err != nil {                                                                     // 实例删除或文件损坏同样不能覆盖。
		return SettingsData{}, settingsError(409, "保存前配置发生变化，请保留草稿并重新加载") // 将无法复核的目标视为冲突。
	} // 完成最终目标读取检查。
	if latest.data.Revision != request.Revision || latest.path != document.path { // 检查内容以及符号链接目标均未变化。
		return SettingsData{}, settingsError(409, "保存前配置发生变化，请保留草稿并重新加载") // 避免覆盖外部最新修改。
	} // 完成最终版本检查。
	if err := settingsReplaceFile(temporaryPath, document.path); err != nil { // 使用同目录原子替换，Windows 使用 ReplaceFileW。
		return SettingsData{}, fmt.Errorf("替换配置组失败：%w", err) // 保留系统给出的文件占用等原因。
	} // 完成原子替换检查。
	confirmed, err := settingsLoadDocument(root, request.GroupName, request.ArrayPosition) // 保存成功后重新读取磁盘内容确认结果。
	if err != nil {                                                                        // 提示已替换但回读出现的问题。
		return SettingsData{}, fmt.Errorf("配置已保存，但回读确认失败：%w", err) // 不错误宣称保存未发生。
	} // 完成保存回读检查。
	if confirmed.data.Revision != settingsRevision(output, document.schemaRaw) { // 检测替换后又被其他程序修改的情况。
		return SettingsData{}, settingsError(409, "配置保存后又发生变化，请重新加载确认") // 保留草稿供用户对照。
	} // 完成落盘内容核验。
	return confirmed.data, nil // 返回实际落盘设置与新版本号。
} // 完成配置增量保存。
