<template>
  <section
    ref="canvasRef"
    class="maa-flow-canvas"
    @dragover.prevent="handleDragOver"
    @drop.prevent="handleDrop"
  >
    <div class="canvas-meta">
      <span><strong>主流程</strong> · {{ realNodeCount }} 个步骤 · {{ errorEdgeCount }} 条错误分支</span>
      <span v-if="locked" class="canvas-lock"><LockOutlined /> 运行期间已锁定编辑</span>
      <span v-else class="canvas-hint">拖动节点不会改变执行顺序</span>
    </div>

    <VueFlow
      v-model:nodes="nodesProxy"
      v-model:edges="edgesProxy"
      class="flow-surface"
      :min-zoom="0.2"
      :max-zoom="2"
      :default-viewport="viewport"
      :nodes-draggable="!locked && !readonly"
      :nodes-connectable="!locked && !readonly"
      :edges-updatable="false"
      :elements-selectable="true"
      :selection-on-drag="!readonly"
      :pan-on-drag="true"
      :delete-key-code="[]"
      fit-view-on-init
      @connect="handleConnect"
      @node-drag-start="$emit('node-drag-start')"
      @node-drag-stop="handleNodeDragStop"
      @node-click="handleNodeClick"
      @edge-click="handleEdgeClick"
      @selection-change="handleSelectionChange"
      @viewport-change-end="handleViewportChange"
      @edge-double-click="handleEdgeDoubleClick"
      @pane-ready="handlePaneReady"
    >
      <template #node-maaFlow="nodeProps">
        <MaaFlowNode v-bind="nodeProps" />
      </template>
      <template #node-maaAnchor="nodeProps">
        <MaaFlowNode v-bind="nodeProps" />
      </template>
      <Background pattern-color="#cbd5e1" :gap="22" :size="1" />
      <Controls position="bottom-left" :show-interactive="false" />
      <MiniMap
        position="bottom-right"
        :node-color="miniMapColor"
        :mask-color="'rgba(248, 250, 252, 0.7)'"
        pannable
        zoomable
      />
    </VueFlow>

    <div v-if="!realNodeCount" class="canvas-empty">
      <ApartmentOutlined />
      <strong>从左侧节点库添加第一个步骤</strong>
      <span>也可以把节点直接拖到画布中</span>
    </div>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { ApartmentOutlined, LockOutlined } from '@ant-design/icons-vue'
import { VueFlow, useVueFlow } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import { MiniMap } from '@vue-flow/minimap'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import MaaFlowNode from './MaaFlowNode.vue'

const props = defineProps({
  nodes: { type: Array, default: () => [] },
  edges: { type: Array, default: () => [] },
  viewport: { type: Object, default: () => ({ x: 0, y: 0, zoom: 1 }) },
  locked: { type: Boolean, default: false },
  readonly: { type: Boolean, default: false }
})

const emit = defineEmits([
  'update:nodes',
  'update:edges',
  'connect',
  'add-node',
  'node-drag-start',
  'node-drag-stop',
  'selection-change',
  'viewport-change',
  'remove-edge'
])

const canvasRef = ref(null)
const flowInstance = ref(null)
const vueFlow = useVueFlow()

const nodesProxy = computed({ get: () => props.nodes, set: (value) => emit('update:nodes', value) })
const edgesProxy = computed({ get: () => props.edges, set: (value) => emit('update:edges', value) })
const realNodeCount = computed(() => props.nodes.filter((node) => !node.data?.virtual).length)
const errorEdgeCount = computed(() => props.edges.filter((edge) => edge.data?.flow === 'on_error').length)

const handlePaneReady = (instance) => { flowInstance.value = instance }
const fitView = (options = {}) => (flowInstance.value || vueFlow).fitView({ padding: 0.18, duration: 260, ...options })

const handleConnect = (connection) => {
  if (props.locked || props.readonly) return
  emit('connect', connection)
}

const handleNodeDragStop = ({ node }) => {
  if (props.locked || props.readonly || node?.data?.virtual) return
  emit('node-drag-stop', { id: node.id, position: node.position })
}

const handleSelectionChange = ({ nodes = [], edges = [] }) => {
  emit('selection-change', {
    nodeIds: nodes.filter((node) => !node.data?.virtual).map((node) => node.id),
    edgeIds: edges.map((edge) => edge.id)
  })
}

const handleNodeClick = ({ node }) => {
  if (!node || node.data?.virtual) return
  emit('selection-change', { nodeIds: [node.id], edgeIds: [] })
}

