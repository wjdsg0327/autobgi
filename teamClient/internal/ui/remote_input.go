package ui

import (
	"math"

	"auto-bgi/teamProto"
	native "github.com/egoist/mygo/ui"
)

// mouseMode 默认为智能模式，强制模式用于不报告光标状态的旧游戏。
type mouseMode uint8

const (
	mouseModeSmart mouseMode = iota
	mouseModeAbsolute
	mouseModeRelative
)

// relativeMode 对旧协议采用绝对定位，只有明确隐藏光标时才自动锁定。
func relativeMode(mode mouseMode, visible *bool) bool {
	return mode == mouseModeRelative || mode == mouseModeSmart && visible != nil && !*visible
}

// remoteViewport 使用与画面相同的矩形计算坐标；原画模式保留居中与滚动偏移。
type remoteViewport struct {
	Width, Height, VideoWidth, VideoHeight float32
	ScrollX, ScrollY                       float32
	PixelScale                             float32
	Native                                 bool
}

// point 严格排除黑边；边界内最后一个像素映射到协议的 65535 端点。
func (v remoteViewport) point(x, y float32) (int, int, bool) {
	if v.Width <= 0 || v.Height <= 0 || v.VideoWidth <= 0 || v.VideoHeight <= 0 {
		return 0, 0, false
	}
	scale := min(v.Width/v.VideoWidth, v.Height/v.VideoHeight)
	if v.Native {
		scale = 1 / max(1, v.PixelScale)
	}
	w, h := v.VideoWidth*scale, v.VideoHeight*scale
	ox, oy := (v.Width-w)/2, (v.Height-h)/2
	if v.Native {
		ox, oy = max(0, ox)-v.ScrollX, max(0, oy)-v.ScrollY
	}
	if x < max(0, ox) || y < max(0, oy) || x >= min(v.Width, ox+w) || y >= min(v.Height, oy+h) {
		return 0, 0, false
	}
	px, py := (x-ox)/scale, (y-oy)/scale
	return int(math.Round(float64(min(1, px/max(1, v.VideoWidth-1)) * 65535))),
		int(math.Round(float64(min(1, py/max(1, v.VideoHeight-1)) * 65535))), true
}

// remoteKey 描述 Windows 的虚拟键与硬件扫描码，左右修饰键和扩展键保持独立。
type remoteKey struct {
	vk, scan int
	ext      bool
}

