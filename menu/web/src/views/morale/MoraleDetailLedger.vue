<template>
  <section class="mora-glass-card morale-detail-ledger" :aria-label="`${targetDateLabel}收益明细台账`">
    <!-- 台账标题与折叠摘要始终显示，便于快速确认当前查询范围。 -->
    <header class="ledger-heading">
      <div class="ledger-heading-copy">
        <h2>收益明细台账</h2>
        <span class="mora-badge is-accent ledger-summary-badge">{{ summaryText }}</span>
      </div>
      <button
        class="mora-btn ledger-toggle-button"
        type="button"
        :aria-expanded="expanded"
        @click="$emit('toggle')"
      >
        <component :is="expanded ? UpOutlined : DownOutlined" />
        {{ expanded ? '收起台账' : '展开台账' }}
      </button>
    </header>

    <!-- 展开后展示筛选、合计摘要与桌面表格或手机卡片列表。 -->
    <div v-if="expanded" class="ledger-body">
      <div class="ledger-filter-toolbar" role="search" aria-label="筛选收益明细">
        <label class="ledger-filter-field ledger-keyword-field">
          <span class="ledger-filter-label">关键词</span>
          <input
            class="mora-input"
            type="search"
            :value="keyword"
            placeholder="搜索动作、时间或档位"
            @input="$emit('update:keyword', $event.target.value)"
          >
        </label>

        <label class="ledger-filter-field">
          <span class="ledger-filter-label">收益类型</span>
          <select
            class="mora-select"
            :value="actionFilter"
            @change="$emit('update:actionFilter', $event.target.value)"
          >
            <option value="">全部类型</option>
            <option v-for="action in actionOptions" :key="action" :value="action">{{ action }}</option>
          </select>
        </label>

        <label class="ledger-filter-field">
          <span class="ledger-filter-label">怪物档位</span>
          <select
            class="mora-select"
            :value="monsterTypeFilter"
            @change="$emit('update:monsterTypeFilter', $event.target.value)"
          >
            <option value="">全部档位</option>
            <option v-for="tier in monsterTierOptions" :key="tier.type" :value="tier.type">{{ tier.type }}</option>
          </select>
        </label>

        <button class="mora-btn ledger-refresh-button" type="button" :disabled="loading" @click="$emit('refresh')">
          <ReloadOutlined :spin="loading" />
          刷新详情
        </button>
      </div>

      <div class="mora-glass-subcard ledger-total-summary">
        <div>
          <span>当前筛选合计</span>
          <strong>{{ totalMoraleFormatted }}</strong>
        </div>
        <span class="ledger-count-text">{{ countText }}</span>
      </div>

      <!-- 桌面端保留六列台账结构并覆盖站点旧表格配色。 -->
      <div class="mora-desktop-table ledger-desktop-view">
        <a-spin :spinning="loading">
          <a-table
            :columns="columns"
            :data-source="items"
            :pagination="tablePagination"
            :row-key="recordKey"
            :scroll="{ x: 760 }"
            @change="handleTableChange"
          >
            <template #bodyCell="{ column, record }">
              <span v-if="column.key === 'index'" class="ledger-index-value">{{ record.ledger_index }}</span>
              <span v-else-if="column.key === 'time'" class="ledger-time-value">{{ formatRecordTime(record) }}</span>
              <a-tag v-else-if="column.key === 'record_type'" :color="recordTypeColor(record)">
                {{ recordTypeText(record) }}
              </a-tag>
              <a-tag v-else-if="column.key === 'action'" color="geekblue">
                {{ record.action || '-' }}
              </a-tag>
              <a-tag v-else-if="column.key === 'monster_type' && record.is_monster_mora" color="purple">
                {{ record.monster_type || '-' }}
              </a-tag>
              <span v-else-if="column.key === 'monster_type'" class="ledger-muted-value">-</span>
              <strong v-else-if="column.key === 'num'" class="ledger-morale-value">
                {{ formatMorale(record.morale || 0) }}
              </strong>
            </template>
            <template #emptyText>
              <span>{{ loading ? '正在读取明细...' : '暂无匹配记录' }}</span>
            </template>
          </a-table>
        </a-spin>
      </div>

      <!-- 手机端只渲染紧凑记录卡，并由组件内部维护页码。 -->
      <div class="mora-mobile-list ledger-mobile-view">
        <a-spin :spinning="loading">
          <div v-if="mobilePageItems.length" class="ledger-mobile-records">
            <article v-for="record in mobilePageItems" :key="recordKey(record)" class="ledger-mobile-record">
              <div class="ledger-mobile-record-top">
                <span class="ledger-mobile-index">#{{ record.ledger_index }}</span>
                <time class="ledger-mobile-time">{{ formatRecordTime(record) }}</time>
                <strong class="ledger-morale-value">{{ formatMorale(record.morale || 0) }}</strong>
              </div>
              <div class="ledger-mobile-tags">
                <a-tag :color="recordTypeColor(record)">{{ recordTypeText(record) }}</a-tag>
                <a-tag color="geekblue">{{ record.action || '-' }}</a-tag>
                <a-tag v-if="record.is_monster_mora" color="purple">{{ record.monster_type || '-' }}</a-tag>
              </div>
            </article>
          </div>
          <div v-else class="ledger-mobile-empty">
            {{ loading ? '正在读取明细...' : '暂无匹配记录' }}
          </div>
        </a-spin>
        <a-pagination
          v-if="items.length"
          class="ledger-mobile-pagination"
          size="small"
          :current="mobilePage"
          :page-size="mobilePageSize"
          :total="items.length"
          :show-size-changer="false"
          @change="handleMobilePageChange"
        />
      </div>
    </div>
  </section>
