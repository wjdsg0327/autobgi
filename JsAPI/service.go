package JsAPI

import (
	"auto-bgi/autoLog"
	"auto-bgi/bgiupdate"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/tools"
	"github.com/gin-gonic/gin"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// QueryHistoryVersionService 查询脚本所有历史版本
func QueryHistoryVersionService(context *gin.Context) {

	jsName := context.Query("jsName")
	versions, err := QueryHistoryVersion(jsName)
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"success": true, "versions": versions})
}

// BgiRollbackHistoryVersionService bgi 版本回滚
func BgiRollbackHistoryVersionService(context *gin.Context) {

	type RollbackVersionRequest struct {
		Version string `json:"version"`
		JSName  string `json:"jsName"`
	}
	var request RollbackVersionRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	// 从回滚开始持有维护锁，避免托盘更新或重启打断安装文件替换。
	release, acquired := tools.TryBeginProgramMaintenance()
	if !acquired {
		context.JSON(http.StatusOK, gin.H{"success": false, "message": tools.ErrProgramMaintenanceBusy.Error()})
		return
	}
	restartScheduled := false
	defer func() {
		// 只有重启助手已接管时才将维护锁保留到旧进程退出。
		if !restartScheduled {
			release()
		}
	}()

	// 回滚事务自身继续串行保护历史包和安装目录。
	err := BgiRollbackHistoryVersion(request.JSName, request.Version)
	if err != nil {
		context.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}

	// 中文注释：历史列表返回的是版本后缀，兼容旧数据中的 .7z/.zip 后缀再写回当前版本。
	Version := strings.TrimSuffix(strings.TrimSuffix(request.Version, ".7z"), ".zip")

	config.BgiCfg.RunForVersion = Version
	// 中文注释：回滚后使用 ABGI 可执行文件目录解析绝对安装路径。
	if paths, resolveErr := bgiupdate.ResolvePaths(config.Cfg.BetterGIAddress, ""); resolveErr == nil {
		control.OpenSoftware(filepath.Join(paths.BetterGI, "BetterGI.exe"))
	} else {
		returnJSONError(context, resolveErr)
		return
	}

	// 给刚启动的 BetterGI 留出恢复时间，等待期间仍持有维护锁。
	time.Sleep(10 * time.Second)
	exit, err := tools.PrepareRestart("", tools.RestartHealthURL(), false)
	if err != nil {
		autoLog.Sugar.Errorf("BGI 已回滚，但未能安排 ABGI 重启: %v", err)
		context.JSON(http.StatusOK, gin.H{"success": false, "message": "BGI 已回滚，但未能安排 ABGI 重启: " + err.Error()})
		return
	}

	// 先把回滚结果发送给网页，再由已就绪的重启助手接管旧进程。
	restartScheduled = true
	context.JSON(http.StatusOK, gin.H{"success": true, "message": "回滚成功"})
	context.Writer.Flush()
	exit()
}

// returnJSONError 统一返回历史回滚启动阶段的路径错误。
func returnJSONError(context *gin.Context, err error) {
	context.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
}
