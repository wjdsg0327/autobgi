package Notice

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"auto-bgi/autoLog"
	"github.com/gorilla/websocket"
)

const (
	// QQBotTargetUser 表示 QQ C2C（单聊）目标。
	QQBotTargetUser = "user"
	// QQBotTargetGroup 表示 QQ 群聊目标。
	QQBotTargetGroup = "group"
	// qqBotDefaultAPIBase 是官方 QQ Bot v2 统一请求地址。
	qqBotDefaultAPIBase = "https://api.bot.qq.com"
	// qqBotDefaultTokenBase 是官方 QQ Bot v2 获取 access_token 的地址。
	qqBotDefaultTokenBase = "https://api.bot.qq.com"
	// qqBotDefaultIntents 只订阅 C2C 和群消息事件。
	qqBotDefaultIntents int64 = 1 << 25
)

// ErrQQBotNotInitialized 表示调用 QQBot 接口前尚未建立默认客户端。
var ErrQQBotNotInitialized = errors.New("QQ Bot 未初始化")

// QQBotConfig 是 QQ 官方机器人传输层配置。
//
// AppID 和 ClientSecret 用于换取 access_token。AppSecret 是
// ClientSecret 的兼容别名，二者同时填写时优先使用 ClientSecret。
// GatewayURL、APIBase 为空时会使用官方默认地址；HTTPClient、Dialer
// 主要用于测试或需要自定义代理的调用方。
type QQBotConfig struct {
	AppID        string
	ClientSecret string
	AppSecret    string
	UserOpenID   string
	GroupOpenID  string
	GatewayURL   string
	APIBase      string
	// TokenURL 为空时，官方地址使用 api.bot.qq.com；自定义 APIBase 时默认复用该地址，便于代理和测试。
	TokenURL          string
	Intents           int64
	AccessToken       string
	HTTPClient        *http.Client
	Dialer            *websocket.Dialer
	HeartbeatInterval time.Duration
	ReconnectMin      time.Duration
	ReconnectMax      time.Duration
}

// QQBotEvent 是官方消息事件的统一表示。
// Data 和 Raw 保留原始 JSON，便于上层读取官方事件中的扩展字段。
type QQBotEvent struct {
	ID          string          `json:"id,omitempty"`
	Type        string          `json:"type,omitempty"`
	Data        json.RawMessage `json:"data,omitempty"`
	Raw         json.RawMessage `json:"raw,omitempty"`
	UserOpenID  string          `json:"user_open_id,omitempty"`
	GroupOpenID string          `json:"group_open_id,omitempty"`
	MessageID   string          `json:"message_id,omitempty"`
	Content     string          `json:"content,omitempty"`
	EventID     string          `json:"event_id,omitempty"`
	MsgSeq      int             `json:"msg_seq,omitempty"`
	Sequence    int64           `json:"sequence,omitempty"`
}

// QQBotHandler 是 QQ 消息事件回调函数类型。
type QQBotHandler func(event *QQBotEvent)

// QQBot 是官方 QQ Bot v2 的客户端。通过 NewQQBot 创建实例，或使用
// InitQQBot 初始化包级默认实例并调用 SendQQText 等便捷函数。
type QQBot struct {
	cfg QQBotConfig

	lifecycleMu sync.Mutex
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup

	stateMu sync.RWMutex
	// 多个发送请求可等待同一轮令牌刷新，值班表取消时能提前结束等待。
	tokenRefreshDone chan struct{}
	accessToken      string
	tokenExpiry      time.Time
	sessionID        string
	sequence         int64
	conn             *websocket.Conn

	writeMu sync.Mutex
}

var (
	qqBotDefaultMu sync.RWMutex
	qqBotDefault   *QQBot

	qqBotHandlersMu sync.RWMutex
	qqBotHandlers   []QQBotHandler

	// qqBotSeenMessages 保存近期已分发的消息，避免 Gateway 重复投递导致命令重复执行。
	qqBotSeenMessages = struct {
		sync.Mutex
		items map[string]time.Time
	}{items: make(map[string]time.Time)}
)

const (
	// qqBotSeenMessageTTL 覆盖官方被动消息的最长有效期，并限制去重缓存增长。
	qqBotSeenMessageTTL = time.Hour
	qqBotSeenMessageMax = 4096
)

// RegisterQQBotHandler 注册官方 QQ 消息回调。回调会在独立 goroutine 中执行。
func RegisterQQBotHandler(handler QQBotHandler) {
	if handler == nil {
		return
	}
	qqBotHandlersMu.Lock()
	qqBotHandlers = append(qqBotHandlers, handler)
	qqBotHandlersMu.Unlock()
}

// NewQQBot 创建一个未启动的 QQ Bot 客户端。
func NewQQBot(cfg QQBotConfig) *QQBot {
	configuredAPIBase := strings.TrimRight(strings.TrimSpace(cfg.APIBase), "/")
	if configuredAPIBase == "" {
		cfg.APIBase = qqBotDefaultAPIBase
	} else {
		cfg.APIBase = configuredAPIBase
	}
	if strings.TrimSpace(cfg.TokenURL) == "" {
		if configuredAPIBase == "" || configuredAPIBase == qqBotDefaultAPIBase {
			cfg.TokenURL = qqBotDefaultTokenBase + "/app/getAppAccessToken"
		} else {
			cfg.TokenURL = configuredAPIBase + "/app/getAppAccessToken"
		}
	}
	if cfg.Intents == 0 {
		cfg.Intents = qqBotDefaultIntents
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	if cfg.Dialer == nil {
		cfg.Dialer = websocket.DefaultDialer
	}
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 0 // 使用 Hello 返回的间隔。
	}
	if cfg.ReconnectMin <= 0 {
		cfg.ReconnectMin = time.Second
	}
	if cfg.ReconnectMax <= 0 {
		cfg.ReconnectMax = 30 * time.Second
	}
	if cfg.ReconnectMax < cfg.ReconnectMin {
		cfg.ReconnectMax = cfg.ReconnectMin
	}
	return &QQBot{cfg: cfg}
}

// InitQQBot 初始化并启动包级默认 QQ Bot。
// 当 AppID 和密钥都为空时只保存客户端而不连接，便于未配置时安全启动。
func InitQQBot(cfg QQBotConfig) error {
	CloseQQBot()
	bot := NewQQBot(cfg)
	qqBotDefaultMu.Lock()
	qqBotDefault = bot
	qqBotDefaultMu.Unlock()

	if strings.TrimSpace(cfg.AppID) == "" && strings.TrimSpace(bot.clientSecret()) == "" && strings.TrimSpace(cfg.AccessToken) == "" {
		return nil
	}
	if strings.TrimSpace(cfg.AppID) == "" && strings.TrimSpace(cfg.AccessToken) == "" {
		return errors.New("QQ Bot AppID 未配置")
	}
	if strings.TrimSpace(bot.clientSecret()) == "" && strings.TrimSpace(cfg.AccessToken) == "" {
		return errors.New("QQ Bot ClientSecret 未配置")
	}
	if strings.TrimSpace(cfg.UserOpenID) == "" && strings.TrimSpace(cfg.GroupOpenID) == "" {
		// 没有接收目标时仍启动 Gateway，便于通过私聊事件获取首次绑定所需的 OpenID。
		qqBotLogInfo("官方 QQ Bot 尚未配置 UserOpenID 或 GroupOpenID，可私聊发送 获取OpenID")
	}
	return bot.Start()
}

