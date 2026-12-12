package teamAgent

import (
	"strings"

	"auto-bgi/teamAgent/encoder"
	"auto-bgi/teamProto"

	"github.com/pion/webrtc/v4"
)

// h264Capability 以可选接口取得系统实际输出格式，宿主自定义编码器仍能使用原有工厂。
func h264Capability(video encoder.VideoEncoder) webrtc.RTPCodecCapability {
	capability := webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000}
	if provider, ok := video.(interface{ H264FMTP() string }); ok {
		capability.SDPFmtpLine = provider.H264FMTP()
	}
	return capability
}

// prepareVideoProfile 不让旧端的 Baseline 负载承载 High 码流，缺少共同 Profile 时沿用高清 JPEG 通道。
func (s *Session) prepareVideoProfile(description webrtc.SessionDescription) error {
	if s.encoder.Mode() == teamProto.EncodingJPEGFallback {
		return nil
	}
	fmtp := h264Capability(s.encoder).SDPFmtpLine
	if fmtp == "" {
		return nil
	}
	supported, err := remoteSupportsH264(description, fmtp)
	if err != nil || supported {
		return err
	}
	if fallback, ok := s.encoder.(interface{ FallbackJPEG() error }); ok {
		if err := fallback.FallbackJPEG(); err != nil {
			return err
		}
		// 同步帧率与能力，避免旧端等待无法解码的 RTP 而迟迟不启用兜底画面。
		s.observeStream(0, false)
		return s.sendCapabilities()
	}
	return nil
}

// remoteSupportsH264 读取远端实际 SDP，而非 Pion 可按 MIME 模糊匹配的本地能力列表。
func remoteSupportsH264(description webrtc.SessionDescription, actualFMTP string) (bool, error) {
	parsed, err := description.Unmarshal()
	if err != nil {
		return false, err
	}
	for _, media := range parsed.MediaDescriptions {
		if media.MediaName.Media != "video" || media.MediaName.Port.Value == 0 {
			continue
		}
		h264, formats := make(map[string]bool), make(map[string]string)
		for _, attribute := range media.Attributes {
			payload, value, found := strings.Cut(attribute.Value, " ")
			if !found {
				continue
			}
			if attribute.Key == "rtpmap" && strings.EqualFold(strings.TrimSpace(value), "H264/90000") {
				h264[payload] = true
			} else if attribute.Key == "fmtp" {
				formats[payload] = value
			}
		}
		for _, payload := range media.MediaName.Formats {
			if h264[payload] && compatibleH264FMTP(actualFMTP, formats[payload]) {
				return true, nil
			}
		}
	}
	return false, nil
}

// compatibleH264FMTP 与 Pion 一样要求 Profile、约束字节及分包模式一致，Level 允许非对称。
func compatibleH264FMTP(actual, offered string) bool {
	actualProfile, offeredProfile := fmtpParameter(actual, "profile-level-id"), fmtpParameter(offered, "profile-level-id")
	return len(actualProfile) == 6 && len(offeredProfile) == 6 && actualProfile[:4] == offeredProfile[:4] &&
		fmtpParameter(actual, "packetization-mode") == "1" && fmtpParameter(offered, "packetization-mode") == "1"
}

// fmtpParameter 集中处理大小写与可选空白，避免 SDP 参数顺序影响能力匹配。
func fmtpParameter(line, name string) string {
	for _, parameter := range strings.Split(line, ";") {
		key, value, found := strings.Cut(strings.TrimSpace(parameter), "=")
		if found && strings.EqualFold(strings.TrimSpace(key), name) {
			return strings.ToLower(strings.TrimSpace(value))
		}
	}
	return ""
}
