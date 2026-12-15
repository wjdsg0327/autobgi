<template>
  <div class="gitlog-page">
    <header class="page-header">
      <div class="header-carousel" v-if="headerCarouselImages.length > 0">
        <div class="carousel-container">
          <div
            v-for="(image, index) in headerCarouselImages"
            :key="index"
            class="carousel-slide"
            :class="{ active: headerCurrentImageIndex === index }"
          >
            <img :src="image" :alt="'header-bg-' + index" />
          </div>
        </div>
        <div class="carousel-overlay"></div>
      </div>

      <button class="btn home-btn" @click="goHome">
        <span class="icon">🏠</span>
        <span class="text">返回首页</span>
      </button>

      <div class="header-content">
        <div class="title-section">
          <h1 class="main-title">✨ 仓库 Commit 记录 ✨</h1>
        </div>
      </div>
    </header>

    <div class="container">
      <section class="repo-summary">
        <div class="summary-card">
          <span class="summary-icon">🌐</span>
          <div>
            <p class="summary-label">仓库源</p>
            <p class="summary-value">{{ commitMeta.source || '读取中...' }}</p>
          </div>
        </div>
        <div class="summary-card wide">
          <span class="summary-icon">📦</span>
          <div>
            <p class="summary-label">仓库地址</p>
            <p class="summary-value linkish" :title="commitMeta.repoUrl">{{ commitMeta.repoUrl || '-' }}</p>
          </div>
        </div>
        <div class="summary-card">
          <span class="summary-icon">🌿</span>
          <div>
            <p class="summary-label">分支</p>
            <p class="summary-value">{{ commitMeta.branch || '-' }}</p>
          </div>
        </div>
        <button class="btn-refresh" type="button" :disabled="gitLogLoading" @click="loadGitCommits">
          {{ gitLogLoading ? '刷新中...' : '刷新' }}
        </button>
      </section>

      <section class="range-panel" v-if="commitMeta.since || commitMeta.until">
        <span>🕒 统计范围</span>
        <strong>{{ formatRange(commitMeta.since, commitMeta.until) }}</strong>
      </section>

      <section class="filter-panel">
        <div class="filter-item">
          <span class="filter-label">📚 仓库切换:</span>
          <select v-model="selectedRepo" class="custom-select repo-select" :disabled="gitLogLoading" @change="handleRepoChange">
            <option v-for="repo in repoOptions" :key="repo.value" :value="repo.value">
              {{ repo.label }}
            </option>
          </select>
        </div>

        <div class="filter-item">
          <span class="filter-label">👤 作者筛选:</span>
          <select v-model="selectedAuthor" class="custom-select">
            <option value="">全部作者</option>
            <option v-for="author in authorOptions" :key="author" :value="author">
              {{ author }}
            </option>
          </select>
        </div>

        <div class="filter-item grow">
          <span class="filter-label">🔎 提交搜索:</span>
          <input
            v-model.trim="searchKeyword"
            class="custom-input"
            type="search"
            placeholder="搜索提交信息或 hash"
          />
        </div>
      </section>

      <div v-if="gitLogLoading" class="loading-state">
        <div class="spinner"></div>
        <p>正在读取远程 commit...</p>
      </div>

      <div v-else-if="gitLogError" class="error-state">
        <span class="empty-icon">⚠️</span>
        <p>{{ gitLogError }}</p>
        <button class="btn-refresh" type="button" @click="loadGitCommits">重新加载</button>
      </div>

      <div v-else>
        <div v-if="sortedCommits.length === 0" class="empty-state">
          <span class="empty-icon">🍃</span>
          <p>最近七天暂无相关提交记录</p>
        </div>

        <div v-else class="data-wrapper">
          <div class="table-view hidden-mobile">
            <div class="table-wrapper">
              <table>
                <thead>
                  <tr>
                    <th>🔖 Hash</th>
                    <th>📝 提交信息</th>
                    <th @click="sortTable('author')" class="sortable">
                      👤 作者
                      <span :class="['sort-icon', getSortIcon('author')]"></span>
                    </th>
                    <th @click="sortTable('date')" class="sortable">
                      🕒 提交时间
                      <span :class="['sort-icon', getSortIcon('date')]"></span>
                    </th>
                    <th>🔗 操作</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="commit in sortedCommits" :key="commit.sha">
                    <td>
                      <span class="hash-badge">{{ commit.shortSha || shortSha(commit.sha) }}</span>
                    </td>
                    <td class="commit-message" :title="commit.message">
                      <div class="commit-markdown" v-html="renderCommitMarkdown(commit.message)"></div>
                    </td>
                    <td>
                      <span class="author-tag">{{ commit.author || '未知作者' }}</span>
                    </td>
                    <td class="col-date">{{ formatDate(commit.date) }}</td>
                    <td>
                      <button
                        class="btn-action"
                        type="button"
                        :disabled="!commit.htmlUrl"
                        @click="openCommit(commit)"
                      >
                        打开
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div class="card-view hidden-desktop">
            <article
              class="mobile-card"
              v-for="(commit, index) in sortedCommits"
              :key="commit.sha"
              :style="{ '--delay': index * 0.06 + 's' }"
            >
              <div class="card-header">
                <span class="hash-badge">{{ commit.shortSha || shortSha(commit.sha) }}</span>
                <span class="source-pill">{{ formatDate(commit.date) }}</span>
              </div>
              <div class="card-body">
                <div class="card-desc commit-markdown" v-html="renderCommitMarkdown(commit.message)">
                </div>
                <div class="card-row">
                  <span class="row-icon">👤</span>
                  <span class="row-text">{{ commit.author || '未知作者' }}</span>
                </div>
                <div class="card-row">
                  <span class="row-icon">🔖</span>
                  <span class="row-text path">{{ commit.sha }}</span>
                </div>
              </div>
              <div class="card-footer">
                <button
                  class="btn-card-action"
                  type="button"
                  :disabled="!commit.htmlUrl"
                  @click="openCommit(commit)"
                >
                  打开提交详情
                </button>
              </div>
            </article>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { apiMethods } from '../utils/api'
