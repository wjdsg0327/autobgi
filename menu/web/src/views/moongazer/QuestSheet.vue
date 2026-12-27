<template>
  <p v-if="!view" class="mg-notice">{{ t.notRead }}</p>
  <template v-else>
    <!-- 类型计数沿用卡片口径，显示条数包含折叠的子任务。 -->
    <div class="quest-tools">
      <div class="mg-chips" role="group" :aria-label="t.kindLabel">
        <button v-for="kind in ['all', ...QUEST_KINDS]" :key="kind" type="button" class="mg-chip"
          :aria-pressed="filters.kind === kind" @click="filters.kind = kind">
          {{ kind === 'all' ? t.all : t.kinds[kind] }}
          <small v-if="counts[kind]">{{ t.progress(counts[kind].done, counts[kind].total) }}</small>
        </button>
      </div>
      <div class="mg-toolbar">
        <input v-model="filters.query" type="search" :placeholder="t.search" :aria-label="t.search">
        <label class="mg-chip"><input v-model="filters.onlyChosen" type="checkbox"> 仅显示互斥任务已选</label>
        <label class="mg-chip"><input v-model="filters.onlyOwnedNeeds" type="checkbox"> 仅显示已拥有所需角色</label>
        <button type="button" class="mg-btn" @click="expandAll">一键展开全部概要</button>
        <small aria-live="polite">{{ t.shown(shown, view.rows.length) }}</small>
        <button v-if="filtered" type="button" class="mg-btn" @click="reset">{{ t.clear }}</button>
      </div>
    </div>
    <!-- 列头的筛选和排序各自独立，保留图鉴的默认顺序。 -->
    <div class="mg-table-wrap">
      <table class="mg-table quest-table" :aria-label="t.title">
        <thead><tr>
          <th v-for="(label, key) in t.columns" :key="key" scope="col"
            :aria-sort="sort.key === key ? (sort.desc ? 'descending' : 'ascending') : undefined">
            <button class="sort" type="button" @click="sortBy(key)">{{ label }}
              <span aria-hidden="true">{{ sort.key === key ? (sort.desc ? '↓' : '↑') : '↕' }}</span>
            </button>
            <ColumnFilter v-if="key === 'city'" :label="label" :options="cityOptions" :picks="filters.city" @update:picks="filters.city=$event" />
            <ColumnFilter v-if="key === 'status'" :label="label" :options="statusOptions" :picks="filters.status" @update:picks="filters.status=$event" />
          </th>
        </tr></thead>
        <tbody>
          <!-- 系列可折叠，互斥分支始终展开并标明未选择的任务。 -->
          <template v-for="line in lines" :key="line.key"><tr :class="{ nested: line.nested, passed: line.passed, series: line.series }"
            @click="line.series && toggle(line.key)">
            <td>
              <div class="quest-name">
                <Split v-if="line.choice" :size="15" aria-hidden="true" />
                <button v-else-if="line.series" type="button" class="fold" :aria-expanded="line.open" @click.stop="toggle(line.key)">
                  <ChevronRight :size="15" aria-hidden="true" />
                  <MoongazerIcon :name="line.icon" :path="path" :alt="line.series" glyph />{{ line.series }}
                </button>
                <MoongazerIcon v-else :name="line.icon" :path="path" :alt="line.title" glyph />
                 <div class="quest-copy" v-if="!line.series">
                   <span v-if="line.act" class="act">{{ line.act }}</span>{{ line.title }}
                   <a v-if="line.status !== 'done'" class="video-search" :href="videoUrl(line.title)" target="_blank" rel="noopener noreferrer" :aria-label="t.searchVideo?.(line.title) ?? `在 B 站搜索原神 ${line.title}`">视频</a>
                    <template v-if="line.desc">
                     <small v-if="line.known || peeked.has(line.key)" :title="line.desc">{{ line.desc }}</small>
                    <PeekButton v-if="!line.known" :shown="peeked.has(line.key)" :name="line.title" @toggle="togglePeek(line.key)" />
                  </template>
                    <small v-if="line.needsLevel">所需好感等级：{{ line.needsLevel }}</small>
                 </div>
                <span v-if="!line.nested && filters.kind === 'all'" class="mg-tag">{{ t.kinds[line.kind] }}</span>
              </div>
            </td>
            <td>{{ cityNames.get(line.city) ?? '—' }}</td>
            <td>{{ line.total ? `${line.done} / ${line.total}` : line.kind === 'hangout' ? '—' : '' }}</td>
             <td :class="line.passed ? 'passed' : line.status"><span>{{ line.passed ? t.notChosen : statusText(line.status) }}</span><button v-if="line.achievements?.length" type="button" class="achievement-link" :title="line.achievements.map(item => item.info.title).join('\n')" @click.stop="$emit('achievement-search', line.achievements[0].info.title)">{{ t.achievements(line.achievements.filter(item => item.done).length, line.achievements.length) }}</button></td>
          </tr><tr v-if="line.info?.parts?.length"><td colspan="4"><button type="button" class="parts-toggle" @click="toggleParts(line.key)">{{ partsOpen.has(line.key) ? '收起子任务' : `子任务 ${line.done} / ${line.total}` }}</button><div v-if="partsOpen.has(line.key)" class="parts-list"><div v-for="part in line.parts" :key="part.id"><span>{{ part.name }}</span><small>{{ statusText(part.status) }}</small><a v-if="part.status !== 'done'" :href="videoUrl(part.name)" target="_blank" rel="noopener noreferrer">视频</a></div></div></td></tr></template>
          <tr v-if="!lines.length"><td colspan="4" class="empty">{{ t.noMatch }}</td></tr>
        </tbody>
      </table>
    </div>
  </template>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ChevronRight, Split } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import PeekButton from './PeekButton.vue'
