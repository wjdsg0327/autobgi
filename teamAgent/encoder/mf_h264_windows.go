//go:build windows

package encoder

import (
	"errors"
	"fmt"
	"log"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"auto-bgi/teamAgent/capture"
	"auto-bgi/teamProto"

	"golang.org/x/sys/windows"
)

const (
	mfNeedInput    = uint32(0xc00d6d72)
	mfStreamChange = uint32(0xc00d6d61)
	mfNoEvents     = uint32(0xc00d3e80)
	// SDK 中 Flush 的值为 0；0x10000000 实际是 BeginStreaming，不能用它清空预热帧。
	mfMessageFlush          = uintptr(0)
	mfMessageBeginStreaming = uintptr(0x10000000)
	mfMessageStartStream    = uintptr(0x10000003)
)

// mfEncoder 将所有 COM 操作固定到一个 MTA 线程，避免调用协程迁移导致线程模型失配。
type mfEncoder struct {
	requests chan mfRequest
	stop     chan struct{}
	done     chan struct{}
	once     sync.Once
	mode     teamProto.EncodingMode
	fmtp     string
}

// mfRequest 通过带缓冲的回复通道返回结果，关闭方不必等待请求方继续读取。
type mfRequest struct {
	frame   capture.Frame
	force   bool
	fps     int
	bitrate int
	reply   chan mfResult
}

// mfResult 不透传原生指针，避免 COM 资源逃逸固定线程。
type mfResult struct {
	frame EncodedFrame
	err   error
}

// mfState 由专属线程独占，因此原生对象无需与外部协程共享锁或引用。
type mfState struct {
	options                              Options
	width, height                        int
	activation, transform, codec, events *comObject
	inputID, outputID                    uint32
	async                                bool
	needInput, haveOutput                int
	sampleTime                           int64
	silentFrames                         int
	headers                              []byte
	profile                              uint32
	forceKeyUnsupported                  bool
	software                             bool
	rateMode                             uint32
	rateModeKnown                        bool
	// 等待输入许可时先取出的码流按顺序保留，不能丢弃被后续 P 帧引用的画面。
	pendingOutput    [][]byte
	pendingBytes     int
	awaitingKeyframe bool
}

// newMFEncoder 确保全部初始化调用成功后才发布编码器，失败自动由工厂选择 JPEG。
func newMFEncoder(options Options) (VideoEncoder, error) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return nil, errors.New("当前原生编码 ABI 仅支持 64 位 Windows")
	}
	for _, proc := range []*windows.LazyProc{procMFStartup, procMFShutdown, procMFTEnumEx, procMFCreateMediaType, procMFCreateSample, procMFCreateBuffer} {
		if err := proc.Find(); err != nil {
			return nil, fmt.Errorf("系统缺少 Media Foundation: %w", err)
		}
	}
	encoder := &mfEncoder{requests: make(chan mfRequest), stop: make(chan struct{}), done: make(chan struct{})}
	ready := make(chan error, 1)
	go encoder.run(options, ready)
	if err := <-ready; err != nil {
		<-encoder.done
		return nil, err
	}
	return encoder, nil
}

// run 平衡同线程的 COM/MF 初始化和反初始化，直到最后一个编码请求完成才释放对象。
func (encoder *mfEncoder) run(options Options, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(encoder.done)
	endPeriod, err := beginHighResolutionPeriod()
	if err != nil {
		ready <- err
		return
	}
	defer endPeriod()
	result, _, _ := procCoInitializeEx.Call(0, 0)
	if err := hresult("CoInitializeEx", uint32(result)); err != nil {
		ready <- err
		return
	}
	defer procCoUninitialize.Call()
	result, _, _ = procMFStartup.Call(0x00020070, 0)
	if err := hresult("MFStartup", uint32(result)); err != nil {
		ready <- err
		return
	}
	defer procMFShutdown.Call()
	state := &mfState{options: options, width: (options.Width + 1) &^ 1, height: (options.Height + 1) &^ 1}
	defer state.close()
	mode, err := state.initialize()
	if err != nil {
		ready <- err
		return
	}
	encoder.mode = mode
	// 在专属线程读出原生协商值并随 ready 发布，之后信令读取无需触碰 COM。
	encoder.fmtp = state.h264FMTP()
	ready <- nil
	for {
		select {
		case <-encoder.stop:
			return
		case request := <-encoder.requests:
			if request.fps != 0 || request.bitrate != 0 {
				fps := request.fps
				if fps == 0 {
					fps = state.options.FPS
				}
				err := state.reconfigure(fps, request.bitrate)
				request.reply <- mfResult{err: err}
				continue
			}
			frame, err := state.encode(request.frame, request.force, encoder.stop)
			request.reply <- mfResult{frame: frame, err: err}
		}
	}
}

