package capture

import (
	"errors"
	"fmt"
	"unsafe"

	"auto-bgi/desktopcapture"
	"golang.org/x/sys/windows"
)

// 光标接口全部使用系统 DLL，保持采集器无需 CGo 或外部运行环境。
var (
	cursorUser32       = windows.NewLazySystemDLL("user32.dll")
	cursorGDI32        = windows.NewLazySystemDLL("gdi32.dll")
	getCursorInfoProc  = cursorUser32.NewProc("GetCursorInfo")
	getIconInfoProc    = cursorUser32.NewProc("GetIconInfo")
	drawIconExProc     = cursorUser32.NewProc("DrawIconEx")
	createCursorDCProc = cursorGDI32.NewProc("CreateCompatibleDC")
	deleteCursorDCProc = cursorGDI32.NewProc("DeleteDC")
	createCursorDIB    = cursorGDI32.NewProc("CreateDIBSection")
	selectCursorObject = cursorGDI32.NewProc("SelectObject")
	deleteCursorObject = cursorGDI32.NewProc("DeleteObject")
	getCursorObject    = cursorGDI32.NewProc("GetObjectW")
	flushCursorGDI     = cursorGDI32.NewProc("GdiFlush")
)

// cursorInfo 与 CURSORINFO 自然对齐，屏幕坐标保留有符号值以支持副屏。
type cursorInfo struct {
	Size, Flags uint32
	Handle      windows.Handle
	X, Y        int32
}

// cursorIconInfo 对齐 ICONINFO；系统为 GetIconInfo 创建的位图必须逐一释放。
type cursorIconInfo struct {
	IsIcon             int32
	HotspotX, HotspotY uint32
	Mask, Color        windows.Handle
}

// cursorBitmap 仅读取系统位图尺寸，Bits 使用真实指针以兼容 race/checkptr。
type cursorBitmap struct {
	Type, Width, Height, WidthBytes int32
	Planes, BitsPixel               uint16
	Bits                            unsafe.Pointer
}

// cursorBitmapInfo 表示无压缩的 32 位 Top-Down DIB，所有像素按 BGRA 排列。
type cursorBitmapInfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, SizeImage uint32
	XPixels, YPixels       int32
	ColorsUsed, Important  uint32
}

// CursorVisible 在物理像素上下文查询全局系统光标，失败时不伪造可见性。
func CursorVisible() (bool, error) {
	var info cursorInfo
	err := desktopcapture.WithPhysicalPixels(func() error {
		var err error
		info, err = queryCursorInfo()
		return err
	})
	return info.Flags&1 != 0, err
}

// queryCursorInfo 的调用方负责 DPI 上下文，避免叠加时发生坐标二次缩放。
func queryCursorInfo() (cursorInfo, error) {
	info := cursorInfo{Size: uint32(unsafe.Sizeof(cursorInfo{}))}
	if result, _, callErr := getCursorInfoProc.Call(uintptr(unsafe.Pointer(&info))); result == 0 {
		if callErr != windows.ERROR_SUCCESS {
			return info, fmt.Errorf("GetCursorInfo 失败: %w", callErr)
		}
		return info, errors.New("GetCursorInfo 返回失败")
	}
	return info, nil
}

// overlayCursor 在最新 BGRA 帧上直接合成光标，坐标转换由调用方提供桌面原点。
func overlayCursor(frame *Frame, desktopLeft, desktopTop int32, _ uint32) error {
	if frame == nil || len(frame.BGRA) == 0 {
		return nil
	}
	return desktopcapture.WithPhysicalPixels(func() error {
		info, err := queryCursorInfo()
		if err != nil || info.Flags&1 == 0 || info.Handle == 0 {
			return err
		}
		return drawCursor(frame, info, desktopLeft, desktopTop)
	})
}

