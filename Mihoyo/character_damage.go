package Mihoyo

import (
	"math"
	"strconv"
	"strings"
)

type damageAttrState struct {
	Level      int
	Cons       int
	HP         float64
	BaseHP     float64
	ATK        float64
	BaseATK    float64
	Mastery    float64
	Recharge   float64
	CritRate   float64
	CritDamage float64
	DmgBonus   float64
}

type damageNumbers struct {
	Dmg float64
	Avg float64
}

const defaultDamageEnemyLevel = 103

// CalculateAvatarDamage 给前端云崽式详情图提供伤害表。
// 目前只移植已确认公式的角色；未覆盖角色不会造数，会返回明确提示。
func CalculateAvatarDamage(avatar GenshinAvatar) *GenshinDmgCalc {
	calc := &GenshinDmgCalc{
		EnemyLevel: defaultDamageEnemyLevel,
		EnemyName:  "小宝",
		CreatedBy:  "喵喵",
	}

	switch strings.TrimSpace(avatar.Name) {
	case "胡桃":
		calc.Rows = calcHuTaoDamageRows(avatar)
	case "雷电将军":
		calc.Rows = calcRaidenDamageRows(avatar)
	case "那维莱特":
		calc.CreatedBy = "Aluxes"
		calc.Rows = calcNeuvilletteDamageRows(avatar)
	default:
		calc.Message = "暂无伤害计算规则"
		return calc
	}

	if len(calc.Rows) == 0 {
		calc.Message = "面板属性不足，暂无法计算伤害"
	}
	return calc
}

func calcHuTaoDamageRows(avatar GenshinAvatar) []GenshinDmgCalcRow {
	attr := buildDamageAttrState(avatar)
	eLevel := avatarTalentLevel(avatar, 1)
	aLevel := avatarTalentLevel(avatar, 0)
	qLevel := avatarTalentLevel(avatar, 2)
	if attr.HP <= 0 || attr.ATK <= 0 || aLevel <= 0 || eLevel <= 0 || qLevel <= 0 {
		return nil
	}

	eAtkPct := talentValue(hutaoETalentAtkPct, eLevel)
	chargePct := talentValue(hutaoATalentCharged, aLevel)
	qLowPct := talentValue(hutaoQTalentLowHP, qLevel)
	if eAtkPct <= 0 || chargePct <= 0 || qLowPct <= 0 {
		return nil
	}

	baseATK := attr.BaseATK
	if baseATK <= 0 {
		baseATK = attr.ATK * 0.45
	}
	eAtkPlus := math.Min(attr.HP*eAtkPct/100, baseATK*4)
	attr.ATK += eAtkPlus

	// 对齐喵喵胡桃 calc.js：默认半血、开 E、火伤 +33%，蒸发行计入精通增幅。
	normal := calcAttackDamage(attr, chargePct, 33, 0, 0, 0, 1)
	vape := calcAttackDamage(attr, chargePct, 33, 0, 0, 0, amplifyReactionMultiplier("pyro", "vaporize", attr.Mastery))
	burst := calcAttackDamage(attr, qLowPct, 33, 0, 0, 0, 1)

	return []GenshinDmgCalcRow{
		damageRow("半血开E重击", normal),
		damageRow("半血开E重击蒸发", vape),
		damageRow("半血开E后Q", burst),
	}
}

