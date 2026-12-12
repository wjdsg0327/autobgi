package menu

import (
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/backupmanager"
	"auto-bgi/config"
	"auto-bgi/webdavbackup"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// backupConfigMu 串行保护备份设置写入，避免并发请求相互覆盖。
var backupConfigMu sync.Mutex

// backupSettingsResponse 是前端可见的备份设置，密码始终不回显。
type backupSettingsResponse struct {
	LocalPath        string                      `json:"localPath"`
	MaxBGICount      int                         `json:"maxBgiCount"`
	MaxABGICount     int                         `json:"maxAbgiCount"`
	Destinations     []backupmanager.Destination `json:"destinations"`
	NotificationType string                      `json:"notificationType"`
	WebDAV           backupPublicRemoteConfig    `json:"webdav"`
	Nutstore         backupPublicRemoteConfig    `json:"nutstore"`
}

// backupPublicRemoteConfig 描述一个远端配置的非敏感字段。
type backupPublicRemoteConfig struct {
	URL        string `json:"url"`
	Username   string `json:"username"`
	RemotePath string `json:"remotePath"`
}

// backupSettingsRequest 接收备份页面保存的配置。
type backupSettingsRequest struct {
	LocalPath        string                      `json:"localPath"`
	MaxBGICount      int                         `json:"maxBgiCount"`
	MaxABGICount     int                         `json:"maxAbgiCount"`
	Destinations     []backupmanager.Destination `json:"destinations"`
	NotificationType string                      `json:"notificationType"`
	WebDAV           *webdavbackup.Config        `json:"webdav"`
	Nutstore         *webdavbackup.Config        `json:"nutstore"`
}

// backupRunRequest 描述一次备份要写入的目标。
type backupRunRequest struct {
	Destinations []backupmanager.Destination `json:"destinations"`
	Kind         backupmanager.Kind          `json:"kind"`
}

// backupRecordRequest 定位一个备份文件，文件名由服务端严格校验。
type backupRecordRequest struct {
	Destination backupmanager.Destination `json:"destination"`
	Kind        backupmanager.Kind        `json:"kind"`
	Name        string                    `json:"name"`
}

// backupRuntimeConfig 将应用配置转换为备份服务配置。
func backupRuntimeConfig() backupmanager.Config {
	runtimeRoot, err := os.Getwd()
	if err != nil {
		runtimeRoot = "."
	}
	return backupmanager.Config{
		RuntimeRoot:     runtimeRoot,
		BetterGIAddress: strings.TrimSpace(config.Cfg.BetterGIAddress),
		LocalPath:       config.Cfg.Backup.LocalPath,
		MaxBGICount:     config.Cfg.Backup.MaxBGICount,
		MaxABGICount:    config.Cfg.Backup.MaxABGICount,
		WebDAV: webdavbackup.Config{
			URL:        config.Cfg.WebDAV.URL,
			Username:   config.Cfg.WebDAV.Username,
			Password:   config.Cfg.WebDAV.Password,
			RemotePath: config.Cfg.WebDAV.RemotePath,
		},
		Nutstore: webdavbackup.Config{
			URL:        config.Cfg.Backup.Nutstore.URL,
			Username:   config.Cfg.Backup.Nutstore.Username,
			Password:   config.Cfg.Backup.Nutstore.Password,
			RemotePath: config.Cfg.Backup.Nutstore.RemotePath,
		},
	}
}

// registerBackupRoutes 注册备份管理的配置、运行、列表和恢复接口。
func registerBackupRoutes(api *gin.RouterGroup) {
	controller := api.Group("/backups")
	controller.GET("/config", getBackupConfig)
	controller.PUT("/config", updateBackupConfig)
	controller.GET("/records", listBackupRecords)
	controller.POST("/run", runBackups)
	controller.POST("/test/:destination", testBackupDestination)
	controller.DELETE("/records", deleteBackupRecord)
	controller.POST("/restore", restoreBackupRecord)
}

// getBackupConfig 返回备份页面所需的脱敏设置。
func getBackupConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": publicBackupConfig()})
}

