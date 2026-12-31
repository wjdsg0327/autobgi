<template>
  <section ref="workbench" class="combat-strategy-workbench" aria-label="战斗策略统一工作台">
    <!-- 顶栏只承载工作台级状态和动作，编辑器内部工具通过稳定 expose 入口接入。 -->
    <header class="combat-workbench-toolbar">
      <div class="combat-toolbar-left">
        <a-button type="text" class="combat-toolbar-icon" aria-label="策略库" :aria-expanded="!sidebarCollapsed" @click="toggleSidebar">☰</a-button>
        <div class="combat-toolbar-title">
          <strong :title="currentState.fileName">{{ currentState.fileName || (activeStrategy ? '未命名草稿' : '战斗策略') }}</strong>
          <span v-if="activeStrategy" class="combat-format-badge" :class="`combat-format-badge--${currentFormat}`">{{ currentFormat.toUpperCase() }}</span>
          <span v-if="currentState.dirty" class="combat-dirty-badge">未保存</span>
        </div>
      </div>
      <div class="combat-toolbar-actions">
        <a-button size="small" :disabled="!activeStrategy" :danger="currentState.errorCount > 0" @click="openChecks">{{ checkLabel }}</a-button>
        <a-button size="small" :class="{ 'combat-toolbar-btn--active': chatOpen }" :disabled="!activeStrategy" :aria-expanded="chatOpen" @click="toggleChat">策略反馈</a-button>
        <a-button type="primary" size="small" :loading="currentState.busy" :disabled="!currentState.canSave" @click="saveCurrent">保存到 BetterGI</a-button>
        <a-dropdown :trigger="['click']">
          <a-button size="small">更多 ▾</a-button>
          <template #overlay>
            <a-menu>
              <a-menu-item key="json" @click="newJson">新建 JSON</a-menu-item>
              <a-menu-item key="txt" @click="newTxt">新建 TXT</a-menu-item>
              <a-menu-item key="import" @click="importFile">导入文件</a-menu-item>
              <a-menu-item key="export" :disabled="!activeStrategy" @click="activeEditor?.exportFile?.()">导出</a-menu-item>
              <a-menu-item key="convert" :disabled="!activeStrategy || currentFormat !== 'txt'" @click="txtEditorRef?.convertToJson?.()">TXT 转 JSON</a-menu-item>
              <a-menu-item key="template" @click="openTemplate">万能策略模板</a-menu-item>
              <a-menu-item key="batch" @click="openBatch">批量生成</a-menu-item>
              <a-menu-divider />
              <a-menu-item key="undo" :disabled="!currentState.canUndo" @click="activeEditor?.undo?.()">撤销</a-menu-item>
              <a-menu-item key="redo" :disabled="!currentState.canRedo" @click="activeEditor?.redo?.()">重做</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
      </div>
    </header>

    <StrategyContextBar
      :key="strategyContextVersion"
      class="combat-toolbar-context"
      compact
      :initial-source="contextTarget?.source"
      :initial-moongazer-uid="contextTarget?.uid"
      :mys-records="mysRecords"
      :mys-loaded="mysLoaded"
      :mys-loading="mysLoading"
      :mys-error="mysError"
      :mys-uid="mysUid"
      :mys-selection="mysSelection"
      :team="assistantSnapshot?.team"
      @update:context="handleContextUpdate"
      @read-cache="$emit('read-cache')"
      @go-panel="goPanel"
    />

    <input ref="filePicker" type="file" accept=".json,.txt,application/json,text/plain" hidden @change="handleImport" />
    <div class="combat-workbench-body" :class="{ 'combat-workbench-body--sidebar-collapsed': sidebarCollapsed, 'combat-workbench-body--docked': chatOpen && chatDocked }">
      <CombatStrategySidebar
        v-show="!sidebarCollapsed"
        ref="sidebarRef"
        :selected-path="currentState.localPath || activeStrategy?.localPath"
        @select-local="openLocalFile"
      />
      <main class="combat-workbench-canvas">
        <CombatStrategyEmptyGuide
          v-if="!activeStrategy"
          @generate="startPanelGeneration"
          @import-file="importFile"
          @new-txt="newTxt"
          @new-json="newJson"
        />
        <TxtCombatStrategyEditor
          v-else-if="currentFormat === 'txt'"
          :key="activeStrategy.id"
          ref="txtEditorRef"
          embedded
          :document-id="activeStrategy.id"
          :strategy-context="strategyContext"
          :character-records="strategyContext.records"
          :data-source="strategyContext.dataSource"
          :moongazer-uid="strategyContext.moongazerUid"
          @state-change="updateState"
          @convert-to-json="handleTxtToJson"
          @saved="handleSaved"
        />
        <JsonCombatStrategyEditor
          v-else
          :key="activeStrategy.id"
          ref="jsonEditorRef"
          embedded
          :remember-file-name="false"
          :strategy-context="strategyContext"
          :character-records="strategyContext.records"
          :character-loaded="strategyContext.loaded"
          :character-loading="strategyContext.loading"
          :data-source="strategyContext.dataSource"
          :moongazer-uid="strategyContext.moongazerUid"
          :external-txt-draft="pendingTxtToJson"
          :prefill-team="activeStrategy.prefill"
          :mys-selection="strategyContext.mysSelection"
          @state-change="updateState"
          @refresh-files="refreshSidebarFiles"
          @saved="handleSaved"
        />
      </main>
      <CombatStrategyChatDrawer :open="chatOpen" :docked="chatDocked" :snapshot="assistantSnapshot" :get-snapshot="syncAssistantSnapshot" :context="strategyContext" @close="chatOpen = false" @locate="locateFinding" @apply-suggestion="applyChatSuggestion" />
    </div>
  </section>
