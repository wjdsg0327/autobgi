
<template>
  <div class="archive-page">
    <!-- 环境光斑层：增强玻璃拟态的磨砂通透层次 -->
    <div class="ambient-bg" aria-hidden="true">
      <span class="ambient-orb orb-1"></span>
      <span class="ambient-orb orb-2"></span>
      <span class="ambient-orb orb-3"></span>
    </div>

    <header class="page-header glass-header">
      <div class="header-carousel" aria-hidden="true">
        <div class="header-glow glow-a"></div>
        <div class="header-glow glow-b"></div>
      </div>
      <div class="header-content">
        <button class="nav-btn" @click="goHome">
          <span class="btn-icon">⌂</span>
          <span>返回首页</span>
        </button>
        <div class="title-block">
          <p class="header-kicker">◆ AUTO BGI</p>
          <h1 class="header-title">归档记录</h1>
          <p class="header-subtitle">Archive Timing Dashboard</p>
        </div>
        <button class="danger-btn" :disabled="archiveData.length === 0" @click="allDelete">
          <span class="btn-icon">🗑️</span>
          <span>全部删除</span>
        </button>
      </div>
    </header>

    <main class="archive-content">
      <section class="summary-strip glass-panel">
        <div class="summary-item">
          <span class="summary-label">📁 配置组</span>
          <strong>{{ archiveGroups.length }}</strong>
        </div>
        <div class="summary-item">
          <span class="summary-label">🗂️ 历史记录</span>
          <strong>{{ archiveData.length }}</strong>
        </div>
        <div class="summary-item sort-item">
          <span class="summary-label">✨ 排序方式</span>
          <div class="select-wrapper">
            <select v-model="currentSort.key" class="sort-select">
              <option value="latestCreatedAt">最近归档</option>
              <option value="title">配置组名称</option>
              <option value="recordCount">记录天数</option>
              <option value="averageExecuteTime">平均时长</option>
            </select>
            <span class="select-arrow" aria-hidden="true">▾</span>
          </div>
        </div>
        <button class="sort-toggle" @click="toggleSort">
          <span>{{ currentSort.asc ? '↑ 升序' : '↓ 降序' }}</span>
        </button>
      </section>

      <section class="glass-panel archive-panel">
        <div class="panel-head">
          <div>
            <p class="panel-kicker">ARCHIVE PROTOCOL</p>
            <h2>🌸 多日归档</h2>
          </div>
          <button class="refresh-btn" :disabled="loading" @click="loadArchiveList">
            {{ loading ? '刷新中...' : '🔄 刷新' }}
          </button>
        </div>

        <div v-if="loading" class="state-panel">
          <span class="state-symbol">⌛</span>
          <span>正在加载归档记录...</span>
        </div>

        <div v-else-if="error" class="state-panel is-error">
          <span class="state-symbol">!</span>
          <span>{{ error }}</span>
        </div>

        <div v-else-if="archiveGroups.length === 0" class="state-panel">
          <span class="state-symbol">∅</span>
          <span>暂无归档记录</span>
        </div>

        <div v-else class="archive-grid">
          <article
            v-for="group in sortedGroups"
            :key="group.title"
            class="archive-card"
            :class="{ 'is-expanded': expandedGroups.has(group.title) }"
          >
            <button class="card-main" @click="toggleGroup(group.title)">
              <span class="card-accent" aria-hidden="true"></span>
              <span class="group-meta">
                <span class="group-title" :title="group.title">{{ group.title }}</span>
                <span class="group-subtitle">{{ group.latestCreatedAtText }} · {{ group.averageRule }}</span>
              </span>
              <span class="card-stats">
                <span class="average-block">
                  <span class="average-label">平均</span>
                  <strong>{{ group.averageExecuteTime }}</strong>
                </span>
                <span class="count-pill">{{ group.recordCount }}/7 天</span>
                <span class="expand-mark">{{ expandedGroups.has(group.title) ? '−' : '+' }}</span>
              </span>
            </button>

            <transition name="detail">
              <div v-if="expandedGroups.has(group.title)" class="history-list">
                <div
                  v-for="record in group.records"
                  :key="record.id"
                  class="history-row"
                  :class="{ deleting: record.deleting }"
                >
                  <span class="history-date">🕒 {{ formatArchiveDate(record.created_at) }}</span>
                  <span class="history-duration">{{ record.execute_time }}</span>
                  <button class="icon-delete" :disabled="record.deleting" @click="deleteItem(record)">
                    {{ record.deleting ? '...' : '删除' }}
                  </button>
                </div>
              </div>
            </transition>
          </article>
        </div>
      </section>
    </main>
  </div>
