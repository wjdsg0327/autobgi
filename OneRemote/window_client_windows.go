package OneRemote

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"auto-bgi/autoLog"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/lxn/win"
	"github.com/nakagami/grdp/protocol/pdu"
	"golang.org/x/sys/windows"
)

type nativeRDPClient struct {
	thread              *rdpWindowThread
	view                *windowSession
	profile             Profile
	port                int
	top, child          win.HWND
	wall                *nativeDesktopWall
	wallButton          win.HWND
	gameMouseButton     win.HWND
	shortcutButton      win.HWND
	actionCombo         win.HWND
	runButton           win.HWND
	logoutButton        win.HWND
	minButton           win.HWND
	maximizeButton      win.HWND
	closeButton         win.HWND
	control             *ole.IDispatch
	keyboard            *win.IOleInPlaceActiveObject
	settings            *ole.VARIANT
	point               *ole.IConnectionPoint
	cookie              uint32
	sink                *rdpEventSink
	started             bool
	loginResult         chan error
	loginOnce           sync.Once
	closeOnce           sync.Once
	disconnectOnce      sync.Once
	connection          context.Context
	cancelConnection    context.CancelFunc
	connected           bool
	actionBusy          atomic.Bool
	closed              chan struct{}
	handlerMu           sync.Mutex
	onDisconnect        func(error)
	actionItems         []NativeActionDescriptor
	actionReceipt       string
	status              string
	controlBrush        win.HBRUSH
	titleFont           win.HFONT
	bodyFont            win.HFONT
	smallFont           win.HFONT
	buttonFont          win.HFONT
	iconFont            win.HFONT
	gameMouseActive     bool
	gameMouseConnecting bool
	gameMouseBridge     *relativeMouseBridge
	gameMouseError      string
	gameMouseMode       gameMouseMode
	altHoldRelease      bool
	remoteWantRelative  bool
	gameMouseDebounce   *time.Timer
	gameMouseGeneration uint64
	gameMouseErrorTimer *time.Timer
	rawInputRegistered  bool
	cursorHidden        bool
	cursorHideCount     int
	activated           bool
}

