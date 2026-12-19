<template>
  <section v-if="props.compact" class="strategy-context-bar strategy-context-bar--compact" aria-label="战斗策略数据上下文">
    <!-- 紧凑模式把数据源、UID 和读取入口压成一行，详情面板仍复用完整读取逻辑。 -->
    <div class="strategy-context-compact-main">
      <a-radio-group v-model:value="dataSource" size="small" button-style="solid" aria-label="策略数据来源">
        <a-radio-button value="mys">米游社</a-radio-button>
        <a-radio-button value="moongazer">望月</a-radio-button>
      </a-radio-group>
      <span class="strategy-context-compact-divider" aria-hidden="true"></span>
      <span class="strategy-context-compact-summary">
        <strong>{{ dataSource === 'mys' ? (mysUid ? `UID ${mysUid}` : '米游社未选 UID') : '望月快照' }}</strong>
        <span>{{ effectiveLoaded ? `${effectiveRecords.length} 位角色` : '未读取' }}</span>
      </span>
      <a-select
        v-if="dataSource === 'moongazer' && uidOptions.length"
        v-model:value="moongazerUid"
        class="strategy-context-compact-uid"
        size="small"
        :options="uidOptions"
        :loading="loading"
        aria-label="望月 UID"
        @change="selectUid"
      />
      <a-button type="link" size="small" @click="compactDetailsOpen = !compactDetailsOpen">{{ compactDetailsOpen ? '收起' : '详情' }}</a-button>
    </div>
    <div v-if="compactDetailsOpen" class="strategy-context-compact-details">
      <span v-if="dataSource === 'mys'">{{ mysLoaded ? '已复用角色面板缓存' : '尚未加载角色面板缓存' }}</span>
      <span v-else>{{ loaded ? '已读取望月最新角色快照' : '等待读取望月快照' }}</span>
      <a-button v-if="dataSource === 'mys'" size="small" :loading="mysLoading" @click="$emit('read-cache')">读取缓存</a-button>
      <a-button v-else size="small" :loading="loading" @click="loadPanel(moongazerUid)">刷新</a-button>
      <a-button v-if="dataSource === 'mys'" type="link" size="small" @click="$emit('go-panel')">角色面板</a-button>
      <span v-if="effectiveError" class="strategy-context-compact-error">{{ effectiveError }}</span>
    </div>
  </section>
  <section v-else class="strategy-context-bar" aria-label="战斗策略数据上下文">
    <div class="strategy-context-heading">
      <div>
        <span class="strategy-context-eyebrow">STRATEGY CONTEXT</span>
        <h2>策略数据来源</h2>
        <p>只影响战斗策略工作台，米游社角色面板仍沿用原有数据。</p>
      </div>
      <a-radio-group
        v-model:value="dataSource"
        button-style="solid"
        aria-label="策略数据来源"
      >
        <a-radio-button value="mys">米游社数据</a-radio-button>
        <a-radio-button value="moongazer">望月数据</a-radio-button>
      </a-radio-group>
    </div>

    <div v-if="dataSource === 'mys'" class="strategy-context-content">
      <div class="strategy-context-summary">
        <span class="strategy-context-dot" aria-hidden="true"></span>
        <strong>{{ mysUid ? `UID ${mysUid}` : '尚未选择米游社 UID' }}</strong>
        <span>{{ mysLoaded ? `已加载 ${mysRecords.length} 位角色` : '尚未加载角色缓存' }}</span>
      </div>
      <div class="strategy-context-actions">
        <a-button size="small" :loading="mysLoading" @click="$emit('read-cache')">读取缓存</a-button>
        <a-button type="link" size="small" @click="$emit('go-panel')">前往角色面板</a-button>
      </div>
      <a-alert
        v-if="mysError"
        class="strategy-context-alert"
        type="warning"
        show-icon
        :message="mysError"
      />
      <p v-else class="strategy-context-hint">可直接复用角色面板已加载的等级、命座等信息。</p>
    </div>

    <div v-else class="strategy-context-content">
      <div class="strategy-context-moongazer-row">
        <div class="strategy-context-summary">
          <span class="strategy-context-dot strategy-context-dot--moongazer" aria-hidden="true"></span>
          <strong>望月最新快照</strong>
          <span v-if="loaded">已加载 {{ records.length }} 位角色</span>
          <span v-else>等待读取快照</span>
        </div>
        <div class="strategy-context-actions">
          <a-select
            v-if="uidOptions.length"
            v-model:value="moongazerUid"
            class="strategy-context-uid"
            size="small"
            :options="uidOptions"
            :loading="loading"
            aria-label="望月 UID"
            @change="selectUid"
          />
          <a-button size="small" :loading="loading" @click="loadPanel(moongazerUid)">刷新</a-button>
        </div>
      </div>
      <a-alert
        v-if="error"
        class="strategy-context-alert"
        type="warning"
        show-icon
        :message="error"
      >
        <template #description>
          <span>{{ guidance }}</span>
        </template>
      </a-alert>
      <p v-else-if="!loaded" class="strategy-context-hint">正在读取望月配置和最新快照……</p>
      <p v-else class="strategy-context-hint">UID 与快照选择会保存在当前浏览器，下次打开策略工作台可继续使用。</p>
    </div>
  </section>
