package TaskCron

import (
	"auto-bgi/autoLog"
	"auto-bgi/control"
	"auto-bgi/genshin"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/models"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"time"

	"gorm.io/gorm"
)

const (
	versionUpdateTaskName   = "版本更新"
	versionUpdateDateLayout = "2006-01-02"
	versionUpdateAdvanceDay = 42
)

var versionUpdateShutdownFunc = func() error {
	release, permitErr := maintenance.AcquirePowerAction()
	if permitErr != nil {
		return permitErr
	}
	defer release()

	cmd := exec.Command("shutdown", "/s", "/t", "60")
	return maintenance.SchedulePowerAction(cmd.Run)
}

// 共享运行器在定时任务启动前注入，加锁读取以保持调用一致。
var versionUpdateRunner struct {
	sync.RWMutex
	run func() error
}

// SetVersionUpdateRunner 只接入宿主已注册的原神服务，不创建第二套实例。
func SetVersionUpdateRunner(run func() error) {
	versionUpdateRunner.Lock()
	defer versionUpdateRunner.Unlock()
	versionUpdateRunner.run = run
}

// runVersionUpdate 等待绑定本次运行的结果；未装配时明确失败。
func runVersionUpdate() error {
	versionUpdateRunner.RLock()
	run := versionUpdateRunner.run
	versionUpdateRunner.RUnlock()
	if run == nil {
		return fmt.Errorf("原神更新服务未初始化")
	}
	return run()
}

// 版本参数由原神模块统一解析，保存与运行共享严格规则。
type versionUpdateParam = genshin.VersionUpdateParam

func parseVersionUpdateParam(data string, location *time.Location) (versionUpdateParam, error) {
	return genshin.ParseVersionUpdateParam(data, location)
}

// 顺延只替换日期，保留显式选择的更新与关机选项。
func formatVersionUpdateParam(param versionUpdateParam) string {
	return genshin.FormatVersionUpdateParam(param)
}

func handleVersionUpdateSchedule(now time.Time, data string) (bool, bool, string, error) {
	param, err := parseVersionUpdateParam(data, now.Location())
	if err != nil {
		return false, false, data, err
	}

	targetDate := param.Date
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if today.Before(targetDate) {
		return false, false, formatVersionUpdateParam(param), nil
	}

	param.Date = targetDate.AddDate(0, 0, versionUpdateAdvanceDay)
	nextData := formatVersionUpdateParam(param)
	if today.Equal(targetDate) {
		return true, true, nextData, nil
	}

	return false, true, nextData, nil
}

func (tm *TaskManager) processVersionUpdateTask(entryID string, now time.Time, onDue func(current models.TaskCron)) error {
	var current models.TaskCron
	if err := tm.db.Where("name = ? AND entry_id = ?", versionUpdateTaskName, entryID).First(&current).Error; err != nil {
		return err
	}
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("定时任务检查：查到版本更新任务，ID=%d，entry_id=%s，原始data=%s", current.ID, current.EntryID, current.Data)
	}

	return tm.processVersionUpdateData(current.Data, now, func() {
		if onDue != nil {
			onDue(current)
		}
	})
}

func (tm *TaskManager) processVersionUpdateData(data string, now time.Time, onDue func()) error {
	param, err := parseVersionUpdateParam(data, now.Location())
	if err != nil {
		return err
	}

	shouldPrint, shouldAdvance, nextData, err := handleVersionUpdateSchedule(now, data)
	if err != nil {
		return err
	}
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("定时任务检查：版本更新参数，Date=%s，Update=%t，Shutdown=%t，now=%s，shouldPrint=%t，shouldAdvance=%t，nextData=%s", param.Date.Format(versionUpdateDateLayout), param.Update, param.Shutdown, now.Format(time.RFC3339), shouldPrint, shouldAdvance, nextData)
	}
	if !shouldAdvance {
		// 未来日期属于等待状态，每天检查但不改写任务参数，避免用户误以为参数失效。
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("定时任务检查：跳过版本更新，shouldAdvance=%t，原因：日期未到，保持参数[%s]", shouldAdvance, formatVersionUpdateParam(param))
		}
		return nil
	}

	advance := func() error { return tm.advanceAllVersionUpdateTasks(now) }
	if !shouldPrint {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("定时任务检查：跳过版本更新，shouldPrint=%t，原因：已过设定日期，仅顺延任务参数", shouldPrint)
		}
		return advance()
	}
	return executeVersionUpdateDue(param, onDue, versionUpdateActions{
		update: runVersionUpdate,
		close: func() error {
			release, err := maintenance.AcquirePowerAction()
			if err != nil {
				return err
			}
			defer release()
			control.CloseSoftware()
			control.CloseYuanShen()
			return nil
		},
		shutdown: versionUpdateShutdownFunc,
		advance:  advance,
	})
}

