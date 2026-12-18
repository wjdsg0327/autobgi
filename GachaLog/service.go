package GachaLog

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"auto-bgi/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const localOwnerKey = "local"

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func (s *Service) Sync(ctx context.Context, client gachaClient) (SyncResult, error) {
	result := SyncResult{
		Region: client.Region(),
		Pools:  make([]PoolSyncResult, 0, len(queryPools)),
	}

	uid, region, err := s.probeUID(ctx, client)
	if err != nil {
		return result, err
	}
	result.UID = uid
	if region != "" {
		result.Region = region
	}

	var firstFailure error
	successCount := 0
	failureCount := 0
	for _, pool := range queryPools {
		poolResult := PoolSyncResult{Pool: pool, PoolName: poolName(pool)}
		added, responseRegion, syncErr := s.syncPool(ctx, uid, client, pool)
		if syncErr != nil {
			if errors.Is(syncErr, context.Canceled) || errors.Is(syncErr, context.DeadlineExceeded) {
				return result, syncErr
			}
			failureCount++
			if firstFailure == nil {
				firstFailure = syncErr
			}
			poolResult.Success = false
			poolResult.ErrorCode = gachaErrorCode(syncErr)
			poolResult.Message = safeGachaMessage(syncErr)
			logGachaError("sync_pool", pool, syncErr)
		} else {
			successCount++
			poolResult.Success = true
			poolResult.Added = added
			result.Added += added
			if responseRegion != "" {
				result.Region = responseRegion
			}
		}
		result.Pools = append(result.Pools, poolResult)
	}

	if successCount == 0 && firstFailure != nil {
		return result, firstFailure
	}
	result.Partial = failureCount > 0
	result.SyncedAt = time.Now()
	if err := s.upsertAccount(uid, result.Region, result.SyncedAt); err != nil {
		return result, &gachaError{Kind: errorDatabase, Stage: "upsert_account", Cause: err}
	}
	if err := s.db.Model(&models.GachaRecord{}).
		Where("uid = ?", uid).
		Distinct("gacha_id").
		Count(&result.Total).Error; err != nil {
		return result, &gachaError{Kind: errorDatabase, Stage: "count_records", Cause: err}
	}
	return result, nil
}

func (s *Service) probeUID(ctx context.Context, client gachaClient) (string, string, error) {
	region := client.Region()
	for _, pool := range queryPools {
		items, responseRegion, err := client.Fetch(ctx, fetchQuery{Pool: pool, Page: 1, Size: 1, EndID: "0"})
		if err != nil {
			return "", region, withStage(err, "probe_uid", pool)
		}
		if responseRegion != "" {
			region = responseRegion
		}
		if len(items) == 0 {
			continue
		}
		uid := strings.TrimSpace(items[0].UID)
		if uid == "" {
			return "", region, &gachaError{Kind: errorResponse, Stage: "probe_uid", Pool: pool, Cause: errors.New("missing uid")}
		}
		for _, item := range items {
			if strings.TrimSpace(item.UID) != uid {
				return "", region, &gachaError{Kind: errorUIDMismatch, Stage: "probe_uid", Pool: pool}
			}
		}
		return uid, region, nil
	}
	return "", region, ErrNoWishData
}

func (s *Service) syncPool(ctx context.Context, expectedUID string, client gachaClient, pool int) (int, string, error) {
	region := client.Region()
	boundary, err := s.latestPoolID(expectedUID, pool)
	if err != nil {
		return 0, region, &gachaError{Kind: errorDatabase, Stage: "read_boundary", Pool: pool, Cause: err}
	}

	seen := make(map[string]struct{})
	newRecords := make([]models.GachaRecord, 0)
	endID := "0"
	fullSync := false
	if marker, ok := client.(fullSyncClient); ok {
		fullSync = marker.IsFullSync()
	}
	for page := 1; page <= 5000; page++ {
		items, responseRegion, fetchErr := client.Fetch(ctx, fetchQuery{Pool: pool, Page: page, Size: 20, EndID: endID})
		if fetchErr != nil {
			return 0, region, withStage(fetchErr, "fetch_records", pool)
		}
		if responseRegion != "" {
			region = responseRegion
		}
		if len(items) == 0 {
			break
		}

		stopAtBoundary := false
		lastID := ""
		for _, item := range items {
			itemUID := strings.TrimSpace(item.UID)
			if itemUID == "" || itemUID != expectedUID {
				return 0, region, &gachaError{Kind: errorUIDMismatch, Stage: "fetch_records", Pool: pool}
			}
			id := strings.TrimSpace(item.ID)
			if !isDecimalID(id) {
				return 0, region, &gachaError{Kind: errorResponse, Stage: "fetch_records", Pool: pool, Cause: errors.New("invalid gacha id")}
			}
			lastID = id
			if !fullSync && boundary != "0" && decimalIDCompare(id, boundary) <= 0 {
				stopAtBoundary = true
				break
			}
			if _, duplicate := seen[id]; duplicate {
				continue
			}
			record, convertErr := convertAPIRecord(item)
			if convertErr != nil {
				return 0, region, withStage(convertErr, "convert_record", pool)
			}
			seen[id] = struct{}{}
			newRecords = append(newRecords, record)
		}

		if stopAtBoundary || len(items) < 20 || lastID == "" {
			break
		}
		if !fullSync && endID != "0" && decimalIDCompare(lastID, endID) >= 0 {
			break
		}
		endID = lastID
		if page == 5000 {
			return 0, region, &gachaError{Kind: errorResponse, Stage: "fetch_records", Pool: pool, Cause: errors.New("pagination limit reached")}
		}
	}

	if len(newRecords) == 0 {
		return 0, region, nil
	}
	added := 0
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		for i := range newRecords {
			result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&newRecords[i])
			if result.Error != nil {
				return result.Error
			}
			added += int(result.RowsAffected)
		}
		return nil
	}); err != nil {
		return 0, region, &gachaError{Kind: errorDatabase, Stage: "write_records", Pool: pool, Cause: err}
	}
	return added, region, nil
}