</template>

<script>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { message, Modal } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'
import { formatArchiveDate, groupArchiveRecords } from './archiveRecords.helpers.mjs'

export default {
  name: 'Archive',
  setup() {
    const router = useRouter()
    const archiveData = ref([])
    const currentSort = ref({ key: 'latestCreatedAt', asc: false })
    const expandedGroups = ref(new Set())
    const loading = ref(false)
    const error = ref(null)

    const archiveGroups = computed(() => groupArchiveRecords(archiveData.value))

    const sortedGroups = computed(() => {
      const sorted = [...archiveGroups.value]
      sorted.sort((a, b) => {
        const key = currentSort.value.key
        let result = 0
        if (key === 'recordCount') {
          result = a.recordCount - b.recordCount
        } else if (key === 'averageExecuteTime') {
          result = a.averageDurationMs - b.averageDurationMs
        } else if (key === 'title') {
          result = a.title.localeCompare(b.title)
        } else {
          result = new Date(a.latestCreatedAt || 0).getTime() - new Date(b.latestCreatedAt || 0).getTime()
        }
        return currentSort.value.asc ? result : -result
      })
      return sorted
    })

    const loadArchiveList = async () => {
      try {
        loading.value = true
        error.value = null
        archiveData.value = await apiMethods.getArchiveList()
      } catch (err) {
        console.error('加载归档列表失败:', err)
        error.value = '加载归档列表失败，请稍后重试'
        archiveData.value = []
      } finally {
        loading.value = false
      }
    }

    const toggleSort = () => {
      currentSort.value.asc = !currentSort.value.asc
    }

    const toggleGroup = (title) => {
      const next = new Set(expandedGroups.value)
      if (next.has(title)) {
        next.delete(title)
      } else {
        next.add(title)
      }
      expandedGroups.value = next
    }

    const deleteItem = async (item) => {
      Modal.confirm({
        title: '确认删除?',
        content: `确认删除「${item.title}」在 ${formatArchiveDate(item.created_at)} 的归档吗？`,
        okText: '删除',
        cancelText: '取消',
        okType: 'danger',
        onOk: async () => {
          try {
            item.deleting = true
            await apiMethods.deleteArchive(item.id)
            archiveData.value = archiveData.value.filter((record) => record.id !== item.id)
            message.success('归档记录已删除')
          } catch (err) {
            console.error('删除失败:', err)
            item.deleting = false
            message.error('删除失败，请稍后重试')
          }
        }
      })
    }

    const allDelete = () => {
      Modal.confirm({
        title: '确认删除?',
        content: '确认删除所有归档记录吗？',
        okText: '全部删除',
        cancelText: '取消',
        okType: 'danger',
        onOk: async () => {
          try {
            await apiMethods.deleteAllArchive()
            archiveData.value = []
            expandedGroups.value = new Set()
            message.success('全部归档记录已删除')
          } catch (err) {
            console.error('删除失败:', err)
            message.error('删除失败，请稍后重试')
          }
        }
      })
    }

    const goHome = () => {
      router.push('/')
    }

    onMounted(loadArchiveList)

    return {
      archiveData,
      archiveGroups,
      sortedGroups,
      currentSort,
      expandedGroups,
      loading,
      error,
      formatArchiveDate,
      loadArchiveList,
      toggleSort,
      toggleGroup,
      deleteItem,
      allDelete,
      goHome
    }
  }
}
</script>

