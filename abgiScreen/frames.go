package abgiScreen

import ( // 引入图像编码、按需求调度和并发保护所需依赖。
	"bytes"       // 保存每个档位编码后的 JPEG 数据。
	"context"     // 允许采集循环在受控生命周期内停止。
	"fmt"         // 生成显示器检测错误。
	"image"       // 表示原始截图和缩放目标。
	"image/jpeg"  // 编码浏览器可播放的 JPEG 图像。
	"sync"        // 保护订阅需求、缓存和采集启动。
	"sync/atomic" // 更新全局观看人数及采集错误。
	"time"        // 按当前需求安排采集和编码时间。

	"auto-bgi/autoLog" // 保留采集故障日志。
	"auto-bgi/config"  // 采集期间响应实时屏幕开关。

	"github.com/kbinani/screenshot" // 使用现有主显示器抓屏实现。
	"golang.org/x/image/draw"       // 复用已有依赖以较低开销等比例缩小画面。
) // 完成采集依赖声明。

type streamProfile struct { // 定义有限数量的共享编码档位。
	name      string // 空名称保留旧客户端兼容档位。
	frameRate int    // 未显式覆盖时的每秒发送目标。
	maxEdge   int    // 最长边限制，零表示原始尺寸。
	quality   int    // 当前档位的 JPEG 质量。
} // 完成档位定义。

var streamProfiles = [...]streamProfile{ // 四个可选档位和旧客户端兼容档共用最多五份缓存。
	{name: "", frameRate: defaultFrameRate, quality: defaultQuality}, // 旧客户端继续使用原尺寸、六十质量和默认三十帧。
	{name: "smooth", frameRate: 5, maxEdge: 1280, quality: 45},       // 流畅档优先节省移动网络流量。
	{name: "balanced", frameRate: 10, maxEdge: 1920, quality: 60},    // 均衡档兼顾文字清晰度和传输开销。
	{name: "clear", frameRate: 15, quality: 80},                      // 清晰档保留原始分辨率以便查看小字。
	{name: "hd", frameRate: 15, quality: 95},                         // 高清档保留原始分辨率，以更高质量减少文字和细节的压缩损失。
} // 完成固定档位配置。

type cachedFrame struct { // 发布后不再修改帧数据，使多个观看端可安全复用。
	data       []byte    // 当前档位最近一次成功编码的 JPEG。
	capturedAt time.Time // 对应原图的采集时间，用于去重和停更提示。
	width      int       // 当前 JPEG 的真实像素宽度。
	height     int       // 当前 JPEG 的真实像素高度。
} // 完成缓存帧定义。

type profileState struct { // 记录一个共享档位的需求与缓存。
	viewers    [maxFrameRate + 1]int // 以受限帧率统计订阅数量，避免维护无限扩张的客户端表。
	frame      cachedFrame           // 所有同档观看端共同读取的最新画面。
	generation uint64                // 所有观看端离开后递增，阻止旧编码任务回填缓存。
	lastError  string                // 仅记录当前档位的编码故障。
} // 完成共享档位状态。

type captureDemand struct { // 把一次调度需要的状态复制到锁外使用。
	frameRate  int    // 当前档位所有观看端中的最高帧率需求。
	generation uint64 // 发布结果前需要匹配的缓存代次。
} // 完成调度需求快照。

var ( // 声明唯一的共享采集状态。
	captureOnce   sync.Once                         // 保证后台只启动一个采集循环。
	captureWake   = make(chan struct{}, 1)          // 需求变化时唤醒采集器，多次变更合并为一次通知。
	frameMutex    sync.RWMutex                      // 短时间保护需求、缓存和主显示器区域。
	profileStates [len(streamProfiles)]profileState // 为有限档位保存固定数量的状态。
	screenBounds  image.Rectangle                   // 最近成功检测到的主显示器原始区域。
	activeClients int32                             // 所有档位当前正在观看的连接数。
	streamBytes   uint64                            // 所有观看端累计发送的字节数。
	lastError     atomic.Value                      // 记录影响所有档位的最近一次采集故障。
) // 完成共享变量声明。

