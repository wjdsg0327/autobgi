package characterDevelopment

import (
	"fmt"
	"strconv"
	"strings"

	"auto-bgi/bgiStatus"
)

// ScriptSettingsPreview 是前端预览角色养成脚本配置时返回的材料摘要。
type ScriptSettingsPreview struct {
	TalentBookName          string `json:"talentBookName"`
	TalentBookRequireCounts string `json:"talentBookRequireCounts"`
	BossName                string `json:"bossName"`
	BossRequireCounts       string `json:"bossRequireCounts"`
	NeedsRanked             bool   `json:"needsRanked"`
	NeedsTalent             bool   `json:"needsTalent"`
}

// talentBookByCopyAndWeekday 记录天赋副本在不同星期产出的天赋书类型。
// 星期使用 time.Weekday 风格的数字：1 到 6 为周一到周六，0 表示周日。
var talentBookByCopyAndWeekday = map[string]map[int]string{
	"忘却之峡": {
		1: "自由",
		4: "自由",
		2: "抗争",
		5: "抗争",
		3: "诗文",
		6: "诗文",
	},
	"太山府": {
		1: "繁荣",
		4: "繁荣",
		2: "勤劳",
		5: "勤劳",
		3: "黄金",
		6: "黄金",
	},
	"菫色之庭": {
		1: "浮世",
		4: "浮世",
		2: "风雅",
		5: "风雅",
		3: "天光",
		6: "天光",
	},
	"昏识塔": {
		1: "诤言",
		4: "诤言",
		2: "巧思",
		5: "巧思",
		3: "笃行",
		6: "笃行",
	},
	"苍白的遗荣": {
		1: "公平",
		4: "公平",
		2: "正义",
		5: "正义",
		3: "秩序",
		6: "秩序",
	},
	"蕴火的幽墟": {
		1: "角逐",
		4: "角逐",
		2: "焚燔",
		5: "焚燔",
		3: "纷争",
		6: "纷争",
	},
	"无光的深都": {
		1: "月光",
		4: "月光",
		2: "乐园",
		5: "乐园",
		3: "浪迹",
		6: "浪迹",
	},
	"荒坠的圣迹": {
		1: "慈爱",
		4: "慈爱",
		2: "坚忍",
		5: "坚忍",
		3: "荣光",
		6: "荣光",
	},
}

// talentBookCostsByTargetLevel 记录天赋升到目标等级需要的绿、蓝、紫三档天赋书数量。
var talentBookCostsByTargetLevel = map[int][3]int{
	2:  {3, 0, 0},
	3:  {0, 2, 0},
	4:  {0, 4, 0},
	5:  {0, 6, 0},
	6:  {0, 9, 0},
	7:  {0, 0, 4},
	8:  {0, 0, 6},
	9:  {0, 0, 12},
	10: {0, 0, 16},
}

// enrichCharacterData 补齐角色数据中的派生字段，例如天赋书名称和默认战斗策略。
func enrichCharacterData(character CharacterData) CharacterData {
	if character.TalentBook == "" {
		// 旧数据只配置副本和开放日时，可反推出对应天赋书名称。
		if talentBook, ok := resolveTalentBookName(character); ok {
			character.TalentBook = talentBook
		}
	}
	if len(character.AutoFight) == 0 {
		// 在线数据或旧缓存没有战斗策略时，给出稳定的 e/q 默认值。
		character.AutoFight = defaultAutoFight()
	} else {
		// 内置数据已有 AutoFight 时仍然深拷贝，避免被调用方误改共享切片。
		character.AutoFight = cloneAutoFight(character.AutoFight)
	}
	return character
}

// resolveTalentBookName 根据角色配置的天赋副本和开放日解析天赋书名称。
func resolveTalentBookName(character CharacterData) (string, bool) {
	if talentBook := strings.TrimSpace(character.TalentBook); talentBook != "" {
		return talentBook, true
	}

	booksByWeekday, ok := talentBookByCopyAndWeekday[character.TalentCopy]
	if !ok {
		return "", false
	}
	for _, weekday := range character.TalentTime {
		// 周日所有天赋书都开放，不能单独用来判断具体书名。
		if weekday == 0 {
			continue
		}
		if talentBook, ok := booksByWeekday[weekday]; ok {
			return talentBook, true
		}
	}
	return "", false
}

