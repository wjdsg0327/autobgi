//go:build windows

package TaskCron // 提供 Windows 原神窗口截图。

import (
	"auto-bgi/desktopcapture"
	"auto-bgi/redblood"
	"fmt"
	"image"
)

func captureScreenChangeFrame() (image.Image, string, error) {
	window, err := redblood.ForegroundGenshinWindow()
	if err != nil {
		return captureScreenChangePrimary(fmt.Sprintf("前台原神窗口不可用：%v", err))
	}
	frame, err := desktopcapture.CaptureRect(window.Bounds)
	if err != nil {
		return captureScreenChangePrimary(fmt.Sprintf("截取原神客户区失败：%v", err))
	}
	after, err := redblood.ForegroundGenshinWindow()
	if err != nil {
		return captureScreenChangePrimary(fmt.Sprintf("截图后无法确认原神窗口：%v", err))
	}
	if after != window {
		return captureScreenChangePrimary("截图前后原神窗口不一致")
	}
	return frame, "", nil
}

func captureScreenChangePrimary(reason string) (image.Image, string, error) {
	frame, err := desktopcapture.CapturePrimary()
	if err != nil {
		return nil, reason, fmt.Errorf("回退主屏截图失败：%w", err)
	}
	return frame, reason, nil
}
