package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func init() {

	if config.Cfg.Notice.Type == "TG" {
		if err := InitTG(config.Cfg.Notice.TGNotice.TGToken, config.Cfg.Notice.TGNotice.Proxy); err != nil {
			sprintf := fmt.Sprintf("Telegram bot初始化失败: %v", err)
			fmt.Println(sprintf)
		} else {
			fmt.Println("Telegram bot配置成功")
		}
	}

}

const screenshotNoticeKey = "jt.jpg"

// FormatNoticeText 为通知和机器人回复添加发送时间。
// 使用本地时间，格式固定为“年-月-日 时:分:秒”，便于不同通知平台统一查看。
func FormatNoticeText(text string) string {
	return fmt.Sprintf("[%s]\n%s", time.Now().Format("2006-01-02 15:04:05"), strings.TrimSpace(text))
}

// SentText 按渠道分发普通通知，QQBot 继续使用统一模板，一条龙结束由独立入口发送。
func SentText(text, Type string) {
	// 非 QQBot 渠道沿用原有发送方式，避免把 QQBot 交给不支持它的旧分支。
	if Type != "QQBot" {
		sendLegacyNoticeText(text, Type)
		return
	}
	// 普通 QQBot 通知恢复模板渲染，模板关闭时由模板入口回退为纯文本。
	context := BuildNoticeTemplateContext(text, time.Now())
	if err := SendQQTemplateTo("", "", text, context); err != nil {
		autoLog.Sugar.Error("通知-官方QQ机器人模板发送失败:", err)
	}
}

// SendQQTemplateTextTo 向指定 QQ 会话发送统一模板通知，供 QQ 指令复用。
func SendQQTemplateTextTo(targetType, targetID, text string) error {
	return SendQQTemplateTo(targetType, targetID, text, BuildNoticeTemplateContext(text, time.Now()))
}

// SendQQTemplateTo 使用结构化上下文向默认或指定 QQ 会话发送统一模板。
// fallbackText 只用于模板关闭或模板图片渲染失败时的旧版文字回退。
func SendQQTemplateTo(targetType, targetID, fallbackText string, context NoticeTemplateContext) error {
	rendered, renderErr := RenderQQTemplate(context)
	if renderErr != nil {
		fallbackErr := sendQQTextTarget(targetType, targetID, FormatNoticeText(fallbackText))
		if fallbackErr != nil {
			return fmt.Errorf("QQBot模板渲染失败: %v；文字回退失败: %w", renderErr, fallbackErr)
		}
		return nil
	}
	if !rendered.Enabled {
		return sendQQTextTarget(targetType, targetID, FormatNoticeText(fallbackText))
	}
	if rendered.Truncated {
		autoLog.Sugar.Warn("通知-QQBot模板内容超过限制，已截断")
	}
	if rendered.ImagePath != "" {
		defer os.Remove(rendered.ImagePath)
		if err := sendQQImageTarget(targetType, targetID, rendered.ImagePath); err != nil {
			if fallbackErr := sendQQMarkdownTarget(targetType, targetID, rendered.Text); fallbackErr != nil {
				return fmt.Errorf("QQBot图片发送失败: %v；Markdown回退失败: %w", err, fallbackErr)
			}
		}
		return nil
	}
	return sendQQMarkdownTarget(targetType, targetID, rendered.Text)
}

// sendQQTextTarget 统一处理默认 QQ 目标和指令指定目标的文字发送。
func sendQQTextTarget(targetType, targetID, text string) error {
	if strings.TrimSpace(targetType) == "" || strings.TrimSpace(targetID) == "" {
		return SendQQText(text)
	}
	return SendQQTextTo(targetType, targetID, text)
}

// sendQQMarkdownTarget 统一处理默认 QQ 目标和指令指定目标的 Markdown 发送。
func sendQQMarkdownTarget(targetType, targetID, text string) error {
	if strings.TrimSpace(targetType) == "" || strings.TrimSpace(targetID) == "" {
		return SendQQMarkdownText(text)
	}
	return SendQQMarkdownTextTo(targetType, targetID, text)
}

// sendQQImageTarget 统一处理默认 QQ 目标和指令指定目标的图片发送。
func sendQQImageTarget(targetType, targetID, imagePath string) error {
	if strings.TrimSpace(targetType) == "" || strings.TrimSpace(targetID) == "" {
		return SendQQImage(imagePath)
	}
	return SendQQImageTo(targetType, targetID, imagePath)
}

