package Mihoyo

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ArtifactScoreResult struct {
	Mark       string                     `json:"mark"`
	RawMark    float64                    `json:"_mark"`
	MarkClass  string                     `json:"markClass"`
	ClassTitle string                     `json:"classTitle,omitempty"`
	Sets       []string                   `json:"sets,omitempty"`
	Names      []string                   `json:"names,omitempty"`
	Imgs       []string                   `json:"imgs,omitempty"`
	CharWeight map[string]float64         `json:"charWeight,omitempty"`
	Artis      []ArtifactPieceScoreResult `json:"artis,omitempty"`
	Version    string                     `json:"version,omitempty"`   // 保存实际执行的喵喵规则版本。
	Source     string                     `json:"source,omitempty"`    // 区分内置快照、同步缓存和兼容规则。
	UpdatedAt  time.Time                  `json:"updatedAt,omitempty"` // 保存规则快照更新时间，与角色面板时间分开。
}

type ArtifactPieceScoreResult struct {
	Name      string                   `json:"name,omitempty"`
	Set       string                   `json:"set,omitempty"`
	Level     int                      `json:"level,omitempty"`
	Mark      string                   `json:"mark"`
	RawMark   float64                  `json:"_mark"`
	MarkClass string                   `json:"markClass"`
	Main      ArtifactAttributeScore   `json:"main"`
	Attrs     []ArtifactAttributeScore `json:"attrs,omitempty"`
	Img       string                   `json:"img,omitempty"`
}

type ArtifactAttributeScore struct {
	Key     string  `json:"key,omitempty"`
	Value   string  `json:"value,omitempty"`
	Mark    string  `json:"mark,omitempty"`
	RawMark float64 `json:"_mark,omitempty"`
}

type artifactAttrDef struct {
	Key    string
	Title  string
	Format string
	Value  float64
	Base   string
}

type artifactScoreAttr struct {
	Key       string
	Title     string
	Weight    float64
	FixWeight float64
	Mark      float64
}

type artifactScoreConfig struct {
	Attrs      map[string]artifactScoreAttr
	PosMaxMark map[string]float64
}

const artifactBasicNum = 3.885

var artifactAttrDefs = map[string]artifactAttrDef{
	"atk":      {Key: "atk", Title: "攻击力%", Format: "pct", Value: artifactBasicNum * 1.5},
	"atkPlus":  {Key: "atkPlus", Title: "攻击力", Format: "flat", Value: artifactBasicNum * 5, Base: "atk"},
	"def":      {Key: "def", Title: "防御力%", Format: "pct", Value: artifactBasicNum * 1.875},
	"defPlus":  {Key: "defPlus", Title: "防御力", Format: "flat", Value: artifactBasicNum * 6, Base: "def"},
	"hp":       {Key: "hp", Title: "生命值%", Format: "pct", Value: artifactBasicNum * 1.5},
	"hpPlus":   {Key: "hpPlus", Title: "生命值", Format: "flat", Value: artifactBasicNum * 1.875 * 41, Base: "hp"},
	"cpct":     {Key: "cpct", Title: "暴击率", Format: "pct", Value: artifactBasicNum * 1},
	"cdmg":     {Key: "cdmg", Title: "暴击伤害", Format: "pct", Value: artifactBasicNum * 2},
	"mastery":  {Key: "mastery", Title: "元素精通", Format: "flat", Value: artifactBasicNum * 6},
	"recharge": {Key: "recharge", Title: "元素充能效率", Format: "pct", Value: artifactBasicNum / 0.6},
	"dmg":      {Key: "dmg", Title: "元素伤害加成", Format: "pct", Value: artifactBasicNum * 1.5},
	"phy":      {Key: "phy", Title: "物理伤害加成", Format: "pct", Value: artifactBasicNum * 1.875},
	"heal":     {Key: "heal", Title: "治疗加成", Format: "pct", Value: artifactBasicNum * 1.5 / 1.3},
}