</template>

<script setup>
// 台账展示复用摩拉页格式化契约，筛选状态由父视图维护。
import { computed, ref, watch } from 'vue'
import { DownOutlined, ReloadOutlined, UpOutlined } from '@ant-design/icons-vue'
import { formatMorale, formatRecordTime, recordTypeColor, recordTypeText } from './moraleFormatters.js'

const props = defineProps({
  expanded: { type: Boolean, default: false },
  targetDateLabel: { type: String, required: true },
  summaryText: { type: String, default: '' },
  loading: { type: Boolean, default: false },
  items: {
    type: Array,
    default: () => []
  },
  totalMoraleFormatted: { type: String, default: '0' },
  countText: { type: String, default: '0 条' },
  keyword: { type: String, default: '' },
  actionFilter: { type: String, default: '' },
  monsterTypeFilter: { type: String, default: '' },
  actionOptions: { type: Array, default: () => [] },
  monsterTierOptions: { type: Array, default: () => [] }
})

const emit = defineEmits(['toggle', 'refresh', 'update:keyword', 'update:actionFilter', 'update:monsterTypeFilter'])

// 桌面分页允许选择方案约定的三个页容量，手机端单独默认每页二十条。
const desktopPage = ref(1)
const desktopPageSize = ref(20)
const mobilePage = ref(1)
const mobilePageSize = ref(20)
const columns = [
  { title: '序号', key: 'index', dataIndex: 'ledger_index', width: 72, align: 'center' },
  { title: '时间', key: 'time', dataIndex: 'Time', width: 180 },
  { title: '粒度', key: 'record_type', dataIndex: 'record_type', width: 105, align: 'center' },
  { title: '收益类型', key: 'action', dataIndex: 'action', width: 150, align: 'center' },
  { title: '怪物档位', key: 'monster_type', dataIndex: 'monster_type', width: 130, align: 'center' },
  { title: '摩拉', key: 'num', dataIndex: 'morale', width: 120, align: 'right' }
]

const tablePagination = computed(() => ({
  current: desktopPage.value,
  pageSize: desktopPageSize.value,
  showSizeChanger: true,
  pageSizeOptions: ['20', '50', '100'],
  showTotal: total => `共 ${total} 条`
}))

const mobilePageItems = computed(() => {
  const start = (mobilePage.value - 1) * mobilePageSize.value
  return props.items.slice(start, start + mobilePageSize.value)
})

