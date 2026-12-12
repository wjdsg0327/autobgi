package ui

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	s "github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
)

// renderNodes 将搜索筛选和轻操作压缩为两行，剩余空间全部交给节点视口。
func (w *Workbench) renderNodes() {
	w.renderNodeToolbar()
	mygoui.Show(func() bool { return len(w.visibleIDs()) == 0 }, func() {
		mygoui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(12)).Children(func() {
			mygoui.Text("暂无匹配节点").Style(s.FontSize(18), s.FontWeight(s.Bold))
			mygoui.Text("添加节点或调整搜索与状态筛选。").Style(s.TextColor(s.Palette.TextMuted))
		})
	}, func() { mygoui.Show(w.list, w.renderList, w.renderGrid) })
}

// renderNodeToolbar 使用真正的搜索与分段控件，窄屏也维持同样两行。
func (w *Workbench) renderNodeToolbar() {
	filters := []string{"全部", "在线", "离线", "已选"}
	filterIndex, viewIndex := mygoui.NewSignal(0), mygoui.NewSignal(0)
	for i, name := range filters {
		if w.filter.Peek() == name {
			filterIndex.Set(i)
		}
	}
	if w.list.Peek() {
		viewIndex.Set(1)
	}
	mygoui.Watch(filterIndex.Get, func(index, _ int) { w.filter.Set(filters[index]) })
	mygoui.Watch(w.filter.Get, func(value, _ string) {
		for i, name := range filters {
			if value == name {
				filterIndex.Set(i)
			}
		}
	})
	mygoui.Watch(viewIndex.Get, func(index, _ int) { w.list.Set(index == 1) })
	mygoui.Watch(w.list.Get, func(value, _ bool) {
		if value {
			viewIndex.Set(1)
		} else {
			viewIndex.Set(0)
		}
	})
	mygoui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Label("节点筛选工具栏").Children(func() {
		mygoui.SearchField(w.search).Placeholder("搜索名称、地址或系统名").Label("搜索节点").Style(s.Width(0), s.Grow(1), s.MinWidth(90), s.Height(34), s.FontSize(12))
		choices := mygoui.Segmented(filterIndex, filters...)
		choices.Label("节点状态筛选").Style(s.Height(34))
		for i := range filters {
			choices.Choice(i).Style(s.Padding(4, 7), s.FontSize(12))
		}
		views := mygoui.Segmented(viewIndex, "网格", "列表")
		views.Label("节点视图切换").Style(s.Height(34))
		for i := 0; i < 2; i++ {
			views.Choice(i).Style(s.Padding(4, 7), s.FontSize(12))
		}
	})
	mygoui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Height(32)).Label("节点轻操作条").Children(func() {
		mygoui.Badge(func() string { return fmt.Sprintf("%d 节点 · 已选 %d", len(w.visibleIDs()), w.selected.Len()) }).Style(s.Background(workbenchPanel), s.TextColor(s.Palette.TextMuted), s.Padding(4, 7))
		mygoui.Button("全选").Style(compactButtonStyle(), s.Background(s.Transparent), s.BorderColor(s.Transparent)).OnClick(func() { w.selected.Replace(w.visibleIDs()...) })
		mygoui.Button("清空").Style(compactButtonStyle(), s.Background(s.Transparent), s.BorderColor(s.Transparent)).OnClick(func() { w.selected.Clear(); w.batch.Set(false) })
		mygoui.Spacer()
		mygoui.Switch(w.live, "实时预览").Style(s.FontSize(12))
		mygoui.Button("批量调度").Style(compactButtonStyle(), s.Dynamic(func() s.Attr {
			if w.selected.Len() >= 2 {
				return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.BorderColor(s.Palette.Accent))
			}
			return s.Attr{}
		})).OnClick(func() { w.batch.Set(true); w.loadCompatibility() })
	})
}

// renderGrid 按视口宽度重建虚拟网格，其他信号更新复用节点卡片。
func (w *Workbench) renderGrid() {
	mygoui.DynamicOn(func() int { return int(w.ui.Size().Get().Width) }, func(width int) { w.renderGridAtWidth(float32(width)) })
}

