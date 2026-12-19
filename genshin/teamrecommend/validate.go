package teamrecommend

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// validateRequest 校验来源、账号字段、队伍数量和用户筛选条件。
func validateRequest(request Request) error {
	if request.Source != "moongazer" && request.Source != "mys" {
		return errors.New("source 必须是 moongazer 或 mys")
	}
	if request.TeamCount == 0 {
		request.TeamCount = 3
	}
	if request.TeamCount < 1 || request.TeamCount > 3 {
		return errors.New("teamCount 必须在 1 到 3 之间")
	}
	if len(request.MustInclude) > 3 {
		return errors.New("mustInclude 最多只能有 3 个角色")
	}
	for _, name := range append(append([]string{}, request.MustInclude...), request.Exclude...) {
		if strings.TrimSpace(name) == "" {
			return errors.New("mustInclude 和 exclude 不能包含空角色名")
		}
	}
	if request.Source == "moongazer" {
		if request.Moongazer == nil || strings.TrimSpace(string(request.Moongazer.UID)) == "" {
			return errors.New("moongazer.uid 不能为空")
		}
	}
	if request.Source == "mys" {
		if request.Mys == nil || strings.TrimSpace(string(request.Mys.AccountID)) == "" || strings.TrimSpace(string(request.Mys.UID)) == "" || strings.TrimSpace(request.Mys.Region) == "" {
			return errors.New("mys.accountId、mys.uid 和 mys.region 必须同时提供")
		}
	}
	return nil
}

// validateRequestCharacters 在调用模型前校验筛选角色是否属于当前明确数据源。
func validateRequestCharacters(request Request, snapshot Snapshot) error {
	available := make(map[string]bool, len(snapshot.Characters))
	for _, character := range snapshot.Characters {
		available[character.Name] = true
	}
	for _, name := range request.MustInclude {
		if !available[strings.TrimSpace(name)] {
			return fmt.Errorf("必选角色不在当前数据源中：%s", strings.TrimSpace(name))
		}
	}
	return nil
}

// validateTeams 校验第一阶段模型输出中的角色真实性和约束条件。
func validateTeams(request Request, snapshot Snapshot, drafts teamAIResponse) ([]Team, error) {
	if len(drafts.Teams) != request.TeamCount {
		return nil, fmt.Errorf("AI 返回 %d 支队伍，期望 %d 支", len(drafts.Teams), request.TeamCount)
	}
	characters := make(map[string]Character, len(snapshot.Characters))
	for _, character := range snapshot.Characters {
		characters[character.Name] = character
	}
	must := make(map[string]bool, len(request.MustInclude))
	for _, name := range request.MustInclude {
		must[strings.TrimSpace(name)] = false
	}
	excluded := make(map[string]bool, len(request.Exclude))
	for _, name := range request.Exclude {
		excluded[strings.TrimSpace(name)] = true
	}
	result := make([]Team, 0, len(drafts.Teams))
	for index, draft := range drafts.Teams {
		if len(draft.Members) == 0 || len(draft.Members) > 4 {
			return nil, fmt.Errorf("第 %d 支队伍成员数量无效", index+1)
		}
		seen := make(map[string]bool, len(draft.Members))
		members := make([]TeamMember, 0, len(draft.Members))
		for _, draftMember := range draft.Members {
			name := strings.TrimSpace(draftMember.Name)
			character, exists := characters[name]
			if !exists || seen[name] || excluded[name] {
				return nil, fmt.Errorf("AI 返回了不存在、重复或被排除的角色：%s", name)
			}
			seen[name] = true
			if _, ok := must[name]; ok {
				must[name] = true
			}
			member := TeamMember{Name: character.Name, Element: displayElement(character.Element), Constellation: character.Constellation, Level: character.Level, Role: strings.TrimSpace(draftMember.Role), Reason: strings.TrimSpace(draftMember.Reason)}
			if character.CurrentWeapon != nil {
				member.CurrentWeapon = &CurrentWeapon{Name: character.CurrentWeapon.Name, Level: character.CurrentWeapon.Level, Refinement: character.CurrentWeapon.Refinement}
			}
			members = append(members, member)
		}
		name := strings.TrimSpace(draft.Name)
		if name == "" {
			name = fmt.Sprintf("推荐队伍 %d", index+1)
		}
		rotation := append([]string(nil), draft.Rotation...)
		if rotation == nil {
			rotation = []string{}
		}
		result = append(result, Team{ID: fmt.Sprintf("team-%d", index+1), Name: name, Summary: strings.TrimSpace(draft.Summary), Rotation: rotation, Members: members})
	}
	for name, included := range must {
		if strings.TrimSpace(name) != "" && !included {
			return nil, fmt.Errorf("必选角色未被纳入推荐队伍：%s", name)
		}
	}
	return result, nil
}

