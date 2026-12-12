package models

import "time"

type CharacterPlan struct {
	ID            uint   `gorm:"primaryKey" json:"id"`
	CharacterName string `gorm:"size:64;index" json:"characterName"`
	OneLong       string `gorm:"size:128" json:"oneLong"`
	RankedGroup   string `gorm:"size:128" json:"rankedGroup"`
	DefaultTalent string `gorm:"size:128" json:"defaultTalent"`
	IsRanked      bool   `json:"isRanked"`
	IsTalent      bool   `json:"isTalent"`
	// 培养计划绑定面板与库存身份，旧记录保持未绑定状态，等待用户明确选择。
	Name        string     `gorm:"size:128" json:"name"`
	UID         string     `gorm:"size:32;index" json:"uid"`
	Region      string     `gorm:"size:32" json:"region"`
	BagAccount  *string    `gorm:"size:128" json:"bagAccount"`
	TargetsJSON string     `gorm:"type:text" json:"targetsJson"`
	Paused      bool       `json:"paused"`
	Priority    int        `gorm:"default:100" json:"priority"`
	SyncedAt    *time.Time `json:"syncedAt"`
	SyncStatus  string     `gorm:"size:32" json:"syncStatus"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// CharacterPlanSyncRecord 保存一次数据库与配置文件联动的备份，恢复时核对当前版本。
type CharacterPlanSyncRecord struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Operation   string    `gorm:"size:32" json:"operation"`
	PlanID      uint      `gorm:"index" json:"planId"`
	PlanName    string    `gorm:"size:128" json:"planName"`
	BeforePlan  string    `gorm:"type:text" json:"-"`
	AfterPlan   string    `gorm:"type:text" json:"-"`
	BeforePlans string    `gorm:"type:text" json:"-"` // 同组旧计划批量绑定时保存全部原始记录。
	AfterPlans  string    `gorm:"type:text" json:"-"` // 批量恢复同样核对所有受影响计划。
	FilesJSON   string    `gorm:"type:text" json:"-"`
	Status      string    `gorm:"size:32;index" json:"status"` // 区分成功、已回滚和需要人工恢复的同步。
	Error       string    `gorm:"type:text" json:"error"`      // 保留失败原因，重试时能够追溯。
	CreatedAt   time.Time `json:"createdAt"`
}

func (CharacterPlan) TableName() string {
	return "character_plan"
}
