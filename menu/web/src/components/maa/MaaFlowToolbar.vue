<template>
  <header class="maa-flow-toolbar">
    <div class="brand">
      <span class="brand-mark">M</span>
      <span><strong>Maa 流程工作台</strong><small>桌面自动化</small></span>
    </div>

    <a-auto-complete
      v-model:value="fileInput"
      class="file-select"
      :options="fileOptions"
      :disabled="locked"
      placeholder="visual_pipeline.json"
      show-search
      aria-label="Pipeline 文件"
      @select="handleFileSelect"
      @blur="resetFileInput"
    />
    <a-select
      v-model:value="entryProxy"
      class="entry-select"
      :options="entryOptions"
      :disabled="locked"
      placeholder="选择入口"
      show-search
      aria-label="流程入口"
    />

    <span class="save-state" :class="{ dirty }">
      <span class="save-dot"></span>{{ dirty ? '有未保存修改' : '已保存' }}
    </span>

    <div class="toolbar-cluster compact-toggle">
      <a-tooltip title="打开节点库"><a-button aria-label="打开节点库" @click="$emit('toggle-palette')"><AppstoreAddOutlined /></a-button></a-tooltip>
      <a-tooltip title="打开属性面板"><a-button aria-label="打开属性面板" @click="$emit('toggle-inspector')"><FormOutlined /></a-button></a-tooltip>
    </div>

    <div class="toolbar-cluster">
      <a-tooltip title="撤销 Ctrl+Z"><a-button :disabled="!canUndo || locked" aria-label="撤销" @click="$emit('undo')"><UndoOutlined /></a-button></a-tooltip>
      <a-tooltip title="重做 Ctrl+Y"><a-button :disabled="!canRedo || locked" aria-label="重做" @click="$emit('redo')"><RedoOutlined /></a-button></a-tooltip>
      <a-tooltip title="自动整理画布"><a-button :disabled="locked" aria-label="自动布局" @click="$emit('layout')"><ApartmentOutlined /></a-button></a-tooltip>
    </div>

    <div class="toolbar-cluster command-cluster">
      <a-button :loading="validating" @click="$emit('validate')"><SafetyCertificateOutlined /> 预检</a-button>
      <a-button :disabled="locked" @click="$emit('test')"><ExperimentOutlined /> 测试步骤</a-button>
      <a-button type="primary" :disabled="!runReady || locked" @click="$emit('run')"><PlayCircleOutlined /> 运行</a-button>
      <a-button danger :disabled="!locked" :loading="stopping" @click="$emit('stop')"><StopOutlined /> 停止</a-button>
    </div>

    <div class="toolbar-cluster">
      <a-tooltip title="连接调试目标">
        <a-button :class="{ connected }" :disabled="locked" aria-label="连接目标" @click="$emit('target')"><DesktopOutlined /></a-button>
      </a-tooltip>
      <a-tooltip title="保存 Ctrl+S"><a-button type="primary" ghost :disabled="locked" :loading="saving" aria-label="保存" @click="$emit('save')"><SaveOutlined /></a-button></a-tooltip>
      <a-dropdown placement="bottomRight" trigger="click">
        <a-button aria-label="更多操作"><EllipsisOutlined /></a-button>
        <template #overlay>
          <a-menu @click="handleMenu">
            <a-menu-item key="new" :disabled="locked"><FileAddOutlined /> 新建流程</a-menu-item>
            <a-menu-item key="copy" :disabled="locked"><CopyOutlined /> 复制脚本</a-menu-item>
            <a-menu-item key="import" :disabled="locked"><ImportOutlined /> 导入 JSON</a-menu-item>
            <a-menu-item key="export"><ExportOutlined /> 导出 JSON</a-menu-item>
            <a-menu-item key="raw"><CodeOutlined /> 原始 JSON</a-menu-item>
            <a-menu-item key="schedule"><ClockCircleOutlined /> 创建定时任务</a-menu-item>
            <a-menu-divider />
            <a-menu-item key="delete" :disabled="locked" danger><DeleteOutlined /> 删除脚本</a-menu-item>
            <a-menu-divider />
            <a-menu-item key="settings"><SettingOutlined /> Maa 设置</a-menu-item>
          </a-menu>
        </template>
      </a-dropdown>
    </div>
  </header>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import {
  ApartmentOutlined,
  AppstoreAddOutlined,
  ClockCircleOutlined,
  CodeOutlined,
  CopyOutlined,
  DeleteOutlined,
  DesktopOutlined,
  EllipsisOutlined,
  ExperimentOutlined,
  ExportOutlined,
  FileAddOutlined,
  FormOutlined,
  ImportOutlined,
  PlayCircleOutlined,
  RedoOutlined,
  SafetyCertificateOutlined,
  SaveOutlined,
  SettingOutlined,
  StopOutlined,
  UndoOutlined
} from '@ant-design/icons-vue'

