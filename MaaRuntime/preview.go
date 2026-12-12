package MaaRuntime

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"net/http"
	"strconv"
	"strings"

	"auto-bgi/config"
	"github.com/gin-gonic/gin"
)

// targetPreviewRequest 在不改变当前 Tasker 的前提下描述一次编辑期窗口预览。
type targetPreviewRequest struct {
	acquireWindowParam
	WindowHandle string `json:"windowHandle,omitempty"`
	WindowPID    uint32 `json:"windowPID,omitempty"`
}

// TargetPreviewHandler 临时连接目标窗口并截图，运行期间拒绝以避免与 Pipeline 抢占桌面输入。
func TargetPreviewHandler(c *gin.Context) {
	var req targetPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	if !DefaultService.runMu.TryLock() {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "Maa 任务或目标准备中，暂不能预览窗口"})
		return
	}
	defer DefaultService.runMu.Unlock()
	DefaultService.mu.Lock()
	running := DefaultService.runPreparing || (DefaultService.tasker != nil && DefaultService.tasker.Running())
	DefaultService.mu.Unlock()
	if running {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "Maa 任务运行中，暂不能预览窗口"})
		return
	}
	if err := ensureFramework(config.Cfg.Maa); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	param, err := decodeAcquireWindowParamValue(req.acquireWindowParam)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "预览窗口参数不可用: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.WindowHandle) != "" {
		value, parseErr := strconv.ParseUint(strings.TrimSpace(req.WindowHandle), 0, 64)
		if parseErr != nil || value == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "窗口句柄格式无效"})
			return
		}
		param.ExpectedHandle = uintptr(value)
	}
	param.ExpectedPID = req.WindowPID
	// 预览启用自动启动时允许目标程序重启后更换 PID。
	if param.StartIfMissing && param.Launch != nil {
		param.ExpectedPID = 0
	}
	candidate, err := DefaultService.waitForWindowCandidate(param)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	controller, err := newConnectedWin32Controller(candidate.Window.Handle)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	defer inactiveAndDestroyController(controller)
	if !focusConnectedWin32Controller(controller, candidate.Window.Handle) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "目标窗口激活失败"})
		return
	}
	if !controller.PostScreencap().Wait().Success() {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "目标窗口截图失败"})
		return
	}
	img, err := controller.CacheImage()
	if err != nil || img == nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "读取目标窗口截图失败"})
		return
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "编码目标窗口截图失败"})
		return
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	bounds := img.Bounds()
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{"mimeType": "image/png", "base64": encoded, "dataUrl": "data:image/png;base64," + encoded, "width": bounds.Dx(), "height": bounds.Dy(), "window": gin.H{"handle": formatDesktopWindowHandle(candidate.Window.Handle), "windowName": candidate.Window.WindowName, "className": candidate.Window.ClassName, "pid": candidate.Process.PID, "processName": candidate.Process.ProcessName}}})
}
