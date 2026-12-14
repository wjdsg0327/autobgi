<template>
  <div class="group-settings-editor">
    <div class="settings-toolbar">
      <a-input
        v-model:value="searchKeyword"
        allow-clear
        class="settings-search"
        placeholder="搜索设置项名称、说明或键名..."
      >
        <template #prefix><SearchOutlined /></template>
      </a-input>
      <div class="settings-toolbar-actions">
        <!-- 分享当前草稿，导入前先预览可应用的设置 -->
        <a-button size="small" :disabled="disabled" @click="shareSettings"><CopyOutlined /> 复制给别人</a-button>
        <a-button size="small" :disabled="disabled" @click="openPasteModal"><SnippetsOutlined /> 粘贴别人设置</a-button>
        <span v-if="modifiedCount > 0" class="settings-modified-badge">已改 {{ modifiedCount }} 项</span>
        <a-button v-if="modifiedCount > 0" size="small" :disabled="disabled" @click="resetAllSections">
          <UndoOutlined /> 恢复全部修改
        </a-button>
      </div>
    </div>

    <p class="settings-intro">设置作用于当前配置组。支持关键词过滤、单区恢复以及按分区复制到其他配置组。</p>
    <a-alert v-if="Object.keys(displayErrors).length" type="error" show-icon message="部分设置需要检查，请查看标红的配置项。" class="settings-error-summary" />

    <div v-if="filteredSections.length === 0" class="settings-empty-search">
      <p>没有匹配「{{ searchKeyword }}」的配置项</p>
      <a-button size="small" @click="searchKeyword = ''">清空搜索</a-button>
    </div>

    <a-collapse v-else v-model:activeKey="effectiveActiveSections" :bordered="false" class="settings-sections">
      <a-collapse-panel v-for="section in filteredSections" :key="section.id">
        <template #header>
          <div class="section-header-row">
            <span class="section-title-text">
              {{ section.title }}
              <span v-if="sectionModifiedCount(section) > 0" class="section-modified-dot">
                已改 {{ sectionModifiedCount(section) }}
              </span>
            </span>
            <span class="section-header-actions" @click.stop>
              <a-button
                v-if="sectionModifiedCount(section) > 0"
                type="link"
                size="small"
                :disabled="disabled"
                @click="resetSection(section)"
              >
                重置本区
              </a-button>
              <!-- 搜索只影响展示，分享仍按整个分区提取。 -->
              <a-button type="link" size="small" :disabled="disabled" @click="shareFields(section.fields, section.title)">
                <CopyOutlined /> 复制本区
              </a-button>
              <a-button
                type="link"
                size="small"
                :disabled="disabled"
                @click="openCopyModal(section)"
              >
                <CopyOutlined /> 复制到其他组
              </a-button>
            </span>
          </div>
        </template>

        <p v-if="section.description" class="section-description">{{ section.description }}</p>
        <div
          v-for="field in section.filteredFields"
          :key="field.path"
          class="setting-row"
          :class="{ 'has-error': displayErrors[field.path], 'is-modified': isFieldModified(field.path) }"
          :data-setting-path="field.path"
        >
          <div class="setting-copy">
            <!-- 复制按钮放在标签外，避免点击时切换关联开关。 -->
            <div class="setting-label-row">
              <label :for="inputId(field)" class="setting-label">
                {{ field.label }}
                <span v-if="field.unit" class="setting-unit">（{{ field.unit }}）</span>
                <span v-if="isFieldModified(field.path)" class="setting-modified-tag">已修改</span>
              </label>
              <a-button
                class="setting-copy-button" type="link" size="small" title="复制此设置项 JSON"
                :aria-label="`复制「${field.label}」设置项 JSON`" :disabled="disabled"
                @click="shareFields([field], field.label)"
              >
                <template #icon><CopyOutlined /></template>
              </a-button>
            </div>
            <p v-if="field.help" :id="helpId(field)" class="setting-help">{{ field.help }}</p>
          </div>
          <div class="setting-control" :class="{ 'boolean-control': field.type === 'boolean' }">
            <a-switch
              v-if="field.type === 'boolean'"
              :id="inputId(field)"
              :checked="valueOf(field) === true"
              :disabled="fieldDisabled(field)"
              :aria-describedby="descriptionIds(field)"
              checked-children="开启"
              un-checked-children="关闭"
              @change="changeField(field, $event)"
            />
            <a-select
              v-else-if="field.options || field.dynamicOptions"
              :id="inputId(field)"
              :value="valueOf(field)"
              :options="optionsFor(field)"
              :disabled="fieldDisabled(field)"
              :loading="Boolean(field.dynamicOptions) && strategiesLoading"
              :show-search="Boolean(field.dynamicOptions)"
              option-filter-prop="label"
              :status="displayErrors[field.path] ? 'error' : undefined"
              :aria-describedby="descriptionIds(field)"
              :aria-invalid="Boolean(displayErrors[field.path])"
              @change="changeField(field, $event)"
              @dropdown-visible-change="opened => onDropdown(field, opened)"
            />
            <a-input-number
              v-else-if="field.type === 'number'"
              :id="inputId(field)"
              :value="valueOf(field)"
              :disabled="fieldDisabled(field)"
              :precision="field.integer ? 0 : undefined"
              :step="field.integer ? 1 : field.path.endsWith('paimonEndCheckDelay') ? 0.05 : 0.1"
              :placeholder="field.nullable ? '留空使用默认行为' : '请输入数字'"
              :status="displayErrors[field.path] ? 'error' : undefined"
              :aria-describedby="descriptionIds(field)"
              :aria-invalid="Boolean(displayErrors[field.path])"
              @change="changeField(field, $event)"
            />
            <a-input
              v-else
              :id="inputId(field)"
              :value="valueOf(field) ?? ''"
              :disabled="fieldDisabled(field)"
              :placeholder="field.nullable ? '可留空' : undefined"
              :status="displayErrors[field.path] ? 'error' : undefined"
              :aria-describedby="descriptionIds(field)"
              :aria-invalid="Boolean(displayErrors[field.path])"
              allow-clear
              @update:value="changeField(field, $event)"
            />
            <p v-if="displayErrors[field.path]" :id="errorId(field)" class="setting-error" role="alert">{{ displayErrors[field.path] }}</p>
            <div v-if="field.dynamicOptions && strategiesError" class="strategy-error" role="status">
              <span>{{ strategiesError }}</span>
              <button type="button" :disabled="strategiesLoading || disabled" @click="loadStrategies">重新加载</button>
            </div>
          </div>
        </div>
      </a-collapse-panel>
    </a-collapse>

    <!-- 浏览器拒绝写入时，提供可全选的只读文本 -->
    <a-modal v-model:open="shareModal.open" title="复制 BGI 配置组设置" wrap-class-name="group-transfer-modal" :footer="null">
      <p class="transfer-hint">无法写入剪贴板。点击下方文本全选，再按 Ctrl+C 复制。</p>
      <a-textarea class="transfer-json" :value="shareModal.text" :rows="8" readonly aria-label="待复制的配置" @click="$event.target.select()" />
    </a-modal>

    <!-- 只应用预览中识别到的有效字段 -->
    <a-modal
      v-model:open="pasteModal.open"
      title="粘贴 BGI 配置组设置"
      wrap-class-name="group-transfer-modal"
      ok-text="应用到当前配置组"
      cancel-text="取消"
      :ok-button-props="{ disabled: disabled || pasteModal.reading || !preview.values.size }"
      @ok="applySettings"
    >
      <div class="transfer-hint">
        <span>支持粘贴单个设置项、单个分区或完整配置的 JSON。仅覆盖 JSON 中包含的有效字段，其余设置保持不变。</span>
        <a-button size="small" :loading="pasteModal.reading" @click="readClipboard">读取剪贴板</a-button>
      </div>
      <a-textarea v-model:value="pasteModal.text" class="transfer-json" :rows="8" placeholder="在此粘贴 JSON" :spellcheck="false" />
      <div aria-live="polite">
        <p v-if="preview.error" class="transfer-warning">{{ preview.error }}</p>
        <template v-else-if="pasteModal.text.trim()">
          <p class="transfer-summary">已识别 {{ preview.values.size }} 项有效设置（涉及 {{ preview.sections }} 个分区）</p>
          <!-- 只列出实际会应用的字段，长列表显示总数。 -->
          <p v-if="preview.values.size" class="transfer-fields">
            将覆盖：{{ preview.labels.slice(0, 6).join('、') }}<span v-if="preview.values.size > 6">等共 {{ preview.values.size }} 项</span>
          </p>
          <div v-if="preview.warnings.length" class="transfer-warning">
            以下内容将跳过：
            <div v-for="warning in preview.warnings" :key="warning">{{ warning }}</div>
          </div>
          <p v-else-if="!preview.values.size" class="transfer-warning">未找到支持的设置，请检查配置字段名。</p>
        </template>
      </div>
    </a-modal>

    <a-modal
      v-model:open="copyModal.open"
      :title="`将「${copyModal.section?.title || ''}」复制到其他配置组`"
      width="520px"
      :confirm-loading="copyModal.saving"
      ok-text="确认复制"
      cancel-text="取消"
      @ok="executeCopySection"
    >
      <div class="copy-section-modal">
        <p class="copy-section-desc">
          将当前配置组在「{{ copyModal.section?.title }}」下的 {{ copyModal.section?.fields?.length || 0 }} 项设置直接覆盖写入所选配置组，不会修改目标组的脚本项目。
        </p>
        <a-select
          v-model:value="copyModal.targets"
          mode="multiple"
          show-search
          allow-clear
          style="width: 100%"
          :loading="copyModal.loadingGroups"
          :options="copyTargetOptions"
          placeholder="选择目标配置组（可多选）"
        />
      </div>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { CopyOutlined, SearchOutlined, SnippetsOutlined, UndoOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import {
  buildGroupConfigPatch,
  getGroupConfigField,
  groupSettingFields,
  groupSettingSections,
  isGroupFieldVisible,
  updateGroupConfigField,
  validateGroupConfigPatch
} from './groupSettingsSchema.mjs'

const props = defineProps({
  modelValue: { type: Object, required: true },
  originalValue: { type: Object, required: true },
  disabled: { type: Boolean, default: false },
  errors: { type: Object, default: () => ({}) },
  groupName: { type: String, default: '' },
  availableGroups: { type: Array, default: () => [] }
})

const emit = defineEmits(['update:modelValue', 'copied'])

const activeSections = ref(['pathing'])
const searchKeyword = ref('')
const touched = ref(new Set())
const submitted = ref(false)
const externalErrorValues = ref({})
const strategies = ref(['根据队伍自动选择', '自动连招（实验）'])
const strategiesLoading = ref(false)
const strategiesError = ref('')
let strategyRequest = 0
let disposed = false

const localErrors = computed(() => validateGroupConfigPatch(props.originalValue, props.modelValue))
const activeExternalErrors = computed(() =>
  Object.fromEntries(
    Object.entries(props.errors).filter(
      ([path]) => externalErrorValues.value[path] === JSON.stringify(getGroupConfigField(props.modelValue, path))
    )
  )
)
const displayErrors = computed(() => ({
  ...Object.fromEntries(
    Object.entries(localErrors.value).filter(
      ([path]) => submitted.value || touched.value.has(path) || Object.hasOwn(props.errors, path)
    )
  ),
  ...activeExternalErrors.value
}))

const isFieldModified = (path) =>
  JSON.stringify(getGroupConfigField(props.modelValue, path)) !== JSON.stringify(getGroupConfigField(props.originalValue, path))

const modifiedCount = computed(() =>
  groupSettingSections.reduce(
    (sum, section) => sum + section.fields.filter(f => isFieldModified(f.path)).length,
    0
  )
)

const sectionModifiedCount = (section) =>
  section.fields.filter(f => isFieldModified(f.path)).length

const visibleFields = (section) =>
  section.fields.filter(field => isGroupFieldVisible(field, props.modelValue) || displayErrors.value[field.path])

const filteredSections = computed(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  return groupSettingSections
    .map(section => {
      const baseFields = visibleFields(section)
      if (!kw) return { ...section, filteredFields: baseFields }
      const sectionMatches = section.title.toLowerCase().includes(kw)
      const matchedFields = sectionMatches
        ? baseFields
        : baseFields.filter(f =>
            `${f.label} ${f.help || ''} ${f.path}`.toLowerCase().includes(kw)
          )
      return { ...section, filteredFields: matchedFields }
    })
    .filter(section => section.filteredFields.length > 0)
})

