package menu

import (
	"auto-bgi/AbgiBot"
	"auto-bgi/MaaRuntime"
	"auto-bgi/Notice"
	"auto-bgi/OneRemote"
	"auto-bgi/abgiAi"
	"auto-bgi/abgiObs"
	"auto-bgi/abgiSSE" // 保存全局配置后同步联机空房检测。
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/bgiStatus/pickUpList"
	"auto-bgi/config"
	"auto-bgi/control"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// 脚本屋、配置和 AI 技能路由。
func registerConfigRoutes(needAuth *gin.RouterGroup) {
	//bgi配置
	bgiConfigCotroller := needAuth.Group("/bgiConfig")
	{
		//查询所有配置文件
		bgiConfigCotroller.GET("/allConfig", bgiStatus.ReadBgiConfigAll)
		//查询配置文件
		bgiConfigCotroller.GET("/findConfig", bgiStatus.ReadBgiConfig)
		//保存配置文件
		bgiConfigCotroller.POST("/saveConfig", bgiStatus.ModifyBgiConfig)
		//读取 BetterGI 独立任务的全局配置。
		bgiConfigCotroller.GET("/taskSettings", bgiStatus.ReadBgiTaskSettings)
		//保存 BetterGI 独立任务的全局配置。
		bgiConfigCotroller.PUT("/taskSettings", bgiStatus.ModifyBgiTaskSettings)
		//新版一条龙编辑器
		bgiConfigCotroller.GET("/options", bgiStatus.ReadBgiConfigOptions)
		//凯瑟琳值班表读取指定一条龙中的配置组
		bgiConfigCotroller.GET("/groups", bgiStatus.ReadBgiConfigGroups)
		bgiConfigCotroller.POST("/createConfig", bgiStatus.CreateBgiConfig)
		bgiConfigCotroller.POST("/renameConfig", bgiStatus.RenameBgiConfig)
		bgiConfigCotroller.POST("/deleteConfig", bgiStatus.DeleteBgiConfig)
		// 自动拾取名单直接读写 BetterGI User 目录下的原生文件。
		bgiConfigCotroller.GET("/autoPick", pickUpList.GetAutoPick)
		bgiConfigCotroller.PUT("/autoPick", pickUpList.PutAutoPick)

	}

	//查询配置文件
	needAuth.GET("/config", func(context *gin.Context) {
		cfg := config.Cfg
		autoStartEnabled, err := control.IsAutoStartEnabled()
		if err != nil {
			autoLog.Sugar.Errorf("读取开机自启动状态失败: %v", err)
		} else {
			cfg.Control.AutoStart = autoStartEnabled
		}
		clearSensitiveConfig(&cfg)
		cfg.WebTheme = config.NormalizeWebTheme(cfg.WebTheme)
		context.JSON(http.StatusOK, gin.H{"status": "success", "data": cfg})
	})

	// 网页主题即时切换保存接口，无需提交全量配置表单
	needAuth.POST("/setWebTheme", func(c *gin.Context) {
		var req struct {
			WebTheme string `json:"WebTheme"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
			return
		}
		normalized := config.NormalizeWebTheme(req.WebTheme)
		updated := config.Cfg
		updated.WebTheme = normalized
		data, err := json.MarshalIndent(updated, "", "  ")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "序列化配置失败", "error": err.Error()})
			return
		}
		if err := os.WriteFile(filepath.Join(".", "main.json"), data, 0644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "保存主题配置失败", "error": err.Error()})
			return
		}
		_ = config.ReloadConfig()
		c.JSON(http.StatusOK, gin.H{"status": "success", "webTheme": normalized})
	})

	//aBgi配置保存
	needAuth.POST("/saveConfig", func(c *gin.Context) {
		var newConfig config.Config
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "读取参数失败", "error": err.Error()})
			return
		}

		if err := json.Unmarshal(body, &newConfig); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
			return
		}
		var rawConfig map[string]json.RawMessage
		_ = json.Unmarshal(body, &rawConfig)
		// 全局保存与独立联机设置共用锁，避免旧快照覆盖新房间或恢复已取消的检测。
		unlockOnlineFallback := abgiSSE.LockOnlineFallbackConfig()
		defer unlockOnlineFallback()
		// 全局页面不修改更新仓库，并与独立仓库保存串行执行，保留最新选择及自定义项。
		unlockBGIUpdate := config.LockBGIUpdateConfig()
		defer unlockBGIUpdate()
		config.PreserveBGIUpdateConfig(&newConfig.BGIUpdate, config.Cfg.BGIUpdate)
		// 保存前记录检测设置，其他配置的保存不应延长当前检测周期。
		previousOnlineFallback := config.Cfg.OnlineFallback
		// 保留旧客户端未提交的联机设置，并在落盘之前验证间隔、房间和脚本。
		if err := config.PreserveOnlineFallback(&newConfig.OnlineFallback, config.Cfg.OnlineFallback, rawConfig); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		// 未修改检测设置时允许保留已删除的脚本，避免阻止旧页面保存其他配置。
		if newConfig.OnlineFallback != previousOnlineFallback {
			if err := abgiSSE.ValidateOnlineFallbackConfig(newConfig.OnlineFallback); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
				return
			}
		}
		// 按字段兼容旧页面保存，并在实际应用配置之前验证工坊目标。
		if err := config.PreserveBgiCloseControl(&newConfig.Control, config.Cfg.Control, rawConfig); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		config.PreserveWebTheme(&newConfig.WebTheme, config.Cfg.WebTheme, rawConfig)
		if err := preserveSensitiveConfig(&newConfig, config.Cfg, rawConfig); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		// 保存前校验“我的”菜单，避免非法配置在下次重启时导致官方菜单同步失败。
		if err := config.ValidateQQBotCustomMenus(newConfig.Notice.QQBot.CustomMenus); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		// 只在“我的”菜单实际变化时触发 QQ 平台同步，避免普通配置保存触发官方接口限频。
		qqBotMenuChanged := !reflect.DeepEqual(config.Cfg.Notice.QQBot.CustomMenus, newConfig.Notice.QQBot.CustomMenus)
		normalizedOneRemote, err := OneRemote.ValidateAndApplyOneRemoteConfig(newConfig.OneRemote)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, OneRemote.ErrFirewallUnsafe) {
				status = http.StatusServiceUnavailable
			}
			c.JSON(status, gin.H{"message": "RDP 安全配置应用失败", "error": err.Error()})
			return
		}
		newConfig.OneRemote = normalizedOneRemote

		previousAutoStart, err := control.IsAutoStartEnabled()
		if err != nil {
			autoLog.Sugar.Errorf("读取当前开机自启动状态失败，回退使用配置值: %v", err)
			previousAutoStart = config.Cfg.Control.AutoStart
		}
		previousAutoStartArgs := config.Cfg.Control.AutoStartArgs
		if err := control.SetAutoStart(newConfig.Control.AutoStart, newConfig.Control.AutoStartArgs); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "设置开机自启动失败", "error": err.Error()})
			return
		}

		// 序列化为JSON字符串，格式化输出
		data, err := json.MarshalIndent(newConfig, "", "  ")
		if err != nil {
			if rollbackErr := control.SetAutoStart(previousAutoStart, previousAutoStartArgs); rollbackErr != nil {
				autoLog.Sugar.Errorf("回滚开机自启动失败: %v", rollbackErr)
			}
			c.JSON(http.StatusInternalServerError, gin.H{"message": "序列化失败", "error": err.Error()})
			return
		}

		// 写入 main.json，路径可以自定义，这里示例写当前运行目录
		filePath := filepath.Join(".", "main.json")
		err = os.WriteFile(filePath, data, 0644)
		if err != nil {
			if rollbackErr := control.SetAutoStart(previousAutoStart, previousAutoStartArgs); rollbackErr != nil {
				autoLog.Sugar.Errorf("回滚开机自启动失败: %v", rollbackErr)
			}
			c.JSON(http.StatusInternalServerError, gin.H{"message": "写文件失败", "error": err.Error()})
			return
		}

		fmt.Println("配置保存成功")

		//重新加载配置文件
		_ = config.ReloadConfig()
		if qqBotMenuChanged {
			// QQ 菜单接口是整体覆盖且存在调用频率限制，因此只同步本次发生变化的菜单。
			go func() {
				if err := AbgiBot.SyncQQBotMenu(); err != nil {
					autoLog.Sugar.Warnf("配置保存后同步官方 QQ 自定义菜单失败: %v", err)
				} else {
					autoLog.Sugar.Infof("配置保存后官方 QQ 自定义菜单同步成功")
				}
			}()
		}
		// 配置成功落盘后才更新运行中的计时，保存失败不会改变当前会话。
		if config.Cfg.OnlineFallback != previousOnlineFallback {
			abgiSSE.ApplyOnlineFallbackConfig(config.Cfg.OnlineFallback)
		}
		// 独立配置已落盘并应用，其他模块的耗时重配置无需继续占用保存锁。
		unlockBGIUpdate()
		unlockOnlineFallback()
		Notice.CleanupNoticeTemplateBackgrounds() // 配置保存后清理过期且未被当前模板引用的背景图。
		if err := abgiObs.Reconfigure(); err != nil {
			autoLog.Sugar.Warnf("OBS 配置已保存，但重新连接失败: %v", err)
		}
		if err := OneRemote.ApplyConfig(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"message": "RDP 安全配置应用失败", "error": err.Error()})
			return
		}
		if !config.Cfg.Maa.Enable {
			MaaRuntime.DefaultService.Shutdown()
		}
		if config.Cfg.AbgiAiConfig.IsAbgiAi {
			if _, err := abgiAi.ReloadDefaultService(context.Background()); err != nil {
				autoLog.Sugar.Errorf("AI 配置刷新失败: %v", err)
			}
		}
		time.Sleep(1 * time.Second)

		//// 调用 run_auto_bgi.vbs 脚本来启动新的 auto-bgi.exe 程序
		//if err := tools.RestartProgram(); err != nil {
		//	autoLog.Sugar.Error(err.Error())
		//}

		c.JSON(http.StatusOK, gin.H{"status": "success", "message": "配置保存成功"})

	})

	aiController := needAuth.Group("/ai")
	{
		aiController.GET("/status", abgiAi.AiStatus)
		aiController.POST("/memory/clear", abgiAi.ClearAiMemory)
		aiController.POST("/combat-strategy", abgiAi.CombatStrategyAgentHandler)
		aiController.POST("/combat-strategy/chat", abgiAi.CombatStrategyChatHandler)         // 提供带服务端首轮调度证据的只读策略问答。
		aiController.POST("/combat-strategy/from-log", abgiAi.CombatLogStrategyAgentHandler) // 使用当前执行日志生成经过校验的四人队伍策略。
		// 日志优化分离只读定位、只读分析和显式确认覆盖，全部沿用现有鉴权。
		aiController.POST("/combat-strategy/log-optimization/candidates", abgiAi.CombatLogOptimizationCandidatesHandler)
		aiController.POST("/combat-strategy/log-optimization/analyze", abgiAi.CombatLogOptimizationAnalyzeHandler)
		aiController.POST("/combat-strategy/log-optimization/apply", abgiAi.CombatLogOptimizationApplyHandler)
		aiController.POST("/js-script/chat/stream", abgiAi.JsScriptChatStream)
		aiController.POST("/js-script/chat/reset", abgiAi.JsScriptChatReset)
		aiController.POST("/chat/stream", func(c *gin.Context) {
			var req aiChatRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
				return
			}

			if !config.Cfg.AbgiAiConfig.IsAbgiAi {
				c.JSON(http.StatusBadRequest, gin.H{"message": "AI 未启用，请先在 AbgiAiConfig 中开启"})
				return
			}

			req.Message = strings.TrimSpace(req.Message)
			if req.Message == "" {
				c.JSON(http.StatusBadRequest, gin.H{"message": "message 不能为空"})
				return
			}

			// 先检查是否有关键词匹配的技能
			if answer, matched, err := abgiAi.RunMatchedSkill(c.Request.Context(), req.Message); matched {
				if err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
					return
				}
				c.Header("Content-Type", "text/plain; charset=utf-8")
				c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
				c.Header("Pragma", "no-cache")
				c.Header("X-Accel-Buffering", "no")
				c.Status(http.StatusOK)
				if err := writeStreamText(c.Writer, answer); err != nil {
					autoLog.Sugar.Errorf("AI 流式输出失败: %v", err)
				}
				return
			}

			answer, err := abgiAi.AskByMode(c.Request.Context(), req.Mode, req.Message)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
				return
			}

			c.Header("Content-Type", "text/plain; charset=utf-8")
			c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
			c.Header("Pragma", "no-cache")
			c.Header("X-Accel-Buffering", "no")
			c.Status(http.StatusOK)

			if err := writeStreamText(c.Writer, answer); err != nil {
				autoLog.Sugar.Errorf("AI 流式输出失败: %v", err)
			}
		})
	}

	skillController := needAuth.Group("/skill")
	{
		skillController.GET("/list", abgiAi.SkillList)
		skillController.GET("/detail", abgiAi.SkillDetail)
		skillController.POST("/create", abgiAi.SkillCreate)
		skillController.POST("/update", abgiAi.SkillUpdate)
		skillController.DELETE("/delete", abgiAi.SkillDelete)
		skillController.POST("/toggle", abgiAi.SkillToggle)
		skillController.POST("/run", abgiAi.SkillRun)
		skillController.POST("/runStream", abgiAi.SkillRunStream)
		skillController.GET("/runLogs", abgiAi.SkillRunLogs)
		skillController.DELETE("/clearLogs", abgiAi.SkillClearLogs)
		skillController.GET("/export", abgiAi.SkillExport)
		skillController.GET("/exportAll", abgiAi.SkillExportAll)
		skillController.POST("/import", abgiAi.SkillImport)
	}

}
