<template>
  <!-- 独立主视图可由收集页传入领域视图，也可直接传入解析后的账号。 -->
  <section class="furnishing-codex">
    <header class="codex-head">
      <div><h2>{{ t.title ?? '摆设图鉴' }}</h2><small>{{ t.placedNote ?? '已摆放在洞天中的摆设无法读取，不计入背包数量' }}</small></div>
      <div v-if="current" class="codex-stats">
        <div class="mg-panel" :title="t.learnedLine ?? '仅统计可以通过图纸制作的摆设'">
          <small>{{ t.learned ?? '已学会图纸' }}</small>
          <div><b>{{ number(current.learned) }}</b><small v-if="current.learned !== undefined"> / {{ formatNumber(BLUEPRINT_TOTAL) }}</small></div>
          <span v-if="current.learned !== undefined" class="codex-meter"><i :style="{ width: `${current.learned / BLUEPRINT_TOTAL * 100}%` }" /></span>
        </div>
        <div class="mg-panel" :title="t.heldLine ?? '不含已摆放在洞天中的摆设'">
          <small>{{ t.held ?? '背包持有' }}</small><div><b>{{ number(current.held) }}</b> <small v-if="bag">{{ t.kinds ?? '种' }}</small></div>
        </div>
      </div>
    </header>
    <p v-if="!current" class="mg-notice">{{ t.notRead ?? '此快照未读取到摆设图纸和背包中的摆设。' }}</p>
    <template v-else>
      <p v-if="current.learned === undefined" class="mg-notice">{{ t.noBlueprints ?? '此快照未读取到已学会的摆设图纸。' }}</p>
      <p v-if="!bag" class="mg-notice">{{ t.noBag ?? '此快照未读取到背包中的摆设数量。使用望月的自动同步登录游戏后即可读取。' }}</p>
      <!-- 分类显示各自的图纸分母，室内分类顺序与上游一致。 -->
      <div class="codex-tools">
        <div class="mg-chips" role="group" :aria-label="t.categories ?? '分类'">
          <button type="button" class="mg-chip" :aria-pressed="filters.category === null" @click="filters.category = null">{{ t.all ?? '全部' }}</button>
          <button v-for="category in CODEX_CATEGORIES" :key="category.name" type="button" class="mg-chip" :aria-pressed="filters.category === category.name" @click="filters.category = category.name">
            {{ category.name }} <small v-if="category.blueprints > 0 && current.learned !== undefined">{{ current.learnedIn.get(category.name) ?? 0 }}/{{ category.blueprints }}</small>
          </button>
        </div>
        <div class="mg-toolbar">
          <div class="mg-chips" role="group" :aria-label="t.placeLabel ?? '摆放位置'"><button type="button" class="mg-chip" :aria-pressed="filters.place.length===0" @click="filters.place=[]">{{ t.all ?? '全部' }}</button>
            <button v-for="place in places" :key="place" type="button" class="mg-chip" :aria-pressed="filters.place.includes(place)" @click="filters.place = filters.place.includes(place) ? filters.place.filter(value => value !== place) : [...filters.place, place]">{{ placeLabel(place) }}</button>
          </div>
          <input v-model="filters.query" type="search" :aria-label="t.search ?? '搜索摆设'" :placeholder="t.search ?? '搜索摆设'">
          <small aria-live="polite">{{ (t.shown ?? ((shown, total) => `显示 ${shown} / ${total}`))(formatNumber(rows.length), formatNumber(CODEX.length)) }}</small>
        </div>
      </div>
      <!-- 使用网格替代表格行，支持浏览器跳过屏幕外内容的排版与绘制。 -->
      <div class="mg-panel codex-panel">
        <div class="codex-grid codex-columns" :class="{ 'with-bag': bag }">
          <div><button type="button" class="sort" @click="sortBy('name')">{{ t.columns?.item ?? '摆设' }} {{ arrow('name') }}</button>
            <ColumnFilter :label="t.allRarities ?? '全部星级'" :options="rarityOptions" :picks="filters.rarity" @update:picks="filters.rarity=$event" />
          </div>
          <div><ColumnFilter :label="t.columns?.origin ?? '获取'" :options="originOptions" :picks="filters.origin" @update:picks="filters.origin=$event" /></div>
          <div v-if="bag" class="align-end"><button type="button" class="sort" @click="sortBy('have', true)">{{ t.columns?.have ?? '背包' }} {{ arrow('have') }}</button></div>
          <div class="align-end"><button type="button" class="sort" @click="sortBy('blueprint')">{{ t.columns?.status ?? '状态' }} {{ arrow('blueprint') }}</button>
             <ColumnFilter :label="t.columns?.status ?? '状态'" :options="blueprintOptions" :picks="filters.blueprint" @update:picks="filters.blueprint=$event" />
          </div>
        </div>
        <ul :aria-label="t.title ?? '摆设图鉴'">
          <li v-for="row in visible" :key="row.id" class="codex-grid codex-row" :class="{ 'with-bag': bag }">
            <div class="codex-item"><MoongazerIcon :name="row.info.icon" :alt="row.info.name" :rarity="row.info.rarity" :path="path" />
              <div><button type="button" class="item-name" aria-haspopup="dialog" @click="openDetail(row.id)">{{ row.info.name }}</button><small><span class="rarity" :data-rarity="row.info.rarity">{{ row.info.rarity }}★</span> {{ kindLine(row) }}</small></div>
            </div>
            <div class="codex-origin"><span v-if="row.origin === 'craft'">{{ recipeText(row.info) }}</span><small :class="{ primary: row.origin !== 'craft' }">{{ sources(row.info) }}</small>
              <small v-if="price(row) !== undefined" class="coins">{{ row.origin === 'craft' ? (f.blueprintPrice ?? '壶灵出售图纸：') : (f.price ?? '壶灵出售：') }}<MoongazerIcon :name="currency.icon" :alt="currency.name" :path="path" /> ×{{ formatNumber(price(row)) }}</small>
            </div>
            <span v-if="bag" class="align-end" :class="{ muted: row.have === 0 }">{{ formatNumber(row.have) }}</span>
            <div class="align-end codex-status"><span :class="row.blueprint">{{ blueprintLabel(row.blueprint) }}</span><small v-if="row.blueprint === 'none' && !row.have">{{ row.have === undefined ? (t.bagNotRead ?? '背包数量未读取到') : (t.maybePlaced ?? '背包中暂无，可能已摆放') }}</small></div>
          </li>
        </ul>
        <div v-if="!rows.length" class="codex-empty">{{ t.noMatch ?? '无符合条件的摆设' }} <button type="button" class="mg-btn" @click="reset">{{ t.clearFilters ?? '清除筛选' }}</button></div>
        <div v-if="visible.length < rows.length" ref="sentinel" class="codex-more"><button type="button" class="mg-btn" @click="limit += BATCH">{{ t.loadMore ?? '加载更多' }}</button></div>
      </div>
    </template>
    <!-- 原生弹窗提供焦点约束与 Esc 关闭，详情与列表使用同一条实时记录。 -->
    <dialog ref="detail" class="codex-dialog" :aria-labelledby="`${dialogId}-title`" @click.self="detail.close()" @close="copied = ''">
      <template v-if="selected">
        <header><MoongazerIcon :name="selected.info.icon" :alt="selected.info.name" :rarity="selected.info.rarity" :path="path" /><div><h2 :id="`${dialogId}-title`">{{ selected.info.name }}</h2><small>{{ selected.info.rarity }}★ · {{ kindLine(selected) }}</small></div></header>
        <dl>
          <dt>{{ t.columns?.status ?? '状态' }}</dt><dd :class="selected.blueprint">{{ blueprintLabel(selected.blueprint) }}</dd>
          <dt>{{ t.columns?.have ?? '背包' }}</dt><dd>{{ selected.have === undefined ? (t.bagNotRead ?? '背包数量未读取到') : formatNumber(selected.have) }}<small v-if="selected.have === 0"> · {{ t.maybePlaced ?? '背包中暂无，可能已摆放' }}</small></dd>
          <template v-if="selected.origin === 'craft'"><dt>{{ t.origins?.craft ?? '可制作' }}</dt><dd>{{ recipeText(selected.info) }}</dd></template>
          <dt>{{ t.columns?.origin ?? '获取' }}</dt><dd>{{ sources(selected.info) || originLabel(selected.origin) }}</dd>
          <template v-if="price(selected) !== undefined"><dt>{{ selected.origin === 'craft' ? (f.blueprintPrice ?? '壶灵出售图纸：') : (f.price ?? '壶灵出售：') }}</dt><dd class="coins"><MoongazerIcon :name="currency.icon" :alt="currency.name" :path="path" /> ×{{ formatNumber(price(selected)) }}</dd></template>
        </dl>
        <footer><small role="status">{{ copied }}</small><button type="button" class="mg-btn" @click="copyName">{{ f.copyName ?? '点击复制名称' }}</button><button type="button" class="mg-btn" autofocus @click="detail.close()">{{ t.close ?? '关闭' }}</button></footer>
      </template>
    </dialog>
  </section>
