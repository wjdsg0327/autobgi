<template>
 <section class="mg-work collect">
  <div v-if="part"><button class="back-link" @click="open('')"><LeftOutlined /> 收集</button></div>
  <header class="collect-head">
   <div class="mg-heading">
    <!-- 即使快照里没有旅闻，标题旁的机制说明仍然可读。 -->
    <div class="collect-title"><h1>{{ active?.title || '收集' }}</h1>
     <template v-if="part === 'anecdotes'"><AnecdoteHelp v-if="anecdotes" kind="lauma" :view="anecdotes" /><AnecdoteHelp kind="rules" /></template>
     </div>
    <small>{{ [pageSummary,takenAt && text.characters.snapshotAt(formatDateTime(takenAt)),!part && text.collection.hint].filter(Boolean).join(' · ') }}</small>
   </div>
   <!-- 挂载点先于子页渲染，成就和圣牌将紧凑统计传送到标题旁。 -->
   <div :id="headId" class="collect-head-stats" />
  </header>
   <!-- 导航卡显示图标、完成量和进度，新旧快照各自标示读取状态。 -->
  <div v-if="!part" class="collect-sheets"><button class="mg-card mg-sheet" v-for="sheet in sheets" :key="sheet.id" @click="open(sheet.id)">
   <span class="sheet-head"><span class="sheet-symbol">
    <MoongazerIcon v-if="sheet.id === 'arcana'" :name="ARCANA_BACK" :alt="sheet.title" :path="path" class="arcana-symbol" glyph />
    <component v-else :is="symbols[sheet.id]" />
   </span>{{ sheet.title }}<RightOutlined /></span>
   <template v-if="sheet.view"><span v-if="sheet.done != null" class="sheet-status"><span><b>{{ formatNumber(sheet.done) }}</b> / {{ formatNumber(sheet.total) }}</span><small>{{ text.collection.percent(sheet.done,sheet.total) }}</small></span>
    <span v-if="sheet.done != null" class="collect-meter"><i :style="{width:text.collection.percent(sheet.done,sheet.total)}"></i></span><small>{{ sheet.id === 'achievements' ? text.collection.achievementsLeft(achievements.primogems.total-achievements.primogems.earned) : sheet.summary }}</small></template>
   <small v-else>未读取到</small>
  </button></div>
   <ArcanaSheet v-else-if="part === 'arcana'" :view="arcana" :path="path" :uid="account.player?.uid" :head-target="`#${headId}`" />
    <template v-else-if="part === 'furnishings' && furnishingViewMode === 'codex'"><MgSegmented v-model="furnishingViewMode" :options="furnishingViewOptions" aria-label="摆设视图" /><FurnishingCodex :view="codex" :path="path" /></template>
    <FishingSheet v-else-if="part === 'fishing'" :account="account" :path="path" :head-target="`#${headId}`" />
    <QuestSheet v-else-if="part === 'quests'" :view="quests" :path="path" @achievement-search="openAchievementSearch" />
  <p v-else-if="!active?.view" class="mg-notice">此快照未读取到{{ active?.title }}。</p>
   <AchievementSheet v-else-if="part === 'achievements'" :view="achievements" :path="path" :head-target="`#${headId}`" :initial-query="achievementQuery" @query-consumed="achievementQuery=''" />
   <template v-else-if="part !== 'furnishings' || furnishingViewMode === 'sets'">
   <MgSegmented v-if="part === 'furnishings'" v-model="furnishingViewMode" :options="furnishingViewOptions" aria-label="摆设视图" />
   <p v-if="part === 'furnishings' && !furnishing.bag" class="mg-notice">{{ f.noBag }}</p><p v-if="part === 'crystals' && !crystals.realmRead" class="mg-notice">{{ s.realmNote }}</p>
   <p v-if="part === 'anecdotes' && anecdotes.newer" class="mg-notice">{{ text.collection.newer(anecdotes.newer) }}</p>
   <p v-if="part === 'anecdotes' && anecdotes.seals.reward?.full" class="mg-notice full-seals" role="status">{{ n.full(anecdotes.seals.reward.target,ANECDOTE_REWARD.primogems) }}</p>
   <div class="mg-panel collect-stats"><div v-for="[label,value,total,note] in stats" :key="label" :class="{ 'seal-stat': part === 'anecdotes' && label === n.seals }">
    <div class="stat-label"><small>{{ label }}</small><AnecdoteHelp v-if="part === 'anecdotes' && label === n.fastest" kind="how" :view="anecdotes" /></div>
    <div><b>{{ value == null ? '未读取到' : typeof value === 'number' ? formatNumber(value) : value }}</b><small v-if="total != null"> / {{ formatNumber(total) }}</small></div>
    <span v-if="total" class="collect-meter"><i :style="{width:text.collection.percent(value ?? 0,total)}"></i></span><small v-if="note">{{ note }}</small></div></div>
   <div class="collect-tools">
    <div v-if="part === 'furnishings'" class="mg-chips"><button v-for="(name,key) in f.views" :key="key" class="mg-chip" :aria-pressed="furnMode === key" @click="furnMode=key">{{ name }}</button></div>
    <!-- 各地区按同一快照计数，保留未解锁地区的查看入口。 -->
    <div v-else-if="part === 'anecdotes'" class="mg-chips story-areas" role="group" :aria-label="n.areas">
     <button v-for="area in storyAreas" :key="area.id ?? 'all'" type="button" class="mg-chip" :aria-pressed="group === area.id" :class="{ locked: area.locked && group !== area.id }" @click="pickStoryArea(area.id)">
      {{ area.name }} <small v-if="area.id !== null">{{ formatNumber(area.done) }}/{{ formatNumber(area.total) }}</small>
     </button>
    </div>
     <div v-else-if="groupChoices.length" class="mg-chips" aria-label="分类"><button class="mg-chip" :aria-pressed="group===null" @click="group=null">全部</button><button class="mg-chip" v-for="[id,label] in groupChoices" :key="id" :aria-pressed="group===id" @click="group=id">{{ label }}</button></div>
     <div class="mg-toolbar"><input v-model="query" type="search" :aria-label="part === 'anecdotes' ? n.search : '搜索'+active.title" :placeholder="part === 'anecdotes' ? n.search : '搜索'+active.title">
     <label v-if="part==='cooking'"><input type="checkbox" v-model="specials">{{ c.showSpecials }}</label>
     <template v-if="part==='anecdotes'"><label><input v-model="onlyTodo" type="checkbox">{{ n.onlyTodo }}</label><label><input v-model="onlyHidden" type="checkbox">{{ n.onlyHidden }}</label></template>
    </div>
   </div>
   <!-- 旅闻左列按人物定位；其他图鉴沿用游戏内各自对应的字段和显示方式。 -->
   <div :class="{'stories-layout':part==='anecdotes'}">
    <nav v-if="part==='anecdotes'" class="mg-panel story-nav" :aria-label="n.characters"><button class="all-story" :aria-pressed="chosenChar===null" @click="chosenChar=null">{{ n.allCharacters(storyCharacters.reduce((sum,g)=>sum+g.todo,0)) }}</button>
      <button v-for="g in storyCharacters" :key="g.character" :aria-label="characterName(g.character)" :title="characterName(g.character)" :aria-pressed="chosenChar===g.character" @click="chosenChar=chosenChar===g.character ? null : g.character">
       <MoongazerIcon :name="lookup('characters',g.character).icon" :alt="characterName(g.character)" :path="path" /><small>{{ characterName(g.character) }}</small><small>{{ g.done }} / {{ g.rows.filter(r=>r.status!=='absent').length }}</small>
      </button></nav>
    <p v-if="!filtered.length" class="mg-notice">{{ part === 'anecdotes' ? (storyEmptyDone ? n.none : n.noMatch) : '无符合条件的条目' }}</p>
       <div v-else-if="part==='crystals' || part==='cooking'" class="mg-table-wrap"><table class="mg-table collect-table"><thead><tr><th v-for="(label,key) in (part==='cooking' ? c.columns : s.columns)" :key="key"><template v-if="key === 'status'">{{ label }}<ColumnFilter :label="label" :options="pickOptions" :picks="status" @update:picks="status=$event" /></template><template v-else>{{ label }}</template></th></tr></thead><tbody>
       <template v-for="row in currentRows" :key="row.id"><tr>
        <template v-if="part==='crystals'"><td>{{ row.title }}</td><td>{{ row.song || '—' }}</td><td>{{ row.hint || row.region }} <a v-for="marker in (spincrystalMarkers?.[String(row.id)] || [])" :key="marker" class="mg-chip map-link" :href="crystalMapUrl(marker)" target="_blank" rel="noopener noreferrer">空荧点位</a></td></template>
         <template v-else><td><details><summary><MoongazerIcon :name="row.icon" :alt="row.title" :rarity="row.rarity" :path="path" /><b>{{ row.title }}</b></summary><p v-for="(line,i) in row.notes" :key="i">{{ line }}</p></details></td><td>{{ row.type }}</td><td>{{ row.level }}</td><td>{{ row.sources || '—' }}</td></template>
        <td><span class="mg-tag">{{ row.status }}</span></td>
       </tr>
       <!-- 特色料理紧跟对应食谱，按游戏图鉴标示角色、烹饪方式以及是否获得。 -->
       <tr v-if="part==='cooking' && specials && row.special" class="special-row">
        <td><span><MoongazerIcon :name="row.special.icon" :alt="row.special.name" :path="path" :rarity="row.rarity" :class="{unowned:row.special.had===false}"/>{{ row.special.name }} <small class="mg-tag">{{ c.special }}</small></span></td><td>{{ row.type }}</td><td>—</td><td>{{ c.specialHow(row.special.character) }}</td><td>{{ row.special.status }}</td>
       </tr></template></tbody></table></div>
    <div v-else-if="part==='anecdotes'" class="story-list" :aria-label="n.entries">
      <section v-for="{ character, entries, summary } in storyGroups" :key="character" class="mg-panel story"><header><MoongazerIcon :name="lookup('characters',character).icon" :alt="characterName(character)" :path="path" /><strong>{{ characterName(character) }}</strong><small>{{ summary }}</small></header>
       <AnecdoteEntry v-for="row in entries" :key="row.info.id" :row="row" :region="areaName(row.info.area)" />
      </section>
    </div>
    <div v-else class="furn-grid"><details v-for="row in currentRows" :key="row.id" class="mg-panel furn"><summary><MoongazerIcon :name="row.icon" :path="path" :alt="row.title"/><span><b>{{ row.title }}</b><small>{{ row.line }}</small></span><RightOutlined /></summary>
      <span class="mg-tag">{{ row.status }}</span><p v-for="(line,i) in row.notes" :key="i">{{ line }}</p></details></div>
   </div>
   <div class="mg-pager" v-if="pages > 1"><button class="mg-btn" :disabled="page===1" @click="page--">上一页</button><span>第 {{ page }} / {{ pages }} 页</span><button class="mg-btn" :disabled="page===pages" @click="page++">下一页</button></div>
  </template>
 </section>
