package ui

import (
	"context"
	"strings"

	"auto-bgi/teamClient/internal/store"
	"auto-bgi/teamProto"
	s "github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
)

// iceEditor 为每条服务保留独立输入信号，增删其他行不会丢失正在编辑的内容。
type iceEditor struct{ urls, username, credential *mygoui.Signal[string] }

// newICEEditor 不将 TURN 密码拼入任何普通文本，只交给掩码输入框。
func newICEEditor(value teamProto.ICEServerInfo) *iceEditor {
	return &iceEditor{mygoui.NewSignal(strings.Join(value.URLs, "\n")), mygoui.NewSignal(value.Username), mygoui.NewSignal(value.Credential)}
}

// loadICE 从受保护配置中读取可编辑快照。
func (w *Workbench) loadICE() {
	view, err := w.service.ICESettings()
	if err != nil {
		w.notice.Set(err.Error())
		return
	}
	w.iceDefault.Set(view.UseDefaultSTUN)
	rows := []*iceEditor{}
	for _, server := range view.CustomServers {
		rows = append(rows, newICEEditor(server))
	}
	w.iceRows.Set(rows)
}

// renderICE 使用原生输入和滚动容器承载 STUN、TURN 设置。
func (w *Workbench) renderICE() {
	mygoui.Text("ICE / P2P 设置").Style(s.FontSize(22), s.FontWeight(s.Bold))
	mygoui.Text("配置节点间的连接方式，保存后用于新建远控会话。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
		mygoui.Switch(w.iceDefault, "使用默认 STUN")
		mygoui.Text("TURN 凭据由当前 Windows 用户保护。").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	mygoui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		mygoui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 2, 4, 0)).Children(func() {
			mygoui.Show(func() bool { return len(w.iceRows.Get()) == 0 }, func() {
				mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(16), s.Gap(6)).Children(func() {
					mygoui.Text("尚未添加自定义服务").Style(s.FontSize(13), s.FontWeight(s.Bold))
					mygoui.Text("可添加 STUN 或 TURN 服务以改善跨网络连接。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})
			mygoui.For(w.iceRows, func(row *iceEditor) *iceEditor { return row }, func(row *iceEditor) {
				mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
					mygoui.Text("自定义 ICE Server").Style(s.FontSize(13), s.FontWeight(s.Bold))
					mygoui.TextArea(row.urls).Lines(2, 4).Placeholder("stun:example.com:3478\nturn:example.com:3478?transport=udp").Label("ICE 服务地址").Style(s.Width(s.Fill))
					mygoui.TextInput(row.username).Placeholder("TURN 用户名（可选）").Label("TURN 用户名").Style(s.Width(s.Fill))
					mygoui.TextInput(row.credential).Placeholder("TURN 凭据（可选）").Password(true).Label("TURN 凭据").Style(s.Width(s.Fill))
					mygoui.Button("移除服务").Style(compactButtonStyle(), dangerStyle()).OnClick(func() {
						rows := []*iceEditor{}
						for _, value := range w.iceRows.Peek() {
							if value != row {
								rows = append(rows, value)
							}
						}
						w.iceRows.Set(rows)
					})
				})
			})
		})
	})
	mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
		mygoui.Button("+ 添加 ICE Server").Style(compactButtonStyle()).OnClick(func() {
			rows := append([]*iceEditor(nil), w.iceRows.Peek()...)
			w.iceRows.Set(append(rows, newICEEditor(teamProto.ICEServerInfo{})))
		})
		mygoui.PrimaryButton("保存 ICE 设置").Style(compactButtonStyle()).OnClick(w.saveICE)
	})
}

// saveICE 先在界面线程捕获输入，再由后台执行加密与原子保存。
func (w *Workbench) saveICE() {
	config := store.ICEConfig{UseDefaultSTUN: w.iceDefault.Peek(), CustomServers: []teamProto.ICEServerInfo{}}
	for _, row := range w.iceRows.Peek() {
		urls := strings.FieldsFunc(row.urls.Peek(), func(char rune) bool { return char == '\n' || char == '\r' || char == ',' })
		for i := range urls {
			urls[i] = strings.TrimSpace(urls[i])
		}
		config.CustomServers = append(config.CustomServers, teamProto.ICEServerInfo{URLs: urls, Username: row.username.Peek(), Credential: row.credential.Peek()})
	}
	w.job(func(context.Context) {
		_, err := w.service.SaveICESettings(config)
		w.post(func() {
			if err != nil {
				w.notice.Set(err.Error())
			} else {
				w.notice.Set("ICE 设置已保存，将用于新建连接")
			}
		})
	})
}

