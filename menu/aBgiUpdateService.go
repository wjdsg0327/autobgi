package menu

import (
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/tools"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"os" // 将服务进程标识用于助手健康检查。
	"strings"
)

func GetCurrentVersion(c *gin.Context) {

	//去除空格，\r\n
	Version := strings.TrimSpace(CurrentVersion)

	c.Header("Cache-Control", "no-store")                                                                 // 防止缓存把旧实例误判为新服务。
	c.JSON(http.StatusOK, gin.H{"version": Version, "pid": os.Getpid(), "instanceId": restartInstanceID}) // 同版本重启也能验证实例已经更换。

}

// 获取最新版本
func GetLastVersion(c *gin.Context) {
	version, err := GetVersion()
	if err != nil {
		autoLog.Sugar.Error(err.Error())
		c.JSON(http.StatusBadGateway, gin.H{"version": strings.TrimSpace(CurrentVersion), "msg": "获取版本失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"version": version, "msg": "获取版本成功"})

}

// prepareABGIUpdate 为网页、托盘和定时任务执行更新，并返回助手就绪后的退出动作。
func prepareABGIUpdate() (UpdateResult, func(), error) {
	// 版本检查、程序替换与重启交接共用一次维护占用，防止其他入口同时操作。
	release, acquired := tools.TryBeginProgramMaintenance()
	if !acquired {
		return UpdateResult{}, nil, tools.ErrProgramMaintenanceBusy
	}
	result, err := UpdateWithResult()
	if err != nil {
		// 已是最新版和下载失败都保留当前进程，允许继续维护。
		release()
		return result, nil, err
	}

	// 助手只使用本次更新的备份，成功接管后保持维护占用直到旧进程退出。
	exit, err := tools.PrepareRestartWithBackup(result.TargetVersion, tools.RestartHealthURL(), true, result.OldExecutablePath)
	if err != nil {
		release()
		return result, nil, fmt.Errorf("更新已写入，但未安排重启: %w", err)
	}
	return result, exit, nil
}

// UpdateABgi 向网页反馈更新结果，响应发送后才安排旧进程退出。
func UpdateABgi(c *gin.Context) {
	updateResult, exit, err := prepareABGIUpdate()
	if errors.Is(err, tools.ErrProgramMaintenanceBusy) {
		// 提示其他入口已占用维护操作。
		c.JSON(http.StatusConflict, gin.H{"success": false, "msg": err.Error()})
		return
	}
	if err != nil {
		// 保留网页用来区分写入失败和写入后无法重启的响应字段。
		autoLog.Sugar.Error(err.Error())
		if updateResult.OldExecutablePath != "" {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "restartScheduled": false, "targetVersion": updateResult.TargetVersion, "msg": err.Error()})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "msg": "更新失败: " + err.Error()})
		}
		return
	}

	// 更新编号、实例和目标版本供网页识别本次重启。
	updateID := uuid.NewString()
	c.JSON(http.StatusAccepted, gin.H{
		"success":          true,
		"restartScheduled": true,
		"updateId":         updateID,
		"instanceId":       restartInstanceID, // 前端据此排除旧实例响应。
		"targetVersion":    updateResult.TargetVersion,
		"msg":              "更新成功，ABGI 正在自动重启",
	})
	c.Writer.Flush()
	exit() // HTTP 响应已发送后才安排退出。

}

// GetBgiVersion 获取当前bgi版本和最新的bgi版本
func GetBgiVersion(c *gin.Context) {
	// 查询结果携带本次仓库快照，前端据此丢弃切换之前的迟到响应。
	c.Header("Cache-Control", "no-store")
	versionInfo, err := bgiStatus.GetBgiUpdateInfo()
	if err != nil || strings.TrimSpace(versionInfo.Version) == "" { // 查询失败或版本为空时不向前端返回可更新假象。
		if err != nil { // 保留上游失败原因，帮助用户修正仓库或稍后重试。
			autoLog.Sugar.Error(err.Error()) // 记录查询失败原因。
		} // 结束错误日志处理。
		failure := "获取版本失败"
		if err != nil {
			failure += ": " + err.Error()
		}
		c.JSON(http.StatusBadGateway, gin.H{"msg": failure, "message": failure}) // 使用统一的上游错误状态。
		return                                                                   // 结束失败响应。
	} // 结束版本有效性检查。

	latestVersion := versionInfo.Version                 // 保存与下载附件绑定的版本号。
	autoLog.Sugar.Infof("最新的 bgi 版本: %s", latestVersion) // 记录当前渠道实际选择的发布版本。
	c.JSON(http.StatusOK, gin.H{
		"currentVersion": config.BgiCfg.RunForVersion,
		"lastVersion":    latestVersion,
		"repository":     versionInfo.Repository,                                                   // 将显示版本与目标仓库绑定。
		"canUpdate":      bgiStatus.HasNewerBGIVersion(config.BgiCfg.RunForVersion, latestVersion), // 公版和茶包版统一使用规范化版本比较。
		"msg":            "获取版本成功",
	}) // 返回版本检查结果。
} // 结束 BGI 版本查询。
