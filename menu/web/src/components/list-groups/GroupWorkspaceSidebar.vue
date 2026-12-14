<template>
  <div class="workspace-sidebar-content">
    <section class="sidebar-section">
      <div class="sidebar-section-title">浏览</div>
      <button
        v-for="item in systemFilters"
        :key="item.key"
        type="button"
        class="sidebar-filter"
        :class="{ active: activeFilter === item.key }"
        @click="emit('select-filter', item.key)"
      >
        <component :is="item.icon" class="sidebar-filter-icon" />
        <span>{{ item.label }}</span>
        <span class="sidebar-count">{{ item.count }}</span>
      </button>
    </section>

    <section class="sidebar-section">
      <div class="sidebar-section-head">
        <div class="sidebar-section-title">分类</div>
        <a-tooltip title="新增分类">
          <button type="button" class="sidebar-icon-button" aria-label="新增分类" @click="emit('create-category')">
            <PlusOutlined />
          </button>
        </a-tooltip>
      </div>

      <div v-if="categories.length === 0" class="sidebar-empty">还没有分类</div>
      <div
        v-for="category in categories"
        :key="category.id"
        class="sidebar-collection"
        :class="{
          active: activeFilter === `category:${category.id}`,
          dragging: dragState.id === category.id,
          'drag-over': dragState.overId === category.id && dragState.id !== category.id
        }"
        draggable="true"
        @dragstart="startDrag($event, 'category', category.id)"
        @dragenter.prevent="dragState.overId = category.id"
        @dragover.prevent="dragState.overId = category.id"
        @drop.prevent="finishDrag('category', category.id)"
        @dragend="clearDrag"
      >
        <button type="button" class="collection-main" @click="emit('select-filter', `category:${category.id}`)">
          <span class="collection-color" :style="{ backgroundColor: category.color }"></span>
          <span class="collection-name">{{ category.name }}</span>
          <span class="sidebar-count">{{ category.validCount }}</span>
        </button>
        <a-tooltip title="编辑分类">
          <button type="button" class="collection-action" :aria-label="`编辑分类 ${category.name}`" @click="emit('edit-category', category)">
            <EditOutlined />
          </button>
        </a-tooltip>
        <span class="collection-drag" aria-hidden="true"><HolderOutlined /></span>
      </div>
    </section>

    <section class="sidebar-section quick-section">
      <div class="sidebar-section-head">
        <div>
          <div class="sidebar-section-title">快捷组合</div>
          <div class="sidebar-section-note">按保存顺序启动</div>
        </div>
        <a-tooltip :title="selectedCount > 0 ? '把当前选择保存为快捷组合' : '请先选择配置组'">
          <button
            type="button"
            class="sidebar-icon-button"
            aria-label="新增快捷组合"
            :disabled="selectedCount === 0"
            @click="emit('create-quick-set')"
          >
            <PlusOutlined />
          </button>
        </a-tooltip>
      </div>

      <div v-if="quickSets.length === 0" class="sidebar-empty">还没有快捷组合</div>
      <div
        v-for="quickSet in quickSets"
        :key="quickSet.id"
        class="sidebar-collection quick-set"
        :class="{
          dragging: dragState.id === quickSet.id,
          'drag-over': dragState.overId === quickSet.id && dragState.id !== quickSet.id
        }"
        draggable="true"
        @dragstart="startDrag($event, 'quick_set', quickSet.id)"
        @dragenter.prevent="dragState.overId = quickSet.id"
        @dragover.prevent="dragState.overId = quickSet.id"
        @drop.prevent="finishDrag('quick_set', quickSet.id)"
        @dragend="clearDrag"
      >
        <button type="button" class="collection-main" @click="emit('select-quick-set', quickSet)">
          <ThunderboltOutlined class="quick-set-icon" />
          <span class="collection-name">{{ quickSet.name }}</span>
          <span class="sidebar-count">{{ quickSet.validCount }}</span>
          <span v-if="quickSet.missingCount > 0" class="missing-count">失效 {{ quickSet.missingCount }}</span>
        </button>
        <a-popconfirm
          :title="`启动快捷组合「${quickSet.name}」中的 ${quickSet.validCount} 个配置组？`"
          ok-text="启动"
          cancel-text="取消"
          :disabled="quickSet.validCount === 0"
          @confirm="emit('start-quick-set', quickSet)"
        >
          <a-tooltip title="启动组合">
            <button type="button" class="collection-action start" aria-label="启动快捷组合" :disabled="quickSet.validCount === 0">
              <PlayCircleOutlined />
            </button>
          </a-tooltip>
        </a-popconfirm>
        <a-tooltip title="编辑快捷组合">
          <button type="button" class="collection-action" :aria-label="`编辑快捷组合 ${quickSet.name}`" @click="emit('edit-quick-set', quickSet)">
            <EditOutlined />
          </button>
        </a-tooltip>
        <span class="collection-drag" aria-hidden="true"><HolderOutlined /></span>
      </div>
    </section>
  </div>