// renderGridAtWidth 精确扣除侧栏、检查器和内边距，按预览比例计算卡片高度。
func (w *Workbench) renderGridAtWidth(width float32) {
	inspector := float32(350)
	if width < 1250 {
		inspector = 340
	}
	available := max(240, width-216-inspector-32)
	columns := max(1, int((available+12)/(300+12)))
	cardWidth := (available - float32(columns-1)*12) / float32(columns)
	cardHeight := float32(212) + (cardWidth-26)*9/16
	mygoui.GridView(w.visibleIDs, func(id string) string { return id }, func(id string, row mygoui.ListRow) {
		// 虚拟容器原有内边距必须清零，卡片尺寸才与16:9画布计算一致。
		row.Element().Style(s.Padding(0), s.Align(s.Stretch)).OnClick(func() { w.focused.Set(id) })
		mygoui.OnCleanup(func() { w.stopPreview(id) })
		mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8), s.Dynamic(func() s.Attr {
			if w.focused.Get() == id {
				return s.BorderColor(s.Palette.Accent)
			}
			return s.BorderColor(s.Palette.Border)
		})).Label("节点卡片 " + id).Children(func() {
			w.renderNodeHeader(id)
			w.renderPreview(id)
			mygoui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Height(30), s.NoShrink(true)).Children(func() {
				mygoui.Text(func() string { return maskedAddress(w.node(id).Address) }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(func() string { return maskedAddress(w.node(id).Address) })
				mygoui.Text(func() string {
					if name := w.node(id).SystemName; name != "" {
						return name
					}
					return "系统信息待检测"
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			w.renderTaskState(id)
			mygoui.Spacer()
			w.renderNodeActions(id)
		})
	}).CellSize(300, cardHeight).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(12), s.Padding(0)).Label("网格卡片视口")
}

// renderPreview 将截图和实时开关收纳在画布右下角，空画面保留居中入口。
func (w *Workbench) renderPreview(id string) {
	thumb := w.thumb(id)
	mygoui.Box().Style(s.Width(s.Fill), s.AspectRatio(16.0/9), s.NoShrink(true), s.Background(workbenchPreview), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip)).Label("节点预览画布 " + id).Children(func() {
		mygoui.Show(thumb.available, func() { mygoui.Image(thumb.bitmap).Fit(mygoui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)) }, func() {
			mygoui.Column().Style(s.Height(s.Fill), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(8)).Children(func() {
				mygoui.Text("尚无预览画面").Style(s.FontSize(11), s.TextColor(s.Hex("#94a3b8")))
				mygoui.Button("单次截图").Style(compactButtonStyle(), s.Background(s.Hex("#1d273b")), s.TextColor(s.Hex("#eef2ff")), s.BorderColor(s.Hex("#364663"))).Label("单次截图 " + id).OnClick(func() { w.screenshot(id) })
			})
		})
		mygoui.Row().Style(s.Position(s.Absolute), s.Right(6), s.Bottom(6), s.Gap(4), s.Padding(4), s.Radius(6), s.Background(s.RGBA(7, 10, 16, 0.84))).Children(func() {
			mygoui.Show(thumb.available, func() {
				mygoui.Button("截图").Style(previewButtonStyle()).Label("截图 " + id).OnClick(func() { w.screenshot(id) })
			})
			mygoui.Button(func() string {
				if thumb.active.Get() {
					return "停止"
				}
				return "实时"
			}).Style(previewButtonStyle()).Label("切换预览 " + id).OnClick(func() {
				if thumb.active.Peek() {
					w.stopPreview(id)
				} else {
					w.live.Set(true)
					w.startPreview(id)
				}
			})
		})
	})
}

// previewButtonStyle 固定画布控件的暗色半透明外观，保持画面主体清楚。
func previewButtonStyle() s.Attr {
	return s.Of(s.Height(23), s.Padding(2, 7), s.FontSize(10), s.Background(s.Transparent), s.TextColor(s.Hex("#dbeafe")), s.BorderColor(s.Hex("#364663")), s.Hover(s.Background(s.Hex("#24314a"))))
}

// renderNodeHeader 用两行固定高度容纳状态、开关和最多两行长中文名称。
func (w *Workbench) renderNodeHeader(id string) {
	mygoui.Column().Style(s.Width(s.Fill), s.Height(68), s.Gap(4), s.NoShrink(true)).Children(func() {
		mygoui.Row().Style(s.Width(s.Fill), s.Height(24), s.Gap(7), s.Align(s.Center)).Children(func() {
			w.nodeCheckbox(id)
			w.nodeStatusBadge(id)
			mygoui.Spacer()
			enabled := mygoui.NewSignal(w.node(id).Enabled)
			mygoui.Watch(func() bool { return w.node(id).Enabled }, func(value, _ bool) { enabled.Set(value) })
			mygoui.Switch(enabled, "启用").Style(s.FontSize(11)).Label("启用节点 " + id).OnChange(func() {
				value := enabled.Peek()
				if !value {
					w.stopPreview(id)
				}
				w.job(func(context.Context) {
					node, err := w.service.SetNodeEnabled(id, value)
					w.post(func() {
						if err != nil {
							enabled.Set(!value)
							w.notice.Set(err.Error())
						} else {
							w.replaceNode(node)
						}
					})
				})
			})
		})
		mygoui.Text(func() string { return w.node(id).DisplayName }).Style(s.Width(s.Fill), s.Height(40), s.MaxLines(2), s.FontSize(15), s.FontWeight(s.Bold)).Tooltip(func() string { return w.node(id).DisplayName })
	})
}

// nodeCheckbox 在网格和列表共用选择同步，点击时同时聚焦检查器。
func (w *Workbench) nodeCheckbox(id string) {
	chosen := mygoui.NewSignal(w.selected.PeekHas(id))
	mygoui.Watch(func() bool { return w.selected.Has(id) }, func(value, _ bool) { chosen.Set(value) })
	mygoui.Checkbox(chosen, "").Label("选择节点 " + id).OnChange(func() { w.selected.Set(id, chosen.Peek()); w.focused.Set(id) })
}

