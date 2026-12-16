package CharacterPlanService

import (
	"auto-bgi/bgipath"
	"auto-bgi/characterDevelopment"
	"auto-bgi/config"
	"auto-bgi/models"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"gorm.io/gorm"
)

// scriptEditorField 直接使用已安装脚本的选项与默认值，避免前端维护另一份材料名称。
type scriptEditorField struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
	Default any      `json:"default,omitempty"`
}

// scriptEditorCharacter 将当前状态和目标放在一起，不要求先创建计划或扫描背包。
type scriptEditorCharacter struct {
	Name             string `json:"name"`
	UID              string `json:"uid,omitempty"`    // 记录面板身份，计算与保存都重新读取该账号当前状态。
	Region           string `json:"region,omitempty"` // 多账号不能互相借用等级和天赋。
	CurrentLevel     int    `json:"currentLevel"`
	CurrentAscension int    `json:"currentAscension"`
	CurrentTalents   [3]int `json:"currentTalents"`
	Level            int    `json:"level"`
	Ascension        int    `json:"ascension"`
	Talents          [3]int `json:"talents"`
}

// scriptEditorPanelCharacter 只向页面提供计算所需状态，异常角色不能按一级状态静默计算。
type scriptEditorPanelCharacter struct {
	Name      string `json:"name"`
	Level     int    `json:"level"`
	Talents   [3]int `json:"talents"`
	Ascension *int   `json:"ascension"`
	Error     string `json:"error,omitempty"`
}

// scriptEditorWriteRequest 一次保存当前组，读取时版本兼顾脚本选项、文件与自动填写角色。
type scriptEditorWriteRequest struct {
	Group      string                  `json:"group"`
	Revision   string                  `json:"revision"`
	Settings   map[string]any          `json:"settings"`
	Characters []scriptEditorCharacter `json:"characters"`
	RecordID   uint                    `json:"recordId"`
}

// scriptEditorMaterialField 识别脚本的三类材料字段，数量输入按材料品质拆分展示。
func scriptEditorMaterialField(field string) (string, string, int, bool) {
	for _, kind := range []struct {
		name, count string
		tiers       int
	}{
		{"talentBookName", "talentBookRequireCounts", 3},
		{"bossName", "bossRequireCounts", 1},
		{"weaponName", "weaponMaterialRequireCounts", 4},
	} {
		for _, prefix := range []string{kind.name, kind.count} {
			if count, ok := slotNumberFromFieldName(field, prefix); ok && field == prefix+strconv.Itoa(count-1) {
				suffix := strconv.Itoa(count - 1)
				return kind.name + suffix, kind.count + suffix, kind.tiers, true
			}
		}
	}
	return "", "", 0, false
}

// scriptEditorSchema 拒绝重复字段及不完整槽位，材料容量由安装的脚本决定。
func scriptEditorSchema() ([]scriptEditorField, []byte, error) {
	raw, err := readCharacterDevelopmentScriptSettings()
	if err != nil {
		return nil, nil, err
	}
	var fields []scriptEditorField
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, nil, err
	}
	seen := map[string]scriptEditorField{}
	for _, field := range fields {
		if field.Name == "" || seen[field.Name].Name != "" || strings.ContainsAny(field.Name, ".\\*?#") {
			return nil, nil, fmt.Errorf("脚本设置包含空字段、重复字段或非法字段名，请修复脚本")
		}
		seen[field.Name] = field
	}
	for _, field := range fields {
		if name, count, _, ok := scriptEditorMaterialField(field.Name); ok {
			if seen[name].Type != "select" || len(seen[name].Options) == 0 || seen[count].Type != "input-text" {
				return nil, nil, fmt.Errorf("脚本材料槽位 %s 不完整，请修复脚本", name)
			}
		}
	}
	return fields, raw, nil
}

// scriptEditorProject 优先编辑新版脚本，旧版项目只在没有新版时迁移。
func scriptEditorProject(data []byte) int {
	found, legacy := -1, -1
	gjson.GetBytes(data, "projects").ForEach(func(index, project gjson.Result) bool {
		folder, name := project.Get("folderName").String(), project.Get("name").String()
		if folder == characterDevelopmentScriptFolderName || folder == "" && name == characterDevelopmentScriptFolderName {
			found = int(index.Int())
			return false
		}
		if folder == "批量讨伐角色养成材料BOSS" || folder == "" && name == "批量讨伐角色养成材料BOSS" {
			legacy = int(index.Int())
		}
		return true
	})
	if found >= 0 {
		return found
	}
	return legacy
}

