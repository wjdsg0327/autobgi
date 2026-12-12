package abgiTeam

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"auto-bgi/autoLog"
	"auto-bgi/teamAgent"
	"auto-bgi/teamProto"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// Close 允许未配置或重复关闭；只负责本 Service 持有的直连管理器。
func (s *Service) Close() error {
	if s == nil || s.agent == nil {
		return nil
	}
	return s.agent.Close()
}

// webrtcSocket 只挂在已鉴权组下，复用原有同源检查，不另开绕过登录的入口。
func (s *Service) webrtcSocket(c *gin.Context) {
	if s.agent == nil {
		writeAPIError(c, http.StatusServiceUnavailable, "WEBRTC_DISABLED", "直连远控未启用")
		return
	}
	socket, err := teamLogUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer socket.Close()
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	socket.SetReadLimit(teamProto.MaxSignalBytes)
	session, err := s.agent.NewSession(ctx, func(envelope teamProto.SignalEnvelope) error {
		_ = socket.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return socket.WriteJSON(envelope)
	})
	if err != nil {
		// 初始化失败时尚无并发发送者，安全地直接写一次结构化协议错误。
		writeWebRTCError(socket, err)
		return
	}
	defer func() {
		if closeErr := session.Close(); closeErr != nil {
			autoLog.Sugar.Warnf("[teamAgent] 会话资源清理未完全完成: %v", closeErr)
		}
	}()
	// 管理器超时或退出后主动中断 ReadMessage，避免 HTTP 处理协程悬挂。
	readStopped := make(chan struct{})
	defer close(readStopped)
	go func() {
		select {
		case <-session.Done():
			_ = socket.Close()
		case <-readStopped:
		}
	}()
	for {
		_ = socket.SetReadDeadline(time.Now().Add(35 * time.Second))
		kind, data, readErr := socket.ReadMessage()
		if readErr != nil {
			return
		}
		if kind != websocket.TextMessage {
			return
		}
		envelope, decodeErr := teamProto.DecodeSignal(data)
		if decodeErr != nil || session.HandleSignal(envelope) != nil {
			// 解码失败即断开，不回显可能含凭证或恶意 SDP 的原始消息。
			return
		}
	}
}

// writeWebRTCError 使用协议统一载荷，不将底层 COM 或系统错误发送给客户端。
func writeWebRTCError(socket *websocket.Conn, err error) {
	payload := teamProto.ErrorPayload{Code: "AGENT_UNAVAILABLE", Message: "远控资源暂不可用"}
	var agentErr *teamAgent.Error
	if errors.As(err, &agentErr) {
		payload.Code, payload.Message = agentErr.Code, agentErr.Message
	}
	data, _ := json.Marshal(payload)
	_ = socket.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = socket.WriteJSON(teamProto.SignalEnvelope{Version: teamProto.ProtocolVersion, Type: teamProto.SignalError, RequestID: uuid.NewString(), Timestamp: time.Now().UnixMilli(), Payload: data})
}