</template>

<script setup>
// 列表移植自望月 9d045d1；弹窗沿用 FurnishingDetail 的配方、来源与宝钱规则。
import { computed, nextTick, onBeforeUnmount, ref, reactive, useId, watch } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import ColumnFilter from './components/ColumnFilter.vue'
import { BLUEPRINT_TOTAL, CODEX, CODEX_CATEGORIES, codexView, listedCodex } from './upstream/domain/furnishingCodex'
import { lookup } from './upstream/domain/names'
import { text } from './upstream/i18n'
import { formatNumber } from './upstream/lib/format'

// view 优先，父级可复用同一个计算结果；account 用于独立挂载。
const props = defineProps({ view: Object, account: Object, path: String })
const t = text.furnishingCodexPage ?? {}
const f = text.furnishingPage ?? {}
const current = computed(() => props.view ?? (props.account ? codexView(props.account) : undefined))
const bag = computed(() => current.value?.held !== undefined)
const currency = lookup('materials', 'RealmCurrency')
const number = value => value === undefined ? (text.snapshot?.notRead ?? '未读取到') : formatNumber(value)
const places = ['indoor', 'outdoor']
const origins = ['all', 'craft', 'tubby', 'other']
const blueprints = ['all', 'learned', 'notLearned', 'none']
const rarities = [0, 5, 4, 3, 2]
const rarityOptions = computed(() => rarities.slice(1).map(value => ({ value, label: `${value} 星` })))
const originOptions = computed(() => origins.slice(1).map(value => ({ value, label: originLabel(value) })))
const blueprintOptions = computed(() => blueprints.slice(1).map(value => ({ value, label: blueprintLabel(value) })))
const placeLabel = key => t.places?.[key] ?? ({ indoor: '室内', outdoor: '室外' }[key])
const originLabel = key => t.origins?.[key] ?? ({ all: '全部', craft: '可制作', tubby: '壶灵出售', other: '其他' }[key])
const blueprintLabel = key => t.blueprints?.[key] ?? ({ all: '全部', learned: '已学会图纸', notLearned: '未学会图纸', none: '无图纸', notRead: '图纸未读取到' }[key])