// scriptEditorSettings 补齐可编辑默认值，未知字段留在原文件中，不通过表单覆盖。
func scriptEditorSettings(data []byte, fields []scriptEditorField) map[string]any {
	index := scriptEditorProject(data)
	settings := map[string]any{}
	for _, field := range fields {
		value := gjson.Result{}
		if index >= 0 {
			value = gjson.GetBytes(data, fmt.Sprintf("projects.%d.jsScriptSettingsObject.%s", index, field.Name))
		}
		if value.Exists() {
			settings[field.Name] = value.Value()
		} else if field.Default != nil {
			settings[field.Name] = field.Default
		} else if field.Type == "checkbox" {
			settings[field.Name] = false
		} else if name, _, _, ok := scriptEditorMaterialField(field.Name); ok && name == field.Name {
			settings[field.Name] = "无"
		} else {
			settings[field.Name] = ""
		}
	}
	return settings
}

// readScriptEditorState 自动填写记录单独保存，删除备份不会影响它。
func readScriptEditorState(group string) (models.CharacterScriptEditorState, error) {
	state := models.CharacterScriptEditorState{GroupName: group, DraftJSON: "[]"}
	err := models.DB.Where("group_name = ?", group).First(&state).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.CharacterScriptEditorState{GroupName: group, DraftJSON: "[]"}, nil
	}
	return state, err
}

// scriptEditorRevision 在一次保存前核对文件、角色记录和脚本格式，防止覆盖外部修改。
func scriptEditorRevision(data, schema []byte, state models.CharacterScriptEditorState) string {
	return hashJSON([]any{data, schema, state.DraftJSON, state.MaterialHash})
}

// scriptEditorMaterialHash 仅比较角色材料的有效槽位，格式、队伍和其他脚本变化不会丢失角色。
func scriptEditorMaterialHash(data []byte) string {
	materials := map[string]string{}
	index := scriptEditorProject(data)
	if index >= 0 {
		settings := gjson.GetBytes(data, fmt.Sprintf("projects.%d.jsScriptSettingsObject", index))
		settings.ForEach(func(field, _ gjson.Result) bool {
			name, count, _, ok := scriptEditorMaterialField(field.String())
			if !ok || !strings.HasPrefix(name, "talentBook") && !strings.HasPrefix(name, "boss") {
				return true
			}
			value := strings.TrimSpace(settings.Get(name).String())
			if value != "" && value != "无" {
				if value == "净言" {
					value = "诤言"
				}
				materials[name], materials[count] = value, strings.TrimSpace(settings.Get(count).String())
			}
			return true
		})
	}
	return hashJSON(materials)
}

// ScriptEditor 返回现有配置组和脚本表单，手工填写完全不依赖角色面板及背包。
func ScriptEditor(c *gin.Context) {
	workbenchMutex.Lock()
	defer workbenchMutex.Unlock()
	if err := recoverPendingBatches(); err != nil {
		planHTTPError(c, err)
		return
	}
	fields, schema, err := scriptEditorSchema()
	if err != nil {
		planHTTPError(c, err)
		return
	}
	groupRoot, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "ScriptGroup")
	if err != nil {
		planHTTPError(c, fmt.Errorf("读取配置组路径失败：%w", err))
		return
	}
	entries, err := os.ReadDir(groupRoot)
	if err != nil {
		planHTTPError(c, fmt.Errorf("读取配置组失败：%w", err))
		return
	}
	groups := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			groups = append(groups, strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
		}
	}
	sort.Strings(groups)
	group := c.Query("group")
	// 首次进入沿用最近旧计划的配置组；旧计划只读保留，不再参与自动跨组同步。
	if group == "" {
		var old models.CharacterPlan
		_ = models.DB.Order("updated_at desc").First(&old).Error
		for _, candidate := range groups {
			if candidate == old.RankedGroup {
				group = candidate
				break
			}
		}
		if group == "" && len(groups) > 0 {
			group = groups[0]
		}
	}
	if group == "" {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{"groups": groups, "fields": fields, "group": "", "settings": gin.H{}, "characters": []any{}, "legacy": []any{}}})
		return
	}
	group, err = canonicalGroupName(group)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	path, err := checkedGroupPath(group)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || !gjson.ValidBytes(data) || !gjson.GetBytes(data, "projects").IsArray() {
		planHTTPError(c, fmt.Errorf("配置组不是有效的脚本项目 JSON，请检查文件"))
		return
	}
	state, err := readScriptEditorState(group)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	characters := []scriptEditorCharacter{}
	notice := ""
	if state.MaterialHash == scriptEditorMaterialHash(data) {
		if err := json.Unmarshal([]byte(state.DraftJSON), &characters); err != nil {
			notice = "已读取实际脚本设置，自动填写角色记录异常，可重新选择角色。"
			characters = []scriptEditorCharacter{}
		}
	} else if state.MaterialHash != "" {
		notice = "配置已在其他地方修改，当前显示实际设置；需要自动填写时请重新选择角色。"
	}
	legacy, err := scriptEditorLegacy(group)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{
		"groups": groups, "fields": fields, "group": group, "settings": scriptEditorSettings(data, fields),
		"revision": scriptEditorRevision(data, schema, state), "characters": characters, "legacy": legacy, "notice": notice,
		"hasScript": scriptEditorProject(data) >= 0,
	}})
}

