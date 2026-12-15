<template>
  <div class="sr-page">
    <!-- 飘落的樱花花瓣 -->
    <div class="petals" aria-hidden="true">
      <span class="petal" v-for="n in 10" :key="n"></span>
    </div>

    <div class="sr-shell">
      <!-- 顶部导航栏 -->
      <header class="sr-topbar glass-card">
        <div class="topbar-l">
          <button class="btn-back" @click="goHome">← 返回首页</button>
          <div class="sr-titles">
            <div class="sr-title">📰 热点周报 ✨</div>
            <div class="sr-sub">Report Center</div>
          </div>
        </div>
        <div class="topbar-r">
          <span class="chip chip-purple">{{ reportCountLabel }}</span>
          <button class="btn-refresh" @click="loadReports" :disabled="loading">
            {{ loading ? '刷新中…' : '🔄 刷新' }}
          </button>
        </div>
      </header>

 

      <!-- 列表面板 -->
      <div class="sr-panel glass-card">
        <div class="panel-head">
          <div class="panel-title">✦ 热点周报列表</div>
          <span v-if="latestGeneratedAtText" class="chip chip-purple-sm">最新生成：{{ latestGeneratedAtText }}</span>
        </div>

        <div v-if="loading" class="center-state">
          <div class="spinner"></div>
          <div class="state-text">祈祷中…</div>
        </div>

        <div v-else-if="reports.length === 0" class="center-state">
          <div class="state-icon">🌸</div>
          <div class="state-text">暂无历史周报数据</div>
        </div>

        <div v-else class="report-list">
          <div
            v-for="record in paginatedReports"
            :key="record.rowKey"
            class="report-card"
          >
            <div class="rc-summary">{{ record.executiveSummary || record.firstSummary || '暂无摘要' }}</div>
            <div v-if="record.reportingPeriodText" class="rc-period">📅 {{ record.reportingPeriodText }}</div>
            <div class="rc-footer">
              <span class="repo-pill">{{ record.repositoryName || '-' }}</span>
              <span class="rc-time">{{ record.generatedAtText || '-' }}</span>
              <button class="btn-view" @click="openDetail(record)">查看详情 →</button>
            </div>
          </div>

          <div v-if="totalPages > 1" class="pagination">
            <button class="pg-btn" :disabled="currentPage <= 1" @click="currentPage--">‹ 上一页</button>
            <span class="pg-info">{{ currentPage }} / {{ totalPages }}</span>
            <button class="pg-btn" :disabled="currentPage >= totalPages" @click="currentPage++">下一页 ›</button>
          </div>
        </div>
      </div>
    </div>

    <!-- 详情弹窗 (自定义，替代 a-modal) -->
    <transition name="modal">
      <div v-if="detailVisible" class="modal-overlay" @click.self="detailVisible = false">
        <div class="modal-box glass-card">
          <div class="modal-hd">
            <div class="modal-htitle">✨ 热点周报详情 ✨</div>
            <button class="btn-close" @click="detailVisible = false">✕</button>
          </div>

          <div v-if="detailRecord" class="modal-body">
            <!-- 摘要卡 -->
            <div class="d-hero glass-inner">
              <div class="d-hero-text">{{ detailRecord.executiveSummary || detailRecord.firstSummary || '暂无摘要' }}</div>
              <div class="d-hero-chips">
                <span class="chip chip-blue">条目 {{ detailRecord.itemCount }}</span>
                <span class="chip chip-green">引用 {{ detailRecord.citationCount }}</span>
                <span v-if="detailRecord.generatedAtText" class="chip chip-purple">📅 {{ detailRecord.generatedAtText }}</span>
                <span v-if="detailRecord.reportingPeriodText" class="chip chip-gold">周期 {{ detailRecord.reportingPeriodText }}</span>
              </div>
            </div>

            <!-- 条目列表 -->
            <div v-if="detailRecord.items.length" class="d-items">
              <div
                v-for="(item, idx) in detailRecord.items"
                :key="`${detailRecord.rowKey}-${idx}`"
                class="d-item glass-inner"
              >
                <div class="d-item-head">
                  <span class="chip chip-pink">{{ item.kind || 'unknown' }}</span>
                  <span class="d-item-idx">#{{ idx + 1 }}</span>
                </div>
                <div class="d-item-summary">{{ item.summary || '暂无内容' }}</div>
                <div v-if="item.whyItMatters" class="d-why">
                  <div class="blk-label">💡意图</div>
                  <div class="blk-text">{{ item.whyItMatters }}</div>
                </div>
                <div v-if="item.citations.length" class="d-cits">
                  <!-- <div class="blk-label">🔗 引用来源</div> -->
                  <div
                    v-for="(cit, ci) in item.citations"
                    :key="`${detailRecord.rowKey}-${idx}-${ci}`"
                    class="cit-card"
                  >
                    <div class="cit-title">
                      <a
                        v-if="cit.url"
                        :href="cit.url"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="cit-link"
                      >{{ cit.title || '未命名引用' }}</a>
                      <span v-else>{{ cit.title || '未命名引用' }}</span>
                    </div>
                    <div class="cit-chips">
                      <!-- <span v-if="cit.tracker" class="chip chip-cyan">{{ cit.tracker }}</span>
                      <span v-if="cit.sourceType" class="chip chip-indigo">{{ cit.sourceType }}</span>
                      <span v-if="cit.lastUpdatedAtText" class="chip chip-gray">{{ cit.lastUpdatedAtText }}</span> -->
                    </div>
            
                    <!-- <div v-if="cit.externalId" class="cit-id">ID：{{ cit.externalId }}</div> -->
                  </div>
                </div>
              </div>
            </div>

            <div v-else class="center-state" style="padding: 32px 0">
              <div class="state-icon">🌸</div>
              <div class="state-text">当前周报没有 items 数据</div>
            </div>
          </div>
        </div>
      </div>
    </transition>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { useRouter } from 'vue-router'
