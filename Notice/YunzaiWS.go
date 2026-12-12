package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// 云崽连接信息通过编译期 -ldflags -X 注入，未注入时读取环境变量。
var (
	fixedYunzaiWSURL         = ""
	fixedYunzaiAuthorization = ""
)

const (
	maxYunzaiImageSize      = 16 << 20
	maxYunzaiReconnectFails = 5
	maxYunzaiForwardDepth   = 8
)

type oneBotBridgeEvent struct {
	Time        int64                 `json:"time"`
	SelfID      string                `json:"self_id"`
	PostType    string                `json:"post_type"`
	MessageType string                `json:"message_type"`
	SubType     string                `json:"sub_type"`
	MessageID   string                `json:"message_id,omitempty"`
	UserID      string                `json:"user_id,omitempty"`
	GroupID     string                `json:"group_id,omitempty"`
	RawMessage  string                `json:"raw_message,omitempty"`
	Message     []oneBotBridgeSegment `json:"message,omitempty"`
	Sender      oneBotBridgeSender    `json:"sender,omitempty"`
	MetaType    string                `json:"meta_event_type,omitempty"`
}

type oneBotBridgeSender struct {
	UserID   string `json:"user_id"`
	Nickname string `json:"nickname,omitempty"`
}

type oneBotBridgeSegment struct {
	Type string                 `json:"type"`
	Data map[string]interface{} `json:"data"`
}

type oneBotBridgeAction struct {
	Action string          `json:"action"`
	Params json.RawMessage `json:"params"`
	Echo   interface{}     `json:"echo,omitempty"`
}

type oneBotBridgeResponse struct {
	Status  string      `json:"status"`
	RetCode int         `json:"retcode"`
	Data    interface{} `json:"data,omitempty"`
	Echo    interface{} `json:"echo,omitempty"`
}

type yunzaiBridge struct {
	cfg config.YunzaiConfig

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	connMu  sync.RWMutex
	conn    *websocket.Conn
	writeMu sync.Mutex
}

var (
	yunzaiBridgeMu sync.RWMutex
	yunzaiDefault  *yunzaiBridge
)

// InitYunzaiBridge starts the optional OneBotv11 reverse WebSocket client.
// Connection failures are retried in the background, so startup is not blocked
// when Yunzai is still booting.
func InitYunzaiBridge(cfg config.YunzaiConfig, qqBotEnabled bool, qqBotAppID string) error {
	CloseYunzaiBridge()
	if !qqBotEnabled || !cfg.Enabled {
		return nil
	}
	qqBotAppID = strings.TrimSpace(qqBotAppID)
	if qqBotAppID == "" {
		yunzaiLogErrorf("云崽桥接未启动：官方 QQ Bot AppID 为空")
		return nil
	}
	// 编译期注入优先，空值分别回退到对应环境变量，并统一清理首尾空白。
	cfg.URL = strings.TrimSpace(fixedYunzaiWSURL)
	if cfg.URL == "" {
		cfg.URL = strings.TrimSpace(os.Getenv("ABGI_YUNZAI_WS_URL"))
	}
	cfg.Authorization = strings.TrimSpace(fixedYunzaiAuthorization)
	if cfg.Authorization == "" {
		cfg.Authorization = strings.TrimSpace(os.Getenv("ABGI_YUNZAI_AUTHORIZATION"))
	}
	// 未配置地址时停止初始化，避免启动无效的后台重连。
	if cfg.URL == "" {
		yunzaiLogErrorf("云崽桥接未启动：未配置 WebSocket 地址")
		return nil
	}
	cfg.SelfID = qqBotAppID
	if len(cfg.Prefixes) == 0 {
		cfg.Prefixes = []string{"#"}
	}
	if cfg.ReconnectMin <= 0 {
		cfg.ReconnectMin = 1
	}
	if cfg.ReconnectMax < cfg.ReconnectMin {
		cfg.ReconnectMax = cfg.ReconnectMin
	}
	b := &yunzaiBridge{cfg: cfg}
	b.ctx, b.cancel = context.WithCancel(context.Background())
	yunzaiBridgeMu.Lock()
	yunzaiDefault = b
	yunzaiBridgeMu.Unlock()
	b.wg.Add(1)
	go b.run()
	return nil
}

// CloseYunzaiBridge stops the bridge and waits for its reconnect loop to exit.
func CloseYunzaiBridge() {
	yunzaiBridgeMu.Lock()
	b := yunzaiDefault
	yunzaiDefault = nil
	yunzaiBridgeMu.Unlock()
	if b == nil {
		return
	}
	if b.cancel != nil {
		b.cancel()
	}
	b.connMu.Lock()
	conn := b.conn
	b.conn = nil
	b.connMu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	b.wg.Wait()
}

