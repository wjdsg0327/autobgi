<template>
  <CharacterDetail v-if="openedCharacter" :character="openedCharacter" :order="shownCharacters" :account="account" :previous="previous" :path="path" :wishes="wishes" :plan="plan" @back="detailKey = ''" @select="detailKey = $event" @plan-goal="emit('plan-goal',$event)" />
  <section v-else ref="inventory" class="mg-work inv" :data-tab="tab">
    <header class="inv-header">
      <div class="mg-heading"><h1>{{ labels.title }}</h1><small>{{ subtitle }} · {{ text.characters.snapshotAt(formatDateTime(takenAt)) }}<template v-if="tab === 'characters'"> · {{ labels.openHint }}</template></small></div>
      <div v-if="tab === 'materials'" class="inv-tools">
        <template v-if="allCount">
          <label v-if="canCompare"><input v-model="onlyChanged" type="checkbox">仅显示有变化</label>
          <label class="inv-search"><SearchOutlined /><input v-model="query" type="search" :placeholder="labels.search" :aria-label="labels.search"></label>
        </template>
        <button ref="overflowTrigger" type="button" class="mg-btn inv-overflow-btn" aria-haspopup="dialog" :aria-controls="overflowDialogId" @click="openOverflow">
          溢出检查<span v-if="overflowMaterials.length" class="chip-count">({{ overflowMaterials.length }})</span>
        </button>
      </div>
    </header>
    <!-- 左侧筛选分类，右侧放搜索、排序与视图控制；窄屏时自然换行。 -->
    <div v-if="allCount" class="inv-bar">
      <div class="mg-chips inv-chips" role="group" aria-label="分类筛选">
        <button v-for="[key, name, icon] in filters" :key="String(key)" type="button" class="mg-chip" :aria-pressed="category === key" :aria-label="tab === 'characters' && key ? name + '元素' : name" :title="tab === 'characters' && key ? name + '元素' : name" @click="category = key">
          <MoongazerIcon v-if="icon" :class="tab === 'characters' ? 'inv-glyph' : 'mg-type-glyph'" :name="icon" :alt="name" :path="path" glyph />
          <template v-if="tab !== 'characters' || !icon">{{ name }}</template><span v-if="tab === 'materials'" class="chip-count">{{ materialCounts.get(key) || 0 }}</span>
        </button>
      </div>
      <div v-if="tab !== 'materials'" class="inv-tools">
        <!-- 星级与元素组合筛选，切换明细时继续沿用筛选后的角色顺序。 -->
        <label v-if="tab === 'characters'">星级<select v-model="rarity"><option :value="null">全部星级</option><option :value="5">5★</option><option :value="4">4★</option></select></label>
        <label class="inv-search"><SearchOutlined /><input v-model="query" type="search" :aria-label="'搜索'+labels.title" :placeholder="'搜索'+labels.title"></label>
        <label v-if="tab === 'weapons' || tab === 'artifacts'"><input v-model="onlyFree" type="checkbox">仅显示未装备</label>
        <label v-if="tab === 'artifacts'">套装<select v-model="set"><option :value="null">全部</option><option v-for="item in artifactSets" :key="item.value" :value="item.value">{{ item.label }} ({{ item.count }})</option></select></label>
        <template v-if="tab === 'artifacts'">
          <label>星级<select v-model="artifactRarity"><option v-for="item in ARTIFACT_RARITY_OPTIONS" :key="String(item.value)" :value="item.value">{{ item.label }}</option></select></label>
          <label>等级<select v-model="artifactLevel"><option v-for="item in ARTIFACT_LEVEL_OPTIONS" :key="String(item.value)" :value="item.value">{{ item.label }}</option></select></label>
          <label>主词条<select v-model="artifactMainStat"><option :value="null">全部主词条</option><option v-for="item in artifactMainStats" :key="item.value" :value="item.value">{{ item.label }} ({{ item.count }})</option></select></label>
          <label>排序<select v-model="artifactSort"><option v-for="item in ARTIFACT_SORT_OPTIONS" :key="item.value" :value="item.value">{{ item.label }}</option></select></label>
          <button type="button" class="mg-btn" :aria-expanded="artifactSubstatOpen" @click="artifactSubstatOpen = !artifactSubstatOpen">副词条<span v-if="artifactSubstats.length"> ({{ artifactSubstats.length }})</span></button>
          <button v-if="hasArtifactFilters" type="button" class="mg-btn" @click="resetArtifactFilters">重置筛选</button>
        </template>
        <template v-else>
          <label>排序<select v-model="sort"><option v-for="(name,key) in labels.sorts" :key="key" :value="key">{{ name }}</option><option v-if="tab === 'characters'" value="mark">{{ text.characterDetail.markTitle }}</option></select></label>
          <div class="inv-segment" aria-label="显示方式">
            <button :aria-pressed="!table" aria-label="卡片" title="卡片" @click="table = false"><AppstoreOutlined /></button>
            <button :aria-pressed="table" :aria-label="tab === 'characters' ? '列表' : '表格'" :title="tab === 'characters' ? '列表' : '表格'" @click="table = true"><UnorderedListOutlined /></button>
          </div>
        </template>
        <small>{{ labels.shown(formatNumber(rows.length),formatNumber(allCount)) }}</small>
      </div>
    </div>
    <ArtifactSubstatPanel v-if="tab === 'artifacts' && artifactSubstatOpen" :substats="artifactSubstats" :mode="artifactSubstatMode" :min-match="artifactSubstatMinMatch" :include-unactivated="artifactIncludeUnactivated" @update:substats="artifactSubstats = $event" @update:mode="artifactSubstatMode = $event" @update:min-match="artifactSubstatMinMatch = $event" @update:include-unactivated="artifactIncludeUnactivated = $event" @clear="artifactSubstats = []" />
    <p v-if="!allCount || !rows.length" class="mg-notice">{{ !allCount ? labels.empty : labels.none }}</p>
    <template v-else>
      <!-- 表格仍可用键盘打开角色，略窄的窗口允许在表格内横向滚动。 -->
      <div v-if="table" class="mg-table-wrap"><table class="mg-table">
        <thead><tr><th v-for="name in columns" :key="name">{{ name }}</th></tr></thead>
        <tbody><tr v-for="r in rows" :key="r.id">
          <td><component :is="tab === 'characters' ? 'button':'span'" class="inv-table-name" @click="tab === 'characters' && (detailKey = r.id)"><MoongazerIcon :name="r.icon" :alt="r.name" :path="path" :rarity="r.rarity" /><span><b>{{ r.name }}</b><small>{{ r.type }}</small></span></component></td>
          <template v-if="tab === 'characters'"><td>{{ r.character.level }}</td><td>{{ r.character.constellation }}命</td><td>{{ r.info.friendship ?? '—' }}</td><td>{{ r.info.talents.map(v => v.total).join('/') }}</td><td>{{ r.info.weapon ? r.info.weapon.name+' · 精'+r.info.weapon.refinement : '未装备武器' }}</td><td>{{ r.info.sets?.map(v => v.name+' ×'+v.count).join('、') || '—' }}</td><td>{{ r.info.mark ? r.info.mark.total.toFixed(1)+' · '+r.info.mark.grade : '不评分' }}</td></template>
          <template v-else><td>{{ r.type }}</td><td>{{ r.rarity }}★</td><td>{{ r.weapon.level }} / {{ levelCap(r.weapon.ascension) }}</td><td>精{{ r.weapon.refinement }}</td><td>{{ r.wielder?.name || '未装备' }}</td><td>{{ r.weapon.lock ? '已锁定' : '—' }}</td></template>
        </tr></tbody>
      </table></div>
      <template v-else>
        <section v-for="[name,items] in groups" :key="name" class="inv-section">
          <div v-if="name" class="inv-type"><h2>{{ name }}</h2><small>{{ materialsByGroup.get(name) }} 种</small></div>
          <div class="mg-cards inv-grid">
          <InventoryCard v-for="item in items" :key="item.id" :item="tab === 'characters' ? {...item,info:{...item.info,mark:marks.get(item.character.key)}} : item" :kind="tab" :path="path" @open="detailKey = item.id" />
          </div>
        </section>
      </template>
      <div v-if="tab === 'artifacts' && pages > 1" class="mg-pager"><button class="mg-btn" :disabled="page === 1" @click="turnPage(-1)">上一页</button><span>第 {{ page }} / {{ pages }} 页</span><button class="mg-btn" :disabled="page === pages" @click="turnPage(1)">下一页</button></div>
      <button v-if="tab === 'materials' && limit < rows.length" ref="more" class="mg-btn inv-more" @click="limit += 96">显示更多物品</button>
    </template>
    <dialog v-if="tab === 'materials'" ref="overflowDialog" :id="overflowDialogId" class="inv-overflow-dialog" :aria-labelledby="overflowTitleId" @click.self="closeOverflow" @close="restoreOverflowFocus">
      <div class="inv-overflow-content">
        <header class="inv-overflow-header">
          <div>
            <h2 :id="overflowTitleId">溢出检查</h2>
            <small>数量大于 {{ formatNumber(OVERFLOW_THRESHOLD) }} 的材料 · 共 {{ overflowMaterials.length }} 项</small>
          </div>
          <button type="button" autofocus aria-label="关闭" @click="closeOverflow"><CloseOutlined /></button>
        </header>
        <p v-if="!allCount" class="mg-notice">此快照不含背包数据。</p>
        <p v-else-if="!overflowMaterials.length" class="mg-notice">当前没有数量超过 {{ formatNumber(OVERFLOW_THRESHOLD) }} 的材料。</p>
        <div v-else class="mg-table-wrap">
          <table class="mg-table inv-overflow-table">
            <thead>
              <tr><th>材料</th><th>分类</th><th>类型</th><th class="num">数量</th></tr>
            </thead>
            <tbody>
              <tr v-for="item in overflowMaterials" :key="item.key">
                <td><span class="inv-table-name"><MoongazerIcon :name="item.icon" :alt="item.name" :path="path" :rarity="item.rarity" /><b>{{ item.name }}</b></span></td>
                <td>{{ text.materials.tabs[item.tab] || item.tab }}</td>
                <td>{{ item.type || text.materials.noType }}</td>
                <td class="num"><b>{{ formatNumber(item.count) }}</b></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </dialog>
  </section>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { AppstoreOutlined, CloseOutlined, SearchOutlined, UnorderedListOutlined } from '@ant-design/icons-vue'
