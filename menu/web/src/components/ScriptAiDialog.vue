<template>
  <Teleport to="body">
    <Transition name="script-ai-fade">
      <div
        v-if="open"
        class="script-ai-mask"
        role="presentation"
        @mousedown.self="closeDialog"
      >
        <section
          ref="dialogPanelRef"
          class="script-ai-panel"
          role="dialog"
          aria-modal="true"
          aria-labelledby="script-ai-title"
        >
          <header class="script-ai-header">
            <div class="script-ai-heading">
              <span class="agent-mark" aria-hidden="true"><RobotOutlined /></span>
              <div class="heading-copy">
                <h2 id="script-ai-title">脚本 AI</h2>
                <p :title="scriptName">{{ activeTitle }}</p>
              </div>
            </div>

            <div class="header-actions">
              <button
                class="tool-button"
                type="button"
                title="清空对话"
                aria-label="清空对话"
                :disabled="currentMessages.length === 0"
                @click="clearConversation"
              >
                <DeleteOutlined />
              </button>
              <button class="tool-button" type="button" title="关闭" aria-label="关闭" @click="closeDialog">
                <CloseOutlined />
              </button>
            </div>
          </header>

          <nav class="quick-prompts" aria-label="快捷问题">
            <button
              v-for="prompt in quickPrompts"
              :key="prompt"
              type="button"
              :disabled="isStreaming"
              @click="askQuickPrompt(prompt)"
            >
              {{ prompt }}
            </button>
          </nav>

          <div ref="messageListRef" class="message-list" role="log" aria-live="polite" aria-relevant="additions text">
            <div v-if="currentMessages.length === 0" class="empty-conversation">
              <span class="empty-agent-icon" aria-hidden="true"><RobotOutlined /></span>
              <strong>已就绪</strong>
              <span>{{ activeTitle }}</span>
            </div>

            <article
              v-for="item in currentMessages"
              :key="item.id"
              class="message-row"
              :class="`message-${item.role}`"
            >
              <div v-if="item.role === 'assistant'" class="message-avatar" aria-hidden="true">
                <RobotOutlined />
              </div>

              <div class="message-content">
                <div class="message-meta">
                  <span>{{ item.role === 'assistant' ? '脚本 AI' : '你' }}</span>
                  <time>{{ item.time }}</time>
                </div>

                <div class="message-bubble" :class="{ 'has-error': item.status === 'error' }">
                  <div
                    v-if="item.role === 'assistant' && item.content"
                    class="markdown-body"
                    v-html="renderMarkdown(item.content)"
                  ></div>
                  <p v-else class="plain-message">{{ item.content }}</p>

                  <span v-if="item.streaming && !item.content" class="thinking-indicator">
                    <LoadingOutlined spin />
                    正在分析脚本
                  </span>
                </div>

                <div v-if="item.role === 'assistant' && item.content" class="message-actions">
                  <button
                    type="button"
                    :title="copiedMessageId === item.id ? '已复制' : '复制回答'"
                    :aria-label="copiedMessageId === item.id ? '已复制' : '复制回答'"
                    :disabled="item.streaming"
                    @click="copyMessage(item)"
                  >
                    <CheckOutlined v-if="copiedMessageId === item.id" />
                    <CopyOutlined v-else />
                  </button>
                  <span v-if="item.status === 'stopped'">已停止</span>
                </div>
              </div>
            </article>
          </div>

          <footer class="script-ai-composer">
            <textarea
              ref="composerRef"
              v-model="draft"
              rows="1"
              :maxlength="MAX_MESSAGE_LENGTH"
              :disabled="isStreaming"
              :placeholder="isStreaming ? '正在分析当前问题...' : '询问脚本用途、配置或代码逻辑'"
              aria-label="向脚本 AI 提问"
              @keydown.enter.exact="handleComposerEnter"
            ></textarea>

            <button
              v-if="isStreaming"
              class="composer-button stop-button"
              type="button"
              title="停止生成"
              aria-label="停止生成"
              @click="stopStreaming"
            >
              <StopOutlined />
            </button>
            <button
              v-else
              class="composer-button send-button"
              type="button"
              title="发送"
              aria-label="发送"
              :disabled="!draft.trim() || !scriptName"
              @click="sendMessage"
            >
              <SendOutlined />
            </button>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import {
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  DeleteOutlined,
  LoadingOutlined,
  RobotOutlined,
  SendOutlined,
  StopOutlined
} from '@ant-design/icons-vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'

