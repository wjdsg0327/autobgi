package menu

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/webdavbackup"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var webDAVService = webdavbackup.NewService()

func currentWebDAVConfig() (webdavbackup.Config, string) {
	appConfig := config.Cfg
	return webdavbackup.Config{
		URL:        appConfig.WebDAV.URL,
		Username:   appConfig.WebDAV.Username,
		Password:   appConfig.WebDAV.Password,
		RemotePath: appConfig.WebDAV.RemotePath,
	}, strings.TrimSpace(appConfig.BetterGIAddress)
}

func writeWebDAVError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	status := webdavbackup.StatusCode(err)
	message := safeWebDAVErrorMessage(err)
	c.JSON(status, gin.H{
		"status":  "error",
		"message": message,
	})
}

// safeWebDAVErrorMessage 不直接返回传输层错误。HTTP 客户端错误可能包含请求地址或重定向目标，
// 原样返回会泄露凭据等 URL 敏感信息；本地产生的配置校验错误不含配置值，可以安全返回。
func safeWebDAVErrorMessage(err error) string {
	switch webdavbackup.KindOf(err) {
	case webdavbackup.KindInvalidConfig:
		return err.Error()
	case webdavbackup.KindRemoteMissing:
		return "远端 User.zip 不存在"
	case webdavbackup.KindBusy:
		return "已有 WebDAV 上传或恢复操作正在进行，请稍后重试"
	case webdavbackup.KindRunning:
		return "BetterGI.exe 正在运行，请关闭 BetterGI 后再恢复 User"
	case webdavbackup.KindArchive:
		return "远端 User.zip 校验失败，未修改本地 User"
	case webdavbackup.KindLocal:
		return "本地 User 备份或恢复失败"
	case webdavbackup.KindRemote:
		if webdavbackup.IsTimeout(err) {
			return "WebDAV 请求超时，请稍后重试"
		}
		return "WebDAV 服务器请求失败，请检查地址、账号和网络"
	default:
		return "WebDAV 操作失败"
	}
}

// webDAVLog 系列函数只记录规范化后的远端路径和稳定错误分类。
// 不要传入底层传输错误，因为其中可能包含请求地址或重定向地址。
func webDAVLogInfof(format string, args ...interface{}) {
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof(format, args...)
	}
}

func webDAVLogFailure(operation string, started time.Time, err error) {
	if autoLog.Sugar == nil {
		return
	}
	kind := webdavbackup.KindOf(err)
	status := webdavbackup.StatusCode(err)
	elapsed := time.Since(started).Round(time.Millisecond)
	reason := safeWebDAVErrorMessage(err)
	switch kind {
	case webdavbackup.KindInvalidConfig, webdavbackup.KindRemoteMissing, webdavbackup.KindArchive, webdavbackup.KindBusy, webdavbackup.KindRunning:
		autoLog.Sugar.Warnf("[WebDAV] %s失败 kind=%s status=%d reason=%q elapsed=%s", operation, kind, status, reason, elapsed)
	default:
		autoLog.Sugar.Errorf("[WebDAV] %s失败 kind=%s status=%d reason=%q elapsed=%s", operation, kind, status, reason, elapsed)
	}
}

func webDAVLogRemotePath(webDAVConfig webdavbackup.Config) string {
	remotePath, err := webdavbackup.RemoteFilePath(webDAVConfig)
	if err != nil {
		return "<invalid>"
	}
	return remotePath
}

func registerWebDAVRoutes(api *gin.RouterGroup) {
	// api 已挂载认证中间件，三个操作始终使用服务端保存的配置和 BetterGI 路径。
	controller := api.Group("/webdav")

	controller.POST("/test", func(c *gin.Context) {
		webDAVConfig, _ := currentWebDAVConfig()
		started := time.Now()
		webDAVLogInfof("[WebDAV] 连接测试开始 remote=%s", webDAVLogRemotePath(webDAVConfig))
		result, err := webDAVService.TestConnection(c.Request.Context(), webDAVConfig)
		if err != nil {
			webDAVLogFailure("连接测试", started, err)
			writeWebDAVError(c, err)
			return
		}
		webDAVLogInfof("[WebDAV] 连接测试成功 remote=%s elapsed=%s", result.RemotePath, time.Since(started).Round(time.Millisecond))
		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "WebDAV 连接测试成功",
			"data":    result,
		})
	})

	controller.POST("/upload", func(c *gin.Context) {
		webDAVConfig, betterGIAddress := currentWebDAVConfig()
		started := time.Now()
		webDAVLogInfof("[WebDAV] User上传开始 remote=%s", webDAVLogRemotePath(webDAVConfig))
		result, err := webDAVService.Upload(c.Request.Context(), webDAVConfig, betterGIAddress)
		if err != nil {
			webDAVLogFailure("User上传", started, err)
			writeWebDAVError(c, err)
			return
		}
		webDAVLogInfof("[WebDAV] User上传成功 remote=%s bytes=%d localBackup=%s elapsed=%s", result.RemotePath, result.Bytes, result.LocalBackup, time.Since(started).Round(time.Millisecond))
		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "User 上传成功",
			"data":    result,
		})
	})

	controller.POST("/download", func(c *gin.Context) {
		webDAVConfig, betterGIAddress := currentWebDAVConfig()
		started := time.Now()
		webDAVLogInfof("[WebDAV] User恢复开始 remote=%s", webDAVLogRemotePath(webDAVConfig))
		result, err := webDAVService.Download(c.Request.Context(), webDAVConfig, betterGIAddress)
		if err != nil {
			webDAVLogFailure("User恢复", started, err)
			writeWebDAVError(c, err)
			return
		}
		webDAVLogInfof("[WebDAV] User恢复成功 remote=%s bytes=%d localBackup=%s hadLocalBackup=%t elapsed=%s", result.RemotePath, result.Bytes, result.LocalBackup, result.HadLocalBackup, time.Since(started).Round(time.Millisecond))
		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": "User 下载并恢复成功",
			"data":    result,
		})
	})
}