import MoongazerIcon from './MoongazerIcon.vue'
import InventoryCard from './InventoryCard.vue'
import ArtifactSubstatPanel from './ArtifactSubstatPanel.vue'
import CharacterDetail from './CharacterDetail.vue'
import { text } from './upstream/i18n'
import { formatDateTime, formatNumber } from './upstream/lib/format'
import { ELEMENTS, ELEMENT_ICONS, WEAPON_TYPES, WEAPON_TYPE_ICONS } from './upstream/domain/elements'
import { SLOTS, SLOT_ICONS } from './upstream/domain/good'
import { characterData, MATERIAL_TABS } from './upstream/domain/names'
import { artifactIcon, levelCap, statName } from './upstream/domain/builds'
import { visibleCharacters } from './upstream/features/characters/order'
import { cardInfos } from './upstream/features/characters/cardInfo'
import { artifactMarks } from './upstream/domain/artifactMark'
import { weaponCounts, weaponRows, visibleWeapons } from './upstream/features/weapons/order'
import { artifactCounts, artifactRows, setOptions } from './upstream/features/artifacts/order'
import { materialRows, tabCounts, tabGroups, visibleRows } from './upstream/features/materials/order'
import { preference, savePreference } from './client'
import { ARTIFACT_LEVEL_OPTIONS, ARTIFACT_RARITY_OPTIONS, ARTIFACT_SORT_OPTIONS, ARTIFACT_SORT_VALUES, filterAndSortArtifacts, mainStatOptions } from './artifactFilter.mjs'

