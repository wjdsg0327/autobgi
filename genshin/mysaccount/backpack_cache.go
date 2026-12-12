package mysaccount

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

const (
	// 背包缓存通过宿主存储，固定前缀后必须附加账户、UID 和区服。
	bagInfoCacheKey = "背包统计"
	// 十分钟内重复查询时直接返回数据库缓存，避免频繁请求米游社接口。
	bagInfoCacheTTL = 10 * time.Minute
)

// bagInfoCacheRecord 是写入 auto_bgi_value 字段的 JSON 数据结构。
type bagInfoCacheRecord struct {
	// 缓存附带身份，避免人工复制缓存值后误读其他角色。
	Selection     Selection              `json:"selection"`
	CachedAt      time.Time              `json:"cachedAt"`
	BagInfo       map[string][]ChildNode `json:"bagInfo"`
	MaterialCount map[string]int64       `json:"materialCount"`
	// AllCategories 标记缓存是否包含完整材料分类，旧缓存缺少养成道具图标所需节点。
	AllCategories bool `json:"allCategories"`
	// HasReportedQuantities 标记该缓存逐项记录了数量来源；旧缓存的零值无法区分。
	HasReportedQuantities bool `json:"hasReportedQuantities,omitempty"`
}

// ErrBagInfoCacheMissing 仅代表当前完整身份没有历史缓存，读取或解析失败不能当作空背包。
var ErrBagInfoCacheMissing = errors.New("此角色暂无本地背包缓存")

// BagInfoSnapshot 公开缓存内容与采集元信息，不包含凭据，也不承诺本次已经联网更新。
type BagInfoSnapshot struct {
	BagInfo               map[string][]ChildNode
	CachedAt              time.Time
	AllCategories         bool
	HasReportedQuantities bool
}

// ReadBagInfoSnapshot 仅读取完整身份对应的已有缓存，不访问米游社、不触发刷新或写入。
func ReadBagInfoSnapshot(selection Selection) (BagInfoSnapshot, error) {
	if err := ValidateSelection(selection); err != nil {
		return BagInfoSnapshot{}, err
	}
	bagInfoCacheStoreMu.RLock()
	load := bagInfoCacheLoad
	bagInfoCacheStoreMu.RUnlock()
	if load == nil {
		return BagInfoSnapshot{}, errors.New("本地背包缓存服务尚未就绪")
	}
	// 缓存键与保存时保持一致，旧公共缓存或其他角色缓存均不参与回退。
	key := bagInfoCacheKey + ":" + selection.AccountID + ":" + selection.UID + ":" + selection.Region
	value, err := load(key)
	if err != nil {
		return BagInfoSnapshot{}, errors.New("读取本地背包缓存失败，请稍后重试")
	}
	if value == "" {
		return BagInfoSnapshot{}, ErrBagInfoCacheMissing
	}
	var record bagInfoCacheRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return BagInfoSnapshot{}, errors.New("本地背包缓存格式损坏，无法检查材料数量")
	}
	if record.Selection != selection {
		return BagInfoSnapshot{}, errors.New("本地背包缓存的账户或角色不匹配，已拒绝读取")
	}
	if record.BagInfo == nil || record.MaterialCount == nil {
		return BagInfoSnapshot{}, errors.New("本地背包缓存结构不完整，无法检查材料数量")
	}
	return record.snapshot(), nil
}

// snapshot 保持材料、时间和分类标识来自同一次采集，避免刷新后再次读取不同版本。
func (record bagInfoCacheRecord) snapshot() BagInfoSnapshot {
	return BagInfoSnapshot{
		BagInfo: record.BagInfo, CachedAt: record.CachedAt,
		AllCategories: record.AllCategories, HasReportedQuantities: record.HasReportedQuantities,
	}
}

// 使用函数类型注入数据库读写能力，避免 config 与 models 包互相导入。
type bagInfoCacheLoadFunc func(key string) (string, error)
type bagInfoCacheSaveFunc func(key, value string) error
type bagInfoFetchFunc func() (map[string][]ChildNode, map[string]int64, error)

