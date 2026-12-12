//go:build !windows

package capture

import "errors"

// New 明确拒绝没有 Windows 桌面接口的平台，测试可注入实现 Capturer 的替身。
func New() (Capturer, error) {
	return nil, errors.New("原生桌面采集仅支持 Windows")
}
