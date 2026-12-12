package TaskCron

import (
	"auto-bgi/autoLog"
	"auto-bgi/models"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const retiredGenshinBagTaskName = "原神背包记录"

// ensureActive 在持有操作锁时检查停止状态，避免已关闭调度器仍接受持久化变更。
func (tm *TaskManager) ensureActive() error {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	if tm.stopping {
		return fmt.Errorf("定时任务管理器已停止")
	}
	return nil
}

// finishOneTimeTask 记录一次性任务执行结果、删除数据库记录，并清理内存索引。
func (tm *TaskManager) finishOneTimeTask(entryID uuid.UUID, task models.TaskCron, recovered any) {
	// 无论业务函数是否 panic，都先写出一条完整的执行结束日志，便于追溯任务去向。
	if recovered != nil {
		autoLog.Sugar.Errorf("一次性任务执行结束（发生异常），准备删除: DBID=%d, EntryID=%s, Name=%s, error=%v", task.ID, entryID.String(), task.Name, recovered)
	} else {
		autoLog.Sugar.Infof("一次性任务执行结束，准备删除: DBID=%d, EntryID=%s, Name=%s", task.ID, entryID.String(), task.Name)
	}
	deleteResult := tm.db.Model(&models.TaskCron{}).Where("id = ?", task.ID).Delete(&models.TaskCron{})
	if deleteResult.Error != nil {
		autoLog.Sugar.Errorf("一次性任务删除失败: DBID=%d, EntryID=%s, error=%v", task.ID, entryID.String(), deleteResult.Error)
	} else if deleteResult.RowsAffected == 0 {
		autoLog.Sugar.Warnf("一次性任务记录已经不存在: DBID=%d, EntryID=%s", task.ID, entryID.String())
	} else {
		autoLog.Sugar.Infof("一次性任务已删除: DBID=%d, EntryID=%s, Name=%s", task.ID, entryID.String(), task.Name)
	}
	tm.mu.Lock()
	delete(tm.jobs, entryID)
	delete(tm.jobHandles, entryID)
	tm.mu.Unlock()
}

// saveToDB 写入任务，并保留 gocron 生成的 UUID。
func (tm *TaskManager) saveToDB(t *models.TaskCron) error {
	t.Status = 1
	create := tm.db.Model(&models.TaskCron{}).Create(t)
	if create.Error != nil {
		autoLog.Sugar.Errorf("创建定时任务失败: %v", create.Error)
		return create.Error
	}
	return nil
}

// updateDB 更新任务配置和当前调度器 UUID。
func (tm *TaskManager) updateDB(req models.TaskCron) error {
	fields := map[string]interface{}{
		"spec": req.Spec, "data": req.Data, "entry_id": req.EntryID, "mark": req.Mark,
		"schedule_type": req.ScheduleType, "schedule_config": req.ScheduleConfig,
	}
	// 监控的密文、模型和端点随同一条 SQL 提交，任一字段更新失败时保留整套旧配置。
	if req.Name == aiMonitorTaskName {
		fields["monitor_base_url"] = req.MonitorBaseURL
		fields["monitor_model"] = req.MonitorModel
		fields["monitor_thinking"] = req.MonitorThinking
		fields["monitor_key_cipher"] = req.MonitorKeyCipher
	}
	updates := tm.db.Model(&models.TaskCron{}).Where("id = ?", req.ID).Updates(fields)
	if updates.Error != nil {
		autoLog.Sugar.Errorf("更新定时任务失败: %v", updates.Error)
		return updates.Error
	}
	if updates.RowsAffected != 1 {
		return fmt.Errorf("更新定时任务失败: 未找到数据库记录 id=%d", req.ID)
	}
	return nil
}

// validateTaskExecution 在任务函数开始前重新核对数据库状态和当前调度器 UUID。
// 这样可以拦截其他进程或旧回调留下的“幽灵”任务，避免暂停、删除或替换后的任务继续执行。
func (tm *TaskManager) validateTaskExecution(task models.TaskCron, entryID uuid.UUID) (bool, bool, models.TaskCron, error) {
	var persisted models.TaskCron
	result := tm.db.Model(&models.TaskCron{}).
		Select("id", "status", "entry_id").
		Where("id = ?", task.ID).
		First(&persisted)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return false, false, persisted, nil
	}
	if result.Error != nil {
		return false, true, persisted, result.Error
	}
	valid := persisted.Status == 1 && strings.TrimSpace(persisted.EntryID) == entryID.String()
	return valid, true, persisted, nil
}