func calcRaidenDamageRows(avatar GenshinAvatar) []GenshinDmgCalcRow {
	attr := buildDamageAttrState(avatar)
	eLevel := avatarTalentLevel(avatar, 1)
	qLevel := avatarTalentLevel(avatar, 2)
	if attr.ATK <= 0 || eLevel <= 0 || qLevel <= 0 {
		return nil
	}

	qBase := talentValue(raidenQInitial, qLevel)
	qCharged := talentValue(raidenQCharged, qLevel)
	eQBonus := talentValue(raidenEQBonusPerEnergy, eLevel) * 90
	wishInitial := talentPairValue(raidenQResolveBonus, qLevel, 0) * 60
	wishNormal := talentPairValue(raidenQResolveBonus, qLevel, 1) * 60
	if qBase <= 0 || qCharged <= 0 {
		return nil
	}

	passiveDmg := math.Max(attr.Recharge-100, 0) * 0.4
	enemyIgnore := 0.0
	if attr.Cons >= 2 {
		enemyIgnore = 60
	}
	bonus := passiveDmg + eQBonus

	return []GenshinDmgCalcRow{
		damageRow("零愿力Q首刀", calcAttackDamage(attr, qBase, bonus, 0, 0, enemyIgnore, 1)),
		damageRow("满愿力Q首刀", calcAttackDamage(attr, qBase+wishInitial, bonus, 0, 0, enemyIgnore, 1)),
		damageRow("满愿力Q后重击", calcAttackDamage(attr, qCharged+wishNormal, bonus, 0, 0, enemyIgnore, 1)),
	}
}

func calcNeuvilletteDamageRows(avatar GenshinAvatar) []GenshinDmgCalcRow {
	attr := buildDamageAttrState(avatar)
	aLevel := avatarTalentLevel(avatar, 0)
	eLevel := avatarTalentLevel(avatar, 1)
	qLevel := avatarTalentLevel(avatar, 2)
	if attr.HP <= 0 || aLevel <= 0 || eLevel <= 0 || qLevel <= 0 {
		return nil
	}

	a2Pct := talentValue(neuvilletteAChargedTick, aLevel)
	ePct := talentValue(neuvilletteESkill, eLevel)
	qPct := talentValue(neuvilletteQSkill, qLevel)
	qWaterPct := talentValue(neuvilletteQWaterfall, qLevel)
	if a2Pct <= 0 || ePct <= 0 || qPct <= 0 {
		return nil
	}

	hp := attr.HP
	if attr.BaseHP > 0 {
		// 喵喵默认给那维计算双水 Buff：生命值提高 25%。
		hp += attr.BaseHP * 0.25
	}
	a2Multi := 1.25
	if attr.Cons >= 1 {
		a2Multi = 1.6
	}
	a2Cdmg := 0.0
	if attr.Cons >= 2 {
		a2Cdmg = 42
	}
	bonus := 30.0

	charged := calcBasicDamage(attr, a2Multi*a2Pct*hp/100, bonus, 0, a2Cdmg, 0, 1)
	skill := calcBasicDamage(attr, ePct*hp/100, bonus, 0, 0, 0, 1)
	burst := calcBasicDamage(attr, qPct*hp/100, bonus, 0, 0, 0, 1)
	burstTotal := calcBasicDamage(attr, (qPct+qWaterPct*2)*hp/100, bonus, 0, 0, 0, 1)
	count := 8.0
	extraPct := 0.0
	if attr.Cons >= 6 {
		count = 30
		extraPct = 20 * 6
	}
	chargedTotal := calcBasicDamage(attr, a2Multi*(a2Pct*count+extraPct)*hp/100, bonus, 0, a2Cdmg, 0, 1)

	return []GenshinDmgCalcRow{
		damageRow("重击伤害", charged),
		damageRow("E伤害", skill),
		damageRow("Q释放伤害", burst),
		damageRow("Q总伤害", burstTotal),
		damageRow("满水滴一轮重击总伤害", chargedTotal),
	}
}

