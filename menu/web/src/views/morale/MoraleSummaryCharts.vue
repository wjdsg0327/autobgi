<template>
  <section class="summary-chart-grid" aria-label="期次收益图表">
    <!-- 两种口径共享柱图；只有月度旧归档切换为缺失说明。 -->
    <article class="mora-glass-subcard chart-card">
      <header class="chart-heading">
        <h3>{{ annual ? '全年收益走势' : '逐日收益走势' }}</h3>
        <span v-if="showChart">虚线：{{ annual ? '月均收益' : '活跃日均' }}</span>
      </header>
      <div v-if="showChart" ref="chartElement" class="chart-canvas" role="img" :aria-label="annual ? '全年 12 月收益柱状图' : '当月逐日收益柱状图'" />
      <p v-else class="chart-note">历史月归档未保留逐日记录</p>
    </article>

    <!-- 热力日历按周一对齐，并用边框标识峰值日。 -->
    <article v-if="!annual" class="mora-glass-subcard chart-card">
      <header class="chart-heading"><h3>活跃热力日历</h3></header>
      <template v-if="showChart">
        <div class="calendar-grid" role="group" aria-label="当月活跃热力日历">
          <span v-for="day in '一二三四五六日'" :key="day" class="calendar-week">{{ day }}</span>
          <span v-for="space in calendarOffset" :key="`offset-${space}`" aria-hidden="true" />
          <span v-for="day in summary.dailySeries" :key="day.date" class="calendar-cell"
            :class="[`heat-${day.level}`, { 'is-peak': day.date === summary.peakDay?.date }]"
            :title="`${day.date} · ${formatCount(day.morale)} 摩拉`">
            <span aria-hidden="true">{{ day.dayNum }}</span>
            <span class="visually-hidden">{{ day.date }}，{{ formatCount(day.morale) }} 摩拉</span>
          </span>
        </div>
        <div class="heat-legend" aria-label="热力等级从低到高">
          <span>低</span><i v-for="level in 5" :key="level" :class="`heat-${level - 1}`" aria-hidden="true" /><span>高</span>
        </div>
      </template>
      <p v-else class="chart-note">历史月归档未保留逐日记录</p>
    </article>

    <!-- 年度季度卡和月榜保留完整金额及占比。 -->
    <template v-else>
      <section class="annual-details" aria-label="四季度对比">
        <header class="chart-heading"><h3>四季度对比</h3></header>
        <div class="quarter-grid">
          <article v-for="quarter in summary.quarters" :key="quarter.key" class="mora-glass-subcard quarter-card">
            <span class="mora-badge is-accent">{{ quarter.key }}</span>
            <span>{{ quarter.label }}</span>
            <strong :title="`${formatCount(quarter.morale)} 摩拉`">{{ formatLedgerAmount(quarter.morale) }}</strong>
            <div class="quarter-track" aria-hidden="true"><i :style="{ width: `${quarter.share}%` }" /></div>
            <span>全年占比 {{ formatShare(quarter.share) }}</span>
            <span>峰值月：{{ quarter.peakMonthLabel || '—' }}</span>
          </article>
        </div>
      </section>
      <article class="mora-glass-subcard chart-card">
        <header class="chart-heading"><h3>年度高产月份 Top 3</h3></header>
        <ol v-if="summary.topMonths.length" class="month-rank">
          <li v-for="(row, index) in summary.topMonths" :key="row.month">
            <span class="mora-badge month-medal" :class="`medal-${index}`">{{ index + 1 }}</span>
            <span>{{ row.label }}</span>
            <strong>{{ formatCount(row.morale) }} 摩拉</strong>
            <span>{{ formatShare(row.share) }}</span>
          </li>
        </ol>
        <p v-else class="chart-note">暂无高产月份记录</p>
      </article>
    </template>
  </section>
</template>

<script setup>
import { computed, markRaw, ref, watchEffect } from 'vue'
import * as echarts from 'echarts'
import { formatCount, formatLedgerAmount, formatShare } from './moraleFormatters.js'

// 组件只消费总结模型，图表的打开状态和主题由弹框提供。
const props = defineProps({
  open: { type: Boolean, default: false },
  isDark: { type: Boolean, default: false },
  summary: { type: Object, required: true }
})
const chartElement = ref(null)
const annual = computed(() => props.summary.scope === 'year')
const showChart = computed(() => annual.value || props.summary.hasDailyGranularity)
const calendarOffset = computed(() => {
  const [year, month] = props.summary.targetDate.split('-').map(Number)
  return (new Date(year, month - 1, 1, 12).getDay() + 6) % 7
})

