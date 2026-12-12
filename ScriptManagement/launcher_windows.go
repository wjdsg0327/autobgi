//go:build windows

// 仅在 Windows 下设置隐藏窗口参数。

package ScriptManagement // 提供 Windows 脚本启动配置。

import ( // 引入 Windows 进程属性。
	"auto-bgi/autoLog"         // 记录无法终止提权进程的系统错误。
	"errors"                   // 区分进程枚举结束和真实错误。
	"fmt"                      // 构造可读的进程跟踪错误。
	"golang.org/x/sys/windows" // 查询、等待并终止固定的 Windows 进程对象。
	"os"                       // 获取当前进程以限定同一登录会话。
	"os/exec"                  // 使用 exec.Cmd 类型。
	"path/filepath"            // 比较可执行文件的完整路径。
	"strings"                  // 按 Windows 大小写规则比较文件名和路径。
	"syscall"                  // 设置 Windows 原生进程标志。
	"time"                     // 限制重启发现时间并轮询进程退出。
	"unsafe"                   // 填写 Windows 进程快照结构的大小。
)

func configureHiddenCommand(command *exec.Cmd) { // 隐藏脚本子进程窗口。
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // 使用 CREATE_NO_WINDOW 创建进程。
} // 结束 Windows 进程配置。

const relaunchLookupTimeout = 15 * time.Second      // 限定提权进程发现时间，避免队列永久等待。
const relaunchPollInterval = 200 * time.Millisecond // 控制进程发现和取消检查的间隔。
const relaunchCancelGrace = 3 * time.Second         // 中止后短暂寻找可能正在完成提权交接的新实例。

func snapshotRelaunchProcesses(path string) map[uint32]struct{} { // 记录启动前同路径的进程，避免误等待已有实例。
	processes, err := listRelaunchProcesses(path) // 读取当前会话内完整路径相同的进程。
	if err != nil {                               // 枚举失败时使用 nil 明确表示无法安全跟踪。
		if autoLog.Sugar != nil { // 日志系统已初始化时保留真实系统错误。
			autoLog.Sugar.Errorf("记录脚本进程快照失败: %v", err) // 写入进程发现失败的原因。
		} // 结束日志状态检查。
		return nil // 交由调用方拒绝不可靠的提权重启跟踪。
	} // 结束进程快照错误处理。
	before := make(map[uint32]struct{}, len(processes)) // 创建非 nil 的安全快照。
	for _, pid := range processes {                     // 保存已存在的同路径进程编号。
		before[pid] = struct{}{} // 防止把已有程序当作本次提权实例。
	} // 结束进程编号收集。
	return before // 返回启动前的同路径进程集合。
} // 结束启动前进程快照方法。

