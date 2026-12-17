package bgiStatus

import (
	"auto-bgi/bgipath"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/domainsettings"
	"auto-bgi/genshin/workflow"
)

const (
	oneDragonTaskDefinitionsKey = "TaskDefinitions"
	oneDragonTaskOrderKey       = "TaskOrder"
	oneDragonTaskEnabledKey     = "TaskEnabledList"
)

var (
	ErrOneDragonUnsupported = errors.New("一条龙配置不是新版公版格式")
	ErrOneDragonInvalid     = errors.New("一条龙配置格式无效")
	ErrOneDragonNotFound    = errors.New("一条龙配置不存在")
	ErrOneDragonConflict    = errors.New("一条龙配置已被其他进程修改")
	ErrBetterGIRunning      = errors.New("BetterGI 正在运行")
)

// checkBetterGIRunning is a variable so file-operation tests can run without
// depending on the host process table.
var CheckBetterGIRunning = func() bool {
	return control.CheckProcessRunning("BetterGI.exe")
}

// 一条龙选项与编排器引用检测使用相同的内置任务名称。
var builtInOneDragonTasks = workflow.BuiltInTasks()

var oneDragonCountries = []string{"蒙德", "璃月", "稻妻", "须弥", "枫丹", "纳塔", "挪德卡莱", "至冬"}

var oneDragonBossesByCountry = map[string][]string{
	"蒙德":   {"急冻树", "无相之雷", "守望者·堕天"},
	"璃月":   {"爆炎树", "纯水精灵", "古岩龙蜥", "无相之岩", "遗迹巨蛇", "隐山猊兽"},
	"稻妻":   {"无相之火", "恒常机关阵列", "雷音权现", "魔偶剑鬼", "无相之水"},
	"须弥":   {"掣电树", "半永恒统辖矩阵", "翠翎恐蕈", "风蚀沙虫", "无相之草", "深罪浸礼者", "兆载永劫龙兽"},
	"枫丹":   {"歌裴莉娅的葬送", "科培琉司的劫罚", "实验性场力发生装置", "魔像督军", "千年珍珠骏麟", "水形幻人", "铁甲熔火帝皇"},
	"纳塔":   {"金焰绒翼龙暴君", "灵觉隐修的迷者", "秘源机兵·构型械", "秘源机兵·统御械", "熔岩辉龙像", "深邃摹结株", "贪食匿叶龙山王"},
	"挪德卡莱": {"蕴光月守宫", "深黯魇语之主", "超重型陆巡舰·机动战垒", "霜夜巡天灵主", "蕴光月幻蝶", "重拳出击鸭"},
	"至冬":   {"不灭衍生造物", "嵌合翼骏狮"},
}

// oneDragonFallbackDomains 在 BetterGI 传送点数据缺失或版本较旧时补全秘境及其奖励选项。
var oneDragonFallbackDomains = []OneDragonDomainOption{
	{Name: "铭记之谷", Country: "蒙德", Category: "圣遗物", Rewards: []string{"翠绿之影", "被怜爱的少女"}},
	{Name: "仲夏庭园", Country: "蒙德", Category: "圣遗物", Rewards: []string{"如雷的盛怒", "平息鸣雷的尊者"}},
	{Name: "芬德尼尔之顶", Country: "蒙德", Category: "圣遗物", Rewards: []string{"冰风迷途的勇士", "沉沦之心"}},
	{Name: "山风的荆冕", Country: "蒙德", Category: "圣遗物", Rewards: []string{"天之美赐", "影中沉凝的幻灭"}},
	{Name: "孤云凌霄之处", Country: "璃月", Category: "圣遗物", Rewards: []string{"悠古的磐岩", "逆飞的流星"}},
	{Name: "华池岩岫", Country: "璃月", Category: "圣遗物", Rewards: []string{"昔日宗室之仪", "染血的骑士道"}},
	{Name: "山脊守望", Country: "璃月", Category: "圣遗物", Rewards: []string{"千岩牢固", "苍白之火"}},
	{Name: "无妄引咎密宫", Country: "璃月", Category: "圣遗物", Rewards: []string{"渡过烈火的贤人", "炽烈的炎之魔女"}},
	{Name: "岩中幽谷", Country: "璃月", Category: "圣遗物", Rewards: []string{"来歆余响", "辰砂往生录"}},
	{Name: "沉眠之庭", Country: "稻妻", Category: "圣遗物", Rewards: []string{"华馆梦醒形骸记", "海染砗磲"}},
	{Name: "椛染之庭", Country: "稻妻", Category: "圣遗物", Rewards: []string{"绝缘之旗印", "追忆之注连"}},
	{Name: "赤金的城墟", Country: "须弥", Category: "圣遗物", Rewards: []string{"乐园遗落之花", "沙上楼阁史话"}},
	{Name: "熔铁的孤塞", Country: "须弥", Category: "圣遗物", Rewards: []string{"水仙之梦", "花海甘露之光"}},
	{Name: "缘觉塔", Country: "须弥", Category: "圣遗物", Rewards: []string{"深林的记忆", "饰金之梦"}},
	{Name: "临瀑之城", Country: "枫丹", Category: "圣遗物", Rewards: []string{"回声之林夜话", "昔时之歌"}},
	{Name: "褪色的剧场", Country: "枫丹", Category: "圣遗物", Rewards: []string{"未竟的遐思", "谐律异想断章"}},
	{Name: "罪祸的终末", Country: "枫丹", Category: "圣遗物", Rewards: []string{"逐影猎人", "黄金剧团"}},
	{Name: "虹灵的净土", Country: "纳塔", Category: "圣遗物", Rewards: []string{"烬城勇者绘卷", "黑曜秘典"}},
	{Name: "荒废砌造坞", Country: "纳塔", Category: "圣遗物", Rewards: []string{"深廊终曲", "长夜之誓"}},
	{Name: "霜凝的机枢", Country: "挪德卡莱", Category: "圣遗物", Rewards: []string{"穹境示现之夜", "纺月的夜歌"}},
	{Name: "月童的库藏", Country: "挪德卡莱", Category: "圣遗物", Rewards: []string{"晨星与月的晓歌", "风起之日"}},
	{Name: "逆悬的冰河", Country: "至冬", Category: "圣遗物", Rewards: []string{"血红之证", "炉火融炼之心"}},
	// 材料秘境沿用 BetterGI 0.67.0 tp.json 的周日奖励顺序，目标材料另从完整掉落表读取。
	{Name: "忘却之峡", Country: "蒙德", Category: "天赋素材", Rewards: []string{"「抗争」的哲学", "「自由」的哲学", "「诗文」的哲学"}},
	{Name: "塞西莉亚苗圃", Country: "蒙德", Category: "武器素材", Rewards: []string{"凛风奔狼的怀乡", "狮牙斗士的理想", "高塔孤王的碎梦"}},
	{Name: "太山府", Country: "璃月", Category: "天赋素材", Rewards: []string{"「勤劳」的哲学", "「繁荣」的哲学", "「黄金」的哲学"}},
	{Name: "震雷连山密宫", Country: "璃月", Category: "武器素材", Rewards: []string{"孤云寒林的神体", "漆黑陨铁的一块", "雾海云间的转还"}},
	{Name: "菫色之庭", Country: "稻妻", Category: "天赋素材", Rewards: []string{"「天光」的哲学", "「浮世」的哲学", "「风雅」的哲学"}},
	{Name: "砂流之庭", Country: "稻妻", Category: "武器素材", Rewards: []string{"今昔剧画之鬼人", "远海夷地的金枝", "鸣神御灵的勇武"}},
	{Name: "昏识塔", Country: "须弥", Category: "天赋素材", Rewards: []string{"「巧思」的哲学", "「笃行」的哲学", "「诤言」的哲学"}},
	{Name: "有顶塔", Country: "须弥", Category: "武器素材", Rewards: []string{"烈日威权的旧日", "绿洲花园的真谛", "谧林涓露的金符"}},
	{Name: "深潮的余响", Country: "枫丹", Category: "武器素材", Rewards: []string{"悠古弦音的回响", "无垢之海的金杯", "纯圣露滴的真粹"}},
	{Name: "苍白的遗荣", Country: "枫丹", Category: "天赋素材", Rewards: []string{"「公平」的哲学", "「正义」的哲学", "「秩序」的哲学"}},
	{Name: "蕴火的幽墟", Country: "纳塔", Category: "天赋素材", Rewards: []string{"「焚燔」的哲学", "「纷争」的哲学", "「角逐」的哲学"}},
	{Name: "深古瞭望所", Country: "纳塔", Category: "武器素材", Rewards: []string{"神合秘烟的启示", "谵妄圣主的神面", "贡祭炽心的荣膺"}},
	{Name: "无光的深都", Country: "挪德卡莱", Category: "天赋素材", Rewards: []string{"「乐园」的哲学", "「月光」的哲学", "「浪迹」的哲学"}},
	{Name: "失落的月庭", Country: "挪德卡莱", Category: "武器素材", Rewards: []string{"奇巧秘器的真愿", "终北遗嗣的煌熠", "长夜燧火的烈辉"}},
	{Name: "荒坠的圣迹", Country: "至冬", Category: "天赋素材", Rewards: []string{"「慈爱」的哲学", "「坚忍」的哲学", "「荣光」的哲学"}},
	{Name: "妄念的创痕", Country: "至冬", Category: "武器素材", Rewards: []string{"苍星军势的征服", "藏窖灵浆的恣意", "凛雪帝皇的辞决"}},
}

