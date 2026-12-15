<template>
  <div class="sakura-container" role="application" aria-label="日志材料统计">
    <!-- 轻量静态樱花波点与柔光背景（无持续重绘动画，长列表滚动更流畅） -->
    <div class="bg-pattern" aria-hidden="true"></div>
    <div class="bg-glow" aria-hidden="true"></div>

    <div class="main-shell">
      <!-- 悬浮玻璃顶栏 -->
      <header class="top-header glass-card">
        <div class="header-left">
          <router-link to="/" class="back-pill-btn" title="返回首页">
            <span>←</span>
            <span>首页</span>
          </router-link>
          <div class="header-title-block">
            <span class="badge-decoration">LOG ANALYZER</span>
            <h1 class="main-title">
              <span>🌸 日志材料统计 ✨</span>
            </h1>
            <p class="subtitle">记录每一份采集与收获 · 点击卡片可展开原始日志明细</p>
          </div>
        </div>

        <div class="header-right">
          <div class="status-pill" :class="chipClass" role="status">
            <span class="status-dot"></span>
            <span>{{ chipText }}</span>
          </div>
        </div>
      </header>

      <!-- 控制筛选玻璃面板 -->
      <section class="control-panel glass-card">
        <div class="control-grid" :class="{ 'has-extra-filters': analysisData.length && !isLoading && !error }">
          <div class="input-group">
            <label class="input-label" for="logSelect">
              <span class="label-icon">📜</span> 选择日志文件
            </label>
            <div class="select-wrapper">
              <select
                id="logSelect"
                v-model="selectedFile"
                class="magic-select"
                :disabled="loadingFiles || !logFiles.length"
                @change="onFileChange"
              >
                <option value="" disabled>请选择日志文件...</option>
                <option v-for="file in logFiles" :key="file" :value="file">{{ file }}</option>
              </select>
              <span class="select-arrow" aria-hidden="true">▾</span>
            </div>
          </div>

          <div v-if="analysisData.length && !isLoading && !error" class="input-group">
            <label class="input-label" for="categorySelect">
              <span class="label-icon">🌷</span> 材料分类
            </label>
            <div class="select-wrapper">
              <select
                id="categorySelect"
                v-model="selectedCategory"
                class="magic-select"
                @change="clearExpanded"
              >
                <option value="">全部分类（{{ analysisData.length }} 种）</option>
                <option v-for="category in categories" :key="category.name" :value="category.name">
                  {{ category.name }}（{{ category.size }} 种）
                </option>
              </select>
              <span class="select-arrow" aria-hidden="true">▾</span>
            </div>
          </div>

          <div v-if="analysisData.length && !isLoading && !error" class="input-group">
            <label class="input-label" for="materialSearch">
              <span class="label-icon">🔎</span> 搜索材料
            </label>
            <div class="search-wrapper">
              <input
                id="materialSearch"
                v-model.trim="searchKeyword"
                type="text"
                class="magic-input"
                placeholder="输入材料或原始名称..."
              />
              <button
                v-if="searchKeyword"
                type="button"
                class="clear-search-btn"
                title="清空搜索"
                @click="searchKeyword = ''"
              >
                ✕
              </button>
            </div>
          </div>
        </div>

        <!-- 数据概览摘要条 -->
        <div v-if="analysisData.length && !isLoading && !error" class="summary-bar">
          <div class="summary-pills">
            <span class="summary-chip">📦 共 <b>{{ analysisData.length }}</b> 种材料</span>
            <span class="summary-chip">🧾 累计 <b>{{ totalCount.toLocaleString('zh-CN') }}</b> 次记录</span>
            <span class="summary-chip is-focus">⭐ 已关注 <b>{{ focusedCount }}</b> 种</span>
            <span v-if="topMaterial" class="summary-chip is-top">👑 榜首：<b>{{ topMaterial.name }}</b>（{{ topMaterial.count }} 次）</span>
          </div>
          <span class="status-hint">💡 点击任意材料卡片查看原始值明细</span>
        </div>
      </section>

      <!-- 主展示区 -->
      <main class="display-area" :aria-busy="isLoading">
        <div v-if="isLoading" class="state-box glass-card loading-state">
          <div class="spinner-ring"></div>
          <p class="state-title">正在解析日志中的材料记录...</p>
          <p class="state-sub">正在整理分类与历史出现次数</p>
        </div>

        <div v-else-if="error" class="state-box glass-card error-state">
          <div class="error-icon">⚠️</div>
          <h3>日志解析失败</h3>
          <p>{{ error }}</p>
          <button type="button" class="retry-btn" @click="retryLoad">重新加载</button>
        </div>

        <div v-else-if="!selectedFile" class="state-box glass-card empty-state">
          <div class="empty-icon">📫</div>
          <p class="state-title">{{ logFiles.length ? '请先在上方选择一份日志' : '暂无日志文件' }}</p>
          <button v-if="!logFiles.length" type="button" class="retry-btn" @click="retryLoad">刷新列表</button>
        </div>

        <div v-else-if="!filteredData.length" class="state-box glass-card empty-state">
          <div class="empty-icon">🔍</div>
          <p class="state-title">{{ analysisData.length ? '没有匹配的材料记录' : '当前日志暂无记录次数达到 10 次的材料' }}</p>
          <button
            v-if="selectedCategory || searchKeyword"
            type="button"
            class="retry-btn"
            @click="resetFilters"
          >
            清空筛选条件
          </button>
        </div>

        <div v-else class="data-grid">
          <article
            v-for="(item, index) in filteredData"
            :key="item.name"
            class="item-card glass-card"
            :class="{
              'rank-1': index === 0,
              'rank-2': index === 1,
              'rank-3': index === 2,
              'is-focused': item.isFocus,
              'is-expanded': expandedItems.has(item.name)
            }"
            @click="toggleRaw(item.name)"
          >
            <div class="rank-badge">NO.{{ index + 1 }}</div>

            <div class="item-body">
              <div class="card-content">
                <div class="info-col name-col">
                  <div class="name-line">
                    <span v-if="index < 3" class="item-icon">{{ getMedal(index) }}</span>
                    <button
                      type="button"
                      class="item-name raw-toggle"
                      :title="item.name"
                      :aria-label="`${expandedItems.has(item.name) ? '收起' : '查看'} ${item.name} 原始值`"
                      :aria-expanded="expandedItems.has(item.name)"
                      :aria-controls="`material-raw-${index}`"
                      @click.stop="toggleRaw(item.name)"
                    >
                      <span>{{ item.name }}</span>
                      <span class="raw-arrow" aria-hidden="true">{{ expandedItems.has(item.name) ? '▴' : '▾' }}</span>
                    </button>
                  </div>
                  <span class="item-category">{{ item.category }}</span>
                </div>

                <div class="count-col">
                  <span class="count-num">{{ item.count }}</span>
                  <span class="count-unit">次记录</span>
                </div>

                <div v-if="!isExcluded(item.name)" class="action-col" @click.stop>
                  <button
                    v-if="!item.isFocus"
                    type="button"
                    class="focus-btn"
                    :disabled="updatingItems.has(item.name)"
                    title="添加到关注列表"
                    :aria-label="`关注 ${item.name}`"
                    @click="addToFocus(item.name)"
                  >
                    {{ updatingItems.has(item.name) ? '⏳' : '⭐' }}
                  </button>
                  <button
                    v-else
                    type="button"
                    class="focused-badge"
                    :disabled="updatingItems.has(item.name)"
                    title="取消关注"
                    :aria-label="`取消关注 ${item.name}`"
                    @click="removeFromFocus(item.name)"
                  >
                    {{ updatingItems.has(item.name) ? '⏳' : '✅' }}
                  </button>
                </div>
              </div>

              <!-- 展开的原始值明细，点击文本不触发收起 -->
              <div
                v-if="expandedItems.has(item.name)"
                :id="`material-raw-${index}`"
                class="raw-values"
                @click.stop
              >
                <span class="raw-label">原始值：</span>
                <template v-if="item.rawItems.length">
                  <span
                    v-for="(raw, rawIndex) in item.rawItems"
                    :key="rawIndex"
                    class="raw-chip"
                  >
                    {{ raw.name }} × {{ raw.count }}
                  </span>
                </template>
                <span v-else class="raw-empty">暂无原始值，请更新服务端后重试</span>
              </div>
            </div>
          </article>
        </div>
      </main>

      <!-- 底部返回首页入口 -->
      <footer class="card-footer">
        <router-link to="/" class="home-btn" title="返回首页">
          <span>🏠</span>
          <span>返回首页</span>
        </router-link>
      </footer>
    </div>
  </div>
