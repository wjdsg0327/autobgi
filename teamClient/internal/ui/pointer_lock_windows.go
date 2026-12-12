//go:build windows

package ui

import (
	"math"
	"sync"
	"syscall"
	"unsafe"

	native "github.com/egoist/mygo/ui"
)

// pointerPoint 和 pointerRect 与 Win32 的 POINT、RECT 保持相同内存布局。
type pointerPoint struct{ X, Y int32 }
type pointerRect struct{ Left, Top, Right, Bottom int32 }

// pointerWindowsAPI 将系统调用集中在一处，验证时可替换而不操作真实鼠标。
type pointerWindowsAPI struct {
	foreground     func() uintptr
	clientToScreen func(uintptr, *pointerPoint) bool
	dpiForWindow   func(uintptr) uint32
	clip           func(*pointerRect) bool
	position       func(*pointerPoint) bool
	setPosition    func(int32, int32) bool
}

// pointerOwner 串行维护进程唯一的系统剪裁，实例身份防止旧窗口解锁新窗口。
var pointerOwner = struct {
	sync.Mutex
	instance *pointerLock
	hwnd     uintptr
	bounds   pointerRect
	api      pointerWindowsAPI
}{}

// systemPointerAPI 加载纯 Go Win32 调用，不依赖 CGO 或额外本地运行时。
func systemPointerAPI() pointerWindowsAPI {
	user32 := syscall.NewLazyDLL("user32.dll")
	foreground := user32.NewProc("GetForegroundWindow")
	clientToScreen := user32.NewProc("ClientToScreen")
	dpiForWindow := user32.NewProc("GetDpiForWindow")
	clip := user32.NewProc("ClipCursor")
	position := user32.NewProc("GetCursorPos")
	setPosition := user32.NewProc("SetCursorPos")
	return pointerWindowsAPI{
		foreground: func() uintptr { result, _, _ := foreground.Call(); return result },
		clientToScreen: func(hwnd uintptr, point *pointerPoint) bool {
			result, _, _ := clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(point)))
			return result != 0
		},
		dpiForWindow: func(hwnd uintptr) uint32 {
			// 旧系统没有此入口时按标准 DPI 处理，保持安全可编译的兼容路径。
			if dpiForWindow.Find() != nil {
				return 96
			}
			result, _, _ := dpiForWindow.Call(hwnd)
			return uint32(result)
		},
		clip: func(bounds *pointerRect) bool {
			var pointer uintptr
			if bounds != nil {
				pointer = uintptr(unsafe.Pointer(bounds))
			}
			result, _, _ := clip.Call(pointer)
			return result != 0
		},
		position: func(point *pointerPoint) bool {
			result, _, _ := position.Call(uintptr(unsafe.Pointer(point)))
			return result != 0
		},
		setPosition: func(x, y int32) bool {
			result, _, _ := setPosition.Call(uintptr(x), uintptr(y))
			return result != 0
		},
	}
}

// newPlatformPointerAPI 为每个远控窗口绑定独立身份与相同的系统实现。
func newPlatformPointerAPI(instance *pointerLock) pointerAPI {
	return newWindowsPointerAPI(instance, systemPointerAPI())
}

// newWindowsPointerAPI 以闭包保存实例，避免相同 HWND 重用时错误继承剪裁。
func newWindowsPointerAPI(instance *pointerLock, api pointerWindowsAPI) pointerAPI {
	return pointerAPI{
		lock:   func(hwnd uintptr, bounds native.Rect) bool { return lockWindowsPointer(instance, api, hwnd, bounds) },
		delta:  func() (int, int, bool) { return windowsPointerDelta(instance) },
		unlock: func() { unlockWindowsPointer(instance) },
	}
}

