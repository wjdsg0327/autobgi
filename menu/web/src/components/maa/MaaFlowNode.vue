<template>
  <div v-if="data.virtual" class="maa-anchor-node">
    <Handle type="target" :position="Position.Top" />
    <LinkOutlined />
    <span>{{ data.label }}</span>
  </div>
  <article
    v-else
    class="maa-flow-node"
    :class="[
      `tone-${data.tone || 'advanced'}`,
      { selected, 'has-error': data.issueLevel === 'error', 'has-warning': data.issueLevel === 'warning', running: data.runStatus === 'running', failed: data.runStatus === 'failed', completed: data.runStatus === 'success' }
    ]"
  >
    <Handle id="target" type="target" :position="Position.Top" />
    <header>
      <span class="node-icon"><component :is="icon" /></span>
      <span class="node-title">
        <strong :title="data.label">{{ data.label }}</strong>
        <code :title="id">{{ id }}</code>
      </span>
      <span v-if="data.runStatus === 'running'" class="state running-state"><LoadingOutlined spin /> 运行中</span>
      <span v-else-if="data.runStatus === 'failed'" class="state failed-state"><CloseCircleOutlined /> 失败</span>
      <span v-else-if="data.runStatus === 'success'" class="state completed-state"><CheckCircleOutlined /> 完成</span>
      <span v-else-if="data.issueLevel === 'error'" class="state error-state"><ExclamationCircleOutlined /> {{ data.issueCount }}</span>
      <span v-else-if="data.issueLevel === 'warning'" class="state warning-state"><WarningOutlined /> {{ data.issueCount }}</span>
      <span v-else class="state ready-state"><CheckCircleOutlined /> 就绪</span>
    </header>
    <div class="node-meta">
      <span>{{ data.kindLabel }}</span>
      <span v-if="data.windowAlias"><DesktopOutlined /> {{ data.windowAlias }}</span>
      <span v-else>{{ data.windowHint || '未绑定窗口' }}</span>
    </div>
    <div class="handle-label success-label">成功</div>
    <div class="handle-label error-label">失败</div>
    <Handle id="next" class="success-handle" type="source" :position="Position.Bottom" />
    <Handle id="on_error" class="error-handle" type="source" :position="Position.Bottom" />
  </article>
</template>

<script setup>
import { computed } from 'vue'
import { Handle, Position } from '@vue-flow/core'
import {
  AimOutlined,
  AppstoreOutlined,
  CheckCircleOutlined,
  CloseCircleOutlined,
  CodeOutlined,
  DesktopOutlined,
  EditOutlined,
  ExclamationCircleOutlined,
  FileImageOutlined,
  HourglassOutlined,
  KeyOutlined,
  LinkOutlined,
  LoadingOutlined,
  PlayCircleOutlined,
  RedoOutlined,
  SearchOutlined,
  SwapOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'

const props = defineProps({
  id: { type: String, required: true },
  data: { type: Object, required: true },
  selected: { type: Boolean, default: false }
})

const icons = {
  'launch-program': PlayCircleOutlined,
  'acquire-window': DesktopOutlined,
  'switch-window': SwapOutlined,
  'launch-app': AppstoreOutlined,
  'stop-app': CloseCircleOutlined,
  'text-click': SearchOutlined,
  'image-click': FileImageOutlined,
  'coordinate-click': AimOutlined,
  'input-text': EditOutlined,
  key: KeyOutlined,
  wait: HourglassOutlined,
  loop: RedoOutlined,
  custom: CodeOutlined
}

const icon = computed(() => icons[props.data.kind] || CodeOutlined)
</script>

<style scoped>
.maa-flow-node {
  position: relative;
  width: 228px;
  min-height: 108px;
  padding: 13px 13px 18px;
  border: 1px solid #cbd5e1;
  border-left: 4px solid #64748b;
  border-radius: 7px;
  background: #fff;
  box-shadow: 0 5px 15px rgba(15, 23, 42, 0.08);
  color: #172033;
  transition: border-color 120ms ease, box-shadow 120ms ease, transform 120ms ease;
}

.maa-flow-node:hover {
  border-color: #94a3b8;
  box-shadow: 0 8px 22px rgba(15, 23, 42, 0.13);
}

.maa-flow-node.selected {
  border-color: #2563eb;
  box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.18), 0 8px 22px rgba(15, 23, 42, 0.13);
}