</template>

<script>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { apiMethods } from '../utils/api.js'

export default {
  name: 'LogAnalysis',
  setup() {
    const logFiles = ref([])
    const selectedFile = ref('')
    const analysisData = ref([])
    const loadingFiles = ref(false)
    const loading = ref(false)
    const error = ref('')
    const selectedCategory = ref('')
    const searchKeyword = ref('')
    const updatingItems = ref(new Set())
    const expandedItems = ref(new Set())
    let requestId = 0
    let disposed = false

    const isLoading = computed(() => loadingFiles.value || loading.value)
    const sortedData = computed(() => [...analysisData.value].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name, 'zh-CN')))

    const filteredData = computed(() => {
      const kw = searchKeyword.value.trim().toLowerCase()
      return sortedData.value.filter(item => {
        if (selectedCategory.value && item.category !== selectedCategory.value) return false
        if (!kw) return true
        const rawMatch = item.rawItems.some(raw => raw.name.toLowerCase().includes(kw))
        return item.name.toLowerCase().includes(kw) || item.category.toLowerCase().includes(kw) || rawMatch
      })
    })

    const categories = computed(() => {
      const groups = new Map()
      for (const item of analysisData.value) groups.set(item.category, (groups.get(item.category) || 0) + 1)
      return Array.from(groups, ([name, size]) => ({ name, size })).sort((a, b) => {
        if (a.name === '未分类') return 1
        if (b.name === '未分类') return -1
        return a.name.localeCompare(b.name, 'zh-CN')
      })
    })

    const totalCount = computed(() => analysisData.value.reduce((sum, item) => sum + (Number(item.count) || 0), 0))
    const focusedCount = computed(() => analysisData.value.filter(item => item.isFocus).length)
    const topMaterial = computed(() => sortedData.value[0] || null)

    const chipText = computed(() => isLoading.value ? '解析中' : error.value ? '异常' : selectedFile.value ? '就绪' : '待选择')
    const chipClass = computed(() => isLoading.value ? 'chip--loading' : error.value ? 'chip--error' : selectedFile.value ? 'chip--ok' : 'chip--idle')

    const toggleRaw = (name) => {
      const next = new Set(expandedItems.value)
      if (next.has(name)) next.delete(name)
      else next.add(name)
      expandedItems.value = next
    }
    const clearExpanded = () => {
      expandedItems.value = new Set()
    }
    const resetFilters = () => {
      selectedCategory.value = ''
      searchKeyword.value = ''
      clearExpanded()
    }

    const normalizeItem = (item) => ({
      ...item,
      name: String(item.name || ''),
      count: Number(item.count) || 0,
      category: item.category || '未分类',
      isFocus: Boolean(item.isFocus),
      rawItems: Array.isArray(item.rawItems) ? item.rawItems.map(raw => ({ name: String(raw.name || ''), count: Number(raw.count) || 0 })) : []
    })

    const loadAnalysisData = async () => {
      const currentRequest = ++requestId
      const file = selectedFile.value
      analysisData.value = []
      clearExpanded()
      error.value = ''
      loading.value = Boolean(file)
      if (!file) return
      try {
        const data = await apiMethods.getLogAnalysis(file)
        if (disposed || currentRequest !== requestId) return
        if (data != null && !Array.isArray(data)) throw new Error('日志统计返回格式异常')
        analysisData.value = (data || []).map(normalizeItem)
      } catch (err) {
        if (!disposed && currentRequest === requestId) error.value = '读取日志统计失败：' + err.message
      } finally {
        if (!disposed && currentRequest === requestId) loading.value = false
      }
    }

    const loadLogFiles = async () => {
      loadingFiles.value = true
      error.value = ''
      try {
        const response = await apiMethods.getLogFiles()
        if (disposed) return
        logFiles.value = Array.isArray(response.files) ? response.files : []
        selectedFile.value = logFiles.value[0] || ''
        selectedCategory.value = ''
        searchKeyword.value = ''
        await loadAnalysisData()
      } catch (err) {
        if (!disposed) error.value = '加载日志列表失败：' + err.message
      } finally {
        if (!disposed) loadingFiles.value = false
      }
    }

    const onFileChange = () => {
      selectedCategory.value = ''
      searchKeyword.value = ''
      return loadAnalysisData()
    }
    const retryLoad = () => selectedFile.value ? loadAnalysisData() : loadLogFiles()

    const updateFocusState = (materialName, isFocus) => {
      const item = analysisData.value.find(item => item.name === materialName)
      if (item) item.isFocus = isFocus
    }

    const addToFocus = async (materialName) => {
      if (!materialName || updatingItems.value.has(materialName)) return
      updatingItems.value.add(materialName)
      try {
        await apiMethods.addBagStatistics(materialName)
        updateFocusState(materialName, true)
        message.success(`材料「${materialName}」已添加到关注列表`)
      } catch (err) {
        message.error(`添加失败：${err.message}`)
      } finally {
        updatingItems.value.delete(materialName)
      }
    }

    const removeFromFocus = (materialName) => {
      if (!materialName || updatingItems.value.has(materialName)) return
      Modal.confirm({
        title: '确认取消关注',
        content: `取消关注材料「${materialName}」后，该材料的统计记录也会被删除，确定继续吗？`,
        okText: '取消关注',
        cancelText: '保留关注',
        okType: 'danger',
        onOk: async () => {
          if (updatingItems.value.has(materialName)) return
          updatingItems.value.add(materialName)
          try {
            await apiMethods.deleteBagStatistics(materialName)
            updateFocusState(materialName, false)
            message.success(`已取消关注材料「${materialName}」`)
          } catch (err) {
            message.error(`取消关注失败：${err.message}`)
            throw err
          } finally {
            updatingItems.value.delete(materialName)
          }
        }
      })
    }

    const isExcluded = (name) => ['圣遗物', '调查'].includes(name)
    const getMedal = (index) => ['👑', '💎', '🌟'][index] || ''

    onMounted(loadLogFiles)
    onBeforeUnmount(() => {
      disposed = true
      requestId++
    })

    return {
      logFiles,
      selectedFile,
      analysisData,
      loadingFiles,
      isLoading,
      error,
      selectedCategory,
      searchKeyword,
      categories,
      filteredData,
      totalCount,
      focusedCount,
      topMaterial,
      updatingItems,
      expandedItems,
      chipText,
      chipClass,
      toggleRaw,
      clearExpanded,
      resetFilters,
      onFileChange,
      retryLoad,
      addToFocus,
      removeFromFocus,
      isExcluded,
      getMedal
    }
  }
}
</script>

