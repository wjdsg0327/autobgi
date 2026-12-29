<template>
  <section v-show="open" class="trend-modal-content" aria-label="摩拉收益趋势">
    <!-- 弹框正文顶部展示时间范围与手动刷新入口。 -->
    <header class="trend-modal-heading">
      <div>
        <span class="trend-eyebrow">{{ rangeText }}</span>
        <h2>摩拉收益趋势</h2>
      </div>
      <button class="mora-btn mora-btn-icon" type="button" aria-label="刷新趋势" title="刷新趋势" :disabled="loading" @click="emit('refresh')">
        <ReloadOutlined :spin="loading" />
      </button>
    </header>

    <!-- 摘要在上，图表容器始终保留以等待弹框尺寸就绪。 -->
    <div class="trend-modal-summary">
      <div class="mora-glass-subcard trend-summary-item">
        <span>统计范围</span>
        <strong>{{ rangeText }}</strong>
      </div>
      <div class="mora-glass-subcard trend-summary-item">
        <span>7 天合计</span>
        <strong>{{ formatLedgerAmount(totalMorale) }}</strong>
      </div>
      <div class="mora-glass-subcard trend-summary-item">
        <span>日均收益</span>
        <strong>{{ formatLedgerAmount(dailyAverage) }}</strong>
      </div>
    </div>

    <div class="trend-chart-shell" aria-live="polite">
      <div ref="chartElement" class="trend-chart-canvas" aria-label="摩拉收益折线图" />
      <div v-if="loading" class="trend-chart-state">
        <a-spin size="large" />
        <span>正在读取最近 7 天记录...</span>
      </div>
      <div v-else-if="error" class="trend-chart-state trend-chart-error" role="alert">
        <strong>趋势读取失败</strong>
        <span>{{ error }}</span>
        <button class="mora-btn mora-btn-primary" type="button" @click="emit('refresh')">重新加载</button>
      </div>
      <div v-else-if="!hasData" class="trend-chart-state">
        <span class="trend-empty-mark">◌</span>
        <strong>暂无趋势数据</strong>
        <span>完成摩拉记录同步后，这里会显示收益变化。</span>
      </div>
    </div>
  </section>
</template>

