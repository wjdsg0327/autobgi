package models

import "time"

// CookingProgressPlan 保存用户在指定扫描账户下的料理计划，版本号防止旧页面覆盖新配置。
type CookingProgressPlan struct {
	ID        uint   `gorm:"primaryKey"`
	UserKey   string `gorm:"size:128;not null;uniqueIndex:idx_cooking_user_account"`
	Account   string `gorm:"size:255;not null;uniqueIndex:idx_cooking_user_account"`
	Revision  int64  `gorm:"not null"`
	PlanJSON  string `gorm:"type:text;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName 使用独立表保存料理计划，不改变背包关注偏好的语义。
func (CookingProgressPlan) TableName() string {
	return "genshin_cooking_progress_plans"
}