// renderDialogs 构建节点编辑和删除确认的原生模态层。
func (w *Workbench) renderDialogs() {
	mygoui.DialogFor(w.edit, func(node *store.View, panel mygoui.Element) {
		panel.Style(cardStyle(), s.Width(480), s.MaxWidth(func() float32 { return max(280, w.ui.Size().Get().Width-48) }), s.Padding(20), s.Gap(10), s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, .35)})).Label("节点编辑弹窗")
		name, address, key := mygoui.NewSignal(node.DisplayName), mygoui.NewSignal(node.Address), mygoui.NewSignal("")
		enabled, saving, failure := mygoui.NewSignal(node.Enabled), mygoui.NewSignal(false), mygoui.NewSignal("")
		title := "添加节点"
		if node.ID != "" {
			title = "编辑节点"
		}
		mygoui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold))
		mygoui.TextInput(name).Placeholder("节点名称").Label("节点名称").Style(s.Width(s.Fill))
		mygoui.TextInput(address).Placeholder("http://192.168.1.10:8082").Label("节点根地址").Style(s.Width(s.Fill))
		mygoui.TextInput(key).Placeholder("API Key").Password(true).Label("API Key").Style(s.Width(s.Fill))
		if node.ID != "" {
			mygoui.Text("API Key 留空保持原密码。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		mygoui.Switch(enabled, "启用节点")
		mygoui.Text(failure).Style(s.TextColor(s.Palette.Danger))
		mygoui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			mygoui.Button("取消").Disabled(saving).OnClick(func() { w.edit.Set(nil) })
			mygoui.PrimaryButton("保存节点").Disabled(saving).OnClick(func() {
				if saving.Peek() {
					return
				}
				saving.Set(true)
				on := enabled.Peek()
				input := store.Input{DisplayName: name.Peek(), Address: address.Peek(), APIKey: key.Peek(), Enabled: &on}
				w.job(func(context.Context) {
					var view store.View
					var err error
					if node.ID == "" {
						view, err = w.service.CreateNode(input)
					} else {
						view, err = w.service.UpdateNode(node.ID, input)
					}
					w.post(func() {
						// 保存成功始终从本地存储重载，即使弹窗已经因其他界面操作卸载。
						if err == nil {
							w.reloadNodes()
						}
						if w.edit.Peek() != node {
							return
						}
						saving.Set(false)
						if err != nil {
							failure.Set(err.Error())
							return
						}
						key.Set("")
						w.focused.Set(view.ID)
						w.edit.Set(nil)
						w.notice.Set("节点已保存")
					})
				})
			})
		})
	})
	mygoui.DialogFor(w.deleting, func(node *store.View, panel mygoui.Element) {
		panel.Style(cardStyle(), s.Width(430), s.MaxWidth(func() float32 { return max(280, w.ui.Size().Get().Width-48) }), s.Padding(20), s.Gap(12), s.BorderColor(s.Palette.Danger.Alpha(.4)), s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, .35)})).Label("删除节点确认")
		mygoui.Text("确认删除节点？").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
		mygoui.Text(node.DisplayName).Style(s.FontWeight(s.Bold))
		mygoui.Text("删除本地连接配置，并停止当前节点的预览与日志。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		mygoui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			mygoui.Button("保留节点").OnClick(func() { w.deleting.Set(nil) })
			mygoui.PrimaryButton("确认删除").Style(dangerStyle(), s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")), s.Hover(s.Background(s.Palette.Danger.Alpha(.85)), s.TextColor(s.Hex("#ffffff"))), s.Pressed(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))).OnClick(func() {
				w.stopPreview(node.ID)
				if w.focused.Peek() == node.ID {
					w.focused.Set("")
					w.logEnabled.Set(false)
				}
				w.job(func(context.Context) {
					err := w.service.DeleteNode(node.ID)
					w.post(func() {
						if err != nil {
							w.notice.Set(err.Error())
						} else {
							w.reloadNodes()
							w.deleting.Set(nil)
							w.notice.Set("节点已删除")
						}
					})
				})
			})
		})
	})
}
