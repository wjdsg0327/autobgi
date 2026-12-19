<template>
  <div class="connection-list">
    <div class="connection-list__head">
      <span>ABGI 节点</span>
      <a-tag v-if="props.selectedIds.length" color="blue">已选 {{ props.selectedIds.length }}</a-tag>
    </div>

    <!-- 节点较多时先缩小候选范围，再执行批量选择。 -->
    <div class="connection-list__filters">
      <a-input
        v-model:value="keyword"
        allow-clear
        size="small"
        placeholder="搜索节点名称或地址"
        aria-label="搜索节点"
      />
      <a-select
        v-model:value="statusFilter"
        size="small"
        :options="statusOptions"
        aria-label="筛选节点状态"
      />
      <a-select
        v-model:value="sortKey"
        size="small"
        :options="sortOptions"
        aria-label="节点排序方式"
      />
    </div>

    <!-- 选择操作只作用于当前筛选结果，避免误选隐藏节点。 -->
    <div v-if="props.connections.length" class="connection-list__selection-tools">
      <span>显示 {{ filteredConnections.length }} / {{ props.connections.length }}</span>
      <div>
        <a-button type="text" size="small" :disabled="!selectableFilteredIds.length" @click="selectFiltered">
          全选当前筛选
        </a-button>
        <a-button type="text" size="small" :disabled="!onlineIds.length" @click="selectOnline">
          全选在线
        </a-button>
        <a-button type="text" size="small" :disabled="!props.selectedIds.length" @click="clearSelection">
          清空选择
        </a-button>
      </div>
    </div>

    <a-spin :spinning="props.loading">
      <a-empty
        v-if="!props.loading && filteredConnections.length === 0"
        class="connection-list__empty"
        :description="props.connections.length ? '没有符合条件的节点' : '暂无连接'"
      />
      <div v-else class="connection-list__items">
        <div
          v-for="connection in filteredConnections"
          :key="connection.id"
          class="connection-row"
          :class="{ 'is-active': connection.id === props.currentId }"
        >
          <a-checkbox
            :checked="props.selectedIds.includes(connection.id)"
            :aria-label="`批量选择 ${connection.displayName}`"
            @click.stop
            @change="$emit('toggle', connection.id, $event.target.checked)"
          />
          <button class="connection-row__main" type="button" @click="$emit('select', connection.id)">
            <span class="connection-row__title">
              <span class="status-dot" :class="`is-${connection.connectionStatus || 'unknown'}`"></span>
              <strong>{{ connection.displayName || connection.systemName || 'ABGI 节点' }}</strong>
            </span>
          </button>
          <div class="connection-row__tools">
            <a-tooltip :title="connection.enabled === false ? '启用节点' : '停用节点'">
              <a-switch
                :checked="connection.enabled !== false"
                size="small"
                :loading="props.enabledLoadingIds.includes(connection.id)"
                :aria-label="connection.enabled === false ? `启用 ${connection.displayName}` : `停用 ${connection.displayName}`"
                @click.stop
                @change="checked => $emit('toggle-enabled', connection.id, checked)"
              />
            </a-tooltip>
            <a-tooltip title="检测连接">
              <a-button type="text" size="small" :loading="props.testingIds.includes(connection.id)" @click="$emit('test', connection.id)">
                <template #icon><ApiOutlined /></template>
              </a-button>
            </a-tooltip>
            <a-tooltip title="编辑连接">
              <a-button type="text" size="small" @click="$emit('edit', connection)">
                <template #icon><EditOutlined /></template>
              </a-button>
            </a-tooltip>
            <a-tooltip title="删除连接">
              <a-button type="text" size="small" danger @click="$emit('delete', connection)">
                <template #icon><DeleteOutlined /></template>
              </a-button>
            </a-tooltip>
          </div>
        </div>
      </div>
    </a-spin>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { ApiOutlined, DeleteOutlined, EditOutlined } from '@ant-design/icons-vue'

