package OneRemote

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"auto-bgi/autoLog"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/lxn/win"
	"github.com/nakagami/grdp/protocol/pdu"
	"golang.org/x/sys/windows"
)

type nativeRDPClient struct {
	thread           *rdpWindowThread
	view             *windowSession
	profile          Profile
	port             int
	top, child       win.HWND
	wall             *nativeDesktopWall
	wallButton       win.HWND
	actionCombo      win.HWND
	runButton        win.HWND
	logoutButton     win.HWND
	minButton        win.HWND
	maximizeButton   win.HWND
	closeButton      win.HWND
	control          *ole.IDispatch
	keyboard         *win.IOleInPlaceActiveObject
	settings         *ole.VARIANT
	point            *ole.IConnectionPoint
	cookie           uint32
	sink             *rdpEventSink
	started          bool
	loginResult      chan error
	loginOnce        sync.Once
	closeOnce        sync.Once
	disconnectOnce   sync.Once
	connection       context.Context
	cancelConnection context.CancelFunc
	connected        bool
	actionBusy       atomic.Bool
	closed           chan struct{}
	handlerMu        sync.Mutex
	onDisconnect     func(error)
	actionItems      []NativeActionDescriptor
	actionReceipt    string
	status           string
	controlBrush     win.HBRUSH
	titleFont        win.HFONT
	bodyFont         win.HFONT
	smallFont        win.HFONT
	buttonFont       win.HFONT
	iconFont         win.HFONT
}

const (
	nativeCommandRunActions      uint16 = 2001
	nativeCommandLogoff          uint16 = 2002
	nativeCommandActionCombo     uint16 = 2003
	nativeCommandMinimize        uint16 = 2004
	nativeCommandMaximize        uint16 = 2005
	nativeCommandClose           uint16 = 2006
	nativeCommandWall            uint16 = 2007
	nativeToolbarActionDropWidth int32  = 900
	nativeComboDropHeight        int32  = 300
	nativeComboSetMinVisible     uint32 = 0x1701
)

type nativeCommandTarget struct {
	profile    Profile
	connection context.Context
	manager    *SessionManager
}

var nativeProfileActionRunner = nativeCommandTarget.runBoundAction
var nativeProfileLogoffRunner = nativeCommandTarget.logoff
var nativeThemeLibrary = windows.NewLazySystemDLL("uxtheme.dll")
var nativeSetWindowTheme = nativeThemeLibrary.NewProc("SetWindowTheme")

func newNativeSessionClient(profile Profile, port int, view *windowSession) (nativeSessionClient, error) {
	thread, err := acquireWindowThread()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errWindowUnavailable, err)
	}
	if view.profileSnapshot() == nil {
		view.updateProfile(profile.View())
	}
	connection, cancel := context.WithCancel(context.Background())
	client := &nativeRDPClient{
		thread: thread, view: view, profile: profile, port: port,
		loginResult: make(chan error, 1), closed: make(chan struct{}),
		connection: connection, cancelConnection: cancel,
	}
	if err := thread.call(client.create); err != nil {
		client.Close()
		return nil, fmt.Errorf("%w: %v", errWindowUnavailable, err)
	}
	client.refreshProfileActions(view.profileSnapshot())
	return client, nil
}

