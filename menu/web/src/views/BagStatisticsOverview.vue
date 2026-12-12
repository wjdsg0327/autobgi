<template>
  <div class="bag-page bag-overview-page" :class="{ 'is-monochrome': isMonochromeMode }">
    <div class="bag-shell">
      <!-- 总览页保留背包统计的返回路径和主题切换，避免用户迷失在独立页面中。 -->
      <nav class="bag-nav" aria-label="我的关注总览导航">
        <div class="nav-location">
          <button type="button" class="back-btn" aria-label="返回背包统计" @click="goBackStatistics"><ArrowLeftOutlined /></button>
          <span class="nav-product">AutoBGI</span>
          <span class="nav-divider" aria-hidden="true">/</span>
          <span>我的关注总览</span>
        </div>
        <div class="nav-actions">
          <a-button @click="goBackStatistics">返回背包统计</a-button>
          <a-button class="theme-button" :aria-pressed="isMonochromeMode" :title="isMonochromeMode ? '切换到粉色模式' : '切换到黑白模式'" @click="toggleThemeMode">
            <template #icon><BgColorsOutlined /></template>
            <span class="theme-button-label">{{ isMonochromeMode ? '粉色模式' : '黑白模式' }}</span>
          </a-button>
          <a-button :loading="isLoading || bagScanAccountsLoading" @click="refreshOverview">
            <template #icon><ReloadOutlined /></template>刷新总览
          </a-button>
        </div>
      </nav>

      <!-- 页头说明总览数据来自关注材料的最近两次记录。 -->
      <header class="bag-hero overview-hero">
        <div class="hero-copy">
          <div class="hero-title-row"><h1>我的关注总览</h1><span class="hero-seal">最近变化</span></div>
          <p>查看关注材料的当前数量和最近变化</p>
          <div class="hero-links">
            <button type="button" @click="goBackStatistics">返回材料卡片<RightOutlined /></button>
            <span aria-hidden="true"></span>
            <span>默认显示全部关注材料</span>
          </div>
        </div>
        <div class="hero-art" aria-hidden="true"></div>
      </header>

      <main class="bag-workspace">
        <!-- 扫描账户沿用背包统计页的选择规则，切换后只重新加载对应账户数据。 -->
        <section class="bag-account-panel" aria-label="背包扫描账户">
          <div class="bag-account-controls">
            <label for="overview-bag-account">扫描账户</label>
            <a-select
              id="overview-bag-account"
              :value="bagScanAccountsReady && selectedBagAccount !== null ? selectedBagAccount : undefined"
              :loading="bagScanAccountsLoading"
              :disabled="bagScanAccountsLoading || !bagScanAccounts.length"
              placeholder="暂无扫描账户"
              aria-label="选择背包扫描账户"
              popup-class-name="bag-select-popup"
              class="bag-account-select"
              @change="changeBagScanAccount"
            >
              <a-select-option v-for="account in bagScanAccounts" :key="account.account" :value="account.account">{{ account.label }}</a-select-option>
            </a-select>
            <a-button :loading="bagScanAccountsLoading" @click="loadBagScanAccounts"><template #icon><ReloadOutlined /></template>刷新账户</a-button>
          </div>
          <p>切换账户后重新加载对应数据。</p>
          <a-alert v-if="bagScanAccountsError" type="error" show-icon :message="bagScanAccountsError" />
        </section>

        <a-alert v-if="bagDataError" class="bag-data-error" type="error" show-icon :message="bagDataError">
          <template #action><a-button size="small" @click="loadData">重试</a-button></template>
        </a-alert>

        <a-spin :spinning="isLoading">
          <a-empty v-if="!isLoading && !bagDataError && overviewRows.length === 0" description="还没有关注材料，请返回背包统计长按材料卡添加">
            <a-button type="primary" @click="goBackStatistics">返回背包统计</a-button>
          </a-empty>
          <div v-else-if="!isLoading && !bagDataError" class="overview-table-wrap" role="region" aria-label="我的关注数量总览" tabindex="0">
            <table class="overview-table">
              <thead>
                <tr>
                  <th>材料</th>
                  <th>当前数量</th>
                  <th>最近变化</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in overviewRows" :key="row.orderKey">
                  <td class="overview-material-cell">
                    <strong>{{ row.displayName }}</strong>
                  </td>
                  <td>
                    <template v-if="row.latest">
                      <strong class="overview-number">{{ formatNumber(row.latest.num, row.isExternalScript) }}</strong>
                    </template>
                    <span v-else class="overview-placeholder">—</span>
                  </td>
                  <td>
                    <strong v-if="row.latestChange !== null" class="overview-change" :class="deltaClass(row.latestChange)">{{ formatDelta(row.latestChange, row.isExternalScript) }}</strong>
                    <span v-else class="overview-placeholder">—</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </a-spin>

        <footer class="workspace-footer"><span>变化量 = 本次记录 − 上次记录</span><span>AutoBGI · 旅行者札记</span></footer>
      </main>
    </div>
  </div>
