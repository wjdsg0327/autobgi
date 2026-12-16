<script setup>
import { computed, ref, watch } from 'vue'
import { LeftOutlined, RightOutlined } from '@ant-design/icons-vue'
import { useMoongazerData } from './client'
import { text } from './upstream/i18n'
import { formatNumber, formatAmount, formatAmounts, formatDateTime, formatMonthDay, formatDelta } from './upstream/lib/format'
import { buildBuckets, bucketLabel, changeBars, plotSeries, labelBuckets } from './upstream/features/overview/trend'
import { monthBounds, monthRows } from './upstream/features/overview/month'
import { historyItems } from './upstream/features/overview/sessions'
import { changeRows } from './upstream/domain/changes'

// 对当前账号的每种货币分别分桶，同一时刻重复导入和货币缺失沿用客户端规则。
const props = defineProps({ snapshots: Array, path: String, now: Number, revision: Number })
const emit = defineEmits(['select'])
const mode = ref('day')
const range = ref(30)
const hover = ref(null)
// 分段选项使用单选语义和游走焦点，方向键环绕切换并清除旧图表游标。
const modes = computed(() => Object.entries(text.trend.modes).map(([value, label]) => ({ value, label })))
function pickMode(value) { mode.value = value; hover.value = null }
function moveMode(event) {
  const options = modes.value
  const index = options.findIndex(option => option.value === mode.value)
  const delta = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0
  if (!delta) return
  event.preventDefault()
  const next = options[(index + delta + options.length) % options.length]
  pickMode(next.value)
  event.currentTarget.querySelector(`[data-mode="${next.value}"]`)?.focus()
}
const series = computed(() => ['mora', 'primogems'].map(key => {
  const buckets = buildBuckets(props.snapshots, key, mode.value, range.value, props.now)
  const plot = buckets.length ? plotSeries(buckets) : null
  const strip = buckets.length ? changeBars(buckets) : null
  return { key, buckets, plot, strip, labels: labelBuckets(buckets), totalDelta:buckets.reduce((sum,b)=>sum+b.delta,0),
    ticks: plot ? (key === 'mora' ? formatAmounts(plot.ticks) : plot.ticks.map(formatNumber)) : [] }
}))
// 余额图与变化柱共享同一时间点，两种货币缺记录时独立回退到各自的最近值。
function hoverChart(event, buckets) {
  const rect = event.currentTarget.getBoundingClientRect()
  const index = Math.floor((event.clientX - rect.left) / rect.width * buckets.length)
  hover.value = buckets[Math.max(0,Math.min(index,buckets.length-1))]?.at ?? null
}
const charts = computed(() => series.value.map(line => {
  const i = hover.value == null ? -1 : line.buckets.findIndex(b=>b.at===hover.value)
  const index = i < 0 ? line.buckets.length-1 : i
  return { ...line, current:line.buckets[index], dot:line.plot?.point(index), hover:i >= 0,
    delta:i >= 0 ? line.buckets[i].delta : line.totalDelta }
}))

// 日终余额与差值逐列从最后的已知快照取得，跨月也保留前一天的参照值。
const month = ref(0)
const bounds = computed(() => monthBounds(props.snapshots))
watch(bounds, value => { if (value && (month.value < value.first || month.value > value.last)) month.value = value.last }, { immediate:true })
const rows = computed(() => monthRows(props.snapshots, month.value))
const columns = ['primogems','mora','lowArtifacts','essence']

// 登录会话合成一行。时间线仅在展开后读取，切换数据源或会话时取消旧请求。
const history = computed(() => historyItems(props.snapshots))
const expanded = ref(null)
const allHistory = ref(false)
// 新记录将展开项挤出最近八条时仍显示它，只有会话被望月清理才收起。
const shownHistory = computed(() => allHistory.value ? history.value : history.value.filter((item, index) =>
  index < 8 || (expanded.value != null && item.session === expanded.value)))
watch(history, items => {
  if (expanded.value != null && !items.some(item => item.session === expanded.value)) expanded.value = null
})

// SQLite 中的 p/b/a/k 为紧凑字段，只刷新展开的会话，再将变化按秒合并。
const { data: timeline, error: timelineError } = useMoongazerData(props, 'batches', () => expanded.value, {
  param: 'session',
  parse(batches) {
    const parsed = batches.map(batch => ({
      at: batch.at,
      changes: batch.changes.map(item => {
        if (!Array.isArray(item.p) || !item.p.every(key => typeof key === 'string')) throw new Error('变化记录缺少字段路径')
        return { path: item.p, before: item.b ?? null, after: item.a ?? null, key: item.k ?? null }
      })
    }))
    return { rows: changeRows(parsed), count: parsed.length }
  },
})
</script>

