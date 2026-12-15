<template>
  <div class="ai-page">
    <div class="ai-bg ai-bg-grid"></div>
    <div class="ai-bg ai-bg-glow"></div>
    <div class="page-shell">
      <main class="chat-panel glass-card">
        <!-- 顶部工具栏：集中放置会话操作、模式切换和服务状态。 -->
        <header class="chat-header">
          <div class="header-copy">
            <div class="eyebrow">ABGI AI</div>
            <h1>AI 助手</h1>
            <p class="chat-subtitle">普通问答、运行诊断、日志分析和战斗策略都可以交给助手处理。</p>
            <div class="status-line" :class="statusClass">
              <span class="status-dot"></span><span>{{ statusLabel }}</span>
              <span v-if="aiStatus.model" class="status-detail">模型：{{ aiStatus.model }}</span>
              <span v-if="aiStatus.memory?.totalExchanges" class="status-detail">服务端上下文：{{ aiStatus.memory.totalExchanges }} 条</span>
              <a-button type="link" size="small" class="status-refresh" :loading="statusLoading" @click="loadAiStatus">刷新</a-button>
            </div>
          </div>
          <div class="chat-toolbar">
            <a-button class="toolbar-btn" @click="goHome">返回首页</a-button>
            <a-button class="toolbar-btn" @click="newConversation">新建对话</a-button>
            <a-button class="toolbar-btn" :disabled="!hasConversation" @click="exportConversation">导出对话</a-button>
            <a-button class="toolbar-btn" :disabled="!hasConversation" @click="copyConversation">复制全部</a-button>
            <a-button class="toolbar-btn" @click="goSkills">技能管理</a-button>
            <a-select v-model:value="chatMode" class="mode-select" @change="persistSession">
              <a-select-option value="auto">自动模式</a-select-option>
              <a-select-option value="chat">普通聊天</a-select-option>
              <a-select-option value="tool">工具智能体</a-select-option>
            </a-select>
            <a-button danger @click="clearMessages">清空对话</a-button>
          </div>
        </header>

        <!-- 能力标签：把当前助手能处理的本地任务直接展示给用户。 -->
        <section class="capability-strip" aria-label="AI 能力">
          <span v-for="capability in displayedCapabilities" :key="capability" class="capability-tag">{{ capability }}</span>
        </section>
        <!-- 快捷问题：按诊断、策略、脚本三个场景降低输入成本。 -->
        <section class="prompt-panel" aria-label="常用提问">
          <div class="prompt-heading"><span>快速开始</span><span class="prompt-tip">点击后可继续修改，再按 Enter 发送</span></div>
          <a-segmented v-model:value="activePromptGroup" :options="promptGroupOptions" class="prompt-groups" />
          <div class="prompt-bar">
            <button v-for="item in visiblePrompts" :key="item" class="prompt-chip" @click="applyPrompt(item)">{{ item }}</button>
          </div>
        </section>

        <!-- 消息列表：助手内容支持 Markdown，用户内容保持纯文本显示。 -->
        <div ref="messageListRef" class="message-list">
          <div v-for="item in messages" :key="item.id" class="message-row" :class="item.role">
            <div class="avatar">{{ item.role === 'user' ? '你' : 'AI' }}</div>
            <div class="bubble">
              <div class="meta"><span>{{ item.role === 'user' ? '旅行者' : 'ABGI AI' }}</span><span>{{ item.time }}</span></div>
              <div v-if="item.role === 'assistant'" class="markdown-body" v-html="renderMarkdown(item.content)"></div>
              <div v-else class="plain-text">{{ item.content }}</div>
              <div v-if="item.role === 'assistant' && item.content" class="bubble-actions">
                <span v-if="item.durationMs" class="response-duration">{{ formatDuration(item.durationMs) }}</span>
                <a-button type="link" size="small" class="copy-btn" @click="copyAssistantMessage(item)">{{ copiedMessageId === item.id ? '已复制' : '复制' }}</a-button>
                <a-button v-if="!item.streaming" type="link" size="small" class="copy-btn" @click="retryAssistantMessage(item)">重试</a-button>
              </div>
              <div v-if="item.role === 'user'" class="bubble-actions"><a-button type="link" size="small" class="copy-btn" @click="editUserMessage(item)">重写此问</a-button></div>
              <div v-if="item.streaming" class="streaming-indicator">正在生成...</div>
            </div>
          </div>
        </div>

        <!-- 输入区：Enter 发送，Shift + Enter 保留换行。 -->
        <div class="composer">
          <a-textarea v-model:value="draft" :auto-size="{ minRows: 4, maxRows: 8 }" placeholder="输入问题。自动模式会按需读取日志、脚本和战斗策略；Shift + Enter 换行。" @keydown.enter.exact.prevent="sendMessage" />
          <div class="composer-actions">
            <div class="composer-tip"><span>当前模式</span><a-tag color="pink">{{ modeLabel }}</a-tag><span v-if="draft.length" class="draft-count">{{ draft.length }} 字</span></div>
            <div class="composer-buttons"><a-button v-if="streaming" @click="stopStreaming">停止生成</a-button><a-button type="primary" :loading="streaming" @click="sendMessage">发送</a-button></div>
          </div>
        </div>
      </main>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import { useRouter } from 'vue-router'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { apiMethods } from '@/utils/api'

