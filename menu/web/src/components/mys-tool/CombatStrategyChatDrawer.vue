<template>
  <Teleport to="body" :disabled="docked">
  <div v-if="open && !docked" class="strategy-chat-backdrop" aria-hidden="true" @click="$emit('close')"></div>
  <aside v-show="open" class="strategy-chat" :class="{ 'strategy-chat--drawer': !docked }" aria-label="策略反馈" @keydown.esc.stop="$emit('close')">
    <header class="strategy-chat-head">
      <div><strong>策略反馈</strong><small>{{ snapshot?.document?.fileName || '当前草稿' }} · {{ teamLabel }} · {{ sourceLabel }}</small></div>
      <div class="strategy-chat-head-actions">
        <button v-if="messages.length" type="button" class="strategy-chat-clear" :disabled="busy" @click="clearMessages">清空</button>
        <button type="button" class="strategy-chat-close" aria-label="关闭策略反馈" @click="$emit('close')">×</button>
      </div>
    </header>
    <nav class="strategy-chat-prompts" aria-label="快捷提问">
      <button v-for="prompt in prompts" :key="prompt" type="button" :disabled="busy || !snapshot" @click="send(prompt)">{{ prompt }}</button>
    </nav>
    <div ref="messagesEl" class="strategy-chat-messages" aria-live="polite">
      <article v-for="(item, index) in messages" :key="index" class="strategy-chat-message" :class="`strategy-chat-message--${item.role}`">
        <strong>{{ item.role === 'user' ? '你' : 'AI' }}</strong>
        <p>{{ item.content }}</p>
        <div v-if="item.findings?.length" class="strategy-chat-findings">
          <button v-for="(finding, findingIndex) in item.findings" :key="findingIndex" type="button" @click="$emit('locate', finding)">
            <b>{{ finding.actionName || '定位策略动作' }}</b><span>{{ [finding.character, finding.branch, finding.priority != null && `优先级 ${finding.priority}`].filter(Boolean).join(' · ') }}</span><small>{{ finding.reason }}</small><code v-if="finding.expression">{{ finding.expression }}</code>
          </button>
        </div>
        <div v-if="item.warnings?.length" class="strategy-chat-warning"><strong>分析边界</strong><ul><li v-for="(warning, index) in item.warnings" :key="index">{{ warning }}</li></ul></div>
        <!-- 显示将提交的建议正文，TXT 与旧修订都不提供直接微调入口。 -->
        <template v-if="item.suggestedInstruction">
          <p>微调建议：{{ item.suggestedInstruction }}</p>
          <small v-if="snapshot?.document?.format === 'txt'" class="strategy-chat-warning">TXT 仅支持问答，请先转为 JSON 再微调。</small>
          <small v-else-if="item.baseRevision !== snapshot?.document?.revision" class="strategy-chat-warning">策略内容已变化，请重新提问。</small>
          <button v-else type="button" class="strategy-chat-apply" @click="$emit('apply-suggestion', { instruction: item.suggestedInstruction, documentId: item.documentId, baseRevision: item.baseRevision })">一键按建议微调策略</button>
        </template>
      </article>
      <p v-if="!messages.length && !busy" class="strategy-chat-empty">可以问我：某角色为什么第一轮站着不动、技能为什么不触发、如何优化充能或缩短循环。</p>
      <p v-if="busy" class="strategy-chat-wait">正在分析当前策略…</p>
      <div v-if="error" class="strategy-chat-error">
        <span>{{ error }}</span>
        <button v-if="canRetry" type="button" class="strategy-chat-retry" @click="retryLast">重试</button>
      </div>
    </div>
    <form class="strategy-chat-compose" @submit.prevent="busy ? stopRequest() : send(input)">
      <textarea v-model="input" rows="2" maxlength="4000" aria-label="策略反馈问题" placeholder="描述你想检查的问题…（Enter 发送，Shift+Enter 换行）" :disabled="busy" @keydown.enter.exact="onEnter" />
      <button v-if="busy" type="button" class="strategy-chat-stop" @click="stopRequest">停止</button>
      <button v-else type="submit" :disabled="!snapshot || !input.trim()">发送</button>
    </form>
  </aside>
  </Teleport>
</template>

<script setup>
// 对当前策略上下文执行只读问答，并隔离不同文档的会话。
import { computed, nextTick, ref, watch, onBeforeUnmount } from 'vue'
import { apiMethods } from '@/utils/api'
import { requestErrorMessage, strategySourceFields } from './jsonStrategy/helpers.js'