import { marked } from 'marked'
import DOMPurify from 'dompurify'

export default {
  name: 'Gitlog',
  setup() {
    const router = useRouter()
    const commits = ref([])
    const gitLogLoading = ref(true)
    const gitLogError = ref('')
    const currentSort = ref({ key: 'date', asc: false })
    const selectedAuthor = ref('')
    const searchKeyword = ref('')
    const selectedRepo = ref('script')
    const repoOptions = [
      { value: 'script', label: '脚本仓库' },
      { value: 'bgi', label: 'BGI 仓库' }
    ]
    const commitMeta = ref({
      source: '',
      repoUrl: '',
      branch: '',
      since: '',
      until: ''
    })

    const headerCarouselImages = ref([])
    const headerCurrentImageIndex = ref(0)
    let headerCarouselInterval = null

    const getHeaderImages = async () => {
      try {
        const response = await fetch('/api/images')
        if (!response.ok) throw new Error('Failed')
        const data = await response.json()
        headerCarouselImages.value = data.images || []
        if (headerCarouselImages.value.length > 0) startHeaderCarousel()
      } catch (error) {
        headerCarouselImages.value = ['/img/bd.jpg', '/img/ff.png']
        startHeaderCarousel()
      }
    }

    const startHeaderCarousel = () => {
      if (headerCarouselImages.value.length > 1) {
        if (headerCarouselInterval) clearInterval(headerCarouselInterval)
        headerCarouselInterval = setInterval(() => {
          headerCurrentImageIndex.value = (headerCurrentImageIndex.value + 1) % headerCarouselImages.value.length
        }, 7000)
      }
    }

    const goHome = () => {
      router.push('/')
    }

    const normalizeCommit = (commit) => ({
      sha: commit.sha || commit.SHA || '',
      shortSha: commit.shortSha || commit.ShortSHA || shortSha(commit.sha || commit.SHA || ''),
      message: commit.message || commit.Message || '',
      author: commit.author || commit.Author || '',
      date: commit.date || commit.Date || '',
      htmlUrl: commit.htmlUrl || commit.HTMLURL || ''
    })

    const loadGitCommits = async () => {
      try {
        gitLogLoading.value = true
        gitLogError.value = ''
        const response = await apiMethods.getGitCommits(7, selectedRepo.value)
        commits.value = Array.isArray(response.commits) ? response.commits.map(normalizeCommit) : []
        commitMeta.value = {
          source: response.source || '',
          repoUrl: response.repoUrl || '',
          branch: response.branch || '',
          since: response.since || '',
          until: response.until || ''
        }
      } catch (error) {
        console.error('加载真实提交记录失败：', error)
        commits.value = []
        gitLogError.value = error?.msg || error?.message || '加载真实提交记录失败'
      } finally {
        gitLogLoading.value = false
      }
    }

    const handleRepoChange = () => {
      selectedAuthor.value = ''
      searchKeyword.value = ''
      currentSort.value = { key: 'date', asc: false }
      loadGitCommits()
    }

    const authorOptions = computed(() => {
      const authors = new Set()
      for (const commit of commits.value) {
        if (commit.author) authors.add(commit.author)
      }
      return Array.from(authors).sort((a, b) => a.localeCompare(b, 'zh-CN'))
    })

    const filteredCommits = computed(() => {
      const keyword = searchKeyword.value.toLowerCase()
      return commits.value.filter((commit) => {
        if (selectedAuthor.value && commit.author !== selectedAuthor.value) return false
        if (!keyword) return true
        return [
          commit.message,
          commit.sha,
          commit.shortSha,
          commit.author
        ].some((value) => String(value || '').toLowerCase().includes(keyword))
      })
    })

    const sortedCommits = computed(() => {
      return [...filteredCommits.value].sort((a, b) => {
        let valA = a[currentSort.value.key] || ''
        let valB = b[currentSort.value.key] || ''

        if (currentSort.value.key === 'date') {
          valA = new Date(valA).getTime() || 0
          valB = new Date(valB).getTime() || 0
        } else {
          valA = String(valA)
          valB = String(valB)
        }

        if (valA < valB) return currentSort.value.asc ? -1 : 1
        if (valA > valB) return currentSort.value.asc ? 1 : -1
        return 0
      })
    })

    const sortTable = (key) => {
      if (currentSort.value.key === key) {
        currentSort.value.asc = !currentSort.value.asc
      } else {
        currentSort.value.key = key
        currentSort.value.asc = key !== 'date'
      }
    }

    const getSortIcon = (key) => {
      if (currentSort.value.key !== key) return 'sort-default'
      return currentSort.value.asc ? 'sort-asc' : 'sort-desc'
    }

    function shortSha(sha) {
      const value = String(sha || '')
      return value.length > 8 ? value.slice(0, 8) : value
    }

    const formatDate = (value) => {
      if (!value) return '-'
      const date = new Date(value)
      if (Number.isNaN(date.getTime())) return value
      return date.toLocaleString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hour12: false
      })
    }

    const formatRange = (since, until) => {
      return formatDate(since) + ' ~ ' + formatDate(until)
    }

    const renderCommitMarkdown = (message) => {
      const text = String(message || '-')
      try {
        const rawHtml = marked.parseInline ? marked.parseInline(text) : marked.parse(text)
        return DOMPurify.sanitize(rawHtml)
      } catch (error) {
        return DOMPurify.sanitize(text)
      }
    }

    const openCommit = (commit) => {
      if (!commit.htmlUrl) return
      window.open(commit.htmlUrl, '_blank', 'noopener,noreferrer')
    }

    onMounted(() => {
      loadGitCommits()
      getHeaderImages()
    })

    return {
      commits,
      gitLogLoading,
      gitLogError,
      commitMeta,
      selectedAuthor,
      searchKeyword,
      selectedRepo,
      repoOptions,
      authorOptions,
      sortedCommits,
      goHome,
      sortTable,
      getSortIcon,
      shortSha,
      formatDate,
      formatRange,
      renderCommitMarkdown,
      openCommit,
      loadGitCommits,
      handleRepoChange,
      headerCarouselImages,
      headerCurrentImageIndex
    }
  }
}
</script>