func (c *nativeRDPClient) create() error {
	position := windowBounds{X: win.CW_USEDEFAULT, Y: win.CW_USEDEFAULT, Width: 1080, Height: 680}
	entries, err := c.view.prefs.snapshot()
	if err != nil {
		return err
	}
	if saved := entries[c.profile.ID]; saved.Width >= 160 && saved.Height >= 120 {
		rect := win.RECT{Left: saved.X, Top: saved.Y, Right: saved.X + saved.Width, Bottom: saved.Y + saved.Height}
		if monitor, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&rect)), win.MONITOR_DEFAULTTONULL); monitor != 0 {
			position = saved
		}
	}
	instance := win.GetModuleHandle(nil)
	c.top = win.CreateWindowEx(win.WS_EX_APPWINDOW, windowClassName, nil,
		win.WS_POPUP|win.WS_THICKFRAME|win.WS_MINIMIZEBOX|win.WS_MAXIMIZEBOX|win.WS_SYSMENU|win.WS_CLIPCHILDREN,
		position.X, position.Y, position.Width, position.Height, 0, 0, instance, nil)
	if c.top == 0 {
		return errors.New("不能创建 RDP 窗口")
	}
	windowOwners.Store(c.top, c)
	c.view.client.Store(c)
	applyNativeWindowChrome(c.top)
	c.initializeChromeResources()
	c.setTitle("连接中")
	var clientArea win.RECT
	if !win.GetClientRect(c.top, &clientArea) {
		return errors.New("无法读取 RDP 小窗客户区大小")
	}
	c.actionCombo = win.CreateWindowEx(
		0,
		windows.StringToUTF16Ptr("COMBOBOX"),
		nil,
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.CBS_DROPDOWNLIST|win.CBS_HASSTRINGS|win.CBS_OWNERDRAWFIXED,
		0, 0, 0, nativeComboDropHeight, c.top,
		win.HMENU(nativeCommandActionCombo), instance, nil,
	)
	c.runButton = win.CreateWindowEx(
		0,
		windows.StringToUTF16Ptr("BUTTON"),
		windows.StringToUTF16Ptr("运行"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
		0, 0, 0, 0, c.top,
		win.HMENU(nativeCommandRunActions), instance, nil,
	)
	c.logoutButton = win.CreateWindowEx(
		0,
		windows.StringToUTF16Ptr("BUTTON"),
		windows.StringToUTF16Ptr("注销"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
		0, 0, 0, 0, c.top,
		win.HMENU(nativeCommandLogoff), instance, nil,
	)
	c.minButton = win.CreateWindowEx(
		0,
		windows.StringToUTF16Ptr("BUTTON"),
		windows.StringToUTF16Ptr("最小化"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
		0, 0, 0, 0, c.top,
		win.HMENU(nativeCommandMinimize), instance, nil,
	)
	c.maximizeButton = win.CreateWindowEx(
		0,
		windows.StringToUTF16Ptr("BUTTON"),
		windows.StringToUTF16Ptr("最大化"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
		0, 0, 0, 0, c.top,
		win.HMENU(nativeCommandMaximize), instance, nil,
	)
	c.closeButton = win.CreateWindowEx(
		0,
		windows.StringToUTF16Ptr("BUTTON"),
		windows.StringToUTF16Ptr("关闭"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
		0, 0, 0, 0, c.top,
		win.HMENU(nativeCommandClose), instance, nil,
	)
	c.wallButton = win.CreateWindowEx(
		0, windows.StringToUTF16Ptr("BUTTON"), windows.StringToUTF16Ptr("打开桌面墙"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
		0, 0, 0, 0, c.top, win.HMENU(nativeCommandWall), instance, nil,
	)
	if c.actionCombo == 0 || c.runButton == 0 || c.logoutButton == 0 ||
		c.minButton == 0 || c.maximizeButton == 0 || c.closeButton == 0 || c.wallButton == 0 {
		return errors.New("无法创建 RDP 小窗快捷按钮")
	}
	c.styleToolbarControl(c.actionCombo)
	c.styleToolbarControl(c.runButton)
	c.styleToolbarControl(c.logoutButton)
	c.styleToolbarControl(c.minButton)
	c.styleToolbarControl(c.maximizeButton)
	c.styleToolbarControl(c.closeButton)
	c.styleToolbarControl(c.wallButton)
	c.populateActionCombo()
	c.updateActionCommands()
	toolbarHeight := c.resizeToolbar(clientArea.Right)
	var causes []error
	for _, classID := range []string{"{A0C63C30-F08D-4AB4-907C-34905D770C7D}", "{8B918B82-7985-4C24-89DF-C33AD2BBFBCD}"} {
		c.child = win.CreateWindowEx(0, windows.StringToUTF16Ptr("Static"), nil, win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.WS_CLIPCHILDREN|win.WS_CLIPSIBLINGS,
			0, toolbarHeight, clientArea.Right, max(1, clientArea.Bottom-toolbarHeight), c.top, 0, instance, nil)
		if c.child == 0 {
			return errors.New("不能创建 ActiveX 子窗口")
		}
		var unknown *ole.IUnknown
		result, _, _ := createHostedControl.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(classID))),
			uintptr(c.child), 0, 0, uintptr(unsafe.Pointer(&unknown)), uintptr(unsafe.Pointer(ole.IID_NULL)), 0)
		if int32(result) >= 0 && unknown != nil {
			c.control, err = unknown.QueryInterface(ole.IID_IDispatch)
			unknown.Release()
			if err == nil {
				break
			}
			causes = append(causes, err)
		} else {
			causes = append(causes, fmt.Errorf("控件 %s 激活失败 (0x%08X)", classID, uint32(result)))
		}
		win.DestroyWindow(c.child)
		c.child = 0
	}
	if c.control == nil {
		return errors.Join(causes...)
	}
	_ = c.control.PutQueryInterface((*ole.GUID)(unsafe.Pointer(&win.IID_IOleInPlaceActiveObject)), &c.keyboard)
	c.settings, err = oleutil.GetProperty(c.control, "AdvancedSettings7")
	if err != nil {
		return err
	}
	advanced := c.settings.ToIDispatch()
	if advanced == nil {
		return errors.New("微软控件没有返回 RDP 高级设置")
	}
	for _, setting := range []struct {
		object *ole.IDispatch
		name   string
		value  any
	}{
		{c.control, "Server", embeddedRDPHost},
		{c.control, "DesktopWidth", int32(c.profile.Width)}, {c.control, "DesktopHeight", int32(c.profile.Height)},
		{c.control, "ColorDepth", int32(32)},
		{advanced, "RDPPort", int32(c.port)}, {advanced, "SmartSizing", true},
		{advanced, "EnableAutoReconnect", false}, {advanced, "EnableCredSspSupport", true},
	} {
		if err := putRDPProperty(setting.object, setting.name, setting.value); err != nil {
			return err
		}
	}
	c.disableFrameBufferRedirection()
	if err := c.subscribe(); err != nil {
		return err
	}
	if c.view.wallMember.Load() || c.thread.wall != nil {
		wall, err := c.thread.ensureNativeWall()
		if err != nil {
			return err
		}
		return wall.attach(c)
	}
	return nil
}

func putRDPProperty(object *ole.IDispatch, name string, value any) error {
	result, err := oleutil.PutProperty(object, name, value)
	if result != nil {
		_ = result.Clear()
	}
	if err != nil {
		return fmt.Errorf("设置 RDP %s: %w", name, err)
	}
	return nil
}

func (c *nativeRDPClient) disableFrameBufferRedirection() {
	var settings *ole.IUnknown
	if err := c.control.PutQueryInterface(ole.NewGUID("{302D8188-0052-4807-806A-362B628F9AC5}"), &settings); err != nil {
		autoLog.Sugar.Warnf("[OneRemote] 控件未提供扩展图形设置，沿用 Windows 默认值: %v", err)
		return
	}
	defer settings.Release()
	table := (*struct {
		ole.IUnknownVtbl
		PutProperty uintptr
	})(unsafe.Pointer(settings.RawVTable))
	key := ole.SysAllocStringLen("EnableFrameBufferRedirection")
	defer ole.SysFreeString(key)
	disabled := ole.NewVariant(ole.VT_BOOL, 0)
	result, _, _ := syscall.SyscallN(table.PutProperty, uintptr(unsafe.Pointer(settings)), uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&disabled)))
	if int32(result) < 0 {
		autoLog.Sugar.Warnf("[OneRemote] 控件未接受 EnableFrameBufferRedirection=false: HRESULT=0x%08X", uint32(result))
	} else {
		autoLog.Sugar.Infof("[OneRemote] 原生小窗使用 32 位色深，已关闭回环帧缓冲重定向")
	}
}

