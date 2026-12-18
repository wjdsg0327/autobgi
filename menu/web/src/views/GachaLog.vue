<template>
  <main class="gacha-page">
    <!-- 页面顶栏 -->
    <header class="page-header">
      <div class="header-content">
        <button type="button" class="nav-btn" @click="goHome">
          <span>⌂</span>
          <span>返回首页</span>
        </button>

        <div class="title-block">
          <p class="header-kicker">◆ AUTO BGI</p>
          <h1 class="header-title">祈愿记录</h1>
          <p v-if="currentAccount" class="header-subtitle">
            UID {{ currentAccount.uid }} · 共 {{ currentAccount.total }} 抽
          </p>
          <p v-else class="header-subtitle">Wish History &amp; Pity Analytics</p>
        </div>

        <div class="toolbar-actions">
          <a-select
            v-model:value="selectedUid"
            class="uid-select"
            placeholder="选择 UID"
            :options="accountOptions"
            :loading="accountsLoading"
            @change="handleUidChange"
          />
          <button
            type="button"
            class="sync-btn"
            :disabled="syncing"
            title="读取本机祈愿记录"
            @click="syncFromLocal"
          >
            <CloudSyncOutlined :spin="syncing" />
            <span>{{ syncing ? '同步中' : '本机同步' }}</span>
          </button>
          <button type="button" class="sync-btn mys-sync-btn" :disabled="mysSyncing" @click="openMysSync">
            <CloudSyncOutlined :spin="mysSyncing" />
            <span>米游社同步</span>
          </button>
        </div>
      </div>
    </header>

    <div class="page-shell">
      <a-alert
        v-if="notice.message"
        class="status-alert"
        :type="notice.type"
        :message="notice.title"
        :description="notice.message"
        show-icon
        closable
        @close="clearNotice"
      />
      <!-- 中文注释：LeiBox 点阵仅在同步或摘要加载期间显示为非阻塞状态条。 -->
      <div v-if="syncing || summaryLoading" class="syncing-indicator glass-panel" role="status" aria-live="polite">
        <AiImageGeneration :active="syncing || summaryLoading" :options="{ statusText: syncing ? '正在同步祈愿记录' : '正在整理祈愿摘要', compact: true }" />
      </div>

      <!-- 手动链接或外部 JSON 导入（折叠玻璃条） -->
      <section class="glass-panel manual-card">
        <a-collapse v-model:activeKey="manualPanels" class="manual-panel" ghost>
          <a-collapse-panel key="manual">
            <template #header>
              <div class="manual-header">
                <span class="manual-badge">🔗 链接 / JSON 导入</span>
                <span class="manual-hint">可粘贴游戏 authkey 链接，或小黑盒导出的祈愿 JSON 链接</span>
              </div>
            </template>
            <div class="manual-row">
              <a-input-password
                v-model:value="manualUrl"
                class="manual-input"
                placeholder="粘贴 authkey 链接，或 imgheybox.max-c.com 的 JSON 导出链接"
                autocomplete="off"
                @press-enter="syncFromUrl"
              />
              <button
                type="button"
                class="primary-pill-btn"
                :disabled="syncing || !manualUrl.trim()"
                @click="syncFromUrl"
              >
                {{ syncing ? '同步中...' : '立即同步' }}
              </button>
            </div>
          </a-collapse-panel>
        </a-collapse>
      </section>

      <template v-if="selectedUid">
        <!-- LeiBox 玻璃滑块菜单提供卡池筛选及轻量工具动作。 -->
        <GlassTabMenu :options="poolMenuOptions" @change="handlePoolMenuChange" @action="handlePoolMenuAction" />

        <!-- 中文注释：顶部四池水位条直接展示全局摘要中的实时垫抽与角色保底状态。 -->
        <section class="pity-overview glass-panel" aria-label="卡池保底水位">
          <article v-for="pool in pityOverview" :key="pool.pool" class="pool-pity-card">
            <div class="pool-pity-heading">
              <strong>{{ pool.label }}</strong>
              <span v-if="pool.pool === 301" class="state-badge" :class="pool.guarantee.includes('必出捕获明光') ? 'is-radiance' : pool.guarantee.startsWith('大保底') ? 'is-warning' : 'is-safe'">{{ pool.guarantee }}</span>
            </div>
            <div class="pool-pity-track" :class="pityClass({ pulls_since_last: pool.currentPity, gacha_type: pool.pool })" :style="{ '--pity-width': `${pool.progress}%` }">
              <span class="pity-fill" />
              <strong>{{ pool.currentPity ?? '—' }}</strong><span>/ {{ pool.ceiling }} 抽</span>
            </div>
            <small>{{ pool.currentPity == null ? '暂无记录' : `还差 ${Math.max(pool.ceiling - pool.currentPity, 0)} 抽到硬保底` }}</small>
          </article>
        </section>

        <!-- 中文注释：默认保留紧凑水位视图，按需展开统计指标与图表。 -->
        <div class="analysis-toggle-wrap">
          <button type="button" class="analysis-toggle" :aria-expanded="showAnalysis" @click="showAnalysis = !showAnalysis">
            <span>{{ showAnalysis ? '收起详细分析' : '显示详细分析（指标 · 各池详情 · 出金分布）' }}</span>
            <span class="analysis-toggle-arrow" :class="{ expanded: showAnalysis }" aria-hidden="true">⌄</span>
          </button>
        </div>

        <template v-if="showAnalysis">
        <!-- 中文注释：六项核心指标始终采用全池摘要，避免切换筛选时总览口径跳变。 -->
        <section class="kpi-grid" aria-label="抽卡核心数据">
          <div class="glass-panel kpi-card is-blue">
            <span class="kpi-label">🎟️ 总抽数 · 原石估算</span>
            <strong class="kpi-value">{{ globalSummary.total || 0 }} 抽</strong>
            <small class="kpi-note">约 {{ formatNumber((Number(globalSummary.total) || 0) * 160) }} 原石</small>
          </div>
          <div class="glass-panel kpi-card is-gold">
            <span class="kpi-label">✨ 五星总数 · 出金率</span>
            <strong class="kpi-value">{{ globalSummary.five_count || 0 }} 金</strong>
            <small class="kpi-note">{{ percent(globalSummary.five_count, globalSummary.total) }} · 理论基础 0.6%</small>
          </div>
          <div class="glass-panel kpi-card is-pink">
            <span class="kpi-label">🎯 平均出金抽数</span>
            <strong class="kpi-value">{{ globalAverage ? `${globalAverage.toFixed(1)} 抽` : '—' }}</strong>
            <small class="kpi-note"><span :class="luckGradeClass(globalAverage)">{{ globalAverage ? luckGrade(globalAverage) : '暂无数据' }}</span> · 小于 15 抽为极早出金</small>
          </div>
          <div class="glass-panel kpi-card is-orange">
            <span class="kpi-label">🛡️ 角色池小保底不歪率</span>
            <strong class="kpi-value">{{ characterWinRate }}{{ characterWinRate === '—' ? '' : '%' }}</strong>
            <small class="kpi-note">不歪 {{ characterOutcomes.up }} 次 · 歪 {{ characterOutcomes.miss }} 次</small>
          </div>
          <div class="glass-panel kpi-card is-purple">
            <span class="kpi-label">💜 四星总数 · 出紫间隔</span>
            <strong class="kpi-value">{{ globalSummary.four_count || 0 }} 紫</strong>
            <small class="kpi-note">平均 {{ averageFourInterval ? `${averageFourInterval.toFixed(1)} 抽一紫` : '—' }}</small>
          </div>
          <div class="glass-panel kpi-card is-record">
            <span class="kpi-label">📌 最狗托 / 最非记录</span>
            <strong class="kpi-value record-value">{{ luckExtremes.early?.name || '—' }} · {{ luckExtremes.early ? `${luckExtremes.early.pulls} 抽` : '—' }}</strong>
            <small class="kpi-note">最非 {{ luckExtremes.late?.name || '—' }} · {{ luckExtremes.late ? `${luckExtremes.late.pulls} 抽` : '—' }}</small>
          </div>
        </section>

        <!-- 中文注释：抽卡统计明细与出金分布并列，支持快速比较各池表现。 -->
        <section class="bento-overview">
          <section class="glass-panel pool-analysis-card" aria-label="各卡池抽卡详情统计">
            <div class="analysis-heading">
              <div><strong>各池抽卡详情</strong><small>实测概率与保底状态</small></div>
              <span class="analysis-total">{{ globalSummary.total || 0 }} 抽</span>
            </div>
            <div class="pool-table-scroll">
              <table class="pool-analysis-table">
                <thead><tr><th>卡池</th><th>总抽 / 五星</th><th>平均出金</th><th>当前垫抽</th><th>保底状态</th><th>歪率 / 连续记录</th><th>五星率</th></tr></thead>
                <tbody>
                  <tr v-for="pool in poolAnalysis" :key="pool.pool">
                    <th scope="row">{{ pool.label }}</th>
                    <td>{{ pool.total }} 抽 / {{ pool.fiveCount }} 金</td>
                    <td>{{ pool.average ? `${pool.average.toFixed(1)} 抽` : '—' }}</td>
                    <td>{{ pool.currentPity == null ? '—' : `${pool.currentPity} / ${pool.ceiling}` }}</td>
                    <td><span v-if="pool.pool === 301" class="state-badge" :class="pool.guarantee.includes('必出捕获明光') ? 'is-radiance' : pool.guarantee.startsWith('大保底') ? 'is-warning' : 'is-safe'">{{ pool.guarantee }}</span><span v-else>{{ pool.guarantee }}</span></td>
                    <td>{{ pool.outcomeSummary }}</td>
                    <td>{{ percent(pool.fiveCount, pool.total) }} <small>基础 0.6%</small></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p class="table-footnote">歪率按可识别的常驻五星统计；各池五星率为历史实测值，受保底与定轨影响。</p>
          </section>

          <section class="glass-panel luck-card">
            <div class="luck-heading">
              <div class="luck-title-group">
                <strong>📊 出金分布</strong>
                <span v-if="luckStats.total" class="luck-sub">共 {{ luckStats.total }} 金 · 平均 {{ luckStats.average.toFixed(1) }} 抽/金</span>
                <span v-else class="luck-sub">{{ statsLoading ? '统计加载中...' : '暂无五星数据' }}</span>
              </div>
              <em v-if="luckStats.total" :class="luckGradeClass(luckStats.average)">{{ luckGrade(luckStats.average) }}</em>
            </div>
            <div class="luck-legend"><span><i class="legend-dot dog" />狗托 ≤50</span><span><i class="legend-dot normal" />正常 51–70</span><span><i class="legend-dot non" />非 &gt;70</span></div>
            <a-spin :spinning="statsLoading">
              <div v-if="luckStats.total" class="luck-chart-shell">
                <div ref="luckChartRef" class="luck-chart" :style="{ height: `${luckChartHeight}px` }" role="img" :aria-label="`UID ${selectedUid} 各卡池五星狗托、正常与非分布`" />
              </div>
              <div v-else-if="!statsLoading" class="luck-empty">暂无五星出金记录</div>
            </a-spin>
          </section>
        </section>
        </template>

        <!-- 祈愿记录时间线网格 -->
        <a-spin :spinning="summaryLoading || fourStarsLoading">
          <div v-if="wishRows.length" class="records-toolbar" aria-label="祈愿记录视图">
            <span>记录视图</span>
            <div class="view-switch" role="group" aria-label="切换记录视图">
              <button type="button" :class="{ active: viewMode === 'timeline' }" :aria-pressed="viewMode === 'timeline'" @click="viewMode = 'timeline'">时间线</button>
              <button type="button" :class="{ active: viewMode === 'grid' }" :aria-pressed="viewMode === 'grid'" @click="viewMode = 'grid'">卡片网格</button>
            </div>
          </div>
          <section v-if="wishRows.length" class="wish-list" :class="{ 'is-grid': viewMode === 'grid' }" aria-label="待出金、五星与四星祈愿记录">
            <template v-for="row in wishRows" :key="row.gacha_id">
              <div v-if="row.showYear" class="year-divider">
                <span>🌸 {{ yearOf(row.time) }} 年</span>
              </div>

              <article class="wish-entry glass-panel" :class="row.pending ? 'is-pending' : `is-${luckBandKey(row.pulls_since_last)}`">
                <div class="record-heading">
                  <div class="five-portrait" :class="{ pending: row.pending }" :title="row.pending ? row.name : `${row.name} · ${row.pool_name}`">
                    <!-- 中文注释：待出金保留状态字样，五星物品优先使用望月缓存头像。 -->
                    <span v-if="row.pending">待</span>
                    <MoongazerIcon v-else-if="moongazerPath" class="wish-icon" :name="moongazerIcon(row)" :path="moongazerPath" :alt="row.name" />
                    <span v-else>{{ row.name?.slice(0, 1) }}</span>
                  </div>
                  <div class="record-title"><strong :title="row.name">{{ row.name }}</strong><span>{{ row.pool_name || poolLabel(row.gacha_type) }}</span></div>
                  <span v-if="row.bannerOutcome" class="outcome-badge" :class="row.bannerOutcomeClass">{{ row.bannerOutcome }}</span>
                </div>

                <div class="pity-track" :class="[pityClass(row), { pending: row.pending }]" :style="{ '--pity-width': pityWidth(row) }">
                  <span class="pity-fill" />
                  <div class="pity-left"><strong>{{ row.pulls_since_last }}</strong><em> / {{ pityCeiling(row.gacha_type) }} 抽</em></div>
                  <span v-if="!row.pending" class="luck-tag" :class="`luck-tag-${luckBandKey(row.pulls_since_last)}`">{{ luckGrade(row.pulls_since_last) }}<i v-if="Number(row.pulls_since_last) < 15"> · 极早</i></span>
                  <small v-else>当前垫抽</small>
                </div>

                <time class="wish-date" :title="formatDate(row.time)">{{ formatDate(row.time) }}</time>

                <div class="four-star-strip">
                  <div
                    v-for="item in row.fourStars"
                    :key="`${row.gacha_id}-${item.key}`"
                    class="four-portrait"
                    :title="`${item.name} × ${item.count}`"
                  >
                    <!-- 同一轮四星记录聚合后继续显示数量角标和本地缓存图片。 -->
                    <MoongazerIcon
                      v-if="moongazerPath"
                      class="wish-icon"
                      :name="moongazerIcon(item)"
                      :path="moongazerPath"
                      :alt="item.name"
                    />
                    <span v-else>{{ item.name?.slice(0, 1) }}</span>
                    <b v-if="item.count > 1">{{ item.count }}</b>
                  </div>
                  <span v-if="!row.fourStars.length" class="no-four-star">本轮暂无四星</span>
                </div>
              </article>
            </template>
          </section>

          <section v-else class="empty-state glass-panel">
            <div class="empty-icon">✨</div>
            <h2>{{ accounts.length ? '当前卡池没有五星记录' : '还没有祈愿记录' }}</h2>
            <p>{{ accounts.length ? '切换其他卡池查看，或点击右上角同步最新记录。' : '同步本机缓存，或展开上方「手动链接同步」。' }}</p>
          </section>
        </a-spin>
      </template>

      <section v-else class="empty-state glass-panel">
        <div class="empty-icon">🌠</div>
        <h2>还没有祈愿记录</h2>
        <p>即使没有安装原神，已经保存到 archive.db 的 UID 也会在这里显示。</p>
      </section>
    </div>

    <!-- 米游社直连同步弹窗：账户凭据只由服务端使用，页面仅展示可用状态与角色。 -->
    <a-modal v-model:open="mysSyncOpen" title="米游社账户同步" width="min(760px, 96vw)" :footer="null" destroy-on-close>
      <div class="mys-sync-toolbar">
        <a-button type="primary" :disabled="!validMysRoleCount || mysSyncing" :loading="batchSyncing" @click="syncAllMysRoles">同步全部有效角色</a-button>
        <a-button :loading="mysAccountsLoading" :disabled="mysSyncing" @click="loadMysAccounts">刷新账户列表</a-button>
      </div>
      <a-spin :spinning="mysAccountsLoading">
        <a-empty v-if="!mysAccounts.length && !mysAccountsLoading" description="暂无米游社账户">
          <a-button type="primary" @click="goMysAccounts">前往账户管理</a-button>
        </a-empty>
        <div v-else class="mys-account-list">
          <article v-for="account in mysAccounts" :key="account.id" class="mys-account-card" :class="{ unavailable: !isMysAccountAvailable(account) }">
            <div class="mys-account-heading">
              <div><strong>{{ account.name || '米游社账户' }}</strong><span>账户 UID {{ account.uidMasked || '-' }}</span></div>
              <a-tag :color="isMysAccountAvailable(account) ? 'green' : 'default'">{{ isMysAccountAvailable(account) ? '可直连同步' : '暂不可用' }}</a-tag>
            </div>
            <template v-if="isMysAccountAvailable(account)">
              <div v-if="account.roles?.length" class="mys-role-list">
                <div v-for="role in account.roles" :key="`${account.id}-${role.uid}-${role.region}`" class="mys-role-row">
                  <span><strong>{{ role.nickname || '未命名角色' }}</strong><small>UID {{ role.uid }} · {{ role.regionName || role.region }}</small></span>
                  <a-button type="primary" size="small" :loading="roleSyncingKey === `${account.id}:${role.uid}`" :disabled="mysSyncing" @click="syncMysRole(account, role)">同步</a-button>
                </div>
              </div>
              <div v-else class="mys-no-roles">
                <span>该 SK 账户暂无原神角色缓存，请刷新角色列表。</span>
                <a-button size="small" :loading="roleRefreshing[account.id]" :disabled="mysSyncing" @click="refreshMysRoles(account)">刷新角色</a-button>
              </div>
            </template>
            <div v-else class="mys-unavailable-note">
              <span>{{ mysUnavailableReason(account) }}</span>
              <a-button size="small" @click="goMysAccounts">前往账户管理</a-button>
            </div>
          </article>
        </div>
      </a-spin>
      <a-alert v-if="mysSyncReport" class="mys-sync-report" :type="mysSyncReport.type" show-icon :message="mysSyncReport.title" :description="mysSyncReport.message" />
    </a-modal>
  </main>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import dayjs from 'dayjs'
