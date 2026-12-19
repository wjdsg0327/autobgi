package LogKeyword

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"auto-bgi/abgiAi/monitor"
	"auto-bgi/models"
)

// monitorActionInput 仅用于接收本次修改，公开配置和明文 Key 分别处理。
type monitorActionInput struct {
	monitor.Config
	APIKey string `json:"apiKey"`
}

// RunAIMonitorFunc 默认使用与值班表共用桌面锁的同步巡检入口。
var RunAIMonitorFunc = monitor.RunForLog

// parseMonitorConfig 解析只包含公开字段的节点配置，拒绝日志模板和夹带的凭据。
func parseMonitorConfig(data string) (monitor.Config, error) {
	var cfg monitor.Config
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.DisallowUnknownFields()
	if !json.Valid([]byte(data)) || decoder.Decode(&cfg) != nil {
		return cfg, errors.New("AI 监控参数只能包含 API 地址、模型和思考模式")
	}
	return normalizeMonitorConfig(cfg)
}

// 模型端点使用已保存的具体值，不能通过触发日志替换。
func normalizeMonitorConfig(cfg monitor.Config) (monitor.Config, error) {
	for _, value := range []string{cfg.BaseURL, cfg.Model, cfg.ThinkingMode} {
		if strings.Contains(value, "{{") || strings.Contains(value, "}}") {
			return monitor.Config{}, errors.New("AI 监控配置不支持日志模板")
		}
	}
	return cfg.Normalize()
}

// prepareRuleActions 新建动作列表时只按本规则旧节点的 ID 恢复凭据，排序独立于身份。
func prepareRuleActions(ruleID uint, req ruleUpsertRequest, previous []models.LogAutomationAction) ([]models.LogAutomationAction, error) {
	byID := make(map[uint]models.LogAutomationAction, len(previous))
	for _, action := range previous {
		byID[action.ID] = action
	}
	actions := make([]models.LogAutomationAction, 0, len(req.Actions))
	for i, item := range req.Actions {
		action := models.LogAutomationAction{RuleID: ruleID, Sort: i + 1, Behavior: item.Behavior, Data: item.Data}
		if item.Behavior == runRemoteManagedScriptBehavior {
			cfg, err := parseRemoteManagedScriptConfig(item.Data)
			if err != nil {
				return nil, fmt.Errorf("第 %d 个远程凯瑟琳工坊脚本节点：%w", i+1, err)
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				return nil, fmt.Errorf("第 %d 个远程凯瑟琳工坊脚本节点参数无效", i+1)
			}
			action.Data = string(data)
		} else if item.Behavior == aiMonitorBehavior {
			old, found := byID[item.ID]
			// 拒绝旧编辑窗口或重复传入的 ID，防止凭据串用或在停用规则中被意外清空。
			if ruleID != 0 && item.ID != 0 && !found {
				return nil, fmt.Errorf("第 %d 个 AI 监控节点已变更或重复，请刷新后重新编辑", i+1)
			}
			delete(byID, item.ID)
			if err := configureMonitorAction(&action, item, old, req.Enabled); err != nil {
				return nil, fmt.Errorf("第 %d 个 AI 监控节点：%w", i+1, err)
			}
		} else if item.AIMonitor != nil {
			return nil, fmt.Errorf("第 %d 个节点只有选择 AI 监控时才能提交模型设置", i+1)
		}
		actions = append(actions, action)
	}
	return actions, nil
}

// remoteManagedScriptConfig 是远程工坊行为持久化的公开参数。
type remoteManagedScriptConfig struct {
	ConnectionID string `json:"connectionId"`
	ScriptName   string `json:"scriptName"`
}

