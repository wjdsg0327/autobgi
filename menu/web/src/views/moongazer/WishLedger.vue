<script setup>
import { computed, ref, watch } from 'vue'
import { api } from '@/utils/api/client'
import { Share2, Settings2, TableProperties, X } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import PoolDeck from './PoolDeck.vue'
import PullTip from './PullTip.vue'
import { buildWishCards, emptyPoolNames, wishItem as item, wishMark, wishMarkLabel } from './wishCards'
import { characterData, lookup, weaponData } from './upstream/domain/names'
import { bannerOf, bannerPulls, compareIds, featuredHistory, HARD_PITY, itemOf, liveWishes, mergeWishRecords, POOLS, poolOf, pullsByPool, summarize, VERSIONS, wishInventory, WAITING_LAST_CALL, WAITING_STALE } from './upstream/domain/wishes'
import { summarizeUgc, ugcItem, ugcPoolOf } from './upstream/domain/ugcWishes'
import { budgetWishes, wishBudget } from './upstream/domain/wishBudget'
import { chanceWithin, characterArrivals, meanWishes, refundPerWish, weaponArrivals } from './upstream/domain/wishOdds'
import { wishes as labels } from './upstream/i18n/zh/wishes'
import { formatDate, formatDateTime, formatNumber } from './upstream/lib/format'
import ShareDialog from './ShareDialog.vue'

const props = defineProps({ data: Object, uid: [Number, String], account: Object, path: String, snapshot: Object })
const mode = ref('records')
const poolFilter = ref('')
const rankFilter = ref(0)
const query = ref('')
const showEarlier = ref(false)
const bannerPool = ref('')
const onlyPulled = ref(false)
const historyKind = ref('characters')
const historyOrder = ref('gap')
const versionsNewest = VERSIONS.map((_, i) => i).reverse()
const page = ref(1)
const pageSize = 50
const genesis = ref(true)
const refunds = ref(true)
const extra = ref(0)
const copies = ref(1)
const weapons = ref(0)
const recordsDialog = ref(null)
// 页签顺序独立于翻译对象，默认始终进入记录。
const views = ['records', 'summary', 'banners', 'history', 'predict']
const summaryKind = ref('characters')
const summaryItem = ref(null)
const shareOpen = ref(false)
const radianceError = ref('')
const radianceSaving = ref('')

// 卡池显示偏好只保存在浏览器，受限环境仍可在当前会话切换。
function displayPreference(key) {
  const storageKey = ['moongazer', 'wish-display', key].join(':')
  const value = ref(true)
  try { value.value = localStorage.getItem(storageKey) !== 'false' } catch { /* 沿用默认偏好。 */ }
  watch(value, next => {
    try { localStorage.setItem(storageKey, String(next)) } catch { /* 保留会话状态。 */ }
  })
  return value
}
const hideEmpty = displayPreference('hide-empty')
const hideNovice = displayPreference('hide-novice')

// 新版祈愿表仅保存物品编号，从本地图鉴补星级；旧库有效的星级始终优先，0 表示未知。
function itemRank(id) {
  const entry = itemOf(id)
  if (!entry) return 0
  const data = entry.kind === 'characters' ? characterData(entry.key) : weaponData(entry.key)
  return data?.rarity ?? 0
}

// 原始祈愿编号以字符串比较，双角色池合计保底；明细按抽取顺序倒排。
const records = computed(() => {
  const radiance = new Set((props.data?.radiance || []).map(String))
  const marked = new Set((props.data?.marked || []).map(String))
  const unmarked = new Set((props.data?.unmarked || []).map(String))
  const formal = (props.data?.records || []).map(([id, gachaType, itemId, rank, time, name]) =>
    ({ id: String(id), gachaType, itemId, rank: rank > 0 ? Number(rank) : itemRank(itemId), time, name, radiance: radiance.has(String(id)), radianceSource: radiance.has(String(id)) ? 'game' : marked.has(String(id)) ? 'marked' : unmarked.has(String(id)) ? 'unmarked' : 'calculated' }))
  return mergeWishRecords(formal, liveWishes(props.data?.live || [], props.data?.radiance || []).map(record => ({ ...record, rank: itemRank(record.itemId) })))
})
const liveRecords = computed(() => records.value.filter(record => record.live))
const staleLive = computed(() => {
  const now = Date.now()
  const rows = liveRecords.value.filter(record => now - record.time >= WAITING_STALE && now - record.time < 180 * 86400000)
  if (!rows.length) return null
  return { count: rows.length, days: Math.floor((now - Math.min(...rows.map(row => row.time))) / 86400000), lastCall: rows.some(row => now - row.time >= WAITING_LAST_CALL) }
})
const hasUnknownRanks = computed(() => records.value.some(record => !record.rank))
// 千星奇域表的时间列位于星级之前，旧数据库没有此表时按空记录处理。
const ugcRecords = computed(() => (props.data?.ugc || []).map(([id, op, itemId, time, rank, name]) =>
  ({ id: String(id), op, itemId, time, rank: rank > 0 ? Number(rank) : ugcItem(itemId)?.rank ?? 0, name }))
  .sort((a, b) => compareIds(a.id, b.id)))
const hasUnknownUgcRanks = computed(() => ugcRecords.value.some(record => !record.rank))
const byPool = computed(() => pullsByPool(records.value))
const pools = computed(() => POOLS.map(key => summarize(key, byPool.value[key])))
const ugcPools = computed(() => summarizeUgc(ugcRecords.value))
const emptyPools = computed(() => labels.list(emptyPoolNames(pools.value, ugcRecords.value, ugcPools.value)))
// 总结按星级分组，点击物品复用本地完整记录弹窗。
const inventory = computed(() => {
  const groups = new Map()
  for (const entry of wishInventory(records.value, summaryKind.value)) {
    const rank = entry.record.rank ?? 0
    if (!groups.has(rank)) groups.set(rank, [])
    groups.get(rank).push(entry)
  }
  return [...groups].map(([rank, entries]) => ({ rank, entries, total: entries.reduce((sum, entry) => sum + entry.count, 0) }))
})
const cards = computed(() => buildWishCards(pools.value, byPool.value, ugcRecords.value, ugcPools.value, { hideEmpty: hideEmpty.value, hideNovice: hideNovice.value }))
const accountName = computed(() => props.account?.player?.nickname || (props.uid ? `UID ${props.uid}` : ''))
const subtitle = computed(() => {
  if (mode.value === 'predict') return props.account && props.snapshot ? labels.calc.sub(formatDateTime(props.snapshot.takenAt)) : labels.calc.noBag
  if (mode.value !== 'records') return labels[mode.value].subtitle
  // 普通祈愿与颂愿共同计算账号记录总数和时间范围。
  const all = [...records.value, ...ugcRecords.value]
  if (!all.length) return accountName.value
  const range = all.reduce((span, record) => [Math.min(span[0], record.time), Math.max(span[1], record.time)], [Infinity, -Infinity])
  return labels.subtitle(accountName.value, all.length, formatDate(range[0]), formatDate(range[1]))
})

