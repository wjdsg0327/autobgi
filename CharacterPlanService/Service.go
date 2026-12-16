package CharacterPlanService

import (
	"auto-bgi/bgipath"
	"auto-bgi/characterDevelopment"
	"auto-bgi/config"
	"auto-bgi/models"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	characterDevelopmentScriptSlotCount     = 3
	characterDevelopmentScriptFolderName    = "角色养成一条龙"
	characterDevelopmentTalentBookFieldName = "talentBookName"
	characterDevelopmentWeaponFieldName     = "weaponName"
	characterDevelopmentBossFieldName       = "bossName"
	characterPlanMaxCharacters              = 3
)

type scriptMaterialSlotConfig struct {
	TalentSlots       int
	BossSlots         int
	WeaponSlots       int
	TalentBookOptions map[string][]string // 按实际槽位保存脚本选项，名称写入前必须与脚本一致。
}

type characterSnapshot struct {
	Name      string
	Level     int
	Talents   [3]int
	UID       string
	Region    string
	UpdatedAt time.Time
}

type characterOption struct {
	Name        string                                     `json:"name"`
	Level       int                                        `json:"level"`
	Talents     [3]int                                     `json:"talents"`
	Development characterDevelopment.ScriptSettingsPreview `json:"development"`
	UID         string                                     `json:"uid"`
	Region      string                                     `json:"region"`
	UpdatedAt   time.Time                                  `json:"updatedAt"`
	Ascension   *int                                       `json:"ascension"` // 缺失时由编辑器提示确认临界突破。
}

type rawCharacterPanel struct {
	Data struct {
		List []struct {
			Base struct {
				Name      string `json:"name"`
				Level     int    `json:"level"`
				Ascension *int   `json:"promote_level"` // 保留原始缓存中的可选突破信息。
			} `json:"base"`
			Skills []struct {
				Level int `json:"level"`
			} `json:"skills"`
		} `json:"list"`
	} `json:"data"`
}

type characterScriptRequirement struct {
	TalentBookName          string
	TalentBookRequireCounts string
	BossName                string
	BossRequireCounts       string
}

type characterPlanWriteRequest struct {
	ID             uint     `json:"id"`
	CharacterName  string   `json:"characterName"`
	CharacterNames []string `json:"characterNames"`
	OneLong        string   `json:"oneLong"`
	RankedGroup    string   `json:"rankedGroup"`
	IsRanked       *bool    `json:"isRanked"`
	IsTalent       *bool    `json:"isTalent"`
}

type runResult struct {
	Name          string
	Level         int
	Talents       [3]int
	SavedRanked   bool
	SavedTalent   bool
	FinalRanked   bool
	FinalTalent   bool
	Reasons       []string
	OneLong       string
	RankedGroup   string
	DefaultTalent string
}

func parseCharacterSnapshotFromRaw(raw string, name string) (characterSnapshot, error) {
	var panel rawCharacterPanel
	if err := json.Unmarshal([]byte(raw), &panel); err != nil {
		return characterSnapshot{}, fmt.Errorf("解析角色面板失败: %w", err)
	}
	target := strings.TrimSpace(name)
	for _, item := range panel.Data.List {
		if strings.TrimSpace(item.Base.Name) != target {
			continue
		}
		snapshot := characterSnapshot{
			Name:  item.Base.Name,
			Level: item.Base.Level,
		}
		for i := 0; i < 3 && i < len(item.Skills); i++ {
			snapshot.Talents[i] = item.Skills[i].Level
		}
		return snapshot, nil
	}
	return characterSnapshot{}, fmt.Errorf("当前缓存中未找到角色: %s", name)
}