// WeeklyTalentSchedule 描述某一组天赋书对应的周秘境开放日。
type WeeklyTalentSchedule = bgiStatus.OneDragonWeeklyTalentSchedule

// WeeklyDomainCharacterOption 是一条龙编辑器按角色自动填充周秘境所需的角色摘要。
// TalentSchedules 用于表达旅行者这类需要多组天赋书的角色；普通角色只返回一组。
type WeeklyDomainCharacterOption = bgiStatus.OneDragonCharacterOption

func init() {
	// 角色养成包在初始化时注册数据源，使一条龙包无需反向导入本包。
	bgiStatus.RegisterOneDragonCharacterOptionsProvider(func() []bgiStatus.OneDragonCharacterOption {
		return DefaultWeeklyDomainCharacterOptions()
	})
}

// DefaultWeeklyDomainCharacterOptions 返回内置角色的周秘境摘要，并统一补齐派生字段。
// 旅行者会按对应国家的三组天赋书完整返回轮换日程，避免只使用单一最高阶天赋书。
func DefaultWeeklyDomainCharacterOptions() []WeeklyDomainCharacterOption {
	options := make([]WeeklyDomainCharacterOption, 0, len(DefaultCharacterList))
	optionIndexes := make(map[string]int, len(DefaultCharacterList))
	for _, character := range DefaultCharacterList {
		if character.TalentBook == "" {
			// 周秘境接口不需要战斗动作，只补齐天赋书字段，避免复制体积较大的 AutoFight。
			if talentBook, ok := resolveTalentBookName(character); ok {
				character.TalentBook = talentBook
			}
		}
		name := strings.TrimSpace(character.Name)
		if name == "" {
			continue
		}

		option := WeeklyDomainCharacterOption{
			Name:            name,
			TalentCopy:      strings.TrimSpace(character.TalentCopy),
			TalentBook:      strings.TrimSpace(character.TalentBook),
			TalentTime:      cloneIntSlice(character.TalentTime),
			TalentSchedules: weeklyTalentSchedules(character),
		}
		// 与 CharacterList 的构建规则保持一致，重复角色以后出现的数据为准。
		if index, ok := optionIndexes[name]; ok {
			options[index] = option
			continue
		}
		optionIndexes[name] = len(options)
		options = append(options, option)
	}
	return options
}

// weeklyTalentSchedules 返回角色可用的天赋书日程，旅行者按副本的三组材料展开。
func weeklyTalentSchedules(character CharacterData) []WeeklyTalentSchedule {
	booksByWeekday, ok := talentBookByCopyAndWeekday[character.TalentCopy]
	if strings.HasPrefix(strings.TrimSpace(character.Name), "旅行者 (") && ok {
		books := make([]string, 0, len(booksByWeekday))
		seenBooks := make(map[string]struct{}, len(booksByWeekday))
		for _, weekday := range []int{1, 2, 3, 4, 5, 6} {
			book := strings.TrimSpace(booksByWeekday[weekday])
			if book == "" {
				continue
			}
			if _, seen := seenBooks[book]; seen {
				continue
			}
			seenBooks[book] = struct{}{}
			books = append(books, book)
		}
		schedules := make([]WeeklyTalentSchedule, 0, len(books))
		for _, book := range books {
			days := make([]int, 0, 3)
			for _, weekday := range []int{1, 2, 3, 4, 5, 6} {
				if booksByWeekday[weekday] == book {
					days = append(days, weekday)
				}
			}
			days = append(days, 0)
			schedules = append(schedules, WeeklyTalentSchedule{TalentBook: book, TalentTime: days})
		}
		return schedules
	}

	book := strings.TrimSpace(character.TalentBook)
	if book == "" {
		return nil
	}
	return []WeeklyTalentSchedule{{TalentBook: book, TalentTime: cloneIntSlice(character.TalentTime)}}
}