func waitForRelaunch(path string, before map[uint32]struct{}, cancel <-chan struct{}) (uint32, error) { // 等待提权启动的新实例真正退出并返回退出码。
	if before == nil { // 无快照时不能区分新旧实例。
		return 0, errors.New("无法跟踪脚本提权进程：启动前进程快照失败") // 拒绝误附着已有实例。
	} // 结束快照有效性检查。
	lookupEnd := time.Now().Add(relaunchLookupTimeout) // 保存硬期限，避免多个就绪事件让轮询超过上限。
	deadline := time.NewTimer(time.Until(lookupEnd))   // 限定寻找新实例的最长时间。
	defer deadline.Stop()                              // 方法结束时释放定时器资源。
	ticker := time.NewTicker(relaunchPollInterval)     // 周期查询同路径的新进程。
	defer ticker.Stop()                                // 方法结束时停止轮询时钟。
	cancelSignal := cancel                             // 首次取消后设为 nil，避免已关闭通道导致忙循环。
	var cancelTimer *time.Timer                        // 保存取消后的短暂查找定时器。
	var cancelDeadline <-chan time.Time                // 未取消时关闭该 select 分支。
	cancelled := false                                 // 区分普通启动超时与中止后的未发现提示。
	defer func() {                                     // 方法结束时清理可能创建的取消定时器。
		if cancelTimer != nil { // 只有收到中止信号后才创建定时器。
			cancelTimer.Stop() // 释放短暂查找计时资源。
		} // 结束取消定时器检查。
	}() // 结束取消定时器清理函数。
	markCancelled := func() { // 记录首次中止并保留三秒寻找提权后的进程。
		cancelled = true                                 // 后续错误需保留队列中止语义。
		cancelSignal = nil                               // 禁止重复接收已关闭的取消通道。
		cancelTimer = time.NewTimer(relaunchCancelGrace) // 限定额外查找时长。
		cancelDeadline = cancelTimer.C                   // 启用中止后的查找截止事件。
	} // 结束中止状态记录函数。
	for { // 持续查找直到出现本次提权进程、取消或超时。
		select { // 在本轮进程查询前优先记下已经到达的中止请求。
		case <-cancelSignal: // 用户可能恰在原进程以 553 退出时中止。
			markCancelled() // 继续短暂查找并尽力关闭新实例。
		default: // 队列仍在正常等待新实例。
		} // 结束本轮取消预检查。
		if !time.Now().Before(lookupEnd) { // 即使计时器事件与轮询同时就绪也遵守十五秒总上限。
			if cancelled { // 用户已中止时保留人工确认提示。
				return 0, fmt.Errorf("%w：提权进程可能继续启动，请手动确认并关闭", ErrQueueAborted) // 提醒检查可能延迟出现的实例。
			} // 结束中止时总期限处理。
			return 0, fmt.Errorf("等待脚本提权进程超时：%s 未在 %s 内启动", path, relaunchLookupTimeout) // 报告正常等待超时。
		} // 结束总期限检查。
		handle, pid, err := findRelaunchProcess(path, before) // 打开并固定新实例的内核进程对象。
		if err != nil {                                       // 进程枚举或权限错误不能视为正常完成。
			if cancelled { // 中止后无法确认进程归属时仍提示用户手动检查。
				return 0, fmt.Errorf("%w：无法确认提权进程是否仍在运行，请手动关闭：%v", ErrQueueAborted, err) // 保留系统错误和中止状态。
			} // 结束中止后查询错误处理。
			return 0, fmt.Errorf("查找脚本提权进程失败: %w", err) // 返回可定位的系统错误。
		} // 结束新实例查询错误处理。
		if handle != 0 { // 已发现当前运行的新实例。
			defer windows.CloseHandle(handle)                     // 等待结束后释放固定的进程句柄。
			return waitForRelaunchExit(path, pid, handle, cancel) // 等到真实 GUI 实例退出再继续队列。
		} // 结束新实例命中处理。
		select { // 同时监听取消、发现超时和下一次轮询。
		case <-cancelSignal: // 用户在提权进程出现前取消队列。
			markCancelled() // 再短暂寻找可能即将出现的新实例。
		case <-cancelDeadline: // 中止后三秒内仍未找到新实例。
			return 0, fmt.Errorf("%w：提权进程可能继续启动，请手动确认并关闭", ErrQueueAborted) // 提示用户确认稍后出现的实例。
		case <-deadline.C: // 15 秒内未发现新的同路径实例。
			if cancelled { // 原始查找上限早于三秒宽限时立即结束。
				return 0, fmt.Errorf("%w：提权进程可能继续启动，请手动确认并关闭", ErrQueueAborted) // 保持中止状态和人工确认提示。
			} // 结束中止时的总期限处理。
			return 0, fmt.Errorf("等待脚本提权进程超时：%s 未在 %s 内启动", path, relaunchLookupTimeout) // 返回明确的超时原因。
		case <-ticker.C: // 等待下一次进程发现。
		} // 结束进程发现等待。
	} // 结束新实例查找循环。
} // 结束提权实例等待方法。