// 统一 Markdown 渲染配置，输出前再经过 DOMPurify 清洗。
marked.setOptions({ gfm: true, breaks: true })

const sessionStorageKey = 'abgi-ai-chat-session-v2'
const maxPersistedMessages = 60
const router = useRouter()
const streaming = ref(false)
const configDoc = ref(null)
const draft = ref('')
const chatMode = ref('auto')
const messageListRef = ref(null)
const abortController = ref(null)
const activeAssistantMessage = ref(null)
const copiedMessageId = ref('')
const statusLoading = ref(false)
const activePromptGroup = ref('常用诊断')
const aiStatus = ref({ enabled: false, configured: false, model: '', capabilities: [], memory: { totalExchanges: 0 } })

// 以用户任务组织快捷提问，减少首次使用时的探索成本。
const promptGroups = {
  常用诊断: ['总结一下今天的 log 日志', '查看当前 BGI 运行状态和最近异常', '帮我分析昨天的运行效率和失败原因'],
  战斗策略: ['生成芙宁娜、温迪、迪希雅、砂糖的战斗策略', '我有哪些战斗策略？', '四神队的策略内容是什么？'],
  脚本使用: ['列出当前可用的 JS 脚本', '脚本狗粮批发怎么使用？', '脚本狗粮批发怎么配置？']
}
const modeLabelMap = { auto: '自动模式', chat: '普通聊天', tool: '工具智能体' }
const modeLabel = computed(() => modeLabelMap[chatMode.value] || '自动模式')
const promptGroupOptions = computed(() => Object.keys(promptGroups))
const visiblePrompts = computed(() => promptGroups[activePromptGroup.value] || [])
const hasConversation = computed(() => messages.value.some(item => item.role === 'user'))
const displayedCapabilities = computed(() => aiStatus.value.capabilities?.length ? aiStatus.value.capabilities.slice(0, 5) : ['普通问答', '运行状态诊断', '日志分析', '脚本查询', '战斗策略生成'])
const statusLabel = computed(() => statusLoading.value ? '正在检查 AI 服务' : !aiStatus.value.enabled ? 'AI 未启用' : !aiStatus.value.configured ? '等待完成 AI 配置' : 'AI 服务已就绪')
const statusClass = computed(() => ({ ready: aiStatus.value.enabled && aiStatus.value.configured, warning: aiStatus.value.enabled && !aiStatus.value.configured, disabled: !aiStatus.value.enabled }))

