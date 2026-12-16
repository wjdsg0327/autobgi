package TaskCron

import (
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"fmt"
	"strings"
)

const genshinUpdateTaskName = "更新原神"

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
	options, err := parseGenshinUpdateTaskOptions(data)
	if err != nil {
		autoLog.Sugar.Errorf("定时任务启动：更新原神参数错误: %v", err)
		return
	}

	autoLog.Sugar.Infof("定时任务启动：更新原神-开始执行正式更新")
	updateErr := runVersionUpdate()
	message := "更新原神成功"
	if updateErr != nil {
		message = fmt.Sprintf("更新原神失败: %v", updateErr)
		autoLog.Sugar.Errorf("定时任务启动：更新原神失败: %v", updateErr)
	} else {
		autoLog.Sugar.Infof("定时任务启动：更新原神成功")
	}

	// 通知必须在关机前同步发送，确保结果消息先进入通知流程。
	if options.notify {
		Notice.SentText(message, config.Cfg.Notice.Type)
	}
	// 关机动作使用版本更新已有的受保护逻辑，并记录调度结果。
	if options.shutdown {
		if shutdownErr := versionUpdateShutdownFunc(); shutdownErr != nil {
			autoLog.Sugar.Errorf("定时任务启动：更新原神关机失败: %v", shutdownErr)
		} else {
			autoLog.Sugar.Infof("定时任务启动：更新原神已安排 60 秒后关机")
		}
	}
}
