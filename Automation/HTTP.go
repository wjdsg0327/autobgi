package Automation

import (
	"auto-bgi/CDCollectionManagement"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// RouteFolderToggleRequest 描述按服务端文件夹标识批量切换路线的请求。
type RouteFolderToggleRequest struct {
	FolderID string `json:"folderId"`
	Disabled bool   `json:"disabled"`
}

// RegisterRoutes 注册自动化编辑器需要的目录接口。
// 规则 CRUD 和执行接口由上层自动化服务单独注册，避免目录读取依赖调度器生命周期。
func RegisterRoutes(router *gin.RouterGroup) {
	automation := router.Group("/automation")
	automation.GET("/catalog", catalogHandler)
	automation.GET("/materials", inventoryMaterialsHandler)
	automation.GET("/routeFolders", routeFolderCatalogHandler)
	automation.POST("/routeFolders/toggle", routeFolderToggleHandler)
}

// catalogHandler 返回条件、动作、材料和配置目录，实时背包默认不主动联网。
func catalogHandler(context *gin.Context) {
	context.JSON(http.StatusOK, gin.H{"success": true, "data": buildCatalog(context.Query("includeLive") == "true", context.Query("includeMaterials") != "false")})
}

// routeFolderCatalogHandler 返回只包含服务端标识的采集文件夹目录。
func routeFolderCatalogHandler(context *gin.Context) {
	catalog, err := CDCollectionManagement.ListRouteFolderCatalog()
	if err != nil {
		context.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": catalog})
}

// routeFolderToggleHandler 执行递归路线启停并返回逐文件成功或失败明细。
func routeFolderToggleHandler(context *gin.Context) {
	// 限制自动化动作请求体，避免无意义的大 JSON 占用服务端内存。
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, 1<<20)
	var request RouteFolderToggleRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数格式错误"})
		return
	}
	request.FolderID = strings.TrimSpace(request.FolderID)
	if request.FolderID == "" {
		context.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "文件夹标识不能为空"})
		return
	}
	result, err := ToggleRouteFolder(request.FolderID, request.Disabled)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}