<template>
  <div class="history-layout"><div class="history-main">
  <!-- 可切换的原石与摩拉阶梯图，触碰或悬停可查看单个区间的余额、变化。 -->
  <section class="mg-panel mg-section trend-card">
    <div class="history-header"><h3>{{ text.trend.title }}</h3><div class="chart-controls">
      <div class="segmented" role="radiogroup" :aria-label="text.trend.granularity" :style="{ '--segments': modes.length, '--picked': modes.findIndex(option => option.value === mode) }" @keydown="moveMode"><span class="selection" aria-hidden="true"/><button type="button" role="radio" v-for="option in modes" :key="option.value" :data-mode="option.value" :aria-checked="mode === option.value" :tabindex="mode === option.value ? 0 : -1" @click="pickMode(option.value)">{{ option.label }}</button></div>
      <select v-if="mode === 'day' || mode === 'snapshot'" v-model="range" :aria-label="text.trend.range">
        <option v-for="days in [7, 30, 90, 'all']" :key="days" :value="days">{{ text.trend.ranges[days] }}</option>
      </select>
    </div></div>
    <div class="chart-columns">
      <div v-for="line in charts" :key="line.key" class="history-series" :class="line.key">
        <div class="series-head"><h4><i></i>{{ text.tiles[line.key] }}</h4><div v-if="line.current"><small>{{ line.hover ? bucketLabel(line.current.at,mode) : text.trend.latest }}</small>
          <strong>{{ line.key === 'mora' ? formatAmount(line.current.value) : formatNumber(line.current.value) }}</strong>
          <small :class="{gain:line.delta>0,loss:line.delta<0}">{{ formatDelta(line.delta) }} <span v-if="!line.hover">{{ text.trend.inRange }}</span></small></div></div>
        <template v-if="line.plot">
          <div class="plot-grid"><div class="y-axis"><small v-for="(label,i) in line.ticks" :key="i">{{ label }}</small></div>
            <div class="plot" @pointermove="hoverChart($event,line.buckets)" @pointerleave="hover=null">
              <svg viewBox="0 0 600 150" preserveAspectRatio="none" role="img" :aria-label="text.tiles[line.key] + '趋势'">
                <path d="M0 .5H600M0 50.5H600M0 99.5H600M0 149.5H600" fill="none" stroke="var(--mg-line)" vector-effect="non-scaling-stroke"/>
                <path :d="line.plot.area" fill="currentColor" opacity=".16"/><path :d="line.plot.line" fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke"/>
              </svg>
              <i v-if="line.hover" class="guide" :style="{left:100*line.dot.x+'%'}"/><i class="plot-dot" :style="{left:100*line.dot.x+'%',top:100*line.dot.y+'%'}"/>
            </div>
          </div>
          <div class="strip-title"><small>{{ text.trend.change[mode] }}</small><small>{{ text.trend.max(formatDelta(line.strip.gain)) }}</small></div>
          <div class="strip" @pointermove="hoverChart($event,line.buckets)" @pointerleave="hover=null">
            <i class="zero" :style="{top:100*line.strip.zero+'%'}"/><div v-for="bar in line.strip.bars" :key="bar.at" class="column"><i :class="{ loss:bar.loss }" :style="{top:100*bar.top+'%',height:100*bar.height+'%'}"/></div>
          </div>
          <div class="history-axis"><small v-for="b in line.labels" :key="b.at">{{ bucketLabel(b.at,mode) }}</small></div>
        </template>
        <small v-else>{{ text.trend.emptyRange }}</small>
      </div>
    </div>
  </section>

  <!-- 日期和数字单元格保留完整精度，并在窄屏内单独横向滚动。 -->
  <section class="mg-panel mg-section month-card">
    <div class="mg-toolbar"><h3>{{ text.month.title }}</h3><div v-if="bounds" class="month-picker">
      <button type="button" :disabled="month <= bounds.first" :aria-label="text.month.previous" @click="month--"><LeftOutlined/></button>
      <span>{{ text.month.label(Math.floor(month/12),month%12+1) }}</span>
      <button type="button" :disabled="month >= bounds.last" :aria-label="text.month.next" @click="month++"><RightOutlined/></button>
    </div></div>
    <small v-if="!rows.length">{{ text.month.empty }}</small>
    <div v-else class="mg-table-wrap"><table class="mg-table"><thead><tr><th>{{ text.month.date }}</th><th v-for="key in columns" :key="key">{{ text.month[key] }}</th></tr></thead><tbody>
      <tr v-for="row in rows" :key="row.day"><td>{{ formatMonthDay(row.day) }}</td>
        <td v-for="key in columns" :key="key" :title="row[key] ? formatNumber(row[key].value) : ''">
          <template v-if="key === 'lowArtifacts'">
            {{ row.artifacts4 && row.artifacts3 ? text.month.lowArtifactsValue(formatNumber(row.artifacts4.value),formatNumber(row.artifacts3.value)) : text.month.none }}
            <small v-if="row.artifacts4?.delta != null && row.artifacts3?.delta != null">{{ formatDelta(row.artifacts4.delta) }} / {{ formatDelta(row.artifacts3.delta) }}</small>
          </template>
          <template v-else>{{ row[key] ? (key === 'mora' ? formatAmount(row[key].value) : formatNumber(row[key].value)) : text.month.none }}
            <small v-if="row[key]?.delta != null" :class="{gain:row[key].delta>0,loss:row[key].delta<0}">{{ formatDelta(row[key].delta) }}</small>
          </template>
        </td>
      </tr>
    </tbody></table></div>
  </section>

  </div>
  <!-- 宽屏在图表右侧显示会话记录，空间不足时整列下移。 -->
  <section class="mg-panel mg-section recent-card">
    <div class="history-header"><h3>{{ text.overview.recent }}</h3><button v-if="history.length > 8" class="history-link" @click="allHistory = !allHistory">{{ allHistory ? text.overview.showLess : text.overview.showAll }}</button></div>
    <div v-for="item in shownHistory" :key="item.kind + (item.session ?? item.snapshot.id)" class="history-row">
      <template v-if="item.kind === 'session'">
        <button class="history-link" :aria-expanded="expanded === item.session" @click="expanded = expanded === item.session ? null : item.session">
          {{ expanded === item.session ? '▾' : '▸' }} {{ text.overview.autoSync }} · {{ formatDateTime(item.oldest.takenAt) }} — {{ formatDateTime(item.newest.takenAt) }}
        </button>
        <div v-if="expanded === item.session" class="history-detail">
          <div class="mg-toolbar"><button v-for="s in snapshots.filter(s => s.session === item.session)" :key="s.id" class="mg-btn" @click="emit('select', s)">查看 {{ formatDateTime(s.takenAt) }}</button></div>
          <p v-if="timelineError" role="alert">{{ timelineError }}</p>
          <small v-else-if="!timeline">{{ text.overview.timelineLoading }}</small>
          <small v-else-if="!timeline.rows.length">{{ timeline.count ? text.overview.timelineUnnamed : text.overview.timelineEmpty }}</small>
          <div v-else v-for="entry in timeline.rows" :key="entry.second" class="mg-kv"><span>{{ entry.time }}</span><div>
            <div v-for="(line, index) in entry.lines" :key="index">{{ line.label }} {{ line.change?.text }}</div>
          </div></div>
        </div>
      </template>
      <button v-else class="history-link" @click="emit('select', item.snapshot)">{{ item.snapshot.source === 'Moongazer' ? text.overview.autoSync : text.overview.imported }} · {{ formatDateTime(item.snapshot.takenAt) }}</button>
    </div>
  </section>
  </div>
