// Package desktopcapture 使用物理屏幕像素执行局部桌面截图。
package desktopcapture // 提供不改变进程全局 DPI 设置的截图能力。

import ( // 引入截图、线程和系统调用所需依赖。
	"errors"  // 合并操作错误和上下文恢复错误。
	"fmt"     // 为系统调用失败补充中文上下文。
	"image"   // 表示物理像素矩形和截图结果。
	"runtime" // 保证 DPI 设置和截图使用同一系统线程。
	"syscall" // 按需调用 Windows DPI 与屏幕接口。

	"github.com/vcaesar/screenshot" // 复用已有的物理区域截图实现。
) // 结束依赖声明。

const ( // 定义 Windows 使用的特殊 DPI 上下文句柄。
	perMonitorAwareV2 = ^uintptr(3) // 使用逐显示器第二版 DPI 感知，对应句柄负四。
	perMonitorAware   = ^uintptr(2) // 兼容逐显示器第一版 DPI 感知，对应句柄负三。
) // 结束 DPI 上下文声明。

var ( // 延迟加载系统接口，避免旧系统在包初始化时崩溃。
	user32                  = syscall.NewLazyDLL("user32.dll")               // 访问 Windows 用户界面接口。
	setThreadDPIContextProc = user32.NewProc("SetThreadDpiAwarenessContext") // 设置当前线程的 DPI 上下文。
	getSystemMetricsProc    = user32.NewProc("GetSystemMetrics")             // 在物理像素上下文中读取主屏尺寸。
) // 结束系统接口声明。

// WithPhysicalPixels 在固定系统线程上同步执行操作，返回前恢复原 DPI 上下文。
// 操作内读取或传入的屏幕坐标均为物理像素，不得另行乘以系统缩放比例。
func WithPhysicalPixels(action func() error) error { // 对外统一窗口坐标读取与截图的 DPI 语义。
	return withPhysicalPixels(action, setThreadDPIContext) // 通过实际系统接口执行受保护的操作。
} // 结束公共 DPI 操作入口。

// withPhysicalPixels 显式接收系统调用，便于验证兼容回退和错误恢复路径。
func withPhysicalPixels(action func() error, setContext func(uintptr) (uintptr, error)) (err error) { // 保留命名错误以接收恢复失败。
	if action == nil { // 拒绝缺失操作，避免切换上下文后才发生空指针异常。
		return fmt.Errorf("物理像素操作不能为空") // 提供可定位的调用错误。
	} // 结束操作校验。
	runtime.LockOSThread()                              // 禁止协程在 DPI 设置与恢复期间切换系统线程。
	defer runtime.UnlockOSThread()                      // 最后解除本次操作增加的线程锁定。
	previous, enterErr := setContext(perMonitorAwareV2) // 优先启用逐显示器第二版 DPI 感知。
	if enterErr != nil {                                // 在旧系统不支持第二版时尝试第一版。
		previous, err = setContext(perMonitorAware) // 第一版同样提供逐显示器的物理像素坐标。
		if err != nil {                             // 无法保证坐标单位时禁止继续截图或检测。
			return fmt.Errorf("无法启用物理像素 DPI 上下文: %w", errors.Join(enterErr, err)) // 保留两次调用的失败原因。
		} // 结束兼容模式失败判断。
	} // 结束 DPI 版本选择。
	defer func() { // 在成功、错误返回和异常展开时都恢复进入前的上下文。
		if _, restoreErr := setContext(previous); restoreErr != nil { // 使用原始句柄恢复，兼容嵌套调用。
			err = errors.Join(err, fmt.Errorf("恢复线程 DPI 上下文失败: %w", restoreErr)) // 不隐藏恢复失败或原操作错误。
		} // 结束恢复结果检查。
	}() // 注册在解除线程锁定之前执行的恢复操作。
	return action() // 在当前线程同步执行操作，禁止将 DPI 假设传给新协程。
} // 结束线程 DPI 保护实现。

