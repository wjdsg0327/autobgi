<template>
  <!-- 父页提供标题旁容器后挂载紧凑统计，未接线时保留父页现有统计。 -->
  <Teleport v-if="headTarget" :to="headTarget">
    <div class="ach-head-stats">
      <div><small>{{ t.todo }}</small><b>{{ t.todoValue(view.total - view.done) }}</b></div>
      <div class="gold"><small>{{ t.primogemsLeft }}</small><b>{{ formatNumber(view.primogems.total - view.primogems.earned) }}</b></div>
    </div>
  </Teleport>
  <!-- 完成状态和搜索先作用于全部成就，再选分类；同一系列的各档显示在一张卡中。 -->
  <p v-if="view.newer" class="mg-notice">{{ text.collection.newer(view.newer) }}</p>
  <div class="ach-tools"><div class="mg-chips"><button v-for="key in ['all','done','todo']" :key="key" class="mg-chip" :aria-pressed="state===key" @click="state=key">{{ text.achievementPage.filters[key] }} <small>{{ formatNumber(counts[key]) }}</small></button></div>
    <div class="mg-toolbar"><label>{{ t.byVersion ?? '版本' }} <select v-model="version"><option :value="null">{{ t.allVersions ?? '全部版本' }}</option><option v-for="v in ACHIEVEMENT_VERSIONS" :key="v" :value="v">{{ v }}</option></select></label>
    <label>{{ t.sort }} <select v-model="sort"><option value="game">{{ t.sorts.game }}</option><option value="recent">{{ t.sorts.recent }}</option></select></label>
    <input type="search" v-model="query" :aria-label="t.search" :placeholder="t.search"><label><input type="checkbox" v-model="hiddenShown"> {{ t.hiddenShown }}</label>
    <small aria-live="polite">{{ t.shown(shownCount, view.total) }}</small><button v-if="filtered" type="button" class="mg-btn" @click="reset">{{ text.collection.clear ?? '清除筛选' }}</button></div></div>
  <div class="ach-layout">
    <nav class="mg-panel ach-goals" aria-label="成就分类">
      <button v-for="g in goals" :key="g.id ?? 'all'" :aria-pressed="shownGoal === g.id" @click="goal=g.id">
        <span><MoongazerIcon v-if="g.icon" :name="g.icon" :alt="g.name" :path="path" /><TrophyOutlined v-else /><b>{{ g.name }}</b><small>{{ formatNumber(g.done) }} / {{ formatNumber(g.total) }}</small></span>
        <progress :max="g.total || 1" :value="g.done" />
      </button>
    </nav>
    <div class="ach-body">
      <article v-for="series in portion" :key="series.rows[0].info.id" class="mg-panel series-card">
        <div v-for="(row,i) in series.rows" :key="row.info.id" class="tier" :class="{finished:row.done}">
          <span class="check" :aria-label="row.done ? '已完成':'未完成'"><CheckOutlined v-if="row.done" /></span>
          <span class="reward" :aria-label="'原石 '+row.info.primogems"><MoongazerIcon :name="primogem.icon" :alt="primogem.name" :path="path" glyph />{{ row.info.primogems }}</span>
          <div><div class="tags"><strong>{{ row.info.title }}</strong><small v-if="!i && row.info.quest" class="quest">{{ text.achievementPage.quest[row.info.quest] }}</small><small v-if="row.info.hidden">隐藏</small><small v-if="!i && shownGoal == null">{{ goalNames.get(series.goal) }}</small><small v-if="row.info.version && (!i || row.info.version !== series.rows[0].info.version)" :title="text.achievementPage.version(row.info.version)">{{ row.info.version }}</small>
            <a v-if="!i" :href="'https://search.bilibili.com/all?keyword='+encodeURIComponent(text.achievementPage.searchKeyword(row.info.title))" target="_blank" rel="noopener noreferrer" :aria-label="text.achievementPage.searchVideo(row.info.title)" :title="text.achievementPage.searchVideo(row.info.title)"><Search :size="13" /></a></div>
            <p>{{ row.info.desc }}</p></div>
          <!-- 当前档位可显示零进度，已完成的末档同时保留完成时间。 -->
          <small v-if="row.current !== undefined || (row.done && row.at != null)" class="ach-at">
            <span v-if="row.current !== undefined" :title="row.done ? '游戏记录计数' : '当前进度'">{{ formatNumber(row.current) }} / {{ formatNumber(row.shownTarget) }}</span>
            <span v-if="row.done && row.at != null">{{ formatDateTime(row.at) }}</span>
          </small>
        </div>
      </article>
      <p v-if="!shown.length" class="mg-notice">{{ text.achievementPage.none }}</p>
      <button v-if="limit < shown.length" ref="more" class="mg-btn" @click="limit+=48">显示更多成就</button>
    </div>
  </div>
