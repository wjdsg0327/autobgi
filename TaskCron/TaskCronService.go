package TaskCron

import (
	"auto-bgi/ScriptManagement" // 读取持久化脚本队列供定时任务选择。
	"auto-bgi/autoLog"
	"auto-bgi/models"
	"github.com/gin-gonic/gin"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// 列出任务
func List(c *gin.Context) {
	list, err := Tm.List()
	if err != nil {
		// 服务端读库失败时返回错误，空列表仅表示确实没有任务。
		c.String(500, "查询定时任务失败")
		return
	}
	// 有计划时间的活动任务在前，暂停任务最后，同一时间按主键稳定排列。
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if (a.Status == 1) != (b.Status == 1) {
			return a.Status == 1
		}
		if (a.Next == "") != (b.Next == "") {
			return a.Next != ""
		}
		if a.Next != b.Next {
			return a.Next < b.Next
		}
		return a.ID < b.ID
	})
	// 以公开摘要返回监控字段，密文与本次写入的 API Key 都不进入响应。
	items := make([]taskListItem, 0, len(list))
	for _, task := range list {
		items = append(items, publicTask(task))
	}
	c.JSON(200, items)
}

func CronAdd(c *gin.Context) {
	var req taskWriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.String(400, "参数错误: %v", err)
		return
	}
	taskCron := req.TaskCron
	fn, ok := Task[taskCron.Name]
	if !ok {
		c.String(400, "任务名称不存在")
		return
	}
	if err := validateTaskCronDataForSave(taskCron.Name, taskCron.Data); err != nil {
		c.String(400, "任务参数错误: %v", err)
		return
	}
	if _, err := Tm.add(taskCron, fn, req.AIMonitor); err != nil {
		c.String(taskErrorStatus(err, http.StatusInternalServerError), "添加失败: %v", err)
		return
	}
	c.String(200, "任务已添加")
}

func CronRemove(c *gin.Context) {
	id := c.Query("id")

	if id == "" {
		c.String(400, "缺少参数 id")
		return
	}

	if err := Tm.Remove(id); err != nil {
		c.String(500, "删除失败: %v", err)
		return
	}
	c.String(200, "任务已删除")

}

func GetTask(context *gin.Context) {
	var taskList []TaskCronParamMeta
	for k := range Task {
		taskList = append(taskList, GetTaskCronParamMeta(k))
	}
	sort.Slice(taskList, func(i, j int) bool {
		return taskList[i].Name < taskList[j].Name
	})
	context.JSON(200, taskList)
}

// ListScriptQueues 返回定时任务页面可选择的持久化脚本队列。
func ListScriptQueues(context *gin.Context) {
	queues, err := ScriptManagement.ListQueues() // 读取脚本管理中已经保存的队列配置。
	if err != nil {                              // 数据库读取失败时返回可读的服务错误。
		context.JSON(500, gin.H{"code": 0, "error": err.Error()}) // 使用统一 JSON 错误结构。
		return                                                    // 结束失败请求。
	} // 结束队列查询错误处理。
	context.JSON(200, queues) // 直接返回队列数组，兼容前端现有列表接口风格。
}

func Update(c *gin.Context) {
	var req taskWriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.String(400, "参数错误: %v", err)
		return
	}

	newID, err := Tm.update(req.TaskCron, req.AIMonitor)
	if err != nil {
		c.String(taskErrorStatus(err, http.StatusInternalServerError), "更新失败: %v", err)
		return
	}

	// 返回新的 EntryID，前端可以据此刷新列表
	c.JSON(200, gin.H{
		"msg": "任务已更新",
		"id":  newID,
	})

}

func Pause(c *gin.Context) {
	data := c.Query("id")
	if data == "" {
		c.String(400, "缺少参数 id")
		return
	}
	id, err := strconv.Atoi(data)
	if err != nil {
		c.String(400, "id 解析失败")
		return
	}

	if err := Tm.PauseByID(id); err != nil {
		c.String(400, "暂停失败: %v", err)
		return
	}

	c.String(200, "任务已暂停")
}

func Resume(c *gin.Context) {
	data := c.Query("id")
	if data == "" {
		c.String(400, "缺少参数 id")
		return
	}
	id, err := strconv.Atoi(data)
	if err != nil {
		c.String(400, "id 解析失败")
		return
	}

	newID, err := Tm.ResumeByDBID(id)
	if err != nil {
		c.String(400, "恢复失败: %v", err)
		return
	}

	c.JSON(200, gin.H{
		"msg": "任务已恢复",
		"id":  newID,
	})
}

