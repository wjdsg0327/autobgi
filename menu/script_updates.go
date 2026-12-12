package menu

import (
	"auto-bgi/warehouse"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
)

// registerScriptUpdateRoutes 在已有鉴权组内提供近期提交查询，打开详情时才读取远程仓库。
func registerScriptUpdateRoutes(routes *gin.RouterGroup) {
	routes.GET("/changes", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		name := c.Query("jsName")
		// 按仓库查询的名称约束拒绝无效参数，避免参数错误触发远程请求。
		if strings.TrimSpace(name) == "" || name != strings.TrimSpace(name) || len([]rune(name)) > 160 ||
			strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "脚本名称不合法"})
			return
		}
		// 近期提交只获取最近两条，调用方传入更大数量时也限制为两条。
		limit := 2
		if raw := c.Query("limit"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 {
				c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "提交数量必须为正整数"})
				return
			}
			limit = min(value, 2)
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
		defer cancel()
		data, err := warehouse.ListScriptRepositoryChanges(ctx, name, limit)
		writeScriptUpdateResponse(c, data, err)
	})
}

// writeScriptUpdateResponse 禁用浏览器缓存，统一返回近期提交和查询错误。
func writeScriptUpdateResponse(c *gin.Context, data any, err error) {
	c.Header("Cache-Control", "no-store")
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data})
		return
	}
	status := http.StatusInternalServerError
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		status = http.StatusRequestTimeout
	}
	c.JSON(status, gin.H{"status": "error", "msg": err.Error()})
}
