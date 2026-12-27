<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RightOutlined, CheckOutlined } from '@ant-design/icons-vue'
import { Cake, Compass, Eye, EyeOff, Heart, Layers, Mountain, Trophy } from '@lucide/vue'
import { getData, useMoongazerData } from './client'
import { goodFile } from './upstream/domain/goodExport'
import MoongazerIcon from './MoongazerIcon.vue'
import OverviewHistory from './OverviewHistory.vue'
import OverviewToday from './OverviewToday.vue'
import ReminderSettings from './ReminderSettings.vue'
import CurrentEvents from './CurrentEvents.vue'
import NoticeDetails from './NoticeDetails.vue'
import { text } from './upstream/i18n'
import { countTiles } from './upstream/features/overview/tileValues'
import { accountStats } from './upstream/features/overview/accountRows'
import { regionTiles, formatExploration } from './upstream/features/overview/regions'
import { nameCardPicture, profileFrameIcon, profilePictureIcon } from './upstream/domain/overviewData'
import { lookup } from './upstream/domain/names'
import { anecdoteView } from './upstream/domain/anecdotes'
import { projectResin, RESIN_CAP } from './upstream/domain/daily'
import { EMPTY_TASKS, isPending, onTodo, parseTasksDoc, rowName, taskRows } from './upstream/domain/tasks'
import { arGate } from './upstream/domain/notices'
import { parseReminderSettings } from './upstream/domain/reminderSettings'
import { resinState } from './upstream/domain/resinPlan'
import { parsePlan } from './upstream/domain/savedPlan'
import { materialTotals, planCards } from './upstream/domain/plan'
import { domainDay, tomorrowDay, plannerBag } from './upstream/domain/planner'
import { farmToday } from './upstream/domain/today'
import { shortBySource, blossomText, freeText, tomorrowLine } from './upstream/features/overview/resinText'
import { formatDateTime, formatMonthDay, formatTime, formatNumber, maskUid } from './upstream/lib/format'

