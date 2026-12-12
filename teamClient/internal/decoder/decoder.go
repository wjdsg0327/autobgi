// Package decoder 将 RTP 组帧和原生视频解码与界面解耦，交付的像素始终由 Go 独立持有。
package decoder

import (
	"errors"
	"time"
)

// 公共状态错误便于会话层区别平台限制与正常关闭，避免重复上报断连错误。
var (
	ErrClosed      = errors.New("H.264 解码器已关闭")
	ErrUnsupported = errors.New("当前平台不支持 Media Foundation H.264 解码")
)

// NV12Frame 对应亮度和交错色度平面；每帧独占内存，可安全延后进行 GPU 上传。
// Y 和 UV 的所有权交给接收者，解码器之后不会修改它们。
type NV12Frame struct {
	Width, Height     int
	Y, UV             []byte
	YStride, UVStride int
	CapturedAt        time.Time
}

// H264Decoder 只接收完整 Annex-B 访问单元，允许一次输入产生零张或多张画面。
type H264Decoder interface {
	Decode(annexB []byte) ([]NV12Frame, error)
	Close() error
}
