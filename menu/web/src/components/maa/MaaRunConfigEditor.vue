<template>
  <div class="maa-run-config-editor">
    <div v-if="!targetManaged" class="maa-config-field">
      <span class="maa-config-label">控制方式</span>
      <a-segmented
        v-model:value="form.controller"
        :options="controllerOptions"
        block
        @change="handleControllerChange"
      />
    </div>

    <div v-if="!targetManaged" class="maa-config-field">
      <span class="maa-config-label">{{ targetLabel }} <em>*</em></span>
      <div class="maa-config-with-action">
        <a-auto-complete
          v-model:value="form.target"
          :options="targetOptions"
          :placeholder="targetPlaceholder"
          allow-clear
          @focus="ensureTargets"
        />
        <a-tooltip :title="`重新扫描${targetLabel}`">
          <a-button
            class="maa-config-icon-button"
            :loading="loading.targets"
            :aria-label="`重新扫描${targetLabel}`"
            @click="refreshTargets()"
          >
            <template #icon><ReloadOutlined /></template>
          </a-button>
        </a-tooltip>
      </div>
      <span class="maa-config-help">
        可选择扫描结果，也可直接输入尚未启动的目标。
      </span>
    </div>

    <div class="maa-config-field">
      <span class="maa-config-label">Pipeline 文件 <em>*</em></span>
      <div class="maa-config-with-action">
        <a-select
          v-model:value="form.pipeline"
          :options="pipelineOptions"
          :loading="loading.pipelines"
          placeholder="选择要运行的 Pipeline"
          show-search
          allow-clear
          @focus="ensurePipelines"
          @change="handlePipelineChange"
        />
        <a-tooltip title="刷新 Pipeline 列表">
          <a-button
            class="maa-config-icon-button"
            :loading="loading.pipelines"
            aria-label="刷新 Pipeline 列表"
            @click="refreshPipelines()"
          >
            <template #icon><ReloadOutlined /></template>
          </a-button>
        </a-tooltip>
      </div>
      <span
        v-if="pipelineState.file === form.pipeline && pipelineState.status === 'invalid'"
        class="maa-config-error"
      >
        {{ pipelineState.message || 'Pipeline 文件不存在或无法读取' }}
      </span>
    </div>

    <a-alert
      v-if="targetManaged"
      type="success"
      show-icon
      :message="targetRequirementMessage"
    />

    <div class="maa-config-field">
      <span class="maa-config-label">入口节点</span>
      <a-select
        v-model:value="entrySelection"
        :options="entryOptions"
        :loading="loading.entries"
        placeholder="自动选择入口"
        show-search
      />
      <span class="maa-config-help">
        {{ autoEntry ? `自动入口：${autoEntry}` : '未指定时自动选择首个可执行入口。' }}
      </span>
      <span v-if="!selectedEntryExists" class="maa-config-error">当前 Pipeline 不存在该入口节点。</span>
    </div>

    <a-collapse
      v-if="form.controller === 'adb' && !targetManaged"
      v-model:activeKey="advancedKeys"
      ghost
      class="maa-config-advanced"
    >
      <a-collapse-panel key="adb" header="更多设置">
        <div class="maa-config-advanced-grid">
          <div class="maa-config-field">
            <span class="maa-config-label">ADB 路径</span>
            <a-input v-model:value="form.adbPath" placeholder="留空使用 Maa 全局配置" allow-clear />
          </div>
          <div class="maa-config-field">
            <span class="maa-config-label">Agent 路径</span>
            <a-input v-model:value="form.agentPath" placeholder="可选" allow-clear />
          </div>
        </div>
      </a-collapse-panel>
    </a-collapse>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import { resolveEntry } from '@/utils/maa/maaPipeline'
import {
  getMaaCronEntryNames,
  getMaaPipelineRunRequirements,
  normalizeMaaCronController,
  parseMaaCronConfig,
  serializeMaaCronConfig
} from '@/utils/maa/maaCronConfig.mjs'

const props = defineProps({
  modelValue: {
    type: String,
    default: ''
  }
})

const emit = defineEmits(['update:modelValue'])