func (c *nativeRDPClient) Login(domain, username, password string) error {
	err := c.thread.call(func() error {
		if c.control == nil {
			return ErrRDPStartCanceled
		}
		switch c.view.display.Load() {
		case windowShown:
			c.show()
		case windowMinimized:
			if c.wall == nil {
				win.ShowWindow(c.top, win.SW_SHOWMINNOACTIVE)
			}
		}
		if err := putRDPProperty(c.control, "UserName", username); err != nil {
			return err
		}
		if err := putRDPProperty(c.control, "Domain", domain); err != nil {
			return err
		}
		if err := putRDPProperty(c.settings.ToIDispatch(), "ClearTextPassword", password); err != nil {
			return err
		}
		c.started = true
		result, err := oleutil.CallMethod(c.control, "Connect")
		if result != nil {
			_ = result.Clear()
		}
		return err
	})
	if err != nil {
		return err
	}
	select {
	case err := <-c.loginResult:
		return err
	case <-c.closed:
		return ErrRDPStartCanceled
	}
}

func (c *nativeRDPClient) SetDisconnectHandler(handler func(error)) {
	c.handlerMu.Lock()
	c.onDisconnect = handler
	c.handlerMu.Unlock()
}

func (c *nativeRDPClient) finishLogin(err error) {
	c.loginOnce.Do(func() { c.loginResult <- err })
}

