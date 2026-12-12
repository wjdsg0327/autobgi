// Package capture 为远控提供独立像素快照，避免编码器持有已释放的原生纹理。
package capture

import (
	"context"
	"errors"
	"time"
)

// Frame 持有自己的 BGRA 内存；Stride 明确保留每行字节数以兼容驱动对齐。
type Frame struct {
	Width, Height, Stride int
	BGRA                  []byte
	CapturedAt            time.Time
}

// Capturer 将静态桌面超时与真正的采集错误区分，避免空转编码重复画面。
type Capturer interface {
	AcquireFrame(context.Context, time.Duration) (Frame, bool, error)
	Resolution() (int, int)
	Close() error
	Backend() string
}

// ErrClosed 让关闭后的重复调用保持可预期，而不再触碰系统资源。
var ErrClosed = errors.New("屏幕采集器已关闭")

// Validate 在编码之前检查尺寸与容量，避免损坏驱动帧引起越界或巨量分配。
func (frame Frame) Validate() error {
	if frame.Width <= 0 || frame.Height <= 0 || frame.Width > 32768 || frame.Height > 32768 {
		return errors.New("屏幕帧尺寸无效")
	}
	if frame.Stride < frame.Width*4 || frame.Stride > 512<<20 || frame.Height > (512<<20)/frame.Stride {
		return errors.New("屏幕帧行跨度或容量无效")
	}
	if len(frame.BGRA) < frame.Stride*(frame.Height-1)+frame.Width*4 {
		return errors.New("屏幕帧像素数据不足")
	}
	return nil
}