func buildRuntimePlan(record models.CharacterPlan, snapshot characterSnapshot) (characterDevelopment.CharacterPlan, []string) {
	preview, _ := characterDevelopment.BuildScriptSettingsPreview(record.CharacterName, snapshot.Level, snapshot.Talents)
	runtimePlan := characterDevelopment.CharacterPlan{
		Name:          record.CharacterName,
		OneLong:       record.OneLong,
		IsRanked:      record.IsRanked && preview.NeedsRanked,
		RankedGroup:   record.RankedGroup,
		IsTalent:      record.IsTalent && preview.NeedsTalent,
		DefaultTalent: record.DefaultTalent,
		Level:         snapshot.Level,
		Talents:       snapshot.Talents,
	}
	reasons := make([]string, 0, 2)
	if !runtimePlan.IsRanked {
		if !record.IsRanked {
			reasons = append(reasons, "未选择填充等级材料")
		} else if snapshot.Level > 80 {
			reasons = append(reasons, "等级大于80，已跳过等级培养")
		} else {
			reasons = append(reasons, "该角色无首领突破材料，已跳过等级培养")
		}
	}
	if !runtimePlan.IsTalent {
		if !record.IsTalent {
			reasons = append(reasons, "未选择填充天赋书")
		} else if snapshot.Talents[0] >= 10 && snapshot.Talents[1] >= 10 && snapshot.Talents[2] >= 10 {
			reasons = append(reasons, "天赋均为10级，已跳过天赋培养")
		} else {
			reasons = append(reasons, "缺少天赋书配置，已跳过天赋培养")
		}
	}
	return runtimePlan, reasons
}

