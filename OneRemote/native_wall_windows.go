package OneRemote

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"auto-bgi/autoLog"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	nativeWallGridCommand             = 2101
	nativeWallFocusCommand            = 2102
	nativeWallControlCommand          = 2103
	nativeWallMinimizeCommand  uint16 = 2104
	nativeWallMaximizeCommand  uint16 = 2105
	nativeWallCloseCommand     uint16 = 2106
	nativeWallProgramsCommand         = 2107
	nativeWallRunCommand              = 2108
	nativeWallMoreCommand             = 2109
	nativeWallGameMouseCommand uint16 = 2110
	nativeWallShortcutsCommand uint16 = 2111
)

var nativeWallOwners sync.Map
var nativeWallOrder atomic.Uint64

type nativeDesktopWall struct {
	thread              *rdpWindowThread
	hwnd                win.HWND
	viewport            win.HWND
	gridButton          win.HWND
	focusButton         win.HWND
	controlButton       win.HWND
	programButton       win.HWND
	runButton           win.HWND
	moreButton          win.HWND
	gameMouseButton     win.HWND
	shortcutButton      win.HWND
	minimizeButton      win.HWND
	maximizeButton      win.HWND
	closeButton         win.HWND
	font                win.HFONT
	titleFont           win.HFONT
	smallFont           win.HFONT
	buttonFont          win.HFONT
	iconFont            win.HFONT
	clients             []*nativeRDPClient
	active              *nativeRDPClient
	activeID            string
	single              bool
	visible             bool
	activated           bool
	controlling         bool
	layingOut           bool
	scrollY             int32
	scrollMax           int32
	pageHeight          int32
	pressedKey          win.MSG
	heldKeys            []win.MSG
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
}

// gameMouseMode 控制自动识别、手动锁定和关闭三种游戏鼠标状态。
type gameMouseMode uint8

const (
	gameMouseModeAuto gameMouseMode = iota
	gameMouseModeManual
	gameMouseModeOff
)

func OpenNativeDesktopWall(profileID string) error {
	if err := checkEmbeddedProfileMode(); err != nil {
		return err
	}
	profileID = strings.TrimSpace(profileID)
	if profileID != "" {
		if err := openNativeProfile(profileID); err != nil {
			return err
		}
		defaultManager.mu.Lock()
		session := defaultManager.sessions[profileID]
		if session == nil || !session.Desired || session.window == nil {
			defaultManager.mu.Unlock()
			return errWindowMode
		}
		session.window.wallMember.Store(true)
		session.window.wallVisible.Store(true)
		defaultManager.mu.Unlock()
	}
	thread, err := acquireWindowThread()
	if err != nil {
		return fmt.Errorf("%w: %v", errWindowUnavailable, err)
	}
	defer thread.release()
	return thread.openNativeWall(profileID)
}

func (thread *rdpWindowThread) openNativeWall(profileID string) error {
	return thread.call(func() error {
		wall, err := thread.ensureNativeWall()
		if err != nil {
			return err
		}
		var clients []*nativeRDPClient
		windowOwners.Range(func(_, value any) bool {
			client := value.(*nativeRDPClient)
			if client.thread == thread && client.top != 0 {
				select {
				case <-client.closed:
				default:
					clients = append(clients, client)
				}
			}
			return true
		})
		sort.Slice(clients, func(left, right int) bool {
			return clients[left].profile.ID < clients[right].profile.ID
		})
		var selected *nativeRDPClient
		var attachErrors []error
		for _, client := range clients {
			if err := wall.attach(client); err != nil {
				attachErrors = append(attachErrors, err)
				continue
			}
			if client.profile.ID == profileID {
				client.view.wallVisible.Store(true)
				selected = client
			}
		}
		wall.show(selected)
		return errors.Join(attachErrors...)
	})
}

func CloseNativeDesktopWall() error {
	return CloseNativeDesktopWallWithContext(context.Background())
}

func CloseNativeDesktopWallWithContext(ctx context.Context) error {
	windowPool.Lock()
	thread := windowPool.thread
	if thread != nil {
		windowPool.users++
	}
	windowPool.Unlock()
	if thread == nil {
		return nil
	}
	defer thread.release()
	return thread.callContext(ctx, func() error {
		if thread.wall == nil {
			return nil
		}
		if len(thread.wall.clients) != 0 {
			return errors.New("请先关闭本机 RDP 客户端，再释放桌面墙")
		}
		thread.wall.hide()
		return nil
	})
}

func (thread *rdpWindowThread) ensureNativeWall() (*nativeDesktopWall, error) {
	if thread.wall != nil {
		return thread.wall, nil
	}
	if !thread.retain() {
		return nil, ErrRDPStartCanceled
	}
	wall := &nativeDesktopWall{thread: thread, gameMouseMode: gameMouseModeAuto}
	thread.wall = wall
	if err := wall.create(); err != nil {
		wall.destroy()
		return nil, fmt.Errorf("%w: %v", errWindowUnavailable, err)
	}
	return wall, nil
}

