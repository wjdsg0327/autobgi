package abgiAi

import (
	"context"
	"errors"
	"strings"
	"time"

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
	cfg := LoadConfig()
	if err := ValidateConfig(cfg, true); err != nil {
		return "", err
	}
	// 为单次结构化生成设置最长等待时间，同时保留调用方主动取消请求的能力。
	requestCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	model, err := NewChatModel(requestCtx, cfg)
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
