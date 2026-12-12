package models

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
)

const (
	MoraleRecordTypeDetail = "detail"
	MoraleRecordTypeDay    = "day"
	MoraleRecordTypeMonth  = "month"
)

const (
	MoraleMonsterSmall       = "小怪"
	MoraleMonsterElite       = "精英怪"
	MoraleMonsterEliteNormal = "普通精英怪"
	MoraleMonsterEliteMiddle = "中级精英怪"
	MoraleMonsterEliteHigh   = "高级精英怪"
)

var moraleCompactLock sync.Mutex

// moraleCompactRunning 让读侧感知压缩窗口，避免并发查询漏掉尚未归档明细。
var moraleCompactRunning atomic.Bool

var moraleMonsterEliteRewards = map[int]struct{}{
	200:  {},
	400:  {},
	600:  {},
	800:  {},
	1200: {},
	3000: {},
}

const moraleDetailWhere = "(record_type = ? OR record_type = '' OR record_type IS NULL)"
const moraleSyncWatermarkPrefix = "MoraleSyncWatermark:"

// 新增摩拉记录
func AddMoraleRecord(time string, num int, action string) {
	var moraleRecord MoraleRecord
	moraleRecord.Time = time
	moraleRecord.Num = num
	moraleRecord.Action = action
	moraleRecord.RecordType = MoraleRecordTypeDetail
	if len(time) >= 10 {
		moraleRecord.Period = time[:10]
	}
	//根据时间判断有没有新增过
	if err := DB.Where("time = ?", time).First(&moraleRecord).Error; err != nil {
		DB.Create(&moraleRecord)
	}
}

// 批量新增摩拉记录（不进行任何去重检查）
func BatchAddMoraleRecords(records []MoraleRecord) error {
	autoLog.Sugar.Infof("共%d条新记录", len(records))
	if len(records) == 0 {
		return nil
	}
	for i := range records {
		if records[i].RecordType == "" {
			records[i].RecordType = MoraleRecordTypeDetail
		}
		if records[i].Period == "" && len(records[i].Time) >= 10 {
			records[i].Period = records[i].Time[:10]
		}
	}
	return DB.Create(&records).Error
}

func BatchAddMoraleRecordsUnique(records []MoraleRecord) (int, int, error) {
	autoLog.Sugar.Infof("准备写入%d条摩拉记录", len(records))
	if len(records) == 0 {
		return 0, 0, nil
	}

	seen := make(map[string]struct{}, len(records))
	uniqueRecords := make([]MoraleRecord, 0, len(records))
	for i := range records {
		if records[i].RecordType == "" {
			records[i].RecordType = MoraleRecordTypeDetail
		}
		if records[i].Period == "" && len(records[i].Time) >= 10 {
			records[i].Period = records[i].Time[:10]
		}
		key := moraleIdentityKey(records[i])
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		uniqueRecords = append(uniqueRecords, records[i])
	}

	inserted := 0
	skipped := len(records) - len(uniqueRecords)
	err := DB.Transaction(func(tx *gorm.DB) error {
		for _, record := range uniqueRecords {
			var count int64
			if err := tx.Model(&MoraleRecord{}).
				Where("uid = ? AND time = ?", record.UID, record.Time).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				var existing []MoraleRecord
				if err := tx.Where("uid = ? AND time = ? AND "+moraleDetailWhere, record.UID, record.Time, MoraleRecordTypeDetail).Find(&existing).Error; err != nil {
					return err
				}
				matched := false
				for _, item := range existing {
					if moraleIdentityKey(item) == moraleIdentityKey(record) {
						matched = true
						break
					}
				}
				if matched {
					skipped++
					continue
				}
			}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
			inserted++
		}
		return nil
	})
	return inserted, skipped, err
}

type MoraleInsertResult struct {
	Inserted       int
	Skipped        int
	InsertedMorale int
}

type MoraleInsertHistory struct {
	detailCounts  map[string]int
	archiveCounts moraleArchivedCounts
}

func InsertMoraleRecordsAfterCursor(records []MoraleRecord, cursorTime string, cursorSeen map[string]int) (MoraleInsertResult, error) {
	return InsertMoraleRecordsWithHistory(records, cursorTime, cursorSeen)
}

func InsertMoraleRecordsWithHistory(records []MoraleRecord, floorTime string, seen map[string]int) (MoraleInsertResult, error) {
	history, err := newMoraleInsertHistoryForRecords(records, floorTime)
	if err != nil {
		return MoraleInsertResult{}, err
	}
	return InsertMoraleRecordsWithCachedHistory(records, seen, history)
}

func NewMoraleInsertHistory(uid string, floorTime string) (*MoraleInsertHistory, error) {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return &MoraleInsertHistory{
			detailCounts:  make(map[string]int),
			archiveCounts: newMoraleArchivedCounts(),
		}, nil
	}
	return newMoraleInsertHistoryForUIDs([]string{uid}, floorTime)
}

func InsertMoraleRecordsWithCachedHistory(records []MoraleRecord, seen map[string]int, history *MoraleInsertHistory) (MoraleInsertResult, error) {
	result := MoraleInsertResult{}
	if len(records) == 0 {
		return result, nil
	}
	if seen == nil {
		seen = make(map[string]int)
	}

	for i := range records {
		if records[i].RecordType == "" {
			records[i].RecordType = MoraleRecordTypeDetail
		}
		if records[i].Period == "" && len(records[i].Time) >= 10 {
			records[i].Period = records[i].Time[:10]
		}
	}
	if history == nil {
		var err error
		history, err = newMoraleInsertHistoryForRecords(records, "")
		if err != nil {
			return result, err
		}
	}

	err := DB.Transaction(func(tx *gorm.DB) error {
		for _, record := range records {
			// 回看窗口会反复扫到已入库明细；先用完整身份键挡住当前还在 detail 表中的重复记录。
			exactKey := moraleIdentityKey(record)
			seen["detail:"+exactKey]++
			if history.detailCounts[exactKey] >= seen["detail:"+exactKey] {
				result.Skipped++
				continue
			}

			// 明细归档后只保留在 mark.sources 里；sources 使用札记时间精确身份，旧 actions/details 不再参与部分窗口去重。
			seen["archive:"+exactKey]++
			if history.archiveCounts.sources[exactKey] >= seen["archive:"+exactKey] {
				result.Skipped++
				continue
			}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
			result.Inserted++
			result.InsertedMorale += record.Num
		}
		return nil
	})
	return result, err
}

