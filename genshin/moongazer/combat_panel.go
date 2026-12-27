package moongazer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// CombatPanelUID 描述望月库中一个包含角色快照的 UID。
type CombatPanelUID struct {
	UID     string `json:"uid"`
	Label   string `json:"label"`
	TakenAt int64  `json:"takenAt"`
}

// CombatPanelWeapon 保存与米游社面板兼容的武器摘要。
type CombatPanelWeapon struct {
	ID         int    `json:"id,omitempty"`
	Name       string `json:"name"`
	Type       string `json:"type,omitempty"`
	Level      int    `json:"level"`
	AffixLevel int    `json:"affix_level"`
	Rarity     int    `json:"rarity,omitempty"`
}

// CombatPanelSkill 保存望月 GOOD 中的天赋名称和当前等级。
type CombatPanelSkill struct {
	Name         string `json:"name"`
	LevelCurrent int    `json:"level_current"`
}

// CombatPanelConstellation 保存一个命座的名称和效果文本。
type CombatPanelConstellation struct {
	Pos    int    `json:"pos"`
	Name   string `json:"name"`
	Effect string `json:"effect"`
}

// CombatPanelSubStat 保存圣遗物副词条的 GOOD 属性键和值。
type CombatPanelSubStat struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
}

// CombatPanelRelic 保存一个圣遗物的套装、部位和主副词条。
type CombatPanelRelic struct {
	SetName      string               `json:"set_name"`
	PosName      string               `json:"pos_name"`
	Level        int                  `json:"level,omitempty"`
	Rarity       int                  `json:"rarity,omitempty"`
	MainStatKey  string               `json:"main_stat_key,omitempty"`
	MainStatName string               `json:"main_stat_name,omitempty"`
	SubStats     []CombatPanelSubStat `json:"substats,omitempty"`
	SetEffects   []string             `json:"set_effects,omitempty"`
}

// CombatPanelCharacter 保存望月角色并整理为米游社面板使用的字段形状。
type CombatPanelCharacter struct {
	ID                      int                        `json:"id"`
	Key                     string                     `json:"key,omitempty"`
	Name                    string                     `json:"name"`
	Element                 string                     `json:"element,omitempty"`
	Level                   int                        `json:"level"`
	ActivedConstellationNum int                        `json:"actived_constellation_num"`
	Weapon                  *CombatPanelWeapon         `json:"weapon,omitempty"`
	Skills                  []CombatPanelSkill         `json:"skills,omitempty"`
	Constellations          []CombatPanelConstellation `json:"constellations,omitempty"`
	Relics                  []CombatPanelRelic         `json:"relics,omitempty"`
}

// CombatPanelTeam 描述望月快照中的游戏内队伍（gi_wardrobe.teams）。
type CombatPanelTeam struct {
	Slot       int      `json:"slot"`
	Name       string   `json:"name"`
	Characters []string `json:"characters"`
	Current    bool     `json:"current"`
}

// CombatPanelData 是战斗策略和面板预览共用的望月数据结果。
type CombatPanelData struct {
	Configured  bool                   `json:"configured"`
	UIDs        []CombatPanelUID       `json:"uids"`
	SelectedUID string                 `json:"selectedUid"`
	TakenAt     int64                  `json:"takenAt"`
	Characters  []CombatPanelCharacter `json:"characters"`
	Teams       []CombatPanelTeam      `json:"teams"`
}

// goodCombatCharacter 是望月 GOOD v3 角色记录的最小读取结构。
type goodCombatCharacter struct {
	Key           string `json:"key"`
	Level         int    `json:"level"`
	Constellation int    `json:"constellation"`
	Talent        struct {
		Auto  int `json:"auto"`
		Skill int `json:"skill"`
		Burst int `json:"burst"`
	} `json:"talent"`
}

