<script setup>
import { computed, ref, watch } from 'vue'
import { CheckOutlined, GiftOutlined } from '@ant-design/icons-vue'
import { DoorOpen } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import ReminderSettings from './ReminderSettings.vue'
import { text } from './upstream/i18n'
import { currentBosses, currentCommissions, currentWelkin, formatDuration, projectRealm, projectResin, ratio, realmFullNote, RESIN_CAP, transformerState } from './upstream/domain/daily'
import { nextDailyReset, serverMonthDay } from './upstream/domain/gameTime'
import { ELEMENT_ICONS } from './upstream/domain/elements'
import { lookup } from './upstream/domain/names'
import { challengeRows } from './upstream/features/overview/challengeRows'
import { formatDateTime, formatMonthDay, formatNumber, formatTime } from './upstream/lib/format'
import { domainDay } from './upstream/domain/planner'
import { currentStygian } from './upstream/domain/challenges'
import { STYGIAN_SEASONS } from './upstream/domain/overviewData'
import { fightTime, stygianSummary, timeLeft } from './upstream/features/overview/challenges'

// 日常和挑战共同使用所选快照的服务器时间，卡片中的倒计时随当前时间推进。
const props = defineProps({ account:Object, snapshot:Object, now:Number, path:String, uid:Number, reminders:Object, reminderError:String })
const emit = defineEmits(['refresh'])
// 旧挑战数据以轻量入口兼容查看，默认首页只展开日常数据。
const challengesOpen = ref(false)
const hasChallenges = computed(() => props.account?.endgame && Object.values(props.account.endgame).some(value => Array.isArray(value) ? value.length : !!value))
watch([() => props.uid, () => props.path], () => { challengesOpen.value = false })
const d = text.daily
const c = text.challenges
const dateTime = ms => formatMonthDay(ms) + ' ' + formatTime(ms)
const asOf = computed(() => d.asOf(dateTime(props.snapshot.takenAt)))
const characters = keys => keys.map(key => ({ key, ...lookup('characters', key) }))
// 提醒跟随账号分组，缺少独立 UID 的历史快照也使用同一份设置。
const cardBell = computed(() => ({ uid:props.uid, path:props.path, settings:props.reminders, error:props.reminderError }))
const percent = value => Math.min(100, Math.max(0, value * 100)) + '%'
// 与规划页共用祈愿首周的「盛材移涌」结束边界；以游戏日历日而非本地时区计算。
const abundanceEnd = computed(() => domainDay(props.now).allOpen)

// 每种日常都有独立的状态图形。缺失字段单独标记为未读取，真实零值照常显示。
const dailyRows = computed(() => {
  const tasks = props.account.tasks ?? {}
  const at = props.snapshot.takenAt
  const now = props.now
  const rows = {}
  if (tasks.resin) {
    const { value, fullAt } = projectResin(tasks.resin, now)
    rows.resin = { bar:value / RESIN_CAP, value:formatNumber(value) + ' / ' + RESIN_CAP, note:value >= RESIN_CAP ? d.resinFull : fullAt == null ? '' : d.resinFullIn(formatDuration(fullAt - now)) }
  }
  if (tasks.commissions) {
    const { finished,total,claimed,reset } = currentCommissions(tasks.commissions,at,now)
    const state = claimed ? 'claimed' : finished >= total ? 'claimable' : 'left'
    rows.commissions = { finished,total,state,value:finished+' / '+total,chip:claimed ? d.commissionsClaimed : state === 'claimable' ? d.commissionsClaimable : d.commissionsLeft(total-finished),tip:reset ? d.reset : '' }
  }
  if (tasks.realm) {
    const { limit,comfort } = tasks.realm
    const { value,fullAt,perHour } = projectRealm(tasks.realm,at,now)
    rows.realm = { bar:ratio(value,limit),value:formatNumber(value)+' / '+formatNumber(limit),
      note:value >= limit ? d.realmFull : fullAt == null ? d.realmRoom(formatNumber(limit-value)) : realmFullNote(fullAt-now),
      tip:fullAt != null && perHour != null && comfort != null ? d.realmRateTip(formatNumber(comfort),perHour) : '' }
  }
  if (tasks.weeklyBosses) {
    const { left,limit,used,reset } = currentBosses(tasks.weeklyBosses,at,now)
    rows.bosses = { limit,used,value:d.bossesLeft(left,limit),tip:reset ? d.reset : '' }
  }
  if (tasks.expeditions) {
    const members = tasks.expeditions.map(e => ({ ...e, done:e.doneAt <= now, entry:e.character ? lookup('characters',e.character) : null }))
    rows.expeditions = { members,value:members.length ? d.expeditionsDone(members.filter(m=>m.done).length,members.length) : '' }
  }
  if (tasks.transformer) {
    const { ready,progress } = transformerState(tasks.transformer,now)
    rows.transformer = { bar:progress, muted:!ready, value:ready ? d.transformerReady : d.transformerCooling,
      note:ready ? d.transformerReadySince : d.transformerReadyAt(dateTime(tasks.transformer.readyAt)) }
  }
  if (tasks.welkin) {
    const { days,endsAt,claimedToday } = currentWelkin(tasks.welkin.days,at,now)
    rows.welkin = { value:days ? d.welkinDays(days) : d.welkinNone, state:claimedToday ? 'claimed' : 'left',chip:days ? (claimedToday ? d.welkinClaimed : d.welkinUnclaimed) : '',
      tip:days ? d.welkinUntil(serverMonthDay(endsAt)) + '\n' + d.welkinGuess(formatTime(nextDailyReset(now))) : '' }
  }
  return ['resin','commissions','realm','bosses','expeditions','transformer','welkin'].map(key => ({key, label:d[key], missing:!rows[key],...rows[key]}))
})

