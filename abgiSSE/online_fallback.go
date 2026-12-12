package abgiSSE

import (
	"auto-bgi/ScriptManagement"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/models"
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// fallbackConfigSaveMu 串行保存联机设置和全局配置，防止旧快照覆盖新设置。
var fallbackConfigSaveMu sync.Mutex

// startFallbackScript 保留可替换的启动入口，便于验证空房回退只提交一次启动请求。
var startFallbackScript = func(id uint) (models.ScriptEntry, error) {
	return ScriptManagement.StartByID(id)
}

// queryFallbackRooms 隔离远端查询，回归验证时无需连接真实房间。
var queryFallbackRooms = QueryOnlineRooms

// LockOnlineFallbackConfig 共用保存锁，返回幂等释放函数以便落盘后提前释放。
func LockOnlineFallbackConfig() func() {
	fallbackConfigSaveMu.Lock()
	return sync.OnceFunc(fallbackConfigSaveMu.Unlock)
}

// onlineRoomCredentials 只在锁内读取凭据，网络查询不阻塞配置保存。
func onlineRoomCredentials() (secretKey, uid string) {
	fallbackConfigSaveMu.Lock()
	defer fallbackConfigSaveMu.Unlock()
	return config.Cfg.Account.SecretKey, config.Cfg.Account.Uid
}

// ValidateOnlineFallbackConfig 检查启用配置对应的工坊脚本确实存在。
func ValidateOnlineFallbackConfig(value config.OnlineFallback) error {
	if err := config.ValidateOnlineFallback(value); err != nil {
		return err
	}
	if value.Enabled {
		if _, err := ScriptManagement.Get(value.ScriptID); err != nil {
			return fmt.Errorf("空房执行脚本无效: %w", err)
		}
	}
	return nil
}

// GetOnlineFallbackConfig 返回已保存设置，兼容尚未包含该配置的旧版本数据。
func GetOnlineFallbackConfig(c *gin.Context) {
	fallbackConfigSaveMu.Lock()
	value := config.NormalizeOnlineFallback(config.Cfg.OnlineFallback)
	fallbackConfigSaveMu.Unlock()
	c.JSON(http.StatusOK, gin.H{"code": 1, "data": value})
}

// PutOnlineFallbackConfig 仅更新空房检测设置，保存成功后重新计算检测间隔。
func PutOnlineFallbackConfig(c *gin.Context) {
	var value config.OnlineFallback
	if err := c.ShouldBindJSON(&value); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "房间无人执行脚本配置格式错误"})
		return
	}
	// 关闭且未填写间隔时补充默认值，启用请求必须提交合法间隔。
	if !value.Enabled {
		value = config.NormalizeOnlineFallback(value)
	}
	if err := ValidateOnlineFallbackConfig(value); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	// 先持久化再调整计时，写入失败时恢复内存中的原配置。
	fallbackConfigSaveMu.Lock()
	// 按空房设置锁、全局配置锁的顺序保存，防止整份配置覆盖最新仓库选择。
	unlockBGIUpdate := config.LockBGIUpdateConfig()
	previous := config.Cfg.OnlineFallback
	config.Cfg.OnlineFallback = value
	if err := config.WriteConfig(); err != nil {
		config.Cfg.OnlineFallback = previous
		unlockBGIUpdate()
		fallbackConfigSaveMu.Unlock()
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存空房检测设置失败"})
		return
	}
	unlockBGIUpdate()
	ApplyOnlineFallbackConfig(value)
	fallbackConfigSaveMu.Unlock()
	c.JSON(http.StatusOK, gin.H{"code": 1, "message": "空房检测设置已保存", "data": value})
}

// ApplyOnlineFallbackConfig 更新尚未发车的当前连接，已经发车的连接不会重新进入等待。
func ApplyOnlineFallbackConfig(value config.OnlineFallback) {
	abgiClientMu.Lock()
	defer abgiClientMu.Unlock()
	if abgiClient != nil {
		scheduleOnlineFallbackLocked(abgiClient, value)
	}
}

// cancelOnlineFallbackLocked 同时取消定时和请求，使已返回但尚未处理的旧结果失效。
func cancelOnlineFallbackLocked(client *AbgiClient) {
	if client == nil {
		return
	}
	client.fallbackGeneration++
	if client.fallbackTimer != nil {
		client.fallbackTimer.Stop()
		client.fallbackTimer = nil
	}
	if client.fallbackCancel != nil {
		client.fallbackCancel()
		client.fallbackCancel = nil
	}
	client.fallbackChecking = false
}

