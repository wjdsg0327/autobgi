//go:build windows

package moongazer

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 同步关闭时，望月最多等 20 秒导出快照、5 秒关闭助手，再留 1 秒接收结果。
const desktopExitGrace = 28 * time.Second

// errDesktopAccessDenied 在普通权限调试 ABGI 遇到提权望月进程时返回明确提示。
var errDesktopAccessDenied = errors.New("无法访问提权运行的望月进程，请以管理员身份运行 ABGI 后再操作")

// desktopProcess 每次按保存的本机程序路径查找当前实例，也能识别在 ABGI 外启动的望月。
func desktopProcess(ctx context.Context, exe, action string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !localPath(exe) || !strings.EqualFold(filepath.Base(exe), "Moongazer.exe") {
		return false, errors.New("请选择本机 Moongazer.exe 的绝对路径")
	}
	// 解析目录联接、短文件名和盘符大小写。链接指向其它程序或网络位置时拒绝执行。
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return false, fmt.Errorf("读取望月程序路径失败：%w", err)
	}
	if !localPath(exe) || !strings.EqualFold(filepath.Base(exe), "Moongazer.exe") || !regularFile(exe) {
		return false, errors.New("望月路径必须指向本机的 Moongazer.exe 文件")
	}
	processes, err := desktopInstances(ctx, exe)
	if err != nil {
		return false, err
	}
	defer processes.close()
	running := len(processes) != 0
	switch action {
	case "status":
		return running, nil
	case "start":
		if running {
			return true, nil
		}
		return launchDesktop(ctx, exe)
	case "stop":
		if !running {
			return false, nil
		}
		return stopDesktop(ctx, exe, processes)
	default:
		return running, errors.New("不支持的望月进程操作")
	}
}

// desktopHandles 只保存经过完整路径核对的活动进程，持有句柄期间 Windows 不会复用其 PID。
type desktopHandles map[uint32]windows.Handle

// close 释放本轮枚举固定的进程对象，后续查询重新枚举。
func (processes desktopHandles) close() {
	for _, handle := range processes {
		windows.CloseHandle(handle)
	}
}

// desktopInstances 只收集本会话、本用户、指定程序路径下以桌面模式运行的实例。
func desktopInstances(ctx context.Context, exe string) (desktopHandles, error) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		return nil, fmt.Errorf("读取当前 Windows 会话失败：%w", err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("读取当前 Windows 用户失败：%w", err)
	}
	candidates := []string{exe}
	if copyExe := elevatedDesktopCopy(exe, user.User.Sid); copyExe != "" && copyExe != exe {
		candidates = append(candidates, copyExe)
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("读取 Windows 进程列表失败：%w", err)
	}
	defer windows.CloseHandle(snapshot)
	processes := make(desktopHandles)
	base := filepath.Base(exe)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if err = ctx.Err(); err != nil {
			break
		}
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), base) {
			continue
		}
		var handle windows.Handle
		handle, err = openDesktopInstance(entry.ProcessID, candidates, session, user.User.Sid)
		if err != nil {
			break
		}
		if handle != 0 {
			processes[entry.ProcessID] = handle
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		processes.close()
		return nil, fmt.Errorf("核对望月进程失败：%w", err)
	}
	return processes, nil
}

// matchesCandidate 判断规范化后的进程镜像路径是否属于当前项目程序或其提权运行副本。
func matchesCandidate(path string, candidates []string) bool {
	for _, candidate := range candidates {
		if path == candidate {
			return true
		}
	}
	return false
}

