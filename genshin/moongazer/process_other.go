//go:build !windows

package moongazer

import (
	"context"
	"errors"
)

// desktopProcess 在其它平台明确告知望月桌面程序的系统要求。
func desktopProcess(ctx context.Context, exe, action string) (bool, error) {
	return false, errors.New("望月桌面程序只支持在 Windows 上控制")
}
