//go:build windows

package monitor

import (
	"context"
	"errors"
	"image"
	"unsafe"

	"auto-bgi/desktopcapture"
	"auto-bgi/redblood"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// 绑定实际点击点的顶层窗口，避免遮挡在游戏上方的其他窗口接收输入。
var windowAtPoint = windows.NewLazySystemDLL("user32.dll").NewProc("WindowFromPoint")

// monitorWindow 找不到前台游戏窗口时再查询当前会话的进程，避免把后台、最小化或查询失败误报为退出。
func monitorWindow() (redblood.GenshinWindow, error) {
	window, err := redblood.ForegroundGenshinWindow()
	if err == nil {
		return window, nil
	}
	running, probeErr := redblood.GenshinProcessRunning()
	if probeErr != nil {
		return window, probeErr
	}
	if !running {
		return window, errGameNotRunning
	}
	if errors.Is(err, redblood.ErrGenshinNotForeground) {
		return window, errGameNotForeground
	}
	return window, err
}

// captureGameFrame 只截取已确认的前台游戏客户区；采集期间换窗或移动即丢弃该帧。
func captureGameFrame() (gameFrame, error) {
	window, err := monitorWindow()
	if err != nil {
		return gameFrame{}, err
	}
	pixels, err := desktopcapture.CaptureRect(window.Bounds)
	if err != nil {
		return gameFrame{}, err
	}
	after, err := monitorWindow()
	if err != nil {
		return gameFrame{}, err
	}
	if after != window {
		return gameFrame{}, errors.New("截图期间原神窗口已变化")
	}
	return gameFrame{Pixels: pixels, Bounds: window.Bounds, Window: window.Handle, PID: window.PID}, nil
}

// hitGameWindow 按 Windows ABI 传递包含两个有符号坐标的 POINT，支持副屏与不同字长。
func hitGameWindow(point image.Point, game win.HWND) bool {
	x, y := uint32(point.X), uint32(point.Y)
	var hit uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		hit, _, _ = windowAtPoint.Call(uintptr(uint64(x) | uint64(y)<<32))
	} else {
		hit, _, _ = windowAtPoint.Call(uintptr(x), uintptr(y))
	}
	return hit != 0 && win.GetAncestor(win.HWND(hit), win.GA_ROOT) == game
}

// applyGameInput 为每步重新采样。目标、进程、尺寸、屏幕位置及响应点击的窗口必须仍然一致。
func applyGameInput(ctx context.Context, frame gameFrame, state string, action visualAction) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fresh, err := captureGameFrame()
	if err != nil {
		return err
	}
	target := action.target()
	if fresh.Window != frame.Window || fresh.PID != frame.PID || fresh.Bounds != frame.Bounds ||
		!sameInputTarget(frame.Pixels, fresh.Pixels, target, state) {
		return errors.New("原神窗口或弹窗内容已变化")
	}
	// 在物理坐标上下文中无等待地复核接收者并发送一组按下、释放事件。
	return desktopcapture.WithPhysicalPixels(func() error {
		point := frame.Bounds.Min.Add(target.Min).Add(target.Size().Div(2))
		hwnd := win.HWND(frame.Window)
		if win.GetForegroundWindow() != hwnd || !hitGameWindow(point, hwnd) {
			return errors.New("游戏按钮被其他窗口遮挡")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		switch action.Key {
		case "":
			return clickGameButton(ctx, point, hwnd)
		case "enter", "space":
			return tapGameKey(action.Key)
		default:
			return errors.New("此键不属于游戏确认键")
		}
	})
}

// clickGameButton 检查实际光标落点，避免受限光标或移动中的窗口导致坐标被系统修正。
func clickGameButton(ctx context.Context, point image.Point, hwnd win.HWND) error {
	var cursor win.POINT
	if !win.SetCursorPos(int32(point.X), int32(point.Y)) || !win.GetCursorPos(&cursor) ||
		cursor.X != int32(point.X) || cursor.Y != int32(point.Y) || win.GetForegroundWindow() != hwnd || !hitGameWindow(point, hwnd) {
		return errors.New("无法将鼠标定位到游戏按钮")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	inputs := [2]win.MOUSE_INPUT{
		{Type: win.INPUT_MOUSE, Mi: win.MOUSEINPUT{DwFlags: win.MOUSEEVENTF_LEFTDOWN}},
		{Type: win.INPUT_MOUSE, Mi: win.MOUSEINPUT{DwFlags: win.MOUSEEVENTF_LEFTUP}},
	}
	size := int32(unsafe.Sizeof(inputs[0]))
	if sent := win.SendInput(2, unsafe.Pointer(&inputs[0]), size); sent != 2 {
		if sent == 1 {
			win.SendInput(1, unsafe.Pointer(&inputs[1]), size)
		}
		return errors.New("鼠标输入未完整送达")
	}
	return nil
}

// tapGameKey 只向前台发送界面明确标识的确认按键，部分失败时补发释放事件。
func tapGameKey(key string) error {
	code := uint16(win.VK_RETURN)
	if key == "space" {
		code = win.VK_SPACE
	}
	inputs := [2]win.KEYBD_INPUT{
		{Type: win.INPUT_KEYBOARD, Ki: win.KEYBDINPUT{WVk: code}},
		{Type: win.INPUT_KEYBOARD, Ki: win.KEYBDINPUT{WVk: code, DwFlags: win.KEYEVENTF_KEYUP}},
	}
	size := int32(unsafe.Sizeof(inputs[0]))
	if sent := win.SendInput(2, unsafe.Pointer(&inputs[0]), size); sent != 2 {
		if sent == 1 {
			win.SendInput(1, unsafe.Pointer(&inputs[1]), size)
		}
		return errors.New("键盘输入未完整送达")
	}
	return nil
}
