package models

import (
	"auto-bgi/autoLog"
	"auto-bgi/genshin/mysaccount"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	MoraleIncomeMonster     = "monster"
	MoraleIncomeChest       = "chest"
	MoraleIncomeTask        = "task"
	MoraleIncomeExploration = "exploration"
	MoraleIncomeOther       = "other"
)

const moraleMonsterTierUpperLimit = 3000 // 怪物档位只统计单次摩拉不超过三千的记录。

type MoraleIncomeBook struct {
	Scope                 string                 `json:"scope"`
	TargetDate            string                 `json:"target_date"`
	TotalCount            int                    `json:"total_count"`
	TotalMorale           int                    `json:"total_morale"`
	RawTotalMorale        int                    `json:"raw_total_morale"`
	ClassifiedTotalMorale int                    `json:"classified_total_morale"`
	UnclassifiedDelta     int                    `json:"unclassified_delta"`
	MonsterCount          int                    `json:"monster_count"`
	MonsterMorale         int                    `json:"monster_morale"`
	EliteCount            int                    `json:"elite_count"`
	EliteMorale           int                    `json:"elite_morale"`
	SmallCount            int                    `json:"small_count"`
	SmallMorale           int                    `json:"small_morale"`
	ChestCount            int                    `json:"chest_count"`
	ChestMorale           int                    `json:"chest_morale"`
	TaskCount             int                    `json:"task_count"`
	TaskMorale            int                    `json:"task_morale"`
	OtherCount            int                    `json:"other_count"`
	OtherMorale           int                    `json:"other_morale"`
	Categories            []MoraleIncomeCategory `json:"categories"`
	Actions               []MoraleIncomeAction   `json:"actions"`
	Groups                []MoraleMonsterGroup   `json:"groups"`
	Tiers                 []MoraleMonsterTier    `json:"tiers"`
	UpdatedAt             string                 `json:"updated_at"`
}

type MoraleIncomeCategory struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Count  int     `json:"count"`
	Morale int     `json:"morale"`
	Share  float64 `json:"share"`
}

type MoraleIncomeAction struct {
	Action string  `json:"action"`
	Count  int     `json:"count"`
	Morale int     `json:"morale"`
	Share  float64 `json:"share"`
}

type moraleIncomeBucket struct {
	Key    string
	Label  string
	Count  int
	Morale int
	Sort   int
}

type moraleIncomeActionBucket struct {
	Action string
	Count  int
	Morale int
}

type moraleIncomeSource struct {
	Key   string
	Label string
	Sort  int
}

type moraleIncomeAccumulator struct {
	categories map[string]*moraleIncomeBucket
	actions    map[string]*moraleIncomeActionBucket
	tiers      map[string]*moraleMonsterBucket
}