</template>
<script setup>
import { computed, ref, watch } from 'vue'
import { Check as CheckOutlined, Trophy as TrophyOutlined, Search } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import { ACHIEVEMENT_GOALS, ACHIEVEMENT_VERSIONS, listedSeries, filterCounts } from './upstream/domain/achievements'
import { lookup } from './upstream/domain/names'
import { formatDateTime, formatNumber } from './upstream/lib/format'
import { text } from './upstream/i18n'

// 标题与快照时间归父页管理，headTarget 仅接收标题旁统计容器的选择器。
const props=defineProps({ view:Object,path:String,headTarget:String,initialQuery:String })
const emit=defineEmits(['query-consumed'])
const t=text.achievementPage
const state=ref('all'), goal=ref(null), version=ref(null), query=ref(props.initialQuery ?? ''), sort=ref('game'), hiddenShown=ref(false), limit=ref(48), more=ref(null)
watch(() => props.initialQuery, value => { if (value) { query.value=value; emit('query-consumed') } })
// 清除筛选同时恢复版本、分类、状态、搜索和隐藏项，排序保持用户选择。
const filtered=computed(()=>state.value!=='all' || goal.value!==null || version.value!==null || query.value!=='' || hiddenShown.value)
function reset() {
  state.value='all';goal.value=null;version.value=null;query.value='';hiddenShown.value=false
}
const primogem=lookup('materials','Primogem')
const goalNames=new Map(ACHIEVEMENT_GOALS.map(g=>[g.id,g.name]))
// 展示分类随快照和筛选实时回退，避免切换账号后仍停在空分类。
const listing=computed(()=>listedSeries(props.view,{goal:goal.value,filter:state.value,version:version.value,query:query.value,hiddenShown:hiddenShown.value,sort:sort.value}))
const shownGoal=computed(()=>listing.value.goal)
const counts=computed(()=>filterCounts(props.view,shownGoal.value))
const goals=computed(()=>{
  return [{id:null,name:'全部分类',done:props.view.done,total:props.view.total},...ACHIEVEMENT_GOALS.filter(g=>listing.value.hits.has(g.id)).map(g=>({...g,...props.view.goals.get(g.id)}))]
})
const shown=computed(()=>listing.value.series)
const shownCount=computed(()=>shown.value.reduce((count,series)=>count+series.rows.length,0))
const portion=computed(()=>shown.value.slice(0,limit.value))
// 搜索条件变化时退回首批，原分类被筛掉时回到全部分类。
watch([() => props.view,state,shownGoal,version,query,sort,hiddenShown],()=>{limit.value=48})
watch(more,(node,old,cleanup)=>{
  if (!node || !window.IntersectionObserver) return
  const observer=new IntersectionObserver(([item])=>{if(item.isIntersecting) limit.value+=48},{rootMargin:'160px'})
  observer.observe(node);cleanup(()=>observer.disconnect())
})
</script>
<style scoped>
/* 标题旁统计使用分隔线和紧凑字号，窄屏允许换行。 */
.ach-head-stats { display:flex; flex-wrap:wrap; align-items:center; gap:16px }
.ach-head-stats > div { display:grid; gap:2px; padding-left:16px; border-left:1px solid var(--mg-line) }
.ach-head-stats small { color:var(--mg-muted); font-size:11px }
.ach-head-stats b { font-size:16px; font-variant-numeric:tabular-nums }
.ach-head-stats .gold b { color:var(--mg-gold) }
/* 原版分类在宽屏显示独立的进度栏，窄屏保留一行可横向触摸的分类。 */
.ach-tools,.ach-goals button > span,.tags { display:flex; align-items:center; gap:7px }
.ach-tools { flex-wrap:wrap; justify-content:space-between; gap:12px }
.ach-tools .mg-chip { border-radius:24px }
.ach-tools .mg-chip[aria-pressed=true] small { color:inherit; opacity:.8 }
.ach-layout { display:grid; grid-template-columns:minmax(210px,28%) minmax(0,1fr); align-items:start; gap:16px }
.ach-goals { position:sticky; top:16px; max-height:calc(100dvh - 114px); overflow:auto; display:grid; gap:4px; padding:7px; border:1px solid var(--mg-inset-line); background:var(--mg-inset-bg); box-shadow:var(--mg-inset-shadow); backdrop-filter:none; -webkit-backdrop-filter:none; scrollbar-width:thin }
.ach-goals button { display:block; width:100%; border:1px solid transparent; border-radius:9px; padding:9px; background:transparent; text-align:left; color:var(--mg-text) }
.ach-goals button[aria-pressed=true] { background:var(--mg-control-hover); border-color:var(--mg-inset-line) }
.ach-goals .mg-item-icon,.ach-goals svg { width:23px; height:23px; font-size:16px; background:transparent; color:var(--mg-accent) }
.ach-goals button b { flex:1; font-size:13px; font-weight:500 }
.ach-goals button small { white-space:nowrap }
.ach-goals progress { width:100%; height:4px; display:block; margin-top:5px; accent-color:var(--mg-accent) }
.ach-body { display:grid; gap:8px }
.ach-body .series-card { padding:0; overflow:hidden }
.tier { display:grid; grid-template-columns:26px 53px minmax(0,1fr) auto; align-items:center; gap:12px; padding:11px 13px; font-size:13px }
.tier + .tier { border-top:1px solid var(--mg-line) }
.tier p,.ach-at { color:var(--mg-muted) }
.ach-at { display:grid; text-align:right; font-variant-numeric:tabular-nums; font-size:11px }
.tags { flex-wrap:wrap; gap:5px; margin-bottom:2px }
.tags small { border:1px solid var(--mg-line); padding:0 6px; font-size:11px; border-radius:12px }
.tags .quest { color:var(--mg-accent); background:var(--mg-tint); border-color:transparent }
.tags a { display:grid; place-items:center; width:20px; height:20px; border-radius:5px; color:var(--mg-muted) }
.tags a:hover { color:var(--mg-text); background:var(--mg-soft) }
.check,.reward { display:inline-flex; align-items:center; justify-content:center; font-weight:600 }
.check { border:2px solid var(--mg-line); width:25px; height:25px; border-radius:50% }
.check svg { width:14px; height:14px; stroke-width:3 }
.reward { border:1px solid var(--mg-accent); border-radius:6px; color:var(--mg-accent); gap:2px; font-size:12px }
.reward .mg-item-icon { width:14px; height:14px }
.finished .check,.finished .reward { background:var(--mg-accent); border-color:var(--mg-accent); color:var(--mg-on-accent,white) }
@media(max-width:850px) {
 .ach-layout { grid-template-columns:minmax(0,1fr) }.ach-goals { position:static; display:flex; overflow:auto; max-height:none }.ach-goals button { flex:none }.ach-goals button small { font-size:10px }
 .tier { grid-template-columns:21px 42px minmax(0,1fr); gap:7px }.check { width:20px;height:20px }.ach-at { grid-column:3;text-align:left }
}
</style>
