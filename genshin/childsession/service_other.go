//go:build !windows

package childsession

import (
	"context"
	"errors"
)

// StartOneDragon 在非 Windows 平台明确拒绝桌面分身操作。
func StartOneDragon(context.Context, string, string, Launcher) error {
	return errors.New("BetterGI 桌面分身一条龙仅支持 Windows")
}

// HasActiveSession 在非 Windows 平台明确拒绝桌面分身操作。
func HasActiveSession(context.Context) (uint32, bool, error) {
	return 0, false, errors.New("BetterGI 桌面分身仅支持 Windows")
}

// Logoff 在非 Windows 平台明确拒绝注销桌面分身。
func Logoff(context.Context) (LogoffResult, error) {
	return LogoffResult{}, errors.New("注销 BetterGI 桌面分身仅支持 Windows")
}