func BuildMoraleIncomeBook(records []MoraleRecord, scope string, targetDate string) MoraleIncomeBook {
	book := MoraleIncomeBook{
		Scope:      scope,
		TargetDate: targetDate,
		UpdatedAt:  time.Now().Format(time.RFC3339),
	}
	acc := newMoraleIncomeAccumulator()
	archiveSources := collectMoraleArchiveSourceCounts(records)

	for _, record := range records {
		// 压缩并发读到 summary 与原 detail 时，优先消费 summary source，避免总账重复。
		if consumeMoraleArchiveSource(archiveSources, record) {
			continue
		}
		book.RawTotalMorale += record.Num
		if mark, ok := parseMoraleRemark(record.Mark); ok {
			segments := moraleRemarkSegments(mark)
			if len(segments) > 0 {
				for _, segment := range segments {
					for _, detail := range segment.Details {
						acc.addDetail(detail.Action, 0, detail.SingleMorale, detail.Count, detail.Morale)
					}
					// 混合归档先扣掉 details 已覆盖的动作，避免新旧字段重复计数。
					for _, action := range remainingMoraleRemarkActions(segment.Actions, segment.Details) {
						acc.addAction(action.Action, action.Count, action.Morale)
					}
					if len(segment.Details) == 0 && len(segment.Actions) == 0 {
						// 只有 sources 的旧归档按来源逐笔恢复，避免整条记录落入其他收益。
						for _, source := range segment.Sources {
							count := source.Count
							if count <= 0 {
								count = 1
							}
							acc.addDetail(source.Action, source.ActionID, source.Morale, count, source.Morale*count)
						}
					}
				}
				continue
			}
		}
		count := record.DetailCount
		if count <= 0 {
			count = 1
		}
		acc.addDetail(record.Action, record.ActionID, record.Num, count, record.Num)
	}

	book.Categories = acc.finalizeCategories()
	book.Actions = acc.finalizeActions()
	book.Tiers = finalizeMoraleMonsterTiers(acc.tiers)
	book.ClassifiedTotalMorale = moraleIncomeCategoriesTotal(book.Categories)
	book.UnclassifiedDelta = book.RawTotalMorale - book.ClassifiedTotalMorale
	if book.UnclassifiedDelta != 0 {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Warnf("摩拉收益来源汇总与原始总额不一致: raw=%d classified=%d delta=%d scope=%s date=%s",
				book.RawTotalMorale,
				book.ClassifiedTotalMorale,
				book.UnclassifiedDelta,
				scope,
				targetDate,
			)
		}
		// 旧归档的 mark 可能缺项或损坏；差额保留在其他收益里，避免页面总账和主总额悄悄不一致。
		book.Categories = appendMoraleIncomeDelta(book.Categories, book.UnclassifiedDelta)
	}

	for _, category := range book.Categories {
		book.TotalCount += category.Count
		book.TotalMorale += category.Morale
		switch category.Key {
		case MoraleIncomeMonster:
			book.MonsterCount = category.Count
			book.MonsterMorale = category.Morale
		case MoraleIncomeChest:
			book.ChestCount = category.Count
			book.ChestMorale = category.Morale
		case MoraleIncomeTask:
			book.TaskCount = category.Count
			book.TaskMorale = category.Morale
		case MoraleIncomeOther:
			book.OtherCount += category.Count
			book.OtherMorale += category.Morale
		default:
			book.OtherCount += category.Count
			book.OtherMorale += category.Morale
		}
	}

	for i := range book.Categories {
		book.Categories[i].Share = moraleShare(book.Categories[i].Morale, book.TotalMorale)
	}
	for i := range book.Actions {
		book.Actions[i].Share = moraleShare(book.Actions[i].Morale, book.TotalMorale)
	}

	for _, tier := range book.Tiers {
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

func moraleIncomeCategoriesTotal(categories []MoraleIncomeCategory) int {
	total := 0
	for _, category := range categories {
		total += category.Morale
	}
	return total
}

func appendMoraleIncomeDelta(categories []MoraleIncomeCategory, delta int) []MoraleIncomeCategory {
	for i := range categories {
		if categories[i].Key == MoraleIncomeOther {
			categories[i].Morale += delta
			return categories
		}
	}
	return append(categories, MoraleIncomeCategory{Key: MoraleIncomeOther, Label: "其他收益", Count: 0, Morale: delta})
}

func newMoraleIncomeAccumulator() *moraleIncomeAccumulator {
	return &moraleIncomeAccumulator{
		categories: map[string]*moraleIncomeBucket{},
		actions:    map[string]*moraleIncomeActionBucket{},
		tiers:      newMoraleMonsterBuckets(),
	}
}

func (a *moraleIncomeAccumulator) addDetail(action string, actionID int, singleMorale int, count int, morale int) {
	if count <= 0 {
		return
	}
	if isMoraleMonsterRewardAboveTierLimit(actionID, action, singleMorale) { // 超限怪物奖励只进入击杀总怪统计。
		a.addCategory(moraleIncomeSource{Key: MoraleIncomeMonster, Label: "击杀怪物", Sort: 100}, count, morale) // 保留超限记录的怪物来源数量与收益。
		a.addRawAction(normalizeMoraleAction(action), count, morale)                                         // 保留超限记录原有的收益动作名称。
		return                                                                                               // 阻止超限记录继续进入精英怪或小怪档位。
	}
	if classified, ok := ClassifyMoraleMonsterReward(actionID, action, singleMorale); ok {
		addMoraleMonsterBucket(a.tiers, classified, singleMorale, count, morale)
		a.addCategory(moraleIncomeSource{Key: MoraleIncomeMonster, Label: "击杀怪物", Sort: 100}, count, morale)
		a.addRawAction(classified, count, morale)
		return
	}
	source := classifyMoraleIncomeSource(actionID, action)
	a.addCategory(source, count, morale)
	a.addRawAction(normalizeMoraleAction(action), count, morale)
}

func (a *moraleIncomeAccumulator) addAction(action string, count int, morale int) {
	if count <= 0 {
		return
	}
	// 极旧归档可能只保留精英怪/小怪聚合结果，没有单只摩拉明细。
	// 这类记录无法按新白名单精确拆分，继续沿用归档时保存的分类。
	if classified := normalizeMoraleMonsterType(action); classified != "" {
		averageMorale := int(math.Round(float64(morale) / float64(count))) // 使用现有平均值口径判断旧聚合记录是否超限。
		if isMoraleMonsterRewardAboveTierLimit(0, action, averageMorale) { // 平均单次摩拉超限时不再沿用小怪档位。
			a.addCategory(moraleIncomeSource{Key: MoraleIncomeMonster, Label: "击杀怪物", Sort: 100}, count, morale) // 旧聚合记录仍保留在击杀总怪统计中。
			a.addRawAction(normalizeMoraleAction(action), count, morale)                                         // 旧聚合记录继续保留原有动作名称。
			return                                                                                               // 阻止超限旧聚合记录写入精英怪或小怪档位。
		}
		addMoraleMonsterBucket(a.tiers, classified, 0, count, morale)
		a.addCategory(moraleIncomeSource{Key: MoraleIncomeMonster, Label: "击杀怪物", Sort: 100}, count, morale)
		a.addRawAction(classified, count, morale)
		return
	}
	averageMorale := 0
	if count > 0 {
		averageMorale = int(math.Round(float64(morale) / float64(count)))
	}
	a.addDetail(action, 0, averageMorale, count, morale)
}

func isMoraleMonsterRewardAboveTierLimit(actionID int, action string, singleMorale int) bool { // 判断怪物奖励是否超过档位统计上限。
	if singleMorale <= moraleMonsterTierUpperLimit { // 三千及以下继续沿用原有精英怪和小怪分类。
		return false // 未超限时无需走无档位怪物分支。
	} // 结束档位上限判断。
	if isExcludedMoraleMonsterRewardAction(action) { // 被明确排除的怪物动作继续保持原有来源分类。
		return false // 排除动作不作为击杀总怪保留。
	} // 结束排除动作判断。
	return isMoraleMonsterType(action) || isMoraleMonsterRewardAction(actionID, action) // 仅已识别的怪物来源可以成为无档位怪物记录。
} // 结束超限怪物奖励判断。

func (a *moraleIncomeAccumulator) addCategory(source moraleIncomeSource, count int, morale int) {
	if source.Key == "" {
		source = moraleIncomeSource{Key: MoraleIncomeOther, Label: "其他收益", Sort: 10}
	}
	current := a.categories[source.Key]
	if current == nil {
		current = &moraleIncomeBucket{Key: source.Key, Label: source.Label, Sort: source.Sort}
		a.categories[source.Key] = current
	}
	current.Count += count
	current.Morale += morale
}

func (a *moraleIncomeAccumulator) addRawAction(action string, count int, morale int) {
	action = normalizeMoraleAction(action)
	if count <= 0 {
		return
	}
	current := a.actions[action]
	if current == nil {
		current = &moraleIncomeActionBucket{Action: action}
		a.actions[action] = current
	}
	current.Count += count
	current.Morale += morale
}

func (a *moraleIncomeAccumulator) finalizeCategories() []MoraleIncomeCategory {
	rows := make([]*moraleIncomeBucket, 0, len(a.categories))
	for _, row := range a.categories {
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Sort == rows[j].Sort {
			if rows[i].Morale == rows[j].Morale {
				return rows[i].Label < rows[j].Label
			}
			return rows[i].Morale > rows[j].Morale
		}
		return rows[i].Sort > rows[j].Sort
	})
	result := make([]MoraleIncomeCategory, 0, len(rows))
	for _, row := range rows {
		result = append(result, MoraleIncomeCategory{
			Key:    row.Key,
			Label:  row.Label,
			Count:  row.Count,
			Morale: row.Morale,
		})
	}
	return result
}

