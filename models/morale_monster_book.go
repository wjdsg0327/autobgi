package models

import (
	"math"
	"sort"
	"time"
)

type MoraleMonsterBook struct {
	Scope       string               `json:"scope"`
	TotalCount  int                  `json:"total_count"`
	TotalMorale int                  `json:"total_morale"`
	EliteCount  int                  `json:"elite_count"`
	EliteMorale int                  `json:"elite_morale"`
	SmallCount  int                  `json:"small_count"`
	SmallMorale int                  `json:"small_morale"`
	Groups      []MoraleMonsterGroup `json:"groups"`
	Tiers       []MoraleMonsterTier  `json:"tiers"`
	UpdatedAt   string               `json:"updated_at"`
}

type MoraleMonsterGroup struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Count  int     `json:"count"`
	Morale int     `json:"morale"`
	Share  float64 `json:"share"`
}

type MoraleMonsterTier struct {
	Type         string  `json:"type"`
	SingleMorale int     `json:"single_morale"`
	AmountLabel  string  `json:"amount_label"`
	Count        int     `json:"count"`
	Morale       int     `json:"morale"`
	Share        float64 `json:"share"`
}

type moraleMonsterBucket struct {
	Type         string
	SingleMorale int
	AmountLabel  string
	Count        int
	Morale       int
}

func QueryMoraleMonsterBook(uid string) (MoraleMonsterBook, error) {
	var records []MoraleRecord
	err := DB.Model(&MoraleRecord{}).
		Where("uid = ? AND (record_type IN ? OR record_type = '' OR record_type IS NULL)",
			uid,
			[]string{MoraleRecordTypeDetail, MoraleRecordTypeDay, MoraleRecordTypeMonth},
		).
		Find(&records).Error
	if err != nil {
		return MoraleMonsterBook{}, err
	}
	return BuildMoraleMonsterBook(records), nil
}