// YunzaiBridgeEnabled reports whether the configured bridge accepts forwarding.
func YunzaiBridgeEnabled() bool {
	yunzaiBridgeMu.RLock()
	b := yunzaiDefault
	yunzaiBridgeMu.RUnlock()
	return b != nil
}

// YunzaiShouldForward reports whether content matches one of the configured
// command prefixes. It deliberately leaves the original prefix intact for
// Yunzai's plugin parser.
func YunzaiShouldForward(content string) bool {
	content = strings.TrimSpace(content)
	if content == "" {
		return false
	}
	yunzaiBridgeMu.RLock()
	b := yunzaiDefault
	yunzaiBridgeMu.RUnlock()
	if b == nil {
		return false
	}
	for _, prefix := range b.cfg.Prefixes {
		prefix = strings.TrimSpace(prefix)
		if prefix != "" && strings.HasPrefix(content, prefix) {
			return true
		}
	}
	return false
}

// ForwardQQBotEvent converts an official QQ Bot event to a OneBot 11 message
// event and sends it over the active Yunzai connection.
func ForwardQQBotEvent(event *QQBotEvent, content string) error {
	if event == nil {
		return errors.New("QQ Bot 事件为空")
	}
	yunzaiBridgeMu.RLock()
	b := yunzaiDefault
	yunzaiBridgeMu.RUnlock()
	if b == nil {
		return errors.New("云崽 桥接未启用")
	}
	content = strings.TrimSpace(content)
	if !YunzaiShouldForward(content) {
		return errors.New("消息不匹配云崽命令前缀")
	}

	e := oneBotBridgeEvent{
		Time:       time.Now().Unix(),
		SelfID:     b.cfg.SelfID,
		PostType:   "message",
		SubType:    "normal",
		MessageID:  strings.TrimSpace(event.MessageID),
		UserID:     strings.TrimSpace(event.UserOpenID),
		RawMessage: content,
		Message:    []oneBotBridgeSegment{{Type: "text", Data: map[string]interface{}{"text": content}}},
		Sender:     oneBotBridgeSender{UserID: strings.TrimSpace(event.UserOpenID), Nickname: "QQ用户"},
	}
	if e.MessageID == "" {
		e.MessageID = strings.TrimSpace(event.ID)
	}
	if groupID := strings.TrimSpace(event.GroupOpenID); groupID != "" {
		e.MessageType = "group"
		e.GroupID = groupID
	} else {
		e.MessageType = "private"
	}
	if e.UserID == "" && e.GroupID == "" {
		return errors.New("QQ Bot 事件缺少 UserOpenID/GroupOpenID")
	}
	yunzaiLogInfof("转发官方 QQ 消息到云崽: type=%s, user=%s, group=%s", e.MessageType, e.UserID, e.GroupID)
	return b.send(e)
}

