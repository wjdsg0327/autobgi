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

// TodayArtifactResult 按五星统计通知件数，另保留全星级计数和仅供日志使用的脱敏摘要。
type TodayArtifactResult struct {
	TotalNew    int             `json:"totalNew"`
	TotalNewAll int             `json:"totalNewAll,omitempty"`
	Matched     []TodayArtifact `json:"matched"`
	Diagnostics []string        `json:"-"`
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

// todayArtifactDayStart 按本地时间凌晨四点切换游戏日。
func todayArtifactDayStart(now time.Time) time.Time {
	localNow := now.In(time.Local)
	start := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 4, 0, 0, 0, time.Local)
	if localNow.Before(start) {
		start = start.AddDate(0, 0, -1)
	}
	return start
}

// loadValidTodayExport 跳过已清理的原文和完全缺少 GUID 的非空导入背包。
func loadValidTodayExport(ctx context.Context, store *Store, id int64) (goodTodayExport, bool, error) {
	raw, err := store.Export(ctx, id)
	if err != nil || raw == nil {
		return goodTodayExport{}, false, err
	}
	var export goodTodayExport
	if err := json.Unmarshal(raw, &export); err != nil {
		return goodTodayExport{}, false, fmt.Errorf("解析望月快照(id=%d)失败：%w", id, err)
	}
	// 空背包可作为基准；非空背包至少需要一个可比较的标识。
	if len(export.Artifacts) == 0 {
		return export, true, nil
	}
	for _, artifact := range export.Artifacts {
		if strings.TrimSpace(artifact.GIGUID) != "" {
			return export, true, nil
		}
	}
	return goodTodayExport{}, false, nil
}

// DetectTodayArtifacts 按账号比较切日前最近有效快照与今日最新有效快照。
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
	startMs := todayArtifactDayStart(now).UnixMilli()
	byUID := make(map[int64][]*Snapshot)
	// 分组时保留采集时间、快照 ID 双重倒序。
	for i := range snapshots {
		snap := &snapshots[i]
		if !snap.HasRaw || snap.UID == nil || *snap.UID <= 0 || (options.UID > 0 && *snap.UID != options.UID) {
			continue
		}
		byUID[*snap.UID] = append(byUID[*snap.UID], snap)
	}
	result := TodayArtifactResult{Matched: []TodayArtifact{}}
	uids := make([]int64, 0, len(byUID))
	for uid := range byUID {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	// 仅在诊断中展示本地时间和脱敏账号。
	formatTime := func(s *Snapshot) string { return time.UnixMilli(s.TakenAt).Local().Format("2006-01-02 15:04:05") }
	for _, uid := range uids {
		masked := maskTodayArtifactUID(uid)
		snaps := byUID[uid]
		cut := sort.Search(len(snaps), func(i int) bool { return snaps[i].TakenAt < startMs })
		// 今日从新到旧取第一份有效导出，历史快照不能充当最新快照。
		var latestSnap, baselineSnap *Snapshot
		var latest, baseline goodTodayExport
		for _, snap := range snaps[:cut] {
			export, ok, err := loadValidTodayExport(ctx, store, snap.ID)
			if err != nil {
				return TodayArtifactResult{}, err
			}
			if ok {
				latestSnap, latest = snap, export
				break
			}
		}
		if latestSnap == nil {
			result.Diagnostics = append(result.Diagnostics, fmt.Sprintf("UID %s：今日(04:00起)无有效完整快照，跳过", masked))
			continue
		}
		// 优先使用切日前最近的有效快照，保留今日首次同步已包含的新增件。
		for _, snap := range snaps[cut:] {
			export, ok, err := loadValidTodayExport(ctx, store, snap.ID)
			if err != nil {
				return TodayArtifactResult{}, err
			}
			if ok {
				baselineSnap, baseline = snap, export
				break
			}
		}
		// 无历史基准时从今日最早快照回退，最新快照及其之后的记录已检查过。
		for i := cut - 1; baselineSnap == nil && i >= 0; i-- {
			snap := snaps[i]
			if snap.ID == latestSnap.ID {
				break
			}
			export, ok, err := loadValidTodayExport(ctx, store, snap.ID)
			if err != nil {
				return TodayArtifactResult{}, err
			}
			if ok {
				baselineSnap, baseline = snap, export
			}
		}
		if baselineSnap == nil {
			result.Diagnostics = append(result.Diagnostics, fmt.Sprintf("UID %s：仅有单份今日快照(id=%d, at=%s)且无历史基准快照，跳过", masked, latestSnap.ID, formatTime(latestSnap)))
			continue
		}
		// 以非空 GUID 求差集，全星级数量仅用于诊断。
		nickname := strings.TrimSpace(latest.Player.Nickname)
		accountNew5, accountNewAll, accountMatched := 0, 0, 0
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
			accountNewAll++
			result.TotalNewAll++
			if artifact.Rarity != 5 {
				continue
			}
			// 五星件数包含未命中的圣遗物，命中项保留待激活词条。
			accountNew5++
			result.TotalNew++
			if todayArtifactMatches(artifact.Substats, artifact.UnactivatedSubstats, options.Substats) {
				result.Matched = append(result.Matched, TodayArtifact{
					UID: uid, Nickname: nickname, SetKey: artifact.SetKey, SlotKey: artifact.SlotKey,
					Rarity: artifact.Rarity, Level: artifact.Level, MainStat: artifact.MainStatKey,
					Substats:            append([]RecommendationArtifactSubStat(nil), artifact.Substats...),
					UnactivatedSubstats: append([]RecommendationArtifactSubStat(nil), artifact.UnactivatedSubstats...),
				})
				accountMatched++
			}
		}
		result.Diagnostics = append(result.Diagnostics, fmt.Sprintf("UID %s：baseline(id=%d, at=%s) -> latest(id=%d, at=%s)，新增五星=%d，全部新增=%d，命中=%d",
			masked, baselineSnap.ID, formatTime(baselineSnap), latestSnap.ID, formatTime(latestSnap), accountNew5, accountNewAll, accountMatched))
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
		return fmt.Sprintf("吾已收摄%d件五星圣遗物，然此间并无契合天命之遗物降世。\n%s检测条件：%s", result.TotalNew, markLine, conditionSummary)
	}
	messages := make([]string, 0, len(result.Matched))
	for _, artifact := range result.Matched {
		messages = append(messages, FormatTodayArtifact(artifact))
	}
	return "望月今日胚子检测\n" + markLine + "检测条件：" + conditionSummary + "\n\n" + strings.Join(messages, "\n\n")
}
