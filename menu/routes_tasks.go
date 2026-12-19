package menu

import (
	"auto-bgi/AutoFightStrategyService"
	"auto-bgi/CharacterPlanService"
	"auto-bgi/GachaLog"
	"auto-bgi/Mihoyo"
	"auto-bgi/MysSignIn"
	"auto-bgi/OneLong"
	"auto-bgi/ScriptGroup"
	"auto-bgi/TaskCron"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/task"
	"github.com/gin-gonic/gin"
	"net/http"
)

// 一条龙、签到、策略、定时任务和配置组路由。
func registerTaskRoutes(needAuth *gin.RouterGroup, oneLongService *OneLong.OneLong, scriptGroupConfig *ScriptGroup.ScriptGroupConfig) {
	oneLongController := needAuth.Group("/oneLong")
	{
		//启动一条龙
		oneLongController.POST("/startOneLong", startOneLongHandler(oneLongService.StartOneLong))

		// 从 BGI 原生 NextTaskId 书签继续一条龙。
		oneLongController.POST("/continueOneLong", continueOneLongHandler(oneLongService.ContinueOneLong))

		// 根据最近一次一条龙日志返回可继续运行的配置组。
		oneLongController.GET("/groupProgress", oneLongGroupProgressHandler(bgiStatus.GetOneDragonGroupProgress))

	}

	//读取所有一条龙配置
	oneLongController.GET("/oneLongAllName", func(context *gin.Context) {
		oneLongInfo := oneLongService.OneLongAllName()
		context.JSON(http.StatusOK, gin.H{"status": "success", "data": oneLongInfo})
	})

	//oneLongPlanController := needAuth.Group("/oneLongPlan")
	//{
	//	oneLongPlanController.GET("/list", OneLongPlan.List)
	//	oneLongPlanController.GET("/detail", OneLongPlan.Detail)
	//	oneLongPlanController.POST("/add", OneLongPlan.Add)
	//	oneLongPlanController.POST("/update", OneLongPlan.Update)
	//	oneLongPlanController.DELETE("/delete", OneLongPlan.Delete)
	//	oneLongPlanController.POST("/run", OneLongPlan.Run)
	//}

	//读取js的md文件
	needAuth.GET("/md", func(c *gin.Context) {
		filePath := c.Query("filePath")

		jsMd := bgiStatus.ReadMd(filePath)
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": jsMd})

	})

	gachaController := needAuth.Group("/gacha")
	{
		gachaController.POST("/sync", GachaLog.Sync)
		// 串行同步米游社账户中全部有效的原神角色。
		gachaController.POST("/sync-mys-all", GachaLog.SyncMysAll)
		gachaController.GET("/accounts", GachaLog.Accounts)
		gachaController.GET("/summary", GachaLog.GetSummary)
		gachaController.GET("/records", GachaLog.Records)
	}
	// 米游社多账号签到管理及旧接口兼容入口。
	needAuth.POST("/mysSignIn", MysSignIn.LegacyStartHandler)
	MysSignIn.RegisterRoutes(needAuth)
	MysSignIn.RegisterAccountRoutes(needAuth)

	needAuth.GET("/ReadCk", Mihoyo.ReadCK)
	needAuth.GET("/MysCharacterInfo", MysSignIn.GetCharacterInfoHandler)
	needAuth.POST("/MysCharacterInfo/Refresh", MysSignIn.RefreshCharacterInfoHandler)
	needAuth.POST("/MysConfig/FillLogin", Mihoyo.FillMysLoginConfig)
	needAuth.POST("/MysConfig/FillCookie", Mihoyo.FillMysCookieConfig)
	needAuth.POST("/MysConfig/FillCheckin", Mihoyo.FillMysCheckinConfig)
	needAuth.POST("/MysConfig/FillBetterGICookie", Mihoyo.FillBetterGICookieConfig)

	autoFightStrategyController := needAuth.Group("/autoFightStrategy")
	{
		autoFightStrategyController.GET("/characters", AutoFightStrategyService.Characters)
		autoFightStrategyController.GET("/moongazer-panel", AutoFightStrategyService.MoongazerPanel)
		autoFightStrategyController.GET("/universal-json", AutoFightStrategyService.UniversalJSON)
		autoFightStrategyController.GET("/candidates", AutoFightStrategyService.Candidates)
		autoFightStrategyController.GET("/generated", AutoFightStrategyService.Generated)
		autoFightStrategyController.POST("/generate", AutoFightStrategyService.Generate)
		autoFightStrategyController.GET("/files", AutoFightStrategyService.Files)
		autoFightStrategyController.GET("/file", AutoFightStrategyService.File)
		AutoFightStrategyService.RegisterTXT(autoFightStrategyController) // TXT 工作区沿用现有鉴权并独立管理文件和连招。
	}

	characterPlanController := needAuth.Group("/characterPlan")
	{
		characterPlanController.GET("/list", CharacterPlanService.List)
		characterPlanController.GET("/detail", CharacterPlanService.Detail)
		characterPlanController.POST("/add", CharacterPlanService.Add)
		characterPlanController.POST("/update", CharacterPlanService.Update)
		characterPlanController.DELETE("/delete", CharacterPlanService.Delete)
		characterPlanController.POST("/run", CharacterPlanService.Run)
		characterPlanController.GET("/characters", CharacterPlanService.Characters)
		// 简化脚本编辑器直接读写一个配置组，角色自动填写不依赖背包和旧计划。
		characterPlanController.GET("/script/editor", CharacterPlanService.ScriptEditor)
		characterPlanController.GET("/script/characters", CharacterPlanService.ScriptEditorCharacters)
		characterPlanController.POST("/script/calculate", CharacterPlanService.CalculateScriptEditor)
		characterPlanController.POST("/script/save", CharacterPlanService.SaveScriptEditor)
		characterPlanController.POST("/script/restore", CharacterPlanService.RestoreScriptEditor)
		// 培养工作台统一提供账号、服务端预览、共享预算和可恢复同步记录。
		characterPlanController.GET("/context", CharacterPlanService.Context)
		characterPlanController.POST("/preview", CharacterPlanService.Preview)
		characterPlanController.POST("/budget", CharacterPlanService.Budget)
		characterPlanController.POST("/sync", CharacterPlanService.Sync)
		characterPlanController.POST("/recalculate", CharacterPlanService.Recalculate) // 重算剩余计划并清理历史培养配置组的残留。
		characterPlanController.POST("/bind", CharacterPlanService.Bind)               // 同组旧计划按显式身份整组迁移。
		characterPlanController.GET("/history", CharacterPlanService.History)
		characterPlanController.DELETE("/history", CharacterPlanService.DeleteHistory) // 逐条删除同步记录及备份，不改动当前计划和配置。
		characterPlanController.POST("/restore", CharacterPlanService.Restore)
		// 角色面板点击“培养”时查询当前等级、天赋和材料缺口。
		characterPlanController.GET("/info", CharacterPlanService.CharacterInfo)
	}

	//二维码和Check
	needAuth.POST("/Qrcode", Mihoyo.Qrcode)
	needAuth.GET("/Check", Mihoyo.Check)

	//定时任务
	taskCronController := needAuth.Group("/taskCron")
	{
		taskCronController.GET("/list", TaskCron.List)
		taskCronController.POST("/add", TaskCron.CronAdd)
		taskCronController.POST("/remove", TaskCron.CronRemove)
		//查询可以设置的定时的任务
		taskCronController.GET("/getTasks", TaskCron.GetTask)
		// 查询脚本管理中已保存的脚本队列。
		taskCronController.GET("/scriptQueues", TaskCron.ListScriptQueues)
		//更新定时任务
		taskCronController.POST("/update", TaskCron.Update)
		//暂停定时任务
		taskCronController.POST("/pause", TaskCron.Pause)
		//恢复定时任务
		taskCronController.POST("/resume", TaskCron.Resume)
		//立即执行任务
		taskCronController.POST("/AtOnceRun", TaskCron.AtOnceRun)
	}

	updateBgi := needAuth.Group("/UpdateBgi")
	{
		// 更新仓库与选择仅通过鉴权接口管理，供网页和托盘共用。
		updateBgi.GET("/Repositories", bgiStatus.GetBGIUpdateRepositories)
		updateBgi.PUT("/Repositories", bgiStatus.SaveBGIUpdateRepositories)
		updateBgi.POST("/Upload", bgiStatus.UploadBgi)
		updateBgi.POST("/Download", bgiStatus.StartDownloadBgi)
		updateBgi.GET("/Download", bgiStatus.DownloadBgiProgress)
		updateBgi.GET("/DownloadStatus", bgiStatus.GetBgiDownloadStatus)
	}

	aBgiUpdate := needAuth.Group("/aBgiUpdate")
	{

		//获取最新版
		aBgiUpdate.POST("/GetLastVersion", GetLastVersion)
		//更新abgi
		aBgiUpdate.POST("/Update", UpdateABgi)
		aBgiUpdate.GET("/Status", GetABgiUpdateStatus)

	}

	//配置组api
	scriptGroup := needAuth.Group("/scriptGroup")
	{
		RegisterScriptGroupWorkspaceRoutes(scriptGroup)
		// 删除配置组前核对文件版本和一条龙引用。
		scriptGroup.DELETE("/group", ScriptGroup.DeleteWorkflowGroup)

		//读取配置组配置
		scriptGroup.POST("/UpdatePathing", func(c *gin.Context) {
			var updatePath config.UpdatePathing
			if err := c.ShouldBindJSON(&updatePath); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
				return
			}

			res, err := scriptGroupConfig.UpdatePathing(updatePath)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": err.Error()})
				return
			}

			c.JSON(http.StatusOK, gin.H{"status": "success", "data": res})
		})

		//地图追踪更新，无配置组
		scriptGroup.POST("/UpdatePathingNoConfig", scriptGroupConfig.UpdatePathingNoConfig)

		//查询地图追踪配置
		scriptGroup.GET("/ConfigPathing", func(c *gin.Context) {

			err := scriptGroupConfig.ListPathingUpdatePaths()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
				return
			}

			UpdatePathData := config.Cfg.UpdatePath

			c.JSON(http.StatusOK, gin.H{"status": "success", "data": UpdatePathData})
		})

		//保存配置
		scriptGroup.POST("/savePathing", func(c *gin.Context) {
			var updatePath []config.UpdatePathing
			if err := c.ShouldBindJSON(&updatePath); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
				return
			}
			err := scriptGroupConfig.SavePathing(updatePath)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "success", "message": "保存成功"})
		})

		//查询所有配置组
		scriptGroup.GET("/listGroups", func(context *gin.Context) {
			groups, err := task.ListGroups()
			if err != nil {
				context.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
				return
			}

			context.JSON(http.StatusOK, groups)
		})

		//创建空白配置组
		scriptGroup.POST("/createGroup", scriptGroupConfig.CreateGroup)

		//查询本地 JS 脚本，不更新仓库
		scriptGroup.GET("/localJsScripts", scriptGroupConfig.ListLocalJsScripts)

		//查询本地地图追踪 JSON，不更新仓库
		scriptGroup.GET("/localPathingFiles", scriptGroupConfig.ListLocalPathingFiles)

		//查询本地键鼠脚本 JSON
		scriptGroup.GET("/localKeyMouseScripts", scriptGroupConfig.ListLocalKeyMouseScripts)

		//查询所有地图追踪文件
		scriptGroup.GET("/listAllGroups", func(context *gin.Context) {
			listAllPathing, err := scriptGroupConfig.ListAllPathing()
			if err != nil {
				context.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
				return
			}
			context.JSON(http.StatusOK, gin.H{"status": "success", "data": listAllPathing})
		})

		//清理地图追踪文件
		scriptGroup.POST("/cleanAllPathing", scriptGroupConfig.CleanAllPathing)

		//读取配置组所有的地图追踪
		scriptGroup.GET("/listPathingUpdatePaths", scriptGroupConfig.UpdatePaths)

		//查询配置组项目详情
		scriptGroup.POST("/groupDetail", ScriptGroup.GetGroupProjectsPOST)
		scriptGroup.GET("/configOptions", ScriptGroup.GetGroupConfigOptions) // 读取配置组设置所需的本地战斗策略选项。

		//保存配置组项目配置
		scriptGroup.POST("/saveProjectSettings", ScriptGroup.SaveProjectSettings)

	}

}