</template>

<script setup>
// 统一工作台只编排编辑器契约、文件选择和数据上下文，不复制编辑器内部业务。
import { computed, h, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Button, message, Modal } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'
import StrategyContextBar from './StrategyContextBar.vue'
import CombatStrategySidebar from './CombatStrategySidebar.vue'
import CombatStrategyEmptyGuide from './CombatStrategyEmptyGuide.vue'
import TxtCombatStrategyEditor from './TxtCombatStrategyEditor.vue'
import JsonCombatStrategyEditor from './JsonCombatStrategyEditor.vue'
import CombatStrategyChatDrawer from './CombatStrategyChatDrawer.vue'
import { normalizePrefillTeam, readStrategyParts, requestErrorMessage } from './jsonStrategy/helpers.js'

const props = defineProps({
  mysRecords: { type: Array, default: () => [] },
  mysLoaded: { type: Boolean, default: false },
  mysLoading: { type: Boolean, default: false },
  mysError: { type: String, default: '' },
  mysUid: { type: [String, Number], default: '' },
  // AI 推荐队伍切入时传入的四人角色名，由 JSON 编辑器负责校验并填入队伍。
  prefillTeam: { type: [Object, Array], default: null },
  mysSelection: { type: Object, default: null },
})
const emit = defineEmits(['read-cache', 'go-panel'])

const workbench = ref(null)
const sidebarRef = ref(null)
const filePicker = ref(null)
const sidebarPreference = ref(null)
const layoutWidth = ref(0)
const chatOpen = ref(false)
// 给动作列表和指令编辑留出空间，避免停靠聊天后右侧控件被裁切。
const chatDocked = computed(() => layoutWidth.value >= 1120)
const compactDock = computed(() => chatOpen.value && chatDocked.value && layoutWidth.value < 1410)
const sidebarCollapsed = computed(() => sidebarPreference.value === false || compactDock.value || (sidebarPreference.value === null && layoutWidth.value < 720))
let openSequence = 0
let observer
const activeStrategy = ref(null)
const currentFormat = ref('txt')
const emptyState = () => ({ fileName: '', localPath: '', dirty: false, canSave: false, busy: false, canUndo: false, canRedo: false, errorCount: 0, warningCount: 0 })
const currentState = ref(emptyState())
const checkLabel = computed(() => [currentState.value.errorCount && `错误 ${currentState.value.errorCount}`, currentState.value.warningCount && `提示 ${currentState.value.warningCount}`].filter(Boolean).join(' · ') || (activeStrategy.value ? '检查通过' : '检查'))
const strategyContext = ref({ dataSource: 'mys', moongazerUid: '', records: [], loaded: false, loading: false, error: '', mysSelection: props.mysSelection, gameTeams: [] })
const strategyContextVersion = ref(0)
const contextTarget = ref(null)
const txtEditorRef = ref(null)
const jsonEditorRef = ref(null)
const pendingTxtToJson = ref(null)
const activeEditor = computed(() => currentFormat.value === 'txt' ? txtEditorRef.value : jsonEditorRef.value)