// 账号与快照均由外层选择，缺少原文的历史快照仍可查看当时的数量。
const props = defineProps({ snapshot: Object, snapshots: Array, latest: Boolean, account: Object, path: String, uid: Number, revision: Number })
const emit = defineEmits(['select', 'navigate'])
// 导出锁定点击时的快照；切换账号或卸载时取消，避免慢响应下载成另一份数据。
const exporting = ref(false)
const exportStatus = ref('')
const exportError = ref(false)
const exportDisabled = computed(() => !props.snapshot ? text.overview.exportNoSnapshot : !props.snapshot.hasRaw ? text.overview.exportSummaryOnly : '')
let exportRequest
watch([() => props.path, () => props.uid, () => props.snapshot?.id], () => {
  exportRequest?.abort(); exportRequest = null; exporting.value = false; exportStatus.value = ''
})
onBeforeUnmount(() => exportRequest?.abort())
async function exportGood() {
  if (exportDisabled.value || exporting.value) return
  const snapshot = props.snapshot
  const request = new AbortController()
  exportRequest = request; exporting.value = true; exportStatus.value = ''; exportError.value = false
  try {
    const raw = await getData('export', { id:snapshot.id, path:props.path }, request.signal)
    if (request.signal.aborted) return
    if (!raw) throw Error(text.overview.exportSummaryOnly)
    const file = goodFile(raw, 'Moongazer')
    const url = URL.createObjectURL(new Blob([file.json], { type:'application/json;charset=utf-8' }))
    const link = document.createElement('a')
    const date = new Date(snapshot.takenAt)
    const day = [date.getFullYear(), String(date.getMonth()+1).padStart(2,'0'), String(date.getDate()).padStart(2,'0')].join('-')
    link.href = url; link.download = `GOOD_${day}.json`
    document.body.append(link); link.click(); link.remove()
    // 浏览器接管下载后再回收地址，避免下载尚未开始就释放。
    setTimeout(() => URL.revokeObjectURL(url), 1000)
    exportStatus.value = text.overview.exportSuccess(file.characters, file.weapons, file.artifacts)
  } catch (error) {
    if (!request.signal.aborted) { exportError.value = true; exportStatus.value = text.overview.exportFailed + '：' + (error.error || error.message) }
  } finally {
    if (exportRequest === request) { exportRequest = null; exporting.value = false }
  }
}
const account = computed(() => props.account)
const stats = computed(() => account.value ? accountStats(account.value) : {})
// 名片尚未加载时保持常规文字配色，加载完成后再切换到名片遮罩样式。
const namecardReady = ref(false)
watch([() => props.account?.player?.uid, () => props.account?.player?.nameCard], () => { namecardReady.value = false }, { flush: 'sync' })
// 原版身份卡按两列展示六项账号数据，姓名、头像和名片由同一份快照决定。
// 账号资料使用客户端对应的六个图标，保留两栏中的原始顺序。
const statColumns = [[['ar', Compass], ['wl', Mountain], ['achievements', Trophy]], [['maxFriendship', Heart], ['abyss', Layers], ['birthday', Cake]]]
const concealed = ref(false)
// 历史主区默认收起，仅在账号有历史记录时提供兼容入口，切换账号后恢复默认。
const historyOpen = ref(false)
watch([() => props.uid, () => props.path], () => { historyOpen.value = false })
const hasHistory = computed(() => (props.snapshots?.length ?? 0) > 1 || props.snapshots?.some(row => row.session != null))
const tiles = computed(() => {
  if (!props.snapshot) return []
  const index = props.snapshots.findIndex(s => s.id === props.snapshot.id)
  return countTiles(props.snapshot, index < 0 ? [] : props.snapshots.slice(index + 1))
})
const source = computed(() => text.overview.source(
  props.snapshot?.source === 'Moongazer' ? text.overview.autoSync : text.overview.imported,
  (props.snapshots ?? []).filter(s => s.id > 0).length
))

