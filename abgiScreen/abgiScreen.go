package abgiScreen

import ( // 引入请求处理、图像尺寸和同步计数所需依赖。
	"fmt"         // 格式化图片分段头和错误说明。
	"image"       // 表示桌面与输出画面的尺寸。
	"net/http"    // 使用响应控制器处理写入超时和刷新错误。
	"strconv"     // 解析兼容的帧率查询参数。
	"sync/atomic" // 安全累计观看人数和所有观看端的发送字节。
	"time"        // 控制发送间隔并计算服务端帧龄。

	"auto-bgi/config" // 读取实时屏幕开关。

	"github.com/gin-gonic/gin" // 复用现有接口路由和响应格式。
) // 完成依赖声明。

const ( // 定义旧接口兼容参数及单帧发送限制。
	defaultFrameRate   = 30               // 未指定档位的旧客户端默认最高每秒三十帧。
	defaultQuality     = 60               // 未指定档位的旧客户端继续使用原图和六十质量。
	maxFrameRate       = 30               // 所有客户端和全局抓屏均不得超过每秒三十帧。
	minFrameRate       = 1                // 帧率最低为每秒一帧。
	streamWriteTimeout = 10 * time.Second // 每次发送最多等待十秒，避免异常观看端长期占用连接。
) // 完成推流参数声明。

// StreamHandler 按客户端选择的档位输出共享编码的 MJPEG 屏幕流。
func StreamHandler(c *gin.Context) { // 为每个观看端单独限制发送频率并管理订阅。
	profile, frameRate, ok := requestedProfile(c) // 解析档位及兼容帧率覆盖参数。
	if !ok {                                      // 非法档位已经由解析函数返回错误响应。
		return // 不为非法请求创建订阅。
	} // 完成档位检查。
	if !config.Cfg.Control.AbgiScreen { // 开关关闭时拒绝建立新流。
		c.JSON(http.StatusForbidden, gin.H{"status": "error", "msg": "实时屏幕未开启，请先在 ABGI 设置中开启"}) // 保留原有禁用提示。
		return                                                                                  // 不启动抓屏服务或增加观看人数。
	} // 完成开关检查。
	registerViewer(profile, frameRate)                                          // 同档观看端共享缓存，仅登记自己的帧率需求。
	defer unregisterViewer(profile, frameRate)                                  // 所有退出路径都释放需求和观看人数。
	StartCaptureService()                                                       // 确保全局只有一个按需求工作的采集循环。
	c.Header("Content-Type", "multipart/x-mixed-replace; boundary=frame")       // 输出浏览器图片元素可直接播放的分段流。
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0") // 禁止浏览器或代理缓存旧画面。
	c.Header("Pragma", "no-cache")                                              // 兼容旧代理的缓存控制。
	c.Header("Connection", "keep-alive")                                        // 保持同一响应持续发送新画面。
	c.Header("X-Accel-Buffering", "no")                                         // 请求反向代理立即转发每一帧。
	c.Status(http.StatusOK)                                                     // 延迟到首帧写入时发送成功响应头。
	responseWriter := http.ResponseWriter(c.Writer)                             // 从当前写入器查找支持刷新错误的底层响应。
	for {                                                                       // 逐层解开 Gin 等中间件的响应包装。
		unwrapper, ok := responseWriter.(interface{ Unwrap() http.ResponseWriter }) // 判断当前包装是否暴露底层响应。
		if !ok {                                                                    // 最底层响应没有继续解包的方法。
			break // 使用该响应设置写入期限并执行刷新。
		} // 完成底层响应判断。
		responseWriter = unwrapper.Unwrap() // 继续检查下一层响应。
	} // 完成响应解包。
	controller := http.NewResponseController(responseWriter) // 避免 Gin 的 Flush 隐藏底层错误。
	defer func() {                                           // 推流退出时清除当前请求设置的写入期限。
		_ = controller.SetWriteDeadline(time.Time{}) // 防止期限影响底层连接复用。
	}() // 注册写入期限清理。
	timer := time.NewTimer(0)                          // 首次立即检查缓存，随后复用同一个等待定时器。
	defer timer.Stop()                                 // 请求退出后释放发送定时器。
	interval := time.Second / time.Duration(frameRate) // 使用真实目标间隔，避免旧实现以双倍频率发送。
	var lastSent time.Time                             // 保存已经成功发送的缓存采集时间。
	for {                                              // 仅在等待间隔结束后尝试发送最新帧。
		select { // 等待发送时机，同时及时响应客户端取消。
		case <-c.Request.Context().Done(): // 浏览器返回或主动取消图片请求。
			return // 释放当前观看端的订阅。
		case <-timer.C: // 已达到本次允许检查缓存的时间。
		} // 完成可取消的等待。
		if !config.Cfg.Control.AbgiScreen { // 已连接的流也响应实时屏幕开关关闭。
			return // 停止发送并减少观看人数。
		} // 完成每轮开关检查。
		frame, _ := getProfileFrame(profile)                         // 读取同档观看端共享的不可变 JPEG 缓存。
		if len(frame.data) > 0 && frame.capturedAt.After(lastSent) { // 仅发送尚未发送过的新画面。
			if err := writeStreamFrame(c.Writer, controller, frame.data); err != nil { // 对整帧写入和刷新执行同一个十秒期限。
				return // 写入或刷新失败立即释放连接和人数。
			} // 确认本帧已经成功刷新。
			lastSent = frame.capturedAt // 防止下次重复发送相同缓存。
		} // 完成本次最新帧发送。
		timer.Reset(interval) // 成功发送后等待完整间隔，不追赶积压帧或突发补帧。
	} // 完成请求生命周期。
} // 结束屏幕流处理。

