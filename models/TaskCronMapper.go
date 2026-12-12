package models

import (
	"fmt"

	"gorm.io/gorm"
)

// UpdateTaskCron 在一个事务中同步恢复后的调度器 UUID，避免部分更新成功。
func UpdateTaskCron(tasks []TaskCron) error {
	return UpdateTaskCronWithDB(DB, tasks)
}

// UpdateTaskCronWithDB 使用管理器所属数据库回写 UUID，避免恢复时写入全局的另一连接。
func UpdateTaskCronWithDB(db *gorm.DB, tasks []TaskCron) error {
	tx := db.Begin()
	if tx.Error != nil {
		return fmt.Errorf("开始更新定时任务事务失败: %w", tx.Error)
	}

	for _, task := range tasks {
		// 恢复任务时同时写回规范化的调度字段，保证下次启动仍能还原同一种方式。
		result := tx.Model(&TaskCron{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
			"entry_id": task.EntryID, "spec": task.Spec,
			"schedule_type": task.ScheduleType, "schedule_config": task.ScheduleConfig,
		})
		if result.Error != nil {
			rollbackErr := tx.Rollback().Error
			if rollbackErr != nil {
				return fmt.Errorf("更新定时任务 %d 失败: %w（回滚失败: %v）", task.ID, result.Error, rollbackErr)
			}
			return fmt.Errorf("更新定时任务 %d 失败: %w", task.ID, result.Error)
		}
		if result.RowsAffected != 1 {
			rollbackErr := tx.Rollback().Error
			if rollbackErr != nil {
				return fmt.Errorf("更新定时任务 %d 未命中记录（影响行数: %d）: %w（回滚失败: %v）", task.ID, result.RowsAffected, gorm.ErrRecordNotFound, rollbackErr)
			}
			return fmt.Errorf("更新定时任务 %d 未命中记录（影响行数: %d）: %w", task.ID, result.RowsAffected, gorm.ErrRecordNotFound)
		}
	}

	if err := tx.Commit().Error; err != nil {
		// 提交失败时尝试回滚；回滚错误只作为补充信息，不覆盖提交根因。
		if rollbackErr := tx.Rollback().Error; rollbackErr != nil {
			return fmt.Errorf("提交定时任务更新事务失败: %w（回滚失败: %v）", err, rollbackErr)
		}
		return fmt.Errorf("提交定时任务更新事务失败: %w", err)
	}
	return nil
}
