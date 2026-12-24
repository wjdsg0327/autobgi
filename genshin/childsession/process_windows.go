//go:build windows

package childsession

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// childProcess 的句柄绑定同一个内核进程对象，防止 PID 复用后误终止其他进程。
type childProcess struct {
	handle    windows.Handle
	pid       uint32
	arguments []string
	createdAt time.Time
}

// close 仅释放本轮句柄，不会影响该进程的运行状态。
func (process childProcess) close() {
	if process.handle != 0 {
		windows.CloseHandle(process.handle)
	}
}

// closeProcesses 统一释放枚举期间已经通过身份核对的句柄。
func closeProcesses(processes []childProcess) {
	for _, process := range processes {
		process.close()
	}
}

// findChildProcesses 先按会话过滤，再核对完整路径、账号和分身启动参数。
func findChildProcesses(ctx context.Context, executable string, identity sessionIdentity) ([]childProcess, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("读取 Windows 进程列表失败: %w", err)
	}
	defer windows.CloseHandle(snapshot)
	processes := make([]childProcess, 0, 1)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if err = ctx.Err(); err != nil {
			break
		}
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "BetterGI.exe") {
			continue
		}
		var process childProcess
		process, err = openChildProcess(entry.ProcessID, executable, identity)
		if err != nil {
			break
		}
		if process.handle != 0 {
			processes = append(processes, process)
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		closeProcesses(processes)
		return nil, fmt.Errorf("核对桌面分身 BetterGI 进程失败: %w", err)
	}
	return processes, nil
}

// openChildProcess 只返回已核验的活动进程；同路径却无法核验的目标一律报错。
func openChildProcess(pid uint32, executable string, identity sessionIdentity) (result childProcess, resultErr error) {
	var processSession uint32
	if err := windows.ProcessIdToSessionId(pid, &processSession); err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return childProcess{}, nil
		}
		return childProcess{}, err
	}
	if processSession != identity.childID {
		return childProcess{}, nil
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, pid)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return childProcess{}, nil
	}
	if err != nil {
		return childProcess{}, fmt.Errorf("无法打开分身进程 %d，请以管理员身份运行 ABGI: %w", pid, err)
	}
	defer func() {
		if result.handle == 0 {
			windows.CloseHandle(handle)
		}
	}()
	state, err := windows.WaitForSingleObject(handle, 0)
	if err != nil || state == windows.WAIT_OBJECT_0 {
		return childProcess{}, err
	}
	var image [32768]uint16
	size := uint32(len(image))
	if err := windows.QueryFullProcessImageName(handle, 0, &image[0], &size); err != nil {
		return childProcess{}, err
	}
	actual, err := canonicalExecutable(windows.UTF16ToString(image[:size]))
	if err != nil {
		return childProcess{}, err
	}
	// 两端都已还原真实大小写和短路径，严格比较可避免误认大小写敏感目录中的其他程序。
	if actual != executable {
		return childProcess{}, nil
	}
	if err := verifyProcessToken(handle, identity); err != nil {
		return childProcess{}, err
	}
	arguments, err := processArguments(handle)
	if err != nil {
		return childProcess{}, err
	}
	if !hasChildInstance(arguments) {
		return childProcess{}, fmt.Errorf("分身会话中的 BetterGI 进程 %d 缺少唯一有效的 --instance childSession 标记，已拒绝操作", pid)
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &created, &exited, &kernel, &user); err != nil {
		return childProcess{}, err
	}
	state, err = windows.WaitForSingleObject(handle, 0)
	if err != nil || state == windows.WAIT_OBJECT_0 {
		return childProcess{}, err
	}
	return childProcess{handle: handle, pid: pid, arguments: arguments[1:], createdAt: time.Unix(0, created.Nanoseconds())}, nil
}

