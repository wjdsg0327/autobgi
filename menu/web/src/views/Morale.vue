<template>
  <main class="mora-report-page">
    <section class="report-card motion-rise">
      <div class="report-watermark" aria-hidden="true">MORA</div>

      <!-- 冒险账本标题搭配摩拉徽章，保留统计时间范围。 -->
      <header class="report-header">
        <button class="report-back" type="button" @click="goBack">
          <ArrowLeftOutlined />
          <span>返回</span>
        </button>
        <div class="report-title">
          <span class="report-eyebrow">提瓦特 · 冒险账本</span>
          <h1>{{ reportTitle }}</h1>
          <p>{{ resultRangeText }}</p>
        </div>
        <div class="report-emblem" aria-hidden="true">
          <GenshinLedgerIcon kind="mora" />
          <span class="report-emblem-caption">每一份收获，都值得记录</span>
        </div>
      </header>

      <section class="report-toolbar" :class="{ 'report-toolbar-daily': filters.type === 'today' }">
        <MysAccountRoleSelector v-model="mysSelection" @change="changeMysSelection" @manage="goMysAccounts" />
        <label class="report-field">
          <span>统计口径</span>
          <select v-model="filters.type" class="ledger-select" @change="onTypeChange">
            <option value="today">今天</option>
            <option value="month">本月</option>
            <option value="year">本年</option>
          </select>
        </label>
        <label class="report-field">
          <span>{{ dateFieldLabel }}</span>
          <input
            v-if="filters.type === 'today'"
            v-model="filters.date"
            type="date"
            class="ledger-input"
            @change="onDayDateChange"
          />
          <input
            v-else-if="filters.type === 'month'"
            v-model="filters.date"
            type="month"
            class="ledger-input"
            @change="searchRecords"
          />
          <input
            v-else
            v-model="filters.date"
            type="number"
            min="2020"
            max="2099"
            class="ledger-input"
            @change="searchRecords"
          />
        </label>
        <!-- 日查询可按自然日或游戏刷新日划分，其他统计继续使用自然日。 -->
        <label v-if="filters.type === 'today'" class="report-field">
          <span>每日刷新时间</span>
          <select v-model.number="refreshHour" class="ledger-select" @change="onRefreshHourChange">
            <option :value="0">0点查询</option>
            <option :value="4">4点查询</option>
          </select>
        </label>
        <!-- 重置和帮助并排显示，帮助按钮打开使用说明弹窗。 -->
        <div class="report-toolbar-actions">
          <button class="ledger-button" type="button" @click="resetFilters">
            <ReloadOutlined />
            <span>重置</span>
          </button>
          <button class="ledger-button" type="button" @click="usageHelpVisible = true">
            <span>帮助</span>
          </button>
        </div>
      </section>

      <!-- 历史归档无法精确拆分时持续显示原因，避免将空结果误认为无收益。 -->
      <div v-if="searchError" class="query-error" role="alert">{{ maskRoleText(searchError) }}</div>

      <div v-if="updatePanelVisible" class="update-strip report-status">
        <strong>{{ updateFlowBadge }}</strong>
        <span>{{ updateFlowSubtitle }}</span>
      </div>

      <section class="report-grid">
        <div class="income-panel">
          <div class="main-income">
            <!-- 收益卡继续使用胡桃背景，突出摩拉数值与单位。 -->
            <span class="income-eyebrow">本期收益 · MORA</span>
            <strong
              class="main-income-amount"
              :class="mainIncomeAmountClass"
              :title="formatMorale(filteredTotalMorale)"
            >
              {{ mainIncomeAmount }}
            </strong>
            <small>{{ mainIncomeSubtitle }}</small>
          </div>
        </div>

        <aside class="monster-panel">
          <div class="monster-head">
            <div class="monster-head-title">
              <GenshinLedgerIcon kind="records" />
              <span>收益构成</span>
            </div>
            <!-- 来源总数集中展示，分类数量与金额在下方查看。 -->
            <small>{{ formatCount(incomeBookData.total_count) }} 条来源记录 · 各类收益占比</small>
          </div>

          <div class="group-list">
            <div v-for="row in sourceCategoryRows" :key="row.key" class="group-row">
              <div>
                <strong>{{ row.label }}</strong>
              </div>
              <b>{{ formatShare(row.share) }}</b>
              <i><em :style="{ width: shareWidth(row.share), background: row.color }"></em></i>
            </div>
          </div>
        </aside>
      </section>

      <!-- 分类概览与总账使用相同图标语言，帮助快速识别收益来源。 -->
      <div class="source-section-heading"><span>收益明细</span><small>总怪包含精英怪与小怪</small></div>
      <section class="tier-board">
        <a-popover
          v-for="row in sourceMetricCards"
          :key="row.key"
          :trigger="row.key === 'elite' ? ['hover', 'focus'] : []"
          placement="top"
        >
          <template #content>
            <div v-if="row.key === 'elite'" class="elite-breakdown-list" aria-label="精英怪档位数量">
              <div v-for="item in eliteMoraleBreakdown" :key="item.morale">
                <span>{{ formatCount(item.morale) }}</span>
                <strong>{{ formatCount(item.count) }} 只</strong>
              </div>
            </div>
          </template>

          <article
            class="tier-card"
            :class="{ 'tier-card-elite': row.key === 'elite' }"
            :style="{ '--tier-accent': row.color }"
            :tabindex="row.key === 'elite' ? 0 : undefined"
          >
            <GenshinLedgerIcon :kind="row.key" class="tier-game-icon" />
            <div class="tier-title">
              <span class="legend-swatch" :style="{ background: row.color }"></span>
              <strong>{{ row.label }}</strong>
              <!-- 精英怪档位数量通过悬浮提示查看，卡片默认保持简洁。 -->
              <small>{{ row.key === 'elite' ? '悬浮查看各档位数量' : row.note }}</small>
            </div>
            <div class="tier-numbers">
              <b>{{ formatCount(row.count) }}{{ row.unit }}</b>
              <span :title="formatMorale(row.morale)">{{ formatLedgerAmount(row.morale) }} 摩拉</span>
              <em>{{ formatShare(row.share) }}</em>
            </div>
            <i class="tier-track"><em :style="{ width: shareWidth(row.share), background: row.color }"></em></i>
          </article>
        </a-popover>
      </section>

      <footer class="ledger-footer report-footer">

        <div>
          <button class="ledger-button primary" type="button" :disabled="isUpdating" @click="updateMoraleRecord">
            <SyncOutlined :spin="isUpdating" />
            <span>{{ isUpdating ? '更新中' : '更新记录' }}</span>
          </button>
          <button class="ledger-button" type="button" :disabled="weekTrendLoading" @click="openWeekTrend">
            <LineChartOutlined />
            <span>最近7天</span>
          </button>
          <button
            class="ledger-button"
            type="button"
            :disabled="isExportingMorale"
            @click="exportToExcel"
          >
            <DownloadOutlined />
            <span>导出</span>
          </button>
          <button class="ledger-button" type="button" @click="toggleTodayDetail">
            <UpOutlined v-if="detailExpanded" />
            <DownOutlined v-else />
            <span>{{ detailExpanded ? '收起台账' : '展开台账' }}</span>
          </button>
        </div>
      </footer>

      <transition name="detail-collapse">
        <section v-if="detailExpanded" class="ledger-detail">
          <div class="detail-toolbar">
            <input
              v-model.trim="detailFilters.keyword"
              class="ledger-input"
              type="text"
              :placeholder="`搜索${detailTargetDate}时间、收益来源、怪物档位、数量`"
            />
            <select v-model="detailFilters.action" class="ledger-select">
              <option value="">全部类型</option>
              <option v-for="action in todayActionOptions" :key="action" :value="action">{{ action }}</option>
            </select>
            <select v-model="detailFilters.monsterType" class="ledger-select">
              <option value="">全部档位</option>
              <option v-for="tier in displayTiers" :key="tier.type" :value="tier.type">{{ tier.type }}</option>
            </select>
            <button class="ledger-button" type="button" @click="loadTodayDetails">
              <ReloadOutlined />
              <span>刷新详情</span>
            </button>
          </div>

          <div v-if="!todayDetailLoading" class="detail-total-bar">
            <span>合计</span>
            <strong :title="formatMorale(todayFilteredTotalMorale)">{{ formatMorale(todayFilteredTotalMorale) }}</strong>
            <!-- 条数按原始来源统计，同时保留当前展开后的展示行数供核对。 -->
            <small>{{ todayDetailCountText }}</small>
          </div>

          <div v-if="todayDetailLoading" class="panel-empty">正在读取明细...</div>
          <div v-else-if="todayFilteredItems.length === 0" class="panel-empty">暂无匹配记录</div>

          <a-table
            v-else
            :columns="columns"
            :data-source="todayFilteredItems"
            :pagination="{ pageSize: 20, showSizeChanger: true, pageSizeOptions: ['20', '50', '100'] }"
            :loading="todayDetailLoading"
            :row-key="recordKey"
            class="morale-table"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'index'">
                <span class="index-cell">{{ record.ledger_index }}</span>
              </template>
              <template v-else-if="column.key === 'time'">
                <span class="time-cell">{{ formatRecordTime(record) }}</span>
              </template>
              <template v-else-if="column.key === 'record_type'">
                <a-tag :color="recordTypeColor(record)">{{ recordTypeText(record) }}</a-tag>
              </template>
              <template v-else-if="column.key === 'action'">
                <a-tag color="geekblue">{{ record.action }}</a-tag>
              </template>
              <template v-else-if="column.key === 'monster_type'">
                <a-tag v-if="record.is_monster_mora" :color="monsterTypeColor(record.monster_type)">
                  {{ record.monster_type }}
                </a-tag>
                <span v-else class="muted-cell">-</span>
              </template>
              <template v-else-if="column.key === 'num'">
                <span class="income-num">{{ formatMorale(record.morale || 0) }}</span>
              </template>
            </template>
          </a-table>
        </section>
      </transition>
    </section>

    <!-- 使用说明提供登录路径和重启提示，可通过确认按钮或关闭图标收起。 -->
    <a-modal
      v-model:open="usageHelpVisible"
      title="使用说明"
      :width="460"
      centered
    >
      <p>如果提示没有可用身份，请按以下步骤操作：</p>
      <ol>
        <li>进入首页菜单，打开「米游社账户管理」。</li>
        <li>添加账户并刷新原神角色列表。</li>
        <li>返回本页直接选择原神角色。</li>
      </ol>
      <template #footer>
        <a-button type="primary" @click="usageHelpVisible = false">我知道了</a-button>
      </template>
    </a-modal>

    <a-modal
      v-model:open="weekTrendVisible"
      :width="760"
      :footer="null"
      centered
      title="最近 7 天摩拉收益"
      wrap-class-name="week-trend-dialog"
      @after-close="disposeTrendChart"
    >
      <div class="week-trend-content">
        <div class="week-trend-summary">
          <div>
            <span>统计范围</span>
            <strong>{{ weekTrendRangeText }}</strong>
          </div>
          <div>
            <span>7 天合计</span>
            <strong>{{ formatLedgerAmount(weekTrendTotal) }}</strong>
          </div>
          <div>
            <span>日均收益</span>
            <strong>{{ formatLedgerAmount(weekTrendAverage) }}</strong>
          </div>
        </div>

        <div class="week-trend-chart-shell">
          <div ref="trendChartRef" class="week-trend-chart"></div>
          <div v-if="weekTrendLoading" class="week-trend-chart-state">
            <a-spin size="large" />
            <span>正在读取最近 7 天记录...</span>
          </div>
          <div v-else-if="weekTrendError" class="week-trend-chart-state error">
            <strong>趋势读取失败</strong>
            <span>{{ maskRoleText(weekTrendError) }}</span>
            <a-button type="primary" @click="loadWeekTrend">重新加载</a-button>
          </div>
          <div v-else-if="!weekTrendHasData" class="week-trend-chart-state">
            <strong>最近 7 天暂无收益记录</strong>
            <span>更新记录后可在这里查看每日变化</span>
          </div>
        </div>
      </div>
    </a-modal>
  </main>
</template>

<script>
import '@fontsource/outfit/400.css'
import '@fontsource/outfit/600.css'
import '@fontsource/outfit/700.css'
import '@fontsource/outfit/800.css'

// 原神风格图标统一使用本地生成图集。
import GenshinLedgerIcon from '@/components/GenshinLedgerIcon.vue'
import api from '@/utils/api'
import MysAccountRoleSelector from '@/components/mys-tool/MysAccountRoleSelector.vue'
import { maskRoleMessage } from '@/utils/mysPrivacy'
import { followMoraleJob } from '@/utils/moraleJobs'
import { message } from 'ant-design-vue'
import { markRaw } from 'vue'
import { useTheme } from '@/composables/useTheme'
import * as XLSX from 'xlsx'
import * as echarts from 'echarts'
import { gsap } from 'gsap'
import {
  MONSTER_TIERS,
  INCOME_CATEGORY_META
} from './morale/moraleConstants'
import monsterMethods from './morale/monsterMethods'
import remarkMethods from './morale/remarkMethods'
import { ScrollTrigger } from 'gsap/ScrollTrigger'
import {
  ArrowLeftOutlined,
  DownOutlined,
  DownloadOutlined,
  LineChartOutlined,
  ReloadOutlined,
  SyncOutlined,
  UpOutlined
} from '@ant-design/icons-vue'

gsap.registerPlugin(ScrollTrigger)