func (wall *nativeDesktopWall) create() error {
	instance := win.GetModuleHandle(nil)
	wall.hwnd = win.CreateWindowEx(win.WS_EX_APPWINDOW, windowClassName, windows.StringToUTF16Ptr("ABGI · 本机桌面墙"),
		win.WS_POPUP|win.WS_THICKFRAME|win.WS_MINIMIZEBOX|win.WS_MAXIMIZEBOX|win.WS_SYSMENU|win.WS_CLIPCHILDREN,
		win.CW_USEDEFAULT, win.CW_USEDEFAULT, 1440, 900, 0, 0, instance, nil)
	if wall.hwnd == 0 {
		return errors.New("无法创建本机桌面墙窗口")
	}
	nativeWallOwners.Store(wall.hwnd, wall)
	applyNativeWindowChrome(wall.hwnd)
	wall.viewport = win.CreateWindowEx(0, windowClassName, nil,
		win.WS_CHILD|win.WS_VISIBLE|win.WS_CLIPCHILDREN|win.WS_CLIPSIBLINGS|win.WS_VSCROLL,
		0, 0, 0, 0, wall.hwnd, 0, instance, nil)
	if wall.viewport == 0 {
		return errors.New("无法创建本机桌面墙画面容器")
	}
	nativeWallOwners.Store(wall.viewport, wall)
	for _, button := range []struct {
		target  *win.HWND
		command uint16
		label   string
	}{
		{&wall.gridButton, nativeWallGridCommand, "网格"},
		{&wall.focusButton, nativeWallFocusCommand, "聚焦"},
		{&wall.controlButton, nativeWallControlCommand, "接管"},
		{&wall.programButton, nativeWallProgramsCommand, "预定程序"},
		{&wall.runButton, nativeWallRunCommand, "运行所选程序"},
		{&wall.moreButton, nativeWallMoreCommand, "更多"},
		{&wall.gameMouseButton, nativeWallGameMouseCommand, "游戏鼠标"},
		{&wall.shortcutButton, nativeWallShortcutsCommand, "组合键"},
		{&wall.minimizeButton, nativeWallMinimizeCommand, "最小化"},
		{&wall.maximizeButton, nativeWallMaximizeCommand, "最大化"},
		{&wall.closeButton, nativeWallCloseCommand, "关闭"},
	} {
		*button.target = win.CreateWindowEx(0, windows.StringToUTF16Ptr("BUTTON"), windows.StringToUTF16Ptr(button.label),
			win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
			0, 0, 0, 0, wall.hwnd, win.HMENU(button.command), instance, nil)
		if *button.target == 0 {
			return errors.New("无法创建本机桌面墙工具栏")
		}
	}
	wall.refreshDPI()
	wall.layout()
	return nil
}