// scriptEditorPanelCharacters 解析可计算的角色面板，资料不完整时明确报错，不按一级角色计算。
func scriptEditorPanelCharacters(cache models.MysCharacterPanelCache) ([]scriptEditorPanelCharacter, error) {
	var raw rawCharacterPanel
	if err := json.Unmarshal([]byte(cache.RawData), &raw); err != nil {
		return nil, fmt.Errorf("角色面板缓存异常，请先在米游社工具更新面板")
	}
	current := []scriptEditorPanelCharacter{}
	for _, item := range raw.Data.List {
		talents := [3]int{1, 1, 1}
		problem := ""
		if item.Base.Level < 1 || item.Base.Level > 90 || len(item.Skills) < 3 {
			problem = "等级或天赋数据不完整，请先更新角色面板"
		}
		for index := 0; index < 3 && index < len(item.Skills); index++ {
			if item.Skills[index].Level < 1 {
				problem = "天赋数据不完整，请先更新角色面板"
			}
			talents[index] = min(10, max(1, item.Skills[index].Level))
		}
		current = append(current, scriptEditorPanelCharacter{Name: item.Base.Name, Level: item.Base.Level,
			Talents: talents, Ascension: item.Base.Ascension, Error: problem})
	}
	return current, nil
}

// scriptEditorResolveCharacters 使用绑定账号的最新缓存替换当前值，用户只需设定培养目标。
func scriptEditorResolveCharacters(items []scriptEditorCharacter) ([]scriptEditorCharacter, error) {
	result := append([]scriptEditorCharacter{}, items...)
	if len(result) > 30 {
		return nil, fmt.Errorf("一次最多选择 30 名角色，请拆分配置组")
	}
	panels := map[string]map[string]scriptEditorPanelCharacter{}
	for index := range result {
		item := &result[index]
		if item.UID == "" && item.Region == "" {
			continue // 明确手动填写的旧草稿仍可使用，面板角色不回退为手动默认值。
		}
		key := item.UID + "/" + item.Region
		if panels[key] == nil {
			cache, err := boundCharacterCache(item.UID, item.Region)
			if err != nil {
				return nil, err
			}
			current, err := scriptEditorPanelCharacters(cache)
			if err != nil {
				return nil, err
			}
			panels[key] = map[string]scriptEditorPanelCharacter{}
			for _, character := range current {
				panels[key][character.Name] = character
			}
		}
		current, exists := panels[key][item.Name]
		if !exists {
			return nil, fmt.Errorf("账号 %s 的面板中没有 %s，请先更新面板或重新选择角色", item.UID, item.Name)
		}
		if current.Error != "" {
			return nil, fmt.Errorf("%s：%s", item.Name, current.Error)
		}
		item.CurrentLevel, item.CurrentTalents = current.Level, current.Talents
		minimum, maximum := ascensionBounds(item.CurrentLevel)
		item.CurrentAscension = max(minimum, min(maximum, item.CurrentAscension))
		if ascension := current.Ascension; ascension != nil {
			item.CurrentAscension = *ascension
		} else {
			// 临界等级缺突破字段时，已学会的天赋至少能证明对应突破完成。
			caps := []int{1, 1, 2, 4, 6, 8, 10}
			for item.CurrentAscension < maximum && max(item.CurrentTalents[0], item.CurrentTalents[1], item.CurrentTalents[2]) > caps[item.CurrentAscension] {
				item.CurrentAscension++
			}
		}
	}
	return result, nil
}