import { CloudSyncOutlined } from '@ant-design/icons-vue'
import { BarChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { init, use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { apiMethods } from '../utils/api'
import { useTheme } from '@/composables/useTheme'
import GlassTabMenu from '../components/leibox/glass-tab-menu/GlassTabMenu.vue'
import AiImageGeneration from '../components/leibox/ai-generating/AiImageGeneration.vue'
import MoongazerIcon from './moongazer/MoongazerIcon.vue'
import { useMoongazerIconDirectory } from './moongazer/client'
import { ITEM_IDS, itemOf } from './moongazer/upstream/domain/wishes'
import { lookup } from './moongazer/upstream/domain/names'

use([BarChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

const router = useRouter()
// 图表配色订阅全局主题，切换主题时保留当前统计数据。
const { isDark } = useTheme()

const poolOptions = [
  { value: 0, label: '全部' },
  { value: 301, label: '角色' },
  { value: 302, label: '武器' },
  { value: 200, label: '常驻' },
  { value: 100, label: '新手' },
  { value: 500, label: '集录' }
]

const luckBands = [
  { key: 'dog', name: '狗托 ≤50', shortName: '狗托', color: '#3ea876' },
  { key: 'normal', name: '正常 51–70', shortName: '正常', color: '#e8a230' },
  { key: 'non', name: '非 >70', shortName: '非', color: '#eb5757' }
]

// 中文注释：常驻五星名单仅用于识别角色池歪卡和武器池常驻武器。
const standardCharacters = new Set(['琴', '迪卢克', '莫娜', '七七', '刻晴', '提纳里', '迪希雅', '梦见月瑞希'])
const standardWeapons = new Set(['阿莫斯之弓', '天空之翼', '四风原典', '天空之卷', '和璞鸢', '天空之脊', '狼的末路', '天空之傲', '风鹰剑', '天空之刃'])

// 望月名称索引供旧归档缺少物品 ID 时精确回退查找。
const moongazerItemsByName = new Map()
for (const itemId of ITEM_IDS) {
  const item = itemOf(itemId)
  if (!item) continue
  const name = String(lookup(item.kind, item.key).name || '').trim()
  if (!name) continue
  const matches = moongazerItemsByName.get(name) || []
  matches.push(item)
  moongazerItemsByName.set(name, matches)
}

// 图标只在望月目录已经保存后加载，避免页面自行扫描数据库。
const moongazerPath = useMoongazerIconDirectory()
let luckChartInstance
let luckChartResizeObserver
let luckChartCompact
const accounts = ref([])
const selectedUid = ref()
const selectedPool = ref(0)
// 中文注释：默认以桌面多列卡片网格呈现更多五星详情。
const viewMode = ref('grid')
// 中文注释：详细统计默认收起，避免首屏信息过载。
const showAnalysis = ref(false)
const manualUrl = ref('')
const manualPanels = ref([])
const luckChartRef = ref()
const syncing = ref(false)
const accountsLoading = ref(false)
const summaryLoading = ref(false)
const fourStarsLoading = ref(false)
const statsLoading = ref(false)
const summary = ref({ five_stars: [], pools: [] })
const statsSummary = ref({ five_stars: [] })
const fourStarRecords = ref([])
const notice = reactive({ type: 'info', title: '', message: '' })
const mysSyncOpen = ref(false)
const mysAccounts = ref([])
const mysAccountsLoading = ref(false)
const mysSyncing = ref(false)
const batchSyncing = ref(false)
const roleSyncingKey = ref('')
const roleRefreshing = reactive({})
const mysSyncReport = ref(null)
const validMysRoleCount = computed(() => mysAccounts.value.filter(isMysAccountAvailable).reduce((count, account) => count + (account.roles?.length || 0), 0))

const accountOptions = computed(() => accounts.value.map(account => ({
  value: account.uid,
  label: `${account.uid} · ${account.total} 抽`
})))
// 中文注释：LeiBox 导航统一承载卡池数量、导入入口与布局切换动作。
const poolMenuOptions = computed(() => ({
  tabs: poolOptions.map(pool => ({
    value: String(pool.value),
    label: pool.label,
    count: pool.value === 0 ? Number(summary.value.total) || 0 : poolTotal(pool.value)
  })),
  activeValue: String(selectedPool.value),
  actions: [
    { value: 'import', label: '链接导入' },
    { value: 'view', label: viewMode.value === 'timeline' ? '卡片视图' : '时间线' }
  ]
}))
const currentAccount = computed(() => accounts.value.find(account => account.uid === selectedUid.value))
// 中文注释：切池时根摘要会随筛选变化，优先采用全池统计请求，缺少时再汇总各池数字。
const globalSummary = computed(() => {
  const pools = summary.value.pools || []
  const totals = pools.reduce((result, pool) => ({
    total: result.total + (Number(pool.total) || 0),
    five_count: result.five_count + (Number(pool.five_count) || 0),
    four_count: result.four_count + (Number(pool.four_count) || 0)
  }), { total: 0, five_count: 0, four_count: 0 })
  return {
    total: Number(statsSummary.value.total ?? (selectedPool.value === 0 ? summary.value.total : totals.total)) || 0,
    five_count: Number(statsSummary.value.five_count ?? (selectedPool.value === 0 ? summary.value.five_count : totals.five_count)) || 0,
    four_count: Number(statsSummary.value.four_count ?? (selectedPool.value === 0 ? summary.value.four_count : totals.four_count)) || 0
  }
})
// 中文注释：角色池保底继承最近一金是否为常驻角色，统计歪卡与限定角色连续记录。
const characterOutcomes = computed(() => {
  const fives = (statsSummary.value.five_stars || []).filter(item => [301, 400].includes(Number(item.gacha_type) || Number(item.pool)))
  // 中文注释：合并角色活动祈愿后按时间正序重放状态，兼容接口返回顺序变化。
  const chronologicalFives = [...fives].sort((left, right) => {
    const timeCompare = String(left.time || '').localeCompare(String(right.time || ''))
    return timeCompare || decimalIDCompare(left.gacha_id, right.gacha_id)
  })
  let up = 0
  let miss = 0
  let latestOutcome = ''
  let streak = 0
  let streakType = ''
  let isGuaranteed = false
  let radianceLosses = 0
  const entryMap = new Map()
  chronologicalFives.forEach(item => {
    const isStandard = standardCharacters.has(String(item.name || '').trim()) && String(item.item_type || '').includes('角色')
    const postRadiance = String(item.time || '') >= '2024-08-28'
    let bannerOutcome
    let bannerOutcomeClass
    if (isGuaranteed) {
      bannerOutcome = '大保底'
      bannerOutcomeClass = 'is-guaranteed'
      isGuaranteed = false
    } else if (isStandard) {
      bannerOutcome = '歪'
      bannerOutcomeClass = 'is-miss'
      isGuaranteed = true
      if (postRadiance) radianceLosses = Math.min(radianceLosses + 1, 3)
    } else if (postRadiance && radianceLosses >= 3) {
      bannerOutcome = '捕获明光'
      bannerOutcomeClass = 'is-radiance'
      radianceLosses = 0
    } else {
      bannerOutcome = '不歪'
      bannerOutcomeClass = 'is-up'
      if (postRadiance) radianceLosses = Math.max(radianceLosses - 1, 0)
    }
    entryMap.set(String(item.gacha_id), { bannerOutcome, bannerOutcomeClass })
    const outcome = isStandard ? 'miss' : 'up'
    if (isStandard) miss += 1
    else up += 1
    latestOutcome = outcome
    if (streakType === outcome) streak += 1
    else { streakType = outcome; streak = 1 }
  })
  const latest = chronologicalFives[chronologicalFives.length - 1]
  const latestIsStandard = latest && standardCharacters.has(String(latest.name || '').trim()) && String(latest.item_type || '').includes('角色')
  return { up, miss, total: up + miss, latestIsStandard: Boolean(latestIsStandard), isGuaranteed, latestOutcome, streak, streakType, radianceLosses, entryMap }
})
const characterWinRate = computed(() => characterOutcomes.value.total ? (characterOutcomes.value.up / characterOutcomes.value.total * 100).toFixed(1) : '—')
const globalAverage = computed(() => luckStats.value.average)
const averageFourInterval = computed(() => globalSummary.value.four_count ? globalSummary.value.total / globalSummary.value.four_count : 0)
// 中文注释：固定四个重点卡池的水位与角色池当前必 UP 状态。
const pityOverview = computed(() => [301, 302, 200, 500].map(pool => {
  const item = (summary.value.pools || []).find(entry => Number(entry.pool) === pool)
  const ceiling = pool === 302 ? 80 : 90
  const currentPity = item?.current_pity == null ? null : Number(item.current_pity) || 0
  const outcomes = characterOutcomes.value
  const guarantee = pool !== 301 ? '' : outcomes.isGuaranteed ? `大保底必UP${outcomes.radianceLosses ? ` · 明光蓄力 ${outcomes.radianceLosses}/3` : ''}` : outcomes.radianceLosses >= 3 ? '必出捕获明光' : outcomes.radianceLosses ? `小保底 · 明光 ${outcomes.radianceLosses}/3` : '小保底'
  return { pool, label: poolLabel(pool), currentPity, ceiling, progress: currentPity == null ? 0 : Math.min(currentPity / ceiling * 100, 100), guarantee }
}))
// 中文注释：对比表按池汇总出金抽数、歪率和最新连续记录。
const poolAnalysis = computed(() => (summary.value.pools || []).filter(item => [301, 302, 200, 100, 500].includes(Number(item.pool))).map(item => {
  const pool = Number(item.pool)
  const fives = (statsSummary.value.five_stars || []).filter(five => normalizedPool(five.gacha_type) === pool)
  const outcomes = poolOutcomes(fives, pool)
  const ceiling = pityCeiling(pool)
  const currentPity = item.current_pity == null ? null : Number(item.current_pity) || 0
  return {
    pool, label: poolLabel(pool), total: Number(item.total) || 0, fiveCount: Number(item.five_count) || fives.length,
    average: Number(item.average_five_interval) || (fives.length ? fives.reduce((sum, five) => sum + (Number(five.pulls_since_last) || 0), 0) / fives.length : 0),
    currentPity, ceiling, guarantee: pool === 301 ? (characterOutcomes.value.isGuaranteed ? `大保底必UP${characterOutcomes.value.radianceLosses ? ` · 明光蓄力 ${characterOutcomes.value.radianceLosses}/3` : ''}` : characterOutcomes.value.radianceLosses >= 3 ? '必出捕获明光' : characterOutcomes.value.radianceLosses ? `小保底 · 明光 ${characterOutcomes.value.radianceLosses}/3` : '小保底') : pool === 100 ? '新手池' : `${currentPity ?? 0} / ${ceiling}`,
    outcomeSummary: outcomes.total ? `${outcomes.missRate.toFixed(1)}% 歪 · 连不歪 ${outcomes.maxUpStreak} / 连歪 ${outcomes.maxMissStreak}` : '暂无记录'
  }
}))
// 中文注释：极值使用全池五星间隔，严格取最少抽和最多抽的记录。
const luckExtremes = computed(() => {
  const rows = (statsSummary.value.five_stars || []).map(item => ({ name: item.name, pulls: Number(item.pulls_since_last) || 0 })).filter(item => item.name)
  return { early: rows.length ? rows.reduce((best, item) => item.pulls < best.pulls ? item : best) : null, late: rows.length ? rows.reduce((best, item) => item.pulls > best.pulls ? item : best) : null }
})
const luckStats = computed(() => {
  const grouped = new Map()
  const fiveStars = statsSummary.value.five_stars || []
  fiveStars.forEach(item => {
    const pool = normalizedPool(item.gacha_type)
    const pulls = Math.max(Number(item.pulls_since_last) || 0, 0)
    if (!grouped.has(pool)) {
      grouped.set(pool, {
        pool,
        poolName: poolLabel(pool),
        total: 0,
        pullTotal: 0,
        counts: { dog: 0, normal: 0, non: 0 }
      })
    }
    const row = grouped.get(pool)
    row.total += 1
    row.pullTotal += pulls
    row.counts[luckBandKey(pulls)] += 1
  })

  const rows = poolOptions
    .filter(option => option.value !== 0 && grouped.has(option.value))
    .map(option => {
      const row = grouped.get(option.value)
      return { ...row, average: row.pullTotal / row.total }
    })
  const total = rows.reduce((sum, row) => sum + row.total, 0)
  const pullTotal = rows.reduce((sum, row) => sum + row.pullTotal, 0)
  return { rows, total, average: total ? pullTotal / total : 0 }
})
const luckChartHeight = computed(() => Math.max(156, luckStats.value.rows.length * 56 + 68))
const wishRows = computed(() => {
  const fives = summary.value.five_stars || []
  const byPool = new Map()
  fives.forEach(item => {
    const pool = normalizedPool(item.gacha_type)
    if (!byPool.has(pool)) byPool.set(pool, [])
    byPool.get(pool).push(item)
  })

  const rows = fives.map(five => {
    const pool = normalizedPool(five.gacha_type)
    const poolFives = byPool.get(pool) || []
    const index = poolFives.findIndex(item => item.gacha_id === five.gacha_id)
    const olderFive = index >= 0 ? poolFives[index + 1] : undefined
    const intervalFourStars = fourStarRecords.value.filter(item => {
      if (normalizedPool(item.gacha_type) !== pool) return false
      if (decimalIDCompare(item.gacha_id, five.gacha_id) >= 0) return false
      return !olderFive || decimalIDCompare(item.gacha_id, olderFive.gacha_id) > 0
    })
    const banner = bannerOutcome(five, olderFive)
    return { ...five, ...banner, fourStars: aggregateFourStars(intervalFourStars) }
  })

  const poolSummaries = selectedPool.value === 0
    ? (summary.value.pools || [])
    : [{
        pool: selectedPool.value,
        pool_name: poolLabel(selectedPool.value),
        total: summary.value.total,
        current_pity: summary.value.current_pity,
        last_time: summary.value.last_time
      }]
  poolSummaries.filter(item => Number(item.total) > 0).forEach(item => {
    const pool = Number(item.pool)
    const newestFive = (byPool.get(pool) || [])[0]
    const pendingFourStars = fourStarRecords.value.filter(record => {
      if (normalizedPool(record.gacha_type) !== pool) return false
      return !newestFive || decimalIDCompare(record.gacha_id, newestFive.gacha_id) > 0
    })
    rows.push({
      pending: true,
      gacha_id: `pending-${pool}`,
      gacha_type: pool,
      pool,
      pool_name: item.pool_name || poolLabel(pool),
      name: `待出金 · ${poolLabel(pool)}`,
      time: item.last_time || pendingFourStars[0]?.time || newestFive?.time,
      pulls_since_last: Number(item.current_pity) || 0,
      fourStars: aggregateFourStars(pendingFourStars)
    })
  })

  rows.sort((left, right) => {
    const leftTime = formatDate(left.time)
    const rightTime = formatDate(right.time)
    if (leftTime !== rightTime) return leftTime > rightTime ? -1 : 1
    if (left.pending !== right.pending) return left.pending ? -1 : 1
    return decimalIDCompare(right.gacha_id, left.gacha_id)
  })

  return rows.map((row, index) => ({
    ...row,
    showYear: index === 0 || yearOf(row.time) !== yearOf(rows[index - 1].time)
  }))
})

watch(showAnalysis, async visible => {
  if (!visible) {
    disposeLuckChart()
    return
  }
  await nextTick()
  if (luckStats.value.total) renderLuckChart()
})

watch(luckStats, async () => {
  if (!showAnalysis.value) return
  if (!luckStats.value.total) {
    disposeLuckChart()
    return
  }
  renderLuckChart()
}, { deep: true })

onMounted(loadAccounts)
onBeforeUnmount(disposeLuckChart)

// 已展开的统计图立即更新颜色，折叠的图表在下次展开时读取当前主题。
watch(isDark, () => {
  if (luckChartInstance) renderLuckChart()
})

function goHome() {
  router.push('/')
}

// 打开弹窗即从账户中心读取最新凭据状态与角色缓存。
async function openMysSync() {
  mysSyncOpen.value = true
  mysSyncReport.value = null
  await loadMysAccounts()
}

// credentialStatus 由账户中心后端统一计算；国际服即使凭据就绪也不支持祈愿直连。
function isMysAccountAvailable(account) {
  return account?.platform !== 'os' && account?.credentialStatus === 'ready'
}

// 将平台与凭据状态解释为明确的账户管理引导。
function mysUnavailableReason(account) {
  if (account?.platform === 'os') return '国际服 HoYoLAB 暂不支持直连同步。'
  return account?.credentialStatus === 'cookie_only'
    ? '仅保存 CK，缺少 SK，请前往账户管理扫码补充。'
    : '账户凭据不可用或缺少 SK，请前往账户管理重新登录补充。'
}

// 拉取账户列表时保留服务端返回的角色缓存和 credentialStatus。
async function loadMysAccounts() {
  mysAccountsLoading.value = true
  try {
    const response = await apiMethods.getMysAccounts()
    mysAccounts.value = response?.accounts || []
  } catch (error) {
    showError('读取米游社账户失败', error)
  } finally {
    mysAccountsLoading.value = false
  }
}

// 角色为空时按约定刷新账户角色，并将返回结果合并回弹窗列表。
async function refreshMysRoles(account) {
  roleRefreshing[account.id] = true
  try {
    const response = await apiMethods.refreshMysAccountRoles(account.id)
    account.roles = response?.roles || []
    account.rolesError = ''
    mysSyncReport.value = { type: 'success', title: '角色列表已刷新', message: `已读取 ${account.name || '账户'} 的 ${account.roles.length} 个原神角色。` }
  } catch (error) {
    showError('刷新角色失败', error)
  } finally {
    roleRefreshing[account.id] = false
  }
}

// 单角色同步后刷新祈愿 UID，并优先选中新出现的角色 UID。
async function syncMysRole(account, role) {
  roleSyncingKey.value = `${account.id}:${role.uid}`
  mysSyncing.value = true
  try {
    const response = await apiMethods.syncGacha({ source: 'mys', account_id: account.id, uid: role.uid, region: role.region })
    const result = response?.data || response || {}
    const added = Number(result.added) || 0
    mysSyncReport.value = { type: result.partial ? 'warning' : 'success', title: result.partial ? '同步部分完成' : '同步完成', message: `UID ${role.uid}（${role.nickname || '未命名角色'}）新增 ${added} 条，当前共 ${Number(result.total) || 0} 条。${result.message ? ` ${result.message}` : ''}` }
    await loadAccounts(accounts.value.some(item => item.uid === role.uid) ? selectedUid.value : role.uid)
  } catch (error) {
    showError('米游社直连同步失败', error)
  } finally {
    roleSyncingKey.value = ''
    mysSyncing.value = false
  }
}

// 批量结果逐 UID 展开成功/失败原因，随后刷新 UID 与当前页面统计。
async function syncAllMysRoles() {
  if (!validMysRoleCount.value || mysSyncing.value) return
  batchSyncing.value = true
  mysSyncing.value = true
  try {
    const response = await apiMethods.syncMysAllGacha()
    const result = response?.data || response || {}
    const items = result.items || []
    const details = items.map(item => `${item.uid}: ${item.success ? `成功，新增 ${Number(item.added) || 0} 条${item.partial ? '（部分完成）' : ''}` : `失败${item.error_code ? `（${item.error_code}）` : ''}：${item.message || '未知原因'}`}`).join('；')
    const failed = Number(result.failed_count) || 0
    mysSyncReport.value = { type: failed ? 'warning' : 'success', title: '批量同步完成', message: `共 ${Number(result.total_targets) || items.length} 个角色，成功 ${Number(result.success_count) || 0} 个，失败 ${failed} 个，新增 ${Number(result.added) || 0} 条。${details ? ` 明细：${details}` : ''}` }
    const newUid = items.find(item => item.success && Number(item.added) > 0)?.uid
    await loadAccounts(newUid && !accounts.value.some(item => item.uid === selectedUid.value) ? newUid : selectedUid.value)
  } catch (error) {
    showError('批量直连同步失败', error)
  } finally {
    batchSyncing.value = false
    mysSyncing.value = false
  }
}

// 账户管理页是路由中已存在的 /MysAccounts。
function goMysAccounts() {
  mysSyncOpen.value = false
  router.push('/MysAccounts')
}

async function loadAccounts(preferredUid) {
  accountsLoading.value = true
  try {
    const previousUid = selectedUid.value
    const response = await apiMethods.getGachaAccounts()
    accounts.value = response.data || []
    const target = preferredUid || selectedUid.value
    selectedUid.value = accounts.value.some(item => item.uid === target) ? target : accounts.value[0]?.uid
    if (previousUid !== selectedUid.value) statsSummary.value = { five_stars: [] }
    if (selectedUid.value) await refreshData(true)
  } catch (error) {
    showError('读取账号失败', error)
  } finally {
    accountsLoading.value = false
  }
}

async function syncFromLocal() {
  await runSync({ source: 'local' })
}

async function syncFromUrl() {
  const url = manualUrl.value.trim()
  if (!url) return
  manualUrl.value = ''
  await runSync({ source: 'url', url })
}

async function runSync(payload) {
  syncing.value = true
  notice.type = 'info'
  notice.title = payload.source === 'local' ? '正在读取本机缓存' : '正在同步祈愿记录'
  notice.message = '首次同步记录较多时可能需要几分钟。'
  try {
    const response = await apiMethods.syncGacha(payload)
    const result = response.data
    notice.type = result.partial ? 'warning' : 'success'
    notice.title = result.partial ? '同步部分完成' : '同步完成'
    notice.message = `UID ${result.uid} 新增 ${result.added} 条，当前共 ${result.total} 条。`
    await loadAccounts(result.uid)
  } catch (error) {
    manualPanels.value = ['manual']
    if (payload.source === 'local' && isLocalSourceUnavailable(error)) {
      await loadAccounts(selectedUid.value)
      if (accounts.value.length) {
        const errorPayload = error?.response?.data || error
        notice.type = 'warning'
        notice.title = '未检测到原神客户端，已显示本地记录'
        notice.message = `${errorPayload?.error || '本次无法更新游戏缓存。'} 已保存的记录不受影响。`
      } else {
        showError('无法读取本机记录', error)
      }
    } else {
      showError('同步失败', error)
    }
  } finally {
    syncing.value = false
  }
}

async function refreshData(includeStats = false) {
  if (includeStats) statsLoading.value = true
  try {
    const jobs = [loadSummary(includeStats && selectedPool.value === 0), loadAllFourStars()]
    if (includeStats && selectedPool.value !== 0) jobs.push(loadStatsSummary())
    await Promise.all(jobs)
  } finally {
    if (includeStats) statsLoading.value = false
  }
}

async function loadSummary(updateStats = false) {
  if (!selectedUid.value) return
  summaryLoading.value = true
  try {
    const response = await apiMethods.getGachaSummary({ uid: selectedUid.value, pool: selectedPool.value })
    summary.value = response.data || { five_stars: [], pools: [] }
    if (updateStats) statsSummary.value = summary.value
  } catch (error) {
    showError('记录加载失败', error)
  } finally {
    summaryLoading.value = false
  }
}

async function loadStatsSummary() {
  if (!selectedUid.value) return
  const uid = selectedUid.value
  try {
    const response = await apiMethods.getGachaSummary({ uid, pool: 0 })
    if (selectedUid.value !== uid) return
    statsSummary.value = response.data || { five_stars: [] }
  } catch (error) {
    if (selectedUid.value !== uid) return
    statsSummary.value = { five_stars: [] }
    showError('出金分布加载失败', error)
  }
}

async function loadAllFourStars() {
  if (!selectedUid.value) return
  fourStarsLoading.value = true
  try {
    const first = await apiMethods.getGachaRecords({
      uid: selectedUid.value,
      pool: selectedPool.value,
      rank: 4,
      page: 1,
      page_size: 100
    })
    const data = first.data || { list: [], total: 0 }
    const records = [...(data.list || [])]
    const pages = Math.ceil((data.total || 0) / 100)
    for (let page = 2; page <= pages; page += 1) {
      const response = await apiMethods.getGachaRecords({
        uid: selectedUid.value,
        pool: selectedPool.value,
        rank: 4,
        page,
        page_size: 100
      })
      records.push(...(response.data?.list || []))
    }
    fourStarRecords.value = records
  } catch (error) {
    showError('四星记录加载失败', error)
  } finally {
    fourStarsLoading.value = false
  }
}

function aggregateFourStars(records) {
  const grouped = new Map()
  records.forEach(item => {
    const key = `${item.item_type || ''}:${item.name || ''}`
    const existing = grouped.get(key)
    if (existing) {
      existing.count += Math.max(Number(item.count) || 1, 1)
    } else {
      grouped.set(key, { ...item, key, count: Math.max(Number(item.count) || 1, 1) })
    }
  })
  return [...grouped.values()]
}

function handleUidChange() {
  statsSummary.value = { five_stars: [] }
  refreshData(true)
}

function selectPool(pool) {
  selectedPool.value = pool
  refreshData()
}

// 中文注释：LeiBox 导航事件复用原有卡池刷新流程并控制轻量页面动作。
function handlePoolMenuChange(value) {
  selectPool(Number(value))
}

function handlePoolMenuAction(value) {
  if (value === 'import') manualPanels.value = ['manual']
  if (value === 'view') viewMode.value = viewMode.value === 'timeline' ? 'grid' : 'timeline'
}

function poolTotal(pool) {
  return summary.value.pools?.find(item => item.pool === pool)?.total ?? 0
}

function poolLabel(pool) {
  return poolOptions.find(item => item.value === Number(pool))?.label || `类型 ${pool}`
}

function normalizedPool(pool) {
  return Number(pool) === 400 ? 301 : Number(pool)
}

// 中文注释：运气等级统一为狗托、正常、非，狗托区间包含 1 至 50 抽。
function luckBandKey(pulls) {
  if (Number(pulls) <= 50) return 'dog'
  if (Number(pulls) <= 70) return 'normal'
  return 'non'
}

// 中文注释：根据池别、物品类别与更早的一金判断歪卡和大保底提示。
function bannerOutcome(item, olderFive) {
  const pool = normalizedPool(item.gacha_type ?? item.pool)
  const name = String(item.name || '').trim()
  const kind = String(item.item_type || '')
  const isStandardCharacter = kind.includes('角色') && standardCharacters.has(name)
  const isStandardWeapon = kind.includes('武器') && standardWeapons.has(name)
  if (pool === 301) {
    const mapped = characterOutcomes.value.entryMap.get(String(item.gacha_id))
    if (mapped) return mapped
    if (isStandardCharacter) return { bannerOutcome: '歪', bannerOutcomeClass: 'is-miss' }
    const olderIsStandard = olderFive && String(olderFive.item_type || '').includes('角色') && standardCharacters.has(String(olderFive.name || '').trim())
    return olderIsStandard ? { bannerOutcome: '大保底', bannerOutcomeClass: 'is-guaranteed' } : { bannerOutcome: '不歪', bannerOutcomeClass: 'is-up' }
  }
  if (pool === 302) return isStandardWeapon ? { bannerOutcome: '歪', bannerOutcomeClass: 'is-miss' } : { bannerOutcome: '限定', bannerOutcomeClass: 'is-up' }
  if (pool === 200) return { bannerOutcome: '常驻', bannerOutcomeClass: 'is-pool' }
  if (pool === 100) return { bannerOutcome: '新手', bannerOutcomeClass: 'is-pool' }
  if (pool === 500) return { bannerOutcome: '集录', bannerOutcomeClass: 'is-pool' }
  return { bannerOutcome: '', bannerOutcomeClass: '' }
}

// 中文注释：按池类型计算能识别的歪卡比例与最新连续歪/不歪记录。
function poolOutcomes(fives, pool) {
  let up = 0
  let miss = 0
  let streak = 0
  let streakType = ''
  let maxUpStreak = 0
  let maxMissStreak = 0
  ;[...fives].reverse().forEach(item => {
    const name = String(item.name || '').trim()
    const kind = String(item.item_type || '')
    const isMiss = pool === 301 ? kind.includes('角色') && standardCharacters.has(name) : pool === 302 ? kind.includes('武器') && standardWeapons.has(name) : false
    const type = isMiss ? 'miss' : 'up'
    if (isMiss) miss += 1
    else if ([301, 302].includes(pool)) up += 1
    if (type === streakType) streak += 1
    else { streakType = type; streak = 1 }
    if (type === 'miss') maxMissStreak = Math.max(maxMissStreak, streak)
    else maxUpStreak = Math.max(maxUpStreak, streak)
  })
  const total = up + miss
  return { up, miss, total, missRate: total ? miss / total * 100 : 0, streak, streakType, maxUpStreak, maxMissStreak }
}

// 中文注释：统一按抽数上限、百分比和千位分隔格式化统计展示。
function pityCeiling(pool) {
  if (normalizedPool(pool) === 302) return 80
  if (Number(pool) === 100) return 20
  return 90
}

function percent(part, total) {
  const denominator = Number(total) || 0
  return denominator ? `${((Number(part) || 0) / denominator * 100).toFixed(2)}%` : '—'
}

function formatNumber(value) {
  return new Intl.NumberFormat('zh-CN').format(Number(value) || 0)
}

function luckGrade(average) {
  const band = luckBands.find(item => item.key === luckBandKey(average))
  return band?.shortName || '—'
}

function luckGradeClass(average) {
  return `luck-grade luck-grade-${luckBandKey(average)}`
}

async function renderLuckChart() {
  if (!luckStats.value.total) return
  await nextTick()
  const element = luckChartRef.value
  if (!element) return

  if (!luckChartInstance) {
    luckChartInstance = init(element)
    if (typeof ResizeObserver !== 'undefined') {
      luckChartResizeObserver = new ResizeObserver(entries => {
        const width = entries[0]?.contentRect?.width || element.clientWidth
        const compact = width < 520
        if (compact !== luckChartCompact) {
          luckChartCompact = compact
          luckChartInstance?.setOption(createLuckChartOption(width), true)
        }
        luckChartInstance?.resize()
      })
      luckChartResizeObserver.observe(element)
    }
  }

  luckChartCompact = element.clientWidth < 520
  luckChartInstance.setOption(createLuckChartOption(element.clientWidth), true)
  luckChartInstance.resize()
}

function createLuckChartOption(width) {
  const compact = width < 520
  // 默认主题沿用原配色，Apple 主题提高文字、网格和提示框对比度。
  const chartText = isDark.value ? '#f5f5f7' : '#d81b60'
  const chartMuted = isDark.value ? '#a1a1a6' : '#b54d7d'
  const rows = luckStats.value.rows
  const labelThreshold = compact ? 18 : 11
  return {
    animationDuration: 350,
    color: luckBands.map(item => item.color),
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: isDark.value ? 'rgba(10, 132, 255, 0.16)' : 'rgba(255, 102, 163, 0.08)' } },
      backgroundColor: isDark.value ? 'rgba(28, 28, 30, 0.94)' : 'rgba(255, 248, 252, 0.96)',
      borderColor: isDark.value ? 'rgba(255, 255, 255, 0.14)' : '#e5e8ee',
      textStyle: { color: isDark.value ? '#f5f5f7' : '#9c1c54', fontSize: 12 },
      formatter(params) {
        const row = rows[params[0]?.dataIndex]
        if (!row) return ''
        const lines = [`<b style="color:${isDark.value ? '#f5f5f7' : '#4263eb'}">${row.poolName}</b> · ${row.total} 金 · 平均 ${row.average.toFixed(1)} 抽`]
        luckBands.forEach(band => {
          const count = row.counts[band.key]
          const percent = row.total ? (count / row.total) * 100 : 0
          lines.push(`${band.name}：${count} 次（${percent.toFixed(1)}%）`)
        })
        return lines.join('<br/>')
      }
    },
    legend: {
      top: 0,
      left: compact ? 0 : 'center',
      itemWidth: 12,
      itemHeight: 8,
      itemGap: compact ? 10 : 20,
      selectedMode: false,
      textStyle: { color: chartMuted, fontSize: 11, fontWeight: 700 },
      formatter(name) {
        if (!compact) return name
        return luckBands.find(item => item.name === name)?.shortName || name
      }
    },
    grid: {
      top: compact ? 42 : 34,
      right: 14,
      bottom: 20,
      left: compact ? 82 : 116
    },
    xAxis: {
      type: 'value',
      min: 0,
      max: 100,
      interval: 25,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: isDark.value ? '#a1a1a6' : '#c46893', fontSize: 10, formatter: '{value}%' },
      splitLine: { lineStyle: { color: isDark.value ? 'rgba(255, 255, 255, 0.10)' : 'rgba(255, 153, 204, 0.45)', type: 'dashed' } }
    },
    yAxis: {
      type: 'category',
      inverse: true,
      data: rows.map(row => row.poolName),
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: {
        margin: 10,
        color: chartText,
        fontSize: 11,
        lineHeight: 16,
        formatter(value, index) {
          const row = rows[index]
          return `{pool|${poolShortLabel(row.pool)}} {count|${row.total}金}\n{average|均 ${row.average.toFixed(1)} 抽}`
        },
        rich: {
          pool: { color: chartText, fontSize: 12, fontWeight: 800 },
          count: { color: isDark.value ? '#a1a1a6' : '#e64980', fontSize: 10, fontWeight: 700 },
          average: { color: chartMuted, fontSize: 10 }
        }
      }
    },
    series: luckBands.map(band => ({
      name: band.name,
      type: 'bar',
      stack: 'luck',
      barWidth: compact ? 22 : 26,
      emphasis: { focus: 'series' },
      itemStyle: { color: band.color, borderRadius: 4 },
      label: {
        show: true,
        position: 'inside',
        // 彩色柱体较亮，Apple 主题用深色数字保持柱内标注清晰。
        color: isDark.value ? '#0b0c10' : '#fff',
        fontSize: 10,
        fontWeight: 700,
        formatter(params) {
          return params.data.count > 0 && params.value >= labelThreshold ? String(params.data.count) : ''
        }
      },
      data: rows.map(row => {
        const count = row.counts[band.key]
        return {
          value: row.total ? Number(((count / row.total) * 100).toFixed(4)) : 0,
          count
        }
      })
    }))
  }
}

