<template>
  <main class="gacha-page">
    <!-- 环境光斑层：增强玻璃拟态的磨砂通透层次 -->
    <div class="ambient-bg" aria-hidden="true">
      <span class="ambient-orb orb-1"></span>
      <span class="ambient-orb orb-2"></span>
      <span class="ambient-orb orb-3"></span>
    </div>

    <!-- 顶部玻璃横幅 -->
    <header class="page-header">
      <div class="header-bg" aria-hidden="true">
        <div class="header-glow glow-a"></div>
        <div class="header-glow glow-b"></div>
      </div>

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
            <span>{{ syncing ? '同步中' : '同步' }}</span>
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
        <!-- 卡池筛选胶囊导航 -->
        <nav class="pool-tabs glass-panel" aria-label="卡池筛选">
          <button
            v-for="pool in poolOptions"
            :key="pool.value"
            type="button"
            class="pool-tab-btn"
            :class="{ active: selectedPool === pool.value }"
            @click="selectPool(pool.value)"
          >
            <span class="pool-label">{{ pool.label }}</span>
            <span class="pool-count">{{ pool.value === 0 ? (summary.total || 0) : poolTotal(pool.value) }}</span>
          </button>
        </nav>

        <!-- 四宫格统计概览 -->
        <section class="kpi-grid">
          <div class="glass-panel kpi-card is-gold">
            <span class="kpi-label">✨ 五星总数</span>
            <strong class="kpi-value">{{ summary.five_count || 0 }}</strong>
          </div>
          <div class="glass-panel kpi-card is-purple">
            <span class="kpi-label">🌟 四星总数</span>
            <strong class="kpi-value">{{ summary.four_count || 0 }}</strong>
          </div>
          <div class="glass-panel kpi-card is-pink">
            <span class="kpi-label">🎯 平均出金</span>
            <strong class="kpi-value">
              {{ summary.average_five_interval ? `${Number(summary.average_five_interval).toFixed(1)} 抽` : '—' }}
            </strong>
          </div>
          <div class="glass-panel kpi-card is-time">
            <span class="kpi-label">🕒 最近更新</span>
            <strong class="kpi-value kpi-time-text">
              {{ currentAccount?.last_synced_at ? formatDate(currentAccount.last_synced_at) : '未同步' }}
            </strong>
          </div>
        </section>

        <!-- 欧非统计图表卡片 -->
        <section class="glass-panel luck-card">
          <a-collapse
            v-model:activeKey="statsPanels"
            class="luck-panel"
            ghost
            @change="handleLuckPanelChange"
          >
            <a-collapse-panel key="luck">
              <template #header>
                <div class="luck-heading">
                  <div class="luck-title-group">
                    <strong>📊 欧非统计</strong>
                    <span v-if="luckStats.total" class="luck-sub">
                      共 {{ luckStats.total }} 金 · 平均 {{ luckStats.average.toFixed(1) }} 抽/金
                    </span>
                    <span v-else class="luck-sub">{{ statsLoading ? '统计加载中...' : '暂无五星数据' }}</span>
                  </div>
                  <em v-if="luckStats.total" :class="luckGradeClass(luckStats.average)">
                    {{ luckGrade(luckStats.average) }}
                  </em>
                </div>
              </template>

              <a-spin :spinning="statsLoading">
                <div v-if="luckStats.total" class="luck-chart-shell">
                  <div
                    ref="luckChartRef"
                    class="luck-chart"
                    :style="{ height: `${luckChartHeight}px` }"
                    role="img"
                    :aria-label="`UID ${selectedUid} 各卡池五星出金抽数分布`"
                  />
                </div>
                <div v-else-if="!statsLoading" class="luck-empty">暂无五星出金记录</div>
              </a-spin>
            </a-collapse-panel>
          </a-collapse>
        </section>

        <!-- 祈愿记录时间线网格 -->
        <a-spin :spinning="summaryLoading || fourStarsLoading">
          <section v-if="wishRows.length" class="wish-list" aria-label="待出金、五星与四星祈愿记录">
            <template v-for="row in wishRows" :key="row.gacha_id">
              <div v-if="row.showYear" class="year-divider">
                <span>🌸 {{ yearOf(row.time) }} 年</span>
              </div>

              <article class="wish-entry glass-panel" :class="{ 'is-pending': row.pending }">
                <div
                  class="five-portrait"
                  :class="{ pending: row.pending }"
                  :title="row.pending ? row.name : `${row.name} · ${row.pool_name}`"
                >
                  <!-- 待出金条目保留原标记，真实五星物品优先显示望月缓存图标。 -->
                  <span v-if="row.pending">待</span>
                  <MoongazerIcon
                    v-else-if="moongazerPath"
                    class="wish-icon"
                    :name="moongazerIcon(row)"
                    :path="moongazerPath"
                    :alt="row.name"
                  />
                  <span v-else>{{ row.name?.slice(0, 1) }}</span>
                </div>

                <div class="pity-track" :class="[pityClass(row), { pending: row.pending }]" :style="{ '--pity-width': pityWidth(row) }">
                  <span class="pity-fill" />
                  <div class="pity-left">
                    <strong>{{ row.pulls_since_last }}</strong><em>抽</em>
                    <span v-if="isLucky(row)" class="lucky-tag">狗托</span>
                  </div>
                  <small :title="row.name">{{ row.name }}</small>
                </div>

                <time class="wish-date" :title="formatDate(row.time)">{{ monthDay(row.time) }}</time>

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
  { key: 'gold', name: '狗托 <10', shortName: '狗托', color: '#e59a1c' },
  { key: 'green', name: '欧 10–50', shortName: '欧', color: '#3ea876' },
  { key: 'yellow', name: '正常 51–70', shortName: '正常', color: '#e8a230' },
  { key: 'red', name: '非 >70', shortName: '非', color: '#eb5757' }
]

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
const manualUrl = ref('')
const manualPanels = ref([])
const statsPanels = ref([])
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
const currentAccount = computed(() => accounts.value.find(account => account.uid === selectedUid.value))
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
        counts: { gold: 0, green: 0, yellow: 0, red: 0 }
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
    return { ...five, fourStars: aggregateFourStars(intervalFourStars) }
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

