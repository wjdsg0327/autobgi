package abgiAi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// AiStatusResponse 是前端状态面板使用的安全配置摘要，不返回 ApiKey 等敏感字段。
type AiStatusResponse struct {
	Enabled      bool        `json:"enabled"`
	Configured   bool        `json:"configured"`
	Model        string      `json:"model"`
	BaseURL      string      `json:"baseUrl"`
	Modes        []string    `json:"modes"`
	Capabilities []string    `json:"capabilities"`
	Memory       memoryStats `json:"memory"`
}

// AiStatus 返回 AI 是否启用、当前模型和上下文统计，帮助用户判断问题来自配置还是服务端。
func AiStatus(c *gin.Context) {
	cfg := LoadConfig()
	status := AiStatusResponse{
		Enabled:      cfg.Enabled,
		Configured:   strings.TrimSpace(cfg.APIKey) != "" && strings.TrimSpace(cfg.Model) != "" && strings.TrimSpace(cfg.BaseURL) != "",
		Model:        cfg.Model,
		BaseURL:      cfg.BaseURL,
		Modes:        []string{"chat", "auto", "tool"},
		Capabilities: []string{"普通问答", "运行状态诊断", "日志分析", "脚本查询", "战斗策略生成"},
		Memory:       defaultMemory.Stats(),
	}
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "ok", "data": status})
}

// ClearAiMemory 清空服务端的普通聊天与工具会话记忆，和前端新建对话保持一致。
func ClearAiMemory(c *gin.Context) {
	defaultMemory.Clear()
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "AI 对话记忆已清空"})
}