// 进度指本赛季剩余时间。深渊祝福、剧诗演员及三队阵容保留客户端记录顺序。
// 仅替换幽境行，继续复用其他挑战；按真实时间定位本期，旧快照不能冒充本期未挑战。
function stygianRow() {
  const records = props.account.endgame?.stygian
  const period = currentStygian(records, STYGIAN_SEASONS, props.now, props.account.events)
  const { begin, end, opens, season, enemies, record, cleared } = period
  const row = { name:c.stygian, stygian:true, seasonName:season?.name, enemies, opens, start:begin, end, teams:[], facts:[] }
  if (opens != null) {
    const hours = Math.max(1, Math.floor((opens - props.now) / 3600000))
    return { ...row, left:hours >= 24 ? c.opensInDays(Math.floor(hours / 24)) : c.opensInHours(hours), facts:[{ value:c.notOpen }] }
  }
  row.left = timeLeft(end, props.now)
  if (!record) {
    const stale = begin != null && props.snapshot.takenAt < begin
    row.facts = [{ value:stale || !props.account.endgame ? text.snapshot.notRead : records ? c.notStarted : c.stygianMissing }]
    return row
  }
  const { done, total, fastest, totalTime } = stygianSummary(record)
  row.facts = [{ label:c.best, value:c.stygianDifficulty(record.difficulty), tip:c.stygianNote(done,total) }]
  if (fastest != null) row.facts.push({ label:c.fastest, value:c.seconds(fastest) })
  if (totalTime != null) row.facts.push({ label:c.totalTime, value:fightTime(totalTime) })
  if (done < total) row.facts.push({ value:c.stygianNote(done,total) })
  return { ...row, done:cleared, teams:record.fights.map(f=>f.team).filter(team=>team.length) }
}
const challenges = computed(() => challengeRows(props.account,props.snapshot.takenAt,props.now).map((row, i) => i === 2 ? stygianRow() : row).map(row => ({
  ...row, share:row.start != null && row.end > row.start ? (row.end-props.now)/(row.end-row.start) : null,
  groups:row.cast ? ['guests','openers'].map(key=>({key,members:characters(row.cast[key])})) : [],
  teams:row.teams.map(characters)
})))
</script>

