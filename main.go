package main

import (
	"os"

	"auto-bgi/OneRemote"
	"auto-bgi/menu"
	"github.com/getlantern/systray"
)

func init() {
	//结束frp
	//tools.CloseSoftware("frpc.exe")
}

func main() {
	// 相对鼠标会话端必须在初始化托盘和服务前直接进入 helper 模式。
	for _, arg := range os.Args[1:] {
		if arg == "--rdp-mouse-helper" {
			os.Exit(OneRemote.RunRelativeMouseHelper(os.Args[1:]))
		}
	}
	systray.Run(menu.OnReady, menu.OnExit)
}

//前端打包
//cd web
//npm run build

//后端打包：
//go build

//打包脚本
//  build.bat

//go build -ldflags="-H=windowsgui"
//go build -ldflags="-H=windowsgui" -o auto-bgi无窗口.exe