func newMoraleInsertHistoryForRecords(records []MoraleRecord, floorTime string) (*MoraleInsertHistory, error) {
	uids := make(map[string]struct{})
	for _, record := range records {
		if strings.TrimSpace(record.UID) != "" {
			uids[record.UID] = struct{}{}
		}
	}
	uidList := make([]string, 0, len(uids))
	for uid := range uids {
		uidList = append(uidList, uid)
	}
	return newMoraleInsertHistoryForUIDs(uidList, floorTime)
}

func newMoraleInsertHistoryForUIDs(uidList []string, floorTime string) (*MoraleInsertHistory, error) {
	detailCounts, err := loadMoraleIdentityCountsForUIDs(floorTime, uidList)
	if err != nil {
		return nil, err
	}
	archiveCounts, err := loadArchivedMoraleDetailCountsForUIDs(uidList, floorTime)
	if err != nil {
		return nil, err
	}
	return &MoraleInsertHistory{
		detailCounts:  detailCounts,
		archiveCounts: archiveCounts,
	}, nil
}

func loadMoraleIdentityCounts(floorTime string) (map[string]int, error) {
	return loadMoraleIdentityCountsForUIDs(floorTime, nil)
}

func loadMoraleIdentityCountsForUIDs(floorTime string, uidList []string) (map[string]int, error) {
	counts := make(map[string]int)

	var records []MoraleRecord
	query := DB.Where(moraleDetailWhere, MoraleRecordTypeDetail)
	if len(uidList) > 0 {
		query = query.Where("uid IN ?", uidList)
	}
	if strings.TrimSpace(floorTime) != "" {
		query = query.Where("time >= ?", floorTime)
	}
	if err := query.Find(&records).Error; err != nil {
		return counts, err
	}
	for _, record := range records {
		counts[moraleIdentityKey(record)]++
	}
	return counts, nil
}

type moraleArchivedCounts struct {
	sources map[string]int
}

func newMoraleArchivedCounts() moraleArchivedCounts {
	return moraleArchivedCounts{
		sources: make(map[string]int),
	}
}

func loadArchivedMoraleDetailCounts(records []MoraleRecord, floorTime string) (moraleArchivedCounts, error) {
	counts := newMoraleArchivedCounts()
	uids := make(map[string]struct{})
	for _, record := range records {
		if strings.TrimSpace(record.UID) != "" {
			uids[record.UID] = struct{}{}
		}
	}
	if len(uids) == 0 {
		return counts, nil
	}
	uidList := make([]string, 0, len(uids))
	for uid := range uids {
		uidList = append(uidList, uid)
	}
	return loadArchivedMoraleDetailCountsForUIDs(uidList, floorTime)
}

func loadArchivedMoraleDetailCountsForUIDs(uidList []string, floorTime string) (moraleArchivedCounts, error) {
	counts := newMoraleArchivedCounts()
	if len(uidList) == 0 {
		return counts, nil
	}
	var summaries []MoraleRecord
	query := DB.Where("uid IN ? AND record_type IN ?", uidList, []string{MoraleRecordTypeDay, MoraleRecordTypeMonth})
	if strings.TrimSpace(floorTime) != "" && len(floorTime) >= 7 {
		query = query.Where("(period >= ? OR time >= ?)", floorTime[:7], floorTime)
	}
	if err := query.Find(&summaries).Error; err != nil {
		return counts, err
	}
	for _, summary := range summaries {
		remark, ok := parseMoraleRemark(summary.Mark)
		if !ok {
			continue
		}
		if summary.RecordType == MoraleRecordTypeMonth && len(remark.Days) > 0 {
			for _, day := range remark.Days {
				addMoraleArchiveSources(counts, summary.UID, day.Sources, floorTime)
			}
			continue
		}
		addMoraleArchiveSources(counts, summary.UID, remark.Sources, floorTime)
	}
	return counts, nil
}

func addMoraleArchiveSources(counts moraleArchivedCounts, uid string, sources []moraleRemarkSource, floorTime string) {
	for _, source := range sources {
		if source.Count <= 0 || strings.TrimSpace(source.Time) == "" {
			continue
		}
		if strings.TrimSpace(floorTime) != "" && source.Time < floorTime {
			continue
		}
		key := moraleIdentityKey(MoraleRecord{
			UID:      uid,
			Time:     source.Time,
			ActionID: source.ActionID,
			Action:   source.Action,
			Num:      source.Morale,
		})
		counts.sources[key] += source.Count
	}
}

func moraleIdentityKey(record MoraleRecord) string {
	return record.UID + "\x00" + record.Time + "\x00" + strconv.Itoa(record.ActionID) + "\x00" + record.Action + "\x00" + strconv.Itoa(record.Num)
}

func moraleSourceKey(timeText string, actionID int, action string, morale int) string {
	return timeText + "\x00" + strconv.Itoa(actionID) + "\x00" + action + "\x00" + strconv.Itoa(morale)
}

func moraleRecordDay(record MoraleRecord) string {
	if len(record.Period) >= 10 {
		return record.Period[:10]
	}
	if len(record.Time) >= 10 {
		return record.Time[:10]
	}
	return ""
}

func moraleRecordMonth(record MoraleRecord) string {
	if len(record.Period) >= 7 {
		return record.Period[:7]
	}
	if len(record.Time) >= 7 {
		return record.Time[:7]
	}
	return ""
}

