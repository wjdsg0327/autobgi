package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// sendDingTalkTextMessage 发送钉钉文本消息
func sendDingTalkTextMessage(content string) error {
	webhookURL, err := buildDingTalkWebhookURL()
	if err != nil {
		return err
	}

	payload := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]string{
			"content": content,
		},
	}

	return sendDingTalkMessage(webhookURL, payload)
}

// sendDingTalkMarkdownMessage 发送钉钉 Markdown 消息
func sendDingTalkMarkdownMessage(title, content string) error {
	webhookURL, err := buildDingTalkWebhookURL()
	if err != nil {
		return err
	}

	payload := map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": title,
			"text":  content,
		},
	}

	return sendDingTalkMessage(webhookURL, payload)
}

// sendDingTalkImageMessage 发送钉钉图片消息
// 钉钉 webhook 不支持直接发送本地图片，使用 ActionCard 消息类型
func sendDingTalkImageMessage(imagePath string) error {
	// 钉钉 webhook 不支持直接发送本地图片
	// 这里改为发送文本通知，提示用户查看图片
	webhookURL, err := buildDingTalkWebhookURL()
	if err != nil {
		return err
	}

	payload := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]string{
			"content": fmt.Sprintf("[图片消息] 请查看本地图片: %s", imagePath),
		},
	}

	return sendDingTalkMessage(webhookURL, payload)
}

// buildDingTalkWebhookURL 构建钉钉 webhook URL（支持加签）
func buildDingTalkWebhookURL() (string, error) {
	webhookURL := config.Cfg.Notice.DingTalk.WebhookURL
	if webhookURL == "" {
		return "", fmt.Errorf("钉钉 webhook 地址未配置")
	}

	secret := config.Cfg.Notice.DingTalk.Secret
	if secret == "" {
		return webhookURL, nil
	}

	// 加签逻辑
	timestamp := time.Now().UnixMilli()
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, secret)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stringToSign))
	sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))

	return fmt.Sprintf("%s&timestamp=%d&sign=%s", webhookURL, timestamp, sign), nil
}

// sendDingTalkMessage 发送钉钉消息
func sendDingTalkMessage(webhookURL string, payload map[string]interface{}) error {
	return postDingTalkMessage(context.Background(), webhookURL, payload)
}

// postDingTalkMessage 统一解析机器人回执，值班表取消时同时终止在途请求。
func postDingTalkMessage(ctx context.Context, webhookURL string, payload map[string]interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化消息失败: %v", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("创建钉钉请求失败")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("发送钉钉消息失败: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	// 响应正文可能包含请求信息；日志仅记录 HTTP 状态。
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("钉钉响应: HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("钉钉返回 HTTP %d", resp.StatusCode)
	}

	var result struct {
		ErrCode *int   `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("解析钉钉响应失败: %v", err)
	}

	// 只有平台明确返回成功码时才确认通知送达。
	if result.ErrCode == nil {
		return fmt.Errorf("钉钉响应缺少 errcode")
	}
	if *result.ErrCode != 0 {
		return fmt.Errorf("钉钉返回错误: %s", result.ErrMsg)
	}

	return nil
}