// OneDragonTask is the stable web representation of a BGI task. The ID is
// intentionally exposed because the latest BGI format uses it as the key.
type OneDragonTask struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

// OneDragonSettings mirrors the current OneDragonFlowConfig fields that live
// in User/OneDragon/<name>.json. Global User/Config.json fields are excluded.
type OneDragonSettings struct {
	CraftingBenchCountry                 string   `json:"craftingBenchCountry"`
	AdventurersGuildCountry              string   `json:"adventurersGuildCountry"`
	PartyName                            string   `json:"partyName"`
	DomainName                           string   `json:"domainName"`
	WeeklyDomainEnabled                  bool     `json:"weeklyDomainEnabled"`
	AutoBossName                         string   `json:"autoBossName"`
	AutoBossStrategyName                 string   `json:"autoBossStrategyName"`
	AutoBossTeamName                     string   `json:"autoBossTeamName"`
	AutoBossSpecifyRunCount              bool     `json:"autoBossSpecifyRunCount"`
	AutoBossRunCount                     int      `json:"autoBossRunCount"`
	AutoBossUseTransientResin            bool     `json:"autoBossUseTransientResin"`
	AutoBossUseFragileResin              bool     `json:"autoBossUseFragileResin"`
	AutoBossReviveRetryCount             int      `json:"autoBossReviveRetryCount"`
	AutoBossReturnToStatueAfterEachRound bool     `json:"autoBossReturnToStatueAfterEachRound"`
	AutoBossRewardRecognitionEnabled     bool     `json:"autoBossRewardRecognitionEnabled"`
	DailyRewardPartyName                 string   `json:"dailyRewardPartyName"`
	MinResinToKeep                       int      `json:"minResinToKeep"`
	SundayEverySelectedValue             string   `json:"sundayEverySelectedValue"`
	SundayWeeklySelectedValue            string   `json:"sundayWeeklySelectedValue"`
	SereniteaPotTpType                   string   `json:"sereniteaPotTpType"`
	SecretTreasureObjects                []string `json:"secretTreasureObjects"`
	LeyLineOneDragonMode                 bool     `json:"leyLineOneDragonMode"`
	LeyLineRunMonday                     bool     `json:"leyLineRunMonday"`
	LeyLineRunTuesday                    bool     `json:"leyLineRunTuesday"`
	LeyLineRunWednesday                  bool     `json:"leyLineRunWednesday"`
	LeyLineRunThursday                   bool     `json:"leyLineRunThursday"`
	LeyLineRunFriday                     bool     `json:"leyLineRunFriday"`
	LeyLineRunSaturday                   bool     `json:"leyLineRunSaturday"`
	LeyLineRunSunday                     bool     `json:"leyLineRunSunday"`
	LeyLineMondayType                    string   `json:"leyLineMondayType"`
	LeyLineMondayCountry                 string   `json:"leyLineMondayCountry"`
	LeyLineTuesdayType                   string   `json:"leyLineTuesdayType"`
	LeyLineTuesdayCountry                string   `json:"leyLineTuesdayCountry"`
	LeyLineWednesdayType                 string   `json:"leyLineWednesdayType"`
	LeyLineWednesdayCountry              string   `json:"leyLineWednesdayCountry"`
	LeyLineThursdayType                  string   `json:"leyLineThursdayType"`
	LeyLineThursdayCountry               string   `json:"leyLineThursdayCountry"`
	LeyLineFridayType                    string   `json:"leyLineFridayType"`
	LeyLineFridayCountry                 string   `json:"leyLineFridayCountry"`
	LeyLineSaturdayType                  string   `json:"leyLineSaturdayType"`
	LeyLineSaturdayCountry               string   `json:"leyLineSaturdayCountry"`
	LeyLineSundayType                    string   `json:"leyLineSundayType"`
	LeyLineSundayCountry                 string   `json:"leyLineSundayCountry"`
	LeyLineRunCount                      int      `json:"leyLineRunCount"`
	LeyLineResinExhaustionMode           bool     `json:"leyLineResinExhaustionMode"`
	LeyLineOpenModeCountMin              bool     `json:"leyLineOpenModeCountMin"`
	MondayPartyName                      string   `json:"mondayPartyName"`
	MondayDomainName                     string   `json:"mondayDomainName"`
	MondaySelectedValue                  string   `json:"mondaySelectedValue"`
	TuesdayPartyName                     string   `json:"tuesdayPartyName"`
	TuesdayDomainName                    string   `json:"tuesdayDomainName"`
	TuesdaySelectedValue                 string   `json:"tuesdaySelectedValue"`
	WednesdayPartyName                   string   `json:"wednesdayPartyName"`
	WednesdayDomainName                  string   `json:"wednesdayDomainName"`
	WednesdaySelectedValue               string   `json:"wednesdaySelectedValue"`
	ThursdayPartyName                    string   `json:"thursdayPartyName"`
	ThursdayDomainName                   string   `json:"thursdayDomainName"`
	ThursdaySelectedValue                string   `json:"thursdaySelectedValue"`
	FridayPartyName                      string   `json:"fridayPartyName"`
	FridayDomainName                     string   `json:"fridayDomainName"`
	FridaySelectedValue                  string   `json:"fridaySelectedValue"`
	SaturdayPartyName                    string   `json:"saturdayPartyName"`
	SaturdayDomainName                   string   `json:"saturdayDomainName"`
	SaturdaySelectedValue                string   `json:"saturdaySelectedValue"`
	SundayPartyName                      string   `json:"sundayPartyName"`
	SundayDomainName                     string   `json:"sundayDomainName"`
	SundaySelectedValue                  string   `json:"sundaySelectedValue"`
	CompletionAction                     string   `json:"completionAction"`
}

