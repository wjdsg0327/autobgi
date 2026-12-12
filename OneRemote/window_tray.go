package OneRemote

import (
	"context"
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

func StartWindowTray(report func(error)) func() {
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
			if available {
				if parent == nil {
					parent = systray.AddMenuItem("RDP 桌面", "打开本机 RDP 桌面墙与账号画面")
					wallItem = parent.AddSubMenuItem("本机桌面墙", "在一个窗口查看已有本机 RDP 画面")
					parentVisible = true
				}
				cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(wallItem.ClickedCh)})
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
					item := items[profile.ID]
					if item == nil {
						item = parent.AddSubMenuItem(profile.Name, "打开本机 RDP 小窗")
						items[profile.ID] = item
					} else {
						item.SetTitle(profile.Name)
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