// writeStreamFrame 将一帧完整写入响应并保留底层写入及刷新错误。
func writeStreamFrame(writer http.ResponseWriter, controller *http.ResponseController, frame []byte) error { // 对单帧的所有写操作共用写入期限。
	if err := controller.SetWriteDeadline(time.Now().Add(streamWriteTimeout)); err != nil { // 正常连接每帧刷新期限以支持长期观看。
		return err // 无法提供写入保护时终止当前流。
	} // 完成写入期限设置。
	header := fmt.Sprintf("--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(frame)) // 声明当前 JPEG 的准确字节长度。
	for _, part := range [][]byte{[]byte(header), frame, []byte("\r\n")} {                                 // 按分段协议依次写入头、图片和结束换行。
		n, err := writer.Write(part)              // 记录实际被响应写入器接受的字节数。
		atomic.AddUint64(&streamBytes, uint64(n)) // 维持全部观看端共用的累计发送统计口径。
		if err != nil {                           // 任一部分失败都不能继续发送下一部分。
			return err // 将断开或写入超时交给请求处理器结束连接。
		} // 完成当前分段写入检查。
	} // 完成整帧分段写入。
	return controller.Flush() // 直接检查底层刷新错误，避免连接在缓冲区失败后残留。
} // 结束单帧发送。

// StatusHandler 返回所选档位的状态，同时保留旧接口字段和全局统计口径。
func StatusHandler(c *gin.Context) { // 状态请求不注册观看端也不触发采集。
	profile, frameRate, ok := requestedProfile(c) // 状态与图片流使用完全一致的档位及帧率解析。
	if !ok {                                      // 非法档位已经得到明确错误响应。
		return // 不返回误导性的默认档位状态。
	} // 完成状态参数检查。
	bounds := getScreenBounds()                     // 保留桌面的原始位置和分辨率。
	frame, profileError := getProfileFrame(profile) // 帧时间和错误来自所选档位的共享缓存。
	width, height := frame.width, frame.height      // 优先展示已经成功编码的实际输出尺寸。
	if width == 0 || height == 0 {                  // 当前档位尚未产生画面时预估其目标尺寸。
		width, height = outputDimensions(bounds, streamProfiles[profile].maxEdge) // 没有检测到显示器时继续返回零尺寸。
	} // 完成流分辨率选择。
	var frameAgeMs any              // 没有有效画面时通过空值区分未知帧龄与新画面。
	if !frame.capturedAt.IsZero() { // 只有成功编码的缓存才具备可展示的帧龄。
		frameAgeMs = max(int64(0), time.Since(frame.capturedAt).Milliseconds()) // 在服务端计算，避免电脑和手机时钟不同造成误报。
	} // 完成帧龄计算。
	if captureError := getLastError(); captureError != "" { // 全局截图失败会影响每个档位。
		profileError = captureError // 优先显示当前采集故障。
	} // 完成错误说明选择。
	c.JSON(http.StatusOK, gin.H{ // 保持原字段并增加当前观看档位的信息。
		"enabled":       config.Cfg.Control.AbgiScreen,    // 返回当前共享开关。
		"activeClients": atomic.LoadInt32(&activeClients), // 统计所有档位正在观看的连接数。
		"streamBytes":   atomic.LoadUint64(&streamBytes),  // 累计所有观看端发送字节，供页面显示总发送速度。
		"frameRate":     maxFrameRate,                     // 兼容字段表示全局采集上限，不代表观看端实际收到帧率。
		"targetFps":     frameRate,                        // 当前请求所选档位的发送目标上限。
		"quality":       streamProfiles[profile].quality,  // 返回所选档位的 JPEG 编码质量。
		"streamWidth":   width,                            // 当前档位实际或目标输出宽度。
		"streamHeight":  height,                           // 当前档位实际或目标输出高度。
		"frameAgeMs":    frameAgeMs,                       // 当前档位画面的服务端帧龄，尚无帧时为空。
		"bounds": gin.H{ // 保留原始显示器尺寸对象，兼容原有调用方。
			"x":      bounds.Min.X, // 原始桌面区域的横向起点。
			"y":      bounds.Min.Y, // 原始桌面区域的纵向起点。
			"width":  bounds.Dx(),  // 原始桌面区域的宽度。
			"height": bounds.Dy(),  // 原始桌面区域的高度。
		}, // 完成原始桌面区域。
		"lastFrameAt": frame.capturedAt, // 仅成功发布所选档位画面时推进时间。
		"lastError":   profileError,     // 返回当前采集或所选档位编码故障。
	}) // 发送完整状态响应。
} // 结束状态查询。

// requestedProfile 为新档位和未指定档位的旧客户端统一解析请求。
func requestedProfile(c *gin.Context) (int, int, bool) { // 返回缓存档位索引、实际帧率上限和参数有效性。
	name := c.Query("profile")                   // 空档位继续使用旧客户端的原尺寸和质量。
	for index, profile := range streamProfiles { // 只接受预定义档位，避免任意参数产生无界缓存。
		if name == profile.name { // 已找到当前查询指定的档位。
			return index, queryInt(c, "fps", profile.frameRate, minFrameRate, maxFrameRate), true // 继续兼容一至三十帧的覆盖参数。
		} // 完成当前档位名称比较。
	} // 完成允许档位查找。
	c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "不支持的画质档位"}) // 对非法档位明确报错而非悄悄切换。
	return 0, 0, false                                                         // 通知调用方停止处理错误请求。
} // 结束参数解析。