const (
	nativeCommandRunActions      uint16 = 2001
	nativeCommandLogoff          uint16 = 2002
	nativeCommandActionCombo     uint16 = 2003
	nativeCommandMinimize        uint16 = 2004
	nativeCommandMaximize        uint16 = 2005
	nativeCommandClose           uint16 = 2006
	nativeCommandWall            uint16 = 2007
	nativeCommandGameMouse       uint16 = 2008
	nativeCommandShortcuts       uint16 = 2009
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
	c.gameMouseButton = win.CreateWindowEx(0, windows.StringToUTF16Ptr("BUTTON"), windows.StringToUTF16Ptr("游戏鼠标"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW, 0, 0, 0, 0, c.top,
		win.HMENU(nativeCommandGameMouse), instance, nil)
	c.shortcutButton = win.CreateWindowEx(0, windows.StringToUTF16Ptr("BUTTON"), windows.StringToUTF16Ptr("组合键"),
		win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW, 0, 0, 0, 0, c.top,
		win.HMENU(nativeCommandShortcuts), instance, nil)
	if c.actionCombo == 0 || c.runButton == 0 || c.logoutButton == 0 ||
		c.minButton == 0 || c.maximizeButton == 0 || c.closeButton == 0 || c.wallButton == 0 || c.gameMouseButton == 0 || c.shortcutButton == 0 {
		return errors.New("无法创建 RDP 小窗快捷按钮")
	}
	c.styleToolbarControl(c.actionCombo)
	c.styleToolbarControl(c.runButton)
	c.styleToolbarControl(c.logoutButton)
	c.styleToolbarControl(c.minButton)
	c.styleToolbarControl(c.maximizeButton)
	c.styleToolbarControl(c.closeButton)
	c.styleToolbarControl(c.wallButton)
	c.styleToolbarControl(c.gameMouseButton)
	c.styleToolbarControl(c.shortcutButton)
	c.populateActionCombo()
	c.updateActionCommands()
	toolbarHeight := c.resizeToolbar(clientArea.Right)
	var causes []error
	controlVersion := ""
	for _, candidate := range []struct{ name, classID string }{
		{"MsRdpClient10", "{A0C63C30-F08D-4AB4-907C-34905D770C7D}"},
		{"MsRdpClient9", "{8B918B82-7985-4C24-89DF-C33AD2BBFBCD}"},
	} {
		c.child = win.CreateWindowEx(0, windows.StringToUTF16Ptr("Static"), nil, win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.WS_CLIPCHILDREN|win.WS_CLIPSIBLINGS,
			0, toolbarHeight, clientArea.Right, max(1, clientArea.Bottom-toolbarHeight), c.top, 0, instance, nil)
		if c.child == 0 {
			return errors.New("不能创建 ActiveX 子窗口")
		}
		var unknown *ole.IUnknown
		result, _, _ := createHostedControl.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(candidate.classID))),
			uintptr(c.child), 0, 0, uintptr(unsafe.Pointer(&unknown)), uintptr(unsafe.Pointer(ole.IID_NULL)), 0)
		if int32(result) >= 0 && unknown != nil {
			c.control, err = unknown.QueryInterface(ole.IID_IDispatch)
			unknown.Release()
			if err == nil {
				controlVersion = candidate.name
				autoLog.Sugar.Infof("[OneRemote] 已激活本机 RDP 控件: %s (%s)", candidate.name, candidate.classID)
				break
			}
			causes = append(causes, err)
		} else {
			causes = append(causes, fmt.Errorf("控件 %s 激活失败 (0x%08X)", candidate.classID, uint32(result)))
		}
		win.DestroyWindow(c.child)
		c.child = 0
	}
	if c.control == nil {
		return errors.Join(causes...)
	}
	// 仅在连接前启用系统组合键接管；旧控件或不支持该属性时记录警告并继续。
	if rdpEnvironmentEnabled("ABGI_RDP_KEYBOARD_HOOK") {
		secured, propertyErr := oleutil.GetProperty(c.control, "SecuredSettings2")
		if propertyErr != nil || secured == nil || secured.ToIDispatch() == nil {
			if secured != nil {
				_ = secured.Clear()
			}
			secured, propertyErr = oleutil.GetProperty(c.control, "SecuredSettings")
		}
		if propertyErr == nil && secured != nil {
			object := secured.ToIDispatch()
			if object == nil {
				autoLog.Sugar.Warnf("[OneRemote] 控件未返回 SecuredSettings IDispatch")
			} else if settingErr := putRDPProperty(object, "KeyboardHookMode", int32(1)); settingErr != nil {
				autoLog.Sugar.Warnf("[OneRemote] 控件未接受 KeyboardHookMode: %v", settingErr)
			}
			_ = secured.Clear()
		} else {
			autoLog.Sugar.Warnf("[OneRemote] 无法读取 RDP 安全设置: %v", propertyErr)
		}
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
	relativeMouseEnabled := rdpEnvironmentEnabled("ABGI_RDP_RELATIVE_MOUSE")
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
		{advanced, "RelativeMouseMode", relativeMouseEnabled},
	} {
		if setting.name == "RelativeMouseMode" && !relativeMouseEnabled {
			autoLog.Sugar.Infof("[OneRemote] 已通过 ABGI_RDP_RELATIVE_MOUSE 关闭相对鼠标模式")
		}
		if err := putRDPProperty(setting.object, setting.name, setting.value); err != nil {
			if setting.name == "RelativeMouseMode" {
				autoLog.Sugar.Warnf("[OneRemote] 控件未接受 RelativeMouseMode: %v", err)
				continue
			}
			return err
		}
		if setting.name == "RelativeMouseMode" && relativeMouseEnabled {
			autoLog.Sugar.Infof("[OneRemote] 已启用 RDP 相对鼠标模式")
		}
	}
	autoLog.Sugar.Infof("[OneRemote] RDP 连接准备: 控件=%s 分辨率=%dx%d 色深=%d 位", controlVersion, c.profile.Width, c.profile.Height, 32)
	c.configureExtendedGraphics()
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

