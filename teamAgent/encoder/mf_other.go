//go:build !windows

package encoder

import "errors"

// newMFEncoder 在非 Windows 验证环境显式选择标准库兜底。
func newMFEncoder(Options) (VideoEncoder, error) {
	return nil, errors.New("Media Foundation 仅支持 Windows")
}