// goodCombatWeapon 是望月 GOOD 武器记录的最小读取结构。
type goodCombatWeapon struct {
	Key        string `json:"key"`
	Level      int    `json:"level"`
	Ascension  int    `json:"ascension"`
	Refinement int    `json:"refinement"`
	Location   string `json:"location"`
	Rarity     int    `json:"rarity"`
}

// goodCombatArtifact 是望月 GOOD 圣遗物记录的最小读取结构。
type goodCombatArtifact struct {
	SetKey      string               `json:"setKey"`
	SlotKey     string               `json:"slotKey"`
	Level       int                  `json:"level"`
	Rarity      int                  `json:"rarity"`
	MainStatKey string               `json:"mainStatKey"`
	Location    string               `json:"location"`
	SubStats    []CombatPanelSubStat `json:"substats"`
	// 新版 GOOD 的可选词条与标记字段仅用于增量兼容。
	UnactivatedSubstats []CombatPanelSubStat `json:"unactivatedSubstats"`
	AstralMark          bool                 `json:"astralMark"`
	ElixirCrafted       bool                 `json:"elixirCrafted"`
	LegacyElixerCrafted bool                 `json:"elixerCrafted"`
}

// goodCombatWardrobe 是望月快照中记录游戏内队伍的最小读取结构。
type goodCombatWardrobe struct {
	Teams       map[string]json.RawMessage `json:"teams"`
	CurrentTeam *int                       `json:"currentTeam"`
}

// goodCombatTeamEntry 是 gi_wardrobe.teams 单槽位的最小读取结构。
type goodCombatTeamEntry struct {
	Name       string            `json:"name"`
	Characters []json.RawMessage `json:"characters"`
}

// goodCombatExport 是 GOOD 快照中与战斗策略有关的字段。
type goodCombatExport struct {
	Format     string                `json:"format"`
	Version    int                   `json:"version"`
	GIWardrobe *goodCombatWardrobe   `json:"gi_wardrobe"`
	Characters []goodCombatCharacter `json:"characters"`
	Weapons    []goodCombatWeapon    `json:"weapons"`
	Artifacts  []goodCombatArtifact  `json:"artifacts"`
}

// LoadCombatPanelSnapshot 从 ABGI 共享配置定位望月数据库并读取最新完整角色快照。
// uid 为空时使用最近一次包含角色数据的 UID；望月未配置或没有角色快照时返回 Configured=false。
func LoadCombatPanelSnapshot(ctx context.Context, configDB *sql.DB, uid string) (CombatPanelData, error) {
	result := emptyCombatPanelData()
	if configDB == nil {
		return result, nil
	}
	dir, err := (&projectConfig{db: configDB}).load(ctx)
	if err != nil {
		return result, err
	}
	if strings.TrimSpace(dir) == "" {
		return result, nil
	}
	store, err := Open(ctx, dir)
	if errors.Is(err, errDatabaseMissing) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer store.Close()

	snapshots, err := store.Snapshots(ctx)
	if err != nil {
		return result, err
	}
	candidates := collectCombatPanelSnapshots(snapshots)
	if len(candidates) == 0 {
		return result, nil
	}
	result.Configured = true
	result.UIDs = make([]CombatPanelUID, 0, len(candidates))
	for _, candidate := range candidates {
		result.UIDs = append(result.UIDs, CombatPanelUID{UID: candidate.UID, Label: "UID " + candidate.UID, TakenAt: candidate.TakenAt})
	}

	requestedUID := strings.TrimSpace(uid)
	if requestedUID != "" && !combatPanelUIDExists(result.UIDs, requestedUID) {
		return result, fmt.Errorf("望月没有包含角色数据的 UID：%s", requestedUID)
	}
	for _, candidate := range candidates {
		if requestedUID != "" && candidate.UID != requestedUID {
			continue
		}
		for _, snapshot := range candidate.Snapshots {
			raw, exportErr := store.Export(ctx, snapshot.ID)
			if exportErr != nil || len(raw) == 0 {
				continue
			}
			characters, teams, ok := decodeCombatPanelExport(raw)
			if !ok || len(characters) == 0 {
				continue
			}
			result.SelectedUID = candidate.UID
			result.TakenAt = snapshot.TakenAt
			result.Characters = characters
			result.Teams = teams
			return result, nil
		}
		if requestedUID != "" {
			break
		}
	}
	// 只有成功导出至少一个完整角色数组时，才把望月标记为可用数据源。
	return emptyCombatPanelData(), nil
}

