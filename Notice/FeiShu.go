package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
)

// 飞书上传图片接口（机器人专用）
const FeishuImageUploadURL = "https://open.feishu.cn/open-apis/im/v1/images"

// SendFeishuTextMessage 发送纯文本消息
func sendFeishuTextMessage(content string) error {
	payload := map[string]interface{}{
		"msg_type": "text",
		"content": map[string]string{
			"text": content,
		},
	}

	data, _ := json.Marshal(payload)
	resp, err := http.Post(config.Cfg.Notice.FeiShu.FeiShuWebhookURL, "application/json", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("发送失败: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	//fmt.Println("飞书响应:", string(body))
	autoLog.Sugar.Infof("飞书响应:%s", string(body))
	return nil
}

// ---------------------- 图片消息 ----------------------

// sendFeiShuImageMessage 保留普通图片通知的入口。
func sendFeiShuImageMessage(imagePath string) error {
	return sendFeiShuImageMessageContext(context.Background(), imagePath)
}

// sendFeiShuImageMessageContext 依次获取令牌、上传图片并发送 webhook，三次请求共用本轮上下文。
func sendFeiShuImageMessageContext(ctx context.Context, imagePath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg := config.Cfg.Notice.FeiShu
	payload, _ := json.Marshal(map[string]string{"app_id": cfg.AppID, "app_secret": cfg.AppSecret})
	auth, err := postFeishuImageRequest(ctx, "换取令牌", "https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal", bytes.NewReader(payload), "application/json", "")
	if err != nil {
		return err
	}
	if auth.TenantAccessToken == "" {
		return fmt.Errorf("飞书图片通知未取得租户令牌")
	}
	imageKey, err := uploadFeishuImage(ctx, imagePath, auth.TenantAccessToken)
	if err != nil {
		return err
	}

	// 上传完成后只将 image_key 提交给配置的机器人。
	payload, _ = json.Marshal(map[string]any{"msg_type": "image", "content": map[string]string{"image_key": imageKey}})
	_, err = postFeishuImageRequest(ctx, "投递图片", cfg.FeiShuWebhookURL, bytes.NewReader(payload), "application/json", "")
	return err
}

// uploadFeishuImage 按飞书要求提交图片文件及用途，并校验收到的 image_key。
func uploadFeishuImage(ctx context.Context, imagePath, token string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	file, err := os.Open(imagePath)
	if err != nil {
		return "", fmt.Errorf("无法读取飞书通知图片")
	}
	defer file.Close()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", filepath.Base(imagePath))
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, contextReader{ctx: ctx, reader: file}); err != nil {
		return "", err
	}
	if err := writer.WriteField("image_type", "message"); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	reply, err := postFeishuImageRequest(ctx, "上传图片", FeishuImageUploadURL, &body, writer.FormDataContentType(), token)
	if err != nil {
		return "", err
	}
	if reply.Data.ImageKey == "" {
		return "", fmt.Errorf("飞书图片上传回执缺少 image_key")
	}
	return reply.Data.ImageKey, nil
}

// 飞书开放平台与自定义机器人的回执状态字段不同，兼容两种格式。
type feishuImageReply struct {
	Code              *int   `json:"code"`
	StatusCode        *int   `json:"StatusCode"`
	TenantAccessToken string `json:"tenant_access_token"`
	Data              struct {
		ImageKey string `json:"image_key"`
	} `json:"data"`
}

// postFeishuImageRequest 使用排班上下文等待回执。错误只包含固定阶段与状态码，避免暴露令牌和 webhook 地址。
func postFeishuImageRequest(ctx context.Context, stage, endpoint string, body io.Reader, contentType, token string) (feishuImageReply, error) {
	var result feishuImageReply
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return result, fmt.Errorf("飞书%s地址无效", stage)
	}
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, fmt.Errorf("飞书%s请求失败，请检查网络和通知配置", stage)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return result, fmt.Errorf("飞书%s接口返回 HTTP %d", stage, resp.StatusCode)
	}

	// HTTP 成功仍可能携带平台拒绝原因，只有明确的成功回执才能进入下一阶段。
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || (result.Code == nil && result.StatusCode == nil) {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, fmt.Errorf("飞书%s回执无效", stage)
	}
	for _, code := range []*int{result.Code, result.StatusCode} {
		if code != nil && *code != 0 {
			return result, fmt.Errorf("飞书%s失败，错误码 %d", stage, *code)
		}
	}
	return result, nil
}