const props = defineProps({
  file: { type: String, default: '' },
  files: { type: Array, default: () => [] },
  entry: { type: String, default: '' },
  entryOptions: { type: Array, default: () => [] },
  dirty: { type: Boolean, default: false },
  canUndo: { type: Boolean, default: false },
  canRedo: { type: Boolean, default: false },
  locked: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  validating: { type: Boolean, default: false },
  stopping: { type: Boolean, default: false },
  connected: { type: Boolean, default: false },
  runReady: { type: Boolean, default: true }
})

const emit = defineEmits([
  'update:entry',
  'load',
  'new',
  'copy',
  'delete',
  'import',
  'export',
  'save',
  'undo',
  'redo',
  'layout',
  'validate',
  'test',
  'run',
  'stop',
  'target',
  'raw',
  'schedule',
  'settings',
  'toggle-palette',
  'toggle-inspector'
])

// 文件搜索文本只用于筛选，加载成功前不能改写工作台的权威文件名。
const fileInput = ref(props.file)
watch(() => props.file, (value) => { fileInput.value = value })
const resetFileInput = () => { fileInput.value = props.file }
const handleFileSelect = (value) => {
  emit('load', value)
  resetFileInput()
}
const entryProxy = computed({ get: () => props.entry, set: (value) => emit('update:entry', value) })
const fileOptions = computed(() => props.files.map((value) => ({ value })))
const handleMenu = ({ key }) => emit(key)
</script>

<style scoped>
.maa-flow-toolbar {
  display: flex;
  min-width: 0;
  min-height: 56px;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  border-bottom: 1px solid #cbd5e1;
  background: #fff;
  box-shadow: 0 2px 8px rgba(15, 23, 42, 0.05);
}

.brand {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 8px;
  margin-right: 4px;
}

.brand-mark {
  display: grid;
  width: 32px;
  height: 32px;
  place-items: center;
  border-radius: 6px;
  color: #fff;
  background: #172033;
  font-weight: 800;
}

.brand > span:last-child { display: grid; }
.brand strong { color: #172033; font-size: 13px; line-height: 17px; }
.brand small { color: #64748b; font-size: 9px; }
.file-select { width: clamp(150px, 16vw, 230px); }
.entry-select { width: clamp(135px, 13vw, 190px); }

.save-state {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 5px;
  color: #64748b;
  font-size: 10px;
  white-space: nowrap;
}

.save-dot { width: 7px; height: 7px; border-radius: 50%; background: #16a34a; }
.save-state.dirty { color: #b45309; }
.save-state.dirty .save-dot { background: #d97706; }
.toolbar-cluster { display: flex; flex: 0 0 auto; align-items: center; gap: 4px; }
.command-cluster { margin-left: auto; }
.compact-toggle { display: none; }
.connected { color: #15803d; border-color: #86efac; background: #f0fdf4; }

@media (max-width: 1380px) {
  .brand small,
  .save-state { display: none; }
  .command-cluster :deep(.ant-btn) { padding-inline: 9px; }
}

@media (max-width: 1180px) {
  .compact-toggle { display: flex; }
  .brand > span:last-child { display: none; }
  .command-cluster :deep(.ant-btn:not(.ant-btn-primary):not(.ant-btn-dangerous)) span:not(.anticon) { display: none; }
}

@media (max-width: 900px) {
  .maa-flow-toolbar { flex-wrap: wrap; }
  .file-select { flex: 1 1 180px; }
  .entry-select { flex: 1 1 150px; }
  .command-cluster { margin-left: 0; }
}
</style>

<style>
html[data-theme="dark"] .maa-flow-toolbar {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-accent: #3b82f6;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-accent-text: #60a5fa;
  --abgi-success: #86efac;
  --abgi-warning: #fbbf24;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-flow-toolbar { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-flow-toolbar .brand-mark { color: var(--abgi-accent-text); background: var(--abgi-accent-soft); }
html[data-theme="dark"] .maa-flow-toolbar .brand strong { color: var(--abgi-text); }
html[data-theme="dark"] .maa-flow-toolbar :is(.brand small, .save-state) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-flow-toolbar .save-state.dirty { color: var(--abgi-warning); }
html[data-theme="dark"] .maa-flow-toolbar .connected { color: var(--abgi-success); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
</style>
