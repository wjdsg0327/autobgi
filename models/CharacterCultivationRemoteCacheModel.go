package models

// CharacterCultivationRemoteCache 按角色 ID 保存米游社角色资料和培养计算响应。
type CharacterCultivationRemoteCache struct {
	CharacterID  int64  `gorm:"column:character_id;primaryKey;autoIncrement:false" json:"characterId"` // 使用游戏角色 ID 定位缓存记录。
	Name         string `gorm:"column:name;type:text;not null" json:"name"`                            // 保存角色名称，便于排查缓存内容。
	ResponseInfo string `gorm:"column:response_info;type:text;not null" json:"responseInfo"`           // 保存远程返回信息及对应请求参数。
}

// TableName 固定角色培养远程缓存的数据表名称。
func (CharacterCultivationRemoteCache) TableName() string {
	return "character_cultivation_remote_cache"
}
