package CharacterPlanService

import (
	"auto-bgi/Mihoyo"
	"auto-bgi/characterDevelopment"
	"auto-bgi/models"
	"fmt"
	"strings"
)

// planInventoryIdentity 精确区分面板与扫描账户，未绑定计划不参与跨组材料汇总。
func planInventoryIdentity(plan models.CharacterPlan) string {
	if plan.UID == "" || plan.Region == "" || plan.BagAccount == nil {
		return ""
	}
	return plan.UID + "\x00" + plan.Region + "\x00" + *plan.BagAccount
}

// boundScriptRequirements 计算指定计划的完整材料目标，暂停计划不占脚本槽位。
func boundScriptRequirements(plans []models.CharacterPlan) ([]characterScriptRequirement, []string, error) {
	requirements := []characterScriptRequirement{}
	warnings := []string{}
	identity := ""
	panels := map[string]*Mihoyo.CharacterInfoResult{}
	seen := map[string]bool{}
	// 校验与槽位读取复用兼容规则，脚本允许的末尾逗号不能被误报为设置损坏。
	for _, plan := range plans {
		if !plan.Paused {
			if _, err := readCharacterDevelopmentScriptSettings(); err != nil {
				return nil, nil, err
			}
			break
		}
	}
	for _, plan := range plans {
		if plan.Paused {
			continue
		}
		if plan.UID == "" || plan.Region == "" || plan.BagAccount == nil {
			return nil, nil, fmt.Errorf("计划 %s 未绑定完整账号，请先编辑该计划", plan.CharacterName)
		}
		key := plan.UID + "\x00" + plan.Region + "\x00" + *plan.BagAccount
		if identity != "" && identity != key {
			return nil, nil, fmt.Errorf("配置组 %s 被不同面板或扫描账户共用，请分别绑定配置组", plan.RankedGroup)
		}
		identity = key
		panel := panels[key]
		if panel == nil {
			cache, err := boundCharacterCache(plan.UID, plan.Region)
			if err != nil {
				return nil, nil, err
			}
			panel, err = panelFromBoundCache(cache)
			if err != nil {
				return nil, nil, err
			}
			panels[key] = panel
		}
		targets, err := targetsForPlan(plan)
		if err != nil {
			return nil, nil, err
		}
		for _, target := range targets {
			if seen[target.Name] {
				return nil, nil, fmt.Errorf("配置组 %s 重复安排角色 %s，请合并或暂停重复计划", plan.RankedGroup, target.Name)
			}
			seen[target.Name] = true
			avatar, err := findAvatarByName(panel, target.Name)
			if err != nil {
				return nil, nil, err
			}
			effective, err := effectiveCultivationTarget(avatar, target, plan.IsRanked, plan.IsTalent)
			if err != nil {
				return nil, nil, err
			}
			current, err := currentAscensionForTarget(avatar, target)
			if err != nil {
				return nil, nil, err
			}
			minimum, maximum := ascensionBounds(avatar.Level)
			if minimum != maximum && avatar.Ascension == nil && target.CurrentAscension == nil {
				warnings = append(warnings, fmt.Sprintf("%s 当前突破未知，按阶段 %d 计算，请确认突破状态", target.Name, current))
			}
			preview, err := characterDevelopment.BuildTargetScriptSettingsPreview(target.Name, current, effective.Ascension, buildCharacterTalents(avatar.Skills), effective.Talents)
			if err != nil {
				return nil, nil, err
			}
			requirement := characterScriptRequirement{}
			if plan.IsTalent && preview.NeedsTalent {
				requirement.TalentBookName, requirement.TalentBookRequireCounts = preview.TalentBookName, preview.TalentBookRequireCounts
			}
			if plan.IsRanked && preview.NeedsRanked {
				requirement.BossName, requirement.BossRequireCounts = preview.BossName, preview.BossRequireCounts
			}
			requirements = append(requirements, requirement)
		}
	}
	return requirements, warnings, nil
}

// scriptSettingsForBoundPlans 保留单组调用入口，完整工作台使用全部活动计划作为共享材料池。
func scriptSettingsForBoundPlans(plans []models.CharacterPlan) (map[string]interface{}, []string, error) {
	return scriptSettingsForBoundPlansInPool(plans, plans)
}

// scriptSettingsForBoundPlansInPool 只占本组所需材料槽位，但同账号同材料采用全部活动计划的目标总量。
func scriptSettingsForBoundPlansInPool(plans, pool []models.CharacterPlan) (map[string]interface{}, []string, error) {
	requirements, warnings, err := boundScriptRequirements(plans)
	if err != nil {
		return nil, nil, err
	}
	books, bosses := map[string]bool{}, map[string]bool{}
	identity := ""
	for _, plan := range plans {
		if !plan.Paused {
			identity = planInventoryIdentity(plan)
			break
		}
	}
	for _, requirement := range requirements {
		books[requirement.TalentBookName], bosses[requirement.BossName] = true, true
	}
	if identity != "" {
		peers := []models.CharacterPlan{}
		for _, plan := range pool {
			if !plan.Paused && planInventoryIdentity(plan) == identity {
				peers = append(peers, plan)
			}
		}
		global, globalWarnings, err := boundScriptRequirements(peers)
		if err != nil {
			return nil, nil, err
		}
		// 过滤其他组独有的材料，防止本来用于分摊槽位的配置组被强行塞入全部材料。
		requirements = nil
		for _, requirement := range global {
			if !books[requirement.TalentBookName] {
				requirement.TalentBookName, requirement.TalentBookRequireCounts = "", ""
			}
			if !bosses[requirement.BossName] {
				requirement.BossName, requirement.BossRequireCounts = "", ""
			}
			requirements = append(requirements, requirement)
		}
		warnings = globalWarnings
		if len(peers) > len(plans) {
			warnings = append(warnings, "同面板、同扫描账户的相同材料已跨配置组累计目标库存，避免后执行的配置组提前判断材料足够。")
		}
	}
	settings, err := buildAggregatedScriptSettingsWithSlots(requirements, readCharacterDevelopmentScriptSlotConfig())
	if err != nil {
		return nil, nil, err
	}
	// 本页只管理天赋书与首领槽位，保留队伍、能量与武器培养等用户原有设置。
	for field := range settings {
		if strings.HasPrefix(field, "weapon") || field == "teamName" || field == "energyMax" || field == "unfairContractTerms" {
			delete(settings, field)
		}
	}
	return settings, warnings, nil
}

// validateActiveCharacterConflicts 避免同账号的角色在多个活动计划中被重复计入预算。
func validateActiveCharacterConflicts(plans []models.CharacterPlan, affected map[string]bool) error {
	owners := map[string]models.CharacterPlan{}
	isAffected := func(name string) bool {
		for group := range affected {
			if strings.EqualFold(name, group) {
				return true
			}
		}
		return false
	}
	for _, plan := range plans {
		if plan.Paused || plan.UID == "" || plan.Region == "" {
			continue
		}
		names, err := planCharacterNames(plan)
		if err != nil {
			return err
		}
		for _, name := range names {
			key := plan.UID + "\x00" + plan.Region + "\x00" + name
			if previous, exists := owners[key]; exists && (isAffected(plan.RankedGroup) || isAffected(previous.RankedGroup)) {
				return fmt.Errorf("%s 已存在于活动计划「%s」，请先暂停重复计划", name, previous.Name)
			}
			owners[key] = plan
		}
	}
	return nil
}