<style scoped>
/* ==== 全局与环境光斑背景 ==== */
.archive-page {
  position: relative;
  min-height: 100vh;
  color: #d81b60;
  background-color: #ffecf5;
  background-image: radial-gradient(#ffcce6 2px, transparent 2px);
  background-size: 20px 20px;
  font-family: 'Comic Sans MS', 'Microsoft YaHei', sans-serif;
  overflow-x: hidden;
  padding-bottom: 52px;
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
  filter: blur(55px);
  opacity: 0.65;
}

.orb-1 {
  width: 360px;
  height: 360px;
  top: -80px;
  left: -60px;
  background: radial-gradient(circle, #ff99cc 0%, rgba(255, 153, 204, 0) 72%);
}

.orb-2 {
  width: 420px;
  height: 420px;
  top: 26%;
  right: -110px;
  background: radial-gradient(circle, #ffb3d9 0%, rgba(255, 179, 217, 0) 72%);
}

.orb-3 {
  width: 380px;
  height: 380px;
  bottom: -90px;
  left: 18%;
  background: radial-gradient(circle, #ffd6e7 0%, rgba(255, 214, 231, 0) 72%);
}

/* ==== 顶部玻璃横幅 ==== */
.page-header {
  position: relative;
  z-index: 2;
  width: 92%;
  max-width: 1120px;
  height: 176px;
  margin: 0 auto 24px;
  overflow: hidden;
  border-radius: 0 0 32px 32px;
  border: 2px solid rgba(255, 255, 255, 0.85);
  border-top: none;
  box-shadow:
    0 10px 30px rgba(255, 105, 180, 0.22),
    inset 0 -1px 0 rgba(255, 255, 255, 0.75);
}

.header-carousel {
  position: absolute;
  inset: 0;
  background:
    linear-gradient(135deg, rgba(255, 153, 204, 0.72), rgba(255, 240, 247, 0.78)),
    radial-gradient(circle at 80% 20%, rgba(255, 255, 255, 0.9), transparent 35%);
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
  background: rgba(255, 102, 163, 0.34);
}

.glow-b {
  right: -70px;
  bottom: -90px;
  background: rgba(255, 255, 255, 0.75);
}

.header-content {
  position: relative;
  z-index: 2;
  height: 100%;
  display: grid;
  grid-template-columns: 132px 1fr 132px;
  align-items: center;
  gap: 16px;
  padding: 20px 28px;
  text-align: center;
  text-shadow: 0 2px 6px rgba(255, 255, 255, 0.85);
}

.title-block {
  min-width: 0;
}

.header-kicker,
.panel-kicker {
  margin: 0 0 6px;
  color: #ff4d94;
  font-size: 12px;
  font-weight: 900;
  letter-spacing: 2px;
}

.header-title {
  margin: 0;
  color: #ff2a7f;
  font-size: 2.15rem;
  font-weight: 900;
  letter-spacing: 1px;
}

.header-subtitle {
  display: inline-block;
  margin: 8px 0 0;
  padding: 4px 14px;
  border-radius: 999px;
  color: #e64980;
  background: rgba(255, 255, 255, 0.65);
  border: 1px solid rgba(255, 255, 255, 0.85);
  backdrop-filter: blur(8px);
  font-size: 0.92rem;
  font-weight: 700;
}

/* ==== 玻璃质感按钮 ==== */
.nav-btn,
.danger-btn,
.refresh-btn,
.sort-toggle,
.icon-delete {
  border: 1px solid rgba(255, 153, 204, 0.85);
  color: #ff3385;
  background: rgba(255, 245, 250, 0.78);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  box-shadow:
    0 4px 12px rgba(255, 105, 180, 0.16),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
  cursor: pointer;
  font-weight: 900;
  transition: transform 0.2s ease, box-shadow 0.2s ease, background 0.2s ease, border-color 0.2s ease;
}

.nav-btn,
.danger-btn {
  min-height: 40px;
  border-radius: 16px;
  padding: 8px 14px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  font-size: 13px;
  white-space: nowrap;
}

.danger-btn {
  color: #d62850;
  border-color: rgba(255, 143, 171, 0.9);
  background: rgba(255, 224, 231, 0.82);
}

.nav-btn:hover,
.danger-btn:hover,
.refresh-btn:hover,
.sort-toggle:hover,
.icon-delete:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.92);
  border-color: #ff66a3;
  box-shadow: 0 8px 20px rgba(255, 105, 180, 0.24);
}

.danger-btn:hover,
.icon-delete:hover {
  background: rgba(255, 214, 224, 0.95);
  border-color: #ff4d79;
}

button:disabled {
  opacity: 0.55;
  cursor: not-allowed;
  transform: none !important;
  box-shadow: none !important;
}

/* ==== 主容器与玻璃拟态面板 ==== */
.archive-content {
  position: relative;
  z-index: 2;
  width: 92%;
  max-width: 1120px;
  margin: 0 auto;
}

.glass-panel {
  border-radius: 26px;
  border: 2px solid rgba(255, 255, 255, 0.82);
  background: linear-gradient(145deg, rgba(255, 255, 255, 0.72), rgba(255, 240, 247, 0.56));
  box-shadow:
    0 12px 36px rgba(255, 105, 180, 0.16),
    inset 0 1px 1px rgba(255, 255, 255, 0.95);
  backdrop-filter: blur(16px) saturate(160%);
  -webkit-backdrop-filter: blur(16px) saturate(160%);
}

/* ==== 顶部统计与排序条 ==== */
.summary-strip {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr)) minmax(190px, 1.3fr) 110px;
  gap: 12px;
  align-items: stretch;
  margin-bottom: 20px;
  padding: 16px;
}