var (
	// 保护缓存读写函数的注册和读取。
	bagInfoCacheStoreMu sync.RWMutex
	bagInfoCacheLoad    bagInfoCacheLoadFunc
	bagInfoCacheSave    bagInfoCacheSaveFunc
	// 同时仅允许一次联网刷新，等待中的页面请求可因关闭或切换而取消。
	bagInfoRefreshSlot = make(chan struct{}, 1)
)

// RegisterBagInfoCacheStore 注册 autoBgi_config 表的缓存读写函数。
// 采用注册方式可以让 GetBagInfo 使用数据库，同时避免 config 与 models 循环依赖。
func RegisterBagInfoCacheStore(load bagInfoCacheLoadFunc, save bagInfoCacheSaveFunc) {
	bagInfoCacheStoreMu.Lock()
	defer bagInfoCacheStoreMu.Unlock()
	bagInfoCacheLoad = load
	bagInfoCacheSave = save
}

// GetBagInfoWithCache 仅接受完整身份，刷新失败时携带错误返回同角色旧缓存。
func GetBagInfoWithCache(identity Identity, fetch bagInfoFetchFunc, now func() time.Time) (map[string][]ChildNode, map[string]int64, error) {
	record, err := getBagInfoWithCache(context.Background(), identity, fetch, now, false, false)
	return record.BagInfo, record.MaterialCount, err
}

// GetReportedBagInfo 保留完整分类，自动化数量表仅包含本角色接口明确报告的材料。
func GetReportedBagInfo(identity Identity, forceRefresh bool) (map[string][]ChildNode, map[string]int64, error) {
	record, err := getBagInfoWithCache(context.Background(), identity, func() (map[string][]ChildNode, map[string]int64, error) {
		return FetchBackpack(identity)
	}, time.Now, true, forceRefresh)
	if err != nil {
		return nil, nil, err
	}
	return record.BagInfo, backpackMaterialCounts(record.BagInfo, true), nil
}

// getBagInfoWithCache 返回数量及其真实采集时间，普通背包和溢出检查共享缓存与并发控制。
func getBagInfoWithCache(ctx context.Context, identity Identity, fetch bagInfoFetchFunc, now func() time.Time, requireReported, forceRefresh bool) (bagInfoCacheRecord, error) {
	if err := ValidateSelection(identity.Selection); err != nil {
		return bagInfoCacheRecord{}, err
	}
	// 缓存键包含完整身份，旧公共缓存永不自动归属给新默认账户。
	key := bagInfoCacheKey + ":" + identity.AccountID + ":" + identity.UID + ":" + identity.Region
	// 自动加载可复用十分钟内的缓存，用户主动刷新时记录请求时间，跳过已有库存。
	requestedAt := now()
	stale, staleOK := loadBagInfoCache(key, identity.Selection)
	if !forceRefresh && staleOK && isBagInfoCacheFresh(stale, requestedAt, requireReported) {
		return stale, nil
	}

	// 排队或刚获得执行机会时检查取消，避免已离开页面仍发起联网请求。
	select {
	case bagInfoRefreshSlot <- struct{}{}:
		defer func() { <-bagInfoRefreshSlot }()
	case <-ctx.Done():
		return stale, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return stale, err
	}

	// 在等待锁的过程中若同一角色已完成刷新，并发请求共享这次新库存。
	if latest, ok := loadBagInfoCache(key, identity.Selection); ok {
		// 系统时钟粒度可能让上一次缓存与本次点击同刻，使用两次读到的版本区分。
		refreshedWhileWaiting := latest.CachedAt.After(requestedAt) ||
			(latest.CachedAt.Equal(requestedAt) && (!staleOK || !latest.CachedAt.Equal(stale.CachedAt)))
		stale, staleOK = latest, true
		if (!forceRefresh || refreshedWhileWaiting) && isBagInfoCacheFresh(latest, now(), requireReported) {
			return latest, nil
		}
	}

	bagInfo, materialCount, err := fetch()
	if err == nil && bagInfo != nil && materialCount != nil {
		// 只有两个返回结果都有效时才覆盖缓存，避免把失败结果写入数据库。
		record := bagInfoCacheRecord{
			Selection:             identity.Selection,
			CachedAt:              now(),
			BagInfo:               bagInfo,
			MaterialCount:         materialCount,
			AllCategories:         true,
			HasReportedQuantities: true,
		}
		saveBagInfoCache(key, record)
		return record, nil
	}

	if staleOK {
		// 米游社暂时不可用时优先保证功能可用，返回最近一次可解析的过期数据。
		warnBagInfoCache("米游社背包请求失败，返回数据库中的过期缓存")
		return stale, err
	}
	return bagInfoCacheRecord{}, err
}

