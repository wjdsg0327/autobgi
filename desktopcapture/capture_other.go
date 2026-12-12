//go:build !windows

package desktopcapture // 为非 Windows 构建保留相同的公共接口。

import ( // 引入错误和图像类型。
	"fmt"   // 返回平台不支持的明确错误。
	"image" // 保持截图函数的跨平台签名一致。
) // 结束依赖声明。

// WithPhysicalPixels 在非 Windows 平台明确拒绝依赖 Windows DPI 的操作。
func WithPhysicalPixels(action func() error) error { // 不在未知坐标语义下执行传入操作。
	return fmt.Errorf("物理像素桌面截图仅支持 Windows") // 保留调用方现有的错误处理路径。
} // 结束非 Windows DPI 入口。

// CapturePrimary 在非 Windows 平台返回不支持错误。
func CapturePrimary() (*image.RGBA, error) { // 保留主屏截图接口以支持条件构建。
	return nil, fmt.Errorf("物理像素桌面截图仅支持 Windows") // 不返回无法验证坐标单位的图像。
} // 结束非 Windows 主屏截图入口。

// CaptureRect 在非 Windows 平台返回不支持错误。
func CaptureRect(bounds image.Rectangle) (*image.RGBA, error) { // 保留物理区域截图接口以支持条件构建。
	return nil, fmt.Errorf("物理像素桌面截图仅支持 Windows") // 不执行不具备 Windows DPI 保证的截图。
} // 结束非 Windows 区域截图入口。
