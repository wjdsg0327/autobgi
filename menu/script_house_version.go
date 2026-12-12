package menu

import (
	"sync"
	"time"

	"auto-bgi/autoLog"
	"auto-bgi/warehouse"
)

// 脚本最新版状态（最新/有更新/未知）需要请求远程脚本仓库的 repo.json，
// 网络慢或不通时单次最长可挂起约 90 秒（main 失败还会重试 release 分支）。
// 这里做进程内缓存并完全在后台刷新：数据接口只读缓存值，永远不因版本查询阻塞数据展示。
const (
	scriptHouseStateTTL        = 5 * time.Minute // 成功结果的缓存时长
	scriptHouseStateRetryAfter = time.Minute     // 失败后的重试冷却
)

var scriptHouseStateCache = struct {
	sync.Mutex
	jsVersion  string
	successAt  time.Time // 上次成功刷新时间
	failedAt   time.Time // 上次失败时间
	refreshing bool      // 是否已有后台刷新在途
}{jsVersion: "未知"}

// refreshScriptHouseJsVersionFn 独立成变量便于测试注入，避免单测触发真实网络请求。
var refreshScriptHouseJsVersionFn = refreshScriptHouseJsVersion

// getCachedScriptHouseJsVersion 立即返回缓存的版本状态；
// 缓存过期且没有在途刷新时，触发一次后台更新并继续返回当前缓存值。
func getCachedScriptHouseJsVersion(scriptName string) string {
	scriptHouseStateCache.Lock()
	defer scriptHouseStateCache.Unlock()

	expired := scriptHouseStateCache.successAt.IsZero() ||
		time.Since(scriptHouseStateCache.successAt) > scriptHouseStateTTL
	retryDue := scriptHouseStateCache.failedAt.IsZero() ||
		time.Since(scriptHouseStateCache.failedAt) > scriptHouseStateRetryAfter
	if expired && retryDue && !scriptHouseStateCache.refreshing {
		scriptHouseStateCache.refreshing = true
		go refreshScriptHouseJsVersionFn(scriptName)
	}
	return scriptHouseStateCache.jsVersion
}

// refreshScriptHouseJsVersion 在后台请求远程脚本仓库并更新缓存，warehouse 内部自带 HTTP 超时。
func refreshScriptHouseJsVersion(scriptName string) {
	// 无论如何都要释放 refreshing，保证后续还能重试
	defer func() {
		scriptHouseStateCache.Lock()
		scriptHouseStateCache.refreshing = false
		scriptHouseStateCache.Unlock()
	}()

	jsVersion := "未知"
	scriptState, found, err := warehouse.FindNewScriptHouseScriptState(scriptName)
	if err != nil {
		autoLog.Sugar.Warnf("读取狗粮脚本版本状态失败: %v", err)
	} else if found {
		switch scriptState.Mark {
		case "有更新":
			jsVersion = "有更新[" + scriptState.NewVersion + "]"
		case "无更新":
			jsVersion = "最新"
		}
	}

	scriptHouseStateCache.Lock()
	defer scriptHouseStateCache.Unlock()
	now := time.Now()
	// 失败时保留上次已知的版本状态，避免瞬时网络抖动把“最新”降级成“未知”
	if err == nil {
		scriptHouseStateCache.jsVersion = jsVersion
		scriptHouseStateCache.successAt = now
		scriptHouseStateCache.failedAt = time.Time{}
	} else {
		scriptHouseStateCache.failedAt = now
	}
}