// StartCaptureService 启动唯一采集循环，没有观看端时不抓屏。
func StartCaptureService() { // 允许不同入口安全地重复启动服务。
	captureOnce.Do(func() { // 只为整个进程创建一次采集协程。
		go runCaptureLoop(context.Background(), capturePrimaryDisplay) // 将真实主显示器截图交给按需求调度器。
	}) // 完成一次性服务启动。
} // 结束采集服务入口。

// registerViewer 为当前档位增加订阅，并唤醒空闲的采集服务。
func registerViewer(profile, frameRate int) { // 只登记需求，任何客户端都不直接执行编码。
	frameMutex.Lock()                      // 同时修改订阅和缓存代次。
	state := &profileStates[profile]       // 取得当前观看档位的共享状态。
	if maximumDemand(state.viewers) == 0 { // 第一个观看端进入时开始新的缓存生命周期。
		state.generation++          // 使之前已经离开的观看端所触发的编码失效。
		state.frame = cachedFrame{} // 防止进入页面先展示很久以前的画面。
		state.lastError = ""        // 新观看周期重新探测编码状态。
	} // 完成首次订阅处理。
	state.viewers[frameRate]++         // 同档同帧率仅增加数量，不产生额外缓存。
	atomic.AddInt32(&activeClients, 1) // 与订阅一起增加实际观看人数。
	frameMutex.Unlock()                // 立即释放状态锁以免阻塞推流。
	wakeCapture()                      // 及时开始采集或提高当前需求频率。
} // 结束观看端登记。

// unregisterViewer 释放观看需求，最后一个观看端退出时清空该档位缓存。
func unregisterViewer(profile, frameRate int) { // 由请求的退出清理统一调用。
	frameMutex.Lock()                      // 保护订阅计数和缓存清理。
	state := &profileStates[profile]       // 取得即将减少需求的档位。
	state.viewers[frameRate]--             // 移除本次请求声明的帧率需求。
	atomic.AddInt32(&activeClients, -1)    // 写入失败、取消和关闭开关均会减少人数。
	if maximumDemand(state.viewers) == 0 { // 该档位已经没有观看端。
		state.generation++          // 正在锁外编码的旧任务不得再次发布缓存。
		state.frame = cachedFrame{} // 释放不再需要的 JPEG 数据。
		state.lastError = ""        // 无观看端时不保留上次编码故障。
	} // 完成末次订阅清理。
	frameMutex.Unlock() // 后续等待和图像操作均不持有锁。
	wakeCapture()       // 立即降低采集需求或进入完全空闲状态。
} // 结束观看端注销。

// maximumDemand 找出一个档位当前最高的有效帧率需求。
func maximumDemand(viewers [maxFrameRate + 1]int) int { // 固定长度数组使查找开销与观看人数无关。
	for frameRate := maxFrameRate; frameRate >= minFrameRate; frameRate-- { // 从高向低查找仍有订阅的帧率。
		if viewers[frameRate] > 0 { // 已找到本档位需要满足的最高频率。
			return frameRate // 同档其他观看端复用这个频率产生的缓存。
		} // 完成当前频率需求检查。
	} // 完成固定范围需求扫描。
	return 0 // 没有观看端时不进行此档位的编码。
} // 结束最高需求计算。

// snapshotDemands 复制调度需要的最少状态，图像处理不持有共享锁。
func snapshotDemands() [len(streamProfiles)]captureDemand { // 为所有固定档位生成一致需求快照。
	frameMutex.RLock()                             // 与订阅修改和帧发布保持同步。
	defer frameMutex.RUnlock()                     // 快照返回后立即允许推流读取缓存。
	var demands [len(streamProfiles)]captureDemand // 使用固定数组避免按客户端分配调度状态。
	for index, state := range profileStates {      // 每个档位至多产生一个编码需求。
		demands[index] = captureDemand{frameRate: maximumDemand(state.viewers), generation: state.generation} // 保留最高需求和发布代次。
	} // 完成需求复制。
	return demands // 将可独立使用的快照交给采集循环。
} // 结束需求快照读取。

