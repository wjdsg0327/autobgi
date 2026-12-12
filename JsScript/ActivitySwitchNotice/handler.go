package ActivitySwitchNotice

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes 注册 ActivitySwitchNotice 的认证接口。
func RegisterRoutes(api *gin.RouterGroup) {
	group := api.Group("/activitySwitchNotice")
	group.Use(func(context *gin.Context) {
		// 识别结果是脚本最近一次运行状态，禁止浏览器缓存旧快照。
		context.Header("Cache-Control", "no-store")
		context.Next()
	})
	group.GET("/records", getRecords)
}

// getRecords 返回脚本最近一次识别快照，供背包统计页面展示。
func getRecords(context *gin.Context) {
	records, err := LoadRecords()
	if err == nil {
		context.JSON(http.StatusOK, records)
		return
	}

	if IsInvalidBetterGIAddress(err) {
		context.JSON(http.StatusInternalServerError, gin.H{
			"error":   "better_gi_address_invalid",
			"message": "BetterGI 地址未配置或不是绝对路径",
		})
		return
	}
	if IsResultNotFound(err) {
		context.JSON(http.StatusNotFound, gin.H{
			"error":   "activity_switch_notice_result_not_found",
			"message": "尚未找到 ActivitySwitchNotice 的识别结果，请先运行一次脚本",
		})
		return
	}

	context.JSON(http.StatusInternalServerError, gin.H{
		"error":   "activity_switch_notice_result_unavailable",
		"message": "读取 ActivitySwitchNotice 识别结果失败",
	})
}
