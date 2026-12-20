package abgiAi

import (
	"context"
	"errors"
	"strings"

	"auto-bgi/config"
	openaiModel "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
)

// LoadConfig 读取一次全局配置并生成 AI 服务使用的不可变快照。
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

	// 保持旧配置的默认值，避免调用方必须为兼容 OpenAI 的服务填写可选字段。
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}
	return cfg
}

// ValidateConfig 校验配置快照；requireEnabled 为 true 时同时校验 AI 总开关。
func ValidateConfig(cfg ServiceConfig, requireEnabled bool) error {
	if requireEnabled && !cfg.Enabled {
		return errors.New("AI 功能未开启，请在配置中开启 AbgiAiConfig.IsAbgiAi")
	}
	if strings.TrimSpace(cfg.APIKey) == "" {
		return errors.New("AI ApiKey 为空，请在 main.json 的 AbgiAiConfig.ApiKey 中配置")
	}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return errors.New("AI BaseURL 为空")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return errors.New("AI Model 为空")
	}
	if strings.TrimSpace(cfg.ProjectRoot) == "" {
		return errors.New("AI ProjectRoot 为空")
	}
	return nil
}

// Validate 保留 ServiceConfig 原有的调用方式。
func (c ServiceConfig) Validate() error {
	return ValidateConfig(c, false)
}

// ChatModelOption 修改 OpenAI 兼容 ChatModel 的构造参数。
type ChatModelOption func(*openaiModel.ChatModelConfig)

// WithThinkingDisabled 创建关闭 DeepSeek thinking 的模型配置选项。
func WithThinkingDisabled() ChatModelOption {
	return func(cfg *openaiModel.ChatModelConfig) {
		cfg.ExtraFields = map[string]any{
			"thinking": map[string]any{
				"type": "disabled",
			},
		}
	}
}

// NewChatModel 统一创建 OpenAI 兼容的工具调用模型。
func NewChatModel(ctx context.Context, cfg ServiceConfig, opts ...ChatModelOption) (model.ToolCallingChatModel, error) {
	modelCfg := &openaiModel.ChatModelConfig{
		BaseURL: cfg.BaseURL,
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
	}
	for _, option := range opts {
		if option != nil {
			option(modelCfg)
		}
	}
	return openaiModel.NewChatModel(ctx, modelCfg)
}

// requiresDeepSeekToolCompatibilityModel 判断是否需要关闭 thinking 的兼容模型。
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

// isDeepSeekBaseURL 识别 DeepSeek OpenAI 兼容接口。
func isDeepSeekBaseURL(baseURL string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(baseURL)), "api.deepseek.com")
}
