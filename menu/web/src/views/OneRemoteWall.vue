<template>
  <div ref="consoleRoot" class="rdp-console">
    <header class="console-heading">
      <button class="icon-button" title="返回档案管理" aria-label="返回档案管理" @click="returnToManager"><ArrowLeftOutlined /></button>
      <h1>桌面墙</h1>
      <span class="wall-mode">网页监看</span>
      <div v-if="embedded" class="live-count" role="status">
        <i class="dot" :class="{ online: liveCount > 0 }"></i>{{ liveCount }} 路实时画面
      </div>
      <div v-if="embedded && globalAlerts > 0" class="alert-badge" role="status" :title="`${globalAlerts} 个连接异常`">
        <ExclamationCircleOutlined /> {{ globalAlerts }}
      </div>
      <button v-if="embedded && localActions" class="native-wall-button" :disabled="nativeWallBusy"
        aria-label="打开本机桌面墙" @click="openNativeWall">
        <DesktopOutlined />{{ nativeWallBusy ? '正在打开…' : '本机桌面墙' }}
      </button>
      <button class="account-toggle" :aria-expanded="accountsExpanded" @click="accountsExpanded = !accountsExpanded">
        <TeamOutlined /> 账户
      </button>
      <button class="icon-button" title="刷新状态" aria-label="刷新状态" :disabled="loading" @click="refresh()">
        <ReloadOutlined :spin="loading" />
      </button>
      <button v-if="fullscreenAvailable" class="icon-button" :aria-label="fullscreen ? '退出全屏' : '全屏监看'"
        :title="fullscreen ? '退出全屏' : '全屏监看'" @click="toggleFullscreen">
        <FullscreenExitOutlined v-if="fullscreen" /><FullscreenOutlined v-else />
      </button>
    </header>

    <main class="console-body">
      <aside :class="['accounts', { expanded: accountsExpanded }]" aria-label="账户档案">
        <div class="accounts-heading"><h2>账户档案</h2><span>{{ profiles.length }}</span></div>
        <label class="account-search"><SearchOutlined /><input v-model="search" placeholder="搜索名称或账户" aria-label="搜索桌面账户" /></label>
        <nav class="account-filters" aria-label="查看方式筛选">
          <button v-for="item in filters" :key="item.value" :aria-pressed="filter === item.value"
            @click="filter = item.value">{{ item.label }}</button>
        </nav>
        <div v-if="!initialized && loading" class="sidebar-empty">正在读取档案…</div>
        <div v-else-if="!profiles.length" class="sidebar-empty">暂无账户档案</div>
        <div v-else-if="!filteredProfiles.length" class="sidebar-empty">未找到匹配账户</div>
        <div class="account-list">
          <button v-for="profile in filteredProfiles" :key="profile.id" type="button"
            class="account-row" :class="{ selected: activeId === profile.id, 'has-alert': profile.session?.state === 'failed' || profile.session?.circuitOpen }"
            :aria-label="`打开 ${profile.name} 画面`"
            :disabled="!embedded"
            :title="profile.account"
            @click="selectProfile(profile.id)">
            <DesktopOutlined class="account-icon" />
            <span class="account-name"><strong>{{ profile.name }}</strong><small>{{ profile.native ? '本机 · ' : '' }}{{ profile.account }}</small></span>
            <span class="account-status"><i class="dot" :class="statusClass(profile)"></i>{{ statusLabel(profile) }}</span>
          </button>
        </div>
        <p class="wall-hint">关闭画面后，会话继续运行。</p>
        <button type="button" class="manage-button" @click="returnToManager"><SettingOutlined /> 管理档案</button>
      </aside>

      <section class="workspace" aria-label="远程桌面工作区">
        <div class="workspace-bar">
          <nav class="tabs" aria-label="已打开的桌面">
            <span v-if="!opened.length" class="tabs-empty">已打开的桌面</span>
            <div v-for="profile in opened" :key="profile.id" :class="['tab', { selected: activeId === profile.id }]">
              <button :aria-current="activeId === profile.id ? 'true' : undefined" @click="selectProfile(profile.id)">
                <i class="dot" :class="statusClass(profile)"></i><span>{{ profile.name }}</span>
              </button>
              <button class="tab-close" :aria-label="`关闭 ${profile.name} 画面`" title="关闭画面，会话继续运行"
                @click="closeView(profile.id)"><CloseOutlined /></button>
            </div>
          </nav>
          <div class="layout-options" role="group" aria-label="画面排列">
            <button v-for="option in layouts" :key="option.value" type="button" :title="option.title"
              :aria-label="option.label" :aria-pressed="displayLayout === option.value" @click="chooseLayout(option.value)">
              <component :is="option.icon" />{{ option.label }}
            </button>
          </div>
        </div>
        <div v-if="errorMessage" class="notice" role="alert">
          {{ errorMessage }}<button :disabled="loading" @click="refresh()">重试</button>
        </div>
        <div v-if="initialized && !embedded" class="empty-stage">
          <DesktopOutlined /><h2>{{ status?.mode === 'external' ? '当前使用外部 1Remote' : '内置 RDP 已关闭' }}</h2>
          <button @click="returnToManager">返回档案管理</button>
        </div>
        <div v-else-if="!opened.length" class="empty-stage">
          <DesktopOutlined />
          <h2>{{ !initialized && loading ? '正在读取会话…' : '尚未打开画面' }}</h2>
          <p v-if="initialized && profiles.length">从账户列表选择要查看的桌面。</p>
          <button v-else-if="initialized" @click="returnToManager">前往档案管理</button>
          <div v-if="initialized && stoppedProfiles.length" class="quick-start-list">
            <p class="qs-hint">以下账户已停止，可快速启动：</p>
            <button v-for="p in stoppedProfiles.slice(0, 4)" :key="p.id"
              class="qs-item" :disabled="busy.has(p.id)"
              @click="quickStart(p)">
              <DesktopOutlined />{{ p.name }}
              <span class="qs-account">{{ p.account }}</span>
            </button>
          </div>
        </div>
        <div v-else ref="viewport" :class="['desktops', `layout-${displayLayout}`]"
          @scroll.passive="updateInView"
          :style="{ '--columns': gridColumns }">
          <article v-for="profile in opened" :key="profile.id" v-show="shown(profile.id)"
            v-observe-tile :data-profile-id="profile.id" :aria-label="`${profile.name} 的桌面`"
            :data-stream-active="tileActive(profile.id)"
            :class="['tile', { selected: activeId === profile.id, controlled: controlId === profile.id }]"
            @pointerdown.capture="!$event.target.closest('[data-picture-refresh]') && focusProfile(profile.id)">
            <header class="tile-bar" @dblclick="toggleZoom(profile.id)">
              <strong :title="profile.account">{{ profile.name }}</strong>
              <span class="tile-state" role="status">{{ pictureLabel(profile) }}</span>
              <button v-if="canView(profile)" type="button" data-picture-refresh class="control-button" :aria-label="`刷新画面（${profile.name}）`"
                title="刷新画面" @dblclick.stop @click="requestPictureRefresh(profile.id)"><ReloadOutlined />刷新画面</button>
              <button class="icon-button" :aria-label="zoomed ? `还原 ${profile.name}` : `放大 ${profile.name}`"
                :title="zoomed ? '返回总览 (Esc)' : '在当前窗口放大'" @dblclick.stop @click="toggleZoom(profile.id)">
                <CompressOutlined v-if="zoomed" /><ExpandOutlined v-else />
              </button>
              <button v-if="!profile.native" type="button" class="control-button" :aria-pressed="controlId === profile.id"
                :aria-label="controlId === profile.id ? `结束控制 ${profile.name}` : `控制 ${profile.name}`"
                :title="controlId === profile.id ? '释放操控：Ctrl+Shift+Esc' : '只控制此账户'"
                :disabled="profile.session?.state !== 'connected' || viewerStates[profile.id] !== 'connected'"
                @dblclick.stop @click="toggleControl(profile.id)">
                <ControlOutlined />{{ controlId === profile.id ? '结束控制' : '控制' }}
              </button>
              <button v-else type="button" class="control-button" :disabled="!localActions || busy.has(profile.id)"
                :aria-label="`在本机桌面墙查看 ${profile.name}`" @dblclick.stop @click="openNative(profile)">
                <DesktopOutlined />本机查看
              </button>
            </header>
            <div class="tile-stage" @dblclick="zoomFromPicture($event, profile.id)">
              <OneRemoteDesktopSurface v-if="canView(profile)" :profile-id="profile.id" :label="profile.name"
                :active="tileActive(profile.id)"
                :interactive="controlId === profile.id"
                :refresh-request="refreshRequests.get(profile.id)"
                @refresh-consumed="request => consumeRefresh(profile.id, request)"
                @state-change="state => onViewerState(profile.id, state)" />
              <div v-else-if="!profile.session?.circuitOpen" class="tile-empty">
                <DesktopOutlined /><strong>{{ profile.native ? '本机桌面墙' : statusLabel(profile) }}</strong>
                <span v-if="profile.native">此账户使用原生 RDP 画面，在运行 ABGI 的电脑上打开本机桌面墙查看。</span>
                <span v-if="profile.session?.lastError">{{ profile.session.lastError }}</span>
                <button v-if="profile.native && localActions" :disabled="busy.has(profile.id)" @click="openNative(profile)">
                  {{ busy.has(profile.id) ? '正在打开…' : '在本机桌面墙查看' }}
                </button>
                <button v-else-if="!profile.native && !profile.session?.desired" :disabled="busy.has(profile.id)" @click="startProfile(profile)">
                  {{ busy.has(profile.id) ? '正在启动…' : '启动连接' }}
                </button>
              </div>
              <div v-if="profile.session?.circuitOpen" class="circuit-overlay">
                <ExclamationCircleOutlined />
                <strong>重连已熔断</strong>
                <span>{{ profile.session.lastError || '达到最大重连次数，需手动重启' }}</span>
                <button :disabled="busy.has(profile.id)" @click.stop="confirmRestartTile(profile)"><ReloadOutlined />重启连接</button>
              </div>
            </div>
            <footer class="tile-actions">
              <span>{{ profile.native ? '本机' : '网页' }} · {{ profile.width }} × {{ profile.height }}</span>
              <button :aria-label="`运行 ${profile.name} 的预定程序`" :disabled="busy.has(profile.id)"
                @click="openPrograms(profile)"><PlaySquareOutlined />预定程序</button>
              <button :aria-label="`停止 ${profile.name} 连接`" :disabled="!profile.session?.desired || busy.has(profile.id)"
                @click="confirmSessionAction(profile, 'stop')"><PauseCircleOutlined />停止</button>
              <button v-if="embedded && hasBoundBGI(profile)" :aria-label="`为 ${profile.name} 运行 BGI`"
                :disabled="busy.has(profile.id)" @click="openPrograms(profile, true)"><ThunderboltOutlined />运行 BGI</button>
              <button :aria-label="`重启 ${profile.name} 连接`"
                :disabled="busy.has(profile.id) || (!profile.session?.desired && profile.session?.state !== 'failed')"
                @click="confirmRestartTile(profile)"><ReloadOutlined />重启</button>
              <button class="logout-button" :aria-label="`注销 ${profile.name}`" :disabled="busy.has(profile.id)"
                @click="confirmSessionAction(profile, 'logoff')"><LogoutOutlined />注销</button>
            </footer>
          </article>
        </div>
      </section>
    </main>
    <OneRemotePrograms v-model:open="programsOpen" :profile="programsProfile" :bgi-only="programsBGIOnly" @started="refresh(true)" />
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { message, Modal } from 'ant-design-vue'
import {
  AppstoreOutlined, ArrowLeftOutlined, BorderOutlined, CloseOutlined, ColumnWidthOutlined,
  CompressOutlined, ControlOutlined, DesktopOutlined, ExclamationCircleOutlined, ExpandOutlined,
  FullscreenExitOutlined, FullscreenOutlined, LogoutOutlined, PauseCircleOutlined,
  PlaySquareOutlined, ReloadOutlined, SearchOutlined, SettingOutlined, TeamOutlined,
  ThunderboltOutlined, UnorderedListOutlined
} from '@ant-design/icons-vue'
import OneRemoteDesktopSurface from '@/components/oneRemote/OneRemoteDesktopSurface.vue'
import OneRemotePrograms from '@/components/oneRemote/OneRemotePrograms.vue'
import { useSessionPrograms } from '@/composables/useSessionPrograms'
import { apiMethods } from '@/utils/api'
import { useDesktopRouteActivity, usesNativeDesktop } from '@/utils/openRemoteDesktop'