function poolShortLabel(pool) {
  if (pool === 301) return '角色'
  if (pool === 302) return '武器'
  if (pool === 200) return '常驻'
  if (pool === 100) return '新手'
  if (pool === 500) return '集录'
  return poolLabel(pool)
}

function disposeLuckChart() {
  luckChartResizeObserver?.disconnect()
  luckChartResizeObserver = undefined
  luckChartInstance?.dispose()
  luckChartInstance = undefined
  luckChartCompact = undefined
}

function decimalIDCompare(left, right) {
  const a = String(left || '').replace(/^0+/, '') || '0'
  const b = String(right || '').replace(/^0+/, '') || '0'
  if (a.length !== b.length) return a.length > b.length ? 1 : -1
  if (a === b) return 0
  return a > b ? 1 : -1
}

function pityWidth(item) {
  const ceiling = normalizedPool(item.gacha_type) === 302 ? 80 : 90
  return `${Math.min((Number(item.pulls_since_last) / ceiling) * 100, 100)}%`
}

function pityClass(item) {
  const pulls = Number(item.pulls_since_last) || 0
  if (pulls <= 50) return 'pity-green'
  if (pulls <= 70) return 'pity-yellow'
  return 'pity-red'
}

function formatDate(value) {
  if (!value) return '—'
  const text = String(value)
  if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(text)) return text
  return dayjs(value).format('YYYY-MM-DD HH:mm:ss')
}

