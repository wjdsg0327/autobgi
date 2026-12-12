package webrtc

import (
	"errors"
	"log"
	"net"
	"reflect"
	"strconv"
	"strings"

	"auto-bgi/teamProto"

	"github.com/pion/interceptor"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
	pion "github.com/pion/webrtc/v4"
)

// nativeAPI 将 High Profile 放在首位，兼容 Agent 的高画质编码与低档回退配置。
func nativeAPI() (*pion.API, error) {
	media := &pion.MediaEngine{}
	for index, profile := range []string{"640033", "4d0033", "42e01f", "42001f"} {
		codec := pion.RTPCodecParameters{RTPCodecCapability: pion.RTPCodecCapability{MimeType: pion.MimeTypeH264, ClockRate: 90000,
			SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=" + profile,
			RTCPFeedback: []pion.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "goog-remb"}}}, PayloadType: pion.PayloadType(96 + index*2)}
		if err := media.RegisterCodec(codec, pion.RTPCodecTypeVideo); err != nil {
			return nil, err
		}
	}
	registry := &interceptor.Registry{}
	if err := pion.RegisterDefaultInterceptors(media, registry); err != nil {
		return nil, err
	}
	settings := pion.SettingEngine{}
	// 单包缓冲留出 RTP 扩展头余量；它不改变发送 MTU，也不等同于操作系统 UDP 队列。
	settings.SetReceiveMTU(2048)
	network, err := stdnet.NewNet()
	if err != nil {
		return nil, err
	}
	settings.SetNet(&videoUDPNet{Net: network})
	settings.SetSCTPMaxMessageSize(8 << 20)
	return pion.NewAPI(pion.WithMediaEngine(media), pion.WithInterceptorRegistry(registry), pion.WithSettingEngine(settings)), nil
}

// videoUDPNet 只调整 Pion 自己创建的套接字缓冲，连接关闭仍由 ICE 负责。
type videoUDPNet struct{ transport.Net }

// Interfaces 每次收集候选时读取当前网卡，避免长期运行的连接工厂冻结启动时的网络快照。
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
		log.Printf("[teamClient] 设置 UDP 接收缓冲失败: %v", err)
	}
	if err := buffered.SetWriteBuffer(4 << 20); err != nil {
		log.Printf("[teamClient] 设置 UDP 发送缓冲失败: %v", err)
	}
}

// createPeer 在发布会话前完成通道及回调注册，避免首次视频或输入事件遗漏。
func (s *Session) createPeer() error {
	api := s.options.API
	if api == nil {
		var err error
		api, err = nativeAPI()
		if err != nil {
			return err
		}
	}
	s.iceServers = mergeICEServers(s.options.ICESettings.ICEServers, s.capabilities.ICEServers, s.options.ICESettings.UseDefaultSTUN)
	pc, err := api.NewPeerConnection(pion.Configuration{ICEServers: pionServers(s.iceServers)})
	if err != nil {
		return errors.New("创建原生 WebRTC 连接失败")
	}
	s.pc = pc
	pc.OnICECandidate(func(candidate *pion.ICECandidate) {
		s.withCallback(func() {
			if candidate == nil {
				return
			}
			value := candidate.ToJSON()
			if err := s.emit(teamProto.SignalCandidate, "", teamProto.CandidatePayload{Candidate: value.Candidate, SDPMid: value.SDPMid, SDPMLineIndex: value.SDPMLineIndex, UsernameFragment: value.UsernameFragment}); err != nil {
				s.fail("本地 ICE 候选发送失败")
			}
		})
	})
	pc.OnConnectionStateChange(func(state pion.PeerConnectionState) {
		s.withCallback(func() {
			if s.options.OnState != nil {
				s.options.OnState(state)
			}
			if state == pion.PeerConnectionStateConnected {
				s.checkReady()
			}
			if state == pion.PeerConnectionStateFailed || state == pion.PeerConnectionStateDisconnected || state == pion.PeerConnectionStateClosed {
				s.fail("远端媒体连接已断开")
			}
		})
	})
	pc.OnDataChannel(func(channel *pion.DataChannel) { _ = channel.Close() })
	pc.OnTrack(func(track *pion.TrackRemote, _ *pion.RTPReceiver) {
		s.withCallback(func() { s.acceptTrack(track) })
	})
	for _, label := range channelLabels {
		channel, err := pc.CreateDataChannel(label, nil)
		if err != nil {
			return errors.New("创建远控数据通道失败")
		}
		s.bindChannel(channel)
	}
	_, err = pc.AddTransceiverFromKind(pion.RTPCodecTypeVideo, pion.RTPTransceiverInit{Direction: pion.RTPTransceiverDirectionRecvonly})
	return err
}