const props = defineProps({
  connections: { type: Array, default: () => [] },
  currentId: { type: String, default: '' },
  selectedIds: { type: Array, default: () => [] },
  testingIds: { type: Array, default: () => [] },
  enabledLoadingIds: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false }
})

const emit = defineEmits(['select', 'toggle', 'toggle-enabled', 'test', 'edit', 'delete'])

// 记录抽屉内的筛选条件，不改变页面主监控矩阵的节点顺序。
const keyword = ref('')
const statusFilter = ref('all')
const sortKey = ref('name')
const statusOptions = [
  { label: '全部状态', value: 'all' },
  { label: '在线', value: 'online' },
  { label: '异常', value: 'exception' },
  { label: '停用', value: 'disabled' },
  { label: '未检测', value: 'unknown' }
]
const sortOptions = [
  { label: '按名称', value: 'name' },
  { label: '按状态', value: 'status' },
  { label: '按最近检测', value: 'checked' }
]

// 统一生成可搜索文本，兼容旧节点只有 systemName 的返回结构。
const searchableText = connection => [connection?.displayName, connection?.systemName, connection?.address]
  .filter(Boolean)
  .join(' ')
  .toLocaleLowerCase('zh-CN')

// 根据当前状态筛选节点，停用节点优先归入停用而不是未知。
const matchesStatus = connection => {
  const status = connection?.connectionStatus || 'unknown'
  if (statusFilter.value === 'disabled') return connection?.enabled === false
  if (connection?.enabled === false) return statusFilter.value === 'all'
  if (statusFilter.value === 'online') return status === 'online'
  if (statusFilter.value === 'exception') return ['offline', 'auth_failed'].includes(status)
  if (statusFilter.value === 'unknown') return status === 'unknown'
  return true
}

// 按用户选择的规则排序，并让名称比较对中文节点名保持稳定。
const filteredConnections = computed(() => {
  const query = keyword.value.trim().toLocaleLowerCase('zh-CN')
  const statusRank = { online: 0, unknown: 1, offline: 2, auth_failed: 3 }
  return props.connections
    .filter(connection => !query || searchableText(connection).includes(query))
    .filter(matchesStatus)
    .slice()
    .sort((left, right) => {
      if (sortKey.value === 'status') {
        const leftRank = left?.enabled === false ? 4 : (statusRank[left?.connectionStatus] ?? 5)
        const rightRank = right?.enabled === false ? 4 : (statusRank[right?.connectionStatus] ?? 5)
        if (leftRank !== rightRank) return leftRank - rightRank
      }
      if (sortKey.value === 'checked') {
        const leftTime = new Date(left?.lastCheckedAt || 0).getTime()
        const rightTime = new Date(right?.lastCheckedAt || 0).getTime()
        if (leftTime !== rightTime) return rightTime - leftTime
      }
      return String(left?.displayName || left?.systemName || '').localeCompare(
        String(right?.displayName || right?.systemName || ''),
        'zh-Hans-CN'
      )
    })
})

// 批量选择只发送启用节点，停用节点仍可查看和管理但不会进入下发目标。
const selectableFilteredIds = computed(() => filteredConnections.value
  .filter(connection => connection?.enabled !== false)
  .map(connection => connection.id)
  .filter(Boolean))
const onlineIds = computed(() => props.connections
  .filter(connection => connection?.enabled !== false && connection?.connectionStatus === 'online')
  .map(connection => connection.id)
  .filter(Boolean))

// 向父页面复用既有 toggle 事件，避免改变批量选择的数据流。
const selectIds = ids => ids.forEach(id => emit('toggle', id, true))
const selectFiltered = () => selectIds(selectableFilteredIds.value)
const selectOnline = () => selectIds(onlineIds.value)
const clearSelection = () => props.selectedIds.forEach(id => emit('toggle', id, false))
</script>

