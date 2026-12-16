package CDCollectionManagement // 提供采集路线冷却时间管理功能。

import (
	"auto-bgi/bgipath" // 引入记录校验和安全写回所需依赖。
	"bytes"            // 比较写入前后的原始记录内容。
	"crypto/rand"      // 为受约束目录内的临时文件生成随机名称。
	"encoding/json"    // 校验记录数组而不转换未知数值。
	"errors"           // 提取带有状态码的业务错误。
	"fmt"              // 生成中文错误和处理结果。
	"io"               // 从已打开的记录文件读取完整内容。
	"net/http"         // 定义请求错误对应的状态码。
	"os"               // 读取记录并执行同目录原子替换。
	"path/filepath"    // 校验配置目录和真实文件路径。
	"strconv"          // 将数组下标转换为记录更新路径。
	"strings"          // 规范化账户名称和路线文件名。
	"unicode"          // 拒绝账户名称中的控制字符。
	"unicode/utf8"     // 校验账户名称的文本编码。

	"auto-bgi/config"          // 获取配置的 BetterGI 安装目录。
	"github.com/tidwall/sjson" // 仅替换冷却字段并保留其他原始内容。
) // 结束依赖声明。

const routeCooldownResetTime = "1970-01-01T00:00:00.000Z" // 使用已过期时间表示冷却已重置。

type RouteCooldownFailure struct { // 描述单条路线未能重置的原因。
	Path    string `json:"path"`    // 保留发生错误的路线路径。
	Message string `json:"message"` // 提供可直接显示的中文原因。
} // 结束单条失败结构。

type RouteCooldownResult struct { // 汇总按去重路径统计的重置结果。
	Message      string                 `json:"message"`      // 描述本次操作的总体结果。
	SuccessCount int                    `json:"successCount"` // 统计匹配到记录的有效路线数。
	SkippedCount int                    `json:"skippedCount"` // 统计没有记录而无需重置的路线数。
	FailedCount  int                    `json:"failedCount"`  // 统计校验失败的路线数。
	Paths        []string               `json:"paths"`        // 返回全部成功处理的规范路径。
	SkippedPaths []string               `json:"skippedPaths"` // 返回没有匹配记录的规范路径。
	Failures     []RouteCooldownFailure `json:"failures"`     // 返回每条失败路径及其原因。
} // 结束批量结果结构。

type routeCooldownError struct { // 为请求级失败保留可映射的状态信息。
	Status  int    // 保存对应的 HTTP 状态码。
	Code    string // 保存供客户端识别的稳定错误代码。
	Message string // 保存适合用户阅读的错误说明。
	Err     error  // 保存底层错误以便日志诊断。
} // 结束请求错误结构。

func (err *routeCooldownError) Error() string { // 返回包含上下文的错误文本。
	if err.Err != nil { // 底层错误存在时同时输出诊断信息。
		return fmt.Sprintf("%s: %v", err.Message, err.Err) // 拼接中文说明与原始错误。
	} // 结束底层错误判断。
	return err.Message // 无底层错误时直接返回中文说明。
} // 结束错误文本方法。

func (err *routeCooldownError) Unwrap() error { // 支持标准错误链检查。
	return err.Err // 返回保存的底层错误。
} // 结束错误解包方法。

func newRouteCooldownError(status int, code, message string, err error) error { // 统一构造请求级业务错误。
	return &routeCooldownError{Status: status, Code: code, Message: message, Err: err} // 保留状态码、错误代码和诊断原因。
} // 结束错误构造函数。

func routeCooldownHTTPError(err error) (int, string, string) { // 为处理器提供统一的 HTTP 错误映射。
	var cooldownErr *routeCooldownError // 接收可识别的业务错误。
	if errors.As(err, &cooldownErr) {   // 优先使用业务错误提供的状态和说明。
		return cooldownErr.Status, cooldownErr.Code, cooldownErr.Message // 返回明确的错误映射。
	} // 结束业务错误判断。
	return http.StatusInternalServerError, "cooldown_storage_error", "重置路线 CD 失败" // 对未知错误使用通用服务端响应。
} // 结束 HTTP 错误映射。

func routeCooldownPathWithin(root, target string) bool { // 判断真实路径是否位于指定根目录之下。
	relative, err := filepath.Rel(root, target)                                                                                                          // 使用路径段关系避免字符串前缀误判。
	return err == nil && relative != "." && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)) // 拒绝根目录本身与越界路径。
} // 结束目录范围判断。