// advanceDailySchedule 在每日顺延任务实际执行后保存下一次计划时间。
func (tm *TaskManager) advanceDailySchedule(entryID uuid.UUID, task models.TaskCron) error {
	if !strings.EqualFold(strings.TrimSpace(task.ScheduleType), ScheduleTypeDaily) {
		return nil
	}
	var config dailyScheduleConfig
	if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
		return fmt.Errorf("解析每日顺延配置失败: %w", err)
	}
	if config.DelayMinutes <= 0 || strings.TrimSpace(config.NextAt) == "" {
		return nil
	}
	period, err := dailySchedulePeriod(config.DelayMinutes)
	if err != nil {
		return err
	}
	current, err := parseScheduleDateTime(config.NextAt)
	if err != nil {
		return fmt.Errorf("解析每日任务 next_at 失败: %w", err)
	}
	next := current.In(time.Local).Truncate(time.Second).Add(period)
	config.NextAt = next.Format("2006-01-02 15:04:05")
	configJSON, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("编码每日顺延配置失败: %w", err)
	}
	result := tm.db.Model(&models.TaskCron{}).
		Where("id = ? AND entry_id = ? AND schedule_type = ?", task.ID, entryID.String(), ScheduleTypeDaily).
		Updates(map[string]interface{}{"spec": fmt.Sprintf("@every %s", formatDailySchedulePeriod(period)), "schedule_config": string(configJSON)})
	if result.Error != nil {
		return fmt.Errorf("保存每日任务下一次时间失败: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("保存每日任务下一次时间失败: 任务已删除或调度已替换")
	}
	tm.mu.Lock()
	if currentTask, ok := tm.jobs[entryID]; ok && currentTask.ID == task.ID {
		currentTask.Spec = fmt.Sprintf("@every %s", formatDailySchedulePeriod(period))
		currentTask.ScheduleConfig = string(configJSON)
		tm.jobs[entryID] = currentTask
	}
	tm.mu.Unlock()
	autoLog.Sugar.Infof("每日任务[%s] 已顺延 %d 分钟，下一次执行时间: %s", task.Name, config.DelayMinutes, config.NextAt)
	return nil
}

// removeScheduledJobLocked 删除调度器任务及内存索引，调用方必须持有 tm.mu。
func (tm *TaskManager) removeScheduledJobLocked(id uuid.UUID) {
	if err := tm.c.RemoveJob(id); err != nil && err != gocron.ErrJobNotFound {
		autoLog.Sugar.Warnf("移除定时任务调度失败: EntryID=%s, error=%v", id.String(), err)
	}
	if cancel, exists := tm.runStop[id]; exists {
		cancel()
	}
	delete(tm.jobs, id)
	delete(tm.jobHandles, id)
}

// deleteFromDB 按数据库主键删除任务，并清理对应的 gocron Job。
func (tm *TaskManager) deleteFromDB(dbid int) error {
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	if err := tm.ensureActive(); err != nil {
		return err
	}
	var task models.TaskCron
	if err := tm.db.Where("id = ?", dbid).First(&task).Error; err != nil {
		autoLog.Sugar.Errorf("任务不存在（DB）: %v,%d", err, dbid)
		return err
	}
	// 以数据库主键反查当前内存 UUID，不能依赖可能已经过期的 EntryID。
	schedulerID, active := tm.entryByDBID(dbid)
	if !active {
		autoLog.Sugar.Warnf("删除任务时未在内存中找到任务: EntryID=%s, DBID=%d", task.EntryID, dbid)
	} else if memTask, ok := tm.lookupJob(schedulerID); ok {
		task = memTask
	}
	deleteD := tm.db.Model(&models.TaskCron{}).Where("id = ?", dbid).Delete(&models.TaskCron{})
	if deleteD.Error != nil {
		autoLog.Sugar.Errorf("删除任务失败（DB）: %v", deleteD.Error)
		return deleteD.Error
	}
	if deleteD.RowsAffected != 1 {
		return fmt.Errorf("删除任务失败: 未找到数据库记录 id=%d", dbid)
	}
	// 成功删除时也取消从暂停排班发起的手动识图。
	tm.cancelMonitorByID(dbid)
	if active {
		tm.mu.Lock()
		tm.removeScheduledJobLocked(schedulerID)
		tm.mu.Unlock()
	}
	autoLog.Sugar.Infof("任务[%s] 已删除 (EntryID: %s, DBID: %d)\n", task.Name, task.EntryID, dbid)
	return nil
}

