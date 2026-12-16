<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { arGate, followedBy, shownNotices, startFits, timelineDays, timelineRows } from './upstream/domain/notices'
import { serverDate, serverDay } from './upstream/domain/gameTime'
import { formatDateTime } from './upstream/lib/format'

// 使用客户端相同的公告排序和日期轴，横向滚动可查看整个活动周期。
const props = defineProps({ notices: Array, now: Number, rows: Array, fetchedAt: Number, loading: Boolean, failed: Boolean, error: String })
const emit = defineEmits(['open'])
const DAY = 86400000, DAY_WIDTH = 40, AXIS_HEIGHT = 56, BAR_HEIGHT = 30, ROW_GAP = 10
const scroller = ref(null)
const shown = computed(() => shownNotices(props.notices ?? [], props.now))
const timeline = computed(() => timelineRows(shown.value))
const span = computed(() => timelineDays(shown.value, props.now))
const axis = computed(() => Array.from({ length: span.value.days }, (_, index) => {
  const ms = span.value.from + index * DAY
  const weekday = (new Date(ms + 8 * 3600000).getUTCDay() + 6) % 7
  return { index, day: serverDate(ms).day, weekday: ['一', '二', '三', '四', '五', '六', '日'][weekday], weekend: weekday >= 5, today: serverDay(ms) === serverDay(props.now) }
}))
// 月份、星期、日期三层坐标与上游一致，跨月滚动时月份标题保持可见。
const months = computed(() => {
  const result = []
  for (let index = 0; index < span.value.days; index++) {
    const { year, month } = serverDate(span.value.from + index * DAY)
    const last = result.at(-1)
    if (last?.year === year && last.month === month) last.count++
    else result.push({ year, month, first: index, count: 1 })
  }
  return result
})
const position = ms => (ms - span.value.from) / DAY * DAY_WIDTH
const readState = computed(() => {
  if (props.error) return props.error
  if (props.failed) return props.fetchedAt ? '读取失败，显示 '+formatDateTime(props.fetchedAt)+' 的内容' : '暂时无法读取游戏公告，稍后将自动重试'
  return props.fetchedAt ? formatDateTime(props.fetchedAt)+' 读取' : '正在读取游戏公告…'
})

// 仅在首次显示或区服公告更换时定位今天，无感刷新保留用户正在查看的位置。
watch(() => shown.value.length ? span.value.from : null, async from => {
  if (from == null) return
  await nextTick()
  if (scroller.value) scroller.value.scrollLeft = Math.max(0, position(props.now) - 3 * DAY_WIDTH)
}, { immediate: true })
function status(notice) {
  if (notice.start > props.now) return countdown(notice.start - props.now)+'后开始'
  const rows = (props.rows ?? []).filter(row => row.kind === 'event' && row.notice?.id === notice.id)
  return (rows.length && rows.every(row => row.done) ? '已完成 · ' : '')+'剩余 '+countdown(notice.end - props.now)
}
// 倒计时独立放在条外，沿用上游对前后活动及六天空隙的避让规则。
function timelineCountdown(notice, prev, next) {
  if (notice.start <= props.now) return followedBy(notice, next) ? null : '剩余 '+countdown(notice.end - props.now)
  return startFits(notice, prev, props.now) ? countdown(notice.start - props.now)+'后开始' : null
}
function countdown(ms) {
  const hours = Math.max(0, Math.ceil(ms / 3600000))
  return hours >= 24 ? Math.floor(hours / 24)+'天 '+hours % 24+'小时' : hours+'小时'
}
</script>

