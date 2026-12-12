package task

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/genshin/mysaccount"
	"auto-bgi/models"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	// 每个 UID/区服独立维护限流和执行互斥，失败或限流不会影响其他角色的水位。
	moraleGuards   sync.Map
	invokeInterval = 5 * time.Minute
	// 网页和定时任务共用串行锁，同一时刻只允许一个角色执行远端翻页和入库。
	moraleSyncLock sync.Mutex
)

// moraleGuard 固定同一角色的同步互斥和最近启动时间。
type moraleGuard struct {
	run  sync.Mutex
	mu   sync.Mutex
	last time.Time
}

// moraleGuardFor 为指定角色返回稳定的保护对象。
func moraleGuardFor(uid string, region string) *moraleGuard {
	key := uid + "\x00" + region
	value, _ := moraleGuards.LoadOrStore(key, &moraleGuard{})
	return value.(*moraleGuard)
}

// 结果协议由原神账户模块维护，旧同步入口保留别名。
type MoraleUpdateResult = mysaccount.DiaryResult

// 摩拉排行榜
func Rank() string {
	return RankWithResult().Message
}

func RankWithResult() (result MoraleUpdateResult) {
	// 默认任务固定账户 ID、角色和凭据，同时遵守该账户的摩拉开关。
	identity, err := mysaccount.DefaultIdentity(true)
	if err != nil {
		return failedMoraleUpdate(err.Error())
	}
	return RankWithResultForAccount(identity.AccountID, identity.Cookie, identity.UID, identity.Region)
}

// RankWithResultForIdentity 保留指定 CK 的兼容入口，匹配到账户时沿用该账户的摩拉开关。
func RankWithResultForIdentity(cookie string, uid string, region string) MoraleUpdateResult {
	role := config.GameRoleInfo{GameId: uid, Region: region}
	return rankWithDiaryIdentity(role, cookie, "")
}

// RankWithResultForAccount 固定账户 ID 和身份快照，开关变化只中断本账户的采集。
func RankWithResultForAccount(accountID, cookie, uid, region string) MoraleUpdateResult {
	job, jobs, err := startMoraleJob(mysaccount.Selection{AccountID: accountID, UID: uid, Region: region}, cookie, "manual")
	if err != nil {
		return failedMoraleUpdate(err.Error())
	}
	return waitMoraleJob(jobs, job.ID)
}

// rankWithDiaryIdentity 复用分页请求，将账户检查回调传入排队及逐页同步流程。
func rankWithDiaryIdentity(role config.GameRoleInfo, cookie, accountID string) MoraleUpdateResult {
	return rankWithDiaryProgress(role, cookie, accountID, nil)
}

// rankWithDiaryProgress 发布后台进度，不改变分页、水位和角色限流规则。
func rankWithDiaryProgress(role config.GameRoleInfo, cookie, accountID string, progress func(MoraleUpdateResult)) MoraleUpdateResult {
	check, err := moraleAccountCheck(accountID, cookie, role.Region)
	if err != nil {
		return failedMoraleUpdate(err.Error())
	}
	return rankWithRole(role, cookie, check, progress)
}

// failedMoraleUpdate 统一构造身份不可用时的失败结果。
func failedMoraleUpdate(message string) MoraleUpdateResult {
	now := time.Now().Format("2006-01-02 15:04:05")
	return MoraleUpdateResult{Status: "failed", Message: message, StartedAt: now, FinishedAt: now}
}

// stoppedMoraleUpdate 区分账户主动关闭与读取失败，保留已完成页并由后续采集去重补齐。
func stoppedMoraleUpdate(result MoraleUpdateResult, err error) MoraleUpdateResult {
	now := time.Now().Format("2006-01-02 15:04:05")
	if result.StartedAt == "" {
		result.StartedAt = now
	}
	result.Status = "failed"
	if errors.Is(err, mysaccount.ErrDiaryDisabled) {
		result.Status = "disabled"
	}
	result.Message = err.Error()
	result.Interrupted = result.RemotePages > 0
	result.FinishedAt = now
	return result
}