const layouts = [
  { value: 'single', label: '单个', title: '用标签切换桌面', icon: BorderOutlined },
  { value: 'one', label: '单列', title: '单列滚动查看', icon: UnorderedListOutlined },
  { value: 'two', label: '双列', title: '双列滚动查看', icon: ColumnWidthOutlined },
  { value: 'grid', label: '网格', title: '平铺所有已打开的画面', icon: AppstoreOutlined }
]
const router = useRouter()
const route = useRoute()
const routeActive = useDesktopRouteActivity()
const catalog = ref([])
const status = ref(null)
const initialized = ref(false)
const loading = ref(false)
const errorMessage = ref('')
const openIds = ref([])
const activeId = ref('')
const controlId = ref('')
const layout = ref('grid')
const zoomed = ref(false)
const accountsExpanded = ref(false)
const consoleRoot = ref(null)
const viewport = ref(null)
const pageVisible = ref(!document.hidden)
const fullscreen = ref(false)
const fullscreenAvailable = Boolean(document.fullscreenEnabled)
const programsOpen = ref(false)
const programsProfileId = ref('')
const programsBGIOnly = ref(false)
const { load: loadPrograms, hasBoundBGI } = useSessionPrograms()
const nativeWallBusy = ref(false)
const confirming = ref(false)
const search = ref('')
const filter = ref('all')
const filters = [{ label: '全部', value: 'all' }, { label: '网页', value: 'web' }, { label: '本机', value: 'native' }]
const refreshRequests = reactive(new Map())
const inView = reactive(new Set())
const viewerStates = reactive({})
const busy = reactive(new Set())
const embedded = computed(() => status.value?.mode === 'embedded')
const localActions = computed(() => status.value?.localWindowActions === true)
const displayLayout = computed(() => zoomed.value ? 'single' : layout.value)
const gridColumns = computed(() => Math.max(1, Math.ceil(Math.sqrt(openIds.value.length))))
const profiles = computed(() => {
  const sessions = new Map((status.value?.managedSessions || []).map(session => [session.profileId, session]))
  return catalog.value.map(profile => {
    const session = sessions.get(profile.id)
    return { ...profile, session, native: usesNativeDesktop(profile.id, session, status.value?.nativeProfiles),
      account: profile.domain ? `${profile.domain}\\${profile.username}` : profile.username }
  })
})
const byId = computed(() => new Map(profiles.value.map(profile => [profile.id, profile])))
const filteredProfiles = computed(() => {
  const keyword = search.value.trim().toLowerCase()
  return profiles.value.filter(profile => (filter.value === 'all' || profile.native === (filter.value === 'native')) &&
    (!keyword || `${profile.name} ${profile.account}`.toLowerCase().includes(keyword)))
})
const opened = computed(() => openIds.value.map(id => byId.value.get(id)).filter(Boolean))
const liveCount = computed(() => opened.value.filter(profile => canView(profile) &&
  tileActive(profile.id) && viewerStates[profile.id] === 'connected').length)