func (c *nativeRDPClient) markConnected() {
	_ = c.thread.call(func() error {
		if !c.connected && c.connection.Err() == nil {
			c.connected = true
			c.updateActionCommands()
		}
		return nil
	})
}

func (c *nativeRDPClient) signalDisconnect(err error) {
	c.disconnectOnce.Do(func() {
		c.cancelConnection()
		if !c.isClosed() {
			c.setTitle("连接已断开")
		}
		c.finishLogin(err)
		c.handlerMu.Lock()
		handler := c.onDisconnect
		c.handlerMu.Unlock()
		if handler != nil {
			handler(err)
		}
	})
}

func (c *nativeRDPClient) disconnected(reason int32) {
	var err error = fmt.Errorf("微软 RDP 控件断开 (原因 %d)", reason)
	value, readErr := oleutil.GetProperty(c.control, "ExtendedDisconnectReason")
	if value != nil {
		if readErr == nil && value.Val != 0 {
			err = fmt.Errorf("%w: %w", err, &pdu.ErrorInfoError{Code: uint32(value.Val)})
		}
		_ = value.Clear()
	}
	c.signalDisconnect(err)
}

func (c *nativeRDPClient) setTitle(state string) {
	if c.connection.Err() != nil {
		state = "连接已断开"
	}
	c.status = state
	c.refreshTitle()
}

func (c *nativeRDPClient) refreshTitle() {
	if c.top == 0 || c.isClosed() {
		return
	}
	caption := c.profile.Name + " · RDP · " + c.status
	if c.actionReceipt != "" {
		caption += " · " + c.actionReceipt
	}
	if title, err := windows.UTF16PtrFromString(caption); err == nil {
		setWindowText.Call(uintptr(c.top), uintptr(unsafe.Pointer(title)))
	}
	win.InvalidateRect(c.top, nil, false)
	c.updateActionCommands()
}

func (c *nativeRDPClient) styleToolbarControl(hwnd win.HWND) {
	theme := windows.StringToUTF16Ptr("")
	nativeSetWindowTheme.Call(uintptr(hwnd), uintptr(unsafe.Pointer(theme)), uintptr(unsafe.Pointer(theme)))
	var font win.HGDIOBJ = win.HGDIOBJ(c.bodyFont)
	if hwnd == c.runButton || hwnd == c.logoutButton {
		font = win.HGDIOBJ(c.buttonFont)
	}
	if hwnd == c.minButton || hwnd == c.maximizeButton || hwnd == c.closeButton {
		font = win.HGDIOBJ(c.iconFont)
	}
	if font == 0 {
		font = win.GetStockObject(win.DEFAULT_GUI_FONT)
	}
	win.SendMessage(hwnd, win.WM_SETFONT, uintptr(font), 1)
}