// initialize 优先枚举硬件 MFT，再尝试系统软件 MFT，失败对象立即归还引用。
func (state *mfState) initialize() (teamProto.EncodingMode, error) {
	var failures []error
	for _, group := range []struct {
		flags uint32
		mode  teamProto.EncodingMode
	}{{4 | 0x40, teamProto.EncodingH264MF}, {1 | 0x40, teamProto.EncodingH264Software}} {
		if state.options.DisableHardware && group.mode == teamProto.EncodingH264MF {
			log.Printf("[teamAgent/encoder] 已禁用硬件 MFT，直接选择系统软件编码器")
			continue
		}
		activations, err := enumerateEncoders(group.flags)
		if err != nil {
			log.Printf("[teamAgent/encoder] 枚举 %s 失败: %v", group.mode, err)
			failures = append(failures, err)
			continue
		}
		if len(activations) == 0 {
			log.Printf("[teamAgent/encoder] 未发现 %s MFT，继续选择下一后端", group.mode)
		}
		for index, activation := range activations {
			if state.transform != nil {
				// 已选定一个实现，枚举返回的其他激活对象仍需释放。
				release(&activation)
				continue
			}
			state.activation = activation
			state.software = group.mode == teamProto.EncodingH264Software
			err := state.activate()
			if err == nil {
				err = state.probe()
			}
			if err != nil {
				failure := fmt.Errorf("%s MFT #%d: %w", group.mode, index+1, err)
				failures = append(failures, failure)
				log.Printf("[teamAgent/encoder] 启动探测失败，继续选择编码器: %v", failure)
				state.close()
				continue
			}
		}
		if state.transform != nil {
			log.Printf("[teamAgent/encoder] 已选中 %s，%dx%d，实编码探测及 Flush 完成", group.mode, state.width, state.height)
			return group.mode, nil
		}
	}
	return "", fmt.Errorf("没有可用的 H.264 MFT: %w", errors.Join(failures...))
}

// enumerateEncoders 将系统分配的指针数组复制为 Go 切片，随后释放 CoTaskMem 数组。
func enumerateEncoders(flags uint32) ([]*comObject, error) {
	input := struct{ Major, Subtype windows.GUID }{mediaVideo, formatNV12}
	output := struct{ Major, Subtype windows.GUID }{mediaVideo, formatH264}
	var list **comObject
	var count uint32
	result, _, _ := procMFTEnumEx.Call(uintptr(unsafe.Pointer(&categoryEncoder)), uintptr(flags), uintptr(unsafe.Pointer(&input)), uintptr(unsafe.Pointer(&output)), uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&count)))
	if err := hresult("MFTEnumEx", uint32(result)); err != nil {
		return nil, err
	}
	if list == nil {
		return nil, nil
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(list)))
	if count > 1024 {
		// 数量超限仍需逐一归还系统返回的激活引用，释放数组并不释放其中的 COM 对象。
		for _, activation := range unsafe.Slice(list, int(count)) {
			release(&activation)
		}
		return nil, errors.New("系统返回异常数量的媒体编码器")
	}
	return append([]*comObject(nil), unsafe.Slice(list, int(count))...), nil
}

// activate 先解锁异步硬件，再设置输出和输入类型，符合 H.264 MFT 的协商顺序。
func (state *mfState) activate() error {
	if err := hresult("IMFActivate.ActivateObject", comCall(state.activation, 33, uintptr(unsafe.Pointer(&iidTransform)), uintptr(unsafe.Pointer(&state.transform)))); err != nil {
		return err
	}
	var attributes *comObject
	if comCall(state.transform, 8, uintptr(unsafe.Pointer(&attributes))) == 0 && attributes != nil {
		var asynchronous uint32
		comCall(attributes, 7, uintptr(unsafe.Pointer(&mfAsync)), uintptr(unsafe.Pointer(&asynchronous)))
		state.async = asynchronous != 0
		if state.async {
			if err := attributeU32(attributes, &mfAsyncUnlock, 1); err != nil {
				release(&attributes)
				return err
			}
		}
		_ = attributeU32(attributes, &mfLowLatency, 1)
		release(&attributes)
	}
	state.codec, _ = query(state.transform, &iidCodecAPI)
	// 驱动可能不支持某些可选参数；媒体类型仍明确配置码率和低延迟帧结构。
	_ = setCodecValue(state.codec, &mfLowLatency, 1, true)
	_ = setCodecValue(state.codec, &codecBFrames, 0, false)
	state.configureRateMode()
	if state.rateModeKnown && state.rateMode == 3 {
		_ = setCodecValue(state.codec, &codecQuality, 85, false)
	}
	_ = setCodecValue(state.codec, &codecGOPSize, uint32(state.options.FPS*2), false)
	if err := state.configureBitrate(state.options.BitrateKbps); err != nil {
		log.Printf("[teamAgent/encoder] 初始化 ICodecAPI 码率失败，继续使用媒体类型码率: %v", err)
	}
	if state.software {
		workers := uint32(min(8, max(2, runtime.NumCPU()/2)))
		if err := setCodecValue(state.codec, &codecWorkers, workers, false); err != nil {
			log.Printf("[teamAgent/encoder] 软件编码器不接受工作线程数 %d，保留系统默认: %v", workers, err)
		} else {
			log.Printf("[teamAgent/encoder] 软件编码工作线程数=%d", workers)
		}
	}
	// E_NOTIMPL 表示使用缺省的零号流，其他返回值必须明确处理。
	code := comCall(state.transform, 5, 1, uintptr(unsafe.Pointer(&state.inputID)), 1, uintptr(unsafe.Pointer(&state.outputID)))
	if code != 0 && code != 0x80004001 {
		return hresult("IMFTransform.GetStreamIDs", code)
	}
	if err := state.setMediaType(false); err != nil {
		return err
	}
	if err := state.setMediaType(true); err != nil {
		return err
	}
	if state.async {
		var err error
		state.events, err = query(state.transform, &iidEvents)
		if err != nil {
			return err
		}
	}
	for _, message := range []uintptr{mfMessageBeginStreaming, mfMessageStartStream} {
		if err := hresult("IMFTransform.ProcessMessage", comCall(state.transform, 23, message, 0)); err != nil {
			return err
		}
	}
	mode, modeErr := getCodecValue(state.codec, &codecRateMode)
	mean, meanErr := getCodecValue(state.codec, &codecBitrate)
	peak, peakErr := getCodecValue(state.codec, &codecMaxBitrate)
	log.Printf("[teamAgent/encoder] 实际码控 mode=%d(%v), mean=%d(%v), max=%d(%v)", mode, modeErr, mean, meanErr, peak, peakErr)
	return nil
}

