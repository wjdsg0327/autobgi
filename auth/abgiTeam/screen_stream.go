package abgiTeam

import (
	"context"  // 绑定浏览器请求和远端屏幕共享连接的生命周期。
	"io"       // 按原始字节转发远端 MJPEG 数据。
	"net/http" // 设置屏幕共享响应头和写入期限。
	"strconv"  // 解析同一页面内递增的图片请求代次。
	"strings"  // 清理并校验用户选择的画质档位。
	"time"     // 限制异常浏览器的单次写入等待时间。

	"github.com/gin-gonic/gin" // 复用团酱已有鉴权路由和错误响应。
)

const teamScreenStreamWriteTimeout = 10 * time.Second // 慢浏览器超过期限后释放远端屏幕共享连接。

// remoteScreenStreamGateway 是团酱直通远端屏幕共享所需的最小网关能力。
type remoteScreenStreamGateway interface {
	OpenScreenStream(context.Context, remoteConnection, string) (io.ReadCloser, string, error) // 打开带 API Key 的远端 MJPEG 流。
}

// streamScreen 将远端 ABGI 原生屏幕共享逐块转发给当前团酱浏览器，不在中控重新截图或编码。
func (s *Service) streamScreen(c *gin.Context) {
	session := s.resolveScreenSession(c) // 图流必须依附仍在观看的页面，旧页面图片不能单独保活。
	if session == nil {
		return
	}
	sequence, err := strconv.ParseUint(c.Query("sequence"), 10, 64)
	if err != nil || sequence == 0 {
		writeAPIError(c, http.StatusBadRequest, "INVALID_SCREEN_SEQUENCE", "屏幕请求代次无效")
		return
	}
	profile := strings.TrimSpace(c.Query("profile")) // 读取用户选择的屏幕共享画质档位。
	if profile == "" {
		profile = "balanced" // 未指定时使用 screen.vue 默认的均衡档位。
	}
	switch profile { // 只允许远端屏幕共享已经支持的固定档位。
	case "smooth", "balanced", "clear", "hd":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "不支持的屏幕共享画质档位"}) // 防止任意参数影响远端资源。
		return
	}
	_, remote, err := s.resolveRemote(c.Request.Context(), c.Param("id")) // 后端解析节点并取得加密保存的远端密钥。
	if err != nil {
		writeServiceError(c, err) // 节点不存在、停用或密钥读取失败时返回统一错误。
		return
	}
	gateway, ok := s.gateway.(remoteScreenStreamGateway) // 保持旧测试网关兼容，不强制扩大 RemoteGateway 接口。
	if !ok {
		writeServiceError(c, badRemoteResponse("当前网关不支持屏幕共享", nil)) // 自定义旧网关未实现能力时明确提示。
		return
	}
	ctx, release, err := session.claim(c.Request.Context(), c.Param("id"), sequence) // 页面结束或节点换流都主动取消旧上游。
	if err != nil {
		writeAPIError(c, http.StatusConflict, "SCREEN_REQUEST_CLOSED", err.Error())
		return
	}
	defer release()
	stream, contentType, err := gateway.OpenScreenStream(ctx, remote, profile) // 图流仍原样转发，生命周期由页面会话和 HTTP 请求共同约束。
	if err != nil {
		writeServiceError(c, err) // 远端连接失败时在响应提交前返回结构化错误。
		return
	}
	stopClose := context.AfterFunc(ctx, func() { _ = stream.Close() }) // 即使上游停帧卡在 Read，也在页面结束时立即关闭。
	defer func() {
		stopClose()
		_ = stream.Close()
	}()
	c.Header("Content-Type", contentType)                                       // 保留远端 multipart 边界，让浏览器直接识别 MJPEG。
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0") // 禁止代理缓存屏幕共享画面。
	c.Header("Pragma", "no-cache")                                              // 兼容旧代理的实时流缓存控制。
	c.Header("Connection", "keep-alive")                                        // 保持当前浏览器共享连接。
	c.Header("X-Accel-Buffering", "no")                                         // 要求反向代理逐块转发，不等待缓冲区填满。
	responseWriter := http.ResponseWriter(c.Writer)
	for { // Gin 的 Flush 不返回底层错误，解包后才能发现浏览器已经断开。
		unwrapper, ok := responseWriter.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		responseWriter = unwrapper.Unwrap()
	}
	controller := http.NewResponseController(responseWriter)
	defer func() { _ = controller.SetWriteDeadline(time.Time{}) }() // 不把本次图流期限遗留给复用连接。
	buffer := make([]byte, 32<<10)                                  // 仅保留固定大小的转发缓冲，不缓存完整视频流。
	for {                                                           // 持续转发远端已经编码好的屏幕共享数据。
		if ctx.Err() != nil { // 页面会话关闭、换流或浏览器断开都停止读取远端。
			return
		}
		readSize, readErr := stream.Read(buffer) // 从远端读取下一段 multipart 数据。
		if ctx.Err() != nil {                    // 被停止的旧图流不再写出刚读取的数据。
			return
		}
		if readSize > 0 { // 允许一次读取同时返回数据和连接结束错误。
			if err := controller.SetWriteDeadline(time.Now().Add(teamScreenStreamWriteTimeout)); err != nil { // 保护慢浏览器不长期占用连接。
				return
			}
			if _, err := c.Writer.Write(buffer[:readSize]); err != nil { // 原样写回当前浏览器。
				return
			}
			if err := controller.Flush(); err != nil { // 立即刷新当前数据段，避免画面等待代理缓冲。
				return
			}
		}
		if readErr != nil { // 远端断开或浏览器取消时结束当前直通请求。
			return
		}
	}
}