// renderTaskState 以单行显示运行进度，空闲时保留明确的待命状态。
func (w *Workbench) renderTaskState(id string) {
	mygoui.Text(func() string {
		value := w.runtime.Get()[id]
		if runtimeText(value) == "暂无运行任务" {
			return "空闲待命"
		}
		return "● " + runtimeText(value)
	}).Style(s.SingleLine(true), s.FontSize(11), s.Height(18), s.Dynamic(func() s.Attr {
		if runtimeText(w.runtime.Get()[id]) != "暂无运行任务" {
			return s.TextColor(s.Palette.Success)
		}
		return s.TextColor(s.Palette.TextMuted)
	})).Tooltip(func() string { return runtimeText(w.runtime.Get()[id]) })
}

// renderNodeActions 只保留单行主操作，预览入口不再占据卡片底部。
func (w *Workbench) renderNodeActions(id string) {
	mygoui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Height(30), s.NoShrink(true)).Label("节点主操作 " + id).Children(func() {
		mygoui.PrimaryButton("远程控制").Style(compactButtonStyle(), s.Grow(1), s.MinWidth(76)).Label("远程控制 " + id).OnClick(func() { w.openRemote(id) })
		w.nodeCheckButton(id)
		w.nodeEditButton(id)
		mygoui.Button("删除").Style(compactButtonStyle(), s.Padding(5, 6), s.TextColor(s.Palette.Danger), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Hover(s.Background(s.Palette.Danger.Alpha(0.12)))).Label("删除 " + id).OnClick(func() { value := w.node(id); w.deleting.Set(&value) })
	})
}

// nodeCheckButton 保留检测任务原有的并发登记与取消路径。
func (w *Workbench) nodeCheckButton(id string) {
	mygoui.Button("检测").Style(compactButtonStyle(), s.Padding(5, 6)).Label("检测 " + id).OnClick(func() { w.job(func(ctx context.Context) { w.checkNode(ctx, id) }) })
}

// nodeEditButton 在点击时捕获最新公开快照。
func (w *Workbench) nodeEditButton(id string) {
	mygoui.Button("编辑").Style(compactButtonStyle(), s.Padding(5, 6)).Label("编辑 " + id).OnClick(func() { value := w.node(id); w.edit.Set(&value) })
}

// renderList 用72像素行卡保留横向操作，长名称通过两行和完整悬浮提示展示。
func (w *Workbench) renderList() {
	mygoui.List(w.visibleIDs, func(id string) string { return id }, func(id string, row mygoui.ListRow) {
		row.Element().Style(s.Padding(0)).OnClick(func() { w.focused.Set(id) })
		mygoui.Row().Style(cardStyle(), s.Radius(10), s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Gap(6), s.Align(s.Center), s.Dynamic(func() s.Attr {
			if w.focused.Get() == id {
				return s.BorderColor(s.Palette.Accent)
			}
			return s.BorderColor(s.Palette.Border)
		})).Label("节点列表行 " + id).Children(func() {
			w.nodeCheckbox(id)
			mygoui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(func() s.Color { return statusColor(w.node(id).ConnectionStatus) })).Tooltip(func() string { return statusName(w.node(id).ConnectionStatus) })
			mygoui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(80), s.Gap(3)).Children(func() {
				mygoui.Text(func() string { return w.node(id).DisplayName }).Style(s.MaxLines(2), s.FontSize(12), s.FontWeight(s.Bold)).Tooltip(func() string { return w.node(id).DisplayName })
				mygoui.Text(func() string { return maskedAddress(w.node(id).Address) }).Style(s.SingleLine(true), s.FontSize(10), s.TextColor(s.Palette.TextMuted)).Tooltip(func() string { return maskedAddress(w.node(id).Address) })
			})
			mygoui.Badge(func() string {
				if runtimeText(w.runtime.Get()[id]) == "暂无运行任务" {
					return "空闲"
				}
				return "● 运行中"
			}).Style(s.Padding(3, 6), s.TextColor(s.Palette.Success), s.Background(s.Palette.Success.Alpha(0.10))).Tooltip(func() string { return runtimeText(w.runtime.Get()[id]) })
			w.nodeCheckButton(id)
			w.nodeEditButton(id)
			mygoui.PrimaryButton("远程控制").Style(compactButtonStyle()).Label("远程控制 " + id).OnClick(func() { w.openRemote(id) })
		})
	}).RowHeight(72).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(8)).Label("紧凑列表视口")
}

// openRemote 只传公开节点信息，具体会话与凭据由远控管理器负责。
func (w *Workbench) openRemote(id string) {
	if w.remote == nil {
		return
	}
	if err := w.remote(id, w.node(id).DisplayName); err != nil {
		w.notice.Set(err.Error())
	}
}

// maskedAddress 移除地址中的用户信息和查询参数，避免显示意外携带的敏感内容。
func maskedAddress(address string) string {
	value, err := url.Parse(address)
	if err != nil {
		return "地址不可用"
	}
	value.User, value.RawQuery, value.Fragment = nil, "", ""
	return strings.TrimSuffix(value.String(), "/")
}