// configureRateMode 按 SDK 枚举优先限制峰值；每次回退记录驱动返回的真实失败原因。
func (state *mfState) configureRateMode() {
	for _, mode := range []uint32{1, 0, 2, 3} {
		if err := setCodecValue(state.codec, &codecRateMode, mode, false); err != nil {
			log.Printf("[teamAgent/encoder] 码控模式 %s 不可用，尝试下一模式: %v", rateModeName(mode), err)
			continue
		}
		state.rateMode, state.rateModeKnown = mode, true
		log.Printf("[teamAgent/encoder] 码控模式=%s (%d)", rateModeName(mode), mode)
		return
	}
	log.Printf("[teamAgent/encoder] 驱动不支持指定码控模式，使用媒体类型码率和驱动默认模式")
}

// rateModeName 与 Windows SDK eAVEncCommonRateControlMode 的值保持一致。
func rateModeName(mode uint32) string {
	return map[uint32]string{0: "CBR", 1: "PeakConstrainedVBR", 2: "UnconstrainedVBR", 3: "Quality"}[mode]
}

// peakBitrate 为平均目标预留四分之一峰值，且不超过协议允许的五十兆位上限。
func peakBitrate(kbps int) uint32 {
	return uint32(min(50000, kbps+kbps/4) * 1000)
}

// configureBitrate 先放宽峰值再提升均值，避免旧峰值让驱动拒绝用户新档位。
func (state *mfState) configureBitrate(kbps int) error {
	if kbps >= state.options.BitrateKbps {
		state.configurePeakBitrate(kbps)
	}
	if err := setCodecValue(state.codec, &codecBitrate, uint32(kbps*1000), false); err != nil {
		return err
	}
	if kbps < state.options.BitrateKbps {
		state.configurePeakBitrate(kbps)
	}
	return nil
}

// configurePeakBitrate 属于可选驱动能力，不支持时仍保留媒体类型和平均码率约束。
func (state *mfState) configurePeakBitrate(kbps int) {
	if err := setCodecValue(state.codec, &codecMaxBitrate, peakBitrate(kbps), false); err != nil {
		log.Printf("[teamAgent/encoder] 最大码率 %d Kbps 不可用: %v", peakBitrate(kbps)/1000, err)
	}
}

// probe 最多投喂四张独立 NV12 黑帧，确认驱动确实输出 H.264 与完整参数集后才对外发布。
func (state *mfState) probe() error {
	pixels := make([]byte, state.width*state.height*3/2)
	for index := range pixels {
		pixels[index] = 16
		if index >= state.width*state.height {
			pixels[index] = 128
		}
	}
	for index := 0; index < 4; index++ {
		frame, err := state.encodeNV12(pixels, index == 0, nil)
		if err != nil {
			return fmt.Errorf("预热第 %d 帧: %w", index+1, err)
		}
		if len(frame.Data) != 0 {
			sps, pps := parameterSetsByType(state.headers)
			if len(sps) == 0 || len(pps) == 0 {
				return errors.New("预热码流缺少真实 SPS/PPS")
			}
			return state.restartStream()
		}
	}
	return errors.New("预热四帧后仍没有 H.264 输出")
}

// restartStream 丢弃测试样本和旧事件，保留真实参数集，并要求真实桌面的首个输出为 IDR。
func (state *mfState) restartStream() error {
	if err := hresult("IMFTransform.Flush", comCall(state.transform, 23, mfMessageFlush, 0)); err != nil {
		return err
	}
	if state.async {
		if err := state.pollEvents(); err != nil {
			return err
		}
	}
	state.sampleTime, state.silentFrames = 0, 0
	state.needInput, state.haveOutput = 0, 0
	state.pendingOutput = nil
	state.pendingBytes = 0
	state.awaitingKeyframe = true
	return hresult("IMFTransform.StartOfStream", comCall(state.transform, 23, mfMessageStartStream, 0))
}

