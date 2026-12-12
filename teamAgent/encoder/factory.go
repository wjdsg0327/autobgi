// Package encoder 将原生视频编码与安全降级放在相同接口后，避免会话依赖系统编解码器。
package encoder

import (
	"errors"
	"log"
	"sync"
	"time"

	"auto-bgi/teamAgent/capture"
	"auto-bgi/teamProto"
)

// Options 同时约束原生码率和兜底帧大小，防止远程桌面占满控制通道。
type Options struct {
	Width, Height, FPS, BitrateKbps int
	JPEGQuality, MaxWidth, MaxFPS   int
	ForceJPEG                       bool
	DisableHardware                 bool
}

// EncodedFrame 的空 Data 表示编码器暂时没有输出，调用方应等待下一帧。
type EncodedFrame struct {
	Data          []byte
	Width, Height int
	KeyFrame      bool
	// 编码器仍有排队画面或尚未接收本次输入时，静态桌面也应继续驱动流水线。
	NeedsInput bool
	Duration   time.Duration
}

// VideoEncoder 不暴露原生对象，确保关闭和回退由编码器自行管理。
type VideoEncoder interface {
	Encode(capture.Frame, bool) (EncodedFrame, error)
	Reconfigure(fps, bitrateKbps int) error
	Mode() teamProto.EncodingMode
	Close() error
}

// adaptiveEncoder 串行化切换与编码，保证遥测读取不会与系统回退产生竞态。
type adaptiveEncoder struct {
	mu         sync.Mutex
	current    VideoEncoder
	options    Options
	closed     bool
	createH264 func(Options) (VideoEncoder, error)
}

// New 优先系统 H.264；缺少媒体功能、显示器变化和驱动故障都可使用 JPEG 继续会话。
func New(options Options) (VideoEncoder, error) {
	options = normalizeOptions(options)
	var current VideoEncoder
	if !options.ForceJPEG && options.Width > 0 && options.Height > 0 && options.Width <= 16384 && options.Height <= 16384 {
		var err error
		current, err = newMFEncoder(options)
		if err != nil {
			log.Printf("[teamAgent/encoder] H.264 初始化失败，回退 jpeg-fallback: %v", err)
		}
	}
	if current == nil {
		current = newJPEGEncoder(options)
	}
	return &adaptiveEncoder{current: current, options: options, createH264: newMFEncoder}, nil
}

// normalizeOptions 提供适合桌面交互的默认值，并给不可信配置设置资源上限。
func normalizeOptions(options Options) Options {
	if options.FPS <= 0 || options.FPS > 60 {
		options.FPS = 60
	}
	if options.BitrateKbps <= 0 || options.BitrateKbps > 50000 {
		options.BitrateKbps = 16000
	}
	if options.JPEGQuality < 20 || options.JPEGQuality > 90 {
		options.JPEGQuality = 75
	}
	if options.MaxWidth <= 0 || options.MaxWidth > 1920 {
		options.MaxWidth = 1920
	}
	if options.MaxFPS <= 0 || options.MaxFPS > 15 {
		options.MaxFPS = 15
	}
	return options
}

// Encode 在原生编码故障时先释放旧 COM 对象，再使用同一张画面完成降级。
func (encoder *adaptiveEncoder) Encode(frame capture.Frame, keyframe bool) (EncodedFrame, error) {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if encoder.closed {
		return EncodedFrame{}, errors.New("视频编码器已关闭")
	}
	if err := validateFrame(frame); err != nil {
		return EncodedFrame{}, err
	}
	for {
		output, err := encoder.current.Encode(frame, keyframe)
		mode := encoder.current.Mode()
		if err == nil || mode == teamProto.EncodingJPEGFallback {
			return output, err
		}
		log.Printf("[teamAgent/encoder] %s 运行故障: %v", mode, err)
		// 先关闭旧实现，再创建下一级，避免硬件与软件 MFT 同时占用原生资源。
		if closeErr := encoder.current.Close(); closeErr != nil {
			log.Printf("[teamAgent/encoder] 释放 %s 失败: %v", mode, closeErr)
		}
		if mode == teamProto.EncodingH264MF {
			// 桌面尺寸可能已改变，软件探测使用本次真实画面与最近成功的帧率码率。
			softwareOptions := encoder.options
			softwareOptions.Width, softwareOptions.Height = frame.Width, frame.Height
			softwareOptions.DisableHardware = true
			createH264 := encoder.createH264
			if createH264 == nil {
				createH264 = newMFEncoder
			}
			software, softwareErr := createH264(softwareOptions)
			if softwareErr == nil {
				encoder.current, encoder.options = software, softwareOptions
				log.Printf("[teamAgent/encoder] h264-mf 已回退 h264-sw")
				keyframe = true
				continue
			}
			log.Printf("[teamAgent/encoder] h264-sw 初始化失败: %v", softwareErr)
		}
		// 软件初始化或编码也失败后才使用 JPEG，同一画面重新申请关键帧。
		encoder.current = newJPEGEncoder(encoder.options)
		log.Printf("[teamAgent/encoder] %s 已回退 jpeg-fallback", mode)
		keyframe = true
	}
}

