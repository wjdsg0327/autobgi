<template>
  <!-- 按快照显示条件读数和预计命中的行为，不触发真实动作。 -->
  <a-modal :open="previewOpen" title="流程预览" width="min(660px, 96vw)" :footer="null" @cancel="emit('update:previewOpen', false)">
    <a-alert v-if="preview?.error" type="error" message="无法读取预览" :description="preview.error" show-icon />
    <a-alert v-else-if="preview?.valid === false" type="warning" message="请先修正流程" show-icon>
      <template #description><ul class="error-list"><li v-for="error in preview.errors" :key="error">{{ error }}</li></ul></template>
    </a-alert>
    <div v-else-if="preview" class="preview-body">
      <section v-if="preview.route" class="route-summary">
        <strong>预计执行 {{ preview.route.actionIds?.length || 0 }} 个行为</strong>
        <div v-if="preview.route.actionIds?.length" class="action-names">
          <span v-for="id in preview.route.actionIds" :key="id">{{ nodeNames.get(id) || id }}</span>
        </div>
        <small v-else>当前条件下没有命中行为节点。</small>
      </section>
      <section v-if="preview.nodes?.length" aria-label="条件判断">
        <h3>条件判断</h3>
        <article v-for="node in preview.nodes" :key="node.nodeId" class="condition-result">
          <header><strong>{{ node.label || node.nodeId }}</strong>
            <span v-if="preview.route && !reached.has(node.nodeId)" class="status neutral">未经过</span>
            <span class="status" :class="tone(node.state)">{{ statusText(node.state) }}</span>
          </header>
          <p v-if="node.items">{{ node.operator === 'or' ? '满足至少一项即可通过' : '需要全部条件同时满足' }}</p>
          <p v-else>{{ conditionText(node) }}</p>
          <ul v-if="node.items?.length" class="condition-items">
            <li v-for="(item, index) in conditionLeaves(node.items)" :key="index">
              <span>{{ conditionText(item) }}</span><span class="status" :class="tone(item.state)">{{ statusText(item.state) }}</span>
            </li>
          </ul>
        </article>
      </section>
      <details class="raw-data"><summary>查看原始预览数据</summary><pre>{{ JSON.stringify(preview, null, 2) }}</pre></details>
    </div>
  </a-modal>

  <!-- 历史列表先给出结果与时间，展开单次运行后再解析完整节点记录。 -->
  <a-drawer :open="runsOpen" title="运行记录（仅保留最近 10 条）" width="min(620px, 100vw)" @close="emit('update:runsOpen', false)">
    <template #extra><a-button size="small" :loading="loading" @click="emit('refresh')"><ReloadOutlined />刷新记录</a-button></template>
    <a-alert v-if="error" type="error" show-icon :message="error" />
    <a-spin :spinning="loading">
      <a-empty v-if="!runs.length && !loading && !error" :image="Empty.PRESENTED_IMAGE_SIMPLE" description="这条规则还没有运行记录" />
      <article v-for="run in runs" :key="run.id" class="history-entry">
        <button class="history-toggle" type="button" :aria-expanded="expandedId === run.id" @click="toggleRun(run.id)">
          <span class="history-title"><strong>{{ run.ruleName || '自动化规则' }}</strong><small>{{ localDate(run.startedAt || run.createdAt) }}</small></span>
          <span class="status" :class="tone(run.status)">{{ statusText(run.status) }}</span>
          <DownOutlined :class="{ rotated: expandedId === run.id }" />
        </button>
        <div v-if="expandedId === run.id" class="history-detail">
          <p v-if="run.message && run.message !== '流程未配置全局条件'">{{ run.message }}</p>
          <ol v-if="expandedResult?.nodes?.length" class="node-results">
            <li v-for="node in expandedResult.nodes" :key="node.nodeId">
              <span><strong>{{ node.label || node.nodeId }}</strong><small v-if="node.message">{{ node.message }}</small></span>
              <span class="status" :class="tone(node.status)">{{ statusText(node.status) }}</span>
            </li>
          </ol>
          <a-button v-if="['partial','failed'].includes(run.status) && expandedResult?.nodes?.some(n => n.status === 'failed')"
            size="small" :disabled="!canRetry" :loading="retrying === run.id" @click="emit('retry', run)">重试失败动作</a-button>
          <details class="raw-data"><summary>查看原始记录</summary><pre>{{ expandedResult || run.result || run }}</pre></details>
        </div>
      </article>
    </a-spin>
  </a-drawer>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { Empty } from 'ant-design-vue'