func (c *nativeRDPClient) populateActionCombo() {
	if c.actionCombo == 0 {
		return
	}
	win.SendMessage(c.actionCombo, win.CB_RESETCONTENT, 0, 0)
	add := func(label string) {
		text := windows.StringToUTF16Ptr(strings.ReplaceAll(label, "\x00", "�"))
		win.SendMessage(c.actionCombo, win.CB_ADDSTRING, 0, uintptr(unsafe.Pointer(text)))
	}
	if len(c.actionItems) == 0 {
		add("暂无预定程序")
		win.SendMessage(c.actionCombo, win.CB_SETCURSEL, 0, 0)
		return
	}
	for index := range c.actionItems {
		add(c.actionLabel(int32(index)))
	}
	win.SendMessage(c.actionCombo, win.CB_SETCURSEL, uintptr(c.actionIndex(c.selectedActionID())), 0)
	win.SendMessage(c.actionCombo, win.CB_SETDROPPEDWIDTH, uintptr(nativeToolbarActionDropWidth), 0)
	win.SendMessage(c.actionCombo, nativeComboSetMinVisible, uintptr(min(8, len(c.actionItems))), 0)
}

func (c *nativeRDPClient) actionIndex(id string) int {
	for index, item := range c.actionItems {
		if id != "" && item.ID == id {
			return index
		}
	}
	return -1
}

func (c *nativeRDPClient) updateActionCatalog(profile *ProfileView, items []NativeActionDescriptor) {
	c.view.actionsMu.Lock()
	if c.isClosed() || c.view.client.Load() != c || c.view.profile != profile {
		c.view.actionsMu.Unlock()
		return
	}
	c.actionItems = items
	if c.actionIndex(c.view.selectedAction) < 0 {
		c.view.selectedAction = ""
	}
	c.view.actionsMu.Unlock()
	c.populateActionCombo()
	c.resizeControl()
	c.refreshTitle()
}

func (c *nativeRDPClient) refreshProfileActions(profile *ProfileView) {
	load := func() {
		if err := c.thread.call(func() error {
			if c.isClosed() || c.view.client.Load() != c || c.view.profileSnapshot() != profile {
				return ErrRDPStartCanceled
			}
			previousCount := len(c.actionItems)
			c.actionItems = slices.DeleteFunc(c.actionItems, func(item NativeActionDescriptor) bool {
				return !slices.Contains(profile.SessionActionIDs, item.ID)
			})
			pruned := len(c.actionItems) != previousCount
			if pruned {
				c.populateActionCombo()
			}
			if c.profile.Name != profile.Name || pruned {
				c.profile.Name = profile.Name
				c.refreshTitle()
			}
			return nil
		}); err != nil || len(profile.SessionActionIDs) == 0 {
			return
		}
		items := NativeActionCatalog(profile.SessionActionIDs)
		_ = c.thread.call(func() error {
			c.updateActionCatalog(profile, items)
			return nil
		})
	}
	if win.GetCurrentThreadId() == c.thread.threadID {
		go load()
	} else {
		load()
	}
}

func (c *nativeRDPClient) selectedActionID() string {
	if c.view == nil {
		return ""
	}
	c.view.actionsMu.Lock()
	defer c.view.actionsMu.Unlock()
	if c.actionIndex(c.view.selectedAction) < 0 {
		return ""
	}
	return c.view.selectedAction
}

func (c *nativeRDPClient) selectAction(id string) bool {
	index := c.actionIndex(id)
	if index < 0 || c.view == nil || c.isClosed() || c.actionBusy.Load() {
		return false
	}
	c.view.actionsMu.Lock()
	if !slices.Contains(c.view.profile.SessionActionIDs, id) {
		c.view.actionsMu.Unlock()
		return false
	}
	c.view.selectedAction = id
	c.view.actionsMu.Unlock()
	if c.actionCombo != 0 {
		win.SendMessage(c.actionCombo, win.CB_SETCURSEL, uintptr(index), 0)
	}
	c.updateActionCommands()
	return true
}

