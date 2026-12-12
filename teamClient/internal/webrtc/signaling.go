package webrtc

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"auto-bgi/teamClient/internal/store"
	"auto-bgi/teamProto"

	"github.com/gorilla/websocket"
	pion "github.com/pion/webrtc/v4"
)

// dialSignaling 严格使用节点根地址，始终通过 Proxy:nil 直接拨号远端。
func (s *Session) dialSignaling(remote store.Remote) error {
	u, err := url.Parse(remote.Address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || (u.Path != "" && u.Path != "/") || u.RawPath != "" || strings.ContainsAny(remote.APIKey, "\r\n") || strings.TrimSpace(remote.APIKey) == "" {
		return errors.New("远端节点地址或凭据无效")
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return errors.New("远端节点仅支持 HTTP 或 HTTPS 根地址")
	}
	u.Path = "/api/abgiTeam/webrtc/ws"
	dialer := websocket.Dialer{Proxy: nil, HandshakeTimeout: s.options.HandshakeTimeout,
		NetDialContext:  (&net.Dialer{Timeout: s.options.HandshakeTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} // 兼容用户局域网节点的自签名证书。
	connection, response, err := dialer.DialContext(s.ctx, u.String(), http.Header{"apiKey": []string{remote.APIKey}})
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		return errors.New("无法直连远端 WebRTC 信令服务")
	}
	s.ws = connection
	s.ws.SetReadLimit(teamProto.MaxSignalBytes)
	return nil
}

// authenticate 同时兼容 capabilities 先到和 auth_ok 先到，两者会话标识必须一致。
func (s *Session) authenticate(apiKey string) error {
	stop := context.AfterFunc(s.ctx, func() { _ = s.ws.Close() })
	defer stop()
	_ = s.ws.SetReadDeadline(time.Now().Add(s.options.HandshakeTimeout))
	defer s.ws.SetReadDeadline(time.Time{})
	if err := s.emit(teamProto.SignalAuth, "", teamProto.AuthPayload{Mode: teamProto.AuthAPIKey, APIKey: apiKey}); err != nil {
		return err
	}
	authenticated, capabilities := false, false
	for count := 0; !authenticated || !capabilities; count++ {
		if count >= 16 {
			return errors.New("远端握手报文顺序无效")
		}
		envelope, err := s.readSignal()
		if err != nil {
			return errors.New("远端鉴权或能力协商失败")
		}
		if envelope.SessionID != "" {
			if s.ID != "" && s.ID != envelope.SessionID {
				return errors.New("远端握手会话标识不一致")
			}
			s.ID = envelope.SessionID
		}
		switch envelope.Type {
		case teamProto.SignalAuthOK:
			var payload teamProto.AuthOKPayload
			_ = json.Unmarshal(envelope.Payload, &payload)
			s.DeviceID = strings.ReplaceAll(payload.DeviceID, apiKey, "[REDACTED]")
			authenticated = true
		case teamProto.SignalCapabilities:
			var payload teamProto.CapabilitiesPayload
			_ = json.Unmarshal(envelope.Payload, &payload)
			s.setCapabilities(payload)
			capabilities = true
		case teamProto.SignalAuthErr, teamProto.SignalError:
			return errors.New("远端拒绝了 API Key 鉴权或会话初始化")
		default:
			return errors.New("远端握手出现未预期信令")
		}
	}
	if s.ID == "" || strings.Contains(s.ID, apiKey) {
		return errors.New("远端返回了无效会话标识")
	}
	return nil
}

// setCapabilities 统一握手与运行期能力通知，解锁后回调且只交付独立快照。
func (s *Session) setCapabilities(payload teamProto.CapabilitiesPayload) {
	s.mu.Lock()
	s.capabilities = payload
	s.mu.Unlock()
	if s.options.OnCapabilities != nil {
		s.options.OnCapabilities(s.Capabilities())
	}
}

// emit 串行化 WebSocket 数据写入，写截止时间防止关闭被拥塞信令永久阻塞。
func (s *Session) emit(kind teamProto.SignalType, requestID string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if requestID == "" {
		requestID = newID()
	}
	envelope := teamProto.SignalEnvelope{Version: teamProto.ProtocolVersion, Type: kind, SessionID: s.ID, RequestID: requestID, Timestamp: time.Now().UnixMilli(), Payload: data}
	encoded, err := teamProto.EncodeSignal(envelope)
	if err != nil {
		return err
	}
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	_ = s.ws.SetWriteDeadline(time.Now().Add(s.options.WriteTimeout))
	if err := s.ws.WriteMessage(websocket.TextMessage, encoded); err != nil {
		return errors.New("远端信令发送失败")
	}
	return nil
}

// readSignal 对所有网络报文执行共享协议的严格字段和大小校验。
func (s *Session) readSignal() (teamProto.SignalEnvelope, error) {
	kind, data, err := s.ws.ReadMessage()
	if err != nil {
		return teamProto.SignalEnvelope{}, err
	}
	if kind != websocket.TextMessage {
		return teamProto.SignalEnvelope{}, errors.New("信令必须是文本报文")
	}
	return teamProto.DecodeSignal(data)
}

// signalLoop 独占 SDP 与候选队列，避免重协商和 ICE 状态交叉应用。
func (s *Session) signalLoop() {
	for {
		envelope, err := s.readSignal()
		if err != nil {
			s.fail("远端信令连接已关闭")
			return
		}
		if envelope.SessionID != s.ID {
			s.fail("远端信令会话标识不匹配")
			return
		}
		s.lastSeen.Store(time.Now().UnixNano())
		s.signalMu.Lock()
		err = s.handleSignal(envelope)
		s.signalMu.Unlock()
		if err != nil {
			s.fail("远端信令协商失败")
			return
		}
	}
}

// handleSignal 只接受控制端需要的消息，远端错误使用本地固定说明避免泄露凭据。
func (s *Session) handleSignal(envelope teamProto.SignalEnvelope) error {
	switch envelope.Type {
	case teamProto.SignalAnswer, teamProto.SignalOffer:
		return s.applySDP(envelope)
	case teamProto.SignalCandidate:
		return s.applyCandidate(envelope.Payload)
	case teamProto.SignalCapabilities:
		var payload teamProto.CapabilitiesPayload
		_ = json.Unmarshal(envelope.Payload, &payload)
		s.setCapabilities(payload)
		return s.updateICE(payload.ICEServers)
	case teamProto.SignalStreamConfig:
		var payload teamProto.StreamConfigPayload
		_ = json.Unmarshal(envelope.Payload, &payload)
		if s.options.OnStreamConfig != nil {
			s.options.OnStreamConfig(payload)
		}
	case teamProto.SignalPing:
		return s.emit(teamProto.SignalPong, envelope.RequestID, teamProto.HeartbeatPayload{})
	case teamProto.SignalPong:
		s.heartbeatMu.Lock()
		if envelope.RequestID == s.pingID {
			s.rttNanos.Store(int64(time.Since(s.pingAt)))
			s.pingID = ""
		}
		s.heartbeatMu.Unlock()
	case teamProto.SignalError:
		var payload teamProto.ErrorPayload
		_ = json.Unmarshal(envelope.Payload, &payload)
		if payload.Code == "STREAM_CONFIG_FAILED" {
			if s.options.OnError != nil {
				s.options.OnError(errors.New("远端编码器无法应用所选视频参数"))
			}
			return nil
		}
		return errors.New("远端拒绝了会话请求")
	default:
		return errors.New("控制端不接受此类信令")
	}
	return nil
}

// applySDP 安装远端描述后排空提前候选，支持远端主动发起的后续协商。
func (s *Session) applySDP(envelope teamProto.SignalEnvelope) error {
	var payload teamProto.SDPPayload
	_ = json.Unmarshal(envelope.Payload, &payload)
	kind := pion.SDPTypeAnswer
	if envelope.Type == teamProto.SignalOffer {
		kind = pion.SDPTypeOffer
	}
	if err := s.pc.SetRemoteDescription(pion.SessionDescription{Type: kind, SDP: payload.SDP}); err != nil {
		return err
	}
	for _, candidate := range s.candidates {
		if err := s.pc.AddICECandidate(candidate); err != nil {
			return err
		}
	}
	s.candidates = nil
	if kind == pion.SDPTypeOffer {
		answer, err := s.pc.CreateAnswer(nil)
		if err != nil {
			return err
		}
		if err = s.pc.SetLocalDescription(answer); err != nil {
			return err
		}
		return s.emit(teamProto.SignalAnswer, envelope.RequestID, teamProto.SDPPayload{SDP: answer.SDP})
	}
	if s.restartICE && s.pc.ConnectionState() != pion.PeerConnectionStateConnected {
		s.restartICE = false
		return s.makeOffer(true)
	}
	return nil
}

// applyCandidate 对协商前候选设置数量上限，异常节点不能无限积累内存。
func (s *Session) applyCandidate(data []byte) error {
	var payload teamProto.CandidatePayload
	_ = json.Unmarshal(data, &payload)
	candidate := pion.ICECandidateInit{Candidate: payload.Candidate, SDPMid: payload.SDPMid, SDPMLineIndex: payload.SDPMLineIndex, UsernameFragment: payload.UsernameFragment}
	if s.pc.RemoteDescription() != nil {
		return s.pc.AddICECandidate(candidate)
	}
	if len(s.candidates) >= 256 {
		return errors.New("协商前 ICE 候选过多")
	}
	s.candidates = append(s.candidates, candidate)
	return nil
}

// makeOffer 预留最高档带宽，使运行期升档无需重新建立视频会话。
func (s *Session) makeOffer(restart bool) error {
	offer, err := s.pc.CreateOffer(&pion.OfferOptions{ICERestart: restart})
	if err != nil {
		return err
	}
	if err = s.pc.SetLocalDescription(offer); err != nil {
		return err
	}
	// Pion 必须保存其原始 offer；仅为线路副本补充带宽，避免破坏本地 SDP 身份校验。
	wireSDP := tuneVideoSDP(offer.SDP, max(16000, s.options.StreamConfig.BitrateKbps))
	return s.emit(teamProto.SignalOffer, "", teamProto.SDPPayload{SDP: wireSDP})
}

// SetStreamConfig 校验后直接发送远端信令，参数回执由 OnStreamConfig 表明实际生效。
func (s *Session) SetStreamConfig(preset string, fps, bitrateKbps int) error {
	finish, err := s.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	payload := teamProto.StreamConfigPayload{Preset: preset, FPS: fps, BitrateKbps: bitrateKbps}
	if err := payload.Validate(); err != nil {
		return err
	}
	return s.emit(teamProto.SignalStreamConfig, "", payload)
}

// heartbeatLoop 同时保持远端租约并检测静默掉线，不依赖持续的视频接收掩盖信令失联。
func (s *Session) heartbeatLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			if now.Sub(time.Unix(0, s.lastSeen.Load())) > s.options.IdleTimeout {
				s.fail("远端会话心跳超时")
				return
			}
			s.heartbeatMu.Lock()
			s.pingID, s.pingAt = newID(), now
			id := s.pingID
			s.heartbeatMu.Unlock()
			if s.emit(teamProto.SignalPing, id, teamProto.HeartbeatPayload{}) != nil {
				s.fail("远端心跳发送失败")
				return
			}
		}
	}
}