</template>
<script setup>
import { computed, onMounted, ref, useId, watch } from 'vue'
import { getPublicData } from './client'
import { Trophy, BookOpen, ScrollText, Armchair, Disc3, CookingPot, Fish, ChevronRight as RightOutlined, ChevronLeft as LeftOutlined } from '@lucide/vue'
import FurnishingCodex from './FurnishingCodex.vue'
import { codexView } from './upstream/domain/furnishingCodex'
import QuestSheet from './QuestSheet.vue'
import FishingSheet from './FishingSheet.vue'
import { QUEST_KINDS, questView } from './upstream/domain/quests'
import AchievementSheet from './AchievementSheet.vue'
import AnecdoteEntry from './AnecdoteEntry.vue'
import AnecdoteHelp from './AnecdoteHelp.vue'
import ArcanaSheet from './ArcanaSheet.vue'
import MoongazerIcon from './MoongazerIcon.vue'
import { text } from './upstream/i18n'
import { formatDateTime, formatMonthDay, formatTime, formatNumber } from './upstream/lib/format'
import { achievementView } from './upstream/domain/achievements'
import { ARCANA, ARCANA_BACK, arcanaView } from './upstream/domain/arcana'
import { ANECDOTE_AREAS, ANECDOTE_REWARD, anecdoteView, characterName, byCharacterIn, hasAnecdoteIn, emptyMeansDone, visibleRows as visibleAnecdotes } from './upstream/domain/anecdotes'
import { FURNISHING_SETS, COMPANION_PRIMOGEMS, COMPANION_TOTAL, furnishingView, claimNeed, byCharacter } from './upstream/domain/furnishing'
import { SPINCRYSTALS, SPINCRYSTAL_AREAS, SPINCRYSTAL_STATUS, spincrystalView } from './upstream/domain/spincrystals'
import { RECIPES, SPECIAL_DISHES, cookingView, listedRecipes } from './upstream/domain/cooking'
import { fishingView } from './upstream/domain/fishing.js'
import ColumnFilter from './components/ColumnFilter.vue'
import MgSegmented from './components/MgSegmented.vue'
import { lookup } from './upstream/domain/names'