type OneDragonConfig struct {
	Name       string            `json:"name"`
	NextTaskID string            `json:"nextTaskId"`
	Tasks      []OneDragonTask   `json:"tasks"`
	Settings   OneDragonSettings `json:"settings"`
}

type OneDragonConfigRevision struct {
	Config     OneDragonConfig `json:"config"`
	Revision   string          `json:"revision"`
	ModifiedAt string          `json:"modifiedAt"`
}

type OneDragonConfigSummary struct {
	Name       string `json:"name"`
	Supported  bool   `json:"supported"`
	Format     string `json:"format"`
	ModifiedAt string `json:"modifiedAt"`
}

// ListOneDragonConfigCatalog 返回自动化选择器可用的一条龙配置摘要。
// 通过包装现有的磁盘读取逻辑，避免自动化模块重复实现路径和格式校验。
func ListOneDragonConfigCatalog() ([]OneDragonConfigSummary, error) {
	return listOneDragonConfigs()
}

// ListOneDragonGroupCatalog 返回指定一条龙中的任务和配置组状态。
// 任务名称与状态来自同一份已校验配置快照，避免目录与执行时读取不一致。
func ListOneDragonGroupCatalog(name string) ([]OneDragonTask, error) {
	result, _, err := readOneDragonConfig(name)
	if err != nil {
		return nil, err
	}
	return append([]OneDragonTask(nil), result.Config.Tasks...), nil
}

type OneDragonDomainOption struct {
	Name     string   `json:"name"`
	Country  string   `json:"country"`
	Category string   `json:"category,omitempty"`
	Rewards  []string `json:"rewards,omitempty"`
	// TargetDrops 列出当前秘境可设置数量目标的各档材料。
	TargetDrops []string `json:"targetDrops"`
}

type OneDragonBossOption struct {
	Name    string `json:"name"`
	Country string `json:"country"`
}

// OneDragonWeeklyTalentSchedule 描述一组天赋书在每周的开放日期。
type OneDragonWeeklyTalentSchedule struct {
	TalentBook string `json:"talentBook"`
	TalentTime []int  `json:"talentTime"`
}

// OneDragonCharacterOption 是一条龙编辑器按角色填充周秘境所需的角色摘要。
type OneDragonCharacterOption struct {
	Name            string                          `json:"name"`
	TalentCopy      string                          `json:"talentCopy"`
	TalentBook      string                          `json:"talentBook"`
	TalentTime      []int                           `json:"talentTime"`
	TalentSchedules []OneDragonWeeklyTalentSchedule `json:"talentSchedules,omitempty"`
}

var oneDragonCharacterOptionsProvider = func() []OneDragonCharacterOption {
	return []OneDragonCharacterOption{}
}

// RegisterOneDragonCharacterOptionsProvider 注册周秘境角色选项提供器，避免角色养成包与一条龙包循环依赖。
func RegisterOneDragonCharacterOptionsProvider(provider func() []OneDragonCharacterOption) {
	if provider != nil {
		oneDragonCharacterOptionsProvider = provider
	}
}

// readOneDragonCharacterOptions 读取角色选项，并确保接口始终返回 JSON 数组而不是 null。
func readOneDragonCharacterOptions() []OneDragonCharacterOption {
	options := oneDragonCharacterOptionsProvider()
	if options == nil {
		return []OneDragonCharacterOption{}
	}
	return options
}

type OneDragonEditorOptions struct {
	BuiltInTasks         []string                        `json:"builtInTasks"`
	ScriptGroups         []string                        `json:"scriptGroups"`
	ScriptGroupCounts    map[string]workflow.GroupCounts `json:"scriptGroupCounts"` // 编排画布按配置组相对名称匹配数量。
	CombatStrategies     []string                        `json:"combatStrategies"`
	Characters           []OneDragonCharacterOption      `json:"characters"`
	Domains              []OneDragonDomainOption         `json:"domains"`
	Bosses               []OneDragonBossOption           `json:"bosses"`
	Countries            []string                        `json:"countries"`
	CraftingCountries    []string                        `json:"craftingCountries"`
	AdventurersCountries []string                        `json:"adventurersCountries"`
	LeyLineTypes         []string                        `json:"leyLineTypes"`
	SecretObjects        []string                        `json:"secretObjects"`
	SereniteaPotTypes    []string                        `json:"sereniteaPotTypes"`
	CompletionActions    []string                        `json:"completionActions"`
	SundayRewardValues   []string                        `json:"sundayRewardValues"`
}