// InitQQBotWithCredentials 是使用 AppID 和 ClientSecret 初始化 QQ Bot 的便捷函数。
func InitQQBotWithCredentials(appID, clientSecret string) error {
	return InitQQBot(QQBotConfig{AppID: appID, ClientSecret: clientSecret})
}

// CloseQQBot 停止包级默认 QQ Bot，并关闭当前 Gateway 连接。
func CloseQQBot() {
	qqBotDefaultMu.Lock()
	bot := qqBotDefault
	qqBotDefault = nil
	qqBotDefaultMu.Unlock()
	if bot != nil {
		bot.Close()
	}
}

// Start 获取 token 并在后台启动 Gateway 重连循环。
func (b *QQBot) Start() error {
	if b == nil {
		return errors.New("QQ Bot 实例为空")
	}
	b.lifecycleMu.Lock()
	defer b.lifecycleMu.Unlock()
	if b.cancel != nil {
		return nil
	}
	if _, err := b.ensureAccessToken(context.Background()); err != nil {
		return err
	}
	b.ctx, b.cancel = context.WithCancel(context.Background())
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		b.gatewayLoop()
	}()
	return nil
}

// Close 停止客户端并等待后台重连循环退出。
func (b *QQBot) Close() {
	if b == nil {
		return
	}
	b.lifecycleMu.Lock()
	defer b.lifecycleMu.Unlock()
	if b.cancel != nil {
		b.cancel()
	}
	b.stateMu.Lock()
	conn := b.conn
	b.conn = nil
	b.stateMu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	b.wg.Wait()
	// 主动关闭后重新启动应建立新会话，网络异常重连则仍会在本次运行中 Resume。
	b.clearGatewaySession()
	// 清空取消函数，使同一个客户端可以在关闭后再次 Start。
	b.cancel = nil
	b.ctx = nil
}

// HandleQQBotEvent 解析并分发 Gateway 事件到已注册的回调。
// 该函数也可用于 HTTP/WebSocket 适配层测试，不要求默认客户端已启动。
func HandleQQBotEvent(payload []byte) error {
	return dispatchQQBotPayload(payload)
}

// Handle 是 HandleQQBotEvent 的简短别名，便于命令机器人适配层直接注册。
func Handle(payload []byte) error {
	return HandleQQBotEvent(payload)
}

// HandleEvent 解析并分发单个 Gateway 事件。
func (b *QQBot) HandleEvent(payload []byte) error {
	return dispatchQQBotPayload(payload)
}

// SendQQText 按配置发送主动文本，配置群 OpenID 时优先发送到群，否则发送给用户。
func SendQQText(text string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.SendText(text)
}

// SendQQTextTo 向指定用户或群发送主动文本。targetType 可使用 user/group。
func SendQQTextTo(targetType, targetID, text string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.SendTextTo(targetType, targetID, text)
}

// SendQQMarkdownText 按配置发送主动 Markdown 消息，供统一通知模板使用。
func SendQQMarkdownText(text string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.SendMarkdownText(text)
}

// SendQQMarkdownTextTo 向指定用户或群发送主动 Markdown 消息。
func SendQQMarkdownTextTo(targetType, targetID, text string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.SendMarkdownTextTo(targetType, targetID, text)
}

// QQBotMenuItem 描述官方全局自定义菜单项。
// 一级 type 可用 send_message/link/menu，二级只能用 send_message/link。
type QQBotMenuItem struct {
	Name         string          `json:"name"`
	Type         string          `json:"type"`
	SendMessage  string          `json:"send_message,omitempty"`
	Link         string          `json:"link,omitempty"`
	SubMenuItems []QQBotMenuItem `json:"sub_menu_items,omitempty"`
}

// UpdateQQMenu 用 PUT /v2/menu 整体覆盖单聊全局自定义菜单（官方限频 5 QPM）。
func UpdateQQMenu(items []QQBotMenuItem) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return ErrQQBotNotInitialized
	}
	body := map[string]interface{}{"menu": map[string]interface{}{"items": items}}
	var response struct {
		Version *int64 `json:"version"`
	}
	if err := bot.doAPIRequest(context.Background(), http.MethodPut, "/v2/menu", body, &response); err != nil {
		return err
	}
	// 官方接口返回递增版本号，记录它便于区分“接口已更新”和“QQ 客户端尚未刷新”。
	if response.Version == nil {
		return errors.New("QQ Bot 菜单更新响应缺少 version，无法确认平台是否已接受")
	}
	qqBotLogInfo("官方 QQ 自定义菜单已更新，版本=%d", *response.Version)
	return nil
}

// SendQQImage 按配置上传并发送本地图片。
func SendQQImage(imagePath string) error {
	return sendQQImageContext(context.Background(), imagePath)
}

// sendQQImageContext 保留默认目标和上传协议，让整个截图发送共用调用方的时限。
func sendQQImageContext(ctx context.Context, imagePath string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.sendImageContext(ctx, imagePath)
}

// SendQQImageTo 向指定用户或群上传并发送本地图片。
func SendQQImageTo(targetType, targetID, imagePath string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.SendImageTo(targetType, targetID, imagePath)
}

// ReplyQQText 根据收到的事件来源回复文本，支持官方被动回复 msg_id/event_id。
func ReplyQQText(event *QQBotEvent, text string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.ReplyText(event, FormatNoticeText(text))
}

// ReplyQQImage 根据收到的事件来源回复图片，支持官方被动回复 msg_id/event_id。
func ReplyQQImage(event *QQBotEvent, imagePath string) error {
	bot := defaultQQBotInstance()
	if bot == nil {
		return errors.New("QQ Bot 未初始化")
	}
	return bot.ReplyImage(event, imagePath)
}

// SendText 按配置发送主动文本。
func (b *QQBot) SendText(text string) error {
	if b == nil {
		return errors.New("QQ Bot 实例为空")
	}
	if groupID := strings.TrimSpace(b.cfg.GroupOpenID); groupID != "" {
		return b.sendMessage(QQBotTargetGroup, groupID, qqBotTextPayload(text, "", ""))
	}
	if userID := strings.TrimSpace(b.cfg.UserOpenID); userID != "" {
		return b.sendMessage(QQBotTargetUser, userID, qqBotTextPayload(text, "", ""))
	}
	return errors.New("QQ Bot 未配置 UserOpenID 或 GroupOpenID")
}