<style scoped>
/* ─── 清透樱花粉玻璃卡片主题变量 ─────────────────── */
.sakura-container {
  --pink: #f45b8f;
  --pink-soft: #ff85ad;
  --pink-bg: #ffedf4;
  --ink-title: #36222c;
  --ink-body: #593a4a;
  --ink-sub: #866374;
  --glass-bg: rgba(255, 255, 255, 0.78);
  --glass-border: rgba(255, 255, 255, 0.94);
  --glass-shadow: 0 8px 24px rgba(235, 95, 148, 0.09);

  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  padding: 16px 0 48px;
  color: var(--ink-title);
  background-color: var(--pink-bg);
  font-family: "PingFang SC", "Microsoft YaHei", "Varela Round", -apple-system, sans-serif;
  overflow-x: hidden;
  -webkit-tap-highlight-color: transparent;
}

.sakura-container *,
.sakura-container *::before,
.sakura-container *::after {
  box-sizing: border-box;
}

button,
select,
input {
  font-family: inherit;
}

/* 静态樱花波点与柔光背景（零性能负担） */
.bg-pattern {
  position: fixed;
  inset: 0;
  background-image: radial-gradient(rgba(244, 91, 143, 0.16) 1.5px, transparent 1.5px);
  background-size: 20px 20px;
  z-index: 0;
  pointer-events: none;
}

