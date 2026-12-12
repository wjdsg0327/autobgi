package Mihoyo // 提供本地武器被动资料读取能力。

import (
	_ "embed"       // 嵌入公开的武器资料 JSON。
	"encoding/json" // 解析武器资料 JSON。
	"fmt"           // 构造精炼文本占位符。
	"math"          // 计算武器等级插值。
	"strconv"       // 格式化武器属性数值。
	"strings"       // 替换被动文本占位符。
	"sync"          // 保护资料初始化。
)

// weaponMiaoDataFile 嵌入当前项目随版本固定的武器资料快照。
//
//go:embed weapon_miao_data.json
var weaponMiaoDataFile []byte

// miaoWeaponDataFile 描述公开武器资料快照的顶层结构。
type miaoWeaponDataFile struct {
	Source  string                        `json:"source"`  // 保存资料来源。
	Commit  string                        `json:"commit"`  // 保存资料版本。
	Weapons map[string]miaoWeaponDataItem `json:"weapons"` // 保存武器 ID 索引。
}

// miaoWeaponDataItem 保存单把武器的被动模板和精炼参数。
type miaoWeaponDataItem struct {
	Name       string              `json:"name"`       // 保存武器名称。
	Star       int                 `json:"star"`       // 保存武器星级。
	Type       string              `json:"type"`       // 保存武器类型英文键。
	AffixTitle string              `json:"affixTitle"` // 保存武器被动名称。
	Desc       string              `json:"desc"`       // 保存武器背景说明。
	Attr       miaoWeaponAttr      `json:"attr"`       // 保存基础攻击力和副属性成长表。
	AffixData  miaoWeaponAffixData `json:"affixData"`  // 保存被动文本和精炼数值。
}

// miaoWeaponAttr 保存喵喵武器资料中的基础攻击力和副属性成长数据。
type miaoWeaponAttr struct {
	Atk       map[string]float64 `json:"atk"`       // 保存各等级基础攻击力。
	BonusKey  string             `json:"bonusKey"`  // 保存副属性内部键。
	BonusData map[string]float64 `json:"bonusData"` // 保存副属性各等级数值。
}

// miaoWeaponAffixData 保存被动文本及 $[n] 精炼参数。
type miaoWeaponAffixData struct {
	Text  string              `json:"text"`  // 保存被动文本模板。
	Datas map[string][]string `json:"datas"` // 保存每个精炼参数。
}

var (
	weaponMiaoOnce sync.Once          // 确保嵌入资料只解析一次。
	weaponMiaoData miaoWeaponDataFile // 保存解析后的武器资料。
)

// WeaponEffectInfo 是供 AI 上下文使用的武器被动摘要。
type WeaponEffectInfo struct {
	Name         string // 保存武器名称。
	Star         int    // 保存武器星级。
	AffixTitle   string // 保存被动名称。
	Description  string // 保存展开精炼参数后的被动效果。
	Source       string // 保存资料来源标识。
	PassiveFound bool   // 标记是否找到被动资料。
}

// WeaponEffectByID 按武器 ID 和精炼等级返回展开后的被动效果。
func WeaponEffectByID(id int, refinement int) (WeaponEffectInfo, bool) {
	item, ok := miaoWeaponByID(id)                           // 根据米游社武器 ID 查找资料。
	if !ok || strings.TrimSpace(item.AffixData.Text) == "" { // 缺少被动文本时返回明确的未找到状态。
		return WeaponEffectInfo{}, false
	}
	if refinement < 1 { // 米游社异常精炼值按一精处理。
		refinement = 1
	}
	if refinement > 5 { // 防止异常精炼值越界资料数组。
		refinement = 5
	}
	text := item.AffixData.Text                     // 复制被动模板后展开精炼参数。
	for key, values := range item.AffixData.Datas { // 替换每个精炼参数占位符。
		if len(values) == 0 {
			continue
		} // 空参数数组不参与替换。
		index := refinement - 1 // 资料数组按精炼一到五排列。
		if index >= len(values) {
			index = len(values) - 1
		} // 兼容只有部分精炼值的资料。
		text = strings.ReplaceAll(text, "$["+key+"]", values[index]) // 写入当前精炼数值。
	}
	return WeaponEffectInfo{Name: item.Name, Star: item.Star, AffixTitle: item.AffixTitle, Description: strings.TrimSpace(text), Source: "miao-plugin weapon data", PassiveFound: true}, true // 返回可追溯的武器效果。
}

// WeaponStatsByID 按武器等级和突破等级展开喵喵的基础攻击力与副属性。
func WeaponStatsByID(id int, level int, promote int) (*GenshinWeaponStat, *GenshinWeaponStat, bool) {
	item, ok := miaoWeaponByID(id) // 复用固定嵌入快照，避免运行时访问网络。
	if !ok {
		return nil, nil, false
	}

	mainValue, mainOK := weaponAttackValue(item.Attr.Atk, level, promote) // 基础攻击力按喵喵算法线性插值。
	mainStat := buildWeaponStat("atk", "基础攻击力", mainValue, false, mainOK) // 统一成前端直接消费的字段。

	bonusKey, bonusName, bonusPercent := weaponBonusDescriptor(item.Attr.BonusKey) // 解析副属性键和显示信息。
	bonusValue, bonusOK := weaponBonusValue(item.Attr.BonusData, level, promote)   // 副属性按突破区间分段成长。
	subStat := buildWeaponStat(bonusKey, bonusName, bonusValue, bonusPercent, bonusOK && bonusKey != "")

	if mainStat == nil && subStat == nil {
		return nil, nil, false
	}
	return mainStat, subStat, true
}

