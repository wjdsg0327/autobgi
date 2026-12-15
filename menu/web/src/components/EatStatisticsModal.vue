<template>
  <!-- 独立管理吃药弹窗，避免账号筛选影响外层回血复活统计。 -->
  <a-modal :open="open" title="营养袋吃药统计" :footer="null" :width="1000" wrap-class-name="nutrition-statistics-modal" :destroy-on-close="true" @cancel="closeModal">
    <div class="nutrition-shell">
      <!-- 筛选区始终可见，空账号和读取失败时仍能切换或重试。 -->
      <div class="nutrition-toolbar">
        <label class="nutrition-field account-field">
          <span>统计账号 <small>{{ accounts.length }} 个账号</small></span>
          <a-select v-model:value="selectedAccount" aria-label="统计账号" show-search :options="accountOptions" :loading="accountsLoading" :disabled="!accounts.length" placeholder="暂无账号" @change="changeAccount" />
        </label>
        <label class="nutrition-field">
          <span>统计日期</span>
          <a-select v-model:value="selectedDate" aria-label="统计日期" :options="dateOptions" :disabled="loading || !model.dates.length" placeholder="暂无记录日期" />
        </label>
        <a-button :loading="loading" @click="loadStatistics(true)"><ReloadOutlined />刷新数据</a-button>
      </div>
      <p class="nutrition-note">根据库存快照估算 · 同日同药品首条作为基线，消耗与补充分开累计，不跨日比较。</p>

      <!-- 互斥展示加载、错误和空数据，避免旧账号数据出现在新账号下。 -->
      <div v-if="loading" class="nutrition-state" role="status"><a-spin /><span>正在读取账号统计…</span></div>
      <div v-else-if="error" class="nutrition-state error-state" role="alert"><strong>读取失败</strong><span>{{ error }}</span><a-button @click="loadStatistics(true)">重新读取</a-button></div>
      <div v-else-if="!day" class="nutrition-state">
        <strong>{{ accounts.length ? '该账号暂无统计记录' : '暂无可用账号' }}</strong>
        <span>{{ accounts.length ? '运行营养袋统计脚本后，刷新即可查看记录。' : '运行营养袋统计脚本，生成账号记录文件后再刷新。' }}</span>
      </div>
      <template v-else>
        <!-- 日汇总只使用当前账号和日期，数值统一显示为正向累计量。 -->
        <section class="nutrition-kpis" aria-label="当日汇总">
          <article class="consumed"><span>当日消耗</span><strong>{{ number(day.consumed) }}<small>份</small></strong><small>库存减少累计</small></article>
          <article class="replenished"><span>当日补充</span><strong>{{ number(day.replenished) }}<small>份</small></strong><small>库存增加累计</small></article>
          <article><span>记录药品</span><strong>{{ day.items.length }}<small>种</small></strong><small>{{ day.records.length }} 条库存快照</small></article>
        </section>

        <!-- 连续七日趋势保留缺失点，切换指标不会将补充与消耗抵消。 -->
        <section class="nutrition-panel">
          <div class="nutrition-heading">
            <div><h3>七日趋势</h3><small>{{ trend.dates[0] }} 至 {{ selectedDate }} · 无记录处留空</small></div>
            <a-radio-group v-model:value="metric" aria-label="趋势指标" size="small" button-style="solid"><a-radio-button value="consumed">消耗</a-radio-button><a-radio-button value="replenished">补充</a-radio-button></a-radio-group>
          </div>
          <div ref="chartRef" class="nutrition-chart" role="img" :aria-label="`${selectedAccount}七日${metric === 'consumed' ? '消耗' : '补充'}趋势`"></div>
        </section>

        <!-- 每种药品同时展示消耗、补充与末次记录库存，库存并非实时值。 -->
        <section class="nutrition-panel">
          <div class="nutrition-heading"><div><h3>药品汇总</h3><small>{{ selectedAccount }} · {{ selectedDate }}</small></div><span class="nutrition-tag">{{ day.items.length }} 种药品</span></div>
          <div class="nutrition-items">
            <article v-for="item in day.items" :key="item.name" class="nutrition-item">
              <h4 :title="item.name">{{ item.name }}</h4>
              <div class="nutrition-item-counts"><div class="consumed"><span>消耗</span><strong>{{ number(item.consumed) }}</strong></div><div class="replenished"><span>补充</span><strong>{{ number(item.replenished) }}</strong></div><div><span>末次记录库存</span><strong>{{ number(item.latestCount) }}</strong></div></div>
            </article>
          </div>
        </section>

        <!-- 库存明细按时间倒序分页；移动端用相同字段标签展示卡片。 -->
        <section class="nutrition-panel">
          <div class="nutrition-heading detail-heading"><div><h3>库存明细</h3><small>最新记录在前 · 共 {{ filteredRecords.length }} 条</small></div><label class="medicine-filter"><span class="visually-hidden">筛选药品</span><a-select v-model:value="medicine" :options="medicineOptions" show-search /></label></div>
          <div class="nutrition-record-head" aria-hidden="true"><span>记录时间</span><span>药品</span><span>记录库存</span><span>库存变化</span></div>
          <div v-for="record in pagedRecords" :key="`${record.timestamp}-${record.sourceIndex}`" class="nutrition-record">
            <time data-label="记录时间">{{ record.Time }}</time><strong data-label="药品">{{ record.Name }}</strong><span data-label="记录库存">{{ number(record.Count) }}</span><span data-label="库存变化" :class="deltaClass(record.diff)">{{ deltaText(record.diff) }}</span>
          </div>
          <div v-if="filteredRecords.length > pageSize" class="nutrition-pagination"><a-pagination v-model:current="page" :total="filteredRecords.length" :page-size="pageSize" :show-size-changer="false" size="small" /></div>
        </section>
      </template>
    </div>
  </a-modal>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import * as echarts from 'echarts'
