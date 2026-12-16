package bgiStatus

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/genshin/domainsettings"

	"github.com/gin-gonic/gin"
)

// BgiResinKindBools 描述新版 BetterGI 树脂配置中的可用树脂开关。
type BgiResinKindBools struct {
	Condensed bool `json:"condensed"`
	Original  bool `json:"original"`
	Transient bool `json:"transient"`
	Fragile   bool `json:"fragile"`
}

// BgiResinKindCounts 描述新版 BetterGI 按树脂分别指定时的领奖次数。
type BgiResinKindCounts struct {
	Condensed    int `json:"condensed"`
	Original     int `json:"original"`
	Transient    int `json:"transient"`
	Fragile      int `json:"fragile"`
	OriginalBase int `json:"originalBase"`
	Original20   int `json:"original20"`
	Original40   int `json:"original40"`
}

// BgiResinUsage 是网页统一使用的树脂配置结构，兼容 BetterGI 新旧版本。
type BgiResinUsage struct {
	Mode         string             `json:"mode"`
	RunCount     int                `json:"runCount"`
	Allowed      BgiResinKindBools  `json:"allowed"`
	Counts       BgiResinKindCounts `json:"counts"`
	OriginalTier string             `json:"originalTier"`
	Priority     []string           `json:"priority"`
}

// BgiAutoFightSettings 暴露自动秘境一条龙使用的全局战斗策略。
type BgiAutoFightSettings struct {
	StrategyName string `json:"strategyName"`
}

// BgiAutoDomainSettings 描述自动秘境独立任务的基础设置。
type BgiAutoDomainSettings struct {
	ResinUsage               BgiResinUsage `json:"resinUsage"`
	FightEndDelay            float64       `json:"fightEndDelay"`
	ShortMovement            bool          `json:"shortMovement"`
	WalkToF                  bool          `json:"walkToF"`
	LeftRightMoveTimes       int           `json:"leftRightMoveTimes"`
	AutoEat                  bool          `json:"autoEat"`
	PartyName                string        `json:"partyName"`
	DomainName               string        `json:"domainName"`
	AutoArtifactSalvage      bool          `json:"autoArtifactSalvage"`
	SundaySelectedValue      string        `json:"sundaySelectedValue"`
	ReviveRetryCount         int           `json:"reviveRetryCount"`
	RewardRecognitionEnabled bool          `json:"rewardRecognitionEnabled"`
	// 培养设置和材料目标支持增量保存，旧客户端省略字段时保留磁盘上的值。
	TrainingGuideCalculateRunsEnabled        *bool                       `json:"trainingGuideCalculateRunsEnabled,omitempty"`
	TrainingGuideRunPreference               *int                        `json:"trainingGuideRunPreference,omitempty"`
	TrainingGuideCraftingBonusReservePercent *int                        `json:"trainingGuideCraftingBonusReservePercent,omitempty"`
	TrainingGuideRewardRecognitionEnabled    *bool                       `json:"trainingGuideRewardRecognitionEnabled,omitempty"`
	TrainingGuideRewardFailureBudgetEnabled  *bool                       `json:"trainingGuideRewardFailureBudgetEnabled,omitempty"`
	TrainingGuideDiagnosticsEnabled          *bool                       `json:"trainingGuideDiagnosticsEnabled,omitempty"`
	TrainingGuideLowARAdaptationEnabled      *bool                       `json:"trainingGuideLowARAdaptationEnabled,omitempty"`
	TrainingGuideFallbackDomainName          *string                     `json:"trainingGuideFallbackDomainName,omitempty"`
	TrainingGuideFallbackSundaySelectedValue *string                     `json:"trainingGuideFallbackSundaySelectedValue,omitempty"`
	TargetItems                              []domainsettings.TargetItem `json:"targetItems,omitzero"`
}

// BgiAutoBossSettings 描述自动首领讨伐独立任务的全局设置。
type BgiAutoBossSettings struct {
	ResinUsage                   BgiResinUsage `json:"resinUsage"`
	BossName                     string        `json:"bossName"`
	StrategyName                 string        `json:"strategyName"`
	TeamName                     string        `json:"teamName"`
	SpecifyRunCount              bool          `json:"specifyRunCount"`
	RunCount                     int           `json:"runCount"`
	UseTransientResin            bool          `json:"useTransientResin"`
	UseFragileResin              bool          `json:"useFragileResin"`
	ReviveRetryCount             int           `json:"reviveRetryCount"`
	ReturnToStatueAfterEachRound bool          `json:"returnToStatueAfterEachRound"`
	RewardRecognitionEnabled     bool          `json:"rewardRecognitionEnabled"`
	Timeout                      int           `json:"timeout"`
}

