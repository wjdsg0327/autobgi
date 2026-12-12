//go:build windows

package monitor

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"

	"auto-bgi/Notice"
	"auto-bgi/config"
	"auto-bgi/control"
)

// sendGameNotRunningImage 使用与桌面预览相同的主屏截图，每轮只采集一次。
func sendGameNotRunningImage(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	channel := config.Cfg.Notice.Type
	if channel == "" {
		return errors.New("原神不在运行中，请配置通知渠道以接收桌面截图")
	}
	// 截图只交给通知渠道；任何截图错误都终止本次投递。
	picture, err := control.CaptureScreenJPEG()
	if err != nil {
		return errors.New("无法截取当前主屏，请检查 Windows 桌面会话")
	}
	return Notice.SendMonitorScreenshot(ctx, picture, "原神不在运行中")
}

// sendGameFrameImage 仅编码本轮已经采集到的客户区画面，使通知与模型看到的异常或恢复场景一致。
func sendGameFrameImage(ctx context.Context, frame gameFrame, title string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if frame.Pixels == nil || frame.Pixels.Bounds().Empty() {
		return errors.New("原神窗口截图为空")
	}
	// 使用 JPEG 保留可读文字并控制大小，直接投递到现有通知渠道。
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, frame.Pixels, &jpeg.Options{Quality: 85}); err != nil {
		return errors.New("原神窗口截图编码失败")
	}
	return Notice.SendMonitorScreenshot(ctx, picture.Bytes(), title)
}
