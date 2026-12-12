package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// OneBot 11 协议消息段
type MessageSegment struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

// 私聊请求
type PrivateMsgRequest struct {
	UserID  OneBotID        `json:"user_id"`
	Message json.RawMessage `json:"message"`
}

// OneBotID preserves opaque IDs such as Tencent QQ Bot UUIDs while
// retaining the numeric JSON representation expected by OneBot 11 adapters.
type OneBotID string

func (id OneBotID) MarshalJSON() ([]byte, error) {
	value := strings.TrimSpace(string(id))
	if _, err := strconv.ParseInt(value, 10, 64); err == nil {
		return []byte(value), nil
	}
	return json.Marshal(value)
}

func (id *OneBotID) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err == nil {
		*id = OneBotID(value)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return err
	}
	*id = OneBotID(number.String())
	return nil
}

// 群聊请求
type GroupMsgRequest struct {
	GroupID OneBotID        `json:"group_id"`
	Message json.RawMessage `json:"message"`
}

// OneBot 上报的消息格式
type OneBotEvent struct {
	Time        int64           `json:"time"`
	SelfID      OneBotID        `json:"self_id"`
	PostType    string          `json:"post_type"`
	MessageType string          `json:"message_type,omitempty"`
	SubType     string          `json:"sub_type,omitempty"`
	MessageID   OneBotID        `json:"message_id,omitempty"`
	UserID      OneBotID        `json:"user_id,omitempty"`
	GroupID     OneBotID        `json:"group_id,omitempty"`
	RawMessage  string          `json:"raw_message,omitempty"`
	Message     json.RawMessage `json:"message,omitempty"`
	Sender      struct {
		UserID   OneBotID `json:"user_id"`
		Nickname string   `json:"nickname"`
		Card     string   `json:"card"`
	} `json:"sender,omitempty"`
}

// 消息处理回调函数类型
type MessageHandler func(event *OneBotEvent)

// 消息处理器列表
var (
	oneBotHandlers   []MessageHandler
	oneBotHandlerMu  sync.RWMutex
	oneBotHTTPClient = &http.Client{Timeout: 10 * time.Second}
)

// RegisterOneBotHandler 注册消息处理回调
func RegisterOneBotHandler(handler MessageHandler) {
	if handler == nil {
		return
	}
	oneBotHandlerMu.Lock()
	defer oneBotHandlerMu.Unlock()
	oneBotHandlers = append(oneBotHandlers, handler)
}