// cloneIntSlice 复制开放日切片，避免导出选项与内置角色数据共享底层数组。
func cloneIntSlice(source []int) []int {
	if len(source) == 0 {
		return nil
	}
	return append([]int(nil), source...)
}

// talentBookRequireCounts 根据当前三天赋等级计算升到 10 级所需的天赋书数量。
func talentBookRequireCounts(talents [3]int) string {
	green, blue, purple := 0, 0, 0
	for _, level := range talents {
		// 防御性夹紧等级，避免前端或缓存中的异常值污染计算。
		if level < 1 {
			level = 1
		}
		if level > 10 {
			level = 10
		}
		for targetLevel := level + 1; targetLevel <= 10; targetLevel++ {
			cost := talentBookCostsByTargetLevel[targetLevel]
			green += cost[0]
			blue += cost[1]
			purple += cost[2]
		}
	}
	return fmt.Sprintf("%d-%d-%d", green, blue, purple)
}

// bossMaterialRequireCount 根据当前角色等级计算升到 90 级还需要的首领材料数量。
func bossMaterialRequireCount(level int) int {
	switch {
	case level > 80:
		return 0
	case level > 70:
		return 20
	case level > 60:
		return 32
	case level > 50:
		return 40
	case level > 40:
		return 44
	default:
		return 46
	}
}

// BuildScriptSettingsPreview 构建角色养成脚本设置预览，用于前端展示是否需要刷天赋或首领。
func BuildScriptSettingsPreview(name string, level int, talents [3]int) (ScriptSettingsPreview, error) {
	data, err := FindCharacterData(name)
	if err != nil {
		return ScriptSettingsPreview{}, err
	}

	preview := ScriptSettingsPreview{
		TalentBookName:          data.TalentBook,
		TalentBookRequireCounts: talentBookRequireCounts(talents),
		BossName:                normalizeCharacterDevelopmentBossName(data.Name, data.RankedCopy),
		BossRequireCounts:       strconv.Itoa(bossMaterialRequireCount(level)),
	}
	preview.NeedsTalent = preview.TalentBookName != "" && preview.TalentBookRequireCounts != "0-0-0"
	preview.NeedsRanked = preview.BossName != "" && preview.BossName != "无" && preview.BossRequireCounts != "0"

	// 不需要刷取时统一返回 0 值文本，便于前端直接展示。
	if !preview.NeedsTalent {
		preview.TalentBookRequireCounts = "0-0-0"
	}
	if !preview.NeedsRanked {
		preview.BossRequireCounts = "0"
	}
	return preview, nil
}

// BuildTargetScriptSettingsPreview 将同一培养目标转换为脚本所需的目标库存量，库存扣减留给脚本执行。
func BuildTargetScriptSettingsPreview(name string, currentAscension, targetAscension int, talents, targetTalents [3]int) (ScriptSettingsPreview, error) {
	data, err := FindCharacterData(name)
	if err != nil {
		return ScriptSettingsPreview{}, err
	}
	counts := [3]int{}
	for index, current := range talents {
		for next := max(1, current) + 1; next <= min(10, targetTalents[index]); next++ {
			cost := talentBookCostsByTargetLevel[next]
			for quality := range counts {
				counts[quality] += cost[quality]
			}
		}
	}
	// 首领材料按真正跨越的突破阶段累计，80/80 与 80/90 得到不同需求。
	bossCosts := []int{0, 0, 2, 4, 8, 12, 20}
	bossCount := 0
	for stage := max(0, currentAscension) + 1; stage <= min(6, targetAscension); stage++ {
		bossCount += bossCosts[stage]
	}
	preview := ScriptSettingsPreview{
		TalentBookName: data.TalentBook, TalentBookRequireCounts: fmt.Sprintf("%d-%d-%d", counts[0], counts[1], counts[2]),
		BossName: normalizeCharacterDevelopmentBossName(data.Name, data.RankedCopy), BossRequireCounts: strconv.Itoa(bossCount),
	}
	preview.NeedsTalent = preview.TalentBookName != "" && preview.TalentBookName != "无" && counts != [3]int{}
	preview.NeedsRanked = preview.BossName != "" && preview.BossName != "无" && bossCount > 0
	return preview, nil
}
