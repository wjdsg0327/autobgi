<template>
  <!-- 弹层专属根类直接挂在 Teleport 外壳，不依赖 Other 页面的作用域。 -->
  <a-modal
    :open="open"
    title="💰 锄地收益分析"
    width="min(1440px, calc(100vw - 48px))"
    wrap-class-name="hoeing-morale-modal"
    :footer="null"
    :mask-closable="false"
    @cancel="emit('update:open', false)"
  >
    <div class="hma-content">
      <!-- 角色来自现有账户列表接口，完整身份同时包含账户、UID 与区服。 -->
      <header class="hma-toolbar">
        <div class="hma-role-field">
          <label for="hoeing-morale-role">原神角色</label>
          <a-select
            id="hoeing-morale-role"
            v-model:value="selectionKey"
            :options="roleOptions"
            :loading="rolesLoading"
            :disabled="rolesLoading || !roleOptions.length"
            :virtual="false"
            :get-popup-container="node => node.parentNode"
            popup-class-name="hma-role-popup"
            show-search
            option-filter-prop="label"
            placeholder="选择角色 / UID / 账户"
          />
        </div>
        <button class="hma-button hma-primary" type="button" :disabled="loading || rolesLoading" @click="refresh">
          {{ loading || rolesLoading ? '加载中…' : '↻ 刷新' }}
        </button>
        <button class="hma-button" type="button" @click="navigate('/MysAccounts')">账户管理</button>
      </header>
      <div class="hma-context">
        <strong>{{ groupName }}</strong><span :title="file">日志：{{ file }}</span>
        <span>推断日期：{{ inferredDates }}</span>
        <span v-if="refreshDates.length">刷新日：{{ refreshDates.join('、') }}</span>
        <span>游戏日口径：每日 04:00 至次日 04:00；路线结束缓冲 3 秒。</span>
      </div>

      <!-- 日期未知与后端全局告警独立展示，不依赖路线筛选或同步提示。 -->
      <div v-if="analysis?.analysisStatus === 'date_unknown'" class="hma-notice" role="alert">
        <div><strong>日志日期无法确认</strong><p>无法确认路线时间和刷新日，当前结果不作漏怪判断。</p></div>
      </div>
      <div v-if="analysisWarnings.length" class="hma-notice" role="alert">
        <div><strong>分析提示</strong><p v-for="(warning, index) in analysisWarnings" :key="index">{{ warning }}</p></div>
      </div>

      <!-- 同步提示只提供台账入口，本弹窗不创建或运行同步任务。 -->
      <div v-if="syncNotice" class="hma-notice" role="alert">
        <div><strong>⚠ {{ syncStatusLabel }}</strong><p>{{ syncNotice }}</p></div>
        <button class="hma-button" type="button" @click="navigate('/Morale')">前往摩拉台账手动同步</button>
      </div>
      <div v-if="rolesError" class="hma-notice hma-error" role="alert">
        <span>{{ rolesError }}</span><button class="hma-button" type="button" @click="loadRoles">重试角色列表</button>
      </div>

      <!-- 加载、错误、无角色和正常结果互斥，切换角色不会残留上一角色收益。 -->
      <div v-if="loading || rolesLoading" class="hma-state" role="status" aria-live="polite">
        <a-spin /><span>{{ rolesLoading ? '正在读取可用角色…' : '正在对比路线基准与已同步明细…' }}</span>
      </div>
      <div v-else-if="error" class="hma-state hma-error" role="alert">
        <strong>收益分析加载失败</strong><span>{{ error }}</span>
        <button class="hma-button" type="button" @click="loadAnalysis">重新加载</button>
      </div>
      <div v-else-if="!selectedRole" class="hma-state">
        <strong>暂无可用原神角色</strong><span>请到账户管理添加账户或刷新角色列表，再返回重试。</span>
      </div>
      <template v-else-if="analysis">
        <!-- 总览始终使用完整结果，不随下方筛选改变；缺失统计不展示为零。 -->
        <section class="hma-kpis" aria-label="锄地收益总览">
          <article v-for="item in kpis" :key="item.label" class="hma-kpi" :class="{ 'hma-kpi-warning': item.warning }">
            <span>{{ item.label }}</span><strong>{{ formatNumber(item.value) }}</strong><small>{{ item.note }}</small>
          </article>
        </section>
        <nav class="hma-filters" aria-label="筛选路线">
          <button v-for="item in filters" :key="item.value" type="button" class="hma-button"
            :class="{ 'hma-active': filter === item.value }" :aria-pressed="filter === item.value" @click="filter = item.value">
            {{ item.label }} <span>{{ filterCount(item.value) }}</span>
          </button>
        </nav>

        <!-- 各次执行分别展示，重复路线不会跨分段合并。 -->
        <section v-for="execution in visibleExecutions" :key="execution.key" class="hma-execution">
          <header class="hma-execution-header">
            <h3>第 {{ execution.index + 1 }} 次执行</h3>
            <span>{{ execution.start }} → {{ execution.end }}</span>
            <span>{{ execution.routes.length }} / {{ execution.total }} 条路线</span>
          </header>
          <div class="hma-routes">
            <article v-for="route in execution.routes" :key="route.key" class="hma-route">
              <div class="hma-route-heading">
                <h4>{{ route.name }}</h4>
                <span class="hma-status" :class="`hma-status-${route.status}`">{{ statusLabels[route.status] || '状态未知' }}</span>
              </div>
              <!-- 路线窗口及刷新日完全采用后端重建结果。 -->
              <div class="hma-route-time">
                {{ route.start }} → {{ route.end }}
                <template v-if="route.refreshDates.length"> · 刷新日：{{ route.refreshDates.join('、') }}</template>
              </div>
              <div class="hma-route-stats">
                <div><span>小怪 · 预期 / 实际</span><strong>{{ formatNumber(route.expectedSmall) }} / {{ formatNumber(route.actualSmall) }}</strong></div>
                <div><span>精英 · 预期 / 实际</span><strong>{{ formatNumber(route.expectedElite) }} / {{ formatNumber(route.actualElite) }}</strong></div>
                <div><span>摩拉 · 预期 / 实际</span><strong>{{ formatNumber(route.expectedMora) }} / {{ formatNumber(route.actualMora) }}</strong></div>
                <div><span>摩拉差额 · 实际 − 预期</span><strong :class="{ 'hma-negative': route.delta < 0 }">{{ formatSigned(route.delta) }}</strong></div>
              </div>
              <!-- 总记录数与缺口直接读取计数字段，不再从摩拉金额推算怪物数量。 -->
              <p class="hma-route-note">
                有效怪物摩拉记录：{{ formatNumber(route.actualTotal) }} 条
                <template v-if="route.comparable"> · 小怪缺口 {{ formatNumber(route.missingSmall) }} / 精英缺口 {{ formatNumber(route.missingElite) }} 只</template>
              </p>
              <div v-if="route.hasLegendary" class="hma-legendary">
                ✦ 含 3000 摩拉传奇 · 预期 {{ formatNumber(route.expectedLegendary) }} / 实际 {{ formatNumber(route.actualLegendary) }}
                <strong v-if="route.missingLegendary > 0"> · 缺口 {{ formatNumber(route.missingLegendary) }} 只</strong>
              </div>
              <p v-for="(note, index) in route.notes" :key="index" class="hma-route-note">{{ note }}</p>
            </article>
          </div>
        </section>
        <div v-if="!visibleExecutions.length" class="hma-state">
          <strong>{{ allRoutes.length ? '当前筛选下没有路线' : '暂无路线执行明细' }}</strong>
          <span>{{ allRoutes.length ? '可切换筛选查看其他路线。' : '该日志配置组没有可展示的路线记录。' }}</span>
          <button v-if="filter !== 'all'" type="button" class="hma-button" @click="filter = 'all'">清除筛选</button>
        </div>
      </template>