// updateICE 接收后续能力快照中的 TURN，只在尚未连接时补发 ICE restart。
func (s *Session) updateICE(remote []teamProto.ICEServerInfo) error {
	merged := mergeICEServers(s.options.ICESettings.ICEServers, remote, s.options.ICESettings.UseDefaultSTUN)
	if reflect.DeepEqual(merged, s.iceServers) {
		return nil
	}
	config := s.pc.GetConfiguration()
	config.ICEServers = pionServers(merged)
	if err := s.pc.SetConfiguration(config); err != nil {
		return err
	}
	s.iceServers = merged
	if s.pc.ConnectionState() == pion.PeerConnectionStateConnected {
		return nil
	}
	if s.pc.SignalingState() == pion.SignalingStateStable {
		return s.makeOffer(true)
	}
	s.restartICE = true
	return nil
}

// mergeICEServers 按 URL 去重且本地凭据优先，关闭默认 STUN 时只吸收远端 TURN。
func mergeICEServers(local, remote []teamProto.ICEServerInfo, allowRemoteSTUN bool) []teamProto.ICEServerInfo {
	merged := make([]teamProto.ICEServerInfo, 0, len(local)+len(remote))
	seen := map[string]bool{}
	for index, group := range [][]teamProto.ICEServerInfo{local, remote} {
		for _, server := range group {
			item := teamProto.ICEServerInfo{Username: server.Username, Credential: server.Credential}
			if server.Validate() != nil {
				continue
			}
			for _, address := range server.URLs {
				key := strings.ToLower(address)
				if seen[key] || (index == 1 && !allowRemoteSTUN && !strings.HasPrefix(key, "turn:") && !strings.HasPrefix(key, "turns:")) {
					continue
				}
				seen[key] = true
				item.URLs = append(item.URLs, address)
			}
			if len(item.URLs) > 0 {
				merged = append(merged, item)
			}
		}
	}
	return merged
}

// cloneICEServers 切断配置和能力快照中的 URL 切片引用。
func cloneICEServers(servers []teamProto.ICEServerInfo) []teamProto.ICEServerInfo {
	result := append([]teamProto.ICEServerInfo(nil), servers...)
	for index := range result {
		result[index].URLs = append([]string(nil), result[index].URLs...)
	}
	return result
}

// pionServers 只在 Go 内存中转换 TURN 凭据，不将其交付界面或日志。
func pionServers(servers []teamProto.ICEServerInfo) []pion.ICEServer {
	result := make([]pion.ICEServer, 0, len(servers))
	for _, server := range servers {
		result = append(result, pion.ICEServer{URLs: append([]string(nil), server.URLs...), Username: server.Username, Credential: server.Credential})
	}
	return result
}

// tuneVideoSDP 只调整视频段带宽和 H264 编码提示，保留所有 ICE 与指纹字段。
func tuneVideoSDP(sdp string, bitrate int) string {
	lines := strings.Split(strings.ReplaceAll(sdp, "\r\n", "\n"), "\n")
	video, inserted := false, false
	result := make([]string, 0, len(lines)+2)
	for _, line := range lines {
		if strings.HasPrefix(line, "m=") {
			video = strings.HasPrefix(line, "m=video ")
			inserted = false
		}
		if video && (strings.HasPrefix(line, "b=AS:") || strings.HasPrefix(line, "b=TIAS:")) {
			continue
		}
		if video && !inserted && (strings.HasPrefix(line, "a=") || strings.HasPrefix(line, "b=")) {
			result = append(result, "b=AS:"+strconv.Itoa(bitrate))
			inserted = true
		}
		if video && strings.HasPrefix(line, "a=fmtp:") && strings.Contains(line, "profile-level-id=") {
			line += ";x-google-min-bitrate=3000;x-google-start-bitrate=" + strconv.Itoa(bitrate) + ";x-google-max-bitrate=" + strconv.Itoa(bitrate)
		}
		result = append(result, line)
	}
	return strings.Join(result, "\r\n")
}
