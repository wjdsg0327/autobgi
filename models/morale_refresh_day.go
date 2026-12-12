package models

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ErrMoraleArchiveIncomplete 表示旧归档缺少可精确切分时间范围的原始记录。
var ErrMoraleArchiveIncomplete = errors.New("历史摩拉归档缺少完整的原始时间明细，无法按4点准确查询，请切换为0点查询")

// QueryMoraleRefreshDay 按游戏刷新日还原明细，日归档、月归档和实时明细是独立记录。
func QueryMoraleRefreshDay(uid, date string) ([]MoraleRecord, error) {
	// 兼容历史接口可能传入的斜杠日期，再统一使用标准日期键参与查询。
	date = strings.ReplaceAll(strings.TrimSpace(date), "/", "-")
	day, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil || day.Format("2006-01-02") != date {
		return nil, fmt.Errorf("日期格式必须为 YYYY-MM-DD")
	}
	start := day.Add(4 * time.Hour)
	end := day.AddDate(0, 0, 1).Add(4 * time.Hour)
	days := map[string]bool{
		date: true,
		day.AddDate(0, 0, 1).Format("2006-01-02"): true,
	}
	months := []string{date[:7]}
	nextMonth := day.AddDate(0, 0, 1).Format("2006-01")
	if nextMonth != months[0] {
		months = append(months, nextMonth)
	}
	var result []MoraleRecord
	err = DB.Transaction(func(tx *gorm.DB) error {
		var archives []MoraleRecord
		// 每个归档只读取一次；月归档的顶层 sources 与 days 不可叠加。
		if err := tx.Where(
			"uid = ? AND ((record_type = ? AND (REPLACE(period, '/', '-') IN ? OR REPLACE(SUBSTR(time, 1, 10), '/', '-') IN ?)) OR (record_type = ? AND (REPLACE(period, '/', '-') IN ? OR REPLACE(SUBSTR(time, 1, 7), '/', '-') IN ?)))",
			uid,
			MoraleRecordTypeDay,
			[]string{date, day.AddDate(0, 0, 1).Format("2006-01-02")},
			[]string{date, day.AddDate(0, 0, 1).Format("2006-01-02")},
			MoraleRecordTypeMonth,
			months,
			months,
		).Find(&archives).Error; err != nil {
			return err
		}
		for _, archive := range archives {
			sources, err := moraleRefreshArchiveSources(archive, days)
			if err != nil {
				return err
			}
			for _, source := range sources {
				at, err := moraleRefreshSourceTime(source.Time)
				if err != nil {
					return ErrMoraleArchiveIncomplete
				}
				if at.Before(start) || !at.Before(end) {
					continue
				}
				// 展开重复来源以保留单条金额、动作和怪物档位。
				for i := 0; i < source.Count; i++ {
					result = append(result, MoraleRecord{
						UID:        uid,
						Name:       archive.Name,
						Time:       source.Time,
						Num:        source.Morale,
						Action:     source.Action,
						ActionID:   source.ActionID,
						RecordType: MoraleRecordTypeDetail,
						Period:     at.Format("2006-01-02"),
					})
				}
			}
		}

		var details []MoraleRecord
		// 实时明细直接按本地时间切分，覆盖尚未归档的记录。
		if err := tx.Where(
			"uid = ? AND (period IN ? OR time LIKE ? OR time LIKE ? OR time LIKE ? OR time LIKE ?) AND "+moraleDetailWhere,
			uid,
			[]string{date, day.AddDate(0, 0, 1).Format("2006-01-02")},
			date+"%",
			day.AddDate(0, 0, 1).Format("2006-01-02")+"%",
			strings.ReplaceAll(date, "-", "/")+"%",
			strings.ReplaceAll(day.AddDate(0, 0, 1).Format("2006-01-02"), "-", "/")+"%",
			MoraleRecordTypeDetail,
		).Find(&details).Error; err != nil {
			return err
		}
		for _, detail := range details {
			at, err := moraleRefreshSourceTime(detail.Time)
			if err != nil {
				return ErrMoraleArchiveIncomplete
			}
			if !at.Before(start) && at.Before(end) {
				result = append(result, detail)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// 统一按来源时间倒序，保持前端台账与自然日查询的展示顺序一致。
	sort.SliceStable(result, func(i, j int) bool {
		left, _ := moraleRefreshSourceTime(result[i].Time)
		right, _ := moraleRefreshSourceTime(result[j].Time)
		return left.After(right)
	})
	return result, nil
}

// moraleRefreshArchiveSources 校验覆盖范围和计数，防止缺失明细被误认为零收益。
func moraleRefreshArchiveSources(record MoraleRecord, days map[string]bool) ([]moraleRemarkSource, error) {
	remark, ok := parseMoraleRemark(record.Mark)
	if !ok {
		return nil, ErrMoraleArchiveIncomplete
	}
	if record.RecordType == MoraleRecordTypeMonth && len(remark.Days) > 0 {
		count, total := 0, 0
		var result []moraleRemarkSource
		seen := make(map[string]bool)
		month := strings.ReplaceAll(strings.TrimSpace(record.Period), "/", "-")
		if len(month) != 7 && len(record.Time) >= 7 {
			month = strings.ReplaceAll(record.Time[:7], "/", "-")
		}
		for _, day := range remark.Days {
			period := strings.ReplaceAll(day.Period, "/", "-")
			if len(period) != 10 || !strings.HasPrefix(period, month+"-") || seen[period] || day.TotalCount <= 0 {
				return nil, ErrMoraleArchiveIncomplete
			}
			seen[period] = true
			count += day.TotalCount
			total += day.TotalMorale
			if !days[period] {
				continue
			}
			if !moraleRefreshSourcesComplete(day.Sources, period, day.TotalCount, day.TotalMorale) {
				return nil, ErrMoraleArchiveIncomplete
			}
			result = append(result, day.Sources...)
		}
		if record.DetailCount <= 0 || count != record.DetailCount || total != record.Num {
			return nil, ErrMoraleArchiveIncomplete
		}
		return result, nil
	}

	period := strings.ReplaceAll(strings.TrimSpace(record.Period), "/", "-")
	expectedLength := 10
	if record.RecordType == MoraleRecordTypeMonth {
		expectedLength = 7
	}
	if len(period) != expectedLength && len(record.Time) >= expectedLength {
		period = strings.ReplaceAll(record.Time[:expectedLength], "/", "-")
	}
	if len(period) != expectedLength || !moraleRefreshSourcesComplete(remark.Sources, period, record.DetailCount, record.Num) {
		return nil, ErrMoraleArchiveIncomplete
	}
	return remark.Sources, nil
}

// moraleRefreshSourcesComplete 同时核对时间、笔数与金额，防止部分归档生成错误结果。
func moraleRefreshSourcesComplete(sources []moraleRemarkSource, period string, count, total int) bool {
	if count <= 0 || len(sources) == 0 {
		return false
	}
	actualCount, actualTotal := 0, 0
	for _, source := range sources {
		at, err := moraleRefreshSourceTime(source.Time)
		if err != nil || source.Count <= 0 || !strings.HasPrefix(at.Format("2006-01-02"), period) {
			return false
		}
		actualCount += source.Count
		actualTotal += source.Morale * source.Count
	}
	return actualCount == count && actualTotal == total
}

// moraleRefreshSourceTime 使用札记原始本地时间，不进行时区换算。
func moraleRefreshSourceTime(value string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006/01/02 15:04:05"} {
		if at, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return at, nil
		}
	}
	return time.Time{}, ErrMoraleArchiveIncomplete
}
