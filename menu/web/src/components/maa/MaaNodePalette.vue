<template>
  <aside class="maa-node-palette">
    <header>
      <div>
        <h2>节点库</h2>
        <span>点击添加或拖入画布</span>
      </div>
      <a-input v-model:value="query" allow-clear placeholder="搜索操作" aria-label="搜索 Maa 节点">
        <template #prefix><SearchOutlined /></template>
      </a-input>
    </header>

    <div class="palette-scroll">
      <section v-for="group in groups" :key="group.name" class="palette-group">
        <div class="group-title">
          <strong>{{ group.name }}</strong>
          <span>{{ group.items.length }}</span>
        </div>
        <button
          v-for="item in group.items"
          :key="item.kind"
          type="button"
          class="palette-node"
          :class="`tone-${item.tone}`"
          :disabled="disabled"
          draggable="true"
          @click="$emit('add', item.kind)"
          @dragstart="startDrag($event, item.kind)"
        >
          <span class="palette-icon"><component :is="iconFor(item.kind)" /></span>
          <span class="palette-copy">
            <strong>{{ item.label }}</strong>
            <small>{{ item.description }}</small>
          </span>
          <PlusOutlined class="add-icon" />
        </button>
      </section>
      <a-empty v-if="!groups.length" :image="simpleImage" description="没有匹配的节点" />
    </div>
  </aside>
</template>

<script setup>
import { computed, ref } from 'vue'
import { Empty } from 'ant-design-vue'
import {
  AimOutlined,
  AppstoreOutlined,
  CloseCircleOutlined,
  CodeOutlined,
  DesktopOutlined,
  EditOutlined,
  FileImageOutlined,
  HourglassOutlined,
  KeyOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  RedoOutlined,
  SearchOutlined,
  SwapOutlined
} from '@ant-design/icons-vue'
import { MAA_NODE_KINDS } from '@/composables/useMaaWorkbench.js'

defineProps({ disabled: { type: Boolean, default: false } })
defineEmits(['add'])

const query = ref('')
const simpleImage = Empty.PRESENTED_IMAGE_SIMPLE
const groupOrder = ['程序与窗口', '识别', '鼠标键盘', '流程控制', '高级扩展']

const groups = computed(() => {
  const keyword = query.value.trim().toLowerCase()
  const filtered = MAA_NODE_KINDS.filter((item) => !keyword || `${item.label} ${item.description} ${item.kind}`.toLowerCase().includes(keyword))
  return groupOrder.map((name) => ({ name, items: filtered.filter((item) => item.group === name) })).filter((group) => group.items.length)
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

const iconFor = (kind) => icons[kind] || CodeOutlined
const startDrag = (event, kind) => {
  event.dataTransfer.setData('application/x-maa-node', kind)
  event.dataTransfer.effectAllowed = 'copy'
}
</script>

<style scoped>
.maa-node-palette {
  display: grid;
  min-width: 0;
  min-height: 0;
  grid-template-rows: auto minmax(0, 1fr);
  border-right: 1px solid #d8e0e9;
  background: #fff;
}

header {
  display: grid;
  gap: 10px;
  padding: 13px 12px 12px;
  border-bottom: 1px solid #e2e8f0;
}

header > div {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

h2 { margin: 0; color: #172033; font-size: 14px; }
header span { color: #64748b; font-size: 10px; }
.palette-scroll { min-height: 0; overflow: auto; padding: 4px 8px 14px; }
.palette-group { padding-top: 10px; }

.group-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 4px 6px;
  color: #64748b;
  font-size: 10px;
}

.group-title strong { color: #475569; font-size: 11px; }

.group-title span {
  display: grid;
  min-width: 20px;
  height: 18px;
  place-items: center;
  border-radius: 4px;
  background: #f1f5f9;
}

.palette-node {
  display: grid;
  width: 100%;
  min-height: 58px;
  grid-template-columns: 32px minmax(0, 1fr) 18px;
  gap: 8px;
  align-items: center;
  margin-bottom: 6px;
  padding: 7px 8px;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  color: #172033;
  background: #fff;
  text-align: left;
  cursor: grab;
}

.palette-node:hover:not(:disabled) { border-color: #93c5fd; background: #f8fbff; }
.palette-node:focus-visible { outline: 2px solid #2563eb; outline-offset: 1px; }
.palette-node:disabled { cursor: not-allowed; opacity: 0.55; }

.palette-icon {
  display: grid;
  width: 32px;
  height: 32px;
  place-items: center;
  border-radius: 6px;
  color: #1d4ed8;
  background: #eff6ff;
  font-size: 15px;
}

.tone-window .palette-icon { color: #0e7490; background: #ecfeff; }
.tone-input .palette-icon { color: #6d28d9; background: #f5f3ff; }
.tone-flow .palette-icon { color: #b45309; background: #fffbeb; }
.tone-advanced .palette-icon { color: #475569; background: #f1f5f9; }

.palette-copy { display: grid; min-width: 0; gap: 2px; }
.palette-copy strong { font-size: 12px; line-height: 17px; }
.palette-copy small { color: #64748b; font-size: 10px; line-height: 14px; }
.add-icon { color: #94a3b8; }
</style>

<style>
html[data-theme="dark"] .maa-node-palette {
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
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-node-palette { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-node-palette header { border-color: var(--abgi-border); }
html[data-theme="dark"] .maa-node-palette :is(h2, .group-title strong) { color: var(--abgi-text); }
html[data-theme="dark"] .maa-node-palette :is(header span, .group-title, .palette-copy small, .add-icon) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-node-palette :is(.group-title span, .palette-icon) { color: var(--abgi-text); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-node-palette .palette-node { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-node-palette .palette-node:hover:not(:disabled) { border-color: var(--abgi-accent); background: var(--abgi-surface-hover); }
</style>