// setThreadDPIContext 设置当前线程 DPI，并返回 Windows 提供的原上下文句柄。
func setThreadDPIContext(context uintptr) (uintptr, error) { // 为动态系统接口统一错误处理。
	if err := setThreadDPIContextProc.Find(); err != nil { // 先检测接口，避免 LazyProc.Call 在旧系统直接触发异常。
		return 0, fmt.Errorf("系统不支持线程 DPI 上下文: %w", err) // 将不支持的系统作为正常错误交给调用方。
	} // 结束接口可用性检查。
	previous, _, callErr := setThreadDPIContextProc.Call(context) // 切换当前线程并取得恢复所需的原始句柄。
	if previous == 0 {                                            // Windows 通过空返回值表示上下文设置失败。
		return 0, fmt.Errorf("设置线程 DPI 上下文失败: %v", callErr) // 返回明确错误而不继续使用虚拟化坐标。
	} // 结束调用结果检查。
	return previous, nil // 成功时忽略 Windows 可能残留的最后错误值。
} // 结束系统 DPI 接口封装。

// CapturePrimary 截取主显示器的完整物理像素画面。
func CapturePrimary() (*image.RGBA, error) { // 保持桌面预览仅展示主显示器的现有行为。
	var captured *image.RGBA                 // 保存受保护操作产生的截图。
	err := WithPhysicalPixels(func() error { // 在同一物理像素上下文中获取尺寸并截图。
		width, _, _ := getSystemMetricsProc.Call(0)                       // 读取主显示器的物理像素宽度。
		height, _, _ := getSystemMetricsProc.Call(1)                      // 读取主显示器的物理像素高度。
		bounds := image.Rect(0, 0, int(int32(width)), int(int32(height))) // 主显示器原点固定为零并保留有符号尺寸。
		if int32(width) <= 0 || int32(height) <= 0 {                      // 拒绝无效尺寸，防止返回空截图或分配异常位图。
			return fmt.Errorf("主屏物理尺寸无效: %dx%d", int32(width), int32(height)) // 报告系统返回的实际尺寸。
		} // 结束主屏尺寸校验。
		var captureErr error                                  // 保存已有截图库的调用错误。
		captured, captureErr = screenshot.CaptureRect(bounds) // 按物理像素直接截图，不再叠加系统缩放。
		return captureErr                                     // 将底层截图失败交给统一错误处理。
	}) // 截图完成后恢复调用线程的 DPI 上下文。
	if err != nil { // 不向调用方返回失败操作生成的部分画面。
		return nil, fmt.Errorf("截取主屏失败: %w", err) // 保留完整失败链路。
	} // 结束主屏截图错误处理。
	return captured, nil // 返回包含主屏四边的原始像素图像。
} // 结束主屏截图入口。

// CaptureRect 按物理屏幕坐标截图，允许副显示器使用负坐标。
func CaptureRect(bounds image.Rectangle) (*image.RGBA, error) { // 为检测区域提供统一的物理像素截图入口。
	if bounds.Empty() { // 拒绝空区域或反向矩形，避免底层位图分配失败。
		return nil, fmt.Errorf("截图物理区域为空: %v", bounds) // 返回有助于定位坐标来源的错误。
	} // 结束区域校验。
	var captured *image.RGBA                 // 保存受保护操作产生的局部截图。
	err := WithPhysicalPixels(func() error { // 保证底层屏幕设备上下文使用物理像素。
		var captureErr error                                  // 保存底层截图错误。
		captured, captureErr = screenshot.CaptureRect(bounds) // 保留区域原点，包括副屏的负坐标。
		return captureErr                                     // 将截图失败传回调用方。
	}) // 在返回局部图像前恢复 DPI 上下文。
	if err != nil { // 不将错误截图继续交给红血或复活检测。
		return nil, fmt.Errorf("截取物理区域 %v 失败: %w", bounds, err) // 标明失败区域并保留底层错误。
	} // 结束区域截图错误处理。
	return captured, nil // 返回以区域左上角为图像原点的像素内容。
} // 结束区域截图入口。