// updateBackupConfig 保存备份路径、保留数量和远端连接配置。
func updateBackupConfig(c *gin.Context) {
	var request backupSettingsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份配置格式错误"})
		return
	}
	if request.MaxBGICount < 1 || request.MaxBGICount > backupmanager.MaxKeepCount || request.MaxABGICount < 1 || request.MaxABGICount > backupmanager.MaxKeepCount {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份保留数量必须在 1 到 100 之间"})
		return
	}
	if strings.TrimSpace(request.LocalPath) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "本地备份目录不能为空"})
		return
	}
	destinations := request.Destinations
	// 兼容旧版页面未提交目标字段的情况，沿用当前已保存的目标。
	if destinations == nil {
		destinations = backupmanager.ConfiguredDestinations(config.Cfg.Backup.Destinations)
	}
	normalizedDestinations, err := backupmanager.NormalizeDestinations(destinations)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份目标包含不支持的存储位置"})
		return
	}
	notificationType := strings.TrimSpace(request.NotificationType)
	// 兼容旧版页面未提交通知字段的情况，沿用当前配置。
	if notificationType == "" {
		notificationType = strings.TrimSpace(config.Cfg.Backup.NotificationType)
		if notificationType == "" {
			notificationType = config.BackupNotificationSystem
		}
	}
	if !config.IsValidBackupNotificationType(notificationType) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份通知方式不受支持"})
		return
	}

	backupConfigMu.Lock()
	defer backupConfigMu.Unlock()
	// 备份设置会整体重载配置，与仓库保存串行执行，避免覆盖刚保存的更新源。
	unlockBGIUpdate := config.LockBGIUpdateConfig()
	defer unlockBGIUpdate()
	previous := config.Cfg
	next := previous
	next.Backup.LocalPath = strings.TrimSpace(request.LocalPath)
	next.Backup.MaxBGICount = request.MaxBGICount
	next.Backup.MaxABGICount = request.MaxABGICount
	next.Backup.Destinations = make([]string, 0, len(normalizedDestinations))
	for _, destination := range normalizedDestinations {
		next.Backup.Destinations = append(next.Backup.Destinations, string(destination))
	}
	next.Backup.NotificationType = notificationType
	if request.WebDAV != nil {
		next.WebDAV = mergeRemoteConfig(previous.WebDAV, *request.WebDAV)
	}
	if request.Nutstore != nil {
		next.Backup.Nutstore = mergeRemoteConfig(previous.Backup.Nutstore, *request.Nutstore)
	}
	config.Cfg = next
	if err := config.WriteConfig(); err != nil {
		config.Cfg = previous
		autoLog.Sugar.Errorf("备份配置保存失败: localPath=%s maxBgi=%d maxAbgi=%d error=%v", next.Backup.LocalPath, next.Backup.MaxBGICount, next.Backup.MaxABGICount, err)
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "保存备份配置失败"})
		return
	}
	if err := config.ReloadConfig(); err != nil {
		config.Cfg = previous
		autoLog.Sugar.Errorf("备份配置重新加载失败: error=%v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "重新加载备份配置失败"})
		return
	}
	autoLog.Sugar.Infof("备份配置已保存: localPath=%s destinations=%v notificationType=%s maxBgi=%d maxAbgi=%d", config.Cfg.Backup.LocalPath, config.Cfg.Backup.Destinations, config.Cfg.Backup.NotificationType, config.Cfg.Backup.MaxBGICount, config.Cfg.Backup.MaxABGICount)
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "备份配置已保存", "data": publicBackupConfig()})
}

// listBackupRecords 返回本地、WebDAV 和坚果云的统一记录列表。
func listBackupRecords(c *gin.Context) {
	records, err := backupmanager.DefaultService().List(c.Request.Context(), backupRuntimeConfig())
	if err != nil && len(records) == 0 {
		c.JSON(http.StatusBadGateway, gin.H{"status": "error", "message": safeBackupMessage(err)})
		return
	}
	response := gin.H{"status": "success", "data": records}
	if err != nil {
		response["warnings"] = []string{safeBackupMessage(err)}
	}
	c.JSON(http.StatusOK, response)
}

