package zzz // 定义绝区零一条龙配置辅助功能。

import ( // 引入路径、配置及时间处理工具。
	"errors"           // 创建可直接展示的校验错误。
	"fmt"              // 格式化实例名称与错误详情。
	"gopkg.in/yaml.v3" // 解析官方配置而不回写文件。
	"io"               // 限制配置文件读取大小。
	"math"             // 校验官方时间戳是否有效。
	"os"               // 只读访问官方配置文件。
	"path/filepath"    // 规范化并核对安装路径。
	"sort"             // 保持失败任务输出顺序稳定。
	"strconv"          // 构造官方账号参数。
	"strings"          // 处理路径与账号参数。
	"time"             // 判断任务记录是否属于本轮。
	"unicode"          // 检查官方不支持的空白路径字符。
) // 结束依赖声明。

var officialLaunchers = []string{"OneDragon-RuntimeLauncher.exe", "OneDragon-Launcher.exe"} // 优先选择集成运行时的官方启动器，再选择原始启动器。

func containedPath(root, path string) (string, error) { // 解析符号链接并限制文件始终位于安装目录内。
	resolvedRoot, err := filepath.EvalSymlinks(root) // 解析安装目录的真实位置。
	if err != nil {                                  // 拒绝不存在或不可解析的安装目录。
		return "", err // 返回底层目录错误。
	} // 结束根目录检查。
	resolvedPath, err := filepath.EvalSymlinks(path) // 解析目标文件或目录的真实位置。
	if err != nil {                                  // 拒绝不存在或不可解析的目标。
		return "", err // 返回底层目标错误。
	} // 结束目标解析检查。
	relative, err := filepath.Rel(resolvedRoot, resolvedPath)                                                                       // 计算目标相对安装目录的位置。
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) { // 阻止目录穿越及符号链接逃逸。
		return "", errors.New("文件链接指向安装目录外，无法读取") // 明确拒绝越界访问。
	} // 结束包含关系检查。
	return resolvedPath, nil // 返回经过校验的真实路径。
} // 结束安全路径解析。

func readOfficialYAML(root, path string, target any) error { // 以有限大小读取已限定路径的官方配置。
	resolved, err := containedPath(root, path) // 在打开文件前校验实际路径。
	if err != nil {                            // 传递文件缺失或越界错误。
		return err // 停止读取不可信路径。
	} // 结束路径检查。
	file, err := os.Open(resolved) // 仅以只读方式打开官方配置。
	if err != nil {                // 检查文件访问权限。
		return err // 返回读取失败原因。
	} // 结束打开结果检查。
	defer file.Close()                                         // 无论解码结果如何都关闭文件。
	data, err := io.ReadAll(io.LimitReader(file, 1024*1024+1)) // 防止异常配置耗尽内存。
	if err != nil {                                            // 检查实际读取错误。
		return err // 返回文件读取错误。
	} // 结束读取检查。
	if len(data) > 1024*1024 { // 将单份官方配置限制为一兆字节。
		return errors.New("官方配置文件超过允许大小") // 拒绝解析异常大文件。
	} // 结束配置大小检查。
	if err := yaml.Unmarshal(data, target); err != nil { // 仅解码所需字段并保留原始文件。
		return errors.New("官方配置格式无效，请在一条龙程序中检查配置") // 不在错误中暴露配置原文。
	} // 结束配置解码检查。
	return nil // 确认配置已成功读取。
} // 结束受限配置读取。