.summary-item {
  min-width: 0;
  padding: 10px 14px;
  border-radius: 16px;
  border: 1px solid rgba(255, 255, 255, 0.85);
  background: rgba(255, 255, 255, 0.52);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.8);
  display: flex;
  flex-direction: column;
  justify-content: center;
}

.summary-label {
  display: block;
  margin-bottom: 4px;
  color: #e64980;
  font-size: 12px;
  font-weight: 800;
}

.summary-item strong {
  color: #c2185b;
  font-size: 22px;
  line-height: 1.2;
}

.select-wrapper {
  position: relative;
  display: flex;
  align-items: center;
}

.sort-select {
  appearance: none;
  -webkit-appearance: none;
  width: 100%;
  min-height: 34px;
  padding: 4px 28px 4px 10px;
  border: 1px solid rgba(255, 153, 204, 0.8);
  border-radius: 11px;
  color: #d81b60;
  background: rgba(255, 255, 255, 0.82);
  font-size: 13px;
  font-weight: 800;
  cursor: pointer;
  outline: none;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}

.sort-select:focus {
  border-color: #ff3385;
  box-shadow: 0 0 0 3px rgba(255, 102, 163, 0.18);
}

.select-arrow {
  position: absolute;
  right: 10px;
  pointer-events: none;
  color: #ff3385;
  font-size: 13px;
  font-weight: 900;
}

.sort-toggle {
  min-height: 40px;
  padding: 8px 14px;
  border-radius: 16px;
  font-size: 13px;
}

.refresh-btn {
  min-height: 38px;
  padding: 7px 16px;
  border-radius: 15px;
  font-size: 13px;
}

/* ==== 多日归档面板与卡片 ==== */
.archive-panel {
  padding: 20px 24px 24px;
}

.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding-bottom: 14px;
  border-bottom: 1px dashed rgba(255, 153, 204, 0.65);
}

.panel-head h2 {
  margin: 0;
  color: #ff2a7f;
  font-size: 1.25rem;
  font-weight: 900;
}

.archive-grid {
  display: grid;
  grid-template-columns: 1fr;
  gap: 14px;
  margin-top: 16px;
}

.archive-card {
  overflow: hidden;
  border: 1.5px solid rgba(255, 255, 255, 0.85);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.56);
  box-shadow:
    0 6px 20px rgba(255, 105, 180, 0.1),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  transition: transform 0.2s ease, box-shadow 0.2s ease, background 0.2s ease, border-color 0.2s ease;
}

.archive-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.76);
  border-color: rgba(255, 153, 204, 0.95);
  box-shadow: 0 10px 26px rgba(255, 105, 180, 0.18);
}

.archive-card.is-expanded {
  background: rgba(255, 255, 255, 0.78);
  border-color: rgba(255, 128, 171, 0.85);
}

.card-main {
  width: 100%;
  min-width: 0;
  display: grid;
  grid-template-columns: 10px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  border: none;
  color: inherit;
  background: transparent;
  cursor: pointer;
  text-align: left;
}