// cleanupExpiredOneTimeTask 启动时删除已过期的一次性任务，返回是否应跳过恢复。
func (tm *TaskManager) cleanupExpiredOneTimeTask(task models.TaskCron, now time.Time) (bool, error) {
	// 只检查明确标记为一次性的任务，历史 Cron 和其他周期任务继续使用原恢复流程。
	if !strings.EqualFold(strings.TrimSpace(task.ScheduleType), ScheduleTypeOnce) {
		return false, nil
	}
	var config onceScheduleConfig
	if err := decodeScheduleConfig(task.ScheduleConfig, &config); err != nil {
		return true, fmt.Errorf("一次性任务配置无效，保留记录: %w", err)
	}
	at, err := parseScheduleDateTime(config.At)
	if err != nil {
		return true, fmt.Errorf("一次性任务执行时间无效，保留记录: %w", err)
	}
	if at.After(now) {
		return false, nil
	}

	// 过期任务不补跑；按加载时的配置匹配删除，避免误删被其他入口修改过的记录。
	result := tm.db.Where("id = ? AND schedule_type = ? AND schedule_config = ?", task.ID, task.ScheduleType, task.ScheduleConfig).Delete(&models.TaskCron{})
	if result.Error != nil {
		return true, fmt.Errorf("启动时删除过期一次性任务失败，执行时间=%s: %w", at.In(time.Local).Format("2006-01-02 15:04:05"), result.Error)
	}
	if result.RowsAffected == 0 {
		autoLog.Sugar.Warnf("启动时过期一次性任务已不存在或配置已变更，跳过恢复: DBID=%d, EntryID=%s, Name=%s, 执行时间=%s", task.ID, task.EntryID, task.Name, at.In(time.Local).Format("2006-01-02 15:04:05"))
	} else {
		autoLog.Sugar.Infof("启动时已删除过期一次性任务（未执行）: DBID=%d, EntryID=%s, Name=%s, 执行时间=%s", task.ID, task.EntryID, task.Name, at.In(time.Local).Format("2006-01-02 15:04:05"))
	}
	return true, nil
}

