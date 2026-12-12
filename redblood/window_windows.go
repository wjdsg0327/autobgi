//go:build windows

package redblood

import (
	"auto-bgi/desktopcapture" // 统一窗口坐标与截图的物理像素上下文。
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type redBloodNativeRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type redBloodNativePoint struct {
	X int32
	Y int32
}

var (
	redBloodUser32                   = syscall.NewLazyDLL("user32.dll")
	redBloodGetForegroundWindow      = redBloodUser32.NewProc("GetForegroundWindow")
	redBloodGetWindowThreadProcessID = redBloodUser32.NewProc("GetWindowThreadProcessId")
	redBloodGetClientRect            = redBloodUser32.NewProc("GetClientRect")
	redBloodClientToScreen           = redBloodUser32.NewProc("ClientToScreen")
)

// GenshinWindow 同时标识原神进程、窗口和客户区，用于在耗时识图前后核对目标。
type GenshinWindow struct {
	Handle uintptr
	PID    uint32
	Bounds image.Rectangle
}

// ErrGenshinNotForeground 表示当前没有可操作的前台原神窗口。
var ErrGenshinNotForeground = errors.New("前台窗口不是原神")

// GenshinProcessRunning 枚举当前 Windows 会话的进程名，区分游戏未启动和游戏未置前台。
func GenshinProcessRunning() (bool, error) {
	var currentSession uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &currentSession); err != nil {
		return false, fmt.Errorf("读取当前 Windows 会话失败: %w", err)
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, fmt.Errorf("枚举原神进程失败: %w", err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		if isGenshinProcessName(windows.UTF16ToString(entry.ExeFile[:])) {
			// 其他远程桌面会话中的游戏不能被本机值班表截取。
			var session uint32
			sessionErr := windows.ProcessIdToSessionId(entry.ProcessID, &session)
			if sessionErr == nil && session == currentSession {
				return true, nil
			}
			if sessionErr != nil && !errors.Is(sessionErr, windows.ERROR_INVALID_PARAMETER) {
				return false, fmt.Errorf("读取原神进程会话失败: %w", sessionErr)
			}
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	if err == windows.ERROR_NO_MORE_FILES {
		return false, nil
	}
	return false, fmt.Errorf("枚举原神进程失败: %w", err)
}

// ForegroundGenshinWindow 让红血检测和监控使用同一进程校验及物理像素坐标。
func ForegroundGenshinWindow() (GenshinWindow, error) {
	var window GenshinWindow
	err := desktopcapture.WithPhysicalPixels(func() error {
		var err error
		window, err = readForegroundGenshinWindow()
		return err
	})
	return window, err
}

// redBloodDetectionBounds 保留红血检测所需的区域接口。
func redBloodDetectionBounds() (image.Rectangle, error) {
	window, err := ForegroundGenshinWindow()
	return window.Bounds, err
}

// readForegroundGenshinWindow 在同一次窗口查询中读取身份和客户区，避免混用两扇窗口。
func readForegroundGenshinWindow() (GenshinWindow, error) {
	hwnd, _, _ := redBloodGetForegroundWindow.Call()
	if hwnd == 0 {
		return GenshinWindow{}, ErrGenshinNotForeground
	}

	var processID uint32
	if threadID, _, callErr := redBloodGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&processID))); threadID == 0 || processID == 0 {
		return GenshinWindow{}, fmt.Errorf("无法读取前台窗口进程: %v", callErr)
	}
	processName, err := redBloodProcessName(processID)
	if err != nil {
		return GenshinWindow{}, fmt.Errorf("读取前台窗口进程失败: %w", err)
	}
	if !isGenshinProcessName(processName) {
		return GenshinWindow{}, fmt.Errorf("%w: %s", ErrGenshinNotForeground, processName)
	}

	var clientRect redBloodNativeRect
	if result, _, callErr := redBloodGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&clientRect))); result == 0 {
		return GenshinWindow{}, fmt.Errorf("读取原神客户区失败: %v", callErr)
	}

	topLeft := redBloodNativePoint{X: clientRect.Left, Y: clientRect.Top}
	bottomRight := redBloodNativePoint{X: clientRect.Right, Y: clientRect.Bottom}
	if result, _, callErr := redBloodClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&topLeft))); result == 0 {
		return GenshinWindow{}, fmt.Errorf("转换原神客户区左上角失败: %v", callErr)
	}
	if result, _, callErr := redBloodClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&bottomRight))); result == 0 {
		return GenshinWindow{}, fmt.Errorf("转换原神客户区右下角失败: %v", callErr)
	}

	bounds := image.Rect(int(topLeft.X), int(topLeft.Y), int(bottomRight.X), int(bottomRight.Y))
	if bounds.Empty() {
		return GenshinWindow{}, fmt.Errorf("原神客户区尺寸为空")
	}
	return GenshinWindow{Handle: hwnd, PID: processID, Bounds: bounds}, nil
}

func redBloodProcessName(processID uint32) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, processID)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)

	buffer := make([]uint16, windows.MAX_PATH*4)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return filepath.Base(windows.UTF16ToString(buffer[:size])), nil
}

func isGenshinProcessName(processName string) bool {
	return strings.EqualFold(processName, "YuanShen.exe") ||
		strings.EqualFold(processName, "GenshinImpact.exe")
}
