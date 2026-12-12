package teamAgent

import (
	"encoding/json"
	"errors"
	"time"

	"auto-bgi/teamProto"

	"github.com/google/uuid"
	"github.com/pion/webrtc/v4"
)

// HandleSignal 对完整信封执行协议校验，同一会话的 SDP 和 ICE 串行应用。
func (s *Session) HandleSignal(envelope teamProto.SignalEnvelope) error {
	if err := envelope.Validate(); err != nil {
		return err
	}
	if envelope.SessionID != s.ID && !(envelope.Type == teamProto.SignalAuth && envelope.SessionID == "") {
		return errors.New("信令会话标识不匹配")
	}
	s.signalMu.Lock()
	defer s.signalMu.Unlock()
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	s.lastSeen.Store(time.Now().UnixNano())
	switch envelope.Type {
	case teamProto.SignalAuth:
		// HTTP 中间件已经认证；auth 仅完成协议握手，不重复解释或记录凭证。
		return s.emit(teamProto.SignalAuthOK, envelope.RequestID, teamProto.AuthOKPayload{DeviceID: s.manager.options.DeviceID})
	case teamProto.SignalOffer, teamProto.SignalAnswer:
		return s.handleSDP(envelope)
	case teamProto.SignalCandidate:
		return s.handleCandidate(envelope.Payload)
	case teamProto.SignalStreamConfig:
		var config teamProto.StreamConfigPayload
		if err := json.Unmarshal(envelope.Payload, &config); err != nil {
			return err
		}
		// 编码器成功接受参数才更新上限；失败不会把本地配置伪装成已生效。
		if err := s.configureStream(config); err != nil {
			return s.emit(teamProto.SignalError, envelope.RequestID, teamProto.ErrorPayload{Code: "STREAM_CONFIG_FAILED", Message: "当前编码器无法应用视频参数"})
		}
		return s.emit(teamProto.SignalStreamConfig, envelope.RequestID, config)
	case teamProto.SignalPing:
		return s.emit(teamProto.SignalPong, envelope.RequestID, teamProto.HeartbeatPayload{})
	case teamProto.SignalPong:
		s.heartbeatMu.Lock()
		if envelope.RequestID == s.pingID {
			s.rttNanos.Store(int64(time.Since(s.pingAt)))
			s.pingID = ""
		}
		s.heartbeatMu.Unlock()
		return nil
	default:
		return errors.New("被控端不接受此类信令")
	}
}

// handleSDP 先安装远端描述再排空提前到达的候选，支持双向 Trickle ICE。
func (s *Session) handleSDP(envelope teamProto.SignalEnvelope) error {
	var payload teamProto.SDPPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		return err
	}
	kind := webrtc.SDPTypeOffer
	if envelope.Type == teamProto.SignalAnswer {
		kind = webrtc.SDPTypeAnswer
	}
	description := webrtc.SessionDescription{Type: kind, SDP: payload.SDP}
	if err := s.prepareVideoProfile(description); err != nil {
		return err
	}
	if err := s.pc.SetRemoteDescription(description); err != nil {
		return err
	}
	for _, candidate := range s.candidates {
		if err := s.pc.AddICECandidate(candidate); err != nil {
			return err
		}
	}
	s.candidates = nil
	if kind == webrtc.SDPTypeAnswer {
		return nil
	}
	answer, err := s.pc.CreateAnswer(nil)
	if err != nil {
		return err
	}
	if err = s.pc.SetLocalDescription(answer); err != nil {
		return err
	}
	return s.emit(teamProto.SignalAnswer, envelope.RequestID, teamProto.SDPPayload{SDP: answer.SDP})
}

// handleCandidate 对协商前候选设置上限，避免已鉴权客户端无限占用内存。
func (s *Session) handleCandidate(data []byte) error {
	var payload teamProto.CandidatePayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	candidate := webrtc.ICECandidateInit{Candidate: payload.Candidate, SDPMid: payload.SDPMid, SDPMLineIndex: payload.SDPMLineIndex, UsernameFragment: payload.UsernameFragment}
	if s.pc.RemoteDescription() != nil {
		return s.pc.AddICECandidate(candidate)
	}
	if len(s.candidates) >= 256 {
		return errors.New("协商前 ICE 候选过多")
	}
	s.candidates = append(s.candidates, candidate)
	return nil
}

// Offer 支持宿主主动发起协商；被动应答时由客户端创建数据通道。
func (s *Session) Offer() error {
	s.signalMu.Lock()
	defer s.signalMu.Unlock()
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	for _, label := range []string{teamProto.DataChannelInput, teamProto.DataChannelClipboard, teamProto.DataChannelTelemetry, teamProto.DataChannelAbgi, teamProto.DataChannelFallbackVideo} {
		channel, err := s.pc.CreateDataChannel(label, nil)
		if err != nil {
			return err
		}
		s.bindChannel(channel)
	}
	offer, err := s.pc.CreateOffer(nil)
	if err != nil {
		return err
	}
	if err = s.pc.SetLocalDescription(offer); err != nil {
		return err
	}
	return s.emit(teamProto.SignalOffer, "", teamProto.SDPPayload{SDP: offer.SDP})
}

// heartbeatLoop 只用远端报文刷新租期，持续发送遥测不能掩盖失联客户端。
func (s *Session) heartbeatLoop() {
	interval := s.manager.options.HeartbeatInterval
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			if now.Sub(time.Unix(0, s.lastSeen.Load())) >= s.manager.options.IdleTimeout {
				s.cancel()
				return
			}
			s.heartbeatMu.Lock()
			s.pingID, s.pingAt = uuid.NewString(), now
			id := s.pingID
			s.heartbeatMu.Unlock()
			if s.emit(teamProto.SignalPing, id, teamProto.HeartbeatPayload{}) != nil {
				s.cancel()
				return
			}
		}
	}
}
