<template>
  <section class="maa-run-dock" :class="{ collapsed }" :style="{ height: `${collapsed ? 42 : height}px` }">
    <div class="resize-handle" title="拖动调整面板高度" @pointerdown="startResize"></div>
    <header>
      <button
        v-for="tab in tabs"
        :key="tab.key"
        type="button"
        class="dock-tab"
        :class="{ active: activeTab === tab.key }"
        @click="selectTab(tab.key)"
      >
        <component :is="tab.icon" /> {{ tab.label }}
        <span v-if="tab.count">{{ tab.count }}</span>
      </button>
      <div class="job-summary">
        <span v-if="run.jobId">#{{ run.jobId }}</span>
        <strong>{{ statusLabel }}</strong>
        <span v-if="run.currentNodeLabel">{{ run.currentNodeLabel }}</span>
        <a-progress v-if="run.status === 'running'" :percent="run.percent" :show-info="false" size="small" />
        <span v-if="run.syncing" class="syncing"><SyncOutlined spin /> 状态同步中</span>
      </div>
      <a-tooltip :title="collapsed ? '展开底部面板' : '收起底部面板'">
        <button class="collapse-button" type="button" :aria-label="collapsed ? '展开底部面板' : '收起底部面板'" @click="collapsed = !collapsed">
          <DownOutlined v-if="collapsed" /><UpOutlined v-else />
        </button>
      </a-tooltip>
    </header>

    <div v-show="!collapsed" class="dock-body">
      <div v-if="activeTab === 'logs'" class="logs-pane">
        <div class="pane-tools">
          <span>{{ run.logs.length ? `已记录 ${run.logs.length} 条运行事件` : '运行后将在这里显示每个步骤的状态' }}</span>
          <a-button size="small" :disabled="!run.logs.length" @click="copyLogs"><CopyOutlined /> 复制</a-button>
          <a-button size="small" :disabled="!run.logs.length" @click="$emit('clear-logs')"><DeleteOutlined /> 清空</a-button>
        </div>
        <div v-if="run.logs.length" class="log-list">
          <button
            v-for="item in run.logs"
            :key="item.id"
            type="button"
            class="log-row"
            :class="`level-${item.level}`"
            @click="item.nodeId && $emit('locate', item.nodeId)"
          >
            <span class="log-time">{{ item.time }}</span>
            <span class="log-level">{{ levelLabel(item.level) }}</span>
            <strong :title="item.nodeLabel">{{ item.nodeLabel || '流程' }}</strong>
            <span v-if="item.windowAlias" class="window-alias">{{ item.windowAlias }}</span>
            <span class="log-message">{{ item.message }}</span>
          </button>
        </div>
        <a-empty v-else :image="simpleImage" description="暂无运行日志" />
      </div>

      <div v-else-if="activeTab === 'problems'" class="problem-pane">
        <button
          v-for="item in validation.errors"
          :key="`${item.stepId}-${item.path}-${item.code}`"
          type="button"
          class="problem-row"
          :class="`level-${item.level}`"
          @click="item.stepId && $emit('locate', item.stepId)"
        >
          <span><CloseCircleOutlined v-if="item.level === 'error'" /><WarningOutlined v-else /></span>
          <strong>{{ nodeLabel(item.stepId) || '流程设置' }}</strong>
          <span>{{ item.message }}</span>
          <code>{{ item.path }}</code>
        </button>
        <a-result v-if="!validation.errors.length" status="success" title="未发现问题" sub-title="流程入口、节点参数和资源引用均可用" />
      </div>

      <div v-else class="window-pane">
        <section>
          <h3>当前运行目标</h3>
          <dl>
            <div><dt>连接状态</dt><dd>{{ runtime.initialized ? '已连接' : '未连接外部目标' }}</dd></div>
            <div><dt>控制方式</dt><dd>{{ runtime.controller || '-' }}</dd></div>
            <div><dt>目标</dt><dd>{{ runtime.windowTitle || '-' }}</dd></div>
            <div><dt>当前窗口别名</dt><dd>{{ run.currentWindowAlias || '-' }}</dd></div>
          </dl>
        </section>
        <section>
          <h3>流程窗口别名</h3>
          <div class="alias-list">
            <span v-for="alias in aliases" :key="alias"><DesktopOutlined /> {{ alias }}</span>
            <span v-if="!aliases.length">流程尚未获取窗口</span>
          </div>
        </section>
        <section>
          <h3>运行变量</h3>
          <dl>
            <div><dt>当前节点</dt><dd>{{ run.currentNode || '-' }}</dd></div>
            <div><dt>失败字段</dt><dd>{{ run.failedPath || '-' }}</dd></div>
            <div><dt>任务状态</dt><dd>{{ statusLabel }}</dd></div>
          </dl>
        </section>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { Empty, message } from 'ant-design-vue'
