package Mihoyo

import (
	"math"
	"regexp"
	"strings"
)

type artifactRuleContext struct {
	Name          string
	Abbr          string
	Element       string
	Attrs         map[string]float64
	WeaponName    string
	WeaponAffix   int
	Cons          int
	SetCounts     map[string]int
	MainAttrByPos map[int]string
}

// 喵喵的 def() 会根据部分武器动态提高某个属性权重。
type weaponWeightBoost struct {
	Attr string
	Abbr string
	Max  float64
	Min  float64
}

var miaoWeaponWeightBoosts = map[string]weaponWeightBoost{
	"磐岩结绿":  {Attr: "hp", Abbr: "绿剑", Max: 30, Min: 15},
	"猎人之径":  {Attr: "mastery", Max: 20, Min: 10},
	"薙草之稻光": {Attr: "recharge", Abbr: "薙刀", Max: 20, Min: 10},
	"护摩之杖":  {Attr: "hp", Abbr: "护摩", Max: 18, Min: 10},
}

var favoniusWeaponPattern = regexp.MustCompile(`^西风(长枪|大剑|剑|猎弓|秘典)$`)

// resolveMiaoArtifactWeights 是后端圣遗物评分的入口：
// 先按喵喵角色规则选出权重，再交给通用评分公式计算每件圣遗物分数。
func resolveMiaoArtifactWeights(avatar GenshinAvatar) ArtifactWeightConfig {
	ctx := buildArtifactRuleContext(avatar)
	title, weights := applyMiaoCharacterRule(ctx)
	if len(weights) == 0 {
		weights = miaoDefaultWeights(ctx.Name)
		title = buildMiaoClassTitle(ctx.Name, "通用")
	}
	return newArtifactWeightConfig(ctx.Name, title, weights)
}

func buildArtifactRuleContext(avatar GenshinAvatar) artifactRuleContext {
	ctx := artifactRuleContext{
		Name:          strings.TrimSpace(avatar.Name),
		Element:       normalizeMiaoElement(avatar.Element),
		Attrs:         cloneFloatMap(avatar.Stats),
		WeaponName:    strings.TrimSpace(avatar.Weapon.Name),
		WeaponAffix:   avatar.Weapon.AffixLevel,
		Cons:          avatar.ActivedConstellationNum,
		SetCounts:     map[string]int{},
		MainAttrByPos: map[int]string{},
	}
	if ctx.WeaponAffix <= 0 && avatar.Build != nil && avatar.Build.Weapon != nil {
		ctx.WeaponAffix = avatar.Build.Weapon.Affix
	}
	if ctx.WeaponAffix <= 0 {
		ctx.WeaponAffix = 1
	}
	if ctx.Cons == 0 && avatar.Build != nil {
		ctx.Cons = avatar.Build.Cons
	}
	if abbr := strings.TrimSpace(miaoCharacterAbbrs[ctx.Name]); abbr != "" {
		ctx.Abbr = abbr
	} else {
		ctx.Abbr = ctx.Name
	}
	if avatar.Build != nil {
		for _, arti := range avatar.Build.Reliquaries {
			// 角色规则会判断 4 件套和 3/4/5 号位主词条，这里预先整理成轻量上下文。
			setName := normalizeArtifactSetAlias(arti.SetName)
			if setName != "" {
				ctx.SetCounts[setName]++
			}
			ctx.MainAttrByPos[arti.Pos] = artifactScoreKeyForMain(arti)
		}
	}
	return ctx
}