// loadTasksFromDB 清理过期一次性任务、恢复活动任务，并把新的 UUID 回写数据库。
func (tm *TaskManager) loadTasksFromDB() error {
	// 恢复和触发共享操作锁，UUID 完整回写后任务才可执行。
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	if err := tm.ensureActive(); err != nil {
		return err
	}
	var tasks []models.TaskCron
	if err := tm.db.Find(&tasks).Error; err != nil {
		autoLog.Sugar.Errorf("查询定时任务失败: %v", err)
		return err
	}
	// 停用历史原神背包任务，避免删除执行函数后旧任务仍出现在恢复流程中。
	if err := tm.db.Model(&models.TaskCron{}).
		Where("name = ? AND status <> 0", retiredGenshinBagTaskName).
		Updates(map[string]interface{}{"status": 0, "mark": "原神背包记录已取消"}).Error; err != nil {
		autoLog.Sugar.Errorf("停用历史原神背包任务失败: %v", err)
		return err
	}
	loaded := make([]models.TaskCron, 0, len(tasks))
	for i := range tasks {
		// 暂停或任务函数已移除的过期一次性任务同样需要清理，失败只记录日志并跳过该条。
		skip, err := tm.cleanupExpiredOneTimeTask(tasks[i], time.Now())
		if err != nil {
			autoLog.Sugar.Errorf("启动时检查一次性任务失败: DBID=%d, EntryID=%s, Name=%s, error=%v", tasks[i].ID, tasks[i].EntryID, tasks[i].Name, err)
			continue
		}
		if skip {
			continue
		}
		if tasks[i].Name == retiredGenshinBagTaskName {
			tasks[i].Status = 0
			tasks[i].Mark = "原神背包记录已取消"
			autoLog.Sugar.Infof("停用已取消任务[%s] (DBID: %d)", tasks[i].Name, tasks[i].ID)
			continue
		}
		if tasks[i].Status == 0 {
			autoLog.Sugar.Infof("任务[%s] 当前为暂停状态(仅入库，不注册到调度器) (EntryID: %s)\n", tasks[i].Name, tasks[i].EntryID)
			continue
		}
		// 对损坏配置仅停用当前记录，使其仍可在页面编辑修复；不覆盖其他进程替换的调度。
		if err := validateStoredMonitorTask(tasks[i]); err != nil {
			saved := tasks[i]
			result := tm.db.Model(&models.TaskCron{}).Where("id = ? AND status = 1 AND COALESCE(entry_id, '') = ?", saved.ID, saved.EntryID).Update("status", 0)
			if result.Error != nil {
				return fmt.Errorf("停用无效 AI监控[%d] 失败: %w", saved.ID, result.Error)
			}
			autoLog.Sugar.Warnf("AI监控[%d] 配置无效，跳过本次恢复，请编辑后启用: %v", saved.ID, err)
			continue
		}
		fn, ok := Task[tasks[i].Name]
		if !ok {
			autoLog.Sugar.Infof("跳过未知任务函数[%s] (EntryID: %s)\n", tasks[i].Name, tasks[i].EntryID)
			continue
		}
		if _, err := normalizeTaskSchedule(&tasks[i]); err != nil {
			autoLog.Sugar.Errorf("恢复任务[%s] 的调度配置失败 (DBID: %d): %v\n", tasks[i].Name, tasks[i].ID, err)
			continue
		}
		job, err := tm.addScheduledFunc(tasks[i], fn)
		if err != nil {
			autoLog.Sugar.Errorf("恢复任务[%s] 失败 (DBID: %d): %v\n", tasks[i].Name, tasks[i].ID, err)
			continue
		}
		id := job.ID()
		tasks[i].EntryID = id.String()
		loaded = append(loaded, tasks[i])
		tm.mu.Lock()
		tm.jobs[id] = tasks[i]
		tm.jobHandles[id] = job
		tm.mu.Unlock()
		autoLog.Sugar.Infof("任务[%s] 已从数据库恢复 (id: %d, EntryID: %s)\n", tasks[i].Name, tasks[i].ID, tasks[i].EntryID)
	}
	if err := models.UpdateTaskCronWithDB(tm.db, loaded); err != nil {
		autoLog.Sugar.Errorf("批量更新数据库失败: %v", err)
		tm.mu.Lock()
		for _, task := range loaded {
			if id, parseErr := parseTaskEntryID(task.EntryID); parseErr == nil {
				tm.removeScheduledJobLocked(id)
			}
		}
		tm.mu.Unlock()
		return err
	}
	autoLog.Sugar.Infof("已从数据库加载任务")
	return nil
}

// Add 新增任务，返回 gocron 生成的 UUID 字符串。
func (tm *TaskManager) Add(task models.TaskCron, fn func(string)) (string, error) {
	return tm.add(task, fn, nil)
}

// add 在创建值班任务前处理专用写入字段，普通调用者继续沿用 Add。
func (tm *TaskManager) add(task models.TaskCron, fn func(string), monitorInput *monitorSettingsInput) (string, error) {
	if err := applyMonitorSettings(&task, monitorInput, models.TaskCron{}); err != nil {
		return "", err
	}
	if err := normalizeTaskDataForSave(tm.db, &task); err != nil {
		return "", err
	}
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	if err := tm.ensureActive(); err != nil {
		return "", err
	}
	task.Status = 1
	if _, err := normalizeTaskSchedule(&task); err != nil {
		return "", err
	}
	job, err := tm.addScheduledFunc(task, fn)
	if err != nil {
		autoLog.Sugar.Errorf("添加任务到调度器失败: %v", err)
		return "", err
	}
	id := job.ID()
	task.EntryID = id.String()
	if err := tm.saveToDB(&task); err != nil {
		_ = tm.c.RemoveJob(id)
		autoLog.Sugar.Errorf("保存任务到数据库失败: %v", err)
		return "", err
	}
	tm.mu.Lock()
	tm.jobs[id] = task
	tm.jobHandles[id] = job
	tm.mu.Unlock()
	autoLog.Sugar.Infof("任务[%s] 已添加 (EntryID: %s, DBID: %d)\n", task.Name, task.EntryID, task.ID)
	return task.EntryID, nil
}

