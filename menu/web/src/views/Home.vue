<template>
  <div class="home-container" :class="{ 'effects-ready': effectsReady, 'bg-transparent': bgTransparent }">
    <canvas ref="animeCanvas" class="anime-canvas"></canvas>

    <div class="side-carousel">
      <div class="carousel-wrapper">
        <transition-group name="fade">
          <img 
            v-if="currentImage" 
            :key="currentImage" 
            :src="currentImage" 
            class="carousel-img"
            @error="handleHomeImageError"
            decoding="async"
            alt="Character"
          />
        </transition-group>
      </div>
    </div>

    <div class="main-content">
      
      <header class="page-header">
        <div class="header-carousel">
            <div 
              v-for="slide in visibleHeaderSlides" 
              :key="slide.index"
              class="carousel-slide"
              :class="{ active: slide.index === headerCurrentImageIndex }"
            >
              <img
                :src="slide.src"
                :loading="slide.index === headerCurrentImageIndex ? 'eager' : 'lazy'"
                :fetchpriority="slide.index === headerCurrentImageIndex ? 'high' : 'low'"
                @error="handleHomeImageError"
                decoding="async"
                alt="Header BG"
              >
            </div>
        </div>
        <div class="header-content">
          <div class="header-title-row">
<!--            <h1 class="header-title">✨ BGI 控制台 ✨</h1>-->
            <a-tag v-if="statusData.isAdmin === false" color="orange" class="admin-warning-tag">
              未以管理员身份运行
            </a-tag>
          </div>
<!--          <p class="header-subtitle">我就是这么好看！</p>-->
        </div>
      </header>

      <div class="status-card glass-panel">
        <div class="status-monitor">
          <div class="monitor-topline">
            <div>
              <div class="monitor-brand">◆ AUTO BGI</div>
              <h2>{{statusData.title}}</h2>
            </div>
            <div class="monitor-actions">
              <button class="refresh-btn" @click="openUpdateNotes">📋 更新说明</button>
              <!-- 重启期间禁用按钮，避免连续点击创建多个请求。 -->
              <button class="refresh-btn" @click="indexSXBtn" :disabled="abgiRestarting">{{ abgiRestarting ? `重启检测中（${abgiRestartElapsed} 秒）` : '🔄 重启' }}</button>
            </div>
          </div>

          <div class="monitor-divider"></div>

          <div class="monitor-progress-head">
            <span class="progress-count">{{ statusProgressLabel }}</span>
            <span class="progress-percent">{{ statusProgressPercent }}%</span>
          </div>
          <!-- 保留二十格视觉进度，同时向辅助设备提供数值。 -->
          <div class="chunk-progress" role="progressbar" :aria-valuenow="Math.round(statusProgressPercent)" aria-valuemin="0" aria-valuemax="100" :aria-label="`运行进度 ${statusProgressPercent}%`">
            <span
              v-for="index in 20"
              :key="index"
              class="chunk"
              :class="{ active: index <= activeProgressChunks }"
            ></span>
          </div>

          <div class="monitor-meta">
            <div class="meta-item group-name">
              <span class="meta-label">配置组</span>
              <span class="meta-value">{{ displayGroupText }}</span>
              <div class="ExpectedToEnd">
                <pre>{{ formattedExpectedToEnd }}</pre>
              </div>
            </div>
            <div class="meta-item">
              <span class="meta-label">状态</span>
              <span class="meta-value status-pill" :class="runningStateClass">{{ displayRunningText }}</span>
            </div>
            <div class="meta-item">
              <span class="meta-label">路线</span>
              <span class="meta-value">{{ statusData.line }}</span>
            </div>
            <div class="meta-item">
              <span class="meta-label">JS进度</span>
              <span class="meta-value">{{ statusData.jsProgress }}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="action-zone">

        <div class="section-toggle-bar">
          <!-- 为自定义开关关联唯一名称，便于读屏识别。 -->
          <span id="home-menu-expand-label" class="section-toggle-label">菜单默认展开</span>
          <label class="section-switch">
            <input type="checkbox" aria-labelledby="home-menu-expand-label" v-model="sectionDefaultExpanded" @change="onSectionToggleChange">
            <span class="section-switch-slider"></span>
          </label>
          <span id="home-bg-transparent-label" class="section-toggle-label">背景透明</span>
          <label class="section-switch">
            <input type="checkbox" aria-labelledby="home-bg-transparent-label" v-model="bgTransparent" @change="onBgTransparentChange">
            <span class="section-switch-slider"></span>
          </label>
          <!-- 快搜独立于分类展开设置，不改变原有面板状态。 -->
          <button type="button" class="quick-search-trigger" aria-haspopup="dialog" :aria-expanded="quickSearchOpen" @click="openQuickSearch">🔍 搜索</button>
        </div>

        <div class="button-group glass-panel common-menu-panel">
          <div class="group-title-row">
            <h2 class="group-title">⭐ 常用菜单</h2>
            <span class="group-tip">右键任意菜单按钮可置顶到这里</span>
          </div>
          <div v-if="favoriteMenus.length" class="btn-grid favorite-grid">
            <button
              v-for="btn in favoriteMenus"
              :key="`favorite-${btn.key}`"
              class="menu-button is-favorite favorite-draggable"
              :class="{
                'is-dragging': favoriteDrag.draggingKey === btn.key,
                'drag-over-target': favoriteDrag.overKey === btn.key && favoriteDrag.draggingKey !== btn.key
              }"
              draggable="true"
              @click="handleMenuClick(btn)"
              @contextmenu.prevent="openMenuContextMenu($event, btn)"
              @touchstart.passive="startMenuLongPress($event, btn)"
              @touchmove.passive="moveMenuLongPress"
              @touchend="endMenuLongPress"
              @touchcancel="endMenuLongPress"
              @dragstart="handleFavoriteDragStart($event, btn)"
              @dragenter.prevent="handleFavoriteDragEnter(btn)"
              @dragover.prevent="handleFavoriteDragOver(btn)"
              @drop.prevent="handleFavoriteDrop(btn)"
              @dragend="handleFavoriteDragEnd"
            >
              <span class="drag-hint">⋮⋮</span>
              <span class="menu-button-text">{{ btn.text }}</span>
              <span class="favorite-badge">常用</span>
            </button>
          </div>
          <div v-else class="empty-favorite-tip">
            <!-- 常用菜单根据加载状态分别显示加载中、失败重试和确实为空的提示。 -->
            <template v-if="favoriteMenusLoading">
              常用菜单加载中...
            </template>
            <template v-else-if="favoriteMenusError">
              <div class="favorite-error-content">
                <span>{{ favoriteMenusError }}</span>
                <button type="button" class="favorite-retry-button" @click="loadFavoriteMenus">重试</button>
              </div>
            </template>
            <template v-else>
              还没有常用菜单，右键下面的按钮试试。
            </template>
          </div>
        </div>

        <!-- 电脑端双列 Bento 网格容器 -->
        <div class="category-grid">
          <div class="button-group glass-panel">
            <!-- 分类标题只增加键盘语义，保留原有布局与点击行为。 -->
            <div class="group-title-row collapsible-title collapsible-header" role="button" tabindex="0" :aria-expanded="!sectionCollapsed.realtime" @keydown.enter.prevent="toggleMenuSection('realtime')" @keydown.space.prevent="toggleMenuSection('realtime')" @click="toggleMenuSection('realtime')">
              <h2 class="group-title">🔍 实时监测</h2>
              <span class="collapse-indicator">{{ sectionCollapsed.realtime ? '展开' : '收起' }}</span>
            </div>
            <div v-show="!sectionCollapsed.realtime" class="btn-grid">
              <button
                v-for="btn in realTimeButtons"
                :key="btn.key"
                class="menu-button"
                @click="handleMenuClick(btn)"
                @contextmenu.prevent="openMenuContextMenu($event, btn)"
                @touchstart.passive="startMenuLongPress($event, btn)"
                @touchmove.passive="moveMenuLongPress"
                @touchend="endMenuLongPress"
                @touchcancel="endMenuLongPress"
              >
                {{ btn.text }}
              </button>
            </div>
          </div>
          
          <div class="button-group glass-panel">
            <div class="group-title-row collapsible-title collapsible-header" role="button" tabindex="0" :aria-expanded="!sectionCollapsed.analysis" @keydown.enter.prevent="toggleMenuSection('analysis')" @keydown.space.prevent="toggleMenuSection('analysis')" @click="toggleMenuSection('analysis')">
              <h2 class="group-title">📊 数据分析</h2>
              <span class="collapse-indicator">{{ sectionCollapsed.analysis ? '展开' : '收起' }}</span>
            </div>
            <div v-show="!sectionCollapsed.analysis" class="btn-grid">
              <button 
                  v-for="btn in dataAnalysisButtons" 
                  :key="btn.key" 
                  class="menu-button"
                  @click="handleMenuClick(btn)"
                  @contextmenu.prevent="openMenuContextMenu($event, btn)"
                  @touchstart.passive="startMenuLongPress($event, btn)"
                  @touchmove.passive="moveMenuLongPress"
                  @touchend="endMenuLongPress"
                  @touchcancel="endMenuLongPress"
              >
                  {{ btn.text }}
              </button>
            </div>
          </div>

          <div class="button-group glass-panel">
            <div class="group-title-row collapsible-title collapsible-header" role="button" tabindex="0" :aria-expanded="!sectionCollapsed.automation" @keydown.enter.prevent="toggleMenuSection('automation')" @keydown.space.prevent="toggleMenuSection('automation')" @click="toggleMenuSection('automation')">
              <h2 class="group-title">🚀 自动化控制</h2>
              <span class="collapse-indicator">{{ sectionCollapsed.automation ? '展开' : '收起' }}</span>
            </div>
            <div v-show="!sectionCollapsed.automation" class="btn-grid">
               <button 
                  v-for="btn in automationButtons" 
                  :key="btn.key" 
                  class="menu-button"
                  @click="handleMenuClick(btn)"
                  @contextmenu.prevent="openMenuContextMenu($event, btn)"
                  @touchstart.passive="startMenuLongPress($event, btn)"
                  @touchmove.passive="moveMenuLongPress"
                  @touchend="endMenuLongPress"
                  @touchcancel="endMenuLongPress"
              >
                  {{ btn.text }}
              </button>
            </div>
          </div>

          <div class="button-group glass-panel">
            <div class="group-title-row collapsible-title collapsible-header" role="button" tabindex="0" :aria-expanded="!sectionCollapsed.command" @keydown.enter.prevent="toggleMenuSection('command')" @keydown.space.prevent="toggleMenuSection('command')" @click="toggleMenuSection('command')">
              <h2 class="group-title">🧭 提瓦特指挥所</h2>
              <span class="collapse-indicator">{{ sectionCollapsed.command ? '展开' : '收起' }}</span>
            </div>
            <div v-show="!sectionCollapsed.command" class="btn-grid">
              <button 
                  v-for="btn in bgiButtons" 
                  :key="btn.key" 
                  class="menu-button"
                  @click="handleMenuClick(btn)"
                  @contextmenu.prevent="openMenuContextMenu($event, btn)"
                  @touchstart.passive="startMenuLongPress($event, btn)"
                  @touchmove.passive="moveMenuLongPress"
                  @touchend="endMenuLongPress"
                  @touchcancel="endMenuLongPress"
              >
                  {{ btn.text }}
              </button>
            </div>
          </div>
        </div>

      </div>
    </div>

    <!-- 页内轻量快搜浮层，与所有原有弹窗并存。 -->
    <div v-if="quickSearchOpen" class="quick-search-mask" @click.self="closeQuickSearch">
      <section ref="quickSearchDialog" class="quick-search-dialog" role="dialog" aria-modal="true" aria-labelledby="home-quick-search-title" @keydown.tab="trapQuickSearchFocus">
        <div class="quick-search-heading">
          <h2 id="home-quick-search-title">🔍 菜单快搜</h2>
          <button type="button" class="quick-search-close" aria-label="关闭搜索" @click="closeQuickSearch">✕</button>
        </div>
        <input ref="quickSearchInput" v-model="quickSearchQuery" class="quick-search-input" type="search" aria-label="搜索菜单名称、分组或俗称" placeholder="搜索菜单、分组，或输入日志 / 定时 / 抽卡…" @keydown.enter.prevent="selectQuickSearchResult(quickSearchResults[0])">
        <div class="quick-search-results" aria-label="搜索结果">
          <div v-for="btn in quickSearchResults" :key="btn.key" class="quick-search-result">
            <button type="button" class="quick-search-result-main" @click="selectQuickSearchResult(btn)">
              <span>{{ btn.text }}</span><small>{{ btn.groupTitle }}</small>
            </button>
            <button type="button" class="quick-search-star" :class="{ 'is-pinned': isFavoriteMenu(btn.key) }" :aria-label="`${isFavoriteMenu(btn.key) ? '取消置顶' : '置顶'}${btn.text}`" :aria-pressed="isFavoriteMenu(btn.key)" :disabled="menuContext.loading" @click.stop="toggleFavoriteMenu(btn)">{{ isFavoriteMenu(btn.key) ? '★' : '☆' }}</button>
          </div>
          <p v-if="!quickSearchResults.length" class="quick-search-empty" role="status">没有找到匹配的菜单</p>
        </div>
        <div class="quick-search-hint">/ 快速唤起 · Enter 打开首项 · Esc 关闭</div>
      </section>
    </div>

    <div
      v-if="menuContext.visible"
      class="menu-context-mask"
      @click="closeMenuContextMenu"
      @contextmenu.prevent="closeMenuContextMenu"
    ></div>
    <div
      v-if="menuContext.visible && menuContext.menu"
      class="menu-context-popup"
      :style="{ left: `${menuContext.x}px`, top: `${menuContext.y}px` }"
      @click.stop
      @contextmenu.prevent
    >
      <button
        class="context-action-btn"
        :disabled="menuContext.loading"
        @click="toggleFavoriteMenu(menuContext.menu)"
      >
        {{ menuContext.loading ? '处理中...' : (isFavoriteMenu(menuContext.menu.key) ? '取消置顶' : '菜单置顶') }}
      </button>
      <div class="context-menu-title">{{ menuContext.menu.text }}</div>
      <div class="context-menu-desc">{{ menuContext.menu.groupTitle }}</div>
    </div>

    <GenshinUpdateModal v-if="genshinUpdateOpen" :open="genshinUpdateOpen" @close="genshinUpdateOpen = false" />

    <HomeSupportModals
      v-if="showSupportModals"
      :one-long-modal="oneLongModal"
      :one-remote-modal="oneRemoteModal"
      :update-notes-modal="updateNotesModal"
      :one-remote-columns="oneRemoteColumns"
      :one-remote-selected-id="oneRemoteSelectedID"
      :is-mobile="isMobile"
      :handle-one-long-cancel="handleOneLongCancel"
      :handle-one-long-selection-change="handleOneLongSelectionChange"
      :handle-one-long-selection-update="handleOneLongSelectionUpdate"
      :handle-one-long-start="handleOneLongStart"
      :handle-one-long-continue="handleOneLongContinue"
      :handle-one-long-retry="handleOneLongRetry"
      :handle-one-remote-start="handleOneRemoteStart"
      :handle-one-remote-logoff="handleOneRemoteLogoff"
      :load-one-remote-sessions="loadOneRemoteSessions"
      :on-one-remote-select-change="onOneRemoteSelectChange"
    />

    <HomeMediaModals
      v-if="showMediaModals"
      :screenshot-modal="screenshotModal"
      :upload-bgi-modal="uploadBgiModal"
      :is-mobile="isMobile"
      :is-auto-refresh="isAutoRefresh"
      :is-zoomed="isZoomed"
      :is-dragging="isDragging"
      :zoom-scale="zoomScale"
      :image-position="imagePosition"
      :auto-refresh-button-text="autoRefreshButtonText"
      :close-screenshot="closeScreenshot"
      :start-drag="startDrag"
      :do-drag="doDrag"
      :stop-drag="stopDrag"
      :handle-wheel="handleWheel"
      :handle-touch-start="handleTouchStart"
      :handle-touch-move="handleTouchMove"
      :handle-touch-end="handleTouchEnd"
      :on-screenshot-load="onScreenshotLoad"
      :toggle-auto-refresh="toggleAutoRefresh"
      :zoom-out="zoomOut"
      :zoom-in="zoomIn"
      :fit-image="fitImage"
      :change-desktop-source="changeDesktopSource"
      :start-selected-remote-desktop="startSelectedRemoteDesktop"
      :open-selected-remote-desktop="openSelectedRemoteDesktop"
      :refresh-selected-remote-preview="refreshSelectedRemotePreview"
      :refresh-team-screenshot="refreshTeamScreenshot"
      :handle-upload-bgi-ok="handleUploadBgiOk"
      :handle-upload-bgi-cancel="handleUploadBgiCancel"
      :handle-bgi-file-select="handleBgiFileSelect"
    />

  </div>