// 新文案均提供中文回退，待整合任务统一加入语言包。
function kindLine(row) {
  if (t.kindLine) return t.kindLine(row)
  const types = row.types.join('、')
  const place = [row.indoor && '室内', row.outdoor && '室外'].filter(Boolean).join('、')
  return [row.category, types, ...(/室[内外]/.test(types) ? [] : [place])].join(' · ')
}
function recipeText(info) {
  const parts = Object.entries(info.recipe ?? {}).map(([key, count]) => `${lookup('materials', key).name} ×${formatNumber(count)}`)
  return parts.length ? (f.recipe ?? (items => `配方：${items.join('、')}`))(parts) : ''
}
const sources = info => (f.sources ?? (items => items.join('、')))(info.source ?? [])
const price = row => row.origin === 'craft' ? row.info.blueprintPrice : row.info.price

// 筛选与排序保持独立，切换条件后恢复首批，名称搜索不扩展到来源。
const initialFilters = () => ({ category: null, place: [], rarity: [], origin: [], blueprint: [], query: '' })
const filters = reactive(initialFilters())
const sort = ref(null)
const order = ['learned', 'notLearned', 'notRead', 'none']
const rows = computed(() => {
  const list = current.value ? listedCodex(current.value, filters) : []
  if (!sort.value) return list
  const { key, desc } = sort.value
  const value = row => key === 'name' ? row.info.name : key === 'blueprint' ? order.indexOf(row.blueprint) : row.have
  return [...list].sort((a, b) => {
    const av = value(a), bv = value(b)
    const compared = typeof av === 'string' ? av.localeCompare(bv, 'zh-CN') : (av ?? 0) - (bv ?? 0)
    return (desc ? -compared : compared) || a.id - b.id
  })
})
function sortBy(key, firstDesc = false) {
  sort.value = sort.value?.key === key ? (sort.value.desc === firstDesc ? { key, desc: !firstDesc } : null) : { key, desc: firstDesc }
}
const arrow = key => sort.value?.key === key ? (sort.value.desc ? '↓' : '↑') : ''
function reset() { Object.assign(filters, initialFilters()); sort.value = null }