</template>

<style scoped>
/* 原版将趋势、月历作为主列，将最近快照作为可折行的独立侧列。 */
.history-layout { display:flex; flex-wrap:wrap; gap:16px; align-items:flex-start }
.history-main { min-width:0; flex:999 1 640px; display:grid; gap:16px }
.recent-card { min-width:0; flex:1 1 300px }
.history-layout .mg-panel { border-radius:16px; padding:16px 18px }
.history-header,.chart-controls,.series-head,.series-head > div,.series-head h4,.history-axis,.strip-title { display:flex; align-items:center; gap:8px; flex-wrap:wrap }
.history-header,.series-head,.history-axis,.strip-title { justify-content:space-between }
.history-header h3,.series-head h4 { font-size:15px }
/* 等宽轨道使选中块随鼠标和键盘选择平滑移动，减少动态标签宽度造成的跳动。 */
.segmented { position:relative; isolation:isolate; display:grid; grid-template-columns:repeat(var(--segments),minmax(0,1fr)); border-radius:9px; padding:3px; background:var(--mg-soft) }
.segmented .selection { position:absolute; z-index:-1; inset-block:3px; left:3px; width:calc((100% - 6px) / var(--segments)); border-radius:6px; background:var(--mg-field); box-shadow:var(--mg-shadow),inset 0 0 0 1px var(--mg-line); transform:translateX(calc(var(--picked) * 100%)); transition:transform .2s ease }
.segmented button { border:0; border-radius:6px; background:transparent; color:var(--mg-muted); line-height:1.4; padding:5px 11px; font-size:13px }
.segmented button[aria-checked=true] { color:var(--mg-text); font-weight:600 }
@media(prefers-reduced-motion:reduce) { .segmented .selection { transition:none } }
.chart-columns { display:flex; flex-wrap:wrap; gap:24px }
.history-series { --series:var(--mg-primo,#1f72b8); min-width:0; flex:1 1 360px; display:flex; flex-direction:column; gap:10px }
.history-series.mora { --series:var(--mg-mora,#9a6f12) }
:global(.mg-dark .history-series) { --series:var(--mg-primo,#3b8fd9) }
:global(.mg-dark .history-series.mora) { --series:var(--mg-mora,#b88a2e) }
.series-head { align-items:baseline }
.series-head h4 i { width:10px; height:10px; border-radius:3px; background:var(--series) }
.series-head strong { font-size:16px }
.gain { color:var(--mg-positive) }
.series-head .loss { color:var(--mg-negative,#bb6661) }
.series-head small span { color:var(--mg-muted) }
/* 横轴时间与变化柱共用金额图的轨道，定位游标使用实际选中点。 */
.plot-grid { display:grid; grid-template-columns:52px minmax(0,1fr); gap:8px }
.plot,.strip { position:relative; cursor:crosshair; touch-action:pan-y }
.plot,.plot svg,.y-axis { height:150px }
.plot svg { width:100%; display:block; color:var(--series); overflow:visible }
.y-axis { display:flex; flex-direction:column; justify-content:space-between; align-items:flex-end }
.y-axis small,.history-axis small { font-size:11px; line-height:1 }
.guide,.zero { position:absolute; pointer-events:none; background:var(--mg-line) }
.guide { inset-block:0; width:1px }
.plot-dot { position:absolute; width:8px; height:8px; border-radius:50%; background:var(--series); outline:2px solid var(--mg-panel); transform:translate(-50%,-50%); pointer-events:none }
.strip-title,.strip,.history-axis { margin-left:60px }
.strip { display:flex; height:60px; gap:1px; overflow:hidden }
.zero { height:1px; inset-inline:0; transform:translateY(-1px) }
.column { flex:1; min-width:0; position:relative }
.column i { position:absolute; inset-inline:0; min-width:1px; border-radius:2px; background:var(--series) }
.column i.loss { background:var(--mg-negative,#bb6661) }
.history-axis { gap:4px; flex-wrap:nowrap }
.mg-table small { font-size:11px; display:block }
.month-card .mg-toolbar { justify-content:space-between }
.month-picker { display:flex; gap:4px; align-items:center }
.month-picker > span { min-width:90px; text-align:center; font-weight:500 }
.month-picker button { display:grid; place-items:center; width:32px; height:32px; border:0; border-radius:8px; background:none; color:var(--mg-muted) }
.month-picker button:enabled:hover { background:var(--mg-soft) }
.month-card .mg-table-wrap { border:0; border-radius:8px }
.month-card .mg-table { width:100%; min-width:640px; font-size:13px; font-variant-numeric:tabular-nums }
.recent-card { gap:0 }
.history-row { border-top:1px solid var(--mg-line) }
.history-link { width:100%; text-align:left; background:transparent; padding:10px 0; color:var(--mg-text); border:0; font-size:13px }
.history-header > .history-link { width:auto; color:var(--mg-accent) }
.history-link:hover { color:var(--mg-accent) }
.history-detail { display:grid; gap:6px; padding:0 0 10px 14px }
@media(max-width:540px) { .history-layout .mg-panel { padding:14px 12px } .plot-grid { grid-template-columns:42px minmax(0,1fr); gap:6px } .strip-title,.strip,.history-axis { margin-left:48px } .segmented button { padding:4px 6px } }
</style>