</template>

<script setup>
// 上下文栏只负责数据源选择和快照读取，不修改米游社角色面板的状态。
import { computed, onMounted, ref, watch } from 'vue'
import { apiMethods } from '@/utils/api'

const props = defineProps({
  // 工作台顶栏使用紧凑模式，独立使用场景继续显示完整上下文卡片。
  compact: { type: Boolean, default: false },
  // 米游社状态由父页面传入，保证原角色面板仍是唯一缓存来源。
  mysRecords: { type: Array, default: () => [] },
  mysLoaded: { type: Boolean, default: false },
  mysLoading: { type: Boolean, default: false },
  mysError: { type: String, default: '' },
  mysUid: { type: [String, Number], default: '' },
})
const emit = defineEmits(['update:context', 'read-cache', 'go-panel'])

const DATA_SOURCE_KEY = 'abgi.strategy.dataSource'
const MOONGAZER_UID_KEY = 'abgi.strategy.moongazerUid'
const readStorage = (key, fallback = '') => {
  try { return localStorage.getItem(key) || fallback } catch { return fallback }
}
const writeStorage = (key, value) => {
  try {
    if (value) localStorage.setItem(key, String(value))
    else localStorage.removeItem(key)
  } catch { /* 浏览器禁用存储时保留当前页面状态。 */ }
}

const dataSource = ref(readStorage(DATA_SOURCE_KEY, 'mys') === 'moongazer' ? 'moongazer' : 'mys')
const compactDetailsOpen = ref(false)
const moongazerUid = ref(readStorage(MOONGAZER_UID_KEY))
const records = ref([])
const uidOptions = ref([])
const loaded = ref(false)
const loading = ref(false)
const error = ref('')
let requestSequence = 0

// 兼容接口在不同后端版本中使用的 data、records、avatars 和 characters 包装。
const unwrap = (response) => {
  if (response?.status === 'error') throw new Error(response.message || response.error || '读取望月策略面板失败')
  return response?.data && typeof response.data === 'object' ? response.data : response || {}
}
const recordName = (record) => String(
  record?.name || record?.characterName || record?.character_name || record?.base?.name || record?.character?.name || '',
).trim()
const recordUid = (record) => String(record?.uid || record?.game_uid || record?.gameUid || record?.account?.uid || '').trim()
const toRecords = (value) => {
  if (Array.isArray(value)) return value
  if (Array.isArray(value?.records)) return value.records
  if (Array.isArray(value?.avatars)) return value.avatars
  if (Array.isArray(value?.characters)) return value.characters
  if (Array.isArray(value?.roles)) return value.roles
  return []
}
const makeUidOptions = (value, list) => {
  const source = Array.isArray(value?.uids) ? value.uids : Array.isArray(value?.accounts) ? value.accounts : []
  const values = source.map((item) => typeof item === 'object' ? item.uid || item.game_uid || item.id : item)
  list.forEach((item) => { const uid = recordUid(item); if (uid) values.push(uid) })
  return [...new Set(values.map((item) => String(item || '').trim()).filter(Boolean))]
    .map((uid) => ({ value: uid, label: `UID ${uid}` }))
}
const selectedRecords = (value, list, uid) => {
  const grouped = value?.recordsByUid || value?.charactersByUid || value?.avatarsByUid
  if (grouped && uid && Array.isArray(grouped[uid])) return grouped[uid]
  const filtered = uid ? list.filter((item) => !recordUid(item) || recordUid(item) === String(uid)) : list
  return filtered.filter((item) => recordName(item) || item?.base || item?.build)
}