import { apiMethods } from '@/utils/api'
import { buildEatStatistics, buildEatTrend } from '@/utils/eatStatistics.mjs'
import { useTheme } from '@/composables/useTheme'

const { isDark } = useTheme()

// 弹窗开关由父页面管理，账号、日期和图表状态独立保存在组件内。
const props = defineProps({ open: { type: Boolean, default: false } })
const emit = defineEmits(['update:open'])
const accountStorageKey = 'abgi:eatStatistics:selectedAccount'
const accounts = ref([])
const selectedAccount = ref(readRememberedAccount())
const selectedDate = ref('')
const model = ref(buildEatStatistics({}))
const loading = ref(false)
const accountsLoading = ref(false)
const error = ref('')
const metric = ref('consumed')
const medicine = ref('')
const page = ref(1)
const pageSize = 10
const chartRef = ref(null)
let chart = null
let resizeObserver = null
let requestId = 0
let disposed = false

// 所有展示值仅由本次成功读取的数据推导，账号之间不复用库存基线。
const accountOptions = computed(() => accounts.value.map(value => ({ value, label: value })))
const dateOptions = computed(() => model.value.dates.map(value => ({ value, label: value })))
const day = computed(() => model.value.days[selectedDate.value])
const trend = computed(() => buildEatTrend(model.value.days, selectedDate.value, metric.value))
const medicineOptions = computed(() => [{ value: '', label: '全部药品' }, ...(day.value?.items || []).map(item => ({ value: item.name, label: item.name }))])
const filteredRecords = computed(() => (day.value?.records || []).filter(record => !medicine.value || record.Name === medicine.value))
const pagedRecords = computed(() => filteredRecords.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const number = value => Number(value || 0).toLocaleString('zh-CN')
const deltaClass = value => value < 0 ? 'consumed' : value > 0 ? 'replenished' : 'muted'
const deltaText = value => value === null ? '当日基线' : value > 0 ? `+${number(value)}` : number(value)

// 隐私模式或禁用本地存储时仍允许正常查询，不把记忆偏好作为必要条件。
function readRememberedAccount() {
  try { return localStorage.getItem(accountStorageKey) || '' } catch { return '' }
}
function rememberAccount(account) {
  try { localStorage.setItem(accountStorageKey, account) } catch { /* 本地存储不可用时仅忽略记忆功能。 */ }
}

// 请求序号覆盖账号列表和记录读取两个阶段，较早请求不能覆盖新选择。
async function loadStatistics(refreshAccounts = false) {
  const currentRequest = ++requestId
  const previousDate = selectedDate.value
  loading.value = true
  accountsLoading.value = refreshAccounts
  error.value = ''
  disposeChart()
  model.value = buildEatStatistics({})
  page.value = 1
  const isCurrent = () => !disposed && props.open && currentRequest === requestId
  try {
    // 打开和手动刷新时重新发现账号，文件被删除后自动回退到有效账号。
    if (refreshAccounts) {
      const response = await apiMethods.getEatStatisticsAccounts()
      if (!isCurrent()) return
      accounts.value = Array.isArray(response?.accounts) ? response.accounts.filter(account => typeof account === 'string' && account) : []
      if (!accounts.value.includes(selectedAccount.value)) {
        selectedAccount.value = accounts.value.includes(response?.default_account) ? response.default_account : accounts.value[0] || ''
        medicine.value = ''
      }
      accountsLoading.value = false
    }
    if (!selectedAccount.value) { selectedDate.value = ''; return }
    const account = selectedAccount.value
    const response = await apiMethods.getEatStatistics(account)
    if (!isCurrent() || account !== selectedAccount.value) return
    model.value = buildEatStatistics(response)
    selectedDate.value = model.value.dates.includes(previousDate) ? previousDate : model.value.dates[0] || ''
    rememberAccount(account)
  } catch (cause) {
    // 保留选择器并显示可重试错误，不把读取失败展示为正常的空数据。
    if (!isCurrent()) return
    error.value = cause?.error || cause?.message || '无法读取统计数据，请稍后重试。'
    selectedDate.value = ''
  } finally {
    if (isCurrent()) { loading.value = false; accountsLoading.value = false }
  }
}

// 切换账号清理明细筛选，日期交由读取完成后的有效日期列表决定。
function changeAccount() {
  medicine.value = ''
  loadStatistics()
}

// 关闭立即作废进行中的请求，不依赖可能晚于重新打开的动画结束事件。
function invalidateSession() {
  requestId += 1
  loading.value = false
  accountsLoading.value = false
  model.value = buildEatStatistics({})
  error.value = ''
  disposeChart()
}
function closeModal() {
  invalidateSession()
  emit('update:open', false)
}
// 每次数据容器被移除前清理实例和观察器，避免绑定已经销毁的节点。
function disposeChart() {
  resizeObserver?.disconnect()
  resizeObserver = null
  chart?.dispose()
  chart = null
}
function resizeChart() {
  chart?.resize()
}

// 使用容器尺寸监听适配手机布局；缺失快照保留 null，禁止连接缺失日期。
async function renderChart() {
  await nextTick()
  if (disposed || !props.open || loading.value || error.value || !day.value || !chartRef.value) return
  if (chart && chart.getDom() !== chartRef.value) disposeChart()
  if (!chart) {
    chart = echarts.init(chartRef.value)
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(resizeChart)
      resizeObserver.observe(chartRef.value)
    }
  }
  const data = trend.value
  // Canvas 需要具体色值，在主题切换时读取玻璃主题的文字和分隔线颜色。
  const glass = isDark.value ? getComputedStyle(chartRef.value) : null
  const secondary = glass?.getPropertyValue('--abgi-text-secondary').trim() || '#a1a1a6'
  const border = glass?.getPropertyValue('--abgi-border').trim() || 'rgba(255, 255, 255, 0.14)'
  chart.setOption({
    animationDuration: 220,
    color: glass
      ? ['#ff453a', '#30d158', '#409cff', '#ff9f0a', '#bf5af2', '#ff375f']
      : ['#bf4658', '#3e8a78', '#537da6', '#b58b35', '#8b6aa8', '#ba7247'],
    tooltip: {
      trigger: 'axis',
      renderMode: 'richText',
      backgroundColor: glass ? glass.getPropertyValue('--abgi-surface-solid').trim() || '#1c1c1e' : undefined,
      borderColor: glass ? border : undefined,
      textStyle: glass ? { color: glass.getPropertyValue('--abgi-text').trim() || '#f5f5f7' } : undefined,
      valueFormatter: value => value === null || value === undefined ? '无记录' : `${number(value)} 份`
    },
    legend: { type: 'scroll', bottom: 0, textStyle: { color: glass ? secondary : '#53677a' } },
    grid: { left: 44, right: 18, top: 36, bottom: 62 },
    xAxis: {
      type: 'category',
      data: data.dates,
      axisLabel: { color: glass ? secondary : undefined, formatter: value => value.slice(5) },
      axisLine: glass ? { lineStyle: { color: border } } : undefined,
      axisTick: { show: false }
    },
    yAxis: {
      type: 'value',
      min: 0,
      minInterval: 1,
      name: metric.value === 'consumed' ? '消耗 / 份' : '补充 / 份',
      nameTextStyle: glass ? { color: secondary } : undefined,
      axisLabel: glass ? { color: secondary } : undefined,
      splitLine: { lineStyle: { color: glass ? border : '#e7edf2' } }
    },
    series: data.series.map(series => ({ ...series, type: 'line', smooth: false, connectNulls: false, symbolSize: 7, lineStyle: { width: 2 } }))
  }, true)
  chart.resize()
}