// drawCursor 读取热点后以 DrawIconEx 绘制到临时 32 位 DIB，再复制到视频帧。
func drawCursor(frame *Frame, info cursorInfo, desktopLeft, desktopTop int32) error {
	var icon cursorIconInfo
	if result, _, callErr := getIconInfoProc.Call(uintptr(info.Handle), uintptr(unsafe.Pointer(&icon))); result == 0 {
		return fmt.Errorf("GetIconInfo 失败: %v", callErr)
	}
	defer func() {
		if icon.Mask != 0 {
			deleteCursorObject.Call(uintptr(icon.Mask))
		}
		if icon.Color != 0 {
			deleteCursorObject.Call(uintptr(icon.Color))
		}
	}()
	width, height, err := cursorSize(icon)
	if err != nil {
		return err
	}
	left := int(info.X-desktopLeft) - int(icon.HotspotX)
	top := int(info.Y-desktopTop) - int(icon.HotspotY)
	// 桌面纹理已经旋转回物理屏幕方向，GetCursorInfo 坐标无需再次旋转。
	// 过大或完全不可见的光标无需分配临时位图，避免不可信驱动尺寸造成异常。
	if width <= 0 || height <= 0 || width > 2048 || height > 2048 || left >= frame.Width || top >= frame.Height || left+width <= 0 || top+height <= 0 {
		return nil
	}
	return drawCursorBitmap(frame, info.Handle, left, top, width, height)
}

// cursorSize 从颜色位图优先取得尺寸；单色光标的掩码高度是实际高度的两倍。
func cursorSize(info cursorIconInfo) (int, int, error) {
	handle := info.Color
	maskOnly := false
	if handle == 0 {
		handle, maskOnly = info.Mask, true
	}
	if handle == 0 {
		return 0, 0, errors.New("光标没有可用位图")
	}
	var bitmap cursorBitmap
	if result, _, callErr := getCursorObject.Call(uintptr(handle), uintptr(unsafe.Sizeof(bitmap)), uintptr(unsafe.Pointer(&bitmap))); result == 0 {
		return 0, 0, fmt.Errorf("GetObjectW 失败: %v", callErr)
	}
	width, height := int(bitmap.Width), int(bitmap.Height)
	if maskOnly {
		height /= 2
	}
	return width, height, nil
}

// drawCursorBitmap 使用 DIBSection 承接 DrawIconEx，保证原始 BGRA 缓冲每帧独立更新。
func drawCursorBitmap(frame *Frame, handle windows.Handle, left, top, width, height int) error {
	if frame == nil {
		return errors.New("光标合成帧不能为空")
	}
	if err := frame.Validate(); err != nil {
		return err
	}
	dc, _, callErr := createCursorDCProc.Call(0)
	if dc == 0 {
		return fmt.Errorf("CreateCompatibleDC 失败: %v", callErr)
	}
	defer deleteCursorDCProc.Call(dc)
	info := cursorBitmapInfo{Size: uint32(unsafe.Sizeof(cursorBitmapInfo{})), Width: int32(width), Height: -int32(height), Planes: 1, BitCount: 32, Compression: 0}
	var bits unsafe.Pointer
	hbmp, _, callErr := createCursorDIB.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 || bits == nil {
		return fmt.Errorf("CreateDIBSection 失败: %v", callErr)
	}
	defer deleteCursorObject.Call(hbmp)
	previous, _, _ := selectCursorObject.Call(dc, hbmp)
	if previous == 0 || previous == ^uintptr(0) {
		return errors.New("SelectObject 选择 DIB 失败")
	}
	defer selectCursorObject.Call(dc, previous)
	pixels := unsafe.Slice((*byte)(bits), width*height*4)
	clear(pixels)
	// 先放入新鲜桌面背景，让系统正确处理半透明及单色 AND/XOR 光标。
	if err := copyCursorSurface(frame, pixels, left, top, width, height, false); err != nil {
		return err
	}
	if result, _, callErr := drawIconExProc.Call(dc, 0, 0, uintptr(handle), uintptr(width), uintptr(height), 0, 0, 0x0003); result == 0 {
		return fmt.Errorf("DrawIconEx 失败: %v", callErr)
	}
	// GDI 可能批量提交绘图，读取 DIB 内存前显式完成当前线程的命令。
	if result, _, callErr := flushCursorGDI.Call(); result == 0 {
		return fmt.Errorf("GdiFlush 失败: %v", callErr)
	}
	return copyCursorSurface(frame, pixels, left, top, width, height, true)
}
