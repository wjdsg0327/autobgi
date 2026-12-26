package TaskCron

import (
	"auto-bgi/AbgiBot"
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const botCommandTaskName = "执行 Bot 指令"

type botCommandCronData struct {
	Channel string `json:"channel"`
	Command string `json:"command"`
}

var allowedBotCommandChannels = map[string]struct{}{
	"":         {},
	"none":     {},
	"FeiShu":   {},
	"DingTalk": {},
	"Wechat":   {},
	"TG":       {},
	"OneBot":   {},
	"QQBot":    {},
}

func parseBotCommandCronData(raw string) (botCommandCronData, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return botCommandCronData{}, errors.New("Bot 指令不能为空")
	}

	if !strings.HasPrefix(trimmed, "{") {
		return botCommandCronData{
			Channel: "",
			Command: trimmed,
		}, nil
	}

	var parsed botCommandCronData
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return botCommandCronData{}, fmt.Errorf("Bot 指令参数格式错误: %w", err)
	}
	parsed.Channel = strings.TrimSpace(parsed.Channel)
	if parsed.Channel == "default" {
		parsed.Channel = ""
	}
	if _, ok := allowedBotCommandChannels[parsed.Channel]; !ok {
		return botCommandCronData{}, fmt.Errorf("不支持的消息渠道: %s", parsed.Channel)
	}
	parsed.Command = strings.TrimSpace(parsed.Command)
	if parsed.Command == "" {
		return botCommandCronData{}, errors.New("Bot 指令不能为空")
	}
	return parsed, nil
}

func runBotCommandTask(data string) {
	parsed, err := parseBotCommandCronData(data)
	if err != nil {
		autoLog.Sugar.Errorf("定时任务启动：%s参数无效: %v", botCommandTaskName, err)
		return
	}

	response := AbgiBot.BotCommand(parsed.Command)
	autoLog.Sugar.Infof("定时任务：%s执行完成 command=%q channel=%q", botCommandTaskName, parsed.Command, parsed.Channel)

	targetChannel := parsed.Channel
	if targetChannel == "none" {
		return
	}
	if targetChannel == "" {
		targetChannel = strings.TrimSpace(config.Cfg.Notice.Type)
	}
	if targetChannel == "" {
		autoLog.Sugar.Warnf("定时任务：%s未配置默认通知渠道，跳过发送回执", botCommandTaskName)
		return
	}
	if strings.TrimSpace(response) != "" {
		Notice.SentText(response, targetChannel)
	}
}