// 当前筛选集合改变时回到第一页，避免页码超出新结果范围。
watch(
  [
    () => props.items.length,
    () => props.keyword,
    () => props.actionFilter,
    () => props.monsterTypeFilter,
    () => props.targetDateLabel
  ],
  () => {
    desktopPage.value = 1
    mobilePage.value = 1
  }
)

function recordKey(record) {
  return record?.ledger_index != null
    ? `ledger-${record.ledger_index}`
    : (record?.id || `${record?.Time || record?.period}-${record?.action}-${record?.morale}`)
}

function handleTableChange(pagination) {
  desktopPage.value = pagination.current || 1
  desktopPageSize.value = pagination.pageSize || 20
}

function handleMobilePageChange(page) {
  mobilePage.value = page
}
</script>

<style scoped>
/* 台账外壳与头部保持紧凑，折叠状态仍能看到查询摘要。 */
.morale-detail-ledger {
  padding: 18px;
}

.ledger-heading,
.ledger-heading-copy {
  display: flex;
  align-items: center;
}

.ledger-heading {
  justify-content: space-between;
  gap: 14px;
}

.ledger-heading-copy {
  min-width: 0;
  flex-wrap: wrap;
  gap: 10px;
}

.ledger-heading h2 {
  margin: 0;
  color: var(--mora-ink);
  font-size: 18px;
  font-weight: 760;
}

.ledger-summary-badge {
  max-width: min(420px, 55vw);
  overflow: hidden;
  text-overflow: ellipsis;
}

.ledger-toggle-button {
  flex: 0 0 auto;
}

.ledger-body {
  display: grid;
  gap: 14px;
  margin-top: 18px;
}

/* 搜索输入、类型选择器和刷新操作在宽屏工具条上并排显示。 */
.ledger-filter-toolbar {
  display: flex;
  align-items: flex-end;
  gap: 10px;
}

.ledger-filter-field {
  display: flex;
  min-width: 150px;
  flex: 0 1 210px;
  flex-direction: column;
  gap: 5px;
}

.ledger-keyword-field {
  flex: 1 1 280px;
}

.ledger-filter-label {
  color: var(--mora-muted);
  font-size: 11px;
  font-weight: 650;
}

.ledger-filter-field .mora-input,
.ledger-filter-field .mora-select {
  width: 100%;
}

.ledger-refresh-button {
  flex: 0 0 auto;
  margin-bottom: 0;
}

.ledger-total-summary {
  display: flex;
  min-height: 66px;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 12px 16px;
}

.ledger-total-summary > div {
  display: flex;
  align-items: baseline;
  gap: 12px;
}

.ledger-total-summary span {
  color: var(--mora-muted);
  font-size: 12px;
}

.ledger-total-summary strong {
  color: var(--mora-gold);
  font-size: 19px;
  font-variant-numeric: tabular-nums;
}

.ledger-count-text {
  text-align: right;
}

/* 桌面表格覆盖 App.vue 的旧绿底，浅色和深色均使用本页玻璃变量。 */
.ledger-desktop-view {
  min-width: 0;
}

.ledger-desktop-view :deep(.ant-table-wrapper) {
  overflow: hidden;
  border: 1px solid var(--mora-border);
  border-radius: 16px;
  background: var(--mora-card-bg);
}

.ledger-desktop-view :deep(.ant-table-wrapper table) {
  border: 1px solid var(--mora-border) !important;
  border-collapse: separate !important;
  border-spacing: 0 !important;
  background: var(--mora-card-bg) !important;
}

.ledger-desktop-view :deep(.ant-table-wrapper th) {
  border-bottom: 1px solid var(--mora-border) !important;
  background: var(--mora-subcard-bg) !important;
  color: var(--mora-sub) !important;
  font-weight: 700 !important;
}

.ledger-desktop-view :deep(.ant-table-wrapper td) {
  border-bottom: 1px solid var(--mora-border) !important;
  background: var(--mora-card-bg) !important;
  color: var(--mora-ink) !important;
}

.ledger-desktop-view :deep(.ant-table-wrapper tbody tr:nth-child(2n) td) {
  background: var(--mora-subcard-bg) !important;
}

.ledger-desktop-view :deep(.ant-table-wrapper tbody tr:hover td) {
  background: var(--mora-accent-soft) !important;
}