.maa-flow-node.tone-window { border-left-color: #0891b2; }
.maa-flow-node.tone-recognition { border-left-color: #2563eb; }
.maa-flow-node.tone-input { border-left-color: #7c3aed; }
.maa-flow-node.tone-flow { border-left-color: #d97706; }
.maa-flow-node.tone-advanced { border-left-color: #64748b; }
.maa-flow-node.has-error,
.maa-flow-node.failed { border-color: #dc2626; }
.maa-flow-node.has-warning { border-color: #d97706; }
.maa-flow-node.completed { border-color: #16a34a; }
.maa-flow-node.running { box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.2), 0 8px 22px rgba(15, 23, 42, 0.13); }

header {
  display: flex;
  align-items: flex-start;
  gap: 9px;
}

.node-icon {
  display: grid;
  flex: 0 0 30px;
  width: 30px;
  height: 30px;
  place-items: center;
  border-radius: 6px;
  color: #1d4ed8;
  background: #eff6ff;
  font-size: 16px;
}

.tone-window .node-icon { color: #0e7490; background: #ecfeff; }
.tone-input .node-icon { color: #6d28d9; background: #f5f3ff; }
.tone-flow .node-icon { color: #b45309; background: #fffbeb; }
.tone-advanced .node-icon { color: #475569; background: #f1f5f9; }

.node-title {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: 2px;
}

.node-title strong,
.node-title code {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-title strong {
  font-size: 13px;
  line-height: 18px;
}

.node-title code {
  color: #64748b;
  font-size: 10px;
}

.state {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 3px;
  font-size: 10px;
  font-weight: 700;
}

.ready-state,
.completed-state { color: #15803d; }
.running-state { color: #1d4ed8; }
.failed-state,
.error-state { color: #b91c1c; }
.warning-state { color: #b45309; }

.node-meta {
  display: flex;
  min-width: 0;
  gap: 6px;
  margin-top: 12px;
}

.node-meta span {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 3px;
  overflow: hidden;
  padding: 3px 6px;
  border-radius: 4px;
  color: #475569;
  background: #f1f5f9;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-meta span:last-child { color: #0f766e; background: #f0fdfa; }

.handle-label {
  position: absolute;
  bottom: 2px;
  color: #64748b;
  font-size: 9px;
  line-height: 12px;
}

.success-label { left: 62px; }
.error-label { right: 56px; color: #b91c1c; }

:deep(.vue-flow__handle) {
  width: 10px;
  height: 10px;
  border: 2px solid #fff;
  background: #2563eb;
}

:deep(.success-handle) { left: 39%; }
:deep(.error-handle) { right: 35%; left: auto; background: #dc2626; }

.maa-anchor-node {
  display: flex;
  width: 170px;
  min-height: 56px;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border: 1px dashed #0f766e;
  border-radius: 7px;
  color: #0f766e;
  background: #f0fdfa;
  font-size: 11px;
  font-weight: 700;
  overflow-wrap: anywhere;
}
</style>

<style>
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-flow-node {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-field: rgba(15, 23, 42, 0.76);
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
html[data-theme="dark"] :is(.maa-flow-node, .maa-anchor-node) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
/* 悬停时保留深色底层，避免背景连线透过节点文字。 */
html[data-theme="dark"] .maa-flow-node:hover { border-color: var(--abgi-accent); background: var(--abgi-field); }
html[data-theme="dark"] .maa-flow-node.selected { border-color: var(--abgi-accent); box-shadow: var(--abgi-shadow), 0 0 0 2px var(--abgi-accent-soft); }
html[data-theme="dark"] .maa-flow-node :is(.node-icon, .node-meta span, .node-meta span:last-child) { color: var(--abgi-text); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-flow-node :is(.node-title code, .handle-label) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-flow-node :is(.ready-state, .completed-state) { color: var(--abgi-success); }
html[data-theme="dark"] .maa-flow-node .running-state { color: var(--abgi-accent-text); }
html[data-theme="dark"] .maa-flow-node :is(.failed-state, .error-state, .error-label) { color: var(--abgi-danger); }
html[data-theme="dark"] .maa-flow-node .warning-state { color: var(--abgi-warning); }
html[data-theme="dark"] .maa-flow-node.has-error,
html[data-theme="dark"] .maa-flow-node.failed { border-color: var(--abgi-danger); }
html[data-theme="dark"] .maa-flow-node.has-warning { border-color: var(--abgi-warning); }
html[data-theme="dark"] .maa-flow-node.completed { border-color: var(--abgi-success); }
html[data-theme="dark"] :is(.maa-flow-node, .maa-anchor-node) .vue-flow__handle { border-color: var(--abgi-surface-solid); }
</style>
