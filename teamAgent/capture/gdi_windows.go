package capture

import (
	"context"
	"sync"
	"time"

	"auto-bgi/desktopcapture"
	"golang.org/x/sys/windows"
)

// gdiCapturer 复用已经处理物理像素与位图清理的截图入口，不重复管理 GDI 句柄。
type gdiCapturer struct {
	mu            sync.Mutex
	width, height int
	closed        bool
}

// newGDI 延迟真正截图，锁屏或无显示器不会让服务初始化时崩溃。
func newGDI() Capturer {
	capturer := &gdiCapturer{width: 1, height: 1}
	metrics := windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics")
	_ = desktopcapture.WithPhysicalPixels(func() error {
		width, _, _ := metrics.Call(0)
		height, _, _ := metrics.Call(1)
		if int32(width) > 0 && int32(height) > 0 {
			capturer.width, capturer.height = int(int32(width)), int(int32(height))
		}
		return nil
	})
	return capturer
}

// AcquireFrame 拷贝并交换红蓝通道，不把 RGBA 数据错误标记成 BGRA 交给编码器。
func (capturer *gdiCapturer) AcquireFrame(ctx context.Context, _ time.Duration) (Frame, bool, error) {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	if capturer.closed {
		return Frame{}, false, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return Frame{}, false, err
	}
	image, err := desktopcapture.CapturePrimary()
	if err != nil {
		return Frame{}, false, err
	}
	width, height := image.Bounds().Dx(), image.Bounds().Dy()
	frame := Frame{Width: width, Height: height, Stride: width * 4, CapturedAt: time.Now()}
	if width <= 0 || height <= 0 || width > 32768 || height > 32768 || height > (512<<20)/(width*4) {
		return Frame{}, false, ErrInvalidDesktop
	}
	frame.BGRA = make([]byte, frame.Stride*height)
	for row := 0; row < height; row++ {
		for column := 0; column < width; column++ {
			source := row*image.Stride + column*4
			target := row*frame.Stride + column*4
			frame.BGRA[target], frame.BGRA[target+1], frame.BGRA[target+2], frame.BGRA[target+3] = image.Pix[source+2], image.Pix[source+1], image.Pix[source], 255
		}
	}
	// GDI 截图已是主屏物理像素，坐标原点固定为主屏左上角。
	if err := overlayCursor(&frame, 0, 0, 1); err != nil {
		return Frame{}, false, err
	}
	capturer.width, capturer.height = width, height
	return frame, true, nil
}

// Resolution 使用最后一次成功采集尺寸；首次采集前采用系统报告的主屏尺寸。
func (capturer *gdiCapturer) Resolution() (int, int) {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	return capturer.width, capturer.height
}

// Backend 明确声明回退状态，诊断时不把 GDI 误报为 GPU 采集。
func (capturer *gdiCapturer) Backend() string { return "gdi" }

// Close 没有长期 GDI 句柄，但仍需阻止关闭后再次创建截图资源。
func (capturer *gdiCapturer) Close() error {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	capturer.closed = true
	return nil
}
