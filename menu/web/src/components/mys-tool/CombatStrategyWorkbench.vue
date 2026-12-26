<template>
  <section class="combat-strategy-workbench" aria-label="战斗策略统一工作台">
    <!-- 顶栏只承载工作台级状态和动作，编辑器内部工具通过稳定 expose 入口接入。 -->
    <header class="combat-workbench-toolbar">
      <div class="combat-toolbar-left">
        <a-button type="text" class="combat-toolbar-icon" :aria-label="sidebarCollapsed ? '展开策略库' : '折叠策略库'" @click="sidebarCollapsed = !sidebarCollapsed">{{ sidebarCollapsed ? '☰' : '‹' }}</a-button>
        <a-button type="link" size="small" class="combat-back-button" @click="$emit('go-panel')">← 角色面板</a-button>
        <div class="combat-toolbar-title">
          <strong>{{ currentState.fileName || '未命名草稿' }}</strong>
          <span class="combat-format-badge" :class="`combat-format-badge--${currentFormat}`">{{ currentFormat.toUpperCase() }}</span>
          <span v-if="currentState.dirty" class="combat-dirty-badge">未保存</span>
        </div>
        <a-button size="small" type="link" @click="showEmptyGuide">新建 / 起稿</a-button>
      </div>
      <div class="combat-toolbar-context">
        <StrategyContextBar
          :key="strategyContextVersion"
          compact
          :mys-records="mysRecords"
          :mys-loaded="mysLoaded"
          :mys-loading="mysLoading"
          :mys-error="mysError"
          :mys-uid="mysUid"
          @update:context="handleContextUpdate"
          @read-cache="$emit('read-cache')"
          @go-panel="$emit('go-panel')"
        />
      </div>
      <div class="combat-toolbar-actions">
        <a-button size="small" :disabled="!currentState.canUndo" @click="activeEditor?.undo?.()">撤销</a-button>
        <a-button size="small" :disabled="!currentState.canRedo" @click="activeEditor?.redo?.()">重做</a-button>
        <a-button size="small" @click="openAuxiliary">辅助面板<span v-if="currentState.errorCount" class="combat-error-count">{{ currentState.errorCount }}</span></a-button>
        <a-button size="small" @click="openAi">AI 生成 / 微调</a-button>
        <a-button type="primary" size="small" :loading="currentState.busy" :disabled="!currentState.canSave" @click="saveCurrent">保存 / 写入 BetterGI</a-button>
      </div>
    </header>

    <div class="combat-workbench-body" :class="{ 'combat-workbench-body--sidebar-collapsed': sidebarCollapsed }">
      <CombatStrategySidebar
        v-show="!sidebarCollapsed"
        ref="sidebarRef"
        @select-local="openLocalFile"
      />
      <main class="combat-workbench-canvas">
        <CombatStrategyEmptyGuide
          v-if="!activeStrategy"
          @open-local="showLocalStrategies"
          @panel-generate="startPanelGeneration"
          @game-team-generate="startGameTeamGeneration"
          @new-txt="newTxt"
          @new-json="newJson"
        />
        <TxtCombatStrategyEditor
          v-else-if="currentFormat === 'txt'"
          ref="txtEditorRef"
          embedded
          :character-records="strategyContext.records"
          :data-source="strategyContext.dataSource"
          :moongazer-uid="strategyContext.moongazerUid"
          @state-change="updateState"
          @convert-to-json="handleTxtToJson"
        />
        <JsonCombatStrategyEditor
          v-else
          ref="jsonEditorRef"
          embedded
          :character-records="strategyContext.records"
          :character-loaded="strategyContext.loaded"
          :character-loading="strategyContext.loading"
          :data-source="strategyContext.dataSource"
          :moongazer-uid="strategyContext.moongazerUid"
          :external-txt-draft="pendingTxtToJson"
          :prefill-team="prefillTeam"
          @state-change="updateState"
          @refresh-files="refreshSidebarFiles"
        />
      </main>
    </div>
  </section>
</template>

