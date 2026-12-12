//go:build !windows

package macro

import "errors"

func newStartHotkey(startHotkeySpec, func()) (func(), error) {
 return nil, errors.New("全局开始录制热键仅支持 Windows")
}
