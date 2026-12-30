package abgiAi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"auto-bgi/combatStrategy"
	"github.com/cloudwego/eino/schema"
	"github.com/gin-gonic/gin"
)

// CombatStrategyChatMessage 仅表示待分析的历史来源，不提供 system 或工具指令权限。
type CombatStrategyChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// CombatStrategyChatRequest 汇集只读问答资料，文件名不用于读取主机文件。
type CombatStrategyChatRequest struct {
	Format              string                      `json:"format"`
	Messages            []CombatStrategyChatMessage `json:"messages"`
	StrategyJSON        json.RawMessage             `json:"strategyJson"`
	StrategyText        string                      `json:"strategyText"`
	FileName            string                      `json:"fileName"`
	Scenario            string                      `json:"scenario"`
	SelectedCharacters  []string                    `json:"selectedCharacters"`
	SelectedTeams       [][]string                  `json:"selectedTeams"`
	DataSource          string                      `json:"dataSource"`
	MysSelection        *CombatStrategyMysSelection `json:"mysSelection,omitempty"`
	MoongazerUID        string                      `json:"moongazerUid"`
	Diagnostics         any                         `json:"diagnostics"`
	RuntimeObservations string                      `json:"runtimeObservations"`
}

// CombatStrategyChatFinding 为问答界面保留动作、分支和证据分类。
type CombatStrategyChatFinding struct {
	ActionName     string `json:"actionName"`
	Character      string `json:"character"`
	Branch         string `json:"branch"`
	Priority       int    `json:"priority"`
	Expression     string `json:"expression"`
	Classification string `json:"classification"`
	Reason         string `json:"reason"`
}

// CombatStrategyChatResponse 的 Evidence 始终由服务端赋值，不采信模型伪造的证据。
type CombatStrategyChatResponse struct {
	Reply                string                      `json:"reply"`
	Findings             []CombatStrategyChatFinding `json:"findings"`
	SuggestedInstruction string                      `json:"suggestedInstruction"`
	Warnings             []string                    `json:"warnings"`
	Evidence             any                         `json:"evidence"`
}

// CombatStrategyChatHandler 在共享 90 秒预算内完成静态证据计算和只读模型问答。
func CombatStrategyChatHandler(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	// 总请求另设上限，兼容 JSON 字符串转义后的体积，并约束客户端诊断与日志数据。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2*1024*1024)
	var req CombatStrategyChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		status := http.StatusBadRequest
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			status = http.StatusRequestEntityTooLarge
		}
		writeCombatStrategyError(c, status, combatStrategyErrorRequestInvalid, "策略问答参数错误: "+err.Error())
		return
	}
	warnings, err := prepareCombatStrategyChatRequest(&req)
	if err != nil {
		writeCombatStrategyError(c, http.StatusBadRequest, combatStrategyErrorRequestInvalid, err.Error())
		return
	}
	evidence, characters, evidenceWarnings := buildCombatStrategyChatEvidence(req)
	warnings = append(warnings, evidenceWarnings...)
	panelSummary, panelWarnings := loadCombatStrategyChatPanelSummary(ctx, req, characters)
	warnings = normalizeCombatStrategyWarnings(append(warnings, panelWarnings...))
	if !LoadConfig().Enabled {
		writeCombatStrategyError(c, http.StatusBadRequest, combatStrategyErrorConfig, "AI 未启用，请先在 AbgiAiConfig 中开启")
		return
	}
	service, err := DefaultService(ctx)
	if err != nil || service == nil || service.chatModel == nil {
		message := "策略问答模型未初始化"
		if err != nil {
			message = err.Error()
		}
		writeCombatStrategyError(c, http.StatusServiceUnavailable, combatStrategyErrorConfig, message)
		return
	}
	// 身份只用于本地缓存定位，不把账号标识发给模型；对话仍全部编码为一条数据消息。
	promptReq := req
	promptReq.MysSelection, promptReq.MoongazerUID = nil, ""
	prompt, err := buildCombatStrategyChatPrompt(promptReq, evidence, panelSummary)
	if err != nil {
		writeCombatStrategyError(c, http.StatusBadRequest, combatStrategyErrorRequestInvalid, "组织策略问答资料失败: "+err.Error())
		return
	}
	references := req.StrategyText + string(req.StrategyJSON) + strings.Join(characters, "、")
	for _, message := range req.Messages {
		references += "\n" + message.Content
	}
	message, err := service.chatModel.Generate(ctx, []*schema.Message{
		schema.SystemMessage(combatStrategyChatSystemPrompt + combatStrategyScenarioGuidance(req.Scenario) + combatStrategyModeReferenceHints(references)),
		schema.UserMessage(prompt),
	})
	if err != nil {
		if friendly, retryable := normalizeCombatStrategyBadGatewayError(err); retryable {
			c.Header("Retry-After", "60")
			writeCombatStrategyErrorWithRetry(c, http.StatusBadGateway, combatStrategyErrorBadGateway, friendly, 60)
			return
		}
		if friendly, retryable := normalizeCombatStrategyUpstreamError(err); retryable {
			writeCombatStrategyError(c, http.StatusGatewayTimeout, combatStrategyErrorTimeout, friendly)
			return
		}
		writeCombatStrategyError(c, http.StatusBadGateway, combatStrategyErrorOutputInvalid, "策略问答模型请求失败: "+err.Error())
		return
	}
	answer := ""
	if message != nil {
		answer = strings.TrimSpace(message.Content) // 只返回正式回答，绝不把推理字段当作答复展示。
	}
	response := parseCombatStrategyChatResponse(answer, evidence, warnings)
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": response})
}

