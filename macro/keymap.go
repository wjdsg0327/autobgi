package macro

import (
	"fmt"
	"strconv"
	"strings"

	hook "github.com/robotn/gohook"
)

var keycodeToName = buildKeycodeToName()
var mouseButtonNames = map[uint16]string{
	hook.MouseMap["left"]:   "left",
	hook.MouseMap["right"]:  "right",
	hook.MouseMap["center"]: "center",
}

// buildKeycodeToName 构建 keycode 到键名的反查表。
func buildKeycodeToName() map[uint16]string {
	result := make(map[uint16]string, len(hook.Keycode))
	for name, code := range hook.Keycode {
		if _, exists := result[code]; !exists {
			result[code] = name
		}
	}
	return result
}

// hookKeyName 尽量把 gohook 的 keycode/rawcode/keychar 转成稳定键名。
func hookKeyName(keycode uint16, rawcode uint16, keychar rune) string {
	if keychar != 0 && keychar != hook.CharUndefined {
		ch := strings.ToLower(string(keychar))
		if len([]rune(ch)) == 1 {
			return ch
		}
	}
	if name, ok := keycodeToName[keycode]; ok && name != "" {
		return name
	}
	if raw := hook.RawcodetoKeychar(rawcode); raw != "" {
		return strings.ToLower(raw)
	}
	if keycode > 0 {
		return fmt.Sprintf("keycode:%d", keycode)
	}
	if rawcode > 0 {
		return fmt.Sprintf("rawcode:%d", rawcode)
	}
	return ""
}

// hookMouseButtonName 将 gohook 鼠标按钮值转成 robotgo 使用的按钮名。
func hookMouseButtonName(button uint16) string {
	if name, ok := mouseButtonNames[button]; ok {
		return name
	}
	return ""
}

// normalizeMouseButton 规范化鼠标按钮名称。
func normalizeMouseButton(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "", "left", "right", "center", "middle":
		if value == "middle" {
			return "center"
		}
		return value
	default:
		return ""
	}
}

// robotKeyName 将宏事件里的键名/keycode/rawcode 转成 robotgo 可识别的键名。
func robotKeyName(event Event) string {
	key := strings.TrimSpace(strings.ToLower(event.Key))
	if strings.HasPrefix(key, "keycode:") {
		if code, err := strconv.ParseUint(strings.TrimPrefix(key, "keycode:"), 10, 16); err == nil {
			if name, ok := keycodeToName[uint16(code)]; ok {
				return name
			}
		}
	}
	if strings.HasPrefix(key, "rawcode:") {
		if code, err := strconv.ParseUint(strings.TrimPrefix(key, "rawcode:"), 10, 16); err == nil {
			raw := hook.RawcodetoKeychar(uint16(code))
			if raw != "" {
				return strings.ToLower(raw)
			}
		}
	}
	if key != "" {
		return mapRobotKeyAlias(key)
	}
	if event.Keycode > 0 {
		if name, ok := keycodeToName[event.Keycode]; ok {
			return mapRobotKeyAlias(name)
		}
	}
	if event.Rawcode > 0 {
		if raw := hook.RawcodetoKeychar(event.Rawcode); raw != "" {
			return mapRobotKeyAlias(raw)
		}
	}
	return ""
}

// mapRobotKeyAlias 统一 gohook 和 robotgo 的常见键名差异。
func mapRobotKeyAlias(key string) string {
	key = strings.TrimSpace(strings.ToLower(key))
	switch key {
	case "escape":
		return "esc"
	case "return":
		return "enter"
	case "control":
		return "ctrl"
	case "del":
		return "delete"
	case "num0":
		return "numpad_0"
	case "num1":
		return "numpad_1"
	case "num2":
		return "numpad_2"
	case "num3":
		return "numpad_3"
	case "num4":
		return "numpad_4"
	case "num5":
		return "numpad_5"
	case "num6":
		return "numpad_6"
	case "num7":
		return "numpad_7"
	case "num8":
		return "numpad_8"
	case "num9":
		return "numpad_9"
	case "num_minus":
		return "-"
	case "num_plus":
		return "+"
	case "num_asterisk":
		return "*"
	case "num_slash":
		return "/"
	case "num_enter":
		return "enter"
	default:
		return key
	}
}

// normalizePressedKey 规范化组合键状态里的键名。
func normalizePressedKey(key string) string {
	return mapRobotKeyAlias(key)
}

// parseHotkey 将 ctrl+alt+f12 这类字符串解析成按键集合。
func parseHotkey(value string) map[string]bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		value = DefaultStopHotkey
	}
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == '+' || r == ',' || r == ' '
	})
	result := make(map[string]bool, len(parts))
	for _, part := range parts {
		key := mapRobotKeyAlias(strings.TrimSpace(part))
		if key != "" {
			result[key] = true
		}
	}
	return result
}

// pressedMatches 判断当前按下的键是否覆盖目标热键集合。
func pressedMatches(pressed map[string]bool, hotkey map[string]bool) bool {
	if len(hotkey) == 0 {
		return false
	}
	for key := range hotkey {
		if !pressed[key] {
			return false
		}
	}
	return true
}
