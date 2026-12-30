package LogKeyword

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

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
		} else if item.Behavior == runRemoteBGITaskBehavior {
			cfg, err := parseRemoteBGITaskConfig(item.Data)
			if err != nil {
				return nil, fmt.Errorf("第 %d 个团酱一条龙/配置组节点：%w", i+1, err)
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				return nil, fmt.Errorf("第 %d 个团酱一条龙/配置组节点参数无效", i+1)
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

// remoteBGITaskConfig 是远程一条龙和配置组行为持久化的公开参数。
type remoteBGITaskConfig struct {
	ConnectionID string   `json:"connectionId"`
	TaskType     string   `json:"taskType"`
	Name         string   `json:"name,omitempty"`
	Names        []string `json:"names,omitempty"`
}

// decodeRemoteBGITaskFields 先解析对象字段并检查重复键，避免结构体解码丢失重复输入。
func decodeRemoteBGITaskFields(data string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(strings.NewReader(data))
	var fields map[string]json.RawMessage
	if err := decoder.Decode(&fields); err != nil || fields == nil {
		return nil, errors.New("参数必须是 JSON 对象")
	}
	// 只接受一个完整 JSON 对象，拒绝对象后的第二个 JSON 值。
	if decoder.Decode(&struct{}{}) != io.EOF {
		return nil, errors.New("参数只能包含一个 JSON 对象")
	}

	// map 解码会覆盖重复键，因此重新扫描对象键，确保每个键只出现一次。
	keyDecoder := json.NewDecoder(strings.NewReader(data))
	start, err := keyDecoder.Token()
	if err != nil {
		return nil, errors.New("参数必须是 JSON 对象")
	}
	delimiter, ok := start.(json.Delim)
	if !ok || delimiter != '{' {
		return nil, errors.New("参数必须是 JSON 对象")
	}
	seen := make(map[string]struct{}, len(fields))
	for keyDecoder.More() {
		keyToken, err := keyDecoder.Token()
		if err != nil {
			return nil, errors.New("参数对象字段格式错误")
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, errors.New("参数对象字段名格式错误")
		}
		if _, exists := seen[key]; exists {
			return nil, errors.New("参数对象不能包含重复字段")
		}
		seen[key] = struct{}{}
		var value json.RawMessage
		if err := keyDecoder.Decode(&value); err != nil {
			return nil, errors.New("参数对象字段值格式错误")
		}
	}
	if end, err := keyDecoder.Token(); err != nil || end != json.Delim('}') {
		return nil, errors.New("参数对象格式错误")
	}
	return fields, nil
}

// parseRemoteBGITaskConfig 严格解析远程一条龙和配置组参数，禁止日志模板替换。
func parseRemoteBGITaskConfig(data string) (remoteBGITaskConfig, error) {
	var cfg remoteBGITaskConfig
	fields, err := decodeRemoteBGITaskFields(data)
	if err != nil {
		return cfg, errors.New("团酱一条龙/配置组参数必须是包含 connectionId、taskType 和任务名称的 JSON")
	}
	// 只允许协议定义的精确字段名，大小写错误的字段会在结构体解码前被拒绝。
	allowedFields := map[string]struct{}{
		"connectionId": {},
		"taskType":     {},
		"name":         {},
		"names":        {},
	}
	for key := range fields {
		if _, ok := allowedFields[key]; !ok {
			return cfg, errors.New("团酱一条龙/配置组参数包含未知或大小写错误字段")
		}
	}
	// 通过字段是否出现区分省略字段与显式 null，按任务类型拒绝互斥字段。
	_, hasName := fields["name"]
	_, hasNames := fields["names"]
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, errors.New("团酱一条龙/配置组参数必须是包含 connectionId、taskType 和任务名称的 JSON")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return cfg, errors.New("团酱一条龙/配置组参数只能包含一个 JSON 对象")
	}
	cfg.ConnectionID = strings.TrimSpace(cfg.ConnectionID)
	if cfg.ConnectionID == "" || strings.IndexFunc(cfg.ConnectionID, unicode.IsControl) >= 0 {
		return cfg, errors.New("团酱节点 ID 不能为空或包含控制字符")
	}
	if strings.Contains(cfg.ConnectionID, "{{") || strings.Contains(cfg.ConnectionID, "}}") {
		return cfg, errors.New("团酱一条龙/配置组参数不支持日志模板")
	}
	switch cfg.TaskType {
	case "one_long":
		if hasNames {
			return cfg, errors.New("一条龙模式不能提供 names")
		}
		cfg.Name = strings.TrimSpace(cfg.Name)
		if cfg.Name == "" {
			return cfg, errors.New("一条龙名称不能为空")
		}
		if len([]rune(cfg.Name)) > 512 || strings.IndexFunc(cfg.Name, unicode.IsControl) >= 0 {
			return cfg, errors.New("一条龙名称长度或字符格式错误")
		}
		if strings.Contains(cfg.Name, "{{") || strings.Contains(cfg.Name, "}}") {
			return cfg, errors.New("一条龙名称不支持日志模板")
		}
	case "script_groups":
		if hasName {
			return cfg, errors.New("配置组模式不能提供 name")
		}
		seen := make(map[string]struct{}, len(cfg.Names))
		normalizedNames := make([]string, 0, len(cfg.Names))
		for _, value := range cfg.Names {
			if strings.Contains(value, "{{") || strings.Contains(value, "}}") {
				return cfg, errors.New("配置组名称不支持日志模板")
			}
			value = strings.TrimSpace(value)
			if value == "" || len([]rune(value)) > 512 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
				return cfg, errors.New("配置组名称长度或字符格式错误")
			}
			if _, ok := seen[value]; ok {
				continue
			}
			seen[value] = struct{}{}
			normalizedNames = append(normalizedNames, value)
		}
		if len(normalizedNames) == 0 || len(normalizedNames) > 100 {
			return cfg, errors.New("配置组名称必须去重后包含 1 到 100 项")
		}
		cfg.Name = ""
		cfg.Names = normalizedNames
	default:
		return cfg, errors.New("团酱一条龙/配置组 taskType 无效")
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
