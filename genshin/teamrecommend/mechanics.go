package teamrecommend

import (
	"strings"

	"auto-bgi/genshin/moongazer"
)

// unknownMechanicNote 是未收录角色的统一降级提醒。
const unknownMechanicNote = "无内置专属机制摘要，请仅基于角色面板与游戏常识判断"

// characterMechanicNotes 保存高频角色和机制独特角色的紧凑玩法摘要。
var characterMechanicNotes = map[string]string{
	"Bennett":         "后台辅助/爆发治疗与攻击力加成；元素爆发领域按生命阈值治疗并加攻；C1取消低血限制并强化加攻，C6提供火附魔与火伤（是否点亮需确认）",
	"Furina":          "后台水元素与全队增伤；战技荒性持续扣血、芒性治疗，按需切换始基力；爆发按生命波动累积气氛值；C1起手气氛值，C2加速叠层并转生命上限，C6获得短时站场水附魔",
	"RaidenShogun":    "后台战技协同雷与元素爆发增伤，爆发后短时站场回能；注意愿力由全队爆发累积；C2显著强化爆发并无视防御",
	"Xiangling":       "后台火副C；锅巴挂火与产能，元素爆发旋火轮需要高充能；C4延长旋火轮持续时间",
	"Xingqiu":         "后台水副C；战技两段产球并提供减伤抗打断，爆发持续剑雨配合普攻；C2延长爆发并减水抗，C6强化剑雨并回能",
	"Yelan":           "后台水副C/增伤；战技疾跑标记并产球，爆发骰子协同攻击且提高场上角色伤害；C1增加战技次数，C2追加水箭，C6短时重击站场",
	"Nahida":          "后台草附着与精通辅助，可短暂站场；长按战技选取多目标并施加蕴种印，爆发按队伍元素强化摩耶之殿；C2使相关反应获得特殊暴击或减防",
	"Zhongli":         "后台护盾与减抗；点按战技立岩脊，长按生成玉璋护盾并注意岩脊共鸣；爆发石化，护盾覆盖期间提供全元素与物理减抗",
	"KaedeharaKazuha": "后台扩散增伤与聚怪，可短站场；点按或长按战技控制与下落，长按牵引更强；爆发染色并持续扩散，先按目标元素染色；C2提供精通，C6可站场风附魔",
	"Xilonen":         "后台减抗、治疗与增伤；战技后通过普攻积累源音采样并激活对应元素减抗，注意夜魂值与燃素；爆发治疗；C2强化对应元素队友，C6可站场",
	"Mavuika":         "可后台火副C或夜魂站场主C；战技在焚曜之环与驰轮车间切换，按点按或长按决定形态；爆发消耗战意并按战意强化，需通过队友行动积攒；C1提高夜魂与战意效率，C6完全强化形态",
	"Citlali":         "后台冰辅助、护盾与融化冻结增益；战技召唤伊兹帕帕并管理夜魂与白燧状态；爆发范围冰伤；C2显著提高精通并给护盾角色精通，C6围绕秘律之数增火水伤",
	"Skirk":           "冰元素站场主C；战技获得蛇之狡谋与虚境裂隙并进入七相一闪，强化普攻循环；爆发按蛇之狡谋转化伤害，注意资源与模式时长；C2增加资源并强化爆发，C6增加协同攻击与减伤",
	"Escoffier":       "后台冰副C、治疗与冰伤辅助；战技点按或长按切换厨艺机关模式，再由爆发或队友触发康复食疗；以冰水队为主，注意机关持续与治疗；C1冰队增暴伤，C6增强机关追击",
	"Ineffa":          "后台雷副C与护盾，围绕月感电；战技启动稳态载频并展开护盾，爆发范围雷伤并可再给当前角色护盾；注意月感电队友与护盾覆盖；C1给全队月感电增伤，C4提供回能",
	"Nicole":          "后台火辅助与增伤；战技按角色元素赋予虚己之赐并随时间升变圣祝之引，注意队伍元素匹配与增益对象；爆发补充范围火伤；C2提供额外攻击与对应抗性降低，C6升变全队并无视防御",
	"Zibai":           "岩/月结晶站场主C；战技进入月转时隙并管理时隙浮光，灵驹飞踏消耗或转化资源；爆发配合模式输出，注意模式连击与资源窗口；C2提升队伍月结晶，C6显著强化资源转伤",
	"Anastasya":       "冰后台辅助与星烁反应增益；战技依据加护在慈爱与荣耀效果间切换，爆发致新世界封存自身并分配荣勋；按队伍元素与封存时机安排循环；C1强化荣勋，C2提升对应反应或自身伤害，C6强化战技与星烁",
	"Arlecchino":      "火元素站场主C；战技施加血偿勒令，回收生命之契后进入红死之宴，普通攻击是主要输出；爆发可回收生命之契并治疗自身，注意无法接受队友常规治疗；C1提高红死之宴与抗打断，C2结令爆发，C6强化爆发与暴击",
	"Neuvillette":     "水元素站场主C；战技与爆发生成源水之滴，重击蓄力吸收水滴形成持续水束；通过不同元素反应叠遗龙之荣；C1开局获得一层并提高抗打断，C6延长重击并追加洪流",
}