var artifactMainAttrCandidates = map[int][]string{
	3: {"atk", "def", "hp", "mastery", "recharge"},
	4: {"atk", "def", "hp", "mastery", "dmg", "phy"},
	5: {"atk", "def", "hp", "mastery", "heal", "cpct", "cdmg"},
}

var artifactSubAttrCandidates = []string{"atk", "atkPlus", "def", "defPlus", "hp", "hpPlus", "mastery", "recharge", "cpct", "cdmg"}

var artifactMainStarEff = map[int]float64{
	1: 0.21,
	2: 0.36,
	3: 0.60,
	4: 0.90,
	5: 1.00,
}

func ArtifactScoreClass(score float64) string {
	switch {
	case score < 7:
		return "D"
	case score < 14:
		return "C"
	case score < 21:
		return "B"
	case score < 28:
		return "A"
	case score < 35:
		return "S"
	case score < 42:
		return "SS"
	case score < 49:
		return "SSS"
	case score < 56:
		return "ACE"
	default:
		return "MAX"
	}
}

// scoreAvatarArtifactsLegacy 在同步规则无法执行时保留原有评分兼容路径。
func scoreAvatarArtifactsLegacy(avatar GenshinAvatar) *ArtifactScoreResult {
	if avatar.Build == nil || len(avatar.Build.Reliquaries) == 0 {
		return nil
	}

	weights := resolveMiaoArtifactWeights(avatar)
	scoreCfg := buildArtifactScoreConfig(weights)
	if len(scoreCfg.Attrs) == 0 {
		return nil
	}

	reliquaries := append([]GenshinReliquary(nil), avatar.Build.Reliquaries...)
	sort.Slice(reliquaries, func(i, j int) bool {
		if reliquaries[i].Pos == reliquaries[j].Pos {
			return reliquaries[i].ID < reliquaries[j].ID
		}
		return reliquaries[i].Pos < reliquaries[j].Pos
	})

	pieces := make([]ArtifactPieceScoreResult, 0, len(reliquaries))
	names := make([]string, 0, len(reliquaries))
	imgs := make([]string, 0, len(reliquaries))
	total := 0.0

	for _, reliquary := range reliquaries {
		piece := buildArtifactPieceScore(reliquary, scoreCfg, avatar)
		total += piece.RawMark
		names = append(names, reliquary.Name)
		if icon := strings.TrimSpace(reliquary.Icon); icon != "" {
			imgs = append(imgs, icon)
		}
		pieces = append(pieces, piece)
	}

	rawTotal := roundArtifactScore(total)
	avgScore := 0.0
	if len(reliquaries) > 0 {
		avgScore = rawTotal / float64(len(reliquaries))
	}

	return &ArtifactScoreResult{
		Mark:       formatArtifactMark(rawTotal),
		RawMark:    rawTotal,
		MarkClass:  ArtifactScoreClass(avgScore),
		ClassTitle: buildArtifactClassTitle(weights, avatar.Name),
		Sets:       collectArtifactSetNames(reliquaries),
		Names:      names,
		Imgs:       imgs,
		CharWeight: buildArtifactCharWeight(weights),
		Artis:      pieces,
	}
}