</template>

<script setup>
import { reactive } from 'vue'
import {
  EditOutlined,
  HolderOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  ThunderboltOutlined
} from '@ant-design/icons-vue'

defineProps({
  systemFilters: { type: Array, default: () => [] },
  activeFilter: { type: String, default: 'all' },
  categories: { type: Array, default: () => [] },
  quickSets: { type: Array, default: () => [] },
  selectedCount: { type: Number, default: 0 }
})

const emit = defineEmits([
  'select-filter',
  'create-category',
  'edit-category',
  'create-quick-set',
  'edit-quick-set',
  'select-quick-set',
  'start-quick-set',
  'reorder-collection'
])

const dragState = reactive({ kind: '', id: 0, overId: 0 })

const startDrag = (event, kind, id) => {
  dragState.kind = kind
  dragState.id = id
  dragState.overId = id
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', `${kind}:${id}`)
  }
}

const finishDrag = (kind, targetId) => {
  const sourceId = dragState.id
  const sourceKind = dragState.kind
  clearDrag()
  if (!sourceId || sourceId === targetId || sourceKind !== kind) return
  emit('reorder-collection', { kind, sourceId, targetId })
}

const clearDrag = () => {
  dragState.kind = ''
  dragState.id = 0
  dragState.overId = 0
}
</script>

<style scoped>
.workspace-sidebar-content {
  --sidebar-ink: #5d4d68;
  --sidebar-muted: #8b7d96;
  --sidebar-rose: #ff69b4;
  --sidebar-pink: #ff9fbd;
  --sidebar-lavender: #b19cd9;
  --sidebar-mint: #45aa91;
  --sidebar-line: rgba(255, 183, 197, 0.58);
  display: flex;
  flex-direction: column;
  gap: 0;
  min-width: 0;
  color: var(--sidebar-ink);
  font-family: inherit;
}

.sidebar-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.sidebar-section + .sidebar-section {
  margin-top: 17px;
  padding-top: 17px;
  border-top: 2px dashed var(--sidebar-line);
}

.sidebar-section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 32px;
}

.sidebar-section-title {
  color: var(--sidebar-rose);
  font-size: 13px;
  font-weight: 800;
  line-height: 1.3;
}

.sidebar-section-note {
  margin-top: 2px;
  color: var(--sidebar-muted);
  font-size: 10px;
  line-height: 1.35;
}

.sidebar-filter,
.sidebar-collection {
  position: relative;
  width: 100%;
  min-height: 38px;
  border: 1px solid rgba(255, 255, 255, 0.84);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.34);
  color: var(--sidebar-ink);
  box-shadow: inset 0 -1px 0 rgba(255, 183, 197, 0.18);
  transition: background-color 0.16s ease, border-color 0.16s ease, box-shadow 0.16s ease, transform 0.16s ease;
}

.sidebar-filter {
  display: grid;
  grid-template-columns: 20px minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
  overflow: hidden;
  padding: 7px 9px 7px 11px;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.sidebar-filter:hover,
.sidebar-collection:hover {
  border-color: rgba(255, 255, 255, 0.98);
  background: rgba(255, 240, 245, 0.88);
  box-shadow: 0 6px 16px rgba(255, 105, 180, 0.1);
  transform: translateX(2px);
}

.sidebar-filter.active,
.sidebar-collection.active {
  border-color: rgba(255, 255, 255, 0.98);
  background: linear-gradient(100deg, rgba(255, 159, 189, 0.3), rgba(177, 156, 217, 0.22));
  box-shadow: 0 7px 18px rgba(177, 156, 217, 0.14);
  color: #a83a76;
}

.sidebar-filter.active::before,
.sidebar-collection.active::before {
  position: absolute;
  top: 8px;
  bottom: 8px;
  left: 3px;
  width: 3px;
  border-radius: 999px;
  background: linear-gradient(180deg, var(--sidebar-pink), var(--sidebar-lavender));
  content: '';
}

.sidebar-filter-icon {
  color: #a68aac;
  font-size: 15px;
  transition: color 0.16s ease, transform 0.16s ease;
}

.sidebar-filter:hover .sidebar-filter-icon,
.sidebar-filter.active .sidebar-filter-icon {
  color: var(--sidebar-rose);
  transform: scale(1.06);
}

.sidebar-count {
  display: inline-grid;
  min-width: 26px;
  height: 20px;
  padding: 0 6px;
  place-items: center;
  border: 1px solid rgba(255, 255, 255, 0.9);
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.68);
  color: var(--sidebar-muted);
  font-size: 11px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1;
  text-align: center;
}

