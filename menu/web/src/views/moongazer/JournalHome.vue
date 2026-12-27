<template>
  <div class="journal-home">
    <!-- 游戏日以服务器凌晨四点为界，倒计时与活动日历使用同一个当前时间。 -->
    <header class="journal-header">
      <h2>{{ home.date(date.month, date.day, date.weekday) }}</h2>
      <dl class="countdowns">
        <div v-for="item in resets" :key="item.label" :title="item.tip">
          <dt>{{ item.label }}</dt><dd>{{ countdown(item.at - now) }}</dd>
        </div>
      </dl>
    </header>
    <!-- 首页与总览、规划共用全开放时段及文案，不再在活动期间暗示按星期限开。 -->
    <p v-if="abundanceEnd !== undefined" class="mg-panel abundance-note" :title="text.planner.abundanceUntil(abundanceUntil)"><strong>{{ text.planner.allOpen }}</strong><small>{{ text.planner.abundance }} · {{ text.planner.until(abundanceUntil) }}</small></p>

    <!-- 最新变化按一次自动同步登录合并，导入的独立快照则与上次快照比较。 -->
    <div class="journal-cards">
      <section v-if="latest" class="mg-panel latest">
        <div class="panel-head">
          <h3>{{ home.latest }}</h3>
          <button class="mg-btn mg-btn-sm ghost open-overview" type="button" @click="emit('navigate', 'overview')">{{ home.openOverview }} <RightOutlined/></button>
        </div>
        <div class="when">
          <strong :title="formatDateTime(latest.row.takenAt)">{{ formatWhen(latest.row.takenAt, now) }}</strong>
          <small>{{ latest.row.source === 'Moongazer' ? text.overview.autoSync : text.overview.imported }}</small>
        </div>
        <p v-if="latest.deltas.length" class="deltas">
          <span v-for="delta in latest.deltas" :key="delta.label">{{ delta.label }} <b :class="{gain: delta.value > 0}">{{ formatDelta(delta.value) }}</b></span>
        </p>
        <p v-else class="mg-muted">{{ latest.first ? text.overview.first : text.overview.unchanged }}</p>
        <small v-if="taskError" role="status">{{ taskError }}</small>
        <small v-else-if="pending !== null">{{ pending ? home.tasksLeft(pending) : home.tasksDone }}</small>
      </section>
      <!-- 时长来自该账号的同步会话，按游戏日截取今日、本周和本月的重叠区间。 -->
      <section class="mg-panel play">
        <h3 :title="home.usage.note">{{ home.usage.title }} <InfoCircleOutlined class="hint" tabindex="0" :aria-label="home.usage.note"/></h3>
        <small v-if="played.since === undefined">{{ home.usage.none }}</small>
        <template v-else>
          <dl class="durations">
            <div v-for="period in periods" :key="period"><dt>{{ home.usage.spans[period] }}</dt><dd>{{ formatDuration(played[period]) }}</dd></div>
          </dl>
          <small>{{ home.usage.logins(played.logins, formatDate(played.since)) }}</small>
        </template>
      </section>
    </div>

    <!-- 各项活动的横条裁剪到同一版本区间；悬停可查看实际起止日期。 -->
    <section class="mg-panel calendar">
      <div class="panel-head"><h3>{{ home.calendar.title }}</h3>
        <small :title="home.calendar.estimate">{{ home.calendar.version(serverMonthDay(version.start), serverMonthDay(version.end)) }}</small>
      </div>
      <div class="calendar-line" aria-hidden="true">
        <div class="week-labels"><span v-for="week in weeks" :key="week" :style="{left: percent(week)}">{{ serverMonthDay(week) }}</span></div>
      </div>
      <div v-for="item in calendarRows" :key="item.key" class="calendar-line">
        <div class="track" :title="item.tip" :aria-label="item.name + '，' + item.tip">
          <i v-for="week in weeks" :key="week" class="tick" :style="{left: percent(week)}"></i>
          <i class="event-bar" :style="barStyle(item)">
            <i v-if="item.burstStyle" class="burst" :style="item.burstStyle"></i>
          </i>
          <span class="event-name" :style="item.labelStyle">{{ item.name }}</span>
          <i class="now-line" :style="{left: percent(now)}"></i>
        </div>
        <small class="time-left">{{ item.start > now ? home.calendar.starts(serverMonthDay(item.start)) : countdown(item.end - now) }}</small>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { InfoCircleOutlined, RightOutlined } from '@ant-design/icons-vue'
import { useMoongazerData } from './client'
import { activity } from './upstream/domain/activities'
import { calendar } from './upstream/domain/calendar'
import { nextStygianSeason, stygianSeasonAt } from './upstream/domain/overviewData'
import { gameDate, nextDailyReset, nextWeeklyReset, serverMonthDay } from './upstream/domain/gameTime'
import { EMPTY_TASKS, isPending, onTodo, parseTasksDoc, taskRows } from './upstream/domain/tasks'
import { usage } from './upstream/domain/usage'
import { domainDay } from './upstream/domain/planner'
import { historyItems } from './upstream/features/overview/sessions'
import { text } from './upstream/i18n'
import { formatDate, formatDateTime, formatMonthDay, formatTime, formatDelta, formatDuration, formatWhen } from './upstream/lib/format'

