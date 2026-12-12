// Package webrtc 提供进程内原生远控会话，不依赖本地网关或浏览器执行协议。
package webrtc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"auto-bgi/teamClient/internal/decoder"
	"auto-bgi/teamClient/internal/store"
	"auto-bgi/teamProto"

	"github.com/gorilla/websocket"
	pion "github.com/pion/webrtc/v4"
)

// Options 将界面回调与系统解码工厂隔离；回调应快速派发到 UI，不应同步调用 Close。
type Options struct {
	ICESettings      *store.ICEView
	API              *pion.API
	DecoderFactory   func() (decoder.H264Decoder, error)
	StreamConfig     teamProto.StreamConfigPayload
	HandshakeTimeout time.Duration
	WriteTimeout     time.Duration
	IdleTimeout      time.Duration
	OnNV12Frame      func(decoder.NV12Frame)
	OnFallbackImage  func(image.Image)
	OnClipboard      func(string)
	OnTelemetry      func(teamProto.TelemetryStats)
	OnStats          func(Stats)
	OnState          func(pion.PeerConnectionState)
	OnCapabilities   func(teamProto.CapabilitiesPayload)
	OnStreamConfig   func(teamProto.StreamConfigPayload)
	OnABGIMessage    func(json.RawMessage)
	OnError          func(error)
}

// Session 用同一个关闭门禁管理 Pion 回调、网络循环和解码循环。
type Session struct {
	ID           string
	DeviceID     string
	options      Options
	ctx          context.Context
	cancel       context.CancelFunc
	ws           *websocket.Conn
	pc           *pion.PeerConnection
	sendMu       sync.Mutex
	signalMu     sync.Mutex
	mu           sync.Mutex
	closing      bool
	channels     map[string]*pion.DataChannel
	capabilities teamProto.CapabilitiesPayload
	iceServers   []teamProto.ICEServerInfo
	candidates   []pion.ICECandidateInit
	restartICE   bool
	videoStarted bool
	decoder      decoder.H264Decoder
	wg           sync.WaitGroup
	once         sync.Once
	done         chan struct{}
	ready        chan struct{}
	readyOnce    sync.Once
	closeErr     error
	originID     string
	clipboardMu  sync.Mutex
	clipboardSet bool
	clipboardSum [32]byte
	lastSeen     atomic.Int64
	rxBytes      atomic.Uint64
	rxFrames     atomic.Uint64
	frameWidth   atomic.Int64
	frameHeight  atomic.Int64
	rttNanos     atomic.Int64
	telemetryMu  sync.Mutex
	telemetry    teamProto.TelemetryStats
	heartbeatMu  sync.Mutex
	pingID       string
	pingAt       time.Time
}

// Connect 从受保护存储中取用节点和 ICE 快照，凭据始终保留在 Go 进程中。
func Connect(ctx context.Context, nodes *store.Store, nodeID string, options Options) (*Session, error) {
	if nodes == nil {
		return nil, errors.New("节点存储不能为空")
	}
	remote, err := nodes.Remote(nodeID)
	if err != nil {
		return nil, err
	}
	if options.ICESettings == nil {
		settings := nodes.ICESettings()
		options.ICESettings = &settings
	}
	return Dial(ctx, remote, options)
}

// Dial 完成远端鉴权并发出本地 offer；WaitConnected 等待所有控制通道可用。
func Dial(ctx context.Context, remote store.Remote, options Options) (_ *Session, err error) {
	if ctx == nil {
		return nil, errors.New("会话上下文不能为空")
	}
	options, err = normalizeOptions(options)
	if err != nil {
		return nil, err
	}
	local, cancel := context.WithCancel(ctx)
	s := &Session{ctx: local, cancel: cancel, options: options, channels: make(map[string]*pion.DataChannel), done: make(chan struct{}), ready: make(chan struct{}), originID: newID()}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.Close())
		}
	}()
	if err = s.dialSignaling(remote); err != nil {
		return nil, err
	}
	if err = s.authenticate(remote.APIKey); err != nil {
		return nil, err
	}
	// 后续状态与错误不持有原始凭据，避免协议错误将密钥带入 UI 日志。
	if err = s.createPeer(); err != nil {
		return nil, err
	}
	if err = s.SetStreamConfig(options.StreamConfig.Preset, options.StreamConfig.FPS, options.StreamConfig.BitrateKbps); err != nil {
		return nil, err
	}
	if err = s.makeOffer(false); err != nil {
		return nil, err
	}
	s.lastSeen.Store(time.Now().UnixNano())
	s.launch(s.signalLoop)
	s.launch(s.statsLoop)
	s.launch(s.heartbeatLoop)
	go func() { <-s.ctx.Done(); _ = s.Close() }()
	return s, nil
}

