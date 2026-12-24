package OneRemote

import (
	"fmt"
	"slices"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type wallToolbarLayout struct {
	title, grid, focus, minimize, maximize, close win.RECT
	account, mode, control, program, run, more    win.RECT
	gameMouse, shortcut                           win.RECT
	height                                        int32
}

func nativeWallToolbarLayout(width, dpi int32) wallToolbarLayout {
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	rowEnd := px(nativeWallHeaderDip)
	bar := wallToolbarLayout{height: px(nativeWallHeaderDip + nativeWallAccountDip)}
	right := width - px(8)
	take := func(buttonWidth, top, bottom, gap int32) win.RECT {
		rect := win.RECT{Left: right - buttonWidth, Top: top, Right: right, Bottom: bottom}
		right = rect.Left - gap
		return rect
	}
	top, bottom := px(9), rowEnd-px(9)
	bar.close = take(px(42), top, bottom, px(2))
	bar.maximize = take(px(42), top, bottom, px(2))
	bar.minimize = take(px(42), top, bottom, px(18))
	bar.focus = take(px(60), top, bottom, px(2))
	bar.grid = take(px(60), top, bottom, px(14))
	bar.title = win.RECT{Left: px(50), Right: right, Bottom: rowEnd}

	right = width - px(16)
	top, bottom = rowEnd+px(12), bar.height-px(12)
	bar.more = take(px(68), top, bottom, px(8))
	bar.run = take(px(64), top, bottom, px(6))
	bar.program = take(min(px(244), max(px(136), width/4)), top, bottom, px(12))
	bar.control = take(px(76), top, bottom, px(14))
	bar.gameMouse = take(px(96), top, bottom, px(8))
	bar.shortcut = take(px(88), top, bottom, px(8))
	bar.mode = take(px(56), rowEnd+px(17), bar.height-px(17), px(10))
	bar.account = win.RECT{Left: px(18), Top: rowEnd + px(5), Right: right, Bottom: bar.height - px(5)}
	return bar
}

func (bar wallToolbarLayout) placeButtons(wall *nativeDesktopWall) {
	for _, slot := range []struct {
		button win.HWND
		bounds win.RECT
	}{
		{wall.gridButton, bar.grid}, {wall.focusButton, bar.focus},
		{wall.minimizeButton, bar.minimize}, {wall.maximizeButton, bar.maximize}, {wall.closeButton, bar.close},
		{wall.controlButton, bar.control}, {wall.programButton, bar.program}, {wall.runButton, bar.run}, {wall.moreButton, bar.more},
		{wall.gameMouseButton, bar.gameMouse},
		{wall.shortcutButton, bar.shortcut},
	} {
		bounds := slot.bounds
		win.SetWindowPos(slot.button, 0, bounds.Left, bounds.Top, bounds.Right-bounds.Left, bounds.Bottom-bounds.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
	}
}

// 工具栏只切换监测模式，未接管时不主动接管。
func (wall *nativeDesktopWall) toggleGameMouseButton() {
	if wall.gameMouseActive || wall.gameMouseMode != gameMouseModeOff {
		wall.gameMouseMode = gameMouseModeOff
		wall.stopGameMouseBridge()
	} else {
		wall.gameMouseMode = gameMouseModeAuto
		if wall.controlling {
			wall.ensureGameMouseBridge(wall.active)
		}
	}
	if wall.controlling && wall.active != nil {
		win.SetFocus(wall.active.child)
	}
	wall.updateCommands()
}

// 原生按钮文本和自绘标签共用同一状态。
func (wall *nativeDesktopWall) gameMouseLabel() string {
	switch {
	case wall.gameMouseConnecting:
		return "连接中…"
	case wall.gameMouseActive:
		return "已锁定"
	case wall.gameMouseMode == gameMouseModeAuto:
		return "自动鼠标"
	default:
		return "游戏鼠标"
	}
}

func (wall *nativeDesktopWall) controlLabel() string {
	if wall.controlling {
		return "释放"
	}
	return "接管"
}

func (wall *nativeDesktopWall) programLabel() string {
	if wall.active == nil || len(wall.active.actionItems) == 0 {
		return "暂无预定程序"
	}
	selected := wall.active.selectedActionID()
	for index, item := range wall.active.actionItems {
		if selected != "" && item.ID == selected {
			return wall.active.actionLabel(int32(index))
		}
	}
	return "选择预定程序"
}

const nativeWallLabelFlags = win.DT_VCENTER | win.DT_SINGLELINE | win.DT_END_ELLIPSIS | win.DT_NOPREFIX

func (wall *nativeDesktopWall) paintToolbar(hdc win.HDC, width, dpi int32) {
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	bar := nativeWallToolbarLayout(width, dpi)
	headerHeight := bar.title.Bottom
	nativePaintFill(hdc, win.RECT{Right: width, Bottom: headerHeight}, nativeColorHeader, 0)
	nativePaintFill(hdc, win.RECT{Top: headerHeight, Right: width, Bottom: bar.height}, nativeColorToolbar, 0)
	nativePaintFill(hdc, win.RECT{Top: bar.height - 1, Right: width, Bottom: bar.height}, nativeColorBorder, 0)
	for row := int32(0); row < 2; row++ {
		for column := int32(0); column < 2; column++ {
			left, top := px(18+column*11), px(16+row*11)
			nativePaintFill(hdc, win.RECT{Left: left, Top: top, Right: left + px(8), Bottom: top + px(8)}, nativeColorAccentHover, px(4))
		}
	}
	nativeDrawLabel(hdc, "本机桌面墙", bar.title, nativeColorText, win.HGDIOBJ(wall.titleFont), nativeWallLabelFlags)
	count := bar.title
	count.Left += px(110)
	nativeDrawLabel(hdc, fmt.Sprintf("%d 个会话", len(wall.clients)), count, nativeColorTextMuted, win.HGDIOBJ(wall.font), nativeWallLabelFlags)
	if wall.active == nil {
		nativeDrawLabel(hdc, "尚未选中账户", bar.account, nativeColorTextMuted, win.HGDIOBJ(wall.font), nativeWallLabelFlags)
		return
	}
	profile := wall.active.profile
	name, login := bar.account, bar.account
	name.Bottom = bar.account.Top + px(26)
	login.Top = name.Bottom
	identity := profile.Username
	if profile.Domain != "" {
		identity = profile.Domain + `\` + identity
	}
	nativeDrawLabel(hdc, profile.Name, name, nativeColorText, win.HGDIOBJ(wall.titleFont), nativeWallLabelFlags)
	nativeDrawLabel(hdc, identity, login, nativeColorTextMuted, win.HGDIOBJ(wall.font), nativeWallLabelFlags)
	mode, fill, text := "只读", nativeColorSurface, nativeColorTextMuted
	if wall.controlling {
		mode, fill, text = "控制中", nativeColorAccentSoft, nativeColorPendingText
	}
	nativePaintFill(hdc, bar.mode, fill, px(14))
	dotLeft, dotTop := bar.mode.Left+px(6), (bar.mode.Top+bar.mode.Bottom-px(5))/2
	nativePaintDot(hdc, win.RECT{Left: dotLeft, Top: dotTop, Right: dotLeft + px(5), Bottom: dotTop + px(5)}, text)
	badgeText := bar.mode
	badgeText.Left += px(10)
	nativeDrawLabel(hdc, mode, badgeText, text, win.HGDIOBJ(wall.buttonFont), nativeWallLabelFlags|win.DT_CENTER)
	// 在会话数和布局按钮之间显示提示，避免覆盖账户信息。
	hintRect := count
	hintRect.Left += px(90)
	hint, color := "Ctrl+Alt+M 开启游戏鼠标", nativeColorTextMuted
	switch {
	case wall.gameMouseError != "":
		hint, color = wall.gameMouseError, nativeColorDangerHover
	case wall.gameMouseConnecting:
		hint = "连接中…"
	case wall.gameMouseActive:
		hint, color = "游戏鼠标已锁定 · 按 Alt 呼出 / Ctrl+Alt+M 释放", nativeColorPendingText
	case wall.gameMouseMode == gameMouseModeAuto:
		hint = "自动游戏鼠标就绪 · Ctrl+Alt+M 手动切换"
	}
	nativeDrawLabel(hdc, hint, hintRect, color, win.HGDIOBJ(wall.font), nativeWallLabelFlags|win.DT_RIGHT)
}

func (wall *nativeDesktopWall) drawToolbarButton(item *win.DRAWITEMSTRUCT, dpi int32) bool {
	label := ""
	font := wall.buttonFont
	parent, fill, text := nativeColorHeader, nativeColorHeader, nativeColorText
	dropdown := false
	switch item.CtlID {
	case nativeWallGridCommand, nativeWallFocusCommand:
		grid := item.CtlID == nativeWallGridCommand
		label = "聚焦"
		if grid {
			label = "网格"
		}
		if grid != wall.single {
			fill, text = nativeColorAccentSoft, nativeColorPendingText
		} else {
			fill = nativeColorSurface
		}
	case nativeWallControlCommand:
		parent, fill, label = nativeColorToolbar, nativeColorSurface, wall.controlLabel()
		if wall.controlling {
			fill = nativeColorAccentSoft
		}
	case nativeWallProgramsCommand:
		parent, fill, label, dropdown = nativeColorToolbar, nativeColorSurface, wall.programLabel(), true
	case nativeWallRunCommand:
		parent, fill, label = nativeColorToolbar, nativeColorAccent, "运行"
	case nativeWallMoreCommand:
		parent, fill, label, dropdown = nativeColorToolbar, nativeColorToolbar, "更多", true
	case uint32(nativeWallGameMouseCommand):
		parent, fill, label = nativeColorToolbar, nativeColorSurface, wall.gameMouseLabel()
		switch {
		case wall.gameMouseActive:
			fill = nativeColorAccent
		case wall.gameMouseConnecting:
			fill = nativeColorToolbar
		case wall.gameMouseMode == gameMouseModeAuto:
			fill, text = nativeColorAccentSoft, nativeColorPendingText
		}
	case uint32(nativeWallShortcutsCommand):
		parent, fill, label, dropdown = nativeColorToolbar, nativeColorSurface, "组合键", true
	case uint32(nativeWallMinimizeCommand):
		label, font = "—", wall.iconFont
	case uint32(nativeWallMaximizeCommand):
		label, font = "□", wall.iconFont
		if win.IsZoomed(wall.hwnd) {
			label = "❐"
		}
	case uint32(nativeWallCloseCommand):
		label, font = "×", wall.iconFont
	default:
		return false
	}
	if item.ItemState&ownerDrawDisabled != 0 {
		fill, text = parent, nativeColorTextDisabled
	} else if item.ItemState&(ownerDrawSelected|ownerDrawHot) != 0 {
		switch item.CtlID {
		case uint32(nativeWallCloseCommand):
			fill = nativeColorDangerHover
		case nativeWallRunCommand:
			fill = nativeColorAccentHover
		default:
			fill = nativeColorSurfaceHover
		}
	}
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	rect := item.RcItem
	nativePaintFill(item.HDC, rect, parent, 0)
	nativePaintFill(item.HDC, rect, fill, px(10))
	labelRect := rect
	align := uint32(win.DT_CENTER)
	if dropdown {
		labelRect.Left += px(10)
		labelRect.Right -= px(22)
		align = win.DT_LEFT
		arrow := rect
		arrow.Left = rect.Right - px(23)
		arrow.Right -= px(5)
		nativeDrawLabel(item.HDC, "▾", arrow, text, win.HGDIOBJ(wall.font), nativeWallLabelFlags|win.DT_CENTER)
	}
	nativeDrawLabel(item.HDC, label, labelRect, text, win.HGDIOBJ(font), nativeWallLabelFlags|align)
	if item.ItemState&win.ODS_FOCUS != 0 && item.ItemState&ownerDrawNoFocusRect == 0 {
		inset := px(3)
		rect.Left, rect.Top, rect.Right, rect.Bottom = rect.Left+inset, rect.Top+inset, rect.Right-inset, rect.Bottom-inset
		nativePaintFocusRing(item.HDC, rect, nativeColorText, px(1))
	}
	return true
}

type wallMenuItem struct {
	id       uint32
	text     string
	checked  bool
	disabled bool
}

func (wall *nativeDesktopWall) popup(button win.HWND, entries []wallMenuItem) uint32 {
	target := wall.active
	wall.cancelKeyPress()
	wall.releaseControl()
	win.SetFocus(button)
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return 0
	}
	defer win.DestroyMenu(menu)
	for index, entry := range entries {
		item := win.MENUITEMINFO{FMask: win.MIIM_FTYPE, FType: win.MFT_SEPARATOR}
		item.CbSize = uint32(unsafe.Sizeof(item))
		if entry.id != 0 {
			label := strings.ReplaceAll(strings.ReplaceAll(entry.text, "&", "&&"), "\x00", "�")
			item.FMask |= win.MIIM_ID | win.MIIM_STRING | win.MIIM_STATE
			item.WID, item.FType, item.DwTypeData = entry.id, win.MFT_STRING, windows.StringToUTF16Ptr(label)
			if entry.checked {
				item.FState, item.FType = win.MFS_CHECKED, win.MFT_RADIOCHECK
			}
			if entry.disabled {
				item.FState |= win.MFS_DISABLED
			}
		}
		if !win.InsertMenuItem(menu, uint32(index), true, &item) {
			return 0
		}
	}
	var params win.TPMPARAMS
	params.CbSize = uint32(unsafe.Sizeof(params))
	if !win.GetWindowRect(button, &params.RcExclude) {
		return 0
	}
	choice := win.TrackPopupMenuEx(menu, win.TPM_RETURNCMD|win.TPM_NONOTIFY, params.RcExclude.Left, params.RcExclude.Bottom, wall.hwnd, &params)
	if wall.active != target || target == nil || target.wall != wall || target.isClosed() ||
		!wall.visible || win.IsIconic(wall.hwnd) {
		return 0
	}
	return uint32(choice)
}

func (wall *nativeDesktopWall) showProgramMenu() {
	target := wall.active
	if target == nil || target.actionBusy.Load() {
		return
	}
	selected := target.selectedActionID()
	entries := make([]wallMenuItem, len(target.actionItems))
	ids := make([]string, len(entries))
	for index, item := range target.actionItems {
		ids[index] = item.ID
		entries[index] = wallMenuItem{id: uint32(index + 1), text: target.actionLabel(int32(index)), checked: item.ID == selected}
	}
	if len(entries) == 0 {
		return
	}
	choice := wall.popup(wall.programButton, entries)
	if choice != 0 && int(choice) <= len(ids) && !target.actionBusy.Load() {
		target.selectAction(ids[choice-1])
	}
}

func (wall *nativeDesktopWall) showMoreMenu() {
	target := wall.active
	if target == nil {
		return
	}
	const (
		redraw = iota + 1
		detach
		hide
		logoff
	)
	choice := wall.popup(wall.moreButton, []wallMenuItem{
		{id: redraw, text: "重绘本机画面"}, {id: detach, text: "切回独立窗口"}, {id: hide, text: "隐藏当前画面"}, {},
		{id: logoff, text: "注销 Windows 会话…", disabled: !target.canControlDesktop() || target.actionBusy.Load()},
	})
	if choice == 0 {
		return
	}
	switch choice {
	case redraw:
		if target.child == 0 {
			return
		}
		win.RedrawWindow(target.child, nil, 0, win.RDW_INVALIDATE|win.RDW_ALLCHILDREN|win.RDW_UPDATENOW)
	case detach:
		wall.detach(target)
	case hide:
		wall.hideClient(target)
	case logoff:
		if target.canControlDesktop() && !target.actionBusy.Load() {
			target.handleToolbarCommand(nativeCommandLogoff)
		}
	}
}

func (wall *nativeDesktopWall) cancelKeyPress() {
	if button := wall.pressedKey.HWnd; button != 0 {
		wall.pressedKey = win.MSG{}
		win.SendMessage(button, win.BM_SETSTATE, 0, 0)
	}
}

func (wall *nativeDesktopWall) handleNavigation(msg *win.MSG) bool {
	if msg.Message != win.WM_KEYDOWN && msg.Message != win.WM_KEYUP {
		return false
	}
	switch msg.WParam {
	case win.VK_TAB, win.VK_RETURN, win.VK_SPACE, win.VK_LEFT, win.VK_RIGHT:
	default:
		return false
	}
	if win.GetAncestor(msg.HWnd, win.GA_ROOT) != wall.hwnd || nativeInputClient(msg.HWnd) != nil {
		return false
	}
	down := msg.Message == win.WM_KEYDOWN
	if down {
		win.SendMessage(wall.hwnd, win.WM_CHANGEUISTATE, win.UIS_CLEAR|win.UISF_HIDEFOCUS<<16, 0)
	}
	switch msg.WParam {
	case win.VK_TAB:
		if down {
			targets := []win.HWND{wall.gridButton, wall.focusButton, wall.minimizeButton, wall.maximizeButton,
				wall.closeButton, wall.controlButton, wall.programButton, wall.runButton, wall.moreButton, wall.gameMouseButton, wall.shortcutButton}
			for _, client := range wall.clients {
				targets = append(targets, client.top)
			}
			targets = slices.DeleteFunc(targets, func(hwnd win.HWND) bool {
				return !win.IsWindowEnabled(hwnd) || !win.IsWindowVisible(hwnd)
			})
			if len(targets) != 0 {
				index := slices.Index(targets, msg.HWnd)
				next := index + 1
				if win.GetKeyState(win.VK_SHIFT) < 0 {
					next = max(0, index) + len(targets) - 1
				}
				wall.focusLocal(targets[next%len(targets)])
			}
		}
	case win.VK_RETURN, win.VK_SPACE:
		if win.GetParent(msg.HWnd) != wall.hwnd || msg.HWnd == wall.viewport {
			return false
		}
		if down {
			if msg.LParam&(1<<30) == 0 && win.IsWindowEnabled(msg.HWnd) {
				wall.cancelKeyPress()
				wall.pressedKey = *msg
				win.SendMessage(msg.HWnd, win.BM_SETSTATE, 1, 0)
			}
		} else if sameNativeKey(&wall.pressedKey, msg) {
			pressed := wall.pressedKey.HWnd
			wall.cancelKeyPress()
			if pressed == msg.HWnd && win.GetFocus() == pressed && win.IsWindowEnabled(pressed) {
				win.SendMessage(pressed, win.BM_CLICK, 0, 0)
			}
		}
	default:
		if wall.active == nil || msg.HWnd != wall.active.top {
			return false
		}
		if down {
			step := 1
			if msg.WParam == win.VK_LEFT {
				step = -1
			}
			index := slices.Index(wall.clients, wall.active)
			for range wall.clients {
				index = (index + step + len(wall.clients)) % len(wall.clients)
				if candidate := wall.clients[index]; candidate.view.wallVisible.Load() {
					wall.focusLocal(candidate.top)
					break
				}
			}
		}
	}
	return true
}

func (wall *nativeDesktopWall) focusLocal(hwnd win.HWND) {
	if hwnd != wall.pressedKey.HWnd {
		wall.cancelKeyPress()
	}
	if client := nativeClientForWindow(hwnd); client != nil && client.wall == wall {
		wall.activate(client)
		var tile, viewport win.RECT
		if win.GetWindowRect(hwnd, &tile) && win.GetClientRect(wall.viewport, &viewport) {
			origin := win.POINT{}
			win.ClientToScreen(wall.viewport, &origin)
			offset := tile.Top - origin.Y
			if offset >= 0 && tile.Bottom-tile.Top < viewport.Bottom {
				offset = max(0, tile.Bottom-origin.Y-viewport.Bottom)
			}
			next := min(wall.scrollMax, max(0, wall.scrollY+offset))
			if next != wall.scrollY {
				wall.scrollY = next
				wall.layout()
			}
		}
	}
	win.SetFocus(hwnd)
}