func listRelaunchProcesses(path string) ([]uint32, error) { // 枚举当前会话内完整路径相同的进程。
	target := canonicalRelaunchPath(path)                                                      // 统一用户配置路径的大小写和别名。
	name := filepath.Base(target)                                                              // 先使用程序名缩小进程查询范围。
	var currentSession uint32                                                                  // 保存本程序所属的 Windows 交互会话。
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &currentSession); err != nil { // 查询当前登录会话。
		return nil, fmt.Errorf("查询当前会话失败: %w", err) // 防止附着其他用户的同名进程。
	} // 结束当前会话查询。
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0) // 获取系统进程快照。
	if err != nil {                                                                  // 系统无法创建快照时返回错误。
		return nil, fmt.Errorf("创建进程快照失败: %w", err) // 保留 Windows 原始错误。
	} // 结束快照创建检查。
	defer windows.CloseHandle(snapshot)                                                                             // 释放快照句柄。
	entry := windows.ProcessEntry32{}                                                                               // 创建 Windows 进程枚举结构。
	entry.Size = uint32(unsafe.Sizeof(entry))                                                                       // 告知系统结构体大小。
	processes := make([]uint32, 0)                                                                                  // 保存确认同路径的进程编号。
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) { // 遍历当前进程快照。
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), name) { // 只检查文件名一致的候选进程。
			continue // 跳过无关进程。
		} // 结束程序名筛选。
		var session uint32                                                                            // 保存候选进程所属会话。
		if sessionErr := windows.ProcessIdToSessionId(entry.ProcessID, &session); sessionErr != nil { // 查询候选进程会话。
			if errors.Is(sessionErr, windows.ERROR_INVALID_PARAMETER) { // 进程可能刚好退出。
				continue // 跳过已消失的候选进程。
			} // 结束退出竞态检查。
			return nil, fmt.Errorf("查询进程 %d 会话失败: %w", entry.ProcessID, sessionErr) // 保留其他会话查询错误。
		} // 结束候选会话查询。
		if session != currentSession { // 不接触其他登录会话的进程。
			continue // 仅跟踪当前用户会话。
		} // 结束会话匹配检查。
		handle, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID) // 获取只读进程句柄。
		if openErr != nil {                                                                                       // 检查查询权限或进程退出竞态。
			if errors.Is(openErr, windows.ERROR_INVALID_PARAMETER) { // 候选进程可能刚刚退出。
				continue // 跳过已经消失的进程。
			} // 结束进程退出判断。
			return nil, fmt.Errorf("打开进程 %d 失败: %w", entry.ProcessID, openErr) // 无法排除同路径进程时拒绝误跟踪。
		} // 结束进程句柄获取。
		actual, imageErr := relaunchProcessPath(handle) // 从固定句柄读取进程的完整可执行路径。
		_ = windows.CloseHandle(handle)                 // 及时释放单次路径查询句柄。
		if imageErr != nil {                            // 读取失败时无法安全确认进程路径。
			return nil, fmt.Errorf("读取进程 %d 路径失败: %w", entry.ProcessID, imageErr) // 保留路径查询错误。
		} // 结束实际路径读取。
		if strings.EqualFold(canonicalRelaunchPath(actual), target) { // 用完整路径排除同名不同安装的进程。
			processes = append(processes, entry.ProcessID) // 保存确实与脚本路径一致的进程。
		} // 结束完整路径匹配。
	} // 结束进程遍历。
	if err != nil && !errors.Is(err, windows.ERROR_NO_MORE_FILES) { // 区分正常遍历完成与系统失败。
		return nil, fmt.Errorf("遍历进程快照失败: %w", err) // 返回进程枚举错误。
	} // 结束进程枚举结果检查。
	return processes, nil // 返回当前会话的同路径进程编号。
} // 结束同路径进程查询方法。

