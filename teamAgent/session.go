package teamAgent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"auto-bgi/teamAgent/capture"
	"auto-bgi/teamAgent/encoder"
	agentinput "auto-bgi/teamAgent/input"
	"auto-bgi/teamProto"

	"github.com/google/uuid"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// Session 将资源和工作协程绑定到同一上下文，断连后停止抓屏并释放按键。
type Session struct {
	ID               string
	manager          *Manager
	ctx              context.Context
	cancel           context.CancelFunc
	pc               *webrtc.PeerConnection
	capturer         capture.Capturer
	encoder          encoder.VideoEncoder
	input            *agentinput.InputStateTracker
	clipboard        *agentinput.ClipboardBridge
	clipboardMu      sync.Mutex
	pendingClipboard *teamProto.ClipboardMessage
	track            *webrtc.TrackLocalStaticSample
	sender           *webrtc.RTPSender
	sendSignal       func(teamProto.SignalEnvelope) error
	sendMu           sync.Mutex
	signalMu         sync.Mutex
	candidates       []webrtc.ICECandidateInit
	mu               sync.Mutex
	closing          bool
	channels         map[string]*webrtc.DataChannel
	wg               sync.WaitGroup
	once             sync.Once
	done             chan struct{}
	closeErr         error
	forceKey         atomic.Bool
	lastSeen         atomic.Int64
	rttNanos         atomic.Int64
	heartbeatMu      sync.Mutex
	pingID           string
	pingAt           time.Time
	stats            streamStats
	stream           streamControl // 流配置与自适应共用门禁，避免手动调档被旧采样结果覆盖。
	streamChanged    chan struct{} // 调档唤醒低帧率等待，不必等上一档的一整帧周期。
}

// newSession 逐步取得资源，任一步失败都同步关闭之前取得的资源。
func newSession(parent context.Context, manager *Manager, id string, send func(teamProto.SignalEnvelope) error) (_ *Session, err error) {
	ctx, cancel := context.WithCancel(parent)
	s := &Session{ID: id, manager: manager, ctx: ctx, cancel: cancel, sendSignal: send, channels: make(map[string]*webrtc.DataChannel), done: make(chan struct{}), streamChanged: make(chan struct{}, 1)}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.Close())
		}
	}()
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if s.capturer, err = manager.options.CaptureFactory(); err != nil {
		return nil, fmt.Errorf("初始化屏幕采集失败: %w", err)
	}
	width, height := s.capturer.Resolution()
	options := manager.options.Encoder
	options.Width, options.Height = width, height
	s.stream.reset(options.FPS, options.BitrateKbps)
	if s.encoder, err = manager.options.EncoderFactory(options); err != nil {
		return nil, fmt.Errorf("初始化视频编码失败: %w", err)
	}
	s.input = agentinput.NewTracker(manager.options.InputFactory())
	s.clipboard = agentinput.NewClipboardBridge(manager.options.ClipboardFactory(), id)
	if s.pc, err = manager.options.API.NewPeerConnection(webrtc.Configuration{ICEServers: manager.options.ICEServers}); err != nil {
		return nil, err
	}
	s.lastSeen.Store(time.Now().UnixNano())
	s.forceKey.Store(true)
	s.stats.setSize(width, height)
	s.bindPeer()
	if s.encoder.Mode() != teamProto.EncodingJPEGFallback {
		// 显式声明实际 Profile，避免 Pion 仅按 MIME 绑定为 Baseline 却发送 High 码流。
		s.track, err = webrtc.NewTrackLocalStaticSample(h264Capability(s.encoder), "desktop", id)
		if err != nil {
			return nil, err
		}
		if s.sender, err = s.pc.AddTrack(s.track); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// bindPeer 回调只取消上下文，由清理协程等待退出，避免在回调里等待自身。
func (s *Session) bindPeer() {
	s.pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateDisconnected || state == webrtc.PeerConnectionStateClosed {
			s.cancel()
		}
		if state == webrtc.PeerConnectionStateConnected {
			s.forceKey.Store(true)
		}
	})
	s.pc.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		s.withCallback(func() {
			if candidate == nil {
				return
			}
			value := candidate.ToJSON()
			if s.emit(teamProto.SignalCandidate, "", teamProto.CandidatePayload{Candidate: value.Candidate, SDPMid: value.SDPMid, SDPMLineIndex: value.SDPMLineIndex, UsernameFragment: value.UsernameFragment}) != nil {
				s.cancel()
			}
		})
	})
	s.pc.OnDataChannel(s.bindChannel)
}

