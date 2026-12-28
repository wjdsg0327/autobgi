<template>
  <main class="mora-page">
    <div class="mora-ambient-bg" aria-hidden="true"></div>
    <div class="mora-shell mora-view-shell">
      <!-- 主工具栏承接角色选择、筛选、同步进度和常用操作。 -->
      <MoraleHeaderToolbar
        :report-title="reportTitle"
        :result-range-text="resultRangeText"
        :mys-selection="mysSelection"
        :filter-type="filters.type"
        :filter-date="filters.date"
        :refresh-hour="refreshHour"
        :year-options="yearOptions"
        :is-loading="isLoading"
        :is-updating="isUpdating"
        :is-exporting="isExportingMorale"
        :week-trend-loading="weekTrendLoading"
        :summary-loading="summaryLoading"
        :search-error="maskRoleText(searchError)"
        :update-panel-visible="updatePanelVisible"
        :update-stage="updateStage"
        :update-flow-badge="updateFlowBadge"
        :update-flow-subtitle="updateFlowSubtitle"
        :update-metrics="updateMetrics"
        @back="goBack"
        @update:mysSelection="mysSelection = $event"
        @change-mys="changeMysSelection"
        @manage-mys="goMysAccounts"
        @change-type="onTypeChange"
        @change-date="onDateChange"
        @change-refresh-hour="onRefreshHourChange"
        @reset="resetFilters"
        @sync="updateMoraleRecord"
        @open-trend="openWeekTrend"
        @open-summary="openPeriodSummary"
        @export="exportToExcel"
        @open-help="usageHelpVisible = true"
      />

      <!-- Bento 收益卡只接收主查询与来源分类的展示数据。 -->
      <MoraleOverviewBento
        :main-income-amount="mainIncomeAmount"
        :main-income-amount-class="mainIncomeAmountClass"
        :raw-total-formatted="formatMorale(filteredTotalMorale)"
        :total-source-count="Number(incomeBookData.total_count || 0)"
        :previous-period-change="previousPeriodChange"
        :is-loading="isLoading || isIncomeBookLoading"
        :source-category-rows="sourceCategoryRows"
        :source-metric-cards="sourceMetricCards"
        :elite-morale-breakdown="eliteMoraleBreakdown"
        :other-morale-breakdown="otherMoraleBreakdown"
      />

      <!-- 只有用户点击顶栏入口后才打开弹框并查询近七日收益。 -->
      <a-modal
        v-model:open="weekTrendVisible"
        title="最近 7 天摩拉收益"
        :width="760"
        :footer="null"
        centered
        wrap-class-name="mora-glass-modal mora-trend-modal"
        destroy-on-close
      >
        <MoraleTrendCard
          :open="weekTrendVisible"
          :is-dark="isDark"
          :loading="weekTrendLoading"
          :error="weekTrendErrorText"
          :points="weekTrendPoints"
          @refresh="loadWeekTrend"
        />
      </a-modal>

      <!-- 总结只在用户打开入口后按需加载，状态独立于主看板。 -->
      <MoralePeriodSummaryModal
        v-model:open="summaryVisible"
        :is-dark="isDark"
        :scope="summaryScope"
        :target-date="summaryDate"
        :year-options="yearOptions"
        :mys-selection="mysSelection"
        :loading="summaryLoading"
        :error="summaryErrorText"
        :summary="summaryData"
        @change-scope="onSummaryScopeChange"
        @change-date="onSummaryDateChange"
        @refresh="loadPeriodSummary"
      />

      <!-- 明细组件接收父级过滤后的记录，查询和业务展开逻辑仍由父视图处理。 -->
      <MoraleDetailLedger
        :expanded="detailExpanded"
        :target-date-label="detailTargetDate"
        :summary-text="todayDetailSummaryText"
        :loading="todayDetailLoading"
        :items="todayFilteredItems"
        :total-morale-formatted="formatMorale(todayFilteredTotalMorale)"
        :count-text="todayDetailCountText"
        :keyword="detailFilters.keyword"
        :action-filter="detailFilters.action"
        :monster-type-filter="detailFilters.monsterType"
        :action-options="todayActionOptions"
        :monster-tier-options="displayTiers"
        @toggle="toggleTodayDetail"
        @refresh="loadTodayDetails"
        @update:keyword="detailFilters.keyword = $event"
        @update:actionFilter="detailFilters.action = $event"
        @update:monsterTypeFilter="detailFilters.monsterType = $event"
      />
    </div>

    <!-- 帮助弹窗解释身份、日界线、后台同步和导出行为。 -->
    <a-modal
      v-model:open="usageHelpVisible"
      title="摩拉收益看板使用说明"
      :width="560"
      centered
      wrap-class-name="mora-glass-modal"
    >
      <ol class="mora-help-list">
        <li>先选择米游社账户中的原神角色；需要新增或刷新身份时，可从角色选择器进入账户管理。</li>
        <li>「4点刷新」按原神游戏日统计，凌晨 4 点前仍查询上一游戏日；「0点自然日」按本地自然日切分。</li>
        <li>「更新记录」会启动或接续后台同步任务，完成后刷新当前收益；近 7 日走势仅在点击入口后查询。</li>
        <li>「月/年总结」按需整理周期收益，可将总结保存为高清 PNG 海报。</li>
        <li>「导出」按当前角色、统计口径和日期下载 Excel 明细。</li>
      </ol>
      <template #footer>
        <a-button type="primary" @click="usageHelpVisible = false">我知道了</a-button>
      </template>
    </a-modal>
  </main>
</template>

<script>
import './morale/morale-liquid-glass.css'
import '@fontsource/outfit/400.css'
import '@fontsource/outfit/600.css'
import '@fontsource/outfit/700.css'
import '@fontsource/outfit/800.css'

