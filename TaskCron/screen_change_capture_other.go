//go:build !windows

package TaskCron // 提供非 Windows 的兼容截图实现。

import (
	"auto-bgi/desktopcapture"
	"fmt"
	"image"
)

func captureScreenChangeFrame() (image.Image, string, error) {
	frame, err := desktopcapture.CapturePrimary()
	if err != nil {
		return nil, "非 Windows 平台无法截取原神窗口", fmt.Errorf("主屏截图失败：%w", err)
	}
	return frame, "非 Windows 平台使用主屏截图", nil
}