func (wall *nativeDesktopWall) attach(client *nativeRDPClient) error {
	if client.wall == wall {
		return nil
	}
	if client.wall != nil || client.thread != wall.thread || client.top == 0 {
		return errors.New("本机 RDP 画面不能加入此桌面墙")
	}
	for _, existing := range wall.clients {
		if existing.profile.ID == client.profile.ID {
			return errors.New("此档案已有本机 RDP 画面")
		}
	}
	client.cleanupGameMouse()
	wasVisible := win.IsWindowVisible(client.top)
	win.ShowWindow(client.top, win.SW_HIDE)
	style := uint32(win.GetWindowLong(client.top, win.GWL_STYLE))
	extended := win.GetWindowLong(client.top, win.GWL_EXSTYLE)
	childStyle := style &^ uint32(win.WS_POPUP|win.WS_THICKFRAME|win.WS_MINIMIZEBOX|win.WS_MAXIMIZEBOX|win.WS_SYSMENU|win.WS_VISIBLE)
	childStyle |= win.WS_CHILD | win.WS_TABSTOP | win.WS_CLIPCHILDREN | win.WS_CLIPSIBLINGS
	win.SetWindowLong(client.top, win.GWL_STYLE, int32(childStyle))
	win.SetWindowLong(client.top, win.GWL_EXSTYLE, extended&^win.WS_EX_APPWINDOW)
	win.SetParent(client.top, wall.viewport)
	if win.GetParent(client.top) != wall.viewport {
		win.SetWindowLong(client.top, win.GWL_STYLE, int32(style))
		win.SetWindowLong(client.top, win.GWL_EXSTYLE, extended)
		if wasVisible {
			win.ShowWindow(client.top, win.SW_SHOWNOACTIVATE)
		}
		return errors.New("无法将本机 RDP 画面加入桌面墙")
	}
	client.wall = wall
	for _, control := range []win.HWND{client.wallButton, client.gameMouseButton, client.minButton, client.maximizeButton, client.closeButton,
		client.shortcutButton, client.actionCombo, client.runButton, client.logoutButton} {
		win.ShowWindow(control, win.SW_HIDE)
	}
	if !client.view.wallMember.Swap(true) {
		client.view.wallVisible.Store(true)
	}
	if client.view.wallOrder.Load() == 0 {
		client.view.wallOrder.Store(nativeWallOrder.Add(1))
	}
	wall.clients = append(wall.clients, client)
	sort.SliceStable(wall.clients, func(left, right int) bool {
		return wall.clients[left].view.wallOrder.Load() < wall.clients[right].view.wallOrder.Load()
	})
	win.SetWindowPos(client.top, 0, 0, 0, 0, 0,
		win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	client.resizeControl()
	win.EnableWindow(client.child, false)
	if wall.visible && wall.activated {
		win.SetFocus(wall.controlButton)
	}
	wall.chooseActive()
	wall.layout()
	return nil
}

func (wall *nativeDesktopWall) chooseActive() {
	var selected *nativeRDPClient
	for _, client := range wall.clients {
		if !client.view.wallVisible.Load() {
			continue
		}
		if client.profile.ID == wall.activeID {
			selected = client
			break
		}
		if selected == nil {
			selected = client
		}
	}
	wall.selectClient(selected)
}

func (wall *nativeDesktopWall) selectClient(client *nativeRDPClient) {
	if wall.active == client {
		return
	}
	wall.releaseControl()
	wall.cancelKeyPress()
	capture, _, _ := getMouseCapture.Call()
	if button := win.HWND(capture); button != 0 && (button == wall.runButton || button == wall.moreButton ||
		button == wall.programButton || button == wall.controlButton) {
		win.SendMessage(button, win.WM_CANCELMODE, 0, 0)
	}
	wall.active = client
	if client != nil {
		wall.activeID = client.profile.ID
	}
}

func (wall *nativeDesktopWall) activate(client *nativeRDPClient) {
	if client == nil || client.wall != wall || !client.view.wallVisible.Load() {
		return
	}
	if wall.active == client {
		return
	}
	wall.selectClient(client)
	if wall.single {
		wall.layout()
	} else {
		wall.updateCommands()
	}
}

func (wall *nativeDesktopWall) show(client *nativeRDPClient) {
	if client != nil {
		client.view.wallVisible.Store(true)
		wall.activate(client)
	} else {
		wall.chooseActive()
	}
	wall.visible = true
	command := int32(win.SW_SHOW)
	if win.IsIconic(wall.hwnd) {
		command = win.SW_RESTORE
	}
	win.ShowWindow(wall.hwnd, command)
	wall.layout()
	win.SetForegroundWindow(wall.hwnd)
	if wall.controlling && wall.active != nil {
		win.SetFocus(wall.active.child)
	} else {
		win.SetFocus(wall.gridButton)
	}
}

func (wall *nativeDesktopWall) hide() {
	wall.cancelKeyPress()
	wall.releaseControl()
	wall.visible = false
	wall.layout()
	win.ShowWindow(wall.hwnd, win.SW_HIDE)
	wall.destroyIfEmpty()
}

func (wall *nativeDesktopWall) hideClient(client *nativeRDPClient) {
	if client == wall.active {
		wall.activeID = ""
	}
	client.view.wallVisible.Store(false)
	wall.chooseActive()
	wall.layout()
}

func (wall *nativeDesktopWall) remove(client *nativeRDPClient) {
	wall.resetGameMouse()
	for index, existing := range wall.clients {
		if existing == client {
			copy(wall.clients[index:], wall.clients[index+1:])
			wall.clients[len(wall.clients)-1] = nil
			wall.clients = wall.clients[:len(wall.clients)-1]
			break
		}
	}
	win.ShowWindow(client.top, win.SW_HIDE)
	wall.chooseActive()
	client.wall = nil
	wall.layout()
}

// detach 将桌面墙中的会话恢复为独立的顶层小窗，连接控件本身保持不变。
func (wall *nativeDesktopWall) detach(client *nativeRDPClient) {
	if client == nil || client.wall != wall || client.top == 0 {
		return
	}

	// 活动会话离开桌面墙前，先清理鼠标、控制、桥接和按键状态。
	wall.resetGameMouse()
	if client == wall.active {
		wall.releaseControl()
		wall.cancelKeyPress()
		wall.activeID = ""
	}

	// 从桌面墙成员列表移除会话，并恢复独立窗口的会话显示状态。
	for index, existing := range wall.clients {
		if existing == client {
			copy(wall.clients[index:], wall.clients[index+1:])
			wall.clients[len(wall.clients)-1] = nil
			wall.clients = wall.clients[:len(wall.clients)-1]
			break
		}
	}
	client.wall = nil
	client.view.wallMember.Store(false)
	client.view.wallVisible.Store(false)
	client.view.display.Store(windowShown)

	// 恢复 CreateWindowEx 创建独立小窗时使用的顶层样式和父级。
	win.ShowWindow(client.top, win.SW_HIDE)
	win.SetParent(client.top, 0)
	topStyle := uint32(win.WS_POPUP | win.WS_THICKFRAME | win.WS_MINIMIZEBOX | win.WS_MAXIMIZEBOX | win.WS_SYSMENU | win.WS_CLIPCHILDREN)
	win.SetWindowLong(client.top, win.GWL_STYLE, int32(topStyle))
	exclusiveStyle := uint32(win.WS_EX_APPWINDOW)
	win.SetWindowLong(client.top, win.GWL_EXSTYLE, int32(exclusiveStyle))
	for _, control := range []win.HWND{client.wallButton, client.gameMouseButton, client.minButton, client.maximizeButton, client.closeButton,
		client.shortcutButton, client.actionCombo, client.runButton, client.logoutButton} {
		win.ShowWindow(control, win.SW_SHOW)
	}
	win.EnableWindow(client.child, true)

	// 优先恢复用户保存的小窗位置；没有可用位置时，将小窗居中放到当前桌面墙附近。
	position := windowBounds{Width: 1080, Height: 680}
	positionReady := false
	if entries, err := client.view.prefs.snapshot(); err == nil {
		if saved := entries[client.profile.ID]; saved.Width >= 160 && saved.Height >= 120 {
			rect := win.RECT{Left: saved.X, Top: saved.Y, Right: saved.X + saved.Width, Bottom: saved.Y + saved.Height}
			if monitor, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&rect)), win.MONITOR_DEFAULTTONULL); monitor != 0 {
				position = saved
				positionReady = true
			}
		}
	}
	if !positionReady {
		var wallRect win.RECT
		if win.GetWindowRect(wall.hwnd, &wallRect) {
			position.X = wallRect.Left + max(0, (wallRect.Right-wallRect.Left-position.Width)/2)
			position.Y = wallRect.Top + max(0, (wallRect.Bottom-wallRect.Top-position.Height)/2)
		}
	}
	win.SetWindowPos(client.top, 0, position.X, position.Y, position.Width, position.Height,
		win.SWP_FRAMECHANGED|win.SWP_NOZORDER|win.SWP_SHOWWINDOW)
	client.resizeControl()
	client.view.focusRequested.Store(true)
	client.show()
	if client.gameMouseMode == gameMouseModeAuto {
		client.ensureGameMouseBridge()
	}

	// 重新选取桌面墙活动会话并刷新布局；最后一个会话离开后释放空桌面墙。
	wall.chooseActive()
	wall.layout()
	if len(wall.clients) == 0 {
		wall.hide()
	}
}

func (wall *nativeDesktopWall) destroyIfEmpty() {
	if !wall.visible && len(wall.clients) == 0 {
		wall.destroy()
	}
}