// 首页始终接收账号最新快照，并独立按当前游戏日计算倒计时和待办。
const props = defineProps({ snapshot: Object, snapshots: { type: Array, required: true }, account: Object, path: String, uid: Number, revision: Number })
const emit = defineEmits(['navigate'])
const home = text.home
const periods = ['today', 'week', 'month', 'total']
const now = ref(Date.now())
// 与规划页共用卡池首周边界，到期自动恢复普通首页。
const abundanceEnd = computed(() => domainDay(now.value).allOpen)
const abundanceUntil = computed(() => formatMonthDay(abundanceEnd.value) + ' ' + formatTime(abundanceEnd.value))
let timer
onMounted(() => { timer = window.setInterval(() => { now.value = Date.now() }, 15000) })
onBeforeUnmount(() => window.clearInterval(timer))
const date = computed(() => gameDate(now.value))
const played = computed(() => usage(props.snapshots, now.value))
// 时间线使用统一的新赛季对象；空档补上下期，避免继续从旧 stygianBegins 读取。
const schedule = computed(() => {
  const result = calendar(props.account, now.value)
  const season = stygianSeasonAt(now.value) ?? nextStygianSeason(now.value)
  if (season && season.begin < result.version.end) {
    const previous = result.items.find(item => item.kind === 'stygian')
    const item = { key:'stygian', kind:'stygian', start:season.begin, end:season.end,
      burst:previous?.start === season.begin ? previous.burst : undefined }
    result.items = [...result.items.filter(item => item.kind !== 'stygian'), item]
  }
  return result
})
const version = computed(() => schedule.value.version)
const resets = computed(() => [
  { label: home.dailyReset, at: nextDailyReset(now.value) },
  { label: home.weeklyReset, at: nextWeeklyReset(now.value) },
  { label: home.versionUpdate, at: version.value.end, tip: home.versionTip(formatDateTime(version.value.end)) },
].map(item => ({ ...item, tip: item.tip || formatDateTime(item.at) })))

// 沿用客户端向上取整到分钟的显示方式，避免刷新前最后一分钟显示为零。
function countdown(milliseconds) {
  const minutes = Math.max(1, Math.ceil(milliseconds / 60000))
  if (minutes >= 1440) return text.tasks.countdown.days(Math.floor(minutes / 1440), Math.floor(minutes % 1440 / 60))
  if (minutes >= 60) return text.tasks.countdown.hours(Math.floor(minutes / 60), minutes % 60)
  return text.tasks.countdown.minutes(minutes)
}

// 货币可能在部分历史快照缺失，比较时查找最近一次已知金额。
const latest = computed(() => {
  const head = historyItems(props.snapshots)[0]
  if (!head) return null
  const session = head.kind === 'session'
  const row = session ? head.newest : head.snapshot
  const older = session ? [head.oldest] : props.snapshots.slice(head.index + 1)
  const deltas = []
  for (const key of ['mora', 'primogems', 'characters', 'weapons', 'artifacts']) {
    const before = older.find(s => s.summary[key] != null)?.summary[key]
    const after = row.summary[key]
    if (before != null && after != null && after !== before) deltas.push({ label: text.overview.change[key], value: after - before })
  }
  return { row, deltas, first: !session && !older.length }
})

// 待办按账号分组的 UID 读取，实时批次缺少独立 UID 时也能随下一次刷新同步勾选。
const { data: tasks, error: taskError, loading: taskLoading } = useMoongazerData(props, 'tasks', () => props.account ? props.uid : null, {
  initial: EMPTY_TASKS, parse: value => parseTasksDoc(JSON.stringify(value)), formatError: text.tasks.loadFailed,
})
const pending = computed(() => props.account && !taskLoading.value
  ? taskRows(props.account, tasks.value, now.value).filter(row => onTodo(row) && isPending(row)).length : null)

// 按版本划分周刻度，并把跨版本、即将开始的活动保留在各自正确的位置。
const weeks = computed(() => {
  const result = []
  for (let day = version.value.start; day < version.value.end; day += 7 * 86400000) result.push(day)
  return result
})
function position(time) {
  return Math.max(0, Math.min(100, 100 * (time - version.value.start) / (version.value.end - version.value.start)))
}
function percent(time) { return position(time) + '%' }
function barStyle(span) { return { left: percent(span.start), width: Math.max(0, position(span.end) - position(span.start)) + '%' } }
function spanLabel(span) { return formatDateTime(span.start) + ' – ' + formatDateTime(span.end) }
const calendarRows = computed(() => schedule.value.items.map(item => {
  const name = item.kind === 'event' ? (activity(item.activityId).name ?? text.tasks.eventUnnamed(item.activityId)) : text.challenges[item.kind]
  const tip = [spanLabel(item), item.burst && home.calendar.burst + ' ' + spanLabel(item.burst)].filter(Boolean).join('\n')
  const start = position(item.start)
  const end = position(item.end)
  // 爆发期嵌在赛季条内并随其裁剪，仅赛季两端有圆角。
  let burstStyle
  if (item.burst && end > start) {
    const left = Math.max(start, position(item.burst.start))
    const right = Math.min(end, position(item.burst.end))
    if (right > left) burstStyle = { left: (left - start) / (end - start) * 100 + '%', width: (right - left) / (end - start) * 100 + '%' }
  }
  const labelStyle = start > 60 ? { right: (100 - end) + '%', maxWidth: end + '%' } : { left: start + '%', maxWidth: (100 - start) + '%' }
  return { ...item, name, tip, labelStyle, burstStyle }
}))
</script>