<template>
  <div class="today-pair">
    <!-- 统一列宽确保树脂、宝钱与质变仪的横条同起同止，数值与说明紧邻。 -->
    <section class="mg-panel today-card daily-card">
      <header><h3>{{ d.title }}</h3><small>{{ asOf }}</small><ReminderSettings card="daily" v-bind="cardBell" @refresh="emit('refresh')"/></header>
      <div class="daily-grid">
        <div v-for="r in dailyRows" :key="r.key" class="daily-line" :title="r.tip || (r.missing && r.key === 'commissions' ? d.commissionsNotRead : '')">
          <span class="daily-label">{{ r.label }}</span>
          <span v-if="r.missing" class="muted">{{ text.snapshot.notRead }}</span>
          <span v-else-if="r.bar != null" class="bar" :class="{mutedBar:r.muted}"><i :style="{width:percent(r.bar)}"/></span>
          <div v-else-if="r.key === 'commissions'" class="inline-states">
            <i v-for="n in r.total" :key="n" class="pip" :class="{filled:n <= r.finished}"/>
            <span class="chip" :class="r.state"><CheckOutlined v-if="r.state==='claimed'"/><GiftOutlined v-else-if="r.state==='claimable'"/>{{ r.chip }}</span>
          </div>
          <div v-else-if="r.key === 'bosses'" class="inline-states"><i v-for="n in r.limit" :key="n" class="boss-slot" :class="{filled:n > r.used}"/><small>{{ d.bossesUsed(r.used) }}</small></div>
          <div v-else-if="r.key === 'expeditions'" class="expeditions">
            <span v-if="!r.members.length" class="muted">{{ d.noExpeditions }}</span>
            <span v-for="(member,i) in r.members" :key="i" class="expedition" :class="{done:member.done}" :title="(member.entry?.name ?? '')+' '+formatDateTime(member.doneAt)">
              <span class="expedition-face"><MoongazerIcon :name="member.entry?.icon" :alt="member.entry?.name" :path="path"/><b v-if="member.done" class="done-badge"><CheckOutlined/></b></span>
              <small>{{ member.done ? d.expeditionDone : formatTime(member.doneAt) }}</small>
            </span>
          </div>
          <span v-else-if="r.chip" class="chip" :class="r.state"><CheckOutlined v-if="r.state==='claimed'"/>{{ r.chip }}</span>
          <span v-if="!r.missing" class="daily-value">{{ r.value }}<small v-if="r.note">{{ r.note }}</small></span>
        </div>
      </div>
    </section>
    <!-- 三个挑战均分卡片剩余高度，日期进度、成绩和演员分行展示。 -->
    <button v-if="hasChallenges" type="button" class="mg-btn mg-btn-sm ghost challenge-toggle" :aria-expanded="challengesOpen" aria-controls="overview-challenges" @click="challengesOpen = !challengesOpen">{{ challengesOpen ? '收起挑战记录' : '查看挑战记录' }}</button>
    <section v-if="hasChallenges && challengesOpen" id="overview-challenges" class="mg-panel today-card challenge-card">
      <header><h3>{{ c.title }}</h3><small>{{ asOf }}</small><ReminderSettings card="challenges" v-bind="cardBell" @refresh="emit('refresh')"/></header>
      <article v-for="row in challenges" :key="row.name" class="challenge-line">
        <div class="season"><b>{{ row.name }}</b><span v-if="row.share != null" class="bar"><i :style="{width:percent(row.share)}"/></span><small v-if="row.left" :title="row.opens ? c.opensAt(dateTime(row.opens)) : row.end && c.endsAt(serverMonthDay(row.end))">{{ row.left }}</small></div>
        <!-- 空档展示下一期素材，名称始终可读，不仅依赖头像悬停提示。 -->
        <small v-if="row.seasonName">{{ row.opens ? c.nextSeason(row.seasonName) : row.seasonName }}</small>
        <div v-if="row.enemies?.length" class="stygian-enemies"><span v-for="(enemy,i) in row.enemies" :key="i"><MoongazerIcon :name="enemy.icon" :alt="enemy.name" :path="path"/><small>{{ enemy.name }}</small></span></div>
        <small v-if="row.opens">{{ c.opensAt(dateTime(row.opens)) }}</small>
        <div class="facts"><span v-for="fact in row.facts" :key="fact.label ?? fact.value" :title="fact.tip"><small v-if="fact.label">{{ fact.label }}</small><i v-if="fact.star" class="star">✦</i><b>{{ fact.value }}</b></span>
          <span v-if="row.acts" class="acts"><i v-for="(state,i) in row.acts" :key="i" :class="state" :title="c.actStates[state](i+1)">{{ state==='ahead' ? '' : '★' }}</i></span>
          <b v-if="row.done" class="cleared"><i class="done-badge"><CheckOutlined/></i>{{ c.done }}</b>
        </div>
        <div v-if="row.blessing || row.cast || row.teams.length" class="cast" :class="{ 'stygian-teams':row.stygian }">
          <span v-if="row.blessing" class="blessing" :title="row.blessing.name+'\n'+row.blessing.text"><i>☾</i><span>{{ c.blessing }} · <b>{{ row.blessing.name }}</b></span></span>
          <template v-if="row.cast">
            <span class="cast-group"><small>{{ c.elements }}</small><MoongazerIcon v-for="element in row.cast.elements" :key="element" class="element-icon" :name="ELEMENT_ICONS[element]" :alt="text.game.elementLong(text.game.elements[element])" :path="path" glyph/></span>
            <span v-for="group in row.groups" :key="group.key" :class="['cast-group',group.key]"><small>{{ c[group.key] }}</small><MoongazerIcon v-for="member in group.members" :key="member.key" class="cast-face" :name="member.icon" :alt="member.name" :path="path"/></span>
          </template>
          <span v-for="(team,i) in row.teams" :key="i" class="cast-group team"><MoongazerIcon v-for="member in team" :key="member.key" class="cast-face" :name="member.icon" :alt="member.name" :path="path"/></span>
        </div>
      </article>
    </section>
    <!-- 全开放提示与规划页共享文案和结束时刻，活动结束后自动隐藏。 -->
    <section v-if="abundanceEnd !== undefined" class="mg-panel today-card abundance-card" :title="text.planner.abundanceUntil(dateTime(abundanceEnd))">
      <h3><DoorOpen :size="20" aria-hidden="true"/> {{ text.planner.allOpen }}</h3>
      <small>{{ text.planner.abundance }} · {{ text.planner.until(dateTime(abundanceEnd)) }}</small>
    </section>
  </div>