// sanitizeEquipment 严格校验第二阶段的实例编号，并丢弃非法推荐。
func sanitizeEquipment(source string, snapshot Snapshot, teams []Team, response equipmentAIResponse, prescreen Prescreen, unusedOnly bool) ([]string, error) {
	if source == "mys" {
		return nil, nil
	}
	weapons := make(map[string]Weapon, len(snapshot.Weapons))
	for _, weapon := range snapshot.Weapons {
		weapons[weapon.InstanceID] = weapon
	}
	artifacts := make(map[string]Artifact, len(snapshot.Artifacts))
	for _, artifact := range snapshot.Artifacts {
		artifacts[artifact.InstanceID] = artifact
	}
	characters := make(map[string]Character, len(snapshot.Characters))
	for _, character := range snapshot.Characters {
		characters[character.Name] = character
	}
	members := make(map[string]*TeamMember)
	for teamIndex := range teams {
		for memberIndex := range teams[teamIndex].Members {
			members[teams[teamIndex].ID+"\x00"+teams[teamIndex].Members[memberIndex].Name] = &teams[teamIndex].Members[memberIndex]
		}
	}
	assignedWeapons := make(map[string]bool)
	assignedArtifacts := make(map[string]bool)
	artifactScores := make(map[string]float64)
	for _, bySlot := range prescreen.Artifacts {
		for _, candidates := range bySlot {
			for _, candidate := range candidates {
				artifactScores[candidate.InstanceID] = candidate.Score
			}
		}
	}
	warnings := make([]string, 0)
	for _, item := range response.Members {
		member := members[item.TeamID+"\x00"+strings.TrimSpace(item.Name)]
		if member == nil {
			warnings = append(warnings, fmt.Sprintf("装备 AI 返回了不存在的队伍成员：%s/%s", item.TeamID, item.Name))
			continue
		}
		if item.WeaponRecommendation != nil {
			recommendation := *item.WeaponRecommendation
			weapon, exists := weapons[recommendation.InstanceID]
			if !exists || assignedWeapons[recommendation.InstanceID] || (recommendation.Action != "keep" && recommendation.Action != "recommend") {
				warnings = append(warnings, fmt.Sprintf("装备 AI 返回了非法武器 instanceId：%s", recommendation.InstanceID))
			} else if unusedOnly && !weapon.Unused {
				warnings = append(warnings, fmt.Sprintf("角色 %s 的武器 %s 未处于未装备状态，已拒绝推荐（unusedOnly=true）", member.Name, recommendation.InstanceID))
			} else if recommendation.Action == "keep" && (characters[member.Name].CurrentWeapon == nil || characters[member.Name].CurrentWeapon.InstanceID != recommendation.InstanceID) {
				warnings = append(warnings, fmt.Sprintf("角色 %s 的 keep 武器不是当前装备：%s", member.Name, recommendation.InstanceID))
			} else if recommendation.Action == "recommend" && !prescreenWeaponAllowed(prescreen, member.Name, recommendation.InstanceID) {
				warnings = append(warnings, fmt.Sprintf("武器 %s 不在角色 %s 的后端预筛候选中", recommendation.InstanceID, member.Name))
			} else {
				assignedWeapons[recommendation.InstanceID] = true
				recommendation.InstanceID = weapon.InstanceID
				recommendation.Name = weapon.Name
				recommendation.Level = weapon.Level
				recommendation.Refinement = weapon.Refinement
				recommendation.Unused = weapon.Unused
				recommendation.FromCharacter = stringPointer(characterNameByKey(snapshot.Characters, weapon.Location))
				if recommendation.Reason == "" {
					recommendation.Reason = "根据角色定位和后端候选排序推荐"
				}
				member.WeaponRecommendation = &recommendation
			}
		}
		if item.ArtifactRecommendation != nil {
			recommendation := *item.ArtifactRecommendation
			warnings = append(warnings, sanitizeArtifactRecommendation(member.Name, &recommendation)...)
			filtered := make([]ArtifactCandidate, 0, min(5, len(recommendation.Candidates)))
			for _, candidate := range recommendation.Candidates {
				if len(filtered) >= 5 {
					warnings = append(warnings, fmt.Sprintf("角色 %s 的圣遗物候选超过 5 件，已截断", member.Name))
					break
				}
				artifact, exists := artifacts[candidate.InstanceID]
				if !exists || assignedArtifacts[candidate.InstanceID] {
					warnings = append(warnings, fmt.Sprintf("装备 AI 返回了非法或重复圣遗物 instanceId：%s", candidate.InstanceID))
					continue
				}
				if !prescreenArtifactAllowed(prescreen, member.Name, artifact.Slot, candidate.InstanceID) {
					warnings = append(warnings, fmt.Sprintf("圣遗物 %s 不在角色 %s 的后端预筛候选中", candidate.InstanceID, member.Name))
					continue
				}
				assignedArtifacts[candidate.InstanceID] = true
				candidate.InstanceID = artifact.InstanceID
				candidate.Slot = artifact.Slot
				candidate.SetName = artifact.SetName
				candidate.Rarity = artifact.Rarity
				candidate.Level = artifact.Level
				candidate.MainStat = artifact.MainStat
				candidate.SubStats = displaySubStats(artifact.SubStats)
				candidate.Unused = artifact.Unused
				candidate.FromCharacter = stringPointer(characterNameByKey(snapshot.Characters, artifact.Location))
				candidate.Score = artifactScores[artifact.InstanceID]
				filtered = append(filtered, candidate)
			}
			recommendation.Candidates = filtered
			member.ArtifactRecommendation = &recommendation
		}
	}
	return warnings, nil
}