func buildCharacterOptionsFromCache(cache models.MysCharacterPanelCache) ([]characterOption, error) {
	var panel rawCharacterPanel
	if err := json.Unmarshal([]byte(cache.RawData), &panel); err != nil {
		return nil, fmt.Errorf("解析角色缓存失败: %w", err)
	}
	result := make([]characterOption, 0, len(panel.Data.List))
	for _, item := range panel.Data.List {
		option := characterOption{
			Name:      item.Base.Name,
			Level:     item.Base.Level,
			UID:       cache.UID,
			Region:    cache.Region,
			UpdatedAt: cache.UpdatedAt,
			Ascension: item.Base.Ascension,
		}
		for i := 0; i < 3 && i < len(item.Skills); i++ {
			option.Talents[i] = item.Skills[i].Level
		}
		if preview, err := characterDevelopment.BuildScriptSettingsPreview(option.Name, option.Level, option.Talents); err == nil {
			option.Development = preview
		}
		result = append(result, option)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Level != result[j].Level {
			return result[i].Level > result[j].Level
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

func buildSnapshotMapFromCache(cache models.MysCharacterPanelCache) (map[string]characterSnapshot, error) {
	var panel rawCharacterPanel
	if err := json.Unmarshal([]byte(cache.RawData), &panel); err != nil {
		return nil, fmt.Errorf("解析角色缓存失败: %w", err)
	}
	result := make(map[string]characterSnapshot, len(panel.Data.List))
	for _, item := range panel.Data.List {
		snapshot := characterSnapshot{
			Name:  item.Base.Name,
			Level: item.Base.Level,
		}
		for i := 0; i < 3 && i < len(item.Skills); i++ {
			snapshot.Talents[i] = item.Skills[i].Level
		}
		result[item.Base.Name] = snapshot
	}
	return result, nil
}

func latestCharacterCache() (models.MysCharacterPanelCache, error) {
	var cache models.MysCharacterPanelCache
	if models.DB == nil {
		return cache, fmt.Errorf("数据库未初始化")
	}
	// 旧功能只能读取明确设置的默认角色，不再回退唯一面板缓存。
	if role, ok := config.CurrentGameRole(); ok && role.GameId != "" && role.Region != "" {
		return boundCharacterCache(role.GameId, role.Region)
	}
	return cache, fmt.Errorf("请先在米游社账户管理设置默认账户及原神角色")
}

func executePlanRecord(record models.CharacterPlan) (runResult, error) {
	if _, err := characterDevelopment.FindCharacterData(record.CharacterName); err != nil {
		return runResult{}, err
	}

	cache, err := latestCharacterCache()
	if err != nil {
		return runResult{}, err
	}
	snapshot, err := parseCharacterSnapshotFromRaw(cache.RawData, record.CharacterName)
	if err != nil {
		return runResult{}, err
	}
	runtimePlan, reasons := buildRuntimePlan(record, snapshot)
	resultName := characterDevelopment.Plan(runtimePlan)

	return runResult{
		Name:          resultName,
		Level:         snapshot.Level,
		Talents:       snapshot.Talents,
		SavedRanked:   record.IsRanked,
		SavedTalent:   record.IsTalent,
		FinalRanked:   runtimePlan.IsRanked,
		FinalTalent:   runtimePlan.IsTalent,
		Reasons:       reasons,
		OneLong:       runtimePlan.OneLong,
		RankedGroup:   runtimePlan.RankedGroup,
		DefaultTalent: runtimePlan.DefaultTalent,
	}, nil
}

func splitCharacterPlanNames(value string) []string {
	replacer := strings.NewReplacer("，", ",", "、", ",", "；", ",", ";", ",", "|", ",", "\n", ",")
	value = replacer.Replace(value)
	parts := strings.Split(value, ",")
	names := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

func normalizeCharacterPlanNames(names []string, fallback string) ([]string, error) {
	combined := strings.Join(names, ",")
	if strings.TrimSpace(combined) == "" {
		combined = fallback
	}
	result := splitCharacterPlanNames(combined)
	if len(result) == 0 {
		return nil, fmt.Errorf("角色名称不能为空")
	}
	if len(result) > characterPlanMaxCharacters {
		return nil, fmt.Errorf("一个角色培养计划最多选择%d个角色", characterPlanMaxCharacters)
	}
	for _, name := range result {
		if _, err := characterDevelopment.FindCharacterData(name); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func planCharacterNames(plan models.CharacterPlan) ([]string, error) {
	return normalizeCharacterPlanNames(nil, plan.CharacterName)
}

func validateCharacterPlanWrite(req *characterPlanWriteRequest) error {
	req.OneLong = strings.TrimSpace(req.OneLong)
	req.RankedGroup = strings.TrimSpace(req.RankedGroup)
	if req.RankedGroup == "" {
		return fmt.Errorf("配置组不能为空，请先绑定配置组")
	}
	names, err := normalizeCharacterPlanNames(req.CharacterNames, req.CharacterName)
	if err != nil {
		return err
	}
	req.CharacterName = strings.Join(names, ",")
	filename, err := scriptGroupFilename(req.RankedGroup)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filename); err != nil {
		return fmt.Errorf("配置组不存在或无法读取: %s", req.RankedGroup)
	}
	return nil
}

func selectedMaterial(value *bool) bool {
	if value == nil {
		return true
	}
	return *value
}

func scriptGroupFilename(groupName string) (string, error) {
	return bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "ScriptGroup", groupName+".json")
}

func defaultScriptMaterialSlotConfig() scriptMaterialSlotConfig {
	return scriptMaterialSlotConfig{
		TalentSlots: characterDevelopmentScriptSlotCount,
		BossSlots:   characterDevelopmentScriptSlotCount,
		WeaponSlots: characterDevelopmentScriptSlotCount,
	}
}

func normalizeScriptMaterialSlotConfig(slotConfig scriptMaterialSlotConfig) scriptMaterialSlotConfig {
	defaultSlots := defaultScriptMaterialSlotConfig()
	if slotConfig.TalentSlots <= 0 {
		slotConfig.TalentSlots = defaultSlots.TalentSlots
	}
	if slotConfig.BossSlots <= 0 {
		slotConfig.BossSlots = defaultSlots.BossSlots
	}
	if slotConfig.WeaponSlots <= 0 {
		slotConfig.WeaponSlots = defaultSlots.WeaponSlots
	}
	return slotConfig
}

func slotNumberFromFieldName(fieldName string, prefix string) (int, bool) {
	if !strings.HasPrefix(fieldName, prefix) {
		return 0, false
	}
	index, err := strconv.Atoi(strings.TrimPrefix(fieldName, prefix))
	if err != nil || index < 0 {
		return 0, false
	}
	return index + 1, true
}

func parseScriptMaterialSlotConfig(settingsData []byte) scriptMaterialSlotConfig {
	slotConfig := scriptMaterialSlotConfig{TalentBookOptions: map[string][]string{}}
	gjson.ParseBytes(settingsData).ForEach(func(_, item gjson.Result) bool {
		fieldName := item.Get("name").String()
		if count, ok := slotNumberFromFieldName(fieldName, characterDevelopmentTalentBookFieldName); ok {
			// 除容量外也读取每个天赋书槽位的合法值，兼容脚本版本之间的名称差异。
			if count > slotConfig.TalentSlots {
				slotConfig.TalentSlots = count
			}
			options := []string{}
			for _, option := range item.Get("options").Array() {
				if option.Type == gjson.String {
					options = append(options, option.String())
				}
			}
			slotConfig.TalentBookOptions[fieldName] = options
		}
		if count, ok := slotNumberFromFieldName(fieldName, characterDevelopmentBossFieldName); ok && count > slotConfig.BossSlots {
			slotConfig.BossSlots = count
		}
		if count, ok := slotNumberFromFieldName(fieldName, characterDevelopmentWeaponFieldName); ok && count > slotConfig.WeaponSlots {
			slotConfig.WeaponSlots = count
		}
		return true
	})
	return normalizeScriptMaterialSlotConfig(slotConfig)
}

func readCharacterDevelopmentScriptSlotConfig() scriptMaterialSlotConfig {
	// 与写入前校验采用相同的规范化结果，确保兼容格式不会影响实际槽位数量。
	settingsData, err := readCharacterDevelopmentScriptSettings()
	if err != nil {
		return defaultScriptMaterialSlotConfig()
	}
	return parseScriptMaterialSlotConfig(settingsData)
}

func buildScriptRequirementsFromPlans(plans []models.CharacterPlan, snapshots map[string]characterSnapshot) ([]characterScriptRequirement, error) {
	sort.SliceStable(plans, func(i, j int) bool {
		return plans[i].ID < plans[j].ID
	})

	requirements := make([]characterScriptRequirement, 0, len(plans))
	for _, plan := range plans {
		names, err := planCharacterNames(plan)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			snapshot, ok := snapshots[name]
			if !ok {
				return nil, fmt.Errorf("当前缓存中未找到角色: %s", name)
			}
			preview, err := characterDevelopment.BuildScriptSettingsPreview(name, snapshot.Level, snapshot.Talents)
			if err != nil {
				return nil, err
			}
			requirement := characterScriptRequirement{}
			if plan.IsTalent && preview.NeedsTalent {
				requirement.TalentBookName = preview.TalentBookName
				requirement.TalentBookRequireCounts = preview.TalentBookRequireCounts
			}
			if plan.IsRanked && preview.NeedsRanked {
				requirement.BossName = preview.BossName
				requirement.BossRequireCounts = preview.BossRequireCounts
			}
			requirements = append(requirements, requirement)
		}
	}
	return requirements, nil
}

func parseTalentCounts(value string) ([3]int, error) {
	var counts [3]int
	value = strings.TrimSpace(value)
	if value == "" {
		return counts, nil
	}
	parts := strings.Split(value, "-")
	for i := 0; i < len(parts) && i < len(counts); i++ {
		num, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err != nil || num < 0 {
			return counts, fmt.Errorf("天赋书数量格式错误: %s", value)
		}
		counts[i] = num
	}
	return counts, nil
}

func formatTalentCounts(counts [3]int) string {
	return fmt.Sprintf("%d-%d-%d", counts[0], counts[1], counts[2])
}

func buildEmptyAggregatedScriptSettings(slotConfig scriptMaterialSlotConfig) map[string]interface{} {
	slotConfig = normalizeScriptMaterialSlotConfig(slotConfig)
	settings := map[string]interface{}{
		"teamName":            "",
		"energyMax":           false,
		"unfairContractTerms": true,
	}
	for i := 0; i < slotConfig.TalentSlots; i++ {
		settings[fmt.Sprintf("talentBookName%d", i)] = "无"
		settings[fmt.Sprintf("talentBookRequireCounts%d", i)] = ""
	}
	for i := 0; i < slotConfig.WeaponSlots; i++ {
		settings[fmt.Sprintf("weaponName%d", i)] = "无"
		settings[fmt.Sprintf("weaponMaterialRequireCounts%d", i)] = ""
	}
	for i := 0; i < slotConfig.BossSlots; i++ {
		settings[fmt.Sprintf("bossName%d", i)] = "无"
		settings[fmt.Sprintf("bossRequireCounts%d", i)] = ""
	}
	return settings
}

func buildAggregatedScriptSettings(requirements []characterScriptRequirement) (map[string]interface{}, error) {
	return buildAggregatedScriptSettingsWithSlots(requirements, defaultScriptMaterialSlotConfig())
}

func buildAggregatedScriptSettingsWithSlots(requirements []characterScriptRequirement, slotConfig scriptMaterialSlotConfig) (map[string]interface{}, error) {
	slotConfig = normalizeScriptMaterialSlotConfig(slotConfig)
	settings := buildEmptyAggregatedScriptSettings(slotConfig)

	talentOrder := make([]string, 0, characterDevelopmentScriptSlotCount)
	talentCounts := map[string][3]int{}
	bossOrder := make([]string, 0, characterDevelopmentScriptSlotCount)
	bossCounts := map[string]int{}

	for _, requirement := range requirements {
		talentName := strings.TrimSpace(requirement.TalentBookName)
		if talentName != "" && talentName != "无" {
			counts, err := parseTalentCounts(requirement.TalentBookRequireCounts)
			if err != nil {
				return nil, err
			}
			if counts != [3]int{} {
				if _, ok := talentCounts[talentName]; !ok {
					talentOrder = append(talentOrder, talentName)
				}
				existing := talentCounts[talentName]
				for i := range existing {
					existing[i] += counts[i]
				}
				talentCounts[talentName] = existing
			}
		}

		bossName := strings.TrimSpace(requirement.BossName)
		if bossName != "" && bossName != "无" {
			count, err := strconv.Atoi(strings.TrimSpace(requirement.BossRequireCounts))
			if err != nil {
				return nil, fmt.Errorf("BOSS材料数量格式错误: %s", requirement.BossRequireCounts)
			}
			if count > 0 {
				if _, ok := bossCounts[bossName]; !ok {
					bossOrder = append(bossOrder, bossName)
				}
				bossCounts[bossName] += count
			}
		}
	}

	if len(talentOrder) > slotConfig.TalentSlots {
		return nil, fmt.Errorf("角色养成一条龙最多配置%d个天赋书，当前需要%d个", slotConfig.TalentSlots, len(talentOrder))
	}
	if len(bossOrder) > slotConfig.BossSlots {
		return nil, fmt.Errorf("角色养成一条龙最多配置%d个BOSS，当前需要%d个", slotConfig.BossSlots, len(bossOrder))
	}

	for index, name := range talentOrder {
		fieldName := fmt.Sprintf("talentBookName%d", index)
		// 数量仍按真实材料汇总，只在写入脚本时适配其选项名称。
		scriptName, err := resolveScriptTalentBookOption(fieldName, name, slotConfig.TalentBookOptions)
		if err != nil {
			return nil, err
		}
		settings[fieldName] = scriptName
		settings[fmt.Sprintf("talentBookRequireCounts%d", index)] = formatTalentCounts(talentCounts[name])
	}
	for index, name := range bossOrder {
		settings[fmt.Sprintf("bossName%d", index)] = name
		settings[fmt.Sprintf("bossRequireCounts%d", index)] = strconv.Itoa(bossCounts[name])
	}

	return settings, nil
}

func groupCharacterPlansByRankedGroup(plans []models.CharacterPlan) (map[string][]models.CharacterPlan, error) {
	sortedPlans := append([]models.CharacterPlan(nil), plans...)
	sort.SliceStable(sortedPlans, func(i, j int) bool {
		return sortedPlans[i].ID < sortedPlans[j].ID
	})

	result := map[string][]models.CharacterPlan{}
	for _, plan := range sortedPlans {
		groupName := strings.TrimSpace(plan.RankedGroup)
		if groupName == "" {
			return nil, fmt.Errorf("%s 未绑定配置组", plan.CharacterName)
		}
		if _, err := planCharacterNames(plan); err != nil {
			return nil, err
		}
		result[groupName] = append(result[groupName], plan)
	}
	return result, nil
}

func buildScriptSettingsForGroupPlans(plans []models.CharacterPlan) (map[string]interface{}, error) {
	// 所有聚合入口使用绑定身份与独立目标，禁止回退旧的固定满级算法。
	settings, _, err := scriptSettingsForBoundPlans(plans)
	return settings, err
}

func buildScriptSettingsForGroups(plans []models.CharacterPlan, extraGroups ...string) (map[string]map[string]interface{}, error) {
	plansByGroup, err := groupCharacterPlansByRankedGroup(plans)
	if err != nil {
		return nil, err
	}

	groupSet := map[string]struct{}{}
	for groupName := range plansByGroup {
		groupSet[groupName] = struct{}{}
	}
	for _, groupName := range extraGroups {
		groupName = strings.TrimSpace(groupName)
		if groupName != "" {
			groupSet[groupName] = struct{}{}
		}
	}

	groupNames := make([]string, 0, len(groupSet))
	for groupName := range groupSet {
		groupNames = append(groupNames, groupName)
	}
	sort.Strings(groupNames)

	settingsByGroup := make(map[string]map[string]interface{}, len(groupNames))
	for _, groupName := range groupNames {
		// 分组同步也共享全部同账号计划的材料总目标，避免其他入口仍写入局部库存量。
		settings, _, err := scriptSettingsForBoundPlansInPool(plansByGroup[groupName], plans)
		if err != nil {
			return nil, err
		}
		settingsByGroup[groupName] = settings
	}
	return settingsByGroup, nil
}

func buildScriptSettingsFromPlanRecords(plans []models.CharacterPlan) (string, map[string]interface{}, error) {
	groups, err := groupCharacterPlansByRankedGroup(plans)
	if err != nil {
		return "", nil, err
	}
	if len(groups) != 1 {
		return "", nil, fmt.Errorf("需要指定单个配置组，当前配置组数量: %d", len(groups))
	}
	for groupName, groupPlans := range groups {
		settings, err := buildScriptSettingsForGroupPlans(groupPlans)
		return groupName, settings, err
	}
	return defaultCharacterDevelopmentGroupName(), buildEmptyAggregatedScriptSettings(readCharacterDevelopmentScriptSlotConfig()), nil
}

func syncCharacterDevelopmentScriptSettings(plans []models.CharacterPlan) error {
	return syncCharacterDevelopmentScriptGroups(plans)
}

func syncCharacterDevelopmentScriptGroups(plans []models.CharacterPlan, extraGroups ...string) error {
	settingsByGroup, err := buildScriptSettingsForGroups(plans, extraGroups...)
	if err != nil {
		return err
	}
	for groupName, settings := range settingsByGroup {
		// 兼容入口同样按完整材料结果重建，不能把已删除角色的旧槽位合并回去。
		filename, err := scriptGroupFilename(groupName)
		if err != nil {
			return err
		}
		before, err := os.ReadFile(filename)
		if err != nil {
			return err
		}
		after, err := characterDevelopment.RenderCharacterPlanScriptSettings(before, settings)
		if err != nil {
			return err
		}
		if err := replaceGroupFile(groupName, after); err != nil {
			return err
		}
	}
	return nil
}

func listCharacterPlansAsc() ([]models.CharacterPlan, error) {
	var plans []models.CharacterPlan
	if err := models.DB.Order("id asc").Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}

func defaultCharacterDevelopmentGroupName() string {
	groupDir, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "ScriptGroup")
	if err != nil {
		return "BOSS"
	}
	entries, err := os.ReadDir(groupDir)
	if err != nil {
		return "BOSS"
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(groupDir, entry.Name()))
		if err != nil {
			continue
		}
		if scriptGroupHasCharacterDevelopmentProject(data) {
			return strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		}
	}
	return "BOSS"
}

func scriptGroupHasCharacterDevelopmentProject(data []byte) bool {
	found := false
	gjson.GetBytes(data, "projects").ForEach(func(_, project gjson.Result) bool {
		name := project.Get("name").String()
		folderName := project.Get("folderName").String()
		if name == "角色养成一条龙" || folderName == "角色养成一条龙" ||
			name == "批量讨伐角色养成材料BOSS" || folderName == "批量讨伐角色养成材料BOSS" {
			found = true
			return false
		}
		return true
	})
	return found
}

func defaultOneLongName(groupName string) (string, error) {
	oneLongDir, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "OneDragon")
	if err != nil {
		return "", fmt.Errorf("一条龙名称不能为空，且自动读取一条龙失败: %w", err)
	}
	entries, err := os.ReadDir(oneLongDir)
	if err != nil {
		return "", fmt.Errorf("一条龙名称不能为空，且自动读取一条龙失败: %w", err)
	}

	firstName := ""
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if firstName == "" {
			firstName = name
		}
		data, err := os.ReadFile(filepath.Join(oneLongDir, entry.Name()))
		if err != nil {
			continue
		}
		if gjson.GetBytes(data, "TaskEnabledList."+groupName).Exists() {
			return name, nil
		}
	}
	if firstName != "" {
		return firstName, nil
	}
	return "", fmt.Errorf("一条龙名称不能为空，且未找到可用的一条龙配置")
}

