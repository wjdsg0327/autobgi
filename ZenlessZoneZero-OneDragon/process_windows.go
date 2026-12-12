package zzz // 定义绝区零一条龙辅助模块。

import ( // 导入进程管理所需依赖。
	"errors"        // 判断系统错误类型。
	"fmt"           // 生成用户可读的错误信息。
	"io"            // 接收标准输出和错误输出。
	"os"            // 获取当前进程信息。
	"os/exec"       // 使用参数数组启动官方程序。
	"path/filepath" // 安全比较安装目录和程序路径。
	"strings"       // 处理 Windows 路径及进程名称。
	"syscall"       // 配置隐藏子进程窗口。
	"time"          // 限制退出后输出管道的等待时间。
	"unsafe"        // 获取 Windows 进程快照结构大小。

	"github.com/shirou/gopsutil/v4/process" // 读取候选进程的目录和启动参数。
	"golang.org/x/sys/windows"              // 使用原生进程句柄校验身份并定向停止。
) // 结束依赖声明。

type ProcessIdentity struct { // 持久化进程身份以防止误操作复用的进程编号。
	PID        int32  `json:"pid"`        // 保存系统分配的进程编号。
	CreatedAt  int64  `json:"createdAt"`  // 保存进程创建时间的毫秒时间戳。
	Executable string `json:"executable"` // 保存进程实际执行文件的完整路径。
} // 结束进程身份定义。

type managedProcess interface { // 统一启动器进程的等待及身份访问方式。
	Identity() ProcessIdentity // 返回启动时验证过的进程身份。
	Wait() (int, error)        // 等待启动器退出并返回退出码。
} // 结束受管进程接口。

type windowsManagedProcess struct { // 保存当前服务启动的进程对象。
	command  *exec.Cmd       // 保留系统进程句柄直到等待结束。
	identity ProcessIdentity // 保存启动后读取的真实身份。
} // 结束受管进程结构。

func (p *windowsManagedProcess) Identity() ProcessIdentity { // 返回不可变的启动身份。
	return p.identity // 复制身份以免调用方修改内部状态。
} // 结束身份访问方法。

func (p *windowsManagedProcess) Wait() (int, error) { // 等待官方启动器及其标准输出处理完成。
	err := p.command.Wait()            // 由启动器自身管理其内部一条龙子进程。
	if p.command.ProcessState == nil { // 处理未得到退出状态的异常。
		return -1, err // 返回未知退出码供上层判定。
	} // 结束退出状态检查。
	return p.command.ProcessState.ExitCode(), err // 保留非零退出码及管道错误。
} // 结束进程等待方法。

func ensureAdministrator() error { // 检查服务是否具有启动器所需的管理员权限。
	token, err := windows.OpenCurrentProcessToken() // 获取当前进程访问令牌。
	if err != nil {                                 // 处理令牌读取失败。
		return fmt.Errorf("无法检查管理员权限：%w", err) // 返回真实检查错误。
	} // 结束令牌读取检查。
	defer token.Close()      // 及时释放令牌句柄。
	if !token.IsElevated() { // 阻止官方启动器自行通过提权另起失控进程。
		return errors.New("请以管理员身份运行 ABGI 后启动 ZZZ 一条龙") // 提示用户重新运行服务。
	} // 结束权限检查。
	return nil // 确认当前服务已提权。
} // 结束管理员权限检查。