func buildArtifactPieceScore(reliquary GenshinReliquary, scoreCfg artifactScoreConfig, avatar GenshinAvatar) ArtifactPieceScoreResult {
	mainScoreKey := artifactScoreKeyForMainForAvatar(reliquary, avatar)
	mainDisplayKey, mainDisplayTitle := artifactDisplayKeyAndTitle(reliquary.MainPropID)
	mainValue := artifactMainValue(reliquary)
	mainScore := 0.0
	fixPct := 1.0
	total := 0.0

	if reliquary.Pos >= 3 && mainScoreKey != "" {
		if mainAttr, ok := scoreCfg.Attrs[mainScoreKey]; ok {
			mainScore = mainAttr.Mark * mainValue
			total += mainScore / 4
			if mainScoreKey != "recharge" {
				mainMax := scoreCfg.PosMaxMark["m"+strconv.Itoa(reliquary.Pos)]
				if mainMax > 0 {
					fixPct = clampScoreFactor(mainAttr.Weight / mainMax)
				} else {
					// 喵喵在没有可用最高主词条时保持默认系数 1，而不是额外惩罚该位置。
					fixPct = 1
				}
				if (mainScoreKey == "atk" || mainScoreKey == "hp" || mainScoreKey == "def") && mainAttr.Weight >= 75 {
					fixPct = 1
				}
			}
		} else {
			fixPct = 0
		}
	}

	attrScores := make([]ArtifactAttributeScore, 0, len(reliquary.AppendProps))
	for _, subStat := range reliquary.AppendProps {
		scoreKey := artifactScoreKeyForSubStat(subStat.PropID)
		displayKey, displayTitle := artifactDisplayKeyAndTitle(subStat.PropID)
		value := subStat.Value
		scoreValue := 0.0
		if attr, ok := scoreCfg.Attrs[scoreKey]; ok {
			scoreValue = attr.Mark * value
			total += scoreValue
		}
		attrScores = append(attrScores, ArtifactAttributeScore{
			Key:     firstNonEmpty(displayTitle, displayKey),
			Value:   formatArtifactValue(scoreKey, value),
			Mark:    formatArtifactMark(scoreValue),
			RawMark: roundArtifactScore(scoreValue),
		})
	}

	posMax := scoreCfg.PosMaxMark[strconv.Itoa(reliquary.Pos)]
	pieceScore := 0.0
	if posMax > 0 {
		pieceScore = total * (1 + fixPct) / 2 / posMax * 66
	}
	pieceScore = roundArtifactScore(pieceScore)

	mainMark := 0.0
	if mainScore > 0 {
		mainMark = roundArtifactScore(mainScore/4 + 0.01)
	}

	return ArtifactPieceScoreResult{
		Name:      reliquary.Name,
		Set:       reliquary.SetName,
		Level:     reliquary.Level,
		Mark:      formatArtifactMark(pieceScore),
		RawMark:   pieceScore,
		MarkClass: ArtifactScoreClass(pieceScore),
		Main: ArtifactAttributeScore{
			Key:     firstNonEmpty(mainDisplayTitle, mainDisplayKey),
			Value:   formatArtifactValue(mainDisplayKey, mainValue),
			Mark:    formatArtifactMark(mainMark),
			RawMark: mainMark,
		},
		Attrs: attrScores,
		Img:   reliquary.Icon,
	}
}

func buildArtifactScoreConfig(weights ArtifactWeightConfig) artifactScoreConfig {
	baseAttr := cloneBaseAttr(weights.BaseAttr)
	attrs := make(map[string]artifactScoreAttr)

	for key, def := range artifactAttrDefs {
		weightKey := key
		if def.Base != "" {
			weightKey = def.Base
		}
		weight := weights.AttrWeights[weightKey]
		if weight <= 0 {
			continue
		}

		attr := artifactScoreAttr{
			Key:       key,
			Title:     def.Title,
			Weight:    weight,
			FixWeight: weight,
			Mark:      weight / def.Value,
		}

		if def.Base != "" {
			baseValue := baseAttr[def.Base]
			if def.Base == "atk" {
				baseValue += 520
			}
			mainDef := artifactAttrDefs[def.Base]
			if baseValue > 0 && mainDef.Value > 0 {
				attr.Mark = weight / mainDef.Value / baseValue * 100
				attr.FixWeight = weight * def.Value / mainDef.Value / baseValue * 100
			}
		}

		attrs[key] = attr
	}

	return artifactScoreConfig{
		Attrs:      attrs,
		PosMaxMark: buildArtifactPosMaxMark(attrs),
	}
}

