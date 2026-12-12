package Mihoyo

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

func (list *characterPropertyList) UnmarshalJSON(data []byte) error {
	data = []byte(strings.TrimSpace(string(data)))
	if len(data) == 0 || string(data) == "null" {
		*list = nil
		return nil
	}

	if len(data) > 0 && data[0] == '[' {
		var items []characterProperty
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		*list = items
		return nil
	}

	// 米游社/缓存偶尔会把属性列表返回成对象 map，这里统一摊平成数组。
	var object map[string]characterProperty
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	items := make([]characterProperty, 0, len(object))
	for key, item := range object {
		if item.PropertyType == nil && item.PropID == nil && item.Type == nil {
			item.PropertyType = key
		}
		items = append(items, item)
	}
	*list = items
	return nil
}

// buildAvatarStats 将米游社面板属性归一化成喵喵规则使用的 key：
// cpct、cdmg、mastery、recharge 等动态规则都从这里读取。
func buildAvatarStats(item characterDetailItem) map[string]float64 {
	stats := map[string]float64{}
	propertyGroups := [][]characterProperty{
		item.Properties,
		item.SelectedProperties,
		item.BaseProperties,
		item.ExtraProperties,
	}

	for _, properties := range propertyGroups {
		for _, property := range properties {
			key := characterPropertyKey(property)
			if key == "" {
				continue
			}
			value, ok := characterPropertyNumber(property)
			if !ok {
				continue
			}
			stats[key] = normalizeCharacterStatValue(key, value)
		}
	}

	if len(stats) == 0 {
		return nil
	}
	return stats
}

// buildAvatarPanelStats 保留云崽详情图需要的面板拆分：
// 总值、基础值、加成值都会尽量从米游社原始字段读取，缺失时再用总值降级展示。
func buildAvatarPanelStats(item characterDetailItem) []GenshinPanelStat {
	seen := map[string]GenshinPanelStat{}
	propertyGroups := [][]characterProperty{
		item.Properties,
		item.SelectedProperties,
		item.BaseProperties,
		item.ExtraProperties,
	}

	for _, properties := range propertyGroups {
		for _, property := range properties {
			key := characterPropertyKey(property)
			if key == "" || !shouldExposePanelStat(key) {
				continue
			}

			value, valueOK := characterPropertyNumber(property)
			base, baseOK := parseCharacterPropertyNumber(property.Base)
			add, addOK := parseCharacterPropertyNumber(property.Add)
			if !valueOK {
				if !baseOK && !addOK {
					continue
				}
			} else {
				value = normalizeCharacterPanelStatValue(key, value, firstPropertyNumberRaw(property.Final, property.Value))
			}
			if addOK {
				add = normalizeCharacterPanelStatValue(key, add, property.Add)
			}
			if baseOK {
				base = normalizeCharacterPanelStatValue(key, base, property.Base)
			}
			if !valueOK && (baseOK || addOK) {
				value = base + add
				valueOK = true
			}
			if valueOK {
				if !baseOK && addOK {
					base = value - add
					baseOK = true
				}
				if baseOK && !addOK {
					add = value - base
					addOK = true
				}
			}

			stat := GenshinPanelStat{
				Key:       key,
				Name:      panelStatName(key, property.Name),
				Value:     formatPanelStatValue(key, value),
				RawValue:  value,
				IsPercent: isPanelPercentStat(key),
			}
			if baseOK {
				stat.Base = formatPanelStatValue(key, base)
				stat.RawBase = base
			}
			if addOK {
				stat.Add = formatPanelStatValue(key, add)
				stat.RawAdd = add
			}
			seen[key] = stat
		}
	}

	result := make([]GenshinPanelStat, 0, len(panelStatOrder))
	for _, key := range panelStatOrder {
		if stat, ok := seen[key]; ok {
			result = append(result, stat)
		}
	}
	return result
}

func firstPropertyNumberRaw(values ...any) any {
	for _, raw := range values {
		if _, ok := parseCharacterPropertyNumber(raw); ok {
			return raw
		}
	}
	return nil
}

var panelStatOrder = []string{"hp", "atk", "def", "mastery", "cpct", "cdmg", "recharge", "dmg", "phy", "heal"}

func shouldExposePanelStat(key string) bool {
	for _, allowed := range panelStatOrder {
		if key == allowed {
			return true
		}
	}
	return false
}

func panelStatName(key string, fallback string) string {
	switch key {
	case "hp":
		return "生命值"
	case "atk":
		return "攻击力"
	case "def":
		return "防御力"
	case "mastery":
		return "元素精通"
	case "cpct":
		return "暴击率"
	case "cdmg":
		return "暴击伤害"
	case "recharge":
		return "元素充能"
	case "dmg":
		return "伤害加成"
	case "phy":
		return "物理伤害"
	case "heal":
		return "治疗加成"
	default:
		return strings.TrimSpace(fallback)
	}
}

func isPanelPercentStat(key string) bool {
	switch key {
	case "cpct", "cdmg", "recharge", "dmg", "phy", "heal":
		return true
	default:
		return false
	}
}

func formatPanelStatValue(key string, value float64) string {
	value = math.Round(value*10) / 10
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if isPanelPercentStat(key) {
		return text + "%"
	}
	return text
}

func normalizeCharacterPanelStatValue(key string, value float64, raw any) float64 {
	if text, ok := raw.(string); ok && strings.Contains(text, "%") {
		return value
	}
	return normalizeCharacterStatValue(key, value)
}