const guidance = computed(() => {
  const message = String(error.value || '')
  if (/配置|目录|数据库|项目路径|未找到|not found|未设置/iu.test(message)) return '请先前往望月页面配置项目目录，并在望月客户端完成一次同步。'
  return '请确认望月已完成同步，稍后重试；策略编辑内容不会因此丢失。'
})
const effectiveRecords = computed(() => dataSource.value === 'mys' ? props.mysRecords : records.value)
const effectiveLoaded = computed(() => dataSource.value === 'mys' ? props.mysLoaded : loaded.value)
const effectiveLoading = computed(() => dataSource.value === 'mys' ? props.mysLoading : loading.value)
const effectiveError = computed(() => dataSource.value === 'mys' ? props.mysError : error.value)

// 父页面只接收一个统一上下文，编辑器不需要知道另一种数据源的内部请求状态。
const emitContext = () => emit('update:context', {
  dataSource: dataSource.value,
  moongazerUid: moongazerUid.value,
  records: effectiveRecords.value,
  loaded: effectiveLoaded.value,
  loading: effectiveLoading.value,
  error: effectiveError.value,
})

const loadPanel = async (uid = '') => {
  const request = ++requestSequence
  loading.value = true
  error.value = ''
  try {
    const value = unwrap(await apiMethods.getMoongazerStrategyPanel(uid || undefined))
    if (request !== requestSequence) return
    const list = toRecords(value)
    const options = makeUidOptions(value, list)
    uidOptions.value = options
    const requestedUid = String(value?.selectedUid || uid || moongazerUid.value || value?.uid || value?.game_uid || options[0]?.value || '').trim()
    moongazerUid.value = requestedUid
    writeStorage(MOONGAZER_UID_KEY, requestedUid)
    if (value?.configured === false) {
      loaded.value = false
      records.value = []
      error.value = '尚未配置望月项目目录或暂无角色快照'
      return
    }
    records.value = selectedRecords(value, list, requestedUid)
    loaded.value = true
  } catch (cause) {
    if (request !== requestSequence) return
    loaded.value = false
    records.value = []
    error.value = cause?.message || cause?.error || '读取望月策略面板失败'
  } finally {
    if (request === requestSequence) loading.value = false
  }
}
const selectUid = (uid) => {
  moongazerUid.value = String(uid || '')
  writeStorage(MOONGAZER_UID_KEY, moongazerUid.value)
  loadPanel(moongazerUid.value)
}

watch(dataSource, (value) => {
  writeStorage(DATA_SOURCE_KEY, value)
  if (value === 'moongazer' && !loaded.value && !loading.value) loadPanel(moongazerUid.value)
  emitContext()
})
watch([() => props.mysRecords, () => props.mysLoaded, () => props.mysLoading, () => props.mysError, moongazerUid, records, loaded, loading, error], emitContext, { deep: true })

onMounted(() => {
  emitContext()
  if (dataSource.value === 'moongazer') loadPanel(moongazerUid.value)
})
</script>