// wakeCapture 将重复需求变化合并，避免登记观看端时阻塞请求。
func wakeCapture() { // 空闲和定时等待中的采集器都能被唤醒。
	select { // 只在通知通道尚未有通知时发送。
	case captureWake <- struct{}{}: // 通知采集循环重新计算各档需求。
	default: // 已有待处理通知，无需再次排队。
	} // 完成非阻塞需求通知。
} // 结束采集唤醒。

// runCaptureLoop 用单次原图采集服务所有到期档位，同时限制全局采集频率。
func runCaptureLoop(ctx context.Context, capture func() (image.Image, error)) { // 采集动作与调度分离，便于验证而不访问真实桌面。
	timer := time.NewTimer(time.Hour)           // 复用一个定时器安排下一次真正需要的采集。
	defer timer.Stop()                          // 生命周期结束后释放调度定时器。
	var nextDue [len(streamProfiles)]time.Time  // 各档位下一次允许编码的时间。
	var generations [len(streamProfiles)]uint64 // 跟踪档位是否重新进入了观看周期。
	var lastCapture time.Time                   // 约束所有档位合并后的全局抓屏频率。
	for {                                       // 持续响应需求变化与到期采集。
		if ctx.Err() != nil { // 支持受控关闭时及时结束循环。
			return // 不再执行下一次采集。
		} // 完成生命周期检查。
		demands := snapshotDemands()         // 在锁外决定调度时间及需要编码的档位。
		var earliest time.Time               // 保存当前所有活跃档位中最早的编码时机。
		highest := 0                         // 计算限制全局抓屏频率的最高订阅需求。
		now := time.Now()                    // 用同一个当前时间判断本轮到期需求。
		for index, demand := range demands { // 合并有限档位的编码计划。
			if generations[index] != demand.generation { // 当前档位已经重新开始观看。
				generations[index], nextDue[index] = demand.generation, now // 新观看周期尽快生成首帧。
			} // 完成档位代次更新。
			if demand.frameRate == 0 { // 没有观看端的档位不占用采集或编码。
				continue // 只计算仍然活跃的需求。
			} // 完成空闲档位过滤。
			highest = max(highest, demand.frameRate)                  // 全局采集上限随最高需求变化。
			if earliest.IsZero() || nextDue[index].Before(earliest) { // 找出最早需要更新的共享缓存。
				earliest = nextDue[index] // 以最早活跃需求安排下一轮采集。
			} // 完成最早时间更新。
		} // 完成各档调度合并。
		if highest == 0 { // 没有任何观看端时完全停止定时采集。
			select { // 只等待新观看端或生命周期结束。
			case <-ctx.Done(): // 服务已被要求停止。
				return // 退出空闲采集循环。
			case <-captureWake: // 观看需求发生变化。
			} // 完成空闲等待。
			continue // 重新计算刚进入的观看需求。
		} // 完成全局空闲处理。
		if minimumNext := lastCapture.Add(time.Second / time.Duration(highest)); earliest.Before(minimumNext) { // 多档错开的到期时间也不得突破最高需求。
			earliest = minimumNext // 等待全局最小抓屏间隔后再服务到期档位。
		} // 完成全局抓屏频率限制。
		if !config.Cfg.Control.AbgiScreen { // 设置关闭后即使请求尚未退出也不继续抓屏。
			earliest = now.Add(time.Second) // 等待请求清理或下一次设置检查，避免忙循环。
		} // 完成运行期开关处理。
		if wait := time.Until(earliest); wait > 0 { // 尚未达到下一次允许的采集时机。
			timer.Reset(wait) // 复用定时器而不是每帧创建新的等待对象。
			select {          // 需求变化时立即重新计算，不必等旧定时器到期。
			case <-ctx.Done(): // 生命周期结束时停止等待。
				return // 不再采集画面。
			case <-captureWake: // 新连接或退出可能改变所需频率。
			case <-timer.C: // 已到达本次需要重新检查的采集时间。
			} // 完成可中断调度等待。
			continue // 用最新需求和开关状态重新核算本轮采集。
		} // 完成到期等待。
		lastCapture = time.Now() // 以本次开始时间约束下一次原图抓取。
		img, err := capture()    // 原图只抓一次，耗时操作不持有共享状态锁。
		capturedAt := time.Now() // 记录截图完成时间，多个档位共用同一画面时间。
		if err != nil {          // 全局采集失败时保留原有缓存及其时间。
			setLastError(err.Error()) // 通过状态接口通知所有观看档位。
		} else { // 成功采集后可以独立编码各个到期档位。
			setLastError("") // 清除已经恢复的全局采集错误。
		} // 完成本轮采集状态更新。
		for index, demand := range demands { // 同档多个观看端仍然只经过一次编码。
			if demand.frameRate == 0 || nextDue[index].After(lastCapture) { // 尚未到期或已经空闲的档位跳过本次原图。
				continue // 避免为低帧率档位重复生成不需要的 JPEG。
			} // 完成到期档位筛选。
			nextDue[index] = lastCapture.Add(time.Second / time.Duration(demand.frameRate)) // 无论成功失败都等待完整周期，不补采旧帧。
			if err != nil {                                                                 // 没有有效原图时不能推进缓存时间。
				continue // 下一次到期后再重试截图。
			} // 完成采集失败分支。
			frame, encodeError := encodeProfileFrame(img, streamProfiles[index], capturedAt) // 缩放和编码在锁外进行，同档只生成一份。
			publishProfileFrame(index, demand.generation, frame, encodeError)                // 发布前再次检查订阅周期，避免退出后的任务恢复缓存。
		} // 完成本轮所有到期档位编码。
	} // 完成采集服务生命周期。
} // 结束按需求采集循环。

