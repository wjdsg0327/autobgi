package characterDevelopment

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// characterPlanSlotFields 只识别培养计划管理的天赋书和首领槽位，队伍、武器等设置不参与清理。
func characterPlanSlotFields(field string) (string, string, bool) {
	for _, prefixes := range [][2]string{{"talentBookName", "talentBookRequireCounts"}, {"bossName", "bossRequireCounts"}} {
		for _, prefix := range prefixes {
			if !strings.HasPrefix(field, prefix) {
				continue
			}
			suffix := strings.TrimPrefix(field, prefix)
			index, err := strconv.Atoi(suffix)
			if err == nil && index >= 0 && strconv.Itoa(index) == suffix {
				return prefixes[0] + suffix, prefixes[1] + suffix, true
			}
		}
	}
	return "", "", false
}

// isCharacterPlanProject 兼容新旧培养脚本名称，仅用于本页管理的材料设置。
func isCharacterPlanProject(project gjson.Result) bool {
	for _, field := range []string{"name", "folderName"} {
		if name := project.Get(field).String(); name == characterDevelopmentScriptName || name == legacyBossScriptName {
			return true
		}
	}
	return false
}

// RenderCharacterPlanScriptSettings 用完整重算结果替换材料目标，同时清理旧版本多余槽位及重复项目的残留。
func RenderCharacterPlanScriptSettings(groupData []byte, settings map[string]interface{}) ([]byte, error) {
	if !gjson.ValidBytes(groupData) || !gjson.GetBytes(groupData, "projects").IsArray() {
		return nil, fmt.Errorf("配置组不是有效的 projects JSON")
	}
	projectIndex, exists := findCharacterDevelopmentScriptProjectIndex(groupData)
	// 历史组已被用户改作其他用途且没有材料需求时，只保持空状态，不重新添加培养脚本。
	if !exists {
		hasTarget := false
		for field, value := range settings {
			if name, _, ok := characterPlanSlotFields(field); ok && field == name && value != nil && fmt.Sprint(value) != "" && fmt.Sprint(value) != "无" {
				hasTarget = true
				break
			}
		}
		if !hasTarget {
			return append([]byte(nil), groupData...), nil
		}
	}
	next := make(map[string]interface{}, len(settings))
	for field, value := range settings {
		next[field] = value
	}
	// 当前脚本容量可能比旧配置小，超出容量的历史名称和数量也必须成对归零。
	gjson.GetBytes(groupData, fmt.Sprintf("projects.%d.jsScriptSettingsObject", projectIndex)).ForEach(func(key, _ gjson.Result) bool {
		if name, count, ok := characterPlanSlotFields(key.String()); ok {
			if _, exists := next[name]; !exists {
				next[name] = "无"
			}
			if _, exists := next[count]; !exists {
				next[count] = ""
			}
		}
		return true
	})
	rendered, err := RenderCharacterDevelopmentScriptSettings(groupData, next, nil)
	if err != nil {
		return nil, err
	}
	// 只由首选培养项目执行本次目标，避免同组旧脚本或重复脚本继续刷已删除角色的材料。
	gjson.GetBytes(rendered, "projects").ForEach(func(key, project gjson.Result) bool {
		if int(key.Int()) == projectIndex || !isCharacterPlanProject(project) {
			return true
		}
		cleared := map[string]string{}
		project.Get("jsScriptSettingsObject").ForEach(func(field, _ gjson.Result) bool {
			if name, count, ok := characterPlanSlotFields(field.String()); ok {
				cleared[name], cleared[count] = "无", ""
			}
			return true
		})
		// 缺失的配对字段会追加到 JSON，固定写入顺序才能保证重复预览的版本指纹一致。
		fields := make([]string, 0, len(cleared))
		for field := range cleared {
			fields = append(fields, field)
		}
		sort.Strings(fields)
		for _, field := range fields {
			value := cleared[field]
			rendered, err = sjson.SetBytes(rendered, fmt.Sprintf("projects.%d.jsScriptSettingsObject.%s", key.Int(), field), value)
			if err != nil {
				return false
			}
		}
		return true
	})
	if err != nil {
		return nil, fmt.Errorf("清理重复培养脚本的材料设置失败：%w", err)
	}
	return rendered, nil
}
