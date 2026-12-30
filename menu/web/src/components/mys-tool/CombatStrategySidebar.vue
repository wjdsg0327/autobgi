<template>
  <aside class="combat-strategy-sidebar" aria-label="策略库">
    <!-- 侧栏只展示本机策略，点击条目后由工作台打开对应文件。 -->
    <div class="combat-sidebar-heading">
      <div>
        <span class="combat-sidebar-kicker">STRATEGY LIBRARY</span>
        <h2>策略库</h2>
      </div>
      <a-button type="text" size="small" :loading="localLoading" @click="loadLocal">刷新</a-button>
    </div>
    <section class="combat-sidebar-panel">
      <div class="combat-sidebar-filters">
        <a-input v-model:value="localKeyword" allow-clear size="small" placeholder="搜索本机策略" aria-label="搜索本机策略" />
        <a-select v-model:value="localFormat" size="small" :options="localFormatOptions" aria-label="本机策略格式" />
      </div>
      <p v-if="localError" class="combat-sidebar-error">{{ localError }}</p>
      <div v-if="localLoading" class="combat-sidebar-loading"><a-spin size="small" /> 正在扫描 BetterGI…</div>
      <div v-else-if="!displayedLocalItems.length" class="combat-sidebar-empty">没有匹配的本机策略</div>
      <div v-else class="combat-sidebar-list">
        <button v-for="item in displayedLocalItems" :key="item.path" type="button" class="combat-local-item" :aria-current="item.path === selectedPath ? 'true' : undefined" @click="$emit('select-local', item)">
          <span class="combat-file-icon" :class="`combat-file-icon--${item.format}`">{{ item.format.toUpperCase() }}</span>
          <span class="combat-file-copy">
            <strong>{{ item.name || item.path }}</strong>
            <small>{{ item.path }}</small>
          </span>
          <span v-if="item.hasTxtShadow && item.format === 'json'" class="combat-shadow-hint" title="存在同名 TXT，优先使用 TXT">同名 TXT</span>
        </button>
      </div>
    </section>
  </aside>
</template>

<script setup>
// 侧栏只读取和筛选本机策略，具体文件打开由父级工作台统一完成。
import { computed, onMounted, ref } from 'vue'
import { apiMethods } from '@/utils/api'

const emit = defineEmits(['select-local'])
defineProps({ selectedPath: { type: String, default: '' } })

const localKeyword = ref('')
const localFormat = ref('all')
const localItems = ref([])
const localLoading = ref(false)
const localError = ref('')
let listRequest = 0
const localFormatOptions = [{ value: 'all', label: '全部格式' }, { value: 'txt', label: 'TXT' }, { value: 'json', label: 'JSON' }]
const displayedLocalItems = computed(() => {
  const keyword = localKeyword.value.trim().toLowerCase()
  return localItems.value
    .filter((item) => localFormat.value === 'all' || item.format === localFormat.value)
    .filter((item) => !keyword || `${item.name} ${item.path}`.toLowerCase().includes(keyword))
    .sort((left, right) => {
      const leftBase = String(left.path).replace(/\.(txt|json)$/iu, '').toLowerCase()
      const rightBase = String(right.path).replace(/\.(txt|json)$/iu, '').toLowerCase()
      if (leftBase === rightBase && left.format !== right.format) return left.format === 'txt' ? -1 : 1
      return String(left.path).localeCompare(String(right.path), 'zh-CN')
    })
})

// 统一兼容 Axios 直出响应与业务 data 包装，避免旧网关版本影响列表。
const unwrapData = (response) => response?.data && typeof response.data === 'object' ? response.data : response || {}
const localizeError = (error, fallback) => String(error?.message || error?.error || error?.response?.data?.message || fallback)

const loadLocal = async () => {
  const request = ++listRequest
  localLoading.value = true
  localError.value = ''
  try {
    const response = await apiMethods.getAllAutoFightFiles()
    if (request !== listRequest) return
    if (response?.status === 'error') throw response
    const data = unwrapData(response)
    localItems.value = Array.isArray(data.items) ? data.items.map((item) => ({ ...item, format: String(item.format || '').toLowerCase() })) : []
  } catch (error) {
    if (request !== listRequest) return
    localItems.value = []
    localError.value = localizeError(error, '本机策略列表读取失败')
  } finally {
    if (request === listRequest) localLoading.value = false
  }
}

defineExpose({ loadLocal, refresh: loadLocal })

onMounted(loadLocal)
</script>