// parseRemoteManagedScriptConfig 严格解析远程工坊节点参数，禁止日志模板替换。
func parseRemoteManagedScriptConfig(data string) (remoteManagedScriptConfig, error) {
	var cfg remoteManagedScriptConfig
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, errors.New("远程凯瑟琳工坊脚本参数必须是包含 connectionId 和 scriptName 的 JSON")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return cfg, errors.New("远程凯瑟琳工坊脚本参数只能包含一个 JSON 对象")
	}
	cfg.ConnectionID = strings.TrimSpace(cfg.ConnectionID)
	cfg.ScriptName = strings.TrimSpace(cfg.ScriptName)
	if cfg.ConnectionID == "" {
		return cfg, errors.New("团酱节点 ID 不能为空")
	}
	if cfg.ScriptName == "" {
		return cfg, errors.New("脚本昵称不能为空")
	}
	if strings.Contains(cfg.ConnectionID, "{{") || strings.Contains(cfg.ConnectionID, "}}") || strings.Contains(cfg.ScriptName, "{{") || strings.Contains(cfg.ScriptName, "}}") {
		return cfg, errors.New("远程凯瑟琳工坊脚本参数不支持日志模板")
	}
	return cfg, nil
}

// configureMonitorAction 保证公开参数始终重新序列化，明文只交给 DPAPI。
func configureMonitorAction(action *models.LogAutomationAction, item ruleActionRequest, old models.LogAutomationAction, enabled bool) error {
	var cfg monitor.Config
	var key string
	var err error
	if item.AIMonitor != nil {
		cfg, err = normalizeMonitorConfig(item.AIMonitor.Config)
		key = strings.TrimSpace(item.AIMonitor.APIKey)
	} else {
		// 导入和启停请求可以只提交此前导出的公开参数。
		cfg, err = parseMonitorConfig(item.Data)
	}
	if err != nil {
		return err
	}
	switch {
	case key != "":
		// 拒绝不适合 HTTP 请求头的字符，报错始终省略凭据内容。
		if len(key) > 8192 || strings.IndexFunc(key, func(r rune) bool { return r < 0x21 || r == 0x7f }) >= 0 {
			return errors.New("API Key 过长或含无效字符")
		}
		action.MonitorKeyCipher, err = monitor.ProtectKey(key)
		if err != nil {
			return errors.New("保护 AI 监控 Key 失败，请检查当前 Windows 用户权限")
		}
	case old.Behavior == aiMonitorBehavior && old.MonitorKeyCipher != "":
		oldCfg, err := parseMonitorConfig(old.Data)
		if err != nil || oldCfg.BaseURL != cfg.BaseURL {
			return errors.New("更换 API 地址时需要填写新的 API Key")
		}
		action.MonitorKeyCipher = old.MonitorKeyCipher
	case enabled:
		return errors.New("启用规则前请填写此节点的 API Key")
	}
	// 公开结构只有字符串字段，序列化后可直接用于列表回显和导出。
	publicData, err := json.Marshal(cfg)
	action.Data = string(publicData)
	return err
}

// executeMonitorAction 等待本轮巡检完成，仅在确认正常或补救成功时放行后续节点。
func executeMonitorAction(ctx context.Context, action models.LogAutomationAction) (string, error) {
	cfg, err := parseMonitorConfig(action.Data)
	if err != nil {
		return "", err
	}
	if action.MonitorKeyCipher == "" {
		return "", errors.New("AI 监控 Key 未配置，请编辑日志规则并保存")
	}
	// 支持原有同步调用者；后台规则传入可取消的运行上下文。
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	outcome, err := RunAIMonitorFunc(ctx, cfg, action.MonitorKeyCipher)
	if err != nil {
		return string(outcome), err
	}
	switch outcome {
	case monitor.OutcomeNormal, monitor.OutcomeRecovered:
		return string(outcome), nil
	case monitor.OutcomeSkipped:
		return string(outcome), errors.New("已有 AI 监控正在运行，已跳过本次规则")
	default:
		return string(outcome), errors.New("AI 监控未确认原神已恢复正常，本次规则已停止")
	}
}
