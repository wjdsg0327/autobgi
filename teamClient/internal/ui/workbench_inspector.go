package ui

import (
	"context"
	"fmt"
	"sync"

	"auto-bgi/teamClient/internal/gateway"
	s "github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
)

// renderInspector 在多选和单节点上下文之间切换，两种面板均独立滚动。
func (w *Workbench) renderInspector() {
	mygoui.Show(func() bool { return w.selected.Len() >= 2 || w.batch.Get() }, w.renderBatch, w.renderSingle)
}

// renderSingle 将摘要与分页内容分离，让日志独占剩余空间。
func (w *Workbench) renderSingle() {
	mygoui.Text("节点检查器").Style(s.FontSize(17), s.FontWeight(s.Bold))
	mygoui.Show(func() bool { return w.focused.Get() != "" }, func() {
		w.renderNodeSummary()
		mygoui.Segmented(w.inspectorTab, "快捷启动", "快捷键", "实时日志").FillEqually().Label("检查器分页")
		mygoui.TabPanels(w.inspectorTab, func() { w.inspectorScroll(w.renderCatalog) }, func() { w.inspectorScroll(w.renderHotkeys) }, w.renderLogs).Style(s.Width(s.Fill), s.Gap(8))
	}, func() {
		mygoui.Column().Style(cardStyle(), s.Padding(16), s.Gap(8)).Children(func() {
			mygoui.Text("等待选择节点").Style(s.FontWeight(s.Bold))
			mygoui.Text("选择节点后查看运行详情、快捷启动和实时日志。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// renderCatalog 以可收展分区承载动作，长目录不再挤占其他分页。
func (w *Workbench) renderCatalog() {
	w.actionSection("一条龙", func() []string { return w.catalog.Get().OneLongs }, func(name string) {
		id := w.focused.Peek()
		w.action(func(ctx context.Context) (gateway.ActionResult, error) { return w.service.StartOneLong(ctx, id, name) })
	})
	w.actionSection("配置组", func() []string { return w.catalog.Get().ScriptGroups }, func(name string) {
		id := w.focused.Peek()
		w.action(func(ctx context.Context) (gateway.ActionResult, error) {
			return w.service.StartScriptGroups(ctx, id, []string{name})
		})
	})
	w.renderWorkshop()
	mygoui.Collapsible("通用控制", mygoui.NewSignal(true), func() { w.renderQuickActions(w.singleQuick) }).Style(cardStyle(), s.Padding(8), s.Width(s.Fill))
}

// renderWorkshop 使用脚本编号作为稳定键，同名工坊脚本也能保留各自按钮。
func (w *Workbench) renderWorkshop() {
	mygoui.Collapsible("凯瑟琳工坊", mygoui.NewSignal(true), func() {
		mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
			mygoui.For(w.scripts, func(value gateway.ManagedScript) uint { return value.ID }, func(value gateway.ManagedScript) {
				mygoui.Button(value.Nickname).Style(chipStyle(), s.MinWidth(0), s.MaxWidth(264)).Tooltip(value.Nickname).OnClick(func() {
					id := w.focused.Peek()
					w.action(func(ctx context.Context) (gateway.ActionResult, error) {
						return w.service.QuickAction(ctx, id, "script", value.Nickname)
					})
				})
			})
		})
		mygoui.Show(func() bool { return len(w.scripts.Get()) == 0 }, func() { inspectorHint("暂无可用动作") })
	}).Style(cardStyle(), s.Padding(8), s.Width(s.Fill)).Label("折叠 凯瑟琳工坊")
}

// hotKeyButton 在界面捕获节点键，再异步触发远端快捷键。
func (w *Workbench) hotKeyButton(name, key string) {
	mygoui.Button("").Label("快捷键 "+name).Style(cardStyle(), s.Width(128), s.MinWidth(0), s.Padding(10), s.Gap(6), s.Direction(s.Vertical), s.Align(s.Start), s.Hover(s.Background(s.Palette.SurfaceHover))).Tooltip(name + " · " + key).Children(func() {
		mygoui.Text(name).Style(s.FontSize(12), s.MaxLines(2), s.Width(s.Fill))
		mygoui.Badge(key).Style(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Accent), s.FontSize(10), s.Radius(4))
	}).OnClick(func() {
		id := w.focused.Peek()
		w.job(func(ctx context.Context) {
			err := w.service.PressHotKey(ctx, id, key)
			w.post(func() {
				if err != nil {
					w.notice.Set(err.Error())
				} else {
					w.notice.Set("已触发快捷键：" + name)
				}
			})
		})
	})
}

// loadInspector 并发读取相互独立的目录，回投前再次核对聚焦节点。
func (w *Workbench) loadInspector(id string) {
	w.catalog.Set(gateway.Catalog{})
	w.hotkeys.Set(gateway.HotKeyCatalog{})
	w.scripts.Set(nil)
	if id == "" {
		return
	}
	w.job(func(ctx context.Context) {
		var waits sync.WaitGroup
		waits.Add(3)
		go func() {
			defer waits.Done()
			value, err := w.service.Catalog(ctx, id)
			w.post(func() {
				if w.focused.Peek() == id && err == nil {
					w.catalog.Set(value)
				}
			})
		}()
		go func() {
			defer waits.Done()
			value, err := w.service.HotKeys(ctx, id)
			w.post(func() {
				if w.focused.Peek() == id && err == nil {
					w.hotkeys.Set(value)
				}
			})
		}()
		go func() {
			defer waits.Done()
			value, err := w.service.ManagedScripts(ctx, id)
			w.post(func() {
				if w.focused.Peek() == id && err == nil {
					w.scripts.Set(value)
				}
			})
		}()
		waits.Wait()
	})
}

// action 将单节点执行结果以可读状态反馈给工作台。
func (w *Workbench) action(run func(context.Context) (gateway.ActionResult, error)) {
	w.job(func(ctx context.Context) {
		result, err := run(ctx)
		w.post(func() {
			if err != nil {
				w.notice.Set(err.Error())
			} else {
				w.notice.Set(actionStatus(result.Status) + "：" + result.Message)
			}
		})
	})
}

// singleQuick 捕获当前节点后调用统一的快捷动作服务。
func (w *Workbench) singleQuick(action string) {
	id := w.focused.Peek()
	w.action(func(ctx context.Context) (gateway.ActionResult, error) {
		return w.service.QuickAction(ctx, id, action, "")
	})
}

// renderQuickActions 把通用动作保持为可换行的小按钮组。
func (w *Workbench) renderQuickActions(run func(string)) {
	mygoui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
		for _, item := range []struct{ name, action string }{{"上线", "online"}, {"下线", "offline"}, {"关闭原神", "close-yuanshen"}, {"关闭 BGI", "close-bgi"}} {
			button := mygoui.Button(item.name).Style(chipStyle()).OnClick(func() { run(item.action) })
			if item.action == "close-yuanshen" || item.action == "close-bgi" {
				button.Style(dangerStyle())
			}
		}
	})
}

// renderBatch 展示共同能力与逐节点执行状态，不把单节点能力误标为全体可用。
func (w *Workbench) renderBatch() {
	mygoui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		mygoui.Text("批量调度").Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
		mygoui.Button("返回单节点").Style(compactButtonStyle()).OnClick(func() {
			w.batch.Set(false)
			if w.selected.PeekLen() >= 2 {
				w.selected.Clear()
			}
		})
	})
	w.inspectorScroll(func() {
		mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
			mygoui.Text("已选节点").Style(s.FontSize(12), s.FontWeight(s.Bold))
			mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				mygoui.For(w.selected.Keys, func(id string) string { return id }, func(id string) {
					mygoui.Badge(func() string { return w.node(id).DisplayName }).Style(s.MaxWidth(266), s.MinWidth(0), s.Padding(5, 8), s.Background(s.Palette.Accent.Alpha(.14)), s.TextColor(s.Palette.Accent), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.3))).Tooltip(func() string { return w.node(id).DisplayName })
				})
			})
			mygoui.Show(func() bool { return w.selected.Len() == 0 }, func() { inspectorHint("请先勾选需要调度的节点") })
			mygoui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				mygoui.Text(func() string {
					value := w.compatibility.Get()
					return fmt.Sprintf("读取能力 %d / %d", value.ReadableCount, value.Total)
				}).Style(s.FontSize(12), s.Grow(1), s.TextColor(s.Palette.TextMuted))
				mygoui.Button("重新读取").Style(compactButtonStyle()).OnClick(w.loadCompatibility)
			})
		})
		mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
			mygoui.Text("共同支持动作").Style(s.FontWeight(s.Bold), s.FontSize(13))
			mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				mygoui.For(w.commonActions, func(value gateway.CompatibleAction) string { return value.Kind + "\x00" + value.Name }, func(value gateway.CompatibleAction) {
					kind := "一条龙"
					if value.Kind == "script-groups/start" {
						kind = "配置组"
					}
					if value.Kind == "script" {
						kind = "工坊脚本"
					}
					mygoui.Button(kind+" · "+value.Name).Style(chipStyle(), s.MinWidth(0), s.MaxWidth(274)).Tooltip(kind + " · " + value.Name).OnClick(func() {
						request := gateway.BatchActionRequest{Kind: value.Kind, Name: value.Name}
						if value.Kind == "script-groups/start" {
							request.Names = []string{value.Name}
						}
						if value.Kind == "script" {
							request.Kind = "quick"
							request.Action = "script"
							request.Nickname = value.Name
						}
						w.batchAction(request)
					})
				})
			})
			mygoui.Show(func() bool { return len(w.commonActions()) == 0 }, func() { inspectorHint("尚无所有节点共同支持的动作") })
		})
		mygoui.Column().Style(cardStyle(), s.Width(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
			mygoui.Text("通用快捷控制").Style(s.FontSize(13), s.FontWeight(s.Bold))
			w.renderQuickActions(func(action string) { w.batchAction(gateway.BatchActionRequest{Kind: "quick", Action: action}) })
		})
		mygoui.Text("逐节点执行结果").Style(s.FontSize(13), s.FontWeight(s.Bold))
		mygoui.Show(func() bool { return w.results.Get() != nil }, func() {
			mygoui.Text(func() string {
				value := w.results.Get()
				return fmt.Sprintf("成功 %d · 忙碌 %d · 失败 %d · 未知 %d", value.SuccessCount, value.BusyCount, value.FailureCount, value.UnknownCount)
			}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			mygoui.For(func() []gateway.ActionResult { return w.results.Get().Results }, func(value gateway.ActionResult) string { return value.ConnectionID }, func(value gateway.ActionResult) {
				renderResultCard(value, false)
			})
		}, func() { inspectorHint("执行动作后在这里查看逐节点反馈") })
		mygoui.For(func() []gateway.ActionResult {
			values := []gateway.ActionResult{}
			for _, value := range w.compatibility.Get().Nodes {
				if value.Status != gateway.ActionStatusSuccess {
					values = append(values, value)
				}
			}
			return values
		}, func(value gateway.ActionResult) string { return value.ConnectionID }, func(value gateway.ActionResult) {
			renderResultCard(value, true)
		})
	})
}

