<template>
  <main class="maa-mobile-runner">
    <header>
      <div class="mobile-brand"><span>M</span><strong>Maa 流程</strong></div>
      <a-tag :color="setup.ready ? 'green' : 'orange'">{{ setup.ready ? '环境正常' : '环境未就绪' }}</a-tag>
    </header>

    <section class="mobile-toolbar">
      <div><strong>{{ file }}</strong><span>入口：{{ entry || '-' }}</span></div>
      <a-tooltip title="连接调试目标"><a-button :class="{ connected: runtime.initialized }" aria-label="连接目标" @click="$emit('target')"><DesktopOutlined /></a-button></a-tooltip>
      <a-button :disabled="run.status === 'running' || run.stopping || !setup.ready" type="primary" @click="$emit('run')"><PlayCircleOutlined /> 运行</a-button>
      <a-button :disabled="run.status !== 'running' || run.stopping" danger :loading="run.stopping" @click="$emit('stop')"><StopOutlined /></a-button>
    </section>

    <a-alert v-if="validation.errors.length" type="warning" show-icon :message="`流程有 ${validation.errors.length} 项预检提示`" />

    <section class="mobile-flow">
      <h2>流程步骤</h2>
      <button
        v-for="(node, index) in nodes"
        :key="node.nodeId"
        type="button"
        :class="{ current: run.currentNode === node.nodeId, failed: run.status === 'failed' && run.currentNode === node.nodeId }"
        @click="showNodeDetail(node.nodeId)"
      >
        <span class="step-index">{{ index + 1 }}</span>
        <span><strong>{{ node.label || node.nodeId }}</strong><small>{{ node.nodeId }}</small></span>
        <LoadingOutlined v-if="run.currentNode === node.nodeId && run.status === 'running'" spin />
        <CloseCircleOutlined v-else-if="run.currentNode === node.nodeId && run.status === 'failed'" />
        <RightOutlined v-else />
      </button>
    </section>

    <section class="mobile-logs">
      <header><h2>运行日志</h2><span>{{ statusLabel }} {{ run.percent ? `${run.percent}%` : '' }}</span></header>
      <div v-if="run.logs.length">
        <button v-for="item in run.logs" :key="item.id" type="button" :class="`level-${item.level}`" @click="item.nodeId && showNodeDetail(item.nodeId)">
          <span>{{ item.time }} · {{ item.nodeLabel || '流程' }}</span>
          <strong>{{ item.message }}</strong>
        </button>
      </div>
      <a-empty v-else :image="simpleImage" description="暂无运行日志" />
    </section>

    <a-drawer
      v-model:open="detailOpen"
      title="步骤详情"
      placement="right"
      width="min(360px, 100vw)"
      :body-style="{ padding: 0 }"
    >
      <div v-if="selectedNode" class="mobile-node-detail">
        <section>
          <span class="detail-label">步骤名称</span>
          <strong>{{ selectedNode.label || selectedNode.nodeId }}</strong>
        </section>
        <dl>
          <div><dt>技术 ID</dt><dd><code>{{ selectedNode.nodeId }}</code></dd></div>
          <div><dt>步骤类型</dt><dd>{{ nodeKindLabel }}</dd></div>
          <div><dt>识别方式</dt><dd>{{ recognitionLabel }}</dd></div>
          <div><dt>执行动作</dt><dd>{{ actionLabel }}</dd></div>
        </dl>
        <section class="detail-flow">
          <span class="detail-label">成功流向</span>
          <ul v-if="successTargets.length">
            <li v-for="(target, index) in successTargets" :key="`success-${index}`">{{ formatTarget(target, index) }}</li>
          </ul>
          <span v-else class="detail-empty">流程在此结束</span>
        </section>
        <section class="detail-flow error-flow">
          <span class="detail-label">失败流向</span>
          <ul v-if="errorTargets.length">
            <li v-for="(target, index) in errorTargets" :key="`error-${index}`">{{ formatTarget(target, index) }}</li>
          </ul>
          <span v-else class="detail-empty">未配置失败分支</span>
        </section>
        <details>
          <summary>查看原始参数</summary>
          <pre>{{ rawParams }}</pre>
        </details>
      </div>
    </a-drawer>
  </main>
</template>

<script setup>
import { computed, ref } from 'vue'
import { Empty } from 'ant-design-vue'
import { CloseCircleOutlined, DesktopOutlined, LoadingOutlined, PlayCircleOutlined, RightOutlined, StopOutlined } from '@ant-design/icons-vue'
import { getPipelineNodeReferences, getTargetReferenceName } from '@/utils/maa/maaPipeline.js'