// start 只启动固定数量的循环，初始化阶段不采集或注入本机输入。
func (s *Session) start() {
	s.launch(s.videoLoop)
	s.launch(s.telemetryLoop)
	s.launch(s.clipboardLoop)
	s.launch(s.heartbeatLoop)
	if s.sender != nil {
		s.launch(s.readRTCP)
	}
	go func() { <-s.ctx.Done(); s.Close() }()
}

// launch 与关闭门禁共用一把锁，消除 Wait 和 Add 并发的生命周期竞态。
func (s *Session) launch(action func()) {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	go func() { defer s.wg.Done(); action() }()
}

// withCallback 将通道回调也纳入等待，最后一个回调退出前不会释放资源。
func (s *Session) withCallback(action func()) {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()
	action()
}

// Done 在所有底层资源释放完成后通知宿主，便于验证退出收敛。
func (s *Session) Done() <-chan struct{} { return s.done }

// Close 先取消网络读写与循环，再释放输入、编码和采集资源。
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.once.Do(func() {
		s.mu.Lock()
		s.closing = true
		s.mu.Unlock()
		s.cancel()
		if s.pc != nil {
			s.closeErr = errors.Join(s.closeErr, s.pc.Close())
		}
		s.wg.Wait()
		// Close 先解阻工作循环；GracefulClose 再等待 Pion 内部读循环，Done 才表示完全退出。
		if s.pc != nil {
			s.closeErr = errors.Join(s.closeErr, s.pc.GracefulClose())
		}
		if s.input != nil {
			s.closeErr = errors.Join(s.closeErr, s.input.Close())
		}
		if s.encoder != nil {
			s.closeErr = errors.Join(s.closeErr, s.encoder.Close())
		}
		if s.capturer != nil {
			s.closeErr = errors.Join(s.closeErr, s.capturer.Close())
		}
		s.manager.remove(s.ID)
		close(s.done)
	})
	<-s.done
	return s.closeErr
}

// emit 串行写信令，符合 WebSocket 只允许一个并发数据写入者的约定。
func (s *Session) emit(kind teamProto.SignalType, requestID string, payload any) error {
	if requestID == "" {
		requestID = uuid.NewString()
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	envelope := teamProto.SignalEnvelope{Version: ProtocolVersion, Type: kind, SessionID: s.ID, RequestID: requestID, Timestamp: time.Now().UnixMilli(), Payload: data}
	if err = envelope.Validate(); err != nil {
		return err
	}
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	return s.sendSignal(envelope)
}

// sendCapabilities 在初始化和运行期降级后声明真实编码能力。
func (s *Session) sendCapabilities() error {
	width, height := s.stats.size()
	codec := teamProto.CodecH264
	if s.encoder.Mode() == teamProto.EncodingJPEGFallback {
		codec = teamProto.CodecJPEGFallback
	}
	payload := teamProto.CapabilitiesPayload{ScreenWidth: width, ScreenHeight: height, Codecs: []teamProto.VideoCodec{codec}, KeyboardMouse: true, Clipboard: true}
	// 旧版严格解码器不识别扩展字段，因此仅在新版主动调档后发送 ICE 提示。
	if s.stream.snapshot().extended {
		for _, server := range s.manager.options.ICEServers {
			info := teamProto.ICEServerInfo{URLs: append([]string(nil), server.URLs...), Username: server.Username}
			if credential, ok := server.Credential.(string); ok {
				info.Credential = credential
			}
			payload.ICEServers = append(payload.ICEServers, info)
		}
	}
	return s.emit(teamProto.SignalCapabilities, "", payload)
}

// readRTCP 持续排空反馈，PLI 只设置原子标志，由编码循环按顺序请求关键帧。
func (s *Session) readRTCP() {
	for {
		packets, _, err := s.sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, packet := range packets {
			if _, ok := packet.(*rtcp.PictureLossIndication); ok {
				s.forceKey.Store(true)
			}
		}
	}
}