const effectiveActiveSections = computed({
  get: () => (searchKeyword.value.trim() ? filteredSections.value.map(s => s.id) : activeSections.value),
  set: (val) => {
    if (!searchKeyword.value.trim()) {
      activeSections.value = val
    }
  }
})

const inputId = field => `group-setting-${field.path.replaceAll('.', '-')}`
const helpId = field => `${inputId(field)}-help`
const errorId = field => `${inputId(field)}-error`
const descriptionIds = field =>
  [field.help ? helpId(field) : '', displayErrors.value[field.path] ? errorId(field) : ''].filter(Boolean).join(' ') || undefined

const valueOf = field => getGroupConfigField(props.modelValue, field.path)
const fieldDisabled = field =>
  props.disabled || (field.disabledWhen === 'noGuardian' && !getGroupConfigField(props.modelValue, 'pathingConfig.autoFightConfig.guardianAvatar'))

const optionsFor = field => {
  const options = field.dynamicOptions ? strategies.value.map(value => ({ value, label: value })) : [...field.options]
  const value = valueOf(field)
  if (value !== undefined && !options.some(option => option.value === value)) {
    options.push({ value, label: `当前值：${String(value)}` })
  }
  return options
}

const changeField = (field, value) => {
  if (fieldDisabled(field)) return
  const nextValue = field.nullable && value === '' ? null : value
  const next = updateGroupConfigField(props.modelValue, field.path, nextValue)
  touched.value = new Set([...touched.value, field.path])
  emit('update:modelValue', next)
}

