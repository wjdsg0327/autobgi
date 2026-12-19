<template>
  <div v-if="loading.initial" class="workbench-loading">
    <a-spin size="large" tip="正在加载 Maa 流程工作台" />
  </div>

  <MaaMobileRunner
    v-else-if="isMobile"
    :file="file"
    :entry="entry"
    :nodes="model.nodes"
    :run="run"
    :setup="setup"
    :runtime="maaRuntime"
    :validation="validation"
    @run="handleRun"
    @stop="handleStop"
    @target="targetOpen = true"
    @select="locateNode"
  />

  <main v-else class="maa-flow-workbench" :class="{ 'setup-warning': !setup.ready }">
    <MaaFlowToolbar
      :file="file"
      v-model:entry="entry"
      :files="pipelineFiles"
      :entry-options="nodeOptions"
      :dirty="dirty"
      :can-undo="canUndo"
      :can-redo="canRedo"
      :locked="running"
      :saving="loading.save"
      :validating="loading.validate"
      :stopping="run.stopping"
      :connected="maaRuntime.initialized"
      :run-ready="setup.ready"
      @load="loadPipeline"
      @new="openNewPipelineDialog"
      @copy="openCopyPipelineDialog"
      @delete="openDeletePipelineDialog"
      @import="openImport"
      @export="exportPipeline"
      @save="save"
      @undo="undo"
      @redo="redo"
      @layout="handleLayout"
      @validate="validate"
      @test="testCurrent"
      @run="handleRun"
      @stop="handleStop"
      @target="targetOpen = true"
      @raw="rawOpen = true"
      @schedule="openSchedule"
      @settings="goSettings"
      @toggle-palette="paletteOpen = true"
      @toggle-inspector="inspectorOpen = true"
    />

    <div class="mode-band">
      <a-segmented v-model:value="simpleMode" :options="modeOptions" :disabled="running" />
      <span v-if="simpleMode && simpleState.eligible">按步骤操作，窗口会自动切换</span>
      <span v-else>高级画布：可编辑分支、循环和自定义节点</span>
    </div>

    <div v-if="!setup.ready" class="setup-band">
      <WarningOutlined />
      <span><strong>Maa 环境尚未就绪</strong> 画布可以继续编辑，完成设置后即可预检和运行。</span>
      <a-button size="small" @click="targetOpen = true">查看诊断</a-button>
      <a-button size="small" type="primary" ghost @click="goSettings">去设置</a-button>
    </div>

    <div class="workbench-main" :class="{ 'with-setup-band': !setup.ready, 'simple-main': simpleMode }">
      <MaaNodePalette v-if="!isTablet && !simpleMode" :disabled="running" @add="handleAddNode" />
      <div v-if="simpleMode && simpleState.eligible" class="simple-mode-shell">
        <MaaSimpleEditor
          :state="simpleState"
          :selected-id="selectedNodeIds[0] || ''"
          :locked="running"
          :images="images"
          :models="models"
          :run="run"
          :errors="validation.errors"
          :pending-applications="[...pendingApplications.values()]"
          @select="selectSimpleNode"
          @add="handleSimpleAdd"
          @copy="duplicateSimpleStep"
          @delete="deleteSimpleStep"
          @move="moveSimpleStep"
          @assign="assignSimpleStep"
          @application="handleSimpleApplication"
          @application-delete="handleSimpleApplicationDelete"
          @field="handleSimpleField"
          @pick="openPicker"
          @test="testSimpleStep"
        />
      </div>
      <MaaFlowCanvas
        v-else
        ref="canvasRef"
        v-model:nodes="graphNodes"
        v-model:edges="graphEdges"
        :viewport="viewport"
        :locked="running"
        @connect="connectNodes"
        @add-node="({ kind, position }) => handleAddNode(kind, position)"
        @node-drag-start="remember"
        @node-drag-stop="({ id, position }) => updateNodePosition(id, position)"
        @selection-change="handleSelection"
        @viewport-change="updateViewport"
        @remove-edge="confirmRemoveEdge"
      />
      <MaaNodeInspector
        v-if="!isTablet && !simpleMode"
        :node="selectedNode"
        :node-options="nodeOptions"
        :images="images"
        :models="models"
        :aliases="windowAliases"
        :errors="selectedErrors"
        :locked="running"
        @field="({ nodeId, path, value }) => updateNodeField(nodeId, path, value)"
        @replace-params="({ nodeId, params }) => replaceNodeParams(nodeId, params)"
        @rename="handleRename"
        @set-flow="({ nodeId, channel, targets }) => setNodeFlow(nodeId, channel, targets)"
        @pick="openPicker"
        @copy="duplicateSelected"
        @delete="confirmDeleteSelected"
        @test="testCurrent"
      />
    </div>

    <MaaRunDock
      v-model:height="dockHeight"
      :run="run"
      :runtime="maaRuntime"
      :validation="validation"
      :aliases="windowAliases"
      :get-node-label="getNodeLabel"
      @locate="locateNode"
      @clear-logs="runtimeController.clearLogs"
    />

    <a-drawer v-if="isTablet" v-model:open="paletteOpen" title="节点库" placement="left" width="280" :body-style="drawerBodyStyle">
      <MaaNodePalette :disabled="running" @add="handleDrawerAdd" />
    </a-drawer>
    <a-drawer v-if="isTablet && !simpleMode" v-model:open="inspectorOpen" title="步骤属性" placement="right" width="min(390px, calc(100vw - 24px))" :body-style="drawerBodyStyle">
      <MaaNodeInspector
        :node="selectedNode"
        :node-options="nodeOptions"
        :images="images"
        :models="models"
        :aliases="windowAliases"
        :errors="selectedErrors"
        :locked="running"
        @field="({ nodeId, path, value }) => updateNodeField(nodeId, path, value)"
        @replace-params="({ nodeId, params }) => replaceNodeParams(nodeId, params)"
        @rename="handleRename"
        @set-flow="({ nodeId, channel, targets }) => setNodeFlow(nodeId, channel, targets)"
        @pick="openPicker"
        @copy="duplicateSelected"
        @delete="confirmDeleteSelected"
        @test="testCurrent"
      />
    </a-drawer>

    <MaaRoiPicker
      v-model:open="picker.open"
      :mode="picker.mode"
      :initial-value="picker.initialValue"
      :target="picker.target"
      :runtime="maaRuntime"
      @apply="applyPicker"
      @resource-saved="addImageResource"
      @connect-target="targetOpen = true"
    />
    <MaaRawJsonDrawer v-model:open="rawOpen" :json="rawJson" :locked="running" @apply="applyRawJson" />
    <a-modal
      v-model:open="fileDialog.open"
      :title="fileDialog.mode === 'new' ? '新建 Maa 流程' : '复制当前流程'"
      :confirm-loading="fileDialog.loading"
      ok-text="确认"
      cancel-text="取消"
      @ok="submitFileDialog"
    >
      <a-alert v-if="fileDialog.mode === 'new'" type="info" show-icon message="新流程会从空步骤开始，可在简易模式中添加应用和操作。" />
      <a-alert v-else type="info" show-icon :message="`将复制当前流程：${file}`" />
      <a-form layout="vertical" class="pipeline-file-form">
        <a-form-item label="流程文件名" :validate-status="fileDialog.error ? 'error' : undefined" :help="fileDialog.error">
          <a-input v-model:value="fileDialog.name" autofocus placeholder="例如：daily_login.json" @press-enter="submitFileDialog" />
        </a-form-item>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="deleteDialog.open"
      title="删除 Maa 流程"
      ok-text="删除"
      cancel-text="取消"
      ok-type="danger"
      :confirm-loading="deleteDialog.loading"
      @ok="submitDeletePipeline"
    >
      <a-alert type="warning" show-icon :message="`确定删除“${file}”吗？`" description="流程文件和对应的编辑器项目数据都会被删除，此操作不能撤销。" />
    </a-modal>
    <input ref="importInputRef" class="pipeline-import-input" type="file" accept="application/json,.json" @change="handleImportFile" />
  </main>

  <MaaTargetDrawer
    v-if="!loading.initial"
    v-model:open="targetOpen"
    :setup="setup"
    :target="target"
    :runtime="maaRuntime"
    @refresh="runtimeController.refreshSetup()"
    @settings="goSettings"
    @scan="runtimeController.scanTargets()"
    @select="runtimeController.selectTarget"
    @connect="runtimeController.connectTarget()"
    @activate="runtimeController.activateTarget()"
    @screenshot="runtimeController.testScreenshot()"
    @shutdown="runtimeController.shutdown()"
  />
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import { WarningOutlined } from '@ant-design/icons-vue'
import { useMaaWorkbench } from '@/composables/useMaaWorkbench.js'
import MaaFlowToolbar from './MaaFlowToolbar.vue'
import MaaSimpleEditor from './MaaSimpleEditor.vue'
import MaaNodePalette from './MaaNodePalette.vue'
import MaaFlowCanvas from './MaaFlowCanvas.vue'
import MaaNodeInspector from './MaaNodeInspector.vue'
import MaaRunDock from './MaaRunDock.vue'
import MaaTargetDrawer from './MaaTargetDrawer.vue'
import MaaRoiPicker from './MaaRoiPicker.vue'
import MaaRawJsonDrawer from './MaaRawJsonDrawer.vue'
import MaaMobileRunner from './MaaMobileRunner.vue'