const globalAlerts = computed(() => profiles.value.filter(p =>
  p.session?.state === 'failed' || p.session?.circuitOpen
).length)
const stoppedProfiles = computed(() =>
  profiles.value.filter(p => !p.native && !p.session?.desired && p.session?.state !== 'starting')
)

const canView = profile => embedded.value && !profile.native && profile.session?.desired === true &&
  ['connected', 'reconnecting'].includes(profile.session.state)
const shown = id => displayLayout.value !== 'single' || id === activeId.value
const tileActive = id => routeActive.value && pageVisible.value && shown(id) && inView.has(id)
const statusClass = profile => profile.native ? 'native' : ({
  connected: 'online', starting: 'waiting', reconnecting: 'waiting', failed: 'failed'
}[profile.session?.state] || '')
const statusLabel = profile => {
  if (profile.session?.circuitOpen) return '重连已熔断'
  return ({ connected: '已连接', starting: '启动中', reconnecting: '重连中', failed: '连接失败', stopped: '已停止' }
    [profile.session?.state] || '未启动')
}
function pictureLabel(profile) {
  if (!canView(profile) || profile.session.state === 'reconnecting') return statusLabel(profile)
  return ({ connected: '实时', failed: '画面失败', disconnected: '画面已断开', paused: '画面已暂停' }
    [viewerStates[profile.id]] || '等待画面')
}