// GetMoraleSyncWatermark 优先读取已提交的水位，其次使用该角色最新的本地明细。
func GetMoraleSyncWatermark(uid string) string {
	value, err := GetAutoBgiValue(moraleSyncWatermarkPrefix + uid)
	if err == nil && strings.TrimSpace(value) != "" {
		return value
	}
	// 新角色没有独立水位时只查询它自己的明细，不能借用默认账户的最新时间。
	return getLastMoraleRecordForUID(uid)
}

func UpdateMoraleSyncWatermark(uid string, value string) error {
	if strings.TrimSpace(uid) == "" || strings.TrimSpace(value) == "" {
		return nil
	}
	return UpdateAutoBgiValue(moraleSyncWatermarkPrefix+uid, value)
}

// 查询出最后一条摩拉记录的时间
func GetLastMoraleRecord() string {
	role, ok := config.CurrentGameRole()
	if !ok {
		return getLastMoraleRecordForUID("")
	}
	return getLastMoraleRecordForUID(role.GameId)
}

// getLastMoraleRecordForUID 统一网页和旧自动任务的按角色回退规则，保留首次读取昨天的兼容行为。
func getLastMoraleRecordForUID(uid string) string {
	var moraleRecord MoraleRecord
	if strings.TrimSpace(uid) != "" {
		DB.Where("uid = ? AND "+moraleDetailWhere, uid, MoraleRecordTypeDetail).Order("time desc").First(&moraleRecord)
	}
	if moraleRecord.Time == "" {
		// 国服和国际服首次同步都从本地昨天零点开始，只采集昨天和今天。
		yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
		return yesterday + " 00:00:00"
	}
	return moraleRecord.Time
}

// 今天是否已经发送过摩拉排行榜:
func IsSendMoraleRank() bool {
	// 排名读取本地历史，不再依赖 BetterGI 配置中的凭据。
	if _, ok := config.CurrentGameRole(); !ok {
		autoLog.Sugar.Errorf("请先在米游社账户管理设置默认账户及原神角色")
		return false
	}
	today := time.Now().Format("2006-01-02")
	value, err := GetAutoBgiValue("MoraleRank")
	if err != nil {
		autoLog.Sugar.Errorf("MoraleRank查询失败: %v", err)
		return true
	}
	//判断今天是否已经发送
	if value == today {
		return false
	} else {
		return true
	}
}

// 根据时间段查询摩拉总收益
func MoraLogByTimeSUM(StartTime string, EndTime string) int64 {
	if StartTime == "" || EndTime == "" {
		return 0
	}
	// 旧日志分析沿用默认角色，查询同一时间段时不能合计其他米游社账户的收益。
	role, ok := config.CurrentGameRole()
	if !ok || strings.TrimSpace(role.GameId) == "" {
		return 0
	}

	var total int64
	// 假设 Action 为 "收入" 的算正数
	DB.Model(&MoraleRecord{}).
		Where("uid = ? AND time BETWEEN ? AND ? AND "+moraleDetailWhere, role.GameId, StartTime, EndTime, MoraleRecordTypeDetail).
		Select("SUM(num)").
		Scan(&total)

	return total
}

func QueryMoraleDayTotal(uid string, day string) (int, error) {
	var total int
	// 排行榜只关心某一天的总收益：优先用日汇总，避免与残留明细重复统计。
	err := DB.Model(&MoraleRecord{}).
		Select("COALESCE(SUM(num), 0)").
		Where("uid = ? AND record_type = ? AND (period = ? OR time LIKE ?)", uid, MoraleRecordTypeDay, day, day+"%").
		Row().Scan(&total)
	if err != nil || total > 0 {
		return total, err
	}
	err = DB.Model(&MoraleRecord{}).
		Select("COALESCE(SUM(num), 0)").
		Where("uid = ? AND time LIKE ? AND "+moraleDetailWhere, uid, day+"%", MoraleRecordTypeDetail).
		Row().Scan(&total)
	return total, err
}

// 根据时间段查询所有摩拉记录（批量查询，避免频繁请求数据库）
func MoraLogByTimeRange(StartTime string, EndTime string) []MoraleRecord {
	if StartTime == "" || EndTime == "" {
		return nil
	}
	// 日志分析只读取默认角色；未配置角色时返回空结果，避免退化为跨账户查询。
	role, ok := config.CurrentGameRole()
	if !ok || strings.TrimSpace(role.GameId) == "" {
		return nil
	}
	var records []MoraleRecord
	DB.Where("uid = ? AND time BETWEEN ? AND ? AND "+moraleDetailWhere, role.GameId, StartTime, EndTime, MoraleRecordTypeDetail).Find(&records)
	return records
}

// CompactMoraleRecordsAsync 在后台汇总摩拉明细，避免接口请求阻塞主流程。
func CompactMoraleRecordsAsync() {
	go func() {
		autoLog.Sugar.Warnf("开始摩拉汇总")
		if err := CompactMoraleRecords(); err != nil {
			autoLog.Sugar.Errorf("摩拉记录汇总失败:%v", err)
		}
	}()
}

// CompactMoraleRecords 将今天之前的明细汇总成日记录，再将当前月之前的日记录汇总成月记录。
func CompactMoraleRecords() error {
	if !moraleCompactLock.TryLock() {
		autoLog.Sugar.Infof("摩拉记录汇总正在运行，跳过重复触发")
		return nil
	}
	defer moraleCompactLock.Unlock()
	moraleCompactRunning.Store(true)
	defer moraleCompactRunning.Store(false)

	if DB == nil {
		return errors.New("database is not initialized")
	}

	today := time.Now().Format("2006-01-02")
	currentMonth := time.Now().Format("2006-01")

	if err := cleanupCurrentAndFutureMoraleMonths(currentMonth); err != nil {
		return err
	}
	if err := compactMoraleDetailDays(today); err != nil {
		return err
	}
	return compactMoraleDayMonths(currentMonth)
}

// MoraleCompactionBusy 暴露压缩运行状态，读侧在并发压缩时可以补读未归档明细。
func MoraleCompactionBusy() bool {
	return moraleCompactRunning.Load()
}

