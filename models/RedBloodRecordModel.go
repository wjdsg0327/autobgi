package models

import "time"

type RedBloodRecord struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	EventTime  time.Time `gorm:"index" json:"event_time"`
	GroupName  string    `gorm:"size:255;index" json:"group_name"`
	RouteName  string    `gorm:"size:512;index" json:"route_name"`
	EventType  string    `gorm:"size:32;index" json:"event_type"`
	Source     string    `gorm:"size:32;index" json:"source"`
	HealCount  int       `gorm:"column:heal_count;default:0" json:"heal_count"`
	DeathCount int       `gorm:"column:death_count;default:0" json:"death_count"`
	CreatedAt  time.Time `json:"created_at"`
}

func (RedBloodRecord) TableName() string {
	return "RedBloodRecord"
}