</template>

<script setup>
import { ref, reactive, onMounted, onUnmounted, computed, defineAsyncComponent, nextTick } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { useRouter } from 'vue-router'
// 假设这里有您的API工具，如果报错请保留您原来的引入方式
import { apiMethods } from '@/utils/api' 
import { isRestartDisconnect, isRestartReady, RESTART_TIMEOUT_MS } from '@/utils/restart.helpers.mjs' // 统一重启成功与网络中断判断。
import { openRemoteDesktop, usesNativeDesktop } from '@/utils/openRemoteDesktop'
import { buildPriorityCarouselWindow } from './homeCarouselImages.helpers.mjs'
import {
  averageArchiveDurationMs,
  calculateRuntimeProgressPercent,
  formatGoDuration,
  getActiveProgressChunks,
  hasRuntimeCompleted,
  parseOptionalGoDurationMs
} from './homeArchiveTiming.helpers.mjs'
import {
  getDefaultContinueGroupNames,
  isCurrentOneDragonProgressRequest,
  normalizeOneDragonGroupProgress
} from './homeOneDragon.helpers.mjs'

const GenshinUpdateModal = defineAsyncComponent(() => import('@/components/home/GenshinUpdateModal.vue'))
const genshinUpdateOpen = ref(false)
const HomeSupportModals = defineAsyncComponent(() => import('@/components/home/HomeSupportModals.vue'))
const HomeMediaModals = defineAsyncComponent(() => import('@/components/home/HomeMediaModals.vue'))

const router = useRouter()

// 本地存储被浏览器禁用或配额耗尽时，仍允许首页及开关正常工作。
const readHomeStorage = (key) => {
  try { return localStorage.getItem(key) } catch { return null }
}
const writeHomeStorage = (key, value) => {
  try { localStorage.setItem(key, value) } catch { /* 仅忽略持久化失败，保留当前界面状态。 */ }
}

// --- 移动端检测 ---
const isMobile = ref(window.innerWidth <= 576)
const effectsReady = ref(false)
const handleResizeForMobile = () => {
  isMobile.value = window.innerWidth <= 576
}

// --- 截图功能 ---
const LOCAL_DESKTOP_SOURCE = 'local'
// 团酱来源统一使用前缀，避免节点编号与本机或 RDP 档案编号冲突。
const TEAM_DESKTOP_SOURCE_PREFIX = 'team:'
// 截图弹窗同时保存本机、RDP 和团酱来源的显示状态。
const screenshotModal = reactive({
  visible: false,
  url: '',
  source: LOCAL_DESKTOP_SOURCE,
  teamConnections: [],
  teamScreenshotUrl: '',
  teamScreenshotLoading: false,
  teamScreenshotError: '',
  remoteMode: '',
  nativeProfiles: {},
  localWindowActions: false,
  remoteProfiles: [],
  remoteStatuses: [],
  sourcesLoading: false,
  remoteStatusLoading: false,
  sourcesMessage: '',
  remoteStartLoading: false,
  remoteViewerKey: 0
})
const isZoomed = ref(false)
const zoomScale = ref(1)
const isAutoRefresh = ref(true) // 是否自动刷新
let screenshotTimer = null
let screenshotSourcesRequest = 0
let remoteStatusTimer = null
let remoteStatusRequest = null
let remoteStatusRequestSequence = 0
let teamScreenshotAbortController = null
let teamScreenshotRequestSequence = 0
const SCREENSHOT_INTERVAL = 5000
const REMOTE_STATUS_INTERVAL = 2000

// 根据来源前缀区分团酱静态截图与 OneRemote 实时画面。
const isLocalDesktopSource = computed(() => screenshotModal.source === LOCAL_DESKTOP_SOURCE)
const isTeamDesktopSource = computed(() => String(screenshotModal.source || '').startsWith(TEAM_DESKTOP_SOURCE_PREFIX))
const isRemoteDesktopSource = computed(() => !isLocalDesktopSource.value && !isTeamDesktopSource.value)
const teamSourceID = (connectionID) => `${TEAM_DESKTOP_SOURCE_PREFIX}${connectionID}`
const selectedTeamConnection = computed(() => (
  screenshotModal.teamConnections.find((connection) => teamSourceID(connection.id) === screenshotModal.source) || null
))
const selectedDesktopProfile = computed(() => (
  screenshotModal.remoteProfiles.find((profile) => profile.id === screenshotModal.source) || null
))

// 计算属性：按钮显示文本
const autoRefreshButtonText = computed(() => {
  return isAutoRefresh.value ? '⏸️ 暂停 (自动刷新中)' : '▶️ 继续 (已暂停)'
})

// 拖动查看相关状态
const isDragging = ref(false)
const dragStart = ref({ x: 0, y: 0 })
const imagePosition = ref({ x: 0, y: 0 })

const refreshLocalScreenshot = () => {
  const ts = Date.now()
  const token = readHomeStorage('aBgiToken') || ''
  screenshotModal.url = `/api/aBgiJt?t=${ts}&tk=${token}`
}

// 预加载团酱截图，确认图片完整后再替换当前画面，避免请求失败时覆盖旧图。
const preloadTeamScreenshot = (url) => new Promise((resolve, reject) => {
  const image = new Image()
  image.onload = resolve
  image.onerror = () => reject(new Error('团酱截图解码失败'))
  image.src = url
})

// 取消旧的团酱截图请求并释放其对象 URL，防止切换来源后继续占用内存。
const clearTeamScreenshot = () => {
  teamScreenshotRequestSequence += 1
  teamScreenshotAbortController?.abort()
  teamScreenshotAbortController = null
  if (screenshotModal.teamScreenshotUrl) {
    URL.revokeObjectURL(screenshotModal.teamScreenshotUrl)
    screenshotModal.teamScreenshotUrl = ''
  }
  screenshotModal.teamScreenshotLoading = false
  screenshotModal.teamScreenshotError = ''
}

// 读取当前选中团酱节点的截图，并丢弃已经过期的异步响应。
const refreshTeamScreenshot = async () => {
  const connection = selectedTeamConnection.value
  if (!connection) {
    clearTeamScreenshot()
    return
  }
  const requestID = ++teamScreenshotRequestSequence
  teamScreenshotAbortController?.abort()
  const controller = new AbortController()
  teamScreenshotAbortController = controller
  screenshotModal.teamScreenshotLoading = true
  screenshotModal.teamScreenshotError = ''
  try {
    const blob = await apiMethods.getAbgiTeamScreenshot(connection.id, { signal: controller.signal })
    if (
      requestID !== teamScreenshotRequestSequence ||
      controller.signal.aborted ||
      !screenshotModal.visible ||
      !isTeamDesktopSource.value ||
      selectedTeamConnection.value?.id !== connection.id
    ) return
    const nextURL = URL.createObjectURL(blob)
    try {
      await preloadTeamScreenshot(nextURL)
    } catch (error) {
      URL.revokeObjectURL(nextURL)
      throw error
    }
    if (requestID !== teamScreenshotRequestSequence || controller.signal.aborted) {
      URL.revokeObjectURL(nextURL)
      return
    }
    const previousURL = screenshotModal.teamScreenshotUrl
    screenshotModal.teamScreenshotUrl = nextURL
    if (previousURL) URL.revokeObjectURL(previousURL)
  } catch (error) {
    if (requestID !== teamScreenshotRequestSequence || controller.signal.aborted) return
    screenshotModal.teamScreenshotError = error?.error || error?.message || '团酱截图读取失败'
  } finally {
    if (requestID === teamScreenshotRequestSequence) {
      teamScreenshotAbortController = null
      screenshotModal.teamScreenshotLoading = false
    }
  }
}

const stopScreenshotTimer = () => {
  if (screenshotTimer) {
    clearInterval(screenshotTimer)
    screenshotTimer = null
  }
}

const stopRemoteStatusPolling = () => {
  if (remoteStatusTimer) {
    clearInterval(remoteStatusTimer)
    remoteStatusTimer = null
  }
}

const startAutoRefresh = () => {
  stopScreenshotTimer()
  if (!screenshotModal.visible || (!isLocalDesktopSource.value && !isTeamDesktopSource.value) || !isAutoRefresh.value) return
  screenshotTimer = setInterval(() => {
    if (isTeamDesktopSource.value) refreshTeamScreenshot().catch(() => {})
    else refreshLocalScreenshot()
  }, SCREENSHOT_INTERVAL)
}

const refreshSelectedRemotePreview = () => {
  screenshotModal.remoteViewerKey += 1
}

const refreshScreenshot = () => {
  if (isLocalDesktopSource.value) refreshLocalScreenshot()
  else if (isTeamDesktopSource.value) refreshTeamScreenshot().catch(() => {})
  else refreshSelectedRemotePreview()
}

const changeDesktopSource = (source) => {
  const nextSource = String(source || LOCAL_DESKTOP_SOURCE)
  screenshotModal.source = nextSource
  fitImage()
  if (nextSource === LOCAL_DESKTOP_SOURCE) {
    clearTeamScreenshot()
    stopRemoteStatusPolling()
    screenshotModal.remoteStatusLoading = false
    refreshLocalScreenshot()
    startAutoRefresh()
    return
  }
  if (nextSource.startsWith(TEAM_DESKTOP_SOURCE_PREFIX)) {
    clearTeamScreenshot()
    stopRemoteStatusPolling()
    screenshotModal.remoteStatusLoading = false
    stopScreenshotTimer()
    refreshTeamScreenshot().catch(() => {})
    startAutoRefresh()
    return
  }
  clearTeamScreenshot()
  screenshotModal.url = ''
  screenshotModal.remoteStatuses = screenshotModal.remoteStatuses.filter((status) => status.profileId !== nextSource)
  screenshotModal.remoteStatusLoading = true
  stopScreenshotTimer()
  startRemoteStatusPolling()
  refreshRemoteDesktopStatuses()
    .catch(() => {})
    .finally(() => {
      if (screenshotModal.source === nextSource) screenshotModal.remoteStatusLoading = false
    })
  refreshSelectedRemotePreview()
}

const resetRemoteDesktopSources = (mode = '', notice = '') => {
  stopRemoteStatusPolling()
  screenshotModal.remoteMode = mode
  screenshotModal.remoteProfiles = []
  screenshotModal.nativeProfiles = {}
  screenshotModal.localWindowActions = false
  screenshotModal.remoteStatuses = []
  screenshotModal.remoteStatusLoading = false
  screenshotModal.sourcesMessage = notice
  if (isRemoteDesktopSource.value) changeDesktopSource(LOCAL_DESKTOP_SOURCE)
}

const applyRemoteStatusResponse = (statusResponse) => {
  const mode = String(statusResponse?.data?.mode || '').toLowerCase()
  if (mode !== 'embedded') {
    resetRemoteDesktopSources(mode, mode === 'external' ? '外部 1Remote 模式不提供网页画面预览' : 'OneRemote 画面源当前不可用')
    return false
  }
  screenshotModal.remoteMode = mode
  screenshotModal.nativeProfiles = statusResponse?.data?.nativeProfiles || {}
  screenshotModal.localWindowActions = statusResponse?.data?.localWindowActions === true
  screenshotModal.remoteStatuses = Array.isArray(statusResponse?.data?.managedSessions)
    ? statusResponse?.data?.managedSessions
    : []
  return true
}

const refreshRemoteDesktopStatuses = async ({ force = false } = {}) => {
  if (remoteStatusRequest && !force) return remoteStatusRequest
  const requestID = screenshotSourcesRequest
  const statusRequestID = ++remoteStatusRequestSequence
  const request = apiMethods.oneRemoteGetStatus()
  remoteStatusRequest = request
  try {
    const response = await request
    if (
      requestID !== screenshotSourcesRequest ||
      statusRequestID !== remoteStatusRequestSequence ||
      !screenshotModal.visible
    ) return response
    applyRemoteStatusResponse(response)
    return response
  } finally {
    if (remoteStatusRequest === request) remoteStatusRequest = null
  }
}

const startRemoteStatusPolling = () => {
  stopRemoteStatusPolling()
  if (!screenshotModal.visible || !isRemoteDesktopSource.value || screenshotModal.remoteMode !== 'embedded') return
  remoteStatusTimer = setInterval(() => {
    refreshRemoteDesktopStatuses().catch(() => {})
  }, REMOTE_STATUS_INTERVAL)
}

const loadDesktopSources = async () => {
  const requestID = ++screenshotSourcesRequest
  screenshotModal.sourcesLoading = true
  screenshotModal.sourcesMessage = ''
  // 团酱和 OneRemote 独立读取，RDP 配置异常时仍保留团酱截图来源。
  const [teamResult, systemResult] = await Promise.allSettled([
    apiMethods.getAbgiTeamConnections(),
    apiMethods.getSystemConfig()
  ])
  if (requestID !== screenshotSourcesRequest) return

  const sourceMessages = []
  if (teamResult.status === 'fulfilled') {
    const response = teamResult.value
    const payload = Array.isArray(response) ? response : response?.data
    const connections = Array.isArray(payload)
      ? payload
      : (Array.isArray(payload?.connections) ? payload.connections : [])
    screenshotModal.teamConnections = connections.filter((connection) => (
      connection?.id && connection.enabled !== false && connection.hasApiKey === true
    ))
  } else {
    screenshotModal.teamConnections = []
    sourceMessages.push(teamResult.reason?.error || teamResult.reason?.message || '团酱来源加载失败')
  }

  if (systemResult.status !== 'fulfilled') {
    resetRemoteDesktopSources('', systemResult.reason?.error || systemResult.reason?.message || 'OneRemote 画面源加载失败')
    screenshotModal.sourcesMessage = [...sourceMessages, screenshotModal.sourcesMessage].filter(Boolean).join('；')
  } else if (systemResult.value?.rdpEnabled !== true) {
    resetRemoteDesktopSources('disabled', 'OneRemote RDP 功能未启用')
    screenshotModal.sourcesMessage = [...sourceMessages, screenshotModal.sourcesMessage].filter(Boolean).join('；')
  } else {
    const [profilesResult, statusResult] = await Promise.allSettled([
      apiMethods.oneRemoteGetProfiles(),
      apiMethods.oneRemoteGetStatus()
    ])
    if (requestID !== screenshotSourcesRequest) return
    if (statusResult.status !== 'fulfilled') {
      resetRemoteDesktopSources('', statusResult.reason?.error || statusResult.reason?.message || 'OneRemote 画面源加载失败')
      screenshotModal.sourcesMessage = [...sourceMessages, screenshotModal.sourcesMessage].filter(Boolean).join('；')
    } else if (!applyRemoteStatusResponse(statusResult.value)) {
      screenshotModal.sourcesMessage = [...sourceMessages, screenshotModal.sourcesMessage].filter(Boolean).join('；')
    } else {
      const profilesResponse = profilesResult.status === 'fulfilled' ? profilesResult.value : null
      screenshotModal.remoteProfiles = Array.isArray(profilesResponse?.data) ? profilesResponse.data : []
      if (profilesResult.status !== 'fulfilled') {
        sourceMessages.push(profilesResult.reason?.error || profilesResult.reason?.message || 'OneRemote RDP 档案加载失败')
      } else if (!screenshotModal.remoteProfiles.length) {
        sourceMessages.push('暂无 OneRemote RDP 档案')
      }
      screenshotModal.sourcesMessage = sourceMessages.filter(Boolean).join('；')
      startRemoteStatusPolling()
    }
  }

  if (
    !isLocalDesktopSource.value &&
    !isTeamDesktopSource.value &&
    !selectedDesktopProfile.value
  ) {
    changeDesktopSource(LOCAL_DESKTOP_SOURCE)
  } else if (isTeamDesktopSource.value && !selectedTeamConnection.value) {
    changeDesktopSource(LOCAL_DESKTOP_SOURCE)
  } else if (isTeamDesktopSource.value && !screenshotModal.teamScreenshotUrl && !screenshotModal.teamScreenshotLoading) {
    refreshTeamScreenshot().catch(() => {})
  }
  if (requestID === screenshotSourcesRequest) {
    screenshotModal.sourcesLoading = false
    screenshotModal.remoteStatusLoading = false
  }
}