// 欢迎消息单独创建，避免刷新时复用同一时间戳。
function createWelcomeMessage() { return { id: `welcome-${Date.now()}`, role: 'assistant', content: '你好，我是你的 ABGI 助手。可以试试“查看当前 BGI 运行状态”，或直接描述你想完成的事情。', time: formatTime() } }
const messages = ref([createWelcomeMessage()])
// 统一生成消息 ID，避免快速连续操作造成重复 key。
function createMessageId(prefix) { return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}` }
function formatTime() { return new Date().toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', second: '2-digit' }) }

// 将配置响应兼容为稳定结构，避免旧版本字段变化影响页面。
function ensureConfigShape(doc) {
  const nextDoc = doc || {}
  if (!nextDoc.AbgiAiConfig) nextDoc.AbgiAiConfig = {}
  nextDoc.AbgiAiConfig.IsAbgiAi = Boolean(nextDoc.AbgiAiConfig.IsAbgiAi)
  nextDoc.AbgiAiConfig.ApiKey = nextDoc.AbgiAiConfig.ApiKey || ''
  nextDoc.AbgiAiConfig.BaseURL = nextDoc.AbgiAiConfig.BaseURL || nextDoc.AbgiAiConfig.BaseUrl || ''
  nextDoc.AbgiAiConfig.Model = nextDoc.AbgiAiConfig.Model || ''
  return nextDoc
}
// 读取配置只用于前端提示，密钥仍由服务端保存和使用。
async function loadConfig() {
  try { const res = await apiMethods.getConfig(); configDoc.value = ensureConfigShape(JSON.parse(JSON.stringify(res?.data && typeof res.data === 'object' ? res.data : res || {}))) } catch (error) { message.error('加载 AI 配置失败') }
}
// 读取服务端能力和记忆统计，让自动模式与实际服务状态保持一致。
async function loadAiStatus() {
  statusLoading.value = true
  try {
    const res = await apiMethods.getAiStatus(); const payload = res?.data && typeof res.data === 'object' ? res.data : res
    if (payload && typeof payload === 'object') aiStatus.value = { ...aiStatus.value, ...payload, memory: { ...aiStatus.value.memory, ...(payload.memory || {}) } }
  } catch (error) { /* 状态接口不可用时仍保留聊天能力，发送请求会展示具体错误。 */ } finally { statusLoading.value = false }
}
function applyPrompt(text) { draft.value = text; nextTick(() => document.querySelector('.composer textarea')?.focus()) }
function goHome() { router.push('/') }
function goSkills() { router.push('/Skills') }

// 只保留必要字段和最近消息，避免 localStorage 无限增长。
function persistSession() {
  try {
    const persisted = messages.value.filter(item => item && ['user', 'assistant'].includes(item.role)).slice(-maxPersistedMessages).map(item => ({ id: item.id, role: item.role, content: String(item.content || '').slice(0, 24000), time: item.time, durationMs: item.durationMs || 0 }))
    localStorage.setItem(sessionStorageKey, JSON.stringify({ mode: chatMode.value, messages: persisted }))
  } catch (error) { /* 浏览器禁用本地存储时不影响当前页面内对话。 */ }
}
// 页面刷新后恢复最近对话，损坏数据自动丢弃。
function restoreSession() {
  try {
    const saved = JSON.parse(localStorage.getItem(sessionStorageKey) || 'null'); if (!saved) return
    const restored = Array.isArray(saved.messages) ? saved.messages.filter(item => item && ['user', 'assistant'].includes(item.role) && typeof item.content === 'string') : []
    if (restored.length) messages.value = restored
    if (modeLabelMap[saved.mode]) chatMode.value = saved.mode
  } catch (error) { localStorage.removeItem(sessionStorageKey) }
}
// 清理本地消息与服务端记忆，保证新会话不会带入上一轮上下文。
async function clearMessages(options = {}) {
  if (streaming.value) stopStreaming()
  if (!options.force && hasConversation.value && !window.confirm('确定清空当前对话并重置 AI 上下文吗？')) return
  messages.value = [createWelcomeMessage()]; persistSession()
  try { await apiMethods.clearAiMemory(); await loadAiStatus() } catch (error) { message.warning('本地对话已清空，但服务端上下文重置失败') }
}
function newConversation() { clearMessages() }
// 以 Markdown 导出对话，便于保留策略和日志分析结果。
function exportConversation() {
  const body = messages.value.map(item => `## ${item.role === 'user' ? '旅行者' : 'ABGI AI'} · ${item.time}\n\n${item.content || ''}`).join('\n\n')
  const blob = new Blob([`# ABGI AI 对话\n\n${body}\n`], { type: 'text/markdown;charset=utf-8' }); const url = URL.createObjectURL(blob); const link = document.createElement('a'); link.href = url; link.download = `abgi-ai-${new Date().toISOString().slice(0, 10)}.md`; link.click(); URL.revokeObjectURL(url); message.success('对话已导出')
}
async function copyConversation() { const text = messages.value.map(item => `${item.role === 'user' ? '旅行者' : 'ABGI AI'}：${item.content || ''}`).join('\n\n'); if (await copyText(text)) message.success('对话已复制') }
function renderMarkdown(content) { return DOMPurify.sanitize(marked.parse(typeof content === 'string' ? content : '')) }
async function copyText(text) { if (!String(text || '').trim()) return false; try { await navigator.clipboard.writeText(String(text)); return true } catch (error) { message.error('复制失败，请检查浏览器剪贴板权限'); return false } }
async function copyAssistantMessage(item) { if (await copyText(item?.content)) { copiedMessageId.value = item.id; message.success('已复制到剪贴板'); window.setTimeout(() => { if (copiedMessageId.value === item.id) copiedMessageId.value = '' }, 1500) } }
function formatDuration(durationMs) { return durationMs < 1000 ? `${durationMs}ms` : `${(durationMs / 1000).toFixed(1)}s` }
async function scrollToBottom() { await nextTick(); const element = messageListRef.value; if (element) element.scrollTop = element.scrollHeight }
function stopStreaming() { if (abortController.value) { abortController.value.abort(); abortController.value = null }; if (activeAssistantMessage.value) activeAssistantMessage.value.streaming = false; streaming.value = false }