// BgiStygianSettings 描述自动幽境危战独立任务的全局设置。
type BgiStygianSettings struct {
	ResinUsage          BgiResinUsage `json:"resinUsage"`
	StrategyName        string        `json:"strategyName"`
	BossNum             int           `json:"bossNum"`
	AutoArtifactSalvage bool          `json:"autoArtifactSalvage"`
	FightTeamName       string        `json:"fightTeamName"`
}

// BgiLeyLineSettings 描述自动地脉花独立任务的全局设置。
type BgiLeyLineSettings struct {
	ResinUsage                  BgiResinUsage `json:"resinUsage"`
	LeyLineOutcropType          string        `json:"leyLineOutcropType"`
	Country                     string        `json:"country"`
	OpenModeCountMin            bool          `json:"openModeCountMin"`
	Count                       int           `json:"count"`
	Team                        string        `json:"team"`
	FriendshipTeam              string        `json:"friendshipTeam"`
	Timeout                     int           `json:"timeout"`
	IsGoToSynthesizer           bool          `json:"isGoToSynthesizer"`
	ScanDropsAfterRewardEnabled bool          `json:"scanDropsAfterRewardEnabled"`
	ScanDropsAfterRewardSeconds int           `json:"scanDropsAfterRewardSeconds"`
}

// BgiArtifactSalvageSettings 暴露全局圣遗物分解最高星级。
type BgiArtifactSalvageSettings struct {
	MaxArtifactStar string `json:"maxArtifactStar"`
}

// BgiTaskSettings 是网页编辑的独立任务全局设置集合。
type BgiTaskSettings struct {
	AutoFight       BgiAutoFightSettings       `json:"autoFight"`
	AutoDomain      BgiAutoDomainSettings      `json:"autoDomain"`
	AutoBoss        BgiAutoBossSettings        `json:"autoBoss"`
	AutoStygian     BgiStygianSettings         `json:"autoStygianOnslaught"`
	AutoLeyLine     BgiLeyLineSettings         `json:"autoLeyLineOutcrop"`
	ArtifactSalvage BgiArtifactSalvageSettings `json:"artifactSalvage"`
}

// BgiTaskSettingsRevision 携带文件版本，供前端避免覆盖 BetterGI 外部修改。
type BgiTaskSettingsRevision struct {
	Settings   BgiTaskSettings `json:"settings"`
	Revision   string          `json:"revision"`
	ModifiedAt string          `json:"modifiedAt"`
}

// taskSettingsRequest 是全局任务设置保存请求。
type taskSettingsRequest struct {
	Settings BgiTaskSettings `json:"settings"`
	Revision string          `json:"revision"`
	Force    bool            `json:"force"`
}

var taskSettingsWriteMu sync.Mutex

// taskSettingsUserDir 返回当前 BetterGI 的 User 目录。
func taskSettingsUserDir() (string, error) {
	return bgipath.ResolveBetterGIUserDir(strings.TrimSpace(config.Cfg.BetterGIAddress))
}

// taskSettingsConfigPath 优先使用 BetterGI 当前存在的文件名，兼容大小写不同的旧安装。
func taskSettingsConfigPath() (string, error) {
	userDir, err := taskSettingsUserDir()
	if err != nil {
		return "", err
	}
	lower := filepath.Join(userDir, "config.json")
	if _, err := os.Stat(lower); err == nil {
		return lower, nil
	}
	upper := filepath.Join(userDir, "Config.json")
	if _, err := os.Stat(upper); err == nil {
		return upper, nil
	}
	return lower, nil
}

// defaultBgiResinUsage 返回不同独立任务的兼容默认树脂规则。
func defaultBgiResinUsage(kind string) BgiResinUsage {
	usage := BgiResinUsage{
		Mode:         "Exhaust",
		RunCount:     1,
		Allowed:      BgiResinKindBools{Condensed: true, Original: true},
		OriginalTier: "Default",
		Priority:     []string{"浓缩树脂", "原粹树脂"},
	}
	if kind == "boss" {
		usage.Allowed = BgiResinKindBools{Original: true}
	}
	if kind == "leyline" {
		usage.Mode = "RunCount"
		usage.RunCount = 6
	}
	return usage
}

// normalizeBgiResinUsage 补齐缺省值并限制树脂次数，避免旧配置产生非法请求。
func normalizeBgiResinUsage(usage BgiResinUsage, kind string) BgiResinUsage {
	defaultUsage := defaultBgiResinUsage(kind)
	if usage.Mode == "" {
		usage.Mode = defaultUsage.Mode
	}
	if usage.RunCount == 0 {
		usage.RunCount = defaultUsage.RunCount
	}
	if usage.OriginalTier == "" {
		usage.OriginalTier = defaultUsage.OriginalTier
	}
	if len(usage.Priority) == 0 {
		usage.Priority = append([]string{}, defaultUsage.Priority...)
	}
	if usage.Mode != "Exhaust" && usage.Mode != "RunCount" && usage.Mode != "PerType" {
		usage.Mode = defaultUsage.Mode
	}
	// BetterGI 原生配置中秘境类任务只有耗尽或按树脂指定，地脉花只有耗尽或指定次数。
	if (kind == "domain" || kind == "stygian") && usage.Mode == "RunCount" {
		usage.Mode = defaultUsage.Mode
	}
	if kind == "leyline" && usage.Mode == "PerType" {
		usage.Mode = defaultUsage.Mode
	}
	for _, value := range []*int{&usage.Counts.Condensed, &usage.Counts.Original, &usage.Counts.Transient, &usage.Counts.Fragile} {
		if *value < 0 {
			*value = 0
		}
	}
	for _, value := range []*int{&usage.Counts.OriginalBase, &usage.Counts.Original20, &usage.Counts.Original40} {
		if *value < 0 {
			*value = 0
		}
	}
	if usage.RunCount < 1 {
		usage.RunCount = 1
	}
	return usage
}

