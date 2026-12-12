package teamAgent

import (
	"bytes"
	"sync"
	"time"

	"auto-bgi/teamAgent/capture"
	"auto-bgi/teamAgent/encoder"
	"auto-bgi/teamProto"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// streamStats 只统计实际成功发送的帧，避免将采集次数当成远端 FPS。
type streamStats struct {
	mu            sync.Mutex
	width, height int
	frames, bytes int64
	last          time.Time
}

// cursorVisibilityTracker 只在首次采样后报告真实状态翻转。
type cursorVisibilityTracker struct {
	known, visible bool
	pending        bool
}

// update 保存最新可见性并指出是否应立即发送遥测。
func (tracker *cursorVisibilityTracker) update(visible bool) bool {
	changed := !tracker.known || tracker.visible != visible
	tracker.known, tracker.visible = true, visible
	if changed {
		tracker.pending = true
	}
	return changed
}

// setSize 保留当前实际画面尺寸，编码器缩放后使用编码输出覆盖。
func (stats *streamStats) setSize(width, height int) {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	stats.width, stats.height = max(1, width), max(1, height)
}

// size 避免视频与信令协程同时读写分辨率。
func (stats *streamStats) size() (int, int) {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	return stats.width, stats.height
}

// sent 使用真实编码字节数，码率单位为十进制 Kbps。
func (stats *streamStats) sent(frame encoder.EncodedFrame) {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	stats.frames++
	stats.bytes += int64(len(frame.Data))
	stats.width, stats.height = frame.Width, frame.Height
}

// snapshot 每个周期清空计数，静态桌面无新帧时自然得到零 FPS。
func (stats *streamStats) snapshot(now time.Time, mode teamProto.EncodingMode, rtt time.Duration, cursorVisible *bool) teamProto.TelemetryStats {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	result := stats.telemetryLocked(now, mode, rtt, cursorVisible)
	stats.frames, stats.bytes, stats.last = 0, 0, now
	return result
}

// peek 在光标翻转时读取当前指标但不清空一秒统计周期，避免切屏通知改变 FPS 口径。
func (stats *streamStats) peek(now time.Time, mode teamProto.EncodingMode, rtt time.Duration, cursorVisible *bool) teamProto.TelemetryStats {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	return stats.telemetryLocked(now, mode, rtt, cursorVisible)
}

// telemetryLocked 统一计算遥测字段，调用方必须持有 stats.mu。
func (stats *streamStats) telemetryLocked(now time.Time, mode teamProto.EncodingMode, rtt time.Duration, cursorVisible *bool) teamProto.TelemetryStats {
	elapsed := now.Sub(stats.last).Seconds()
	if stats.last.IsZero() || elapsed <= 0 {
		elapsed = 1
	}
	result := teamProto.TelemetryStats{EncodingMode: mode, FPS: float64(stats.frames) / elapsed, BitrateKbps: int(float64(stats.bytes*8) / elapsed / 1000), RTTMilliseconds: float64(rtt) / float64(time.Millisecond), ScreenWidth: stats.width, ScreenHeight: stats.height, CursorVisible: cursorVisible}
	return result
}

// videoLoop 单协程拥有采集与编码调用，系统切桌面时允许工厂自动重建或降级。
func (s *Session) videoLoop() {
	mode := s.encoder.Mode()
	var latest capture.Frame
	var nextFrame, lastSent, lastRTPAdvance time.Time
	// 编码器缓冲期间继续复用桌面快照投喂，不能被静态画面去重阻断流水线。
	buffering := false
	for {
		if s.ctx.Err() != nil {
			return
		}
		if s.pc.ConnectionState() != webrtc.PeerConnectionStateConnected ||
			(mode == teamProto.EncodingJPEGFallback && s.dataChannel(teamProto.DataChannelFallbackVideo) == nil) {
			if !s.waitVideo(50 * time.Millisecond) {
				return
			}
			continue
		}
		// 先等到允许发送的时刻再抓新画面，低帧率不会把旧快照滞留整帧周期。
		if !s.waitVideo(time.Until(nextFrame)) {
			return
		}
		target := s.stream.snapshot()
		period := time.Second / time.Duration(target.fps)
		started := time.Now()
		// 采集最多等十六毫秒；已有桌面变化立即返回并进入编码。
		frame, present, err := s.capturer.AcquireFrame(s.ctx, captureWait(period, nextFrame))
		captureCost := time.Since(started)
		if err != nil {
			if !s.waitVideo(min(period, 16*time.Millisecond)) {
				return
			}
			continue
		}
		changed := present && !sameDesktop(latest, frame)
		if present {
			latest = frame
		}
		// GDI 也去重；DXGI 静止时复用最近快照，每秒保活或响应关键帧请求。
		if len(latest.BGRA) == 0 || (!changed && !buffering && !s.forceKey.Load() && time.Since(lastSent) < time.Second) {
			if !s.waitVideo(min(period, 16*time.Millisecond) - time.Since(started)) {
				return
			}
			continue
		}
		// 调档可能发生在采集期间，此处重新读取周期以即时采用新上限。
		period = time.Second / time.Duration(s.stream.snapshot().fps)
		encodeStarted := time.Now()
		nextFrame = encodeStarted.Add(period)
		// 只领取本次请求；编码期间新到达的 PLI 仍保留在原子标志中。
		keyframe := s.forceKey.Swap(false)
		encoded, err := s.encoder.Encode(latest, keyframe)
		if err != nil {
			s.forceKey.Store(true)
			s.observeStream(captureCost+time.Since(encodeStarted), true)
			continue
		}
		mode = s.updateVideoCapabilities(encoded, mode)
		if len(encoded.Data) == 0 {
			buffering = true
			// 空输出尚未满足关键帧请求，下一张输入必须继续携带该请求。
			if keyframe {
				s.forceKey.Store(true)
			}
			s.observeStream(captureCost+time.Since(encodeStarted), false)
			continue
		}
		// 取出的可能是先前排队画面，按编码器提示继续驱动，直到待发送队列排空。
		buffering = encoded.NeedsInput
		if keyframe && !encoded.KeyFrame {
			// 旧 P 帧尚未满足本次 PLI，不能吞掉后续真实输入所需的关键帧请求。
			s.forceKey.Store(true)
		}
		now := time.Now()
		if mode != teamProto.EncodingJPEGFallback {
			// Pion 在当前载荷之后推进 Duration，故先用空样本补上真实时间间隔。
			encoded.Duration = 0
			if !lastRTPAdvance.IsZero() {
				encoded.Duration = now.Sub(lastRTPAdvance)
			}
			// 即使写包失败，空样本也已推进时间轴，下一次不能重复补偿这段间隔。
			lastRTPAdvance = now
		}
		sent := s.sendVideo(encoded, mode)
		if sent {
			lastSent = now
			s.stats.sent(encoded)
		} else {
			s.forceKey.Store(true)
		}
		s.observeStream(captureCost+time.Since(encodeStarted), !sent)
	}
}

// captureWait 将采集阻塞上限限制为十六毫秒，避免原先固定百毫秒等待拖慢交互。
func captureWait(period time.Duration, next time.Time) time.Duration {
	budget := min(period, 16*time.Millisecond)
	if remaining := time.Until(next); remaining > 0 {
		budget = min(budget, remaining)
	}
	return max(time.Millisecond, budget)
}

// sameDesktop 比较快照内容而非采集时间，静态 GDI 和仅光标事件不重复编码。
func sameDesktop(previous, current capture.Frame) bool {
	return previous.Width == current.Width && previous.Height == current.Height &&
		previous.Stride == current.Stride && bytes.Equal(previous.BGRA, current.BGRA)
}

// waitVideo 可被退出和调档提前打断；无剩余预算时直接进入下一步。
func (s *Session) waitVideo(delay time.Duration) bool {
	if delay <= 0 {
		return s.ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		return false
	case <-s.streamChanged:
		return true
	case <-timer.C:
		return true
	}
}

// updateVideoCapabilities 只在真实编码模式或输出尺寸变化时通知控制端。
func (s *Session) updateVideoCapabilities(encoded encoder.EncodedFrame, mode teamProto.EncodingMode) teamProto.EncodingMode {
	newMode := s.encoder.Mode()
	width, height := s.stats.size()
	sizeChanged := len(encoded.Data) != 0 && (width != encoded.Width || height != encoded.Height)
	if sizeChanged {
		s.stats.setSize(encoded.Width, encoded.Height)
	}
	if newMode != mode || sizeChanged {
		_ = s.sendCapabilities()
	}
	return newMode
}

// sendVideo 丢弃慢客户端的旧 JPEG，限制队列增长；H264 使用 RTP 时间戳推流。
func (s *Session) sendVideo(frame encoder.EncodedFrame, mode teamProto.EncodingMode) bool {
	if mode == teamProto.EncodingJPEGFallback {
		channel := s.dataChannel(teamProto.DataChannelFallbackVideo)
		if channel == nil || channel.BufferedAmount() > 256<<10 {
			return false
		}
		return channel.Send(frame.Data) == nil
	}
	if s.track == nil {
		return false
	}
	if frame.Duration > 0 {
		if err := s.track.WriteSample(media.Sample{Duration: frame.Duration}); err != nil {
			return false
		}
	}
	return s.track.WriteSample(media.Sample{Data: frame.Data}) == nil
}

// telemetryLoop 每秒发布真实编码后端和发送计数，不触发额外抓屏。
func (s *Session) telemetryLoop() {
	s.telemetryLoopWithCursor(capture.CursorVisible)
}

// telemetryLoopWithCursor 将系统查询隔离为轻量依赖，复用相同轮询与真实数据通道发送逻辑。
func (s *Session) telemetryLoopWithCursor(queryCursor func() (bool, error)) {
	// 高频轮询只负责状态变化，常规统计仍由独立的一秒周期清零。
	pollTicker := time.NewTicker(25 * time.Millisecond)
	defer pollTicker.Stop()
	statsTicker := time.NewTicker(time.Second)
	defer statsTicker.Stop()
	var cursor cursorVisibilityTracker
	decorate := func(stats teamProto.TelemetryStats) teamProto.TelemetryStats {
		if target := s.stream.snapshot(); target.extended {
			stats.TargetFPS, stats.TargetBitrateKbps = target.fps, target.bitrate
			stats.CandidateType = s.candidateType()
		}
		return stats
	}
	poll := func(now time.Time) {
		visible, err := queryCursor()
		if err != nil {
			return
		}
		cursor.update(visible)
		if cursor.pending {
			value := visible
			immediate := s.stats.peek(now, s.encoder.Mode(), time.Duration(s.rttNanos.Load()), &value)
			if s.sendJSON(teamProto.DataChannelTelemetry, decorate(immediate)) == nil {
				cursor.pending = false
			}
		}
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-pollTicker.C:
			poll(now)
		case now := <-statsTicker.C:
			var cursorPtr *bool
			if cursor.known {
				value := cursor.visible
				cursorPtr = &value
			}
			_ = s.sendJSON(teamProto.DataChannelTelemetry, decorate(s.stats.snapshot(now, s.encoder.Mode(), time.Duration(s.rttNanos.Load()), cursorPtr)))
		}
	}
}

// candidateType 读取实际选中的候选；中继优先标注，避免把 TURN 路径误报成直连。
func (s *Session) candidateType() string {
	transport := s.pc.SCTP()
	if transport == nil || transport.Transport() == nil {
		return ""
	}
	pair, err := transport.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || pair == nil || pair.Local == nil || pair.Remote == nil {
		return ""
	}
	for _, candidate := range []*webrtc.ICECandidate{pair.Local, pair.Remote} {
		if candidate.Typ == webrtc.ICECandidateTypeRelay {
			return "relay"
		}
	}
	return pair.Local.Typ.String()
}
