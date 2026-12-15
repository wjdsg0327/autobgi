<template>
  <main class="life-report-page">
    <section class="report-card">
      <div class="report-watermark" aria-hidden="true">HP</div>

      <header class="report-header">
        <button class="report-button report-back" type="button" @click="goBack">
          <ArrowLeftOutlined />
          <span>返回</span>
        </button>
        <div class="report-title">
          <span>原神 · 运行生命状态记录</span>
          <h1>回血复活统计</h1>
          <p>最近 7 个自然日 · 自动回血与死亡复活触发记录</p>
        </div>
        <div class="report-stamp">
          <strong>{{ formatNumber(totalTriggers) }}</strong>
          <span>7 日总触发</span>
        </div>
      </header>

      <section class="report-toolbar">
        <div class="scope-field">
          <span>统计口径</span>
          <div class="scope-segment" role="tablist" aria-label="统计口径">
            <button
              v-for="option in scopeOptions"
              :key="option.value"
              type="button"
              role="tab"
              :aria-selected="statsMode === option.value"
              :class="{ active: statsMode === option.value }"
              @click="setStatsMode(option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </div>
        <div class="scope-field">
          <span>操作来源</span>
          <div class="scope-segment source-segment" role="tablist" aria-label="操作来源">
            <button
              v-for="option in sourceOptions"
              :key="option.value"
              type="button"
              role="tab"
              :aria-selected="sourceFilter === option.value"
              :class="{ active: sourceFilter === option.value }"
              @click="setSourceFilter(option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </div>
        <div class="toolbar-note">
          <span>数据范围</span>
          <strong>今天及过去 6 天</strong>
          <small>{{ formatNumber(summary.record_count) }} 条事件记录</small>
        </div>
        <div class="toolbar-actions">
          <!-- 独立弹窗按脚本账号查看营养袋库存变化。 -->
          <button class="report-button eat-button" type="button" @click="eatModalOpen = true">
            <span aria-hidden="true">💊</span>
            <span>吃药统计</span>
          </button>
          <button class="report-button refresh-button" type="button" :disabled="loading" @click="loadStats">
            <ReloadOutlined :spin="loading" />
            <span>{{ loading ? '刷新中' : '刷新数据' }}</span>
          </button>
        </div>
      </section>

      <section class="overview-grid">
        <div class="overview-panel">
          <div class="main-trigger">
            <span>7 日总触发</span>
            <strong>{{ formatNumber(totalTriggers) }}</strong>
            <small>{{ activeGroupCount }} 个配置组 · {{ activeRouteCount }} 条路线</small>

            <div class="composition-list">
              <div class="composition-row heal">
                <div>
                  <span>回血</span>
                  <b>{{ formatNumber(summary.total_heal) }}</b>
                  <em>{{ formatPercent(healShare) }}</em>
                </div>
                <i><em :style="{ width: shareWidth(healShare) }"></em></i>
              </div>
              <div class="composition-row death">
                <div>
                  <span>死亡复活</span>
                  <b>{{ formatNumber(summary.total_death) }}</b>
                  <em>{{ formatPercent(deathShare) }}</em>
                </div>
                <i><em :style="{ width: shareWidth(deathShare) }"></em></i>
              </div>
            </div>
          </div>

          <div class="kpi-grid">
            <article v-for="card in kpiCards" :key="card.key" class="kpi-card" :class="card.tone">
              <span>{{ card.label }}</span>
              <strong>{{ card.value }}</strong>
              <small>{{ card.note }}</small>
            </article>
          </div>
        </div>

        <div class="trend-panel">
          <div class="section-heading">
            <div>
              <span>7 日走势</span>
              <strong>回血与死亡复活</strong>
            </div>
            <LineChartOutlined />
          </div>
          <div class="chart-wrap">
            <div ref="chartRef" class="trend-chart"></div>
            <div v-if="loading && !hasRecords" class="chart-state">正在读取统计数据...</div>
            <div v-else-if="!hasRecords" class="chart-state">
              <strong>暂无触发记录</strong>
              <span>产生回血或死亡复活事件后，这里会显示 7 日趋势</span>
            </div>
          </div>
        </div>
      </section>

      <section class="ranking-section">
        <div class="section-heading ranking-heading">
          <div>
            <span>{{ `${selectedRankDateLabel} · ${statsMode === 'group' ? '配置组日账' : '配置组 / 路线日账'}` }}</span>
            <strong>{{ statsMode === 'group' ? '配置组触发排行' : '路线触发排行' }}</strong>
          </div>
          <div class="section-summary">
            <b>{{ formatNumber(filteredRankRows.length) }}</b>
            <span>{{ statsMode === 'group' ? '个配置组' : '条路线' }}</span>
          </div>
        </div>

        <div class="ranking-toolbar" :class="{ 'route-ranking-toolbar': statsMode === 'route' }">
          <label class="ledger-field">
            <span>统计日期</span>
            <select v-model="rankDate" class="ledger-control">
              <option v-for="option in rankDateOptions" :key="option.value" :value="option.value">
                {{ option.label }}
              </option>
            </select>
          </label>
          <template v-if="statsMode === 'route'">
            <label class="ledger-field">
              <span>配置组</span>
              <select v-model="groupFilter" class="ledger-control">
                <option value="">全部配置组</option>
                <option v-for="group in groupOptions" :key="group" :value="group">{{ group }}</option>
              </select>
            </label>
            <label class="ledger-field route-search-field">
              <span>名称搜索</span>
              <div class="search-control">
                <SearchOutlined />
                <input v-model.trim="routeKeyword" type="search" placeholder="配置组或路线名称" />
              </div>
            </label>
          </template>
          <div v-else class="ranking-date-note">
            <strong>{{ selectedRankDate || '-' }}</strong>
            <span>仅统计该自然日内产生的配置组触发记录</span>
          </div>
        </div>

        <div v-if="loading && !hasRecords" class="panel-state">正在读取排行...</div>
        <div v-else-if="filteredRankRows.length === 0" class="panel-state">
          {{ rankEmptyText }}
        </div>

        <div v-else class="ranking-ledger" :class="`${statsMode}-mode`">
          <div class="ranking-header" aria-hidden="true">
            <span>排名</span>
            <span>{{ statsMode === 'group' ? '配置组' : '配置组 / 路线' }}</span>
            <div class="ranking-metric-head">
              <span v-if="statsMode === 'group'">路线数</span>
              <span>总触发</span>
              <span>回血</span>
              <span>死亡</span>
              <span>死亡占比</span>
            </div>
            <span>最后触发</span>
          </div>

          <article v-for="(row, index) in pagedRankRows" :key="rankRowKey(row)" class="ranking-row">
            <span class="rank-index" :class="rankTone(rankOffset + index)">{{ rankOffset + index + 1 }}</span>
            <div class="rank-identity">
              <template v-if="statsMode === 'group'">
                <strong :title="row.group_name">{{ row.group_name }}</strong>
                <small>{{ row.route_count }} 条有记录路线</small>
              </template>
              <template v-else>
                <small :title="row.group_name">{{ row.group_name }}</small>
                <strong :title="row.route_name">{{ row.route_name }}</strong>
              </template>
            </div>
            <div class="rank-metrics">
              <div v-if="statsMode === 'group'" class="rank-stat neutral">
                <span>路线数</span>
                <strong>{{ row.route_count }}</strong>
              </div>
              <div class="rank-stat total">
                <span>总触发</span>
                <strong>{{ formatNumber(row.total_trigger) }}</strong>
              </div>
              <div class="rank-stat heal">
                <span>回血</span>
                <strong>{{ formatNumber(row.heal_count) }}</strong>
              </div>
              <div class="rank-stat death">
                <span>死亡</span>
                <strong>{{ formatNumber(row.death_count) }}</strong>
              </div>
              <div class="rank-stat ratio">
                <span>死亡占比</span>
                <strong>{{ formatPercent(row.death_rate) }}</strong>
              </div>
            </div>
            <div class="last-trigger">
              <span>最后触发</span>
              <strong>{{ formatTime(row.last_time) }}</strong>
            </div>
          </article>
        </div>

        <div v-if="filteredRankRows.length > rankPageSize" class="ledger-pagination">
          <a-pagination
            v-model:current="rankPage"
            :total="filteredRankRows.length"
            :page-size="rankPageSize"
            :show-size-changer="false"
            size="small"
          />
        </div>
      </section>

      <footer class="report-footer">
        <div>
          <span>最近记录</span>
          <strong>{{ formatNumber(recordRows.length) }} 条</strong>
        </div>
        <button class="report-button" type="button" @click="detailExpanded = !detailExpanded">
          <UpOutlined v-if="detailExpanded" />
          <DownOutlined v-else />
          <span>{{ detailExpanded ? '收起明细' : '展开明细' }}</span>
        </button>
      </footer>

      <transition name="detail-collapse">
        <section v-if="detailExpanded" class="detail-section">
          <div class="detail-toolbar">
            <label class="ledger-field detail-search-field">
              <span>搜索记录</span>
              <div class="search-control">
                <SearchOutlined />
                <input v-model.trim="detailKeyword" type="search" placeholder="配置组或路线名称" />
              </div>
            </label>
            <label class="ledger-field">
              <span>事件类型</span>
              <select v-model="detailEventType" class="ledger-control">
                <option value="">全部事件</option>
                <option value="heal">红血回血</option>
                <option value="death">死亡复活</option>
              </select>
            </label>
          </div>

          <div class="detail-total-bar">
            <span>匹配记录</span>
            <strong>{{ formatNumber(filteredRecords.length) }}</strong>
            <small>最近 7 个自然日</small>
          </div>

          <div v-if="filteredRecords.length === 0" class="panel-state">暂无匹配记录</div>
          <div v-else class="detail-ledger">
            <div class="detail-header" aria-hidden="true">
              <span>时间</span>
              <span>类型</span>
              <span>来源</span>
              <span>配置组 / 路线</span>
              <span>次数</span>
            </div>
            <article v-for="record in pagedRecords" :key="recordRowKey(record)" class="detail-row">
              <time>{{ formatTime(record.event_time) }}</time>
              <div class="event-type" :class="record.event_type === 'death' ? 'death' : 'heal'">
                <span>{{ record.event_type === 'death' ? '死亡复活' : '红血回血' }}</span>
              </div>
              <div class="source-type" :class="sourceClass(record.source)">
                <span>{{ sourceLabel(record.source) }}</span>
              </div>
              <div class="detail-identity">
                <strong :title="record.group_name">{{ record.group_name }}</strong>
                <span :title="record.route_name">{{ record.route_name }}</span>
              </div>
              <div class="detail-counts">
                <span class="heal">回血 {{ formatNumber(record.heal_count) }}</span>
                <span class="death">死亡 {{ formatNumber(record.death_count) }}</span>
              </div>
            </article>
          </div>

          <div v-if="filteredRecords.length > detailPageSize" class="ledger-pagination">
            <a-pagination
              v-model:current="detailPage"
              :total="filteredRecords.length"
              :page-size="detailPageSize"
              :show-size-changer="false"
              size="small"
            />
          </div>
        </section>
      </transition>
    </section>

    <!-- 吃药统计独立维护账号筛选与图表生命周期。 -->
    <EatStatisticsModal v-model:open="eatModalOpen" />
  </main>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import * as echarts from 'echarts'