import ColumnFilter from './components/ColumnFilter.vue'
import { CITIES } from './upstream/domain/overviewData.js'
import { QUEST_KINDS, questItems, summaryKnown } from './upstream/domain/quests.js'
import { text } from './upstream/i18n'

// 全部类型只合计有数据的分类，缺少邀约记录时仍提供筛选入口。
const props = defineProps({ view: Object, path: String })
const emit = defineEmits(['achievement-search'])
const t = text.questPage
const cityNames = new Map(CITIES.map(city => [city.id, city.name]))
const statuses = ['todo', 'progress', 'done', 'missed', 'unread']
// 新状态文案在公共翻译合入前安全回退；切换快照后重新隐藏主动展开的简介。
const statusText = status => t.status[status] ?? (status === 'missed' ? '已错过' : t.statusNotRead)
const peeked = reactive(new Set())
const partsOpen = reactive(new Set())
// 构造 B 站搜索地址，主任务及未完成子任务复用同一规则。
const videoUrl = keyword => `https://search.bilibili.com/all?keyword=${encodeURIComponent(`原神 ${keyword}`)}`
// 搜索或快照变化后同步折叠展开状态。
function toggleParts(key) { partsOpen.has(key) ? partsOpen.delete(key) : partsOpen.add(key) }
function togglePeek(key) {
  if (peeked.has(key)) peeked.delete(key)
  else peeked.add(key)
}
watch(() => props.view, () => { peeked.clear(); partsOpen.clear() })
const counts = computed(() => {
  const all = { done: 0, total: 0 }
  for (const count of Object.values(props.view.kinds)) {
    all.done += count.done
    all.total += count.total
  }
  return { ...props.view.kinds, all }
})

// 搜索自动展开匹配系列，退出搜索后恢复先前的展开状态。
const defaults = { kind: 'all', city: [], status: [], query: '' }
const cityOptions = [...CITIES.map(city => ({ value: String(city.id), label: city.name })), { value: 'other', label: t.other }]
const statusOptions = statuses.filter(status => status !== 'unread').map(value => ({ value, label: statusText(value) }))
const filters = reactive({ ...defaults, onlyChosen: false, onlyOwnedNeeds: false })
const filtered = computed(() => filters.kind !== 'all' || filters.city.length > 0 || filters.status.length > 0 || filters.query !== '' || filters.onlyChosen || filters.onlyOwnedNeeds)
const expanded = reactive(new Set())
const collapsedHits = reactive(new Set())
watch(() => filters.query, () => { collapsedHits.clear(); const match = props.view?.rows.filter(row => row.info.parts?.some(name => name.toLowerCase().includes(filters.query.trim().toLowerCase()))); if (filters.query.trim()) for (const row of match ?? []) partsOpen.add(`${row.info.kind}-${row.info.hangout ?? row.info.quests[0]}`) })
function toggle(key) {
  const keys = filters.query.trim() ? collapsedHits : expanded
  if (keys.has(key)) keys.delete(key)
  else keys.add(key)
}
function reset() {
  Object.assign(filters, defaults)
  filters.onlyChosen = false; filters.onlyOwnedNeeds = false
}
function expandAll() { for (const item of items.value) expanded.add(item.key); for (const line of props.view?.rows ?? []) if (line.info.parts?.length) partsOpen.add(`${line.info.kind}-${line.info.hangout ?? line.info.quests[0]}`) }

