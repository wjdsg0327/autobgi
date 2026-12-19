package OneRemote

import (
	"context"
	"fmt"
	"reflect"

	"auto-bgi/autoLog"
	"github.com/getlantern/systray"
)

var windowProfileChanges = make(chan struct{}, 1)

func notifyWindowProfiles() {
	select {
	case windowProfileChanges <- struct{}{}:
	default:
	}
}

func StartWindowTray(report func(error), onSummary func(string)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		items := make(map[string]*systray.MenuItem)
		visible := make(map[string]bool)
		var parent *systray.MenuItem
		var wallItem *systray.MenuItem
		parentVisible := false
		for ctx.Err() == nil {
			cases := []reflect.SelectCase{
				{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(ctx.Done())},
				{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(windowProfileChanges)},
			}
			var ids []string
			active := make(map[string]bool)
			prefs, _ := defaultManager.preferences.snapshot()
			available := checkEmbeddedProfileMode() == nil
			// 读取托管会话快照，汇总托盘父菜单需要显示的状态数量。
			statuses := defaultManager.statusSnapshot()
			connected, starting, failed := 0, 0, 0
			for _, status := range statuses {
				switch status.State {
				case SessionConnected:
					connected++
				case SessionStarting, SessionReconnecting:
					starting++
				case SessionFailed:
					failed++
				}
			}
			var summary, parentTitle string
			switch {
			case connected > 0 && starting > 0:
				parentTitle = fmt.Sprintf("RDP 桌面（已连接 %d · 连接中 %d）", connected, starting)
				summary = fmt.Sprintf("RDP: 已连接 %d · 连接中 %d", connected, starting)
			case connected > 0:
				parentTitle = fmt.Sprintf("RDP 桌面（已连接 %d）", connected)
				summary = fmt.Sprintf("RDP: 已连接 %d", connected)
			case starting > 0:
				parentTitle = fmt.Sprintf("RDP 桌面（连接中 %d）", starting)
				summary = fmt.Sprintf("RDP: 连接中 %d", starting)
			case failed > 0:
				parentTitle = fmt.Sprintf("RDP 桌面（异常 %d）", failed)
				summary = fmt.Sprintf("RDP: 异常 %d", failed)
			default:
				parentTitle = "RDP 桌面（未启动）"
				summary = "RDP: 未启动"
			}
			if available {
				if parent == nil {
					parent = systray.AddMenuItem(parentTitle, "打开本机 RDP 桌面墙与账号画面")
					wallItem = parent.AddSubMenuItem("本机桌面墙", "在一个窗口查看已有本机 RDP 画面")
					parentVisible = true
				} else {
					parent.SetTitle(parentTitle)
				}
				cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(wallItem.ClickedCh)})
			}
			if onSummary != nil {
				if available {
					onSummary(summary)
				} else {
					onSummary("")
				}
			}
			if len(prefs) > 0 && available {
				profiles, err := defaultProfileStore.List()
				if err != nil {
					autoLog.Sugar.Warnf("读取托盘 RDP 档案失败: %v", err)
				}
				for _, profile := range profiles {
					if _, enabled := prefs[profile.ID]; !enabled {
						continue
					}
					active[profile.ID] = true
					// 为每个本机档案生成简洁的中文连接状态标签。
					stateText := "未启动"
					if status, ok := statuses[profile.ID]; ok {
						switch status.State {
						case SessionConnected:
							stateText = "已连接"
						case SessionStarting:
							stateText = "连接中"
						case SessionReconnecting:
							stateText = "重连中"
						case SessionFailed:
							if status.CircuitOpen {
								stateText = "已熔断"
							} else {
								stateText = "连接失败"
							}
						}
					}
					title := fmt.Sprintf("%s（%s）", profile.Name, stateText)
					item := items[profile.ID]
					if item == nil {
						item = parent.AddSubMenuItem(title, "打开本机 RDP 小窗")
						items[profile.ID] = item
					} else {
						item.SetTitle(title)
						if !visible[profile.ID] {
							item.Show()
						}
					}
					cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(item.ClickedCh)})
					ids = append(ids, profile.ID)
				}
			}
			for id := range visible {
				if !active[id] {
					items[id].Hide()
				}
			}
			visible = active
			if parent != nil && parentVisible != available {
				parentVisible = available
				if parentVisible {
					parent.Show()
				} else {
					parent.Hide()
				}
			}
			for {
				selected, _, _ := reflect.Select(cases)
				if selected == 0 {
					return
				}
				if selected == 1 {
					break
				}
				if selected == 2 {
					go func() {
						if err := OpenNativeDesktopWall(""); err != nil && ctx.Err() == nil {
							report(err)
						}
					}()
					continue
				}
				go func(id string) {
					if err := openNativeProfile(id); err != nil && ctx.Err() == nil {
						report(err)
					}
				}(ids[selected-3])
			}
		}
	}()
	return cancel
}
