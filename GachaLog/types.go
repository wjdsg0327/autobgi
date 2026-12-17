package GachaLog

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"auto-bgi/models"
)

const (
	PoolAll        = 0
	PoolBeginner   = 100
	PoolPermanent  = 200
	PoolCharacter  = 301
	PoolWeapon     = 302
	PoolChronicled = 500
)

var queryPools = []int{PoolBeginner, PoolPermanent, PoolCharacter, PoolWeapon, PoolChronicled}

var poolNames = map[int]string{
	PoolAll:        "全部",
	PoolBeginner:   "新手祈愿",
	PoolPermanent:  "常驻祈愿",
	PoolCharacter:  "角色活动祈愿",
	PoolWeapon:     "武器活动祈愿",
	PoolChronicled: "集录祈愿",
}

var (
	ErrInstallPathMissing = errors.New("未配置原神安装路径")
	ErrInstallPathInvalid = errors.New("原神安装路径不存在")
	ErrCacheNotFound      = errors.New("未找到原神祈愿缓存文件")
	ErrWishURLNotFound    = errors.New("缓存中未找到祈愿历史链接")
	ErrInvalidWishURL     = errors.New("祈愿历史链接无效或缺少 authkey")
	ErrNoWishData         = errors.New("当前链接没有可查询的抽卡记录")
	ErrAccountNotFound    = errors.New("未找到该 UID 的抽卡记录")
)

type SyncRequest struct {
	Source    string `json:"source" binding:"required"`
	URL       string `json:"url"`
	AccountID string `json:"account_id"`
	UID       string `json:"uid"`
	Region    string `json:"region"`
}

// BatchSyncItem 记录批量同步中单个角色的执行结果。
type BatchSyncItem struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	UID         string `json:"uid"`
	Nickname    string `json:"nickname"`
	Region      string `json:"region"`
	Success     bool   `json:"success"`
	Added       int    `json:"added"`
	Total       int64  `json:"total"`
	Partial     bool   `json:"partial"`
	ErrorCode   string `json:"error_code,omitempty"`
	Message     string `json:"message,omitempty"`
}

// BatchSyncResult 汇总全部目标角色的同步结果。
type BatchSyncResult struct {
	TotalTargets int             `json:"total_targets"`
	SuccessCount int             `json:"success_count"`
	FailedCount  int             `json:"failed_count"`
	Added        int             `json:"added"`
	Items        []BatchSyncItem `json:"items"`
}

type PoolSyncResult struct {
	Pool      int    `json:"pool"`
	PoolName  string `json:"pool_name"`
	Added     int    `json:"added"`
	Success   bool   `json:"success"`
	ErrorCode string `json:"error_code,omitempty"`
	Message   string `json:"message,omitempty"`
}

type SyncResult struct {
	UID      string           `json:"uid"`
	Region   string           `json:"region"`
	Added    int              `json:"added"`
	Total    int64            `json:"total"`
	Partial  bool             `json:"partial"`
	Pools    []PoolSyncResult `json:"pools"`
	SyncedAt time.Time        `json:"synced_at"`
}

type AccountDTO struct {
	UID           string    `json:"uid"`
	Region        string    `json:"region"`
	FirstSyncedAt time.Time `json:"first_synced_at"`
	LastSyncedAt  time.Time `json:"last_synced_at"`
	Total         int64     `json:"total"`
}

type PoolSummary struct {
	Pool                int     `json:"pool"`
	PoolName            string  `json:"pool_name"`
	Total               int     `json:"total"`
	FiveCount           int     `json:"five_count"`
	FourCount           int     `json:"four_count"`
	ThreeCount          int     `json:"three_count"`
	CurrentPity         *int    `json:"current_pity"`
	AverageFiveInterval float64 `json:"average_five_interval"`
	LastTime            *string `json:"last_time"`
}

type FiveStarEntry struct {
	GachaID        string `json:"gacha_id"`
	ItemID         string `json:"item_id"` // 祈愿物品 ID 用于关联望月缓存图标。
	Name           string `json:"name"`
	ItemType       string `json:"item_type"`
	RankType       int    `json:"rank_type"`
	GachaType      int    `json:"gacha_type"`
	Pool           int    `json:"pool"`
	PoolName       string `json:"pool_name"`
	Time           string `json:"time"`
	PullsSinceLast int    `json:"pulls_since_last"`
}

type Summary struct {
	UID                 string          `json:"uid"`
	Pool                int             `json:"pool"`
	PoolName            string          `json:"pool_name"`
	Total               int             `json:"total"`
	FiveCount           int             `json:"five_count"`
	FourCount           int             `json:"four_count"`
	ThreeCount          int             `json:"three_count"`
	CurrentPity         *int            `json:"current_pity"`
	AverageFiveInterval float64         `json:"average_five_interval"`
	FirstTime           *string         `json:"first_time"`
	LastTime            *string         `json:"last_time"`
	FiveStars           []FiveStarEntry `json:"five_stars"`
	Pools               []PoolSummary   `json:"pools"`
}

type RecordQuery struct {
	UID      string
	Pool     int
	Rank     int
	Keyword  string
	Page     int
	PageSize int
}

type RecordPage struct {
	List     []models.GachaRecord `json:"list"`
	Total    int64                `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"page_size"`
}

type apiRecord struct {
	UID       string `json:"uid"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Time      string `json:"time"`
	ItemID    string `json:"item_id"`
	ItemType  string `json:"item_type"`
	RankType  string `json:"rank_type"`
	GachaType string `json:"gacha_type"`
	Count     string `json:"count"`
	Lang      string `json:"lang"`
	// UIGFGachaType 兼容部分 UIGF 导出文件仅提供标准卡池字段的情况。
	UIGFGachaType string `json:"uigf_gacha_type"`
}

type apiResponse struct {
	RetCode int    `json:"retcode"`
	Message string `json:"message"`
	Data    struct {
		List   []apiRecord `json:"list"`
		Region string      `json:"region"`
	} `json:"data"`
}

func poolName(pool int) string {
	if name, ok := poolNames[pool]; ok {
		return name
	}
	return "未知卡池"
}

func normalizedPool(gachaType int) int {
	if gachaType == 400 {
		return PoolCharacter
	}
	return gachaType
}

func poolTypes(pool int) []int {
	if pool == PoolCharacter {
		return []int{301, 400}
	}
	if pool == PoolAll {
		return []int{100, 200, 301, 400, 302, 500}
	}
	return []int{pool}
}

func regionFromURL(u *url.URL) string {
	if region := u.Query().Get("region"); region != "" {
		return region
	}
	if strings.Contains(strings.ToLower(u.Host), "hoyoverse") || strings.Contains(strings.ToLower(u.Host), "-sg.") {
		return "overseas"
	}
	return "cn_gf01"
}