// sendLegacyNoticeText 保留除 QQBot 外其他渠道原有的文字通知行为。
func sendLegacyNoticeText(text, noticeType string) {
	formattedText := FormatNoticeText(text)
	switch noticeType {
	case "TG":
		if err := sendTGNotification(formattedText); err != nil {
			autoLog.Sugar.Error("通知-TG文本发送失败:", err)
		}
	case "Wechat":
		sendWeChatNotification(formattedText)
	case "OneBot":
		if err := OneBotSendText(formattedText); err != nil {
			autoLog.Sugar.Error("通知-OneBot文本发送失败:", err)
		}
	case "FeiShu":
		if err := sendFeishuTextMessage(formattedText); err != nil {
			autoLog.Sugar.Error("通知-飞书文本发送失败:", err)
		}
	case "DingTalk":
		if err := sendDingTalkTextMessage(formattedText); err != nil {
			autoLog.Sugar.Error("通知-钉钉文本发送失败:", err)
		}
	default:
		autoLog.Sugar.Errorf("通知-文本未知通知类型:%s", config.Cfg.Notice.Type)
	}
}

// getLastPath 返回上一张图片的备份路径，如 jt.jpg -> jtLast.jpg
func getLastPath(path string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	return base + "Last" + ext
}

func SentImage(path string) error {
	lastPath := getLastPath(path)
	if _, err := os.Stat(lastPath); err == nil { // 只有基准文件可读取时才尝试比较画面。
		result, compareErr := CompareSimilarity(lastPath, path) // 比较游戏主体结构，忽略光照、日志和鼠标等非进度变化。
		if compareErr != nil {                                  // 比较失败只记录错误，不能当作无变化或正常运行。
			autoLog.Sugar.Warnf("通知-画面变化检测失败，跳过判断: %v", compareErr) // 保留图片发送流程并说明未能判断。
		} else if !result.Changed { // 仅在成功比较且未检测到游戏主体有效变化时发送提醒。
			autoLog.Sugar.Infof("通知-与上次截图相比未检测到游戏主体有效变化，%s", result)           // 输出主体结构指标，不把背景光照变化视为游戏恢复。
			SentText("通知-与上次截图相比未检测到游戏主体有效变化，请检查是否停滞", config.Cfg.Notice.Type) // 提示检查停滞状态，不直接断言程序进程卡死。
		} else { // 检测到主体场景或关键界面结构发生变化。
			autoLog.Sugar.Infof("通知-检测到游戏主体有效变化，%s", result) // 记录主体结构判断结果，避免非进度细节干扰。
		} // 结束画面变化结果处理。
	} else if !os.IsNotExist(err) { // 首次截图没有基准属于正常情况，其他读取错误需要记录。
		autoLog.Sugar.Warnf("通知-读取基准截图失败，跳过画面判断: %v", err) // 避免将基准读取失败解释为画面无变化。
	} // 结束基准截图检查。

	var err error
	switch config.Cfg.Notice.Type {
	case "TG":
		err = sendTGImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-TG图片发送失败:", err)
			return fmt.Errorf("通知-TG图片发送失败:%v", err)
		}
	case "Wechat":
		err = sendWeChatImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-微信图片发送失败:", err)
			return fmt.Errorf("通知-微信图片发送失败:%v", err)
		}
	case "OneBot":
		err = OneBotSendWithImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-OneBot图片发送失败:", err)
			return fmt.Errorf("通知-OneBot图片发送失败:%v", err)
		}
	case "QQBot":
		err = SendQQImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-官方QQ机器人图片发送失败:", err)
			return fmt.Errorf("通知-官方QQ机器人图片发送失败:%v", err)
		}
	case "FeiShu":
		err = sendFeiShuImageMessage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-飞书图片发送失败:", err)
			return fmt.Errorf("通知-飞书图片发送失败:%v", err)
		}
	case "DingTalk":
		err = sendDingTalkImageMessage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-钉钉图片发送失败:", err)
			return fmt.Errorf("通知-钉钉图片发送失败:%v", err)
		}
	default:
		autoLog.Sugar.Errorf("通知-图片未知通知类型:%s", config.Cfg.Notice.Type)
		return fmt.Errorf("通知-图片未知通知类型:%s", config.Cfg.Notice.Type)
	}

	if err := os.Rename(path, lastPath); err != nil { // 图片发送成功后更新基准，并检查文件替换是否成功。
		autoLog.Sugar.Errorf("通知-图片已发送，但更新基准截图失败: %v", err) // 防止持续使用旧基准而不暴露文件错误。
		return fmt.Errorf("通知-图片已发送，但更新基准截图失败: %w", err)    // 保留底层文件错误供调用方判断。
	} // 结束基准截图更新错误处理。
	return nil
}

// SendImage 只按当前通知配置发送指定图片，不读取或更新 jtLast.jpg 基准。
func SendImage(path string) error {
	return sendImage(context.Background(), config.Cfg.Notice.Type, path, "")
}

// SendImageWithCaption 发送带说明的图片；不支持图片说明的渠道先发送文字再发送图片。
func SendImageWithCaption(path, caption string) error {
	channel := strings.TrimSpace(config.Cfg.Notice.Type)
	if channel == "Wechat" || channel == "QQBot" || channel == "FeiShu" {
		SentText(caption, channel)
		return sendImage(context.Background(), channel, path, "")
	}
	return sendImage(context.Background(), channel, path, caption)
}