function monthDay(value) {
  const formatted = formatDate(value)
  return formatted === '—' ? formatted : formatted.slice(5, 10)
}

function yearOf(value) {
  const formatted = formatDate(value)
  return formatted === '—' ? formatted : formatted.slice(0, 4)
}

// 归档里的物品类别用于约束名称回退，防止同名角色与武器串图。
function moongazerKind(itemType) {
  const type = String(itemType || '').trim().toLowerCase()
  if (type.includes('角色') || type.includes('character')) return 'characters'
  if (type.includes('武器') || type.includes('weapon')) return 'weapons'
  return ''
}

// 优先按祈愿物品 ID 查找望月索引，兼容旧归档时再按类别和名称匹配。
function moongazerIcon(item) {
  const itemId = String(item?.item_id || '').trim()
  // 物品 ID 应为数字字符串，过滤异常归档值，避免命中索引对象的原型属性。
  const direct = /^\d+$/.test(itemId) ? itemOf(itemId) : undefined
  if (direct) {
    const icon = lookup(direct.kind, direct.key).icon
    if (icon) return icon
  }

  const name = String(item?.name || '').trim()
  if (!name) return ''
  const matches = moongazerItemsByName.get(name) || []
  const kind = moongazerKind(item.item_type)
  const candidates = kind ? matches.filter(candidate => candidate.kind === kind) : matches
  if (candidates.length !== 1) return ''
  return lookup(candidates[0].kind, candidates[0].key).icon || ''
}

