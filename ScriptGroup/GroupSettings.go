package ScriptGroup // 提供配置组设置的安全读取与原子保存。

import (
	"auto-bgi/bgipath"          // 引入文件处理、增量 JSON 与接口依赖。
	"auto-bgi/config"           // 获取当前 BetterGI 安装目录。
	"auto-bgi/genshin/workflow" // 调用原生编排节点合并及引用保护。
	"bytes"                     // 比较完整文件及规范化叶子值。
	"crypto/sha256"             // 计算配置组内容版本。
	"encoding/hex"              // 输出可传输的版本字符串。
	"errors"                    // 区分接口错误与系统错误。
	"fmt"                       // 构建字段路径和中文错误。
	"github.com/gin-gonic/gin"  // 输出接口响应。
	"github.com/tidwall/gjson"  // 读取配置原始 JSON 片段。
	"github.com/tidwall/sjson"  // 仅更新目标 JSON 叶子。
	"io/fs"                     // 遍历本地战斗策略文件。
	"net/http"                  // 使用标准接口状态码。
	"os"                        // 读写并替换配置文件。
	"path/filepath"             // 规范化并验证磁盘路径。
	"sort"                      // 保持补丁与选项顺序稳定。
	"strings"                   // 检查路径与设置字段。
) // 完成依赖声明。

var groupSettingsReplaceFile = os.Rename // Windows 初始化时替换为原生文件替换实现。

type groupSettingsAPIError struct { // 保存可直接映射到接口的错误信息。
	status  int    // 区分参数错误、文件缺失及版本冲突。
	message string // 提供中文错误说明。
} // 完成接口错误定义。

func (err *groupSettingsAPIError) Error() string { // 实现标准错误接口。
	return err.message // 返回用户可读的说明。
} // 完成错误文本读取。

func groupSettingsError(status int, message string) error { // 创建带状态码的业务错误。
	return &groupSettingsAPIError{status: status, message: message} // 保留原始错误分类。
} // 完成业务错误创建。

func writeGroupSettingsError(c *gin.Context, err error) { // 保持原有配置组接口错误结构。
	status := http.StatusInternalServerError // 默认将磁盘等系统错误标记为服务端错误。
	var apiError *groupSettingsAPIError      // 准备识别显式业务错误。
	if errors.As(err, &apiError) {           // 读取校验或版本冲突状态码。
		status = apiError.status // 使用对应接口状态。
	} // 完成错误分类。
	c.JSON(status, gin.H{"status": "error", "msg": err.Error()}) // 返回兼容的中文错误响应。
} // 完成错误输出。

func groupDocumentRevision(data []byte) string { // 按完整原始文件计算版本。
	digest := sha256.Sum256(data)        // 同时检测脚本、配置及未知字段的外部修改。
	return hex.EncodeToString(digest[:]) // 输出稳定的十六进制版本。
} // 完成配置版本计算。

func groupPathContained(root, target string) bool { // 验证目标仍位于预期根目录中。
	relative, err := filepath.Rel(root, target)                                                                                                            // 使用平台感知的相对路径比较。
	return err == nil && relative != "." && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) // 排除根目录自身及所有越界形式。
} // 完成路径范围检查。