<script setup>
// 弹框打开且图表容器就绪后创建实例，关闭、换主题和卸载时释放资源。
import { computed, markRaw, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { formatLedgerAmount, formatMorale, formatWanAmount } from './moraleFormatters.js'

const props = defineProps({
  open: { type: Boolean, default: false },
  isDark: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  points: {
    type: Array,
    default: () => []
  }
})

const emit = defineEmits(['refresh'])
const chartElement = ref(null)
let chartInstance = null
let resizeObserver = null
let fallbackResizeHandler = null

const rangeText = computed(() => {
  if (!props.points.length) return '最近 7 天'
  const first = props.points[0]?.fullLabel || props.points[0]?.label || ''
  const last = props.points[props.points.length - 1]?.fullLabel || props.points[props.points.length - 1]?.label || ''
  return first === last ? first : `${first} ~ ${last}`
})
const hasData = computed(() => props.points.some(point => Number(point?.morale || 0) !== 0))
const totalMorale = computed(() => props.points.reduce((total, point) => total + Number(point?.morale || 0), 0))
const dailyAverage = computed(() => (props.points.length ? Math.round(totalMorale.value / props.points.length) : 0))

// 关闭弹框时断开尺寸观察与窗口回退监听，避免隐藏节点继续触发回调。
function detachResizeObserver() {
  resizeObserver?.disconnect()
  resizeObserver = null
  if (fallbackResizeHandler && typeof window !== 'undefined') {
    window.removeEventListener('resize', fallbackResizeHandler)
  }
  fallbackResizeHandler = null
}

function disposeChart() {
  if (chartInstance) {
    chartInstance.dispose()
    chartInstance = null
  }
}

// 依据可见容器初始化图表，零宽或零高时等待观察器通知。
function renderChart() {
  const element = chartElement.value
  if (!props.open || !element || element.clientWidth <= 0 || element.clientHeight <= 0) return
  if (props.loading || props.error || !hasData.value) {
    chartInstance?.clear()
    return
  }
  if (!chartInstance) chartInstance = markRaw(echarts.init(element))

  const lineColor = props.isDark ? '#fbbf24' : '#e83e8c'
  const topAreaColor = props.isDark ? 'rgba(59, 130, 246, 0.22)' : 'rgba(232, 62, 140, 0.22)'
  const bottomAreaColor = props.isDark ? 'rgba(15, 23, 36, 0.02)' : 'rgba(255, 182, 213, 0.02)'
  chartInstance.setOption({
    backgroundColor: 'transparent',
    animationDuration: 360,
    grid: { top: 38, right: 28, bottom: 28, left: 66, containLabel: false },
    tooltip: {
      trigger: 'axis',
      confine: true,
      backgroundColor: props.isDark ? 'rgba(15, 23, 36, 0.96)' : 'rgba(255, 250, 252, 0.96)',
      borderColor: props.isDark ? 'rgba(148, 163, 184, 0.25)' : 'rgba(244, 91, 143, 0.2)',
      textStyle: { color: props.isDark ? '#f1f5f9' : '#3d2432' },
      formatter: (params) => {
        const item = Array.isArray(params) ? params[0] : params
        const point = props.points[item?.dataIndex] || {}
        const dateLabel = point.fullLabel || point.label || item?.axisValueLabel || ''
        return `${dateLabel}<br/>摩拉收益：${formatMorale(point.morale ?? item?.value ?? 0)}`
      }
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: props.points.map(point => point.label || point.fullLabel || ''),
      axisLine: { lineStyle: { color: props.isDark ? 'rgba(148, 163, 184, 0.24)' : 'rgba(164, 113, 137, 0.2)' } },
      axisTick: { show: false },
      axisLabel: { color: props.isDark ? '#94a3b8' : '#927b88', hideOverlap: true }
    },
    yAxis: {
      type: 'value',
      scale: true,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: props.isDark ? '#94a3b8' : '#927b88', formatter: formatWanAmount },
      splitLine: { lineStyle: { color: props.isDark ? 'rgba(148, 163, 184, 0.12)' : 'rgba(164, 113, 137, 0.12)', type: 'dashed' } }
    },
    series: [{
      name: '摩拉收益',
      type: 'line',
      smooth: 0.32,
      showSymbol: props.points.length <= 12,
      symbol: 'circle',
      symbolSize: 7,
      data: props.points.map(point => Number(point.morale || 0)),
      // 点位标签复用摘要格式，并允许窄屏自动隐藏相互遮挡的文字。
      label: {
        show: true,
        position: 'top',
        distance: 8,
        color: props.isDark ? '#f1f5f9' : '#3d2432',
        fontSize: 11,
        fontWeight: 700,
        formatter: ({ value }) => formatLedgerAmount(value)
      },
      labelLayout: { hideOverlap: true },
      lineStyle: { width: 3, color: lineColor, shadowColor: lineColor, shadowBlur: 10 },
      itemStyle: { color: lineColor, borderColor: props.isDark ? '#0f1724' : '#fff8fb', borderWidth: 2 },
      areaStyle: {
        opacity: 1,
        color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
          { offset: 0, color: topAreaColor },
          { offset: 1, color: bottomAreaColor }
        ])
      },
      emphasis: { focus: 'series', scale: true }
    }]
  }, true)
}

// ResizeObserver 负责弹框动画结束后的首次尺寸通知及后续尺寸变化。
function attachResizeObserver() {
  detachResizeObserver()
  if (!props.open || !chartElement.value) return
  const element = chartElement.value
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      if (!props.open || element.clientWidth <= 0 || element.clientHeight <= 0) return
      if (chartInstance) chartInstance.resize()
      else renderChart()
    })
    resizeObserver.observe(element)
    return
  }
  fallbackResizeHandler = () => {
    if (!props.open || element.clientWidth <= 0 || element.clientHeight <= 0) return
    if (chartInstance) chartInstance.resize()
    else renderChart()
  }
  window.addEventListener('resize', fallbackResizeHandler, { passive: true })
}

async function syncOpenState() {
  await nextTick()
  if (!props.open) {
    detachResizeObserver()
    disposeChart()
    return
  }
  attachResizeObserver()
  renderChart()
}

