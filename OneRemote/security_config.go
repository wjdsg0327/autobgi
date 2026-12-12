package OneRemote

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"auto-bgi/config"
)

const (
	embeddedRDPHost              = "127.0.0.2"
	embeddedRDPPort              = 3389
	embeddedMaxActiveSessions    = 8
	embeddedMaxDesktopMemoryMB   = 512
	embeddedMaxReconnectAttempts = 3
	maxDesktopWidth              = 3840
	maxDesktopHeight             = 2160
)

var ErrRDPResourceLimit = errors.New("RDP 资源上限")

type RDPResourceStatus struct {
	ActiveSessions       int    `json:"activeSessions"`
	MaxActiveSessions    int    `json:"maxActiveSessions"`
	ReservedBytes        uint64 `json:"reservedBytes"`
	MaxReservedBytes     uint64 `json:"maxReservedBytes"`
	MaxDesktopWidth      int    `json:"maxDesktopWidth"`
	MaxDesktopHeight     int    `json:"maxDesktopHeight"`
	MaxReconnectAttempts int    `json:"maxReconnectAttempts"`
}

func ValidateOneRemoteConfig(input config.OneRemote) (config.OneRemote, error) {
	input.Mode = strings.ToLower(strings.TrimSpace(input.Mode))
	if input.Mode == "" {
		if strings.TrimSpace(input.LogFilePath) != "" {
			input.Mode = "external"
		} else {
			input.Mode = "embedded"
		}
	}
	if input.Mode != "embedded" && input.Mode != "external" {
		return input, fmt.Errorf("RDP 模式无效: %q", input.Mode)
	}
	input.LocalPort = embeddedRDPPort
	input.AllowedRemoteAddresses = []string{}
	input.MaxActiveSessions = embeddedMaxActiveSessions
	input.MaxDesktopMemoryMB = embeddedMaxDesktopMemoryMB
	input.MaxReconnectAttempts = embeddedMaxReconnectAttempts
	return input, nil
}

func ValidateAndApplyOneRemoteConfig(input config.OneRemote) (config.OneRemote, error) {
	return ValidateOneRemoteConfig(input)
}

func configuredMaxActiveSessions() int {
	return embeddedMaxActiveSessions
}

func configuredMaxDesktopBytes() uint64 {
	return uint64(embeddedMaxDesktopMemoryMB) * 1024 * 1024
}

func configuredMaxReconnectAttempts() int {
	return embeddedMaxReconnectAttempts
}

func desktopReservationBytes(width, height int) (uint64, error) {
	if width <= 0 || height <= 0 {
		return 0, fmt.Errorf("%w: 分辨率必须为正整数", ErrRDPResourceLimit)
	}
	w := uint64(width)
	h := uint64(height)
	if w > math.MaxUint64/h {
		return 0, fmt.Errorf("%w: 分辨率计算溢出", ErrRDPResourceLimit)
	}
	pixels := w * h
	if pixels > math.MaxUint64/8 {
		return 0, fmt.Errorf("%w: 桌面内存计算溢出", ErrRDPResourceLimit)
	}
	reservation := pixels * 8
	if width < 320 || height < 200 || width > maxDesktopWidth || height > maxDesktopHeight {
		return 0, fmt.Errorf("%w: 分辨率必须在 320x200 到 %dx%d 之间", ErrRDPResourceLimit, maxDesktopWidth, maxDesktopHeight)
	}
	return reservation, nil
}