const observedTiles = new Set()
let resizeObserver
let visibilityFrame = 0
let disposed = false
let timer
let refreshAgain = false
let refreshRequestId = 0
let previousScroll = 0
let nextPictureRequest = 0
let entryFocus = null
function requestPictureRefresh(id, enteringWall = false) {
  const profile = byId.value.get(id)
  if (!routeActive.value || !pageVisible.value || document.hidden || !profile || !canView(profile)) return
  if (!enteringWall && (!openIds.value.includes(id) || !tileActive(id))) {
    message.info(`请先显示 ${profile.name} 的画面，再刷新。`)
    return
  }
  refreshRequests.set(id, ++nextPictureRequest)
}
function consumeRefresh(id, request) {
  if (refreshRequests.get(id) === request) refreshRequests.delete(id)
}
function updateInView() {
  const root = viewport.value
  if (!root) return
  const rootRect = root.getBoundingClientRect()
  for (const element of observedTiles) {
    const rect = element.getBoundingClientRect()
    const visible = rect.width > 0 && rect.height > 0 && rect.right > rootRect.left && rect.left < rootRect.right &&
      rect.bottom > rootRect.top && rect.top < rootRect.bottom
    const id = element.dataset.profileId
    if (visible) inView.add(id)
    else {
      if (inView.delete(id)) refreshRequests.delete(id)
      if (controlId.value === id) controlId.value = ''
    }
  }
}
function scheduleVisibility() {
  if (disposed || visibilityFrame) return
  visibilityFrame = requestAnimationFrame(() => {
    visibilityFrame = 0
    if (!disposed) updateInView()
  })
}
const vObserveTile = {
  mounted(element) {
    observedTiles.add(element)
    scheduleVisibility()
  },
  unmounted(element) {
    observedTiles.delete(element)
    inView.delete(element.dataset.profileId)
    delete viewerStates[element.dataset.profileId]
  }
}

function onViewerState(id, state) {
  viewerStates[id] = state
  if (state !== 'connected' && controlId.value === id) controlId.value = ''
}
function focusProfile(id) {
  if (activeId.value !== id) {
    controlId.value = ''
    if (displayLayout.value === 'single') refreshRequests.delete(activeId.value)
  }
  activeId.value = id
}
function selectProfile(id) {
  if (!openIds.value.includes(id)) openIds.value.push(id)
  focusProfile(id)
  accountsExpanded.value = false
  nextTick(() => {
    if (disposed || activeId.value !== id) return
    const tile = Array.from(viewport.value?.children || []).find(element => element.dataset.profileId === id)
    tile?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  })
}
function closeView(id) {
  const index = openIds.value.indexOf(id)
  if (index < 0) return
  refreshRequests.delete(id)
  openIds.value.splice(index, 1)
  if (activeId.value === id) focusProfile(openIds.value[Math.min(index, openIds.value.length - 1)] || '')
  if (!openIds.value.length) zoomed.value = false
}
function chooseLayout(value) {
  zoomed.value = false
  layout.value = value
}
function toggleZoom(id) {
  focusProfile(id)
  if (zoomed.value) {
    zoomed.value = false
    nextTick(() => { if (viewport.value) viewport.value.scrollTop = previousScroll })
  } else if (layout.value === 'single') {
    layout.value = 'grid'
  } else {
    previousScroll = viewport.value?.scrollTop || 0
    zoomed.value = true
  }
}
function zoomFromPicture(event, id) {
  if (controlId.value !== id && !event.target.closest('button,input,textarea,select')) toggleZoom(id)
}
function toggleControl(id) {
  focusProfile(id)
  controlId.value = controlId.value === id ? '' : id
}
function onEscape(event) {
  if (programsOpen.value || confirming.value) return
  if (event.key === 'Escape' && (event.ctrlKey || event.metaKey) && event.shiftKey) {
    releaseControl()
    event.preventDefault()
    event.stopImmediatePropagation()
    return
  }
  if (event.key !== 'Escape' || !zoomed.value) return
  event.preventDefault()
  event.stopImmediatePropagation()
  controlId.value = ''
  toggleZoom(activeId.value)
}
function onFullscreen() { fullscreen.value = document.fullscreenElement === consoleRoot.value }
async function toggleFullscreen() {
  try {
    if (fullscreen.value) await document.exitFullscreen()
    else await consoleRoot.value.requestFullscreen()
  } catch { message.warning('浏览器未能切换全屏') }
}
function returnToManager() {
  if (window.history.state?.back && router.resolve(window.history.state.back).path === '/OneRemote') router.back()
  else router.replace('/OneRemote')
}

