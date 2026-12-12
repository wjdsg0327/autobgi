package models

import (
	"time"

	"gorm.io/gorm"
)

// AutomationRunHistoryLimit 是每条自动化流程独立保留的运行记录数。
const AutomationRunHistoryLimit = 10

// AutomationRule 保存一条自动化流程的持久化定义。
// Definition 使用 JSON 文本保存流程图，方便后续扩展节点类型而不频繁改表结构。
type AutomationRule struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	Name    string `gorm:"size:128;not null;uniqueIndex" json:"name"`
	Enabled bool   `gorm:"not null;default:true;index" json:"enabled"`
	// TriggerMode 记录按次启动方式，具体定时计划由值班表保存。
	TriggerMode string    `gorm:"size:16;not null;default:manual" json:"triggerMode"`
	Definition  string    `gorm:"type:text;not null" json:"definition"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// TableName 返回自动化规则表名。
func (AutomationRule) TableName() string {
	return "automation_rules"
}

// AutomationRun 保存自动化流程每次触发的结果摘要，供页面展示和问题追踪使用。
type AutomationRun struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	RuleID       uint   `gorm:"index;not null" json:"ruleId"`
	Status       string `gorm:"size:32;not null;index" json:"status"`
	TriggerState string `gorm:"size:32;not null" json:"triggerState"`
	Message      string `gorm:"type:text" json:"message"`
	// ConditionSnapshot 保存触发判断时的数据快照，便于定位未知状态或账号来源问题。
	ConditionSnapshot string     `gorm:"type:text" json:"conditionSnapshot"`
	Result            string     `gorm:"type:text" json:"result"`
	StartedAt         time.Time  `json:"startedAt"`
	FinishedAt        *time.Time `json:"finishedAt"`
	CreatedAt         time.Time  `json:"createdAt"`
}

// TableName 返回自动化运行记录表名。
func (AutomationRun) TableName() string {
	return "automation_runs"
}

// CreateAutomationRun 在同一事务中写入结果并清理当前流程的旧记录。
func CreateAutomationRun(db *gorm.DB, run *AutomationRun) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(run).Error; err != nil {
			return err
		}
		return pruneAutomationRuns(tx.Where("rule_id = ?", run.RuleID))
	})
}

// 每条流程按记录 ID 倒序查找第十条，只删除比它更早的记录；不足十条时子查询返回 NULL。
func pruneAutomationRuns(db *gorm.DB) error {
	return db.Where(`id < (
		SELECT recent.id FROM automation_runs AS recent
		WHERE recent.rule_id = automation_runs.rule_id
		ORDER BY recent.id DESC LIMIT 1 OFFSET ?
	)`, AutomationRunHistoryLimit-1).Delete(&AutomationRun{}).Error
}
