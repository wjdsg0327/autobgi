package CDCollectionManagement

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

func CDCollectionRead(context *gin.Context) {
	name := context.Query("name")
	read := ReadRecord(name)
	context.JSON(200, read)
}

func AllUserFile(context *gin.Context) {
	read := ReadAllUser()
	context.JSON(200, read)
}

func ReadPickup(context *gin.Context) {
	name := context.Query("name")
	read := ReadPickupRecord(name)
	context.JSON(200, read)

}

func MaterialRoutes(context *gin.Context) {
	name := context.Query("name")
	query := context.Query("material")
	exact := context.DefaultQuery("exact", "false") == "true"
	latestOnly := context.DefaultQuery("latestOnly", "true") == "true"

	read, err := AnalyzeMaterialRoutes(name, query, exact, latestOnly)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	context.JSON(http.StatusOK, read)
}

func BackpackMaterial(context *gin.Context) {
	folderName := strings.TrimSpace(context.Query("folderName"))
	if folderName == "" {
		context.JSON(http.StatusBadRequest, gin.H{"code": "invalid_folder_name", "message": "文件夹名称不能为空"})
		return
	}

	result, err := QueryBackpackMaterialCount(folderName)
	if err == nil {
		context.JSON(http.StatusOK, result)
		return
	}

	switch {
	case errors.Is(err, ErrMaterialNotFound):
		context.JSON(http.StatusNotFound, gin.H{"code": "material_not_found", "message": err.Error()})
	case errors.Is(err, ErrMaterialAmbiguous):
		context.JSON(http.StatusConflict, gin.H{"code": "material_ambiguous", "message": err.Error()})
	case errors.Is(err, ErrBackpackUnavailable):
		context.JSON(http.StatusBadGateway, gin.H{"code": "bag_unavailable", "message": "背包查询失败，请检查米游社 Cookie"})
	default:
		context.JSON(http.StatusInternalServerError, gin.H{"code": "backpack_material_error", "message": err.Error()})
	}
}

func CookingRecipes(context *gin.Context) {
	context.JSON(http.StatusOK, GetCookingRecipeCatalog())
}

type CreateFolderRequest struct {
	ParentPath string `json:"parentPath"`
	FolderName string `json:"folderName"`
}

// RenameFolderRequest 描述修改采集路线文件夹名称的请求参数。
type RenameFolderRequest struct {
	TargetPath string `json:"targetPath"`
	NewName    string `json:"newName"`
}

type CreateScriptRequest struct {
	ParentPath string `json:"parentPath"`
	ScriptPath string `json:"scriptPath"`
}

type DeleteNodeRequest struct {
	TargetPath string `json:"targetPath"`
}

// DeleteRoutesRequest 描述批量删除路线的请求。
type DeleteRoutesRequest struct {
	Paths []string `json:"paths"`
}

// ToggleRoutesRequest 描述批量禁用或恢复路线的请求。
type ToggleRoutesRequest struct {
	Paths    []string `json:"paths"`
	Disabled bool     `json:"disabled"`
}

type AddCookingRoutesRequest struct {
	RecipeName string `json:"recipeName"`
	Servings   int    `json:"servings"`
}

// ExportRoutes 导出筛选后的采集路线标准包。
func ExportRoutes(context *gin.Context) {
	var req ExportRoutesRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": "参数格式错误", "error": err.Error()})
		return
	}

	tempPath, downloadName, err := CreateRoutePackage(req)
	if err != nil {
		writeRoutePackageError(context, err)
		return
	}
	defer os.Remove(tempPath)

	file, err := os.Open(tempPath)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"code": "route_package_error", "message": "读取导出压缩包失败"})
		return
	}
	defer file.Close()
	fileInfo, err := file.Stat()
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"code": "route_package_error", "message": "读取导出压缩包信息失败"})
		return
	}

	context.Header("Content-Disposition", routePackageContentDisposition(downloadName))
	context.DataFromReader(http.StatusOK, fileInfo.Size(), "application/zip", file, nil)
}

// ImportRoutes 将标准路线包导入指定的采集路线目录。
func ImportRoutes(context *gin.Context) {
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, routePackageMaxArchiveSize+(1<<20))
	upload, err := context.FormFile("file")
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			context.JSON(http.StatusRequestEntityTooLarge, gin.H{"code": "archive_too_large", "message": "压缩包不能超过 50MB"})
			return
		}
		context.JSON(http.StatusBadRequest, gin.H{"code": "invalid_package", "message": "请选择不超过 50MB 的 ZIP 路线包", "error": err.Error()})
		return
	}
	if context.Request.MultipartForm != nil {
		defer context.Request.MultipartForm.RemoveAll()
	}

	result, err := ImportRoutePackage(upload, context.PostForm("targetPath"))
	if err != nil {
		writeRoutePackageError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{
		"message":       "路线包导入完成",
		"targetPath":    result.TargetPath,
		"importedCount": result.Imported,
		"skippedCount":  result.Skipped,
		"importedFiles": result.Files,
		"skippedFiles":  result.SkippedFiles,
	})
}

func writeRoutePackageError(context *gin.Context, err error) {
	status, code, message := routePackageHTTPError(err)
	context.JSON(status, gin.H{"code": code, "message": message, "error": err.Error()})
}

func AddCookingRoutes(context *gin.Context) {
	var req AddCookingRoutesRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
		return
	}

	result, err := AddCookingPathingScripts(req.RecipeName, req.Servings)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	context.JSON(http.StatusOK, result)
}

func CreateFolder(context *gin.Context) {
	var req CreateFolderRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
		return
	}

	targetPath, err := CreatePathingFolder(req.ParentPath, req.FolderName)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"message": "创建成功",
		"path":    targetPath,
	})
}

