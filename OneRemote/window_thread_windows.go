package OneRemote

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const windowCommand = win.WM_APP + 78

var (
	windowClassName   = windows.StringToUTF16Ptr("ABGI.OneRemote.Desktop")
	windowDispatchers sync.Map
	windowOwners      sync.Map
	windowPool        struct {
		sync.Mutex
		thread *rdpWindowThread
		users  int
	}
	oleLibrary              = windows.NewLazySystemDLL("ole32.dll")
	initializeOLE           = oleLibrary.NewProc("OleInitialize")
	uninitializeOLE         = oleLibrary.NewProc("OleUninitialize")
	windowUser32            = windows.NewLazySystemDLL("user32.dll")
	processWindowStation    = windowUser32.NewProc("GetProcessWindowStation")
	windowStationInfo       = windowUser32.NewProc("GetUserObjectInformationW")
	monitorFromRect         = windowUser32.NewProc("MonitorFromRect")
	setWindowText           = windowUser32.NewProc("SetWindowTextW")
	getMouseCapture         = windowUser32.NewProc("GetCapture")
	postWindowThreadMessage = windowUser32.NewProc("PostThreadMessageW")
	atlLibrary              = windows.NewLazySystemDLL("atl.dll")
	createHostedControl     = atlLibrary.NewProc("AtlAxCreateControlEx")
	initializeAxHost        = atlLibrary.NewProc("AtlAxWinInit")
	dwmLibrary              = windows.NewLazySystemDLL("dwmapi.dll")
	dwmSetWindowAttribute   = dwmLibrary.NewProc("DwmSetWindowAttribute")
)

type rdpWindowThread struct {
	commands   sync.Map
	mu         sync.Mutex
	serial     uintptr
	dispatcher win.HWND
	threadID   uint32
	done       chan struct{}
	wall       *nativeDesktopWall
}

func acquireWindowThread() (*rdpWindowThread, error) {
	windowPool.Lock()
	defer windowPool.Unlock()
	if windowPool.thread == nil {
		thread := &rdpWindowThread{done: make(chan struct{})}
		ready := make(chan error, 1)
		go thread.run(ready)
		if err := <-ready; err != nil {
			return nil, err
		}
		windowPool.thread = thread
	}
	windowPool.users++
	return windowPool.thread, nil
}

func (t *rdpWindowThread) release() {
	windowPool.Lock()
	if windowPool.thread != t || windowPool.users == 0 {
		windowPool.Unlock()
		return
	}
	windowPool.users--
	last := windowPool.users == 0
	if last {
		windowPool.thread = nil
	}
	windowPool.Unlock()
	if last {
		if posted, _, _ := postWindowThreadMessage.Call(uintptr(t.threadID), win.WM_QUIT, 0, 0); posted != 0 && win.GetCurrentThreadId() != t.threadID {
			<-t.done
		}
	}
}

func (t *rdpWindowThread) retain() bool {
	windowPool.Lock()
	defer windowPool.Unlock()
	if windowPool.thread != t || windowPool.users == 0 {
		return false
	}
	windowPool.users++
	return true
}

var registerRDPWindowClass = sync.OnceValue(func() error {
	class := win.WNDCLASSEX{
		LpszClassName: windowClassName, HInstance: win.GetModuleHandle(nil),
		LpfnWndProc: windows.NewCallback(rdpWindowProc),
		HCursor:     win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
	}
	class.CbSize = uint32(unsafe.Sizeof(class))
	if win.RegisterClassEx(&class) == 0 {
		return fmt.Errorf("注册 RDP 窗口类失败: %w", windows.GetLastError())
	}
	return nil
})

