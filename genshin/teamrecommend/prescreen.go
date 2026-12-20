package teamrecommend

import (
	"sort"
	"strconv"
	"strings"
)

// Prescreen 是第二阶段 AI 看到的精简候选集。
type Prescreen struct {
	Weapons   map[string][]WeaponCandidate              `json:"weapons"`
	Artifacts map[string]map[string][]ArtifactCandidate `json:"artifacts"`
}

// WeaponCandidate 是按角色武器类型筛选后的武器候选。
type WeaponCandidate struct {
	InstanceID    string `json:"instanceId"`
	Key           string `json:"key,omitempty"`
	Name          string `json:"name"`
	Type          string `json:"type,omitempty"`
	Level         int    `json:"level"`
	Refinement    int    `json:"refinement"`
	Rarity        int    `json:"rarity"`
	FromCharacter string `json:"fromCharacter,omitempty"`
	Unused        bool   `json:"unused"`
	MechanicNote  string `json:"mechanicNote,omitempty"`
}

// BuildPrescreen 使用确定性规则压缩装备候选，避免第二阶段上下文无限增长。
func BuildPrescreen(snapshot Snapshot, unusedOnly bool) Prescreen {
	result := Prescreen{Weapons: make(map[string][]WeaponCandidate), Artifacts: make(map[string]map[string][]ArtifactCandidate)}
	characterNames := make(map[string]string, len(snapshot.Characters))
	for _, character := range snapshot.Characters {
		characterNames[character.Key] = character.Name
	}
	for _, character := range snapshot.Characters {
		candidates := make([]WeaponCandidate, 0)
		for _, weapon := range snapshot.Weapons {
			if unusedOnly && !weapon.Unused {
				continue
			}
			if character.WeaponType != "" && !sameWeaponType(character.WeaponType, weapon.Type) {
				continue
			}
			from := characterNames[weapon.Location]
			mechanicNote := weapon.MechanicNote
			if mechanicNote == "" {
				mechanicNote = weaponMechanicNote(weapon)
			}
			candidates = append(candidates, WeaponCandidate{InstanceID: weapon.InstanceID, Key: weapon.Key, Name: weapon.Name, Type: weapon.Type, Level: weapon.Level, Refinement: weapon.Refinement, Rarity: weapon.Rarity, FromCharacter: from, Unused: weapon.Unused, MechanicNote: mechanicNote})
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			left, right := weaponScore(candidates[i], character), weaponScore(candidates[j], character)
			if left != right {
				return left > right
			}
			return candidates[i].InstanceID < candidates[j].InstanceID
		})
		if len(candidates) > 8 {
			candidates = candidates[:8]
		}
		result.Weapons[character.Name] = candidates

		bySlot := make(map[string][]ArtifactCandidate)
		for _, artifact := range snapshot.Artifacts {
			if unusedOnly && !artifact.Unused {
				continue
			}
			candidate := artifactCandidate(artifact, characterNames, character.Name)
			candidate.Score = artifactScore(artifact, character)
			bySlot[artifact.Slot] = append(bySlot[artifact.Slot], candidate)
		}
		for slot, items := range bySlot {
			sort.SliceStable(items, func(i, j int) bool {
				if items[i].Score != items[j].Score {
					return items[i].Score > items[j].Score
				}
				return items[i].InstanceID < items[j].InstanceID
			})
			if len(items) > 4 {
				items = items[:4]
			}
			bySlot[slot] = items
		}
		result.Artifacts[character.Name] = bySlot
	}
	return result
}