const startSelectedRemoteDesktop = async () => {
  const profile = selectedDesktopProfile.value
  if (!profile || screenshotModal.remoteMode !== 'embedded') return
  screenshotModal.remoteStartLoading = true
  try {
    await apiMethods.oneRemoteStartProfile(profile.id)
    const existingStatus = screenshotModal.remoteStatuses.find((status) => status.profileId === profile.id)
    screenshotModal.remoteStatuses = [
      ...screenshotModal.remoteStatuses.filter((status) => status.profileId !== profile.id),
      { ...existingStatus, profileId: profile.id, state: 'connected', desired: true, lastError: '' }
    ]
    if (selectedDesktopProfile.value?.id === profile.id) refreshSelectedRemotePreview()
    message.success(`${profile.name} 已连接`)
    try {
      // 强制发起新请求，避免启动前尚未返回的轮询状态覆盖已连接状态。
      await refreshRemoteDesktopStatuses({ force: true })
    } catch (_) {
      message.warning('RDP 已连接，但最新状态暂时无法读取')
    }
  } catch (error) {
    message.error(error?.error || error?.message || 'RDP 档案启动失败')
  } finally {
    screenshotModal.remoteStartLoading = false
  }
}

const openSelectedRemoteDesktop = async () => {
  const profile = selectedDesktopProfile.value
  if (!profile) return
  const status = screenshotModal.remoteStatuses.find((item) => item.profileId === profile.id)
  if (usesNativeDesktop(profile.id, status, screenshotModal.nativeProfiles)) {
    if (screenshotModal.localWindowActions) {
      try {
        await apiMethods.oneRemoteOpenNativeWall(profile.id)
      } catch (err) {
        message.error(err?.error || err?.message || '无法打开本机桌面墙')
      }
    }
    return
  }
  // 从首页预览进入完整桌面时，沿用管理页的手机返回方式。
  openRemoteDesktop(router, profile.id)
}

const openScreenshot = () => {
  stopScreenshotTimer()
  screenshotModal.sourcesLoading = true
  // 远程来源重新打开时先丢弃旧状态，避免会话已停止却短暂连接旧画面。
  if (isRemoteDesktopSource.value) {
    screenshotModal.remoteStatuses = []
    screenshotModal.remoteStatusLoading = true
  }
  screenshotModal.visible = true
  isAutoRefresh.value = true
  if (isLocalDesktopSource.value) {
    refreshLocalScreenshot()
    startAutoRefresh()
  } else if (isTeamDesktopSource.value) {
    refreshTeamScreenshot().catch(() => {})
    startAutoRefresh()
  }
  loadDesktopSources()
}

const toggleAutoRefresh = () => {
  if (isRemoteDesktopSource.value) {
    refreshSelectedRemotePreview()
    return
  }
  isAutoRefresh.value = !isAutoRefresh.value
  if (isAutoRefresh.value) {
    startAutoRefresh()
    message.success('已开启自动刷新')
  } else {
    stopScreenshotTimer()
    message.success('已暂停自动刷新')
  }
}

const closeScreenshot = () => {
  screenshotModal.visible = false
  stopScreenshotTimer()
  stopRemoteStatusPolling()
  clearTeamScreenshot()
  screenshotSourcesRequest += 1
  screenshotModal.sourcesLoading = false
  screenshotModal.remoteStatusLoading = false
  // 重置自动刷新状态
  isAutoRefresh.value = true
}

// 监听键盘事件，支持按R键手动刷新
const handleKeyDown = (event) => {
  // 只在截图模态框打开时处理
  if (!screenshotModal.visible) return

  if (event.key === 'r' || event.key === 'R') {
    event.preventDefault()
    refreshScreenshot()
    message.info(isRemoteDesktopSource.value ? '正在重新连接远程画面' : '已手动刷新截图')
  }
}

// 在组件挂载时添加键盘事件监听
onMounted(() => {
  window.addEventListener('keydown', handleKeyDown)
})

// 在组件卸载时移除键盘事件监听
onUnmounted(() => {
  window.removeEventListener('keydown', handleKeyDown)
  stopScreenshotTimer()
  stopRemoteStatusPolling()
  clearTeamScreenshot()
  screenshotSourcesRequest += 1
})

const onScreenshotLoad = () => {
  fitImage()
  // 重置位置
  imagePosition.value = { x: 0, y: 0 }
}

const zoomIn = () => {
  isZoomed.value = true;
  zoomScale.value = Math.min(zoomScale.value + 0.2, 6)
}

const zoomOut = () => {
  if (!isZoomed.value) return;
  zoomScale.value = Math.max(zoomScale.value - 0.2, 0.2)
  // 如果缩小到1倍以下，重置位置
  if (zoomScale.value <= 1) {
    fitImage()
  }
}

const fitImage = () => {
  isZoomed.value = false;
  zoomScale.value = 1
  imagePosition.value = { x: 0, y: 0 }
}

// 鼠标滚轮缩放
const handleWheel = (event) => {
  if (!isZoomed.value) return

  event.preventDefault()
  const delta = event.deltaY > 0 ? -0.2 : 0.2
  const newScale = Math.max(0.2, Math.min(6, zoomScale.value + delta))

  // 计算鼠标位置相对于图片中心的偏移
  const rect = event.currentTarget.getBoundingClientRect()
  const mouseX = event.clientX - rect.left - rect.width / 2
  const mouseY = event.clientY - rect.top - rect.height / 2

  // 计算缩放后的位置调整
  const scaleRatio = newScale / zoomScale.value
  imagePosition.value.x = imagePosition.value.x * scaleRatio + mouseX * (1 - scaleRatio)
  imagePosition.value.y = imagePosition.value.y * scaleRatio + mouseY * (1 - scaleRatio)

  zoomScale.value = newScale
}

// 拖动功能
const startDrag = (event) => {
  if (!isZoomed.value) return
  event.preventDefault()
  isDragging.value = true
  dragStart.value = {
    x: event.clientX - imagePosition.value.x,
    y: event.clientY - imagePosition.value.y
  }
}

const doDrag = (event) => {
  if (!isDragging.value || !isZoomed.value) return
  event.preventDefault()

  imagePosition.value = {
    x: event.clientX - dragStart.value.x,
    y: event.clientY - dragStart.value.y
  }
}

const stopDrag = () => {
  isDragging.value = false
}

// 触摸事件处理
const handleTouchStart = (event) => {
  if (!isZoomed.value) return
  event.preventDefault()
  if (event.touches.length === 1) {
    isDragging.value = true
    dragStart.value = {
      x: event.touches[0].clientX - imagePosition.value.x,
      y: event.touches[0].clientY - imagePosition.value.y
    }
  }
}

const handleTouchMove = (event) => {
  if (!isDragging.value || !isZoomed.value || event.touches.length !== 1) return
  event.preventDefault()

  imagePosition.value = {
    x: event.touches[0].clientX - dragStart.value.x,
    y: event.touches[0].clientY - dragStart.value.y
  }
}

const handleTouchEnd = () => {
  isDragging.value = false
}

// --- 认证与基础 ---
const handleLogout = () => {
  try {
    localStorage.removeItem('aBgiToken')
    router.push('/login')
  } catch (err) {
    console.error(err)
    router.push('/login')
  }
}

// --- 动画与轮播 ---
const animeCanvas = ref(null)
const carouselImages = ref([])
const currentImageIndex = ref(0)
const headerCarouselImages = ref([])
const headerCurrentImageIndex = ref(0)
let headerCarouselInterval = null
let carouselInterval = null
// 状态请求与动效共用生命周期标识，卸载后禁止异步回调重启任务。
let homeActive = false
let statusTimeout = null
let statusInFlight = false
let statusRequestGeneration = 0
let statusRefreshPending = false
let statusClockInterval = null
let carouselDueAt = 0
let carouselRemaining = 10000
let headerCarouselDueAt = 0
let headerCarouselRemaining = 6000
let petals = []
let animationId = null
const isUniappReady = ref(false)
let cleanupSakuraAnimation = null
let resumeSakuraAnimation = null
let cancelDeferredMountTasks = null

const currentImage = computed(() => {
  if (carouselImages.value.length > 0) {
    return carouselImages.value[currentImageIndex.value]
  }
  return null
})

const visibleHeaderSlides = computed(() => (
  buildPriorityCarouselWindow(headerCarouselImages.value, headerCurrentImageIndex.value, 1)
))

// 中文注释：同步剔除横幅和侧栏中的失效地址，列表为空时由现有背景自然显示。
const handleHomeImageError = event => {
  const image = event?.currentTarget
  const failedUrl = image?.getAttribute('src') || image?.currentSrc
  image?.removeAttribute('src')
  if (!failedUrl) return
  carouselImages.value = carouselImages.value.filter(url => url !== failedUrl)
  headerCarouselImages.value = headerCarouselImages.value.filter(url => url !== failedUrl)
  currentImageIndex.value = carouselImages.value.length ? currentImageIndex.value % carouselImages.value.length : 0
  headerCurrentImageIndex.value = headerCarouselImages.value.length ? headerCurrentImageIndex.value % headerCarouselImages.value.length : 0
  if (!carouselImages.value.length && carouselInterval !== null) {
    clearTimeout(carouselInterval)
    carouselInterval = null
  }
  if (!headerCarouselImages.value.length && headerCarouselInterval !== null) {
    clearTimeout(headerCarouselInterval)
    headerCarouselInterval = null
  }
}

// --- 状态数据 ---
const statusData = reactive({
  group: '加载中...',
  ExpectedToEnd: '...',
  line: '...',
  progress: '...',
  running: '...',
  jsProgress: '...',
  scriptName: '...',
  isAdmin: null,
  title:'运行状态监控'
})
const statusNow = ref(Date.now())
const statusSampledAt = ref(null)

const formattedExpectedToEnd = computed(() => {
  const text = String(statusData.ExpectedToEnd || '')
  if (!text) return '没有归档记录'

  return text.replace(/【(时长|已经运行)：([^】]+)】/g, (fullText, label, duration) => {
    return `【${label}：${formatGoDuration(duration)}】`
  })
})

const parseLocalDateTime = (value) => {
  const match = String(value || '').trim().match(/^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})$/)
  if (!match) return null

  const [, year, month, day, hour, minute, second] = match
  const date = new Date(
    Number(year),
    Number(month) - 1,
    Number(day),
    Number(hour),
    Number(minute),
    Number(second)
  )
  const time = date.getTime()
  return Number.isNaN(time) ? null : time
}

const expectedTiming = computed(() => {
  const text = String(statusData.ExpectedToEnd || '')
  const startText = text.match(/【时间：([^】]+)】/)?.[1]
  const durationTexts = [...text.matchAll(/【时长：([^】]+)】/g)].map((match) => match[1])
  const durationText = durationTexts[0]
  const expectedEndText = text.match(/【预计：([^】]+)】/)?.[1]
  const alreadyRunText = text.match(/【已经运行：([^】]+)】/)?.[1]

  const startMs = parseLocalDateTime(startText)
  const expectedEndMs = parseLocalDateTime(expectedEndText)
  const durationMs = averageArchiveDurationMs(durationTexts) || (
    startMs !== null && expectedEndMs !== null ? expectedEndMs - startMs : 0
  )
  const alreadyRunMs = parseOptionalGoDurationMs(alreadyRunText)

  if (durationMs <= 0) return null

  return {
    startMs,
    expectedEndMs: expectedEndMs ?? (startMs !== null ? startMs + durationMs : null),
    durationMs,
    alreadyRunMs,
    durationText,
    expectedEndText
  }
})

const extractPercent = (value) => {
  const text = String(value || '')
  const percentMatch = text.match(/(\d+(?:\.\d+)?)\s*%/)
  if (percentMatch) return Number(percentMatch[1])

  const fractionMatch = text.match(/(\d+)\s*\/\s*(\d+)/)
  if (fractionMatch) {
    const current = Number(fractionMatch[1])
    const total = Number(fractionMatch[2])
    if (total > 0) return (current / total) * 100
  }

  return null
}

const statusProgressPercent = computed(() => {
  const timing = expectedTiming.value
  return calculateRuntimeProgressPercent({
    totalDurationMs: timing?.durationMs,
    alreadyRunMs: timing?.alreadyRunMs ?? null,
    expectedEndMs: timing?.expectedEndMs,
    startMs: timing?.startMs,
    sampledAtMs: statusSampledAt.value,
    nowMs: statusNow.value,
    isRunning: statusData.running === true,
    isCompleted: hasRuntimeCompleted({
      group: statusData.group,
      progress: statusData.progress
    }),
    fallbackPercent: extractPercent(statusData.progress) ?? extractPercent(statusData.jsProgress) ?? 0
  })
})

const statusProgressLabel = computed(() => {
  const text = String(statusData.progress || '').trim()
  const fractionMatch = text.match(/(\d+\s*\/\s*\d+)/)
  if (fractionMatch) return `[${fractionMatch[1].replace(/\s/g, '')}]`
  return text && text !== '...' ? text : '[--/--]'
})

const activeProgressChunks = computed(() => getActiveProgressChunks(statusProgressPercent.value))

// 将后端布尔状态与完成标记转换为稳定的人类可读文案。
const displayRunningText = computed(() => {
  if (statusData.running === true) return '运行中'
  if (hasRuntimeCompleted({ group: statusData.group, progress: statusData.progress })) return '已完成'
  const running = String(statusData.running ?? '').toLowerCase()
  if (running.includes('异常') || running.includes('失败') || running.includes('error')) return '异常'
  return running === '...' ? '加载中' : '空闲中'
})

// 数组和 JSON 数组统一去除空项，不将空配置组显示为方括号。
const displayGroupText = computed(() => {
  const group = statusData.group
  if (group == null || (typeof group === 'string' && !group.trim())) return '暂无运行配置组'
  let items = group
  if (typeof group === 'string' && group.trim().startsWith('[')) {
    try { items = JSON.parse(group) } catch { return group }
  }
  if (Array.isArray(items)) {
    return items.map(item => String(item ?? '').trim()).filter(Boolean).join(' / ') || '暂无运行配置组'
  }
  return group
})

// 优先识别原生布尔运行态及完成标记，兼容原有字符串状态。
const runningStateClass = computed(() => {
  if (statusData.running === true) return 'is-running'
  if (hasRuntimeCompleted({ group: statusData.group, progress: statusData.progress })) return 'is-complete'
  const running = String(statusData.running || '').toLowerCase()
  if (running.includes('运行') || running.includes('running') || running.includes('执行')) return 'is-running'
  if (running.includes('完成') || running.includes('complete') || running.includes('success')) return 'is-complete'
  if (running.includes('失败') || running.includes('error') || running.includes('异常')) return 'is-error'
  return 'is-idle'
})

// --- BGI上传逻辑 ---
const uploadBgiModal = reactive({ visible: false, loading: false, selectedFile: null, uploadProgress: 0 })
const updateNotesModal = reactive({ visible: false, loading: false, notes: [] })
const showSupportModals = computed(() => (
  oneLongModal.visible ||
  oneRemoteModal.visible ||
  updateNotesModal.visible
))
const showMediaModals = computed(() => (
  screenshotModal.visible ||
  uploadBgiModal.visible
))

const handleUploadBgiClick = () => {
  uploadBgiModal.selectedFile = null
  uploadBgiModal.uploadProgress = 0
  uploadBgiModal.visible = true
}

const handleBgiFileSelect = (event) => {
  const file = event.target.files?.[0]
  if (!file) return
  if (!file.name.endsWith('.zip') && !file.name.endsWith('.7z')) {
    message.error('只能选择 .zip 或 .7z！')
    return
  }
  if (file.size > 600 * 1024 * 1024) {
    message.error('文件过大！')
    return
  }
  uploadBgiModal.selectedFile = file
}

const handleUploadBgiOk = async () => {
  if (!uploadBgiModal.selectedFile) return message.warning('请先选择文件')
  uploadBgiModal.loading = true
  
  const formData = new FormData()
  formData.append('file', uploadBgiModal.selectedFile)
  const xhr = new XMLHttpRequest()
  
  xhr.upload.addEventListener('progress', (e) => {
    if (e.lengthComputable) {
      uploadBgiModal.uploadProgress = Math.round((e.loaded / e.total) * 100)
    }
  })
  
  xhr.addEventListener('load', () => {
    uploadBgiModal.loading = false
    if (xhr.status === 200) {
      message.success('更新成功，请重启')
      uploadBgiModal.visible = false
    } else {
      message.error('更新失败')
    }
  })
  
  xhr.addEventListener('error', () => { uploadBgiModal.loading = false; message.error('网络错误') })
  
  try {
    const token = readHomeStorage('aBgiToken')
    xhr.open('POST', '/api/UpdateBgi/Upload')
    if (token) xhr.setRequestHeader('Authorization', token)
    xhr.send(formData)
  } catch (e) {
    uploadBgiModal.loading = false
  }
}