// applyMiaoCharacterRule 移植 miao-plugin/resources/meta-gs/character/*/artis.js。
// 缺少面板属性时 attrValue 返回 NaN，比较条件不会误触发，会自然回到默认 def 权重。
func applyMiaoCharacterRule(ctx artifactRuleContext) (string, map[string]float64) {
	switch ctx.Name {
	case "阿蕾奇诺":
		weights := miaoDefaultWeights(ctx.Name)
		if attrValue(ctx, "mastery") < 50 {
			weights["atk"] = 85
			weights["mastery"] = 0
			return miaoRuleTitle(ctx.Name, "纯火"), weights
		}
		return miaoDef(ctx, weights)
	case "爱可菲":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.WeaponName == "西风长枪" && attrValue(ctx, "recharge") >= 230 {
			weights["atk"] = 0
			weights["cpct"] = 100
			weights["cdmg"] = 0
			weights["recharge"] = 100
			weights["dmg"] = 0
			return miaoRuleTitle(ctx.Name, "西风纯辅"), weights
		}
		if ctx.WeaponName == "香韵奏者" && attrValue(ctx, "recharge") >= 230 {
			weights["atk"] = 0
			weights["cpct"] = 0
			weights["cdmg"] = 0
			weights["recharge"] = 100
			weights["dmg"] = 0
			return miaoRuleTitle(ctx.Name, "餐叉纯辅"), weights
		}
		return miaoDef(ctx, weights)
	case "芭芭拉":
		weights := map[string]float64{"hp": 100, "atk": 50, "cpct": 50, "cdmg": 50, "dmg": 80, "recharge": 55, "heal": 100}
		if critScore(ctx) >= 180 && ctx.hasMainAttr("dmg", 4) {
			return "芭芭拉-暴力", map[string]float64{"hp": 50, "atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "recharge": 30, "heal": 50}
		}
		return miaoDef(ctx, weights)
	case "白术":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons == 6 {
			return "白术-满命", map[string]float64{"hp": 100, "atk": 75, "def": 0, "cpct": 100, "cdmg": 100, "mastery": 50, "dmg": 100, "phy": 0, "recharge": 35, "heal": 100}
		}
		return miaoDef(ctx, weights)
	case "迪希雅":
		weights := map[string]float64{"hp": 75, "atk": 75, "cpct": 100, "cdmg": 100, "dmg": 100, "phy": 0, "recharge": 75}
		if ctx.hasMainAttr("hp", 3, 4, 5) && attrValue(ctx, "hp") > 40000 && critScore(ctx) < 100 {
			return "迪希雅-血牛", map[string]float64{"hp": 100, "atk": 30, "cpct": 41, "cdmg": 41, "recharge": 30}
		}
		return miaoDef(ctx, weights)
	case "杜林":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons > 0 && ctx.MainAttrByPos[4] == "atk" {
			weights["atk"] = 100
			weights["mastery"] = 30
			weights["dmg"] = 80
			return miaoRuleTitle(ctx.Name, "辅助"), weights
		}
		return miaoDef(ctx, weights)
	case "菲林斯":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.WeaponName == "血染荒城" {
			weights["recharge"] -= 5
			return miaoRuleTitle(ctx.Name, "专武"), weights
		}
		return miaoDef(ctx, weights)
	case "枫原万叶":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons == 6 {
			return "万叶-满命", map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 100, "dmg": 100, "recharge": 55}
		}
		return miaoDef(ctx, weights)
	case "芙宁娜":
		weights := miaoDefaultWeights(ctx.Name)
		title := []string{}
		if ctx.Cons >= 4 {
			title = append(title, "高命")
			weights["recharge"] = 60
			if ctx.Cons == 6 {
				weights["mastery"] = 45
			}
		}
		if ctx.WeaponName == "西风剑" && attrValue(ctx, "recharge") >= 250 {
			weights["hp"] = 0
			weights["mastery"] = 0
			weights["cpct"] = 100
			weights["cdmg"] = 0
			weights["recharge"] = 100
			weights["dmg"] = 0
			return miaoRuleTitle(ctx.Name, "西风纯辅"), weights
		}
		if ctx.WeaponName == "苍古自由之誓" && attrValue(ctx, "recharge") >= 220 {
			weights["hp"] = 0
			weights["mastery"] = 0
			weights["cpct"] = 0
			weights["cdmg"] = 0
			weights["recharge"] = 100
			weights["dmg"] = 0
			return miaoRuleTitle(ctx.Name, "苍古纯辅"), weights
		}
		if ctx.WeaponName == "圣显之钥" && attrValue(ctx, "recharge") >= 220 {
			weights["hp"] = 100
			weights["mastery"] = 0
			weights["cpct"] = 0
			weights["cdmg"] = 0
			weights["recharge"] = 100
			weights["dmg"] = 0
			return miaoRuleTitle(ctx.Name, "板砖纯辅"), weights
		}
		if len(title) > 0 {
			return miaoRuleTitle(ctx.Name, strings.Join(title, "")), weights
		}
		return miaoDef(ctx, weights)
	case "甘雨":
		weights := map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100}
		if ctx.hasSet("冰套4") {
			return "甘雨-永冻", map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "dmg": 100, "recharge": 55}
		}
		return miaoDef(ctx, weights)
	case "哥伦比娅":
		weights := miaoDefaultWeights(ctx.Name)
		title := []string{}
		recharge := weights["recharge"]
		if ctx.WeaponName == "帷间夜曲" {
			title = append(title, "专武")
			recharge -= 15
		}
		if ctx.Cons >= 4 {
			title = append(title, "高命")
			recharge -= 15
		}
		if len(title) > 0 {
			weights["recharge"] = recharge
			return miaoRuleTitle(ctx.Name, strings.Join(title, "")), weights
		}
		return miaoDef(ctx, weights)
	case "胡桃":
		weights := map[string]float64{"hp": 80, "atk": 50, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100}
		if attrValue(ctx, "cpct") < 15 && attrValue(ctx, "cdmg") > 280 {
			return "胡桃-核爆", map[string]float64{"hp": 90, "atk": 50, "cdmg": 100, "mastery": 90, "dmg": 100}
		}
		return miaoDef(ctx, weights)
	case "基尼奇":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons >= 1 {
			weights["atk"] = 100
			if ctx.Cons >= 4 {
				weights["recharge"] = 35
			}
			return miaoRuleTitle(ctx.Name, "高命"), weights
		}
		return miaoDef(ctx, weights)
	case "可莉":
		weights := map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "recharge": 30}
		if attrValue(ctx, "mastery") < 50 && critScore(ctx) > 320 {
			return "可莉-纯火", map[string]float64{"atk": 85, "cpct": 100, "cdmg": 100, "dmg": 100, "recharge": 55}
		}
		return miaoDef(ctx, weights)
	case "刻晴":
		weights := map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "dmg": 100, "phy": 100}
		if attrValue(ctx, "mastery") >= 80 {
			return "刻晴-精通", map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100}
		}
		return miaoDef(ctx, weights)
	case "菈乌玛":
		weights := miaoDefaultWeights(ctx.Name)
		if critScore(ctx) > 240 {
			weights["atk"] = 50
			weights["cpct"] = 100
			weights["cdmg"] = 100
			return miaoRuleTitle(ctx.Name, "战斗"), weights
		}
		return miaoDef(ctx, weights)
	case "雷电将军":
		weights := map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 0, "dmg": 75, "recharge": 90}
		if attrValue(ctx, "mastery") > 500 {
			return "雷神-精通", map[string]float64{"atk": 75, "cpct": 90, "cdmg": 90, "mastery": 100, "dmg": 75, "recharge": 90}
		}
		if ctx.WeaponName == "薙草之稻光" && ctx.WeaponAffix >= 3 {
			return "雷神-高精", map[string]float64{"atk": 90, "cpct": 100, "cdmg": 100, "dmg": 90, "recharge": 90}
		}
		return miaoDef(ctx, weights)
	case "旅行者":
		return travelerMiaoRule(ctx)
	case "玛拉妮":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons >= 4 {
			weights["recharge"] = 30
			return miaoRuleTitle(ctx.Name, "高命"), weights
		}
		return miaoDef(ctx, weights)
	case "玛薇卡":
		weights := miaoDefaultWeights(ctx.Name)
		if attrValue(ctx, "mastery") < 50 {
			weights["atk"] = 85
			weights["mastery"] = 0
			return miaoRuleTitle(ctx.Name, "纯火/超载"), weights
		}
		return miaoDef(ctx, weights)
	case "莫娜":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.WeaponName == "西风秘典" {
			weights["atk"] = 0
			weights["mastery"] = 0
			weights["cpct"] = 100
			weights["cdmg"] = 0
			weights["recharge"] = 100
			weights["dmg"] = 0
			return miaoRuleTitle(ctx.Name, "西风"), weights
		}
		if ctx.WeaponName == "讨龙英杰谭" {
			weights["atk"] = 0
			weights["mastery"] = 0
			weights["cpct"] = 0
			weights["cdmg"] = 0
			weights["recharge"] = 100
			weights["dmg"] = 0
			return miaoRuleTitle(ctx.Name, "讨龙"), weights
		}
		return miaoDef(ctx, weights)
	case "那维莱特":
		if ctx.WeaponName == "万世流涌大典" {
			return "那维莱特-专武", map[string]float64{"hp": 100, "atk": 0, "def": 0, "cpct": 100, "cdmg": 100, "mastery": 0, "dmg": 100, "phy": 0, "recharge": 40, "heal": 0}
		}
		return miaoDef(ctx, miaoDefaultWeights(ctx.Name))
	case "娜维娅":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons >= 1 {
			weights["recharge"] -= 10
			if ctx.Cons == 6 {
				weights["atk"] = 100
			}
			return miaoRuleTitle(ctx.Name, "高命"), weights
		}
		return miaoDef(ctx, weights)
	case "妮露":
		if ctx.Cons == 6 {
			return "妮露-满命", map[string]float64{"hp": 100, "atk": 0, "def": 0, "cpct": 100, "cdmg": 100, "mastery": 80, "dmg": 100, "phy": 0, "recharge": 30, "heal": 0}
		}
		return miaoDef(ctx, miaoDefaultWeights(ctx.Name))
	case "绮良良":
		weights := miaoDefaultWeights(ctx.Name)
		if critScore(ctx) > 300 {
			weights["hp"] = 50
			weights["atk"] = 75
			weights["cpct"] = 100
			weights["cdmg"] = 100
			weights["dmg"] = 100
			return "绮良良-战斗", weights
		}
		return miaoDef(ctx, weights)
	case "茜特菈莉":
		weights := miaoDefaultWeights(ctx.Name)
		title := []string{}
		if ctx.Cons >= 4 {
			title = append(title, "高命")
			weights["recharge"] = 75
		}
		if critScore(ctx) > 200 {
			title = append(title, "战斗")
			weights["cpct"] = 100
			weights["cdmg"] = 100
		}
		if len(title) > 0 {
			return miaoRuleTitle(ctx.Name, strings.Join(title, "|")), weights
		}
		return miaoDef(ctx, weights)
	case "申鹤":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons > 0 {
			weights["recharge"] = 75
			return miaoRuleTitle(ctx.Name, "高命"), weights
		}
		return miaoDef(ctx, weights)
	case "神里绫华":
		weights := miaoDefaultWeights(ctx.Name)
		if attrValue(ctx, "mastery") > 120 {
			weights["mastery"] = 75
			return "神里-精通", weights
		}
		return miaoDef(ctx, weights)
	case "神里绫人":
		weights := map[string]float64{"hp": 50, "atk": 75, "cpct": 100, "cdmg": 100, "dmg": 100, "recharge": 30}
		if attrValue(ctx, "mastery") > 120 {
			return "绫人-精通", map[string]float64{"hp": 45, "atk": 60, "cpct": 100, "cdmg": 100, "mastery": 60, "dmg": 100, "recharge": 30}
		}
		return miaoDef(ctx, weights)
	case "瓦雷莎":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons == 6 {
			weights["recharge"] = 0
			return miaoRuleTitle(ctx.Name, "满命"), weights
		}
		return miaoDef(ctx, weights)
	case "希格雯":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.Cons == 6 {
			weights["dmg"] = 100
			weights["recharge"] = 75
			weights["heal"] = 90
			return "希格雯-满命", weights
		}
		return miaoDef(ctx, weights)
	case "希诺宁":
		weights := miaoDefaultWeights(ctx.Name)
		if critScore(ctx) > 240 {
			weights["cpct"] = 100
			weights["cdmg"] = 100
			weights["recharge"] = 55
			weights["heal"] = 70
			return miaoRuleTitle(ctx.Name, "战斗"), weights
		}
		return miaoDef(ctx, weights)
	case "闲云":
		weights := miaoDefaultWeights(ctx.Name)
		title := []string{}
		recharge := weights["recharge"]
		if ctx.WeaponName == "鹤鸣余音" {
			recharge -= 30
		}
		if ctx.Cons > 0 {
			recharge -= 30
		}
		if recharge != weights["recharge"] {
			title = append(title, "高配")
			weights["recharge"] = recharge
		}
		if ctx.Cons == 6 {
			title = append(title, "战斗")
			weights["cpct"] = 100
			weights["cdmg"] = 100
			weights["dmg"] = 100
			weights["heal"] = 95
		}
		if len(title) > 0 {
			return miaoRuleTitle(ctx.Name, strings.Join(title, "")), weights
		}
		return miaoDef(ctx, weights)
	case "宵宫":
		weights := map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100}
		if attrValue(ctx, "mastery") < 50 && critScore(ctx) > 320 {
			return "宵宫-纯火", map[string]float64{"atk": 85, "cpct": 100, "cdmg": 100, "dmg": 100}
		}
		if attrValue(ctx, "mastery") > 200 && ctx.hasMainAttr("mastery", 3) {
			return "宵宫-精通", map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 100, "dmg": 100}
		}
		return miaoDef(ctx, weights)
	case "行秋":
		weights := map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 0, "dmg": 100, "recharge": 75}
		if attrValue(ctx, "mastery") > 120 {
			return "行秋-蒸发", map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "recharge": 75}
		}
		return miaoDef(ctx, weights)
	case "夜兰":
		weights := map[string]float64{"hp": 80, "cpct": 100, "cdmg": 100, "dmg": 100, "recharge": 75}
		title := []string{}
		if attrValue(ctx, "mastery") > 80 {
			title = append(title, "精通")
			weights["mastery"] = 75
		} else {
			weights["mastery"] = 0
		}
		if ctx.WeaponName == "若水" {
			title = append(title, "若水")
			weights["hp"] = 100
		}
		if len(title) > 0 {
			return "夜兰-" + strings.Join(title, ""), weights
		}
		return miaoDef(ctx, weights)
	case "优菈":
		weights := map[string]float64{"atk": 75, "cpct": 100, "cdmg": 100, "phy": 100, "recharge": 55}
		if attrValue(ctx, "cpct") < 15 && attrValue(ctx, "cdmg") > 200 {
			return "优菈-核爆", map[string]float64{"atk": 100, "cdmg": 100, "phy": 100}
		}
		return miaoDef(ctx, weights)
	case "云堇":
		weights := map[string]float64{"def": 100, "cpct": 50, "cdmg": 50, "recharge": 90}
		if ctx.hasMainAttr("dmg", 4) && ctx.hasMainAttrAny(5, "cpct", "cdmg", "def") && critScore(ctx) > 180 {
			return "云堇-输出", map[string]float64{"atk": 75, "def": 100, "cpct": 100, "cdmg": 100, "dmg": 100, "recharge": 75}
		}
		return miaoDef(ctx, weights)
	case "钟离":
		weights := miaoDefaultWeights(ctx.Name)
		title := []string{}
		if ctx.WeaponName == "西风长枪" {
			title = append(title, "西风枪")
			weights["cpct"] = 100
		}
		if critScore(ctx) > 240 {
			title = append(title, "战斗")
			weights["hp"] = 80
			weights["atk"] = 75
			weights["cpct"] = 100
			weights["cdmg"] = 100
			weights["dmg"] = 100
			weights["recharge"] = 30
		}
		if len(title) > 0 {
			return miaoRuleTitle(ctx.Name, strings.Join(title, "")), weights
		}
		return miaoDef(ctx, weights)
	case "兹白":
		weights := miaoDefaultWeights(ctx.Name)
		if ctx.WeaponName == "息燧之笛" {
			weights["def"] = 75
			return miaoRuleTitle(ctx.Name, "息燧"), weights
		}
		return miaoDef(ctx, weights)
	default:
		return miaoDef(ctx, miaoDefaultWeights(ctx.Name))
	}
}