func resolveGroupDocumentPath(bgiRoot, groupName string) (string, error) { // 允许已有嵌套配置组并阻止路径逃逸。
	if strings.TrimSpace(groupName) == "" { // 拒绝空配置组名称。
		return "", groupSettingsError(http.StatusBadRequest, "配置组名称不能为空") // 提示缺失的目标名称。
	} // 完成名称非空检查。
	normalized := strings.ReplaceAll(groupName, "\\", "/")                                                           // 同时识别 Windows 与网页路径分隔符。
	if strings.ContainsAny(normalized, ":\x00") || strings.HasPrefix(normalized, "/") || filepath.IsAbs(groupName) { // 拒绝绝对路径、盘符及零字符。
		return "", groupSettingsError(http.StatusBadRequest, "配置组路径无效") // 不访问请求中的外部位置。
	} // 完成绝对路径检查。
	for _, segment := range strings.Split(normalized, "/") { // 验证路径的每一个目录或文件名段。
		if segment == "" || segment == "." || segment == ".." || strings.ContainsAny(segment, `*?"<>|`) || strings.TrimRight(segment, ". ") != segment { // 拒绝父目录与 Windows 路径别名。
			return "", groupSettingsError(http.StatusBadRequest, "配置组路径无效") // 保留合法的子目录路径。
		} // 完成单段路径检查。
	} // 完成路径分段校验。
	root, err := filepath.Abs(filepath.Join(bgipath.UserDirOrDefault(bgiRoot), "ScriptGroup")) // 解析安装目录内配置组根目录。
	if err != nil {                                                                            // 检查配置目录是否可解析。
		return "", fmt.Errorf("解析配置组目录失败：%w", err) // 返回明确的目录错误。
	} // 完成根目录绝对化。
	target := filepath.Join(root, filepath.FromSlash(normalized)+".json") // 仅定位现有 JSON 配置组。
	if !groupPathContained(root, target) {                                // 再次检查规范化路径范围。
		return "", groupSettingsError(http.StatusBadRequest, "配置组路径超出允许目录") // 阻止访问配置组目录之外。
	} // 完成词法范围检查。
	realRoot, err := filepath.EvalSymlinks(root) // 解析根目录可能存在的系统目录链接。
	if err != nil {                              // 处理目录不存在或不可访问。
		return "", groupDocumentReadError(err) // 使用一致的文件错误分类。
	} // 完成真实根目录解析。
	parent := filepath.Dir(target)                   // 记录配置组软链接所在的直接父目录。
	realParent, err := filepath.EvalSymlinks(parent) // 解析父目录链接但不跟随配置文件本身的软链接。
	if err != nil {                                  // 处理配置组父目录不可访问的情况。
		return "", groupDocumentReadError(err) // 返回一致的目录读取错误。
	} // 完成父目录解析。
	if filepath.Clean(realParent) != filepath.Clean(realRoot) && !groupPathContained(realRoot, realParent) { // 顶层文件的直接父目录允许等于配置组根目录，嵌套目录仍必须位于根目录内。
		return "", groupSettingsError(http.StatusBadRequest, "配置组目录链接超出允许目录") // 阻止通过中间目录链接逃逸到任意位置。
	} // 完成父目录范围检查。
	linkInfo, err := os.Lstat(target) // 只检查配置文件入口自身是否为软链接。
	if err != nil {                   // 处理文件不存在或链接断开的情况。
		return "", groupDocumentReadError(err) // 保留软链接断开时的缺失语义。
	} // 完成配置文件入口检查。
	realTarget, err := filepath.EvalSymlinks(target) // 解析目标与所有父目录的链接。
	if err != nil {                                  // 处理配置组已经被删除等情况。
		return "", groupDocumentReadError(err) // 不创建不存在的配置组。
	} // 完成真实目标解析。
	finalTargetIsLink := linkInfo.Mode()&os.ModeSymlink != 0 || filepath.Clean(target) != filepath.Clean(realTarget) // 同时兼容 Windows 重解析点未标记为标准软链接的情况。
	if !groupPathContained(realRoot, realTarget) && !finalTargetIsLink {                                             // 允许文件入口软链接指向外置配置，但拒绝普通路径越界。
		return "", groupSettingsError(http.StatusBadRequest, "配置组链接超出允许目录") // 拒绝链接越界访问。
	} // 完成链接范围检查。
	return realTarget, nil // 返回经过验证的真实目标路径。
} // 完成安全配置路径解析。

func groupDocumentReadError(err error) error { // 将常见文件错误映射为业务错误。
	if errors.Is(err, os.ErrNotExist) { // 配置组不存在属于目标缺失。
		return groupSettingsError(http.StatusNotFound, "配置组不存在") // 使用缺失资源状态码。
	} // 完成文件不存在判断。
	return fmt.Errorf("读取配置组失败：%w", err) // 保留其他文件系统错误。
} // 完成读取错误转换。

