package models

import (
	"strings"
	"time"

	"gorm.io/gorm/clause"
)

const (
	ScriptGroupCollectionKindCategory = "category"
	ScriptGroupCollectionKindQuickSet = "quick_set"
)

// ScriptGroupCollection 保存用户创建的分类或快捷组合。
type ScriptGroupCollection struct {
	ID        uint                          `gorm:"primaryKey" json:"id"`
	UserKey   string                        `gorm:"size:128;uniqueIndex:idx_script_group_collection_user_kind_name" json:"userKey"`
	Kind      string                        `gorm:"size:32;uniqueIndex:idx_script_group_collection_user_kind_name;index:idx_script_group_collection_order" json:"kind"`
	Name      string                        `gorm:"size:128;uniqueIndex:idx_script_group_collection_user_kind_name" json:"name"`
	Color     string                        `gorm:"size:32" json:"color"`
	Sort      int                           `gorm:"index:idx_script_group_collection_order" json:"sort"`
	Members   []ScriptGroupCollectionMember `gorm:"foreignKey:CollectionID;constraint:OnDelete:CASCADE" json:"members,omitempty"`
	CreatedAt time.Time                     `json:"createdAt"`
	UpdatedAt time.Time                     `json:"updatedAt"`
}

func (ScriptGroupCollection) TableName() string {
	return "script_group_collection"
}

// ScriptGroupCollectionMember 保存集合成员及其显示顺序。
type ScriptGroupCollectionMember struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	CollectionID uint      `gorm:"uniqueIndex:idx_script_group_collection_member;index:idx_script_group_collection_member_order" json:"collectionId"`
	GroupName    string    `gorm:"size:512;uniqueIndex:idx_script_group_collection_member" json:"groupName"`
	Sort         int       `gorm:"index:idx_script_group_collection_member_order" json:"sort"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (ScriptGroupCollectionMember) TableName() string {
	return "script_group_collection_member"
}

// ScriptGroupPreference 保存用户对单个配置组的收藏和排序偏好。
type ScriptGroupPreference struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserKey   string    `gorm:"size:128;uniqueIndex:idx_script_group_preference_user_group" json:"userKey"`
	GroupName string    `gorm:"size:512;uniqueIndex:idx_script_group_preference_user_group" json:"groupName"`
	Favorite  bool      `json:"favorite"`
	Sort      int       `json:"sort"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (ScriptGroupPreference) TableName() string {
	return "script_group_preference"
}

// ScriptGroupWorkspaceSetting 保存用户工作台设置的 JSON 对象。
type ScriptGroupWorkspaceSetting struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	UserKey      string    `gorm:"size:128;uniqueIndex" json:"userKey"`
	SettingsJSON string    `gorm:"type:text" json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (ScriptGroupWorkspaceSetting) TableName() string {
	return "script_group_workspace_setting"
}

// ScriptGroupRuntime 保存配置组最近一次确认启动成功的时间。
type ScriptGroupRuntime struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	GroupName     string    `gorm:"size:512;uniqueIndex" json:"groupName"`
	LastStartedAt time.Time `gorm:"index" json:"lastStartedAt"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (ScriptGroupRuntime) TableName() string {
	return "script_group_runtime"
}

// RecordScriptGroupRuntime 批量记录配置组启动时间，重复名称只写入一次。
func RecordScriptGroupRuntime(groupNames []string, startedAt time.Time) error {
	if DB == nil {
		return nil
	}

	seen := make(map[string]struct{}, len(groupNames))
	rows := make([]ScriptGroupRuntime, 0, len(groupNames))
	for _, groupName := range groupNames {
		groupName = strings.TrimSpace(groupName)
		if groupName == "" {
			continue
		}
		if _, ok := seen[groupName]; ok {
			continue
		}
		seen[groupName] = struct{}{}
		rows = append(rows, ScriptGroupRuntime{
			GroupName:     groupName,
			LastStartedAt: startedAt,
		})
	}
	if len(rows) == 0 {
		return nil
	}

	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "group_name"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"last_started_at": startedAt,
			"updated_at":      startedAt,
		}),
	}).Create(&rows).Error
}
