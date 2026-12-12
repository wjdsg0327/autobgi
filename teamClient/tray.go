package main

import (
	"github.com/egoist/mygo"
)

// newDesktopTray 用原生菜单提供唤醒、释放远控和退出入口。
func newDesktopTray(show, disconnect, quit func()) (*mygo.Tray, error) {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示 ABGI 团酱", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { show() }},
		{Label: "全部断开远控并释放按键", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { disconnect() }},
		mygo.Separator(),
		{Label: "退出程序", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { quit() }},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "abgi-team-native", Icon: appIcon(), ToolTip: "ABGI 团酱 · 原生节点工作台", Menu: menu,
	})
	if err == nil {
		tray.OnClick(show)
	}
	return tray, err
}
