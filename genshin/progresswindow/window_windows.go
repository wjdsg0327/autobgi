//go:build windows

package progresswindow

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	registerClass     = user32.NewProc("RegisterClassExW")
	createWindow      = user32.NewProc("CreateWindowExW")
	defWindowProc     = user32.NewProc("DefWindowProcW")
	destroyWindow     = user32.NewProc("DestroyWindow")
	getMessage        = user32.NewProc("GetMessageW")
	translateMessage  = user32.NewProc("TranslateMessage")
	dispatchMessage   = user32.NewProc("DispatchMessageW")
	postQuitMessage   = user32.NewProc("PostQuitMessage")
	setTimer          = user32.NewProc("SetTimer")
	sendMessage       = user32.NewProc("SendMessageW")
	setWindowText     = user32.NewProc("SetWindowTextW")
	setWindowLong     = user32.NewProc("SetWindowLongW")
	showWindow        = user32.NewProc("ShowWindow")
	loadCursor        = user32.NewProc("LoadCursorW")
	getSystemMetrics  = user32.NewProc("GetSystemMetrics")
	getWindowStation  = user32.NewProc("GetProcessWindowStation")
	getUserObjectInfo = user32.NewProc("GetUserObjectInformationW")
	getModuleHandle   = syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW")
	initControls      = syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControlsEx")
	getStockObject    = syscall.NewLazyDLL("gdi32.dll").NewProc("GetStockObject")
	classOnce         sync.Once
	classErr          error
	windows           sync.Map
	windowCallback    = syscall.NewCallback(windowProc)
)

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

type message struct {
	window         uintptr
	id             uint32
	wparam, lparam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

type nativeWindow struct {
	model                              *Window
	handle, stage, detail, counts, bar uintptr
	terminalAt                         time.Time
	last                               view
	rendered                           bool
}

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// Start 在专用界面线程创建原生控件；失败交回调用方记录，不中断更新。
func Start() (*Window, error) {
	w := &Window{done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		// 此 goroutine 结束时销毁专用系统线程，避免残留的退出消息被其他窗口复用。
		runtime.LockOSThread()
		defer close(w.done)
		n, err := newNativeWindow(w)
		ready <- err
		if err != nil {
			return
		}
		defer windows.Delete(n.handle)
		defer destroyWindow.Call(n.handle)
		var msg message
		for {
			result, _, messageErr := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(result) == -1 {
				fmt.Fprintln(os.Stderr, "原生进度窗口消息循环失败:", messageErr)
				return
			}
			if result == 0 {
				return
			}
			translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	if err := <-ready; err != nil {
		return nil, err
	}
	return w, nil
}

// newNativeWindow 仅在可交互窗口站创建界面，服务会话不伪称已弹出窗口。
func newNativeWindow(w *Window) (*nativeWindow, error) {
	station, _, stationErr := getWindowStation.Call()
	if station == 0 {
		return nil, fmt.Errorf("读取 Windows 窗口站: %v", stationErr)
	}
	var flags struct {
		inherit, reserved int32
		value             uint32
	}
	var needed uint32
	if ok, _, infoErr := getUserObjectInfo.Call(station, 1, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags), uintptr(unsafe.Pointer(&needed))); ok == 0 {
		return nil, fmt.Errorf("读取 Windows 桌面状态: %v", infoErr)
	}
	if flags.value&1 == 0 {
		return nil, fmt.Errorf("当前 Windows 会话没有可交互桌面，无法显示原神更新窗口")
	}
	instance, _, _ := getModuleHandle.Call(0)
	classOnce.Do(func() {
		controls := struct{ Size, Classes uint32 }{8, 0x20}
		if ok, _, err := initControls.Call(uintptr(unsafe.Pointer(&controls))); ok == 0 {
			classErr = fmt.Errorf("初始化进度控件: %v", err)
			return
		}
		cursor, _, _ := loadCursor.Call(0, 32512)
		wc := windowClass{size: uint32(unsafe.Sizeof(windowClass{})), proc: windowCallback, instance: instance, cursor: cursor, background: 16, name: wide("ABGI.Genshin.Update.Progress")}
		if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
			classErr = fmt.Errorf("注册更新窗口: %v", err)
		}
	})
	if classErr != nil {
		return nil, classErr
	}
	width, _, _ := getSystemMetrics.Call(0)
	height, _, _ := getSystemMetrics.Call(1)
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("ABGI.Genshin.Update.Progress"))), uintptr(unsafe.Pointer(wide("ABGI · 原神更新"))), 0x00CA0000, uintptr(max(0, (int(width)-620)/2)), uintptr(max(0, (int(height)-300)/2)), 620, 300, 0, 0, instance, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("创建更新窗口: %v", err)
	}
	n := &nativeWindow{model: w, handle: hwnd}
	windows.Store(hwnd, n)
	child := func(class, text string, style uintptr, x, y, width, height int, id uintptr) uintptr {
		h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(text))), 0x50000000|style, uintptr(x), uintptr(y), uintptr(width), uintptr(height), hwnd, id, instance, 0)
		font, _, _ := getStockObject.Call(17)
		sendMessage.Call(h, 0x30, font, 1)
		return h
	}
	n.stage = child("STATIC", "准备更新", 0, 20, 16, 570, 40, 101)
	n.bar = child("msctls_progress32", "", 8, 20, 62, 570, 22, 102)
	n.counts = child("STATIC", "", 0, 20, 94, 570, 22, 103)
	n.detail = child("EDIT", "", 0x0800|0x0004|0x0040, 20, 122, 570, 78, 104)
	footer := child("STATIC", "关闭此窗口后更新仍在后台继续；结束后窗口自动关闭。", 0, 20, 218, 570, 24, 105)
	if n.stage == 0 || n.bar == 0 || n.counts == 0 || n.detail == 0 || footer == 0 {
		destroyWindow.Call(hwnd)
		windows.Delete(hwnd)
		return nil, fmt.Errorf("创建更新窗口控件失败")
	}
	sendMessage.Call(n.bar, 0x406, 0, 1000) // PBM_SETRANGE32
	if timer, _, err := setTimer.Call(hwnd, 1, 100, 0); timer == 0 {
		destroyWindow.Call(hwnd)
		windows.Delete(hwnd)
		return nil, fmt.Errorf("创建窗口刷新定时器: %v", err)
	}
	showWindow.Call(hwnd, 5)
	return n, nil
}

func windowProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0010: // WM_CLOSE：只关闭界面，不发送任务取消信号。
		destroyWindow.Call(hwnd)
		return 0
	case 0x0002: // WM_DESTROY
		postQuitMessage.Call(0)
		return 0
	case 0x0011: // WM_QUERYENDSESSION：不阻止系统关机。
		return 1
	case 0x0113: // WM_TIMER：由界面线程读取最新显示快照。
		if value, ok := windows.Load(hwnd); ok {
			value.(*nativeWindow).render()
		}
		return 0
	}
	result, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return result
}

// render 只运行在窗口线程，更新控件并自动结束终态提示。
func (n *nativeWindow) render() {
	v := n.model.snapshot()
	if !n.rendered || n.last != v {
		setWindowText.Call(n.stage, uintptr(unsafe.Pointer(wide(v.stage))))
		setWindowText.Call(n.detail, uintptr(unsafe.Pointer(wide(v.detail))))
		setWindowText.Call(n.counts, uintptr(unsafe.Pointer(wide(v.counts))))
		marquee := uintptr(1)
		style := uintptr(0x50000008)
		if v.determinate {
			marquee = 0
			style = 0x50000000
		}
		setWindowLong.Call(n.bar, ^uintptr(15), style) // GWL_STYLE = -16; remove PBS_MARQUEE for PBM_SETPOS.
		sendMessage.Call(n.bar, 0x40A, marquee, 30)    // PBM_SETMARQUEE
		if v.determinate {
			sendMessage.Call(n.bar, 0x402, uintptr(v.position), 0)
		}
		n.last, n.rendered = v, true
	}
	if v.finished {
		if n.terminalAt.IsZero() {
			n.terminalAt = time.Now()
		}
		if time.Since(n.terminalAt) >= time.Second {
			destroyWindow.Call(n.handle)
		}
	}
}