<style>
:root {
  --primary-pink: #ff9ecd;
  --dark-pink: #ff6eb4;
  --light-pink: #fff0f6;
  --text-main: #5a5a5a;
  --glass-bg: rgba(255, 255, 255, 0.75);
  --shadow-soft: 0 8px 32px rgba(255, 158, 205, 0.15);
  --radius-lg: 24px;
}

::-webkit-scrollbar {
  width: 8px;
  height: 8px;
}
::-webkit-scrollbar-track {
  background: #fff5f9;
  border-radius: 4px;
}
::-webkit-scrollbar-thumb {
  background: var(--primary-pink);
  border-radius: 4px;
}
::-webkit-scrollbar-thumb:hover {
  background: var(--dark-pink);
}

.gitlog-page {
  min-height: 100vh;
  background-color: #fffafc;
  background-image:
    linear-gradient(rgba(255, 158, 205, 0.1) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 158, 205, 0.1) 1px, transparent 1px);
  background-size: 30px 30px;
  color: var(--text-main);
  font-family: 'Varela Round', sans-serif;
  padding-bottom: 60px;
}

.page-header {
  position: relative;
  height: 260px;
  border-bottom-left-radius: 40px;
  border-bottom-right-radius: 40px;
  overflow: hidden;
  box-shadow: 0 10px 40px rgba(255, 110, 180, 0.2);
  display: flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 30px;
  z-index: 1;
}

