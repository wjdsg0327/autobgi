package control

import (
	"log"
	"runtime/cgo"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	pilotKeyButton   = 100
	pilotClearButton = 200
	pilotResetButton = 300
	pilotStatusLabel = 301
	pilotDialogTitle = "领航快捷键设置"
)

var (
	pilotCommonControls = windows.NewLazySystemDLL("comctl32.dll")
	pilotSetSubclass    = pilotCommonControls.NewProc("SetWindowSubclass")
	pilotRemoveSubclass = pilotCommonControls.NewProc("RemoveWindowSubclass")
	pilotDefSubclass    = pilotCommonControls.NewProc("DefSubclassProc")
	pilotDialogBox      = user32.NewProc("DialogBoxIndirectParamW")
	pilotMenuCallback   = syscall.NewCallback(pilotMenuProc)
	pilotDialogCallback = syscall.NewCallback(pilotDialogProc)
	pilotButtonCallback = syscall.NewCallback(pilotKeyButtonProc)
)

type pilotSystemMenu struct {
	active       *atomic.Pointer[pilotShortcutProfile]
	editor       *pilotShortcutDialog
	pendingClose bool
}

func installPilotSystemMenu(hwnd win.HWND, active *atomic.Pointer[pilotShortcutProfile]) func() {
	handle := cgo.NewHandle(&pilotSystemMenu{active: active})
	menu := win.GetSystemMenu(hwnd, false)
	if menu == 0 {
		log.Print("获取领航系统菜单失败")
		handle.Delete()
		return func() {}
	}
	ok, _, err := pilotSetSubclass.Call(uintptr(hwnd), pilotMenuCallback, 1, uintptr(handle))
	if ok == 0 {
		log.Printf("挂接领航系统菜单失败: %v", err)
		handle.Delete()
		return func() {}
	}
	remove := func() {
		pilotRemoveSubclass.Call(uintptr(hwnd), pilotMenuCallback, 1)
		handle.Delete()
	}
	for index, item := range []struct {
		id    uint32
		label string
	}{{pilotSettingsMenuCommandID, "快捷键设置(&K)…"}, {pilotHelpMenuCommandID, "快捷键说明(&H)"}, {}} {
		info := win.MENUITEMINFO{FMask: win.MIIM_FTYPE, FType: win.MFT_SEPARATOR}
		info.CbSize = uint32(unsafe.Sizeof(info))
		if item.id != 0 {
			info.FMask |= win.MIIM_ID | win.MIIM_STRING
			info.FType, info.WID = win.MFT_STRING, item.id
			info.DwTypeData = windows.StringToUTF16Ptr(item.label)
		}
		if !win.InsertMenuItem(menu, uint32(index), true, &info) {
			for range index {
				win.RemoveMenu(menu, 0, win.MF_BYPOSITION)
			}
			log.Print("添加领航快捷键菜单失败")
			break
		}
	}
	win.DrawMenuBar(hwnd)
	return remove
}

func pilotMenuProc(hwnd win.HWND, message uint32, wParam, lParam, subclass, ref uintptr) uintptr {
	menu := cgo.Handle(ref).Value().(*pilotSystemMenu)
	switch message {
	case win.WM_SYSCOMMAND:
		command := wParam & pilotSystemCommandMask
		if command == pilotSettingsMenuCommandID || command == pilotHelpMenuCommandID {
			menu.show(hwnd, command)
			return 0
		}
	case win.WM_CLOSE:
		if menu.editor != nil && menu.editor.hwnd != 0 {
			menu.pendingClose = true
			menu.editor.close(win.IDCANCEL)
			return 0
		}
	case win.WM_NCHITTEST:
		if win.GetWindowLongPtr(hwnd, win.GWL_EXSTYLE)&win.WS_EX_TRANSPARENT != 0 {
			return ^uintptr(0)
		}
	}
	result, _, _ := pilotDefSubclass.Call(uintptr(hwnd), uintptr(message), wParam, lParam)
	return result
}