// 重试沿用原问题并替换旧回答，避免用户再次复制或编辑长文本。
async function retryAssistantMessage(item) { if (streaming.value) return; const index = messages.value.findIndex(messageItem => messageItem.id === item.id); const userMessage = messages.value[index - 1]; if (index < 1 || userMessage?.role !== 'user') return; messages.value.splice(index, 1); await submitMessage(userMessage.content, { appendUser: false }) }
// 编辑消息会开启新的上下文，避免旧记忆与改写后的问题互相污染。
async function editUserMessage(item) { if (streaming.value) return; draft.value = item.content || ''; messages.value = [createWelcomeMessage()]; persistSession(); try { await apiMethods.clearAiMemory() } catch (error) { message.warning('已载入编辑内容，但服务端上下文未重置') }; message.info('已载入编辑内容，发送后将从新上下文开始'); await nextTick(); document.querySelector('.composer textarea')?.focus() }
function sendMessage() { submitMessage(draft.value, { appendUser: true }) }

// 统一处理普通发送和重试发送，保证流式状态、错误提示和持久化行为一致。
async function submitMessage(rawContent, options = {}) {
  const content = String(rawContent || '').trim(); if (!content || streaming.value) return
  if (!configDoc.value?.AbgiAiConfig?.IsAbgiAi) { message.warning('请先在配置页启用 AI 并保存配置'); return }
  const userMessage = { id: createMessageId('user'), role: 'user', content, time: formatTime() }
  const assistantMessage = { id: createMessageId('assistant'), role: 'assistant', content: '', time: formatTime(), streaming: true, durationMs: 0 }
  if (options.appendUser !== false) { messages.value.push(userMessage); draft.value = '' }
  messages.value.push(assistantMessage); activeAssistantMessage.value = assistantMessage; streaming.value = true; abortController.value = new AbortController(); const startedAt = Date.now(); await scrollToBottom()
  try {
    const token = localStorage.getItem('aBgiToken') || ''; const response = await fetch('/api/ai/chat/stream', { method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: token }, body: JSON.stringify({ message: content, mode: chatMode.value }), signal: abortController.value.signal })
    if (!response.ok) { const responseText = await response.text(); let errorMessage = responseText || '聊天失败'; try { const payload = JSON.parse(responseText); errorMessage = payload.message || payload.error || errorMessage } catch (error) { /* 非 JSON 错误正文直接使用原始文本。 */ }; throw new Error(errorMessage) }
    const reader = response.body?.getReader(); if (!reader) throw new Error('浏览器不支持流式读取')
    const decoder = new TextDecoder('utf-8'); while (true) { const { done, value } = await reader.read(); if (done) break; assistantMessage.content += decoder.decode(value, { stream: true }); messages.value = [...messages.value]; scrollToBottom() }
    assistantMessage.content += decoder.decode(); assistantMessage.streaming = false; assistantMessage.durationMs = Date.now() - startedAt; messages.value = [...messages.value]; persistSession(); loadAiStatus()
  } catch (error) {
    assistantMessage.streaming = false; assistantMessage.durationMs = Date.now() - startedAt
    if (error?.name === 'AbortError') { if (!assistantMessage.content.trim()) assistantMessage.content = '本次生成已手动停止。' } else { assistantMessage.content = `请求失败：${error?.message || '未知错误'}`; message.error(error?.message || '聊天失败') }
    messages.value = [...messages.value]; persistSession()
  } finally { streaming.value = false; abortController.value = null; activeAssistantMessage.value = null; await scrollToBottom() }
}
onMounted(() => { restoreSession(); loadConfig(); loadAiStatus(); scrollToBottom(); window.addEventListener('beforeunload', persistSession) })
onUnmounted(() => { stopStreaming(); window.removeEventListener('beforeunload', persistSession) })
</script>