const MAA_AUTO_ENTRY = '__auto__'
const initialConfig = parseMaaCronConfig(props.modelValue)
const windows = ref([])
const adbDevices = ref([])
const pipelineFiles = ref([])
const pipelineContent = ref({})
const extra = ref(initialConfig.extra || {})
const advancedKeys = ref([])
const pipelineState = reactive({ file: '', status: 'idle', message: '' })
const loading = reactive({ targets: false, pipelines: false, entries: false })
const form = reactive({
  controller: initialConfig.controller,
  target: initialConfig.target,
  pipeline: initialConfig.pipeline,
  entry: initialConfig.entry,
  adbPath: initialConfig.adbPath,
  agentPath: initialConfig.agentPath
})
let entryRequestId = 0
let lastEmittedValue = ''

const controllerOptions = [
  { label: 'Windows 窗口', value: 'win32' },
  { label: 'ADB 设备', value: 'adb' }
]

const targetLabel = computed(() => form.controller === 'adb' ? 'ADB 设备' : 'Windows 窗口')
const targetPlaceholder = computed(() => form.controller === 'adb'
  ? '选择设备，或输入 127.0.0.1:5555'
  : '选择窗口，或输入窗口标题')

const targetOptions = computed(() => {
  if (form.controller === 'adb') {
    return adbDevices.value.map(item => {
      const address = String(item?.address || '').trim()
      const name = String(item?.name || '').trim()
      return { value: address, label: name && name !== address ? `${name}（${address}）` : address }
    }).filter(item => item.value)
  }
  return windows.value.map(item => {
    const windowName = String(item?.windowName || '').trim()
    const state = item?.minimized ? '已最小化' : item?.usable === false ? '暂不可用' : ''
    return { value: windowName, label: state ? `${windowName}（${state}）` : windowName }
  }).filter(item => item.value)
})

const pipelineOptions = computed(() => {
  const names = [...pipelineFiles.value]
  if (form.pipeline && !names.includes(form.pipeline)) names.unshift(form.pipeline)
  return names.map(name => ({
    value: name,
    label: name === pipelineState.file && pipelineState.status === 'invalid' ? `${name}（已失效）` : name
  }))
})

const autoEntry = computed(() => resolveEntry(pipelineContent.value || {}))
const runRequirements = computed(() => getMaaPipelineRunRequirements(
  pipelineContent.value,
  form.entry || autoEntry.value
))
const targetManaged = computed(() => pipelineState.status === 'valid' &&
  runRequirements.value.targetMode !== 'external')
const targetRequirementMessage = computed(() => runRequirements.value.targetMode === 'pipeline'
  ? '此 Pipeline 会在流程内获取和切换 Windows 窗口，不需要选择外部目标。'
  : '此 Pipeline 不执行窗口或设备操作，不需要选择目标。')

const selectedEntryExists = computed(() => {
  const entry = String(form.entry || '').trim()
  if (!entry || pipelineState.status !== 'valid') return true
  return Object.prototype.hasOwnProperty.call(pipelineContent.value || {}, entry)
})

const entryOptions = computed(() => {
  const names = getMaaCronEntryNames(pipelineContent.value)
  if (form.entry && !names.includes(form.entry)) names.unshift(form.entry)
  return [
    {
      value: MAA_AUTO_ENTRY,
      label: autoEntry.value ? `自动选择入口（${autoEntry.value}）` : '自动选择入口'
    },
    ...names.map(name => ({
      value: name,
      label: !Object.prototype.hasOwnProperty.call(pipelineContent.value || {}, name)
        ? `${name}（已失效）`
        : name === autoEntry.value ? `${name}（默认）` : name
    }))
  ]
})

const entrySelection = computed({
  get: () => form.entry || MAA_AUTO_ENTRY,
  set: value => { form.entry = value === MAA_AUTO_ENTRY ? '' : String(value || '') }
})

const unwrapList = (response, key) => {
  const data = response?.data || []
  if (Array.isArray(data)) return data
  return Array.isArray(data?.[key]) ? data[key] : []
}

const isMissingScanEndpoint = error => {
  const status = Number(error?.response?.status || error?.statusCode || error?.status)
  if ([404, 405, 501].includes(status)) return true
  const detail = String(error?.message || error?.error || error || '').toLowerCase()
  return detail.includes('404 page not found') || detail.includes('cannot post /api/maa/targets/scan')
}