// setMediaType 将偶数尺寸、逐行帧和帧率一起协商，避免色度平面与媒体类型错位。
func (state *mfState) setMediaType(input bool) error {
	var mediaType *comObject
	result, _, _ := procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mediaType)))
	if err := hresult("MFCreateMediaType", uint32(result)); err != nil {
		return err
	}
	defer release(&mediaType)
	subtype := &formatH264
	if input {
		subtype = &formatNV12
	}
	checks := []func() error{
		func() error { return attributeGUID(mediaType, &mtMajorType, &mediaVideo) },
		func() error { return attributeGUID(mediaType, &mtSubtype, subtype) },
		func() error { return attributeU64(mediaType, &mtFrameSize, uint32(state.width), uint32(state.height)) },
		func() error { return attributeU64(mediaType, &mtFrameRate, uint32(state.options.FPS), 1) },
		func() error { return attributeU64(mediaType, &mtAspectRatio, 1, 1) },
		func() error { return attributeU32(mediaType, &mtInterlace, 2) },
	}
	if input {
		checks = append(checks,
			func() error { return attributeU32(mediaType, &mtStride, uint32(state.width)) },
			func() error { return attributeU32(mediaType, &mtFixedSamples, 1) },
			func() error { return attributeU32(mediaType, &mtSampleSize, uint32(state.width*state.height*3/2)) },
		)
	} else {
		checks = append(checks,
			func() error { return attributeU32(mediaType, &mtBitrate, uint32(state.options.BitrateKbps*1000)) },
		)
	}
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	method, stream := 16, state.outputID
	if input {
		method, stream = 15, state.inputID
	}
	setType := func() error {
		return hresult("IMFTransform.SetMediaType", comCall(state.transform, method, uintptr(stream), uintptr(unsafe.Pointer(mediaType)), 0))
	}
	if input {
		return setType()
	}
	// Profile 属性写入成功不代表驱动接受，必须将实际 SetOutputType 也纳入回退。
	return firstSupportedValue([]uint32{100, 77, 66}, func(profile uint32) error {
		if err := attributeU32(mediaType, &mtProfile, profile); err != nil {
			return err
		}
		if err := setType(); err != nil {
			return err
		}
		state.profile = profile
		return nil
	})
}

// h264FMTP 优先使用驱动真实 SPS 的三个字节，确保声明的档次和级别与码流一致。
func (state *mfState) h264FMTP() string {
	state.readHeaders()
	sps, _ := parameterSetsByType(state.headers)
	if len(sps) >= 8 {
		return fmt.Sprintf("level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=%02x%02x%02x", sps[5], sps[6], sps[7])
	}
	profile, level := state.profile, uint32(0)
	var mediaType *comObject
	if comCall(state.transform, 18, uintptr(state.outputID), uintptr(unsafe.Pointer(&mediaType))) == 0 && mediaType != nil {
		defer release(&mediaType)
		comCall(mediaType, 7, uintptr(unsafe.Pointer(&mtProfile)), uintptr(unsafe.Pointer(&profile)))
		comCall(mediaType, 7, uintptr(unsafe.Pointer(&mtLevel)), uintptr(unsafe.Pointer(&level)))
	}
	if level == 0 {
		// 有的驱动首帧前不提供 SPS/Level，按实际尺寸、宏块吞吐和码率推导保守级别。
		level = h264Level(state.width, state.height, state.options.FPS, state.options.BitrateKbps, profile)
	}
	return fmt.Sprintf("level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=%02x00%02x", profile, level)
}

// h264Level 按 Annex A 的帧宏块数、宏块速率、边长与码率共同约束，避免 1080p60 虚报 Level 3.1。
func h264Level(width, height, fps, bitrateKbps int, profile uint32) uint32 {
	columns, rows := int64((width+15)/16), int64((height+15)/16)
	blocks := columns * rows
	for _, limit := range []struct {
		level                        uint32
		frameBlocks, blocksPerSecond int64
		bitrate                      int64
	}{
		{10, 99, 1485, 64}, {11, 396, 3000, 192}, {12, 396, 6000, 384}, {13, 396, 11880, 768},
		{20, 396, 11880, 2000}, {21, 792, 19800, 4000}, {22, 1620, 20250, 4000},
		{30, 1620, 40500, 10000}, {31, 3600, 108000, 14000}, {32, 5120, 216000, 20000},
		{40, 8192, 245760, 20000}, {41, 8192, 245760, 50000}, {42, 8704, 522240, 50000},
		{50, 22080, 589824, 135000}, {51, 36864, 983040, 240000}, {52, 36864, 2073600, 240000},
		{60, 139264, 4177920, 240000}, {61, 139264, 8355840, 480000}, {62, 139264, 16711680, 800000},
	} {
		bitrateLimit := limit.bitrate
		if profile == 100 {
			bitrateLimit = bitrateLimit * 5 / 4
		}
		if blocks <= limit.frameBlocks && blocks*int64(fps) <= limit.blocksPerSecond && columns*columns <= limit.frameBlocks*8 && rows*rows <= limit.frameBlocks*8 && int64(bitrateKbps) <= bitrateLimit {
			return limit.level
		}
	}
	return 62
}