// 立即执行
func AtOnceRun(c *gin.Context) {
	typeName := c.Query("type")
	data := c.Query("data")

	if typeName == "" {
		autoLog.Sugar.Errorf("缺少参数 typeName")
		c.String(400, "缺少参数 typeName")
		return
	}

	f, ok := Task[typeName]
	if !ok || f == nil {
		c.String(400, "未找到任务类型: %s", typeName)
		return
	}
	// 监控只接受已保存的正整数任务 ID；不通过 URL 提交端点或密钥。
	if typeName == aiMonitorTaskName {
		id, err := strconv.Atoi(c.Query("id"))
		if err != nil || id < 1 || c.Request.URL.Query().Has("data") {
			c.String(http.StatusBadRequest, "AI监控 立即运行只接受已保存的任务 ID")
			return
		}
		if err := Tm.startManualMonitor(id); err != nil {
			c.String(taskErrorStatus(err, http.StatusInternalServerError), "%v", err)
			return
		}
		autoLog.Sugar.Infof("值班表触发: trigger=manual, DBID=%d, Name=%s", id, typeName)
		c.String(http.StatusAccepted, "AI监控已开始，请在 10 秒内切回原神。发现异常时会发送通知。")
		return
	}

	// 更新、日志清理和桌面分身任务都先校验参数，错误输入在受理前直接返回。
	if typeName == genshinUpdateTaskName || typeName == genshinPreloadTaskName || typeName == bgiLogCleanupTaskName || typeName == bgiDesktopAvatarTaskName || typeName == bgiDesktopAvatarOneDragonTaskName || typeName == moongazerTodayArtifactTaskName {
		if err := validateTaskCronDataForSave(typeName, data); err != nil {
			c.String(400, "任务参数错误: %v", err)
			return
		}
	}
	// 今日胚子检测传入任务 ID 时沿用保存的备注；无 ID 的兼容调用保持空备注。
	if typeName == moongazerTodayArtifactTaskName {
		idText := c.Query("id")
		if idText != "" {
			id, err := strconv.Atoi(idText)
			if err != nil || id < 1 {
				c.String(http.StatusBadRequest, "望月今日胚子检测任务 ID 无效")
				return
			}
			var saved models.TaskCron
			if err := models.DB.Where("id = ? AND name = ?", id, moongazerTodayArtifactTaskName).First(&saved).Error; err != nil {
				c.String(http.StatusNotFound, "未找到望月今日胚子检测任务")
				return
			}
			autoLog.Sugar.Infof("值班表触发: trigger=manual, Name=%s, DBID=%d", typeName, id)
			go runMoongazerTodayArtifactWithMark(data, strings.TrimSpace(saved.Mark))
			c.String(http.StatusAccepted, "望月今日胚子检测已开始执行")
			return
		}
	}
	// 立即执行按任务类型受理，日志只记录来源和名称。
	autoLog.Sugar.Infof("值班表触发: trigger=manual, Name=%s", typeName)
	// 先确认规则仍可运行并占用执行资格，再后台执行；立即运行不会消耗一次性排班。
	if typeName == automationRuleTaskName {
		run, err := prepareAutomationTask(data, "manual")
		if err != nil {
			autoLog.Sugar.Warnf("值班表拒绝立即启动自动化流程: %v", err)
			c.String(taskErrorStatus(err, http.StatusInternalServerError), "%v", err)
			return
		}
		go run()
		c.String(http.StatusAccepted, "自动化流程已受理，可在自动化管理的运行记录中查看结果")
		return
	}
	if typeName == "Maa Pipeline" || typeName == "启动会话程序" || typeName == genshinUpdateTaskName || typeName == genshinPreloadTaskName || typeName == bgiDesktopAvatarTaskName || typeName == bgiDesktopAvatarOneDragonTaskName || typeName == bgiDesktopAvatarLogoffTaskName {
		// 这些任务都可能等待外部会话或运行很久，立即执行接口只负责受理，避免前端超时后重复触发。
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					autoLog.Sugar.Errorf("立即执行任务[%s]异常: %v", typeName, recovered)
				}
			}()
			f(data)
		}()
		if typeName == bgiDesktopAvatarTaskName || typeName == bgiDesktopAvatarOneDragonTaskName || typeName == bgiDesktopAvatarLogoffTaskName {
			// 桌面分身任务可能等待 Windows 会话变化，只确认受理并引导查看运行日志。
			c.String(http.StatusAccepted, "%s 已受理，请在运行日志中查看结果", typeName)
		} else {
			c.String(202, "%s 已开始执行，请在运行日志中查看结果", typeName)
		}
		return
	}

	f(data)

	c.String(200, "任务已执行")
}