const resetSection = (section) => {
  if (props.disabled) return
  let next = JSON.parse(JSON.stringify(props.modelValue))
  for (const field of section.fields) {
    const orig = getGroupConfigField(props.originalValue, field.path)
    if (orig !== undefined) {
      next = updateGroupConfigField(next, field.path, orig)
    }
  }
  emit('update:modelValue', next)
  message.success(`已重置「${section.title}」的修改`)
}

const resetAllSections = () => {
  if (props.disabled) return
  emit('update:modelValue', JSON.parse(JSON.stringify(props.originalValue)))
  touched.value = new Set()
  submitted.value = false
  message.success('已恢复全部未保存的配置组设置')
}

// 各种分享范围共用剪贴板写入和手动复制弹窗。
const shareModal = reactive({ open: false, text: '' })
const copySettingsJson = async (config, successText) => {
  const text = JSON.stringify(config, null, 2)
  try {
    await navigator.clipboard.writeText(text)
    message.success(successText)
  } catch {
    Object.assign(shareModal, { open: true, text })
  }
}

// 完整分享沿用白名单补丁，局部分享只提取指定路径上的有效值。
const shareSettings = () => {
  if (props.disabled) return
  return copySettingsJson(buildGroupConfigPatch({}, props.modelValue), '已复制 BGI 配置组设置')
}
const shareFields = (fields, title) => {
  if (props.disabled) return
  const config = {}
  const errors = validateGroupConfigPatch({}, props.modelValue)
  for (const field of fields) {
    const value = valueOf(field)
    if (value === undefined || errors[field.path] || activeExternalErrors.value[field.path]) continue
    setNestedField(config, field.path, value)
  }
  if (!Object.keys(config).length) return message.warning(`「${title}」没有可复制的有效设置`)
  return copySettingsJson(config, `已复制「${title}」`)
}