function readWorkspace() {
  try { return JSON.parse(sessionStorage.getItem('oneRemoteConsoleViews')) } catch { return null }
}
function consumeEntryFocus(enteringWall = false) {
  if (!entryFocus || !initialized.value) return
  const { id, refreshPicture, cancelled } = entryFocus
  entryFocus = null
  const profile = byId.value.get(id)
  if (embedded.value && profile) {
    if (enteringWall && refreshPicture) zoomed.value = true
    if (enteringWall || !refreshPicture) selectProfile(id)
    if (refreshPicture && !cancelled) requestPictureRefresh(id, enteringWall)
  } else if (embedded.value) message.info('此档案已不存在')
  const query = { ...route.query }
  delete query.focus
  if (query.refresh === '1') delete query.refresh
  router.replace({ path: route.path, query, hash: route.hash })
}
function applyWorkspace() {
  const enteringWall = !initialized.value
  if (enteringWall) {
    const saved = readWorkspace()
    const savedIds = Array.isArray(saved?.ids) ? saved.ids : profiles.value
      .filter(profile => profile.session?.desired && ['connected', 'reconnecting'].includes(profile.session.state)).map(profile => profile.id)
    openIds.value = [...new Set(savedIds)]
    activeId.value = saved?.active || ''
    initialized.value = true
    accountsExpanded.value = !openIds.value.length
  }
  openIds.value = openIds.value.filter(id => byId.value.has(id))
  for (const id of refreshRequests.keys()) {
    const profile = byId.value.get(id)
    if (!profile || !canView(profile)) refreshRequests.delete(id)
  }
  if (!openIds.value.includes(activeId.value)) focusProfile(openIds.value[0] || '')
  if (controlId.value && (!embedded.value || byId.value.get(controlId.value)?.session?.state !== 'connected')) {
    controlId.value = ''
  }
  if (!openIds.value.length) zoomed.value = false
  consumeEntryFocus(enteringWall)
}
function scheduleRefresh() {
  clearTimeout(timer)
  if (!disposed && pageVisible.value) timer = window.setTimeout(() => refresh(), 5000)
}
async function refresh(afterAction = false) {
  if (disposed || !pageVisible.value) return
  if (loading.value) {
    if (afterAction) refreshAgain = true
    return
  }
  clearTimeout(timer)
  loading.value = true
  const requestId = ++refreshRequestId
  try {
    const [profileReply, statusReply] = await Promise.all([apiMethods.oneRemoteGetProfiles(), apiMethods.oneRemoteGetStatus()])
    if (disposed || requestId !== refreshRequestId) return
    catalog.value = profileReply.data || []
    status.value = statusReply.data
    if (embedded.value) void loadPrograms(afterAction)
    errorMessage.value = ''
    applyWorkspace()
  } catch (error) {
    if (disposed) return
    errorMessage.value = error?.error || error?.message || '无法读取 RDP 状态'
    if (error?.errorCode === 'RDP_FEATURE_DISABLED') {
      status.value = null
      controlId.value = ''
    }
  } finally {
    loading.value = false
    if (refreshAgain) {
      refreshAgain = false
      refresh()
    } else scheduleRefresh()
  }
}
async function runAction(profile, action, errorMessage = '会话操作失败') {
  if (busy.has(profile.id)) return false
  busy.add(profile.id)
  try {
    await action(profile.id)
    return true
  } catch (error) {
    if (!disposed) message.error(error?.error || error?.message || errorMessage)
    return false
  } finally {
    await refresh(true)
    while (!disposed && loading.value) {
      await new Promise(resolve => window.setTimeout(resolve, 50))
    }
    busy.delete(profile.id)
  }
}
function startProfile(profile) {
  if (embedded.value && !profile.native && !profile.session?.desired) runAction(profile, apiMethods.oneRemoteStartProfile)
}
function openNative(profile) {
  releaseControl()
  if (embedded.value && localActions.value) runAction(profile, apiMethods.oneRemoteOpenNativeWall)
}
async function openNativeWall() {
  if (nativeWallBusy.value || !localActions.value || !embedded.value) return
  releaseControl()
  nativeWallBusy.value = true
  try {
    await apiMethods.oneRemoteOpenNativeWall()
  } catch (error) {
    if (!disposed) message.error(error?.error || error?.message || '本机桌面墙打开失败')
  } finally {
    nativeWallBusy.value = false
  }
}
const programsProfile = computed(() => byId.value.get(programsProfileId.value))
function openPrograms(profile, bgiOnly = false) {
  releaseControl()
  programsProfileId.value = profile.id
  programsBGIOnly.value = bgiOnly
  programsOpen.value = true
}
function releaseControl() { controlId.value = '' }
function confirmSessionAction(profile, action) {
  if (busy.has(profile.id) || confirming.value) return
  releaseControl()
  const target = { ...profile }
  const logoff = action === 'logoff'
  confirming.value = true
  Modal.confirm({
    title: logoff ? `注销 ${target.name}？` : `停止 ${target.name} 的连接？`,
    content: logoff
      ? `将注销 Windows 账户 ${target.account}，并关闭此账户内的全部程序。未保存的内容会丢失。`
      : '将断开 RDP 连接，并取消随连接运行的预定程序。仅结束观看可选择关闭画面。',
    okText: logoff ? '注销会话' : '停止连接',
    okType: 'danger',
    cancelText: '取消',
    cancelButtonProps: { 'aria-label': '取消' },
    getContainer: () => document.fullscreenElement || document.body,
    afterClose: () => { confirming.value = false },
    onOk: async () => {
      const succeeded = await runAction(target, logoff ? apiMethods.oneRemoteLogoffProfile : apiMethods.oneRemoteStopProfile)
      if (!succeeded) throw new Error('会话操作失败')
      if (!disposed) message.success(logoff ? 'Windows 会话已注销' : 'RDP 连接已停止')
    }
  })
}
function confirmRestartTile(profile) {
  if (busy.has(profile.id) || confirming.value) return
  releaseControl()
  const target = { ...profile }
  confirming.value = true
  Modal.confirm({
    title: `重启 ${target.name} 的 RDP 连接？`,
    content: '将先停止当前连接，再重新建立。画面会短暂中断；重连成功后，按档案设置运行预定程序。',
    okText: '重启连接',
    okType: 'primary',
    cancelText: '取消',
    cancelButtonProps: { 'aria-label': '取消' },
    getContainer: () => document.fullscreenElement || document.body,
    afterClose: () => { confirming.value = false },
    onOk: async () => {
      const current = byId.value.get(target.id)
      if (disposed || !embedded.value || !current || current.account !== target.account ||
          (!current.session?.desired && current.session?.state !== 'failed' && !current.session?.circuitOpen)) {
        if (!disposed) message.warning('账户或连接状态已变化，请重新确认。')
        return
      }
      const restarted = await runAction(current, async id => {
        const stopped = await apiMethods.oneRemoteStopProfile(id)
        if (stopped?.message !== 'success' && stopped?.status !== 'success') {
          throw new Error(stopped?.error || '未能确认 RDP 连接已停止')
        }
        try {
          await apiMethods.oneRemoteStartProfile(id)
        } catch (error) {
          throw new Error(`连接已停止，启动失败：${error?.error || error?.message || '无法启动 RDP 连接'}`)
        }
      })
      if (!restarted) throw new Error('重启连接失败')
      if (!disposed) message.success('RDP 连接重启请求已提交')
    }
  })
}
function quickStart(profile) {
  if (busy.has(profile.id)) return
  selectProfile(profile.id)
  startProfile(profile)
}
function visibilityChanged() {
  pageVisible.value = !document.hidden
  if (pageVisible.value) refresh(true)
  else {
    clearTimeout(timer)
    refreshRequests.clear()
    if (entryFocus) entryFocus.cancelled = true
    controlId.value = ''
  }
}
watch(() => route.query, query => {
  entryFocus = typeof query.focus === 'string'
    ? { id: query.focus, refreshPicture: query.refresh === '1', cancelled: document.hidden } : null
  consumeEntryFocus()
}, { immediate: true })
onBeforeRouteLeave(() => {
  entryFocus = null
  refreshRequests.clear()
})
watch([openIds, activeId], () => {
  if (initialized.value) {
    try { sessionStorage.setItem('oneRemoteConsoleViews', JSON.stringify({ ids: openIds.value, active: activeId.value })) } catch {}
  }
}, { deep: true })
watch(layout, value => {
  try { localStorage.setItem('oneRemoteConsoleLayout', value) } catch {}
})
watch(filter, value => {
  try { localStorage.setItem('oneRemoteWallFilter', value) } catch {}
})
watch([openIds, layout, zoomed, activeId, accountsExpanded], () => nextTick(scheduleVisibility), { deep: true, flush: 'post' })
watch(viewport, (element, previous) => {
  if (previous) resizeObserver?.unobserve(previous)
  if (element) resizeObserver?.observe(element)
  scheduleVisibility()
}, { flush: 'post' })
onMounted(() => {
  if (window.ResizeObserver) resizeObserver = new ResizeObserver(scheduleVisibility)
  try {
    const saved = localStorage.getItem('oneRemoteConsoleLayout')
    if (saved === 'tabs') layout.value = 'single'
    else if (layouts.some(option => option.value === saved)) layout.value = saved
    const savedFilter = localStorage.getItem('oneRemoteWallFilter')
    if (filters.some(option => option.value === savedFilter)) filter.value = savedFilter
  } catch {}
  window.addEventListener('keydown', onEscape, true)
  window.addEventListener('blur', releaseControl)
  document.addEventListener('visibilitychange', visibilityChanged)
  document.addEventListener('fullscreenchange', onFullscreen)
  window.addEventListener('resize', scheduleVisibility)
  refresh()
})
onBeforeUnmount(() => {
  disposed = true
  clearTimeout(timer)
  resizeObserver?.disconnect()
  cancelAnimationFrame(visibilityFrame)
  window.removeEventListener('resize', scheduleVisibility)
  window.removeEventListener('keydown', onEscape, true)
  window.removeEventListener('blur', releaseControl)
  document.removeEventListener('visibilitychange', visibilityChanged)
  document.removeEventListener('fullscreenchange', onFullscreen)
})
</script>