// ScriptEditorCharacters 使用账户中心默认角色；手动模式保留显式选择。
func ScriptEditorCharacters(c *gin.Context) {
	if (c.Query("uid") == "") != (c.Query("region") == "") {
		planHTTPError(c, fmt.Errorf("面板 UID 与区服需要一起选择"))
		return
	}
	panels := []panelIdentity{}
	var caches []models.MysCharacterPanelCache
	if err := models.DB.Select("uid", "region", "role_json", "raw_data", "updated_at").Order("updated_at desc").Find(&caches).Error; err != nil {
		planHTTPError(c, err)
		return
	}
	catalog := map[string]bool{}
	for _, character := range characterDevelopment.DefaultCharacterList {
		catalog[character.Name] = true
	}
	uid, region := c.Query("uid"), c.Query("region")
	if uid == "" && region == "" && c.Query("manual") != "true" {
		if role, ok := config.CurrentGameRole(); ok {
			for _, cache := range caches {
				if cache.UID == role.GameId && cache.Region == role.Region {
					uid, region = cache.UID, cache.Region
					break
				}
			}
		}
	}
	current := []scriptEditorPanelCharacter{}
	var selectedPanel *panelIdentity
	for _, cache := range caches {
		var role struct {
			Nickname string `json:"nickname"`
		}
		_ = json.Unmarshal([]byte(cache.RoleJSON), &role)
		panel := panelIdentity{UID: cache.UID, Region: cache.Region, Nickname: role.Nickname, UpdatedAt: cache.UpdatedAt}
		panels = append(panels, panel)
		if cache.UID == uid && cache.Region == region {
			var err error
			current, err = scriptEditorPanelCharacters(cache)
			if err != nil {
				planHTTPError(c, err)
				return
			}
			selectedPanel = &panel
			for _, item := range current {
				catalog[item.Name] = true
			}
		}
	}
	if uid != "" && selectedPanel == nil {
		planHTTPError(c, fmt.Errorf("所选账号暂无角色面板，请先在米游社工具更新该账号"))
		return
	}
	names := []string{}
	for name := range catalog {
		names = append(names, name)
	}
	sort.Strings(names)
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{"names": names, "panels": panels,
		"characters": current, "uid": uid, "region": region, "panel": selectedPanel}})
}

// scriptEditorLegacy 按组提供旧目标供用户主动导入，保留原记录及其账号信息。
func scriptEditorLegacy(group string) ([]gin.H, error) {
	var plans []models.CharacterPlan
	if err := models.DB.Where("ranked_group = ?", group).Order("id asc").Find(&plans).Error; err != nil {
		return nil, err
	}
	result := []gin.H{}
	for _, plan := range plans {
		targets, err := targetsForPlan(plan)
		if err != nil {
			result = append(result, gin.H{"id": plan.ID, "name": plan.Name, "error": err.Error()})
			continue
		}
		panel, panelErr := boundCharacterCache(plan.UID, plan.Region)
		parsed, parseErr := panelFromBoundCache(panel)
		missingCurrent := panelErr != nil || parseErr != nil
		items := []scriptEditorCharacter{}
		for _, target := range targets {
			current := scriptEditorCharacter{Name: target.Name, CurrentLevel: 1, CurrentTalents: [3]int{1, 1, 1},
				Level: target.Level, Ascension: target.Ascension, Talents: target.Talents}
			if !missingCurrent && parsed != nil {
				if avatar, err := findAvatarByName(parsed, target.Name); err == nil {
					current.CurrentLevel, current.CurrentTalents = avatar.Level, buildCharacterTalents(avatar.Skills)
					for index := range current.CurrentTalents {
						current.CurrentTalents[index] = min(10, max(1, current.CurrentTalents[index]))
					}
					var currentErr error
					current.CurrentAscension, currentErr = currentAscensionForTarget(avatar, target)
					if currentErr != nil {
						current.CurrentAscension, _ = ascensionBounds(current.CurrentLevel)
						missingCurrent = true
					}
				} else {
					missingCurrent = true
				}
			}
			if !plan.IsRanked {
				current.Level, current.Ascension = current.CurrentLevel, current.CurrentAscension
			}
			if !plan.IsTalent {
				current.Talents = current.CurrentTalents
			}
			items = append(items, current)
		}
		result = append(result, gin.H{"id": plan.ID, "name": plan.Name, "uid": plan.UID, "paused": plan.Paused, "characters": items,
			"notice": func() string {
				if missingCurrent {
					return "缺少面板，请确认当前等级和天赋"
				}
				return ""
			}()})
	}
	return result, nil
}

