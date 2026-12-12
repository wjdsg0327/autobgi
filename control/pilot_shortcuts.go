package control

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lxn/win"
)

type pilotAction int

const (
	pilotPlayPause pilotAction = iota
	pilotSeekBack
	pilotSeekForward
	pilotSeekForwardLarge
	pilotVisibility
	pilotClickThrough
	pilotOpacityDown
	pilotOpacityUp
	pilotPrevNode
	pilotNextNode
	pilotDoneNode
	pilotSkipNode
	pilotBookmark
)

type pilotModifiers byte

const (
	pilotCtrl pilotModifiers = 1 << iota
	pilotAlt
	pilotShift
	pilotWin
)

type pilotChord struct {
	key  byte
	mods pilotModifiers
}

var pilotActions = [...]struct {
	id, group, label string
	defaultKey       pilotChord
}{
	pilotPlayPause:        {"playPause", "视频", "播放 / 暂停", pilotChord{key: win.VK_OEM_3}},
	pilotSeekBack:         {"seekBack", "视频", "后退 5 秒", pilotChord{key: '5'}},
	pilotSeekForward:      {"seekForward", "视频", "前进 5 秒", pilotChord{key: '6'}},
	pilotSeekForwardLarge: {"seekForwardLarge", "视频", "前进 30 秒", pilotChord{key: '6', mods: pilotShift}},
	pilotVisibility:       {"visibility", "窗口", "隐藏 / 恢复窗口", pilotChord{key: '1'}},
	pilotClickThrough:     {"clickThrough", "窗口", "开关鼠标穿透", pilotChord{key: '0'}},
	pilotOpacityDown:      {"opacityDown", "窗口", "更透明", pilotChord{key: '7'}},
	pilotOpacityUp:        {"opacityUp", "窗口", "更不透明", pilotChord{key: '8'}},
	pilotPrevNode:         {"prev", "路线", "上一节点", pilotChord{key: win.VK_OEM_4}},
	pilotNextNode:         {"next", "路线", "下一节点", pilotChord{key: win.VK_OEM_6}},
	pilotDoneNode:         {"done", "路线", "完成当前节点", pilotChord{key: win.VK_OEM_MINUS}},
	pilotSkipNode:         {"skip", "路线", "跳过当前节点", pilotChord{key: win.VK_OEM_PLUS}},
	pilotBookmark:         {"bookmark", "路线", "保存视频时间书签", pilotChord{key: 'B'}},
}