// 是否采集到与值为零有不同意义，沿用望月对各收集项的判断与进度计算。
const props = defineProps({ account:Object, path:String, takenAt:Number })
// 实例级安全标识避免多页共存时传送至其他标题。
const headId = `collect-head-${useId().replace(/[^a-zA-Z0-9_-]/g, '')}`
const codex = computed(() => codexView(props.account))
const achievements = computed(() => props.account.achievements && achievementView(props.account.achievements))
const anecdotes = computed(() => anecdoteView(props.account))
const furnishing = computed(() => props.account.collections?.furnishingSets && furnishingView(props.account))
// 可领奖套装共用同一批摆设，按最大需求量计算宝钱，避免重复统计复用摆设。
const furnishingNeed = computed(() => furnishing.value && claimNeed(furnishing.value, props.account.materials))
const crystals = computed(() => spincrystalView(props.account))
const spincrystalMarkers = ref(null)
// 公开地图索引不可用时保持收集页离线可用，并隐藏点位入口。
onMounted(async () => {
  try {
    const envelope = await getPublicData('spincrystals')
    const markers = envelope?.data?.markers
    if (markers && typeof markers === 'object') spincrystalMarkers.value = markers
  } catch { spincrystalMarkers.value = null }
})
const cooking = computed(() => cookingView(props.account))
const fishing = computed(() => fishingView(props.account))
const arcana = computed(() => arcanaView(props.account))
// 卡片只汇总快照读取到的任务类型，互斥项已在领域层合并。
const quests = computed(() => questView(props.account))
const q = text.questPage
const questCard = computed(() => {
  const view = quests.value
  const kinds = QUEST_KINDS.filter(kind => view?.kinds[kind])
  const sum = field => kinds.reduce((value, kind) => value + view.kinds[kind][field], 0)
  const summary = kinds.map(kind => {
    const { done, total } = view.kinds[kind]
    return `${q.short[kind]} ${q.progress(done, total)}`
  }).join(' · ')
  return { id: 'quests', title: q.title, view, done: sum('done'), total: sum('total'), summary }
})
const a = text.achievementPage, n = text.anecdotePage, f = text.furnishingPage, s = text.spincrystalPage, c = text.cookingPage
const sheets = computed(() => {
  const ach = achievements.value, story = anecdotes.value, furn = furnishing.value, discs = crystals.value, food = cooking.value, fish = fishing.value
  const cards = arcana.value
  return [
    {id:'achievements',title:a.title,view:ach,done:ach?.done,total:ach?.total,summary:ach && a.summary(ach.done,ach.total,ach.primogems.earned,ach.primogems.total)},
    {id:'anecdotes',title:n.title,view:story,done:story?.recorded,total:story?.total,summary:story && text.collection.anecdotesLine(story.seals.earned ?? '—',story.seals.total,n.fastestShort(story.fastest.days))},
    questCard.value,
    {id:'furnishings',title:'摆设',view:furn ?? codex.value,done:furn?.learned,total:FURNISHING_SETS.length,summary:[furn && text.collection.furnishingLine(furn.claimable * COMPANION_PRIMOGEMS),codex.value && text.collection.codexLine(codex.value.held == null ? '未读取到' : formatNumber(codex.value.held))].filter(Boolean).join(' · ')},
    {id:'crystals',title:s.title,view:discs,done:discs.placed+discs.bag,total:SPINCRYSTALS.length,summary:text.collection.spincrystalLine(discs.realmRead ? discs.placed : '未读取到',discs.bag)},
    {id:'cooking',title:c.title,view:food,done:food?.learned,total:RECIPES.length,summary:food && text.collection.cookingLine(food.mastered,food.specialsHad == null ? '未读取到' : food.specialsHad+' / '+SPECIAL_DISHES)},
    {id:'fishing',title:text.fishingPage.title,view:fish,done:fish?.done,total:fish?.rows.length,summary:fish && text.fishingPage.readyLine(fish.ready)},
    {id:'arcana',title:text.arcanaPage.title,view:cards,done:cards?.kinds,total:ARCANA.length,summary:cards && text.collection.arcanaLine(cards.copies,cards.copies-cards.kinds)},
  // 与上游一致，能获取原石的入口优先，纯图鉴随后。
  ].sort((left,right) => ['achievements','furnishings','anecdotes','quests','arcana','crystals','cooking','fishing'].indexOf(left.id) - ['achievements','furnishings','anecdotes','quests','arcana','crystals','cooking','fishing'].indexOf(right.id))
})
const part = ref(''), group = ref(null), status = ref([]), query = ref(''), achievementQuery = ref('')
const pickOptions = computed(() => stateChoices.value.map(([value, label]) => ({ value, label })))
const onlyTodo = ref(true), onlyHidden = ref(false), chosenChar = ref(null), furnMode = ref('sets'), page = ref(1)
// 套装与图鉴共享摆设入口，切换时保留各自组件的筛选和详情能力。
const furnishingViewMode = ref('sets')
const furnishingViewOptions = [{ value:'sets', label:'套装' }, { value:'codex', label:'图鉴' }]
const specials = ref(true)
const active = computed(() => sheets.value.find(sheet => sheet.id === part.value))
// 入口描述关注账号进度，进入某个收集分类后的副标题使用该分类的图鉴总数。
const pageSummary = computed(() => {
  if (part.value === 'achievements' || part.value === 'arcana') return ''
  if (!active.value?.view) return ''
  // 明细按图鉴原始条数显示，邀约结局另列。
  if (part.value === 'quests') {
    const { rows, endings } = quests.value
    return [q.summary(rows.length), endings && q.endings(endings.claimed, endings.total)].filter(Boolean).join(' · ')
  }
  if (part.value === 'anecdotes') {
    const view=anecdotes.value, last=props.account.anecdotes?.lastWish
    return [n.summary(view.total,view.hidden),view.hasLauma ? n.hasLauma : n.noLauma,
      last && n.lastWish(formatMonthDay(last)+' '+formatTime(last))].filter(Boolean).join(' · ')
  }
  if (part.value === 'cooking') return c.summary(RECIPES.length,SPECIAL_DISHES)
  if (part.value === 'crystals') return s.summary(SPINCRYSTALS.length)
  if (part.value === 'furnishings') {
    const outdoor = FURNISHING_SETS.filter(set => set.outdoor).length
    return f.summary(FURNISHING_SETS.length,FURNISHING_SETS.length-outdoor,outdoor)
  }
  return active.value.summary
})
function open(id) {
  part.value = id === 'codex' ? 'furnishings' : id; group.value = null; status.value = []; query.value = ''
  furnishingViewMode.value = id === 'codex' ? 'codex' : 'sets'
  onlyHidden.value = false; onlyTodo.value = true; chosenChar.value = null; furnMode.value = 'sets'; page.value = 1
}
// 任务关联成就点击后切换至成就页并预填搜索词。
function openAchievementSearch(keyword) { open('achievements'); achievementQuery.value = keyword }
const groupChoices = computed(() => {
  if (part.value === 'cooking') return Object.entries(c.types)
  const list = {anecdotes:ANECDOTE_AREAS, crystals:SPINCRYSTAL_AREAS}[part.value] || []
  return list.map(entry => [entry.id, entry.name])
})
const stateChoices = computed(() => {
  const choices = { anecdotes:Object.entries(n.status), crystals:SPINCRYSTAL_STATUS.map(key => [key,s.status[key]]), cooking:Object.entries(c.status) }
  return choices[part.value] || []
})
const areaName = id => groupChoices.value.find(entry => entry[0] === id)?.[1] || ''
const namedMaterial = key => lookup('materials',key).name
const namedCharacter = key => lookup('characters',key).name
const crystalMapUrl = marker => `https://yuanshen.site/#/map?marker=${encodeURIComponent(marker)}`