function showError(title, error) {
  const payload = error?.response?.data || error
  notice.type = 'error'
  notice.title = title
  const code = payload?.error_code ? `（${payload.error_code}）` : ''
  notice.message = `${payload?.error || payload?.message || '接口请求失败，请稍后重试。'}${code}`
}

function isLocalSourceUnavailable(error) {
  const code = error?.response?.data?.error_code
  return ['INSTALL_PATH_MISSING', 'INSTALL_PATH_INVALID', 'CACHE_NOT_FOUND', 'WISH_URL_NOT_FOUND'].includes(code)
}

function clearNotice() {
  notice.title = ''
  notice.message = ''
}
</script>

<style scoped>
/* 页面组件使用统一中性表面与主题变量，避免装饰层干扰内容。 */
.gacha-page {
  --page-bg: #f5f7fa;
  --surface: #ffffff;
  --surface-2: #f7f8fa;
  --field: #ffffff;
  --border: #e5e8ee;
  --text: #202631;
  --text-secondary: #697386;
  --text-muted: #8992a2;
  --accent: #4263eb;
  --accent-soft: #edf1ff;
  --shadow: 0 2px 10px rgba(25, 35, 55, .045);
  position: relative;
  min-height: 100vh;
  color: var(--text);
  background: var(--page-bg);
  font-family: Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "Microsoft YaHei", sans-serif;
  overflow-x: hidden;
  padding-bottom: 48px;
}

