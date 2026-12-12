package abgiAi

import (
	"fmt"
	"strings"
	"sync"

	"github.com/cloudwego/eino/schema"
)

const (
	maxMemoryItems                  = 10
	maxMemorySummarySize            = 2400
	maxConversationPromptRunes      = 64 * 1024
	maxAgentContextRunes            = 150000
	maxAgentSystemMessageRunes      = 16000
	maxAgentUserMessageRunes        = 48000
	maxAgentAssistantMessageRunes   = 12000
	maxAgentToolMessageRunes        = 24000
	maxAgentReasoningRunes          = 2000
	maxAgentToolArgumentsRunes      = 8000
	agentContextCompactionNotice    = "较早的工具调用过程已省略，以避免超过模型上下文限制。"
	agentToolArgumentsTruncatedJSON = `{"_truncated":true,"reason":"arguments omitted to limit context"}`
)

type memoryEntry struct {
	User      string
	Assistant string
}

type modeMemory struct {
	Summary string
	Recent  []memoryEntry
}

type memorySnapshot struct {
	Summary string
	Recent  []memoryEntry
}

type memoryStore struct {
	mu    sync.Mutex
	limit int
	modes map[string]*modeMemory
}

// memoryStats 描述当前服务端记忆的轻量统计，供 AI 状态面板展示。
type memoryStats struct {
	TotalExchanges int            `json:"totalExchanges"`
	Modes          map[string]int `json:"modes"`
}

func newMemoryStore(limit int) *memoryStore {
	if limit <= 0 {
		limit = maxMemoryItems
	}
	return &memoryStore{
		limit: limit,
		modes: make(map[string]*modeMemory),
	}
}

func (m *memoryStore) Snapshot(mode string) memorySnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()

	mem := m.ensureMode(mode)
	recent := make([]memoryEntry, len(mem.Recent))
	copy(recent, mem.Recent)

	return memorySnapshot{
		Summary: mem.Summary,
		Recent:  recent,
	}
}

func (m *memoryStore) AddExchange(mode, user, assistant string) {
	user = strings.TrimSpace(user)
	assistant = strings.TrimSpace(assistant)
	if user == "" || assistant == "" {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mem := m.ensureMode(mode)
	mem.Recent = append(mem.Recent, memoryEntry{
		User:      prepareMemoryText(user, 200),
		Assistant: prepareMemoryText(assistant, 400),
	})

	m.compressIfNeeded(mem)
}

// Clear 删除全部会话记忆，让用户点击“新建对话”后真正得到干净上下文。
func (m *memoryStore) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.modes = make(map[string]*modeMemory)
}

// Stats 返回不会暴露对话正文的记忆统计，避免状态接口泄漏用户内容。
func (m *memoryStore) Stats() memoryStats {
	m.mu.Lock()
	defer m.mu.Unlock()

	stats := memoryStats{Modes: make(map[string]int)}
	for mode, memory := range m.modes {
		if memory == nil {
			continue
		}
		count := len(memory.Recent)
		if strings.TrimSpace(memory.Summary) != "" {
			count++
		}
		stats.Modes[mode] = count
		stats.TotalExchanges += count
	}
	return stats
}

func (m *memoryStore) ensureMode(mode string) *modeMemory {
	mode = normalizeMemoryMode(mode)
	mem, ok := m.modes[mode]
	if ok {
		return mem
	}

	mem = &modeMemory{
		Recent: make([]memoryEntry, 0, m.limit),
	}
	m.modes[mode] = mem
	return mem
}

func (m *memoryStore) compressIfNeeded(mem *modeMemory) {
	maxRecent := m.limit
	if strings.TrimSpace(mem.Summary) != "" {
		maxRecent = m.limit - 1
	}
	if maxRecent < 1 {
		maxRecent = 1
	}

	for len(mem.Recent) > maxRecent {
		compressCount := 2
		if len(mem.Recent)-compressCount > maxRecent {
			compressCount = len(mem.Recent) - maxRecent
		}
		if compressCount > len(mem.Recent) {
			compressCount = len(mem.Recent)
		}

		mem.Summary = mergeMemorySummary(mem.Summary, mem.Recent[:compressCount])
		mem.Recent = append([]memoryEntry(nil), mem.Recent[compressCount:]...)

		maxRecent = m.limit - 1
		if maxRecent < 1 {
			maxRecent = 1
		}
	}
}

