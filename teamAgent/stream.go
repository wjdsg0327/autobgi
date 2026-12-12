package teamAgent

import (
	"sync"
	"time"

	"auto-bgi/teamProto"
)

// streamControl 只改变帧率与码率，采集尺寸始终交给桌面和编码器决定。
type streamControl struct {
	mu                        sync.Mutex
	fps, bitrate, ceilingFPS  int
	ceilingBitrate            int
	slowFrames, healthyFrames int
	extended                  bool
}

// streamTarget 为视频和遥测提供同一时刻的目标，避免分别读取产生不一致。
type streamTarget struct {
	fps, bitrate int
	extended     bool
}

// reset 使用管理器已规范化的默认值，首次连接无需客户端发送新协议。
func (control *streamControl) reset(fps, bitrate int) {
	control.fps, control.ceilingFPS = fps, fps
	control.bitrate, control.ceilingBitrate = bitrate, bitrate
}

// snapshot 不持锁调用编码器，避免遥测与编码器内部互斥锁形成锁环。
func (control *streamControl) snapshot() streamTarget {
	control.mu.Lock()
	defer control.mu.Unlock()
	return streamTarget{fps: control.fps, bitrate: control.bitrate, extended: control.extended}
}

// configureStream 将用户档位作为恢复上限，并清空上一档位积累的压力样本。
func (s *Session) configureStream(config teamProto.StreamConfigPayload) error {
	if err := config.Validate(); err != nil {
		return err
	}
	s.stream.mu.Lock()
	defer s.stream.mu.Unlock()
	fps := config.FPS
	if s.encoder.Mode() == teamProto.EncodingJPEGFallback {
		fps = min(fps, 15)
	}
	if err := s.encoder.Reconfigure(fps, config.BitrateKbps); err != nil {
		return err
	}
	s.stream.fps, s.stream.bitrate = fps, config.BitrateKbps
	s.stream.ceilingFPS, s.stream.ceilingBitrate = config.FPS, config.BitrateKbps
	s.stream.slowFrames, s.stream.healthyFrames = 0, 0
	s.stream.extended = true
	s.forceKey.Store(true)
	select {
	case s.streamChanged <- struct{}{}:
	default:
	}
	return nil
}

// lowerFPS 保留用户的非标准上限，同时沿常用帧率阶梯减少编码与网络压力。
func lowerFPS(fps int) int {
	for _, next := range []int{30, 20, 15, 10, 5, 1} {
		if next < fps {
			return next
		}
	}
	return 1
}

// higherFPS 逐档恢复且不超过手动设置，防止恢复时突增为默认六十帧。
func higherFPS(fps, ceiling int) int {
	for _, next := range []int{5, 10, 15, 20, 30, 60} {
		if next > fps {
			return min(next, ceiling)
		}
	}
	return ceiling
}

// observeStream 连续超预算才降档，连续三秒健康样本才回升，避免档位抖动。
func (s *Session) observeStream(processing time.Duration, pressure bool) {
	s.stream.mu.Lock()
	defer s.stream.mu.Unlock()
	control := &s.stream
	fps := control.fps
	budget := time.Second / time.Duration(fps)
	if pressure || processing > budget {
		control.slowFrames++
		control.healthyFrames = 0
	} else {
		control.slowFrames = 0
		if processing < budget*3/4 {
			control.healthyFrames++
		} else {
			control.healthyFrames = 0
		}
	}
	ceiling := control.ceilingFPS
	if s.encoder.Mode() == teamProto.EncodingJPEGFallback {
		ceiling = min(ceiling, 15)
	}
	next := min(fps, ceiling)
	if control.slowFrames >= 8 {
		// 运行期刚回退 JPEG 时，降档阶梯也必须遵守十五帧的后端上限。
		next = min(lowerFPS(fps), ceiling)
	} else if control.healthyFrames >= max(30, fps*3) && fps < ceiling {
		next = higherFPS(fps, ceiling)
	}
	if next == fps {
		return
	}
	// 编码超时优先降帧减负，始终保留用户目标码率，避免低帧率桌面文字被二次压糊。
	bitrate := control.ceilingBitrate
	if s.encoder.Reconfigure(next, bitrate) == nil {
		control.fps, control.bitrate = next, bitrate
		control.slowFrames, control.healthyFrames = 0, 0
		s.forceKey.Store(true)
	}
}
