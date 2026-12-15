package genshinservice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"auto-bgi/genshin/maintenance"
	"github.com/gin-gonic/gin"
)

type CheckFunc func(context.Context, Request) (any, error)

// RegisterRoutes must be called on the authenticated API group.
func RegisterRoutes(api *gin.RouterGroup, service *Service, defaults func() Request, check CheckFunc) {
	group := api.Group("/genshinUpdate")
	group.GET("/status", func(c *gin.Context) {
		task := service.Status()
		if task.Status == "idle" && defaults != nil {
			task.Request = defaults()
			if guard, ok := service.engine.(interface{ RecoveryRequired(Request) bool }); ok {
				task.RecoveryRequired = guard.RecoveryRequired(task.Request)
			}
		}
		respondTask(c, http.StatusOK, task)
	})
	group.POST("/start", func(c *gin.Context) {
		req, err := readRequest(c, defaults)
		if err != nil {
			respondError(c, http.StatusBadRequest, err)
			return
		}
		// 只有显式预下载请求可以走低优先级入口。
		var task Task
		switch req.Action {
		case "", ActionUpdate:
			task, err = service.Start(req)
		case ActionPreload:
			task, err = service.StartPreload(req)
		default:
			respondError(c, http.StatusBadRequest, errors.New("不支持的更新操作: "+req.Action))
			return
		}
		if err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, ErrBusy) || errors.Is(err, maintenance.ErrBusy) {
				code = http.StatusConflict
			}
			respondError(c, code, err)
			return
		}
		respondTask(c, http.StatusAccepted, task)
	})
	stop := func(c *gin.Context) {
		// 兼容无请求体的旧客户端，指定任务时仅取消对应运行。
		var body struct {
			TaskID *string `json:"taskId"`
		}
		if err := decodeBody(c, &body); err != nil {
			respondError(c, http.StatusBadRequest, err)
			return
		}
		task, err := service.cancelTask(body.TaskID)
		if err != nil {
			respondError(c, http.StatusConflict, err)
			return
		}
		respondTask(c, http.StatusAccepted, task)
	}
	group.POST("/stop", stop)
	group.POST("/cancel", stop)
	checkHandler := func(c *gin.Context) {
		req, err := readRequest(c, defaults)
		if err != nil {
			respondError(c, http.StatusBadRequest, err)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
		defer cancel()
		result, err := check(ctx, req)
		if err != nil {
			if guard, ok := service.engine.(interface{ RecoveryRequired(Request) bool }); ok {
				c.JSON(http.StatusBadGateway, gin.H{"status": "error", "error": err.Error(), "message": err.Error(), "recoveryRequired": guard.RecoveryRequired(req)})
			} else {
				respondError(c, http.StatusBadGateway, err)
			}
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": result})
	}
	group.GET("/check", checkHandler)
	group.POST("/check", checkHandler)
}

// 所有可选请求体共用大小限制、字段检查与单个 JSON 对象约束。
func decodeBody(c *gin.Context, target any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil && err != io.EOF {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			err = errors.New("请求只能包含一个 JSON 对象")
		}
		return err
	}
	return nil
}

// 解析安装路径并补齐默认配置。
func readRequest(c *gin.Context, defaults func() Request) (Request, error) {
	var req Request
	if err := decodeBody(c, &req); err != nil {
		return req, err
	}
	if c.Request.Method == http.MethodGet {
		req.InstallPath = c.Query("installPath")
		req.GameDir = c.Query("gameDir")
		req.GameExe = c.Query("gameExe")
		req.Region = c.Query("region")
	}
	req.InstallPath = strings.Trim(strings.TrimSpace(req.InstallPath), `"`)
	if req.InstallPath != "" {
		if req.GameDir != "" || req.GameExe != "" {
			return req, errors.New("installPath 与 gameDir/gameExe 不能同时指定")
		}
		if strings.EqualFold(filepath.Ext(req.InstallPath), ".exe") {
			req.GameExe = req.InstallPath
		} else {
			req.GameDir = req.InstallPath
		}
	}
	req.GameDir = strings.TrimSpace(req.GameDir)
	req.GameExe = strings.TrimSpace(req.GameExe)
	req.Region = strings.ToLower(strings.TrimSpace(req.Region))
	if req.GameDir == "" && req.GameExe == "" && defaults != nil {
		fallback := defaults()
		req.GameDir, req.GameExe = fallback.GameDir, fallback.GameExe
		if req.Region == "" {
			req.Region = fallback.Region
		}
	}
	if req.GameDir == "" && req.GameExe == "" {
		return req, errors.New("请先在 BetterGI 中配置原神路径，或提交 gameDir/gameExe")
	}
	if req.Region != "" && req.Region != "cn" && req.Region != "global" && req.Region != "bilibili" {
		return req, errors.New("region 必须为 cn、global 或 bilibili")
	}
	return req, nil
}

func respondError(c *gin.Context, code int, err error) {
	c.JSON(code, gin.H{"status": "error", "error": err.Error(), "message": err.Error()})
}
