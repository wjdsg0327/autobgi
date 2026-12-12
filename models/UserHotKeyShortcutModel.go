package models

import "time"

type UserHotKeyShortcut struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserKey   string    `gorm:"size:128;index:idx_user_hot_key_name,unique" json:"userKey"`
	Name      string    `gorm:"size:128;index:idx_user_hot_key_name,unique" json:"name"`
	KeyValue  string    `gorm:"size:64;column:key_value" json:"key"`
	Sort      int       `gorm:"column:sort;index" json:"sort"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (UserHotKeyShortcut) TableName() string {
	return "user_hot_key_shortcuts"
}
