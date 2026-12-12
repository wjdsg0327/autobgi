package bgiStatus

import (
	"auto-bgi/models"
	"fmt"
	"sort"
	"time"
)

func ArchiveAverageExecuteTime(archiveRecords []models.ArchiveRecords) (string, error) {
	durations := make([]time.Duration, 0, len(archiveRecords))
	for _, archiveRecord := range archiveRecords {
		duration, err := time.ParseDuration(archiveRecord.ExecuteTime)
		if err != nil {
			return "", err
		}
		durations = append(durations, duration)
	}
	if len(durations) == 0 {
		return "", nil
	}

	sort.Slice(durations, func(i, j int) bool {
		return durations[i] < durations[j]
	})
	if len(durations) >= 3 {
		durations = durations[1 : len(durations)-1]
	}

	var total time.Duration
	for _, duration := range durations {
		total += duration
	}
	average := total / time.Duration(len(durations))
	return average.Round(time.Second).String(), nil
}

// 查询所有规定记录
func ArchiveRecordList() (map[string]string, error) {
	var archiveRecords []models.ArchiveRecords

	tx := models.DB.Model(&models.ArchiveRecords{}).Order("title ASC, created_at DESC, id DESC").Find(&archiveRecords)
	if tx.Error != nil {
		return nil, tx.Error
	}
	grouped := make(map[string][]models.ArchiveRecords)
	for _, archiveRecord := range archiveRecords {
		if len(grouped[archiveRecord.Title]) >= 7 {
			continue
		}
		grouped[archiveRecord.Title] = append(grouped[archiveRecord.Title], archiveRecord)
	}

	dataMap := make(map[string]string)
	for title, records := range grouped {
		executeTime, err := ArchiveAverageExecuteTime(records)
		if err != nil {
			return nil, err
		}
		dataMap[title] = executeTime
	}

	return dataMap, nil

}

// 根据名字查询单条记录
func ArchiveRecordDetail(title string) (models.ArchiveRecords, error) {

	archiveRecords := models.ListArchiveRecordsByTitle(title)
	if len(archiveRecords) == 0 {
		return models.ArchiveRecords{}, fmt.Errorf("未找到归档记录: %s", title)
	}
	executeTime, err := ArchiveAverageExecuteTime(archiveRecords)
	if err != nil {
		return models.ArchiveRecords{}, err
	}
	archiveRecords[0].ExecuteTime = executeTime
	return archiveRecords[0], nil
}
