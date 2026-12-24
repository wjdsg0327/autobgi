package OneRemote

import (
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	nativeWindowMinWidth   int32 = 640
	nativeWindowMinHeight  int32 = 360
	nativeWindowResizeDip  int32 = 7
	nativeWindowTitleDip   int32 = 48
	nativeWindowChromeDip  int32 = 96
	nativeWallHeaderDip    int32 = 52
	nativeWallAccountDip   int32 = 58
	nativeWallTileTitleDip int32 = 36

	ownerDrawSelected    = 0x0001
	ownerDrawDisabled    = 0x0004
	ownerDrawHot         = 0x0040
	ownerDrawNoFocusRect = 0x0200
)

var (
	nativeColorWindow       = win.RGB(19, 23, 31)
	nativeColorHeader       = win.RGB(27, 32, 42)
	nativeColorToolbar      = win.RGB(32, 38, 49)
	nativeColorSurface      = win.RGB(42, 49, 62)
	nativeColorSurfaceHover = win.RGB(56, 66, 82)
	nativeColorText         = win.RGB(242, 245, 249)
	nativeColorTextMuted    = win.RGB(160, 172, 188)
	nativeColorTextDisabled = win.RGB(108, 120, 137)
	nativeColorBorder       = win.RGB(63, 74, 90)
	nativeColorAccent       = win.RGB(71, 137, 235)
	nativeColorAccentHover  = win.RGB(91, 157, 247)
	nativeColorAccentSoft   = win.RGB(34, 63, 104)
	nativeColorAccentText   = win.RGB(255, 255, 255)
	nativeColorDanger       = win.RGB(178, 72, 84)
	nativeColorDangerHover  = win.RGB(207, 88, 99)
	nativeColorDangerSoft   = win.RGB(76, 42, 49)
	nativeColorSuccessBg    = win.RGB(34, 77, 58)
	nativeColorSuccessText  = win.RGB(120, 226, 165)
	nativeColorPendingBg    = win.RGB(35, 65, 105)
	nativeColorPendingText  = win.RGB(133, 194, 255)
	nativeColorWarningBg    = win.RGB(82, 66, 33)
	nativeColorWarningText  = win.RGB(244, 199, 111)
	nativeColorErrorBg      = win.RGB(87, 43, 50)
	nativeColorErrorText    = win.RGB(255, 160, 165)
)

func (c *nativeRDPClient) initializeChromeResources() {
	c.controlBrush = nativeCreateBrush(nativeColorSurface)
	dpi := nativeWindowDPI(c.top)
	c.titleFont = nativeCreateFont((16*dpi+48)/96, 600)
	c.bodyFont = nativeCreateFont((13*dpi+48)/96, 400)
	c.smallFont = nativeCreateFont((11*dpi+48)/96, 400)
	c.buttonFont = nativeCreateFont((12*dpi+48)/96, 600)
	c.iconFont = nativeCreateFont((15*dpi+48)/96, 400)
}

func nativeWindowDPI(hwnd win.HWND) int32 {
	dpi := int32(win.GetDpiForWindow(hwnd))
	if dpi == 0 {
		return 96
	}
	return dpi
}

func (c *nativeRDPClient) refreshChromeDPI() {
	c.releaseChromeResources()
	c.initializeChromeResources()
	for _, control := range []win.HWND{c.actionCombo, c.runButton, c.logoutButton, c.minButton, c.maximizeButton, c.closeButton, c.wallButton, c.gameMouseButton, c.shortcutButton} {
		if control != 0 {
			c.styleToolbarControl(control)
		}
	}
	if c.actionCombo != 0 {
		height := uintptr((30*nativeWindowDPI(c.top) + 48) / 96)
		win.SendMessage(c.actionCombo, win.CB_SETITEMHEIGHT, ^uintptr(0), height)
		win.SendMessage(c.actionCombo, win.CB_SETITEMHEIGHT, 0, height)
	}
}

func (c *nativeRDPClient) releaseChromeResources() {
	for _, object := range []win.HGDIOBJ{
		win.HGDIOBJ(c.titleFont),
		win.HGDIOBJ(c.bodyFont),
		win.HGDIOBJ(c.smallFont),
		win.HGDIOBJ(c.buttonFont),
		win.HGDIOBJ(c.iconFont),
	} {
		if object != 0 {
			win.DeleteObject(object)
		}
	}
	if c.controlBrush != 0 {
		win.DeleteObject(win.HGDIOBJ(c.controlBrush))
		c.controlBrush = 0
	}
	c.titleFont = 0
	c.bodyFont = 0
	c.smallFont = 0
	c.buttonFont = 0
	c.iconFont = 0
}

