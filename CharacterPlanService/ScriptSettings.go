package CharacterPlanService

import (
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// resolveScriptTalentBookOption 优先使用脚本的同名选项，仅兼容已确认的“诤言/净言”别名。
func resolveScriptTalentBookOption(fieldName, name string, fields map[string][]string) (string, error) {
	name = strings.TrimSpace(name)
	// 没有安装脚本信息的纯计算入口沿用材料原名；实际同步会传入解析后的选项表。
	if fields == nil {
		return name, nil
	}
	options := fields[fieldName]
	if len(options) == 0 {
		return "", fmt.Errorf("角色养成一条龙缺少 %s 的天赋书选项，请更新或修复该脚本", fieldName)
	}
	for _, option := range options {
		if option == name {
			return option, nil
		}
	}
	// 部分脚本将诤言写为净言，其设置选项和执行逻辑都使用该名称，不能直接写材料原名。
	alias := ""
	switch name {
	case "诤言":
		alias = "净言"
	case "净言":
		alias = "诤言"
	}
	if alias != "" {
		for _, option := range options {
			if option == alias {
				return option, nil
			}
		}
	}
	return "", fmt.Errorf("角色养成一条龙的 %s 不支持天赋书「%s」，请更新脚本后重试", fieldName, name)
}

// normalizeScriptSettingsJSON 兼容脚本设置中的 UTF-8 BOM 和末尾逗号，只处理字符串以外的分隔符。
func normalizeScriptSettingsJSON(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	result := append([]byte(nil), data...)
	inString, escaped := false, false
	for index, value := range data {
		if inString {
			if escaped {
				escaped = false
			} else if value == '\\' {
				escaped = true
			} else if value == '"' {
				inString = false
			}
			continue
		}
		if value == '"' {
			inString = true
			continue
		}
		if value != ',' {
			continue
		}
		// 用空格替换允许的末尾逗号，保留换行和错误偏移，不更改设置项中的文本。
		next := index + 1
		for next < len(data) && bytes.ContainsRune([]byte(" \t\r\n"), rune(data[next])) {
			next++
		}
		if next >= len(data) || data[next] != ']' && data[next] != '}' {
			continue
		}
		previous := index - 1
		for previous >= 0 && bytes.ContainsRune([]byte(" \t\r\n"), rune(data[previous])) {
			previous--
		}
		// 空项、连续逗号或缺少字段值仍交给严格解析拒绝，不能被兼容处理静默修复。
		if previous >= 0 && !bytes.ContainsRune([]byte("[{,:"), rune(data[previous])) {
			result[index] = ' '
		}
	}
	return result
}

// readCharacterDevelopmentScriptSettings 统一校验与槽位读取的格式规则，并保留可定位的文件错误。
func readCharacterDevelopmentScriptSettings() ([]byte, error) {
	settingsPath, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", characterDevelopmentScriptFolderName, "settings.json")
	if err != nil {
		return nil, fmt.Errorf("解析角色养成脚本设置路径失败：%w", err)
	}
	data, err := os.ReadFile(settingsPath)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("未找到角色养成一条龙设置文件（%s），请安装脚本或检查 BetterGI 目录", settingsPath)
	}
	if err != nil {
		return nil, fmt.Errorf("读取角色养成一条龙设置文件失败（%s）：%w", settingsPath, err)
	}
	data = normalizeScriptSettingsJSON(data)
	var fields []json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("角色养成一条龙设置文件格式无效（%s）：%w", settingsPath, err)
	}
	// null 也能反序列化为切片，但不属于脚本要求的设置项数组。
	if trimmed := bytes.TrimSpace(data); len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, fmt.Errorf("角色养成一条龙设置文件格式无效（%s）：顶层必须是设置项数组", settingsPath)
	}
	return data, nil
}