// queryInt 保留旧接口对缺失、非法或越界帧率的默认和限制行为。
func queryInt(c *gin.Context, key string, fallback, minValue, maxValue int) int { // 解析后始终返回安全范围内的数值。
	value, err := strconv.Atoi(c.Query(key)) // 尝试读取整数查询参数。
	if err != nil {                          // 缺失或格式不正确时采用当前档位默认值。
		value = fallback // 兼容现有客户端传入空帧率的行为。
	} // 完成默认值处理。
	return min(maxValue, max(minValue, value)) // 防止过高发送频率或零间隔忙循环。
} // 结束受限整数读取。

// outputDimensions 计算限制长边后的尺寸，始终等比例缩小而不放大。
func outputDimensions(bounds image.Rectangle, maxEdge int) (int, int) { // 同时供实际编码和尚无缓存的状态查询使用。
	width, height := bounds.Dx(), bounds.Dy() // 从输入矩形取得原始尺寸。
	if width <= 0 || height <= 0 {            // 尚未取得显示器尺寸时没有有效输出尺寸。
		return 0, 0 // 状态接口可据此展示检测中。
	} // 完成输入尺寸检查。
	longEdge := max(width, height)           // 横屏和竖屏统一按较长的一边限制。
	if maxEdge <= 0 || longEdge <= maxEdge { // 原尺寸档位或已经足够小的画面无需缩放。
		return width, height // 避免把小分辨率画面放大而浪费带宽。
	} // 完成无需缩放判断。
	return max(1, width*maxEdge/longEdge), max(1, height*maxEdge/longEdge) // 保持宽高比且保证极窄图像仍有至少一个像素。
} // 结束输出尺寸计算。