// H264FMTP 转发实际输出档次，避免把 High 码流误标为默认 Baseline 载荷。
func (encoder *adaptiveEncoder) H264FMTP() string {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if provider, ok := encoder.current.(interface{ H264FMTP() string }); ok && !encoder.closed {
		return provider.H264FMTP()
	}
	return ""
}

// FallbackJPEG 在 SDP 没有共同 H.264 档次时保留原会话与高清数据通道。
func (encoder *adaptiveEncoder) FallbackJPEG() error {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if encoder.closed {
		return errors.New("视频编码器已关闭")
	}
	return encoder.fallbackJPEG()
}

// fallbackJPEG 仅在持有门禁时替换实现，防止重配置和编码仍访问已释放的 COM 对象。
func (encoder *adaptiveEncoder) fallbackJPEG() error {
	if encoder.current.Mode() == teamProto.EncodingJPEGFallback {
		return nil
	}
	err := encoder.current.Close()
	log.Printf("[teamAgent/encoder] %s 已切换 jpeg-fallback", encoder.current.Mode())
	encoder.current = newJPEGEncoder(encoder.options)
	return err
}

// Mode 每次读取当前实现，确保 capabilities 和 telemetry 准确反映运行期降级。
func (encoder *adaptiveEncoder) Mode() teamProto.EncodingMode {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	return encoder.current.Mode()
}

// SetBitrate 在会话根据网络情况调整码率时串行调用原生 ICodecAPI。
func (encoder *adaptiveEncoder) SetBitrate(kbps int) error {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if encoder.closed {
		return errors.New("视频编码器已关闭")
	}
	return encoder.reconfigure(encoder.options.FPS, kbps)
}

// Reconfigure 与 Encode 共用锁，使调档与原生回退看到同一份配置。
func (encoder *adaptiveEncoder) Reconfigure(fps, bitrateKbps int) error {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if encoder.closed {
		return errors.New("视频编码器已关闭")
	}
	return encoder.reconfigure(fps, bitrateKbps)
}

// reconfigure 仅在底层成功后保存目标，避免驱动拒绝参数后遥测误报。
func (encoder *adaptiveEncoder) reconfigure(fps, bitrateKbps int) error {
	if err := validateStreamConfig(fps, bitrateKbps); err != nil {
		return err
	}
	if err := encoder.current.Reconfigure(fps, bitrateKbps); err != nil {
		return err
	}
	encoder.options.FPS, encoder.options.BitrateKbps = fps, bitrateKbps
	return nil
}

// validateStreamConfig 与初始化分开校验，运行期不把非法值静默改成默认档位。
func validateStreamConfig(fps, bitrateKbps int) error {
	if fps < 1 || fps > 60 || bitrateKbps < 1 || bitrateKbps > 50000 {
		return errors.New("视频帧率应位于 1 至 60 FPS，码率应位于 1 至 50000 Kbps")
	}
	return nil
}

// Close 幂等释放当前实现，允许会话取消与连接断开同时触发清理。
func (encoder *adaptiveEncoder) Close() error {
	encoder.mu.Lock()
	defer encoder.mu.Unlock()
	if encoder.closed {
		return nil
	}
	encoder.closed = true
	return encoder.current.Close()
}

// validateFrame 在任何像素计算前验证步长与长度，拒绝空图和整数溢出尺寸。
func validateFrame(frame capture.Frame) error {
	if frame.Width <= 0 || frame.Height <= 0 || frame.Width > 16384 || frame.Height > 16384 {
		return errors.New("编码画面尺寸无效")
	}
	if frame.Stride < frame.Width*4 || frame.Stride > 1<<24 || int64(frame.Stride)*int64(frame.Height) > int64(len(frame.BGRA)) {
		return errors.New("编码画面 BGRA 缓冲区或步长无效")
	}
	return nil
}
