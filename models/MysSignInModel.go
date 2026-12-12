package models

import "time"

// MysSignRunBatch tracks an asynchronous multi-account sign-in request.
type MysSignRunBatch struct {
	ID           string     `gorm:"primaryKey;size:32" json:"id"`
	Trigger      string     `gorm:"size:32;not null;index" json:"trigger"`
	Status       string     `gorm:"size:32;not null;index" json:"status"`
	AccountCount int        `gorm:"not null" json:"accountCount"`
	SuccessCount int        `gorm:"not null;default:0" json:"successCount"`
	FailedCount  int        `gorm:"not null;default:0" json:"failedCount"`
	Summary      string     `gorm:"type:text" json:"summary"`
	CreatedAt    time.Time  `gorm:"index" json:"createdAt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
}

func (MysSignRunBatch) TableName() string { return "mys_sign_run_batches" }

// MysSignRunLog is one account's result within a batch. Output is redacted
// before persistence.
type MysSignRunLog struct {
	ID          uint64     `gorm:"primaryKey" json:"id"`
	BatchID     string     `gorm:"size:32;not null;index" json:"batchId"`
	AccountID   string     `gorm:"size:32;not null;index:idx_mys_sign_account_time,priority:1" json:"accountId"`
	AccountName string     `gorm:"size:128;not null" json:"accountName"`
	Trigger     string     `gorm:"size:32;not null" json:"trigger"`
	Status      string     `gorm:"size:32;not null;index" json:"status"`
	Summary     string     `gorm:"type:text" json:"summary"`
	Output      string     `gorm:"type:text" json:"output"`
	CreatedAt   time.Time  `gorm:"index:idx_mys_sign_account_time,priority:2" json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
}

func (MysSignRunLog) TableName() string { return "mys_sign_run_logs" }