// physicalPointerRect 把 MyGo 的 DIP 画布矩形转换为实际屏幕像素，并拒绝溢出和无效矩形。
func physicalPointerRect(api pointerWindowsAPI, hwnd uintptr, bounds native.Rect) (pointerRect, bool) {
	if hwnd == 0 || bounds.W <= 1 || bounds.H <= 1 || api.clientToScreen == nil || api.dpiForWindow == nil {
		return pointerRect{}, false
	}
	origin := pointerPoint{}
	if !api.clientToScreen(hwnd, &origin) {
		return pointerRect{}, false
	}
	dpi := api.dpiForWindow(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	scale := float64(dpi) / 96
	values := [4]float64{
		float64(origin.X) + float64(bounds.X)*scale,
		float64(origin.Y) + float64(bounds.Y)*scale,
		float64(origin.X) + (float64(bounds.X)+float64(bounds.W))*scale,
		float64(origin.Y) + (float64(bounds.Y)+float64(bounds.H))*scale,
	}
	var coordinates [4]int32
	for i, value := range values {
		value = math.Round(value)
		if math.IsNaN(value) || math.IsInf(value, 0) || value < math.MinInt32 || value > math.MaxInt32 {
			return pointerRect{}, false
		}
		coordinates[i] = int32(value)
	}
	result := pointerRect{coordinates[0], coordinates[1], coordinates[2], coordinates[3]}
	return result, result.Right > result.Left && result.Bottom > result.Top
}

// clearPointerOwnerLocked 仅在持有全局互斥锁时解除系统剪裁，随后清空所属实例。
func clearPointerOwnerLocked() {
	if pointerOwner.instance != nil && pointerOwner.api.clip != nil {
		pointerOwner.api.clip(nil)
	}
	pointerOwner.instance, pointerOwner.hwnd = nil, 0
	pointerOwner.bounds, pointerOwner.api = pointerRect{}, pointerWindowsAPI{}
}

// lockWindowsPointer 仅在首次获取或物理几何变化时剪裁和回中，常规刷新只校验前台。
func lockWindowsPointer(instance *pointerLock, api pointerWindowsAPI, hwnd uintptr, bounds native.Rect) bool {
	pointerOwner.Lock()
	defer pointerOwner.Unlock()
	if api.foreground == nil || api.clip == nil || api.setPosition == nil || hwnd == 0 || api.foreground() != hwnd {
		if pointerOwner.instance == instance {
			clearPointerOwnerLocked()
		}
		return false
	}
	physical, ok := physicalPointerRect(api, hwnd, bounds)
	if !ok {
		if pointerOwner.instance == instance {
			clearPointerOwnerLocked()
		}
		return false
	}
	if pointerOwner.instance == instance && pointerOwner.hwnd == hwnd && pointerOwner.bounds == physical {
		return true
	}
	clearPointerOwnerLocked()
	if !api.clip(&physical) {
		// 即使系统报告失败，也显式撤销潜在的部分剪裁状态。
		api.clip(nil)
		return false
	}
	pointerOwner.instance, pointerOwner.hwnd = instance, hwnd
	pointerOwner.bounds, pointerOwner.api = physical, api
	x, y := pointerCenter(physical)
	if !api.setPosition(x, y) {
		clearPointerOwnerLocked()
		return false
	}
	return true
}

// pointerCenter 使用宽整数计算物理中心，避免跨负坐标显示器时发生 LONG 加法溢出。
func pointerCenter(bounds pointerRect) (int32, int32) {
	return int32((int64(bounds.Left) + int64(bounds.Right)) / 2), int32((int64(bounds.Top) + int64(bounds.Bottom)) / 2)
}

// windowsPointerDelta 读取真实物理位置；回中事件为零时不再次回中，阻断合成事件循环。
func windowsPointerDelta(instance *pointerLock) (int, int, bool) {
	pointerOwner.Lock()
	defer pointerOwner.Unlock()
	if pointerOwner.instance != instance {
		return 0, 0, false
	}
	api := pointerOwner.api
	if api.foreground == nil || api.foreground() != pointerOwner.hwnd || api.position == nil || api.setPosition == nil {
		clearPointerOwnerLocked()
		return 0, 0, false
	}
	position := pointerPoint{}
	if !api.position(&position) {
		clearPointerOwnerLocked()
		return 0, 0, false
	}
	x, y := pointerCenter(pointerOwner.bounds)
	dx, dy := int64(position.X)-int64(x), int64(position.Y)-int64(y)
	if dx == 0 && dy == 0 {
		return 0, 0, true
	}
	if !api.setPosition(x, y) {
		clearPointerOwnerLocked()
		return 0, 0, false
	}
	return int(dx), int(dy), true
}

// unlockWindowsPointer 只有当前实例是 owner 时才会解除系统剪裁。
func unlockWindowsPointer(instance *pointerLock) {
	pointerOwner.Lock()
	defer pointerOwner.Unlock()
	if pointerOwner.instance == instance {
		clearPointerOwnerLocked()
	}
}
