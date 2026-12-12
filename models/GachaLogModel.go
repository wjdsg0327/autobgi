package models

import "time"

// GachaAccount stores locally imported Genshin account metadata. OwnerKey is kept
// for backward compatibility only; reads and synchronization boundaries use UID.
type GachaAccount struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	OwnerKey      string    `gorm:"size:191;not null;uniqueIndex:idx_gacha_account_owner_uid" json:"-"`
	UID           string    `gorm:"size:32;not null;uniqueIndex:idx_gacha_account_owner_uid;index:idx_gacha_account_uid" json:"uid"`
	Region        string    `gorm:"size:32;index" json:"region"`
	FirstSyncedAt time.Time `json:"first_synced_at"`
	LastSyncedAt  time.Time `json:"last_synced_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (GachaAccount) TableName() string { return "genshin_gacha_accounts" }

// GachaRecord stores one immutable wish record. GachaID remains a string because
// miHoYo IDs are opaque and must not be truncated by integer conversions.
type GachaRecord struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	OwnerKey     string    `gorm:"size:191;not null;uniqueIndex:idx_gacha_record_owner_uid_gid" json:"-"`
	UID          string    `gorm:"size:32;not null;uniqueIndex:idx_gacha_record_owner_uid_gid;index:idx_gacha_record_query,priority:1;index:idx_gacha_record_text_query,priority:1;index:idx_gacha_record_rank_text,priority:1" json:"uid"`
	GachaID      string    `gorm:"size:64;not null;uniqueIndex:idx_gacha_record_owner_uid_gid" json:"gacha_id"`
	GachaType    int       `gorm:"not null;index:idx_gacha_record_query,priority:2;index:idx_gacha_record_text_query,priority:2" json:"gacha_type"`
	ItemID       string    `gorm:"size:64" json:"item_id"`
	Name         string    `gorm:"size:191;index" json:"name"`
	ItemType     string    `gorm:"size:32" json:"item_type"`
	RankType     int       `gorm:"not null;index:idx_gacha_record_rank;index:idx_gacha_record_rank_text,priority:2" json:"rank_type"`
	Count        int       `gorm:"not null;default:1" json:"count"`
	WishTime     time.Time `gorm:"not null;index:idx_gacha_record_query,priority:3;index:idx_gacha_record_time" json:"-"`
	WishTimeText string    `gorm:"size:19;not null;default:'';index:idx_gacha_record_text_query,priority:3;index:idx_gacha_record_rank_text,priority:3" json:"time"`
	Lang         string    `gorm:"size:24" json:"lang"`
	CreatedAt    time.Time `json:"created_at"`
}

func (GachaRecord) TableName() string { return "genshin_gacha_records" }