func buildArtifactPosMaxMark(attrs map[string]artifactScoreAttr) map[string]float64 {
	ret := make(map[string]float64)
	for idx := 1; idx <= 5; idx++ {
		total := 0.0
		mainMark := 0.0
		mainKey := ""

		switch idx {
		case 1:
			mainKey = "hpPlus"
		case 2:
			mainKey = "atkPlus"
		default:
			mainKey = maxArtifactAttr(attrs, artifactMainAttrCandidates[idx], 1, "")
			if mainKey != "" {
				mainMark = attrs[mainKey].FixWeight
				total += attrs[mainKey].FixWeight * 2
			} else if len(artifactMainAttrCandidates[idx]) > 0 {
				// 喵喵会在候选词条都未进入评分配置时仍保留该位置的默认主词条。
				mainKey = artifactMainAttrCandidates[idx][0]
			}
		}

		subKeys := maxArtifactAttrs(attrs, artifactSubAttrCandidates, 4, mainKey)
		for index, key := range subKeys {
			weight := attrs[key].FixWeight
			if index == 0 {
				total += weight * 6
				continue
			}
			total += weight
		}

		ret[strconv.Itoa(idx)] = total
		ret["m"+strconv.Itoa(idx)] = mainMark
	}
	return ret
}

func maxArtifactAttr(attrs map[string]artifactScoreAttr, keys []string, maxLen int, banKey string) string {
	values := maxArtifactAttrs(attrs, keys, maxLen, banKey)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func maxArtifactAttrs(attrs map[string]artifactScoreAttr, keys []string, maxLen int, banKey string) []string {
	type entry struct {
		key       string
		fixWeight float64
		index     int
	}

	entries := make([]entry, 0, len(keys))
	for index, key := range keys {
		if key == banKey {
			continue
		}
		attr, ok := attrs[key]
		if !ok {
			continue
		}
		entries = append(entries, entry{key: key, fixWeight: attr.FixWeight, index: index})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].fixWeight == entries[j].fixWeight {
			return entries[i].index > entries[j].index
		}
		return entries[i].fixWeight > entries[j].fixWeight
	})

	if len(entries) > maxLen {
		entries = entries[:maxLen]
	}

	result := make([]string, 0, len(entries))
	for _, entry := range entries {
		result = append(result, entry.key)
	}
	return result
}

func artifactMainValue(reliquary GenshinReliquary) float64 {
	// 新版面板提供的真实主词条值优先，旧缓存缺失时才按等级估算。
	if reliquary.MainValue > 0 {
		return reliquary.MainValue
	}
	key := artifactScoreKeyForMain(reliquary)
	def, ok := artifactAttrDefs[key]
	if !ok {
		return 0
	}

	levelMultiplier := 1.2 + 0.34*float64(reliquary.Level)
	posMultiplier := 1.0
	if key == "hpPlus" || key == "atkPlus" || key == "defPlus" {
		posMultiplier = 2
	}

	starEff := artifactMainStarEff[reliquary.Rarity]
	if starEff == 0 {
		starEff = 1
	}

	return roundArtifactScore(def.Value * levelMultiplier * posMultiplier * starEff)
}

func artifactScoreKeyForMain(reliquary GenshinReliquary) string {
	return artifactPropDescriptor(reliquary.MainPropID).Key
}

func artifactScoreKeyForMainForAvatar(reliquary GenshinReliquary, avatar GenshinAvatar) string {
	elementKey := artifactElementDamageKeyForProp(reliquary.MainPropID)
	if elementKey == "" {
		return artifactScoreKeyForMain(reliquary)
	}
	if avatar.ID == 10000128 || sameArtifactElement(elementKey, avatar.Element) {
		return "dmg"
	}
	return elementKey
}

func artifactScoreKeyForSubStat(propID int) string {
	return artifactPropDescriptor(propID).Key
}

