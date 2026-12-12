package models

import "time"

// AbgiTeamConnection stores an outbound ABGI node. API keys are protected by
// the Windows credential protector before they reach this table.
type AbgiTeamConnection struct {
	ID               string     `gorm:"size:36;primaryKey" json:"id"`
	DisplayName      string     `gorm:"size:128;not null" json:"displayName"`
	SystemName       string     `gorm:"size:255" json:"systemName"`
	Address          string     `gorm:"size:2048;not null;uniqueIndex" json:"address"`
	APIKeyCiphertext string     `gorm:"type:text;not null" json:"-"`
	Enabled          bool       `gorm:"not null;default:true;index" json:"enabled"`
	ConnectionStatus string     `gorm:"size:32;not null;default:unknown;index" json:"connectionStatus"`
	LastCheckedAt    *time.Time `json:"lastCheckedAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

func (AbgiTeamConnection) TableName() string {
	return "abgi_team_connections"
}