// firstSupportedValue 集中处理有序协商，保留全部失败原因以便诊断系统驱动。
func firstSupportedValue(values []uint32, configure func(uint32) error) error {
	var failures []error
	for _, value := range values {
		if err := configure(value); err != nil {
			failures = append(failures, err)
			continue
		}
		return nil
	}
	return errors.Join(failures...)
}

// reconfigure 软件 MFT 会接受却忽略运行期码率写入，必须连同媒体帧率重新协商。
func (state *mfState) reconfigure(fps, bitrateKbps int) error {
	if err := validateStreamConfig(fps, bitrateKbps); err != nil {
		return err
	}
	if state.software && (fps != state.options.FPS || bitrateKbps != state.options.BitrateKbps) {
		return state.rebuildSoftware(fps, bitrateKbps)
	}
	if bitrateKbps != state.options.BitrateKbps {
		if err := state.configureBitrate(bitrateKbps); err != nil {
			return err
		}
		log.Printf("[teamAgent/encoder] 重配置码率 %d -> %d Kbps，峰值=%d Kbps，模式=%s", state.options.BitrateKbps, bitrateKbps, peakBitrate(bitrateKbps)/1000, rateModeName(state.rateMode))
	}
	_ = setCodecValue(state.codec, &codecGOPSize, uint32(fps*2), false)
	state.options.FPS, state.options.BitrateKbps = fps, bitrateKbps
	return nil
}

// rebuildSoftware 新实例通过真实编码探测后才替换旧实例，失败时原码流仍可继续发送。
func (state *mfState) rebuildSoftware(fps, bitrateKbps int) error {
	options := state.options
	options.FPS, options.BitrateKbps, options.DisableHardware = fps, bitrateKbps, true
	next := &mfState{options: options, width: state.width, height: state.height}
	if _, err := next.initialize(); err != nil {
		next.close()
		return fmt.Errorf("软件编码器重建失败，保留原档位: %w", err)
	}
	log.Printf("[teamAgent/encoder] 软件 MFT 重新协商 %d FPS/%d Kbps -> %d FPS/%d Kbps，首帧强制完整 IDR", state.options.FPS, state.options.BitrateKbps, fps, bitrateKbps)
	state.close()
	*state = *next
	return nil
}

// requestKeyFrame 将可选驱动属性与必需编码路径隔离，不支持时不再重复触发失败。
func (state *mfState) requestKeyFrame(set func() error) {
	if !state.forceKeyUnsupported {
		state.forceKeyUnsupported = set() != nil
	}
}

// encode 只在调用线程复制 NV12，帧缓冲在请求返回前不会被后台异步读取。
func (state *mfState) encode(frame capture.Frame, force bool, stop <-chan struct{}) (EncodedFrame, error) {
	if frame.Width != state.options.Width || frame.Height != state.options.Height {
		return EncodedFrame{}, errors.New("桌面分辨率已改变，需要切换视频编码器")
	}
	return state.encodeNV12(bgraToNV12(frame, state.width, state.height), force, stop)
}

// encodeNV12 共用真实桌面与启动探测的输入/输出路径，异步预热索要下一帧时立即交还调用方。
func (state *mfState) encodeNV12(data []byte, force bool, stop <-chan struct{}) (EncodedFrame, error) {
	if force || state.awaitingKeyframe {
		state.requestKeyFrame(func() error { return setCodecValue(state.codec, &codecForceKey, 1, false) })
	}
	// 每个 MFT Sample 必须独占一个 RTP 时间戳，缓存已有画面时先发送，不能合并多个访问单元。
	if len(state.pendingOutput) != 0 {
		frame, err := state.takeOutput()
		frame.NeedsInput = true
		return frame, err
	}
	if state.async {
		if err := state.waitEvent(true, stop); err != nil {
			return EncodedFrame{}, err
		}
		if len(state.pendingOutput) != 0 {
			frame, err := state.takeOutput()
			frame.NeedsInput = true
			return frame, err
		}
	}
	duration := int64(10000000) / int64(state.options.FPS)
	sample, err := makeSample(data, state.sampleTime, duration)
	if err != nil {
		return EncodedFrame{}, err
	}
	code := comCall(state.transform, 24, uintptr(state.inputID), uintptr(unsafe.Pointer(sample)), 0)
	release(&sample)
	if err := hresult("IMFTransform.ProcessInput", code); err != nil {
		return EncodedFrame{}, err
	}
	state.sampleTime += duration
	if state.async {
		state.needInput--
		if err := state.waitEvent(false, stop); err != nil {
			return EncodedFrame{}, err
		}
		if err := state.drainOutput(); err != nil {
			return EncodedFrame{}, err
		}
	} else {
		output, err := state.readOutput()
		if err != nil {
			return EncodedFrame{}, err
		}
		if err := state.queueOutput(output); err != nil {
			return EncodedFrame{}, err
		}
	}
	return state.takeOutput()
}

