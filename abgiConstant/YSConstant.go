package abgiConstant

import "strings"

// NormalizeMaterialName 统一鳗类和蟹类的统计名称，其他材料保持原名。
func NormalizeMaterialName(name string) string {
	// 明确的名称归并优先于模糊匹配，新增品种无需逐项维护别名。
	switch {
	case strings.Contains(name, "鳗"):
		return "鳗鱼"
	case strings.Contains(name, "蟹"):
		return "螃蟹"
	default:
		return name
	}
}

// MaterialCategory 表示材料所属的采集、特产或掉落分类。
type MaterialCategory string

// 材料分类常量保持原有取值，兼容背包分类和拾取记录。
const (
	TeyvatCollect MaterialCategory = "通用采集"
	OtherCollect  MaterialCategory = "其他采集"
	MeatCollect   MaterialCategory = "肉类采集"

	MondstadtCollect MaterialCategory = "蒙德采集"
	LiyueCollect     MaterialCategory = "璃月采集"
	InazumaCollect   MaterialCategory = "稻妻采集"
	SumeruCollect    MaterialCategory = "须弥采集"
	FontaineCollect  MaterialCategory = "枫丹采集"
	NatlanCollect    MaterialCategory = "纳塔采集"
	NodKraiCollect   MaterialCategory = "挪德采集"
	SnezhnayaCollect MaterialCategory = "至冬采集"

	Mondstadtspecialty MaterialCategory = "蒙德特产"
	Liyuespecialty     MaterialCategory = "璃月特产"
	Inazumaspecialty   MaterialCategory = "稻妻特产"
	Sumeruspecialty    MaterialCategory = "须弥特产"
	Fontainespecialty  MaterialCategory = "枫丹特产"
	Natlanspecialty    MaterialCategory = "纳塔特产"
	NodKraispecialty   MaterialCategory = "挪德特产"
	Snezhnayaspecialty MaterialCategory = "至冬特产"

	CategoryDrop  MaterialCategory = "怪物掉落"
	CategoryOther MaterialCategory = "特殊物品"
	Mineral       MaterialCategory = "矿物"
)

// materialDefinition 将材料名称和分类放在同一条定义中，避免重复维护。
type materialDefinition struct {
	name         string           // 材料名称，保留现有名称及兼容写法。
	category     MaterialCategory // 空分类表示沿用原先未分类的行为，不写入分类映射。
	categoryOnly bool             // 为真时仅提供分类，不参与标准名称匹配和路线材料识别。
}

