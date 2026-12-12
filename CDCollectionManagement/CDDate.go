package CDCollectionManagement

import "strings"

// CDDateItem 表示一个材料或资源的刷新 CD 信息。
type CDDateItem struct {
	Category string `json:"category"` // 分类，如：地方特产、食材、素材、矿石
	Region   string `json:"region"`   // 地区，仅地方特产使用
	Name     string `json:"name"`     // 名称
	CDType   string `json:"cdType"`   // 刷新 CD
	Remark   string `json:"remark"`   // 备注
}

const (
	CDCategoryLocalSpecialty = "地方特产"
	CDCategoryFood           = "食材"
	CDCategoryMaterial       = "素材"
	CDCategoryOre            = "矿石"
	CDCategoryShop           = "商店购买"
	CDCategoryCreature       = "生物"
	CDCategoryOther          = "其他"
)

// CDDateList 来源于 CD汇总.xlsx，作为内置 CD 数据使用。
var CDDateList = []CDDateItem{
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "小灯草", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "嘟嘟莲", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "落落莓", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "塞西莉亚花", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "慕风蘑菇", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "蒲公英籽", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "钩钩果", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "蒙德", Name: "风车菊", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "甜甜花", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "胡萝卜", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "蘑菇", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "松茸", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "松果", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "金鱼草", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "莲蓬", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "薄荷", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "鸟蛋", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "树莓", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "白萝卜", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "苹果", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "日落果", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "竹笋", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "海草", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "堇瓜", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "星蕈", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "墩墩桃", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "须弥蔷薇", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "香辛果", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "枣椰", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "泡泡桔", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "汐藻", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "茉洁草", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "久雨莲", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "沉玉仙茗", CDType: "24小时刷新", Remark: "和调查点共享次数"},
	{Category: CDCategoryFood, Region: "", Name: "颗粒果", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "烛伞蘑菇", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "澄晶实", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "红果果菇", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "苦种", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "夏槲果", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryFood, Region: "", Name: "白灵果", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "霓裳花", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "清心", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "琉璃袋", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "琉璃百合", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "夜泊石", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "绝云椒椒", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "星螺", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "石珀", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "璃月", Name: "清水玉", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "马尾", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "冰雾花花朵", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "烈焰花花蕊", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "电气水晶", CDType: "2次0点刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "蝴蝶翅膀", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "青蛙", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "发光髓", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "蜥蜴尾巴", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "晶核", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "毗波耶", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "烬芯花", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "鳅鳅宝玉", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "奇异的「牙齿」", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "寒涌石", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryMaterial, Region: "", Name: "宿影花", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "海灵芝", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "鬼兜虫", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "绯樱绣球", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "鸣草", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "珊瑚真珠", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "晶化骨髓", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "血斛", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "天云草实", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "稻妻", Name: "幽灯蕈", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryOre, Region: "", Name: "铁块", CDType: "1次0点刷新", Remark: ""},
	{Category: CDCategoryOre, Region: "", Name: "白铁块", CDType: "2次0点刷新", Remark: ""},
	{Category: CDCategoryOre, Region: "", Name: "星银矿石", CDType: "2次0点刷新", Remark: ""},
	{Category: CDCategoryOre, Region: "", Name: "水晶块", CDType: "3次0点刷新", Remark: ""},
	{Category: CDCategoryOre, Region: "", Name: "紫晶块", CDType: "3次0点刷新", Remark: ""},
	{Category: CDCategoryOre, Region: "", Name: "萃凝晶", CDType: "3次0点刷新", Remark: ""},
	{Category: CDCategoryOre, Region: "", Name: "虹滴晶", CDType: "3次0点刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "沙脂蛹", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "月莲", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "帕蒂沙兰", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "树王圣体菇", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "圣金虫", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "万相石", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "悼灵花", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "劫波莲", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "须弥", Name: "赤念果", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "盐", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "胡椒", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "洋葱", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "牛奶", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "番茄", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "卷心菜", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "土豆", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "小麦", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "稻米", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "虾仁", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "豆腐", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "杏仁", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "发酵果实汁", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "咖啡豆", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "秃秃豆", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryShop, Region: "", Name: "黑麦", CDType: "1次4点刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "苍晶螺", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "海露花", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "柔灯铃", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "子探测单元", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "湖光铃兰", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "幽光星星", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "虹彩蔷薇", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "枫丹", Name: "初露之源", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryCreature, Region: "", Name: "精英怪物", CDType: "1次4点刷新", Remark: "400只/日"},
	{Category: CDCategoryCreature, Region: "", Name: "普通怪物", CDType: "12小时刷新", Remark: "2000只/日"},
	{Category: CDCategoryCreature, Region: "", Name: "兽肉", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryCreature, Region: "", Name: "禽肉", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryCreature, Region: "", Name: "「冷鲜肉」", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryCreature, Region: "", Name: "神秘的肉", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryCreature, Region: "", Name: "鱼肉", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryCreature, Region: "", Name: "鳗肉", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryCreature, Region: "", Name: "螃蟹", CDType: "12小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "浪沫羽鳃", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "灼灼彩菊", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "肉龙掌", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "青蜜莓", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "枯叶紫英", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "微光角菌", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "云岩裂叶", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "纳塔", Name: "琉鳞石", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryOther, Region: "", Name: "所有木头", CDType: "5分钟", Remark: "10棵树循环刷新"},
	{Category: CDCategoryOther, Region: "", Name: "鱼塘", CDType: "72小时", Remark: "清空后开始计算"},
	{Category: CDCategoryLocalSpecialty, Region: "挪德卡莱", Name: "月落银", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "挪德卡莱", Name: "霜盏花", CDType: "46小时刷新", Remark: ""},
	{Category: CDCategoryLocalSpecialty, Region: "挪德卡莱", Name: "便携轴承", CDType: "46小时刷新", Remark: ""},
}

func FindCDDateItemByName(name string) (CDDateItem, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CDDateItem{}, false
	}
	for _, item := range CDDateList {
		if item.Name == name {
			return item, true
		}
	}
	return CDDateItem{}, false
}