func detectInstallation(installDir, launcher string) (Detection, error) { // 检测安装目录、官方启动器及账号配置。
	result := Detection{Launchers: []string{}, Instances: []Instance{}} // 始终返回可直接展示的空列表。
	if installDir == "" || !filepath.IsAbs(installDir) {                // 要求用户提供明确的绝对安装目录。
		return result, errors.New("请填写一条龙的绝对安装目录") // 避免相对路径依赖服务工作目录。
	} // 结束基本路径检查。
	for _, character := range installDir { // 检查官方启动器对安装路径的限制。
		if character > unicode.MaxASCII || unicode.IsSpace(character) || unicode.IsControl(character) { // 拒绝中文、空白及控制字符。
			return result, errors.New("一条龙安装路径必须仅包含英文字符且不能包含空格") // 与官方安装路径要求保持一致。
		} // 结束单个字符检查。
	} // 结束安装路径字符检查。
	canonical, err := filepath.EvalSymlinks(filepath.Clean(installDir)) // 将目录规范化为稳定的真实路径。
	if err != nil {                                                     // 检查目录是否存在并可访问。
		return result, errors.New("一条龙安装目录不存在或无法访问") // 返回友好的路径检测结果。
	} // 结束路径解析检查。
	info, err := os.Stat(canonical)  // 读取安装位置类型。
	if err != nil || !info.IsDir() { // 拒绝将可执行文件误作安装目录。
		return result, errors.New("一条龙安装路径必须是目录") // 指引用户填写目录。
	} // 结束目录类型检查。
	for _, character := range canonical { // 同时校验链接解析后的真正安装路径。
		if character > unicode.MaxASCII || unicode.IsSpace(character) || unicode.IsControl(character) { // 避免路径链接绕过官方字符限制。
			return result, errors.New("一条龙实际安装路径不能包含中文或空格") // 明确真实路径不受支持。
		} // 结束真实路径字符检查。
	} // 结束真实路径遍历。
	result.InstallDir = canonical                 // 返回可供启动器直接使用的规范化目录。
	for _, candidate := range officialLaunchers { // 只检查两类允许使用的官方启动器。
		path, pathErr := containedPath(canonical, filepath.Join(canonical, candidate)) // 保证启动器不会指向安装目录外。
		if pathErr != nil {                                                            // 跳过缺失或越界的候选项。
			continue // 继续检测另一类官方启动器。
		} // 结束启动器路径检查。
		if entry, statErr := os.Stat(path); statErr == nil && entry.Mode().IsRegular() { // 只接受实际存在的普通文件。
			result.Launchers = append(result.Launchers, candidate) // 保留官方文件名供前端切换。
		} // 结束启动器文件检查。
	} // 结束启动器候选遍历。
	if len(result.Launchers) == 0 { // 必须至少存在一种官方启动器。
		return result, errors.New("未找到 OneDragon-Launcher.exe 或 OneDragon-RuntimeLauncher.exe") // 明确缺少的启动器名称。
	} // 结束启动器存在性检查。
	if launcher == "" { // 没有手动选择时使用优先级最高的启动器。
		launcher = result.Launchers[0] // 默认优先选择集成启动器。
	} // 结束默认启动器选择。
	for _, candidate := range result.Launchers { // 检查选择值确实是已发现的官方文件名。
		if launcher == candidate { // 不允许自由文件路径或附加命令参数。
			result.Launcher = launcher // 记录校验后的启动器文件名。
		} // 结束候选匹配。
	} // 结束启动器选择检查。
	if result.Launcher == "" { // 拒绝非法或已被移除的启动器选择。
		return result, errors.New("所选官方启动器不存在，请重新检测安装目录") // 要求使用真实存在的允许项。
	} // 结束启动器选择结果检查。
	result.Instances, err = readInstances(canonical) // 读取官方账号列表作为完整安装检测的一部分。
	if err != nil {                                  // 将尚未配置的官方安装明确反馈给用户。
		return result, err // 保留已检测到的安装信息并返回配置错误。
	} // 结束账号配置读取检查。
	return result, nil // 返回可运行的安装环境。
} // 结束安装环境检测。

func readInstances(installDir string) ([]Instance, error) { // 只读取官方一条龙配置中的账号实例信息。
	var document struct { // 限定解码范围为公开实例信息。
		Instances []struct { // 对应官方实例列表字段。
			ID         int    `yaml:"idx"`          // 读取官方实例编号。
			Name       string `yaml:"name"`         // 读取用户设置的账号名称。
			Active     bool   `yaml:"active"`       // 读取当前实例标记。
			ActiveInOD bool   `yaml:"active_in_od"` // 读取是否参与默认一条龙。
		} `yaml:"instance_list"` // 对应官方账号列表键。
	} // 结束只读配置结构。
	if err := readOfficialYAML(installDir, filepath.Join(installDir, "config", "one_dragon.yml"), &document); err != nil { // 读取官方账号配置文件。
		return nil, fmt.Errorf("无法读取官方账号配置 config/one_dragon.yml：%w", err) // 提供可定位的配置错误。
	} // 结束账号文件读取检查。
	instances := make([]Instance, 0, len(document.Instances)) // 为实际配置的账号准备返回列表。
	seen := make(map[int]bool, len(document.Instances))       // 检测会造成启动歧义的重复实例。
	for _, configured := range document.Instances {           // 转换官方字段为稳定的页面接口。
		if configured.ID <= 0 || seen[configured.ID] { // 仅接受唯一的正整数实例编号。
			return nil, errors.New("官方账号配置包含无效或重复的实例编号") // 防止错误配置启动非预期账号。
		} // 结束实例编号检查。
		seen[configured.ID] = true                 // 记录已处理的官方账号。
		name := strings.TrimSpace(configured.Name) // 清理页面显示名称两端的空白。
		if name == "" {                            // 为没有名称的官方实例提供可识别的标题。
			name = fmt.Sprintf("账号 %02d", configured.ID) // 使用官方实例编号生成默认名称。
		} // 结束默认名称处理。
		instances = append(instances, Instance{ID: configured.ID, Name: name, Active: configured.Active, ActiveInOD: configured.ActiveInOD}) // 仅返回账号展示与选择所需字段。
	} // 结束账号实例转换。
	if len(instances) == 0 { // 没有任何账号时要求先完成官方初始配置。
		return instances, errors.New("尚未配置官方账号实例，请先在一条龙程序中完成配置") // 避免启动缺少账号的任务。
	} // 结束账号存在性检查。
	return instances, nil // 返回账号列表并保留官方顺序。
} // 结束官方账号读取。

