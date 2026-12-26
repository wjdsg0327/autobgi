package moongazer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TodayArtifactSubstat 是今日胚子筛选的一项副词条条件。
type TodayArtifactSubstat struct {
	Key      string  `json:"key"`
	MinValue float64 `json:"minValue"`
}

// TodayArtifactOptions 保存账号范围和全部必须满足的副词条条件。
type TodayArtifactOptions struct {
	UID      int64                  `json:"uid"`
	Substats []TodayArtifactSubstat `json:"substats"`
}

// TodayArtifact 保存一件今日新增且通过筛选的五星圣遗物。
type TodayArtifact struct {
	UID                 int64                           `json:"uid"`
	Nickname            string                          `json:"nickname"`
	SetKey              string                          `json:"setKey"`
	SlotKey             string                          `json:"slotKey"`
	Rarity              int                             `json:"rarity"`
	Level               int                             `json:"level"`
	MainStat            string                          `json:"mainStat"`
	Substats            []RecommendationArtifactSubStat `json:"substats"`
	UnactivatedSubstats []RecommendationArtifactSubStat `json:"unactivatedSubstats,omitempty"`
}

// TodayArtifactResult 保存今日新增圣遗物总数及满足筛选条件的五星圣遗物。
type TodayArtifactResult struct {
	TotalNew int             `json:"totalNew"`
	Matched  []TodayArtifact `json:"matched"`
}

// goodTodayExport 只读取今日胚子比较与昵称展示所需的 GOOD 字段。
type goodTodayExport struct {
	Player struct {
		Nickname string `json:"nickname"`
	} `json:"gi_player"`
	Artifacts []struct {
		GIGUID              string                          `json:"gi_guid"`
		SetKey              string                          `json:"setKey"`
		SlotKey             string                          `json:"slotKey"`
		Rarity              int                             `json:"rarity"`
		Level               int                             `json:"level"`
		MainStatKey         string                          `json:"mainStatKey"`
		Substats            []RecommendationArtifactSubStat `json:"substats"`
		UnactivatedSubstats []RecommendationArtifactSubStat `json:"unactivatedSubstats"`
	} `json:"artifacts"`
}

var todayArtifactAllowedValues = map[string][]float64{
	"hp_": {4.1, 4.7, 5.3, 5.8}, "atk_": {4.1, 4.7, 5.3, 5.8}, "def_": {5.1, 5.8, 6.6, 7.3},
	"eleMas": {16, 19, 21, 23}, "enerRech_": {4.5, 5.2, 5.8, 6.5}, "critRate_": {2.7, 3.1, 3.5, 3.9}, "critDMG_": {5.4, 6.2, 7.0, 7.8},
}

// FormatTodayArtifactOptions 将今日胚子检测条件格式化为便于通知识别的中文摘要。
func FormatTodayArtifactOptions(options TodayArtifactOptions) string {
	account := "全部账号"
	if options.UID != 0 {
		account = "UID " + maskTodayArtifactUID(options.UID)
	}
	conditions := make([]string, 0, len(options.Substats))
	for _, item := range options.Substats {
		// 面板名称已标明百分比单位，摘要中将单位放在阈值后。
		name, percent := strings.CutSuffix(combatPanelStatName(item.Key), "%")
		if percent {
			conditions = append(conditions, fmt.Sprintf("%s ≥ %.1f%%", name, item.MinValue))
		} else {
			conditions = append(conditions, fmt.Sprintf("%s ≥ %g", name, item.MinValue))
		}
	}
	if len(conditions) == 0 {
		return account
	}
	return account + " · " + strings.Join(conditions, " 且 ")
}

// maskTodayArtifactUID 按账号通知规则隐藏 UID 前缀，仅保留末四位。
func maskTodayArtifactUID(uid int64) string {
	value := strconv.FormatInt(uid, 10)
	if len(value) <= 4 {
		return strings.Repeat("*", len(value))
	}
	return strings.Repeat("*", len(value)-4) + value[len(value)-4:]
}

