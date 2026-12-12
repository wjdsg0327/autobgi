package models

import (
	"encoding/json"
	"time"
)

type LogAutomationRule struct {
	ID        uint                   `gorm:"primaryKey" json:"id"`
	Enabled   bool                   `gorm:"default:true" json:"enabled"`
	Keywords  []LogAutomationKeyword `gorm:"foreignKey:RuleID;constraint:OnDelete:CASCADE" json:"keywords"`
	Actions   []LogAutomationAction  `gorm:"foreignKey:RuleID;constraint:OnDelete:CASCADE" json:"actions"`
	CreatedAt time.Time              `json:"createdAt"`
	UpdatedAt time.Time              `json:"updatedAt"`
}

func (LogAutomationRule) TableName() string {
	return "log_automation_rules"
}

type LogAutomationKeyword struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	RuleID  uint   `gorm:"index:idx_log_automation_keyword_rule" json:"ruleId"`
	Keyword string `gorm:"size:255;index" json:"keyword"`
	// MatchMode 保存 contains 或 regex，空值由兼容逻辑按 contains 处理。
	MatchMode string `gorm:"size:16;default:contains;index" json:"matchMode"`
}

func (LogAutomationKeyword) TableName() string {
	return "log_automation_keywords"
}

type LogAutomationAction struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	RuleID   uint   `gorm:"index:idx_log_automation_action_rule" json:"ruleId"`
	Sort     int    `gorm:"index:idx_log_automation_action_rule" json:"sort"`
	Behavior string `gorm:"size:64" json:"behavior"`
	Data     string `gorm:"type:text" json:"data"`
	// AI 监控 Key 只保存当前 Windows 用户可解密的密文，禁止进入接口和导出数据。
	MonitorKeyCipher string    `gorm:"type:text" json:"-"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

func (LogAutomationAction) TableName() string {
	return "log_automation_actions"
}

// MarshalJSON 仅公开节点是否配置了 Key，列表与单条保存响应共用此视图。
func (a LogAutomationAction) MarshalJSON() ([]byte, error) {
	type publicAction LogAutomationAction
	return json.Marshal(struct {
		publicAction
		MonitorKeyConfigured bool `json:"monitorKeyConfigured,omitempty"`
	}{publicAction(a), a.MonitorKeyCipher != ""})
}