// rawObject 将 JSON 节点解析为可增量更新的对象，同时保留未知字段。
func rawObject(root map[string]json.RawMessage, key string) (map[string]json.RawMessage, error) {
	raw, ok := root[key]
	if !ok || string(raw) == "null" || len(raw) == 0 {
		return nil, nil
	}
	object := make(map[string]json.RawMessage)
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", key, err)
	}
	return object, nil
}

// readLegacyResinAllowed 从旧版 resinPriorityList 读取可用树脂，避免保存其他设置时改变旧配置。
func readLegacyResinAllowed(object map[string]json.RawMessage, fallback BgiResinKindBools) BgiResinKindBools {
	var priority []string
	raw, ok := object["resinPriorityList"]
	if !ok || json.Unmarshal(raw, &priority) != nil {
		return fallback
	}
	allowed := BgiResinKindBools{}
	for _, item := range priority {
		switch strings.TrimSpace(item) {
		case "浓缩树脂":
			allowed.Condensed = true
		case "原粹树脂":
			allowed.Original = true
		case "原粹树脂20", "原粹树脂40":
			allowed.Original = true
		case "须臾树脂":
			allowed.Transient = true
		case "脆弱树脂":
			allowed.Fragile = true
		}
	}
	return allowed
}

// readBgiResinUsage 优先读取新版 resinUsage，缺失时从旧字段迁移。
func readBgiResinUsage(object map[string]json.RawMessage, kind string) BgiResinUsage {
	usage := defaultBgiResinUsage(kind)
	if raw, ok := object["resinUsage"]; ok && string(raw) != "null" {
		if json.Unmarshal(raw, &usage) == nil {
			return normalizeBgiResinUsage(usage, kind)
		}
	}
	readBool := func(key string, fallback bool) bool {
		var value bool
		if raw, ok := object[key]; ok && json.Unmarshal(raw, &value) == nil {
			return value
		}
		return fallback
	}
	readInt := func(key string, fallback int) int {
		var value int
		if raw, ok := object[key]; ok && json.Unmarshal(raw, &value) == nil {
			return value
		}
		return fallback
	}
	switch kind {
	case "domain":
		usage.Mode = "Exhaust"
		if readBool("specifyResinUse", false) {
			usage.Mode = "PerType"
		}
		usage.Counts = BgiResinKindCounts{
			OriginalBase: readInt("originalResinUseCount", 0), Original20: readInt("originalResin20UseCount", 0), Original40: readInt("originalResin40UseCount", 0),
			Condensed: readInt("condensedResinUseCount", 0), Transient: readInt("transientResinUseCount", 0), Fragile: readInt("fragileResinUseCount", 0),
		}
		usage.Counts.Original = usage.Counts.OriginalBase + usage.Counts.Original20 + usage.Counts.Original40
		usage.OriginalTier = inferDomainOriginalTier(usage.Counts)
		usage.Allowed = readLegacyResinAllowed(object, usage.Allowed)
	case "stygian":
		usage.Mode = "Exhaust"
		if readBool("specifyResinUse", false) {
			usage.Mode = "PerType"
		}
		usage.Counts = BgiResinKindCounts{Original: readInt("originalResinUseCount", 0), OriginalBase: readInt("originalResinUseCount", 0), Condensed: readInt("condensedResinUseCount", 0), Transient: readInt("transientResinUseCount", 0), Fragile: readInt("fragileResinUseCount", 0)}
		usage.Allowed = readLegacyResinAllowed(object, usage.Allowed)
	case "boss":
		usage.Mode = "Exhaust"
		if readBool("specifyRunCount", false) {
			usage.Mode = "RunCount"
		}
		usage.RunCount = readInt("runCount", 1)
		usage.Allowed = BgiResinKindBools{Original: true, Transient: readBool("useTransientResin", false), Fragile: readBool("useFragileResin", false)}
	case "leyline":
		usage.Mode = "RunCount"
		if readBool("isResinExhaustionMode", false) {
			usage.Mode = "Exhaust"
		}
		usage.RunCount = readInt("count", 6)
		usage.Allowed = BgiResinKindBools{Condensed: true, Original: true, Transient: readBool("useTransientResin", false), Fragile: readBool("useFragileResin", false)}
		usage.Allowed = readLegacyResinAllowed(object, usage.Allowed)
	}
	if raw, ok := object["resinPriorityList"]; ok {
		_ = json.Unmarshal(raw, &usage.Priority)
	}
	return normalizeBgiResinUsage(usage, kind)
}