type oneDragonDisk struct {
	Name                                 string            `json:"Name"`
	NextTaskID                           string            `json:"NextTaskId"`
	TaskEnabledList                      map[string]bool   `json:"TaskEnabledList"`
	TaskOrder                            []string          `json:"TaskOrder"`
	TaskDefinitions                      map[string]string `json:"TaskDefinitions"`
	CraftingBenchCountry                 string            `json:"CraftingBenchCountry"`
	AdventurersGuildCountry              string            `json:"AdventurersGuildCountry"`
	PartyName                            string            `json:"PartyName"`
	DomainName                           string            `json:"DomainName"`
	WeeklyDomainEnabled                  bool              `json:"WeeklyDomainEnabled"`
	AutoBossName                         string            `json:"AutoBossName"`
	AutoBossStrategyName                 string            `json:"AutoBossStrategyName"`
	AutoBossTeamName                     string            `json:"AutoBossTeamName"`
	AutoBossSpecifyRunCount              bool              `json:"AutoBossSpecifyRunCount"`
	AutoBossRunCount                     int               `json:"AutoBossRunCount"`
	AutoBossUseTransientResin            bool              `json:"AutoBossUseTransientResin"`
	AutoBossUseFragileResin              bool              `json:"AutoBossUseFragileResin"`
	AutoBossReviveRetryCount             int               `json:"AutoBossReviveRetryCount"`
	AutoBossReturnToStatueAfterEachRound bool              `json:"AutoBossReturnToStatueAfterEachRound"`
	AutoBossRewardRecognitionEnabled     bool              `json:"AutoBossRewardRecognitionEnabled"`
	DailyRewardPartyName                 string            `json:"DailyRewardPartyName"`
	MinResinToKeep                       int               `json:"MinResinToKeep"`
	SundayEverySelectedValue             string            `json:"SundayEverySelectedValue"`
	SundayWeeklySelectedValue            string            `json:"SundayWeeklySelectedValue"`
	SereniteaPotTpType                   string            `json:"SereniteaPotTpType"`
	SecretTreasureObjects                []string          `json:"SecretTreasureObjects"`
	LeyLineOneDragonMode                 bool              `json:"LeyLineOneDragonMode"`
	LeyLineRunMonday                     bool              `json:"LeyLineRunMonday"`
	LeyLineRunTuesday                    bool              `json:"LeyLineRunTuesday"`
	LeyLineRunWednesday                  bool              `json:"LeyLineRunWednesday"`
	LeyLineRunThursday                   bool              `json:"LeyLineRunThursday"`
	LeyLineRunFriday                     bool              `json:"LeyLineRunFriday"`
	LeyLineRunSaturday                   bool              `json:"LeyLineRunSaturday"`
	LeyLineRunSunday                     bool              `json:"LeyLineRunSunday"`
	LeyLineMondayType                    string            `json:"LeyLineMondayType"`
	LeyLineMondayCountry                 string            `json:"LeyLineMondayCountry"`
	LeyLineTuesdayType                   string            `json:"LeyLineTuesdayType"`
	LeyLineTuesdayCountry                string            `json:"LeyLineTuesdayCountry"`
	LeyLineWednesdayType                 string            `json:"LeyLineWednesdayType"`
	LeyLineWednesdayCountry              string            `json:"LeyLineWednesdayCountry"`
	LeyLineThursdayType                  string            `json:"LeyLineThursdayType"`
	LeyLineThursdayCountry               string            `json:"LeyLineThursdayCountry"`
	LeyLineFridayType                    string            `json:"LeyLineFridayType"`
	LeyLineFridayCountry                 string            `json:"LeyLineFridayCountry"`
	LeyLineSaturdayType                  string            `json:"LeyLineSaturdayType"`
	LeyLineSaturdayCountry               string            `json:"LeyLineSaturdayCountry"`
	LeyLineSundayType                    string            `json:"LeyLineSundayType"`
	LeyLineSundayCountry                 string            `json:"LeyLineSundayCountry"`
	LeyLineRunCount                      int               `json:"LeyLineRunCount"`
	LeyLineResinExhaustionMode           bool              `json:"LeyLineResinExhaustionMode"`
	LeyLineOpenModeCountMin              bool              `json:"LeyLineOpenModeCountMin"`
	MondayPartyName                      string            `json:"MondayPartyName"`
	MondayDomainName                     string            `json:"MondayDomainName"`
	MondaySelectedValue                  string            `json:"MondaySelectedValue"`
	TuesdayPartyName                     string            `json:"TuesdayPartyName"`
	TuesdayDomainName                    string            `json:"TuesdayDomainName"`
	TuesdaySelectedValue                 string            `json:"TuesdaySelectedValue"`
	WednesdayPartyName                   string            `json:"WednesdayPartyName"`
	WednesdayDomainName                  string            `json:"WednesdayDomainName"`
	WednesdaySelectedValue               string            `json:"WednesdaySelectedValue"`
	ThursdayPartyName                    string            `json:"ThursdayPartyName"`
	ThursdayDomainName                   string            `json:"ThursdayDomainName"`
	ThursdaySelectedValue                string            `json:"ThursdaySelectedValue"`
	FridayPartyName                      string            `json:"FridayPartyName"`
	FridayDomainName                     string            `json:"FridayDomainName"`
	FridaySelectedValue                  string            `json:"FridaySelectedValue"`
	SaturdayPartyName                    string            `json:"SaturdayPartyName"`
	SaturdayDomainName                   string            `json:"SaturdayDomainName"`
	SaturdaySelectedValue                string            `json:"SaturdaySelectedValue"`
	SundayPartyName                      string            `json:"SundayPartyName"`
	SundayDomainName                     string            `json:"SundayDomainName"`
	SundaySelectedValue                  string            `json:"SundaySelectedValue"`
	CompletionAction                     string            `json:"CompletionAction"`
}

func oneDragonDirectory(betterGIDirectory string) string {
	return filepath.Join(bgipath.UserDirOrDefault(betterGIDirectory), "OneDragon")
}

func resolveOneDragonPath(name string) (string, error) {
	return resolveOneDragonPathAt(config.Cfg.BetterGIAddress, name)
}