// Remove 按数据库主键删除任务，保留现有 HTTP 接口语义。
func (tm *TaskManager) Remove(id string) error {
	dbid, err := strconv.Atoi(id)
	if err != nil {
		autoLog.Sugar.Errorf("删除任务失败: 数据库 ID=%s 格式错误\n", id)
		return err
	}
	return tm.deleteFromDB(dbid)
}

// List 返回任务列表，并补充活动任务的下一次执行时间。
func (tm *TaskManager) List() ([]models.TaskCron, error) {
	// 与暂停、恢复和更新共用操作锁，避免读到替换调度句柄过程中的中间状态。
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	var tasks []models.TaskCron
	if err := tm.db.Find(&tasks).Error; err != nil {
		autoLog.Sugar.Errorf("查询定时任务失败: %v", err)
		return nil, err
	}
	visibleTasks := make([]models.TaskCron, 0, len(tasks))
	for _, task := range tasks {
		if task.Name == retiredGenshinBagTaskName {
			continue
		}
		visibleTasks = append(visibleTasks, task)
	}
	for i := range visibleTasks {
		visibleTasks[i].Next = ""
		if visibleTasks[i].Status != 1 {
			continue
		}
		id, err := parseTaskEntryID(visibleTasks[i].EntryID)
		if err != nil {
			continue
		}
		tm.mu.RLock()
		current, ok := tm.jobs[id]
		job := tm.jobHandles[id]
		tm.mu.RUnlock()
		// 同时核对主键，避免异常旧记录借用其他任务的下次执行时间。
		if !ok || current.ID != visibleTasks[i].ID || job == nil {
			continue
		}
		if next, err := job.NextRun(); err == nil && !next.IsZero() {
			visibleTasks[i].Next = next.Format("2006-01-02 15:04:05")
		}
	}
	return visibleTasks, nil
}

// entryByDBID 根据数据库主键查找当前内存中的调度器 UUID。
func (tm *TaskManager) entryByDBID(dbid int) (uuid.UUID, bool) {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	for id, task := range tm.jobs {
		if task.ID == dbid {
			return id, true
		}
	}
	return uuid.Nil, false
}

// restoreScheduledTask 在数据库状态更新失败后恢复任务调度，并写回新的 UUID。
func (tm *TaskManager) restoreScheduledTask(task models.TaskCron) (uuid.UUID, error) {
	fn, ok := Task[task.Name]
	if !ok {
		return uuid.Nil, fmt.Errorf("任务函数不存在: %s", task.Name)
	}
	if _, err := normalizeTaskSchedule(&task); err != nil {
		return uuid.Nil, err
	}
	job, err := tm.addScheduledFunc(task, fn)
	if err != nil {
		return uuid.Nil, fmt.Errorf("恢复任务调度失败: %w", err)
	}
	id := job.ID()
	task.EntryID = id.String()
	tm.mu.Lock()
	tm.jobs[id] = task
	tm.jobHandles[id] = job
	tm.mu.Unlock()
	result := tm.db.Model(&models.TaskCron{}).Where("id = ?", task.ID).Update("entry_id", task.EntryID)
	if result.Error != nil || result.RowsAffected != 1 {
		tm.mu.Lock()
		tm.removeScheduledJobLocked(id)
		tm.mu.Unlock()
		if result.Error != nil {
			return uuid.Nil, fmt.Errorf("恢复任务 EntryID 持久化失败: %w", result.Error)
		}
		return uuid.Nil, fmt.Errorf("恢复任务 EntryID 持久化失败: 未找到数据库记录 id=%d", task.ID)
	}
	return id, nil
}

// Update 替换任务调度配置，并返回新的 gocron UUID 字符串。
func (tm *TaskManager) Update(req models.TaskCron) (string, error) {
	return tm.update(req, nil)
}