func CompactMoraleDayForRank(uid string, day string) error {
	if strings.TrimSpace(uid) == "" || len(day) < 10 {
		return nil
	}
	today := time.Now().Format("2006-01-02")
	if day >= today {
		return nil
	}
	var p moralePeriodSum
	err := DB.Model(&MoraleRecord{}).
		Select("uid, MAX(name) AS name, ? AS period, COALESCE(SUM(num), 0) AS total, COUNT(*) AS detail_count", day).
		Where("uid = ? AND time >= ? AND time < ? AND "+moraleDetailWhere,
			uid,
			day+" 00:00:00",
			nextDay(day)+" 00:00:00",
			MoraleRecordTypeDetail,
		).
		Group("uid").
		Scan(&p).Error
	if err != nil {
		return err
	}
	if p.DetailCount == 0 {
		return nil
	}
	// 排行榜发送前只补当天日归档，不做月归档；月初也不会把昨天 day 先吞进 month 导致榜单取不到。
	return compactOneMoraleDay(p)
}

func cleanupCurrentAndFutureMoraleMonths(currentMonth string) error {
	if currentMonth == "" {
		return nil
	}
	return DB.Where("record_type = ? AND period >= ?", MoraleRecordTypeMonth, currentMonth).Delete(&MoraleRecord{}).Error
}

type moralePeriodSum struct {
	UID         string
	Name        string
	Period      string
	Total       int
	DetailCount int
}

type moraleRemark struct {
	TotalCount  int                  `json:"total_count"`
	TotalMorale int                  `json:"total_morale"`
	Actions     []moraleRemarkAction `json:"actions"`
	Details     []moraleRemarkDetail `json:"details"`
	Days        []moraleRemarkDay    `json:"days,omitempty"`
	Sources     []moraleRemarkSource `json:"sources,omitempty"`
}

type moraleRemarkAction struct {
	Action string `json:"action"`
	Count  int    `json:"count"`
	Morale int    `json:"morale"`
}

type moraleRemarkDetail struct {
	Action       string `json:"action"`
	SingleMorale int    `json:"single_morale"`
	Count        int    `json:"count"`
	Morale       int    `json:"morale"`
}

type moraleRemarkDay struct {
	Period      string               `json:"period"`
	TotalCount  int                  `json:"total_count"`
	TotalMorale int                  `json:"total_morale"`
	Actions     []moraleRemarkAction `json:"actions,omitempty"`
	Details     []moraleRemarkDetail `json:"details,omitempty"`
	Sources     []moraleRemarkSource `json:"sources,omitempty"`
}

type moraleRemarkSource struct {
	Time     string `json:"time"`
	ActionID int    `json:"action_id"`
	Action   string `json:"action"`
	Morale   int    `json:"morale"`
	Count    int    `json:"count"`
}

type moraleActionAmountSum struct {
	Action       string `gorm:"column:action"`
	ActionID     int    `gorm:"column:action_id"`
	SingleMorale int    `gorm:"column:single_morale"`
	Count        int    `gorm:"column:count"`
	Morale       int    `gorm:"column:morale"`
}

type moraleRemarkAccumulator struct {
	actions map[string]moraleRemarkAction
	details map[string]moraleRemarkDetail
	sources map[string]moraleRemarkSource
	days    map[string]*moraleRemarkAccumulator
}

// moraleRemarkSegments 将新旧两种归档结构统一成可消费的分段；顶层已有聚合时不再重复展开 days。
func moraleRemarkSegments(mark moraleRemark) []moraleRemark {
	if len(mark.Details) > 0 || len(mark.Actions) > 0 {
		return []moraleRemark{mark}
	}
	if len(mark.Days) > 0 {
		segments := make([]moraleRemark, 0, len(mark.Days))
		for _, day := range mark.Days {
			segments = append(segments, moraleRemark{
				Actions: day.Actions,
				Details: day.Details,
				Sources: day.Sources,
			})
		}
		return segments
	}
	if len(mark.Sources) > 0 {
		return []moraleRemark{mark}
	}
	return nil
}

// remainingMoraleRemarkActions 扣除 details 已覆盖的数量和摩拉，保留旧 actions 中仍有效的部分。
func remainingMoraleRemarkActions(actions []moraleRemarkAction, details []moraleRemarkDetail) []moraleRemarkAction {
	remaining := append([]moraleRemarkAction(nil), actions...)
	for _, detail := range details {
		needCount := detail.Count
		needMorale := detail.Morale
		if needCount <= 0 {
			continue
		}
		for i := range remaining {
			if needCount <= 0 || !moraleRemarkActionMatchesDetail(remaining[i].Action, detail.Action) {
				continue
			}
			takeCount := remaining[i].Count
			if takeCount > needCount {
				takeCount = needCount
			}
			if takeCount <= 0 {
				continue
			}
			takeMorale := detail.Morale
			if detail.Count > 0 && takeCount < detail.Count {
				takeMorale = int(float64(detail.Morale) * float64(takeCount) / float64(detail.Count))
			}
			if takeMorale > needMorale {
				takeMorale = needMorale
			}
			if takeMorale > remaining[i].Morale {
				takeMorale = remaining[i].Morale
			}
			remaining[i].Count -= takeCount
			remaining[i].Morale -= takeMorale
			needCount -= takeCount
			needMorale -= takeMorale
		}
	}
	result := make([]moraleRemarkAction, 0, len(remaining))
	for _, action := range remaining {
		if action.Count > 0 && action.Morale > 0 {
			result = append(result, action)
		}
	}
	return result
}

// moraleRemarkActionMatchesDetail 判断旧动作是否与新明细描述同一收益来源。
func moraleRemarkActionMatchesDetail(action string, detailAction string) bool {
	action = strings.TrimSpace(action)
	detailAction = strings.TrimSpace(detailAction)
	if action == detailAction {
		return true
	}
	actionType := normalizeMoraleMonsterType(action)
	detailType := normalizeMoraleMonsterType(detailAction)
	if actionType != "" && detailType != "" {
		return actionType == detailType
	}
	return isMoraleMonsterRewardAction(0, action) &&
		(isMoraleMonsterRewardAction(0, detailAction) || detailType != "")
}