func (wall *nativeDesktopWall) destroy() {
	if wall.thread.wall != wall || len(wall.clients) != 0 {
		return
	}
	wall.thread.wall = nil
	wall.stopGameMouseBridge()
	nativeWallOwners.Delete(wall.viewport)
	nativeWallOwners.Delete(wall.hwnd)
	if wall.hwnd != 0 {
		win.DestroyWindow(wall.hwnd)
		wall.hwnd, wall.viewport = 0, 0
	}
	for _, font := range []win.HFONT{wall.font, wall.titleFont, wall.smallFont, wall.buttonFont, wall.iconFont} {
		if font != 0 {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}
	wall.font = 0
	wall.titleFont = 0
	wall.smallFont = 0
	wall.buttonFont = 0
	wall.iconFont = 0
	wall.thread.release()
}

func (wall *nativeDesktopWall) toggleControl(client *nativeRDPClient) {
	if client == nil || client != wall.active || !client.canControlDesktop() {
		return
	}
	if wall.controlling {
		wall.releaseControl()
		return
	}
	if wall.visible && !win.IsIconic(wall.hwnd) && win.IsWindowVisible(client.top) {
		wall.controlling = true
		win.EnableWindow(client.child, true)
		win.SetFocus(client.child)
		if wall.gameMouseMode == gameMouseModeAuto {
			wall.ensureGameMouseBridge(client)
		}
	}
	wall.updateCommands()
}

func (wall *nativeDesktopWall) releaseControl() {
	wasControlling := wall.controlling
	wall.controlling = false
	wall.stopGameMouseBridge()
	if !wasControlling {
		return
	}
	if client := wall.active; client != nil && client.child != 0 {
		child := client.child
		wall.releaseKeys(client)
		if current, _, _ := getMouseCapture.Call(); win.HWND(current) == child || win.IsChild(child, win.HWND(current)) {
			captured := win.HWND(current)
			win.SendMessage(captured, win.WM_CANCELMODE, 0, 0)
			if remaining, _, _ := getMouseCapture.Call(); remaining == current {
				win.ReleaseCapture()
			}
		}
		win.SendMessage(child, win.WM_CANCELMODE, 0, 0)
		focused := win.GetFocus()
		if wall.activated && (focused == child || win.IsChild(child, focused)) && !win.IsIconic(wall.hwnd) {
			win.SetFocus(wall.controlButton)
		}
		win.EnableWindow(child, false)
	}
	wall.heldKeys = nil
	wall.updateCommands()
}

func (wall *nativeDesktopWall) setSingle(single bool) {
	wall.releaseControl()
	wall.single = single
	wall.scrollY = 0
	wall.layout()
}

func (wall *nativeDesktopWall) updateCommands() {
	if wall.hwnd == 0 || wall.moreButton == 0 {
		return
	}
	target := wall.active
	if wall.controlling && (target == nil || !target.canControlDesktop()) {
		wall.releaseControl()
		return
	}
	nativeSetText(wall.controlButton, wall.controlLabel())
	nativeSetText(wall.gameMouseButton, wall.gameMouseLabel())
	nativeSetText(wall.programButton, "预定程序 · "+wall.programLabel())
	maximize := "最大化"
	if win.IsZoomed(wall.hwnd) {
		maximize = "还原"
	}
	nativeSetText(wall.maximizeButton, maximize)
	win.EnableWindow(wall.controlButton, target != nil && target.canControlDesktop())
	win.EnableWindow(wall.gameMouseButton, target != nil && target.canControlDesktop())
	win.EnableWindow(wall.shortcutButton, wall.controlling && target != nil && target.canControlDesktop())
	win.EnableWindow(wall.programButton, target != nil && len(target.actionItems) != 0 && !target.actionBusy.Load())
	win.EnableWindow(wall.runButton, target != nil && target.canRunSelectedAction())
	win.EnableWindow(wall.moreButton, target != nil)
	win.EnableWindow(wall.focusButton, wall.active != nil)
	for _, client := range wall.clients {
		win.InvalidateRect(client.top, nil, false)
	}
	win.InvalidateRect(wall.hwnd, nil, false)
	for _, button := range []win.HWND{wall.gridButton, wall.focusButton, wall.controlButton, wall.programButton, wall.runButton, wall.moreButton, wall.gameMouseButton, wall.shortcutButton, wall.maximizeButton} {
		win.InvalidateRect(button, nil, false)
	}
}

func nativeSetText(hwnd win.HWND, text string) {
	if hwnd != 0 {
		setWindowText.Call(uintptr(hwnd), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(strings.ReplaceAll(text, "\x00", "�")))))
	}
}

func nativeClientForWindow(hwnd win.HWND) *nativeRDPClient {
	for hwnd != 0 {
		if value, ok := windowOwners.Load(hwnd); ok {
			return value.(*nativeRDPClient)
		}
		hwnd = win.GetParent(hwnd)
	}
	return nil
}

func nativeInputClient(hwnd win.HWND) *nativeRDPClient {
	client := nativeClientForWindow(hwnd)
	if client == nil || client.child == 0 || !win.IsWindowEnabled(client.child) || !win.IsWindowVisible(client.child) {
		return nil
	}
	if hwnd != client.child && !win.IsChild(client.child, hwnd) {
		return nil
	}
	if client.wall != nil && (!client.wall.controlling || client.wall.active != client) {
		return nil
	}
	return client
}

func nativeWallRectangles(count int, width, gap, minimumWidth, minimumHeight, tileChrome int32) ([]win.RECT, int32) {
	if count == 0 {
		return nil, 0
	}
	columns := 1
	for columns*columns < count {
		columns++
	}
	columns = min(columns, max(1, int((width-gap)/(minimumWidth+gap))))
	rows := (count + columns - 1) / columns
	availableWidth := max(int32(columns), width-gap*int32(columns+1))
	screenHeight := (availableWidth / int32(columns) * 9) / 16
	tileHeight := max(minimumHeight, screenHeight+tileChrome)
	contentHeight := (tileHeight+gap)*int32(rows) + gap
	rectangles := make([]win.RECT, count)
	for index := range rectangles {
		column, row := int32(index%columns), int32(index/columns)
		left := gap + column*gap + availableWidth*column/int32(columns)
		right := gap + column*gap + availableWidth*(column+1)/int32(columns)
		top := gap + row*(tileHeight+gap)
		rectangles[index] = win.RECT{Left: left, Top: top, Right: right, Bottom: top + tileHeight}
	}
	return rectangles, contentHeight
}