func (b *yunzaiBridge) run() {
	defer b.wg.Done()
	delay := time.Duration(b.cfg.ReconnectMin) * time.Second
	maxDelay := time.Duration(b.cfg.ReconnectMax) * time.Second
	failures := 0
	for {
		select {
		case <-b.ctx.Done():
			return
		default:
		}
		err, connected := b.connectOnce()
		if b.ctx.Err() != nil {
			return
		}
		if connected {
			failures = 0
			delay = time.Duration(b.cfg.ReconnectMin) * time.Second
		} else {
			failures++
			if err != nil {
				yunzaiLogWarnf("云崽 连接失败（第 %d/%d 次）: %v", failures, maxYunzaiReconnectFails, err)
			}
			if failures >= maxYunzaiReconnectFails {
				yunzaiLogErrorf("云崽 连续 %d 次连接失败，停止自动重连", maxYunzaiReconnectFails)
				b.detach()
				return
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-b.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if !connected && delay < maxDelay {
			delay *= 2
			if delay > maxDelay {
				delay = maxDelay
			}
		}
	}
}

func (b *yunzaiBridge) detach() {
	yunzaiBridgeMu.Lock()
	if yunzaiDefault == b {
		yunzaiDefault = nil
	}
	yunzaiBridgeMu.Unlock()
}

func (b *yunzaiBridge) connectOnce() (error, bool) {
	header := http.Header{}
	if auth := strings.TrimSpace(b.cfg.Authorization); auth != "" {
		if !strings.Contains(strings.ToLower(auth), " ") {
			auth = "Bearer " + auth
		}
		header.Set("Authorization", auth)
	}
	conn, _, err := websocket.DefaultDialer.DialContext(b.ctx, b.cfg.URL, header)
	if err != nil {
		return err, false
	}
	b.connMu.Lock()
	b.conn = conn
	b.connMu.Unlock()
	defer func() {
		_ = conn.Close()
		b.connMu.Lock()
		if b.conn == conn {
			b.conn = nil
		}
		b.connMu.Unlock()
	}()
	yunzaiLogInfof("云崽 OneBot WebSocket 已连接: %s", "轻松飞翔")
	lifecycle := oneBotBridgeEvent{
		Time:     time.Now().Unix(),
		SelfID:   b.cfg.SelfID,
		PostType: "meta_event",
		SubType:  "connect",
		MetaType: "lifecycle",
	}
	if err := b.send(lifecycle); err != nil {
		return err, false
	}
	for {
		_, payload, readErr := conn.ReadMessage()
		if readErr != nil {
			return readErr, true
		}
		var action oneBotBridgeAction
		if err := json.Unmarshal(payload, &action); err != nil {
			yunzaiLogWarnf("云崽 消息解析失败: %v", err)
			continue
		}
		if strings.TrimSpace(action.Action) == "" {
			continue
		}
		yunzaiLogInfof("收到云崽 OneBot action: %s", action.Action)
		response := b.handleAction(action)
		if err := b.send(response); err != nil {
			return err, true
		}
	}
}

func (b *yunzaiBridge) send(value interface{}) error {
	b.connMu.RLock()
	conn := b.conn
	b.connMu.RUnlock()
	if conn == nil {
		return errors.New("云崽 未连接")
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return conn.WriteJSON(value)
}

func (b *yunzaiBridge) handleAction(action oneBotBridgeAction) oneBotBridgeResponse {
	response := oneBotBridgeResponse{Status: "ok", RetCode: 0, Echo: action.Echo}
	switch action.Action {
	case "send_msg":
		if err := b.handleSendMessage(action.Params); err != nil {
			response.Status = "failed"
			response.RetCode = 20001
			response.Data = map[string]string{"message": err.Error()}
		} else {
			response.Data = map[string]string{"message_id": fmt.Sprintf("abgi-%d", time.Now().UnixNano())}
		}
	case "send_private_forward_msg":
		if err := b.handleForwardMessage(action.Params, QQBotTargetUser); err != nil {
			response.Status = "failed"
			response.RetCode = 20001
			response.Data = map[string]string{"message": err.Error()}
		} else {
			response.Data = map[string]string{"message_id": fmt.Sprintf("abgi-%d", time.Now().UnixNano())}
		}
	case "send_group_forward_msg":
		if err := b.handleForwardMessage(action.Params, QQBotTargetGroup); err != nil {
			response.Status = "failed"
			response.RetCode = 20001
			response.Data = map[string]string{"message": err.Error()}
		} else {
			response.Data = map[string]string{"message_id": fmt.Sprintf("abgi-%d", time.Now().UnixNano())}
		}
	case "get_login_info":
		response.Data = map[string]string{"user_id": b.cfg.SelfID, "nickname": "ABGI QQBot"}
	case "get_status":
		response.Data = map[string]bool{"online": true, "good": true}
	case "get_friend_list", "get_group_list", "get_group_member_list":
		// Yunzai calls these during the OneBot lifecycle handshake to build its
		// caches. Official QQ Bot OpenIDs are opaque and are not enumerable here,
		// so an empty list is the correct successful response.
		response.Data = []interface{}{}
	case "get_version_info":
		response.Data = map[string]string{
			"app_name":    "ABGI QQBot",
			"app_version": "1.0",
			"protocol":    "OneBotV11",
		}
	case "get_online_clients":
		response.Data = map[string]interface{}{"clients": []interface{}{}}
	case "get_guild_service_profile", "get_csrf_token", "get_cookies", "_set_model_show":
		response.Data = map[string]interface{}{}
	default:
		response.Status = "failed"
		response.RetCode = 1404
		response.Data = map[string]string{"message": "不支持的 OneBot action: " + action.Action}
	}
	return response
}

func (b *yunzaiBridge) handleSendMessage(raw json.RawMessage) error {
	var params map[string]json.RawMessage
	if err := json.Unmarshal(raw, &params); err != nil {
		return fmt.Errorf("解析 send_msg 参数失败: %w", err)
	}
	targetType := QQBotTargetUser
	targetID := rawID(params["user_id"])
	if groupID := rawID(params["group_id"]); groupID != "" {
		targetType = QQBotTargetGroup
		targetID = groupID
	}
	if targetID == "" {
		return errors.New("send_msg 缺少 user_id 或 group_id")
	}
	message := params["message"]
	if len(bytes.TrimSpace(message)) == 0 {
		return errors.New("send_msg 缺少 message")
	}
	segments, err := parseYunzaiMessage(message)
	if err != nil {
		return err
	}
	return b.sendYunzaiSegments(targetType, targetID, segments)
}

// handleForwardMessage converts OneBot merged-forward nodes to ordinary QQ Bot
// messages. Official QQ Bot does not expose a merged-forward API, so inline
// node contents are delivered in their original text/image order.
func (b *yunzaiBridge) handleForwardMessage(raw json.RawMessage, targetType string) error {
	var params map[string]json.RawMessage
	if err := json.Unmarshal(raw, &params); err != nil {
		return fmt.Errorf("解析合并转发参数失败: %w", err)
	}
	targetKey := "user_id"
	if targetType == QQBotTargetGroup {
		targetKey = "group_id"
	}
	targetID := rawID(params[targetKey])
	if targetID == "" {
		return fmt.Errorf("合并转发缺少 %s", targetKey)
	}
	messages := params["messages"]
	if len(bytes.TrimSpace(messages)) == 0 {
		// A few OneBot implementations use the singular key. Accept it here so
		// bridge behavior remains compatible with those implementations.
		messages = params["message"]
	}
	if len(bytes.TrimSpace(messages)) == 0 {
		return errors.New("合并转发缺少 messages")
	}
	segments, err := parseYunzaiMessage(messages)
	if err != nil {
		return fmt.Errorf("解析合并转发消息失败: %w", err)
	}
	segments, err = flattenYunzaiForwardSegments(segments, 0)
	if err != nil {
		return err
	}
	if len(segments) == 0 {
		return errors.New("合并转发消息没有可发送内容")
	}
	return b.sendYunzaiSegments(targetType, targetID, segments)
}

func parseYunzaiMessage(raw json.RawMessage) ([]oneBotBridgeSegment, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, errors.New("消息内容为空")
	}
	switch raw[0] {
	case '"':
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("解析文本消息失败: %w", err)
		}
		return []oneBotBridgeSegment{{Type: "text", Data: map[string]interface{}{"text": value}}}, nil
	case '[':
		var segments []oneBotBridgeSegment
		if err := json.Unmarshal(raw, &segments); err != nil {
			return nil, fmt.Errorf("解析消息段失败: %w", err)
		}
		return segments, nil
	case '{':
		var segment oneBotBridgeSegment
		if err := json.Unmarshal(raw, &segment); err != nil {
			return nil, fmt.Errorf("解析消息段失败: %w", err)
		}
		return []oneBotBridgeSegment{segment}, nil
	default:
		return nil, errors.New("消息必须是文本或消息段数组")
	}
}

func flattenYunzaiForwardSegments(segments []oneBotBridgeSegment, depth int) ([]oneBotBridgeSegment, error) {
	if depth >= maxYunzaiForwardDepth {
		return nil, fmt.Errorf("合并转发嵌套超过 %d 层", maxYunzaiForwardDepth)
	}
	flattened := make([]oneBotBridgeSegment, 0, len(segments))
	for index, segment := range segments {
		if !strings.EqualFold(strings.TrimSpace(segment.Type), "node") {
			flattened = append(flattened, segment)
			continue
		}
		content, ok := segment.Data["content"]
		if !ok {
			content, ok = segment.Data["message"]
		}
		if !ok || content == nil {
			return nil, fmt.Errorf("合并转发节点 %d 缺少内联 content", index+1)
		}
		raw, err := json.Marshal(content)
		if err != nil {
			return nil, fmt.Errorf("编码合并转发节点 %d 失败: %w", index+1, err)
		}
		nested, err := parseYunzaiMessage(raw)
		if err != nil {
			return nil, fmt.Errorf("解析合并转发节点 %d 失败: %w", index+1, err)
		}
		nested, err = flattenYunzaiForwardSegments(nested, depth+1)
		if err != nil {
			return nil, err
		}
		if len(flattened) > 0 && len(nested) > 0 {
			flattened = append(flattened, oneBotBridgeSegment{Type: "text", Data: map[string]interface{}{"text": "\n"}})
		}
		flattened = append(flattened, nested...)
	}
	return flattened, nil
}

func (b *yunzaiBridge) sendYunzaiSegments(targetType, targetID string, segments []oneBotBridgeSegment) error {
	var textParts []string
	flushText := func() error {
		text := strings.TrimSpace(strings.Join(textParts, ""))
		textParts = nil
		if text == "" {
			return nil
		}
		return SendQQTextTo(targetType, targetID, text)
	}
	for _, segment := range segments {
		switch strings.ToLower(strings.TrimSpace(segment.Type)) {
		case "text":
			if text := segmentText(segment.Data, "text", "content"); text != "" {
				textParts = append(textParts, text)
			}
		case "at":
			if qq := segmentString(segment.Data, "qq"); qq != "" {
				textParts = append(textParts, "@"+qq)
			}
		case "image", "img":
			if file := segmentString(segment.Data, "file", "url"); file != "" {
				if err := flushText(); err != nil {
					return err
				}
				path, err := materializeYunzaiImage(b.ctx, file)
				if err != nil {
					return err
				}
				if err := SendQQImageTo(targetType, targetID, path); err != nil {
					_ = os.Remove(path)
					return err
				}
				_ = os.Remove(path)
			}
		default:
			yunzaiLogWarnf("云崽消息段暂不支持: %s", segment.Type)
		}
	}
	return flushText()
}

func rawID(raw json.RawMessage) string {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return ""
	}
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return strings.TrimSpace(value)
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil {
		return number.String()
	}
	return ""
}

