package menu

import (
	"auto-bgi/AbundantOre"
	"auto-bgi/ArtifactsBulkSupply"
	"auto-bgi/CDAwareAutoGather"
	"auto-bgi/CDCollectionManagement"
	"auto-bgi/JsAPI"
	AutoFishingTeyvat "auto-bgi/JsScript/AutoFishingTeyvat"
	AutoHoeingOneDragon "auto-bgi/JsScript/AutoHoeingOneDragon"
	"auto-bgi/Ocr"
	"auto-bgi/abgiObs"
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/redblood"
	"net/http"

	"github.com/gin-gonic/gin"
)

// 更新、采集、黑名单、OBS、OCR 和脚本接口。
func registerIntegrationRoutes(ginServer *gin.Engine, needAuth *gin.RouterGroup, dogFood *ArtifactsBulkSupply.DogFood, cdService *CDAwareAutoGather.UidInfo, pickBlackLists *bgiStatus.PickBlackLists) {
	//查询当前版本
	ginServer.GET("/api/aBgiUpdate/version", GetCurrentVersion)
	// GetBgiVersion 获取当前bgi版本和最新的bgi版本
	ginServer.GET("/api/aBgiUpdate/GetBgiVersion", GetBgiVersion)

	// 更新说明
	ginServer.GET("/api/updateNotes", func(c *gin.Context) {
		notes := []gin.H{
			{
				"version": "qq群",
				"date":    "qq群",
				"items": []string{
					"有什么疑问可以加群：【1038027039】，密码是：更好的原神123",
				},
			},
			{
				"version": "v26.10.14",
				"date":    "v26.10.14",
				"items": []string{
					"BGI一条龙配置新增名单功能、直接启动一条龙功能",
				},
			},
		}
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": notes})
	})

	//CD-Aware-AutoGather - 带CD管理的自动采集
	CDAwareAutoGatherController := needAuth.Group("/CD-Aware-AutoGather")
	{
		CDAwareAutoGatherController.GET("/ReadInfo", func(context *gin.Context) {
			//状态
			status := context.Query("status")
			readInfo := cdService.ReadInfo(status)
			context.JSON(http.StatusOK, readInfo)
		})
		CDAwareAutoGatherController.POST("/CDAllMaterial", func(context *gin.Context) {
			material := cdService.CDAllMaterial()
			context.JSON(http.StatusOK, material)
		})

		//更新所有cd管理材料
		CDAwareAutoGatherController.POST("/UpdateAllCD", func(context *gin.Context) {
			cdService.UpdateAllCD()
			context.JSON(http.StatusOK, gin.H{"status": "success", "message": "更新成功,具体请看日志:logs/"})
		})
	}

	CDCollectionController := needAuth.Group("/CDCollectionManagement")
	{
		CDCollectionController.GET("/AllUserFile", CDCollectionManagement.AllUserFile)
		CDCollectionController.GET("/list", CDCollectionManagement.CDCollectionRead)
		CDCollectionController.GET("/ReadPickup", CDCollectionManagement.ReadPickup)
		CDCollectionController.GET("/materialRoutes", CDCollectionManagement.MaterialRoutes)
		CDCollectionController.GET("/backpackMaterial", CDCollectionManagement.BackpackMaterial)
		CDCollectionController.GET("/cookingRecipes", CDCollectionManagement.CookingRecipes)
		CDCollectionController.POST("/addCookingRoutes", CDCollectionManagement.AddCookingRoutes)
		CDCollectionController.POST("/createFolder", CDCollectionManagement.CreateFolder)
		CDCollectionController.POST("/renameFolder", CDCollectionManagement.RenameFolder)
		CDCollectionController.POST("/createScript", CDCollectionManagement.CreateScript)
		CDCollectionController.POST("/deleteNode", CDCollectionManagement.DeleteNode)
		CDCollectionController.POST("/deleteRoutes", CDCollectionManagement.DeleteRoutesHandler)
		CDCollectionController.POST("/toggleRoutes", CDCollectionManagement.ToggleRoutesHandler)
		CDCollectionController.POST("/resetCooldown", CDCollectionManagement.ResetCooldownHandler) // 为当前账户的路线提供鉴权后的定向冷却重置接口。
		CDCollectionController.POST("/exportRoutes", CDCollectionManagement.ExportRoutes)
		CDCollectionController.POST("/importRoutes", CDCollectionManagement.ImportRoutes)
		CDCollectionController.GET("/blacklists", CDCollectionManagement.GetCollectionBlacklists)
		CDCollectionController.POST("/blacklists", CDCollectionManagement.CreateCollectionBlacklistItem)
		CDCollectionController.PUT("/blacklists", CDCollectionManagement.UpdateCollectionBlacklistItemHandler)
		CDCollectionController.DELETE("/blacklists", CDCollectionManagement.DeleteCollectionBlacklistItemHandler)

	}

	bgiController := needAuth.Group("/betterGi")
	{
		//读取黑名单
		bgiController.GET("/blackList", func(c *gin.Context) {
			lists, err2 := pickBlackLists.ReadPickBlackLists()
			if err2 != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": err2.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "success", "data": lists})
		})
		//添加黑名单
		bgiController.POST("/addBlackList", func(c *gin.Context) {
			var blackList []string
			if err := c.ShouldBindJSON(&blackList); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
				return
			}

			err := pickBlackLists.AddPickBlackLists(blackList)
			if err != nil {
				autoLog.Sugar.Infof("添加黑名单失败:%s", err.Error())
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "success", "message": "添加成功"})

		})

		//删除某一个黑名单
		bgiController.POST("/deleteBlackList", func(c *gin.Context) {
			var blackName string
			if err := c.ShouldBindJSON(&blackName); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
				return
			}
			err := pickBlackLists.DeletePickBlackLists(blackName)
			if err != nil {
				autoLog.Sugar.Infof("删除黑名单失败:%s", err.Error())
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": err.Error()})
				return
			}

		})

	}

	abgiObsController := needAuth.Group("/abgiObs")
	abgiObs.RegisterRoutes(abgiObsController)

	//查看日志
	needAuth.GET("/autoLog", func(c *gin.Context) {

		data := c.Query("data")

		logs, err2 := autoLog.QueryLogs(data)
		if err2 != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": err2.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "success", "msg": logs})
	})

	ocrController := needAuth.Group("/ocr")
	{
		ocrController.POST("/dogFood", func(c *gin.Context) {

			var data map[string]string
			if err := c.ShouldBindJSON(&data); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
			}

			ocr, err2 := Ocr.BaiDuOcr(data["apiKey"], data["secretKey"])
			if err2 != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": err2.Error()})
				return
			}
			dogFood.WriteDogFoodNum(ocr)
			c.JSON(http.StatusOK, gin.H{"status": "success", "data": ocr})

		})
	}

	HotKeyConfigController := needAuth.Group("/HotKeyConfig")
	{
		//查询按键
		HotKeyConfigController.GET("/HotKeyQuery", config.HotKeyQuery)
		//按键
		HotKeyConfigController.POST("/PressKey", control.PressKeyWeb)
		HotKeyConfigController.GET("/UserHotKeys", ListUserHotKeyShortcuts)
		HotKeyConfigController.POST("/UserHotKeys", SaveUserHotKeyShortcut)
		HotKeyConfigController.DELETE("/UserHotKeys", DeleteUserHotKeyShortcut)
	}

	abundantOreController := needAuth.Group("/abundantOre")
	{
		abundantOreController.GET("/dashboard", AbundantOre.GetDashboard)
	}
	AutoFishingTeyvat.RegisterRoutes(needAuth, func() string { return config.Cfg.BetterGIAddress })   // 使用当前配置的地址注册受认证保护的钓鱼接口。
	AutoHoeingOneDragon.RegisterRoutes(needAuth, func() string { return config.Cfg.BetterGIAddress }) // 使用当前配置的地址注册受认证保护的锄地看板接口。

	redBloodController := needAuth.Group("/redBlood")
	{
		redBloodController.GET("/stats", redblood.RedBloodStatsHandler)
	}

	//js-API
	jsController := needAuth.Group("/js")
	{

		//给指定区域截图
		jsController.POST("/screenShot", JsAPI.ScreenShot)
		//ai
		//jsController.POST("/abgiAiConversation", JsAPI.AbgiAiConversation)

		//根据脚本名字查询所有历史版本
		jsController.GET("/QueryHistoryVersion", JsAPI.QueryHistoryVersionService)
		//bgi 版本回滚
		jsController.POST("/BgiRollbackHistoryVersion", JsAPI.BgiRollbackHistoryVersionService)
	}
}