// sanitizeArtifactRecommendation 过滤圣遗物推荐中的非法主词条、空白套装和重复套装。
func sanitizeArtifactRecommendation(characterName string, recommendation *ArtifactRecommendation) []string {
	warnings := make([]string, 0)
	allowedSlots := map[string]struct{}{"sands": {}, "goblet": {}, "circlet": {}}
	mainStats := make(map[string]string, len(recommendation.MainStats))
	invalidMainStats := make([]string, 0)
	keys := make([]string, 0, len(recommendation.MainStats))
	for key := range recommendation.MainStats {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		slot := strings.TrimSpace(key)
		value := strings.TrimSpace(recommendation.MainStats[key])
		if _, ok := allowedSlots[slot]; !ok || value == "" {
			invalidMainStats = append(invalidMainStats, key)
			continue
		}
		mainStats[slot] = value
	}
	if len(invalidMainStats) > 0 {
		warnings = append(warnings, fmt.Sprintf("角色 %s 的 artifactRecommendation.mainStats 已过滤非法键或空值：%s", characterName, strings.Join(invalidMainStats, "、")))
	}
	recommendation.MainStats = mainStats

	targetSets := make([]string, 0, len(recommendation.TargetSets))
	seenSets := make(map[string]struct{}, len(recommendation.TargetSets))
	filteredBlank := false
	filteredDuplicate := false
	for _, targetSet := range recommendation.TargetSets {
		normalized := strings.TrimSpace(targetSet)
		if normalized == "" {
			filteredBlank = true
			continue
		}
		if _, exists := seenSets[normalized]; exists {
			filteredDuplicate = true
			continue
		}
		seenSets[normalized] = struct{}{}
		targetSets = append(targetSets, normalized)
	}
	if filteredBlank {
		warnings = append(warnings, fmt.Sprintf("角色 %s 的 artifactRecommendation.targetSets 已过滤空白项", characterName))
	}
	if filteredDuplicate {
		warnings = append(warnings, fmt.Sprintf("角色 %s 的 artifactRecommendation.targetSets 已去除重复项", characterName))
	}
	recommendation.TargetSets = targetSets
	return warnings
}

// characterNameByKey 将 GOOD location 转换成真实角色名，拒绝模型自填归属。
func characterNameByKey(characters []Character, key string) string {
	for _, character := range characters {
		if character.Key == key {
			return character.Name
		}
	}
	return ""
}

// prescreenWeaponAllowed 检查武器是否属于该角色候选集。
func prescreenWeaponAllowed(prescreen Prescreen, name, instanceID string) bool {
	for _, item := range prescreen.Weapons[name] {
		if item.InstanceID == instanceID {
			return true
		}
	}
	return false
}

// prescreenArtifactAllowed 检查圣遗物是否属于该角色和部位候选集。
func prescreenArtifactAllowed(prescreen Prescreen, name, slot, instanceID string) bool {
	for _, item := range prescreen.Artifacts[name][slot] {
		if item.InstanceID == instanceID {
			return true
		}
	}
	return false
}

// displayElement 将英文元素键统一为契约中的中文名称。
func displayElement(element string) string {
	switch strings.ToLower(strings.TrimSpace(element)) {
	case "pyro":
		return "火"
	case "hydro":
		return "水"
	case "anemo":
		return "风"
	case "electro":
		return "雷"
	case "dendro":
		return "草"
	case "cryo":
		return "冰"
	case "geo":
		return "岩"
	default:
		return element
	}
}