// remoteCodes 根据 USB HID 物理位置映射，避免非英文键盘布局改变游戏操作。
var remoteCodes = map[native.KeyCode]remoteKey{
	native.CodeKeyA: {0x41, 0x1e, false}, native.CodeKeyB: {0x42, 0x30, false}, native.CodeKeyC: {0x43, 0x2e, false},
	native.CodeKeyD: {0x44, 0x20, false}, native.CodeKeyE: {0x45, 0x12, false}, native.CodeKeyF: {0x46, 0x21, false},
	native.CodeKeyG: {0x47, 0x22, false}, native.CodeKeyH: {0x48, 0x23, false}, native.CodeKeyI: {0x49, 0x17, false},
	native.CodeKeyJ: {0x4a, 0x24, false}, native.CodeKeyK: {0x4b, 0x25, false}, native.CodeKeyL: {0x4c, 0x26, false},
	native.CodeKeyM: {0x4d, 0x32, false}, native.CodeKeyN: {0x4e, 0x31, false}, native.CodeKeyO: {0x4f, 0x18, false},
	native.CodeKeyP: {0x50, 0x19, false}, native.CodeKeyQ: {0x51, 0x10, false}, native.CodeKeyR: {0x52, 0x13, false},
	native.CodeKeyS: {0x53, 0x1f, false}, native.CodeKeyT: {0x54, 0x14, false}, native.CodeKeyU: {0x55, 0x16, false},
	native.CodeKeyV: {0x56, 0x2f, false}, native.CodeKeyW: {0x57, 0x11, false}, native.CodeKeyX: {0x58, 0x2d, false},
	native.CodeKeyY: {0x59, 0x15, false}, native.CodeKeyZ: {0x5a, 0x2c, false},
	native.CodeDigit1: {0x31, 2, false}, native.CodeDigit2: {0x32, 3, false}, native.CodeDigit3: {0x33, 4, false},
	native.CodeDigit4: {0x34, 5, false}, native.CodeDigit5: {0x35, 6, false}, native.CodeDigit6: {0x36, 7, false},
	native.CodeDigit7: {0x37, 8, false}, native.CodeDigit8: {0x38, 9, false}, native.CodeDigit9: {0x39, 10, false}, native.CodeDigit0: {0x30, 11, false},
	native.CodeEnter: {0x0d, 0x1c, false}, native.CodeEscape: {0x1b, 1, false}, native.CodeBackspace: {8, 0x0e, false},
	native.CodeTab: {9, 0x0f, false}, native.CodeSpace: {0x20, 0x39, false}, native.CodeMinus: {0xbd, 0x0c, false},
	native.CodeEqual: {0xbb, 0x0d, false}, native.CodeBracketLeft: {0xdb, 0x1a, false}, native.CodeBracketRight: {0xdd, 0x1b, false},
	native.CodeBackslash: {0xdc, 0x2b, false}, native.CodeSemicolon: {0xba, 0x27, false}, native.CodeQuote: {0xde, 0x28, false},
	native.CodeBackquote: {0xc0, 0x29, false}, native.CodeComma: {0xbc, 0x33, false}, native.CodePeriod: {0xbe, 0x34, false},
	native.CodeSlash: {0xbf, 0x35, false}, native.CodeCapsLock: {0x14, 0x3a, false},
	native.CodeF1: {0x70, 0x3b, false}, native.CodeF2: {0x71, 0x3c, false}, native.CodeF3: {0x72, 0x3d, false},
	native.CodeF4: {0x73, 0x3e, false}, native.CodeF5: {0x74, 0x3f, false}, native.CodeF6: {0x75, 0x40, false},
	native.CodeF7: {0x76, 0x41, false}, native.CodeF8: {0x77, 0x42, false}, native.CodeF9: {0x78, 0x43, false},
	native.CodeF10: {0x79, 0x44, false}, native.CodeF11: {0x7a, 0x57, false}, native.CodeF12: {0x7b, 0x58, false},
	native.CodePrintScreen: {0x2c, 0x37, true}, native.CodeScrollLock: {0x91, 0x46, false}, native.CodePause: {0x13, 0, false},
	native.CodeInsert: {0x2d, 0x52, true}, native.CodeHome: {0x24, 0x47, true}, native.CodePageUp: {0x21, 0x49, true},
	native.CodeDelete: {0x2e, 0x53, true}, native.CodeEnd: {0x23, 0x4f, true}, native.CodePageDown: {0x22, 0x51, true},
	native.CodeArrowRight: {0x27, 0x4d, true}, native.CodeArrowLeft: {0x25, 0x4b, true}, native.CodeArrowDown: {0x28, 0x50, true}, native.CodeArrowUp: {0x26, 0x48, true},
	native.CodeNumLock: {0x90, 0x45, true}, native.CodeNumpadDivide: {0x6f, 0x35, true}, native.CodeNumpadMultiply: {0x6a, 0x37, false},
	native.CodeNumpadSubtract: {0x6d, 0x4a, false}, native.CodeNumpadAdd: {0x6b, 0x4e, false}, native.CodeNumpadEnter: {0x0d, 0x1c, true},
	native.CodeNumpad0: {0x60, 0x52, false}, native.CodeNumpad1: {0x61, 0x4f, false}, native.CodeNumpad2: {0x62, 0x50, false},
	native.CodeNumpad3: {0x63, 0x51, false}, native.CodeNumpad4: {0x64, 0x4b, false}, native.CodeNumpad5: {0x65, 0x4c, false},
	native.CodeNumpad6: {0x66, 0x4d, false}, native.CodeNumpad7: {0x67, 0x47, false}, native.CodeNumpad8: {0x68, 0x48, false},
	native.CodeNumpad9: {0x69, 0x49, false}, native.CodeNumpadDecimal: {0x6e, 0x53, false}, native.CodeIntlBackslash: {0xe2, 0x56, false},
	native.CodeContextMenu: {0x5d, 0x5d, true}, native.CodeControlLeft: {0xa2, 0x1d, false}, native.CodeControlRight: {0xa3, 0x1d, true},
	native.CodeShiftLeft: {0xa0, 0x2a, false}, native.CodeShiftRight: {0xa1, 0x36, false}, native.CodeAltLeft: {0xa4, 0x38, false},
	native.CodeAltRight: {0xa5, 0x38, true}, native.CodeSuperLeft: {0x5b, 0x5b, true}, native.CodeSuperRight: {0x5c, 0x5c, true},
	native.CodeAudioVolumeMute: {0xad, 0x20, true}, native.CodeAudioVolumeUp: {0xaf, 0x30, true}, native.CodeAudioVolumeDown: {0xae, 0x2e, true},
}