func readGroupDocument(bgiRoot, groupName string) (string, []byte, error) { // 从安全路径读取合法配置组对象。
	path, err := resolveGroupDocumentPath(bgiRoot, groupName) // 校验并定位目标现有文件。
	if err != nil {                                           // 检查名称、路径与链接安全性。
		return "", nil, err // 不访问无效目标。
	} // 完成路径检查。
	data, err := os.ReadFile(path) // 读取完整原始 JSON 用于精确保留与版本计算。
	if err != nil {                // 检查磁盘读取结果。
		return "", nil, groupDocumentReadError(err) // 返回统一的文件错误。
	} // 完成原始文件读取。
	if !gjson.ValidBytes(data) || !gjson.ParseBytes(data).IsObject() { // 避免将损坏文件隐式修复并覆盖。
		return "", nil, groupSettingsError(http.StatusBadRequest, "配置组文件不是有效的 JSON 对象") // 要求先修复原始配置。
	} // 完成原始 JSON 校验。
	for _, field := range []string{"config", "projects"} { // 检查影响安全增量修改的容器类型。
		value := gjson.GetBytes(data, field)                                                                                                       // 保留缺失或空容器的向后兼容。
		if value.Exists() && value.Type != gjson.Null && ((field == "config" && !value.IsObject()) || (field == "projects" && !value.IsArray())) { // 拒绝错误类型的容器。
			return "", nil, groupSettingsError(http.StatusBadRequest, "配置组中的 "+field+" 格式无效") // 不覆盖异常历史结构。
		} // 完成容器类型判断。
	} // 完成原始容器检查。
	return path, data, nil // 返回安全路径及未重新序列化的内容。
} // 完成配置组文档读取。

func groupJSONPathKey(key string) string { // 转义用户脚本设置键中的路径元字符。
	return strings.NewReplacer("\\", "\\\\", ".", "\\.", ":", "\\:", "*", "\\*", "?", "\\?").Replace(key) // 确保设置名称始终作为单一属性。
} // 完成 JSON 属性路径转义。

func updateGroupProjects(data []byte, projects []map[string]interface{}) ([]byte, error) { // 保持既有脚本更新语义并检查每次修改错误。
	var err error                      // 统一捕获 JSON 局部更新失败。
	for _, project := range projects { // 按请求顺序处理项目修改。
		index, exists := project["index"] // 读取原有项目标识。
		if !exists {                      // 兼容旧接口跳过缺失索引的项目。
			continue // 不创建无法确定身份的脚本。
		} // 完成项目索引存在检查。
		arrayIndex := -1               // 默认将未匹配项目作为新增项目。
		switch value := index.(type) { // 支持 HTTP 数值和内部调用的整数。
		case float64: // JSON 请求数字默认解码为浮点类型。
			arrayIndex = findProjectArrayIndex(data, int(value)) // 按最新内存文档查找防止重复追加。
		case int: // 测试及内部调用保留整数类型。
			arrayIndex = findProjectArrayIndex(data, value) // 查找项目当前数组位置。
		default: // 保持旧接口对非数值索引的处理。
			continue // 跳过无效项目标识。
		} // 完成项目索引匹配。
		if arrayIndex < 0 { // 原文件不存在该项目时执行兼容追加。
			data, err = appendProjectBytes(data, project) // 仅修改项目数组原始片段。
			if err != nil {                               // 检查追加操作结果。
				return nil, fmt.Errorf("追加项目失败：%w", err) // 不写入任何部分结果。
			} // 完成追加结果检查。
			continue // 新项目已完整处理。
		} // 完成新增项目分支。
		base := fmt.Sprintf("projects.%d", arrayIndex)                                                                                 // 定位已存在的项目。
		for _, field := range []string{"name", "folderName", "index", "type", "status", "schedule", "runNum", "allowJsNotification"} { // 保持原有可编辑属性白名单。
			if value, exists := project[field]; exists { // 仅更新请求实际携带的项目字段。
				data, err = sjson.SetBytes(data, base+"."+field, value) // 保留项目的其他未知属性。
				if err != nil {                                         // 不忽略局部更新失败。
					return nil, fmt.Errorf("更新项目失败：%w", err) // 放弃整次文件保存。
				} // 完成项目字段更新检查。
			} // 完成项目字段存在判断。
		} // 完成项目基础属性更新。
		if settings, ok := project["jsScriptSettingsObject"].(map[string]interface{}); ok { // 保持脚本设置的原有增量合并行为。
			for key, value := range settings { // 更新实际提交的脚本设置值。
				data, err = sjson.SetBytes(data, base+".jsScriptSettingsObject."+groupJSONPathKey(key), value) // 防止键中的点被解释为嵌套路径。
				if err != nil {                                                                                // 检查脚本设置更新结果。
					return nil, fmt.Errorf("更新脚本设置失败：%w", err) // 原文件保持不变。
				} // 完成脚本设置更新检查。
			} // 完成脚本设置增量遍历。
		} // 完成脚本设置对象检查。
	} // 完成所有项目内存修改。
	return data, nil // 返回完整待保存 JSON。
} // 完成原有脚本保存逻辑抽取。

