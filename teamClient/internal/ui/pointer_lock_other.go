//go:build !windows

package ui

import native "github.com/egoist/mygo/ui"

// newPlatformPointerAPI 在非 Windows 平台返回安全空实现，避免误触真实鼠标。
func newPlatformPointerAPI(*pointerLock) pointerAPI {
	return pointerAPI{
		lock:   func(uintptr, native.Rect) bool { return false },
		delta:  func() (int, int, bool) { return 0, 0, false },
		unlock: func() {},
	}
}