func loadBagInfoCache(key string, selection Selection) (bagInfoCacheRecord, bool) {
	// 在锁内仅复制函数指针，实际数据库查询在锁外执行，避免长时间占用注册锁。
	bagInfoCacheStoreMu.RLock()
	load := bagInfoCacheLoad
	bagInfoCacheStoreMu.RUnlock()
	if load == nil {
		return bagInfoCacheRecord{}, false
	}

	value, err := load(key)
	if err != nil {
		warnBagInfoCache("读取背包缓存失败: %v", err)
		return bagInfoCacheRecord{}, false
	}
	if value == "" {
		return bagInfoCacheRecord{}, false
	}

	var record bagInfoCacheRecord
	if err = json.Unmarshal([]byte(value), &record); err != nil {
		warnBagInfoCache("解析背包缓存失败: %v", err)
		return bagInfoCacheRecord{}, false
	}
	if record.Selection != selection || record.BagInfo == nil || record.MaterialCount == nil {
		warnBagInfoCache("背包缓存数据不完整")
		return bagInfoCacheRecord{}, false
	}
	// 旧版本缓存只保存五个采集类分类，交给上层触发重新请求以补齐养成道具和食物图标。
	// 这里仍保留缓存有效性，米游社暂时不可用时可以回退到旧数据，避免原神背包整页无数据。
	if !record.AllCategories {
		warnBagInfoCache("背包缓存缺少完整分类，准备重新同步")
	}
	return record, true
}

func saveBagInfoCache(key string, record bagInfoCacheRecord) {
	// 数据库尚未初始化或未注册缓存函数时，跳过持久化并直接使用远程结果。
	bagInfoCacheStoreMu.RLock()
	save := bagInfoCacheSave
	bagInfoCacheStoreMu.RUnlock()
	if save == nil {
		return
	}

	data, err := json.Marshal(record)
	if err != nil {
		warnBagInfoCache("序列化背包缓存失败: %v", err)
		return
	}
	if err = save(key, string(data)); err != nil {
		warnBagInfoCache("保存背包缓存失败: %v", err)
	}
}

func isBagInfoCacheFresh(record bagInfoCacheRecord, now time.Time, requireReported bool) bool {
	// 旧缓存仍可用于普通背包页面；自动化需要区分未知数量时重新同步。
	if !record.AllCategories || (requireReported && !record.HasReportedQuantities) {
		return false
	}
	// 零时间或未来时间视为无效，避免异常时间戳导致缓存长期不刷新。
	if record.CachedAt.IsZero() || record.CachedAt.After(now) {
		return false
	}
	return now.Sub(record.CachedAt) < bagInfoCacheTTL
}

// 缓存日志通过宿主注册，原神模块不依赖根日志包。
var cacheWarning = func(string, ...interface{}) {}

// RegisterBagInfoWarning 必须在启动后台任务前调用。
func RegisterBagInfoWarning(warn func(string, ...interface{})) {
	if warn != nil {
		cacheWarning = warn
	}
}

func warnBagInfoCache(format string, args ...interface{}) { cacheWarning(format, args...) }