// SendTextTo 向指定用户或群发送主动文本。
func (b *QQBot) SendTextTo(targetType, targetID, text string) error {
	return b.sendMessage(targetType, targetID, qqBotTextPayload(text, "", ""))
}

// SendMarkdownText 按配置发送主动 Markdown 消息。
func (b *QQBot) SendMarkdownText(text string) error {
	if b == nil {
		return errors.New("QQ Bot 实例为空")
	}
	if groupID := strings.TrimSpace(b.cfg.GroupOpenID); groupID != "" {
		return b.sendMessage(QQBotTargetGroup, groupID, qqBotMarkdownPayload(text, "", ""))
	}
	if userID := strings.TrimSpace(b.cfg.UserOpenID); userID != "" {
		return b.sendMessage(QQBotTargetUser, userID, qqBotMarkdownPayload(text, "", ""))
	}
	return errors.New("QQ Bot 未配置 UserOpenID 或 GroupOpenID")
}

// SendMarkdownTextTo 向指定用户或群发送主动 Markdown 消息。
func (b *QQBot) SendMarkdownTextTo(targetType, targetID, text string) error {
	return b.sendMessage(targetType, targetID, qqBotMarkdownPayload(text, "", ""))
}

// SendImage 按配置上传并发送本地图片。
func (b *QQBot) SendImage(imagePath string) error {
	return b.sendImageContext(context.Background(), imagePath)
}

// sendImageContext 选择配置的群或私聊目标，再以同一上下文上传并投递。
func (b *QQBot) sendImageContext(ctx context.Context, imagePath string) error {
	if b == nil {
		return errors.New("QQ Bot 实例为空")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if groupID := strings.TrimSpace(b.cfg.GroupOpenID); groupID != "" {
		return b.sendImageWithReplyContext(ctx, QQBotTargetGroup, groupID, imagePath, "", "")
	}
	if userID := strings.TrimSpace(b.cfg.UserOpenID); userID != "" {
		return b.sendImageWithReplyContext(ctx, QQBotTargetUser, userID, imagePath, "", "")
	}
	return errors.New("QQ Bot 未配置 UserOpenID 或 GroupOpenID")
}

// SendImageTo 向指定用户或群上传并发送本地图片。
func (b *QQBot) SendImageTo(targetType, targetID, imagePath string) error {
	return b.sendImageWithReply(targetType, targetID, imagePath, "", "")
}

// ReplyText 根据事件来源回复文本。
func (b *QQBot) ReplyText(event *QQBotEvent, text string) error {
	if event == nil {
		return b.SendText(text)
	}
	targetType, targetID, err := qqBotEventTarget(event)
	if err != nil {
		return err
	}
	// 官方接口要求 msg_id 与 event_id 二选一；消息事件优先使用消息 ID，
	// 只有没有消息 ID 时才使用 Gateway 或事件体提供的 event_id。
	msgID, eventID := qqBotReplyIDs(event)
	return b.sendMessage(targetType, targetID, qqBotTextPayload(text, msgID, eventID))
}

// ReplyImage 根据事件来源回复图片。
func (b *QQBot) ReplyImage(event *QQBotEvent, imagePath string) error {
	if event == nil {
		return b.SendImage(imagePath)
	}
	targetType, targetID, err := qqBotEventTarget(event)
	if err != nil {
		return err
	}
	msgID, eventID := qqBotReplyIDs(event)
	return b.sendImageWithReply(targetType, targetID, imagePath, msgID, eventID)
}

// qqBotReplyIDs 根据事件内容选择一个官方被动回复关联 ID。
func qqBotReplyIDs(event *QQBotEvent) (msgID, eventID string) {
	if event == nil {
		return "", ""
	}
	if value := strings.TrimSpace(event.MessageID); value != "" {
		return value, ""
	}
	return "", strings.TrimSpace(event.EventID)
}

type qqBotSendPayload struct {
	MsgType  int            `json:"msg_type"`
	Content  string         `json:"content,omitempty"`
	MsgID    string         `json:"msg_id,omitempty"`
	EventID  string         `json:"event_id,omitempty"`
	MsgSeq   int            `json:"msg_seq,omitempty"`
	Media    *qqBotMedia    `json:"media,omitempty"`
	Markdown *qqBotMarkdown `json:"markdown,omitempty"`
}

// qqBotMarkdown 保存官方 QQ Bot Markdown 消息体。
type qqBotMarkdown struct {
	Content string `json:"content,omitempty"`
}

type qqBotMedia struct {
	FileInfo string `json:"file_info,omitempty"`
}

// qqBotUploadPart 保存预上传接口返回的分片地址及兼容索引字段。
// 官方字段是 index，部分代理或旧实现会返回 part_index/part_number。
type qqBotUploadPart struct {
	Index        *int            `json:"index"`
	PartIndex    *int            `json:"part_index"`
	PartNumber   *int            `json:"part_number"`
	BlockSize    json.RawMessage `json:"block_size"`
	PresignedURL string          `json:"presigned_url"`
	UploadURL    string          `json:"upload_url"`
	URL          string          `json:"url"`
}

// qqBotUploadPartPlan 保存一个分片的上传地址和确认序号。
// 本地数据按 parts 数组顺序读取，finishIndex 保留服务端返回的原值，
// 因为部分 QQ 接口实际要求 upload_part_finish 使用返回的 1 基 index。
type qqBotUploadPartPlan struct {
	part        qqBotUploadPart
	finishIndex int
}

// qqBotUploadPartPlans 生成分片上传计划。
// 官方文档规定 index 为 0..N-1，但部分 QQ 代理会返回 1..N 或跳号。
// 预签名地址与 parts 数组顺序对应，因此本地数据始终按数组顺序读取。
// finishIndex 始终保留服务端编号，不在请求 upload_part_finish 时擅自减一。
func qqBotUploadPartPlans(parts []qqBotUploadPart) ([]qqBotUploadPartPlan, error) {
	if len(parts) == 0 {
		return nil, errors.New("QQ 图片预上传响应缺少分片地址")
	}

	plans := make([]qqBotUploadPartPlan, len(parts))
	seen := make(map[int]struct{}, len(parts))
	for i, part := range parts {
		index := i
		switch {
		case part.Index != nil:
			index = *part.Index
		case part.PartIndex != nil:
			index = *part.PartIndex
		case part.PartNumber != nil:
			// 保留兼容字段的原值；确认接口可能要求与响应相同的编号基准。
			index = *part.PartNumber
		}
		if index < 0 {
			return nil, fmt.Errorf("QQ 图片预上传返回无效分片索引: %d", index)
		}
		if _, exists := seen[index]; exists {
			return nil, fmt.Errorf("QQ 图片预上传分片索引重复: %d", index)
		}
		seen[index] = struct{}{}
		plans[i] = qqBotUploadPartPlan{
			part:        part,
			finishIndex: index,
		}
	}
	return plans, nil
}

func qqBotTextPayload(content, msgID, eventID string) qqBotSendPayload {
	payload := qqBotSendPayload{MsgType: 0, Content: content, MsgID: msgID, EventID: eventID}
	if strings.TrimSpace(msgID) != "" || strings.TrimSpace(eventID) != "" {
		// 官方接口默认序号为 1，这里显式传递便于按 msg_id + msg_seq 去重。
		payload.MsgSeq = 1
	}
	return payload
}

// qqBotMarkdownPayload 构造官方 QQ Bot Markdown 消息载荷。
func qqBotMarkdownPayload(content, msgID, eventID string) qqBotSendPayload {
	payload := qqBotSendPayload{MsgType: 2, MsgID: msgID, EventID: eventID, Markdown: &qqBotMarkdown{Content: content}}
	if strings.TrimSpace(msgID) != "" || strings.TrimSpace(eventID) != "" {
		// 官方接口默认序号为 1，这里显式传递便于按 msg_id + msg_seq 去重。
		payload.MsgSeq = 1
	}
	return payload
}

func (b *QQBot) sendMessage(targetType, targetID string, payload qqBotSendPayload) error {
	return b.sendMessageContext(context.Background(), targetType, targetID, payload)
}

// sendMessageContext 让上传完成后的媒体消息也响应调用方的取消。
func (b *QQBot) sendMessageContext(ctx context.Context, targetType, targetID string, payload qqBotSendPayload) error {
	if b == nil {
		return errors.New("QQ Bot 实例为空")
	}
	targetType, err := normalizeQQBotTarget(targetType)
	if err != nil {
		return err
	}
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return errors.New("QQ Bot 目标 OpenID 为空")
	}
	requestPath := fmt.Sprintf("/v2/%s/%s/messages", qqBotAPITarget(targetType), url.PathEscape(targetID))
	return b.doAPIRequest(ctx, http.MethodPost, requestPath, payload, nil)
}