const props = defineProps({
  open: {
    type: Boolean,
    default: false
  },
  scriptName: {
    type: String,
    default: ''
  },
  displayName: {
    type: String,
    default: ''
  }
})

const emit = defineEmits(['close'])

const quickPrompts = [
  '这个脚本是做什么的？',
  '这个脚本怎么配置？',
  '列出全部配置及每项作用',
  '常见问题和注意事项有哪些？',
    "这个脚本最近更新了什么"
]

const MAX_HISTORY_MESSAGES = 24
const MAX_MESSAGE_LENGTH = 12000
const MAX_HISTORY_LENGTH = 60000

// 对话只保存在当前页面组件内，并按脚本文件夹名隔离。
const conversations = reactive(new Map())
const draft = ref('')
const isStreaming = ref(false)
const dialogPanelRef = ref(null)
const messageListRef = ref(null)
const composerRef = ref(null)
const activeController = shallowRef(null)
const copiedMessageId = ref('')
const activeConversationId = ref('')
const activeConversationScriptName = ref('')
let messageSequence = 0
let previousBodyOverflow = ''

const activeTitle = computed(() => props.displayName || props.scriptName || '当前脚本')

const ensureConversation = (scriptName) => {
  if (!scriptName) return []
  if (!conversations.has(scriptName)) conversations.set(scriptName, [])
  return conversations.get(scriptName)
}

const currentMessages = computed(() => conversations.get(props.scriptName) || [])

const formatTime = () => new Date().toLocaleTimeString('zh-CN', {
  hour: '2-digit',
  minute: '2-digit'
})

const createMessage = (role, content, extra = {}) => reactive({
  id: `${role}-${Date.now()}-${messageSequence++}`,
  role,
  content,
  time: formatTime(),
  streaming: false,
  status: 'done',
  historyEligible: false,
  ...extra
})

const limitHistoryContent = (content) => Array.from(String(content || ''))
  .slice(0, MAX_MESSAGE_LENGTH)
  .join('')

const buildRequestHistory = (conversation) => {
  const eligible = conversation
    .filter(item => item.historyEligible && (item.role === 'user' || item.role === 'assistant') && item.content)
    .slice(-MAX_HISTORY_MESSAGES)
    .map(item => ({ role: item.role, content: limitHistoryContent(item.content) }))

  const history = []
  let length = 0
  for (let index = eligible.length - 1; index >= 0; index -= 1) {
    const item = eligible[index]
    const itemLength = Array.from(item.content).length
    if (length + itemLength > MAX_HISTORY_LENGTH) break
    length += itemLength
    history.unshift(item)
  }
  return history
}

const renderMarkdown = (content) => {
  const raw = typeof content === 'string' ? content : ''
  try {
    return DOMPurify.sanitize(marked.parse(raw, { gfm: true, breaks: true }))
  } catch {
    return DOMPurify.sanitize(raw.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/\n/g, '<br>'))
  }
}

const scrollToBottom = async () => {
  await nextTick()
  const element = messageListRef.value
  if (element) element.scrollTop = element.scrollHeight
}

const focusComposer = () => {
  nextTick(() => composerRef.value?.focus())
}

const stopStreaming = () => {
  activeController.value?.abort()
}

const createConversationId = () => {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID()
  const randomPart = Math.random().toString(36).slice(2)
  return `script-ai-${Date.now().toString(36)}-${randomPart}`
}

const ensureConversationId = (scriptName) => {
  if (activeConversationId.value && activeConversationScriptName.value === scriptName) {
    return activeConversationId.value
  }
  activeConversationId.value = createConversationId()
  activeConversationScriptName.value = scriptName
  return activeConversationId.value
}