func processNormalizedPath(value string) string { // 统一路径表示用于 Windows 身份比较。
	if value == "" { // 避免将未知目录转换成当前工作目录。
		return "" // 保留未知路径语义。
	} // 结束空路径检查。
	value = strings.TrimPrefix(value, `\\?\`) // 去掉系统可能返回的长路径前缀。
	if strings.HasPrefix(value, `UNC\`) {     // 还原带长路径前缀的网络共享路径。
		value = `\\` + strings.TrimPrefix(value, `UNC\`) // 恢复标准网络路径。
	} // 结束网络路径处理。
	if absolute, err := filepath.Abs(value); err == nil { // 将路径规范成绝对路径。
		value = absolute // 使用规范化的绝对路径。
	} // 结束绝对路径转换。
	if resolved, err := filepath.EvalSymlinks(value); err == nil { // 处理目录联接和符号链接的别名。
		value = resolved // 使用实际文件系统路径。
	} // 结束路径别名解析。
	return strings.ToLower(filepath.Clean(value)) // 按 Windows 不区分大小写的规则比较。
} // 结束路径规范化辅助函数。

func processPathWithin(candidate, directory string) bool { // 判断候选文件或目录是否确实属于安装目录。
	candidate = processNormalizedPath(candidate) // 规范候选路径。
	directory = processNormalizedPath(directory) // 规范安装目录。
	if candidate == "" || directory == "" {      // 拒绝依据未知路径进行归属判断。
		return false // 未知路径不能证明归属。
	} // 结束未知路径判断。
	return candidate == directory || strings.HasPrefix(candidate, strings.TrimRight(directory, `\/`)+string(filepath.Separator)) // 使用完整目录边界防止匹配同名前缀的兄弟目录。
} // 结束目录归属判断。

func checkProcessConflicts(installDir string) error { // 检查当前 Windows 会话中的输入控制冲突。
	var currentSession uint32                                                                  // 保存当前服务所属会话。
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &currentSession); err != nil { // 查询当前进程会话。
		return fmt.Errorf("无法读取当前 Windows 会话：%w", err) // 无法确定检查范围时拒绝启动。
	} // 结束当前会话查询。
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0) // 获取不依赖目标进程访问权限的名称快照。
	if err != nil {                                                                  // 处理进程枚举失败。
		return fmt.Errorf("无法检查正在运行的程序：%w", err) // 返回枚举错误。
	} // 结束快照创建检查。
	defer windows.CloseHandle(snapshot)                                                                             // 释放进程快照句柄。
	entry := windows.ProcessEntry32{}                                                                               // 初始化系统进程条目。
	entry.Size = uint32(unsafe.Sizeof(entry))                                                                       // 告知系统条目结构的大小。
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) { // 逐项检查进程快照。
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))                          // 获取快照中的真实程序名。
		isLauncher := name == "onedragon-launcher.exe" || name == "onedragon-runtimelauncher.exe" // 识别官方两类启动器。
		isPython := strings.HasPrefix(name, "python") && strings.HasSuffix(name, ".exe")          // 覆盖虚拟环境及无窗口 Python 程序。
		if name != "bettergi.exe" && !isLauncher && !isPython {                                   // 跳过与一条龙冲突无关的程序。
			continue // 继续检查下一进程。
		} // 结束候选名称筛选。
		var session uint32                                                                            // 保存候选进程所属会话。
		if sessionErr := windows.ProcessIdToSessionId(entry.ProcessID, &session); sessionErr != nil { // 查询候选进程会话。
			if errors.Is(sessionErr, windows.ERROR_INVALID_PARAMETER) { // 忽略快照之后已退出的进程。
				continue // 继续检查仍存在的进程。
			} // 结束退出竞态处理。
			return fmt.Errorf("无法确认进程 %d 的 Windows 会话：%w", entry.ProcessID, sessionErr) // 会话范围不明时拒绝启动。
		} // 结束候选会话查询。
		if session != currentSession { // 限定为当前交互会话。
			continue // 不干涉其他登录会话。
		} // 结束会话范围判断。
		if name == "bettergi.exe" { // 检测占用同一会话输入的 BGI。
			return fmt.Errorf("当前会话中 BetterGI 正在运行（PID %d），请先停止 BGI", entry.ProcessID) // 明确告知冲突原因。
		} // 结束 BGI 冲突判断。
		candidate, candidateErr := process.NewProcess(int32(entry.ProcessID)) // 获取候选程序的只读检查对象。
		if candidateErr != nil {                                              // 处理快照后已退出或无法查询的候选程序。
			if errors.Is(candidateErr, process.ErrorProcessNotRunning) { // 排除正常退出的候选程序。
				continue // 继续检查其他候选程序。
			} // 结束已退出判断。
			return fmt.Errorf("无法检查候选一条龙进程 %d：%w", entry.ProcessID, candidateErr) // 防止无法检查时并发启动。
		} // 结束候选程序对象检查。
		executable, executableErr := candidate.Exe()                                               // 读取候选程序实际路径。
		cwd, cwdErr := candidate.Cwd()                                                             // 读取 Python 使用的工作目录。
		arguments, argumentsErr := candidate.CmdlineSlice()                                        // 读取带正确 Windows 引号解析的启动参数。
		belongs := processPathWithin(executable, installDir) || processPathWithin(cwd, installDir) // 根据实际程序和工作目录判定归属。
		for _, argument := range arguments {                                                       // 补充识别使用全局 Python 启动的安装目录脚本。
			if filepath.IsAbs(argument) && processPathWithin(argument, installDir) { // 仅按完整绝对路径判断脚本归属。
				belongs = true // 标记同一安装目录正在运行。
			} // 结束参数路径判断。
		} // 结束启动参数检查。
		if belongs { // 拒绝同目录 GUI、后端或启动器的重复运行。
			return fmt.Errorf("当前安装目录已有 ZZZ 一条龙进程运行（%s，PID %d）", name, entry.ProcessID) // 返回具体冲突程序。
		} // 结束安装目录冲突判断。
		if executableErr != nil || cwdErr != nil || argumentsErr != nil || cwd == "" { // 无法完整排除候选归属时避免盲目并发。
			if exists, existsErr := candidate.IsRunning(); existsErr == nil && !exists { // 排除查询期间自然退出的候选程序。
				continue // 继续检查仍存活的程序。
			} // 结束候选退出复查。
			return fmt.Errorf("无法完整确认进程 %s（PID %d）的安装目录，请检查管理员权限或关闭该进程", name, entry.ProcessID) // 提示无法安全完成冲突检查。
		} // 结束候选读取异常检查。
	} // 结束进程枚举。
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) { // 区分正常遍历结束与系统枚举错误。
		return fmt.Errorf("检查进程列表失败：%w", err) // 返回尚未完成检查的原因。
	} // 结束枚举结果检查。
	return nil // 当前会话没有发现冲突。
} // 结束冲突检查。

func processIdentityFromHandle(handle windows.Handle, pid int32) (ProcessIdentity, error) { // 从同一个句柄读取稳定的进程身份。
	var created, exited, kernel, user windows.Filetime                                         // 准备系统进程时间结构。
	if err := windows.GetProcessTimes(handle, &created, &exited, &kernel, &user); err != nil { // 读取实际进程创建时间。
		return ProcessIdentity{}, fmt.Errorf("读取进程创建时间失败：%w", err) // 返回身份读取错误。
	} // 结束进程时间读取。
	buffer := make([]uint16, 32768)                                                           // 为完整 Windows 长路径分配空间。
	length := uint32(len(buffer))                                                             // 设置系统可写入的字符数量。
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &length); err != nil { // 读取句柄对应的实际可执行程序。
		return ProcessIdentity{}, fmt.Errorf("读取进程程序路径失败：%w", err) // 返回路径读取错误。
	} // 结束程序路径读取。
	return ProcessIdentity{PID: pid, CreatedAt: created.Nanoseconds() / int64(time.Millisecond), Executable: windows.UTF16ToString(buffer[:length])}, nil // 使用毫秒时间戳保存可持久化身份。
} // 结束句柄身份读取。

func launchProcess(executable, installDir string, args []string, stdout, stderr io.Writer) (managedProcess, error) { // 启动已经完成权限与配置校验的官方启动器。
	command := exec.Command(executable, args...)                 // 直接传递参数数组避免命令行注入。
	command.Dir = installDir                                     // 固定官方配置和日志的相对路径基准。
	command.Stdout = stdout                                      // 接收本次运行的标准输出。
	command.Stderr = stderr                                      // 接收本次运行的错误输出。
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} // 隐藏额外的控制台窗口。
	command.WaitDelay = 3 * time.Second                          // 避免意外继承管道的后代无限阻塞退出监控。
	if err := command.Start(); err != nil {                      // 启动官方程序并保留其系统句柄。
		return nil, fmt.Errorf("启动 ZZZ 一条龙失败：%w", err) // 将系统启动错误交给上层记录。
	} // 结束启动结果检查。
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(command.Process.Pid)) // 在原始进程句柄仍持有时读取身份。
	if err != nil {                                                                                                   // 处理启动后无法读取身份的异常。
		_ = command.Process.Kill()                  // 仅通过刚创建的进程对象停止该进程。
		_ = command.Wait()                          // 回收刚创建的进程及输出管道。
		return nil, fmt.Errorf("读取启动器进程失败：%w", err) // 禁止返回无法管理的运行记录。
	} // 结束进程查询句柄检查。
	identity, identityErr := processIdentityFromHandle(handle, int32(command.Process.Pid)) // 读取真实进程创建时间和程序路径。
	_ = windows.CloseHandle(handle)                                                        // 关闭本次身份查询句柄。
	if identityErr != nil {                                                                // 处理无法建立可靠身份的启动器。
		_ = command.Process.Kill() // 使用原始进程对象精确清理刚启动的程序。
		_ = command.Wait()         // 回收进程及其管道。
		return nil, identityErr    // 返回身份校验失败原因。
	} // 结束启动身份校验。
	return &windowsManagedProcess{command: command, identity: identity}, nil // 返回可等待且可持久化身份的受管进程。
} // 结束官方进程启动。

func openVerifiedProcess(identity ProcessIdentity, access uint32) (windows.Handle, bool, error) { // 打开进程后在同一句柄上校验全部身份字段。
	if identity.PID <= 0 || identity.CreatedAt <= 0 || !filepath.IsAbs(identity.Executable) { // 拒绝不完整或不可信的恢复身份。
		return 0, false, errors.New("受管进程身份不完整") // 防止错误进程编号被用于停止。
	} // 结束身份完整性检查。
	handle, err := windows.OpenProcess(access|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(identity.PID)) // 获取固定进程对象的句柄。
	if err != nil {                                                                                                                       // 处理已退出或不可访问的进程。
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) || errors.Is(err, windows.ERROR_NOT_FOUND) { // 将已消失的进程作为正常退出。
			return 0, false, nil // 告知调用方原进程已不在。
		} // 结束不存在错误判断。
		return 0, false, fmt.Errorf("无法访问受管进程：%w", err) // 保留权限等其他系统错误。
	} // 结束句柄打开检查。
	waitResult, waitErr := windows.WaitForSingleObject(handle, 0)     // 用内核对象状态判断是否已经退出。
	if waitErr != nil || waitResult != uint32(windows.WAIT_TIMEOUT) { // 处理已退出或状态查询失败。
		_ = windows.CloseHandle(handle) // 释放不再使用的查询句柄。
		if waitErr != nil {             // 区分状态查询错误。
			return 0, false, fmt.Errorf("读取受管进程状态失败：%w", waitErr) // 返回状态读取错误。
		} // 结束状态错误判断。
		return 0, false, nil // 原进程已经退出。
	} // 结束进程存活检查。
	actual, identityErr := processIdentityFromHandle(handle, identity.PID) // 从同一内核句柄读取创建时间和程序路径。
	if identityErr != nil {                                                // 处理身份读取异常。
		_ = windows.CloseHandle(handle) // 释放无法验证的句柄。
		return 0, false, identityErr    // 禁止继续停止无法验证的进程。
	} // 结束身份读取检查。
	if actual.CreatedAt != identity.CreatedAt || processNormalizedPath(actual.Executable) != processNormalizedPath(identity.Executable) { // 同时核对创建时间和完整程序路径。
		_ = windows.CloseHandle(handle) // 释放已经不属于本轮运行的句柄。
		return 0, false, nil            // 将进程编号复用视为原进程退出。
	} // 结束身份精确比对。
	return handle, true, nil // 返回仍存活并且身份吻合的固定进程句柄。
} // 结束安全句柄获取。

func processAlive(identity ProcessIdentity) (bool, error) { // 根据保存的完整身份检查受管进程是否仍在运行。
	handle, alive, err := openVerifiedProcess(identity, 0) // 只申请必要的查询和同步权限。
	if handle != 0 {                                       // 释放有效查询句柄。
		_ = windows.CloseHandle(handle) // 避免轮询持续累积句柄。
	} // 结束句柄清理。
	return alive, err // 返回存活状态或明确的查询错误。
} // 结束存活状态检查。

func stopProcess(identity ProcessIdentity) error { // 仅停止本轮受管且身份完全匹配的启动器。
	handle, alive, err := openVerifiedProcess(identity, windows.PROCESS_TERMINATE) // 在具有停止权限的同一句柄上完成身份验证。
	if err != nil {                                                                // 处理身份或权限校验失败。
		return err // 不对未验证进程执行任何操作。
	} // 结束安全句柄错误检查。
	if !alive { // 允许对已经退出的本轮进程重复停止。
		return nil // 不接触复用此编号的新进程。
	} // 结束已退出判断。
	defer windows.CloseHandle(handle)                           // 释放本次停止操作使用的句柄。
	if err := windows.TerminateProcess(handle, 1); err != nil { // 精确终止启动器并由其官方作业对象清理内部任务。
		if result, waitErr := windows.WaitForSingleObject(handle, 0); waitErr == nil && result == windows.WAIT_OBJECT_0 { // 允许验证后自然退出的竞态。
			return nil // 本轮进程已退出，无需继续处理。
		} // 结束自然退出复查。
		return fmt.Errorf("停止 ZZZ 一条龙失败：%w", err) // 返回真实停止失败原因。
	} // 结束精确终止结果检查。
	return nil // 仅对目标句柄完成停止请求。
} // 结束受管进程停止。
