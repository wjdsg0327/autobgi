package encoder

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"math"
	"sync"
	"time"

	"auto-bgi/teamAgent/capture"
	"auto-bgi/teamProto"
)

// jpegEncoder 同时限制频率和单帧字节数，给键鼠及心跳保留发送空间。
type jpegEncoder struct {
	mu                         sync.Mutex
	options                    Options
	lastSent, lastProbe        time.Time
	cachedWidth, cachedQuality int
	lastSize                   int
	closed                     bool
}

// newJPEGEncoder 无系统依赖，因此在没有 Media Foundation 的 Windows 上仍可启动。
func newJPEGEncoder(options Options) VideoEncoder {
	return &jpegEncoder{options: normalizeOptions(options)}
}

// Encode 记忆最近可发送的尺寸和质量，噪声超限时按实际字节比例缩小，避免每帧重复试压。
func (encoder *jpegEncoder) Encode(frame capture.Frame, forceKeyframe bool) (EncodedFrame, error) {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if encoder.closed {
		return EncodedFrame{}, errors.New("JPEG 编码器已关闭")
	}
	if err := validateFrame(frame); err != nil {
		return EncodedFrame{}, err
	}
	now := time.Now()
	interval := time.Second / time.Duration(min(encoder.options.FPS, encoder.options.MaxFPS))
	if !forceKeyframe && !encoder.lastSent.IsZero() && now.Sub(encoder.lastSent) < interval {
		return EncodedFrame{}, nil
	}
	maxWidth := min(frame.Width, encoder.options.MaxWidth)
	width, quality := maxWidth, encoder.options.JPEGQuality
	if encoder.cachedWidth > 0 {
		width, quality = min(maxWidth, encoder.cachedWidth), encoder.cachedQuality
	}
	// 至少五秒且有充分传输余量才小步恢复画质，探测超限则恢复上一成功档位。
	probing := encoder.cachedWidth > 0 && now.Sub(encoder.lastProbe) >= 5*time.Second && encoder.lastSize < 192<<10
	if probing {
		encoder.lastProbe = now
		if width < maxWidth {
			width = min(maxWidth, width+max(1, width/8))
		} else {
			quality = min(encoder.options.JPEGQuality, quality+5)
		}
	}
	for attempt := 0; attempt < 4; attempt++ {
		picture := scaledRGBA(frame, width)
		var output bytes.Buffer
		if err := jpeg.Encode(&output, picture, &jpeg.Options{Quality: quality}); err != nil {
			return EncodedFrame{}, err
		}
		if output.Len() <= 256<<10 {
			encoder.lastSent = now
			encoder.cachedWidth, encoder.cachedQuality, encoder.lastSize = width, quality, output.Len()
			if encoder.lastProbe.IsZero() {
				encoder.lastProbe = now
			}
			return EncodedFrame{Data: output.Bytes(), Width: picture.Bounds().Dx(), Height: picture.Bounds().Dy(), KeyFrame: true, Duration: interval}, nil
		}
		if probing {
			width, quality = min(maxWidth, encoder.cachedWidth), encoder.cachedQuality
			probing = false
			continue
		}
		// JPEG 大小近似随像素数变化，保留十五个百分点余量并一次降至不超过 1280 宽。
		nextWidth := max(1, int(float64(width)*math.Sqrt(float64(256<<10)*0.85/float64(output.Len()))))
		if nextWidth < width {
			width = min(1280, nextWidth)
		} else {
			quality = max(5, quality-15)
		}
	}
	return EncodedFrame{}, errors.New("JPEG 帧自适应后仍超过通道大小限制")
}

// scaledRGBA 直接把 BGRA 交换为 RGBA，避免为全尺寸原图再分配一份中间缓冲。
func scaledRGBA(frame capture.Frame, width int) *image.RGBA {
	height := max(1, frame.Height*width/frame.Width)
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		sourceRow := (y * frame.Height / height) * frame.Stride
		for x := 0; x < width; x++ {
			source := sourceRow + (x*frame.Width/width)*4
			target := y*picture.Stride + x*4
			picture.Pix[target], picture.Pix[target+1], picture.Pix[target+2], picture.Pix[target+3] = frame.BGRA[source+2], frame.BGRA[source+1], frame.BGRA[source], 255
		}
	}
	return picture
}

// Mode 明确标记协议已约定的兜底枚举，避免客户端误当 H.264 解析。
func (encoder *jpegEncoder) Mode() teamProto.EncodingMode { return teamProto.EncodingJPEGFallback }

// Reconfigure 保留自适应档位与通道安全上限，只让目标帧率影响发送节奏。
func (encoder *jpegEncoder) Reconfigure(fps, bitrateKbps int) error {
	if err := validateStreamConfig(fps, bitrateKbps); err != nil {
		return err
	}
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if encoder.closed {
		return errors.New("JPEG 编码器已关闭")
	}
	encoder.options.FPS, encoder.options.BitrateKbps = fps, bitrateKbps
	return nil
}

// Close 串行清理状态，使并发取消不会影响正在读取的画面。
func (encoder *jpegEncoder) Close() error {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	encoder.closed = true
	return nil
}