export default {
  name: 'Morale',
  // 趋势图共用全站主题状态，切换外观时保留当前查询与弹窗状态。
  setup() {
    const { isDark } = useTheme()
    return { isDark }
  },
  components: {
    GenshinLedgerIcon,
    MysAccountRoleSelector,
    ArrowLeftOutlined,
    DownOutlined,
    DownloadOutlined,
    LineChartOutlined,
    ReloadOutlined,
    SyncOutlined,
    UpOutlined
  },
  data() {
    return {
      columns: [
        { title: '序号', key: 'index', dataIndex: 'ledger_index', width: '8%', align: 'center' },
        { title: '时间', key: 'time', dataIndex: 'Time', width: '24%' },
        { title: '粒度', key: 'record_type', dataIndex: 'record_type', width: '16%', align: 'center' },
        { title: '收益类型', key: 'action', dataIndex: 'action', width: '20%', align: 'center' },
        { title: '怪物档位', key: 'monster_type', dataIndex: 'monster_type', width: '17%', align: 'center' },
        { title: '摩拉', key: 'num', dataIndex: 'morale', width: '15%', align: 'right' }
      ],
      filters: {
        type: 'today',
        date: this.getTodayDate()
      },
      // 摩拉页面始终使用统一账户选择器提供的账户和角色身份。
      mysSelection: null,
      // 标记用户是否手选日期，默认按原神凌晨 4 点切分游戏日。
      refreshHour: 4,
      dayDateManuallySelected: false,
      dateValue: null,
      resultData: null,
      incomeBook: null,
      // 保存后端查询错误，避免错误口径被误显示成空收益。
      searchError: '',
      isIncomeBookLoading: false,
      isLoading: false,
      isUpdating: false,
      isExportingMorale: false,
      searchRequestId: 0,
      detailRequestId: 0,
        // 每类异步任务独立编号，账户切换和页面卸载统一使旧响应失效。
        identityEpoch: 0,
        trendRequestId: 0,
        updateRequestId: 0,
        exportRequestId: 0,
        disposed: false,
        closeUpdateLoading: null,
      updateStage: 'idle',
      // 后台任务与当前身份绑定，页面离开只取消轮询，不取消服务端已经提交的任务。
      updateJob: null,
      updateAbortController: null,
      updateResult: null,
      updateError: '',
      trendChart: null,
      trendResizeTimer: null,
      // 控制使用说明弹窗的显示与关闭，默认隐藏。
      usageHelpVisible: false,
      weekTrendVisible: false,
      weekTrendLoading: false,
      weekTrendError: '',
      weekTrendPoints: [],
      motionContext: null,
      detailExpanded: false,
      todayDetailData: null,
      todayDetailLoading: false,
      selectedRemarkPeriodKey: '',
      activeTierType: '精英怪',
      detailFilters: {
        keyword: '',
        action: '',
        monsterType: ''
      }
    }
  },
  computed: {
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

    monsterBookData() {
      return this.incomeBookData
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

    eliteShare() {
      return this.monsterBookData.groups?.find(group => group.key === 'elite')?.share || 0
    },

    smallShare() {
      return this.monsterBookData.groups?.find(group => group.key === 'small')?.share || 0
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

    dateFieldLabel() {
      if (this.filters.type === 'today') return '查询日期'
      if (this.filters.type === 'month') return '查询月份'
      return '查询年份'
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

    reportPrimaryRows() {
      return [
        {
          key: 'current',
          icon: 'icon-mora',
          label: '摩拉',
          value: this.formatLedgerAmount(this.filteredTotalMorale),
          note: `${this.formatCount(this.filteredItems.length)} 组 / ${this.formatCount(this.totalSourceRecords)} 条`
        },
        {
          key: 'peak',
          icon: 'icon-star',
          label: '峰值',
          value: this.formatLedgerAmount(this.trendPeak),
          note: this.trendRangeLabel
        },
        {
          key: 'low',
          icon: 'icon-note',
          label: '低谷',
          value: this.formatLedgerAmount(this.trendLowest),
          note: this.remarkPanelSubtitle
        }
      ]
    },

    reportBookRows() {
      return [
        {
          key: 'total',
          icon: 'icon-kill',
          label: '击杀',
          value: `${this.formatCount(this.monsterBookData.total_count)} 只`,
          note: `${this.formatLedgerAmount(this.monsterBookData.total_morale)} 摩拉`
        },
        {
          key: 'elite',
          icon: 'icon-elite',
          label: '精英怪',
          value: `${this.formatCount(this.monsterBookData.elite_count)} 只`,
          note: `${this.formatShare(this.eliteShare)} / ${this.formatLedgerAmount(this.monsterBookData.elite_morale)}`
        },
        {
          key: 'small',
          icon: 'icon-small',
          label: '小怪',
          value: `${this.formatCount(this.monsterBookData.small_count)} 只`,
          note: `${this.formatShare(this.smallShare)} / ${this.formatLedgerAmount(this.monsterBookData.small_morale)}`
        }
      ]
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
          color: '#7b69b6'
        },
        {
          key: 'elite',
          label: '精英怪',
          note: '200 / 400 / 600 / 800 / 1200 / 3000',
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
          color: '#c79a3b'
        },
        {
          key: 'task',
          label: '任务',
          note: '任务/委托',
          unit: '次',
          count: Number(this.incomeBookData.task_count || 0),
          morale: Number(this.incomeBookData.task_morale || 0),
          share: this.categoryShare('task'),
          color: '#4f7e9e'
        },
        {
          key: 'other',
          label: '探索/其他',
          note: '其他来源',
          unit: '次',
          count: other.count,
          morale: other.morale,
          share: other.share,
          color: '#8fa1b2'
        }
      ]
    },

    eliteMoraleBreakdown() {
      // 从当前查询范围的明细、日汇总和月汇总中统一读取精英怪档位数量。
      return this.collectEliteMoraleBreakdown(this.filteredItems)
    },

    reportGroupRows() {
      return [
        {
          key: 'elite',
          label: '精英怪',
          count: Number(this.monsterBookData.elite_count || 0),
          morale: Number(this.monsterBookData.elite_morale || 0),
          share: this.eliteShare,
          color: '#bc8d35'
        },
        {
          key: 'small',
          label: '小怪',
          count: Number(this.monsterBookData.small_count || 0),
          morale: Number(this.monsterBookData.small_morale || 0),
          share: this.smallShare,
          color: '#4da8a7'
        }
      ]
    },

    bentoCards() {
      return [
        {
          key: 'income',
          span: 'span-4',
          accent: 'gold',
          label: '当前筛选收益',
          value: this.formatMorale(this.filteredTotalMorale),
          note: this.resultData?.target_date || '暂无查询范围'
        },
        {
          key: 'book',
          span: 'span-4',
          accent: 'jade',
          label: '收益来源总账',
          value: `${this.formatCount(this.incomeBookData.total_count)} 条`,
          note: `${this.formatMorale(this.incomeBookData.total_morale)} 已分类收益`
        },
        {
          key: 'records',
          span: 'span-4',
          accent: 'hydro',
          label: '原始记录',
          value: `${this.formatCount(this.totalSourceRecords)} 条`,
          note: `${this.formatCount(this.filteredItems.length)} 条当前展示记录`
        },
        {
          key: 'elite',
          span: 'span-3',
          accent: 'coral',
          label: '精英怪收益',
          value: `${this.formatCount(this.monsterBookData.elite_count)} 只`,
          note: `${this.formatMorale(this.monsterBookData.elite_morale)} · ${this.formatShare(this.eliteShare)}`
        },
        {
          key: 'small',
          span: 'span-3',
          accent: 'violet',
          label: '小怪收益',
          value: `${this.formatCount(this.monsterBookData.small_count)} 只`,
          note: `${this.formatMorale(this.monsterBookData.small_morale)} · ${this.formatShare(this.smallShare)}`
        },
        {
          key: 'peak',
          span: 'span-3',
          accent: 'pink',
          label: '曲线峰值',
          value: this.formatMorale(this.trendPeak),
          note: this.trendRangeLabel
        },
        {
          key: 'status',
          span: 'span-3',
          accent: 'paper',
          label: '记录状态',
          value: this.updateFlowBadge,
          note: this.updateResult?.latest_record_time || this.updateResult?.last_record_time || '等待下一次同步'
        }
      ]
    },

    marqueeItems() {
      return this.displayTiers.map(tier => `${tier.type} ${this.formatCount(tier.count)} 只`)
    },

    updatePanelVisible() {
      return this.isUpdating || this.updateStage !== 'idle' || Boolean(this.updateResult) || Boolean(this.updateError)
    },

    updateFlowTitle() {
      // 当前账户主动关闭采集时显示账户状态，提示用户到统一账户管理操作。
      if (this.updateStage === 'disabled') return '当前账户已关闭摩拉更新'
      if (this.updateStage === 'done') return '摩拉记录已刷新'
      if (this.updateStage === 'failed') return '摩拉记录更新失败'
      if (this.updateStage === 'limited') return '更新请求太频繁'
      if (this.updateStage === 'refreshing') return '正在刷新页面数据'
      if (this.updateStage === 'queued') return '摩拉更新已排队'
      if (this.updateStage === 'unknown') return '暂时无法获取更新进度'
      return '正在更新摩拉记录'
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

    updateSteps() {
      const result = this.updateResult || {}
      return [
        {
          key: 'remote',
          title: '获取远程数据',
          text: result.remote_pages
            ? `已读取 ${this.formatCount(result.remote_pages)} 页，${this.formatCount(result.remote_records)} 条远程记录`
            : '连接米游社旅行札记，读取最新摩拉收益',
          status: this.getUpdateStepStatus('remote')
        },
        {
          key: 'database',
          title: '保存数据',
          text: result.status
            ? `新增 ${this.formatCount(result.inserted_records)} 条，跳过 ${this.formatCount(result.skipped_records)} 条已存在记录`
            : '远程数据返回后会按页入库，中断时已完成的页会保留',
          status: this.getUpdateStepStatus('database')
        },
        {
          key: 'view',
          title: '刷新当前页面',
          text: this.updateStage === 'done' ? '统计、趋势和收益来源已经刷新' : '入库完成后自动刷新当前筛选和已展开的详情',
          status: this.getUpdateStepStatus('view')
        }
      ]
    },

    updateResultItems() {
      const result = this.updateResult || {}
      return [
        { label: '远程记录', value: this.formatCount(result.remote_records || 0) },
        { label: '新增入库', value: this.formatCount(result.inserted_records || 0) },
        { label: '已存在跳过', value: this.formatCount(result.skipped_records || 0) },
        { label: '本次摩拉', value: this.formatMorale(result.total_morale || 0) },
        { label: '更新前最新', value: result.last_record_time || '-' },
        { label: '当前最新', value: result.latest_record_time || result.last_record_time || '-' }
      ]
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

    detailPanelTitle() {
      const todayDate = this.filters.type === 'today' ? this.getQueryTodayDate() : this.getTodayDate()
      return this.detailTargetDate === todayDate ? '今日详情' : `${this.detailTargetDate} 详情`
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

    detailMonsterSummary() {
      return this.buildMonsterSummaryFromRecords(this.todayDetailItems)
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

    mainIncomeAmountClass() {
      const length = this.mainIncomeAmount.length
      if (length >= 10) return 'amount-micro'
      if (length >= 8) return 'amount-dense'
      if (length >= 6) return 'amount-long'
      return 'amount-regular'
    },

    mainIncomeSubtitle() {
      const sourceText = `${this.formatCount(this.incomeBookData.total_count)}`
      if (Math.abs(Number(this.filteredTotalMorale || 0)) >= 10000) {
        return `${this.formatMorale(this.filteredTotalMorale)} · ${sourceText}`
      }
      return sourceText
    },

    todayDetailSummaryText() {
      if (!this.todayDetailData) return '默认折叠，展开后加载'
      return `${this.formatCount(this.todayFilteredSourceCount)} 条 · ${this.formatMorale(this.todayFilteredTotalMorale)}`
    },

    filteredTotalMorale() {
      return this.filteredItems.reduce((total, item) => total + this.getRecordNum(item), 0)
    },

    totalSourceRecords() {
      // 主台账与详情面板共用原始来源计数，汇总行不会被当成一条来源。
      return this.filteredItems.reduce((total, item) => total + this.getRecordDetailCount(item), 0)
    },

    remarkPanelSubtitle() {
      if (this.filters.type === 'today') {
        return '今天展示明细；当天不会被压缩，方便查看每笔来源'
      }
      if (this.filters.type === 'month') {
        return '本月按天展示；昨天及更早会自动压成日汇总'
      }
      return '本年按月展示；上个月及更早会自动压成月汇总'
    },

    remarkPeriodRows() {
      return this.trendPoints.map(point => {
        const actions = point.remark_summary?.actions || []
        const details = point.remark_summary?.details || []
        const rows = point.remark_summary?.rows || []
        return {
          key: point.key,
          title: point.fullLabel || point.label,
          shortTitle: point.label,
          morale: point.morale,
          detail_count: point.detail_count,
          actions: actions.map(row => ({ ...row, single_morale: null })),
          details,
          rows
        }
      }).filter(point => point.actions.length > 0 || point.details.length > 0 || point.rows.length > 0)
    },

    activeRemarkPeriod() {
      if (!this.remarkPeriodRows.length) return null
      return this.remarkPeriodRows.find(point => point.key === this.selectedRemarkPeriodKey) || this.remarkPeriodRows[this.remarkPeriodRows.length - 1]
    },

    trendPoints() {
      const buckets = new Map()
      this.filteredItems.forEach(item => {
        const bucket = this.getTrendBucket(item)
        if (!bucket.key) return
        const current = buckets.get(bucket.key) || { ...bucket, morale: 0, detail_count: 0, remark_summary: this.createRemarkSummary() }
        current.morale += this.getRecordNum(item)
        // 趋势周期的条数也沿用原始来源口径，避免旧归档只按展示行计数。
        current.detail_count += this.getRecordDetailCount(item)
        this.mergeRecordRemark(current.remark_summary, item)
        buckets.set(bucket.key, current)
      })
      return [...buckets.values()]
        .map(point => ({ ...point, remark_summary: this.finalizeRemarkSummary(point.remark_summary) }))
        .sort((a, b) => a.key.localeCompare(b.key))
    },

    trendPeak() {
      if (!this.trendPoints.length) return 0
      return Math.max(...this.trendPoints.map(point => point.morale))
    },

    trendLowest() {
      if (!this.trendPoints.length) return 0
      return Math.min(...this.trendPoints.map(point => point.morale))
    },

    trendRangeLabel() {
      if (!this.trendPoints.length) return '暂无趋势数据'
      const first = this.trendPoints[0].label
      const last = this.trendPoints[this.trendPoints.length - 1].label
      return first === last ? first : `${first} ~ ${last}`
    },

    weekTrendHasData() {
      return this.weekTrendPoints.some(point => point.morale !== 0)
    },

    weekTrendTotal() {
      return this.weekTrendPoints.reduce((total, point) => total + Number(point.morale || 0), 0)
    },

    weekTrendAverage() {
      if (!this.weekTrendPoints.length) return 0
      return Math.round(this.weekTrendTotal / this.weekTrendPoints.length)
    },

    weekTrendRangeText() {
      if (!this.weekTrendPoints.length) return '最近 7 天'
      const first = this.weekTrendPoints[0].fullLabel
      const last = this.weekTrendPoints[this.weekTrendPoints.length - 1].fullLabel
      return `${first} ~ ${last}`
    }
  },
  watch: {
    // 主题切换时重建图表，避免合并配置留下暗色提示样式，不触发业务查询。
    isDark() {
      this.disposeTrendChart()
      this.queueTrendChartRender()
    },
    filteredItems: {
      handler() {
        this.syncRemarkPeriodSelection()
        this.$nextTick(() => {
          this.refreshMotion()
        })
      },
      deep: true
    },
    displayTiers() {
      this.$nextTick(() => this.refreshMotion())
    }
  },
  mounted() {
    // 页面首次打开时使用当前 4 点刷新日，4 点前自动落到昨天。
    this.filters.date = this.getQueryTodayDate()
    this.dateValue = this.filters.date
    window.addEventListener('resize', this.resizeTrendChart)
    this.$nextTick(() => this.initMotion())
  },
  beforeUnmount() {
    this.disposed = true
    this.invalidateMysRequests() // 离开页面后不再显示旧请求的提示或触发下载。
    window.removeEventListener('resize', this.resizeTrendChart)
    if (this.trendChart) {
      this.trendChart.dispose()
      this.trendChart = null
    }
    if (this.trendResizeTimer) {
      clearTimeout(this.trendResizeTimer)
      this.trendResizeTimer = null
    }
    if (this.motionContext) {
      this.motionContext.revert()
      this.motionContext = null
    }
  },
  methods: {
    // 摩拉页的查询、趋势和更新提示共用当前角色的脱敏规则。
    maskRoleText(text) {
      return maskRoleMessage(text, this.mysSelection?.uid)
    },
    // 按业务域挂载怪物收益和备注解析方法，保持模板调用名称兼容。
    ...monsterMethods,
    ...remarkMethods,
    // 账户和生命周期变化时同时失效所有查询，并关闭旧账户的进度提示。
    invalidateMysRequests() {
      this.updateAbortController?.abort()
      this.updateAbortController = null
      this.updateJob = null
      this.identityEpoch++
      this.searchRequestId++
      this.detailRequestId++
      this.trendRequestId++
      this.updateRequestId++
      this.exportRequestId++
      if (this.closeUpdateLoading) this.closeUpdateLoading()
      this.closeUpdateLoading = null
      this.isLoading = false
      this.isIncomeBookLoading = false
      this.todayDetailLoading = false
      this.weekTrendLoading = false
      this.isUpdating = false
      this.isExportingMorale = false
    },
    // 账户切换立即清除旧账本和所有异步结果，避免旧账户数据短暂串入页面。
    changeMysSelection(selection) {
      this.mysSelection = selection
      this.invalidateMysRequests()
      this.resultData = null
      this.incomeBook = null
      this.todayDetailData = null
      this.weekTrendPoints = []
      this.weekTrendVisible = false
      this.weekTrendError = ''
      this.updateStage = 'idle'
      this.updateResult = null
      this.updateError = ''
      this.disposeTrendChart()
      this.searchError = ''
      if (selection) {
        this.searchRecords({ silent: true })
        this.restoreMoraleJob() // 刷新页面或切回角色后接续后台进度。
      }
    },

    // 统一构造账户中心身份参数，旧接口行为只在未选择账户时由后端兼容。
    identityParams() {
      if (!this.mysSelection) return {}
      return {
        accountId: this.mysSelection.accountId,
        uid: this.mysSelection.uid,
        region: this.mysSelection.region
      }
    },

    // 账户入口统一回到账户管理页。
    goMysAccounts() {
      this.$router.push('/MysAccounts')
    },

    goBack() {
      this.$router.go(-1)
    },

    getCurrentMonth() {
      const today = new Date()
      return `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}`
    },

    getCurrentYear() {
      return String(new Date().getFullYear())
    },

    getTodayDate() {
      const today = new Date()
      return `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`
    },

    // 4 点前仍属于上一个游戏日，按本地日期运算避免 UTC 跨日。
    getQueryTodayDate() {
      const now = new Date()
      if (this.refreshHour === 4 && now.getHours() < 4) now.setDate(now.getDate() - 1)
      return this.formatDateKey(now)
    },

    // 用本地日历计算次日，正确处理月末和年末。
    nextDateKey(dateKey) {
      const parts = String(dateKey).split('-').map(Number)
      if (parts.length !== 3 || parts.some(part => !Number.isFinite(part))) return dateKey
      const date = new Date(parts[0], parts[1] - 1, parts[2])
      date.setDate(date.getDate() + 1)
      return this.formatDateKey(date)
    },

    onDayDateChange() {
      // 用户选择历史日期后，切换刷新口径时保留该日期。
      this.dayDateManuallySelected = true
      this.searchRecords()
    },

    onRefreshHourChange() {
      if (!this.dayDateManuallySelected) {
        this.filters.date = this.getQueryTodayDate()
        this.dateValue = this.filters.date
      }
      this.searchRecords()
    },

    unwrapResponse(response) {
      return response?.data || response || {}
    },

    onDateChange(date, dateString) {
      this.filters.date = dateString || ''
    },

    onTypeChange() {
      if (this.filters.type === 'today') {
        this.dayDateManuallySelected = false
        this.dateValue = this.getQueryTodayDate()
        this.filters.date = this.dateValue
      } else if (this.filters.type === 'month') {
        this.dateValue = this.getCurrentMonth()
        this.filters.date = this.getCurrentMonth()
      } else {
        this.dateValue = this.getCurrentYear()
        this.filters.date = this.getCurrentYear()
      }
      this.searchRecords()
    },

    getApiQueryType() {
      if (this.filters.type === 'today') return 'day'
      if (this.filters.type === 'month') return 'month'
      return 'year'
    },

    async searchRecords(options = {}) {
      // 无论日期是否有效，都先使旧请求失效并清除旧口径的数据。
      const requestId = ++this.searchRequestId
      this.resetDetailState()
      this.resultData = null
      this.incomeBook = null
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
            ...this.identityParams(),
            type: this.getApiQueryType(),
            date: this.filters.date,
            ...(this.getApiQueryType() === 'day' ? { refresh_hour: this.refreshHour } : {})
          }
        })
        if (requestId !== this.searchRequestId) return
        this.resultData = this.unwrapResponse(response)
        this.syncRemarkPeriodSelection()
        await this.loadIncomeBook(requestId)
        if (requestId !== this.searchRequestId) return
        if (this.detailExpanded) {
          await this.loadTodayDetails(requestId)
        }
        if (requestId !== this.searchRequestId) return // 等待详情期间切换身份后，旧主查询也不能再发出提示。
        if (!options.silent && (!this.resultData?.items || this.resultData.items.length === 0)) {
          message.info('该日期暂无摩拉记录')
        }
      } catch (error) {
        if (requestId !== this.searchRequestId) return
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

    resetFilters() {
      this.refreshHour = 4
      this.dayDateManuallySelected = false
      this.filters = {
        type: 'today',
        date: this.getQueryTodayDate()
      }
      this.dateValue = this.filters.date
      this.searchRecords()
    },

    setActiveTier(type) {
      this.activeTierType = type
    },

    resetDetailState() {
      this.detailRequestId += 1
      this.todayDetailData = null
      this.todayDetailLoading = false
      this.detailFilters.action = ''
      this.detailFilters.monsterType = ''
    },

    formatTime(timeStr) {
      if (!timeStr) return '-'
      return timeStr.replace('T', ' ').substring(0, 19)
    },

    formatRecordTime(record) {
      if (!record) return '-'
      if (record.record_type === 'month') {
        return record.period || this.formatTime(record.Time).substring(0, 7)
      }
      if (record.record_type === 'day') {
        return record.period || this.formatTime(record.Time).substring(0, 10)
      }
      return this.formatTime(record.Time)
    },

    recordKey(record) {
      // 4点归档展开后可能出现相同时间、动作和金额，使用展示序号避免行键重复。
      return record.ledger_index != null
        ? `ledger-${record.ledger_index}`
        : (record.id || `${record.Time || record.period}-${record.action}-${record.morale}`)
    },

    recordTypeText(record) {
      if (record?.is_summary_detail) return '汇总构成'
      const type = record?.record_type || 'detail'
      if (type === 'month') return '月汇总'
      if (type === 'day') return '日汇总'
      return '明细'
    },

    recordTypeColor(record) {
      if (record?.is_summary_detail) return 'blue'
      const type = record?.record_type || 'detail'
      if (type === 'month') return 'purple'
      if (type === 'day') return 'gold'
      return 'green'
    },

    formatMorale(value) {
      const num = Number(value || 0)
      const prefix = num > 0 ? '+' : ''
      return `${prefix}${num.toLocaleString()}`
    },

    formatCount(value) {
      return Number(value || 0).toLocaleString()
    },

    formatLedgerAmount(value) {
      const num = Number(value || 0)
      const abs = Math.abs(num)
      if (abs >= 100000000) return `${(num / 100000000).toFixed(1).replace(/\.0$/, '')}e`
      if (abs >= 10000) return `${(num / 10000).toFixed(1).replace(/\.0$/, '')}w`
      return num.toLocaleString()
    },

    formatSignedLedgerAmount(value) {
      const num = Number(value || 0)
      const prefix = num > 0 ? '+' : ''
      return `${prefix}${this.formatLedgerAmount(num)}`
    },

    formatShare(value) {
      return `${Number(value || 0).toFixed(2)}%`
    },

    shareWidth(value) {
      const num = Math.max(0, Math.min(100, Number(value || 0)))
      if (num > 0 && num < 3) return '3%'
      return `${num}%`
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

    getUpdateStepStatus(step) {
      if (this.updateStage === 'failed') return 'failed'
      if (this.updateStage === 'limited') return step === 'remote' ? 'failed' : 'pending'
      if (this.updateStage === 'done') return 'done'
      if (this.updateStage === 'refreshing') return step === 'view' ? 'active' : 'done'
      if (this.updateStage === 'remote') return step === 'remote' ? 'active' : 'pending'
      return 'pending'
    },

    getTrendBucket(record) {
      const timeText = this.formatTime(record.Time)
      const period = record.period || ''
      const datePart = period.length >= 10 ? period.substring(0, 10) : timeText.substring(0, 10)
      const monthPart = period.length >= 7 ? period.substring(0, 7) : timeText.substring(0, 7)

      if (record?.record_type === 'month') {
        return { key: monthPart, label: monthPart, fullLabel: `${monthPart} 月汇总` }
      }
      if (this.filters.type === 'year') {
        return { key: monthPart, label: monthPart, fullLabel: monthPart }
      }
      return {
        key: datePart,
        label: datePart.length >= 10 ? datePart.substring(5) : datePart,
        fullLabel: datePart
      }
    },

    formatDateKey(date) {
      return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
    },

    getRecentDateKeys(days = 7) {
      const today = new Date()
      today.setHours(12, 0, 0, 0)
      return Array.from({ length: days }, (_, index) => {
        const date = new Date(today)
        date.setDate(today.getDate() - (days - index - 1))
        return this.formatDateKey(date)
      })
    },

    openWeekTrend() {
      this.weekTrendVisible = true
      this.loadWeekTrend()
    },

    async loadWeekTrend() {
      if (!this.mysSelection) {
        this.weekTrendError = '请先选择原神角色。'
        return
      }
      const requestId = ++this.trendRequestId
      const identity = this.identityParams() // 七天查询的所有分支使用同一份身份快照。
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
      if (this.trendChart) this.trendChart.clear()

      try {
        const years = [...new Set(dateKeys.map(key => key.substring(0, 4)))]
        const responses = await Promise.all(years.map(year => api.get('/api/BagStatistics/Morale', {
          params: {
            ...identity,
            type: 'year',
            date: year
          }
        })))

        if (this.disposed || requestId !== this.trendRequestId) return
        responses.forEach(response => {
          const data = this.unwrapResponse(response)
          this.collectWeekTrendRecords(data?.items, pointMap)
        })
        this.weekTrendPoints = dateKeys.map(key => pointMap.get(key))
      } catch (error) {
        if (this.disposed || requestId !== this.trendRequestId) return
        console.error('查询最近7天摩拉趋势失败:', error)
        this.weekTrendError = error?.error || error?.message || '请确认后端服务正常后重试'
      } finally {
        if (!this.disposed && requestId === this.trendRequestId) {
          this.weekTrendLoading = false
          this.queueTrendChartRender()
        }
      }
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

    queueTrendChartRender() {
      this.$nextTick(() => {
        if (this.disposed || !this.weekTrendVisible || this.weekTrendLoading || this.weekTrendError || !this.weekTrendHasData) return
        this.renderTrendChart()
        if (this.trendResizeTimer) clearTimeout(this.trendResizeTimer)
        this.trendResizeTimer = setTimeout(() => this.resizeTrendChart(), 320)
      })
    },

    renderTrendChart() {
      const chartEl = this.$refs.trendChartRef
      if (!chartEl) return

      if (this.trendChart && this.trendChart.getDom && this.trendChart.getDom() !== chartEl) {
        this.trendChart.dispose()
        this.trendChart = null
      }
      if (!this.trendChart) {
        this.trendChart = markRaw(echarts.init(chartEl))
      }
      if (!this.weekTrendPoints.length) {
        this.trendChart.clear()
        return
      }

      const labels = this.weekTrendPoints.map(point => point.label)
      const moraleSeries = this.weekTrendPoints.map(point => point.morale)

      this.trendChart.setOption({
        backgroundColor: 'transparent',
        color: ['#c89634'],
        tooltip: {
          show: false,
          // 保持提示默认隐藏，预设暗色外观以兼容图表内的提示调用。
          ...(this.isDark ? { backgroundColor: '#1b2540', borderColor: 'rgba(160, 185, 235, 0.22)', textStyle: { color: '#e3e9f6' } } : {})
        },
        grid: { left: 20, right: 22, top: 52, bottom: 18, containLabel: true },
        xAxis: {
          type: 'category',
          boundaryGap: false,
          data: labels,
          axisLine: { lineStyle: { color: this.isDark ? 'rgba(160, 185, 235, 0.22)' : 'rgba(53, 78, 103, 0.28)' } },
          axisTick: { show: false },
          axisLabel: { color: this.isDark ? '#93a2c3' : '#5d6f82', fontWeight: 700 }
        },
        yAxis: {
          type: 'value',
          axisLabel: { color: this.isDark ? '#93a2c3' : '#5d6f82', formatter: value => this.formatWanAmount(value) },
          splitLine: { lineStyle: { color: this.isDark ? 'rgba(160, 185, 235, 0.14)' : 'rgba(53, 78, 103, 0.14)', type: 'dashed' } }
        },
        series: [
          {
            name: '摩拉收益',
            type: 'line',
            smooth: 0.35,
            symbol: 'circle',
            symbolSize: 8,
            data: moraleSeries,
            label: {
              show: true,
              position: 'top',
              distance: 10,
              color: this.isDark ? '#e3e9f6' : '#8c671d',
              fontSize: 13,
              fontWeight: 800,
              formatter: params => this.formatWanAmount(params.value)
            },
            itemStyle: { color: '#c89634', borderColor: this.isDark ? '#1b2540' : '#f7fbfd', borderWidth: 2 },
            lineStyle: { width: 3, shadowColor: this.isDark ? 'transparent' : 'rgba(200, 150, 52, 0.24)', shadowBlur: 12 },
            areaStyle: {
              // 暗夜模式使用透明蓝色填充，与玻璃面板保持一致。
              color: this.isDark ? 'rgba(22, 104, 220, 0.22)' : new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                { offset: 0, color: 'rgba(200, 150, 52, 0.25)' },
                { offset: 1, color: 'rgba(82, 127, 165, 0.03)' }
              ])
            }
          }
        ]
      })
      this.resizeTrendChart()
    },

    resizeTrendChart() {
      if (this.trendChart) this.trendChart.resize()
    },

    disposeTrendChart() {
      if (this.trendResizeTimer) {
        clearTimeout(this.trendResizeTimer)
        this.trendResizeTimer = null
      }
      if (this.trendChart) {
        this.trendChart.dispose()
        this.trendChart = null
      }
    },

    formatWanAmount(value) {
      const num = Number(value || 0)
      if (num === 0) return '0w'
      const wan = num / 10000
      const digits = Math.abs(wan) < 1 ? 2 : 1
      return `${wan.toFixed(digits).replace(/\.?0+$/, '')}w`
    },

    // 只恢复当前角色仍在运行的任务，迟到状态不能改变用户新启动的操作。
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

    selectRemarkPeriod() {
      // 兼容旧调用但不再保存隐藏子周期，详情始终按当前筛选范围加载。
      this.selectedRemarkPeriodKey = ''
      this.todayDetailData = null
      this.detailFilters.action = ''
      this.detailFilters.monsterType = ''
      this.detailExpanded = true
      this.loadTodayDetails()
    },

    syncRemarkPeriodSelection() {
      // 当前页面没有可见的子周期入口，清空旧状态避免详情误用最后趋势周期。
      this.selectedRemarkPeriodKey = ''
    },

    initMotion() {
      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
      if (this.motionContext) this.motionContext.revert()
      this.motionContext = gsap.context(() => {
        gsap.from('.motion-rise', {
          y: 28,
          opacity: 0,
          duration: 0.9,
          stagger: 0.08,
          ease: 'power3.out'
        })
        gsap.utils.toArray('.motion-scale').forEach(element => {
          gsap.fromTo(
            element,
            { scale: 0.94, opacity: 0.46 },
            {
              scale: 1,
              opacity: 1,
              ease: 'none',
              scrollTrigger: {
                trigger: element,
                start: 'top 86%',
                end: 'top 42%',
                scrub: true
              }
            }
          )
        })
        gsap.utils.toArray('.monster-tier-card').forEach((card, index) => {
          gsap.fromTo(
            card,
            { y: 72 + index * 10, scale: 0.9, opacity: 0.28 },
            {
              y: 0,
              scale: 1,
              opacity: 1,
              ease: 'none',
              scrollTrigger: {
                trigger: card,
                start: 'top 90%',
                end: 'top 50%',
                scrub: true
              }
            }
          )
        })
      }, this.$el)
    },

    refreshMotion() {
      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
      ScrollTrigger.refresh()
    }
  }
}
</script>

<style scoped>
.morale-dashboard {
  --bg: #080b10;
  --panel: rgba(15, 19, 28, 0.82);
  --panel-strong: rgba(24, 29, 40, 0.92);
  --line: rgba(246, 230, 188, 0.16);
  --text: #f7eed6;
  --muted: rgba(247, 238, 214, 0.66);
  --gold: #f4c76a;
  --jade: #62d6a3;
  --hydro: #61c8ff;
  --violet: #9c7cff;
  --coral: #ff846b;
  --paper: #f6e6bc;
  position: relative;
  min-height: 100vh;
  width: 100%;
  max-width: 100%;
  overflow-x: hidden;
  padding: 28px clamp(18px, 4vw, 54px) 56px;
  color: var(--text);
  font-family: 'Outfit', 'PingFang SC', 'Microsoft YaHei', sans-serif;
  background:
    radial-gradient(circle at 16% 8%, rgba(98, 214, 163, 0.18), transparent 28vw),
    radial-gradient(circle at 84% 18%, rgba(244, 199, 106, 0.18), transparent 30vw),
    linear-gradient(135deg, #080b10 0%, #12151d 42%, #090c12 100%);
}

.ambient-layer {
  position: fixed;
  inset: 0;
  pointer-events: none;
  opacity: 0.42;
  background-image:
    linear-gradient(rgba(246, 230, 188, 0.035) 1px, transparent 1px),
    linear-gradient(90deg, rgba(246, 230, 188, 0.035) 1px, transparent 1px);
  background-size: 72px 72px;
  mask-image: radial-gradient(circle at center, black, transparent 76%);
}

.dashboard-nav {
  position: sticky;
  top: 18px;
  z-index: 20;
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  gap: 18px;
  max-width: 1420px;
  margin: 0 auto;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 999px;
  background: rgba(8, 11, 16, 0.76);
  box-shadow: 0 18px 50px rgba(0, 0, 0, 0.28);
  backdrop-filter: blur(22px);
}

.nav-brand,
.nav-actions,
.nav-back,
.solid-button,
.ghost-button {
  display: inline-flex;
  align-items: center;
}

.nav-brand {
  gap: 10px;
  color: var(--paper);
  font-size: 0.96rem;
  font-weight: 800;
  white-space: nowrap;
}

.brand-mark {
  width: 30px;
  height: 30px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  color: #171108;
  background: linear-gradient(135deg, var(--gold), var(--paper));
  box-shadow: 0 0 26px rgba(244, 199, 106, 0.45);
}

.nav-actions {
  justify-content: flex-end;
  gap: 10px;
}

.nav-back {
  width: auto;
  justify-self: start;
}

.nav-brand {
  justify-self: center;
}

.nav-actions {
  justify-self: end;
}

.solid-button,
.ghost-button {
  min-height: 42px;
  gap: 9px;
  border: 0;
  border-radius: 999px;
  padding: 0 16px;
  font: inherit;
  font-weight: 800;
  cursor: pointer;
  transition: transform 0.2s ease, border-color 0.2s ease, background 0.2s ease, opacity 0.2s ease;
}

.solid-button {
  color: #171108;
  background: linear-gradient(135deg, var(--gold), #fff1b8);
  box-shadow: 0 12px 30px rgba(244, 199, 106, 0.25);
}

.ghost-button {
  color: var(--text);
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(246, 230, 188, 0.18);
}

.solid-button:hover,
.ghost-button:hover {
  transform: translateY(-2px);
}

.solid-button:disabled,
.ghost-button:disabled {
  cursor: not-allowed;
  opacity: 0.52;
  transform: none;
}

.hero-section {
  display: grid;
  grid-template-columns: minmax(0, 1.06fr) minmax(360px, 0.94fr);
  gap: clamp(34px, 6vw, 86px);
  align-items: center;
  max-width: 1420px;
  margin: 0 auto;
  padding: clamp(86px, 12vw, 156px) 0 clamp(92px, 12vw, 168px);
}

.hero-copy h1 {
  max-width: min(1180px, calc(100vw - 48px));
  margin: 0;
  color: var(--text);
  font-size: clamp(3rem, 5vw, 5.4rem);
  line-height: 0.96;
  font-weight: 800;
  letter-spacing: 0;
}

.inline-world {
  display: inline-block;
  width: clamp(92px, 12vw, 154px);
  height: clamp(36px, 5vw, 58px);
  margin: 0 10px;
  border-radius: 999px;
  vertical-align: middle;
  background-image:
    linear-gradient(rgba(8, 11, 16, 0.1), rgba(8, 11, 16, 0.2)),
    url('https://picsum.photos/seed/teyvat-gold-map/420/160');
  background-size: cover;
  background-position: center;
  filter: saturate(0.8) contrast(1.18);
  box-shadow: inset 0 0 0 1px rgba(246, 230, 188, 0.3), 0 12px 30px rgba(0, 0, 0, 0.36);
}

.hero-copy p,
.section-copy p,
.trend-copy p,
.action-footer p {
  max-width: 680px;
  margin: 26px 0 0;
  color: var(--muted);
  font-size: clamp(1rem, 1.4vw, 1.18rem);
  line-height: 1.7;
}

.hero-controls {
  display: grid;
  grid-template-columns: minmax(160px, 190px) minmax(210px, 260px) auto;
  gap: 12px;
  align-items: end;
  margin-top: 38px;
  max-width: 720px;
}

.control-field {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 8px;
}

.control-field span {
  color: rgba(246, 230, 188, 0.7);
  font-size: 0.82rem;
  font-weight: 800;
}

.control-select,
.dark-input {
  width: 100%;
  min-height: 44px;
  border: 1px solid rgba(246, 230, 188, 0.18);
  border-radius: 14px;
  color: var(--text);
  background: rgba(8, 11, 16, 0.62);
  outline: none;
  font: inherit;
  font-weight: 700;
}

.control-select {
  padding: 0 14px;
}

.dark-input {
  padding: 0 14px;
}

.search-button {
  min-height: 44px;
  justify-content: center;
}

.hero-visual {
  position: relative;
  min-height: 560px;
  border-radius: 32px;
}

.map-plate {
  position: absolute;
  inset: 34px 0 40px;
  border-radius: 32px;
  border: 1px solid rgba(246, 230, 188, 0.16);
  background:
    radial-gradient(circle at 55% 45%, rgba(244, 199, 106, 0.22), transparent 21%),
    linear-gradient(rgba(8, 11, 16, 0.16), rgba(8, 11, 16, 0.9)),
    url('https://picsum.photos/seed/genshin-ledger-map/1000/1200');
  background-size: cover;
  background-position: center;
  filter: contrast(1.1) saturate(0.72);
  box-shadow: 0 34px 100px rgba(0, 0, 0, 0.42);
  overflow: hidden;
}

.map-plate::after {
  content: '';
  position: absolute;
  inset: 14%;
  border-radius: 50%;
  border: 1px solid rgba(244, 199, 106, 0.28);
  box-shadow: 0 0 80px rgba(244, 199, 106, 0.22), inset 0 0 80px rgba(97, 200, 255, 0.08);
}

.hero-stat,
.share-orbit {
  position: absolute;
  border: 1px solid rgba(246, 230, 188, 0.18);
  background: rgba(8, 11, 16, 0.74);
  backdrop-filter: blur(18px);
  box-shadow: 0 22px 50px rgba(0, 0, 0, 0.28);
}

.hero-stat {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 210px;
  padding: 18px 20px;
  border-radius: 22px;
}

.hero-stat span,
.share-orbit span {
  color: var(--muted);
  font-size: 0.82rem;
  font-weight: 800;
}

.hero-stat strong {
  color: var(--gold);
  font-size: clamp(1.7rem, 3vw, 2.5rem);
  line-height: 1;
}

.hero-stat.primary {
  top: 0;
  left: 26px;
}

.hero-stat.secondary {
  right: 18px;
  bottom: 18px;
}

.share-orbit {
  left: 0;
  right: 88px;
  bottom: 126px;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 1px;
  overflow: hidden;
  border-radius: 22px;
}

.share-orbit div {
  padding: 18px;
  background: rgba(255, 255, 255, 0.035);
}

.share-orbit strong {
  display: block;
  margin-top: 5px;
  color: var(--jade);
  font-size: 1.5rem;
}

.update-flow-panel,
.trend-section,
.remark-panel,
.detail-section,
.action-footer {
  max-width: 1420px;
  margin: 0 auto;
  border: 1px solid var(--line);
  border-radius: 28px;
  background: var(--panel);
  box-shadow: 0 28px 80px rgba(0, 0, 0, 0.28);
  backdrop-filter: blur(18px);
}

.update-flow-panel {
  padding: 26px;
  margin-bottom: 64px;
}

.update-flow-head,
.trend-section,
.remark-period-head,
.detail-toggle,
.action-footer {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 24px;
}

.update-flow-head h2,
.section-copy h2,
.trend-copy h2,
.action-footer h2 {
  margin: 0;
  color: var(--text);
  font-size: clamp(1.8rem, 3vw, 3rem);
  line-height: 1;
  letter-spacing: 0;
}

.update-flow-head p {
  margin: 8px 0 0;
  color: var(--muted);
}

.status-chip {
  flex: 0 0 auto;
  padding: 9px 14px;
  border-radius: 999px;
  color: #171108;
  background: var(--gold);
  font-weight: 900;
}

.status-failed,
.status-limited {
  background: var(--coral);
}

.status-done {
  background: var(--jade);
}

.update-steps,
.update-result-grid,
.detail-monster-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin-top: 22px;
}

.update-step,
.update-result-grid > div,
.detail-monster-summary > div {
  min-width: 0;
  border: 1px solid rgba(246, 230, 188, 0.13);
  border-radius: 18px;
  padding: 16px;
  background: rgba(255, 255, 255, 0.045);
}

.update-step {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 12px;
}

.step-dot {
  width: 12px;
  height: 12px;
  margin-top: 4px;
  border-radius: 50%;
  background: rgba(246, 230, 188, 0.28);
}

.step-active .step-dot {
  background: var(--gold);
  box-shadow: 0 0 20px rgba(244, 199, 106, 0.6);
}

.step-done .step-dot {
  background: var(--jade);
}

.step-failed .step-dot {
  background: var(--coral);
}

.update-step strong,
.update-result-grid strong,
.detail-monster-summary strong {
  display: block;
  color: var(--text);
  font-size: 1rem;
  font-weight: 800;
}

.update-step span,
.update-result-grid span,
.detail-monster-summary span,
.detail-monster-summary small {
  display: block;
  color: var(--muted);
  line-height: 1.45;
}

.bento-section,
.monster-book-section,
.trend-section,
.remark-panel,
.detail-section,
.action-footer {
  margin-top: clamp(82px, 12vw, 148px);
}

.section-copy {
  max-width: 1420px;
  margin: 0 auto 26px;
}

.section-copy.compact {
  margin-bottom: 18px;
}

.bento-grid {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  grid-auto-flow: dense;
  gap: 14px;
  max-width: 1420px;
  margin: 0 auto;
}

.bento-card {
  min-height: 190px;
  border: 1px solid rgba(246, 230, 188, 0.14);
  border-radius: 24px;
  padding: 24px;
  background:
    linear-gradient(145deg, rgba(255, 255, 255, 0.075), rgba(255, 255, 255, 0.025)),
    rgba(15, 19, 28, 0.88);
  overflow: hidden;
  transition: transform 0.28s ease, border-color 0.28s ease;
}

.bento-card:hover {
  transform: translateY(-5px);
  border-color: rgba(244, 199, 106, 0.42);
}

.bento-card.span-5 {
  grid-column: span 5;
}

.bento-card.span-4 {
  grid-column: span 4;
}

.bento-card.span-3 {
  grid-column: span 3;
}

.bento-card span {
  display: block;
  color: var(--muted);
  font-size: 0.88rem;
  font-weight: 800;
}

.bento-card strong {
  display: block;
  margin-top: 18px;
  color: var(--text);
  font-size: clamp(2rem, 4vw, 3.4rem);
  line-height: 0.94;
  letter-spacing: 0;
}

.bento-card p {
  margin: 18px 0 0;
  color: var(--muted);
  line-height: 1.5;
}

.accent-gold strong { color: var(--gold); }
.accent-jade strong { color: var(--jade); }
.accent-hydro strong { color: var(--hydro); }
.accent-violet strong { color: var(--violet); }
.accent-coral strong { color: var(--coral); }
.accent-paper strong { color: var(--paper); }

.tier-marquee {
  max-width: 1420px;
  margin: 0 auto 18px;
  overflow: hidden;
  border-block: 1px solid rgba(246, 230, 188, 0.1);
}

.marquee-track {
  display: flex;
  width: max-content;
  animation: marquee 28s linear infinite;
}

.marquee-track span {
  padding: 14px 26px;
  color: rgba(246, 230, 188, 0.48);
  font-weight: 900;
  white-space: nowrap;
}

@keyframes marquee {
  to { transform: translateX(-50%); }
}

.monster-accordion {
  display: flex;
  gap: 12px;
  max-width: 1420px;
  min-height: 420px;
  margin: 0 auto;
}

.monster-tier-card {
  flex: 1 1 0;
  min-width: 0;
  border: 1px solid rgba(246, 230, 188, 0.15);
  border-radius: 28px;
  padding: 26px;
  color: var(--text);
  text-align: left;
  cursor: pointer;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.07), rgba(255, 255, 255, 0.02)),
    rgba(15, 19, 28, 0.86);
  overflow: hidden;
  transition: flex 0.55s cubic-bezier(.22, 1, .36, 1), transform 0.28s ease, border-color 0.28s ease;
}

.monster-tier-card.active {
  flex: 2.6 1 0;
  border-color: rgba(244, 199, 106, 0.5);
  background:
    radial-gradient(circle at 80% 14%, rgba(244, 199, 106, 0.22), transparent 28%),
    rgba(24, 29, 40, 0.94);
}

.monster-tier-card:hover {
  transform: translateY(-4px);
}

.tier-kind,
.tier-unit {
  display: block;
  color: var(--muted);
  font-size: 0.88rem;
  font-weight: 900;
}

.monster-tier-card strong {
  display: block;
  margin-top: 22px;
  color: var(--gold);
  font-size: clamp(2.4rem, 5vw, 5rem);
  line-height: 0.86;
}

.monster-tier-card p {
  max-width: 360px;
  margin: 28px 0 0;
  color: var(--muted);
  line-height: 1.65;
  opacity: 0;
  transform: translateY(12px);
  transition: opacity 0.28s ease, transform 0.28s ease;
}

.monster-tier-card.active p {
  opacity: 1;
  transform: translateY(0);
}

.tier-bottom {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  margin-top: 42px;
  color: var(--jade);
  font-weight: 900;
}

.trend-section {
  align-items: stretch;
  padding: 28px;
}

.trend-copy {
  flex: 0 0 min(360px, 34%);
}

.trend-copy p {
  margin-top: 14px;
}

.trend-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 24px;
}

.trend-pills span {
  padding: 8px 12px;
  border-radius: 999px;
  color: var(--paper);
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(246, 230, 188, 0.14);
  font-weight: 800;
}

.trend-chart {
  flex: 1;
  min-width: 0;
  min-height: 420px;
}

.remark-panel {
  padding: 28px;
}

.remark-period-tabs {
  display: flex;
  gap: 10px;
  overflow-x: auto;
  padding-bottom: 8px;
}

.remark-period-tab {
  flex: 0 0 auto;
  min-width: 138px;
  border: 1px solid rgba(246, 230, 188, 0.14);
  border-radius: 16px;
  padding: 12px 14px;
  color: var(--text);
  text-align: left;
  cursor: pointer;
  background: rgba(255, 255, 255, 0.05);
}

.remark-period-tab.active {
  border-color: rgba(244, 199, 106, 0.56);
  background: rgba(244, 199, 106, 0.12);
}

.remark-period-tab span,
.remark-period-tab strong {
  display: block;
}

.remark-period-tab span {
  color: var(--muted);
  font-weight: 800;
}

.remark-period-tab strong {
  margin-top: 4px;
  color: var(--gold);
}

.remark-period-card {
  margin-top: 18px;
}

.remark-period-head {
  padding-bottom: 18px;
  border-bottom: 1px solid rgba(246, 230, 188, 0.12);
}

.remark-period-head span,
.remark-period-head strong {
  display: block;
}

.remark-period-head span:last-child {
  color: var(--gold);
  font-size: 1.4rem;
  font-weight: 900;
}

.remark-period-head strong {
  margin-top: 4px;
  color: var(--muted);
}

.remark-block {
  margin-top: 22px;
}

.remark-block h3 {
  margin: 0 0 12px;
  color: var(--paper);
  font-size: 1rem;
}

.remark-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 12px;
}

