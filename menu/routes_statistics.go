package menu

import (
	"auto-bgi/BackpackStatistics"
	"auto-bgi/JsScript/AutoHoeingOneDragon"
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/MysSignIn"
	"auto-bgi/ScriptRepo"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/genshin/hoeinganalysis"
	"auto-bgi/genshin/mysaccount"
	"auto-bgi/models"
	"auto-bgi/task"
	"auto-bgi/warehouse"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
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

	// 锄地收益分析按配置组日志、完整路线库和账户中心解析出的原神 UID 生成只读结果。
	needAuth.GET("/autoHoeingOneDragon/groupMoraleAnalysis", groupMoraleAnalysisHandler)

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

// groupMoraleAnalysisHandler 校验参数并解析 UID、账户后调用纯 Go 分析服务。
func groupMoraleAnalysisHandler(c *gin.Context) { // 处理配置组锄地收益分析请求。
	query := c.Request.URL.Query()                                                                                 // 读取原始查询参数以检测重复字段。
	for _, field := range []string{"file", "groupName", "uid", "account_id", "refresh_hour", "endBufferSeconds"} { // 校验允许重复检测的契约字段。
		if len(query[field]) > 1 { // 拒绝通过重复参数产生不确定身份或窗口。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": field + " 参数不能重复"}) // 返回参数错误。
			return                                                                                // 结束无效请求。
		} // 结束重复参数检查。
	} // 结束全部查询字段检查。
	fileName, groupName := strings.TrimSpace(query.Get("file")), strings.TrimSpace(query.Get("groupName")) // 读取日志文件和配置组名。
	if fileName == "" || groupName == "" {                                                                 // 校验必要日志参数。
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "file 和 groupName 不能为空"}) // 返回缺少参数错误。
		return                                                                                      // 结束无效请求。
	} // 结束必要参数校验。
	refreshHour := 4                                                      // 使用用户未指定时的四点刷新时刻。
	if text := strings.TrimSpace(query.Get("refresh_hour")); text != "" { // 解析可选刷新小时。
		parsed, err := strconv.Atoi(text)            // 将刷新小时解析为整数。
		if err != nil || parsed < 0 || parsed > 23 { // 拒绝超范围或非整数参数。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "refresh_hour 必须为 0 到 23 的整数"}) // 返回刷新小时错误。
			return                                                                                            // 结束无效请求。
		} // 结束刷新小时校验。
		refreshHour = parsed // 保存请求刷新时刻。
	} // 结束刷新小时读取。
	endBuffer := 3                                                            // 使用用户未指定时的三秒路线结束缓冲。
	if text := strings.TrimSpace(query.Get("endBufferSeconds")); text != "" { // 解析可选路线缓冲秒数。
		parsed, err := strconv.Atoi(text)             // 将缓冲秒数解析为整数。
		if err != nil || parsed < 0 || parsed > 300 { // 拒绝超范围或非整数缓冲值。
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "endBufferSeconds 必须为 0 到 300 的整数"}) // 返回缓冲参数错误。
			return                                                                                                 // 结束无效请求。
		} // 结束缓冲参数校验。
		endBuffer = parsed // 保存请求缓冲秒数。
	} // 结束缓冲参数读取。
	manager, err := MysSignIn.DefaultManager() // 获取账户中心以解析明确的米游社账户和原神角色。
	if err != nil {                            // 检查账户中心是否可用。
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "error", "message": err.Error()}) // 返回账户服务不可用。
		return                                                                                  // 结束身份解析。
	} // 结束账户中心检查。
	identity, err := resolveHoeingAnalysisIdentity(manager, query.Get("uid"), query.Get("account_id")) // 显式解析请求 UID 和可选账户。
	if err != nil {                                                                                    // 检查账户角色归属和默认身份。
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()}) // 返回身份选择错误。
		return                                                                          // 结束身份解析失败。
	} // 结束身份检查。
	result, err := hoeinganalysis.Analyze(config.Cfg.BetterGIAddress, hoeinganalysis.Request{File: fileName, GroupName: groupName, UID: identity.Role.UID, RefreshHour: refreshHour, EndBufferSeconds: endBuffer}, hoeingAnalysisDependencies()) // 调用独立锄地分析服务。
	if err != nil {                                                                                                                                                                                                                              // 检查日志、路线库或归档读取结果。
		status := http.StatusInternalServerError              // 未分类错误按服务端故障处理。
		if errors.Is(err, hoeinganalysis.ErrInvalidRequest) { // 将分析参数校验错误映射为客户端错误。
			status = http.StatusBadRequest // 返回请求参数错误状态。
		} else if errors.Is(err, hoeinganalysis.ErrNotFound) { // 将日志或配置组缺失映射为资源不存在。
			status = http.StatusNotFound // 返回资源不存在状态。
		} else if errors.Is(err, hoeinganalysis.ErrInternal) { // 将文件系统、路线库、数据库和依赖配置错误映射为服务端错误。
			status = http.StatusInternalServerError // 返回服务端错误状态。
		} // 结束分析错误分类映射。
		c.JSON(status, gin.H{"status": "error", "message": err.Error()}) // 保留原错误响应 JSON 字段并返回分类状态码。
		return                                                           // 结束失败请求。
	} // 结束分析错误处理。
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": result}) // 返回契约化分析结果。
} // 结束锄地收益分析处理器。