// queryProcessImage 取得进程真实镜像路径并还原大小写与目录联接。
func queryProcessImage(handle windows.Handle, candidates []string) (string, error) {
	var image [32768]uint16
	size := uint32(len(image))
	if err := windows.QueryFullProcessImageName(handle, 0, &image[0], &size); err != nil {
		return "", err
	}
	actual := filepath.Clean(strings.TrimPrefix(windows.UTF16ToString(image[:size]), `\\?\`))
	if !matchesCandidate(actual, candidates) && localPath(actual) {
		if resolved, err := filepath.EvalSymlinks(actual); err == nil {
			actual = resolved
		}
	}
	return actual, nil
}

// openDesktopInstance 返回经过路径、所有者和启动模式核对的活动进程句柄。
func openDesktopInstance(pid uint32, candidates []string, session uint32, owner *windows.SID) (windows.Handle, error) {
	var processSession uint32
	err := windows.ProcessIdToSessionId(pid, &processSession)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) || err == nil && processSession != session {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return 0, nil
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		limited, limitedErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if errors.Is(limitedErr, windows.ERROR_INVALID_PARAMETER) {
			return 0, nil
		}
		if limitedErr != nil {
			if errors.Is(limitedErr, windows.ERROR_ACCESS_DENIED) {
				return 0, errDesktopAccessDenied
			}
			return 0, limitedErr
		}
		actual, queryErr := queryProcessImage(limited, candidates)
		windows.CloseHandle(limited)
		if errors.Is(queryErr, windows.ERROR_INVALID_PARAMETER) {
			return 0, nil
		}
		if queryErr == nil && !matchesCandidate(actual, candidates) {
			return 0, nil
		}
		return 0, errDesktopAccessDenied
	}
	if err != nil {
		return 0, err
	}
	actual, err := queryProcessImage(handle, candidates)
	matched := false
	if err == nil && matchesCandidate(actual, candidates) {
		matched, err = isDesktopInstance(handle, session, owner)
	}
	state, waitErr := windows.WaitForSingleObject(handle, 0)
	if matched && err == nil && waitErr == nil && state == uint32(windows.WAIT_TIMEOUT) {
		return handle, nil
	}
	windows.CloseHandle(handle)
	if state == windows.WAIT_OBJECT_0 && waitErr == nil {
		return 0, nil
	}
	return 0, errors.Join(err, waitErr)
}

// isDesktopCommandArgs 判断命令行参数是否属于望月桌面主实例，排除无窗口助手及管理命令。
func isDesktopCommandArgs(args []string) bool {
	if len(args) < 2 {
		return true
	}
	switch args[1] {
	case "--capture", "--capture-task", "--unauthorize", "--authorize-app", "--refresh-app":
		return false
	default:
		return true
	}
}

// isDesktopInstance 在同一进程对象上验证会话、用户并排除上游的无窗口助手与短暂管理模式。
func isDesktopInstance(handle windows.Handle, session uint32, owner *windows.SID) (bool, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(handle, windows.TOKEN_QUERY, &token); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return false, errDesktopAccessDenied
		}
		return false, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil || !user.User.Sid.Equals(owner) {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return false, errDesktopAccessDenied
		}
		return false, err
	}
	// 从已经打开的进程句柄再次核对会话，与上方的用户检查使用同一个对象。
	var actualSession, size uint32
	err = windows.GetTokenInformation(token, windows.TokenSessionId, (*byte)(unsafe.Pointer(&actualSession)), uint32(unsafe.Sizeof(actualSession)), &size)
	if err != nil || actualSession != session {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return false, errDesktopAccessDenied
		}
		return false, err
	}
	// Windows 命令行至多 32767 个 UTF-16 单元。内核返回的结构与文本位于同一缓冲区。
	var data [32768 + 16]uint16
	var used uint32
	if err := windows.NtQueryInformationProcess(handle, windows.ProcessCommandLineInformation, unsafe.Pointer(&data[0]), uint32(unsafe.Sizeof(data)), &used); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return false, errDesktopAccessDenied
		}
		return false, fmt.Errorf("读取望月启动模式失败：%w", err)
	}
	line := (*windows.NTUnicodeString)(unsafe.Pointer(&data[0])).String()
	if line == "" {
		return false, errors.New("无法确认望月的启动模式")
	}
	args, err := windows.DecomposeCommandLine(line)
	if err != nil {
		return false, err
	}
	return isDesktopCommandArgs(args), nil
}

// 望月关闭窗口会进入托盘。Tao 的隐藏窗口在托盘下仍属于主事件循环线程。
const desktopEventClass = "Tao Thread Event Target"

var (
	postDesktopThreadMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PostThreadMessageW")
	desktopThreadOwner       = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessIdOfThread")
	visitDesktopWindow       = windows.NewCallback(requestDesktopQuit)
)

// desktopQuitRequest 按桌面实例记录已通知的主线程，避免重复投递退出消息。
type desktopQuitRequest struct {
	processes desktopHandles
	sent      map[uint32]bool
}

// requestDesktopQuit 在已验证的进程内锁定线程归属，再向其事件循环投递 WM_QUIT。
func requestDesktopQuit(hwnd windows.HWND, request *desktopQuitRequest) uintptr {
	var pid uint32
	tid, err := windows.GetWindowThreadProcessId(hwnd, &pid)
	if err != nil || request.processes[pid] == 0 || request.sent[pid] {
		return 1
	}
	var class [64]uint16
	n, err := windows.GetClassName(hwnd, &class[0], int32(len(class)))
	if err != nil || windows.UTF16ToString(class[:n]) != desktopEventClass {
		return 1
	}
	// 保持线程句柄并重新核对进程 ID，确保消息不会送到复用了线程号的其他程序。
	thread, err := windows.OpenThread(windows.THREAD_QUERY_LIMITED_INFORMATION, false, tid)
	if err == nil {
		defer windows.CloseHandle(thread)
		if owner, _, _ := desktopThreadOwner.Call(uintptr(thread)); uint32(owner) == pid {
			if posted, _, _ := postDesktopThreadMessage.Call(uintptr(tid), 0x0012, 0, 0); posted != 0 {
				request.sent[pid] = true
			}
		}
	}
	return 1
}

// stopDesktop 只通知桌面主线程，让客户端自行保存快照并关闭助手。
func stopDesktop(ctx context.Context, exe string, processes desktopHandles) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	request := desktopQuitRequest{processes: processes, sent: make(map[uint32]bool)}
	if err := windows.EnumWindows(visitDesktopWindow, unsafe.Pointer(&request)); err != nil {
		return true, fmt.Errorf("检查望月窗口失败，请从望月托盘菜单退出：%w", err)
	}
	if len(request.sent) == 0 {
		return confirmDesktopStopped(ctx, exe, "未能通知望月的桌面窗口，请从望月托盘菜单退出")
	}
	if _, err := processes.wait(ctx, desktopExitGrace); err != nil {
		return true, err
	}
	return confirmDesktopStopped(ctx, exe, "望月仍在运行，请等待快照保存完成，或从望月托盘菜单退出")
}

// wait 只等待本次操作已持有的进程对象，支持请求取消，完整退出时立即返回。
func (processes desktopHandles) wait(ctx context.Context, timeout time.Duration) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		exited := true
		for _, handle := range processes {
			state, err := windows.WaitForSingleObject(handle, 0)
			if err != nil {
				return false, fmt.Errorf("等待望月退出失败：%w", err)
			}
			if state != windows.WAIT_OBJECT_0 {
				exited = false
				break
			}
		}
		if exited || !time.Now().Before(deadline) {
			return exited, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// confirmDesktopStopped 重新枚举，包括关闭期间新出现的同路径实例，结果与下次状态查询一致。
func confirmDesktopStopped(ctx context.Context, exe, message string) (bool, error) {
	remaining, err := desktopInstances(ctx, exe)
	defer remaining.close()
	if err != nil {
		return false, err
	}
	if len(remaining) != 0 {
		return true, errors.New(message)
	}
	return false, nil
}