func findRelaunchProcess(path string, before map[uint32]struct{}) (windows.Handle, uint32, error) { // 查找快照后新出现的同路径实例。
	processes, err := listRelaunchProcesses(path) // 获取当前仍可查询的同路径进程。
	if err != nil {                               // 进程列表不可用时停止跟踪。
		return 0, 0, err // 返回进程发现错误。
	} // 结束当前进程列表检查。
	var selected windows.Handle // 暂存本轮唯一匹配的进程对象。
	var selectedPID uint32      // 暂存唯一候选的进程编号。
	defer func() {              // 在任何错误分支释放尚未交给调用方的候选句柄。
		if selected != 0 { // 只有成功移交前才由本方法管理句柄。
			_ = windows.CloseHandle(selected) // 防止多个候选或系统错误造成句柄泄漏。
		} // 结束暂存句柄检查。
	}() // 结束候选句柄清理函数。
	for _, pid := range processes { // 逐一检查本次启动后的候选进程。
		if _, existed := before[pid]; existed { // 启动前已存在的实例不属于本次队列。
			continue // 保留原进程的独立生命周期。
		} // 结束旧实例筛选。
		handle, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid) // 打开可等待的固定进程对象。
		if openErr != nil {                                                                                               // 进程可能在两次查询间退出。
			if errors.Is(openErr, windows.ERROR_INVALID_PARAMETER) { // 已退出候选无需等待。
				continue // 继续检查其他新进程。
			} // 结束退出竞态检查。
			return 0, 0, fmt.Errorf("打开新进程 %d 失败: %w", pid, openErr) // 保留权限或其他系统错误。
		} // 结束固定进程句柄获取。
		actual, imageErr := relaunchProcessPath(handle)                                                        // 在同一内核对象上再次核对真实路径。
		if imageErr != nil || !strings.EqualFold(canonicalRelaunchPath(actual), canonicalRelaunchPath(path)) { // 拒绝查询失败或被复用的 PID。
			_ = windows.CloseHandle(handle) // 释放不符合身份的进程句柄。
			if imageErr != nil {            // 无法再次核对路径时返回可诊断错误。
				return 0, 0, fmt.Errorf("确认新进程 %d 路径失败: %w", pid, imageErr) // 不等待身份不明的进程。
			} // 结束路径查询错误处理。
			continue // PID 已被其他程序复用时继续查找。
		} // 结束完整路径复核。
		state, stateErr := windows.WaitForSingleObject(handle, 0) // 确认候选进程在发现时尚未结束。
		if stateErr != nil {                                      // 状态无法核实时不能附着此进程。
			_ = windows.CloseHandle(handle)                             // 释放无法确认存活的进程句柄。
			return 0, 0, fmt.Errorf("确认新进程 %d 状态失败: %w", pid, stateErr) // 返回系统状态错误。
		} // 结束进程状态查询。
		if state == windows.WAIT_OBJECT_0 { // 原始启动器可能刚以 553 退出但仍短暂保留在快照中。
			_ = windows.CloseHandle(handle) // 释放已经结束的进程句柄。
			continue                        // 仅等待当前还在运行的提权实例。
		} // 结束已退出候选处理。
		if state != uint32(windows.WAIT_TIMEOUT) { // 未知状态不能作为进程仍运行的证据。
			_ = windows.CloseHandle(handle)                           // 释放状态异常的进程句柄。
			return 0, 0, fmt.Errorf("确认新进程 %d 得到未知结果 %d", pid, state) // 返回异常等待状态。
		} // 结束进程存活确认。
		if selected != 0 { // 同一轮出现多个新实例时无法判断哪个属于本次启动。
			_ = windows.CloseHandle(handle)                                                // 释放第二个候选句柄。
			return 0, 0, fmt.Errorf("无法唯一识别新实例：同路径进程 %d 和 %d 均在本次启动后出现", selectedPID, pid) // 阻止队列附着任意一个进程。
		} // 结束多个候选拒绝处理。
		selected = handle // 暂存首个有效候选并继续检查本轮剩余进程。
		selectedPID = pid // 保存候选编号供歧义诊断。
	} // 结束新进程遍历。
	handle := selected              // 保存唯一候选的固定进程句柄。
	selected = 0                    // 将句柄所有权移交给调用方，避免延迟清理关闭。
	return handle, selectedPID, nil // 无候选时句柄和编号均为零，唯一候选时返回固定对象。
} // 结束新实例发现方法。

func relaunchProcessPath(handle windows.Handle) (string, error) { // 读取固定进程句柄对应的实际程序路径。
	buffer := make([]uint16, 32768)                                                         // 支持 Windows 完整长路径。
	size := uint32(len(buffer))                                                             // 告知系统可写入的字符容量。
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil { // 查询 Win32 格式的可执行路径。
		return "", err // 返回原始系统错误。
	} // 结束路径查询检查。
	return windows.UTF16ToString(buffer[:size]), nil // 转换成可比较的 Go 字符串。
} // 结束进程路径读取方法。

func canonicalRelaunchPath(path string) string { // 统一 Windows 程序路径供完整身份比对。
	path = filepath.Clean(path)                                   // 合并冗余分隔符和相对片段。
	if resolved, err := filepath.EvalSymlinks(path); err == nil { // 尝试解析快捷别名或符号链接。
		path = resolved // 使用实际程序文件位置。
	} // 结束路径别名处理。
	return filepath.Clean(path) // 返回可按大小写不敏感规则比较的路径。
} // 结束路径规范化方法。