// verifyProcessToken 在同一个进程句柄上核对实际 TokenSessionId 和 TokenUser。
func verifyProcessToken(handle windows.Handle, identity sessionIdentity) error {
	var token windows.Token
	if err := windows.OpenProcessToken(handle, windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	owner, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if owner.User.Sid.String() != identity.userSID {
		return errors.New("分身 BetterGI 进程账号与已核验的分身账号不一致")
	}
	var actualSession, returned uint32
	if err := windows.GetTokenInformation(token, windows.TokenSessionId, (*byte)(unsafe.Pointer(&actualSession)), uint32(unsafe.Sizeof(actualSession)), &returned); err != nil {
		return err
	}
	if actualSession != identity.childID {
		return errors.New("分身 BetterGI 进程令牌所属会话不一致")
	}
	return nil
}

// processArguments 直接读取目标进程参数，不通过 shell 或窗口标题推测实例身份。
func processArguments(handle windows.Handle) ([]string, error) {
	var data [32768 + 16]uint16
	var returned uint32
	if err := windows.NtQueryInformationProcess(handle, windows.ProcessCommandLineInformation, unsafe.Pointer(&data[0]), uint32(unsafe.Sizeof(data)), &returned); err != nil {
		return nil, fmt.Errorf("读取分身 BetterGI 启动参数失败: %w", err)
	}
	line := (*windows.NTUnicodeString)(unsafe.Pointer(&data[0])).String()
	arguments, err := windows.DecomposeCommandLine(line)
	if err != nil {
		return nil, fmt.Errorf("分身 BetterGI 启动参数不可核验: %w", err)
	}
	if len(arguments) == 0 {
		return nil, errors.New("分身 BetterGI 没有可核验的启动参数")
	}
	return arguments, nil
}

// hasChildInstance 与 BetterGI 一致地忽略分离参数名和值的大小写，并拒绝重复标记。
func hasChildInstance(arguments []string) bool {
	count := 0
	for index := 1; index < len(arguments); index++ {
		argument := arguments[index]
		if strings.EqualFold(argument, "--instance") {
			count++
			if index+1 >= len(arguments) || !strings.EqualFold(arguments[index+1], "childSession") {
				return false
			}
			index++
		} else if name, _, found := strings.Cut(argument, "="); found && strings.EqualFold(name, "--instance") {
			// BetterGI 不支持等号写法，拒绝以免误认未解析为分身模式的进程。
			return false
		}
	}
	return count == 1
}

// canonicalExecutable 限定本机磁盘上的 BetterGI.exe，并还原目录联接和文件真实路径。
func canonicalExecutable(path string) (string, error) {
	path = strings.TrimPrefix(strings.TrimSpace(path), `\\?\`)
	if !localExecutablePath(path) {
		return "", errors.New("BetterGI 路径必须是本机磁盘上 BetterGI.exe 的绝对路径")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("解析 BetterGI 完整路径失败: %w", err)
	}
	if !localExecutablePath(resolved) {
		return "", errors.New("BetterGI 链接目标必须是本机磁盘上的 BetterGI.exe")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		if err == nil {
			err = errors.New("目标不是普通文件")
		}
		return "", fmt.Errorf("BetterGI.exe 不可用: %w", err)
	}
	return resolved, nil
}

// localExecutablePath 不接受 UNC、环境变量、备用数据流或名称不同的可执行文件。
func localExecutablePath(path string) bool {
	volume := filepath.VolumeName(path)
	return filepath.IsAbs(path) && len(volume) == 2 && volume[1] == ':' && strings.Count(path, ":") == 1 &&
		!strings.ContainsAny(path, "\x00%") && !strings.HasPrefix(path, `\\`) && strings.EqualFold(filepath.Base(path), "BetterGI.exe")
}

// stopChildProcess 只终止已固定且再次核验的进程对象，不递归结束原神或其他子进程。
func stopChildProcess(ctx context.Context, process childProcess, identity sessionIdentity) error {
	if err := validateChildSession(ctx, identity); err != nil {
		return err
	}
	if err := verifyProcessToken(process.handle, identity); err != nil {
		return err
	}
	state, err := windows.WaitForSingleObject(process.handle, 0)
	if err != nil || state == windows.WAIT_OBJECT_0 {
		return err
	}
	if err := windows.TerminateProcess(process.handle, 0); err != nil {
		if state, waitErr := windows.WaitForSingleObject(process.handle, 0); waitErr == nil && state == windows.WAIT_OBJECT_0 {
			return nil
		}
		return fmt.Errorf("结束桌面分身 BetterGI 进程 %d 失败: %w", process.pid, err)
	}
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		state, err := windows.WaitForSingleObject(process.handle, 0)
		if err != nil || state == windows.WAIT_OBJECT_0 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("等待桌面分身 BetterGI 退出超时")
		case <-ticker.C:
		}
	}
}

// launchedArgumentsMatch 要求新实例完整保留本次构造的参数，不能把旧进程视为成功。
func launchedArgumentsMatch(process childProcess, expected []string, launchedAt time.Time) bool {
	return !process.createdAt.Before(launchedAt.Add(-time.Second)) && slices.Equal(process.arguments, expected)
}