// collectMoraleArchiveSourceCounts 收集汇总备注中的明细身份，用于读侧压缩并发时去掉重复 detail。
func collectMoraleArchiveSourceCounts(records []MoraleRecord) map[string]int {
	counts := make(map[string]int)
	for _, record := range records {
		if record.RecordType != MoraleRecordTypeDay && record.RecordType != MoraleRecordTypeMonth {
			continue
		}
		remark, ok := parseMoraleRemark(record.Mark)
		if !ok {
			continue
		}
		if record.RecordType == MoraleRecordTypeMonth && len(remark.Days) > 0 {
			// 月归档同时保存顶层和按天 sources 时只取按天数据，避免同一来源被算两次。
			for _, day := range remark.Days {
				addMoraleRemarkSourceCounts(counts, record.UID, moraleRemark{Sources: day.Sources})
			}
			continue
		}
		addMoraleRemarkSourceCounts(counts, record.UID, remark)
	}
	return counts
}

// addMoraleRemarkSourceCounts 递归读取顶层与按天 sources，兼容新旧月归档格式。
func addMoraleRemarkSourceCounts(counts map[string]int, uid string, remark moraleRemark) {
	for _, source := range remark.Sources {
		if source.Count <= 0 || strings.TrimSpace(source.Time) == "" {
			continue
		}
		key := moraleIdentityKey(MoraleRecord{
			UID:      uid,
			Time:     source.Time,
			ActionID: source.ActionID,
			Action:   source.Action,
			Num:      source.Morale,
		})
		counts[key] += source.Count
	}
	for _, day := range remark.Days {
		addMoraleRemarkSourceCounts(counts, uid, moraleRemark{Sources: day.Sources, Days: nil})
	}
}

// consumeMoraleArchiveSource 判断 detail 是否已被归档 sources 覆盖，并只消费一份重复计数。
func consumeMoraleArchiveSource(counts map[string]int, record MoraleRecord) bool {
	if record.RecordType != "" && record.RecordType != MoraleRecordTypeDetail {
		return false
	}
	key := moraleIdentityKey(record)
	if counts[key] <= 0 {
		return false
	}
	counts[key]--
	return true
}

// DeduplicateMoraleRecords 去掉压缩并发读到的、已被汇总 sources 覆盖的原始明细。
func DeduplicateMoraleRecords(records []MoraleRecord) []MoraleRecord {
	counts := collectMoraleArchiveSourceCounts(records)
	if len(counts) == 0 {
		return records
	}
	result := make([]MoraleRecord, 0, len(records))
	for _, record := range records {
		if consumeMoraleArchiveSource(counts, record) {
			continue
		}
		result = append(result, record)
	}
	return result
}

func compactMoraleDetailDays(today string) error {
	var periods []moralePeriodSum
	err := DB.Model(&MoraleRecord{}).
		Select("uid, MAX(name) AS name, SUBSTR(time, 1, 10) AS period, COALESCE(SUM(num), 0) AS total, COUNT(*) AS detail_count").
		Where("time < ? AND "+moraleDetailWhere, today+" 00:00:00", MoraleRecordTypeDetail).
		Group("uid, SUBSTR(time, 1, 10)").
		Order("period ASC").
		Scan(&periods).Error
	if err != nil {
		return err
	}

	for _, p := range periods {
		if strings.TrimSpace(p.UID) == "" || p.Period == "" {
			continue
		}
		if err := compactOneMoraleDay(p); err != nil {
			return err
		}
	}
	return nil
}

func compactOneMoraleDay(p moralePeriodSum) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		startTime := p.Period + " 00:00:00"
		endTime := nextDay(p.Period) + " 00:00:00"
		var existing []MoraleRecord
		if err := tx.Where("uid = ? AND record_type = ? AND period = ?", p.UID, MoraleRecordTypeDay, p.Period).Find(&existing).Error; err != nil {
			return err
		}
		var details []MoraleRecord
		if err := tx.
			Where("uid = ? AND time >= ? AND time < ? AND "+moraleDetailWhere, p.UID, startTime, endTime, MoraleRecordTypeDetail).
			Order("time ASC").
			Find(&details).Error; err != nil {
			return err
		}

		acc := newMoraleRemarkAccumulator()
		total := 0
		detailCount := 0
		name := p.Name
		for _, record := range existing {
			total += record.Num
			detailCount += normalizedMoraleDetailCount(record.DetailCount)
			if name == "" {
				name = record.Name
			}
			acc.addRecord(record)
		}
		for _, detail := range details {
			total += detail.Num
			detailCount++
			acc.addRecordDetail(detail.Action, detail.ActionID, detail.Num, 1, detail.Num)
			acc.addSource(detail)
		}
		if detailCount <= 0 {
			return nil
		}

		summary := MoraleRecord{
			UID:         p.UID,
			Name:        name,
			Time:        startTime,
			Num:         total,
			Action:      "日汇总",
			RecordType:  MoraleRecordTypeDay,
			Period:      p.Period,
			DetailCount: detailCount,
			Mark:        acc.marshal(),
		}
		if err := tx.Where("uid = ? AND record_type = ? AND period = ?", p.UID, MoraleRecordTypeDay, p.Period).Delete(&MoraleRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&summary).Error; err != nil {
			return err
		}
		return tx.Where("uid = ? AND time >= ? AND time < ? AND "+moraleDetailWhere,
			p.UID,
			startTime,
			endTime,
			MoraleRecordTypeDetail,
		).Delete(&MoraleRecord{}).Error
	})
}