// validateScriptEditorCharacter 校验当前与目标的合法范围，临界突破使用页面选择值。
func validateScriptEditorCharacter(item scriptEditorCharacter) error {
	if item.Name == "" || len(item.Name) > 150 {
		return fmt.Errorf("请选择有效角色")
	}
	for _, state := range []cultivationTarget{
		{Name: item.Name, Level: item.CurrentLevel, Ascension: item.CurrentAscension, Talents: item.CurrentTalents},
		{Name: item.Name, Level: item.Level, Ascension: item.Ascension, Talents: item.Talents},
	} {
		if err := validateCultivationTarget(state); err != nil {
			return err
		}
	}
	return nil
}

// calculateScriptEditor 自动填写只计算天赋书和首领目标，合并同材料但不引入跨组库存分配。
func calculateScriptEditor(characters []scriptEditorCharacter, schema []byte) (map[string]any, error) {
	if len(characters) > 30 {
		return nil, fmt.Errorf("一次最多选择 30 名角色，请拆分配置组")
	}
	requirements := []characterScriptRequirement{}
	seen := map[string]bool{}
	for _, item := range characters {
		if seen[item.Name] {
			return nil, fmt.Errorf("角色 %s 重复，请保留一条", item.Name)
		}
		seen[item.Name] = true
		if err := validateScriptEditorCharacter(item); err != nil {
			return nil, err
		}
		preview, err := characterDevelopment.BuildTargetScriptSettingsPreview(item.Name, item.CurrentAscension, max(item.CurrentAscension, item.Ascension), item.CurrentTalents, item.Talents)
		if err != nil {
			return nil, err
		}
		requirement := characterScriptRequirement{}
		if preview.NeedsTalent {
			requirement.TalentBookName, requirement.TalentBookRequireCounts = preview.TalentBookName, preview.TalentBookRequireCounts
		} else if preview.TalentBookName == "" && item.Talents != item.CurrentTalents {
			return nil, fmt.Errorf("%s 缺少天赋书资料，请直接手动选择材料", item.Name)
		}
		if preview.NeedsRanked {
			requirement.BossName, requirement.BossRequireCounts = preview.BossName, preview.BossRequireCounts
		}
		requirements = append(requirements, requirement)
	}
	settings, err := buildAggregatedScriptSettingsWithSlots(requirements, parseScriptMaterialSlotConfig(schema))
	if err != nil {
		return nil, err
	}
	// 不同脚本版本可能缺少某类槽位，计算阶段就检查实际字段和首领选项。
	var fields []scriptEditorField
	if err := json.Unmarshal(schema, &fields); err != nil {
		return nil, err
	}
	known := map[string]scriptEditorField{}
	for _, field := range fields {
		known[field.Name] = field
	}
	for field := range settings {
		if !strings.HasPrefix(field, "talentBook") && !strings.HasPrefix(field, "boss") {
			delete(settings, field)
			continue
		}
		info, exists := known[field]
		if !exists {
			if settings[field] != "无" && settings[field] != "" {
				return nil, fmt.Errorf("当前脚本没有可用的 %s 槽位，请更新脚本或减少材料类型", field)
			}
			delete(settings, field)
			continue
		}
		if info.Type == "select" {
			matched := false
			for _, option := range info.Options {
				matched = matched || option == settings[field]
			}
			if !matched {
				return nil, fmt.Errorf("当前脚本不支持「%v」，请更新脚本或手动选择材料", settings[field])
			}
		}
	}
	return settings, nil
}