<style scoped>
/* 上下文栏沿用工作台的粉紫色卡片，重点突出来源和当前有效角色数。 */
.strategy-context-bar { margin-bottom: 16px; padding: 16px 18px; border: 1px solid #eadfec; border-radius: 16px; background: linear-gradient(135deg, #fffaff, #f9f3fb); color: #3f3349; box-shadow: 0 5px 18px #49335508; }
.strategy-context-bar--compact { display: grid; gap: 8px; margin: 0; padding: 5px 8px; border-radius: 999px; box-shadow: none; }
.strategy-context-compact-main, .strategy-context-compact-summary, .strategy-context-compact-details { display: flex; align-items: center; gap: 8px; min-width: 0; }
.strategy-context-compact-main { justify-content: center; }
.strategy-context-compact-main :deep(.ant-radio-button-wrapper) { min-height: 25px; padding: 2px 9px; color: #6f6478; font-size: 12px; line-height: 20px; }
.strategy-context-compact-main :deep(.ant-radio-button-wrapper-checked) { color: #fff; background: #704c79; border-color: #704c79; }
.strategy-context-compact-divider { width: 1px; height: 18px; background: #decde1; }
.strategy-context-compact-summary { overflow: hidden; white-space: nowrap; }
.strategy-context-compact-summary strong { overflow: hidden; color: #493d52; font-size: 12px; text-overflow: ellipsis; }
.strategy-context-compact-summary span, .strategy-context-compact-details > span { color: #6f6478; font-size: 12px; }
.strategy-context-compact-uid { width: 118px; }
.strategy-context-compact-details { flex-wrap: wrap; justify-content: center; padding: 5px 8px 1px; border-top: 1px solid #eadfec; }
.strategy-context-compact-error { color: #a83e4b !important; }
.strategy-context-heading, .strategy-context-content, .strategy-context-moongazer-row, .strategy-context-summary, .strategy-context-actions { display: flex; align-items: center; gap: 12px; }
.strategy-context-heading { justify-content: space-between; flex-wrap: wrap; }
.strategy-context-eyebrow { color: #704c79; font-size: 11px; font-weight: 700; letter-spacing: 1.8px; }
.strategy-context-heading h2 { margin: 3px 0; font-size: 16px; }.strategy-context-heading p, .strategy-context-hint { margin: 0; color: #6f6478; font-size: 12px; line-height: 1.6; }
.strategy-context-content { min-height: 35px; margin-top: 13px; flex-wrap: wrap; }.strategy-context-moongazer-row { justify-content: space-between; width: 100%; flex-wrap: wrap; }.strategy-context-summary { flex-wrap: wrap; font-size: 12px; }.strategy-context-summary > span:not(.strategy-context-dot) { color: #6f6478; }.strategy-context-dot { width: 8px; height: 8px; flex: 0 0 auto; border-radius: 50%; background: #704c79; box-shadow: 0 0 0 4px #eadbf0; }.strategy-context-dot--moongazer { background: #8b5a72; box-shadow: 0 0 0 4px #f2dce8; }
.strategy-context-actions { margin-left: auto; flex-wrap: wrap; }.strategy-context-uid { min-width: 145px; }.strategy-context-alert { width: 100%; margin-top: 4px; }.strategy-context-hint { flex: 1 1 100%; }
.strategy-context-actions :deep(.ant-btn:focus-visible), .strategy-context-heading :deep(.ant-radio-button-wrapper:focus-visible), .strategy-context-uid:focus-visible { outline: 2px solid #704c79; outline-offset: 2px; }
@media (max-width: 650px) { .strategy-context-heading, .strategy-context-content { align-items: flex-start; }.strategy-context-actions { margin-left: 0; }.strategy-context-heading :deep(.ant-radio-group) { width: 100%; }.strategy-context-heading :deep(.ant-radio-button-wrapper) { width: 50%; text-align: center; } }
</style>

<style>
/* 深色主题沿用工作台现有变量，避免上下文栏破坏玻璃面板层次。 */
html[data-theme="dark"] .strategy-context-bar {
  --abgi-surface: #252b38;
  --abgi-surface-2: #2d3444;
  --abgi-field: #353d50;
  --abgi-accent: #7aa2f7;
  --abgi-accent-text: #edf1f7;
  --abgi-text: #edf1f7;
  --abgi-text-secondary: #b8c0d4;
  --abgi-border: rgba(226, 232, 240, 0.14);
  --abgi-field-border: rgba(226, 232, 240, 0.2);
  --abgi-separator: rgba(226, 232, 240, 0.1);
  background: var(--abgi-surface) !important; border-color: var(--abgi-border) !important; color: var(--abgi-text) !important; box-shadow: none !important;
}
html[data-theme="dark"] .strategy-context-heading p, html[data-theme="dark"] .strategy-context-hint, html[data-theme="dark"] .strategy-context-summary > span:not(.strategy-context-dot) { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .strategy-context-eyebrow { color: var(--abgi-accent-text) !important; }
html[data-theme="dark"] .strategy-context-actions .ant-btn:focus-visible, html[data-theme="dark"] .strategy-context-heading .ant-radio-button-wrapper:focus-visible { outline-color: var(--abgi-accent-text) !important; }
html[data-theme="dark"] .strategy-context-compact-main .ant-radio-button-wrapper { color: var(--abgi-text-secondary) !important; background: var(--abgi-surface-2) !important; border-color: var(--abgi-border) !important; }
html[data-theme="dark"] .strategy-context-compact-main .ant-radio-button-wrapper-checked { color: var(--abgi-text) !important; background: var(--abgi-accent) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .strategy-context-compact-summary strong { color: var(--abgi-text) !important; }
html[data-theme="dark"] .strategy-context-compact-summary span, html[data-theme="dark"] .strategy-context-compact-details > span { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .strategy-context-compact-divider, html[data-theme="dark"] .strategy-context-compact-details { border-color: var(--abgi-separator) !important; background: transparent !important; }
html[data-theme="dark"] .strategy-context-bar .ant-select-selector { color: var(--abgi-text) !important; background: var(--abgi-field) !important; border-color: var(--abgi-field-border) !important; }
</style>