// 图例、轴线和峰值柱使用与弹框一致的双主题色。
const chartOption = computed(() => {
  const s = props.summary
  const year = annual.value
  const rows = year ? s.monthlySeries : s.dailySeries
  const main = props.isDark ? '#68a8f3' : '#cf5687'
  const peakColor = props.isDark ? '#ffc259' : '#bf8128'
  const ink = props.isDark ? '#d9e8fb' : '#604858'
  const grid = props.isDark ? '#38506a' : '#ead5df'
  const average = year ? Math.round(s.totalMorale / 12) : s.avgPerActiveDay
  // 峰值索引用于让独立标记点稳定显示，避免与普通柱顶标签重复。
  const peak = year ? s.peakMonth : s.peakDay
  const peakIndex = peak ? rows.findIndex(row => year ? row.month === peak.month : row.date === peak.date) : -1
  return {
    animationDuration: 300,
    grid: { top: 36, right: 18, bottom: 4, left: 8, outerBoundsMode: 'same' },
    tooltip: {
      trigger: 'axis', axisPointer: { type: 'shadow' }, confine: true, renderMode: 'richText',
      backgroundColor: props.isDark ? '#17263b' : '#fff9fc', borderColor: grid, textStyle: { color: ink },
      formatter: points => {
        const row = rows[points[0]?.dataIndex]
        if (!row) return ''
        return `${year ? row.month : row.date}\n摩拉收益：${formatCount(row.morale)}${year ? `\n活跃天数：${row.activeDays} 天` : ''}`
      }
    },
    xAxis: {
      type: 'category', data: rows.map(row => year ? row.label : String(row.dayNum)), axisTick: { show: false },
      axisLabel: { color: ink, hideOverlap: true, fontSize: 11 }, axisLine: { lineStyle: { color: grid } }
    },
    yAxis: {
      type: 'value', axisLabel: { color: ink, formatter: formatLedgerAmount, fontSize: 11 }, splitNumber: 4,
      splitLine: { lineStyle: { color: grid, type: 'dashed' } }
    },
    series: [{
      type: 'bar', name: '摩拉收益', barMaxWidth: 28,
      data: rows.map(row => ({ value: row.morale, itemStyle: { color: (year ? s.peakMonth?.month === row.month : s.peakDay?.date === row.date) ? peakColor : main } })),
      itemStyle: { borderRadius: [4, 4, 0, 0] },
      // 普通活跃柱标签允许自动避让；峰值标签交给高层标记点保证显示。
      label: {
        show: true, position: 'top', distance: 4, color: ink,
        fontSize: year ? 11 : 10, fontWeight: 700,
        formatter: ({ value, dataIndex }) => {
          if (value <= 0 || dataIndex === peakIndex) return ''
          return formatLedgerAmount(value)
        }
      },
      labelLayout: { hideOverlap: true },
      markPoint: peakIndex >= 0 && peak?.morale > 0 ? {
        symbol: 'none', silent: true, z: 10,
        label: {
          show: true, position: 'top', distance: 5,
          formatter: formatLedgerAmount(peak.morale), color: peakColor,
          fontSize: 11, fontWeight: 800
        },
        data: [{ coord: [peakIndex, peak.morale] }]
      } : undefined,
      // 均值大于零时显示带底色的主题胶囊，避免零收益出现误导性参考线。
      markLine: {
        symbol: 'none', silent: true,
        label: {
          show: true, position: 'insideEndTop', distance: 4,
          formatter: () => `${year ? '月均' : '日均'} ${formatLedgerAmount(average)}`,
          color: props.isDark ? '#93c5fd' : '#a33861',
          backgroundColor: props.isDark ? 'rgba(15, 23, 36, 0.86)' : 'rgba(255, 249, 252, 0.90)',
          borderRadius: 4, padding: [2, 6], fontSize: 10, fontWeight: 700
        },
        lineStyle: { color: ink, type: 'dashed' },
        data: average > 0 ? [{ yAxis: average }] : []
      }
    }]
  }
})

