package abgiAi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"auto-bgi/autoLog"
	"auto-bgi/config"
	openaiModel "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

const (
	defaultSystemPrompt = "你是 ABGI 项目的 AI 助手。回答要准确、直接，优先使用中文。"
	defaultToolPrompt   = `你是 ABGI 项目的工具型助手，拥有多个工具可以调用。请遵循以下原则：

1. **优先使用工具**：涉及战斗策略、日志、脚本等本地数据时，必须先调用工具获取真实内容，不要凭空编造。
2. **自由组合工具**：你可以根据问题复杂度自行决定调用哪些工具、按什么顺序调用、调用几个。例如：
   - 用户问"今天日志怎么样"→ 先调 summarize_today_log 获取概览
   - 用户问"效率最高的路线是哪个，脚本XXX有什么功能"→ 同时/依次调用 summarize_today_log + query_today_log_detail + inspect_js_script_features
   - 用户问"有哪些脚本，帮我看看XXX脚本怎么用"→ 先调 list_js_scripts，再调 inspect_js_script
   - 用户问"有哪些战斗策略"→ 调 list_combat_strategies；如果还想看具体内容，再调 read_combat_strategy
   - 用户问"帮我生成战斗策略 钟离 雷电将军 纳西妲 芙宁娜"→ 直接调 create_combat_strategy
   - 用户问"继续跑一条龙"、"继续一条龙"→ 调 continue_one_dragon_from_marker；用户指定配置名时一并传入，未指定时使用 BGI 当前选中的一条龙配置
3. **先探索再回答**：如果不确定目标名称，先用 list 类工具（list_js_scripts、list_combat_strategies）获取列表，再用具体工具查看详情。
4. **回答基于工具返回**：总结和分析必须基于工具返回的实际数据，不要编造文件内容或日志记录。`
)

var (
	defaultService   *Service
	defaultServiceMu sync.Mutex
	defaultMemory    = newMemoryStore(maxMemoryItems)
)

type ServiceConfig struct {
	Enabled       bool
	APIKey        string
	BaseURL       string
	Model         string
	SystemPrompt  string
	ProjectRoot   string
	MaxIterations int
}

type Service struct {
	cfg       ServiceConfig
	chatModel model.ToolCallingChatModel
	toolModel model.ToolCallingChatModel
}

func LoadConfig() ServiceConfig {
	cfg := ServiceConfig{
		Enabled:       config.Cfg.AbgiAiConfig.IsAbgiAi,
		APIKey:        strings.TrimSpace(config.Cfg.AbgiAiConfig.ApiKey),
		BaseURL:       strings.TrimSpace(config.Cfg.AbgiAiConfig.BaseURL),
		Model:         strings.TrimSpace(config.Cfg.AbgiAiConfig.Model),
		SystemPrompt:  defaultSystemPrompt,
		ProjectRoot:   detectProjectRoot(),
		MaxIterations: 12,
	}

	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}

	return cfg
}

func (c ServiceConfig) Validate() error {
	if strings.TrimSpace(c.APIKey) == "" {
		return errors.New("AI ApiKey 为空，请在 main.json 的 AbgiAiConfig.ApiKey 中配置")
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		return errors.New("AI BaseURL 为空")
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("AI Model 为空")
	}
	if strings.TrimSpace(c.ProjectRoot) == "" {
		return errors.New("AI ProjectRoot 为空")
	}
	if c.MaxIterations <= 0 {
		c.MaxIterations = 12
	}
	return nil
}

func NewService(ctx context.Context) (*Service, error) {
	cfg := LoadConfig()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	cm, err := newOpenAIChatModel(ctx, cfg, false)
	if err != nil {
		return nil, fmt.Errorf("初始化 eino ChatModel 失败: %w", err)
	}

	toolModel := cm
	if requiresDeepSeekToolCompatibilityModel(cfg) {
		compatToolModel, compatErr := newOpenAIChatModel(ctx, cfg, true)
		if compatErr != nil {
			return nil, fmt.Errorf("初始化 DeepSeek 工具兼容模型失败: %w", compatErr)
		}
		toolModel = compatToolModel
	}

	return &Service{
		cfg:       cfg,
		chatModel: cm,
		toolModel: toolModel,
	}, nil
}

func DefaultService(ctx context.Context) (*Service, error) {
	defaultServiceMu.Lock()
	defer defaultServiceMu.Unlock()

	if defaultService != nil {
		return defaultService, nil
	}

	service, err := NewService(ctx)
	if err != nil {
		return nil, err
	}

	defaultService = service
	return defaultService, nil
}

