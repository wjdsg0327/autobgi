<template>
  <!-- 简易编辑器用时间线表达执行顺序，应用配置与业务步骤分开呈现。 -->
  <section class="maa-simple-editor">
    <header class="simple-header">
      <div>
        <h2>简易步骤</h2>
        <p>选择应用，按顺序添加操作，运行时会自动切换窗口。</p>
      </div>
      <div class="simple-header-actions">
        <a-tag v-if="!state.eligible" color="orange">当前流程请使用高级画布</a-tag>
        <a-button :disabled="locked" @click="addApplication"><AppstoreAddOutlined /> 添加应用</a-button>
        <a-button type="primary" :disabled="locked || !state.eligible" @click="addStep('input-text')"><PlusOutlined /> 添加操作</a-button>
      </div>
    </header>

    <!-- 复杂图不被压平，明确提供返回高级编辑的入口。 -->
    <a-alert v-if="!state.eligible" type="warning" show-icon :message="state.reason" description="该流程包含分支、循环或自定义动作。请在高级画布中继续编辑。" class="simple-alert" />

    <div v-if="state.eligible" class="simple-layout">
      <aside class="application-panel">
        <div class="panel-title"><strong>我的应用</strong><span>{{ displayApplications.length }}</span></div>
        <div v-for="app in displayApplications" :key="app.alias" class="application-card" :class="{ active: selectedAlias === app.alias }" role="button" tabindex="0" @click="selectApplication(app.alias)" @keydown.enter="selectApplication(app.alias)">
          <span class="app-icon"><DesktopOutlined /></span>
          <span class="app-copy"><strong>{{ app.label }}</strong><small>{{ app.param?.selector?.processName || app.param?.selector?.windowName || '未设置窗口条件' }}</small><em v-if="app.pending">待绑定到步骤</em></span>
          <span class="application-actions" @click.stop>
            <a-button type="text" size="small" aria-label="编辑应用" @click="editApplication(app)"><EditOutlined /></a-button>
            <a-button type="text" size="small" danger aria-label="删除应用" @click="deleteApplication(app)"><DeleteOutlined /></a-button>
          </span>
        </div>
        <a-empty v-if="!displayApplications.length" :image="simpleImage" description="先添加一个应用" />
        <a-button block :disabled="locked" class="application-add" @click="addApplication"><PlusOutlined /> 添加应用</a-button>
      </aside>

      <section class="step-panel">
        <div class="panel-title"><strong>执行步骤</strong><span>{{ state.steps.length }} 步</span></div>
        <a-empty v-if="!state.steps.length" :image="simpleImage" description="还没有步骤，点击右上角添加操作" />
        <div v-else class="step-list">
          <article v-for="(step, index) in state.steps" :key="step.nodeId" class="step-card" :class="{ selected: selectedId === step.nodeId, running: run.currentNode === step.nodeId, failed: run.status === 'failed' && run.currentNode === step.nodeId }" @click="selectStep(step.nodeId)">
            <span class="step-number">{{ index + 1 }}</span>
            <div class="step-main">
              <div class="step-title"><strong>{{ step.node?.label || kindLabel(step.kind) }}</strong><a-tag v-if="step.alias" color="blue">{{ applicationLabel(step.alias) }}</a-tag><a-tag v-else-if="step.kind !== 'wait'" color="orange">未选择应用</a-tag></div>
              <small>{{ kindLabel(step.kind) }}<span v-if="step.kind !== 'wait'"> · {{ applicationHint(step.alias) }}</span></small>
            </div>
            <div class="step-actions" @click.stop>
              <a-button type="text" size="small" :disabled="locked || index === 0" aria-label="上移" @click="move(step.nodeId, index - 1)"><ArrowUpOutlined /></a-button>
              <a-button type="text" size="small" :disabled="locked || index === state.steps.length - 1" aria-label="下移" @click="move(step.nodeId, index + 1)"><ArrowDownOutlined /></a-button>
              <a-button type="text" size="small" :disabled="locked" aria-label="复制" @click="emit('copy', step.nodeId)"><CopyOutlined /></a-button>
              <a-button type="text" size="small" danger :disabled="locked" aria-label="删除" @click="emit('delete', step.nodeId)"><DeleteOutlined /></a-button>
            </div>
          </article>
        </div>
        <a-button v-if="state.eligible" block dashed :disabled="locked" class="step-add" @click="addStep('input-text')"><PlusOutlined /> 添加下一步</a-button>
      </section>

      <aside class="simple-inspector">
        <div class="panel-title"><strong>步骤设置</strong><span v-if="selectedStep">{{ selectedStep.node?.label || '当前步骤' }}</span></div>
        <a-empty v-if="!selectedStep" :image="simpleImage" description="选择一个步骤开始设置" />
        <template v-else>
          <label class="field"><span>步骤名称</span><a-input :value="selectedStep.node?.label" :disabled="locked" @blur="field('label', $event.target.value)" /></label>
          <label v-if="selectedStep.kind !== 'wait'" class="field"><span>目标应用</span><a-select :value="selectedStep.alias" :disabled="locked" allow-clear show-search :options="applicationOptions" placeholder="选择应用" @change="assign" /></label>
          <a-alert v-if="selectedStep.kind !== 'wait' && !selectedStep.alias" type="info" show-icon message="先选择应用，运行时会自动获取并切换窗口。" />
          <section v-if="selectedStep.kind === 'text-click'" class="setting-section"><h3>识别文字</h3><a-select mode="tags" :value="flat(selectedStep).expected || []" :disabled="locked" placeholder="输入文字后按回车" @change="field('expected', $event)" /><a-select :value="flat(selectedStep).model || undefined" :disabled="locked" :options="modelOptions" show-search allow-clear placeholder="选择 OCR 模型" @change="field('model', $event || '')" /><a-input-number :value="flat(selectedStep).threshold" :disabled="locked" :min="0" :max="1" :step="0.05" addon-after="阈值" @change="field('threshold', $event)" /><a-button block :disabled="locked" @click="emit('pick', 'roi')"><AimOutlined /> 从窗口框选范围</a-button></section>
          <section v-else-if="selectedStep.kind === 'image-click'" class="setting-section"><h3>识别图片</h3><a-select :value="flat(selectedStep).template" :disabled="locked" :options="imageOptions" show-search allow-clear placeholder="选择图片资源" @change="field('template', $event)" /><a-button block :disabled="locked" @click="emit('pick', 'image')"><CameraOutlined /> 截图保存图片</a-button></section>
          <section v-else-if="selectedStep.kind === 'coordinate-click'" class="setting-section"><h3>点击位置</h3><a-button block :disabled="locked" @click="emit('pick', 'point')"><AimOutlined /> 从目标窗口点选位置</a-button><span class="value-hint">{{ coordinateText }}</span></section>
          <section v-else-if="selectedStep.kind === 'input-text'" class="setting-section"><h3>输入内容</h3><a-textarea :value="flat(selectedStep).input_text || ''" :disabled="locked" :rows="4" placeholder="要输入到当前窗口的内容" @blur="field('input_text', $event.target.value)" /></section>
          <section v-else-if="selectedStep.kind === 'key'" class="setting-section"><h3>快捷键</h3><a-select :value="hotkeyValue" :disabled="locked" :options="hotkeyOptions" show-search @change="setHotkey" /><a-input v-if="hotkeyValue === 'custom'" :value="keyText" :disabled="locked" placeholder="例如 Ctrl+C" @blur="setCustomHotkey($event.target.value)" /></section>
          <section v-else-if="selectedStep.kind === 'wait'" class="setting-section"><h3>等待</h3><a-input-number :value="flat(selectedStep).post_delay || 1000" :disabled="locked" :min="0" :step="100" addon-after="毫秒" @change="field('post_delay', $event)" /></section>
          <a-button block type="primary" :disabled="locked" @click="emit('test', selectedStep.nodeId)"><ExperimentOutlined /> 试运行此步</a-button>
        </template>
      </aside>
    </div>

    <!-- 选择窗口后统一写入应用参数，避免用户理解 selector、alias 等底层字段。 -->
    <a-modal v-model:open="applicationOpen" :title="editingAlias ? '编辑应用窗口' : '添加应用窗口'" :footer="null">
      <a-alert type="info" show-icon message="默认自动获取当前焦点窗口；填写程序路径后会按启动进程及子进程自动获取。多窗口或后台运行时再补充高级匹配条件。" />
      <a-alert v-if="scanError" type="error" show-icon :message="scanError" />
      <div class="scan-row"><a-button :loading="scanning" @click="scanWindows"><ReloadOutlined /> 扫描窗口</a-button><span>{{ windows.length ? '找到 ' + windows.length + ' 个窗口' : '尚未扫描' }}</span></div>
      <a-select v-model:value="applicationForm.windowKey" allow-clear show-search placeholder="选择已打开窗口" :options="windowOptions" @change="selectWindow" />
      <a-input v-model:value="applicationForm.label" placeholder="应用名称，例如 记事本" />
      <a-input v-model:value="applicationForm.executable" placeholder="程序路径（填写后自动识别进程和窗口，例如 C:\\Windows\\notepad.exe）" />
      <a-input v-model:value="applicationForm.argumentsText" placeholder="启动参数（每行一个）" />
      <a-input v-model:value="applicationForm.workingDirectory" placeholder="工作目录（可选）" />
      <a-collapse ghost><a-collapse-panel key="advanced" header="高级匹配（可选）"><div class="application-filters"><a-input v-model:value="applicationForm.processName" placeholder="进程名（通常无需填写）" /><a-input v-model:value="applicationForm.className" placeholder="窗口类名（通常无需填写）" /><a-input v-model:value="applicationForm.windowName" placeholder="窗口标题（多窗口时填写）" /></div></a-collapse-panel></a-collapse>
      <a-checkbox v-model:checked="applicationForm.startIfMissing">应用未打开时自动启动并自动识别窗口</a-checkbox>
      <p class="modal-hint">为避免误操作，匹配到多个窗口时会要求补充标题条件。</p>
      <template #footer>
        <a-button @click="applicationOpen = false">取消</a-button>
        <a-button type="primary" :disabled="scanning" @click="saveApplication">使用此应用</a-button>
      </template>
    </a-modal>
  </section>