</template>

<style scoped>
/* 与客户端同宽断点和卡片内边距。子网格使日常各行共享同一数值列。 */
.today-pair { display:flex; flex-wrap:wrap; gap:16px; align-items:stretch }
.challenge-toggle { align-self:flex-start }
.today-pair .today-card { flex:1 1 380px; display:flex; flex-direction:column; gap:0; align-content:normal; min-width:0; padding:14px 18px 8px; border-radius:16px }
.abundance-card { flex-basis:100% !important; gap:8px !important; background:var(--mg-field) !important; border:1px solid var(--mg-field-line) }
.abundance-card h3 { display:flex; align-items:center; gap:8px; color:var(--mg-accent) }
.today-card header { display:flex; align-items:center; flex-wrap:wrap; min-height:42px; gap:8px; padding-bottom:6px }
.today-card header h3 { margin-right:auto; font-size:15px }
.today-card small,.muted,.daily-label { color:var(--mg-muted) }
.today-card header :deep(.reminder-bell) { width:36px; height:36px; border-radius:9px; background:var(--mg-soft); color:var(--mg-accent) }
.daily-grid { display:grid; grid-template-columns:minmax(76px,max-content) minmax(0,1fr) auto; column-gap:14px }
.daily-line { grid-column:1/-1; display:grid; grid-template-columns:subgrid; align-items:center; min-height:46px; padding:6px 0; border-top:1px solid var(--mg-separator,var(--mg-line)); font-size:13px }
.daily-value { grid-column:3; font-weight:600; text-align:right; white-space:nowrap }
.daily-value small { display:block; line-height:1.25; font-size:11px; font-weight:400 }
.bar { display:block; height:6px; min-width:0; overflow:hidden; background:var(--mg-field-line); border-radius:9px }
.bar i { display:block; height:100%; border-radius:inherit; background:var(--mg-brand,var(--mg-accent)) }
.bar.mutedBar i { background:var(--mg-muted) }
.inline-states,.chip,.expeditions,.cast-group,.cleared,.blessing,.facts > span,.acts { display:inline-flex; align-items:center }
.inline-states { gap:6px; flex-wrap:wrap }
.pip,.boss-slot { display:inline-block; flex:none; width:14px; height:14px; border:2px solid var(--mg-field-line); border-radius:20px }
.boss-slot { width:26px; height:10px; border-width:1px }
.filled { background:var(--mg-brand); border-color:var(--mg-brand) }
.chip { justify-self:start; width:fit-content; gap:4px; border-radius:20px; padding:1px 8px; white-space:nowrap; font-size:12px; color:var(--mg-muted); background:var(--mg-soft) }
.inline-states .chip { margin-left:4px }
.chip.claimed { background:var(--mg-tint); color:var(--mg-accent) }
.chip.claimable { color:var(--mg-gold); background:color-mix(in srgb,var(--mg-gold) 14%, transparent) }
.expeditions { flex-wrap:wrap; gap:10px; padding:2px 0 }
.expedition { display:grid; justify-items:center; gap:2px }
.expedition-face { position:relative; display:inline-flex }
.expedition-face :deep(.mg-game-icon) { width:30px; height:30px; border:2px solid var(--mg-field-line); border-radius:50%; font-size:12px }
.expedition.done :deep(.mg-game-icon) { border-color:var(--mg-positive) }
.expedition small { font-size:10px; white-space:nowrap }.expedition.done small {color:var(--mg-accent)}
.done-badge { display:inline-grid; place-items:center; width:14px; height:14px; border-radius:50%; background:var(--mg-positive); color:white; font-size:9px }
.expedition .done-badge { position:absolute; bottom:-1px; right:-3px }
/* 挑战名称及剩余时间列固定，使三项赛季进度条完全对齐。 */
.challenge-line { display:flex; flex:1; flex-direction:column; justify-content:center; gap:8px; padding:10px 0; border-top:1px solid var(--mg-separator,var(--mg-line)) }
.season { display:flex; align-items:center; gap:12px }
.season b { flex:none; width:96px; font-size:14px }
.season .bar { flex:1; min-width:40px }
.season small { margin-left:auto; min-width:6em; text-align:right; white-space:nowrap }
.facts,.cast { display:flex; align-items:center; flex-wrap:wrap; gap:6px 14px }
.facts { font-size:13px }.facts > span { gap:6px }
.star { color:var(--mg-gold); font-style:normal; font-size:15px }
.cleared { gap:4px; margin-left:auto; color:var(--mg-positive); font-size:12px }
.facts > .acts { gap:2px }.acts i { width:16px; height:16px; display:grid; place-items:center; border:1px solid var(--mg-field-line); border-radius:4px; color:var(--mg-gold); font-size:10px; font-style:normal }
.acts .starred,.acts .passed { background:var(--mg-tint); border-color:transparent }.acts .passed { color:var(--mg-muted) }
.cast { gap:8px 16px }
.cast-group { gap:4px; max-width:100%; flex-wrap:wrap }.cast-group small { margin-right:2px }
.cast-group :deep(.element-icon) { width:20px; height:20px; border:0; background:transparent }
.cast-group :deep(.cast-face) { width:26px; height:26px; border-radius:50%; border:1px solid var(--mg-field-line); font-size:11px }
.guests :deep(.cast-face) { border-color:var(--mg-gold); background:var(--mg-gold-bg,var(--mg-soft)) }
.team + .team { border-left:1px solid var(--mg-line); padding-left:10px }
/* 三队永远同排，各队均分可用宽度，窄卡以头像重叠代替换行。 */
.stygian-teams { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:8px }
.stygian-teams .team { display:flex; flex-wrap:nowrap; min-width:0; gap:0; padding:0; border:0 }
.stygian-teams .team :deep(.cast-face) { flex:0 1 26px; min-width:0; overflow:visible }
.stygian-teams .team :deep(.cast-face img) { min-width:26px; border-radius:50%; background:var(--mg-panel) }
.stygian-enemies { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:8px }
.stygian-enemies > span { display:flex; align-items:center; gap:5px; min-width:0 }
.stygian-enemies :deep(.mg-game-icon) { width:32px; height:32px; flex:none }
.stygian-enemies small { font-size:11px; overflow-wrap:anywhere }
.blessing { gap:8px; color:var(--mg-muted); font-size:13px }.blessing b { color:var(--mg-text); font-weight:500 }
.blessing i { display:grid; place-items:center; width:26px; height:26px; border-radius:50%; background:var(--mg-soft); border:1px solid var(--mg-line); color:var(--mg-accent); font-size:16px; font-style:normal }
@media(max-width:540px) { .today-pair .today-card { padding:12px 12px 6px } .daily-grid { grid-template-columns:minmax(60px,max-content) minmax(0,1fr) auto; column-gap:7px } .inline-states,.expeditions { gap:4px } .daily-value small { white-space:normal } .season { gap:7px } .season b { width:auto } .cast-group { gap:3px } }
</style>
