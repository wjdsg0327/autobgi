// Package workflow 处理 BetterGI 原生编排文件的节点及引用。
package workflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"auto-bgi/genshin/internal/userpath"
	"sync"
)

// MutationMu 让组结构保存、资源删除和一条龙引用变更共用同一临界区。
var MutationMu sync.Mutex

// ProjectStep 通过原数组位置标识已有节点，避免同一脚本出现多次时混淆设置。
type ProjectStep struct {
	SourceIndex *int                       `json:"sourceIndex"`
	Changes     map[string]json.RawMessage `json:"changes"`
}

// BuildSequence 仅组装新的项目数组，原子保存、组设置校验与版本检查沿用配置组服务。
func BuildSequence(bgiRoot string, original json.RawMessage, steps []ProjectStep) (json.RawMessage, error) {
	var previous []map[string]json.RawMessage
	if len(original) != 0 {
		if err := json.Unmarshal(original, &previous); err != nil {
			return nil, errors.New("配置组项目数组格式错误")
		}
	}
	// 未列出的原数组位置表示删除，检查重复下标以免错误复用同一原始对象。
	used := make(map[int]bool, len(steps))
	result := make([]map[string]json.RawMessage, 0, len(steps))
	for i, step := range steps {
		project := map[string]json.RawMessage{
			"status": json.RawMessage(`"Enabled"`), "schedule": json.RawMessage(`"Daily"`),
			"runNum": json.RawMessage("1"), "folderName": json.RawMessage(`""`),
		}
		if step.SourceIndex != nil {
			source := *step.SourceIndex
			if source < 0 || source >= len(previous) || used[source] || previous[source] == nil {
				return nil, fmt.Errorf("第 %d 个节点引用了无效或重复的原位置", i+1)
			}
			used[source] = true
			project = previous[source]
		}
		// 保留未编辑字段的原始 JSON，避免大整数、未知节点及权限设置在排序时丢失。
		if err := applyProjectChanges(bgiRoot, project, step); err != nil {
			return nil, fmt.Errorf("第 %d 个节点：%w", i+1, err)
		}
		project["index"] = json.RawMessage(strconv.Itoa(i + 1))
		result = append(result, project)
	}
	return json.Marshal(result)
}

// rawText 读取引用字段，缺失及其他类型统一作为空名称交由调用方校验。
func rawText(value json.RawMessage) string {
	var text string
	_ = json.Unmarshal(value, &text)
	return text
}

// applyProjectChanges 合并明确提交的可编辑字段，仅在新建或更换资源时校验磁盘引用。
func applyProjectChanges(root string, project map[string]json.RawMessage, step ProjectStep) error {
	oldType, oldFolder, oldName := rawText(project["type"]), rawText(project["folderName"]), rawText(project["name"])
	for field, value := range step.Changes {
		switch field {
		case "jsScriptSettingsObject":
			continue // 脚本设置在资源切换后单独按键合并。
		case "type", "name", "folderName", "status", "schedule":
			var text *string
			if json.Unmarshal(value, &text) != nil || text == nil || (field != "folderName" && strings.TrimSpace(*text) == "") {
				return fmt.Errorf("%s 需要有效的文本", field)
			}
			if field == "status" && *text != "Enabled" && *text != "Disabled" {
				return errors.New("启用状态无效")
			}
		case "runNum":
			var count int32
			if json.Unmarshal(value, &count) != nil || count < 1 {
				return errors.New("运行次数必须是正整数")
			}
		case "allowJsNotification":
			if !bytes.Equal(value, []byte("true")) && !bytes.Equal(value, []byte("false")) {
				return errors.New("脚本通知开关必须是布尔值")
			}
		default:
			return fmt.Errorf("未知的节点设置 %s", field)
		}
		project[field] = value
	}

	// 为新绑定的 JS 清除上个脚本的 HTTP 授权和旧参数，避免跨脚本继承。
	kind, folder, name := rawText(project["type"]), rawText(project["folderName"]), rawText(project["name"])
	newBinding := step.SourceIndex == nil || kind != oldType || folder != oldFolder
	if newBinding && (oldType == "Javascript" || kind == "Javascript") {
		delete(project, "allowJsHTTPHash")
		delete(project, "jsScriptSettingsObject")
	}
	if newBinding || name != oldName {
		if err := checkProjectReference(root, kind, folder, name); err != nil {
			return err
		}
	}
	// 旧脚本设置中的布尔、数组及未涉及字段完整保留。
	if patch, supplied := step.Changes["jsScriptSettingsObject"]; supplied {
		var changes map[string]json.RawMessage
		if json.Unmarshal(patch, &changes) != nil || changes == nil || kind != "Javascript" {
			return errors.New("JS 脚本参数需要使用对象")
		}
		settings := make(map[string]json.RawMessage)
		if old := project["jsScriptSettingsObject"]; len(old) > 0 && !bytes.Equal(old, []byte("null")) {
			if err := json.Unmarshal(old, &settings); err != nil {
				return errors.New("原有 JS 脚本参数格式错误")
			}
		}
		for key, value := range changes {
			settings[key] = value
		}
		updated, err := json.Marshal(settings)
		if err != nil {
			return err
		}
		project["jsScriptSettingsObject"] = updated
	}
	return nil
}

// localPath 接受可由 BetterGI 拼接到相应 User 子目录的相对路径。
func localPath(value string) bool {
	value = strings.ReplaceAll(value, "\\", "/")
	if !filepath.IsLocal(filepath.FromSlash(value)) || strings.ContainsAny(value, `:*?"<>|`) || strings.ContainsFunc(value, func(r rune) bool { return r < 32 }) {
		return false
	}
	for _, segment := range strings.Split(value, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.TrimRight(segment, ". ") != segment {
			return false
		}
	}
	return true
}

// checkProjectReference 校验原生节点的资源位置。Shell 的 name 保存命令文本。
func checkProjectReference(root, kind, folder, name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("请填写项目名称或 Shell 命令")
	}
	var target string
	switch kind {
	case "Shell":
		return nil
	case "Javascript":
		if !localPath(folder) {
			return errors.New("JS 脚本目录无效")
		}
		var err error
		target, err = userpath.Path(root, "JsScript", folder, "manifest.json")
		if err != nil {
			return err
		}
	case "Pathing", "KeyMouse":
		if !localPath(name) || strings.ContainsAny(name, `\/`) || !strings.EqualFold(filepath.Ext(name), ".json") {
			return errors.New("脚本文件名称无效")
		}
		if kind == "KeyMouse" {
			var err error
			target, err = userpath.Path(root, "KeyMouseScript", name)
			if err != nil {
				return err
			}
		} else {
			if folder != "" && !localPath(folder) {
				return errors.New("地图追踪目录无效")
			}
			var pathErr error
			target, pathErr = userpath.Path(root, "AutoPathing", folder, name)
			if pathErr != nil {
				return pathErr
			}
		}
	default:
		return fmt.Errorf("无法创建或更换 %s 类型的项目", kind)
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("找不到绑定的本地资源 %s", filepath.Join(folder, name))
	}
	return nil
}