func resolveOneDragonPathAt(betterGIDirectory, name string) (string, error) {
	// 未选择安装目录时不能将相对的 User 目录误当成 BetterGI 配置。
	if strings.TrimSpace(betterGIDirectory) == "" {
		return "", fmt.Errorf("请先在 ABGI 设置中配置 BetterGI 安装目录")
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.HasSuffix(strings.ToLower(name), ".json") || filepath.Base(name) != name || strings.ContainsAny(name, `\\/:*?"<>|`) {
		return "", fmt.Errorf("配置名无效")
	}
	return filepath.Join(oneDragonDirectory(betterGIDirectory), name+".json"), nil
}

func validateTaskID(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && len(value) <= 200 && !strings.ContainsAny(value, "\\/\r\n\t")
}

func validateCurrentDiskConfig(disk oneDragonDisk) error {
	if disk.TaskEnabledList == nil || disk.TaskOrder == nil || disk.TaskDefinitions == nil {
		return ErrOneDragonUnsupported
	}
	seen := make(map[string]struct{}, len(disk.TaskOrder))
	for _, id := range disk.TaskOrder {
		if !validateTaskID(id) {
			return ErrOneDragonInvalid
		}
		if _, ok := seen[id]; ok {
			return ErrOneDragonInvalid
		}
		seen[id] = struct{}{}
		name, ok := disk.TaskDefinitions[id]
		if !ok || strings.TrimSpace(name) == "" {
			return ErrOneDragonInvalid
		}
		if _, ok := disk.TaskEnabledList[id]; !ok {
			return ErrOneDragonInvalid
		}
	}
	if len(seen) != len(disk.TaskEnabledList) || len(seen) != len(disk.TaskDefinitions) {
		return ErrOneDragonInvalid
	}
	if disk.NextTaskID != "" {
		enabled, ok := disk.TaskEnabledList[disk.NextTaskID]
		if !ok {
			return ErrOneDragonResumeTaskMissing
		}
		if !enabled {
			return ErrOneDragonResumeTaskDisabled
		}
	}
	return nil
}

func diskToConfig(disk oneDragonDisk, fallbackName string) OneDragonConfig {
	name := strings.TrimSpace(disk.Name)
	if name == "" {
		name = fallbackName
	}
	tasks := make([]OneDragonTask, 0, len(disk.TaskOrder))
	for _, id := range disk.TaskOrder {
		tasks = append(tasks, OneDragonTask{ID: id, Name: disk.TaskDefinitions[id], Enabled: disk.TaskEnabledList[id]})
	}
	return OneDragonConfig{
		Name:       name,
		NextTaskID: disk.NextTaskID,
		Tasks:      tasks,
		Settings: OneDragonSettings{
			CraftingBenchCountry: disk.CraftingBenchCountry, AdventurersGuildCountry: disk.AdventurersGuildCountry,
			PartyName: disk.PartyName, DomainName: disk.DomainName, WeeklyDomainEnabled: disk.WeeklyDomainEnabled,
			AutoBossName: disk.AutoBossName, AutoBossStrategyName: disk.AutoBossStrategyName, AutoBossTeamName: disk.AutoBossTeamName,
			AutoBossSpecifyRunCount: disk.AutoBossSpecifyRunCount, AutoBossRunCount: disk.AutoBossRunCount,
			AutoBossUseTransientResin: disk.AutoBossUseTransientResin, AutoBossUseFragileResin: disk.AutoBossUseFragileResin,
			AutoBossReviveRetryCount: disk.AutoBossReviveRetryCount, AutoBossReturnToStatueAfterEachRound: disk.AutoBossReturnToStatueAfterEachRound,
			AutoBossRewardRecognitionEnabled: disk.AutoBossRewardRecognitionEnabled, DailyRewardPartyName: disk.DailyRewardPartyName,
			MinResinToKeep: disk.MinResinToKeep, SundayEverySelectedValue: disk.SundayEverySelectedValue,
			SundayWeeklySelectedValue: disk.SundayWeeklySelectedValue, SereniteaPotTpType: disk.SereniteaPotTpType,
			SecretTreasureObjects: append([]string{}, disk.SecretTreasureObjects...), LeyLineOneDragonMode: disk.LeyLineOneDragonMode,
			LeyLineRunMonday: disk.LeyLineRunMonday, LeyLineRunTuesday: disk.LeyLineRunTuesday, LeyLineRunWednesday: disk.LeyLineRunWednesday,
			LeyLineRunThursday: disk.LeyLineRunThursday, LeyLineRunFriday: disk.LeyLineRunFriday, LeyLineRunSaturday: disk.LeyLineRunSaturday, LeyLineRunSunday: disk.LeyLineRunSunday,
			LeyLineMondayType: disk.LeyLineMondayType, LeyLineMondayCountry: disk.LeyLineMondayCountry,
			LeyLineTuesdayType: disk.LeyLineTuesdayType, LeyLineTuesdayCountry: disk.LeyLineTuesdayCountry,
			LeyLineWednesdayType: disk.LeyLineWednesdayType, LeyLineWednesdayCountry: disk.LeyLineWednesdayCountry,
			LeyLineThursdayType: disk.LeyLineThursdayType, LeyLineThursdayCountry: disk.LeyLineThursdayCountry,
			LeyLineFridayType: disk.LeyLineFridayType, LeyLineFridayCountry: disk.LeyLineFridayCountry,
			LeyLineSaturdayType: disk.LeyLineSaturdayType, LeyLineSaturdayCountry: disk.LeyLineSaturdayCountry,
			LeyLineSundayType: disk.LeyLineSundayType, LeyLineSundayCountry: disk.LeyLineSundayCountry,
			LeyLineRunCount: disk.LeyLineRunCount, LeyLineResinExhaustionMode: disk.LeyLineResinExhaustionMode, LeyLineOpenModeCountMin: disk.LeyLineOpenModeCountMin,
			MondayPartyName: disk.MondayPartyName, MondayDomainName: disk.MondayDomainName, MondaySelectedValue: disk.MondaySelectedValue,
			TuesdayPartyName: disk.TuesdayPartyName, TuesdayDomainName: disk.TuesdayDomainName, TuesdaySelectedValue: disk.TuesdaySelectedValue,
			WednesdayPartyName: disk.WednesdayPartyName, WednesdayDomainName: disk.WednesdayDomainName, WednesdaySelectedValue: disk.WednesdaySelectedValue,
			ThursdayPartyName: disk.ThursdayPartyName, ThursdayDomainName: disk.ThursdayDomainName, ThursdaySelectedValue: disk.ThursdaySelectedValue,
			FridayPartyName: disk.FridayPartyName, FridayDomainName: disk.FridayDomainName, FridaySelectedValue: disk.FridaySelectedValue,
			SaturdayPartyName: disk.SaturdayPartyName, SaturdayDomainName: disk.SaturdayDomainName, SaturdaySelectedValue: disk.SaturdaySelectedValue,
			SundayPartyName: disk.SundayPartyName, SundayDomainName: disk.SundayDomainName, SundaySelectedValue: disk.SundaySelectedValue,
			CompletionAction: disk.CompletionAction,
		},
	}
}

func readOneDragonConfig(name string) (OneDragonConfigRevision, []byte, error) {
	return readOneDragonConfigAt(config.Cfg.BetterGIAddress, name)
}

func readOneDragonConfigAt(betterGIDirectory, name string) (OneDragonConfigRevision, []byte, error) {
	path, err := resolveOneDragonPathAt(betterGIDirectory, name)
	if err != nil {
		return OneDragonConfigRevision{}, nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return OneDragonConfigRevision{}, nil, ErrOneDragonNotFound
	}
	if err != nil {
		return OneDragonConfigRevision{}, nil, err
	}
	var disk oneDragonDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		return OneDragonConfigRevision{}, nil, ErrOneDragonInvalid
	}
	if err := validateCurrentDiskConfig(disk); err != nil {
		return OneDragonConfigRevision{}, nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return OneDragonConfigRevision{}, nil, err
	}
	return OneDragonConfigRevision{Config: diskToConfig(disk, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))), Revision: fileRevision(data), ModifiedAt: info.ModTime().UTC().Format(time.RFC3339)}, data, nil
}

func fileRevision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func ensureWritable(force bool) error {
	if !force && CheckBetterGIRunning() {
		return ErrBetterGIRunning
	}
	return nil
}

func validateConfig(configData OneDragonConfig) error {
	if _, err := resolveOneDragonPath(configData.Name); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(configData.Tasks))
	for _, task := range configData.Tasks {
		if !validateTaskID(task.ID) || strings.TrimSpace(task.Name) == "" {
			return fmt.Errorf("任务定义无效")
		}
		if _, exists := seen[task.ID]; exists {
			return fmt.Errorf("任务 ID 重复")
		}
		seen[task.ID] = struct{}{}
	}
	if configData.NextTaskID != "" {
		if _, ok := seen[configData.NextTaskID]; !ok {
			return ErrOneDragonResumeTaskMissing
		}
		for _, task := range configData.Tasks {
			if task.ID == configData.NextTaskID && !task.Enabled {
				return ErrOneDragonResumeTaskDisabled
			}
		}
	}
	if configData.Settings.AutoBossRunCount < 1 || configData.Settings.AutoBossReviveRetryCount < 0 || configData.Settings.LeyLineRunCount < 0 || configData.Settings.MinResinToKeep < 0 {
		return fmt.Errorf("数值配置不能为负数")
	}
	return nil
}

func updateRaw(root map[string]json.RawMessage, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	root[key] = data
	return nil
}