// remoteFallbackCodes 仅在平台未提供物理 Code 时使用，优先 Physical 再使用布局名称。
var remoteFallbackCodes = map[native.Key]native.KeyCode{
	native.KeyEnter: native.CodeEnter, native.KeyEscape: native.CodeEscape, native.KeyBackspace: native.CodeBackspace,
	native.KeyTab: native.CodeTab, native.KeySpace: native.CodeSpace, native.KeyDelete: native.CodeDelete, native.KeyInsert: native.CodeInsert,
	native.KeyHome: native.CodeHome, native.KeyEnd: native.CodeEnd, native.KeyPageUp: native.CodePageUp, native.KeyPageDown: native.CodePageDown,
	native.KeyLeft: native.CodeArrowLeft, native.KeyRight: native.CodeArrowRight, native.KeyUp: native.CodeArrowUp, native.KeyDown: native.CodeArrowDown,
	native.KeyMinus: native.CodeMinus, native.KeyEqual: native.CodeEqual, native.KeyComma: native.CodeComma, native.KeyPeriod: native.CodePeriod,
	native.KeySlash: native.CodeSlash, native.KeySemicolon: native.CodeSemicolon, native.KeyQuote: native.CodeQuote,
	native.KeyBracketLeft: native.CodeBracketLeft, native.KeyBracketRight: native.CodeBracketRight, native.KeyBackslash: native.CodeBackslash,
	native.KeyBackquote: native.CodeBackquote, native.KeyContextMenu: native.CodeContextMenu,
}

// keyboardEvent 保留重复 keydown；由远端系统处理重复，而不是丢弃 Repeat 标记对应的事件。
func keyboardEvent(key native.KeyEvent, pressed bool) (teamProto.InputEvent, bool) {
	code := key.Code
	if code == native.CodeUnknown {
		name := key.Physical
		if name == native.KeyUnknown {
			name = key.Key
		}
		switch {
		case name >= native.KeyA && name <= native.KeyZ:
			code = native.CodeKeyA + native.KeyCode(name-native.KeyA)
		case name >= native.Key1 && name <= native.Key9:
			code = native.CodeDigit1 + native.KeyCode(name-native.Key1)
		case name == native.Key0:
			code = native.CodeDigit0
		case name >= native.KeyF1 && name <= native.KeyF12:
			code = native.CodeF1 + native.KeyCode(name-native.KeyF1)
		default:
			code = remoteFallbackCodes[name]
		}
	}
	value, ok := remoteCodes[code]
	if !ok && code >= native.CodeF13 && code <= native.CodeF24 {
		value, ok = remoteKey{vk: 0x7c + int(code-native.CodeF13)}, true
	}
	return teamProto.InputEvent{Type: teamProto.InputKeyboard, VK: value.vk, ScanCode: value.scan, Extended: value.ext, Pressed: pressed}, ok
}

// remoteButton 将原生按钮序号限制为协议支持的五种按钮。
func remoteButton(button int) (teamProto.MouseButton, bool) {
	buttons := [...]teamProto.MouseButton{teamProto.MouseButtonLeft, teamProto.MouseButtonRight, teamProto.MouseButtonMiddle, teamProto.MouseButtonX1, teamProto.MouseButtonX2}
	if button < 0 || button >= len(buttons) {
		return "", false
	}
	return buttons[button], true
}