// 同步开关监听保证关闭当刻作废请求，重新打开会重新读取账号列表。
watch(() => props.open, open => {
  if (open) { metric.value = 'consumed'; loadStatistics(true) } else invalidateSession()
}, { immediate: true, flush: 'sync' })
watch([selectedDate, medicine], () => { page.value = 1 })
watch(day, value => {
  if (!value?.items.some(item => item.name === medicine.value)) medicine.value = ''
})
watch([trend, loading, chartRef, isDark], renderChart, { flush: 'post' })

// 卸载后禁止任何异步结果回写，并移除窗口尺寸监听。
window.addEventListener('resize', resizeChart)
onBeforeUnmount(() => {
  disposed = true
  invalidateSession()
  window.removeEventListener('resize', resizeChart)
})
</script>

<style scoped>
/* 弹窗使用单一内容滚动区，保留标题与关闭按钮在视口内。 */
:global(.nutrition-statistics-modal .ant-modal) { top: 24px; max-width: calc(100vw - 32px); padding-bottom: 24px; }
:global(.nutrition-statistics-modal .ant-modal-content) { padding: 0; overflow: hidden; border-radius: 16px; background: #f1f5f8; }
:global(.nutrition-statistics-modal .ant-modal-header) { margin: 0; padding: 20px 52px 18px 24px; border-bottom: 1px solid #dce5ec; background: #f8fafc; }
:global(.nutrition-statistics-modal .ant-modal-title) { color: #203b52; font-size: 19px; }
.nutrition-shell { max-height: calc(100dvh - 122px); overflow-y: auto; padding: 22px 24px; color: #203b52; scrollbar-gutter: stable; }

/* 筛选栏与统计说明保持紧凑，长账号名称允许自然截断。 */
.nutrition-toolbar { display: grid; grid-template-columns: minmax(0, 1fr) minmax(170px, .65fr) auto; gap: 14px; align-items: end; }
.nutrition-field { display: flex; flex-direction: column; min-width: 0; gap: 8px; font-weight: 600; }
.nutrition-field > span { display: flex; gap: 12px; align-items: center; }
.nutrition-field small { color: #778898; font-weight: 400; }
.nutrition-field :deep(.ant-select) { width: 100%; }
.nutrition-note { margin: 14px 0 20px; color: #64798b; font-size: 12px; line-height: 1.8; }
.nutrition-state { min-height: 260px; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 16px; padding: 24px; color: #728496; text-align: center; }
.nutrition-state strong { color: #304c63; font-size: 18px; }
.error-state strong { color: #a6384d; }

/* 三个关键指标与药品卡片统一使用语义色，数字采用等宽排列。 */
.nutrition-kpis { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; margin-bottom: 18px; }
.nutrition-kpis article { padding: 18px 20px; border: 1px solid #dce5ec; border-radius: 12px; background: #fff; display: flex; flex-direction: column; gap: 7px; }
.nutrition-kpis article.consumed { background: #fff7f8; border-color: #eed9df; }
.nutrition-kpis article.replenished { background: #f3fbf8; border-color: #d6eae2; }
.nutrition-kpis strong { font-size: 32px; line-height: 1.25; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.nutrition-kpis strong small { font-size: 12px; margin-left: 6px; font-weight: 400; }
.nutrition-kpis article > small { color: #7b8b99; font-size: 12px; }
.consumed { color: #b34158; }
.replenished { color: #247a63; }
.muted { color: #8492a0; }

/* 趋势与列表共用面板层级，图表高度固定以避免加载后的页面跳动。 */
.nutrition-panel { margin-bottom: 18px; padding: 20px; background: #fff; border: 1px solid #dce5ec; border-radius: 12px; }
.nutrition-panel:last-child { margin-bottom: 0; }
.nutrition-heading { display: flex; justify-content: space-between; align-items: center; gap: 14px; margin-bottom: 16px; min-width: 0; }
.nutrition-heading > div { min-width: 0; }
.nutrition-heading h3 { margin: 0 0 4px; font-size: 15px; color: #29465d; }
.nutrition-heading small { color: #81909d; font-size: 12px; overflow-wrap: anywhere; }
.nutrition-heading :deep(.ant-radio-group) { flex-shrink: 0; }
.nutrition-chart { width: 100%; height: 270px; }
.nutrition-tag { padding: 3px 9px; color: #567187; background: #eef4f8; border-radius: 12px; white-space: nowrap; font-size: 12px; }
.nutrition-items { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.nutrition-item { background: #f8fafc; border: 1px solid #e9eef3; border-radius: 9px; padding: 14px; }
.nutrition-item h4 { margin: 0 0 14px; overflow-wrap: anywhere; color: #304c63; font-size: 14px; }
.nutrition-item-counts { display: grid; grid-template-columns: 1fr 1fr 1.25fr; gap: 8px; }
.nutrition-item-counts span { display: block; font-size: 11px; margin-bottom: 4px; }
.nutrition-item-counts strong { display: block; overflow-wrap: anywhere; font-size: 19px; font-variant-numeric: tabular-nums; }

/* 明细列明示库存与差值；只使用弹窗外层滚动，不创建内部滚动条。 */
.medicine-filter { width: 190px; }
.medicine-filter :deep(.ant-select) { width: 100%; }
/* 将筛选标签提供给读屏工具，视觉上避免重复占用明细标题空间。 */
.visually-hidden { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
.nutrition-record-head, .nutrition-record { display: grid; grid-template-columns: minmax(150px, 1.2fr) minmax(0, 1.5fr) minmax(70px, .6fr) minmax(90px, .7fr); gap: 12px; padding: 12px 10px; align-items: center; }
.nutrition-record-head { color: #8091a0; background: #f5f8fa; border-radius: 6px; font-size: 12px; }
.nutrition-record { border-bottom: 1px solid #edf1f5; font-size: 12px; font-variant-numeric: tabular-nums; }
.nutrition-record strong { font-weight: 500; overflow-wrap: anywhere; }
.nutrition-record time { color: #718496; }
.nutrition-record-head > :nth-child(n+3), .nutrition-record > :nth-child(n+3) { text-align: right; }
.nutrition-pagination { display: flex; justify-content: flex-end; margin-top: 18px; }

/* 窄屏筛选上下排布，明细转为带标签的卡片并避免横向溢出。 */
@media (max-width: 640px) {
  :global(.nutrition-statistics-modal .ant-modal) { top: 12px; max-width: calc(100vw - 16px); padding-bottom: 12px; }
  :global(.nutrition-statistics-modal .ant-modal-header) { padding: 18px 48px 16px 16px; }
  .nutrition-shell { padding: 16px 12px; max-height: calc(100dvh - 98px); }
  .nutrition-toolbar { grid-template-columns: minmax(0, 1fr) auto; gap: 12px; }
  .account-field { grid-column: 1 / -1; }
  .nutrition-kpis { gap: 8px; }
  .nutrition-kpis article { padding: 12px 9px; font-size: 12px; }
  .nutrition-kpis strong { font-size: 25px; }
  .nutrition-kpis article > small { font-size: 10px; }
  .nutrition-panel { padding: 14px 12px; }
  .nutrition-heading { flex-wrap: wrap; }
  .nutrition-chart { height: 240px; }
  .nutrition-items { grid-template-columns: minmax(0, 1fr); }
  .medicine-filter { width: 150px; }
  .nutrition-record-head { display: none; }
  .nutrition-record { grid-template-columns: minmax(0, 1fr); gap: 9px; padding: 14px 0; }
  .nutrition-record > *, .nutrition-record > :nth-child(n+3) { display: flex; justify-content: space-between; gap: 16px; text-align: right; overflow-wrap: anywhere; }
  .nutrition-record > *::before { content: attr(data-label); color: #8898a5; font-weight: 400; flex-shrink: 0; }
}
</style>

<style>
/* 深色玻璃弹窗使用实色深色外壳，覆盖传送到 body 的弹窗内容。 */
html[data-theme="dark"] .nutrition-statistics-modal :is(.ant-modal-content, .ant-modal-header) {
  background: var(--abgi-surface-solid, #1c1c1e) !important;
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14)) !important;
}
/* 统计卡片以半透明玻璃层承载数据，与弹窗外壳保持层次。 */
html[data-theme="dark"] .nutrition-shell :is(.nutrition-panel, .nutrition-kpis article) {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  background: var(--abgi-surface, rgba(28, 28, 30, 0.72)) !important;
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14)) !important;
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .nutrition-shell {
  background: var(--abgi-bg-gradient, #0b0c10);
  color: var(--abgi-text, #f5f5f7);
  color-scheme: dark;
  scrollbar-color: var(--abgi-field-border, rgba(255, 255, 255, 0.16)) transparent;
}
html[data-theme="dark"] .nutrition-statistics-modal :is(.ant-modal-title, .ant-modal-close),
html[data-theme="dark"] .nutrition-shell :is(.nutrition-heading h3, .nutrition-item h4, .nutrition-state strong) {
  color: var(--abgi-text, #f5f5f7);
}
html[data-theme="dark"] .nutrition-shell :is(.nutrition-item, .nutrition-record-head, .nutrition-tag) {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
}
html[data-theme="dark"] .nutrition-shell .nutrition-record {
  border-color: var(--abgi-separator, rgba(255, 255, 255, 0.1));
}
html[data-theme="dark"] .nutrition-shell :is(.nutrition-field small, .nutrition-note, .nutrition-state, .nutrition-kpis article > small, .nutrition-heading small, .nutrition-tag, .nutrition-record-head, .nutrition-record time, .muted),
html[data-theme="dark"] .nutrition-shell .nutrition-record > *::before {
  color: var(--abgi-text-secondary, #a1a1a6);
}
/* 消耗、补充与错误继续使用语义色，保持深色背景上的辨识度。 */
html[data-theme="dark"] .nutrition-shell .consumed,
html[data-theme="dark"] .nutrition-shell .error-state strong {
  color: var(--abgi-danger, #ff453a);
}
html[data-theme="dark"] .nutrition-shell .replenished {
  color: var(--abgi-success, #30d158);
}
/* 筛选输入使用专用字段底色，按钮和分页采用次级面板层。 */
html[data-theme="dark"] .nutrition-shell .ant-select-selector {
  background: var(--abgi-field, rgba(44, 44, 46, 0.72)) !important;
  border-color: var(--abgi-field-border, rgba(255, 255, 255, 0.16)) !important;
  color: var(--abgi-text, #f5f5f7) !important;
}
html[data-theme="dark"] .nutrition-shell :is(.ant-btn-default, .ant-radio-button-wrapper, .ant-pagination-item) {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78)) !important;
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14)) !important;
  color: var(--abgi-text, #f5f5f7) !important;
}
html[data-theme="dark"] .nutrition-shell :is(.ant-select-selection-item, .ant-pagination-item a) {
  color: var(--abgi-text, #f5f5f7);
}
html[data-theme="dark"] .nutrition-shell :is(.ant-select-selection-placeholder, .ant-select-arrow) {
  color: var(--abgi-text-muted, #6e6e73);
}
/* 趋势切换及当前页用蓝色标记，刷新悬停保留轻量高亮。 */
html[data-theme="dark"] .nutrition-shell .ant-radio-button-wrapper-checked,
html[data-theme="dark"] .nutrition-shell .ant-pagination-item-active {
  background: var(--abgi-accent-soft, rgba(10, 132, 255, 0.2)) !important;
  border-color: var(--abgi-accent, #0a84ff) !important;
  color: var(--abgi-accent-text, #409cff) !important;
}
html[data-theme="dark"] .nutrition-shell .ant-pagination-item-active a {
  color: var(--abgi-accent-text, #409cff);
}
html[data-theme="dark"] .nutrition-shell .ant-btn-default:hover {
  background: var(--abgi-surface-hover, rgba(10, 132, 255, 0.16)) !important;
  border-color: var(--abgi-accent, #0a84ff) !important;
  color: var(--abgi-accent-text, #409cff) !important;
}
html[data-theme="dark"] .nutrition-shell .ant-radio-button-wrapper::before {
  background: var(--abgi-separator, rgba(255, 255, 255, 0.1));
}
html[data-theme="dark"] .nutrition-shell .ant-radio-button-wrapper-checked::before {
  background: var(--abgi-accent, #0a84ff) !important;
}
</style>