func (s *Service) latestPoolID(uid string, pool int) (string, error) {
	var record models.GachaRecord
	result := s.db.Select("gacha_id").
		Where("uid = ? AND gacha_type IN ?", uid, poolTypes(pool)).
		Order("length(gacha_id) DESC").Order("gacha_id DESC").
		Limit(1).Find(&record)
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected == 0 {
		return "0", nil
	}
	if !isDecimalID(record.GachaID) {
		return "0", nil
	}
	return trimDecimalID(record.GachaID), nil
}

func convertAPIRecord(item apiRecord) (models.GachaRecord, error) {
	wishTimeText := strings.TrimSpace(item.Time)
	wishTime, err := parseWishTime(wishTimeText)
	if err != nil {
		return models.GachaRecord{}, &gachaError{Kind: errorResponse, Cause: errors.New("invalid wish time")}
	}
	rank, err := strconv.Atoi(strings.TrimSpace(item.RankType))
	if err != nil || rank < 3 || rank > 5 {
		return models.GachaRecord{}, &gachaError{Kind: errorResponse, Cause: errors.New("invalid rank type")}
	}
	gachaType, err := strconv.Atoi(strings.TrimSpace(item.GachaType))
	if err != nil {
		return models.GachaRecord{}, &gachaError{Kind: errorResponse, Cause: errors.New("invalid gacha type")}
	}
	count := 1
	if value := strings.TrimSpace(item.Count); value != "" {
		parsed, parseErr := strconv.Atoi(value)
		if parseErr != nil || parsed < 1 {
			return models.GachaRecord{}, &gachaError{Kind: errorResponse, Cause: errors.New("invalid count")}
		}
		count = parsed
	}
	id := strings.TrimSpace(item.ID)
	if !isDecimalID(id) {
		return models.GachaRecord{}, &gachaError{Kind: errorResponse, Cause: errors.New("invalid gacha id")}
	}
	return models.GachaRecord{
		OwnerKey:     localOwnerKey,
		UID:          strings.TrimSpace(item.UID),
		GachaID:      id,
		GachaType:    gachaType,
		ItemID:       strings.TrimSpace(item.ItemID),
		Name:         item.Name,
		ItemType:     item.ItemType,
		RankType:     rank,
		Count:        count,
		WishTime:     wishTime,
		WishTimeText: wishTimeText,
		Lang:         item.Lang,
	}, nil
}

func parseWishTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if len(value) != len("2006-01-02 15:04:05") {
		return time.Time{}, errors.New("invalid wish time")
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		location = time.Local
	}
	return time.ParseInLocation("2006-01-02 15:04:05", value, location)
}

func (s *Service) upsertAccount(uid, region string, syncedAt time.Time) error {
	var account models.GachaAccount
	lookup := s.db.Where("uid = ?", uid).Order("last_synced_at DESC").Limit(1).Find(&account)
	if lookup.Error != nil {
		return lookup.Error
	}
	if lookup.RowsAffected == 0 {
		account = models.GachaAccount{
			OwnerKey:      localOwnerKey,
			UID:           uid,
			Region:        region,
			FirstSyncedAt: syncedAt,
			LastSyncedAt:  syncedAt,
		}
		return s.db.Create(&account).Error
	}
	updates := map[string]interface{}{
		"region":         region,
		"last_synced_at": syncedAt,
		"updated_at":     syncedAt,
	}
	if account.FirstSyncedAt.IsZero() {
		updates["first_synced_at"] = syncedAt
	}
	return s.db.Model(&account).Updates(updates).Error
}