// 从卡牌进入时预设卡池，完整记录继续支持物品名、星级筛选与分页。
function openRecords(key = '') {
  summaryItem.value = null
  poolFilter.value = key
  rankFilter.value = 0
  query.value = ''
  page.value = 1
  recordsDialog.value?.showModal()
}
// 总结仅筛选该物品的普通祈愿，不混入颂愿的独立编号空间。
function openItemRecords(id) {
  openRecords()
  summaryItem.value = id
}
// 合并两类只读档案时保留独立编号空间，同一颂愿保底分组的实际卡池也单独标明。
const recordPools = computed(() => ({
  ...labels.pools,
  ...Object.fromEntries(ugcPools.value.filter(pool => pool.total).map(pool => [`ugc-${pool.key}`, labels.ugcPools[pool.key]])),
}))
const recordGroups = computed(() => {
  const groups = { ...byPool.value }
  for (const pool of ugcPools.value) {
    const ranked = new Map([...pool.tops, ...pool.seconds].map(record => [record.id, record.pity]))
    const key = `ugc-${pool.key}`
    groups[key] = ugcRecords.value.filter(record => ugcPoolOf(record.op) === pool.key)
      .map(record => ({ ...record, pool: key, pity: ranked.get(record.id) }))
  }
  return groups
})
const recordSource = computed(() => poolFilter.value ? recordGroups.value[poolFilter.value] ?? [] : Object.values(recordGroups.value).flat())
const recordScope = computed(() => labels.full.sub(accountName.value, recordPools.value[poolFilter.value] ?? labels.full.allScope, recordSource.value.length))
const recordRows = computed(() => {
  return recordSource.value.filter(r => (!rankFilter.value || r.rank === rankFilter.value) && (summaryItem.value === null || (r.op === undefined && r.itemId === summaryItem.value)))
     .sort((a, b) => b.time - a.time || Number(a.live) - Number(b.live) || (a.live ? a.place - b.place : compareIds(b.id, a.id)))
    .map(r => ({ ...r, display: r.op === undefined ? item(r.itemId, r.name) : ugcItem(r.itemId) ?? { name: r.name || String(r.itemId) } }))
    .filter(r => !query.value || r.display.name.includes(query.value.trim()))
})
// 游戏确认值不可覆盖，其余正式角色池五星支持手动明光标记。
const radianceEditable = row => !row.live && row.op === undefined && row.rank === 5 && poolOf(row.gachaType) === 'character'
async function toggleRadiance(row, radiant = true) {
  if (!radianceEditable(row) || radianceSaving.value === row.id) return
  radianceError.value = ''; radianceSaving.value = row.id
  try {
    await api.put('/api/moongazer/wishes/radiance', { uid: Number(props.uid), path: props.path, id: row.id, radiant })
    row.radianceSource = radiant === null ? 'calculated' : radiant ? 'marked' : 'unmarked'; row.radiance = radiant === true
  } catch (error) {
    radianceError.value = error?.response?.data?.error || error?.error || error?.message || '保存捕获明光标记失败，请稍后重试。'
  } finally { radianceSaving.value = '' }
}

// 往期卡池使用客户端内置的轮次和开放时间，同一时间的两个角色池各自展示历史抽数。
const banners = computed(() => bannerPulls(records.value))
const bannerGroups = computed(() => {
  const versions = [...new Set(banners.value.map(row => row.banner.version))]
  return (showEarlier.value ? versions : versions.slice(0, 3)).flatMap(version => {
    const all = banners.value.filter(row => row.banner.version === version)
    const visible = all.filter(row => (!bannerPool.value || poolOf(row.banner.type) === bannerPool.value) && (!onlyPulled.value || row.pulls))
    if (!visible.length) return []
    const phases = [...new Set(visible.map(r => r.banner.phase))].map(phase => {
      const order = [301,400,302,500]
      return visible.filter(r => r.banner.phase === phase).sort((a,b) => order.indexOf(a.banner.type) - order.indexOf(b.banner.type))
    })
    const summary = labels.banners.sum(all.reduce((n,r) => n+r.pulls,0), all.reduce((n,r) => n+r.fives.length,0), all.reduce((n,r) => n+r.fives.filter(p => r.banner.up5.includes(p.itemId)).length,0))
    return [{version, phases, summary}]
  })
})
// 卡池历史对照原版排名规则，五星进常驻的物品在各排序方式下均列于末尾。
const history = computed(() => {
  const rows = featuredHistory().filter(row => row.kind === historyKind.value && row.rank === rankFilter.value)
    .map(row => {
      // 集录按独立卡池追加，取最大版本避免历史数组顺序影响复刻间隔。
      const last = Math.max(...row.times.map(time => time.version))
      const gap = row.rank === 5 && row.standard ? -1 : VERSIONS.length - 1 - last
      const owned = row.kind === 'characters' ? props.account?.characters.find(c => c.key === itemOf(row.itemId)?.key)?.constellation : null
      return { ...row, display: item(row.itemId), last, gap, owned, halves: new Set(row.times.map(t => t.version + '-' + t.half + (t.chronicled ? 'c' : ''))) }
    }).filter(row => row.display.name.includes(query.value.trim()))
  return rows.sort((a, b) => {
    const standard = Number(a.gap < 0) - Number(b.gap < 0)
    if (standard) return standard
    if (historyOrder.value === 'count') return b.times.length - a.times.length || b.last - a.last
    return (historyOrder.value === 'recent' ? b.last - a.last : b.gap - a.gap) || a.display.name.localeCompare(b.display.name, 'zh')
  })
})
// 提示保留同版本上下半的活动池和集录来源。
function historyCellTitle(entry, version) {
  return entry.display.name + ' · ' + labels.history.cell(VERSIONS[version], entry.halves.has(version + '-0'), entry.halves.has(version + '-1'), false,
    entry.halves.has(version + '-0c'), entry.halves.has(version + '-1c'))
}
const pages = computed(() => Math.max(1, Math.ceil(recordRows.value.length / pageSize)))
const rows = computed(() => recordRows.value.slice((page.value - 1) * pageSize, page.value * pageSize))
// 用户调整筛选时回到第一页；后台同步仅在当前页超界时调整页码。
watch([mode, rankFilter, query, poolFilter], () => { page.value = 1 })
watch(pages, count => { page.value = Math.min(page.value, count) })
watch(mode, value => { query.value = ''; rankFilter.value = value === 'history' ? 5 : 0 })
watch(() => [props.uid, props.path], () => recordsDialog.value?.close())