// characterMechanicAliases 兼容少量中文快照名和历史英文别名。
var characterMechanicAliases = map[string]string{
	"班尼特": "Bennett", "芙宁娜": "Furina", "雷电将军": "RaidenShogun", "香菱": "Xiangling", "行秋": "Xingqiu",
	"夜兰": "Yelan", "纳西妲": "Nahida", "钟离": "Zhongli", "枫原万叶": "KaedeharaKazuha", "万叶": "KaedeharaKazuha",
	"希诺宁": "Xilonen", "玛薇卡": "Mavuika", "茜特菈莉": "Citlali", "丝柯克": "Skirk", "爱可菲": "Escoffier",
	"伊涅芙": "Ineffa", "尼可": "Nicole", "兹白": "Zibai", "安娜丝塔夏": "Anastasya", "阿蕾奇诺": "Arlecchino", "那维莱特": "Neuvillette",
}

// characterMechanicNote 根据角色 key 或名称返回专属摘要，并为未知角色提供降级提醒。
func characterMechanicNote(character Character) string {
	key := strings.TrimSpace(character.Key)
	if alias, ok := characterMechanicAliases[strings.TrimSpace(character.Name)]; ok {
		key = alias
	}
	if note := characterMechanicNotes[key]; note != "" {
		return note
	}
	return unknownMechanicNote
}

// weaponMechanicNote 根据 GOOD key 或中文名称识别武器的功能机制。
func weaponMechanicNote(weapon Weapon) string {
	if info := moongazer.RecommendationWeaponByKey(weapon.Key); info.MechanicNote != "" {
		return info.MechanicNote
	}
	name := strings.TrimSpace(weapon.Name)
	nameNotes := []struct {
		keyword string
		note    string
	}{
		{"千夜浮梦", "按队伍元素提供元素精通与元素伤害增益；精炼提高团队增益"},
		{"苍古自由之誓", "触发元素反应叠加印记；满层为全队提供攻击、普攻、重击与下落攻击增益"},
		{"终末嗟叹之诗", "后台战技或爆发命中叠加印记；满层为全队提供攻击力与元素精通增益"},
		{"西福斯的月光", "按元素精通转化自身与全队元素充能效率；精炼提高充能转化"},
		{"原木刀", "草元素反应掉落叶片；拾取角色获得元素精通，精炼提高增益持续时间"},
		{"铁蜂刺", "造成元素伤害后提高造成的伤害；精炼提高元素增伤效果"},
		{"证誓之明瞳", "施放元素战技后提高元素充能效率；精炼提高充能与持续收益"},
		{"讨龙英杰谭", "切人后提升下一位角色攻击力；适合辅助轮换，精炼提高切人攻击力加成"},
		{"金珀", "施放元素爆发后团队回血并回复能量；精炼提高治疗与回能效果"},
	}
	for _, item := range nameNotes {
		if strings.Contains(name, item.keyword) {
			return item.note
		}
	}
	if strings.Contains(name, "西风") {
		return "暴击产无色微粒；可为队伍补充元素能量，精炼提高触发率并缩短冷却"
	}
	if strings.Contains(name, "祭礼") {
		return "战技命中概率重置战技冷却；可追加战技与产球，精炼提高触发率并缩短冷却"
	}
	return ""
}

// EnrichSnapshotMechanics 为快照补充角色与武器机制摘要，保持原始面板字段不变。
func EnrichSnapshotMechanics(snapshot *Snapshot) {
	for index := range snapshot.Characters {
		character := &snapshot.Characters[index]
		character.MechanicNote = characterMechanicNote(*character)
		if character.CurrentWeapon != nil {
			character.CurrentWeapon.MechanicNote = weaponMechanicNote(*character.CurrentWeapon)
		}
	}
	for index := range snapshot.Weapons {
		snapshot.Weapons[index].MechanicNote = weaponMechanicNote(snapshot.Weapons[index])
	}
}

// characterNeedsUtility 判断角色摘要是否有充能、辅助、治疗或后台功能需求。
func characterNeedsUtility(character Character) bool {
	note := character.MechanicNote
	if note == "" {
		note = characterMechanicNote(character)
	}
	return strings.Contains(note, "后台") || strings.Contains(note, "辅助") || strings.Contains(note, "治疗") || strings.Contains(note, "充能") || strings.Contains(note, "护盾") || strings.Contains(note, "增伤")
}