// sendImageWithReply 保留历史调用签名，使用后台上下文发送图片。
func (b *QQBot) sendImageWithReply(targetType, targetID, imagePath, msgID, eventID string) error {
	return b.sendImageWithReplyContext(context.Background(), targetType, targetID, imagePath, msgID, eventID)
}

// sendImageWithReplyContext 在同一上下文内完成预上传、分片、合并和消息投递。
func (b *QQBot) sendImageWithReplyContext(ctx context.Context, targetType, targetID, imagePath, msgID, eventID string) error {
	if b == nil {
		return errors.New("QQ Bot 实例为空")
	}
	fileInfo, err := b.uploadImage(ctx, targetType, targetID, imagePath)
	if err != nil {
		return err
	}
	payload := qqBotSendPayload{
		MsgType: 7,
		MsgID:   msgID,
		EventID: eventID,
		Media:   &qqBotMedia{FileInfo: fileInfo},
	}
	if strings.TrimSpace(msgID) != "" || strings.TrimSpace(eventID) != "" {
		// 官方接口默认序号为 1，这里显式传递便于按 msg_id + msg_seq 去重。
		payload.MsgSeq = 1
	}
	return b.sendMessageContext(ctx, targetType, targetID, payload)
}

func (b *QQBot) uploadImage(ctx context.Context, targetType, targetID, imagePath string) (string, error) {
	if b == nil {
		return "", errors.New("QQ Bot 实例为空")
	}
	targetType, err := normalizeQQBotTarget(targetType)
	if err != nil {
		return "", err
	}
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return "", errors.New("QQ Bot 目标 OpenID 为空")
	}
	data, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("读取 QQ 图片失败: %w", err)
	}
	if len(data) == 0 {
		return "", errors.New("QQ 图片内容为空")
	}
	// 官方 v2 不接受本地文件或 base64 字段，必须先申请分片上传地址。
	fileName := filepath.Base(imagePath)
	fileMD5 := md5.Sum(data)
	fileSHA1 := sha1.Sum(data)
	first := data
	// 官方 md5_10m 定义为文件前 10002432 字节，并非 10MiB。
	const qqBotMD510MSize = 10002432
	if len(first) > qqBotMD510MSize {
		first = first[:qqBotMD510MSize]
	}
	firstMD5 := md5.Sum(first)
	preparePayload := map[string]interface{}{
		"file_type": 1,
		// 官方接口将文件大小定义为字符串，不能直接发送 JSON 数字。
		"file_size": fmt.Sprintf("%d", len(data)),
		"file_name": fileName,
		"md5":       hex.EncodeToString(fileMD5[:]),
		"sha1":      hex.EncodeToString(fileSHA1[:]),
		"md5_10m":   hex.EncodeToString(firstMD5[:]),
	}
	baseTarget := qqBotAPITarget(targetType)
	preparePath := fmt.Sprintf("/v2/%s/%s/upload_prepare", baseTarget, url.PathEscape(targetID))
	var prepared struct {
		UploadID  string            `json:"upload_id"`
		BlockSize json.RawMessage   `json:"block_size"`
		Parts     []qqBotUploadPart `json:"parts"`
	}
	if err := b.doAPIRequest(ctx, http.MethodPost, preparePath, preparePayload, &prepared); err != nil {
		return "", err
	}
	if strings.TrimSpace(prepared.UploadID) == "" {
		return "", errors.New("QQ 图片预上传响应缺少 upload_id")
	}
	blockSize, err := qqBotBlockSize(prepared.BlockSize)
	if err != nil {
		return "", err
	}
	if len(prepared.Parts) == 0 {
		return "", errors.New("QQ 图片预上传响应缺少分片地址")
	}
	// parts 数组中的地址按文件顺序排列；服务端返回的 index 只用于确认请求，
	// 不能拿它直接乘 block_size 计算本地偏移。实际响应可能是 1 基甚至跳号（例如 1、2、3、7）。
	plans, err := qqBotUploadPartPlans(prepared.Parts)
	if err != nil {
		return "", err
	}
	dataOffset := 0
	for partNumber, plan := range plans {
		part := plan.part
		partBlockSize := blockSize
		if len(bytes.TrimSpace(part.BlockSize)) > 0 && !bytes.Equal(bytes.TrimSpace(part.BlockSize), []byte("null")) {
			parsedBlockSize, parseErr := qqBotBlockSize(part.BlockSize)
			if parseErr != nil {
				return "", parseErr
			}
			partBlockSize = parsedBlockSize
		}
		if dataOffset >= len(data) {
			return "", fmt.Errorf("QQ 图片分片 %d 没有可上传的数据", plan.finishIndex)
		}
		// 以 parts 数组顺序累计偏移，兼容服务端返回的非连续索引和每片独立大小。
		start := dataOffset
		end := len(data)
		if partBlockSize < len(data)-start {
			end = start + partBlockSize
		}
		chunk := data[start:end]
		uploadURL := strings.TrimSpace(part.PresignedURL)
		if uploadURL == "" {
			uploadURL = strings.TrimSpace(part.UploadURL)
		}
		if uploadURL == "" {
			uploadURL = strings.TrimSpace(part.URL)
		}
		if uploadURL == "" {
			return "", fmt.Errorf("QQ 图片分片 %d 缺少预签名地址", plan.finishIndex)
		}
		if err := b.putUploadPart(ctx, uploadURL, chunk); err != nil {
			return "", fmt.Errorf("QQ 图片分片 %d 上传失败: %w", plan.finishIndex, err)
		}
		partMD5 := md5.Sum(chunk)
		actualPartSize := len(chunk)
		// 记录确认请求的大小，便于排查 QQ 接口返回 850012 时的分片参数。
		// 这里只记录长度和序号，不记录图片内容或完整校验值。
		qqBotLogInfo("QQ 图片分片确认请求: part=%d, index=%d, actual_size=%d, declared_size=%d", partNumber, plan.finishIndex, actualPartSize, partBlockSize)
		finishPayload := map[string]interface{}{
			"upload_id": prepared.UploadID,
			// 必须原样提交预上传返回的编号，不能因其看起来是 1 基而减一。
			"part_index": plan.finishIndex,
			// 确认接口要求传本次 PUT 的实际字节数，并且字段类型必须是字符串。
			// 最后一片或单片小文件不能直接使用预上传返回的整块大小。
			"block_size": strconv.Itoa(actualPartSize),
			"md5":        hex.EncodeToString(partMD5[:]),
		}
		finishPath := fmt.Sprintf("/v2/%s/%s/upload_part_finish", baseTarget, url.PathEscape(targetID))
		if err := b.doAPIRequest(ctx, http.MethodPost, finishPath, finishPayload, nil); err != nil {
			return "", fmt.Errorf("QQ 图片分片 %d 确认失败: %w", plan.finishIndex, err)
		}
		dataOffset = end
		qqBotLogInfo("QQ 图片分片上传完成: part=%d, index=%d, size=%d", partNumber, plan.finishIndex, len(chunk))
	}
	if dataOffset != len(data) {
		return "", fmt.Errorf("QQ 图片分片大小不足: 已处理 %d/%d 字节", dataOffset, len(data))
	}
	mergePayload := map[string]interface{}{
		// 显式声明媒体类型和文件名，兼容仍要求完整 MediaUpload 参数的代理。
		"file_type":    1,
		"file_name":    fileName,
		"srv_send_msg": false,
		"upload_id":    prepared.UploadID,
	}
	mergePath := fmt.Sprintf("/v2/%s/%s/files", baseTarget, url.PathEscape(targetID))
	var response struct {
		FileInfo string `json:"file_info"`
	}
	if err := b.doAPIRequest(ctx, http.MethodPost, mergePath, mergePayload, &response); err != nil {
		return "", err
	}
	if strings.TrimSpace(response.FileInfo) == "" {
		return "", errors.New("QQ 图片上传响应缺少 file_info")
	}
	return response.FileInfo, nil
}