const refreshTargets = async ({ silent = false } = {}) => {
  if (loading.targets) return
  loading.targets = true
  const controller = normalizeMaaCronController(form.controller)
  try {
    let response
    try {
      response = await apiMethods.maaScanTargets(controller === 'adb'
        ? {
            controller: 'adb',
            Controller: 'adb',
            adbPath: form.adbPath,
            AdbPath: form.adbPath,
            adbAddress: '',
            AdbAddress: ''
          }
        : { controller: 'win32', Controller: 'win32', windowName: '', WindowName: '' })
    } catch (error) {
      // 仅在旧后端没有扫描接口时回退，避免 ADB 参数错误时误用全局配置。
      if (!isMissingScanEndpoint(error) || (controller === 'adb' && String(form.adbPath || '').trim())) {
        throw error
      }
      response = controller === 'adb' ? await apiMethods.maaAdbDevices() : await apiMethods.maaWindows()
    }
    const list = unwrapList(response, controller === 'adb' ? 'devices' : 'windows')
    if (controller === 'adb') adbDevices.value = list
    else windows.value = list
    if (!silent) message.success(`扫描完成，共找到 ${list.length} 个${controller === 'adb' ? '设备' : '窗口'}`)
  } catch (error) {
    if (!silent) message.warning(error?.message || error?.error || `扫描${targetLabel.value}失败，可直接手动输入`)
  } finally {
    loading.targets = false
  }
}

const loadEntryOptions = async (file, { preserveEntry = true, silent = false } = {}) => {
  const pipeline = String(file || '').trim()
  const requestId = ++entryRequestId
  if (!preserveEntry) form.entry = ''
  if (!pipeline) {
    pipelineContent.value = {}
    Object.assign(pipelineState, { file: '', status: 'idle', message: '' })
    loading.entries = false
    return
  }
  loading.entries = true
  Object.assign(pipelineState, { file: pipeline, status: 'loading', message: '' })
  try {
    const response = await apiMethods.maaReadPipeline(pipeline)
    if (requestId !== entryRequestId || form.pipeline !== pipeline) return
    const content = response?.data?.content
    pipelineContent.value = content && typeof content === 'object' && !Array.isArray(content) ? content : {}
    if (Object.keys(pipelineContent.value).length) {
      Object.assign(pipelineState, { file: pipeline, status: 'valid', message: '' })
    } else {
      Object.assign(pipelineState, { file: pipeline, status: 'invalid', message: 'Pipeline 中没有可执行节点' })
    }
  } catch (error) {
    if (requestId !== entryRequestId || form.pipeline !== pipeline) return
    pipelineContent.value = {}
    Object.assign(pipelineState, {
      file: pipeline,
      status: 'invalid',
      message: error?.message || error?.error || 'Pipeline 文件不存在或无法读取'
    })
    if (!silent) message.warning(error?.message || error?.error || '读取 Pipeline 节点失败')
  } finally {
    if (requestId === entryRequestId) loading.entries = false
  }
}

const refreshPipelines = async ({ silent = false, loadEntries = true } = {}) => {
  if (loading.pipelines) return
  loading.pipelines = true
  try {
    const response = await apiMethods.maaPipelines()
    pipelineFiles.value = unwrapList(response, 'pipelines').map(item => String(item || '').trim()).filter(Boolean)
    if (!silent) message.success(`已读取 ${pipelineFiles.value.length} 个 Pipeline`)
  } catch (error) {
    if (!silent) message.warning(error?.message || error?.error || '读取 Pipeline 列表失败')
  } finally {
    loading.pipelines = false
  }
  if (loadEntries && form.pipeline) {
    await loadEntryOptions(form.pipeline, { preserveEntry: true, silent })
  }
}

const ensureTargets = () => {
  const list = form.controller === 'adb' ? adbDevices.value : windows.value
  if (!list.length) refreshTargets({ silent: true })
}

const ensurePipelines = () => {
  if (!pipelineFiles.value.length) refreshPipelines({ silent: true })
}

const handleControllerChange = value => {
  form.controller = normalizeMaaCronController(value)
  form.target = ''
  ensureTargets()
}

const handlePipelineChange = value => {
  loadEntryOptions(value, { preserveEntry: false })
}

const applyModelValue = value => {
  const parsed = parseMaaCronConfig(value)
  const previousPipeline = form.pipeline
  Object.assign(form, {
    controller: parsed.controller,
    target: parsed.target,
    pipeline: parsed.pipeline,
    entry: parsed.entry,
    adbPath: parsed.adbPath,
    agentPath: parsed.agentPath
  })
  extra.value = parsed.extra || {}
  if (parsed.pipeline !== previousPipeline) {
    loadEntryOptions(parsed.pipeline, { preserveEntry: true, silent: true })
  }
}