// CalculateScriptEditor 为弹窗和角色移除共用同一计算入口，计算成功前不写文件。
func CalculateScriptEditor(c *gin.Context) {
	var req scriptEditorWriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		planHTTPError(c, fmt.Errorf("角色目标格式错误"))
		return
	}
	_, schema, err := scriptEditorSchema()
	if err != nil {
		planHTTPError(c, err)
		return
	}
	characters, err := scriptEditorResolveCharacters(req.Characters)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	settings, err := calculateScriptEditor(characters, schema)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": settings, "characters": characters})
}

// validateScriptEditorSettings 严格检查选项、数量和开关，避免成功保存脚本无法识别的值。
func validateScriptEditorSettings(input map[string]any, previous map[string]any, fields []scriptEditorField) (map[string]any, error) {
	settings, schema := map[string]any{}, map[string]scriptEditorField{}
	for _, field := range fields {
		schema[field.Name] = field
		settings[field.Name] = previous[field.Name]
	}
	for key, value := range input {
		field, exists := schema[key]
		if !exists {
			return nil, fmt.Errorf("脚本不支持字段 %s，请重新读取", key)
		}
		if field.Type == "checkbox" {
			if _, ok := value.(bool); !ok {
				return nil, fmt.Errorf("%s 必须是开关值", field.Label)
			}
		} else {
			text, ok := value.(string)
			if !ok || len(text) > 2000 {
				return nil, fmt.Errorf("%s 填写格式不正确", field.Label)
			}
			value = strings.TrimSpace(text)
		}
		settings[key] = value
	}
	for _, field := range fields {
		if field.Type != "select" {
			continue
		}
		name, _, _, material := scriptEditorMaterialField(field.Name)
		value := fmt.Sprint(settings[field.Name])
		if strings.HasPrefix(field.Name, "talentBookName") {
			var err error
			value, err = resolveScriptTalentBookOption(field.Name, value, map[string][]string{field.Name: field.Options})
			if err != nil {
				return nil, err
			}
			settings[field.Name] = value
		}
		found := false
		for _, option := range field.Options {
			found = found || value == option
		}
		if !found && (material && name == field.Name || value != "") {
			return nil, fmt.Errorf("%s 不支持「%s」，请重新选择", field.Label, value)
		}
	}
	for _, field := range fields {
		name, count, tiers, ok := scriptEditorMaterialField(field.Name)
		if !ok || name != field.Name {
			continue
		}
		if settings[name] == "无" || settings[name] == "" {
			settings[name], settings[count] = "无", ""
			continue
		}
		parts := strings.Split(fmt.Sprint(settings[count]), "-")
		if len(parts) != tiers {
			return nil, fmt.Errorf("%s 的材料数量需填写 %d 项", field.Label, tiers)
		}
		total := 0
		for index, part := range parts {
			part = strings.TrimSpace(part)
			number, err := strconv.Atoi(part)
			if err != nil || number < 0 || number > 10000000 {
				return nil, fmt.Errorf("%s 数量须为 0～10000000 的整数", field.Label)
			}
			total += number
			parts[index] = strconv.Itoa(number)
		}
		if total == 0 {
			return nil, fmt.Errorf("%s 请至少填写一个大于 0 的数量，或将类型设为“无”", field.Label)
		}
		settings[count] = strings.Join(parts, "-")
	}
	return settings, nil
}

