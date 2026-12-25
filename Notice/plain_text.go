package Notice

import (
	"auto-bgi/config"
	"errors"
	"fmt"
	"strings"
)

// SendPlainText 向指定或全局默认通知渠道原样发送纯文本消息。
// 与 SentText 不同，本函数不附加时间戳前缀，也不走 QQBot 模板或图片渲染。
func SendPlainText(text, noticeType string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("消息内容不能为空")
	}

	channel := strings.TrimSpace(noticeType)
	if channel == "" || channel == "default" {
		channel = strings.TrimSpace(config.Cfg.Notice.Type)
	}
	if channel == "" {
		return errors.New("未配置默认通知渠道")
	}

	switch channel {
	case "TG":
		return sendTGNotification(text)
	case "Wechat":
		return sendWeChatTextMessage(text)
	case "OneBot":
		return OneBotSendText(text)
	case "FeiShu":
		return sendFeishuTextMessage(text)
	case "DingTalk":
		return sendDingTalkTextMessage(text)
	case "QQBot":
		return SendQQText(text)
	default:
		return fmt.Errorf("未知或不支持的通知渠道: %s", channel)
	}
}