// update 在同一把操作锁内读取旧密文、比较 API 地址并提交本次修改。
func (tm *TaskManager) update(req models.TaskCron, monitorInput *monitorSettingsInput) (string, error) {
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	if err := tm.ensureActive(); err != nil {
		return "", err
	}
	if req.ID <= 0 {
		return "", errors.New("任务 ID 无效")
	}
	var persisted models.TaskCron
	if err := tm.db.Where("id = ?", req.ID).First(&persisted).Error; err != nil {
		return "", fmt.Errorf("查询任务失败: %w", err)
	}
	// 以数据库记录作为身份和状态来源，允许暂停任务只更新配置而不重新注册调度器。
	if req.EntryID != "" && persisted.EntryID != "" && req.EntryID != persisted.EntryID {
		return "", errors.New("任务 ID 与 EntryID 不匹配")
	}
	req.ID = persisted.ID
	req.Name = persisted.Name
	req.EntryID = persisted.EntryID
	req.Status = persisted.Status
	// 即使排班已暂停，也可能正由“立即运行”触发，需等其退出再替换配置。
	tm.mu.RLock()
	monitorRunning := tm.monitorTaskID == req.ID
	tm.mu.RUnlock()
	if monitorRunning {
		return "", automationTaskError{http.StatusConflict, errors.New("AI监控 正在运行，暂时不能更新")}
	}
	if err := applyMonitorSettings(&req, monitorInput, persisted); err != nil {
		return "", err
	}
	hasScheduleType := strings.TrimSpace(req.ScheduleType) != ""
	if !hasScheduleType {
		req.ScheduleType = persisted.ScheduleType
	}
	// 只有调用方没有指定调度类型时才沿用旧配置；显式切换到 Cron 时允许清空旧 JSON。
	if !hasScheduleType && strings.TrimSpace(req.ScheduleConfig) == "" && strings.TrimSpace(persisted.ScheduleConfig) != "" {
		req.ScheduleConfig = persisted.ScheduleConfig
	}
	if err := mergeDailyScheduleState(&req, persisted); err != nil {
		return "", err
	}
	if err := normalizeTaskDataForSave(tm.db, &req); err != nil {
		return "", err
	}
	if _, err := normalizeTaskSchedule(&req); err != nil {
		return "", err
	}
	if req.Status == 0 {
		if err := tm.updateDB(req); err != nil {
			return "", err
		}
		autoLog.Sugar.Infof("暂停任务[%s] 已更新配置\n", req.Name)
		return req.EntryID, nil
	}

	oldID, active := tm.entryByDBID(req.ID)
	if !active {
		return "", fmt.Errorf("任务未在调度器中运行，请先恢复任务")
	}
	tm.mu.Lock()
	oldTask, ok := tm.jobs[oldID]
	if !ok || oldTask.ID != req.ID {
		tm.mu.Unlock()
		return "", fmt.Errorf("任务不存在: EntryID=%s", req.EntryID)
	}
	if _, running := tm.running[oldID]; running {
		tm.mu.Unlock()
		return "", fmt.Errorf("任务正在执行，暂时不能更新")
	}
	originalTask := oldTask
	fn, ok := Task[oldTask.Name]
	if !ok {
		tm.mu.Unlock()
		return "", fmt.Errorf("任务函数不存在: name=%s", oldTask.Name)
	}
	tm.removeScheduledJobLocked(oldID)
	job, err := tm.addScheduledFunc(req, fn)
	if err != nil {
		tm.mu.Unlock()
		_, restoreErr := tm.restoreScheduledTask(originalTask)
		if restoreErr != nil {
			return "", fmt.Errorf("更新任务失败: %w（恢复旧任务失败: %v）", err, restoreErr)
		}
		return "", err
	}
	newID := job.ID()
	req.EntryID = newID.String()
	tm.jobs[newID] = req
	tm.jobHandles[newID] = job
	tm.mu.Unlock()
	if err := tm.updateDB(req); err != nil {
		tm.mu.Lock()
		tm.removeScheduledJobLocked(newID)
		tm.mu.Unlock()
		_, restoreErr := tm.restoreScheduledTask(originalTask)
		if restoreErr != nil {
			return "", fmt.Errorf("更新任务数据库失败: %w（恢复旧任务失败: %v）", err, restoreErr)
		}
		return "", err
	}
	autoLog.Sugar.Infof("任务[%s] 已更新\n", req.Name)
	return newID.String(), nil
}