// renderScriptEditor 仅写当前培养脚本字段，保留配置组设置、调度、其他脚本和未知参数。
func renderScriptEditor(data []byte, settings map[string]any) ([]byte, error) {
	result := append([]byte(nil), data...)
	index := scriptEditorProject(data)
	var err error
	if index < 0 {
		maxIndex := 0
		gjson.GetBytes(data, "projects").ForEach(func(_, project gjson.Result) bool {
			maxIndex = max(maxIndex, int(project.Get("index").Int()))
			return true
		})
		project := map[string]any{"name": characterDevelopmentScriptFolderName, "folderName": characterDevelopmentScriptFolderName,
			"index": maxIndex + 1, "type": "Javascript", "status": "Enabled", "schedule": "Daily", "runNum": 1, "allowJsNotification": true}
		result, err = sjson.SetBytes(result, "projects.-1", project)
		if err != nil {
			return nil, err
		}
		index = int(gjson.GetBytes(result, "projects.#").Int()) - 1
	}
	path := fmt.Sprintf("projects.%d", index)
	// 旧项目仅迁移脚本目录，已有调度和开关不随着材料填写被重置。
	if gjson.GetBytes(result, path+".folderName").String() != characterDevelopmentScriptFolderName {
		result, err = sjson.SetBytes(result, path+".folderName", characterDevelopmentScriptFolderName)
		if err == nil {
			result, err = sjson.SetBytes(result, path+".name", characterDevelopmentScriptFolderName)
		}
		if err != nil {
			return nil, err
		}
	}
	updates := map[string]any{}
	for field, value := range settings {
		updates[path+".jsScriptSettingsObject."+field] = value
	}
	// 清理旧版本多余槽位及重复培养项目的材料，避免已清空的目标被旧项目继续执行。
	gjson.GetBytes(result, "projects").ForEach(func(key, project gjson.Result) bool {
		projectIndex := int(key.Int())
		folder := project.Get("folderName").String()
		if folder != characterDevelopmentScriptFolderName && folder != "批量讨伐角色养成材料BOSS" {
			return true
		}
		project.Get("jsScriptSettingsObject").ForEach(func(field, _ gjson.Result) bool {
			name, count, _, ok := scriptEditorMaterialField(field.String())
			if ok {
				prefix := fmt.Sprintf("projects.%d.jsScriptSettingsObject.", projectIndex)
				if _, exists := settings[name]; projectIndex != index || !exists {
					updates[prefix+name], updates[prefix+count] = "无", ""
				}
			}
			return true
		})
		return true
	})
	// 固定字段顺序使相同表单渲染稳定，且通过逐字段写入保留未知 JSON 数据。
	keys := []string{}
	for key := range updates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result, err = sjson.SetBytes(result, key, updates[key])
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// commitScriptEditor 先保存备份，再把配置文件和角色记录作为一个批次提交，失败恢复原文件。
func commitScriptEditor(operation string, file groupBackup, state models.CharacterScriptEditorState) (uint, error) {
	raw, _ := json.Marshal([]groupBackup{file})
	record := models.CharacterPlanSyncRecord{Operation: operation, PlanName: file.Group, Status: "pending", FilesJSON: string(raw), BeforePlan: "null", AfterPlan: "null"}
	if err := models.DB.Create(&record).Error; err != nil {
		return 0, fmt.Errorf("保存配置备份失败：%w", err)
	}
	err := models.DB.Transaction(func(tx *gorm.DB) error {
		path, err := checkedGroupPath(file.Group)
		if err != nil {
			return err
		}
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, file.Before) {
			return fmt.Errorf("配置在保存时已被修改，请重新读取后保存")
		}
		if !bytes.Equal(file.Before, file.After) {
			if err := replaceGroupFile(file.Group, file.After); err != nil {
				return err
			}
		}
		if err := tx.Save(&state).Error; err != nil {
			return err
		}
		record.Status = "success"
		return tx.Save(&record).Error
	})
	if err != nil {
		status, text := "rolled_back", err.Error()
		if rollbackErr := rollbackGroupFiles([]groupBackup{file}); rollbackErr != nil {
			status, text = "recovery_required", text+"；"+rollbackErr.Error()
		}
		_ = models.DB.Model(&record).Updates(map[string]any{"status": status, "error": text}).Error
		return record.ID, fmt.Errorf("%s（备份 #%d）", text, record.ID)
	}
	return record.ID, nil
}

// SaveScriptEditor 一次保存当前组，数据合法且版本一致时自动备份，无需另开预览确认。
func SaveScriptEditor(c *gin.Context) {
	writeScriptEditor(c, false)
}

// RestoreScriptEditor 只恢复当前配置组及自动填写角色，旧计划数据继续原样保留。
func RestoreScriptEditor(c *gin.Context) {
	writeScriptEditor(c, true)
}