// 地区分母排除账号无法遇见的旅闻，快照未提供解锁记录时不作灰显。
const storyAreas = computed(() => {
  const view = anecdotes.value
  if (!view) return []
  const counted = view.rows.filter(row => row.status !== 'absent')
  return [{ id: null, name: n.allAreas }, ...ANECDOTE_AREAS].map(({ id, name }) => {
    const rows = id === null ? counted : counted.filter(row => row.info.area === id)
    return { id, name, done: rows.filter(row => row.recorded).length, total: rows.length,
      locked: id !== null && view.unlockedAreas.size > 0 && !view.unlockedAreas.has(id) }
  })
})

// 跨地区时尽量保留角色，仅在该地区没有对应旅闻时清空。
function pickStoryArea(id) {
  group.value = id
  if (id !== null && chosenChar.value !== null && !hasAnecdoteIn(anecdotes.value.rows, chosenChar.value, id)) chosenChar.value = null
}
function cookingRows() {
  return listedRecipes(cooking.value, group.value, status.value, query.value, specials.value).map(row => {
    const i = row.info, special = i.special
    const sources = i.sources.map(src => src.kind === 'note' ? src.text : src.kind === 'reputation' ? c.source.reputation(src.city,src.level) : c.source.quest(c.questTypes[src.type],src.quest))
    const specialStatus = row.specialHad == null ? c.specialStatus.notRead : row.specialHad ? c.specialStatus.had : row.specialOwned ? c.specialStatus.notHad : c.specialStatus.notOwned
    return {id:i.id,title:i.name,icon:i.icon,rarity:i.rarity,type:c.types[i.type],level:(row.level ?? 0)+' / '+i.most,sources:[i.starter && c.source.starter,...sources].filter(Boolean).join(c.source.separator),line:c.types[i.type]+' · 熟练度 '+(row.level ?? 0)+' / '+i.most,status:c.status[row.status],
      special:special && {...lookup('materials',special.dish),character:namedCharacter(special.character),had:row.specialHad,status:specialStatus},
      notes:[i.effect, '烹饪材料 · '+i.ingredients.map(x => namedMaterial(x.key)+' ×'+x.count).join('、'),special && namedCharacter(special.character)+' · '+namedMaterial(special.dish)+' · '+
        specialStatus,
        i.starter && c.source.starter,...sources].filter(Boolean)}
  })
}
function furnishingRows() {
  const view = furnishing.value
  if (furnMode.value === 'characters') return byCharacter(view.rows).map(row => ({id:row.character,title:namedCharacter(row.character),icon:lookup('characters',row.character).icon,
    line:'可领取 '+row.sets.length+' 次',status:'原石 ×'+row.sets.length*COMPANION_PRIMOGEMS,notes:row.sets.map(x => x.info.name)}))
  if (furnMode.value === 'furnishings') return furnishingNeed.value.items.map(row => ({id:row.id,title:row.info.name,icon:row.info.icon,
    line:'需要 '+row.need+' · 背包里 '+(row.have ?? '—'),status:row.short == null ? '未读取到' : row.short ? '缺 '+row.short : '齐全',
    notes:[f.getting[row.getting],...furnishingPrices(row.info),'用于 · '+row.sets.join('、'),...(row.info.source || [])]}))
  return view.rows.map(row => {
    const companions = row.companions.map(ch => namedCharacter(ch.character)+'（'+({claimed:'已领取',claimable:'可领取',notOwned:'未拥有'}[ch.status])+'）')
    return {id:row.info.id,title:row.info.name,icon:row.info.icon,line:(row.info.outdoor ? f.outdoor : f.indoor)+' · '+(row.learned ? '已学习套装图纸' : f.notLearned),
      status:row.short ? (row.short.kinds ? f.short(row.short.kinds,row.short.pieces) : f.complete) : '背包未读取',
      notes:[companions.join('、'),...furnishingPrices(row.info),...coinLines(row.coins),...row.units.map(u => u.info.name+' ×'+u.need+' · 背包里 '+(u.have ?? '—')+' · '+f.getting[u.getting]+priceSuffix(u.info)),
        ...row.materials.map(m => namedMaterial(m.key)+' · 需 '+m.need+' · 有 '+m.have)]}
  })
}
// 售价缺失表示需从其他途径获取，界面保留此信息而不会显示为免费。
function furnishingPrices(info) {
  return [info.price != null && '壶灵出售 · 洞天宝钱 ×'+formatNumber(info.price),
    info.blueprintPrice != null && '图纸售价 · 洞天宝钱 ×'+formatNumber(info.blueprintPrice)].filter(Boolean)
}
function priceSuffix(info) {
  const prices = furnishingPrices(info)
  return prices.length ? ' · '+prices.join(' · ') : ''
}
function coinLines(coins) {
  return [f.coins+' · '+formatNumber(coins.cost),coins.other > 0 && f.coinsOther(coins.other)].filter(Boolean)
}
// 空态与列表使用同一组旅闻筛选，防止局部地区或角色无结果时误报全部完成。
const storyFilters = computed(() => ({
  onlyTodo: onlyTodo.value, onlyHidden: onlyHidden.value, area: group.value, character: chosenChar.value, query: query.value,
}))
const storyEmptyDone = computed(() => emptyMeansDone(storyFilters.value))
const filtered = computed(() => {
  if (!active.value?.view) return []
  // 保留完整旅闻行，重复天数、印签和前置条件均取自同一次快照计算。
  if (part.value === 'anecdotes') return visibleAnecdotes(anecdotes.value.rows, storyFilters.value)
  // 料理的专属搜索在生成行时完成，避免被材料和获取途径再次筛选。
  if (part.value === 'cooking') return cookingRows()
  const rows = part.value === 'furnishings' ? furnishingRows() :
     crystals.value.rows.filter(row => (!group.value || group.value === row.info.area) && (!status.value.length || status.value.includes(row.status))).map(({info,status}) => ({
      id:info.id,title:info.label,song:info.song,hint:info.hint,region:areaName(info.area),line:[info.song,areaName(info.area)].filter(Boolean).join(' · '),status:s.status[status],notes:[info.hint || '未读取到获取地点'],
    }))
  const q = query.value.trim().toLowerCase()
  return q ? rows.filter(row => [row.title,row.line,...row.notes].some(line => line?.toLowerCase().includes(q))) : rows
})
const pages = computed(() => Math.max(1,Math.ceil(filtered.value.length/40)))
const currentRows = computed(() => filtered.value.slice((page.value-1)*40,page.value*40))
watch([part,group,status,query,chosenChar,onlyTodo,onlyHidden,furnMode,specials], () => { page.value = 1 })
// 自动刷新后若末页消失，回到最后一个仍有数据的页面。
watch(pages, count => { page.value = Math.min(page.value, count) })