// encodeProfileFrame 根据档位限制缩放尺寸，并把结果编码为不可变 JPEG。
func encodeProfileFrame(img image.Image, profile streamProfile, capturedAt time.Time) (cachedFrame, error) { // 不访问共享缓存，因此图像处理不会阻塞状态读取。
	width, height := outputDimensions(img.Bounds(), profile.maxEdge) // 横竖屏均按长边限制等比例缩小。
	if width == 0 || height == 0 {                                   // 异常空图不能成为有效新帧。
		return cachedFrame{}, fmt.Errorf("屏幕截图尺寸为空") // 保留上一帧时间以便前端提示停更。
	} // 完成截图尺寸校验。
	if width != img.Bounds().Dx() || height != img.Bounds().Dy() { // 原尺寸档位不执行多余缩放。
		resized := image.NewRGBA(image.Rect(0, 0, width, height))                              // 仅为需要缩小的档位分配目标像素。
		draw.ApproxBiLinear.Scale(resized, resized.Bounds(), img, img.Bounds(), draw.Src, nil) // 使用现有依赖以较低开销保留文字可读性。
		img = resized                                                                          // 后续编码使用缩小后的画面。
	} // 完成可选等比例缩放。
	var buffer bytes.Buffer                                                                    // 本次编码拥有独立缓冲区，发布后不再复用或修改。
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: profile.quality}); err != nil { // JPEG 质量完全由有限档位定义。
		return cachedFrame{}, err // 编码失败不产生新缓存或新时间戳。
	} // 完成 JPEG 编码。
	return cachedFrame{data: buffer.Bytes(), capturedAt: capturedAt, width: width, height: height}, nil // 返回所有同档观看端可以共享的帧。
} // 结束档位图像编码。