import { DownOutlined, ReloadOutlined } from '@ant-design/icons-vue'

// 编辑器持有请求状态，结果面板仅负责展开、展示和触发重试。
const props = defineProps({
  previewOpen: Boolean, runsOpen: Boolean, preview: Object, runs: { type: Array, default: () => [] },
  loading: Boolean, error: String, retrying: Number, canRetry: Boolean
})
const emit = defineEmits(['update:previewOpen', 'update:runsOpen', 'refresh', 'retry'])
const reached = computed(() => new Set(props.preview?.route?.nodeIds || []))
const nodeNames = computed(() => new Map((props.preview?.workflow?.nodes || []).map(node => [node.id, node.label])))
const expandedId = ref(null)
const toggleRun = id => { expandedId.value = expandedId.value === id ? null : id }
watch(() => props.runsOpen, () => { expandedId.value = null })
const expandedResult = computed(() => {
  const result = props.runs.find(item => item.id === expandedId.value)?.result
  if (typeof result !== 'string') return result
  try { return JSON.parse(result) } catch { return null }
})

// 条件真假、动作状态和整次运行结果共用稳定的中文标签。
const statuses = {
  true: ['满足','good'], false: ['不满足','neutral'], unknown: ['未知','warn'],
  success: ['已完成','good'], failed: ['失败','bad'], partial: ['部分完成','warn'],
  skipped_false: ['条件未满足','neutral'], skipped_unknown: ['数据未知，已跳过','warn']
}
const statusInfo = value => statuses[String(value).replace(/^condition_/, '')] || [value || '未知','neutral']
const statusText = value => statusInfo(value)[0]
const tone = value => statusInfo(value)[1]
const localDate = value => {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN', {hour12: false})
}

// 数量为零时仍显示读数，各类条件同时呈现实际值和规则的目标值。
const weekdays = ['日','一','二','三','四','五','六','日']
const operators = { eq: '=', neq: '≠', lt: '<', lte: '≤', gt: '>', gte: '≥' }
const conditionLeaves = items => items.flatMap(item => item.items ? conditionLeaves(item.items) : [item])
const conditionText = item => {
  const actual = item.actual
  if (!actual) return item.reason || '暂无读数'
  // 未知读数附上数据源给出的原因，便于区分缺少材料和账号读取失败。
  const unknownReason = actual.known === false && item.reason ? `（${item.reason}）` : ''
  // 狗粮批发线路是固定的当天记录条件，预览中直接展示实际线路和目标线路。
  if (actual.line !== undefined) return `今日狗粮批发线路 ${actual.known ? actual.line : '未知'}${unknownReason} · 要求 B 线`
  if (actual.material) {
    const target = item.comparator === 'between' ? `${item.expected} ～ ${item.maxValue}` : `${operators[item.comparator] || ''} ${item.expected ?? ''}`.trim()
    return `${actual.material} · 当前 ${actual.known ? actual.count : '未知'}${unknownReason}${target ? ' · 条件 ' + target : ''}`
  }
  if (actual.weekday != null) return `当前星期${weekdays[actual.weekday]} · 指定星期${weekdays[item.expected] || '？'}`
  if (actual.group) return `${actual.config} / ${actual.group} · 当前${actual.known ? (actual.enabled ? '开启' : '关闭') : '未知'}${unknownReason} · 要求${item.expected ? '开启' : '关闭'}`
  return item.reason || '暂无读数'
}
</script>

