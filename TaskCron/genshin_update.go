package TaskCron

import (
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin/maintenance"
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

const genshinUpdateTaskName = "更新原神"
const genshinPreloadTaskName = "预下载原神"

// genshinUpdateShutdownFunc 提供受维护保护的关机流程，供原神更新与预下载复用。
var genshinUpdateShutdownFunc = func() error {
	release, permitErr := maintenance.AcquirePowerAction()
	if permitErr != nil {
		return permitErr
	}
	defer release()

	cmd := exec.Command("shutdown", "/s", "/t", "60")
	return maintenance.SchedulePowerAction(cmd.Run)
}

// 原神更新服务由宿主注入，正式更新任务与预下载以外的更新流程仍复用该入口。
var versionUpdateRunner struct {
	sync.RWMutex
	run func() error
}

// SetVersionUpdateRunner 接入宿主已注册的原神更新服务，保持现有初始化调用兼容。
func SetVersionUpdateRunner(run func() error) {
	versionUpdateRunner.Lock()
	defer versionUpdateRunner.Unlock()
	versionUpdateRunner.run = run
}

// runVersionUpdate 等待绑定本次运行的结果；未装配时明确失败。
func runVersionUpdate() error {
	versionUpdateRunner.RLock()
	run := versionUpdateRunner.run
	versionUpdateRunner.RUnlock()
	if run == nil {
		return fmt.Errorf("原神更新服务未初始化")
	}
	return run()
}

var genshinPreloadRunner struct {
	sync.RWMutex
	run func() (string, error)
}

// SetGenshinPreloadRunner 注入宿主提供的原神预下载服务。
func SetGenshinPreloadRunner(run func() (string, error)) {
	genshinPreloadRunner.Lock()
	defer genshinPreloadRunner.Unlock()
	genshinPreloadRunner.run = run
}

// runGenshinPreload 执行已注入的原神预下载服务。
func runGenshinPreload() (string, error) {
	genshinPreloadRunner.RLock()
	run := genshinPreloadRunner.run
	genshinPreloadRunner.RUnlock()
	if run == nil {
		return "", fmt.Errorf("原神预下载服务未初始化")
	}
	return run()
}

// genshinUpdateTaskOptions 保存更新原神任务的两个可选开关。
type genshinUpdateTaskOptions struct {
	notify   bool
	shutdown bool
}

// parseGenshinUpdateTaskOptions 解析空白分隔的任务选项，并拒绝未知选项。
func parseGenshinUpdateTaskOptions(data string) (genshinUpdateTaskOptions, error) {
	var options genshinUpdateTaskOptions
	for _, field := range strings.Fields(data) {
		switch field {
		case "通知":
			options.notify = true
		case "关机":
			options.shutdown = true
		default:
			return genshinUpdateTaskOptions{}, fmt.Errorf("更新原神任务参数包含未知选项 %q，仅支持“通知”和“关机”", field)
		}
	}
	return options, nil
}

// runGenshinUpdateTask 执行正式更新，并在更新返回后按选项同步通知和关机。
func runGenshinUpdateTask(data string) {
	runGenshinTask(data, genshinUpdateTaskName, func() (string, error) {
		err := runVersionUpdate()
		return "", err
	})
}

// runGenshinPreloadTask 执行原神预下载，并按选项同步通知和安排关机。
func runGenshinPreloadTask(data string) {
	runGenshinTask(data, genshinPreloadTaskName, runGenshinPreload)
}

// runGenshinTask 共用原神更新与预下载任务的参数解析、结果通知和关机处理。
func runGenshinTask(data, taskName string, run func() (string, error)) {
	options, err := parseGenshinUpdateTaskOptions(data)
	if err != nil {
		autoLog.Sugar.Errorf("定时任务启动：%s参数错误: %v", taskName, err)
		return
	}

	autoLog.Sugar.Infof("定时任务启动：%s-开始执行", taskName)
	msg, runErr := run()
	message := msg
	if runErr != nil {
		message = fmt.Sprintf("%s失败: %v", taskName, runErr)
		autoLog.Sugar.Errorf("定时任务启动：%s失败: %v", taskName, runErr)
	} else if message == "" {
		message = taskName + "成功"
		autoLog.Sugar.Infof("定时任务启动：%s成功", taskName)
	} else {
		autoLog.Sugar.Infof("定时任务启动：%s完成: %s", taskName, message)
	}

	// 通知必须在关机前同步发送，确保结果消息先进入通知流程。
	if options.notify {
		Notice.SentText(message, config.Cfg.Notice.Type)
	}
	// 关机动作使用共享的受保护逻辑，并记录调度结果。
	if options.shutdown {
		if shutdownErr := genshinUpdateShutdownFunc(); shutdownErr != nil {
			autoLog.Sugar.Errorf("定时任务启动：%s关机失败: %v", taskName, shutdownErr)
		} else {
			autoLog.Sugar.Infof("定时任务启动：%s已安排 60 秒后关机", taskName)
		}
	}
}
