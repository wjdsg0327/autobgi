package characterDevelopment

import (
	"auto-bgi/OneLong"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"fmt"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"os"
	"strconv"
	"strings"
)

// CharacterPlan 角色培养计划
type CharacterPlan struct {
	Name          string `json:"name"`           //角色名字
	OneLong       string `json:"one_long"`       //关联一条龙名字
	IsRanked      bool   `json:"is_ranked"`      //是否提升等级
	RankedGroup   string `json:"ranked_group"`   //角色养成一条龙关联一条龙配置组
	IsTalent      bool   `json:"is_talent"`      // 是否提升天赋
	DefaultTalent string `json:"default_talent"` //兼容旧配置，角色养成一条龙不再使用
	Level         int    `json:"level"`          //当前角色等级
	Talents       [3]int `json:"talents"`        //当前天赋等级
}

// taskOneLong 复用一条龙任务执行器，用于配置写入完成后立即启动任务。
var taskOneLong OneLong.OneLong

// 角色养成脚本名称常量用于在 BetterGI 配置组中定位或创建脚本项目。
const (
	// characterDevelopmentScriptName 是新版本角色养成脚本的项目名称。
	characterDevelopmentScriptName = "角色养成一条龙"
	// legacyBossScriptName 是旧版脚本名称，查找配置组时需要兼容迁移。
	legacyBossScriptName = "批量讨伐角色养成材料BOSS"
)

// icewindSuiteBossByCharacter 处理冰风组曲双 Boss 的角色到具体挑战目标映射。
var icewindSuiteBossByCharacter = map[string]string{
	"菲米尼": "冰风组曲-科培琉司的劫罚",
	"娜维娅": "冰风组曲-科培琉司的劫罚",
	"琳妮特": "冰风组曲-歌裴莉娅的葬送",
	"千织":  "冰风组曲-歌裴莉娅的葬送",
}

// Plan 根据角色培养计划写入 BetterGI 配置，并启动对应一条龙任务。
func Plan(plan CharacterPlan) string {
	data, err := FindCharacterData(plan.Name)
	if err != nil {
		autoLog.Sugar.Errorf(err.Error())
		return ""
	}

	//开启一条龙配置组
	OneDragonData, err := os.ReadFile(config.Cfg.BetterGIAddress + "\\User\\OneDragon\\" + plan.OneLong + ".json")
	if err != nil {
		autoLog.Sugar.Error(err.Error())
		return ""
	}
	newOneDragonData := OneDragonData

	// 只有选择了等级或天赋培养时，才需要启用并写入角色养成脚本。
	shouldRunDevelopmentScript := plan.IsRanked || plan.IsTalent
	if shouldRunDevelopmentScript {
		if err := configureCharacterDevelopmentScriptGroup(plan, data, OneDragonData); err != nil {
			autoLog.Sugar.Error(err.Error())
			return ""
		}
	}

	if plan.RankedGroup != "" {
		// 同步一条龙配置中的 TaskEnabledList，使绑定的配置组随计划开关启停。
		newOneDragonData, err = sjson.SetBytes(newOneDragonData, "TaskEnabledList."+plan.RankedGroup, shouldRunDevelopmentScript)
		if err != nil {
			autoLog.Sugar.Error(err.Error())
			return ""
		}
		// 写回文件
		if err := os.WriteFile(config.Cfg.BetterGIAddress+"\\User\\OneDragon\\"+plan.OneLong+".json", newOneDragonData, 0644); err != nil {
			autoLog.Sugar.Error("一条龙写入失败：", err)
		}
	}
	//启动一条龙
	taskOneLong.OneLongTask(plan.OneLong)

	return plan.Name
}

// configureCharacterDevelopmentScriptGroup 为单个角色计划生成脚本设置并写入配置组文件。
func configureCharacterDevelopmentScriptGroup(plan CharacterPlan, data CharacterData, oneDragonData []byte) error {
	groupFilename := config.Cfg.BetterGIAddress + "\\User\\ScriptGroup\\" + plan.RankedGroup + ".json"
	settings := buildCharacterDevelopmentScriptSettings(plan, data, "", false)
	if plan.IsTalent && settings["talentBookName0"] == "无" {
		return fmt.Errorf("%s 缺少天赋书名称", plan.Name)
	}
	return SaveCharacterDevelopmentScriptSettings(groupFilename, settings, oneDragonData)
}

// SaveCharacterDevelopmentScriptSettings 将角色养成脚本设置写入 BetterGI ScriptGroup 项目。
func SaveCharacterDevelopmentScriptSettings(groupFilename string, settings map[string]interface{}, oneDragonData []byte) error {
	groupData, err := os.ReadFile(groupFilename)
	if err != nil {
		return fmt.Errorf("读取角色养成脚本组失败：%w", err)
	}
	// 先构造完整文件内容，使调用方可以在实际写入前进行差异预览和备份。
	groupData, err = RenderCharacterDevelopmentScriptSettings(groupData, settings, oneDragonData)
	if err != nil {
		return err
	}
	if err := os.WriteFile(groupFilename, groupData, 0644); err != nil {
		return fmt.Errorf("写入角色养成脚本组失败：%w", err)
	}
	return nil
}