<style scoped>
/* 预览先显示命中行为，逐节点保留长名称与当前材料数量。 */
.preview-body, .history-detail { color: #494653; overflow-wrap: anywhere; }
.route-summary { display: grid; gap: 8px; margin: 12px 0 18px; padding: 14px 16px; background: #fdf3f7; border: 1px solid #f1dce5; border-radius: 12px; }
.action-names { display: flex; flex-wrap: wrap; gap: 6px; }
.action-names span { padding: 2px 8px; background: white; border: 1px solid #ead9e2; border-radius: 6px; }
.preview-body h3 { font-size: 15px; margin: 0 0 6px; }
.condition-result { padding: 10px 0; border-bottom: 1px solid #eceaf0; }
.condition-result header, .condition-items li, .node-results li, .history-toggle { display: flex; align-items: baseline; gap: 8px; }
.condition-result header strong, .condition-items li > span:first-child, .node-results li > span:first-child { min-width: 0; flex: 1; }
.condition-result p, .history-detail p { margin: 5px 0; }
.condition-items, .node-results, .error-list { margin: 6px 0; padding-inline-start: 16px; }
.condition-items li, .node-results li { padding: 5px 0; }
.status { flex: none; border-radius: 5px; padding: 1px 7px; font-size: 12px; }
.good { color: #146344; background: #e7f6ed; } .neutral { color: #526071; background: #edf1f5; }
.warn { color: #885706; background: #fff4d9; } .bad { color: #a22a3b; background: #fce9eb; }
/* 历史记录按需展开，原始数据供排查时查阅。 */
.history-entry { margin-bottom: 8px; border: 1px solid #e8e3ea; border-radius: 10px; }
.history-toggle { width: 100%; padding: 12px; align-items: center; text-align: left; border: 0; border-radius: inherit; background: #fff; color: #383240; cursor: pointer; }
.history-toggle:hover { background: #fcf7fa; } .rotated { transform: rotate(180deg); }
.history-title { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.history-title small, .node-results small { display: block; margin-top: 2px; color: #646878; }
.history-detail { padding: 0 14px 12px; } .node-results { padding: 0; }
.raw-data { margin-top: 12px; color: #666779; font-size: 12px; } .raw-data summary { cursor: pointer; }
.raw-data pre { max-height: 230px; padding: 12px; overflow: auto; white-space: pre-wrap; background: #f5f5f8; border-radius: 8px; }
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] :is(.preview-body,.history-entry,.history-detail){color:var(--abgi-text, #f1f5f9);border-color:var(--abgi-border, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] .preview-body :is(.route-summary,.action-names span){background:var(--abgi-surface-2, rgba(15, 23, 42, 0.72));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] .preview-body :is(h3,strong){color:var(--abgi-text, #f1f5f9)}
html[data-theme="dark"] .history-entry .history-toggle{background:var(--abgi-surface, rgba(15, 23, 36, 0.88));color:var(--abgi-text, #f1f5f9);box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30));backdrop-filter:blur(20px) saturate(180%)}
html[data-theme="dark"] .history-entry .history-toggle:hover{background:var(--abgi-surface-hover, rgba(37, 99, 235, 0.14))}
html[data-theme="dark"] :is(.preview-body,.history-entry) :is(small,.raw-data){color:var(--abgi-text-secondary, #94a3b8)}
html[data-theme="dark"] :is(.preview-body,.history-entry) .raw-data pre{background:var(--abgi-field, rgba(15, 23, 42, 0.76));color:var(--abgi-text, #f1f5f9)}

html[data-theme="dark"] :is(.preview-body,.history-entry) .condition-result{border-color:var(--abgi-border, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] :is(.preview-body,.history-entry) .status{background:var(--abgi-surface-2, rgba(15, 23, 42, 0.72))}
html[data-theme="dark"] :is(.preview-body,.history-entry) .status.good{color:var(--abgi-success, #4ade80)}
html[data-theme="dark"] :is(.preview-body,.history-entry) .status.neutral{color:var(--abgi-text-secondary, #94a3b8)}
html[data-theme="dark"] :is(.preview-body,.history-entry) .status.warn{color:var(--abgi-warning, #fbbf24)}
html[data-theme="dark"] :is(.preview-body,.history-entry) .status.bad{color:var(--abgi-danger, #f87171)}
/* 历史记录卡片使用半透明玻璃底色，详情与状态保留原有展开行为。 */
html[data-theme="dark"] .history-entry{
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  background:var(--abgi-surface, rgba(15, 23, 36, 0.88));box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30));backdrop-filter:blur(20px) saturate(180%)
}

</style>
