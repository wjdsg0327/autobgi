//go:build !windows

package capture

import "errors"

// CursorVisible 在非 Windows 平台保持安全默认值，便于纯 Go 单元测试与交叉编译。
func CursorVisible() (bool, error) { return false, errors.New("系统光标检测仅支持 Windows") }

// overlayCursor 在非 Windows 平台不改变采集帧，避免引入平台图形依赖。
func overlayCursor(*Frame, int32, int32, uint32) error { return nil }