// miaoWeaponByID 只从一次解析后的嵌入快照取武器，保证评分页面不依赖网络。
func miaoWeaponByID(id int) (miaoWeaponDataItem, bool) {
	weaponMiaoOnce.Do(func() { // 延迟解析资料，避免普通请求承担初始化开销。
		_ = json.Unmarshal(weaponMiaoDataFile, &weaponMiaoData) // 损坏资料按未找到处理。
	})
	item, ok := weaponMiaoData.Weapons[fmt.Sprintf("%d", id)]
	return item, ok
}

// buildWeaponStat 将数值快照格式化成武器响应使用的规范字段。
func buildWeaponStat(key string, name string, value float64, percent bool, available bool) *GenshinWeaponStat {
	if !available {
		return nil
	}
	value = roundWeaponValue(value)
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if percent {
		text += "%"
	}
	return &GenshinWeaponStat{Key: key, Name: name, Value: text, RawValue: value, IsPercent: percent}
}

// weaponBonusDescriptor 将喵喵副属性键转换成稳定的前端显示名称。
func weaponBonusDescriptor(key string) (string, string, bool) {
	switch strings.TrimSpace(key) {
	case "atkPct":
		return "atkPct", "攻击力", true
	case "hpPct":
		return "hpPct", "生命值", true
	case "defPct":
		return "defPct", "防御力", true
	case "cpct":
		return "cpct", "暴击率", true
	case "cdmg":
		return "cdmg", "暴击伤害", true
	case "recharge":
		return "recharge", "元素充能效率", true
	case "mastery":
		return "mastery", "元素精通", false
	case "dmg":
		return "dmg", "元素伤害加成", true
	case "phy":
		return "phy", "物理伤害加成", true
	default:
		return "", "", false
	}
}

// weaponLevelRange 复刻喵喵按突破阶段选择等级区间的逻辑。
func weaponLevelRange(level int, promote int) (int, int) {
	steps := []int{1, 20, 40, 50, 60, 70, 80, 90}
	for index := 0; index < len(steps)-1; index++ {
		if (promote < 0 || index == promote) && level >= steps[index] && level <= steps[index+1] {
			return steps[index], steps[index+1]
		}
	}
	for index := 0; index < len(steps)-1; index++ {
		if level >= steps[index] && level <= steps[index+1] {
			return steps[index], steps[index+1]
		}
	}
	if level < steps[0] {
		return steps[0], steps[1]
	}
	return steps[len(steps)-2], steps[len(steps)-1]
}

// weaponValueAtLevel 读取左端突破后的值或普通值，并兼容资料缺少加号键的旧武器。
func weaponValueAtLevel(values map[string]float64, level int, preferPromoted bool) (float64, bool) {
	if preferPromoted {
		if value, ok := values[fmt.Sprintf("%d+", level)]; ok {
			return value, true
		}
	}
	value, ok := values[strconv.Itoa(level)]
	if ok {
		return value, true
	}
	if value, ok := values[fmt.Sprintf("%d+", level)]; ok {
		return value, true
	}
	return 0, false
}

// weaponAttackValue 按喵喵的线性公式计算当前等级基础攻击力。
func weaponAttackValue(values map[string]float64, level int, promote int) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	left, right := weaponLevelRange(level, promote)
	leftValue, leftOK := weaponValueAtLevel(values, left, true)
	rightValue, rightOK := weaponValueAtLevel(values, right, false)
	if !leftOK || !rightOK {
		return 0, false
	}
	if right == left {
		return leftValue, true
	}
	progress := float64(level-left) / float64(right-left)
	return leftValue + (rightValue-leftValue)*progress, true
}

// weaponBonusValue 按喵喵每五级一档的副属性成长公式计算当前数值。
func weaponBonusValue(values map[string]float64, level int, promote int) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	left, right := weaponLevelRange(level, promote)
	leftValue, leftOK := weaponValueAtLevel(values, left, true)
	rightValue, rightOK := weaponValueAtLevel(values, right, false)
	if !leftOK || !rightOK {
		return 0, false
	}
	stepCount := int(math.Ceil(float64(right-left) / 5))
	if stepCount <= 0 {
		return leftValue, true
	}
	step := (rightValue - leftValue) / float64(stepCount)
	currentStep := stepCount - int(math.Ceil(float64(right-level)/5))
	return leftValue + float64(currentStep)*step, true
}

// roundWeaponValue 保留喵喵面板常用的两位小数，避免插值浮点误差进入接口。
func roundWeaponValue(value float64) float64 {
	return math.Round(value*100) / 100
}
