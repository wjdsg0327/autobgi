package abgiObs

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"auto-bgi/autoLog"
	"auto-bgi/config"

	"github.com/gin-gonic/gin"
)

// nameRequest 复用于录制、回放和媒体接口的可选名称参数。
type nameRequest struct {
	Name string `json:"name"`
}

// sceneRequest 接收按名称切换节目场景的请求体。
type sceneRequest struct {
	SceneName string `json:"sceneName"`
}

// connectionTestRequest 仅用于临时连接测试，密码不会写入响应或日志。
type connectionTestRequest struct {
	Address  string `json:"address"`
	Password string `json:"password"`
}

// RegisterRoutes 在已有鉴权路由组下注册 OBS 查询、控制和媒体管理接口。
func RegisterRoutes(group *gin.RouterGroup) {
	var videoService VideoInfo

	group.GET("/Status", func(c *gin.Context) {
		status, err := GetStatus()
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, status)
	})
	group.GET("/Inventory", func(c *gin.Context) {
		inventory, err := GetInventory()
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, inventory)
	})
	group.POST("/TestConnection", func(c *gin.Context) {
		var req connectionTestRequest
		if err := bindOptionalJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		result, err := TestConnection(req.Address, req.Password)
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, result)
	})

	group.POST("/StartRecording", func(c *gin.Context) {
		if err := StartRecording(); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, "开始录制")
	})
	group.POST("/StopRecording", func(c *gin.Context) {
		var req nameRequest
		if err := bindOptionalJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if req.Name == "" {
			req.Name = c.Query("videoName")
		}
		result, err := DefaultManager.StopRecordingResult(req.Name)
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, result)
	})
	group.GET("/IsRecording", func(c *gin.Context) {
		status, err := GetRecordingStatus()
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, status)
	})
	group.POST("/PauseRecording", commandHandler(PauseRecording, "录制已暂停"))
	group.POST("/ResumeRecording", commandHandler(ResumeRecording, "录制已恢复"))
	group.POST("/SplitRecording", commandHandler(SplitRecording, "已开始新的录制分段"))
	group.POST("/CreateRecordChapter", func(c *gin.Context) {
		var req nameRequest
		if err := bindRequiredJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if err := CreateRecordChapter(req.Name); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, "章节标记已添加")
	})

	group.POST("/StartReplayBuffer", commandHandler(StartReplayBuffer, "回放缓冲已启动"))
	group.POST("/StopReplayBuffer", commandHandler(StopReplayBuffer, "回放缓冲已停止"))
	group.GET("/GetReplayBufferStatus", func(c *gin.Context) {
		status, err := GetReplayBufferStatus()
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, status)
	})
	group.POST("/SaveReplayBuffer", func(c *gin.Context) {
		var req nameRequest
		if err := bindOptionalJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if req.Name == "" {
			req.Name = "手动保存"
		}
		result, err := SaveReplayBufferFile(req.Name)
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, result)
	})

	startStreamHandler := commandHandler(StartStream, "推流已启动")
	group.POST("/StartStream", startStreamHandler)
	group.GET("/StartStream", startStreamHandler)
	group.POST("/StopStream", commandHandler(StopStream, "推流已停止"))
	group.GET("/GetStreamStatus", func(c *gin.Context) {
		status, err := GetStreamStatus()
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, status)
	})

	group.POST("/SetProgramScene", func(c *gin.Context) {
		var req sceneRequest
		if err := bindRequiredJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if err := SetProgramScene(req.SceneName); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, "场景已切换")
	})
	group.POST("/SetSceneItemEnabled", func(c *gin.Context) {
		var req struct {
			SceneName   string `json:"sceneName"`
			SceneItemID int    `json:"sceneItemId"`
			Enabled     *bool  `json:"enabled"`
		}
		if err := bindRequiredJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if req.Enabled == nil {
			respondError(c, errors.Join(ErrInvalidArgument, errors.New("enabled 必填")))
			return
		}
		if err := SetSceneItemEnabled(SceneItemEnabledRequest{SceneName: req.SceneName, SceneItemID: req.SceneItemID, Enabled: *req.Enabled}); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, "来源显示状态已更新")
	})
	group.POST("/SetInputMute", func(c *gin.Context) {
		var req struct {
			InputName string `json:"inputName"`
			Muted     *bool  `json:"muted"`
		}
		if err := bindRequiredJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if req.Muted == nil {
			respondError(c, errors.Join(ErrInvalidArgument, errors.New("muted 必填")))
			return
		}
		if err := SetInputMute(InputMuteRequest{InputName: req.InputName, Muted: *req.Muted}); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, "输入静音状态已更新")
	})
	group.POST("/SetInputVolume", func(c *gin.Context) {
		var req struct {
			InputName     string   `json:"inputName"`
			VolumePercent *float64 `json:"volumePercent"`
		}
		if err := bindRequiredJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if req.VolumePercent == nil {
			respondError(c, errors.Join(ErrInvalidArgument, errors.New("volumePercent 必填")))
			return
		}
		if err := SetInputVolume(InputVolumeRequest{InputName: req.InputName, VolumePercent: *req.VolumePercent}); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, "输入音量已更新")
	})
	group.POST("/SaveSourceScreenshot", func(c *gin.Context) {
		var req SourceScreenshotRequest
		if err := bindRequiredJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		path, err := SaveSourceScreenshot(req)
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, gin.H{"path": path})
	})

	group.GET("/GetVideoInfo", func(c *gin.Context) {
		videos, err := videoService.GetAllRecordingsInfo(config.Cfg.ScreenRecord.ObsSavePath)
		if err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, videos)
	})
	group.POST("/DeleteVideo", func(c *gin.Context) {
		var req nameRequest
		if err := bindOptionalJSON(c, &req); err != nil {
			respondError(c, err)
			return
		}
		if req.Name == "" {
			req.Name = c.Query("videoName")
		}
		if err := videoService.DeleteVideo(req.Name); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, "删除成功")
	})
	group.POST("/DeleteAllVideo", videoService.DeleteAllVideo)
}

