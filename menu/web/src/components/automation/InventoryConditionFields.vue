<template>
  <div class="inventory-fields">
    <!-- 一个条件固定一个来源，米游社角色同时保存 UID 和区服。 -->
    <label class="field">
      <span>{{ sourceLabel }}</span>
      <a-select :value="sourceValue || undefined" :options="sourceOptions" :aria-label="sourceLabel"
        :placeholder="`选择${sourceLabel}`" :disabled="disabled" show-search allow-clear
        option-filter-prop="label" @change="changeSource" />
    </label>
    <label v-if="isGameBag" class="field">
      <span>原神角色</span>
      <a-select :value="selectedRoleKey" :options="roleOptions" aria-label="原神角色"
        placeholder="选择角色 UID 和区服" :disabled="disabled || !sourceValue" show-search allow-clear
        option-filter-prop="label" not-found-content="该账号暂无角色记录" @change="changeRole" />
    </label>

    <!-- 关键字仅筛选当前来源的库存，选项中的数量和下方读数使用同一份快照。 -->
    <div class="field">
      <div class="material-heading">
        <label :for="materialInputId">材料</label>
        <a-button type="link" size="small" :disabled="disabled || !scope || loading"
          aria-label="刷新库存" @click="refreshVersion++">刷新库存</a-button>
      </div>
      <a-select :id="materialInputId" :value="condition.material || undefined" :options="materialOptions" aria-label="搜索材料"
        placeholder="搜索并选择材料" show-search allow-clear option-filter-prop="label" :loading="loading"
        :disabled="disabled || !scope || loading" not-found-content="没有匹配的材料" @change="changeMaterial">
        <template #option="{ label, quantity }">
          <div class="material-option"><span>{{ label }}</span><span>{{ quantity ?? '未知' }}</span></div>
        </template>
      </a-select>
      <div class="quantity" aria-live="polite">
        <span v-if="!scope">{{ isGameBag && sourceValue ? '请选择原神角色' : `请先选择${sourceLabel}` }}</span>
        <span v-else-if="loading">正在读取最新数量…</span>
        <span v-else-if="errorMessage" class="load-error">数量未知 · {{ errorMessage }}</span>
        <span v-else-if="condition.material && selectedMaterial?.quantity != null">最新数量 <strong>{{ selectedMaterial.quantity }}</strong></span>
        <span v-else-if="condition.material">数量未知 · {{ selectedMaterial ? '记录中没有有效数量' : '最新库存中没有该材料' }}</span>
        <span v-else-if="!materialOptions.length">此来源暂无材料记录</span>
      </div>
    </div>

    <!-- 实际库存只作参照，比较方式和阈值由用户独立设置。 -->
    <div class="comparison-fields">
      <label class="field"><span>比较方式</span>
        <a-select v-model:value="condition.operator" :options="comparisonOptions" aria-label="比较方式"
          :disabled="disabled" @change="emit('change')" />
      </label>
      <label class="field"><span>阈值</span>
        <a-input-number v-model:value="condition.value" :min="0" aria-label="阈值"
          :disabled="disabled" @change="emit('change')" />
      </label>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { apiMethods } from '@/utils/api'
import { maskRoleMessage, maskRoleUID } from '@/utils/mysPrivacy'

// 单条件与条件组共用规则中的同一套字段，库存读数只保存在编辑器内。
const props = defineProps({
  condition: { type: Object, required: true },
  catalog: { type: Object, required: true },
  comparisonOptions: { type: Array, required: true },
  disabled: Boolean
})
const emit = defineEmits(['change'])
// 将材料标签关联到下拉框内可输入的搜索框，组内每项使用自己的条件标识。
const materialInputId = computed(() => `automation-material-${props.condition.id}`)
const isNotebook = computed(() => props.condition.type === 'teyvat_notebook_quantity')
const isGameBag = computed(() => props.condition.type === 'genshin_bag_quantity')
const sourceLabel = computed(() => isNotebook.value ? '记事本记录来源' : isGameBag.value ? '米游社账号' : '背包扫描账号')
// 旧记事本条件使用 account 存储记录来源，打开时同样可直接展示最新数量。
const sourceValue = computed(() => isNotebook.value ? (props.condition.recordId || props.condition.account) : props.condition.account)
const sourceOptions = computed(() => {
  if (isNotebook.value) return (props.catalog.notebookSources || []).map(value => ({ value, label: value }))
  if (isGameBag.value) return (props.catalog.genshinAccounts || []).map(account => ({ value: account.id, label: account.name || account.id }))
  return (props.catalog.bagScanAccounts || []).map(item => ({ value: item.account, label: item.label || item.account }))
})