// emptyCombatPanelData 保证接口空结果中的数组稳定为 []，便于前端直接遍历。
func emptyCombatPanelData() CombatPanelData {
	return CombatPanelData{UIDs: []CombatPanelUID{}, Characters: []CombatPanelCharacter{}, Teams: []CombatPanelTeam{}}
}

type combatPanelSnapshotGroup struct {
	UID       string
	TakenAt   int64
	Snapshots []Snapshot
}

// collectCombatPanelSnapshots 按快照倒序为每个 UID 收集所有有角色数据的候选快照。
func collectCombatPanelSnapshots(snapshots []Snapshot) []combatPanelSnapshotGroup {
	groups := make([]combatPanelSnapshotGroup, 0)
	indexes := make(map[string]int)
	for _, snapshot := range snapshots {
		if snapshot.UID == nil || *snapshot.UID <= 0 || snapshot.Summary.Characters <= 0 {
			continue
		}
		uid := strconv.FormatInt(*snapshot.UID, 10)
		index, exists := indexes[uid]
		if !exists {
			indexes[uid] = len(groups)
			groups = append(groups, combatPanelSnapshotGroup{UID: uid, TakenAt: snapshot.TakenAt})
			index = len(groups) - 1
		}
		groups[index].Snapshots = append(groups[index].Snapshots, snapshot)
	}
	return groups
}

// combatPanelUIDExists 检查请求的 UID 是否属于当前望月角色快照列表。
func combatPanelUIDExists(items []CombatPanelUID, uid string) bool {
	for _, item := range items {
		if item.UID == uid {
			return true
		}
	}
	return false
}

// decodeCombatPanelExport 将望月完整 GOOD 导出转换为前端和 AI 共用的角色数组与游戏内队伍。
func decodeCombatPanelExport(raw json.RawMessage) ([]CombatPanelCharacter, []CombatPanelTeam, bool) {
	var export goodCombatExport
	if err := json.Unmarshal(raw, &export); err != nil || export.Format != "GOOD" || export.Version < 1 || export.Version > 3 {
		return nil, []CombatPanelTeam{}, false
	}
	weaponsByCharacter := make(map[string]goodCombatWeapon)
	for _, weapon := range export.Weapons {
		location := strings.TrimSpace(weapon.Location)
		if location != "" {
			weaponsByCharacter[location] = weapon
		}
	}
	artifactsByCharacter := make(map[string][]goodCombatArtifact)
	for _, artifact := range export.Artifacts {
		location := strings.TrimSpace(artifact.Location)
		if location != "" {
			artifactsByCharacter[location] = append(artifactsByCharacter[location], artifact)
		}
	}
	result := make([]CombatPanelCharacter, 0, len(export.Characters))
	travelerName := ""
	for _, character := range export.Characters {
		key := strings.TrimSpace(character.Key)
		if key == "" {
			continue
		}
		data, _ := gameCharacterDataForKey(key)
		name := data.Name
		if name == "" {
			name = key
		}
		if travelerName == "" && strings.HasPrefix(key, "Traveler") {
			travelerName = name
		}
		item := CombatPanelCharacter{ID: combatPanelCharacterID(key, data.ID), Key: key, Name: name, Element: titleCombatElement(data.Element), Level: character.Level, ActivedConstellationNum: character.Constellation}
		item.Skills = []CombatPanelSkill{{Name: data.Skills[0], LevelCurrent: character.Talent.Auto}, {Name: data.Skills[1], LevelCurrent: character.Talent.Skill}, {Name: data.Skills[2], LevelCurrent: character.Talent.Burst}}
		for _, constellation := range data.Constellations {
			if constellation.Pos <= character.Constellation {
				item.Constellations = append(item.Constellations, CombatPanelConstellation{Pos: constellation.Pos, Name: constellation.Name, Effect: constellation.Effect})
			}
		}
		if weapon, exists := weaponsByCharacter[key]; exists {
			item.Weapon = buildCombatPanelWeapon(weapon)
		}
		item.Relics = buildCombatPanelRelics(artifactsByCharacter[key])
		result = append(result, item)
	}
	teams := decodeCombatPanelTeams(export.GIWardrobe, travelerName)
	return result, teams, len(result) > 0
}