// publishProfileFrame 只发布仍属于当前观看周期的编码结果。
func publishProfileFrame(profile int, generation uint64, frame cachedFrame, err error) { // 短锁更新结果，昂贵图像处理已经在锁外完成。
	frameMutex.Lock()                                                        // 与订阅退出和推流读取保持同步。
	defer frameMutex.Unlock()                                                // 发布完成后立即释放共享状态锁。
	state := &profileStates[profile]                                         // 取得待更新的档位状态。
	if state.generation != generation || maximumDemand(state.viewers) == 0 { // 编码期间所有观看端可能已经离开或重新进入。
		return // 丢弃过期结果，保持已清理缓存为空。
	} // 完成结果有效性检查。
	if err != nil { // 编码失败时保留之前成功帧及其采集时间。
		state.lastError = err.Error() // 只影响当前档位的错误提示。
		return                        // 让帧龄继续增长以反映画面没有更新。
	} // 完成编码错误处理。
	state.frame = frame  // 原子替换完整不可变帧，避免数据和时间戳不一致。
	state.lastError = "" // 清除已经恢复的当前档位编码故障。
} // 结束帧发布。

// getProfileFrame 取得当前档位的一致缓存和编码错误快照。
func getProfileFrame(profile int) (cachedFrame, string) { // 返回的 JPEG 数据发布后保持只读。
	frameMutex.RLock()                                                    // 确保帧数据、尺寸和时间来自同一次发布。
	defer frameMutex.RUnlock()                                            // 复制完成即释放锁，网络写入不持锁。
	return profileStates[profile].frame, profileStates[profile].lastError // 各观看端读取相同缓存而不重新编码。
} // 结束档位缓存读取。

// capturePrimaryDisplay 读取主显示器区域并执行一次真实截图。
func capturePrimaryDisplay() (image.Image, error) { // 由唯一采集循环调用，观看请求不直接抓屏。
	if screenshot.NumActiveDisplays() <= 0 { // 没有显示器时无法取得有效截图。
		return nil, fmt.Errorf("未检测到活动显示器") // 让状态接口报告采集异常。
	} // 完成活动显示器检查。
	bounds := screenshot.GetDisplayBounds(0) // 继续使用现有主显示器选择规则。
	if bounds.Empty() {                      // 无效显示区域不能传给截图实现。
		return nil, fmt.Errorf("主显示器尺寸为空") // 保留之前成功画面的帧龄。
	} // 完成显示区域校验。
	frameMutex.Lock()                     // 短锁更新状态接口使用的桌面区域。
	screenBounds = bounds                 // 保留原始桌面位置和尺寸。
	frameMutex.Unlock()                   // 实际截图操作不持有共享状态锁。
	return screenshot.CaptureRect(bounds) // 抓取一次原图供所有到期档位共同使用。
} // 结束真实主显示器采集。

// getScreenBounds 返回最近检测到的原始桌面区域。
func getScreenBounds() image.Rectangle { // 状态接口读取不会触发额外截图。
	frameMutex.RLock()         // 与采集器更新区域保持同步。
	defer frameMutex.RUnlock() // 复制区域后立即释放锁。
	return screenBounds        // 返回原始桌面尺寸而不是缩放后的流尺寸。
} // 结束显示器区域读取。

// setLastError 更新影响所有档位的截图故障，重复错误只记录一次日志。
func setLastError(message string) { // 保留状态可见性并避免失败重试刷满日志。
	if message != "" && message != getLastError() && autoLog.Sugar != nil { // 仅在故障发生变化且日志已初始化时记录。
		autoLog.Sugar.Warnf("屏幕捕获失败: %s", message) // 输出可用于定位桌面采集问题的原因。
	} // 完成故障日志处理。
	lastError.Store(message) // 空字符串表示采集已经恢复。
} // 结束全局采集错误更新。

// getLastError 返回最近的全局采集故障，尚未采集时返回空字符串。
func getLastError() string { // 使用原子值避免请求读取与采集写入竞争。
	value := lastError.Load() // 取得最近一次完整错误字符串。
	if value == nil {         // 服务尚未报告过采集状态。
		return "" // 初始状态没有可展示的故障。
	} // 完成未初始化状态处理。
	message, _ := value.(string) // 所有写入均使用字符串类型。
	return message               // 返回当前故障或表示正常的空字符串。
} // 结束全局采集错误读取。