// 每次打开使用独立状态，避免上一次的读取结果覆盖新输入。
const pasteModal = ref({ open: false, text: '', reading: false })
const openPasteModal = () => {
  pasteModal.value = { open: true, text: '', reading: false }
}
const readClipboard = async () => {
  const modal = pasteModal.value
  const previous = modal.text
  modal.reading = true
  try {
    const text = await navigator.clipboard.readText()
    if (!modal.open || modal.text !== previous) return
    if (text.trim()) modal.text = text
    else message.warning('剪贴板中没有文本')
  } catch {
    if (modal.open) message.warning('无法读取剪贴板，请在输入框中按 Ctrl+V 粘贴')
  } finally {
    modal.reading = false
  }
}

// 从白名单推导所有中间对象路径，区分缺少字段和配置层级格式错误。
const isConfigObject = value => value !== null && typeof value === 'object' && !Array.isArray(value)
const configParents = new Set(groupSettingFields.flatMap(({ path }) => {
  const keys = path.split('.').slice(0, -1)
  return keys.map((_, index) => keys.slice(0, index + 1).join('.'))
}))
const typeNames = { boolean: '布尔值', number: '有限数字', string: '字符串' }
const preview = computed(() => {
  const text = pasteModal.value.text.trim()
  const values = new Map()
  const labels = []
  const warnings = []
  if (!text) return { values }

  // 完整配置组只读取 config，不接收脚本、组名等外围数据。
  let root
  try {
    root = JSON.parse(text)
  } catch (error) {
    return { values, error: `JSON 格式错误：${error.message}` }
  }
  if (!isConfigObject(root)) return { values, error: '请粘贴 JSON 对象，不能使用数组或单个值。' }
  const config = Object.hasOwn(root, 'config') ? root.config : root
  if (!isConfigObject(config)) return { values, error: 'config 必须是 JSON 对象。' }

  // 逐项检查原始类型，不把字符串隐式转换为开关或数字。
  for (const path of configParents) {
    const value = getGroupConfigField(config, path)
    if (value !== undefined && !isConfigObject(value)) warnings.push(`${path} 应为 JSON 对象`)
  }
  for (const field of groupSettingFields) {
    const value = getGroupConfigField(config, field.path)
    if (value === undefined) continue
    const valid = field.type === 'number' ? Number.isFinite(value) : typeof value === field.type
    if (valid || (field.nullable && value === null)) {
      values.set(field.path, value)
      labels.push(field.label)
    } else {
      warnings.push(`${field.label}（${field.path}）应为${typeNames[field.type]}${field.nullable ? '或 null' : ''}`)
    }
  }
  const sections = groupSettingSections.filter(section => section.fields.some(field => values.has(field.path))).length
  return { values, warnings, sections, labels }
})