// inferDomainOriginalTier 根据旧版 20/40 原粹树脂字段推断页面显示的档位。
func inferDomainOriginalTier(counts BgiResinKindCounts) string {
	if counts.Original20 > 0 && counts.OriginalBase == 0 && counts.Original40 == 0 {
		return "Only20"
	}
	if counts.Original40 > 0 && counts.OriginalBase == 0 && counts.Original20 == 0 {
		return "Prefer40"
	}
	return "Default"
}

// readBgiTaskSettings 从 config.json 读取网页支持的配置节点。
func readBgiTaskSettings(data []byte) (BgiTaskSettings, error) {
	var root map[string]json.RawMessage
	if len(data) == 0 {
		root = map[string]json.RawMessage{}
	} else if err := json.Unmarshal(data, &root); err != nil {
		return BgiTaskSettings{}, fmt.Errorf("解析 BetterGI config.json 失败: %w", err)
	}
	result := BgiTaskSettings{
		AutoFight: BgiAutoFightSettings{StrategyName: "根据队伍自动选择"},
		// 缺少新增字段的旧配置按 BetterGI 默认值回显，显式设置的 false、0 和空数组仍然有效。
		AutoDomain: BgiAutoDomainSettings{
			ResinUsage: defaultBgiResinUsage("domain"), FightEndDelay: 5, WalkToF: true, LeftRightMoveTimes: 3, ReviveRetryCount: 3,
			TrainingGuideCalculateRunsEnabled: new(true), TrainingGuideRunPreference: new(0), TrainingGuideCraftingBonusReservePercent: new(7),
			TrainingGuideRewardRecognitionEnabled: new(true), TrainingGuideRewardFailureBudgetEnabled: new(false),
			TrainingGuideDiagnosticsEnabled: new(false), TrainingGuideLowARAdaptationEnabled: new(false),
			TrainingGuideFallbackDomainName: new(""), TrainingGuideFallbackSundaySelectedValue: new(""), TargetItems: []domainsettings.TargetItem{},
		},
		AutoBoss:        BgiAutoBossSettings{ResinUsage: defaultBgiResinUsage("boss"), StrategyName: "根据队伍自动选择", RunCount: 1, ReviveRetryCount: 3, Timeout: 240},
		AutoStygian:     BgiStygianSettings{ResinUsage: defaultBgiResinUsage("stygian"), StrategyName: "根据队伍自动选择", BossNum: 1},
		AutoLeyLine:     BgiLeyLineSettings{ResinUsage: defaultBgiResinUsage("leyline"), LeyLineOutcropType: "启示之花", Country: "蒙德", Count: 6, Timeout: 120, ScanDropsAfterRewardSeconds: 12},
		ArtifactSalvage: BgiArtifactSalvageSettings{MaxArtifactStar: "4"},
	}
	decode := func(key string, target any) error {
		raw, ok := root[key]
		if !ok || string(raw) == "null" {
			return nil
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return fmt.Errorf("解析 %s 失败: %w", key, err)
		}
		return nil
	}
	var autoFight struct {
		StrategyName string `json:"strategyName"`
	}
	if err := decode("autoFightConfig", &autoFight); err != nil {
		return BgiTaskSettings{}, err
	}
	if strings.TrimSpace(autoFight.StrategyName) != "" {
		result.AutoFight.StrategyName = autoFight.StrategyName
	}
	var domain map[string]json.RawMessage
	var err error
	if domain, err = rawObject(root, "autoDomainConfig"); err != nil {
		return BgiTaskSettings{}, err
	} else if domain != nil {
		if err := json.Unmarshal(mustMarshal(domain), &result.AutoDomain); err != nil {
			return BgiTaskSettings{}, fmt.Errorf("解析 autoDomainConfig 失败: %w", err)
		}
		result.AutoDomain.ResinUsage = readBgiResinUsage(domain, "domain")
	}
	var boss map[string]json.RawMessage
	if boss, err = rawObject(root, "autoBossConfig"); err != nil {
		return BgiTaskSettings{}, err
	} else if boss != nil {
		if err := json.Unmarshal(mustMarshal(boss), &result.AutoBoss); err != nil {
			return BgiTaskSettings{}, fmt.Errorf("解析 autoBossConfig 失败: %w", err)
		}
		result.AutoBoss.ResinUsage = readBgiResinUsage(boss, "boss")
		// 新版只保存 resinUsage 时同步旧字段镜像，保证页面两个区域显示一致。
		result.AutoBoss.SpecifyRunCount = result.AutoBoss.ResinUsage.Mode == "RunCount"
		result.AutoBoss.RunCount = result.AutoBoss.ResinUsage.RunCount
		result.AutoBoss.UseTransientResin = result.AutoBoss.ResinUsage.Allowed.Transient
		result.AutoBoss.UseFragileResin = result.AutoBoss.ResinUsage.Allowed.Fragile
	}
	var stygian map[string]json.RawMessage
	if stygian, err = rawObject(root, "autoStygianOnslaughtConfig"); err != nil {
		return BgiTaskSettings{}, err
	} else if stygian != nil {
		if err := json.Unmarshal(mustMarshal(stygian), &result.AutoStygian); err != nil {
			return BgiTaskSettings{}, fmt.Errorf("解析 autoStygianOnslaughtConfig 失败: %w", err)
		}
		result.AutoStygian.ResinUsage = readBgiResinUsage(stygian, "stygian")
	}
	var leyline map[string]json.RawMessage
	if leyline, err = rawObject(root, "autoLeyLineOutcropConfig"); err != nil {
		return BgiTaskSettings{}, err
	} else if leyline != nil {
		if err := json.Unmarshal(mustMarshal(leyline), &result.AutoLeyLine); err != nil {
			return BgiTaskSettings{}, fmt.Errorf("解析 autoLeyLineOutcropConfig 失败: %w", err)
		}
		result.AutoLeyLine.ResinUsage = readBgiResinUsage(leyline, "leyline")
		// 读取旧版的“次数取小值”开关，避免保存其他地脉花设置时丢失该行为。
		if raw, ok := leyline["openModeCountMin"]; ok {
			_ = json.Unmarshal(raw, &result.AutoLeyLine.OpenModeCountMin)
		}
	}
	if err := decode("autoArtifactSalvageConfig", &result.ArtifactSalvage); err != nil {
		return BgiTaskSettings{}, err
	}
	return result, nil
}