// rankWithRole 固定角色与凭据，保证月份查询和整次翻页不会跨账户切换。
func rankWithRole(role config.GameRoleInfo, cookie string, check func() error, progress ...func(MoraleUpdateResult)) (result MoraleUpdateResult) {
	// 可选回调保留旧同步调用签名，只有取得串行锁才报告正在更新。
	report := func() {
		if len(progress) > 0 && progress[0] != nil {
			progress[0](result)
		}
	}
	// 每次检查固定账户的状态，旧未托管入口通过空回调沿用兼容行为。
	if err := checkMoraleAccount(check); err != nil {
		return stoppedMoraleUpdate(result, err)
	}
	guard := moraleGuardFor(role.GameId, role.Region)
	// 同一角色正在执行时立即返回，避免排队请求在切换账户后才开始同步。
	if !guard.run.TryLock() {
		return MoraleUpdateResult{Status: "limited", Message: "该角色正在同步，请稍后重试"}
	}
	defer guard.run.Unlock()

	// 不同角色排队执行，拿到串行锁后再计算各自的五分钟启动间隔。
	moraleSyncLock.Lock()
	defer moraleSyncLock.Unlock()

	// 排队期间可以关闭采集，必须在取得串行锁后重新检查。
	if err := checkMoraleAccount(check); err != nil {
		return stoppedMoraleUpdate(result, err)
	}
	started := time.Now()
	result.Status = "running"
	result.StartedAt = started.Format("2006-01-02 15:04:05")
	result.Message = "正在更新摩拉记录"
	report()

	//捕获异常
	defer func() {
		if r := recover(); r != nil {
			autoLog.Sugar.Errorf("摩拉排行榜异常:%v", r)
			result.Status = "failed"
			result.Message = fmt.Sprintf("摩拉记录更新异常:%v", r)
			result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		}
	}()

	// 加锁检查调用频率
	guard.mu.Lock()
	// 检查是否在5分钟内重复调用
	if time.Since(guard.last) < invokeInterval && !guard.last.IsZero() {
		nextRetry := guard.last.Add(invokeInterval)
		guard.mu.Unlock()
		result.Status = "limited"
		result.NextRetryAt = nextRetry.Format("2006-01-02 15:04:05")
		result.Message = fmt.Sprintf("客官，不可以，您太着急了，请在 %s 后重试哦", result.NextRetryAt)
		result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		return result

	}
	// 更新最后调用时间
	guard.last = time.Now()
	guard.mu.Unlock()

	// 先确定本区服可查的月份与分页规则，再按角色的同步起点筛选流水。
	plan, err := mysaccount.NewDiarySyncPlan(nil, cookie, role.GameId, role.Region, started)
	if err != nil {
		return stoppedMoraleUpdate(result, err)
	}
	if err := checkMoraleAccount(check); err != nil {
		return stoppedMoraleUpdate(result, err)
	}
	watermark := models.GetMoraleSyncWatermark(role.GameId)
	result.LastRecordTime = watermark
	syncStartTime, err := parseMoraleTime(watermark)
	if err != nil {
		autoLog.Sugar.Warnf("解析摩拉同步水位失败:%v", err)
		syncStartTime = time.Now()
	}
	insertHistory, err := models.NewMoraleInsertHistory(role.GameId, watermark)
	if err != nil {
		result.Status = "failed"
		result.Message = fmt.Sprintf("读取本地摩拉记录失败:%s", err)
		result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		return result
	}
	// 首次采集先固定起始水位，避免中断后借用已写入页的最新时间而漏掉后续较旧记录。
	if err := models.UpdateMoraleSyncWatermark(role.GameId, watermark); err != nil {
		result.Status = "failed"
		result.Message = fmt.Sprintf("保存摩拉同步起始水位失败:%s", err)
		result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		return result
	}
	seenRecords := make(map[string]int)
	latestRemoteTime := watermark
	for _, mInt := range plan.MonthsSince(syncStartTime) {
		monthOver := false
		for page := 1; ; page++ {
			// 翻页边界检查开关，关闭后的剩余请求由下一次启用时继续。
			if err := checkMoraleAccount(check); err != nil {
				return stoppedMoraleUpdate(result, err)
			}

			async, err := config.GetTravelsDiaryDetailAsyncForRole(cookie, role.GameId, role.Region, mInt, 2, page)
			if err != nil {
				autoLog.Sugar.Infof("GetTravelsDiaryDetailAsync%s", err)
				return stoppedMoraleUpdate(result, fmt.Errorf("远程获取摩拉记录失败:%w", err))
			}
			// 正在进行的请求返回后再确认，关闭后不写入本页及后续水位。
			if err := checkMoraleAccount(check); err != nil {
				return stoppedMoraleUpdate(result, err)
			}

			if len(async.List) == 0 {
				break
			}
			result.RemotePages++
			result.RemoteRecords += len(async.List)

			pageRecords := make([]models.MoraleRecord, 0, len(async.List))
			for _, list := range async.List {

				var record models.MoraleRecord
				shouldKeep, shouldStop, err := moraleRecordScanDecision(list.Time, watermark)
				if err != nil {
					autoLog.Sugar.Errorf("compareMoraleTime:%s", err)
				}
				if shouldStop {
					result.IgnoredOldRecords++
					monthOver = true
					break
				}
				if !shouldKeep {
					continue
				}
				if moraleTimeAfter(list.Time, latestRemoteTime) {
					latestRemoteTime = list.Time
				}
				//autoLog.Sugar.Infof("摩拉记录:%d %s %d %s", list.ActionID, list.Time, list.Num, list.Action)
				record.UID = role.GameId
				record.Name = role.NicName
				if record.Name == "" {
					record.Name = async.Nickname // 显式账户使用已校验页面返回的昵称，默认任务保留原昵称规则。
				}
				record.Time = list.Time
				record.Num = list.Num
				record.Action = list.Action
				record.ActionID = list.ActionID
				pageRecords = append(pageRecords, record)
				result.CandidateRecords++
			}

			insertResult, err := models.InsertMoraleRecordsWithCachedHistory(pageRecords, seenRecords, insertHistory)
			if err != nil {
				autoLog.Sugar.Errorf("InsertMoraleRecordsAfterCursor==============%s", err)
				result.Status = "failed"
				result.Interrupted = true
				result.Message = fmt.Sprintf("摩拉记录入库中断，已保存%d条，失败原因:%s", result.InsertedRecords, err)
				result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
				return result
			}
			result.InsertedRecords += insertResult.Inserted
			result.SkippedRecords += insertResult.Skipped
			result.TotalMorale += insertResult.InsertedMorale
			report() // 每页提交后公布完成数量，不改变当前水位。

			// 已到本地水位或远端尾页即可收尾，未扫完的国际服月份不能推进水位。
			if monthOver {
				break
			}
			more, err := plan.HasNextPage(page, len(async.List))
			if err != nil {
				return stoppedMoraleUpdate(result, err)
			}
			if !more {
				break
			}
			time.Sleep(plan.PageDelay)
		}
	}

	// 最后一页结束时也检查，避免关闭后继续提交同步水位和归档任务。
	if err := checkMoraleAccount(check); err != nil {
		return stoppedMoraleUpdate(result, err)
	}
	if moraleTimeAfter(latestRemoteTime, watermark) {
		// 同步水位独立于 detail 表；归档删除明细后也不会把远程拉取位置倒退。
		if err := models.UpdateMoraleSyncWatermark(role.GameId, latestRemoteTime); err != nil {
			// 已入库记录可在重试时去重，提交进度失败时向账户页报告中断。
			return stoppedMoraleUpdate(result, fmt.Errorf("更新摩拉同步水位失败: %w", err))
		}
	}
	// SendMoraleRank()
	models.CompactMoraleRecordsAsync()
	result.CompactQueued = true
	result.LatestRecordTime = models.GetMoraleSyncWatermark(role.GameId)

	result.Status = "success"
	if result.InsertedRecords == 0 {
		result.Message = fmt.Sprintf("摩拉记录已是最新，本次远程读取%d条，跳过%d条已存在记录", result.RemoteRecords, result.SkippedRecords)
	} else {
		result.Message = fmt.Sprintf("摩拉记录更新完成，新增%d条，跳过%d条已存在记录", result.InsertedRecords, result.SkippedRecords)
	}
	result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	return result

}