// 按组排序，进度首次降序，第三次点击恢复图鉴顺序。缺失值始终置后。
const sort = reactive({ key: '', desc: false })
const values = {
  name: item => item.series ?? item.rows[0].info.title,
  city: item => item.city,
  progress: item => item.total > 0 ? item.done / item.total : undefined,
  status: item => item.status && statuses.indexOf(item.status),
}
function sortBy(key) {
  const firstDesc = key === 'progress'
  if (sort.key !== key) Object.assign(sort, { key, desc: firstDesc })
  else if (sort.desc === firstDesc) sort.desc = !sort.desc
  else sort.key = ''
}
const items = computed(() => {
  const groups = questItems(props.view, filters).map(item => ({ ...item, rows: item.rows.filter(row => (!filters.onlyChosen || !row.info.choice || row.status === row.chosen) && (!filters.onlyOwnedNeeds || row.needsMet !== false)) })).filter(item => item.rows.length)
  const value = values[sort.key]
  return groups.sort((a, b) => {
    // 任意排序方向都将错过组放在末尾。
      const missed = Number(a.status === 'missed' || !a.status) - Number(b.status === 'missed' || !b.status)
    if (missed || !value) return missed
    const x = value(a), y = value(b)
    if (x == null || y == null) return Number(x == null) - Number(y == null)
    const order = typeof x === 'string' ? x.localeCompare(y, 'zh-CN') : x - y
    return sort.desc ? -order : order
  })
})
const shown = computed(() => items.value.reduce((sum, item) => sum + item.rows.length, 0))

// 组标题和子任务共用地区、进度及状态列，单步任务按上游省略进度。
const lines = computed(() => {
  const result = []
  for (const item of items.value) {
    const nested = Boolean(item.series || item.choice)
    if (nested) {
      const open = filters.query.trim() ? !collapsedHits.has(item.key) : expanded.has(item.key)
      result.push({ ...item, open, icon: item.rows[0].info.icon, title: t.choice })
      if (item.series && !open) continue
    }
    for (const { info, status, chosen, done, total, parts, achievements, needsMet } of item.rows) {
      result.push({
        ...info, key: `${info.kind}-${info.hangout ?? info.quests[0]}`, nested, status, done,
        parts, achievements, needsMet, choice: false, series: undefined, passed: chosen === 'done' && status !== 'done', known: summaryKnown({ status }),
        total: info.kind === 'hangout' || total > 1 ? total : 0,
        needsLevel: info.needs?.level,
      })
    }
  }
  return result
})
</script>

<style scoped>
/* 沿用收集页的工具栏、主题色和窄屏横向滚动表格。 */
.quest-tools,.quest-name,.fold { display:flex; align-items:center; gap:9px }
.quest-tools { justify-content:space-between; flex-wrap:wrap }
.mg-chip small { color:inherit; font-variant-numeric:tabular-nums }
.mg .quest-table { table-layout:fixed; min-width:730px; font-size:13px }
.quest-table :is(th,td):nth-child(2) { width:155px }
.quest-table :is(th,td):nth-child(3) { width:85px; text-align:right; font-variant-numeric:tabular-nums }
.quest-table :is(th,td):nth-child(4) { width:165px; text-align:right }
.sort,.fold { border:0; background:transparent; padding:0; color:inherit; font:inherit }
.sort:hover,.quest-table [aria-sort] .sort { color:var(--mg-accent) }
.series { cursor:pointer }
.series:hover { background:var(--mg-soft) }
.fold[aria-expanded=true] svg { transform:rotate(90deg) }
/* 保持章节和标签可见，长描述悬停查看全文。 */
.quest-name { white-space:normal; overflow-wrap:anywhere }
.quest-name .mg-item-icon { width:24px; height:24px; opacity:.8 }
.quest-name :is(svg,.mg-item-icon,.mg-tag) { flex:none }
.quest-copy { min-width:0 }
.quest-copy small { display:block; overflow:hidden; text-overflow:ellipsis; white-space:nowrap }
.nested .quest-name { padding-left:36px }
.act { margin-right:8px }
.act,.passed,.quest-table td:last-child { color:var(--mg-muted) }
.passed .quest-copy { text-decoration:line-through }
.quest-table td.done { color:var(--mg-positive) }
.quest-table td.progress { color:var(--mg-gold) }
/* 错过项弱化显示，但保留可读文字和独立筛选状态。 */
.quest-table td.missed { color:var(--mg-muted); font-style:italic }
.quest-table td.empty { text-align:center; padding:24px }
.video-search,.achievement-link { margin-left:8px; border:1px solid var(--mg-line); border-radius:10px; padding:1px 6px; color:var(--mg-accent); font-size:11px }
.parts-toggle { border:1px solid var(--mg-line); border-radius:999px; background:var(--mg-soft); color:var(--mg-accent); padding:4px 9px; font-size:12px }
.parts-list { display:grid; gap:4px; padding:5px 0 5px 20px }.parts-list > div { display:flex; align-items:center; gap:10px; font-size:12px }.parts-list small { color:var(--mg-muted) }
</style>
