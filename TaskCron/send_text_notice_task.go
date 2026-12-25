package TaskCron

import (
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const sendTextNoticeTaskName = "发送文本消息"

type sendTextNoticeData struct {
	Channel string `json:"channel"`
	Text    string `json:"text"`
}

var allowedSendTextChannels = map[string]struct{}{
	"":         {},
	"FeiShu":   {},
	"DingTalk": {},
	"Wechat":   {},
	"TG":       {},
	"OneBot":   {},
	"QQBot":    {},
}

func parseSendTextNoticeData(raw string) (sendTextNoticeData, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return sendTextNoticeData{}, errors.New("消息内容不能为空")
	}

	if !strings.HasPrefix(trimmed, "{") {
		return sendTextNoticeData{
			Channel: "",
			Text:    raw,
		}, nil
	}

	var parsed sendTextNoticeData
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return sendTextNoticeData{}, fmt.Errorf("发送文本消息参数格式错误: %w", err)
	}
	parsed.Channel = strings.TrimSpace(parsed.Channel)
	if parsed.Channel == "default" {
		parsed.Channel = ""
	}
	if _, ok := allowedSendTextChannels[parsed.Channel]; !ok {
		return sendTextNoticeData{}, fmt.Errorf("不支持的消息渠道: %s", parsed.Channel)
	}
	if strings.TrimSpace(parsed.Text) == "" {
		return sendTextNoticeData{}, errors.New("消息内容不能为空")
	}
	return parsed, nil
}

func runSendTextNoticeTask(data string) {
	parsed, err := parseSendTextNoticeData(data)
	if err != nil {
		autoLog.Sugar.Errorf("定时任务启动：%s参数无效: %v", sendTextNoticeTaskName, err)
		return
	}
	if err := Notice.SendPlainText(parsed.Text, parsed.Channel); err != nil {
		autoLog.Sugar.Errorf("定时任务启动：%s发送失败: %v", sendTextNoticeTaskName, err)
		return
	}
	autoLog.Sugar.Infof("定时任务：%s发送成功 channel=%q", sendTextNoticeTaskName, parsed.Channel)
}