// HandleOneBotEvent 处理 OneBot 上报的事件（供 gin 路由调用）
func HandleOneBotEvent(c *gin.Context) {
	// 验证签名（如果配置了 secret）
	secret := config.Cfg.Notice.OneBot.Secret
	if secret != "" {
		signature := c.GetHeader("X-Signature")
		if signature == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing signature"})
			return
		}
		// 验证签名
		body, err := c.GetRawData()
		if err != nil {
			autoLog.Sugar.Errorf("读取 OneBot 上报 body 失败: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": "read body failed"})
			return
		}
		if !verifyOneBotSignature(secret, body, signature) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
			return
		}
		// 重新设置 body
		c.Request.Body = io.NopCloser(bytes.NewBuffer(body))
	}

	var event OneBotEvent
	if err := c.ShouldBindJSON(&event); err != nil {
		autoLog.Sugar.Errorf("解析 OneBot 消息失败: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}

	// 只处理消息事件
	if event.PostType == "message" {
		if strings.TrimSpace(event.RawMessage) != "" {
			autoLog.Sugar.Infof("收到 OneBot 消息: UserID=%s, GroupID=%s, Message=%s",
				event.UserID, event.GroupID, event.RawMessage)

			oneBotHandlerMu.RLock()
			handlers := append([]MessageHandler(nil), oneBotHandlers...)
			oneBotHandlerMu.RUnlock()
			for _, handler := range handlers {
				eventCopy := copyOneBotEvent(event)
				go handler(&eventCopy)
			}
		}

	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func copyOneBotEvent(event OneBotEvent) OneBotEvent {
	eventCopy := event
	if event.Message != nil {
		eventCopy.Message = append(json.RawMessage(nil), event.Message...)
	}
	return eventCopy
}

// verifyOneBotSignature 验证 OneBot 上报的签名
func verifyOneBotSignature(secret string, payload []byte, signature string) bool {
	parts := strings.SplitN(signature, "=", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "sha1") {
		return false
	}
	signature = strings.ToLower(parts[1])

	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write(payload)
	expected := fmt.Sprintf("%x", mac.Sum(nil))

	return subtle.ConstantTimeCompare([]byte(signature), []byte(expected)) == 1
}

type oneBotAPIResult struct {
	Status  string          `json:"status"`
	RetCode int             `json:"retcode"`
	Msg     string          `json:"msg"`
	Wording string          `json:"wording"`
	Message json.RawMessage `json:"message"`
}

func oneBotAPIURL(path string) (string, error) {
	apiBase := strings.TrimSpace(config.Cfg.Notice.OneBot.APIBase)
	if apiBase == "" {
		return "", fmt.Errorf("OneBot APIBase 未配置")
	}

	return strings.TrimRight(apiBase, "/") + "/" + strings.TrimLeft(path, "/"), nil
}

func oneBotLimitResponse(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len([]rune(text)) <= 300 {
		return text
	}
	runes := []rune(text)
	return string(runes[:300]) + "..."
}

func oneBotResultMessage(result oneBotAPIResult) string {
	for _, text := range []string{result.Msg, result.Wording} {
		text = strings.TrimSpace(text)
		if text != "" {
			return text
		}
	}
	if len(result.Message) == 0 {
		return ""
	}
	var message string
	if err := json.Unmarshal(result.Message, &message); err == nil {
		return strings.TrimSpace(message)
	}
	return oneBotLimitResponse(result.Message)
}

func oneBotResultSummary(result oneBotAPIResult, body []byte) string {
	var parts []string
	if result.Status != "" {
		parts = append(parts, "status="+result.Status)
	}
	parts = append(parts, fmt.Sprintf("retcode=%d", result.RetCode))
	if msg := oneBotResultMessage(result); msg != "" {
		parts = append(parts, "msg="+msg)
	}
	if len(parts) > 1 || result.Status != "" {
		return strings.Join(parts, ", ")
	}
	return oneBotLimitResponse(body)
}

// oneBotDoPost 统一请求
func oneBotDoPost(path string, data interface{}) error {
	return oneBotDoPostContext(context.Background(), path, data)
}

// oneBotDoPostContext 让值班表能取消在途图片发送，复用已有 HTTP 超时和适配器回执校验。
func oneBotDoPostContext(ctx context.Context, path string, data interface{}) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	url, err := oneBotAPIURL(path)
	if err != nil {
		return err
	}
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化请求失败: %w", err)
	}

	//autoLog.Sugar.Infof("OneBot 请求: %s, body: %s", url, string(b))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("创建请求失败: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if config.Cfg.Notice.OneBot.Token != "" {
		req.Header.Set("Authorization", "Bearer "+config.Cfg.Notice.OneBot.Token)
	}

	resp, err := oneBotHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("OneBot 请求失败: POST %s: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取 OneBot 响应失败: %w", err)
	}
	//autoLog.Sugar.Infof("OneBot 响应: HTTP %d, body: %s", resp.StatusCode, string(body))

	// 如果响应体为空，直接返回成功
	if len(body) == 0 {
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		return fmt.Errorf("OneBot 请求失败: POST %s HTTP %d，响应为空", path, resp.StatusCode)
	}

	var result oneBotAPIResult
	if err := json.Unmarshal(body, &result); err != nil {
		// 如果不是 OneBot 标准格式，检查 HTTP 状态码
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		return fmt.Errorf("OneBot 请求失败: POST %s HTTP %d，响应: %s", path, resp.StatusCode, oneBotLimitResponse(body))
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("OneBot 请求失败: POST %s HTTP %d (%s)", path, resp.StatusCode, oneBotResultSummary(result, body))
	}

	if result.RetCode != 0 {
		return fmt.Errorf("OneBot 返回错误: %s (retcode: %d)", oneBotResultMessage(result), result.RetCode)
	}

	if result.Status != "" && !strings.EqualFold(result.Status, "ok") && !strings.EqualFold(result.Status, "async") {
		return fmt.Errorf("OneBot 返回失败状态: status=%s, msg=%s", result.Status, oneBotResultMessage(result))
	}

	return nil
}