// resolveHoeingAnalysisIdentity 复用账户中心角色缓存校验指定 UID 属于指定账户。
func resolveHoeingAnalysisIdentity(manager *MysSignIn.Manager, requestedUID, accountID string) (identity mysaccount.Identity, err error) { // 返回通过账户中心验证的角色身份。
	requestedUID, accountID = strings.TrimSpace(requestedUID), strings.TrimSpace(accountID) // 清理显式身份参数。
	if accountID == "" {                                                                    // 未指定账户时先使用账户中心默认身份。
		identity, err = manager.ResolveDefaultIdentity(false) // 读取已保存的默认角色快照。
		if err != nil {                                       // 检查默认身份是否可用。
			return mysaccount.Identity{}, err // 返回默认账户错误。
		} // 结束默认身份读取。
		accountID = identity.AccountID // 固定后续查询使用的默认账户。
	} // 结束默认账户处理。
	if requestedUID == "" { // 未提供 UID 时沿用默认或账户指定角色。
		if accountID != identity.AccountID || identity.Role.UID == "" { // 指定账户与默认身份不同时解析账户自身选定角色。
			return manager.ResolveAccountIdentityByID(accountID, false) // 返回该账户缓存中的选定或首个角色。
		} // 结束默认角色判断。
		return identity, nil // 返回账户中心默认角色。
	} // 结束 UID 空值处理。
	roles, err := manager.RolesForAccount(accountID) // 读取指定账户已缓存的原神角色。
	if err != nil {                                  // 检查账户和角色缓存。
		return mysaccount.Identity{}, err // 返回账户缓存错误。
	} // 结束角色缓存检查。
	for _, role := range roles.Roles { // 查找请求 UID 在当前账户下的精确角色。
		if role.UID == requestedUID { // UID 完全相等才可被选择。
			return manager.ResolveAccountIdentityBySelection(accountID, role.UID, role.Region, false) // 复用账户中心最终归属校验。
		} // 结束 UID 匹配。
	} // 结束角色列表遍历。
	return mysaccount.Identity{}, fmt.Errorf("请求 UID %s 不属于米游社账户 %s", requestedUID, accountID) // 拒绝跨账户查询。
} // 结束账户身份解析。