var pilotKeyNames = func() map[byte]string {
	names := map[byte]string{
		win.VK_SPACE: "Space", win.VK_RETURN: "Enter", win.VK_TAB: "Tab",
		win.VK_BACK: "Backspace", win.VK_DELETE: "Delete", win.VK_INSERT: "Insert",
		win.VK_HOME: "Home", win.VK_END: "End", win.VK_PRIOR: "PageUp", win.VK_NEXT: "PageDown",
		win.VK_LEFT: "Left", win.VK_RIGHT: "Right", win.VK_UP: "Up", win.VK_DOWN: "Down",
		win.VK_MULTIPLY: "NumMultiply", win.VK_DIVIDE: "NumDivide", win.VK_ADD: "NumAdd",
		win.VK_SUBTRACT: "NumSubtract", win.VK_DECIMAL: "NumDecimal",
		win.VK_OEM_3: "`", win.VK_OEM_MINUS: "-", win.VK_OEM_PLUS: "=",
		win.VK_OEM_4: "[", win.VK_OEM_6: "]", win.VK_OEM_5: `\`, win.VK_OEM_1: ";",
		win.VK_OEM_7: "'", win.VK_OEM_COMMA: ",", win.VK_OEM_PERIOD: ".", win.VK_OEM_2: "/",
	}
	for key := byte('A'); key <= 'Z'; key++ {
		names[key] = string(key)
	}
	for index := byte(0); index < 10; index++ {
		digit := strconv.Itoa(int(index))
		names['0'+index] = digit
		names[win.VK_NUMPAD0+index] = "Num" + digit
	}
	for index := byte(0); index < 24; index++ {
		names[win.VK_F1+index] = "F" + strconv.Itoa(int(index)+1)
	}
	return names
}()

func (chord pilotChord) String() string {
	if chord.key == 0 {
		return ""
	}
	var label string
	if chord.mods&pilotCtrl != 0 {
		label += "Ctrl+"
	}
	if chord.mods&pilotAlt != 0 {
		label += "Alt+"
	}
	if chord.mods&pilotShift != 0 {
		label += "Shift+"
	}
	return label + pilotKeyNames[chord.key]
}

func (chord pilotChord) label() string {
	if chord.key == 0 {
		return "未设置"
	}
	return chord.String()
}

func parsePilotChord(text string) (pilotChord, error) {
	var chord pilotChord
	if strings.TrimSpace(text) == "" {
		return chord, nil
	}
	for _, token := range strings.Split(text, "+") {
		token = strings.TrimSpace(token)
		var modifier pilotModifiers
		switch strings.ToLower(token) {
		case "ctrl":
			modifier = pilotCtrl
		case "alt":
			modifier = pilotAlt
		case "shift":
			modifier = pilotShift
		default:
			var key byte
			for candidate, name := range pilotKeyNames {
				if strings.EqualFold(token, name) {
					key = candidate
					break
				}
			}
			if chord.key != 0 || key == 0 {
				return pilotChord{}, fmt.Errorf("无效的快捷键 %q", text)
			}
			chord.key = key
			continue
		}
		if chord.mods&modifier != 0 {
			return pilotChord{}, fmt.Errorf("快捷键 %q 含重复修饰键", text)
		}
		chord.mods |= modifier
	}
	if chord.key == 0 {
		return pilotChord{}, fmt.Errorf("快捷键 %q 缺少主键", text)
	}
	return chord, nil
}

type pilotBindings [len(pilotActions)]pilotChord

func defaultPilotBindings() (bindings pilotBindings) {
	for action, definition := range pilotActions {
		bindings[action] = definition.defaultKey
	}
	return bindings
}

func (bindings pilotBindings) validate() error {
	used := make(map[pilotChord]int)
	for action, chord := range bindings {
		if chord.key == 0 {
			continue
		}
		if previous, exists := used[chord]; exists {
			return fmt.Errorf("“%s”和“%s”都使用了 %s", pilotActions[previous].label, pilotActions[action].label, chord)
		}
		used[chord] = action
	}
	return nil
}

func loadPilotBindings() pilotBindings {
	pilotStateFileMutex.Lock()
	raw := readPilotStateLocked().Shortcuts
	pilotStateFileMutex.Unlock()
	bindings := defaultPilotBindings()
	if len(raw) == 0 {
		return bindings
	}
	var overrides map[string]string
	if err := json.Unmarshal(raw, &overrides); err != nil {
		log.Printf("读取领航快捷键失败，使用默认键位: %v", err)
		return bindings
	}
	for action, definition := range pilotActions {
		if text, exists := overrides[definition.id]; exists {
			chord, err := parsePilotChord(text)
			if err != nil {
				log.Printf("读取领航快捷键“%s”失败，使用默认键位: %v", definition.label, err)
				return defaultPilotBindings()
			}
			bindings[action] = chord
		}
	}
	if err := bindings.validate(); err != nil {
		log.Printf("领航快捷键冲突，使用默认键位: %v", err)
		return defaultPilotBindings()
	}
	return bindings
}

func savePilotBindings(bindings pilotBindings) error {
	if err := bindings.validate(); err != nil {
		return err
	}
	overrides := make(map[string]string)
	for action, chord := range bindings {
		definition := pilotActions[action]
		if chord != definition.defaultKey {
			overrides[definition.id] = chord.String()
		}
	}
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state, err := readPilotStateFileLocked()
	if err != nil {
		return err
	}
	state.Shortcuts = nil
	if len(overrides) != 0 {
		data, err := json.Marshal(overrides)
		if err != nil {
			return err
		}
		state.Shortcuts = data
	}
	return writePilotStateLocked(state)
}

func (bindings pilotBindings) helpText() string {
	var text strings.Builder
	var group string
	for action, definition := range pilotActions {
		if group != definition.group {
			group = definition.group
			fmt.Fprintf(&text, "%s\r\n", group)
		}
		fmt.Fprintf(&text, "    %s    %s\r\n", bindings[action].label(), definition.label)
	}
	text.WriteString("\r\n穿透开启后，鼠标移入窗口时透明度降至 25/255。\r\n")
	text.WriteString(bindings.clickThroughHint())
	return text.String()
}

func (bindings *pilotBindings) clickThroughHint() string {
	const tray = "点击托盘菜单中的“领航”可恢复窗口并关闭穿透。"
	if bindings == nil || bindings[pilotClickThrough].key == 0 {
		return tray
	}
	return fmt.Sprintf("按 %s 可关闭穿透。\r\n%s", bindings[pilotClickThrough], tray)
}

func pilotHeldModifiers(isDown func(uintptr) bool) pilotModifiers {
	var modifiers pilotModifiers
	if isDown(win.VK_CONTROL) {
		modifiers |= pilotCtrl
	}
	if isDown(win.VK_MENU) {
		modifiers |= pilotAlt
	}
	if isDown(win.VK_SHIFT) {
		modifiers |= pilotShift
	}
	if isDown(win.VK_LWIN) || isDown(win.VK_RWIN) {
		modifiers |= pilotWin
	}
	return modifiers
}

type pilotShortcutProfile struct {
	bindings      pilotBindings
	keys          []byte
	actions       map[pilotChord]pilotAction
	initiallyHeld [256]bool
}

func (bindings pilotBindings) profile(isDown func(uintptr) bool) *pilotShortcutProfile {
	profile := &pilotShortcutProfile{bindings: bindings, actions: make(map[pilotChord]pilotAction)}
	var seen [256]bool
	for action, chord := range bindings {
		if chord.key == 0 {
			continue
		}
		profile.actions[chord] = pilotAction(action)
		if !seen[chord.key] {
			seen[chord.key] = true
			profile.keys = append(profile.keys, chord.key)
			profile.initiallyHeld[chord.key] = isDown(uintptr(chord.key))
		}
	}
	return profile
}

type pilotKeyPoller struct {
	profile *pilotShortcutProfile
	held    [256]bool
}

func (poller *pilotKeyPoller) poll(profile *pilotShortcutProfile, isDown func(uintptr) bool, trigger func(pilotAction)) {
	if profile == nil {
		return
	}
	if poller.profile != profile {
		poller.profile = profile
		poller.held = profile.initiallyHeld
	}
	var modifiers pilotModifiers
	haveModifiers := false
	for _, key := range profile.keys {
		down := isDown(uintptr(key))
		pressed := down && !poller.held[key]
		poller.held[key] = down
		if !pressed {
			continue
		}
		if !haveModifiers {
			modifiers = pilotHeldModifiers(isDown)
			haveModifiers = true
		}
		if action, exists := profile.actions[pilotChord{key: key, mods: modifiers}]; exists {
			trigger(action)
		}
	}
}

type pilotKeyboard struct {
	active       atomic.Pointer[pilotShortcutProfile]
	window       pilotVisibilityController
	opacity      int
	clickThrough bool
	mediaReady   <-chan struct{}
	media        *pilotMediaActionQueue
	route        *pilotRouteActionQueue
}

func (keyboard *pilotKeyboard) trigger(action pilotAction) {
	switch action {
	case pilotPlayPause, pilotSeekBack, pilotSeekForward, pilotSeekForwardLarge:
		if keyboard.mediaReady == nil {
			keyboard.media.push(action)
		}
	case pilotPrevNode, pilotNextNode, pilotDoneNode, pilotSkipNode, pilotBookmark:
		keyboard.route.push(pilotActions[action].id)
	case pilotVisibility:
		keyboard.window.toggle()
	case pilotClickThrough:
		keyboard.clickThrough = !keyboard.clickThrough
		setPilotWindowClickThrough(keyboard.window.hwnd, keyboard.clickThrough)
		if keyboard.clickThrough {
			if profile := keyboard.active.Load(); profile != nil {
				log.Printf("领航窗口鼠标穿透已开启。%s", profile.bindings.clickThroughHint())
			}
		} else {
			log.Print("领航窗口鼠标穿透已关闭")
		}
	case pilotOpacityDown, pilotOpacityUp:
		step := pilotOpacityStep
		if action == pilotOpacityDown {
			step = -step
		}
		keyboard.opacity = adjustPilotOpacity(keyboard.opacity, step)
		savePilotOpacity(keyboard.opacity)
		log.Printf("领航窗口透明度: %d/255", keyboard.opacity)
	}
}

func (keyboard *pilotKeyboard) listen(ctx context.Context, restore <-chan struct{}) {
	log.Print("领航快捷键监听启动，可在窗口标题栏菜单中查看或修改按键")
	defer log.Print("领航快捷键监听停止")
	var poller pilotKeyPoller
	ticker := time.NewTicker(keyboardPollInterval)
	defer ticker.Stop()
	hwnd := keyboard.window.hwnd
	appliedOpacity := keyboard.opacity
	for {
		select {
		case <-ctx.Done():
			return
		case <-keyboard.mediaReady:
			keyboard.mediaReady = nil
		case <-restore:
			keyboard.clickThrough = false
			setPilotWindowClickThrough(hwnd, false)
			keyboard.window.recover()
		case <-ticker.C:
			profile := keyboard.active.Load()
			poller.poll(profile, isKeyDown, func(action pilotAction) {
				if keyboard.active.Load() == profile {
					keyboard.trigger(action)
				}
			})
		}
		cursorOver := keyboard.clickThrough && isCursorOverPilotWindow(hwnd)
		opacity := pilotEffectiveOpacity(keyboard.opacity, keyboard.clickThrough, cursorOver)
		if opacity != appliedOpacity {
			setPilotWindowOpacity(hwnd, opacity)
			appliedOpacity = opacity
		}
	}
}