const props = defineProps({
  open: Boolean,
  docked: Boolean,
  snapshot: { type: Object, default: null },
  getSnapshot: { type: Function, default: null },
  context: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['close', 'locate', 'apply-suggestion'])
const messages = ref([])
const input = ref('')
const busy = ref(false)
const error = ref('')
const messagesEl = ref(null)
let controller = null
// 当前节点没有指定角色时，优先询问队伍中的第一名角色。
const prompts = computed(() => [`为什么${props.snapshot?.focus?.character || names(props.snapshot?.team?.characters)[0] || '某角色'}第一轮不动`, '如何缩短循环', '检查潜在卡死'])
const context = computed(() => ({ ...props.context, ...props.snapshot?.context }))
const names = (items) => [...new Set((Array.isArray(items) ? items : []).map(item => String(typeof item === 'string' ? item : item?.name || '').trim()).filter(Boolean))]
const teamLabel = computed(() => names(props.snapshot?.team?.characters).join('、') || '未指定队伍')
const sourceLabel = computed(() => context.value.dataSource === 'moongazer' ? `望月${context.value.moongazerUid ? ` UID ${context.value.moongazerUid}` : ''}` : `米游社${context.value.mysSelection?.uid ? ` UID ${context.value.mysSelection.uid}` : ''}`)

watch(() => props.snapshot?.document?.id, () => {
  controller?.abort()
  controller = null
  messages.value = []
  input.value = ''
  error.value = ''
  busy.value = false
}, { flush: 'sync' })
onBeforeUnmount(() => { controller?.abort(); controller = null })

const canRetry = computed(() => !busy.value && messages.value.length > 0 && messages.value[messages.value.length - 1]?.role === 'user')
const scrollToBottom = async () => {
  await nextTick()
  if (messagesEl.value) messagesEl.value.scrollTop = messagesEl.value.scrollHeight
}
const stopRequest = () => {
  if (!controller) return
  controller.abort()
  controller = null
  busy.value = false
  error.value = '已停止当前分析'
}
const clearMessages = () => {
  controller?.abort()
  controller = null
  messages.value = []
  input.value = ''
  error.value = ''
  busy.value = false
}
const retryLast = () => {
  if (!canRetry.value) return
  return send(messages.value[messages.value.length - 1].content, { reuseLastUser: true })
}

// 中文输入法确认候选时保留回车事件，不提前提交问题。
function onEnter(event) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  send(input.value)
}

// 发送纯文本提问，消息和 findings 均通过文本插值安全渲染。
async function send(value, { reuseLastUser = false } = {}) {
  const question = String(value || '').trim()
  const snapshot = props.getSnapshot ? props.getSnapshot() : props.snapshot
  if (!question || busy.value || !snapshot?.document) return
  if (!reuseLastUser) {
    input.value = ''
    messages.value.push({ role: 'user', content: question })
  }
  // 首次异步让出控制权之前绑定控制器，避免快速双击或切文档后产生孤立请求。
  void scrollToBottom()
  const history = trimHistory(messages.value)
  const document = snapshot.document || {}
  const requestId = document.id
  const request = new AbortController()
  controller = request
  const source = { ...props.context, ...snapshot.context }
  const teams = snapshot.team?.selectedTeams || []
  const selectedTeams = teams.map(team => names(Array.isArray(team) ? team : team?.characters).slice(0, 4)).filter(team => team.length).slice(0, 10)
  busy.value = true
  error.value = ''
  try {
    const response = await apiMethods.chatAboutCombatStrategy({
      format: document.format === 'txt' ? 'txt' : 'json', messages: history,
      ...(document.format === 'txt' ? { strategyText: document.content } : { strategyJson: document.content }),
      fileName: document.fileName || '', scenario: snapshot.team?.scenario || source.scenario || 'overworld',
      selectedCharacters: names(snapshot.team?.characters).slice(0, 32), selectedTeams,
      ...strategySourceFields(source), diagnostics: snapshot.diagnostics || [],
      ...(typeof snapshot.runtimeObservations === 'string' ? { runtimeObservations: snapshot.runtimeObservations } : {}),
    }, request.signal)
    if (controller !== request || requestId !== props.snapshot?.document?.id) return
    if (response?.status !== 'success') throw response
    const data = response.data || {}
    messages.value.push({
      role: 'assistant', content: String(data.reply || '未返回分析内容'),
      findings: Array.isArray(data.findings) ? data.findings.filter(item => item && typeof item === 'object') : [],
      suggestedInstruction: String(data.suggestedInstruction || '').trim(),
      warnings: Array.isArray(data.warnings) ? data.warnings : [],
      documentId: requestId, baseRevision: document.revision,
    })
    await scrollToBottom()
  } catch (cause) {
    if (controller === request && !request.signal.aborted) {
      error.value = requestErrorMessage(cause, '策略分析请求失败')
      await scrollToBottom()
    }
  } finally {
    if (controller === request) { controller = null; busy.value = false }
  }
}

