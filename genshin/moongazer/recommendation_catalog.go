package moongazer

import "strings"

// RecommendationCharacterInfo 保存推荐模块需要的角色图鉴信息。
type RecommendationCharacterInfo struct {
	Key        string
	Name       string
	Element    string
	WeaponType string
}

// RecommendationWeaponInfo 保存推荐模块需要的武器图鉴信息。
type RecommendationWeaponInfo struct {
	Key          string
	Name         string
	Type         string
	MechanicNote string
}

// RecommendationArtifactInfo 保存推荐模块需要的圣遗物图鉴信息。
type RecommendationArtifactInfo struct {
	Key  string
	Name string
}

// RecommendationCharacterByKey 按 GOOD key 查找角色的稳定中文资料。
func RecommendationCharacterByKey(key string) RecommendationCharacterInfo {
	data, _ := gameCharacterDataForKey(strings.TrimSpace(key))
	return RecommendationCharacterInfo{Key: key, Name: data.Name, Element: data.Element, WeaponType: data.Weapon}
}

// RecommendationWeaponByKey 按 GOOD key 查找武器名称和武器类型。
func RecommendationWeaponByKey(key string) RecommendationWeaponInfo {
	normalizedKey := strings.TrimSpace(key)
	data := moongazerWeaponData[normalizedKey]
	if data.Name == "" {
		data.Name = key
	}
	return RecommendationWeaponInfo{Key: key, Name: data.Name, Type: data.Type, MechanicNote: recommendationWeaponMechanics[normalizedKey]}
}

// recommendationWeaponMechanics 保存推荐上下文需要的紧凑武器机制提示。
var recommendationWeaponMechanics = map[string]string{
	"FavoniusCodex":                 "暴击产无色微粒；可为队伍补充元素能量，精炼提高触发率并缩短冷却",
	"FavoniusGreatsword":            "暴击产无色微粒；可为队伍补充元素能量，精炼提高触发率并缩短冷却",
	"FavoniusLance":                 "暴击产无色微粒；可为队伍补充元素能量，精炼提高触发率并缩短冷却",
	"FavoniusSword":                 "暴击产无色微粒；可为队伍补充元素能量，精炼提高触发率并缩短冷却",
	"FavoniusWarbow":                "暴击产无色微粒；可为队伍补充元素能量，精炼提高触发率并缩短冷却",
	"SacrificialBow":                "战技命中概率重置战技冷却；可追加战技与产球，精炼提高触发率并缩短冷却",
	"SacrificialFragments":          "战技命中概率重置战技冷却；可追加战技与产球，精炼提高触发率并缩短冷却",
	"SacrificialGreatsword":         "战技命中概率重置战技冷却；可追加战技与产球，精炼提高触发率并缩短冷却",
	"SacrificialSword":              "战技命中概率重置战技冷却；可追加战技与产球，精炼提高触发率并缩短冷却",
	"ThrillingTalesOfDragonSlayers": "切人后提升下一位角色攻击力；适合辅助轮换，精炼提高切人攻击力加成",
	"PrototypeAmber":                "施放元素爆发后团队回血并回复能量；精炼提高治疗与回能效果",
	"AThousandFloatingDreams":       "按队伍元素提供元素精通与元素伤害增益；精炼提高团队增益",
	"FreedomSworn":                  "触发元素反应叠加印记；满层为全队提供攻击、普攻、重击与下落攻击增益",
	"ElegyForTheEnd":                "后台战技或爆发命中叠加印记；满层为全队提供攻击力与元素精通增益",
	"XiphosMoonlight":               "按元素精通转化自身与全队元素充能效率；精炼提高充能转化",
	"SapwoodBlade":                  "草元素反应掉落叶片；拾取角色获得元素精通，精炼提高增益持续时间",
	"IronSting":                     "造成元素伤害后提高造成的伤害；精炼提高元素增伤效果",
	"OathswornEye":                  "施放元素战技后提高元素充能效率；精炼提高充能与持续收益",
	"KeyOfKhajNisut":                "生命值提升并按生命值为全队提供元素精通；精炼提高生命与团队精通",
	"WanderingEvenstar":             "按元素精通转化自身与队友攻击力；精炼提高转化攻击力",
	"HakushinRing":                  "触发雷元素相关反应后为相关元素提供团队伤害加成；精炼提高增伤",
	"AmenomaKageuchi":               "战技产生种子，爆发时消耗种子回复能量；精炼提高回能",
	"FleuveCendreFerryman":          "战技暴击率提升并提高元素充能；精炼提高战技暴击与充能",
	"KitainCrossSpear":              "战技增伤并以自身能量为代价回复后续能量；精炼提高战技收益与回能",
	"FruitOfFulfillment":            "元素充能副属性并提高元素精通；精炼提高精通与充能收益",
}

// RecommendationArtifactByKey 按 GOOD key 查找圣遗物套装名称。
func RecommendationArtifactByKey(key string) RecommendationArtifactInfo {
	data := moongazerArtifactSetData[strings.TrimSpace(key)]
	if data.Name == "" {
		data.Name = key
	}
	return RecommendationArtifactInfo{Key: key, Name: data.Name}
}