func parseIDQuery(c *gin.Context) (uint, error) {
	idStr := strings.TrimSpace(c.Query("id"))
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("无效的ID")
	}
	return uint(id), nil
}

func List(c *gin.Context) {
	var plans []models.CharacterPlan
	if err := models.DB.Order("id desc").Find(&plans).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": plans})
}

func Detail(c *gin.Context) {
	id, err := parseIDQuery(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	var plan models.CharacterPlan
	if err := models.DB.First(&plan, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "计划不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": plan})
}

// Add 新建计划必须先经过预览，配置和数据库作为一个批次提交。
func Add(c *gin.Context) { applyWorkbench(c, "upsert") }

// Update 编辑计划复用相同的版本核对、备份与回滚逻辑。
func Update(c *gin.Context) { applyWorkbench(c, "upsert") }

// Delete 删除前同样展示受影响配置，失败时恢复计划与文件。
func Delete(c *gin.Context) { applyWorkbench(c, "delete") }
func Characters(c *gin.Context) {
	// 新客户端显式传递身份，旧客户端只使用账户管理默认角色。
	cache, err := boundCharacterCache(c.Query("uid"), c.Query("region"))
	if c.Query("uid") == "" && c.Query("region") == "" {
		cache, err = latestCharacterCache()
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	options, err := buildCharacterOptionsFromCache(cache)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": options})
}

// Run 保留旧路由并明确指引，防止旧单角色入口覆盖批量目标或绕过预览直接启动任务。
func Run(c *gin.Context) {
	c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "请先预览并同步培养计划，再从配置组管理启动任务"})
}