// nativeRDPNonScriptableVtbl 保留继承接口的十个槽位，使 SendKeys 对应 slot 14。
type nativeRDPNonScriptableVtbl struct {
	IUnknown                   ole.IUnknownVtbl
	Inherited                  [10]uintptr
	NotifyRedirectDeviceChange uintptr
	SendKeys                   uintptr
}

// nativeShortcut 描述菜单显示文本及按扫描码排列的组合键。
type nativeShortcut struct {
	label string
	keys  []uint16
}

// nativeShortcuts 是独立小窗和桌面墙共用的本机组合键菜单。
var nativeShortcuts = []nativeShortcut{
	{label: "切换窗口 (Alt+Tab)", keys: []uint16{0x38, 0x0F}},
	{label: "反向切换 (Alt+Shift+Tab)", keys: []uint16{0x38, 0x2A, 0x0F}},
	{label: "关闭窗口 (Alt+F4)", keys: []uint16{0x38, 0x3E}},
	{label: ""},
	{label: "显示桌面 (Win+D)", keys: []uint16{0xE05B, 0x20}},
	{label: "任务视图 (Win+Tab)", keys: []uint16{0xE05B, 0x0F}},
	{label: "任务管理器 (Ctrl+Shift+Esc)", keys: []uint16{0x1D, 0x2A, 0x01}},
	{label: "开始菜单 (Win)", keys: []uint16{0xE05B}},
	{label: "运行 (Win+R)", keys: []uint16{0xE05B, 0x13}},
	{label: "资源管理器 (Win+E)", keys: []uint16{0xE05B, 0x12}},
}

// sendShortcut 仅向当前可控的远端画面提交成对的按下与松开事件。
func (c *nativeRDPClient) sendShortcut(index int) bool {
	if index < 0 || index >= len(nativeShortcuts) || len(nativeShortcuts[index].keys) == 0 || !c.canControlDesktop() ||
		(c.wall != nil && (!c.wall.controlling || c.wall.active != c)) || c.control == nil || c.child == 0 {
		return false
	}
	var object *ole.IUnknown
	if err := c.control.PutQueryInterface(ole.NewGUID("{2F079C4C-87B2-4AFD-97AB-20CDB43038AE}"), &object); err != nil {
		autoLog.Sugar.Warnf("[OneRemote] 控件未提供 IMsRdpClientNonScriptable: %v", err)
		return false
	}
	if object == nil {
		autoLog.Sugar.Warnf("[OneRemote] 控件未返回 IMsRdpClientNonScriptable")
		return false
	}
	defer object.Release()
	win.SetFocus(c.child)
	table := (*nativeRDPNonScriptableVtbl)(unsafe.Pointer(object.RawVTable))
	keys := nativeShortcuts[index].keys
	ups := make([]int16, 0, len(keys)*2)
	data := make([]int32, 0, len(keys)*2)
	altDown := false
	appendKey := func(scan uint16, up bool) {
		high := uint32(scan & 0xFF)
		if scan&0xFF00 == 0xE000 {
			high |= 0x0100
		}
		if altDown {
			high |= 0x2000
		}
		if up {
			high |= 0xC000
		}
		ups = append(ups, 0)
		if up {
			ups[len(ups)-1] = -1
		}
		data = append(data, int32(uint32(1)|(high<<16)))
	}
	for _, scan := range keys {
		appendKey(scan, false)
		if scan == 0x38 {
			altDown = true
		}
	}
	for i := len(keys) - 1; i >= 0; i-- {
		appendKey(keys[i], true)
		if keys[i] == 0x38 {
			altDown = false
		}
	}
	result, _, _ := syscall.SyscallN(table.SendKeys, uintptr(unsafe.Pointer(object)), uintptr(int32(len(ups))), uintptr(unsafe.Pointer(&ups[0])), uintptr(unsafe.Pointer(&data[0])))
	win.SetFocus(c.child)
	return int32(result) >= 0
}