func segmentString(data map[string]interface{}, keys ...string) string {
	return strings.TrimSpace(segmentText(data, keys...))
}

func segmentText(data map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := data[key]; ok {
			if text, ok := value.(string); ok {
				return text
			}
		}
	}
	return ""
}

func materializeYunzaiImage(ctx context.Context, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("云崽图片地址为空")
	}
	var data []byte
	var err error
	if strings.HasPrefix(value, "base64://") {
		encoded := strings.TrimPrefix(value, "base64://")
		if len(encoded) > maxYunzaiEncodedImageSize() {
			return "", fmt.Errorf("云崽图片编码超过 %d MB", maxYunzaiImageSize/(1<<20))
		}
		data, err = base64.StdEncoding.DecodeString(encoded)
	} else if strings.HasPrefix(value, "data:") {
		comma := strings.IndexByte(value, ',')
		if comma < 0 {
			return "", errors.New("云崽 data URL 无效")
		}
		encoded := value[comma+1:]
		if len(encoded) > maxYunzaiEncodedImageSize() {
			return "", fmt.Errorf("云崽图片编码超过 %d MB", maxYunzaiImageSize/(1<<20))
		}
		data, err = base64.StdEncoding.DecodeString(encoded)
	} else if parsed, parseErr := url.Parse(value); parseErr == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") {
		req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, value, nil)
		if requestErr != nil {
			return "", requestErr
		}
		resp, requestErr := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if requestErr != nil {
			return "", requestErr
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("下载云崽图片失败: HTTP %d", resp.StatusCode)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, maxYunzaiImageSize+1))
	} else {
		path := strings.TrimPrefix(value, "file://")
		info, statErr := os.Stat(path)
		if statErr != nil {
			return "", statErr
		}
		if info.Size() > maxYunzaiImageSize {
			return "", fmt.Errorf("云崽图片超过 %d MB", maxYunzaiImageSize/(1<<20))
		}
		data, err = os.ReadFile(filepath.Clean(path))
	}
	if err != nil {
		return "", fmt.Errorf("读取云崽图片失败: %w", err)
	}
	if len(data) == 0 || len(data) > maxYunzaiImageSize {
		return "", fmt.Errorf("云崽图片大小无效: %d", len(data))
	}
	file, err := os.CreateTemp("", "abgi-yunzai-*.img")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err = file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func maxYunzaiEncodedImageSize() int {
	// Base64 expands binary data by roughly four thirds. The small margin
	// accepts padding while keeping oversized input from reaching the decoder.
	return ((maxYunzaiImageSize + 2) / 3 * 4) + 4
}

func yunzaiLogInfof(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof(format, args...)
		return
	}
	fmt.Printf("[INFO] "+format+"\n", args...)
}

func yunzaiLogWarnf(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Warnf(format, args...)
		return
	}
	fmt.Printf("[WARN] "+format+"\n", args...)
}

func yunzaiLogErrorf(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Errorf(format, args...)
		return
	}
	fmt.Printf("[ERROR] "+format+"\n", args...)
}