// mustMarshal 将已解析的 JSON 对象重新编码，供统一结构解码使用。
func mustMarshal(value any) []byte {
	data, _ := json.Marshal(value)
	return data
}

// validateBgiTaskSettings 校验网页可编辑的数值范围。
func validateBgiTaskSettings(settings BgiTaskSettings) error {
	for kind, usage := range map[string]BgiResinUsage{
		"自动秘境":   settings.AutoDomain.ResinUsage,
		"自动首领讨伐": settings.AutoBoss.ResinUsage,
		"自动幽境危战": settings.AutoStygian.ResinUsage,
		"自动地脉花":  settings.AutoLeyLine.ResinUsage,
	} {
		if err := validateBgiResinUsage(kind, usage); err != nil {
			return err
		}
	}
	if settings.AutoDomain.FightEndDelay < 0 || settings.AutoDomain.LeftRightMoveTimes < 0 || settings.AutoDomain.ReviveRetryCount < 0 {
		return errors.New("自动秘境数值不能为负数")
	}
	// 只校验客户端提交的培养字段，关闭联动开关时仍允许保留之前的配置。
	domain := settings.AutoDomain
	if preference := domain.TrainingGuideRunPreference; preference != nil && *preference != 0 && *preference != 1 {
		return errors.New("自动秘境任务的培养计划刷取偏好必须为 0 或 1")
	}
	if reserve := domain.TrainingGuideCraftingBonusReservePercent; reserve != nil && (*reserve < 0 || *reserve > 20) {
		return errors.New("自动秘境任务的合成收益预留率必须为 0 到 20 的整数")
	}
	if fallback := domain.TrainingGuideFallbackDomainName; fallback != nil && *fallback == domainsettings.TrainingGuideDomain {
		return errors.New("自动秘境任务的备选秘境需选择具体秘境或留空")
	}
	if reward := domain.TrainingGuideFallbackSundaySelectedValue; reward != nil && !containsString([]string{"", "1", "2", "3"}, *reward) {
		return errors.New("自动秘境任务的备选奖励序号必须留空或选择 1 到 3")
	}
	if settings.AutoBoss.ResinUsage.Mode == "RunCount" && settings.AutoBoss.ResinUsage.RunCount < 1 || settings.AutoBoss.ReviveRetryCount < 0 || settings.AutoBoss.Timeout < 1 {
		return errors.New("自动首领讨伐数值无效")
	}
	if settings.AutoStygian.BossNum < 1 || settings.AutoStygian.BossNum > 3 {
		return errors.New("自动幽境危战首领序号必须为 1 到 3")
	}
	if settings.AutoLeyLine.Count < 0 || settings.AutoLeyLine.Timeout < 0 || settings.AutoLeyLine.ScanDropsAfterRewardSeconds < 0 {
		return errors.New("自动地脉花数值不能为负数")
	}
	if settings.ArtifactSalvage.MaxArtifactStar != "" && !containsString([]string{"1", "2", "3", "4"}, settings.ArtifactSalvage.MaxArtifactStar) {
		return errors.New("圣遗物分解最高星级无效")
	}
	return nil
}