// commandHandler 统一无参数控制命令的成功和失败响应格式。
func commandHandler(command func() error, successMessage string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := command(); err != nil {
			respondError(c, err)
			return
		}
		respondOK(c, successMessage)
	}
}

// bindRequiredJSON 对必须提交 JSON 的控制接口统一返回参数错误。
func bindRequiredJSON(c *gin.Context, target any) error {
	if err := json.NewDecoder(c.Request.Body).Decode(target); err != nil {
		return fmtInvalidJSON(err)
	}
	return nil
}

// bindOptionalJSON 兼容旧接口的空请求体，同时允许新版客户端提交 JSON 参数。
func bindOptionalJSON(c *gin.Context, target any) error {
	if c.Request.Body == nil || c.Request.ContentLength == 0 {
		return nil
	}
	err := json.NewDecoder(c.Request.Body).Decode(target)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return fmtInvalidJSON(err)
	}
	return nil
}

// fmtInvalidJSON 保留解码原因，同时挂接稳定的 ErrInvalidArgument 类别。
func fmtInvalidJSON(err error) error {
	return errors.Join(ErrInvalidArgument, errors.New("请求 JSON 格式错误: "+err.Error()))
}

// respondOK 保持旧前端依赖的 {status, msg} 成功包络。
func respondOK(c *gin.Context, message any) {
	c.JSON(http.StatusOK, gin.H{"status": "success", "msg": message})
}

// respondError 根据稳定错误类别映射 HTTP 状态码，不依赖 goobs 的错误文本。
func respondError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrInvalidArgument):
		status = http.StatusBadRequest
	case errors.Is(err, ErrOBSUnavailable):
		status = http.StatusServiceUnavailable
	case errors.Is(err, ErrUnsupported):
		status = http.StatusUnprocessableEntity
	case errors.Is(err, ErrConflict):
		status = http.StatusConflict
	}
	message := sanitizeOBSMessage(strings.TrimSpace(err.Error()))
	if autoLog.Sugar != nil {
		// 只记录请求位置和脱敏后的原因，便于排查控制命令失败且不会泄露 OBS 密码。
		autoLog.Sugar.Warnf("OBS 接口请求失败: method=%s path=%s status=%d reason=%s", c.Request.Method, c.FullPath(), status, message)
	}
	c.JSON(status, gin.H{"status": "error", "msg": message})
}

// sanitizeOBSMessage 在返回前再次移除当前配置密码，防止 SDK 错误意外携带敏感值。
func sanitizeOBSMessage(message string) string {
	password := currentConnectionConfig().Password
	if password != "" {
		message = strings.ReplaceAll(message, password, "[已隐藏]")
	}
	return message
}