.ledger-desktop-view :deep(.ant-table-wrapper .ant-pagination) {
  margin: 14px 16px !important;
  color: var(--mora-sub);
}

:global(html[data-theme="dark"]) .ledger-desktop-view :deep(.ant-table-wrapper table) {
  border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)) !important;
  background: var(--abgi-surface-solid, #0f1724) !important;
}

:global(html[data-theme="dark"]) .ledger-desktop-view :deep(.ant-table-wrapper th) {
  border-bottom-color: var(--abgi-separator, rgba(148, 163, 184, 0.14)) !important;
  background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)) !important;
  color: var(--abgi-text-secondary, #94a3b8) !important;
}

:global(html[data-theme="dark"]) .ledger-desktop-view :deep(.ant-table-wrapper td) {
  border-bottom-color: var(--abgi-separator, rgba(148, 163, 184, 0.14)) !important;
  background: var(--abgi-surface-solid, #0f1724) !important;
  color: var(--abgi-text, #f1f5f9) !important;
}

:global(html[data-theme="dark"]) .ledger-desktop-view :deep(.ant-table-wrapper tbody tr:nth-child(2n) td) {
  background: var(--abgi-row-alt, rgba(30, 41, 59, 0.58)) !important;
}

:global(html[data-theme="dark"]) .ledger-desktop-view :deep(.ant-table-wrapper tbody tr:hover td) {
  background: var(--abgi-surface-hover, rgba(37, 99, 235, 0.16)) !important;
}

.ledger-index-value,
.ledger-time-value {
  color: var(--mora-sub);
  font-variant-numeric: tabular-nums;
}

.ledger-morale-value {
  color: var(--mora-gold);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.ledger-muted-value {
  color: var(--mora-muted);
}

/* 手机明细改为两行紧凑玻璃卡片，避免六列表格横向挤压。 */
.ledger-mobile-view {
  display: none;
}

.ledger-mobile-records {
  display: grid;
  gap: 9px;
}

.ledger-mobile-record {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--mora-border);
  border-radius: 15px;
  background: var(--mora-subcard-bg);
}

.ledger-mobile-record-top {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
}

.ledger-mobile-index {
  color: var(--mora-accent);
  font-size: 11px;
  font-weight: 750;
  font-variant-numeric: tabular-nums;
}

.ledger-mobile-time {
  overflow: hidden;
  color: var(--mora-sub);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ledger-mobile-record-top .ledger-morale-value {
  font-size: 15px;
}

.ledger-mobile-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 9px;
}

.ledger-mobile-tags :deep(.ant-tag) {
  max-width: 100%;
  overflow: hidden;
  margin-inline-end: 0;
  text-overflow: ellipsis;
}

.ledger-mobile-empty {
  padding: 22px 12px;
  color: var(--mora-muted);
  text-align: center;
}

.ledger-mobile-pagination {
  display: flex;
  justify-content: center;
  margin-top: 12px;
}

@media (max-width: 900px) {
  .ledger-filter-toolbar {
    flex-wrap: wrap;
  }

  .ledger-keyword-field {
    flex-basis: 100%;
  }
}

@media (max-width: 768px) {
  .morale-detail-ledger {
    padding: 14px;
  }

  .ledger-desktop-view {
    display: none;
  }

  .ledger-mobile-view {
    display: block;
  }

  .ledger-filter-toolbar {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .ledger-filter-field,
  .ledger-keyword-field {
    min-width: 0;
    grid-column: span 1;
  }

  .ledger-keyword-field {
    grid-column: 1 / -1;
  }

  .ledger-refresh-button {
    width: 100%;
  }

  .ledger-total-summary {
    align-items: flex-start;
    flex-direction: column;
    gap: 5px;
  }

  .ledger-count-text {
    text-align: left;
  }
}

@media (max-width: 420px) {
  .ledger-heading {
    align-items: flex-start;
    flex-direction: column;
  }

  .ledger-toggle-button {
    width: 100%;
  }

  .ledger-total-summary > div {
    align-items: flex-start;
    flex-direction: column;
    gap: 3px;
  }
}
</style>
