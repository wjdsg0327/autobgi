//go:build !windows

package moongazer

import "errors"

// desktopExecutable 在其他系统上明确说明望月桌面程序需要 Windows。
func desktopExecutable(location string) (string, error) {
	return "", errors.New("望月桌面程序只支持在 Windows 上控制")
}
