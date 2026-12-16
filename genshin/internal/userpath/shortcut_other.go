//go:build !windows

package userpath

import "errors"

// resolveShortcut 非 Windows 平台没有 MS-SHLLINK 入口。
func resolveShortcut(string) (string, error) { return "", errors.New("Windows 快捷方式不可用") }

// isHardlinked 非 Windows 平台不依赖平台特定链接计数接口。
func isHardlinked(string) (bool, error) { return false, nil }