func validateRunOptions(options RunOptions, instances []Instance) (RunOptions, error) { // 检查本轮选择是否对应实际存在的唯一账号。
	validated := RunOptions{InstanceIDs: []int{}, CloseGame: options.CloseGame} // 空账号列表表示保留官方默认行为。
	available := make(map[int]bool, len(instances))                             // 建立官方实例编号集合。
	for _, instance := range instances {                                        // 遍历只读得到的账号实例。
		available[instance.ID] = instance.ID > 0 // 仅允许官方正整数编号。
	} // 结束官方实例索引构建。
	seen := make(map[int]bool, len(options.InstanceIDs)) // 记录本轮已选择的实例编号。
	for _, id := range options.InstanceIDs {             // 按用户指定顺序验证账号。
		if id <= 0 || !available[id] { // 拒绝不存在或非正数实例。
			return validated, fmt.Errorf("账号实例 %d 不存在，请重新读取官方账号列表", id) // 明确无效的账号编号。
		} // 结束实例存在性检查。
		if seen[id] { // 防止重复参数导致同一账号被重复运行。
			return validated, fmt.Errorf("账号实例 %d 被重复选择", id) // 提示用户移除重复选择。
		} // 结束重复实例检查。
		seen[id] = true                                           // 标记已经验证的账号。
		validated.InstanceIDs = append(validated.InstanceIDs, id) // 返回独立切片避免后续选项被修改。
	} // 结束本轮账号验证。
	return validated, nil // 返回可用于官方启动器的选项。
} // 结束启动选项验证。

func buildArguments(options RunOptions) []string { // 构造直接传给官方启动器的参数数组。
	arguments := []string{"-o"}       // 始终请求运行官方一条龙流程。
	if len(options.InstanceIDs) > 0 { // 仅在明确选择账号时覆盖官方默认配置。
		identifiers := make([]string, 0, len(options.InstanceIDs)) // 分配账号编号文本数组。
		for _, id := range options.InstanceIDs {                   // 保留用户选择的账号执行顺序。
			identifiers = append(identifiers, strconv.Itoa(id)) // 将已验证编号转换为十进制文本。
		} // 结束账号参数转换。
		arguments = append(arguments, "-i", strings.Join(identifiers, ",")) // 使用官方逗号分隔账号参数。
	} // 结束可选账号参数构造。
	if options.CloseGame { // 仅在用户明确勾选时追加关闭游戏参数。
		arguments = append(arguments, "-c") // 委托官方流程在结束后关闭游戏。
	} // 结束关闭游戏参数构造。
	return arguments // 返回无须经过命令解释器的参数数组。
} // 结束官方启动参数构造。

func buildLaunchArgs(options RunOptions) []string { // 适配运行服务统一使用的启动参数接口。
	return buildArguments(options) // 复用经过集中定义的官方参数顺序。
} // 结束运行服务参数适配。

