package models

import "time"

// SessionActionTemplate is an administrator-defined executable launch template.
// ArgumentsJSON is a JSON array; arguments are never interpreted as a shell command.
// Kind selects a built-in task type ("custom", or one of the BGI one-dragon /
// group shortcuts); only custom templates use ArgumentsJSON. BetterGI templates
// keep named targets and resolve their arguments immediately before dispatch.
type SessionActionTemplate struct {
	ID               string    `gorm:"primaryKey;size:36" json:"id"`
	Name             string    `gorm:"size:128;uniqueIndex;not null" json:"name"`
	Description      string    `gorm:"size:512" json:"description"`
	Kind             string    `gorm:"size:32;not null;default:custom" json:"kind"`
	ExecutablePath   string    `gorm:"size:2048;not null" json:"executablePath"`
	ArgumentsJSON    string    `gorm:"type:text;not null" json:"-"`
	OneDragonName    string    `gorm:"size:256" json:"oneDragonName,omitempty"`
	GroupNamesJSON   string    `gorm:"type:text" json:"-"`
	WorkingDirectory string    `gorm:"size:2048" json:"workingDirectory"`
	Enabled          bool      `gorm:"not null" json:"enabled"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

func (SessionActionTemplate) TableName() string { return "session_action_templates" }

// SessionActionRun is the durable audit trail for a requested session launch.
type SessionActionRun struct {
	ID                  string     `gorm:"primaryKey;size:36" json:"id"`
	ActionID            string     `gorm:"size:36;index;not null" json:"actionId"`
	ActionName          string     `gorm:"size:128;not null" json:"actionName"`
	ProfileID           string     `gorm:"size:36;index;not null" json:"profileId"`
	ProfileName         string     `gorm:"size:128;not null" json:"profileName"`
	TargetAccount       string     `gorm:"size:512;not null" json:"targetAccount"`
	Operator            string     `gorm:"size:128;not null" json:"operator"`
	ClientIP            string     `gorm:"size:64;not null" json:"-"`
	SessionID           uint32     `json:"sessionId"`
	Status              string     `gorm:"size:32;index;not null" json:"status"`
	TaskPath            string     `gorm:"size:1024" json:"-"`
	InstanceGUID        string     `gorm:"size:64" json:"instanceGuid,omitempty"`
	ErrorCode           string     `gorm:"size:64" json:"errorCode,omitempty"`
	ErrorMessage        string     `gorm:"size:512" json:"error,omitempty"`
	CreatedAt           time.Time  `gorm:"index" json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
	ProfileStartedAt    *time.Time `json:"profileStartedAt,omitempty"`
	SessionDiscoveredAt *time.Time `json:"sessionDiscoveredAt,omitempty"`
	LaunchRequestedAt   *time.Time `json:"launchRequestedAt,omitempty"`
	CompletedAt         *time.Time `json:"completedAt,omitempty"`
	TaskRetiredAt       *time.Time `gorm:"index" json:"-"`
}

func (SessionActionRun) TableName() string { return "session_action_runs" }