// 先绘制一批，滚动接近底部再加载；无观察器时仍可手动继续加载。
const BATCH = 80
const limit = ref(BATCH)
const visible = computed(() => rows.value.slice(0, limit.value))
const sentinel = ref(null)
let observer
watch([rows, current], () => { limit.value = BATCH })
watch([sentinel, limit, rows], () => {
  observer?.disconnect()
  if (!sentinel.value || typeof IntersectionObserver === 'undefined') return
  observer = new IntersectionObserver(entries => {
    if (entries.some(entry => entry.isIntersecting)) limit.value = Math.min(rows.value.length, limit.value + BATCH)
  }, { rootMargin: '300px' })
  observer.observe(sentinel.value)
}, { flush: 'post' })
onBeforeUnmount(() => observer?.disconnect())

// 切换账号时关闭旧详情，避免将旧账号数量留在弹窗中。
const detail = ref(null)
const dialogId = useId()
const picked = ref(null)
const selected = computed(() => current.value?.rows.find(row => row.id === picked.value))
const copied = ref('')
watch(current, () => { detail.value?.close(); picked.value = null; copied.value = '' })
async function openDetail(id) {
  picked.value = id
  copied.value = ''
  await nextTick()
  if (selected.value && !detail.value.open) detail.value.showModal()
}
async function copyName() {
  const name = selected.value?.info.name
  if (!name) return
  try {
    await navigator.clipboard.writeText(name)
    if (selected.value?.info.name === name) copied.value = f.copied ?? '已复制'
  } catch {
    // 剪贴板不可用时保留可选择的名称，用户可以手动复制。
    copied.value = t.copyFailed ?? '复制失败，请手动选择名称复制'
  }
}
</script>