<style scoped>
.rdp-console {
  --line: #303a45;
  --muted: #a3b2c2;
  --accent: #77c9ed;
  display: grid;
  grid-template-rows: auto minmax(0, 1fr);
  width: 100%;
  height: 100vh;
  height: 100dvh;
  overflow: hidden;
  color: #e8eff5;
  background: #10161d;
  font: 14px/1.4 "Segoe UI", "Microsoft YaHei", sans-serif;
}
.rdp-console, .rdp-console :deep(*) { box-sizing: border-box; }
.rdp-console button { font: inherit; }
.console-heading button, .accounts button, .workspace-bar button, .tile-bar button, .empty-stage button,
.tile-empty button, .notice button, .tile-actions button, .account-filters button {
  border: 0;
  border-radius: 5px;
  color: inherit;
  background: transparent;
  cursor: pointer;
}
.rdp-console button:disabled { opacity: .45; cursor: default; }
.rdp-console button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.console-heading, .accounts-heading, .workspace-bar, .tile-bar, .tab, .tab button, .layout-options,
.live-count, .account-status, .control-button, .manage-button { display: flex; align-items: center; }
.console-heading { gap: 10px; min-height: 54px; padding: 6px 14px; border-bottom: 1px solid var(--line); background: #1b252f; }
.console-heading h1 { margin: 0; color: inherit; font-size: 18px; }
.live-count { gap: 8px; margin-left: auto; color: #c0ceda; font-size: 12px; }
.console-heading h1 + button { margin-left: auto; }
.icon-button { flex: none; display: inline-grid; place-items: center; width: 32px; height: 32px; }
.icon-button:hover:enabled, .account-toggle:hover, .manage-button:hover, .tab button:hover { background: #344251; }
.account-toggle { display: none; padding: 5px 8px; }
.wall-mode { color: var(--muted); font-size: 12px; }
.console-heading .native-wall-button { display: inline-flex; align-items: center; gap: 7px; padding: 6px 10px; border: 1px solid #41596b; font-size: 12px; }
.console-body { display: grid; grid-template-columns: clamp(184px, 19vw, 260px) minmax(0, 1fr); min-height: 0; }
.accounts { display: flex; flex-direction: column; min-width: 0; min-height: 0; border-right: 1px solid var(--line); background: #181f27; }
.accounts-heading { justify-content: space-between; padding: 16px 14px 10px; }
.accounts-heading h2 { margin: 0; font-size: 14px; color: inherit; }
.accounts-heading span, .sidebar-empty, .tabs-empty { color: var(--muted); font-size: 12px; }
.account-search { display: flex; align-items: center; gap: 8px; margin: 0 10px 10px; padding: 8px; border: 1px solid var(--line); border-radius: 6px; color: var(--muted); }
.account-search input { min-width: 0; width: 100%; border: 0; outline: 0; background: transparent; color: #e8eff5; font: inherit; font-size: 12px; }
.account-search:focus-within { border-color: var(--accent); }
.account-filters { display: flex; gap: 5px; padding: 0 10px 10px; }
.account-filters button { flex: 1; padding: 5px; font-size: 12px; color: var(--muted); }
.account-filters button[aria-pressed="true"] { background: #2b3c4b; color: #eaf4fa; }
.sidebar-empty { padding: 12px 14px; }
.account-list { display: flex; flex-direction: column; gap: 4px; padding: 4px 7px; overflow-y: auto; }
.accounts .account-row { display: grid; grid-template-columns: 18px minmax(0, 1fr) auto; align-items: center; gap: 8px; width: 100%; padding: 9px 7px; text-align: left; }
.account-row:hover:enabled { background: #26323e; }
.accounts .account-row.selected { background: #263c4b; }
.account-icon { color: #8cb5ca; }
.account-name, .tile-bar strong { min-width: 0; }
.account-name strong, .account-name small, .tile-bar strong, .tab button span:not(.anticon) { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.account-name strong, .account-name small { display: block; }
.account-name small { margin-top: 2px; color: var(--muted); font-size: 11px; }
.account-status, .tile-state { gap: 5px; color: var(--muted); font-size: 11px; white-space: nowrap; }
.dot { display: inline-block; flex: none; width: 7px; height: 7px; border-radius: 50%; background: #818b99; }
.dot.online { background: #70cf9e; }
.dot.waiting { background: #f1c46e; }
.dot.failed { background: #f58f86; }
.dot.native { background: #aba4e9; }
.wall-hint { margin: auto 14px 4px; padding-top: 12px; color: var(--muted); font-size: 11px; }
.accounts .manage-button { gap: 8px; margin: 0 7px 8px; padding: 8px; color: #c1d0dc; text-align: left; }
.workspace { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
.workspace-bar { flex-wrap: wrap; gap: 8px 16px; min-height: 48px; padding: 6px 10px; border-bottom: 1px solid var(--line); background: #171e26; }
.tabs { display: flex; align-items: center; gap: 4px; flex: 1 1 150px; overflow-x: auto; }
.tab { flex: none; border: 1px solid transparent; border-radius: 5px; color: var(--muted); }
.tab.selected { border-color: #476176; color: #eff6fb; background: #2b3c4b; }
.tab button { gap: 6px; height: 30px; padding: 3px 8px; max-width: 150px; }
.tab .tab-close { padding: 4px 5px; font-size: 11px; }
.layout-options { flex: none; gap: 2px; padding: 2px; border: 1px solid var(--line); border-radius: 6px; }
.layout-options button { display: flex; align-items: center; gap: 5px; padding: 5px 7px; color: var(--muted); font-size: 12px; }
.layout-options button[aria-pressed="true"] { color: #fff; background: #354657; }
.desktops { display: grid; flex: 1; min-height: 0; min-width: 0; gap: 8px; padding: 8px; overflow: auto; }
.layout-grid { grid-template-columns: repeat(var(--columns), minmax(0, 1fr)); grid-auto-rows: minmax(112px, 1fr); }
.layout-single { grid-template: minmax(0, 1fr) / minmax(0, 1fr); }
.layout-one, .layout-two { align-content: start; grid-template-columns: minmax(0, 1fr); grid-auto-rows: max-content; }
.layout-two { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.tile { display: grid; grid-template-rows: auto minmax(0, 1fr) auto; min-width: 0; min-height: 0; overflow: hidden; border-radius: 8px; border: 1px solid var(--line); background: #070a0e; }
.layout-one .tile, .layout-two .tile { display: flex; flex-direction: column; align-self: start; }
.layout-one .tile-stage, .layout-two .tile-stage { flex: 0 0 auto; width: 100%; aspect-ratio: 16 / 9; }
.tile.selected { border-color: #568ba7; }
.tile.controlled { border-color: var(--accent); }
.tile-bar { gap: 5px; padding: 4px 6px 4px 10px; background: #1d2832; }
.tile-bar strong { flex: 1; color: #eef4f9; font-size: 13px; }
.tile-bar .icon-button { width: 27px; height: 27px; }
.tile-bar .control-button { flex: none; gap: 5px; height: 26px; padding: 2px 7px; border: 1px solid #41596b; font-size: 12px; }
.tile-bar .control-button[aria-pressed="true"] { color: #b9e9ff; background: #284f65; }
.tile-stage { position: relative; min-height: 0; min-width: 0; overflow: hidden; }
.tile-stage > :first-child { position: absolute; inset: 0; }
.tile-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; padding: 5px 8px; min-height: 34px; border-top: 1px solid var(--line); background: #19232c; }
.tile-actions > span { flex: 1; font-size: 11px; color: var(--muted); }
.tile-actions button { display: inline-flex; align-items: center; justify-content: center; gap: 4px; min-height: 26px; padding: 3px 6px; font-size: 12px; color: #b9cbd9; }
.tile-actions button:hover:enabled { background: #334251; }
.tile-actions .logout-button { color: #fca9a0; }
.tile-actions .logout-button:hover:enabled { background: #4b2e33; }
.empty-stage, .tile-empty { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 12px; text-align: center; color: var(--muted); }
.empty-stage { flex: 1; }
.empty-stage > .anticon, .tile-empty > .anticon { color: #71869a; font-size: 30px; }
.empty-stage h2, .empty-stage p { margin: 0; color: inherit; }
.empty-stage h2 { color: #e3edf6; font-size: 17px; }
.empty-stage button, .tile-empty button, .notice button { padding: 5px 10px; color: #b4e9ff; background: #224559; }
.tile-empty { overflow: auto; font-size: 12px; }
.notice { display: flex; align-items: center; gap: 10px; padding: 6px 12px; color: #f8ce83; background: #382d20; }
@media (max-width: 820px) {
  .account-toggle { display: inline-flex; gap: 5px; align-items: center; }
  .console-body { display: flex; flex-direction: column; }
  .accounts { display: none; flex: none; max-height: 27dvh; border: 0; border-bottom: 1px solid var(--line); }
  .accounts.expanded { display: flex; }
  .accounts-heading, .accounts .manage-button { display: none; }
  .account-search { margin-top: 8px; }
  .wall-hint { display: none; }
  .workspace { flex: 1; }
  .tile-actions > span { display: none; }
  .tile-actions { justify-content: flex-end; }
}
@media (max-width: 550px) {
  .console-heading { min-height: 44px; gap: 4px; padding: 4px 7px; }
  .console-heading h1 { font-size: 16px; }
  .wall-mode { display: none; }
  .console-heading { flex-wrap: wrap; }
  .workspace-bar { gap: 4px; padding: 4px 6px; }
  .tabs { flex-basis: 100%; }
  .layout-two, .layout-grid { grid-template-columns: minmax(0, 1fr); }
  .layout-grid { grid-auto-rows: minmax(140px, 1fr); }
  .desktops { padding: 5px; gap: 5px; }
}

.alert-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 8px;
  border-radius: 12px;
  color: #fca9a0;
  background: #4b2e33;
  font-size: 12px;
}

.account-row.has-alert .dot { background: #f58f86; }
.account-row.has-alert .account-name strong { color: #fca9a0; }

.circuit-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 16px;
  background: rgba(10, 14, 20, 0.82);
  color: #fca9a0;
  font-size: 13px;
  text-align: center;
  z-index: 10;
}
.circuit-overlay strong { font-size: 15px; }
.circuit-overlay > span:not(.anticon) { color: #d4bfc0; font-size: 12px; }
.circuit-overlay button {
  margin-top: 4px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 14px;
  border: 1px solid #c05050;
  border-radius: 5px;
  color: #fca9a0;
  background: #3d2222;
  cursor: pointer;
  font: inherit;
}
.circuit-overlay button:hover:enabled { background: #562828; }

.quick-start-list { display: flex; flex-direction: column; gap: 6px; margin-top: 8px; width: 100%; max-width: 320px; }
.quick-start-list .qs-hint { margin: 0 0 2px; color: var(--muted); font-size: 12px; }
.quick-start-list .qs-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border: 1px solid #344657;
  border-radius: 6px;
  color: #c8dce9;
  background: #1e2d3a;
  cursor: pointer;
  font: inherit;
  text-align: left;
}
.qs-item:hover:enabled { background: #263c4e; }
.qs-item .qs-account { margin-left: auto; color: var(--muted); font-size: 11px; }
.qs-item:disabled { opacity: .5; cursor: default; }
</style>

<style>
/* 桌面墙使用液态玻璃深色渐变与玻璃工具面板，保留全部监看和控制状态。 */
html[data-theme="dark"] .rdp-console {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(10, 132, 255, 0.14);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.2);
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff6961;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .rdp-console {
  --line: var(--abgi-border);
  --muted: var(--abgi-text-secondary);
  --accent: var(--abgi-accent-text);
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .rdp-console :is(.console-heading, .accounts, .workspace-bar, .tile-bar, .tile-actions) {
  background: var(--abgi-surface);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .rdp-console :is(.tile, .tile-stage) {
  background: var(--abgi-surface-solid);
}
html[data-theme="dark"] .rdp-console :is(.live-count, .account-search input, .account-icon, .accounts .manage-button, .tile-bar strong, .tile-actions button, .empty-stage h2, .account-row.has-alert .account-name strong) {
  color: var(--abgi-text);
}
html[data-theme="dark"] .rdp-console .account-search input::placeholder,
html[data-theme="dark"] .rdp-console :is(.empty-stage > .anticon, .tile-empty > .anticon, .circuit-overlay > span:not(.anticon)) {
  color: var(--abgi-text-secondary);
}
html[data-theme="dark"] .rdp-console :is(.console-heading .native-wall-button, .tab.selected, .tile.selected, .tile.controlled, .tile-bar .control-button, .quick-start-list .qs-item) {
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .rdp-console :is(.icon-button:hover:enabled, .account-toggle:hover, .manage-button:hover, .tab button:hover, .account-row:hover:enabled, .tile-actions button:hover:enabled, .qs-item:hover:enabled) {
  color: var(--abgi-accent-text);
  background: var(--abgi-surface-hover);
}
/* 告警仍以高对比色区分，移除蓝灰和红褐色的面板底。 */
html[data-theme="dark"] .rdp-console :is(.notice, .alert-badge, .tile-actions .logout-button:hover:enabled, .circuit-overlay button, .circuit-overlay button:hover:enabled) {
  background: var(--abgi-surface-2);
}
html[data-theme="dark"] .rdp-console :is(.alert-badge, .tile-actions .logout-button, .circuit-overlay, .circuit-overlay button) {
  color: var(--abgi-danger);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .rdp-console .notice {
  color: var(--abgi-warning);
}
html[data-theme="dark"] .rdp-console .circuit-overlay {
  background: var(--abgi-surface-solid);
}
/* 搜索字段、次级操作和选中桌面分别使用输入底、次级底与蓝色强调。 */
html[data-theme="dark"] .rdp-console .account-search {
  background: var(--abgi-field);
  border-color: var(--abgi-field-border);
}
html[data-theme="dark"] .rdp-console .account-search:focus-within {
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .rdp-console .account-search input::placeholder {
  color: var(--abgi-text-muted);
}
html[data-theme="dark"] .rdp-console .quick-start-list .qs-item {
  color: var(--abgi-text);
  background: var(--abgi-surface-2);
  border-color: var(--abgi-border);
}
html[data-theme="dark"] .rdp-console :is(.account-filters button[aria-pressed="true"], .accounts .account-row.selected, .tab.selected, .layout-options button[aria-pressed="true"], .tile-bar .control-button[aria-pressed="true"], .empty-stage button, .tile-empty button, .notice button) {
  color: var(--abgi-accent-text);
  background: var(--abgi-accent-soft);
  border-color: var(--abgi-accent);
}
html[data-theme="dark"] .rdp-console :is(.tile.selected, .tile.controlled) {
  border-color: var(--abgi-accent);
  box-shadow: var(--abgi-shadow);
}
</style>
