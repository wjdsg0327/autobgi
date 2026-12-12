package Notice

import (
	"auto-bgi/config"
	"context"
	"fmt"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

var bot *tgbotapi.BotAPI

// 初始化机器人（带代理）
func InitTG(token, proxy string) error {
	if token == "" {
		return nil // 允许空 token，跳过初始化
	}
	var client *http.Client
	if proxy != "" {
		pu, err := url.Parse(proxy)
		if err != nil {
			return err
		}
		client = &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	} else {
		client = http.DefaultClient
	}
	var err error
	bot, err = tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, client)
	if err != nil {
		fmt.Println("TG配置错误", err)
		return err
	}

	log.Printf("[TG] bot authorized: @%s", bot.Self.UserName)

	return nil
}

// 发送纯文本
func sendTGNotification(text string) error {
	if bot == nil {
		return fmt.Errorf("TG配置错误")
	}
	_, err := bot.Send(tgbotapi.NewMessage(config.Cfg.Notice.TGNotice.ChatID, text))
	return err
}

// 发送图片（本地路径）
func sendTGImage(path string) error {
	return sendTGPhoto(path, "")
}

// sendTGPhoto 将说明随照片一同提交给 Telegram，无需再发文字消息。
func sendTGPhoto(path, caption string) error {
	return sendTGPhotoContext(context.Background(), path, caption)
}

// tgPhotoClient 将本次排班的取消信号交给 SDK 上传请求，沿用机器人现有的代理连接。
type tgPhotoClient struct {
	ctx    context.Context
	client tgbotapi.HTTPClient
}

// contextReader 为 Telegram 和飞书共用的图片读取器，取消排班会停止后续分块读取。
type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func (c tgPhotoClient) Do(req *http.Request) (*http.Response, error) {
	resp, err := c.client.Do(req.WithContext(c.ctx))
	if err == nil && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		resp.Body.Close()
		return nil, fmt.Errorf("Telegram 图片接口返回 HTTP %d", resp.StatusCode)
	}
	return resp, err
}

// sendTGPhotoContext 独立绑定本次文件和上下文，取消后可以立即清理截图。
func sendTGPhotoContext(ctx context.Context, path, caption string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	telegramBot := bot
	if telegramBot == nil {
		return fmt.Errorf("TG配置错误")
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("无法读取 Telegram 通知图片")
	}
	defer file.Close()
	// 使用局部客户端副本，其他会话和机器人请求仍可独立运行。
	sender := *telegramBot
	sender.Client = tgPhotoClient{ctx: ctx, client: telegramBot.Client}
	photo := tgbotapi.NewPhoto(config.Cfg.Notice.TGNotice.ChatID, tgbotapi.FileReader{Name: filepath.Base(path), Reader: contextReader{ctx: ctx, reader: file}})
	photo.Caption = caption
	if _, err := sender.Send(photo); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// 请求 URL 含机器人令牌，外部错误及回执正文不写入日志。
		return fmt.Errorf("Telegram 图片发送失败，请检查网络、机器人配置和图片大小")
	}
	return nil
}

func GetTGBot() *tgbotapi.BotAPI {

	return bot
}
