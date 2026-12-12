package main // 为 Windows 更新助手提供固定进程句柄和排他锁。

import ( // 导入 Windows 进程和互斥所需的标准库。
	"crypto/sha256" // 将安装路径映射成固定长度互斥名称。
	"errors"        // 比较明确的系统错误码。
	"fmt"           // 格式化锁名称和系统错误。
	"path/filepath" // 统一安装路径。
	"strings"       // 统一 Windows 路径大小写。
	"syscall"       // 调用 Windows 内核进程接口。
	"time"          // 转换系统等待期限。
	"unsafe"        // 传递 Windows 字符串指针。

	"golang.org/x/sys/windows" // 枚举并清理仍映射旧备份程序的子进程。
) // 结束标准库导入。

// trackedProcess 在重试期间始终持有同一个进程对象，防止 PID 复用。
type trackedProcess struct { // 定义固定进程身份。
	pid      int            // 用于诊断的进程标识。
	handle   syscall.Handle // 固定进程对象的内核句柄。
	exitCode uint32         // 已确认退出时的系统退出码。
} // 结束固定进程结构。

// acquireUpdaterLock 通过命名内核对象的唯一存在性排斥同路径的其他助手。
func acquireUpdaterLock(exe string) (func(), error) { // 定义助手排他锁。
	normalized, err := filepath.Abs(exe) // 规范化安装路径。
	if err != nil {                      // 路径解析失败时不能可靠加锁。
		return nil, err // 返回路径错误。
	} // 结束绝对路径检查。
	if resolved, resolveErr := filepath.EvalSymlinks(normalized); resolveErr == nil { // 合并同一程序的符号链接别名。
		normalized = resolved // 使用程序的实际路径。
	} // 结束路径别名处理。
	digest := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(normalized))))            // 忽略 Windows 路径大小写并生成唯一摘要。
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf("Global\\ABGI-Updater-%x", digest)) // 使用跨会话唯一内核对象名称。
	if err != nil {                                                                         // 无效路径名不能建立锁。
		return nil, err // 返回互斥名称错误。
	} // 结束互斥名称编码。
	createMutex := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")   // 加载系统命名互斥创建入口。
	handle, _, callErr := createMutex.Call(0, 0, uintptr(unsafe.Pointer(name))) // 以存在性占用互斥，避免线程所有权与协程调度冲突。
	if handle == 0 {                                                            // 内核对象创建失败时拒绝并发执行。
		return nil, fmt.Errorf("创建更新助手互斥失败：%w", callErr) // 返回系统互斥错误。
	} // 结束互斥创建检查。
	if errors.Is(callErr, syscall.ERROR_ALREADY_EXISTS) { // 已有命名对象表示同一安装已有助手运行。
		_ = syscall.CloseHandle(syscall.Handle(handle)) // 关闭重复打开的句柄。
		return nil, errors.New("同一安装目录已有重启助手正在执行")      // 明确拒绝重复重启。
	} // 结束重复助手检查。
	return func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }, nil // 最后句柄关闭后自动释放进程间排他状态。
} // 结束助手排他锁。

// openTrackedProcess 打开可查询、等待和终止的固定进程句柄。
func openTrackedProcess(pid int) (*trackedProcess, error) { // 定义进程跟踪初始化。
	if pid <= 0 { // 禁止打开系统空闲进程或负数标识。
		return nil, errors.New("进程 PID 必须为正数") // 返回无效进程错误。
	} // 结束进程标识检查。
	const processRights = uint32(0x00100000 | 0x1000 | 0x0001)            // 请求同步、有限查询和终止目标进程的权限。
	handle, err := syscall.OpenProcess(processRights, false, uint32(pid)) // 通过句柄固定进程身份。
	if err != nil {                                                       // 区分不存在与权限等系统错误。
		if errors.Is(err, syscall.Errno(87)) { // Windows 对不存在的有效 PID 返回参数无效。
			return &trackedProcess{pid: pid}, nil // 保存明确的已退出状态，后续不再按 PID 查询。
		} // 结束已消失进程处理。
		return nil, fmt.Errorf("打开 PID=%d 的进程句柄失败：%w", pid, err) // 访问失败绝不能被当作进程退出。
	} // 结束进程句柄错误检查。
	return &trackedProcess{pid: pid, handle: handle}, nil // 返回已固定的进程对象。
} // 结束固定进程初始化。

