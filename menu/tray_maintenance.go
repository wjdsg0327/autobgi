package menu

import (
	"errors"
	"strings"

	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"github.com/go-toast/toast"
)

// updateABGIFromTray 报告更新结果，只有重启助手就绪时才安排退出。
func updateABGIFromTray() {
	result, exit, err := prepareABGIUpdate()
	if errors.Is(err, errABGIUpToDate) {
		notifyTrayMaintenance("更新 ABGI", "当前已是最新版本")
		return
	}
	if err != nil {
		notifyTrayMaintenance("更新 ABGI", err.Error())
		return
	}

	// 通知发出后再通过正常退出流程重启，确保后台服务有机会清理。
	notifyTrayMaintenance("更新 ABGI", "已安装 "+result.TargetVersion+"，正在重启 ABGI")
	exit()
}

// updateBGIFromTray 将在线更新的启动结果及本次安装的最终结果报告到托盘。
func updateBGIFromTray() {
	// 极快的下载失败也要在启动通知之后显示，避免过期提示覆盖最终结果。
	announced := make(chan struct{})
	defer close(announced)
	message, err := bgiStatus.StartOnlineBGIUpdate(func(err error) {
		<-announced
		if err != nil {
			notifyTrayMaintenance("更新 BGI", err.Error())
			return
		}
		notifyTrayMaintenance("更新 BGI", "BetterGI 已更新，正在重启 ABGI")
	})
	if err != nil {
		message = err.Error()
	}
	notifyTrayMaintenance("更新 BGI", message)
}

// restartABGIFromTray 等待重启助手就绪，再通知用户并安排退出。
func restartABGIFromTray() {
	exit, err := prepareABGIRestart()
	if err != nil {
		notifyTrayMaintenance("重启 ABGI", err.Error())
		return
	}
	notifyTrayMaintenance("重启 ABGI", "正在重启 ABGI")
	exit()
}

// notifyTrayMaintenance 保留完整日志，同时将状态作为纯文本交给 Windows 通知。
func notifyTrayMaintenance(title, message string) {
	autoLog.Sugar.Infof("托盘%s：%s", title, message)
	// go-toast 在 PowerShell 的可展开字符串中生成 XML，版本和网络错误需按单行纯文本传入。
	line := strings.Join(strings.Fields(message), " ")
	line = strings.NewReplacer("`", "``", "$", "`$", "]]>", "]]]]><![CDATA[>").Replace(line)
	notification := toast.Notification{AppID: "AutoBGI", Title: title, Message: line}
	if err := notification.Push(); err != nil {
		autoLog.Sugar.Warnf("发送%s托盘通知失败：%v", title, err)
	}
}