// decodeCombatPanelTeams 解析望月快照中的 gi_wardrobe.teams，仅保留合法槽位且含有效成员的游戏队伍。
func decodeCombatPanelTeams(wardrobe *goodCombatWardrobe, travelerName string) []CombatPanelTeam {
	if wardrobe == nil || len(wardrobe.Teams) == 0 {
		return []CombatPanelTeam{}
	}
	if travelerName == "" {
		travelerName = "旅行者"
	}
	teams := make([]CombatPanelTeam, 0, len(wardrobe.Teams))
	for slotKey, rawEntry := range wardrobe.Teams {
		if !isASCIIUnsignedInt(slotKey) {
			continue
		}
		slot, err := strconv.Atoi(slotKey)
		if err != nil || slot <= 0 {
			continue
		}
		var entry goodCombatTeamEntry
		if err := json.Unmarshal(rawEntry, &entry); err != nil {
			continue
		}
		seen := make(map[string]struct{}, 4)
		characters := make([]string, 0, 4)
		for _, rawChar := range entry.Characters {
			var charKey string
			if err := json.Unmarshal(rawChar, &charKey); err != nil {
				continue
			}
			charKey = strings.TrimSpace(charKey)
			if charKey == "" {
				continue
			}
			name := resolveCombatPanelTeamCharacterName(charKey, travelerName)
			if name == "" {
				continue
			}
			if _, exists := seen[name]; exists {
				continue
			}
			seen[name] = struct{}{}
			characters = append(characters, name)
			if len(characters) == 4 {
				break
			}
		}
		if len(characters) == 0 {
			continue
		}
		current := wardrobe.CurrentTeam != nil && slot == *wardrobe.CurrentTeam
		teams = append(teams, CombatPanelTeam{
			Slot:       slot,
			Name:       strings.TrimSpace(entry.Name),
			Characters: characters,
			Current:    current,
		})
	}
	sortCombatPanelTeamsBySlot(teams)
	return teams
}

// resolveCombatPanelTeamCharacterName 将游戏队伍中的 GOOD 角色键转换为官方中文名。
func resolveCombatPanelTeamCharacterName(key string, travelerName string) string {
	if key == "Traveler" || strings.HasPrefix(key, "Traveler") {
		return travelerName
	}
	if data, ok := gameCharacterDataForKey(key); ok && strings.TrimSpace(data.Name) != "" {
		return strings.TrimSpace(data.Name)
	}
	return key
}

