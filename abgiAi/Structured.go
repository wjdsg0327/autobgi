package abgiAi

import (
	"context"
	"errors"
	"strings"
	"time"

	"auto-bgi/config"
	openaiModel "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/schema"
)

// AIClient 提供不读取历史、不注册工具的单次结构化生成能力。
type AIClient struct{}

// NewAIClient 创建队伍推荐使用的轻量 AI 客户端。
func NewAIClient() *AIClient {
	return &AIClient{}
}

// GenerateStructured 直接读取当前全局配置并执行一次纯文本 JSON 生成。
func (client *AIClient) GenerateStructured(ctx context.Context, systemPrompt string, userPrompt string) (string, error) {
	if !config.Cfg.AbgiAiConfig.IsAbgiAi {
		return "", errors.New("AI 功能未开启，请在配置中开启 AbgiAiConfig.IsAbgiAi")
	}
	apiKey := strings.TrimSpace(config.Cfg.AbgiAiConfig.ApiKey)
	if apiKey == "" {
		return "", errors.New("AI ApiKey 为空，请在 main.json 的 AbgiAiConfig.ApiKey 中配置")
	}
	// 为单次结构化生成设置最长等待时间，同时保留调用方主动取消请求的能力。
	requestCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	baseURL := strings.TrimSpace(config.Cfg.AbgiAiConfig.BaseURL)
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	modelName := strings.TrimSpace(config.Cfg.AbgiAiConfig.Model)
	if modelName == "" {
		modelName = "gpt-4o-mini"
	}
	model, err := openaiModel.NewChatModel(requestCtx, &openaiModel.ChatModelConfig{BaseURL: baseURL, APIKey: apiKey, Model: modelName})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = defaultSystemPrompt
	}
	message, err := model.Generate(requestCtx, []*schema.Message{schema.SystemMessage(systemPrompt), schema.UserMessage(userPrompt)})
	if err != nil {
		return "", err
	}
	if message == nil {
		return "", errors.New("结构化 AI 返回消息为空")
	}
	content := strings.TrimSpace(message.Content)
	if content == "" {
		content = strings.TrimSpace(message.ReasoningContent)
	}
	if content == "" {
		return "", errors.New("结构化 AI 返回内容为空")
	}
	return content, nil
}