// prepareCombatStrategyChatRequest 保留最近八轮，并按 rune 而不是 UTF-8 字节验证对话预算。
func prepareCombatStrategyChatRequest(req *CombatStrategyChatRequest) ([]string, error) {
	warnings := []string{}
	req.Format = strings.ToLower(strings.TrimSpace(req.Format))
	if req.Format != "json" && req.Format != "txt" {
		return nil, errors.New("format 必须是 json 或 txt")
	}
	if len(req.Messages) == 0 || req.Messages[len(req.Messages)-1].Role != "user" {
		return nil, errors.New("messages 不能为空，且最后一条必须是 user")
	}
	if len(req.Messages) > 16 {
		req.Messages = append([]CombatStrategyChatMessage(nil), req.Messages[len(req.Messages)-16:]...)
		warnings = append(warnings, "对话仅保留最近 8 轮（16 条）消息")
	}
	total := 0
	for index, message := range req.Messages {
		if message.Role != "user" && message.Role != "assistant" {
			return nil, fmt.Errorf("messages[%d].role 仅支持 user 或 assistant", index)
		}
		count := utf8.RuneCountInString(message.Content)
		if count > 4000 || strings.TrimSpace(message.Content) == "" {
			return nil, fmt.Errorf("messages[%d].content 不能为空且不能超过 4000 字符", index)
		}
		total += count
	}
	if total > 12000 {
		return nil, errors.New("最近对话消息总量不能超过 12000 字符")
	}
	strategyJSON := strings.TrimSpace(string(req.StrategyJSON))
	if strings.HasPrefix(strategyJSON, `"`) {
		if err := json.Unmarshal(req.StrategyJSON, &strategyJSON); err != nil {
			return nil, fmt.Errorf("strategyJson 字符串解码失败: %w", err)
		}
	}
	if len(strategyJSON) > maxCombatStrategyJSONBytes {
		return nil, errors.New("JSON 策略不能超过 256 KiB")
	}
	limit := maxCombatStrategyTXTBytes
	if req.Format == "json" {
		limit = maxCombatStrategyJSONBytes
	}
	if len(req.StrategyText) > limit {
		return nil, fmt.Errorf("%s 策略正文不能超过 %d KiB", req.Format, limit/1024)
	}
	if len(req.SelectedCharacters) > 32 || len(req.SelectedTeams) > 10 {
		return nil, errors.New("策略问答最多支持 32 名角色或 10 支队伍")
	}
	for _, team := range req.SelectedTeams {
		if len(team) == 0 || len(team) > 4 {
			return nil, errors.New("selectedTeams 每支队伍必须包含 1 至 4 名角色")
		}
	}
	if utf8.RuneCountInString(req.RuntimeObservations) > 16000 {
		return nil, errors.New("runtimeObservations 不能超过 16000 字符")
	}
	if data, err := json.Marshal(req.Diagnostics); err != nil || len(data) > 128*1024 {
		return nil, errors.New("diagnostics 无法编码或超过 128 KiB")
	}
	req.DataSource = strings.ToLower(strings.TrimSpace(req.DataSource))
	if req.DataSource != "" && req.DataSource != "mys" && req.DataSource != "moongazer" {
		return nil, errors.New("dataSource 仅支持 mys 或 moongazer")
	}
	req.Scenario = normalizeCombatStrategyScenario(req.Scenario)
	return warnings, nil
}