<style scoped>
/* 两张摘要卡和时间轴沿用模块的明暗主题颜色，在窄屏时顺序堆叠。 */
.journal-home,.latest,.play,.calendar { display:grid; gap:12px; min-width:0 }
.journal-home { max-width:1192px; width:100%; margin-inline:auto; gap:16px }
.journal-home .mg-panel { border-radius:16px; padding:18px 20px }
/* 活动提示保留完整结束时间，窄屏允许自然换行。 */
.abundance-note { display:flex; flex-wrap:wrap; align-items:center; gap:6px 12px; color:var(--mg-accent) }
.journal-home h3 { font-size:15px; line-height:1.5 }
.journal-header h2 { font-size:20px; line-height:1.3 }
.journal-header,.panel-head,.when,.countdowns,.deltas { display:flex; align-items:center; flex-wrap:wrap; gap:10px }
.journal-header,.panel-head { justify-content:space-between }
.journal-header { align-items:flex-end; gap:12px 32px }
.countdowns { gap:clamp(12px, 2.5vw, 32px); text-align:right }
.journal-home dt,.hint { font-size:12px; color:var(--mg-muted); font-weight:400 }
.journal-home dd,.when strong { font-variant-numeric:tabular-nums; font-size:19px; font-weight:600 }
.countdowns dd { font-size:22px; line-height:1.25 }
.journal-cards { display:flex; flex-wrap:wrap; gap:16px }
.latest,.play { flex:1 1 380px; align-content:start; gap:6px; container-type:inline-size }
.play { gap:12px }
.when strong { font-size:20px }
.latest p.mg-muted { font-size:13px }
.open-overview { display:inline-flex; align-items:center; gap:2px; min-height:30px; border-radius:8px; color:var(--mg-accent); background:transparent; border:0; font-size:13px; padding:3px 4px 3px 8px }
.open-overview:hover { background:var(--mg-soft) }
.open-overview .anticon { font-size:14px }
.when { gap:8px }.when small { font-size:11px; background:var(--mg-soft); padding:1px 8px; border-radius:6px }
.deltas { font-size:13px }
.gain { color:var(--mg-positive) }
.durations { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:12px }
.durations dd { font-size:17px }
/* 时长与倒计时子块只铺内凹层，避免面板内部再次叠加玻璃模糊。 */
.durations > div { padding:10px 12px; border:1px solid var(--mg-inset-line); border-radius:12px; background:var(--mg-inset-bg); box-shadow:var(--mg-inset-shadow) }
@container(min-width:520px) { .durations { grid-template-columns:repeat(4,minmax(0,1fr)) } }
/* 刻度、活动条及当前时刻均按同一轨道的百分比定位。 */
.calendar { gap:0 }
.calendar .panel-head { margin-bottom:8px; align-items:baseline }
/* 客户端的 7.5em 时间栏按其 16px 正文字号换算；轨道宽度决定活动与周刻度的位置。 */
.calendar-line { display:grid; grid-template-columns:minmax(0,1fr) 120px; align-items:center; gap:12px }
.track,.week-labels { position:relative; min-width:0 }
.track { height:36px; display:flex; align-items:center }
.week-labels { height:20px }
.week-labels span { position:absolute; font-size:11px; color:var(--mg-muted); padding-left:4px; white-space:nowrap }
.tick,.now-line,.event-bar,.event-name { position:absolute }
.tick,.now-line { inset-block:0; width:1px; background:var(--mg-line) }
.now-line { width:2px; border-radius:999px; background:var(--mg-text); opacity:.5; pointer-events:none }
.event-bar { height:24px; overflow:hidden; background:color-mix(in srgb,var(--mg-brand) 25%,transparent); border-radius:5px }
.burst { position:absolute; inset-block:0; background:rgb(255 185 0 / .45) }
.event-name { overflow:hidden; padding:0 8px; white-space:nowrap; text-overflow:ellipsis; font-size:12px }
.time-left { text-align:right; white-space:nowrap; font-variant-numeric:tabular-nums }
@media (max-width:560px) {
  .journal-home .mg-panel { padding:14px 12px }
  .countdowns { width:100%; justify-content:space-between; text-align:left }
  .countdowns dd { font-size:16px }
  .calendar-line { grid-template-columns:minmax(0,1fr) 8em; gap:4px; font-size:12px }
}
</style>
