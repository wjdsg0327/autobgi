package GachaLog

import (
	"sort"

	"auto-bgi/models"
)

func (s *Service) Summary(uid string, pool int) (Summary, error) {
	if err := s.ensureAccount(uid); err != nil {
		return Summary{}, err
	}
	var allRecords []models.GachaRecord
	deduplicatedIDs := s.db.Model(&models.GachaRecord{}).
		Select("MIN(id)").Where("uid = ?", uid).Group("gacha_id")
	if err := s.db.Where("uid = ? AND id IN (?)", uid, deduplicatedIDs).
		Order("wish_time_text ASC").Order("length(gacha_id) ASC").Order("gacha_id ASC").Find(&allRecords).Error; err != nil {
		return Summary{}, &gachaError{Kind: errorDatabase, Stage: "read_summary", Cause: err}
	}
	sortRecordsAscending(allRecords)
	selectedRecords := allRecords
	if pool != PoolAll {
		selectedRecords = filterPoolRecords(allRecords, pool)
	}
	result := buildSummary(uid, pool, selectedRecords)
	result.Pools = make([]PoolSummary, 0, len(queryPools))
	for _, currentPool := range queryPools {
		poolRecords := filterPoolRecords(allRecords, currentPool)
		poolSummary := buildSummary(uid, currentPool, poolRecords)
		result.Pools = append(result.Pools, PoolSummary{
			Pool:                currentPool,
			PoolName:            poolName(currentPool),
			Total:               poolSummary.Total,
			FiveCount:           poolSummary.FiveCount,
			FourCount:           poolSummary.FourCount,
			ThreeCount:          poolSummary.ThreeCount,
			CurrentPity:         poolSummary.CurrentPity,
			AverageFiveInterval: poolSummary.AverageFiveInterval,
			LastTime:            poolSummary.LastTime,
		})
	}
	return result, nil
}

func filterPoolRecords(records []models.GachaRecord, pool int) []models.GachaRecord {
	result := make([]models.GachaRecord, 0)
	for _, record := range records {
		if normalizedPool(record.GachaType) == pool {
			result = append(result, record)
		}
	}
	return result
}

func buildSummary(uid string, selectedPool int, records []models.GachaRecord) Summary {
	result := Summary{
		UID:       uid,
		Pool:      selectedPool,
		PoolName:  poolName(selectedPool),
		FiveStars: []FiveStarEntry{},
		Pools:     []PoolSummary{},
	}
	if len(records) == 0 {
		return result
	}

	ordered := append([]models.GachaRecord(nil), records...)
	sortRecordsAscending(ordered)
	first := recordTimeText(ordered[0])
	last := recordTimeText(ordered[len(ordered)-1])
	if first != "" {
		result.FirstTime = &first
	}
	if last != "" {
		result.LastTime = &last
	}

	pullCounts := make(map[int]int)
	lastFiveAt := make(map[int]int)
	intervalTotal := 0
	for _, record := range ordered {
		pool := normalizedPool(record.GachaType)
		count := record.Count
		if count < 1 {
			count = 1
		}
		pullCounts[pool] += count
		result.Total += count
		switch record.RankType {
		case 5:
			result.FiveCount += count
			interval := pullCounts[pool] - lastFiveAt[pool]
			lastFiveAt[pool] = pullCounts[pool]
			intervalTotal += interval
			// 摘要透传入库时保存的物品 ID，便于前端按望月索引显示图标。
			result.FiveStars = append(result.FiveStars, FiveStarEntry{
				GachaID:        record.GachaID,
				ItemID:         record.ItemID,
				Name:           record.Name,
				ItemType:       record.ItemType,
				RankType:       record.RankType,
				GachaType:      record.GachaType,
				Pool:           pool,
				PoolName:       poolName(pool),
				Time:           recordTimeText(record),
				PullsSinceLast: interval,
			})
		case 4:
			result.FourCount += count
		case 3:
			result.ThreeCount += count
		}
	}
	if len(result.FiveStars) > 0 {
		result.AverageFiveInterval = float64(intervalTotal) / float64(len(result.FiveStars))
	}
	if selectedPool != PoolAll {
		pity := pullCounts[selectedPool] - lastFiveAt[selectedPool]
		result.CurrentPity = &pity
	}
	sort.SliceStable(result.FiveStars, func(i, j int) bool {
		if result.FiveStars[i].Time == result.FiveStars[j].Time {
			return decimalIDCompare(result.FiveStars[i].GachaID, result.FiveStars[j].GachaID) > 0
		}
		return result.FiveStars[i].Time > result.FiveStars[j].Time
	})
	return result
}

func sortRecordsAscending(records []models.GachaRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		leftTime := recordTimeText(records[i])
		rightTime := recordTimeText(records[j])
		if leftTime == rightTime {
			return decimalIDCompare(records[i].GachaID, records[j].GachaID) < 0
		}
		return leftTime < rightTime
	})
}

func recordTimeText(record models.GachaRecord) string {
	if record.WishTimeText != "" {
		return record.WishTimeText
	}
	if record.WishTime.IsZero() {
		return ""
	}
	return record.WishTime.Format("2006-01-02 15:04:05")
}
