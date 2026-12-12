//go:build !windows

package decoder

// NewH264Decoder 在非 Windows 平台明确报告不可用，调用者仍可使用 JPEG 兜底。
func NewH264Decoder() (H264Decoder, error) { return nil, ErrUnsupported }