`
    </div>
  </a-modal>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import api, { apiMethods } from '@/utils/api'
import { maskRoleMessage, maskRoleUID } from '@/utils/mysPrivacy'
import { mysSelectionKey, mysSelectionStorageKey } from '@/utils/mysAccountSelection'

// 文件、组名由调用方快照传入，角色由本弹窗从现有账户接口中选择。
const props = defineProps({
  open: { type: Boolean, default: false },
  file: { type: String, required: true },
  groupName: { type: String, required: true }
})
const emit = defineEmits(['update:open'])
const router = useRouter()
const roleOptions = ref([])
const selectionKey = ref(undefined)
const rolesLoading = ref(false)
const rolesError = ref('')
const loading = ref(false)
const error = ref('')
const analysis = ref(null)
const filter = ref('all')
let roleSequence = 0
let analysisSequence = 0
let controller = null
let disposed = false
const selectedRole = computed(() => roleOptions.value.find(item => item.value === selectionKey.value)?.selection || null)
// 展示状态与后端目录状态、收益判定分离，歧义和未收录不显示为完整路线。
const statusLabels = {
  complete: '完整', possible_miss: '疑似漏怪', ambiguous: '匹配歧义',
  insufficient_data: '数据不足', not_applicable: '不适用', unrecorded: '非锄地/未收录'
}
const filters = [
  { value: 'all', label: '全部' }, { value: 'miss', label: '仅看漏怪' },
  { value: 'elite', label: '仅看漏精英' }, { value: 'legendary', label: '含 3000 传奇' },
  { value: 'unrecorded', label: '未收录' }
]

// 数值缺失保留未知态；空字符串、布尔值不能充当数值。
function numeric(value) {
  return (typeof value === 'number' || (typeof value === 'string' && value.trim())) && Number.isFinite(Number(value)) ? Number(value) : null
}
function formatNumber(value) {
  return value === null || value === undefined ? '—' : Number(value).toLocaleString('zh-CN')
}
function formatSigned(value) {
  return value === null ? '—' : `${value > 0 ? '+' : ''}${formatNumber(value)}`
}
function text(value) {
  return typeof value === 'string' || typeof value === 'number' ? String(value) : ''
}
function time(source, side) {
  return text(source?.[`${side}Time`]) || '时间未知'
}
function messages(value) {
  if (Array.isArray(value)) return value.flatMap(messages)
  return typeof value === 'string' && value.trim() ? [value] : []
}

// 原样保留目录状态和收益判定，仅为展示生成统一状态；日期未知时不将目录匹配误判为收益完整。
function routeStatus(catalogStatus, judgement) {
  if (['non_hoe_route', 'not_recorded'].includes(catalogStatus)) return 'unrecorded'
  if (catalogStatus === 'ambiguous' || judgement === 'ambiguous') return 'ambiguous'
  if (judgement === 'not_applicable') return 'not_applicable'
  if (analysis.value?.analysisStatus === 'date_unknown' || judgement === 'insufficient_data') return 'insufficient_data'
  if (catalogStatus === 'matched') {
    if (['match', 'complete'].includes(judgement)) return 'complete'
    if (['miss', 'possible_miss'].includes(judgement)) return 'possible_miss'
  }
  return 'insufficient_data'
}

// 严格读取 RouteAnalysis、RouteWindow 及三个计数结构，不再猜测旧字段或自行推导缺口。
function normalizeRoute(source, index) {
  const route = source || {}
  const catalogStatus = text(route.catalogStatus)
  const judgement = text(route.judgement)
  const status = routeStatus(catalogStatus, judgement)
  const unrecorded = ['non_hoe_route', 'not_recorded'].includes(catalogStatus)
  const comparable = catalogStatus === 'matched' && ['complete', 'possible_miss'].includes(status)
  const result = {
    key: index, catalogStatus, judgement, status, unrecorded, comparable,
    name: text(route.routeName || route.routeLogName) || '未命名路线',
    start: text(route.window?.start) || '时间未知', end: text(route.window?.end) || '时间未知',
    refreshDates: messages(route.window?.refreshDates),
    expectedMora: numeric(route.expectedMora), actualMora: numeric(route.actualMora),
    actualTotal: numeric(route.actualCounts?.total)
  }
  for (const [suffix, field] of [['Small', 'small'], ['Elite', 'elite'], ['Legendary', 'legendary3000']]) {
    result[`expected${suffix}`] = numeric(route.expectedCounts?.[field])
    result[`actual${suffix}`] = numeric(route.actualCounts?.[field])
    result[`missing${suffix}`] = comparable ? numeric(route.missingCounts?.[field === 'legendary3000' ? 'legendary3000Gap' : field]) : null
  }
  result.delta = comparable && result.actualMora !== null && result.expectedMora !== null ? result.actualMora - result.expectedMora : null
  result.hasLegendary = result.expectedLegendary > 0 || result.actualLegendary > 0 || result.missingLegendary > 0
  result.notes = [...new Set([
    ...(catalogStatus === 'not_recorded' ? ['未收录：日志没有有效路线标识，不参与漏怪判断。'] : []),
    ...(catalogStatus === 'non_hoe_route' ? ['非锄地/未收录：未匹配锄地路线库，不适用漏怪分析。'] : []),
    ...(status === 'ambiguous' ? ['匹配存在歧义：可能对应多条路线，请人工核对。'] : []),
    ...(status === 'insufficient_data' ? ['数据不足：请核对所选角色、同步覆盖范围与路线时间。'] : []),
    ...(status === 'not_applicable' ? ['此路线不适用收益对比，请参考下方原因。'] : []),
    ...messages(route.warnings)
  ])]
  return result
}

// 保留 executions 的分段顺序，行键以分段内序号区分同名重复执行。
const executions = computed(() => (Array.isArray(analysis.value?.executions) ? analysis.value.executions : []).map((item, index) => ({
  key: index, index, start: time(item, 'start'), end: time(item, 'end'),
  routes: (Array.isArray(item?.routes) ? item.routes : []).map(normalizeRoute)
})))
const allRoutes = computed(() => executions.value.flatMap(item => item.routes))
function matches(route, value) {
  if (value === 'miss') return route.comparable && (route.status === 'possible_miss' || route.missingSmall > 0 || route.missingElite > 0 || route.missingLegendary > 0)
  if (value === 'elite') return route.comparable && (route.missingElite > 0 || route.missingLegendary > 0)
  if (value === 'legendary') return route.hasLegendary
  if (value === 'unrecorded') return route.unrecorded
  return true
}
function filterCount(value) {
  return allRoutes.value.filter(route => matches(route, value)).length
}
const visibleExecutions = computed(() => executions.value.map(item => ({
  ...item, total: item.routes.length, routes: item.routes.filter(route => matches(route, filter.value))
})).filter(item => item.routes.length))

// 汇总严格采用后端 Summary，不受路线筛选影响，也不从路线列表重新累加。
const kpis = computed(() => {
  const summary = analysis.value?.summary || {}
  const expected = numeric(summary.expectedMora)
  const actual = numeric(summary.actualMora)
  const missed = numeric(summary.missRoutes)
  const elite = numeric(summary.missingElite)
  const small = numeric(summary.missingSmall)
  const expectedLegendary = numeric(summary.expectedLegendary3000)
  const actualLegendary = numeric(summary.actualLegendary3000)
  const unrecorded = numeric(summary.nonHoeRoutes)
  const ambiguous = numeric(summary.ambiguousRoutes)
  return [
    { label: '预期摩拉', value: expected, note: '来自已收录路线基准' },
    { label: '实际摩拉', value: actual, note: '所选角色已同步收益' },
    { label: '漏怪路线数', value: missed, note: '疑似缺口，需人工核对', warning: missed > 0 },
    { label: '漏精英数', value: elite, note: '精英统计包含 3000 传奇', warning: elite > 0 },
    { label: '漏小怪数', value: small, note: '仅统计可比较路线', warning: small > 0 },
    { label: '3000 传奇实际数', value: actualLegendary, note: `预期 ${formatNumber(expectedLegendary)} 只（已计入精英）`, warning: actualLegendary !== null && expectedLegendary !== null && actualLegendary < expectedLegendary },
    { label: '非锄地/未收录路线数', value: unrecorded, note: '不据此判断漏怪', warning: unrecorded > 0 },
    { label: '匹配歧义路线数', value: ambiguous, note: '多个候选，需人工核对', warning: ambiguous > 0 }
  ]
})

// 日期优先使用后端日志日期，并聚合路线窗口触及的刷新日，不以浏览器日期或旧字段猜测。
const refreshDates = computed(() => [...new Set(allRoutes.value.flatMap(route => route.refreshDates))].sort())
const inferredDates = computed(() => {
  const data = analysis.value
  if (data?.analysisStatus === 'date_unknown') return '日志日期无法确认'
  return text(data?.logDate) || refreshDates.value.join('、') || '待接口返回'
})
// 全局告警保持服务端顺序，路线过滤不会将其隐藏。
const analysisWarnings = computed(() => messages(analysis.value?.warnings))
// 同步状态严格遵循后端四种枚举，说明为空时仍保留可见提示。
const syncNotice = computed(() => {
  const sync = analysis.value?.sync
  return ['missing', 'stale', 'insufficient_data', 'unknown'].includes(sync?.status)
    ? messages(sync.message).join('；') || '请检查所选角色的摩拉同步水位及明细覆盖范围。' : ''
})
const syncStatusLabel = computed(() => ({
  missing: '尚未同步收益明细', stale: '同步数据可能已过期', insufficient_data: '同步数据不足', unknown: '同步状态未知'
}[analysis.value?.sync?.status] || '请检查收益同步状态'))

// 导航前关闭弹窗，让账户管理和摩拉台账使用各自已有的同步流程。
function navigate(path) {
  emit('update:open', false)
  router.push(path)
}
function invalidateAnalysis() {
  analysisSequence++
  controller?.abort()
  controller = null
  loading.value = false
  analysis.value = null
  error.value = ''
}

// 使用请求序号与取消信号双重隔离快速切换、关闭、卸载后的迟到响应。
async function loadAnalysis() {
  invalidateAnalysis()
  const role = selectedRole.value
  if (!props.open || !props.file || !props.groupName || !role || rolesLoading.value) return
  const request = analysisSequence
  const currentController = new AbortController()
  controller = currentController
  loading.value = true
  try {
    const response = await api.get('/api/autoHoeingOneDragon/groupMoraleAnalysis', {
      params: { file: props.file, groupName: props.groupName, uid: role.uid, account_id: role.accountId, refresh_hour: 4, endBufferSeconds: 3 },
      signal: currentController.signal
    })
    if (disposed || request !== analysisSequence || !props.open) return
    if (response?.success === false || response?.error) throw new Error(response.error || response.message || '分析请求失败')
    const payload = response?.data ?? response
    if (!payload || typeof payload !== 'object' || !Array.isArray(payload.executions)) throw new Error('接口未返回有效的 executions 分段数据，请确认后端接口版本。')
    analysis.value = payload
  } catch (cause) {
    if (disposed || request !== analysisSequence || currentController.signal.aborted) return
    error.value = maskRoleMessage(cause?.statusCode === 404 ? '当前服务尚未提供锄地收益分析接口，请更新服务后重试。' : cause?.error || cause?.message || '请求失败，请稍后重试。', role.uid)
  } finally {
    if (!disposed && request === analysisSequence) {
      loading.value = false
      controller = null
    }
  }
}

// 复用已有角色接口与共享选择记忆；记忆失效时回退第一个完整可用身份。
async function loadRoles() {
  const request = ++roleSequence
  invalidateAnalysis()
  rolesLoading.value = true
  rolesError.value = ''
  try {
    const response = await apiMethods.getMysAccounts()
    if (disposed || request !== roleSequence || !props.open) return
    if (response?.success === false || response?.error) throw new Error(response.error || response.message || '读取角色失败')
    const options = new Map()
    for (const account of Array.isArray(response?.accounts) ? response.accounts : []) {
      for (const role of Array.isArray(account?.roles) ? account.roles : []) {
        const selection = { accountId: String(account.id ?? '').trim(), uid: String(role?.uid ?? '').trim(), region: String(role?.region ?? '').trim() }
        const key = mysSelectionKey(selection)
        if (!key || options.has(key)) continue
        options.set(key, { value: key, selection, label: `${role.nickname || '旅行者'} · ${maskRoleUID(selection.uid)} · ${role.regionName || selection.region} · ${account.name || '未命名账户'}` })
      }
    }
    roleOptions.value = [...options.values()]
    let remembered = ''
    try {
      remembered = mysSelectionKey(JSON.parse(localStorage.getItem(mysSelectionStorageKey) || 'null'))
    } catch {
      // 存储损坏或禁用时仍可默认选中第一个可用角色。
    }
    selectionKey.value = options.has(selectionKey.value) ? selectionKey.value : options.has(remembered) ? remembered : roleOptions.value[0]?.value
  } catch (cause) {
    if (disposed || request !== roleSequence || !props.open) return
    roleOptions.value = []
    selectionKey.value = undefined
    rolesError.value = cause?.error || cause?.message || '角色列表读取失败，请重试。'
  } finally {
    if (!disposed && request === roleSequence) {
      rolesLoading.value = false
      if (props.open) loadAnalysis()
    }
  }
}
function refresh() {
  if (selectedRole.value) loadAnalysis()
  else loadRoles()
}

// 同步监听身份变化，立即清空旧结果；加载角色阶段结束后统一发起首次查询。
watch(selectionKey, () => {
  filter.value = 'all'
  // 与台账共用当前身份记忆，前往手动同步时不会意外切回另一角色。
  if (selectedRole.value) {
    try {
      localStorage.setItem(mysSelectionStorageKey, JSON.stringify(selectedRole.value))
    } catch {
      // 无痕或禁用存储时，当前弹窗仍可正常查询，不阻断用户操作。
    }
  }
  if (!rolesLoading.value) loadAnalysis()
}, { flush: 'sync' })
watch(() => [props.open, props.file, props.groupName], () => {
  invalidateAnalysis()
  filter.value = 'all'
  if (!props.open) {
    roleSequence++
    rolesLoading.value = false
  } else loadRoles()
}, { immediate: true })
onBeforeUnmount(() => {
  disposed = true
  roleSequence++
  invalidateAnalysis()
})
</script>

<style>
/* 专属弹层根节点承载浅色变量，挂载到 body 后仍保留完整的主题上下文。 */
.hoeing-morale-modal {
  --hma-bg: #fffafd;
  --hma-surface: #ffffff;
  --hma-field: #fff5f9;
  --hma-text: #36222c;
  --hma-muted: #806575;
  --hma-border: #eadde5;
  --hma-accent: #b9386b;
  --hma-accent-bg: #ffedf4;
  --hma-warning: #895800;
  --hma-warning-bg: #fff6dd;
  --hma-danger: #b8273d;
  --hma-success: #247548;
  --hma-success-bg: #eaf7ef;
  color: var(--hma-text);
}
/* 深色值直接从全局主题映射，不继承 .other-page 的局部自定义属性。 */
html[data-theme="dark"] .hoeing-morale-modal {
  --hma-bg: var(--abgi-surface-solid, #0f1724);
  --hma-surface: var(--abgi-surface-2, #1b2739);
  --hma-field: var(--abgi-field, #111c2e);
  --hma-text: var(--abgi-text, #e5e7eb);
  --hma-muted: var(--abgi-text-secondary, #a5b0c2);
  --hma-border: var(--abgi-border, #334155);
  --hma-accent: var(--abgi-accent-text, #93c5fd);
  --hma-accent-bg: var(--abgi-accent-soft, #203756);
  --hma-warning: var(--abgi-warning, #fbbf24);
  --hma-warning-bg: #332d1c;
  --hma-danger: var(--abgi-danger, #f87171);
  --hma-success: var(--abgi-success, #4ade80);
  --hma-success-bg: #16372b;
  color-scheme: dark;
}
/* Ant 弹窗内部也由专属根类覆盖，避免标题、关闭按钮和容器沿用浅色默认值。 */
.hoeing-morale-modal .ant-modal { top: 32px; padding-bottom: 32px; max-width: none; }
.hoeing-morale-modal .ant-modal-content { background: var(--hma-bg); color: var(--hma-text); border: 1px solid var(--hma-border); border-radius: 20px; }
.hoeing-morale-modal .ant-modal-header { background: transparent; margin-bottom: 20px; padding-right: 28px; }
.hoeing-morale-modal :is(.ant-modal-title, .ant-modal-close) { color: var(--hma-text); }
.hoeing-morale-modal .ant-modal-close:hover { color: var(--hma-accent); background: var(--hma-accent-bg); }
.hoeing-morale-modal .hma-content { display: grid; gap: 18px; min-width: 0; font-size: 14px; line-height: 1.65; }
.hoeing-morale-modal .hma-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.hoeing-morale-modal .hma-role-field { display: flex; flex: 1 1 420px; gap: 12px; align-items: center; min-width: 0; }
.hoeing-morale-modal .hma-role-field label { flex-shrink: 0; font-weight: 600; }
.hoeing-morale-modal .hma-role-field .ant-select { flex: 1; min-width: 0; }
.hoeing-morale-modal .hma-role-field .ant-select-selector { background: var(--hma-field) !important; color: var(--hma-text) !important; border-color: var(--hma-border) !important; }
.hoeing-morale-modal :is(.ant-select-arrow, .ant-select-selection-placeholder) { color: var(--hma-muted); }
.hoeing-morale-modal .hma-role-popup { background: var(--hma-surface); border: 1px solid var(--hma-border); }
.hoeing-morale-modal .hma-role-popup .ant-select-item { color: var(--hma-text); }
.hoeing-morale-modal .hma-role-popup .ant-select-item-option-content { white-space: normal; overflow-wrap: anywhere; }
.hoeing-morale-modal .hma-role-popup :is(.ant-select-item-option-active, .ant-select-item-option-selected) { background: var(--hma-accent-bg); color: var(--hma-accent); }
.hoeing-morale-modal .hma-button { cursor: pointer; padding: 7px 13px; min-height: 36px; border: 1px solid var(--hma-border); border-radius: 9px; background: var(--hma-surface); color: var(--hma-text); font: inherit; line-height: 1.5; }
.hoeing-morale-modal .hma-button:hover:not(:disabled) { border-color: var(--hma-accent); color: var(--hma-accent); }
.hoeing-morale-modal .hma-button:focus-visible { outline: 2px solid var(--hma-accent); outline-offset: 2px; }
.hoeing-morale-modal .hma-button:disabled { cursor: not-allowed; opacity: .55; }
.hoeing-morale-modal :is(.hma-primary, .hma-active) { background: var(--hma-accent-bg); color: var(--hma-accent); border-color: var(--hma-accent); }
.hoeing-morale-modal .hma-context { display: flex; flex-wrap: wrap; column-gap: 20px; row-gap: 4px; color: var(--hma-muted); font-size: 12px; overflow-wrap: anywhere; }
.hoeing-morale-modal .hma-context strong { color: var(--hma-text); }
.hoeing-morale-modal .hma-notice { display: flex; justify-content: space-between; align-items: center; gap: 16px; padding: 14px 16px; border: 1px solid var(--hma-warning); border-radius: 12px; color: var(--hma-warning); background: var(--hma-warning-bg); }
.hoeing-morale-modal .hma-notice p { margin: 4px 0 0; overflow-wrap: anywhere; }
.hoeing-morale-modal .hma-notice button { flex-shrink: 0; }
.hoeing-morale-modal .hma-error { color: var(--hma-danger); }
.hoeing-morale-modal .hma-state { min-height: 180px; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; text-align: center; padding: 24px; overflow-wrap: anywhere; }
/* 指标和路线使用低层级实体卡片，长列表不堆叠背景模糊与重动画。 */
.hoeing-morale-modal .hma-kpis { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 10px; }
.hoeing-morale-modal .hma-kpi { display: flex; flex-direction: column; gap: 7px; padding: 16px; border: 1px solid var(--hma-border); border-radius: 12px; background: var(--hma-surface); min-width: 0; }
.hoeing-morale-modal .hma-kpi > span { color: var(--hma-muted); font-size: 12px; }
.hoeing-morale-modal .hma-kpi > strong { font-size: clamp(20px, 2vw, 28px); line-height: 1.2; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.hoeing-morale-modal .hma-kpi small { color: var(--hma-muted); font-size: 11px; }
.hoeing-morale-modal .hma-kpi-warning > strong { color: var(--hma-warning); }
.hoeing-morale-modal .hma-filters { display: flex; flex-wrap: wrap; gap: 8px; }
.hoeing-morale-modal .hma-filters span { opacity: .75; padding-left: 5px; font-variant-numeric: tabular-nums; }
.hoeing-morale-modal .hma-execution { min-width: 0; }
.hoeing-morale-modal .hma-execution-header { display: flex; flex-wrap: wrap; align-items: baseline; gap: 8px 16px; padding: 0 2px 10px; color: var(--hma-muted); font-size: 12px; }
.hoeing-morale-modal .hma-execution-header h3 { color: var(--hma-text); font-size: 15px; margin: 0; }
.hoeing-morale-modal .hma-routes { display: grid; gap: 10px; }
.hoeing-morale-modal .hma-route { padding: 16px; border: 1px solid var(--hma-border); border-radius: 12px; background: var(--hma-surface); min-width: 0; }
.hoeing-morale-modal .hma-route-heading { display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; }
.hoeing-morale-modal .hma-route-heading h4 { color: var(--hma-text); font-size: 14px; margin: 0; overflow-wrap: anywhere; min-width: 0; }
.hoeing-morale-modal .hma-status { font-size: 11px; padding: 2px 8px; border-radius: 6px; flex-shrink: 0; color: var(--hma-muted); background: var(--hma-field); }
.hoeing-morale-modal .hma-status-complete { color: var(--hma-success); background: var(--hma-success-bg); }
.hoeing-morale-modal :is(.hma-status-possible_miss, .hma-status-insufficient_data, .hma-status-ambiguous) { color: var(--hma-warning); background: var(--hma-warning-bg); }
.hoeing-morale-modal .hma-route-time { color: var(--hma-muted); font-size: 12px; margin: 4px 0 12px; overflow-wrap: anywhere; }
.hoeing-morale-modal .hma-route-stats { display: grid; grid-template-columns: 1fr 1fr 1.4fr 1.2fr; gap: 12px; }
.hoeing-morale-modal .hma-route-stats > div { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.hoeing-morale-modal .hma-route-stats span { color: var(--hma-muted); font-size: 11px; }
.hoeing-morale-modal .hma-route-stats strong { font-size: 14px; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.hoeing-morale-modal .hma-negative { color: var(--hma-danger); }
.hoeing-morale-modal .hma-legendary { color: var(--hma-warning); background: var(--hma-warning-bg); border-radius: 6px; padding: 6px 10px; margin-top: 12px; font-size: 12px; }
.hoeing-morale-modal .hma-route-note { margin: 8px 0 0; color: var(--hma-muted); font-size: 12px; overflow-wrap: anywhere; }
.hoeing-morale-modal .hma-explanation { position: sticky; bottom: 0; padding: 12px 14px; border: 1px solid var(--hma-border); border-radius: 10px; color: var(--hma-muted); background: var(--hma-bg); font-size: 12px; z-index: 1; }
/* 平板缩为三列指标；手机弹窗铺满视口，安全区与长内容滚动单独处理。 */
@media (max-width: 1100px) {
  .hoeing-morale-modal .hma-kpis { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 768px) {
  .hoeing-morale-modal .ant-modal { top: 0; margin: 0; width: 100% !important; max-width: 100vw; padding: 0; }
  .hoeing-morale-modal .ant-modal-content { border: 0; border-radius: 0; min-height: 100vh; min-height: 100dvh; padding: max(20px, env(safe-area-inset-top)) 16px max(16px, env(safe-area-inset-bottom)); }
  .hoeing-morale-modal .ant-modal-close { top: max(14px, env(safe-area-inset-top)); right: 12px; }
  .hoeing-morale-modal .hma-content { gap: 14px; }
  .hoeing-morale-modal .hma-role-field { flex-basis: 100%; }
  .hoeing-morale-modal .hma-notice { align-items: flex-start; flex-direction: column; gap: 10px; }
  .hoeing-morale-modal .hma-kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .hoeing-morale-modal .hma-kpi { padding: 12px; }
  .hoeing-morale-modal .hma-route-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .hoeing-morale-modal .hma-route { padding: 12px; }
  .hoeing-morale-modal .hma-explanation { position: static; }
}
</style>