const props = defineProps({
  file: { type: String, default: '' },
  entry: { type: String, default: '' },
  nodes: { type: Array, default: () => [] },
  run: { type: Object, required: true },
  setup: { type: Object, required: true },
  runtime: { type: Object, required: true },
  validation: { type: Object, required: true }
})
const emit = defineEmits(['run', 'stop', 'select', 'target'])
const simpleImage = Empty.PRESENTED_IMAGE_SIMPLE
const statusLabel = computed(() => ({ idle: '空闲', running: '运行中', success: '执行成功', failed: '执行失败', stopped: '已停止' })[props.run.status] || props.run.status)
const detailOpen = ref(false)
const selectedNodeId = ref('')
const selectedNode = computed(() => props.nodes.find((node) => node.nodeId === selectedNodeId.value) || null)

const nodeTypeLabels = {
  'launch-program': '启动 Windows 程序',
  'acquire-window': '获取窗口',
  'switch-window': '切换窗口',
  'launch-app': '启动 ADB 应用',
  'stop-app': '关闭 ADB 应用',
  'text-click': '识别文字并点击',
  'image-click': '识别图片并点击',
  'coordinate-click': '点击坐标',
  'input-text': '输入文本',
  key: '按键',
  wait: '等待',
  loop: '循环',
  custom: 'Maa 自定义节点'
}

const parameterType = (value, fallback = '-') => {
  if (typeof value === 'string') return value || fallback
  if (value && typeof value === 'object') return value.type || value.name || fallback
  return fallback
}

const nodeKindLabel = computed(() => nodeTypeLabels[selectedNode.value?.kind] || selectedNode.value?.kind || 'Maa 自定义节点')
const recognitionLabel = computed(() => parameterType(selectedNode.value?.recognition || selectedNode.value?.params?.recognition, 'DirectHit'))
const actionLabel = computed(() => parameterType(selectedNode.value?.action || selectedNode.value?.params?.action, 'DoNothing'))
const successTargets = computed(() => selectedNode.value ? getPipelineNodeReferences(selectedNode.value, 'next').references : [])
const errorTargets = computed(() => selectedNode.value ? getPipelineNodeReferences(selectedNode.value, 'onError').references : [])
const rawParams = computed(() => JSON.stringify(selectedNode.value?.params || {}, null, 2))

const formatTarget = (target, index) => {
  const name = getTargetReferenceName(target) || '动态锚点'
  const suffix = []
  if (target && typeof target === 'object') {
    if (target.jump_back === true) suffix.push('JumpBack')
    if (target.anchor !== undefined) suffix.push(`Anchor: ${String(target.anchor)}`)
  }
  return `${index + 1}. ${name}${suffix.length ? `（${suffix.join('，')}）` : ''}`
}

const showNodeDetail = (nodeId) => {
  if (!props.nodes.some((node) => node.nodeId === nodeId)) return
  selectedNodeId.value = nodeId
  detailOpen.value = true
  emit('select', nodeId)
}
</script>