func (menu *pilotSystemMenu) show(owner win.HWND, command uintptr) {
	current := menu.active.Swap(nil)
	if current == nil {
		return
	}
	if command == pilotHelpMenuCommandID {
		win.MessageBox(owner, windows.StringToUTF16Ptr(current.bindings.helpText()), windows.StringToUTF16Ptr(pilotHelpDialogTitle), win.MB_OK|win.MB_ICONINFORMATION)
		menu.active.Store(current.bindings.profile(isKeyDown))
		return
	}
	editor := &pilotShortcutDialog{draft: current.bindings, resume: current}
	menu.editor = editor
	handle := cgo.NewHandle(editor)
	template := pilotSettingsTemplate(editor.draft)
	result, _, err := pilotDialogBox.Call(uintptr(win.GetModuleHandle(nil)), uintptr(unsafe.Pointer(&template[0])), uintptr(owner), pilotDialogCallback, uintptr(handle))
	handle.Delete()
	menu.editor = nil
	if int(result) == -1 {
		log.Printf("打开领航快捷键设置失败: %v", err)
		win.MessageBox(owner, windows.StringToUTF16Ptr("无法打开快捷键设置。"), windows.StringToUTF16Ptr(pilotDialogTitle), win.MB_OK|win.MB_ICONERROR)
	}
	if editor.resume == current {
		editor.resume = current.bindings.profile(isKeyDown)
	}
	menu.active.Store(editor.resume)
	if menu.pendingClose {
		menu.pendingClose = false
		win.PostMessage(owner, win.WM_CLOSE, 0, 0)
	}
}

type pilotDialogTemplate []uint16

func (data *pilotDialogTemplate) add(class, id uint16, style uint32, x, y, width, height uint16, text string) {
	if len(*data)%2 != 0 {
		*data = append(*data, 0)
	}
	style |= win.WS_CHILD | win.WS_VISIBLE
	*data = append(*data, uint16(style), uint16(style>>16), 0, 0, x, y, width, height, id, 0xffff, class)
	*data = append(*data, windows.StringToUTF16(text)...)
	*data = append(*data, 0)
	(*data)[4]++
}

func pilotSettingsTemplate(bindings pilotBindings) pilotDialogTemplate {
	const button, label = 0x80, 0x82
	style := uint32(win.WS_POPUP | win.WS_CAPTION | win.WS_SYSMENU | win.DS_SETFONT | win.DS_CENTER | win.DS_MODALFRAME)
	data := pilotDialogTemplate{uint16(style), uint16(style >> 16), 0, 0, 0, 0, 0, 283, 0, 0, 0}
	data = append(data, windows.StringToUTF16(pilotDialogTitle)...)
	data = append(data, 9)
	data = append(data, windows.StringToUTF16("Microsoft YaHei UI")...)
	data.add(label, 0xffff, 0, 9, 7, 265, 13, "点击按键后直接录入，可搭配 Ctrl、Alt、Shift。")
	y := uint16(21)
	var group string
	for action, definition := range pilotActions {
		if group != definition.group {
			y += 4
			group = definition.group
			data.add(label, 0xffff, win.SS_CENTERIMAGE, 9, y, 28, 15, group)
		}
		data.add(label, 0xffff, win.SS_CENTERIMAGE, 40, y, 84, 15, definition.label)
		data.add(button, pilotKeyButton+uint16(action), win.WS_TABSTOP, 125, y, 105, 15, bindings[action].label())
		data.add(button, pilotClearButton+uint16(action), win.WS_TABSTOP, 235, y, 39, 15, "清除")
		y += 17
	}
	data.add(label, pilotStatusLabel, 0, 9, y+3, 265, 19, "")
	y += 24
	data.add(button, pilotResetButton, win.WS_TABSTOP, 9, y, 77, 17, "恢复全部默认")
	data.add(button, win.IDOK, win.WS_TABSTOP|win.BS_DEFPUSHBUTTON, 174, y, 48, 17, "保存")
	data.add(button, win.IDCANCEL, win.WS_TABSTOP, 226, y, 48, 17, "取消")
	data[8] = y + 24
	return data
}

type pilotShortcutDialog struct {
	hwnd      win.HWND
	draft     pilotBindings
	resume    *pilotShortcutProfile
	recording int
	heldKey   uintptr
}

func (editor *pilotShortcutDialog) close(result int) {
	bindings := editor.resume.bindings
	if result == win.IDOK {
		bindings = editor.draft
	}
	editor.resume = bindings.profile(isKeyDown)
	win.EndDialog(editor.hwnd, result)
}

func (editor *pilotShortcutDialog) setText(id int, text string) {
	win.SendMessage(win.GetDlgItem(editor.hwnd, int32(id)), win.WM_SETTEXT, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))))
}

