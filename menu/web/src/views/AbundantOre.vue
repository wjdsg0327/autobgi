<template>
  <div class="ore-page">
    <!-- 轻量静态樱花波点与柔光背景 -->
    <div class="bg-pattern" aria-hidden="true"></div>
    <div class="bg-glow" aria-hidden="true"></div>

    <div class="main-container">
      <!-- 悬浮玻璃顶栏 -->
      <header class="page-header glass-card">
        <div class="header-left">
          <button type="button" class="back-btn" @click="$router.push('/')">
            <span>←</span>
            <span>首页</span>
          </button>
          <div class="title-group">
            <h1 class="page-title">⛏️ 矿产看板 ✨</h1>
            <span v-if="data" class="total-badge">{{ data.routes?.length || 0 }} 路线</span>
          </div>
        </div>

        <div class="header-controls">
          <div class="select-wrap">
            <select v-model="selectedProfile" class="profile-select" @change="fetchData">
              <option v-for="p in profiles" :key="p" :value="p">{{ formatProfile(p) }}</option>
            </select>
            <span class="select-arrow" aria-hidden="true">▾</span>
          </div>

          <button type="button" :disabled="loading" class="refresh-btn" @click="fetchData">
            <span :class="{ spinning: loading }">🔄</span>
            <span>{{ loading ? '刷新中...' : '刷新数据' }}</span>
          </button>
        </div>
      </header>

      <!-- Loading -->
      <div v-if="loading && !data" class="loading-state glass-card">
        <div class="loading-icon">⛏️</div>
        <p class="loading-title">正在读取挖矿数据...</p>
        <p class="loading-sub">正在计算各区域矿石刷新冷却时间</p>
      </div>

      <!-- Error -->
      <div v-if="error" class="error-card glass-card">
        <span>❌ {{ error }}</span>
      </div>

      <template v-if="data">
        <!-- 四宫格总览玻璃卡片 -->
        <section class="summary-row">
          <div class="stat-card glass-card stat-green">
            <div class="stat-icon">✅</div>
            <div class="stat-body">
              <div class="stat-value">{{ data.total_available }}</div>
              <div class="stat-label">可挖路线</div>
            </div>
          </div>

          <div class="stat-card glass-card stat-orange">
            <div class="stat-icon">⏳</div>
            <div class="stat-body">
              <div class="stat-value">{{ data.total_waiting }}</div>
              <div class="stat-label">待刷新路线</div>
            </div>
          </div>

          <div class="stat-card glass-card stat-blue">
            <div class="stat-icon">💎</div>
            <div class="stat-body">
              <div class="stat-value">{{ data.total_available_ore }}</div>
              <div class="stat-label">可挖矿石数</div>
            </div>
          </div>

          <div class="stat-card glass-card stat-purple">
            <div class="stat-icon">🔒</div>
            <div class="stat-body">
              <div class="stat-value">{{ data.total_waiting_ore }}</div>
              <div class="stat-label">待刷新矿石数</div>
            </div>
          </div>
        </section>

        <!-- 四种矿石分类玻璃卡片 -->
        <section class="type-row">
          <div
            v-for="(stats, key) in orderedByType"
            :key="key"
            class="type-card glass-card"
            :class="typeCardClass(key)"
          >
            <div class="type-header">
              <span class="type-icon">{{ oreTypeIcon(key) }}</span>
              <span class="type-name">{{ oreTypeLabel(key) }}</span>
              <span class="type-percent">{{ oreReadyPercent(stats) }}%</span>
            </div>

            <div class="type-progress" aria-hidden="true">
              <div class="type-progress-fill" :style="{ width: `${oreReadyPercent(stats)}%` }"></div>
            </div>

            <div class="type-body">
              <div class="type-line avail-line">
                <span class="line-dot dot-green"></span>
                <span>可挖 {{ stats.available_routes }} 路线</span>
                <span class="line-num">+{{ stats.available }} 个</span>
              </div>
              <div class="type-line wait-line">
                <span class="line-dot dot-gray"></span>
                <span>冷却 {{ stats.waiting_routes }} 路线</span>
                <span class="line-num gray">{{ stats.waiting }} 个</span>
              </div>
            </div>
          </div>
        </section>

        <!-- 矿产趋势折线图玻璃卡片 -->
        <section class="chart-card glass-card">
          <div class="chart-header">
            <div class="chart-title-block">
              <h2 class="chart-title">📈 矿产趋势折线图</h2>
              <p class="chart-subtitle">{{ chartSubtitle }}</p>
            </div>

            <div class="chart-tabs" role="tablist" aria-label="折线图维度切换">
              <button
                type="button"
                class="chart-tab-btn"
                :class="{ active: chartMode === 'forecast' }"
                @click="switchChartMode('forecast')"
              >
                ⏳ 72h 刷新预测
              </button>
              <button
                type="button"
                class="chart-tab-btn"
                :class="{ active: chartMode === 'history' }"
                @click="switchChartMode('history')"
              >
                📅 近7日挖矿走势
              </button>
            </div>
          </div>

          <div
            ref="oreChartRef"
            class="ore-chart-canvas"
            role="img"
            :aria-label="chartMode === 'forecast' ? '未来72小时矿石刷新预测折线图' : '近7日挖矿产出折线图'"
          ></div>
        </section>

        <!-- 路线详情玻璃卡片 -->
        <section class="table-card glass-card">
          <div class="table-toolbar">
            <div class="toolbar-left">
              <span class="table-title">📋 路线详情</span>
              <span class="route-count">共 {{ filteredRoutes.length }} 条</span>
              <span class="stat-chip chip-ore">💎 {{ filteredStats.oreTypes }} 种矿石</span>
              <span class="stat-chip chip-total">🪨 {{ filteredStats.totalOre }} 个</span>
              <span class="stat-chip chip-region">🗺️ {{ filteredStats.regions }} 区域</span>
            </div>

            <div class="toolbar-right">
              <select v-model="filterType" class="filter-select">
                <option value="">全部矿石</option>
                <option value="crystal_chunks">水晶块</option>
                <option value="amethyst_lumps">紫晶块</option>
                <option value="condessence_crystals">萃凝晶</option>
                <option value="rainbowdrop_crystals">虹滴晶</option>
              </select>
              <select v-model="filterRegion" class="filter-select">
                <option value="">全部区域</option>
                <option v-for="r in availableRegions" :key="r" :value="r">{{ r }}</option>
              </select>
              <select v-model="filterStatus" class="filter-select">
                <option value="">全部状态</option>
                <option value="available">✅ 可挖</option>
                <option value="waiting">⏳ 待刷新</option>
              </select>
              <select v-model="filterLastRun" class="filter-select">
                <option value="">全部时间</option>
                <option value="today">今天运行</option>
                <option value="yesterday">昨天运行</option>
                <option value="before_yesterday">前天运行</option>
                <option value="3days_ago">三天前及更早</option>
              </select>
            </div>
          </div>

          <!-- 电脑端玻璃表格 -->
          <div class="table-wrap desktop-table-wrap">
            <table class="ore-table">
              <thead>
                <tr>
                  <th>路线名称</th>
                  <th>矿石类型</th>
                  <th class="th-center">矿石数</th>
                  <th>区域</th>
                  <th>状态</th>
                  <th>最后运行</th>
                  <th>刷新时间</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="route in paginatedRoutes"
                  :key="route.name"
                  :class="route.status === 'available' ? 'row-avail' : 'row-wait'"
                >
                  <td class="td-name">{{ route.name }}</td>
                  <td>
                    <span class="type-badge" :class="'badge-' + route.ore_type">
                      {{ route.ore_type_name }}
                    </span>
                  </td>
                  <td class="td-count">{{ route.ore_count }}</td>
                  <td class="td-region">{{ route.region }}</td>
                  <td>
                    <span v-if="route.status === 'available'" class="chip chip-ok">✅ 可挖</span>
                    <span v-else class="chip chip-wait">⏳ {{ formatHours(route.hours_until_refresh) }}</span>
                  </td>
                  <td class="td-time">
                    <span :class="route.last_run_time ? 'time-run' : 'time-never'">
                      {{ formatLastRun(route.last_run_time) }}
                    </span>
                  </td>
                  <td class="td-time">
                    <span v-if="route.status === 'available'" class="time-ok">已刷新</span>
                    <span v-else class="time-wait">{{ formatTimestamp(route.next_refresh_time) }}</span>
                  </td>
                </tr>
                <tr v-if="paginatedRoutes.length === 0">
                  <td colspan="7" class="td-empty">暂无符合筛选条件的路线</td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- 手机端紧凑卡片列表 -->
          <div class="mobile-route-list">
            <div v-if="paginatedRoutes.length === 0" class="mobile-empty">暂无符合筛选条件的路线</div>
            <article
              v-for="route in paginatedRoutes"
              :key="`m-${route.name}`"
              class="mobile-route-card"
              :class="route.status === 'available' ? 'is-avail' : 'is-wait'"
            >
              <div class="m-card-top">
                <h4 class="m-route-name">{{ route.name }}</h4>
                <span v-if="route.status === 'available'" class="chip chip-ok">✅ 可挖</span>
                <span v-else class="chip chip-wait">⏳ {{ formatHours(route.hours_until_refresh) }}</span>
              </div>

              <div class="m-card-mid">
                <span class="type-badge" :class="'badge-' + route.ore_type">{{ route.ore_type_name }}</span>
                <span class="m-meta-pill">💎 {{ route.ore_count }} 个</span>
                <span class="m-meta-pill">🗺️ {{ route.region }}</span>
              </div>

              <div class="m-card-bot">
                <span>运行：{{ formatLastRun(route.last_run_time) }}</span>
                <span :class="route.status === 'available' ? 'time-ok' : 'time-wait'">
                  {{ route.status === 'available' ? '刷新：已就绪' : `刷新：${formatTimestamp(route.next_refresh_time)}` }}
                </span>
              </div>
            </article>
          </div>

          <div class="pagination">
            <button type="button" :disabled="page <= 1" class="page-btn" @click="page--">‹ 上一页</button>
            <span class="page-info">第 {{ page }} / {{ totalPages }} 页</span>
            <button type="button" :disabled="page >= totalPages" class="page-btn" @click="page++">下一页 ›</button>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>

