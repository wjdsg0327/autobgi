<template>
  <div class="mys-role-selector">
    <div class="selector-line">
      <!-- 直接选择全部账户中的角色，一次选择同时确定账户、UID 和区服。 -->
      <label for="mys-account-role-select">原神角色</label>
      <a-select
        id="mys-account-role-select"
        :value="selectionKey || undefined"
        :options="options"
        :loading="loading"
        :disabled="loading || !options.length"
        popup-class-name="mys-role-selector-popup"
        :virtual="false"
        show-search
        option-filter-prop="label"
        placeholder="搜索角色、UID 末四位、区服或账户"
        @change="changeSelection"
      />
      <a-button type="link" @click="$emit('manage')">账户管理</a-button>
    </div>
    <a-alert
      v-if="guidance"
      type="warning"
      show-icon
      :message="guidance"
    />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { apiMethods } from '@/utils/api'
import { maskRoleUID } from '@/utils/mysPrivacy'
import { mysSelectionKey, mysSelectionStorageKey as storageKey, mysAccountsChangedKey } from '@/utils/mysAccountSelection'

const props = defineProps({
  modelValue: { type: Object, default: null }
})
const emit = defineEmits(['update:modelValue', 'change', 'manage'])

const accounts = ref([])
const loading = ref(false)
const error = ref('')
const selectionKey = ref('')
let sequence = 0 // 列表重新加载和卸载都会使旧请求失效。
let disposed = false

// 统一身份字段类型，缺少账户、UID 或区服的缓存不能成为可选角色。
const normalizeSelection = candidate => {
  const value = {
    accountId: String(candidate?.accountId ?? '').trim(),
    uid: String(candidate?.uid ?? '').trim(),
    region: String(candidate?.region ?? '').trim()
  }
  return value.accountId && value.uid && value.region ? value : null
}

// 所有账户的角色放在同一个列表，完整身份去重不会合并不同账户的同 UID。
const options = computed(() => {
  const entries = new Map()
  const nameCounts = new Map()
  for (const account of accounts.value) {
    const name = account?.name || '未命名账户'
    nameCounts.set(name, (nameCounts.get(name) || 0) + 1)
  }
  for (const account of accounts.value) {
    if (!account) continue
    const name = account.name || '未命名账户'
    const accountLabel = nameCounts.get(name) > 1 && account.uidMasked ? `${name} (${account.uidMasked})` : name
    for (const role of Array.isArray(account.roles) ? account.roles : []) {
      const selection = normalizeSelection({ accountId: account.id, uid: role?.uid, region: role?.region })
      if (!selection) continue
      const key = mysSelectionKey(selection)
      if (entries.has(key)) continue
      const label = `${role.nickname || '原神角色'} · ${maskRoleUID(selection.uid)} · ${role.regionName || selection.region} · ${accountLabel} · ${account.platform === 'os' ? 'HoYoLAB' : '米游社'}`
      entries.set(key, {
        value: JSON.stringify(selection),
        selection,
        label,
        title: label
      })
    }
  }
  return [...entries.values()]
})
const availableSelections = computed(() => new Map(options.value.map(option => [mysSelectionKey(option.selection), option.selection])))
const unavailableAccountCount = computed(() => {
  const availableAccounts = new Set(options.value.map(option => option.selection.accountId))
  return accounts.value.filter(account => account?.rolesError || !availableAccounts.has(String(account?.id ?? '').trim())).length
})

// 无角色或缓存异常的账户只给出简短引导，不阻挡其他账户的正常角色。
const guidance = computed(() => {
  if (error.value) return error.value
  if (loading.value) return ''
  if (!accounts.value.length) return '尚未添加账户，请进入账户管理添加或导入。'
  if (!options.value.length) return '暂无可选原神角色，请进入账户管理刷新角色列表。'
  const notices = []
  if (!selectionKey.value) notices.push('请选择原神角色，所属账户会一并确定。')
  if (unavailableAccountCount.value) notices.push(`${unavailableAccountCount.value} 个账户暂无可选角色或缓存异常，可进入账户管理刷新。`)
  return notices.join(' ')
})

const isValidSelection = selection => availableSelections.value.has(mysSelectionKey(normalizeSelection(selection)))

// 持久化内容只包含身份标识；清空或失效也必须通知父页面清除旧结果。
const applySelection = (candidate, persist = true) => {
  const value = isValidSelection(candidate) ? normalizeSelection(candidate) : null
  selectionKey.value = value ? JSON.stringify(value) : ''
  if (persist) {
    try {
      if (value) localStorage.setItem(storageKey, selectionKey.value)
      else localStorage.removeItem(storageKey)
    } catch {
      // 浏览器禁止存储时，保留当前页面的内存选择。
    }
  }
  if (mysSelectionKey(props.modelValue) !== mysSelectionKey(value)) {
    emit('update:modelValue', value)
    emit('change', value)
  }
}