func saveGroupDocument(bgiRoot string, request SaveProjectSettingsRequest) (string, error) { // 将组设置与脚本合并为一次可回滚的文件替换。
	workflow.MutationMu.Lock()                                           // 保护组保存、删除以及对本地资源的引用检查。
	defer workflow.MutationMu.Unlock()                                   // 确保任何失败分支释放锁。
	path, original, err := readGroupDocument(bgiRoot, request.GroupName) // 保存前重新读取最新原文件。
	if err != nil {                                                      // 无效配置或路径不得参与写入。
		return "", err // 返回具体读取错误。
	} // 完成保存目标读取。
	revision := groupDocumentRevision(original)         // 记录本次读取的真实内容版本。
	patch, err := parseGroupConfigPatch(request.Config) // 校验组配置增量结构和白名单。
	if err != nil {                                     // 任意无效增量都不得触碰原文件。
		return "", err // 返回请求校验错误。
	} // 完成组配置增量解析。
	if ((len(patch) > 0 || request.ProjectSequence != nil) && request.Revision == "") || (request.Revision != "" && request.Revision != revision) { // 变更节点顺序或组设置必须携带读取版本。
		return "", groupSettingsError(http.StatusConflict, "配置组已发生变化，请保留草稿并重新加载后保存") // 不覆盖任何外部修改。
	} // 完成首次版本检查。
	updated, err := applyGroupConfigPatch(original, patch) // 只校验和写入实际发生变化的配置叶子。
	if err != nil {                                        // 配置失败时脚本也不得部分保存。
		return "", err // 返回字段与关联规则错误。
	} // 完成组配置内存合并。
	if request.ProjectSequence != nil { // 编排页按原下标合并节点与未知字段。
		if len(request.Projects) > 0 {
			return "", groupSettingsError(http.StatusBadRequest, "请使用单一的项目编辑方式")
		}
		sequence, sequenceErr := workflow.BuildSequence(bgiRoot, []byte(gjson.GetBytes(original, "projects").Raw), request.ProjectSequence)
		if sequenceErr != nil {
			return "", groupSettingsError(http.StatusBadRequest, sequenceErr.Error())
		}
		updated, err = sjson.SetRawBytes(updated, "projects", sequence)
	} else { // 保留现有配置组工作台的项目补丁行为。
		updated, err = updateGroupProjects(updated, request.Projects)
	}
	if err != nil { // 检查项目更新是否成功。
		return "", err // 放弃所有尚未落盘的修改。
	} // 完成项目内存合并。
	if bytes.Equal(original, updated) { // 无实际变化时避免触发外部文件观察器。
		return revision, nil // 返回现有版本而不重写文件。
	} // 完成空保存处理。
	info, err := os.Stat(path) // 读取原文件权限以保持替换属性。
	if err != nil {            // 目标被删除或无法访问时终止保存。
		return "", groupDocumentReadError(err) // 不重建缺失目标。
	} // 完成文件属性读取。
	temporary, err := os.CreateTemp(filepath.Dir(path), ".autobgi-group-*.tmp") // 同目录创建完整的新内容文件。
	if err != nil {                                                             // 处理磁盘或权限错误。
		return "", fmt.Errorf("创建临时配置失败：%w", err) // 保留原配置。
	} // 完成临时文件创建检查。
	defer os.Remove(temporary.Name())                           // 清理保存失败或替换后的临时路径。
	defer temporary.Close()                                     // 确保失败时释放文件句柄。
	if err := temporary.Chmod(info.Mode().Perm()); err != nil { // 保留原文件读写权限。
		return "", fmt.Errorf("设置临时配置权限失败：%w", err) // 不继续写入异常临时文件。
	} // 完成临时权限设置。
	if _, err := temporary.Write(updated); err != nil { // 一次写入完整合并结果。
		return "", fmt.Errorf("写入临时配置失败：%w", err) // 原始文件不受影响。
	} // 完成临时内容写入。
	if err := temporary.Sync(); err != nil { // 在替换前提交文件内容。
		return "", fmt.Errorf("同步临时配置失败：%w", err) // 不替换未同步文件。
	} // 完成文件同步检查。
	if err := temporary.Close(); err != nil { // Windows 替换前释放临时文件句柄。
		return "", fmt.Errorf("关闭临时配置失败：%w", err) // 不继续失败的保存。
	} // 完成临时文件关闭。
	latestPath, latest, err := readGroupDocument(bgiRoot, request.GroupName)           // 落盘前复核外部程序与链接变动。
	if err != nil || latestPath != path || groupDocumentRevision(latest) != revision { // 防止长时间验证期间发生修改。
		return "", groupSettingsError(http.StatusConflict, "保存前配置组发生变化，请保留草稿并重新加载") // 原始目标与草稿均保留。
	} // 完成最终版本检查。
	if err := groupSettingsReplaceFile(temporary.Name(), path); err != nil { // 使用平台适配的同目录原子替换。
		return "", fmt.Errorf("保存配置组失败：%w", err) // 文件占用等错误不会截断原配置。
	} // 完成原子替换检查。
	return groupDocumentRevision(updated), nil // 返回实际提交的新内容版本。
} // 完成统一配置组保存。

