package models

import (
	"auto-bgi/autoLog"
	"strings"
	"time"

	"gorm.io/gorm"
)

// DeleteArchiveRecord 用于删除档案记录
// 参数:
//
//	id - 要删除的档案记录的ID
//
// 返回值:
//
//	error - 操作过程中遇到的错误，如果删除成功则返回nil
func DeleteArchiveRecord(id int) error {

	// 使用config.DB执行删除操作，删除条件为传入的id
	db := DB.Delete(&ArchiveRecords{}, id)
	// 检查删除操作是否出错
	if db.Error != nil {
		return db.Error
	}
	// 如果删除成功，返回nil
	return nil
}

// DeleteAllArchiveRecords 删除所有归档记录的函数
func DeleteAllArchiveRecords() error {
	db := DB.Unscoped().
		Where("1 = 1").
		Delete(&ArchiveRecords{})

	if db.Error != nil {
		autoLog.Sugar.Error(db.Error)
		return db.Error
	}
	return nil
}

/**
 * 根据标题删除档案记录
 * @param title 要删除的档案记录的标题
 * @return interface{} 操作结果，成功返回nil，失败返回错误信息
 */
func DeleteArchiveRecordByTitle(title string) interface{} {
	// 使用Unscoped()进行软删除，彻底删除所有记录
	// 删除ArchiveRecords表中的所有记录
	db := DB.Unscoped().Where("title = ?", title).Delete(&ArchiveRecords{})
	// 检查操作是否出错
	if db.Error != nil {
		// 如果出错，返回错误信息
		return db.Error
	}
	// 操作成功，返回nil
	return nil

}

func InsertArchiveRecord(title string, s string) interface{} {

	// 创建一个新的ArchiveRecords对象，并设置其title和content字段
	archiveRecord := ArchiveRecords{Title: title, ExecuteTime: s}
	// 使用config.DB执行插入操作
	db := DB.Create(&archiveRecord)
	// 检查插入操作是否出错
	if db.Error != nil {
		return db.Error
	}
	// 插入成功，返回nil
	return nil
}

func UpsertArchiveRecordForDay(title string, duration time.Duration, createdAt time.Time) error {
	dayStart := time.Date(createdAt.Year(), createdAt.Month(), createdAt.Day(), 0, 0, 0, 0, createdAt.Location())
	nextDay := dayStart.AddDate(0, 0, 1)

	var archiveRecord ArchiveRecords
	db := DB.Where("title = ? AND created_at >= ? AND created_at < ?", title, dayStart, nextDay).
		Order("created_at DESC, id DESC").
		First(&archiveRecord)
	if db.Error == nil {
		archiveRecord.ExecuteTime = duration.String()
		archiveRecord.CreatedAt = createdAt
		if err := DB.Save(&archiveRecord).Error; err != nil {
			return err
		}
		return pruneArchiveRecords(title, 7)
	}
	if db.Error != gorm.ErrRecordNotFound {
		return db.Error
	}

	archiveRecord = ArchiveRecords{Title: title, ExecuteTime: duration.String(), CreatedAt: createdAt}
	if err := DB.Create(&archiveRecord).Error; err != nil {
		return err
	}
	return pruneArchiveRecords(title, 7)
}

func pruneArchiveRecords(title string, limit int) error {
	if limit <= 0 {
		return nil
	}

	var expired []ArchiveRecords
	db := DB.Where("title = ?", title).
		Order("created_at DESC, id DESC").
		Offset(limit).
		Find(&expired)
	if db.Error != nil {
		return db.Error
	}

	for _, record := range expired {
		if err := DB.Unscoped().Delete(&record).Error; err != nil {
			return err
		}
	}
	return nil
}

func GetArchiveRecordByTitle(name string) ArchiveRecords {
	if strings.Contains(name, "==(已经结束)") {
		name = strings.Replace(name, "==(已经结束)", "", 1)
	}

	var archiveRecords ArchiveRecords
	db := DB.Where("title = ?", name).First(&archiveRecords)
	if db.Error != nil {
		return archiveRecords
	}
	return archiveRecords

}

func ListArchiveRecordsByTitle(name string) []ArchiveRecords {
	if strings.Contains(name, "==(已经结束)") {
		name = strings.Replace(name, "==(已经结束)", "", 1)
	}

	var archiveRecords []ArchiveRecords
	db := DB.Where("title = ?", name).Order("created_at DESC, id DESC").Limit(7).Find(&archiveRecords)
	if db.Error != nil {
		return archiveRecords
	}
	return archiveRecords
}

func ListArchiveRecords() []ArchiveRecords {
	var archiveRecords []ArchiveRecords
	db := DB.Order("title ASC, created_at DESC, id DESC").Find(&archiveRecords)
	if db.Error != nil {
		return archiveRecords
	}
	return archiveRecords
}