func mergeMemorySummary(existing string, entries []memoryEntry) string {
	lines := make([]string, 0, len(entries)+1)
	if trimmed := strings.TrimSpace(existing); trimmed != "" {
		lines = append(lines, trimmed)
	}

	for _, entry := range entries {
		lines = append(lines, fmt.Sprintf("- 用户：%s | 助手：%s", shrinkMemoryText(entry.User, 80), shrinkMemoryText(entry.Assistant, 120)))
	}

	summary := strings.Join(lines, "\n")
	if len([]rune(summary)) <= maxMemorySummarySize {
		return summary
	}

	runes := []rune(summary)
	return "...\n" + string(runes[len(runes)-maxMemorySummarySize:])
}

func shrinkMemoryText(text string, limit int) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " / "))
	if limit <= 0 {
		return text
	}

	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "..."
}

func prepareMemoryText(text string, limit int) string {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "```txt", "")
	text = strings.ReplaceAll(text, "```", "")
	return shrinkMemoryText(text, limit)
}

func normalizeMemoryMode(mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		return "chat"
	}
	return mode
}

func buildChatMessages(systemPrompt string, snapshot memorySnapshot, prompt string) []*schema.Message {
	messages := []*schema.Message{
		schema.SystemMessage(systemPrompt),
	}

	if strings.TrimSpace(snapshot.Summary) != "" {
		messages = append(messages, schema.SystemMessage("以下是压缩后的历史记忆，请作为上下文参考：\n"+snapshot.Summary))
	}

	for _, item := range snapshot.Recent {
		if strings.TrimSpace(item.User) != "" {
			messages = append(messages, schema.UserMessage(item.User))
		}
		if strings.TrimSpace(item.Assistant) != "" {
			messages = append(messages, schema.AssistantMessage(item.Assistant, nil))
		}
	}

	messages = append(messages, schema.UserMessage(limitConversationPrompt(prompt)))
	return messages
}

func buildToolRequestContext(basePrompt string, snapshot memorySnapshot, prompt string) (string, []*schema.Message) {
	return basePrompt, buildToolMessages(snapshot, prompt)
}

func buildToolMessages(snapshot memorySnapshot, prompt string) []*schema.Message {
	messages := make([]*schema.Message, 0, len(snapshot.Recent)*2+2)

	if strings.TrimSpace(snapshot.Summary) != "" {
		messages = append(messages, schema.SystemMessage("压缩历史记忆：\n"+snapshot.Summary))
	}

	// 添加历史对话作为真正的对话上下文
	for _, item := range snapshot.Recent {
		if strings.TrimSpace(item.User) != "" {
			messages = append(messages, schema.UserMessage(item.User))
		}
		if strings.TrimSpace(item.Assistant) != "" {
			messages = append(messages, schema.AssistantMessage(item.Assistant, nil))
		}
	}

	// 添加当前用户消息
	messages = append(messages, schema.UserMessage(limitConversationPrompt(prompt)))
	return messages
}

func limitConversationPrompt(prompt string) string {
	return truncateTextMiddle(strings.TrimSpace(prompt), maxConversationPromptRunes)
}

func truncateTextMiddle(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 {
		return ""
	}

	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}

	const marker = "\n...[内容过长，已省略中间部分]...\n"
	markerRunes := []rune(marker)
	if limit <= len(markerRunes)+2 {
		return string(runes[:limit])
	}

	available := limit - len(markerRunes)
	headSize := available * 3 / 4
	tailSize := available - headSize
	return string(runes[:headSize]) + marker + string(runes[len(runes)-tailSize:])
}