.bg-glow {
  position: fixed;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  background:
    radial-gradient(circle at 12% 8%, rgba(255, 179, 209, 0.42), transparent 42%),
    radial-gradient(circle at 88% 22%, rgba(255, 209, 228, 0.45), transparent 45%),
    radial-gradient(circle at 50% 92%, rgba(255, 194, 219, 0.36), transparent 48%);
}

/* 核心玻璃卡片 */
.glass-card {
  background: var(--glass-bg);
  border: 1.5px solid var(--glass-border);
  border-radius: 20px;
  box-shadow:
    var(--glass-shadow),
    inset 0 1px 0 rgba(255, 255, 255, 0.98);
  backdrop-filter: blur(14px) saturate(140%);
  -webkit-backdrop-filter: blur(14px) saturate(140%);
}

.main-shell {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: 1180px;
  margin: 0 auto;
}

/* ─── 悬浮玻璃顶栏 ───────────────────────────────── */
.top-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 14px;
  padding: 16px 20px;
  margin-bottom: 14px;
}

.header-left {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  min-width: 0;
}

.back-pill-btn {
  height: 36px;
  padding: 0 13px;
  border-radius: 12px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  background: rgba(255, 255, 255, 0.88);
  color: var(--pink);
  font-size: 13px;
  font-weight: 700;
  text-decoration: none;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.back-pill-btn:hover {
  transform: translateX(-2px);
  background: #fff;
  border-color: var(--pink);
}

.header-title-block {
  min-width: 0;
}

.badge-decoration {
  display: inline-block;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  font-size: 10px;
  font-weight: 800;
  padding: 2px 10px;
  border-radius: 999px;
  letter-spacing: 1.5px;
  margin-bottom: 4px;
}

.main-title {
  margin: 0 0 3px;
  font-size: clamp(20px, 2.5vw, 25px);
  font-weight: 800;
  color: var(--ink-title);
  line-height: 1.25;
}

.subtitle {
  margin: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-sub);
}

