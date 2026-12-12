package teamAgent

import (
	"context"
	"errors"
	"log"
	"net"
	"sync"
	"time"

	"auto-bgi/teamAgent/capture"
	"auto-bgi/teamAgent/encoder"
	agentinput "auto-bgi/teamAgent/input"
	"auto-bgi/teamProto"

	"github.com/google/uuid"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
	"github.com/pion/webrtc/v4"
)

// AbgiBridge 只开放显式业务回调，避免远程消息任意调用本机接口。
type AbgiBridge interface {
	Handle(context.Context, teamProto.AbgiControlMessage) (any, error)
}

// Options 开放系统资源工厂，使测试无需接触真实键鼠或剪贴板。
type Options struct {
	MaxSessions        int
	IdleTimeout        time.Duration
	HeartbeatInterval  time.Duration
	DeviceID           string
	ICEServers         []webrtc.ICEServer
	DisableDefaultSTUN bool // 离线部署可显式禁用公共探测，不影响宿主传入的 ICE 配置。
	API                *webrtc.API
	Encoder            encoder.Options
	CaptureFactory     func() (capture.Capturer, error)
	EncoderFactory     func(encoder.Options) (encoder.VideoEncoder, error)
	InputFactory       func() agentinput.Backend
	ClipboardFactory   func() agentinput.Clipboard
	Bridge             AbgiBridge
}

// Error 提供稳定协议错误码，同时保留可展示的中文说明。
type Error struct {
	Code    string
	Message string
}

// Error 便于宿主日志和协议错误载荷共同使用。
func (e *Error) Error() string { return e.Message }

// Manager 同时保护会话名额和初始化预约，避免并发建连突破上限。
type Manager struct {
	mu       sync.Mutex
	options  Options
	sessions map[string]*Session
	closed   bool
	starting sync.WaitGroup
	once     sync.Once
	done     chan struct{}
	closeErr error
}

// NewManager 延迟创建桌面资源，未连接时不占用显卡和编码器。
func NewManager(options Options) *Manager {
	if options.MaxSessions <= 0 {
		options.MaxSessions = 2
	}
	if options.HeartbeatInterval <= 0 {
		options.HeartbeatInterval = 10 * time.Second
	}
	if options.IdleTimeout <= options.HeartbeatInterval {
		options.IdleTimeout = 3 * options.HeartbeatInterval
	}
	if options.DeviceID == "" {
		options.DeviceID = "abgi-local"
	}
	// 采集和编码必须使用同一帧率，避免 RTP 时间戳按不同默认值推进。
	if options.Encoder.FPS <= 0 || options.Encoder.FPS > 60 {
		options.Encoder.FPS = 60
	}
	if options.Encoder.BitrateKbps <= 0 || options.Encoder.BitrateKbps > 50000 {
		options.Encoder.BitrateKbps = 16000
	}
	// nil 表示宿主未配置；显式空切片或开关允许纯局域网部署不访问公共服务。
	if options.ICEServers == nil && !options.DisableDefaultSTUN {
		options.ICEServers = []webrtc.ICEServer{{URLs: []string{
			"stun:stun.miwifi.com:3478", "stun:stun.chat.bilibili.com:3478",
			"stun:stun.qq.com:3478", "stun:stun.l.google.com:19302",
		}}}
	}
	if options.CaptureFactory == nil {
		options.CaptureFactory = capture.New
	}
	if options.EncoderFactory == nil {
		options.EncoderFactory = encoder.New
	}
	if options.InputFactory == nil {
		options.InputFactory = agentinput.NewBackend
	}
	if options.ClipboardFactory == nil {
		options.ClipboardFactory = agentinput.NewClipboard
	}
	if options.API == nil {
		settings := webrtc.SettingEngine{}
		// 单包缓冲留出 RTP 扩展头余量；它不改变发送 MTU，也不等同于操作系统 UDP 队列。
		settings.SetReceiveMTU(2048)
		if network, err := stdnet.NewNet(); err == nil {
			settings.SetNet(&videoUDPNet{Net: network})
		} else {
			log.Printf("[teamAgent] 初始化 UDP 缓冲适配失败，使用 Pion 默认网络: %v", err)
		}
		// 协议允许 1MiB 剪贴板；显式声明接收上限避免默认 SCTP 限制截断文本。
		settings.SetSCTPMaxMessageSize(teamProto.MaxClipboardBytes*6 + 4096)
		options.API = webrtc.NewAPI(webrtc.WithSettingEngine(settings))
	}
	options.ICEServers = cloneICEServers(options.ICEServers)
	return &Manager{options: options, sessions: make(map[string]*Session), done: make(chan struct{})}
}

// videoUDPNet 只调整 Pion 自己创建的套接字缓冲，连接关闭仍由 ICE 负责。
type videoUDPNet struct{ transport.Net }