// validateBgiResinUsage 校验新版树脂对象的模式、档位和次数范围。
func validateBgiResinUsage(taskName string, usage BgiResinUsage) error {
	if usage.Mode != "Exhaust" && usage.Mode != "RunCount" && usage.Mode != "PerType" {
		return fmt.Errorf("%s树脂使用方式无效", taskName)
	}
	if taskName == "自动首领讨伐" && usage.Mode == "PerType" {
		return errors.New("自动首领讨伐不支持按树脂分别指定")
	}
	if (taskName == "自动秘境" || taskName == "自动幽境危战") && usage.Mode == "RunCount" {
		return fmt.Errorf("%s不支持指定领奖次数", taskName)
	}
	if taskName == "自动地脉花" && usage.Mode == "PerType" {
		return errors.New("自动地脉花不支持按树脂分别指定")
	}
	if usage.RunCount < 1 || usage.RunCount > 999 {
		return fmt.Errorf("%s领奖次数必须为 1 到 999", taskName)
	}
	if usage.OriginalTier != "Default" && usage.OriginalTier != "Only20" && usage.OriginalTier != "Prefer40" {
		return fmt.Errorf("%s原粹树脂档位无效", taskName)
	}
	for _, count := range []int{usage.Counts.Condensed, usage.Counts.Original, usage.Counts.Transient, usage.Counts.Fragile} {
		if count < 0 || count > 999 {
			return fmt.Errorf("%s树脂次数必须为 0 到 999", taskName)
		}
	}
	return nil
}

// containsString 判断白名单中是否存在指定值。
func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// writeBgiResinUsage 写入新版树脂结构，同时投影旧字段供旧版 BetterGI 使用。
func writeBgiResinUsage(object map[string]json.RawMessage, usage BgiResinUsage, kind string) error {
	usage = normalizeBgiResinUsage(usage, kind)
	// 统一树脂对象也可能包含 BetterGI 新版本新增字段，因此只覆盖已支持字段。
	resinObject := make(map[string]json.RawMessage)
	if raw, ok := object["resinUsage"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &resinObject); err != nil {
			return fmt.Errorf("解析 resinUsage 失败: %w", err)
		}
	}
	for key, value := range map[string]any{
		"mode": usage.Mode, "runCount": usage.RunCount, "allowed": usage.Allowed,
		"counts": usage.Counts, "originalTier": usage.OriginalTier, "priority": usage.Priority,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		// 网页保存秘境等设置时，只更新树脂子对象里已经支持的种类和次数。
		if key == "allowed" || key == "counts" {
			fields, err := rawObject(resinObject, key)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(encoded, &fields); err != nil {
				return err
			}
			encoded, err = json.Marshal(fields)
			if err != nil {
				return err
			}
		}
		resinObject[key] = encoded
	}
	encoded, err := json.Marshal(resinObject)
	if err != nil {
		return err
	}
	object["resinUsage"] = encoded
	put := func(key string, value any) error {
		data, err := json.Marshal(value)
		if err == nil {
			object[key] = data
		}
		return err
	}
	switch kind {
	case "domain", "stygian":
		if err := put("specifyResinUse", usage.Mode == "PerType"); err != nil {
			return err
		}
		originalBase, original20, original40 := resinOriginalCounts(usage, kind)
		if err := put("originalResinUseCount", originalBase); err != nil {
			return err
		}
		if kind == "domain" {
			if err := put("originalResin20UseCount", original20); err != nil {
				return err
			}
			if err := put("originalResin40UseCount", original40); err != nil {
				return err
			}
		}
		if err := put("condensedResinUseCount", usage.Counts.Condensed); err != nil {
			return err
		}
		if err := put("transientResinUseCount", usage.Counts.Transient); err != nil {
			return err
		}
		if err := put("fragileResinUseCount", usage.Counts.Fragile); err != nil {
			return err
		}
		if err := put("resinPriorityList", legacyResinPriority(usage.Allowed, usage.Priority)); err != nil {
			return err
		}
	case "boss":
		if err := put("specifyRunCount", usage.Mode == "RunCount"); err != nil {
			return err
		}
		if err := put("runCount", usage.RunCount); err != nil {
			return err
		}
		if err := put("useTransientResin", usage.Allowed.Transient); err != nil {
			return err
		}
		if err := put("useFragileResin", usage.Allowed.Fragile); err != nil {
			return err
		}
		if err := put("resinPriorityList", legacyResinPriority(usage.Allowed, usage.Priority)); err != nil {
			return err
		}
	case "leyline":
		if err := put("isResinExhaustionMode", usage.Mode == "Exhaust"); err != nil {
			return err
		}
		if err := put("count", usage.RunCount); err != nil {
			return err
		}
		if err := put("useTransientResin", usage.Allowed.Transient); err != nil {
			return err
		}
		if err := put("useFragileResin", usage.Allowed.Fragile); err != nil {
			return err
		}
		if err := put("resinPriorityList", legacyResinPriority(usage.Allowed, usage.Priority)); err != nil {
			return err
		}
	}
	return nil
}