<style scoped>
/* 侧栏用固定信息层级承载本机策略，保证按钮和辅助文字都达到 12px。 */
.combat-strategy-sidebar { display: grid; grid-template-rows: auto minmax(0, 1fr); min-width: 0; min-height: 0; height: 100%; overflow: hidden; padding: 14px; border-right: 1px solid #eadfec; background: linear-gradient(180deg, #fffaff, #fbf7fd); color: #3f3349; }
.combat-sidebar-heading, .combat-sidebar-filters { display: flex; align-items: center; gap: 8px; }
.combat-sidebar-heading { justify-content: space-between; margin-bottom: 12px; }.combat-sidebar-kicker { color: #b24c89; font-size: 10px; font-weight: 900; letter-spacing: 1.4px; }.combat-sidebar-heading h2 { margin: 3px 0 0; color: #493d52; font-size: 17px; }
.combat-sidebar-tabs { display: grid; grid-template-columns: repeat(2, 1fr); gap: 3px; margin-bottom: 12px; padding: 3px; border: 1px solid #eadfec; border-radius: 9px; background: #f7effa; }.combat-sidebar-tabs button { min-height: 31px; border: 0; border-radius: 7px; background: transparent; color: #6f6478; font-size: 12px; cursor: pointer; }.combat-sidebar-tabs button.active { background: #704c79; color: #fff; font-weight: 800; }
.combat-sidebar-panel { display: flex; flex-direction: column; min-height: 0; overflow: hidden; padding-right: 2px; }.combat-sidebar-filters { flex: 0 0 auto; margin-bottom: 8px; }.combat-sidebar-filters :deep(.ant-input) { min-width: 0; }.combat-sidebar-filters .ant-select { width: 92px; flex: 0 0 92px; }.combat-sidebar-hint { margin: 5px 0; color: #6f6478; font-size: 12px; line-height: 1.5; }.combat-sidebar-error { margin: 7px 0; color: #a83e4b; font-size: 12px; line-height: 1.5; }.combat-sidebar-loading, .combat-sidebar-empty { display: flex; min-height: 100px; align-items: center; justify-content: center; gap: 7px; color: #6f6478; font-size: 12px; text-align: center; }
.combat-sidebar-list { flex: 1; min-height: 0; overflow-y: auto; display: grid; gap: 7px; align-content: start; padding-right: 4px; }.combat-local-item { display: grid; grid-template-columns: 39px minmax(0, 1fr) auto; gap: 8px; align-items: center; width: 100%; padding: 9px 7px; border: 1px solid transparent; border-radius: 10px; background: transparent; color: inherit; text-align: left; cursor: pointer; }.combat-local-item:hover { border-color: #efc9df; background: #fff2f8; }.combat-file-icon { display: inline-flex; min-width: 34px; min-height: 22px; align-items: center; justify-content: center; border-radius: 6px; background: #ede3f2; color: #704c79; font-size: 10px; font-weight: 900; }.combat-file-icon--txt { background: #fce4f0; color: #a61d65; }.combat-file-icon--json { background: #e9e3f6; color: #5b4a8b; }.combat-file-copy { display: grid; min-width: 0; gap: 3px; }.combat-file-copy strong { overflow: hidden; color: #493d52; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }.combat-file-copy small { overflow: hidden; color: #6f6478; font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }.combat-shadow-hint { padding: 2px 5px; border-radius: 5px; background: #fff0c9; color: #805000; font-size: 10px; white-space: nowrap; }
@media (max-width: 720px) { .combat-strategy-sidebar { border-right: 0; border-bottom: 1px solid #eadfec; }.combat-sidebar-panel { max-height: 360px; } }
.combat-local-item[aria-current] { border-color: #bf77a5; background: #fae7f2; }
</style>

<style>
/* 深色主题：提亮侧栏玻璃底、条目悬浮、占位符与徽标，与主画布形成清晰边界。 */
html[data-theme="dark"] .combat-strategy-sidebar {
  --abgi-surface: #252b38;
  --abgi-surface-2: #2d3444;
  --abgi-field: #353d50;
  --abgi-accent: #7aa2f7;
  --abgi-accent-text: #edf1f7;
  --abgi-text: #edf1f7;
  --abgi-text-secondary: #b8c0d4;
  --abgi-text-muted: rgba(226, 232, 240, 0.68);
  color: #f3f5fa;
  background: var(--abgi-surface) !important;
  border-color: rgba(255, 255, 255, 0.14) !important;
}
html[data-theme="dark"] .combat-sidebar-heading h2,
html[data-theme="dark"] .combat-file-copy strong { color: #f3f5fa !important; }
html[data-theme="dark"] .combat-sidebar-kicker { color: #79b8ff !important; }
html[data-theme="dark"] .combat-sidebar-hint,
html[data-theme="dark"] .combat-sidebar-loading,
html[data-theme="dark"] .combat-sidebar-empty,
html[data-theme="dark"] .combat-file-copy small { color: #c4c9d6 !important; }
html[data-theme="dark"] .combat-sidebar-error { color: #ff6b6b !important; }
html[data-theme="dark"] .combat-sidebar-filters :is(.ant-input-affix-wrapper, .ant-input, .ant-select-selector) {
  color: #f3f5fa !important;
  background: var(--abgi-field) !important;
  border-color: rgba(255, 255, 255, 0.2) !important;
}
html[data-theme="dark"] .combat-sidebar-filters :is(.ant-input::placeholder, .ant-select-selection-placeholder) {
  color: rgba(226, 232, 240, 0.65) !important;
}
html[data-theme="dark"] .combat-sidebar-filters .anticon { color: rgba(226, 232, 240, 0.72) !important; }
html[data-theme="dark"] .combat-local-item {
  background: var(--abgi-surface-2) !important;
  border-color: rgba(255, 255, 255, 0.08) !important;
}
html[data-theme="dark"] .combat-local-item:hover {
  background: rgba(122, 162, 247, 0.18) !important;
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .combat-local-item[aria-current] { background: var(--abgi-accent-soft, #354768) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .combat-file-icon {
  background: rgba(59, 130, 246, 0.22) !important;
  color: #93c5fd !important;
  border: 1px solid rgba(147, 197, 253, 0.25);
}
html[data-theme="dark"] .combat-file-icon--txt {
  background: rgba(236, 72, 153, 0.2) !important;
  color: #f9a8d4 !important;
  border-color: rgba(249, 168, 212, 0.28);
}
html[data-theme="dark"] .combat-shadow-hint {
  background: rgba(245, 158, 11, 0.22) !important;
  color: #fcd34d !important;
}
</style>