func (wall *nativeDesktopWall) layout() {
	if wall.layingOut || wall.hwnd == 0 || wall.viewport == 0 {
		return
	}
	wall.layingOut = true
	defer func() { wall.layingOut = false }()
	var area win.RECT
	win.GetClientRect(wall.hwnd, &area)
	dpi := nativeWindowDPI(wall.hwnd)
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	bar := nativeWallToolbarLayout(area.Right, dpi)
	bar.placeButtons(wall)
	win.SetWindowPos(wall.viewport, 0, 0, bar.height, area.Right, max(1, area.Bottom-bar.height),
		win.SWP_NOZORDER|win.SWP_NOACTIVATE)
	var viewport win.RECT
	win.GetClientRect(wall.viewport, &viewport)
	wall.pageHeight = viewport.Bottom
	wall.chooseActive()
	var visible []*nativeRDPClient
	for _, client := range wall.clients {
		if client.view.wallVisible.Load() && (!wall.single || client == wall.active) {
			visible = append(visible, client)
		}
	}
	rectangles, totalHeight := nativeWallRectangles(
		len(visible),
		viewport.Right,
		px(8),
		px(350),
		px(220),
		px(nativeWallTileTitleDip),
	)
	wall.scrollMax = max(0, totalHeight-viewport.Bottom)
	wall.scrollY = min(max(0, wall.scrollY), wall.scrollMax)
	scroll := win.SCROLLINFO{
		FMask: win.SIF_RANGE | win.SIF_PAGE | win.SIF_POS | win.SIF_DISABLENOSCROLL,
		NMax:  max(0, totalHeight-1), NPage: uint32(max(1, viewport.Bottom)), NPos: wall.scrollY,
	}
	scroll.CbSize = uint32(unsafe.Sizeof(scroll))
	win.SetScrollInfo(wall.viewport, win.SB_VERT, &scroll, true)
	showing := wall.visible && !win.IsIconic(wall.hwnd)
	for _, client := range wall.clients {
		client.view.display.Store(windowHidden)
		if wall.visible && win.IsIconic(wall.hwnd) {
			client.view.display.Store(windowMinimized)
		}
		if !showing || !client.view.wallVisible.Load() || (wall.single && client != wall.active) {
			win.ShowWindow(client.top, win.SW_HIDE)
		}
	}
	for index, client := range visible {
		bounds := rectangles[index]
		win.SetWindowPos(client.top, 0, bounds.Left, bounds.Top-wall.scrollY, bounds.Right-bounds.Left, bounds.Bottom-bounds.Top,
			win.SWP_NOZORDER|win.SWP_NOACTIVATE)
		if showing {
			win.ShowWindow(client.top, win.SW_SHOWNA)
			client.view.display.Store(windowShown)
		}
	}
	wall.updateCommands()
	win.InvalidateRect(wall.viewport, nil, false)
}