// legacyResinPriority 将新版允许树脂投影到旧版 BetterGI 的优先级字段。
// resinOriginalCounts 将页面的原粹树脂抽象值映射回 BetterGI 的旧版字段。
func resinOriginalCounts(usage BgiResinUsage, kind string) (int, int, int) {
	if kind != "domain" {
		return usage.Counts.Original, 0, 0
	}
	legacyTotal := usage.Counts.OriginalBase + usage.Counts.Original20 + usage.Counts.Original40
	if legacyTotal == usage.Counts.Original {
		return usage.Counts.OriginalBase, usage.Counts.Original20, usage.Counts.Original40
	}
	switch usage.OriginalTier {
	case "Only20":
		return 0, usage.Counts.Original, 0
	case "Prefer40":
		return 0, 0, usage.Counts.Original
	default:
		return usage.Counts.Original, 0, 0
	}
}

// legacyResinPriority 保留旧版树脂优先级顺序，同时过滤页面关闭的树脂类型。
func legacyResinPriority(allowed BgiResinKindBools, priority []string) []string {
	result := make([]string, 0, 4)
	seen := make(map[string]bool)
	originalSeen := false
	appendIfAllowed := func(name string) {
		canonical := name
		if name == "原粹树脂20" || name == "原粹树脂40" {
			canonical = "原粹树脂"
		}
		if canonical == "原粹树脂" && originalSeen {
			if name != "原粹树脂20" && name != "原粹树脂40" {
				return
			}
		}
		if seen[name] {
			return
		}
		ok := canonical == "浓缩树脂" && allowed.Condensed || canonical == "原粹树脂" && allowed.Original || canonical == "须臾树脂" && allowed.Transient || canonical == "脆弱树脂" && allowed.Fragile
		if ok {
			seen[name] = true
			if canonical == "原粹树脂" {
				originalSeen = true
			}
			result = append(result, name)
		}
	}
	for _, name := range priority {
		appendIfAllowed(name)
	}
	for _, name := range []string{"浓缩树脂", "原粹树脂", "须臾树脂", "脆弱树脂"} {
		appendIfAllowed(name)
	}
	return result
}

// mergeBgiDomainTargets 编辑目标数量时按物品名复用原行，保留新版 BetterGI 新增的行内字段。
func mergeBgiDomainTargets(raw json.RawMessage, targets []domainsettings.TargetItem) (json.RawMessage, error) {
	var existing []map[string]json.RawMessage
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &existing); err != nil {
			return nil, fmt.Errorf("解析已有秘境材料目标失败: %w", err)
		}
	}
	byName := make(map[string]map[string]json.RawMessage, len(existing))
	for _, row := range existing {
		var name string
		if err := json.Unmarshal(row["itemName"], &name); err == nil {
			byName[name] = row
		}
	}
	// 顺序跟随用户提交的目标，移除的行不会重新写入。
	rows := make([]map[string]json.RawMessage, 0, len(targets))
	for _, target := range targets {
		row := byName[target.ItemName]
		if row == nil {
			row = make(map[string]json.RawMessage)
		}
		row["itemName"] = mustMarshal(target.ItemName)
		row["targetCount"] = mustMarshal(target.TargetCount)
		rows = append(rows, row)
	}
	return json.Marshal(rows)
}

