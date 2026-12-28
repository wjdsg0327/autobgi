<template>
  <section class="mora-toolbar" :aria-busy="isLoading">
    <!-- 吸顶标题区把返回入口和常用操作放在首屏可触达的位置。 -->
    <header class="mora-glass-bar toolbar-header">
      <div class="toolbar-heading">
        <button class="mora-btn back-button" type="button" @click="emit('back')">
          <ArrowLeftOutlined aria-hidden="true" />
          <span>返回</span>
        </button>
        <span class="toolbar-icon" aria-hidden="true">
          <GenshinLedgerIcon kind="mora" />
        </span>
        <div class="toolbar-title-group">
          <span class="toolbar-eyebrow">提瓦特 · 摩拉收益看板</span>
          <h1>{{ reportTitle }}</h1>
          <div class="toolbar-subtitle-row">
            <span class="toolbar-range">{{ resultRangeText }}</span>
            <span v-if="isLoading" class="mora-badge is-accent" role="status">正在查询</span>
          </div>
        </div>
      </div>

      <div class="toolbar-actions" aria-label="摩拉收益操作">
        <button
          class="mora-btn mora-btn-primary action-sync"
          type="button"
          :disabled="isUpdating || !mysSelection"
          @click="emit('sync')"
        >
          <SyncOutlined :spin="isUpdating" aria-hidden="true" />
          <span>{{ isUpdating ? '更新中' : '更新记录' }}</span>
        </button>
        <button
          class="mora-btn action-trend"
          type="button"
          :disabled="weekTrendLoading || !mysSelection"
          :aria-busy="weekTrendLoading"
          @click="emit('open-trend')"
        >
          <LineChartOutlined aria-hidden="true" />
          <span>近 7 日走势</span>
        </button>
        <button class="mora-btn action-summary" type="button" :disabled="summaryLoading || !mysSelection"
          :aria-busy="summaryLoading" @click="emit('open-summary')">
          <CalendarOutlined aria-hidden="true" /><span>月/年总结</span>
        </button>
        <button
          class="mora-btn action-export"
          type="button"
          :disabled="isExporting || !mysSelection"
          @click="emit('export')"
        >
          <DownloadOutlined aria-hidden="true" />
          <span>{{ isExporting ? '导出中' : '导出' }}</span>
        </button>
        <button class="mora-btn action-help" type="button" @click="emit('open-help')">
          <QuestionCircleOutlined aria-hidden="true" />
          <span>帮助</span>
        </button>
      </div>
    </header>

    <!-- 角色选择、口径与日期控件集中在同一玻璃筛选面板。 -->
    <div class="mora-glass-card filter-card">
      <div class="filter-role-row">
        <MysAccountRoleSelector
          :model-value="mysSelection"
          @update:model-value="emit('update:mysSelection', $event)"
          @change="emit('change-mys', $event)"
          @manage="emit('manage-mys')"
        />
      </div>

      <div class="filter-controls">
        <div class="filter-control-group scope-group">
          <span class="filter-label">统计口径</span>
          <div class="mora-pill-segment" role="tablist" aria-label="统计口径">
            <button
              v-for="option in SCOPE_OPTIONS"
              :key="option.value"
              class="mora-pill-item"
              :class="{ 'is-active': filterType === option.value }"
              type="button"
              role="tab"
              :aria-selected="filterType === option.value"
              @click="emit('change-type', option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </div>

        <div class="filter-control-group date-group">
          <span class="filter-label">查询时间</span>
          <div class="mora-date-stepper" aria-label="查询时间步进器">
            <button class="mora-btn mora-btn-icon" type="button" aria-label="上一期" @click="stepDate(-1)">
              ‹
            </button>
            <input
              v-if="filterType === 'today'"
              class="mora-input date-value"
              type="date"
              :value="filterDate"
              aria-label="选择查询日期"
              @change="changeDate"
            />
            <input
              v-else-if="filterType === 'month'"
              class="mora-input date-value"
              type="month"
              :value="filterDate"
              aria-label="选择查询月份"
              @change="changeDate"
            />
            <select
              v-else
              class="mora-select date-value"
              :value="filterDate"
              aria-label="选择查询年份"
              @change="changeDate"
            >
              <option v-for="year in yearOptions" :key="year" :value="year">{{ year }}</option>
            </select>
            <button class="mora-btn mora-btn-icon" type="button" aria-label="下一期" @click="stepDate(1)">
              ›
            </button>
          </div>
        </div>

        <div v-if="filterType === 'today'" class="filter-control-group refresh-group">
          <span class="filter-label">每日刷新时间</span>
          <div class="mora-pill-segment" role="tablist" aria-label="每日刷新时间">
            <button
              v-for="option in REFRESH_HOUR_OPTIONS"
              :key="option.value"
              class="mora-pill-item"
              :class="{ 'is-active': refreshHour === option.value }"
              type="button"
              role="tab"
              :aria-selected="refreshHour === option.value"
              @click="emit('change-refresh-hour', option.value)"
            >
              {{ option.label }}
            </button>
          </div>
        </div>

        <button class="mora-btn reset-button" type="button" @click="emit('reset')">
          <ReloadOutlined aria-hidden="true" />
          <span>重置</span>
        </button>
      </div>

      <!-- 查询错误文案由父级脱敏，组件只负责可访问地展示。 -->
      <div v-if="searchError" class="mora-badge is-danger search-error" role="alert">
        {{ searchError }}
      </div>

      <!-- 后台同步阶段和统计指标沿用父级计算结果，不在组件内推断业务数值。 -->
      <section v-if="updatePanelVisible" class="mora-glass-subcard update-panel" aria-live="polite">
        <div class="update-summary">
          <span class="mora-badge" :class="updateBadgeClass(updateStage)">
            <SyncOutlined v-if="isUpdating" :spin="true" aria-hidden="true" />
            {{ updateFlowBadge }}
          </span>
          <p>{{ updateFlowSubtitle }}</p>
        </div>
        <div v-if="updateMetrics.length" class="update-metrics" aria-label="同步统计">
          <div v-for="metric in updateMetrics" :key="metric.label" class="metric-pill">
            <span>{{ metric.label }}</span>
            <strong>{{ metric.value }}</strong>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>