// RestrictPrescreen 只保留已选队伍的候选，并按全局上限压缩装备 AI 上下文。
func RestrictPrescreen(prescreen Prescreen, teams []Team) Prescreen {
	result := Prescreen{Weapons: make(map[string][]WeaponCandidate), Artifacts: make(map[string]map[string][]ArtifactCandidate)}
	seenCharacters := make(map[string]bool)
	for _, team := range teams {
		for _, member := range team.Members {
			if seenCharacters[member.Name] {
				continue
			}
			seenCharacters[member.Name] = true
			weapons := append([]WeaponCandidate(nil), prescreen.Weapons[member.Name]...)
			if len(weapons) > 6 {
				weapons = weapons[:6]
			}
			result.Weapons[member.Name] = weapons
			result.Artifacts[member.Name] = make(map[string][]ArtifactCandidate)
			for slot, items := range prescreen.Artifacts[member.Name] {
				items = append([]ArtifactCandidate(nil), items...)
				if len(items) > 3 {
					items = items[:3]
				}
				result.Artifacts[member.Name][slot] = items
			}
		}
	}
	// 按候选评分全局限量，重复出现在不同角色列表中的同一圣遗物只计一次。
	type artifactRef struct {
		name      string
		slot      string
		candidate ArtifactCandidate
	}
	refs := make([]artifactRef, 0)
	for name, bySlot := range result.Artifacts {
		for slot, items := range bySlot {
			for _, item := range items {
				refs = append(refs, artifactRef{name: name, slot: slot, candidate: item})
			}
		}
	}
	sort.SliceStable(refs, func(i, j int) bool {
		if refs[i].candidate.Score != refs[j].candidate.Score {
			return refs[i].candidate.Score > refs[j].candidate.Score
		}
		if refs[i].candidate.InstanceID != refs[j].candidate.InstanceID {
			return refs[i].candidate.InstanceID < refs[j].candidate.InstanceID
		}
		if refs[i].name != refs[j].name {
			return refs[i].name < refs[j].name
		}
		return refs[i].slot < refs[j].slot
	})
	allowed := make(map[string]bool)
	for _, ref := range refs {
		if len(allowed) >= 80 {
			break
		}
		allowed[ref.candidate.InstanceID] = true
	}
	for name, bySlot := range result.Artifacts {
		for slot, items := range bySlot {
			filtered := items[:0]
			for _, item := range items {
				if allowed[item.InstanceID] {
					filtered = append(filtered, item)
				}
			}
			result.Artifacts[name][slot] = filtered
		}
	}
	return result
}

// artifactCandidate 将内部圣遗物转换成第二阶段可读的摘要。
func artifactCandidate(artifact Artifact, characterNames map[string]string, characterName string) ArtifactCandidate {
	from := characterNames[artifact.Location]
	if from == "" && artifact.Location != "" {
		from = artifact.Location
	}
	return ArtifactCandidate{InstanceID: artifact.InstanceID, Slot: artifact.Slot, SetName: artifact.SetName, Rarity: artifact.Rarity, Level: artifact.Level, MainStat: artifact.MainStat, SubStats: displaySubStats(artifact.SubStats), FromCharacter: stringPointer(from), Unused: artifact.Unused, Reason: "后端按等级、星级和有效副词条预筛选"}
}

// artifactScore 以部位主词条、套装名称和有效副词条组成稳定分数。
func artifactScore(artifact Artifact, character Character) float64 {
	score := float64(artifact.Rarity*12 + artifact.Level)
	if artifact.Level >= 20 {
		score += 10
	}
	if strings.Contains(artifact.SetName, "剧团") || strings.Contains(artifact.SetName, "绝缘") || strings.Contains(artifact.SetName, "黄金") {
		score += 4
	}
	main := strings.ToLower(artifact.MainStat)
	if artifact.Slot == "flower" && strings.Contains(main, "生命") {
		score += 8
	}
	if artifact.Slot == "plume" && strings.Contains(main, "攻击") {
		score += 8
	}
	if artifact.Slot == "sands" && usefulMainStat(main, character) {
		score += 8
	}
	if artifact.Slot == "goblet" && (strings.Contains(main, "元素伤害") || strings.Contains(main, elementName(character.Element))) {
		score += 8
	}
	if artifact.Slot == "circlet" && (strings.Contains(main, "暴击") || strings.Contains(main, "治疗")) {
		score += 8
	}
	for _, sub := range artifact.SubStats {
		key := strings.ToLower(sub.Key)
		switch {
		case strings.Contains(key, "crit") || strings.Contains(key, "暴击"):
			score += 6
		case strings.Contains(key, "ener") || strings.Contains(key, "充能") || strings.Contains(key, "mastery") || strings.Contains(key, "精通"):
			score += 4
		case strings.Contains(key, "atk") || strings.Contains(key, "hp") || strings.Contains(key, "def"):
			score += 2
		}
	}
	return score
}

