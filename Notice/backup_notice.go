package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/backupmanager"
	"auto-bgi/config"
	"fmt"
	"strings"
)

// SendBackupResultNotification 发送一次 BGI 或 ABGI 备份的结果摘要。
func SendBackupResultNotification(kind backupmanager.Kind, destinations []backupmanager.Destination, result backupmanager.RunResult, runErr error, notificationType string) {
	noticeType := strings.TrimSpace(notificationType)
	if noticeType == config.BackupNotificationDisabled {
		autoLog.Sugar.Infof("备份结果通知已关闭: kind=%s", kind)
		return
	}
	if noticeType == "" || noticeType == config.BackupNotificationSystem || !config.IsValidBackupNotificationType(noticeType) {
		noticeType = strings.TrimSpace(config.Cfg.Notice.Type)
	}
	if noticeType == "" || noticeType == config.BackupNotificationDisabled {
		autoLog.Sugar.Infof("备份结果通知跳过: kind=%s noticeType=%s", kind, noticeType)
		return
	}

	status := "成功"
	if runErr != nil && len(result.Items) == 0 {
		status = "失败"
	} else if len(result.Errors) > 0 {
		status = "部分失败"
	}
	lines := []string{
		"备份结果通知",
		fmt.Sprintf("类型：%s", backupKindLabel(kind)),
		fmt.Sprintf("目标：%s", backupDestinationLabels(destinations)),
		fmt.Sprintf("状态：%s（成功 %d，失败 %d）", status, len(result.Items), len(result.Errors)),
	}
	for _, item := range result.Items {
		lines = append(lines, fmt.Sprintf("成功：%s / %s", backupDestinationLabel(item.Destination), item.Name))
	}
	for _, item := range result.Errors {
		lines = append(lines, fmt.Sprintf("失败：%s / %s", backupDestinationLabel(item.Destination), item.Message))
	}
	if runErr != nil && len(result.Errors) == 0 {
		lines = append(lines, fmt.Sprintf("失败原因：%v", runErr))
	}

	SentText(strings.Join(lines, "\n"), noticeType)
	autoLog.Sugar.Infof("备份结果通知已发送: kind=%s noticeType=%s status=%s success=%d failed=%d", kind, noticeType, status, len(result.Items), len(result.Errors))
}

// backupKindLabel 将内部备份类型转换为通知中的中文名称。
func backupKindLabel(kind backupmanager.Kind) string {
	if kind == backupmanager.KindABGI {
		return "ABGI 配置"
	}
	return "BGI User"
}

// backupDestinationLabel 将内部存储目标转换为通知中的中文名称。
func backupDestinationLabel(destination backupmanager.Destination) string {
	switch destination {
	case backupmanager.DestinationWebDAV:
		return "WebDAV"
	case backupmanager.DestinationNutstore:
		return "坚果云"
	case backupmanager.DestinationLocal:
		return "本地"
	default:
		return string(destination)
	}
}

// backupDestinationLabels 将多个备份目标格式化为一行中文文本。
func backupDestinationLabels(destinations []backupmanager.Destination) string {
	if len(destinations) == 0 {
		return "未选择"
	}
	labels := make([]string, 0, len(destinations))
	for _, destination := range destinations {
		labels = append(labels, backupDestinationLabel(destination))
	}
	return strings.Join(labels, "、")
}