// qqBotBlockSize 解析官方返回的字符串分片大小。
func qqBotBlockSize(raw json.RawMessage) (int, error) {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return 5 * 1024 * 1024, nil
	}
	var number int64
	if err := json.Unmarshal(raw, &number); err != nil {
		var text string
		if textErr := json.Unmarshal(raw, &text); textErr != nil {
			return 0, fmt.Errorf("QQ 图片分片大小无效: %s", string(raw))
		}
		parsed, parseErr := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if parseErr != nil {
			return 0, fmt.Errorf("QQ 图片分片大小无效: %q", text)
		}
		number = parsed
	}
	if number <= 0 || number > int64(^uint(0)>>1) {
		return 0, fmt.Errorf("QQ 图片分片大小无效: %s", string(raw))
	}
	return int(number), nil
}

// putUploadPart 将本地分片上传到官方返回的预签名地址。
func (b *QQBot) putUploadPart(ctx context.Context, uploadURL string, data []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	// 明确设置长度，避免部分代理将分片当作未知长度的分块传输而拒绝。
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := b.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("HTTP %d, %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func normalizeQQBotTarget(targetType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(targetType)) {
	case QQBotTargetUser, "c2c", "private", "user_openid":
		return QQBotTargetUser, nil
	case QQBotTargetGroup, "group_openid":
		return QQBotTargetGroup, nil
	default:
		return "", fmt.Errorf("QQ Bot 不支持的目标类型: %s", targetType)
	}
}

// qqBotAPITarget 将内部目标类型映射为官方接口要求的 users/groups 路径。
func qqBotAPITarget(targetType string) string {
	if targetType == QQBotTargetGroup {
		return "groups"
	}
	return "users"
}

func qqBotEventTarget(event *QQBotEvent) (string, string, error) {
	if groupID := strings.TrimSpace(event.GroupOpenID); groupID != "" {
		return QQBotTargetGroup, groupID, nil
	}
	if userID := strings.TrimSpace(event.UserOpenID); userID != "" {
		return QQBotTargetUser, userID, nil
	}
	return "", "", errors.New("QQ 消息事件缺少 UserOpenID/GroupOpenID")
}

func (b *QQBot) clientSecret() string {
	if strings.TrimSpace(b.cfg.ClientSecret) != "" {
		return b.cfg.ClientSecret
	}
	return b.cfg.AppSecret
}

func (b *QQBot) apiBase() string {
	return strings.TrimRight(strings.TrimSpace(b.cfg.APIBase), "/")
}