// 仅写入预览中的叶子，避免手动编辑的联动规则改动未粘贴的字段。
const applySettings = () => {
  const { values } = preview.value
  if (props.disabled || pasteModal.value.reading || !values.size) return
  const next = JSON.parse(JSON.stringify(props.modelValue))
  for (const [path, value] of values) setNestedField(next, path, value)
  touched.value = new Set([...touched.value, ...values.keys()])
  emit('update:modelValue', next)
  pasteModal.value.open = false
  message.success('已应用到当前草稿，确认无误后请点击保存全部')
}

// ===== 按分区复制到其他配置组 =====
const copyModal = reactive({
  open: false,
  section: null,
  targets: [],
  saving: false,
  loadingGroups: false,
  loadedGroups: []
})

const copyTargetOptions = computed(() => {
  const list = props.availableGroups?.length ? props.availableGroups : copyModal.loadedGroups
  return list
    .filter(name => name && name !== props.groupName)
    .map(name => ({ value: name, label: name }))
})

const openCopyModal = async (section) => {
  copyModal.section = section
  copyModal.targets = []
  copyModal.open = true
  if (!props.availableGroups?.length && copyModal.loadedGroups.length === 0) {
    copyModal.loadingGroups = true
    try {
      const res = await apiMethods.getListGroups()
      const list = Array.isArray(res) ? res : (Array.isArray(res?.data) ? res.data : [])
      copyModal.loadedGroups = list.map(item => (typeof item === 'string' ? item : item?.name)).filter(Boolean)
    } catch {
      message.error('读取配置组列表失败')
    } finally {
      copyModal.loadingGroups = false
    }
  }
}

