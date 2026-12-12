package webrtc

import (
	"bytes"
	"errors"
	"image/jpeg"
	"net"
	"strings"
	"time"

	"auto-bgi/teamClient/internal/decoder"

	"github.com/pion/rtcp"
	pion "github.com/pion/webrtc/v4"
)

// acceptTrack 只接收单条 H264 视频轨，解码器始终先于读取协程建立并后于其释放。
func (s *Session) acceptTrack(track *pion.TrackRemote) {
	if track.Kind() != pion.RTPCodecTypeVideo || !strings.EqualFold(track.Codec().MimeType, pion.MimeTypeH264) {
		return
	}
	s.mu.Lock()
	if s.videoStarted || s.closing {
		s.mu.Unlock()
		return
	}
	s.videoStarted = true
	s.mu.Unlock()
	codec, err := s.options.DecoderFactory()
	if err != nil {
		s.fail("无法初始化系统 H264 解码器")
		return
	}
	s.decoder = codec
	s.launch(func() { s.readVideo(track, codec) })
}

// readVideo 将丢包恢复与解码串在单个读取循环，始终按 RTP 访问单元顺序提交解码。
func (s *Session) readVideo(track *pion.TrackRemote, codec decoder.H264Decoder) {
	var lastPLI time.Time
	requestPLI := func() {
		if s.ctx.Err() != nil || time.Since(lastPLI) < 200*time.Millisecond {
			return
		}
		lastPLI = time.Now()
		_ = s.pc.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(track.SSRC())}})
	}
	packets := decoder.NewH264Depacketizer(requestPLI)
	requestPLI()
	for s.ctx.Err() == nil {
		// 短读期限只负责驱动乱序缺口到期；正常包一到便立即返回，不增加帧延迟。
		if err := track.SetReadDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
			return
		}
		packet, _, err := track.ReadRTP()
		var units [][]byte
		if err != nil {
			var timeout net.Error
			if !errors.As(err, &timeout) || !timeout.Timeout() {
				return
			}
			units, err = packets.Poll()
		} else {
			s.rxBytes.Add(uint64(packet.MarshalSize()))
			units, err = packets.Push(packet)
		}
		if err != nil {
			requestPLI()
		}
		s.decodeVideoUnits(codec, packets, units, requestPLI)
	}
}

// decodeVideoUnits 遇到原生解码错误立即关闭门禁，并丢弃同批尚未解码的旧参考帧。
func (s *Session) decodeVideoUnits(codec decoder.H264Decoder, packets *decoder.H264Depacketizer, units [][]byte, requestPLI func()) {
	for _, unit := range units {
		frames, err := codec.Decode(unit)
		if err != nil {
			packets.RequireKeyframe()
			requestPLI()
			return
		}
		for _, frame := range frames {
			if s.ctx.Err() != nil {
				return
			}
			s.rxFrames.Add(1)
			s.frameWidth.Store(int64(frame.Width))
			s.frameHeight.Store(int64(frame.Height))
			if s.options.OnNV12Frame != nil {
				s.options.OnNV12Frame(frame)
			}
		}
	}
}

// handleJPEG 先读取图片头限制像素总量，防止恶意 JPEG 以较小压缩数据触发巨量内存。
func (s *Session) handleJPEG(data []byte) {
	if len(data) == 0 || len(data) > 8<<20 || s.ctx.Err() != nil {
		return
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 16384 || config.Height > 16384 || int64(config.Width)*int64(config.Height) > 32*1024*1024 {
		return
	}
	frame, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil || s.ctx.Err() != nil {
		return
	}
	s.rxBytes.Add(uint64(len(data)))
	s.rxFrames.Add(1)
	s.frameWidth.Store(int64(config.Width))
	s.frameHeight.Store(int64(config.Height))
	if s.options.OnFallbackImage != nil {
		s.options.OnFallbackImage(frame)
	}
}