// 保存本页筛选。角色明细和头像切换使用与列表相同的筛选顺序。
const props = defineProps({ tab:String, account:Object, previous:Object, comparing:Boolean, takenAt:Number, path:String, wishes:{type:Array,default:()=>[]}, plan:{type:Object,default:null} })
const emit = defineEmits(['plan-goal'])
const query = ref(''), category = ref(props.tab === 'materials' ? 'develop' : null), set = ref(null)
const rarity = ref(null)
const sort = ref(props.tab === 'characters' ? 'level' : 'rarity')
const onlyFree = ref(false), onlyChanged = ref(false), table = ref(false), detailKey = ref('')
const page = ref(1), limit = ref(96), more = ref(null), inventory = ref(null)
// 圣遗物筛选独立存放，副词条条件随本次页面查看使用；排序偏好跨页面保存。
const artifactRarity = ref(null), artifactLevel = ref(null), artifactMainStat = ref(null)
const artifactSubstatOpen = ref(false), artifactSubstatMode = ref('all'), artifactSubstatMinMatch = ref(1)
const artifactIncludeUnactivated = ref(true), artifactSubstats = ref([])
const savedArtifactSort = preference('artifactSort', 'default')
const artifactSort = ref(ARTIFACT_SORT_VALUES.includes(savedArtifactSort) ? savedArtifactSort : 'default')
const OVERFLOW_THRESHOLD = 8000
const overflowDialogId = 'inv-overflow-dialog'
const overflowTitleId = 'inv-overflow-title'
const overflowDialog = ref(null), overflowTrigger = ref(null)
const openedCharacter = computed(() => props.account.characters.find(c => c.key === detailKey.value))
const labels = computed(() => text[props.tab])
const infos = computed(() => cardInfos(props.account))
const weapons = computed(() => weaponRows(props.account.weapons))
const artifacts = computed(() => artifactRows(props.account.artifacts))
const artifactSets = computed(() => setOptions(artifacts.value))
const artifactMainStats = computed(() => mainStatOptions(artifacts.value, {
  slot: category.value, set: set.value, onlyFree: onlyFree.value, rarity: artifactRarity.value, level: artifactLevel.value,
}, statName))
const hasArtifactFilters = computed(() => props.tab === 'artifacts' && (category.value !== null || set.value !== null || onlyFree.value || query.value.trim() || artifactRarity.value !== null || artifactLevel.value !== null || artifactMainStat.value !== null || artifactSubstats.value.length > 0))
const canCompare = computed(() => !!props.previous?.materials.size)
const materials = computed(() => materialRows(props.account,canCompare.value ? props.previous : null))
const overflowMaterials = computed(() => materials.value
  .filter(row => row.tab !== 'currency' && row.count > OVERFLOW_THRESHOLD)
  .sort((a, b) => b.count - a.count || (b.rarity ?? 0) - (a.rarity ?? 0) || a.name.localeCompare(b.name)))