func artifactElementDamageKeyForProp(propID int) string {
	normalizedID := normalizeArtifactPropID(propID)
	switch normalizedID {
	case propPyroBonus:
		return "pyroDmg"
	case propElectroBonus:
		return "electroDmg"
	case propHydroBonus:
		return "hydroDmg"
	case propDendroBonus:
		return "dendroDmg"
	case propAnemoBonus:
		return "anemoDmg"
	case propGeoBonus:
		return "geoDmg"
	case propCryoBonus:
		return "cryoDmg"
	default:
		return ""
	}
}

func isElementDamageKey(key string) bool {
	return strings.HasSuffix(key, "Dmg") && len(key) > len("Dmg")
}

func sameArtifactElement(damageKey string, element string) bool {
	normalizedElement := normalizeMiaoElement(element)
	switch damageKey {
	case "pyroDmg":
		return normalizedElement == "pyro"
	case "electroDmg":
		return normalizedElement == "electro"
	case "hydroDmg":
		return normalizedElement == "hydro"
	case "dendroDmg":
		return normalizedElement == "dendro"
	case "anemoDmg":
		return normalizedElement == "anemo"
	case "geoDmg":
		return normalizedElement == "geo"
	case "cryoDmg":
		return normalizedElement == "cryo"
	default:
		return false
	}
}

func artifactDisplayKeyAndTitle(propID int) (string, string) {
	prop := artifactPropDescriptor(propID)
	return prop.Key, prop.Name
}

func collectArtifactSetNames(reliquaries []GenshinReliquary) []string {
	if len(reliquaries) == 0 {
		return nil
	}

	order := make([]string, 0, len(reliquaries))
	seen := make(map[string]struct{}, len(reliquaries))
	for _, reliquary := range reliquaries {
		setName := strings.TrimSpace(reliquary.SetName)
		if setName == "" {
			continue
		}
		if _, ok := seen[setName]; ok {
			continue
		}
		seen[setName] = struct{}{}
		order = append(order, setName)
	}

	return order
}

func buildArtifactClassTitle(weights ArtifactWeightConfig, characterName string) string {
	if weights.Title != "" {
		return weights.Title
	}
	characterName = strings.TrimSpace(characterName)
	if characterName == "" {
		return "通用"
	}
	return characterName + "-通用"
}

func buildArtifactCharWeight(weights ArtifactWeightConfig) map[string]float64 {
	if len(weights.AttrWeights) == 0 {
		return nil
	}

	ret := make(map[string]float64, len(weights.AttrWeights))
	for key, value := range weights.AttrWeights {
		if value <= 0 {
			continue
		}
		ret[key] = value
	}
	return ret
}

func cloneBaseAttr(baseAttr map[string]float64) map[string]float64 {
	ret := map[string]float64{
		"hp":  14000,
		"atk": 230,
		"def": 700,
	}
	for key, value := range baseAttr {
		ret[key] = value
	}
	return ret
}