// PauseByID 按数据库主键暂停任务。
func (tm *TaskManager) PauseByID(dbid int) error {
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	if err := tm.ensureActive(); err != nil {
		return err
	}
	var taskCron models.TaskCron
	if err := tm.db.Model(&models.TaskCron{}).Where("id = ?", dbid).First(&taskCron).Error; err != nil {
		return fmt.Errorf("查询任务失败: %v", err)
	}
	// 只恢复本次确实移除的注册；暂停记录写库失败不能意外激活任务。
	eid, removed := tm.entryByDBID(dbid)
	if removed {
		tm.mu.Lock()
		tm.removeScheduledJobLocked(eid)
		tm.mu.Unlock()
	}
	update := tm.db.Model(&models.TaskCron{}).Where("id = ?", dbid).Update("status", 0)
	if update.Error != nil || update.RowsAffected != 1 {
		originalErr := update.Error
		if originalErr == nil {
			originalErr = fmt.Errorf("未找到数据库记录 id=%d", dbid)
		}
		if removed {
			if _, restoreErr := tm.restoreScheduledTask(taskCron); restoreErr != nil {
				return fmt.Errorf("更新任务状态失败: %w（恢复任务失败: %v）", originalErr, restoreErr)
			}
		}
		return fmt.Errorf("更新任务状态失败: %w", originalErr)
	}
	// 手动监控允许在暂停排班上执行，重复暂停同样会取消它。
	tm.cancelMonitorByID(dbid)
	autoLog.Sugar.Infof("任务(DBID=%d) 已暂停\n", dbid)
	return nil
}

// ResumeByDBID 按数据库主键恢复任务，并返回新的 UUID 字符串。
func (tm *TaskManager) ResumeByDBID(dbid int) (string, error) {
	tm.opMu.Lock()
	defer tm.opMu.Unlock()
	if err := tm.ensureActive(); err != nil {
		return "", err
	}
	var task models.TaskCron
	if err := tm.db.Model(&models.TaskCron{}).Where("id = ?", dbid).First(&task).Error; err != nil {
		return "", fmt.Errorf("查询任务失败: %v", err)
	}
	if task.Status == 1 {
		if existingID, exists := tm.entryByDBID(dbid); exists {
			return existingID.String(), nil
		}
	}
	if err := validateStoredMonitorTask(task); err != nil {
		return "", fmt.Errorf("恢复任务失败: %w", err)
	}
	fn, ok := Task[task.Name]
	if !ok {
		return "", fmt.Errorf("任务函数不存在: %s", task.Name)
	}
	if _, err := normalizeTaskSchedule(&task); err != nil {
		return "", err
	}
	job, err := tm.addScheduledFunc(task, fn)
	if err != nil {
		return "", fmt.Errorf("恢复任务失败（注册调度器失败）: %v", err)
	}
	eid := job.ID()
	task.Status = 1
	task.EntryID = eid.String()
	tm.mu.Lock()
	tm.jobs[eid] = task
	tm.jobHandles[eid] = job
	tm.mu.Unlock()
	update := tm.db.Model(&models.TaskCron{}).Where("id = ?", dbid).Updates(map[string]interface{}{
		"entry_id": task.EntryID, "status": 1, "spec": task.Spec,
		"schedule_type": task.ScheduleType, "schedule_config": task.ScheduleConfig,
	})
	if update.Error != nil || update.RowsAffected != 1 {
		tm.mu.Lock()
		tm.removeScheduledJobLocked(eid)
		tm.mu.Unlock()
		if update.Error != nil {
			return "", fmt.Errorf("更新任务状态失败: %v", update.Error)
		}
		return "", fmt.Errorf("更新任务状态失败: 未找到数据库记录 id=%d", dbid)
	}
	autoLog.Sugar.Infof("任务[%s] 已恢复 (EntryID: %s, DBID: %d)\n", task.Name, task.EntryID, task.ID)
	return task.EntryID, nil
}