// writeBgiTaskSettings 将网页字段合并回原始 config.json，保留未知节点。
func writeBgiTaskSettings(root map[string]json.RawMessage, settings BgiTaskSettings, previousDomain BgiAutoDomainSettings) error {
	// 仅在秘境或目标发生变化时查掉落表，允许含新版材料的配置原样保存。
	targets := settings.AutoDomain.TargetItems
	if targets == nil {
		targets = previousDomain.TargetItems
	}
	targetsChanged := !slices.Equal(targets, previousDomain.TargetItems)
	if targetsChanged || settings.AutoDomain.DomainName != previousDomain.DomainName {
		if err := domainsettings.ValidateTargets(settings.AutoDomain.DomainName, targets); err != nil {
			return fmt.Errorf("自动秘境任务的材料目标无效: %w", err)
		}
	}
	writeNode := func(key string, value any, resin *BgiResinUsage, kind string) error {
		object, err := rawObject(root, key)
		if err != nil {
			return err
		}
		if object == nil {
			object = make(map[string]json.RawMessage)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		var known map[string]json.RawMessage
		if err := json.Unmarshal(encoded, &known); err != nil {
			return err
		}
		for field, raw := range known {
			// resinUsage 单独增量合并，确保其中未识别的新版字段不被覆盖。
			if field == "resinUsage" {
				continue
			}
			// 原样保存时沿用磁盘上的完整材料行；显式提交空数组可以关闭目标模式。
			if kind == "domain" && field == "targetItems" {
				if !targetsChanged && len(targets) > 0 {
					continue
				}
				raw, err = mergeBgiDomainTargets(object[field], targets)
				if err != nil {
					return err
				}
			}
			object[field] = raw
		}
		if resin != nil {
			if err := writeBgiResinUsage(object, *resin, kind); err != nil {
				return err
			}
		}
		output, err := json.Marshal(object)
		if err == nil {
			root[key] = output
		}
		return err
	}
	if err := writeNode("autoFightConfig", settings.AutoFight, nil, ""); err != nil {
		return err
	}
	if err := writeNode("autoDomainConfig", settings.AutoDomain, &settings.AutoDomain.ResinUsage, "domain"); err != nil {
		return err
	}
	if err := writeNode("autoBossConfig", settings.AutoBoss, &settings.AutoBoss.ResinUsage, "boss"); err != nil {
		return err
	}
	if err := writeNode("autoStygianOnslaughtConfig", settings.AutoStygian, &settings.AutoStygian.ResinUsage, "stygian"); err != nil {
		return err
	}
	if err := writeNode("autoLeyLineOutcropConfig", settings.AutoLeyLine, &settings.AutoLeyLine.ResinUsage, "leyline"); err != nil {
		return err
	}
	if err := writeNode("autoArtifactSalvageConfig", settings.ArtifactSalvage, nil, ""); err != nil {
		return err
	}
	return nil
}

// readTaskSettingsFile 读取全局设置和文件 revision。
func readTaskSettingsFile() (BgiTaskSettingsRevision, []byte, string, error) {
	path, pathErr := taskSettingsConfigPath()
	if pathErr != nil {
		return BgiTaskSettingsRevision{}, nil, "", pathErr
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data = []byte("{}")
	} else if err != nil {
		return BgiTaskSettingsRevision{}, nil, path, err
	}
	settings, err := readBgiTaskSettings(data)
	if err != nil {
		return BgiTaskSettingsRevision{}, nil, path, err
	}
	info, err := os.Stat(path)
	modified := ""
	if err == nil {
		modified = info.ModTime().UTC().Format(time.RFC3339)
	}
	return BgiTaskSettingsRevision{Settings: settings, Revision: taskSettingsRevision(data), ModifiedAt: modified}, data, path, nil
}

// taskSettingsRevision 使用完整文件内容计算并发控制版本。
func taskSettingsRevision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ReadBgiTaskSettings 返回 BetterGI 独立任务全局配置。
func ReadBgiTaskSettings(context *gin.Context) {
	result, _, _, err := readTaskSettingsFile()
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	resultData := gin.H{"settings": result.Settings, "revision": result.Revision, "modifiedAt": result.ModifiedAt, "betterGIRunning": CheckBetterGIRunning()}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": resultData})
}

// ModifyBgiTaskSettings 保存 BetterGI 独立任务全局配置。
func ModifyBgiTaskSettings(context *gin.Context) {
	var request taskSettingsRequest
	if err := context.ShouldBindJSON(&request); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := validateBgiTaskSettings(request.Settings); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := ensureWritable(request.Force); err != nil {
		writeOneDragonError(context, err)
		return
	}
	taskSettingsWriteMu.Lock()
	defer taskSettingsWriteMu.Unlock()
	current, data, path, err := readTaskSettingsFile()
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	if request.Revision != "" && request.Revision != current.Revision {
		writeOneDragonError(context, ErrOneDragonConflict)
		return
	}
	var root map[string]json.RawMessage
	if len(data) == 0 {
		root = map[string]json.RawMessage{}
	} else if err := json.Unmarshal(data, &root); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if root == nil {
		root = map[string]json.RawMessage{}
	}
	if err := writeBgiTaskSettings(root, request.Settings, current.Settings.AutoDomain); err != nil {
		writeOneDragonError(context, err)
		return
	}
	output, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	output = append(output, '\n')
	// 响应使用合并后的设置，让省略培养字段的旧客户端也能收到磁盘中的实际配置。
	savedSettings, err := readBgiTaskSettings(output)
	if err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		writeOneDragonError(context, err)
		return
	}
	if err := writeTaskSettingsFileAtomic(path, output); err != nil {
		writeOneDragonError(context, err)
		return
	}
	result := BgiTaskSettingsRevision{Settings: savedSettings, Revision: taskSettingsRevision(output), ModifiedAt: time.Now().UTC().Format(time.RFC3339)}
	context.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"settings": result.Settings, "revision": result.Revision, "modifiedAt": result.ModifiedAt, "betterGIRunning": CheckBetterGIRunning()}, "message": "独立任务全局设置已保存"})
}
