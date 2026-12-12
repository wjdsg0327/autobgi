// 团酱入口只创建原生控件，业务与媒体均通过进程内服务调用。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"sync/atomic"

	"auto-bgi/teamClient/internal/decoder"
	"auto-bgi/teamClient/internal/gateway"
	"auto-bgi/teamClient/internal/store"
	nativeui "auto-bgi/teamClient/internal/ui"
	"auto-bgi/teamClient/internal/webrtc"
	"auto-bgi/teamClient/internal/window"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

// options 保留无窗口诊断与用户数据目录，启动路径不创建本地监听器。
type options struct {
	dataDir   string
	selfCheck bool
}

// main 把桌面消息循环留在主 goroutine，自检失败时返回非零退出码。
func main() {
	var settings options
	flag.StringVar(&settings.dataDir, "data-dir", "", "节点数据目录，默认为当前用户应用配置目录")
	flag.BoolVar(&settings.selfCheck, "self-check", false, "无窗口检查存储、进程内服务、H.264 解码器与 WebRTC 后退出")
	flag.Parse()
	if err := run(settings); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

// run 先准备服务；自检使用隔离目录，普通启动复用用户配置。
func run(settings options) error {
	if settings.selfCheck && settings.dataDir == "" {
		temporary, err := os.MkdirTemp("", "teamclient-self-check-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(temporary)
		settings.dataDir = temporary
	}
	nodes, err := store.Open(settings.dataDir, nil)
	if err != nil {
		return err
	}
	service, err := gateway.NewClientService(nodes)
	if err != nil {
		return err
	}
	defer service.Close()
	if settings.selfCheck {
		return checkNative(service)
	}
	return runDesktop(service)
}

// checkNative 使用正式构造和关闭路径验证能力，不打开窗口或网络监听。
func checkNative(service *gateway.ClientService) error {
	if _, err := service.ListNodes(); err != nil {
		return fmt.Errorf("存储和服务自检失败: %w", err)
	}
	codec, err := decoder.NewH264Decoder()
	if err != nil {
		return fmt.Errorf("H.264 解码器自检失败: %w", err)
	}
	if err := codec.Close(); err != nil {
		return fmt.Errorf("H.264 解码器关闭失败: %w", err)
	}
	if err := webrtc.CheckCapabilities(); err != nil {
		return fmt.Errorf("WebRTC 能力自检失败: %w", err)
	}
	log.Print("SELF-CHECK PASS: store, native service, H.264 decoder, WebRTC capabilities; no window or local gateway")
	return nil
}

// nativeHandle 唤醒已有窗口前还原最小化状态，窗口索引不依赖 UI 框架。
type nativeHandle struct{ *mygo.Window }

// Focus 在同一节点重复打开时还原并激活原窗口。
func (handle nativeHandle) Focus() {
	if handle.IsMinimized() {
		handle.Restore()
	}
	handle.Show()
	handle.Window.Focus()
}

// runDesktop 统一主窗口、远控和托盘退出，关闭回调不等待 UI 派发。
func runDesktop(service *gateway.ClientService) error {
	mygo.App.SetName("ABGI 团酱")
	// 启动前同步原生标题栏外观，工作台默认使用同一深色主题。
	mygo.Theme.SetSource(mygo.ThemeDark)
	manager := window.New()
	remotes := nativeui.NewRemoteWindows(service, manager)
	// 工作台、每个远控窗口与托盘共用同一套可覆盖 PNG 资源。
	remotes.SetIcon(appIcon())
	workbench := nativeui.NewWorkbench(service, remotes.Open)
	// 品牌区复用入口图标，并只解码为轻量缩略 Bitmap 一次。
	if bitmap, err := mygoui.DecodeBitmapScaled(appIcon(), 64); err == nil {
		workbench.SetIcon(bitmap)
	}
	defer manager.CloseAll()
	defer workbench.Close()
	defer remotes.CloseAll()
	var quitting atomic.Bool
	var mainWindow *mygo.Window
	var tray *mygo.Tray
	requestQuit := func() {
		if quitting.CompareAndSwap(false, true) {
			mygo.App.Quit()
		}
	}
	// 系统退出和托盘退出使用同一关闭顺序，先释放远端输入再关闭业务服务。
	mygo.App.OnWillQuit(func(_ *mygo.QuitEvent) {
		remotes.CloseAll()
		workbench.Close()
		_ = service.Close()
		if tray != nil {
			tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(requestQuit)
	mygo.App.WhenReady(func() {
		_, _, err := manager.OpenMain(func() (window.Handle, error) {
			mainWindow = mygo.NewWindow(mygo.WindowOptions{
				Title: "ABGI 团酱 · 节点工作台", Width: 1540, Height: 960,
				MinWidth: 1080, MinHeight: 680, Content: workbench.View(),
			})
			// 主工作台使用与托盘、远控窗口一致的应用图标。
			_ = mainWindow.SetIcon(appIcon())
			mainWindow.OnClosed(func() {
				manager.RemoveMain(mainWindow.ID())
				requestQuit()
			})
			return nativeHandle{mainWindow}, nil
		})
		if err != nil {
			log.Printf("创建主窗口失败: %v", err)
			requestQuit()
			return
		}
		tray, err = newDesktopTray(func() { nativeHandle{mainWindow}.Focus() }, remotes.DisconnectAll, requestQuit)
		if err != nil {
			log.Printf("创建系统托盘失败: %v", err)
		}
	})
	return mygo.App.Run()
}