/* 顶栏三列对齐：返回、标题摘要、筛选与同步操作。 */
.page-header {
  width: min(1440px, 96vw);
  margin: 0 auto 8px;
  border-bottom: 1px solid var(--border);
}

.header-content {
  display: grid;
  grid-template-columns: auto minmax(180px, 1fr) auto;
  align-items: center;
  gap: 18px;
  padding: 10px 0;
}

.title-block {
  min-width: 0;
}

.header-kicker {
  margin: 0 0 4px;
  color: var(--text-muted);
  font-size: 12px;
  font-weight: 900;
  letter-spacing: 2px;
}

.header-title {
  margin: 0;
  color: var(--text);
  font-size: 1.55rem;
  font-weight: 750;
  line-height: 1.2;
}

.header-subtitle {
  display: inline-block;
  margin: 6px 0 0;
  color: var(--text-secondary);
  font-size: 12px;
  font-weight: 500;
}

.nav-btn,
.sync-btn,
.mys-sync-btn {
  min-height: 40px;
  padding: 8px 14px;
  border-radius: 9px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text-secondary);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  white-space: nowrap;
  box-shadow: var(--shadow);
  transition: transform 0.2s ease, box-shadow 0.2s ease, background 0.2s ease;
}

.sync-btn {
  background: var(--accent);
  color: #fff;
  border-color: var(--accent);
}

.nav-btn:hover,
.sync-btn:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 4px 12px rgba(25, 35, 55, .12);
}

.sync-btn:disabled {
  opacity: 0.65;
  cursor: not-allowed;
}

.mys-sync-btn { background: var(--surface); color: var(--text); }

.toolbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.uid-select {
  width: 170px;
}

.uid-select :deep(.ant-select-selector) {
  height: 40px !important;
  border-radius: 9px !important;
  border: 1px solid var(--border) !important;
  background: var(--field) !important;
  box-shadow: none !important;
  display: flex;
  align-items: center;
}

.uid-select :deep(.ant-select-selection-item) {
  color: var(--text) !important;
  font-weight: 600;
  line-height: 36px !important;
}

/* ==== 主容器与通用玻璃拟态面板 ==== */
.page-shell {
  position: relative;
  width: min(1440px, 96vw);
  margin: 0 auto;
}

.glass-panel {
  border-radius: 12px;
  border: 1px solid var(--border);
  background: var(--surface);
  box-shadow: var(--shadow);
}

.status-alert {
  margin-bottom: 14px;
  border-radius: 18px !important;
  backdrop-filter: blur(12px);
}

/* 中文注释：点阵组件只占一条状态栏，不遮盖现有祈愿内容。 */
.syncing-indicator {
  display: flex;
  justify-content: flex-end;
  margin-bottom: 10px;
  padding: 8px 12px;
  overflow: hidden;
}

.syncing-indicator > div {
  width: 100%;
  max-width: 460px;
  min-height: 52px;
}

