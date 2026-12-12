package teamAgent

import (
	"encoding/json"
	"errors"
	"time"

	"auto-bgi/teamProto"

	"github.com/pion/webrtc/v4"
)

// bindChannel 只接受协议约定的通道，每个标签最多一个，避免绕过输入释放顺序。
func (s *Session) bindChannel(channel *webrtc.DataChannel) {
	label := channel.Label()
	switch label {
	case teamProto.DataChannelInput, teamProto.DataChannelClipboard, teamProto.DataChannelTelemetry, teamProto.DataChannelAbgi, teamProto.DataChannelFallbackVideo:
	default:
		_ = channel.Close()
		return
	}
	s.mu.Lock()
	if s.closing || s.channels[label] != nil {
		s.mu.Unlock()
		_ = channel.Close()
		return
	}
	s.channels[label] = channel
	s.mu.Unlock()
	channel.OnMessage(func(message webrtc.DataChannelMessage) {
		s.withCallback(func() { s.receiveChannel(label, message.Data) })
	})
	channel.OnClose(func() {
		s.withCallback(func() {
			if label == teamProto.DataChannelInput {
				_ = s.input.ReleaseAll()
				// 输入关闭后终止整个控制会话，拒绝迟到的 down 事件重新卡键。
				s.cancel()
			}
		})
	})
}

// receiveChannel 在触及系统资源之前严格解析协议，失败只返回稳定错误载荷。
func (s *Session) receiveChannel(label string, data []byte) {
	if len(data) > teamProto.MaxClipboardBytes*6+4096 {
		return
	}
	s.lastSeen.Store(time.Now().UnixNano())
	var err error
	switch label {
	case teamProto.DataChannelInput:
		var event teamProto.InputEvent
		event, err = teamProto.DecodeInputEvent(data)
		if err == nil {
			err = s.input.Apply(event)
		}
	case teamProto.DataChannelClipboard:
		var message teamProto.ClipboardMessage
		message, err = teamProto.DecodeClipboardMessage(data)
		if err == nil {
			s.clipboardMu.Lock()
			err = s.clipboard.Apply(message)
			if err == nil {
				// 远端内容已经覆盖本机，旧的拥塞待发内容也必须同时失效。
				s.pendingClipboard = nil
			}
			s.clipboardMu.Unlock()
		}
	case teamProto.DataChannelAbgi:
		s.receiveAbgi(data)
		return
	default:
		return
	}
	if err != nil {
		_ = s.sendJSON(label, teamProto.ErrorPayload{Code: "INVALID_CONTROL", Message: "控制消息无效或本机操作失败"})
	}
}

// receiveAbgi 缺省返回明确占位响应，业务执行仅通过宿主注入的桥接器。
func (s *Session) receiveAbgi(data []byte) {
	message, err := teamProto.DecodeAbgiControlMessage(data)
	if err != nil {
		_ = s.sendJSON(teamProto.DataChannelAbgi, teamProto.ErrorPayload{Code: "INVALID_ABGI_MESSAGE", Message: "ABGI 控制消息无效"})
		return
	}
	response := map[string]any{"requestId": message.RequestID, "action": message.Action}
	if s.manager.options.Bridge == nil {
		response["error"] = teamProto.ErrorPayload{Code: "ABGI_BRIDGE_UNAVAILABLE", Message: "尚未配置 ABGI 业务桥接"}
	} else {
		result, bridgeErr := s.manager.options.Bridge.Handle(s.ctx, message)
		if bridgeErr != nil {
			response["error"] = teamProto.ErrorPayload{Code: "ABGI_ACTION_FAILED", Message: "ABGI 业务操作失败"}
		} else {
			response["data"] = result
		}
	}
	_ = s.sendJSON(teamProto.DataChannelAbgi, response)
}

// dataChannel 只返回仍处于打开状态的通道，关闭竞态由 Pion 的发送错误兜底。
func (s *Session) dataChannel(label string) *webrtc.DataChannel {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[label]
	if s.closing || channel == nil || channel.ReadyState() != webrtc.DataChannelStateOpen {
		return nil
	}
	return channel
}

// sendJSON 对慢客户端设置背压，避免遥测或剪贴板无限积压。
func (s *Session) sendJSON(label string, value any) error {
	channel := s.dataChannel(label)
	if channel == nil || channel.BufferedAmount() > 2*teamProto.MaxClipboardBytes {
		return errors.New("数据通道未打开或发送队列已满")
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return channel.SendText(string(data))
}

// clipboardLoop 仅在通道打开后轮询；桥接器统一处理内容哈希与来源去重。
func (s *Session) clipboardLoop() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			if s.dataChannel(teamProto.DataChannelClipboard) == nil {
				continue
			}
			s.pollClipboard()
		}
	}
}

// pollClipboard 将轮询、待发更新和远端写入串行化，防止背压期间回传过期文本。
func (s *Session) pollClipboard() {
	s.clipboardMu.Lock()
	defer s.clipboardMu.Unlock()
	message, changed, err := s.clipboard.Poll()
	if err == nil && changed {
		s.pendingClipboard = &message
	}
	// Poll 已登记内容；暂时拥塞时保留最新待发文本，成功入队后才清除。
	if s.pendingClipboard != nil && s.sendJSON(teamProto.DataChannelClipboard, s.pendingClipboard) == nil {
		s.pendingClipboard = nil
	}
}