func (b *QQBot) ensureAccessToken(ctx context.Context) (string, error) {
	// 刷新令牌期间释放状态锁，后台网关的慢请求不能阻塞已取消的截图发送。
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		b.stateMu.Lock()
		if token := b.accessToken; token != "" && time.Until(b.tokenExpiry) > time.Minute {
			b.stateMu.Unlock()
			return token, nil
		}
		if token := strings.TrimSpace(b.cfg.AccessToken); token != "" {
			b.accessToken, b.tokenExpiry = token, time.Now().Add(24*time.Hour)
			b.stateMu.Unlock()
			return token, nil
		}
		done := b.tokenRefreshDone
		if done == nil {
			b.tokenRefreshDone = make(chan struct{})
			b.stateMu.Unlock()
			break
		}
		b.stateMu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-done:
			// 原请求可能被取消，重新检查缓存后再决定是否接手续期。
		}
	}
	defer func() {
		b.stateMu.Lock()
		close(b.tokenRefreshDone)
		b.tokenRefreshDone = nil
		b.stateMu.Unlock()
	}()
	if strings.TrimSpace(b.cfg.AppID) == "" {
		return "", errors.New("QQ Bot AppID 未配置")
	}
	secret := strings.TrimSpace(b.clientSecret())
	if secret == "" {
		return "", errors.New("QQ Bot ClientSecret 未配置")
	}
	body := map[string]string{"appId": strings.TrimSpace(b.cfg.AppID), "clientSecret": secret}
	data, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("序列化 QQ Bot token 请求失败: %w", err)
	}
	tokenURL := strings.TrimSpace(b.cfg.TokenURL)
	if tokenURL == "" {
		tokenURL = qqBotDefaultTokenBase + "/app/getAppAccessToken"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("创建 QQ Bot token 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.cfg.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("获取 QQ Bot access_token 失败: %w", err)
	}
	defer resp.Body.Close()
	responseBody, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return "", fmt.Errorf("读取 QQ Bot token 响应失败: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("获取 QQ Bot access_token 失败: HTTP %d, %s", resp.StatusCode, qqBotResponseLimit(responseBody))
	}
	var result struct {
		AccessToken string          `json:"access_token"`
		ExpiresIn   json.RawMessage `json:"expires_in"`
		Code        int64           `json:"code"`
		Msg         string          `json:"msg"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return "", fmt.Errorf("解析 QQ Bot token 响应失败: %w", err)
	}
	if strings.TrimSpace(result.AccessToken) == "" {
		return "", fmt.Errorf("QQ Bot token 响应缺少 access_token: %s", qqBotResponseLimit(responseBody))
	}
	expires, err := qqBotExpiresIn(result.ExpiresIn)
	if err != nil {
		return "", err
	}
	if expires <= 0 {
		expires = 7200
	}
	// 发布完整的令牌和过期时间之后，再由上面的 defer 唤醒等待者。
	token := strings.TrimSpace(result.AccessToken)
	b.stateMu.Lock()
	b.accessToken = token
	b.tokenExpiry = time.Now().Add(time.Duration(expires) * time.Second)
	b.stateMu.Unlock()
	return token, nil
}

// qqBotExpiresIn 兼容官方文档中同时出现的数字和字符串格式。
func qqBotExpiresIn(raw json.RawMessage) (int64, error) {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return 0, nil
	}
	var number int64
	if err := json.Unmarshal(raw, &number); err == nil {
		return number, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return 0, fmt.Errorf("解析 QQ Bot expires_in 失败: %w", err)
	}
	if _, err := fmt.Sscanf(strings.TrimSpace(text), "%d", &number); err != nil {
		return 0, fmt.Errorf("解析 QQ Bot expires_in 失败: %w", err)
	}
	return number, nil
}

func (b *QQBot) invalidateAccessToken() {
	b.stateMu.Lock()
	b.accessToken = ""
	b.tokenExpiry = time.Time{}
	b.stateMu.Unlock()
}

func (b *QQBot) doAPIRequest(ctx context.Context, method, requestPath string, body interface{}, result interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("序列化 QQ Bot 请求失败: %w", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		token, tokenErr := b.ensureAccessToken(ctx)
		if tokenErr != nil {
			return tokenErr
		}
		req, reqErr := http.NewRequestWithContext(ctx, method, b.apiBase()+"/"+strings.TrimLeft(requestPath, "/"), bytes.NewReader(data))
		if reqErr != nil {
			return fmt.Errorf("创建 QQ Bot 请求失败: %w", reqErr)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "QQBot "+token)
		resp, requestErr := b.cfg.HTTPClient.Do(req)
		if requestErr != nil {
			return fmt.Errorf("QQ Bot 请求失败: %w", requestErr)
		}
		responseBody, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("读取 QQ Bot 响应失败: %w", readErr)
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 && strings.TrimSpace(b.cfg.AccessToken) == "" {
			b.invalidateAccessToken()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("QQ Bot 请求失败: HTTP %d, %s", resp.StatusCode, qqBotResponseLimit(responseBody))
		}
		// 官方 API 的 201/202 表示异步操作已受理，响应体可能仍带有
		// 304023/304024 等“等待审核”错误码，此时不能当作发送失败。
		if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusAccepted {
			if apiErr := qqBotResponseError(responseBody); apiErr != nil {
				return apiErr
			}
		}
		if result != nil && len(bytes.TrimSpace(responseBody)) > 0 {
			if err := json.Unmarshal(responseBody, result); err != nil {
				return fmt.Errorf("解析 QQ Bot 响应失败: %w", err)
			}
		}
		return nil
	}
	return errors.New("QQ Bot 请求失败: access_token 刷新次数超过限制")
}

// qqBotResponseError 读取官方响应中的 err_code，避免仅依据 HTTP 状态判断成功。
func qqBotResponseError(body []byte) error {
	var response struct {
		ErrCode json.RawMessage `json:"err_code"`
		Message string          `json:"message"`
		Msg     string          `json:"msg"`
		TraceID string          `json:"trace_id"`
	}
	if err := json.Unmarshal(body, &response); err != nil || len(bytes.TrimSpace(response.ErrCode)) == 0 {
		return nil
	}
	var code int64
	if err := json.Unmarshal(response.ErrCode, &code); err != nil {
		var textCode string
		if json.Unmarshal(response.ErrCode, &textCode) != nil {
			return nil
		}
		parsed, parseErr := strconv.ParseInt(strings.TrimSpace(textCode), 10, 64)
		if parseErr != nil {
			return nil
		}
		code = parsed
	}
	if code == 0 {
		return nil
	}
	detail := strings.TrimSpace(response.Message)
	if detail == "" {
		detail = strings.TrimSpace(response.Msg)
	}
	if traceID := strings.TrimSpace(response.TraceID); traceID != "" {
		if detail == "" {
			detail = "trace_id=" + traceID
		} else {
			detail += " (trace_id=" + traceID + ")"
		}
	}
	if detail == "" {
		return fmt.Errorf("QQ Bot API 错误: err_code=%d", code)
	}
	return fmt.Errorf("QQ Bot API 错误: err_code=%d, %s", code, detail)
}

func qqBotResponseLimit(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len([]rune(text)) <= 500 {
		return text
	}
	return string([]rune(text)[:500]) + "..."
}

func (b *QQBot) gatewayLoop() {
	delay := b.cfg.ReconnectMin
	for {
		select {
		case <-b.ctx.Done():
			return
		default:
		}
		err := b.connectGateway()
		if err == nil {
			delay = b.cfg.ReconnectMin
		} else if b.ctx.Err() != nil {
			return
		} else {
			// Gateway 在后台运行，必须记录连接错误，否则启动日志会看起来像已完全成功。
			qqBotLogError("官方 QQ Bot Gateway 连接异常: %v", err)
		}
		// 连接失败时保留当前会话以便 Resume；只有服务端明确拒绝恢复时才会清空。
		if delay <= 0 {
			delay = time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-b.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if delay < b.cfg.ReconnectMax {
			delay *= 2
			if delay > b.cfg.ReconnectMax {
				delay = b.cfg.ReconnectMax
			}
		}
	}
}

func (b *QQBot) connectGateway() error {
	token, err := b.ensureAccessToken(b.ctx)
	if err != nil {
		return err
	}
	gatewayURL, err := b.resolveGatewayURL(b.ctx, token)
	if err != nil {
		return err
	}
	header := http.Header{}
	header.Set("Authorization", "QQBot "+token)
	conn, response, err := b.cfg.Dialer.DialContext(b.ctx, gatewayURL, header)
	if err != nil {
		if response != nil && response.StatusCode == http.StatusUnauthorized {
			// 网关握手返回 401 时令牌已失效，下一轮重连需要重新获取。
			b.invalidateAccessToken()
		}
		return fmt.Errorf("连接 QQ Bot Gateway 失败: %w", err)
	}
	b.stateMu.Lock()
	b.conn = conn
	b.stateMu.Unlock()
	qqBotLogInfo("官方 QQ Bot Gateway WebSocket 已连接")
	defer func() {
		b.stateMu.Lock()
		if b.conn == conn {
			b.conn = nil
		}
		b.stateMu.Unlock()
		_ = conn.Close()
	}()

	return b.gatewaySession(conn, token)
}

func (b *QQBot) resolveGatewayURL(ctx context.Context, token string) (string, error) {
	configured := strings.TrimSpace(b.cfg.GatewayURL)
	if configured != "" && (strings.HasPrefix(configured, "ws://") || strings.HasPrefix(configured, "wss://")) {
		return configured, nil
	}
	endpoint := configured
	if endpoint == "" {
		endpoint = b.apiBase() + "/gateway"
	} else if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = b.apiBase() + "/" + strings.TrimLeft(endpoint, "/")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("创建 QQ Bot Gateway 请求失败: %w", err)
	}
	req.Header.Set("Authorization", "QQBot "+token)
	resp, err := b.cfg.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("获取 QQ Bot Gateway 地址失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取 QQ Bot Gateway 响应失败: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		b.invalidateAccessToken()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("获取 QQ Bot Gateway 地址失败: HTTP %d, %s", resp.StatusCode, qqBotResponseLimit(body))
	}
	var result struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("解析 QQ Bot Gateway 响应失败: %w", err)
	}
	if strings.TrimSpace(result.URL) == "" {
		return "", errors.New("QQ Bot Gateway 响应缺少 url")
	}
	return strings.TrimSpace(result.URL), nil
}

func (b *QQBot) gatewaySession(conn *websocket.Conn, token string) error {
	_, payload, err := conn.ReadMessage()
	if err != nil {
		return fmt.Errorf("读取 QQ Bot Gateway Hello 失败: %w", err)
	}
	var hello struct {
		Op int `json:"op"`
		D  struct {
			HeartbeatInterval int64 `json:"heartbeat_interval"`
		} `json:"d"`
	}
	if err := json.Unmarshal(payload, &hello); err != nil {
		return fmt.Errorf("解析 QQ Bot Gateway Hello 失败: %w", err)
	}
	if hello.Op != 10 {
		return fmt.Errorf("QQ Bot Gateway 首帧不是 Hello: op=%d", hello.Op)
	}
	heartbeat := b.cfg.HeartbeatInterval
	if heartbeat <= 0 && hello.D.HeartbeatInterval > 0 {
		heartbeat = time.Duration(hello.D.HeartbeatInterval) * time.Millisecond
	}
	if heartbeat <= 0 {
		heartbeat = 30 * time.Second
	}

	b.stateMu.RLock()
	resumeSession := b.sessionID
	sequence := b.sequence
	b.stateMu.RUnlock()
	if resumeSession != "" {
		if err := b.writeGateway(conn, 6, map[string]interface{}{
			"token":      "QQBot " + token,
			"session_id": resumeSession,
			"seq":        sequence,
		}); err != nil {
			return err
		}
	} else if err := b.writeGateway(conn, 2, map[string]interface{}{
		"token":   "QQBot " + token,
		"intents": b.cfg.Intents,
		"shard":   []int{0, 1},
		"properties": map[string]string{
			"$os":      "windows",
			"$browser": "abgi",
			"$device":  "abgi",
		},
	}); err != nil {
		return err
	}

	stopHeartbeat := make(chan struct{})
	defer close(stopHeartbeat)
	// 保存本次会话的上下文，避免 Close/Start 替换 b.ctx 时影响旧心跳协程。
	sessionCtx := b.ctx
	if sessionCtx == nil {
		// 允许测试或自定义适配层直接调用 gatewaySession。
		sessionCtx = context.Background()
	}
	go b.gatewayHeartbeat(conn, heartbeat, stopHeartbeat, sessionCtx)

	for {
		_, frame, readErr := conn.ReadMessage()
		if readErr != nil {
			// 只有 4008（发送过快）和 4009（连接过期）允许继续 Resume；
			// 其他明确的 Gateway 关闭码都要求下一次连接重新 Identify。
			var closeErr *websocket.CloseError
			if errors.As(readErr, &closeErr) {
				switch closeErr.Code {
				case 4008, 4009:
					// 服务端允许恢复会话，保留 session_id 和 sequence。
				default:
					b.clearGatewaySession()
				}
			}
			return fmt.Errorf("读取 QQ Bot Gateway 消息失败: %w", readErr)
		}
		var envelope struct {
			Op int             `json:"op"`
			T  string          `json:"t"`
			S  int64           `json:"s"`
			ID string          `json:"id"`
			D  json.RawMessage `json:"d"`
		}
		if err := json.Unmarshal(frame, &envelope); err != nil {
			return fmt.Errorf("解析 QQ Bot Gateway 消息失败: %w", err)
		}
		if envelope.S != 0 {
			b.stateMu.Lock()
			b.sequence = envelope.S
			b.stateMu.Unlock()
		}
		switch envelope.Op {
		case 0:
			if envelope.T == "READY" {
				var ready struct {
					SessionID string `json:"session_id"`
				}
				if json.Unmarshal(envelope.D, &ready) == nil && ready.SessionID != "" {
					b.stateMu.Lock()
					b.sessionID = ready.SessionID
					b.stateMu.Unlock()
				}
				qqBotLogInfo("官方 QQ Bot Gateway 已就绪")
			}
			if err := dispatchQQBotEnvelope(envelope.T, envelope.D, frame, envelope.S, envelope.ID); err != nil {
				return err
			}
		case 1:
			if err := b.writeGateway(conn, 1, b.currentSequence()); err != nil {
				return err
			}
		case 7:
			return errors.New("QQ Bot Gateway 要求重新连接")
		case 9:
			var resumable bool
			_ = json.Unmarshal(envelope.D, &resumable)
			if !resumable {
				b.clearGatewaySession()
			}
			return errors.New("QQ Bot Gateway 会话无效")
		}
	}
}

// clearGatewaySession 清除无法恢复的 Gateway 会话状态。
func (b *QQBot) clearGatewaySession() {
	b.stateMu.Lock()
	b.sessionID = ""
	b.sequence = 0
	b.stateMu.Unlock()
}

func (b *QQBot) gatewayHeartbeat(conn *websocket.Conn, interval time.Duration, stop <-chan struct{}, ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := b.writeGateway(conn, 1, b.currentSequence()); err != nil {
				return
			}
		case <-stop:
			return
		case <-ctx.Done():
			return
		}
	}
}

func (b *QQBot) currentSequence() interface{} {
	b.stateMu.RLock()
	sequence := b.sequence
	b.stateMu.RUnlock()
	if sequence == 0 {
		return nil
	}
	return sequence
}

func (b *QQBot) writeGateway(conn *websocket.Conn, op int, data interface{}) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return conn.WriteJSON(map[string]interface{}{"op": op, "d": data})
}

func dispatchQQBotPayload(payload []byte) error {
	var envelope struct {
		Op int             `json:"op"`
		T  string          `json:"t"`
		S  int64           `json:"s"`
		ID string          `json:"id"`
		D  json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return fmt.Errorf("解析 QQ Bot 事件失败: %w", err)
	}
	if strings.TrimSpace(envelope.T) == "" {
		return nil
	}
	return dispatchQQBotEnvelope(envelope.T, envelope.D, payload, envelope.S, envelope.ID)
}

func dispatchQQBotEnvelope(eventType string, data, raw []byte, sequence int64, gatewayEventID ...string) error {
	switch eventType {
	case "C2C_MESSAGE_CREATE", "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
	default:
		return nil
	}
	var message struct {
		ID          string `json:"id"`
		MessageID   string `json:"message_id"`
		EventID     string `json:"event_id"`
		MsgSeq      int    `json:"msg_seq"`
		Content     string `json:"content"`
		GroupOpenID string `json:"group_openid"`
		Author      struct {
			ID           string `json:"id"`
			UserOpenID   string `json:"user_openid"`
			MemberOpenID string `json:"member_openid"`
		} `json:"author"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return fmt.Errorf("解析 QQ Bot 消息事件失败: %w", err)
	}
	messageID := strings.TrimSpace(message.MessageID)
	if messageID == "" {
		messageID = strings.TrimSpace(message.ID)
	}
	if !markQQBotMessageSeen(messageID, message.MsgSeq) {
		return nil
	}
	userOpenID := strings.TrimSpace(message.Author.UserOpenID)
	if userOpenID == "" {
		userOpenID = strings.TrimSpace(message.Author.MemberOpenID)
	}
	if userOpenID == "" {
		// 兼容部分网关仅返回 author.id 的事件格式。
		userOpenID = strings.TrimSpace(message.Author.ID)
	}
	eventID := strings.TrimSpace(message.EventID)
	// Gateway 外层 id 表示事件 ID，优先于事件体中的兼容字段；消息体 d.id 仍作为消息 ID。
	if len(gatewayEventID) > 0 && strings.TrimSpace(gatewayEventID[0]) != "" {
		eventID = strings.TrimSpace(gatewayEventID[0])
	}
	event := &QQBotEvent{
		ID:          strings.TrimSpace(message.ID),
		Type:        eventType,
		Data:        append(json.RawMessage(nil), data...),
		Raw:         append(json.RawMessage(nil), raw...),
		UserOpenID:  userOpenID,
		GroupOpenID: strings.TrimSpace(message.GroupOpenID),
		MessageID:   messageID,
		Content:     message.Content,
		EventID:     eventID,
		MsgSeq:      message.MsgSeq,
		Sequence:    sequence,
	}
	// 只记录事件类型和字段是否存在，不把用户 OpenID 写入日志，避免泄露个人标识。
	qqBotLogInfo("收到官方 QQ Bot 消息: type=%s, user_openid=%t, group_openid=%t", eventType, event.UserOpenID != "", event.GroupOpenID != "")
	qqBotHandlersMu.RLock()
	handlers := append([]QQBotHandler(nil), qqBotHandlers...)
	qqBotHandlersMu.RUnlock()
	for _, handler := range handlers {
		h := handler
		e := *event
		e.Data = append(json.RawMessage(nil), event.Data...)
		e.Raw = append(json.RawMessage(nil), event.Raw...)
		go h(&e)
	}
	return nil
}