func waitForRelaunchExit(path string, pid uint32, handle windows.Handle, cancel <-chan struct{}) (uint32, error) { // 等待固定 GUI 进程真正结束并返回退出码。
	for { // 循环检查退出并响应用户中止。
		select { // 优先处理已经发送的中止请求。
		case <-cancel: // 用户取消本次队列运行。
			if err := terminateRelaunchProcess(path, pid, handle); err != nil { // 尽力终止已确认身份的新实例。
				if autoLog.Sugar != nil { // 日志系统可用时保留底层权限错误。
					autoLog.Sugar.Warnf("中止脚本提权进程[%d]失败: %v", pid, err) // 保留权限或竞态错误供排查。
				} // 结束失败日志检查。
				return 0, fmt.Errorf("%w：提权进程[%d]仍可能运行，请手动关闭：%v", ErrQueueAborted, pid, err) // 将无法终止的风险交给界面提示。
			} // 结束终止失败日志处理。
			return 0, ErrQueueAborted // 通知队列将本次执行标为主动中止。
		default: // 未取消时继续等待进程完成。
		} // 结束取消优先检查。
		result, err := windows.WaitForSingleObject(handle, uint32(relaunchPollInterval/time.Millisecond)) // 等待同一个内核对象，避免 PID 复用。
		if err != nil {                                                                                   // Windows 等待失败不能当作脚本成功。
			return 0, fmt.Errorf("等待脚本提权进程[%d]退出失败: %w", pid, err) // 返回底层等待错误。
		} // 结束内核等待错误处理。
		switch result { // 判断进程是否已经真正结束。
		case windows.WAIT_OBJECT_0: // 进程对象被置位表示已经退出。
			var exitCode uint32                                                   // 保存新实例最终的退出码。
			if err := windows.GetExitCodeProcess(handle, &exitCode); err != nil { // 查询真实 GUI 进程的退出结果。
				return 0, fmt.Errorf("读取脚本提权进程[%d]退出码失败: %w", pid, err) // 不把查询失败当作成功。
			} // 结束退出码查询错误处理。
			return exitCode, nil // 由服务层判断该退出码是否属于允许的完成结果。
		case uint32(windows.WAIT_TIMEOUT): // GUI 进程仍在运行。
			continue // 保持等待并再次检查取消信号。
		default: // 未知内核等待状态不表示成功。
			return 0, fmt.Errorf("等待脚本提权进程[%d]得到未知结果 %d", pid, result) // 返回异常等待状态。
		} // 结束内核等待结果判断。
	} // 结束真实进程退出等待循环。
} // 结束提权实例退出等待方法。

func terminateRelaunchProcess(path string, pid uint32, known windows.Handle) error { // 仅尝试终止已固定身份的提权实例。
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid) // 获取可终止进程句柄。
	if err != nil {                                                                                                                         // 非管理员进程可能没有终止提权进程的权限。
		return err // 保留终止失败原因供日志记录。
	} // 结束终止句柄获取。
	defer windows.CloseHandle(handle)          // 释放终止进程使用的临时句柄。
	actual, err := relaunchProcessPath(handle) // 在终止句柄上核对程序完整路径。
	if err != nil {                            // 身份无法核实时禁止终止。
		return err // 返回路径查询错误。
	} // 结束终止目标路径检查。
	if !strings.EqualFold(canonicalRelaunchPath(actual), canonicalRelaunchPath(path)) { // 拒绝已复用或不同安装的进程。
		return errors.New("目标进程路径已经变化，已放弃终止") // 保护其他程序不被误杀。
	} // 结束完整路径复核。
	var oldCreated, oldExited, oldKernel, oldUser windows.Filetime                                        // 保存原等待句柄上的进程时间。
	if err := windows.GetProcessTimes(known, &oldCreated, &oldExited, &oldKernel, &oldUser); err != nil { // 读取固定实例的创建时间。
		return err // 无法确认身份时放弃终止。
	} // 结束原进程创建时间查询。
	var newCreated, newExited, newKernel, newUser windows.Filetime                                         // 保存可终止句柄上的进程时间。
	if err := windows.GetProcessTimes(handle, &newCreated, &newExited, &newKernel, &newUser); err != nil { // 读取当前 PID 对应实例的创建时间。
		return err // 无法对比身份时放弃终止。
	} // 结束目标创建时间查询。
	if newCreated != oldCreated { // 同路径但 PID 被复用时不能终止其他实例。
		return errors.New("目标进程身份已经变化，已放弃终止") // 返回安全停止结果。
	} // 结束进程创建时间比对。
	if result, waitErr := windows.WaitForSingleObject(handle, 0); waitErr == nil && result == windows.WAIT_OBJECT_0 { // 允许进程在取消时自然退出。
		return nil // 已退出的实例不需要强制终止。
	} // 结束自然退出判断。
	return windows.TerminateProcess(handle, 1) // 尽力结束本次提权后的 GUI 进程。
} // 结束提权实例终止方法。