// 单项始终展示能换的抽数。创世结晶与原石合用余数，只在开关开启时计入现有预算。
const budget = computed(() => wishBudget(props.account, Date.now()))
const parts = computed(() => budgetWishes(budget.value, true))
const available = computed(() => parts.value.total - (genesis.value ? 0 : parts.value.genesis))
const resources = [
  ['IntertwinedFate', 'fates'], ['Primogem', 'primogems'], ['MasterlessStarglitter', 'starglitter'],
  ['MasterlessStardust', 'stardust'], ['GenesisCrystal', 'genesis'],
]

// 返还的星辉可以再次抽卡；关闭开关后仍给出估算，方便和计入时比较。
const extraWishes = computed(() => Number.isFinite(extra.value)
  ? Math.max(0, Math.min(Number.MAX_SAFE_INTEGER, Math.round(extra.value))) : 0)
const baseWishes = computed(() => available.value + extraWishes.value)
const refundRate = computed(() => refundPerWish(budget.value.fourStars ? budget.value.maxed / budget.value.fourStars : 0))
const returned = computed(() => Math.floor(baseWishes.value / (1 - refundRate.value.fates)) - baseWishes.value)
const budgetTotal = computed(() => baseWishes.value + (refunds.value ? returned.value : 0))

// 开关和额外抽数只改变预算内达成概率，沿用同一组保底、目标份数对应的抽数分布。
const characterPool = computed(() => pools.value.find(pool => pool.key === 'character'))
const characterOdds = computed(() => characterArrivals(characterPool.value, copies.value))
const weaponPool = computed(() => pools.value.find(pool => pool.key === 'weapon'))
const fatePoints = computed(() => props.account?.tasks?.wishPath?.points ?? (weaponPool.value?.guaranteed ? 1 : 0))
const weaponOdds = computed(() => weaponArrivals({ ...weaponPool.value, fate: fatePoints.value }, weapons.value))
const prediction = computed(() => {
  const chance = chanceWithin(characterOdds.value, copies.value, weaponOdds.value, weapons.value, budgetTotal.value)
  return {
    chance,
    mean: Math.round(meanWishes(characterOdds.value, copies.value, weaponOdds.value, weapons.value)),
  }
})
</script>