// showShortcutMenu 显示本机组合键菜单，并通过同一发送入口校验接管状态。
func (c *nativeRDPClient) showShortcutMenu(button win.HWND) {
	if !c.canControlDesktop() || (c.wall != nil && (!c.wall.controlling || c.wall.active != c)) {
		return
	}
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return
	}
	defer win.DestroyMenu(menu)
	for i, shortcut := range nativeShortcuts {
		item := win.MENUITEMINFO{FMask: win.MIIM_FTYPE, FType: win.MFT_SEPARATOR}
		item.CbSize = uint32(unsafe.Sizeof(item))
		if shortcut.label != "" {
			item.FMask |= win.MIIM_ID | win.MIIM_STRING
			item.FType = win.MFT_STRING
			item.WID = uint32(i + 1)
			item.DwTypeData = windows.StringToUTF16Ptr(shortcut.label)
		}
		if !win.InsertMenuItem(menu, uint32(i), true, &item) {
			return
		}
	}
	var rect win.RECT
	if !win.GetWindowRect(button, &rect) {
		return
	}
	choice := win.TrackPopupMenuEx(menu, win.TPM_RETURNCMD|win.TPM_NONOTIFY, rect.Left, rect.Bottom, c.top, nil)
	if choice > 0 {
		c.sendShortcut(int(choice) - 1)
	}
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

// rdpEnvironmentEnabled 保持硬件模式默认开启，相对鼠标仅接受显式开启值。
func rdpEnvironmentEnabled(name string) bool {
	value, exists := os.LookupEnv(name)
	if !exists {
		return name != "ABGI_RDP_RELATIVE_MOUSE"
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "on", "yes":
		return true
	case "0", "false", "off", "no":
		return false
	}
	if name == "ABGI_RDP_RELATIVE_MOUSE" {
		return false
	}
	// 未识别的硬件模式值沿用默认开启行为。
	return true
}

