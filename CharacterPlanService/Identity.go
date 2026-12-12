package CharacterPlanService

import (
	"auto-bgi/JsScript/BagScan"
	"auto-bgi/Mihoyo"
	"auto-bgi/config"
	"auto-bgi/models"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// panelIdentity 只公开面板索引，不把原始面板或凭据复制到账号列表。
type panelIdentity struct {
	UID       string    `json:"uid"`
	Region    string    `json:"region"`
	Nickname  string    `json:"nickname"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// bagSnapshot 在一次计算内固定库存及扫描时间，所有计划共享同一份快照。
type bagSnapshot struct {
	Account   string
	UpdatedAt string
	Counts    map[string]int64
}

// boundCharacterCache 必须完整匹配 UID 和区服，禁止缺失身份时使用最近更新的其他账号。
func boundCharacterCache(uid, region string) (models.MysCharacterPanelCache, error) {
	var cache models.MysCharacterPanelCache
	if models.DB == nil {
		return cache, fmt.Errorf("数据库未初始化")
	}
	if strings.TrimSpace(uid) == "" || strings.TrimSpace(region) == "" {
		return cache, fmt.Errorf("请先绑定面板 UID 与区服，旧计划需要编辑后重新保存")
	}
	err := models.DB.Where("uid = ? AND region = ?", uid, region).First(&cache).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cache, fmt.Errorf("绑定账号 %s / %s 暂无面板缓存，请先联网更新该账号", uid, region)
	}
	return cache, err
}

// panelFromBoundCache 仅解析培养所需字段，复用精确缓存身份并避免触发联网或评分。
func panelFromBoundCache(cache models.MysCharacterPanelCache) (*Mihoyo.CharacterInfoResult, error) {
	var raw struct {
		Data struct {
			List []struct {
				Base   Mihoyo.GenshinAvatar        `json:"base"`
				Skills []Mihoyo.GenshinAvatarSkill `json:"skills"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(cache.RawData), &raw); err != nil {
		return nil, fmt.Errorf("解析绑定账号面板失败: %w", err)
	}
	result := &Mihoyo.CharacterInfoResult{
		Role: Mihoyo.GameRole{GameUID: cache.UID, Region: cache.Region}, UpdatedAt: cache.UpdatedAt,
		Avatars: make([]Mihoyo.GenshinAvatar, 0, len(raw.Data.List)),
	}
	for _, item := range raw.Data.List {
		avatar := item.Base
		avatar.Skills = item.Skills
		result.Avatars = append(result.Avatars, avatar)
	}
	return result, nil
}

// readBagSnapshot 读取显式扫描账户及其时间，无有效扫描时不会返回全零库存。
func readBagSnapshot(account *string) (bagSnapshot, error) {
	if account == nil {
		return bagSnapshot{}, fmt.Errorf("请先绑定背包扫描账户")
	}
	records, err := BagScan.LatestAccount(config.Cfg.BetterGIAddress, *account)
	if err != nil {
		return bagSnapshot{}, err
	}
	counts, err := latestBagMaterialCountsFromRecords(records)
	if err != nil {
		return bagSnapshot{}, err
	}
	updatedAt := ""
	latest := time.Time{}
	for _, record := range records {
		if parsed := parseBagRecordTime(record.Data); parsed.After(latest) {
			latest, updatedAt = parsed, record.Data
		}
	}
	return bagSnapshot{Account: *account, UpdatedAt: updatedAt, Counts: counts}, nil
}

// Context 列出可选身份和扫描时间，并返回明确选中的角色缓存，读取过程不访问米游社。
func Context(c *gin.Context) {
	var caches []models.MysCharacterPanelCache
	if err := models.DB.Select("id", "uid", "region", "role_json", "updated_at").Order("updated_at desc").Find(&caches).Error; err != nil {
		planHTTPError(c, err)
		return
	}
	panels := make([]panelIdentity, 0, len(caches))
	for _, cache := range caches {
		var role Mihoyo.GameRole
		_ = json.Unmarshal([]byte(cache.RoleJSON), &role)
		panels = append(panels, panelIdentity{UID: cache.UID, Region: cache.Region, Nickname: role.Nickname, UpdatedAt: cache.UpdatedAt})
	}
	accounts, bagError := BagScan.Accounts(config.Cfg.BetterGIAddress)
	if accounts == nil {
		accounts = []BagScan.Account{}
	}
	bagTimes := map[string]string{}
	bagErrors := map[string]string{}
	for _, account := range accounts {
		value := account.Account
		snapshot, err := readBagSnapshot(&value)
		if err != nil {
			bagErrors[value] = err.Error()
		} else {
			bagTimes[value] = snapshot.UpdatedAt
		}
	}
	uid, region := strings.TrimSpace(c.Query("uid")), strings.TrimSpace(c.Query("region"))
	// 无显式选择时只使用账户管理默认角色，禁止借用任意缓存。
	if uid == "" && region == "" {
		if current, ok := config.CurrentGameRole(); ok {
			uid, region = current.GameId, current.Region
		}
	}
	characters := []characterOption{}
	panelError := ""
	// 默认缺失时给出设置入口，默认角色无缓存则交由精确缓存查询提示。
	if uid == "" && region == "" {
		panelError = "请先在米游社账户管理设置默认账户及原神角色"
	}
	if uid != "" || region != "" {
		cache, err := boundCharacterCache(uid, region)
		if err == nil {
			characters, err = buildCharacterOptionsFromCache(cache)
		}
		if err != nil {
			panelError = err.Error()
		}
	}
	errorText := ""
	if bagError != nil {
		errorText = bagError.Error()
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{
		"panels": panels, "bagAccounts": accounts, "bagTimes": bagTimes, "bagErrors": bagErrors,
		"bagError": errorText, "characters": characters, "uid": uid, "region": region, "panelError": panelError,
	}})
}