// buildCombatStrategyChatEvidence 不规范化或修复用户策略，保证诊断引用的就是提交的原文。
func buildCombatStrategyChatEvidence(req CombatStrategyChatRequest) (map[string]any, []string, []string) {
	evidence := map[string]any{"format": req.Format}
	warnings, characters := []string{}, append([]string{}, req.SelectedCharacters...)
	for _, team := range req.SelectedTeams {
		if len(req.SelectedCharacters) == 0 {
			characters = append(characters, team...)
		}
	}
	if req.Format == "json" {
		raw := strings.TrimSpace(string(req.StrategyJSON))
		if strings.HasPrefix(raw, `"`) {
			_ = json.Unmarshal(req.StrategyJSON, &raw)
		}
		if raw == "" || raw == "null" {
			raw = req.StrategyText
		}
		var doc *JSONCombatStrategyDocument
		parseErr := json.Unmarshal([]byte(raw), &doc)
		if parseErr == nil && doc != nil && len(doc.Actions) > maxCombatStrategyActions {
			parseErr = fmt.Errorf("动作数量超过 %d，跳过静态调度计算", maxCombatStrategyActions)
		}
		if parseErr == nil && doc != nil {
			state := combatStrategy.DiagnosticInitialState{TimeSeconds: 0, InParty: append([]string{}, req.SelectedCharacters...)}
			if len(req.SelectedCharacters) == 0 {
				evidence["partySource"] = "strategy_characters_inferred"
				warnings = append(warnings, "未提供 selectedCharacters，诊断队伍由策略中的角色推断；多队通用策略应选择当前实际队伍后再核对阻塞结论")
			} else {
				evidence["partySource"] = "selectedCharacters"
			}
			diagnostic, err := combatStrategy.AnalyzeInitialScheduling(doc, state)
			if err == nil {
				evidence["initialState"], evidence["scheduling"] = state, diagnostic
				warnings = append(warnings, diagnostic.Warnings...)
			} else {
				parseErr = err
			}
			if len(characters) == 0 {
				for _, action := range doc.Actions {
					characters = append(characters, action.Character)
				}
			}
		} else if parseErr == nil {
			parseErr = errors.New("策略为 null 或缺少对象结构")
		}
		if parseErr != nil {
			warnings = append(warnings, "JSON 策略无法进行确定性首轮调度诊断，已降级为文本分析："+parseErr.Error())
			evidence["analysisMode"] = "text_only"
			evidence["textAnalysisReason"] = parseErr.Error()
		}
	} else {
		warnings = append(warnings, "TXT 不适用 JSON 优先级调度静态诊断")
		evidence["analysisMode"] = "txt_sequence"
		document, err := parseCombatStrategyTXT(req.StrategyText, req.FileName)
		if err != nil {
			warnings = append(warnings, "TXT 摘要提取失败，仅按原文分析："+err.Error())
		} else {
			segments := make([]map[string]any, 0, len(document.Segments))
			for _, segment := range document.Segments {
				segments = append(segments, map[string]any{"lineNumber": segment.LineNumber, "segmentNumber": segment.SegmentNumber, "character": segment.Character, "rounds": segment.Rounds, "commandCount": len(segment.Commands)})
			}
			evidence["txtSummary"] = map[string]any{"characters": document.Characters, "segmentCount": len(segments), "segments": segments}
			warnings = append(warnings, document.Warnings...)
			if len(characters) == 0 {
				characters = append(characters, document.Characters...)
			}
		}
	}
	// 面板查询只使用去重后的标准角色；原文和调度证据不会被别名替换。
	_, aliases := combatStrategyCharacterCatalogWithAliases()
	canonicalCharacters, seen := []string{}, map[string]bool{}
	for _, name := range characters {
		name = strings.TrimSpace(name)
		if canonical, ok := aliases[strings.ToLower(name)]; ok && canonical != name {
			warnings = append(warnings, fmt.Sprintf("面板摘要角色别名「%s」映射为「%s」；原策略证据未改写", name, canonical))
			name = canonical
		}
		if name != "" && !seen[name] {
			seen[name] = true
			canonicalCharacters = append(canonicalCharacters, name)
		}
	}
	warnings = normalizeCombatStrategyWarnings(warnings)
	evidence["warnings"] = warnings
	return evidence, canonicalCharacters, warnings
}