func (t *rdpWindowThread) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	station, _, _ := processWindowStation.Call()
	var flags [3]uint32
	var length uint32
	ok, _, _ := windowStationInfo.Call(station, 1, uintptr(unsafe.Pointer(&flags[0])), unsafe.Sizeof(flags), uintptr(unsafe.Pointer(&length)))
	if ok == 0 || flags[2]&1 == 0 {
		ready <- errors.New("ABGI 当前没有交互桌面")
		return
	}
	if err := errors.Join(initializeAxHost.Find(), createHostedControl.Find()); err != nil {
		ready <- err
		return
	}
	result, _, _ := initializeOLE.Call(0)
	if int32(result) < 0 {
		ready <- fmt.Errorf("初始化 OLE 失败 (0x%08X)", uint32(result))
		return
	}
	defer uninitializeOLE.Call()
	if ok, _, _ := initializeAxHost.Call(); ok == 0 {
		ready <- errors.New("无法初始化系统 ActiveX 宿主")
		return
	}
	if err := registerRDPWindowClass(); err != nil {
		ready <- err
		return
	}
	t.dispatcher = win.CreateWindowEx(0, windowClassName, nil, 0, 0, 0, 0, 0, win.HWND_MESSAGE, 0, win.GetModuleHandle(nil), nil)
	if t.dispatcher == 0 {
		ready <- errors.New("无法创建 RDP 消息窗口")
		return
	}
	windowDispatchers.Store(t.dispatcher, t)
	t.threadID = win.GetCurrentThreadId()
	defer windowDispatchers.Delete(t.dispatcher)
	defer win.DestroyWindow(t.dispatcher)
	ready <- nil
	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		if msg.Message == win.WM_LBUTTONDOWN || msg.Message == win.WM_RBUTTONDOWN {
			if client := nativeClientForWindow(msg.HWnd); client != nil && client.wall != nil {
				client.wall.activate(client)
			}
		}
		if t.wall != nil && t.wall.handleNavigation(&msg) {
			continue
		}
		// 以下分支在快捷键翻译之前拦截 Ctrl+Alt+M，随时切换本机游戏鼠标。
		if t.wall != nil && (msg.Message == win.WM_KEYDOWN || msg.Message == win.WM_SYSKEYDOWN) &&
			msg.WParam == 'M' && msg.LParam&(1<<30) == 0 &&
			win.GetKeyState(win.VK_CONTROL) < 0 && win.GetKeyState(win.VK_MENU) < 0 && win.GetKeyState(win.VK_LWIN) >= 0 && win.GetKeyState(win.VK_RWIN) >= 0 &&
			win.GetAncestor(msg.HWnd, win.GA_ROOT) == t.wall.hwnd && t.wall.visible {
			t.wall.toggleGameMouse()
			continue
		}
		// 以下分支让单独 Alt 立即释放锁定，同时保留按键继续传给远端桌面。
		if t.wall != nil && (msg.Message == win.WM_KEYDOWN || msg.Message == win.WM_SYSKEYDOWN) && msg.WParam == win.VK_MENU &&
			win.GetKeyState(win.VK_CONTROL) >= 0 && win.GetKeyState(win.VK_LWIN) >= 0 && win.GetKeyState(win.VK_RWIN) >= 0 &&
			t.wall.gameMouseActive && t.wall.gameMouseMode == gameMouseModeAuto {
			t.wall.beginAltRelease()
		}
		if t.wall != nil && (msg.Message == win.WM_KEYUP || msg.Message == win.WM_SYSKEYUP) && msg.WParam == win.VK_MENU && t.wall.altHoldRelease {
			t.wall.endAltRelease()
		}
		root := win.GetAncestor(msg.HWnd, win.GA_ROOT)
		if value, ok := windowOwners.Load(root); ok {
			client := value.(*nativeRDPClient)
			if client.wall == nil && win.IsWindowVisible(client.top) {
				if (msg.Message == win.WM_KEYDOWN || msg.Message == win.WM_SYSKEYDOWN) && msg.WParam == 'M' && msg.LParam&(1<<30) == 0 && win.GetKeyState(win.VK_CONTROL) < 0 && win.GetKeyState(win.VK_MENU) < 0 && win.GetKeyState(win.VK_LWIN) >= 0 && win.GetKeyState(win.VK_RWIN) >= 0 {
					client.toggleGameMouseHotkey()
					continue
				}
				if (msg.Message == win.WM_KEYDOWN || msg.Message == win.WM_SYSKEYDOWN) && msg.WParam == win.VK_MENU && win.GetKeyState(win.VK_CONTROL) >= 0 && win.GetKeyState(win.VK_LWIN) >= 0 && win.GetKeyState(win.VK_RWIN) >= 0 && client.gameMouseActive && client.gameMouseMode == gameMouseModeAuto {
					client.beginAltRelease()
				}
				if (msg.Message == win.WM_KEYUP || msg.Message == win.WM_SYSKEYUP) && msg.WParam == win.VK_MENU && client.altHoldRelease {
					client.endAltRelease()
				}
			}
		}
		if t.translateAccelerator(&msg) {
			continue
		}
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