<template>
  <div class="mg-section wish-page" :class="{ 'is-predict': mode === 'predict' }">
    <!-- 祈愿页面各视图使用同一账号明细和游戏图鉴；空账号也能查往期卡池。 -->
    <header class="wish-heading"><div><h1>{{ labels.views[mode] }}</h1>
      <div class="wish-subtitle"><small>{{ subtitle }}</small>
        <small v-if="mode === 'records' && data?.autoRead != null" :title="labels.autoRead.hint">
          {{ data.autoRead ? labels.autoRead.on : labels.autoRead.off }}
        </small>
        <small v-if="mode === 'records' && data?.readAt">{{ labels.autoRead.last(formatDateTime(data.readAt)) }}</small>
      </div>
    </div>
      <nav class="wish-tabs" :aria-label="labels.viewLabel"><button v-for="key in views" :key="key" :aria-pressed="mode === key" @click="mode = key">{{ labels.views[key] }}</button></nav>
    </header>
    <!-- 未收录物品的星级会影响出货和保底统计，提示仅出现在使用这些统计的视图。 -->
    <p v-if="(mode === 'records' || mode === 'predict') && hasUnknownRanks" class="mg-notice">部分祈愿物品的星级未知，保底统计与预测可能有偏差。</p>
      <p v-if="mode === 'records' && hasUnknownUgcRanks" class="mg-notice">部分千星奇域物品的星级未知，颂愿保底统计可能有偏差。</p>
     <p v-if="mode === 'records' && staleLive" class="mg-notice wish-stale-notice" role="status">
       {{ staleLive.lastCall ? labels.share.staleLastCall : labels.share.staleTitle(staleLive.count, staleLive.days) }} {{ labels.share.staleDetail }}
     </p><p v-if="radianceError" class="mg-notice" role="alert">{{ radianceError }}</p>
    <!-- 空库没有可归属的记录或预测预算，卡池历史仍可直接查阅。 -->
    <p v-if="!uid && (mode === 'records' || mode === 'predict')" class="mg-notice">{{ snapshot ? '此快照没有记录 UID，无法读取该账号的祈愿记录。' : '暂无祈愿记录。在望月客户端同步账号或导入祈愿记录后，这里会自动更新。' }}</p>
    <template v-else-if="mode === 'records' || mode === 'summary'">
      <!-- 总结与记录共用真实数据和详情弹窗，不添加桌面读取指令。 -->
      <template v-if="mode === 'summary'">
        <div class="mg-toolbar"><button v-for="(name, key) in labels.summary.kinds" :key="key" class="mg-chip" :aria-pressed="summaryKind === key" @click="summaryKind = key">{{ name }}</button></div>
        <section v-for="group in inventory" :key="group.rank" class="wish-inventory">
          <h2>{{ labels.card.rank(group.rank) }} <small>{{ labels.summary.group(group.entries.length, group.total) }}</small></h2>
          <ul><li v-for="entry in group.entries" :key="entry.record.itemId">
            <button type="button" :aria-label="item(entry.record.itemId, entry.record.name).name + ' · ' + labels.summary.total(entry.count)" @click="openItemRecords(entry.record.itemId)">
              <MoongazerIcon :name="item(entry.record.itemId, entry.record.name).icon" :alt="item(entry.record.itemId, entry.record.name).name" :rarity="entry.record.rank" :path="path" />
              <span>{{ item(entry.record.itemId, entry.record.name).name }}</span><b>× {{ entry.count }}</b>
            </button>
          </li></ul>
        </section>
        <p v-if="!inventory.length" class="mg-notice">{{ labels.summary.empty }}</p>
      </template>
      <template v-else-if="!records.length && !ugcRecords.length">
        <div class="wish-empty-columns">
          <section class="mg-panel wish-panel"><h2>{{ labels.empty.autoTitle }}</h2>
            <ol><li>在望月客户端开启“自动读取祈愿记录”</li><li v-for="step in labels.empty.steps.slice(1)" :key="step">{{ step }}</li></ol>
            <div class="auto-field"><span>{{ labels.autoReadSwitch }}</span><span class="read-switch" role="switch" aria-disabled="true" :aria-checked="data?.autoRead === true" :aria-label="labels.autoReadSwitch" title="在望月客户端更改此项"></span></div>
            <small>{{ labels.empty.autoNote }}</small>
          </section>
          <section class="mg-panel wish-panel"><h2>{{ labels.empty.importTitle }}</h2><p>{{ labels.empty.importBody }}</p>
            <span class="client-action" title="请在望月客户端的祈愿页导入文件"><span aria-hidden="true">⇩</span> 在望月中导入 UIGF 文件</span>
          </section>
        </div>
        <small>{{ labels.empty.footnote }}</small>
      </template>
      <!-- 卡池工具仅控制页面显示，档案始终由望月客户端维护。 -->
      <PoolDeck v-else :cards="cards" :path="path" @full="openRecords">
        <template #tools>
          <div class="wish-deck-tools">
             <button type="button" class="mg-btn wish-icon-button" :aria-label="labels.full.title" :title="labels.full.title" @click="openRecords()">
              <TableProperties :size="17" aria-hidden="true" />
             </button>
             <button type="button" class="mg-btn wish-icon-button wish-share-button" :aria-label="labels.share.button" :title="labels.share.button" @click="shareOpen = true">
               <Share2 :size="17" aria-hidden="true" /><span>{{ labels.share.button }}</span>
             </button>
            <details class="wish-display-settings">
              <summary class="mg-btn wish-icon-button" :aria-label="labels.display.button" :title="labels.display.button"><Settings2 :size="17" aria-hidden="true" /></summary>
              <section class="mg-panel">
                <h3>{{ labels.display.title }}</h3>
                <label><input v-model="hideEmpty" type="checkbox"> {{ labels.display.hideEmpty }}</label>
                <small>{{ labels.display.hideEmptyNote(emptyPools) }}</small>
                <label><input v-model="hideNovice" type="checkbox"> {{ labels.display.hideNovice }}</label>
                <small>{{ labels.display.hideNoviceNote }}</small>
                <small>{{ labels.display.note }}</small>
              </section>
            </details>
          </div>
        </template>
      </PoolDeck>
      <ShareDialog v-if="shareOpen" :cards="cards" :uid="uid" :nickname="accountName" :path="path" @close="shareOpen = false" />
      <dialog v-if="records.length || ugcRecords.length" ref="recordsDialog" class="wish-records-dialog" :aria-label="labels.full.title" @click.self="recordsDialog.close()">
        <div class="wish-records-content">
          <header><div><h2>{{ labels.full.title }}</h2><small>{{ recordScope }}</small></div>
            <button type="button" class="wish-icon-button" :aria-label="labels.full.close" @click="recordsDialog.close()"><X :size="18" aria-hidden="true" /></button>
          </header>
          <div class="mg-toolbar">
            <label>卡池<select v-model="poolFilter"><option value="">{{ labels.full.allPools }}</option><option v-for="(name, key) in recordPools" :key="key" :value="key">{{ name }}</option></select></label>
            <label>星级<select v-model="rankFilter"><option :value="0">全部</option><option v-for="n in (ugcRecords.length ? [5, 4, 3, 2] : [5, 4, 3])" :key="n" :value="n">{{ labels.full.star(n) }}</option></select></label>
            <input v-model="query" type="search" :aria-label="labels.full.search" :placeholder="labels.full.search" autofocus>
          </div>
          <!-- 长表格可单独获得焦点，让键盘用户也能滚动查看记录。 -->
          <div v-if="rows.length" class="mg-table-wrap" tabindex="0" role="region" :aria-label="labels.full.title"><table class="mg-table">
             <thead><tr><th>{{ labels.full.columns.time }}</th><th>{{ labels.full.columns.item }}</th><th>星级</th><th>{{ labels.full.columns.pity }}</th><th>{{ labels.full.columns.banner }}</th><th>捕获明光</th></tr></thead>
            <tbody><tr v-for="row in rows" :key="`${row.pool}-${row.id}`"><td>{{ formatDateTime(row.time) }}</td>
              <td><div class="wish-record-item"><MoongazerIcon :path="path" :name="row.display.icon" :alt="row.display.name" :rarity="row.rank ?? undefined" />
                  <span>{{ row.display.name }}</span><small v-if="wishMark(row.tag)" class="wish-head-tag" :data-tone="wishMark(row.tag)">{{ wishMarkLabel(row.tag) }}</small></div></td>
               <td>{{ labels.card.rank(row.rank ?? 0) }}</td><td>{{ row.pity || '—' }}</td><td>{{ (row.op === undefined ? bannerOf(row)?.name : undefined) ?? recordPools[row.pool] }}</td><td><template v-if="radianceEditable(row)"><button type="button" class="mg-chip radiance-toggle" :disabled="radianceSaving === row.id" :aria-pressed="row.radianceSource === 'marked'" @click="toggleRadiance(row, true)">明光</button><button type="button" class="mg-chip radiance-toggle" :disabled="radianceSaving === row.id" :aria-pressed="row.radianceSource === 'unmarked'" @click="toggleRadiance(row, false)">非明光</button><button v-if="row.radianceSource === 'marked' || row.radianceSource === 'unmarked'" type="button" class="mg-chip radiance-toggle" :disabled="radianceSaving === row.id" @click="toggleRadiance(row, null)">恢复推算</button></template><span v-else-if="row.radianceSource === 'game'" class="mg-tag">游戏确认</span><span v-else>—</span></td>
            </tr></tbody>
          </table></div>
          <p v-else class="mg-notice">{{ labels.full.none }}</p>
          <footer><small>{{ labels.full.foot(recordRows.length) }}</small>
            <nav v-if="pages > 1" class="mg-pager" aria-label="祈愿分页">
              <button type="button" class="mg-btn" :disabled="page === 1" @click="page--">上一页</button><span aria-live="polite">{{ page }} / {{ pages }}</span>
              <button type="button" class="mg-btn" :disabled="page >= pages" @click="page++">下一页</button>
            </nav>
          </footer>
        </div>
      </dialog>
    </template>
    <!-- 预测只在选中时计算，不向数据库保存预算或修改游戏账号。 -->
    <template v-else-if="mode === 'predict'">
      <!-- 两列直接挂到页签下，同步进场且保留网格布局。 -->
        <div class="mg-panel mg-section wish-predict-budget"><h3>{{ labels.calc.total }}</h3>
          <strong class="budget-total">{{ labels.calc.pulls(budgetTotal) }}</strong>
          <small>{{ labels.calc.parts.have }} {{ formatNumber(available) }}<template v-if="refunds"> + {{ labels.calc.parts.refund }} {{ formatNumber(returned) }}</template><template v-if="extraWishes"> + {{ labels.calc.parts.extra }} {{ formatNumber(extraWishes) }}</template></small>
          <small>{{ labels.calc.acquaint(budget.acquaint) }}</small>
          <!-- 把开关放在各自的资源行，关闭后仍保留结晶折算和星辉返还的抽数。 -->
          <div>
            <div v-for="[key, field] in resources" :key="key" class="mg-kv wish-resource" :class="{ excluded: field === 'genesis' && !genesis }">
              <MoongazerIcon :name="lookup('materials', key).icon" :path="path" :alt="lookup('materials', key).name" />
              <span>{{ lookup('materials', key).name }} × {{ formatNumber(budget[field]) }}</span>
              <b v-if="field === 'stardust'" :title="budget.stardustRead ? undefined : labels.calc.stardustGuess">{{ labels.calc.stardust(parts.stardust) }}</b>
              <b v-else>{{ labels.calc.pulls(parts[field]) }}</b>
              <button v-if="field === 'genesis'" type="button" role="switch" class="read-switch" :aria-label="labels.calc.genesisLabel" :title="labels.calc.genesisLabel" :aria-checked="genesis" @click="genesis = !genesis"></button>
            </div>
            <div class="mg-kv wish-resource" :class="{ excluded: !refunds }">
              <MoongazerIcon :name="lookup('materials', 'MasterlessStarglitter').icon" :path="path" :alt="labels.calc.refund" />
              <span :title="labels.calc.refundNote(refundRate.starglitter.toFixed(2), budget.maxed, budget.fourStars)">{{ labels.calc.refund }}</span>
              <b>{{ labels.calc.pulls(returned) }}</b>
              <button type="button" role="switch" class="read-switch" :aria-label="labels.calc.refundLabel" :title="labels.calc.refundLabel" :aria-checked="refunds" @click="refunds = !refunds"></button>
            </div>
          </div>
          <label class="extra-wishes" :title="labels.calc.extraHint">{{ labels.calc.extra }} <input v-model.number="extra" class="short-num" type="number" min="0" step="1" @change="extra = extraWishes"></label>
        </div>
        <div class="mg-panel mg-section wish-predict-result"><h3>祈愿预测</h3>
          <div class="mg-toolbar"><label>限定角色份数<select v-model="copies"><option v-for="n in 8" :key="n" :value="n - 1">{{ n - 1 }}</option></select></label>
            <label>定轨武器份数<select v-model="weapons"><option v-for="n in 6" :key="n" :value="n - 1">{{ n - 1 }}</option></select></label>
          </div>
          <div class="wish-predict-pity">
            <small>{{ labels.pools.character }} · {{ labels.row.pity }} {{ characterPool.pity }} / {{ HARD_PITY.character }} · {{ characterPool.guaranteed ? labels.row.guaranteed : labels.row.small }} · {{ labels.row.radiance(characterPool.radiance) }}</small>
            <small>{{ labels.pools.weapon }} · {{ labels.row.pity }} {{ weaponPool.pity }} / {{ HARD_PITY.weapon }} · {{ labels.row.fate(fatePoints) }}</small>
          </div>
          <div v-if="copies || weapons" class="predict-target"><b>{{ labels.calc.chance(budgetTotal) }} {{ labels.calc.percent(prediction.chance) }}</b><span class="predict-chance" role="progressbar" :aria-label="labels.calc.chance(budgetTotal)" :aria-valuenow="prediction.chance * 100" :aria-valuemin="0" :aria-valuemax="100"><i :style="{ transform: `scaleX(${Math.min(1, Math.max(0, prediction.chance))})` }"></i></span><small>{{ labels.calc.cumulative(prediction.mean) }}</small></div>
          <p v-else class="mg-muted">请选择目标份数。</p>
          <small>{{ labels.calc.model }}</small>
        </div>
    </template>
    <template v-else-if="mode === 'banners'">
      <div class="mg-toolbar banner-filters"><button v-for="(name, key) in labels.banners.filters" :key="key" class="mg-chip" :aria-pressed="(bannerPool || 'all') === key" @click="bannerPool = key === 'all' ? '' : key">{{ name }}</button>
        <button class="mg-chip" :aria-pressed="onlyPulled" @click="onlyPulled = !onlyPulled">{{ labels.banners.onlyPulled }}</button></div>
      <section v-for="group in bannerGroups" :key="group.version" class="banner-group">
        <header><h2>{{ group.version }}</h2><small>{{ group.summary }}</small></header>
        <div v-for="phase in group.phases" :key="phase[0].banner.phase" class="banner-phase">
          <small>{{ labels.banners.phase(phase[0].banner.phase >= 2, formatDate(phase[0].banner.from), formatDate(phase[0].banner.to)) }}</small>
          <!-- 每个实际卡池占一行，双角色池与上下半均保留独立结果。 -->
          <div class="banner-cards"><article v-for="entry in phase" :key="entry.banner.from + '-' + entry.banner.type" class="mg-card banner-card" :class="{ 'is-unpulled': !entry.pulls }" :aria-label="entry.banner.name">
            <div class="banner-name"><small>{{ labels.pools[poolOf(entry.banner.type)] }} · {{ entry.pulls ? (entry.gotUp ? labels.banners.result.got : labels.banners.result.missed) : labels.banners.result.none }}</small><strong>{{ entry.banner.name }}</strong></div>
            <div class="banner-up"><PullTip v-for="id in (entry.banner.type === 500 ? entry.banner.up5.slice(0, 4) : entry.banner.up5)" :key="id" :name="labels.banners.up5(item(id).name)"><MoongazerIcon :name="item(id).icon" :path="path" :alt="item(id).name" :rarity="5" /></PullTip>
              <template v-if="entry.banner.type !== 500"><span v-if="entry.banner.up4.length" class="banner-divider" aria-hidden="true"></span><PullTip v-for="id in entry.banner.up4" :key="id" class="up-four" :name="labels.banners.up4(item(id).name)"><MoongazerIcon :name="item(id).icon" :path="path" :alt="item(id).name" :rarity="4" /></PullTip></template>
              <PullTip v-else-if="entry.banner.up5.length > 4 || entry.banner.up4.length" :name="labels.banners.featured(entry.banner.up5.length, entry.banner.up4.length)">
                <small>+{{ Math.max(0, entry.banner.up5.length - 4) + entry.banner.up4.length }}</small>
                <template #content><span v-for="rank in [5, 4]" :key="rank" class="banner-featured-tip"><MoongazerIcon v-for="id in (rank === 5 ? entry.banner.up5 : entry.banner.up4)" :key="id" :name="item(id).icon" :path="path" :alt="item(id).name" :rarity="rank" /></span></template>
              </PullTip>
            </div>
            <div v-if="entry.pulls" class="banner-count"><b>{{ formatNumber(entry.pulls) }} <small>{{ labels.row.pulls }}</small></b><small>{{ labels.banners.fours(entry.fours) }}</small></div>
            <div v-if="entry.pulls" class="banner-results"><div class="wish-banner-pulls">
              <PullTip v-for="pull in entry.fives" :key="pull.id" :name="item(pull.itemId, pull.name).name" :time="pull.time" :description="labels.calc.pulls(pull.pity)">
                <MoongazerIcon :path="path" :name="item(pull.itemId, pull.name).icon" :alt="item(pull.itemId, pull.name).name" :rarity="pull.rank" />
                 <span>{{ item(pull.itemId, pull.name).name }} · {{ pull.pity }}<small v-if="wishMark(pull.tag)" class="wish-head-tag" :data-tone="wishMark(pull.tag)">{{ wishMarkLabel(pull.tag) }}</small></span>
              </PullTip>
              <small v-if="!entry.fives.length">{{ entry.carried ? labels.banners.carried(entry.carried) : labels.banners.noFive }}</small>
            </div><div v-if="entry.fourItems.length" class="banner-four-items"><PullTip v-for="four in entry.fourItems" :key="four.itemId" :name="labels.banners.four(item(four.itemId, four.name).name, four.count, four.up)" :class="{ 'is-up': four.up }">
              <MoongazerIcon :path="path" :name="item(four.itemId, four.name).icon" :alt="item(four.itemId, four.name).name" :rarity="4" /><b>{{ four.count }}</b>
            </PullTip></div></div>
          </article></div>
        </div>
      </section>
      <p v-if="!bannerGroups.length" class="mg-notice">{{ labels.banners.empty }}</p>
      <button v-if="!showEarlier && VERSIONS.length > 3" class="mg-btn earlier" @click="showEarlier = true">{{ labels.banners.more(VERSIONS.at(-4), VERSIONS[0]) }}</button>
    </template>
    <template v-else>
      <div class="mg-toolbar"><input v-model="query" type="search" aria-label="搜索卡池历史" placeholder="搜索角色或武器">
        <label>类别<select v-model="historyKind"><option v-for="(name, key) in labels.history.kinds" :key="key" :value="key">{{ name }}</option></select></label>
        <label>星级<select v-model="rankFilter"><option :value="5">5 星</option><option :value="4">4 星</option></select></label>
        <label>排序<select v-model="historyOrder"><option v-for="(name, key) in labels.history.sorts" :key="key" :value="key">{{ name }}</option></select></label></div>
      <!-- 固定物品列，以半个单元格表示对应版本的上半或下半 UP。 -->
      <div v-if="history.length" class="history-wrap"><table class="history-table"><thead><tr>
        <th scope="col">{{ labels.history.head(labels.history.kinds[historyKind], history.length) }}</th><th>次数</th><th>已隔</th>
        <th v-for="idx in versionsNewest" :key="idx" class="v-head"><span>{{ VERSIONS[idx] }}</span></th>
      </tr></thead>
      <tbody><tr v-for="entry in history" :key="entry.itemId"><th scope="row"><div><MoongazerIcon :name="entry.display.icon" :path="path" :alt="entry.display.name"/>
        <span>{{ entry.display.name }}</span><small v-if="entry.owned != null" class="mg-tag">C{{ entry.owned }}</small></div></th>
        <td>{{ entry.times.length }}</td><td>{{ entry.gap < 0 ? '常驻' : entry.gap === 0 ? labels.history.current : entry.gap }}</td>
         <!-- 同一版本内也按时间倒序，下半在左、上半在右。 -->
         <td v-for="idx in versionsNewest" :key="idx" class="v-cell" :title="historyCellTitle(entry, idx)"><span :class="{ featured: entry.halves.has(idx + '-1'), chronicled: !entry.halves.has(idx + '-1') && entry.halves.has(idx + '-1c') }"></span><span :class="{ featured: entry.halves.has(idx + '-0'), chronicled: !entry.halves.has(idx + '-0') && entry.halves.has(idx + '-0c') }"></span></td>
      </tr></tbody></table></div>
      <!-- 用浅色标出集录复刻，并说明复刻间隔的统计口径。 -->
       <div v-if="history.length" class="history-legend"><span><i class="featured"></i>{{ labels.history.legend.second }} / {{ labels.history.legend.first }}</span><span><i class="chronicled"></i>{{ labels.history.legend.chronicled }}</span><small>{{ labels.history.legend.note }}</small></div>
      <p v-else class="mg-notice">没有符合条件的角色或武器。</p>
    </template>
  </div>