// RenameFolder 修改采集路线目录中的文件夹名称。
func RenameFolder(context *gin.Context) {
	var req RenameFolderRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
		return
	}

	targetPath, err := RenamePathingFolder(req.TargetPath, req.NewName)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"message": "修改成功",
		"path":    targetPath,
	})
}

// CreateScript 新增路线
func CreateScript(context *gin.Context) {
	var req CreateScriptRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
		return
	}

	targetPath, err := AddPathingScript(req.ParentPath, req.ScriptPath)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"message": "新增成功",
		"path":    targetPath,
	})
}

func DeleteNode(context *gin.Context) {
	var req DeleteNodeRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
		return
	}

	targetPath, err := DeletePathingNode(req.TargetPath)
	if err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	context.JSON(http.StatusOK, gin.H{
		"message": "删除成功",
		"path":    targetPath,
	})
}

// DeleteRoutesHandler 批量删除路线文件；每条路线独立处理并返回失败明细。
func DeleteRoutesHandler(context *gin.Context) {
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, maxRouteDeleteBodySize)
	var req DeleteRoutesRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			context.JSON(http.StatusRequestEntityTooLarge, gin.H{"code": "request_too_large", "message": "路线删除请求不能超过2MB"})
			return
		}
		context.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": "参数格式错误", "error": err.Error()})
		return
	}
	if len(req.Paths) == 0 {
		context.JSON(http.StatusBadRequest, gin.H{"code": "empty_paths", "message": "请选择至少一条路线"})
		return
	}
	if len(req.Paths) > maxRouteDeletePaths {
		context.JSON(http.StatusBadRequest, gin.H{"code": "too_many_paths", "message": "单次最多删除5000条路线"})
		return
	}

	result := DeleteRoutes(req.Paths)
	// 请求格式合法时始终返回逐项结果，单条路径失败不应被 HTTP 状态码吞掉。
	context.JSON(http.StatusOK, result)
}

// ToggleRoutesHandler 批量切换路线文件名后缀；每条路线独立处理并返回失败明细。
func ToggleRoutesHandler(context *gin.Context) {
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, maxRouteToggleBodySize)
	var req ToggleRoutesRequest
	if err := context.ShouldBindJSON(&req); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			context.JSON(http.StatusRequestEntityTooLarge, gin.H{"code": "request_too_large", "message": "路线状态请求不能超过2MB"})
			return
		}
		context.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": "参数格式错误", "error": err.Error()})
		return
	}
	if len(req.Paths) == 0 {
		context.JSON(http.StatusBadRequest, gin.H{"code": "empty_paths", "message": "请选择至少一条路线"})
		return
	}
	if len(req.Paths) > maxRouteTogglePaths {
		context.JSON(http.StatusBadRequest, gin.H{"code": "too_many_paths", "message": "单次最多处理5000条路线"})
		return
	}

	result := ToggleRoutes(req.Paths, req.Disabled)
	// 请求格式合法时始终返回逐项结果，单条路径失败不应被 HTTP 状态码吞掉。
	context.JSON(http.StatusOK, result)
}

// ResetCooldownRequest 指定需要清除冷却时间的账户和路线。
type ResetCooldownRequest struct { // 使用现有账户名称及路线绝对路径。
	Name  string   `json:"name"`  // 只修改当前选中的采集账户。
	Paths []string `json:"paths"` // 文件夹由前端递归展开为路线列表。
} // 结束重置请求定义。

// ResetCooldownHandler 重置指定路线的冷却时间并返回逐项处理结果。
func ResetCooldownHandler(context *gin.Context) { // 沿用批量路线操作的请求大小和数量限制。
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, maxRouteToggleBodySize) // 限制请求体为两兆字节。
	var req ResetCooldownRequest                                                                             // 接收目标账户和路线列表。
	if err := context.ShouldBindJSON(&req); err != nil {                                                     // 拒绝无法解析的请求。
		var maxBytesError *http.MaxBytesError // 判断请求是否超出大小限制。
		if errors.As(err, &maxBytesError) {   // 为过大的请求返回明确状态。
			context.JSON(http.StatusRequestEntityTooLarge, gin.H{"code": "request_too_large", "message": "CD重置请求不能超过2MB"}) // 返回大小限制说明。
			return                                                                                                         // 不再处理过大的请求。
		} // 结束大小限制判断。
		context.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": "参数格式错误"}) // 返回格式错误而不暴露内部信息。
		return                                                                                     // 不再处理无效请求。
	} // 结束请求解析。
	if len(req.Paths) == 0 { // 至少需要一条目标路线。
		context.JSON(http.StatusBadRequest, gin.H{"code": "empty_paths", "message": "请选择至少一条路线"}) // 返回空选择说明。
		return                                                                                    // 不执行空请求。
	} // 结束空列表校验。
	if len(req.Paths) > maxRouteTogglePaths { // 限制单次处理的路线数。
		context.JSON(http.StatusBadRequest, gin.H{"code": "too_many_paths", "message": "单次最多重置5000条路线"}) // 返回数量限制说明。
		return                                                                                           // 不执行超量请求。
	} // 结束数量校验。
	result, err := ResetRouteCooldown(req.Name, req.Paths) // 只修改指定账户中匹配路线的冷却时间。
	if err != nil {                                        // 记录文件或账户错误会阻止整次写入。
		status, code, message := routeCooldownHTTPError(err)          // 将业务错误映射为稳定的接口响应。
		context.JSON(status, gin.H{"code": code, "message": message}) // 返回错误状态和用户可读说明。
		return                                                        // 不返回未落盘的成功结果。
	} // 结束请求级错误处理。
	context.JSON(http.StatusOK, result) // 返回成功、跳过和逐路径失败明细。
} // 结束重置处理器。