<style scoped>
.ai-page{min-height:100vh;position:relative;overflow:hidden;background:radial-gradient(circle at top left,rgba(255,220,230,.9),transparent 32%),radial-gradient(circle at bottom right,rgba(255,245,205,.9),transparent 28%),linear-gradient(135deg,#fff8fb 0%,#fff1f5 42%,#fef6e8 100%)}
.ai-bg{position:absolute;inset:0;pointer-events:none}.ai-bg-grid{background-image:linear-gradient(rgba(220,117,149,.08) 1px,transparent 1px),linear-gradient(90deg,rgba(220,117,149,.08) 1px,transparent 1px);background-size:32px 32px;mask-image:linear-gradient(to bottom,rgba(0,0,0,.75),transparent)}.ai-bg-glow{background:radial-gradient(circle at 20% 20%,rgba(255,157,196,.22),transparent 24%),radial-gradient(circle at 78% 24%,rgba(255,208,130,.2),transparent 22%),radial-gradient(circle at 56% 80%,rgba(255,188,214,.24),transparent 25%)}
.page-shell{position:relative;z-index:1;min-height:100vh;max-width:1440px;margin:0 auto;padding:24px}.glass-card{background:rgba(255,255,255,.76);border:1px solid rgba(255,255,255,.82);box-shadow:0 18px 48px rgba(220,117,149,.16);backdrop-filter:blur(16px);border-radius:28px}.chat-panel{padding:22px}.chat-header{display:flex;justify-content:space-between;align-items:flex-start;gap:20px;margin-bottom:16px}.header-copy{min-width:260px}.eyebrow{display:inline-block;padding:5px 10px;border-radius:999px;background:rgba(255,114,154,.12);color:#cb4c7b;font-size:12px;font-weight:700;letter-spacing:.08em;text-transform:uppercase}h1{margin:10px 0 0;color:#9f2f59}.chat-subtitle{margin:8px 0 0;color:#a6637d;line-height:1.7;max-width:720px}.status-line{display:flex;align-items:center;flex-wrap:wrap;gap:8px;margin-top:12px;color:#9b6074;font-size:13px}.status-dot{width:8px;height:8px;border-radius:50%;background:#b5a7ad}.status-line.ready .status-dot{background:#42b883;box-shadow:0 0 0 4px rgba(66,184,131,.14)}.status-line.warning .status-dot{background:#e6a23c}.status-detail{padding-left:8px;border-left:1px solid rgba(171,103,132,.25)}.status-refresh{padding:0 4px;color:#c45c84}.chat-toolbar{display:flex;justify-content:flex-end;align-items:center;flex-wrap:wrap;gap:8px}.toolbar-btn,.chat-toolbar :deep(.ant-btn-dangerous){border-radius:999px}.mode-select{width:132px}.capability-strip{display:flex;flex-wrap:wrap;gap:8px;margin:4px 0 16px}.capability-tag{padding:5px 10px;border:1px solid rgba(224,152,174,.28);border-radius:999px;color:#a85677;background:rgba(255,247,250,.72);font-size:12px}.prompt-panel{padding:14px 16px;margin-bottom:16px;border-radius:20px;background:rgba(255,250,252,.72);border:1px solid rgba(255,214,227,.8)}.prompt-heading{display:flex;justify-content:space-between;gap:12px;align-items:center;margin-bottom:10px;color:#a13b63;font-weight:700}.prompt-tip{color:#b88799;font-size:12px;font-weight:400}.prompt-groups{margin-bottom:12px}.prompt-bar{display:flex;flex-wrap:wrap;gap:10px}.prompt-chip{border:none;border-radius:999px;padding:9px 14px;background:linear-gradient(135deg,#fff4f7,#fff7ea);color:#b24b70;cursor:pointer;box-shadow:0 8px 18px rgba(210,129,160,.12);transition:transform .2s ease,box-shadow .2s ease}.prompt-chip:hover{transform:translateY(-1px);box-shadow:0 12px 24px rgba(210,129,160,.18)}.message-list{height:calc(100vh - 390px);min-height:420px;overflow-y:auto;padding-right:6px}.message-row{display:flex;gap:12px;margin-bottom:16px}.message-row.user{flex-direction:row-reverse}.avatar{width:42px;height:42px;border-radius:16px;display:flex;align-items:center;justify-content:center;font-weight:700;color:#fff;background:linear-gradient(135deg,#ff8bb2,#ff6399);flex-shrink:0}.message-row.assistant .avatar{background:linear-gradient(135deg,#f6a84d,#ff7f6e)}.bubble{max-width:min(820px,80%);border-radius:22px;padding:14px 16px;background:rgba(255,255,255,.88);border:1px solid rgba(255,206,220,.8);box-shadow:0 10px 22px rgba(214,128,157,.12)}.message-row.user .bubble{background:linear-gradient(135deg,rgba(255,233,241,.96),rgba(255,247,233,.96))}.meta{display:flex;justify-content:space-between;gap:12px;font-size:12px;color:#b66f88;margin-bottom:8px}.plain-text{color:#6f4354;white-space:pre-wrap;line-height:1.7}.markdown-body{color:#5d3947;line-height:1.75;word-break:break-word}.markdown-body :deep(p){white-space:pre-wrap}.markdown-body :deep(pre){overflow-x:auto;padding:14px;border-radius:16px;background:#fff7fb;white-space:pre-wrap}.markdown-body :deep(code){font-family:Consolas,Monaco,monospace;white-space:pre-wrap}.streaming-indicator{margin-top:10px;font-size:12px;color:#cf648d}.bubble-actions{display:flex;align-items:center;justify-content:flex-end;gap:8px;margin-top:8px}.copy-btn{padding-inline:0;color:#c45c84}.response-duration{color:#b88799;font-size:12px}.composer{margin-top:16px;padding-top:16px;border-top:1px solid rgba(216,124,152,.18)}.composer :deep(.ant-input){border-radius:20px}.composer-actions{margin-top:12px;display:flex;justify-content:space-between;align-items:center;gap:12px}.composer-tip{display:flex;align-items:center;gap:8px;color:#9b6074;font-size:13px}.draft-count{color:#b88799;font-size:12px}.composer-buttons{display:flex;gap:10px}.composer-buttons :deep(.ant-btn){border-radius:16px}
@media (max-width:1100px){.chat-header{flex-direction:column}.chat-toolbar{justify-content:flex-start}.message-list{height:auto;min-height:380px;max-height:56vh}}@media (max-width:720px){.page-shell{padding:14px}.chat-panel{padding:16px;border-radius:22px}.chat-toolbar,.composer-buttons{width:100%}.chat-toolbar>*{flex:1 1 auto}.mode-select{width:100%}.prompt-heading,.composer-actions{flex-direction:column;align-items:stretch}.bubble{max-width:calc(100vw - 110px)}}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.ai-page) {
  color-scheme: dark;
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
    linear-gradient(160deg, #12141b, #0b0c10 72%);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.8);
  --abgi-surface-hover: rgba(255, 255, 255, 0.09);
  --abgi-field: rgba(18, 18, 20, 0.78);
  --abgi-field-border: rgba(255, 255, 255, 0.2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-border-strong: rgba(255, 255, 255, 0.26);
  --abgi-separator: rgba(255, 255, 255, 0.1);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #8e8e93;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #64b5ff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.18);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff453a;
  --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
  --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
  --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
}
html[data-theme="dark"] .ai-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .ai-page :is(.ai-bg-grid, .ai-bg-glow) { background: none; }
html[data-theme="dark"] .ai-page :is(.glass-card, .prompt-panel, .bubble) {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .ai-page .message-row.user .bubble { background: var(--abgi-accent-soft); border-color: var(--abgi-field-border); }
html[data-theme="dark"] .ai-page :is(h1, .prompt-heading, .plain-text, .markdown-body) { color: var(--abgi-text); }
html[data-theme="dark"] .ai-page :is(.chat-subtitle, .status-line, .prompt-tip, .meta, .response-duration, .composer-tip, .draft-count) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .ai-page :is(.status-detail, .composer) { border-color: var(--abgi-separator); }
/* 能力标签与快捷操作使用蓝色强调，悬停和用户头像保持清晰层次。 */
html[data-theme="dark"] .ai-page :is(.eyebrow, .capability-tag, .prompt-chip) { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .ai-page .prompt-chip:hover { background: var(--abgi-surface-hover); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .ai-page :is(.avatar, .message-row.assistant .avatar) { background: var(--abgi-accent); color: var(--abgi-text); }
html[data-theme="dark"] .ai-page :is(.status-refresh, .copy-btn, .streaming-indicator) { color: var(--abgi-accent-text); }
/* 动态 Markdown 的代码、表格和引用跟随冷蓝文字与分隔线。 */
html[data-theme="dark"] .ai-page .markdown-body :is(pre, code) { background: var(--abgi-surface-2); color: var(--abgi-text); }
html[data-theme="dark"] .ai-page .markdown-body :is(h1, h2, h3, h4, h5, h6, strong, th, td) { color: var(--abgi-text); border-color: var(--abgi-border); }
html[data-theme="dark"] .ai-page .markdown-body :is(table, th, td, blockquote, hr) { border-color: var(--abgi-separator); }
html[data-theme="dark"] .ai-page .markdown-body blockquote { color: var(--abgi-text-secondary); background: var(--abgi-surface-2); }
html[data-theme="dark"] .ai-page .markdown-body a { color: var(--abgi-accent-text); }
/* 输入区使用深灰字段底，选中分组与标签采用蓝色柔光。 */
html[data-theme="dark"] .ai-page :is(.ant-input, .ant-select-selector) { background: var(--abgi-field); color: var(--abgi-text); border-color: var(--abgi-field-border); box-shadow: none; }
html[data-theme="dark"] .ai-page :is(.ant-btn-default, .ant-segmented) { background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .ai-page .ant-input::placeholder,
html[data-theme="dark"] .ai-page :is(.ant-select-arrow, .ant-select-selection-placeholder) { color: var(--abgi-text-muted) !important; }
html[data-theme="dark"] .ai-page .ant-segmented-item { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .ai-page .ant-select-selection-item { color: var(--abgi-text); }
html[data-theme="dark"] .ai-page :is(.ant-segmented-item-selected, .ant-segmented-thumb, .ant-tag) { background: var(--abgi-accent-soft); border-color: var(--abgi-field-border); color: var(--abgi-accent-text); box-shadow: none; }
html[data-theme="dark"] .ai-page .ant-btn-primary { background: var(--abgi-accent); border-color: var(--abgi-accent); color: var(--abgi-text); }
html[data-theme="dark"] .ai-page :is(.ant-input:focus, .ant-select-focused .ant-select-selector) { border-color: var(--abgi-accent); box-shadow: 0 0 0 2px var(--abgi-accent-soft); }
</style>