<template>
  <section class="mg-panel current-events" aria-label="当前活动">
    <header><h3>当前活动</h3><small title="来自游戏内公告，每 3 小时读取一次" :class="{failed:failed || error}" role="status">{{ readState }}</small></header>
    <p v-if="!shown.length" class="mg-notice">{{ loading ? '正在读取游戏公告…' : failed || error ? '稍后将自动重试' : '暂无进行中的活动' }}</p>
    <div v-else ref="scroller" class="events-scroll" tabindex="0" aria-label="活动时间线，可横向滚动">
      <div class="events-timeline" :style="{width:span.days * DAY_WIDTH+'px',height:AXIS_HEIGHT + timeline.length * (BAR_HEIGHT + ROW_GAP)+'px'}">
        <div v-for="day in axis" :key="day.index" class="event-day" :class="{today:day.today,weekend:day.weekend}" :style="{left:day.index * DAY_WIDTH+'px',width:DAY_WIDTH+'px'}"><span class="event-weekday">{{ day.weekday }}</span><span class="event-date">{{ day.day }}</span></div>
        <div v-for="month in months" :key="month.first" class="event-month" :style="{left:month.first * DAY_WIDTH+'px',width:month.count * DAY_WIDTH+'px'}"><span>{{ month.month }}月</span></div>
        <template v-for="(row,index) in timeline" :key="index">
          <template v-for="(notice,i) in row" :key="notice.id">
            <button type="button" class="event-bar" :class="{wish:notice.wish}" :style="{left:position(notice.start)+'px',top:AXIS_HEIGHT + index * (BAR_HEIGHT + ROW_GAP)+'px',height:BAR_HEIGHT+'px',width:Math.max(0,position(notice.end)-position(notice.start))+'px'}" :title="notice.label+' · '+status(notice)" @click="emit('open',notice)">
              <span>{{ notice.label }}<small v-if="arGate(notice)">冒险等阶 ≥ {{ arGate(notice) }}</small></span>
            </button>
            <span v-if="timelineCountdown(notice,row[i-1],row[i+1])" class="event-countdown" :class="{future:notice.start > now}" :style="{left:(notice.start > now ? position(notice.start)-6 : position(notice.end)+6)+'px',top:AXIS_HEIGHT + index * (BAR_HEIGHT + ROW_GAP) + (BAR_HEIGHT-20)/2+'px'}">{{ timelineCountdown(notice,row[i-1],row[i+1]) }}</span>
          </template>
        </template>
        <i class="events-now" :style="{left:position(now)+'px'}" aria-label="当前时间" />
        <span class="events-clock" :style="{left:position(now)+'px'}">{{ new Date(now + 8 * 3600000).toISOString().slice(11,16) }}</span>
      </div>
    </div>
  </section>
</template>

<style scoped>
/* 对齐上游的三层日期轴、30 像素活动条和条外倒计时，横向滚动时保留活动名称。 */
.current-events { min-width:0 }
.current-events header { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px }
.current-events header small { color:var(--mg-muted); font-size:11px }.current-events .failed { color:var(--mg-negative,#b55c5b) }
.events-scroll { overflow-x:auto; margin-top:10px; padding-bottom:6px }
.events-timeline { position:relative; font-variant-numeric:tabular-nums }
.event-day { position:absolute; inset-block:0; color:var(--mg-muted); text-align:center }
.event-day::after { content:''; position:absolute; top:56px; bottom:0; left:0; width:1px; background:var(--mg-line) }
.event-day span { position:absolute; left:0; right:0 }.event-weekday { top:22px; font-size:11px }.event-date { top:36px; font-size:12px; color:var(--mg-text) }
.event-day.weekend .event-weekday { color:var(--mg-text) }.event-day.today .event-date { color:var(--mg-accent); font-weight:600 }
.event-month { position:absolute; top:0; height:18px; border-left:1px solid var(--mg-line); padding-right:8px; box-sizing:border-box }.event-month span { position:sticky; left:0; display:inline-block; padding:0 8px; color:var(--mg-accent); font-size:12px; font-weight:600; line-height:18px; white-space:nowrap }
.event-bar { position:absolute; display:flex; align-items:center; padding:0; box-sizing:border-box; text-align:left; border:1px solid var(--mg-line); border-radius:8px; background:var(--mg-soft); color:var(--mg-text); overflow:clip; font-size:13px; cursor:pointer }
.event-bar.wish { border-color:color-mix(in oklab,var(--mg-accent) 45%,transparent); background:var(--mg-tint) }.event-bar:hover { border-color:var(--mg-accent) }
.event-bar > span { position:sticky; left:0; min-width:0; padding:0 10px; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; font-weight:600 }
.event-bar small { margin-left:6px; color:var(--mg-muted); white-space:nowrap; font-weight:400; font-size:10px }
.event-countdown { position:absolute; padding:0 8px; border-radius:999px; background:var(--mg-soft); color:var(--mg-muted); font-size:11px; line-height:20px; white-space:nowrap; pointer-events:none }.event-countdown.future { transform:translateX(-100%) }
.events-now { position:absolute; inset-block:52px 0; width:1px; background:var(--mg-accent); pointer-events:none }
.events-clock { position:absolute; top:-2px; transform:translateX(-50%); padding:0 6px; border-radius:999px; background:var(--mg-accent); color:var(--mg-accent-foreground,#fff); font-size:11px; font-weight:600; pointer-events:none }
</style>