watch(() => props.open, syncOpenState, { flush: 'post' })
watch(() => props.isDark, async () => {
  disposeChart()
  await syncOpenState()
})
watch(
  [() => props.loading, () => props.error, () => props.points],
  async () => {
    if (!props.open) return
    await nextTick()
    renderChart()
  },
  { deep: true, flush: 'post' }
)

onMounted(syncOpenState)

onBeforeUnmount(() => {
  detachResizeObserver()
  disposeChart()
})
</script>

<style scoped>
/* 弹框内容用轻量标题和指标摘要表达趋势，不再包含独立折叠卡片。 */
.trend-modal-content {
  --mora-ink: #3d2432;
  --mora-sub: #735463;
  --mora-muted: #927b88;
  --mora-accent: #e83e8c;
  --mora-accent-soft: rgba(232, 62, 140, 0.12);
  --mora-gold: #c88a1e;
  --mora-card-bg: rgba(255, 255, 255, 0.76);
  --mora-subcard-bg: rgba(255, 250, 252, 0.72);
  --mora-border: rgba(244, 91, 143, 0.18);
  --mora-highlight: rgba(255, 255, 255, 0.92);
  display: grid;
  gap: 15px;
}

/* Modal 被传送到 body 后仍按 html 主题根节点切换局部色彩变量。 */
:global(html[data-theme="dark"]) .trend-modal-content {
  --mora-ink: #f1f5f9;
  --mora-sub: #94a3b8;
  --mora-muted: #64748b;
  --mora-accent: #60a5fa;
  --mora-accent-soft: rgba(37, 99, 235, 0.14);
  --mora-gold: #fbbf24;
  --mora-card-bg: rgba(15, 23, 36, 0.78);
  --mora-subcard-bg: rgba(15, 23, 42, 0.58);
  --mora-border: rgba(148, 163, 184, 0.25);
  --mora-highlight: rgba(255, 255, 255, 0.12);
}

.trend-modal-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.trend-modal-heading h2 {
  margin: 3px 0 0;
  color: var(--mora-ink);
  font-size: 18px;
  font-weight: 760;
}

.trend-eyebrow {
  color: var(--mora-muted);
  font-size: 11px;
}

.trend-modal-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 9px;
}

.trend-summary-item {
  display: flex;
  min-width: 0;
  min-height: 66px;
  flex-direction: column;
  justify-content: center;
  gap: 7px;
  padding: 11px 13px;
}

.trend-summary-item span {
  overflow: hidden;
  color: var(--mora-muted);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.trend-summary-item strong {
  overflow: hidden;
  color: var(--mora-ink);
  font-size: 16px;
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 图表高度在桌面和手机端分别符合液态玻璃弹框的阅读空间。 */
.trend-chart-shell {
  position: relative;
  min-width: 0;
  height: 290px;
  overflow: hidden;
  border: 1px solid var(--mora-border);
  border-radius: 17px;
  background: color-mix(in srgb, var(--mora-card-bg) 46%, transparent);
}

.trend-chart-canvas {
  width: 100%;
  height: 100%;
}

.trend-chart-state {
  position: absolute;
  z-index: 2;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 9px;
  padding: 20px;
  background: color-mix(in srgb, var(--mora-card-bg) 92%, transparent);
  color: var(--mora-sub);
  text-align: center;
}

.trend-chart-state strong {
  color: var(--mora-ink);
  font-size: 14px;
}

.trend-chart-state span {
  font-size: 12px;
}

.trend-chart-error {
  color: #b42350;
}

.trend-empty-mark {
  color: var(--mora-accent);
  font-size: 27px !important;
}

@media (max-width: 768px) {
  .trend-modal-summary {
    gap: 6px;
  }

  .trend-summary-item {
    min-height: 60px;
    padding: 9px;
  }

  .trend-summary-item strong {
    font-size: 13px;
  }

  .trend-chart-shell {
    height: 225px;
  }
}

@media (max-width: 420px) {
  .trend-modal-summary {
    grid-template-columns: 1fr;
  }

  .trend-summary-item {
    min-height: 0;
  }
}
</style>
