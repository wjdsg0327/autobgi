package webrtc

import (
	"crypto/sha256"
	"encoding/json"
	"errors"

	"auto-bgi/teamProto"

	pion "github.com/pion/webrtc/v4"
)

// channelLabels 明确五条有序可靠通道，通道用途不依赖 SCTP 编号。
var channelLabels = []string{teamProto.DataChannelInput, teamProto.DataChannelClipboard, teamProto.DataChannelTelemetry, teamProto.DataChannelAbgi, teamProto.DataChannelFallbackVideo}

// ErrDataChannelNotReady 区分正常建连等待与实际断线，界面可忽略此瞬态状态。
var ErrDataChannelNotReady = errors.New("远控数据通道尚未连接")

// bindChannel 将消息回调纳入关闭等待，未知通道不会进入会话状态。
func (s *Session) bindChannel(channel *pion.DataChannel) {
	s.mu.Lock()
	s.channels[channel.Label()] = channel
	s.mu.Unlock()
	channel.OnOpen(func() { s.withCallback(s.checkReady) })
	channel.OnClose(func() { s.withCallback(func() { s.fail("远控数据通道已关闭") }) })
	channel.OnError(func(error) { s.withCallback(func() { s.fail("远控数据通道发生错误") }) })
	channel.OnMessage(func(message pion.DataChannelMessage) {
		s.withCallback(func() { s.handleChannelMessage(channel.Label(), message) })
	})
}

// checkReady 只有媒体连接和五条通道全部成功时才发布可操作状态。
func (s *Session) checkReady() {
	if s.pc.ConnectionState() != pion.PeerConnectionStateConnected {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return
	}
	for _, label := range channelLabels {
		if channel := s.channels[label]; channel == nil || channel.ReadyState() != pion.DataChannelStateOpen {
			return
		}
	}
	s.readyOnce.Do(func() { close(s.ready) })
}

// dataChannel 为公开发送方法提供关闭检查，实际 Send 仍由 Pion 保证并发安全。
func (s *Session) dataChannel(label string) (*pion.DataChannel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[label]
	if s.closing || s.ctx.Err() != nil {
		return nil, errors.New("远控数据通道已经关闭")
	}
	if channel == nil || channel.ReadyState() == pion.DataChannelStateConnecting {
		return nil, ErrDataChannelNotReady
	}
	if channel.ReadyState() != pion.DataChannelStateOpen {
		return nil, errors.New("远控数据通道已经关闭")
	}
	return channel, nil
}

// SendInput 让释放事件绕过背压；释放失败时立即断开以触发 Agent 的兜底释放。
func (s *Session) SendInput(event teamProto.InputEvent) error {
	finish, err := s.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	data, err := teamProto.EncodeInputEvent(event)
	if err != nil {
		return err
	}
	release := event.Type == teamProto.InputReleaseAll || (event.Type == teamProto.InputKeyboard && !event.Pressed) || (event.Type == teamProto.InputMouseButton && event.Action == teamProto.ButtonUp)
	channel, err := s.dataChannel(teamProto.DataChannelInput)
	if err != nil {
		// 通道尚未打开时远端不可能持有本会话的输入，失焦释放不应取消正在建立的连接。
		if release && !errors.Is(err, ErrDataChannelNotReady) {
			s.cancel()
		}
		return err
	}
	if !release && channel.BufferedAmount() > 2<<20 {
		return errors.New("输入队列拥塞，请稍后重试")
	}
	if err := channel.SendText(string(data)); err != nil {
		if release {
			s.cancel()
		}
		return errors.New("发送远端输入失败")
	}
	return nil
}

// ReleaseAll 无需保存本地按键状态即可安全释放 Agent 上的全部输入。
func (s *Session) ReleaseAll() error {
	return s.SendInput(teamProto.InputEvent{Type: teamProto.InputReleaseAll})
}

// SendClipboard 同时使用来源与内容摘要去重，UI 回写刚收到的文本不会回环。
func (s *Session) SendClipboard(text string) error {
	finish, err := s.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	message := teamProto.ClipboardMessage{Type: "text", Text: text, OriginID: s.originID}
	if err := message.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	channel, err := s.dataChannel(teamProto.DataChannelClipboard)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(text))
	s.clipboardMu.Lock()
	defer s.clipboardMu.Unlock()
	if s.clipboardSet && s.clipboardSum == sum {
		return nil
	}
	if channel.BufferedAmount() > 2<<20 {
		return errors.New("剪贴板队列拥塞，请稍后重试")
	}
	if err := channel.SendText(string(data)); err != nil {
		return errors.New("发送远端剪贴板失败")
	}
	s.clipboardSet, s.clipboardSum = true, sum
	return nil
}

// SendABGI 将共享协议的控制消息直接交付业务通道，不经过本机 HTTP 服务。
func (s *Session) SendABGI(message teamProto.AbgiControlMessage) error {
	finish, err := s.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	if err := message.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(data) > teamProto.MaxSignalBytes {
		return errors.New("业务控制消息超过大小限制")
	}
	channel, err := s.dataChannel(teamProto.DataChannelAbgi)
	if err != nil {
		return err
	}
	if channel.BufferedAmount() > 2<<20 {
		return errors.New("业务控制队列拥塞，请稍后重试")
	}
	if channel.SendText(string(data)) != nil {
		return errors.New("发送远端业务控制失败")
	}
	return nil
}

// handleChannelMessage 对文本及二进制严格分流，异常帧不会挤入 UI 队列。
func (s *Session) handleChannelMessage(label string, message pion.DataChannelMessage) {
	if label == teamProto.DataChannelFallbackVideo {
		if !message.IsString {
			s.handleJPEG(message.Data)
		}
		return
	}
	if !message.IsString || len(message.Data) > teamProto.MaxClipboardBytes*6+4096 {
		return
	}
	switch label {
	case teamProto.DataChannelClipboard:
		s.receiveClipboard(message.Data)
	case teamProto.DataChannelTelemetry:
		stats, err := teamProto.DecodeTelemetryStats(message.Data)
		if err != nil {
			return
		}
		s.telemetryMu.Lock()
		s.telemetry = stats
		s.telemetryMu.Unlock()
		if s.options.OnTelemetry != nil {
			s.options.OnTelemetry(stats)
		}
	case teamProto.DataChannelAbgi:
		if len(message.Data) <= teamProto.MaxSignalBytes && json.Valid(message.Data) && s.options.OnABGIMessage != nil {
			s.options.OnABGIMessage(append(json.RawMessage(nil), message.Data...))
		}
	}
}

// receiveClipboard 在回调之前记录摘要，回调同步写入系统剪贴板也不会反射回去。
func (s *Session) receiveClipboard(data []byte) {
	message, err := teamProto.DecodeClipboardMessage(data)
	if err != nil || message.OriginID == s.originID {
		return
	}
	sum := sha256.Sum256([]byte(message.Text))
	s.clipboardMu.Lock()
	duplicate := s.clipboardSet && s.clipboardSum == sum
	s.clipboardSet, s.clipboardSum = true, sum
	s.clipboardMu.Unlock()
	if !duplicate && s.options.OnClipboard != nil {
		s.options.OnClipboard(message.Text)
	}
}