import { apiMethods } from '@/utils/api'

const router = useRouter()
const loading = ref(false)
const reports = ref([])
const detailVisible = ref(false)
const detailRecord = ref(null)

const columns = [
  { title: '周报摘要', dataIndex: 'executiveSummary', key: 'summary', width: '60%' },
  { title: '仓库名称', dataIndex: 'repositoryName', key: 'repositoryName', width: 180 },
  { title: '生成时间', dataIndex: 'generatedAtText', key: 'generatedAt', width: 190 },
  { title: '操作', key: 'actions', width: 100, fixed: 'right' }
]

const normalizeUrl = (value) => {
  const raw = String(value || '').replace(/`/g, '').trim()
  return raw
}

const formatTime = (value) => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return String(value)
  return date.toLocaleString('zh-CN', { hour12: false })
}

const parseReportJson = (value) => {
  if (!value) return {}
  if (typeof value === 'string') {
    try {
      return JSON.parse(value)
    } catch (error) {
      return { raw: value }
    }
  }
  if (typeof value === 'object') return value
  return { raw: value }
}

const normalizeCitation = (citation) => ({
  title: citation?.title || '',
  url: normalizeUrl(citation?.url),
  tracker: citation?.tracker || '',
  externalId: citation?.externalId || '',
  sourceType: citation?.sourceType || '',
  lastUpdatedAt: citation?.lastUpdatedAt || '',
  lastUpdatedAtText: formatTime(citation?.lastUpdatedAt)
})

const normalizeItem = (item) => ({
  kind: item?.kind || '',
  summary: item?.summary || '',
  whyItMatters: item?.whyItMatters || '',
  citations: Array.isArray(item?.citations) ? item.citations.map(normalizeCitation) : []
})

const normalizeRecord = (record, index) => {
  const reportJson = parseReportJson(record?.report_json ?? record?.reportJson ?? record)
  const items = Array.isArray(reportJson?.items) ? reportJson.items.map(normalizeItem) : []
  const citationCount = items.reduce((total, item) => total + item.citations.length, 0)
  const kindList = [...new Set(items.map((item) => item.kind).filter(Boolean))]
  const startsOn = reportJson?.reportingPeriod?.startsOn
  const endsOn = reportJson?.reportingPeriod?.endsOn
  const reportingPeriodText = startsOn || endsOn ? `${formatTime(startsOn) || '-'} ~ ${formatTime(endsOn) || '-'}` : ''
  const generatedAt = reportJson?.generatedAt || record?.generated_at || record?.created_at || ''

  return {
    raw: record,
    reportJson,
    rowKey: record?.id || record?.ID || reportJson?.generatedAt || `stored-report-${index}`,
    repositoryName: record?.repository_id || record?.RepositoryID || '',
    items,
    itemCount: items.length,
    citationCount,
    kindList,
    firstSummary: items[0]?.summary || '',
    executiveSummary: reportJson?.executiveSummary || '',
    generatedAt,
    generatedAtText: formatTime(generatedAt),
    reportingPeriodText,
  }
}

const extractList = (payload) => {
  if (Array.isArray(payload)) return payload
  if (Array.isArray(payload?.data)) return payload.data
  if (Array.isArray(payload?.items)) return payload.items
  return []
}

const loadReports = async () => {
  loading.value = true
  try {
    const res = await apiMethods.getStoredReports()
    const list = extractList(res)
    reports.value = list.map((item, index) => normalizeRecord(item, index))
  } catch (error) {
    reports.value = []
    message.error(error?.error || error?.message || '获取历史周报失败')
  } finally {
    loading.value = false
  }
}

const openDetail = (record) => {
  detailRecord.value = record
  detailVisible.value = true
}

const goHome = () => {
  router.push('/')
}

const totalItems = computed(() => reports.value.reduce((sum, item) => sum + item.itemCount, 0))
const totalCitations = computed(() => reports.value.reduce((sum, item) => sum + item.citationCount, 0))
const reportCountLabel = computed(() => `共 ${reports.value.length} 份周报`)
const latestGeneratedAtText = computed(() => {
  const latest = reports.value
    .map((item) => item.generatedAt)
    .filter(Boolean)
    .sort((a, b) => new Date(b).getTime() - new Date(a).getTime())[0]
  return formatTime(latest)
})

/* ---- 分页 (纯 UI 状态，不影响原有逻辑) ---- */
const currentPage = ref(1)
const pageSize = 8
const totalPages = computed(() => Math.max(1, Math.ceil(reports.value.length / pageSize)))
const paginatedReports = computed(() => {
  const start = (currentPage.value - 1) * pageSize
  return reports.value.slice(start, start + pageSize)
})
watch(reports, () => { currentPage.value = 1 })

onMounted(() => {
  loadReports()
})
</script>

<style scoped>
/* ===== 全局页面 ===== */
.sr-page {
  min-height: 100vh;
  background: #fff0f8;
  background-image: radial-gradient(#ffcce6 1.5px, transparent 1.5px);
  background-size: 20px 20px;
  font-family: 'Comic Sans MS', 'Microsoft YaHei', 'PingFang SC', sans-serif;
  overflow-x: hidden;
}

/* ===== 樱花花瓣动画 ===== */
.petals {
  position: fixed;
  inset: 0;
  pointer-events: none;
  z-index: 0;
  overflow: hidden;
}

.petal {
  position: absolute;
  top: -20px;
  border-radius: 50% 0 50% 0;
  animation: petal-fall linear infinite;
}

.petal:nth-child(1)  { width: 10px; height: 10px; left:  5%; background: rgba(255,182,193,0.75); animation-duration:  7s;  animation-delay:    0s; }
.petal:nth-child(2)  { width:  8px; height:  8px; left: 14%; background: rgba(255,153,204,0.65); animation-duration:  9s;  animation-delay: -2.5s; }
.petal:nth-child(3)  { width: 13px; height: 13px; left: 27%; background: rgba(255,214,231,0.80); animation-duration:  8s;  animation-delay:   -5s; }
.petal:nth-child(4)  { width:  7px; height:  7px; left: 38%; background: rgba(224,179,255,0.70); animation-duration: 11s;  animation-delay:   -1s; }
.petal:nth-child(5)  { width: 11px; height: 11px; left: 51%; background: rgba(255,182,193,0.65); animation-duration:  6.5s;animation-delay: -3.5s; }
.petal:nth-child(6)  { width:  9px; height:  9px; left: 63%; background: rgba(255,153,204,0.75); animation-duration: 10s;  animation-delay:   -7s; }
.petal:nth-child(7)  { width: 12px; height: 12px; left: 73%; background: rgba(255,214,231,0.65); animation-duration:  8.5s;animation-delay:   -4s; }
.petal:nth-child(8)  { width:  8px; height:  8px; left: 83%; background: rgba(201,176,247,0.75); animation-duration:  7.5s;animation-delay: -1.5s; }
.petal:nth-child(9)  { width: 10px; height: 10px; left: 91%; background: rgba(255,182,193,0.80); animation-duration:  9.5s;animation-delay:   -6s; }
.petal:nth-child(10) { width:  6px; height:  6px; left: 45%; background: rgba(255,102,163,0.55); animation-duration: 12s;  animation-delay:   -8s; }

@keyframes petal-fall {
  0%   { opacity: 0;   transform: translateY(0)      rotate(0deg)   translateX(0);    }
  8%   { opacity: 0.85; }
  88%  { opacity: 0.4; }
  100% { opacity: 0;   transform: translateY(110vh)  rotate(540deg) translateX(50px); }
}

/* ===== 页面容器 ===== */
.sr-shell {
  position: relative;
  z-index: 10;
  max-width: 1300px;
  margin: 0 auto;
  padding: 20px 16px 56px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

/* ===== 玻璃卡片 (通用) ===== */
.glass-card {
  background: rgba(255, 255, 255, 0.72);
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border: 1.5px solid rgba(255, 255, 255, 0.88);
  box-shadow: 0 8px 32px rgba(255, 105, 180, 0.14), inset 0 1px 0 rgba(255,255,255,0.55);
  border-radius: 22px;
}

.glass-inner {
  background: rgba(255, 243, 252, 0.65);
  border: 1px solid rgba(255, 182, 210, 0.32);
  border-radius: 18px;
}

/* ===== 顶栏 ===== */
.sr-topbar {
  padding: 16px 22px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
}

.topbar-l,
.topbar-r {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
}

.sr-titles {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sr-title {
  font-size: 26px;
  font-weight: 800;
  background: linear-gradient(135deg, #ff69b4 0%, #9b59b6 100%);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
  line-height: 1.2;
}

.sr-sub {
  font-size: 12px;
  color: #c494d8;
  letter-spacing: 0.06em;
}

/* ===== 按钮 ===== */
.btn-back {
  padding: 8px 18px;
  border-radius: 999px;
  border: none;
  background: rgba(255, 182, 210, 0.28);
  color: #8b3fa0;
  font-size: 14px;
  font-weight: 700;
  cursor: pointer;
  transition: all 0.2s;
  white-space: nowrap;
  font-family: inherit;
}
.btn-back:hover {
  background: rgba(255, 182, 210, 0.52);
  transform: translateX(-2px);
}

.btn-refresh {
  padding: 8px 22px;
  border-radius: 999px;
  border: none;
  background: linear-gradient(135deg, #ff99cc, #ff66a3);
  color: #fff;
  font-size: 14px;
  font-weight: 700;
  cursor: pointer;
  transition: all 0.2s;
  box-shadow: 0 4px 14px rgba(255, 105, 180, 0.38);
  font-family: inherit;
  white-space: nowrap;
}
.btn-refresh:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 7px 20px rgba(255, 105, 180, 0.48);
}
.btn-refresh:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

/* ===== 徽章 / Chip ===== */
.chip {
  display: inline-flex;
  align-items: center;
  padding: 4px 12px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
  line-height: 1.4;
}
.chip-purple    { background: linear-gradient(135deg, #edd5ff, #d8c0f7); color: #6b2fa0; }
.chip-purple-sm { background: linear-gradient(135deg, #edd5ff, #d8c0f7); color: #6b2fa0; font-size: 11px; padding: 3px 10px; }
.chip-blue      { background: linear-gradient(135deg, #c5e0ff, #a8ceff); color: #1a5a9a; }
.chip-green     { background: linear-gradient(135deg, #c5f5d8, #a0eabd); color: #1a6a3a; }
.chip-pink      { background: linear-gradient(135deg, #ffd0e0, #ffb0cc); color: #9a2050; }
.chip-gold      { background: linear-gradient(135deg, #ffeaa8, #ffd870); color: #7a4a00; }
.chip-cyan      { background: linear-gradient(135deg, #b5f0f8, #90e4f3); color: #0a5a6a; }
.chip-indigo    { background: linear-gradient(135deg, #d0d4f8, #b8bdf5); color: #2a2d8a; }
.chip-gray      { background: rgba(180, 180, 200, 0.25); color: #5a5a7a; }

/* ===== 统计卡片 ===== */
.stats-row {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 14px;
}

.stat-card {
  padding: 20px 16px;
  text-align: center;
  transition: transform 0.22s, box-shadow 0.22s;
}
.stat-card:hover {
  transform: translateY(-4px);
  box-shadow: 0 14px 36px rgba(255, 105, 180, 0.22);
}

.stat-label {
  font-size: 13px;
  font-weight: 700;
  color: #a07ab8;
}

.stat-val {
  margin-top: 8px;
  font-size: 34px;
  font-weight: 800;
  background: linear-gradient(135deg, #ff69b4, #9b59b6);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
  line-height: 1.1;
}

/* ===== 面板 ===== */
.sr-panel {
  overflow: hidden;
}

.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  padding: 18px 22px 14px;
  border-bottom: 1px solid rgba(255, 182, 210, 0.28);
}

.panel-title {
  font-size: 17px;
  font-weight: 800;
  color: #7a3fa0;
}

/* ===== 加载 / 空状态 ===== */
.center-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 18px;
  padding: 52px 20px;
}

.spinner {
  width: 44px;
  height: 44px;
  border: 4px solid rgba(255, 182, 210, 0.3);
  border-top-color: #ff69b4;
  border-radius: 50%;
  animation: spin 0.75s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }

.state-icon { font-size: 50px; }
.state-text  { font-size: 15px; color: #a07ab8; font-weight: 700; }

/* ===== 周报卡片列表 ===== */
.report-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 18px 18px;
}

.report-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 16px 18px;
  border-radius: 18px;
  border: 1.5px solid rgba(255, 182, 210, 0.45);
  background: rgba(255, 250, 253, 0.6);
  transition: all 0.2s;
  cursor: default;
}
.report-card:hover {
  background: rgba(255, 240, 252, 0.9);
  border-color: rgba(255, 105, 180, 0.55);
  transform: translateX(3px);
  box-shadow: 0 4px 16px rgba(255, 105, 180, 0.14);
}

.rc-summary {
  font-size: 14px;
  font-weight: 700;
  color: #3d1a4d;
  line-height: 1.7;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.rc-period {
  font-size: 12px;
  color: #b090c8;
}

.rc-footer {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 4px;
}

.repo-pill {
  display: inline-flex;
  align-items: center;
  padding: 4px 13px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  background: linear-gradient(135deg, rgba(255,182,215,0.38), rgba(99,102,241,0.16));
  color: #6b3fa0;
  max-width: 200px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rc-time {
  font-size: 12px;
  color: #9a80b8;
  flex: 1;
  min-width: 120px;
}

.btn-view {
  padding: 6px 16px;
  border-radius: 999px;
  border: none;
  background: linear-gradient(135deg, #e4b8ff, #cc9af5);
  color: #5a1fa0;
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  transition: all 0.2s;
  white-space: nowrap;
  font-family: inherit;
  box-shadow: 0 3px 10px rgba(180, 100, 255, 0.22);
  margin-left: auto;
}
.btn-view:hover {
  background: linear-gradient(135deg, #d8a0ff, #bc84f0);
  transform: scale(1.06);
  box-shadow: 0 5px 16px rgba(180, 100, 255, 0.34);
}

/* ===== 分页 ===== */
.pagination {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 18px;
  padding: 18px 0 6px;
  border-top: 1px solid rgba(255, 182, 210, 0.22);
  margin-top: 6px;
}

.pg-btn {
  padding: 7px 20px;
  border-radius: 999px;
  border: none;
  background: rgba(255, 182, 210, 0.26);
  color: #7a3fa0;
  font-weight: 700;
  font-size: 13px;
  cursor: pointer;
  transition: all 0.2s;
  font-family: inherit;
}
.pg-btn:hover:not(:disabled) { background: rgba(255, 182, 210, 0.5); }
.pg-btn:disabled { opacity: 0.38; cursor: not-allowed; }

.pg-info { font-size: 14px; font-weight: 700; color: #9b70b8; }

/* ===== 弹窗遮罩 ===== */
.modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(55, 15, 75, 0.42);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

/* ===== 弹窗主体 ===== */
.modal-box {
  width: 100%;
  max-width: 900px;
  max-height: 88vh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border-radius: 28px;
}

.modal-hd {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 24px 14px;
  border-bottom: 1px solid rgba(255, 182, 210, 0.32);
  flex-shrink: 0;
  background: linear-gradient(135deg, rgba(255,220,240,0.55), rgba(225,200,255,0.45));
}

.modal-htitle {
  font-size: 20px;
  font-weight: 800;
  background: linear-gradient(135deg, #ff69b4, #9b59b6);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
}

.btn-close {
  width: 34px;
  height: 34px;
  border-radius: 50%;
  border: none;
  background: rgba(255, 182, 210, 0.42);
  color: #8b3fa0;
  font-size: 16px;
  font-weight: 800;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.22s;
  flex-shrink: 0;
  font-family: inherit;
  line-height: 1;
}
.btn-close:hover {
  background: rgba(255, 105, 180, 0.55);
  color: #fff;
  transform: rotate(90deg) scale(1.1);
}

.modal-body {
  overflow-y: auto;
  padding: 20px 22px 24px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  flex: 1;
  overscroll-behavior: contain;
}

.modal-body::-webkit-scrollbar { width: 5px; }
.modal-body::-webkit-scrollbar-track { background: rgba(255,182,210,0.1); border-radius: 3px; }
.modal-body::-webkit-scrollbar-thumb { background: rgba(255,105,180,0.38); border-radius: 3px; }

/* ===== 详情 — 摘要卡 ===== */
.d-hero {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.d-hero-text {
  font-size: 16px;
  font-weight: 700;
  color: #3d1a4d;
  line-height: 1.75;
  white-space: pre-wrap;
  word-break: break-all;
}

.d-hero-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

/* ===== 详情 — 条目 ===== */
.d-items {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.d-item {
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  transition: box-shadow 0.2s;
}
.d-item:hover {
  box-shadow: 0 6px 22px rgba(255, 105, 180, 0.14);
}

.d-item-head {
  display: flex;
  align-items: center;
  gap: 10px;
}

.d-item-idx {
  font-size: 12px;
  color: #c494d8;
  font-weight: 700;
}

.d-item-summary {
  font-size: 14px;
  font-weight: 600;
  color: #3d1a4d;
  line-height: 1.75;
  white-space: pre-wrap;
  word-break: break-all;
}

.d-why,
.d-cits {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.blk-label {
  font-size: 13px;
  font-weight: 800;
  color: #7a3fa0;
}

.blk-text {
  font-size: 13px;
  color: #5a4a7a;
  line-height: 1.75;
  white-space: pre-wrap;
  word-break: break-all;
}

/* ===== 引用卡 ===== */
.cit-card {
  background: rgba(255, 255, 255, 0.75);
  border: 1px solid rgba(255, 182, 210, 0.32);
  border-radius: 14px;
  padding: 13px 15px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  transition: border-color 0.2s;
}
.cit-card:hover { border-color: rgba(255, 105, 180, 0.45); }

.cit-title {
  font-size: 13px;
  font-weight: 700;
  color: #3d1a4d;
  line-height: 1.55;
}

.cit-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.cit-link {
  font-size: 12px;
  color: #1677ff;
  word-break: break-all;
  text-decoration: none;
  line-height: 1.5;
}
.cit-link:hover { text-decoration: underline; color: #4096ff; }

.cit-id {
  font-size: 12px;
  color: #b090c8;
}

/* ===== 弹窗过渡动画 ===== */
.modal-enter-active,
.modal-leave-active {
  transition: opacity 0.26s ease;
}
.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}
.modal-enter-active .modal-box,
.modal-leave-active .modal-box {
  transition: transform 0.26s cubic-bezier(0.34, 1.56, 0.64, 1);
}
.modal-enter-from .modal-box,
.modal-leave-to .modal-box {
  transform: scale(0.88) translateY(24px);
}

/* ===== 移动端适配 ===== */
@media (max-width: 700px) {
  .sr-topbar {
    padding: 14px 16px;
    flex-direction: column;
    align-items: flex-start;
  }

  .sr-title { font-size: 22px; }

  .stats-row {
    gap: 10px;
  }

  .stat-card { padding: 14px 10px; }
  .stat-val  { font-size: 28px; }
  .stat-label { font-size: 11px; }

  .panel-head { padding: 14px 16px 12px; }

  .report-list { padding: 10px 12px 14px; }

  .report-card { padding: 14px 12px; }

  .rc-footer { gap: 8px; }
  .btn-view { margin-left: 0; }

  /* 移动端弹窗从底部弹出 */
  .modal-overlay {
    padding: 0;
    align-items: flex-end;
  }

  .modal-box {
    max-width: 100%;
    max-height: 92vh;
    border-radius: 28px 28px 0 0;
  }

  .modal-body { padding: 16px 16px 24px; }

  .modal-enter-active .modal-box,
  .modal-leave-active .modal-box {
    transition: transform 0.28s cubic-bezier(0.32, 0.72, 0, 1);
  }
  .modal-enter-from .modal-box,
  .modal-leave-to .modal-box {
    transform: translateY(100%);
  }
}

@media (max-width: 420px) {
  .stat-val { font-size: 24px; }
  .stat-label { font-size: 10px; }
  .sr-title { font-size: 19px; }
}
</style>

<style>
/* 液态玻璃周报：深色渐变衬托玻璃面板，保留原有列表与详情动画。 */
html[data-theme="dark"] .sr-page {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-surface-hover: rgba(10, 132, 255, 0.14);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.2);
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .sr-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .sr-page .petal { background: transparent; }
html[data-theme="dark"] .sr-page .glass-card {
  background: var(--abgi-surface); border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .sr-page :is(.glass-inner, .report-card, .cit-card, .chip, .repo-pill, .btn-back, .btn-refresh, .btn-view, .btn-close, .pg-btn) { background: var(--abgi-surface-2); border-color: var(--abgi-border); color: var(--abgi-text); box-shadow: none; }
html[data-theme="dark"] .sr-page :is(.report-card:hover, .cit-card:hover, .stat-card:hover, .d-item:hover, .btn-back:hover, .btn-refresh:hover:not(:disabled), .btn-view:hover, .btn-close:hover, .pg-btn:hover:not(:disabled)) { background: var(--abgi-surface-hover); border-color: var(--abgi-field-border); color: var(--abgi-text); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .sr-page :is(.btn-refresh, .btn-view, .chip, .repo-pill) { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); }
/* 标题与正文按层级显示，页头和分页使用系统蓝分隔线。 */
html[data-theme="dark"] .sr-page :is(.sr-title, .stat-val, .modal-htitle) { background: none; color: var(--abgi-text); -webkit-text-fill-color: var(--abgi-text); }
html[data-theme="dark"] .sr-page :is(.panel-title, .rc-summary, .d-hero-text, .d-item-summary, .blk-label, .cit-title) { color: var(--abgi-text); }
html[data-theme="dark"] .sr-page :is(.sr-sub, .stat-label, .state-text, .rc-period, .rc-time, .pg-info, .d-item-idx, .blk-text, .cit-id) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .sr-page :is(.panel-head, .pagination) { border-color: var(--abgi-separator); }
/* 详情浮层采用实体深色，避免半透明内容叠加后影响阅读。 */
html[data-theme="dark"] .sr-page .modal-overlay { background: rgba(0, 0, 0, 0.55); }
html[data-theme="dark"] .sr-page :is(.modal-box, .modal-hd) { background: var(--abgi-surface-solid); border-color: var(--abgi-border); }
html[data-theme="dark"] .sr-page .cit-link { color: var(--abgi-accent-text); }
html[data-theme="dark"] .sr-page .cit-link:hover { color: var(--abgi-text); }
html[data-theme="dark"] .sr-page .spinner { border-color: var(--abgi-separator); border-top-color: var(--abgi-accent); }
html[data-theme="dark"] .sr-page .modal-body::-webkit-scrollbar-track { background: var(--abgi-surface-2); }
html[data-theme="dark"] .sr-page .modal-body::-webkit-scrollbar-thumb { background: var(--abgi-field-border); }
</style>
