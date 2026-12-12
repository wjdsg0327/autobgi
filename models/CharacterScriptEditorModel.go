package models

import "time"

// CharacterScriptEditorState 只记住配置组的自动填写角色，脚本实际设置仍以配置文件为准。
type CharacterScriptEditorState struct {
	GroupName    string    `gorm:"primaryKey;size:128" json:"group"`
	DraftJSON    string    `gorm:"type:text" json:"draft"`
	MaterialHash string    `gorm:"size:64" json:"materialHash"` // 只关联天赋书与首领，队伍和调度变化不丢失角色。
	UpdatedAt    time.Time `json:"updatedAt"`
}