const handleUploadBgiCancel = () => { uploadBgiModal.visible = false }

const openUpdateNotes = async () => {
  updateNotesModal.visible = true
  updateNotesModal.loading = true
  try {
    const res = await apiMethods.getUpdateNotes()
    updateNotesModal.notes = res?.data || []
  } catch (e) {
    console.error('获取更新说明失败', e)
    message.error('获取更新说明失败')
  } finally {
    updateNotesModal.loading = false
  }
}

// --- 其他功能按钮逻辑 ---
const handleCloseBgi = () => {
    Modal.confirm({
        title: '确认关闭？', content: '是否关闭【BGI和原神】？',
        onOk: async () => {
            try { await apiMethods.closeBgi(); message.success('已发送关闭指令') } 
            catch(e) { message.error('失败') }
        }
    })
}

const sendImage = () => {
    Modal.confirm({
        title: '发送截图', content: '确认发送当前截图？',
        onOk: async () => {
             try { const res = await apiMethods.sendImage(); Modal.info({content: res.data || '成功'}) }
             catch(e) { message.error('失败') }
        }
    })
}

const abgiRestarting = ref(false) // 锁定正在发送或检测的重启操作。
const abgiRestartElapsed = ref(0) // 显示服务恢复等待时长。
let abgiRestartToken = 0 // 页面离开后作废未完成的检测。
const indexSXBtn = async () => { // 只发送一次重启请求，随后仅检测服务。
    if (abgiRestarting.value) return // 防止连续点击重复请求。
    abgiRestarting.value = true // 获取当前页面的操作锁。
    abgiRestartElapsed.value = 0 // 重置本次检测计时。
    const token = ++abgiRestartToken // 标识本次异步流程。
    try { // 获取准确旧实例，避免重放到新实例。
        const previous = await apiMethods.aBgiGetCurrentVersion({ timeout: 3000, params: { restartCheck: Date.now() } }) // 读取无缓存的健康状态。
        if (token !== abgiRestartToken) return // 页面离开后不再发送重启。
        if (!previous?.instanceId) throw new Error('当前后端尚不支持安全重启，请更新主程序与重启助手后重试') // 旧服务不能提供安全重启凭据。
        try { // HTTP 响应中断时继续只读检测。
            const response = await apiMethods.indexSX(previous.instanceId) // 使用 POST 绑定请求目标实例。
            if (!response?.restartScheduled) throw new Error(response?.msg || '未安排重启') // 不把失败响应当作成功。
        } catch (error) { // 业务失败立即展示，网络中断则等待恢复。
            if (!isRestartDisconnect(error)) throw error // 禁止自动重复下发请求。
        } // 结束请求发送。
        const startedAt = Date.now() // 记录检测起点。
        while (token === abgiRestartToken && Date.now() - startedAt < RESTART_TIMEOUT_MS) { // 有界检测新服务。
            await new Promise(resolve => setTimeout(resolve, 1500)) // 避免高频访问。
            if (token !== abgiRestartToken) return // 页面离开后停止检测。
            abgiRestartElapsed.value = Math.floor((Date.now() - startedAt) / 1000) // 更新可见计时。
            try { // 退出期间连接中断属于正常状态。
                const health = await apiMethods.aBgiGetCurrentVersion({ timeout: 3000, params: { restartCheck: Date.now() } }) // 仅读取健康接口。
                if (token !== abgiRestartToken) return // 丢弃已失效的响应。
                if (isRestartReady(health, previous.instanceId, previous.version)) { // 同版本的新实例才算重启完成。
                    message.success('ABGI 已重新启动') // 确认服务恢复后提示成功。
                    window.location.reload() // 从新服务加载页面状态。
                    return // 结束本次操作。
                } // 结束健康判断。
            } catch { /* 重启期间继续检测，不再次发送重启。 */ } // 保留同一个检测流程。
        } // 结束检测循环。
        if (token === abgiRestartToken) throw new Error('暂未确认 ABGI 重启成功，请查看程序目录的 restart_auto-bgi.log') // 超时后不无限显示重启中。
    } catch (error) { // 显示后端真实失败原因。
        if (token === abgiRestartToken) message.error(error?.msg || error?.error || error?.message || '重启失败') // 页面离开后不再弹窗。
    } finally { // 结束或取消时释放按钮。
        if (token === abgiRestartToken) abgiRestarting.value = false // 避免旧流程影响新的操作。
    } // 结束状态清理。
} // 结束首页重启。

const createMenuItem = (key, text, groupKey, groupTitle, options = {}) => ({
  key,
  text,
  groupKey,
  groupTitle,
  ...options
})

const handleMenuClick = (btn) => {
  if (!btn) return
  if (typeof btn.action === 'function') {
    btn.action()
    return
  }
  if (btn.route) {
    router.push(btn.route)
    return
  }
  if (btn.externalUrl) {
    window.open(btn.externalUrl, '_blank', 'noopener,noreferrer')
  }
}

const menuContext = reactive({
  visible: false,
  x: 0,
  y: 0,
  menu: null,
  loading: false
})
const favoriteMenuKeys = ref([])
const favoriteMenusLoading = ref(false)
const favoriteMenusError = ref('')
const favoriteSortSaving = ref(false)
const maaEnabled = ref(false)
const favoriteDrag = reactive({
  draggingKey: '',
  overKey: ''
})
const SECTION_EXPANDED_KEY = 'home-section-default-expanded'
const sectionDefaultExpanded = ref(readHomeStorage(SECTION_EXPANDED_KEY) === 'true')
const sectionCollapsed = reactive({
  realtime: !sectionDefaultExpanded.value,
  analysis: !sectionDefaultExpanded.value,
  automation: !sectionDefaultExpanded.value,
  command: !sectionDefaultExpanded.value
})

const onSectionToggleChange = () => {
  writeHomeStorage(SECTION_EXPANDED_KEY, String(sectionDefaultExpanded.value))
  Object.keys(sectionCollapsed).forEach((key) => {
    sectionCollapsed[key] = !sectionDefaultExpanded.value
  })
}

const BG_TRANSPARENT_KEY = 'home-bg-transparent'
const bgTransparent = ref(readHomeStorage(BG_TRANSPARENT_KEY) === 'true')

const onBgTransparentChange = () => {
  writeHomeStorage(BG_TRANSPARENT_KEY, String(bgTransparent.value))
}

const toggleMenuSection = (sectionKey) => {
  sectionCollapsed[sectionKey] = !sectionCollapsed[sectionKey]
}

const closeMenuContextMenu = () => {
  menuContext.visible = false
  menuContext.menu = null
  menuContext.loading = false
}

const openMenuContextMenu = (event, menu) => {
  const popupWidth = 190
  const popupHeight = 118
  const padding = 12
  menuContext.menu = menu
  menuContext.visible = true
  menuContext.loading = false
  menuContext.x = Math.max(padding, Math.min(event.clientX, window.innerWidth - popupWidth - padding))
  menuContext.y = Math.max(padding, Math.min(event.clientY, window.innerHeight - popupHeight - padding))
}

// 触屏长按只复用原右键菜单；滚动、结束或多指触控立即取消计时。
let menuLongPressTimer = null
let menuTouchOrigin = null
let suppressMenuClickUntil = 0
const cancelMenuLongPress = () => {
  if (menuLongPressTimer !== null) clearTimeout(menuLongPressTimer)
  menuLongPressTimer = null
  menuTouchOrigin = null
}
const startMenuLongPress = (event, menu) => {
  cancelMenuLongPress()
  suppressMenuClickUntil = 0
  if (event.touches.length !== 1) return
  const { clientX, clientY } = event.touches[0]
  menuTouchOrigin = { clientX, clientY }
  menuLongPressTimer = setTimeout(() => {
    menuLongPressTimer = null
    suppressMenuClickUntil = Infinity
    openMenuContextMenu({ clientX, clientY }, menu)
  }, 480)
}
const moveMenuLongPress = (event) => {
  const touch = event.touches[0]
  if (!menuTouchOrigin) return
  if (event.touches.length !== 1 || Math.hypot(touch.clientX - menuTouchOrigin.clientX, touch.clientY - menuTouchOrigin.clientY) > 10) {
    endMenuLongPress()
  }
}
const endMenuLongPress = () => {
  cancelMenuLongPress()
  if (suppressMenuClickUntil === Infinity) suppressMenuClickUntil = Date.now() + 800
}
// 在捕获阶段吞掉长按后的那一次合成点击，避免跳转或误关刚打开的菜单。
const swallowMenuLongPressClick = (event) => {
  if (!suppressMenuClickUntil || event.detail === 0) return
  const shouldSuppress = Date.now() <= suppressMenuClickUntil
  suppressMenuClickUntil = 0
  if (!shouldSuppress) return
  event.preventDefault()
  event.stopImmediatePropagation()
}

const isFavoriteMenu = (menuKey) => favoriteMenuKeys.value.includes(menuKey)

const persistFavoriteMenuOrder = async (menuKeys, options = {}) => {
  const nextOrder = Array.isArray(menuKeys) ? [...menuKeys] : []
  favoriteMenuKeys.value = nextOrder
  favoriteSortSaving.value = true
  try {
    await apiMethods.reorderHomeFavoriteMenus(nextOrder)
    if (!options.silentSuccess) {
      message.success('常用菜单排序已保存')
    }
  } catch (e) {
    message.error('保存常用菜单排序失败')
    await loadFavoriteMenus()
  } finally {
    favoriteSortSaving.value = false
  }
}

const moveFavoriteMenuKey = (menuKeys, fromKey, toKey) => {
  const nextOrder = [...menuKeys]
  const fromIndex = nextOrder.indexOf(fromKey)
  const toIndex = nextOrder.indexOf(toKey)
  if (fromIndex === -1 || toIndex === -1 || fromIndex === toIndex) {
    return nextOrder
  }
  const [draggingItem] = nextOrder.splice(fromIndex, 1)
  nextOrder.splice(toIndex, 0, draggingItem)
  return nextOrder
}

const handleFavoriteDragStart = (event, menu) => {
  if (!menu?.key) return
  cancelMenuLongPress() // 原生拖拽启动时不再额外触发触屏长按菜单。
  closeMenuContextMenu()
  favoriteDrag.draggingKey = menu.key
  favoriteDrag.overKey = menu.key
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', menu.key)
  }
}

const handleFavoriteDragEnter = (menu) => {
  if (!favoriteDrag.draggingKey || !menu?.key) return
  favoriteDrag.overKey = menu.key
}

const handleFavoriteDragOver = (menu) => {
  if (!favoriteDrag.draggingKey || !menu?.key) return
  favoriteDrag.overKey = menu.key
}

const handleFavoriteDrop = async (menu) => {
  const draggingKey = favoriteDrag.draggingKey
  const targetKey = menu?.key
  favoriteDrag.overKey = ''
  favoriteDrag.draggingKey = ''
  if (!draggingKey || !targetKey || draggingKey === targetKey || favoriteSortSaving.value) {
    return
  }
  const nextOrder = moveFavoriteMenuKey(favoriteMenuKeys.value, draggingKey, targetKey)
  if (nextOrder.join('|') === favoriteMenuKeys.value.join('|')) {
    return
  }
  await persistFavoriteMenuOrder(nextOrder, { silentSuccess: true })
}

const handleFavoriteDragEnd = () => {
  favoriteDrag.draggingKey = ''
  favoriteDrag.overKey = ''
}

// --- 按钮定义 ---
const realTimeButtons = [
  createMenuItem('realtime-desktop', '查看桌面', 'realtime', '🔍 实时监测', { action: openScreenshot }),
  createMenuItem('realtime-screen-share', '屏幕共享', 'realtime', '🔍 实时监测', { route: '/screen' }),
  createMenuItem('realtime-send-image', '发送截图', 'realtime', '🔍 实时监测', { action: sendImage }),
  createMenuItem('realtime-log', '实时日志', 'realtime', '🔍 实时监测', { route: '/log' }),
  createMenuItem('realtime-auto-log', 'ABGI日志查询', 'realtime', '🔍 实时监测', { route: '/autoLog' })
]

const dataAnalysisButtons = ref([
  createMenuItem('analysis-auto-artifacts', '查看狗粮日志', 'data-analysis', '📊 数据分析', { route: '/getAutoArtifactsPro' }),
  createMenuItem('analysis-log-analysis', '屑荧进村', 'data-analysis', '📊 数据分析', { route: '/logAnalysis' }),
  createMenuItem('analysis-archive', '归档查询', 'data-analysis', '📊 数据分析', { route: '/archive' }),
  createMenuItem('analysis-bag-statistics', '旅行者札记', 'data-analysis', '📊 数据分析', { route: '/BagStatistics' }),
  // 望月与其他本地统计工具共用首页搜索、收藏和跳转。
  createMenuItem('analysis-moongazer', '望月', 'data-analysis', '📊 数据分析', { route: '/Moongazer' }),
  createMenuItem('analysis-morale', '摩拉收益', 'data-analysis', '📊 数据分析', { route: '/Morale' }),
  createMenuItem('analysis-other', '配置组运行情况', 'data-analysis', '📊 数据分析', { route: '/other' }),
  createMenuItem('analysis-collection-management', '采集管理', 'data-analysis', '📊 数据分析', { route: '/CollectionManagement' }),
  createMenuItem('analysis-red-blood', '回血复活统计', 'data-analysis', '📊 数据分析', { route: '/RedBloodStats' }),
  createMenuItem('analysis-auto-fishing-teyvat', '提瓦特自动钓鱼', 'data-analysis', '📊 数据分析', { route: '/autoFishingTeyvat' }),
  createMenuItem('analysis-abundant-ore', '矿产看板', 'data-analysis', '📊 数据分析', { route: '/abundantOre' }),
  createMenuItem('analysis-auto-hoeing-one-dragon', '锄地一条龙', 'data-analysis', '📊 数据分析', { route: '/autoHoeingOneDragon' })
])

const baseAutomationButtons = [
  // 从自动化控制进入 BetterGI 原生一条龙流程设计器。
  createMenuItem('automation-bgi-flow', 'BGI一条龙编排', 'automation', '🚀 自动化控制', { route: '/BgiFlow' }),
  createMenuItem('automation-one-long', '一条龙启动', 'automation', '🚀 自动化控制', { action: () => { oneLongModal.visible = true; handleOneLongLoad() } }),
  createMenuItem('automation-one-remote', '1Remote管理', 'automation', '🚀 自动化控制', { route: '/OneRemote' }),
  createMenuItem('automation-session-actions', '预定程序', 'automation', '🚀 自动化控制', { route: '/SessionActions' }),
  createMenuItem('automation-hot-key', 'BGI快捷键', 'automation', '🚀 自动化控制', { route: '/HotKey' }),
  createMenuItem('automation-macro-recorder', '宏录制', 'automation', '🚀 自动化控制', { route: '/MacroRecorder' }),
  createMenuItem('automation-close-bgi', '关闭BGI和原神', 'automation', '🚀 自动化控制', { action: handleCloseBgi }),
  createMenuItem('automation-list-groups', '调度圣坛', 'automation', '🚀 自动化控制', { route: '/listGroups' }),
  createMenuItem('automation-backup-management', '备份管理', 'automation', '🚀 自动化控制', { route: '/Backup' }),
  createMenuItem('automation-new-js-names', '脚本屋', 'automation', '🚀 自动化控制', { route: '/newJsNames' }),
  createMenuItem('automation-online', '联机管理', 'automation', '🚀 自动化控制', { route: '/Online' }),
  createMenuItem('automation-task-cron', '凯瑟琳值班表', 'automation', '🚀 自动化控制', { route: '/TaskCron' }),
  createMenuItem('automation-zzz-one-dragon', '绝区零一条龙', 'automation', '🚀 自动化控制', { route: '/ZzzOneDragon' }),
  createMenuItem('automation-maa', 'Maa控制台', 'automation', '🚀 自动化控制', { route: '/Maa' }),
  createMenuItem('automation-character-plan', '角色养成一条龙', 'automation', '🚀 自动化控制', { route: '/CharacterPlan' }),
  createMenuItem('automation-log-keyword', '日志行为编排', 'automation', '🚀 自动化控制', { route: '/LogKeywordAutomation' }),
  // 将条件触发和动作编排入口放在现有自动化控制分组中。
  createMenuItem('automation-management', '自动化管理', 'automation', '🚀 自动化控制', { route: '/AutomationManagement' }),
  createMenuItem('automation-script-management', '凯瑟琳工坊', 'automation', '🚀 自动化控制', { route: '/ScriptManagement' })
]