func (a *moraleIncomeAccumulator) finalizeActions() []MoraleIncomeAction {
	rows := make([]*moraleIncomeActionBucket, 0, len(a.actions))
	for _, row := range a.actions {
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Morale == rows[j].Morale {
			return rows[i].Action < rows[j].Action
		}
		return rows[i].Morale > rows[j].Morale
	})
	result := make([]MoraleIncomeAction, 0, len(rows))
	for _, row := range rows {
		result = append(result, MoraleIncomeAction{
			Action: row.Action,
			Count:  row.Count,
			Morale: row.Morale,
		})
	}
	return result
}

func classifyMoraleIncomeSource(actionID int, action string) moraleIncomeSource {
	// 收益统计统一识别国际服与国服来源，原始动作名仍可在明细中查看。
	text := mysaccount.DiaryCategoryText(action)
	if actionID == 39 || strings.Contains(text, "宝箱") {
		return moraleIncomeSource{Key: MoraleIncomeChest, Label: "宝箱", Sort: 90}
	}
	if strings.Contains(text, "任务") ||
		strings.Contains(text, "委托") ||
		strings.Contains(text, "邀约") ||
		strings.Contains(text, "魔神") ||
		strings.Contains(text, "传说") {
		return moraleIncomeSource{Key: MoraleIncomeTask, Label: "任务", Sort: 80}
	}
	if strings.Contains(text, "探索") ||
		strings.Contains(text, "派遣") ||
		strings.Contains(text, "冒险") ||
		strings.Contains(text, "声望") {
		return moraleIncomeSource{Key: MoraleIncomeExploration, Label: "探索", Sort: 70}
	}
	return moraleIncomeSource{Key: MoraleIncomeOther, Label: "其他收益", Sort: 10}
}