func GetGroupConfigOptions(c *gin.Context) { // 为组设置表单提供本地战斗策略选项。
	options := []string{"根据队伍自动选择", "自动连招（实验）"}                                               // 保留 BetterGI 自带的两个策略选项。
	root := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "AutoFight")  // 使用当前安装目录内的策略存储位置。
	local := make([]string, 0)                                                                // 收集递归发现的本地策略名称。
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error { // 遍历策略目录且不跟随目录符号链接。
		if walkErr != nil { // 允许首次使用时尚未创建策略目录。
			if path == root && errors.Is(walkErr, os.ErrNotExist) { // 只有根目录缺失属于正常空列表。
				return nil // 继续返回内置选项。
			} // 完成可忽略目录缺失判断。
			return walkErr // 其他访问错误需要提示用户。
		} // 完成遍历错误处理。
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 { // 不将目录或链接当作策略文件。
			return nil // 继续遍历普通文件。
		} // 完成文件类型过滤。
		extension := strings.ToLower(filepath.Ext(entry.Name())) // 统一匹配策略文件扩展名。
		if extension != ".txt" && extension != ".json" {         // 只展示 BetterGI 支持的策略格式。
			return nil // 忽略说明等无关文件。
		} // 完成扩展名过滤。
		relative, err := filepath.Rel(root, path) // 保留子目录策略的相对路径。
		if err != nil {                           // 返回异常路径计算错误。
			return err // 不产生错误的策略值。
		} // 完成相对策略路径计算。
		local = append(local, strings.ReplaceAll(strings.TrimSuffix(relative, filepath.Ext(relative)), "/", "\\")) // 使用 BetterGI 识别的反斜杠无扩展名路径。
		return nil                                                                                                 // 继续读取下一份策略。
	}) // 完成本地策略目录遍历。
	if err != nil { // 拒绝把权限或读取错误伪装为空列表。
		writeGroupSettingsError(c, fmt.Errorf("读取战斗策略失败：%w", err)) // 返回具体失败原因。
		return                                                     // 不输出不完整的选项响应。
	} // 完成策略读取错误检查。
	sort.Strings(local)                                         // 保持本地选项在不同文件系统上的顺序稳定。
	seen := map[string]bool{options[0]: true, options[1]: true} // 避免本地文件与内置名称重复。
	for _, name := range local {                                // 追加去重后的本地策略。
		if !seen[name] { // 相同策略只展示一次。
			options = append(options, name) // 添加新的可选策略值。
			seen[name] = true               // 记录已返回名称。
		} // 完成单个选项去重。
	} // 完成本地策略合并。
	c.JSON(http.StatusOK, gin.H{"status": "success", "combatStrategies": options}) // 返回与详情接口一致的成功结构。
} // 完成配置组选项接口。