func (editor *pilotShortcutDialog) refresh() {
	for action, chord := range editor.draft {
		label := chord.label()
		if pilotKeyButton+action == editor.recording && editor.heldKey == 0 {
			label = "请按新键…"
		}
		editor.setText(pilotKeyButton+action, label)
	}
	err := editor.draft.validate()
	status := ""
	if err != nil {
		status = err.Error()
	} else if editor.recording != 0 {
		status = "按 Esc 取消本次录入。"
	}
	editor.setText(pilotStatusLabel, status)
	win.EnableWindow(win.GetDlgItem(editor.hwnd, win.IDOK), err == nil)
}

func pilotDialogProc(hwnd win.HWND, message uint32, wParam, lParam uintptr) uintptr {
	if message == win.WM_INITDIALOG {
		editor := cgo.Handle(lParam).Value().(*pilotShortcutDialog)
		editor.hwnd = hwnd
		win.SetWindowLongPtr(hwnd, win.GWLP_USERDATA, lParam)
		for action := range pilotActions {
			id := pilotKeyButton + action
			button := win.GetDlgItem(hwnd, int32(id))
			if ok, _, err := pilotSetSubclass.Call(uintptr(button), pilotButtonCallback, uintptr(id), lParam); ok == 0 {
				log.Printf("初始化领航按键录入失败: %v", err)
				win.EndDialog(hwnd, -1)
				return 1
			}
		}
		return 1
	}
	ref := win.GetWindowLongPtr(hwnd, win.GWLP_USERDATA)
	if ref == 0 {
		return 0
	}
	editor := cgo.Handle(ref).Value().(*pilotShortcutDialog)
	switch message {
	case win.WM_CLOSE:
		editor.close(win.IDCANCEL)
	case win.WM_COMMAND:
		if wParam>>16 != win.BN_CLICKED {
			return 0
		}
		id := int(wParam & 0xffff)
		switch {
		case id >= pilotKeyButton && id < pilotKeyButton+len(pilotActions):
			editor.recording, editor.heldKey = id, 0
			win.SetFocus(win.GetDlgItem(hwnd, int32(id)))
		case id >= pilotClearButton && id < pilotClearButton+len(pilotActions):
			editor.draft[id-pilotClearButton] = pilotChord{}
		case id == pilotResetButton:
			editor.draft = defaultPilotBindings()
		case id == win.IDOK:
			if err := savePilotBindings(editor.draft); err != nil {
				editor.setText(pilotStatusLabel, "保存失败："+err.Error())
				return 1
			}
			editor.close(win.IDOK)
			return 1
		case id == win.IDCANCEL:
			editor.close(win.IDCANCEL)
			return 1
		default:
			return 0
		}
		editor.refresh()
	default:
		return 0
	}
	return 1
}

func pilotKeyButtonProc(hwnd win.HWND, message uint32, key, lParam, id, ref uintptr) uintptr {
	editor := cgo.Handle(ref).Value().(*pilotShortcutDialog)
	if editor.recording == int(id) {
		switch message {
		case win.WM_GETDLGCODE:
			return win.DLGC_WANTALLKEYS
		case win.WM_KEYDOWN, win.WM_SYSKEYDOWN:
			if editor.heldKey != 0 || lParam&(1<<30) != 0 {
				return 0
			}
			if key != win.VK_ESCAPE {
				if key > 255 || pilotKeyNames[byte(key)] == "" {
					return 0
				}
				modifiers := pilotHeldModifiers(func(key uintptr) bool { return win.GetKeyState(int32(key)) < 0 })
				if modifiers&pilotWin != 0 {
					editor.setText(pilotStatusLabel, "请选择 Ctrl、Alt 或 Shift 作为修饰键。")
					return 0
				}
				editor.draft[int(id)-pilotKeyButton] = pilotChord{key: byte(key), mods: modifiers}
			}
			editor.heldKey = key
			editor.refresh()
			return 0
		case win.WM_KEYUP, win.WM_SYSKEYUP:
			if key == editor.heldKey {
				editor.recording, editor.heldKey = 0, 0
				editor.refresh()
			}
			return 0
		case win.WM_CHAR, win.WM_SYSCHAR:
			return 0
		case win.WM_KILLFOCUS:
			editor.recording, editor.heldKey = 0, 0
			editor.refresh()
		}
	}
	result, _, _ := pilotDefSubclass.Call(uintptr(hwnd), uintptr(message), key, lParam)
	return result
}
