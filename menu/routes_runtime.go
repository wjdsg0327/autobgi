package menu

import (
	"auto-bgi/LogKeyword"
	"auto-bgi/MaaRuntime"
	"auto-bgi/Notice"
	"auto-bgi/OneRemote"
	"auto-bgi/abgiSSE"
	"auto-bgi/abgiScreen"
	"auto-bgi/auth"
	"auto-bgi/bgiStatus"
	"auto-bgi/control"
	"auto-bgi/macro"
	"auto-bgi/models"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
)

// 运行时、远程桌面、宏和联机路由。
func registerRuntimeRoutes(ginServer *gin.Engine, needAuth *gin.RouterGroup) {
	/**
	 * 日志相关
	 */
	//查询所有日志文件
	needAuth.GET("/logFiles", bgiStatus.GetLogFiles)
	//读取日志
	needAuth.GET("/logInfo", bgiStatus.GetLogFileContent)
	//读取配置组日志
	needAuth.GET("/groupLog", bgiStatus.GetGroupLogContent)

	oneRemoteController := needAuth.Group("/oneRemote")
	{
		oneRemoteController.GET("/sessions", OneRemote.GetMultiUsers)
		oneRemoteController.GET("/status", auth.RDPFeatureMiddleware(), OneRemote.GetRDPStatus)
		oneRemoteController.GET("/profiles", auth.RDPFeatureMiddleware(), OneRemote.ListProfiles)
		oneRemoteController.POST("/profiles", auth.RDPFeatureMiddleware(), OneRemote.CreateProfile)
		oneRemoteController.PUT("/profiles/:id", auth.RDPFeatureMiddleware(), OneRemote.UpdateProfile)
		oneRemoteController.DELETE("/profiles/:id", auth.RDPFeatureMiddleware(), OneRemote.DeleteProfile)
		// 断开会话清理接口复用 RDP 功能鉴权。
		oneRemoteController.POST("/profiles/:id/cleanup-disconnected", auth.RDPFeatureMiddleware(), OneRemote.CleanupDisconnectedProfile)
		oneRemoteController.PUT("/profiles/:id/window-preference", auth.RDPFeatureMiddleware(), OneRemote.RequireLocalWindow, OneRemote.SetWindowPreference)
		oneRemoteController.GET("/profiles/:id/password-policy", auth.RDPFeatureMiddleware(), OneRemote.GetProfilePasswordPolicy)
		oneRemoteController.POST("/profiles/:id/password-never-expires", auth.RDPFeatureMiddleware(), OneRemote.SetProfilePasswordNeverExpires)
		oneRemoteController.POST("/profiles/:id/window", auth.RDPFeatureMiddleware(), OneRemote.RequireLocalWindow, OneRemote.OpenProfileWindow)
		oneRemoteController.POST("/wall/window", auth.RDPFeatureMiddleware(), OneRemote.RequireLocalWindow, OneRemote.OpenNativeWallWindow)
		oneRemoteController.POST("/start", OneRemote.StartMultiUser)
		oneRemoteController.POST("/stop", auth.RDPFeatureMiddleware(), OneRemote.StopMultiUser)
		oneRemoteController.POST("/logoff", OneRemote.LogoutMultiUser)
		oneRemoteController.GET("/desktop/:id/ws", auth.RDPFeatureMiddleware(), OneRemote.ServeDesktop)
		//电脑性能查询
		oneRemoteController.GET("/performance", OneRemote.GetPerformance)
	}

	homeMenuController := needAuth.Group("/homeMenu")
	{
		homeMenuController.GET("/favorites", ListHomeFavoriteMenus)
		homeMenuController.POST("/favorites", SaveHomeFavoriteMenu)
		homeMenuController.POST("/favorites/reorder", ReorderHomeFavoriteMenus)
		homeMenuController.DELETE("/favorites", DeleteHomeFavoriteMenu)
	}

	macroController := needAuth.Group("/macro")
	{
		macroController.GET("/list", macro.List)
		macroController.GET("/detail/:id", macro.Detail)
		macroController.POST("/startRecord", macro.StartRecord)
		macroController.POST("/stopRecord", macro.StopRecord)
		macroController.GET("/status", macro.StatusHandler)
		macroController.POST("/play/:id", macro.Play)
		macroController.POST("/stopPlay", macro.StopPlay)
		macroController.GET("/export/:id", macro.Export)
		macroController.POST("/import", macro.Import)
		macroController.GET("/preview/:id", macro.Preview)
		macroController.PUT("/:id", macro.Update)
		macroController.DELETE("/:id", macro.Delete)
	}

	logKeywordController := needAuth.Group("/logKeyword")
	{
		logKeywordController.GET("/behaviors", LogKeyword.GetBehaviorOptions)
		logKeywordController.GET("/rules", LogKeyword.ListRules)
		logKeywordController.POST("/rules", LogKeyword.CreateRule)
		logKeywordController.PUT("/rules", LogKeyword.UpdateRule)
		logKeywordController.DELETE("/rules", LogKeyword.DeleteRule)
	}

	maaController := needAuth.Group("/maa")
	// 环境诊断和编辑接口不依赖运行状态，Maa 未启用时仍允许搭建并保存流程。
	maaController.GET("/setup", MaaRuntime.SetupHandler)
	maaController.GET("/images", MaaRuntime.ImageListHandler)
	maaController.POST("/images", MaaRuntime.ImageUploadHandler)
	maaController.DELETE("/images", MaaRuntime.ImageDeleteHandler)
	maaController.GET("/models", MaaRuntime.OcrModelListHandler)
	maaController.GET("/option", MaaRuntime.OptionReadHandler)
	maaController.POST("/option", MaaRuntime.OptionSaveHandler)
	maaController.GET("/pipelines", MaaRuntime.PipelineListHandler)
	maaController.GET("/pipeline", MaaRuntime.PipelineReadHandler)
	maaController.POST("/pipeline", MaaRuntime.PipelineSaveHandler)
	maaController.DELETE("/pipeline", MaaRuntime.PipelineDeleteHandler)
	maaController.POST("/pipeline/copy", MaaRuntime.PipelineCopyHandler)
	maaController.GET("/pipeline/export", MaaRuntime.PipelineExportHandler)
	maaController.GET("/templates", MaaRuntime.TemplatesHandler)
	maaController.POST("/pipeline/validate", MaaRuntime.PipelineValidateHandler)
	maaController.GET("/project", MaaRuntime.ProjectReadHandler)
	maaController.POST("/project", MaaRuntime.ProjectSaveHandler)
	maaController.GET("/draft", MaaRuntime.DraftReadHandler)
	maaController.POST("/draft", MaaRuntime.DraftSaveHandler)
	maaController.DELETE("/draft", MaaRuntime.DraftDeleteHandler)

	// 连接和执行相关接口仍由 Maa 开关保护。
	maaController.Use(maaFeatureMiddleware())
	{
		maaController.GET("/status", MaaRuntime.StatusHandler)
		maaController.GET("/windows", MaaRuntime.WindowsHandler)
		maaController.GET("/adbDevices", MaaRuntime.AdbDevicesHandler)
		maaController.POST("/init", MaaRuntime.InitHandler)
		maaController.POST("/connection", MaaRuntime.ConnectionHandler)
		maaController.POST("/process/start", MaaRuntime.StartProcessHandler)
		maaController.POST("/targets/scan", MaaRuntime.TargetsScanHandler)
		maaController.POST("/targets/preview", MaaRuntime.TargetPreviewHandler)
		maaController.POST("/targets/activate", MaaRuntime.ActivateTargetHandler)
		maaController.POST("/run", MaaRuntime.RunHandler)
		maaController.POST("/run/async", MaaRuntime.AsyncRunHandler)
		maaController.GET("/jobs/:id", MaaRuntime.JobStatusHandler)
		maaController.GET("/events", MaaRuntime.JobsEventsHandler)
		maaController.POST("/stop", MaaRuntime.StopHandler)
		maaController.POST("/shutdown", MaaRuntime.ShutdownHandler)
		maaController.GET("/screenshot", MaaRuntime.ScreenshotHandler)
	}

	abgiScreenController := needAuth.Group("/abgiScreen")
	{
		abgiScreenController.GET("/stream", abgiScreen.StreamHandler)
		abgiScreenController.GET("/status", abgiScreen.StatusHandler)
	}

	/**
	 * 联机相关
	 */
	abgiWs := needAuth.Group("/abgiSSE")
	{
		// 空房检测设置由本机保存，页面关闭后仍由后端按间隔查询房间。
		abgiWs.GET("/onlineFallback", abgiSSE.GetOnlineFallbackConfig)
		abgiWs.PUT("/onlineFallback", abgiSSE.PutOnlineFallbackConfig)
		//上线
		abgiWs.POST("/connect/:typeKey", abgiSSE.Online)

		//下线
		abgiWs.POST("/disconnect", func(c *gin.Context) {
			// 关闭接口统一交给连接模块处理生命周期和状态更新。
			abgiSSE.Close()
		})

		//获取在线人员
		abgiWs.GET("/getOnlineUser", func(context *gin.Context) {
			onlineUser := abgiSSE.GroupsStatusHandler()
			context.JSON(http.StatusOK, onlineUser)
		})
		// 房主修改房间信息
		abgiWs.POST("/HomeownerUpdateGroup", abgiSSE.HomeownerUpdateGroup)
		//查询房间信息
		abgiWs.POST("/HomeownerQueryGroup", abgiSSE.HomeownerQueryGroup)
		//创建房间
		abgiWs.POST("/HomeownerCreateGroup", abgiSSE.HomeownerCreateGroup)
		//代理用户查询联机服务器上的当日房间日志。
		abgiWs.GET("/getRoomLogs", abgiSSE.HomeownerRoomLogs)

		//联机清0
		abgiWs.POST("/clearNumberOfLaunches", func(context *gin.Context) {
			// 清零接口使用并发安全方法，避免与联机流程竞争。
			abgiSSE.ResetRunCount()
			context.JSON(http.StatusOK, gin.H{"status": "received", "data": "清0成功"})
		})

		//获取联机状态
		abgiWs.GET("/getOnlineStatus", func(context *gin.Context) {

			// 返回联机状态快照，避免读取到并发写入中的字符串。
			onlineStatus := abgiSSE.GetStatus()
			context.JSON(http.StatusOK, onlineStatus)
		})

		//发送消息
		abgiWs.POST("/sendMessage", func(context *gin.Context) {
			value := context.Query("msg")
			err := abgiSSE.Send(value)
			if err != nil {
				context.JSON(http.StatusBadRequest, gin.H{"status": "received", "data": err.Error()})
				return
			}
			context.JSON(http.StatusOK, gin.H{"status": "received", "data": "发送成功"})
		})

	}
	//ArtifactsBulkSupply.UpdateRevenue("174300")

	//获取上线次数
	ginServer.GET("/api/NumberOfLaunches", abgiSSE.NumberOfLaunches)

	needAuth.GET("/index", bgiStatus.GetIndex)

	//app获取信息
	needAuth.GET("/appInfo", GetAppInfo)

	needAuth.POST("/indexSX", RestartABgi)        // 重启使用 POST 并先确认助手就绪。
	needAuth.GET("/indexSX", RejectLegacyRestart) // 阻止旧页面的 GET 自动重放触发连续重启。

	//查询归档列表查询
	needAuth.GET("/archiveList", func(c *gin.Context) {
		// 调用函数获取数据
		archive := bgiStatus.ListArchive()

		c.JSON(http.StatusOK, archive)
	})

	// 删除归档记录
	needAuth.DELETE("/archive", func(c *gin.Context) {
		idStr := c.Query("id")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			c.String(http.StatusBadRequest, "无效的ID")
			return
		}

		err = models.DeleteArchiveRecord(id)
		if err != nil {
			c.String(http.StatusInternalServerError, "删除失败")
			return
		}

		c.String(http.StatusOK, "删除成功")
	})

	// 删除全部归档记录
	needAuth.DELETE("/allArchives", func(c *gin.Context) {

		err := models.DeleteAllArchiveRecords()
		if err != nil {
			c.String(http.StatusInternalServerError, "全部删除失败")
			return
		}

		c.String(http.StatusOK, "全部删除成功")
	})

	needAuth.POST("/closeBgi", func(context *gin.Context) {

		control.CloseSoftware()

		control.CloseYuanShen()

		context.JSON(http.StatusOK, gin.H{"status": "received", "data": "BGI关闭成功"})
	})

	needAuth.POST("/closeYuanShen", func(context *gin.Context) {

		control.CloseYuanShen()

		context.JSON(http.StatusOK, gin.H{"status": "received", "data": "原神关闭成功"})
	})

	//发送截图
	needAuth.POST("/sendImage", func(c *gin.Context) {

		err := control.ScreenShot("jt.jpg")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "received", "data": "截图失败"})
			return
		} else {
			err2 := Notice.SentImage("jt.jpg")
			if err2 != nil {
				c.JSON(http.StatusBadRequest, gin.H{"status": "received", "data": err2})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "received", "data": "发送成功"})
			return
		}

	})

}
