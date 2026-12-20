package teamrecommend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Service 编排数据读取、队伍 AI、装备预筛和装备 AI 四个阶段。
type Service struct {
	deps Dependencies
}

// NewService 创建一个只依赖显式适配器的推荐服务。
func NewService(deps Dependencies) *Service {
	return &Service{deps: deps}
}

// Run 执行推荐流程，并通过 progress 回调报告可直接写入 SSE 的进度。
func (service *Service) Run(ctx context.Context, request Request, progress func(Progress)) (Result, *ErrorEvent) {
	if request.TeamCount == 0 {
		request.TeamCount = 3
	}
	if err := validateRequest(request); err != nil {
		return Result{}, &ErrorEvent{Code: "INVALID_REQUEST", Message: err.Error()}
	}
	if service.deps.AI == nil {
		return Result{}, &ErrorEvent{Code: "AI_NOT_CONFIGURED", Message: "AI 未配置，请先配置 AbgiAiConfig.ApiKey"}
	}
	progress(Progress{Stage: "loading", Message: "正在读取角色与装备数据"})
	snapshot, sourceErr := service.loadSnapshot(ctx, request)
	if sourceErr != nil {
		return Result{}, &ErrorEvent{Code: "SOURCE_ERROR", Message: sourceErr.Error()}
	}
	// 在所有数据源进入提示词前补充统一的机制摘要和武器功能标签。
	EnrichSnapshotMechanics(&snapshot)
	if err := validateRequestCharacters(request, snapshot); err != nil {
		return Result{}, &ErrorEvent{Code: "INVALID_REQUEST", Message: err.Error()}
	}
	var resultSnapshotID *int64
	if snapshot.SnapshotID != 0 {
		value := snapshot.SnapshotID
		resultSnapshotID = &value
	}
	result := Result{Source: request.Source, UID: snapshot.UID, SnapshotID: resultSnapshotID, Warnings: append([]string{}, snapshot.Warnings...), Teams: []Team{}}
	progress(Progress{Stage: "prescreen", Message: "正在预筛选武器与圣遗物候选"})
	prescreen := BuildPrescreen(snapshot, request.UnusedOnly && request.Source == "moongazer")
	progress(Progress{Stage: "team_ai", Message: "正在让 AI 分析队伍组合"})
	teamPrompt, err := buildTeamPrompt(request, snapshot)
	if err != nil {
		return Result{}, &ErrorEvent{Code: "AI_ERROR", Message: "生成队伍 AI 请求失败：" + err.Error()}
	}
	teamRaw, err := service.deps.AI.GenerateStructured(ctx, teamSystemPrompt, teamPrompt)
	if err != nil {
		return Result{}, &ErrorEvent{Code: classifyAIError(err), Message: "队伍 AI 调用失败：" + err.Error()}
	}
	var teamResponse teamAIResponse
	if err := unmarshalStructured(teamRaw, &teamResponse); err != nil {
		return Result{}, &ErrorEvent{Code: "AI_OUTPUT_HALLUCINATION", Message: "队伍 AI 返回的 JSON 无法解析：" + err.Error()}
	}
	teams, err := validateTeams(request, snapshot, teamResponse)
	if err != nil {
		return Result{}, &ErrorEvent{Code: "AI_OUTPUT_HALLUCINATION", Message: "队伍 AI 输出校验失败：" + err.Error()}
	}
	result.Teams = teams
	prescreen = RestrictPrescreen(prescreen, result.Teams)
	if request.Source == "mys" {
		progress(Progress{Stage: "validating", Message: "正在完成角色与当前武器校验"})
		return result, nil
	}
	progress(Progress{Stage: "equip_ai", Message: "正在分析武器与圣遗物推荐"})
	equipmentPrompt, err := buildEquipmentPrompt(request, snapshot, teams, prescreen)
	if err != nil {
		result.Warnings = append(result.Warnings, "生成装备 AI 请求失败："+err.Error())
		progress(Progress{Stage: "validating", Message: "正在校验队伍结果"})
		return result, nil
	}
	equipmentRaw, err := service.deps.AI.GenerateStructured(ctx, equipmentSystemPrompt, equipmentPrompt)
	if err != nil {
		result.Warnings = append(result.Warnings, "装备 AI 调用失败，已保留队伍结果："+err.Error())
		progress(Progress{Stage: "validating", Message: "正在校验队伍结果"})
		return result, nil
	}
	var equipmentResponse equipmentAIResponse
	if err := unmarshalStructured(equipmentRaw, &equipmentResponse); err != nil {
		result.Warnings = append(result.Warnings, "装备 AI JSON 无法解析，已保留队伍结果："+err.Error())
		progress(Progress{Stage: "validating", Message: "正在校验队伍结果"})
		return result, nil
	}
	warnings, _ := sanitizeEquipment(request.Source, snapshot, result.Teams, equipmentResponse, prescreen, request.UnusedOnly)
	result.Warnings = append(result.Warnings, warnings...)
	progress(Progress{Stage: "validating", Message: "正在完成角色与装备真实性校验"})
	return result, nil
}

// ReadMoongazerRoster 通过已注入的望月读取器读取指定 UID 的单一快照。
func (service *Service) ReadMoongazerRoster(ctx context.Context, uid string, snapshotID *int64) (Snapshot, error) {
	if service.deps.Moongazer == nil {
		return Snapshot{}, errors.New("望月读取器未配置")
	}
	return service.deps.Moongazer.ReadMoongazer(ctx, strings.TrimSpace(uid), snapshotID)
}

const teamSystemPrompt = "你是原神配队专家，只能基于用户提供的真实角色数据输出严格 JSON。"
const equipmentSystemPrompt = "你是原神装备复核专家，只能基于后端提供的真实候选实例输出严格 JSON。"

// loadSnapshot 严格按 source 选择适配器，不在数据源失败时自动回退。
func (service *Service) loadSnapshot(ctx context.Context, request Request) (Snapshot, error) {
	switch request.Source {
	case "moongazer":
		if service.deps.Moongazer == nil {
			return Snapshot{}, errors.New("望月读取器未配置")
		}
		var snapshotID *int64
		if request.Moongazer.SnapshotID.Set {
			value := request.Moongazer.SnapshotID.Value
			snapshotID = &value
		}
		return service.deps.Moongazer.ReadMoongazer(ctx, strings.TrimSpace(string(request.Moongazer.UID)), snapshotID)
	case "mys":
		if service.deps.Mys == nil {
			return Snapshot{}, errors.New("米游社读取器未配置")
		}
		return service.deps.Mys.ReadMys(ctx, *request.Mys)
	default:
		return Snapshot{}, errors.New("不支持的数据源")
	}
}

// unmarshalStructured 兼容模型偶尔包裹的 Markdown 代码围栏。
func unmarshalStructured(raw string, target any) error {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") {
		lines := strings.Split(raw, "\n")
		if len(lines) >= 3 {
			raw = strings.Join(lines[1:len(lines)-1], "\n")
		}
	}
	if err := json.Unmarshal([]byte(raw), target); err != nil {
		return fmt.Errorf("%w，原始内容不是纯 JSON", err)
	}
	return nil
}

// classifyAIError 保留未配置错误的专门编码，其他错误归入 AI_ERROR。
func classifyAIError(err error) string {
	if err == nil {
		return "AI_ERROR"
	}
	if strings.Contains(err.Error(), "AI 功能未开启") || strings.Contains(strings.ToLower(err.Error()), "apikey") || strings.Contains(err.Error(), "ApiKey") || strings.Contains(err.Error(), "密钥") {
		return "AI_NOT_CONFIGURED"
	}
	return "AI_ERROR"
}