// loadCombatStrategyChatPanelSummary 可选资料缺失不阻断调度问答，显式身份错误则告警且绝不回退。
func loadCombatStrategyChatPanelSummary(ctx context.Context, req CombatStrategyChatRequest, characters []string) (any, []string) {
	summary, warnings := map[string]any{}, []string{}
	selected := selectedCharacterSet(characters)
	cooldowns := []combatStrategy.CombatCooldown{}
	for _, row := range combatStrategy.UniversalCombatCooldowns() {
		if _, ok := selected[row.Name]; ok {
			cooldowns = append(cooldowns, row)
		}
	}
	summary["referenceCooldowns"] = cooldowns
	if combatStrategyHasMysSelection(req.MysSelection) {
		if _, _, err := resolveCombatStrategyMysSelection(req.MysSelection); err != nil {
			return summary, []string{err.Error() + "；本次未加载任何其他账号面板，仅进行策略问答"}
		}
	}
	if len(characters) == 0 || ctx.Err() != nil || req.DataSource == "" && !combatStrategyHasMysSelection(req.MysSelection) && req.MoongazerUID == "" {
		return summary, warnings
	}
	var panel *combatStrategyPanelContext
	var err error
	if req.DataSource == "moongazer" || req.DataSource == "" && req.MoongazerUID != "" && !combatStrategyHasMysSelection(req.MysSelection) {
		panel, err = loadCombatStrategyMoongazerPanelContext(ctx, characters, req.MoongazerUID)
	} else {
		panel, err = loadCombatStrategyMysPanelContext(characters, req.MysSelection)
	}
	if err != nil {
		return summary, []string{"可选面板摘要不可用，不影响纯调度问答：" + err.Error()}
	}
	profiles := []map[string]any{}
	for _, profile := range panel.Profiles {
		item := map[string]any{"name": profile.Name, "level": profile.Level, "constellation": profile.Constellation, "talents": profile.Talents}
		if profile.Weapon != nil {
			item["weapon"] = profile.Weapon.Name
		}
		profiles = append(profiles, item)
	}
	summary["profiles"], summary["dataSource"] = profiles, panel.DataSource
	return summary, warnings
}

// parseCombatStrategyChatResponse 宽容降级非 JSON 回答，但不允许模型覆盖服务端证据或删除告警。
func parseCombatStrategyChatResponse(answer string, evidence any, warnings []string) CombatStrategyChatResponse {
	response := CombatStrategyChatResponse{Findings: []CombatStrategyChatFinding{}, Warnings: []string{}, Evidence: evidence}
	if utf8.RuneCountInString(answer) > maxCombatStrategyModelOutputRunes {
		answer = truncateTextMiddle(answer, 16000)
		warnings = append(warnings, "模型回答超过上限，已按纯文本安全缩短展示")
	} else if raw, err := extractFirstCombatStrategyJSONObject(answer); err == nil {
		var candidate CombatStrategyChatResponse
		if err := json.Unmarshal(raw, &candidate); err == nil && strings.TrimSpace(candidate.Reply) != "" {
			response.Reply = strings.TrimSpace(candidate.Reply)
			response.Findings = append(response.Findings, candidate.Findings...)
			response.SuggestedInstruction = strings.TrimSpace(candidate.SuggestedInstruction)
			response.Warnings = normalizeCombatStrategyWarnings(append(warnings, candidate.Warnings...))
			return response
		}
	}
	response.Reply = strings.TrimSpace(answer)
	if response.Reply == "" {
		response.Reply = "模型未返回可展示的回答，请参考服务端诊断证据，或稍后重试。"
	}
	warnings = append(warnings, "模型未返回约定的 JSON 问答对象，已作为纯文本展示；服务端证据保持不变")
	response.Warnings = normalizeCombatStrategyWarnings(warnings)
	return response
}