func (wall *nativeDesktopWall) refreshDPI() {
	for _, font := range []win.HFONT{wall.font, wall.titleFont, wall.smallFont, wall.buttonFont, wall.iconFont} {
		if font != 0 {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}
	dpi := nativeWindowDPI(wall.hwnd)
	wall.font = nativeCreateFont((13*dpi+48)/96, 400)
	wall.titleFont = nativeCreateFont((19*dpi+48)/96, 600)
	wall.smallFont = nativeCreateFont((11*dpi+48)/96, 400)
	wall.buttonFont = nativeCreateFont((12*dpi+48)/96, 600)
	wall.iconFont = nativeCreateFont((15*dpi+48)/96, 400)
	for _, button := range []win.HWND{
		wall.gridButton, wall.focusButton, wall.controlButton, wall.programButton, wall.runButton, wall.moreButton,
		wall.minimizeButton, wall.maximizeButton, wall.closeButton, wall.gameMouseButton, wall.shortcutButton,
	} {
		win.SendMessage(button, win.WM_SETFONT, uintptr(wall.buttonFont), 1)
	}
	for _, client := range wall.clients {
		client.refreshChromeDPI()
		client.resizeControl()
	}
}

// 重置临时输入状态，手动强制锁定仅限本次控制。
func (wall *nativeDesktopWall) resetGameMouse() {
	wall.altHoldRelease = false
	wall.cancelGameMouseDebounce()
	if wall.gameMouseMode == gameMouseModeManual {
		wall.gameMouseMode = gameMouseModeOff
	}
	wall.releaseGameMouse()
}

// 结束监测时使在途的异步连接失效，防止旧会话接管新窗口。
func (wall *nativeDesktopWall) stopGameMouseBridge() {
	wall.gameMouseGeneration++
	wall.gameMouseConnecting = false
	wall.remoteWantRelative = false
	if wall.gameMouseErrorTimer != nil {
		wall.gameMouseErrorTimer.Stop()
		wall.gameMouseErrorTimer = nil
	}
	wall.gameMouseError = ""
	wall.resetGameMouse()
	wall.gameMouseBridge.Close()
	wall.gameMouseBridge = nil
}

// 仅允许当前提示的定时器清除错误。
func (wall *nativeDesktopWall) gameMouseFailure(message string) {
	wall.stopGameMouseBridge()
	wall.gameMouseError = message
	wall.updateCommands()
	var timer *time.Timer
	timer = time.AfterFunc(3*time.Second, func() {
		_ = wall.thread.call(func() error {
			if wall.gameMouseErrorTimer == timer {
				wall.gameMouseErrorTimer = nil
				wall.gameMouseError = ""
				wall.updateCommands()
			}
			return nil
		})
	})
	wall.gameMouseErrorTimer = timer
}

// Ctrl+Alt+M 在强制锁定与关闭间切换。
func (wall *nativeDesktopWall) toggleGameMouse() {
	if wall.gameMouseActive {
		wall.toggleGameMouseButton()
		return
	}
	client := wall.active
	if client == nil || !client.canControlDesktop() || !wall.visible || win.IsIconic(wall.hwnd) {
		return
	}
	if !wall.controlling {
		wall.toggleControl(client)
	}
	if !wall.controlling {
		return
	}
	wall.altHoldRelease = false
	wall.cancelGameMouseDebounce()
	wall.gameMouseMode = gameMouseModeManual
	win.SetFocus(client.child)
	if wall.gameMouseBridge != nil {
		wall.activateGameMouse(wall.gameMouseBridge)
		return
	}
	wall.ensureGameMouseBridge(client)
}

// ensureGameMouseBridge 异步建立状态通道，自动模式保持普通光标等待 helper 上报。
func (wall *nativeDesktopWall) ensureGameMouseBridge(client *nativeRDPClient) {
	if client == nil || !wall.controlling || wall.gameMouseConnecting || wall.gameMouseBridge != nil {
		return
	}
	wall.gameMouseConnecting = true
	generation := wall.gameMouseGeneration
	wall.gameMouseError = ""
	wall.updateCommands()
	win.InvalidateRect(wall.hwnd, nil, false)
	profile := client.profile
	go func() {
		bridge, err := startRelativeMouseBridge(profile)
		dispatchErr := wall.thread.call(func() error {
			if generation != wall.gameMouseGeneration || wall.active != client || !wall.controlling || !wall.visible || wall.gameMouseMode == gameMouseModeOff {
				bridge.Close()
				return nil
			}
			wall.gameMouseConnecting = false
			if err != nil {
				wall.gameMouseFailure("游戏鼠标连接失败")
				autoLog.Sugar.Warnf("[OneRemote] 游戏鼠标桥接启动失败: profile=%s err=%v", profile.ID, err)
				return nil
			}
			if !client.canControlDesktop() {
				bridge.Close()
				wall.releaseControl()
				return nil
			}
			wall.gameMouseBridge = bridge
			bridge.onState = func(want, alive bool) {
				_ = wall.thread.call(func() error { wall.handleGameMouseState(bridge, want, alive); return nil })
			}
			// 回调注册完毕才启动读取，确保首帧不会丢失。
			go bridge.readLoop()
			wall.updateCommands()
			if wall.gameMouseMode == gameMouseModeManual {
				wall.activateGameMouse(bridge)
			}
			return nil
		})
		if dispatchErr != nil && bridge != nil {
			bridge.Close()
		}
	}()
}

// handleGameMouseState 在窗口线程处理 helper 的状态与心跳。
func (wall *nativeDesktopWall) handleGameMouseState(bridge *relativeMouseBridge, wantRelative, alive bool) {
	if wall.gameMouseBridge != bridge {
		return
	}
	wall.remoteWantRelative = wantRelative
	if !alive {
		wall.gameMouseFailure("游戏鼠标连接已断开")
		return
	}
	if wall.gameMouseMode != gameMouseModeAuto || !wall.controlling || wall.altHoldRelease {
		return
	}
	if wantRelative {
		wall.scheduleGameMouseActivation()
	} else {
		wall.cancelGameMouseDebounce()
		wall.releaseGameMouse()
	}
}

// 即使 Stop 时回调已排入窗口队列，也要核对定时器身份。
func (wall *nativeDesktopWall) scheduleGameMouseActivation() {
	if wall.gameMouseActive || wall.gameMouseBridge == nil || wall.gameMouseDebounce != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(50*time.Millisecond, func() {
		_ = wall.thread.call(func() error {
			if wall.gameMouseDebounce != timer {
				return nil
			}
			wall.gameMouseDebounce = nil
			if wall.remoteWantRelative && wall.gameMouseMode == gameMouseModeAuto && wall.controlling && !wall.altHoldRelease {
				wall.activateGameMouse(wall.gameMouseBridge)
			}
			return nil
		})
	})
	wall.gameMouseDebounce = timer
}

// 取消当前自动锁定请求。
func (wall *nativeDesktopWall) cancelGameMouseDebounce() {
	if wall.gameMouseDebounce != nil {
		wall.gameMouseDebounce.Stop()
		wall.gameMouseDebounce = nil
	}
}

// Alt 期间继续接收远端状态，只暂停自动锁定。
func (wall *nativeDesktopWall) beginAltRelease() {
	wall.altHoldRelease = true
	wall.cancelGameMouseDebounce()
	wall.releaseGameMouse()
}

// 松开 Alt 后根据最新状态重新防抖。
func (wall *nativeDesktopWall) endAltRelease() {
	wall.altHoldRelease = false
	if wall.remoteWantRelative && wall.gameMouseMode == gameMouseModeAuto {
		wall.scheduleGameMouseActivation()
	}
}

// activateGameMouse 注册 Raw Input 并将系统光标固定在活动 RDP 子窗口中心。
func (wall *nativeDesktopWall) activateGameMouse(bridge *relativeMouseBridge) {
	if bridge == nil || bridge != wall.gameMouseBridge || wall.gameMouseActive || !wall.controlling || !wall.visible || !wall.activated || win.IsIconic(wall.hwnd) || wall.active == nil || wall.active.child == 0 || !wall.active.canControlDesktop() {
		return
	}
	device := win.RAWINPUTDEVICE{UsUsagePage: 0x01, UsUsage: 0x02, HwndTarget: wall.hwnd}
	if !win.RegisterRawInputDevices(&device, 1, uint32(unsafe.Sizeof(device))) {
		wall.gameMouseFailure("Raw Input 注册失败")
		return
	}
	wall.rawInputRegistered = true
	var bounds win.RECT
	if !win.GetWindowRect(wall.active.child, &bounds) {
		wall.gameMouseFailure("无法定位游戏窗口")
		return
	}
	cx, cy := (bounds.Left+bounds.Right)/2, (bounds.Top+bounds.Bottom)/2
	win.SetCursorPos(cx, cy)
	if ok, _, _ := relativeClipCursor.Call(uintptr(unsafe.Pointer(&win.RECT{Left: cx, Top: cy, Right: cx + 1, Bottom: cy + 1}))); ok == 0 {
		wall.gameMouseFailure("无法锁定光标")
		return
	}
	wall.cursorHideCount = 0
	for {
		result, _, _ := relativeShowCursor.Call(uintptr(0))
		wall.cursorHideCount++
		if int32(result) < 0 {
			break
		}
	}
	wall.cursorHidden = true
	wall.gameMouseBridge = bridge
	wall.gameMouseActive = true
	bridge.SetLockState(true)
	wall.gameMouseError = ""
	win.InvalidateRect(wall.hwnd, nil, false)
	wall.updateCommands()
}

// releaseGameMouse 恢复光标剪裁与显示计数，并注销 Raw Input。
func (wall *nativeDesktopWall) releaseGameMouse() {
	if !wall.gameMouseActive && !wall.rawInputRegistered && !wall.cursorHidden {
		return
	}
	if wall.gameMouseActive {
		wall.gameMouseBridge.SetLockState(false)
		relativeClipCursor.Call(0)
	}
	if wall.rawInputRegistered {
		device := win.RAWINPUTDEVICE{UsUsagePage: 0x01, UsUsage: 0x02, DwFlags: 0x00000001}
		win.RegisterRawInputDevices(&device, 1, uint32(unsafe.Sizeof(device)))
		wall.rawInputRegistered = false
	}
	if wall.cursorHidden {
		for count := 0; count < wall.cursorHideCount; count++ {
			relativeShowCursor.Call(1)
		}
		wall.cursorHidden = false
		wall.cursorHideCount = 0
	}
	wasActive := wall.gameMouseActive
	wall.gameMouseActive = false
	if wasActive {
		win.InvalidateRect(wall.hwnd, nil, false)
	}
	wall.updateCommands()
}

func (wall *nativeDesktopWall) windowProc(hwnd win.HWND, message uint32, word, data uintptr) uintptr {
	switch message {
	case win.WM_INPUT:
		if hwnd == wall.hwnd && wall.gameMouseActive {
			var size uint32
			win.GetRawInputData(win.HRAWINPUT(data), win.RID_INPUT, nil, &size, uint32(unsafe.Sizeof(win.RAWINPUTHEADER{})))
			buffer := make([]byte, size)
			if size != 0 && win.GetRawInputData(win.HRAWINPUT(data), win.RID_INPUT, unsafe.Pointer(&buffer[0]), &size, uint32(unsafe.Sizeof(win.RAWINPUTHEADER{}))) != ^uint32(0) {
				raw := (*win.RAWINPUTMOUSE)(unsafe.Pointer(&buffer[0]))
				if raw.Header.DwType == win.RIM_TYPEMOUSE && raw.Data.UsFlags&win.MOUSE_MOVE_ABSOLUTE == 0 && (raw.Data.LLastX != 0 || raw.Data.LLastY != 0) {
					wall.gameMouseBridge.SendDelta(raw.Data.LLastX, raw.Data.LLastY)
				}
			}
			return 0
		}
	case win.WM_KILLFOCUS:
		if hwnd == wall.hwnd {
			nextFocus := win.HWND(word)
			if nextFocus == 0 || (nextFocus != wall.hwnd && !win.IsChild(wall.hwnd, nextFocus)) {
				wall.releaseControl()
			}
		}
	case win.WM_NCCALCSIZE:
		if hwnd == wall.hwnd {
			return 0
		}
	case win.WM_NCHITTEST:
		if hwnd == wall.hwnd {
			return wall.hitTest(data)
		}
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_PAINT:
		var paint win.PAINTSTRUCT
		hdc := win.BeginPaint(hwnd, &paint)
		if hdc != 0 {
			var area win.RECT
			win.GetClientRect(hwnd, &area)
			nativePaintFill(hdc, area, nativeColorWindow, 0)
			dpi := nativeWindowDPI(hwnd)
			if hwnd == wall.hwnd {
				wall.paintToolbar(hdc, area.Right, dpi)
			} else if wall.active == nil {
				panelWidth := (360*dpi + 48) / 96
				panelHeight := (132*dpi + 48) / 96
				panelLeft := max(0, (area.Right-panelWidth)/2)
				panelTop := max(0, (area.Bottom-panelHeight)/2)
				panel := win.RECT{
					Left:   panelLeft,
					Top:    panelTop,
					Right:  min(area.Right, panelLeft+panelWidth),
					Bottom: min(area.Bottom, panelTop+panelHeight),
				}
				nativePaintFill(hdc, panel, nativeColorSurface, (12*dpi+48)/96)
				titleRect := panel
				titleRect.Top += (22*dpi + 48) / 96
				titleRect.Bottom = titleRect.Top + (24*dpi+48)/96
				title, hint := "暂无本机画面", "在档案页选择账户并打开「本机查看」"
				if len(wall.clients) > 0 {
					title, hint = "画面已全部隐藏", "从托盘或档案页重新打开要查看的账户"
				}
				nativeDrawLabel(hdc, title, titleRect, nativeColorText, win.HGDIOBJ(wall.buttonFont),
					win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_NOPREFIX)
				hintRect := panel
				hintRect.Top += (55*dpi + 48) / 96
				hintRect.Bottom -= (18*dpi + 48) / 96
				nativeDrawLabel(hdc, hint, hintRect, nativeColorTextMuted, win.HGDIOBJ(wall.smallFont),
					win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_NOPREFIX)
			}
			win.EndPaint(hwnd, &paint)
		}
		return 0
	case win.WM_DRAWITEM:
		item := (*win.DRAWITEMSTRUCT)(unsafe.Pointer(data))
		if item != nil && wall.drawToolbarButton(item, nativeWindowDPI(wall.hwnd)) {
			return 1
		}
	case win.WM_COMMAND:
		if hwnd == wall.hwnd && data != 0 && uint16(word>>16) == win.BN_CLICKED && win.IsWindowEnabled(win.HWND(data)) &&
			win.GetParent(win.HWND(data)) == hwnd && win.GetWindowLong(win.HWND(data), win.GWL_ID) == int32(uint16(word)) {
			switch uint16(word) {
			case nativeWallGridCommand:
				wall.setSingle(false)
			case nativeWallFocusCommand:
				wall.setSingle(true)
			case nativeWallControlCommand:
				wall.toggleControl(wall.active)
			case nativeWallProgramsCommand:
				wall.showProgramMenu()
			case nativeWallRunCommand:
				if client := wall.active; client != nil && client.canRunSelectedAction() {
					wall.releaseControl()
					client.handleToolbarCommand(nativeCommandRunActions)
				}
			case nativeWallMoreCommand:
				wall.showMoreMenu()
			case nativeWallGameMouseCommand:
				wall.toggleGameMouseButton()
			case nativeWallShortcutsCommand:
				if wall.controlling && wall.active != nil && wall.active.canControlDesktop() {
					wall.active.showShortcutMenu(wall.shortcutButton)
				}
			case nativeWallMinimizeCommand:
				win.ShowWindow(wall.hwnd, win.SW_MINIMIZE)
			case nativeWallMaximizeCommand:
				if win.IsZoomed(wall.hwnd) {
					win.ShowWindow(wall.hwnd, win.SW_RESTORE)
				} else {
					win.ShowWindow(wall.hwnd, win.SW_MAXIMIZE)
				}
				wall.layout()
			case nativeWallCloseCommand:
				wall.hide()
			}
		}
		return 0
	case win.WM_CLOSE:
		wall.hide()
		return 0
	case win.WM_ACTIVATE:
		if hwnd == wall.hwnd {
			wall.activated = uint16(word) != win.WA_INACTIVE
			if !wall.activated {
				wall.cancelKeyPress()
				wall.releaseControl()
			}
		}
	case win.WM_SIZE:
		if hwnd == wall.hwnd {
			if word == 1 {
				wall.cancelKeyPress()
				wall.releaseControl()
			}
			wall.layout()
		}
		return 0
	case win.WM_SETFOCUS:
		if wall.controlling && wall.active != nil {
			win.SetFocus(wall.active.child)
		}
		return 0
	case win.WM_GETMINMAXINFO:
		if hwnd == wall.hwnd && data != 0 {
			info := (*win.MINMAXINFO)(unsafe.Pointer(data))
			dpi := nativeWindowDPI(hwnd)
			info.PtMinTrackSize.X = (760*dpi + 48) / 96
			info.PtMinTrackSize.Y = (420*dpi + 48) / 96
		}
		return 0
	case win.WM_DPICHANGED:
		if hwnd == wall.hwnd && data != 0 {
			bounds := (*win.RECT)(unsafe.Pointer(data))
			win.SetWindowPos(hwnd, 0, bounds.Left, bounds.Top, bounds.Right-bounds.Left, bounds.Bottom-bounds.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
			wall.refreshDPI()
			wall.layout()
		}
		return 0
	case win.WM_VSCROLL:
		wall.releaseControl()
		switch uint16(word) {
		case win.SB_TOP:
			wall.scrollY = 0
		case win.SB_BOTTOM:
			wall.scrollY = wall.scrollMax
		case win.SB_LINEUP:
			wall.scrollY -= 48
		case win.SB_LINEDOWN:
			wall.scrollY += 48
		case win.SB_PAGEUP:
			wall.scrollY -= wall.pageHeight
		case win.SB_PAGEDOWN:
			wall.scrollY += wall.pageHeight
		case win.SB_THUMBPOSITION, win.SB_THUMBTRACK:
			scroll := win.SCROLLINFO{FMask: win.SIF_TRACKPOS}
			scroll.CbSize = uint32(unsafe.Sizeof(scroll))
			if win.GetScrollInfo(hwnd, win.SB_VERT, &scroll) {
				wall.scrollY = scroll.NTrackPos
			}
		}
		wall.layout()
		return 0
	case win.WM_MOUSEWHEEL:
		wall.releaseControl()
		wall.scrollY -= int32(int16(word>>16)) / 120 * 72
		wall.layout()
		return 0
	}
	return win.DefWindowProc(hwnd, message, word, data)
}

func (wall *nativeDesktopWall) hitTest(value uintptr) uintptr {
	point := win.POINT{
		X: int32(int16(value & 0xffff)),
		Y: int32(int16((value >> 16) & 0xffff)),
	}
	if !win.ScreenToClient(wall.hwnd, &point) {
		return win.HTCLIENT
	}
	var area win.RECT
	if !win.GetClientRect(wall.hwnd, &area) {
		return win.HTCLIENT
	}
	dpi := nativeWindowDPI(wall.hwnd)
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	border := px(nativeWindowResizeDip)
	left, right := point.X <= border, point.X >= area.Right-border
	top, bottom := point.Y <= border, point.Y >= area.Bottom-border
	if !win.IsZoomed(wall.hwnd) {
		switch {
		case left && top:
			return win.HTTOPLEFT
		case right && top:
			return win.HTTOPRIGHT
		case left && bottom:
			return win.HTBOTTOMLEFT
		case right && bottom:
			return win.HTBOTTOMRIGHT
		case left:
			return win.HTLEFT
		case right:
			return win.HTRIGHT
		case top:
			return win.HTTOP
		case bottom:
			return win.HTBOTTOM
		}
	}
	if point.Y < px(nativeWallHeaderDip) {
		for _, button := range []win.HWND{
			wall.gridButton, wall.focusButton,
			wall.minimizeButton, wall.maximizeButton, wall.closeButton,
		} {
			var buttonRect win.RECT
			if !win.GetWindowRect(button, &buttonRect) {
				continue
			}
			topLeft := win.POINT{X: buttonRect.Left, Y: buttonRect.Top}
			bottomRight := win.POINT{X: buttonRect.Right, Y: buttonRect.Bottom}
			if !win.ScreenToClient(wall.hwnd, &topLeft) || !win.ScreenToClient(wall.hwnd, &bottomRight) {
				continue
			}
			if point.X >= topLeft.X && point.X < bottomRight.X &&
				point.Y >= topLeft.Y && point.Y < bottomRight.Y {
				return win.HTCLIENT
			}
		}
		return win.HTCAPTION
	}
	return win.HTCLIENT
}

func (client *nativeRDPClient) paintWallTileChrome(hdc win.HDC) {
	var area win.RECT
	if !win.GetClientRect(client.top, &area) {
		return
	}
	dpi := nativeWindowDPI(client.top)
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	titleHeight := px(nativeWallTileTitleDip)
	nativePaintFill(hdc, area, nativeColorWindow, 0)
	nativePaintFill(hdc, win.RECT{Right: area.Right, Bottom: titleHeight}, nativeColorHeader, 0)
	border := nativeColorBorder
	if client.wall.active == client {
		border = nativeColorAccent
		if client.wall.controlling {
			border = nativeColorAccentHover
		}
	}
	nativePaintFill(hdc, win.RECT{Left: px(2), Top: px(8), Right: px(5), Bottom: titleHeight - px(8)}, border, px(3))
	statusRect := win.RECT{Left: area.Right - px(112), Right: area.Right - px(12), Bottom: titleHeight}
	_, statusColor := nativeStatusColors(client.status)
	status := client.status
	if client.actionReceipt != "" {
		statusRect.Left = max(area.Right/2, area.Right-px(300))
		status += " · " + client.actionReceipt
	}
	nativeDrawLabel(hdc, status, statusRect, statusColor, win.HGDIOBJ(client.bodyFont),
		win.DT_RIGHT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
	title := win.RECT{Left: px(14), Right: statusRect.Left - px(8), Bottom: titleHeight}
	nativeDrawLabel(hdc, client.profile.Name, title, nativeColorText, win.HGDIOBJ(client.titleFont),
		win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
}