const assistantSnapshot = ref(null)
const syncAssistantSnapshot = () => {
  const snapshot = activeEditor.value?.getAssistantSnapshot?.()
  assistantSnapshot.value = snapshot?.document && activeStrategy.value
    ? { ...snapshot, document: { ...snapshot.document, id: `${activeStrategy.value.id}:${snapshot.document.id}` } }
    : null
  return assistantSnapshot.value
}
const handleContextUpdate = (context) => {
  strategyContext.value = { ...context }
  nextTick(syncAssistantSnapshot)
}

const updateState = (state) => {
  currentState.value = { ...currentState.value, ...(state || {}) }
  nextTick(syncAssistantSnapshot)
}
const saveCurrent = () => activeEditor.value?.save?.()
const refreshSidebarFiles = () => sidebarRef.value?.loadLocal?.()
const handleSaved = (result) => {
  if (activeStrategy.value && result?.fileName) activeStrategy.value.localPath = result.fileName
  refreshSidebarFiles()
}
const toggleChat = () => { syncAssistantSnapshot(); chatOpen.value = !chatOpen.value }
const toggleSidebar = () => {
  const show = sidebarCollapsed.value
  if (show && compactDock.value) chatOpen.value = false
  sidebarPreference.value = show
}
const openChecks = () => {
  if (currentFormat.value === 'txt') txtEditorRef.value?.openAuxDrawer?.('diagnostics')
  else jsonEditorRef.value?.openPreviewDrawer?.('diagnostics')
}
const locateFinding = async (finding) => {
  const editor = activeEditor.value
  const locate = currentFormat.value === 'txt' ? editor?.locateFinding : editor?.locateAction
  if (!locate || await locate(finding) === false) message.info('当前策略中未找到对应动作或源码位置。')
  else if (!chatDocked.value) chatOpen.value = false
}