func configToUpdates(configData OneDragonConfig) map[string]any {
	enabled := make(map[string]bool, len(configData.Tasks))
	order := make([]string, 0, len(configData.Tasks))
	definitions := make(map[string]string, len(configData.Tasks))
	for _, task := range configData.Tasks {
		enabled[task.ID] = task.Enabled
		order = append(order, task.ID)
		definitions[task.ID] = task.Name
	}
	s := configData.Settings
	secretObjects := append([]string{}, s.SecretTreasureObjects...)
	return map[string]any{
		"Name": configData.Name, "NextTaskId": configData.NextTaskID, oneDragonTaskEnabledKey: enabled, oneDragonTaskOrderKey: order, oneDragonTaskDefinitionsKey: definitions,
		"CraftingBenchCountry": s.CraftingBenchCountry, "AdventurersGuildCountry": s.AdventurersGuildCountry, "PartyName": s.PartyName, "DomainName": s.DomainName, "WeeklyDomainEnabled": s.WeeklyDomainEnabled,
		"AutoBossName": s.AutoBossName, "AutoBossStrategyName": s.AutoBossStrategyName, "AutoBossTeamName": s.AutoBossTeamName, "AutoBossSpecifyRunCount": s.AutoBossSpecifyRunCount, "AutoBossRunCount": s.AutoBossRunCount,
		"AutoBossUseTransientResin": s.AutoBossUseTransientResin, "AutoBossUseFragileResin": s.AutoBossUseFragileResin, "AutoBossReviveRetryCount": s.AutoBossReviveRetryCount, "AutoBossReturnToStatueAfterEachRound": s.AutoBossReturnToStatueAfterEachRound, "AutoBossRewardRecognitionEnabled": s.AutoBossRewardRecognitionEnabled,
		"DailyRewardPartyName": s.DailyRewardPartyName, "MinResinToKeep": s.MinResinToKeep, "SundayEverySelectedValue": s.SundayEverySelectedValue, "SundayWeeklySelectedValue": s.SundayWeeklySelectedValue, "SereniteaPotTpType": s.SereniteaPotTpType, "SecretTreasureObjects": secretObjects,
		"LeyLineOneDragonMode": s.LeyLineOneDragonMode, "LeyLineRunMonday": s.LeyLineRunMonday, "LeyLineRunTuesday": s.LeyLineRunTuesday, "LeyLineRunWednesday": s.LeyLineRunWednesday, "LeyLineRunThursday": s.LeyLineRunThursday, "LeyLineRunFriday": s.LeyLineRunFriday, "LeyLineRunSaturday": s.LeyLineRunSaturday, "LeyLineRunSunday": s.LeyLineRunSunday,
		"LeyLineMondayType": s.LeyLineMondayType, "LeyLineMondayCountry": s.LeyLineMondayCountry, "LeyLineTuesdayType": s.LeyLineTuesdayType, "LeyLineTuesdayCountry": s.LeyLineTuesdayCountry, "LeyLineWednesdayType": s.LeyLineWednesdayType, "LeyLineWednesdayCountry": s.LeyLineWednesdayCountry, "LeyLineThursdayType": s.LeyLineThursdayType, "LeyLineThursdayCountry": s.LeyLineThursdayCountry, "LeyLineFridayType": s.LeyLineFridayType, "LeyLineFridayCountry": s.LeyLineFridayCountry, "LeyLineSaturdayType": s.LeyLineSaturdayType, "LeyLineSaturdayCountry": s.LeyLineSaturdayCountry, "LeyLineSundayType": s.LeyLineSundayType, "LeyLineSundayCountry": s.LeyLineSundayCountry,
		"LeyLineRunCount": s.LeyLineRunCount, "LeyLineResinExhaustionMode": s.LeyLineResinExhaustionMode, "LeyLineOpenModeCountMin": s.LeyLineOpenModeCountMin,
		"MondayPartyName": s.MondayPartyName, "MondayDomainName": s.MondayDomainName, "MondaySelectedValue": s.MondaySelectedValue, "TuesdayPartyName": s.TuesdayPartyName, "TuesdayDomainName": s.TuesdayDomainName, "TuesdaySelectedValue": s.TuesdaySelectedValue, "WednesdayPartyName": s.WednesdayPartyName, "WednesdayDomainName": s.WednesdayDomainName, "WednesdaySelectedValue": s.WednesdaySelectedValue, "ThursdayPartyName": s.ThursdayPartyName, "ThursdayDomainName": s.ThursdayDomainName, "ThursdaySelectedValue": s.ThursdaySelectedValue, "FridayPartyName": s.FridayPartyName, "FridayDomainName": s.FridayDomainName, "FridaySelectedValue": s.FridaySelectedValue, "SaturdayPartyName": s.SaturdayPartyName, "SaturdayDomainName": s.SaturdayDomainName, "SaturdaySelectedValue": s.SaturdaySelectedValue, "SundayPartyName": s.SundayPartyName, "SundayDomainName": s.SundayDomainName, "SundaySelectedValue": s.SundaySelectedValue, "CompletionAction": s.CompletionAction,
	}
}