func (t *rdpWindowThread) translateAccelerator(message *win.MSG) bool {
	if message.Message < win.WM_KEYFIRST || message.Message > win.WM_KEYLAST {
		return false
	}
	client := nativeInputClient(message.HWnd)
	if client == nil || client.thread != t {
		return false
	}
	if client.wall != nil {
		client.wall.trackKey(message)
	}
	return client.keyboard != nil && client.keyboard.TranslateAccelerator(message) == win.S_OK
}

func (wall *nativeDesktopWall) trackKey(message *win.MSG) {
	down := message.Message == win.WM_KEYDOWN || message.Message == win.WM_SYSKEYDOWN
	if !down && message.Message != win.WM_KEYUP && message.Message != win.WM_SYSKEYUP {
		return
	}
	for index := range wall.heldKeys {
		if sameNativeKey(&wall.heldKeys[index], message) {
			if !down {
				wall.heldKeys = append(wall.heldKeys[:index], wall.heldKeys[index+1:]...)
			}
			return
		}
	}
	if down {
		wall.heldKeys = append(wall.heldKeys, *message)
	}
}

func sameNativeKey(left, right *win.MSG) bool {
	const scanCodeAndExtendedFlag = 0x01ff0000
	return left.WParam == right.WParam && (left.LParam^right.LParam)&scanCodeAndExtendedFlag == 0
}

func (wall *nativeDesktopWall) releaseKeys(client *nativeRDPClient) {
	held := wall.heldKeys
	wall.heldKeys = nil
	for index := len(held) - 1; index >= 0; index-- {
		release := held[index]
		if release.HWnd != client.child && !win.IsChild(client.child, release.HWnd) {
			continue
		}
		if release.Message == win.WM_SYSKEYDOWN {
			release.Message = win.WM_SYSKEYUP
		} else {
			release.Message = win.WM_KEYUP
		}
		release.LParam = release.LParam&0x3fff0000 | 0xc0000001
		if client.keyboard == nil || client.keyboard.TranslateAccelerator(&release) != win.S_OK {
			win.SendMessage(release.HWnd, release.Message, release.WParam, release.LParam)
		}
	}
}

func (t *rdpWindowThread) call(action func() error) error {
	return t.callContext(context.Background(), action)
}

func (t *rdpWindowThread) callContext(ctx context.Context, action func() error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-t.done:
		return ErrRDPStartCanceled
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if win.GetCurrentThreadId() == t.threadID {
		return action()
	}
	result := make(chan error, 1)
	t.mu.Lock()
	t.serial++
	id := t.serial
	t.commands.Store(id, func() { result <- action() })
	posted := win.PostMessage(t.dispatcher, windowCommand, id, 0)
	t.mu.Unlock()
	defer t.commands.Delete(id)
	if posted == 0 {
		return errors.New("RDP 消息窗口已关闭")
	}
	select {
	case err := <-result:
		return err
	case <-t.done:
		return ErrRDPStartCanceled
	case <-ctx.Done():
		return ctx.Err()
	}
}