// runBackups 执行指定类型的备份，页面通过两个独立按钮分别传入 BGI 或 ABGI。
func runBackups(c *gin.Context) {
	var request backupRunRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份目标格式错误"})
		return
	}
	if request.Kind != backupmanager.KindBGI && request.Kind != backupmanager.KindABGI {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份类型必须是 bgi 或 abgi"})
		return
	}
	backupConfig := backupRuntimeConfig()
	autoLog.Sugar.Infof("备份管理开始: kind=%s destinations=%v localPath=%s maxBgi=%d maxAbgi=%d", request.Kind, request.Destinations, backupConfig.LocalPath, backupConfig.MaxBGICount, backupConfig.MaxABGICount)
	result, err := backupmanager.DefaultService().RunKind(c.Request.Context(), backupConfig, request.Destinations, request.Kind)
	if err != nil && len(result.Items) == 0 {
		autoLog.Sugar.Errorf("备份管理失败: kind=%s destinations=%v error=%v details=%+v", request.Kind, request.Destinations, err, result.Errors)
		Notice.SendBackupResultNotification(request.Kind, request.Destinations, result, err, config.Cfg.Backup.NotificationType)
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": safeBackupMessage(err), "data": result})
		return
	}
	for _, item := range result.Items {
		autoLog.Sugar.Infof("备份目标完成: kind=%s destination=%s file=%s createdAt=%s bytes=%d", item.Kind, item.Destination, item.Name, item.CreatedAt.Format(time.RFC3339), item.Bytes)
	}
	for _, item := range result.Errors {
		autoLog.Sugar.Errorf("备份目标失败: kind=%s destination=%s error=%s", item.Kind, item.Destination, item.Message)
	}
	autoLog.Sugar.Infof("备份管理完成: kind=%s success=%d failed=%d", request.Kind, len(result.Items), len(result.Errors))
	Notice.SendBackupResultNotification(request.Kind, request.Destinations, result, err, config.Cfg.Backup.NotificationType)
	status := http.StatusOK
	message := "备份完成"
	if len(result.Errors) > 0 {
		status = http.StatusMultiStatus
		message = "备份完成，但部分目标失败"
	}
	c.JSON(status, gin.H{"status": "success", "message": message, "data": result})
}

// testBackupDestination 测试本地目录或指定远端连接。
func testBackupDestination(c *gin.Context) {
	destination := backupmanager.Destination(strings.ToLower(strings.TrimSpace(c.Param("destination"))))
	if destination != backupmanager.DestinationLocal && destination != backupmanager.DestinationWebDAV && destination != backupmanager.DestinationNutstore {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "未知的备份目标"})
		return
	}
	autoLog.Sugar.Infof("备份目标连接测试开始: destination=%s", destination)
	if err := backupmanager.DefaultService().TestConnection(c.Request.Context(), backupRuntimeConfig(), destination); err != nil {
		autoLog.Sugar.Errorf("备份目标连接测试失败: destination=%s error=%v", destination, err)
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": safeBackupMessage(err)})
		return
	}
	autoLog.Sugar.Infof("备份目标连接测试成功: destination=%s", destination)
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "连接测试成功"})
}

// deleteBackupRecord 删除指定存储位置中的一条记录。
func deleteBackupRecord(c *gin.Context) {
	var request backupRecordRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份记录格式错误"})
		return
	}
	autoLog.Sugar.Infof("备份记录删除开始: destination=%s kind=%s file=%s", request.Destination, request.Kind, request.Name)
	if err := backupmanager.DefaultService().Delete(c.Request.Context(), backupRuntimeConfig(), request.Destination, request.Kind, request.Name); err != nil {
		autoLog.Sugar.Errorf("备份记录删除失败: destination=%s kind=%s file=%s error=%v", request.Destination, request.Kind, request.Name, err)
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": safeBackupMessage(err)})
		return
	}
	autoLog.Sugar.Infof("备份记录删除完成: destination=%s kind=%s file=%s", request.Destination, request.Kind, request.Name)
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "备份记录已删除"})
}