<style scoped>
.maa-mobile-runner { min-height: 100vh; padding-bottom: 24px; color: #172033; background: #f4f7fa; }
.maa-mobile-runner > header { display: flex; min-height: 54px; align-items: center; justify-content: space-between; gap: 8px; padding: 8px 12px; border-bottom: 1px solid #cbd5e1; background: #fff; }
.mobile-brand { display: flex; align-items: center; gap: 8px; }
.mobile-brand > span { display: grid; width: 32px; height: 32px; place-items: center; border-radius: 6px; color: #fff; background: #172033; font-weight: 800; }
.mobile-toolbar { display: grid; grid-template-columns: minmax(0, 1fr) 44px auto 44px; gap: 7px; align-items: center; padding: 10px 12px; background: #fff; }
.mobile-toolbar :deep(.ant-btn) { min-width: 44px; min-height: 44px; }
.mobile-toolbar > div { display: grid; min-width: 0; }
.mobile-toolbar strong,
.mobile-toolbar span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mobile-toolbar strong { font-size: 12px; }
.mobile-toolbar span { color: #64748b; font-size: 9px; }
.mobile-toolbar .connected { color: #15803d; border-color: #86efac; background: #f0fdf4; }
.maa-mobile-runner > :deep(.ant-alert) { margin: 10px 12px 0; }
.mobile-flow,
.mobile-logs { margin-top: 10px; border-top: 1px solid #e2e8f0; border-bottom: 1px solid #e2e8f0; background: #fff; }
.mobile-flow h2,
.mobile-logs > header { min-height: 38px; margin: 0; padding: 10px 12px 7px; font-size: 12px; }
.mobile-flow > button { display: grid; width: 100%; min-height: 58px; grid-template-columns: 32px minmax(0, 1fr) 20px; gap: 9px; align-items: center; padding: 8px 12px; border: 0; border-top: 1px solid #edf1f5; color: #334155; background: #fff; text-align: left; }
.mobile-flow > button.current { background: #eff6ff; }
.mobile-flow > button.failed { color: #b91c1c; background: #fff7f7; }
.step-index { display: grid; width: 28px; height: 28px; place-items: center; border-radius: 50%; color: #1d4ed8; background: #dbeafe; font-size: 10px; font-weight: 800; }
.mobile-flow button > span:nth-child(2) { display: grid; min-width: 0; }
.mobile-flow strong,
.mobile-flow small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mobile-flow strong { font-size: 11px; }
.mobile-flow small { color: #64748b; font-size: 9px; }
.mobile-logs > header { display: flex; align-items: center; justify-content: space-between; }
.mobile-logs h2 { margin: 0; font-size: 12px; }
.mobile-logs header span { color: #1d4ed8; font-size: 10px; }
.mobile-logs > div > button { display: grid; width: 100%; gap: 3px; padding: 8px 12px; border: 0; border-top: 1px solid #edf1f5; color: #334155; background: #fff; text-align: left; }
.mobile-logs button.level-error { background: #fff7f7; }
.mobile-logs button > span { color: #64748b; font-size: 9px; }
.mobile-logs button > strong { font-size: 10px; line-height: 15px; }
.mobile-node-detail { color: #172033; }
.mobile-node-detail > section,
.mobile-node-detail > dl,
.mobile-node-detail > details { margin: 0; padding: 14px 16px; border-bottom: 1px solid #e2e8f0; }
.mobile-node-detail > section:first-child { display: grid; gap: 4px; background: #f8fafc; }
.mobile-node-detail > section:first-child strong { overflow-wrap: anywhere; font-size: 15px; }
.detail-label { color: #64748b; font-size: 10px; font-weight: 700; }
.mobile-node-detail dl > div { display: grid; min-height: 38px; grid-template-columns: 82px minmax(0, 1fr); align-items: start; gap: 10px; padding: 8px 0; }
.mobile-node-detail dl > div + div { border-top: 1px solid #edf1f5; }
.mobile-node-detail dt { color: #64748b; font-size: 11px; }
.mobile-node-detail dd { min-width: 0; margin: 0; overflow-wrap: anywhere; font-size: 11px; }
.mobile-node-detail code { color: #334155; font-size: 10px; }
.detail-flow { display: grid; gap: 8px; }
.detail-flow ul { display: grid; gap: 5px; margin: 0; padding: 0; list-style: none; }
.detail-flow li { padding: 7px 8px; border-radius: 4px; color: #1d4ed8; background: #eff6ff; font-size: 10px; overflow-wrap: anywhere; }
.error-flow li { color: #b91c1c; background: #fff7f7; }
.detail-empty { color: #94a3b8; font-size: 10px; }
.mobile-node-detail summary { min-height: 44px; cursor: pointer; color: #475569; font-size: 11px; line-height: 44px; }
.mobile-node-detail pre { max-height: 360px; margin: 0; overflow: auto; color: #334155; font-size: 10px; line-height: 16px; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>

<style>
html[data-theme="dark"] .maa-mobile-runner {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-bg-gradient: #090f1b;
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #111c2c;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-accent: #3b82f6;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-accent-text: #60a5fa;
  --abgi-success: #86efac;
  --abgi-warning: #fbbf24;
  --abgi-danger: #fca5a5;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-mobile-runner { color: var(--abgi-text); background: var(--abgi-bg-gradient); }
html[data-theme="dark"] .maa-mobile-runner :is(header, .mobile-toolbar, .mobile-flow, .mobile-logs, .mobile-flow > button, .mobile-logs > div > button) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-mobile-runner .mobile-brand > span,
html[data-theme="dark"] .maa-mobile-runner .step-index { color: var(--abgi-text); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-mobile-runner :is(.mobile-flow > button.current, .mobile-flow > button.failed, .mobile-logs button.level-error) { background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-mobile-runner .mobile-flow > button.failed { color: var(--abgi-danger); }
html[data-theme="dark"] .maa-mobile-runner :is(.mobile-toolbar span, .mobile-flow small, .mobile-logs button > span) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-mobile-runner .mobile-logs header span { color: var(--abgi-accent-text); }
html[data-theme="dark"] .maa-mobile-runner .mobile-toolbar .connected { color: var(--abgi-success); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
html[data-theme="dark"] .mobile-node-detail { color: var(--abgi-text); background: var(--abgi-surface-solid); }
html[data-theme="dark"] .mobile-node-detail :is(section, dl, details, dl > div + div) { border-color: var(--abgi-border); }
html[data-theme="dark"] .mobile-node-detail > section:first-child,
html[data-theme="dark"] .mobile-node-detail .detail-flow li { color: var(--abgi-text); background: var(--abgi-surface-2); }
html[data-theme="dark"] .mobile-node-detail :is(.detail-label, dt, .detail-empty, summary) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .mobile-node-detail :is(code, pre) { color: var(--abgi-text); }
html[data-theme="dark"] .mobile-node-detail .error-flow li { color: var(--abgi-danger); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-mobile-runner .mobile-flow > button.current { background: var(--abgi-accent-soft); border-color: var(--abgi-accent); color: var(--abgi-accent-text); }
</style>