func writeOneDragonConfig(configData OneDragonConfig, expectedRevision string) (OneDragonConfigRevision, error) {
	// 版本检查、绑定配置组与落盘一起串行，防止两个编排页或配置组删除交错提交。
	workflow.MutationMu.Lock()
	defer workflow.MutationMu.Unlock()
	path, err := resolveOneDragonPath(configData.Name)
	if err != nil {
		return OneDragonConfigRevision{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return OneDragonConfigRevision{}, err
	}
	if expectedRevision != "" && fileRevision(data) != expectedRevision {
		return OneDragonConfigRevision{}, ErrOneDragonConflict
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return OneDragonConfigRevision{}, ErrOneDragonInvalid
	}
	var disk oneDragonDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		return OneDragonConfigRevision{}, ErrOneDragonInvalid
	}
	if err := validateCurrentDiskConfig(disk); err != nil {
		return OneDragonConfigRevision{}, err
	}
	// 允许保留历史失效引用；新加入的配置组必须在提交时仍然存在。
	knownTasks := make(map[string]bool, len(disk.TaskDefinitions)+len(builtInOneDragonTasks))
	for _, name := range builtInOneDragonTasks {
		knownTasks[name] = true
	}
	for _, name := range disk.TaskDefinitions {
		knownTasks[name] = true
	}
	for _, task := range configData.Tasks {
		if !knownTasks[task.Name] && !workflow.HasGroup(config.Cfg.BetterGIAddress, task.Name) {
			return OneDragonConfigRevision{}, fmt.Errorf("任务引用的配置组 %q 已不存在，请重新选择", task.Name)
		}
	}
	for key, value := range configToUpdates(configData) {
		if err := updateRaw(root, key, value); err != nil {
			return OneDragonConfigRevision{}, err
		}
	}
	output, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return OneDragonConfigRevision{}, err
	}
	// 与原生任务设置同样使用同目录原子替换，避免读取到不完整的一条龙文件。
	// 写入实际目标，避免将用户同步配置用的文件链接替换成普通文件。
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return OneDragonConfigRevision{}, err
	}
	if err := writeTaskSettingsFileAtomic(path, output); err != nil {
		return OneDragonConfigRevision{}, err
	}
	return OneDragonConfigRevision{Config: configData, Revision: fileRevision(output), ModifiedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

func defaultOneDragonConfig(name string) OneDragonConfig {
	settings := OneDragonSettings{
		CraftingBenchCountry: "枫丹", AdventurersGuildCountry: "枫丹", AutoBossStrategyName: "根据队伍自动选择", AutoBossRunCount: 1, AutoBossReviveRetryCount: 3,
		MinResinToKeep: 0, SundayEverySelectedValue: "0", SundayWeeklySelectedValue: "0", SereniteaPotTpType: "地图传送", SecretTreasureObjects: []string{}, LeyLineRunMonday: true, LeyLineRunTuesday: true, LeyLineRunWednesday: true, LeyLineRunThursday: true, LeyLineRunFriday: true, LeyLineRunSaturday: true, LeyLineRunSunday: true,
		MondaySelectedValue: "0", TuesdaySelectedValue: "0", WednesdaySelectedValue: "0", ThursdaySelectedValue: "0", FridaySelectedValue: "0", SaturdaySelectedValue: "0", SundaySelectedValue: "0",
	}
	return OneDragonConfig{Name: name, Settings: settings, Tasks: []OneDragonTask{}}
}

func createOneDragonConfig(configData OneDragonConfig) (OneDragonConfigRevision, error) {
	// 创建与改名、保存、引用扫描共享锁，防止两页同时创建同名文件。
	workflow.MutationMu.Lock()
	defer workflow.MutationMu.Unlock()
	path, err := resolveOneDragonPath(configData.Name)
	if err != nil {
		return OneDragonConfigRevision{}, err
	}
	// 只在已有安装目录内初始化 User/OneDragon，路径拼错时提示用户修正。
	if info, err := os.Stat(config.Cfg.BetterGIAddress); err != nil || !info.IsDir() {
		return OneDragonConfigRevision{}, fmt.Errorf("BetterGI 安装目录不存在，请检查 ABGI 设置")
	}
	if _, err := os.Stat(path); err == nil {
		return OneDragonConfigRevision{}, fmt.Errorf("配置已存在")
	} else if !errors.Is(err, os.ErrNotExist) {
		return OneDragonConfigRevision{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return OneDragonConfigRevision{}, err
	}
	configData = defaultOneDragonConfig(configData.Name)
	root := map[string]json.RawMessage{}
	for key, value := range configToUpdates(configData) {
		if err := updateRaw(root, key, value); err != nil {
			return OneDragonConfigRevision{}, err
		}
	}
	output, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return OneDragonConfigRevision{}, err
	}
	if err := os.WriteFile(path, output, 0644); err != nil {
		return OneDragonConfigRevision{}, err
	}
	return OneDragonConfigRevision{Config: configData, Revision: fileRevision(output), ModifiedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

func listOneDragonConfigs() ([]OneDragonConfigSummary, error) {
	directory := oneDragonDirectory(config.Cfg.BetterGIAddress)
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return []OneDragonConfigSummary{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := make([]OneDragonConfigSummary, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		item := OneDragonConfigSummary{Name: name, Format: "invalid"}
		if info, statErr := entry.Info(); statErr == nil {
			item.ModifiedAt = info.ModTime().UTC().Format(time.RFC3339)
		}
		data, readErr := os.ReadFile(filepath.Join(directory, entry.Name()))
		if readErr == nil {
			var disk oneDragonDisk
			if json.Unmarshal(data, &disk) == nil {
				if err := validateCurrentDiskConfig(disk); err == nil {
					item.Supported = true
					item.Format = "current"
				} else if errors.Is(err, ErrOneDragonUnsupported) {
					item.Format = "legacy"
				}
			}
		}
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func renameOneDragonConfig(name, newName, expectedRevision string) (string, error) {
	// 同步文件名变更与配置组删除时的一条龙引用扫描。
	workflow.MutationMu.Lock()
	defer workflow.MutationMu.Unlock()
	oldPath, err := resolveOneDragonPath(name)
	if err != nil {
		return "", err
	}
	newPath, err := resolveOneDragonPath(newName)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(oldPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrOneDragonNotFound
	}
	if err != nil {
		return "", err
	}
	if expectedRevision != "" && fileRevision(data) != expectedRevision {
		return "", ErrOneDragonConflict
	}
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf("配置已存在")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return "", ErrOneDragonInvalid
	}
	var disk oneDragonDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		return "", ErrOneDragonInvalid
	}
	if err := validateCurrentDiskConfig(disk); err != nil {
		return "", err
	}
	if err := updateRaw(root, "Name", strings.TrimSpace(newName)); err != nil {
		return "", err
	}
	output, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(newPath, output, 0644); err != nil {
		return "", err
	}
	if err := os.Remove(oldPath); err != nil {
		_ = os.Remove(newPath)
		return "", err
	}
	// 将本次写入的摘要直接返回，避免重命名后重新加载覆盖未保存的草稿。
	return fileRevision(output), nil
}

func deleteOneDragonConfig(name, expectedRevision string) error {
	// 防止另一页面在版本校验与删除之间保存一条龙。
	workflow.MutationMu.Lock()
	defer workflow.MutationMu.Unlock()
	path, err := resolveOneDragonPath(name)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ErrOneDragonNotFound
	}
	if err != nil {
		return err
	}
	if expectedRevision != "" && fileRevision(data) != expectedRevision {
		return ErrOneDragonConflict
	}
	var disk oneDragonDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		return ErrOneDragonInvalid
	}
	if err := validateCurrentDiskConfig(disk); err != nil {
		return err
	}
	return os.Remove(path)
}

func readLocalScriptGroups(includeCounts bool) ([]string, map[string]workflow.GroupCounts) {
	// 节点库与配置组列表共用相对路径，嵌套的同名文件和大小写扩展名均可定位。
	result, counts, err := workflow.GroupCatalog(config.Cfg.BetterGIAddress, includeCounts)
	if err != nil || result == nil {
		return []string{}, map[string]workflow.GroupCounts{}
	}
	sort.Strings(result)
	return result, counts
}

func readCombatStrategies() []string {
	root := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "AutoFight")
	result := []string{}
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".txt" && ext != ".json" {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		result = append(result, strings.TrimSuffix(filepath.ToSlash(rel), filepath.Ext(rel)))
		return nil
	})
	sort.Strings(result)
	return result
}

// ReadOneDragonDomainNames 复用传送点与内置兜底秘境列表，供脚本配置同步使用。
func ReadOneDragonDomainNames() []string {
	domains := readDomains()
	names := make([]string, 0, len(domains))
	for _, domain := range domains {
		names = append(names, domain.Name)
	}
	return names
}