const restoreSelection = () => {
  // 重新读取最新共享记忆，迟到列表不得覆盖其他标签页刚选择的角色。
  let candidate = props.modelValue
  let hasRememberedSelection = Boolean(candidate)
  try {
    const raw = localStorage.getItem(storageKey)
    hasRememberedSelection = raw !== null
    try {
      candidate = raw === null ? null : JSON.parse(raw)
    } catch {
      candidate = null // 损坏的历史记忆不自动改选其他角色，也不覆盖共享内容。
    }
  } catch {
    // 存储不可用时继续使用当前页面的内存身份。
  }
  if (!isValidSelection(candidate)) {
    candidate = !hasRememberedSelection && options.value.length === 1 ? options.value[0].selection : null
  }
  // 只有首次唯一候选自动选择才写入；缓存失效只清空当前页，不删除共享记忆。
  applySelection(candidate, !hasRememberedSelection && Boolean(candidate))
}

const loadAccounts = async () => {
  const request = ++sequence
  loading.value = true
  error.value = ''
  try {
    const response = await apiMethods.getMysAccounts()
    if (disposed || request !== sequence) return
    accounts.value = Array.isArray(response?.accounts) ? response.accounts : []
    restoreSelection()
  } catch (cause) {
    if (disposed || request !== sequence) return
    error.value = cause?.message || cause?.error || '读取米游社账户失败'
    accounts.value = []
    applySelection(null, false)
  } finally {
    if (!disposed && request === sequence) loading.value = false
  }
}

const changeSelection = (value) => {
  // 直接提交完整目标身份，避免先清空账户再发起第二次页面加载。
  const option = options.value.find(item => item.value === value)
  applySelection(option?.selection || null)
}

const handleStorage = (event) => {
  if (event.key === mysAccountsChangedKey) { loadAccounts(); return }
  if (event.key !== null && event.key !== storageKey) return
  sequence++ // 共享选择变化使正在读取的旧账户列表失效。
  loading.value = false
  try {
    const selection = event.key === null ? null : JSON.parse(event.newValue || 'null')
    applySelection(selection, false)
    if (selection && !isValidSelection(selection)) loadAccounts() // 新角色先刷新验证，禁止用旧列表判定全局失效。
  } catch {
    applySelection(null, false) // 损坏的跨标签页选择不能继续展示旧账户数据。
  }
}

watch(() => props.modelValue, (value) => {
  // 父页面清空或失效时同步清空展示，不能继续显示上一次角色。
  applySelection(value, false)
})

onMounted(() => {
  window.addEventListener('storage', handleStorage)
  window.addEventListener(mysAccountsChangedKey, loadAccounts)
  loadAccounts()
})

onBeforeUnmount(() => {
  disposed = true
  sequence++
  window.removeEventListener('storage', handleStorage)
  window.removeEventListener(mysAccountsChangedKey, loadAccounts)
})
</script>

<style scoped>
.mys-role-selector { display: grid; gap: 12px; }
/* 单个角色选择占用剩余宽度，窄屏将管理入口换到下一行。 */
.selector-line { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 12px; align-items: center; }
.selector-line label { color: #6e5c70; font-weight: 700; white-space: nowrap; }
.selector-line :deep(.ant-select) { min-width: 0; }
@media (max-width: 850px) {
  .selector-line { grid-template-columns: auto minmax(0, 1fr); }
  .selector-line > :last-child { grid-column: 1 / -1; justify-self: end; }
  .selector-line label { white-space: normal; }
}
</style>

<style>
/* 弹层挂载到页面根部，使用专属类限定换行；关闭虚拟滚动以适配不同选项高度。 */
.mys-role-selector-popup .ant-select-item-option { align-items: flex-start; }
.mys-role-selector-popup .ant-select-item-option-content { white-space: normal; overflow-wrap: anywhere; line-height: 1.65; }
.mys-role-selector-popup .ant-select-item-option-state { flex-shrink: 0; }
</style>

<style>

/* 望月暗黑主题：角色菜单使用实色深蓝底，选中项使用星海蓝高亮。 */
html[data-theme="dark"] .mys-role-selector .selector-line label {
  color: var(--abgi-text-secondary, #93a2c3) !important;
}
/* 角色下拉菜单挂载于 body，以已有专属类覆盖选项、选中态和说明文字。 */
html[data-theme="dark"] .mys-role-selector-popup {
  background: var(--abgi-surface-solid, #1b2540) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .mys-role-selector-popup .ant-select-item {
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .mys-role-selector-popup .ant-select-item-option-selected {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}
html[data-theme="dark"] .mys-role-selector-popup .ant-select-item-option-active {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important;
}
html[data-theme="dark"] .mys-role-selector-popup .ant-select-item-option-state,
html[data-theme="dark"] .mys-role-selector-popup .ant-select-item-empty {
  color: var(--abgi-text-secondary, #93a2c3) !important;
}
/* 角色选择器字段与浮层各自使用深蓝层次。 */
html[data-theme="dark"] .mys-role-selector .ant-select-selector {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
</style>