const matchedMaterials = computed(() => visibleRows(materials.value,{onlyChanged:onlyChanged.value && canCompare.value,query:query.value}))
const materialCounts = computed(() => tabCounts(matchedMaterials.value))
const materialGroups = computed(() => tabGroups(matchedMaterials.value,category.value))
const materialsByGroup = computed(() => new Map(materialGroups.value.map(g => [g.title,g.rows.length])))
// 角色评分映射供列表评分排序使用；已有 cardInfos 评分优先复用。
const marks = computed(() => new Map(props.account.characters.map(character => [character.key,infos.value.get(character.key)?.mark])))
const shownCharacters = computed(() => visibleCharacters(props.account.characters,{element:category.value,rarity:rarity.value,query:query.value,sort:sort.value,marks:marks.value}))

// 武器类型和圣遗物部位同时显示图标与文字，缺图时仍能识别分类。
const filters = computed(() => {
  if (props.tab === 'materials') return MATERIAL_TABS.map(k => [k,text.materials.tabs[k]])
  const [keys, names, icons] = props.tab === 'characters'
    ? [ELEMENTS, text.game.elements, ELEMENT_ICONS]
    : props.tab === 'weapons'
      ? [WEAPON_TYPES, text.game.weaponTypes, WEAPON_TYPE_ICONS]
      : [SLOTS, text.game.slots, SLOT_ICONS]
  return [[null, '全部'], ...keys.map(key => [key, names[key], icons[key]])]
})
const allCount = computed(() => props.tab === 'materials' ? materials.value.length : props.account[props.tab].length)
const subtitle = computed(() => {
  if (props.tab === 'characters') {
    const rarities = props.account.characters.map(c => characterData(c.key).rarity)
    return labels.value.summary(rarities.length,rarities.filter(n => n === 5).length,rarities.filter(n => n === 4).length)
  }
  if (props.tab === 'weapons') { const n = weaponCounts(weapons.value); return labels.value.summary(n.total,n.five,n.four,n.equipped) }
  if (props.tab === 'artifacts') { const n = artifactCounts(artifacts.value); return labels.value.summary(n.total,n.maxed,n.equipped) }
  return labels.value.summary(materials.value.length)+' · '+(props.comparing ? '正在读取上一份快照…' : canCompare.value ? labels.value.compared : labels.value.notCompared)
})
const columns = computed(() => props.tab === 'characters' ? ['角色','等级','命座','好感','天赋','武器','圣遗物','评分'] : ['名称','类型','星级','等级','精炼','装备于','锁定'])

