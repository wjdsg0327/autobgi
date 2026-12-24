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