.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 14px;
  border-radius: 999px;
  font-size: 12.5px;
  font-weight: 800;
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(244, 91, 143, 0.22);
  color: var(--ink-body);
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.chip--ok .status-dot {
  background: #22c55e;
  box-shadow: 0 0 6px rgba(34, 197, 94, 0.5);
}

.chip--loading .status-dot {
  background: #f59e0b;
}

.chip--error .status-dot {
  background: #ef4444;
}

.chip--idle .status-dot {
  background: #c4b5bd;
}

/* ─── 控制筛选面板 ───────────────────────────────── */
.control-panel {
  padding: 16px 20px;
  margin-bottom: 16px;
}

.control-grid {
  display: grid;
  grid-template-columns: 1fr;
  gap: 12px;
}

.control-grid.has-extra-filters {
  grid-template-columns: minmax(220px, 1.3fr) minmax(180px, 1fr) minmax(180px, 1fr);
}

.input-group {
  min-width: 0;
}

.input-label {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  font-weight: 800;
  margin-bottom: 6px;
  color: var(--ink-body);
}

.select-wrapper,
.search-wrapper {
  position: relative;
}

.magic-select,
.magic-input {
  width: 100%;
  height: 38px;
  padding: 0 32px 0 13px;
  font-size: 13.5px;
  font-weight: 700;
  border-radius: 12px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  background: rgba(255, 255, 255, 0.9);
  color: var(--ink-title);
  outline: none;
  appearance: none;
  -webkit-appearance: none;
  transition: border-color 0.15s ease, box-shadow 0.15s ease, background 0.15s ease;
}

.magic-select {
  cursor: pointer;
}

.magic-input::placeholder {
  color: #b594a4;
  font-weight: 500;
}

.magic-select:focus,
.magic-input:focus {
  background: #fff;
  border-color: var(--pink);
  box-shadow: 0 0 0 3px rgba(244, 91, 143, 0.14);
}

.magic-select:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.select-arrow {
  position: absolute;
  right: 12px;
  top: 50%;
  transform: translateY(-50%);
  color: var(--pink);
  pointer-events: none;
  font-size: 12px;
  font-weight: 800;
}

