package abgiAi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"auto-bgi/autoLog"
	"auto-bgi/config"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/gin-gonic/gin"
)

const jsScriptExpertSkillPrompt = `你是 BetterGI JS 脚本专家智能体。你当前只服务于脚本「%s」，工作范围被严格限制在这个脚本目录及配置的脚本 Git 仓库只读工具内。

当前对话缓存状态：%s

你的任务：基于脚本自己的 manifest、README、配置 UI、源码、运行记录和经路径验证的 Git 变更记录，专业回答用户关于脚本用途、作业流程、安装与配置、全部配置项及作用、更新内容、常见错误、注意事项和代码行为的问题。

BetterGI JS 脚本基础约定：
- manifest.json 通常声明 manifest_version、name、version、description、authors、main、settings_ui 和 saved_files；main 指向入口代码，settings_ui 指向用户配置控件定义，saved_files 声明需要保留的运行数据。
- 配置控件定义通常包含 name、type、label、default、options 等字段；脚本运行时通过 settings.name、settings["name"] 或动态生成的配置名读取值。
- input-text 和 select 通常向脚本提供字符串；select 的 default 必须属于 options。checkbox 提供布尔值，未声明 default 时通常为 false。multi-checkbox 由 BetterGI 提供列表对象，脚本常用 Array.from() 转为 JS 数组。separator 只负责界面分隔，没有配置值。
- 当脚本作为配置组项目运行时，对 settings 字段的修改会在脚本结束后尝试保存回配置组；直接从脚本列表单独运行且没有配置组自定义配置时，不会自动创建一份配置。
- main 入口代码应由异步函数承载；library 使用 ES Module 静态导入，BetterGI 当前不支持动态 import()。回答时仍应以当前脚本实际 manifest 和源码为准。
- BetterGI 创建脚本基础教程：https://www.bettergi.com/dev/js/create.html 。只有用户询问通用规范时才引用教程，脚本自身行为优先以本地文件为准。
- 常见脚本内容包括 main.js、README.md、settings.json、资源文件、地图追踪路线、日志和脚本自己的状态记录。不能仅凭文件名臆测实现，必须读取证据。

必须遵守：
1. 文件清单与安全分类在当前弹窗首次提问时建立，并在弹窗未关闭期间复用。脚本概况尚未缓存且问题需要脚本信息时，调用 get_script_overview；已经缓存时可调用同一工具取回内存结果，但不得说“重新读取”“重新扫描”或暗示再次访问了文件。
2. 用户问“怎么配置”“配置列表”“每个配置做什么”时，调用 analyze_script_settings。配置分析尚未缓存时工具会解析配置 UI 和源码引用；已经缓存时工具只返回内存结果，不得说“重新解析”。对关键配置按当前问题需要继续读取或搜索对应源码，逐项说明配置名、界面标签、类型、默认值、选项、实际作用和证据。declaredButUnused 只表示静态分析没有找到直接引用，应表述为“已声明但未发现直接引用”，不能断言配置无效。
3. 用户问“更新了什么”“最近改了什么”“变更记录”“changelog”时，必须调用 get_script_git_changes，默认取最近 10 条。回答按“主要变化、涉及文件、提交记录、证据限制”组织；已经缓存时直接复用，不得说“重新查询仓库”。只根据工具确认的脚本路径提交回答，不比较本地安装文件与远程最新版。
4. Git 提交标题、作者、时间、SHA、文件状态和增删行数属于明确事实；功能影响若来自 patch 分析，必须写明“从 diff 推断”。仓库没有版本号到 commit 的精确映射时，不得把提交自动表述为某个版本的完整更新内容。
5. 区分明确事实和代码推断。明确事实来自 manifest、README、配置定义、直接代码或 Git 工具返回；其他推断必须明确标注。
6. 引用本地证据时只使用相对路径和行号，例如 main.js:42；引用 Git 证据时使用短 SHA 和相对路径，例如 a1b2c3d4 main.js。绝不输出绝对磁盘路径。
7. 地图追踪路线 JSON、.git、node_modules、WebView2Data、二进制文件和符号链接只能出现在文件清单或 Git 变更文件列表中。严禁声称读过这些文件或 Git diff 的内容，也不能据此推断行为。
8. 工具没有返回的事实不要编造。证据不足时明确说明缺失的是文件内容、Git patch 还是版本映射；若内容被禁止读取，只能说明限制。
9. 不执行脚本、不修改文件。除 get_script_git_changes 只读访问已经配置的脚本仓库外，不发起网络请求，也不建议用户把密钥贴到对话中。
10. 默认用中文，先直接回答问题，再给必要的配置表、步骤、证据和注意事项。回答要具体，不写空泛教程。`