import {
  CloseCircleOutlined,
  CopyOutlined,
  DeleteOutlined,
  DesktopOutlined,
  DownOutlined,
  FileSearchOutlined,
  ProfileOutlined,
  SyncOutlined,
  UpOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'

const props = defineProps({
  run: { type: Object, required: true },
  runtime: { type: Object, required: true },
  validation: { type: Object, required: true },
  aliases: { type: Array, default: () => [] },
  height: { type: Number, default: 230 },
  getNodeLabel: { type: Function, default: (value) => value }
})

const emit = defineEmits(['update:height', 'locate', 'clear-logs'])
const activeTab = ref('logs')
// 空日志不抢占主编辑区，用户可随时展开查看运行状态。
const collapsed = ref(true)
const simpleImage = Empty.PRESENTED_IMAGE_SIMPLE
let resizeState = null

const tabs = computed(() => [
  { key: 'logs', label: '运行日志', icon: ProfileOutlined, count: props.run.logs.length },
  { key: 'problems', label: '预检问题', icon: FileSearchOutlined, count: props.validation.errors.length },
  { key: 'windows', label: '窗口与变量', icon: DesktopOutlined, count: props.aliases.length }
])
const statusLabel = computed(() => ({ idle: '空闲', running: '运行中', success: '执行成功', failed: '执行失败', stopped: '已停止' })[props.run.status] || props.run.status)
const nodeLabel = (nodeId) => props.getNodeLabel(nodeId)
const levelLabel = (level) => ({ error: '错误', warn: '警告', warning: '警告', success: '成功', info: '信息' })[level] || level

const selectTab = (key) => {
  activeTab.value = key
  collapsed.value = false
}

const copyLogs = async () => {
  const value = props.run.logs.map((item) => `[${item.time}] [${levelLabel(item.level)}]${item.nodeLabel ? ` [${item.nodeLabel}]` : ''} ${item.message}`).join('\n')
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    message.success('运行日志已复制')
  } catch {
    message.warning('浏览器无法访问剪贴板')
  }
}

const handleResize = (event) => {
  if (!resizeState) return
  const next = Math.max(150, Math.min(window.innerHeight * 0.55, resizeState.height + resizeState.y - event.clientY))
  emit('update:height', Math.round(next))
}
const stopResize = () => {
  resizeState = null
  window.removeEventListener('pointermove', handleResize)
  window.removeEventListener('pointerup', stopResize)
}
const startResize = (event) => {
  if (collapsed.value) return
  resizeState = { y: event.clientY, height: props.height }
  window.addEventListener('pointermove', handleResize)
  window.addEventListener('pointerup', stopResize)
}

onBeforeUnmount(stopResize)
</script>

<style scoped>
.maa-run-dock {
  position: relative;
  display: grid;
  min-width: 0;
  min-height: 0;
  grid-template-rows: 42px minmax(0, 1fr);
  border-top: 1px solid #cbd5e1;
  background: #fff;
}