// isASCIIUnsignedInt 检查槽位键是否仅包含 ASCII 数字。
func isASCIIUnsignedInt(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

// sortCombatPanelTeamsBySlot 按槽位号升序排列队伍列表。
func sortCombatPanelTeamsBySlot(teams []CombatPanelTeam) {
	for i := 1; i < len(teams); i++ {
		cur := teams[i]
		j := i - 1
		for j >= 0 && teams[j].Slot > cur.Slot {
			teams[j+1] = teams[j]
			j--
		}
		teams[j+1] = cur
	}
}

// combatPanelCharacterID 兼容旅行者的不同元素 key 共用游戏角色编号。
func combatPanelCharacterID(key string, catalogID int) int {
	if strings.HasPrefix(key, "Traveler") {
		return 10000005
	}
	return catalogID
}

// buildCombatPanelWeapon 将 GOOD 武器 key 转换为米游社风格的武器对象。
func buildCombatPanelWeapon(raw goodCombatWeapon) *CombatPanelWeapon {
	data := moongazerWeaponData[raw.Key]
	name := data.Name
	if name == "" {
		name = raw.Key
	}
	id := int(weaponIDByKey(raw.Key))
	return &CombatPanelWeapon{ID: id, Name: name, Type: data.Type, Level: raw.Level, AffixLevel: raw.Refinement, Rarity: raw.Rarity}
}

// weaponIDByKey 使用望月内嵌物品表补充 GOOD 武器编号。
func weaponIDByKey(key string) int64 {
	items, err := loadWishIDs()
	if err != nil {
		return 0
	}
	if id := items.Weapons[key]; id != 0 {
		return id
	}
	for name, id := range items.Weapons {
		if strings.EqualFold(strings.ReplaceAll(name, " ", ""), strings.ReplaceAll(key, " ", "")) {
			return id
		}
	}
	return 0
}

// buildCombatPanelRelics 将 GOOD 圣遗物转换为前端兼容字段并附加套装效果。
func buildCombatPanelRelics(items []goodCombatArtifact) []CombatPanelRelic {
	if len(items) == 0 {
		return []CombatPanelRelic{}
	}
	setCounts := make(map[string]int)
	for _, item := range items {
		setCounts[item.SetKey]++
	}
	result := make([]CombatPanelRelic, 0, len(items))
	for _, item := range items {
		setData := moongazerArtifactSetData[item.SetKey]
		setName := setData.Name
		if setName == "" {
			setName = item.SetKey
		}
		stats := append([]CombatPanelSubStat(nil), item.SubStats...)
		stats = append(stats, item.UnactivatedSubstats...)
		relic := CombatPanelRelic{SetName: setName, PosName: combatPanelRelicPosition(item.SlotKey), Level: item.Level, Rarity: item.Rarity, MainStatKey: item.MainStatKey, MainStatName: combatPanelStatName(item.MainStatKey), SubStats: stats}
		for _, effect := range setData.Effects {
			if setCounts[item.SetKey] >= effect.Need {
				relic.SetEffects = append(relic.SetEffects, fmt.Sprintf("%d件：%s", effect.Need, effect.Text))
			}
		}
		result = append(result, relic)
	}
	return result
}

// combatPanelRelicPosition 将 GOOD 部位键转换为中文部位名称。
func combatPanelRelicPosition(key string) string {
	switch key {
	case "flower":
		return "生之花"
	case "plume":
		return "死之羽"
	case "sands":
		return "时之沙"
	case "goblet":
		return "空之杯"
	case "circlet":
		return "理之冠"
	default:
		return key
	}
}

// combatPanelStatName 将 GOOD 主词条键转换为中文展示名，未知键保留原文。
func combatPanelStatName(key string) string {
	stats := map[string]string{"hp": "生命值", "atk": "攻击力", "def": "防御力", "hp_": "生命值%", "atk_": "攻击力%", "def_": "防御力%", "eleMas": "元素精通", "enerRech_": "元素充能效率%", "critRate_": "暴击率%", "critDMG_": "暴击伤害%", "heal_": "治疗加成%", "physical_dmg_": "物理伤害%", "pyro_dmg_": "火元素伤害%", "hydro_dmg_": "水元素伤害%", "anemo_dmg_": "风元素伤害%", "electro_dmg_": "雷元素伤害%", "dendro_dmg_": "草元素伤害%", "cryo_dmg_": "冰元素伤害%", "geo_dmg_": "岩元素伤害%"}
	if name := stats[key]; name != "" {
		return name
	}
	return key
}

// titleCombatElement 让 GOOD 的英文元素键与米游社面板显示保持一致。
func titleCombatElement(element string) string {
	if element == "" {
		return ""
	}
	return strings.ToUpper(element[:1]) + element[1:]
}