// waitExit 等待固定对象退出，系统查询失败明确返回错误。
func (process *trackedProcess) waitExit(timeout time.Duration) (bool, error) { // 定义固定对象退出确认。
	if process.handle == 0 { // 初始化时已明确不存在的进程视为退出。
		return true, nil // 返回已确认的退出状态。
	} // 结束已退出状态处理。
	milliseconds := uint32(0) // 默认只立即检查状态。
	if timeout > 0 {          // 正等待期限向上取整避免提前结束。
		milliseconds = uint32((timeout + time.Millisecond - 1) / time.Millisecond) // 转换成 Windows 等待毫秒数。
	} // 结束等待期限转换。
	event, err := syscall.WaitForSingleObject(process.handle, milliseconds) // 等待同一个内核进程对象。
	if err != nil {                                                         // 等待接口失败不能作为退出证据。
		return false, fmt.Errorf("等待 PID=%d 的进程句柄失败：%w", process.pid, err) // 返回具体等待错误。
	} // 结束等待接口错误处理。
	switch event { // 解析内核等待结果。
	case syscall.WAIT_OBJECT_0: // 进程对象被置位表示确实退出。
		if err = syscall.GetExitCodeProcess(process.handle, &process.exitCode); err != nil { // 读取真实进程退出码。
			return false, fmt.Errorf("读取 PID=%d 的退出码失败：%w", process.pid, err) // 查询失败时保持保守状态。
		} // 结束退出码读取检查。
		return true, nil // 返回已确认的进程退出。
	case uint32(syscall.WAIT_TIMEOUT): // 等待超时表示目标对象仍未退出。
		return false, nil // 返回目标仍在运行。
	default: // 其他状态不允许推断成功退出。
		return false, fmt.Errorf("PID=%d 返回未知等待结果=%d", process.pid, event) // 返回未知系统结果。
	} // 结束等待结果判断。
} // 结束固定对象退出确认。

// running 查询固定句柄而非再次搜索可能已经复用的 PID。
func (process *trackedProcess) running() (bool, error) { // 定义进程存活检查。
	exited, err := process.waitExit(0) // 立即读取同一进程对象的状态。
	return !exited, err                // 同时保留查询错误，调用方不能将错误视为退出。
} // 结束进程存活检查。

// terminate 仅终止固定目标进程，不递归杀死它启动的重启助手。
func (process *trackedProcess) terminate() error { // 定义单进程强制退出。
	if process.handle == 0 { // 已确认不存在的进程无需终止。
		return nil // 返回无需终止。
	} // 结束不存在进程处理。
	return syscall.TerminateProcess(process.handle, 1) // 通过固定句柄终止本次目标对象。
} // 结束目标进程强制退出。

// close 释放本助手持有的进程句柄，不影响主程序继续运行。
func (process *trackedProcess) close() { // 定义进程句柄清理。
	if process.handle != 0 { // 仅关闭有效句柄。
		_ = syscall.CloseHandle(process.handle) // 释放内核进程引用。
		process.handle = 0                      // 防止重复关闭句柄。
	} // 结束句柄有效性检查。
} // 结束固定进程句柄清理。

// terminateProcessesByImagePath 清理仍运行旧备份映像的进程，覆盖 OneRemote 启动的独立 ABGI 子进程。
func terminateProcessesByImagePath(imagePath string, excludePID int, log func(string, ...any)) error {
	targetPath := canonicalProcessImagePath(imagePath)
	if targetPath == "" {
		return nil
	}
	targetName := filepath.Base(targetPath)
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return fmt.Errorf("创建进程快照失败: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	err = windows.Process32First(snapshot, &entry)
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("枚举进程失败: %w", err)
	}
	for {
		pid := int(entry.ProcessID)
		if pid != excludePID && strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), targetName) {
			if err := terminateMatchingProcess(pid, targetPath, log); err != nil {
				return err
			}
		}
		err = windows.Process32Next(snapshot, &entry)
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("枚举进程失败: %w", err)
		}
	}
}

// terminateMatchingProcess 先核验完整映像路径，再终止匹配的旧进程，避免 PID 复用误杀其他程序。
func terminateMatchingProcess(pid int, targetPath string, log func(string, ...any)) error {
	const access = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.PROCESS_TERMINATE | windows.SYNCHRONIZE
	handle, err := windows.OpenProcess(access, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		return fmt.Errorf("打开旧备份进程 PID=%d 失败: %w", pid, err)
	}
	defer windows.CloseHandle(handle)

	actualPath, err := queryProcessImagePath(handle)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		return fmt.Errorf("读取旧备份进程 PID=%d 路径失败: %w", pid, err)
	}
	if !strings.EqualFold(canonicalProcessImagePath(actualPath), targetPath) {
		return nil
	}
	state, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		return fmt.Errorf("检查旧备份进程 PID=%d 状态失败: %w", pid, err)
	}
	if state != uint32(windows.WAIT_TIMEOUT) {
		return nil
	}
	log("发现仍运行的旧备份进程，准备终止 PID=%d，路径=%s", pid, actualPath)
	if err := windows.TerminateProcess(handle, 1); err != nil && !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return fmt.Errorf("终止旧备份进程 PID=%d 失败: %w", pid, err)
	}
	state, err = windows.WaitForSingleObject(handle, 10*1000)
	if err != nil {
		return fmt.Errorf("等待旧备份进程 PID=%d 退出失败: %w", pid, err)
	}
	if state != uint32(windows.WAIT_OBJECT_0) {
		return fmt.Errorf("旧备份进程 PID=%d 终止后仍未退出", pid)
	}
	log("旧备份进程已退出，PID=%d", pid)
	return nil
}

// queryProcessImagePath 读取固定进程句柄对应的完整映像路径。
func queryProcessImagePath(handle windows.Handle) (string, error) {
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer[:size]), nil
}

// canonicalProcessImagePath 统一路径大小写和分隔符，兼容 Windows 的路径别名。
func canonicalProcessImagePath(path string) string {
	path = strings.ToLower(filepath.Clean(strings.TrimSpace(path)))
	path = strings.TrimPrefix(path, `\\?\`)
	return strings.TrimPrefix(path, `\??\`)
}