.header-carousel {
  position: absolute;
  inset: 0;
  z-index: -1;
}
.carousel-slide {
  position: absolute;
  width: 100%;
  height: 100%;
  opacity: 0;
  transition: opacity 1s ease;
  transform: scale(1.05);
}
.carousel-slide.active {
  opacity: 1;
  transform: scale(1);
  transition: opacity 1s, transform 6s;
}
.carousel-slide img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.carousel-overlay {
  position: absolute;
  inset: 0;
  background: linear-gradient(to bottom, rgba(255,255,255,0.2), rgba(255,240,246,0.95));
  backdrop-filter: blur(1px);
}

.home-btn {
  position: absolute;
  z-index: 1000;
  top: 20px;
  left: 20px;
  background: rgba(255, 255, 255, 0.85);
  backdrop-filter: blur(10px);
  border: 2px solid #fff;
  color: var(--dark-pink);
  padding: 8px 18px;
  border-radius: 30px;
  font-weight: bold;
  cursor: pointer;
  transition: all 0.3s cubic-bezier(0.4, 0, 0.2, 1);
  display: flex;
  align-items: center;
  gap: 6px;
  box-shadow: 0 4px 15px rgba(0,0,0,0.05);
}
.home-btn:hover {
  background: #fff;
  transform: translateY(-2px) scale(1.05);
  box-shadow: 0 0 15px rgba(255, 110, 180, 0.4);
  color: #ff4081;
}
.header-content {
  position: relative;
  z-index: 2;
  text-align: center;
  animation: float 4s ease-in-out infinite;
}
@keyframes float {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-8px); }
}
.main-title {
  font-size: 2.8rem;
  color: var(--dark-pink);
  margin: 0;
  text-shadow: 3px 3px 0px #fff;
  font-weight: 900;
  letter-spacing: 2px;
}
.sub-title {
  font-size: 1rem;
  color: #777;
  margin-top: 8px;
  background: rgba(255,255,255,0.7);
  padding: 4px 16px;
  border-radius: 20px;
  border: 1px solid #fff;
}

.container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 20px;
}

