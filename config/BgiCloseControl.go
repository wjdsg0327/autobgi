package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// NormalizeBgiCloseControl 统一关闭行为和工坊类型，保证旧配置默认只发送通知。
func NormalizeBgiCloseControl(control *Control) {
	control.BgiCloseAction = strings.ToLower(strings.TrimSpace(control.BgiCloseAction))
	switch control.BgiCloseAction {
	case "script_management", "continue", "notify", "none":
	default:
		control.BgiCloseAction = "notify"
	}
	control.BgiCloseScriptManagementType = strings.ToLower(strings.TrimSpace(control.BgiCloseScriptManagementType))
	if control.BgiCloseScriptManagementType != "queue" && control.BgiCloseScriptManagementType != "script" {
		control.BgiCloseScriptManagementType = "script"
	}
}

// ValidateBgiCloseControl 仅在启用工坊自动启动时要求选择目标，允许关闭总开关后保留未完成配置。
func ValidateBgiCloseControl(control Control) error {
	if control.IsCloseYuanShen && control.BgiCloseAction == "script_management" && control.BgiCloseScriptManagementID == 0 {
		return fmt.Errorf("请选择 BetterGI 关闭后要启动的凯瑟琳工坊脚本或队列")
	}
	return nil
}

// PreserveBgiCloseControl 按字段保留旧客户端未提交的新配置，避免保存其他设置时覆盖行为。
func PreserveBgiCloseControl(next *Control, current Control, rawConfig map[string]json.RawMessage) error {
	var submitted map[string]json.RawMessage
	if raw, ok := rawConfig["Control"]; ok {
		if err := json.Unmarshal(raw, &submitted); err != nil {
			return fmt.Errorf("控制配置格式错误: %w", err)
		}
	}
	if _, ok := submitted["BgiCloseAction"]; !ok {
		next.BgiCloseAction = current.BgiCloseAction
	}
	if _, ok := submitted["BgiCloseScriptManagementType"]; !ok {
		next.BgiCloseScriptManagementType = current.BgiCloseScriptManagementType
	}
	if _, ok := submitted["BgiCloseScriptManagementID"]; !ok {
		next.BgiCloseScriptManagementID = current.BgiCloseScriptManagementID
	}
	NormalizeBgiCloseControl(next)
	return ValidateBgiCloseControl(*next)
}