// 新的切换意图会立即使旧读取失效；多次点击只显示一份未保存确认。
let discardPrompt
let discardDialog
const confirmDiscardIfDirty = async () => {
  await nextTick()
  if (currentState.value.saving) { message.info('请等待保存完成后再切换策略。'); return false }
  if (!currentState.value.dirty) return true
  if (!discardPrompt) discardPrompt = new Promise((resolve) => {
    // 先结束三选一对话框，再打开 TXT 的命名对话框；保存失败或取消均留在当前文档。
    const finish = (choice) => {
      discardDialog?.destroy()
      resolve(choice === 'save' ? Promise.resolve(saveCurrent()).then(result => result === true, () => false) : choice)
    }
    discardDialog = Modal.confirm({
      title: '当前策略尚未保存',
      content: '请选择如何处理当前修改。',
      footer: () => h('div', { style: 'display:flex;justify-content:flex-end;gap:8px' }, [
        h(Button, { onClick: () => finish(false) }, () => '取消'),
        h(Button, { onClick: () => finish(true) }, () => '放弃修改'),
        h(Button, { type: 'primary', disabled: !currentState.value.canSave, onClick: () => finish('save') }, () => '保存并继续'),
      ]),
      closable: true,
      onCancel: () => resolve(false),
    })
  }).finally(() => { discardPrompt = null; discardDialog = null })
  return discardPrompt
}
const beginSwitch = async () => {
  const request = ++openSequence
  if (!await confirmDiscardIfDirty() || request !== openSequence) return 0
  return request
}
const editorRevision = () => activeEditor.value?.getAssistantSnapshot?.()?.document?.revision
const verifySwitch = async (request, original) => {
  if (request !== openSequence) return false
  if (original !== editorRevision() || currentState.value.saving) {
    if (!await confirmDiscardIfDirty()) return false
  }
  return request === openSequence
}
async function mountDocument(request, format, { localPath = '', txtDraft = null, prefill = null } = {}) {
  if (request !== openSequence) return null
  // 先让聊天会话失效，再挂载新实例，文件名称不能作为会话身份。
  assistantSnapshot.value = null
  currentState.value = { ...emptyState(), fileName: localPath }
  pendingTxtToJson.value = txtDraft
  currentFormat.value = format
  activeStrategy.value = { id: request, localPath, prefill }
  await nextTick()
  if (request !== openSequence) return null
  syncAssistantSnapshot()
  return activeEditor.value
}
async function openLocalFile(item) {
  const request = await beginSwitch()
  if (!request) return
  const original = editorRevision()
  try {
    const format = String(item.format || '').toLowerCase() === 'json' ? 'json' : 'txt'
    const response = await (format === 'txt' ? apiMethods.getTxtStrategyFile(item.path) : apiMethods.getAutoFightFileContent(item.path))
    if (request !== openSequence) return
    if (response?.status !== 'success') throw response
    const data = response.data
    if (data?.content == null) throw new Error('文件读取未返回正文，已保留当前草稿。')
    const content = format === 'json' ? parseJsonFile(data.content) : data.content
    if (!await verifySwitch(request, original)) return
    const editor = await mountDocument(request, format, { localPath: item.path })
    if (format === 'txt') await editor?.loadExternalContent(item.path, content, data.version)
    else await editor?.loadExternalStrategy(item.path, content, data.version)
    syncAssistantSnapshot()
    if (layoutWidth.value < 720) sidebarPreference.value = false
  } catch (error) {
    if (request === openSequence) message.error(requestErrorMessage(error, '打开本机策略失败'))
  }
}
const parseJsonFile = (text) => {
  const value = typeof text === 'string' ? JSON.parse(text.replace(/^\uFEFF/u, '')) : text
  readStrategyParts(value)
  return value
}
const importFile = () => filePicker.value?.click()
async function handleImport(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  const format = /\.json$/iu.test(file.name) ? 'json' : /\.txt$/iu.test(file.name) ? 'txt' : ''
  if (!format) { message.warning('请选择 JSON 或 TXT 策略文件。'); return }
  if (format === 'txt' && file.size > 131075) { message.warning('请选择不超过 128 KiB 的 UTF-8 TXT 文件。'); return }
  const request = await beginSwitch()
  if (!request) return
  const original = editorRevision()
  try {
    const text = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer())
    const strategy = format === 'json' ? parseJsonFile(text) : null
    if (!await verifySwitch(request, original)) return
    const editor = await mountDocument(request, format)
    if (format === 'txt') await editor?.importFile(file, text)
    else await editor?.importFile(file, strategy)
    syncAssistantSnapshot()
  } catch (error) {
    if (request === openSequence) message.error(requestErrorMessage(error, '导入策略失败，请确认文件为 UTF-8 编码。'))
  }
}
const newDocument = async (format) => { const request = await beginSwitch(); return request ? mountDocument(request, format) : null }
const newJson = () => newDocument('json')
const newTxt = () => newDocument('txt')
const startPanelGeneration = async (instruction) => {
  const editor = await newJson()
  if (editor) editor.startQuickGeneration?.(instruction)
  else if (instruction) message.info('当前策略尚未切换；请取消未保存提示后重试起稿。')
}
const openTemplate = async () => (await newJson())?.loadUniversalTemplate?.()
const openBatch = async () => {
  // 批量起稿独立于当前文件，避免把某队结果误写回先前打开的策略。
  const editor = await newJson()
  editor?.openBatchPanel?.()
}
const handleTxtToJson = async (draft) => {
  const request = await beginSwitch()
  if (!request) return
  const editor = await mountDocument(request, 'json', { txtDraft: { ...draft } })
  editor?.openAIDrawer?.('convert')
}
const goPanel = async () => { if (await beginSwitch()) { openSequence++; chatOpen.value = false; emit('go-panel') } }

// 对话建议仅进入 JSON 候选流程，不触发保存。
const applyChatSuggestion = ({ instruction, documentId, baseRevision }) => {
  syncAssistantSnapshot()
  const current = assistantSnapshot.value?.document
  if (current?.id !== documentId || current?.revision !== baseRevision) { message.warning('策略内容已变化，请基于当前内容重新提问。'); return }
  if (currentFormat.value === 'txt') { txtEditorRef.value?.applyAssistantSuggestion?.(); return }
  if (!chatDocked.value) chatOpen.value = false
  activeEditor.value?.applyAssistantSuggestion?.(instruction)
}

// 推荐队伍切换仅消费一次 nonce，取消时保留当前文档及其来源。
const consumedPrefills = new Set()
watch(() => props.prefillTeam, async (value) => {
  const prefill = normalizePrefillTeam(value)
  if (!prefill.team.length || (prefill.nonce && consumedPrefills.has(prefill.nonce))) return
  const request = await beginSwitch()
  if (!request) return
  if (prefill.nonce) consumedPrefills.add(prefill.nonce)
  contextTarget.value = { source: prefill.source, uid: prefill.uid }
  strategyContextVersion.value++
  const editor = await mountDocument(request, 'json', { prefill })
  editor?.openAIDrawer?.('panel-generate')
}, { immediate: true })