const resetConversationCache = () => {
  const conversationId = activeConversationId.value
  if (!conversationId) return Promise.resolve()

  activeConversationId.value = ''
  activeConversationScriptName.value = ''
  const token = localStorage.getItem('aBgiToken') || ''
  const headers = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = token

  return fetch('/api/ai/js-script/chat/reset', {
    method: 'POST',
    headers,
    body: JSON.stringify({ conversationId }),
    keepalive: true
  }).catch(() => undefined)
}

const closeDialog = () => {
  stopStreaming()
  void resetConversationCache()
  emit('close')
}

const clearConversation = () => {
  if (currentMessages.value.length === 0) return
  if (!window.confirm(`确认清空「${activeTitle.value}」的当前对话吗？`)) return
  stopStreaming()
  void resetConversationCache()
  currentMessages.value.splice(0)
  copiedMessageId.value = ''
  draft.value = ''
  focusComposer()
}

const copyMessage = async (item) => {
  const content = String(item?.content || '').trim()
  if (!content) return

  try {
    await navigator.clipboard.writeText(content)
  } catch {
    const textarea = document.createElement('textarea')
    textarea.value = content
    textarea.style.position = 'fixed'
    textarea.style.opacity = '0'
    document.body.appendChild(textarea)
    textarea.select()
    document.execCommand('copy')
    textarea.remove()
  }

  copiedMessageId.value = item.id
  window.setTimeout(() => {
    if (copiedMessageId.value === item.id) copiedMessageId.value = ''
  }, 1500)
}

const eventErrorMessage = (event) => {
  const value = event?.message ?? event?.error ?? event?.data?.message ?? event?.data?.error
  if (typeof value === 'string') return value
  if (value) {
    try {
      return JSON.stringify(value)
    } catch {
      return String(value)
    }
  }
  return '脚本 AI 返回错误'
}

const applyStreamEvent = (event, assistantMessage) => {
  const eventType = event?.type || event?.event
  if (eventType === 'delta') {
    const delta = event?.delta ?? event?.content ?? (typeof event?.data === 'string' ? event.data : event?.data?.delta ?? event?.data?.content)
    if (delta !== undefined && delta !== null) assistantMessage.content += String(delta)
    return false
  }
  if (eventType === 'error') throw new Error(eventErrorMessage(event))
  return eventType === 'done'
}

const parseStreamLine = (line, assistantMessage) => {
  const normalized = line.trim().replace(/^\uFEFF/, '')
  if (!normalized) return false
  try {
    return applyStreamEvent(JSON.parse(normalized), assistantMessage)
  } catch (error) {
    if (error instanceof SyntaxError) throw new Error('AI 流式响应格式异常')
    throw error
  }
}

const readNdjsonStream = async (response, assistantMessage) => {
  const reader = response.body?.getReader()
  if (!reader) throw new Error('当前浏览器不支持流式读取')

  const decoder = new TextDecoder('utf-8')
  let buffer = ''
  let receivedDone = false

  while (true) {
    const { done, value } = await reader.read()
    if (done) break

    buffer += decoder.decode(value, { stream: true })
    const lines = buffer.split(/\r?\n/)
    buffer = lines.pop() || ''

    for (const line of lines) {
      if (parseStreamLine(line, assistantMessage)) receivedDone = true
    }
    scrollToBottom()
  }

  buffer += decoder.decode()
  if (buffer.trim() && parseStreamLine(buffer, assistantMessage)) receivedDone = true
  if (!receivedDone) throw new Error('AI 响应提前结束')
}

const responseErrorMessage = async (response) => {
  const body = await response.text()
  if (!body) return `请求失败（HTTP ${response.status}）`
  try {
    const parsed = JSON.parse(body)
    return parsed.message || parsed.error || body
  } catch {
    return body
  }
}