func miaoDef(ctx artifactRuleContext, weights map[string]float64) (string, map[string]float64) {
	ret := cloneFloatMap(weights)
	title := []string{}

	// 对齐 ArtisMarkCfg.def：武器、绝缘4、西风系列会二次调整权重标题。
	if boost, ok := miaoWeaponWeightBoosts[ctx.WeaponName]; ok && ret["atk"] > 0 {
		if miaoWeaponCheck(ret, boost.Attr, boost.Max, boost.Min, 100, ctx.WeaponAffix) {
			if boost.Abbr != "" {
				title = append(title, boost.Abbr)
			} else {
				title = append(title, ctx.WeaponName)
			}
		}
	}

	maxWeight := maxFloat(ret["atk"], ret["hp"], ret["def"], ret["mastery"])
	if ctx.hasSet("绝缘4") && miaoCheck(ret, "recharge", maxWeight, 75) {
		title = append(title, "绝缘4")
	}

	if favoniusWeaponPattern.MatchString(ctx.WeaponName) && ret["cpct"] < 100 {
		ret["cpct"] = 100
		title = append(title, "西风")
	}

	label := "通用"
	if len(title) > 0 {
		label = strings.Join(title, "")
	}
	return buildMiaoClassTitle(ctx.Name, label), ret
}

