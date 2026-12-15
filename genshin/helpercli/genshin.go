package helpercli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"auto-bgi/genshin/progresswindow"
	"auto-bgi/genshin/update"
)

// Execute 通过 NDJSON 输出进度和结果，正式更新的维护保护由编排器负责。
func Execute(args []string) int {
	flags := flag.NewFlagSet("genshin-update", flag.ContinueOnError)
	var opts genshinupdate.Options
	var region string
	// 未传操作的旧调用方继续执行正式更新。
	action := flags.String("action", "update", "执行 update 正式更新或 preload 预下载")
	flags.StringVar(&opts.GameDir, "game-dir", "", "原神安装目录")
	flags.StringVar(&opts.GameExe, "game-exe", "", "原神可执行文件")
	flags.StringVar(&region, "region", "", "cn、global 或 bilibili，默认自动识别")
	flags.IntVar(&opts.Workers, "workers", 4, "并发下载块数（最多16）")
	// 仅编排器显式启用时显示桌面窗口，普通检查与手动入口不被影响。
	showProgress := flags.Bool("progress-window", false, "显示原生进度窗口，关闭窗口不会取消更新")
	checkOnly := flags.Bool("check", false, "仅查询官方版本元数据，不下载游戏资源")
	cancelFile := flags.String("cancel-file", "", "检测到此文件时安全取消，等待文件操作结束后退出")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "genshin-update 不接受位置参数")
		return 2
	}
	opts.Region = genshinupdate.Region(region)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *cancelFile != "" {
		// Honor a signal created before this process started any work.
		if _, err := os.Stat(*cancelFile); err == nil {
			stop()
		}
		watchDone := watchCancelFile(ctx, stop, *cancelFile)
		defer func() { stop(); <-watchDone }()
	}
	encoder := json.NewEncoder(os.Stdout)
	emit := func(kind string, value any) {
		_ = encoder.Encode(struct {
			Type string `json:"type"`
			Data any    `json:"data"`
		}{kind, value})
	}
	// 未知操作不能回退到正式更新。
	if *action != "update" && *action != "preload" {
		emit("error", fmt.Sprintf("不支持的更新操作: %q", *action))
		return 2
	}
	if *checkOnly {
		result, err := genshinupdate.Check(ctx, opts)
		if err != nil {
			emit("error", err.Error())
			return 1
		}
		emit("check", result)
		return 0
	}
	var window *progresswindow.Window
	// 预下载始终在后台执行，即使显式指定窗口参数也不弹窗。
	execute := genshinupdate.Run
	if *action == "preload" {
		execute = genshinupdate.Preload
	} else if *showProgress {
		var windowErr error
		window, windowErr = progresswindow.Start()
		if windowErr != nil {
			// 窗口失败仅记录原因，既不污染 NDJSON，也不中断实际更新。
			fmt.Fprintln(os.Stderr, "原生进度窗口不可用:", windowErr)
		}
	}
	result, err := execute(ctx, opts, func(p genshinupdate.Progress) {
		if window != nil {
			window.Report(p)
		}
		emit("progress", p)
	})
	if window != nil {
		window.Finish(result, err)
	}
	if err != nil {
		// 两个终态事件共用同一条预下载提示，保留引擎失败原因。
		if *action == "preload" {
			result.Error = "原神预下载失败: " + err.Error()
			if result.Status == "cancelled" {
				result.Error = "原神预下载已取消"
			}
		}
		emit("result", result)
		emit("error", result.Error)
		return 1
	}
	emit("result", result)
	return 0
}

// watchCancelFile only cancels the context; commit owns when it is safe to exit.
func watchCancelFile(ctx context.Context, cancel context.CancelFunc, path string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			if _, err := os.Stat(path); err == nil {
				cancel()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return done
}
