package models

import "time"

type MysCharacterPanelCache struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UID       string    `gorm:"size:32;index:idx_mys_character_panel_uid_region,unique" json:"uid"`
	Region    string    `gorm:"size:32;index:idx_mys_character_panel_uid_region,unique" json:"region"`
	RoleJSON  string    `gorm:"type:text" json:"role_json"`
	RawData   string    `gorm:"type:text" json:"raw_data"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MysCharacterPanelCache) TableName() string {
	return "mys_character_panel_cache"
}