func compactMoraleDayMonths(currentMonth string) error {
	if currentMonth == "" {
		return nil
	}

	var periods []moralePeriodSum
	monthExpr := "SUBSTR(CASE WHEN period IS NOT NULL AND period != '' THEN period ELSE time END, 1, 7)"
	err := DB.Model(&MoraleRecord{}).
		Select("uid, MAX(name) AS name, "+monthExpr+" AS period, COALESCE(SUM(num), 0) AS total, COALESCE(SUM(detail_count), 0) AS detail_count").
		Where("record_type = ? AND "+monthExpr+" < ?",
			MoraleRecordTypeDay,
			currentMonth,
		).
		Group("uid, " + monthExpr).
		Order("period ASC").
		Scan(&periods).Error
	if err != nil {
		return err
	}

	for _, p := range periods {
		if strings.TrimSpace(p.UID) == "" || p.Period == "" {
			continue
		}
		if err := compactOneMoraleMonth(p); err != nil {
			return err
		}
	}
	return nil
}

func compactOneMoraleMonth(p moralePeriodSum) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		startPeriod := p.Period + "-01"
		endPeriod := nextMonth(p.Period) + "-01"
		startTime := startPeriod + " 00:00:00"
		endTime := endPeriod + " 00:00:00"
		dayPeriodLike := p.Period + "-%"
		var existing []MoraleRecord
		if err := tx.Where("uid = ? AND record_type = ? AND period = ?", p.UID, MoraleRecordTypeMonth, p.Period).Find(&existing).Error; err != nil {
			return err
		}
		var days []MoraleRecord
		if err := tx.Where("uid = ? AND record_type = ? AND (period = ? OR period LIKE ? OR (time >= ? AND time < ?))",
			p.UID,
			MoraleRecordTypeDay,
			p.Period,
			dayPeriodLike,
			startTime,
			endTime,
		).Find(&days).Error; err != nil {
			return err
		}

		acc := newMoraleRemarkAccumulator()
		total := 0
		detailCount := 0
		name := p.Name
		for _, record := range existing {
			total += record.Num
			detailCount += normalizedMoraleDetailCount(record.DetailCount)
			if name == "" {
				name = record.Name
			}
			acc.addRecord(record)
		}
		for _, day := range days {
			total += day.Num
			detailCount += normalizedMoraleDetailCount(day.DetailCount)
			// 月归档仍保留总 actions/details，同时把每个 day 的构成放进 mark.days，后续回看可按天去重。
			acc.addDayRecord(day)
		}
		if detailCount <= 0 {
			return nil
		}

		summary := MoraleRecord{
			UID:         p.UID,
			Name:        name,
			Time:        startPeriod + " 00:00:00",
			Num:         total,
			Action:      "月汇总",
			RecordType:  MoraleRecordTypeMonth,
			Period:      p.Period,
			DetailCount: detailCount,
			Mark:        acc.marshal(),
		}
		if err := tx.Where("uid = ? AND record_type = ? AND period = ?", p.UID, MoraleRecordTypeMonth, p.Period).Delete(&MoraleRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&summary).Error; err != nil {
			return err
		}
		return tx.Where("uid = ? AND record_type = ? AND (period = ? OR period LIKE ? OR (time >= ? AND time < ?))",
			p.UID,
			MoraleRecordTypeDay,
			p.Period,
			dayPeriodLike,
			startTime,
			endTime,
		).Delete(&MoraleRecord{}).Error
	})
}

func buildMoraleDayRemark(tx *gorm.DB, uid, startTime, endTime string) string {
	var details []MoraleRecord
	err := tx.
		Where("uid = ? AND time >= ? AND time < ? AND "+moraleDetailWhere, uid, startTime, endTime, MoraleRecordTypeDetail).
		Order("time ASC").
		Find(&details).Error
	if err != nil {
		autoLog.Sugar.Errorf("构建摩拉日汇总备注失败:%v", err)
		return ""
	}

	acc := newMoraleRemarkAccumulator()
	for _, detail := range details {
		acc.addRecordDetail(detail.Action, detail.ActionID, detail.Num, 1, detail.Num)
		acc.addSource(detail)
	}
	return acc.marshal()
}

func buildMoraleMonthRemark(tx *gorm.DB, uid, startPeriod, endPeriod string) string {
	var days []MoraleRecord
	monthPeriod := ""
	if len(startPeriod) >= 7 {
		monthPeriod = startPeriod[:7]
	}
	dayPeriodLike := monthPeriod + "-%"
	err := tx.Where("uid = ? AND record_type = ? AND (period = ? OR period LIKE ? OR (time >= ? AND time < ?))",
		uid,
		MoraleRecordTypeDay,
		monthPeriod,
		dayPeriodLike,
		startPeriod+" 00:00:00",
		endPeriod+" 00:00:00",
	).Find(&days).Error
	if err != nil {
		autoLog.Sugar.Errorf("构建摩拉月汇总备注失败:%v", err)
		return ""
	}

	acc := newMoraleRemarkAccumulator()
	for _, day := range days {
		acc.addDayRecord(day)
	}
	return acc.marshal()
}

func newMoraleRemarkAccumulator() *moraleRemarkAccumulator {
	return &moraleRemarkAccumulator{
		actions: make(map[string]moraleRemarkAction),
		details: make(map[string]moraleRemarkDetail),
		sources: make(map[string]moraleRemarkSource),
		days:    make(map[string]*moraleRemarkAccumulator),
	}
}

func (a *moraleRemarkAccumulator) addDetail(action string, singleMorale int, count int, morale int) {
	if classified, ok := ClassifyMoraleMonsterReward(0, action, singleMorale); ok {
		action = classified
	}
	action = normalizeMoraleAction(action)
	if count <= 0 {
		return
	}
	key := action + "\x00" + strconv.Itoa(singleMorale)
	current := a.details[key]
	current.Action = action
	current.SingleMorale = singleMorale
	current.Count += count
	current.Morale += morale
	a.details[key] = current
	a.addAction(action, count, morale)
}

func (a *moraleRemarkAccumulator) addAction(action string, count int, morale int) {
	action = normalizeMoraleAction(action)
	if count <= 0 {
		return
	}
	current := a.actions[action]
	current.Action = action
	current.Count += count
	current.Morale += morale
	a.actions[action] = current
}