func nativeCreateBrush(color win.COLORREF) win.HBRUSH {
	return win.CreateBrushIndirect(&win.LOGBRUSH{LbStyle: win.BS_SOLID, LbColor: color})
}

func nativeCreateFont(height, weight int32) win.HFONT {
	var font win.LOGFONT
	font.LfHeight = -height
	font.LfWeight = weight
	font.LfCharSet = 1
	font.LfQuality = 5
	font.LfPitchAndFamily = 1
	name, err := windows.UTF16FromString("Microsoft YaHei UI")
	if err != nil {
		return 0
	}
	copy(font.LfFaceName[:], name)
	return win.CreateFontIndirect(&font)
}

func nativePaintFill(hdc win.HDC, rect win.RECT, color win.COLORREF, radius int32) {
	if rect.Right <= rect.Left || rect.Bottom <= rect.Top {
		return
	}
	brush := nativeCreateBrush(color)
	if brush == 0 {
		return
	}
	oldBrush := win.SelectObject(hdc, win.HGDIOBJ(brush))
	oldPen := win.SelectObject(hdc, win.GetStockObject(win.NULL_PEN))
	if radius > 0 {
		win.RoundRect(hdc, rect.Left, rect.Top, rect.Right, rect.Bottom, radius, radius)
	} else {
		win.Rectangle_(hdc, rect.Left, rect.Top, rect.Right, rect.Bottom)
	}
	win.SelectObject(hdc, oldPen)
	win.SelectObject(hdc, oldBrush)
	win.DeleteObject(win.HGDIOBJ(brush))
}

func nativePaintDot(hdc win.HDC, rect win.RECT, color win.COLORREF) {
	if rect.Right <= rect.Left || rect.Bottom <= rect.Top {
		return
	}
	brush := nativeCreateBrush(color)
	if brush == 0 {
		return
	}
	oldBrush := win.SelectObject(hdc, win.HGDIOBJ(brush))
	oldPen := win.SelectObject(hdc, win.GetStockObject(win.NULL_PEN))
	win.Ellipse(hdc, rect.Left, rect.Top, rect.Right, rect.Bottom)
	win.SelectObject(hdc, oldPen)
	win.SelectObject(hdc, oldBrush)
	win.DeleteObject(win.HGDIOBJ(brush))
}

func nativePaintFocusRing(hdc win.HDC, rect win.RECT, color win.COLORREF, thickness int32) {
	if rect.Right <= rect.Left || rect.Bottom <= rect.Top || thickness <= 0 {
		return
	}
	nativePaintFill(hdc, win.RECT{Left: rect.Left, Top: rect.Top, Right: rect.Right, Bottom: rect.Top + thickness}, color, 0)
	nativePaintFill(hdc, win.RECT{Left: rect.Left, Top: rect.Bottom - thickness, Right: rect.Right, Bottom: rect.Bottom}, color, 0)
	nativePaintFill(hdc, win.RECT{Left: rect.Left, Top: rect.Top + thickness, Right: rect.Left + thickness, Bottom: rect.Bottom - thickness}, color, 0)
	nativePaintFill(hdc, win.RECT{Left: rect.Right - thickness, Top: rect.Top + thickness, Right: rect.Right, Bottom: rect.Bottom - thickness}, color, 0)
}

func nativeDrawLabel(hdc win.HDC, text string, rect win.RECT, color win.COLORREF, font win.HGDIOBJ, flags uint32) {
	value, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	if font == 0 {
		font = win.GetStockObject(win.DEFAULT_GUI_FONT)
	}
	oldFont := win.SelectObject(hdc, font)
	oldColor := win.SetTextColor(hdc, color)
	oldMode := win.SetBkMode(hdc, win.TRANSPARENT)
	win.DrawTextEx(hdc, value, -1, &rect, flags, nil)
	win.SetBkMode(hdc, oldMode)
	win.SetTextColor(hdc, oldColor)
	win.SelectObject(hdc, oldFont)
}