.maa-run-dock.collapsed { grid-template-rows: 42px 0; }
.resize-handle { position: absolute; z-index: 5; top: -3px; right: 0; left: 0; height: 6px; cursor: ns-resize; }
header { display: flex; min-width: 0; align-items: center; gap: 4px; padding: 0 9px; border-bottom: 1px solid #e2e8f0; }
.dock-tab { align-self: stretch; min-height: 42px; padding: 0 10px; border: 0; border-bottom: 2px solid transparent; color: #64748b; background: transparent; font-size: 11px; }
.dock-tab.active { border-bottom-color: #2563eb; color: #1d4ed8; font-weight: 700; }
.dock-tab span { margin-left: 3px; padding: 1px 4px; border-radius: 4px; background: #f1f5f9; font-size: 9px; }
.job-summary { display: flex; min-width: 0; align-items: center; gap: 8px; margin-left: auto; color: #64748b; font-size: 10px; }
.job-summary strong { color: #1d4ed8; }
.job-summary > span { overflow: hidden; max-width: 180px; text-overflow: ellipsis; white-space: nowrap; }
.job-summary :deep(.ant-progress) { width: 100px; margin: 0; }
.syncing { color: #b45309; }
.collapse-button { width: 34px; height: 34px; border: 0; color: #64748b; background: transparent; }
.dock-body { min-height: 0; overflow: hidden; }
.logs-pane,
.problem-pane,
.window-pane { height: 100%; min-height: 0; overflow: auto; }
.logs-pane { display: grid; grid-template-rows: 34px minmax(0, 1fr); }
.pane-tools { display: flex; align-items: center; gap: 6px; padding: 3px 10px; border-bottom: 1px solid #e2e8f0; color: #64748b; font-size: 10px; }
.pane-tools > span { flex: 1; }
.log-list { min-height: 0; overflow: auto; }
.log-row { display: grid; width: 100%; min-height: 31px; grid-template-columns: 72px 42px minmax(110px, 170px) auto minmax(180px, 1fr); gap: 8px; align-items: center; padding: 4px 11px; border: 0; border-bottom: 1px solid #edf1f5; color: #334155; background: #fff; font-size: 10px; text-align: left; }
.log-row:hover { background: #f8fafc; }
.log-row.level-error { background: #fff7f7; }
.log-row.level-warn,
.log-row.level-warning { background: #fffbeb; }
.log-time { color: #94a3b8; font-variant-numeric: tabular-nums; }
.log-level { justify-self: start; padding: 2px 4px; border-radius: 3px; color: #1d4ed8; background: #eff6ff; font-weight: 700; }
.level-error .log-level { color: #b91c1c; background: #fee2e2; }
.level-warn .log-level,
.level-warning .log-level { color: #b45309; background: #fef3c7; }
.level-success .log-level { color: #15803d; background: #dcfce7; }
.log-row strong,
.log-message { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.window-alias { padding: 2px 5px; border-radius: 4px; color: #0f766e; background: #f0fdfa; }
.problem-row { display: grid; width: 100%; min-height: 42px; grid-template-columns: 24px 150px minmax(200px, 1fr) minmax(130px, 240px); gap: 8px; align-items: center; padding: 6px 12px; border: 0; border-bottom: 1px solid #e2e8f0; color: #334155; background: #fff; font-size: 10px; text-align: left; }
.problem-row:hover { background: #f8fafc; }
.problem-row.level-error > span:first-child { color: #dc2626; }
.problem-row.level-warning > span:first-child { color: #d97706; }
.problem-row code { overflow: hidden; color: #64748b; text-overflow: ellipsis; white-space: nowrap; }
.window-pane { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0; }
.window-pane section { min-width: 0; padding: 12px 16px; border-right: 1px solid #e2e8f0; }
.window-pane h3 { margin: 0 0 8px; color: #334155; font-size: 11px; }
.window-pane dl { display: grid; gap: 5px; margin: 0; }
.window-pane dl div { display: grid; grid-template-columns: 90px minmax(0, 1fr); gap: 8px; font-size: 10px; }
.window-pane dt { color: #64748b; }
.window-pane dd { overflow: hidden; margin: 0; color: #172033; text-overflow: ellipsis; white-space: nowrap; }
.alias-list { display: flex; flex-wrap: wrap; gap: 6px; }
.alias-list span { padding: 4px 7px; border-radius: 4px; color: #0f766e; background: #f0fdfa; font-size: 10px; }

@media (max-width: 800px) {
  .job-summary > span:not(.syncing),
  .job-summary :deep(.ant-progress) { display: none; }
  .dock-tab { padding-inline: 7px; }
  .log-row { grid-template-columns: 62px 38px minmax(90px, 130px) minmax(150px, 1fr); }
  .window-alias { display: none; }
  .window-pane { grid-template-columns: 1fr; }
}
</style>

<style>
html[data-theme="dark"] .maa-run-dock {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-success: #86efac;
  --abgi-warning: #fbbf24;
  --abgi-danger: #fca5a5;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-run-dock { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-run-dock :is(header, .pane-tools, .window-pane section) { border-color: var(--abgi-border); }
html[data-theme="dark"] .maa-run-dock :is(.dock-tab, .job-summary, .collapse-button, .pane-tools, .log-time, .problem-row code, .window-pane dt) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-run-dock :is(.dock-tab.active, .job-summary strong) { color: var(--abgi-text); }
html[data-theme="dark"] .maa-run-dock .dock-tab.active { border-color: var(--abgi-accent); color: var(--abgi-accent-text); }
html[data-theme="dark"] .maa-run-dock .syncing { color: var(--abgi-warning); }
html[data-theme="dark"] .maa-run-dock :is(.log-row, .problem-row) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-run-dock :is(.log-row:hover, .log-row.level-error, .log-row.level-warn, .log-row.level-warning, .problem-row:hover, .dock-tab span, .log-level, .window-alias, .alias-list span) { color: var(--abgi-text); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-run-dock .level-error .log-level { color: var(--abgi-danger); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-run-dock :is(.level-warn .log-level, .level-warning .log-level) { color: var(--abgi-warning); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-run-dock .level-success .log-level { color: var(--abgi-success); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-run-dock .problem-row.level-error > span:first-child { color: var(--abgi-danger); }
html[data-theme="dark"] .maa-run-dock .problem-row.level-warning > span:first-child { color: var(--abgi-warning); }
html[data-theme="dark"] .maa-run-dock :is(.window-pane h3, .window-pane dd) { color: var(--abgi-text); }
html[data-theme="dark"] .maa-run-dock :is(.log-row:hover, .problem-row:hover) { background: var(--abgi-surface-hover); }
</style>