func ReloadDefaultService(ctx context.Context) (*Service, error) {
	defaultServiceMu.Lock()
	defer defaultServiceMu.Unlock()

	service, err := NewService(ctx)
	if err != nil {
		return nil, err
	}

	defaultService = service
	return defaultService, nil
}

func InitAi() {
	if !config.Cfg.AbgiAiConfig.IsAbgiAi {
		autoLog.Sugar.Infof("AI 未开启，跳过初始化")
		return
	}

	_, err := ReloadDefaultService(context.Background())
	if err != nil {
		autoLog.Sugar.Errorf("AI 初始化失败: %v", err)
		return
	}

	autoLog.Sugar.Infof("AI 初始化成功，模型: %s", defaultService.cfg.Model)
}

func Conversation(ask string) (string, error) {
	service, err := DefaultService(context.Background())
	if err != nil {
		return "", err
	}

	return service.Chat(context.Background(), ask)
}

func JsConversation(ask string) (string, error) {
	service, err := DefaultService(context.Background())
	if err != nil {
		return "", err
	}

	return service.ToolChat(context.Background(), ask)
}

func AskByMode(ctx context.Context, mode, ask string) (string, error) {
	service, err := DefaultService(ctx)
	if err != nil {
		return "", err
	}

	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "chat":
		return service.Chat(ctx, ask)
	case "auto":
		return service.AutoChat(ctx, ask)
	case "tool":
		return service.ToolChat(ctx, ask)
	default:
		return "", fmt.Errorf("未知 AI 模式: %s", mode)
	}
}

// AutoChat 根据问题是否需要本地数据自动选择普通聊天或工具智能体，降低用户的模式选择成本。
func (s *Service) AutoChat(ctx context.Context, prompt string) (string, error) {
	if looksLikeToolPrompt(prompt) {
		return s.ToolChat(ctx, prompt)
	}
	return s.Chat(ctx, prompt)
}

// looksLikeToolPrompt 只做保守的关键词判断，涉及文件、日志、运行状态和策略的请求优先读取真实数据。
func looksLikeToolPrompt(prompt string) bool {
	normalized := strings.ToLower(strings.TrimSpace(prompt))
	if normalized == "" {
		return false
	}
	for _, keyword := range []string{
		"日志", "log", "脚本", "策略", "战斗", "配置组", "一条龙", "运行状态", "运行情况", "今天", "昨天",
		"生成", "创建", "读取", "列出", "查看", "诊断", "优化",
	} {
		if strings.Contains(normalized, keyword) {
			return true
		}
	}
	return false
}

func (s *Service) Chat(ctx context.Context, prompt string) (string, error) {
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("prompt 不能为空")
	}

	if handled, ok, err := tryHandleBgiRuntimeStatusPrompt(prompt); ok || err != nil {
		if err == nil && strings.TrimSpace(handled) != "" {
			defaultMemory.AddExchange("chat", prompt, handled)
		}
		return handled, err
	}

	snapshot := defaultMemory.Snapshot("chat")
	msg, err := s.chatModel.Generate(ctx, buildChatMessages(s.cfg.SystemPrompt, snapshot, prompt))
	if err != nil {
		return "", fmt.Errorf("聊天调用失败: %w", err)
	}

	if msg == nil {
		return "", errors.New("聊天返回消息为 nil")
	}

	answer := strings.TrimSpace(msg.Content)

	// 调试日志：如果返回为空，记录完整消息状态
	if answer == "" {
		autoLog.Sugar.Warnf("Chat 返回空内容 - Role: %s, Content长度: %d, ToolCalls数量: %d, ReasoningContent长度: %d",
			msg.Role, len(msg.Content), len(msg.ToolCalls), len(msg.ReasoningContent))
		// 如果有 ReasoningContent，用它作为回答
		if strings.TrimSpace(msg.ReasoningContent) != "" {
			answer = strings.TrimSpace(msg.ReasoningContent)
			autoLog.Sugar.Infof("使用 ReasoningContent 作为回答，长度: %d", len(answer))
		}
	}

	defaultMemory.AddExchange("chat", prompt, answer)
	return answer, nil
}