.clear-search-btn {
  position: absolute;
  right: 8px;
  top: 50%;
  transform: translateY(-50%);
  width: 22px;
  height: 22px;
  border: none;
  border-radius: 50%;
  background: rgba(244, 91, 143, 0.14);
  color: var(--pink);
  font-size: 11px;
  font-weight: 800;
  cursor: pointer;
  display: grid;
  place-items: center;
}

.summary-bar {
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px dashed rgba(244, 91, 143, 0.22);
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}

.summary-pills {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.summary-chip {
  padding: 3px 11px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid rgba(244, 91, 143, 0.22);
  color: var(--ink-body);
  font-size: 12px;
  font-weight: 700;
}

.summary-chip b {
  color: var(--pink);
  font-weight: 800;
}

.summary-chip.is-focus {
  background: #e2f7ec;
  border-color: rgba(31, 138, 82, 0.24);
  color: #1f8a52;
}

.summary-chip.is-focus b {
  color: #1f8a52;
}

.summary-chip.is-top {
  background: #fef3c7;
  border-color: #fde68a;
  color: #92400e;
}

.summary-chip.is-top b {
  color: #92400e;
}

.status-hint {
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-sub);
}

/* ─── 展示区与自适应玻璃卡片网格 ───────────────────── */
.display-area {
  min-height: 220px;
}

.data-grid {
  display: grid;
  grid-template-columns: 1fr;
  gap: 12px;
  align-items: start;
}

.item-card {
  position: relative;
  display: flex;
  align-items: stretch;
  overflow: hidden;
  padding: 0;
  cursor: pointer;
  transition: transform 0.15s ease, border-color 0.15s ease, background 0.15s ease;
}

.item-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.9);
  border-color: rgba(244, 91, 143, 0.42);
}

.item-card.is-focused {
  background: linear-gradient(145deg, rgba(242, 253, 246, 0.9), rgba(255, 255, 255, 0.88));
  border-color: rgba(34, 197, 94, 0.45);
}

.rank-badge {
  flex: none;
  width: 32px;
  background: rgba(244, 91, 143, 0.14);
  color: var(--pink);
  font-size: 11px;
  font-weight: 800;
  writing-mode: vertical-lr;
  display: flex;
  align-items: center;
  justify-content: center;
  letter-spacing: 1px;
  border-right: 1px solid rgba(244, 91, 143, 0.16);
}

/* 前三名奖牌高亮 */
.rank-1 {
  border-color: rgba(245, 158, 11, 0.55);
  background: linear-gradient(145deg, rgba(255, 251, 235, 0.92), rgba(255, 255, 255, 0.88));
}