// RenderCharacterDevelopmentScriptSettings 只修改内存副本，不写文件或启动游戏任务。
func RenderCharacterDevelopmentScriptSettings(groupData []byte, settings map[string]interface{}, oneDragonData []byte) ([]byte, error) {
	var err error // 内存转换与文件保存分别返回错误，预览阶段不会触碰磁盘。
	if !gjson.ValidBytes(groupData) || !gjson.GetBytes(groupData, "projects").IsArray() {
		return nil, fmt.Errorf("配置组不是有效的 projects JSON")
	}
	// 拷贝设置，避免继承队伍等操作改变预览调用方的对象。
	nextSettings := make(map[string]interface{}, len(settings))
	for key, value := range settings {
		nextSettings[key] = value
	}
	settings = nextSettings

	projectIndex, projectExists := findCharacterDevelopmentScriptProjectIndex(groupData)
	projectPath := fmt.Sprintf("projects.%d", projectIndex)
	project := gjson.GetBytes(groupData, projectPath)
	// 保留脚本新增的设置项，只覆盖调用方明确管理的字段。
	project.Get("jsScriptSettingsObject").ForEach(func(key, value gjson.Result) bool {
		if _, exists := settings[key.String()]; !exists {
			settings[key.String()] = value.Value()
		}
		return true
	})
	if !projectExists {
		// 配置组中不存在角色养成脚本时，追加一个标准 Javascript 项目。
		baseProject := map[string]interface{}{
			"name":                characterDevelopmentScriptName,
			"folderName":          characterDevelopmentScriptName,
			"index":               projectIndex + 1,
			"type":                "Javascript",
			"status":              "Enabled",
			"schedule":            "Daily",
			"runNum":              1,
			"allowJsNotification": true,
		}
		groupData, err = sjson.SetBytes(groupData, "projects.-1", baseProject)
		if err != nil {
			return nil, fmt.Errorf("创建角色养成脚本项目失败：%w", err)
		}
		projectIndex = int(gjson.GetBytes(groupData, "projects.#").Int()) - 1
		projectPath = fmt.Sprintf("projects.%d", projectIndex)
		project = gjson.GetBytes(groupData, projectPath)
	}

	if teamName, exists := settings["teamName"]; !exists || strings.TrimSpace(fmt.Sprint(teamName)) == "" {
		// 调用方没有指定队伍时，尽量继承原配置组或一条龙里的队伍名。
		settings["teamName"] = resolveCharacterDevelopmentTeamName(project, groupData, oneDragonData)
	}
	if _, ok := settings["energyMax"]; !ok {
		// energyMax 不在新设置里时保留旧项目开关，避免覆盖用户偏好。
		settings["energyMax"] = project.Get("jsScriptSettingsObject.energyMax").Bool()
	}
	if _, ok := settings["unfairContractTerms"]; !ok {
		// 新建项目沿用此前培养计划生成器的必要设置，已有显式开关保持原值。
		settings["unfairContractTerms"] = true
	}

	groupData, err = setCharacterDevelopmentProject(groupData, projectPath, project, settings)
	if err != nil {
		return nil, err
	}
	return groupData, nil
}

// findCharacterDevelopmentScriptProjectIndex 查找角色养成脚本项目位置，并兼容旧脚本名称。
func findCharacterDevelopmentScriptProjectIndex(groupData []byte) (int, bool) {
	projects := gjson.GetBytes(groupData, "projects")
	if !projects.IsArray() {
		return 0, false
	}

	legacyIndex := -1
	foundIndex := -1
	projects.ForEach(func(key, value gjson.Result) bool {
		index := int(key.Int())
		name := value.Get("name").String()
		folderName := value.Get("folderName").String()
		if name == characterDevelopmentScriptName || folderName == characterDevelopmentScriptName {
			// 新脚本命中后立即停止遍历。
			foundIndex = index
			return false
		}
		if legacyIndex == -1 && (name == legacyBossScriptName || folderName == legacyBossScriptName) {
			// 旧脚本先记录位置，若没有新脚本则复用该项目完成迁移。
			legacyIndex = index
		}
		return true
	})
	if foundIndex >= 0 {
		return foundIndex, true
	}
	if legacyIndex >= 0 {
		return legacyIndex, true
	}
	return int(gjson.GetBytes(groupData, "projects.#").Int()), false
}

