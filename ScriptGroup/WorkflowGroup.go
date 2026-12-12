package ScriptGroup

import (
	"auto-bgi/config"
	"auto-bgi/genshin/workflow"
	"errors"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// DeleteWorkflowGroup 将编排文件删除结果转换成与配置组设置相同的响应。
func DeleteWorkflowGroup(c *gin.Context) {
	err := workflow.DeleteGroup(config.Cfg.BetterGIAddress, c.Query("groupName"), c.Query("revision"))
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "msg": "配置组已删除"})
		return
	}
	// 区分名称、文件缺失、版本及引用冲突，便于前端保留草稿。
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, workflow.ErrName):
		status = http.StatusBadRequest
	case errors.Is(err, os.ErrNotExist):
		status = http.StatusNotFound
	case errors.Is(err, workflow.ErrInUse), errors.Is(err, workflow.ErrChanged):
		status = http.StatusConflict
	}
	writeGroupSettingsError(c, groupSettingsError(status, err.Error()))
}
