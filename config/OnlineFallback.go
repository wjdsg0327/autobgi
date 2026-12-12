package config

import (
	"encoding/json"
	"fmt"
)

// OnlineFallback 保存联机上线后定时检测空房并执行工坊脚本的可选行为。
type OnlineFallback struct {
	Enabled        bool `json:"enabled"`        // 是否在指定房间无人时下线并运行工坊脚本。
	TimeoutMinutes int  `json:"timeoutMinutes"` // 房间检测间隔分钟数，保留旧字段名以兼容已保存配置。
	GroupID        uint `json:"groupId"`        // 需要定时检测人数的房间编号。
	ScriptID       uint `json:"scriptId"`       // 凯瑟琳工坊中的脚本编号。
}

// NormalizeOnlineFallback 仅补充默认检测间隔，提交时缺少目标仍交由校验拒绝。
func NormalizeOnlineFallback(value OnlineFallback) OnlineFallback {
	if value.TimeoutMinutes == 0 {
		value.TimeoutMinutes = 5
	}
	return value
}

// NormalizeLoadedOnlineFallback 只在读取存量配置时关闭尚未选择房间的旧功能。
func NormalizeLoadedOnlineFallback(value OnlineFallback) OnlineFallback {
	value = NormalizeOnlineFallback(value)
	if value.GroupID == 0 {
		value.Enabled = false
	}
	return value
}

// ValidateOnlineFallback 仅在启用时要求完整目标，同时拒绝超出范围的检测间隔。
func ValidateOnlineFallback(value OnlineFallback) error {
	if !value.Enabled && value.TimeoutMinutes == 0 {
		return nil
	}
	if value.TimeoutMinutes < 1 || value.TimeoutMinutes > 1440 {
		return fmt.Errorf("检测间隔需要在 1 到 1440 分钟之间")
	}
	if value.Enabled && value.GroupID == 0 {
		return fmt.Errorf("请选择需要检测的房间")
	}
	if value.Enabled && value.ScriptID == 0 {
		return fmt.Errorf("请选择房间无人时要执行的凯瑟琳工坊脚本")
	}
	return nil
}

// PreserveOnlineFallback 保留旧配置页面未提交的字段，防止保存其他设置时丢失检测目标。
func PreserveOnlineFallback(next *OnlineFallback, current OnlineFallback, rawConfig map[string]json.RawMessage) error {
	var submitted map[string]json.RawMessage
	if raw, exists := rawConfig["OnlineFallback"]; exists {
		if err := json.Unmarshal(raw, &submitted); err != nil {
			return fmt.Errorf("联机空房检测配置格式错误: %w", err)
		}
	}
	if _, exists := submitted["enabled"]; !exists {
		if _, exists = submitted["Enabled"]; !exists {
			next.Enabled = current.Enabled
		}
	}
	if _, exists := submitted["timeoutMinutes"]; !exists {
		if _, exists = submitted["TimeoutMinutes"]; !exists {
			next.TimeoutMinutes = current.TimeoutMinutes
		}
	}
	if _, exists := submitted["scriptId"]; !exists {
		if _, exists = submitted["ScriptID"]; !exists {
			next.ScriptID = current.ScriptID
		}
	}
	// 兼容尚未提交房间字段的旧客户端，显式提交零值仍需正常校验。
	if _, exists := submitted["groupId"]; !exists {
		if _, exists = submitted["GroupID"]; !exists {
			next.GroupID = current.GroupID
		}
	}
	// 启用时显式提交零间隔应报错，只有关闭配置可以补充默认值。
	if !next.Enabled {
		*next = NormalizeOnlineFallback(*next)
	}
	return ValidateOnlineFallback(*next)
}