// 布局就绪后初始化；本次观察结束时同步释放尺寸监听与图表实例。
watchEffect(onCleanup => {
  const element = chartElement.value
  if (!props.open || !element || !showChart.value) return
  const option = chartOption.value
  let chart = null
  let active = true
  function resize() {
    if (!active || element.clientWidth <= 0 || element.clientHeight <= 0) return
    if (chart) chart.resize()
    else {
      chart = markRaw(echarts.init(element))
      chart.setOption(option)
    }
  }
  const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(resize)
  if (observer) observer.observe(element)
  else window.addEventListener('resize', resize)
  onCleanup(() => {
    active = false
    observer?.disconnect()
    if (!observer) window.removeEventListener('resize', resize)
    chart?.dispose()
  })
  resize()
}, { flush: 'post' })
</script>

<style scoped>
/* 图表、季度卡与月榜都可在窄屏容器内收缩。 */
.summary-chart-grid, .annual-details { display: grid; min-width: 0; gap: 12px; }
.chart-card { min-width: 0; padding: 14px; }
.chart-heading { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.chart-heading h3 { margin: 0; color: var(--mora-ink); font-size: 15px; font-weight: 750; }
.chart-heading > span, .chart-note { color: var(--mora-sub); font-size: 12px; }
.chart-note { margin: 12px 0 2px; }
.chart-canvas { width: 100%; height: 245px; }

/* 色阶从空白到高强度；边框同时为峰值提供独立提示。 */
.calendar-grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 5px; margin-top: 12px; }
.calendar-week, .calendar-cell { display: grid; place-items: center; font-size: 11px; }
.calendar-week { color: var(--mora-sub); }
.calendar-cell { min-height: 31px; border: 1px solid var(--mora-border); border-radius: 7px; color: var(--mora-ink); }
.calendar-cell.is-peak { border: 2px solid var(--mora-gold); font-weight: 800; }
.heat-0 { background: var(--mora-subcard-bg); }
.heat-1 { background: color-mix(in srgb, var(--mora-accent) 15%, var(--mora-subcard-bg)); }
.heat-2 { background: color-mix(in srgb, var(--mora-accent) 31%, var(--mora-subcard-bg)); }
.heat-3 { background: color-mix(in srgb, var(--mora-accent) 48%, var(--mora-subcard-bg)); }
.heat-4 { background: color-mix(in srgb, var(--mora-accent) 68%, var(--mora-subcard-bg)); }
.heat-3, .heat-4 { color: #271524; }
/* 深色主题使用浅色日期，并压暗最高档背景以保留文字对比度。 */
html[data-theme="dark"] .heat-3,
html[data-theme="dark"] .heat-4 { color: #f8fafc; }
html[data-theme="dark"] .heat-4 { background: color-mix(in srgb, var(--mora-accent) 58%, var(--mora-subcard-bg)); }
.heat-legend { display: flex; justify-content: flex-end; align-items: center; gap: 5px; margin-top: 9px; color: var(--mora-sub); font-size: 11px; }
.heat-legend i { width: 12px; height: 12px; border: 1px solid var(--mora-border); border-radius: 3px; }
.visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

/* 保留季度进度和金银铜徽章的辨识度。 */
.quarter-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.quarter-card { display: grid; min-width: 0; justify-items: start; gap: 5px; padding: 10px; color: var(--mora-sub); font-size: 11px; }
.quarter-card strong { color: var(--mora-ink); font-size: 20px; overflow-wrap: anywhere; }
.quarter-track { width: 100%; height: 5px; border-radius: 999px; background: var(--mora-accent-soft); }
.quarter-track i { display: block; height: 100%; border-radius: inherit; background: var(--mora-accent); }
.month-rank { display: grid; gap: 6px; margin: 10px 0 0; padding: 0; list-style: none; }
.month-rank li { display: grid; grid-template-columns: auto minmax(0, 1fr) minmax(0, auto) auto; align-items: center; gap: 8px; color: var(--mora-sub); font-size: 12px; }
.month-rank strong { color: var(--mora-ink); overflow-wrap: anywhere; }
.month-medal.medal-0 { background: #fae5ac; color: #664007; }
.month-medal.medal-1 { background: #dce5ef; color: #344658; }
.month-medal.medal-2 { background: #f0cbb6; color: #6a321c; }

@media (max-width: 900px) { .quarter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 640px) {
  .chart-card { padding: 10px; }
  .chart-canvas { height: 204px; }
}
</style>