func (c *nativeRDPClient) actionSelectionChanged() {
	if c.actionCombo == 0 || c.isClosed() {
		return
	}
	index := win.SendMessage(c.actionCombo, win.CB_GETCURSEL, 0, 0)
	if index < uintptr(len(c.actionItems)) && c.selectAction(c.actionItems[index].ID) {
		return
	}
	if index == win.CB_ERR && !c.actionBusy.Load() {
		c.view.actionsMu.Lock()
		c.view.selectedAction = ""
		c.view.actionsMu.Unlock()
		c.updateActionCommands()
		return
	}
	win.SendMessage(c.actionCombo, win.CB_SETCURSEL, uintptr(c.actionIndex(c.selectedActionID())), 0)
}

func (c *nativeRDPClient) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

func (c *nativeRDPClient) canControlDesktop() bool {
	return c != nil && c.connected && c.connection != nil && c.connection.Err() == nil &&
		!c.isClosed() && c.view.client.Load() == c
}

func (c *nativeRDPClient) canRunSelectedAction() bool {
	return c.canControlDesktop() && !c.actionBusy.Load() && c.selectedActionID() != ""
}

func (c *nativeRDPClient) updateActionCommands() {
	if c.top == 0 || c.isClosed() || c.view.client.Load() != c {
		return
	}
	busy := c.actionBusy.Load()
	if c.actionCombo != 0 {
		win.EnableWindow(c.actionCombo, len(c.actionItems) != 0 && !busy)
	}
	if c.runButton != 0 {
		win.EnableWindow(c.runButton, c.canRunSelectedAction())
	}
	if c.logoutButton != 0 {
		win.EnableWindow(c.logoutButton, c.canControlDesktop() && !busy)
	}
	if c.wall != nil {
		c.wall.updateCommands()
	}
}

func (c *nativeRDPClient) commandDialogOwner() win.HWND {
	if c.top == 0 || c.isClosed() {
		return 0
	}
	owner := c.top
	if wall := c.wall; wall != nil {
		if wall.active != c || !wall.visible || !c.view.wallVisible.Load() {
			return 0
		}
		owner = wall.hwnd
	}
	if owner == 0 || !win.IsWindowVisible(c.top) || win.IsIconic(owner) {
		return 0
	}
	return owner
}

func (c *nativeRDPClient) confirmLogoff(account string) bool {
	owner := c.commandDialogOwner()
	text, err := windows.UTF16PtrFromString("确定注销 " + account + " 的 Windows 会话吗？\n\n会话中的 BetterGI 和已启动程序也会停止。")
	if err != nil || owner == 0 {
		return false
	}
	result := win.MessageBox(owner, text, windows.StringToUTF16Ptr("注销 RDP 会话"), win.MB_OKCANCEL|win.MB_DEFBUTTON2|win.MB_ICONWARNING)
	return result == win.IDOK && c.canControlDesktop() && c.commandDialogOwner() == owner
}

func (c *nativeRDPClient) finishToolbarCommand(account, operation, success string, err error) {
	defer func() {
		c.actionBusy.Store(false)
		c.updateActionCommands()
	}()
	if c.isClosed() || c.view.client.Load() != c {
		return
	}
	result := success
	if err != nil {
		result = "失败：" + err.Error()
	}
	c.actionReceipt = operation + " · " + result
	c.refreshTitle()
	if err != nil && c.wall == nil && c.canControlDesktop() {
		if owner := c.commandDialogOwner(); owner != 0 {
			text, convErr := windows.UTF16PtrFromString(account + "\n\n" + c.actionReceipt)
			if convErr == nil {
				win.MessageBox(owner, text, windows.StringToUTF16Ptr("RDP 快捷操作失败"), win.MB_OK|win.MB_ICONERROR)
			}
		}
	}
}