// loadCompatibility 对当前选择快照查询，迟到结果不能覆盖新的选择集合。
func (w *Workbench) loadCompatibility() {
	ids := w.selected.PeekKeys()
	signature := w.selectionSignature()
	// 重新选择或重算能力后，旧批量动作可以继续完成，但其界面结果立即失效。
	w.batchGeneration++
	w.compatibility.Set(gateway.BatchCompatibility{Total: len(ids)})
	w.results.Set(nil)
	if len(ids) == 0 {
		return
	}
	w.job(func(ctx context.Context) {
		result, err := w.service.Compatibility(ctx, ids)
		w.post(func() {
			if w.selectionSignature() != signature {
				return
			}
			if err != nil {
				w.notice.Set(err.Error())
			} else {
				w.compatibility.Set(result)
			}
		})
	})
}

// batchAction 交由服务层有界并发执行，先显示逐节点等待状态再呈现汇总。
func (w *Workbench) batchAction(request gateway.BatchActionRequest) {
	request.ConnectionIDs = w.selected.PeekKeys()
	if len(request.ConnectionIDs) == 0 {
		w.notice.Set("请先选择节点")
		return
	}
	w.batchGeneration++
	generation, signature := w.batchGeneration, w.selectionSignature()
	pending := &gateway.BatchActionResponse{Total: len(request.ConnectionIDs), UnknownCount: len(request.ConnectionIDs)}
	for _, id := range request.ConnectionIDs {
		pending.Results = append(pending.Results, gateway.ActionResult{ConnectionID: id, DisplayName: w.node(id).DisplayName, Status: gateway.ActionStatusUnknown, Message: "正在执行…"})
	}
	w.results.Set(pending)
	w.job(func(ctx context.Context) {
		result, err := w.service.BatchAction(ctx, request)
		w.post(func() {
			// 同时核对选择快照和执行代次，防止较慢的旧批次覆盖新批次。
			if generation != w.batchGeneration || signature != w.selectionSignature() {
				return
			}
			if err != nil {
				w.notice.Set(err.Error())
			} else {
				w.results.Set(&result)
			}
		})
	})
}

// actionStatus 用中文呈现服务层的四种明确执行状态。
func actionStatus(status string) string {
	switch status {
	case gateway.ActionStatusSuccess:
		return "成功"
	case gateway.ActionStatusBusy:
		return "忙碌"
	case gateway.ActionStatusFailed:
		return "失败"
	default:
		return "未知"
	}
}