.card-accent {
  width: 10px;
  height: 44px;
  border-radius: 999px;
  background: linear-gradient(180deg, #ff99cc 0%, #ff4d94 100%);
  box-shadow: 0 0 12px rgba(255, 105, 180, 0.35);
}

.group-meta {
  min-width: 0;
  display: grid;
  gap: 5px;
}

.group-title {
  overflow: hidden;
  color: #d81b60;
  font-size: 15px;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.group-subtitle {
  color: #d95d93;
  font-size: 12px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.card-stats {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}

.average-block {
  min-width: 0;
  display: grid;
  gap: 2px;
  text-align: right;
}

.average-label {
  color: #e64980;
  font-size: 11px;
  font-weight: 800;
}

.average-block strong {
  color: #c2185b;
  font-size: 15px;
  font-weight: 900;
  white-space: nowrap;
}

.count-pill,
.expand-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  color: #d81b60;
  background: rgba(255, 230, 240, 0.9);
  border: 1px solid rgba(255, 182, 193, 0.65);
  font-weight: 900;
}

.count-pill {
  min-width: 66px;
  min-height: 28px;
  padding: 0 10px;
  font-size: 12px;
}

.expand-mark {
  width: 28px;
  height: 28px;
  font-size: 17px;
  transition: transform 0.2s ease, background 0.2s ease;
}

.archive-card.is-expanded .expand-mark {
  background: #ff66a3;
  color: #fff;
  border-color: #ff66a3;
}

/* ==== 展开历史明细列表 ==== */
.history-list {
  display: grid;
  gap: 8px;
  padding: 4px 16px 16px 36px;
  border-top: 1px dashed rgba(255, 182, 193, 0.55);
  margin-top: 2px;
  padding-top: 12px;
}

.history-row {
  display: grid;
  grid-template-columns: minmax(110px, 1fr) auto auto;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border-radius: 12px;
  border: 1px solid rgba(255, 255, 255, 0.85);
  background: rgba(255, 240, 247, 0.72);
  transition: background 0.18s ease, transform 0.18s ease;
}

.history-row:hover {
  background: rgba(255, 255, 255, 0.9);
}

.history-row.deleting {
  opacity: 0.55;
}

.history-date {
  color: #b54d7d;
  font-size: 12px;
  font-weight: 800;
}

.history-duration {
  padding: 2px 10px;
  border-radius: 999px;
  background: rgba(255, 230, 240, 0.85);
  color: #c2185b;
  font-size: 13px;
  font-weight: 900;
  white-space: nowrap;
}

.icon-delete {
  min-height: 28px;
  padding: 3px 11px;
  border-radius: 10px;
  font-size: 12px;
  color: #d62850;
  border-color: rgba(255, 143, 171, 0.85);
  background: rgba(255, 224, 231, 0.85);
}

/* ==== 空状态与加载状态 ==== */
.state-panel {
  display: flex;
  min-height: 200px;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: #d95d93;
  font-weight: 900;
}

.state-panel.is-error {
  color: #d62850;
}

.state-symbol {
  display: inline-flex;
  width: 36px;
  height: 36px;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  color: #ff3385;
  background: rgba(255, 230, 240, 0.9);
  border: 1px solid rgba(255, 182, 193, 0.7);
}

.detail-enter-active,
.detail-leave-active {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.detail-enter-from,
.detail-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}

/* ==== 电脑端双列网格适配 (≥ 900px) ==== */
@media (min-width: 900px) {
  .archive-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
    align-items: start;
  }

  .card-main {
    padding: 16px 18px;
  }
}

/* ==== 手机端紧凑美学适配 (≤ 680px) ==== */
@media (max-width: 680px) {
  .archive-page {
    padding-bottom: 32px;
  }

  .page-header {
    width: 94%;
    height: auto;
    min-height: 148px;
    border-radius: 0 0 24px 24px;
    margin-bottom: 16px;
  }

  /* 顶部左右按钮同行，标题居中置下，节省首屏垂直空间 */
  .header-content {
    grid-template-columns: 1fr 1fr;
    gap: 10px;
    padding: 14px 16px 18px;
  }

  .nav-btn {
    justify-self: start;
    min-height: 34px;
    padding: 6px 12px;
    font-size: 12px;
  }

  .danger-btn {
    justify-self: end;
    min-height: 34px;
    padding: 6px 12px;
    font-size: 12px;
  }

  .title-block {
    grid-column: 1 / -1;
    order: 2;
    margin-top: 2px;
  }

  .header-title {
    font-size: 1.7rem;
  }

  .header-subtitle {
    font-size: 0.82rem;
    padding: 3px 10px;
    margin-top: 6px;
  }

  .archive-content {
    width: 94%;
  }

  /* 统计条两行紧凑排布 */
  .summary-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
    padding: 12px;
    margin-bottom: 14px;
  }

  .summary-item {
    padding: 9px 12px;
    border-radius: 14px;
  }

  .summary-item strong {
    font-size: 19px;
  }

  .sort-item {
    grid-column: 1 / 2;
  }

  .sort-toggle {
    grid-column: 2 / 3;
    height: 100%;
    border-radius: 14px;
  }

  .archive-panel {
    padding: 16px 14px 18px;
    border-radius: 22px;
  }

  /* 手机端卡片头部：上方名称，下方指标横排 */
  .card-main {
    grid-template-columns: 8px minmax(0, 1fr);
    gap: 10px;
    padding: 12px;
  }

  .card-accent {
    grid-row: 1 / 3;
    width: 7px;
    height: 100%;
    min-height: 54px;
  }

  .card-stats {
    grid-column: 2 / 3;
    width: 100%;
    justify-content: space-between;
    padding-top: 6px;
    border-top: 1px dashed rgba(255, 182, 193, 0.5);
  }

  .average-block {
    display: inline-flex;
    align-items: baseline;
    gap: 5px;
    text-align: left;
  }

  .average-block strong {
    font-size: 14px;
  }

  .count-pill {
    margin-left: auto;
    min-width: 58px;
    min-height: 24px;
    font-size: 11px;
  }

  .expand-mark {
    width: 26px;
    height: 26px;
    font-size: 16px;
  }

  /* 历史记录明细单行紧凑展示 */
  .history-list {
    padding: 10px 12px 12px;
  }

  .history-row {
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 8px;
    padding: 8px 10px;
  }

  .history-date {
    font-size: 11px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .history-duration {
    font-size: 12px;
    padding: 2px 8px;
  }

  .icon-delete {
    min-height: 26px;
    padding: 2px 8px;
    font-size: 11px;
  }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.archive-page) {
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
html[data-theme="dark"] .archive-page { color: var(--abgi-text); background: var(--abgi-bg-gradient); }
html[data-theme="dark"] .archive-page :is(.ambient-orb, .header-glow) { background: none; box-shadow: none; }
html[data-theme="dark"] .archive-page :is(.page-header, .header-carousel, .glass-panel) {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .archive-page .header-content { text-shadow: none; }
/* 统计和历史记录使用次级底色，悬停与展开状态通过冷蓝边框区分。 */
html[data-theme="dark"] .archive-page :is(.header-subtitle, .summary-item, .archive-card, .history-row, .count-pill, .expand-mark, .history-duration, .state-symbol, .nav-btn, .danger-btn, .refresh-btn, .sort-toggle, .icon-delete) {
  color: var(--abgi-text); background: var(--abgi-surface-2); border-color: var(--abgi-border); box-shadow: none;
}
html[data-theme="dark"] .archive-page :is(.archive-card:hover, .history-row:hover, .nav-btn:hover, .danger-btn:hover, .refresh-btn:hover, .sort-toggle:hover, .icon-delete:hover) {
  background: var(--abgi-surface-hover); border-color: var(--abgi-field-border); box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .archive-page :is(.archive-card.is-expanded, .archive-card.is-expanded .expand-mark, .count-pill, .refresh-btn) { background: var(--abgi-accent-soft); border-color: var(--abgi-field-border); color: var(--abgi-accent-text); }
html[data-theme="dark"] .archive-page :is(.header-title, .panel-head h2, .summary-item strong, .group-title, .average-block strong) { color: var(--abgi-text); }
html[data-theme="dark"] .archive-page :is(.header-kicker, .panel-kicker, .summary-label, .group-subtitle, .average-label, .history-date, .state-panel, .select-arrow) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .archive-page :is(.state-panel.is-error, .danger-btn, .icon-delete) { color: #ff6961; }
html[data-theme="dark"] .archive-page :is(.panel-head, .history-list, .card-stats) { border-color: var(--abgi-separator); }
html[data-theme="dark"] .archive-page .card-accent { background: var(--abgi-accent); box-shadow: none; }
/* 排序字段与焦点环采用全局字段、强调变量。 */
html[data-theme="dark"] .archive-page .sort-select { background: var(--abgi-field); border-color: var(--abgi-field-border); color: var(--abgi-text); }
html[data-theme="dark"] .archive-page .sort-select:focus { border-color: var(--abgi-accent); box-shadow: 0 0 0 2px var(--abgi-accent-soft); }
</style>