<script>
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { init, use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { apiMethods } from '../utils/api'
import { useTheme } from '@/composables/useTheme'

use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

const ORE_ORDER = ['crystal_chunks', 'amethyst_lumps', 'condessence_crystals', 'rainbowdrop_crystals']
const ORE_SERIES_META = [
  { key: 'crystal_chunks', name: '水晶块' },
  { key: 'amethyst_lumps', name: '紫晶块' },
  { key: 'condessence_crystals', name: '萃凝晶' },
  { key: 'rainbowdrop_crystals', name: '虹滴晶' },
]
const FORECAST_HOURS = [0, 6, 12, 18, 24, 30, 36, 42, 48, 54, 60, 66, 72]

export default {
  name: 'AbundantOre',
  // 主题状态仅更新图表配色，切换后同步刷新画布。
  setup() {
    const { isDark } = useTheme()
    return { isDark }
  },
  data() {
    return {
      loading: false,
      error: null,
      data: null,
      profiles: ['default-profile'],
      selectedProfile: 'default-profile',
      filterType: '',
      filterStatus: '',
      filterRegion: '',
      filterLastRun: '',
      page: 1,
      pageSize: 30,
      chartMode: 'forecast',
    }
  },
  computed: {
    orderedByType() {
      if (!this.data) return {}
      const result = {}
      for (const k of ORE_ORDER) {
        if (this.data.by_type[k]) result[k] = this.data.by_type[k]
      }
      return result
    },
    availableRegions() {
      if (!this.data) return []
      return [...new Set(this.data.routes.map(r => r.region))].sort()
    },
    filteredRoutes() {
      if (!this.data) return []
      const now = new Date()
      const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
      const D = 86400000
      return this.data.routes.filter(r => {
        if (this.filterType && r.ore_type !== this.filterType) return false
        if (this.filterStatus && r.status !== this.filterStatus) return false
        if (this.filterRegion && r.region !== this.filterRegion) return false
        if (this.filterLastRun) {
          const t = r.last_run_time
          if (this.filterLastRun === 'today') {
            if (t < todayStart) return false
          } else if (this.filterLastRun === 'yesterday') {
            if (t < todayStart - D || t >= todayStart) return false
          } else if (this.filterLastRun === 'before_yesterday') {
            if (t < todayStart - 2 * D || t >= todayStart - D) return false
          } else if (this.filterLastRun === '3days_ago') {
            if (t !== 0 && t >= todayStart - 2 * D) return false
          }
        }
        return true
      })
    },
    totalPages() {
      return Math.max(1, Math.ceil(this.filteredRoutes.length / this.pageSize))
    },
    paginatedRoutes() {
      const start = (this.page - 1) * this.pageSize
      return this.filteredRoutes.slice(start, start + this.pageSize)
    },
    filteredStats() {
      const oreTypes = new Set()
      const regions = new Set()
      let totalOre = 0
      for (const r of this.filteredRoutes) {
        oreTypes.add(r.ore_type)
        regions.add(r.region)
        totalOre += r.ore_count
      }
      return { oreTypes: oreTypes.size, totalOre, regions: regions.size }
    },
    // 未来 72 小时刷新预测数据（记录总矿石及各矿种数量明细）
    forecastSeries() {
      const routes = this.data?.routes || []
      const baseOres = Number(this.data?.total_available_ore) || 0
      const baseRoutes = Number(this.data?.total_available) || 0
      const waitingRoutes = routes.filter(r => r.status !== 'available')
      const nowMs = Date.now()

      const baseByType = {}
      for (const k of ORE_ORDER) {
        if (this.data?.by_type?.[k] != null) {
          baseByType[k] = Number(this.data.by_type[k].available) || 0
        } else {
          baseByType[k] = routes
            .filter(r => r.status === 'available' && r.ore_type === k)
            .reduce((sum, r) => sum + (Number(r.ore_count) || 0), 0)
        }
      }

      return FORECAST_HOURS.map((h) => {
        if (h === 0) {
          return {
            hour: 0,
            label: '现在',
            clockText: this.formatTimestamp(nowMs),
            ores: baseOres,
            routes: baseRoutes,
            byType: { ...baseByType },
            deltaOres: 0,
          }
        }
        let addedOres = 0
        let addedRoutes = 0
        const addedByType = {
          crystal_chunks: 0,
          amethyst_lumps: 0,
          condessence_crystals: 0,
          rainbowdrop_crystals: 0,
        }
        for (const r of waitingRoutes) {
          const left = Math.max(0, Number(r.hours_until_refresh) || 0)
          if (left <= h) {
            const count = Number(r.ore_count) || 0
            addedOres += count
            addedRoutes += 1
            if (addedByType[r.ore_type] !== undefined) {
              addedByType[r.ore_type] += count
            }
          }
        }
        const byType = {}
        for (const k of ORE_ORDER) {
          byType[k] = baseByType[k] + addedByType[k]
        }
        return {
          hour: h,
          label: `+${h}h`,
          clockText: this.formatTimestamp(nowMs + h * 3600000),
          ores: baseOres + addedOres,
          routes: baseRoutes + addedRoutes,
          byType,
        }
      }).map((point, index, arr) => ({
        ...point,
        deltaOres: index === 0 ? 0 : point.ores - arr[index - 1].ores,
      }))
    },
    // 近 7 日每日挖矿产出走势（记录总采集矿石及各矿种数量明细）
    historySeries() {
      const routes = this.data?.routes || []
      const now = new Date()
      const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
      const D = 86400000
      const days = []

      for (let i = 6; i >= 0; i--) {
        const start = todayStart - i * D
        const end = start + D
        const d = new Date(start)
        const label = i === 0 ? '今天' : `${d.getMonth() + 1}/${d.getDate()}`
        let ores = 0
        let routeCount = 0
        const byType = {
          crystal_chunks: 0,
          amethyst_lumps: 0,
          condessence_crystals: 0,
          rainbowdrop_crystals: 0,
        }
        for (const r of routes) {
          const t = Number(r.last_run_time) || 0
          if (t >= start && t < end) {
            const count = Number(r.ore_count) || 0
            ores += count
            routeCount += 1
            if (byType[r.ore_type] !== undefined) {
              byType[r.ore_type] += count
            }
          }
        }
        days.push({ label, ores, routes: routeCount, byType })
      }
      return days
    },
    chartSubtitle() {
      if (!this.data) return ''
      if (this.chartMode === 'forecast') {
        const baseByType = this.forecastSeries[0]?.byType || {}
        const p24 = this.forecastSeries.find(p => p.hour === 24)
        const gain24 = p24 ? p24.ores - (Number(this.data.total_available_ore) || 0) : 0
        return `当前可挖 ${this.data.total_available_ore} 个（${this.formatOreBreakdown(baseByType)}）· 24h 内新增 +${gain24} 个`
      }
      const total7dOres = this.historySeries.reduce((sum, d) => sum + d.ores, 0)
      const total7dRoutes = this.historySeries.reduce((sum, d) => sum + d.routes, 0)
      const total7dByType = {
        crystal_chunks: 0,
        amethyst_lumps: 0,
        condessence_crystals: 0,
        rainbowdrop_crystals: 0,
      }
      for (const d of this.historySeries) {
        for (const k of ORE_ORDER) {
          total7dByType[k] += d.byType[k] || 0
        }
      }
      return `近 7 日共采集 ${total7dOres} 个（${this.formatOreBreakdown(total7dByType)}）· 运行 ${total7dRoutes} 条路线`
    },
  },
  watch: {
    isDark() { this.$nextTick(() => this.renderChart()) },
    filterType() { this.page = 1 },
    filterStatus() { this.page = 1 },
    filterRegion() { this.page = 1 },
    filterLastRun() { this.page = 1 },
  },
  created() {
    this.chartInstance = null
    this.chartResizeObserver = null
  },
  mounted() {
    this.fetchData()
  },
  beforeUnmount() {
    this.disposeChart()
  },
  methods: {
    async fetchData() {
      this.loading = true
      this.error = null
      try {
        const res = await apiMethods.getOreDashboard(this.selectedProfile)
        const d = res.data
        this.data = d
        if (d.profiles?.length) {
          this.profiles = d.profiles
          if (!this.profiles.includes(this.selectedProfile)) {
            this.selectedProfile = this.profiles[0]
          }
        }
        this.$nextTick(() => {
          this.renderChart()
        })
      } catch (e) {
        this.error = e?.msg || e?.message || '请求失败，请检查数据目录是否正确'
      } finally {
        this.loading = false
      }
    },

    switchChartMode(mode) {
      if (this.chartMode === mode) return
      this.chartMode = mode
      this.$nextTick(() => {
        this.renderChart()
      })
    },

    formatOreBreakdown(byType = {}) {
      return ORE_SERIES_META
        .map(ore => `${ore.name} ${byType[ore.key] || 0}`)
        .join(' · ')
    },

    renderChart() {
      const el = this.$refs.oreChartRef
      if (!el || !this.data) return

      if (!this.chartInstance) {
        this.chartInstance = init(el)
        if (typeof ResizeObserver !== 'undefined') {
          this.chartResizeObserver = new ResizeObserver(() => {
            this.chartInstance?.resize()
          })
          this.chartResizeObserver.observe(el)
        }
      }

      const isMobile = window.innerWidth <= 640
      const option = this.chartMode === 'forecast'
        ? this.buildForecastOption(isMobile)
        : this.buildHistoryOption(isMobile)

      this.chartInstance.setOption(option, true)
      this.chartInstance.resize()
    },

    buildForecastOption(isMobile) {
      const points = this.forecastSeries
      const formatBreakdown = this.formatOreBreakdown
      const isDark = this.isDark
      return {
        animationDuration: 350,
        tooltip: {
          trigger: 'axis',
          backgroundColor: this.isDark ? 'rgba(28, 28, 30, 0.94)' : 'rgba(255, 250, 253, 0.97)',
          borderColor: this.isDark ? 'rgba(255, 255, 255, 0.14)' : 'rgba(244, 91, 143, 0.35)',
          textStyle: { color: this.isDark ? '#f5f5f7' : '#36222c', fontSize: 12 },
          formatter(params) {
            const idx = params[0]?.dataIndex ?? 0
            const p = points[idx]
            if (!p) return ''
            const lines = [
              `<b style="color:${isDark ? '#0a84ff' : '#f45b8f'}">${p.label}</b> <span style="color:${isDark ? '#a1a1a6' : '#866374'}">(${p.clockText})</span>`,
              `累计可挖矿石：<b>${p.ores}</b> 个 <span style="color:${isDark ? '#a1a1a6' : '#866374'}">（${formatBreakdown(p.byType)}）</span>`,
              `累计可挖路线：<b>${p.routes}</b> 条`
            ]
            if (idx > 0 && p.deltaOres > 0) {
              lines.push(`<span style="color:${isDark ? '#30d158' : '#1f8a52'};font-weight:700">本时段新增刷新：+${p.deltaOres} 个</span>`)
            }
            return lines.join('<br/>')
          },
        },
        legend: {
          top: 0,
          right: isMobile ? 'auto' : 8,
          left: isMobile ? 0 : 'auto',
          itemWidth: 14,
          itemHeight: 8,
          textStyle: { color: this.isDark ? '#f5f5f7' : '#593a4a', fontSize: 12, fontWeight: 600 },
        },
        grid: {
          top: 38,
          left: isMobile ? 40 : 48,
          right: isMobile ? 36 : 46,
          bottom: 24,
        },
        xAxis: {
          type: 'category',
          boundaryGap: false,
          data: points.map(p => p.label),
          axisLine: { lineStyle: { color: this.isDark ? 'rgba(255, 255, 255, 0.14)' : 'rgba(244, 91, 143, 0.25)' } },
          axisTick: { show: false },
          axisLabel: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
        },
        yAxis: [
          {
            type: 'value',
            name: '矿石数',
            nameTextStyle: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
            splitLine: { lineStyle: { color: this.isDark ? 'rgba(255, 255, 255, 0.10)' : 'rgba(244, 91, 143, 0.12)', type: 'dashed' } },
            axisLabel: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
          },
          {
            type: 'value',
            name: '路线数',
            nameTextStyle: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
            splitLine: { show: false },
            axisLabel: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
          },
        ],
        series: [
          {
            name: '累计可挖矿石',
            type: 'line',
            yAxisIndex: 0,
            smooth: 0.35,
            symbol: 'circle',
            symbolSize: 7,
            itemStyle: { color: isDark ? '#0a84ff' : '#f45b8f', borderColor: this.isDark ? '#1c1c1e' : '#fff', borderWidth: 1.5 },
            lineStyle: { width: 3, color: isDark ? '#0a84ff' : '#f45b8f' },
            areaStyle: {
              color: {
                type: 'linear',
                x: 0, y: 0, x2: 0, y2: 1,
                colorStops: [
                  { offset: 0, color: isDark ? 'rgba(10, 132, 255, 0.26)' : 'rgba(244, 91, 143, 0.26)' },
                  { offset: 1, color: isDark ? 'rgba(10, 132, 255, 0.02)' : 'rgba(244, 91, 143, 0.02)' },
                ],
              },
            },
            data: points.map(p => p.ores),
          },
          {
            name: '累计可挖路线',
            type: 'line',
            yAxisIndex: 1,
            smooth: 0.35,
            symbol: 'circle',
            symbolSize: 6,
            itemStyle: { color: isDark ? '#bf5af2' : '#7c5cff', borderColor: this.isDark ? '#1c1c1e' : '#fff', borderWidth: 1.5 },
            lineStyle: { width: 2, type: 'dashed', color: isDark ? '#bf5af2' : '#7c5cff' },
            data: points.map(p => p.routes),
          },
        ],
      }
    },

    buildHistoryOption(isMobile) {
      const days = this.historySeries
      const formatBreakdown = this.formatOreBreakdown
      const isDark = this.isDark
      return {
        animationDuration: 350,
        tooltip: {
          trigger: 'axis',
          backgroundColor: this.isDark ? 'rgba(28, 28, 30, 0.94)' : 'rgba(255, 250, 253, 0.97)',
          borderColor: this.isDark ? 'rgba(255, 255, 255, 0.14)' : 'rgba(244, 91, 143, 0.35)',
          textStyle: { color: this.isDark ? '#f5f5f7' : '#36222c', fontSize: 12 },
          formatter(params) {
            const idx = params[0]?.dataIndex ?? 0
            const d = days[idx]
            if (!d) return ''
            return [
              `<b style="color:${isDark ? '#0a84ff' : '#f45b8f'}">${d.label}</b>`,
              `采集矿石：<b>${d.ores}</b> 个 <span style="color:${isDark ? '#a1a1a6' : '#866374'}">（${formatBreakdown(d.byType)}）</span>`,
              `运行路线：<b>${d.routes}</b> 条`
            ].join('<br/>')
          },
        },
        legend: {
          top: 0,
          right: isMobile ? 'auto' : 8,
          left: isMobile ? 0 : 'auto',
          itemWidth: 14,
          itemHeight: 8,
          textStyle: { color: this.isDark ? '#f5f5f7' : '#593a4a', fontSize: 12, fontWeight: 600 },
        },
        grid: {
          top: 38,
          left: isMobile ? 40 : 48,
          right: isMobile ? 36 : 46,
          bottom: 24,
        },
        xAxis: {
          type: 'category',
          boundaryGap: false,
          data: days.map(d => d.label),
          axisLine: { lineStyle: { color: this.isDark ? 'rgba(255, 255, 255, 0.14)' : 'rgba(244, 91, 143, 0.25)' } },
          axisTick: { show: false },
          axisLabel: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
        },
        yAxis: [
          {
            type: 'value',
            name: '矿石数',
            nameTextStyle: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
            splitLine: { lineStyle: { color: this.isDark ? 'rgba(255, 255, 255, 0.10)' : 'rgba(244, 91, 143, 0.12)', type: 'dashed' } },
            axisLabel: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
          },
          {
            type: 'value',
            name: '路线数',
            nameTextStyle: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
            splitLine: { show: false },
            axisLabel: { color: this.isDark ? '#a1a1a6' : '#866374', fontSize: 11 },
          },
        ],
        series: [
          {
            name: '采集矿石数',
            type: 'line',
            yAxisIndex: 0,
            smooth: 0.35,
            symbol: 'circle',
            symbolSize: 7,
            itemStyle: { color: isDark ? '#40c8e0' : '#13a8a8', borderColor: this.isDark ? '#1c1c1e' : '#fff', borderWidth: 1.5 },
            lineStyle: { width: 3, color: isDark ? '#40c8e0' : '#13a8a8' },
            areaStyle: {
              color: {
                type: 'linear',
                x: 0, y: 0, x2: 0, y2: 1,
                colorStops: [
                  { offset: 0, color: isDark ? 'rgba(64, 200, 224, 0.24)' : 'rgba(19, 168, 168, 0.24)' },
                  { offset: 1, color: isDark ? 'rgba(64, 200, 224, 0.02)' : 'rgba(19, 168, 168, 0.02)' },
                ],
              },
            },
            data: days.map(d => d.ores),
          },
          {
            name: '运行路线数',
            type: 'line',
            yAxisIndex: 1,
            smooth: 0.35,
            symbol: 'circle',
            symbolSize: 6,
            itemStyle: { color: isDark ? '#0a84ff' : '#f45b8f', borderColor: this.isDark ? '#1c1c1e' : '#fff', borderWidth: 1.5 },
            lineStyle: { width: 2, type: 'dashed', color: isDark ? '#0a84ff' : '#f45b8f' },
            data: days.map(d => d.routes),
          },
        ],
      }
    },

    disposeChart() {
      this.chartResizeObserver?.disconnect()
      this.chartResizeObserver = null
      this.chartInstance?.dispose()
      this.chartInstance = null
    },

    oreReadyPercent(stats) {
      const avail = Number(stats?.available) || 0
      const wait = Number(stats?.waiting) || 0
      const total = avail + wait
      if (total <= 0) return 0
      return Math.round((avail / total) * 100)
    },

    oreTypeLabel(key) {
      return {
        crystal_chunks: '水晶块',
        amethyst_lumps: '紫晶块',
        condessence_crystals: '萃凝晶',
        rainbowdrop_crystals: '虹滴晶',
      }[key] || key
    },

    oreTypeIcon(key) {
      return {
        crystal_chunks: '💠',
        amethyst_lumps: '🟣',
        condessence_crystals: '🩵',
        rainbowdrop_crystals: '🌈',
      }[key] || '💎'
    },

    typeCardClass(key) {
      return {
        'type-crystal': key === 'crystal_chunks',
        'type-amethyst': key === 'amethyst_lumps',
        'type-condessence': key === 'condessence_crystals',
        'type-rainbow': key === 'rainbowdrop_crystals',
      }
    },

    formatProfile(p) {
      if (p === 'default-profile') return '默认账号'
      return p.replace('profile-', '账号：')
    },

    formatHours(h) {
      if (h <= 0) return '即将刷新'
      const days = Math.floor(h / 24)
      const hrs = Math.floor(h % 24)
      const mins = Math.floor((h * 60) % 60)
      if (days > 0) return `${days}天${hrs}小时`
      if (hrs > 0) return `${hrs}小时${mins}分`
      return `${mins}分钟`
    },

    formatTimestamp(ms) {
      if (!ms) return '-'
      const d = new Date(ms)
      const pad = n => String(n).padStart(2, '0')
      return `${d.getMonth() + 1}/${d.getDate()} ${pad(d.getHours())}:${pad(d.getMinutes())}`
    },

    formatLastRun(ms) {
      if (!ms) return '从未运行'
      const d = new Date(ms)
      const now = new Date()
      const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
      const D = 86400000
      const pad = n => String(n).padStart(2, '0')
      const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`
      if (ms >= todayStart) return `今天 ${time}`
      if (ms >= todayStart - D) return `昨天 ${time}`
      if (ms >= todayStart - 2 * D) return `前天 ${time}`
      return `${d.getMonth() + 1}/${d.getDate()} ${time}`
    },
  },
}
</script>

<style scoped>
/* ─── 清透樱花粉玻璃卡片主题变量 ─────────────────── */
.ore-page {
  --pink: #f45b8f;
  --pink-bg: #ffedf4;
  --ink-title: #36222c;
  --ink-body: #593a4a;
  --ink-sub: #866374;
  --glass-bg: rgba(255, 255, 255, 0.76);
  --glass-border: rgba(255, 255, 255, 0.92);
  --glass-shadow: 0 8px 24px rgba(235, 95, 148, 0.09);

  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  padding: 16px 0 40px;
  background-color: var(--pink-bg);
  color: var(--ink-title);
  font-family: "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif;
  overflow-x: hidden;
  -webkit-tap-highlight-color: transparent;
}

.ore-page *,
.ore-page *::before,
.ore-page *::after {
  box-sizing: border-box;
}

button,
select {
  font-family: inherit;
}

.bg-pattern {
  position: fixed;
  inset: 0;
  background-image: radial-gradient(rgba(244, 91, 143, 0.16) 1.5px, transparent 1.5px);
  background-size: 20px 20px;
  z-index: 0;
  pointer-events: none;
}

.bg-glow {
  position: fixed;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  background:
    radial-gradient(circle at 10% 8%, rgba(255, 179, 209, 0.42), transparent 42%),
    radial-gradient(circle at 90% 24%, rgba(214, 232, 255, 0.44), transparent 45%),
    radial-gradient(circle at 48% 92%, rgba(255, 194, 219, 0.36), transparent 48%);
}

.glass-card {
  background: var(--glass-bg);
  border: 1.5px solid var(--glass-border);
  border-radius: 20px;
  box-shadow:
    var(--glass-shadow),
    inset 0 1px 0 rgba(255, 255, 255, 0.98);
  backdrop-filter: blur(14px) saturate(140%);
  -webkit-backdrop-filter: blur(14px) saturate(140%);
}

.main-container {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: 1240px;
  margin: 0 auto;
}

/* ─── Header ────────────────────────────────────── */
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding: 14px 20px;
  margin-bottom: 16px;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.back-btn {
  height: 35px;
  padding: 0 13px;
  border-radius: 12px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  background: rgba(255, 255, 255, 0.88);
  color: var(--pink);
  font-size: 13px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.back-btn:hover {
  transform: translateX(-2px);
  background: #fff;
  border-color: var(--pink);
}

.title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 800;
  color: var(--ink-title);
  line-height: 1.2;
}

.total-badge {
  padding: 2px 10px;
  border-radius: 999px;
  background: rgba(244, 91, 143, 0.12);
  border: 1px solid rgba(244, 91, 143, 0.25);
  color: var(--pink);
  font-size: 12px;
  font-weight: 700;
}

.header-controls {
  display: flex;
  align-items: center;
  gap: 10px;
}

.select-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
}

.profile-select {
  appearance: none;
  -webkit-appearance: none;
  height: 36px;
  padding: 0 30px 0 13px;
  border-radius: 12px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  background: rgba(255, 255, 255, 0.88);
  color: var(--ink-title);
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  outline: none;
  transition: border-color 0.15s ease;
}

.profile-select:focus {
  border-color: var(--pink);
}

.select-arrow {
  position: absolute;
  right: 11px;
  pointer-events: none;
  color: var(--pink);
  font-size: 12px;
  font-weight: 800;
}

.refresh-btn {
  height: 36px;
  padding: 0 16px;
  border: none;
  border-radius: 12px;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  font-size: 13px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  cursor: pointer;
  box-shadow: 0 4px 12px rgba(244, 91, 143, 0.26);
  transition: transform 0.15s ease, box-shadow 0.15s ease;
}

.refresh-btn:hover:not(:disabled) {
  transform: translateY(-1px);
  box-shadow: 0 6px 16px rgba(244, 91, 143, 0.34);
}

.refresh-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.spinning {
  display: inline-block;
  animation: spin 0.9s linear infinite;
}

/* ─── Loading / Error ───────────────────────────── */
.loading-state {
  text-align: center;
  padding: 64px 20px;
}

.loading-icon {
  font-size: 44px;
  margin-bottom: 10px;
}

.loading-title {
  margin: 0 0 4px;
  font-size: 16px;
  font-weight: 800;
  color: var(--ink-title);
}

.loading-sub {
  margin: 0;
  font-size: 13px;
  color: var(--ink-sub);
}

.error-card {
  border-color: rgba(230, 72, 102, 0.35);
  background: rgba(255, 242, 244, 0.88);
  color: #cf1322;
  padding: 14px 18px;
  margin-bottom: 16px;
  font-size: 13.5px;
  font-weight: 700;
}

/* ─── Summary Cards ─────────────────────────────── */
.summary-row {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.stat-card {
  padding: 16px 18px;
  display: flex;
  align-items: center;
  gap: 14px;
  transition: transform 0.15s ease, background 0.15s ease;
}

.stat-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.88);
}

.stat-icon {
  flex: none;
  width: 46px;
  height: 46px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(244, 91, 143, 0.18);
  display: grid;
  place-items: center;
  font-size: 22px;
}

.stat-body {
  min-width: 0;
}

.stat-value {
  font-size: 28px;
  font-weight: 800;
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
}

.stat-label {
  font-size: 12.5px;
  margin-top: 3px;
  font-weight: 700;
  color: var(--ink-sub);
}

.stat-green .stat-value { color: #238636; }
.stat-orange .stat-value { color: #d46b08; }
.stat-blue .stat-value { color: #096dd9; }
.stat-purple .stat-value { color: #6930c3; }

/* ─── Ore Type Cards ────────────────────────────── */
.type-row {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.type-card {
  padding: 16px 18px;
  border-top: 3px solid #ccc;
  transition: transform 0.15s ease, background 0.15s ease;
}

.type-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.88);
}

.type-crystal {
  border-top-color: #3b82f6;
  --type-color: #3b82f6;
}
.type-amethyst {
  border-top-color: #8b5cf6;
  --type-color: #8b5cf6;
}
.type-condessence {
  border-top-color: #14b8a6;
  --type-color: #14b8a6;
}
.type-rainbow {
  border-top-color: #f59e0b;
  --type-color: #f59e0b;
}

.type-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}

.type-icon {
  font-size: 19px;
}

.type-name {
  font-size: 15px;
  font-weight: 800;
  color: var(--ink-title);
}

.type-percent {
  margin-left: auto;
  font-size: 12px;
  font-weight: 800;
  color: var(--type-color, var(--pink));
  background: rgba(255, 255, 255, 0.85);
  padding: 1px 8px;
  border-radius: 999px;
  border: 1px solid rgba(255, 255, 255, 0.95);
}

.type-progress {
  height: 6px;
  border-radius: 999px;
  background: rgba(244, 91, 143, 0.12);
  overflow: hidden;
  margin-bottom: 12px;
}

.type-progress-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--type-color, var(--pink));
  transition: width 0.35s ease;
}

.type-line {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-body);
  margin-bottom: 5px;
}

.type-line:last-child {
  margin-bottom: 0;
}

.line-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
}

.dot-green { background: #22c55e; }
.dot-gray { background: #c4b5bd; }

.line-num {
  margin-left: auto;
  font-weight: 800;
  color: var(--ink-title);
  font-variant-numeric: tabular-nums;
}

.line-num.gray {
  color: var(--ink-sub);
  font-weight: 700;
}

/* ─── Line Chart Card ───────────────────────────── */
.chart-card {
  padding: 18px 20px;
  margin-bottom: 16px;
}

.chart-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 12px;
}

.chart-title {
  margin: 0;
  font-size: 16px;
  font-weight: 800;
  color: var(--ink-title);
}

.chart-subtitle {
  margin: 3px 0 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-sub);
}

.chart-tabs {
  display: inline-flex;
  padding: 3px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.78);
  border: 1px solid rgba(244, 91, 143, 0.22);
}

.chart-tab-btn {
  height: 30px;
  padding: 0 12px;
  border: none;
  border-radius: 9px;
  background: transparent;
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;
}

.chart-tab-btn:hover:not(.active) {
  color: var(--pink);
  background: rgba(255, 255, 255, 0.85);
}

.chart-tab-btn.active {
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  box-shadow: 0 2px 8px rgba(244, 91, 143, 0.24);
}

.ore-chart-canvas {
  width: 100%;
  height: 250px;
}

/* ─── Table Card ────────────────────────────────── */
.table-card {
  padding: 18px 20px;
}

.table-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 14px;
  flex-wrap: wrap;
  gap: 10px;
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.table-title {
  font-size: 16px;
  font-weight: 800;
  color: var(--ink-title);
}

.route-count {
  background: rgba(244, 91, 143, 0.12);
  color: var(--pink);
  font-size: 12px;
  font-weight: 700;
  padding: 2px 10px;
  border-radius: 999px;
  border: 1px solid rgba(244, 91, 143, 0.25);
}

.stat-chip {
  font-size: 12px;
  font-weight: 700;
  padding: 2px 10px;
  border-radius: 999px;
  white-space: nowrap;
}

.chip-ore {
  background: rgba(230, 255, 251, 0.9);
  color: #08979c;
  border: 1px solid rgba(135, 232, 222, 0.8);
}

.chip-total {
  background: rgba(249, 240, 255, 0.9);
  color: #722ed1;
  border: 1px solid rgba(211, 173, 247, 0.8);
}

.chip-region {
  background: rgba(255, 247, 230, 0.9);
  color: #d46b08;
  border: 1px solid rgba(255, 213, 145, 0.8);
}

.toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.filter-select {
  height: 34px;
  background: rgba(255, 255, 255, 0.88);
  border: 1px solid rgba(244, 91, 143, 0.25);
  color: var(--ink-body);
  padding: 0 11px;
  border-radius: 11px;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  outline: none;
  transition: border-color 0.15s ease;
}

.filter-select:focus {
  border-color: var(--pink);
}

.table-wrap {
  overflow-x: auto;
  border-radius: 14px;
  border: 1px solid rgba(244, 91, 143, 0.16);
  background: rgba(255, 255, 255, 0.62);
}

.ore-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.ore-table thead tr {
  background: rgba(255, 237, 244, 0.85);
}

.ore-table th {
  padding: 11px 14px;
  text-align: left;
  color: var(--ink-title);
  font-weight: 800;
  font-size: 12.5px;
  border-bottom: 1.5px solid rgba(244, 91, 143, 0.22);
  white-space: nowrap;
}

.ore-table th.th-center {
  text-align: center;
}

.ore-table td {
  padding: 10px 14px;
  border-bottom: 1px solid rgba(244, 91, 143, 0.1);
  vertical-align: middle;
}

.ore-table tbody tr:last-child td {
  border-bottom: none;
}

.row-avail td {
  background: rgba(235, 252, 241, 0.42);
}

.ore-table tbody tr:hover td {
  background: rgba(255, 255, 255, 0.92);
}

.td-name {
  color: var(--ink-title);
  font-weight: 700;
  max-width: 300px;
  word-break: break-all;
  line-height: 1.4;
}

.td-count {
  text-align: center;
  font-weight: 800;
  font-size: 14.5px;
  color: var(--ink-title);
  font-variant-numeric: tabular-nums;
}

.td-region {
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 600;
}

.td-time {
  font-size: 12px;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.time-ok {
  color: #1f8a52;
  font-weight: 700;
}

.time-run {
  color: var(--ink-body);
  font-weight: 600;
}

.time-wait {
  color: var(--ink-sub);
}

.time-never {
  color: #bba5b0;
  font-style: italic;
}

.td-empty {
  text-align: center;
  color: var(--ink-sub);
  padding: 40px 0;
  font-weight: 600;
}

.type-badge {
  display: inline-block;
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 700;
  white-space: nowrap;
}

.badge-crystal_chunks {
  background: #e6f4ff;
  color: #1677ff;
  border: 1px solid #bae0ff;
}

.badge-amethyst_lumps {
  background: #f9f0ff;
  color: #722ed1;
  border: 1px solid #d3adf7;
}

.badge-condessence_crystals {
  background: #e6fffb;
  color: #08979c;
  border: 1px solid #87e8de;
}

.badge-rainbowdrop_crystals {
  background: #fff7e6;
  color: #d46b08;
  border: 1px solid #ffd591;
}

.chip {
  display: inline-block;
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 700;
  white-space: nowrap;
}

.chip-ok {
  background: #e2f7ec;
  color: #1f8a52;
  border: 1px solid rgba(31, 138, 82, 0.25);
}

.chip-wait {
  background: rgba(255, 255, 255, 0.85);
  color: var(--ink-sub);
  border: 1px solid rgba(134, 99, 116, 0.22);
}

.mobile-route-list {
  display: none;
}

/* ─── Pagination ────────────────────────────────── */
.pagination {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 14px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px dashed rgba(244, 91, 143, 0.24);
}

.page-btn {
  height: 34px;
  padding: 0 15px;
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(244, 91, 143, 0.28);
  color: var(--pink);
  border-radius: 11px;
  cursor: pointer;
  font-size: 12.5px;
  font-weight: 700;
  transition: background 0.15s ease, border-color 0.15s ease;
}

.page-btn:hover:not(:disabled) {
  background: #fff;
  border-color: var(--pink);
}

.page-btn:disabled {
  opacity: 0.42;
  cursor: not-allowed;
}

.page-info {
  color: var(--ink-sub);
  font-size: 12.5px;
  font-weight: 700;
}

/* ─── 平板适配 (≤ 1024px) ───────────────────────── */
@media (max-width: 1024px) {
  .summary-row,
  .type-row {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

/* ─── 手机端适配 (≤ 768px) ───────────────────────── */
@media (max-width: 768px) {
  .ore-page {
    padding: 10px 0 28px;
  }

  .main-container {
    width: 94%;
  }

  .page-header {
    padding: 12px 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .header-left {
    width: 100%;
    justify-content: space-between;
  }

  .page-title {
    font-size: 18px;
  }

  .header-controls {
    width: 100%;
  }

  .select-wrap {
    flex: 1;
  }

  .profile-select {
    width: 100%;
  }

  .refresh-btn {
    flex: 1;
  }

  .summary-row,
  .type-row {
    gap: 10px;
    margin-bottom: 12px;
  }

  .stat-card {
    padding: 12px;
    gap: 10px;
    border-radius: 16px;
  }

  .stat-icon {
    width: 38px;
    height: 38px;
    font-size: 18px;
    border-radius: 11px;
  }

  .stat-value {
    font-size: 22px;
  }

  .stat-label {
    font-size: 11.5px;
  }

  .type-card {
    padding: 13px 12px;
    border-radius: 16px;
  }

  .type-name {
    font-size: 13.5px;
  }

  .type-line {
    font-size: 11.5px;
  }

  .chart-card {
    padding: 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .chart-tabs {
    width: 100%;
  }

  .chart-tab-btn {
    flex: 1;
  }

  .ore-chart-canvas {
    height: 215px;
  }

  .table-card {
    padding: 14px;
    border-radius: 18px;
  }

  .toolbar-right {
    width: 100%;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }

  .filter-select {
    width: 100%;
  }

  .desktop-table-wrap {
    display: none;
  }

  .mobile-route-list {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .mobile-empty {
    text-align: center;
    padding: 36px 12px;
    color: var(--ink-sub);
    font-size: 13px;
    font-weight: 600;
  }

  .mobile-route-card {
    padding: 12px;
    border-radius: 14px;
    background: rgba(255, 255, 255, 0.85);
    border: 1px solid rgba(244, 91, 143, 0.2);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .mobile-route-card.is-avail {
    border-left: 3.5px solid #22c55e;
    background: rgba(246, 255, 249, 0.9);
  }

  .mobile-route-card.is-wait {
    border-left: 3.5px solid #d4b8c5;
  }

  .m-card-top {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 8px;
  }

  .m-route-name {
    margin: 0;
    font-size: 14px;
    font-weight: 800;
    color: var(--ink-title);
    line-height: 1.35;
    word-break: break-all;
  }

  .m-card-mid {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
  }

  .m-meta-pill {
    font-size: 11.5px;
    font-weight: 700;
    color: var(--ink-body);
    background: rgba(255, 237, 244, 0.75);
    padding: 2px 8px;
    border-radius: 999px;
  }

  .m-card-bot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 6px;
    padding-top: 6px;
    border-top: 1px dashed rgba(244, 91, 143, 0.18);
    font-size: 11.5px;
    font-weight: 600;
    color: var(--ink-sub);
  }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.ore-page) {
  color-scheme: dark;
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
    linear-gradient(160deg, #12141b, #0b0c10 72%);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.8);
  --abgi-surface-hover: rgba(255, 255, 255, 0.09);
  --abgi-field: rgba(18, 18, 20, 0.78);
  --abgi-field-border: rgba(255, 255, 255, 0.2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-border-strong: rgba(255, 255, 255, 0.26);
  --abgi-separator: rgba(255, 255, 255, 0.1);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #8e8e93;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #64b5ff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.18);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff453a;
  --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
  --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
  --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
}
html[data-theme="dark"] .ore-page {
  --pink: var(--abgi-accent-text);
  --pink-bg: var(--abgi-bg);
  --ink: var(--abgi-text);
  --ink-deep: var(--abgi-text);
  --ink-title: var(--abgi-text);
  --ink-body: var(--abgi-text);
  --ink-sub: var(--abgi-text-secondary);
  --ink-soft: var(--abgi-text-secondary);
  --ink-faint: var(--abgi-text-muted);
  --glass-bg: var(--abgi-surface);
  --glass-border: var(--abgi-border);
  --glass-shadow: var(--abgi-shadow);
  --card-bg: var(--abgi-surface);
  --stroke: var(--abgi-border);
  --stroke-pink: var(--abgi-border);
  --shadow-card: var(--abgi-shadow);
}

html[data-theme="dark"] .ore-page {
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}

html[data-theme="dark"] .ore-page .bg-pattern,
html[data-theme="dark"] .ore-page .bg-glow {
  background: none;
}

html[data-theme="dark"] .ore-page .glass-card {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
}

html[data-theme="dark"] .ore-page .back-btn,
html[data-theme="dark"] .ore-page .profile-select {
  border-color: var(--abgi-border);
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
}

html[data-theme="dark"] .ore-page .back-btn:hover,
html[data-theme="dark"] .ore-page .page-btn:hover:not(:disabled) {
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .ore-page .page-title,
html[data-theme="dark"] .ore-page .select-arrow,
html[data-theme="dark"] .ore-page .loading-title,
html[data-theme="dark"] .ore-page .stat-blue .stat-value,
html[data-theme="dark"] .ore-page .stat-purple .stat-value,
html[data-theme="dark"] .ore-page .type-name,
html[data-theme="dark"] .ore-page .type-line,
html[data-theme="dark"] .ore-page .line-num,
html[data-theme="dark"] .ore-page .chart-title,
html[data-theme="dark"] .ore-page .table-title,
html[data-theme="dark"] .ore-page .td-name,
html[data-theme="dark"] .ore-page .td-count,
html[data-theme="dark"] .ore-page .time-run,
html[data-theme="dark"] .ore-page .m-route-name {
  color: var(--abgi-text);
}

html[data-theme="dark"] .ore-page .total-badge,
html[data-theme="dark"] .ore-page .filter-select,
html[data-theme="dark"] .ore-page .page-btn {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
}

html[data-theme="dark"] .ore-page .profile-select:focus,
html[data-theme="dark"] .ore-page .filter-select:focus {
  border-color: var(--abgi-field-border);
}

html[data-theme="dark"] .ore-page .refresh-btn {
  background: var(--abgi-accent);
  color: var(--abgi-text);
  box-shadow: none;
}

html[data-theme="dark"] .ore-page .refresh-btn:hover:not(:disabled) {
  box-shadow: none;
}

html[data-theme="dark"] .ore-page .loading-sub,
html[data-theme="dark"] .ore-page .stat-label,
html[data-theme="dark"] .ore-page .line-num.gray,
html[data-theme="dark"] .ore-page .chart-subtitle,
html[data-theme="dark"] .ore-page .td-region,
html[data-theme="dark"] .ore-page .time-wait,
html[data-theme="dark"] .ore-page .time-never,
html[data-theme="dark"] .ore-page .td-empty,
html[data-theme="dark"] .ore-page .page-info,
html[data-theme="dark"] .ore-page .mobile-empty {
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .ore-page .error-card {
  border-color: var(--abgi-border);
  background: var(--abgi-surface-2);
  color: #ff6961;
}

html[data-theme="dark"] .ore-page .stat-card:hover,
html[data-theme="dark"] .ore-page .type-card:hover,
html[data-theme="dark"] .ore-page .ore-table tbody tr:hover td {
  background: var(--abgi-surface-hover);
}

html[data-theme="dark"] .ore-page .stat-icon,
html[data-theme="dark"] .ore-page .chart-tabs {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .ore-page .stat-green .stat-value,
html[data-theme="dark"] .ore-page .time-ok {
  color: #30d158;
}

html[data-theme="dark"] .ore-page .stat-orange .stat-value {
  color: #ff9f0a;
}

html[data-theme="dark"] .ore-page .type-card,
html[data-theme="dark"] .ore-page .type-crystal,
html[data-theme="dark"] .ore-page .type-amethyst,
html[data-theme="dark"] .ore-page .type-condessence,
html[data-theme="dark"] .ore-page .type-rainbow,
html[data-theme="dark"] .ore-page .pagination {
  border-top-color: var(--abgi-separator);
}

html[data-theme="dark"] .ore-page .type-percent {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .ore-page .type-progress,
html[data-theme="dark"] .ore-page .ore-table thead tr,
html[data-theme="dark"] .ore-page .row-avail td {
  background: var(--abgi-surface-2);
}

html[data-theme="dark"] .ore-page .type-progress-fill {
  background: var(--abgi-text-secondary);
}

html[data-theme="dark"] .ore-page .dot-green {
  background: var(--abgi-success);
}

html[data-theme="dark"] .ore-page .dot-gray {
  background: var(--abgi-text-muted);
}

html[data-theme="dark"] .ore-page .chart-tab-btn {
  background: transparent;
  color: var(--abgi-text-secondary);
}

html[data-theme="dark"] .ore-page .chart-tab-btn:hover:not(.active) {
  color: var(--abgi-text);
  background: var(--abgi-surface-hover);
}

html[data-theme="dark"] .ore-page .chart-tab-btn.active {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
  box-shadow: none;
}

html[data-theme="dark"] .ore-page .route-count,
html[data-theme="dark"] .ore-page .chip-ore,
html[data-theme="dark"] .ore-page .chip-total,
html[data-theme="dark"] .ore-page .chip-region,
html[data-theme="dark"] .ore-page .badge-crystal_chunks,
html[data-theme="dark"] .ore-page .badge-amethyst_lumps,
html[data-theme="dark"] .ore-page .badge-condessence_crystals,
html[data-theme="dark"] .ore-page .badge-rainbowdrop_crystals {
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .ore-page .table-wrap {
  border-color: var(--abgi-border);
  background: var(--abgi-surface-2);
}

html[data-theme="dark"] .ore-page .ore-table th {
  color: var(--abgi-text);
  border-bottom-color: var(--abgi-separator);
}

html[data-theme="dark"] .ore-page .ore-table td {
  border-bottom-color: var(--abgi-separator);
}

html[data-theme="dark"] .ore-page .chip-ok {
  background: var(--abgi-surface-2);
  color: #30d158;
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .ore-page .chip-wait {
  background: var(--abgi-surface-2);
  color: var(--abgi-text-secondary);
  border-color: var(--abgi-border);
}

html[data-theme="dark"] .ore-page .mobile-route-card {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}

html[data-theme="dark"] .ore-page .mobile-route-card.is-avail {
  border-left-color: var(--abgi-border);
  background: var(--abgi-surface);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}

html[data-theme="dark"] .ore-page .mobile-route-card.is-wait {
  border-left-color: var(--abgi-border);
}

html[data-theme="dark"] .ore-page .m-meta-pill {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
}

html[data-theme="dark"] .ore-page .m-card-bot {
  border-top-color: var(--abgi-separator);
  color: var(--abgi-text-secondary);
}


/* 保留焦点提示与加载反馈，只替换装饰颜色。 */
html[data-theme="dark"] .ore-page :focus-visible {
  outline-color: var(--abgi-accent-text);
}

html[data-theme="dark"] .ore-page .state-emoji {
  filter: none;
}


/* 输入控件与进度强调分别复用全局字段色和系统蓝。 */
html[data-theme="dark"] .ore-page .profile-select,
html[data-theme="dark"] .ore-page .filter-select {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .ore-page .total-badge {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
}
html[data-theme="dark"] .ore-page .type-progress-fill {
  background: var(--abgi-accent);
}
</style>
