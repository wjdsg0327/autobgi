package control

import (
	"auto-bgi/autoLog"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	bgiInitMu         sync.Mutex
	bgiDLL            *windows.LazyDLL
	bgiInitialized    bool
	bgiCallMu         sync.Mutex
	procStartAndClick *windows.LazyProc
	procFreeString    *windows.LazyProc
)

// StartBgiDesktopAvatar 加载桌面分身 DLL 并解析调用所需的导出函数。
func StartBgiDesktopAvatar(dllPath string) error {
	bgiInitMu.Lock()
	defer bgiInitMu.Unlock()
	if bgiInitialized {
		return nil
	}

	// 进程级开启 Per-Monitor V2 DPI 感知，匹配 DLL 的桌面自动化坐标。
	user32 := windows.NewLazySystemDLL("user32.dll")
	user32.NewProc("SetProcessDpiAwarenessContext").Call(^uintptr(3))

	dll := windows.NewLazyDLL(dllPath)
	if err := dll.Load(); err != nil {
		return fmt.Errorf("加载 DLL 失败: %w", err)
	}
	startAndClick := dll.NewProc("start_bgi_and_click_clone")
	if err := startAndClick.Find(); err != nil {
		return fmt.Errorf("未找到导出函数 start_bgi_and_click_clone: %w", err)
	}
	freeString := dll.NewProc("free_string")
	if err := freeString.Find(); err != nil {
		return fmt.Errorf("未找到导出函数 free_string: %w", err)
	}

	bgiDLL = dll
	procStartAndClick = startAndClick
	procFreeString = freeString
	bgiInitialized = true
	return nil
}

// StartBGIAndConnect 启动 BGI 并点击「桌面分身 -> 启动并连接」。
func StartBGIAndConnect(dllPath, bgiPath string) error {
	// 检查当前进程是否为管理员权限，避免被 Windows UIPI 静默拦截聚焦和点击
	if !windows.GetCurrentProcessToken().IsElevated() {
		autoLog.Sugar.Warn("当前 Go 进程未以管理员身份运行，Windows 会拦截对 BetterGI 的窗口聚焦和点击操作")
	}

	if err := StartBgiDesktopAvatar(dllPath); err != nil {
		return err
	}

	bgiCallMu.Lock()
	defer bgiCallMu.Unlock()

	errCh := make(chan error, 1)

	go func() {
		// 锁定到独立 OS 线程执行 COM/UIA；协程结束后不 Unlock，让 Go 自动回收该线程
		runtime.LockOSThread()

		pathPtr, err := windows.BytePtrFromString(bgiPath)
		if err != nil {
			errCh <- fmt.Errorf("路径转换失败: %w", err)
			return
		}

		errPtr, _, _ := procStartAndClick.Call(uintptr(unsafe.Pointer(pathPtr)))
		if errPtr != 0 {
			errMsg := windows.BytePtrToString((*byte)(unsafe.Pointer(errPtr)))
			procFreeString.Call(errPtr)
			errCh <- errors.New(errMsg)
			return
		}

		errCh <- nil
	}()

	callErr := <-errCh
	if callErr != nil {
		autoLog.Sugar.Errorf("StartBGIAndConnect 执行失败: %v", callErr)
	}
	return callErr
}