func miaoCheck(weights map[string]float64, key string, maxValue float64, plus float64) bool {
	original := weights[key]
	if original >= maxValue {
		return false
	}
	weights[key] = minFloat(roundFloat(original+plus), maxValue)
	return true
}

func miaoWeaponCheck(weights map[string]float64, key string, maxAffixAttr float64, minAffixAttr float64, maxValue float64, affix int) bool {
	original := weights[key]
	if original == maxValue {
		return false
	}
	plus := minAffixAttr + (maxAffixAttr-minAffixAttr)*float64(affix-1)/4
	weights[key] = minFloat(roundFloat(original+plus), maxValue)
	return true
}

func miaoDefaultWeights(name string) map[string]float64 {
	if weights, ok := miaoUsefulAttrWeights[name]; ok {
		return cloneFloatMap(weights)
	}
	return cloneFloatMap(defaultMiaoAttrWeights)
}

func miaoRuleTitle(name string, label string) string {
	if strings.TrimSpace(label) == "" {
		return buildMiaoClassTitle(name, "通用")
	}
	return name + "-" + label
}

func buildMiaoClassTitle(name string, label string) string {
	abbr := strings.TrimSpace(miaoCharacterAbbrs[name])
	if abbr == "" {
		abbr = strings.TrimSpace(name)
	}
	if abbr == "" {
		abbr = "通用"
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = "通用"
	}
	return abbr + "-" + label
}

