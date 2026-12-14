<template>
  <!-- 表单根据脚本声明选择控件，未声明的存量参数仍然可以按原始类型编辑。 -->
  <section class="parameters">
    <div class="parameter-heading"><h4>脚本参数</h4><a-button type="link" size="small" @click="editJson()">添加参数</a-button></div>
    <span v-if="loading" role="status">正在读取脚本参数…</span>
    <a-alert v-if="loadError" type="warning" :message="loadError" show-icon>
      <template #action><a-button size="small" @click="loadSchema">重试</a-button></template>
    </a-alert>
    <p v-if="!fields.length && !loading">此脚本尚无表单参数。</p>
    <label v-for="field in fields" :key="field.name" class="parameter">
      <span :title="field.name">{{ field.label || field.name }}</span>
      <a-switch v-if="field.type === 'checkbox'" :checked="field.value === true || field.value === 'true'" @change="change(field.name, $event)" />
      <a-select v-else-if="field.options.length" :mode="field.type === 'multi-checkbox' ? 'multiple' : undefined"
        :value="field.value" show-search option-filter-prop="label" :options="field.options" @change="change(field.name, $event)" />
      <a-input-number v-else-if="typeof field.value === 'number'" :value="field.value" @change="change(field.name, $event)" />
      <a-button v-else-if="field.value !== undefined && typeof field.value === 'object'" @click="editJson(field)">编辑 JSON 值</a-button>
      <a-textarea v-else :value="field.value ?? ''" :auto-size="{ minRows: 1, maxRows: 5 }" @update:value="change(field.name, $event)" />
    </label>
    <!-- 自定义参数输入保留数字、布尔、数组和对象类型，解析成功后才修改节点草稿。 -->
    <a-modal :open="jsonOpen" title="编辑脚本参数" wrap-class-name="bgi-flow-overlay" ok-text="应用到节点" cancel-text="取消" @cancel="jsonOpen = false" @ok="applyJson">
      <label class="parameter">参数名<a-input v-model:value="jsonName" :disabled="existingKey" /></label>
      <label class="parameter">JSON 值<a-textarea v-model:value="jsonText" :rows="5" placeholder='例如 "文本"、true、3 或 ["选项"]' /></label>
      <p v-if="jsonError" role="alert">{{ jsonError }}</p>
    </a-modal>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { apiMethods } from '@/utils/api'

// 外部资源有修改时重新读取定义，异步返回只更新当前脚本。
const props = defineProps({
  project: { type: Object, required: true },
  labels: { type: Object, default: () => ({}) },
  resourceVersion: { type: Number, default: 0 }
})
const emit = defineEmits(['change'])
const schema = ref([])
const loading = ref(false)
const loadError = ref('')
let generation = 0
async function loadSchema() {
  const current = ++generation
  schema.value = []
  loadError.value = ''
  loading.value = true
  try {
    const response = await apiMethods.getFlowScriptParameters(props.project.folderName)
    if (current !== generation) return
    if (response?.status !== 'success' || !Array.isArray(response.data)) throw new Error('参数格式无效')
    schema.value = response.data
  } catch (error) {
    if (current === generation) loadError.value = error?.error || error?.msg || error?.message || '读取脚本参数失败'
  } finally {
    if (current === generation) loading.value = false
  }
}
watch(() => [props.project.folderName, props.resourceVersion], loadSchema, { immediate: true })
onBeforeUnmount(() => { generation++ })

// 兼容旧脚本、已删除的字段和未声明的设置；级联控件写回 BetterGI 使用的末级值。
const fields = computed(() => {
  const settings = props.project.jsScriptSettingsObject || {}
  const definitions = new Map(schema.value.filter(item => item?.name && item.type !== 'separator').map(item => [item.name, item]))
  for (const [key, item] of Object.entries(props.labels)) {
    if (!definitions.has(key) && item?.type !== 'separator') definitions.set(key, { ...item, name: key })
  }
  for (const key of Object.keys(settings)) if (!definitions.has(key)) definitions.set(key, { name: key })
  return Array.from(definitions.values(), item => {
    const value = Object.hasOwn(settings, item.name) ? settings[item.name] : item.default
    const type = item.type || (typeof value === 'boolean' ? 'checkbox' : '')
    const choices = type === 'cascade-select' ? Object.values(item.cascadeOptions || {}).flat() : item.options || []
    const options = [...new Set(choices.filter(option => typeof option === 'string'))].map(option => ({ value: option, label: option }))
    const label = String(item.label || item.name).trim().replace(/^#+\s*/, '')
    return { name: item.name, type, value, options, label }
  })
})
const change = (key, value) => emit('change', key, value)

// 现有键只能修改值，新键必须有独立的名称，避免手误覆盖其他参数。
const jsonOpen = ref(false)
const jsonName = ref('')
const jsonText = ref('')
const existingKey = ref(false)
const jsonError = ref('')
function editJson(field) {
  existingKey.value = Boolean(field)
  jsonName.value = field?.name || ''
  jsonText.value = field ? JSON.stringify(field.value, null, 2) : '""'
  jsonError.value = ''
  jsonOpen.value = true
}
function applyJson() {
  const key = jsonName.value.trim()
  if (!key || (!existingKey.value && fields.value.some(field => field.name === key))) {
    jsonError.value = '请输入未使用的参数名。'
    return
  }
  try {
    change(key, JSON.parse(jsonText.value))
    jsonOpen.value = false
  } catch {
    jsonError.value = 'JSON 格式有误。文本值需要用双引号包裹。'
  }
}
</script>

<style scoped>
/* 用左侧色条标记脚本专属参数，长标签和较复杂的参数值都独立换行。 */
.parameters { display: grid; min-width: 0; gap: 11px; border-top: 1px solid var(--flow-line); padding-top: 12px; }
.parameter-heading { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
.parameter-heading h4 { margin: 0; padding-left: 8px; border-left: 3px solid var(--flow-pink); color: var(--flow-ink); font-size: 14px; font-weight: 650; line-height: 1.2; }
.parameters p, .parameters > [role="status"] { margin: 0; color: var(--flow-muted); font-size: 13px; }
.parameter { display: grid; align-items: start; gap: 5px; min-width: 0; margin-bottom: 6px; color: #67535e; font-size: 13px; }
.parameter > span:first-child { white-space: pre-line; overflow-wrap: anywhere; line-height: 1.45; }
.parameter :deep(.ant-switch), .parameter :deep(.ant-btn) { justify-self: start; }
.parameter :deep(.ant-input-number), .parameter :deep(.ant-select) { min-width: 0; width: 100%; }
.parameter textarea { font-weight: 400; }
</style>

<style>
/* 参数表单与挂载在页面外的 JSON 编辑弹窗共用暗色文字。 */
html[data-theme="dark"] .bgi-flow-overlay .parameter { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .bgi-flow-overlay .parameter-heading h4 { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .bgi-flow-overlay .parameters { border-color:var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] .bgi-flow-overlay .parameters :is(p, [role="status"]) { color: var(--abgi-text-secondary, #93a2c3); }
</style>