const handleEdgeClick = ({ edge }) => {
  if (!edge) return
  emit('selection-change', { nodeIds: [], edgeIds: [edge.id] })
}

const handleViewportChange = (nextViewport) => emit('viewport-change', nextViewport)

const handleEdgeDoubleClick = ({ edge }) => {
  if (props.locked || props.readonly) return
  emit('remove-edge', edge.id)
}

const handleDragOver = (event) => {
  if (props.locked || props.readonly) return
  event.dataTransfer.dropEffect = 'copy'
}

const handleDrop = (event) => {
  if (props.locked || props.readonly) return
  const kind = event.dataTransfer.getData('application/x-maa-node')
  if (!kind) return
  const converter = flowInstance.value?.screenToFlowCoordinate || vueFlow.screenToFlowCoordinate
  const position = converter
    ? converter({ x: event.clientX, y: event.clientY })
    : { x: event.offsetX, y: event.offsetY }
  emit('add-node', { kind, position })
}

const miniMapColor = (node) => {
  if (node.data?.virtual) return '#0f766e'
  if (node.data?.issueLevel === 'error') return '#dc2626'
  return ({ window: '#0891b2', recognition: '#2563eb', input: '#7c3aed', flow: '#d97706' })[node.data?.tone] || '#64748b'
}

defineExpose({ fitView })
</script>

<style scoped>
.maa-flow-canvas {
  position: relative;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: #f8fafc;
}

.canvas-meta {
  position: absolute;
  z-index: 5;
  top: 10px;
  left: 12px;
  right: 12px;
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  pointer-events: none;
  color: #64748b;
  font-size: 11px;
}

.canvas-meta > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.canvas-meta strong { color: #172033; }
.canvas-lock { color: #b45309; }
.canvas-hint { color: #64748b; }
.flow-surface { width: 100%; height: 100%; }

.canvas-empty {
  position: absolute;
  z-index: 4;
  inset: 0;
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 7px;
  pointer-events: none;
  color: #94a3b8;
}

.canvas-empty :deep(svg) { font-size: 28px; }
.canvas-empty strong { color: #475569; font-size: 13px; }
.canvas-empty span { font-size: 11px; }

:deep(.vue-flow__controls) {
  overflow: hidden;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  box-shadow: 0 4px 12px rgba(15, 23, 42, 0.09);
}

:deep(.vue-flow__controls-button) { width: 30px; height: 30px; border-bottom-color: #e2e8f0; }
:deep(.vue-flow__minimap) { width: 146px; height: 92px; border: 1px solid #cbd5e1; border-radius: 6px; background: #fff; }
:deep(.vue-flow__edge.selected .vue-flow__edge-path) { stroke-width: 3; }
:deep(.vue-flow__edge-textbg) { rx: 3; ry: 3; }
</style>

<style>
/* 望月暗黑主题使用深海靛蓝玻璃面板与冷蓝高亮，仅覆盖暗色配色。 */
html[data-theme="dark"] .maa-flow-canvas { color: var(--abgi-text, #e3e9f6); background: var(--abgi-bg-gradient, #141c30); }
html[data-theme="dark"] .maa-flow-canvas :is(.canvas-meta, .canvas-hint, .canvas-empty) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .maa-flow-canvas :is(.canvas-meta strong, .canvas-empty strong) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .maa-flow-canvas .canvas-lock { color: #fbbf24; }
html[data-theme="dark"] .maa-flow-canvas :is(.vue-flow__controls, .vue-flow__minimap) { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface, rgba(34, 48, 82, 0.52)); box-shadow: var(--abgi-shadow); backdrop-filter: blur(12px); }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__controls-button { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface, rgba(34, 48, 82, 0.52)); box-shadow: var(--abgi-shadow); backdrop-filter: blur(12px); }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__controls-button:hover { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__controls-button svg { fill: currentColor; }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__background { background: transparent !important; }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__background circle { fill: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important; }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__minimap svg { background: var(--abgi-surface-solid, #1b2540); }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__minimap-mask { fill: rgba(15, 22, 40, 0.7) !important; }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__edge-textbg { fill: var(--abgi-surface-solid, #1b2540) !important; }
html[data-theme="dark"] .maa-flow-canvas .vue-flow__edge-text { fill: var(--abgi-text, #e3e9f6) !important; }
html[data-theme="dark"] .maa-flow-canvas :is(.vue-flow__selection, .vue-flow__nodesselection-rect) { border-color: var(--abgi-accent, #1668dc); background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); }
html[data-theme="dark"] .maa-flow-canvas .flow-surface { background: transparent; color: var(--abgi-text, #e3e9f6); }
</style>