func travelerMiaoRule(ctx artifactRuleContext) (string, map[string]float64) {
	switch ctx.Element {
	case "anemo":
		return "风主", map[string]float64{"hp": 0, "atk": 75, "def": 0, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "phy": 0, "recharge": 55, "heal": 0}
	case "geo":
		return "岩主", map[string]float64{"hp": 0, "atk": 75, "def": 0, "cpct": 100, "cdmg": 100, "mastery": 0, "dmg": 100, "phy": 0, "recharge": 55, "heal": 0}
	case "electro":
		return "雷主", map[string]float64{"hp": 0, "atk": 75, "def": 0, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "phy": 0, "recharge": 75, "heal": 0}
	case "dendro":
		return "草主", map[string]float64{"hp": 0, "atk": 75, "def": 0, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "phy": 0, "recharge": 55, "heal": 0}
	case "hydro":
		return "水主", map[string]float64{"hp": 75, "atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "recharge": 55}
	case "pyro":
		return "火主", map[string]float64{"hp": 0, "atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "recharge": 55}
	default:
		return "旅行者", map[string]float64{"hp": 0, "atk": 75, "cpct": 100, "cdmg": 100, "mastery": 75, "dmg": 100, "recharge": 55}
	}
}

func (ctx artifactRuleContext) hasSet(check string) bool {
	for _, alias := range strings.Split(check, ",") {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			continue
		}
		if strings.HasSuffix(alias, "4") {
			name := strings.TrimSuffix(alias, "4")
			if ctx.SetCounts[normalizeArtifactSetAlias(name)] >= 4 {
				return true
			}
			continue
		}
		if ctx.SetCounts[normalizeArtifactSetAlias(alias)] > 0 {
			return true
		}
	}
	return false
}

// hasMainAttr 对应喵喵 artis.is('dmg', 4) 这类判断。
func (ctx artifactRuleContext) hasMainAttr(attr string, positions ...int) bool {
	if len(positions) == 0 {
		positions = []int{3, 4, 5}
	}
	for _, pos := range positions {
		if !artifactMainAttrMatches(ctx.MainAttrByPos[pos], attr) {
			return false
		}
	}
	return true
}

func (ctx artifactRuleContext) hasMainAttrAny(pos int, attrs ...string) bool {
	main := ctx.MainAttrByPos[pos]
	for _, attr := range attrs {
		if artifactMainAttrMatches(main, attr) {
			return true
		}
	}
	return false
}

func artifactMainAttrMatches(main string, attr string) bool {
	if main == attr {
		return true
	}
	if attr == "dmg" && isElementDamageKey(main) {
		return true
	}
	return false
}

func normalizeArtifactSetAlias(name string) string {
	name = strings.TrimSpace(name)
	switch name {
	case "冰风迷途的勇士":
		return "冰套"
	case "绝缘之旗印":
		return "绝缘"
	default:
		return strings.TrimSuffix(name, "4")
	}
}

func normalizeMiaoElement(element string) string {
	switch strings.ToLower(strings.TrimSpace(element)) {
	case "pyro", "fire":
		return "pyro"
	case "hydro", "water":
		return "hydro"
	case "electro", "elec":
		return "electro"
	case "dendro", "grass":
		return "dendro"
	case "anemo", "wind":
		return "anemo"
	case "geo", "rock":
		return "geo"
	case "cryo", "ice":
		return "cryo"
	default:
		return strings.ToLower(strings.TrimSpace(element))
	}
}

func attrValue(ctx artifactRuleContext, key string) float64 {
	if ctx.Attrs == nil {
		return math.NaN()
	}
	value, ok := ctx.Attrs[key]
	if !ok {
		return math.NaN()
	}
	return value
}

func critScore(ctx artifactRuleContext) float64 {
	return attrValue(ctx, "cpct")*2 + attrValue(ctx, "cdmg")
}

func maxFloat(values ...float64) float64 {
	ret := 0.0
	for _, value := range values {
		if value > ret {
			ret = value
		}
	}
	return ret
}

func minFloat(left float64, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

func roundFloat(value float64) float64 {
	if value >= 0 {
		return float64(int(value + 0.5))
	}
	return float64(int(value - 0.5))
}