// Interfaces 每次收集候选时读取当前网卡，避免长期运行的管理器冻结启动时的网络快照。
func (network *videoUDPNet) Interfaces() ([]*transport.Interface, error) {
	current, err := stdnet.NewNet()
	if err != nil {
		return nil, err
	}
	return current.Interfaces()
}

// ListenUDP 为本地和 STUN 候选预留关键帧突发所需的内核队列。
func (network *videoUDPNet) ListenUDP(protocol string, address *net.UDPAddr) (transport.UDPConn, error) {
	connection, err := network.Net.ListenUDP(protocol, address)
	if err == nil {
		configureVideoUDPBuffer(connection)
	}
	return connection, err
}

// DialUDP 为通过 UDP 连接的候选应用相同缓冲设置。
func (network *videoUDPNet) DialUDP(protocol string, local, remote *net.UDPAddr) (transport.UDPConn, error) {
	connection, err := network.Net.DialUDP(protocol, local, remote)
	if err == nil {
		configureVideoUDPBuffer(connection)
	}
	return connection, err
}

// ListenPacket 覆盖 TURN 使用的分组套接字路径，不改变原有地址与协议选择。
func (network *videoUDPNet) ListenPacket(protocol, address string) (net.PacketConn, error) {
	connection, err := network.Net.ListenPacket(protocol, address)
	if err == nil {
		configureVideoUDPBuffer(connection)
	}
	return connection, err
}

// configureVideoUDPBuffer 尝试扩大实际内核收发队列；系统拒绝可选优化时不影响建连。
func configureVideoUDPBuffer(connection any) {
	buffered, ok := connection.(interface {
		SetReadBuffer(int) error
		SetWriteBuffer(int) error
	})
	if !ok {
		return
	}
	if err := buffered.SetReadBuffer(4 << 20); err != nil {
		log.Printf("[teamAgent] 设置 UDP 接收缓冲失败: %v", err)
	}
	if err := buffered.SetWriteBuffer(4 << 20); err != nil {
		log.Printf("[teamAgent] 设置 UDP 发送缓冲失败: %v", err)
	}
}

// cloneICEServers 复制嵌套 URL 切片，防止宿主修改配置与建连发生竞态。
func cloneICEServers(servers []webrtc.ICEServer) []webrtc.ICEServer {
	result := append([]webrtc.ICEServer(nil), servers...)
	for i := range result {
		result[i].URLs = append([]string(nil), servers[i].URLs...)
	}
	return result
}

// NewSession 由已鉴权入口调用；首条信令声明实际初始化成功的编码能力。
func (m *Manager) NewSession(ctx context.Context, send func(teamProto.SignalEnvelope) error) (*Session, error) {
	if m == nil || send == nil || ctx == nil {
		return nil, errors.New("管理器、上下文和信令发送器不能为空")
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, &Error{Code: "AGENT_CLOSED", Message: "远控管理器已关闭"}
	}
	if len(m.sessions) >= m.options.MaxSessions {
		m.mu.Unlock()
		return nil, &Error{Code: "SESSION_LIMIT", Message: "已达到远控会话数上限"}
	}
	id := uuid.NewString()
	m.sessions[id] = nil
	m.starting.Add(1)
	m.mu.Unlock()
	defer m.starting.Done()
	session, err := newSession(ctx, m, id, send)
	if err != nil {
		m.remove(id)
		return nil, err
	}
	m.mu.Lock()
	closed := m.closed
	if !closed {
		m.sessions[id] = session
	}
	m.mu.Unlock()
	if closed {
		return nil, errors.Join(&Error{Code: "AGENT_CLOSED", Message: "远控管理器已关闭"}, session.Close())
	}
	session.start()
	if err = session.sendCapabilities(); err != nil {
		return nil, errors.Join(err, session.Close())
	}
	return session, nil
}

// remove 只在资源全部释放后归还名额，避免新旧会话同时操作旧资源。
func (m *Manager) remove(id string) {
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
}

// ActiveSessions 包含正在初始化的预约，用于诊断资源占用。
func (m *Manager) ActiveSessions() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// Close 先阻止新预约，再等待初始化和全部会话清理，重复关闭安全。
func (m *Manager) Close() error {
	if m == nil {
		return nil
	}
	m.once.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		m.starting.Wait()
		m.mu.Lock()
		sessions := make([]*Session, 0, len(m.sessions))
		for _, session := range m.sessions {
			if session != nil {
				sessions = append(sessions, session)
			}
		}
		m.mu.Unlock()
		for _, session := range sessions {
			m.closeErr = errors.Join(m.closeErr, session.Close())
		}
		close(m.done)
	})
	<-m.done
	return m.closeErr
}