// 动作依赖按次传入，独立验证先关闭、再更新、最后关机和顺延的执行顺序。
type versionUpdateActions struct {
	update   func() error
	close    func() error
	shutdown func() error
	advance  func() error
}

func executeVersionUpdateDue(param versionUpdateParam, onDue func(), actions versionUpdateActions) error {
	var updateErr, actionErr error
	// 所有模式都先同步关闭原神和 BGI，关闭流程返回后才允许进入更新。
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("定时任务启动：版本更新-先关闭原神和 BGI")
	}
	if err := actions.close(); err != nil {
		actionErr = fmt.Errorf("版本更新关闭失败: %w", err)
		if autoLog.Sugar != nil {
			autoLog.Sugar.Errorf("定时任务启动：版本更新-关闭结果失败，err=%v", err)
		}
	} else if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("定时任务启动：版本更新-关闭结果成功")
	}
	// 关闭失败时不开始更新，但仍继续用户选择的关机操作。
	if param.Update && actionErr == nil {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("定时任务启动：进入版本更新，param.Update=%t，actionErr=%v", param.Update, actionErr)
		}
		updateStart := time.Now()
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("定时任务启动：调用版本更新前，开始时间=%s", updateStart.Format(time.RFC3339Nano))
		}
		updateCallErr := actions.update()
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("定时任务启动：调用版本更新后，耗时=%s，返回结果 err=%v", time.Since(updateStart), updateCallErr)
		}
		if updateCallErr != nil {
			updateErr = fmt.Errorf("版本更新失败: %w", updateCallErr)
			if autoLog.Sugar != nil {
				autoLog.Sugar.Errorf("%v", updateErr)
			}
		}
	} else if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("定时任务启动：跳过版本更新，param.Update=%t，actionErr=%v", param.Update, actionErr)
	}
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("定时任务启动：版本更新-到时间了")
	}
	if onDue != nil {
		onDue()
	}
	// 用户选择的关机不被更新或关闭错误短路，真实关机失败仍需保留。
	if param.Shutdown {
		if err := actions.shutdown(); err != nil {
			actionErr = errors.Join(actionErr, fmt.Errorf("版本更新关机失败: %w", err))
		} else if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("定时任务启动：版本更新-60秒后关机")
		}
	}
	// 保留原有关机失败不推进日期的处理；附加更新失败不会阻止正常顺延。
	if actionErr != nil {
		return errors.Join(updateErr, actionErr)
	}
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("定时任务启动：调用版本更新任务顺延前")
	}
	advanceErr := actions.advance()
	if autoLog.Sugar != nil {
		if advanceErr != nil {
			autoLog.Sugar.Errorf("定时任务启动：调用版本更新任务顺延后失败，err=%v", advanceErr)
		} else {
			autoLog.Sugar.Infof("定时任务启动：调用版本更新任务顺延后成功")
		}
	}
	return errors.Join(updateErr, advanceErr)
}