// Accounts returns every locally saved Genshin account. Gacha data belongs to
// the local archive and is grouped by UID; changing the web login must not hide
// records that are already stored in archive.db.
func (s *Service) Accounts() ([]AccountDTO, error) {
	var accounts []models.GachaAccount
	if err := s.db.Order("last_synced_at DESC").Find(&accounts).Error; err != nil {
		return nil, &gachaError{Kind: errorDatabase, Stage: "read_accounts", Cause: err}
	}

	byUID := make(map[string]*AccountDTO)
	for _, account := range accounts {
		uid := strings.TrimSpace(account.UID)
		if uid == "" {
			continue
		}
		current, exists := byUID[uid]
		if !exists {
			byUID[uid] = &AccountDTO{
				UID:           uid,
				Region:        account.Region,
				FirstSyncedAt: account.FirstSyncedAt,
				LastSyncedAt:  account.LastSyncedAt,
			}
			continue
		}
		if current.Region == "" && account.Region != "" {
			current.Region = account.Region
		}
		if current.FirstSyncedAt.IsZero() || (!account.FirstSyncedAt.IsZero() && account.FirstSyncedAt.Before(current.FirstSyncedAt)) {
			current.FirstSyncedAt = account.FirstSyncedAt
		}
		if account.LastSyncedAt.After(current.LastSyncedAt) {
			current.LastSyncedAt = account.LastSyncedAt
			if account.Region != "" {
				current.Region = account.Region
			}
		}
	}

	type recordCount struct {
		UID   string `gorm:"column:uid"`
		Total int64  `gorm:"column:total"`
	}
	var counts []recordCount
	if err := s.db.Model(&models.GachaRecord{}).
		Select("uid, COUNT(DISTINCT gacha_id) AS total").
		Where("uid <> ''").Group("uid").Scan(&counts).Error; err != nil {
		return nil, &gachaError{Kind: errorDatabase, Stage: "count_records", Cause: err}
	}
	for _, count := range counts {
		current, exists := byUID[count.UID]
		if !exists {
			current = &AccountDTO{UID: count.UID}
			byUID[count.UID] = current
		}
		current.Total = count.Total
	}

	result := make([]AccountDTO, 0, len(byUID))
	for _, account := range byUID {
		result = append(result, *account)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].LastSyncedAt.Equal(result[j].LastSyncedAt) {
			return result[i].UID < result[j].UID
		}
		return result[i].LastSyncedAt.After(result[j].LastSyncedAt)
	})
	return result, nil
}

func (s *Service) ensureAccount(uid string) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return ErrAccountNotFound
	}
	var accountCount int64
	if err := s.db.Model(&models.GachaAccount{}).Where("uid = ?", uid).Count(&accountCount).Error; err != nil {
		return &gachaError{Kind: errorDatabase, Stage: "check_account", Cause: err}
	}
	if accountCount > 0 {
		return nil
	}
	var recordCount int64
	if err := s.db.Model(&models.GachaRecord{}).Where("uid = ?", uid).Limit(1).Count(&recordCount).Error; err != nil {
		return &gachaError{Kind: errorDatabase, Stage: "check_account_records", Cause: err}
	}
	if recordCount == 0 {
		return ErrAccountNotFound
	}
	return nil
}

func (s *Service) Records(query RecordQuery) (RecordPage, error) {
	if err := s.ensureAccount(query.UID); err != nil {
		return RecordPage{}, err
	}
	// Older versions isolated records by owner_key. Read one copy of every wish
	// ID across all owners so login changes cannot hide or duplicate local data.
	deduplicatedIDs := s.db.Model(&models.GachaRecord{}).
		Select("MIN(id)").Where("uid = ?", query.UID).Group("gacha_id")
	dbQuery := s.db.Model(&models.GachaRecord{}).
		Where("uid = ? AND id IN (?)", query.UID, deduplicatedIDs)
	if query.Pool != PoolAll {
		dbQuery = dbQuery.Where("gacha_type IN ?", poolTypes(query.Pool))
	}
	if query.Rank != 0 {
		dbQuery = dbQuery.Where("rank_type = ?", query.Rank)
	}
	if query.Keyword != "" {
		dbQuery = dbQuery.Where("instr(name, ?) > 0", query.Keyword)
	}
	var total int64
	if err := dbQuery.Count(&total).Error; err != nil {
		return RecordPage{}, &gachaError{Kind: errorDatabase, Stage: "count_records", Cause: err}
	}
	var list []models.GachaRecord
	if err := dbQuery.Order("wish_time_text DESC").Order("length(gacha_id) DESC").Order("gacha_id DESC").
		Offset((query.Page - 1) * query.PageSize).Limit(query.PageSize).Find(&list).Error; err != nil {
		return RecordPage{}, &gachaError{Kind: errorDatabase, Stage: "read_records", Cause: err}
	}
	for i := range list {
		if list[i].Count < 1 {
			list[i].Count = 1
		}
		if list[i].WishTimeText == "" {
			list[i].WishTimeText = recordTimeText(list[i])
		}
	}
	return RecordPage{List: list, Total: total, Page: query.Page, PageSize: query.PageSize}, nil
}

func validatePool(pool int) error {
	if pool == PoolAll {
		return nil
	}
	for _, candidate := range queryPools {
		if candidate == pool {
			return nil
		}
	}
	return fmt.Errorf("不支持的卡池类型：%d", pool)
}

func isDecimalID(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}