<script setup>
import { ArrowLeftOutlined, CalendarOutlined, DownloadOutlined, LineChartOutlined, QuestionCircleOutlined, ReloadOutlined, SyncOutlined } from '@ant-design/icons-vue'
import GenshinLedgerIcon from '@/components/GenshinLedgerIcon.vue'
import MysAccountRoleSelector from '@/components/mys-tool/MysAccountRoleSelector.vue'
import { REFRESH_HOUR_OPTIONS, SCOPE_OPTIONS } from './moraleConstants'
import { stepFilterDate } from './moraleFormatters'

// 顶栏只接收主视图状态，所有交互均通过约定事件回传。
const props = defineProps({
  reportTitle: { type: String, required: true },
  resultRangeText: { type: String, required: true },
  mysSelection: { type: Object, default: null },
  filterType: { type: String, required: true },
  filterDate: { type: String, required: true },
  refreshHour: { type: Number, default: 4 },
  yearOptions: { type: Array, required: true },
  isLoading: { type: Boolean, default: false },
  isUpdating: { type: Boolean, default: false },
  isExporting: { type: Boolean, default: false },
  weekTrendLoading: { type: Boolean, default: false },
  summaryLoading: { type: Boolean, default: false },
  searchError: { type: String, default: '' },
  updatePanelVisible: { type: Boolean, default: false },
  updateStage: { type: String, default: 'idle' },
  updateFlowBadge: { type: String, default: '' },
  updateFlowSubtitle: { type: String, default: '' },
  updateMetrics: { type: Array, default: () => [] }
})

// 事件名和参数顺序与主视图接口契约保持一致。
const emit = defineEmits([
  'back',
  'update:mysSelection',
  'change-mys',
  'manage-mys',
  'change-type',
  'change-date',
  'change-refresh-hour',
  'reset',
  'sync',
  'open-trend',
  'open-summary',
  'export',
  'open-help'
])

// 日期输入只回传用户选中的值，today 口径会额外标记手动选日。
function changeDate(event) {
  emit('change-date', event.target.value, props.filterType === 'today')
}

function stepDate(delta) {
  const nextDate = stepFilterDate(props.filterType, props.filterDate, delta)
  emit('change-date', nextDate, props.filterType === 'today')
}

// 更新阶段使用明确状态色，未知与账户关闭状态保持提醒色。
function updateBadgeClass(stage) {
  if (stage === 'done') return 'is-success'
  if (stage === 'failed') return 'is-danger'
  if (stage === 'limited' || stage === 'disabled' || stage === 'unknown') return 'is-warning'
  return 'is-accent'
}
</script>

<style scoped>
/* 顶栏内侧采用可收缩网格，长标题和操作区不会互相挤出视口。 */
.toolbar-header {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 13px 16px;
}

.toolbar-heading {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 12px;
}

.back-button {
  flex: 0 0 auto;
}