func (tm *TaskManager) advanceAllVersionUpdateTasks(now time.Time) error {
	// 多个版本更新任务可能在同一秒触发，串行处理可避免互相覆盖日期和 EntryID。
	tm.versionAdvanceMu.Lock()
	defer tm.versionAdvanceMu.Unlock()

	var tasks []models.TaskCron
	if err := tm.db.Where("name = ?", versionUpdateTaskName).Find(&tasks).Error; err != nil {
		return err
	}

	if len(tasks) == 0 {
		return nil
	}

	location := now.Location()
	localNow := now.In(location)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, location)
	// 只收集目标日期不晚于今天的任务，未来任务必须保持原参数。
	eligible := make([]models.TaskCron, 0, len(tasks))
	// 保存旧数据，后续刷新调度器失败时用于恢复数据库内容。
	originalData := make(map[int]string, len(tasks))
	for i := range tasks {
		param, err := parseVersionUpdateParam(tasks[i].Data, location)
		if err != nil {
			return fmt.Errorf("解析版本更新任务[%d]日期失败: %w", tasks[i].ID, err)
		}
		if param.Date.After(today) {
			if autoLog.Sugar != nil {
				autoLog.Sugar.Infof("定时任务检查：版本更新任务[%d]日期为未来[%s]，保持不变", tasks[i].ID, param.Date.Format(versionUpdateDateLayout))
			}
			continue
		}
		originalData[tasks[i].ID] = tasks[i].Data
		param.Date = param.Date.AddDate(0, 0, versionUpdateAdvanceDay)
		tasks[i].Data = formatVersionUpdateParam(param)
		eligible = append(eligible, tasks[i])
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("定时任务检查：版本更新任务[%d]日期已过或到期，参数[%s]顺延为[%s]", tasks[i].ID, originalData[tasks[i].ID], tasks[i].Data)
		}
	}
	if len(eligible) == 0 {
		return nil
	}

	if err := tm.persistVersionUpdateTasks(eligible); err != nil {
		return err
	}

	if err := tm.refreshVersionUpdateJobs(eligible, originalData); err != nil {
		// 数据库已更新但调度器刷新失败时回写旧数据，避免两套状态不一致。
		restoreErr := tm.db.Transaction(func(tx *gorm.DB) error {
			for id, data := range originalData {
				if result := tx.Model(&models.TaskCron{}).Where("id = ?", id).Update("data", data); result.Error != nil {
					return result.Error
				}
			}
			return nil
		})
		if restoreErr != nil {
			return fmt.Errorf("刷新版本更新任务失败: %w（恢复数据库失败: %v）", err, restoreErr)
		}
		return err
	}
	// 刷新成功后同步保留 EntryID 的运行任务，保证后续编辑使用最新数据。
	tm.mu.Lock()
	for id, job := range tm.jobs {
		for _, task := range eligible {
			if job.ID == task.ID {
				job.Data = task.Data
				tm.jobs[id] = job
				break
			}
		}
	}
	tm.mu.Unlock()
	return nil
}

func (tm *TaskManager) persistVersionUpdateTasks(tasks []models.TaskCron) error {
	return tm.db.Transaction(func(tx *gorm.DB) error {
		for _, task := range tasks {
			// 每条更新都校验影响行数，任意失败都会触发事务回滚。
			result := tx.Model(&models.TaskCron{}).Where("id = ?", task.ID).Update("data", task.Data)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("更新版本更新任务失败: id=%d 不存在", task.ID)
			}
		}
		return nil
	})
}

// refreshVersionUpdateJobs 刷新内存调度器；中途失败时按已完成顺序回放旧参数。
func (tm *TaskManager) refreshVersionUpdateJobs(tasks []models.TaskCron, originalData map[int]string) error {
	refreshed := make([]models.TaskCron, 0, len(tasks))
	for _, task := range tasks {
		if task.Status == 0 {
			continue
		}

		if _, ok := tm.lookupJobByEntryID(task.EntryID); !ok {
			continue
		}

		// 正在执行的版本任务保留 EntryID；下次触发会读取数据库中的新日期。
		id, parseErr := parseTaskEntryID(task.EntryID)
		if parseErr != nil {
			return parseErr
		}
		tm.mu.RLock()
		_, running := tm.running[id]
		tm.mu.RUnlock()
		if running {
			continue
		}

		newID, err := tm.Update(models.TaskCron{
			ID:      task.ID,
			EntryID: task.EntryID,
			Spec:    task.Spec,
			Data:    task.Data,
			Status:  task.Status,
			Mark:    task.Mark,
		})
		if err != nil {
			// 前面已经切换成功的任务也必须恢复旧参数，避免部分刷新。
			for _, completed := range refreshed {
				oldData, exists := originalData[completed.ID]
				if !exists {
					continue
				}
				if _, restoreErr := tm.Update(models.TaskCron{
					ID:      completed.ID,
					EntryID: completed.EntryID,
					Spec:    completed.Spec,
					Data:    oldData,
					Status:  completed.Status,
					Mark:    completed.Mark,
				}); restoreErr != nil {
					return fmt.Errorf("刷新版本更新任务失败: %w（恢复任务 %d 失败: %v）", err, completed.ID, restoreErr)
				}
			}
			return err
		}
		// 保存更新后的 EntryID，回滚时必须按当前调度器索引定位任务。
		task.EntryID = newID
		refreshed = append(refreshed, task)
	}

	return nil
}