const symbols={achievements:Trophy,anecdotes:BookOpen,quests:ScrollText,furnishings:Armchair,crystals:Disc3,cooking:CookingPot,fishing:Fish}
// 统计值直接从望月收集模型取出，保留未采集和数量为零的区别。
const stats=computed(()=>{
 const story=anecdotes.value, furn=furnishing.value, discs=crystals.value, food=cooking.value
 if(part.value==='anecdotes' && story) {
   const reward=story.seals.reward, fastest=story.fastest
   const progress=reward ? (reward.full ? n.sealsFull(reward.progress,reward.target) : n.sealsLine(reward.progress,reward.target,ANECDOTE_REWARD.primogems)) : n.sealsNotRead
   return [[n.done,story.recorded,story.total,n.doneLine(story.waiting,story.unmet)],
     [n.seals,story.seals.earned,story.seals.total,progress],
     [n.fastest,fastest.days ? n.fastestValue(fastest.days) : n.fastestDone,null,n.fastestLine(fastest.hidden,fastest.normal)]]
 }
 if(part.value==='furnishings' && furn) {
   const coins=furnishingNeed.value.coins
   return [[f.learned,furn.learned,FURNISHING_SETS.length,f.learnedLine],[f.whole,furn.whole,FURNISHING_SETS.length,furn.craftable==null?f.wholeMissing:f.wholeLine(furn.craftable)],[f.primogems,furn.claimable*COMPANION_PRIMOGEMS,null,f.primogemsLine(furn.claimed,COMPANION_TOTAL)],
     [f.coins,formatNumber(coins.cost),null,['仅统计可领奖套装',furn.coins != null && f.coinsHave(furn.coins),coins.other > 0 && f.coinsOther(coins.other)].filter(Boolean).join(' · ')]]
 }
 if(part.value==='crystals') return [[s.had,discs.placed+discs.bag,SPINCRYSTALS.length],[s.placed,discs.realmRead?discs.placed:null,null,s.placedLine],[s.bag,discs.bag,null,s.bagLine],[s.none,SPINCRYSTALS.length-discs.placed-discs.bag]]
 if(part.value==='cooking' && food) return [[c.learned,food.learned,RECIPES.length],[c.mastered,food.mastered,RECIPES.length,c.masteredLine],[c.unlearned,RECIPES.length-food.learned],[c.specials,food.specialsHad,SPECIAL_DISHES,c.specialsLine]]
 return []
})
// 每位角色的条数与已完成数取当前地区全集，搜索和分页只决定下方出现哪些条目。
const storyRoster = computed(() => anecdotes.value ? byCharacterIn(anecdotes.value.rows, group.value) : [])
const storyCharacters = computed(() => storyRoster.value.filter(group => !onlyTodo.value || group.todo > 0))
const storyGroups = computed(() => {
  if (part.value !== 'anecdotes') return []
  const byCharacter = new Map()
  for (const row of currentRows.value) {
    const key = row.info.character
    if (!byCharacter.has(key)) byCharacter.set(key, [])
    byCharacter.get(key).push(row)
  }
  return storyRoster.value.filter(group => byCharacter.has(group.character)).map(group => {
    const counted = group.rows.filter(row => row.status !== 'absent')
    const regions = n.areaList([...new Set(group.rows.map(row => areaName(row.info.area)))])
    return { character: group.character, entries: byCharacter.get(group.character), summary: n.sectionInfo(counted.length, group.done, regions) }
  })
})
</script>
<style scoped>
/* 原版的入口图标、统计块、状态标签和进度条沿用同一套蓝色界面变量。 */
.collect { max-width:1240px; width:100%; margin:auto; gap:16px }
.collect-head,.collect-title,.stat-label,.sheet-head,.sheet-status,.collect-tools,.story header,.furn summary,.collect-table summary { display:flex; align-items:center; gap:8px }
.collect-title,.stat-label { flex-wrap:wrap }
.collect-head,.collect-tools { flex-wrap:wrap; justify-content:space-between; gap:12px }
.back-link { border:0; border-radius:7px; background:transparent; color:var(--mg-muted); padding:4px }
/* 空挂载点不占空间，窄屏统计可自然换行。 */
.collect-head-stats:empty { display:none }
.collect-head-stats { min-width:0; max-width:100% }
/* 成就组件由另一任务维护，在收集页统一标题统计的等宽紧凑卡片外观。 */
.collect-head-stats :deep(.ach-head-stats) { align-items:stretch; gap:10px }
.collect-head-stats :deep(.ach-head-stats > div) { box-sizing:border-box; width:150px; max-width:100%; padding:8px 12px; border:1px solid var(--mg-line); border-radius:12px; background:var(--mg-surface,var(--mg-soft)) }
.collect-head-stats :deep(.ach-head-stats small) { font-size:12px }
.collect-sheets { display:grid; grid-template-columns:repeat(auto-fill,minmax(min(100%,300px),1fr)); gap:12px }
.mg-sheet { display:grid; gap:10px; padding:14px 18px; border-radius:14px }
.sheet-head { font-size:14px; font-weight:600 }
.sheet-symbol { display:inline-grid; place-items:center; width:34px; height:34px; border-radius:9px; color:var(--mg-accent); background:var(--mg-tint); font-size:18px }
.sheet-symbol svg { width:18px; height:18px }
.sheet-symbol .arcana-symbol { width:18px; height:25px; color:var(--mg-accent); font-size:13px }
.sheet-head > svg,.back-link svg,.furn summary > svg { width:13px; height:13px; vertical-align:middle; color:var(--mg-muted) }
.sheet-status { justify-content:space-between; color:var(--mg-muted) }
.sheet-status b { font-size:22px; color:var(--mg-text) }
.collect-meter { display:block; width:100%; height:6px; background:var(--mg-line); border-radius:6px; overflow:hidden }
.collect-meter i { display:block; height:100%; background:var(--mg-accent); border-radius:inherit }
.collect-stats { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(155px,100%),1fr)); gap:16px }
.collect-stats > div { display:grid; gap:5px; align-content:start }
.collect-stats b { font-size:20px; font-variant-numeric:tabular-nums }
.seal-stat b,.full-seals { color:var(--mg-gold) }.seal-stat .collect-meter i { background:var(--mg-gold) }
.collect-tools .mg-chip { border-radius:25px; font-size:13px }
.map-link { display:inline-flex; margin-left:6px; padding:2px 7px; text-decoration:none }
.story-areas small { color:inherit; font-variant-numeric:tabular-nums }.story-areas .locked { opacity:.65 }
.collect-table summary,.furn summary { cursor:pointer; list-style:none }
.collect-table summary b { font-size:13px }
.collect-table .mg-item-icon { width:32px; height:32px; border-radius:7px }
.collect-table td { white-space:normal }
.special-row td:first-child > span { display:flex; align-items:center; gap:8px }
.special-row .unowned { opacity:.4 }
.collect-table p,.furn p { color:var(--mg-muted); font-size:12px; white-space:pre-line; padding:4px 0 }
.stories-layout { display:grid; grid-template-columns:minmax(185px,245px) minmax(0,1fr); align-items:start; gap:14px }
.story-nav { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:6px; padding:9px; max-height:70vh; overflow:auto }
.story-nav button { display:grid; justify-items:center; gap:3px; min-width:0; padding:4px 1px; border:1px solid transparent; border-radius:7px; background:transparent }
.story-nav button[aria-pressed=true] { background:var(--mg-tint); border-color:var(--mg-accent) }
.story-nav .all-story { grid-column:1/-1; padding:5px 2px }.story-nav .mg-item-icon { width:32px;height:32px }.story-nav small { font-size:10px }
.story-list,.furn-grid { display:grid; align-content:start; gap:9px }
.story header .mg-item-icon { width:34px; height:34px }.story header { padding-bottom:7px }
.furn-grid { grid-template-columns:repeat(auto-fill,minmax(min(100%,255px),1fr)); align-items:start }
.furn summary > span { flex:1 }.furn summary .mg-item-icon { flex:none }.furn summary small { display:block }.furn .mg-tag { display:inline-block; margin:8px 0 3px }
@media(max-width:700px){.stories-layout { grid-template-columns:minmax(0,1fr) }.story-nav { display:flex; overflow:auto }.story-nav button { flex:none; min-width:48px }.story-nav .all-story { align-self:center }.collect-stats { grid-template-columns:repeat(2,minmax(0,1fr)) }}
</style>