func readTaskFailures(installDir string, instanceIDs []int, startedAt time.Time) ([]TaskFailure, error) { // 只汇总本轮更新且明确标记失败的官方任务记录。
	failures := []TaskFailure{}                 // 默认返回空失败列表。
	instances, err := readInstances(installDir) // 仅扫描官方实际配置的账号目录。
	if err != nil {                             // 官方配置不可读时不扩大读取范围。
		return failures, err // 保留主流程状态并明确补充信息不可读。
	} // 结束实例读取检查。
	var failuresError error                           // 聚合实际读取错误供服务补充结果提示。
	requested := make(map[int]bool, len(instanceIDs)) // 建立本轮显式账号集合。
	for _, id := range instanceIDs {                  // 记录用户本次指定的官方账号。
		requested[id] = true // 后续仅访问这些实际配置账号。
	} // 结束账号选择索引。
	for _, instance := range instances { // 沿用官方默认时允许检查全部实际账号的本轮记录。
		if len(requested) > 0 && !requested[instance.ID] { // 跳过明确不在本轮选择中的账号。
			continue // 防止展示其他账号的失败记录。
		} // 结束账号范围判断。
		directory, pathErr := containedPath(installDir, filepath.Join(installDir, "config", fmt.Sprintf("%02d", instance.ID), "app_run_record")) // 将任务记录访问限制在账号记录目录。
		if pathErr != nil {                                                                                                                      // 没有记录目录或目录越界时忽略该账号。
			if !os.IsNotExist(pathErr) { // 尚未生成记录目录是正常状态，其他访问错误需要反馈。
				failuresError = errors.Join(failuresError, fmt.Errorf("账号 %d 任务记录目录不可读：%w", instance.ID, pathErr)) // 汇总记录目录的真实错误。
			} // 结束非缺失目录错误处理。
			continue // 继续处理其他真实账号。
		} // 结束任务记录目录检查。
		entries, readErr := os.ReadDir(directory) // 仅枚举账号记录目录的一层文件。
		if readErr != nil {                       // 无法读取时不影响整体运行结果。
			failuresError = errors.Join(failuresError, fmt.Errorf("账号 %d 任务记录目录读取失败：%w", instance.ID, readErr)) // 保留真实目录读取失败原因。
			continue                                                                                            // 继续处理其他账号记录。
		} // 结束记录目录读取检查。
		for _, entry := range entries { // 检查每份官方应用任务记录。
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".yml") { // 只接受官方约定的记录文件类型。
				continue // 跳过目录和其他文件。
			} // 结束记录文件类型检查。
			path, pathErr := containedPath(installDir, filepath.Join(directory, entry.Name())) // 再次校验单份记录的符号链接目标。
			if pathErr != nil {                                                                // 忽略缺失或链接越界的记录。
				if !os.IsNotExist(pathErr) { // 官方删除旧记录属于正常竞态。
					failuresError = errors.Join(failuresError, fmt.Errorf("账号 %d 任务记录 %s 不可读：%w", instance.ID, entry.Name(), pathErr)) // 明确链接越界等访问失败。
				} // 结束记录路径异常收集。
				continue // 不读取安装目录外的任何记录。
			} // 结束单份记录路径检查。
			var record struct { // 仅解码判断任务失败所需的两个字段。
				Status  *int     `yaml:"run_status"`     // 必须显式包含失败状态才纳入结果。
				RunTime *float64 `yaml:"run_time_float"` // 官方运行时间戳作为优先依据。
			} // 结束任务记录读取结构。
			if recordErr := readOfficialYAML(installDir, path, &record); recordErr != nil { // 记录损坏或不可读时保留可展示的错误。
				failuresError = errors.Join(failuresError, fmt.Errorf("账号 %d 任务记录 %s 读取失败：%w", instance.ID, entry.Name(), recordErr)) // 提示具体任务记录但不暴露原文。
				continue                                                                                                              // 继续收集其他能够读取的任务。
			} // 结束记录读取错误检查。
			if record.Status == nil || *record.Status != 2 { // 忽略未知或非失败状态的记录。
				continue // 避免把等待与运行中误判为失败。
			} // 结束记录失败状态检查。
			current := false           // 默认把缺少本轮信息的记录视为历史记录。
			if record.RunTime != nil { // 官方明确时间戳优先于文件修改时间。
				stamp := *record.RunTime                                                                            // 读取官方秒级浮点时间戳。
				current = !math.IsNaN(stamp) && !math.IsInf(stamp, 0) && stamp >= float64(startedAt.UnixNano())/1e9 // 只保留不早于本轮启动时间的记录。
			} else if info, statErr := os.Stat(path); statErr == nil { // 兼容旧版没有运行时间戳的官方记录。
				current = !info.ModTime().Before(startedAt) // 仅在缺少权威时间戳时使用修改时间。
			} // 结束记录所属轮次判断。
			if current { // 添加本轮明确失败的任务名称。
				failures = append(failures, TaskFailure{InstanceID: instance.ID, Task: strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))}) // 不返回记录原文或其他账号信息。
			} // 结束本轮失败项收集。
		} // 结束单账号任务记录扫描。
	} // 结束全部实际账号扫描。
	sort.Slice(failures, func(left, right int) bool { // 保证多次状态查询的失败提示顺序稳定。
		if failures[left].InstanceID != failures[right].InstanceID { // 优先按官方账号编号排列。
			return failures[left].InstanceID < failures[right].InstanceID // 将较小账号编号放在前面。
		} // 结束账号编号比较。
		return failures[left].Task < failures[right].Task // 同账号内按任务记录名称排列。
	}) // 结束失败项排序。
	return failures, failuresError // 返回失败列表以及不影响顶层结果的补充读取错误。
} // 结束本轮失败任务读取。
