package menu

import (
	"auto-bgi/AbgiBot"
	"auto-bgi/TaskCron"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin"
	"auto-bgi/genshin/artifactscore"
	genshinservice "auto-bgi/genshin/service"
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
	// 将服务任务快照适配为机器人公开状态，不让机器人依赖原神服务包。
	AbgiBot.RegisterGenshinUpdateHandlers(
		func() (AbgiBot.GenshinUpdateStatus, error) {
			task, err := genshinRuntime.StartUpdate()
			return botGenshinStatus(task), err
		},
		func() (AbgiBot.GenshinUpdateStatus, error) {
			task, err := genshinRuntime.StartPreload()
			return botGenshinStatus(task), err
		},
		func() AbgiBot.GenshinUpdateStatus { return botGenshinStatus(genshinRuntime.TaskStatus()) },
	)
	TaskCron.SetVersionUpdateRunner(func() error {
		return genshinRuntime.Update(context.Background())
	})
	TaskCron.SetGenshinPreloadRunner(func() (string, error) {
		return genshinRuntime.Preload(context.Background())
	})
}

// botGenshinStatus 转换服务任务快照为机器人展示结构。
func botGenshinStatus(task genshinservice.Task) AbgiBot.GenshinUpdateStatus {
	return AbgiBot.GenshinUpdateStatus{
		ID: task.ID, Action: task.Action, Status: task.Status, TargetVersion: task.TargetVersion,
		Stage: task.Stage, Message: task.Message, Progress: task.Progress.Progress, CurrentFile: task.CurrentFile,
		DownloadedBytes: task.DownloadedBytes, DownloadBytes: task.DownloadBytes,
		CompletedFiles: task.CompletedFiles, TotalFiles: task.TotalFiles, Error: task.Error,
		StartedAt: task.StartedAt, FinishedAt: task.FinishedAt,
	}
}
