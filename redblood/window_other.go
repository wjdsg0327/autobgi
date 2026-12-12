//go:build !windows

package redblood

import (
	"fmt"
	"image"
)

// GenshinProcessRunning 在非 Windows 平台不探测原神进程。
func GenshinProcessRunning() (bool, error) {
	return false, fmt.Errorf("原神进程检测仅支持 Windows")
}

// redBloodDetectionBounds 在非 Windows 系统上不启用窗口截图检测。
func redBloodDetectionBounds() (image.Rectangle, error) {
	return image.Rectangle{}, fmt.Errorf("红血窗口检测仅支持Windows")
}