func readDomains() []OneDragonDomainOption {
	path := filepath.Join(config.Cfg.BetterGIAddress, "GameTask", "AutoTrackPath", "Assets", "tp.json")
	data, err := os.ReadFile(path)
	var payload struct {
		Data []struct {
			MapName string `json:"MapName"`
			Points  []struct {
				Name    string   `json:"Name"`
				Country string   `json:"Country"`
				Type    string   `json:"Type"`
				Rewards []string `json:"Rewards"`
			} `json:"Points"`
		} `json:"data"`
	}
	if err == nil {
		_ = json.Unmarshal(data, &payload)
	}
	result := []OneDragonDomainOption{}
	seen := map[string]bool{}
	for _, scene := range payload.Data {
		if scene.MapName != "Teyvat" {
			continue
		}
		for _, point := range scene.Points {
			category, supported := oneDragonDomainCategory(point.Type)
			if point.Name == "" || seen[point.Name] || !supported {
				continue
			}
			seen[point.Name] = true
			result = append(result, OneDragonDomainOption{Name: point.Name, Country: point.Country, Category: category, Rewards: point.Rewards})
		}
	}
	for _, fallback := range oneDragonFallbackDomains {
		if seen[fallback.Name] {
			continue
		}
		// 复制奖励切片，避免接口调用方修改内置兜底数据。
		fallback.Rewards = append([]string(nil), fallback.Rewards...)
		result = append(result, fallback)
		seen[fallback.Name] = true
	}
	// 传送点只含周日可选的奖励系列，材料目标需提供各系列的全部星级。
	for i := range result {
		result[i].TargetDrops = domainsettings.TargetDrops(result[i].Name)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Country == result[j].Country {
			return result[i].Name < result[j].Name
		}
		return result[i].Country < result[j].Country
	})
	return result
}

// oneDragonDomainCategory 将 BetterGI 传送点类型转换为编辑器使用的秘境类别。
func oneDragonDomainCategory(domainType string) (string, bool) {
	switch domainType {
	case "BlessDomain":
		return "圣遗物", true
	case "ForgeryDomain":
		return "武器素材", true
	case "MasteryDomain":
		return "天赋素材", true
	default:
		return "", false
	}
}

func readBosses() []OneDragonBossOption {
	result := []OneDragonBossOption{}
	seen := map[string]bool{}
	for country, names := range oneDragonBossesByCountry {
		for _, name := range names {
			result = append(result, OneDragonBossOption{Name: name, Country: country})
			seen[name] = true
		}
	}
	root := filepath.Join(config.Cfg.BetterGIAddress, "GameTask", "AutoBoss", "Assets", "Pathing")
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			return nil
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		for _, suffix := range []string{"战斗后快速前往", "强制传送", "键鼠前往", "前往"} {
			name = strings.TrimSuffix(name, suffix)
		}
		if name != "" && !seen[name] {
			result = append(result, OneDragonBossOption{Name: name, Country: "其他"})
			seen[name] = true
		}
		return nil
	})
	sort.Slice(result, func(i, j int) bool {
		if result[i].Country == result[j].Country {
			return result[i].Name < result[j].Name
		}
		return result[i].Country < result[j].Country
	})
	return result
}

func oneDragonEditorOptions(includeGroupCounts bool) OneDragonEditorOptions {
	// 按同一批文件生成名称与数量，让每个节点直接使用返回的统计值。
	groups, counts := readLocalScriptGroups(includeGroupCounts)
	return OneDragonEditorOptions{
		BuiltInTasks: append([]string(nil), builtInOneDragonTasks...), ScriptGroups: groups, ScriptGroupCounts: counts, CombatStrategies: append([]string{"根据队伍自动选择"}, readCombatStrategies()...), Characters: readOneDragonCharacterOptions(), Domains: readDomains(), Bosses: readBosses(), Countries: append([]string(nil), oneDragonCountries...),
		CraftingCountries: []string{"枫丹", "稻妻", "璃月", "蒙德"}, AdventurersCountries: []string{"至冬", "挪德卡莱", "枫丹", "稻妻", "璃月", "蒙德"}, LeyLineTypes: []string{"启示之花", "藏金之花"}, SecretObjects: []string{"布匹", "须臾树脂", "大英雄的经验", "流浪者的经验", "精锻用魔矿", "摩拉", "祝圣精华", "祝圣油膏"}, SereniteaPotTypes: []string{"地图传送", "尘歌壶道具"}, CompletionActions: []string{"", "关闭游戏", "关闭软件", "关闭游戏和软件", "关机"}, SundayRewardValues: []string{"0", "1", "2", "3"},
	}
}

// SetOneDragonAllStatus is kept for TaskCron/MCP commands. The visual editor
// only accepts the current public format, while this command still updates
// legacy files so existing automation does not silently stop working.
func SetOneDragonAllStatus(path string, enabled bool) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	resolved, err := resolveOneDragonPath(name)
	if err != nil {
		return
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return
	}
	// 全部修改时传入空切片，兼容旧的定时任务和 MCP 命令。
	_, _ = setOneDragonGroupStatus(root, nil, enabled)
	output, err := json.MarshalIndent(root, "", "  ")
	if err == nil {
		_ = writeTaskSettingsFileAtomic(resolved, output)
	}
}

// SetOneDragonGroupsStatus 只修改一条龙中指定配置组的启用状态。
// groups 为空时修改全部任务，用于兼容旧的“全部开启/关闭”命令。
func SetOneDragonGroupsStatus(path string, groups []string, enabled bool) error {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	resolved, err := resolveOneDragonPath(name)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return err
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	matched, err := setOneDragonGroupStatus(root, groups, enabled)
	if err != nil {
		return err
	}
	if len(groups) > 0 && matched == 0 {
		return fmt.Errorf("未找到指定配置组")
	}
	output, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	if err := writeTaskSettingsFileAtomic(resolved, output); err != nil {
		return err
	}
	return nil
}

// setOneDragonGroupStatus 在已解析的配置根对象上更新状态，并返回匹配数量。
func setOneDragonGroupStatus(root map[string]json.RawMessage, groups []string, enabled bool) (int, error) {
	var taskValues map[string]json.RawMessage
	raw, ok := root[oneDragonTaskEnabledKey]
	if !ok {
		return 0, ErrOneDragonUnsupported
	}
	if err := json.Unmarshal(raw, &taskValues); err != nil {
		return 0, ErrOneDragonInvalid
	}
	selected := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group != "" {
			selected[group] = struct{}{}
		}
	}
	var definitions map[string]string
	if rawDefinitions, exists := root[oneDragonTaskDefinitionsKey]; exists {
		_ = json.Unmarshal(rawDefinitions, &definitions)
	}
	matched := 0
	for key, raw := range taskValues {
		// 新版格式用 TaskDefinitions 将任务 ID 映射到配置组名称；旧版则直接使用名称作为键。
		groupName := key
		if definition, exists := definitions[key]; exists {
			groupName = definition
		}
		if len(selected) > 0 {
			if _, exists := selected[groupName]; !exists {
				continue
			}
		}
		var value any
		if json.Unmarshal(raw, &value) != nil {
			continue
		}
		updatedValue := false
		switch typed := value.(type) {
		case bool:
			updated, _ := json.Marshal(enabled)
			taskValues[key] = updated
			updatedValue = true
		case map[string]any:
			typed["Item1"] = enabled
			updated, marshalErr := json.Marshal(typed)
			if marshalErr == nil {
				taskValues[key] = updated
				updatedValue = true
			}
		}
		if updatedValue {
			matched++
		}
	}
	updatedTasks, err := json.Marshal(taskValues)
	if err != nil {
		return 0, err
	}
	root[oneDragonTaskEnabledKey] = updatedTasks
	return matched, nil
}