import {
  ArrowLeftOutlined,
  DownOutlined,
  LineChartOutlined,
  ReloadOutlined,
  SearchOutlined,
  UpOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import { useTheme } from '@/composables/useTheme'
// 独立吃药弹窗不影响外层统计筛选。
import EatStatisticsModal from '@/components/EatStatisticsModal.vue'

const router = useRouter()
// 复用全局主题状态，图表不重新请求统计数据即可切换配色。
const { isDark } = useTheme()
const loading = ref(false)
const statsMode = ref('group')
const sourceFilter = ref('')
const rankDate = ref('')
const groupFilter = ref('')
const routeKeyword = ref('')
const rankPage = ref(1)
const detailExpanded = ref(false)
const detailKeyword = ref('')
const detailEventType = ref('')
const detailPage = ref(1)
const chartRef = ref(null)
// 仅在父页面保留弹窗开关。
const eatModalOpen = ref(false)

const rankPageSize = 10
const detailPageSize = 12

const stats = ref({
  summary: {},
  daily: [],
  routes: [],
  records: []
})

let chartInstance = null
let chartResizeObserver = null

const scopeOptions = [
  { value: 'group', label: '按配置组' },
  { value: 'route', label: '配置组 + 路线' }
]

const sourceOptions = [
  { value: '', label: '全部' },
  { value: 'abgi', label: 'ABGI' },
  { value: 'bgi', label: 'BGI' }
]

const summary = computed(() => stats.value.summary || {})

const dailyRows = computed(() => Array.isArray(stats.value.daily) ? stats.value.daily : [])
const recordRows = computed(() => Array.isArray(stats.value.records) ? stats.value.records : [])
const rankDateOptions = computed(() => {
  const dates = dailyRows.value.map(row => String(row.date || '')).filter(Boolean)
  const latestDate = dates.at(-1) || ''
  const previousDate = dates.at(-2) || ''
  return [...dates].reverse().map(date => {
    const shortLabel = date === latestDate ? '今天' : date === previousDate ? '昨天' : date.slice(5)
    return {
      value: date,
      shortLabel,
      label: `${shortLabel} · ${date}`
    }
  })
})
const selectedRankDate = computed(() => rankDate.value || dailyRows.value.at(-1)?.date || '')
const selectedRankDateLabel = computed(() => {
  const option = rankDateOptions.value.find(item => item.value === selectedRankDate.value)
  return option?.shortLabel || selectedRankDate.value || '当日'
})
const sevenDayRouteRows = computed(() => {
  const rows = Array.isArray(stats.value.routes) ? stats.value.routes : []
  return rows.map(normalizeRankRow)
})

const selectedDayRecords = computed(() => recordRows.value.filter(
  record => eventDateKey(record.event_time) === selectedRankDate.value
))

const dailyRouteRows = computed(() => {
  const grouped = new Map()
  selectedDayRecords.value.forEach(record => {
    const groupName = record.group_name || '未知配置组'
    const routeName = record.route_name || '未知路线'
    const key = `${groupName}\u0000${routeName}`
    const current = grouped.get(key) || {
      group_name: groupName,
      route_name: routeName,
      heal_count: 0,
      death_count: 0,
      last_time: null
    }
    current.heal_count += Number(record.heal_count || 0)
    current.death_count += Number(record.death_count || 0)
    if (timestampOf(record.event_time) > timestampOf(current.last_time)) {
      current.last_time = record.event_time
    }
    grouped.set(key, current)
  })
  return Array.from(grouped.values()).map(normalizeRankRow)
})

const totalTriggers = computed(() => Number(summary.value.total_heal || 0) + Number(summary.value.total_death || 0))
const hasRecords = computed(() => Number(summary.value.record_count || 0) > 0)
const activeGroupCount = computed(() => new Set(sevenDayRouteRows.value.map(row => row.group_name)).size)
const activeRouteCount = computed(() => sevenDayRouteRows.value.length)
const healShare = computed(() => totalTriggers.value > 0 ? Number(summary.value.total_heal || 0) / totalTriggers.value : 0)
const deathShare = computed(() => totalTriggers.value > 0 ? Number(summary.value.total_death || 0) / totalTriggers.value : 0)

const kpiCards = computed(() => [
  {
    key: 'today-heal',
    label: '今日回血',
    value: formatNumber(summary.value.today_heal),
    note: `今日触发 ${formatNumber(Number(summary.value.today_heal || 0) + Number(summary.value.today_death || 0))} 次`,
    tone: 'tone-heal'
  },
  {
    key: 'today-death',
    label: '今日死亡',
    value: formatNumber(summary.value.today_death),
    note: '死亡复活触发',
    tone: 'tone-death'
  },
  {
    key: 'total-heal',
    label: '7 日回血',
    value: formatNumber(summary.value.total_heal),
    note: formatPercent(healShare.value),
    tone: 'tone-heal-soft'
  },
  {
    key: 'total-death',
    label: '7 日死亡',
    value: formatNumber(summary.value.total_death),
    note: formatPercent(deathShare.value),
    tone: 'tone-death-soft'
  }
])

const groupRows = computed(() => {
  const grouped = new Map()
  selectedDayRecords.value.forEach(record => {
    const groupName = record.group_name || '未知配置组'
    const routeName = record.route_name || '未知路线'
    const current = grouped.get(groupName) || {
      group_name: groupName,
      route_names: new Set(),
      heal_count: 0,
      death_count: 0,
      total_trigger: 0,
      last_time: null
    }
    const healCount = Number(record.heal_count || 0)
    const deathCount = Number(record.death_count || 0)
    current.route_names.add(routeName)
    current.heal_count += healCount
    current.death_count += deathCount
    current.total_trigger += healCount + deathCount
    if (timestampOf(record.event_time) > timestampOf(current.last_time)) {
      current.last_time = record.event_time
    }
    grouped.set(groupName, current)
  })

  return Array.from(grouped.values()).map(({ route_names: routeNames, ...row }) => ({
    ...row,
    route_count: routeNames.size,
    death_rate: row.total_trigger > 0 ? row.death_count / row.total_trigger : 0
  }))
})

const groupOptions = computed(() => Array.from(new Set(dailyRouteRows.value.map(row => row.group_name))).sort(localeCompare))

const filteredRankRows = computed(() => {
  let rows
  if (statsMode.value === 'group') {
    rows = groupRows.value
  } else {
    const keyword = routeKeyword.value.toLocaleLowerCase('zh-CN')
    rows = dailyRouteRows.value.filter(row => {
      if (groupFilter.value && row.group_name !== groupFilter.value) return false
      if (!keyword) return true
      return `${row.group_name} ${row.route_name}`.toLocaleLowerCase('zh-CN').includes(keyword)
    })
  }
  return [...rows].sort(compareRankRows)
})

const rankEmptyText = computed(() => {
  if (statsMode.value === 'group') return '该日暂无配置组触发记录'
  if (dailyRouteRows.value.length === 0) return '该日暂无路线触发记录'
  return '没有符合当前条件的统计项'
})

const pagedRankRows = computed(() => {
  const start = (rankPage.value - 1) * rankPageSize
  return filteredRankRows.value.slice(start, start + rankPageSize)
})

const rankOffset = computed(() => (rankPage.value - 1) * rankPageSize)

const filteredRecords = computed(() => {
  const keyword = detailKeyword.value.toLocaleLowerCase('zh-CN')
  return recordRows.value.filter(record => {
    if (detailEventType.value && record.event_type !== detailEventType.value) return false
    if (!keyword) return true
    return `${record.group_name || ''} ${record.route_name || ''}`.toLocaleLowerCase('zh-CN').includes(keyword)
  })
})

const pagedRecords = computed(() => {
  const start = (detailPage.value - 1) * detailPageSize
  return filteredRecords.value.slice(start, start + detailPageSize)
})

watch(rankDate, () => {
  rankPage.value = 1
  if (groupFilter.value && !groupOptions.value.includes(groupFilter.value)) {
    groupFilter.value = ''
  }
})

watch([groupFilter, routeKeyword], () => {
  rankPage.value = 1
})

watch([detailKeyword, detailEventType], () => {
  detailPage.value = 1
})

watch(filteredRankRows, rows => {
  const maxPage = Math.max(1, Math.ceil(rows.length / rankPageSize))
  if (rankPage.value > maxPage) rankPage.value = maxPage
})

watch(filteredRecords, rows => {
  const maxPage = Math.max(1, Math.ceil(rows.length / detailPageSize))
  if (detailPage.value > maxPage) detailPage.value = maxPage
})

const goBack = () => router.back()

const setStatsMode = mode => {
  statsMode.value = mode
  rankPage.value = 1
  if (mode === 'group') {
    groupFilter.value = ''
    routeKeyword.value = ''
  }
}

const setSourceFilter = source => {
  if (sourceFilter.value === source) return
  sourceFilter.value = source
  rankPage.value = 1
  detailPage.value = 1
  loadStats()
}

function formatNumber(value) {
  return Number(value || 0).toLocaleString('zh-CN')
}

function formatPercent(value) {
  const percent = Number(value || 0) * 100
  if (percent === 0) return '0%'
  if (percent >= 10 || Number.isInteger(percent)) return `${percent.toFixed(0)}%`
  return `${percent.toFixed(1)}%`
}

function shareWidth(value) {
  return `${Math.max(0, Math.min(100, Number(value || 0) * 100))}%`
}

function formatTime(value) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  const pad = number => String(number).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function normalizeRankRow(row) {
  const healCount = Number(row.heal_count || 0)
  const deathCount = Number(row.death_count || 0)
  const totalTrigger = healCount + deathCount
  return {
    ...row,
    group_name: row.group_name || '未知配置组',
    route_name: row.route_name || '未知路线',
    heal_count: healCount,
    death_count: deathCount,
    total_trigger: totalTrigger,
    death_rate: totalTrigger > 0 ? deathCount / totalTrigger : 0
  }
}

function eventDateKey(value) {
  const match = String(value || '').match(/^(\d{4}-\d{2}-\d{2})/)
  return match?.[1] || ''
}

function timestampOf(value) {
  if (!value) return 0
  const timestamp = new Date(value).getTime()
  return Number.isNaN(timestamp) ? 0 : timestamp
}

function localeCompare(left, right) {
  return String(left).localeCompare(String(right), 'zh-CN')
}

function compareRankRows(left, right) {
  if (right.total_trigger !== left.total_trigger) return right.total_trigger - left.total_trigger
  if (right.death_count !== left.death_count) return right.death_count - left.death_count
  if (right.heal_count !== left.heal_count) return right.heal_count - left.heal_count
  return timestampOf(right.last_time) - timestampOf(left.last_time)
}

function sourceLabel(source) {
  const normalized = String(source || '').toLocaleLowerCase('zh-CN')
  if (normalized === 'abgi') return 'ABGI 操作'
  if (normalized === 'bgi') return 'BGI 操作'
  return '未知来源'
}

function sourceClass(source) {
  const normalized = String(source || '').toLocaleLowerCase('zh-CN')
  if (normalized === 'abgi') return 'abgi'
  if (normalized === 'bgi') return 'bgi'
  return 'unknown'
}

const rankRowKey = row => statsMode.value === 'group'
  ? `group:${row.group_name}`
  : `route:${row.group_name}|${row.route_name}`

const recordRowKey = record => record.id

const rankTone = index => {
  if (index === 0) return 'rank-first'
  if (index === 1) return 'rank-second'
  if (index === 2) return 'rank-third'
  return ''
}

const normalizeStatsPayload = payload => {
  if (payload?.data?.summary) return payload.data
  if (payload?.summary) return payload
  return { summary: {}, daily: [], routes: [], records: [] }
}


const loadStats = async () => {
  loading.value = true
  try {
    const response = await apiMethods.getRedBloodStats(7, sourceFilter.value)
    const nextStats = normalizeStatsPayload(response)
    const availableDates = Array.isArray(nextStats.daily)
      ? nextStats.daily.map(row => String(row.date || '')).filter(Boolean)
      : []
    if (!availableDates.includes(rankDate.value)) {
      rankDate.value = availableDates.at(-1) || ''
    }
    stats.value = nextStats
    await nextTick()
    renderChart()
  } catch (error) {
    console.error(error)
    message.error('读取回血复活统计失败')
  } finally {
    loading.value = false
  }
}

const renderChart = () => {
  if (!chartRef.value) return
  if (!chartInstance) chartInstance = echarts.init(chartRef.value)

  const dates = dailyRows.value.map(row => row.date)
  const heals = dailyRows.value.map(row => Number(row.heal_count || 0))
  const deaths = dailyRows.value.map(row => Number(row.death_count || 0))

  chartInstance.setOption({
    animationDuration: 420,
    color: isDark.value ? ['#ff6482', '#ff9f0a'] : ['#bf4658', '#c99435'],
    tooltip: {
      trigger: 'axis',
      backgroundColor: isDark.value ? '#1c1c1e' : 'rgba(23, 40, 59, 0.94)',
      borderColor: isDark.value ? 'rgba(255, 255, 255, 0.14)' : undefined,
      borderWidth: isDark.value ? 1 : 0,
      padding: [9, 11],
      textStyle: { color: isDark.value ? '#f5f5f7' : '#f7fbfd', fontWeight: 700 },
      formatter(params) {
        const items = Array.isArray(params) ? params : []
        const heal = Number(items.find(item => item.seriesName === '回血次数')?.value || 0)
        const death = Number(items.find(item => item.seriesName === '死亡次数')?.value || 0)
        const date = items[0]?.axisValue || '-'
        return `${date}<br/>回血次数　${formatNumber(heal)}<br/>死亡次数　${formatNumber(death)}<br/>总触发　　${formatNumber(heal + death)}`
      }
    },
    legend: {
      top: 2,
      right: 2,
      itemWidth: 14,
      itemHeight: 8,
      data: ['回血次数', '死亡次数'],
      textStyle: { color: isDark.value ? '#f5f5f7' : '#40566c', fontWeight: 700 }
    },
    grid: { left: 44, right: 18, top: 46, bottom: 34 },
    xAxis: {
      type: 'category',
      data: dates,
      axisTick: { show: false },
      axisLine: { lineStyle: { color: isDark.value ? 'rgba(255, 255, 255, 0.14)' : 'rgba(53, 78, 103, 0.24)' } },
      axisLabel: {
        color: isDark.value ? '#a1a1a6' : '#5d6f82',
        formatter: value => String(value).slice(5)
      }
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: isDark.value ? 'rgba(255, 255, 255, 0.14)' : 'rgba(53, 78, 103, 0.12)' } },
      axisLabel: { color: isDark.value ? '#a1a1a6' : '#5d6f82' }
    },
    series: [
      {
        name: '回血次数',
        type: 'bar',
        barMaxWidth: 24,
        itemStyle: { borderRadius: [4, 4, 1, 1] },
        data: heals
      },
      {
        name: '死亡次数',
        type: 'line',
        smooth: 0.28,
        symbolSize: 7,
        lineStyle: { width: 3 },
        areaStyle: { color: isDark.value ? 'rgba(255, 159, 10, 0.16)' : 'rgba(201, 148, 53, 0.08)' },
        data: deaths
      }
    ]
  }, true)
}

