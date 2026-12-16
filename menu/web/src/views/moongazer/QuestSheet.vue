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
            <select v-if="key === 'city'" v-model="filters.city" :aria-label="label">
              <option value="all">{{ t.all }}</option>
              <option v-for="city in CITIES" :key="city.id" :value="String(city.id)">{{ city.name }}</option>
              <option value="other">{{ t.other }}</option>
            </select>
            <select v-if="key === 'status'" v-model="filters.status" :aria-label="label">
              <option value="all">{{ t.all }}</option>
              <option v-for="status in statuses" :key="status" :value="status">{{ statusText(status) }}</option>
            </select>
          </th>
        </tr></thead>
        <tbody>
          <!-- 系列可折叠，互斥分支始终展开并标明未选择的任务。 -->
          <tr v-for="line in lines" :key="line.key" :class="{ nested: line.nested, passed: line.passed, series: line.series }"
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
                  <template v-if="line.desc">
                    <small v-if="line.known || peeked.has(line.key)" :title="line.desc">{{ line.desc }}</small>
                    <PeekButton v-if="!line.known" :shown="peeked.has(line.key)" :name="line.title" @toggle="togglePeek(line.key)" />
                  </template>
                </div>
                <span v-if="!line.nested && filters.kind === 'all'" class="mg-tag">{{ t.kinds[line.kind] }}</span>
              </div>
            </td>
            <td>{{ cityNames.get(line.city) ?? '—' }}</td>
            <td>{{ line.total ? `${line.done} / ${line.total}` : line.kind === 'hangout' ? '—' : '' }}</td>
            <td :class="line.passed ? 'passed' : line.status">{{ line.passed ? t.notChosen : statusText(line.status) }}</td>
          </tr>
          <tr v-if="!lines.length"><td colspan="4" class="empty">{{ t.noMatch }}</td></tr>
        </tbody>
      </table>
    </div>
  </template>
</template>

<script setup>
import { computed, reactive, watch } from 'vue'
import { ChevronRight, Split } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import PeekButton from './PeekButton.vue'
import { CITIES } from './upstream/domain/overviewData.js'
import { QUEST_KINDS, questItems, summaryKnown } from './upstream/domain/quests.js'
import { text } from './upstream/i18n'

// 全部类型只合计有数据的分类，缺少邀约记录时仍提供筛选入口。
const props = defineProps({ view: Object, path: String })
const t = text.questPage
const cityNames = new Map(CITIES.map(city => [city.id, city.name]))
const statuses = ['todo', 'progress', 'done', 'missed', 'unread']
// 新状态文案在公共翻译合入前安全回退；切换快照后重新隐藏主动展开的简介。
const statusText = status => t.status[status] ?? (status === 'missed' ? '已错过' : t.statusNotRead)
const peeked = reactive(new Set())
function togglePeek(key) {
  if (peeked.has(key)) peeked.delete(key)
  else peeked.add(key)
}
watch(() => props.view, () => peeked.clear())
const counts = computed(() => {
  const all = { done: 0, total: 0 }
  for (const count of Object.values(props.view.kinds)) {
    all.done += count.done
    all.total += count.total
  }
  return { ...props.view.kinds, all }
})

// 搜索自动展开匹配系列，退出搜索后恢复先前的展开状态。
const defaults = { kind: 'all', city: 'all', status: 'all', query: '' }
const filters = reactive({ ...defaults })
const filtered = computed(() => Object.keys(defaults).some(key => filters[key] !== defaults[key]))
const expanded = reactive(new Set())
const collapsedHits = reactive(new Set())
watch(() => filters.query, () => collapsedHits.clear())
function toggle(key) {
  const keys = filters.query.trim() ? collapsedHits : expanded
  if (keys.has(key)) keys.delete(key)
  else keys.add(key)
}
function reset() {
  Object.assign(filters, defaults)
}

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
  const groups = questItems(props.view, filters)
  const value = values[sort.key]
  return groups.sort((a, b) => {
    // 任意排序方向都将错过组放在末尾。
    const missed = Number(a.status === 'missed') - Number(b.status === 'missed')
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
    for (const { info, status, chosen, done, total } of item.rows) {
      result.push({
        ...info, key: `${info.kind}-${info.hangout ?? info.quests[0]}`, nested, status, done,
        choice: false, series: undefined, passed: chosen === 'done' && status !== 'done', known: summaryKnown({ status }),
        total: info.kind === 'hangout' || total > 1 ? total : 0,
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
.quest-table select { padding:3px; margin-left:5px; font-size:12px; max-width:86px }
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
</style>