func buildDamageAttrState(avatar GenshinAvatar) damageAttrState {
	level := avatar.Level
	if level <= 0 && avatar.Build != nil {
		level = avatar.Build.Level
	}
	if level <= 0 {
		level = 90
	}
	cons := avatar.ActivedConstellationNum
	if cons == 0 && avatar.Build != nil {
		cons = avatar.Build.Cons
	}

	attr := damageAttrState{
		Level:      level,
		Cons:       cons,
		HP:         avatarStatValue(avatar, "hp", 0),
		BaseHP:     panelStatBaseValue(avatar, "hp"),
		ATK:        avatarStatValue(avatar, "atk", 0),
		BaseATK:    panelStatBaseValue(avatar, "atk"),
		Mastery:    avatarStatValue(avatar, "mastery", 0),
		Recharge:   avatarStatValue(avatar, "recharge", 100),
		CritRate:   avatarStatValue(avatar, "cpct", 5),
		CritDamage: avatarStatValue(avatar, "cdmg", 50),
		DmgBonus:   avatarStatValue(avatar, "dmg", 0),
	}
	return attr
}

func avatarStatValue(avatar GenshinAvatar, key string, fallback float64) float64 {
	if avatar.Stats != nil {
		if value, ok := avatar.Stats[key]; ok {
			return value
		}
	}
	for _, stat := range avatar.PanelStats {
		if stat.Key == key && stat.RawValue != 0 {
			return stat.RawValue
		}
	}
	return fallback
}

func panelStatBaseValue(avatar GenshinAvatar, key string) float64 {
	for _, stat := range avatar.PanelStats {
		if stat.Key == key && stat.RawBase > 0 {
			return stat.RawBase
		}
	}
	return 0
}

func avatarTalentLevel(avatar GenshinAvatar, index int) int {
	if avatar.Build != nil {
		switch index {
		case 0:
			if avatar.Build.Talent.A.Level > 0 {
				return avatar.Build.Talent.A.Level
			}
		case 1:
			if avatar.Build.Talent.E.Level > 0 {
				return avatar.Build.Talent.E.Level
			}
		case 2:
			if avatar.Build.Talent.Q.Level > 0 {
				return avatar.Build.Talent.Q.Level
			}
		}
	}
	if index >= 0 && index < len(avatar.Skills) {
		return avatar.Skills[index].Level
	}
	return 0
}

func calcAttackDamage(attr damageAttrState, pct float64, bonus float64, critRateBonus float64, critDamageBonus float64, enemyIgnore float64, reactionMultiplier float64) damageNumbers {
	return calcDamageFromBase(attr, attr.ATK*pct/100, bonus, critRateBonus, critDamageBonus, enemyIgnore, reactionMultiplier)
}

func calcBasicDamage(attr damageAttrState, baseDamage float64, bonus float64, critRateBonus float64, critDamageBonus float64, enemyIgnore float64, reactionMultiplier float64) damageNumbers {
	return calcDamageFromBase(attr, baseDamage, bonus, critRateBonus, critDamageBonus, enemyIgnore, reactionMultiplier)
}

func calcDamageFromBase(attr damageAttrState, baseDamage float64, bonus float64, critRateBonus float64, critDamageBonus float64, enemyIgnore float64, reactionMultiplier float64) damageNumbers {
	level := float64(attr.Level)
	enemyLevel := float64(defaultDamageEnemyLevel)
	defNum := (level + 100) / ((level + 100) + (enemyLevel+100)*(1-enemyIgnore/100))
	kNum := 0.9
	cpct := clampDamageRate((attr.CritRate + critRateBonus) / 100)
	cdmg := (attr.CritDamage + critDamageBonus) / 100
	dmgBonus := 1 + (attr.DmgBonus+bonus)/100
	if reactionMultiplier <= 0 {
		reactionMultiplier = 1
	}

	normalBase := baseDamage * dmgBonus * defNum * kNum * reactionMultiplier
	return damageNumbers{
		Dmg: normalBase * (1 + cdmg),
		Avg: normalBase * (1 + cpct*cdmg),
	}
}

func amplifyReactionMultiplier(element string, reaction string, mastery float64) float64 {
	base := 1.0
	switch reaction {
	case "vaporize":
		if element == "hydro" {
			base = 2
		} else {
			base = 1.5
		}
	case "melt":
		if element == "pyro" {
			base = 2
		} else {
			base = 1.5
		}
	}
	if mastery <= 0 {
		return base
	}
	return base * (1 + 2.78*mastery/(mastery+1400))
}