const resizeChart = () => {
  if (chartInstance) chartInstance.resize()
}

// 主题切换只刷新已有图表，保留原有筛选、分页与加载流程。
watch(isDark, () => {
  if (chartInstance) renderChart()
})

onMounted(async () => {
  await loadStats()
  window.addEventListener('resize', resizeChart)
  if (typeof ResizeObserver !== 'undefined' && chartRef.value) {
    chartResizeObserver = new ResizeObserver(resizeChart)
    chartResizeObserver.observe(chartRef.value)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', resizeChart)
  if (chartResizeObserver) chartResizeObserver.disconnect()
  if (chartInstance) {
    chartInstance.dispose()
    chartInstance = null
  }
})
</script>

<style scoped>
.life-report-page {
  --report-ink: #17283b;
  --report-muted: #5d6f82;
  --report-line: rgba(53, 78, 103, 0.22);
  --report-paper: #e8f0f5;
  --report-paper-strong: #f7fbfd;
  --report-blue: #456f98;
  --report-heal: #bf4658;
  --report-death: #c99435;
  min-height: 100vh;
  padding: 18px;
  color: var(--report-ink);
  background:
    linear-gradient(135deg, rgba(69, 111, 152, 0.12), transparent 34%),
    linear-gradient(160deg, #d2e1eb 0%, #edf4f7 48%, #cad9e4 100%);
}

.report-card {
  position: relative;
  max-width: 1240px;
  margin: 0 auto;
  overflow: hidden;
  border: 1px solid rgba(53, 78, 103, 0.25);
  border-radius: 8px;
  padding: 22px;
  background:
    linear-gradient(rgba(255, 255, 255, 0.28), rgba(255, 255, 255, 0.06)),
    repeating-linear-gradient(0deg, transparent 0, transparent 31px, rgba(53, 78, 103, 0.025) 32px),
    var(--report-paper);
  box-shadow: 0 22px 52px rgba(36, 57, 76, 0.18);
}

.report-card::before {
  position: absolute;
  inset: 0 0 auto;
  height: 5px;
  content: '';
  background: linear-gradient(90deg, var(--report-heal) 0 48%, var(--report-death) 48% 62%, var(--report-blue) 62%);
}

.report-watermark {
  position: absolute;
  top: 32px;
  right: 30px;
  color: rgba(53, 78, 103, 0.045);
  font-size: 9rem;
  line-height: 0.8;
  font-weight: 900;
  pointer-events: none;
  user-select: none;
}

.report-header,
.report-toolbar,
.overview-grid,
.ranking-section,
.report-footer,
.detail-section {
  position: relative;
  z-index: 1;
}

.report-header {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) minmax(166px, auto);
  gap: 18px;
  align-items: center;
  padding-bottom: 15px;
  border-bottom: 2px solid var(--report-line);
}

.report-button {
  display: inline-flex;
  min-height: 38px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: 1px solid rgba(45, 70, 94, 0.22);
  border-radius: 8px;
  padding: 0 13px;
  color: var(--report-ink);
  background: rgba(249, 253, 255, 0.78);
  box-shadow: 0 1px 0 rgba(255, 255, 255, 0.85), inset 0 -1px 0 rgba(45, 70, 94, 0.05);
  font: inherit;
  font-size: 0.9rem;
  font-weight: 800;
  cursor: pointer;
}

.report-button:hover:not(:disabled) {
  border-color: rgba(45, 70, 94, 0.38);
  background: rgba(255, 255, 255, 0.94);
}

.report-button:disabled {
  cursor: not-allowed;
  opacity: 0.56;
}

.report-title {
  min-width: 0;
}

.report-title > span,
.report-title p,
.report-stamp span,
.scope-field > span,
.toolbar-note > span,
.toolbar-note small,
.section-heading > div > span,
.ledger-field > span,
.kpi-card span,
.kpi-card small {
  color: var(--report-muted);
  font-weight: 800;
}

.report-title > span {
  display: block;
  font-size: 0.92rem;
}

.report-title h1 {
  margin: 4px 0;
  color: var(--report-ink);
  font-size: 3rem;
  line-height: 0.96;
  font-weight: 900;
  letter-spacing: 0;
}

.report-title p {
  margin: 0;
  font-size: 0.9rem;
}

.report-stamp {
  justify-self: end;
  min-width: 166px;
  border: 2px solid rgba(191, 70, 88, 0.24);
  border-radius: 8px;
  padding: 12px 14px;
  background: linear-gradient(135deg, rgba(255, 247, 248, 0.92), rgba(238, 220, 223, 0.82));
  text-align: right;
}

.report-stamp strong {
  display: block;
  overflow: hidden;
  color: #9e3547;
  font-size: 2rem;
  line-height: 1;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.report-stamp span {
  display: block;
  margin-top: 5px;
}

.report-toolbar {
  display: grid;
  grid-template-columns: minmax(260px, 1fr) minmax(230px, auto) minmax(210px, auto) auto;
  gap: 14px;
  align-items: end;
  margin-top: 14px;
}

.scope-field,
.ledger-field {
  display: grid;
  gap: 5px;
}

.scope-segment {
  display: inline-grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  width: min(100%, 360px);
  border: 1px solid rgba(45, 70, 94, 0.2);
  border-radius: 8px;
  padding: 3px;
  background: rgba(245, 250, 253, 0.76);
}

.source-segment {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  width: min(100%, 270px);
}

.scope-segment button {
  min-height: 34px;
  border: 0;
  border-radius: 6px;
  padding: 0 14px;
  color: var(--report-muted);
  background: transparent;
  font: inherit;
  font-size: 0.88rem;
  font-weight: 900;
  cursor: pointer;
}

.scope-segment button.active {
  color: #ffffff;
  background: #456f98;
  box-shadow: 0 5px 12px rgba(49, 90, 130, 0.22);
}

.toolbar-note {
  display: grid;
  gap: 1px;
  padding-bottom: 2px;
  text-align: right;
}

.toolbar-note strong {
  color: var(--report-ink);
  font-size: 0.94rem;
}

.toolbar-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.eat-button {
  color: #315a82;
  border-color: rgba(49, 90, 130, 0.28);
  background: rgba(242, 248, 252, 0.92);
}

.eat-button:hover:not(:disabled) {
  color: #244b70;
  border-color: rgba(49, 90, 130, 0.42);
  background: #ffffff;
}

.refresh-button {
  color: #ffffff;
  border-color: rgba(45, 70, 94, 0.18);
  background: linear-gradient(135deg, #537da6, #315a82);
  box-shadow: 0 8px 18px rgba(49, 90, 130, 0.2);
}

.refresh-button:hover:not(:disabled) {
  color: #ffffff;
  background: linear-gradient(135deg, #5e88b0, #365f88);
}

.overview-grid {
  display: grid;
  grid-template-columns: minmax(0, 7fr) minmax(390px, 5fr);
  gap: 16px;
  margin-top: 16px;
}

.overview-panel,
.trend-panel,
.ranking-section {
  border: 1px solid var(--report-line);
  border-radius: 8px;
  background: rgba(249, 253, 255, 0.68);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.76);
}

.overview-panel {
  display: grid;
  grid-template-columns: minmax(220px, 0.9fr) minmax(300px, 1.1fr);
  gap: 12px;
  padding: 14px;
}

.main-trigger {
  min-width: 0;
  min-height: 230px;
  border-radius: 8px;
  padding: 18px;
  color: #ffffff;
  background:
    radial-gradient(circle at 88% 12%, rgba(255, 255, 255, 0.22), transparent 31%),
    linear-gradient(135deg, #244766, #527fa5);
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.1);
}

.main-trigger > span,
.main-trigger > small {
  display: block;
  color: rgba(255, 255, 255, 0.78);
  font-weight: 800;
}

.main-trigger > strong {
  display: block;
  margin: 14px 0 7px;
  overflow: hidden;
  font-size: 3.3rem;
  line-height: 0.92;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.composition-list {
  display: grid;
  gap: 11px;
  margin-top: 22px;
}

.composition-row > div {
  display: grid;
  grid-template-columns: 1fr auto auto;
  gap: 10px;
  align-items: baseline;
  margin-bottom: 5px;
  font-size: 0.82rem;
}

.composition-row b {
  font-size: 0.96rem;
}

.composition-row em {
  font-style: normal;
  font-weight: 800;
}

.composition-row > i {
  display: block;
  height: 7px;
  overflow: hidden;
  border-radius: 99px;
  background: rgba(255, 255, 255, 0.15);
}

.composition-row > i > em {
  display: block;
  height: 100%;
  border-radius: inherit;
}

.composition-row.heal > i > em {
  background: #f07b8b;
}

.composition-row.death > i > em {
  background: #edc469;
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.kpi-card {
  position: relative;
  min-width: 0;
  min-height: 108px;
  overflow: hidden;
  border: 1px solid rgba(45, 70, 94, 0.16);
  border-radius: 8px;
  padding: 12px;
  background: rgba(255, 255, 255, 0.62);
}

.kpi-card::before {
  position: absolute;
  inset: 0 auto 0 0;
  width: 4px;
  content: '';
  background: var(--report-blue);
}

.kpi-card.tone-heal::before,
.kpi-card.tone-heal-soft::before {
  background: var(--report-heal);
}

.kpi-card.tone-death::before,
.kpi-card.tone-death-soft::before {
  background: var(--report-death);
}

.kpi-card strong {
  display: block;
  margin-top: 7px;
  overflow: hidden;
  color: var(--report-ink);
  font-size: 1.85rem;
  line-height: 1;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kpi-card small {
  display: block;
  margin-top: 9px;
  font-size: 0.78rem;
}

.trend-panel {
  min-width: 0;
  padding: 14px;
}

.section-heading {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
}

.section-heading > div:first-child {
  min-width: 0;
}

.section-heading > div > span,
.section-heading > div > strong {
  display: block;
}

.section-heading > div > strong {
  margin-top: 2px;
  color: var(--report-ink);
  font-size: 1.12rem;
  font-weight: 900;
}

.section-heading > svg {
  color: var(--report-blue);
  font-size: 1.35rem;
}

.chart-wrap {
  position: relative;
  min-height: 238px;
  margin-top: 7px;
}

.trend-chart {
  width: 100%;
  height: 238px;
}

.chart-state {
  position: absolute;
  inset: 42px 0 22px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 5px;
  border-radius: 8px;
  color: var(--report-muted);
  background: rgba(244, 249, 252, 0.9);
  text-align: center;
  font-weight: 800;
}

.chart-state strong {
  color: var(--report-ink);
}

.ranking-section {
  margin-top: 16px;
  padding: 16px;
}

.ranking-heading {
  padding-bottom: 12px;
  border-bottom: 1px solid var(--report-line);
}

.section-summary {
  display: flex;
  align-items: baseline;
  gap: 5px;
  color: var(--report-muted);
  font-weight: 800;
}

.section-summary b {
  color: var(--report-ink);
  font-size: 1.25rem;
  font-weight: 900;
}

.ranking-toolbar,
.detail-toolbar {
  display: grid;
  gap: 10px;
  margin: 12px 0;
}

.ranking-toolbar {
  grid-template-columns: minmax(180px, 240px) minmax(260px, 1fr);
  align-items: end;
}

.route-ranking-toolbar {
  grid-template-columns: minmax(170px, 220px) minmax(170px, 220px) minmax(260px, 1fr);
}

.ranking-date-note {
  display: flex;
  min-height: 38px;
  align-items: baseline;
  gap: 8px;
  padding: 8px 11px;
  border: 1px solid rgba(45, 70, 94, 0.14);
  border-radius: 8px;
  color: var(--report-muted);
  background: rgba(244, 249, 252, 0.72);
  font-size: 0.78rem;
  font-weight: 800;
}

.ranking-date-note strong {
  flex: 0 0 auto;
  color: var(--report-ink);
  font-size: 0.88rem;
  font-weight: 900;
}

.detail-toolbar {
  grid-template-columns: minmax(260px, 1fr) minmax(180px, 240px);
}

.ledger-control,
.search-control {
  width: 100%;
  min-height: 38px;
  border: 1px solid rgba(45, 70, 94, 0.22);
  border-radius: 8px;
  color: var(--report-ink);
  background: rgba(249, 253, 255, 0.8);
  box-shadow: inset 0 1px 4px rgba(45, 70, 94, 0.06);
  font: inherit;
  font-size: 0.88rem;
  font-weight: 800;
  outline: none;
}

.ledger-control {
  padding: 0 11px;
}

.search-control {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 8px;
  padding: 0 11px;
}

.search-control svg {
  color: var(--report-muted);
}

.search-control input {
  min-width: 0;
  height: 34px;
  border: 0;
  color: var(--report-ink);
  background: transparent;
  font: inherit;
  font-weight: 800;
  outline: none;
}

.ledger-control:focus,
.search-control:focus-within {
  border-color: rgba(69, 111, 152, 0.68);
  box-shadow: 0 0 0 2px rgba(69, 111, 152, 0.1);
}

.panel-state {
  margin-top: 12px;
  border: 1px dashed rgba(45, 70, 94, 0.28);
  border-radius: 8px;
  padding: 24px;
  color: var(--report-muted);
  background: rgba(255, 255, 255, 0.52);
  text-align: center;
  font-weight: 800;
}

.ranking-ledger {
  margin-top: 12px;
  overflow: hidden;
  border: 1px solid rgba(45, 70, 94, 0.16);
  border-radius: 8px;
  background: rgba(249, 253, 255, 0.68);
}

.ranking-header,
.ranking-row {
  display: grid;
  grid-template-columns: 48px minmax(210px, 1fr) minmax(350px, auto) 142px;
  gap: 10px;
  align-items: center;
}

.ranking-header {
  min-height: 40px;
  padding: 0 12px;
  color: #31485f;
  background: rgba(214, 229, 238, 0.96);
  font-size: 0.8rem;
  font-weight: 900;
}

.ranking-metric-head,
.rank-metrics {
  display: grid;
  align-items: center;
  text-align: center;
}

.group-mode .ranking-metric-head,
.group-mode .rank-metrics {
  grid-template-columns: 64px repeat(4, minmax(64px, 1fr));
}

.route-mode .ranking-metric-head,
.route-mode .rank-metrics {
  grid-template-columns: repeat(4, minmax(68px, 1fr));
}

.ranking-row {
  min-height: 74px;
  padding: 9px 12px;
  border-top: 1px solid rgba(45, 70, 94, 0.13);
}

.ranking-row:first-of-type {
  border-top: 0;
}

.ranking-row:hover {
  background: rgba(235, 244, 249, 0.72);
}

.rank-index {
  display: inline-flex;
  width: 30px;
  height: 30px;
  align-items: center;
  justify-content: center;
  justify-self: center;
  border: 1px solid rgba(45, 70, 94, 0.18);
  border-radius: 6px;
  color: var(--report-muted);
  background: rgba(255, 255, 255, 0.72);
  font-size: 0.84rem;
  font-weight: 900;
}

.rank-index.rank-first {
  color: #72500f;
  border-color: rgba(201, 148, 53, 0.4);
  background: #f5df9f;
}

.rank-index.rank-second {
  color: #42586d;
  background: #dbe4eb;
}

.rank-index.rank-third {
  color: #775233;
  background: #ead1b9;
}

.rank-identity {
  min-width: 0;
}

.rank-identity strong,
.rank-identity small {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
}

.rank-identity strong {
  display: -webkit-box;
  color: var(--report-ink);
  font-size: 0.94rem;
  line-height: 1.3;
  font-weight: 900;
  overflow-wrap: anywhere;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.rank-identity small {
  margin-bottom: 3px;
  color: var(--report-muted);
  font-size: 0.76rem;
  line-height: 1.25;
  font-weight: 800;
  white-space: nowrap;
}

.group-mode .rank-identity small {
  margin-top: 5px;
  margin-bottom: 0;
}

.rank-stat {
  min-width: 0;
}

.rank-stat > span,
.last-trigger > span {
  display: none;
}

.rank-stat strong {
  display: block;
  overflow: hidden;
  color: var(--report-ink);
  font-size: 0.94rem;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rank-stat.heal strong {
  color: #a63b4d;
}

.rank-stat.death strong {
  color: #8c671d;
}

.rank-stat.ratio strong,
.rank-stat.neutral strong {
  color: #486177;
}

.last-trigger {
  min-width: 0;
  color: var(--report-muted);
  font-size: 0.78rem;
  font-weight: 800;
}

.last-trigger strong {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ledger-pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}

.life-report-page :deep(.ant-pagination) {
  color: var(--report-ink);
}

.life-report-page :deep(.ant-pagination-item),
.life-report-page :deep(.ant-pagination-prev .ant-pagination-item-link),
.life-report-page :deep(.ant-pagination-next .ant-pagination-item-link) {
  border-color: rgba(45, 70, 94, 0.18);
  background: rgba(249, 253, 255, 0.78);
}

.life-report-page :deep(.ant-pagination-item-active) {
  border-color: var(--report-blue);
}

.life-report-page :deep(.ant-pagination-item-active a) {
  color: var(--report-blue);
}

.report-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 2px solid var(--report-line);
}

.report-footer > div {
  display: flex;
  align-items: baseline;
  gap: 8px;
  color: var(--report-muted);
  font-weight: 800;
}

.report-footer strong {
  color: var(--report-ink);
}

.detail-section {
  margin-top: 14px;
  padding-top: 14px;
  border-top: 2px solid var(--report-line);
}

.detail-total-bar {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-bottom: 12px;
  border: 1px solid rgba(45, 70, 94, 0.16);
  border-radius: 8px;
  padding: 10px 12px;
  color: var(--report-muted);
  background: rgba(255, 255, 255, 0.58);
  font-weight: 800;
}

.detail-total-bar strong {
  color: var(--report-ink);
  font-size: 1.12rem;
  font-weight: 900;
}

.detail-total-bar small {
  margin-left: auto;
}

.detail-ledger {
  overflow: hidden;
  border: 1px solid rgba(45, 70, 94, 0.16);
  border-radius: 8px;
  background: rgba(249, 253, 255, 0.68);
}

.detail-header,
.detail-row {
  display: grid;
  grid-template-columns: 150px 100px 110px minmax(220px, 1fr) 150px;
  gap: 12px;
  align-items: center;
}

.detail-header {
  min-height: 40px;
  padding: 0 12px;
  color: #31485f;
  background: rgba(214, 229, 238, 0.96);
  font-size: 0.8rem;
  font-weight: 900;
}

.detail-row {
  min-height: 66px;
  padding: 8px 12px;
  border-top: 1px solid rgba(45, 70, 94, 0.13);
}

.detail-row time {
  color: var(--report-muted);
  font-size: 0.78rem;
  font-weight: 800;
}

.event-type span {
  display: inline-flex;
  min-height: 26px;
  align-items: center;
  border-radius: 6px;
  padding: 0 8px;
  font-size: 0.78rem;
  font-weight: 900;
}

.event-type.heal span {
  color: #983a4a;
  background: #f7dfe3;
}

.event-type.death span {
  color: #7b5b18;
  background: #f4e7bf;
}

.source-type span {
  display: inline-flex;
  min-height: 26px;
  align-items: center;
  border-radius: 6px;
  padding: 0 8px;
  font-size: 0.76rem;
  font-weight: 900;
  white-space: nowrap;
}

.source-type.abgi span {
  color: #315f8c;
  background: #dfeaf5;
}

.source-type.bgi span {
  color: #35705c;
  background: #e0f0e9;
}

.source-type.unknown span {
  color: #697b8b;
  background: #e8edf1;
}

.detail-identity {
  min-width: 0;
}

.detail-identity strong,
.detail-identity span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
}

.detail-identity strong {
  color: var(--report-ink);
  font-size: 0.9rem;
  font-weight: 900;
  white-space: nowrap;
}

.detail-identity span {
  margin-top: 3px;
  color: var(--report-muted);
  font-size: 0.77rem;
  font-weight: 800;
  overflow-wrap: anywhere;
  white-space: normal;
}

.detail-counts {
  display: flex;
  flex-wrap: wrap;
  gap: 5px 10px;
  font-size: 0.78rem;
  font-weight: 900;
}

.detail-counts .heal {
  color: #a63b4d;
}

.detail-counts .death {
  color: #8c671d;
}

.detail-collapse-enter-active,
.detail-collapse-leave-active {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.detail-collapse-enter-from,
.detail-collapse-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}


@media (max-width: 1040px) {
  .report-card {
    padding: 18px;
  }

  .overview-grid {
    grid-template-columns: 1fr;
  }

  .overview-panel {
    grid-template-columns: minmax(230px, 0.82fr) minmax(320px, 1.18fr);
  }

  .ranking-header,
  .ranking-row {
    grid-template-columns: 44px minmax(180px, 1fr) minmax(320px, auto) 126px;
    gap: 8px;
  }

  .group-mode .ranking-metric-head,
  .group-mode .rank-metrics {
    grid-template-columns: 56px repeat(4, minmax(58px, 1fr));
  }
}

@media (max-width: 800px) {
  .report-header {
    grid-template-columns: auto minmax(0, 1fr);
  }

  .report-stamp {
    grid-column: 1 / -1;
    justify-self: stretch;
    text-align: left;
  }

  .report-toolbar {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .toolbar-note {
    display: none;
  }

  .toolbar-actions {
    flex-wrap: wrap;
  }


  .route-ranking-toolbar {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .route-ranking-toolbar .route-search-field {
    grid-column: 1 / -1;
  }

  .overview-panel {
    grid-template-columns: 1fr;
  }

  .main-trigger {
    min-height: 210px;
  }

  .ranking-header {
    display: none;
  }

  .ranking-ledger {
    display: grid;
    gap: 8px;
    overflow: visible;
    border: 0;
    background: transparent;
  }

  .ranking-row {
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 9px 10px;
    min-height: 0;
    border: 1px solid rgba(45, 70, 94, 0.16);
    border-radius: 8px;
    padding: 11px;
    background: rgba(249, 253, 255, 0.78);
  }

  .ranking-row:first-of-type {
    border-top: 1px solid rgba(45, 70, 94, 0.16);
  }

  .rank-index {
    grid-column: 1;
    grid-row: 1;
    justify-self: start;
  }

  .rank-identity {
    grid-column: 2;
    grid-row: 1;
  }

  .rank-identity strong {
    -webkit-line-clamp: 2;
  }

  .rank-metrics {
    grid-column: 1 / -1;
    grid-row: 2;
    gap: 6px;
  }

  .group-mode .rank-metrics {
    grid-template-columns: repeat(5, minmax(0, 1fr));
  }

  .route-mode .rank-metrics {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  .rank-stat {
    min-height: 50px;
    border: 1px solid rgba(45, 70, 94, 0.11);
    border-radius: 6px;
    padding: 6px 4px;
    background: rgba(255, 255, 255, 0.64);
    text-align: center;
  }

  .rank-stat > span,
  .last-trigger > span {
    display: block;
    color: var(--report-muted);
    font-size: 0.68rem;
    font-weight: 800;
  }

  .rank-stat strong {
    margin-top: 3px;
    font-size: 0.88rem;
  }

  .last-trigger {
    grid-column: 1 / -1;
    grid-row: 3;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding-top: 7px;
    border-top: 1px solid rgba(45, 70, 94, 0.11);
  }

  .last-trigger strong {
    white-space: normal;
    text-align: right;
  }

  .detail-header {
    display: none;
  }

  .detail-ledger {
    display: grid;
    gap: 8px;
    overflow: visible;
    border: 0;
    background: transparent;
  }

  .detail-row {
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 8px 12px;
    min-height: 0;
    border: 1px solid rgba(45, 70, 94, 0.16);
    border-radius: 8px;
    padding: 11px;
    background: rgba(249, 253, 255, 0.76);
  }

  .detail-row time {
    grid-column: 1;
    grid-row: 1;
  }

  .event-type {
    grid-column: 2;
    grid-row: 1;
  }

  .source-type {
    grid-column: 3;
    grid-row: 1;
  }

  .detail-identity {
    grid-column: 1 / -1;
    grid-row: 2;
  }

  .detail-identity strong {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .detail-counts {
    grid-column: 1 / -1;
    grid-row: 3;
    padding-top: 7px;
    border-top: 1px solid rgba(45, 70, 94, 0.11);
  }
}

@media (max-width: 560px) {
  .life-report-page {
    padding: 10px;
  }

  .report-card {
    padding: 12px;
  }

  .report-watermark {
    top: 40px;
    right: 12px;
    font-size: 6rem;
  }

  .report-header {
    grid-template-columns: 1fr auto;
    gap: 10px;
  }

  .report-back {
    grid-column: 1;
    grid-row: 1;
    justify-self: start;
  }

  .report-title {
    grid-column: 1 / -1;
    grid-row: 2;
  }

  .report-title h1 {
    font-size: 2.15rem;
  }

  .report-title p {
    max-width: 28rem;
    line-height: 1.45;
  }

  .report-stamp {
    grid-column: 1 / -1;
    grid-row: 3;
    min-width: 0;
    padding: 9px 11px;
  }

  .report-stamp strong {
    font-size: 1.55rem;
  }

  .report-toolbar {
    grid-template-columns: 1fr;
    gap: 9px;
  }

  .scope-segment {
    width: 100%;
  }

  .scope-segment button {
    min-width: 0;
    padding: 0 8px;
    font-size: 0.82rem;
  }

  .toolbar-actions {
    width: 100%;
    display: grid;
    grid-template-columns: 1fr 1fr;
  }

  .eat-button,
  .refresh-button {
    width: 100%;
  }

  .overview-panel,
  .trend-panel,
  .ranking-section {
    padding: 10px;
  }

  .main-trigger {
    min-height: 196px;
    padding: 14px;
  }

  .main-trigger > strong {
    font-size: 2.7rem;
  }

  .composition-list {
    margin-top: 18px;
  }

  .kpi-grid {
    gap: 8px;
  }

  .kpi-card {
    min-height: 88px;
    padding: 9px 10px;
  }

  .kpi-card strong {
    font-size: 1.35rem;
  }

  .kpi-card small {
    margin-top: 6px;
    font-size: 0.72rem;
  }

  .chart-wrap,
  .trend-chart {
    min-height: 220px;
    height: 220px;
  }

  .ranking-toolbar,
  .detail-toolbar {
    grid-template-columns: 1fr;
  }

  .ranking-date-note {
    align-items: flex-start;
    flex-direction: column;
    gap: 3px;
  }

  .group-mode .rank-metrics {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .group-mode .rank-stat:nth-child(4),
  .group-mode .rank-stat:nth-child(5) {
    grid-column: span 1;
  }

  .route-mode .rank-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .rank-stat {
    min-height: 48px;
  }

  .report-footer {
    align-items: stretch;
    flex-direction: column;
  }

  .report-footer .report-button {
    width: 100%;
  }

  .detail-total-bar {
    align-items: flex-start;
    flex-wrap: wrap;
  }

  .detail-total-bar small {
    width: 100%;
    margin-left: 0;
  }

  .ledger-pagination {
    justify-content: center;
  }
}
</style>

<style>
/* 报表共用深色渐变与玻璃面板，回血和死亡继续保留各自的语义颜色。 */
html[data-theme="dark"] .life-report-page {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(10, 132, 255, 0.14);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.2);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .life-report-page {
  --report-ink: var(--abgi-text);
  --report-muted: var(--abgi-text-secondary);
  --report-line: var(--abgi-separator);
  --report-paper: var(--abgi-surface);
  --report-paper-strong: var(--abgi-surface-2);
  --report-blue: var(--abgi-accent-text);
  --report-heal: #ff6482;
  --report-death: var(--abgi-warning);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .life-report-page :is(.report-card, .overview-panel, .trend-panel, .ranking-section, .ranking-ledger, .detail-ledger, .ranking-row, .detail-row, .panel-state, .chart-state) { background: var(--abgi-surface); border-color: var(--abgi-border); box-shadow: var(--abgi-shadow); backdrop-filter: blur(20px) saturate(180%); }
html[data-theme="dark"] .life-report-page :is(.report-stamp, .scope-segment, .report-button, .main-trigger, .kpi-card, .ranking-date-note, .ledger-control, .search-control, .rank-index, .ranking-header, .detail-header, .detail-total-bar, .event-type span, .source-type span) { background: var(--abgi-surface-2); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .life-report-page .report-card::before,
html[data-theme="dark"] .life-report-page .composition-row > i { background: var(--abgi-surface-hover); }
html[data-theme="dark"] .life-report-page .report-watermark { color: rgba(255, 255, 255, 0.06); }
html[data-theme="dark"] .life-report-page :is(.main-trigger, .report-button, .ranking-header, .detail-header, .rank-stat.ratio strong, .rank-stat.neutral strong) { color: var(--abgi-text); }
html[data-theme="dark"] .life-report-page :is(.main-trigger > span, .main-trigger > small, .rank-index, .source-type.unknown span) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .life-report-page :is(.report-stamp strong, .rank-stat.heal strong, .event-type.heal span, .detail-counts .heal) { color: var(--report-heal); }
html[data-theme="dark"] .life-report-page :is(.rank-index.rank-first, .rank-stat.death strong, .event-type.death span, .detail-counts .death) { color: var(--report-death); }
html[data-theme="dark"] .life-report-page .rank-index.rank-second { color: var(--abgi-text); }
html[data-theme="dark"] .life-report-page .rank-index.rank-third { color: var(--abgi-warning); }
html[data-theme="dark"] .life-report-page .source-type.abgi span { color: var(--report-blue); }
html[data-theme="dark"] .life-report-page .source-type.bgi span { color: var(--abgi-success); }

/* 筛选、翻页和小屏明细行沿用原有操作反馈，只调整对比度。 */
html[data-theme="dark"] .life-report-page .scope-segment button.active,
html[data-theme="dark"] .life-report-page .report-button:hover:not(:disabled) { background: var(--abgi-surface-hover); color: var(--abgi-text); border-color: var(--abgi-text-secondary); box-shadow: none; }
html[data-theme="dark"] .life-report-page .ranking-row:hover { background: var(--abgi-surface-hover); }
html[data-theme="dark"] .life-report-page .search-control input { background: transparent; color: var(--abgi-text); }
html[data-theme="dark"] .life-report-page .search-control input::placeholder { color: var(--abgi-text-muted); }
html[data-theme="dark"] .life-report-page :is(.ledger-control:focus, .search-control:focus-within) { border-color: var(--abgi-accent); box-shadow: none; }
html[data-theme="dark"] .life-report-page :is(.ant-pagination-item, .ant-pagination-prev .ant-pagination-item-link, .ant-pagination-next .ant-pagination-item-link) { background: var(--abgi-surface-2); border-color: var(--abgi-border); }
html[data-theme="dark"] .life-report-page .ant-pagination-item-active { border-color: var(--abgi-accent); }
html[data-theme="dark"] .life-report-page .ant-pagination-item-active a { color: var(--abgi-text); }
@media (max-width: 800px) {
  html[data-theme="dark"] .life-report-page :is(.last-trigger, .detail-counts) { border-color: var(--abgi-separator); }
  html[data-theme="dark"] .life-report-page .rank-stat { background: var(--abgi-surface-2); border-color: var(--abgi-border); }
}

/* 保留报表结构，分别为输入、选中和悬停状态提供蓝色层次。 */
html[data-theme="dark"] .life-report-page :is(.ledger-control, .search-control) { background: var(--abgi-field); border-color: var(--abgi-field-border); }
html[data-theme="dark"] .life-report-page .scope-segment button.active { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); border-color: var(--abgi-accent); }
html[data-theme="dark"] .life-report-page .ant-pagination-item-active a { color: var(--abgi-accent-text); }
</style>
