<template>
  <div class="app-container anime-theme">
    <!-- 轻量静态粉色波点与柔光背景（无持续重绘动画，滚动更流畅） -->
    <div class="bg-pattern" aria-hidden="true"></div>
    <div class="bg-glow" aria-hidden="true"></div>

    <!-- 悬浮玻璃顶栏 -->
    <header class="navbar glass-card">
      <div class="nav-content">
        <div class="nav-left">
          <button class="home-pill-btn" title="返回首页" @click="goHome">
            <span class="home-icon">🏰</span>
            <span class="home-text">首页</span>
          </button>
          <div class="title-group">
            <h1 class="app-title">✨ 脚本屋 🌸</h1>
            <span v-if="pluginData.length" class="badge-total">{{ pluginData.length }}</span>
          </div>
        </div>

        <div class="repo-line">
          <span class="source-chip">{{ repoSource || 'HTTP' }}</span>
          <span class="repo-url" :title="repoUrl">{{ repoUrl || '读取仓库中...' }}</span>
        </div>
      </div>

      <div class="filter-bar">
        <div class="search-box">
          <span class="search-icon">🔎</span>
          <input
            v-model="searchText"
            type="text"
            placeholder="搜索脚本名称、文件夹或描述..."
            class="search-input"
          />
          <button v-if="searchText" type="button" class="clear-icon" title="清空搜索" @click="searchText = ''">✕</button>
        </div>

        <div class="tabs" role="tablist" aria-label="脚本状态筛选">
          <button
            type="button"
            class="tab-item"
            :class="{ active: filterTab === 'all' }"
            @click="filterTab = 'all'"
          >
            全部
          </button>
          <button
            type="button"
            class="tab-item"
            :class="{ active: filterTab === 'update' }"
            @click="filterTab = 'update'"
          >
            <span>待升级</span>
            <span v-if="updateCount > 0" class="tab-count">{{ updateCount }}</span>
          </button>
          <button
            type="button"
            class="tab-item"
            :class="{ active: filterTab === 'unknown' }"
            @click="filterTab = 'unknown'"
          >
            未知
          </button>
        </div>
      </div>
    </header>

    <!-- 快捷操作玻璃卡片栏 -->
    <section class="quick-actions">
      <div
        class="action-item glass-card"
        :class="{ 'disabled-action': isGlobalLoading || updateCount === 0 }"
        @click="batchUpdate"
      >
        <div class="action-icon bg-pink">
          <span :class="{ 'loading-spin': isBatchUpdating }">{{ isBatchUpdating ? '🌀' : '🚀' }}</span>
        </div>
        <div class="action-info">
          <span class="action-text">
            {{ isBatchUpdating ? '升级中...' : '一键升级' }}
            <em v-if="updateCount > 0 && !isBatchUpdating" class="action-badge">{{ updateCount }}</em>
          </span>
          <span class="action-sub">{{ updateCount > 0 ? `${updateCount} 个脚本可更新` : '当前均已最新' }}</span>
        </div>
      </div>

      <div
        class="action-item glass-card"
        :class="{ 'disabled-action': isGlobalLoading }"
        @click="!isGlobalLoading && openSubscribeModal()"
      >
        <div class="action-icon bg-purple">🎀</div>
        <div class="action-info">
          <span class="action-text">安装脚本</span>
          <span class="action-sub">搜索并订阅远程仓库</span>
        </div>
      </div>

      <div
        class="action-item glass-card"
        :class="{ 'disabled-action': isGlobalLoading }"
        @click="!isGlobalLoading && loadPluginList()"
      >
        <div class="action-icon bg-blue">
          <span :class="{ 'loading-spin': isRefreshing }">🌀</span>
        </div>
        <div class="action-info">
          <span class="action-text">{{ isRefreshing ? '刷新中...' : '刷新列表' }}</span>
          <span class="action-sub">同步本地与远程版本</span>
        </div>
      </div>
    </section>

    <!-- 主内容列表 -->
    <main class="main-list">
      <div v-if="filteredList.length === 0" class="empty-state glass-card">
        <div class="empty-img">(｡•́︿•̀｡)</div>
        <p class="empty-title">这里空空如也...</p>
        <p class="empty-sub">换个关键词筛选，或点击上方「安装脚本」添加新脚本吧</p>
      </div>

      <div v-else class="script-list">
        <article
          v-for="item in filteredList"
          :key="item.Name"
          class="script-card glass-card"
          :class="{ 'needs-update': item.Mark === '有更新', 'unknown-card': item.Mark === '未知' }"
        >
          <div class="card-main">
            <div class="card-icon" :class="{ 'is-flash': item.Mark === '有更新' }">
              {{ item.Mark === '有更新' ? '⚡' : '📜' }}
            </div>

            <div class="card-info">
              <div class="card-header">
                <h3 class="script-name" :title="item.ChineseName || item.Name">
                  {{ item.ChineseName || item.Name }}
                </h3>
                <span class="tag" :class="tagClass(item.Mark)">{{ item.Mark }}</span>
              </div>

              <div class="script-path" :title="item.Name">📁 {{ item.Name }}</div>

              <div class="card-meta">
                <div class="version-row">
                  <span class="ver-badge cur">v{{ item.NowVersion || '未知' }}</span>
                  <span v-if="item.Mark === '有更新'" class="arrow">➜</span>
                  <span v-if="item.Mark === '有更新'" class="ver-badge new">v{{ item.NewVersion }}</span>
                  <span v-else class="ver-badge">远程 v{{ item.NewVersion || '未知' }}</span>
                </div>
                <div class="time-text">🕒 {{ item.LastUpdated || '暂无更新时间' }}</div>
              </div>

              <p
                v-if="item.Description"
                class="description"
                role="button"
                tabindex="0"
                title="点击查看完整描述"
                @click="openDescModal(item)"
                @keydown.enter.prevent="openDescModal(item)"
                @keydown.space.prevent="openDescModal(item)"
              >
                {{ formatDesc(item.Description) }}
              </p>
            </div>
          </div>

          <div class="card-action">
            <div class="icon-buttons-group">
              <!-- 已识别远程版本的脚本可独立查看近期提交，不依赖脚本 AI。 -->
              <button
                v-if="item.NewVersion && item.NewVersion !== '未知'"
                type="button"
                class="btn-icon btn-icon-details"
                :disabled="isGlobalLoading || isUpdating[item.Name] || isDeleting[item.Name]"
                @click="openUpdateDetails(item, $event)"
              >
                更新详情
              </button>

              <button
                class="btn-icon btn-icon-ai"
                :disabled="Boolean(isUpdating[item.Name] || isDeleting[item.Name])"
                :title="`询问 ${item.ChineseName || item.Name} 的脚本 AI`"
                :aria-label="`询问 ${item.ChineseName || item.Name} 的脚本 AI`"
                @click="openAiDialog(item, $event)"
              >
                <RobotOutlined />
                <span class="ai-label">AI</span>
              </button>

              <button
                class="btn-icon"
                :disabled="isGlobalLoading || isHistoryButtonLoading[item.Name]"
                title="历史版本"
                @click="openHistoryModal(item)"
              >
                <span v-if="isHistoryButtonLoading[item.Name]" class="loading-spin">🌀</span>
                <span v-else>🕰️</span>
              </button>

              <button
                class="btn-icon btn-icon-delete"
                :disabled="isGlobalLoading || isUpdating[item.Name] || isDeleting[item.Name]"
                title="删除脚本"
                @click="deletePlugin(item.Name, item.ChineseName)"
              >
                <span v-if="isDeleting[item.Name]" class="loading-spin">🌀</span>
                <span v-else>🗑️</span>
              </button>
            </div>

            <button
              v-if="item.Mark === '有更新' || isUpdating[item.Name]"
              class="btn-update"
              :disabled="isGlobalLoading || isUpdating[item.Name]"
              @click="updatePlugin(item.Name)"
            >
              <span v-if="isUpdating[item.Name]" class="loading-spin">🌀</span>
              <span>{{ isUpdating[item.Name] ? '升级中...' : '✨ 立即升级' }}</span>
            </button>
          </div>
        </article>
      </div>
    </main>

    <!-- 完整描述玻璃弹窗 -->
    <transition name="pop">
      <div v-if="showDescModal" class="modal-mask" @click.self="closeDescModal">
        <section class="modal-panel glass-modal desc-panel">
          <header class="modal-header">
            <h3>📖 脚本简介</h3>
            <button class="close-btn" title="关闭" @click="closeDescModal">✕</button>
          </header>

          <div class="modal-body desc-modal-body">
            <div class="desc-meta-card">
              <div class="desc-script-title">{{ descModalTitle }}</div>
              <div v-if="descModalPath" class="desc-script-path">📁 {{ descModalPath }}</div>
              <div v-if="descModalSubTitle" class="desc-script-subtitle">✨ {{ descModalSubTitle }}</div>
            </div>

            <div class="desc-full-box">
              {{ descModalContent }}
            </div>
          </div>

          <footer class="modal-footer">
            <button class="btn-cancel" @click="copyDescContent">
              {{ descCopied ? '已复制 ✓' : '📋 复制内容' }}
            </button>
            <button class="btn-confirm" @click="closeDescModal">关闭</button>
          </footer>
        </section>
      </div>
    </transition>

    <!-- 安装脚本玻璃弹窗 -->
    <transition name="pop">
      <div v-if="showModal" class="modal-mask" @click.self="closeSubscribeModal">
        <section class="modal-panel glass-modal">
          <header class="modal-header">
            <h3>📝 安装脚本</h3>
            <button class="close-btn" title="关闭" @click="closeSubscribeModal">✕</button>
          </header>

          <div class="modal-body">
            <p class="input-label">远程脚本搜索</p>
            <label class="input-wrapper">
              <span class="input-icon">🔮</span>
              <input
                ref="subInputRef"
                v-model="subscribeInput"
                type="text"
                class="modal-input"
                placeholder="输入脚本名或功能描述进行搜索..."
                @input="handleSearchInput"
                @focus="showSearchResult = true"
              />
              <span v-if="isSearchingScript" class="loading-indicator loading-spin">🌸</span>
            </label>

            <transition name="fade">
              <div v-if="showSearchResult && searchList.length > 0" class="search-dropdown">
                <button
                  v-for="script in searchList"
                  :key="script.name"
                  type="button"
                  class="search-item"
                  @click="selectScript(script)"
                >
                  <span class="item-name">{{ script.name }}</span>
                  <span class="item-desc">{{ formatDesc(script.description) }}</span>
                </button>
              </div>
            </transition>

            <div class="modal-tips">💡 提示：点击下拉列表自动填入，或直接输入脚本文件夹名称</div>
          </div>

          <footer class="modal-footer">
            <button class="btn-cancel" @click="closeSubscribeModal">再想想</button>
            <button class="btn-confirm" :disabled="!subscribeInput || isSubscribing" @click="confirmSubscribe">
              <span v-if="isSubscribing" class="loading-spin">🌀</span>
              {{ isSubscribing ? '安装中...' : '确认添加 ❤️' }}
            </button>
          </footer>
        </section>
      </div>
    </transition>

    <!-- 历史版本玻璃弹窗 -->
    <transition name="pop">
      <div v-if="showHistoryModal" class="modal-mask" @click.self="closeHistoryModal">
        <section class="modal-panel glass-modal history-panel">
          <header class="modal-header">
            <h3>🕰️ 历史版本</h3>
            <button class="close-btn" title="关闭" @click="closeHistoryModal">✕</button>
          </header>

          <div class="modal-body">
            <div class="history-title">
              <span class="history-title-label">当前脚本：</span>
              <span class="history-title-name">{{ historyChineseName || historyJsName }}</span>
            </div>

            <div v-if="isHistoryLoading" class="history-loading">
              <span class="loading-spin">🌀</span>
              <span>加载历史版本中...</span>
            </div>
            <div v-else-if="historyVersions.length === 0" class="history-empty">暂无历史版本备份</div>
            <div v-else class="history-list">
              <label
                v-for="ver in historyVersions"
                :key="ver"
                class="history-item"
                :class="{ 'is-selected': selectedHistoryVersion === ver }"
              >
                <input v-model="selectedHistoryVersion" type="radio" name="historyVersion" :value="ver" />
                <span class="history-ver">v{{ ver }}</span>
                <span v-if="historyNowVersion && ver === historyNowVersion" class="history-current">当前版本</span>
              </label>
            </div>
          </div>

          <footer class="modal-footer">
            <button class="btn-cancel" @click="closeHistoryModal">关闭</button>
            <button
              class="btn-confirm"
              :disabled="!selectedHistoryVersion || isHistoryRollingBack"
              @click="rollbackSelectedHistoryVersion"
            >
              <span v-if="isHistoryRollingBack" class="loading-spin">🍬</span>
              {{ isHistoryRollingBack ? '回滚中...' : '确认回滚' }}
            </button>
          </footer>
        </section>
      </div>
    </transition>

    <ScriptAiDialog
      :open="showAiDialog"
      :script-name="aiScriptName"
      :display-name="aiScriptChineseName"
      @close="closeAiDialog"
    />

    <!-- 近期提交由独立弹窗打开时查询，保留原有更新、历史与 AI 操作。 -->
    <ScriptUpdateDetails
      :open="showUpdateDetails"
      :script-name="updateDetailsScriptName"
      :display-name="updateDetailsDisplayName"
      @close="closeUpdateDetails"
    />
  </div>
