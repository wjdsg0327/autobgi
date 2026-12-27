<template>
  <!-- 将紧凑进度放入收集页标题旁的专属挂载点。 -->
  <Teleport v-if="headTarget && view" :to="headTarget"><div class="fishing-head"><span><small>{{ t.done }}</small><b>{{ view.done }} / {{ view.rows.length }}</b></span><span><small>{{ t.ready }}</small><b>{{ view.ready }} {{ t.items }}</b></span></div></Teleport>
  <p v-if="!view" class="mg-notice">{{ t.notRead }}</p>
  <template v-else>
    <p v-if="view.notRead" class="mg-notice">{{ t.someNotRead(view.notRead) }}</p>
    <section v-if="view.fish.length" class="mg-panel fish-summary"><header><b>{{ t.fish }}</b><small>{{ t.fishNote }}</small></header><div class="fish-sum-grid"><span v-for="fish in view.fish" :key="fish.key"><MoongazerIcon :name="fish.icon" :alt="fish.name" :path="path"/><b>{{ fish.name }}</b><small>{{ fish.have }} / {{ fish.need }}</small></span></div></section>
    <div class="fish-tools"><div class="mg-chips"><button v-for="region in regions" :key="region.id" class="mg-chip" :aria-pressed="area === region.id" @click="area = region.id">{{ region.name }} <small v-if="region.id !== null">{{ regionCount(region.id) }}</small></button></div><input v-model="query" type="search" :placeholder="t.search" :aria-label="t.search"></div>
    <div class="mg-table-wrap"><table class="mg-table fish-table"><thead><tr><th>{{ t.columns.item }}</th><th>{{ t.columns.type }}</th><th>{{ t.columns.region }}</th><th>{{ t.columns.cost }}</th><th><ColumnFilter :label="t.columns.status" :options="filterOptions" :picks="filters" @update:picks="filters = $event" /></th></tr></thead><tbody>
      <tr v-for="row in rows" :key="row.good.key"><td><span class="fish-name"><MoongazerIcon :name="row.icon" :alt="row.name" :rarity="row.rarity" :path="path"/>{{ row.name }}</span></td><td>{{ row.type || t.weapon }}</td><td>{{ regionName(row.good.city ?? 'any') }}</td><td><span class="fish-cost"><span v-for="fish in row.fish" :key="fish.key"><MoongazerIcon :name="fish.icon" :alt="fish.name" :path="path"/>{{ row.status === 'done' || fish.have === undefined ? `×${fish.need}` : `${fish.have} / ${fish.need}` }}</span></span></td><td class="fish-state"><span class="mg-tag">{{ t.status[row.status] }}</span><small v-if="row.good.limit > 1 && row.had !== undefined">{{ row.had }} / {{ row.good.limit }}</small></td></tr>
      <tr v-if="!rows.length"><td colspan="5" class="fish-empty">{{ t.noMatch }}</td></tr>
    </tbody></table></div>
  </template>
</template>
<script setup>
import { computed, ref } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import ColumnFilter from './components/ColumnFilter.vue'
import { FISHING_REGIONS, fishingView, listedFishing } from './upstream/domain/fishing.js'
import { text } from './upstream/i18n'

// 父级传入当前账号和标题挂载点，筛选状态仅属于当前页面实例。
const props = defineProps({ account: Object, path: String, headTarget: String })
const t = text.fishingPage
const view = computed(() => props.account && fishingView(props.account))
const area = ref(null)
const filters = ref([])
const query = ref('')
const filterOptions = ['todo', 'ready', 'done'].map(value => ({ value, label: t.filters[value] }))
const regions = computed(() => [{ id: null, name: t.allRegions }, ...FISHING_REGIONS.map(region => ({ id: region.id, name: region.name })), { id: 'any', name: t.anyRegion }])
const rows = computed(() => view.value ? listedFishing(view.value, area.value, filters.value, query.value) : [])
// 地区计数使用全部状态，保持 chips 的计数稳定。
function regionCount(id) { return view.value.rows.filter(row => (row.good.city ?? 'any') === id).length }
// 地区编号映射为游戏内城市名称。
function regionName(id) { return regions.value.find(region => region.id === id)?.name ?? '—' }
</script>
<style scoped>
/* 钓鱼兑换页沿用收集页面板、表格和响应式变量。 */
.fishing-head,.fish-tools,.fish-name,.fish-cost,.fish-cost > span,.fish-summary header { display:flex; align-items:center; gap:9px }
.fishing-head { gap:16px }.fishing-head span { display:grid; gap:2px; padding-left:12px; border-left:1px solid var(--mg-line) }.fishing-head small,.fish-summary small,.fish-state small { color:var(--mg-muted); font-size:11px }.fishing-head b { font-size:15px }
.fish-summary { display:grid; gap:10px; border:1px solid var(--mg-inset-line); background:var(--mg-inset-bg); box-shadow:var(--mg-inset-shadow); backdrop-filter:none; -webkit-backdrop-filter:none }.fish-summary header { justify-content:space-between; flex-wrap:wrap }.fish-sum-grid { display:flex; flex-wrap:wrap; gap:8px }.fish-sum-grid > span { display:flex; align-items:center; gap:6px; border:1px solid var(--mg-inset-line); border-radius:9px; background:var(--mg-inset-bg); box-shadow:var(--mg-inset-shadow); padding:5px 8px }.fish-sum-grid .mg-item-icon { width:25px; height:25px }
.fish-tools { justify-content:space-between; flex-wrap:wrap }.fish-tools .mg-chips { display:flex; flex-wrap:wrap; gap:5px }.fish-table { min-width:760px }.fish-name .mg-item-icon { width:32px; height:32px; flex:none }.fish-cost { flex-wrap:wrap }.fish-cost > span { white-space:nowrap }.fish-cost .mg-item-icon { width:25px; height:25px }.fish-state { text-align:right; white-space:nowrap }.fish-state small { display:block }.fish-empty { text-align:center; padding:22px }
</style>
