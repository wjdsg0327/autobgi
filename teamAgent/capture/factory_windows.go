package capture

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrInvalidDesktop 报告无效原生尺寸，不生成黑帧冒充成功采集。
var ErrInvalidDesktop = errors.New("当前桌面尺寸无效或没有可访问的显示器")

// failoverCapturer 将持续设备错误隔离为一次后端切换，避免反复创建 GPU 设备。
type failoverCapturer struct {
	mu       sync.Mutex
	active   Capturer
	failures int
	closed   bool
	fallback func() Capturer
}

// New 优先使用 DXGI；缺少显卡、桌面权限或系统接口时立即使用已有 GDI 截图。
func New() (Capturer, error) {
	active, err := newDXGI()
	if err != nil {
		active = newGDI()
	}
	return &failoverCapturer{active: active, fallback: newGDI}, nil
}

// AcquireFrame 只把真正错误计入阈值；静态桌面超时不能触发退化。
func (capturer *failoverCapturer) AcquireFrame(ctx context.Context, timeout time.Duration) (Frame, bool, error) {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	if capturer.closed {
		return Frame{}, false, ErrClosed
	}
	frame, present, err := capturer.active.AcquireFrame(ctx, timeout)
	if err == nil {
		capturer.failures = 0
		return frame, present, nil
	}
	if ctx.Err() != nil || capturer.active.Backend() != "dxgi" {
		return frame, present, err
	}
	capturer.failures++
	if capturer.failures < 3 {
		return frame, present, err
	}
	_ = capturer.active.Close()
	capturer.active = capturer.fallback()
	return capturer.active.AcquireFrame(ctx, timeout)
}

// Resolution 在持锁期间委托当前后端，避免切换时读取已经释放的对象。
func (capturer *failoverCapturer) Resolution() (int, int) {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	return capturer.active.Resolution()
}

// Backend 每次读取实际后端，因此回退后不会继续显示 DXGI。
func (capturer *failoverCapturer) Backend() string {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	return capturer.active.Backend()
}

// Close 先标记关闭再释放唯一活动后端，重复关闭不会再次释放 COM。
func (capturer *failoverCapturer) Close() error {
	capturer.mu.Lock()
	defer capturer.mu.Unlock()
	if capturer.closed {
		return nil
	}
	capturer.closed = true
	return capturer.active.Close()
}