// setCharacterDevelopmentProject 覆盖配置组中的项目元信息和 jsScriptSettingsObject。
func setCharacterDevelopmentProject(groupData []byte, projectPath string, project gjson.Result, settings map[string]interface{}) ([]byte, error) {
	projectIndex := int(project.Get("index").Int())
	if projectIndex == 0 {
		// 旧配置可能没有 index 字段，此时按数组下标推导 BetterGI 展示序号。
		pathParts := strings.Split(projectPath, ".")
		arrayIndex, err := strconv.Atoi(pathParts[len(pathParts)-1])
		if err == nil {
			projectIndex = arrayIndex + 1
		}
	}

	// 统一写入脚本项目标准字段，确保旧项目迁移后形态一致。
	updates := []struct {
		path  string
		value interface{}
	}{
		{projectPath + ".name", characterDevelopmentScriptName},
		{projectPath + ".folderName", characterDevelopmentScriptName},
		{projectPath + ".index", projectIndex},
		{projectPath + ".type", "Javascript"},
		{projectPath + ".status", "Enabled"},
		{projectPath + ".schedule", "Daily"},
		{projectPath + ".runNum", 1},
		{projectPath + ".allowJsNotification", true},
		{projectPath + ".jsScriptSettingsObject", settings},
	}

	var err error
	for _, update := range updates {
		groupData, err = sjson.SetBytes(groupData, update.path, update.value)
		if err != nil {
			return nil, fmt.Errorf("更新角色养成脚本项目失败：%w", err)
		}
	}
	return groupData, nil
}

// resolveCharacterDevelopmentTeamName 按优先级从现有配置中推断挑战队伍名。
func resolveCharacterDevelopmentTeamName(project gjson.Result, groupData []byte, oneDragonData []byte) string {
	for _, candidate := range []string{
		project.Get("jsScriptSettingsObject.teamName").String(),
		project.Get("jsScriptSettingsObject.switchPartyName").String(),
		gjson.GetBytes(groupData, "config.pathingConfig.partyName").String(),
		gjson.GetBytes(oneDragonData, "PartyName").String(),
	} {
		if strings.TrimSpace(candidate) != "" {
			return candidate
		}
	}
	return ""
}

// buildCharacterDevelopmentScriptSettings 根据角色计划构造角色养成一条龙脚本的设置对象。
func buildCharacterDevelopmentScriptSettings(plan CharacterPlan, data CharacterData, teamName string, energyMax bool) map[string]interface{} {
	// 先填入脚本要求的完整默认字段，避免遗漏字段导致 BetterGI 设置解析失败。
	settings := map[string]interface{}{
		"teamName":                     teamName,
		"energyMax":                    energyMax,
		"unfairContractTerms":          true,
		"talentBookName0":              "无",
		"talentBookName1":              "无",
		"talentBookName2":              "无",
		"talentBookRequireCounts0":     "",
		"talentBookRequireCounts1":     "",
		"talentBookRequireCounts2":     "",
		"weaponName0":                  "无",
		"weaponName1":                  "无",
		"weaponName2":                  "无",
		"weaponMaterialRequireCounts0": "",
		"weaponMaterialRequireCounts1": "",
		"weaponMaterialRequireCounts2": "",
		"bossName0":                    "无",
		"bossName1":                    "无",
		"bossName2":                    "无",
		"bossRequireCounts0":           "",
		"bossRequireCounts1":           "",
		"bossRequireCounts2":           "",
	}

	if plan.IsTalent {
		// 天赋培养只占用第一个天赋书槽位；批量聚合逻辑在 CharacterPlanService 中处理。
		talentBook := data.TalentBook
		if talentBook == "" {
			if resolved, ok := resolveTalentBookName(data); ok {
				talentBook = resolved
			}
		}
		if talentBook != "" {
			settings["talentBookName0"] = talentBook
			settings["talentBookRequireCounts0"] = talentBookRequireCounts(plan.Talents)
		}
	}

	if plan.IsRanked {
		// 等级培养只占用第一个首领槽位，并根据当前等级计算剩余需求。
		bossName := normalizeCharacterDevelopmentBossName(data.Name, data.RankedCopy)
		bossRequireCount := bossMaterialRequireCount(plan.Level)
		if bossName != "" && bossName != "无" && bossRequireCount > 0 {
			settings["bossName0"] = bossName
			settings["bossRequireCounts0"] = strconv.Itoa(bossRequireCount)
		}
	}

	return settings
}

// normalizeCharacterDevelopmentBossName 将内置首领名称转换为脚本可识别的具体名称。
func normalizeCharacterDevelopmentBossName(characterName string, rankedCopy string) string {
	rankedCopy = strings.TrimSpace(rankedCopy)
	if rankedCopy == "「冰风组曲」" {
		// 冰风组曲需要按角色材料区分歌裴莉娅或科培琉司。
		if bossName, ok := icewindSuiteBossByCharacter[characterName]; ok {
			return bossName
		}
	}
	return rankedCopy
}