/* 米游社选择弹窗延续祈愿页的玻璃卡片与粉色操作强调。 */
.mys-sync-toolbar { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 14px; }
.mys-account-list { display: grid; gap: 10px; max-height: min(58vh, 560px); overflow: auto; padding: 2px; }
.mys-account-card { min-width: 0; padding: 14px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface-2); }
.mys-account-card.unavailable { opacity: .66; filter: grayscale(.35); }
.mys-account-heading, .mys-role-row, .mys-no-roles, .mys-unavailable-note { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.mys-account-heading > div, .mys-role-row > span { display: grid; gap: 3px; min-width: 0; }
.mys-account-heading span, .mys-role-row small, .mys-no-roles span, .mys-unavailable-note span { color: var(--text-secondary); font-size: 12px; overflow-wrap: anywhere; }
.mys-role-list { display: grid; gap: 7px; margin-top: 12px; }
.mys-role-row { padding: 9px 10px; border-radius: 9px; background: var(--surface); }
.mys-no-roles, .mys-unavailable-note { flex-wrap: wrap; margin-top: 12px; padding: 10px; border-radius: 12px; background: rgba(255, 241, 184, .38); }
.mys-sync-report { margin-top: 14px; white-space: pre-wrap; overflow-wrap: anywhere; }

/* ==== 手动链接同步面板 ==== */
.manual-card {
  margin-bottom: 16px;
  padding: 2px 14px;
  border-radius: 20px;
}

.manual-panel :deep(.ant-collapse-item) {
  border: 0;
}

.manual-panel :deep(.ant-collapse-header) {
  padding: 10px 4px !important;
  align-items: center !important;
  color: var(--text) !important;
}

.manual-panel :deep(.ant-collapse-expand-icon) {
  color: var(--accent) !important;
}

.manual-panel :deep(.ant-collapse-content-box) {
  padding: 2px 4px 14px !important;
}

.manual-header {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.manual-badge {
  color: var(--text);
  font-size: 13px;
  font-weight: 650;
}

.manual-hint {
  color: var(--text-secondary);
  font-size: 12px;
}

.manual-row {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 10px;
  align-items: center;
}

.manual-input :deep(.ant-input-affix-wrapper) {
  height: 40px;
  border-radius: 9px;
  border: 1px solid var(--border);
  background: var(--field);
}

.primary-pill-btn {
  height: 40px;
  padding: 0 18px;
  border: none;
  border-radius: 9px;
  background: var(--accent);
  color: #fff;
  font-size: 13px;
  font-weight: 650;
  cursor: pointer;
  box-shadow: none;
  transition: transform 0.18s ease, box-shadow 0.18s ease;
}

.primary-pill-btn:hover:not(:disabled) {
  transform: translateY(-1px);
  box-shadow: 0 3px 10px rgba(25, 35, 55, .14);
}

.primary-pill-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

/* 中文注释：全池水位、核心指标和池别对比采用紧凑工作台排布。 */
.pity-overview { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; padding: 10px; margin-bottom: 10px; }
.analysis-toggle-wrap { display: flex; justify-content: center; margin: 0 0 12px; }
.analysis-toggle { display: inline-flex; align-items: center; gap: 9px; padding: 8px 16px; border: 1px solid var(--border); border-radius: 999px; color: var(--text-secondary); background: var(--surface); font: inherit; font-size: 12px; font-weight: 750; cursor: pointer; transition: color .2s ease, border-color .2s ease, background .2s ease; }
.analysis-toggle:hover { color: var(--accent); border-color: var(--accent); background: var(--accent-soft); }
.analysis-toggle-arrow { display: inline-block; font-size: 16px; line-height: 1; transition: transform .2s ease; }
.analysis-toggle-arrow.expanded { transform: rotate(180deg); }
.pool-pity-card { min-width: 0; padding: 8px 10px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); }
.pool-pity-heading { display: flex; align-items: center; justify-content: space-between; gap: 6px; margin-bottom: 6px; color: var(--text); font-size: 12px; }
.pool-pity-track { position: relative; display: flex; align-items: baseline; gap: 4px; height: 30px; padding: 2px 8px; overflow: hidden; border: 1px solid var(--border); border-radius: 8px; background: var(--surface-2); color: var(--text); }
.pool-pity-track .pity-fill { z-index: 0; border-radius: 7px; opacity: .35; }
.pool-pity-track strong, .pool-pity-track > span:not(.pity-fill) { position: relative; z-index: 1; }
.pool-pity-track strong { font-size: 17px; line-height: 1.3; }
.pool-pity-track > span:not(.pity-fill) { font-size: 10px; }
.pool-pity-card > small { display: block; margin-top: 4px; color: var(--text-secondary); font-size: 10px; }
.state-badge, .outcome-badge { display: inline-flex; align-items: center; width: max-content; padding: 2px 7px; border: 1px solid var(--border); border-radius: 999px; font-size: 10px; font-weight: 800; white-space: nowrap; }
.state-badge.is-warning, .outcome-badge.is-miss { color: #c2410c; border-color: rgba(234, 88, 12, .34); background: rgba(255, 237, 213, .9); }
.state-badge.is-safe, .outcome-badge.is-up, .outcome-badge.is-guaranteed { color: #15803d; border-color: rgba(22, 163, 74, .3); background: rgba(220, 252, 231, .85); }
.state-badge.is-radiance, .outcome-badge.is-radiance { color: #76520b; border-color: rgba(191, 151, 54, .65); background: linear-gradient(135deg, rgba(255, 239, 178, .95), rgba(230, 211, 255, .92)); box-shadow: 0 0 9px rgba(196, 157, 66, .28), inset 0 0 5px rgba(255, 255, 255, .55); }
.outcome-badge.is-guaranteed { color: #1d4ed8; background: rgba(219, 234, 254, .9); }
.outcome-badge.is-pool { color: var(--text-secondary); background: var(--surface-2); }
.kpi-grid { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 10px; margin-bottom: 10px; }
.kpi-card { min-width: 0; padding: 11px 12px; border-radius: 11px; display: flex; flex-direction: column; justify-content: center; gap: 3px; }
.kpi-label { color: var(--text-secondary); font-size: 11px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.kpi-value { color: var(--text); font-size: 19px; font-weight: 850; line-height: 1.2; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.kpi-note { color: var(--text-secondary); font-size: 10px; line-height: 1.35; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.kpi-note .luck-grade { margin-right: 3px; }
.kpi-card.is-gold .kpi-value { color: #b7791f; }
.kpi-card.is-purple .kpi-value { color: #722ed1; }
.kpi-card.is-orange .kpi-value { color: #c2410c; }
.record-value { font-size: 14px; }
.bento-overview {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(360px, .7fr);
  align-items: stretch;
  gap: 12px;
  margin-bottom: 12px;
}

/* 中文注释：池别表格收纳抽数、垫抽、保底和歪卡连纪录。 */
.pool-analysis-card { min-width: 0; padding: 12px; border-radius: 13px; }
.analysis-heading { display: flex; align-items: center; justify-content: space-between; margin-bottom: 9px; }
.analysis-heading > div { display: flex; align-items: baseline; gap: 9px; }
.analysis-heading strong { color: var(--text); font-size: 14px; }
.analysis-heading small, .table-footnote { color: var(--text-secondary); font-size: 10px; }
.analysis-total { padding: 3px 8px; border-radius: 999px; background: var(--accent-soft); color: var(--accent); font-size: 11px; font-weight: 800; }
.pool-table-scroll { overflow: auto; }
.pool-analysis-table { width: 100%; border-collapse: collapse; font-size: 10px; white-space: nowrap; }
.pool-analysis-table th, .pool-analysis-table td { padding: 7px 6px; border-bottom: 1px solid var(--border); color: var(--text-secondary); text-align: left; }
.pool-analysis-table thead th { color: var(--text-muted); font-weight: 700; }
.pool-analysis-table tbody th { color: var(--text); font-weight: 800; }
.pool-analysis-table td small { color: var(--text-muted); }
.table-footnote { margin: 7px 0 0; }

/* 中文注释：首屏统计卡片沿用双栏布局，右栏展示三档出金分布。 */
.bento-overview {
  min-width: 0;
}

/* 中文注释：出金分布图例和图表使用相同的三档评级名称。 */
.luck-card {
  min-width: 0;
  padding: 14px 16px;
  border-radius: 16px;
}

.luck-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-width: 0;
  width: 100%;
}
.luck-legend { display: flex; flex-wrap: wrap; gap: 10px; margin: 7px 0 4px; color: var(--text-secondary); font-size: 10px; font-weight: 700; }
.luck-legend span { display: inline-flex; align-items: center; gap: 4px; }
.legend-dot { width: 7px; height: 7px; border-radius: 50%; }
.legend-dot.dog { background: #3ea876; }
.legend-dot.normal { background: #e8a230; }
.legend-dot.non { background: #eb5757; }

.luck-title-group {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.luck-heading strong {
  flex: 0 0 auto;
  font-size: 14px;
  font-weight: 900;
  color: var(--text);
}

.luck-sub {
  min-width: 0;
  overflow: hidden;
  color: var(--text-secondary);
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.luck-grade {
  flex: 0 0 auto;
  padding: 2px 10px;
  font-size: 12px;
  font-style: normal;
  font-weight: 900;
  border-radius: 999px;
  border: 1px solid currentColor;
}

.luck-grade-dog {
  color: #237804;
  background: rgba(217, 247, 190, 0.9);
}

.luck-grade-normal {
  color: #ad8b00;
  background: rgba(255, 251, 143, 0.9);
}

.luck-grade-non {
  color: #cf1322;
  background: rgba(255, 204, 199, 0.9);
}

.luck-chart-shell {
  width: 100%;
  padding-top: 8px;
  border-top: 1px dashed rgba(255, 153, 204, 0.55);
  overflow: hidden;
}

.luck-chart {
  width: 100%;
  min-height: 156px;
}

.luck-empty {
  padding: 24px 10px 16px;
  color: #d95d93;
  font-size: 13px;
  font-weight: 700;
  text-align: center;
}

/* ==== 祈愿记录时间线网格 ==== */
.wish-list {
  display: grid;
  grid-template-columns: 1fr;
  gap: 12px;
}

/* 卡片网格沿用相同记录数据与年份分组，仅调整卡片排布。 */
.wish-list.is-grid {
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr));
  align-items: start;
}

.records-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin: 2px 0 10px;
  color: var(--text-secondary);
  font-size: 12px;
  font-weight: 800;
}

.view-switch {
  display: inline-flex;
  gap: 3px;
  padding: 3px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--surface);
}

.view-switch button {
  padding: 6px 11px;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: var(--text-secondary);
  font: inherit;
  cursor: pointer;
}

.view-switch button.active {
  background: var(--accent-soft);
  color: var(--accent);
}

.year-divider {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 4px 2px;
  color: #ff3385;
  font-size: 13px;
  font-weight: 900;
}

.year-divider span {
  padding: 3px 14px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.78);
  border: 1px solid rgba(255, 153, 204, 0.75);
  box-shadow: 0 4px 12px rgba(255, 105, 180, 0.12);
}

.year-divider::before,
.year-divider::after {
  height: 1px;
  content: "";
  background: linear-gradient(90deg, rgba(255, 153, 204, 0.1), rgba(255, 102, 163, 0.65), rgba(255, 153, 204, 0.1));
}

.year-divider::before {
  width: 18px;
}

.year-divider::after {
  flex: 1;
}

.wish-entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 7px 10px;
  padding: 10px 11px;
  border-radius: 13px;
  transition: transform 0.2s ease, box-shadow 0.2s ease, border-color 0.2s ease;
}
.record-heading { display: flex; align-items: center; gap: 8px; min-width: 0; grid-column: 1 / -1; }
.record-title { display: flex; flex-direction: column; min-width: 0; gap: 2px; }
.record-title strong { overflow: hidden; color: var(--text); font-size: 13px; font-weight: 800; text-overflow: ellipsis; white-space: nowrap; }
.record-title span { color: var(--text-secondary); font-size: 10px; }
.record-heading .five-portrait { width: 42px; height: 42px; }
.record-heading .outcome-badge { margin-left: auto; }

.wish-entry:hover {
  transform: translateY(-2px);
  border-color: rgba(255, 153, 204, 0.95);
  box-shadow: 0 12px 28px rgba(255, 105, 180, 0.2);
}

.wish-entry.is-pending {
  border-style: dashed;
  border-color: rgba(255, 128, 171, 0.85);
}
.wish-entry.is-dog { border-color: rgba(191, 151, 54, .45); background: linear-gradient(135deg, rgba(255, 248, 222, .92), rgba(255, 255, 255, .86)); }
.wish-entry.is-non { border-color: rgba(225, 112, 112, .42); background: linear-gradient(135deg, rgba(255, 235, 235, .92), rgba(255, 255, 255, .86)); }
html[data-theme="dark"] .wish-entry.is-dog { border-color: rgba(218, 177, 74, .45); background: linear-gradient(135deg, rgba(111, 83, 28, .28), rgba(42, 39, 33, .72)); }
html[data-theme="dark"] .wish-entry.is-non { border-color: rgba(221, 107, 107, .45); background: linear-gradient(135deg, rgba(110, 43, 48, .30), rgba(43, 35, 38, .74)); }
html[data-theme="dark"] .state-badge.is-radiance, html[data-theme="dark"] .outcome-badge.is-radiance { color: #f4d989; border-color: rgba(224, 190, 104, .58); background: linear-gradient(135deg, rgba(110, 83, 31, .62), rgba(79, 58, 112, .62)); box-shadow: 0 0 10px rgba(224, 190, 104, .24), inset 0 0 6px rgba(231, 213, 255, .12); }

.five-portrait,
.four-portrait {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  overflow: hidden;
  border-radius: 12px;
}

.five-portrait {
  width: 54px;
  height: 46px;
  color: #fff;
  font-size: 18px;
  font-weight: 900;
  background: linear-gradient(135deg, #f6c358 0%, #d48806 100%);
  border: 1.5px solid rgba(255, 241, 184, 0.95);
  box-shadow: 0 4px 12px rgba(212, 136, 6, 0.24);
}

.five-portrait.pending {
  color: var(--accent);
  font-size: 16px;
  background: linear-gradient(135deg, rgba(255, 230, 240, 0.95), rgba(255, 194, 224, 0.9));
  border: 1.5px dashed #ff66a3;
  box-shadow: none;
}

/* 望月图标占满原肖像框，组件内部图片沿用祈愿卡片的裁切方式。 */
.wish-icon {
  display: grid;
  place-items: center;
  width: 100%;
  height: 100%;
}

.wish-icon :deep(img) {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

/* ==== 抽数水位进度条 ==== */
.pity-track {
  position: relative;
  grid-column: 1;
  grid-row: auto;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
  height: 46px;
  padding: 0 12px;
  overflow: hidden;
  color: #fff;
  background: rgba(255, 224, 238, 0.72);
  border: 1px solid rgba(255, 255, 255, 0.85);
  border-radius: 14px;
  box-shadow: inset 0 1px 3px rgba(216, 27, 96, 0.08);
}

.pity-fill {
  position: absolute;
  inset: 0 auto 0 0;
  width: var(--pity-width);
  min-width: 4px;
  border-radius: 13px;
  background-image: repeating-linear-gradient(
    -45deg,
    transparent 0 12px,
    rgba(255, 255, 255, 0.14) 12px 24px
  );
  transition: width 0.35s ease;
}

.pity-red .pity-fill {
  background-color: #ef5350;
}

.pity-yellow .pity-fill {
  background-color: #f5a623;
}

.pity-green .pity-fill {
  background-color: #42b983;
}

.pity-left,
.pity-track small {
  position: relative;
  z-index: 1;
}

.pity-left {
  display: inline-flex;
  align-items: baseline;
  flex-shrink: 0;
  text-shadow: 0 1px 2px rgba(0, 0, 0, 0.22);
}
.luck-tag { position: relative; z-index: 1; margin-left: auto; padding: 2px 6px; border: 1px solid rgba(255,255,255,.55); border-radius: 999px; background: rgba(255,255,255,.18); color: inherit; font-size: 9px; font-weight: 900; white-space: nowrap; text-shadow: 0 1px 2px rgba(0,0,0,.2); }
.luck-tag i { font-size: 8px; font-style: normal; }

.pity-track strong {
  font-size: 23px;
  font-weight: 900;
  line-height: 1;
}

.pity-track em {
  margin-left: 3px;
  font-size: 13px;
  font-style: normal;
  font-weight: 800;
}

.pity-track small {
  min-width: 0;
  margin-left: auto;
  padding: 3px 10px;
  border-radius: 999px;
  overflow: hidden;
  color: #fff;
  background: rgba(82, 24, 52, 0.28);
  backdrop-filter: blur(4px);
  font-size: 12px;
  font-weight: 800;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.wish-date {
  grid-column: 2;
  grid-row: 2;
  display: block;
  align-self: center;
  color: #b54d7d;
  background: rgba(255, 255, 255, 0.62);
  border: 1px solid rgba(255, 182, 193, 0.55);
  border-radius: 10px;
  padding: 4px 6px;
  font-size: 9px;
  font-weight: 900;
}

.four-star-strip {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: thin;
}

.four-portrait {
  flex: 0 0 36px;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  color: #fff;
  background: linear-gradient(135deg, #9d7fe0 0%, #7553c2 100%);
  border: 1px solid rgba(255, 255, 255, 0.85);
  font-size: 13px;
  font-weight: 800;
  box-shadow: 0 2px 6px rgba(117, 83, 194, 0.2);
}

.four-portrait b {
  position: absolute;
  bottom: 1px;
  right: 1px;
  padding: 0 4px;
  border-radius: 6px;
  background: rgba(45, 22, 74, 0.78);
  color: #fff;
  font-size: 10px;
  line-height: 1.3;
}

.no-four-star {
  color: #d982a9;
  font-size: 12px;
  font-weight: 700;
}

/* ==== 空状态 ==== */
.empty-state {
  padding: 64px 20px;
  text-align: center;
}

.empty-icon {
  font-size: 36px;
  margin-bottom: 10px;
}

.empty-state h2 {
  margin: 0 0 8px;
  color: var(--accent);
  font-size: 18px;
  font-weight: 900;
}

.empty-state p {
  margin: 0;
  color: #b54d7d;
  font-size: 13px;
}

/* 中文注释：宽屏保持 Bento 双栏，平板与手机将图表移到 KPI 下方。 */
@media (max-width: 1100px) { .bento-overview { grid-template-columns: 1fr; } .kpi-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
@media (max-width: 760px) { .pity-overview { grid-template-columns: repeat(2, minmax(0, 1fr)); } }

/* ==== 手机端紧凑美学适配 (≤ 680px) ==== */
@media (max-width: 680px) {
  .gacha-page {
    padding-bottom: 36px;
  }

  .page-header {
    width: 96vw;
    margin-bottom: 14px;
  }

  .header-content {
    grid-template-columns: 1fr;
    gap: 10px;
    padding: 14px 14px 16px;
  }

  .nav-btn {
    justify-self: start;
    min-height: 34px;
    padding: 5px 12px;
    font-size: 12px;
  }

  .header-title {
    font-size: 1.65rem;
  }

  .toolbar-actions {
    width: 100%;
  }

  .uid-select {
    flex: 1;
    width: auto;
  }

  .sync-btn {
    min-height: 38px;
    padding: 6px 14px;
  }

  .mys-sync-btn { padding: 6px 10px; font-size: 11px; }

  .page-shell {
    width: 96vw;
  }

  .manual-card {
    padding: 0 10px;
    border-radius: 12px;
  }

  .manual-hint {
    display: none;
  }

  /* 手机端四宫格改为 2×2 */
  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }

  .kpi-card {
    padding: 11px 13px;
    border-radius: 16px;
  }

  .kpi-value {
    font-size: 18px;
  }

  .luck-card {
    padding: 12px;
    border-radius: 18px;
  }

  .luck-title-group { flex-wrap: wrap; gap: 4px 8px; }

  .wish-entry {
    gap: 7px;
    padding: 10px 11px;
    border-radius: 12px;
  }

  .five-portrait {
    width: 48px;
    height: 44px;
    border-radius: 10px;
  }

  .pity-track {
    height: 44px;
    padding: 0 9px;
    border-radius: 12px;
  }

  .pity-track strong {
    font-size: 20px;
  }

  .pity-track small {
    max-width: 44%;
    padding: 2px 8px;
    font-size: 11px;
  }

  .wish-date {
    font-size: 11px;
  }

  .four-portrait {
    flex: 0 0 34px;
    width: 34px;
    height: 34px;
  }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.gacha-page) {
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
html[data-theme="dark"] .gacha-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); --page-bg:var(--abgi-bg); --surface:var(--abgi-surface); --surface-2:var(--abgi-surface-2); --field:var(--abgi-field); --border:var(--abgi-border); --text:var(--abgi-text); --text-secondary:var(--abgi-text-secondary); --text-muted:var(--abgi-text-muted); --accent:var(--abgi-accent); --accent-soft:var(--abgi-accent-soft); --shadow:var(--abgi-shadow); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) { color-scheme: dark; background: var(--abgi-surface); color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) .ant-modal-content { background: var(--abgi-surface); color: var(--abgi-text); border: 1px solid var(--abgi-border); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) :is(.ant-modal-title, .mys-account-card, .mys-role-row) { color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) .mys-account-card { background: var(--abgi-surface-2); border-color: var(--abgi-border); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) .mys-role-row { background: rgba(255,255,255,.06); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) :is(.mys-account-heading span, .mys-role-row small, .mys-no-roles span, .mys-unavailable-note span) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gacha-page :is(.page-header, .glass-panel) { background: var(--abgi-surface); backdrop-filter: blur(20px) saturate(180%); -webkit-backdrop-filter: blur(20px) saturate(180%); border-color: var(--abgi-border); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .gacha-page :is(.header-kicker, .manual-hint, .kpi-label, .kpi-time-text, .luck-sub, .luck-empty, .no-four-star, .empty-state p) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gacha-page :is(.header-title, .manual-badge, .luck-heading strong, .kpi-value, .empty-state h2, .year-divider) { color: var(--abgi-text); text-shadow: none; }
html[data-theme="dark"] .gacha-page :is(.header-subtitle, .year-divider span, .wish-date, .luck-grade, .nav-btn, .mys-sync-btn) { background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .gacha-page :is(.manual-panel .ant-collapse-header, .manual-panel .ant-collapse-expand-icon),
html[data-theme="dark"] .gacha-page .uid-select .ant-select-selection-item { color: var(--abgi-text) !important; }

html[data-theme="dark"] .gacha-page .luck-chart-shell { border-color: var(--abgi-border); }


/* 将稀有度和运气用前景色标记，进度条改用能承载浅色文字的深灰填充。 */
html[data-theme="dark"] .gacha-page :is(.five-portrait, .four-portrait, .pity-track, .pity-track small, .four-portrait b, .luck-tag) { background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .gacha-page .wish-entry:is(:hover, .is-pending) { border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .gacha-page :is(.is-gold .kpi-value, .luck-grade-dog, .five-portrait) { color: #ff9f0a; }
html[data-theme="dark"] .gacha-page :is(.is-purple .kpi-value, .four-portrait) { color: #bf8cff; }
html[data-theme="dark"] .gacha-page .luck-grade-normal { color: #ff9f0a; }
html[data-theme="dark"] .gacha-page .luck-grade-non { color: #ff6961; }
html[data-theme="dark"] .gacha-page .pity-red .pity-fill { background: rgba(255, 59, 48, 0.16); }
html[data-theme="dark"] .gacha-page .pity-yellow .pity-fill { background: rgba(255, 149, 0, 0.18); }
html[data-theme="dark"] .gacha-page .pity-green .pity-fill { background: rgba(52, 199, 89, 0.16); }
html[data-theme="dark"] .gacha-page .pity-track { color:var(--abgi-text); background:var(--abgi-surface-2); }
html[data-theme="dark"] .gacha-page .pity-track small { background:rgba(0,0,0,.42); color:var(--abgi-text); }

/* 玻璃面板与选中状态共享 Apple 主题，输入框保留独立的深灰底色。 */
html[data-theme="dark"] .gacha-page .nav-btn:hover { background: var(--abgi-surface-hover); border-color: var(--abgi-border); color: var(--abgi-accent-text); }
html[data-theme="dark"] .gacha-page :is(.sync-btn, .primary-pill-btn, .sync-btn:hover:not(:disabled), .primary-pill-btn:hover:not(:disabled)) { background: var(--abgi-accent); border-color: var(--abgi-accent); color: var(--abgi-text); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .gacha-page .kpi-card:hover,
html[data-theme="dark"] .gacha-page .wish-entry:is(:hover, .is-pending),
html[data-theme="dark"] .gacha-page .syncing-indicator { box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .gacha-page .wish-entry:is(:hover, .is-pending) { border-color: var(--abgi-accent-text); }
html[data-theme="dark"] .gacha-page :is(.uid-select .ant-select-selector, .manual-input.ant-input-affix-wrapper, .manual-input .ant-input-affix-wrapper) { background: var(--abgi-field) !important; border-color: var(--abgi-field-border) !important; }
html[data-theme="dark"] .gacha-page .year-divider::before,
html[data-theme="dark"] .gacha-page .year-divider::after { background: var(--abgi-separator); }
html[data-theme="dark"] .gacha-page .view-switch { background: var(--abgi-surface-2); border-color: var(--abgi-border); }
html[data-theme="dark"] .gacha-page .view-switch button { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gacha-page .view-switch button.active { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); }
/* 中文注释：非 scoped 主题覆盖确保深色模式下明光徽章与欧/非卡片保持清晰。 */
html[data-theme="dark"] .gacha-page .wish-entry.is-dog { border-color: rgba(218, 177, 74, .45); background: linear-gradient(135deg, rgba(111, 83, 28, .28), rgba(42, 39, 33, .72)); }
html[data-theme="dark"] .gacha-page .wish-entry.is-non { border-color: rgba(221, 107, 107, .45); background: linear-gradient(135deg, rgba(110, 43, 48, .30), rgba(43, 35, 38, .74)); }
html[data-theme="dark"] .gacha-page .state-badge.is-radiance,
html[data-theme="dark"] .gacha-page .outcome-badge.is-radiance { color: #f4d989; border-color: rgba(224, 190, 104, .58); background: linear-gradient(135deg, rgba(110, 83, 31, .62), rgba(79, 58, 112, .62)); box-shadow: 0 0 10px rgba(224, 190, 104, .24), inset 0 0 6px rgba(231, 213, 255, .12); }
</style>