// scheduleOnlineFallbackLocked 每轮查询结束后等待完整间隔，保证查询不会重叠。
func scheduleOnlineFallbackLocked(client *AbgiClient, value config.OnlineFallback) {
	cancelOnlineFallbackLocked(client)
	if client.dispatched || !value.Enabled || config.ValidateOnlineFallback(value) != nil {
		return
	}
	generation := client.fallbackGeneration
	client.fallbackTimer = time.AfterFunc(time.Duration(value.TimeoutMinutes)*time.Minute, func() {
		runOnlineFallback(client, generation, value)
	})
}

// markOnlineDispatched 和到期回调争用同一锁，确保发车与兜底只会有一个生效。
func markOnlineDispatched(client *AbgiClient) bool {
	abgiClientMu.Lock()
	defer abgiClientMu.Unlock()
	if abgiClient != client {
		return false
	}
	client.dispatched = true
	cancelOnlineFallbackLocked(client)
	return true
}

// runOnlineFallback 在锁外查询人数，仅当前会话确认目标房间为空时才退出匹配。
func runOnlineFallback(client *AbgiClient, generation uint64, value config.OnlineFallback) {
	abgiClientMu.Lock()
	if abgiClient != client || client.dispatched || client.fallbackGeneration != generation || client.fallbackChecking {
		abgiClientMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	client.fallbackCancel = cancel
	client.fallbackChecking = true
	abgiClientMu.Unlock()
	defer cancel()

	// 查询异常或目标消失都不是空房；人数直接采用服务端显示的总人数。
	rooms, err := queryFallbackRooms(ctx)
	var target *OnlineUser
	if err == nil {
		for i := range rooms {
			if rooms[i].GroupID == value.GroupID && value.GroupID != 0 {
				target = &rooms[i]
				break
			}
		}
		if target == nil {
			err = fmt.Errorf("未找到目标房间 %d", value.GroupID)
		} else if target.Count < 0 {
			err = fmt.Errorf("目标房间人数无效")
		}
	}

	// 查询期间可能发生发车、保存或重连，应用结果前再次校验连接及代数。
	abgiClientMu.Lock()
	if abgiClient != client || client.dispatched || client.fallbackGeneration != generation {
		abgiClientMu.Unlock()
		return
	}
	if err != nil || target.Count > 0 {
		scheduleOnlineFallbackLocked(client, value)
		abgiClientMu.Unlock()
		if err != nil && autoLog.Sugar != nil {
			autoLog.Sugar.Warnf("检测房间 %d 人数失败，将在 %d 分钟后重试: %v", value.GroupID, value.TimeoutMinutes, err)
		}
		return
	}
	// 与正常发车互斥地摘除连接，后续旧查询和迟到发车消息均不能再启动任务。
	abgiClient = nil
	connectionEpoch++
	epoch := connectionEpoch
	cancelOnlineFallbackLocked(client)
	setStatus("指定房间无人，已下线执行工坊脚本")
	abgiClientMu.Unlock()
	// 计时回调在后台执行，先关闭连接再启动脚本；失败不会重复尝试。
	client.close()
	item, err := startFallbackScript(value.ScriptID)
	if err != nil {
		setOnlineFallbackResult(epoch, "指定房间无人，工坊脚本启动失败")
		if autoLog.Sugar != nil {
			autoLog.Sugar.Errorf("房间 %d 无人，启动凯瑟琳工坊脚本失败: %v", value.GroupID, err)
		}
		return
	}
	setOnlineFallbackResult(epoch, "指定房间无人，工坊脚本已启动")
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("房间 %d 无人，已下线并启动凯瑟琳工坊脚本: %s", value.GroupID, item.Nickname)
	}
}

// setOnlineFallbackResult 只更新本次下线的状态，防止慢启动结果覆盖后续新连接。
func setOnlineFallbackResult(epoch uint64, status string) {
	abgiClientMu.Lock()
	defer abgiClientMu.Unlock()
	if abgiClient == nil && connectionEpoch == epoch {
		setStatus(status)
	}
}
