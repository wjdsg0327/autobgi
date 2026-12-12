package task

import (
	"auto-bgi/MysSignIn"
	"auto-bgi/config"
	"auto-bgi/genshin/mysaccount"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// startMoraleJob 仅适配宿主同步器；CK 固定在内存闭包里，不落入任务状态或浏览器存储。
func startMoraleJob(selection mysaccount.Selection, cookie, source string) (mysaccount.DiaryJob, *mysaccount.DiaryJobs, error) {
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		return mysaccount.DiaryJob{}, nil, err
	}
	jobs := manager.DiaryJobs()
	job, err := manager.StartDiaryJob(selection, source, func(progress func(mysaccount.DiaryResult)) mysaccount.DiaryResult {
		role := config.GameRoleInfo{GameId: selection.UID, Region: selection.Region}
		return rankWithDiaryProgress(role, cookie, selection.AccountID, progress)
	})
	return job, jobs, err
}

// waitMoraleJob 兼容旧同步入口和定时逐角色执行；等待任务终态后才开始下一角色。
func waitMoraleJob(jobs *mysaccount.DiaryJobs, id string) MoraleUpdateResult {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, ok := jobs.Get(id)
		if !ok {
			return failedMoraleUpdate("账户已删除或更新任务已失效")
		}
		if job.Result.Status != "queued" && job.Result.Status != "running" {
			return job.Result
		}
		<-ticker.C
	}
}

// StartMoraleJobHandler 新页面使用短请求提交任务，旧 updateMorale 同步协议保持兼容。
func StartMoraleJobHandler(c *gin.Context) {
	identity, err := resolveMoraleIdentity(c, true)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	selection := mysaccount.Selection{AccountID: identity.AccountID, UID: identity.UID, Region: identity.Region}
	job, _, err := startMoraleJob(selection, identity.Cookie, "manual")
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"data": job})
}

// GetMoraleJobHandler 查询校验任务自身身份，缓存损坏也能看到已经提交的结果，账户删除会清除任务。
func GetMoraleJobHandler(c *gin.Context) {
	selection, explicit, err := mysaccount.ParseSelection(c.Request.URL.Query())
	if err != nil || !explicit {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请完整提供账户、UID 和区服"})
		return
	}
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	job, ok := manager.DiaryJobs().Get(c.Param("jobId"))
	if !ok || job.Selection != selection {
		c.JSON(http.StatusNotFound, gin.H{"error": "该账户角色的更新任务不存在或已失效"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": job})
}