watch(form, () => {
  const value = serializeMaaCronConfig({ ...form, extra: extra.value })
  if (value === props.modelValue) return
  lastEmittedValue = value
  emit('update:modelValue', value)
}, { deep: true })

watch(() => props.modelValue, value => {
  if (value === lastEmittedValue) {
    lastEmittedValue = ''
    return
  }
  applyModelValue(value)
})

watch(targetManaged, value => {
  if (value) form.controller = 'win32'
})

const validate = () => {
  const pipeline = String(form.pipeline || '').trim()
  if (!pipeline) return '请选择要运行的 Maa Pipeline 文件'
  if (pipelineState.file !== pipeline || pipelineState.status === 'idle') {
    loadEntryOptions(pipeline, { preserveEntry: true, silent: true })
    return '正在校验 Maa Pipeline，请稍后再保存'
  }
  if (pipelineState.status === 'loading') return 'Maa Pipeline 节点仍在读取，请稍后再保存'
  if (pipelineState.status !== 'valid') return pipelineState.message || 'Maa Pipeline 文件不存在或无法读取'
  if (!targetManaged.value && !String(form.target || '').trim()) return `请选择或填写${targetLabel.value}`
  if (!selectedEntryExists.value) return `当前 Pipeline 中不存在入口节点「${form.entry}」`
  return ''
}

defineExpose({ validate })

onMounted(async () => {
  await refreshPipelines({ silent: true, loadEntries: true })
  if (!targetManaged.value) refreshTargets({ silent: true })
})
</script>

<style scoped>
.maa-run-config-editor {
  display: grid;
  gap: 12px;
  min-width: 0;
  padding: 12px;
  border: 1px solid rgba(255, 192, 213, 0.8);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.68);
}

.maa-config-field {
  display: grid;
  gap: 6px;
  min-width: 0;
}

.maa-config-label {
  color: #6f4055;
  font-size: 12px;
  font-weight: 700;
  line-height: 1.4;
}

.maa-config-label em {
  color: #ff4d4f;
  font-style: normal;
}

.maa-config-with-action {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 34px;
  gap: 8px;
  align-items: center;
}

.maa-config-with-action > :first-child,
.maa-config-field :deep(.ant-select),
.maa-config-field :deep(.ant-input) {
  width: 100%;
  min-width: 0;
}

.maa-config-icon-button {
  width: 34px;
  height: 32px;
  padding: 0;
  color: #ad1457;
  border-color: #ffd6e7;
}

.maa-config-help,
.maa-config-error {
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.maa-config-help {
  color: #8c6a79;
}

.maa-config-error {
  color: #cf1322;
}

.maa-config-advanced {
  border-top: 1px solid #ffe4ef;
}

.maa-config-advanced :deep(.ant-collapse-header) {
  padding: 8px 0 !important;
  color: #6b4054 !important;
  font-size: 12px;
  font-weight: 700;
}

.maa-config-advanced :deep(.ant-collapse-content-box) {
  padding: 0 0 4px !important;
}

.maa-config-advanced-grid {
  display: grid;
  gap: 10px;
}

@media (max-width: 640px) {
  .maa-run-config-editor {
    padding: 10px;
  }
}
</style>

<style>
html[data-theme="dark"] .maa-run-config-editor {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-separator: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-danger: #fca5a5;
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .maa-run-config-editor { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .maa-run-config-editor .maa-config-label { color: var(--abgi-text); }
html[data-theme="dark"] .maa-run-config-editor .maa-config-help { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .maa-run-config-editor :is(.maa-config-label em, .maa-config-error) { color: var(--abgi-danger); }
html[data-theme="dark"] .maa-run-config-editor .maa-config-icon-button { color: var(--abgi-text); border-color: var(--abgi-border); background: var(--abgi-surface-2); }
html[data-theme="dark"] .maa-run-config-editor .maa-config-advanced { border-color: var(--abgi-separator); }
html[data-theme="dark"] .maa-run-config-editor .maa-config-advanced .ant-collapse-header { color: var(--abgi-text) !important; }
</style>
