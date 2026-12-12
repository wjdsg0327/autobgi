package AutoMonday

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/autoMonday/records", getRecords)
}

func getRecords(context *gin.Context) {
	records, err := LoadRecords()
	if err == nil {
		context.JSON(http.StatusOK, records)
		return
	}

	if isRecordsDirectoryMissing(err) {
		context.JSON(http.StatusNotFound, gin.H{
			"error":   "auto_monday_records_not_found",
			"message": "未找到全自动周一记录目录",
		})
		return
	}
	if isInvalidBetterGIAddress(err) {
		context.JSON(http.StatusInternalServerError, gin.H{
			"error":   "better_gi_address_invalid",
			"message": "BetterGI 地址未配置或不是绝对路径",
		})
		return
	}

	context.JSON(http.StatusInternalServerError, gin.H{
		"error":   "auto_monday_records_unavailable",
		"message": "读取全自动周一记录目录失败",
	})
}