.rank-1 .rank-badge {
  background: linear-gradient(180deg, #fbbf24, #f59e0b);
  color: #fff;
  border-right-color: transparent;
}

.rank-2 {
  border-color: rgba(148, 163, 184, 0.55);
}

.rank-2 .rank-badge {
  background: linear-gradient(180deg, #cbd5e1, #94a3b8);
  color: #fff;
  border-right-color: transparent;
}

.rank-3 {
  border-color: rgba(217, 119, 6, 0.45);
}

.rank-3 .rank-badge {
  background: linear-gradient(180deg, #f59e0b, #b45309);
  color: #fff;
  border-right-color: transparent;
}

.item-body {
  flex: 1;
  min-width: 0;
}

.card-content {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 13px 15px;
  gap: 10px;
}

.name-col {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 5px;
}

.name-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  width: 100%;
}

.item-icon {
  font-size: 16px;
  flex: none;
}

.raw-toggle {
  background: none;
  border: 0;
  padding: 0;
  text-align: left;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
}

.raw-toggle:focus-visible {
  outline: 2px solid var(--pink);
  outline-offset: 2px;
  border-radius: 4px;
}

.item-name {
  font-weight: 800;
  font-size: 15px;
  color: var(--ink-title);
  word-break: break-word;
  line-height: 1.35;
}

.raw-arrow {
  color: var(--pink);
  font-size: 12px;
  flex: none;
}

.item-category {
  display: inline-block;
  padding: 1px 8px;
  border-radius: 999px;
  background: rgba(244, 91, 143, 0.1);
  color: var(--ink-sub);
  font-size: 11px;
  font-weight: 700;
}

.count-col {
  flex: none;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  min-width: 56px;
}

.count-num {
  font-size: 21px;
  font-weight: 800;
  color: var(--pink);
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
}

.count-unit {
  font-size: 11px;
  font-weight: 700;
  color: var(--ink-sub);
  margin-top: 2px;
}

.action-col {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  margin-left: 4px;
}

.focus-btn,
.focused-badge {
  width: 34px;
  height: 34px;
  border-radius: 11px;
  font-size: 15px;
  cursor: pointer;
  display: grid;
  place-items: center;
  padding: 0;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.focus-btn {
  border: 1.5px solid rgba(244, 91, 143, 0.35);
  background: rgba(255, 255, 255, 0.9);
  color: var(--pink);
}

.focus-btn:hover:not(:disabled) {
  background: #fff0f6;
  border-color: var(--pink);
  transform: scale(1.06);
}

.focused-badge {
  border: 1px solid rgba(31, 138, 82, 0.25);
  background: #e2f7ec;
  color: #1f8a52;
}

.focused-badge:hover:not(:disabled) {
  background: #ffe4e6;
  border-color: #fecdd3;
  color: #be123c;
  transform: scale(1.06);
}

.focus-btn:disabled,
.focused-badge:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

/* 展开的原始值区域 */
.raw-values {
  margin: 0 15px 13px;
  padding: 10px 12px;
  border-radius: 12px;
  background: rgba(255, 245, 250, 0.85);
  border: 1px dashed rgba(244, 91, 143, 0.32);
  color: var(--ink-body);
  font-size: 12px;
  line-height: 1.7;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  cursor: text;
}

.raw-label {
  font-weight: 800;
  color: var(--pink);
}

.raw-chip {
  padding: 2px 8px;
  border-radius: 8px;
  background: #fff;
  border: 1px solid rgba(244, 91, 143, 0.22);
  font-weight: 700;
  color: var(--ink-body);
}

.raw-empty {
  color: var(--ink-sub);
}

/* ─── 空状态与加载状态 ───────────────────────────── */
.state-box {
  text-align: center;
  padding: 56px 20px;
}

.spinner-ring {
  width: 42px;
  height: 42px;
  margin: 0 auto 14px;
  border-radius: 50%;
  border: 3.5px solid rgba(244, 91, 143, 0.22);
  border-top-color: var(--pink);
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.empty-icon,
.error-icon {
  font-size: 42px;
  margin-bottom: 10px;
}

.state-title,
.state-box h3 {
  margin: 0 0 6px;
  font-size: 16px;
  font-weight: 800;
  color: var(--ink-title);
}

.state-sub,
.state-box p {
  margin: 0;
  font-size: 13px;
  color: var(--ink-sub);
}

.retry-btn {
  margin-top: 14px;
  height: 36px;
  padding: 0 22px;
  border: none;
  border-radius: 999px;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  box-shadow: 0 4px 12px rgba(244, 91, 143, 0.25);
  transition: transform 0.15s ease;
}

.retry-btn:hover {
  transform: translateY(-1px);
}

/* ─── 底部首页入口 ───────────────────────────────── */
.card-footer {
  margin-top: 22px;
  display: flex;
  justify-content: center;
}

.home-btn {
  height: 40px;
  padding: 0 20px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.88);
  border: 1.5px solid rgba(244, 91, 143, 0.28);
  color: var(--pink);
  font-size: 13.5px;
  font-weight: 800;
  text-decoration: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  box-shadow: 0 4px 12px rgba(235, 95, 148, 0.12);
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.home-btn:hover {
  transform: translateY(-2px);
  background: #fff;
  border-color: var(--pink);
}

/* ─── 电脑端多列网格适配 (≥ 768px) ───────────────── */
@media (min-width: 768px) {
  .data-grid {
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 14px;
  }
}

/* ─── 手机端紧凑适配 (≤ 680px) ───────────────────── */
@media (max-width: 680px) {
  .sakura-container {
    padding: 10px 0 36px;
  }

  .main-shell {
    width: 94%;
  }

  .top-header {
    padding: 13px 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .header-left {
    flex-direction: column;
    gap: 10px;
  }

  .control-panel {
    padding: 13px 14px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .control-grid.has-extra-filters {
    grid-template-columns: 1fr;
    gap: 10px;
  }

  .item-card {
    border-radius: 16px;
  }

  .rank-badge {
    width: 26px;
    font-size: 10px;
  }

  .card-content {
    padding: 11px 12px;
    gap: 8px;
  }

  .item-name {
    font-size: 14px;
  }

  .count-num {
    font-size: 18px;
  }

  .raw-values {
    margin: 0 12px 11px;
    padding: 8px 10px;
  }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.sakura-container) {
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
html[data-theme="dark"] .sakura-container {
  --pink: var(--abgi-accent-text);
  --pink-soft: var(--abgi-text-secondary);
  --pink-bg: var(--abgi-accent-soft);
  --ink-title: var(--abgi-text);
  --ink-body: var(--abgi-text);
  --ink-sub: var(--abgi-text-secondary);
  --glass-bg: var(--abgi-surface);
  --glass-border: var(--abgi-border);
  --glass-shadow: var(--abgi-shadow);
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}

/* 原有装饰保持原位，统一由页面冷灰渐变呈现底色。 */
html[data-theme="dark"] .sakura-container .bg-pattern,
html[data-theme="dark"] .sakura-container .bg-glow {
  background: none;
}

/* 内容卡片保留玻璃质感，普通胶囊和操作按钮使用次级面板。 */
html[data-theme="dark"] .sakura-container .glass-card {
  background: var(--abgi-surface);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .sakura-container :is(.back-pill-btn, .status-pill, .summary-chip, .focus-btn, .focused-badge, .raw-chip, .home-btn, .item-category, .raw-values) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  color: var(--abgi-text);
  box-shadow: none;
}

/* 筛选输入控件采用更深的输入底色，选项使用不透明浮层。 */
html[data-theme="dark"] .sakura-container :is(.magic-select, .magic-input) {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
  color: var(--abgi-text);
  box-shadow: none;
}
html[data-theme="dark"] .sakura-container .magic-select option {
  background: var(--abgi-surface-solid);
  color: var(--abgi-text);
}
html[data-theme="dark"] .sakura-container .magic-input::placeholder {
  color: var(--abgi-text-muted);
}

/* 关注、排名和可操作状态统一使用蓝色高亮与细边框。 */
html[data-theme="dark"] .sakura-container :is(.badge-decoration, .summary-chip.is-focus, .summary-chip.is-top, .rank-badge, .rank-1 .rank-badge, .rank-2 .rank-badge, .rank-3 .rank-badge, .clear-search-btn) {
  background: var(--abgi-accent-soft);
  border-color: var(--abgi-border);
  color: var(--abgi-accent-text);
  box-shadow: none;
}
html[data-theme="dark"] .sakura-container :is(.item-card:hover, .item-card.is-focused, .rank-1, .back-pill-btn:hover, .focus-btn:hover:not(:disabled), .focused-badge:hover:not(:disabled), .home-btn:hover) {
  background: var(--abgi-surface-hover);
  border-color: var(--abgi-accent);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .sakura-container :is(.magic-select:focus, .magic-input:focus) {
  border-color: var(--abgi-accent);
  box-shadow: 0 0 0 2px var(--abgi-accent-soft);
}
html[data-theme="dark"] .sakura-container .retry-btn {
  background: var(--abgi-accent);
  color: var(--abgi-text);
  box-shadow: var(--abgi-shadow);
}

/* 汇总数据采用强调文字，分隔线与加载环保持轻盈的冷蓝层次。 */
html[data-theme="dark"] .sakura-container :is(.summary-chip b, .summary-chip.is-focus b, .summary-chip.is-top b) {
  color: var(--abgi-accent-text);
}
html[data-theme="dark"] .sakura-container .summary-bar {
  border-color: var(--abgi-separator);
}
html[data-theme="dark"] .sakura-container .spinner-ring {
  border-color: var(--abgi-border);
  border-top-color: var(--abgi-accent-text);
}
html[data-theme="dark"] .sakura-container .status-dot {
  box-shadow: none;
}
</style>