func clampDamageRate(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func damageRow(title string, numbers damageNumbers) GenshinDmgCalcRow {
	return GenshinDmgCalcRow{
		Title: title,
		Dmg:   formatDamageNumber(numbers.Dmg),
		Avg:   formatDamageNumber(numbers.Avg),
	}
}

func formatDamageNumber(value float64) string {
	n := int64(math.Round(value))
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	text := strconv.FormatInt(n, 10)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return sign + text
}

func talentValue(values []float64, level int) float64 {
	if len(values) == 0 || level <= 0 {
		return 0
	}
	index := level - 1
	if index >= len(values) {
		index = len(values) - 1
	}
	return values[index]
}

func talentPairValue(values [][2]float64, level int, index int) float64 {
	if len(values) == 0 || level <= 0 || index < 0 || index > 1 {
		return 0
	}
	levelIndex := level - 1
	if levelIndex >= len(values) {
		levelIndex = len(values) - 1
	}
	return values[levelIndex][index]
}

var hutaoATalentCharged = []float64{135.96, 145.23, 154.5, 166.86, 176.13, 186.95, 200.85, 214.76, 228.66, 242.57, 256.47, 270.38, 284.28, 298.19, 312.09}
var hutaoETalentAtkPct = []float64{3.84, 4.07, 4.3, 4.6, 4.83, 5.06, 5.36, 5.66, 5.96, 6.26, 6.56, 6.85, 7.15, 7.45, 7.75}
var hutaoQTalentLowHP = []float64{379.09, 401.79, 424.49, 454, 476.7, 499.4, 528.91, 558.42, 587.93, 617.44, 646.95, 676.46, 705.97, 735.48, 764.99}

var raidenEQBonusPerEnergy = []float64{0.22, 0.23, 0.24, 0.25, 0.26, 0.27, 0.28, 0.29, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3}
var raidenQInitial = []float64{400.8, 430.86, 460.92, 501, 531.06, 561.12, 601.2, 641.28, 681.36, 721.44, 761.52, 801.6, 851.7, 901.8, 951.9}
var raidenQResolveBonus = [][2]float64{{3.89, 0.73}, {4.18, 0.78}, {4.47, 0.84}, {4.86, 0.91}, {5.15, 0.96}, {5.44, 1.02}, {5.83, 1.09}, {6.22, 1.16}, {6.61, 1.23}, {7, 1.31}, {7.39, 1.38}, {7.78, 1.45}, {8.26, 1.54}, {8.75, 1.63}, {9.23, 1.72}}
var raidenQCharged = []float64{135.96, 145.23, 154.5, 166.86, 176.13, 186.95, 200.85, 214.76, 228.66, 242.57, 256.47, 270.38, 284.28, 298.19, 312.09}

var neuvilletteAChargedTick = []float64{7.32, 7.91, 8.51, 9.36, 9.96, 10.64, 11.57, 12.51, 13.45, 14.47, 15.49, 16.51, 17.53, 18.55, 19.57}
var neuvilletteESkill = []float64{12.86, 13.83, 14.79, 16.08, 17.04, 18.01, 19.3, 20.58, 21.87, 23.16, 24.44, 25.73, 27.34, 28.94, 30.55}
var neuvilletteQSkill = []float64{22.26, 23.93, 25.6, 27.82, 29.49, 31.16, 33.39, 35.61, 37.84, 40.06, 42.29, 44.52, 47.3, 50.08, 52.86}
var neuvilletteQWaterfall = []float64{9.11, 9.79, 10.47, 11.38, 12.06, 12.75, 13.66, 14.57, 15.48, 16.39, 17.3, 18.21, 19.35, 20.49, 21.63}