<style scoped>
.connection-list {
  /* 抽屉列表跟随团酱页面主题，默认值保持原来的粉色列表。 */
  min-height: 100%;
  color: var(--team-text, #603447);
  font-family: var(--team-font, 'Comic Sans MS', 'Microsoft YaHei', sans-serif);
}
.connection-list__head {
  display: flex;
  min-height: 44px;
  align-items: center;
  justify-content: space-between;
  padding: 0 10px 10px;
  color: var(--team-brand-dark, #d81b60);
  font-size: 13px;
  font-weight: 700;
}
.connection-list__filters {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(92px, 0.8fr) minmax(88px, 0.75fr);
  gap: 6px;
  padding: 0 10px 8px;
}
.connection-list__selection-tools {
  display: flex;
  min-height: 30px;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 0 10px 8px;
  color: var(--team-muted, #906b7b);
  font-size: 11px;
}
.connection-list__selection-tools > div { display: flex; align-items: center; gap: 0; }
.connection-list__items { display: grid; gap: 6px; }
.connection-row {
  display: grid;
  min-height: 52px;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
  padding: 8px;
  border: 1px solid var(--team-line, rgba(255, 102, 163, 0.2));
  border-radius: 7px;
  background: var(--team-row-bg, rgba(255, 248, 251, 0.88));
  box-shadow: var(--team-row-shadow, 0 5px 16px rgba(216, 27, 96, 0.08));
  transition: border-color 150ms ease, background-color 150ms ease, box-shadow 150ms ease;
}
.connection-row:hover { border-color: var(--team-brand-soft, #ff99cc); box-shadow: var(--team-row-hover-shadow, 0 7px 18px rgba(216, 27, 96, 0.13)); }
.connection-row.is-active { border-color: var(--team-brand, #ff3385); background: var(--team-active-bg, #fff0f5); }
.connection-row__main {
  min-width: 0;
  padding: 3px 0;
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
  text-align: left;
}
.connection-row__title { display: flex; min-width: 0; align-items: center; gap: 7px; }
.connection-row__title strong { overflow: hidden; color: var(--team-text-strong, #71384f); font-size: 14px; text-overflow: ellipsis; white-space: nowrap; }
.connection-row__tools { display: flex; align-items: center; gap: 2px; }
.status-dot { width: 8px; height: 8px; flex: 0 0 8px; border-radius: 50%; background: #a4aab3; }
.status-dot.is-online { background: #15956a; box-shadow: 0 0 0 3px rgba(21, 149, 106, 0.12); }
.status-dot.is-offline { background: #d14d5b; }
.status-dot.is-auth_failed { background: #c47a16; }
.connection-list__empty { margin-block: 40px; }
@media (max-width: 360px) {
  .connection-list__filters { grid-template-columns: 1fr 1fr; }
  .connection-list__filters :deep(.ant-input-affix-wrapper) { grid-column: 1 / -1; }
  .connection-list__selection-tools { align-items: flex-start; flex-direction: column; }
  .connection-list__selection-tools > div { width: 100%; justify-content: space-between; }
}
</style>

<style>
/* 抽屉中的连接列表可独立继承深色玻璃配色，避免默认粉色回退透出。 */
html[data-theme="dark"] .connection-list { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .connection-list :is(.connection-list__head, .connection-row__title strong) { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .connection-list .connection-list__selection-tools { color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .connection-list .connection-row {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  background: var(--abgi-surface, rgba(15, 23, 36, 0.88)); border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)); backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30));
}
html[data-theme="dark"] .connection-list .connection-row:hover { background: var(--abgi-surface-hover, rgba(37, 99, 235, 0.14)); border-color: var(--abgi-accent-text, #60a5fa); box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30)); }
/* 当前连接使用蓝色激活底，抽屉内同样保持清晰的选择状态。 */
html[data-theme="dark"] .connection-list .connection-row.is-active { background: var(--abgi-accent-soft, rgba(37, 99, 235, 0.14)); border-color: var(--abgi-accent, #3b82f6); box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30)); }
</style>