// 按 Unicode 码点预算保留最近八轮，并始终保留本次 user 消息。
function trimHistory(items) {
  const recent = items.slice(-16).map(({ role, content }) => ({ role, content: Array.from(String(content || '')).slice(-4000).join('') }))
  const latestUser = [...recent].reverse().find(item => item.role === 'user')
  if (latestUser) latestUser.content = Array.from(latestUser.content).slice(-4000).join('')
  while (recent.length > 1 && recent.reduce((total, item) => total + Array.from(item.content).length, 0) > 12000) {
    const removeIndex = recent[0] === latestUser ? 1 : 0
    recent.splice(removeIndex, 1)
  }
  return recent
}
</script>

<style scoped>
/* 侧栏保持紧凑布局，停靠模式下撑满工作台高度并让消息区独立滚动。 */
.strategy-chat {
  --chat-surface: #fff;
  --chat-card: #f8f4fa;
  --chat-user: #fff0f7;
  --chat-border: #eadfec;
  --chat-input: #fff;
  --chat-text: #493d52;
  --chat-muted: #6f6478;
  --chat-warning: #9b5421;
  --chat-accent: #b24c89;
  --chat-accent-hover: #9a3e76;
  --chat-accent-soft: #fff8fc;
  display: grid;
  grid-template-rows: auto auto minmax(0, 1fr) auto;
  min-width: 0;
  min-height: 0;
  height: 100%;
  max-height: 100%;
  overflow: hidden;
  border-left: 1px solid var(--chat-border);
  background: var(--chat-surface);
  color: var(--chat-text);
}
.strategy-chat-head,
.strategy-chat-compose {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px;
  border-bottom: 1px solid var(--chat-border);
}
.strategy-chat-head > div:first-child { display: grid; min-width: 0; gap: 4px; }
.strategy-chat-head-actions { display: flex; flex: 0 0 auto; align-items: center; gap: 6px; }
.strategy-chat-head small { overflow: hidden; color: var(--chat-muted); text-overflow: ellipsis; white-space: nowrap; font-size: 11px; }
.strategy-chat-close { border: 0; background: transparent; color: var(--chat-muted); font-size: 20px; line-height: 1; padding: 2px 6px; border-radius: 6px; cursor: pointer; }
.strategy-chat-close:hover { color: var(--chat-text); background: var(--chat-card); }
.strategy-chat-clear,
.strategy-chat-retry {
  border: 1px solid var(--chat-border);
  border-radius: 6px;
  padding: 2px 8px;
  background: transparent;
  color: var(--chat-muted);
  font-size: 11px;
  line-height: 1.4;
  cursor: pointer;
}
.strategy-chat-clear:hover:not(:disabled),
.strategy-chat-retry:hover {
  border-color: var(--chat-accent);
  color: var(--chat-accent);
}
.strategy-chat-clear:disabled { opacity: 0.45; cursor: not-allowed; }
.strategy-chat-prompts { display: flex; flex-wrap: wrap; gap: 6px; padding: 10px 12px; border-bottom: 1px solid var(--chat-border); }
.strategy-chat-prompts button,
.strategy-chat-apply {
  border: 1px solid var(--chat-border);
  border-radius: 999px;
  padding: 5px 10px;
  background: var(--chat-accent-soft);
  color: var(--chat-text);
  cursor: pointer;
  font-size: 11px;
  transition: border-color 0.16s ease, background-color 0.16s ease, color 0.16s ease;
}
.strategy-chat-prompts button:hover:not(:disabled),
.strategy-chat-apply:hover:not(:disabled) {
  border-color: var(--chat-accent);
  color: var(--chat-accent);
}
.strategy-chat-prompts button:disabled { opacity: 0.5; cursor: default; }
.strategy-chat-messages { min-height: 0; overflow-y: auto; padding: 12px; }
.strategy-chat-empty { margin: 16px 4px; color: var(--chat-muted); font-size: 12px; line-height: 1.7; }
.strategy-chat-message { margin: 0 0 10px; padding: 10px 12px; border: 1px solid var(--chat-border); border-radius: 10px; background: var(--chat-card); }
.strategy-chat-message--user { background: var(--chat-user); }
.strategy-chat-message strong { font-size: 12px; color: var(--chat-text); }
.strategy-chat-message p { margin: 6px 0 0; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 12px; line-height: 1.6; }
.strategy-chat-findings { display: grid; gap: 6px; margin-top: 8px; }
.strategy-chat-findings button {
  display: grid;
  gap: 3px;
  text-align: left;
  border: 1px solid var(--chat-border);
  border-radius: 8px;
  padding: 8px 10px;
  background: var(--chat-input);
  color: var(--chat-text);
  cursor: pointer;
  overflow-wrap: anywhere;
  transition: border-color 0.16s ease, background-color 0.16s ease;
}
.strategy-chat-findings button:hover { border-color: var(--chat-accent); }
.strategy-chat-findings span,
.strategy-chat-findings small { color: var(--chat-muted); font-size: 11px; }
.strategy-chat-findings code {
  display: inline-block;
  margin-top: 2px;
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--chat-card);
  color: var(--chat-text);
  font-size: 11px;
  overflow-wrap: anywhere;
}
.strategy-chat-apply { margin-top: 8px; }
.strategy-chat-warning,
.strategy-chat-error { margin-top: 8px; color: var(--chat-warning); font-size: 11px; line-height: 1.5; overflow-wrap: anywhere; }
.strategy-chat-error { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.strategy-chat-error span { min-width: 0; flex: 1; }
.strategy-chat-retry { flex: 0 0 auto; color: var(--chat-warning); border-color: currentColor; }
.strategy-chat-stop { background: #dc2626 !important; color: #fff !important; }
.strategy-chat-stop:hover:not(:disabled) { background: #ef4444 !important; }
.strategy-chat-warning ul { margin: 4px 0; padding-inline-start: 18px; }
.strategy-chat-wait { margin: 8px 4px; color: var(--chat-muted); font-size: 12px; }
.strategy-chat-compose { align-items: flex-end; border-top: 1px solid var(--chat-border); border-bottom: 0; }
.strategy-chat-compose textarea {
  flex: 1;
  min-width: 0;
  resize: none;
  border: 1px solid var(--chat-border);
  border-radius: 8px;
  padding: 8px 10px;
  background: var(--chat-input);
  color: var(--chat-text);
  font: inherit;
  font-size: 12px;
  line-height: 1.5;
  outline: none;
}
.strategy-chat-compose textarea:focus { border-color: var(--chat-accent); }
.strategy-chat-compose textarea::placeholder { color: var(--chat-muted); }
.strategy-chat-compose button {
  flex: 0 0 auto;
  border: 0;
  border-radius: 8px;
  padding: 8px 14px;
  background: var(--chat-accent);
  color: #fff;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 0.16s ease, opacity 0.16s ease;
}
.strategy-chat-compose button:hover:not(:disabled) { background: var(--chat-accent-hover); }
.strategy-chat-compose button:disabled { opacity: 0.45; cursor: not-allowed; }
.strategy-chat-backdrop { position: fixed; inset: 0; z-index: 999; background: rgba(10, 14, 24, 0.52); backdrop-filter: blur(2px); }
.strategy-chat--drawer { position: fixed; z-index: 1000; inset: 0 0 0 auto; width: min(420px, 94vw); height: 100dvh; max-height: 100dvh; box-shadow: -12px 0 36px rgba(2, 8, 23, 0.4); }
</style>

<style>
/* 非 scoped 块保证暗黑模式选择器能直接命中侧栏与 Teleport 抽屉，避免被组件默认白底覆盖。 */
html[data-theme="dark"] .strategy-chat {
  --chat-surface: #131b2b;
  --chat-card: #1b2538;
  --chat-user: rgba(59, 130, 246, 0.22);
  --chat-border: rgba(148, 163, 184, 0.18);
  --chat-input: #0f172a;
  --chat-text: #e2e8f0;
  --chat-muted: #94a3b8;
  --chat-warning: #fbbf24;
  --chat-accent: #3b82f6;
  --chat-accent-hover: #60a5fa;
  --chat-accent-soft: rgba(30, 41, 59, 0.72);
  background: var(--chat-surface) !important;
  border-left-color: var(--chat-border) !important;
  color: var(--chat-text) !important;
}
html[data-theme="dark"] .strategy-chat-prompts button:hover:not(:disabled),
html[data-theme="dark"] .strategy-chat-apply:hover:not(:disabled) {
  border-color: rgba(96, 165, 250, 0.7) !important;
  background: rgba(59, 130, 246, 0.18) !important;
  color: #dbeafe !important;
}
html[data-theme="dark"] .strategy-chat-findings button:hover {
  border-color: rgba(96, 165, 250, 0.65) !important;
  background: rgba(30, 41, 59, 0.9) !important;
}
html[data-theme="dark"] .strategy-chat-findings code {
  background: rgba(15, 23, 42, 0.85) !important;
  color: #93c5fd !important;
}
html[data-theme="dark"] .strategy-chat-message--user {
  border-color: rgba(96, 165, 250, 0.32) !important;
}
</style>