// materialDefinitions 是材料数据的唯一维护入口，字段依次为名称、分类、是否仅用于分类。
// 新增普通材料只需追加一条 {"材料名称", 分类常量, false}，两个导出变量会自动生成。
// 普通条目的顺序保持原 Material 不变，避免相似度相同时改变优先匹配结果。
// 历史上仅存在于分类映射的名称标记为 true，避免扩大已有匹配范围。
var materialDefinitions = []materialDefinition{
	// 采集材料：保留原有顺序，原先缺少分类的材料继续使用空分类。
	{"晶蝶", OtherCollect, false},
	{"野猪", "", false},
	{"松鼠", "", false},
	{"狐狸", "", false},
	{"鼬", "", false},
	{"鸟", MeatCollect, false},
	{"鱼", MeatCollect, false},
	{"鲈鱼", MeatCollect, false},
	{"鸭子", "", false},
	{"兽肉", MeatCollect, false},
	{"禽肉", MeatCollect, false},
	{"神秘的肉", MeatCollect, false},
	{"鱼肉", MeatCollect, false},
	{"鳗肉", MeatCollect, false},
	{"螃蟹", OtherCollect, false},
	{"青蛙", OtherCollect, false},
	{"发光髓", OtherCollect, false},
	{"蜥蜴尾巴", OtherCollect, false},
	{"晶核", OtherCollect, false},
	{"鳅鳅宝玉", OtherCollect, false},
	{"吉光虫", OtherCollect, false},
	{"燃素蜜虫", OtherCollect, false},
	{"固晶甲虫", OtherCollect, false},
	{"月萤虫", OtherCollect, false},
	{"沉玉仙茗", LiyueCollect, false},
	{"风息花", MondstadtCollect, false},
	{"土豆", OtherCollect, false},
	{"小麦", OtherCollect, false},
	{"黑麦", OtherCollect, false},
	{"西红柿", OtherCollect, false},
	{"卷心菜", OtherCollect, false},
	{"小灯草", Mondstadtspecialty, false},
	{"嘟嘟莲", Mondstadtspecialty, false},
	{"落落莓", Mondstadtspecialty, false},
	{"塞西莉亚花", Mondstadtspecialty, false},
	{"慕风蘑菇", Mondstadtspecialty, false},
	{"蒲公英籽", Mondstadtspecialty, false},
	{"钩钩果", Mondstadtspecialty, false},
	{"风车菊", Mondstadtspecialty, false},
	{"霓裳花", Liyuespecialty, false},
	{"清心", Liyuespecialty, false},
	{"琉璃袋", Liyuespecialty, false},
	{"琉璃百合", Liyuespecialty, false},
	{"夜泊石", Liyuespecialty, false},
	{"绝云椒椒", Liyuespecialty, false},
	{"星螺", Liyuespecialty, false},
	{"石珀", Liyuespecialty, false},
	{"清水玉", Liyuespecialty, false},
	{"海灵芝", Inazumaspecialty, false},
	{"鬼兜虫", Inazumaspecialty, false},
	{"绯樱绣球", Inazumaspecialty, false},
	{"鸣草", Inazumaspecialty, false},
	{"珊瑚真珠", Inazumaspecialty, false},
	{"晶化骨髓", Inazumaspecialty, false},
	{"血斛", Inazumaspecialty, false},
	{"天云草实", Inazumaspecialty, false},
	{"幽灯蕈", Inazumaspecialty, false},
	{"沙脂蛹", Sumeruspecialty, false},
	{"月莲", Sumeruspecialty, false},
	{"帕蒂沙兰", Sumeruspecialty, false},
	{"树王圣体菇", Sumeruspecialty, false},
	{"圣金虫", Sumeruspecialty, false},
	{"万相石", Sumeruspecialty, false},
	{"悼灵花", Sumeruspecialty, false},
	{"劫波莲", Sumeruspecialty, false},
	{"赤念果", Sumeruspecialty, false},
	{"苍晶螺", Fontainespecialty, false},
	{"海露花", Fontainespecialty, false},
	{"柔灯铃", Fontainespecialty, false},
	{"子探测单元", Fontainespecialty, false},
	{"湖光铃兰", Fontainespecialty, false},
	{"幽光星星", Fontainespecialty, false},
	{"虹彩蔷薇", Fontainespecialty, false},
	{"初露之源", Fontainespecialty, false},
	{"浪沫羽鳃", Natlanspecialty, false},
	{"灼灼彩菊", Natlanspecialty, false},
	{"肉龙掌", Natlanspecialty, false},
	{"青蜜莓", Natlanspecialty, false},
	{"枯叶紫英", Natlanspecialty, false},
	{"微光角菌", Natlanspecialty, false},
	{"云岩裂叶", Natlanspecialty, false},
	{"琉鳞石", Natlanspecialty, false},
	{"奇异的「牙齿」", MondstadtCollect, false},
	{"冰雾花花朵", TeyvatCollect, false},
	{"烈焰花花蕊", TeyvatCollect, false},
	{"便携轴承", NodKraispecialty, false},
	{"霜盏花", NodKraispecialty, false},
	{"月落银", NodKraispecialty, false},
	{"铁块", Mineral, false},
	{"甜甜花", TeyvatCollect, false},
	{"胡萝卜", TeyvatCollect, false},
	{"蘑菇", TeyvatCollect, false},
	{"松茸", TeyvatCollect, false},
	{"松果", TeyvatCollect, false},
	{"金鱼草", MondstadtCollect, false},
	{"莲蓬", LiyueCollect, false},
	{"薄荷", TeyvatCollect, false},
	{"鸟蛋", TeyvatCollect, false},
	{"树莓", TeyvatCollect, false},
	{"白萝卜", TeyvatCollect, false},
	{"苹果", TeyvatCollect, false},
	{"马尾", LiyueCollect, false},
	{"日落果", TeyvatCollect, false},
	{"竹笋", LiyueCollect, false},
	{"海草", InazumaCollect, false},
	{"堇瓜", InazumaCollect, false},
	{"星蕈", SumeruCollect, false},
	{"墩墩桃", SumeruCollect, false},
	{"须弥蔷薇", SumeruCollect, false},
	{"香辛果", SumeruCollect, false},
	{"枣椰", SumeruCollect, false},
	{"泡泡桔", FontaineCollect, false},
	{"汐藻", FontaineCollect, false},
	{"茉洁草", FontaineCollect, false},
	{"久雨莲", FontaineCollect, false},
	{"颗粒果", NatlanCollect, false},
	{"烛伞蘑菇", NatlanCollect, false},
	{"澄晶实", NatlanCollect, false},
	{"红果果菇", NatlanCollect, false},
	{"苦种", NatlanCollect, false},
	{"烬芯花", NatlanCollect, false},
	{"夏槲果", NodKraiCollect, false},
	{"白灵果", NodKraiCollect, false},
	{"寒涌石", NodKraiCollect, false},
	{"宿影花", NodKraiCollect, false},
	{"白铁块", Mineral, false},
	{"星银矿石", Mineral, false},
	{"电气水晶", TeyvatCollect, false},
	{"水晶块", Mineral, false},
	{"紫晶块", Mineral, false},
	{"萃凝晶", Mineral, false},
	{"魔晶块", Mineral, false},
	{"钓鱼点", CategoryOther, false},
	{"虹滴晶", Mineral, false},
	{"冷鲜肉", MondstadtCollect, false},
	{"蝴蝶", OtherCollect, false},
	{"萤火虫", OtherCollect, false},
	{"蝴蝶的翅膀", OtherCollect, false},
	{"毗波耶", SumeruCollect, false},
	{"凝月泪滴", NodKraispecialty, false},
	{"植绒草", Snezhnayaspecialty, false},
	{"蜂蜜", Snezhnayaspecialty, false},

	// 掉落材料：经验书原先没有分类，保留其未分类状态。
	{"偏光棱镜", CategoryDrop, false},
	{"地脉的旧枝", CategoryDrop, false},
	{"大英雄的经验", "", false},
	{"特工祭刀", CategoryDrop, false},
	{"冒险家的经验", "", false},
	{"水晶棱镜", CategoryDrop, false},
	{"混沌炉心", CategoryDrop, false},
	{"猎兵祭刀", CategoryDrop, false},
	{"流浪者的经验", "", false},
	{"混沌回路", CategoryDrop, false},
	{"石化的骨片", CategoryDrop, false},
	{"黯淡棱镜", CategoryDrop, false},
	{"混沌装置", CategoryDrop, false},
	{"结实的骨片", CategoryDrop, false},
	{"隐兽鬼爪", CategoryDrop, false},
	{"黑晶号角", CategoryDrop, false},
	{"脆弱的骨片", CategoryDrop, false},
	{"隐兽利爪", CategoryDrop, false},
	{"雾虚灯芯", CategoryDrop, false},
	{"黑铜号角", CategoryDrop, false},
	{"沉重号角", CategoryDrop, false},
	{"混沌真眼", CategoryDrop, false},
	{"隐兽指爪", CategoryDrop, false},
	{"雾虚草囊", CategoryDrop, false},
	{"地脉的新芽", CategoryDrop, false},
	{"幽邃刻像", CategoryDrop, false},
	{"混沌枢纽", CategoryDrop, false},
	{"雾虚花粉", CategoryDrop, false},
	{"地脉的枯叶", CategoryDrop, false},
	{"夤夜刻像", CategoryDrop, false},
	{"混沌机关", CategoryDrop, false},
	{"督察长祭刀", CategoryDrop, false},
	{"初生的浊水幻灵", CategoryDrop, false},
	{"晦暗刻像", CategoryDrop, false},
	{"混浊棱晶", CategoryDrop, false},
	{"老旧的役人怀表", CategoryDrop, false},
	{"浊水的一掬", CategoryDrop, false},
	{"渊光鳍翅", CategoryDrop, false},
	{"破缺棱晶", CategoryDrop, false},
	{"茁壮菌核", CategoryDrop, false},
	{"休眠菌核", CategoryDrop, false},
	{"月色鳍翅", CategoryDrop, false},
	{"浊水的一滴", CategoryDrop, false},
	{"锲纹的横脊", CategoryDrop, false},
	{"失活菌核", CategoryDrop, false},
	{"密固的横脊", CategoryDrop, false},
	{"异界生命核", CategoryDrop, false},
	{"羽状鳍翅", CategoryDrop, false},
	{"外世突触", CategoryDrop, false},
	{"未熄的剑柄", CategoryDrop, false},
	{"残毁的横脊", CategoryDrop, false},
	{"混沌锚栓", CategoryDrop, false},
	{"混沌模块", CategoryDrop, false},
	{"漫游者的盛放之花", CategoryDrop, false},
	{"裂断的剑柄", CategoryDrop, false},
	{"隙间之核", CategoryDrop, false},
	{"何人所珍藏之花", CategoryDrop, false},
	{"役人的时时刻刻", CategoryDrop, false},
	{"残毁的剑柄", CategoryDrop, false},
	{"混沌容器", CategoryDrop, false},
	{"役人的制式怀表", CategoryDrop, false},
	{"意志巡游的符像", CategoryDrop, false},
	{"来自何处的待放之花", CategoryDrop, false},
	{"辉光棱晶", CategoryDrop, false},
	{"史莱姆凝液", CategoryDrop, false},
	{"意志明晰的寄偶", CategoryDrop, false},
	{"繁光躯外骸", CategoryDrop, false},
	{"迷光的蜷叶之心", CategoryDrop, false},
	{"不祥的面具", CategoryDrop, false},
	{"惑光的阔叶", CategoryDrop, false},
	{"意志破碎的残片", CategoryDrop, false},
	{"稀光遗骼", CategoryDrop, false},
	{"失光块骨", CategoryDrop, false},
	{"折光的胚芽", CategoryDrop, false},
	{"污秽的面具", CategoryDrop, false},
	{"聚燃的游像眼", CategoryDrop, false},
	{"幽雾兜盔", CategoryDrop, false},
	{"破损的面具", CategoryDrop, false},
	{"聚燃的命种", CategoryDrop, false},
	{"明燃的棱状壳", CategoryDrop, false},
	{"蕴热的背壳", CategoryDrop, false},
	{"冷裂壳块", CategoryDrop, false},
	{"幽雾片甲", CategoryDrop, false},
	{"禁咒绘卷", CategoryDrop, false},
	{"聚燃的石块", CategoryDrop, false},
	{"封魔绘卷", CategoryDrop, false},
	{"幽雾化形", CategoryDrop, false},
	{"秘源真芯", CategoryDrop, false},
	{"霜夜的煌荣", CategoryDrop, false},
	{"史莱姆原浆", CategoryDrop, false},
	{"导能绘卷", CategoryDrop, false},
	{"秘源机鞘", CategoryDrop, false},
	{"霜夜的柔辉", CategoryDrop, false},
	{"历战的箭簇", CategoryDrop, false},
	{"史莱姆清", CategoryDrop, false},
	{"秘源轴", CategoryDrop, false},
	{"霜夜的残照", CategoryDrop, false},
	{"原素花蜜", CategoryDrop, false},
	{"异海之块", CategoryDrop, false},
	{"浮游干核", CategoryDrop, false},
	{"锐利的箭簇", CategoryDrop, false},
	{"孢囊晶尘", CategoryDrop, false},
	{"异海凝珠", CategoryDrop, false},
	{"微光花蜜", CategoryDrop, false},
	{"牢固的箭簇", CategoryDrop, false},
	{"奇械机芯齿轮", CategoryDrop, false},
	{"尉官的徽记", CategoryDrop, false},
	{"荧光孢粉", CategoryDrop, false},
	{"骗骗花蜜", CategoryDrop, false},
	{"名刀镡", CategoryDrop, false},
	{"士官的徽记", CategoryDrop, false},
	{"机关正齿轮", CategoryDrop, false},
	{"蕈兽孢子", CategoryDrop, false},
	{"啮合齿轮", CategoryDrop, false},
	{"影打刀镡", CategoryDrop, false},
	{"新兵的徽记", CategoryDrop, false},
	{"织金红绸", CategoryDrop, false},
	{"攫金鸦印", CategoryDrop, false},
	{"横行霸者的利齿", CategoryDrop, false},
	{"破旧的刀镡", CategoryDrop, false},
	{"镶边红绸", CategoryDrop, false},
	{"浮游晶化核", CategoryDrop, false},
	{"老练的坚齿", CategoryDrop, false},
	{"藏银鸦印", CategoryDrop, false},
	{"褪色红绸", CategoryDrop, false},
	{"寻宝鸦印", CategoryDrop, false},
	{"异色结晶石", CategoryDrop, false},
	{"浮游幽核", CategoryDrop, false},
	{"稚嫩的尖齿", CategoryDrop, false},
	{"磨损的执凭", CategoryDrop, false},
	{"龙冠武士的金哨", CategoryDrop, false},
	{"战士的铁哨", CategoryDrop, false},
	{"卫从的木哨", CategoryDrop, false},
	{"精制机轴", CategoryDrop, false},
	{"加固机轴", CategoryDrop, false},
	{"角蜥", OtherCollect, false},
	{"毁损机轴", CategoryDrop, false},
	{"霜镌的执凭", CategoryDrop, false},
	{"精致的执凭", CategoryDrop, false},

	// 6.4 版本新增材料。
	{"冬凌草", NodKraispecialty, false},
	{"松珀香", NodKraispecialty, false},
	{"深黯的勾喙", CategoryDrop, false},
	{"深黯的怪核", CategoryDrop, false},
	{"深黯的裂眼", CategoryDrop, false},

	// 7.0 版本新增材料。
	{"嵌合种", CategoryDrop, false},
	{"并生嵌合胞", CategoryDrop, false},
	{"源生嵌合体", CategoryDrop, false},
	{"幻造晶鳞石", CategoryDrop, false},
	{"幻造萤屑", CategoryDrop, false},
	{"幻造裂晶", CategoryDrop, false},
	{"灵生分蘖节", CategoryDrop, false},
	{"灵生盘枝心", CategoryDrop, false},
	{"灵生空根", CategoryDrop, false},
	{"沉积增生物", CategoryDrop, false},
	{"沉积残片", CategoryDrop, false},
	{"沉积结块", CategoryDrop, false},
	// 7.0 版本补充角色首领材料，供后续版本角色沿用。
	{"游空之物的断尾", CategoryDrop, false},

	// 7.2 版本新增材料。
	{"妖精绿艾", Snezhnayaspecialty, false},
	{"析晶褶伞", Snezhnayaspecialty, false},
	{"雪结片心", CategoryDrop, false},
	{"雪结镜心", CategoryDrop, false},
	{"雪结无明心", CategoryDrop, false},
	{"破碎的稳定锚", CategoryDrop, false},
	{"笼酸浆", SnezhnayaCollect, false},

	// 其他特殊物品。
	{"调查", CategoryOther, false},
	{"激活", CategoryOther, false},
	{"小怪", CategoryOther, false},
	{"精英", CategoryOther, false},

	// 仅用于分类的历史名称：不加入 Material，保持原有标准名匹配和路线识别行为。
	{"烈焰花", TeyvatCollect, true},
	{"冰晶蝶", OtherCollect, true},
	{"岩晶蝶", OtherCollect, true},
	{"草晶蝶", OtherCollect, true},
	{"风晶蝶", OtherCollect, true},
	{"水晶蝶", OtherCollect, true},
	{"雷晶蝶", OtherCollect, true},
	{"火晶蝶", OtherCollect, true},
	{"太阳蟹", OtherCollect, true},
	{"海蓝蟹", OtherCollect, true},
	{"薄红蟹", OtherCollect, true},
	{"黃金蟹", OtherCollect, true},
	{"将军蟹", OtherCollect, true},
	{"红角蜥", OtherCollect, true},
	{"蓝角蜥", OtherCollect, true},
	{"绿角蜥", OtherCollect, true},
	{"蓝蛙", OtherCollect, true},
	{"赤尾蜥", OtherCollect, true},
	{"嗜髄蜥", OtherCollect, true},
	{"泥蛙", OtherCollect, true},
	{"嗜髓蜥", OtherCollect, true},
	{"冰雾花", OtherCollect, true},
	{"金鰍鰍", OtherCollect, true},
	{"番茄", OtherCollect, true},
	{"黑背鲈鱼", MeatCollect, true},
	{"蓝鳍鲈鱼", MeatCollect, true},
	{"黃金鲈鱼", MeatCollect, true},
	{"蓝鲭鲈鱼", MeatCollect, true},
	{"赤鰭陆鳗鳗", MeatCollect, true},
	{"流沙鳗鳗", MeatCollect, true},
	{"藤纹陆鳗鳗", MeatCollect, true},
	{"赤鳍陆鳗鳗", MeatCollect, true},
	{"深海鳗鳗", MeatCollect, false},
	{"奇异的牙齿", MondstadtCollect, false},
	{"金鳅鳅", LiyueCollect, false},
	{"枯焦的星蕈", SumeruCollect, false},
	{"丛林树蛙", SumeruCollect, false},
	{"虹彩薔薇", FontaineCollect, false},
	{"冰星果", SnezhnayaCollect, false},
	{"红甜菜", SnezhnayaCollect, false},
	{"雪球花", SnezhnayaCollect, false},
	{"幽光萤石", SnezhnayaCollect, false},
	{"冰醋栗", SnezhnayaCollect, false},
	{"空羽蛾", Mondstadtspecialty, false},
	{"渊海髓矿", Inazumaspecialty, true},
	{"常世之荚", Inazumaspecialty, true},
	{"金蕨", Snezhnayaspecialty, false},
	{"霜仙花", Snezhnayaspecialty, false},

	// 鳗类统一使用此统计名称，历史鳗肉和品种名称保留以兼容已有分类查询。
	{"鳗鱼", MeatCollect, false},

	{"使用复活料理", TeyvatCollect, false},
}

// Material 和 MaterialCategoryMap 从同一份定义生成，保留原有名称和类型供现有调用方使用。
var Material, MaterialCategoryMap = buildMaterialData(materialDefinitions)

// buildMaterialData 按定义顺序生成标准材料列表，并为有分类的条目建立映射。
func buildMaterialData(definitions []materialDefinition) ([]string, map[string]MaterialCategory) {
	// 预分配容量，列表按定义顺序追加，不依赖映射的随机遍历顺序。
	materials := make([]string, 0, len(definitions))
	categories := make(map[string]MaterialCategory, len(definitions))
	for _, definition := range definitions {
		// 仅分类名称不参与标准材料匹配，保留原有识别范围。
		if !definition.categoryOnly {
			materials = append(materials, definition.name)
		}
		// 未分类材料不写入映射，保留原有的缺失键及默认分类处理。
		if definition.category != "" {
			categories[definition.name] = definition.category
		}
	}
	return materials, categories
}