const setNestedField = (target, path, value) => {
  const parts = path.split('.')
  const leaf = parts.pop()
  let cur = target
  for (const k of parts) {
    if (!cur[k] || typeof cur[k] !== 'object') cur[k] = {}
    cur = cur[k]
  }
  cur[leaf] = value
}

const executeCopySection = async () => {
  if (!copyModal.section || copyModal.targets.length === 0) {
    message.warning('请选择至少一个目标配置组')
    return
  }
  copyModal.saving = true
  const sectionPatch = {}
  for (const field of copyModal.section.fields) {
    const val = getGroupConfigField(props.modelValue, field.path)
    if (val !== undefined) {
      setNestedField(sectionPatch, field.path, val)
    }
  }
  let okCount = 0
  const failed = []
  for (const targetName of copyModal.targets) {
    try {
      const detail = await apiMethods.getGroupDetail(targetName)
      if (!detail || detail.status !== 'success') throw new Error(detail?.msg || '读取失败')
      const res = await apiMethods.saveGroupFlow({
        groupName: targetName,
        revision: detail.revision,
        config: sectionPatch
      })
      if (!res || res.status !== 'success') throw new Error(res?.msg || '保存失败')
      okCount += 1
    } catch (err) {
      failed.push(`${targetName}（${err?.msg || err?.message || '失败'}）`)
    }
  }
  copyModal.saving = false
  if (okCount > 0) {
    message.success(`已将「${copyModal.section.title}」复制到 ${okCount} 个配置组`)
    emit('copied', copyModal.targets)
  }
  if (failed.length > 0) {
    message.error(`部分复制失败：${failed.join('、')}`)
  } else {
    copyModal.open = false
  }
}

const loadStrategies = async () => {
  const request = ++strategyRequest
  strategiesLoading.value = true
  strategiesError.value = ''
  try {
    const response = await apiMethods.getGroupConfigOptions()
    const data = response?.data ?? response
    if (data?.status !== 'success' || !Array.isArray(data.combatStrategies)) {
      throw new Error(data?.msg || data?.message || '战斗策略列表加载失败')
    }
    if (!disposed && request === strategyRequest) {
      strategies.value = [...new Set(['根据队伍自动选择', '自动连招（实验）', ...data.combatStrategies.filter(value => typeof value === 'string')])]
    }
  } catch (error) {
    if (!disposed && request === strategyRequest) {
      strategiesError.value = error?.msg || error?.message || error?.error || '战斗策略列表加载失败，请重试'
    }
  } finally {
    if (!disposed && request === strategyRequest) strategiesLoading.value = false
  }
}

const onDropdown = (field, opened) => {
  if (opened && field.dynamicOptions && !props.disabled) loadStrategies()
}

const revealErrors = errors => {
  const sections = groupSettingSections
    .filter(section => section.fields.some(field => errors[field.path]))
    .map(section => section.id)
  activeSections.value = [...new Set([...activeSections.value, ...sections])]
}

const validate = () => {
  submitted.value = true
  const errors = { ...localErrors.value, ...activeExternalErrors.value }
  revealErrors(errors)
  return Object.keys(errors).length === 0
}

watch(
  () => props.errors,
  errors => {
    externalErrorValues.value = Object.fromEntries(
      Object.keys(errors).map(path => [path, JSON.stringify(getGroupConfigField(props.modelValue, path))])
    )
    revealErrors(errors)
  },
  { deep: true, immediate: true }
)
watch(() => props.originalValue, () => {
  touched.value = new Set()
  submitted.value = false
})
onMounted(loadStrategies)
onBeforeUnmount(() => {
  disposed = true
  strategyRequest += 1
})
defineExpose({ validate })
</script>

