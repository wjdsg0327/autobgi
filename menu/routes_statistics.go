package menu

import (
	"auto-bgi/BackpackStatistics"
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/MysSignIn"
	"auto-bgi/ScriptRepo"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/task"
	"auto-bgi/warehouse"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"
)

// 背包、收益、日志和脚本仓库统计路由。
func registerStatisticsRoutes(needAuth *gin.RouterGroup) {
	BagStatistics := needAuth.Group("/BagStatistics")
	{
		// 料理进度复用扫描账户入口，具体计算集中在 genshin/ingredientflow。
		registerCookingProgressRoutes(BagStatistics)
		// 读取和保存当前用户的材料列表排序偏好。
		BagStatistics.GET("/preference", BackpackStatistics.GetViewPreferenceService)
		BagStatistics.PUT("/preference", BackpackStatistics.UpdateViewPreferenceService)
		// 溢出检查先展示本地快照，再按需同步角色背包。
		BagStatistics.GET("/overflow", MysSignIn.BackpackOverflowHandler)
		BagStatistics.POST("/overflow/refresh", MysSignIn.RefreshBackpackOverflowHandler)

		// 扫描账户只来自实际记录目录，空字符串账户专门代表旧版根目录。
		BagStatistics.GET("/accounts", func(context *gin.Context) {
			accounts, err := BagScan.Accounts(config.Cfg.BetterGIAddress)
			if err != nil {
				context.JSON(http.StatusInternalServerError, gin.H{"message": "读取扫描账户失败，请稍后重试", "error": err.Error()})
				return
			}
			context.JSON(http.StatusOK, gin.H{"accounts": accounts, "defaultAccount": BagScan.DefaultAccount(accounts)})
		})

		BagStatistics.GET("", func(context *gin.Context) {
			// 区分未传参数和显式空账户，拒绝重复或无法解码的账户参数。
			query, err := url.ParseQuery(context.Request.URL.RawQuery)
			if err != nil {
				context.JSON(http.StatusBadRequest, gin.H{"message": "扫描账户参数不合法"})
				return
			}
			var account *string
			if values, explicit := query["bagAccount"]; explicit {
				if len(values) != 1 {
					context.JSON(http.StatusBadRequest, gin.H{"message": "扫描账户参数不能重复"})
					return
				}
				account = &values[0]
			}
			// 旅行者札记只读取本地统计来源，米游社实时背包由 /getBagInfo 单独提供。
			statistics, err := bgiStatus.BagStatisticsForAccount(account)
			if err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, BagScan.ErrInvalidAccount) {
					status = http.StatusBadRequest
				} else if errors.Is(err, BagScan.ErrAccountNotFound) {
					status = http.StatusNotFound
				}
				context.JSON(status, gin.H{"message": "读取背包扫描失败：" + err.Error()})
				return
			}

			// 按材料名称排序，再按日期排序
			sort.Slice(statistics, func(i, j int) bool {
				// 首先按材料名称排序
				if statistics[i].Cl != statistics[j].Cl {
					return statistics[i].Cl < statistics[j].Cl
				}
				// 如果材料名称相同，则按日期排序
				layout := "2006/1/2 15:04:05"
				ti, _ := time.Parse(layout, statistics[i].Data)
				tj, _ := time.Parse(layout, statistics[j].Data)
				return ti.Before(tj)
			})

			context.JSON(http.StatusOK, statistics)
		})

		//查询米游社背包信息
		BagStatistics.GET("/getBagInfo", func(context *gin.Context) {
			// 显式身份由账户中心校验并读取对应 CK，无参数请求继续兼容默认账户。
			manager, err := MysSignIn.DefaultManager()
			if err != nil {
				context.JSON(http.StatusServiceUnavailable, gin.H{"message": err.Error()})
				return
			}
			identity, err := manager.ResolveRequestIdentity(context.Request.URL.Query(), true)
			if err != nil {
				context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
				return
			}
			getBagInfo, _, err := config.GetBagInfoForIdentity(identity)
			if err != nil {
				context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
				return
			}
			getBagInfo = BackpackStatistics.GroupBagInfoByMaterialCategory(getBagInfo)

			context.JSON(http.StatusOK, getBagInfo)
		})

		// 删除关注的材料
		BagStatistics.DELETE("/DELETE", BackpackStatistics.DeleteService)
		//添加关注的材料
		BagStatistics.POST("/ADD", BackpackStatistics.AddService)
		//清空所有
		BagStatistics.POST("/CLEAR", BackpackStatistics.ClearAllService)

		//查询摩拉收益
		BagStatistics.GET("/Morale", task.QueryMoraleRecord)

		//查询怪物击杀摩拉统计
		BagStatistics.GET("/MoraleMonsterBook", task.QueryMoraleMonsterBook)

		//查询摩拉收益来源统计
		BagStatistics.GET("/MoraleIncomeBook", task.QueryMoraleIncomeBook)

		//更新摩拉收益
		BagStatistics.POST("/updateMorale", task.UpdateMoraleRecord)
		// 新页面异步提交并查询进度，历史同步接口继续保留。
		BagStatistics.POST("/moraleJobs", task.StartMoraleJobHandler)
		BagStatistics.GET("/moraleJobs/:jobId", task.GetMoraleJobHandler)

	}

	// 吃药统计按当前脚本目录中的账号文件分别读取，保留无参数的默认账户接口。
	needAuth.GET("/EatStatistics/accounts", bgiStatus.EatStatisticsAccounts)
	needAuth.GET("/EatStatistics", bgiStatus.EatStatisticsList)

	//检查背包材料是否超过8000
	needAuth.GET("/checkBag", func(context *gin.Context) {
		checkBag, err := bgiStatus.CheckBag()
		if err != nil {
			context.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		context.JSON(http.StatusOK, checkBag)
	})

	// 清理仍启用的本地统计来源，历史原神背包记录由后端保留。
	needAuth.POST("/deleteBag", func(context *gin.Context) {
		isOk := bgiStatus.DeleteBagStatistics()

		data := gin.H{
			"message": isOk,
		}

		context.JSON(http.StatusOK, data)
	})

	//启动配置组
	needAuth.POST("/startGroups", func(context *gin.Context) {

		var data []string
		err := context.BindJSON(&data)
		if err != nil {
			fmt.Println("err:", err)
			context.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "请求参数错误"})
			return
		}

		err = task.StartGroups(data)
		if err != nil {
			context.JSON(http.StatusOK, gin.H{"status": "error", "message": err.Error()})
			return
		}
		context.JSON(http.StatusOK, gin.H{"status": "success", "message": "Success"})
	})

	//查询狗粮日志
	needAuth.GET("/getAutoArtifactsPro", func(context *gin.Context) {

		pro, err := bgiStatus.GetAutoArtifactsPro()

		// 获取本地版本号用于页面标题。
		version := bgiStatus.ReadVersion(fmt.Sprintf("%s\\User\\JsScript\\AAA-Artifacts-Bulk-Supply", config.Cfg.BetterGIAddress))

		// 狗粮脚本版本状态改为后台缓存刷新：查询远程 repo.json 在网络不佳时可能挂起很久，
		// 这里只读缓存并按需触发后台更新，保证读取最新版永远不会阻塞收益数据展示。
		jsVersion := getCachedScriptHouseJsVersion("AAA-Artifacts-Bulk-Supply")

		if err != nil {
			// 传递给模板
			context.JSON(http.StatusInternalServerError, gin.H{
				"title":     "狗粮批发-联机收益查询" + "【" + version + "】",
				"JsVersion": jsVersion,
				"items":     nil,
			})

			return
		}

		context.JSON(http.StatusOK, gin.H{
			"title":     "狗粮批发-联机收益查询" + "【" + version + "】",
			"JsVersion": jsVersion,
			"items":     pro,
		})

	})

	//查询狗粮日志
	needAuth.GET("/getAutoArtifactsPro2", func(context *gin.Context) {

		fileName := context.Query("fileName")
		if fileName == "" {
			context.JSON(http.StatusBadRequest, gin.H{"error": "fileName不能为空"})
			return
		}
		data, err := bgiStatus.GetAutoArtifactsPro2(fileName)

		// 判断是否请求 JSON 数据
		fmt.Println("=============", context.Query("json"))
		if context.Query("json") == "1" {
			if err != nil {
				context.JSON(http.StatusInternalServerError, gin.H{"error": "读取失败"})
				return
			}
			context.JSON(http.StatusOK, data)
			return
		}

		context.JSON(http.StatusOK, gin.H{
			"items": data,
		})

	})

	//查询收获前10的材料
	needAuth.GET("/logAnalysis", func(context *gin.Context) {
		fileName := context.Query("file")

		res := bgiStatus.LogAnalysis(fileName)

		context.JSON(200, res)

	})

	//备份文件
	needAuth.POST("/backup", func(context *gin.Context) {
		err := bgiStatus.Backup()
		if err != nil {
			context.JSON(http.StatusBadRequest, gin.H{"status": "received", "data": err})
			return
		}
		context.JSON(http.StatusOK, gin.H{"status": "received", "data": "备份成功"})
	})

	//获取仓库提交记录
	needAuth.GET("/gitLog", func(context *gin.Context) {

		gitLog := ScriptRepo.Read()
		context.JSON(http.StatusOK, gin.H{
			"gitLog": gitLog,
		})
	})

	// 获取仓库真实提交记录：HTTP 读取远程平台，不触碰本地 Git 仓库。
	needAuth.GET("/gitCommits", warehouse.GitCommits)

	// 统计配置组执行时间 - 返回JSON
	needAuth.GET("/other", func(context *gin.Context) {
		var otherGroup sync.WaitGroup
		otherGroup.Add(2)
		fileName := context.Query("file")

		var (
			GroupTime  []bgiStatus.LogAnalysis2Struct
			signLog    string
			groupPInfo string
		)

		//获取配置组执行时长
		go func() {
			defer otherGroup.Done()
			GroupTime, _ = bgiStatus.GroupTime(fileName)
		}()

		//获取今天执行配置组
		go func() {
			defer otherGroup.Done()
			groupPInfo = bgiStatus.GetGroupPInfo()
		}()

		otherGroup.Wait() // 等待所有 goroutine 完成

		context.JSON(http.StatusOK, gin.H{
			"GroupTime":  GroupTime,
			"signLog":    signLog,
			"groupPInfo": groupPInfo,
		})
	})

	needAuth.POST("/archive", func(c *gin.Context) {
		var req bgiStatus.LogAnalysis2Struct
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(400, gin.H{"error": "参数解析失败: " + err.Error()})
			return
		}
		bgiStatus.Archive(req)

		bgiStatus.InitBgiLogStatus()

		c.String(200, fmt.Sprintf("成功归档"))
	})

	//日志分析
	needAuth.GET("/LogAnalysis2Page", func(context *gin.Context) {
		fileName := context.Query("file")
		if fileName == "" {
			context.String(http.StatusBadRequest, "缺少 file 参数")
			return
		}

		results := bgiStatus.LogAnalysis2(fileName)

		context.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
	})

	needAuth.GET("/LogAnalysis2EfficiencyRoutes", func(context *gin.Context) {
		fileName := context.Query("file")
		if fileName == "" {
			context.String(http.StatusBadRequest, "缺少 file 参数")
			return
		}

		results := bgiStatus.LogAnalysis2EfficiencyRoutes(fileName)
		context.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
	})

	// 获取当前生效的错误关键字列表，同时返回默认列表，供前端展示和重置参考。
	needAuth.GET("/errorKeywords", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"keywords": bgiStatus.GetErrorKeywords(),
			"defaults": bgiStatus.GetDefaultErrorKeywords(),
		})
	})

	// 保存用户自定义的错误关键字列表，覆盖写入 autoBgi_config 并立即生效。
	needAuth.POST("/errorKeywords", func(c *gin.Context) {
		var body struct {
			Keywords []string `json:"keywords"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "参数解析失败: " + err.Error()})
			return
		}
		if err := bgiStatus.SaveErrorKeywords(body.Keywords); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败: " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"keywords": bgiStatus.GetErrorKeywords()})
	})

	// 重置错误关键字为内置默认列表，同时删除 autoBgi_config 中的自定义记录。
	needAuth.POST("/errorKeywords/reset", func(c *gin.Context) {
		defaults := bgiStatus.ResetErrorKeywords()
		c.JSON(http.StatusOK, gin.H{"keywords": defaults})
	})

	// 脚本屋统一通过 HTTP 压缩包完成查询、安装、更新、删除和历史回滚。
	newScriptHouse := needAuth.Group("/newScriptHouse")
	{
		// 近期提交只在用户打开详情时查询，不增加脚本列表刷新的网络请求。
		registerScriptUpdateRoutes(newScriptHouse)
		newScriptHouse.GET("/jsNames", warehouse.NewScriptHouseJsNames)
		newScriptHouse.GET("/scripts", warehouse.NewScriptHouseScripts)
		newScriptHouse.POST("/subscribe", warehouse.NewScriptHouseSubscribe)
		newScriptHouse.POST("/update/:name", warehouse.NewScriptHouseUpdate)
		newScriptHouse.POST("/batchUpdate", warehouse.NewScriptHouseBatchUpdate)
		newScriptHouse.POST("/delete", warehouse.NewScriptHouseDelete)
		newScriptHouse.GET("/history", warehouse.NewScriptHouseHistory)
		newScriptHouse.POST("/rollback", warehouse.NewScriptHouseRollback)
	}

}