</template>

<script>
import { apiMethods } from '@/utils/api'
import { message } from 'ant-design-vue'
import {
  ArrowLeftOutlined,
  BgColorsOutlined,
  ReloadOutlined,
  RightOutlined
} from '@ant-design/icons-vue'
import { formatNumber, formatDelta, deltaClass } from '@/utils/bagFormatters'
import { buildOverviewRows } from '@/utils/bagStatisticsOverview'

// 总览页和背包统计页共享主题与扫描账户存储键。
const BAG_THEME_STORAGE_KEY = 'autobgi_bag_theme'
const BAG_ACCOUNT_STORAGE_KEY = 'autobgi_bag_statistics_account'

// 主题读取失败时使用粉色模式，避免浏览器禁用存储导致页面无法渲染。
const readThemeMode = () => {
  try {
    return localStorage.getItem(BAG_THEME_STORAGE_KEY) === 'mono' ? 'mono' : 'pink'
  } catch (error) {
    return 'pink'
  }
}

export default {
  name: 'BagStatisticsOverview',
  components: { ArrowLeftOutlined, BgColorsOutlined, ReloadOutlined, RightOutlined },
  data() {
    return {
      // 记录和关注偏好分开保存，接口返回较慢时表格仍能展示加载状态。
      items: [],
      followedMaterialKeys: [],
      themeMode: readThemeMode(),
      bagScanAccounts: [],
      selectedBagAccount: typeof this.$route.query.bagAccount === 'string' ? this.$route.query.bagAccount : null,
      bagScanAccountsLoading: false,
      bagScanAccountsReady: false,
      bagScanAccountsError: '',
      bagDataError: '',
      isLoading: true,
      bagPageDisposed: false,
      bagAccountRequestId: 0,
      bagDataRequestId: 0
    }
  },
  computed: {
    isMonochromeMode() {
      return this.themeMode === 'mono'
    },
    overviewRows() {
      return buildOverviewRows(this.items, this.followedMaterialKeys)
    }
  },
  async mounted() {
    this.loadThemeMode()
    await Promise.all([this.loadBagScanAccounts(), this.loadBagStatisticsPreference()])
  },
  beforeUnmount() {
    // 页面离开后让未完成请求失效，避免旧账户结果覆盖新页面状态。
    this.bagPageDisposed = true
    this.bagAccountRequestId += 1
    this.bagDataRequestId += 1
    this.clearThemeClass()
  },
  methods: {
    formatNumber,
    formatDelta,
    deltaClass,
    loadThemeMode() {
      this.themeMode = readThemeMode()
      this.applyThemeClass()
    },
    applyThemeClass() {
      document.documentElement.classList.toggle('bag-statistics-mono-theme', this.isMonochromeMode)
      document.body?.classList.toggle('bag-monochrome-theme', this.isMonochromeMode)
    },
    clearThemeClass() {
      document.documentElement.classList.remove('bag-statistics-mono-theme')
      document.body?.classList.remove('bag-monochrome-theme')
    },
    toggleThemeMode() {
      this.themeMode = this.isMonochromeMode ? 'pink' : 'mono'
      try {
        localStorage.setItem(BAG_THEME_STORAGE_KEY, this.themeMode)
      } catch (error) {
        // 浏览器禁用本地存储时仍保留本次页面内的主题切换。
      }
      this.applyThemeClass()
    },
    async loadBagStatisticsPreference() {
      try {
        const response = await apiMethods.getBagStatisticsPreference()
        const preference = response?.data || response || {}
        this.followedMaterialKeys = Array.isArray(preference.followedMaterialKeys)
          ? [...new Set(preference.followedMaterialKeys.map(String).map(item => item.trim()).filter(Boolean))]
          : []
      } catch (error) {
        this.followedMaterialKeys = []
        message.warning('加载我的关注失败，请稍后重试')
      }
    },
    async loadBagScanAccounts() {
      const requestId = ++this.bagAccountRequestId
      this.bagDataRequestId += 1
      this.bagScanAccountsLoading = true
      this.bagScanAccountsReady = false
      this.bagScanAccountsError = ''
      this.bagDataError = ''
      try {
        const response = await apiMethods.getBagScanAccounts()
        if (this.bagPageDisposed || requestId !== this.bagAccountRequestId) return
        const seen = new Set()
        this.bagScanAccounts = (Array.isArray(response?.accounts) ? response.accounts : [])
          .filter(account => typeof account?.account === 'string' && !seen.has(account.account) && seen.add(account.account))
          .map(account => ({ account: account.account, label: String(account.label || account.account || '未命名账户（根目录）') }))
        let savedAccount = this.selectedBagAccount
        if (savedAccount === null) {
          try {
            savedAccount = localStorage.getItem(BAG_ACCOUNT_STORAGE_KEY)
          } catch (error) {
            // 禁用存储时使用服务端默认账户。
          }
        }
        const savedExists = savedAccount !== null && this.bagScanAccounts.some(account => account.account === savedAccount)
        const defaultAccount = this.bagScanAccounts.find(account => account.account === response?.defaultAccount) || this.bagScanAccounts[0]
        this.selectedBagAccount = savedExists ? savedAccount : defaultAccount?.account ?? null
        this.rememberBagScanAccount()
        this.bagScanAccountsReady = true
        await this.loadData()
      } catch (error) {
        if (this.bagPageDisposed || requestId !== this.bagAccountRequestId) return
        this.bagScanAccounts = []
        this.bagScanAccountsError = error?.message || error?.error || '扫描账户加载失败，请刷新账户重试'
        this.items = []
        this.isLoading = false
      } finally {
        if (!this.bagPageDisposed && requestId === this.bagAccountRequestId) this.bagScanAccountsLoading = false
      }
    },
    rememberBagScanAccount() {
      try {
        if (this.selectedBagAccount === null) localStorage.removeItem(BAG_ACCOUNT_STORAGE_KEY)
        else localStorage.setItem(BAG_ACCOUNT_STORAGE_KEY, this.selectedBagAccount)
      } catch (error) {
        // 本地存储不可用时只保留页面内账户选择。
      }
    },
    async changeBagScanAccount(account) {
      if (!this.bagScanAccountsReady || !this.bagScanAccounts.some(item => item.account === account)) return
      this.selectedBagAccount = account
      this.rememberBagScanAccount()
      await this.loadData()
    },
    async loadData() {
      if (!this.bagScanAccountsReady || this.bagPageDisposed) return
      const requestId = ++this.bagDataRequestId
      this.isLoading = true
      this.bagDataError = ''
      try {
        const response = await apiMethods.getBagStatistics(this.selectedBagAccount === null ? undefined : this.selectedBagAccount)
        if (this.bagPageDisposed || requestId !== this.bagDataRequestId) return
        this.items = Array.isArray(response) ? response : []
      } catch (error) {
        if (this.bagPageDisposed || requestId !== this.bagDataRequestId) return
        this.items = []
        this.bagDataError = error?.message || error?.error || '加载背包统计失败，请重试或刷新账户'
      } finally {
        if (!this.bagPageDisposed && requestId === this.bagDataRequestId) this.isLoading = false
      }
    },
    async refreshOverview() {
      await Promise.all([this.loadBagScanAccounts(), this.loadBagStatisticsPreference()])
    },
    goBackStatistics() {
      const query = this.selectedBagAccount === null ? { sourceFilter: 'followed' } : { sourceFilter: 'followed', bagAccount: this.selectedBagAccount }
      this.$router.push({ path: '/BagStatistics', query })
    }
  }
}
</script>

<style src="@/assets/bag-statistics.css"></style>
<style src="@/assets/bag-statistics-overview.css"></style>