.active .sidebar-count {
  background: rgba(255, 255, 255, 0.82);
  color: #b33a78;
}

.sidebar-icon-button,
.collection-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border: 1px solid rgba(255, 255, 255, 0.88);
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.52);
  box-shadow: 0 3px 9px rgba(177, 156, 217, 0.08);
  color: #9b7aa9;
  cursor: pointer;
  transition: background-color 0.16s ease, border-color 0.16s ease, box-shadow 0.16s ease, color 0.16s ease, transform 0.16s ease;
}

.sidebar-icon-button:hover,
.collection-action:hover {
  border-color: rgba(255, 255, 255, 0.98);
  background: #ffe8f1;
  box-shadow: 0 5px 13px rgba(255, 105, 180, 0.16);
  color: #c83d80;
  transform: translateY(-1px);
}

.sidebar-icon-button:disabled,
.collection-action:disabled {
  box-shadow: none;
  opacity: 0.38;
  cursor: not-allowed;
  transform: none;
}

.sidebar-empty {
  padding: 10px;
  border: 1px dashed rgba(177, 156, 217, 0.42);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.24);
  color: var(--sidebar-muted);
  font-size: 12px;
  text-align: center;
}

.sidebar-collection {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 30px 18px;
  align-items: center;
  gap: 2px;
  padding: 3px 4px 3px 9px;
}

.sidebar-collection.quick-set {
  grid-template-columns: minmax(0, 1fr) 30px 30px 18px;
}

.sidebar-collection.dragging {
  border-color: rgba(177, 156, 217, 0.64);
  border-style: dashed;
  opacity: 0.48;
  transform: scale(0.985);
}

.sidebar-collection.drag-over {
  border-color: var(--sidebar-lavender);
  background: linear-gradient(100deg, rgba(255, 240, 245, 0.94), rgba(241, 237, 255, 0.9));
  box-shadow: inset 0 3px 0 rgba(177, 156, 217, 0.5), 0 7px 18px rgba(177, 156, 217, 0.14);
}

