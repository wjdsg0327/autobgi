package menu

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"auto-bgi/bgiStatus"

	"github.com/gin-gonic/gin"
)

type continueOneLongFunc func(string) (bgiStatus.OneDragonResumeTarget, error)
type oneLongGroupProgressFunc func(string) (bgiStatus.OneDragonGroupProgress, error)

func startOneLongHandler(start func(string) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		var name string
		if err := c.ShouldBindJSON(&name); err != nil || strings.TrimSpace(name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status": "error",
				"code":   "ONE_DRAGON_NAME_REQUIRED",
				"error":  "缺少参数 name",
			})
			return
		}

		if err := start(name); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status": "error",
				"code":   "ONE_DRAGON_START_FAILED",
				"error":  err.Error(),
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{"status": "success", "msg": "启动成功"})
	}
}

func continueOneLongHandler(continueOneLong continueOneLongFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request struct {
			Name string `json:"name"`
		}
		if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status": "error",
				"code":   "ONE_DRAGON_NAME_REQUIRED",
				"error":  "缺少参数 name",
			})
			return
		}

		target, err := continueOneLong(request.Name)
		if err != nil {
			status := http.StatusInternalServerError
			code := "ONE_DRAGON_START_FAILED"
			switch {
			case errors.Is(err, bgiStatus.ErrOneDragonResumeNotSet):
				status, code = http.StatusUnprocessableEntity, "ONE_DRAGON_RESUME_NOT_SET"
			case errors.Is(err, bgiStatus.ErrOneDragonResumeTaskMissing):
				status, code = http.StatusUnprocessableEntity, "ONE_DRAGON_RESUME_TASK_NOT_FOUND"
			case errors.Is(err, bgiStatus.ErrOneDragonResumeTaskDisabled):
				status, code = http.StatusUnprocessableEntity, "ONE_DRAGON_RESUME_TASK_DISABLED"
			case errors.Is(err, bgiStatus.ErrOneDragonNotFound):
				status, code = http.StatusNotFound, "ONE_DRAGON_NOT_FOUND"
			case errors.Is(err, bgiStatus.ErrOneDragonUnsupported):
				status, code = http.StatusConflict, "ONE_DRAGON_FORMAT_UNSUPPORTED"
			case errors.Is(err, bgiStatus.ErrOneDragonInvalid):
				status, code = http.StatusUnprocessableEntity, "ONE_DRAGON_CONFIG_INVALID"
			}
			c.JSON(status, gin.H{"status": "error", "code": code, "error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":       "success",
			"msg":          fmt.Sprintf("从「%s」继续 %s", target.NextTaskName, target.ConfigName),
			"configName":   target.ConfigName,
			"nextTaskId":   target.NextTaskID,
			"nextTaskName": target.NextTaskName,
		})
	}
}

// oneLongGroupProgressHandler 将日志分析结果转换为首页使用的 HTTP 响应。
func oneLongGroupProgressHandler(groupProgress oneLongGroupProgressFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := strings.TrimSpace(c.Query("name"))
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status": "error",
				"code":   "ONE_DRAGON_NAME_REQUIRED",
				"error":  "缺少参数 name",
			})
			return
		}

		progress, err := groupProgress(name)
		if err != nil {
			status := http.StatusInternalServerError
			code := "ONE_DRAGON_PROGRESS_FAILED"
			switch {
			case errors.Is(err, bgiStatus.ErrOneDragonNotFound):
				status, code = http.StatusNotFound, "ONE_DRAGON_NOT_FOUND"
			case errors.Is(err, bgiStatus.ErrOneDragonUnsupported):
				status, code = http.StatusConflict, "ONE_DRAGON_FORMAT_UNSUPPORTED"
			case errors.Is(err, bgiStatus.ErrOneDragonInvalid):
				status, code = http.StatusUnprocessableEntity, "ONE_DRAGON_CONFIG_INVALID"
			}
			c.JSON(status, gin.H{"status": "error", "code": code, "error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{"status": "success", "data": progress})
	}
}