// 用角色身份对区分同账号下的多个区服，显示时沿用项目的 UID 脱敏格式。
const roleKey = role => JSON.stringify([role.uid, role.region])
const selectedRoleKey = computed(() => props.condition.uid && props.condition.region ? roleKey(props.condition) : undefined)
const roleOptions = computed(() => {
  const account = props.catalog.genshinAccounts?.find(item => item.id === props.condition.account)
  const options = (account?.roles || []).map(role => ({
    value: roleKey(role), label: `${maskRoleUID(role.uid)} · ${role.regionName || role.region}`, role
  }))
  // 原规则选择的角色即使暂时不在目录中，也保留身份供显示和重新查询。
  if (selectedRoleKey.value && !options.some(option => option.value === selectedRoleKey.value)) {
    options.push({ value: selectedRoleKey.value, label: `${maskRoleUID(props.condition.uid)} · ${props.condition.region}`, disabled: true })
  }
  return options
})

// 仅显式切换来源时清空旧的角色身份；继续使用已设材料、比较符和阈值。
function changeSource(value) {
  const condition = props.condition
  condition.account = isNotebook.value ? '' : (value ?? '')
  condition.recordId = isNotebook.value ? (value ?? '') : ''
  condition.uid = ''
  condition.region = ''
  emit('change')
}
function changeRole(value) {
  const role = roleOptions.value.find(option => option.value === value)?.role
  props.condition.uid = role?.uid || ''
  props.condition.region = role?.region || ''
  emit('change')
}
function changeMaterial(value) {
  props.condition.material = value ?? ''
  emit('change')
}

// 只有明确选定来源后才查询库存，避免默认账号的数量被用于其他条件。
const scope = computed(() => {
  if (!sourceValue.value) return null
  if (isNotebook.value) return { source: 'teyvat_notebook', recordId: sourceValue.value }
  if (isGameBag.value) {
    const { account, uid, region } = props.condition
    return uid && region ? { source: 'game_bag', account, uid, region } : null
  }
  return { source: 'bag_scan', account: sourceValue.value }
})
const refreshVersion = ref(0)
const loading = ref(false)
const errorMessage = ref('')
const materialOptions = ref([])
const selectedMaterial = computed(() => materialOptions.value.find(item => item.value === props.condition.material))

// 来源切换、刷新或卸载都会取消上次请求，迟到的库存不能覆盖当前来源。
watch([scope, refreshVersion], async ([params, revision], [previousScope, previousRevision], onCleanup) => {
  materialOptions.value = []
  errorMessage.value = ''
  loading.value = Boolean(params)
  if (!params) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    // 主动刷新才向米游社重新取数；切换身份时依照该角色自己的缓存策略。
    const forceRefresh = params.source === 'game_bag' && params === previousScope && revision !== previousRevision
    const result = await apiMethods.getAutomationInventoryMaterials(forceRefresh ? { ...params, refresh: true } : params, controller.signal)
    if (controller.signal.aborted) return
    if (!Array.isArray(result?.data?.items)) throw new Error(result?.error || '库存数据格式无效')
    materialOptions.value = result.data.items.map(({ name, quantity }) => ({
      value: name, label: name, quantity: Number.isFinite(quantity) ? quantity : null
    }))
  } catch (error) {
    if (!controller.signal.aborted) errorMessage.value = maskRoleMessage(error?.error || error?.message || '读取库存失败', params.uid)
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}, { immediate: true })
</script>

<style scoped>
/* 属性栏和条件组都以单列排列，候选数量右对齐以便快速比较。 */
.inventory-fields, .field { display: grid; min-width: 0; gap: 5px; }
.inventory-fields { gap: 10px; }
.field { color: #475569; font-size: 12px; }
.material-heading, .material-option { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.material-heading :deep(.ant-btn) { height: auto; padding: 0; font-size: 12px; }
.material-option span:first-child { min-width: 0; white-space: normal; overflow-wrap: anywhere; }
.material-option span:last-child { flex: none; color: #475569; font-variant-numeric: tabular-nums; }
.quantity { color: #526278; overflow-wrap: anywhere; }
.quantity:empty { display: none; }
.quantity strong { color: #172033; font-variant-numeric: tabular-nums; }
.load-error { color: #a13b1c; }
.comparison-fields { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.comparison-fields :deep(.ant-input-number) { width: 100%; }
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .inventory-fields{color:var(--abgi-text, #f5f5f7)}
html[data-theme="dark"] .inventory-fields :is(.field,.quantity,.material-option span:last-child){color:var(--abgi-text-secondary, #a1a1a6)}
html[data-theme="dark"] .inventory-fields .quantity strong{color:var(--abgi-text, #f5f5f7)}
html[data-theme="dark"] .inventory-fields .load-error{color:var(--abgi-danger, #ff453a)}

html[data-theme="dark"] .ant-select-dropdown .material-option{color:var(--abgi-text, #f5f5f7)}
html[data-theme="dark"] .ant-select-dropdown .material-option span:last-child{color:var(--abgi-text-secondary, #a1a1a6)}

</style>