// 依据工作台可用宽度切换停靠与抽屉；隐藏工作区时关闭弹层，保留会话。
onMounted(() => {
  if (!workbench.value) return
  layoutWidth.value = workbench.value.clientWidth
  observer = new ResizeObserver(([entry]) => {
    layoutWidth.value = entry.contentRect.width
    if (!layoutWidth.value) chatOpen.value = false
  })
  observer.observe(workbench.value)
})
onBeforeUnmount(() => { openSequence++; observer?.disconnect(); discardDialog?.destroy() })
</script>

<style scoped>
/* 三段式布局让顶栏、策略库和中央画布拥有稳定的视觉边界。 */
.combat-strategy-workbench { display: grid; grid-template-rows: auto minmax(0, 1fr); min-height: calc(100vh - 106px); overflow: hidden; border: 1px solid #eadfec; border-radius: 17px; background: #fffaff; color: #3f3349; box-shadow: 0 12px 30px rgba(112, 76, 121, .09); }
.combat-workbench-toolbar { display: grid; grid-template-columns: minmax(270px, .9fr) minmax(250px, 1fr) minmax(440px, 1.4fr); gap: 12px; align-items: center; min-height: 58px; padding: 8px 11px; border-bottom: 1px solid #eadfec; background: rgba(255,255,255,.92); }.combat-toolbar-left, .combat-toolbar-actions, .combat-toolbar-title { display: flex; align-items: center; gap: 8px; min-width: 0; }.combat-toolbar-left { overflow: hidden; }.combat-toolbar-icon { width: 30px; padding: 0; color: #704c79; font-size: 19px; }.combat-toolbar-title { overflow: hidden; }.combat-toolbar-title strong { overflow: hidden; max-width: 210px; color: #493d52; font-size: 13px; text-overflow: ellipsis; white-space: nowrap; }.combat-format-badge, .combat-dirty-badge { flex: 0 0 auto; padding: 3px 6px; border-radius: 5px; font-size: 10px; font-weight: 900; }.combat-format-badge--txt { background: #fce4f0; color: #a61d65; }.combat-format-badge--json { background: #e9e3f6; color: #5b4a8b; }.combat-dirty-badge { background: #fff0c9; color: #805000; }.combat-toolbar-left :deep(.ant-btn-link) { padding: 0 3px; color: #b24c89; font-size: 12px; }.combat-back-button { flex: 0 0 auto; }
.combat-toolbar-context { min-width: 0; }.combat-toolbar-context :deep(.strategy-context-bar) { width: 100%; }.combat-toolbar-actions { justify-content: flex-end; flex-wrap: wrap; }.combat-toolbar-actions :deep(.ant-btn) { min-height: 29px; padding: 3px 9px; color: #493d52; font-size: 12px; }.combat-toolbar-actions :deep(.ant-btn-primary) { color: #fff; background: #b24c89; border-color: #b24c89; }.combat-error-count { display: inline-flex; min-width: 17px; height: 17px; align-items: center; justify-content: center; margin-left: 5px; border-radius: 50%; background: #a83e4b; color: #fff; font-size: 10px; }
.combat-workbench-body { display: grid; grid-template-columns: 276px minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); height: 100%; min-height: 0; overflow: hidden; }.combat-workbench-body--sidebar-collapsed { grid-template-columns: minmax(0, 1fr); }.combat-workbench-canvas { min-width: 0; min-height: 0; overflow: auto; background: linear-gradient(135deg, #fff, #fff9fd 72%, #f8f2fb); }.combat-workbench-canvas :deep(.txt-workspace--embedded), .combat-workbench-canvas :deep(.json-strategy-workbench--embedded) { min-height: 100%; padding: 18px; }
@media (max-width: 1180px) { .combat-workbench-toolbar { grid-template-columns: minmax(260px, 1fr) minmax(220px, .9fr); }.combat-toolbar-actions { grid-column: 1 / -1; justify-content: flex-start; }.combat-strategy-workbench { min-height: calc(100vh - 76px); } }
@media (max-width: 720px) { .combat-workbench-toolbar { grid-template-columns: 1fr; gap: 5px; }.combat-toolbar-context { order: 3; }.combat-toolbar-actions { order: 2; }.combat-workbench-body { grid-template-columns: 1fr; grid-template-rows: auto; height: auto; overflow: visible; }.combat-workbench-canvas :deep(.txt-workspace--embedded), .combat-workbench-canvas :deep(.json-strategy-workbench--embedded) { padding: 10px; }.combat-strategy-workbench { border-radius: 11px; } }
</style>

<style scoped>
/* 顶栏与数据摘要各占一行；桌面端固定视口高度，让侧栏、画布与聊天框各自独立滚动。 */
.combat-strategy-workbench { grid-template-rows: auto auto minmax(0, 1fr); height: calc(100vh - 88px); min-height: 540px; }
.combat-workbench-toolbar { display: flex; justify-content: space-between; flex-wrap: wrap; }
.combat-toolbar-left { flex: 1 1 190px; }
.combat-toolbar-context { border-radius: 0; border-width: 0 0 1px; }
.combat-workbench-body--docked { grid-template-columns: 276px minmax(0, 1fr) clamp(315px, 27vw, 370px); }
.combat-workbench-body--docked.combat-workbench-body--sidebar-collapsed { grid-template-columns: minmax(0, 1fr) clamp(315px, 27vw, 370px); }
.combat-toolbar-btn--active { border-color: var(--workbench-blue) !important; background: color-mix(in srgb, var(--workbench-blue) 16%, transparent) !important; color: var(--workbench-blue-light) !important; }
@media (max-width: 720px) {
  .combat-strategy-workbench { height: auto; min-height: calc(100vh - 76px); }
  .combat-toolbar-actions { justify-content: flex-start; }
  .combat-toolbar-left { flex-basis: 100%; }
}
</style>

<style>
/* 深色主题：统一使用深藏青玻璃色板，避免多套变量覆盖造成刺眼白底按钮或层次断裂。 */
html[data-theme="dark"] .combat-strategy-workbench {
  --abgi-canvas: #0b1220;
  --abgi-surface: rgba(15, 23, 36, 0.9);
  --abgi-surface-solid: #131b2b;
  --abgi-surface-2: rgba(24, 33, 50, 0.88);
  --abgi-field: rgba(15, 23, 42, 0.78);
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #dbeafe;
  --abgi-text: #e2e8f0;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-field-border: rgba(148, 163, 184, 0.24);
  --abgi-separator: rgba(148, 163, 184, 0.12);
  --abgi-accent-soft: rgba(59, 130, 246, 0.18);
  color: #e2e8f0;
  background: linear-gradient(145deg, rgba(15, 23, 36, 0.96), rgba(9, 15, 27, 0.94)) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: 0 20px 60px rgba(2, 8, 23, 0.34) !important;
  backdrop-filter: blur(18px) saturate(125%);
}
html[data-theme="dark"] .combat-workbench-toolbar {
  background: rgba(15, 23, 36, 0.92) !important;
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .combat-toolbar-title strong,
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:not(.ant-btn-primary) {
  color: #e2e8f0 !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:not(.ant-btn-primary) {
  background: rgba(51, 65, 85, 0.5) !important;
  border-color: rgba(148, 163, 184, 0.22) !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:not(.ant-btn-primary):hover:not(:disabled) {
  background: rgba(59, 130, 246, 0.2) !important;
  border-color: rgba(96, 165, 250, 0.65) !important;
  color: #eff6ff !important;
}
html[data-theme="dark"] .combat-toolbar-actions .combat-toolbar-btn--active:not(.ant-btn-primary) {
  background: rgba(59, 130, 246, 0.22) !important;
  border-color: rgba(96, 165, 250, 0.72) !important;
  color: #dbeafe !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:disabled {
  color: rgba(148, 163, 184, 0.45) !important;
  background: rgba(30, 41, 59, 0.4) !important;
}
html[data-theme="dark"] .combat-toolbar-icon,
html[data-theme="dark"] .combat-back-button,
html[data-theme="dark"] .combat-toolbar-left .ant-btn-link {
  color: #79b8ff !important;
}
html[data-theme="dark"] .combat-format-badge,
html[data-theme="dark"] .combat-dirty-badge {
  background: rgba(59, 130, 246, 0.2) !important;
  color: #93c5fd !important;
  border: 1px solid rgba(147, 197, 253, 0.26);
}
html[data-theme="dark"] .combat-dirty-badge {
  background: rgba(245, 158, 11, 0.18) !important;
  color: #fcd34d !important;
  border-color: rgba(252, 211, 77, 0.26);
}
html[data-theme="dark"] .combat-workbench-canvas {
  background: radial-gradient(circle at 18% 0, rgba(59, 130, 246, 0.08), transparent 34%), var(--abgi-canvas) !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn-primary {
  color: #ffffff !important;
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn-primary:hover {
  background: #60a5fa !important;
}
html[data-theme="dark"] .combat-toolbar-context .ant-btn:not(.ant-btn-primary) {
  background: rgba(51, 65, 85, 0.45) !important;
  border-color: rgba(148, 163, 184, 0.22) !important;
  color: #cbd5e1 !important;
}
html[data-theme="dark"] .combat-toolbar-context .ant-btn-link:not(.ant-btn-primary) {
  background: transparent !important;
  border-color: transparent !important;
  color: #93c5fd !important;
}
</style>

<style scoped>
/* 工作台与 AI 推荐页共用深藏青玻璃层级，保证顶部工具栏和编辑画布连续。 */
.combat-strategy-workbench {
  /* 默认粉色主题变量与 MysTool 外层保持同一组柔和玻璃层级。 */
  --workbench-bg: rgba(255, 255, 255, 0.88);
  --workbench-surface: rgba(255, 248, 252, 0.90);
  --workbench-surface-soft: rgba(255, 255, 255, 0.94);
  --workbench-surface-hover: #fff1f8;
  --workbench-border: rgba(244, 180, 214, 0.72);
  --workbench-text: #3f274c;
  --workbench-text-secondary: #6f5d7a;
  --workbench-text-muted: #9683a2;
  --workbench-blue: #d9468f;
  --workbench-blue-light: #b24c89;
  min-height: calc(100vh - 106px);
  border: 1px solid var(--workbench-border);
  border-radius: 16px;
  background: var(--workbench-bg);
  color: var(--workbench-text);
  box-shadow: 0 12px 30px rgba(112, 76, 121, .09);
}

/* 深色模式保留原有深藏青玻璃底与科技蓝强调色。 */
:global(html[data-theme="dark"]) .combat-strategy-workbench {
  --workbench-bg: rgba(9, 15, 27, .96);
  --workbench-surface: rgba(15, 23, 36, .88);
  --workbench-surface-soft: rgba(15, 23, 42, .72);
  --workbench-surface-hover: rgba(18, 28, 45, .86);
  --workbench-border: rgba(148, 163, 184, .18);
  --workbench-text: #f1f5f9;
  --workbench-text-secondary: #94a3b8;
  --workbench-text-muted: #64748b;
  --workbench-blue: #3b82f6;
  background: linear-gradient(145deg, rgba(15, 23, 36, .96), rgba(9, 15, 27, .92));
  box-shadow: 0 20px 60px rgba(2, 8, 23, .28);
  backdrop-filter: blur(18px) saturate(125%);
}

.combat-workbench-toolbar {
  border-bottom: 1px solid var(--workbench-border);
  background: var(--workbench-surface);
}

.combat-toolbar-title strong,
.combat-toolbar-actions :deep(.ant-btn:not(.ant-btn-primary)) {
  color: var(--workbench-text) !important;
}

.combat-toolbar-icon,
.combat-back-button,
.combat-toolbar-left :deep(.ant-btn-link) {
  color: var(--workbench-blue-light) !important;
}

.combat-format-badge,
.combat-dirty-badge {
  border: 1px solid rgba(147, 197, 253, .28);
  background: color-mix(in srgb, var(--workbench-blue) 16%, transparent);
  color: var(--workbench-blue-light);
}

.combat-dirty-badge {
  border-color: rgba(251, 191, 36, .28);
  background: rgba(245, 158, 11, .16);
  color: #805000;
}

.combat-toolbar-actions :deep(.ant-btn) {
  border-color: var(--workbench-border) !important;
  background: var(--workbench-surface-soft) !important;
  color: var(--workbench-text-secondary) !important;
}

.combat-toolbar-actions :deep(.ant-btn:hover:not(:disabled)) {
  border-color: color-mix(in srgb, var(--workbench-blue) 68%, transparent) !important;
  background: color-mix(in srgb, var(--workbench-blue) 12%, white) !important;
  color: var(--workbench-text) !important;
}

.combat-toolbar-actions :deep(.ant-btn-primary) {
  border-color: var(--workbench-blue) !important;
  background: linear-gradient(135deg, var(--workbench-blue-light), var(--workbench-blue)) !important;
  color: #ffffff !important;
}

.combat-toolbar-actions :deep(.ant-btn:disabled) {
  border-color: rgba(148, 163, 184, .1) !important;
  background: color-mix(in srgb, var(--workbench-surface-soft) 55%, transparent) !important;
  color: var(--workbench-text-muted) !important;
}

.combat-toolbar-context :deep(.strategy-context-bar) {
  border-color: var(--workbench-border) !important;
  background: var(--workbench-surface-soft) !important;
  color: var(--workbench-text) !important;
  box-shadow: none !important;
}

.combat-toolbar-context :deep(.strategy-context-compact-summary strong),
.combat-toolbar-context :deep(.strategy-context-compact-summary span),
.combat-toolbar-context :deep(.strategy-context-compact-details > span) {
  color: var(--workbench-text-secondary) !important;
}

.combat-toolbar-context :deep(.strategy-context-compact-summary strong) {
  color: var(--workbench-text) !important;
}

.combat-toolbar-context :deep(.strategy-context-compact-divider),
.combat-toolbar-context :deep(.strategy-context-compact-details) {
  border-color: var(--workbench-border) !important;
}

.combat-toolbar-context :deep(.ant-radio-button-wrapper),
.combat-toolbar-context :deep(.ant-select-selector),
.combat-toolbar-context :deep(.ant-btn) {
  border-color: var(--workbench-border) !important;
  background: var(--workbench-surface-soft) !important;
  color: var(--workbench-text-secondary) !important;
}

.combat-toolbar-context :deep(.ant-radio-button-wrapper-checked),
.combat-toolbar-context :deep(.ant-btn-primary) {
  border-color: var(--workbench-blue) !important;
  background: var(--workbench-blue) !important;
  color: #eff6ff !important;
}

.combat-workbench-body {
  background: var(--workbench-bg);
}

.combat-workbench-canvas {
  background: var(--workbench-bg);
}

.combat-workbench-canvas :deep(.txt-workspace--embedded),
.combat-workbench-canvas :deep(.json-strategy-workbench--embedded) {
  background: transparent !important;
}

.combat-strategy-workbench :deep(.ant-input),
.combat-strategy-workbench :deep(.ant-input-affix-wrapper),
.combat-strategy-workbench :deep(.ant-input-number),
.combat-strategy-workbench :deep(.ant-select-selector),
.combat-strategy-workbench :deep(textarea) {
  border-color: var(--workbench-border) !important;
  background: var(--workbench-surface-soft) !important;
  color: var(--workbench-text) !important;
  box-shadow: none !important;
}

/* 深色覆盖使用 Vue scoped 支持的全局祖先限定，避免属性选择器失效。 */
:global(html[data-theme="dark"]) .combat-workbench-toolbar { background: rgba(15, 23, 36, .88); }
:global(html[data-theme="dark"]) .combat-workbench-canvas { background: radial-gradient(circle at 18% 0, rgba(59, 130, 246, .1), transparent 34%), var(--workbench-bg); }
:global(html[data-theme="dark"]) .combat-toolbar-actions :deep(.ant-btn:hover:not(:disabled)) { background: rgba(37, 99, 235, .2) !important; color: #dbeafe !important; }
:global(html[data-theme="dark"]) .combat-strategy-workbench :deep(.ant-input),
:global(html[data-theme="dark"]) .combat-strategy-workbench :deep(.ant-input-affix-wrapper),
:global(html[data-theme="dark"]) .combat-strategy-workbench :deep(.ant-input-number),
:global(html[data-theme="dark"]) .combat-strategy-workbench :deep(.ant-select-selector),
:global(html[data-theme="dark"]) .combat-strategy-workbench :deep(textarea) { border-color: rgba(148, 163, 184, .22) !important; background: rgba(15, 23, 42, .72) !important; }

.combat-strategy-workbench :deep(.ant-input::placeholder),
.combat-strategy-workbench :deep(textarea::placeholder),
.combat-strategy-workbench :deep(.ant-select-selection-placeholder) {
  color: var(--workbench-text-muted) !important;
}

@media (max-width: 720px) {
  .combat-strategy-workbench {
    min-height: calc(100vh - 76px);
    border-radius: 11px;
  }
}
</style>