<style scoped>
.group-settings-editor { color: #524656; min-width: 0; }
.settings-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-bottom: 10px; }
.settings-search { flex: 1; min-width: 220px; }
/* 窄屏允许操作按钮换行，长错误信息在弹窗内滚动。 */
.settings-toolbar-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.transfer-hint { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px; margin: 0 0 12px; color: #6f5d6b; }
.transfer-json { font-family: Consolas, Monaco, monospace; font-size: 13px; }
.transfer-summary { margin: 12px 0 0; font-weight: 600; color: #715266; }
.transfer-warning { margin: 8px 0 0; max-height: 140px; overflow: auto; overflow-wrap: anywhere; color: #a54a23; font-size: 13px; }
.settings-modified-badge { font-size: 12px; font-weight: 600; color: #c0397b; background: #fff0f7; border: 1px solid #ffd0e5; padding: 2px 10px; border-radius: 999px; }
.settings-intro { margin: 0 0 14px; color: #8b788a; font-size: 13px; line-height: 1.65; }
.settings-error-summary { margin-bottom: 14px; }
.settings-empty-search { text-align: center; padding: 36px 16px; color: #8b788a; background: #fff; border: 1px dashed #e9d7e4; border-radius: 14px; }
.settings-empty-search p { margin: 0 0 10px; }
.settings-sections { background: transparent; }
.settings-sections :deep(.ant-collapse-item) { margin-bottom: 12px; border: 1px solid #f0e4ed; border-radius: 14px !important; overflow: hidden; background: #fff; }
.settings-sections :deep(.ant-collapse-header) { align-items: center !important; padding: 13px 16px !important; color: #715266 !important; font-weight: 600; background: #fff8fb; }
.settings-sections :deep(.ant-collapse-content-box) { padding: 0 18px 8px !important; }
/* 分区操作在窄容器内按按钮换行。 */
.section-header-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; width: 100%; }
.section-title-text { display: inline-flex; align-items: center; gap: 8px; }
.section-modified-dot { font-size: 11px; font-weight: 600; color: #c0397b; background: #ffeaf3; padding: 1px 8px; border-radius: 999px; }
.section-header-actions { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 2px; }
.section-description { color: #8b788a; font-size: 12px; line-height: 1.7; margin: 14px 0 0; }
.setting-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(190px, 42%); align-items: center; gap: 18px; padding: 15px 0 15px 10px; border-bottom: 1px solid #f4edf2; border-left: 3px solid transparent; transition: border-color 0.15s, background-color 0.15s; }
.setting-row.is-modified { border-left-color: #ec5ea2; background: rgba(255, 240, 247, 0.45); }
.setting-row:last-of-type { border-bottom: 0; }
.setting-copy { min-width: 0; }
/* 触屏始终显示复制入口，桌面悬停或键盘聚焦时突出。 */
.setting-label-row { display: flex; align-items: center; gap: 4px; }
.setting-copy-button { flex: none; color: #a53970; }
.transfer-fields { margin: 6px 0 0; color: #594756; overflow-wrap: anywhere; }
@media (min-width: 641px) and (hover: hover) and (pointer: fine) {
  .setting-row:not(:hover):not(:focus-within) .setting-copy-button { opacity: 0.6; }
}
.setting-label { font-size: 13px; font-weight: 550; line-height: 1.6; color: #594756; overflow-wrap: anywhere; display: inline-flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.setting-unit { color: #967f91; font-size: 12px; font-weight: 400; }
.setting-modified-tag { font-size: 11px; font-weight: 600; color: #c0397b; background: #ffeef6; padding: 0 6px; border-radius: 6px; }
.setting-help { margin: 5px 0 0; font-size: 12px; color: #988394; line-height: 1.65; overflow-wrap: anywhere; }
.setting-control { min-width: 0; }
.setting-control > :deep(.ant-select), .setting-control > :deep(.ant-input-number) { width: 100%; }
.boolean-control { justify-self: end; text-align: right; }
.has-error .setting-label { color: #bb364b; }
.setting-error { margin: 6px 0 0; color: #bb364b; font-size: 12px; line-height: 1.5; }
.strategy-error { margin-top: 7px; color: #aa6b3d; font-size: 12px; line-height: 1.6; }
.strategy-error button { padding: 0; margin-left: 8px; border: 0; background: none; color: #b34d80; cursor: pointer; text-decoration: underline; }
.strategy-error button:disabled { opacity: 0.5; cursor: default; }
.copy-section-desc { margin: 0 0 12px; font-size: 13px; color: #6f5d6b; line-height: 1.6; }
@media (max-width: 640px) {
  .settings-sections :deep(.ant-collapse-content-box) { padding: 0 14px 6px !important; }
  .section-header-actions .ant-btn { padding-inline: 4px; font-size: 12px; }
  .setting-copy-button.ant-btn { width: 32px; height: 32px; }
  .setting-row { grid-template-columns: minmax(0, 1fr); gap: 10px; padding: 14px 0 14px 8px; }
  .setting-row:has(.boolean-control) { grid-template-columns: minmax(0, 1fr) auto; gap: 12px; }
  .setting-control { width: 100%; }
  .boolean-control { width: auto; }
}
</style>

<style>
/* 弹窗挂载在 body 下，使用独立类限定暗色主题。 */
html[data-theme="dark"] .group-transfer-modal :is(.ant-modal-content, .ant-modal-header) { background: var(--abgi-bg, #18233e); }
html[data-theme="dark"] .group-transfer-modal :is(.ant-modal-title, .ant-modal-close, .transfer-summary, .transfer-hint) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-transfer-modal .transfer-warning { color: #ffd591; }
/* 暗色主题下保持字段预览和分享操作清晰可见。 */
html[data-theme="dark"] .group-transfer-modal .transfer-fields { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-settings-editor :is(.setting-copy-button, .section-header-actions .ant-btn-link):enabled { color: #93c5fd; }
html[data-theme="dark"] .group-settings-editor :is(.setting-copy-button, .section-header-actions .ant-btn-link):enabled:hover { color: #bfdbfe; }
html[data-theme="dark"] .group-transfer-modal :is(.transfer-json, .ant-btn-default),
html[data-theme="dark"] .group-settings-editor .settings-toolbar-actions .ant-btn-default { background: var(--abgi-surface-2, #223052); border-color: var(--abgi-border, #47597c); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-transfer-modal .transfer-json::placeholder { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] :is(.group-transfer-modal, .group-settings-editor .settings-toolbar-actions) .ant-btn-default:enabled:hover { color: #93c5fd; border-color: #60a5fa; }
html[data-theme="dark"] .group-settings-editor .settings-toolbar-actions .ant-btn-default:disabled { opacity: 0.5; }
html[data-theme="dark"] .group-settings-editor { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-settings-editor .settings-modified-badge { background: rgba(96, 165, 250, 0.16); border-color: rgba(147, 197, 253, 0.35); color: #93c5fd; }
html[data-theme="dark"] .group-settings-editor .settings-empty-search { background: var(--abgi-surface, rgba(34, 48, 82, 0.52)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .group-settings-editor .settings-sections .ant-collapse-item { background: var(--abgi-surface, rgba(34, 48, 82, 0.52)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); backdrop-filter: blur(12px); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .group-settings-editor .settings-sections .ant-collapse-header { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); color: var(--abgi-text, #e3e9f6) !important; }
html[data-theme="dark"] .group-settings-editor .settings-sections .ant-collapse-content { background: var(--abgi-surface, rgba(34, 48, 82, 0.52)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-settings-editor .setting-row { border-bottom-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] .group-settings-editor .setting-row.is-modified { border-left-color: #60a5fa; background: rgba(59, 130, 246, 0.1); }
html[data-theme="dark"] .group-settings-editor .section-modified-dot,
html[data-theme="dark"] .group-settings-editor .setting-modified-tag { background: rgba(96, 165, 250, 0.2); color: #93c5fd; }
html[data-theme="dark"] .group-settings-editor .setting-label { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .group-settings-editor :is(.settings-intro,.section-description,.setting-unit,.setting-help) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .group-settings-editor :is(.has-error .setting-label,.setting-error) { color: #ff7875; }
html[data-theme="dark"] .group-settings-editor .strategy-error { color: #ffd666; }
html[data-theme="dark"] .group-settings-editor .strategy-error button { color: var(--abgi-text, #e3e9f6); }
</style>