// restoreBackupRecord 恢复指定 BGI User 备份，并返回恢复前安全快照。
func restoreBackupRecord(c *gin.Context) {
	var request backupRecordRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "备份记录格式错误"})
		return
	}
	autoLog.Sugar.Infof("备份记录恢复开始: destination=%s kind=%s file=%s", request.Destination, request.Kind, request.Name)
	result, err := backupmanager.DefaultService().Restore(c.Request.Context(), backupRuntimeConfig(), request.Destination, request.Kind, request.Name)
	if err != nil {
		autoLog.Sugar.Errorf("备份记录恢复失败: destination=%s kind=%s file=%s error=%v", request.Destination, request.Kind, request.Name, err)
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": safeBackupMessage(err)})
		return
	}
	autoLog.Sugar.Infof("备份记录恢复完成: destination=%s kind=%s file=%s safetyBackup=%v requiresRestart=%t", request.Destination, request.Kind, request.Name, result.SafetyBackup != nil, result.RequiresRestart)
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "备份恢复成功", "data": result})
}

// publicBackupConfig 生成脱敏的配置响应。
func publicBackupConfig() backupSettingsResponse {
	current := config.Cfg
	return backupSettingsResponse{
		LocalPath:    current.Backup.LocalPath,
		MaxBGICount:  current.Backup.MaxBGICount,
		MaxABGICount: current.Backup.MaxABGICount,
		Destinations: backupmanager.ConfiguredDestinations(current.Backup.Destinations),
		NotificationType: func() string {
			value := strings.TrimSpace(current.Backup.NotificationType)
			if !config.IsValidBackupNotificationType(value) {
				return config.BackupNotificationSystem
			}
			return value
		}(),
		WebDAV: backupPublicRemoteConfig{
			URL:        redactURLUserInfo(current.WebDAV.URL),
			Username:   current.WebDAV.Username,
			RemotePath: current.WebDAV.RemotePath,
		},
		Nutstore: backupPublicRemoteConfig{
			URL:        redactURLUserInfo(current.Backup.Nutstore.URL),
			Username:   current.Backup.Nutstore.Username,
			RemotePath: current.Backup.Nutstore.RemotePath,
		},
	}
}

// mergeRemoteConfig 允许修改非敏感字段，同时保留留空的旧密码。
func mergeRemoteConfig(previous config.WebDAVConfig, next webdavbackup.Config) config.WebDAVConfig {
	merged := config.WebDAVConfig{
		URL:        strings.TrimSpace(next.URL),
		Username:   strings.TrimSpace(next.Username),
		Password:   strings.TrimSpace(next.Password),
		RemotePath: strings.TrimSpace(next.RemotePath),
	}
	if merged.Password == "" {
		merged.Password = previous.Password
	}
	return merged
}

// safeBackupMessage 避免把本地路径和 WebDAV 请求细节直接返回给浏览器。
func safeBackupMessage(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, backupmanager.ErrBusy) {
		return "已有备份操作正在进行，请稍后重试"
	}
	if errors.Is(err, backupmanager.ErrBetterGIRunning) {
		return "BetterGI.exe 正在运行，请关闭后再恢复 User"
	}
	if errors.Is(err, backupmanager.ErrNoDestination) {
		return "请至少选择一个备份目标"
	}
	if errors.Is(err, backupmanager.ErrNoKind) {
		return "请指定 BGI 或 ABGI 备份类型"
	}
	if errors.Is(err, backupmanager.ErrInvalidKeepCount) {
		return "备份保留数量必须在 1 到 100 之间"
	}
	if errors.Is(err, backupmanager.ErrBetterGIPath) {
		return "请先配置 BetterGI 安装路径"
	}
	if errors.Is(err, backupmanager.ErrInvalidRecord) {
		return "备份记录无效"
	}
	if errors.Is(err, backupmanager.ErrInvalidDestination) {
		return "备份存储位置无效"
	}
	if errors.Is(err, backupmanager.ErrABGIRestoreDisabled) {
		return "ABGI 备份按规定不支持恢复"
	}
	return "备份操作失败，请检查路径、权限和远端配置"
}
