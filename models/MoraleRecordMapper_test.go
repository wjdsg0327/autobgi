package models

import (
	"fmt"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestClassifyMoraleMonsterReward(t *testing.T) {
	tests := []struct {
		name     string
		actionID int
		action   string
		morale   int
		want     string
		wantOK   bool
	}{
		{name: "100 small", actionID: 37, action: "击杀怪物奖励", morale: 100, want: MoraleMonsterSmall, wantOK: true},
		{name: "200 elite", actionID: 37, action: "击杀怪物奖励", morale: 200, want: MoraleMonsterElite, wantOK: true},
		{name: "300 small", actionID: 37, action: "击杀怪物奖励", morale: 300, want: MoraleMonsterSmall, wantOK: true},
		{name: "400 elite", actionID: 37, action: "击杀怪物奖励", morale: 400, want: MoraleMonsterElite, wantOK: true},
		{name: "500 small", actionID: 37, action: "击杀怪物奖励", morale: 500, want: MoraleMonsterSmall, wantOK: true},
		{name: "600 elite", actionID: 37, action: "击杀怪物奖励", morale: 600, want: MoraleMonsterElite, wantOK: true},
		{name: "800 elite", actionID: 37, action: "击杀怪物奖励", morale: 800, want: MoraleMonsterElite, wantOK: true},
		{name: "1000 small", actionID: 37, action: "击杀怪物奖励", morale: 1000, want: MoraleMonsterSmall, wantOK: true},
		{name: "1200 elite", actionID: 37, action: "击杀怪物奖励", morale: 1200, want: MoraleMonsterElite, wantOK: true},
		{name: "3000 elite", actionID: 37, action: "击杀怪物奖励", morale: 3000, want: MoraleMonsterElite, wantOK: true},
		{name: "6000 small", actionID: 37, action: "击杀怪物奖励", morale: 6000, want: MoraleMonsterSmall, wantOK: true},
		{name: "small lower bound", actionID: 37, action: "击杀怪物奖励", morale: 30, want: MoraleMonsterSmall, wantOK: true},
		{name: "small common value", actionID: 37, action: "击杀怪物奖励", morale: 40, want: MoraleMonsterSmall, wantOK: true},
		{name: "small upper bound", actionID: 37, action: "击杀怪物奖励", morale: 50, want: MoraleMonsterSmall, wantOK: true},
		{name: "small non hundred amount", actionID: 37, action: "击杀怪物奖励", morale: 88, want: MoraleMonsterSmall, wantOK: true},
		{name: "bboss reward ignored by action id", actionID: 37, action: "击杀BBOSS奖励", morale: 600, wantOK: false},
		{name: "bboss reward ignored by action text", actionID: 0, action: "击杀BBOSS奖励", morale: 600, wantOK: false},
		{name: "non monster chest", actionID: 39, action: "宝箱奖励", morale: 600, wantOK: false},
		{name: "monster action text", actionID: 0, action: "讨伐敌人奖励", morale: 200, want: MoraleMonsterElite, wantOK: true},
		{name: "legacy high elite type", actionID: 0, action: MoraleMonsterEliteHigh, morale: 600, want: MoraleMonsterElite, wantOK: true},
		{name: "legacy middle elite type", actionID: 0, action: MoraleMonsterEliteMiddle, morale: 400, want: MoraleMonsterElite, wantOK: true},
		{name: "legacy normal elite type", actionID: 0, action: MoraleMonsterEliteNormal, morale: 200, want: MoraleMonsterElite, wantOK: true},
		{name: "archived elite label reclassified by amount", actionID: 0, action: MoraleMonsterElite, morale: 100, want: MoraleMonsterSmall, wantOK: true},
		{name: "archived small label reclassified by amount", actionID: 0, action: MoraleMonsterSmall, morale: 800, want: MoraleMonsterElite, wantOK: true},
		{name: "zero monster amount", actionID: 37, action: "击杀怪物奖励", morale: 0, wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ClassifyMoraleMonsterReward(tt.actionID, tt.action, tt.morale)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildMoraleDayRemarkClassifiesMonsterRewards(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	records := []MoraleRecord{
		{UID: "10001", Time: "2026-06-29 10:00:00", Num: 600, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail},
		{UID: "10001", Time: "2026-06-29 10:01:00", Num: 600, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail},
		{UID: "10001", Time: "2026-06-29 10:02:00", Num: 300, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail},
		{UID: "10001", Time: "2026-06-29 10:03:00", Num: 200, Action: "宝箱奖励", ActionID: 39, RecordType: MoraleRecordTypeDetail},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("create records: %v", err)
	}

	mark := buildMoraleDayRemark(db, "10001", "2026-06-29 00:00:00", "2026-06-30 00:00:00")
	remark, ok := parseMoraleRemark(mark)
	if !ok {
		t.Fatalf("parse mark failed: %s", mark)
	}

	foundElite := false
	foundSmall := false
	foundChest := false
	for _, detail := range remark.Details {
		switch detail.Action {
		case MoraleMonsterElite:
			foundElite = true
			if detail.SingleMorale != 600 || detail.Count != 2 || detail.Morale != 1200 {
				t.Fatalf("elite detail = %+v", detail)
			}
		case MoraleMonsterSmall:
			foundSmall = true
			if detail.SingleMorale != 300 || detail.Count != 1 || detail.Morale != 300 {
				t.Fatalf("small detail = %+v", detail)
			}
		case "宝箱奖励":
			foundChest = true
			if detail.SingleMorale != 200 || detail.Count != 1 || detail.Morale != 200 {
				t.Fatalf("chest detail = %+v", detail)
			}
		case MoraleMonsterEliteNormal, MoraleMonsterEliteMiddle, MoraleMonsterEliteHigh:
			t.Fatalf("chest reward was misclassified as monster detail: %+v", detail)
		}
	}
	if !foundElite {
		t.Fatalf("missing elite detail in %+v", remark.Details)
	}
	if !foundSmall {
		t.Fatalf("missing small detail in %+v", remark.Details)
	}
	if !foundChest {
		t.Fatalf("missing chest detail in %+v", remark.Details)
	}
}

func TestArchivedMoraleDetailsAreReclassifiedBySingleReward(t *testing.T) {
	records := []MoraleRecord{
		{
			UID:        "10001",
			Time:       "2026-06-28 00:00:00",
			Num:        1000,
			Action:     "日汇总",
			RecordType: MoraleRecordTypeDay,
			Period:     "2026-06-28",
			Mark: `{
				"details": [
					{"action":"精英怪","single_morale":100,"count":2,"morale":200},
					{"action":"小怪","single_morale":800,"count":1,"morale":800}
				]
			}`,
		},
	}

	monsterBook := BuildMoraleMonsterBook(records)
	if monsterBook.EliteCount != 1 || monsterBook.EliteMorale != 800 {
		t.Fatalf("monster elite = %d/%d, want 1/800", monsterBook.EliteCount, monsterBook.EliteMorale)
	}
	if monsterBook.SmallCount != 2 || monsterBook.SmallMorale != 200 {
		t.Fatalf("monster small = %d/%d, want 2/200", monsterBook.SmallCount, monsterBook.SmallMorale)
	}

	incomeBook := BuildMoraleIncomeBook(records, "month", "2026-06")
	if incomeBook.EliteCount != 1 || incomeBook.EliteMorale != 800 {
		t.Fatalf("income elite = %d/%d, want 1/800", incomeBook.EliteCount, incomeBook.EliteMorale)
	}
	if incomeBook.SmallCount != 2 || incomeBook.SmallMorale != 200 {
		t.Fatalf("income small = %d/%d, want 2/200", incomeBook.SmallCount, incomeBook.SmallMorale)
	}
}

func TestBuildMoraleMonthRemarkReclassifiesArchivedDayDetails(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	day := MoraleRecord{
		UID:         "10001",
		Time:        "2026-06-28 00:00:00",
		Num:         1000,
		Action:      "日汇总",
		RecordType:  MoraleRecordTypeDay,
		Period:      "2026-06-28",
		DetailCount: 3,
		Mark: `{
			"details": [
				{"action":"精英怪","single_morale":100,"count":2,"morale":200},
				{"action":"小怪","single_morale":800,"count":1,"morale":800}
			]
		}`,
	}
	if err := db.Create(&day).Error; err != nil {
		t.Fatalf("create day: %v", err)
	}

	mark := buildMoraleMonthRemark(db, "10001", "2026-06-01", "2026-07-01")
	remark, ok := parseMoraleRemark(mark)
	if !ok {
		t.Fatalf("parse month mark failed: %s", mark)
	}

	foundSmall100 := false
	foundElite800 := false
	for _, detail := range remark.Details {
		if detail.Action == MoraleMonsterSmall && detail.SingleMorale == 100 && detail.Count == 2 && detail.Morale == 200 {
			foundSmall100 = true
		}
		if detail.Action == MoraleMonsterElite && detail.SingleMorale == 800 && detail.Count == 1 && detail.Morale == 800 {
			foundElite800 = true
		}
	}
	if !foundSmall100 || !foundElite800 {
		t.Fatalf("month details were not reclassified: %+v", remark.Details)
	}
}

func TestLegacyActionOnlyArchiveKeepsStoredMonsterType(t *testing.T) {
	records := []MoraleRecord{
		{
			UID:        "10001",
			Time:       "2026-05-01 00:00:00",
			Num:        200,
			Action:     "月汇总",
			RecordType: MoraleRecordTypeMonth,
			Period:     "2026-05",
			Mark:       `{"actions":[{"action":"精英怪","count":2,"morale":200}]}`,
		},
	}

	book := BuildMoraleIncomeBook(records, "year", "2026")
	if book.EliteCount != 2 || book.EliteMorale != 200 || book.SmallCount != 0 {
		t.Fatalf("legacy aggregate = elite %d/%d small %d, want elite 2/200 small 0", book.EliteCount, book.EliteMorale, book.SmallCount)
	}
}

func TestBuildMoraleMonsterBookAggregatesDetailsAndRemarks(t *testing.T) {
	records := []MoraleRecord{
		{UID: "10001", Time: "2026-06-29 10:00:00", Num: 600, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail},
		{UID: "10001", Time: "2026-06-29 10:01:00", Num: 200, Action: "宝箱奖励", ActionID: 39, RecordType: MoraleRecordTypeDetail},
		{
			UID:        "10001",
			Time:       "2026-06-28 00:00:00",
			Num:        1280,
			Action:     "日汇总",
			RecordType: MoraleRecordTypeDay,
			Period:     "2026-06-28",
			Mark: `{
				"actions": [],
				"details": [
					{"action":"击杀怪物奖励","single_morale":200,"count":3,"morale":600},
					{"action":"击杀怪物奖励","single_morale":40,"count":2,"morale":80},
					{"action":"宝箱奖励","single_morale":600,"count":1,"morale":600}
				]
			}`,
		},
		{
			UID:        "10001",
			Time:       "2026-05-01 00:00:00",
			Num:        2600,
			Action:     "月汇总",
			RecordType: MoraleRecordTypeMonth,
			Period:     "2026-05",
			Mark: `{
				"actions": [
					{"action":"中级精英怪","count":4,"morale":1600},
					{"action":"任务奖励","count":1,"morale":1000}
				],
				"details": []
			}`,
		},
	}

	book := BuildMoraleMonsterBook(records)
	if book.TotalCount != 10 {
		t.Fatalf("total count = %d, want 10", book.TotalCount)
	}
	if book.TotalMorale != 2880 {
		t.Fatalf("total morale = %d, want 2880", book.TotalMorale)
	}
	if book.EliteCount != 8 || book.EliteMorale != 2800 {
		t.Fatalf("elite summary = %d/%d, want 8/2800", book.EliteCount, book.EliteMorale)
	}
	if book.SmallCount != 2 || book.SmallMorale != 80 {
		t.Fatalf("small summary = %d/%d, want 2/80", book.SmallCount, book.SmallMorale)
	}

	assertTier := func(monsterType string, count int, morale int, share float64) {
		t.Helper()
		for _, tier := range book.Tiers {
			if tier.Type == monsterType {
				if tier.Count != count || tier.Morale != morale || tier.Share != share {
					t.Fatalf("%s tier = %+v, want count=%d morale=%d share=%.2f", monsterType, tier, count, morale, share)
				}
				return
			}
		}
		t.Fatalf("missing tier %s in %+v", monsterType, book.Tiers)
	}

	assertTier(MoraleMonsterElite, 8, 2800, 97.22)
	assertTier(MoraleMonsterSmall, 2, 80, 2.78)
}

func TestBuildMoraleMonsterBookIgnoresNonMonsterRecords(t *testing.T) {
	book := BuildMoraleMonsterBook([]MoraleRecord{
		{UID: "10001", Time: "2026-06-29 10:01:00", Num: 600, Action: "宝箱奖励", ActionID: 39, RecordType: MoraleRecordTypeDetail},
		{UID: "10001", Time: "2026-06-29 10:02:00", Num: 1200, Action: "任务奖励", ActionID: 0, RecordType: MoraleRecordTypeDetail},
	})
	if book.TotalCount != 0 || book.TotalMorale != 0 {
		t.Fatalf("book = %+v, want empty monster totals", book)
	}
	for _, tier := range book.Tiers {
		if tier.Count != 0 || tier.Morale != 0 || tier.Share != 0 {
			t.Fatalf("tier = %+v, want zero values", tier)
		}
	}
}

func TestBuildMoraleIncomeBookTreatsBBossRewardAsOther(t *testing.T) {
	book := BuildMoraleIncomeBook([]MoraleRecord{
		{UID: "10001", Time: "2026-07-03 10:00:00", Num: 600, Action: "击杀BBOSS奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail},
	}, "day", "2026-07-03")

	if book.TotalCount != 1 || book.TotalMorale != 600 {
		t.Fatalf("total = %d/%d, want 1/600", book.TotalCount, book.TotalMorale)
	}
	if book.MonsterCount != 0 || book.MonsterMorale != 0 || book.EliteCount != 0 || book.SmallCount != 0 {
		t.Fatalf("monster totals = monster %d/%d elite %d small %d, want all zero", book.MonsterCount, book.MonsterMorale, book.EliteCount, book.SmallCount)
	}
	if book.OtherCount != 1 || book.OtherMorale != 600 {
		t.Fatalf("other = %d/%d, want 1/600", book.OtherCount, book.OtherMorale)
	}
}

func TestBuildMoraleIncomeBookAggregatesAllSources(t *testing.T) {
	book := BuildMoraleIncomeBook([]MoraleRecord{
		{UID: "10001", Time: "2026-07-03 10:00:00", Num: 600, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail},
		{UID: "10001", Time: "2026-07-03 10:01:00", Num: 200, Action: "宝箱奖励", ActionID: 39, RecordType: MoraleRecordTypeDetail},
		{
			UID:        "10001",
			Time:       "2026-07-02 00:00:00",
			Num:        1080,
			Action:     "日汇总",
			RecordType: MoraleRecordTypeDay,
			Period:     "2026-07-02",
			Mark: `{
				"details": [
					{"action":"击杀怪物奖励","single_morale":40,"count":2,"morale":80},
					{"action":"任务奖励","single_morale":1000,"count":1,"morale":1000}
				]
			}`,
		},
		{
			UID:        "10001",
			Time:       "2026-06-01 00:00:00",
			Num:        1400,
			Action:     "月汇总",
			RecordType: MoraleRecordTypeMonth,
			Period:     "2026-06",
			Mark: `{
				"actions": [
					{"action":"宝箱奖励","count":3,"morale":900},
					{"action":"探索派遣","count":1,"morale":500}
				]
			}`,
		},
	}, "month", "2026-07")

	if book.TotalCount != 9 || book.TotalMorale != 3280 {
		t.Fatalf("total = %d/%d, want 9/3280", book.TotalCount, book.TotalMorale)
	}
	if book.MonsterCount != 3 || book.MonsterMorale != 680 {
		t.Fatalf("monster = %d/%d, want 3/680", book.MonsterCount, book.MonsterMorale)
	}
	if book.EliteCount != 1 || book.SmallCount != 2 {
		t.Fatalf("monster split = elite %d small %d, want 1/2", book.EliteCount, book.SmallCount)
	}
	if book.ChestCount != 4 || book.ChestMorale != 1100 {
		t.Fatalf("chest = %d/%d, want 4/1100", book.ChestCount, book.ChestMorale)
	}
	if book.TaskCount != 1 || book.TaskMorale != 1000 {
		t.Fatalf("task = %d/%d, want 1/1000", book.TaskCount, book.TaskMorale)
	}
	assertCategory := func(key string, count int, morale int) {
		t.Helper()
		for _, category := range book.Categories {
			if category.Key == key {
				if category.Count != count || category.Morale != morale {
					t.Fatalf("%s category = %+v, want %d/%d", key, category, count, morale)
				}
				return
			}
		}
		t.Fatalf("missing category %s in %+v", key, book.Categories)
	}
	assertCategory(MoraleIncomeMonster, 3, 680)
	assertCategory(MoraleIncomeChest, 4, 1100)
	assertCategory(MoraleIncomeTask, 1, 1000)
	assertCategory(MoraleIncomeExploration, 1, 500)
}

func TestCompactMoraleRecordsArchivesYesterdayAndLastMonth(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	now := time.Now()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	currentMonth := now.Format("2006-01")
	lastMonth := previousMonth(currentMonth)
	lastMonthDay := lastMonth + "-01"

	records := []MoraleRecord{
		{UID: "10001", Time: today + " 10:00:00", Num: 600, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail, Period: today},
		{UID: "10001", Time: yesterday + " 10:00:00", Num: 200, Action: "宝箱奖励", ActionID: 39, RecordType: MoraleRecordTypeDetail, Period: yesterday},
		{UID: "10001", Time: lastMonthDay + " 00:00:00", Num: 1200, Action: "日汇总", RecordType: MoraleRecordTypeDay, Period: lastMonthDay, DetailCount: 2, Mark: `{"actions":[{"action":"任务奖励","count":2,"morale":1200}]}`},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("create records: %v", err)
	}

	if err := CompactMoraleRecords(); err != nil {
		t.Fatalf("compact: %v", err)
	}

	var todayDetails int64
	if err := db.Model(&MoraleRecord{}).Where("record_type = ? AND period = ?", MoraleRecordTypeDetail, today).Count(&todayDetails).Error; err != nil {
		t.Fatalf("count today details: %v", err)
	}
	if todayDetails != 1 {
		t.Fatalf("today details = %d, want 1", todayDetails)
	}

	var yesterdayDetails int64
	if err := db.Model(&MoraleRecord{}).Where(moraleDetailWhere+" AND period = ?", MoraleRecordTypeDetail, yesterday).Count(&yesterdayDetails).Error; err != nil {
		t.Fatalf("count yesterday details: %v", err)
	}
	if yesterdayDetails != 0 {
		t.Fatalf("yesterday details = %d, want 0", yesterdayDetails)
	}

	if yesterday[:7] == currentMonth {
		var yesterdayDays int64
		if err := db.Model(&MoraleRecord{}).Where("record_type = ? AND period = ?", MoraleRecordTypeDay, yesterday).Count(&yesterdayDays).Error; err != nil {
			t.Fatalf("count yesterday day summary: %v", err)
		}
		if yesterdayDays != 1 {
			t.Fatalf("yesterday day summaries = %d, want 1", yesterdayDays)
		}
	}

	var lastMonthRows []MoraleRecord
	if err := db.Where("record_type = ? AND period = ?", MoraleRecordTypeMonth, lastMonth).Find(&lastMonthRows).Error; err != nil {
		t.Fatalf("query last month summary: %v", err)
	}
	if len(lastMonthRows) != 1 {
		var rows []MoraleRecord
		_ = db.Order("record_type, period, time").Find(&rows).Error
		t.Fatalf("last month summaries = %d, want 1; rows = %+v", len(lastMonthRows), rows)
	}

	var lastMonthDays int64
	if err := db.Model(&MoraleRecord{}).Where("record_type = ? AND period LIKE ?", MoraleRecordTypeDay, lastMonth+"-%").Count(&lastMonthDays).Error; err != nil {
		t.Fatalf("count last month days: %v", err)
	}
	if lastMonthDays != 0 {
		t.Fatalf("last month day summaries = %d, want 0", lastMonthDays)
	}
}

func TestCompactMoraleRecordsMergesLateDetailsIntoExistingDaySummary(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	records := []MoraleRecord{
		{
			UID:         "10001",
			Time:        yesterday + " 00:00:00",
			Num:         320000,
			Action:      "日汇总",
			RecordType:  MoraleRecordTypeDay,
			Period:      yesterday,
			DetailCount: 1000,
			Mark:        `{"actions":[{"action":"击杀怪物奖励","count":1000,"morale":320000}]}`,
		},
		{UID: "10001", Time: yesterday + " 23:58:01", Num: 12000, Action: "任务奖励", RecordType: MoraleRecordTypeDetail, Period: yesterday},
		{UID: "10001", Time: yesterday + " 23:59:02", Num: 12054, Action: "任务奖励", RecordType: MoraleRecordTypeDetail, Period: yesterday},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("seed records: %v", err)
	}

	if err := compactOneMoraleDay(moralePeriodSum{UID: "10001", Period: yesterday, Total: 24054, DetailCount: 2}); err != nil {
		t.Fatalf("compact: %v", err)
	}

	var day MoraleRecord
	if err := db.Where("uid = ? AND record_type = ? AND period = ?", "10001", MoraleRecordTypeDay, yesterday).First(&day).Error; err != nil {
		t.Fatalf("find day summary: %v", err)
	}
	if day.Num != 344054 || day.DetailCount != 1002 {
		t.Fatalf("day summary = %d/%d, want 344054/1002", day.Num, day.DetailCount)
	}
	remark, ok := parseMoraleRemark(day.Mark)
	if !ok || remark.TotalMorale != 344054 || remark.TotalCount != 1002 {
		t.Fatalf("remark = %+v ok=%v, want totals 1002/344054", remark, ok)
	}
	if len(remark.Sources) != 2 {
		t.Fatalf("remark sources = %+v, want two new detail sources", remark.Sources)
	}
	var detailCount int64
	if err := db.Model(&MoraleRecord{}).Where("uid = ? AND "+moraleDetailWhere+" AND period = ?", "10001", MoraleRecordTypeDetail, yesterday).Count(&detailCount).Error; err != nil {
		t.Fatalf("count details: %v", err)
	}
	if detailCount != 0 {
		t.Fatalf("detail count = %d, want 0", detailCount)
	}
}

func TestInsertMoraleRecordsWithHistorySkipsArchivedDuplicateAndKeepsLateExtra(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	day := "2026-07-03"
	archived := MoraleRecord{
		UID:         "10001",
		Time:        day + " 00:00:00",
		Num:         40,
		Action:      "日汇总",
		RecordType:  MoraleRecordTypeDay,
		Period:      day,
		DetailCount: 1,
		Mark:        `{"details":[{"action":"小怪","single_morale":40,"count":1,"morale":40}],"actions":[{"action":"小怪","count":1,"morale":40}],"sources":[{"time":"2026-07-03 10:00:00","action_id":37,"action":"击杀怪物奖励","morale":40,"count":1}]}`,
	}
	if err := db.Create(&archived).Error; err != nil {
		t.Fatalf("seed archived day: %v", err)
	}

	records := []MoraleRecord{
		{UID: "10001", Time: day + " 10:00:00", Num: 40, Action: "击杀怪物奖励", ActionID: 37},
		{UID: "10001", Time: day + " 10:01:00", Num: 40, Action: "击杀怪物奖励", ActionID: 37},
	}
	result, err := InsertMoraleRecordsWithHistory(records, day+" 00:00:00", nil)
	if err != nil {
		t.Fatalf("insert with history: %v", err)
	}
	if result.Inserted != 1 || result.Skipped != 1 || result.InsertedMorale != 40 {
		t.Fatalf("insert result = %+v, want inserted=1 skipped=1 morale=40", result)
	}
}

func TestInsertMoraleRecordsWithCachedHistoryDedupesSameWatermarkIdentity(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	lastTime := "2026-07-03 10:00:00"
	seed := MoraleRecord{UID: "10001", Time: lastTime, Num: 40, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail, Period: "2026-07-03"}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("seed detail: %v", err)
	}
	history, err := NewMoraleInsertHistory("10001", lastTime)
	if err != nil {
		t.Fatalf("load history: %v", err)
	}

	result, err := InsertMoraleRecordsWithCachedHistory([]MoraleRecord{
		{UID: "10001", Time: lastTime, Num: 40, Action: "击杀怪物奖励", ActionID: 37},
	}, nil, history)
	if err != nil {
		t.Fatalf("insert with history: %v", err)
	}
	if result.Inserted != 0 || result.Skipped != 1 || result.InsertedMorale != 0 {
		t.Fatalf("insert result = %+v, want inserted=0 skipped=1 morale=0", result)
	}
}

func TestInsertMoraleRecordsWithCachedHistoryAllowsSameWatermarkDifferentIdentity(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	lastTime := "2026-07-03 10:00:00"
	seed := MoraleRecord{UID: "10001", Time: lastTime, Num: 40, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail, Period: "2026-07-03"}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("seed detail: %v", err)
	}
	history, err := NewMoraleInsertHistory("10001", lastTime)
	if err != nil {
		t.Fatalf("load history: %v", err)
	}

	result, err := InsertMoraleRecordsWithCachedHistory([]MoraleRecord{
		{UID: "10001", Time: lastTime, Num: 60, Action: "击杀怪物奖励", ActionID: 37},
		{UID: "10001", Time: lastTime, Num: 40, Action: "宝箱奖励", ActionID: 39},
	}, nil, history)
	if err != nil {
		t.Fatalf("insert with history: %v", err)
	}
	if result.Inserted != 2 || result.Skipped != 0 || result.InsertedMorale != 100 {
		t.Fatalf("insert result = %+v, want inserted=2 skipped=0 morale=100", result)
	}
}

func TestInsertMoraleRecordsWithCachedHistoryCountsSameWatermarkDuplicates(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	lastTime := "2026-07-03 10:00:00"
	seed := MoraleRecord{UID: "10001", Time: lastTime, Num: 40, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail, Period: "2026-07-03"}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("seed detail: %v", err)
	}
	history, err := NewMoraleInsertHistory("10001", lastTime)
	if err != nil {
		t.Fatalf("load history: %v", err)
	}

	records := []MoraleRecord{
		{UID: "10001", Time: lastTime, Num: 40, Action: "击杀怪物奖励", ActionID: 37},
		{UID: "10001", Time: lastTime, Num: 40, Action: "击杀怪物奖励", ActionID: 37},
	}
	result, err := InsertMoraleRecordsWithCachedHistory(records, nil, history)
	if err != nil {
		t.Fatalf("insert with history: %v", err)
	}
	if result.Inserted != 1 || result.Skipped != 1 || result.InsertedMorale != 40 {
		t.Fatalf("insert result = %+v, want inserted=1 skipped=1 morale=40", result)
	}
}

func TestInsertMoraleRecordsWithHistoryDoesNotUseLegacyActionOnlySummaryForPartialWindow(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	day := "2026-07-03"
	archived := MoraleRecord{
		UID:         "10001",
		Time:        day + " 00:00:00",
		Num:         40,
		Action:      "日汇总",
		RecordType:  MoraleRecordTypeDay,
		Period:      day,
		DetailCount: 1,
		Mark:        `{"actions":[{"action":"小怪","count":1,"morale":40}]}`,
	}
	if err := db.Create(&archived).Error; err != nil {
		t.Fatalf("seed archived day: %v", err)
	}

	records := []MoraleRecord{
		{UID: "10001", Time: day + " 10:00:00", Num: 40, Action: "击杀怪物奖励", ActionID: 37},
		{UID: "10001", Time: day + " 10:01:00", Num: 40, Action: "击杀怪物奖励", ActionID: 37},
	}
	result, err := InsertMoraleRecordsWithHistory(records, day+" 09:00:00", nil)
	if err != nil {
		t.Fatalf("insert with history: %v", err)
	}
	if result.Inserted != 2 || result.Skipped != 0 || result.InsertedMorale != 80 {
		t.Fatalf("insert result = %+v, want inserted=2 skipped=0 morale=80", result)
	}
}

func TestBuildMoraleIncomeBookAddsUnclassifiedDelta(t *testing.T) {
	book := BuildMoraleIncomeBook([]MoraleRecord{
		{
			UID:         "10001",
			Time:        "2026-07-03 00:00:00",
			Num:         1000,
			Action:      "日汇总",
			RecordType:  MoraleRecordTypeDay,
			Period:      "2026-07-03",
			DetailCount: 1,
			Mark:        `{"details":[{"action":"任务奖励","single_morale":600,"count":1,"morale":600}]}`,
		},
	}, "day", "2026-07-03")
	if book.RawTotalMorale != 1000 || book.ClassifiedTotalMorale != 600 || book.UnclassifiedDelta != 400 || book.TotalMorale != 1000 {
		t.Fatalf("book totals = raw %d classified %d delta %d total %d, want 1000/600/400/1000", book.RawTotalMorale, book.ClassifiedTotalMorale, book.UnclassifiedDelta, book.TotalMorale)
	}
	if book.OtherMorale != 400 {
		t.Fatalf("other morale = %d, want 400", book.OtherMorale)
	}
}

func TestQueryMoraleDayTotalPrefersDaySummary(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	day := "2026-07-03"
	records := []MoraleRecord{
		{UID: "10001", Time: day + " 00:00:00", Num: 320000, Action: "日汇总", RecordType: MoraleRecordTypeDay, Period: day, DetailCount: 1000},
		{UID: "10001", Time: day + " 10:00:00", Num: 600, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail, Period: day},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("seed records: %v", err)
	}
	total, err := QueryMoraleDayTotal("10001", day)
	if err != nil {
		t.Fatalf("query total: %v", err)
	}
	if total != 320000 {
		t.Fatalf("day total = %d, want day summary 320000", total)
	}
}

func TestCompactMoraleDayForRankMergesLateDetailBeforeQuery(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	records := []MoraleRecord{
		{UID: "10001", Time: yesterday + " 00:00:00", Num: 320000, Action: "日汇总", RecordType: MoraleRecordTypeDay, Period: yesterday, DetailCount: 1000, Mark: `{"actions":[{"action":"任务奖励","count":1000,"morale":320000}]}`},
		{UID: "10001", Time: yesterday + " 23:59:02", Num: 24054, Action: "任务奖励", RecordType: MoraleRecordTypeDetail, Period: yesterday},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("seed records: %v", err)
	}

	if err := CompactMoraleDayForRank("10001", yesterday); err != nil {
		t.Fatalf("compact rank day: %v", err)
	}
	total, err := QueryMoraleDayTotal("10001", yesterday)
	if err != nil {
		t.Fatalf("query total: %v", err)
	}
	if total != 344054 {
		t.Fatalf("day total = %d, want 344054", total)
	}
}

func TestCompactMoraleRecordsMergesLateDaysIntoExistingMonthSummary(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	currentMonth := time.Now().Format("2006-01")
	lastMonth := previousMonth(currentMonth)
	lateDay := lastMonth + "-15"
	records := []MoraleRecord{
		{
			UID:         "10001",
			Time:        lastMonth + "-01 00:00:00",
			Num:         800000,
			Action:      "月汇总",
			RecordType:  MoraleRecordTypeMonth,
			Period:      lastMonth,
			DetailCount: 3000,
			Mark:        `{"actions":[{"action":"任务奖励","count":3000,"morale":800000}]}`,
		},
		{
			UID:         "10001",
			Time:        lateDay + " 00:00:00",
			Num:         24054,
			Action:      "日汇总",
			RecordType:  MoraleRecordTypeDay,
			Period:      lateDay,
			DetailCount: 414,
			Mark:        `{"actions":[{"action":"小怪","count":414,"morale":24054}]}`,
		},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("seed records: %v", err)
	}

	if err := CompactMoraleRecords(); err != nil {
		t.Fatalf("compact: %v", err)
	}

	var month MoraleRecord
	if err := db.Where("uid = ? AND record_type = ? AND period = ?", "10001", MoraleRecordTypeMonth, lastMonth).First(&month).Error; err != nil {
		t.Fatalf("find month summary: %v", err)
	}
	if month.Num != 824054 || month.DetailCount != 3414 {
		t.Fatalf("month summary = %d/%d, want 824054/3414", month.Num, month.DetailCount)
	}
	remark, ok := parseMoraleRemark(month.Mark)
	if !ok || len(remark.Days) != 1 || remark.Days[0].Period != lateDay {
		t.Fatalf("month mark days = %+v ok=%v, want one day %s", remark.Days, ok, lateDay)
	}
	var dayCount int64
	if err := db.Model(&MoraleRecord{}).Where("uid = ? AND record_type = ? AND period LIKE ?", "10001", MoraleRecordTypeDay, lastMonth+"-%").Count(&dayCount).Error; err != nil {
		t.Fatalf("count days: %v", err)
	}
	if dayCount != 0 {
		t.Fatalf("day count = %d, want 0", dayCount)
	}
}

func TestInsertMoraleRecordsWithHistoryUsesMonthDayBreakdown(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	currentMonth := time.Now().Format("2006-01")
	lastMonth := previousMonth(currentMonth)
	day := lastMonth + "-20"
	seed := MoraleRecord{
		UID:         "10001",
		Time:        day + " 00:00:00",
		Num:         40,
		Action:      "日汇总",
		RecordType:  MoraleRecordTypeDay,
		Period:      day,
		DetailCount: 1,
		Mark:        fmt.Sprintf(`{"details":[{"action":"小怪","single_morale":40,"count":1,"morale":40}],"actions":[{"action":"小怪","count":1,"morale":40}],"sources":[{"time":"%s 10:00:00","action_id":37,"action":"击杀怪物奖励","morale":40,"count":1}]}`, day),
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("seed day: %v", err)
	}
	if err := CompactMoraleRecords(); err != nil {
		t.Fatalf("compact month: %v", err)
	}

	records := []MoraleRecord{
		{UID: "10001", Time: day + " 10:00:00", Num: 40, Action: "击杀怪物奖励", ActionID: 37},
		{UID: "10001", Time: day + " 10:01:00", Num: 40, Action: "击杀怪物奖励", ActionID: 37},
	}
	result, err := InsertMoraleRecordsWithHistory(records, day+" 00:00:00", nil)
	if err != nil {
		t.Fatalf("insert with history: %v", err)
	}
	if result.Inserted != 1 || result.Skipped != 1 || result.InsertedMorale != 40 {
		t.Fatalf("insert result = %+v, want inserted=1 skipped=1 morale=40", result)
	}
}

func TestCompactMoraleRecordsArchivesZeroDetailCountDay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	lastMonth := previousMonth(time.Now().Format("2006-01"))
	day := lastMonth + "-12"
	record := MoraleRecord{
		UID:        "10001",
		Time:       day + " 00:00:00",
		Num:        500,
		Action:     "日汇总",
		RecordType: MoraleRecordTypeDay,
		Period:     day,
		Mark:       `{"actions":[{"action":"任务奖励","count":1,"morale":500}]}`,
	}
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("seed day: %v", err)
	}
	if err := CompactMoraleRecords(); err != nil {
		t.Fatalf("compact: %v", err)
	}

	var month MoraleRecord
	if err := db.Where("uid = ? AND record_type = ? AND period = ?", "10001", MoraleRecordTypeMonth, lastMonth).First(&month).Error; err != nil {
		t.Fatalf("find month summary: %v", err)
	}
	if month.Num != 500 || month.DetailCount != 1 {
		t.Fatalf("month summary = %d/%d, want 500/1", month.Num, month.DetailCount)
	}
}