// 复用望月的排序与装备归属，卡片仅补充界面所需的名称、类型和图标。
const rows = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (props.tab === 'characters') return shownCharacters.value.map(character => {
    const data = characterData(character.key)
    return {...data,id:character.key,character,info:infos.value.get(character.key),type:text.game.weaponTypes[data.weapon]}
  })
  if (props.tab === 'weapons') return visibleWeapons(weapons.value,{type:category.value,onlyFree:onlyFree.value,sort:sort.value})
    .filter(r => r.name.toLowerCase().includes(q)).map(r => ({...r,type:text.game.weaponTypes[r.type]}))
  if (props.tab === 'artifacts') return filterAndSortArtifacts(artifacts.value, {
    slot: category.value, set: set.value, onlyFree: onlyFree.value, query: q,
    rarity: artifactRarity.value, level: artifactLevel.value, mainStat: artifactMainStat.value,
    substats: artifactSubstats.value, mode: artifactSubstatMode.value, minMatch: artifactSubstatMinMatch.value,
    includeUnactivated: artifactIncludeUnactivated.value, sort: artifactSort.value,
  }).map(r => ({...r,name:r.setName,icon:artifactIcon(r.artifact.setKey,r.artifact.slotKey)}))
  return materialGroups.value.flatMap(g => g.rows.map(r => ({...r,id:r.key,group:g.title})))
})
const pages = computed(() => Math.max(1,Math.ceil(rows.value.length/60)))
const groups = computed(() => {
  const visible = props.tab === 'artifacts' ? rows.value.slice((page.value-1)*60,page.value*60) : props.tab === 'materials' ? rows.value.slice(0,limit.value) : rows.value
  const grouped = new Map()
  for (const r of visible) {
    const key = r.group || ''
    if (!grouped.has(key)) grouped.set(key,[])
    grouped.get(key).push(r)
  }
  return [...grouped]
})

// 圣遗物每页 60 件，背包随滚动增量显示；不支持观察器的环境仍可手动加载。
watch([query,category,rarity,set,sort,onlyFree,onlyChanged,artifactRarity,artifactLevel,artifactMainStat,artifactSubstats,artifactSubstatMode,artifactSubstatMinMatch,artifactIncludeUnactivated,artifactSort], () => { page.value=1; limit.value=96 })
watch(artifactSort, value => savePreference('artifactSort', value))
watch(artifactMainStats, options => {
  if (artifactMainStat.value !== null && !options.some(option => option.value === artifactMainStat.value)) artifactMainStat.value = null
})
watch(() => artifactSubstats.value.length, length => {
  artifactSubstatMinMatch.value = Math.min(Math.max(1, length), Math.max(1, Math.floor(Number(artifactSubstatMinMatch.value)) || 1))
})
watch(() => props.tab, (value, previous) => {
  if (value === 'artifacts' || previous === 'artifacts') resetArtifactFilters()
})
watch(pages, n => { page.value=Math.min(page.value,n) })
watch(more,(node,old,cleanup) => {
  if (!node || !window.IntersectionObserver) return
  const observer = new IntersectionObserver(([e]) => { if (e.isIntersecting) limit.value+=96 }, {rootMargin:'200px'})
  observer.observe(node); cleanup(() => observer.disconnect())
})
watch([() => props.account, () => props.takenAt], () => {
  if (overflowDialog.value?.open) overflowDialog.value.close()
})
function openOverflow() {
  if (overflowDialog.value && !overflowDialog.value.open) overflowDialog.value.showModal()
}
function closeOverflow() {
  if (overflowDialog.value?.open) overflowDialog.value.close()
}
function restoreOverflowFocus() {
  if (overflowTrigger.value?.isConnected) overflowTrigger.value.focus()
}
function resetArtifactFilters() {
  query.value = ''
  category.value = null
  set.value = null
  onlyFree.value = false
  artifactRarity.value = null
  artifactLevel.value = null
  artifactMainStat.value = null
  artifactSubstats.value = []
  artifactSubstatMode.value = 'all'
  artifactSubstatMinMatch.value = 1
  artifactIncludeUnactivated.value = true
}
async function turnPage(delta) {
  page.value+=delta
  await nextTick()
  // 仅滚动内容区，保持外层窗口标题栏、账号菜单始终处于原位。
  inventory.value?.closest('.mg-viewport')?.scrollTo({top:0})
}
</script>