func rdpWindowProc(hwnd win.HWND, message uint32, word, data uintptr) uintptr {
	if message == windowCommand {
		if value, ok := windowDispatchers.Load(hwnd); ok {
			if task, ok := value.(*rdpWindowThread).commands.LoadAndDelete(word); ok {
				task.(func())()
			}
		}
		return 0
	}
	if value, ok := nativeWallOwners.Load(hwnd); ok {
		return value.(*nativeDesktopWall).windowProc(hwnd, message, word, data)
	}
	if value, ok := windowOwners.Load(hwnd); ok {
		client := value.(*nativeRDPClient)
		switch message {
		case win.WM_NCCALCSIZE:
			return 0
		case win.WM_NCHITTEST:
			return client.hitTest(data)
		case win.WM_ERASEBKGND:
			return 1
		case win.WM_PAINT:
			var paint win.PAINTSTRUCT
			hdc := win.BeginPaint(hwnd, &paint)
			if hdc != 0 {
				client.paintChrome(hdc)
				win.EndPaint(hwnd, &paint)
			}
			return 0
		case win.WM_DRAWITEM:
			if client.drawItem((*win.DRAWITEMSTRUCT)(unsafe.Pointer(data))) {
				return 1
			}
		case win.WM_MEASUREITEM:
			if client.measureItem((*win.MEASUREITEMSTRUCT)(unsafe.Pointer(data))) {
				return 1
			}
		case win.WM_CTLCOLORBTN, win.WM_CTLCOLORLISTBOX, win.WM_CTLCOLORSTATIC, win.WM_CTLCOLOREDIT:
			if brush := client.controlColor(win.HDC(word), win.HWND(data)); brush != 0 {
				return uintptr(brush)
			}
		case win.WM_COMMAND:
			if client.wall != nil {
				break
			}
			notification := uint16((word >> 16) & 0xffff)
			if notification == win.CBN_SELCHANGE && uint16(word) == nativeCommandActionCombo && win.HWND(data) == client.actionCombo {
				client.actionSelectionChanged()
				return 0
			}
			if data != 0 && notification == win.BN_CLICKED && win.IsWindowEnabled(win.HWND(data)) {
				if client.handleChromeCommand(uint16(word & 0xffff)) {
					return 0
				}
				client.handleToolbarCommand(uint16(word & 0xffff))
				return 0
			}
		case win.WM_CLOSE:
			client.hideWindow()
			return 0
		case win.WM_LBUTTONDOWN:
			if client.wall != nil {
				client.wall.activate(client)
				if !client.wall.controlling {
					win.SetFocus(client.top)
				}
			}
		case win.WM_MOUSEWHEEL:
			if client.wall != nil && (!client.wall.controlling || client.wall.active != client) {
				win.PostMessage(client.wall.viewport, win.WM_MOUSEWHEEL, word, data)
				return 0
			}
		case win.WM_INPUT:
			if client.wall == nil && client.gameMouseActive && client.gameMouseBridge != nil {
				var size uint32
				win.GetRawInputData(win.HRAWINPUT(data), win.RID_INPUT, nil, &size, uint32(unsafe.Sizeof(win.RAWINPUTHEADER{})))
				buffer := make([]byte, size)
				if size != 0 && win.GetRawInputData(win.HRAWINPUT(data), win.RID_INPUT, unsafe.Pointer(&buffer[0]), &size, uint32(unsafe.Sizeof(win.RAWINPUTHEADER{}))) != ^uint32(0) {
					raw := (*win.RAWINPUTMOUSE)(unsafe.Pointer(&buffer[0]))
					if raw.Header.DwType == win.RIM_TYPEMOUSE && raw.Data.UsFlags&win.MOUSE_MOVE_ABSOLUTE == 0 {
						client.gameMouseBridge.SendDelta(raw.Data.LLastX, raw.Data.LLastY)
					}
				}
				return 0
			}
		case win.WM_ACTIVATE:
			if client.wall == nil {
				client.activated = uint16(word) != win.WA_INACTIVE
				if !client.activated {
					client.cancelGameMouseDebounce()
					client.altHoldRelease = false
					client.releaseGameMouse()
				} else if client.gameMouseMode == gameMouseModeAuto {
					client.ensureGameMouseBridge()
				}
			}
		case win.WM_KILLFOCUS:
			if client.wall == nil {
				next := win.HWND(word)
				if next != client.top && !win.IsChild(client.top, next) {
					client.cancelGameMouseDebounce()
					client.releaseGameMouse()
				}
			}
		case win.WM_GETMINMAXINFO:
			client.applyMinMaxInfo((*win.MINMAXINFO)(unsafe.Pointer(data)))
			return 0
		case win.WM_SIZE:
			if client.wall != nil {
				client.resizeControl()
			} else if word == 1 {
				client.cancelGameMouseDebounce()
				client.releaseGameMouse()
				client.view.display.Store(windowMinimized)
			} else {
				if win.IsWindowVisible(hwnd) {
					client.view.display.Store(windowShown)
				}
				client.resizeControl()
			}
			win.InvalidateRect(hwnd, nil, false)
		case win.WM_DPICHANGED, 0x02E3:
			if message == win.WM_DPICHANGED && client.wall == nil && data != 0 {
				bounds := (*win.RECT)(unsafe.Pointer(data))
				win.SetWindowPos(hwnd, 0, bounds.Left, bounds.Top, bounds.Right-bounds.Left, bounds.Bottom-bounds.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
			}
			client.refreshChromeDPI()
			client.resizeControl()
			win.InvalidateRect(hwnd, nil, false)
		case win.WM_SETFOCUS:
			if client.wall != nil && (!client.wall.controlling || client.wall.active != client) {
				// 只读桌面墙把焦点留在本机工具栏，避免禁用画面接收宿主机系统键。
				client.wall.activate(client)
				win.EnableWindow(client.child, false)
				win.SetFocus(client.wall.controlButton)
			} else if client.child != 0 {
				win.SetFocus(client.child)
			}
		case win.WM_EXITSIZEMOVE:
			client.rememberBounds()
		}
	}
	return win.DefWindowProc(hwnd, message, word, data)
}