.remark-item {
  border: 1px solid rgba(246, 230, 188, 0.12);
  border-radius: 16px;
  padding: 14px;
  background: rgba(255, 255, 255, 0.045);
}

.remark-item span,
.remark-item strong,
.remark-item small {
  display: block;
}

.remark-item span {
  color: var(--text);
  font-weight: 800;
}

.remark-item strong {
  margin-top: 8px;
  color: var(--gold);
}

.remark-item small {
  margin-top: 4px;
  color: var(--muted);
}

.detail-section {
  overflow: hidden;
}

.detail-toggle {
  width: 100%;
  border: 0;
  padding: 26px 28px;
  color: var(--text);
  text-align: left;
  cursor: pointer;
  background: transparent;
}

.detail-toggle span:first-child {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.detail-toggle strong {
  font-size: 1.5rem;
}

.detail-toggle small,
.detail-toggle > span:last-child {
  color: var(--muted);
  font-weight: 800;
}

.detail-body {
  padding: 0 28px 28px;
}

.detail-toolbar {
  display: grid;
  grid-template-columns: minmax(260px, 1fr) minmax(160px, 220px) minmax(160px, 220px) auto;
  gap: 12px;
  align-items: center;
  margin-bottom: 18px;
}

.detail-monster-summary {
  margin: 0 0 18px;
}

.panel-empty {
  max-width: 1420px;
  margin: 0 auto;
  border: 1px solid rgba(246, 230, 188, 0.14);
  border-radius: 22px;
  padding: 36px 24px;
  color: var(--muted);
  text-align: center;
  background: rgba(255, 255, 255, 0.045);
}

.monster-book-empty {
  display: grid;
  gap: 8px;
  background:
    linear-gradient(135deg, rgba(244, 199, 106, 0.12), rgba(98, 214, 163, 0.06)),
    rgba(255, 255, 255, 0.04);
}

.monster-book-empty strong {
  color: var(--text);
  font-size: 1.05rem;
}

.monster-book-empty span {
  color: var(--muted);
}

.morale-table :deep(.ant-table) {
  color: var(--text) !important;
  background: transparent !important;
}

.morale-table :deep(.ant-table-container),
.morale-table :deep(table) {
  border-color: rgba(246, 230, 188, 0.14) !important;
}

.morale-table :deep(.ant-table-thead > tr > th) {
  color: var(--paper) !important;
  background: rgba(244, 199, 106, 0.12) !important;
  border-bottom: 1px solid rgba(246, 230, 188, 0.16) !important;
}

.morale-table :deep(.ant-table-tbody > tr > td) {
  color: var(--text) !important;
  background: rgba(255, 255, 255, 0.035) !important;
  border-bottom: 1px solid rgba(246, 230, 188, 0.1) !important;
}

.morale-table :deep(.ant-table-tbody > tr:hover > td) {
  background: rgba(244, 199, 106, 0.08) !important;
}

.morale-table :deep(.ant-pagination-item),
.morale-table :deep(.ant-select-selector) {
  background: rgba(255, 255, 255, 0.06) !important;
  border-color: rgba(246, 230, 188, 0.14) !important;
}

.index-cell,
.time-cell,
.muted-cell {
  color: var(--muted);
  font-weight: 700;
}

.income-num {
  color: var(--gold);
  font-weight: 900;
}

.mobile-view {
  display: none !important;
}

.mobile-card-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mobile-card {
  border: 1px solid rgba(246, 230, 188, 0.13);
  border-radius: 18px;
  padding: 16px;
  background: rgba(255, 255, 255, 0.045);
}

.mobile-card div {
  display: flex;
  justify-content: space-between;
  gap: 14px;
  padding: 8px 0;
  border-bottom: 1px solid rgba(246, 230, 188, 0.1);
}

.mobile-card div:last-child {
  border-bottom: 0;
}

.mobile-card span {
  color: var(--muted);
}

.mobile-card strong {
  color: var(--text);
  text-align: right;
}

.action-footer {
  align-items: center;
  padding: 34px;
}

.action-footer p {
  margin-top: 12px;
}

.footer-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  justify-content: flex-end;
}

