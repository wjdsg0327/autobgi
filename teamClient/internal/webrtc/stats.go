package webrtc

import (
	"time"

	"auto-bgi/teamProto"

	pion "github.com/pion/webrtc/v4"
)

// Stats 的速率来自实际收包和解出画面，目标编码参数仅作为独立字段呈现。
type Stats struct {
	CandidateType       string                 `json:"candidateType"`
	LocalCandidateType  string                 `json:"localCandidateType"`
	RemoteCandidateType string                 `json:"remoteCandidateType"`
	Protocol            string                 `json:"protocol"`
	FPS                 float64                `json:"fps"`
	BitrateKbps         float64                `json:"bitrateKbps"`
	RTTMilliseconds     float64                `json:"rttMilliseconds"`
	ScreenWidth         int                    `json:"screenWidth"`
	ScreenHeight        int                    `json:"screenHeight"`
	EncodingMode        teamProto.EncodingMode `json:"encodingMode"`
	TargetFPS           int                    `json:"targetFPS"`
	TargetBitrateKbps   int                    `json:"targetBitrateKbps"`
	BytesReceived       uint64                 `json:"bytesReceived"`
	FramesDecoded       uint64                 `json:"framesDecoded"`
}

// statsLoop 按真实时间差计算每秒速率，暂停或解码失败不会复用远端目标帧率。
func (s *Session) statsLoop() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	previous, bytes, frames := time.Now(), s.rxBytes.Load(), s.rxFrames.Load()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			currentBytes, currentFrames := s.rxBytes.Load(), s.rxFrames.Load()
			seconds := now.Sub(previous).Seconds()
			stats := s.snapshotStats()
			if seconds > 0 {
				stats.FPS = float64(currentFrames-frames) / seconds
				stats.BitrateKbps = float64(currentBytes-bytes) * 8 / seconds / 1000
			}
			stats.BytesReceived, stats.FramesDecoded = currentBytes, currentFrames
			previous, bytes, frames = now, currentBytes, currentFrames
			if s.options.OnStats != nil {
				s.options.OnStats(stats)
			}
		}
	}
}

// snapshotStats 查询 Pion 当前实际选中的候选对，避免把未选中的 relay 误报为中继。
func (s *Session) snapshotStats() Stats {
	s.telemetryMu.Lock()
	telemetry := s.telemetry
	s.telemetryMu.Unlock()
	stats := Stats{ScreenWidth: int(s.frameWidth.Load()), ScreenHeight: int(s.frameHeight.Load()), EncodingMode: telemetry.EncodingMode,
		TargetFPS: telemetry.TargetFPS, TargetBitrateKbps: telemetry.TargetBitrateKbps, RTTMilliseconds: float64(s.rttNanos.Load()) / float64(time.Millisecond)}
	if sctp := s.pc.SCTP(); sctp != nil && sctp.Transport() != nil && sctp.Transport().ICETransport() != nil {
		transport := sctp.Transport().ICETransport()
		if pair, err := transport.GetSelectedCandidatePair(); err == nil && pair != nil {
			stats.CandidateType = selectedRoute(pair.Local.Typ, pair.Remote.Typ)
			stats.LocalCandidateType, stats.RemoteCandidateType = pair.Local.Typ.String(), pair.Remote.Typ.String()
			stats.Protocol = pair.Local.Protocol.String()
		}
		if pair, ok := transport.GetSelectedCandidatePairStats(); ok && pair.CurrentRoundTripTime > 0 {
			stats.RTTMilliseconds = pair.CurrentRoundTripTime * 1000
		}
	}
	return stats
}

// selectedRoute 任一端使用 relay 即视为中继，prflx 与 srflx 统一展示为公网映射。
func selectedRoute(local, remote pion.ICECandidateType) string {
	if local == pion.ICECandidateTypeRelay || remote == pion.ICECandidateTypeRelay {
		return "relay"
	}
	if local == pion.ICECandidateTypeSrflx || remote == pion.ICECandidateTypeSrflx || local == pion.ICECandidateTypePrflx || remote == pion.ICECandidateTypePrflx {
		return "srflx"
	}
	if local == pion.ICECandidateTypeHost && remote == pion.ICECandidateTypeHost {
		return "host"
	}
	return ""
}
