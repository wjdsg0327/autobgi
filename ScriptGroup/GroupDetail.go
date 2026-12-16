package ScriptGroup

import (
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/genshin/workflow"
	"encoding/json"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// ProjectDetail 项目详情（包含原始 JSON 字段，不做结构体映射）
type ProjectDetail struct {
	Name                   string                 `json:"name"`
	FolderName             string                 `json:"folderName"`
	JsScriptSettingsObject map[string]interface{} `json:"jsScriptSettingsObject"`
	Index                  interface{}            `json:"index"`
	Type                   string                 `json:"type"`
	Status                 string                 `json:"status"`
	AllowJsNotification    interface{}            `json:"allowJsNotification"`
}

type GroupDetailRequest struct {
	GroupName string `json:"groupName"`
}

type SaveProjectSettingsRequest struct { // 同时接收脚本编辑与配置组设置增量。
	GroupName       string                   `json:"groupName"`       // 指定已有配置组相对名称。
	Projects        []map[string]interface{} `json:"projects"`        // 保持原有脚本保存请求兼容。
	Config          json.RawMessage          `json:"config"`          // 仅提交被编辑的配置叶子字段。
	Revision        string                   `json:"revision"`        // 使用读取时版本避免覆盖外部修改。
	ProjectSequence []workflow.ProjectStep   `json:"projectSequence"` // 编排器的完整顺序，空数组表示移除全部节点；省略时使用旧接口语义。
} // 完成统一保存请求定义。

// GetGroupProjects 获取配置组脚本与组级设置详情。
func GetGroupProjects(c *gin.Context) { // 兼容原有查询参数入口。
	writeGroupDetail(c, c.Query("groupName")) // 使用统一读取逻辑保证返回字段一致。
} // 完成查询参数详情入口。

// writeGroupDetail 保留原始配置并为所有配置组返回稳定的详情结构。
func writeGroupDetail(c *gin.Context, groupName string) { // 统一处理两个详情入口。
	_, groupData, err := readGroupDocument(config.Cfg.BetterGIAddress, groupName) // 校验路径与原始 JSON 后读取。
	if err != nil {                                                               // 将安全校验与读取错误映射到接口响应。
		writeGroupSettingsError(c, err) // 返回可操作的中文错误。
		return                          // 阻止对错误内容继续解析。
	} // 完成文件读取检查。
	projects := make([]map[string]interface{}, 0)                                      // 空配置组始终返回数组。
	settingsLabels := make(map[string]map[string]SettingFieldInfo)                     // 创建脚本设置标签索引。
	gjson.GetBytes(groupData, "projects").ForEach(func(_, project gjson.Result) bool { // 保持脚本字段读取行为兼容。
		folderName := project.Get("folderName").String() // 获取当前脚本目录名称。
		if folderName != "" {                            // 仅为实际脚本读取设置说明。
			if _, exists := settingsLabels[folderName]; !exists { // 同目录脚本只读取一次标签。
				settingsLabels[folderName] = readJsScriptSettingsLabels(folderName) // 加载脚本中文字段说明。
			} // 完成脚本标签去重。
		} // 完成有效脚本目录检查。
		proj := make(map[string]interface{})                                                                                                                     // 创建原接口兼容的脚本字段对象。
		for _, field := range []string{"name", "folderName", "index", "type", "status", "schedule", "runNum", "allowJsNotification", "jsScriptSettingsObject"} { // 保持既有项目属性集合。
			proj[field] = project.Get(field).Value() // 按原始类型读取脚本属性。
		} // 完成项目属性读取。
		projects = append(projects, proj) // 按文件顺序追加脚本。
		return true                       // 继续处理下一项脚本。
	}) // 完成脚本列表读取。
	groupConfig := gjson.GetBytes(groupData, "config") // 直接获取配置原始片段避免大整数精度损失。
	rawConfig := json.RawMessage(`{}`)                 // 缺失或空配置使用空对象以支持旧配置组。
	if groupConfig.IsObject() {                        // 仅返回有效配置对象。
		rawConfig = json.RawMessage(groupConfig.Raw) // 保留未知配置字段及原始数值。
	} // 完成组级配置读取。
	c.JSON(http.StatusOK, gin.H{"status": "success", "projects": projects, "settingsLabels": settingsLabels, "config": rawConfig, "revision": groupDocumentRevision(groupData)}) // 返回配置及乐观并发版本。
} // 完成统一详情输出。
// SettingFieldInfo 字段配置信息
type SettingFieldInfo struct {
	Label   string   `json:"label"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}

// readJsScriptSettingsLabels 读取 JsScript 的 settings.json 获取字段配置信息
// settings.json 格式: [{ "name": "fieldName", "label": "中文标签", "type": "input-text|select|checkbox", "options": [...] }, ...]
func readJsScriptSettingsLabels(folderName string) map[string]SettingFieldInfo {
	labels := make(map[string]SettingFieldInfo)
	settingsFile := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "JsScript", folderName, "settings.json")

	data, err := os.ReadFile(settingsFile)
	if err != nil {
		return labels
	}

	result := gjson.ParseBytes(data)
	if result.IsArray() {
		result.ForEach(func(_, item gjson.Result) bool {
			fieldName := item.Get("name").String()
			label := item.Get("label").String()
			fieldType := item.Get("type").String()
			if fieldName == "" {
				return true
			}

			info := SettingFieldInfo{
				Type: fieldType,
			}

			if label != "" {
				info.Label = extractCleanLabel(label, fieldName)
			} else {
				info.Label = fieldName
			}

			// 读取 options 数组（select 类型使用）
			if fieldType == "select" {
				optionsResult := item.Get("options")
				if optionsResult.Exists() && optionsResult.IsArray() {
					optionsResult.ForEach(func(_, opt gjson.Result) bool {
						optStr := opt.String()
						if optStr != "" {
							info.Options = append(info.Options, optStr)
						}
						return true
					})
				}
			}

			labels[fieldName] = info
			return true
		})
	}

	return labels
}

// extractCleanLabel 从 label 字段提取有意义的中文标签
// label 可能是多行文本，包含 # 装饰、空行等，需要提取第一个有意义的行
func extractCleanLabel(label string, fallback string) string {
	lines := strings.Split(label, "\n")
	for _, line := range lines {
		cleaned := strings.TrimSpace(line)
		// 去掉 # 和空格装饰
		cleaned = strings.TrimLeft(cleaned, "# ")
		cleaned = strings.TrimSpace(cleaned)
		if cleaned != "" {
			return cleaned
		}
	}
	return fallback
}

// SaveProjectSettings 在同一次原子保存中更新脚本与组级设置。
func SaveProjectSettings(c *gin.Context) { // 保持原有保存地址兼容。
	var req SaveProjectSettingsRequest             // 创建保存请求容器。
	if err := c.ShouldBindJSON(&req); err != nil { // 拒绝无效请求 JSON。
		writeGroupSettingsError(c, groupSettingsError(http.StatusBadRequest, "参数格式错误："+err.Error())) // 返回明确的请求错误。
		return                                                                                       // 不触碰任何配置文件。
	} // 完成请求解析检查。
	revision, err := saveGroupDocument(config.Cfg.BetterGIAddress, req) // 统一验证并原子保存所有增量。
	if err != nil {                                                     // 处理校验、冲突和磁盘写入失败。
		writeGroupSettingsError(c, err) // 保留服务端错误状态供前端处理。
		return                          // 错误时不声明保存成功。
	} // 完成统一保存检查。
	c.JSON(http.StatusOK, gin.H{"status": "success", "msg": "保存成功", "revision": revision}) // 返回磁盘新版本供后续保存使用。
} // 完成统一保存入口。
// findProjectArrayIndex 根据项目配置中的 index 值找到在 projects 数组中的实际位置
func findProjectArrayIndex(data []byte, targetIndex int) int {
	result := gjson.GetBytes(data, "projects")
	if !result.Exists() {
		return -1
	}

	found := -1
	result.ForEach(func(i, project gjson.Result) bool {
		idx := project.Get("index").Int()
		if int(idx) == targetIndex {
			found = int(i.Int())
			return false // 停止遍历
		}
		return true
	})

	return found
}

// GetGroupProjectsPOST 通过请求体获取配置组完整详情。
func GetGroupProjectsPOST(c *gin.Context) { // 保持原有详情地址兼容。
	var req GroupDetailRequest                     // 创建组名请求容器。
	if err := c.ShouldBindJSON(&req); err != nil { // 拒绝无效请求格式。
		writeGroupSettingsError(c, groupSettingsError(http.StatusBadRequest, "参数格式错误")) // 返回参数错误响应。
		return                                                                          // 不再尝试读取文件。
	} // 完成请求格式检查。
	writeGroupDetail(c, req.GroupName) // 与查询参数入口复用一致结果。
} // 完成请求体详情入口。

// appendProjectBytes 只追加项目片段，保留原文件其他字段的原始 JSON。
func appendProjectBytes(data []byte, proj map[string]interface{}) ([]byte, error) { // 避免全文件解码导致未知大整数失真。
	projects := gjson.GetBytes(data, "projects")           // 检查原始项目数组。
	if !projects.Exists() || projects.Type == gjson.Null { // 兼容缺失或空项目列表。
		return sjson.SetBytes(data, "projects", []map[string]interface{}{normalizeProjectForAppend(proj)}) // 仅创建项目数组。
	} // 完成缺失项目列表处理。
	return sjson.SetBytes(data, "projects.-1", normalizeProjectForAppend(proj)) // 仅在数组末尾追加新项目。
} // 完成原始片段追加。
func normalizeProjectForAppend(proj map[string]interface{}) map[string]interface{} {
	name, _ := proj["name"].(string)
	folderName, _ := proj["folderName"].(string)
	projectType, _ := proj["type"].(string)
	status, _ := proj["status"].(string)
	schedule, _ := proj["schedule"].(string)

	if projectType == "" {
		projectType = "Javascript"
	}
	if status == "" {
		status = "Enabled"
	}
	if schedule == "" {
		schedule = "Daily"
	}
	if name == "" {
		name = folderName
	}

	runNum := 1
	if v, ok := proj["runNum"].(float64); ok && v > 0 {
		runNum = int(v)
	} else if v, ok := proj["runNum"].(int); ok && v > 0 {
		runNum = v
	}

	index := 0
	if v, ok := proj["index"].(float64); ok {
		index = int(v)
	} else if v, ok := proj["index"].(int); ok {
		index = v
	}

	allowJsNotification := true
	if v, ok := proj["allowJsNotification"].(bool); ok {
		allowJsNotification = v
	}

	settings, _ := proj["jsScriptSettingsObject"].(map[string]interface{})
	if projectType == "Javascript" && len(settings) == 0 {
		settings = readJsScriptDefaultSettings(folderName)
	}

	return map[string]interface{}{
		"name":                   name,
		"folderName":             folderName,
		"jsScriptSettingsObject": settings,
		"index":                  index,
		"type":                   projectType,
		"status":                 status,
		"schedule":               schedule,
		"runNum":                 runNum,
		"allowJsNotification":    allowJsNotification,
	}
}

func readJsScriptDefaultSettings(folderName string) map[string]interface{} {
	settings := make(map[string]interface{})
	if folderName == "" {
		return settings
	}

	settingsFile := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "JsScript", folderName, "settings.json")
	data, err := os.ReadFile(settingsFile)
	if err != nil {
		return settings
	}

	result := gjson.ParseBytes(data)
	if !result.IsArray() {
		return settings
	}

	result.ForEach(func(_, item gjson.Result) bool {
		fieldName := item.Get("name").String()
		if fieldName == "" {
			return true
		}

		if defaultValue := item.Get("default"); defaultValue.Exists() {
			settings[fieldName] = defaultValue.Value()
			return true
		}

		switch item.Get("type").String() {
		case "checkbox":
			settings[fieldName] = false
		case "multi-checkbox":
			settings[fieldName] = []interface{}{}
		default:
			settings[fieldName] = ""
		}
		return true
	})

	return settings
}
