package models

import "time"

type ArchiveRecords struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `json:"title"`
	ExecuteTime string    `json:"execute_time"`
	CreatedAt   time.Time `json:"created_at"`
}

// 归档记录
func (ArchiveRecords) TableName() string {
	return "archive_records"
}

// OneLongPlan 一条龙计划
type OneLongPlan struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Type      string `json:"type"`
	Value     string `json:"value"`
	GroupName string `json:"groupName"`
}

func (OneLongPlan) TableName() string {
	return "OneLongPlan"
}

type AutoBgiConfig struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	AutoBgiKey   string `gorm:"auto_bgi_key"`
	AutoBgiValue string `gorm:"auto_bgi_value"`
}

// 配置
func (AutoBgiConfig) TableName() string {
	return "autoBgi_config"
}

// 定时任务
type TaskCron struct {
	ID             int    `json:"id"`                              // 数据库主键 ID
	EntryID        string `gorm:"column:entry_id" json:"entry_id"` // gocron 调度器的 UUID
	Name           string `json:"name"`
	Spec           string `json:"spec"`
	ScheduleType   string `gorm:"column:schedule_type" json:"schedule_type"`     // 调度方式，空值兼容历史 Cron 任务
	ScheduleConfig string `gorm:"column:schedule_config" json:"schedule_config"` // 调度方式的 JSON 配置
	Next           string `json:"next"`
	Data           string `json:"data"`   // 任务参数
	Status         int    `json:"status"` // 1=运行中, 0=暂停（持久化在 DB）
	Mark           string `json:"mark"`   //备注
	// AI 监控配置与排班同一行提交。公开接口单独组装摘要，密文不会随通用模型回传。
	MonitorBaseURL   string `gorm:"column:monitor_base_url" json:"-"`
	MonitorModel     string `gorm:"column:monitor_model" json:"-"`
	MonitorThinking  string `gorm:"column:monitor_thinking" json:"-"`
	MonitorKeyCipher string `gorm:"column:monitor_key_cipher" json:"-"`
}

func (TaskCron) TableName() string {
	return "TaskCron"
}

// 背包统计
type BackpackStatistics struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	Material string `json:"material"`
}

func (BackpackStatistics) TableName() string {
	return "BackpackStatistics"
}

// BagStatisticsViewPreference 保存背包统计页面的关注偏好，并保留旧排序字段兼容历史数据。
type BagStatisticsViewPreference struct {
	ID                   uint      `gorm:"primaryKey" json:"id"`
	UserKey              string    `gorm:"size:128;not null;uniqueIndex" json:"userKey"`
	SortMode             string    `gorm:"size:16;not null" json:"sortMode"`
	MaterialOrderJSON    string    `gorm:"type:text;not null" json:"-"`
	FollowedMaterialJSON string    `gorm:"type:text;not null;default:'[]'" json:"-"` // 当前用户关注材料 key 的 JSON 列表。
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

func (BagStatisticsViewPreference) TableName() string {
	return "bag_statistics_view_preference"
}

// 摩拉记录
type MoraleRecord struct {
	ID          uint64 `gorm:"primaryKey" json:"id"`
	UID         string `gorm:"index" json:"uid"`
	Name        string `json:"name"`
	Time        string `gorm:"index" json:"Time"`
	Num         int    `json:"morale"`                                      // 摩拉
	Action      string `json:"action"`                                      // 收入/支出
	ActionID    int    `gorm:"column:action_id;index" json:"action_id"`     // 米游社旅行札记动作ID
	RecordType  string `gorm:"column:record_type;index" json:"record_type"` // detail/day/month
	Period      string `gorm:"column:period;index" json:"period"`           // YYYY-MM-DD 或 YYYY-MM
	DetailCount int    `gorm:"column:detail_count" json:"detail_count"`     // 汇总包含的原始记录数
	Mark        string `gorm:"column:mark" json:"mark"`                     // 备注，汇总记录保存收益类型分布
}

func (MoraleRecord) TableName() string {
	return "MoraleRecord_two"
}

// 背包记录
type BackpackRecord struct {
	ID   uint64 `gorm:"primaryKey" json:"id"`
	UID  string `json:"uid"`
	Name string `json:"name"`
	Time string `json:"Time"`
	Type string `json:"type"`
	Num  int64  `json:"num"` // 数量
}

func (BackpackRecord) TableName() string {
	return "BackpackRecord"
}