// qqBotLogInfo 统一记录 QQ Bot 运行信息，测试环境未初始化日志时回退到标准输出。
func qqBotLogInfo(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof(format, args...)
		return
	}
	fmt.Printf(format+"\n", args...)
}

// qqBotLogError 统一记录 QQ Bot 后台错误，避免异步连接失败被静默吞掉。
func qqBotLogError(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Errorf(format, args...)
		return
	}
	fmt.Printf(format+"\n", args...)
}

// markQQBotMessageSeen 记录消息 ID 与序号，并返回该组合是否首次出现。
func markQQBotMessageSeen(messageID string, msgSeq int) bool {
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		// 缺少消息 ID 时无法可靠去重，仍交给上层处理并由回复接口返回错误。
		return true
	}
	key := messageID
	if msgSeq > 0 {
		key += "\x00" + strconv.Itoa(msgSeq)
	}
	now := time.Now()
	qqBotSeenMessages.Lock()
	defer qqBotSeenMessages.Unlock()
	for existingKey, seenAt := range qqBotSeenMessages.items {
		if now.Sub(seenAt) >= qqBotSeenMessageTTL {
			delete(qqBotSeenMessages.items, existingKey)
		}
	}
	if _, exists := qqBotSeenMessages.items[key]; exists {
		return false
	}
	if len(qqBotSeenMessages.items) >= qqBotSeenMessageMax {
		var oldestKey string
		var oldestAt time.Time
		for existingKey, seenAt := range qqBotSeenMessages.items {
			if oldestAt.IsZero() || seenAt.Before(oldestAt) {
				oldestKey = existingKey
				oldestAt = seenAt
			}
		}
		if oldestKey != "" {
			delete(qqBotSeenMessages.items, oldestKey)
		}
	}
	qqBotSeenMessages.items[key] = now
	return true
}

func defaultQQBotInstance() *QQBot {
	qqBotDefaultMu.RLock()
	bot := qqBotDefault
	qqBotDefaultMu.RUnlock()
	return bot
}