</template>

<script>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { RobotOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import ScriptAiDialog from '@/components/ScriptAiDialog.vue'
import ScriptUpdateDetails from '@/components/ScriptUpdateDetails.vue'

export default {
  name: 'NewJsNames',
  components: {
    RobotOutlined,
    ScriptAiDialog,
    ScriptUpdateDetails
  },
  setup() {
    const router = useRouter()

    const pluginData = ref([])
    const repoSource = ref('')
    const repoUrl = ref('')
    const searchText = ref('')
    const filterTab = ref('all')
    const isRefreshing = ref(false)
    const isBatchUpdating = ref(false)
    const isSubscribing = ref(false)
    const isUpdating = reactive({})
    const isDeleting = reactive({})
    const isHistoryButtonLoading = reactive({})

    // 完整描述弹窗状态
    const showDescModal = ref(false)
    const descModalTitle = ref('')
    const descModalSubTitle = ref('')
    const descModalPath = ref('')
    const descModalContent = ref('')
    const descCopied = ref(false)
    let copyTimer = null

    const showModal = ref(false)
    const subscribeInput = ref('')
    const subInputRef = ref(null)
      const searchList = ref([])
      const showSearchResult = ref(false)
      const isSearchingScript = ref(false)
      let searchTimer = null
      // 远程搜索使用单调代次，旧关键词响应不能覆盖当前结果或加载状态。
      let searchRequestGeneration = 0

      const showHistoryModal = ref(false)
    const isHistoryLoading = ref(false)
    const isHistoryRollingBack = ref(false)
    const historyJsName = ref('')
    const historyChineseName = ref('')
    const historyNowVersion = ref('')
      const historyVersions = ref([])
      const selectedHistoryVersion = ref('')
      // 历史弹窗同时校验请求代次和开启会话，关闭或切换脚本立即使旧请求失效。
      let historyRequestGeneration = 0
      let historyModalSession = 0
      // 中文注释：回滚锁只由拥有当前回滚代次的请求释放，关闭弹窗不提前解锁。
      let historyRollbackGeneration = 0
      let activeHistoryRequestName = ''

    const showAiDialog = ref(false)
    const aiScriptName = ref('')
    const aiScriptChineseName = ref('')
    let aiTriggerElement = null

    // 更新详情按脚本隔离，关闭后把键盘焦点还给对应卡片按钮。
    const showUpdateDetails = ref(false)
    const updateDetailsScriptName = ref('')
    const updateDetailsDisplayName = ref('')
    let updateDetailsTrigger = null

    const isGlobalLoading = computed(() => isRefreshing.value || isBatchUpdating.value || isSubscribing.value)
    const updateCount = computed(() => pluginData.value.filter(item => item.Mark === '有更新').length)

    const lastUpdatedTimestamp = (value) => {
      const normalizedValue = String(value || '').trim().replace(/^(\d{4}-\d{2}-\d{2})\s+/, '$1T')
      const timestamp = Date.parse(normalizedValue)
      return Number.isNaN(timestamp) ? 0 : timestamp
    }

    const filteredList = computed(() => {
      let list = pluginData.value
      if (filterTab.value === 'update') list = list.filter(item => item.Mark === '有更新')
      if (filterTab.value === 'unknown') list = list.filter(item => item.Mark === '未知')

      const key = searchText.value.trim().toLowerCase()
      if (key) {
        list = list.filter(item =>
          String(item.ChineseName || '').toLowerCase().includes(key) ||
          String(item.Name || '').toLowerCase().includes(key) ||
          String(item.Description || '').toLowerCase().includes(key)
        )
      }

      return [...list].sort((a, b) => {
        if (a.Mark === '有更新' && b.Mark !== '有更新') return -1
        if (a.Mark !== '有更新' && b.Mark === '有更新') return 1

        const timeDiff = lastUpdatedTimestamp(b.LastUpdated) - lastUpdatedTimestamp(a.LastUpdated)
        if (timeDiff !== 0) return timeDiff
        return String(a.Name || '').localeCompare(String(b.Name || ''))
      })
    })

    const loadPluginList = async () => {
      if (isRefreshing.value) return
      isRefreshing.value = true
      try {
        const res = await apiMethods.getNewScriptHouseNames()
        pluginData.value = Array.isArray(res.data) ? res.data : []
        repoSource.value = res.source || ''
        repoUrl.value = res.repoUrl || ''
      } catch (e) {
        // 刷新失败保留上次成功结果，提示用户通过刷新列表重试。
        alert('读取失败: ' + (e?.message || e?.msg || e) + '，请点击“刷新列表”重试')
      } finally {
        isRefreshing.value = false
      }
    }

    const updatePlugin = async (name) => {
      if (isGlobalLoading.value || !name) return
      isUpdating[name] = true
      try {
        await apiMethods.updateNewScriptHouseJs(name)
        await loadPluginList()
      } catch (e) {
        alert('更新失败: ' + (e?.message || e?.error || e))
      } finally {
        isUpdating[name] = false
      }
    }

    const batchUpdate = async () => {
      if (isGlobalLoading.value) return
      if (updateCount.value === 0) {
        alert('当前没有需要更新的脚本')
        return
      }
      if (!confirm(`确认更新 ${updateCount.value} 个脚本吗？`)) return

      isBatchUpdating.value = true
      try {
        const res = await apiMethods.batchUpdateNewScriptHouse()
        if (Array.isArray(res.failures) && res.failures.length) {
          alert('部分脚本更新失败:\n' + res.failures.join('\n'))
        } else if (Array.isArray(res.skipped) && res.skipped.length) {
          alert(res.message || ('部分脚本已跳过:\n' + res.skipped.join('\n')))
        } else {
          alert(res.message || '更新成功')
        }
        await loadPluginList()
      } catch (e) {
        alert('批量更新失败: ' + (e?.message || e?.error || e))
      } finally {
        isBatchUpdating.value = false
      }
    }

    const deletePlugin = async (name, chineseName) => {
      if (isGlobalLoading.value || isUpdating[name] || isDeleting[name] || !name) return
      const displayName = chineseName || name
      if (!confirm(`确认删除脚本「${displayName}」吗？`)) return

      isDeleting[name] = true
      try {
        const res = await apiMethods.deleteNewScriptHouseScript(name)
        if (res.code !== 200) throw new Error(res.msg || '删除失败')
        await loadPluginList()
      } catch (e) {
        alert('删除失败: ' + (e?.message || e))
      } finally {
        isDeleting[name] = false
      }
    }

    // 打开完整描述弹窗
    const openDescModal = (item) => {
      if (!item?.Description) return
      const parts = String(item.Description).split('~|~')
      descModalTitle.value = item.ChineseName || item.Name || '脚本简介'
      descModalPath.value = item.ChineseName && item.Name ? item.Name : ''
      descModalSubTitle.value = parts.length > 1 ? parts[0].trim() : ''
      descModalContent.value = (parts.length > 1 ? parts.slice(1).join('~|~') : parts[0]).trim()
      descCopied.value = false
      showDescModal.value = true
    }

    const closeDescModal = () => {
      showDescModal.value = false
      descCopied.value = false
    }

    const copyDescContent = async () => {
      if (!descModalContent.value) return
      try {
        await navigator.clipboard.writeText(descModalContent.value)
        descCopied.value = true
        if (copyTimer) clearTimeout(copyTimer)
        copyTimer = setTimeout(() => {
          descCopied.value = false
        }, 1800)
      } catch {
        alert('复制失败，请手动选中文本复制')
      }
    }

    const openSubscribeModal = () => {
      if (isGlobalLoading.value) return
      invalidateScriptSearchRequest()
      subscribeInput.value = ''
      searchList.value = []
      showSearchResult.value = false
      showModal.value = true
      nextTick(() => subInputRef.value?.focus())
    }

    const closeSubscribeModal = () => {
      // 关闭弹窗立即令在途搜索失效，迟到响应不得重新显示结果。
      invalidateScriptSearchRequest()
      showModal.value = false
      searchList.value = []
      showSearchResult.value = false
    }

    // 取消定时器并推进代次，供打开、关闭、清空和选择搜索结果复用。
    const invalidateScriptSearchRequest = () => {
      searchRequestGeneration += 1
      if (searchTimer) clearTimeout(searchTimer)
      searchTimer = null
      isSearchingScript.value = false
    }

    const handleSearchInput = () => {
      invalidateScriptSearchRequest()
      const query = subscribeInput.value.trim()
      if (!query) {
        searchList.value = []
        showSearchResult.value = false
        return
      }

      const requestGeneration = searchRequestGeneration
      searchTimer = setTimeout(async () => {
        if (requestGeneration !== searchRequestGeneration || !showModal.value) return
        isSearchingScript.value = true
        try {
          const res = await apiMethods.getNewScriptHouseScripts(query)
          if (requestGeneration !== searchRequestGeneration || !showModal.value) return
          searchList.value = res.code === 200 ? (res.data || []) : []
          showSearchResult.value = true
        } catch (e) {
          if (requestGeneration === searchRequestGeneration && showModal.value) console.error('搜索失败', e)
        } finally {
          // 只有当前代次才能结束当前请求的加载状态。
          if (requestGeneration === searchRequestGeneration) isSearchingScript.value = false
        }
      }, 300)
    }

    const selectScript = (script) => {
      invalidateScriptSearchRequest()
      subscribeInput.value = script.name
      showSearchResult.value = false
    }

    const confirmSubscribe = async () => {
      const scriptName = subscribeInput.value.trim()
      if (!scriptName || isSubscribing.value) return
      isSubscribing.value = true
      try {
        const res = await apiMethods.subscribeNewScriptHouseScript(scriptName)
        if (res.success !== true) throw new Error(res.error || res.message || '安装失败')
        alert(res.message || '安装成功')
        closeSubscribeModal()
        await loadPluginList()
      } catch (e) {
        alert('安装失败: ' + (e?.message || e?.error || e))
      } finally {
        isSubscribing.value = false
      }
    }

    const openHistoryModal = async (item) => {
      if (isGlobalLoading.value || !item?.Name) return
      invalidateHistoryModalRequest()
      const modalSession = historyModalSession
      const requestGeneration = ++historyRequestGeneration
      historyJsName.value = item.Name
      historyChineseName.value = item.ChineseName || ''
      historyNowVersion.value = item.NowVersion || ''
      historyVersions.value = []
      selectedHistoryVersion.value = ''
      showHistoryModal.value = true
      isHistoryLoading.value = true
      isHistoryButtonLoading[item.Name] = true
      activeHistoryRequestName = item.Name
      const isCurrentHistoryRequest = () => modalSession === historyModalSession
        && requestGeneration === historyRequestGeneration
        && showHistoryModal.value
        && historyJsName.value === item.Name
      try {
        const res = await apiMethods.getNewScriptHouseHistory(item.Name)
        if (!isCurrentHistoryRequest()) return
        if (res?.success !== true) throw new Error(res?.message || '获取历史版本失败')
        historyVersions.value = Array.isArray(res.versions) ? res.versions : []
        selectedHistoryVersion.value = historyVersions.value[0] || ''
      } catch (e) {
        if (isCurrentHistoryRequest()) alert('获取历史版本失败: ' + (e?.message || e))
      } finally {
        // 旧弹窗请求的 finally 不得关闭新脚本的加载状态。
        if (isCurrentHistoryRequest()) {
          isHistoryLoading.value = false
          isHistoryButtonLoading[item.Name] = false
          activeHistoryRequestName = ''
        }
      }
    }

    // 关闭弹窗或切换脚本时立即推进会话，清理旧脚本的按钮加载状态。
    const invalidateHistoryModalRequest = () => {
      historyModalSession += 1
      historyRequestGeneration += 1
      if (activeHistoryRequestName) isHistoryButtonLoading[activeHistoryRequestName] = false
      activeHistoryRequestName = ''
      isHistoryLoading.value = false
    }

    const closeHistoryModal = () => {
      invalidateHistoryModalRequest()
      showHistoryModal.value = false
      historyVersions.value = []
      selectedHistoryVersion.value = ''
      historyJsName.value = ''
      historyChineseName.value = ''
      historyNowVersion.value = ''
    }

    const rollbackSelectedHistoryVersion = async () => {
      if (!historyJsName.value || !selectedHistoryVersion.value || isHistoryRollingBack.value) return
      const displayName = historyChineseName.value || historyJsName.value
      if (!confirm(`确认将「${displayName}」回滚到 v${selectedHistoryVersion.value} 吗？`)) return

      const requestSessionId = historyModalSession
      const requestScriptName = historyJsName.value
      const requestVersion = selectedHistoryVersion.value
      const rollbackGeneration = ++historyRollbackGeneration
      isHistoryRollingBack.value = true
      try {
        const res = await apiMethods.rollbackNewScriptHouseHistory({
          version: requestVersion,
          jsName: requestScriptName
        })
        if (res?.success !== true) throw new Error(res?.message || '回滚失败')
        // 中文注释：迟到回滚响应只刷新列表，不提示或关闭后来打开的历史弹窗。
        const isCurrentRollback = requestSessionId === historyModalSession
          && showHistoryModal.value
          && historyJsName.value === requestScriptName
        if (isCurrentRollback) {
          alert(res.message || '回滚成功')
          closeHistoryModal()
        }
        await loadPluginList()
      } catch (e) {
        if (requestSessionId === historyModalSession && showHistoryModal.value && historyJsName.value === requestScriptName) {
          alert('回滚失败: ' + (e?.message || e))
        }
      } finally {
        // 中文注释：仅当前回滚请求可解除锁，旧请求不能覆盖后续回滚状态。
        if (rollbackGeneration === historyRollbackGeneration) isHistoryRollingBack.value = false
      }
    }

    const openAiDialog = (item, event) => {
      if (!item?.Name || isUpdating[item.Name] || isDeleting[item.Name]) return
      aiTriggerElement = event?.currentTarget || null
      aiScriptName.value = item.Name
      aiScriptChineseName.value = item.ChineseName || item.Name
      showAiDialog.value = true
    }

    const closeAiDialog = () => {
      showAiDialog.value = false
      nextTick(() => {
        if (aiTriggerElement?.isConnected) aiTriggerElement.focus()
      })
    }

    // 查看详情只读取仓库近期提交，升级仍使用卡片原来的操作入口。
    const openUpdateDetails = (item, event) => {
      if (!item?.Name || isGlobalLoading.value || isUpdating[item.Name] || isDeleting[item.Name]) return
      updateDetailsTrigger = event?.currentTarget || null
      updateDetailsScriptName.value = item.Name
      updateDetailsDisplayName.value = item.ChineseName || item.Name
      showUpdateDetails.value = true
    }

    const closeUpdateDetails = () => {
      showUpdateDetails.value = false
      nextTick(() => {
        if (updateDetailsTrigger?.isConnected) updateDetailsTrigger.focus()
      })
    }

    const formatDesc = (desc) => {
      if (!desc) return ''
      const parts = String(desc).split('~|~')
      return parts.length > 1 ? parts[1] : parts[0]
    }

    const tagClass = (mark) => {
      if (mark === '有更新') return 'tag-update'
      if (mark === '未知') return 'tag-unknown'
      return 'tag-ok'
    }

    onMounted(loadPluginList)
    onUnmounted(() => {
      invalidateScriptSearchRequest()
      invalidateHistoryModalRequest()
      if (copyTimer) clearTimeout(copyTimer)
    })

    return {
      pluginData,
      repoSource,
      repoUrl,
      searchText,
      filterTab,
      filteredList,
      updateCount,
      isRefreshing,
      isBatchUpdating,
      isGlobalLoading,
      isUpdating,
      isDeleting,
      isHistoryButtonLoading,
      showDescModal,
      descModalTitle,
      descModalSubTitle,
      descModalPath,
      descModalContent,
      descCopied,
      openDescModal,
      closeDescModal,
      copyDescContent,
      showModal,
      subscribeInput,
      subInputRef,
      searchList,
      showSearchResult,
      isSearchingScript,
      isSubscribing,
      showHistoryModal,
      isHistoryLoading,
      isHistoryRollingBack,
      historyJsName,
      historyChineseName,
      historyNowVersion,
      historyVersions,
      selectedHistoryVersion,
      showAiDialog,
      aiScriptName,
      aiScriptChineseName,
      loadPluginList,
      updatePlugin,
      batchUpdate,
      deletePlugin,
      openSubscribeModal,
      closeSubscribeModal,
      handleSearchInput,
      selectScript,
      confirmSubscribe,
      openHistoryModal,
      closeHistoryModal,
      rollbackSelectedHistoryVersion,
      openAiDialog,
      closeAiDialog,
      showUpdateDetails,
      updateDetailsScriptName,
      updateDetailsDisplayName,
      openUpdateDetails,
      closeUpdateDetails,
      formatDesc,
      tagClass,
      goHome: () => router.push('/')
    }
  }
}
</script>

<style scoped>
/* ==== 清透樱花粉玻璃卡片变量 ==== */
.app-container {
  --pink: #f45b8f;
  --pink-soft: #ff85ad;
  --pink-bg: #ffedf4;
  --ink-title: #36222c;
  --ink-body: #593a4a;
  --ink-sub: #866374;
  --glass-bg: rgba(255, 255, 255, 0.74);
  --glass-border: rgba(255, 255, 255, 0.92);
  --glass-shadow: 0 8px 24px rgba(235, 95, 148, 0.09);
  --maxw: 1180px;
  --gap-safe: env(safe-area-inset-bottom);

  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  background-color: var(--pink-bg);
  font-family: "PingFang SC", "Microsoft YaHei", "Varela Round", sans-serif;
  color: var(--ink-title);
  padding-top: 12px;
  padding-bottom: calc(32px + var(--gap-safe));
  overflow-x: hidden;
  -webkit-tap-highlight-color: transparent;
}

.app-container *,
.app-container *::before,
.app-container *::after {
  box-sizing: border-box;
}

button {
  font-family: inherit;
}

/* ==== 静态樱花波点与柔光背景 ==== */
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

/* ==== 核心玻璃卡片样式 ==== */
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

/* ==== 悬浮玻璃顶栏 ==== */
.navbar {
  position: sticky;
  top: 10px;
  z-index: 100;
  width: 92%;
  max-width: var(--maxw);
  margin: 0 auto 14px;
  padding: 14px 18px;
}

.nav-content {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 12px;
}

.nav-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.home-pill-btn {
  height: 34px;
  padding: 0 12px;
  border-radius: 12px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  background: rgba(255, 255, 255, 0.85);
  color: var(--pink);
  font-size: 13px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  cursor: pointer;
  white-space: nowrap;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.home-pill-btn:hover {
  transform: translateY(-1px);
  background: #fff;
  border-color: var(--pink);
}

.home-icon {
  font-size: 14px;
  line-height: 1;
}

.title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.app-title {
  margin: 0;
  font-size: 20px;
  font-weight: 800;
  color: var(--ink-title);
  line-height: 1.2;
  white-space: nowrap;
}

.badge-total {
  font-size: 12px;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  padding: 2px 9px;
  border-radius: 999px;
  font-weight: 700;
}

.repo-line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  max-width: 100%;
  padding: 4px 11px 4px 5px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(244, 91, 143, 0.2);
}

.source-chip {
  flex: none;
  background: var(--pink);
  color: #fff;
  font-size: 11px;
  line-height: 1;
  padding: 4px 8px;
  border-radius: 999px;
  font-weight: 700;
}

.repo-url {
  min-width: 0;
  max-width: 380px;
  color: var(--ink-sub);
  font-size: 12px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* ==== 搜索与筛选栏 ==== */
.filter-bar {
  display: flex;
  align-items: center;
  gap: 10px;
}

.search-box {
  flex: 1;
  min-width: 0;
  background: rgba(255, 255, 255, 0.86);
  border: 1px solid rgba(244, 91, 143, 0.25);
  border-radius: 13px;
  display: flex;
  align-items: center;
  padding: 0 12px;
  height: 38px;
  transition: border-color 0.15s ease, box-shadow 0.15s ease, background 0.15s ease;
}

.search-box:focus-within {
  background: #fff;
  border-color: var(--pink);
  box-shadow: 0 0 0 3px rgba(244, 91, 143, 0.14);
}

.search-input,
.modal-input {
  width: 100%;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--ink-title);
  font-weight: 600;
}

.search-input {
  font-size: 13.5px;
  margin-left: 8px;
}

.search-input::placeholder,
.modal-input::placeholder {
  color: #b594a4;
  font-weight: 500;
}

.clear-icon {
  border: none;
  background: rgba(244, 91, 143, 0.12);
  color: var(--pink);
  width: 20px;
  height: 20px;
  border-radius: 50%;
  font-size: 11px;
  font-weight: 700;
  display: grid;
  place-items: center;
  cursor: pointer;
  flex: none;
}

.tabs {
  display: flex;
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(244, 91, 143, 0.2);
  border-radius: 13px;
  padding: 3px;
  flex: none;
}

.tab-item {
  border: none;
  background: transparent;
  padding: 0 14px;
  font-size: 13px;
  color: var(--ink-sub);
  border-radius: 10px;
  height: 30px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  transition: background 0.15s ease, color 0.15s ease;
  cursor: pointer;
}

.tab-item:hover:not(.active) {
  color: var(--pink);
  background: rgba(255, 255, 255, 0.8);
}

.tab-item.active {
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  box-shadow: 0 3px 8px rgba(244, 91, 143, 0.24);
}

.tab-count {
  padding: 1px 6px;
  border-radius: 999px;
  font-size: 11px;
  background: rgba(255, 255, 255, 0.28);
  color: #fff;
  line-height: 1.2;
}

/* ==== 快捷操作玻璃卡片栏 ==== */
.quick-actions {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: var(--maxw);
  margin: 0 auto 16px;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.action-item {
  padding: 12px 16px;
  border-radius: 18px;
  display: flex;
  align-items: center;
  gap: 12px;
  cursor: pointer;
  transition: transform 0.15s ease, border-color 0.15s ease, background 0.15s ease;
}

.action-item:hover:not(.disabled-action) {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.88);
  border-color: rgba(244, 91, 143, 0.36);
}

.action-item:active:not(.disabled-action) {
  transform: scale(0.985);
}

.disabled-action {
  opacity: 0.55;
  cursor: not-allowed;
}

.action-icon {
  flex: none;
  width: 40px;
  height: 40px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  border: 1px solid #fff;
}

.bg-pink {
  background: linear-gradient(135deg, #ffd1e3 0%, #ffaccb 100%);
}

.bg-purple {
  background: linear-gradient(135deg, #ead7ff 0%, #f9cae8 100%);
}

.bg-blue {
  background: linear-gradient(135deg, #d3f1ff 0%, #d8e5ff 100%);
}

.action-info {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.action-text {
  font-size: 14px;
  font-weight: 800;
  color: var(--ink-title);
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}

.action-badge {
  font-style: normal;
  font-size: 11px;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--pink);
  color: #fff;
  line-height: 1.3;
}

.action-sub {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ink-sub);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* ==== 主列表与玻璃卡片网格 ==== */
.main-list {
  position: relative;
  z-index: 1;
  width: 92%;
  max-width: var(--maxw);
  margin: 0 auto;
}

.empty-state {
  text-align: center;
  padding: 60px 20px;
}

.empty-img {
  font-size: 48px;
  color: var(--pink-soft);
  margin-bottom: 10px;
}

.empty-title {
  margin: 0 0 6px;
  font-size: 16px;
  font-weight: 800;
  color: var(--ink-title);
}

.empty-sub {
  margin: 0;
  font-size: 13px;
  color: var(--ink-sub);
}

.script-list {
  display: grid;
  grid-template-columns: 1fr;
  gap: 14px;
}

.script-card {
  position: relative;
  overflow: hidden;
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  transition: transform 0.15s ease, border-color 0.15s ease, background 0.15s ease;
}

.script-card:hover {
  transform: translateY(-2px);
  background: rgba(255, 255, 255, 0.86);
  border-color: rgba(244, 91, 143, 0.36);
}

.script-card.needs-update {
  background: linear-gradient(155deg, rgba(255, 248, 251, 0.88), rgba(255, 232, 242, 0.78));
  border-color: rgba(244, 91, 143, 0.45);
}

.script-card.needs-update::before,
.script-card.unknown-card::before {
  content: "";
  position: absolute;
  top: 0;
  left: 0;
  width: 4px;
  height: 100%;
}

.script-card.needs-update::before {
  background: linear-gradient(180deg, #ff7aa8, #f45b8f);
}

.script-card.unknown-card::before {
  background: #cbb6c0;
}

.card-main {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.card-icon {
  flex: none;
  width: 42px;
  height: 42px;
  background: rgba(255, 255, 255, 0.88);
  border-radius: 13px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  border: 1px solid rgba(244, 91, 143, 0.2);
}

.card-icon.is-flash {
  background: #fff0f6;
  border-color: rgba(244, 91, 143, 0.4);
}

.card-info {
  flex: 1;
  min-width: 0;
}

.card-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 4px;
}

.script-name {
  margin: 0;
  font-size: 16px;
  font-weight: 800;
  color: var(--ink-title);
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.script-path {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ink-sub);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  margin-bottom: 8px;
}

.card-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 6px 10px;
}

.version-row {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
  font-size: 12px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  background: rgba(255, 255, 255, 0.84);
  border: 1px solid rgba(244, 91, 143, 0.2);
  padding: 3px 9px;
  border-radius: 9px;
}

.ver-badge {
  color: var(--ink-body);
  font-weight: 600;
}

.ver-badge.new {
  color: var(--pink);
  font-weight: 800;
}

.arrow {
  color: var(--pink-soft);
  font-weight: 800;
}

.time-text {
  font-size: 11.5px;
  color: var(--ink-sub);
  font-weight: 600;
}

/* 可点击的描述摘要 */
.description {
  margin: 10px 0 0;
  padding: 8px 10px;
  border-radius: 11px;
  background: rgba(255, 255, 255, 0.65);
  border: 1px solid rgba(255, 255, 255, 0.9);
  color: var(--ink-body);
  font-size: 12.5px;
  line-height: 1.55;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
}

.description:hover,
.description:focus-visible {
  background: rgba(255, 255, 255, 0.95);
  border-color: rgba(244, 91, 143, 0.42);
  color: var(--ink-title);
  outline: none;
}

.description:active {
  transform: scale(0.995);
}

.tag {
  flex: none;
  font-size: 11px;
  padding: 2px 9px;
  border-radius: 999px;
  font-weight: 700;
  white-space: nowrap;
}

.tag-update {
  color: #fff;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
}

.tag-ok {
  color: #1f8a52;
  background: rgba(226, 247, 236, 0.92);
  border: 1px solid rgba(31, 138, 82, 0.25);
}

.tag-unknown {
  color: #7a6670;
  background: rgba(243, 236, 240, 0.92);
  border: 1px solid rgba(122, 102, 112, 0.22);
}

/* ==== 卡片底部操作栏 ==== */
.card-action {
  margin-top: auto;
  padding-top: 12px;
  border-top: 1px dashed rgba(244, 91, 143, 0.24);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.card-main + .card-action {
  margin-top: 14px;
}

.icon-buttons-group {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

/* 更新详情使用文字入口，窄屏操作栏可换行，避免挤掉原有按钮。 */
.btn-icon.btn-icon-details {
  font-size: 12px;
  font-weight: 700;
  color: var(--pink);
}

.btn-icon {
  height: 34px;
  min-width: 34px;
  padding: 0 10px;
  border-radius: 11px;
  border: 1px solid rgba(244, 91, 143, 0.22);
  background: rgba(255, 255, 255, 0.85);
  font-size: 15px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  cursor: pointer;
  transition: transform 0.15s ease, background 0.15s ease, border-color 0.15s ease;
}

.btn-icon:hover:not(:disabled) {
  transform: translateY(-1px);
  background: #fff;
  border-color: rgba(244, 91, 143, 0.45);
}

.btn-icon-ai {
  color: #158091;
  border-color: rgba(21, 128, 145, 0.25);
  background: rgba(238, 250, 252, 0.9);
}

.btn-icon-ai:hover:not(:disabled) {
  background: #e2f6fa;
  border-color: rgba(21, 128, 145, 0.45);
}

.ai-label {
  font-size: 11.5px;
  font-weight: 800;
}

.btn-icon-delete:hover:not(:disabled) {
  background: #fff0f3;
  border-color: rgba(230, 72, 102, 0.45);
}

.btn-icon:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.btn-update {
  height: 34px;
  padding: 0 15px;
  border: none;
  border-radius: 11px;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  font-weight: 700;
  font-size: 12.5px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  white-space: nowrap;
  box-shadow: 0 3px 10px rgba(244, 91, 143, 0.26);
  transition: transform 0.15s ease, box-shadow 0.15s ease;
  cursor: pointer;
}

.btn-update:hover:not(:disabled) {
  transform: translateY(-1px);
  box-shadow: 0 5px 14px rgba(244, 91, 143, 0.34);
}

.btn-update:active {
  transform: scale(0.98);
}

.btn-update:disabled {
  background: #e4d8de;
  box-shadow: none;
  color: #9c8a93;
  cursor: not-allowed;
}

/* ==== 玻璃弹窗 ==== */
.modal-mask {
  position: fixed;
  inset: 0;
  background: rgba(54, 34, 44, 0.28);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  z-index: 999;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.glass-modal {
  background: linear-gradient(160deg, rgba(255, 251, 253, 0.95), rgba(255, 240, 246, 0.93));
  border: 1.5px solid rgba(255, 255, 255, 0.95);
  box-shadow:
    0 20px 48px rgba(54, 34, 44, 0.18),
    inset 0 1px 0 rgba(255, 255, 255, 1);
  backdrop-filter: blur(18px);
  -webkit-backdrop-filter: blur(18px);
}

.modal-panel {
  width: 100%;
  max-width: 620px;
  max-height: 84vh;
  border-radius: 24px;
  padding: 20px 22px;
  text-align: center;
  position: relative;
  display: flex;
  flex-direction: column;
}

.desc-panel {
  max-width: 560px;
}

.history-panel {
  max-width: 480px;
  overflow: hidden;
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}

.modal-header h3 {
  margin: 0;
  font-size: 18px;
  color: var(--ink-title);
  font-weight: 800;
  flex: 1;
  text-align: center;
  margin-left: 30px;
}

.close-btn {
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(244, 91, 143, 0.25);
  width: 30px;
  height: 30px;
  border-radius: 50%;
  color: var(--ink-sub);
  font-weight: 800;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;
  display: flex;
  align-items: center;
  justify-content: center;
}

.close-btn:hover {
  background: var(--pink);
  color: #fff;
  border-color: var(--pink);
}

.modal-body {
  text-align: left;
  margin-bottom: 18px;
  min-height: 0;
}

/* 完整描述弹窗内容区 */
.desc-modal-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.desc-meta-card {
  padding: 12px 14px;
  border-radius: 15px;
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid rgba(244, 91, 143, 0.22);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.desc-script-title {
  font-size: 15.5px;
  font-weight: 800;
  color: var(--ink-title);
  overflow-wrap: anywhere;
}

.desc-script-path {
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-sub);
  overflow-wrap: anywhere;
}

.desc-script-subtitle {
  margin-top: 2px;
  font-size: 12.5px;
  font-weight: 700;
  color: var(--pink);
}

.desc-full-box {
  padding: 14px 16px;
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(244, 91, 143, 0.22);
  color: var(--ink-body);
  font-size: 13.5px;
  line-height: 1.75;
  white-space: pre-wrap;
  word-break: break-word;
  overflow-y: auto;
  max-height: 48vh;
}

.input-label {
  font-size: 13px;
  color: var(--ink-sub);
  margin: 0 0 8px;
  font-weight: 700;
  padding-left: 4px;
}

.input-wrapper {
  position: relative;
  z-index: 10;
  display: block;
}

.input-icon {
  position: absolute;
  left: 14px;
  top: 50%;
  transform: translateY(-50%);
  font-size: 16px;
  z-index: 2;
  pointer-events: none;
}

.modal-input {
  padding: 11px 40px 11px 40px;
  border: 1px solid rgba(244, 91, 143, 0.28);
  border-radius: 14px;
  font-size: 14px;
  background: #fff;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.modal-input:focus {
  border-color: var(--pink);
  box-shadow: 0 0 0 3px rgba(244, 91, 143, 0.14);
}

.search-dropdown {
  margin-top: 10px;
  background: #fff;
  border-radius: 15px;
  box-shadow: 0 10px 28px rgba(54, 34, 44, 0.12);
  border: 1px solid rgba(244, 91, 143, 0.22);
  max-height: 280px;
  overflow-y: auto;
  padding: 6px;
}

.search-dropdown::-webkit-scrollbar,
.history-list::-webkit-scrollbar,
.desc-full-box::-webkit-scrollbar {
  width: 5px;
}

.search-dropdown::-webkit-scrollbar-thumb,
.history-list::-webkit-scrollbar-thumb,
.desc-full-box::-webkit-scrollbar-thumb {
  background: #f5b5ce;
  border-radius: 999px;
}

.search-item {
  width: 100%;
  border: none;
  background: transparent;
  display: block;
  text-align: left;
  padding: 10px 12px;
  border-radius: 10px;
  cursor: pointer;
  transition: background 0.15s ease;
  margin-bottom: 3px;
}

.search-item:hover {
  background: #fff2f7;
}

.item-name {
  display: block;
  font-size: 14px;
  font-weight: 800;
  color: var(--pink);
  margin-bottom: 3px;
  overflow-wrap: anywhere;
}

.item-desc {
  display: -webkit-box;
  color: var(--ink-sub);
  font-size: 12px;
  line-height: 1.4;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.loading-indicator {
  position: absolute;
  right: 14px;
  top: 50%;
  transform: translateY(-50%);
  font-size: 15px;
  pointer-events: none;
}

.modal-tips {
  font-size: 12px;
  color: var(--ink-sub);
  margin-top: 10px;
  padding-left: 4px;
}

.modal-footer {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: auto;
}

.btn-cancel,
.btn-confirm {
  flex: 1;
  height: 40px;
  border-radius: 13px;
  font-size: 14px;
  font-weight: 700;
  cursor: pointer;
  transition: transform 0.15s ease, background 0.15s ease;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.btn-cancel {
  background: #fff;
  border: 1px solid rgba(244, 91, 143, 0.25);
  color: var(--ink-sub);
}

.btn-cancel:hover {
  background: #fff5f9;
  color: var(--ink-title);
}

.btn-confirm {
  border: none;
  background: linear-gradient(135deg, #ff7aa8, #f45b8f);
  color: #fff;
  box-shadow: 0 4px 12px rgba(244, 91, 143, 0.26);
}

.btn-confirm:hover:not(:disabled) {
  transform: translateY(-1px);
}

.btn-confirm:disabled {
  background: #e4d8de;
  box-shadow: none;
  color: #9c8a93;
  cursor: not-allowed;
}

.history-title {
  display: flex;
  align-items: baseline;
  gap: 6px;
  margin-bottom: 12px;
  padding-left: 4px;
}

.history-title-label {
  font-size: 13px;
  color: var(--ink-sub);
  font-weight: 700;
  flex: none;
}

.history-title-name {
  font-size: 14px;
  color: var(--ink-title);
  font-weight: 800;
  overflow-wrap: anywhere;
}

.history-loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--ink-sub);
  font-weight: 700;
  padding: 36px 0;
}

.history-empty {
  text-align: center;
  color: var(--ink-sub);
  font-weight: 700;
  padding: 36px 0;
}

.history-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 4px;
  overflow-y: auto;
  max-height: 46vh;
}

.history-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-radius: 13px;
  border: 1px solid rgba(244, 91, 143, 0.22);
  background: rgba(255, 255, 255, 0.88);
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease;
}

.history-item:hover,
.history-item.is-selected {
  background: #fff;
  border-color: var(--pink);
}

.history-item input {
  width: auto;
  accent-color: var(--pink);
}

.history-ver {
  font-weight: 800;
  color: var(--pink);
}

.history-current {
  margin-left: auto;
  font-size: 11.5px;
  color: #1f8a52;
  background: #e2f7ec;
  border: 1px solid rgba(31, 138, 82, 0.25);
  padding: 2px 9px;
  border-radius: 999px;
  font-weight: 700;
}

.loading-spin {
  animation: spin 0.9s infinite linear;
  display: inline-block;
}

@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}

.pop-enter-active,
.pop-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.pop-enter-from,
.pop-leave-to {
  transform: scale(0.96);
  opacity: 0;
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.15s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

/* ==== 电脑端多列网格适配 (≥ 768px) ==== */
@media (min-width: 768px) {
  .app-container {
    padding-top: 16px;
  }

  .navbar {
    margin-bottom: 16px;
    padding: 16px 20px;
  }

  .script-list {
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 16px;
  }
}

/* ==== 手机端紧凑美学适配 (≤ 680px) ==== */
@media (max-width: 680px) {
  .app-container {
    padding-top: 8px;
  }

  .navbar {
    width: 94%;
    top: 8px;
    padding: 11px 12px;
    border-radius: 18px;
    margin-bottom: 12px;
  }

  .nav-content {
    margin-bottom: 9px;
    gap: 8px;
  }

  .home-pill-btn {
    height: 32px;
    padding: 0 10px;
    border-radius: 11px;
    font-size: 12px;
  }

  .app-title {
    font-size: 18px;
  }

  .repo-line {
    width: 100%;
  }

  .repo-url {
    max-width: none;
    flex: 1;
  }

  .filter-bar {
    flex-direction: column;
    gap: 8px;
  }

  .search-box {
    width: 100%;
    height: 36px;
    border-radius: 12px;
  }

  .tabs {
    width: 100%;
    border-radius: 12px;
  }

  .tab-item {
    flex: 1;
    height: 28px;
    font-size: 12.5px;
    padding: 0 8px;
  }

  .quick-actions {
    width: 94%;
    gap: 8px;
    margin-bottom: 12px;
  }

  .action-item {
    flex-direction: column;
    text-align: center;
    padding: 10px 6px;
    gap: 6px;
    border-radius: 16px;
  }

  .action-icon {
    width: 36px;
    height: 36px;
    border-radius: 11px;
    font-size: 18px;
  }

  .action-info {
    align-items: center;
    width: 100%;
  }

  .action-text {
    font-size: 12.5px;
  }

  .action-sub {
    display: none;
  }

  .main-list {
    width: 94%;
  }

  .script-card {
    padding: 14px;
    border-radius: 18px;
  }

  .card-icon {
    width: 38px;
    height: 38px;
    border-radius: 11px;
    font-size: 18px;
  }

  .script-name {
    font-size: 15px;
  }

  .btn-update {
    padding: 0 12px;
    font-size: 12px;
  }

  .modal-panel {
    padding: 18px 16px;
    border-radius: 20px;
  }
}

@media (max-width: 380px) {
  .home-text {
    display: none;
  }

  .home-pill-btn {
    width: 32px;
    padding: 0;
  }
}
</style>

<style>
/* 液态玻璃主题仅覆盖当前页面及弹窗。 */
html[data-theme="dark"] .app-container.anime-theme {
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: var(--abgi-bg);
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(59, 130, 246, 0.14);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-border-strong: rgba(255, 255, 255, 0.28);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.12);
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .app-container.anime-theme {
  --pink: var(--abgi-accent-text) !important;
  --pink-soft: var(--abgi-accent-soft) !important;
  --pink-bg: var(--abgi-bg) !important;
  --ink-title: var(--abgi-text) !important;
  --ink-body: var(--abgi-text) !important;
  --ink-sub: var(--abgi-text-secondary) !important;
  --glass-bg: var(--abgi-surface) !important;
  --glass-border: var(--abgi-border) !important;
  --glass-shadow: var(--abgi-shadow) !important;
  background: var(--abgi-bg-gradient) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .bg-pattern {
  background-image: none !important;
}

html[data-theme="dark"] .app-container.anime-theme .bg-glow,
html[data-theme="dark"] .app-container.anime-theme .bg-pink,
html[data-theme="dark"] .app-container.anime-theme .bg-purple,
html[data-theme="dark"] .app-container.anime-theme .bg-blue,
html[data-theme="dark"] .app-container.anime-theme .script-card.needs-update::before,
html[data-theme="dark"] .app-container.anime-theme .script-card.unknown-card::before,
html[data-theme="dark"] .app-container.anime-theme .modal-mask {
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .app-container.anime-theme .glass-card,
html[data-theme="dark"] .app-container.anime-theme .glass-modal {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] .app-container.anime-theme .home-pill-btn {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .home-pill-btn:hover,
html[data-theme="dark"] .app-container.anime-theme .action-item:hover:not(.disabled-action),
html[data-theme="dark"] .app-container.anime-theme .script-card:hover,
html[data-theme="dark"] .app-container.anime-theme .btn-icon:hover:not(:disabled),
html[data-theme="dark"] .app-container.anime-theme .btn-icon-ai:hover:not(:disabled),
html[data-theme="dark"] .app-container.anime-theme .btn-icon-delete:hover:not(:disabled),
html[data-theme="dark"] .app-container.anime-theme .history-item:hover,
html[data-theme="dark"] .app-container.anime-theme .history-item.is-selected {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-border-strong) !important;
}

html[data-theme="dark"] .app-container.anime-theme .app-title,
html[data-theme="dark"] .app-container.anime-theme .action-text,
html[data-theme="dark"] .app-container.anime-theme .empty-img,
html[data-theme="dark"] .app-container.anime-theme .empty-title,
html[data-theme="dark"] .app-container.anime-theme .script-name,
html[data-theme="dark"] .app-container.anime-theme .ver-badge,
html[data-theme="dark"] .app-container.anime-theme .ver-badge.new,
html[data-theme="dark"] .app-container.anime-theme .arrow,
html[data-theme="dark"] .app-container.anime-theme .btn-icon.btn-icon-details,
html[data-theme="dark"] .app-container.anime-theme .modal-header h3,
html[data-theme="dark"] .app-container.anime-theme .desc-script-title,
html[data-theme="dark"] .app-container.anime-theme .desc-script-subtitle,
html[data-theme="dark"] .app-container.anime-theme .item-name,
html[data-theme="dark"] .app-container.anime-theme .history-title-name,
html[data-theme="dark"] .app-container.anime-theme .history-ver {
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .badge-total,
html[data-theme="dark"] .app-container.anime-theme .source-chip,
html[data-theme="dark"] .app-container.anime-theme .clear-icon,
html[data-theme="dark"] .app-container.anime-theme .action-badge,
html[data-theme="dark"] .app-container.anime-theme .btn-cancel:hover {
  background: var(--abgi-surface-hover) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .repo-line,
html[data-theme="dark"] .app-container.anime-theme .search-box,
html[data-theme="dark"] .app-container.anime-theme .tabs,
html[data-theme="dark"] .app-container.anime-theme .script-card.needs-update,
html[data-theme="dark"] .app-container.anime-theme .version-row,
html[data-theme="dark"] .app-container.anime-theme .desc-meta-card {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
}

html[data-theme="dark"] .app-container.anime-theme .repo-url,
html[data-theme="dark"] .app-container.anime-theme .search-input::placeholder,
html[data-theme="dark"] .app-container.anime-theme .modal-input::placeholder,
html[data-theme="dark"] .app-container.anime-theme .action-sub,
html[data-theme="dark"] .app-container.anime-theme .empty-sub,
html[data-theme="dark"] .app-container.anime-theme .script-path,
html[data-theme="dark"] .app-container.anime-theme .time-text,
html[data-theme="dark"] .app-container.anime-theme .desc-script-path,
html[data-theme="dark"] .app-container.anime-theme .input-label,
html[data-theme="dark"] .app-container.anime-theme .item-desc,
html[data-theme="dark"] .app-container.anime-theme .modal-tips,
html[data-theme="dark"] .app-container.anime-theme .history-title-label,
html[data-theme="dark"] .app-container.anime-theme .history-loading,
html[data-theme="dark"] .app-container.anime-theme .history-empty {
  color: var(--abgi-text-muted) !important;
}

html[data-theme="dark"] .app-container.anime-theme .search-box:focus-within {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft) !important;
}

html[data-theme="dark"] .app-container.anime-theme .search-input,
html[data-theme="dark"] .app-container.anime-theme .modal-input,
html[data-theme="dark"] .app-container.anime-theme .tab-item {
  background: transparent !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .tab-item:hover:not(.active) {
  color: var(--abgi-text) !important;
  background: var(--abgi-accent-soft) !important;
}

html[data-theme="dark"] .app-container.anime-theme .tab-item.active {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .app-container.anime-theme .tab-count {
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .action-icon {
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] .app-container.anime-theme .card-icon,
html[data-theme="dark"] .app-container.anime-theme .card-icon.is-flash {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] .app-container.anime-theme .description,
html[data-theme="dark"] .app-container.anime-theme .close-btn,
html[data-theme="dark"] .app-container.anime-theme .desc-full-box,
html[data-theme="dark"] .app-container.anime-theme .btn-cancel {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .description:hover,
html[data-theme="dark"] .app-container.anime-theme .description:focus-visible {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .app-container.anime-theme .tag-update {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .app-container.anime-theme .tag-ok,
html[data-theme="dark"] .app-container.anime-theme .history-current {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] .app-container.anime-theme .tag-unknown {
  color: var(--abgi-text-secondary) !important;
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] .app-container.anime-theme .card-action {
  border-top-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .app-container.anime-theme .btn-icon {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .app-container.anime-theme .btn-icon-ai {
  color: var(--abgi-text) !important;
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .app-container.anime-theme .btn-update,
html[data-theme="dark"] .app-container.anime-theme .btn-confirm {
  background: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .app-container.anime-theme .btn-update:hover:not(:disabled) {
  box-shadow: none !important;
}

html[data-theme="dark"] .app-container.anime-theme .btn-update:disabled,
html[data-theme="dark"] .app-container.anime-theme .btn-confirm:disabled {
  background: var(--abgi-surface-2) !important;
  box-shadow: none !important;
  color: var(--abgi-text-muted) !important;
}

html[data-theme="dark"] .app-container.anime-theme .close-btn:hover {
  background: var(--abgi-surface-hover) !important;
  color: var(--abgi-text) !important;
  border-color: var(--abgi-border-strong) !important;
}

html[data-theme="dark"] .app-container.anime-theme .modal-input {
  border-color: var(--abgi-field-border) !important;
  background: var(--abgi-field) !important;
}

html[data-theme="dark"] .app-container.anime-theme .modal-input:focus {
  border-color: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft) !important;
}

html[data-theme="dark"] .app-container.anime-theme .search-dropdown {
  background: var(--abgi-surface-2) !important;
  box-shadow: none !important;
  border-color: var(--abgi-border) !important;
}

html[data-theme="dark"] .app-container.anime-theme .search-dropdown::-webkit-scrollbar-thumb,
html[data-theme="dark"] .app-container.anime-theme .history-list::-webkit-scrollbar-thumb,
html[data-theme="dark"] .app-container.anime-theme .desc-full-box::-webkit-scrollbar-thumb,
html[data-theme="dark"] .app-container.anime-theme .search-item:hover {
  background: var(--abgi-surface-hover) !important;
}

html[data-theme="dark"] .app-container.anime-theme .search-item {
  background: transparent !important;
}

html[data-theme="dark"] .app-container.anime-theme .history-item {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

/* 液态玻璃：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] .app-container.anime-theme {
  color: var(--abgi-text);
  color-scheme: dark;
}
html[data-theme="dark"] .app-container.anime-theme :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border-strong) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.ant-btn, button):disabled,
html[data-theme="dark"] .app-container.anime-theme :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text);
}

/* 液态玻璃：关闭背景装饰的亮色渐变，不改变装饰元素位置。 */
html[data-theme="dark"] .app-container.anime-theme :is(.bg-pattern, .bg-glow) {
  background: transparent !important;
  background-image: none !important;
  box-shadow: none !important;
}

/* 液态玻璃：伪元素独立匹配，确保标签页分隔线使用深色边框。 */
html[data-theme="dark"] .app-container.anime-theme .ant-tabs-nav::before {
  border-color: var(--abgi-separator) !important;
}

/* 液态玻璃：遮罩采用半透明深色，保留弹窗与底层页面的层次。 */
html[data-theme="dark"] .app-container.anime-theme .modal-mask {
  background: rgba(0, 0, 0, 0.55) !important;
}

/* 液态玻璃：玻璃卡片保持通透层次，主按钮与已选状态使用系统蓝高亮。 */
html[data-theme="dark"] .app-container.anime-theme .ant-card {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .app-container.anime-theme .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .app-container.anime-theme .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}

/* 液态玻璃：弹窗与下拉层使用实色底，更新和订阅操作使用系统蓝。 */
html[data-theme="dark"] .app-container.anime-theme .glass-modal,
html[data-theme="dark"] .app-container.anime-theme .search-dropdown {
  background: var(--abgi-surface-solid) !important;
  border-color: var(--abgi-border) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.btn-update, .btn-confirm):not(:disabled) {
  background: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.tab-item.active, .history-item.is-selected) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.action-icon, .card-icon, .badge-total, .source-chip) {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.search-box, .modal-input) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
}
html[data-theme="dark"] .app-container.anime-theme :is(.search-input, .modal-input)::placeholder {
  color: var(--abgi-text-muted) !important;
}

/* 液态玻璃：待更新卡片沿用玻璃表面，状态由系统蓝侧线区分。 */
html[data-theme="dark"] .app-container.anime-theme .script-card.needs-update {
  background: var(--abgi-surface) !important;
}
html[data-theme="dark"] .app-container.anime-theme .script-card.needs-update::before {
  background: var(--abgi-accent) !important;
}
</style>