// takeOutput 每次仅取一张完整画面，保持异步积压帧的参考顺序与 WebRTC 访问单元边界。
func (state *mfState) takeOutput() (EncodedFrame, error) {
	if len(state.pendingOutput) == 0 {
		state.silentFrames++
		if state.silentFrames > state.options.FPS*2 {
			return EncodedFrame{}, errors.New("H.264 编码器持续没有视频输出")
		}
		return EncodedFrame{}, nil
	}
	annexB := state.pendingOutput[0]
	state.pendingOutput[0] = nil
	state.pendingOutput = state.pendingOutput[1:]
	state.pendingBytes -= len(annexB)
	state.silentFrames = 0
	key, parameterSets := inspectNALs(annexB)
	if len(parameterSets) != 0 {
		state.headers = mergeParameterSets(parameterSets, state.headers)
	}
	if len(state.headers) == 0 {
		state.readHeaders()
	}
	if key && len(state.headers) != 0 {
		if missing := missingParameterSets(annexB, state.headers); len(missing) != 0 {
			// 缺少任一类型时补完整序列头，保证 PPS 出现前已有 SPS 可用。
			annexB = append(append([]byte(nil), state.headers...), annexB...)
		}
	}
	if state.awaitingKeyframe {
		sps, pps := parameterSetsByType(annexB)
		if !key || len(sps) == 0 || len(pps) == 0 {
			return EncodedFrame{}, errors.New("Flush 后首个 H.264 输出不是带 SPS/PPS 的 IDR")
		}
		state.awaitingKeyframe = false
	}
	return EncodedFrame{Data: annexB, Width: state.width, Height: state.height, KeyFrame: key, NeedsInput: len(state.pendingOutput) != 0, Duration: time.Second / time.Duration(state.options.FPS)}, nil
}

// queueOutput 逐样本转换为 Annex-B 并独立排队，既兼容 AVCC 又保留各帧的 RTP 分界。
func (state *mfState) queueOutput(output []byte) error {
	if len(output) == 0 {
		return nil
	}
	normalized, err := normalizeAnnexB(output)
	if err != nil {
		return err
	}
	if state.pendingBytes+len(normalized) > 128<<20 || len(state.pendingOutput) >= 256 {
		return errors.New("H.264 待发送输出超过缓冲上限")
	}
	state.pendingOutput = append(state.pendingOutput, normalized)
	state.pendingBytes += len(normalized)
	return nil
}

// drainOutput 及时释放已通知的输出槽位；保留全部码流，避免跳过参考帧后破坏后续解码。
func (state *mfState) drainOutput() error {
	for count := 0; count < 256; count++ {
		if err := state.pollEvents(); err != nil {
			return err
		}
		if state.haveOutput == 0 {
			return nil
		}
		state.haveOutput--
		output, err := state.readOutput()
		if err != nil {
			return err
		}
		if err := state.queueOutput(output); err != nil {
			return err
		}
	}
	return errors.New("异步 MFT 输出队列异常增长")
}

// pollEvents 一次取完已就绪事件，输出通知优先于继续输入，防止异步队列互相等待。
func (state *mfState) pollEvents() error {
	for count := 0; count < 256; count++ {
		var event *comObject
		code := comCall(state.events, 3, 1, uintptr(unsafe.Pointer(&event)))
		if code == mfNoEvents {
			release(&event)
			return nil
		}
		if err := hresult("IMFMediaEventGenerator.GetEvent", code); err != nil {
			release(&event)
			return err
		}
		if event == nil {
			return errors.New("异步 MFT 返回空事件")
		}
		var eventType, status uint32
		typeCode := comCall(event, 33, uintptr(unsafe.Pointer(&eventType)))
		statusCode := comCall(event, 35, uintptr(unsafe.Pointer(&status)))
		release(&event)
		for _, result := range []uint32{typeCode, statusCode, status} {
			if err := hresult("Media Foundation 异步事件", result); err != nil {
				return err
			}
		}
		switch eventType {
		case 601:
			state.needInput++
		case 602:
			state.haveOutput++
		}
	}
	return errors.New("异步 MFT 事件队列异常增长")
}

// waitEvent 使用非阻塞媒体事件轮询并观察关闭信号，驱动不响应也不会永久挂起退出。
func (state *mfState) waitEvent(input bool, stop <-chan struct{}) error {
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := state.pollEvents(); err != nil {
			return err
		}
		if input && state.haveOutput > 0 {
			if err := state.drainOutput(); err != nil {
				return err
			}
			if len(state.pendingOutput) != 0 {
				return nil
			}
			continue
		}
		if state.needInput > 0 || (!input && state.haveOutput > 0) {
			// 输出尚未就绪但驱动索要输入是正常流水线预热，不能等待到超时。
			return nil
		}
		select {
		case <-stop:
			return errors.New("编码器正在关闭")
		case <-time.After(time.Millisecond):
		}
	}
	return errors.New("等待硬件 H.264 编码事件超时")
}