// configureExtendedGraphics 集中设置扩展图形选项，单项不兼容时记录警告并继续连接。
func (c *nativeRDPClient) configureExtendedGraphics() {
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
	setBoolean := func(name string, value int64) bool {
		key := ole.SysAllocStringLen(name)
		defer ole.SysFreeString(key)
		variant := ole.NewVariant(ole.VT_BOOL, value)
		defer variant.Clear()
		result, _, _ := syscall.SyscallN(table.PutProperty, uintptr(unsafe.Pointer(settings)), uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&variant)))
		if int32(result) < 0 {
			autoLog.Sugar.Warnf("[OneRemote] 控件未接受扩展属性 %s: HRESULT=0x%08X", name, uint32(result))
			return false
		}
		return true
	}
	if setBoolean("EnableFrameBufferRedirection", 0) {
		autoLog.Sugar.Infof("[OneRemote] 已关闭回环帧缓冲重定向")
	}
	if !rdpEnvironmentEnabled("ABGI_RDP_HARDWARE_MODE") {
		autoLog.Sugar.Infof("[OneRemote] 已通过 ABGI_RDP_HARDWARE_MODE 跳过硬件解码尝试")
		return
	}
	// COM VT_BOOL 的 VARIANT_TRUE 必须为 -1 (0xFFFF)。
	if setBoolean("EnableHardwareMode", -1) {
		autoLog.Sugar.Infof("[OneRemote] 已启用 RDP 硬件解码模式")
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
			if c.wall == nil && c.gameMouseMode == gameMouseModeAuto && c.activated {
				c.ensureGameMouseBridge()
			}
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
	if hwnd == c.runButton || hwnd == c.logoutButton || hwnd == c.gameMouseButton || hwnd == c.shortcutButton {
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

// 小窗游戏鼠标按钮沿用桌面墙的状态文本。
func (c *nativeRDPClient) gameMouseLabel() string {
	switch {
	case c.gameMouseConnecting:
		return "连接中…"
	case c.gameMouseActive:
		return "已锁定"
	case c.gameMouseMode == gameMouseModeAuto:
		return "自动鼠标"
	default:
		return "游戏鼠标"
	}
}

// 顶部提示随锁定、错误和自动模式更新。
func (c *nativeRDPClient) gameMouseHint() string {
	switch {
	case c.gameMouseError != "":
		return c.gameMouseError
	case c.gameMouseConnecting:
		return "连接中…"
	case c.gameMouseActive:
		return "游戏鼠标已锁定 · 按 Alt 呼出 / Ctrl+Alt+M 释放"
	case c.gameMouseMode == gameMouseModeAuto:
		return "自动游戏鼠标就绪 · Ctrl+Alt+M"
	default:
		return "Ctrl+Alt+M 开启游戏鼠标"
	}
}

// ensureGameMouseBridge 在后台启动 helper 并将状态回调派发到窗口线程。
func (c *nativeRDPClient) ensureGameMouseBridge() {
	if c.wall != nil || !c.canControlDesktop() || !c.activated || !win.IsWindowVisible(c.top) || win.IsIconic(c.top) || c.gameMouseConnecting || c.gameMouseBridge != nil || c.gameMouseMode == gameMouseModeOff {
		return
	}
	c.gameMouseConnecting = true
	generation := c.gameMouseGeneration
	profile := c.profile
	c.refreshGameMouseChrome()
	go func() {
		bridge, err := startRelativeMouseBridge(profile)
		dispatchErr := c.thread.call(func() error {
			if generation != c.gameMouseGeneration || c.wall != nil || c.gameMouseMode == gameMouseModeOff || !c.activated {
				if bridge != nil {
					bridge.Close()
				}
				return nil
			}
			c.gameMouseConnecting = false
			if err != nil {
				c.gameMouseFailure("游戏鼠标连接失败")
				return nil
			}
			if !c.canControlDesktop() {
				bridge.Close()
				return nil
			}
			c.gameMouseBridge = bridge
			bridge.onState = func(want, alive bool) {
				_ = c.thread.call(func() error { c.handleGameMouseState(bridge, want, alive); return nil })
			}
			go bridge.readLoop()
			if c.gameMouseMode == gameMouseModeManual {
				c.activateGameMouse(bridge)
			}
			c.refreshGameMouseChrome()
			return nil
		})
		if dispatchErr != nil && bridge != nil {
			bridge.Close()
		}
	}()
}

// 状态上报决定自动锁定或立即释放。
func (c *nativeRDPClient) handleGameMouseState(bridge *relativeMouseBridge, want, alive bool) {
	if c.gameMouseBridge != bridge {
		return
	}
	c.remoteWantRelative = want
	if !alive {
		c.gameMouseBridge = nil
		bridge.Close()
		c.gameMouseFailure("游戏鼠标连接已断开")
		return
	}
	if c.wall != nil || c.gameMouseMode != gameMouseModeAuto || !c.activated || c.altHoldRelease {
		return
	}
	if want {
		c.scheduleGameMouseActivation()
	} else {
		c.cancelGameMouseDebounce()
		c.releaseGameMouse()
	}
}

// 延迟自动锁定以过滤短暂的远端相对模式切换。
func (c *nativeRDPClient) scheduleGameMouseActivation() {
	if c.gameMouseActive || c.gameMouseBridge == nil || c.gameMouseDebounce != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(50*time.Millisecond, func() {
		_ = c.thread.call(func() error {
			if c.gameMouseDebounce != timer {
				return nil
			}
			c.gameMouseDebounce = nil
			if c.remoteWantRelative && c.gameMouseMode == gameMouseModeAuto && c.activated && !c.altHoldRelease {
				c.activateGameMouse(c.gameMouseBridge)
			}
			return nil
		})
	})
	c.gameMouseDebounce = timer
}

// 取消尚未执行的自动锁定。
func (c *nativeRDPClient) cancelGameMouseDebounce() {
	if c.gameMouseDebounce != nil {
		c.gameMouseDebounce.Stop()
		c.gameMouseDebounce = nil
	}
}

// 激活 Raw Input、光标锁定和 helper 相对模式。
func (c *nativeRDPClient) activateGameMouse(bridge *relativeMouseBridge) {
	if bridge == nil || bridge != c.gameMouseBridge || c.gameMouseActive || c.wall != nil || !c.canControlDesktop() || !c.activated || !win.IsWindowVisible(c.top) || win.IsIconic(c.top) || c.child == 0 {
		return
	}
	device := win.RAWINPUTDEVICE{UsUsagePage: 1, UsUsage: 2, HwndTarget: c.top}
	if !win.RegisterRawInputDevices(&device, 1, uint32(unsafe.Sizeof(device))) {
		c.gameMouseFailure("Raw Input 注册失败")
		return
	}
	c.rawInputRegistered = true
	var bounds win.RECT
	if !win.GetWindowRect(c.child, &bounds) {
		c.gameMouseFailure("无法定位游戏窗口")
		return
	}
	x, y := (bounds.Left+bounds.Right)/2, (bounds.Top+bounds.Bottom)/2
	win.SetCursorPos(x, y)
	clip := win.RECT{Left: x, Top: y, Right: x + 1, Bottom: y + 1}
	if result, _, _ := relativeClipCursor.Call(uintptr(unsafe.Pointer(&clip))); result == 0 {
		c.gameMouseFailure("无法锁定光标")
		return
	}
	c.cursorHideCount = 0
	for {
		result, _, _ := relativeShowCursor.Call(0)
		c.cursorHideCount++
		if int32(result) < 0 {
			break
		}
	}
	c.cursorHidden = true
	c.gameMouseActive = true
	bridge.SetLockState(true)
	c.gameMouseError = ""
	c.refreshGameMouseChrome()
}

// releaseGameMouse 对称恢复剪裁、显示计数与 Raw Input 注册。
func (c *nativeRDPClient) releaseGameMouse() {
	if c.gameMouseActive && c.gameMouseBridge != nil {
		c.gameMouseBridge.SetLockState(false)
		relativeClipCursor.Call(0)
	}
	if c.rawInputRegistered {
		device := win.RAWINPUTDEVICE{UsUsagePage: 1, UsUsage: 2, DwFlags: 1}
		win.RegisterRawInputDevices(&device, 1, uint32(unsafe.Sizeof(device)))
		c.rawInputRegistered = false
	}
	if c.cursorHidden {
		for i := 0; i < c.cursorHideCount; i++ {
			relativeShowCursor.Call(1)
		}
		c.cursorHidden = false
		c.cursorHideCount = 0
	}
	wasActive := c.gameMouseActive
	c.gameMouseActive = false
	if wasActive {
		c.refreshGameMouseChrome()
	}
}

// 清理 helper、定时器与系统光标状态。
func (c *nativeRDPClient) cleanupGameMouse() {
	c.gameMouseGeneration++
	c.gameMouseConnecting = false
	c.remoteWantRelative = false
	c.altHoldRelease = false
	c.cancelGameMouseDebounce()
	if c.gameMouseErrorTimer != nil {
		c.gameMouseErrorTimer.Stop()
		c.gameMouseErrorTimer = nil
	}
	c.gameMouseError = ""
	c.releaseGameMouse()
	if c.gameMouseBridge != nil {
		c.gameMouseBridge.Close()
		c.gameMouseBridge = nil
	}
	c.refreshGameMouseChrome()
}

// 显示短暂错误并在三秒后清除。
func (c *nativeRDPClient) gameMouseFailure(message string) {
	c.releaseGameMouse()
	c.gameMouseError = message
	c.refreshGameMouseChrome()
	if c.gameMouseErrorTimer != nil {
		c.gameMouseErrorTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(3*time.Second, func() {
		_ = c.thread.call(func() error {
			if c.gameMouseErrorTimer == timer {
				c.gameMouseErrorTimer = nil
				c.gameMouseError = ""
				c.refreshGameMouseChrome()
			}
			return nil
		})
	})
	c.gameMouseErrorTimer = timer
}

// 工具栏在自动监测与关闭间切换。
func (c *nativeRDPClient) toggleGameMouseButton() {
	if c.gameMouseMode != gameMouseModeOff || c.gameMouseActive {
		c.gameMouseMode = gameMouseModeOff
		c.cleanupGameMouse()
	} else {
		c.gameMouseMode = gameMouseModeAuto
		c.ensureGameMouseBridge()
	}
	c.refreshGameMouseChrome()
}

// Ctrl+Alt+M 在手动锁定和关闭间切换。
func (c *nativeRDPClient) toggleGameMouseHotkey() {
	if c.gameMouseActive {
		c.gameMouseMode = gameMouseModeOff
		c.cleanupGameMouse()
		return
	}
	if !c.canControlDesktop() || c.wall != nil {
		return
	}
	c.gameMouseMode = gameMouseModeManual
	c.altHoldRelease = false
	if c.gameMouseBridge != nil {
		c.activateGameMouse(c.gameMouseBridge)
	} else {
		c.ensureGameMouseBridge()
	}
	c.refreshGameMouseChrome()
}

// 单独按下 Alt 时暂时释放，按远端最近状态恢复。
func (c *nativeRDPClient) beginAltRelease() {
	c.altHoldRelease = true
	c.cancelGameMouseDebounce()
	c.releaseGameMouse()
}
func (c *nativeRDPClient) endAltRelease() {
	c.altHoldRelease = false
	if c.remoteWantRelative && c.gameMouseMode == gameMouseModeAuto {
		c.scheduleGameMouseActivation()
	}
}

// 刷新按钮和小窗状态提示。
func (c *nativeRDPClient) refreshGameMouseChrome() {
	if c.top != 0 && !c.isClosed() {
		nativeSetText(c.gameMouseButton, c.gameMouseLabel())
		win.InvalidateRect(c.gameMouseButton, nil, false)
		win.InvalidateRect(c.top, nil, false)
	}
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
	if c.gameMouseButton != 0 {
		win.EnableWindow(c.gameMouseButton, c.canControlDesktop())
		nativeSetText(c.gameMouseButton, c.gameMouseLabel())
		win.InvalidateRect(c.gameMouseButton, nil, false)
	}
	if c.shortcutButton != 0 {
		win.EnableWindow(c.shortcutButton, c.canControlDesktop() && (c.wall == nil || c.wall.controlling && c.wall.active == c))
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
	gameMouseWidth := px(96)
	gameMouseX := width - padding - windowButtonWidth*3 - px(78) - gap - gameMouseWidth
	win.SetWindowPos(c.gameMouseButton, 0, gameMouseX, windowButtonY, gameMouseWidth, controlHeight, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
	shortcutWidth := px(88)
	win.SetWindowPos(c.shortcutButton, 0, gameMouseX-gap-shortcutWidth, windowButtonY, shortcutWidth, controlHeight, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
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
			c.cleanupGameMouse()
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
				if c.gameMouseButton != 0 {
					win.DestroyWindow(c.gameMouseButton)
					c.gameMouseButton = 0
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
				if c.shortcutButton != 0 {
					win.DestroyWindow(c.shortcutButton)
					c.shortcutButton = 0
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