watch(luckStats, () => {
  if (!luckStats.value.total) {
    disposeLuckChart()
    return
  }
  if (statsPanels.value.includes('luck')) renderLuckChart()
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
    showError('欧非统计加载失败', error)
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

function poolTotal(pool) {
  return summary.value.pools?.find(item => item.pool === pool)?.total ?? 0
}

function poolLabel(pool) {
  return poolOptions.find(item => item.value === Number(pool))?.label || `类型 ${pool}`
}

function normalizedPool(pool) {
  return Number(pool) === 400 ? 301 : Number(pool)
}

function luckBandKey(pulls) {
  if (pulls < 10) return 'gold'
  if (pulls <= 50) return 'green'
  if (pulls <= 70) return 'yellow'
  return 'red'
}

function luckGrade(average) {
  const band = luckBands.find(item => item.key === luckBandKey(average))
  return band?.shortName || '—'
}

function luckGradeClass(average) {
  return `luck-grade luck-grade-${luckBandKey(average)}`
}

function handleLuckPanelChange(keys) {
  const activeKeys = Array.isArray(keys) ? keys : [keys]
  if (activeKeys.includes('luck')) renderLuckChart()
}

async function renderLuckChart() {
  if (!statsPanels.value.includes('luck') || !luckStats.value.total) return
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
      borderColor: isDark.value ? 'rgba(255, 255, 255, 0.14)' : '#ff99cc',
      textStyle: { color: isDark.value ? '#f5f5f7' : '#9c1c54', fontSize: 12 },
      formatter(params) {
        const row = rows[params[0]?.dataIndex]
        if (!row) return ''
        const lines = [`<b style="color:${isDark.value ? '#f5f5f7' : '#ff2a7f'}">${row.poolName}</b> · ${row.total} 金 · 平均 ${row.average.toFixed(1)} 抽`]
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
  if (pulls < 10) return 'pity-gold'
  if (pulls <= 50) return 'pity-green'
  if (pulls <= 70) return 'pity-yellow'
  return 'pity-red'
}

function isLucky(item) {
  return !item.pending && (Number(item.pulls_since_last) || 0) < 10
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
/* ==== 全局波点与环境光斑背景 ==== */
.gacha-page {
  position: relative;
  min-height: 100vh;
  color: #d81b60;
  background-color: #ffecf5;
  background-image: radial-gradient(#ffcce6 2px, transparent 2px);
  background-size: 20px 20px;
  font-family: 'Comic Sans MS', 'Microsoft YaHei', 'PingFang SC', sans-serif;
  overflow-x: hidden;
  padding-bottom: 56px;
}

.ambient-bg {
  position: fixed;
  inset: 0;
  pointer-events: none;
  z-index: 0;
  overflow: hidden;
}

.ambient-orb {
  position: absolute;
  border-radius: 50%;
  filter: blur(56px);
  opacity: 0.65;
}

.orb-1 {
  width: 380px;
  height: 380px;
  top: -90px;
  left: -60px;
  background: radial-gradient(circle, #ff99cc 0%, rgba(255, 153, 204, 0) 72%);
}

.orb-2 {
  width: 440px;
  height: 440px;
  top: 24%;
  right: -120px;
  background: radial-gradient(circle, #ffb3d9 0%, rgba(255, 179, 217, 0) 72%);
}

.orb-3 {
  width: 400px;
  height: 400px;
  bottom: -100px;
  left: 20%;
  background: radial-gradient(circle, #ffd6e7 0%, rgba(255, 214, 231, 0) 72%);
}

/* ==== 顶部玻璃横幅 ==== */
.page-header {
  position: relative;
  z-index: 2;
  width: 92%;
  max-width: 1120px;
  margin: 0 auto 20px;
  overflow: hidden;
  border-radius: 0 0 32px 32px;
  border: 2px solid rgba(255, 255, 255, 0.85);
  border-top: none;
  box-shadow:
    0 10px 30px rgba(255, 105, 180, 0.2),
    inset 0 -1px 0 rgba(255, 255, 255, 0.8);
}

.header-bg {
  position: absolute;
  inset: 0;
  background:
    linear-gradient(135deg, rgba(255, 153, 204, 0.72), rgba(255, 240, 247, 0.8)),
    radial-gradient(circle at 80% 20%, rgba(255, 255, 255, 0.92), transparent 36%);
  backdrop-filter: blur(16px) saturate(150%);
  -webkit-backdrop-filter: blur(16px) saturate(150%);
}

.header-glow {
  position: absolute;
  width: 260px;
  height: 260px;
  border-radius: 999px;
  filter: blur(12px);
}

.glow-a {
  left: -60px;
  top: -70px;
  background: rgba(255, 102, 163, 0.32);
}

.glow-b {
  right: -70px;
  bottom: -90px;
  background: rgba(255, 255, 255, 0.75);
}

.header-content {
  position: relative;
  z-index: 2;
  display: grid;
  grid-template-columns: 124px 1fr auto;
  align-items: center;
  gap: 16px;
  padding: 22px 26px;
  text-align: center;
}

.title-block {
  min-width: 0;
}

.header-kicker {
  margin: 0 0 4px;
  color: #ff4d94;
  font-size: 12px;
  font-weight: 900;
  letter-spacing: 2px;
}

.header-title {
  margin: 0;
  color: #ff2a7f;
  font-size: 2rem;
  font-weight: 900;
  line-height: 1.2;
  text-shadow: 0 2px 6px rgba(255, 255, 255, 0.85);
}

.header-subtitle {
  display: inline-block;
  margin: 6px 0 0;
  padding: 3px 14px;
  border-radius: 999px;
  color: #d81b60;
  background: rgba(255, 255, 255, 0.68);
  border: 1px solid rgba(255, 255, 255, 0.88);
  font-size: 12px;
  font-weight: 800;
}

.nav-btn,
.sync-btn,
.mys-sync-btn {
  min-height: 40px;
  padding: 8px 14px;
  border-radius: 16px;
  border: 1px solid rgba(255, 153, 204, 0.85);
  background: rgba(255, 245, 250, 0.82);
  color: #ff3385;
  font-size: 13px;
  font-weight: 900;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  white-space: nowrap;
  box-shadow:
    0 4px 12px rgba(255, 105, 180, 0.16),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
  transition: transform 0.2s ease, box-shadow 0.2s ease, background 0.2s ease;
}

.sync-btn {
  background: linear-gradient(135deg, #ff85b8 0%, #ff4d94 100%);
  color: #fff;
  border-color: rgba(255, 255, 255, 0.75);
}

.nav-btn:hover,
.sync-btn:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 8px 20px rgba(255, 105, 180, 0.26);
}

.sync-btn:disabled {
  opacity: 0.65;
  cursor: not-allowed;
}

.mys-sync-btn { background: rgba(255, 245, 250, 0.82); color: #d81b60; }

.toolbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.uid-select {
  width: 196px;
}

.uid-select :deep(.ant-select-selector) {
  height: 40px !important;
  border-radius: 16px !important;
  border: 1.5px solid rgba(255, 153, 204, 0.85) !important;
  background: rgba(255, 255, 255, 0.82) !important;
  box-shadow: 0 4px 12px rgba(255, 105, 180, 0.12) !important;
  display: flex;
  align-items: center;
}

.uid-select :deep(.ant-select-selection-item) {
  color: #d81b60 !important;
  font-weight: 800;
  line-height: 36px !important;
}

/* ==== 主容器与通用玻璃拟态面板 ==== */
.page-shell {
  position: relative;
  z-index: 2;
  width: 92%;
  max-width: 1120px;
  margin: 0 auto;
}

.glass-panel {
  border-radius: 24px;
  border: 2px solid rgba(255, 255, 255, 0.82);
  background: linear-gradient(145deg, rgba(255, 255, 255, 0.72), rgba(255, 240, 247, 0.56));
  box-shadow:
    0 10px 32px rgba(255, 105, 180, 0.14),
    inset 0 1px 1px rgba(255, 255, 255, 0.95);
  backdrop-filter: blur(16px) saturate(160%);
  -webkit-backdrop-filter: blur(16px) saturate(160%);
}

.status-alert {
  margin-bottom: 14px;
  border-radius: 18px !important;
  backdrop-filter: blur(12px);
}

/* 米游社选择弹窗延续祈愿页的玻璃卡片与粉色操作强调。 */
.mys-sync-toolbar { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 14px; }
.mys-account-list { display: grid; gap: 10px; max-height: min(58vh, 560px); overflow: auto; padding: 2px; }
.mys-account-card { min-width: 0; padding: 14px; border: 1px solid rgba(255, 153, 204, .45); border-radius: 16px; background: rgba(255, 255, 255, .56); }
.mys-account-card.unavailable { opacity: .66; filter: grayscale(.35); }
.mys-account-heading, .mys-role-row, .mys-no-roles, .mys-unavailable-note { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.mys-account-heading > div, .mys-role-row > span { display: grid; gap: 3px; min-width: 0; }
.mys-account-heading span, .mys-role-row small, .mys-no-roles span, .mys-unavailable-note span { color: #9b6680; font-size: 12px; overflow-wrap: anywhere; }
.mys-role-list { display: grid; gap: 7px; margin-top: 12px; }
.mys-role-row { padding: 9px 10px; border-radius: 12px; background: rgba(255, 235, 245, .72); }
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
  color: #d81b60 !important;
}

.manual-panel :deep(.ant-collapse-expand-icon) {
  color: #ff4d94 !important;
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
  color: #ff2a7f;
  font-size: 13px;
  font-weight: 900;
}

.manual-hint {
  color: #b54d7d;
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
  border-radius: 14px;
  border: 1.5px solid rgba(255, 153, 204, 0.8);
  background: rgba(255, 255, 255, 0.85);
}

.primary-pill-btn {
  height: 40px;
  padding: 0 18px;
  border: none;
  border-radius: 14px;
  background: linear-gradient(135deg, #ff99cc 0%, #ff4d94 100%);
  color: #fff;
  font-size: 13px;
  font-weight: 900;
  cursor: pointer;
  box-shadow: 0 4px 12px rgba(255, 105, 180, 0.25);
  transition: transform 0.18s ease, box-shadow 0.18s ease;
}

.primary-pill-btn:hover:not(:disabled) {
  transform: translateY(-1px);
  box-shadow: 0 6px 16px rgba(255, 105, 180, 0.34);
}

.primary-pill-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

/* ==== 卡池筛选胶囊导航 ==== */
.pool-tabs {
  display: flex;
  gap: 8px;
  padding: 8px;
  margin-bottom: 16px;
  overflow-x: auto;
  border-radius: 22px;
  scrollbar-width: none;
}

.pool-tabs::-webkit-scrollbar {
  display: none;
}

.pool-tab-btn {
  flex: 1 0 auto;
  min-width: 82px;
  padding: 9px 14px;
  border: 1px solid transparent;
  border-radius: 15px;
  background: transparent;
  color: #b54d7d;
  font-size: 13px;
  font-weight: 800;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  transition: all 0.2s ease;
}

.pool-tab-btn:hover {
  background: rgba(255, 255, 255, 0.65);
  color: #ff2a7f;
}

.pool-tab-btn.active {
  background: linear-gradient(135deg, #ff85b8 0%, #ff4d94 100%);
  color: #fff;
  box-shadow: 0 6px 16px rgba(255, 77, 148, 0.28);
}

.pool-count {
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 900;
  background: rgba(255, 102, 163, 0.14);
  color: #d81b60;
}

.pool-tab-btn.active .pool-count {
  background: rgba(255, 255, 255, 0.28);
  color: #fff;
}

/* ==== 四宫格统计概览 ==== */
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 16px;
}

.kpi-card {
  padding: 14px 16px;
  border-radius: 20px;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 4px;
  transition: transform 0.2s ease, box-shadow 0.2s ease;
}

.kpi-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 12px 28px rgba(255, 105, 180, 0.2);
}

.kpi-label {
  color: #d95d93;
  font-size: 12px;
  font-weight: 800;
}

.kpi-value {
  color: #c2185b;
  font-size: 21px;
  font-weight: 900;
  line-height: 1.25;
}

.kpi-card.is-gold .kpi-value {
  color: #d48806;
}

.kpi-card.is-purple .kpi-value {
  color: #722ed1;
}

.kpi-time-text {
  font-size: 14px;
  color: #b54d7d;
  word-break: break-all;
}

/* ==== 欧非统计图表卡片 ==== */
.luck-card {
  margin-bottom: 18px;
  padding: 2px 16px;
  border-radius: 22px;
}

.luck-panel :deep(.ant-collapse-item) {
  border: 0;
}

.luck-panel :deep(.ant-collapse-header) {
  align-items: center !important;
  min-height: 46px;
  padding: 10px 2px !important;
  color: #d81b60 !important;
}

.luck-panel :deep(.ant-collapse-expand-icon) {
  color: #ff4d94 !important;
}

.luck-panel :deep(.ant-collapse-content-box) {
  padding: 4px 0 14px !important;
}

.luck-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-width: 0;
  width: 100%;
}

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
  color: #ff2a7f;
}

.luck-sub {
  min-width: 0;
  overflow: hidden;
  color: #b54d7d;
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

.luck-grade-gold {
  color: #ad6800;
  background: rgba(255, 241, 184, 0.9);
}

.luck-grade-green {
  color: #237804;
  background: rgba(217, 247, 190, 0.9);
}

.luck-grade-yellow {
  color: #ad8b00;
  background: rgba(255, 251, 143, 0.9);
}

.luck-grade-red {
  color: #cf1322;
  background: rgba(255, 204, 199, 0.9);
}

.luck-chart-shell {
  width: 100%;
  padding-top: 6px;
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
  grid-template-columns: 54px minmax(0, 1fr);
  grid-template-rows: 46px 36px;
  gap: 8px 12px;
  padding: 12px 14px;
  border-radius: 20px;
  transition: transform 0.2s ease, box-shadow 0.2s ease, border-color 0.2s ease;
}

.wish-entry:hover {
  transform: translateY(-2px);
  border-color: rgba(255, 153, 204, 0.95);
  box-shadow: 0 12px 28px rgba(255, 105, 180, 0.2);
}

.wish-entry.is-pending {
  border-style: dashed;
  border-color: rgba(255, 128, 171, 0.85);
}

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
  grid-row: 1;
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
  color: #ff2a7f;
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
  grid-column: 2;
  grid-row: 1;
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
  min-width: 64px;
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

.pity-gold .pity-fill {
  background-color: #e59a1c;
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

.lucky-tag {
  margin-left: 8px;
  padding: 2px 7px;
  color: #874d00;
  font-size: 11px;
  font-weight: 900;
  line-height: 1.2;
  background: #fff1b8;
  border: 1px solid rgba(255, 255, 255, 0.9);
  border-radius: 999px;
  text-shadow: none;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.12);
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
  grid-column: 1;
  grid-row: 2;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #b54d7d;
  background: rgba(255, 255, 255, 0.62);
  border: 1px solid rgba(255, 182, 193, 0.55);
  border-radius: 10px;
  font-size: 12px;
  font-weight: 900;
}

.four-star-strip {
  grid-column: 2;
  grid-row: 2;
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
  color: #ff2a7f;
  font-size: 18px;
  font-weight: 900;
}

.empty-state p {
  margin: 0;
  color: #b54d7d;
  font-size: 13px;
}

/* ==== 电脑端双列 Bento 网格适配 (≥ 960px) ==== */
@media (min-width: 960px) {
  .wish-list {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px;
  }
}

/* ==== 手机端紧凑美学适配 (≤ 680px) ==== */
@media (max-width: 680px) {
  .gacha-page {
    padding-bottom: 36px;
  }

  .page-header {
    width: 94%;
    border-radius: 0 0 24px 24px;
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
    width: 94%;
  }

  .manual-card {
    padding: 0 10px;
    border-radius: 18px;
  }

  .manual-hint {
    display: none;
  }

  .pool-tabs {
    padding: 6px;
    gap: 4px;
    border-radius: 18px;
  }

  .pool-tab-btn {
    min-width: 68px;
    padding: 7px 10px;
    font-size: 12px;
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

  .kpi-time-text {
    font-size: 12px;
  }

  .luck-card {
    padding: 0 12px;
    border-radius: 18px;
  }

  .wish-entry {
    grid-template-columns: 48px minmax(0, 1fr);
    grid-template-rows: 44px 34px;
    gap: 7px 9px;
    padding: 10px 11px;
    border-radius: 18px;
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

  .lucky-tag {
    margin-left: 5px;
    padding: 1px 5px;
    font-size: 10px;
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
html[data-theme="dark"] .gacha-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) { color-scheme: dark; background: var(--abgi-surface); color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) .ant-modal-content { background: var(--abgi-surface); color: var(--abgi-text); border: 1px solid var(--abgi-border); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) :is(.ant-modal-title, .mys-account-card, .mys-role-row) { color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) .mys-account-card { background: var(--abgi-surface-2); border-color: var(--abgi-border); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) .mys-role-row { background: rgba(255,255,255,.06); }
html[data-theme="dark"] .ant-modal:has(.mys-account-list) :is(.mys-account-heading span, .mys-role-row small, .mys-no-roles span, .mys-unavailable-note span) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gacha-page :is(.ambient-orb, .header-glow) { background: none; }
html[data-theme="dark"] .gacha-page :is(.page-header, .header-bg, .glass-panel) { background: var(--abgi-surface); backdrop-filter: blur(20px) saturate(180%); -webkit-backdrop-filter: blur(20px) saturate(180%); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .gacha-page :is(.header-kicker, .manual-hint, .kpi-label, .kpi-time-text, .luck-sub, .luck-empty, .no-four-star, .empty-state p) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gacha-page :is(.header-title, .manual-badge, .luck-heading strong, .kpi-value, .empty-state h2, .year-divider) { color: var(--abgi-text); text-shadow: none; }
html[data-theme="dark"] .gacha-page :is(.header-subtitle, .year-divider span, .wish-date, .luck-grade, .nav-btn, .sync-btn, .primary-pill-btn, .pool-count) { background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .gacha-page .pool-tab-btn { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gacha-page :is(.pool-tab-btn:hover, .pool-tab-btn.active, .pool-tab-btn.active .pool-count, .nav-btn:hover, .sync-btn:hover:not(:disabled), .primary-pill-btn:hover:not(:disabled)) { background: var(--abgi-border); border-color: var(--abgi-border); color: var(--abgi-text); box-shadow: none; }
html[data-theme="dark"] .gacha-page .pool-tab-btn.active { border-color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gacha-page .kpi-card:hover { box-shadow: none; }
html[data-theme="dark"] .gacha-page :is(.manual-panel, .luck-panel) :is(.ant-collapse-header, .ant-collapse-expand-icon),
html[data-theme="dark"] .gacha-page .uid-select .ant-select-selection-item { color: var(--abgi-text) !important; }
html[data-theme="dark"] .gacha-page :is(.uid-select .ant-select-selector, .manual-input.ant-input-affix-wrapper, .manual-input .ant-input-affix-wrapper) { background: var(--abgi-surface-2) !important; border-color: var(--abgi-field-border) !important; box-shadow: none !important; }
html[data-theme="dark"] .gacha-page .luck-chart-shell { border-color: var(--abgi-border); }
html[data-theme="dark"] .gacha-page .year-divider::before,
html[data-theme="dark"] .gacha-page .year-divider::after { background: var(--abgi-field-border); }

/* 将稀有度和运气用前景色标记，进度条改用能承载浅色文字的深灰填充。 */
html[data-theme="dark"] .gacha-page :is(.five-portrait, .four-portrait, .pity-track, .pity-track small, .four-portrait b, .lucky-tag) { background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .gacha-page .wish-entry:is(:hover, .is-pending) { border-color: var(--abgi-border); box-shadow: none; }
html[data-theme="dark"] .gacha-page :is(.is-gold .kpi-value, .luck-grade-gold, .lucky-tag, .five-portrait) { color: #ff9f0a; }
html[data-theme="dark"] .gacha-page :is(.is-purple .kpi-value, .four-portrait) { color: #bf8cff; }
html[data-theme="dark"] .gacha-page .luck-grade-green { color: #30d158; }
html[data-theme="dark"] .gacha-page .luck-grade-yellow { color: #ff9f0a; }
html[data-theme="dark"] .gacha-page .luck-grade-red { color: #ff6961; }
html[data-theme="dark"] .gacha-page .pity-red .pity-fill { background: rgba(255, 59, 48, 0.16); }
html[data-theme="dark"] .gacha-page .pity-yellow .pity-fill { background: rgba(255, 149, 0, 0.18); }
html[data-theme="dark"] .gacha-page .pity-green .pity-fill { background: rgba(52, 199, 89, 0.16); }
html[data-theme="dark"] .gacha-page .pity-gold .pity-fill { background: rgba(255, 204, 0, 0.22); }

/* 玻璃面板与选中状态共享Apple 主题，输入框保留独立的深灰底色。 */
html[data-theme="dark"] .gacha-page :is(.page-header, .header-bg, .glass-panel) { backdrop-filter: blur(20px) saturate(180%); -webkit-backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .gacha-page :is(.pool-tab-btn:hover, .nav-btn:hover) { background: var(--abgi-surface-hover); border-color: var(--abgi-border); color: var(--abgi-accent-text); }
html[data-theme="dark"] .gacha-page :is(.pool-tab-btn.active, .pool-tab-btn.active .pool-count) { background: var(--abgi-accent-soft); border-color: var(--abgi-accent); color: var(--abgi-accent-text); }
html[data-theme="dark"] .gacha-page :is(.sync-btn, .primary-pill-btn, .sync-btn:hover:not(:disabled), .primary-pill-btn:hover:not(:disabled)) { background: var(--abgi-accent); border-color: var(--abgi-accent); color: var(--abgi-text); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .gacha-page .kpi-card:hover,
html[data-theme="dark"] .gacha-page .wish-entry:is(:hover, .is-pending) { box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .gacha-page .wish-entry:is(:hover, .is-pending) { border-color: var(--abgi-accent-text); }
html[data-theme="dark"] .gacha-page :is(.uid-select .ant-select-selector, .manual-input.ant-input-affix-wrapper, .manual-input .ant-input-affix-wrapper) { background: var(--abgi-field) !important; border-color: var(--abgi-field-border) !important; }
html[data-theme="dark"] .gacha-page .luck-chart-shell { border-color: var(--abgi-border); }
html[data-theme="dark"] .gacha-page .year-divider::before,
html[data-theme="dark"] .gacha-page .year-divider::after { background: var(--abgi-separator); }
</style>