<style scoped>
/* 布局宽度、列比例、图标尺寸与上游一致，颜色接入本地望月主题。 */
.furnishing-codex { display:flex; flex-direction:column; gap:16px; max-width:1240px; width:100%; margin:auto; min-width:0; font-variant-numeric:tabular-nums }
.codex-head,.codex-stats,.codex-tools,.codex-dialog header,.codex-dialog footer { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:12px }
h2 { font-size:20px; margin:0 0 4px }.furnishing-codex small,.muted { color:var(--mg-muted) }
.codex-stats .mg-panel { display:grid; gap:5px; min-width:150px; padding:8px 12px; border:1px solid var(--mg-inset-line); background:var(--mg-inset-bg); box-shadow:var(--mg-inset-shadow); backdrop-filter:none; -webkit-backdrop-filter:none }.codex-stats b { font-size:20px }
.codex-meter { display:block; height:6px; border-radius:6px; background:var(--mg-line); overflow:hidden }.codex-meter i { display:block; height:100%; background:var(--mg-accent) }
.codex-tools > .mg-toolbar { margin-left:auto }.mg-chips { flex-wrap:wrap }.mg-chip { border-radius:25px; font-size:13px }.mg-chip small { color:inherit }
.codex-panel { padding:8px; overflow-x:auto }.codex-grid { display:grid; grid-template-columns:34% minmax(0,1fr) 164px; min-width:620px }.codex-grid.with-bag { grid-template-columns:34% minmax(0,1fr) 88px 164px; min-width:708px }
.codex-columns { font-size:12px; color:var(--mg-muted); align-items:center }.codex-columns > div { padding:6px 10px; display:flex; gap:5px; align-items:center; flex-wrap:wrap }.codex-columns select { min-width:0; max-width:100%; padding:3px; background:var(--mg-field,var(--mg-surface,var(--mg-soft))); color:var(--mg-text); border:1px solid var(--mg-line); border-radius:5px }
.sort,.item-name { border:0; background:transparent; padding:0; text-align:left; color:inherit; cursor:pointer }.sort:hover,.item-name:hover { color:var(--mg-accent) }.sort:focus-visible,.item-name:focus-visible { outline:2px solid var(--mg-accent); outline-offset:3px }
ul { margin:0; padding:0; list-style:none }.codex-row { align-items:center; border-top:1px solid var(--mg-line); padding:6px 0; font-size:13px; content-visibility:auto; contain-intrinsic-size:auto 71px }.codex-row > * { padding:0 10px; min-width:0 }
.codex-item { display:flex; gap:10px; align-items:center }.codex-item > div { min-width:0; display:flex; flex-direction:column; gap:2px }.codex-item .mg-item-icon { flex:none; width:36px; height:36px; border-radius:7px }.codex-item small { font-size:12px }.rarity { color:var(--mg-gold); white-space:nowrap }
.codex-origin,.codex-status { display:flex; flex-direction:column; overflow-wrap:anywhere }.codex-origin small,.codex-status small { font-size:12px }.codex-origin .primary { font-size:13px; color:var(--mg-text) }.coins { display:inline-flex; align-items:center; gap:4px }.coins .mg-item-icon { width:16px; height:16px; flex:none; font-size:9px }
.align-end { text-align:right; justify-content:flex-end }.learned { color:var(--mg-ok,var(--mg-accent)) }.notLearned { color:var(--mg-warn,var(--mg-gold)) }.none,.notRead { color:var(--mg-muted) }.codex-empty,.codex-more { padding:18px 10px; text-align:center }
/* 原生弹窗沿用同一套圆角、分隔线与响应式间距。 */
.codex-dialog { width:min(620px,calc(100vw - 32px)); max-height:85vh; overflow:auto; padding:22px; border:1px solid var(--mg-rim-side); border-radius:18px; background:var(--mg-glass-overlay); color:var(--mg-text); backdrop-filter:var(--mg-glass-blur); -webkit-backdrop-filter:var(--mg-glass-blur); box-shadow:var(--mg-glass-pop-shadow) }.codex-dialog::backdrop { background:var(--mg-overlay-scrim); backdrop-filter:blur(3px) }.codex-dialog header { justify-content:flex-start; flex-wrap:nowrap }.codex-dialog header .mg-item-icon { width:64px; height:64px; flex:none; border-radius:10px }.codex-dialog h2 { font-size:18px }.codex-dialog dl { display:grid; grid-template-columns:auto minmax(0,1fr); gap:10px 16px; margin:20px 0; font-size:13px }.codex-dialog dt { color:var(--mg-muted) }.codex-dialog dd { margin:0; overflow-wrap:anywhere }.codex-dialog footer { justify-content:flex-end; border-top:1px solid var(--mg-line); padding-top:14px }.codex-dialog footer small { margin-right:auto }
@media(max-width:700px) { .codex-head { align-items:flex-start }.codex-stats { width:100% }.codex-stats > div { flex:1 }.codex-dialog { padding:16px }.codex-dialog dl { gap:10px }.codex-dialog header .mg-item-icon { width:48px; height:48px } }
</style>