func TestCompactMoraleRecordsMergesLateDaysBeforeLastMonth(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	oldMonth := previousMonth(previousMonth(time.Now().Format("2006-01")))
	lateDay := oldMonth + "-20"
	records := []MoraleRecord{
		{
			UID:         "10001",
			Time:        oldMonth + "-01 00:00:00",
			Num:         700000,
			Action:      "月汇总",
			RecordType:  MoraleRecordTypeMonth,
			Period:      oldMonth,
			DetailCount: 2600,
			Mark:        `{"actions":[{"action":"任务奖励","count":2600,"morale":700000}]}`,
		},
		{
			UID:         "10001",
			Time:        lateDay + " 00:00:00",
			Num:         24054,
			Action:      "日汇总",
			RecordType:  MoraleRecordTypeDay,
			Period:      lateDay,
			DetailCount: 414,
			Mark:        `{"actions":[{"action":"小怪","count":414,"morale":24054}]}`,
		},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("seed records: %v", err)
	}

	if err := CompactMoraleRecords(); err != nil {
		t.Fatalf("compact: %v", err)
	}

	var month MoraleRecord
	if err := db.Where("uid = ? AND record_type = ? AND period = ?", "10001", MoraleRecordTypeMonth, oldMonth).First(&month).Error; err != nil {
		t.Fatalf("find old month summary: %v", err)
	}
	if month.Num != 724054 || month.DetailCount != 3014 {
		t.Fatalf("old month summary = %d/%d, want 724054/3014", month.Num, month.DetailCount)
	}
	var dayCount int64
	if err := db.Model(&MoraleRecord{}).Where("uid = ? AND record_type = ? AND period LIKE ?", "10001", MoraleRecordTypeDay, oldMonth+"-%").Count(&dayCount).Error; err != nil {
		t.Fatalf("count old month days: %v", err)
	}
	if dayCount != 0 {
		t.Fatalf("old month day count = %d, want 0", dayCount)
	}
}

func TestCompactMoraleRecordsIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&MoraleRecord{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	oldDB := DB
	DB = db
	defer func() { DB = oldDB }()

	today := time.Now().Format("2006-01-02")
	lastMonth := previousMonth(time.Now().Format("2006-01"))
	lastMonthDay := lastMonth + "-10"
	records := []MoraleRecord{
		{UID: "10001", Time: today + " 10:00:00", Num: 600, Action: "击杀怪物奖励", ActionID: 37, RecordType: MoraleRecordTypeDetail, Period: today},
		{UID: "10001", Time: lastMonthDay + " 00:00:00", Num: 1200, Action: "日汇总", RecordType: MoraleRecordTypeDay, Period: lastMonthDay, DetailCount: 2, Mark: `{"actions":[{"action":"任务奖励","count":2,"morale":1200}]}`},
	}
	if err := db.Create(&records).Error; err != nil {
		t.Fatalf("seed records: %v", err)
	}

	if err := CompactMoraleRecords(); err != nil {
		t.Fatalf("first compact: %v", err)
	}
	firstCount, firstTotal := moraleRecordCountAndTotal(t, db)

	if err := CompactMoraleRecords(); err != nil {
		t.Fatalf("second compact: %v", err)
	}
	secondCount, secondTotal := moraleRecordCountAndTotal(t, db)

	if secondCount != firstCount || secondTotal != firstTotal {
		t.Fatalf("totals after second compact = %d/%d, want %d/%d", secondCount, secondTotal, firstCount, firstTotal)
	}
	var month MoraleRecord
	if err := db.Where("uid = ? AND record_type = ? AND period = ?", "10001", MoraleRecordTypeMonth, lastMonth).First(&month).Error; err != nil {
		t.Fatalf("find month summary: %v", err)
	}
	if month.Num != 1200 || month.DetailCount != 2 {
		t.Fatalf("month summary = %d/%d, want 1200/2", month.Num, month.DetailCount)
	}
	var todayDetails int64
	if err := db.Model(&MoraleRecord{}).Where("uid = ? AND "+moraleDetailWhere+" AND period = ?", "10001", MoraleRecordTypeDetail, today).Count(&todayDetails).Error; err != nil {
		t.Fatalf("count today details: %v", err)
	}
	if todayDetails != 1 {
		t.Fatalf("today details = %d, want 1", todayDetails)
	}
}

func moraleRecordCountAndTotal(t *testing.T, db *gorm.DB) (int64, int64) {
	t.Helper()
	var count int64
	var total int64
	if err := db.Model(&MoraleRecord{}).Count(&count).Error; err != nil {
		t.Fatalf("count morale records: %v", err)
	}
	if err := db.Model(&MoraleRecord{}).Select("COALESCE(SUM(num), 0)").Row().Scan(&total); err != nil {
		t.Fatalf("sum morale records: %v", err)
	}
	return count, total
}