</template>

<style scoped>
/* 原版标题与带选中底色的分段导航同排，空账号展示等高的两张说明卡。 */
.wish-page { width:100%; gap:16px; min-width:0 }
.wish-heading,.pool-title,.auto-field { display:flex; align-items:center; justify-content:space-between; gap:10px }
.wish-heading h1 { font-size:20px; line-height:1.3 }
.wish-subtitle { display:flex; align-items:center; gap:6px 10px; flex-wrap:wrap }
.wish-subtitle small + small { border-inline-start:1px solid var(--mg-line); padding-inline-start:10px }
.wish-tabs { display:flex; max-width:100%; gap:2px; padding:3px; border:1px solid var(--mg-line); border-radius:9px; background:var(--mg-soft) }
.wish-tabs button { color:inherit; background:transparent; border:0; border-radius:6px; font-size:12px; white-space:nowrap; padding:5px 11px }
.wish-tabs button[aria-pressed=true] { background:var(--mg-panel); box-shadow:0 1px 4px #0002, inset 0 0 0 1px var(--mg-line) }
.wish-empty-columns { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(320px,100%),1fr)); gap:12px }
.wish-panel { display:flex; flex-direction:column; gap:12px; padding:18px 20px; border-radius:16px; font-size:13px; line-height:1.6 }
.wish-panel h2 { font-size:15px }
.wish-panel ol { padding-left:20px; margin:0; display:grid; gap:4px; list-style:decimal }
.auto-field { padding-top:12px; border-top:1px solid var(--mg-line) }
.read-switch { display:inline-flex; align-items:center; width:34px; height:20px; padding:2px; border:1px solid var(--mg-line); border-radius:12px; background:var(--mg-soft) }
.read-switch::before { content:''; width:14px; height:14px; border-radius:50%; background:var(--mg-muted) }
.read-switch[aria-checked=true] { justify-content:flex-end; background:var(--mg-accent) }
.read-switch[aria-checked=true]::before { background:#fff }
.client-action { align-self:flex-start; margin-top:auto; display:inline-flex; align-items:center; gap:7px; background:var(--mg-accent); color:var(--mg-on-accent); padding:6px 12px; border-radius:7px }
/* 显示偏好位于牌组工具栏，完整记录采用独立滚动的原生弹窗。 */
.wish-deck-tools { display:flex; align-items:center; gap:5px }
.wish-share-button { gap:5px; width:auto; padding-inline:8px }
.wish-display-settings { position:relative }
.wish-display-settings summary { list-style:none; cursor:pointer }
.wish-display-settings summary::-webkit-details-marker { display:none }
.wish-display-settings section { position:absolute; inset:calc(100% + 6px) 0 auto auto; width:225px; display:grid; gap:9px; z-index:120; box-shadow:0 6px 20px #0002 }
.wish-display-settings input { cursor:pointer; accent-color:var(--mg-accent) }
.wish-records-dialog { --wish-dialog-bg:#f4f7fd; position:fixed; inset:0; padding:0; margin:auto; color:var(--mg-text); background:var(--wish-dialog-bg); border:1px solid var(--mg-line); border-radius:14px; width:min(900px, calc(100vw - 24px)); max-height:calc(100dvh - 24px) }
/* 弹窗及分页条采用实色，只保留弹窗自身的一层表面。 */
.mg.mg-dark .wish-records-dialog { --wish-dialog-bg:#1c2846 }
.radiance-toggle { white-space:nowrap; padding:3px 7px }
.wish-records-content footer,.wish-records-content .mg-pager,.wish-records-content .mg-pager .mg-btn { background:var(--wish-dialog-bg); backdrop-filter:none; -webkit-backdrop-filter:none; box-shadow:none }
.wish-records-dialog::backdrop { background:#0d142880 }
.wish-records-content { display:flex; flex-direction:column; gap:12px; padding:18px; max-height:calc(100dvh - 26px) }
.wish-records-content :is(header,footer) { display:flex; justify-content:space-between; align-items:center; gap:8px }
.wish-records-content .mg-table-wrap { min-height:0; overflow:auto }
.wish-records-content .mg-table th { position:sticky; top:0; z-index:1; background:var(--mg-side) }
.wish-record-item { display:flex; align-items:center; gap:6px; white-space:nowrap }
.wish-record-item .mg-item-icon,.wish-banner-pulls .mg-item-icon { width:26px; height:26px; border-radius:6px }
.wish-banner-pulls { display:flex; flex-wrap:wrap; gap:6px }
.wish-banner-pulls .wish-tip-anchor { display:flex; align-items:center; gap:4px; font-size:12px }
.budget-total { font-size:34px }
.short-num { width:76px }
.banner-filters .mg-chip:last-child { margin-left:auto }.banner-group,.banner-phase,.banner-card { display:grid; gap:10px; min-width:0 }
.banner-group header { display:flex; align-items:baseline; gap:12px; border-bottom:1px solid var(--mg-line); padding-bottom:6px }.banner-group header h2 { font-size:26px; line-height:1.1 }
/* 每个版本共用列宽，跨上下半对齐卡池名称、UP、抽数和实际出货。 */
.banner-group { grid-template-columns:11rem max-content max-content minmax(0,1fr); column-gap:16px }
.banner-group > header,.banner-phase,.banner-cards,.banner-card { grid-column:1 / -1 }
.banner-phase,.banner-cards,.banner-card { display:grid; grid-template-columns:subgrid }
.banner-phase > small { grid-column:1 / -1 }
.banner-card { padding:10px 14px; border-radius:12px; align-items:center }
.banner-card.is-unpulled { opacity:.55 }
.banner-name,.banner-count,.banner-results { display:grid; gap:5px; min-width:0 }
.banner-name strong { font-size:15px; line-height:1.35 }
.banner-count b { font-size:20px; white-space:nowrap }.banner-count b small { font-size:12px; font-weight:400 }
.banner-up { display:flex; align-items:center; gap:6px; flex-wrap:wrap }.banner-up .mg-item-icon { width:40px; height:40px; border-radius:10px; background:#b18c5a }.banner-up .up-four .mg-item-icon { width:28px; height:28px; border-radius:7px; background:#917fa4 }
.banner-divider { width:1px; height:24px; margin:0 4px; background:var(--mg-line) }
.banner-four-items { display:flex; flex-wrap:wrap; gap:6px }.banner-four-items .wish-tip-anchor { position:relative }.banner-four-items .mg-item-icon { width:30px; height:30px; border-radius:7px }.banner-four-items .is-up { outline:2px solid var(--mg-accent); outline-offset:1px }.banner-four-items b { position:absolute; right:0; bottom:0; min-width:14px; border-radius:5px 0 7px; background:#000a; color:#fff; font-size:10px; line-height:13px; text-align:center; padding:0 2px }
.wish-banner-pulls .wish-tip-anchor > span { display:grid; justify-items:start; gap:2px }.wish-banner-pulls .mg-item-icon { width:34px; height:34px; border-radius:8px }
.earlier { justify-self:center }
/* 预测两列作为页签直接子项，同步进场，标题和提示保持通栏。 */
.wish-page.is-predict { display:grid; grid-template-columns:minmax(250px,340px) minmax(0,1fr); align-items:start }
.wish-page.is-predict > :not(.wish-predict-budget):not(.wish-predict-result) { grid-column:1 / -1 }
.wish-predict-budget,.wish-predict-result { min-width:0 }
/* 资源行的开关保留键盘焦点和名称，未计入的折算量仍可查阅。 */
.wish-resource { align-items:center; justify-content:flex-start; border-bottom:1px solid var(--mg-line); font-size:13px }
.wish-resource .mg-item-icon { width:30px; height:30px; border-radius:6px }
.wish-resource b { margin-left:auto; white-space:nowrap; font-variant-numeric:tabular-nums }
.wish-resource .read-switch { flex:none; cursor:pointer }
.wish-resource .read-switch:focus-visible { outline:2px solid var(--mg-accent); outline-offset:2px }
.wish-resource.excluded { opacity:.75 }
.extra-wishes { display:flex; align-items:center; justify-content:space-between; gap:8px }
.wish-predict-pity { display:grid; gap:5px; font-variant-numeric:tabular-nums }
.predict-target { display:grid; gap:8px; background:var(--mg-soft); border:1px solid var(--mg-line); padding:14px; border-radius:12px }
.predict-chance { display:block; position:relative; overflow:hidden; width:100%; height:13px; border-radius:6px; background:var(--mg-line) }.predict-chance i { position:absolute; inset:0; transform-origin:left; background:var(--mg-accent) }
/* 总结保持图鉴格子布局，物品数量与详情入口在同一按钮内。 */
.wish-inventory { display:grid; gap:10px }.wish-inventory h2 { font-size:15px }.wish-inventory h2 small { font-size:12px; font-weight:400 }.wish-inventory ul { display:grid; grid-template-columns:repeat(auto-fill,minmax(72px,1fr)); gap:12px 8px; padding:0; list-style:none }.wish-inventory button { display:grid; justify-items:center; gap:4px; width:100%; border:0; background:transparent; color:inherit; font-size:12px }.wish-inventory .mg-item-icon { width:60px; height:60px; border-radius:10px }.wish-inventory button span { max-width:100%; overflow:hidden; text-overflow:ellipsis; white-space:nowrap }
/* 不使用 @layer，避免独立导入时过渡被通用样式覆盖。 */
@keyframes wish-ledger-rise { from { opacity:0; transform:translateY(10px) } }
@media(prefers-reduced-motion:no-preference) {
  :root:not([data-reduce-motion='true']) .wish-predict-budget,:root:not([data-reduce-motion='true']) .wish-predict-result,:root:not([data-reduce-motion='true']) .predict-target { animation:wish-ledger-rise 450ms cubic-bezier(.22,1,.36,1) backwards }
  :root:not([data-reduce-motion='true']) .predict-chance i { transition:transform 450ms cubic-bezier(.22,1,.36,1), background-color 300ms ease }
}
/* 版本历史在自身范围内横向滚动，表头与最左一列保持可见。 */
.history-wrap { overflow:auto; max-width:100%; max-height:70vh; border:1px solid var(--mg-line); border-radius:12px; background:var(--mg-panel) }
.history-table { border-collapse:separate; border-spacing:0; width:max-content; font-size:12px }
.history-table :is(th,td) { white-space:nowrap; text-align:center; border-bottom:1px solid var(--mg-line); height:36px; padding:3px 5px; font-weight:400 }
.history-table thead th { position:sticky; top:0; z-index:2; background:var(--mg-side) }
.history-table th:first-child { position:sticky; left:0; min-width:158px; padding:4px 10px; text-align:left; background:var(--mg-panel); z-index:1 }.history-table thead th:first-child { z-index:3; background:var(--mg-side) }
.history-table th > div { display:flex; align-items:center; gap:8px }.history-table .mg-item-icon { width:27px; height:27px; border-radius:6px }
.history-table .v-head span { writing-mode:vertical-rl; transform:rotate(180deg); font-size:10px }.history-table .v-cell { padding:0 2px; min-width:20px }.v-cell span { display:inline-block; width:7px; height:13px; background:var(--mg-soft) }.v-cell span.featured { background:var(--mg-accent) }
/* 集录历史以相同色相的浅色展示，图例和悬停提示均能识别来源。 */
.v-cell span.chronicled,.history-legend i.chronicled { background:color-mix(in srgb,var(--mg-accent) 38%,var(--mg-soft)) }
.history-legend { display:flex; flex-wrap:wrap; align-items:center; gap:8px 16px; color:var(--mg-muted); font-size:11px }.history-legend span { display:flex; align-items:center; gap:5px }.history-legend i { display:inline-block; width:12px; height:12px; border-radius:2px }.history-legend i.featured { background:var(--mg-accent) }
@media(max-width:1100px) { .banner-results { grid-column:1 / -1 }.banner-group { grid-template-columns:minmax(140px,1fr) max-content max-content } }
@media(max-width:760px) { .wish-page.is-predict { grid-template-columns:minmax(0,1fr) }.banner-group { grid-template-columns:minmax(0,1fr) max-content }.banner-up { grid-column:1 / -1; grid-row:2 }.banner-count { grid-column:2; grid-row:1 }.banner-name { grid-column:1; grid-row:1 } }
@media(max-width:720px) { .wish-heading { flex-wrap:wrap }.wish-tabs button { padding:5px 8px } }
@media(max-width:620px) { .wish-share-button span { display:none } .wish-share-button { width:32px; padding-inline:0 } }
</style>