const sendMessage = async () => {
  const content = draft.value.trim()
  const scriptName = props.scriptName
  if (!content || !scriptName || isStreaming.value) return

  const conversation = ensureConversation(scriptName)
  const conversationId = ensureConversationId(scriptName)
  const history = buildRequestHistory(conversation)

  const userMessage = createMessage('user', content)
  const assistantMessage = createMessage('assistant', '', {
    streaming: true,
    status: 'streaming'
  })
  conversation.push(userMessage, assistantMessage)

  draft.value = ''
  isStreaming.value = true
  const controller = new AbortController()
  activeController.value = controller
  scrollToBottom()

  try {
    const token = localStorage.getItem('aBgiToken') || ''
    const headers = { 'Content-Type': 'application/json' }
    if (token) headers.Authorization = token
    const response = await fetch('/api/ai/js-script/chat/stream', {
      method: 'POST',
      headers,
      body: JSON.stringify({
        conversationId,
        scriptName,
        message: content,
        history
      }),
      signal: controller.signal
    })

    if (!response.ok) throw new Error(await responseErrorMessage(response))
    await readNdjsonStream(response, assistantMessage)
    if (!assistantMessage.content.trim()) throw new Error('脚本 AI 未返回回答')

    userMessage.historyEligible = true
    assistantMessage.historyEligible = true
    assistantMessage.status = 'done'
  } catch (error) {
    if (error?.name === 'AbortError') {
      assistantMessage.status = 'stopped'
      if (!assistantMessage.content.trim()) assistantMessage.content = '本次生成已停止。'
    } else {
      assistantMessage.status = 'error'
      const errorText = error?.message || '未知错误'
      assistantMessage.content = assistantMessage.content.trim()
        ? `${assistantMessage.content}\n\n> 请求中断：${errorText}`
        : `请求失败：${errorText}`
    }
  } finally {
    assistantMessage.streaming = false
    if (activeController.value === controller) {
      activeController.value = null
      isStreaming.value = false
    }
    scrollToBottom()
    if (props.open) focusComposer()
  }
}

const askQuickPrompt = (prompt) => {
  if (isStreaming.value) return
  draft.value = prompt
  sendMessage()
}

const handleComposerEnter = (event) => {
  if (event.isComposing) return
  event.preventDefault()
  sendMessage()
}