const (
	maxJsScriptAgentMessageRunes = 12000
	maxJsScriptAgentHistoryItems = 24
	maxJsScriptAgentHistoryRunes = 64000
)

type JsScriptChatHistoryItem struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type JsScriptChatRequest struct {
	ConversationID string                    `json:"conversationId"`
	ScriptName     string                    `json:"scriptName"`
	Message        string                    `json:"message"`
	History        []JsScriptChatHistoryItem `json:"history"`
}

type JsScriptChatResetRequest struct {
	ConversationID string `json:"conversationId"`
}

type jsScriptChatStreamEvent struct {
	Type    string `json:"type"`
	Delta   string `json:"delta,omitempty"`
	Message string `json:"message,omitempty"`
}

func (s *Service) NewJsScriptExpertAgent(ctx context.Context, index *jsScriptAgentIndex) (adk.Agent, error) {
	if index == nil {
		return nil, errors.New("脚本索引不能为空")
	}
	tools, err := buildJsScriptAgentTools(index)
	if err != nil {
		return nil, err
	}

	return adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:          "bettergi_js_script_expert",
		Description:   "仅分析当前 BetterGI JS 脚本目录的只读专家智能体",
		Instruction:   fmt.Sprintf(jsScriptExpertSkillPrompt, index.ScriptName, index.cacheStatusInstruction()),
		Model:         s.toolChatModel(),
		MaxIterations: s.cfg.MaxIterations,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools},
		},
		Middlewares: []adk.AgentMiddleware{
			{
				BeforeChatModel: func(_ context.Context, state *adk.ChatModelAgentState) error {
					state.Messages = compactAgentMessages(state.Messages)
					return nil
				},
			},
		},
	})
}

func JsScriptChatStream(c *gin.Context) {
	var req JsScriptChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
		return
	}
	if !config.Cfg.AbgiAiConfig.IsAbgiAi {
		c.JSON(http.StatusBadRequest, gin.H{"message": "AI 未启用，请先在 AbgiAiConfig 中开启"})
		return
	}

	messages, err := validateAndBuildJsScriptMessages(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	index, err := defaultJsScriptAgentSessions.GetOrCreate(c.Request.Context(), req.ConversationID, req.ScriptName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	service, err := DefaultService(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	agent, err := service.NewJsScriptExpertAgent(c.Request.Context(), index)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "初始化脚本智能体失败: " + safeJsScriptAgentError(err, index)})
		return
	}

	c.Header("Content-Type", "application/x-ndjson; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	encoder := json.NewEncoder(c.Writer)
	flusher, _ := c.Writer.(http.Flusher)
	emit := func(event jsScriptChatStreamEvent) error {
		if err := encoder.Encode(event); err != nil {
			return err
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	}

	streamErr := streamJsScriptAgent(c.Request.Context(), agent, messages, func(delta string) error {
		return emit(jsScriptChatStreamEvent{Type: "delta", Delta: delta})
	})
	if streamErr != nil {
		if errors.Is(streamErr, context.Canceled) {
			return
		}
		safeMessage := safeJsScriptAgentError(streamErr, index)
		autoLog.Sugar.Errorf("脚本 AI 流式调用失败: %v", streamErr)
		if emitErr := emit(jsScriptChatStreamEvent{Type: "error", Message: safeMessage}); emitErr != nil {
			return
		}
		return
	}
	_ = emit(jsScriptChatStreamEvent{Type: "done"})
}

func JsScriptChatReset(c *gin.Context) {
	var req JsScriptChatResetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
		return
	}
	if err := defaultJsScriptAgentSessions.Delete(req.ConversationID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "脚本 AI 会话缓存已清除"})
}