func (c *nativeRDPClient) handleToolbarCommand(command uint16) {
	if !c.canControlDesktop() || c.wall != nil && c.wall.active != c {
		return
	}
	profile := Profile{ID: c.profile.ID, Name: c.profile.Name, Domain: c.profile.Domain, Username: c.profile.Username}
	if saved := c.view.profileSnapshot(); saved != nil {
		profile.Name = saved.Name
	}
	domain := profile.Domain
	if domain == "" {
		domain = "."
	}
	account := fmt.Sprintf("%s（%s\\%s）", profile.Name, domain, profile.Username)
	target := nativeCommandTarget{profile: profile, connection: c.connection, manager: c.view.manager}
	var perform func() error
	var operation, success string
	switch command {
	case nativeCommandRunActions:
		id := c.selectedActionID()
		index := c.actionIndex(id)
		if index < 0 {
			return
		}
		operation = c.actionLabel(int32(index))
		success = "已提交"
		run := nativeProfileActionRunner
		perform = func() error {
			if run == nil {
				return errors.New("会话程序服务未就绪")
			}
			return run(target, id)
		}
	case nativeCommandLogoff:
		operation, success = "注销 Windows 会话", "已注销"
		logoff := nativeProfileLogoffRunner
		perform = func() error {
			if logoff == nil {
				return errors.New("RDP 注销服务未就绪")
			}
			return logoff(target)
		}
	default:
		return
	}
	if !c.actionBusy.CompareAndSwap(false, true) {
		return
	}
	if command == nativeCommandLogoff {
		c.updateActionCommands()
		if !c.confirmLogoff(account) {
			c.actionBusy.Store(false)
			c.updateActionCommands()
			return
		}
	}
	c.actionReceipt = operation + " · 处理中"
	c.refreshTitle()
	go func() {
		err := target.connection.Err()
		if err == nil {
			err = perform()
		}
		if err != nil {
			autoLog.Sugar.Warnf("[OneRemote] 小窗快捷操作失败: profile=%s target=%s action=%s err=%v", profile.ID, account, operation, err)
		}
		if dispatchErr := c.thread.call(func() error {
			c.finishToolbarCommand(account, operation, success, err)
			return nil
		}); dispatchErr != nil {
			c.actionBusy.Store(false)
		}
	}()
}

func (c *nativeRDPClient) resizeControl() {
	var area win.RECT
	if c.child == 0 || !win.GetClientRect(c.top, &area) || area.Right <= 0 || area.Bottom <= 0 {
		return
	}
	toolbarHeight := c.resizeToolbar(area.Right)
	win.SetWindowPos(c.child, 0, 0, toolbarHeight, area.Right, max(1, area.Bottom-toolbarHeight), win.SWP_NOZORDER|win.SWP_NOACTIVATE)
}

func (c *nativeRDPClient) resizeToolbar(width int32) int32 {
	dpi := nativeWindowDPI(c.top)
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	if c.wall != nil {
		return px(nativeWallTileTitleDip)
	}
	padding := px(14)
	gap := px(10)
	controlHeight := px(32)
	titleHeight := px(48)
	labelWidth := px(70)
	runWidth, logoutWidth := px(76), px(86)
	windowButtonWidth := px(38)
	windowButtonY := px(8)
	windowButtonX := width - padding - windowButtonWidth
	for _, button := range []win.HWND{c.closeButton, c.maximizeButton, c.minButton} {
		win.SetWindowPos(button, 0, windowButtonX, windowButtonY, windowButtonWidth, controlHeight,
			win.SWP_NOZORDER|win.SWP_NOACTIVATE)
		windowButtonX -= windowButtonWidth
	}
	win.ShowWindow(c.wallButton, win.SW_SHOWNA)
	win.SetWindowPos(c.wallButton, 0, width-padding-windowButtonWidth*3-px(78), windowButtonY, px(72), controlHeight,
		win.SWP_NOZORDER|win.SWP_NOACTIVATE)
	actionY := titleHeight + px(8)
	logoutX := width - padding - logoutWidth
	runX := logoutX - gap - runWidth
	comboX := padding + labelWidth
	comboWidth := max(px(24), runX-gap-comboX)
	const flags = win.SWP_NOZORDER | win.SWP_NOACTIVATE
	win.SetWindowPos(c.actionCombo, 0, comboX, actionY, comboWidth, px(nativeComboDropHeight), flags)
	win.SetWindowPos(c.runButton, 0, runX, actionY, runWidth, controlHeight, flags)
	win.SetWindowPos(c.logoutButton, 0, logoutX, actionY, logoutWidth, controlHeight, flags)
	return titleHeight + px(48)
}