const handleKeydown = (event) => {
  if (!props.open) return
  if (event.key === 'Escape') {
    closeDialog()
    return
  }
  if (event.key !== 'Tab') return

  const focusable = Array.from(dialogPanelRef.value?.querySelectorAll(
    'button:not([disabled]), textarea:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])'
  ) || [])
  if (focusable.length === 0) return

  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  const activeElement = document.activeElement
  if (!dialogPanelRef.value?.contains(activeElement)) {
    event.preventDefault()
    const nextTarget = event.shiftKey ? last : first
    nextTarget.focus()
  } else if (event.shiftKey && activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

watch(() => props.scriptName, (scriptName, previousName) => {
  if (previousName && previousName !== scriptName) {
    stopStreaming()
    void resetConversationCache()
  }
  ensureConversation(scriptName)
  draft.value = ''
  copiedMessageId.value = ''
  if (props.open) {
    scrollToBottom()
    focusComposer()
  }
}, { immediate: true })

watch(() => props.open, (open) => {
  if (open) {
    previousBodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    scrollToBottom()
    focusComposer()
  } else {
    stopStreaming()
    void resetConversationCache()
    document.body.style.overflow = previousBodyOverflow
  }
})

onMounted(() => window.addEventListener('keydown', handleKeydown))
onUnmounted(() => {
  stopStreaming()
  void resetConversationCache()
  document.body.style.overflow = previousBodyOverflow
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.script-ai-mask {
  position: fixed;
  inset: 0;
  z-index: 1300;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(45, 48, 56, 0.48);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
}

.script-ai-panel {
  width: min(920px, calc(100vw - 32px));
  height: min(760px, calc(100dvh - 32px));
  min-height: min(520px, calc(100dvh - 32px));
  overflow: hidden;
  display: grid;
  grid-template-rows: auto auto minmax(0, 1fr) auto;
  background: #f7f9fb;
  border: 1px solid rgba(255, 255, 255, 0.92);
  border-radius: 22px;
  box-shadow: 0 24px 72px rgba(37, 45, 57, 0.28), 0 0 0 5px rgba(255, 255, 255, 0.42);
  color: #3f4650;
  font-family: "Varela Round", "PingFang SC", "Microsoft YaHei", sans-serif;
}

.script-ai-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 18px;
  background: #ffffff;
  border-bottom: 1px solid #e8edf1;
}

.script-ai-heading {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 12px;
}

.agent-mark {
  flex: none;
  width: 42px;
  height: 42px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 12px;
  background: #e7f8fb;
  border: 1px solid #bcebf1;
  color: #16899a;
  font-size: 22px;
  box-shadow: inset 4px 0 0 #fb7299;
}

.heading-copy {
  min-width: 0;
}

.heading-copy h2 {
  margin: 0;
  color: #343941;
  font-size: 18px;
  line-height: 1.3;
  font-weight: 850;
  letter-spacing: 0;
}

.heading-copy p {
  margin: 3px 0 0;
  max-width: min(58vw, 620px);
  overflow: hidden;
  color: #8a929d;
  font-size: 12px;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.header-actions {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
}

.tool-button,
.message-actions button,
.composer-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  cursor: pointer;
  transition: background-color 0.2s, color 0.2s, transform 0.2s;
}

.tool-button {
  width: 36px;
  height: 36px;
  border-radius: 10px;
  background: transparent;
  color: #7d8792;
  font-size: 17px;
}

.tool-button:hover:not(:disabled) {
  background: #eef4f6;
  color: #16899a;
}

.tool-button:disabled,
.message-actions button:disabled,
.composer-button:disabled,
.quick-prompts button:disabled {
  cursor: not-allowed;
  opacity: 0.42;
}

.tool-button:focus-visible,
.message-actions button:focus-visible,
.composer-button:focus-visible,
.quick-prompts button:focus-visible,
.script-ai-composer textarea:focus-visible {
  outline: 3px solid rgba(35, 173, 229, 0.24);
  outline-offset: 2px;
}

.quick-prompts {
  display: flex;
  gap: 8px;
  overflow-x: auto;
  padding: 10px 18px;
  background: #ffffff;
  border-bottom: 1px solid #e8edf1;
  scrollbar-width: thin;
}

.quick-prompts button {
  flex: none;
  min-height: 32px;
  padding: 6px 11px;
  border: 1px solid #d8e6e9;
  border-radius: 8px;
  background: #f8fcfd;
  color: #42737a;
  font-family: inherit;
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0;
  cursor: pointer;
  transition: border-color 0.2s, background-color 0.2s, color 0.2s;
}

.quick-prompts button:hover:not(:disabled) {
  border-color: #79cbd5;
  background: #eaf8fa;
  color: #167f8e;
}

.message-list {
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 22px 20px 30px;
  scrollbar-color: #c8d8dd transparent;
  scrollbar-width: thin;
}

.empty-conversation {
  min-height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 7px;
  color: #9aa5af;
  text-align: center;
}

.empty-agent-icon {
  margin-bottom: 4px;
  color: #5db7c3;
  font-size: 38px;
}

.empty-conversation strong {
  color: #59636e;
  font-size: 15px;
}

.empty-conversation span {
  max-width: min(520px, 80%);
  overflow-wrap: anywhere;
  font-size: 12px;
}

.message-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-bottom: 22px;
}

.message-user {
  justify-content: flex-end;
}

.message-avatar {
  flex: none;
  width: 32px;
  height: 32px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 10px;
  background: #e7f8fb;
  border: 1px solid #c5eaf0;
  color: #16899a;
  font-size: 17px;
}

.message-content {
  min-width: 0;
  max-width: min(760px, 86%);
}

.message-user .message-content {
  max-width: min(650px, 80%);
}

.message-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 4px 6px;
  color: #929ba5;
  font-size: 11px;
}

.message-meta span {
  color: #68727d;
  font-weight: 800;
}

.message-user .message-meta {
  justify-content: flex-end;
}

.message-bubble {
  min-width: 44px;
  padding: 12px 14px;
  overflow-wrap: anywhere;
  border: 1px solid #e2e8ed;
  border-radius: 6px 14px 14px 14px;
  background: #ffffff;
  box-shadow: 0 5px 16px rgba(65, 80, 92, 0.06);
  color: #414850;
  font-size: 14px;
  line-height: 1.7;
}

.message-user .message-bubble {
  border-color: #fb7299;
  border-radius: 14px 6px 14px 14px;
  background: #fb7299;
  color: #ffffff;
  box-shadow: 0 5px 16px rgba(251, 114, 153, 0.18);
}

.message-bubble.has-error {
  border-color: #ffd0d0;
  background: #fff8f8;
}

.plain-message {
  margin: 0;
  white-space: pre-wrap;
}

.thinking-indicator {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: #64858a;
  font-size: 13px;
}

.message-actions {
  min-height: 28px;
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 5px;
  color: #99a1aa;
  font-size: 11px;
}

.message-actions button {
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: transparent;
  color: #8b959f;
  font-size: 14px;
}

.message-actions button:hover:not(:disabled) {
  background: #e9f3f5;
  color: #16899a;
}

.markdown-body {
  min-width: 0;
}

.markdown-body :deep(p) {
  margin: 0 0 10px;
}

.markdown-body :deep(p:last-child),
.markdown-body :deep(ul:last-child),
.markdown-body :deep(ol:last-child),
.markdown-body :deep(pre:last-child),
.markdown-body :deep(blockquote:last-child),
.markdown-body :deep(table:last-child) {
  margin-bottom: 0;
}

.markdown-body :deep(h1),
.markdown-body :deep(h2),
.markdown-body :deep(h3),
.markdown-body :deep(h4) {
  margin: 18px 0 8px;
  color: #303943;
  font-weight: 850;
  line-height: 1.35;
  letter-spacing: 0;
}

.markdown-body :deep(h1) {
  font-size: 20px;
}

.markdown-body :deep(h2) {
  font-size: 18px;
}

.markdown-body :deep(h3),
.markdown-body :deep(h4) {
  font-size: 16px;
}

.markdown-body :deep(ul),
.markdown-body :deep(ol) {
  margin: 8px 0 12px;
  padding-left: 22px;
}

.markdown-body :deep(li + li) {
  margin-top: 4px;
}

.markdown-body :deep(code) {
  padding: 2px 5px;
  border-radius: 5px;
  background: #edf2f4;
  color: #a93660;
  font-family: Consolas, "Courier New", monospace;
  font-size: 0.9em;
}

.markdown-body :deep(pre) {
  max-width: 100%;
  margin: 10px 0;
  overflow-x: auto;
  padding: 13px 14px;
  border-radius: 8px;
  background: #26313b;
  color: #edf4f6;
}

.markdown-body :deep(pre code) {
  padding: 0;
  background: transparent;
  color: inherit;
}

.markdown-body :deep(blockquote) {
  margin: 10px 0;
  padding: 7px 12px;
  border-left: 3px solid #fb7299;
  background: #fff5f8;
  color: #735965;
}

.markdown-body :deep(a) {
  color: #167f96;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.markdown-body :deep(table) {
  display: block;
  max-width: 100%;
  margin: 12px 0;
  overflow-x: auto;
  border-spacing: 0;
  border-collapse: collapse;
  white-space: nowrap;
}

.markdown-body :deep(th),
.markdown-body :deep(td) {
  padding: 8px 10px;
  border: 1px solid #dfe6ea;
  text-align: left;
  white-space: normal;
  vertical-align: top;
}

.markdown-body :deep(th) {
  background: #eef7f8;
  color: #365f65;
}

.script-ai-composer {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 42px;
  align-items: end;
  gap: 10px;
  padding: 13px 18px calc(13px + env(safe-area-inset-bottom));
  background: #ffffff;
  border-top: 1px solid #e3e9ed;
}

.script-ai-composer textarea {
  box-sizing: border-box;
  width: 100%;
  min-height: 42px;
  max-height: 128px;
  resize: vertical;
  padding: 10px 12px;
  border: 1px solid #d8e1e5;
  border-radius: 10px;
  outline: none;
  background: #f9fbfc;
  color: #3f4650;
  font-family: inherit;
  font-size: 14px;
  line-height: 1.45;
  letter-spacing: 0;
  transition: border-color 0.2s, box-shadow 0.2s;
}

.script-ai-composer textarea:focus {
  border-color: #67bdc9;
  box-shadow: 0 0 0 3px rgba(35, 173, 229, 0.12);
}

.script-ai-composer textarea::placeholder {
  color: #a3abb3;
}

.composer-button {
  width: 42px;
  height: 42px;
  border-radius: 10px;
  color: #ffffff;
  font-size: 18px;
}

.send-button {
  background: #fb7299;
  box-shadow: 0 5px 14px rgba(251, 114, 153, 0.25);
}

.send-button:hover:not(:disabled) {
  background: #ec5d88;
  transform: translateY(-1px);
}

.send-button:disabled {
  background: #cbd2d7;
  box-shadow: none;
}

.stop-button {
  background: #4f6870;
}

.stop-button:hover {
  background: #3d555d;
}

.script-ai-fade-enter-active,
.script-ai-fade-leave-active {
  transition: opacity 0.2s ease;
}

.script-ai-fade-enter-active .script-ai-panel,
.script-ai-fade-leave-active .script-ai-panel {
  transition: transform 0.2s ease, opacity 0.2s ease;
}

.script-ai-fade-enter-from,
.script-ai-fade-leave-to {
  opacity: 0;
}

.script-ai-fade-enter-from .script-ai-panel,
.script-ai-fade-leave-to .script-ai-panel {
  transform: translateY(10px);
  opacity: 0;
}

@media (max-width: 640px) {
  .script-ai-mask {
    align-items: stretch;
    padding: 0;
  }

  .script-ai-panel {
    width: 100%;
    height: 100dvh;
    min-height: 0;
    border: 0;
    border-radius: 0;
    box-shadow: none;
  }

  .script-ai-header {
    padding: 12px;
  }

  .agent-mark {
    width: 38px;
    height: 38px;
    font-size: 20px;
  }

  .heading-copy p {
    max-width: 48vw;
  }

  .quick-prompts {
    padding: 9px 12px;
  }

  .message-list {
    padding: 18px 12px 24px;
  }

  .message-content,
  .message-user .message-content {
    max-width: 88%;
  }

  .message-bubble {
    padding: 10px 12px;
    font-size: 13px;
  }

  .script-ai-composer {
    padding: 10px 12px calc(10px + env(safe-area-inset-bottom));
  }
}

@media (prefers-reduced-motion: reduce) {
  .script-ai-fade-enter-active,
  .script-ai-fade-leave-active,
  .script-ai-fade-enter-active .script-ai-panel,
  .script-ai-fade-leave-active .script-ai-panel,
  .tool-button,
  .message-actions button,
  .composer-button,
  .quick-prompts button {
    transition: none;
  }
}
</style>

<style>
/* 深色玻璃对话框采用深色遮罩与实色弹窗，兼容传送到 body 的窗口。 */
html[data-theme="dark"] .script-ai-mask {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  background: rgba(0, 0, 0, 0.58);
  color-scheme: dark;
}
html[data-theme="dark"] .script-ai-panel {
  background: var(--abgi-surface-solid, #0f1724);
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f1f5f9);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .script-ai-panel :is(.script-ai-header, .quick-prompts, .script-ai-composer) {
  background: var(--abgi-surface-2, rgba(15, 23, 42, 0.76));
  border-color: var(--abgi-separator, rgba(255, 255, 255, 0.1));
}
html[data-theme="dark"] .script-ai-panel .message-list {
  background: var(--abgi-bg-gradient, #090f1b);
  scrollbar-color: var(--abgi-field-border, rgba(255, 255, 255, 0.16)) transparent;
}
/* 回复使用玻璃卡片，图标与快捷入口使用次级深色层。 */
html[data-theme="dark"] .script-ai-panel .message-bubble {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  background: var(--abgi-surface, rgba(15, 23, 36, 0.88));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f1f5f9);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .script-ai-panel :is(.agent-mark, .message-avatar, .quick-prompts button, .composer-button) {
  background: var(--abgi-surface-2, rgba(15, 23, 42, 0.76));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-accent-text, #60a5fa);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .script-ai-panel .script-ai-composer textarea {
  background: var(--abgi-field, rgba(15, 23, 42, 0.72));
  border-color: var(--abgi-field-border, rgba(255, 255, 255, 0.16));
  color: var(--abgi-text, #f1f5f9);
}
html[data-theme="dark"] .script-ai-panel .message-user .message-bubble {
  background: var(--abgi-accent-soft, rgba(10, 132, 255, 0.2));
  border-color: var(--abgi-accent, #3b82f6);
}
html[data-theme="dark"] .script-ai-panel .message-bubble.has-error {
  border-color: var(--abgi-danger, #f87171);
}
html[data-theme="dark"] .script-ai-panel :is(.heading-copy h2, .empty-agent-icon, .empty-conversation strong, .message-meta span) {
  color: var(--abgi-text, #f1f5f9);
}
html[data-theme="dark"] .script-ai-panel :is(.heading-copy p, .empty-conversation, .message-meta, .tool-button, .thinking-indicator, .message-actions, .message-actions button),
html[data-theme="dark"] .script-ai-panel .script-ai-composer textarea::placeholder {
  color: var(--abgi-text-secondary, #94a3b8) !important;
}
/* 输入提示使用弱文字色，发送操作及焦点以蓝色突出。 */
html[data-theme="dark"] .script-ai-panel .script-ai-composer textarea::placeholder {
  color: var(--abgi-text-muted, #64748b) !important;
}
html[data-theme="dark"] .script-ai-panel :is(.tool-button, .message-actions button, .quick-prompts button, .composer-button):hover:not(:disabled) {
  background: var(--abgi-surface-hover, rgba(10, 132, 255, 0.16));
  border-color: var(--abgi-accent, #3b82f6);
  color: var(--abgi-accent-text, #60a5fa) !important;
}
html[data-theme="dark"] .script-ai-panel .send-button,
html[data-theme="dark"] .script-ai-panel .send-button:hover:not(:disabled) {
  background: var(--abgi-accent, #3b82f6);
  color: #ffffff !important;
  box-shadow: 0 4px 12px rgba(10, 132, 255, 0.28);
}
html[data-theme="dark"] .script-ai-panel .send-button:disabled {
  background: var(--abgi-surface-2, rgba(15, 23, 42, 0.76));
  color: var(--abgi-text-muted, #64748b) !important;
  box-shadow: none;
}
html[data-theme="dark"] .script-ai-panel :is(button, textarea):focus-visible {
  outline-color: var(--abgi-accent-text, #60a5fa);
}
html[data-theme="dark"] .script-ai-panel .script-ai-composer textarea:focus {
  border-color: var(--abgi-accent, #3b82f6);
  box-shadow: 0 0 0 3px var(--abgi-accent-soft, rgba(10, 132, 255, 0.2));
}
/* Markdown 内容由 v-html 生成，使用对话框锚点覆盖标题、代码、引用和表格。 */
html[data-theme="dark"] .script-ai-panel .markdown-body :is(h1, h2, h3, h4) {
  color: var(--abgi-text, #f1f5f9);
}
html[data-theme="dark"] .script-ai-panel .markdown-body a {
  color: var(--abgi-accent-text, #60a5fa);
}
html[data-theme="dark"] .script-ai-panel .markdown-body :is(code, pre, blockquote, th) {
  background: var(--abgi-surface-2, rgba(15, 23, 42, 0.76));
  color: var(--abgi-text, #f1f5f9);
}
html[data-theme="dark"] .script-ai-panel .markdown-body pre code {
  background: transparent;
  color: inherit;
}
html[data-theme="dark"] .script-ai-panel .markdown-body :is(th, td) {
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
}
html[data-theme="dark"] .script-ai-panel .markdown-body blockquote {
  border-color: var(--abgi-accent, #3b82f6);
  color: var(--abgi-text-secondary, #94a3b8);
}
</style>