func (c *nativeRDPClient) paintChrome(hdc win.HDC) {
	if c.wall != nil {
		c.paintWallTileChrome(hdc)
		return
	}
	var area win.RECT
	if !win.GetClientRect(c.top, &area) {
		return
	}
	dpi := int32(win.GetDpiForWindow(c.top))
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	headerHeight := px(nativeWindowChromeDip)
	titleHeight := px(nativeWindowTitleDip)
	width := area.Right

	nativePaintFill(hdc, area, nativeColorWindow, 0)
	nativePaintFill(hdc, win.RECT{Right: width, Bottom: titleHeight}, nativeColorHeader, 0)
	nativePaintFill(hdc, win.RECT{Top: titleHeight, Right: width, Bottom: headerHeight}, nativeColorToolbar, 0)
	nativePaintFill(hdc, win.RECT{Top: headerHeight - 1, Right: width, Bottom: headerHeight}, nativeColorBorder, 0)
	accentWidth := px(160)
	if accentWidth > width {
		accentWidth = width
	}
	nativePaintFill(hdc, win.RECT{Top: headerHeight - 1, Right: accentWidth, Bottom: headerHeight}, nativeColorAccent, 0)

	iconRect := win.RECT{Left: px(16), Top: px(12), Right: px(48), Bottom: px(44)}
	nativePaintFill(hdc, iconRect, nativeColorAccent, px(16))
	nativeDrawLabel(hdc, "R", iconRect, nativeColorAccentText, win.HGDIOBJ(c.buttonFont),
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_NOPREFIX)

	statusWidth := px(118)
	controlWidth := px(38)
	padding := px(14)
	statusLeft := width - padding - controlWidth*3 - px(88) - statusWidth
	titleRect := win.RECT{Left: px(60), Top: px(8), Right: statusLeft - px(12), Bottom: px(30)}
	accountRect := win.RECT{Left: px(60), Top: px(29), Right: statusLeft - px(12), Bottom: px(46)}
	nativeDrawLabel(hdc, c.profile.Name, titleRect, nativeColorText, win.HGDIOBJ(c.titleFont),
		win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
	identity := c.profile.Username
	if c.profile.Domain != "" {
		identity = c.profile.Domain + `\` + identity
	}
	nativeDrawLabel(hdc, identity, accountRect, nativeColorTextMuted, win.HGDIOBJ(c.smallFont),
		win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
	hint := c.gameMouseHint()
	hintRect := win.RECT{Left: px(60), Top: px(47), Right: max(px(60), statusLeft-px(12)), Bottom: titleHeight}
	nativeDrawLabel(hdc, hint, hintRect, nativeColorTextMuted, win.HGDIOBJ(c.smallFont), win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)

	statusBackground, statusColor := nativeStatusColors(c.status)
	statusRect := win.RECT{Left: statusLeft, Top: px(11), Right: statusLeft + statusWidth, Bottom: px(37)}
	nativePaintFill(hdc, statusRect, statusBackground, px(13))
	nativeDrawLabel(hdc, c.status, statusRect, statusColor, win.HGDIOBJ(c.smallFont),
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)

	labelRect := win.RECT{Left: padding, Top: titleHeight + px(8), Right: padding + px(70), Bottom: titleHeight + px(40)}
	nativeDrawLabel(hdc, "会话操作", labelRect, nativeColorTextMuted, win.HGDIOBJ(c.smallFont),
		win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_NOPREFIX)
}

func nativeStatusColors(status string) (win.COLORREF, win.COLORREF) {
	switch {
	case strings.Contains(status, "断开") || strings.Contains(status, "失败"):
		return nativeColorErrorBg, nativeColorErrorText
	case strings.Contains(status, "注销"):
		return nativeColorWarningBg, nativeColorWarningText
	case strings.Contains(status, "正在") || strings.Contains(status, "连接中"):
		return nativeColorPendingBg, nativeColorPendingText
	case strings.Contains(status, "已连接"):
		return nativeColorSuccessBg, nativeColorSuccessText
	default:
		return nativeColorSurface, nativeColorTextMuted
	}
}

func (c *nativeRDPClient) drawItem(item *win.DRAWITEMSTRUCT) bool {
	if item == nil {
		return false
	}
	switch item.CtlID {
	case uint32(nativeCommandActionCombo):
		c.drawActionItem(item)
		return true
	case uint32(nativeCommandRunActions), uint32(nativeCommandLogoff),
		uint32(nativeCommandMinimize), uint32(nativeCommandMaximize), uint32(nativeCommandClose), uint32(nativeCommandWall), uint32(nativeCommandGameMouse), uint32(nativeCommandShortcuts):
		c.drawButtonItem(item)
		return true
	default:
		return false
	}
}

func (c *nativeRDPClient) measureItem(item *win.MEASUREITEMSTRUCT) bool {
	if item == nil || item.CtlID != uint32(nativeCommandActionCombo) {
		return false
	}
	dpi := int32(win.GetDpiForWindow(c.top))
	item.ItemHeight = uint32((30*dpi + 48) / 96)
	return true
}

func (c *nativeRDPClient) drawActionItem(item *win.DRAWITEMSTRUCT) {
	rect := item.RcItem
	disabled := item.ItemState&ownerDrawDisabled != 0
	selected := item.ItemState&ownerDrawSelected != 0
	background := nativeColorSurface
	if selected {
		background = nativeColorSurfaceHover
	}
	if disabled {
		background = nativeColorHeader
	}
	nativePaintFill(item.HDC, rect, background, 0)

	label := "选择预定程序"
	index := item.ItemID
	if index < 0 {
		value := win.SendMessage(c.actionCombo, win.CB_GETCURSEL, 0, 0)
		if value != ^uintptr(0) {
			index = int32(value)
		}
	}
	if index >= 0 {
		label = c.actionLabel(index)
	}
	textColor := nativeColorText
	if disabled {
		textColor = nativeColorTextDisabled
	}
	textRect := rect
	padding := (8*nativeWindowDPI(c.top) + 48) / 96
	textRect.Left += padding
	textRect.Right -= padding
	nativeDrawLabel(item.HDC, label, textRect, textColor, win.HGDIOBJ(c.bodyFont),
		win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX)
}

func (c *nativeRDPClient) actionLabel(index int32) string {
	if index < 0 || int(index) >= len(c.actionItems) {
		if len(c.actionItems) == 0 {
			return "暂无预定程序"
		}
		return "选择预定程序"
	}
	label := strings.TrimSpace(c.actionItems[index].Name)
	if label == "" {
		return c.actionItems[index].ID
	}
	return label
}

func (c *nativeRDPClient) drawButtonItem(item *win.DRAWITEMSTRUCT) {
	rect := item.RcItem
	selected := item.ItemState&ownerDrawSelected != 0
	disabled := item.ItemState&ownerDrawDisabled != 0
	background := win.COLORREF(0)
	textColor := nativeColorText
	label := ""
	font := win.HGDIOBJ(c.buttonFont)

	switch item.CtlID {
	case uint32(nativeCommandRunActions):
		background = nativeColorAccent
		if selected {
			background = nativeColorAccentHover
		}
		label = "运行"
	case uint32(nativeCommandLogoff):
		background = nativeColorDangerSoft
		if selected {
			background = nativeColorDangerHover
		}
		label = "注销"
	case uint32(nativeCommandMinimize):
		label = "—"
		font = win.HGDIOBJ(c.iconFont)
		background = nativeColorHeader
	case uint32(nativeCommandMaximize):
		label = "❐"
		if !win.IsZoomed(c.top) {
			label = "□"
		}
		font = win.HGDIOBJ(c.iconFont)
		background = nativeColorHeader
	case uint32(nativeCommandClose):
		label = "×"
		font = win.HGDIOBJ(c.iconFont)
		background = nativeColorHeader
		if selected {
			background = nativeColorDangerHover
		}
	case uint32(nativeCommandWall):
		label = "桌面墙"
		background = nativeColorSurface
		if selected {
			background = nativeColorSurfaceHover
		}
	case uint32(nativeCommandGameMouse):
		label = c.gameMouseLabel()
		background = nativeColorSurface
		if c.gameMouseActive {
			background = nativeColorAccent
		} else if c.gameMouseMode == gameMouseModeAuto {
			background, textColor = nativeColorAccentSoft, nativeColorPendingText
		}
	case uint32(nativeCommandShortcuts):
		label = "组合键"
		background = nativeColorSurface
	}

	if disabled {
		background = nativeColorHeader
		textColor = nativeColorTextDisabled
	}
	if background != 0 {
		dpi := nativeWindowDPI(c.top)
		parentColor := nativeColorHeader
		if item.CtlID == uint32(nativeCommandRunActions) || item.CtlID == uint32(nativeCommandLogoff) || item.CtlID == uint32(nativeCommandGameMouse) {
			parentColor = nativeColorToolbar
		}
		nativePaintFill(item.HDC, rect, parentColor, 0)
		nativePaintFill(item.HDC, rect, background, (7*dpi+48)/96)
	}
	labelRect := rect
	if item.CtlID == uint32(nativeCommandShortcuts) {
		dpi := nativeWindowDPI(c.top)
		labelRect.Right -= (18*dpi + 48) / 96
		arrow := rect
		arrow.Left = rect.Right - (20*dpi+48)/96
		nativeDrawLabel(item.HDC, "▾", arrow, textColor, win.HGDIOBJ(c.smallFont),
			win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_NOPREFIX)
	}
	nativeDrawLabel(item.HDC, label, labelRect, textColor, font,
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_NOPREFIX)
	if item.ItemState&win.ODS_FOCUS != 0 && item.ItemState&ownerDrawNoFocusRect == 0 {
		dpi := nativeWindowDPI(c.top)
		focusRect := rect
		inset := max(2, (3*dpi+48)/96)
		focusRect.Left += inset
		focusRect.Top += inset
		focusRect.Right -= inset
		focusRect.Bottom -= inset
		nativePaintFocusRing(item.HDC, focusRect, nativeColorAccentHover, max(1, (2*dpi+48)/96))
	}
}

func (c *nativeRDPClient) controlColor(hdc win.HDC, _ win.HWND) win.HBRUSH {
	if c.controlBrush == 0 {
		return 0
	}
	win.SetTextColor(hdc, nativeColorText)
	win.SetBkColor(hdc, nativeColorSurface)
	win.SetBkMode(hdc, win.OPAQUE)
	return c.controlBrush
}

func (c *nativeRDPClient) handleChromeCommand(command uint16) bool {
	switch command {
	case nativeCommandWall:
		if err := c.thread.openNativeWall(c.profile.ID); err != nil {
			win.MessageBox(c.top, windows.StringToUTF16Ptr(err.Error()), windows.StringToUTF16Ptr("打开本机桌面墙失败"), win.MB_OK|win.MB_ICONERROR)
		}
	case nativeCommandGameMouse:
		c.toggleGameMouseButton()
	case nativeCommandShortcuts:
		c.showShortcutMenu(c.shortcutButton)
	case nativeCommandMinimize:
		win.ShowWindow(c.top, win.SW_MINIMIZE)
	case nativeCommandMaximize:
		if win.IsZoomed(c.top) {
			win.ShowWindow(c.top, win.SW_RESTORE)
		} else {
			win.ShowWindow(c.top, win.SW_MAXIMIZE)
		}
		win.InvalidateRect(c.top, nil, false)
	case nativeCommandClose:
		c.hideWindow()
	default:
		return false
	}
	return true
}

func (c *nativeRDPClient) hideWindow() {
	if c.wall != nil {
		c.wall.hideClient(c)
		return
	}
	c.rememberBounds()
	c.cleanupGameMouse()
	c.view.display.Store(windowHidden)
	c.view.focusRequested.Store(false)
	win.ShowWindow(c.top, win.SW_HIDE)
}

func (c *nativeRDPClient) applyMinMaxInfo(info *win.MINMAXINFO) {
	if info == nil || c.wall != nil {
		return
	}
	dpi := int32(win.GetDpiForWindow(c.top))
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	info.PtMinTrackSize.X = px(nativeWindowMinWidth)
	info.PtMinTrackSize.Y = px(nativeWindowMinHeight)
}

func (c *nativeRDPClient) hitTest(value uintptr) uintptr {
	if c.wall != nil {
		return win.HTCLIENT
	}
	point := win.POINT{
		X: int32(int16(value & 0xffff)),
		Y: int32(int16((value >> 16) & 0xffff)),
	}
	if !win.ScreenToClient(c.top, &point) {
		return win.HTCLIENT
	}
	x, y := point.X, point.Y
	var area win.RECT
	if !win.GetClientRect(c.top, &area) {
		return win.HTCLIENT
	}
	dpi := int32(win.GetDpiForWindow(c.top))
	px := func(dip int32) int32 { return (dip*dpi + 48) / 96 }
	border := px(nativeWindowResizeDip)
	left, right := x <= border, x >= area.Right-border
	top, bottom := y <= border, y >= area.Bottom-border
	if !win.IsZoomed(c.top) {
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
	if y < px(nativeWindowTitleDip) {
		return win.HTCAPTION
	}
	return win.HTCLIENT
}

func applyNativeWindowChrome(hwnd win.HWND) {
	darkMode := uint32(1)
	dwmSetWindowAttribute.Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&darkMode)), unsafe.Sizeof(darkMode))
	cornerPreference := uint32(2)
	dwmSetWindowAttribute.Call(uintptr(hwnd), 33, uintptr(unsafe.Pointer(&cornerPreference)), unsafe.Sizeof(cornerPreference))
	borderColor := uint32(nativeColorWindow)
	dwmSetWindowAttribute.Call(uintptr(hwnd), 34, uintptr(unsafe.Pointer(&borderColor)), unsafe.Sizeof(borderColor))
}