func (a *moraleRemarkAccumulator) addRecordDetail(action string, actionID int, singleMorale int, count int, morale int) {
	if classified, ok := ClassifyMoraleMonsterReward(actionID, action, singleMorale); ok {
		action = classified
	}
	a.addDetail(action, singleMorale, count, morale)
}

func (a *moraleRemarkAccumulator) addSource(record MoraleRecord) {
	if strings.TrimSpace(record.Time) == "" {
		return
	}
	key := moraleSourceKey(record.Time, record.ActionID, record.Action, record.Num)
	current := a.sources[key]
	current.Time = record.Time
	current.ActionID = record.ActionID
	current.Action = record.Action
	current.Morale = record.Num
	current.Count++
	a.sources[key] = current
}

func (a *moraleRemarkAccumulator) addRemarkSource(source moraleRemarkSource) {
	if strings.TrimSpace(source.Time) == "" || source.Count <= 0 {
		return
	}
	key := moraleSourceKey(source.Time, source.ActionID, source.Action, source.Morale)
	current := a.sources[key]
	current.Time = source.Time
	current.ActionID = source.ActionID
	current.Action = source.Action
	current.Morale = source.Morale
	current.Count += source.Count
	a.sources[key] = current
}

func (a *moraleRemarkAccumulator) addRecord(record MoraleRecord) {
	if remark, ok := parseMoraleRemark(record.Mark); ok {
		segments := moraleRemarkSegments(remark)
		if len(segments) > 0 {
			for _, segment := range segments {
				for _, detail := range segment.Details {
					a.addDetail(detail.Action, detail.SingleMorale, detail.Count, detail.Morale)
				}
				// 重建归档时沿用同一扣除规则，保留旧 actions 的未覆盖部分。
				for _, action := range remainingMoraleRemarkActions(segment.Actions, segment.Details) {
					a.addAction(action.Action, action.Count, action.Morale)
				}
				for _, source := range segment.Sources {
					a.addRemarkSource(source)
				}
				if len(segment.Details) == 0 && len(segment.Actions) == 0 {
					// 只有 sources 的旧归档需要同步恢复 actions/details，保证后续月归档仍有总额。
					for _, source := range segment.Sources {
						count := normalizedMoraleDetailCount(source.Count)
						a.addRecordDetail(source.Action, source.ActionID, source.Morale, count, source.Morale*count)
					}
				}
			}
			return
		}
		// 只有 sources 的旧归档仍需保留来源索引，供后续增量去重使用。
		for _, source := range remark.Sources {
			a.addRemarkSource(source)
		}
		return
	}
	a.addAction(record.Action, normalizedMoraleDetailCount(record.DetailCount), record.Num)
}

func (a *moraleRemarkAccumulator) addDayRecord(record MoraleRecord) {
	period := moraleRecordDay(record)
	if period == "" {
		a.addRecord(record)
		return
	}
	child := a.dayAccumulator(period)
	if remark, ok := parseMoraleRemark(record.Mark); ok {
		segments := moraleRemarkSegments(remark)
		if len(segments) > 0 {
			for _, segment := range segments {
				for _, detail := range segment.Details {
					a.addDetail(detail.Action, detail.SingleMorale, detail.Count, detail.Morale)
					child.addDetail(detail.Action, detail.SingleMorale, detail.Count, detail.Morale)
				}
				// 月归档重建时也扣除已落入 details 的旧动作，避免压缩后再次放大。
				for _, action := range remainingMoraleRemarkActions(segment.Actions, segment.Details) {
					a.addAction(action.Action, action.Count, action.Morale)
					child.addAction(action.Action, action.Count, action.Morale)
				}
				for _, source := range segment.Sources {
					a.addRemarkSource(source)
					child.addRemarkSource(source)
				}
				if len(segment.Details) == 0 && len(segment.Actions) == 0 {
					// 只有 sources 的日归档也要写入父子聚合，避免恢复月明细时金额变成零。
					for _, source := range segment.Sources {
						count := normalizedMoraleDetailCount(source.Count)
						morale := source.Morale * count
						a.addRecordDetail(source.Action, source.ActionID, source.Morale, count, morale)
						child.addRecordDetail(source.Action, source.ActionID, source.Morale, count, morale)
					}
				}
			}
			return
		}
	}
	count := normalizedMoraleDetailCount(record.DetailCount)
	a.addAction(record.Action, count, record.Num)
	child.addAction(record.Action, count, record.Num)
}

func (a *moraleRemarkAccumulator) addRemarkDay(day moraleRemarkDay) {
	period := strings.TrimSpace(day.Period)
	if period == "" {
		for _, detail := range day.Details {
			a.addDetail(detail.Action, detail.SingleMorale, detail.Count, detail.Morale)
		}
		if len(day.Details) == 0 {
			for _, action := range day.Actions {
				a.addAction(action.Action, action.Count, action.Morale)
			}
		}
		for _, source := range day.Sources {
			a.addRemarkSource(source)
		}
		return
	}

	child := a.dayAccumulator(period)
	if len(day.Details) > 0 {
		for _, detail := range day.Details {
			a.addDetail(detail.Action, detail.SingleMorale, detail.Count, detail.Morale)
			child.addDetail(detail.Action, detail.SingleMorale, detail.Count, detail.Morale)
		}
		for _, source := range day.Sources {
			a.addRemarkSource(source)
			child.addRemarkSource(source)
		}
		return
	}
	for _, action := range day.Actions {
		a.addAction(action.Action, action.Count, action.Morale)
		child.addAction(action.Action, action.Count, action.Morale)
	}
	for _, source := range day.Sources {
		a.addRemarkSource(source)
		child.addRemarkSource(source)
	}
}

func (a *moraleRemarkAccumulator) dayAccumulator(period string) *moraleRemarkAccumulator {
	if current, ok := a.days[period]; ok {
		return current
	}
	child := newMoraleRemarkAccumulator()
	a.days[period] = child
	return child
}

func normalizedMoraleDetailCount(count int) int {
	if count > 0 {
		return count
	}
	return 1
}