.toolbar-icon {
  --game-icon-size: 42px;
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border: 1px solid var(--mora-border);
  border-radius: 16px;
  background: var(--mora-subcard-bg);
}

.toolbar-title-group {
  min-width: 0;
}

.toolbar-eyebrow {
  display: block;
  color: var(--mora-accent);
  font-size: 10px;
  font-weight: 800;
  letter-spacing: 0.12em;
}

.toolbar-title-group h1 {
  overflow: hidden;
  margin: 2px 0 1px;
  color: var(--mora-ink);
  font-size: clamp(18px, 2vw, 23px);
  font-weight: 800;
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.toolbar-subtitle-row {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
}

.toolbar-range {
  overflow: hidden;
  color: var(--mora-sub);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.toolbar-actions {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 8px;
}

/* 筛选区用弹性换行保留日期、口径和重置操作的完整触控面积。 */
.filter-card {
  display: grid;
  gap: 14px;
  margin-top: 14px;
  padding: 16px;
}

.filter-role-row {
  min-width: 0;
}

.filter-role-row :deep(.ant-select-selector),
.filter-role-row :deep(.ant-btn) {
  min-height: 38px;
  align-items: center;
}

.filter-controls {
  display: flex;
  min-width: 0;
  align-items: flex-end;
  gap: 12px 16px;
  flex-wrap: wrap;
}

.filter-control-group {
  display: grid;
  min-width: 0;
  gap: 6px;
}

.filter-label {
  padding-left: 4px;
  color: var(--mora-muted);
  font-size: 11px;
  font-weight: 750;
}

.filter-controls .mora-pill-item {
  min-height: 38px;
}

.filter-controls .mora-date-stepper .mora-btn-icon,
.filter-controls .mora-date-stepper .mora-input,
.filter-controls .mora-date-stepper .mora-select {
  min-height: 38px;
}

.date-value {
  width: 150px;
  min-width: 0 !important;
}

.reset-button {
  margin-left: auto;
}

.search-error {
  width: fit-content;
  max-width: 100%;
  white-space: normal;
  overflow-wrap: anywhere;
}

/* 同步摘要在窄屏下按列排列，指标胶囊支持多行展示。 */
.update-panel {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px;
}

.update-summary {
  display: grid;
  min-width: 0;
  flex: 1 1 240px;
  align-content: start;
  justify-items: start;
  gap: 6px;
}

.update-summary p {
  margin: 0;
  color: var(--mora-sub);
  font-size: 12px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.update-metrics {
  display: flex;
  min-width: 0;
  flex: 1 1 360px;
  justify-content: flex-end;
  gap: 7px;
  flex-wrap: wrap;
}

.metric-pill {
  display: grid;
  min-width: 88px;
  gap: 2px;
  padding: 7px 10px;
  border: 1px solid var(--mora-border);
  border-radius: 13px;
  background: var(--mora-card-bg);
}

.metric-pill span {
  color: var(--mora-muted);
  font-size: 10px;
  line-height: 1.25;
}

.metric-pill strong {
  color: var(--mora-ink);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  line-height: 1.25;
}

/* 手机端主同步操作独占首行，其余四个入口排成对称双列。 */
@media (max-width: 768px) {
  .toolbar-header {
    display: grid;
    gap: 10px;
  }

  .toolbar-heading {
    gap: 9px;
  }

  .toolbar-actions {
    display: grid;
    width: 100%;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .toolbar-actions .action-sync {
    grid-column: 1 / -1;
  }

  .toolbar-actions .mora-btn {
    min-width: 0;
    padding-inline: 9px;
  }

  .reset-button {
    margin-left: 0;
  }

  .update-panel {
    align-items: stretch;
    flex-direction: column;
  }

  .update-metrics {
    justify-content: flex-start;
  }
}

/* 极窄屏压缩标题与操作文案，避免出现横向滚动区域。 */
@media (max-width: 380px) {
  .toolbar-header {
    padding: 11px;
  }

  .toolbar-heading {
    gap: 7px;
  }

  .toolbar-icon {
    --game-icon-size: 34px;
    width: 40px;
    height: 40px;
    border-radius: 13px;
  }

  .back-button {
    gap: 5px;
    padding-inline: 8px;
  }

  .toolbar-actions {
    gap: 5px;
  }

  .toolbar-actions .mora-btn {
    gap: 4px;
    padding-inline: 5px;
    font-size: 11px;
  }

  .filter-card {
    padding: 12px;
  }

  .filter-control-group,
  .filter-control-group > .mora-pill-segment,
  .filter-control-group > .mora-date-stepper {
    max-width: 100%;
  }

  .date-value {
    width: 126px;
  }
}
</style>