// ValidateTodayArtifactOptions 校验非空、无重复且取值属于五星初始副词条档位的条件。
func ValidateTodayArtifactOptions(options TodayArtifactOptions) error {
	if options.UID < 0 {
		return errors.New("uid 不能为负数")
	}
	if len(options.Substats) == 0 {
		return errors.New("substats 至少需要一项")
	}
	seen := make(map[string]bool, len(options.Substats))
	for _, item := range options.Substats {
		values, ok := todayArtifactAllowedValues[item.Key]
		if !ok {
			return fmt.Errorf("不支持的副词条 key: %q", item.Key)
		}
		if seen[item.Key] {
			return fmt.Errorf("副词条 key 重复: %s", item.Key)
		}
		seen[item.Key] = true
		valid := false
		for _, value := range values {
			if item.MinValue == value {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("副词条 %s 的 minValue 不属于允许档位", item.Key)
		}
	}
	return nil
}

// ListAccounts 返回望月快照中有 UID 的账号及最新完整导出里的昵称。
func ListAccounts(ctx context.Context, configDB *sql.DB) ([]BotAccount, error) {
	dir, err := (&projectConfig{db: configDB}).configuredDir(ctx)
	if err != nil {
		return []BotAccount{}, err
	}
	store, err := Open(ctx, dir)
	if err != nil {
		return []BotAccount{}, err
	}
	defer store.Close()
	candidates, err := store.botAccounts(ctx)
	if err != nil {
		return nil, err
	}
	accounts := make([]BotAccount, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.UID > 0 {
			accounts = append(accounts, candidate.BotAccount)
		}
	}
	return accounts, nil
}

// DetectTodayArtifacts 对指定 UID（0 表示全部账号）按今日最早完整快照和最新完整快照求圣遗物差集。
func DetectTodayArtifacts(ctx context.Context, configDB *sql.DB, options TodayArtifactOptions, now time.Time) (TodayArtifactResult, error) {
	if err := ValidateTodayArtifactOptions(options); err != nil {
		return TodayArtifactResult{}, err
	}
	dir, err := (&projectConfig{db: configDB}).configuredDir(ctx)
	if err != nil {
		return TodayArtifactResult{}, err
	}
	store, err := Open(ctx, dir)
	if err != nil {
		return TodayArtifactResult{}, err
	}
	defer store.Close()
	snapshots, err := store.Snapshots(ctx)
	if err != nil {
		return TodayArtifactResult{}, err
	}
	start := time.Date(now.In(time.Local).Year(), now.In(time.Local).Month(), now.In(time.Local).Day(), 0, 0, 0, 0, time.Local).UnixMilli()
	type candidate struct {
		uid              int64
		nickname         string
		baseline, latest *Snapshot
	}
	byUID := map[int64]*candidate{}
	// Snapshots 已按采集时间倒序；首次遇到的 HasRaw 即当前 latest。
	for i := range snapshots {
		snap := &snapshots[i]
		if !snap.HasRaw || snap.UID == nil || *snap.UID <= 0 || (options.UID > 0 && *snap.UID != options.UID) {
			continue
		}
		entry := byUID[*snap.UID]
		if entry == nil {
			entry = &candidate{uid: *snap.UID, latest: snap}
			byUID[*snap.UID] = entry
		}
		if snap.TakenAt >= start && (entry.baseline == nil || snap.TakenAt < entry.baseline.TakenAt || (snap.TakenAt == entry.baseline.TakenAt && snap.ID < entry.baseline.ID)) {
			entry.baseline = snap
		}
	}
	result := TodayArtifactResult{Matched: []TodayArtifact{}}
	uids := make([]int64, 0, len(byUID))
	for uid := range byUID {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	for _, uid := range uids {
		entry := byUID[uid]
		if entry.baseline == nil || entry.baseline.ID == entry.latest.ID {
			continue
		}
		baselineRaw, err := store.Export(ctx, entry.baseline.ID)
		if err != nil {
			return TodayArtifactResult{}, err
		}
		latestRaw, err := store.Export(ctx, entry.latest.ID)
		if err != nil {
			return TodayArtifactResult{}, err
		}
		var baseline, latest goodTodayExport
		if err := json.Unmarshal(baselineRaw, &baseline); err != nil {
			return TodayArtifactResult{}, fmt.Errorf("解析望月基准快照失败：%w", err)
		}
		if err := json.Unmarshal(latestRaw, &latest); err != nil {
			return TodayArtifactResult{}, fmt.Errorf("解析望月最新快照失败：%w", err)
		}
		entry.nickname = strings.TrimSpace(latest.Player.Nickname)
		old := make(map[string]bool, len(baseline.Artifacts))
		for _, artifact := range baseline.Artifacts {
			if guid := strings.TrimSpace(artifact.GIGUID); guid != "" {
				old[guid] = true
			}
		}
		for _, artifact := range latest.Artifacts {
			guid := strings.TrimSpace(artifact.GIGUID)
			if guid == "" || old[guid] {
				continue
			}
			result.TotalNew++
			if artifact.Rarity == 5 && todayArtifactMatches(artifact.Substats, artifact.UnactivatedSubstats, options.Substats) {
				result.Matched = append(result.Matched, TodayArtifact{UID: uid, Nickname: entry.nickname, SetKey: artifact.SetKey, SlotKey: artifact.SlotKey, Rarity: artifact.Rarity, Level: artifact.Level, MainStat: artifact.MainStatKey, Substats: append([]RecommendationArtifactSubStat(nil), artifact.Substats...), UnactivatedSubstats: append([]RecommendationArtifactSubStat(nil), artifact.UnactivatedSubstats...)})
			}
		}
	}
	return result, nil
}

// todayArtifactMatches 要求已激活与待激活副词条合并后满足所有配置阈值。
func todayArtifactMatches(stats, unactivatedStats []RecommendationArtifactSubStat, conditions []TodayArtifactSubstat) bool {
	values := make(map[string]float64, len(stats))
	for _, group := range [][]RecommendationArtifactSubStat{stats, unactivatedStats} {
		for _, stat := range group {
			if value, ok := values[stat.Key]; !ok || stat.Value > value {
				values[stat.Key] = stat.Value
			}
		}
	}
	for _, condition := range conditions {
		value, ok := values[condition.Key]
		if !ok || value+0.05 < condition.MinValue {
			return false
		}
	}
	return true
}

// FormatTodayArtifact 将今日筛选结果格式化为中文通知文本。
func FormatTodayArtifact(artifact TodayArtifact) string {
	account := strings.TrimSpace(artifact.Nickname)
	if account == "" {
		account = "未记录昵称"
	}
	setName := RecommendationArtifactByKey(artifact.SetKey).Name
	if setName == "" {
		setName = artifact.SetKey
	}
	substats := make([]string, 0, len(artifact.Substats))
	for _, stat := range artifact.Substats {
		substats = append(substats, fmt.Sprintf("%s %.1f", combatPanelStatName(stat.Key), stat.Value))
	}
	for _, stat := range artifact.UnactivatedSubstats {
		substats = append(substats, fmt.Sprintf("%s %.1f（待激活）", combatPanelStatName(stat.Key), stat.Value))
	}
	return fmt.Sprintf("账号：%s（UID %s）\n圣遗物：%s·%s +%d\n主词条：%s\n副词条：%s", account, maskTodayArtifactUID(artifact.UID), setName, combatPanelRelicPosition(artifact.SlotKey), artifact.Level, combatPanelStatName(artifact.MainStat), strings.Join(substats, "、"))
}

// FormatTodayArtifactNotification 统一格式化今日胚子检测的命中和未命中通知。
func FormatTodayArtifactNotification(options TodayArtifactOptions, result TodayArtifactResult, mark string) string {
	conditionSummary := FormatTodayArtifactOptions(options)
	markLine := ""
	if trimmedMark := strings.TrimSpace(mark); trimmedMark != "" {
		markLine = "备注：" + trimmedMark + "\n"
	}
	if len(result.Matched) == 0 {
		return fmt.Sprintf("吾已收摄%d件圣遗物，然此间并无契合天命之遗物降世。\n%s检测条件：%s", result.TotalNew, markLine, conditionSummary)
	}
	messages := make([]string, 0, len(result.Matched))
	for _, artifact := range result.Matched {
		messages = append(messages, FormatTodayArtifact(artifact))
	}
	return "望月今日胚子检测\n" + markLine + "检测条件：" + conditionSummary + "\n\n" + strings.Join(messages, "\n\n")
}