// 原粹树脂、宝钱、派遣和日常刷新用客户端相同的时间推算函数。
const now = ref(Date.now())
let timer
onMounted(() => { timer = setInterval(() => { now.value = Date.now() }, 30000) })
onBeforeUnmount(() => clearInterval(timer))
// 体力规划显示与日常卡相同的当前树脂数量。
const resinLabel = computed(() => {
  const info = props.account?.tasks?.resin
  return info ? projectResin(info, now.value).value + ' / ' + RESIN_CAP : text.snapshot.notRead
})
// 三张卡共享分组账号的提醒设置，打开铃铛时也能单独刷新。
const { data: reminders, error: reminderError, refresh: refreshReminders } = useMoongazerData(props, 'reminders', () => account.value ? props.uid : null, {
  parse: doc => parseReminderSettings(JSON.stringify(doc)), formatError: text.reminders.loadFailed,
})
// 按父级选中的快照决定是否显示最新待办和体力规划，等候新原文时保留已展开的卡片。
const latestUid = () => props.latest && account.value ? props.uid : null
const { data: taskDoc, error: taskError } = useMoongazerData(props, 'tasks', latestUid, {
  initial: EMPTY_TASKS, parse: doc => parseTasksDoc(JSON.stringify(doc)),
})
const hideDone = ref(false)
// 待办分类只过滤当前视图，角标统计所有未完成项。
const todoTab = ref('all')
// 区服公告与账号、目录一起切换，公告补充快照暂未收录的当前活动。
const { data: noticeList, loading: noticesLoading, error: noticesError } = useMoongazerData(props, 'notices', () => account.value ? props.uid : null)
const notices = computed(() => noticeList.value?.notices ?? [])
const openedNotice = ref(null)
watch(() => [props.uid,props.path], () => { openedNotice.value = null })
const visibleTodos = computed(() => account.value ? taskRows(account.value, taskDoc.value, now.value, notices.value).filter(onTodo) : [])
const todoGroups = { all:null, standing:'standing', events:'event', custom:'custom' }
const todoCounts = computed(() => Object.fromEntries(Object.entries(todoGroups).map(([tab,kind]) => [tab,visibleTodos.value.filter(row => (!kind || row.kind===kind) && isPending(row)).length])))
const todos = computed(() => visibleTodos.value.filter(row => (!todoGroups[todoTab.value] || row.kind===todoGroups[todoTab.value]) && !(hideDone.value && row.done)))
// 有公告的活动显示开放时间和参与条件，其余待办沿用对应类别的说明。
function taskTip(row) {
  if (row.kind === 'standing') return [text.tasks.standingTips[row.task]]
  if (row.kind !== 'event') return []
  if (!row.notice) return [text.tasks.groupTips[row.group]]
  const { start, end } = row.notice
  const rank = arGate(row.notice)
  const tip = text.tasks.noticeTip
  const lines = [tip.period(formatDateTime(start), formatDateTime(end))]
  if (rank !== undefined) lines.push(tip.rank(rank))
  lines.push(tip.open)
  return lines
}
const resin = computed(() => account.value ? resinState(account.value, now.value) : null)
// 体力规划复用养成页的背包分配和材料缺口，按今日秘境和掉落地点汇总。
const { data: plan, error: planError } = useMoongazerData(props, 'planner', latestUid, {
  parse: parsePlan, formatError: text.resinPlan.planFailed,
})
const farm = computed(() => {
  if (!plan.value?.goals.some(goal => !goal.off) || !account.value) return []
  const totals = materialTotals(planCards(plan.value, account.value, plannerBag(account.value.materials)))
  const short = shortBySource(totals)
  const names = rows => rows.map(row => lookup('materials', row.key).name).join('、')
  const day = domainDay(now.value)
  const today = farmToday(totals, day)
  // 秘境全开时没有只能留到明天的材料，与规划页使用相同开放规则。
  const tomorrow = day.allOpen !== undefined || day.weekday === 6 ? [] : farmToday(totals, tomorrowDay(now.value))
  const labels = text.resinPlan.places
  return [[labels.weekly, names(short.weeklyBoss)], [labels.domains, names(today) || (tomorrow.length ? tomorrowLine(tomorrow) : '')],
    [labels.worldBoss, names(short.worldBoss)], [labels.blossoms, blossomText(short)], [labels.free, freeText(short)]].filter(row => row[1])
})
const domainTip = computed(() => {
  const day = domainDay(now.value)
  return day.allOpen !== undefined ? text.planner.abundanceUntil(formatMonthDay(day.allOpen) + ' ' + formatTime(day.allOpen))
    : day.weekday === 6 ? text.planner.sunday : undefined
})
const regions = computed(() => account.value?.exploration ? regionTiles(account.value.exploration) : [])
const anecdotes = computed(() => account.value && anecdoteView(account.value))

// 服装与收集数由客户端解析器归并，未同步的字段保留原有留空含义。
const collection = computed(() => {
  const c = account.value?.collections ?? {}
  return ['outfits','gliders','tcgCards','recipes','blueprints','hangouts','livingBeings'].map(key => {
    const value = c[key]
    return [text.collections[key], value == null ? text.snapshot.notRead : key === 'hangouts' ? `${value.claimed} / ${value.total}` : formatNumber(value)]
  })
})
</script>