.detail-collapse-enter-active,
.detail-collapse-leave-active {
  transition: all 0.25s ease;
  overflow: hidden;
}

.detail-collapse-enter-from,
.detail-collapse-leave-to {
  opacity: 0;
  transform: translateY(-10px);
  max-height: 0;
}

.detail-collapse-enter-to,
.detail-collapse-leave-from {
  opacity: 1;
  transform: translateY(0);
  max-height: 1400px;
}

@media (prefers-reduced-motion: reduce) {
  *,
  *::before,
  *::after {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    scroll-behavior: auto !important;
    transition-duration: 0.01ms !important;
  }
}

@media (max-width: 980px) {
  .dashboard-nav,
  .hero-section,
  .trend-section,
  .action-footer {
    grid-template-columns: 1fr;
  }

  .dashboard-nav {
    border-radius: 26px;
  }

  .nav-brand {
    justify-content: center;
    order: -1;
  }

  .nav-actions {
    justify-content: stretch;
  }

  .nav-actions .ghost-button,
  .nav-actions .solid-button,
  .nav-back {
    flex: 1;
    justify-content: center;
  }

  .hero-section {
    grid-template-columns: 1fr;
    padding-top: 72px;
  }

  .hero-controls {
    grid-template-columns: 1fr;
  }

  .hero-visual {
    min-height: 470px;
  }

  .bento-grid {
    grid-template-columns: 1fr;
  }

  .bento-card.span-5,
  .bento-card.span-4,
  .bento-card.span-3 {
    grid-column: span 1;
  }

  .monster-accordion {
    flex-direction: column;
    min-height: auto;
  }

  .monster-tier-card,
  .monster-tier-card.active {
    flex: 1 1 auto;
  }

  .monster-tier-card p {
    opacity: 1;
    transform: none;
  }

  .update-steps,
  .update-result-grid,
  .detail-monster-summary {
    grid-template-columns: 1fr;
  }

  .trend-section {
    flex-direction: column;
  }

  .trend-copy {
    flex-basis: auto;
  }

  .detail-toolbar {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .morale-dashboard {
    padding: 16px 12px 40px;
  }

  .dashboard-nav {
    position: relative;
    top: 0;
    grid-template-columns: 1fr;
  }

  .nav-actions {
    display: grid;
    grid-template-columns: 1fr 1fr;
  }

  .hero-copy h1 {
    font-size: clamp(2.8rem, 14vw, 4rem);
  }

  .inline-world {
    width: 92px;
    height: 36px;
  }

  .hero-stat.primary {
    left: 12px;
  }

  .hero-stat.secondary {
    right: 12px;
  }

  .share-orbit {
    left: 12px;
    right: 12px;
    grid-template-columns: 1fr;
  }

  .desktop-view {
    display: none !important;
  }

  .mobile-view {
    display: block !important;
  }

  .update-flow-panel,
  .trend-section,
  .remark-panel,
  .detail-body,
  .action-footer {
    padding: 18px;
  }

  .detail-toggle {
    flex-direction: column;
    padding: 20px;
  }

  .trend-chart {
    min-height: 320px;
  }

  .footer-actions {
    width: 100%;
    justify-content: stretch;
  }

  .footer-actions .solid-button,
  .footer-actions .ghost-button {
    flex: 1;
    justify-content: center;
  }
}
/* Fan anime ledger skin */
.morale-dashboard {
  --bg: #fff7fb;
  --panel: rgba(255, 255, 255, 0.88);
  --panel-strong: rgba(255, 255, 255, 0.96);
  --line: rgba(120, 75, 103, 0.16);
  --text: #49303f;
  --muted: rgba(73, 48, 63, 0.64);
  --gold: #f5b84b;
  --jade: #46c5a5;
  --hydro: #55b8ff;
  --violet: #9b86ff;
  --coral: #ff7f97;
  --pink: #ff7fb7;
  --paper: #fffefd;
  --ink: #49303f;
  position: relative;
  isolation: isolate;
  min-height: 100vh;
  width: 100%;
  max-width: 100%;
  overflow-x: hidden;
  padding: 24px clamp(16px, 4vw, 52px) 54px;
  color: var(--text);
  font-family: 'Outfit', 'PingFang SC', 'Microsoft YaHei', sans-serif;
  background:
    linear-gradient(90deg, rgba(255, 127, 183, 0.08) 1px, transparent 1px),
    linear-gradient(rgba(85, 184, 255, 0.08) 1px, transparent 1px),
    radial-gradient(circle at 16% 12%, rgba(255, 127, 183, 0.32), transparent 24vw),
    radial-gradient(circle at 88% 18%, rgba(85, 184, 255, 0.24), transparent 26vw),
    linear-gradient(135deg, #fff7fb 0%, #f5fbff 46%, #fffdf7 100%);
  background-size: 34px 34px, 34px 34px, auto, auto, auto;
}

.ambient-layer {
  position: fixed;
  inset: 0;
  pointer-events: none;
  opacity: 0.42;
  background-image:
    radial-gradient(circle, rgba(73, 48, 63, 0.12) 1px, transparent 1.3px),
    linear-gradient(135deg, rgba(255, 255, 255, 0.2), transparent 58%);
  background-size: 18px 18px, auto;
  mask-image: linear-gradient(to bottom, black, transparent 88%);
  z-index: -1;
}

.dashboard-nav,
.update-flow-panel,
.trend-section,
.remark-panel,
.detail-section,
.action-footer {
  max-width: 1440px;
  border: 2px solid rgba(73, 48, 63, 0.12);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: 10px 10px 0 rgba(255, 127, 183, 0.13), 0 20px 60px rgba(73, 48, 63, 0.08);
  backdrop-filter: blur(18px);
}

.dashboard-nav {
  position: sticky;
  top: 16px;
  z-index: 30;
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  gap: 16px;
  margin: 0 auto;
  padding: 10px;
}

.nav-brand,
.nav-actions,
.nav-back,
.solid-button,
.ghost-button {
  display: inline-flex;
  align-items: center;
}

.nav-brand {
  gap: 10px;
  color: var(--text);
  font-weight: 900;
  white-space: nowrap;
}

.brand-mark {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  border: 2px solid rgba(73, 48, 63, 0.2);
  border-radius: 50%;
  color: #ffffff;
  background: linear-gradient(135deg, #ff7fb7, #f5b84b);
  box-shadow: 4px 4px 0 rgba(73, 48, 63, 0.12);
}

.nav-actions {
  justify-content: flex-end;
  gap: 10px;
}

.solid-button,
.ghost-button {
  min-height: 42px;
  gap: 8px;
  border-radius: 8px;
  padding: 0 15px;
  font: inherit;
  font-weight: 900;
  cursor: pointer;
  transition: transform 0.22s ease, box-shadow 0.22s ease, opacity 0.22s ease;
}

.solid-button {
  border: 2px solid rgba(73, 48, 63, 0.14);
  color: #ffffff;
  background: linear-gradient(135deg, #ff6fac, #ff8f7f);
  box-shadow: 5px 5px 0 rgba(73, 48, 63, 0.14);
}

.ghost-button {
  border: 2px solid rgba(73, 48, 63, 0.12);
  color: var(--text);
  background: rgba(255, 255, 255, 0.86);
  box-shadow: 4px 4px 0 rgba(85, 184, 255, 0.12);
}

.solid-button:hover,
.ghost-button:hover {
  transform: translate(-2px, -2px);
  box-shadow: 8px 8px 0 rgba(73, 48, 63, 0.13);
}

.solid-button:disabled,
.ghost-button:disabled {
  cursor: not-allowed;
  opacity: 0.54;
  transform: none;
}

.hero-section {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 0.92fr) minmax(400px, 1.08fr);
  gap: clamp(34px, 6vw, 86px);
  align-items: center;
  max-width: 1440px;
  margin: 0 auto;
  padding: clamp(52px, 7vw, 92px) 0 clamp(54px, 7vw, 94px);
}

.hero-copy h1 {
  max-width: min(1120px, calc(100vw - 32px));
  margin: 0;
  color: var(--text);
  font-size: clamp(2.7rem, 5.2vw, 5.9rem);
  line-height: 0.94;
  font-weight: 900;
  letter-spacing: 0;
  text-shadow: 4px 4px 0 rgba(255, 127, 183, 0.16);
}

.inline-world {
  display: inline-block;
  width: clamp(64px, 8vw, 112px);
  height: clamp(30px, 3.6vw, 46px);
  margin: 0 8px;
  border: 2px solid rgba(73, 48, 63, 0.14);
  border-radius: 999px;
  vertical-align: middle;
  background:
    radial-gradient(circle at 30% 45%, #ffffff 0 7px, transparent 8px),
    radial-gradient(circle at 68% 42%, rgba(255, 255, 255, 0.9) 0 5px, transparent 6px),
    linear-gradient(135deg, #ff9bc8, #88d8ff 58%, #ffd978);
  background-size: auto;
  box-shadow: 5px 5px 0 rgba(85, 184, 255, 0.12);
}

.hero-copy p,
.section-copy p,
.trend-copy p,
.action-footer p {
  max-width: 680px;
  margin: 22px 0 0;
  color: var(--muted);
  font-size: clamp(1rem, 1.35vw, 1.16rem);
  line-height: 1.75;
  font-weight: 700;
}

.hero-controls {
  display: grid;
  grid-template-columns: minmax(150px, 180px) minmax(200px, 250px) auto;
  gap: 12px;
  align-items: end;
  max-width: 720px;
  margin-top: 34px;
  padding: 14px;
  border: 2px dashed rgba(255, 127, 183, 0.34);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.62);
}

.control-field {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 7px;
}

.control-field span {
  color: #8a6074;
  font-size: 0.82rem;
  font-weight: 900;
}

.control-select,
.dark-input {
  width: 100%;
  min-height: 44px;
  border: 2px solid rgba(73, 48, 63, 0.12);
  border-radius: 8px;
  color: var(--text);
  background: rgba(255, 255, 255, 0.94);
  outline: none;
  font: inherit;
  font-weight: 800;
}

.control-select {
  padding: 0 14px;
}

.dark-input {
  padding: 0 14px;
}

.search-button {
  min-height: 44px;
  justify-content: center;
}

.hero-visual {
  position: relative;
  min-height: 540px;
}

.map-plate {
  position: absolute;
  inset: 28px 20px 34px 18px;
  border: 3px solid rgba(73, 48, 63, 0.16);
  border-radius: 8px;
  background:
    linear-gradient(90deg, rgba(255, 255, 255, 0.92) 0 16px, transparent 16px 100%),
    repeating-linear-gradient(-12deg, rgba(255, 255, 255, 0.22) 0 8px, transparent 8px 18px),
    linear-gradient(135deg, #ffe2f0 0%, #dff4ff 48%, #fff2c7 100%);
  background-size: 100% 100%, auto, auto;
  background-position: center;
  filter: saturate(1.1) contrast(1.03);
  box-shadow: 14px 14px 0 rgba(73, 48, 63, 0.12), 0 28px 70px rgba(73, 48, 63, 0.12);
  overflow: hidden;
}

.map-plate::before {
  content: '';
  position: absolute;
  inset: 18px;
  border: 2px dashed rgba(255, 255, 255, 0.82);
  border-radius: 8px;
}

.map-plate::after {
  content: '';
  position: absolute;
  inset: 0;
  background-image: radial-gradient(circle, rgba(73, 48, 63, 0.14) 1px, transparent 1.5px);
  background-size: 16px 16px;
  opacity: 0.32;
}

.poster-ribbon {
  position: absolute;
  top: 0;
  left: 48px;
  z-index: 4;
  padding: 9px 16px;
  border: 2px solid rgba(73, 48, 63, 0.15);
  border-radius: 8px;
  color: #ffffff;
  background: linear-gradient(135deg, #9b86ff, #55b8ff);
  box-shadow: 6px 6px 0 rgba(73, 48, 63, 0.12);
  font-weight: 900;
  transform: rotate(-3deg);
}

.poster-mascot {
  position: absolute;
  right: 76px;
  top: 116px;
  z-index: 3;
  width: 190px;
  height: 228px;
  transform: rotate(4deg);
}

.mascot-face {
  position: absolute;
  left: 38px;
  top: 52px;
  width: 114px;
  height: 124px;
  border: 3px solid rgba(73, 48, 63, 0.18);
  border-radius: 48% 48% 44% 44%;
  background:
    radial-gradient(circle at 38% 48%, #49303f 0 4px, transparent 5px),
    radial-gradient(circle at 62% 48%, #49303f 0 4px, transparent 5px),
    linear-gradient(#ffdbe9, #fff5f9);
  box-shadow: 10px 10px 0 rgba(255, 127, 183, 0.18);
}

.mascot-face::after {
  content: '';
  position: absolute;
  left: 43px;
  top: 74px;
  width: 28px;
  height: 12px;
  border-bottom: 3px solid rgba(73, 48, 63, 0.4);
  border-radius: 50%;
}

.mascot-hair {
  position: absolute;
  top: 22px;
  width: 112px;
  height: 112px;
  border: 3px solid rgba(73, 48, 63, 0.14);
  background: linear-gradient(135deg, #bda7ff, #7ed7ff);
}

.hair-left {
  left: 8px;
  border-radius: 60% 40% 46% 54%;
  transform: rotate(-18deg);
}

.hair-right {
  right: 8px;
  border-radius: 42% 58% 54% 46%;
  transform: rotate(18deg);
}

.poster-lines {
  position: absolute;
  right: 36px;
  bottom: 52px;
  z-index: 2;
  width: 220px;
  height: 120px;
  border-radius: 8px;
  background:
    linear-gradient(#ffffff 0 14px, transparent 14px 24px),
    linear-gradient(90deg, rgba(255, 127, 183, 0.34), rgba(85, 184, 255, 0.3));
  background-size: 100% 24px, auto;
  opacity: 0.86;
}

.hero-stat,
.share-orbit {
  position: absolute;
  z-index: 5;
  border: 2px solid rgba(73, 48, 63, 0.13);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.9);
  backdrop-filter: blur(14px);
  box-shadow: 8px 8px 0 rgba(73, 48, 63, 0.1);
}

.hero-stat {
  display: flex;
  flex-direction: column;
  gap: 7px;
  min-width: 216px;
  padding: 18px 20px;
}

.hero-stat span,
.share-orbit span {
  color: #8a6074;
  font-size: 0.82rem;
  font-weight: 900;
}

.hero-stat strong {
  color: #ff6fac;
  font-size: clamp(1.75rem, 3vw, 2.65rem);
  line-height: 1;
}

.hero-stat.primary {
  top: 74px;
  left: 0;
}

.hero-stat.secondary {
  right: 4px;
  bottom: 18px;
}

.share-orbit {
  left: 42px;
  right: 110px;
  bottom: 118px;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0;
  overflow: hidden;
}

.share-orbit div {
  padding: 18px;
  background: rgba(255, 255, 255, 0.68);
}

.share-orbit div + div {
  border-left: 2px dashed rgba(73, 48, 63, 0.12);
}

.share-orbit strong {
  display: block;
  margin-top: 5px;
  color: #46a7c5;
  font-size: 1.5rem;
}

.update-flow-panel,
.trend-section,
.remark-panel,
.detail-section,
.action-footer {
  margin: 0 auto;
}

.update-flow-panel {
  padding: 24px;
  margin-bottom: 62px;
}

.update-flow-head,
.trend-section,
.remark-period-head,
.detail-toggle,
.action-footer {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 24px;
}

.update-flow-head h2,
.section-copy h2,
.trend-copy h2,
.action-footer h2 {
  margin: 0;
  color: var(--text);
  font-size: clamp(1.8rem, 3vw, 3rem);
  line-height: 1;
  font-weight: 900;
  letter-spacing: 0;
}

.update-flow-head p {
  margin: 8px 0 0;
  color: var(--muted);
  font-weight: 700;
}

.status-chip {
  flex: 0 0 auto;
  padding: 9px 14px;
  border: 2px solid rgba(73, 48, 63, 0.14);
  border-radius: 8px;
  color: #ffffff;
  background: #ff7fb7;
  font-weight: 900;
}

.status-failed,
.status-limited {
  background: #ff7f97;
}

.status-done {
  background: #46c5a5;
}

.update-steps,
.update-result-grid,
.detail-monster-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin-top: 22px;
}

.update-step,
.update-result-grid > div,
.detail-monster-summary > div {
  min-width: 0;
  border: 2px solid rgba(73, 48, 63, 0.1);
  border-radius: 8px;
  padding: 16px;
  background: rgba(255, 255, 255, 0.76);
}

.update-step {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 12px;
}

.step-dot {
  width: 12px;
  height: 12px;
  margin-top: 5px;
  border-radius: 50%;
  background: #b9a8b4;
  box-shadow: 0 0 0 5px rgba(185, 168, 180, 0.16);
}

.step-active .step-dot,
.step-done .step-dot {
  background: #ff7fb7;
  box-shadow: 0 0 0 5px rgba(255, 127, 183, 0.18);
}

.step-failed .step-dot {
  background: #ff7f97;
}

.update-step strong,
.update-result-grid strong,
.detail-monster-summary strong {
  display: block;
  color: var(--text);
  font-weight: 900;
}

.update-step span,
.update-result-grid span,
.detail-monster-summary span,
.detail-monster-summary small {
  color: var(--muted);
  font-weight: 700;
}

.bento-section,
.monster-book-section {
  max-width: 1440px;
  margin: 0 auto;
  padding: clamp(62px, 8vw, 104px) 0;
}

.section-copy {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 28px;
}

.section-copy.compact {
  align-items: flex-start;
  margin-bottom: 22px;
}

.section-copy p {
  margin: 0;
  text-align: right;
}

.bento-grid {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  grid-auto-flow: dense;
  gap: 14px;
}

.bento-card {
  position: relative;
  min-height: 174px;
  overflow: hidden;
  border: 2px solid rgba(73, 48, 63, 0.12);
  border-radius: 8px;
  padding: 22px;
  background:
    linear-gradient(135deg, rgba(255, 255, 255, 0.94), rgba(255, 255, 255, 0.72)),
    linear-gradient(135deg, rgba(255, 127, 183, 0.16), rgba(85, 184, 255, 0.12));
  box-shadow: 8px 8px 0 rgba(73, 48, 63, 0.1);
  transition: transform 0.24s ease, box-shadow 0.24s ease;
}

.bento-card::before {
  content: '';
  position: absolute;
  right: 18px;
  top: 18px;
  width: 64px;
  height: 64px;
  border: 2px dashed rgba(73, 48, 63, 0.12);
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.56);
}

.bento-card:hover {
  transform: translate(-3px, -3px);
  box-shadow: 12px 12px 0 rgba(73, 48, 63, 0.12);
}

.bento-card.span-5,
.bento-card.span-4 {
  grid-column: span 4;
}

.bento-card.span-3 {
  grid-column: span 3;
}

.bento-card > span {
  position: relative;
  z-index: 1;
  display: block;
  color: #8a6074;
  font-size: 0.86rem;
  font-weight: 900;
}

.bento-card strong {
  position: relative;
  z-index: 1;
  display: block;
  margin-top: 16px;
  color: var(--text);
  font-size: clamp(2rem, 3.6vw, 3.6rem);
  line-height: 0.95;
  font-weight: 900;
}

.bento-card p {
  position: relative;
  z-index: 1;
  margin: 18px 0 0;
  color: var(--muted);
  font-weight: 800;
}

.accent-gold strong { color: #d99a20; }
.accent-jade strong { color: #219f83; }
.accent-hydro strong { color: #238bd2; }
.accent-violet strong { color: #7460dc; }
.accent-coral strong { color: #ec637d; }
.accent-pink strong { color: #ff5fa8; }
.accent-paper strong { color: #49303f; }

.tier-marquee {
  max-width: 1440px;
  margin: 0 auto 20px;
  overflow: hidden;
  border-block: 2px dashed rgba(255, 127, 183, 0.26);
  color: #8a6074;
  background: rgba(255, 255, 255, 0.54);
}

.marquee-track {
  display: flex;
  width: max-content;
  animation: tierMarquee 24s linear infinite;
}

.marquee-track span {
  padding: 12px 26px;
  white-space: nowrap;
  font-weight: 900;
}

@keyframes tierMarquee {
  from { transform: translateX(0); }
  to { transform: translateX(-50%); }
}

.monster-accordion {
  display: flex;
  min-height: 390px;
  gap: 14px;
  max-width: 1440px;
  margin: 0 auto;
}

.monster-tier-card {
  position: relative;
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
  overflow-wrap: anywhere;
  border: 2px solid rgba(73, 48, 63, 0.12);
  border-radius: 8px;
  padding: 24px;
  text-align: left;
  color: var(--text);
  background:
    linear-gradient(160deg, rgba(255, 255, 255, 0.95), rgba(255, 245, 252, 0.76)),
    linear-gradient(135deg, rgba(255, 127, 183, 0.22), rgba(85, 184, 255, 0.1));
  box-shadow: 8px 8px 0 rgba(73, 48, 63, 0.1);
  cursor: pointer;
  transition: flex 0.45s ease, transform 0.24s ease, box-shadow 0.24s ease, background 0.24s ease;
}

.monster-tier-card::before {
  content: '';
  position: absolute;
  inset: 12px;
  border: 2px dashed rgba(255, 127, 183, 0.22);
  border-radius: 8px;
  pointer-events: none;
}

.monster-tier-card::after {
  content: '';
  position: absolute;
  right: -24px;
  top: -18px;
  width: 120px;
  height: 120px;
  border: 2px solid rgba(73, 48, 63, 0.09);
  border-radius: 50%;
  background: radial-gradient(circle, rgba(255, 184, 75, 0.28), rgba(255, 127, 183, 0.08));
}

.monster-tier-card.active {
  flex: 1.9 1 0;
  background:
    linear-gradient(160deg, rgba(255, 255, 255, 0.96), rgba(255, 240, 248, 0.86)),
    linear-gradient(135deg, rgba(255, 127, 183, 0.3), rgba(85, 184, 255, 0.18));
  box-shadow: 12px 12px 0 rgba(73, 48, 63, 0.12);
}

.monster-tier-card:hover {
  transform: translate(-3px, -3px);
}

.tier-kind {
  position: relative;
  z-index: 1;
  display: inline-flex;
  padding: 7px 10px;
  border: 2px solid rgba(73, 48, 63, 0.1);
  border-radius: 8px;
  color: #ffffff;
  background: #ff7fb7;
  font-weight: 900;
}

.monster-tier-card strong {
  position: relative;
  z-index: 1;
  display: block;
  margin-top: 34px;
  color: #49303f;
  font-size: clamp(3.2rem, 6vw, 6.4rem);
  line-height: 0.86;
  font-weight: 900;
}

.tier-unit {
  position: relative;
  z-index: 1;
  display: block;
  margin-top: 14px;
  color: #8a6074;
  font-weight: 900;
}

.monster-tier-card p {
  position: relative;
  z-index: 1;
  max-width: 420px;
  margin: 28px 0 0;
  color: var(--muted);
  font-weight: 800;
  line-height: 1.65;
  opacity: 0;
  transform: translateY(8px);
  transition: opacity 0.3s ease, transform 0.3s ease;
}

.monster-tier-card.active p {
  opacity: 1;
  transform: translateY(0);
}

.tier-bottom {
  position: absolute;
  left: 24px;
  right: 24px;
  bottom: 24px;
  z-index: 1;
  display: flex;
  justify-content: space-between;
  gap: 12px;
  color: #238bd2;
  font-weight: 900;
}

.tier-bottom span {
  min-width: 0;
}

.trend-section {
  align-items: stretch;
  margin-bottom: 76px;
  padding: 26px;
}

.trend-copy {
  flex: 0 0 320px;
  padding: 8px 8px 8px 0;
}

.trend-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 24px;
}

.trend-pills span {
  padding: 8px 11px;
  border: 2px solid rgba(73, 48, 63, 0.1);
  border-radius: 8px;
  color: #8a6074;
  background: rgba(255, 255, 255, 0.82);
  font-weight: 900;
}

.trend-chart {
  flex: 1 1 auto;
  min-width: 0;
  min-height: 390px;
  border: 2px dashed rgba(255, 127, 183, 0.24);
  border-radius: 8px;
  background:
    linear-gradient(90deg, rgba(255, 127, 183, 0.08) 1px, transparent 1px),
    linear-gradient(rgba(85, 184, 255, 0.08) 1px, transparent 1px),
    rgba(255, 255, 255, 0.72);
  background-size: 28px 28px;
}

.remark-panel {
  padding: 28px;
  margin-bottom: 76px;
}

.remark-period-tabs {
  display: flex;
  gap: 10px;
  overflow-x: auto;
  padding-bottom: 8px;
}

.remark-period-tab {
  flex: 0 0 auto;
  min-width: 130px;
  border: 2px solid rgba(73, 48, 63, 0.1);
  border-radius: 8px;
  padding: 13px 14px;
  color: var(--text);
  background: rgba(255, 255, 255, 0.78);
  box-shadow: 4px 4px 0 rgba(85, 184, 255, 0.12);
  text-align: left;
  cursor: pointer;
}

.remark-period-tab.active {
  color: #ffffff;
  background: linear-gradient(135deg, #ff7fb7, #9b86ff);
}

.remark-period-tab span,
.remark-period-tab strong {
  display: block;
  font-weight: 900;
}

.remark-period-card {
  margin-top: 18px;
  border: 2px solid rgba(73, 48, 63, 0.1);
  border-radius: 8px;
  padding: 22px;
  background: rgba(255, 255, 255, 0.78);
}

.remark-period-head {
  color: var(--text);
  font-weight: 900;
}

.remark-period-head span {
  color: #8a6074;
}

.remark-block {
  margin-top: 20px;
}

.remark-block h3 {
  margin: 0 0 12px;
  color: var(--text);
  font-size: 1.05rem;
}

.remark-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 12px;
}

.remark-item {
  border: 2px solid rgba(73, 48, 63, 0.1);
  border-radius: 8px;
  padding: 14px;
  background: rgba(255, 255, 255, 0.78);
}

.remark-item span,
.remark-item small {
  display: block;
  color: #8a6074;
  font-weight: 800;
}

.remark-item strong {
  display: block;
  margin: 8px 0;
  color: #ff5fa8;
  font-size: 1.35rem;
  font-weight: 900;
}

.detail-section {
  overflow: hidden;
  margin-bottom: 76px;
}

.detail-toggle {
  width: 100%;
  border: 0;
  padding: 24px 28px;
  color: var(--text);
  background: rgba(255, 255, 255, 0.7);
  cursor: pointer;
  font: inherit;
  text-align: left;
}

.detail-toggle strong {
  display: block;
  color: var(--text);
  font-size: 1.35rem;
  font-weight: 900;
}

.detail-toggle small,
.detail-toggle > span:last-child {
  color: #8a6074;
  font-weight: 900;
}

.detail-body {
  padding: 0 28px 28px;
}

.detail-toolbar {
  display: grid;
  grid-template-columns: minmax(260px, 1fr) minmax(160px, 220px) minmax(160px, 220px) auto;
  gap: 12px;
  align-items: center;
  margin-bottom: 18px;
}

.detail-monster-summary {
  margin: 0 0 18px;
}

.panel-empty {
  max-width: 1440px;
  margin: 0 auto;
  border: 2px dashed rgba(255, 127, 183, 0.3);
  border-radius: 8px;
  padding: 36px 24px;
  color: var(--muted);
  text-align: center;
  background: rgba(255, 255, 255, 0.76);
  font-weight: 800;
}

.monster-book-empty {
  display: grid;
  gap: 8px;
}

.monster-book-empty strong {
  color: var(--text);
  font-size: 1.05rem;
  font-weight: 900;
}

.monster-book-empty span {
  color: var(--muted);
}

.morale-table :deep(.ant-table) {
  color: var(--text) !important;
  background: transparent !important;
}

.morale-table :deep(.ant-table-container),
.morale-table :deep(table) {
  border-color: rgba(73, 48, 63, 0.12) !important;
  background: rgba(255, 255, 255, 0.84) !important;
}

.morale-table :deep(.ant-table-thead > tr > th) {
  color: var(--text) !important;
  background: rgba(255, 226, 239, 0.9) !important;
  font-weight: 900 !important;
}

.morale-table :deep(.ant-table-tbody > tr > td) {
  color: var(--text) !important;
  border-color: rgba(73, 48, 63, 0.1) !important;
}

.morale-table :deep(.ant-table-tbody > tr:hover > td) {
  background: rgba(255, 245, 250, 0.96) !important;
}

.index-cell,
.time-cell,
.muted-cell {
  color: #8a6074;
  font-weight: 800;
}

.income-num {
  color: #ff5fa8;
  font-weight: 900;
}

.mobile-view {
  display: none !important;
}

.mobile-card-list {
  display: grid;
  gap: 12px;
}

.mobile-card {
  display: grid;
  gap: 10px;
  border: 2px solid rgba(73, 48, 63, 0.1);
  border-radius: 8px;
  padding: 16px;
  background: rgba(255, 255, 255, 0.82);
  box-shadow: 5px 5px 0 rgba(73, 48, 63, 0.08);
}

.mobile-card div {
  display: flex;
  justify-content: space-between;
  gap: 12px;
}

.mobile-card span {
  color: #8a6074;
  font-weight: 800;
}

.mobile-card strong {
  color: var(--text);
  text-align: right;
  font-weight: 900;
}

.action-footer {
  padding: 30px;
}

.footer-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 12px;
}

.detail-collapse-enter-active,
.detail-collapse-leave-active {
  transition: opacity 0.25s ease, transform 0.25s ease;
}

.detail-collapse-enter-from,
.detail-collapse-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}

.detail-collapse-enter-to,
.detail-collapse-leave-from {
  opacity: 1;
  transform: translateY(0);
}

@media (prefers-reduced-motion: reduce) {
  .marquee-track {
    animation: none;
  }

  .solid-button,
  .ghost-button,
  .bento-card,
  .monster-tier-card {
    transition: none;
  }
}

@media (max-width: 1120px) {
  .dashboard-nav {
    grid-template-columns: 1fr;
  }

  .nav-actions {
    display: grid;
    grid-template-columns: 1fr 1fr;
  }

  .nav-actions .ghost-button,
  .nav-actions .solid-button,
  .nav-back {
    justify-content: center;
  }

  .hero-section {
    grid-template-columns: 1fr;
    padding-top: 64px;
  }

  .hero-visual {
    min-height: 520px;
  }

  .hero-controls {
    grid-template-columns: 1fr;
  }

  .section-copy,
  .trend-section,
  .action-footer {
    flex-direction: column;
    align-items: flex-start;
  }

  .section-copy p {
    text-align: left;
  }

  .trend-copy {
    flex-basis: auto;
  }

  .bento-grid {
    grid-template-columns: 1fr;
  }

  .bento-card.span-5,
  .bento-card.span-4,
  .bento-card.span-3 {
    grid-column: span 1;
  }

  .monster-accordion {
    flex-direction: column;
    min-height: auto;
  }

  .monster-tier-card,
  .monster-tier-card.active {
    flex: 1 1 auto;
    min-height: 280px;
  }

  .tier-bottom {
    position: relative;
    left: auto;
    right: auto;
    bottom: auto;
    margin-top: 26px;
    flex-wrap: wrap;
  }

  .monster-tier-card p {
    opacity: 1;
    transform: none;
  }

  .update-steps,
  .update-result-grid,
  .detail-monster-summary {
    grid-template-columns: 1fr;
  }

  .detail-toolbar {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .morale-dashboard {
    padding: 14px 12px 38px;
  }

  .dashboard-nav {
    position: relative;
    top: 0;
  }

  .hero-copy h1 {
    font-size: clamp(2.55rem, 13vw, 4rem);
  }

  .inline-world {
    width: 86px;
    height: 34px;
  }

  .hero-visual {
    min-height: 480px;
  }

  .map-plate {
    inset: 26px 10px 26px;
  }

  .poster-ribbon {
    left: 24px;
  }

  .poster-mascot {
    right: 34px;
    top: 104px;
    transform: scale(0.82) rotate(4deg);
    transform-origin: top right;
  }

  .poster-lines {
    right: 24px;
    width: 160px;
  }

  .monster-tier-card strong {
    font-size: clamp(2.8rem, 16vw, 5rem);
  }

  .monster-tier-card::after {
    right: 8px;
    top: 8px;
    width: 82px;
    height: 82px;
  }

  .hero-stat.primary {
    left: 0;
    top: 68px;
  }

  .hero-stat.secondary {
    right: 0;
  }

  .share-orbit {
    left: 0;
    right: 0;
    bottom: 108px;
    grid-template-columns: 1fr;
  }

  .share-orbit div + div {
    border-left: 0;
    border-top: 2px dashed rgba(73, 48, 63, 0.12);
  }

  .desktop-view {
    display: none !important;
  }

  .mobile-view {
    display: block !important;
  }

  .update-flow-panel,
  .trend-section,
  .remark-panel,
  .detail-body,
  .action-footer {
    padding: 18px;
  }

  .detail-toggle {
    flex-direction: column;
    padding: 20px;
  }

  .trend-chart {
    width: 100%;
    min-height: 320px;
  }

  .footer-actions {
    width: 100%;
    justify-content: stretch;
  }

  .footer-actions .solid-button,
  .footer-actions .ghost-button {
    flex: 1;
    justify-content: center;
  }
}
/* One-screen ledger report */
.mora-report-page {
  min-height: 100vh;
  padding: 24px;
  color: #203146;
  font-family: 'Outfit', 'PingFang SC', 'Microsoft YaHei', sans-serif;
  background:
    radial-gradient(circle at 20% 10%, rgba(255, 255, 255, 0.55), transparent 32%),
    linear-gradient(135deg, #d7e5ee, #c8d7e2 55%, #e5edf1);
}

.ledger-card {
  position: relative;
  max-width: 980px;
  margin: 0 auto;
  padding: 34px 46px 30px;
  overflow: hidden;
  border: 2px solid rgba(76, 101, 124, 0.38);
  border-radius: 6px;
  background:
    linear-gradient(90deg, rgba(77, 106, 130, 0.055) 1px, transparent 1px),
    linear-gradient(rgba(77, 106, 130, 0.055) 1px, transparent 1px),
    radial-gradient(circle at 50% 48%, rgba(255, 255, 255, 0.5), transparent 35%),
    linear-gradient(135deg, rgba(240, 247, 250, 0.94), rgba(212, 227, 236, 0.94));
  background-size: 22px 22px, 22px 22px, auto, auto;
  box-shadow: 0 24px 60px rgba(44, 66, 88, 0.22);
}

.ledger-card::before,
.ledger-card::after {
  content: '';
  position: absolute;
  pointer-events: none;
  z-index: 0;
}

.ledger-card::before {
  inset: 14px;
  border: 2px solid rgba(75, 103, 126, 0.22);
  border-radius: 4px;
}

.ledger-card::after {
  inset: 24px;
  opacity: 0.28;
  background:
    repeating-linear-gradient(45deg, transparent 0 12px, rgba(74, 101, 125, 0.18) 12px 14px, transparent 14px 26px),
    repeating-linear-gradient(-45deg, transparent 0 12px, rgba(74, 101, 125, 0.14) 12px 14px, transparent 14px 26px);
  mask:
    linear-gradient(#000 0 0) top / 100% 10px no-repeat,
    linear-gradient(#000 0 0) bottom / 100% 10px no-repeat,
    linear-gradient(#000 0 0) left / 10px 100% no-repeat,
    linear-gradient(#000 0 0) right / 10px 100% no-repeat;
}

.ledger-frame {
  position: absolute;
  inset: 0;
  pointer-events: none;
  z-index: 0;
  background:
    radial-gradient(circle at 50% 70%, rgba(73, 102, 128, 0.1), transparent 18%),
    radial-gradient(circle at 50% 70%, transparent 0 13%, rgba(73, 102, 128, 0.08) 13.2% 13.8%, transparent 14%);
}

.ledger-header,
.ledger-tools,
.summary-columns,
.analysis-row,
.ledger-footer,
.ledger-detail {
  position: relative;
  z-index: 1;
}

.ledger-header {
  display: grid;
  grid-template-columns: auto 1fr auto;
  gap: 22px;
  align-items: start;
  padding-bottom: 18px;
  border-bottom: 2px solid rgba(76, 101, 124, 0.24);
}

.ledger-title span {
  display: block;
  color: #26394f;
  font-size: clamp(1.4rem, 2.7vw, 2.05rem);
  font-weight: 900;
  letter-spacing: 0;
}

.ledger-title h1 {
  margin: 8px 0 0;
  color: #22354a;
  font-size: clamp(2rem, 4.5vw, 3.4rem);
  line-height: 0.95;
  font-weight: 900;
  letter-spacing: 0;
}

.ledger-brand {
  min-width: 150px;
  color: rgba(255, 255, 255, 0.72);
  text-align: right;
  text-shadow: 0 2px 0 rgba(63, 91, 116, 0.38);
}

.ledger-brand strong {
  display: block;
  font-size: clamp(2.1rem, 4vw, 3.7rem);
  line-height: 0.9;
  font-weight: 900;
}

.ledger-brand span {
  display: block;
  margin-top: 8px;
  color: rgba(32, 49, 70, 0.5);
  font-weight: 900;
}

.ledger-tools {
  display: grid;
  grid-template-columns: minmax(150px, 190px) minmax(170px, 220px) auto auto;
  gap: 12px;
  align-items: end;
  margin-top: 18px;
}

.ledger-tools label,
.detail-toolbar label {
  display: grid;
  gap: 6px;
}

.ledger-tools label span {
  color: rgba(32, 49, 70, 0.7);
  font-size: 0.82rem;
  font-weight: 900;
}

.ledger-select,
.ledger-input {
  width: 100%;
  min-height: 42px;
  border: 2px solid rgba(76, 101, 124, 0.2);
  border-radius: 7px;
  padding: 0 12px;
  color: #203146;
  background: rgba(238, 247, 251, 0.78);
  box-shadow: inset 0 1px 6px rgba(76, 101, 124, 0.08);
  font: inherit;
  font-weight: 900;
  outline: none;
}

.ledger-button,
.ledger-icon-button {
  display: inline-flex;
  min-height: 42px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: 2px solid rgba(76, 101, 124, 0.2);
  border-radius: 7px;
  padding: 0 14px;
  color: #203146;
  background: rgba(238, 247, 251, 0.78);
  font: inherit;
  font-weight: 900;
  cursor: pointer;
}

.ledger-button.primary {
  color: #ffffff;
  border-color: rgba(73, 97, 120, 0.18);
  background: linear-gradient(135deg, #6b83aa, #4e7195);
  text-shadow: 0 1px 0 rgba(0, 0, 0, 0.2);
}

.ledger-button:disabled,
.ledger-icon-button:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.update-strip {
  display: flex;
  gap: 12px;
  align-items: center;
  margin-top: 14px;
  padding: 10px 12px;
  border: 1px solid rgba(76, 101, 124, 0.18);
  border-radius: 7px;
  color: rgba(32, 49, 70, 0.74);
  background: rgba(255, 255, 255, 0.34);
}

.update-strip strong {
  color: #24384d;
}

.summary-columns {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 34px;
  margin-top: 24px;
}

.summary-block h2 {
  margin: 0 0 16px;
  color: #203146;
  font-size: clamp(1.55rem, 3vw, 2.25rem);
  line-height: 1;
  font-weight: 900;
}

.reward-row {
  display: grid;
  grid-template-columns: 64px 1fr;
  gap: 10px;
  align-items: center;
  margin-bottom: 10px;
}

.reward-icon {
  position: relative;
  width: 58px;
  height: 58px;
  border: 3px solid rgba(93, 122, 146, 0.22);
  border-radius: 50%;
  background: rgba(238, 247, 251, 0.8);
  box-shadow: inset 0 0 0 7px rgba(111, 137, 159, 0.16);
}

.reward-icon::before,
.reward-icon::after {
  content: '';
  position: absolute;
  inset: 15px;
  border-radius: 50%;
}

.icon-mora::before {
  background: radial-gradient(circle at 35% 30%, #fff7b8, #d5a83f 58%, #8c6b22);
}

.icon-star::before {
  background: conic-gradient(from 45deg, #effaff, #93b7e8, #f7d9ff, #fff8d2, #effaff);
  clip-path: polygon(50% 0, 62% 34%, 100% 50%, 62% 66%, 50% 100%, 38% 66%, 0 50%, 38% 34%);
}

.icon-note::before {
  border-radius: 8px;
  background: linear-gradient(135deg, #b8d3e4, #ffffff);
  box-shadow: inset 0 -8px 0 rgba(80, 119, 151, 0.18);
}

.icon-kill::before {
  background: linear-gradient(135deg, #7b69b6, #d8d2ff);
  clip-path: polygon(50% 0, 64% 36%, 100% 36%, 70% 58%, 82% 100%, 50% 74%, 18% 100%, 30% 58%, 0 36%, 36% 36%);
}

.icon-elite::before {
  background: radial-gradient(circle at 35% 30%, #fff1c7, #c2a15b 62%, #80662e);
}

.icon-small::before {
  background: linear-gradient(135deg, #67aaa8, #d8fffb);
}

.reward-value {
  min-height: 52px;
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 8px;
  border: 2px solid rgba(76, 101, 124, 0.18);
  border-radius: 7px;
  padding: 8px 12px;
  background: rgba(238, 247, 251, 0.56);
}

.reward-value span {
  flex: 0 0 auto;
  color: #30465e;
  font-size: 1.12rem;
  font-weight: 500;
}

.reward-value strong {
  color: #1e3148;
  font-size: clamp(1.35rem, 2.4vw, 1.85rem);
  line-height: 1;
  font-weight: 900;
  white-space: nowrap;
}

.reward-value small {
  width: 100%;
  margin-left: 0;
  color: rgba(32, 49, 70, 0.56);
  font-weight: 900;
  white-space: nowrap;
}

.analysis-row {
  display: grid;
  grid-template-columns: 360px minmax(260px, 1fr);
  gap: 26px 34px;
  align-items: center;
  margin-top: 18px;
}

.legend-panel {
  display: grid;
  gap: 10px;
}

.legend-row {
  display: grid;
  grid-template-columns: 16px minmax(110px, 1fr) 78px 70px;
  gap: 12px;
  align-items: center;
  color: #203146;
  font-size: clamp(1.05rem, 2vw, 1.5rem);
}

.legend-swatch {
  width: 14px;
  height: 14px;
  border-radius: 2px;
}

.legend-row strong,
.legend-row span,
.legend-row b {
  font-weight: 900;
}

.legend-row span:not(.legend-swatch),
.legend-row b {
  font-style: italic;
  text-align: right;
}

.ledger-footer {
  display: flex;
  justify-content: space-between;
  gap: 18px;
  align-items: center;
  margin-top: 16px;
  padding-top: 12px;
  border-top: 2px solid rgba(76, 101, 124, 0.18);
  color: rgba(32, 49, 70, 0.58);
  font-weight: 900;
}

.ledger-footer > div {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  justify-content: flex-end;
}

.ledger-detail {
  margin-top: 18px;
  padding-top: 18px;
  border-top: 2px solid rgba(76, 101, 124, 0.16);
}

.detail-toolbar {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) minmax(150px, 180px) minmax(150px, 180px) auto;
  gap: 10px;
  margin-bottom: 14px;
}

.panel-empty {
  border: 2px dashed rgba(76, 101, 124, 0.22);
  border-radius: 7px;
  padding: 22px;
  color: rgba(32, 49, 70, 0.58);
  text-align: center;
  background: rgba(238, 247, 251, 0.45);
  font-weight: 900;
}

.mora-report-page .morale-table :deep(.ant-table) {
  color: #203146 !important;
  background: rgba(238, 247, 251, 0.56) !important;
}

.mora-report-page .morale-table :deep(.ant-table-thead > tr > th) {
  color: #203146 !important;
  background: rgba(208, 224, 234, 0.9) !important;
  font-weight: 900 !important;
}

.mora-report-page .morale-table :deep(.ant-table-tbody > tr > td) {
  color: #203146 !important;
  border-color: rgba(76, 101, 124, 0.14) !important;
}

.index-cell,
.time-cell,
.muted-cell {
  color: rgba(32, 49, 70, 0.6);
  font-weight: 800;
}

.income-num {
  color: #203146;
  font-weight: 900;
}

@media (max-width: 900px) {
  .mora-report-page {
    padding: 12px;
  }

  .ledger-card {
    padding: 24px 20px;
  }

  .ledger-header {
    grid-template-columns: 1fr;
  }

  .ledger-brand {
    text-align: left;
  }

  .ledger-tools,
  .summary-columns,
  .analysis-row,
  .trend-panel,
  .detail-toolbar {
    grid-template-columns: 1fr;
  }

  .reward-row {
    grid-template-columns: 58px 1fr;
  }

  .reward-icon {
    width: 54px;
    height: 54px;
  }

  .reward-icon::before,
  .reward-icon::after {
    inset: 15px;
  }

  .reward-value {
    flex-wrap: wrap;
  }

  .reward-value small {
    width: 100%;
    margin-left: 0;
  }

  .legend-row {
    grid-template-columns: 14px minmax(100px, 1fr) 70px 58px;
    font-size: 1rem;
  }

  .ledger-footer {
    align-items: flex-start;
    flex-direction: column;
  }

  .ledger-footer > div,
  .ledger-footer .ledger-button {
    width: 100%;
  }
}

/* 保留原有冷蓝灰配色，以蓝白卡片承载原神主题图标。 */
.mora-report-page {
  --report-ink: #17283b;
  --report-muted: #5d6f82;
  --report-line: rgba(53, 78, 103, 0.24);
  --report-paper: #e8f0f5;
  --report-paper-strong: #f7fbfd;
  --report-blue: #456f98;
  --report-gold: #c89634;
  min-height: 100vh;
  width: 100%;
  max-width: 100%;
  overflow-x: hidden;
  padding: 28px;
  color: var(--report-ink);
  font-family: 'Outfit', 'PingFang SC', 'Microsoft YaHei', sans-serif;
  background:
    radial-gradient(circle at 15% 8%, rgba(255, 255, 255, 0.76), transparent 28%),
    linear-gradient(135deg, #d2e1eb 0%, #ecf4f7 48%, #cad9e4 100%);
}

.report-card {
  position: relative;
  max-width: 1240px;
  margin: 0 auto;
  overflow: hidden;
  border: 1px solid rgba(55, 82, 109, 0.34);
  border-radius: 24px;
  padding: 28px 32px 24px;
  background: linear-gradient(140deg, #f7fbfd, #dae8f0);
  box-shadow: 0 24px 70px rgba(42, 63, 83, 0.14);
}

.report-card::before {
  content: '';
  position: absolute;
  inset: 10px;
  pointer-events: none;
  border: 1px solid rgba(55, 82, 109, 0.18);
  border-radius: 17px;
}

.report-watermark {
  position: absolute;
  right: 20px;
  top: 86px;
  color: rgba(64, 91, 118, 0.045);
  font-size: clamp(7rem, 19vw, 14rem);
  line-height: 0.8;
  font-weight: 900;
  letter-spacing: 0;
  pointer-events: none;
}

.report-header,
.report-toolbar,
.report-status,
.report-grid,
.tier-board,
.report-footer,
.ledger-detail {
  position: relative;
  z-index: 1;
}

.report-header {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 18px;
  align-items: center;
  padding-bottom: 24px;
  border-bottom: 1px solid var(--report-line);
}

.report-back,
.mora-report-page .ledger-button {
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
  font-size: 0.92rem;
  font-weight: 800;
  cursor: pointer;
}

.mora-report-page .ledger-button.primary {
  color: #ffffff;
  border-color: rgba(45, 70, 94, 0.18);
  background: linear-gradient(135deg, #537da6, #315a82);
  box-shadow: 0 8px 18px rgba(49, 90, 130, 0.2);
}

.mora-report-page .ledger-button:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.report-title {
  min-width: 0;
}

.report-title span,
.report-title p,
.report-stamp span,
.report-field span,
.monster-head span,
.monster-head small,
.tier-title small {
  color: var(--report-muted);
  font-weight: 800;
}

.report-title span {
  display: block;
  font-size: 0.94rem;
}

.report-title h1 {
  margin: 3px 0 4px;
  color: var(--report-ink);
  font-size: clamp(1.9rem, 3vw, 2.65rem);
  line-height: 1.3;
  font-weight: 900;
  letter-spacing: 0;
}

.report-title p {
  margin: 0;
  font-size: 0.92rem;
}

.report-stamp {
  justify-self: end;
  min-width: 154px;
  border: 2px solid rgba(188, 141, 53, 0.28);
  border-radius: 8px;
  padding: 12px 14px;
  background: linear-gradient(135deg, rgba(255, 249, 230, 0.92), rgba(239, 228, 198, 0.82));
  text-align: right;
}

.report-stamp strong {
  display: block;
  color: #8c671d;
  font-size: clamp(1.55rem, 2.6vw, 2.2rem);
  line-height: 1;
  font-weight: 900;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.report-stamp span {
  display: block;
  margin-top: 4px;
}

.report-toolbar {
  display: grid;
  /* 为并排的重置和帮助按钮预留空间。 */
  grid-template-columns: minmax(140px, 178px) minmax(150px, 206px) max-content;
  gap: 10px;
  align-items: end;
  margin-top: 14px;
  border: 1px solid rgba(45, 70, 94, 0.16);
  border-radius: 8px;
  padding: 10px 12px;
  background:
    linear-gradient(90deg, rgba(255, 255, 255, 0.62), rgba(220, 234, 242, 0.5)),
    repeating-linear-gradient(90deg, transparent 0 17px, rgba(55, 82, 109, 0.04) 17px 18px);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.82);
}

/* 日查询额外显示刷新口径，宽屏为其分配独立列。 */
.report-toolbar-daily {
  grid-template-columns: minmax(140px, 178px) minmax(150px, 206px) minmax(130px, 160px) max-content;
}

/* 角色选择独占整行，避免占用日期工具栏的单个窄列。 */
.report-toolbar > .mys-role-selector {
  grid-column: 1 / -1;
  width: 100%;
  min-width: 0;
  margin-bottom: 6px;
}

/* 将历史归档无法拆分的原因展示在筛选工具栏下方。 */
.query-error {
  margin-top: 10px;
  color: #a62f2f;
  font-weight: 600;
}

/* 将操作按钮组成一组，窄屏下仍保持相邻。 */
.report-toolbar-actions {
  display: flex;
  gap: 10px;
}

/* 两个按钮使用相同宽度，并复用工具栏按钮外观。 */
.report-toolbar-actions .ledger-button {
  flex: 1;
  min-width: 108px;
}

.report-field {
  display: grid;
  gap: 5px;
}

.mora-report-page .ledger-select,
.mora-report-page .ledger-input {
  width: 100%;
  min-height: 38px;
  border: 1px solid rgba(45, 70, 94, 0.22);
  border-radius: 8px;
  padding: 0 11px;
  color: var(--report-ink);
  background: rgba(249, 253, 255, 0.78);
  box-shadow: inset 0 1px 4px rgba(45, 70, 94, 0.06);
  font: inherit;
  font-size: 0.92rem;
  font-weight: 800;
  outline: none;
}

.report-status {
  display: flex;
  gap: 10px;
  align-items: center;
  margin-top: 10px;
  border: 1px solid rgba(188, 141, 53, 0.24);
  border-radius: 8px;
  padding: 9px 11px;
  color: #6a5523;
  background: rgba(255, 249, 230, 0.66);
  font-weight: 800;
}

.report-status strong {
  color: #8c671d;
}

.report-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.45fr) minmax(310px, 1fr);
  gap: 16px;
  margin-top: 14px;
}

.income-panel,
.monster-panel,
.tier-card {
  border: 1px solid var(--report-line);
  border-radius: 8px;
  background: rgba(249, 253, 255, 0.68);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.76);
}

.income-panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  padding: 14px;
}

.main-income {
  display: grid;
  align-content: center;
  min-height: 210px;
  min-width: 0;
  overflow: visible;
  border-radius: 8px;
  padding: 18px;
  color: #ffffff;
  background:
    linear-gradient(90deg, rgba(18, 24, 26, 0.66), rgba(18, 24, 26, 0.12) 78%),
    url('@/assets/hu-tao-morale-card.png') center 65% / cover no-repeat;
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.1);
  text-align: center;
}

.main-income span,
.main-income small {
  display: block;
  color: rgba(255, 255, 255, 0.9);
  font-weight: 800;
  text-shadow: 0 2px 10px rgba(2, 10, 20, 0.72);
}

.main-income strong {
  display: block;
  margin: 18px 0 12px;
  max-width: 100%;
  overflow: visible;
  font-size: 3.35rem;
  line-height: 0.9;
  font-weight: 900;
  letter-spacing: 0;
  text-shadow: 0 3px 16px rgba(2, 10, 20, 0.82);
  white-space: nowrap;
}

.main-income-amount {
  font-variant-numeric: tabular-nums;
}

.main-income-amount.amount-long {
  font-size: 2.65rem;
}

.main-income-amount.amount-dense {
  font-size: 2.15rem;
}

.main-income-amount.amount-micro {
  font-size: 1.85rem;
}

.monster-panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  align-items: center;
  padding: 14px;
  background:
    linear-gradient(145deg, rgba(255, 255, 255, 0.76), rgba(221, 235, 242, 0.54)),
    rgba(249, 253, 255, 0.68);
}

.monster-head {
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 4px 12px;
  align-items: baseline;
}

.monster-head-title {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
}

.monster-head-title :deep(svg) {
  width: 1.05rem;
  height: 1.05rem;
  color: #527fa5;
}

.monster-head strong {
  min-width: 0;
  overflow: hidden;
  color: var(--report-ink);
  font-size: clamp(1.55rem, 3vw, 2.15rem);
  line-height: 1;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.monster-head small {
  grid-column: 1 / -1;
}

.group-list {
  display: grid;
  gap: 10px;
}

.group-row {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 5px 10px;
  align-items: center;
}

.group-row > div {
  min-width: 0;
}

.group-row strong,
.group-row span,
.group-row b {
  display: block;
}

.group-row strong {
  color: var(--report-ink);
  font-size: 1rem;
  font-weight: 900;
}

.group-row span {
  overflow: hidden;
  color: var(--report-muted);
  font-size: 0.78rem;
  font-weight: 800;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.group-row b {
  color: var(--report-ink);
  font-weight: 900;
}

.group-row > i {
  grid-column: 1 / -1;
  display: block;
  height: 9px;
  overflow: hidden;
  border-radius: 99px;
  background: rgba(45, 70, 94, 0.12);
}

.group-row > i em,
.tier-track em {
  display: block;
  height: 100%;
  border-radius: inherit;
}

.tier-board {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 10px;
  margin-top: 12px;
}

.tier-card {
  display: grid;
  position: relative;
  gap: 10px;
  align-content: space-between;
  min-width: 0;
  min-height: 116px;
  overflow: hidden;
  padding: 15px 12px 12px;
  background: linear-gradient(160deg, rgba(255, 255, 255, 0.78), rgba(224, 237, 244, 0.58));
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.84), 0 5px 14px rgba(45, 70, 94, 0.05);
}

.tier-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 2px;
  opacity: 0.6;
  background: var(--tier-accent, #527fa5);
}

.tier-card-elite {
  /* 用帮助光标提示精英卡片支持悬浮查看分档数量。 */
  cursor: help;
  outline: none;
}

.tier-card-elite:focus-visible {
  border-color: rgba(188, 141, 53, 0.7);
  box-shadow: 0 0 0 3px rgba(188, 141, 53, 0.18), 0 5px 14px rgba(45, 70, 94, 0.05);
}

.elite-breakdown-list {
  display: grid;
  min-width: 168px;
}

.elite-breakdown-list > div {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 24px;
  align-items: center;
  min-height: 32px;
  border-bottom: 1px solid rgba(45, 70, 94, 0.12);
  font-variant-numeric: tabular-nums;
}

.elite-breakdown-list > div:last-child {
  border-bottom: 0;
}

.elite-breakdown-list span {
  color: #5f7080;
  font-weight: 800;
}

.elite-breakdown-list strong {
  color: #8c671d;
  font-weight: 900;
}

.tier-title {
  display: grid;
  grid-template-columns: 14px minmax(0, 1fr);
  gap: 4px 8px;
  align-items: center;
}

.legend-swatch {
  width: 12px;
  height: 12px;
  border-radius: 3px;
}

.tier-title strong {
  overflow: hidden;
  color: var(--report-ink);
  font-size: 1rem;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tier-title small {
  grid-column: 2;
  font-size: 0.75rem;
}

.tier-numbers {
  display: grid;
  gap: 3px;
}

.tier-numbers b {
  overflow: hidden;
  color: var(--report-ink);
  font-size: 1.35rem;
  line-height: 1;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tier-numbers span,
.tier-numbers em {
  overflow: hidden;
  color: var(--report-muted);
  font-size: 0.8rem;
  font-style: normal;
  font-weight: 800;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tier-track {
  display: block;
  height: 8px;
  overflow: hidden;
  border-radius: 99px;
  background: rgba(45, 70, 94, 0.12);
}

.report-footer {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 2px solid var(--report-line);
  color: var(--report-muted);
  font-weight: 800;
}

.report-footer > div {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: flex-end;
}

.ledger-detail {
  margin-top: 14px;
  padding-top: 14px;
  border-top: 2px solid var(--report-line);
}

.detail-toolbar {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) minmax(140px, 180px) minmax(140px, 180px) auto;
  gap: 8px;
  margin-bottom: 12px;
}

.detail-total-bar {
  display: flex;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 12px;
  padding: 10px 12px;
  border: 1px solid rgba(45, 70, 94, 0.16);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.58);
  color: var(--report-ink);
}

.detail-total-bar span,
.detail-total-bar small {
  color: var(--report-muted);
  font-weight: 800;
}

.detail-total-bar strong {
  font-size: 1.12rem;
  font-weight: 900;
}

.panel-empty {
  border: 1px dashed rgba(45, 70, 94, 0.28);
  border-radius: 8px;
  padding: 20px;
  color: var(--report-muted);
  text-align: center;
  background: rgba(255, 255, 255, 0.52);
  font-weight: 800;
}

:global(.week-trend-dialog .ant-modal-content) {
  overflow: hidden;
  border: 1px solid rgba(53, 78, 103, 0.24);
  border-radius: 8px;
  background: linear-gradient(145deg, rgba(249, 253, 255, 0.98), rgba(225, 237, 244, 0.98));
  box-shadow: 0 24px 64px rgba(23, 40, 59, 0.28);
}

:global(.week-trend-dialog .ant-modal-header) {
  margin: 0;
  border-bottom: 1px solid rgba(53, 78, 103, 0.18);
  padding-bottom: 14px;
  background: transparent;
}

:global(.week-trend-dialog .ant-modal-title) {
  color: #17283b;
  font-size: 1.2rem;
  font-weight: 900;
}

.week-trend-content {
  --report-ink: #17283b;
  --report-muted: #5d6f82;
  display: grid;
  gap: 14px;
  padding-top: 4px;
  color: var(--report-ink);
  font-family: 'Outfit', 'PingFang SC', 'Microsoft YaHei', sans-serif;
}

.week-trend-summary {
  display: grid;
  grid-template-columns: 1.35fr 1fr 1fr;
  border: 1px solid rgba(53, 78, 103, 0.16);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.56);
}

.week-trend-summary > div {
  min-width: 0;
  padding: 11px 13px;
  border-right: 1px solid rgba(53, 78, 103, 0.14);
}

.week-trend-summary > div:last-child {
  border-right: 0;
}

.week-trend-summary span,
.week-trend-summary strong {
  display: block;
}

.week-trend-summary span {
  color: var(--report-muted);
  font-size: 0.78rem;
  font-weight: 800;
}

.week-trend-summary strong {
  margin-top: 4px;
  overflow: hidden;
  color: var(--report-ink);
  font-size: 1.18rem;
  line-height: 1.1;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.week-trend-chart-shell {
  position: relative;
  min-height: 360px;
  overflow: hidden;
  border: 1px solid rgba(53, 78, 103, 0.16);
  border-radius: 8px;
  background:
    linear-gradient(rgba(53, 78, 103, 0.04) 1px, transparent 1px),
    linear-gradient(90deg, rgba(53, 78, 103, 0.04) 1px, transparent 1px),
    rgba(255, 255, 255, 0.52);
  background-size: 18px 18px, 18px 18px, auto;
}

.week-trend-chart {
  width: 100%;
  height: 360px;
}

.week-trend-chart-state {
  position: absolute;
  inset: 0;
  display: grid;
  gap: 9px;
  place-content: center;
  justify-items: center;
  padding: 24px;
  color: var(--report-muted);
  background: rgba(239, 247, 250, 0.88);
  text-align: center;
  font-weight: 800;
}

.week-trend-chart-state strong {
  color: var(--report-ink);
  font-size: 1.05rem;
  font-weight: 900;
}

.week-trend-chart-state.error strong {
  color: #9b3f39;
}

.mora-report-page .morale-table {
  overflow-x: auto;
}

.mora-report-page .morale-table :deep(.ant-table) {
  color: var(--report-ink) !important;
  background: rgba(249, 253, 255, 0.74) !important;
}

.mora-report-page .morale-table :deep(.ant-table-thead > tr > th) {
  color: var(--report-ink) !important;
  background: rgba(214, 229, 238, 0.96) !important;
  font-weight: 900 !important;
}

.mora-report-page .morale-table :deep(.ant-table-tbody > tr > td) {
  color: var(--report-ink) !important;
  border-color: rgba(45, 70, 94, 0.14) !important;
}

.mora-report-page .index-cell,
.mora-report-page .time-cell,
.mora-report-page .muted-cell {
  color: var(--report-muted);
  font-weight: 800;
}

.mora-report-page .income-num {
  color: #8c671d;
  font-weight: 900;
}

@media (max-width: 980px) {
  .report-card {
    padding: 18px;
  }

  .report-header,
  .report-toolbar,
  .report-grid,
  .income-panel,
  .monster-panel,
  .detail-toolbar {
    grid-template-columns: 1fr;
  }

  .report-stamp {
    justify-self: stretch;
    text-align: left;
  }

  .tier-board {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .report-footer {
    align-items: stretch;
    flex-direction: column;
  }

  .report-footer > div,
  .report-footer .ledger-button {
    width: 100%;
  }
}

@media (max-width: 620px) {
  .mora-report-page {
    padding: 10px;
  }

  .report-card {
    padding: 12px;
  }

  .report-header {
    grid-template-columns: 1fr auto;
    gap: 10px;
  }

  .report-back {
    justify-self: start;
    min-height: 34px;
  }

  .report-title {
    grid-column: 1 / -1;
    grid-row: 2;
  }

  .report-stamp {
    min-width: 118px;
    padding: 8px 10px;
  }

  .report-stamp strong {
    font-size: 1.32rem;
  }

  .report-title h1 {
    font-size: clamp(1.95rem, 10vw, 2.7rem);
  }

  .report-toolbar {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }

  .report-toolbar-daily {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .mora-report-page .ledger-button,
  .mora-report-page .ledger-select,
  .mora-report-page .ledger-input {
    min-height: 36px;
    font-size: 0.84rem;
  }

  /* 手机端让操作按钮组独占一行，避免挤压筛选项。 */
  .report-toolbar-actions {
    grid-column: 1 / -1;
  }

  .income-panel {
    gap: 10px;
    padding: 10px;
  }

.kpi-card {
    min-height: 74px;
    padding: 8px 9px;
  }

.kpi-card small {
    margin-top: 5px;
  }

  .monster-panel {
    padding: 10px;
  }

  .group-row strong {
    font-size: 0.9rem;
  }

  .group-row b {
    font-size: 0.9rem;
  }

  .tier-board {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }

  .main-income {
    min-height: 134px;
    padding: 14px;
  }

  .main-income strong {
    font-size: 2.65rem;
  }

  .main-income-amount.amount-long {
    font-size: 2.3rem;
  }

  .main-income-amount.amount-dense {
    font-size: 1.92rem;
  }

  .main-income-amount.amount-micro {
    font-size: 1.68rem;
  }

  .tier-card {
    min-height: 106px;
    padding: 10px;
  }

  .tier-title strong {
    font-size: 0.9rem;
  }

  .tier-numbers b {
    font-size: 1.15rem;
  }

  .report-footer {
    gap: 8px;
    padding-top: 10px;
  }

  .week-trend-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .week-trend-summary > div:first-child {
    grid-column: 1 / -1;
    border-right: 0;
    border-bottom: 1px solid rgba(53, 78, 103, 0.14);
  }

  .week-trend-summary > div:nth-child(2) {
    border-right: 1px solid rgba(53, 78, 103, 0.14);
  }

  .week-trend-chart-shell {
    min-height: 300px;
  }

  .week-trend-chart {
    height: 300px;
  }
}

/* 标题徽章使用生成摩拉素材，辅助文案在手机端隐藏以节省空间。 */
.report-emblem { display: flex; align-items: center; gap: 10px; color: #64809b; font-size: 0.75rem; }
.report-emblem .genshin-ledger-icon { --game-icon-size: 66px; }
.report-emblem-caption { max-width: 7em; line-height: 1.8; }
.report-title .report-eyebrow { color: #456f98; font-size: 0.76rem; letter-spacing: 0.18em; margin-bottom: 6px; }
.report-title p { font-size: 0.82rem; font-weight: 500; }
.report-watermark { color: rgba(64, 91, 118, 0.045); }

/* 筛选栏使用柔和底色，让主要操作与次要操作具有清晰层级。 */
.report-toolbar { margin-top: 22px; padding: 14px 16px; border-color: var(--report-line); border-radius: 14px; background: #e2ecf3; box-shadow: none; }
.report-field > span { font-size: 0.76rem; font-weight: 600; }
.mora-report-page .ledger-select, .mora-report-page .ledger-input { background: #f7fbfd; border-color: #c5d5e1; box-shadow: none; font-weight: 600; }
.report-back, .mora-report-page .ledger-button { border-color: #c5d5e1; background: #f7fbfd; color: #45627d; box-shadow: none; font-weight: 600; border-radius: 9px; transition: background 160ms ease, border-color 160ms ease; }
.mora-report-page .ledger-button.primary { background: #456f98; border-color: #456f98; color: #ffffff; box-shadow: 0 4px 12px #315a821a; }
.report-back:hover, .mora-report-page .ledger-button:not(:disabled):hover { background: #dfebf5; border-color: #92afc7; }
.mora-report-page .ledger-button.primary:not(:disabled):hover { background: #315a82; }
.report-back:focus-visible, .mora-report-page .ledger-button:focus-visible, .mora-report-page .ledger-select:focus-visible, .mora-report-page .ledger-input:focus-visible { outline: 2px solid #638db2; outline-offset: 3px; }

/* 胡桃收益卡集中展示总收益，分类明细只保留一组。 */
.report-grid { margin-top: 20px; align-items: stretch; }
.income-panel { padding: 0; border: 0; background: transparent; box-shadow: none; gap: 14px; }
.main-income { border-radius: 16px; padding: 26px; text-align: left; }
.main-income .income-eyebrow { font-size: 0.8rem; letter-spacing: 0.12em; color: #e6f2ff; }
.main-income strong { color: #ffffff; font-size: clamp(2.5rem, 4vw, 3.5rem); }
.main-income small { font-size: 0.78rem; font-weight: 500; }
/* 来源总账采用轻分隔线与细进度条，保持长名称和金额的可读性。 */
.monster-panel { padding: 20px; border-radius: 16px; background: #f7fbfd; gap: 18px; align-content: start; }
.monster-head { grid-template-columns: minmax(0, 1fr); align-items: center; padding-bottom: 14px; border-bottom: 1px solid var(--report-line); }
.monster-head-title { gap: 6px; }
.monster-head-title .genshin-ledger-icon { --game-icon-size: 32px; }
.monster-head-title span { color: var(--report-ink); font-size: 0.85rem; font-weight: 600; }
.monster-head strong { color: #456f98; font-size: 1.6rem; font-weight: 600; }
.monster-head small { font-size: 0.68rem; font-weight: 500; }
.group-list { gap: 15px; }
.group-row strong { font-size: 0.82rem; font-weight: 600; }
.group-row span { margin-top: 3px; font-size: 0.7rem; font-weight: 400; }
.group-row b { font-size: 0.85rem; font-weight: 600; }
.group-row > i { height: 5px; background: #e2eaf1; }

/* 分类物品卡保留精英怪焦点提示与原有弹出明细。 */
.source-section-heading { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-top: 26px; }
.source-section-heading > span { color: var(--report-ink); font-size: 0.95rem; font-weight: 600; }
.source-section-heading > small { color: #7d90a3; font-size: 0.72rem; }
.tier-card { padding: 12px; gap: 10px; border-radius: 13px; background: #f7fbfd; box-shadow: none; transition: border-color 160ms ease, box-shadow 160ms ease; }
.tier-card:hover { border-color: #93aec5; box-shadow: 0 6px 18px rgba(45, 70, 94, 0.09); }
.tier-game-icon { --game-icon-size: 46px; justify-self: start; }
.tier-title { grid-template-columns: 7px minmax(0, 1fr); gap: 5px; }
.tier-title strong { font-size: 0.85rem; font-weight: 600; }
.tier-title small { font-size: 0.64rem; font-weight: 400; }
.tier-title .legend-swatch { width: 5px; height: 5px; border-radius: 50%; }
.tier-numbers b { font-size: 1.25rem; font-weight: 700; }
.tier-numbers span, .tier-numbers em { font-size: 0.7rem; font-weight: 500; }
.report-footer { margin-top: 24px; padding-top: 18px; border-top: 1px solid var(--report-line); }

/* 中等屏幕将分类卡拆成两行，避免六张卡同时挤压数字。 */
@media (max-width: 1100px) {
  .tier-board { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .report-emblem-caption { display: none; }
}
/* 手机端保留图标辨识度，所有操作按钮可换行显示。 */
@media (max-width: 620px) {
  .mora-report-page { padding: 10px; }
  .report-card { padding: 18px; border-radius: 18px; }
  .report-header { grid-template-columns: 1fr auto; padding-bottom: 16px; }
  .report-emblem { grid-column: 2; grid-row: 1; }
  .report-emblem .genshin-ledger-icon { --game-icon-size: 46px; }
  .report-title h1 { font-size: clamp(1.65rem, 8vw, 2.2rem); }
  .report-toolbar { padding: 12px; margin-top: 16px; }
  .report-toolbar-actions .ledger-button { min-width: 0; }
  .main-income { min-height: 180px; padding: 20px; }
  .monster-panel { padding: 14px; }
  .monster-head { grid-template-columns: minmax(0, 1fr); gap: 8px; }
  .monster-head strong { font-size: 1.35rem; }
  .monster-head-title span { font-size: 0.76rem; }
  .tier-board { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .source-section-heading { align-items: flex-start; flex-direction: column; gap: 4px; }
  .report-footer > div { display: flex; flex-wrap: wrap; gap: 8px; }
  .report-footer .ledger-button { flex: 1 1 calc(50% - 8px); width: auto; }
}
/* 极窄手机中日期控件独占一行，保留完整日期和日历入口。 */
@media (max-width: 380px) {
  .report-toolbar, .report-toolbar-daily { grid-template-columns: minmax(0, 1fr); }
  .report-field { min-width: 0; }
}
/* 尊重系统减少动态效果偏好，键盘操作仍保留明确焦点。 */
@media (prefers-reduced-motion: reduce) {
  .report-back, .mora-report-page .ledger-button, .tier-card { transition: none; }
}
</style>

<style>
/* 暗夜模式统一摩拉账本与专属弹窗的深海配色，玻璃卡片沿用原布局。 */
html[data-theme="dark"] :is(.mora-report-page, .week-trend-dialog, .week-trend-content) {
  --report-ink: var(--abgi-text, #e3e9f6);
  --report-muted: var(--abgi-text-secondary, #93a2c3);
  --report-line: var(--abgi-separator, rgba(160, 185, 235, 0.14));
  --report-paper: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  --report-paper-strong: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  --report-blue: var(--abgi-accent-text, #7fb2ff);
  --report-gold: #e5c07b;
  color: var(--abgi-text, #e3e9f6);
  color-scheme: dark;
}
html[data-theme="dark"] .mora-report-page { background: var(--abgi-bg-gradient, #141c30); }
html[data-theme="dark"] .mora-report-page :is(.report-card, .monster-panel, .tier-card, .ledger-detail, .kpi-card) {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52));
  box-shadow: var(--abgi-shadow);
  backdrop-filter: blur(12px);
}
html[data-theme="dark"] .mora-report-page .report-card::before { border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] .mora-report-page .report-watermark { color: rgba(111, 129, 168, 0.10); }
html[data-theme="dark"] .mora-report-page :is(.report-toolbar, .report-stamp, .report-status, .detail-total-bar, .panel-empty) {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  box-shadow: none;
}
html[data-theme="dark"] .mora-report-page .main-income {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background:
    linear-gradient(120deg, rgba(20, 28, 48, 0.88) 0%, rgba(27, 37, 64, 0.68) 55%, rgba(20, 28, 48, 0.84) 100%),
    url('@/assets/hu-tao-morale-card.png') center 65% / cover no-repeat;
  box-shadow: inset 0 0 0 1px var(--abgi-border, rgba(160, 185, 235, 0.22)), var(--abgi-shadow);
}
html[data-theme="dark"] .mora-report-page :is(.report-back, .ledger-button, .ledger-select, .ledger-input) {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  box-shadow: none;
}
html[data-theme="dark"] .mora-report-page .ledger-button.primary { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); box-shadow: none; }
html[data-theme="dark"] .mora-report-page :is(.report-back:hover, .ledger-button:not(:disabled):hover, .ledger-button.primary:not(:disabled):hover) { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); }
html[data-theme="dark"] .mora-report-page :is(.report-back:focus-visible, .ledger-button:focus-visible, .ledger-select:focus-visible, .ledger-input:focus-visible) { outline-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .mora-report-page :is(.report-emblem, .report-title .report-eyebrow, .source-section-heading > small, .selector-line label, .tier-numbers span, .tier-numbers em) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .mora-report-page :is(.report-stamp strong, .report-status strong, .monster-head strong, .monster-head-title svg, .income-num, .main-income strong, .main-income .income-eyebrow) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .mora-report-page :is(.main-income span, .main-income small) { color: var(--abgi-text-secondary, #93a2c3); text-shadow: none; }
html[data-theme="dark"] .mora-report-page .main-income strong { text-shadow: none; }
html[data-theme="dark"] .mora-report-page :is(.group-row > i, .tier-track) { background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); }
html[data-theme="dark"] .mora-report-page .tier-card::before { background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)); }
html[data-theme="dark"] .mora-report-page :is(.tier-card:hover, .tier-card-elite:focus-visible) { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .mora-report-page .query-error { color: #fca5a5; }
/* 表格与角色筛选保留原控件结构，只覆盖其背景、文字和分隔线。 */
html[data-theme="dark"] .mora-report-page .morale-table :is(.ant-table, .ant-table-container, .ant-table-tbody > tr > td),
html[data-theme="dark"] .mora-report-page :is(.ant-select-selector, .ant-input, .ant-input-affix-wrapper, .ant-picker) {
  color: var(--abgi-text, #e3e9f6) !important;
  border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important;
}
html[data-theme="dark"] .mora-report-page .morale-table :is(.ant-table-thead > tr > th, .ant-table-tbody > tr:hover > td, .ant-table-tbody > tr.ant-table-row:hover > td) {
  color: var(--abgi-text, #e3e9f6) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important;
}
html[data-theme="dark"] .mora-report-page :is(.ant-pagination-item, .ant-pagination-prev .ant-pagination-item-link, .ant-pagination-next .ant-pagination-item-link) { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); }
html[data-theme="dark"] .mora-report-page :is(.ant-pagination-item a, .ant-pagination-item-link, .ant-select-selection-item, .ant-select-arrow, .ant-picker-input > input) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .mora-report-page :is(.ant-pagination-total-text, .ant-empty-description, .ant-picker-suffix) { color: var(--abgi-text-secondary, #93a2c3); }
/* 七日趋势弹窗通过独立根类处理挂载到 body 的内容。 */
html[data-theme="dark"] .week-trend-dialog :is(.ant-modal-content, .ant-modal-header) { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); background: var(--abgi-surface-solid, #1b2540); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .week-trend-dialog :is(.ant-modal-title, .ant-modal-close) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .week-trend-dialog :is(.week-trend-summary, .week-trend-chart-shell, .week-trend-chart-state) { color: var(--abgi-text-secondary, #93a2c3); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); box-shadow: none; }
html[data-theme="dark"] .week-trend-dialog .week-trend-summary > div { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .week-trend-dialog .week-trend-chart-state strong { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .week-trend-dialog .week-trend-chart-state.error strong { color: #fca5a5; }
html[data-theme="dark"] .ant-popover:has(.elite-breakdown-list) .ant-popover-inner { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); background: var(--abgi-surface-solid, #1b2540); }
html[data-theme="dark"] .elite-breakdown-list > div { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .elite-breakdown-list span { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .elite-breakdown-list strong { color: var(--abgi-text, #e3e9f6); }

/* 输入控件与主操作使用冷蓝边框和星海蓝强调，弹窗内容仍以实色面板承托。 */
html[data-theme="dark"] .mora-report-page :is(.ledger-select, .ledger-input, .ant-select-selector, .ant-input, .ant-input-affix-wrapper, .ant-picker) { background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important; border-color: var(--abgi-field-border, #3a4f7e) !important; }
html[data-theme="dark"] .mora-report-page .ledger-button.primary { color: var(--abgi-text, #e3e9f6); border-color: var(--abgi-accent, #1668dc); background: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .mora-report-page .ledger-button.primary:not(:disabled):hover { background: var(--abgi-accent, #1668dc); border-color: var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] .mora-report-page :is(.ant-pagination-item-active, .tier-card:hover, .tier-card-elite:focus-visible) { border-color: var(--abgi-accent, #1668dc); }
html[data-theme="dark"] .mora-report-page .ant-pagination-item-active a { color: var(--abgi-accent-text, #7fb2ff); }
html[data-theme="dark"] .mora-report-page :is(.income-num, .main-income strong, .monster-head-title svg) { color: var(--abgi-accent-text, #7fb2ff); }
</style>
