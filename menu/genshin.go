package menu

import (
	"auto-bgi/TaskCron"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin"
	"auto-bgi/genshin/artifactscore"
	"auto-bgi/updaterpayload"
	"context"
)

var genshinRuntime *genshin.Runtime

// initializeGenshinRuntime 仅适配宿主配置和内嵌助手，在后台服务及定时任务启动前调用。
func initializeGenshinRuntime() {
	// 评分规则在本地执行，后台同步日志接入宿主日志，不影响面板缓存读取。
	artifactscore.Configure(artifactscore.Options{Logf: autoLog.Sugar.Infof})
	genshinRuntime = genshin.NewRuntime(genshin.Options{
		ReadSettings: func() genshin.Settings {
			return genshin.Settings{
				BetterGIAddress: config.Cfg.BetterGIAddress,
				InstallPath:     config.BgiCfg.GenShinStartConfigInstallPath,
			}
		},
		EnsureHelper: updaterpayload.Ensure,
		Logf:         autoLog.Sugar.Infof,
	})
	TaskCron.SetVersionUpdateRunner(func() error {
		return genshinRuntime.Update(context.Background())
	})
}