func (s *Service) ToolChat(ctx context.Context, prompt string) (string, error) {
	if handled, ok, err := tryHandleBgiRuntimeStatusPrompt(prompt); ok || err != nil {
		if err == nil && strings.TrimSpace(handled) != "" {
			defaultMemory.AddExchange("tool", prompt, handled)
		}
		return handled, err
	}

	if handled, ok, err := tryHandleCombatStrategyPrompt(prompt); ok || err != nil {
		if err == nil && strings.TrimSpace(handled) != "" {
			defaultMemory.AddExchange("tool", prompt, handled)
		}
		return handled, err
	}

	snapshot := defaultMemory.Snapshot("tool")
	instruction, messages := buildToolRequestContext(defaultToolPrompt, snapshot, prompt)
	agent, err := s.NewToolAgent(ctx, instruction)
	if err != nil {
		return "", err
	}

	answer, err := runAgentWithMessages(ctx, agent, messages)
	if err != nil {
		return "", err
	}

	defaultMemory.AddExchange("tool", prompt, answer)
	return answer, nil
}

func (s *Service) NewToolAgent(ctx context.Context, systemPrompt string) (adk.Agent, error) {
	tools, err := buildProjectTools(s.cfg.ProjectRoot)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = defaultToolPrompt
	}

	return adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:          "abgi_tool_agent",
		Description:   "ABGI 工具助手，负责聊天、工具调用和项目内文本文件处理",
		Instruction:   systemPrompt,
		Model:         s.toolChatModel(),
		MaxIterations: s.cfg.MaxIterations,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: tools,
			},
		},
		Middlewares: []adk.AgentMiddleware{
			{
				BeforeChatModel: func(_ context.Context, state *adk.ChatModelAgentState) error {
					before := estimateMessageContextRunes(state.Messages)
					state.Messages = compactAgentMessages(state.Messages)
					after := estimateMessageContextRunes(state.Messages)
					if after < before {
						autoLog.Sugar.Warnf("AI 工具上下文已压缩: %d -> %d 字符", before, after)
					}
					return nil
				},
			},
		},
	})
}

func runAgent(ctx context.Context, agent adk.Agent, prompt string) (string, error) {
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("prompt 不能为空")
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: false,
	})

	return collectAgentText(runner.Query(ctx, prompt))
}

func runAgentWithMessages(ctx context.Context, agent adk.Agent, messages []*schema.Message) (string, error) {
	if len(messages) == 0 {
		return "", errors.New("消息列表不能为空")
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: false,
	})

	return collectAgentText(runner.Run(ctx, messages))
}

func collectAgentText(events *adk.AsyncIterator[*adk.AgentEvent]) (string, error) {
	var builder strings.Builder

	for {
		event, ok := events.Next()
		if !ok {
			break
		}
		if event == nil {
			continue
		}
		if event.Err != nil {
			return "", event.Err
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}

		message, err := event.Output.MessageOutput.GetMessage()
		if err != nil {
			return "", err
		}

		if message == nil || message.Role != schema.Assistant {
			continue
		}

		if strings.TrimSpace(message.Content) != "" {
			builder.WriteString(message.Content)
		}
	}

	result := strings.TrimSpace(builder.String())
	if result == "" {
		return "", errors.New("agent 没有返回可读文本")
	}

	return result, nil
}

func detectProjectRoot() string {
	if wd, err := os.Getwd(); err == nil && strings.TrimSpace(wd) != "" {
		return wd
	}
	if strings.TrimSpace(config.Cfg.BetterGIAddress) != "" {
		return config.Cfg.BetterGIAddress
	}
	return "."
}

func (s *Service) toolChatModel() model.ToolCallingChatModel {
	if s.toolModel != nil {
		return s.toolModel
	}
	return s.chatModel
}

func newOpenAIChatModel(ctx context.Context, cfg ServiceConfig, disableDeepSeekThinking bool) (model.ToolCallingChatModel, error) {
	modelCfg := &openaiModel.ChatModelConfig{
		BaseURL: cfg.BaseURL,
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
	}

	if disableDeepSeekThinking && isDeepSeekBaseURL(cfg.BaseURL) {
		modelCfg.ExtraFields = map[string]any{
			"thinking": map[string]any{
				"type": "disabled",
			},
		}
	}

	return openaiModel.NewChatModel(ctx, modelCfg)
}

func requiresDeepSeekToolCompatibilityModel(cfg ServiceConfig) bool {
	if !isDeepSeekBaseURL(cfg.BaseURL) {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(cfg.Model)) {
	case "deepseek-v4-flash", "deepseek-v4-pro", "deepseek-reasoner":
		return true
	default:
		return false
	}
}

func isDeepSeekBaseURL(baseURL string) bool {
	baseURL = strings.ToLower(strings.TrimSpace(baseURL))
	return strings.Contains(baseURL, "api.deepseek.com")
}