const router = useRouter()
const workbench = useMaaWorkbench()
const {
  model, graphNodes, graphEdges, viewport, file, pipelineFiles, selectedNodeIds, selectedNode, nodeOptions, entry, simpleState,
  loading, validation, images, models, dirty, canUndo, canRedo, runtime: runtimeController,
  initialize, loadPipeline, newPipeline, copyPipeline, deletePipeline, importPipelineFile, exportPipeline,
  save, validate, runAll, testCurrent, addNode, updateNodeField,
  replaceNodeParams, renameNode, setNodeFlow, connectNodes, removeEdges, deleteSelected, copySelected,
  pasteCopied, updateNodePosition, updateViewport, autoLayout, remember, undo, redo, applyRawJson,
  rawJson, getNodeLabel, flattenParams, dispose, addSimpleStep, updateSimpleApplication, removeSimpleApplication, assignSimpleStepApplication, duplicateSimpleStep, deleteSimpleStep, moveSimpleStep, testSimpleStep, createSimpleApplication
} = workbench
const { setup, target, runtime: maaRuntime, run, running } = runtimeController

const canvasRef = ref(null)
const targetOpen = ref(false)
const rawOpen = ref(false)
const paletteOpen = ref(false)
const inspectorOpen = ref(false)
const importInputRef = ref(null)
const dockHeight = ref(156)
const viewportWidth = ref(window.innerWidth)
const selectedEdgeIds = ref([])
const picker = reactive({ open: false, mode: 'roi', initialValue: [], nodeId: '', target: null })
const fileDialog = reactive({ open: false, mode: 'new', name: '', error: '', loading: false })
const deleteDialog = reactive({ open: false, loading: false })
const pendingApplications = ref(new Map())
const simpleMode = ref(localStorage.getItem('maa.editor.mode') !== 'advanced')
const modeOptions = [{ label: '简易步骤', value: true }, { label: '高级画布', value: false }]
const drawerBodyStyle = { padding: 0, overflow: 'hidden', height: '100%' }
watch(simpleMode, (value) => localStorage.setItem('maa.editor.mode', value ? 'simple' : 'advanced'))
watch(() => simpleState.value.eligible, (eligible) => { if (!eligible) simpleMode.value = false })