const automationButtons = computed(() => {
  return baseAutomationButtons.filter((item) => {
    if (item.key === 'automation-maa') return maaEnabled.value
    return true
  })
})

const bgiButtons = ref([
  createMenuItem('command-ai-chat', 'AI助手', 'command', '🧭 提瓦特指挥所', { route: '/AiChat' }),
  createMenuItem('command-obs-video', '录屏管理', 'command', '🧭 提瓦特指挥所', { route: '/obsVideo' }),
  createMenuItem('command-git-log', '仓库管理', 'command', '🧭 提瓦特指挥所', { route: '/GitLog' }),
  createMenuItem('command-bgi-repo', 'ABGI仓库', 'command', '🧭 提瓦特指挥所', { route: '/Repository' }),
  createMenuItem('command-abgi-team', '团酱', 'command', '🧭 提瓦特指挥所', { route: '/AbgiTeam' }),
  createMenuItem('command-genshin-update', '更新原神客户端', 'command', '🧭 提瓦特指挥所', { action: () => { genshinUpdateOpen.value = true } }),
  createMenuItem('command-upload-bgi', '手动更新BGI', 'command', '🧭 提瓦特指挥所', { action: handleUploadBgiClick }),
  createMenuItem('command-mys-sign-in', '米游社账户管理', 'command', '🧭 提瓦特指挥所', { route: '/MysAccounts' }),
  createMenuItem('command-mys-tool', '战斗策略', 'command', '🧭 提瓦特指挥所', { route: '/MysTool' }),
  createMenuItem('command-gacha-log', '祈愿记录', 'command', '🧭 提瓦特指挥所', { route: '/GachaLog' }),
  createMenuItem('command-config', 'ABGI设置', 'command', '🧭 提瓦特指挥所', { route: '/Config' }),
  createMenuItem('command-bgi-config', 'BGI一条龙配置', 'command', '🧭 提瓦特指挥所', { route: '/BgiConfig' }),
  createMenuItem('command-update', '检查更新', 'command', '🧭 提瓦特指挥所', { action: () => router.push('/Update') }),
  createMenuItem('command-logout', '退出登录', 'command', '🧭 提瓦特指挥所', { action: handleLogout })
])

const allMenuMap = computed(() => {
  const map = new Map()
  ;[
    ...realTimeButtons,
    ...dataAnalysisButtons.value,
    ...automationButtons.value,
    ...bgiButtons.value
  ].forEach((item) => {
    map.set(item.key, item)
  })
  return map
})

