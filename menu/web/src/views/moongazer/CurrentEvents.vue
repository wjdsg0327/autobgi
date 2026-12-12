<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { arGate, shownNotices, timelineDays, timelineRows } from './upstream/domain/notices'
import { serverDay, serverMonthDay } from './upstream/domain/gameTime'
import { formatDateTime } from './upstream/lib/format'

// 使用客户端相同的公告排序和日期轴，横向滚动可查看整个活动周期。
const props = defineProps({ notices: Array, now: Number, rows: Array, fetchedAt: Number, loading: Boolean, failed: Boolean, error: String })
const emit = defineEmits(['open'])
const DAY = 86400000, DAY_WIDTH = 40
const scroller = ref(null)
const shown = computed(() => shownNotices(props.notices ?? [], props.now))
const timeline = computed(() => timelineRows(shown.value))
const span = computed(() => timelineDays(shown.value, props.now))
const axis = computed(() => Array.from({ length: span.value.days }, (_, index) => {
  const ms = span.value.from + index * DAY
  return { index, label: serverMonthDay(ms), today: serverDay(ms) === serverDay(props.now) }
}))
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
      <div class="events-timeline" :style="{width:span.days * DAY_WIDTH+'px',height:52 + timeline.length * 52+'px'}">
        <div v-for="day in axis" :key="day.index" class="event-day" :class="{today:day.today}" :style="{left:day.index * DAY_WIDTH+'px',width:DAY_WIDTH+'px'}"><span>{{ day.label }}</span></div>
        <template v-for="(row,index) in timeline" :key="index">
          <button v-for="notice in row" :key="notice.id" type="button" class="event-bar" :class="{wish:notice.wish,future:notice.start > now}" :style="{left:position(notice.start)+'px',top:46 + index * 52+'px',width:Math.max(24,position(notice.end)-position(notice.start))+'px'}" :title="notice.label+' · '+status(notice)" @click="emit('open',notice)">
            <span>{{ notice.label }}<small v-if="arGate(notice)">冒险等阶 ≥ {{ arGate(notice) }}</small></span><small>{{ status(notice) }}</small>
          </button>
        </template>
        <i class="events-now" :style="{left:position(now)+'px'}" aria-label="当前时间" />
      </div>
    </div>
  </section>
</template>

<style scoped>
/* 活动条在窄屏内横向滚动，文字保持可点击且不会挤压总览其他卡片。 */
.current-events { min-width:0 }
.current-events header { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px }
.current-events header small { color:var(--mg-muted); font-size:11px }.current-events .failed { color:var(--mg-negative,#b55c5b) }
.events-scroll { overflow-x:auto; margin-top:10px; padding-bottom:6px }
.events-timeline { position:relative; font-variant-numeric:tabular-nums }
.event-day { position:absolute; inset-block:0; border-left:1px solid var(--mg-line); color:var(--mg-muted); text-align:center; font-size:10px }
.event-day span { display:block; padding-top:5px }.event-day.today span { color:var(--mg-accent); font-weight:600 }
.event-bar { position:absolute; display:flex; align-items:center; justify-content:space-between; gap:10px; height:38px; padding:4px 10px; text-align:left; border:1px solid var(--mg-accent); border-radius:8px; background:var(--mg-tint); color:var(--mg-text); overflow:hidden; font-size:12px }
.event-bar.wish { border-color:var(--mg-gold,#c29b55); background:var(--mg-soft) }.event-bar.future { opacity:.75 }
.event-bar > span { position:sticky; left:8px; min-width:0; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; font-weight:600 }
.event-bar small { margin-left:8px; color:var(--mg-muted); white-space:nowrap; font-weight:400; font-size:10px }.event-bar > small { position:sticky; right:8px }
.events-now { position:absolute; inset-block:26px 0; width:1px; background:var(--mg-accent); pointer-events:none }
</style>
