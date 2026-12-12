package ui

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
)

// 工作台在画布、面板、卡片和控件之间保留独立明度，浅色主题沿用同样的层次。
var (
	workbenchPanel   = s.LightDark(s.Hex("#f1f5fa"), s.Hex("#111723"))
	workbenchCard    = s.LightDark(s.Hex("#ffffff"), s.Hex("#161e2e"))
	workbenchPreview = s.Hex("#070a10")
)

// workbenchTheme 集中定义语义颜色，原生控件继续使用框架的主题令牌。
func workbenchTheme(dark bool) *mygoui.Theme {
	theme := mygoui.LightTheme()
	if dark {
		theme = mygoui.DarkTheme()
		theme.Background = s.Hex("#0b0f17")
		theme.Surface = s.Hex("#1d273b")
		theme.SurfaceHover = s.Hex("#24314a")
		theme.SurfacePressed = s.Hex("#2b3b57")
		theme.Border = s.Hex("#263248")
		theme.BorderStrong = s.Hex("#364663")
		theme.Text = s.Hex("#eef2ff")
		theme.TextMuted = s.Hex("#94a3b8")
	} else {
		theme.Background = s.Hex("#e8eef6")
		theme.Surface = s.Hex("#f8fafc")
		theme.SurfaceHover = s.Hex("#e2eaf5")
		theme.SurfacePressed = s.Hex("#d6e2f3")
		theme.Border = s.Hex("#c3cfe0")
		theme.BorderStrong = s.Hex("#8395af")
		theme.Text = s.Hex("#142139")
		theme.TextMuted = s.Hex("#52647e")
	}
	theme.Accent = s.Hex("#3b82f6")
	theme.AccentHover = s.Hex("#60a5fa")
	theme.AccentPressed = s.Hex("#2563eb")
	theme.AccentText = s.Hex("#ffffff")
	theme.Success = s.LightDark(s.Hex("#15803d"), s.Hex("#22c55e"))
	theme.Warning = s.LightDark(s.Hex("#a16207"), s.Hex("#f59e0b"))
	theme.Danger = s.LightDark(s.Hex("#dc2626"), s.Hex("#ef4444"))
	theme.Radius, theme.FontSize = 8, 13
	theme.Scrollbar = s.LightDark(s.Hex("#a8b6cb"), s.Hex("#364663"))
	return theme
}

// cardStyle 为所有业务面板提供一致的细描边和圆角。
func cardStyle() s.Attr {
	return s.Of(s.Background(workbenchCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.BorderStyle(s.Solid), s.Radius(12))
}

// compactButtonStyle 固定小操作的尺寸，避免卡片末行换行。
func compactButtonStyle() s.Attr {
	return s.Of(s.Height(30), s.Padding(5, 8), s.FontSize(12), s.Radius(6))
}

// chipStyle 让长目录以可换行胶囊排列，悬浮时加强明度和边界。
func chipStyle() s.Attr {
	return s.Of(s.Padding(5, 9), s.FontSize(12), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)))
}

// dangerStyle 用柔和红色边界区分有破坏性的动作。
func dangerStyle() s.Attr {
	return s.Of(s.TextColor(s.Palette.Danger), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.4)),
		s.Background(s.Palette.Danger.Alpha(0.08)), s.Hover(s.Background(s.Palette.Danger.Alpha(0.18))))
}

// statusColor 将节点状态映射到主题语义色，待检测保持低调。
func statusColor(status string) s.Color {
	switch statusName(status) {
	case "在线":
		return s.Palette.Success
	case "离线":
		return s.Palette.TextMuted
	case "鉴权失败":
		return s.Palette.Danger
	default:
		return s.Palette.Warning
	}
}

// nodeStatusBadge 用相同的状态来源更新文字、前景和胶囊底色。
func (w *Workbench) nodeStatusBadge(id string) {
	mygoui.Badge(func() string { return "● " + statusName(w.node(id).ConnectionStatus) }).Style(s.Padding(3, 7), s.Dynamic(func() s.Attr {
		color := statusColor(w.node(id).ConnectionStatus)
		return s.Of(s.TextColor(color), s.Background(color.Alpha(0.12)))
	}))
}

// SetIcon 只在挂载前接收入口已解码的轻量图标，避免重绘时反复解码。
func (w *Workbench) SetIcon(icon *mygoui.Bitmap) { w.icon = icon }

// toggleTheme 同步系统标题栏，并用短颜色插值完成控件主题过渡。
func (w *Workbench) toggleTheme() {
	w.dark.Set(!w.dark.Peek())
	if w.dark.Peek() {
		mygo.Theme.SetSource(mygo.ThemeDark)
	} else {
		mygo.Theme.SetSource(mygo.ThemeLight)
	}
	w.themeGeneration++
	generation := w.themeGeneration
	from, target := *w.ui.Theme(), workbenchTheme(w.dark.Peek())
	for step := 1; step <= 10; step++ {
		w.ui.After(time.Duration(step)*16*time.Millisecond, func() {
			if generation != w.themeGeneration || w.closed.Load() {
				return
			}
			mixed := *target
			mix := float32(step) / 10
			mixed.Background = from.Background.Mix(target.Background, mix)
			mixed.Surface = from.Surface.Mix(target.Surface, mix)
			mixed.SurfaceHover = from.SurfaceHover.Mix(target.SurfaceHover, mix)
			mixed.SurfacePressed = from.SurfacePressed.Mix(target.SurfacePressed, mix)
			mixed.Text = from.Text.Mix(target.Text, mix)
			mixed.TextMuted = from.TextMuted.Mix(target.TextMuted, mix)
			mixed.Border = from.Border.Mix(target.Border, mix)
			mixed.BorderStrong = from.BorderStrong.Mix(target.BorderStrong, mix)
			w.ui.SetTheme(&mixed)
		})
	}
}
