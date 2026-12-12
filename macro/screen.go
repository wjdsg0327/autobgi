package macro

import "github.com/go-vgo/robotgo"

// currentScreenInfo 返回当前主屏尺寸；异常时兜底为 1，避免后续除零。
func currentScreenInfo() ScreenInfo {
	width, height := robotgo.GetScreenSize()
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	return ScreenInfo{Width: width, Height: height}
}

// scalePoint 根据录制屏幕和当前屏幕尺寸缩放坐标。
func scalePoint(x, y int, from ScreenInfo, to ScreenInfo, enabled bool) (int, int) {
	if !enabled || from.Width <= 0 || from.Height <= 0 || to.Width <= 0 || to.Height <= 0 {
		return x, y
	}
	return x * to.Width / from.Width, y * to.Height / from.Height
}