// writeScriptEditor 让保存与恢复共用版本保护、异常恢复和批次写入。
func writeScriptEditor(c *gin.Context, restoring bool) {
	var req scriptEditorWriteRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Revision == "" {
		planHTTPError(c, fmt.Errorf("请先读取配置组再保存"))
		return
	}
	workbenchMutex.Lock()
	defer workbenchMutex.Unlock()
	if err := recoverPendingBatches(); err != nil {
		planHTTPError(c, err)
		return
	}
	fields, schema, err := scriptEditorSchema()
	if err != nil {
		planHTTPError(c, err)
		return
	}
	group, err := canonicalGroupName(req.Group)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	filename, err := scriptGroupFilename(group)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	before, err := os.ReadFile(filename)
	if err != nil || !gjson.ValidBytes(before) || !gjson.GetBytes(before, "projects").IsArray() {
		planHTTPError(c, fmt.Errorf("配置组 JSON 无效"))
		return
	}
	state, err := readScriptEditorState(group)
	if err != nil {
		planHTTPError(c, err)
		return
	}
	if scriptEditorRevision(before, schema, state) != req.Revision {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "配置或脚本已在其他地方修改，请重新读取后保存；当前填写已保留。"})
		return
	}
	after, draft := []byte(nil), ""
	operation := "script_save"
	if restoring {
		var record models.CharacterPlanSyncRecord
		if err := models.DB.First(&record, req.RecordID).Error; err != nil || record.Status != "success" && record.Status != "recovery_required" {
			planHTTPError(c, fmt.Errorf("该备份不存在或无需恢复"))
			return
		}
		var files []groupBackup
		if err := json.Unmarshal([]byte(record.FilesJSON), &files); err != nil {
			planHTTPError(c, fmt.Errorf("备份内容无效"))
			return
		}
		for _, file := range files {
			if strings.EqualFold(file.Group, group) {
				if !bytes.Equal(before, file.After) && !(record.Status == "recovery_required" && bytes.Equal(before, file.Before)) {
					c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "配置已有后续修改，不能覆盖为这份备份。"})
					return
				}
				// 即使文件内容相同，后续保存过不同角色目标也不能被旧备份静默覆盖。
				if record.Status == "success" && file.EditorAfter != "" && state.DraftJSON != file.EditorAfter {
					c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "自动填写角色已有后续修改，不能覆盖为这份备份。"})
					return
				}
				after, draft = file.Before, file.EditorBefore
				break
			}
		}
		if len(after) == 0 || !gjson.ValidBytes(after) || !gjson.GetBytes(after, "projects").IsArray() {
			planHTTPError(c, fmt.Errorf("备份不包含当前配置组的有效文件"))
			return
		}
		if draft == "" {
			draft = "[]"
		}
		operation = "script_restore"
	} else {
		if req.Settings == nil {
			planHTTPError(c, fmt.Errorf("缺少脚本设置，请重新读取后填写"))
			return
		}
		if len(req.Characters) > 30 {
			planHTTPError(c, fmt.Errorf("自动填写角色过多"))
			return
		}
		// 保存前再次读取绑定角色面板，并用最新当前状态生成材料，防止预览后升级造成多算。
		resolved, err := scriptEditorResolveCharacters(req.Characters)
		if err != nil {
			planHTTPError(c, err)
			return
		}
		req.Characters = resolved
		for _, item := range req.Characters {
			if err := validateScriptEditorCharacter(item); err != nil {
				planHTTPError(c, err)
				return
			}
		}
		settings, err := validateScriptEditorSettings(req.Settings, scriptEditorSettings(before, fields), fields)
		if err != nil {
			planHTTPError(c, err)
			return
		}
		if len(req.Characters) > 0 {
			calculated, err := calculateScriptEditor(req.Characters, schema)
			if err != nil {
				planHTTPError(c, err)
				return
			}
			for name, value := range calculated {
				settings[name] = value
			}
		}
		after, err = renderScriptEditor(before, settings)
		if err != nil {
			planHTTPError(c, err)
			return
		}
		if req.Characters == nil {
			req.Characters = []scriptEditorCharacter{}
		}
		raw, _ := json.Marshal(req.Characters)
		draft = string(raw)
	}
	// 外部修改过文件时不能把旧角色记录附在当前文件的备份上。
	beforeDraft := state.DraftJSON
	if state.MaterialHash != scriptEditorMaterialHash(before) {
		beforeDraft = "[]"
	}
	file := groupBackup{Group: group, Before: before, After: after, EditorBefore: beforeDraft, EditorAfter: draft}
	state.DraftJSON, state.MaterialHash = draft, scriptEditorMaterialHash(after)
	recordID, err := commitScriptEditor(operation, file, state)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": err.Error(), "recordId": recordID})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "recordId": recordID, "data": gin.H{
		"group": group, "settings": scriptEditorSettings(after, fields), "revision": scriptEditorRevision(after, schema, state),
		"characters": json.RawMessage(draft),
	}})
}
