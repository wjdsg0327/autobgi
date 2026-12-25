//go:build !windows

package bgipath

import "os"

// isPathLink 在非 Windows 平台通过文件模式识别符号链接。
func isPathLink(_ string, info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}