func compactAgentMessages(messages []*schema.Message) []*schema.Message {
	sanitized := make([]*schema.Message, 0, len(messages))
	seenSystem := make(map[string]struct{})

	for _, message := range messages {
		if message == nil {
			continue
		}

		cloned := cloneAndLimitAgentMessage(message)
		if cloned.Role == schema.System {
			key := strings.TrimSpace(cloned.Content)
			if _, ok := seenSystem[key]; ok {
				continue
			}
			seenSystem[key] = struct{}{}
		}
		sanitized = append(sanitized, cloned)
	}

	if estimateMessageContextRunes(sanitized) <= maxAgentContextRunes {
		return sanitized
	}

	systemMessages := make([]*schema.Message, 0, 2)
	lastUserIndex := -1
	for index, message := range sanitized {
		switch message.Role {
		case schema.System:
			systemMessages = append(systemMessages, message)
		case schema.User:
			lastUserIndex = index
		}
	}

	compacted := make([]*schema.Message, 0, 10)
	compacted = append(compacted, systemMessages...)
	compacted = append(compacted, schema.SystemMessage(agentContextCompactionNotice))

	startIndex := 0
	if lastUserIndex >= 0 {
		compacted = append(compacted, sanitized[lastUserIndex])
		startIndex = lastUserIndex + 1
	}

	groups := groupAgentMessages(sanitized[startIndex:])
	remaining := maxAgentContextRunes - estimateMessageContextRunes(compacted)
	selected := make([][]*schema.Message, 0, len(groups))
	for index := len(groups) - 1; index >= 0; index-- {
		groupSize := estimateMessageContextRunes(groups[index])
		if groupSize > remaining {
			continue
		}
		selected = append(selected, groups[index])
		remaining -= groupSize
	}

	for index := len(selected) - 1; index >= 0; index-- {
		compacted = append(compacted, selected[index]...)
	}

	return compacted
}

func cloneAndLimitAgentMessage(message *schema.Message) *schema.Message {
	cloned := *message
	cloned.ToolCalls = append([]schema.ToolCall(nil), message.ToolCalls...)

	contentLimit := maxAgentAssistantMessageRunes
	switch message.Role {
	case schema.System:
		contentLimit = maxAgentSystemMessageRunes
	case schema.User:
		contentLimit = maxAgentUserMessageRunes
	case schema.Tool:
		contentLimit = maxAgentToolMessageRunes
	}

	cloned.Content = truncateTextMiddle(message.Content, contentLimit)
	cloned.ReasoningContent = truncateTextMiddle(message.ReasoningContent, maxAgentReasoningRunes)

	for index := range cloned.ToolCalls {
		arguments := cloned.ToolCalls[index].Function.Arguments
		if len([]rune(arguments)) > maxAgentToolArgumentsRunes {
			cloned.ToolCalls[index].Function.Arguments = agentToolArgumentsTruncatedJSON
		}
		cloned.ToolCalls[index].Extra = nil
	}

	return &cloned
}

func groupAgentMessages(messages []*schema.Message) [][]*schema.Message {
	groups := make([][]*schema.Message, 0, len(messages))
	for index := 0; index < len(messages); {
		message := messages[index]
		if message.Role == schema.Assistant && len(message.ToolCalls) > 0 {
			group := []*schema.Message{message}
			index++
			for index < len(messages) && messages[index].Role == schema.Tool {
				group = append(group, messages[index])
				index++
			}
			groups = append(groups, group)
			continue
		}

		groups = append(groups, []*schema.Message{message})
		index++
	}
	return groups
}

func estimateMessageContextRunes(messages []*schema.Message) int {
	total := 0
	for _, message := range messages {
		if message == nil {
			continue
		}
		total += len([]rune(message.Content))
		total += len([]rune(message.ReasoningContent))
		total += len([]rune(message.Name))
		total += len([]rune(message.ToolCallID))
		total += len([]rune(message.ToolName))
		for _, call := range message.ToolCalls {
			total += len([]rune(call.ID))
			total += len([]rune(call.Type))
			total += len([]rune(call.Function.Name))
			total += len([]rune(call.Function.Arguments))
		}
	}
	return total
}