// hoeingAnalysisDependencies 将宿主日志、路线库、模型和账户同步能力注入分析包。
func hoeingAnalysisDependencies() hoeinganalysis.Dependencies { // 建立 genshin 纯 Go 服务的宿主适配器。
	return hoeinganalysis.Dependencies{ // 返回完整依赖集合。
		ReadLogAnalysis: func(file string) ([]hoeinganalysis.GroupLog, error) { // 适配现有配置组日志解析器并传递读取错误。
			parsed, err := safeHoeingLogAnalysis2(file) // 复用现有日志解析并保护旧解析器的日期异常。
			if err != nil {                             // 检查旧解析器读取或处理日志时是否失败。
				return nil, err // 将解析故障传回分析服务归类。
			} // 结束日志解析错误检查。
			groups := make([]hoeinganalysis.GroupLog, 0, len(parsed)) // 初始化纯 Go 服务数据。
			for _, group := range parsed {                            // 遍历解析器结果。
				adapted := hoeinganalysis.GroupLog{GroupName: group.GroupName, TaskType: group.TaskType, Segments: []hoeinganalysis.LogSegment{}, Routes: []hoeinganalysis.LogRoute{}} // 映射配置组字段。
				for _, segment := range group.Segments {                                                                                                                               // 映射每个执行边界。
					adapted.Segments = append(adapted.Segments, hoeinganalysis.LogSegment{StartTime: segment.StartTime, EndTime: segment.EndTime}) // 复制分段时间。
				} // 结束配置组分段映射。
				for _, route := range group.LogAnalysis2Json { // 映射所有日志路线子任务。
					adapted.Routes = append(adapted.Routes, hoeinganalysis.LogRoute{JsonName: route.JsonName, StartTime: route.StartTime, EndTime: route.EndTime}) // 复制路线名和时间。
				} // 结束路线子任务映射。
				groups = append(groups, adapted) // 添加映射后的配置组。
			} // 结束解析器结果遍历。
			return groups, nil // 返回纯 Go 服务结构。
		},
		LoadCatalog: func(root string) ([]hoeinganalysis.CatalogRoute, []string, error) { // 适配锄地路线库解析器。
			catalog, warnings, err := AutoHoeingOneDragon.LoadRouteCatalog(root) // 递归读取完整 pathing 与 monsterInfo。
			if err != nil {                                                      // 检查路线解析错误。
				return nil, warnings, err // 返回路线库读取失败。
			} // 结束路线解析错误处理。
			result := make([]hoeinganalysis.CatalogRoute, 0, len(catalog)) // 初始化分析包路线目录。
			for _, route := range catalog {                                // 转换路线目录项。
				result = append(result, hoeinganalysis.CatalogRoute{Key: route.Key, FileName: route.FileName, Name: route.Name, ExpectedMora: route.ExpectedMora, ExpectedSmall: route.ExpectedSmall, ExpectedElite: route.ExpectedElite, ExpectedLegendary3000: route.ExpectedLegendary3000}) // 映射匹配键和收益档位。
			} // 结束路线映射。
			return result, warnings, nil // 返回完整路线目录。
		},
		QueryRefreshDay: func(uid, date string) ([]hoeinganalysis.Record, error) { // 适配按刷新日还原归档模型。
			records, err := models.QueryMoraleRefreshDay(uid, date) // 查询并还原原始明细。
			if err != nil {                                         // 检查归档展开是否完整。
				return nil, err // 返回归档缺失错误。
			} // 结束归档错误检查。
			result := make([]hoeinganalysis.Record, 0, len(records)) // 初始化分析包摩拉明细。
			for _, record := range records {                         // 映射每条明细来源。
				result = append(result, hoeinganalysis.Record{UID: record.UID, Time: record.Time, Num: record.Num, Action: record.Action, ActionID: record.ActionID}) // 复制分类与分配字段。
			} // 结束明细映射。
			return result, nil // 返回原始摩拉记录。
		},
		ClassifyReward: models.ClassifyMoraleMonsterReward, // 复用精英与小怪两档来源分类器。
		Watermark:      models.GetMoraleSyncWatermark,      // 读取指定 UID 的最新同步水位。
	} // 结束依赖集合。
} // 结束宿主分析适配器。

// safeHoeingLogAnalysis2 捕获旧日志分析器对异常日志文件日期的 panic。
func safeHoeingLogAnalysis2(file string) (groups []bgiStatus.LogAnalysis2Struct, err error) { // 安全复用 BetterGI 配置组日志解析器。
	defer func() { // 安装针对历史日志日期提取器的恢复逻辑。
		if recover() != nil { // 检查旧解析器是否发生异常。
			groups = nil                     // 清空不完整解析结果。
			err = errors.New("配置组日志解析器异常退出") // 将解析器 panic 作为服务端错误传回。
		} // 结束异常检查。
	}() // 完成异常恢复安装。
	return bgiStatus.LogAnalysis2(file), nil // 调用既有配置组日志分析器。
} // 结束安全日志分析。