// normalizeOptions 复制可变配置并设置稳定缺省值，调用方修改原结构不会污染活跃会话。
func normalizeOptions(options Options) (Options, error) {
	if options.HandshakeTimeout <= 0 {
		options.HandshakeTimeout = 25 * time.Second
	}
	if options.WriteTimeout <= 0 {
		options.WriteTimeout = 10 * time.Second
	}
	if options.IdleTimeout <= 0 {
		options.IdleTimeout = 35 * time.Second
	}
	if options.DecoderFactory == nil {
		options.DecoderFactory = decoder.NewH264Decoder
	}
	if options.StreamConfig.FPS == 0 && options.StreamConfig.BitrateKbps == 0 {
		options.StreamConfig = teamProto.StreamConfigPayload{Preset: "ultra", FPS: 60, BitrateKbps: 16000}
	}
	if err := options.StreamConfig.Validate(); err != nil {
		return options, err
	}
	settings := store.ICEView{ICEConfig: store.ICEConfig{UseDefaultSTUN: true}, ICEServers: store.DefaultICEServers()}
	if options.ICESettings != nil {
		settings = *options.ICESettings
		settings.CustomServers = cloneICEServers(settings.CustomServers)
		settings.ICEServers = cloneICEServers(settings.ICEServers)
		if settings.ICEServers == nil {
			settings.ICEServers = settings.ICEConfig.EffectiveServers()
		}
	}
	options.ICESettings = &settings
	return options, nil
}

// launch 在 Add 与 Wait 之间设置关闭门禁，阻止断线后复活工作协程。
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

// withCallback 将 Pion 外部回调纳入资源等待，但回调本身只取消会话而不等待关闭。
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

// beginOperation 让公开发送调用也参与关闭等待，防止 Close 返回后仍有写操作占用资源。
func (s *Session) beginOperation() (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx.Err() != nil {
		return nil, errors.New("远控会话已经关闭")
	}
	s.wg.Add(1)
	return s.wg.Done, nil
}

// Done 仅在网络、Pion 内部循环和解码器全部退出后关闭。
func (s *Session) Done() <-chan struct{} { return s.done }

// WaitConnected 还会等待五条数据通道打开，返回后即可直接发送输入与剪贴板。
func (s *Session) WaitConnected(ctx context.Context) error {
	if ctx == nil {
		return errors.New("等待上下文不能为空")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return errors.New("远控会话已关闭")
	case <-s.ready:
		// ready 可能与 done 同时关闭，必须在返回成功前再次核对关闭门禁。
		s.mu.Lock()
		closed := s.closing || s.ctx.Err() != nil
		s.mu.Unlock()
		if closed {
			return errors.New("远控会话已关闭")
		}
		return nil
	}
}

// Capabilities 返回独立的能力快照，UI 不会持有内部切片。
func (s *Session) Capabilities() teamProto.CapabilitiesPayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.capabilities
	result.Codecs = append([]teamProto.VideoCodec(nil), result.Codecs...)
	result.ICEServers = cloneICEServers(result.ICEServers)
	return result
}

// Close 先尽力发送 release_all，再关闭网络解阻读者，最后释放固定线程解码器。
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.once.Do(func() {
		s.mu.Lock()
		s.closing = true
		input := s.channels[teamProto.DataChannelInput]
		s.mu.Unlock()
		if input != nil && input.ReadyState() == pion.DataChannelStateOpen {
			// 安全释放绕过普通背压；即使发送失败，Agent 的断线追踪器仍会释放全部输入。
			data, _ := teamProto.EncodeInputEvent(teamProto.InputEvent{Type: teamProto.InputReleaseAll})
			_ = input.SendText(string(data))
		}
		s.cancel()
		if s.ws != nil {
			_ = s.ws.Close()
		}
		if s.pc != nil {
			s.closeErr = errors.Join(s.closeErr, s.pc.Close())
		}
		s.wg.Wait()
		if s.pc != nil {
			s.closeErr = errors.Join(s.closeErr, s.pc.GracefulClose())
		}
		if s.decoder != nil {
			s.closeErr = errors.Join(s.closeErr, s.decoder.Close())
		}
		close(s.done)
	})
	<-s.done
	return s.closeErr
}

// fail 只发出稳定错误并触发取消，避免在读者或 Pion 回调中等待自身退出。
func (s *Session) fail(message string) {
	if s.ctx.Err() == nil {
		if s.options.OnError != nil {
			s.options.OnError(errors.New(message))
		}
		s.cancel()
	}
}

// newID 使用系统随机源产生请求与来源标识，不引入额外全局状态。
func newID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return time.Now().UTC().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(value[:])
}
