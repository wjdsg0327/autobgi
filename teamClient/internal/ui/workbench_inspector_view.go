package ui

import (
	"strings"

	"auto-bgi/teamClient/internal/gateway"
	s "github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
)

// inspectorScroll 让动作目录独立滚动，摘要、分页与日志终端不互相挤占。
func (w *Workbench) inspectorScroll(render func()) {
	mygoui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		mygoui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 2, 4, 0)).Children(render)
	})
}

// renderNodeSummary 用固定两列字段替代多行拼接，长值可悬停查看完整内容。
func (w *Workbench) renderNodeSummary() {
	mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(9), s.NoShrink(true)).Label("节点摘要卡").Children(func() {
		mygoui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			mygoui.Text(func() string { return w.node(w.focused.Get()).DisplayName }).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(16), s.FontWeight(s.Bold), s.MaxLines(2)).Tooltip(func() string { return w.node(w.focused.Get()).DisplayName })
			mygoui.Button("刷新").Style(compactButtonStyle()).Label("刷新节点详情").OnClick(func() { w.loadInspector(w.focused.Peek()) })
		})
		mygoui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			mygoui.Badge(func() string { return "● " + statusName(w.node(w.focused.Get()).ConnectionStatus) }).Style(s.Padding(3, 8), s.TextColor(func() s.Color { return inspectorStatusColor(w.node(w.focused.Get()).ConnectionStatus) }), s.Background(func() s.Color { return inspectorStatusColor(w.node(w.focused.Get()).ConnectionStatus).Alpha(.13) }))
			mygoui.Text(func() string { return w.node(w.focused.Get()).SystemName }).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(11), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
		})
		mygoui.Text(func() string { return maskedAddress(w.node(w.focused.Get()).Address) }).Style(s.Width(s.Fill), s.FontSize(11), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(func() string { return maskedAddress(w.node(w.focused.Get()).Address) })
		for row := 0; row < 3; row++ {
			mygoui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for column := 0; column < 2; column++ {
					field := row*2 + column
					w.summaryField(field)
				}
			})
		}
	})
}

// summaryField 保持标题和值在两列中对齐，未上报字段使用统一占位。
func (w *Workbench) summaryField(field int) {
	labels := []string{"Config", "一条龙", "当前脚本", "进度", "管理员", "预计结束"}
	value := func() string {
		runtime := w.runtime.Get()[w.focused.Get()]
		values := []string{runtime.Group, runtime.Line, runtime.ScriptName, strings.TrimSpace(runtime.Progress + " " + runtime.JSProgress), "未知", runtime.ExpectedToEnd}
		if runtime.IsAdmin != nil {
			values[4] = "否"
			if *runtime.IsAdmin {
				values[4] = "是"
			}
		}
		if strings.TrimSpace(values[field]) == "" {
			return "—"
		}
		return values[field]
	}
	mygoui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Padding(6, 8), s.Gap(3), s.Radius(6), s.Background(workbenchPanel)).Children(func() {
		mygoui.Text(labels[field]).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		mygoui.Text(value).Style(s.FontSize(12), s.SingleLine(true), s.Width(s.Fill), s.MinWidth(0)).Tooltip(value)
	})
}

// inspectorStatusColor 让摘要徽章与节点实际连通状态使用同一语义。
func inspectorStatusColor(status string) s.Color {
	switch status {
	case gateway.ConnectionStatusOnline:
		return s.Palette.Success
	case gateway.ConnectionStatusAuthFailed:
		return s.Palette.Danger
	case gateway.ConnectionStatusOffline:
		return s.Palette.TextMuted
	default:
		return s.Palette.Warning
	}
}

// inspectorHint 将空目录提示压缩为辅助文字，避免占用大量垂直空间。
func inspectorHint(text string) {
	mygoui.Text(text).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
}

// actionSection 在原生折叠容器内生成可换行芯片，保持每个动作的原有调用路径。
func (w *Workbench) actionSection(title string, names func() []string, run func(string)) {
	mygoui.Collapsible(title, mygoui.NewSignal(true), func() {
		mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
			mygoui.For(names, func(name string) string { return name }, func(name string) {
				mygoui.Button(name).Style(chipStyle(), s.MinWidth(0), s.MaxWidth(264)).Tooltip(name).OnClick(func() { run(name) })
			})
		})
		mygoui.Show(func() bool { return len(names()) == 0 }, func() { inspectorHint("暂无可用动作") })
	}).Style(cardStyle(), s.Padding(8), s.Width(s.Fill)).Label("折叠 " + title)
}

// renderHotkeys 把系统和自定义快捷键做成双列按键卡，键位有独立角标。
func (w *Workbench) renderHotkeys() {
	mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
		mygoui.Text("系统快捷键").Style(s.FontSize(13), s.FontWeight(s.Bold))
		mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			mygoui.For(func() []gateway.HotKeyItem { return w.hotkeys.Get().System }, func(value gateway.HotKeyItem) string { return value.Name + value.Key }, func(value gateway.HotKeyItem) { w.hotKeyButton(value.Name, value.Key) })
		})
		mygoui.Show(func() bool { return len(w.hotkeys.Get().System) == 0 }, func() { inspectorHint("暂无系统快捷键") })
	})
	mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
		mygoui.Text("自定义快捷键").Style(s.FontSize(13), s.FontWeight(s.Bold))
		mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			mygoui.For(func() []gateway.UserHotKeyItem { return w.hotkeys.Get().Custom }, func(value gateway.UserHotKeyItem) uint { return value.ID }, func(value gateway.UserHotKeyItem) { w.hotKeyButton(value.Name, value.Key) })
		})
		mygoui.Show(func() bool { return len(w.hotkeys.Get().Custom) == 0 }, func() { inspectorHint("暂无自定义快捷键") })
	})
}

// commonActions 只返回所有已选节点均支持的动作，不改变共同能力判定规则。
func (w *Workbench) commonActions() []gateway.CompatibleAction {
	values := []gateway.CompatibleAction{}
	for _, value := range w.compatibility.Get().Actions {
		if value.All {
			values = append(values, value)
		}
	}
	return values
}

// resultColor 将服务层执行结果映射到成功、忙碌、失败和未知四色标记。
func resultColor(status string) s.Color {
	switch status {
	case gateway.ActionStatusSuccess:
		return s.Palette.Success
	case gateway.ActionStatusBusy:
		return s.Palette.Warning
	case gateway.ActionStatusFailed:
		return s.Palette.Danger
	default:
		return s.Palette.TextMuted
	}
}

// renderResultCard 将逐节点反馈独立成卡，读取失败与执行结果保持可区分。
func renderResultCard(value gateway.ActionResult, capability bool) {
	color := resultColor(value.Status)
	mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(10), s.Gap(6), s.BorderColor(color.Alpha(.4))).Children(func() {
		mygoui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			mygoui.Text(value.DisplayName).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Bold), s.MaxLines(2)).Tooltip(value.DisplayName)
			mygoui.Badge(actionStatus(value.Status)).Style(s.TextColor(color), s.Background(color.Alpha(.12)), s.Padding(3, 7))
		})
		message := value.Message
		if capability {
			message = "能力读取：" + message
		}
		mygoui.Text(message).Style(s.Width(s.Fill), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}