import api from '@/utils/api'
import { maskRoleMessage } from '@/utils/mysPrivacy'
import { followMoraleJob } from '@/utils/moraleJobs'
import { message } from 'ant-design-vue'
import { markRaw } from 'vue'
import { useTheme } from '@/composables/useTheme'
import * as XLSX from 'xlsx'
import { INCOME_CATEGORY_META, MONSTER_TIERS } from './morale/moraleConstants'
import * as moraleFormatters from './morale/moraleFormatters.js'
import monsterMethods from './morale/monsterMethods'
import remarkMethods from './morale/remarkMethods'
import MoraleHeaderToolbar from './morale/MoraleHeaderToolbar.vue'
import MoraleOverviewBento from './morale/MoraleOverviewBento.vue'
import MoraleTrendCard from './morale/MoraleTrendCard.vue'
import MoraleDetailLedger from './morale/MoraleDetailLedger.vue'
import MoralePeriodSummaryModal from './morale/MoralePeriodSummaryModal.vue'
import { buildMoralePeriodSummary, getPreviousPeriodDate } from './morale/moraleSummaryBuilder.js'

export default {
  name: 'Morale',
  // 趋势和总结共用全站主题状态。
  setup() {
    const { isDark } = useTheme()
    return { isDark }
  },
  components: { MoraleHeaderToolbar, MoraleOverviewBento, MoraleTrendCard, MoraleDetailLedger, MoralePeriodSummaryModal },
  data() {
    return {
      filters: { type: 'today', date: this.getTodayDate() },
      mysSelection: null,
      refreshHour: 4,
      dayDateManuallySelected: false,
      resultData: null,
      incomeBook: null,
      searchError: '',
      isIncomeBookLoading: false,
      isLoading: false,
      isUpdating: false,
      isExportingMorale: false,
      searchRequestId: 0,
      comparisonRequestId: 0,
      previousTotalMorale: null,
      detailRequestId: 0,
      identityEpoch: 0,
      trendRequestId: 0,
      updateRequestId: 0,
      exportRequestId: 0,
      disposed: false,
      closeUpdateLoading: null,
      updateStage: 'idle',
      updateJob: null,
      updateAbortController: null,
      updateResult: null,
      updateError: '',
      usageHelpVisible: false,
      weekTrendVisible: false,
      weekTrendLoading: false,
      weekTrendError: '',
      weekTrendPoints: [],
      // 总结的弹框、期次和请求状态与已加载的看板筛选分开保存。
      summaryVisible: false,
      summaryScope: 'month',
      summaryDate: '',
      summaryLoading: false,
      summaryError: '',
      summaryData: null,
      summaryRequestId: 0,
      detailExpanded: false,
      todayDetailData: null,
      todayDetailLoading: false,
      activeTierType: '精英怪',
      detailFilters: { keyword: '', action: '', monsterType: '' }
    }
  },
  computed: {
    yearOptions() {
      // 年份选项由纯函数按当前年份生成，供顶栏本年筛选器使用。
      return this.getYearOptions()
    },
    filteredItems() {
      return this.resultData?.items || []
    },
    incomeBookData() {
      return this.incomeBook || {
        scope: this.getApiQueryType(),
        target_date: this.filters.date,
        total_count: 0,
        total_morale: 0,
        monster_count: 0,
        monster_morale: 0,
        elite_count: 0,
        elite_morale: 0,
        small_count: 0,
        small_morale: 0,
        chest_count: 0,
        chest_morale: 0,
        task_count: 0,
        task_morale: 0,
        other_count: 0,
        other_morale: 0,
        categories: [],
        actions: [],
        groups: [],
        tiers: []
      }
    },
    displayTiers() {
      const tierMap = new Map((this.incomeBookData.tiers || []).map(tier => [tier.type, tier]))
      return MONSTER_TIERS.map(meta => {
        const row = tierMap.get(meta.type) || {}
        return {
          ...meta,
          ...row,
          count: Number(row.count || 0),
          morale: Number(row.morale || 0),
          share: Number(row.share || 0),
          single_morale: Number(row.single_morale ?? meta.single_morale),
          amount_label: row.amount_label || meta.amount_label,
          description: meta.description
        }
      })
    },
    resultRangeText() {
      if (!this.resultData?.target_date) {
        return '选择日期后查看收益、击杀和构成'
      }
      const labels = {
        today: '今天明细',
        month: '按月观察',
        year: '按年观察'
      }
      // 日查询明确展示当前刷新口径的闭开时间范围。
      if (this.filters.type === 'today') {
        const startDate = this.resultData.target_date
        const endDate = this.nextDateKey(startDate)
        const hour = String(this.refreshHour).padStart(2, '0')
        return `${startDate} ${hour}:00 至 ${endDate} ${hour}:00（结束时间不含）`
      }
      return `${this.resultData.target_date} · ${labels[this.filters.type] || '收益观察'}`
    },
    reportTitle() {
      const raw = this.resultData?.target_date || this.filters.date || ''
      if (this.filters.type === 'today') {
        return raw === this.getQueryTodayDate() ? '今日收益札记' : `${raw}收益札记`
      }
      if (this.filters.type === 'month' && raw.includes('-')) {
        const [, month] = raw.split('-')
        return `${Number(month || 0) || ''}月收益札记`
      }
      return raw ? `${raw}年收益札记` : '摩拉收益札记'
    },
    sourceCategoryRows() {
      const categoryMap = new Map((this.incomeBookData.categories || []).map(category => [category.key, category]))
      return INCOME_CATEGORY_META.map(meta => {
        const row = categoryMap.get(meta.key) || {}
        return {
          ...meta,
          count: Number(row.count || 0),
          morale: Number(row.morale || 0),
          share: Number(row.share || 0)
        }
      }).filter(row => row.count > 0 || row.morale > 0 || ['monster', 'chest', 'task'].includes(row.key))
    },
    sourceMetricCards() {
      const other = this.sourceCategoryRows
        .filter(row => !['monster', 'chest', 'task'].includes(row.key))
        .reduce((total, row) => ({
          count: total.count + Number(row.count || 0),
          morale: total.morale + Number(row.morale || 0),
          share: total.share + Number(row.share || 0)
        }), { count: 0, morale: 0, share: 0 })
      return [
        {
          key: 'monster',
          label: '总怪',
          note: '怪物击杀',
          unit: '只',
          count: Number(this.incomeBookData.monster_count || 0),
          morale: Number(this.incomeBookData.monster_morale || 0),
          share: this.categoryShare('monster'),
          color: '#8b5cf6'
        },
        ...(Number(this.incomeBookData.monster_count || 0) - Number(this.incomeBookData.elite_count || 0) - Number(this.incomeBookData.small_count || 0) > 0 ? [{
          key: 'other-large',
          label: '其他大额击杀',
          note: '未归入精英怪或小怪',
          unit: '只',
          count: Number(this.incomeBookData.monster_count || 0) - Number(this.incomeBookData.elite_count || 0) - Number(this.incomeBookData.small_count || 0),
          morale: Math.max(0, Number(this.incomeBookData.monster_morale || 0) - Number(this.incomeBookData.elite_morale || 0) - Number(this.incomeBookData.small_morale || 0)),
          share: this.shareOfTotal(Math.max(0, Number(this.incomeBookData.monster_morale || 0) - Number(this.incomeBookData.elite_morale || 0) - Number(this.incomeBookData.small_morale || 0))),
          color: '#bd7650'
        }] : []),
        {
          key: 'elite',
          label: '精英怪',
          note: '固定档位击杀',
          unit: '只',
          count: Number(this.incomeBookData.elite_count || 0),
          morale: Number(this.incomeBookData.elite_morale || 0),
          share: this.shareOfTotal(this.incomeBookData.elite_morale),
          color: '#bc8d35'
        },
        {
          key: 'small',
          label: '小怪',
          note: '其他击杀奖励',
          unit: '只',
          count: Number(this.incomeBookData.small_count || 0),
          morale: Number(this.incomeBookData.small_morale || 0),
          share: this.shareOfTotal(this.incomeBookData.small_morale),
          color: '#67aaa8'
        },
        {
          key: 'chest',
          label: '宝箱',
          note: '宝箱奖励',
          unit: '次',
          count: Number(this.incomeBookData.chest_count || 0),
          morale: Number(this.incomeBookData.chest_morale || 0),
          share: this.categoryShare('chest'),
          color: '#d99b26'
        },
        {
          key: 'task',
          label: '任务',
          note: '任务/委托',
          unit: '次',
          count: Number(this.incomeBookData.task_count || 0),
          morale: Number(this.incomeBookData.task_morale || 0),
          share: this.categoryShare('task'),
          color: '#3b82f6'
        },
        {
          key: 'other',
          label: '探索/其他',
          note: '其他来源',
          unit: '次',
          count: other.count,
          morale: other.morale,
          share: other.share,
          color: '#64748b'
        }
      ]
    },
    eliteMoraleBreakdown() {
      // 从当前查询范围的明细、日汇总和月汇总中统一读取精英怪档位数量。
      return this.collectEliteMoraleBreakdown(this.filteredItems)
    },
    otherMoraleBreakdown() {
      // 按后端来源分类关键词筛选探索与其他收益，并排除怪物和汇总动作。
      const excluded = /击杀怪物奖励|击杀BOSS奖励|精英怪|小怪|BBOSS|日汇总|月汇总|击杀怪物|怪物击杀/i
      const chestOrTask = /宝箱|任务|委托|邀约|魔神|传说/
      const actionMap = new Map()
      for (const row of this.incomeBookData.actions || []) {
        const action = String(row?.action || '').trim()
        const normalized = this.normalizeMoraleSourceText(action)
        if (!action || excluded.test(normalized) || chestOrTask.test(normalized)) continue
        const current = actionMap.get(action) || { action, count: 0, morale: 0 }
        current.count += Number(row.count || 0)
        current.morale += Number(row.morale || 0)
        actionMap.set(action, current)
      }
      const rows = [...actionMap.values()].sort((a, b) => b.morale - a.morale || a.action.localeCompare(b.action))
      const otherMorale = this.sourceCategoryRows
        .filter(category => !['monster', 'chest', 'task'].includes(category.key))
        .reduce((total, category) => total + Number(category.morale || 0), 0)
      const visible = rows.slice(0, 8).map(row => ({
        ...row,
        share: otherMorale ? row.morale / otherMorale * 100 : 0
      }))
      if (rows.length > 8) {
        const rest = rows.slice(8).reduce((total, row) => ({ count: total.count + row.count, morale: total.morale + row.morale }), { count: 0, morale: 0 })
        visible.push({ action: '其他来源', ...rest, share: otherMorale ? rest.morale / otherMorale * 100 : 0 })
      }
      return visible
    },
    updatePanelVisible() {
      return this.isUpdating || this.updateStage !== 'idle' || Boolean(this.updateResult) || Boolean(this.updateError)
    },
    updateFlowSubtitle() {
      if (this.updateError) return this.maskRoleText(this.updateError)
      if (this.updateResult?.message) return this.maskRoleText(this.updateResult.message)
      return '正在从旅行札记读取收入记录，完成后会自动写入本地并刷新当前统计'
    },
    updateFlowBadge() {
      // 与服务端 disabled 状态一致，历史账本继续按当前身份查询。
      if (this.updateStage === 'disabled') return '已关闭'
      if (this.updateStage === 'done') return '已完成'
      if (this.updateStage === 'failed') return '失败'
      if (this.updateStage === 'limited') return '请稍后'
      if (this.updateStage === 'refreshing') return '刷新中'
      if (this.updateStage === 'remote') return '进行中'
      if (this.updateStage === 'queued') return '排队中'
      if (this.updateStage === 'unknown') return '待确认'
      return '待同步'
    },
    todayDetailItems() {
      return (this.todayDetailData?.items || [])
        .flatMap(item => this.expandDetailRecord(item))
        .map(item => this.decorateMonsterRecord(item))
    },
    detailTargetDate() {
      if (this.filters.type === 'today') {
        return this.filters.date || this.getQueryTodayDate()
      }
      // 月、年台账默认直接使用当前筛选范围，避免无可见入口时静默跳到最后一个趋势周期。
      if (this.filters.type === 'month') return this.filters.date || this.getCurrentMonth()
      if (this.filters.type === 'year') return this.filters.date || this.getCurrentYear()
      return this.getTodayDate()
    },
    detailQueryType() {
      if (this.detailTargetDate.length === 4) return 'year'
      return this.detailTargetDate.length === 7 ? 'month' : 'day'
    },
    todayActionOptions() {
      return [...new Set(this.todayDetailItems.map(item => item.action).filter(Boolean))]
    },
    todayFilteredItems() {
      const keyword = this.detailFilters.keyword.toLowerCase()
      return this.todayDetailItems.filter(item => {
        if (this.detailFilters.action && item.action !== this.detailFilters.action) return false
        if (this.detailFilters.monsterType && item.monster_type !== this.detailFilters.monsterType) return false
        if (!keyword) return true
        return [
          this.formatRecordTime(item),
          this.recordTypeText(item),
          item.action,
          item.monster_type,
          item.monster_morale_tier,
          String(item.morale || 0)
        ].some(value => String(value || '').toLowerCase().includes(keyword))
      }).map((item, index) => ({
        ...item,
        ledger_index: index + 1
      }))
    },
    todayFilteredTotalMorale() {
      return this.todayFilteredItems.reduce((total, item) => total + Number(item.morale || 0), 0)
    },
    todayFilteredSourceCount() {
      // 详情条数统一采用 detail_count 或归档备注中的原始来源数。
      return this.todayFilteredItems.reduce((total, item) => total + this.getRecordDetailCount(item), 0)
    },
    todayDetailCountText() {
      // 展示行数只作为核对信息，主条数始终使用原始来源数。
      const sourceCount = this.formatCount(this.todayFilteredSourceCount)
      const displayCount = this.formatCount(this.todayFilteredItems.length)
      return sourceCount === displayCount ? `${sourceCount} 条` : `${sourceCount} 条 · 展示 ${displayCount} 行`
    },
    mainIncomeAmount() {
      return this.formatSignedLedgerAmount(this.filteredTotalMorale)
    },
    previousPeriodChange() {
      if (this.previousTotalMorale === null || Number(this.previousTotalMorale) === 0) return null
      return (Number(this.filteredTotalMorale || 0) - Number(this.previousTotalMorale)) / Math.abs(Number(this.previousTotalMorale)) * 100
    },
    todayDetailSummaryText() {
      if (!this.todayDetailData) return '默认折叠，展开后加载'
      return `${this.formatCount(this.todayFilteredSourceCount)} 条 · ${this.formatMorale(this.todayFilteredTotalMorale)}`
    },
    filteredTotalMorale() {
      return this.filteredItems.reduce((total, item) => total + this.getRecordNum(item), 0)
    },
    mainIncomeAmountClass() {
      // 数值长度通过格式化工具统一映射到四档字号。
      return moraleFormatters.getAmountSizeClass(this.mainIncomeAmount)
    },
    weekTrendErrorText() {
      // 传入图表组件前先按当前角色脱敏趋势接口错误。
      return this.weekTrendError ? this.maskRoleText(this.weekTrendError) : ''
    },
    summaryErrorText() {
      // 总结错误在传入弹框之前按当前角色 UID 脱敏。
      return this.summaryError ? this.maskRoleText(this.summaryError) : ''
    },
    updateMetrics() {
      // 同步结果只展示接口返回的四项关键入库指标。
      if (!this.updateResult) return []
      const result = this.updateResult
      return [
        { label: '已读页数', value: this.formatCount(result.remote_pages || 0) },
        { label: '远程记录', value: this.formatCount(result.remote_records || 0) },
        { label: '新增入库', value: this.formatCount(result.inserted_records || 0) },
        { label: '已存在跳过', value: this.formatCount(result.skipped_records || 0) }
      ]
    }
  },
  mounted() {
    // 页面首次打开时按当前本地时间确定四点游戏日。
    this.filters.date = this.getQueryTodayDate()
  },
  beforeUnmount() {
    // 使所有迟到响应失效，并停止当前身份的后台进度轮询。
    this.disposed = true
    this.invalidateMysRequests()
  },
  methods: {
    ...moraleFormatters,
    ...monsterMethods,
    ...remarkMethods,
    getQueryTodayDate() {
      // 每次计算游戏日边界都显式使用当前选择的刷新小时。
      return moraleFormatters.getQueryTodayDate(this.refreshHour)
    },
    maskRoleText(text) {
      return maskRoleMessage(text, this.mysSelection?.uid)
    },
    identityParams() {
      if (!this.mysSelection) return {}
      return {
        accountId: this.mysSelection.accountId,
        uid: this.mysSelection.uid,
        region: this.mysSelection.region
      }
    },
    goMysAccounts() {
      this.$router.push('/MysAccounts')
    },
    goBack() {
      this.$router.go(-1)
    },
    unwrapResponse(response) {
      return response?.data || response || {}
    },
    openPeriodSummary() {
      // 总结沿用看板的月或年期次；日筛选默认打开当前自然月。
      if (!this.mysSelection) return
      const { type, date } = this.filters
      this.summaryScope = type === 'year' ? 'year' : 'month'
      this.summaryDate = type === 'year' ? date || this.getCurrentYear()
        : (type === 'month' && date) || this.getCurrentMonth()
      this.summaryVisible = true
      this.loadPeriodSummary()
    },
    onSummaryScopeChange(newScope) {
      // 切换口径时默认整理当前自然月或自然年。
      if (newScope === this.summaryScope || !['month', 'year'].includes(newScope)) return
      this.summaryScope = newScope
      this.summaryDate = newScope === 'year' ? this.getCurrentYear() : this.getCurrentMonth()
      this.loadPeriodSummary()
    },
    onSummaryDateChange(newDate) {
      // 日期控件与前后期按钮都走同一查询入口。
      this.summaryDate = newDate || ''
      this.loadPeriodSummary()
    },
    async loadPeriodSummary() {
      // 日期清空也会使上一次查询失效，避免迟到数据覆盖错误状态。
      if (!this.summaryVisible || this.disposed) return
      const requestId = ++this.summaryRequestId
      const scope = this.summaryScope
      const targetDate = this.summaryDate
      const datePattern = scope === 'year' ? /^\d{4}$/ : /^\d{4}-(0[1-9]|1[0-2])$/
      this.summaryData = null
      if (!this.mysSelection || !datePattern.test(targetDate)) {
        this.summaryError = !this.mysSelection ? '请先选择原神角色。' : '请选择有效的总结日期。'
        this.summaryLoading = false
        return
      }

      // 三路请求共用角色和口径快照，上一期账本仅用于比较。
      const epoch = this.identityEpoch
      const identity = this.identityParams()
      const isCurrent = () => !this.disposed && requestId === this.summaryRequestId && epoch === this.identityEpoch
      const recordPath = '/api/BagStatistics/Morale'
      const incomePath = '/api/BagStatistics/MoraleIncomeBook'
      const query = (path, date) => api.get(path, { params: { ...identity, type: scope, date } })
      this.summaryLoading = true
      this.summaryError = ''
      try {
        const [records, incomeBook, previousBook] = await Promise.all([
          query(recordPath, targetDate),
          query(incomePath, targetDate),
          query(incomePath, getPreviousPeriodDate(scope, targetDate)).catch(() => null)
        ])
        if (!isCurrent()) return
        this.summaryData = buildMoralePeriodSummary({
          scope,
          targetDate,
          items: this.unwrapResponse(records).items,
          incomeBook: this.unwrapResponse(incomeBook),
          previousTotalMorale: previousBook ? this.unwrapResponse(previousBook).total_morale : null
        })
      } catch (error) {
        if (isCurrent()) this.summaryError = error?.error || error?.message || '总结读取失败，请稍后重试。'
      } finally {
        if (isCurrent()) this.summaryLoading = false
      }
    },
    getApiQueryType() {
      if (this.filters.type === 'today') return 'day'
      if (this.filters.type === 'month') return 'month'
      return 'year'
    },
    async searchRecords(options = {}) {
      // 无论日期是否有效，都先使旧请求失效并清除旧口径的数据。
      const requestId = ++this.searchRequestId
      const epoch = this.identityEpoch
      const queryType = this.getApiQueryType()
      const targetDate = this.filters.date
      const refreshHour = queryType === 'day' ? this.refreshHour : 0
      const identity = this.identityParams()
      this.resetDetailState()
      this.resultData = null
      this.incomeBook = null
      this.previousTotalMorale = null
      this.searchError = ''
      if (!this.mysSelection) {
        this.isLoading = false
        this.isIncomeBookLoading = false
        this.searchError = '请先选择原神角色。'
        return
      }
      if (!this.filters.date) {
        this.isLoading = false
        this.isIncomeBookLoading = false
        message.warning('请选择查询日期')
        return
      }

      try {
        this.isLoading = true
        const response = await api.get('/api/BagStatistics/Morale', {
          params: {
            ...identity,
            type: queryType,
            date: targetDate,
            ...(queryType === 'day' ? { refresh_hour: refreshHour } : {})
          }
        })
        if (requestId !== this.searchRequestId || epoch !== this.identityEpoch) return
        this.resultData = this.unwrapResponse(response)
        this.loadPreviousPeriodTotal(requestId, epoch, queryType, targetDate, refreshHour, identity)
        await this.loadIncomeBook(requestId)
        if (requestId !== this.searchRequestId || epoch !== this.identityEpoch) return
        if (this.detailExpanded) {
          await this.loadTodayDetails(requestId)
        }
        if (requestId !== this.searchRequestId || epoch !== this.identityEpoch) return // 等待详情期间切换身份后，旧主查询也不能再发出提示。
        if (!options.silent && (!this.resultData?.items || this.resultData.items.length === 0)) {
          message.info('该日期暂无摩拉记录')
        }
      } catch (error) {
        if (requestId !== this.searchRequestId || epoch !== this.identityEpoch) return
        console.error('查询摩拉记录失败:', error)
        this.searchError = error?.error || error?.message || '查询失败，请稍后重试'
        message.error(this.maskRoleText(this.searchError))
        this.resultData = null
        this.incomeBook = null
        this.resetDetailState()
      } finally {
        if (requestId === this.searchRequestId) {
          this.isLoading = false
        }
      }
    },
    async loadIncomeBook(requestId = this.searchRequestId) {
      try {
        this.isIncomeBookLoading = true
        const response = await api.get('/api/BagStatistics/MoraleIncomeBook', {
          params: {
            ...this.identityParams(),
            type: this.getApiQueryType(),
            date: this.filters.date,
            ...(this.getApiQueryType() === 'day' ? { refresh_hour: this.refreshHour } : {})
          }
        })
        if (requestId !== this.searchRequestId) return
        this.incomeBook = this.unwrapResponse(response)
        if (!this.displayTiers.some(tier => tier.type === this.activeTierType)) {
          this.activeTierType = '精英怪'
        }
      } catch (error) {
        if (requestId !== this.searchRequestId) return
        console.error('查询收益来源统计失败:', error)
        this.incomeBook = null
        // 分类查询失败时交由主查询统一提示，并清空总额以避免两者不一致。
        throw error
      } finally {
        if (requestId === this.searchRequestId) {
          this.isIncomeBookLoading = false
        }
      }
    },
    async loadPreviousPeriodTotal(requestId, epoch, queryType, targetDate, refreshHour, identity) {
      const comparisonId = ++this.comparisonRequestId
      this.previousTotalMorale = null
      let previousDate = targetDate
      if (queryType === 'day') previousDate = this.previousDateKey(targetDate)
      else if (queryType === 'month') {
        const [year, month] = String(targetDate).split('-').map(Number)
        const date = new Date(year, month - 2, 1)
        previousDate = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`
      } else previousDate = String(Number(targetDate) - 1)
      try {
        const response = await api.get('/api/BagStatistics/MoraleIncomeBook', {
          params: { ...identity, type: queryType, date: previousDate, ...(queryType === 'day' ? { refresh_hour: refreshHour } : {}) }
        })
        if (this.disposed || epoch !== this.identityEpoch || requestId !== this.searchRequestId || comparisonId !== this.comparisonRequestId || queryType !== this.getApiQueryType() || targetDate !== this.filters.date) return
        this.previousTotalMorale = Number(this.unwrapResponse(response).total_morale || 0)
      } catch (error) {
        if (epoch === this.identityEpoch && comparisonId === this.comparisonRequestId) this.previousTotalMorale = null
      }
    },
    resetDetailState() {
      this.detailRequestId += 1
      this.todayDetailData = null
      this.todayDetailLoading = false
      this.detailFilters.action = ''
      this.detailFilters.monsterType = ''
    },
    categoryShare(key) {
      const row = (this.incomeBookData.categories || []).find(category => category.key === key)
      return Number(row?.share || 0)
    },
    shareOfTotal(value) {
      const total = Number(this.incomeBookData.total_morale || 0)
      if (total <= 0) return 0
      return Math.round((Number(value || 0) / total) * 10000) / 100
    },
    getRecordNum(record) {
      return Number(record?.num ?? record?.Num ?? record?.morale ?? 0)
    },
    collectWeekTrendRecords(records, pointMap) {
      ;(Array.isArray(records) ? records : []).forEach(record => {
        if (record?.record_type === 'month') {
          const mark = this.parseRecordMark(record)
          ;(Array.isArray(mark?.days) ? mark.days : []).forEach(day => {
            const point = pointMap.get(String(day.period || '').substring(0, 10))
            if (!point) return
            point.morale += Number(day.total_morale || 0)
          })
          return
        }

        const period = String(record?.period || '').substring(0, 10)
        const timeKey = this.formatTime(record?.Time).substring(0, 10)
        const point = pointMap.get(period || timeKey)
        if (!point) return
        point.morale += this.getRecordNum(record)
      })
    },
    async restoreMoraleJob() {
      const requestId = this.updateRequestId
      const identity = this.identityParams()
      try {
        const response = await api.get('/api/mys/morale-status')
        if (this.disposed || requestId !== this.updateRequestId || this.isUpdating) return
        const job = (response?.accounts?.[identity.accountId] || []).find(item => item.uid === identity.uid && item.region === identity.region)
        if (job && ['queued', 'running'].includes(job.result?.status)) {
          this.updateJob = job
          this.updateMoraleRecord()
        }
      } catch {
        // 恢复进度失败不影响历史查询，用户点击更新可重新取得同一活动任务。
      }
    },
    async exportToExcel() {
      if (this.isExportingMorale) return
      if (!this.mysSelection) {
        message.warning('请先选择原神角色')
        return
      }
      const queryType = this.getApiQueryType()
      const targetDate = this.filters.date
      const requestId = ++this.exportRequestId
      const identity = this.identityParams() // 文件名、内容和请求使用相同的 UID。
      const epoch = this.identityEpoch
      try {
        this.isExportingMorale = true
        // 导出沿用当前筛选类型和日期，历史日期、月份、年份不再固定请求今天。
        const response = await api.get('/api/BagStatistics/Morale', {
          params: {
            ...identity,
            type: queryType,
            date: targetDate,
            detail: queryType === 'day' ? 1 : 0,
            ...(queryType === 'day' ? { refresh_hour: this.refreshHour } : {})
          }
        })
        if (this.disposed || epoch !== this.identityEpoch || requestId !== this.exportRequestId) return
        const data = this.unwrapResponse(response) || { items: [] }
        const detailItems = (data.items || [])
          // 归档记录统一递归展开，历史 day fallback 和月年 mark.days 都可导出。
          .flatMap(item => this.expandDetailRecord(item))
          .map(item => this.decorateMonsterRecord(item))

        if (detailItems.length === 0) {
          message.warning(`${targetDate} 暂无可导出的明细`)
          return
        }

        const excelData = [
          ['UID', '序号', '时间', '收益类型', '怪物档位', '摩拉'],
          ...detailItems.map((item, index) => [
            identity.uid,
            index + 1,
            this.formatRecordTime(item),
            item.action || '',
            item.monster_type || '',
            this.getRecordNum(item)
          ])
        ]

        const ws = XLSX.utils.aoa_to_sheet(excelData)
        for (let rowIndex = 2; rowIndex <= detailItems.length + 1; rowIndex += 1) {
          const amountCell = ws[`F${rowIndex}`]
          if (amountCell) {
            amountCell.t = 'n'
            amountCell.v = Number(amountCell.v || 0)
            amountCell.z = '#,##0'
          }
        }
        ws['!autofilter'] = { ref: `A1:F${detailItems.length + 1}` }
        ws['!cols'] = [
          { wch: 14 },
          { wch: 8 },
          { wch: 20 },
          { wch: 18 },
          { wch: 14 },
          { wch: 15 }
        ]
        const wb = XLSX.utils.book_new()
        XLSX.utils.book_append_sheet(wb, ws, '摩拉明细')
        XLSX.writeFile(wb, `摩拉明细_${identity.uid}_${targetDate}_${Date.now()}.xlsx`)
        message.success('导出 Excel 成功')
      } catch (error) {
        if (this.disposed || epoch !== this.identityEpoch || requestId !== this.exportRequestId) return
        console.error('导出Excel失败:', error)
        message.error('导出失败，请稍后重试')
      } finally {
        if (!this.disposed && requestId === this.exportRequestId) this.isExportingMorale = false
      }
    },
    async toggleTodayDetail() {
      this.detailExpanded = !this.detailExpanded
      if (this.detailExpanded && !this.todayDetailData) {
        await this.loadTodayDetails()
      }
    },
    async loadTodayDetails(expectedRequestId = this.searchRequestId) {
      if (!this.mysSelection || this.disposed) return // 未选择时禁止调用旧接口的默认账户路径。
      const detailRequestId = ++this.detailRequestId
      const queryType = this.detailQueryType
      const targetDate = this.detailTargetDate
      // 详情必须携带与主台账一致的刷新小时，避免切换口径后旧响应覆盖新结果。
      const refreshHour = this.filters.type === 'today' && queryType === 'day' ? this.refreshHour : 0
      try {
        this.todayDetailLoading = true
        const response = await api.get('/api/BagStatistics/Morale', {
          params: {
            ...this.identityParams(),
            type: queryType,
            date: targetDate,
            detail: queryType === 'day' ? 1 : 0,
            ...(this.filters.type === 'today' && queryType === 'day' ? { refresh_hour: refreshHour } : {})
          }
        })
        if (!this.isCurrentDetailRequest(expectedRequestId, detailRequestId, queryType, targetDate, refreshHour)) return
        const detailData = this.unwrapResponse(response) || { items: [] }
        // day detail=1 没有明细时会回退日汇总，保留汇总让展开逻辑继续拆出来源。
        this.todayDetailData = detailData
        if (this.detailFilters.action && !this.todayActionOptions.includes(this.detailFilters.action)) {
          this.detailFilters.action = ''
        }
      } catch (error) {
        if (!this.isCurrentDetailRequest(expectedRequestId, detailRequestId, queryType, targetDate, refreshHour)) return
        console.error('查询今日摩拉详情失败:', error)
        message.error(this.maskRoleText(error?.error || error?.message || '查询今日详情失败，请稍后重试'))
        this.todayDetailData = { items: [] }
      } finally {
        if (this.isCurrentDetailRequest(expectedRequestId, detailRequestId, queryType, targetDate, refreshHour)) {
          this.todayDetailLoading = false
        }
      }
    },
    isCurrentDetailRequest(expectedRequestId, detailRequestId, queryType, targetDate, refreshHour) {
      // 详情面板可连续切换日期/月；同时校验主查询和详情 token，避免旧响应覆盖新台账。
      return expectedRequestId === this.searchRequestId &&
        detailRequestId === this.detailRequestId &&
        queryType === this.detailQueryType &&
        targetDate === this.detailTargetDate &&
        refreshHour === (this.filters.type === 'today' && queryType === 'day' ? this.refreshHour : 0)
    },
    invalidateMysRequests() {
      // 账户切换或页面卸载时让所有旧请求与进度回调失效。
      this.updateAbortController?.abort()
      this.updateAbortController = null
      this.updateJob = null
      this.identityEpoch += 1
      this.searchRequestId += 1
      this.comparisonRequestId += 1
      this.previousTotalMorale = null
      this.detailRequestId += 1
      this.trendRequestId += 1
      this.summaryRequestId += 1
      this.updateRequestId += 1
      this.exportRequestId += 1
      if (this.closeUpdateLoading) this.closeUpdateLoading()
      this.closeUpdateLoading = null
      this.isLoading = false
      this.isIncomeBookLoading = false
      this.todayDetailLoading = false
      this.weekTrendLoading = false
      this.summaryLoading = false
      this.isUpdating = false
      this.isExportingMorale = false
    },
    changeMysSelection(selection) {
      // 角色变化后关闭按需弹框并清空旧角色数据。
      this.mysSelection = selection
      this.invalidateMysRequests()
      this.resultData = null
      this.incomeBook = null
      this.previousTotalMorale = null
      this.todayDetailData = null
      this.weekTrendVisible = false
      this.weekTrendPoints = []
      this.weekTrendError = ''
      this.summaryVisible = false
      this.summaryData = null
      this.summaryError = ''
      this.updateStage = 'idle'
      this.updateResult = null
      this.updateError = ''
      this.searchError = ''
      if (!selection) return
      this.searchRecords({ silent: true })
      this.restoreMoraleJob()
    },
    onTypeChange(newType) {
      // 切换统计范围时使用当前周期默认值，日查询继续按四点游戏日计算。
      this.filters.type = newType
      if (newType === 'today') {
        this.dayDateManuallySelected = false
        this.filters.date = this.getQueryTodayDate()
      } else if (newType === 'month') {
        this.filters.date = this.getCurrentMonth()
      } else {
        this.filters.date = this.getCurrentYear()
      }
      this.searchRecords()
    },
    onDateChange(newDate, isManualDay) {
      // 日期步进和手动输入统一走同一条查询路径。
      this.filters.date = newDate || ''
      if (isManualDay) this.dayDateManuallySelected = true
      this.searchRecords()
    },
    onRefreshHourChange(newHour) {
      // 未手选日期时跟随新的刷新边界，已手选日期则保持用户选择。
      this.refreshHour = Number(newHour)
      if (!this.dayDateManuallySelected) this.filters.date = this.getQueryTodayDate()
      this.searchRecords()
    },
    resetFilters() {
      // 恢复默认的四点游戏日查询口径。
      this.refreshHour = 4
      this.dayDateManuallySelected = false
      this.filters = { type: 'today', date: this.getQueryTodayDate() }
      this.searchRecords()
    },
    openWeekTrend() {
      // 趋势接口只在用户打开弹框时请求，普通筛选和同步流程不触发。
      this.weekTrendVisible = true
      this.loadWeekTrend()
    },
    async loadWeekTrend() {
      // 每次趋势请求携带身份代数，避免切换角色后的旧响应覆盖新数据。
      if (!this.mysSelection) {
        this.weekTrendError = '请先选择原神角色。'
        this.weekTrendPoints = []
        return
      }
      const requestId = ++this.trendRequestId
      const epoch = this.identityEpoch
      const identity = this.identityParams()
      const dateKeys = this.getRecentDateKeys(7)
      const pointMap = new Map(dateKeys.map(key => [key, {
        key,
        label: key.substring(5),
        fullLabel: key,
        morale: 0
      }]))
      this.weekTrendPoints = [...pointMap.values()]
      this.weekTrendLoading = true
      this.weekTrendError = ''
      try {
        const years = [...new Set(dateKeys.map(key => key.substring(0, 4)))]
        const responses = await Promise.all(years.map(year => api.get('/api/BagStatistics/Morale', {
          params: { ...identity, type: 'year', date: year }
        })))
        if (this.disposed || requestId !== this.trendRequestId || epoch !== this.identityEpoch) return
        responses.forEach(response => {
          const data = this.unwrapResponse(response)
          this.collectWeekTrendRecords(data?.items, pointMap)
        })
        this.weekTrendPoints = dateKeys.map(key => pointMap.get(key))
      } catch (error) {
        if (this.disposed || requestId !== this.trendRequestId || epoch !== this.identityEpoch) return
        console.error('查询最近7天摩拉趋势失败:', error)
        this.weekTrendError = error?.error || error?.message || '请确认后端服务正常后重试'
      } finally {
        if (!this.disposed && requestId === this.trendRequestId && epoch === this.identityEpoch) {
          this.weekTrendLoading = false
        }
      }
    },
    async updateMoraleRecord() {
      if (this.isUpdating) return
      if (!this.mysSelection) {
        message.warning('请先选择原神角色')
        return
      }
      const requestId = ++this.updateRequestId
      const identity = this.identityParams() // 更新、提示和完成状态绑定点击时的账户。
      const controller = markRaw(new AbortController())
      this.updateAbortController?.abort()
      this.updateAbortController = controller
      let submitted = Boolean(this.updateJob)
      try {
        this.isUpdating = true
        this.updateStage = 'queued'
        this.updateResult = null
        this.updateError = ''
        let job = this.updateJob
        if (!job || !['queued', 'running'].includes(job.result?.status)) {
          const response = await api.post('/api/BagStatistics/moraleJobs', null, { params: identity, signal: controller.signal })
          if (this.disposed || requestId !== this.updateRequestId) return
          job = this.unwrapResponse(response)
          submitted = true
        }
        this.updateJob = job
        const result = await followMoraleJob(job, {
          signal: controller.signal,
          isCurrent: () => !this.disposed && requestId === this.updateRequestId,
          getJob: async (id, signal) => this.unwrapResponse(await api.get(`/api/BagStatistics/moraleJobs/${encodeURIComponent(id)}`, { params: identity, signal })),
          onProgress: current => {
            // 每次进度返回仍校验账号序号，切换后的旧请求不能覆盖新面板。
            this.updateJob = current
            this.updateResult = current.result
            this.updateStage = current.result.status === 'queued' ? 'queued' : 'remote'
          }
        })
        if (!result || this.disposed || requestId !== this.updateRequestId) return
        this.updateJob = null
        this.updateResult = result
        const messageText = this.maskRoleText(result.message || '摩拉记录更新完成')
        // 当前账户关闭时展示账户管理入口提示，结束本次更新流程并保留账本结果。
        if (result.status === 'disabled') {
          this.updateStage = 'disabled'
          message.warning({ content: messageText, duration: 8 })
          return
        }
        if (result.status === 'limited') {
          this.updateStage = 'limited'
          message.warning({ content: messageText, duration: 8 })
          return
        }
        if (result.status && result.status !== 'success') {
          submitted = false // 已取得失败终态，区别于暂时无法读取进度。
          throw new Error(messageText)
        }

        message.success({ content: messageText, duration: 8 })
        this.updateStage = 'refreshing'
        await this.searchRecords({ silent: true })
        if (this.disposed || requestId !== this.updateRequestId) return
        this.updateStage = 'done'
      } catch (error) {
        if (this.disposed || requestId !== this.updateRequestId) return
        console.error('更新摩拉记录失败:', error)
        this.updateStage = submitted ? 'unknown' : 'failed'
        this.updateError = submitted
          ? '暂时无法读取进度，后台任务可能仍在执行。点击更新可继续查询。'
          : error?.message || error?.error || '更新失败，请稍后重试'
        message.error({ content: this.maskRoleText(this.updateError), duration: 5 })
      } finally {
        if (!this.disposed && requestId === this.updateRequestId) {
          this.isUpdating = false
          this.updateAbortController = null
        }
      }
    }
  }
}
</script>

<style scoped>
/* 主视图只负责纵向布局，玻璃表面规则集中在摩拉专属公共样式表。 */
.mora-view-shell {
  display: grid;
  gap: 20px;
  position: relative;
  z-index: 1;
}

.mora-help-list {
  color: var(--mora-ink);
  line-height: 1.8;
  padding-left: 22px;
}

@media (max-width: 768px) {
  .mora-view-shell {
    gap: 14px;
  }
}
</style>