func oneBotMarshalSegments(segments []MessageSegment) (json.RawMessage, error) {
	msgBytes, err := json.Marshal(segments)
	if err != nil {
		return nil, fmt.Errorf("序列化消息失败: %w", err)
	}
	return json.RawMessage(msgBytes), nil
}

func oneBotTextMessage(text string) (json.RawMessage, error) {
	return oneBotMarshalSegments([]MessageSegment{
		{Type: "text", Data: map[string]string{"text": text}},
	})
}

func oneBotImageMessage(imagePath, summary string) (json.RawMessage, error) {
	imgBytes, err := os.ReadFile(imagePath)
	if err != nil {
		return nil, fmt.Errorf("读取图片失败: %w", err)
	}
	b64 := base64.StdEncoding.EncodeToString(imgBytes)

	// 支持 summary 的适配器会显示图片摘要，普通图片继续仅提交原始文件。
	data := map[string]string{"file": "base64://" + b64}
	if summary != "" {
		data["summary"] = summary
	}
	return oneBotMarshalSegments([]MessageSegment{{Type: "image", Data: data}})
}

func oneBotSendPrivateTextTo(userID string, text string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("未配置接收消息的QQ号")
	}

	message, err := oneBotTextMessage(text)
	if err != nil {
		return err
	}

	body := PrivateMsgRequest{
		UserID:  OneBotID(userID),
		Message: message,
	}
	return oneBotDoPost("/send_private_msg", body)
}

func oneBotConfiguredUserID(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("未配置接收消息的QQ号")
	}
	return value, nil
}

// oneBotSendPrivateImageTo 保留历史调用签名，使用后台上下文发送私聊图片。
func oneBotSendPrivateImageTo(userID, imagePath, summary string) error {
	return oneBotSendPrivateImageToContext(context.Background(), userID, imagePath, summary)
}

// oneBotSendPrivateImageToContext 把本次发图的上下文传递给私聊请求。
func oneBotSendPrivateImageToContext(ctx context.Context, userID, imagePath, summary string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("未配置接收消息的QQ号")
	}

	message, err := oneBotImageMessage(imagePath, summary)
	if err != nil {
		return err
	}

	body := PrivateMsgRequest{
		UserID:  OneBotID(userID),
		Message: message,
	}
	return oneBotDoPostContext(ctx, "/send_private_msg", body)
}

func oneBotSendGroupTextTo(groupID string, text string) error {
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return fmt.Errorf("未配置群号")
	}

	message, err := oneBotTextMessage(text)
	if err != nil {
		return err
	}

	body := GroupMsgRequest{
		GroupID: OneBotID(groupID),
		Message: message,
	}
	return oneBotDoPost("/send_group_msg", body)
}

// oneBotSendGroupImageTo 保留历史调用签名，使用后台上下文发送群聊图片。
func oneBotSendGroupImageTo(groupID, imagePath, summary string) error {
	return oneBotSendGroupImageToContext(context.Background(), groupID, imagePath, summary)
}

// oneBotSendGroupImageToContext 把本次发图的上下文传递给群聊请求。
func oneBotSendGroupImageToContext(ctx context.Context, groupID, imagePath, summary string) error {
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return fmt.Errorf("未配置群号")
	}

	message, err := oneBotImageMessage(imagePath, summary)
	if err != nil {
		return err
	}

	body := GroupMsgRequest{
		GroupID: OneBotID(groupID),
		Message: message,
	}
	return oneBotDoPostContext(ctx, "/send_group_msg", body)
}

func oneBotSendGroupAtTextTo(groupID, userID string, text string) error {
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return fmt.Errorf("未配置群号")
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return oneBotSendGroupTextTo(groupID, text)
	}

	message, err := oneBotMarshalSegments([]MessageSegment{
		{Type: "at", Data: map[string]string{"qq": userID}},
		{Type: "text", Data: map[string]string{"text": " " + text}},
	})
	if err != nil {
		return err
	}

	body := GroupMsgRequest{
		GroupID: OneBotID(groupID),
		Message: message,
	}
	return oneBotDoPost("/send_group_msg", body)
}