<style scoped>
/* 标题与工具按客户端分组，筛选行在剩余空间不足时折行。 */
.inv { gap:16px }
.inv-header,.inv-bar,.inv-type,.inv-tools,.inv-tools label,.inv-table-name { display:flex; flex-wrap:wrap; align-items:center; gap:8px }
.inv-header,.inv-bar { justify-content:space-between; gap:12px }
.inv-tools { gap:9px; font-size:13px; color:var(--mg-muted) }
.inv-tools label { gap:6px }
.inv-tools .inv-search { position:relative }
.inv-search .anticon { position:absolute; left:10px; pointer-events:none }
.inv-search input[type=search] { width:147px; padding-left:30px }
.inv-tools select { max-width:165px }
.inv-chips { gap:6px }
.inv-chips .mg-chip { border-radius:30px; min-height:34px; gap:6px; font-size:13px; padding:5px 12px }
.inv-chips .mg-chip:has(.inv-glyph) { padding:0; width:34px }
.inv-glyph { width:18px; height:18px; font-size:10px }
/* 武器图标比贴在圣遗物部位名称旁的图标略大。 */
.inv[data-tab=weapons] { --mg-type-glyph-size:20px }
.chip-count { font-variant-numeric:tabular-nums; opacity:.78 }
.inv-segment { display:inline-flex; border:1px solid var(--mg-line); background:var(--mg-soft); border-radius:9px; padding:2px }
.inv-segment button { width:31px; height:27px; border:0; border-radius:6px; background:transparent; color:var(--mg-muted) }
.inv-segment button[aria-pressed=true] { background:var(--mg-panel); color:var(--mg-text); box-shadow:0 1px 3px #15204018 }
.inv-grid { grid-template-columns:repeat(auto-fill,minmax(min(100%,var(--card-min)),1fr)); gap:12px }
.inv[data-tab=characters] { --card-min:250px }
.inv[data-tab=weapons] { --card-min:240px }
.inv[data-tab=artifacts] { --card-min:270px }
.inv[data-tab=materials] { --card-min:200px }
.inv[data-tab=materials] .inv-grid { gap:10px }
.inv-section { display:grid; gap:10px }
.inv-type { gap:8px; align-items:baseline }
.inv-type h2 { font-size:15px }
.inv-table-name { flex-wrap:nowrap; color:inherit; border:0; background:transparent; text-align:left; padding:0 }
.inv-table-name .mg-item-icon { width:31px; height:31px; border-radius:7px }
.inv-table-name b,.inv-table-name small { display:block }
.inv-more { justify-self:center }
.inv-overflow-btn { min-height:30px; padding:4px 10px; font-size:13px }
.inv-overflow-dialog { position:fixed; inset:0; width:min(42rem,calc(100% - 2rem)); max-height:80vh; margin:auto; padding:0; overflow:auto; border:1px solid var(--mg-line); border-radius:14px; background:var(--mg-bg); color:var(--mg-text); box-shadow:var(--mg-shadow) }
.inv-overflow-dialog::backdrop { background:rgb(10 18 33 / .48) }
.inv-overflow-content { display:grid; gap:12px; padding:18px 20px }
.inv-overflow-header { display:flex; align-items:flex-start; justify-content:space-between; gap:12px }
.inv-overflow-header h2 { margin:0; font-size:17px }
.inv-overflow-header small { color:var(--mg-muted); font-size:12px }
.inv-overflow-header button { display:grid; place-items:center; width:28px; height:28px; padding:0; border:0; border-radius:6px; background:var(--mg-soft); color:var(--mg-text); cursor:pointer }
.inv-overflow-table .num { text-align:right; font-variant-numeric:tabular-nums; white-space:nowrap }
@media (max-width:550px) {
 .inv-tools { gap:8px }
 .inv[data-tab=materials] .inv-grid { grid-template-columns:repeat(2,minmax(0,1fr)) }
}
</style>