.collection-main {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 8px;
  min-height: 30px;
  padding: 4px 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.collection-color {
  width: 12px;
  height: 12px;
  border: 2px solid rgba(255, 255, 255, 0.94);
  border-radius: 50%;
  box-shadow: 0 2px 6px rgba(93, 77, 104, 0.14);
  flex: 0 0 auto;
}

.collection-name {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  font-size: 12px;
  font-weight: 700;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.collection-drag {
  display: inline-grid;
  width: 18px;
  height: 28px;
  place-items: center;
  color: #c2adca;
  cursor: grab;
  font-size: 13px;
  transition: color 0.16s ease;
}

.sidebar-collection:hover .collection-drag {
  color: #9d7cac;
}

.collection-drag:active {
  cursor: grabbing;
}

.collection-action.start {
  background: rgba(229, 251, 251, 0.7);
  color: var(--sidebar-mint);
}

.collection-action.start:hover {
  background: #e5fbf5;
  color: #318b75;
}

.quick-set-icon {
  display: inline-grid;
  width: 22px;
  height: 22px;
  flex: 0 0 22px;
  place-items: center;
  border: 1px solid rgba(255, 255, 255, 0.92);
  border-radius: 8px;
  background: linear-gradient(135deg, rgba(255, 159, 189, 0.42), rgba(177, 156, 217, 0.34));
  color: #c24182;
  font-size: 12px;
}

.missing-count {
  flex: 0 0 auto;
  padding: 3px 5px;
  border: 1px solid rgba(250, 173, 20, 0.22);
  border-radius: 999px;
  background: rgba(255, 247, 230, 0.86);
  color: #b97024;
  font-size: 9px;
  font-weight: 700;
  line-height: 1;
}

button:focus-visible {
  outline: 2px solid var(--sidebar-rose);
  outline-offset: 2px;
}

@media (max-width: 820px) {
  .sidebar-section + .sidebar-section {
    margin-top: 13px;
    padding-top: 13px;
  }

  .sidebar-section {
    gap: 5px;
  }

  .sidebar-section-head {
    min-height: 29px;
  }

  .sidebar-filter,
  .sidebar-collection {
    min-height: 36px;
    border-radius: 11px;
  }

  .sidebar-filter {
    grid-template-columns: 19px minmax(0, 1fr) auto;
    padding: 6px 8px 6px 10px;
  }

  .sidebar-collection {
    grid-template-columns: minmax(0, 1fr) 28px 17px;
    padding: 2px 3px 2px 8px;
  }

  .sidebar-collection.quick-set {
    grid-template-columns: minmax(0, 1fr) 28px 28px 17px;
  }

  .sidebar-icon-button,
  .collection-action {
    width: 28px;
    height: 28px;
  }

  .sidebar-count {
    min-width: 24px;
    height: 19px;
    padding: 0 5px;
  }

  .sidebar-filter:hover,
  .sidebar-collection:hover,
  .sidebar-icon-button:hover,
  .collection-action:hover {
    transform: none;
  }
}

@media (hover: none), (pointer: coarse) {
  .collection-action {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .sidebar-filter,
  .sidebar-collection,
  .sidebar-filter-icon,
  .sidebar-icon-button,
  .collection-action,
  .collection-drag {
    transition: none;
  }
}
</style>

<style>
/* 暗色主题使用望月靛蓝玻璃面板与星海蓝高亮，保留原有布局与交互。 */
html[data-theme="dark"] .workspace-sidebar-content{--sidebar-ink:var(--abgi-text, #e3e9f6);--sidebar-muted:var(--abgi-text-secondary, #93a2c3);--sidebar-rose:var(--abgi-accent-text, #7fb2ff);--sidebar-pink:var(--abgi-accent-text, #7fb2ff);--sidebar-lavender:var(--abgi-accent-text, #7fb2ff);--sidebar-mint:var(--abgi-accent-text, #7fb2ff);--sidebar-line:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6)}
html[data-theme="dark"] .workspace-sidebar-content :is(.sidebar-filter,.sidebar-collection,.sidebar-count,.sidebar-icon-button,.collection-action,.sidebar-empty,.quick-set-icon,.missing-count){background:var(--abgi-surface-2, rgba(24, 35, 62, 0.72));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-text, #e3e9f6);box-shadow:none}
html[data-theme="dark"] .workspace-sidebar-content :is(.sidebar-filter:hover,.sidebar-collection:hover,.sidebar-filter.active,.sidebar-collection.active,.sidebar-collection.drag-over,.sidebar-icon-button:hover,.collection-action:hover){background:var(--abgi-surface-hover, rgba(170, 195, 245, 0.12));border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));color:var(--abgi-accent-text, #7fb2ff);box-shadow:none}
html[data-theme="dark"] .workspace-sidebar-content :is(.sidebar-section-note,.sidebar-filter-icon,.sidebar-count,.collection-drag){color:var(--abgi-text-secondary, #93a2c3)}

html[data-theme="dark"] .workspace-sidebar-content :is(.collection-action.start,.collection-action.start:hover,.active .sidebar-count){background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));border-color:var(--abgi-accent, #1668dc);color:var(--abgi-accent-text, #7fb2ff);box-shadow:none}
html[data-theme="dark"] .workspace-sidebar-content :is(.sidebar-filter.active,.sidebar-collection.active)::before{background:var(--abgi-accent, #1668dc)}
html[data-theme="dark"] .workspace-sidebar-content .collection-color{border-color:var(--abgi-border, rgba(160, 185, 235, 0.22));box-shadow:none}
html[data-theme="dark"] .workspace-sidebar-content .sidebar-collection.dragging{border-color:var(--abgi-border, rgba(160, 185, 235, 0.22))}
html[data-theme="dark"] .workspace-sidebar-content .sidebar-collection:hover .collection-drag{color:var(--abgi-text-secondary, #93a2c3)}
html[data-theme="dark"] .workspace-sidebar-content .missing-count{color:#ffd666}
/* 当前分类使用蓝色柔光，与悬停层次区分。 */
html[data-theme="dark"] .workspace-sidebar-content :is(.sidebar-filter.active,.sidebar-collection.active,.sidebar-collection.drag-over){background:var(--abgi-accent-soft, rgba(22, 104, 220, 0.22));border-color:var(--abgi-accent, #1668dc);color:var(--abgi-accent-text, #7fb2ff)}
</style>
