package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// 向企业微信发送通知（文本）
func sendWeChatNotification(content string) {
	if err := sendWeChatTextMessage(content); err != nil {
		autoLog.Sugar.Error("企业微信文本发送失败:", err)
	} else {
		autoLog.Sugar.Info("企业微信机器人配置成功: 200 OK")
	}
}

func sendWeChatTextMessage(content string) error {
	webhook := strings.TrimSpace(config.Cfg.Notice.Wechat)
	if webhook == "" {
		return errors.New("企业微信 Webhook 地址未配置")
	}

	message := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]string{
			"content": content,
		},
	}
	jsonData, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("marshal JSON: %w", err)
	}

	client := &http.Client{}
	req, err := http.NewRequest("POST", webhook, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("企业微信机器人返回状态码: %s", resp.Status)
	}
	return nil
}

// 向企业微信发送通知（图片）
func sendWeChatImage(path string) error {
	return sendWeChatImageContext(context.Background(), path)
}

// sendWeChatImageContext 让排班取消中断上传，服务端明确接受后才视为图片已发送。
func sendWeChatImageContext(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// 企业微信图片消息在单次请求中同时传递图片数据和完整性校验值。
	imageData, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("无法读取企业微信通知图片")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// 计算 Base64 编码
	base64Data := base64.StdEncoding.EncodeToString(imageData)

	// 计算 MD5 哈希
	md5Hash := md5.Sum(imageData)
	md5String := hex.EncodeToString(md5Hash[:])
	if err := ctx.Err(); err != nil {
		return err
	}

	// 通知内容
	message := map[string]interface{}{
		"msgtype": "image",
		"image": map[string]string{
			"base64": base64Data,
			"md5":    md5String,
		},
	}

	jsonData, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// webhook 地址含机器人密钥，只保留本地错误和平台状态码。
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.Cfg.Notice.Wechat, bytes.NewReader(jsonData))
	if err != nil {
		return fmt.Errorf("企业微信图片通知地址无效")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("企业微信图片请求失败，请检查网络和通知地址")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("企业微信图片接口返回 HTTP %d", resp.StatusCode)
	}
	// 缺失 errcode 的响应不能证明企业微信收到了截图。
	var result struct {
		Code *int `json:"errcode"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || result.Code == nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("企业微信图片回执无效")
	}
	if *result.Code != 0 {
		return fmt.Errorf("企业微信拒绝图片，错误码 %d", *result.Code)
	}

	return nil
}