func characterPropertyKey(property characterProperty) string {
	if key := characterPropertyKeyFromName(property.Name); key != "" {
		return key
	}
	for _, raw := range []any{property.PropertyType, property.PropID, property.Type} {
		if key := characterPropertyKeyFromType(raw); key != "" {
			return key
		}
	}
	return ""
}

func characterPropertyKeyFromName(name string) string {
	name = strings.TrimSpace(name)
	switch {
	case strings.Contains(name, "生命值"):
		return "hp"
	case strings.Contains(name, "攻击力"):
		return "atk"
	case strings.Contains(name, "防御力"):
		return "def"
	case strings.Contains(name, "暴击率"):
		return "cpct"
	case strings.Contains(name, "暴击伤害"):
		return "cdmg"
	case strings.Contains(name, "元素精通"):
		return "mastery"
	case strings.Contains(name, "元素充能效率"):
		return "recharge"
	case strings.Contains(name, "伤害加成"):
		return "dmg"
	case strings.Contains(name, "物理伤害"):
		return "phy"
	case strings.Contains(name, "治疗加成"):
		return "heal"
	default:
		return ""
	}
}

func characterPropertyKeyFromType(raw any) string {
	switch value := raw.(type) {
	case float64:
		return characterPropertyKeyFromPropID(int(value))
	case int:
		return characterPropertyKeyFromPropID(value)
	case string:
		value = strings.TrimSpace(value)
		if value == "" {
			return ""
		}
		if parsed, err := strconv.Atoi(value); err == nil {
			return characterPropertyKeyFromPropID(parsed)
		}
		switch value {
		case "FIGHT_PROP_HP", "FIGHT_PROP_MAX_HP":
			return "hp"
		case "FIGHT_PROP_ATTACK", "FIGHT_PROP_CUR_ATTACK":
			return "atk"
		case "FIGHT_PROP_DEFENSE":
			return "def"
		case "FIGHT_PROP_CRITICAL":
			return "cpct"
		case "FIGHT_PROP_CRITICAL_HURT":
			return "cdmg"
		case "FIGHT_PROP_CHARGE_EFFICIENCY":
			return "recharge"
		case "FIGHT_PROP_ELEMENT_MASTERY":
			return "mastery"
		case "FIGHT_PROP_FIRE_ADD_HURT", "FIGHT_PROP_ELEC_ADD_HURT", "FIGHT_PROP_WATER_ADD_HURT", "FIGHT_PROP_GRASS_ADD_HURT", "FIGHT_PROP_WIND_ADD_HURT", "FIGHT_PROP_ROCK_ADD_HURT", "FIGHT_PROP_ICE_ADD_HURT":
			return "dmg"
		case "FIGHT_PROP_PHYSICAL_ADD_HURT":
			return "phy"
		case "FIGHT_PROP_HEAL_ADD":
			return "heal"
		default:
			return ""
		}
	default:
		return ""
	}
}

func characterPropertyKeyFromPropID(propID int) string {
	switch propID {
	case rawPropHP, propHPFlat, 2000:
		return "hp"
	case rawPropHPPercent, propHPPercent, 2001:
		return "hpPct"
	case rawPropAttack, propATKFlat, 2002:
		return "atk"
	case rawPropAttackPercent, propATKPercent, 2003:
		return "atkPct"
	case rawPropDefense, propDEFFlat, 2004:
		return "def"
	case rawPropDefensePercent, propDEFPercent, 2005:
		return "defPct"
	case rawPropCritRate, propCritRate, 2006:
		return "cpct"
	case rawPropCritDamage, propCritDamage, 2007:
		return "cdmg"
	case rawPropEnergyRecharge, propEnergyRecharge, 2008:
		return "recharge"
	case rawPropHealingBonus, propHealingBonus, 2009:
		return "heal"
	case rawPropElementalMastery, propElementalMastery, 2010:
		return "mastery"
	case rawPropPhysicalBonus, propPhysicalBonus, 2011:
		return "phy"
	case rawPropPyroBonus, rawPropElectroBonus, rawPropHydroBonus, rawPropDendroBonus, rawPropAnemoBonus, rawPropGeoBonus, rawPropCryoBonus, propPyroBonus, propElectroBonus, propHydroBonus, propDendroBonus, propAnemoBonus, propGeoBonus, propCryoBonus:
		return "dmg"
	default:
		return ""
	}
}

func characterPropertyNumber(property characterProperty) (float64, bool) {
	for _, raw := range []any{property.Final, property.Value} {
		if value, ok := parseCharacterPropertyNumber(raw); ok {
			return value, true
		}
	}

	base, baseOK := parseCharacterPropertyNumber(property.Base)
	add, addOK := parseCharacterPropertyNumber(property.Add)
	if baseOK || addOK {
		return base + add, true
	}
	return 0, false
}

func parseCharacterPropertyNumber(raw any) (float64, bool) {
	switch value := raw.(type) {
	case float64:
		return value, true
	case int:
		return float64(value), true
	case string:
		value = strings.TrimSpace(strings.TrimSuffix(value, "%"))
		if value == "" {
			return 0, false
		}
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func normalizeCharacterStatValue(key string, value float64) float64 {
	switch key {
	case "cpct", "cdmg", "recharge", "dmg", "phy", "heal":
		// 有些响应返回 0.614，有些返回 61.4；喵喵规则按百分数数值比较。
		if value > 0 && value < 10 {
			return value * 100
		}
	}
	return value
}