func resolveRouteCooldownRecord(name string) (string, error) { // 校验账户及其记录文件的真实路径。
	if name == "" || strings.TrimSpace(name) != name || !utf8.ValidString(name) || strings.ContainsAny(name, `/\`) || validateWindowsRelativePath(name) != nil { // 拒绝空名称、路径片段和 Windows 非法名称。
		return "", newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_name", "请选择合法的采集账户", nil) // 防止账户名称指向其他目录。
	} // 结束账户基本校验。
	for _, character := range name { // 逐字检查不能显示的控制字符。
		if unicode.IsControl(character) { // 控制字符不允许出现在账户名称中。
			return "", newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_name", "账户名称不能包含控制字符", nil) // 返回明确的账户错误。
		} // 结束控制字符判断。
	} // 结束账户字符检查。
	address := strings.TrimSpace(config.Cfg.BetterGIAddress) // 读取并清理配置目录的首尾空白。
	if address == "" || !filepath.IsAbs(address) {           // 禁止空配置或相对目录回退到当前工作目录。
		return "", newRouteCooldownError(http.StatusServiceUnavailable, "collection_script_unavailable", "请先配置有效的 BetterGI 绝对路径", nil) // 提示修复基础配置。
	} // 结束配置检查。
	scriptPath, err := filepath.EvalSymlinks(filepath.Join(bgipath.UserDirOrDefault(address), "JsScript", "采集cd管理")) // 解析脚本根目录的真实位置。
	if err != nil {                                                                                                  // 脚本不存在或无法访问时停止操作。
		return "", newRouteCooldownError(http.StatusServiceUnavailable, "collection_script_unavailable", "无法访问采集cd管理脚本", err) // 返回脚本不可用错误。
	} // 结束脚本目录检查。
	pathingInfo, err := os.Lstat(filepath.Join(scriptPath, "pathing")) // 直接检查根目录类型，识别 Windows 上不标记为符号链接的目录联接。
	if err != nil || !pathingInfo.IsDir() {                            // 路线根目录必须是普通目录，不能借目录联接扩大操作范围。
		return "", newRouteCooldownError(http.StatusServiceUnavailable, "collection_script_unavailable", "采集路线目录必须是普通文件夹，不能使用目录链接", err) // 在处理路线之前明确拒绝异常根目录。
	} // 结束路线根目录类型校验。
	pathingPath, err := filepath.EvalSymlinks(filepath.Join(scriptPath, "pathing")) // 校验路线根目录本身的链接目标。
	if err != nil || !routeCooldownPathWithin(scriptPath, pathingPath) {            // 禁止路线根目录链接到配置脚本目录之外。
		return "", newRouteCooldownError(http.StatusServiceUnavailable, "collection_script_unavailable", "采集路线目录不存在或真实路径超出脚本范围", err) // 拒绝不受当前脚本管理的路线根目录。
	} // 结束路线根目录范围检查。
	recordInfo, err := os.Lstat(filepath.Join(scriptPath, "record")) // 检查记录根目录，避免依赖目录联接的隐式解析行为。
	if err != nil {                                                  // 不可访问的记录目录保持原样，不创建替代目录。
		return "", newRouteCooldownError(http.StatusNotFound, "cooldown_record_not_found", "未找到采集账户记录目录", err) // 返回记录目录缺失说明。
	} // 结束记录根目录存在性检查。
	if !recordInfo.IsDir() { // 拒绝记录根目录上的符号链接和 Windows 目录联接。
		return "", newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_name", "采集记录目录必须是普通文件夹，不能使用目录链接", nil) // 保证记录根目录具有明确的存储范围。
	} // 结束记录根目录类型校验。
	recordRoot, err := filepath.EvalSymlinks(filepath.Join(scriptPath, "record")) // 解析记录根目录并检查符号链接目标。
	if err != nil {                                                               // 缺少记录目录时不创建任何记录。
		return "", newRouteCooldownError(http.StatusNotFound, "cooldown_record_not_found", "未找到采集账户记录目录", err) // 保持原有文件结构不变。
	} // 结束记录目录读取检查。
	if !routeCooldownPathWithin(scriptPath, recordRoot) { // 禁止记录目录链接到脚本目录之外。
		return "", newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_name", "采集记录目录的真实路径超出脚本范围", nil) // 拒绝越界记录目录。
	} // 结束记录根目录范围检查。
	accountInfo, err := os.Lstat(filepath.Join(recordRoot, name)) // 先检查账户目录本身，阻止通过目录联接别名写入其他账户。
	if err != nil {                                               // 账户目录不存在时不能执行重置。
		return "", newRouteCooldownError(http.StatusNotFound, "cooldown_record_not_found", "未找到所选账户的记录目录", err) // 返回账户记录缺失说明。
	} // 结束账户目录存在性检查。
	if !accountInfo.IsDir() { // 仅允许真实的账户文件夹作为写入位置。
		return "", newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_name", "账户记录目录必须是普通文件夹，不能使用目录链接", nil) // 明确拒绝跨账户目录别名。
	} // 结束账户目录类型校验。
	accountPath, err := filepath.EvalSymlinks(filepath.Join(recordRoot, name)) // 解析所选账户的真实目录。
	if err != nil {                                                            // 不存在的账户没有可供重置的记录。
		return "", newRouteCooldownError(http.StatusNotFound, "cooldown_record_not_found", "未找到所选账户的记录目录", err) // 返回账户记录不存在。
	} // 结束账户目录解析检查。
	if !routeCooldownPathWithin(recordRoot, accountPath) || !samePath(filepath.Join(recordRoot, name), accountPath) { // 防止账户目录通过链接切换到其他账户或外部目录。
		return "", newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_name", "账户记录目录的真实路径与所选账户不一致", nil) // 保证不同账户的记录目录相互隔离。
	} // 结束账户目录范围检查。
	recordPath, err := filepath.EvalSymlinks(filepath.Join(accountPath, "record.json")) // 解析最终记录文件的真实位置。
	if err != nil {                                                                     // 缺少当前格式记录时不生成或迁移旧文件。
		return "", newRouteCooldownError(http.StatusNotFound, "cooldown_record_not_found", "未找到当前账户的 record.json，请先运行采集脚本生成记录", err) // 明确说明缺少可重置文件。
	} // 结束记录文件解析检查。
	if !routeCooldownPathWithin(accountPath, recordPath) { // 防止记录文件链接到其他账户或外部目录。
		return "", newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_name", "记录文件的真实路径超出当前账户范围", nil) // 保证仅修改所选账户记录。
	} // 结束记录文件范围检查。
	return recordPath, nil // 返回经过范围校验的真实文件路径。
} // 结束账户记录路径解析。

func writeRouteCooldownRecord(recordPath string, original []byte, originalInfo os.FileInfo, updated []byte) error { // 在原文件未变化时执行同目录原子写回。
	root, err := os.OpenRoot(filepath.Dir(recordPath)) // 固定记录文件所在目录以约束后续文件操作。
	if err != nil {                                    // 无法打开目标目录时不创建临时文件。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "无法访问记录文件所在目录", err) // 返回存储访问错误。
	} // 结束目标目录打开检查。
	defer root.Close()                                                                       // 结束后释放固定目录句柄。
	temporaryName := ".route-cooldown-" + rand.Text() + ".tmp"                               // 使用随机名称避免并发临时文件重名。
	temporary, err := root.OpenFile(temporaryName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // 在固定目标目录中创建独占临时文件。
	if err != nil {                                                                          // 临时文件创建失败时原文件保持不变。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "创建 CD 记录临时文件失败", err) // 返回临时文件错误。
	} // 结束临时文件创建检查。
	defer func() { // 在任何返回路径中清理尚未替换的临时文件。
		_ = root.Chmod(temporaryName, 0o600) // 解除只读属性以兼容 Windows 的失败清理。
		_ = root.Remove(temporaryName)       // 成功替换后文件已不存在，失败时删除临时文件。
	}() // 注册临时文件清理动作。
	defer temporary.Close()                            // 异常返回时保证关闭临时文件句柄。
	if _, err = temporary.Write(updated); err != nil { // 先把全部更新内容写入临时文件。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "写入 CD 记录临时文件失败", err) // 写入失败不会触碰原文件。
	} // 结束临时内容写入检查。
	if err = temporary.Chmod(originalInfo.Mode().Perm()); err != nil { // 保留记录文件原有的读写权限。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "保留 CD 记录文件权限失败", err) // 权限设置失败时放弃替换。
	} // 结束权限复制检查。
	if err = temporary.Sync(); err != nil { // 替换前确保临时内容已经提交到文件系统。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "保存 CD 记录临时文件失败", err) // 同步失败时保留原始记录。
	} // 结束临时文件同步检查。
	if err = temporary.Close(); err != nil { // 在 Windows 替换前关闭临时文件句柄。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "关闭 CD 记录临时文件失败", err) // 关闭失败时不执行替换。
	} // 结束临时文件关闭检查。
	fileName := filepath.Base(recordPath)                                                         // 获取经过真实路径校验的记录文件名。
	currentInfo, err := root.Lstat(fileName)                                                      // 写回前检查目标身份和普通文件类型。
	if err != nil || !currentInfo.Mode().IsRegular() || !os.SameFile(originalInfo, currentInfo) { // 原文件被替换或改成链接时拒绝覆盖。
		return newRouteCooldownError(http.StatusConflict, "cooldown_record_conflict", "采集记录已变化，请刷新后重试", err) // 保留其他进程生成的新记录。
	} // 结束记录身份检查。
	current, err := root.ReadFile(fileName) // 在固定目录下重新读取最新记录内容。
	if err != nil {                         // 无法读取当前内容时无法安全判断写入冲突。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "重新读取 CD 记录失败", err) // 停止替换以保护原文件。
	} // 结束最新内容读取检查。
	if !bytes.Equal(current, original) { // 比对原始字节以识别脚本或其他进程的修改。
		return newRouteCooldownError(http.StatusConflict, "cooldown_record_conflict", "采集记录已变化，请刷新后重试", nil) // 不覆盖运行过程中产生的新数据。
	} // 结束记录内容冲突检查。
	if err = root.Rename(temporaryName, fileName); err != nil { // 通过同目录重命名一次替换完整记录。
		return newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "替换 CD 记录失败，原文件已保留", err) // 替换失败时明确原文件仍在。
	} // 结束原子替换检查。
	return nil // 记录已成功完整写回。
} // 结束记录安全写回函数。

func ResetRouteCooldown(name string, paths []string) (RouteCooldownResult, error) { // 仅重置所选账户中指定路线的冷却时间。
	result := RouteCooldownResult{Paths: []string{}, SkippedPaths: []string{}, Failures: []RouteCooldownFailure{}} // 初始化完整的空结果数组。
	if len(paths) == 0 || len(paths) > maxRouteTogglePaths {                                                       // 复用现有批量路线操作的数量上限。
		return result, newRouteCooldownError(http.StatusBadRequest, "invalid_cooldown_request", fmt.Sprintf("请选择 1 至 %d 条路线", maxRouteTogglePaths), nil) // 拒绝空选择和异常大的请求。
	} // 结束请求数量校验。
	routeToggleMutex.Lock()                             // 与路线删除和启停共用单个互斥锁以避免状态竞争。
	defer routeToggleMutex.Unlock()                     // 处理结束后释放路线操作锁。
	recordPath, err := resolveRouteCooldownRecord(name) // 校验当前账户及其真实记录路径。
	if err != nil {                                     // 请求级路径错误阻止整批处理。
		return result, err // 返回可映射为 HTTP 响应的业务错误。
	} // 结束账户路径校验。
	source, err := os.Open(recordPath) // 打开现有记录以同时获取身份和原始内容。
	if err != nil {                    // 不存在或无法访问的记录不允许写入。
		return result, newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "读取 CD 记录失败", err) // 返回记录读取失败。
	} // 结束记录打开检查。
	originalInfo, err := source.Stat()                  // 获取对应已打开文件的身份和权限。
	if err != nil || !originalInfo.Mode().IsRegular() { // 记录路径必须指向普通文件。
		source.Close()                                                                                                             // 校验失败时及时释放文件句柄。
		return result, newRouteCooldownError(http.StatusUnprocessableEntity, "invalid_cooldown_record", "CD 记录必须是普通 JSON 文件", err) // 拒绝目录和特殊文件。
	} // 结束记录类型检查。
	original, readErr := io.ReadAll(source) // 读取原始字节以保留全部未知字段和数值精度。
	closeErr := source.Close()              // 在后续写回前关闭原始文件句柄。
	if readErr != nil || closeErr != nil {  // 读取或关闭失败时不进入更新流程。
		return result, newRouteCooldownError(http.StatusInternalServerError, "cooldown_storage_error", "读取 CD 记录失败", errors.Join(readErr, closeErr)) // 汇总读取阶段错误。
	} // 结束原始内容读取检查。
	var records []json.RawMessage                                               // 使用原始消息解析数组而不转换历史数值。
	if err = json.Unmarshal(original, &records); err != nil || records == nil { // 仅接受有效 JSON 数组并拒绝空值根节点。
		return result, newRouteCooldownError(http.StatusUnprocessableEntity, "invalid_cooldown_record", "record.json 格式错误，必须是路线记录数组", err) // 坏文件保持原样且不生成替代记录。
	} // 结束记录数组校验。
	indexes := make(map[string][]int, len(records)) // 保留每个文件名对应的全部记录下标。
	for index, rawRecord := range records {         // 逐项提取文件名并保持原始数组顺序。
		var record struct { // 仅读取匹配所需字段以保留其他字段的原始表示。
			FileName string `json:"fileName"` // 保存脚本使用的含扩展名纯文件名。
		} // 结束最小记录结构。
		if err = json.Unmarshal(rawRecord, &record); err != nil || record.FileName == "" { // 拒绝不符合脚本记录形状的数组项。
			return result, newRouteCooldownError(http.StatusUnprocessableEntity, "invalid_cooldown_record", "record.json 包含无效的路线记录", err) // 任何坏记录都阻止写回以避免丢失信息。
		} // 结束单条记录校验。
		indexes[record.FileName] = append(indexes[record.FileName], index) // 同名重复记录全部加入待匹配集合。
	} // 结束记录索引构建。
	seenPaths := make(map[string]struct{}, len(paths))     // 对规范化的路线路径去重。
	selectedNames := make(map[string]struct{}, len(paths)) // 确保同名共享冷却记录只更新一次。
	for _, rawPath := range paths {                        // 按请求顺序验证并归类所有去重路径。
		pathKey := strings.ToLower(filepath.Clean(strings.TrimSpace(rawPath))) // 与现有 Windows 路线操作保持一致的去重方式。
		if _, exists := seenPaths[pathKey]; exists {                           // 重复输入不重复计数。
			continue // 跳过已经处理的路径。
		} // 结束路径重复判断。
		seenPaths[pathKey] = struct{}{}                         // 记录当前路径以阻止后续重复处理。
		targetPath, pathErr := validateRouteDeletePath(rawPath) // 复用普通路线文件及真实目录范围校验。
		if pathErr != nil {                                     // 单条非法路径不会影响其他有效路线。
			result.Failures = append(result.Failures, RouteCooldownFailure{Path: rawPath, Message: strings.ReplaceAll(strings.ReplaceAll(pathErr.Error(), "批量删除", "重置 CD"), "删除符号链接路线", "重置符号链接路线 CD")}) // 将复用校验的删除措辞改为当前操作说明。
			continue                                                                                                                                                                                     // 继续处理下一条路线路径。
		} // 结束单条路径校验。
		fileName := logicalRouteFileName(filepath.Base(targetPath)) // 去掉禁用标记后按脚本的原始文件名匹配。
		if len(indexes[fileName]) == 0 {                            // 未采集路线没有需要重置的记录。
			result.SkippedPaths = append(result.SkippedPaths, targetPath) // 将无记录路线归入跳过结果。
			continue                                                      // 不为未运行路线创建新的历史记录。
		} // 结束无记录判断。
		selectedNames[fileName] = struct{}{}            // 收集实际需要更新的共享文件名。
		result.Paths = append(result.Paths, targetPath) // 每条有效选中路径都单独计为成功。
	} // 结束全部选中路径处理。
	updated := append([]byte(nil), original...) // 复制原始字节以保留比较用的输入内容。
	for fileName := range selectedNames {       // 对每个共享文件名只执行一次更新流程。
		for _, index := range indexes[fileName] { // 更新全部同名记录而不改变数组顺序。
			updated, err = sjson.SetBytes(updated, strconv.Itoa(index)+".cdTime", routeCooldownResetTime) // 仅替换冷却字段并原样保留历史、未知字段和非匹配项。
			if err != nil {                                                                               // 更新编码失败时不写入任何部分结果。
				return result, newRouteCooldownError(http.StatusUnprocessableEntity, "invalid_cooldown_record", "更新 CD 记录内容失败", err) // 保持原文件完整不变。
			} // 结束冷却字段更新检查。
		} // 结束同名全部记录更新。
	} // 结束选中文件名更新。
	if len(selectedNames) > 0 && !bytes.Equal(updated, original) { // 无匹配或内容已经一致时避免无意义写盘。
		if err = writeRouteCooldownRecord(recordPath, original, originalInfo, updated); err != nil { // 所有字段更新完成后一次性保存。
			return RouteCooldownResult{Paths: []string{}, SkippedPaths: []string{}, Failures: []RouteCooldownFailure{}}, err // 写入失败时不返回虚假的成功结果。
		} // 结束安全写回检查。
	} // 结束必要写入判断。
	result.SuccessCount = len(result.Paths)                                                                                       // 以去重后的成功路径数统计结果。
	result.SkippedCount = len(result.SkippedPaths)                                                                                // 以去重后的未匹配路径数统计跳过结果。
	result.FailedCount = len(result.Failures)                                                                                     // 以去重后的校验失败路径数统计失败结果。
	result.Message = fmt.Sprintf("CD 重置完成：成功 %d 条，跳过 %d 条，失败 %d 条", result.SuccessCount, result.SkippedCount, result.FailedCount) // 提供完整且一致的结果汇总。
	return result, nil                                                                                                            // 返回每条选中路线的最终处理结果。
} // 结束指定路线冷却重置流程。