func (a *moraleRemarkAccumulator) marshal() string {
	remark := a.snapshot()
	data, err := json.Marshal(remark)
	if err != nil {
		autoLog.Sugar.Errorf("序列化摩拉汇总备注失败:%v", err)
		return ""
	}
	return string(data)
}

func (a *moraleRemarkAccumulator) snapshot() moraleRemark {
	actions := make([]moraleRemarkAction, 0, len(a.actions))
	details := make([]moraleRemarkDetail, 0, len(a.details))
	sources := make([]moraleRemarkSource, 0, len(a.sources))
	remark := moraleRemark{}

	for _, action := range a.actions {
		actions = append(actions, action)
		remark.TotalCount += action.Count
		remark.TotalMorale += action.Morale
	}
	for _, detail := range a.details {
		details = append(details, detail)
	}
	for _, source := range a.sources {
		sources = append(sources, source)
	}

	sort.Slice(actions, func(i, j int) bool {
		if actions[i].Morale == actions[j].Morale {
			return actions[i].Action < actions[j].Action
		}
		return actions[i].Morale > actions[j].Morale
	})
	sort.Slice(details, func(i, j int) bool {
		if details[i].Action == details[j].Action {
			return details[i].SingleMorale > details[j].SingleMorale
		}
		return details[i].Action < details[j].Action
	})
	sort.Slice(sources, func(i, j int) bool {
		if sources[i].Time == sources[j].Time {
			if sources[i].ActionID == sources[j].ActionID {
				if sources[i].Action == sources[j].Action {
					return sources[i].Morale < sources[j].Morale
				}
				return sources[i].Action < sources[j].Action
			}
			return sources[i].ActionID < sources[j].ActionID
		}
		return sources[i].Time < sources[j].Time
	})

	remark.Actions = actions
	remark.Details = details
	remark.Sources = sources

	if len(a.days) > 0 {
		days := make([]moraleRemarkDay, 0, len(a.days))
		for period, child := range a.days {
			childRemark := child.snapshot()
			days = append(days, moraleRemarkDay{
				Period:      period,
				TotalCount:  childRemark.TotalCount,
				TotalMorale: childRemark.TotalMorale,
				Actions:     childRemark.Actions,
				Details:     childRemark.Details,
				Sources:     childRemark.Sources,
			})
		}
		sort.Slice(days, func(i, j int) bool {
			return days[i].Period < days[j].Period
		})
		remark.Days = days
	}
	return remark
}

func parseMoraleRemark(mark string) (moraleRemark, bool) {
	if strings.TrimSpace(mark) == "" {
		return moraleRemark{}, false
	}
	var remark moraleRemark
	if err := json.Unmarshal([]byte(mark), &remark); err != nil {
		return moraleRemark{}, false
	}
	return remark, len(remark.Actions) > 0 || len(remark.Details) > 0 || len(remark.Days) > 0 || len(remark.Sources) > 0
}

// ExpandMoraleMonthDay 从月归档的 days 构成中恢复指定日期的日汇总，兼容已清理日记录的历史查询。
func ExpandMoraleMonthDay(record MoraleRecord, day string) (MoraleRecord, bool) {
	remark, ok := parseMoraleRemark(record.Mark)
	if !ok || len(remark.Days) == 0 {
		return MoraleRecord{}, false
	}
	for _, child := range remark.Days {
		if strings.TrimSpace(child.Period) != strings.TrimSpace(day) {
			continue
		}
		data, err := json.Marshal(child)
		if err != nil {
			return MoraleRecord{}, false
		}
		record.ID = 0
		record.Time = child.Period + " 00:00:00"
		record.Num = child.TotalMorale
		record.Action = "日汇总"
		record.RecordType = MoraleRecordTypeDay
		record.Period = child.Period
		record.DetailCount = child.TotalCount
		record.Mark = string(data)
		return record, true
	}
	return MoraleRecord{}, false
}

func normalizeMoraleAction(action string) string {
	action = strings.TrimSpace(action)
	if action == "" {
		return "未知来源"
	}
	return action
}

func ClassifyMoraleMonsterReward(actionID int, action string, morale int) (string, bool) {
	if isExcludedMoraleMonsterRewardAction(action) {
		return "", false
	}
	if !isMoraleMonsterType(action) && !isMoraleMonsterRewardAction(actionID, action) {
		return "", false
	}
	if morale <= 0 {
		return "", false
	}
	if _, ok := moraleMonsterEliteRewards[morale]; ok {
		return MoraleMonsterElite, true
	}
	return MoraleMonsterSmall, true
}

func normalizeMoraleMonsterType(action string) string {
	switch strings.TrimSpace(action) {
	case MoraleMonsterSmall:
		return MoraleMonsterSmall
	case MoraleMonsterElite, MoraleMonsterEliteNormal, MoraleMonsterEliteMiddle, MoraleMonsterEliteHigh:
		return MoraleMonsterElite
	}
	return ""
}

func isMoraleMonsterRewardAction(actionID int, action string) bool {
	if actionID == 37 {
		return true
	}
	action = strings.TrimSpace(action)
	if action == "" {
		return false
	}
	keywords := []string{"击杀怪物", "击杀", "杀怪", "怪物", "讨伐", "敌人", "锄地"}
	for _, keyword := range keywords {
		if strings.Contains(action, keyword) {
			return true
		}
	}
	return false
}

func isExcludedMoraleMonsterRewardAction(action string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(action)), "BBOSS")
}

func isMoraleMonsterType(action string) bool {
	switch strings.TrimSpace(action) {
	case MoraleMonsterSmall, MoraleMonsterElite, MoraleMonsterEliteNormal, MoraleMonsterEliteMiddle, MoraleMonsterEliteHigh:
		return true
	default:
		return false
	}
}

func nextDay(day string) string {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

func nextMonth(month string) string {
	t, err := time.ParseInLocation("2006-01", month, time.Local)
	if err != nil {
		return month
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}

func previousMonth(month string) string {
	t, err := time.ParseInLocation("2006-01", month, time.Local)
	if err != nil {
		return ""
	}
	return t.AddDate(0, -1, 0).Format("2006-01")
}