.repo-summary {
  display: grid;
  grid-template-columns: 1fr 2fr 1fr auto;
  gap: 14px;
  margin-bottom: 16px;
  align-items: stretch;
}
.summary-card,
.range-panel,
.filter-panel {
  background: var(--glass-bg);
  border: 1px solid rgba(255,255,255,0.65);
  border-radius: 20px;
  box-shadow: var(--shadow-soft);
  backdrop-filter: blur(12px);
}
.summary-card {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 16px 18px;
}
.summary-icon {
  width: 40px;
  height: 40px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 16px;
  background: #fff;
  box-shadow: inset 0 0 0 1px #ffe0ef;
}
.summary-label {
  margin: 0 0 4px;
  color: var(--dark-pink);
  font-size: 0.82rem;
  font-weight: 700;
}
.summary-value {
  margin: 0;
  color: #555;
  font-weight: 800;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.summary-value.linkish {
  color: #8a4b6b;
}
.range-panel {
  display: flex;
  gap: 10px;
  align-items: center;
  padding: 14px 18px;
  margin-bottom: 16px;
  color: #8a4b6b;
}

.filter-panel {
  display: flex;
  flex-wrap: wrap;
  gap: 20px;
  padding: 20px 24px;
  margin-bottom: 24px;
}
.filter-item {
  display: flex;
  align-items: center;
  gap: 10px;
}
.filter-item.grow {
  flex: 1;
  min-width: 260px;
}
.filter-label {
  color: var(--dark-pink);
  font-weight: 700;
  white-space: nowrap;
}
.custom-select,
.custom-input {
  padding: 8px 16px;
  border-radius: 12px;
  border: 1px solid #ffcce6;
  background: #fff;
  color: #666;
  outline: none;
  transition: all 0.3s;
}
.repo-select {
  min-width: 140px;
}
.custom-input {
  width: 100%;
}
.custom-select:hover,
.custom-select:focus,
.custom-input:hover,
.custom-input:focus {
  border-color: var(--dark-pink);
  box-shadow: 0 0 0 3px rgba(255, 110, 180, 0.1);
}

.btn-refresh,
.btn-action,
.btn-card-action {
  border: 0;
  cursor: pointer;
  border-radius: 14px;
  font-weight: 800;
  transition: all 0.25s ease;
}
.btn-refresh {
  padding: 0 22px;
  background: linear-gradient(135deg, #ff9ecd, #ff6eb4);
  color: #fff;
  min-height: 56px;
  box-shadow: 0 8px 22px rgba(255, 110, 180, 0.25);
}
.btn-refresh:hover:not(:disabled),
.btn-action:hover:not(:disabled),
.btn-card-action:hover:not(:disabled) {
  transform: translateY(-2px);
  filter: brightness(1.03);
}
.btn-refresh:disabled,
.btn-action:disabled,
.btn-card-action:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.loading-state,
.empty-state,
.error-state {
  text-align: center;
  padding: 60px 0;
  color: #aaa;
}
.error-state {
  color: #b76b82;
}
.empty-icon {
  font-size: 2.4rem;
  display: block;
  margin-bottom: 12px;
}
.spinner {
  width: 40px;
  height: 40px;
  border: 4px solid #fff0f6;
  border-top-color: var(--dark-pink);
  border-radius: 50%;
  margin: 0 auto 16px;
  animation: spin 1s linear infinite;
}
@keyframes spin {
  to { transform: rotate(360deg); }
}

.data-wrapper {
  animation: fadeIn 0.4s ease both;
}
@keyframes fadeIn {
  from { opacity: 0; transform: translateY(10px); }
  to { opacity: 1; transform: translateY(0); }
}
.table-wrapper {
  overflow: hidden;
  border-radius: 24px;
  background: #fff;
  box-shadow: var(--shadow-soft);
  border: 1px solid rgba(255,255,255,0.8);
}
table {
  width: 100%;
  border-collapse: collapse;
}
thead {
  background: linear-gradient(135deg, #fff0f6, #ffe3f0);
}
th,
td {
  padding: 16px 18px;
  text-align: left;
  border-bottom: 1px solid #fff0f6;
  vertical-align: middle;
}
th {
  color: var(--dark-pink);
  font-weight: 900;
  white-space: nowrap;
}
tr:hover td {
  background: #fffafd;
}
.sortable {
  cursor: pointer;
  user-select: none;
}
.sort-icon::after {
  display: inline-block;
  margin-left: 6px;
  color: #ff94c4;
}
.sort-default::after { content: '↕'; }
.sort-asc::after { content: '↑'; }
.sort-desc::after { content: '↓'; }
.hash-badge,
.source-pill,
.author-tag {
  display: inline-flex;
  align-items: center;
  border-radius: 999px;
  font-weight: 800;
}
.hash-badge {
  padding: 6px 10px;
  background: #fff0f6;
  color: #c64c89;
  font-family: Consolas, Monaco, monospace;
}
.source-pill {
  padding: 6px 10px;
  background: #fff;
  color: #8a4b6b;
  border: 1px solid #ffe0ef;
  font-size: 0.82rem;
}
.author-tag {
  padding: 6px 12px;
  background: #fff7fb;
  color: #a84f7a;
}
.commit-message {
  max-width: 560px;
  color: #555;
  font-weight: 700;
  line-height: 1.45;
}
.commit-markdown {
  color: inherit;
  line-height: 1.55;
  word-break: break-word;
}
.commit-markdown :deep(p) {
  margin: 0;
}
.commit-markdown :deep(a) {
  color: #d64e91;
  text-decoration: none;
  border-bottom: 1px dashed rgba(214, 78, 145, 0.45);
}
.commit-markdown :deep(a:hover) {
  color: var(--dark-pink);
  border-bottom-style: solid;
}
.commit-markdown :deep(code) {
  padding: 2px 6px;
  border-radius: 8px;
  background: #fff0f6;
  color: #c64c89;
  font-family: Consolas, Monaco, monospace;
  font-size: 0.9em;
}
.commit-markdown :deep(strong) {
  color: #9f3f72;
}
.col-date {
  color: #777;
  white-space: nowrap;
}
.btn-action {
  padding: 8px 14px;
  background: #fff0f6;
  color: var(--dark-pink);
}

.hidden-mobile { display: block; }
.hidden-desktop { display: none; }

.mobile-card {
  background: var(--glass-bg);
  border: 1px solid rgba(255,255,255,0.75);
  border-radius: 22px;
  padding: 18px;
  margin-bottom: 16px;
  box-shadow: var(--shadow-soft);
  animation: cardRise 0.35s ease both;
  animation-delay: var(--delay);
}
@keyframes cardRise {
  from { opacity: 0; transform: translateY(12px); }
  to { opacity: 1; transform: translateY(0); }
}
.card-header,
.card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.card-body {
  padding: 14px 0;
}
.card-row {
  display: flex;
  gap: 8px;
  align-items: center;
  color: #777;
  margin-top: 8px;
}
.row-text.path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: Consolas, Monaco, monospace;
}
.card-desc {
  color: #555;
  font-weight: 800;
  line-height: 1.5;
}
.btn-card-action {
  width: 100%;
  padding: 12px;
  background: linear-gradient(135deg, #ff9ecd, #ff6eb4);
  color: #fff;
}

@media (max-width: 900px) {
  .repo-summary {
    grid-template-columns: 1fr;
  }
  .btn-refresh {
    min-height: 48px;
  }
}

@media (max-width: 768px) {
  .hidden-mobile { display: none; }
  .hidden-desktop { display: block; }
  .page-header { height: 200px; }
  .main-title { font-size: 2rem; }
  .home-btn { top: 15px; left: 15px; padding: 6px 12px; }
  .home-btn .text { display: none; }
  .filter-panel { flex-direction: column; }
  .filter-item,
  .filter-item.grow {
    width: 100%;
    min-width: 0;
    align-items: stretch;
    flex-direction: column;
  }
  .custom-select,
  .custom-input {
    width: 100%;
  }
  .range-panel {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.gitlog-page) {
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
html[data-theme="dark"] .gitlog-page {
  --primary-pink: var(--abgi-accent-text);
  --dark-pink: var(--abgi-accent);
  --light-pink: var(--abgi-accent-soft);
  --text-main: var(--abgi-text);
  --glass-bg: var(--abgi-surface);
  --shadow-soft: var(--abgi-shadow);
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}
/* 页头保留轮播结构，以半透明深灰遮罩统一图片与标题氛围。 */
html[data-theme="dark"] .gitlog-page .page-header { background: var(--abgi-bg-gradient); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .gitlog-page .carousel-overlay { background: var(--abgi-surface-2); }
html[data-theme="dark"] .gitlog-page .main-title { color: var(--abgi-text); text-shadow: none; }
/* 桌面表格、移动卡片和筛选面板采用同一套玻璃表面。 */
html[data-theme="dark"] .gitlog-page :is(.summary-card, .range-panel, .filter-panel, .table-wrapper, .mobile-card) {
  background: var(--abgi-surface);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
/* 次级标签与普通按钮保留层次，输入控件单独使用字段色。 */
html[data-theme="dark"] .gitlog-page :is(.home-btn, .sub-title, .summary-icon, .hash-badge, .source-pill, .author-tag, .btn-action, .btn-refresh, .btn-card-action, .commit-markdown code) {
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
  box-shadow: none;
}
html[data-theme="dark"] .gitlog-page :is(.custom-select, .custom-input) {
  background: var(--abgi-field);
  color: var(--abgi-text);
  border-color: var(--abgi-field-border);
  box-shadow: none;
}
html[data-theme="dark"] .gitlog-page :is(.home-btn:hover, .btn-action:hover:not(:disabled), .btn-refresh:hover:not(:disabled), .btn-card-action:hover:not(:disabled)) { background: var(--abgi-surface-hover); border-color: var(--abgi-accent); }
html[data-theme="dark"] .gitlog-page :is(.custom-select:hover, .custom-select:focus, .custom-input:hover, .custom-input:focus) { border-color: var(--abgi-accent); }
/* 刷新作为主操作使用系统蓝，禁用透明度继续继承原有规则。 */
html[data-theme="dark"] .gitlog-page .btn-refresh { background: var(--abgi-accent); color: var(--abgi-text); }
html[data-theme="dark"] .gitlog-page .btn-refresh:hover:not(:disabled) { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); }
/* 表格分隔、链接和加载状态分别使用分隔线、系统蓝和次文字变量。 */
html[data-theme="dark"] .gitlog-page thead { background: var(--abgi-surface-2); }
html[data-theme="dark"] .gitlog-page tr:hover td { background: var(--abgi-surface-hover); }
html[data-theme="dark"] .gitlog-page :is(th, td) { border-color: var(--abgi-separator); }
html[data-theme="dark"] .gitlog-page :is(.summary-value, .commit-message, .card-desc, .commit-markdown strong) { color: var(--abgi-text); }
html[data-theme="dark"] .gitlog-page :is(.summary-value.linkish, .commit-markdown a, .summary-icon, .hash-badge) { color: var(--abgi-accent-text); }
html[data-theme="dark"] .gitlog-page .commit-markdown a { border-bottom-color: var(--abgi-accent); }
html[data-theme="dark"] .gitlog-page :is(.sub-title, .summary-label, .range-panel, .filter-label, .loading-state, .empty-state, .error-state, .col-date, .card-row),
html[data-theme="dark"] .gitlog-page .sort-icon::after { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .gitlog-page .custom-input::placeholder { color: var(--abgi-text-muted); }
html[data-theme="dark"] .gitlog-page .spinner { border-color: var(--abgi-border); border-top-color: var(--abgi-accent); }
/* 提交列表滚动条采用冷蓝色，轨道保持次级深灰。 */
html[data-theme="dark"] .gitlog-page ::-webkit-scrollbar-track { background: var(--abgi-surface-2); }
html[data-theme="dark"] .gitlog-page ::-webkit-scrollbar-thumb { background: var(--abgi-field-border); }
html[data-theme="dark"] .gitlog-page ::-webkit-scrollbar-thumb:hover { background: var(--abgi-text-muted); }
</style>