// SendGameNotRunningScreenshot 将“原神不在运行中”作为图片说明交给支持的渠道，整轮只产生一条消息。
func SendGameNotRunningScreenshot(path string) error {
	return sendImage(context.Background(), config.Cfg.Notice.Type, path, "原神不在运行中")
}

// SendMonitorScreenshot 将本轮已经采集的 JPEG 发到通知渠道，发送超时后把控制权交回监控任务。
func SendMonitorScreenshot(ctx context.Context, picture []byte, title string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	channel := strings.TrimSpace(config.Cfg.Notice.Type)
	if channel == "" || len(picture) == 0 {
		return fmt.Errorf("发送监控截图需要已配置的通知渠道和有效图片")
	}
	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// 钉钉凭独立的临时链接取回该帧，两个阶段使用各自的图片。
	if channel == "DingTalk" {
		return SendDingTalkScreenshot(sendCtx, picture, title)
	}

	// 文件型渠道沿用各自的上传接口；本次投递结束或失败后立即清理临时文件。
	file, err := os.CreateTemp("", "abgi-monitor-*.jpg")
	if err != nil {
		return fmt.Errorf("无法创建监控截图临时文件")
	}
	path := file.Name()
	defer os.Remove(path)
	_, writeErr := file.Write(picture)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return fmt.Errorf("无法保存监控截图临时文件")
	}
	if err := sendImage(sendCtx, channel, path, title); err != nil {
		if sendCtx.Err() != nil {
			return sendCtx.Err()
		}
		// 通知适配器的底层错误可能含 webhook 信息，监控日志只说明投递阶段。
		return fmt.Errorf("%s 监控截图发送失败，请检查通知配置和网络", channel)
	}
	return nil
}

// sendImage 复用各渠道的原图上传。普通图片的说明为空，保持原有的请求格式。
func sendImage(ctx context.Context, channel, path, caption string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("通知-图片路径为空")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("通知-读取图片失败:%w", err)
	}
	var err error
	switch channel {
	case "TG":
		err = sendTGPhotoContext(ctx, path, caption)
	case "Wechat":
		err = sendWeChatImageContext(ctx, path)
	case "OneBot":
		err = oneBotSendWithImageSummaryContext(ctx, path, caption)
	case "QQBot":
		err = sendQQImageContext(ctx, path)
	case "FeiShu":
		err = sendFeiShuImageMessageContext(ctx, path)
	case "DingTalk":
		if caption != "" {
			picture, readErr := os.ReadFile(path)
			if readErr != nil {
				return fmt.Errorf("读取钉钉监控截图失败")
			}
			return SendDingTalkScreenshot(ctx, picture, caption)
		}
		err = sendDingTalkImageMessage(path)
	default:
		return fmt.Errorf("通知-图片未知通知类型:%s", channel)
	}
	if err != nil {
		return fmt.Errorf("通知-%s图片发送失败:%w", channel, err)
	}
	return nil
}

// 电脑截图
func SendScreenshot() error {
	return sendScreenshotWithDeps(control.ScreenShot, sendScreenshotImage)
}

func sendScreenshotWithDeps(capture func(string) error, send func(string) error) error {
	if err := capture(screenshotNoticeKey); err != nil {
		return fmt.Errorf("通知-图片发送失败:%v", err)
	}

	return send(screenshotNoticeKey)
}

func sendScreenshotImage(path string) error {
	var err error
	switch config.Cfg.Notice.Type {
	case "TG":
		err = sendTGImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-TG图片发送失败:", err)
			return fmt.Errorf("通知-TG图片发送失败:%v", err)
		}
		return nil
	case "Wechat":
		err = sendWeChatImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-微信图片发送失败:", err)
			return fmt.Errorf("通知-微信图片发送失败:%v", err)
		}
		return nil
	case "OneBot":
		err = OneBotSendWithImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-OneBot图片发送失败:", err)
			return fmt.Errorf("通知-OneBot图片发送失败:%v", err)
		}
		return nil
	case "QQBot":
		err = SendQQImage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-官方QQ机器人图片发送失败:", err)
			return fmt.Errorf("通知-官方QQ机器人图片发送失败:%v", err)
		}
		return nil
	case "FeiShu":
		err = sendFeiShuImageMessage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-飞书图片发送失败:", err)
			return fmt.Errorf("通知-飞书图片发送失败:%v", err)
		}
		return nil
	case "DingTalk":
		err = sendDingTalkImageMessage(path)
		if err != nil {
			autoLog.Sugar.Error("通知-钉钉图片发送失败:", err)
			return fmt.Errorf("通知-钉钉图片发送失败:%v", err)
		}
		return nil
	default:
		autoLog.Sugar.Errorf("通知-图片未知通知类型:%s", config.Cfg.Notice.Type)
		return fmt.Errorf("通知-图片未知通知类型:%s", config.Cfg.Notice.Type)
	}
}