// makeSample 为输入数据建立独立系统缓冲，MFT 持有 Sample 时不引用 Go 堆。
func makeSample(data []byte, timestamp, duration int64) (*comObject, error) {
	sample, buffer, err := allocateSampleBuffer(len(data), 0)
	if err != nil {
		return nil, err
	}
	defer release(&buffer)
	if len(data) > 0 {
		var pointer *byte
		code := comCall(buffer, 3, uintptr(unsafe.Pointer(&pointer)), 0, 0)
		if err := hresult("IMFMediaBuffer.Lock", code); err != nil {
			release(&sample)
			return nil, err
		}
		copy(unsafe.Slice(pointer, len(data)), data)
		unlock := comCall(buffer, 4)
		if err := hresult("IMFMediaBuffer.Unlock", unlock); err != nil {
			release(&sample)
			return nil, err
		}
	}
	for _, result := range []uint32{
		comCall(buffer, 6, uintptr(len(data))),
		comCall(sample, 36, uintptr(timestamp)),
		comCall(sample, 38, uintptr(duration)),
	} {
		if err := hresult("配置媒体 Sample", result); err != nil {
			release(&sample)
			return nil, err
		}
	}
	return sample, nil
}

// allocateSampleBuffer 只申请系统内存，输出缓冲保持零长度，避免每帧复制整块 Go 空数组。
func allocateSampleBuffer(size int, alignment uint32) (*comObject, *comObject, error) {
	if size <= 0 || size > 128<<20 || alignment > 1<<20 || alignment != 0 && alignment&(alignment-1) != 0 {
		return nil, nil, errors.New("媒体缓冲尺寸或对齐要求异常")
	}
	var sample, buffer *comObject
	result, _, _ := procMFCreateSample.Call(uintptr(unsafe.Pointer(&sample)))
	if err := hresult("MFCreateSample", uint32(result)); err != nil {
		return nil, nil, err
	}
	if alignment > 1 {
		// MFT 报字节对齐值，MF 分配接口要求位掩码，因此使用 alignment-1。
		if err := procMFCreateAligned.Find(); err != nil {
			release(&sample)
			return nil, nil, err
		}
		result, _, _ = procMFCreateAligned.Call(uintptr(size), uintptr(alignment-1), uintptr(unsafe.Pointer(&buffer)))
	} else {
		result, _, _ = procMFCreateBuffer.Call(uintptr(size), uintptr(unsafe.Pointer(&buffer)))
	}
	if err := hresult("MF 分配媒体缓冲", uint32(result)); err != nil {
		release(&buffer)
		release(&sample)
		return nil, nil, err
	}
	if err := hresult("IMFSample.AddBuffer", comCall(sample, 42, uintptr(unsafe.Pointer(buffer)))); err != nil {
		release(&buffer)
		release(&sample)
		return nil, nil, err
	}
	return sample, buffer, nil
}

// outputData 保持 MFT_OUTPUT_DATA_BUFFER 的原生指针对齐布局。
type outputData struct {
	StreamID uint32
	Sample   *comObject
	Status   uint32
	Events   *comObject
}

// readOutput 根据 MFT 是否自行提供 Sample 决定缓冲所有权，并覆盖流格式变更路径。
func (state *mfState) readOutput() ([]byte, error) {
	// 流变更不消费样本；重新协商后必须在同一次读取内再取一次，不能丢掉输出通知。
	for attempt := 0; attempt < 2; attempt++ {
		data, code, err := state.processOutput()
		if err != nil {
			return nil, err
		}
		switch code {
		case mfNeedInput:
			return nil, nil
		case mfStreamChange:
			if err := state.setMediaType(false); err != nil {
				return nil, err
			}
			state.readHeaders()
		default:
			return data, hresult("IMFTransform.ProcessOutput", code)
		}
	}
	return nil, errors.New("H.264 输出媒体类型连续变更")
}

// processOutput 每次重新查询缓冲要求，格式变更前后的 Sample 与附带事件分别归还引用。
func (state *mfState) processOutput() ([]byte, uint32, error) {
	var info struct{ Flags, Size, Alignment uint32 }
	if err := hresult("GetOutputStreamInfo", comCall(state.transform, 7, uintptr(state.outputID), uintptr(unsafe.Pointer(&info)))); err != nil {
		return nil, 0, err
	}
	output := outputData{StreamID: state.outputID}
	var supplied *comObject
	if info.Flags&0x100 == 0 {
		size := max(int(info.Size), state.width*state.height*2)
		sample, buffer, err := allocateSampleBuffer(size, info.Alignment)
		if err != nil {
			return nil, 0, err
		}
		supplied, output.Sample = sample, sample
		// Sample 已取得缓冲引用，调用方的临时引用必须立即归还。
		release(&buffer)
	}
	defer func() {
		if output.Sample != supplied {
			release(&output.Sample)
		}
		release(&supplied)
		release(&output.Events)
	}()
	var status uint32
	code := comCall(state.transform, 25, 0, 1, uintptr(unsafe.Pointer(&output)), uintptr(unsafe.Pointer(&status)))
	if code != 0 {
		return nil, code, nil
	}
	if output.Sample == nil {
		return nil, code, nil
	}
	data, err := copySampleBytes(output.Sample)
	return data, code, err
}