const isMobile = computed(() => viewportWidth.value < 768)
const isTablet = computed(() => viewportWidth.value < 1180)
const selectedErrors = computed(() => validation.errors.filter((item) => item.stepId === selectedNode.value?.nodeId))
const windowAliases = computed(() => [...new Set(model.nodes.flatMap((node) => {
  const kind = workbench.inferNodeKind(node)
  if (kind !== 'acquire-window') return []
  const alias = flattenParams(node.params || {}).custom_action_param?.alias
  return alias ? [alias] : []
}))])

const selectSimpleNode = (nodeId) => { selectedNodeIds.value = [nodeId] }
const handleSimpleAdd = ({ kind, alias } = {}) => {
  const pending = alias ? pendingApplications.value.get(alias) : null
  const node = addSimpleStep(kind, pending || alias || '')
  if (node && alias) pendingApplications.value.delete(alias)
  if (node && kind === 'text-click' && models.value.length && !flattenParams(node.params).model) {
    updateNodeField(node.nodeId, 'model', models.value[0]?.value || models.value[0]?.name || models.value[0])
  }
  if (node) selectedNodeIds.value = [node.nodeId]
}
const handleSimpleApplication = ({ alias, label, param, nodeId } = {}) => {
  const application = { alias, label, param }
  if (nodeId) {
    if (assignSimpleStepApplication(nodeId, application)) pendingApplications.value.delete(alias)
  } else if (alias && simpleState.value.applications.some((item) => item.alias === alias)) {
    updateSimpleApplication(alias, param, label)
  } else {
    pendingApplications.value.set(alias, application)
  }
}
const handleSimpleApplicationDelete = ({ alias } = {}) => {
  if (!alias) return
  const used = simpleState.value.steps.filter((step) => step.alias === alias)
  if (used.length) {
    message.warning(`应用仍被 ${used.length} 个步骤使用，请先改绑这些步骤`)
    return
  }
  pendingApplications.value.delete(alias)
  removeSimpleApplication(alias)
}
const assignSimpleStep = ({ nodeId, target } = {}) => {
  const app = typeof target === 'string' ? (pendingApplications.value.get(target) || target) : target
  if (assignSimpleStepApplication(nodeId, app) && typeof target === 'string') pendingApplications.value.delete(target)
}
const handleSimpleField = ({ nodeId, path, value } = {}) => updateNodeField(nodeId, path, value)
const handleResize = () => { viewportWidth.value = window.innerWidth }
watch(isTablet, async (tablet, previous) => {
  if (tablet === previous || isMobile.value) return
  await nextTick()
  window.requestAnimationFrame(() => canvasRef.value?.fitView())
})
const handleSelection = ({ nodeIds, edgeIds }) => {
  selectedNodeIds.value = nodeIds
  selectedEdgeIds.value = edgeIds
}
const handleAddNode = (kind, position) => {
  const node = addNode(kind, position)
  if (!node) return
  nextTick(() => canvasRef.value?.fitView({ padding: 0.22 }))
}
const handleDrawerAdd = (kind) => {
  handleAddNode(kind)
  paletteOpen.value = false
  inspectorOpen.value = true
}
const handleRename = ({ oldId, newId }) => {
  if (!renameNode(oldId, newId)) return
  message.success('技术节点 ID 已修改，相关引用已自动修复')
}
const normalizePipelineDialogName = (value) => {
  const name = String(value || '').trim()
  if (!name) return { value: '', error: '请输入流程文件名' }
  if (name === '.' || name === '..' || /[\\/]/.test(name)) return { value: '', error: '文件名不能包含目录路径' }
  if (!/^[^<>:"|?*]+$/.test(name)) return { value: '', error: '文件名包含不支持的字符' }
  const normalized = name.toLowerCase().endsWith('.json') ? name : `${name}.json`
  return { value: normalized, error: '' }
}
const openNewPipelineDialog = () => {
  if (running.value) return
  fileDialog.mode = 'new'
  fileDialog.name = 'visual_pipeline.json'
  fileDialog.error = ''
  fileDialog.open = true
}
const openCopyPipelineDialog = () => {
  if (running.value) return
  fileDialog.mode = 'copy'
  fileDialog.name = file.value.replace(/\.json$/i, '-copy.json')
  fileDialog.error = ''
  fileDialog.open = true
}
const submitFileDialog = async () => {
  const normalized = normalizePipelineDialogName(fileDialog.name)
  fileDialog.error = normalized.error
  if (normalized.error) return
  if (fileDialog.mode === 'new' && dirty.value && !window.confirm('当前流程还没有保存，确定新建脚本吗？')) return
  fileDialog.loading = true
  try {
    const ok = fileDialog.mode === 'new' ? await newPipeline(normalized.value) : await copyPipeline(normalized.value)
    if (ok) fileDialog.open = false
  } finally {
    fileDialog.loading = false
  }
}
const openDeletePipelineDialog = () => {
  if (running.value || !file.value) return
  deleteDialog.open = true
}
const submitDeletePipeline = async () => {
  deleteDialog.loading = true
  try {
    await deletePipeline()
  } finally {
    deleteDialog.loading = false
    deleteDialog.open = false
  }
}
const handleLayout = () => {
  autoLayout()
  nextTick(() => canvasRef.value?.fitView())
}
const locateNode = (nodeId) => {
  if (!model.nodes.some((node) => node.nodeId === nodeId)) return
  selectedNodeIds.value = [nodeId]
  if (isTablet.value) inspectorOpen.value = true
  const node = graphNodes.value.find((item) => item.id === nodeId)
  nextTick(() => canvasRef.value?.fitView({ nodes: node ? [node] : undefined, padding: 0.7, maxZoom: 1.2 }))
}
const confirmRemoveEdge = (edgeId) => {
  if (!window.confirm('确定删除这条流程连接吗？')) return
  removeEdges([edgeId])
}
const duplicateSelected = () => {
  copySelected()
  pasteCopied()
}
const confirmDeleteSelected = () => {
  if (!selectedNodeIds.value.length || !window.confirm(`确定删除选中的 ${selectedNodeIds.value.length} 个步骤吗？相关引用会同步移除。`)) return
  deleteSelected()
}
const handleRun = async () => {
  if (workbench.externalTargetRequired.value && !maaRuntime.initialized) {
    targetOpen.value = true
    message.warning('当前流程需要外部目标，请先连接后运行')
    return
  }
  await runAll()
}
const handleStop = async () => {
  if (!window.confirm('确定停止当前 Maa 任务吗？')) return
  await runtimeController.stop()
}

const openImport = () => importInputRef.value?.click()
const handleImportFile = async (event) => {
  const sourceFile = event.target?.files?.[0]
  if (sourceFile) await importPipelineFile(sourceFile)
  if (event.target) event.target.value = ''
}

const openPicker = (mode) => {
  if (!selectedNode.value) return
  const nodeId = selectedNode.value.nodeId
  const flat = flattenParams(selectedNode.value.params || {})
  picker.nodeId = nodeId
  picker.mode = mode
  const simpleStep = simpleState.value.steps.find((item) => item.nodeId === nodeId)
  const simpleApp = simpleStep?.alias ? simpleState.value.applications.find((item) => item.alias === simpleStep.alias) : null
  picker.target = simpleApp?.param || null
  picker.initialValue = mode === 'point' ? (Array.isArray(flat.target) ? [...flat.target] : []) : (Array.isArray(flat.roi) ? [...flat.roi] : [])
  picker.open = true
}
const applyPicker = ({ mode, value }) => {
  const nodeId = picker.nodeId
  if (!nodeId || !model.nodes.some((node) => node.nodeId === nodeId)) return
  if (mode === 'roi') updateNodeField(nodeId, 'roi', value)
  else if (mode === 'point') updateNodeField(nodeId, 'target', value)
  else if (mode === 'image') updateNodeField(nodeId, 'template', value)
}
const addImageResource = (name) => {
  if (name && !images.value.includes(name)) images.value.push(name)
}

const openSchedule = () => {
  const selectedWindowName = target.selectedWindow?.windowName || target.windowName
  router.push({
    path: '/TaskCron',
    query: {
      pipelineName: file.value,
      entry: entry.value,
      controller: target.controller,
      targetType: target.controller,
      targetMode: workbench.runRequirements.value.targetMode,
      target: target.controller === 'adb' ? target.adbAddress : selectedWindowName,
      windowName: selectedWindowName,
      adbAddress: target.adbAddress,
      adbPath: target.adbPath,
      agentPath: target.agentPath
    }
  })
}
const goSettings = () => router.push('/Config')

const isFormTarget = (event) => {
  const element = event.target
  return ['INPUT', 'TEXTAREA', 'SELECT'].includes(element?.tagName) || element?.isContentEditable
}
const handleKeydown = (event) => {
  if (isMobile.value || isFormTarget(event)) return
  const command = event.ctrlKey || event.metaKey
  if (command && event.key.toLowerCase() === 's') { event.preventDefault(); save(); return }
  if (command && event.key.toLowerCase() === 'z' && !event.shiftKey) { event.preventDefault(); undo(); return }
  if ((command && event.key.toLowerCase() === 'y') || (command && event.shiftKey && event.key.toLowerCase() === 'z')) { event.preventDefault(); redo(); return }
  if (command && event.key.toLowerCase() === 'c') { event.preventDefault(); copySelected(); return }
  if (command && event.key.toLowerCase() === 'v') { event.preventDefault(); pasteCopied(); return }
  if (!['Delete', 'Backspace'].includes(event.key) || running.value) return
  if (selectedEdgeIds.value.length) {
    event.preventDefault()
    if (window.confirm(`确定删除选中的 ${selectedEdgeIds.value.length} 条流程连接吗？`)) removeEdges(selectedEdgeIds.value)
    return
  }
  if (selectedNodeIds.value.length) {
    event.preventDefault()
    confirmDeleteSelected()
  }
}

const warnBeforeUnload = (event) => {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}

onBeforeRouteLeave(() => !dirty.value || window.confirm('当前 Maa 流程还没有保存，确定离开吗？'))
onMounted(async () => {
  window.addEventListener('resize', handleResize)
  window.addEventListener('keydown', handleKeydown)
  window.addEventListener('beforeunload', warnBeforeUnload)
  await initialize()
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize)
  window.removeEventListener('keydown', handleKeydown)
  window.removeEventListener('beforeunload', warnBeforeUnload)
  dispose()
})
</script>

<style scoped>
.workbench-loading { display: grid; min-height: 100vh; place-items: center; background: #f4f7fa; }
.maa-flow-workbench { display: grid; width: 100%; height: 100vh; min-width: 0; min-height: 680px; grid-template-rows: auto auto minmax(0, 1fr) auto; overflow: hidden; color: #172033; background: #f4f7fa; }
.mode-band { display: flex; min-height: 38px; align-items: center; gap: 10px; padding: 5px 12px; border-bottom: 1px solid #dbe4ee; color: #64748b; background: #f8fafc; font-size: 11px; }
.simple-mode-shell { min-width: 0; min-height: 0; overflow: hidden; }
.setup-band { display: flex; min-width: 0; min-height: 38px; align-items: center; gap: 8px; padding: 5px 12px; border-bottom: 1px solid #fde68a; color: #92400e; background: #fffbeb; font-size: 11px; }
.setup-band > span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.workbench-main { display: grid; min-width: 0; min-height: 0; grid-template-columns: 232px minmax(0, 1fr) 340px; overflow: hidden; }
.workbench-main.simple-main { grid-template-columns: minmax(0, 1fr); }
.workbench-main.simple-main > .simple-mode-shell { min-width: 0; width: 100%; }
.pipeline-import-input { display: none; }
.pipeline-file-form { margin-top: 16px; }
.maa-flow-workbench :deep(.pipeline-file-form .ant-form-item) { margin-bottom: 0; }
.maa-flow-workbench.setup-warning { grid-template-rows: auto auto auto minmax(0, 1fr) auto; }

@media (max-width: 1180px) {
  .workbench-main { grid-template-columns: minmax(0, 1fr); }
}

@media (max-height: 760px) {
  .maa-flow-workbench { min-height: 620px; }
}
</style>

<style>
html[data-theme="dark"] .maa-flow-workbench {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: #090f1b;
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #111c2c;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-field: rgba(15, 23, 42, 0.76);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-border-strong: rgba(148, 163, 184, 0.25);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-accent: #3b82f6;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-accent-text: #60a5fa;
  --abgi-success: #86efac;
  --abgi-warning: #fbbf24;
  --abgi-danger: #fca5a5;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .workbench-loading,
html[data-theme="dark"] .maa-flow-workbench { color: var(--abgi-text); background: var(--abgi-bg-gradient); }
html[data-theme="dark"] .maa-flow-workbench .mode-band,
html[data-theme="dark"] .maa-flow-workbench .setup-band { color: var(--abgi-text-secondary); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] :is(.maa-flow-workbench, .maa-mobile-runner, .ant-drawer-content:has(.target-drawer), .ant-drawer-content:has(.raw-json-editor), .ant-drawer-content:has(.mobile-node-detail), .ant-drawer-content:has(.maa-node-inspector), .ant-drawer-content:has(.maa-node-palette), .ant-modal-content:has(.picker-toolbar), .ant-modal-content:has(.scan-row), .ant-modal-content:has(.pipeline-file-form)) :is(.ant-btn-default, .ant-input-number-group-addon, .ant-input-group-addon, .ant-segmented, .ant-alert, .ant-select-selection-item, .ant-select-selection-overflow-item .ant-select-selection-item) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
html[data-theme="dark"] :is(.maa-flow-workbench, .maa-mobile-runner, .ant-drawer-content:has(.target-drawer), .ant-drawer-content:has(.raw-json-editor), .ant-drawer-content:has(.mobile-node-detail), .ant-drawer-content:has(.maa-node-inspector), .ant-drawer-content:has(.maa-node-palette), .ant-modal-content:has(.picker-toolbar), .ant-modal-content:has(.scan-row), .ant-modal-content:has(.pipeline-file-form)) :is(.ant-alert-message, .ant-alert-description, .ant-radio-wrapper, .ant-checkbox-wrapper, .ant-collapse-header, .ant-collapse-content, .ant-segmented-item-selected) { color: var(--abgi-text); }
html[data-theme="dark"] :is(.maa-flow-workbench, .maa-mobile-runner, .ant-drawer-content:has(.target-drawer), .ant-drawer-content:has(.raw-json-editor), .ant-modal-content:has(.picker-toolbar), .ant-modal-content:has(.scan-row)) :is(.ant-empty-description, .ant-select-arrow, .ant-input-clear-icon, .ant-select-clear, .ant-segmented-item, .ant-select-selection-placeholder) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] :is(.maa-flow-workbench, .maa-mobile-runner, .ant-drawer-content:has(.target-drawer), .ant-drawer-content:has(.raw-json-editor), .ant-modal-content:has(.picker-toolbar), .ant-modal-content:has(.scan-row)) :is(.ant-segmented-thumb, .ant-segmented-item-selected, .ant-collapse-content, .ant-progress-inner) { background: var(--abgi-accent-soft); }
html[data-theme="dark"] :is(.ant-modal-content:has(.picker-toolbar), .ant-modal-content:has(.scan-row), .ant-modal-content:has(.pipeline-file-form), .ant-drawer-content:has(.target-drawer), .ant-drawer-content:has(.raw-json-editor), .ant-drawer-content:has(.mobile-node-detail), .ant-drawer-content:has(.maa-node-inspector), .ant-drawer-content:has(.maa-node-palette)) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface-solid); }
/* 激活控件沿用蓝色强调，弹层使用不透明深色避免背景透字。 */
html[data-theme="dark"] :is(.maa-flow-workbench, .maa-mobile-runner) :is(.ant-btn-default:hover, .ant-segmented-item-selected) { color: var(--abgi-accent-text); border-color: var(--abgi-accent); background: var(--abgi-accent-soft); }
</style>
