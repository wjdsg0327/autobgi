package Notice

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"auto-bgi/config"
)

// DingTalkScreenshotPath 为钉钉回取单张图片的路由前缀；服务只读取已生成的截图。
const DingTalkScreenshotPath = "/api/notice/dingtalk-screenshot/"

// 临时链接允许钉钉预取和重读。截图只保留在内存，最多保留四张，每张最多 32 MiB。
const (
	screenshotTTL      = 5 * time.Minute
	maxScreenshotCount = 4
	maxScreenshotBytes = 32 << 20
)

// 一个随机文件名只绑定一批字节；新消息不会改变旧消息引用的图片。
type screenshotEntry struct {
	data    []byte
	expires time.Time
	timer   *time.Timer
}

var screenshotMu sync.Mutex
var screenshotEntries = make(map[string]screenshotEntry)

// registerScreenshot 保留本次 JPEG 副本，达到数量上限时提前淘汰最早的图片。
func registerScreenshot(data []byte) (string, error) {
	if len(data) == 0 || len(data) > maxScreenshotBytes {
		return "", errors.New("桌面截图为空或超过 32 MiB")
	}
	name := rand.Text() + ".jpg"
	screenshotMu.Lock()
	defer screenshotMu.Unlock()
	if len(screenshotEntries) >= maxScreenshotCount {
		var oldest string
		for key, entry := range screenshotEntries {
			if oldest == "" || entry.expires.Before(screenshotEntries[oldest].expires) {
				oldest = key
			}
		}
		screenshotEntries[oldest].timer.Stop()
		delete(screenshotEntries, oldest)
	}
	// 单次标记到期后主动释放，无需等待下一次访问。
	screenshotEntries[name] = screenshotEntry{
		data: bytes.Clone(data), expires: time.Now().Add(screenshotTTL),
		timer: time.AfterFunc(screenshotTTL, func() { revokeScreenshot(name) }),
	}
	return name, nil
}

// revokeScreenshot 在到期和发送失败时移除对应标记。
func revokeScreenshot(name string) {
	screenshotMu.Lock()
	defer screenshotMu.Unlock()
	if entry, ok := screenshotEntries[name]; ok {
		entry.timer.Stop()
		delete(screenshotEntries, name)
	}
}

// ServeDingTalkScreenshot 仅响应持有有效随机链接的图片请求；下载不会再次采集桌面。
func ServeDingTalkScreenshot(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, DingTalkScreenshotPath)
	screenshotMu.Lock()
	entry, ok := screenshotEntries[name]
	screenshotMu.Unlock()
	w.Header().Set("Cache-Control", "private, no-store")
	if !ok || !time.Now().Before(entry.expires) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// 钉钉可先探测文件大小，再获取同一张图片。
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(entry.data)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(entry.data)
	}
}

// SendDingTalkScreenshot 在单条消息中引用一张内存截图，发送失败立即回收链接。
func SendDingTalkScreenshot(ctx context.Context, jpegData []byte, title string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	baseURL, err := config.Cfg.Notice.DingTalk.DesktopScreenshotBaseURL()
	if err != nil {
		return err
	}
	if baseURL == "" {
		return errors.New("请在钉钉通知设置中填写可供钉钉访问的 ABGI 截图服务地址")
	}
	webhookURL, err := buildDingTalkWebhookURL()
	if err != nil {
		return err
	}
	name, err := registerScreenshot(jpegData)
	if err != nil {
		return err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "原神截图"
	}
	// 消息正文只携带本次图片，避免把桌面截图编码成不可访问的本地路径。
	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": title,
			"text":  "![" + title + "](" + baseURL + DingTalkScreenshotPath + name + ")",
		},
	}
	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := postDingTalkMessage(sendCtx, webhookURL, payload); err != nil {
		revokeScreenshot(name)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("钉钉桌面截图发送失败，请检查 Webhook、加签密钥和网络")
	}
	return nil
}

// SendDingTalkGameNotRunningScreenshot 保留原有未运行截图入口。
func SendDingTalkGameNotRunningScreenshot(ctx context.Context, jpegData []byte) error {
	return SendDingTalkScreenshot(ctx, jpegData, "原神不在运行中")
}