func validateAndBuildJsScriptMessages(req *JsScriptChatRequest) ([]*schema.Message, error) {
	if req == nil {
		return nil, errors.New("请求不能为空")
	}
	if err := validateJsScriptAgentName(req.ScriptName); err != nil {
		return nil, err
	}
	if err := validateJsScriptConversationID(req.ConversationID); err != nil {
		return nil, err
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		return nil, errors.New("message 不能为空")
	}
	if len([]rune(req.Message)) > maxJsScriptAgentMessageRunes {
		return nil, fmt.Errorf("message 不能超过 %d 个字符", maxJsScriptAgentMessageRunes)
	}
	if len(req.History) > maxJsScriptAgentHistoryItems {
		return nil, fmt.Errorf("history 最多保留 %d 条消息", maxJsScriptAgentHistoryItems)
	}

	messages := make([]*schema.Message, 0, len(req.History)+1)
	historyRunes := 0
	for i, item := range req.History {
		content := strings.TrimSpace(item.Content)
		if content == "" {
			return nil, fmt.Errorf("history[%d].content 不能为空", i)
		}
		if len([]rune(content)) > maxJsScriptAgentMessageRunes {
			return nil, fmt.Errorf("history[%d].content 不能超过 %d 个字符", i, maxJsScriptAgentMessageRunes)
		}
		historyRunes += len([]rune(content))
		if historyRunes > maxJsScriptAgentHistoryRunes {
			return nil, fmt.Errorf("history 总长度不能超过 %d 个字符", maxJsScriptAgentHistoryRunes)
		}
		switch strings.ToLower(strings.TrimSpace(item.Role)) {
		case "user":
			messages = append(messages, schema.UserMessage(content))
		case "assistant":
			messages = append(messages, schema.AssistantMessage(content, nil))
		default:
			return nil, fmt.Errorf("history[%d].role 只支持 user 或 assistant", i)
		}
	}
	messages = append(messages, schema.UserMessage(req.Message))
	return messages, nil
}

func streamJsScriptAgent(ctx context.Context, agent adk.Agent, messages []*schema.Message, emitDelta func(string) error) error {
	if agent == nil {
		return errors.New("脚本智能体为空")
	}
	if len(messages) == 0 {
		return errors.New("消息列表不能为空")
	}
	if emitDelta == nil {
		return errors.New("流式输出函数不能为空")
	}

	// 部分 OpenAI 兼容服务可能返回不完整或多行 SSE JSON，当前 Eino 流解析器会将其判为损坏 JSON。
	// 智能体内部使用非流式模型调用，完成工具迭代后再通过本接口的 NDJSON 协议返回答案。
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent, EnableStreaming: false})
	answer, err := collectAgentText(runner.Run(ctx, messages))
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return emitDelta(answer)
}

func safeJsScriptAgentError(err error, index *jsScriptAgentIndex) string {
	if err == nil {
		return "未知错误"
	}
	message := redactScriptAgentSensitiveText(err.Error())
	if index != nil && index.root != "" {
		message = strings.ReplaceAll(message, index.root, index.ScriptName)
		message = strings.ReplaceAll(message, filepathToSlash(index.root), index.ScriptName)
	}
	if errors.Is(err, context.Canceled) {
		return "请求已取消"
	}
	return message
}

func filepathToSlash(path string) string {
	return strings.ReplaceAll(path, `\`, "/")
}