// 快搜始终从当前可见菜单映射生成，自动继承 Maa 开关及原有动作。
const quickSearchOpen = ref(false)
const quickSearchQuery = ref('')
const quickSearchInput = ref(null)
const quickSearchDialog = ref(null)
let quickSearchPreviousFocus = null
const quickSearchAliases = {
  'realtime-desktop': '桌面 截图 远控 远程控制',
  'realtime-screen-share': '远控 远程控制 屏幕',
  'analysis-log-analysis': '日志 分析',
  'analysis-bag-statistics': '背包 统计',
  'automation-one-long': '一条龙 启动 运行 配置',
  'automation-one-remote': '远控 远程控制 远程桌面 rdp',
  'automation-session-actions': '定时 计划 预定',
  'automation-list-groups': '配置 配置组 调度',
  'automation-task-cron': '定时 计划 cron',
  'automation-new-js-names': '脚本 js',
  'automation-script-management': '脚本 管理 工坊',
  'automation-bgi-flow': '脚本 流程 编排 配置',
  'command-gacha-log': '抽卡 祈愿',
  'command-config': '配置 设置',
  'command-bgi-config': '配置 设置 一条龙'
}
const quickSearchResults = computed(() => {
  const terms = quickSearchQuery.value.trim().toLowerCase().split(/\s+/).filter(Boolean)
  return [...allMenuMap.value.values()].filter(btn => {
    const haystack = `${btn.text} ${btn.groupTitle} ${quickSearchAliases[btn.key] || ''}`.toLowerCase()
    return terms.every(term => haystack.includes(term))
  })
})
const openQuickSearch = async () => {
  if (quickSearchOpen.value) return
  closeMenuContextMenu()
  quickSearchPreviousFocus = document.activeElement
  quickSearchQuery.value = ''
  quickSearchOpen.value = true
  await nextTick()
  quickSearchInput.value?.focus()
}
const closeQuickSearch = () => {
  quickSearchOpen.value = false
  if (quickSearchPreviousFocus?.isConnected) quickSearchPreviousFocus.focus()
  quickSearchPreviousFocus = null
}
const selectQuickSearchResult = (btn) => {
  if (!btn) return
  closeQuickSearch()
  handleMenuClick(btn)
}
// 键盘仅在非编辑状态唤起快搜，不拦截现有弹窗中的输入与快捷键。
const handleQuickSearchKeyDown = (event) => {
  if (quickSearchOpen.value) {
    if (event.key === 'Escape') {
      event.preventDefault()
      closeQuickSearch()
    }
    return
  }
  const target = event.target
  const isEditing = target instanceof Element && (target.closest('input, textarea, select, [role="textbox"]') || target.isContentEditable)
  if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || event.isComposing || isEditing) return
  if (showSupportModals.value || showMediaModals.value || genshinUpdateOpen.value || document.querySelector('.ant-modal-wrap:not([style*="display: none"])')) return
  event.preventDefault()
  openQuickSearch()
}
// 焦点只在搜索弹窗内循环，关闭后交还唤起它的按钮。
const trapQuickSearchFocus = (event) => {
  const controls = quickSearchDialog.value?.querySelectorAll('button:not(:disabled), input')
  if (!controls?.length) return
  const first = controls[0]
  const last = controls[controls.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

const favoriteMenus = computed(() => {
  return favoriteMenuKeys.value
    .map((menuKey) => allMenuMap.value.get(menuKey))
    .filter(Boolean)
})

const loadFeatureFlags = async () => {
  try {
    const appConfig = await apiMethods.getConfig()
    maaEnabled.value = Boolean(appConfig?.data?.Maa?.Enable)
  } catch (error) {
    maaEnabled.value = false
  }
}

const loadFavoriteMenus = async () => {
  favoriteMenusLoading.value = true
  favoriteMenusError.value = ''
  try {
    const res = await apiMethods.getHomeFavoriteMenus()
    if (!Array.isArray(res?.data)) {
      throw new Error('常用菜单接口返回数据结构异常')
    }
    const list = res.data
    favoriteMenuKeys.value = list
      .map((item) => item.menuKey)
      .filter((menuKey) => allMenuMap.value.has(menuKey))
  } catch (e) {
    const errorMessage = '常用菜单加载失败，请检查服务连接后重试'
    console.error(errorMessage, e)
    favoriteMenusError.value = errorMessage
  } finally {
    favoriteMenusLoading.value = false
  }
}

const saveFavoriteMenu = async (menu) => {
  if (!menu?.key) return
  menuContext.loading = true
  try {
    await apiMethods.saveHomeFavoriteMenu({
      menuKey: menu.key,
      menuText: menu.text,
      groupKey: menu.groupKey,
      groupTitle: menu.groupTitle
    })
    favoriteMenuKeys.value = [menu.key, ...favoriteMenuKeys.value.filter((key) => key !== menu.key)]
    message.success(`已将「${menu.text}」置顶到常用菜单`)
    closeMenuContextMenu()
  } catch (e) {
    message.error('保存常用菜单失败')
    menuContext.loading = false
  }
}

const removeFavoriteMenu = async (menu) => {
  if (!menu?.key) return
  menuContext.loading = true
  try {
    await apiMethods.deleteHomeFavoriteMenu(menu.key)
    favoriteMenuKeys.value = favoriteMenuKeys.value.filter((key) => key !== menu.key)
    message.success(`已取消「${menu.text}」的置顶`)
    closeMenuContextMenu()
  } catch (e) {
    message.error('取消置顶失败')
    menuContext.loading = false
  }
}

const toggleFavoriteMenu = async (menu) => {
  if (!menu?.key) return
  if (isFavoriteMenu(menu.key)) {
    await removeFavoriteMenu(menu)
    return
  }
  await saveFavoriteMenu(menu)
}

// --- 一条龙逻辑 ---
const oneLongModal = reactive({
    visible: false,
    loading: false,
    starting: false,
    continuing: false,
    options: [],
    selectedValue: '',
    progressStatus: 'idle',
    progressError: '',
    runFound: false,
    runCompleted: false,
    logFile: '',
    groups: [],
    selectedGroupNames: []
})
let oneLongProgressRequestId = 0

const resetOneLongProgress = status => {
    oneLongModal.progressStatus = status
    oneLongModal.progressError = ''
    oneLongModal.runFound = false
    oneLongModal.runCompleted = false
    oneLongModal.logFile = ''
    oneLongModal.groups = []
    oneLongModal.selectedGroupNames = []
}

const handleOneLongSelectionChange = async name => {
    const requestId = ++oneLongProgressRequestId
    resetOneLongProgress(name ? 'loading' : 'idle')
    if (!name) return
    try {
        const response = await apiMethods.getOneLongGroupProgress(name)
        if (!isCurrentOneDragonProgressRequest(requestId, oneLongProgressRequestId, name, oneLongModal.selectedValue)) return
        const progress = normalizeOneDragonGroupProgress(response)
        oneLongModal.runFound = progress.runFound
        oneLongModal.runCompleted = progress.runCompleted
        oneLongModal.logFile = progress.logFile
        oneLongModal.groups = progress.groups
        oneLongModal.selectedGroupNames = progress.runCompleted ? [] : getDefaultContinueGroupNames(progress.groups)
        oneLongModal.progressStatus = 'ready'
    } catch (error) {
        if (!isCurrentOneDragonProgressRequest(requestId, oneLongProgressRequestId, name, oneLongModal.selectedValue)) return
        oneLongModal.progressStatus = 'error'
        oneLongModal.progressError = error?.error || error?.message || '读取运行记录失败'
    }
}

const handleOneLongLoad = async () => {
    let selectedValue = ''
    try {
        oneLongModal.loading = true
        const res = await apiMethods.getOneLongAllName()
        oneLongModal.options = res.data || []
        if (!oneLongModal.options.includes(oneLongModal.selectedValue)) {
            oneLongModal.selectedValue = oneLongModal.options[0] || ''
        }
        selectedValue = oneLongModal.selectedValue
    } catch(e) {
        message.error('加载列表失败')
    } finally {
        oneLongModal.loading = false
    }
    if (selectedValue) {
        await handleOneLongSelectionChange(selectedValue)
    } else {
        resetOneLongProgress('idle')
    }
}

const handleOneLongSelectionUpdate = names => {
    const selected = new Set(Array.isArray(names) ? names : [])
    oneLongModal.selectedGroupNames = oneLongModal.groups
        .map(group => group.name)
        .filter(name => selected.has(name))
}

const handleOneLongRetry = () => handleOneLongSelectionChange(oneLongModal.selectedValue)

const handleOneLongStart = async () => {
    if(!oneLongModal.selectedValue) return
    try {
        oneLongModal.starting = true
        await apiMethods.startOneLong(oneLongModal.selectedValue)
        message.success(`已从头启动：${oneLongModal.selectedValue}`)
        oneLongModal.visible = false
    } catch(e) { message.error(e?.error || e?.message || '启动失败') } finally { oneLongModal.starting = false }
}

const handleOneLongContinue = async () => {
    const selectedGroups = [...oneLongModal.selectedGroupNames]
    if (!selectedGroups.length) return
    try {
        oneLongModal.continuing = true
        const response = await apiMethods.startGroups(selectedGroups)
        if (response?.status !== 'success') {
            throw new Error(response?.message || '启动配置组失败')
        }
        message.success(`已启动 ${selectedGroups.length} 个配置组`)
        oneLongModal.visible = false
    } catch(e) {
        message.error(e?.error || e?.message || '继续跑失败')
    } finally {
        oneLongModal.continuing = false
    }
}

const handleOneLongCancel = () => {
    oneLongProgressRequestId++
    oneLongModal.visible = false
}

const oneRemoteModal = reactive({
  visible: false,
  loading: false,
  sessions: [],
  launcher: '',
  selectedRowKeys: [],
  startLoading: false,
  logoffLoading: false
})

const oneRemoteColumns = [
  { title: 'SESSIONNAME', dataIndex: 'SessionName', key: 'SessionName', width: 180 },
  { title: 'USERNAME', dataIndex: 'Username', key: 'Username', width: 180 },
  { title: 'ID', dataIndex: 'ID', key: 'ID', width: 80 },
  { title: 'STATE', dataIndex: 'State', key: 'State', width: 140 }
]

const oneRemoteSelectedID = computed(() => (oneRemoteModal.selectedRowKeys?.[0] ? String(oneRemoteModal.selectedRowKeys[0]) : ''))
const oneRemoteSelectedSession = computed(() => {
  const id = oneRemoteSelectedID.value
  if (!id) return null
  return (oneRemoteModal.sessions || []).find((s) => String(s.ID) === id) || null
})

const onOneRemoteSelectChange = (keys) => {
  const normalized = Array.isArray(keys) ? keys.map((k) => String(k)) : []
  oneRemoteModal.selectedRowKeys = normalized.slice(0, 1)
}

const loadOneRemoteSessions = async () => {
  try {
    oneRemoteModal.loading = true
    const res = await apiMethods.oneRemoteGetSessions()
    const list = res?.data || []
    oneRemoteModal.sessions = Array.isArray(list) ? list : []
    if (oneRemoteModal.selectedRowKeys?.length) {
      const keep = oneRemoteModal.selectedRowKeys[0]
      const exists = oneRemoteModal.sessions.some((s) => String(s.ID) === String(keep))
      if (!exists) oneRemoteModal.selectedRowKeys = []
    }
  } catch (e) {
    message.error('获取会话列表失败')
  } finally {
    oneRemoteModal.loading = false
  }
}

const openOneRemoteModal = async () => {
  oneRemoteModal.visible = true
  await loadOneRemoteSessions()
}

const handleOneRemoteStart = async () => {
  const launcherFromInput = (oneRemoteModal.launcher || '').trim()
  const launcher = launcherFromInput || (oneRemoteSelectedSession.value?.Username || '').trim() || (oneRemoteSelectedSession.value?.SessionName || '').trim()
  if (!launcher) {
    message.warning('请输入 launcher / username，或先选择一条会话')
    return
  }

  try {
    oneRemoteModal.startLoading = true
    await apiMethods.oneRemoteStart(launcher)
    message.success('已触发启动')
  } catch (e) {
    message.error('启动失败')
  } finally {
    oneRemoteModal.startLoading = false
  }
}

const handleOneRemoteLogoff = async () => {
  const id = oneRemoteSelectedID.value
  const username = !id ? (oneRemoteModal.launcher || '').trim() : ''
  if (!id && !username) {
    message.warning('请选择会话ID，或输入 username')
    return
  }

  const content = id ? `确认注销会话 ID=${id} ？` : `确认注销用户 ${username} 的会话？`
  Modal.confirm({
    title: '确认注销？',
    content,
    okText: '确定',
    cancelText: '取消',
    onOk: async () => {
      try {
        oneRemoteModal.logoffLoading = true
        await apiMethods.oneRemoteLogoff(id ? { id } : { username })
        message.success('注销成功')
        await loadOneRemoteSessions()
      } catch (e) {
        message.error('注销失败')
      } finally {
        oneRemoteModal.logoffLoading = false
      }
    }
  })
}

// --- 樱花动画类 ---
class Petal {
  constructor(canvas) {
    this.canvas = canvas
    this.x = Math.random() * canvas.width
    this.y = Math.random() * canvas.height * -1 - 100
    this.size = Math.random() * 8 + 5
    this.speed = Math.random() * 2 + 0.5
    this.angle = Math.random() * 360
    this.spin = Math.random() * 5 - 2.5
    this.color = ["#ffcce6", "#ffd1e0", "#ff9ecd"][Math.floor(Math.random() * 3)]
  }
  update() {
    this.y += this.speed
    this.x += Math.sin(this.angle * Math.PI / 180) * 0.5
    this.angle += this.spin
    if (this.y > this.canvas.height) {
      this.y = -20
      this.x = Math.random() * this.canvas.width
    }
  }
  draw(ctx) {
    ctx.save()
    ctx.translate(this.x, this.y)
    ctx.rotate(this.angle * Math.PI / 180)
    ctx.fillStyle = this.color
    ctx.beginPath()
    ctx.arc(0, 0, this.size/2, 0, Math.PI*2)
    ctx.fill()
    ctx.restore()
  }
}

// --- 初始化与生命周期 ---
const initSakuraAnimation = () => {
    const canvas = animeCanvas.value
    if (!canvas || !homeActive) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    const resize = () => { canvas.width = window.innerWidth; canvas.height = window.innerHeight }
    resize()
    window.addEventListener('resize', resize)
    petals = Array.from({ length: 40 }, () => new Petal(canvas))
    // 暂停仅取消下一帧，不重建花瓣，前台恢复时沿用原坐标。
    const animate = () => {
        animationId = null
        if (!homeActive || document.hidden) return
        ctx.clearRect(0, 0, canvas.width, canvas.height)
        petals.forEach(p => { p.update(); p.draw(ctx) })
        animationId = requestAnimationFrame(animate)
    }
    resumeSakuraAnimation = () => {
      if (homeActive && !document.hidden && animationId === null) animationId = requestAnimationFrame(animate)
    }
    resumeSakuraAnimation()
    return () => {
      window.removeEventListener('resize', resize)
      if (animationId !== null) cancelAnimationFrame(animationId)
      animationId = null
      resumeSakuraAnimation = null
    }
}

// 只在前一请求落定之后安排下一次轮询，隐藏和卸载均不保留定时器。
const scheduleStatusRefresh = () => {
    if (statusTimeout !== null) clearTimeout(statusTimeout)
    statusTimeout = null
    if (!homeActive || document.hidden || statusInFlight) return
    statusTimeout = setTimeout(() => {
      statusTimeout = null
      refreshStatus()
    }, 5000)
}

// 单飞锁合并同时触发的刷新；代次标识阻止后台旧响应和卸载后回写。
const refreshStatus = async () => {
    if (!homeActive || document.hidden) return
    if (statusTimeout !== null) clearTimeout(statusTimeout)
    statusTimeout = null
    if (statusInFlight) {
      statusRefreshPending = true
      return
    }
    statusInFlight = true
    statusRefreshPending = false
    const generation = ++statusRequestGeneration
    try {
        const res = await apiMethods.getStatus()
        if (!homeActive || document.hidden || generation !== statusRequestGeneration) return
        const sampledAt = Date.now()
        statusSampledAt.value = sampledAt
        statusNow.value = sampledAt
        Object.assign(statusData, res)
    } catch(e) {
        if (homeActive && !document.hidden && generation === statusRequestGeneration) console.error(e)
    } finally {
        statusInFlight = false
        if (homeActive && !document.hidden && statusRefreshPending) {
          statusRefreshPending = false
          refreshStatus()
        } else {
          scheduleStatusRefresh()
        }
    }
}

const loadHomeImages = async () => {
    try {
        const res = await fetch('/api/images')
        const data = await res.json()
        if (!homeActive) return // 图片请求晚到时不再修改已卸载组件或启动轮播。
        const images = Array.isArray(data?.images)
          ? data.images.filter(image => typeof image === 'string' && image.trim())
          : []
        carouselImages.value = images
        headerCarouselImages.value = images
        if (images.length) {
          startCarousel()
          startHeaderCarousel()
        }
    } catch(e) {
        if (!homeActive) return // 请求失败的兜底路径也遵循生命周期。
        // 中文注释：接口失败时保持空图列表，由页面原有渐变和毛玻璃背景承接。
        carouselImages.value = []
        headerCarouselImages.value = []
        currentImageIndex.value = 0
        headerCurrentImageIndex.value = 0
        if (carouselInterval !== null) {
          clearTimeout(carouselInterval)
          carouselInterval = null
        }
        if (headerCarouselInterval !== null) {
          clearTimeout(headerCarouselInterval)
          headerCarouselInterval = null
        }
    }
}
const startCarousel = () => {
    // 恢复剩余等待时间，不在切回前台时立即跳图或重置索引。
    if (!homeActive || document.hidden || carouselInterval !== null || !carouselImages.value.length) return
    carouselDueAt = Date.now() + carouselRemaining
    carouselInterval = setTimeout(() => {
        carouselInterval = null
        if (!homeActive || document.hidden) return
        currentImageIndex.value = (currentImageIndex.value + 1) % carouselImages.value.length
        carouselRemaining = 10000
        startCarousel()
    }, carouselRemaining)
}
const startHeaderCarousel = () => {
    // 顶部横幅同样采用单份可暂停计时器，保持原六秒节奏。
    if (!homeActive || document.hidden || headerCarouselInterval !== null || !headerCarouselImages.value.length) return
    headerCarouselDueAt = Date.now() + headerCarouselRemaining
    headerCarouselInterval = setTimeout(() => {
        headerCarouselInterval = null
        if (!homeActive || document.hidden) return
        headerCurrentImageIndex.value = (headerCurrentImageIndex.value + 1) % headerCarouselImages.value.length
        headerCarouselRemaining = 6000
        startHeaderCarousel()
    }, headerCarouselRemaining)
}

// 页面隐藏时保留花瓣、轮播索引和倒计时，只暂停调度。
const pauseHomeEffects = () => {
    if (animationId !== null) cancelAnimationFrame(animationId)
    animationId = null
    if (carouselInterval !== null) {
      clearTimeout(carouselInterval)
      carouselRemaining = Math.max(0, carouselDueAt - Date.now())
      carouselInterval = null
    }
    if (headerCarouselInterval !== null) {
      clearTimeout(headerCarouselInterval)
      headerCarouselRemaining = Math.max(0, headerCarouselDueAt - Date.now())
      headerCarouselInterval = null
    }
    if (statusTimeout !== null) clearTimeout(statusTimeout)
    statusTimeout = null
    if (statusClockInterval !== null) clearInterval(statusClockInterval)
    statusClockInterval = null
}

// 可见性恢复只启动一份动效和时钟，并将前台刷新合并到单飞请求队列。
const handleHomeVisibilityChange = () => {
    if (!homeActive) return
    if (document.hidden) {
      statusRequestGeneration += 1
      statusRefreshPending = false
      endMenuLongPress()
      suppressMenuClickUntil = 0
      pauseHomeEffects()
      return
    }
    resumeSakuraAnimation?.()
    startCarousel()
    startHeaderCarousel()
    if (effectsReady.value) {
      statusNow.value = Date.now()
      if (statusClockInterval === null) {
        statusClockInterval = setInterval(() => { statusNow.value = Date.now() }, 1000)
      }
      refreshStatus()
    }
}

onMounted(() => {
    homeActive = true
    document.addEventListener('visibilitychange', handleHomeVisibilityChange)
    window.addEventListener('keydown', handleQuickSearchKeyDown)
    window.addEventListener('click', swallowMenuLongPressClick, true)
    const cleanupTasks = []
    const scheduleAfterFirstPaint = (task) => {
      let rafId = 0
      let secondRafId = 0
      rafId = window.requestAnimationFrame(() => {
        secondRafId = window.requestAnimationFrame(task)
      })
      cleanupTasks.push(() => {
        if (rafId) window.cancelAnimationFrame(rafId)
        if (secondRafId) window.cancelAnimationFrame(secondRafId)
      })
    }
    const scheduleWhenIdle = (task, timeout = 1200) => {
      if ('requestIdleCallback' in window) {
        const idleId = window.requestIdleCallback(task, { timeout })
        cleanupTasks.push(() => window.cancelIdleCallback(idleId))
        return
      }
      const timerId = window.setTimeout(task, 60)
      cleanupTasks.push(() => window.clearTimeout(timerId))
    }

    const sendAppInfo = async () => {
      isUniappReady.value = true
      if (window.uni && window.uni.postMessage) {
        const res = await apiMethods.GetAppInfo()
        window.uni.postMessage({ data: res })
      }
    }

    const handleUniAppBridgeReady = () => {
      scheduleWhenIdle(() => {
        sendAppInfo()
      }, 2000)
    }

    window.addEventListener('resize', handleResizeForMobile, { passive: true })

    scheduleAfterFirstPaint(() => {
      effectsReady.value = true
      handleHomeVisibilityChange()
    })

    scheduleWhenIdle(async () => {
      await loadFeatureFlags()
      if (!homeActive) return // 延迟任务等待期间卸载时不再启动后续请求。
      loadFavoriteMenus()
      loadHomeImages()
    }, 800)

    scheduleWhenIdle(() => {
      cleanupSakuraAnimation = initSakuraAnimation()
    }, 1500)

    if (window.UniAppJSBridgeReady) {
      handleUniAppBridgeReady()
    } else {
      document.addEventListener('UniAppJSBridgeReady', handleUniAppBridgeReady, { once: true })
      cleanupTasks.push(() => document.removeEventListener('UniAppJSBridgeReady', handleUniAppBridgeReady))
    }

    cancelDeferredMountTasks = () => {
      cleanupTasks.forEach((cleanup) => cleanup())
    }
})

onUnmounted(() => {
  // 完整移除监听、长按、轮询和动效，作废所有未落定的状态响应。
  homeActive = false
  statusRequestGeneration += 1
  statusRefreshPending = false
  document.removeEventListener('visibilitychange', handleHomeVisibilityChange)
  window.removeEventListener('keydown', handleQuickSearchKeyDown)
  window.removeEventListener('click', swallowMenuLongPressClick, true)
  cancelMenuLongPress()
  suppressMenuClickUntil = 0
  pauseHomeEffects()
  abgiRestartToken += 1
  window.removeEventListener('resize', handleResizeForMobile)
  if (cancelDeferredMountTasks) cancelDeferredMountTasks()
  if (cleanupSakuraAnimation) cleanupSakuraAnimation()
})
</script>

<style scoped>
/* ==== 全局布局与背景 ==== */
.home-container {
  position: relative;
  min-height: 100vh;
  background-color: #ffecf5;
  font-family: 'Comic Sans MS', 'Microsoft YaHei', sans-serif;
  overflow-x: hidden;
  /* 波点背景 */
  background-image: radial-gradient(#ffcce6 2px, transparent 2px);
  background-size: 20px 20px;
}

.anime-canvas {
  position: fixed;
  top: 0; left: 0;
  width: 100%; height: 100%;
  z-index: 5;
  pointer-events: none;
}

/* ==== 轮播图 (左下角) ==== */
.side-carousel {
  position: fixed;
  bottom: 0;
  left: 0;
  width: 45vw;
  max-width: 500px;
  height: auto;
  z-index: 0;
  pointer-events: none;
  transition: transform 0.35s ease, opacity 0.35s ease, width 0.35s ease;
}

.carousel-wrapper {
  position: relative;
  width: 100%;
  padding-bottom: 120%;
}

.ExpectedToEnd {
  position: absolute;
  left: 0;
  top: calc(100% + 6px);
  z-index: 40;
  min-width: 240px;
  max-width: min(440px, 82vw);
  padding: 10px 14px;
  color: #d81b60;
  background: rgba(255, 240, 247, 0.97);
  border: 1px solid rgba(255, 153, 204, 0.75);
  box-shadow: 0 12px 28px rgba(255, 105, 180, 0.22);
  opacity: 0;
  display: none;
  transition: all .2s ease;
  border-radius: 12px;
}

.ExpectedToEnd pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 12px;
  line-height: 1.5;
}

.bg-transparent .ExpectedToEnd {
  background: rgba(255, 240, 247, 0.85);
}

.group-name:hover .ExpectedToEnd {
  opacity: 1;
  display: block;
  visibility: visible;
}

.carousel-img {
  position: absolute;
  bottom: 0;
  left: 0;
  width: 100%;
  height: auto;
  max-height: 82vh;
  object-fit: contain;
  object-position: bottom left;
  filter: drop-shadow(0 8px 24px rgba(255, 105, 180, 0.24));
  mask-image: linear-gradient(to top, black 75%, transparent 100%);
  -webkit-mask-image: linear-gradient(to top, black 75%, transparent 100%);
}

.fade-enter-active, .fade-leave-active { transition: opacity 1s; }
.fade-enter-from, .fade-leave-to { opacity: 0; }

/* ==== 主内容区域 ==== */
.main-content {
  position: relative;
  z-index: 10;
  width: 92%;
  max-width: 650px;
  margin: 0 auto;
  padding-bottom: 50px;
  transition: max-width 0.3s ease, margin 0.3s ease;
}

/* 玻璃拟态面板通用样式 */
.glass-panel {
  background: rgba(255, 255, 255, 0.82);
  border: 2px solid rgba(255, 255, 255, 0.85);
  box-shadow: 0 8px 32px rgba(255, 105, 180, 0.15);
  border-radius: 24px;
  padding: 20px;
  margin-bottom: 24px;
  transition: transform 0.22s ease, box-shadow 0.22s ease, border-color 0.22s ease;
}

.effects-ready .glass-panel {
  background: rgba(255, 255, 255, 0.68);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

/* 背景透明模式 */
.bg-transparent .glass-panel,
.bg-transparent .effects-ready .glass-panel {
  background: transparent !important;
  box-shadow: none !important;
  backdrop-filter: none !important;
  -webkit-backdrop-filter: none !important;
}

/* Header 样式 */
.page-header {
  position: relative;
  height: 180px;
  border-radius: 0 0 30px 30px;
  overflow: hidden;
  margin-bottom: 25px;
  box-shadow: 0 8px 24px rgba(255, 105, 180, 0.26);
  border: 2px solid rgba(255, 255, 255, 0.7);
  border-top: none;
}

.bg-transparent .page-header {
  box-shadow: none;
  border-color: rgba(255, 255, 255, 0.35);
}

.header-carousel {
  position: absolute;
  top: 0; left: 0; width: 100%; height: 100%;
}

.carousel-slide {
  position: absolute;
  width: 100%; height: 100%;
  opacity: 0; transition: opacity 1s;
}
.carousel-slide.active { opacity: 1; }
.carousel-slide img { 
  width: 100%; 
  height: 100%; 
  object-fit: cover; 
  object-position: center 25%;
}

.header-content {
  position: relative;
  z-index: 2;
  text-align: center;
  padding-top: 50px;
  text-shadow: 0 2px 4px rgba(255,255,255,0.8);
}

.header-title-row {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 8px;
  padding: 0 12px;
}

.header-title {
  font-size: 2.2rem;
  color: #ff3385;
  margin: 0;
  font-weight: 800;
}

.admin-warning-tag {
  margin-inline-end: 0;
  font-weight: 700;
  text-shadow: none;
}

.header-subtitle {
  color: #ff66a3;
  font-size: 1rem;
  background: rgba(255,255,255,0.7);
  display: inline-block;
  padding: 4px 12px;
  border-radius: 12px;
}

.bg-transparent .header-subtitle {
  background: transparent;
}

/* 状态卡片（允许内部悬浮提示框溢出显示） */
.status-card {
  padding: 0;
  overflow: visible;
  border-radius: 24px;
  background: rgba(255, 255, 255, 0.82);
  border: 2px solid rgba(255, 255, 255, 0.85);
  box-shadow: 0 8px 32px rgba(255, 105, 180, 0.15);
}

.effects-ready .status-card {
  background: rgba(255, 255, 255, 0.68);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}

.bg-transparent .status-card,
.bg-transparent .effects-ready .status-card {
  border-color: rgba(255, 255, 255, 0.38);
  box-shadow: none !important;
  background: transparent !important;
}

.status-monitor {
  padding: 18px 20px 20px;
  color: #d81b60;
}

.monitor-topline {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 14px;
}

.monitor-brand {
  color: #ff66a3;
  font-size: 12px;
  font-weight: 900;
  letter-spacing: 2px;
  line-height: 1;
  margin-bottom: 8px;
}

.status-monitor h2 {
  margin: 0;
  color: #ff3385;
  font-size: 1.2rem;
  font-weight: 900;
}

.monitor-actions {
  display: flex;
  gap: 8px;
  flex-shrink: 0;
}

.refresh-btn {
  background: #ffecf5;
  color: #ff3385;
  border: 1px solid #ff99cc;
  padding: 6px 14px;
  border-radius: 15px;
  cursor: pointer;
  width: auto;
  box-shadow: 0 4px 10px rgba(255, 105, 180, 0.16);
  font-size: 12px;
  white-space: nowrap;
}

.refresh-btn:hover:not(:disabled) {
  background: #ffe0ef;
  border-color: #ff66a3;
  transform: translateY(-1px);
  box-shadow: 0 6px 14px rgba(255, 105, 180, 0.25);
}

.bg-transparent .refresh-btn {
  background: transparent;
  color: #ff3385;
  box-shadow: none;
}

.monitor-divider {
  height: 1px;
  margin: 12px 0 14px;
  background: linear-gradient(90deg, rgba(255, 182, 193, 0), rgba(255, 182, 193, 0.85), rgba(255, 182, 193, 0));
}

.monitor-progress-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  margin-bottom: 8px;
  line-height: 1;
}

.progress-count {
  color: #d81b60;
  font-size: 18px;
  font-weight: 900;
  letter-spacing: 1px;
}

.progress-percent {
  color: #c2185b;
  font-size: 20px;
  font-weight: 900;
}

.chunk-progress {
  display: grid;
  grid-template-columns: repeat(20, 1fr);
  gap: 4px;
  height: 16px;
  margin-bottom: 14px;
}

.chunk {
  min-width: 0;
  border-radius: 4px;
  background: rgba(255, 204, 230, 0.65);
  border: 1px solid rgba(255, 153, 204, 0.3);
  transition: background 0.25s ease, box-shadow 0.25s ease;
}

.chunk.active {
  background: linear-gradient(180deg, #ff99cc 0%, #ff66a3 100%);
  border-color: rgba(255, 102, 163, 0.86);
  box-shadow: 0 0 8px rgba(255, 105, 180, 0.32);
}

.monitor-meta {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.meta-item {
  position: relative;
  min-width: 0;
  padding: 9px 12px;
  border-radius: 14px;
  background: rgba(255,255,255,0.55);
  border: 1px solid rgba(255, 182, 193, 0.42);
  transition: background 0.2s ease, border-color 0.2s ease;
}

.meta-item:hover {
  background: rgba(255, 255, 255, 0.82);
  border-color: rgba(255, 102, 163, 0.55);
}

.bg-transparent .meta-item {
  background: transparent;
}

.meta-label {
  display: block;
  margin-bottom: 4px;
  color: #ff80ab;
  font-size: 12px;
  font-weight: 800;
}

.meta-value {
  display: block;
  min-height: 18px;
  color: #d81b60;
  font-size: 13px;
  font-weight: 900;
  word-break: break-all;
}

.status-pill {
  display: inline-flex;
  min-height: 0;
  padding: 2px 10px;
  border-radius: 999px;
  color: #d81b60;
  background: #ffe6f0;
}

.status-pill.is-running {
  color: #27824f;
  background: #dff8ea;
}

.status-pill.is-complete {
  color: #b06b00;
  background: #fff1c7;
}

.status-pill.is-error {
  color: #d62850;
  background: #ffe0e7;
}

.status-pill.is-idle {
  color: #d95d93;
  background: #fff0f5;
}

.screenshot-toolbar {
  margin-top: 15px;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
}
.tool-label { color: #ff3385; font-weight: bold; width: 100%; margin-bottom: 5px; }

/* 按钮组样式 */
.group-title {
  color: #ff6699;
  text-align: center;
  margin-bottom: 15px;
  font-size: 1.1rem;
  text-shadow: 1px 1px 0 #fff;
}

.group-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 15px;
}

.group-title-row .group-title {
  margin-bottom: 0;
}

.group-tip {
  color: #d95d93;
  font-size: 12px;
  text-align: right;
}

.collapsible-title {
  cursor: pointer;
  user-select: none;
  padding: 2px 0;
}

.collapse-indicator {
  min-width: 42px;
  color: #d95d93;
  font-size: 12px;
  font-weight: 700;
  text-align: right;
}

.category-grid {
  display: flex;
  flex-direction: column;
}

.btn-grid {
  display: grid;
  grid-template-columns: 1fr 1fr; /* 移动端强制两列 */
  gap: 12px;
}

.common-menu-panel {
  border: 2px solid rgba(255, 127, 156, 0.45);
  box-shadow: 0 12px 36px rgba(255, 105, 180, 0.22);
}

.bg-transparent .common-menu-panel {
  box-shadow: none !important;
}

.empty-favorite-tip {
  padding: 20px 16px;
  border-radius: 18px;
  text-align: center;
  color: #d95d93;
  background: rgba(255,255,255,0.55);
  border: 1px dashed rgba(255, 102, 163, 0.45);
}

/* 常用菜单加载失败时让错误文案和重试按钮保持紧凑排列。 */
.favorite-error-content {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  flex-wrap: wrap;
}

.favorite-retry-button {
  padding: 7px 14px;
  border: 1px solid rgba(255, 102, 163, 0.45);
  border-radius: 999px;
  color: #d95d93;
  background: rgba(255, 255, 255, 0.62);
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.2s ease, border-color 0.2s ease, transform 0.2s ease;
}

.favorite-retry-button:hover:not(:disabled) {
  background: rgba(255, 240, 247, 0.88);
  border-color: rgba(255, 102, 163, 0.7);
  transform: translateY(-1px);
}

.bg-transparent .empty-favorite-tip {
  background: transparent;
}

.menu-button {
  position: relative;
  font-weight: 900 !important;
  font-size: 15px !important;
}

.favorite-draggable {
  cursor: grab;
}

.favorite-draggable.is-dragging {
  opacity: 0.55;
  transform: scale(0.98);
}

.favorite-draggable.drag-over-target {
  outline: 2px dashed rgba(255, 102, 163, 0.7);
  outline-offset: 2px;
}

.drag-hint {
  position: absolute;
  left: 10px;
  top: 50%;
  transform: translateY(-50%);
  font-size: 12px;
  letter-spacing: -1px;
  opacity: 0.85;
}

.menu-button-text {
  display: inline-block;
  padding-left: 22px;
  padding-right: 36px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 100%;
}

.is-favorite {
  background: linear-gradient(135deg, #ff7fb1 0%, #ff4f93 100%);
}

.bg-transparent .is-favorite {
  background: transparent;
}

.favorite-badge {
  display: none;
}

.menu-context-mask {
  position: fixed;
  inset: 0;
  z-index: 90;
}

.menu-context-popup {
  position: fixed;
  z-index: 99;
  width: 190px;
  padding: 12px;
  border-radius: 18px;
  background: rgba(255, 245, 250, 0.96);
  border: 1px solid rgba(255, 153, 204, 0.7);
  box-shadow: 0 18px 42px rgba(216, 27, 96, 0.2);
}

.bg-transparent .menu-context-popup {
  background: rgba(255, 245, 250, 0.7);
  box-shadow: none;
}

.effects-ready .menu-context-popup {
  backdrop-filter: blur(16px);
}

.bg-transparent .effects-ready .menu-context-popup {
  backdrop-filter: none;
}

.context-action-btn {
  margin-bottom: 10px;
  padding: 10px 12px;
  font-size: 14px;
}

.bg-transparent .context-action-btn {
  color: #ff3385;
}

.context-menu-title {
  color: #d63384;
  font-weight: 700;
  margin-bottom: 4px;
}

.context-menu-desc {
  color: #b54d7d;
  font-size: 12px;
}

button {
  width: 100%;
  padding: 12px 8px;
  font-size: 14px;
  font-weight: 900 !important;
  color: #fff;
  border: none;
  border-radius: 18px;
  cursor: pointer;
  background: linear-gradient(135deg, #ff99cc 0%, #ff66a3 100%);
  box-shadow: 0 4px 10px rgba(255, 105, 180, 0.3);
  transition: transform 0.2s ease, box-shadow 0.2s ease, filter 0.2s ease;
  position: relative;
  overflow: hidden;
  text-shadow: 0 1px 1px rgba(0,0,0,0.1);
  display: flex;
  justify-content: center;
  align-items: center;
}

.bg-transparent button {
  background: transparent;
  box-shadow: none;
  color: #ff3385;
  text-shadow: none;
  border: 1px solid rgba(255, 102, 163, 0.35);
}

button:active { transform: scale(0.95); }
button::after {
  content: '';
  position: absolute;
  top: 0; left: -100%;
  width: 100%; height: 100%;
  background: linear-gradient(90deg, transparent, rgba(255,255,255,0.45), transparent);
  transition: 0.5s;
}
button:hover::after { left: 100%; }

/* 模态框美化 */
.anime-modal :deep(.ant-modal-content) {
  border-radius: 20px;
  border: 3px solid #ffcce6;
  background: #fff0f5;
}
.anime-modal :deep(.ant-modal-header) {
  background: transparent;
  border-bottom: 2px dashed #ffb6c1;
}

.bg-transparent .anime-modal :deep(.ant-modal-content) {
  background: rgba(255, 240, 245, 0.6);
}

.bg-transparent .anime-modal :deep(.ant-modal-header) {
  border-bottom-color: rgba(255, 182, 193, 0.4);
}
.anime-modal :deep(.ant-modal-title) {
  color: #ff3385;
  text-align: center;
}

/* 截图查看器 */
.screenshot-view {
  background: #000;
  border-radius: 10px;
  min-height: 200px;
  display: flex;
  justify-content: center;
  align-items: center;
  overflow: hidden;
  margin-bottom: 10px;
  max-height: 75vh;
  width: 100%;
  position: relative;
}

.bg-transparent .screenshot-view {
  background: transparent;
}

.image-wrapper {
  width: 100%;
  height: 100%;
  display: flex;
  justify-content: center;
  align-items: center;
  overflow: hidden;
  position: relative;
  user-select: none;
}

.live-img {
  max-width: 100%;
  max-height: 75vh;
  width: auto;
  height: auto;
  object-fit: contain;
  transition: transform 0.3s ease;
  will-change: transform;
}
.modal-tools { 
  display: flex; 
  gap: 14px; 
  justify-content: center; 
  align-items: center;
  flex-wrap: nowrap; 
}
.modal-tools button {
  padding: 8px 14px;
  font-size: 20px;
}

.loading-placeholder { color: #ff66a3; }

/* ==== 移动端适配特别处理 ==== */
@media (max-width: 576px) {
  .side-carousel {
    width: 120vw;
    opacity: 0.8;
  }
  
  .main-content {
    width: 95%;
  }

  .header-title-row {
    gap: 6px;
  }

  .header-title {
    font-size: 1.8rem;
  }

  .admin-warning-tag {
    font-size: 12px;
    line-height: 20px;
  }

  .status-monitor {
    padding: 14px;
  }

  .monitor-topline {
    align-items: flex-start;
    flex-direction: column;
  }

  .monitor-actions {
    width: 100%;
  }

  .monitor-actions .refresh-btn {
    flex: 1;
    justify-content: center;
    padding: 7px 8px;
    font-size: 12px;
  }

  .chunk-progress {
    gap: 3px;
    height: 14px;
  }

  .monitor-meta {
    grid-template-columns: 1fr;
  }
  
  button {
    font-size: 12px;
    padding: 8px 4px;
    white-space: nowrap;
  }

  .modal-tools button {
    font-size: 14px;
    padding: 6px 8px;
  }

  .glass-panel {
    background: rgba(255, 255, 255, 0.75);
  }

  .effects-ready .glass-panel {
    backdrop-filter: blur(15px);
  }

  .group-title-row {
    flex-direction: column;
    align-items: flex-start;
  }

  .group-tip {
    text-align: left;
  }
}

/* ==== 电脑端宽屏美化 (≥ 960px) ==== */
@media (min-width: 960px) {
  .main-content {
    width: 92%;
    max-width: 1120px;
    padding-bottom: 64px;
  }

  /* 中等桌面端立绘适当柔化，避免与居中宽卡片争抢视线 */
  .side-carousel {
    width: 34vw;
    max-width: 440px;
    opacity: 0.72;
  }

  /* 顶部横幅海报感增强 */
  .page-header {
    height: 210px;
    border-radius: 0 0 32px 32px;
    margin-bottom: 24px;
  }

  .header-content {
    padding-top: 64px;
  }

  /* 玻璃卡片桌面悬浮微动效 */
  .glass-panel {
    padding: 22px 24px;
  }

  .glass-panel:hover {
    border-color: rgba(255, 153, 204, 0.9);
    box-shadow: 0 12px 38px rgba(255, 105, 180, 0.2);
  }

  .bg-transparent .glass-panel:hover {
    border-color: rgba(255, 153, 204, 0.55);
  }

  /* 状态监控卡片：四项信息一字横排 */
  .status-monitor {
    padding: 20px 24px 22px;
  }

  .chunk-progress {
    height: 18px;
    gap: 5px;
    margin-bottom: 16px;
  }

  .monitor-meta {
    grid-template-columns: 1.45fr 0.85fr 1.25fr 1fr;
    gap: 12px;
  }

  .meta-item {
    padding: 10px 14px;
  }

  .meta-value {
    font-size: 14px;
  }

  /* 常用菜单：横排 4 列，置顶操作一屏展示 */
  .btn-grid.favorite-grid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
  }

  .favorite-badge {
    display: inline-block;
    position: absolute;
    right: 8px;
    top: 50%;
    transform: translateY(-50%);
    font-size: 10px;
    font-weight: 700;
    padding: 1px 6px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.26);
    color: #fff;
  }

  .bg-transparent .favorite-badge {
    background: rgba(255, 102, 163, 0.14);
    color: #ff3385;
  }

  /* 四大功能分组：2列 Bento 网格并排 */
  .category-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 20px;
    align-items: start;
  }

  .category-grid > .button-group {
    margin-bottom: 0;
  }

  /* 卡片内按钮自适应 2~3 列 */
  .category-grid .btn-grid {
    grid-template-columns: repeat(auto-fill, minmax(144px, 1fr));
    gap: 10px;
  }

  .menu-button {
    padding: 11px 10px;
    font-size: 14px !important;
    border-radius: 16px;
  }

  .menu-button:hover {
    transform: translateY(-2px);
    box-shadow: 0 7px 16px rgba(255, 105, 180, 0.36);
    filter: brightness(1.03);
  }

  .bg-transparent .menu-button:hover {
    background: rgba(255, 240, 247, 0.55);
    box-shadow: 0 4px 12px rgba(255, 105, 180, 0.16);
  }
}

/* 宽屏首页沿用左右自动边距，横幅、状态卡和菜单共用同一条中轴线。 */
@media (min-width: 1360px) {
  .home-container {
    --home-content-width: 1140px;
  }

  /* 立绘靠近内容左侧，随侧边留白缩放。 */
  .side-carousel {
    left: 0;
    right: auto;          /* 取消被主内容区挤窄的限制 */
    width: 42vw;          /* 按需调大到 40vw ~ 50vw */
    max-width: 680px;     /* 原来是 430px，放大一圈 */
    opacity: 0.95;
    z-index: 2;           /* 垫在 main-content (z-index: 10) 下面，不挡点击 */
  }

  .carousel-slide img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: center 38%; /* 原来是 25%，按实际图微调到 35%~42% */
    max-height: 92vh;     /* 原来是 82vh，几乎顶到屏幕高度 */
  }

  /* 内容宽度与立绘定位共用同一个尺寸。 */
  .main-content {
    max-width: var(--home-content-width);
  }
}

/* Modal footer customization */
.modal-footer-custom {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  padding-top: 15px;
  border-top: 2px dashed #ffb6c1;
  margin-top: 10px;
}

.bg-transparent .modal-footer-custom {
  border-top-color: rgba(255, 182, 193, 0.4);
}

.modal-footer-custom button {
  width: auto !important;
  flex: 1;
  margin: 0;
  border-radius: 20px;
  font-size: 14px;
  height: 40px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.cancel-btn {
  background: #fff0f5 !important;
  color: #ff99cc !important;
  border: 2px solid #ffcce6 !important;
  box-shadow: none !important;
}
.cancel-btn:hover {
  background: #ffe6f0 !important;
}

.bg-transparent .cancel-btn {
  background: transparent !important;
  color: #ff3385 !important;
}

.start-btn {
  background: linear-gradient(135deg, #ff99cc 0%, #ff66a3 100%) !important;
  color: white !important;
  font-weight: 900;
}

.bg-transparent .start-btn {
  background: transparent !important;
  color: #ff3385 !important;
}

/* 更新说明弹框 */
.update-notes-content {
  max-height: 60vh;
  overflow-y: auto;
  padding: 8px 0;
}
.note-item {
  padding: 16px;
  margin-bottom: 16px;
  border-radius: 16px;
  background: rgba(255, 240, 245, 0.7);
  border: 1px solid rgba(255, 182, 193, 0.5);
}

.bg-transparent .note-item {
  background: transparent;
}
.note-item:last-child {
  margin-bottom: 0;
}
.note-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}
.note-version {
  font-size: 16px;
  font-weight: 800;
  color: #ff3385;
  background: linear-gradient(90deg, #ffcce6, #ffe6f0);
  padding: 4px 14px;
  border-radius: 20px;
}

.bg-transparent .note-version {
  background: transparent;
}
.note-date {
  font-size: 13px;
  color: #d95d93;
}
.note-list {
  list-style: none;
  padding: 0;
  margin: 0;
}
.note-list li {
  position: relative;
  padding: 6px 0 6px 20px;
  font-size: 14px;
  color: #666;
  line-height: 1.6;
}
.note-list li::before {
  content: '🌸';
  position: absolute;
  left: 0;
  top: 6px;
  font-size: 12px;
}

/* 菜单展开开关 */
.section-toggle-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  margin-bottom: 14px;
  padding-right: 4px;
}

/* 仅新增快搜的局部材质变量，沿用首页原有粉色胶囊与毛玻璃语言。 */
.quick-search-trigger,
.quick-search-mask {
  --home-search-text: #d95d93;
  --home-search-border: rgba(255, 153, 204, 0.55);
  --home-search-fill: rgba(255, 244, 250, 0.88);
  --home-search-soft: rgba(255, 204, 230, 0.2);
}
.quick-search-trigger {
  padding: 4px 10px;
  border: 1px solid var(--home-search-border);
  border-radius: 999px;
  background: var(--home-search-fill);
  color: var(--home-search-text);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
}
.quick-search-trigger:hover { background: var(--home-search-soft); }
/* 浮层不进入主内容网格，不挤压或改动任何原面板。 */
.quick-search-mask {
  position: fixed;
  inset: 0;
  z-index: 100;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding: min(14vh, 100px) 16px 20px;
  background: rgba(55, 25, 48, 0.16);
}
.quick-search-dialog {
  box-sizing: border-box;
  width: min(540px, 100%);
  max-height: 76vh;
  max-height: 76dvh;
  display: flex;
  flex-direction: column;
  padding: 18px;
  border: 1px solid var(--home-search-border);
  border-radius: 22px;
  background: var(--home-search-fill);
  color: var(--home-search-text);
  backdrop-filter: blur(24px) saturate(160%);
  -webkit-backdrop-filter: blur(24px) saturate(160%);
  box-shadow: 0 18px 48px rgba(100, 35, 75, 0.2);
}
.quick-search-heading,
.quick-search-result {
  display: flex;
  align-items: center;
  gap: 8px;
}
.quick-search-heading { justify-content: space-between; margin-bottom: 12px; }
.quick-search-heading h2 { margin: 0; font-size: 17px; color: inherit; }
.quick-search-input {
  box-sizing: border-box;
  width: 100%;
  flex-shrink: 0;
  padding: 10px 12px;
  border: 1px solid var(--home-search-border);
  border-radius: 12px;
  background: var(--home-search-soft);
  color: inherit;
  font: inherit;
  font-size: 13px;
}
.quick-search-input::placeholder { color: inherit; opacity: 0.7; }
.quick-search-results { min-height: 0; overflow-y: auto; overscroll-behavior: contain; margin-top: 10px; }
.quick-search-result { border-radius: 12px; }
.quick-search-result:hover { background: var(--home-search-soft); }
.quick-search-result-main,
.quick-search-star,
.quick-search-close {
  border: 0;
  border-radius: 10px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font: inherit;
}
.quick-search-result-main { flex: 1; min-width: 0; padding: 10px; text-align: left; }
.quick-search-result-main span { display: block; font-size: 14px; overflow-wrap: anywhere; }
.quick-search-result-main small { display: block; margin-top: 3px; font-size: 11px; opacity: 0.72; }
.quick-search-star { flex-shrink: 0; width: 38px; height: 38px; font-size: 22px; }
.quick-search-star.is-pinned { color: #c88418; }
.quick-search-close { width: 32px; height: 32px; }
.quick-search-empty { padding: 18px 0; text-align: center; font-size: 13px; }
.quick-search-hint { margin-top: 12px; font-size: 11px; text-align: center; opacity: 0.72; }
/* 保留原鼠标交互样式，仅在键盘导航时显示柔和焦点。 */
.quick-search-trigger:focus-visible,
.quick-search-dialog :is(button, input):focus-visible,
.collapsible-header:focus-visible {
  outline: 2px solid var(--abgi-accent-text, #ff80ab);
  outline-offset: 3px;
}
/* 只禁用菜单的系统触摸呼出与选中文字，不阻止正常页面滚动。 */
.menu-button { -webkit-touch-callout: none; -webkit-user-select: none; user-select: none; }

.section-toggle-label {
  font-size: 13px;
  color: #d95d93;
  font-weight: 600;
}

.section-switch {
  position: relative;
  display: inline-block;
  width: 42px;
  height: 22px;
  flex-shrink: 0;
}

.section-switch input {
  opacity: 0;
  width: 0;
  height: 0;
}

.section-switch-slider {
  position: absolute;
  cursor: pointer;
  inset: 0;
  background: #ffcce6;
  border-radius: 22px;
  transition: background 0.25s;
}

.section-switch-slider::before {
  content: '';
  position: absolute;
  width: 16px;
  height: 16px;
  left: 3px;
  bottom: 3px;
  background: #fff;
  border-radius: 50%;
  transition: transform 0.25s;
  box-shadow: 0 1px 3px rgba(0,0,0,0.15);
}

.section-switch input:checked + .section-switch-slider {
  background: #ff66a3;
}

/* 键盘焦点绘制在可见滑块上，不改变开关原有配色。 */
.section-switch input:focus-visible + .section-switch-slider {
  outline: 3px solid var(--abgi-accent-text, #409cff);
  outline-offset: 3px;
}

.section-switch input:checked + .section-switch-slider::before {
  transform: translateX(20px);
}
</style>

<style>
/* Apple 深色材质直接继承全局令牌，避免首页覆盖无障碍主题设置。 */
html[data-theme="dark"] .home-container {
  background: var(--abgi-bg-gradient) !important;
  color: var(--abgi-text);
  overflow-x: clip !important;
  position: relative;
}
/* 固定冷灰微网格弱化至 0.018，并在径向边缘渐隐。 */
html[data-theme="dark"] .home-container::before {
  content: '';
  position: fixed;
  inset: 0;
  background-image: linear-gradient(rgba(148, 163, 184, 0.03) 1px, transparent 1px),
    linear-gradient(90deg, rgba(148, 163, 184, 0.03) 1px, transparent 1px);
  background-size: 44px 44px;
  mask-image: radial-gradient(ellipse at center, #000 30%, transparent 75%);
  -webkit-mask-image: radial-gradient(ellipse at center, #000 30%, transparent 75%);
  pointer-events: none;
  z-index: 0;
}
/* 自定义壁纸模式隐藏网格。 */
html[data-theme="dark"] .home-container.bg-transparent::before {
  opacity: 0;
}
html[data-theme="dark"] .home-container .anime-canvas {
  /* 只保留深色主题的冷灰渐变背景。 */
  display: none !important;
  opacity: 0 !important;
}
html[data-theme="dark"] .home-container .side-carousel .carousel-wrapper {
  border: 1px solid var(--abgi-border);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .home-container .page-header::after {
  /* 深色页头无需深色遮罩。 */
  display: none;
}
/* 吸顶页头使用半透明磨砂背景，允许浮层超出边界。 */
html[data-theme="dark"] .home-container .page-header {
  position: sticky;
  top: 0;
  z-index: 20;
  overflow: visible !important;
  background: rgba(15, 23, 36, 0.88) !important;
  backdrop-filter: blur(30px) saturate(200%) !important;
  -webkit-backdrop-filter: blur(30px) saturate(200%) !important;
  border: none !important;
  border-bottom: 1px solid rgba(148, 163, 184, 0.16) !important;
  box-shadow: var(--abgi-glass-highlight), 0 8px 24px rgba(2, 8, 23, 0.18) !important;
  border-radius: 0 !important;
  text-shadow: none;
}
/* 透明壁纸下页头降低底色不透明度，同时保留吸顶磨砂以确保文字可读。 */
html[data-theme="dark"] .home-container.bg-transparent .page-header {
  background: rgba(9, 15, 27, 0.62) !important;
}
/* 页头内容保留透明底色。 */
html[data-theme="dark"] .home-container .header-content {
  position: relative;
  background: transparent;
  border: 1px solid var(--abgi-border) !important;
  box-shadow: none !important;
  text-shadow: none;
}
/* 内容卡片使用稳定实体材质，避免背景折射干扰正文。 */
html[data-theme="dark"] .home-container:not(.bg-transparent) :is(.glass-panel, .status-card, .common-menu-panel) {
  background: var(--abgi-surface-solid) !important;
  border: 1px solid var(--abgi-border) !important;
  color: var(--abgi-text);
  backdrop-filter: none !important;
  -webkit-backdrop-filter: none !important;
  box-shadow: var(--abgi-shadow) !important;
}
/* 透明壁纸下内容卡片完全透出背景，仅保留细边框。 */
html[data-theme="dark"] .home-container.bg-transparent :is(.glass-panel, .status-card, .common-menu-panel) {
  background: transparent !important;
  backdrop-filter: none !important;
  -webkit-backdrop-filter: none !important;
  box-shadow: none !important;
  border: 1px solid rgba(148, 163, 184, 0.16) !important;
}
html[data-theme="dark"] .home-container :is(.glass-panel, .status-card):hover {
  border-color: var(--abgi-field-border) !important;
}
/* SVG 光学折射仅用于吸顶导航层。 */
@supports (backdrop-filter: url(#abgi-liquid-glass)) {
  html[data-theme="dark"] .home-container .page-header {
    backdrop-filter: url(#abgi-liquid-glass) blur(26px) saturate(190%) !important;
  }
}
/* Apple 主题：元信息使用次级表面。 */
html[data-theme="dark"] .home-container:not(.bg-transparent) :is(.meta-item, .empty-favorite-tip) {
  background: var(--abgi-surface-2) !important;
  border: 1px solid var(--abgi-border) !important;
  color: var(--abgi-text);
  box-shadow: none !important;
}
/* 透明壁纸下元信息使用轻透底色，保持柔和区分。 */
html[data-theme="dark"] .home-container.bg-transparent :is(.meta-item, .empty-favorite-tip) {
  background: rgba(30, 41, 59, 0.58) !important;
  border-color: rgba(148, 163, 184, 0.16) !important;
}
/* 预计结束提示和菜单以磨砂底色、内高光和双层投影突出层次。 */
html[data-theme="dark"] .home-container :is(.ExpectedToEnd, .menu-context-popup),
html[data-theme="dark"] .home-container.bg-transparent :is(.ExpectedToEnd, .menu-context-popup) {
  background: rgba(15, 23, 36, 0.88) !important;
  backdrop-filter: blur(32px) saturate(200%) !important;
  -webkit-backdrop-filter: blur(32px) saturate(200%) !important;
  border: 1px solid rgba(148, 163, 184, 0.16) !important;
  color: var(--abgi-text);
  box-shadow: var(--abgi-glass-highlight),
    0 4px 12px rgba(2, 8, 23, 0.18), 0 18px 48px rgba(2, 8, 23, 0.30) !important;
}
html[data-theme="dark"] .home-container .meta-item:hover {
  background: var(--abgi-surface-hover) !important;
}
/* Apple 主题：标题、辅助文字与运行状态保持层次和语义辨识。 */
html[data-theme="dark"] .home-container :is(.header-title, .header-subtitle, .status-monitor, .status-monitor h2, .progress-count, .progress-percent, .meta-value, .group-title, .tool-label, .context-menu-title) {
  color: var(--abgi-text);
  text-shadow: none;
}
html[data-theme="dark"] .home-container :is(.monitor-brand, .meta-label, .group-tip, .collapse-indicator, .context-menu-desc, .section-toggle-label, .loading-placeholder) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"] .home-container :is(.header-subtitle, .status-pill, .favorite-badge),
html[data-theme="dark"] .home-container.bg-transparent .favorite-badge {
  background: var(--abgi-accent-soft);
  color: var(--abgi-accent-text);
}
html[data-theme="dark"] .home-container .status-pill.is-running { color: #4ade80; }
html[data-theme="dark"] .home-container .status-pill.is-complete { color: #fbbf24; }
html[data-theme="dark"] .home-container .status-pill.is-error { color: #f87171; }
html[data-theme="dark"] .home-container .status-pill.is-idle { color: var(--abgi-text-muted); }
/* Apple 主题：菜单以冷蓝细边框呈现，进度和开关的激活态使用系统蓝。 */
html[data-theme="dark"] .home-container button,
html[data-theme="dark"] .home-container.bg-transparent button,
html[data-theme="dark"] .home-container :is(.refresh-btn, .menu-button, .context-action-btn, .is-favorite) {
  background: transparent !important;
  color: var(--abgi-text) !important;
  border: 1px solid var(--abgi-border) !important;
  box-shadow: none !important;
  text-shadow: none;
}
html[data-theme="dark"] .home-container button:hover:not(:disabled),
html[data-theme="dark"] .home-container.bg-transparent button:hover:not(:disabled) {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent-text) !important;
  color: var(--abgi-accent-text) !important;
  box-shadow: 0 4px 14px rgba(37, 99, 235, 0.22) !important;
  transform: translateY(-1px);
}
html[data-theme="dark"] .home-container button::after { background: none; }
html[data-theme="dark"] .home-container .favorite-draggable.drag-over-target { outline-color: var(--abgi-accent-text); }
html[data-theme="dark"] .home-container .monitor-divider { background: var(--abgi-separator); }
html[data-theme="dark"] .home-container :is(.chunk, .section-switch-slider) {
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
  box-shadow: none;
}
html[data-theme="dark"] .home-container .chunk.active,
html[data-theme="dark"] .home-container .section-switch input:checked + .section-switch-slider {
  background: linear-gradient(135deg, #2563eb, #1d4ed8);
  border-color: var(--abgi-accent);
  box-shadow: 0 0 0 1px var(--abgi-accent-soft);
}
html[data-theme="dark"] .home-container .section-switch-slider::before { background: var(--abgi-text); }

/* 快搜使用深海玻璃材质，覆盖通用按钮规则但不影响原有弹窗。 */
html[data-theme="dark"] .home-container :is(.quick-search-trigger, .quick-search-mask) {
  --home-search-text: var(--abgi-text, #dce8f5);
  --home-search-border: rgba(148, 163, 184, 0.22);
  --home-search-fill: rgba(15, 23, 36, 0.9);
  --home-search-soft: rgba(96, 165, 250, 0.1);
}
html[data-theme="dark"] .home-container .quick-search-trigger {
  background: var(--home-search-fill) !important;
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}
html[data-theme="dark"] .home-container .quick-search-mask { background: rgba(2, 8, 23, 0.3); }
html[data-theme="dark"] .home-container .quick-search-dialog {
  box-shadow: var(--abgi-glass-highlight, inset 0 1px rgba(255, 255, 255, 0.06)), 0 18px 48px rgba(2, 8, 23, 0.35);
}
html[data-theme="dark"] .home-container .quick-search-star.is-pinned { color: #fbbf24 !important; }

/* 减少透明或提高对比度时隐藏网格，所有导航、内容和浮层使用实体材质。 */
@media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
  html[data-theme="dark"] .home-container::before {
    display: none !important;
  }
  html[data-theme="dark"] .home-container :is(.page-header, .glass-panel, .status-card, .common-menu-panel, .ExpectedToEnd, .menu-context-popup, .quick-search-dialog),
  html[data-theme="dark"] .home-container:is(.bg-transparent, .effects-ready) :is(.page-header, .glass-panel, .status-card, .common-menu-panel, .ExpectedToEnd, .menu-context-popup, .quick-search-dialog) {
    background: #0f1724 !important;
    backdrop-filter: none !important;
    -webkit-backdrop-filter: none !important;
  }
}
</style>