<template>
  <div class="mg-section overview-board">
    <!-- 登录来源与摘要在历史原文过期时仍有意义。 -->
    <header class="overview-heading"><div class="mg-heading"><h1>{{ text.overview.title }}</h1><small>{{ source }}</small></div><div class="overview-actions"><slot name="snapshot" /><!-- 操作收在下拉菜单，窄屏不新增整排按钮。 --><a-dropdown :trigger="['click']"><button class="mg-btn" type="button">{{ text.overview.fileMenu }} ▾</button><template #overlay><a-menu><a-menu-item key="good" :disabled="!!exportDisabled || exporting" @click="exportGood"><span :title="exportDisabled || text.overview.exportHint">{{ exporting ? text.overview.exporting : text.overview.exportGood }}</span></a-menu-item><a-menu-item key="hint" disabled><small class="good-export-hint">{{ exportDisabled || text.overview.exportHint }}</small></a-menu-item></a-menu></template></a-dropdown></div></header>
    <p v-if="exportStatus" :role="exportError ? 'alert' : 'status'">{{ exportStatus }}</p>
    <section v-if="account" class="mg-panel identity-panel">
      <div class="identity" :class="{ 'on-art': Boolean(account.player?.nameCard) && namecardReady }">
        <MoongazerIcon v-if="account.player?.nameCard" :key="account.player.nameCard" class="namecard-art" :name="nameCardPicture(account.player.nameCard)" :path="path" @ready="namecardReady = Boolean(account.player?.nameCard) && $event"/>
        <div class="portrait"><MoongazerIcon class="portrait-face" :name="profilePictureIcon(account.player?.profilePicture)" :path="path" :alt="account.player?.nickname"/>
          <MoongazerIcon v-if="account.player?.profileFrame && profileFrameIcon(account.player.profileFrame)" class="portrait-frame" :name="profileFrameIcon(account.player.profileFrame)" :path="path"/></div>
        <div class="identity-text"><strong>{{ account.player?.nickname || text.number.missing }}</strong><span v-if="account.player?.signature">{{ account.player.signature }}</span>
          <small v-if="account.player?.uid">UID {{ concealed ? maskUid(account.player.uid) : account.player.uid }}
            <button class="mg-btn mg-icon-btn mg-btn-xs ghost eye" type="button" :aria-label="concealed ? '显示 UID' : '隐藏 UID'" @click="concealed = !concealed"><component :is="concealed ? Eye : EyeOff" :size="15" /></button></small>
        </div>
      </div>
      <div class="account-stats"><dl v-for="col in statColumns" :key="col[0][0]"><div v-for="[key, icon] in col" :key="key"><dt><component :is="icon"/>{{ text.account[key] }}</dt><dd>{{ stats[key] }}</dd></div></dl></div>
    </section>
    <div class="ov-tiles">
      <component v-for="tile in tiles" :is="tile.page ? 'button' : 'div'" :key="tile.label" class="mg-card total-tile" :title="tile.hint" @click="tile.page && emit('navigate', tile.page)">
        <span class="tile-head">{{ tile.label }}<RightOutlined v-if="tile.page"/></span><strong :class="{missing: tile.hint}">{{ tile.value }}</strong>
        <small v-if="tile.change"><template v-for="(delta, i) in tile.change.deltas" :key="i">{{ i ? ' / ' : '' }}<span :class="delta.way">{{ delta.text }}</span></template> {{ tile.change.note }}</small>
      </component>
    </div>

    <!-- 日常数据随真实时间更新，挑战按当前所选快照定位赛季。 -->
    <template v-if="account">
      <OverviewToday :account="account" :snapshot="snapshot" :now="now" :uid="uid" :path="path" :reminders="reminders" :reminder-error="reminderError" @refresh="refreshReminders"/>
      <CurrentEvents :notices="notices" :now="now" :rows="visibleTodos" :fetched-at="noticeList?.fetchedAt" :loading="noticesLoading" :failed="noticeList?.failed" :error="noticesError" @open="openedNotice=$event" />
      <NoticeDetails :notice="openedNotice" :rows="visibleTodos" :path="path" :uid="uid" @close="openedNotice=null" />
      <div v-if="latest" class="mg-columns">
        <section class="mg-panel"><div class="panel-title"><h3>{{ text.tasks.todo }}</h3><div class="mg-segmented todo-tabs" role="radiogroup" :aria-label="text.tasks.tabsLabel"><button v-for="(_,key) in todoGroups" :key="key" role="radio" :aria-checked="todoTab===key" @click="todoTab=key">{{ text.tasks.tabs[key] }} <small>{{ todoCounts[key] }}</small></button></div><div class="todo-tools"><label><input v-model="hideDone" type="checkbox">隐藏已完成</label><ReminderSettings card="todo" :uid="uid" :path="path" :settings="reminders" :error="reminderError" @refresh="refreshReminders"/></div></div>
          <p v-if="taskError" role="alert">{{ taskError }}</p>
          <div v-for="row in todos" :key="row.id" class="todo-row" :class="{done:row.done}">
            <span class="todo-mark"><CheckOutlined v-if="row.done"/></span>
            <!-- 鼠标悬停或键盘聚焦名称时展示说明，普通自定义名称不增加焦点。 -->
            <a-tooltip v-if="row.kind !== 'custom'" :trigger="['hover', 'focus']">
              <template #title><div v-for="line in taskTip(row)" :key="line">{{ line }}</div></template>
              <button v-if="row.notice" type="button" class="mg-btn mg-btn-xs ghost todo-notice" @click="openedNotice=row.notice">{{ rowName(row) }}</button>
              <span v-else tabindex="0">{{ rowName(row) }}</span>
            </a-tooltip>
            <span v-else>{{ rowName(row) }}</span>
            <small>{{ row.done ? '已完成' : '待完成' }}</small>
          </div>
          <small v-if="!todos.length && !taskError">{{ text.tasks.empty }}</small>
        </section>
        <section class="mg-panel"><div class="mg-toolbar"><h3>{{ text.resinPlan.title }}</h3><button class="mg-btn" @click="emit('navigate', 'planner')">{{ text.resinPlan.openPlanner }}</button></div>
          <div class="mg-kv"><span>{{ text.daily.resin }}</span><b>{{ resinLabel }}</b></div>
          <div v-for="item in resin.items" :key="item.key" class="mg-kv"><span>{{ lookup('materials', item.key).name }}</span><b>{{ formatNumber(item.count) }}</b></div>
          <div v-for="[label, value] in farm" :key="label" class="mg-kv" :title="label === text.resinPlan.places.domains ? domainTip : undefined"><span>{{ label }}</span><b>{{ value }}</b></div>
          <small v-if="planError" role="alert">{{ planError }}</small>
          <small v-else-if="plan && !farm.length">{{ !plan.goals.length ? text.resinPlan.noPlan : plan.goals.every(goal => goal.off) ? text.resinPlan.allOff : text.resinPlan.enough }}</small>
          <div v-if="resin.training" class="mg-kv"><span>今日消耗</span><b>{{ resin.training.spent }} / {{ resin.training.goal }}</b></div>
        </section>
      </div>
      <p v-else class="mg-notice">{{ text.overview.latestOnly }} <button class="mg-btn" @click="emit('select', snapshots[0])">{{ text.overview.showLatest }}</button></p>
      <section class="mg-panel"><h3 :title="text.regions.hint">{{ text.regions.title }}</h3>
        <div class="ov-values region-values"><div v-for="area in regions" :key="area.id"><div class="region-heading"><b>{{ area.name }}</b><strong>{{ formatExploration(area.fraction) }}</strong></div><i class="meter" :class="{complete:area.fraction >= 1}"><i :style="{width:Math.min(100,(area.fraction || 0)*100)+'%'}"/></i><small>{{ area.levels }}</small><small>{{ area.offerings }}</small></div></div>
        <small v-if="!regions.length">{{ text.snapshot.notRead }}</small>
      </section>
      <section class="mg-panel"><h3>{{ text.anecdotes.title }}</h3>
        <div v-if="anecdotes" class="ov-values"><div><small>{{ text.anecdotes.recorded }}</small><b>{{ anecdotes.recorded }} / {{ anecdotes.total }}</b><small>{{ text.anecdotes.detail(anecdotes.waiting) }}</small></div>
          <div v-if="anecdotes.seals.reward"><small>{{ text.anecdotes.seals }}</small><b>{{ anecdotes.seals.reward.progress }} / {{ anecdotes.seals.reward.target }}</b></div></div>
        <small v-else>{{ text.snapshot.notRead }}</small>
      </section>
      <section class="mg-panel"><h3>{{ text.collections.title }}</h3><div class="ov-values"><div v-for="[name, value] in collection" :key="name"><small>{{ name }}</small><b>{{ value }}</b></div></div></section>
    </template>
    <!-- 历史组件按需挂载并始终使用完整账号列表，收起后停止其会话请求。 -->
    <button v-if="hasHistory" class="mg-btn mg-btn-sm ghost history-toggle" :aria-expanded="historyOpen" aria-controls="overview-history" @click="historyOpen = !historyOpen">{{ historyOpen ? '收起历史数据' : '查看历史数据' }}</button>
    <OverviewHistory v-if="hasHistory && historyOpen" id="overview-history" :snapshots="snapshots" :path="path" :revision="revision" :now="now" @select="emit('select', $event)" />
  </div>