</template>

<script setup>
// 简易编辑器只负责交互展示，所有 Pipeline 改动通过工作台事件完成。
import { computed, reactive, ref } from 'vue'
import { Empty, Modal, message } from 'ant-design-vue'
import { AimOutlined, AppstoreAddOutlined, ArrowDownOutlined, ArrowUpOutlined, CameraOutlined, CopyOutlined, DeleteOutlined, DesktopOutlined, EditOutlined, ExperimentOutlined, PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

// 定义简易模式输入与事件边界，避免组件直接修改原生 Pipeline。
const props = defineProps({
  state: { type: Object, required: true },
  selectedId: { type: String, default: '' },
  locked: { type: Boolean, default: false },
  images: { type: Array, default: () => [] },
  models: { type: Array, default: () => [] },
  run: { type: Object, required: true },
  errors: { type: Array, default: () => [] },
  pendingApplications: { type: Array, default: () => [] }})
const emit = defineEmits(['select', 'add', 'copy', 'delete', 'move', 'assign', 'application', 'application-delete', 'field', 'pick', 'test'])
const simpleImage = Empty.PRESENTED_IMAGE_SIMPLE
const applicationOpen = ref(false)
const editingAlias = ref('')
const scanning = ref(false)
const scanError = ref('')
const windows = ref([])
const selectedAlias = ref('')
const applicationForm = reactive({ windowKey: '', label: '', executable: '', argumentsText: '', workingDirectory: '', processName: '', className: '', windowName: '', startIfMissing: true })

const pendingApplications = computed(() => props.pendingApplications)
const displayApplications = computed(() => [...props.state.applications, ...pendingApplications.value.filter((item) => !props.state.applications.some((app) => app.alias === item.alias)).map((item) => ({ ...item, pending: true }))])
const selectedStep = computed(() => props.state.steps.find((step) => step.nodeId === props.selectedId) || null)
const applicationOptions = computed(() => displayApplications.value.map((app) => ({ value: app.alias, label: app.pending ? app.label + '（待绑定）' : app.label })))
const imageOptions = computed(() => props.images.map((name) => ({ value: name, label: name })))
const modelOptions = computed(() => props.models.map((item) => {
  const value = typeof item === 'string' ? item : item?.value || item?.name || item?.path
  return value ? { value, label: value } : null
}).filter(Boolean))
const hotkeyOptions = [{ value: 'copy', label: 'Ctrl+C（复制）' }, { value: 'paste', label: 'Ctrl+V（粘贴）' }, { value: 'select-all', label: 'Ctrl+A（全选）' }, { value: 'save', label: 'Ctrl+S（保存）' }, { value: 'enter', label: 'Enter（回车）' }, { value: 'escape', label: 'Esc（退出）' }, { value: 'custom', label: '自定义快捷键' }]
const kindLabels = { 'text-click': '识别文字并点击', 'image-click': '识别图片并点击', 'coordinate-click': '点击坐标', 'input-text': '输入文本', key: '快捷键', wait: '等待' }
const keyPresets = { copy: [17, 67], paste: [17, 86], 'select-all': [17, 65], save: [17, 83], enter: [13], escape: [27] }

// 将扫描结果归一为可读的窗口选择项。
const windowOptions = computed(() => windows.value.map((item, index) => ({ value: String(item.handle || item.windowName || index), label: [item.windowName || '无标题窗口', item.processName || '未知进程', item.minimized ? '已最小化' : '可用'].join(' · '), item })))
const flat = (step) => ({ ...(step.node?.params || {}), ...(step.node?.params?.recognition?.param || {}), ...(step.node?.params?.action?.param || {}) })
const kindLabel = (kind) => kindLabels[kind] || kind
const applicationLabel = (alias) => displayApplications.value.find((app) => app.alias === alias)?.label || alias || '未选择应用'
const applicationHint = (alias) => { const app = displayApplications.value.find((item) => item.alias === alias); const source = app?.param?.selector?.source; if (source === 'foreground') return '当前焦点窗口'; return app?.param?.selector?.processName || app?.param?.selector?.windowName || '自动识别窗口' }
const coordinateText = computed(() => { const target = flat(selectedStep.value || {} ).target; return Array.isArray(target) ? '当前坐标：' + target.join(', ') : '尚未点选坐标' })
const hotkeyValue = computed(() => { const param = flat(selectedStep.value || {}).custom_action_param || {}; const keys = JSON.stringify(param.keys || []); const found = Object.keys(keyPresets).find((key) => JSON.stringify(keyPresets[key]) === keys); return found || 'custom' })
const keyText = computed(() => { const keys = flat(selectedStep.value || {}).custom_action_param?.keys || flat(selectedStep.value || {}).key || []; return Array.isArray(keys) ? keys.join(',') : String(keys || '') })

const selectStep = (nodeId) => { const step = props.state.steps.find((item) => item.nodeId === nodeId); if (step?.alias) selectedAlias.value = step.alias; emit('select', nodeId) }
const selectApplication = (alias) => { selectedAlias.value = alias; const app = displayApplications.value.find((item) => item.alias === alias); if (app && selectedStep.value && selectedStep.value.kind !== 'wait') emit('assign', { nodeId: selectedStep.value.nodeId, target: app }) }
const addStep = (kind) => { const previousAlias = props.state.steps[props.state.steps.length - 1]?.alias || ''; emit('add', { kind, alias: selectedAlias.value || previousAlias || displayApplications.value.find((item) => !item.pending)?.alias || '' }) }
const move = (nodeId, index) => emit('move', { nodeId, index })
const field = (path, value) => { if (selectedStep.value) emit('field', { nodeId: selectedStep.value.nodeId, path, value }) }
const assign = (alias) => { if (selectedStep.value) emit('assign', { nodeId: selectedStep.value.nodeId, target: alias }) }
const setHotkey = (value) => { if (value === 'custom') return field('custom_action_param.keys', []); field('custom_action_param.keys', keyPresets[value]); field('custom_action', 'ABGIHotkey'); field('action', 'Custom') }
const setCustomHotkey = (value) => { const tokens = String(value || '').split('+').map((item) => item.trim().toLowerCase()); const keyMap = { ctrl: 17, shift: 16, alt: 18, enter: 13, esc: 27, tab: 9, c: 67, v: 86, a: 65, s: 83 }; const keys = tokens.map((token) => keyMap[token] || (/^\d+$/.test(token) ? Number(token) : 0)).filter(Boolean); field('custom_action_param.keys', keys); field('custom_action', 'ABGIHotkey'); field('action', 'Custom') }

// 统一兼容新版 { status, data }、旧版 { windows } 和直接数组响应。
const readWindowList = (response) => {
  const body = response?.data ?? response ?? {}
  if (Array.isArray(body)) return body
  if (Array.isArray(body.data)) return body.data
  if (Array.isArray(body.windows)) return body.windows
  if (Array.isArray(body.targets)) return body.targets
  return []
}

// 扫描窗口只读取系统状态，应用保存后才写入工作台。
const scanWindows = async () => {
  scanning.value = true
  scanError.value = ''
  try {
    let response
    try {
      response = await apiMethods.maaScanTargets({ Controller: 'win32', controller: 'win32' })
    } catch (error) {
      // 旧后端没有新版扫描接口时，回退到原有窗口列表接口。
      const status = Number(error?.response?.status || error?.statusCode || error?.status)
      if (![404, 405, 501].includes(status)) throw error
      response = await apiMethods.maaWindows()
    }
    windows.value = readWindowList(response).filter((item) => item?.available !== false)
    if (!windows.value.length) scanError.value = '没有找到可用窗口，请确认应用已打开或填写程序路径。'
  } catch (error) {
    windows.value = []
    scanError.value = error?.message || error?.error || '扫描窗口失败，请检查 Maa 环境设置。'
  } finally {
    scanning.value = false
  }
}
const selectWindow = (value, option) => {
  const item = option?.item || windows.value.find((candidate) => String(candidate.handle || candidate.windowName) === String(value))
  if (!item) return
  applicationForm.processName = item.processName || ''
  applicationForm.className = item.className || ''
  applicationForm.windowName = item.windowName || ''
  if (!applicationForm.label) applicationForm.label = item.processName || item.windowName || '应用窗口'
}
const editApplication = (app) => {
  editingAlias.value = app.alias
  const param = app.param || {}
  const selector = param.selector || {}
  const launch = param.launch || {}
  Object.assign(applicationForm, {
    windowKey: '',
    label: app.label || '',
    executable: launch.executable || '',
    argumentsText: Array.isArray(launch.arguments) ? launch.arguments.join('\n') : '',
    workingDirectory: launch.workingDirectory || '',
    processName: selector.processName || '',
    className: selector.className || '',
    windowName: selector.windowName || '',
    startIfMissing: param.startIfMissing !== false
  })
  scanError.value = ''
  applicationOpen.value = true
}
const deleteApplication = (app) => {
  if (app.pending) {
    emit('application-delete', { alias: app.alias, pending: true })
    return
  }
  Modal.confirm({
    title: `删除应用“${app.label}”？`,
    content: '如果仍有步骤使用该应用，删除会被阻止；请先改绑这些步骤。',
    okText: '删除',
    cancelText: '取消',
    okType: 'danger',
    onOk: () => emit('application-delete', { alias: app.alias })
  })
}

const addApplication = () => {
  editingAlias.value = ''
  Object.assign(applicationForm, { windowKey: '', label: '', executable: '', argumentsText: '', workingDirectory: '', processName: '', className: '', windowName: '', startIfMissing: true })
  scanError.value = ''
  applicationOpen.value = true
  scanWindows()
}
const saveApplication = () => {
  // 只填写程序路径时交给后端按启动 PID 自动识别进程、窗口类名和主窗口。
  const hasWindowSelector = Boolean(applicationForm.processName.trim() || applicationForm.className.trim() || applicationForm.windowName.trim())
  const hasExecutable = Boolean(applicationForm.executable.trim())
  if (!hasWindowSelector && !hasExecutable && !applicationForm.label.trim()) {
    message.warning('请输入应用显示名称，或填写程序路径')
    return
  }
  const alias = editingAlias.value || 'app_' + String(Date.now())
  const sourceMode = hasWindowSelector ? 'selector' : (hasExecutable ? 'launchExecutable' : 'foreground')
  const param = {
    alias,
    selector: { source: sourceMode, processName: applicationForm.processName, className: applicationForm.className, windowName: applicationForm.windowName },
    includeChildProcesses: true,
    timeoutMs: 30000,
    pollIntervalMs: 500,
    stabilityMs: 1000,
    restore: true,
    activate: true,
    matchPolicy: 'unique',
    startIfMissing: applicationForm.startIfMissing && hasExecutable,
    ...(hasExecutable ? { launch: {
      executable: applicationForm.executable.trim(),
      arguments: applicationForm.argumentsText.split(/\r?\n/).map((item) => item.trim()).filter(Boolean),
      workingDirectory: applicationForm.workingDirectory.trim()
    } } : {})
  }
  const application = { alias, label: applicationForm.label.trim() || '应用窗口', param, nodeId: editingAlias.value ? '' : (selectedStep.value?.nodeId || '') }
  applicationOpen.value = false
  selectedAlias.value = alias
  try {
    emit('application', application)
  } catch (error) {
    message.error(error?.message || '应用保存失败，请检查流程状态')
  }
}
</script>

<style scoped>
/* 简易模式采用三栏布局，窄屏自动收束为顺序面板。 */
.maa-simple-editor { display: grid; min-height: 0; grid-template-rows: auto minmax(0, 1fr); overflow: auto; color: #172033; background: #f8fafc; }
.simple-header { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 16px 20px; border-bottom: 1px solid #dbe4ee; background: #fff; }
.simple-header h2 { margin: 0; font-size: 20px; }
.simple-header p { margin: 4px 0 0; color: #64748b; font-size: 12px; }
.simple-header-actions { display: flex; align-items: center; gap: 8px; }
.simple-alert { margin: 16px 20px 0; }
.simple-layout { display: grid; min-height: 0; grid-template-columns: 240px minmax(360px, 1fr) 310px; gap: 12px; padding: 14px 20px 24px; }
.application-panel, .step-panel, .simple-inspector { min-width: 0; padding: 14px; border: 1px solid #e2e8f0; border-radius: 10px; background: #fff; }
.panel-title { display: flex; align-items: center; justify-content: space-between; margin-bottom: 10px; color: #334155; font-size: 13px; }
.panel-title span { color: #94a3b8; font-size: 11px; }
.application-card { display: flex; width: 100%; align-items: center; gap: 8px; padding: 10px 6px; border: 0; border-bottom: 1px solid #eef2f7; color: #334155; background: #fff; text-align: left; cursor: pointer; }
.application-actions { display: flex; flex: 0 0 auto; align-items: center; }
.application-card.active { border-radius: 7px; background: #eff6ff; }
.app-icon { display: grid; width: 30px; height: 30px; place-items: center; border-radius: 7px; color: #0369a1; background: #e0f2fe; }
.app-copy { display: grid; min-width: 0; flex: 1; }
.app-copy strong, .app-copy small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.app-copy small { color: #64748b; font-size: 10px; }
.app-copy em { color: #d97706; font-size: 10px; font-style: normal; }
.step-list { display: grid; gap: 8px; }
.step-card { display: grid; min-height: 68px; grid-template-columns: 30px minmax(0, 1fr) auto; gap: 8px; align-items: center; padding: 9px; border: 1px solid #e2e8f0; border-radius: 8px; cursor: pointer; }
.step-card.selected { border-color: #60a5fa; background: #eff6ff; }
.step-card.running { border-color: #f59e0b; box-shadow: 0 0 0 2px rgba(245,158,11,.15); }
.step-card.failed { border-color: #f87171; background: #fff7f7; }
.step-number { display: grid; width: 28px; height: 28px; place-items: center; border-radius: 50%; color: #1d4ed8; background: #dbeafe; font-size: 11px; font-weight: 800; }
.step-main { min-width: 0; }
.step-title { display: flex; min-width: 0; align-items: center; gap: 5px; }
.step-title strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.step-main small { color: #64748b; font-size: 10px; }
.step-actions { display: flex; align-items: center; }
.step-add, .application-add { margin-top: 10px; }
.simple-inspector { overflow: auto; }
.simple-inspector .field, .setting-section { display: grid; gap: 5px; margin-bottom: 12px; }
.simple-inspector .field > span, .setting-section h3 { color: #475569; font-size: 11px; }
.setting-section { padding: 10px; border-radius: 8px; background: #f8fafc; }
.setting-section h3 { margin: 0; font-weight: 700; }
.setting-section :deep(.ant-input-number), .setting-section :deep(.ant-select), .setting-section :deep(.ant-input), .simple-inspector :deep(.ant-input) { width: 100%; }
.value-hint, .modal-hint { color: #64748b; font-size: 11px; }
.scan-row { display: flex; align-items: center; justify-content: space-between; margin: 12px 0; color: #64748b; font-size: 12px; }
.maa-simple-editor :deep(.ant-modal-body) { display: grid; gap: 10px; }
.application-filters { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
@media (max-width: 1180px) { .simple-layout { grid-template-columns: 220px minmax(300px, 1fr); } .simple-inspector { grid-column: 1 / -1; } }
@media (max-width: 760px) { .simple-header { align-items: flex-start; flex-direction: column; } .simple-header-actions { width: 100%; flex-wrap: wrap; } .simple-layout { grid-template-columns: 1fr; padding: 10px; } .simple-inspector { grid-column: auto; } }


/* 视觉重构：使用明确的工作区层级、柔和背景和紧凑卡片，避免空白挤压内容。 */
.maa-simple-editor { height: 100%; min-height: 0; overflow: hidden; background: linear-gradient(135deg, #f8fbff 0%, #eef4fb 100%); }
.simple-header { position: relative; min-height: 78px; padding: 18px 24px; border-bottom: 1px solid #dbe7f4; background: rgba(255, 255, 255, 0.92); }
.simple-header::after { position: absolute; right: 28px; bottom: -1px; width: 180px; height: 3px; border-radius: 999px; background: linear-gradient(90deg, #2563eb, #60a5fa); content: ''; }
.simple-header h2 { color: #10213f; font-size: 21px; letter-spacing: -0.02em; }
.simple-header p { color: #70809a; font-size: 12px; }
.simple-header-actions :deep(.ant-btn) { height: 34px; border-radius: 8px; font-weight: 600; }
.simple-layout { grid-template-columns: 276px minmax(420px, 1fr) 348px; gap: 16px; padding: 16px 20px 18px; overflow: hidden; }
.application-panel, .step-panel, .simple-inspector { min-height: 0; overflow: auto; padding: 16px; border: 1px solid #dfe8f3; border-radius: 14px; box-shadow: 0 10px 28px rgba(55, 84, 125, 0.07); }
.application-panel { background: linear-gradient(180deg, #ffffff 0%, #f8fbff 100%); }
.application-panel > :deep(.ant-empty), .step-panel > :deep(.ant-empty), .simple-inspector > :deep(.ant-empty) { padding: 46px 10px; }
.step-panel > :deep(.ant-empty) { padding-top: 110px; padding-bottom: 34px; }
.step-panel { background: rgba(255, 255, 255, 0.94); }
.simple-inspector { background: #fff; }
.panel-title { min-height: 28px; margin-bottom: 12px; color: #1d3152; font-size: 13px; }
.panel-title strong { font-size: 14px; }
.panel-title span { padding: 3px 8px; border-radius: 999px; color: #50709a; background: #edf4fc; }
.application-card { min-height: 60px; margin-bottom: 6px; padding: 10px 9px; border: 1px solid transparent; border-radius: 10px; background: transparent; transition: border-color .18s ease, background .18s ease, transform .18s ease; }
.application-card:hover { border-color: #c9dcf5; background: #f5f9ff; transform: translateY(-1px); }
.application-card.active { border-color: #8db8ee; background: #edf5ff; box-shadow: inset 3px 0 #2563eb; }
.app-icon { width: 34px; height: 34px; border-radius: 9px; color: #1d5fb8; background: #dcecff; }
.app-copy strong { color: #223a61; font-size: 12px; }
.app-copy small { margin-top: 2px; color: #7a8ca7; }
.application-add { height: 36px; border-color: #b9d0ec; border-radius: 9px; color: #2464ad; background: #f6faff; font-weight: 600; }
.step-list { gap: 10px; }
.step-card { min-height: 76px; padding: 11px; border-color: #e1e9f3; border-radius: 11px; background: #fff; transition: border-color .18s ease, box-shadow .18s ease, transform .18s ease; }
.step-card:hover { border-color: #b9d2ef; box-shadow: 0 5px 16px rgba(46, 88, 140, .08); transform: translateY(-1px); }
.step-card.selected { border-color: #6fa3e6; background: linear-gradient(90deg, #f1f7ff, #fff); box-shadow: 0 6px 18px rgba(37, 99, 235, .1); }
.step-number { width: 30px; height: 30px; color: #fff; background: #2d72c8; box-shadow: 0 4px 10px rgba(45, 114, 200, .22); }
.step-title strong { color: #233a5e; font-size: 12px; }
.step-main small { color: #8090a7; }
.step-add { height: 38px; margin-top: 12px; border-color: #b7cdea; border-radius: 9px; color: #2766b2; background: #f7fbff; font-weight: 600; }
.simple-inspector .field > span, .setting-section h3 { color: #637796; font-weight: 600; }
.setting-section { padding: 12px; border: 1px solid #e5edf7; border-radius: 10px; background: #f8fbff; }
.setting-section h3 { color: #304c73; }
.simple-inspector :deep(.ant-input), .simple-inspector :deep(.ant-select-selector), .simple-inspector :deep(.ant-input-number) { border-radius: 8px; }
.simple-inspector > .ant-btn { height: 38px; border-radius: 9px; box-shadow: 0 5px 12px rgba(37, 99, 235, .14); }
.simple-alert { margin: 16px 20px 0; border-radius: 10px; }
@media (max-width: 1280px) { .simple-layout { grid-template-columns: 250px minmax(340px, 1fr) 310px; gap: 12px; padding-inline: 14px; } }
@media (max-width: 980px) { .simple-layout { grid-template-columns: 220px minmax(300px, 1fr); } .simple-inspector { grid-column: 1 / -1; } }

</style>

<style>
html[data-theme="dark"] .maa-simple-editor {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-bg-gradient: #090f1b;
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(30, 41, 59, 0.58);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-accent: #3b82f6;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-accent-text: #60a5fa;
  --abgi-warning: #fbbf24;
  --abgi-danger: #fca5a5;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-simple-editor { color: var(--abgi-text); background: var(--abgi-bg-gradient); }
html[data-theme="dark"] .maa-simple-editor :is(.simple-header, .application-panel, .step-panel, .simple-inspector) { border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-simple-editor .simple-header::after { background: var(--abgi-accent); }
html[data-theme="dark"] .maa-simple-editor :is(.simple-header h2, .panel-title, .app-copy strong, .step-title strong, .simple-inspector .field > span, .setting-section h3) { color: var(--abgi-text); }
html[data-theme="dark"] .maa-simple-editor :is(.simple-header p, .panel-title span, .app-copy small, .step-main small, .value-hint),
html[data-theme="dark"] .ant-modal-content:has(.scan-row) :is(.modal-hint, .scan-row) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-simple-editor :is(.panel-title span, .app-icon, .step-number, .setting-section) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface-2); box-shadow: none; }
html[data-theme="dark"] .maa-simple-editor :is(.application-card, .step-card) { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-simple-editor :is(.application-card:hover, .application-card.active, .step-card:hover, .step-card.selected, .step-card.failed) { border-color: var(--abgi-border); background: var(--abgi-surface-hover); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .maa-simple-editor :is(.application-card.active, .step-card.selected) { border-color: var(--abgi-accent); background: var(--abgi-accent-soft); }
html[data-theme="dark"] .maa-simple-editor .step-card.running { border-color: var(--abgi-warning); }
html[data-theme="dark"] .maa-simple-editor .step-card.failed { border-color: var(--abgi-danger); }
html[data-theme="dark"] .maa-simple-editor .app-copy em { color: var(--abgi-warning); }
html[data-theme="dark"] .maa-simple-editor :is(.application-add, .step-add) { color: var(--abgi-accent-text); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
</style>