<script setup>
// 统一工作台只编排编辑器契约、文件选择和数据上下文，不复制编辑器内部业务。
import { computed, nextTick, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'
import StrategyContextBar from './StrategyContextBar.vue'
import CombatStrategySidebar from './CombatStrategySidebar.vue'
import CombatStrategyEmptyGuide from './CombatStrategyEmptyGuide.vue'
import TxtCombatStrategyEditor from './TxtCombatStrategyEditor.vue'
import JsonCombatStrategyEditor from './JsonCombatStrategyEditor.vue'

const props = defineProps({
  mysRecords: { type: Array, default: () => [] },
  mysLoaded: { type: Boolean, default: false },
  mysLoading: { type: Boolean, default: false },
  mysError: { type: String, default: '' },
  mysUid: { type: [String, Number], default: '' },
  // AI 推荐队伍切入时传入的四人角色名，由 JSON 编辑器负责校验并填入队伍。
  prefillTeam: { type: [Object, Array], default: null },
})
const emit = defineEmits(['read-cache', 'go-panel'])

const sidebarCollapsed = ref(false)
const activeStrategy = ref(null)
const currentFormat = ref('txt')
const currentState = ref({ fileName: '', format: 'txt', dirty: false, canSave: false, busy: false, canUndo: false, canRedo: false, errorCount: 0, warningCount: 0 })
const strategyContext = ref({ dataSource: 'mys', moongazerUid: '', records: [], loaded: false, loading: false, error: '' })
const strategyContextVersion = ref(0)
const txtEditorRef = ref(null)
const jsonEditorRef = ref(null)
const pendingTxtToJson = ref(null)
const activeEditor = computed(() => currentFormat.value === 'txt' ? txtEditorRef.value : jsonEditorRef.value)

const unwrapData = (response) => response?.data && typeof response.data === 'object' ? response.data : response || {}
const errorText = (error, fallback) => String(error?.message || error?.error || error?.response?.data?.message || fallback)

// 接收上下文栏状态；预填切换期间优先保留正在请求的目标上下文。
const handleContextUpdate = (context) => {
  strategyContext.value = { ...strategyContext.value, ...(context || {}) }
}

const updateState = (state) => {
  currentState.value = { ...currentState.value, ...(state || {}) }
  if (state?.format) currentFormat.value = state.format
}
const showEmptyGuide = () => { activeStrategy.value = null; currentState.value = { ...currentState.value, fileName: '', dirty: false, canSave: false, canUndo: false, canRedo: false, errorCount: 0 } }
// 空状态入口展开本机策略侧栏，供用户选择已有文件。
const showLocalStrategies = () => { sidebarCollapsed.value = false }

const openLocalFile = async (item) => {
  try {
    const data = unwrapData(await apiMethods.getAutoFightFileContent(item.path))
    const format = String(item.format || data.format || '').toLowerCase()
    activeStrategy.value = { fileName: item.path || item.name, format }
    currentFormat.value = format === 'json' ? 'json' : 'txt'
    currentState.value = { ...currentState.value, fileName: item.path || item.name, format: currentFormat.value, dirty: false }
    await nextTick()
    if (currentFormat.value === 'txt') {
      txtEditorRef.value?.loadExternalContent(item.path || item.name, data.content || '')
    } else {
      jsonEditorRef.value?.loadExternalStrategy(item.path || item.name, JSON.parse(data.content || '{}'))
    }
  } catch (error) {
    message.error(errorText(error, '打开本机策略失败'))
  }
}

const newTxt = async () => {
  activeStrategy.value = { fileName: '', format: 'txt' }
  currentFormat.value = 'txt'
  pendingTxtToJson.value = null
  await nextTick()
  await txtEditorRef.value?.newDocument?.()
}
const newJson = async () => {
  activeStrategy.value = { fileName: '', format: 'json' }
  currentFormat.value = 'json'
  pendingTxtToJson.value = null
  await nextTick()
  jsonEditorRef.value?.resetStrategy?.()
}
const startPanelGeneration = async () => {
  await newJson()
  jsonEditorRef.value?.openAIDrawer?.('panel-generate')
}
const startGameTeamGeneration = async () => {
  await newJson()
  jsonEditorRef.value?.openAIDrawer?.('game-teams')
}
const refreshSidebarFiles = () => {
  sidebarRef.value?.loadLocal?.()
}
const handleTxtToJson = async (draft) => {
  pendingTxtToJson.value = draft ? { ...draft } : null
  activeStrategy.value = { fileName: draft?.fileName || '新战斗策略.json', format: 'json' }
  currentFormat.value = 'json'
  await nextTick()
  jsonEditorRef.value?.openAIDrawer?.('convert')
}
const openAuxiliary = () => {
  if (currentFormat.value === 'txt') txtEditorRef.value?.openAuxDrawer?.(currentState.value.errorCount ? 'diagnostics' : 'preview')
  else jsonEditorRef.value?.openPreviewDrawer?.(currentState.value.errorCount ? 'diagnostics' : 'preview')
}
const openAi = () => { if (currentFormat.value === 'json') jsonEditorRef.value?.openAIDrawer?.('refine'); else message.info('TXT 策略可先转换为 JSON，再使用 AI 生成 / 微调') }
const saveCurrent = () => activeEditor.value?.save?.()

// 统一兼容旧数组和带上下文的新预填对象，并保留每次点击的 nonce。
const normalizePrefill = (value) => {
  const objectValue = value && !Array.isArray(value) && typeof value === 'object' ? value : {}
  const names = Array.isArray(value) ? value : (objectValue.team || objectValue.characterNames || [])
  return {
    nonce: Number(objectValue.nonce) || 0,
    source: objectValue.source === 'moongazer' ? 'moongazer' : 'mys',
    uid: String(objectValue.uid || '').trim(),
    mysSelection: objectValue.mysSelection && typeof objectValue.mysSelection === 'object' ? { ...objectValue.mysSelection } : null,
    team: [...new Set((Array.isArray(names) ? names : []).map((name) => String(name || '').trim()).filter(Boolean))].slice(0, 4),
    // 兼容旧数组预填，并为没有队伍名称的对象生成角色拼接名。
    teamName: String(objectValue.teamName || '').trim() || [...new Set((Array.isArray(names) ? names : []).map((name) => String(name || '').trim()).filter(Boolean))].slice(0, 4).join('·'),
  }
}

// 推荐队伍进入策略工作台时切换上下文栏，并等待 JSON 编辑器就绪后传入完整预填对象。
const applyPrefillTeam = async (value) => {
  const prefill = normalizePrefill(value)
  const team = prefill.team
  if (!team.length) return
  try {
    localStorage.setItem('abgi.strategy.dataSource', prefill.source)
    if (prefill.source === 'moongazer' && prefill.uid) localStorage.setItem('abgi.strategy.moongazerUid', prefill.uid)
    if (prefill.source === 'mys') localStorage.removeItem('abgi.strategy.moongazerUid')
    strategyContextVersion.value += 1
  } catch {
    message.warning('无法保存策略数据源切换状态，请在策略工作台顶部手动切换来源')
  }
  activeStrategy.value = { fileName: '', format: 'json' }
  currentFormat.value = 'json'
  pendingTxtToJson.value = null
  await nextTick()
  jsonEditorRef.value?.prefillTeam?.(prefill)
  jsonEditorRef.value?.openAIDrawer?.('panel-generate')
}

// 只响应新的四人名单，避免策略编辑过程中的普通状态更新反复覆盖用户选择。
watch(() => props.prefillTeam, (team) => {
  if ((Array.isArray(team) && team.length) || (team && typeof team === 'object' && team.team?.length)) applyPrefillTeam(team)
}, { deep: true })

// 保留外部传入属性的响应式引用，避免工作台包裹后丢失面板状态更新。
void props
</script>

<style scoped>
/* 三段式布局让顶栏、策略库和中央画布拥有稳定的视觉边界。 */
.combat-strategy-workbench { display: grid; grid-template-rows: auto minmax(0, 1fr); min-height: calc(100vh - 106px); overflow: hidden; border: 1px solid #eadfec; border-radius: 17px; background: #fffaff; color: #3f3349; box-shadow: 0 12px 30px rgba(112, 76, 121, .09); }
.combat-workbench-toolbar { display: grid; grid-template-columns: minmax(270px, .9fr) minmax(250px, 1fr) minmax(440px, 1.4fr); gap: 12px; align-items: center; min-height: 58px; padding: 8px 11px; border-bottom: 1px solid #eadfec; background: rgba(255,255,255,.92); }.combat-toolbar-left, .combat-toolbar-actions, .combat-toolbar-title { display: flex; align-items: center; gap: 8px; min-width: 0; }.combat-toolbar-left { overflow: hidden; }.combat-toolbar-icon { width: 30px; padding: 0; color: #704c79; font-size: 19px; }.combat-toolbar-title { overflow: hidden; }.combat-toolbar-title strong { overflow: hidden; max-width: 210px; color: #493d52; font-size: 13px; text-overflow: ellipsis; white-space: nowrap; }.combat-format-badge, .combat-dirty-badge { flex: 0 0 auto; padding: 3px 6px; border-radius: 5px; font-size: 10px; font-weight: 900; }.combat-format-badge--txt { background: #fce4f0; color: #a61d65; }.combat-format-badge--json { background: #e9e3f6; color: #5b4a8b; }.combat-dirty-badge { background: #fff0c9; color: #805000; }.combat-toolbar-left :deep(.ant-btn-link) { padding: 0 3px; color: #b24c89; font-size: 12px; }.combat-back-button { flex: 0 0 auto; }
.combat-toolbar-context { min-width: 0; }.combat-toolbar-context :deep(.strategy-context-bar) { width: 100%; }.combat-toolbar-actions { justify-content: flex-end; flex-wrap: wrap; }.combat-toolbar-actions :deep(.ant-btn) { min-height: 29px; padding: 3px 9px; color: #493d52; font-size: 12px; }.combat-toolbar-actions :deep(.ant-btn-primary) { color: #fff; background: #b24c89; border-color: #b24c89; }.combat-error-count { display: inline-flex; min-width: 17px; height: 17px; align-items: center; justify-content: center; margin-left: 5px; border-radius: 50%; background: #a83e4b; color: #fff; font-size: 10px; }
.combat-workbench-body { display: grid; grid-template-columns: 276px minmax(0, 1fr); min-height: 0; }.combat-workbench-body--sidebar-collapsed { grid-template-columns: minmax(0, 1fr); }.combat-workbench-canvas { min-width: 0; min-height: 0; overflow: auto; background: linear-gradient(135deg, #fff, #fff9fd 72%, #f8f2fb); }.combat-workbench-canvas :deep(.txt-workspace--embedded), .combat-workbench-canvas :deep(.json-strategy-workbench--embedded) { min-height: 100%; padding: 18px; }
@media (max-width: 1180px) { .combat-workbench-toolbar { grid-template-columns: minmax(260px, 1fr) minmax(220px, .9fr); }.combat-toolbar-actions { grid-column: 1 / -1; justify-content: flex-start; }.combat-strategy-workbench { min-height: calc(100vh - 76px); } }
@media (max-width: 720px) { .combat-workbench-toolbar { grid-template-columns: 1fr; gap: 5px; }.combat-toolbar-context { order: 3; }.combat-toolbar-actions { order: 2; }.combat-workbench-body { grid-template-columns: 1fr; }.combat-workbench-canvas :deep(.txt-workspace--embedded), .combat-workbench-canvas :deep(.json-strategy-workbench--embedded) { padding: 10px; }.combat-strategy-workbench { border-radius: 11px; } }
</style>

<style>
/* 深色主题：使用通透提亮的灰蓝玻璃层级，避免纯黑底色压抑、层次糊在一起。 */
html[data-theme="dark"] .combat-strategy-workbench {
  --abgi-canvas: #1f2430;
  --abgi-surface: #252b38;
  --abgi-surface-solid: #252b38;
  --abgi-surface-2: #2d3444;
  --abgi-field: #353d50;
  --abgi-accent: #7aa2f7;
  --abgi-accent-text: #edf1f7;
  --abgi-text: #edf1f7;
  --abgi-text-secondary: #b8c0d4;
  --abgi-text-muted: rgba(226, 232, 240, 0.68);
  --abgi-border: rgba(226, 232, 240, 0.14);
  --abgi-field-border: rgba(226, 232, 240, 0.2);
  --abgi-separator: rgba(226, 232, 240, 0.1);
  --abgi-accent-soft: rgba(122, 162, 247, 0.18);
  color: #f3f5fa;
  background: var(--abgi-canvas) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: 0 16px 38px rgba(10, 14, 24, 0.3) !important;
  backdrop-filter: blur(18px) saturate(125%);
}
html[data-theme="dark"] .combat-workbench-toolbar {
  background: rgba(37, 43, 56, 0.94) !important;
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .combat-toolbar-title strong,
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:not(.ant-btn-primary) {
  color: #eef1f8 !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:not(.ant-btn-primary) {
  background: rgba(58, 63, 80, 0.72) !important;
  border-color: rgba(255, 255, 255, 0.18) !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:not(.ant-btn-primary):hover:not(:disabled) {
  background: rgba(74, 82, 104, 0.88) !important;
  border-color: rgba(96, 165, 250, 0.65) !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn:disabled {
  color: rgba(203, 213, 225, 0.45) !important;
  background: rgba(45, 49, 62, 0.45) !important;
}
html[data-theme="dark"] .combat-toolbar-icon,
html[data-theme="dark"] .combat-back-button,
html[data-theme="dark"] .combat-toolbar-left .ant-btn-link {
  color: #79b8ff !important;
}
html[data-theme="dark"] .combat-format-badge,
html[data-theme="dark"] .combat-dirty-badge {
  background: rgba(59, 130, 246, 0.22) !important;
  color: #93c5fd !important;
  border: 1px solid rgba(147, 197, 253, 0.28);
}
html[data-theme="dark"] .combat-dirty-badge {
  background: rgba(245, 158, 11, 0.2) !important;
  color: #fcd34d !important;
  border-color: rgba(252, 211, 77, 0.28);
}
html[data-theme="dark"] .combat-workbench-canvas {
  background: radial-gradient(circle at 20% 0, rgba(122, 162, 247, 0.07), transparent 34%), var(--abgi-canvas) !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn-primary {
  color: #ffffff !important;
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .combat-toolbar-actions .ant-btn-primary:hover {
  background: #91b4ff !important;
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