func BuildMoraleMonsterBook(records []MoraleRecord) MoraleMonsterBook {
	book := MoraleMonsterBook{
		Scope:     "all",
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	buckets := newMoraleMonsterBuckets()
	archiveSources := collectMoraleArchiveSourceCounts(records)

	for _, record := range records {
		// 压缩并发读到 summary 与原 detail 时，只统计未被 sources 覆盖的 detail。
		if consumeMoraleArchiveSource(archiveSources, record) {
			continue
		}
		if mark, ok := parseMoraleRemark(record.Mark); ok {
			segments := moraleRemarkSegments(mark)
			if len(segments) > 0 {
				for _, segment := range segments {
					for _, detail := range segment.Details {
						addMoraleMonsterBookDetail(buckets, detail.Action, detail.SingleMorale, detail.Count, detail.Morale)
					}
					// 混合归档保留扣除明细后的旧动作，避免漏掉旧数据或重复累加新明细。
					for _, action := range remainingMoraleRemarkActions(segment.Actions, segment.Details) {
						addMoraleMonsterBookAction(buckets, action.Action, action.Count, action.Morale)
					}
					if len(segment.Details) == 0 && len(segment.Actions) == 0 {
						// 只有 sources 的旧归档按来源恢复怪物档位，避免整条汇总被跳过。
						for _, source := range segment.Sources {
							count := source.Count
							if count <= 0 {
								count = 1
							}
							addMoraleMonsterBookDetail(buckets, source.Action, source.Morale, count, source.Morale*count)
						}
					}
				}
				continue
			}
		}

		if classified, ok := ClassifyMoraleMonsterReward(record.ActionID, record.Action, record.Num); ok {
			addMoraleMonsterBucket(buckets, classified, record.Num, record.DetailCount, record.Num)
		}
	}

	book.Tiers = finalizeMoraleMonsterTiers(buckets)
	for _, tier := range book.Tiers {
		book.TotalCount += tier.Count
		book.TotalMorale += tier.Morale
		if tier.Type == MoraleMonsterSmall {
			book.SmallCount += tier.Count
			book.SmallMorale += tier.Morale
			continue
		}
		book.EliteCount += tier.Count
		book.EliteMorale += tier.Morale
	}

	for i := range book.Tiers {
		book.Tiers[i].Share = moraleShare(book.Tiers[i].Morale, book.TotalMorale)
	}
	book.Groups = []MoraleMonsterGroup{
		{
			Key:    "elite",
			Label:  "精英怪",
			Count:  book.EliteCount,
			Morale: book.EliteMorale,
			Share:  moraleShare(book.EliteMorale, book.TotalMorale),
		},
		{
			Key:    "small",
			Label:  "小怪",
			Count:  book.SmallCount,
			Morale: book.SmallMorale,
			Share:  moraleShare(book.SmallMorale, book.TotalMorale),
		},
	}

	return book
}

func newMoraleMonsterBuckets() map[string]*moraleMonsterBucket {
	buckets := map[string]*moraleMonsterBucket{}
	for _, seed := range []moraleMonsterBucket{
		{Type: MoraleMonsterElite, SingleMorale: 0, AmountLabel: "200 / 400 / 600 / 800 / 1200 / 3000"},
		{Type: MoraleMonsterSmall, SingleMorale: 0, AmountLabel: "其他击杀奖励"},
	} {
		item := seed
		buckets[seed.Type] = &item
	}
	return buckets
}

func addMoraleMonsterBookDetail(buckets map[string]*moraleMonsterBucket, action string, singleMorale int, count int, morale int) {
	if isMoraleMonsterRewardAboveTierLimit(0, action, singleMorale) {
		return
	}
	classified, ok := ClassifyMoraleMonsterReward(0, action, singleMorale)
	if !ok {
		return
	}
	addMoraleMonsterBucket(buckets, classified, singleMorale, count, morale)
}

func addMoraleMonsterBookAction(buckets map[string]*moraleMonsterBucket, action string, count int, morale int) {
	if count <= 0 {
		return
	}
	averageMorale := 0
	if count > 0 {
		averageMorale = int(math.Round(float64(morale) / float64(count)))
	}
	// 旧归档已明确保存怪物类型时沿用该类型，避免平均值重分类造成历史漂移。
	if storedType := normalizeMoraleMonsterType(action); storedType != "" {
		if isMoraleMonsterRewardAboveTierLimit(0, action, averageMorale) {
			return
		}
		addMoraleMonsterBucket(buckets, storedType, averageMorale, count, morale)
		return
	}
	if isMoraleMonsterRewardAboveTierLimit(0, action, averageMorale) {
		return
	}
	classified, ok := ClassifyMoraleMonsterReward(0, action, averageMorale)
	if !ok {
		return
	}
	addMoraleMonsterBucket(buckets, classified, averageMorale, count, morale)
}

func addMoraleMonsterBucket(buckets map[string]*moraleMonsterBucket, monsterType string, singleMorale int, count int, morale int) {
	if count <= 0 {
		count = 1
	}
	monsterType = normalizeMoraleMonsterType(monsterType)
	if monsterType == "" {
		return
	}
	bucket, ok := buckets[monsterType]
	if !ok {
		return
	}
	bucket.Count += count
	bucket.Morale += morale
}

func finalizeMoraleMonsterTiers(buckets map[string]*moraleMonsterBucket) []MoraleMonsterTier {
	order := []string{
		MoraleMonsterElite,
		MoraleMonsterSmall,
	}
	tiers := make([]MoraleMonsterTier, 0, len(order))
	for _, key := range order {
		bucket := buckets[key]
		tiers = append(tiers, MoraleMonsterTier{
			Type:         bucket.Type,
			SingleMorale: bucket.SingleMorale,
			AmountLabel:  bucket.AmountLabel,
			Count:        bucket.Count,
			Morale:       bucket.Morale,
		})
	}
	sort.SliceStable(tiers, func(i, j int) bool {
		return moraleMonsterSort(tiers[i].Type) > moraleMonsterSort(tiers[j].Type)
	})
	return tiers
}

func moraleMonsterSort(monsterType string) int {
	switch monsterType {
	case MoraleMonsterElite, MoraleMonsterEliteHigh, MoraleMonsterEliteMiddle, MoraleMonsterEliteNormal:
		return 2
	case MoraleMonsterSmall:
		return 1
	default:
		return 0
	}
}

func moraleShare(value int, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round((float64(value)/float64(total))*10000) / 100
}