// usefulMainStat 按角色元素给出通用的主词条偏好。
func usefulMainStat(main string, character Character) bool {
	return strings.Contains(main, "攻击") || strings.Contains(main, "生命") || strings.Contains(main, "防御") || strings.Contains(main, "充能") || strings.Contains(main, "精通") || strings.Contains(main, elementName(character.Element))
}

// weaponScore 对高星级、高等级和精炼等级给予确定性排序。
func weaponScore(weapon WeaponCandidate, character Character) int {
	score := weapon.Rarity*10000 + weapon.Level*10 + weapon.Refinement
	if characterNeedsUtility(character) && weapon.MechanicNote != "" {
		score += 120
	}
	return score
}

// sameWeaponType 兼容 GOOD 英文类型和旧快照中的中文类型。
func sameWeaponType(left, right string) bool {
	left, right = strings.ToLower(strings.TrimSpace(left)), strings.ToLower(strings.TrimSpace(right))
	aliases := map[string]string{"sword": "sword", "单手剑": "sword", "claymore": "claymore", "双手剑": "claymore", "bow": "bow", "弓": "bow", "polearm": "polearm", "长柄武器": "polearm", "catalyst": "catalyst", "法器": "catalyst"}
	if aliases[left] == "" || aliases[right] == "" {
		return left == right
	}
	return aliases[left] == aliases[right]
}

// displaySubStats 将副词条转换成紧凑中文展示文本。
func displaySubStats(items []SubStat) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		name, percent := artifactStatLabel(item.Key)
		value := formatFloat(item.Value)
		if percent {
			value += "%"
		}
		result = append(result, name+"+"+value)
	}
	return result
}

// artifactStatLabel 将 GOOD 圣遗物属性键转换为中文展示名称和百分号标记。
func artifactStatLabel(key string) (string, bool) {
	labels := map[string]struct {
		name    string
		percent bool
	}{
		"hp": {"生命值", false}, "atk": {"攻击力", false}, "def": {"防御力", false},
		"hp_": {"生命值", true}, "atk_": {"攻击力", true}, "def_": {"防御力", true},
		"eleMas": {"元素精通", false}, "enerRech_": {"元素充能效率", true},
		"critRate_": {"暴击率", true}, "critDMG_": {"暴击伤害", true}, "heal_": {"治疗加成", true},
		"physical_dmg_": {"物理伤害加成", true}, "pyro_dmg_": {"火元素伤害加成", true},
		"hydro_dmg_": {"水元素伤害加成", true}, "anemo_dmg_": {"风元素伤害加成", true},
		"electro_dmg_": {"雷元素伤害加成", true}, "dendro_dmg_": {"草元素伤害加成", true},
		"cryo_dmg_": {"冰元素伤害加成", true}, "geo_dmg_": {"岩元素伤害加成", true},
	}
	if label, exists := labels[key]; exists {
		return label.name, label.percent
	}
	return key, false
}

// elementName 将元素键转成评分规则可匹配的中文名称。
func elementName(element string) string {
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

// stringPointer 只为非空归属生成指针，保持 JSON 的 null 语义。
func stringPointer(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

// formatFloat 统一副词条展示的小数位，避免第二阶段看到过长浮点数。
func formatFloat(value float64) string {
	text := strconv.FormatFloat(value, 'f', 1, 64)
	return text
}