// checkMoraleAccount 兼容尚未录入账户中心的默认调用，已托管账户每次读取独立开关。
func checkMoraleAccount(check func() error) error {
	if check != nil {
		return check()
	}
	return nil
}

func moraleRecordScanDecision(recordTime, watermark string) (bool, bool, error) {
	compare, err := compareMoraleTime(recordTime, watermark)
	if err != nil {
		return false, false, err
	}
	if compare < 0 {
		return false, true, nil
	}
	return true, false, nil
}

func moraleTimeAfter(left string, right string) bool {
	leftTime, err := parseMoraleTime(left)
	if err != nil {
		return false
	}
	rightTime, err := parseMoraleTime(right)
	if err != nil {
		return true
	}
	return leftTime.After(rightTime)
}

func compareMoraleTime(left, right string) (int, error) {
	leftTime, err := parseMoraleTime(left)
	if err != nil {
		return 0, err
	}
	rightTime, err := parseMoraleTime(right)
	if err != nil {
		return 0, err
	}
	if leftTime.Before(rightTime) {
		return -1, nil
	}
	if leftTime.After(rightTime) {
		return 1, nil
	}
	return 0, nil
}

func parseMoraleTime(value string) (time.Time, error) {
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("不支持的摩拉记录时间:%s", value)
}