// copySampleBytes 在 Unlock 和 Release 之前复制码流，避免 Go 层持有已释放内存。
func copySampleBytes(sample *comObject) ([]byte, error) {
	var buffer *comObject
	if err := hresult("ConvertToContiguousBuffer", comCall(sample, 41, uintptr(unsafe.Pointer(&buffer)))); err != nil {
		return nil, err
	}
	defer release(&buffer)
	var pointer *byte
	var length uint32
	if err := hresult("Lock 输出缓冲", comCall(buffer, 3, uintptr(unsafe.Pointer(&pointer)), 0, uintptr(unsafe.Pointer(&length)))); err != nil {
		return nil, err
	}
	defer comCall(buffer, 4)
	if length > 128<<20 {
		return nil, errors.New("H.264 输出长度异常")
	}
	return append([]byte(nil), unsafe.Slice(pointer, int(length))...), nil
}

// readHeaders 从当前输出媒体类型读取 SPS/PPS，兼容驱动把序列头分离输出的情况。
func (state *mfState) readHeaders() {
	var mediaType *comObject
	if comCall(state.transform, 18, uintptr(state.outputID), uintptr(unsafe.Pointer(&mediaType))) != 0 || mediaType == nil {
		return
	}
	defer release(&mediaType)
	if header := attributeBlob(mediaType, &mtSequence); len(header) > 0 {
		if normalized, err := normalizeSequenceHeader(header); err == nil {
			state.headers = mergeParameterSets(normalized, state.headers)
		}
	}
}

// close 可反复调用，先停止变换，再释放事件、编解码接口、变换与激活对象。
func (state *mfState) close() {
	if state.transform != nil {
		comCall(state.transform, 23, 0, 0)
		comCall(state.transform, 23, 0x10000001, 0)
	}
	release(&state.events)
	release(&state.codec)
	release(&state.transform)
	if state.activation != nil {
		comCall(state.activation, 34)
		release(&state.activation)
	}
	state.async, state.needInput, state.haveOutput = false, 0, 0
	state.headers, state.profile = nil, 0
	state.rateMode, state.rateModeKnown, state.software = 0, false, false
	// 下一候选 MFT 不能继承上个驱动的时间戳、流编号、关键帧能力或未发送码流。
	state.sampleTime, state.silentFrames = 0, 0
	state.inputID, state.outputID = 0, 0
	state.forceKeyUnsupported, state.awaitingKeyframe = false, false
	state.pendingOutput = nil
	state.pendingBytes = 0
}

// Encode 将调用同步交给固定线程，停止后返回明确错误且不会发送到已关闭通道。
func (encoder *mfEncoder) Encode(frame capture.Frame, force bool) (EncodedFrame, error) {
	if err := validateFrame(frame); err != nil {
		return EncodedFrame{}, err
	}
	result := encoder.request(mfRequest{frame: frame, force: force, reply: make(chan mfResult, 1)})
	return result.frame, result.err
}

// request 与 Close 共同监听 stop，调用方不会在关闭后永久等待编码线程。
func (encoder *mfEncoder) request(request mfRequest) mfResult {
	select {
	case <-encoder.stop:
		return mfResult{err: errors.New("Media Foundation 编码器已关闭")}
	case encoder.requests <- request:
	}
	select {
	case result := <-request.reply:
		return result
	case <-encoder.stop:
		// 等待工作线程归还帧缓冲，防止调用方修改 BGRA 时后台仍在转换。
		<-encoder.done
		return mfResult{err: errors.New("Media Foundation 编码器已关闭")}
	}
}

// SetBitrate 交由专属线程调整码率，软件 MFT 需要时重建变换以确保新档位生效。
func (encoder *mfEncoder) SetBitrate(kbps int) error {
	if kbps <= 0 || kbps > 50000 {
		return errors.New("H.264 码率应位于 1 至 50000 Kbps")
	}
	return encoder.request(mfRequest{bitrate: kbps, reply: make(chan mfResult, 1)}).err
}

// Reconfigure 通过原有专属线程调整参数，防止 ICodecAPI 与输入 Sample 并发访问。
func (encoder *mfEncoder) Reconfigure(fps, bitrateKbps int) error {
	if err := validateStreamConfig(fps, bitrateKbps); err != nil {
		return err
	}
	return encoder.request(mfRequest{fps: fps, bitrate: bitrateKbps, reply: make(chan mfResult, 1)}).err
}

// Mode 的值在构造函数返回前通过 ready 通道发布，此后不会发生修改。
func (encoder *mfEncoder) Mode() teamProto.EncodingMode { return encoder.mode }

// H264FMTP 仅返回构造阶段发布的普通字符串，不跨线程访问媒体类型。
func (encoder *mfEncoder) H264FMTP() string { return encoder.fmtp }

// Close 等待同线程的全部 COM 引用释放完成，保证会话退出后没有遗留编码协程。
func (encoder *mfEncoder) Close() error {
	encoder.once.Do(func() { close(encoder.stop) })
	<-encoder.done
	return nil
}