func (c *nativeRDPClient) rememberBounds() {
	var rect win.RECT
	if c.wall != nil || c.top == 0 || !win.IsWindowVisible(c.top) || win.IsIconic(c.top) || win.IsZoomed(c.top) || !win.GetWindowRect(c.top, &rect) {
		return
	}
	position := windowBounds{X: rect.Left, Y: rect.Top, Width: rect.Right - rect.Left, Height: rect.Bottom - rect.Top}
	if err := c.view.prefs.update(c.profile.ID, true, &position); err != nil {
		autoLog.Sugar.Warnf("[OneRemote] 保存小窗位置失败: %v", err)
	}
}

func (c *nativeRDPClient) show() {
	if c.wall != nil {
		requested := c.view.focusRequested.Swap(false)
		c.view.wallVisible.Store(true)
		if requested {
			c.wall.show(c)
		} else {
			c.wall.layout()
		}
		return
	}
	if !c.view.focusRequested.Swap(false) {
		if !win.IsWindowVisible(c.top) {
			win.ShowWindow(c.top, win.SW_SHOWNOACTIVATE)
		}
		return
	}
	command := int32(win.SW_SHOW)
	if win.IsIconic(c.top) {
		command = win.SW_RESTORE
	}
	win.ShowWindow(c.top, command)
	win.SetForegroundWindow(c.top)
	win.SetFocus(c.child)
}

func (c *nativeRDPClient) Show() error {
	return c.thread.call(func() error {
		if c.control == nil {
			return ErrRDPStartCanceled
		}
		if c.view.display.Load() == windowShown {
			c.show()
		}
		return nil
	})
}

func (c *nativeRDPClient) Close() {
	c.closeOnce.Do(func() {
		c.cancelConnection()
		close(c.closed)
		_ = c.thread.call(func() error {
			c.view.client.CompareAndSwap(c, nil)
			if c.wall != nil {
				c.wall.updateCommands()
			}
			c.rememberBounds()
			wall := c.wall
			c.unsubscribe()
			if c.control != nil && c.started {
				result, _ := oleutil.CallMethod(c.control, "Disconnect")
				if result != nil {
					_ = result.Clear()
				}
			}
			if c.keyboard != nil {
				c.keyboard.Release()
				c.keyboard = nil
			}
			if c.settings != nil {
				_ = c.settings.Clear()
				c.settings = nil
			}
			if c.control != nil {
				c.control.Release()
				c.control = nil
			}
			if c.top != 0 {
				if c.wall != nil {
					c.wall.remove(c)
				}
				windowOwners.Delete(c.top)
				if c.wallButton != 0 {
					win.DestroyWindow(c.wallButton)
					c.wallButton = 0
				}
				if c.actionCombo != 0 {
					win.DestroyWindow(c.actionCombo)
					c.actionCombo = 0
				}
				if c.runButton != 0 {
					win.DestroyWindow(c.runButton)
					c.runButton = 0
				}
				if c.logoutButton != 0 {
					win.DestroyWindow(c.logoutButton)
					c.logoutButton = 0
				}
				if c.minButton != 0 {
					win.DestroyWindow(c.minButton)
					c.minButton = 0
				}
				if c.maximizeButton != 0 {
					win.DestroyWindow(c.maximizeButton)
					c.maximizeButton = 0
				}
				if c.closeButton != 0 {
					win.DestroyWindow(c.closeButton)
					c.closeButton = 0
				}
				c.releaseChromeResources()
				win.DestroyWindow(c.top)
				c.top, c.child = 0, 0
			}
			if wall != nil {
				wall.destroyIfEmpty()
			}
			return nil
		})
		c.signalDisconnect(ErrRDPStartCanceled)
		c.thread.release()
	})
}