</template>

<style scoped>
/* 账号身份卡、两列资料表与数量卡均遵循客户端的 1240 像素内容上限。 */
.overview-board { width:100%; max-width:1192px; margin-inline:auto; gap:18px; font-variant-numeric:tabular-nums }
.overview-heading { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:12px }
.overview-heading .mg-heading { gap:0 }
/* 文件操作与快照选择允许独立折行，菜单说明限制宽度。 */
.overview-actions { display:flex; flex-wrap:wrap; align-items:center; gap:8px; min-width:0; max-width:100% }
.good-export-hint { display:block; white-space:normal; max-width:min(260px,70vw) }
.overview-board h1 { font-size:20px; line-height:1.3 }
.overview-board .mg-panel { border-radius:16px; padding:16px 18px }
.overview-board .mg-columns { display:flex; flex-wrap:wrap; align-items:stretch; gap:16px }
.overview-board .mg-columns > section { flex:1 1 380px; min-width:0 }
.identity-panel { display:flex; flex-wrap:wrap; gap:16px }
.overview-board .identity-panel { padding:16px; border-radius:18px }
.identity { flex:1 1 340px; min-height:132px; min-width:0; display:flex; align-items:center; gap:14px; padding:10px 16px 10px 8px; position:relative; isolation:isolate; overflow:hidden; border-radius:14px }
.identity :deep(.namecard-art) { position:absolute; inset:0; z-index:-2; width:100%; height:100%; border:0; border-radius:0; background:none }
.identity :deep(.namecard-art img) { width:100%; height:100%; object-fit:cover }
.identity :deep(.namecard-art > span),.portrait :deep(.portrait-frame > span) { display:none }
.identity.on-art::after { content:""; position:absolute; inset:0; z-index:-1; background:linear-gradient(90deg,rgb(10 15 30 / .62),rgb(10 15 30 / .35) 55%,rgb(10 15 30 / .1)) }
.portrait { width:80px; height:80px; flex:none; position:relative; display:grid; place-items:center }
.portrait :deep(.portrait-face) { width:80px; height:80px; border:2px solid var(--mg-line); border-radius:50%; background:var(--mg-soft); color:var(--mg-muted); font-size:30px; overflow:hidden }
.portrait :deep(.portrait-face img) { width:100%; height:100%; object-fit:cover }
.portrait :deep(.portrait-frame) { position:absolute; inset:0; width:100%; height:100%; background:none; border:0 }
.identity-text { min-width:0; display:grid; gap:4px; font-size:13px; overflow-wrap:anywhere }
.identity-text strong { font-size:22px; line-height:1.3 }
.identity.on-art .identity-text { color:rgb(255 255 255 / .8); text-shadow:0 1px 2px rgb(0 0 0 / .35) }
.identity.on-art .identity-text strong { color:white }
.identity.on-art .identity-text small { color:inherit }
.eye { display:inline-flex; align-items:center; background:none; border:0; vertical-align:middle; color:inherit; padding:3px 5px }
.account-stats { flex:2 1 520px; min-width:0; display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:12px }
.account-stats dl,.ov-values > div { background:var(--mg-soft); border-radius:12px; padding:8px 14px; min-width:0 }
.account-stats dl > div,.account-stats dt,.panel-title,.todo-tools,.tile-head,.region-heading { display:flex; align-items:center; gap:10px }
.account-stats dl > div,.panel-title,.tile-head,.region-heading { justify-content:space-between }
.account-stats dl > div { min-height:34px; font-size:13px }
.account-stats dt,.tile-head,.daily-row > span,.todo-tools { color:var(--mg-muted) }
.account-stats dl { justify-content:center; display:flex; flex-direction:column; gap:2px; box-shadow:var(--mg-inset) }
.account-stats dt svg { width:16px; height:16px; flex:none }
.account-stats dd { font-weight:600 }
.ov-tiles { display:grid; gap:12px; grid-template-columns:repeat(6,minmax(0,1fr)) }
.total-tile { min-height:102px; display:flex; gap:2px; flex-direction:column; border-radius:14px; padding:14px 16px; text-align:left }
.tile-head { font-size:13px }
.total-tile strong { font-size:24px; line-height:1.3; overflow-wrap:anywhere }
.total-tile strong.missing { font-size:15px; line-height:31px; color:var(--mg-muted) }
.gain { color:var(--mg-positive) }.loss { color:var(--mg-negative,#b55c5b) }
/* 日常、挑战和待办各自在一行内显示状态，时间与数值靠右对齐。 */
.panel-title { gap:6px; min-height:30px; margin-bottom:4px }
.meter { display:block; height:5px; border-radius:5px; overflow:hidden; background:var(--mg-soft) }
.meter > i { display:block; height:100%; border-radius:inherit; background:var(--mg-accent) }
.meter.complete > i { background:var(--mg-gold,#c29b55) }
.todo-tabs { flex-wrap:wrap }
.todo-tabs button { font-size:12px }
.history-toggle { justify-self:start }
.panel-title { flex-wrap:wrap }
.todo-tools { font-size:12px }
.todo-tools label { display:inline-flex; align-items:center; gap:6px }
.todo-row { display:flex; align-items:center; gap:10px; min-height:36px; border-top:1px solid var(--mg-line); font-size:13px }
.todo-row small { margin-left:auto }.todo-row.done { color:var(--mg-muted) }
.todo-mark { display:grid; place-items:center; width:15px; height:15px; border:1px solid var(--mg-line); border-radius:4px }
.todo-notice { padding:0; border:0; background:transparent; color:inherit; text-align:left; cursor:pointer }.todo-notice:hover { color:var(--mg-accent) }
.done .todo-mark { color:var(--mg-positive); border-color:currentColor }
.ov-values { display:grid; gap:9px; grid-template-columns:repeat(auto-fit,minmax(min(100%,125px),1fr)); margin-top:10px }
.ov-values > div { padding:10px 12px }
.ov-values b,.ov-values small,.ov-challenge small { display:block }
.region-values { grid-template-columns:repeat(auto-fit,minmax(min(100%,150px),1fr)) }
.region-heading { gap:4px; font-size:13px }.region-heading strong { font-size:16px }
.region-values .meter { margin:5px 0; background:var(--mg-line) }
.region-values small { font-size:11px }
@media(max-width:1183px) { .ov-tiles { grid-template-columns:repeat(3,minmax(0,1fr)) } }
@media(max-width:540px) { .account-stats { grid-template-columns:1fr } .overview-board .mg-panel { padding:12px } .ov-tiles { gap:6px } .total-tile { padding:9px; border-radius:11px } .total-tile strong { font-size:18px } .tile-head { font-size:12px } }
</style>