func clampScoreFactor(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func normalizeArtifactPropID(propID int) int {
	switch propID {
	case propHPFlat, rawPropHP:
		return propHPFlat
	case propHPPercent, rawPropHPPercent:
		return propHPPercent
	case propATKFlat, rawPropAttack:
		return propATKFlat
	case propATKPercent, rawPropAttackPercent:
		return propATKPercent
	case propDEFFlat, rawPropDefense:
		return propDEFFlat
	case propDEFPercent, rawPropDefensePercent:
		return propDEFPercent
	case propCritRate, rawPropCritRate:
		return propCritRate
	case propCritDamage, rawPropCritDamage:
		return propCritDamage
	case propEnergyRecharge, rawPropEnergyRecharge:
		return propEnergyRecharge
	case propHealingBonus, rawPropHealingBonus:
		return propHealingBonus
	case propPhysicalBonus, rawPropPhysicalBonus:
		return propPhysicalBonus
	case propPyroBonus, rawPropPyroBonus:
		return propPyroBonus
	case propElectroBonus, rawPropElectroBonus:
		return propElectroBonus
	case propHydroBonus, rawPropHydroBonus:
		return propHydroBonus
	case propDendroBonus, rawPropDendroBonus:
		return propDendroBonus
	case propAnemoBonus, rawPropAnemoBonus:
		return propAnemoBonus
	case propGeoBonus, rawPropGeoBonus:
		return propGeoBonus
	case propCryoBonus, rawPropCryoBonus:
		return propCryoBonus
	case propElementalMastery, rawPropElementalMastery:
		return propElementalMastery
	default:
		return propID
	}
}

type artifactPropInfo struct {
	Key  string
	Name string
}

func artifactPropDescriptor(propID int) artifactPropInfo {
	normalizedID := normalizeArtifactPropID(propID)
	switch normalizedID {
	case propHPFlat:
		return artifactPropInfo{Key: "hpPlus", Name: "生命值"}
	case propHPPercent:
		return artifactPropInfo{Key: "hp", Name: "生命值%"}
	case propATKFlat:
		return artifactPropInfo{Key: "atkPlus", Name: "攻击力"}
	case propATKPercent:
		return artifactPropInfo{Key: "atk", Name: "攻击力%"}
	case propDEFFlat:
		return artifactPropInfo{Key: "defPlus", Name: "防御力"}
	case propDEFPercent:
		return artifactPropInfo{Key: "def", Name: "防御力%"}
	case propCritRate:
		return artifactPropInfo{Key: "cpct", Name: "暴击率"}
	case propCritDamage:
		return artifactPropInfo{Key: "cdmg", Name: "暴击伤害"}
	case propEnergyRecharge:
		return artifactPropInfo{Key: "recharge", Name: "元素充能效率"}
	case propHealingBonus:
		return artifactPropInfo{Key: "heal", Name: "治疗加成"}
	case propPhysicalBonus:
		return artifactPropInfo{Key: "phy", Name: "物理伤害加成"}
	case propPyroBonus:
		return artifactPropInfo{Key: "dmg", Name: "火元素伤害加成"}
	case propElectroBonus:
		return artifactPropInfo{Key: "dmg", Name: "雷元素伤害加成"}
	case propHydroBonus:
		return artifactPropInfo{Key: "dmg", Name: "水元素伤害加成"}
	case propDendroBonus:
		return artifactPropInfo{Key: "dmg", Name: "草元素伤害加成"}
	case propAnemoBonus:
		return artifactPropInfo{Key: "dmg", Name: "风元素伤害加成"}
	case propGeoBonus:
		return artifactPropInfo{Key: "dmg", Name: "岩元素伤害加成"}
	case propCryoBonus:
		return artifactPropInfo{Key: "dmg", Name: "冰元素伤害加成"}
	case propElementalMastery:
		return artifactPropInfo{Key: "mastery", Name: "元素精通"}
	case 0:
		return artifactPropInfo{}
	default:
		return artifactPropInfo{
			Key:  fmt.Sprintf("prop%d", normalizedID),
			Name: fmt.Sprintf("属性%d", normalizedID),
		}
	}
}

func formatArtifactValue(key string, value float64) string {
	def, ok := artifactAttrDefs[key]
	if ok && def.Format == "pct" {
		return formatArtifactMark(value) + "%"
	}
	return formatArtifactMark(value)
}

func parseArtifactStatValue(value string) float64 {
	value = strings.TrimSpace(strings.TrimSuffix(value, "%"))
	if value == "" {
		return 0
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return parsed
}

func parseArtifactStatAny(value any) float64 {
	switch typed := value.(type) {
	case string:
		return parseArtifactStatValue(typed)
	case float64:
		return typed
	case int:
		return float64(typed)
	case nil:
		return 0
	default:
		return 0
	}
}

func roundArtifactScore(value float64) float64 {
	return math.Round(value*100) / 100
}

func formatArtifactMark(value float64) string {
	return strconv.FormatFloat(roundArtifactScore(value), 'f', -1, 64)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