// OneBotSendText 默认发送文字。配置了群号时优先发送到群，未配置群号时退回私聊。
func OneBotSendText(text string) error {
	if strings.TrimSpace(config.Cfg.Notice.OneBot.GroupNum) != "" {
		return OneBotSendGroupText(text)
	}
	return OneBotSendPrivateText(text)
}

// OneBotSendWithImage 默认发送图片。配置了群号时优先发送到群，未配置群号时退回私聊。
func OneBotSendWithImage(imagePath string) error {
	return oneBotSendWithImageSummary(imagePath, "")
}

// oneBotSendWithImageSummary 与普通图片共用群聊优先规则，只生成一个图片消息段。
func oneBotSendWithImageSummary(imagePath, summary string) error {
	return oneBotSendWithImageSummaryContext(context.Background(), imagePath, summary)
}

// oneBotSendWithImageSummaryContext 发送一张带阶段摘要的图片，根据默认设置选择目标。
func oneBotSendWithImageSummaryContext(ctx context.Context, imagePath, summary string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(config.Cfg.Notice.OneBot.GroupNum) != "" {
		return oneBotSendGroupImageToContext(ctx, config.Cfg.Notice.OneBot.GroupNum, imagePath, summary)
	}
	return oneBotSendPrivateImageToContext(ctx, config.Cfg.Notice.OneBot.QQNum, imagePath, summary)
}

// OneBotReplyText 按上报消息来源回复：群消息回原群，私聊消息回原用户。
func OneBotReplyText(event *OneBotEvent, text string) error {
	text = FormatNoticeText(text)
	if event == nil {
		return OneBotSendText(text)
	}

	if event.GroupID != "" || event.MessageType == "group" {
		if event.GroupID == "" {
			return OneBotSendText(text)
		}
		return oneBotSendGroupAtTextTo(string(event.GroupID), string(event.UserID), text)
	}

	if event.UserID != "" {
		return oneBotSendPrivateTextTo(string(event.UserID), text)
	}
	return OneBotSendText(text)
}

// OneBotSendPrivateText 私聊文字
func OneBotSendPrivateText(text string) error {
	userID, err := oneBotConfiguredUserID(config.Cfg.Notice.OneBot.QQNum)
	if err != nil {
		return err
	}
	return oneBotSendPrivateTextTo(userID, text)
}

// OneBotSendPrivateWithImage 私聊图片
func OneBotSendPrivateWithImage(imagePath string) error {
	return oneBotSendPrivateImageTo(config.Cfg.Notice.OneBot.QQNum, imagePath, "")
}

// OneBotSendGroupText 群聊文字
func OneBotSendGroupText(text string) error {
	return oneBotSendGroupTextTo(config.Cfg.Notice.OneBot.GroupNum, text)
}

// OneBotSendGroupWithImage 群聊图片
func OneBotSendGroupWithImage(imagePath string) error {
	return oneBotSendGroupImageTo(config.Cfg.Notice.OneBot.GroupNum, imagePath, "")
}

// OneBotSendGroupAtText 群聊 @某人 + 文字
func OneBotSendGroupAtText(userID int64, text string) error {
	return oneBotSendGroupAtTextTo(config.Cfg.Notice.OneBot.GroupNum, strconv.FormatInt(userID, 10), text)
}

// FormatOneBotMessage 格式化消息用于日志显示
func FormatOneBotMessage(event *OneBotEvent) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("[%s]", time.Unix(event.Time, 0).Format("2006-01-02 15:04:05")))

	if event.GroupID != "" {
		parts = append(parts, fmt.Sprintf("群:%s", event.GroupID))
	}
	if event.Sender.Nickname != "" {
		parts = append(parts, fmt.Sprintf("用户:%s(%s)", event.Sender.Nickname, event.UserID))
	} else {
		parts = append(parts, fmt.Sprintf("用户:%s", event.UserID))
	}
	parts = append(parts, fmt.Sprintf("消息:%s", event.RawMessage))

	return strings.Join(parts, " ")
}
