//go:build !windows

package bgipath

import "errors"

// resolveShortcut 在非 Windows 系统上不支持解析 Windows 快捷方式。
func resolveShortcut(string) (string, error) {
	return "", errors.New("Windows 快捷方式解析仅支持 Windows")
}
