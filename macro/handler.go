package macro

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

var defaultService = NewService("macros", "")

// SetSourceAppVersion 设置写入宏 manifest 的 ABGI 版本。
func SetSourceAppVersion(version string) {
	defaultService.version = strings.TrimSpace(version)
}

// List 处理 GET /api/macro/list。
func List(c *gin.Context) {
	items, err := defaultService.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": items})
}

// Summaries 返回本地宏摘要，供其他后端模块复用。
func Summaries() ([]MacroSummary, error) {
	return defaultService.List()
}

// Run 按 ID、名称或 JSON 参数同步回放宏，供日志编排和定时任务调用。
func Run(value string) (Status, error) {
	return defaultService.Run(value)
}

// Detail 处理 GET /api/macro/detail/:id。
func Detail(c *gin.Context) {
	detail, err := defaultService.Detail(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": detail})
}

// StartRecord 处理 POST /api/macro/startRecord。
func StartRecord(c *gin.Context) {
	var req StartRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	status, err := defaultService.StartRecord(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error(), "data": status})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": status})
}

// StopRecord 处理 POST /api/macro/stopRecord。
func StopRecord(c *gin.Context) {
	summary, err := defaultService.StopRecord()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": summary})
}

// StatusHandler 处理 GET /api/macro/status。
func StatusHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": defaultService.Status()})
}

// Play 处理 POST /api/macro/play/:id，异步开始回放。
func Play(c *gin.Context) {
	var req PlayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	status, err := defaultService.Play(c.Param("id"), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error(), "data": status})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": status})
}

// StopPlay 处理 POST /api/macro/stopPlay。
func StopPlay(c *gin.Context) {
	if err := defaultService.StopPlay(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "已停止回放"})
}

// Delete 处理 DELETE /api/macro/:id。
func Delete(c *gin.Context) {
	if err := defaultService.Delete(c.Param("id")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "已删除"})
}

// Update 处理 PUT /api/macro/:id。
func Update(c *gin.Context) {
	var req UpdateMacroRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "参数格式错误: " + err.Error()})
		return
	}
	summary, err := defaultService.UpdateMetadata(c.Param("id"), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": summary})
}

// Export 处理 GET /api/macro/export/:id。
func Export(c *gin.Context) {
	id := c.Param("id")
	filename, err := defaultService.PackageFileName(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	if err := defaultService.Export(id, c.Writer); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
}

// Import 处理 POST /api/macro/import。
func Import(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "缺少宏包文件"})
		return
	}
	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	defer src.Close()
	path, err := defaultService.SaveUpload(src, file.Filename)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	defer os.Remove(path)
	summary, err := defaultService.Import(path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": summary})
}

// Preview 处理 GET /api/macro/preview/:id。
func Preview(c *gin.Context) {
	path, err := defaultService.PreviewPath(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "预览不存在"})
		return
	}
	c.File(path)
}
