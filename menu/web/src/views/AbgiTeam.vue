<template>
  <a-config-provider :theme="themeConfig">
    <div class="team-page" :class="{ 'is-moongazer': isMoongazerTheme }">
      <header class="team-header glass-panel">
        <div class="team-brand">
          <a-tooltip title="返回首页">
            <a-button type="text" shape="circle" aria-label="返回首页" @click="router.push('/')">
              <template #icon><ArrowLeftOutlined /></template>
            </a-button>
          </a-tooltip>
          <span class="brand-mark"><ClusterOutlined /></span>
          <div class="brand-copy">
            <span class="brand-kicker">ABGI CLUSTER CONTROL</span>
            <h1>团酱</h1>
          </div>
        </div>

        <div class="cluster-stats" aria-label="集群状态">
          <div class="cluster-stat is-online"><span>在线</span><strong>{{ onlineCount }}</strong></div>
          <div class="cluster-stat is-running"><span>运行</span><strong>{{ runningCount }}</strong></div>
          <div class="cluster-stat is-alert"><span>异常</span><strong>{{ exceptionCount }}</strong></div>
          <div class="cluster-stat"><span>总计</span><strong>{{ connections.length }}</strong></div>
        </div>

        <div class="header-actions">
          <!-- 使用望月页面相同的月亮与太阳图标切换两套团酱视觉主题。 -->
          <a-tooltip :title="isMoongazerTheme ? '切换默认主题' : '切换望月主题'">
            <a-button
              shape="circle"
              :aria-label="isMoongazerTheme ? '切换默认主题' : '切换望月主题'"
              :aria-pressed="isMoongazerTheme"
              @click="toggleTheme"
            >
              <template #icon><component :is="isMoongazerTheme ? Sun : Moon" /></template>
            </a-button>
          </a-tooltip>
          <a-tooltip title="刷新全部节点">
            <a-button shape="circle" :loading="connectionsLoading" aria-label="刷新全部节点" @click="refreshAll">
              <template #icon><ReloadOutlined /></template>
            </a-button>
          </a-tooltip>
          <a-button class="header-action-button" @click="managementDrawerOpen = true">
            <template #icon><SettingOutlined /></template>
            管理节点
          </a-button>
          <a-button class="header-action-button" type="primary" @click="openCreateModal">
            <template #icon><PlusOutlined /></template>
            新建连接
          </a-button>
        </div>
      </header>

      <!-- 已选择节点后的批量指挥台。 -->
      <section v-if="selectedIds.length" class="batch-console glass-panel" aria-label="批量指挥台">
        <div class="console-heading">
          <div><span class="console-kicker">批量指挥</span><strong>已选择 {{ selectedIds.length }} 个节点</strong></div>
          <a-button type="text" size="small" @click="selectedIds = []">清空选择</a-button>
        </div>
        <div class="console-controls">
          <a-segmented v-model:value="batchCatalog.kind" :options="commandKinds" />
          <a-select
            v-if="batchCatalog.kind === 'one-long'"
            v-model:value="batchCatalog.oneLong"
            show-search
            allow-clear
            option-filter-prop="label"
            :options="batchOneLongOptions"
            :loading="batchCatalog.loading"
            :disabled="isCatalogBlocked(batchCatalog, selectedIds)"
            placeholder="选择共同的一条龙"
          />
          <a-select
            v-else
            v-model:value="batchCatalog.groups"
            mode="multiple"
            show-search
            allow-clear
            option-filter-prop="label"
            :max-tag-count="2"
            :options="batchGroupOptions"
            :loading="batchCatalog.loading"
            :disabled="isCatalogBlocked(batchCatalog, selectedIds)"
            placeholder="选择共同的配置组"
          />
          <a-button
            type="primary"
            :loading="batchActionLoading"
            :disabled="!canRunCatalog(batchCatalog, selectedIds) || Boolean(actionLoading)"
            @click="confirmCatalogAction('batch')"
          >
            <template #icon><PlayCircleOutlined /></template>
            下发到 {{ batchExecutableIds.length }} 个兼容节点
          </a-button>
        </div>
        <div v-if="batchCompatibility" class="batch-compatibility" role="status">
          <span class="batch-compatibility__summary">
            可执行 {{ batchCompatibility.compatibleCount }} 个，跳过 {{ batchCompatibility.incompatibleCount }} 个
          </span>
          <span v-if="batchCompatibility.incompatibleCount" class="batch-compatibility__hint">
            跳过：{{ batchCompatibility.entries.filter(item => !item.compatible).map(item => item.name).join('、') }}
          </span>
        </div>
        <div v-if="batchCatalog.errors.length" class="console-errors">
          <WarningOutlined />
          目录读取失败：{{ batchCatalog.errors.map(item => item.name).join('、') }}，可执行节点仍可继续下发
        </div>
      </section>

      <main class="team-main">
        <a-spin :spinning="connectionsLoading && connections.length === 0">
          <a-empty
            v-if="!connectionsLoading && connections.length === 0"
            class="empty-state glass-panel"
            description="还没有 ABGI 节点"
          >
            <a-button type="primary" @click="openCreateModal"><template #icon><PlusOutlined /></template>创建第一个连接</a-button>
          </a-empty>

          <section v-else class="monitor-workspace">
            <div class="node-toolbar glass-panel" aria-label="节点筛选工具栏">
              <a-input
                v-model:value="nodeQuery"
                allow-clear
                class="node-toolbar__search"
                placeholder="搜索节点名称、系统名称或地址"
                aria-label="搜索节点"
              >
                <template #prefix><SearchOutlined /></template>
              </a-input>
              <a-select
                v-model:value="nodeStatusFilter"
                class="node-toolbar__select"
                :options="nodeStatusOptions"
                aria-label="筛选节点状态"
              />
              <a-select
                v-model:value="nodeSortKey"
                class="node-toolbar__select"
                :options="nodeSortOptions"
                aria-label="节点排序方式"
              />
              <div class="node-toolbar__selection">
                <span>显示 {{ displayConnections.length }} / {{ connections.length }}</span>
                <a-button type="text" size="small" :disabled="!selectableDisplayIds.length" @click="selectDisplayNodes">
                  全选当前
                </a-button>
                <a-button type="text" size="small" :disabled="!onlineIds.length" @click="selectOnlineNodes">
                  全选在线
                </a-button>
                <a-button type="text" size="small" :disabled="!selectedIds.length" @click="selectedIds = []">
                  清空
                </a-button>
              </div>
            </div>

            <a-empty v-if="displayConnections.length === 0" class="filtered-empty glass-panel" description="没有匹配的节点" />
            <section v-else class="monitor-grid" :class="{ 'has-focus': Boolean(focusedId) }" aria-label="ABGI 节点监控矩阵">
            <div
              v-for="connection in displayConnections"
              :key="connection.id"
              class="matrix-cell"
              :class="{ 'is-focused': connection.id === focusedId }"
            >
              <AbgiMonitorCard
                :ref="instance => setCardInstance(connection.id, instance)"
                :connection="connection"
                :monitor="monitorStates[connection.id] || emptyMonitor"
                :focused="connection.id === focusedId"
                :selected="selectedIds.includes(connection.id)"
                :fullscreen="connection.id === fullscreenId"
                :testing="testingIds.includes(connection.id)"
                :enabled-loading="enabledLoadingIds.includes(connection.id)"
                :progress-percent="monitorProgressPercent(monitorStates[connection.id]?.runtime)"
                :progress-label="monitorProgressLabel(monitorStates[connection.id]?.runtime)"
                :screenshot-interval-ms="SCREENSHOT_REFRESH_INTERVAL_MS"
                :media-mode="monitorStates[connection.id]?.mediaMode || 'screenshot'"
                :action-result="lastActionById[connection.id] || null"
                @focus="focusConnection(connection.id)"
                @toggle-selected="toggleBatchConnection"
                @toggle-enabled="toggleConnectionEnabled"
                @fullscreen="toggleNodeFullscreen"
                @collapse="collapseFocus"
                @refresh="refreshNodeFromCard"
                @test="testConnection"
                @edit="openEditModal"
                @delete="confirmDeleteConnection"
                @media-mode-change="value => setNodeMediaMode(connection.id, value)"
                @media-loaded="handleScreenMediaLoaded"
                @media-error="handleScreenMediaError"
              >
                <!-- 每张卡片始终显示统一入口，操作目标固定为该卡片的节点。 -->
                <template #actions>
                  <NodeActionControl
                    :connection="connection"
                    :fullscreen="connection.id === fullscreenId"
                    :busy="isNodeBusy(connection.id)"
                    @busy="value => setNodeActionBusy(connection.id, value)"
                    @result="handleNodeActionResult"
                  />
                </template>
                <template #expanded>
                  <div class="focused-details">
                    <section class="node-hotkeys" aria-label="快捷键遥控">
                      <div class="hotkey-heading">
                        <div>
                          <span class="console-kicker">快捷键遥控</span>
                          <strong>{{ hotkeyStatusText }}</strong>
                        </div>
                        <a-tooltip title="刷新快捷键">
                          <a-button
                            type="text"
                            size="small"
                            shape="circle"
                            :loading="hotkeyState.loading"
                            :disabled="connection.enabled === false"
                            aria-label="刷新快捷键"
                            @click="loadHotKeys(connection.id)"
                          >
                            <template #icon><ReloadOutlined /></template>
                          </a-button>
                        </a-tooltip>
                      </div>
                      <div v-if="connection.enabled === false" class="hotkey-state">节点已停用，无法使用快捷键</div>
                      <a-alert
                        v-else-if="hotkeyState.error"
                        class="hotkey-alert"
                        type="warning"
                        show-icon
                        :message="hotkeyState.error"
                      />
                      <div v-else-if="hotkeyState.loading" class="hotkey-state">正在读取节点快捷键…</div>
                      <div v-else-if="!hotkeyState.system.length && !hotkeyState.custom.length" class="hotkey-state">该节点暂无可用快捷键</div>
                      <template v-else>
                        <div v-if="hotkeyState.system.length" class="hotkey-group">
                          <span class="hotkey-group-title">BGI 系统快捷键</span>
                          <div class="hotkey-grid">
                            <button
                              v-for="item in hotkeyState.system"
                              :key="`system-${item.name}`"
                              type="button"
                              class="hotkey-button"
                              :disabled="Boolean(hotkeyPressing)"
                              :title="`${item.name} · ${item.key}`"
                              @click="pressFocusedHotKey(item)"
                            >
                              <span>{{ item.name }}</span>
                              <strong>{{ item.key }}</strong>
                            </button>
                          </div>
                        </div>
                        <div v-if="hotkeyState.custom.length" class="hotkey-group">
                          <span class="hotkey-group-title">自定义快捷键</span>
                          <div class="hotkey-grid">
                            <button
                              v-for="item in hotkeyState.custom"
                              :key="`custom-${item.id}`"
                              type="button"
                              class="hotkey-button is-custom"
                              :disabled="Boolean(hotkeyPressing)"
                              :title="`${item.name} · ${item.key}`"
                              @click="pressFocusedHotKey(item)"
                            >
                              <span>{{ item.name }}</span>
                              <strong>{{ item.key }}</strong>
                            </button>
                          </div>
                        </div>
                      </template>
                      <div v-if="hotkeyPressing" class="hotkey-state is-pressing" role="status">正在向 {{ focusedConnectionName }} 发送“{{ hotkeyPressing }}”…</div>
                    </section>
                  </div>
                </template>
              </AbgiMonitorCard>
            </div>
            </section>
          </section>
        </a-spin>

        <section v-if="actionResults.length" class="action-results glass-panel" aria-live="polite">
          <div class="results-heading">
            <div>
              <span class="console-kicker">最近一次下发</span>
              <strong>成功 {{ actionSummary.success }} · 失败 {{ actionSummary.failed }} · 未知 {{ actionSummary.unknown }} · 忙碌 {{ actionSummary.busy }}</strong>
            </div>
            <div class="results-heading__actions">
              <a-button
                v-if="retryableActionResults.length"
                type="primary"
                ghost
                size="small"
                :loading="retryLoading"
                @click="retryActionResults"
              >
                重试异常节点（{{ retryableActionResults.length }}）
              </a-button>
              <a-button type="text" size="small" @click="clearActionResults">清除结果</a-button>
            </div>
          </div>
          <div class="result-list">
            <div v-for="result in actionResults" :key="result.connectionId" class="result-row">
              <strong>{{ result.displayName }}</strong>
              <span class="result-state" :class="`is-${result.status}`">{{ resultStatusMeta(result.status).label }}</span>
              <span class="result-message">{{ result.message || result.error || result.code || '-' }}</span>
              <a-button
                v-if="isRetryableResult(result)"
                type="link"
                size="small"
                :disabled="isNodeBusy(result.connectionId)"
                @click="retryActionResult(result)"
              >
                重试
              </a-button>
            </div>
          </div>
        </section>
      </main>

      <a-drawer v-model:open="managementDrawerOpen" title="ABGI 节点管理" placement="right" width="min(92vw, 430px)">
        <div class="drawer-toolbar"><span>{{ connections.length }} 个连接</span><a-button type="primary" size="small" @click="openCreateModal"><template #icon><PlusOutlined /></template>新建</a-button></div>
        <ConnectionList
          :connections="connections"
          :current-id="focusedId"
                :selected-ids="selectedIds"
                :testing-ids="testingIds"
                :enabled-loading-ids="enabledLoadingIds"
                :loading="connectionsLoading"
          @select="selectConnectionFromDrawer"
                @toggle="toggleBatchConnection"
                @toggle-enabled="toggleConnectionEnabled"
                @test="testConnection"
          @edit="openEditModal"
          @delete="confirmDeleteConnection"
        />
      </a-drawer>

      <a-modal
        v-model:open="connectionModal.open"
        :title="connectionModal.id ? '编辑连接' : '新建连接'"
        :confirm-loading="connectionModal.saving"
        ok-text="保存"
        cancel-text="取消"
        @ok="saveConnection"
      >
        <a-form layout="vertical" class="connection-form">
          <a-form-item label="节点名称" required :validate-status="formErrors.displayName ? 'error' : ''" :help="formErrors.displayName"> <!-- 标记节点名称必填并展示校验错误 -->
            <a-input v-model:value="connectionModal.displayName" placeholder="请输入 1–128 个字符的自定义名称" /> <!-- 由名称校验器按 Unicode 码点限制长度以支持表情字符 -->
          </a-form-item> <!-- 结束自定义节点名称表单项 -->
          <a-form-item
            :label="connectionModal.id ? 'ABGI 地址（当前地址已隐藏）' : 'ABGI 地址'"
            :validate-status="formErrors.address ? 'error' : ''"
            :help="formErrors.address"
          >
            <a-input
              v-model:value="connectionModal.address"
              autocomplete="url"
              :placeholder="connectionModal.id ? '输入新的 ABGI 地址' : 'http://192.168.1.10:8083'"
            ><template #prefix><LinkOutlined /></template></a-input>
          </a-form-item>
          <a-form-item label="API Key" :validate-status="formErrors.apiKey ? 'error' : ''" :help="formErrors.apiKey">
            <a-input-password
              v-model:value="connectionModal.apiKey"
              :placeholder="connectionModal.id ? '留空保持原密钥' : '12-256 位，须包含字母和数字'"
              autocomplete="new-password"
            ><template #prefix><KeyOutlined /></template></a-input-password>
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </a-config-provider>
</template>

<script setup>
import { computed, markRaw, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { useRouter } from 'vue-router'
import { Moon, Sun } from '@lucide/vue'
import {
  ArrowLeftOutlined,
  ClusterOutlined,
  KeyOutlined,
  LinkOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
  SettingOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'
import AbgiMonitorCard from '@/components/abgi-team/AbgiMonitorCard.vue'
// 统一卡片内一条龙、配置组及节点快捷操作。
import NodeActionControl from '@/components/abgi-team/NodeActionControl.vue'
import ConnectionList from '@/components/abgi-team/ConnectionList.vue'
import { abgiTeamLogWebSocketURL, abgiTeamScreenStreamURL, abgiTeamScreenSessionURL, apiMethods } from '@/utils/api'
import { createTeamScreenSession } from '@/utils/abgiTeamScreenSession.mjs' // 用页面会话通知后端停止所有旧图流。
import {
  appendBoundedTeamLog,
  buildMonitorRefreshQueue,
  eligibleTeamLogIds,
  intersectionCatalogs,
  isHotKeyRequestCurrent,
  collectRetryableActionResults,
  isTeamLogEventCurrent,
  monitorProgressLabel,
  monitorProgressPercent,
  normalizeMonitorStatus,
  normalizeTeamDisplayName, // 引入与服务端一致的节点名称首尾空白处理函数
  normalizeTeamHotKeyCatalog,
  summarizeCatalogCompatibility,
  summarizeActionResults,
  teamLogReconnectDelay,
  validateTeamDisplayName, // 引入自定义节点名称的统一校验函数
  validateTeamAddress,
  validateTeamApiKey
} from './abgiTeam.helpers.mjs'
// 复用望月字体资源，团酱主题样式只使用其中的字体和调色变量。
import './moongazer/palette.css'
// 团酱双主题的页面与门户弹层样式集中在独立文件，避免混入监控逻辑。
import '../assets/abgi-team-theme.css'

const router = useRouter()
// 主题选择独立于望月页面的明暗偏好，避免两个页面互相覆盖设置。
const TEAM_THEME_STORAGE_KEY = 'abgi.abgiteam.theme'
const readTeamTheme = () => {
  try {
    return localStorage.getItem(TEAM_THEME_STORAGE_KEY) === 'moongazer' ? 'moongazer' : 'default'
  } catch (_) {
    return 'default'
  }
}
const themeMode = ref(readTeamTheme())
const isMoongazerTheme = computed(() => themeMode.value === 'moongazer')
// Ant Design 组件的基础 token 随页面主题同步，门户弹层由 body class 继续覆盖。
const themeConfig = computed(() => ({
  token: isMoongazerTheme.value
    ? {
        colorPrimary: '#1668dc', colorInfo: '#1459bd', colorSuccess: '#187a4f',
        colorWarning: '#7d5a0f', colorError: '#c53732', borderRadius: 9,
        fontFamily: '"ABGI Moongazer Digits", "ABGI Moongazer Sarasa", "Microsoft YaHei UI", sans-serif'
      }
    : {
        colorPrimary: '#ff4f93', colorInfo: '#ff4f93', colorSuccess: '#15956a',
        colorWarning: '#c47a16', colorError: '#d14d5b', borderRadius: 8,
        fontFamily: "'Comic Sans MS', 'Microsoft YaHei', sans-serif"
      }
}))
// 将主题状态同步给挂载在 body 下的 Drawer、Modal、Select 和 Message。
const syncTeamThemeBodyClass = () => {
  document.body.classList.toggle('abgi-team-moongazer', isMoongazerTheme.value)
}
const toggleTheme = () => {
  themeMode.value = isMoongazerTheme.value ? 'default' : 'moongazer'
  try {
    localStorage.setItem(TEAM_THEME_STORAGE_KEY, themeMode.value)
  } catch (_) {
    // 浏览器禁用本地存储时保留当前会话的主题切换。
  }
  syncTeamThemeBodyClass()
}
syncTeamThemeBodyClass()

const connections = ref([])
const SCREENSHOT_REFRESH_INTERVAL_MS = 15000
const SCREENSHOT_STALE_AFTER_MS = SCREENSHOT_REFRESH_INTERVAL_MS * 2
const RUNTIME_REFRESH_INTERVAL_MS = 15000
const SCREEN_STREAM_RETRY_INTERVAL_MS = 3000 // 屏幕共享连接失败后保留用户选择并按短间隔重试。
const MEDIA_MODE_STORAGE_KEY = 'abgiTeamMediaModes' // 按节点保存团酱页面的画面来源选择。
const validMediaModes = new Set(['screenshot', 'screen'])
const readMediaModes = () => {
  try {
    const saved = JSON.parse(localStorage.getItem(MEDIA_MODE_STORAGE_KEY) || '{}')
    if (!saved || typeof saved !== 'object' || Array.isArray(saved)) return {}
    return Object.fromEntries(Object.entries(saved).filter(([, value]) => validMediaModes.has(value)))
  } catch (_) {
    return {}
  }
}
const connectionsLoading = ref(false)
const persistedMediaModes = reactive(readMediaModes())
const nodeQuery = ref('')
const nodeStatusFilter = ref('all')
const nodeSortKey = ref('name')
const testingIds = ref([])
const enabledLoadingIds = ref([])
const focusedId = ref('')
const fullscreenId = ref('')
const selectedIds = ref([])
const managementDrawerOpen = ref(false)
const pageVisible = ref(document.visibilityState === 'visible')
// 异步初始化和路由退出共用生命周期标记，卸载后的回调不能重新建立连接或定时器。
let componentDisposed = false
let componentDeactivated = false
let monitoringInitialized = false
const isMonitoringActive = () => !componentDisposed && !componentDeactivated && pageVisible.value
const visibleIds = ref([])
const logVisibleIds = ref([])
const actionLoading = ref('')
const actionResults = ref([])
const retryLoading = ref(false)
const lastActionById = reactive({})
// 使用节点集合记录单卡片和批量操作的忙碌状态，避免一个节点锁住整个页面。
const busyNodeIds = reactive(new Set())
const batchBusyIds = reactive(new Set())
const monitorStates = reactive({})
const cardElements = new Map()
const cardControllers = new Map() // 保存卡片实例，停止共享时同步替换图片源，并由后端会话回收上游。
const pendingCardRefUpdates = new Map() // 合并同一节点的引用变更，让迟到的登记和清理失效。
const hotkeyState = reactive({ targetKey: '', sequence: 0, loading: false, error: '', system: [], custom: [] })
const hotkeyPressing = ref('')
let hotkeyPressSequence = 0
let connectionsRefreshSequence = 0
let connectionsRefreshAbort = null
const logSockets = new Map()
const logReconnectTimers = new Map()
let logManagerStopped = false

const createLogState = () => ({
  status: 'offscreen', fileName: '', text: '', error: '', generation: 0, reconnectAttempt: 0
})
const emptyLogState = Object.freeze(createLogState())

const emptyMonitor = Object.freeze({
  runtime: null, runtimeLoading: false, runtimeError: '', screenshotUrl: '', screenshotLoading: false,
  screenshotError: '', screenshotStale: false, screenshotUpdatedAt: '',
  screenStreamUrl: '', screenStreamLoading: false, screenStreamError: '', screenStreamRetryAt: 0,
  screenRequest: null, // 当前图片所属会话和代次，停止命令不会影响其他节点或新图流。
  mediaMode: 'screenshot',
  log: emptyLogState
})
const createMonitorState = id => ({
  runtime: normalizeMonitorStatus({}), runtimeLoading: false, runtimeError: '', runtimeAbort: null, runtimeSequence: 0,
  screenshotUrl: '', screenshotLoading: false, screenshotError: '', screenshotStale: false,
  screenshotUpdatedAt: '', screenshotAbort: null, screenshotSequence: 0,
  screenStreamUrl: '', screenStreamLoading: false, screenStreamError: '', screenStreamRetryAt: 0,
  screenRequest: null,
  mediaMode: validMediaModes.has(persistedMediaModes[id]) ? persistedMediaModes[id] : 'screenshot',
  log: createLogState()
})
const ensureMonitorState = id => {
  if (!monitorStates[id]) monitorStates[id] = createMonitorState(id)
  return monitorStates[id]
}

const createCatalogState = () => reactive({
  kind: 'one-long', targetKey: '', sequence: 0, catalogs: [], errors: [], loading: false, oneLong: undefined, groups: []
})
const batchCatalog = createCatalogState()
const commandKinds = [{ label: '一条龙', value: 'one-long' }, { label: '配置组', value: 'script-groups' }]

const connectionModal = reactive({ open: false, id: '', displayName: '', address: '', apiKey: '', saving: false }) // 保存连接弹窗的自定义名称及连接参数
const formErrors = reactive({ displayName: '', address: '', apiKey: '' }) // 保存名称、地址和密钥各自的中文校验提示
const unwrap = value => value?.data ?? value
const errorText = (error, fallback = '操作失败') => error?.error || error?.message || error?.msg || fallback
const isCancelled = error => error?.cause?.code === 'ERR_CANCELED' || error?.code === 'ERR_CANCELED'
const normalizeConnection = item => ({
  ...item,
  enabled: item?.enabled !== false,
  connectionStatus: item?.connectionStatus || 'unknown',
  displayName: item?.displayName || item?.systemName || 'ABGI 节点' // 优先展示持久化的自定义名称并兼容旧节点的系统名称
})
const extractConnection = response => {
  const payload = unwrap(response)
  return payload?.connection || (payload?.id ? payload : null)
}

const nodeStatusOptions = [
  { label: '全部状态', value: 'all' },
  { label: '在线', value: 'online' },
  { label: '运行中', value: 'running' },
  { label: '异常', value: 'exception' },
  { label: '停用', value: 'disabled' },
  { label: '未检测', value: 'unknown' }
]
const nodeSortOptions = [
  { label: '按名称', value: 'name' },
  { label: '按状态', value: 'status' },
  { label: '按最近检测', value: 'checked' }
]
// 统一计算节点状态，筛选和监控刷新使用同一套状态语义。
const nodeStatusKey = connection => {
  if (connection?.enabled === false) return 'disabled'
  if (['offline', 'auth_failed'].includes(connection?.connectionStatus) || monitorStates[connection?.id]?.runtimeError) return 'exception'
  if (monitorStates[connection?.id]?.runtime?.running === true) return 'running'
  if (connection?.connectionStatus === 'online') return 'online'
  return 'unknown'
}
const displayConnections = computed(() => {
  const query = nodeQuery.value.trim().toLocaleLowerCase('zh-CN')
  const statusRank = { online: 0, running: 1, unknown: 2, exception: 3, disabled: 4 }
  return connections.value
    .filter(connection => {
      if (!query) return true
      return [connection.displayName, connection.systemName, connection.address]
        .filter(Boolean)
        .join(' ')
        .toLocaleLowerCase('zh-CN')
        .includes(query)
    })
    .filter(connection => nodeStatusFilter.value === 'all' || nodeStatusKey(connection) === nodeStatusFilter.value)
    .slice()
    .sort((left, right) => {
      if (nodeSortKey.value === 'status') {
        const difference = (statusRank[nodeStatusKey(left)] ?? 9) - (statusRank[nodeStatusKey(right)] ?? 9)
        if (difference) return difference
      }
      if (nodeSortKey.value === 'checked') {
        const difference = new Date(right.lastCheckedAt || 0).getTime() - new Date(left.lastCheckedAt || 0).getTime()
        if (difference) return difference
      }
      return String(left.displayName || left.systemName || '').localeCompare(
        String(right.displayName || right.systemName || ''), 'zh-Hans-CN'
      )
    })
})
const selectableDisplayIds = computed(() => displayConnections.value
  .filter(connection => connection.enabled !== false)
  .map(connection => connection.id)
  .filter(Boolean))
const onlineIds = computed(() => connections.value
  .filter(connection => connection.enabled !== false && connection.connectionStatus === 'online')
  .map(connection => connection.id)
  .filter(Boolean))

const onlineCount = computed(() => connections.value.filter(item => item.enabled !== false && item.connectionStatus === 'online').length)
const runningCount = computed(() => connections.value.filter(item => item.enabled !== false && monitorStates[item.id]?.runtime?.running === true).length)
const exceptionCount = computed(() => connections.value.filter(item => (
  item.enabled !== false && (['offline', 'auth_failed'].includes(item.connectionStatus) || Boolean(monitorStates[item.id]?.runtimeError))
)).length)
const actionSummary = computed(() => summarizeActionResults(actionResults.value))
const focusedConnectionName = computed(() => connections.value.find(item => item.id === focusedId.value)?.displayName || focusedId.value || '节点')
const batchActionLoading = computed(() => actionLoading.value.startsWith('batch-'))
const retryableActionResults = computed(() => collectRetryableActionResults(actionResults.value))
const hotkeyStatusText = computed(() => {
  if (!isConnectionEnabled(focusedId.value)) return '节点已停用'
  if (hotkeyState.loading) return '正在加载'
  if (hotkeyState.error) return '读取失败'
  const total = hotkeyState.system.length + hotkeyState.custom.length
  return total ? `已配置 ${total} 个` : '暂无可用快捷键'
})
const catalogNames = (state, field) => intersectionCatalogs(state.catalogs, field)
const batchOneLongOptions = computed(() => catalogNames(batchCatalog, 'oneLongs').map(name => ({ label: name, value: name })))
const batchGroupOptions = computed(() => catalogNames(batchCatalog, 'scriptGroups').map(name => ({ label: name, value: name })))
const batchCompatibility = computed(() => {
  const ids = [...new Set(selectedIds.value.filter(Boolean))]
  const requestedNames = batchCatalog.kind === 'one-long' ? [batchCatalog.oneLong] : batchCatalog.groups
  if (!ids.length || !requestedNames.filter(Boolean).length || batchCatalog.loading) return null
  const knownIds = new Set(batchCatalog.catalogs.map(item => item.id))
  const catalogEntries = [
    ...batchCatalog.catalogs,
    ...batchCatalog.errors
      .filter(item => !knownIds.has(item.id))
      .map(item => ({ id: item.id, name: item.name }))
  ]
  const summary = summarizeCatalogCompatibility(
    catalogEntries,
    batchCatalog.kind === 'one-long' ? 'oneLongs' : 'scriptGroups',
    requestedNames
  )
  return { ...summary, total: ids.length }
})
const batchExecutableIds = computed(() => batchCompatibility.value?.compatibleIds || [])
const resultStatusMeta = status => ({
  success: { label: '成功' }, failed: { label: '失败' }, unknown: { label: '结果未知' }, busy: { label: '节点忙碌' }
}[status] || { label: '失败' })

const replaceConnection = connection => {
  if (!connection?.id) return
  const normalized = normalizeConnection(connection)
  const index = connections.value.findIndex(item => item.id === normalized.id)
  if (index >= 0) connections.value.splice(index, 1, normalized)
  else connections.value.push(normalized)
  ensureMonitorState(normalized.id)
}
const releaseObjectURL = state => {
  if (state?.screenshotUrl) URL.revokeObjectURL(state.screenshotUrl)
  if (state) state.screenshotUrl = ''
}
// 同时撤销后端图流和本地图片源，避免仅移除 img 后浏览器仍保留连接。
const stopNodeScreenStream = id => {
  const state = monitorStates[id]
  if (!state) return
  const request = state.screenRequest
  state.screenRequest = null // 先撤销本地代次，控制连接失败回调重复清理时保持幂等。
  screenSession.stopStream(id, request) // 让后端主动关上游，原生 img 即使残留也不能继续占连接。
  if (state.screenStreamUrl) cardControllers.get(id)?.stopMediaStream?.() // 只中止共享图片，不能在巡检中清空截图节点。
  state.screenStreamUrl = ''
  state.screenStreamLoading = false
  state.screenStreamRetryAt = 0
}
const preloadImageURL = url => new Promise((resolve, reject) => {
  const image = new Image()
  image.onload = () => resolve()
  image.onerror = () => reject(new Error('桌面截图解码失败'))
  image.src = url
})
// 仅取消截图请求，切换到屏幕共享时不影响运行状态和日志连接。
const cancelScreenshotRequest = id => {
  const state = monitorStates[id]
  if (!state) return
  state.screenshotSequence += 1
  state.screenshotAbort?.abort()
  state.screenshotAbort = null
  state.screenshotLoading = false
}
// 保存单个节点的画面来源，并只重启该节点的截图或屏幕共享请求。
const setNodeMediaMode = (id, value) => {
  const state = ensureMonitorState(id)
  const mode = validMediaModes.has(value) ? value : 'screenshot'
  if (state.mediaMode === mode) return
  state.mediaMode = mode
  persistedMediaModes[id] = mode
  try {
    localStorage.setItem(MEDIA_MODE_STORAGE_KEY, JSON.stringify(persistedMediaModes)) // 节点 ID 作为键，互不影响其他节点。
  } catch (_) {
    // 浏览器禁用本地存储时仍保留当前页面内的选择。
  }
  screenshotQueued.delete(id) // 清除旧模式留下的排队标记，允许新模式重新排队。
  cancelScreenshotRequest(id)
  stopNodeScreenStream(id)
  state.screenStreamError = ''
  if (mode === 'screen') {
    releaseObjectURL(state) // 屏幕共享模式不再保留截图对象，减少浏览器内存占用。
    ensureNodeScreenStream(id)
  } else {
    enqueueScreenshot(id) // 切回截图后立即补充该节点的最新截图。
  }
}
const cancelNodeRequests = id => {
  const state = monitorStates[id]
  if (!state) return
  state.runtimeSequence += 1
  state.runtimeAbort?.abort()
  state.runtimeAbort = null
  state.runtimeLoading = false
  cancelScreenshotRequest(id)
  stopNodeScreenStream(id) // 离屏、隐藏或删除节点时同时释放屏幕共享连接。
}
const releaseMonitorState = id => {
  const state = monitorStates[id]
  if (!state) return
  disconnectNodeLog(id, 'offscreen')
  cancelNodeRequests(id)
  releaseObjectURL(state)
  delete monitorStates[id]
  delete lastActionById[id]
  cardControllers.delete(id)
}
const syncMonitorStates = list => {
  const ids = new Set(list.map(item => item.id))
  list.forEach(item => ensureMonitorState(item.id))
  Object.keys(monitorStates).forEach(id => { if (!ids.has(id)) releaseMonitorState(id) })
  visibleIds.value = visibleIds.value.filter(id => ids.has(id))
  logVisibleIds.value = logVisibleIds.value.filter(id => ids.has(id))
  selectedIds.value = selectedIds.value.filter(id => ids.has(id) && list.some(item => item.id === id && item.enabled !== false))
  if (focusedId.value && !ids.has(focusedId.value)) focusedId.value = ''
}

const refreshConnections = async () => {
  if (componentDisposed) return
  const sequence = ++connectionsRefreshSequence
  connectionsRefreshAbort?.abort()
  const controller = markRaw(new AbortController())
  connectionsRefreshAbort = controller
  connectionsLoading.value = true
  try {
    const response = await apiMethods.getAbgiTeamConnections({ signal: controller.signal })
    if (componentDisposed || sequence !== connectionsRefreshSequence) return
    const payload = unwrap(response)
    const list = (Array.isArray(payload) ? payload : payload?.connections || []).map(normalizeConnection)
    connections.value = list
    syncMonitorStates(list)
    // 首屏可视区域由 IntersectionObserver 决定，避免节点很多时初始化全量监控请求。
    await nextTick()
    if (componentDisposed || sequence !== connectionsRefreshSequence) return
    observeAllCards()
    syncTeamLogConnections()
  } catch (error) {
    if (sequence === connectionsRefreshSequence && !isCancelled(error)) message.error(errorText(error, '读取团酱连接失败'))
  } finally {
    if (sequence === connectionsRefreshSequence) {
      connectionsRefreshAbort = null
      connectionsLoading.value = false
    }
  }
}

const testConnection = async (id, quiet = false) => {
  if (testingIds.value.includes(id)) return
  testingIds.value = [...testingIds.value, id]
  try {
    const response = await apiMethods.testAbgiTeamConnection(id)
    const connection = extractConnection(response)
    if (connection) replaceConnection(connection)
    if (!quiet) message.success('连接成功')
  } catch (error) {
    const connection = extractConnection(error)
    if (connection) replaceConnection(connection)
    if (!quiet) message.error(errorText(error, '连接检测失败'))
  } finally {
    testingIds.value = testingIds.value.filter(item => item !== id)
  }
}
const isConnectionEnabled = id => {
  const connection = connections.value.find(item => item.id === id)
  return Boolean(connection && connection.enabled !== false)
}

const eligibleLogIdSet = () => new Set(eligibleTeamLogIds({
  connections: connections.value,
  visibleIds: logVisibleIds.value,
  pageVisible: isMonitoringActive()
}))

const clearLogReconnectTimer = id => {
  const timer = logReconnectTimers.get(id)
  if (timer) clearTimeout(timer)
  logReconnectTimers.delete(id)
}

const closeLogSocket = id => {
  const socket = logSockets.get(id)
  if (!socket) return
  logSockets.delete(id)
  socket.onopen = null
  socket.onmessage = null
  socket.onerror = null
  socket.onclose = null
  try { socket.close(1000, 'log stream no longer needed') } catch (_) {}
}

const disconnectNodeLog = (id, status = 'offscreen') => {
  const state = monitorStates[id]
  clearLogReconnectTimer(id)
  closeLogSocket(id)
  if (!state?.log) return
  state.log.generation += 1
  state.log.status = status
  state.log.error = ''
  state.log.reconnectAttempt = 0
}

const scheduleNodeLogReconnect = id => {
  const state = monitorStates[id]
  if (logManagerStopped || !state?.log || !eligibleLogIdSet().has(id) || logReconnectTimers.has(id)) return
  const delay = teamLogReconnectDelay(state.log.reconnectAttempt)
  state.log.reconnectAttempt += 1
  state.log.status = 'reconnecting'
  const timer = setTimeout(() => {
    logReconnectTimers.delete(id)
    if (eligibleLogIdSet().has(id)) connectNodeLog(id)
  }, delay)
  logReconnectTimers.set(id, timer)
}

const connectNodeLog = (id, resetRetry = false) => {
  const state = monitorStates[id]
  if (logManagerStopped || !state?.log || !eligibleLogIdSet().has(id)) return
  clearLogReconnectTimer(id)
  closeLogSocket(id)
  if (resetRetry) state.log.reconnectAttempt = 0
  const generation = state.log.generation + 1
  state.log.generation = generation
  state.log.status = state.log.reconnectAttempt ? 'reconnecting' : 'connecting'
  state.log.error = ''

  let socket
  try {
    socket = markRaw(new WebSocket(abgiTeamLogWebSocketURL(id)))
  } catch (error) {
    if (!isTeamLogEventCurrent(state.log, generation)) return
    state.log.error = error?.message || '浏览器无法创建实时日志连接'
    scheduleNodeLogReconnect(id)
    return
  }
  logSockets.set(id, socket)

  socket.onmessage = event => {
    if (!isTeamLogEventCurrent(state.log, generation) || logSockets.get(id) !== socket) return
    let payload
    try {
      payload = JSON.parse(String(event.data || ''))
    } catch (_) {
      state.log.error = '实时日志响应格式无效'
      state.log.status = 'error'
      socket.close(1002, 'invalid log message')
      return
    }
    if (payload?.type === 'ready') {
      const nextFileName = String(payload.fileName || '')
      if (state.log.fileName && nextFileName && state.log.fileName !== nextFileName) state.log.text = ''
      state.log.fileName = nextFileName
      state.log.status = 'live'
      state.log.error = ''
      state.log.reconnectAttempt = 0
      return
    }
    if (payload?.type === 'line') {
      state.log.text = appendBoundedTeamLog(state.log.text, payload.text)
      state.log.status = 'live'
      state.log.error = ''
      return
    }
    if (payload?.type === 'error') {
      state.log.status = 'error'
      state.log.error = String(payload.message || '实时日志连接失败')
    }
  }
  socket.onerror = () => {
    if (!isTeamLogEventCurrent(state.log, generation) || logSockets.get(id) !== socket) return
    if (!state.log.error) state.log.error = '实时日志连接失败'
    state.log.status = 'error'
  }
  socket.onclose = () => {
    if (!isTeamLogEventCurrent(state.log, generation) || logSockets.get(id) !== socket) return
    logSockets.delete(id)
    scheduleNodeLogReconnect(id)
  }
}

const syncTeamLogConnections = () => {
  const eligible = eligibleLogIdSet()
  connections.value.forEach(connection => {
    const id = connection.id
    const state = monitorStates[id]
    if (!state?.log) return
    if (eligible.has(id)) {
      if (!logSockets.has(id) && !logReconnectTimers.has(id)) connectNodeLog(id)
      return
    }
    const status = connection.enabled === false ? 'disabled' : (pageVisible.value ? 'offscreen' : 'hidden')
    if (logSockets.has(id) || logReconnectTimers.has(id)) disconnectNodeLog(id, status)
    else state.log.status = status
  })
}

const restartNodeLog = id => {
  if (eligibleLogIdSet().has(id)) connectNodeLog(id, true)
}

const toggleConnectionEnabled = async (id, enabled) => {
  if (enabledLoadingIds.value.includes(id)) return
  const connection = connections.value.find(item => item.id === id)
  if (!connection) return
  const nextEnabled = Boolean(enabled)
  enabledLoadingIds.value = [...enabledLoadingIds.value, id]
  try {
    const response = await apiMethods.setAbgiTeamConnectionEnabled(id, nextEnabled)
    const updated = extractConnection(response)
    if (updated) replaceConnection(updated)
    else connection.enabled = nextEnabled
    if (!nextEnabled) {
      const state = monitorStates[id]
      cancelNodeRequests(id)
      releaseObjectURL(state)
      if (state) {
        state.runtime = normalizeMonitorStatus({})
        state.runtimeError = ''
        state.screenshotError = '节点已停用'
        state.screenshotStale = false
        state.screenshotUpdatedAt = ''
      }
      selectedIds.value = selectedIds.value.filter(item => item !== id)
      disconnectNodeLog(id, 'disabled')
      if (focusedId.value === id) {
        resetHotKeyState()
      }
      message.success('节点已停用')
    } else {
      if (focusedId.value === id) {
        loadHotKeys(id)
      }
      refreshNode(id)
      syncTeamLogConnections()
      message.success('节点已启用')
    }
  } catch (error) {
    message.error(errorText(error, nextEnabled ? '启用节点失败' : '停用节点失败'))
  } finally {
    enabledLoadingIds.value = enabledLoadingIds.value.filter(item => item !== id)
  }
}
const updateRuntimeConnectionStatus = (id, status, checkedAt = '') => {
  const connection = connections.value.find(item => item.id === id)
  if (!connection) return
  connection.connectionStatus = status
  if (checkedAt) connection.lastCheckedAt = checkedAt
}
const runtimeErrorConnectionStatus = error => {
  if (Number(error?.statusCode) === 424) return 'auth_failed'
  if ([502, 504].includes(Number(error?.statusCode))) return 'offline'
  return ''
}

const refreshRuntime = async id => {
  if (!isMonitoringActive() || !isConnectionEnabled(id)) return
  const state = ensureMonitorState(id)
  if (state.runtimeLoading) return
  const sequence = ++state.runtimeSequence
  const controller = markRaw(new AbortController())
  state.runtimeAbort = controller
  state.runtimeLoading = true
  try {
    const response = await apiMethods.getAbgiTeamStatus(id, { signal: controller.signal })
    if (sequence !== state.runtimeSequence) return
    state.runtime = normalizeMonitorStatus(unwrap(response))
    state.runtimeError = ''
    updateRuntimeConnectionStatus(id, 'online', state.runtime.sampledAt)
  } catch (error) {
    if (sequence === state.runtimeSequence && !isCancelled(error)) {
      state.runtimeError = errorText(error, '运行状态读取失败')
      const status = runtimeErrorConnectionStatus(error)
      if (status) updateRuntimeConnectionStatus(id, status, new Date().toISOString())
    }
  } finally {
    if (sequence === state.runtimeSequence) {
      state.runtimeAbort = null
      state.runtimeLoading = false
    }
  }
}

const screenshotQueue = []
const screenshotQueued = new Set()
const MAX_SCREENSHOT_CONCURRENCY = 4
let activeScreenshotRequests = 0
const shouldRefreshScreenshot = id => {
  const state = monitorStates[id]
  return state?.mediaMode === 'screenshot' && isMonitoringActive() && isConnectionEnabled(id)
    && cardElements.has(id) && displayConnections.value.some(item => item.id === id)
}

// 屏幕共享只为当前可视或聚焦节点建立直接图片流，避免隐藏节点长期占用网络和采集资源。
const shouldStreamScreen = id => {
  const state = monitorStates[id]
  return state?.mediaMode === 'screen' && isMonitoringActive() && isConnectionEnabled(id)
    && cardElements.has(id) && displayConnections.value.some(item => item.id === id) && (
    visibleIds.value.includes(id) || fullscreenId.value === id
  )
}

// 为节点生成与 screen.vue 相同的原生 MJPEG 地址，不在团酱中重新编码画面。
const ensureNodeScreenStream = id => {
  const state = monitorStates[id]
  if (!shouldStreamScreen(id)) {
    stopNodeScreenStream(id)
    return
  }
  if (state.screenStreamUrl) return
  if (state.screenStreamRetryAt && state.screenStreamRetryAt > Date.now()) return
  screenSession.start()
  const request = screenSession.nextRequest()
  if (!request) return // 等待后端确认页面会话，再开启原生屏幕共享。
  state.screenRequest = request
  state.screenStreamUrl = abgiTeamScreenStreamURL(id, 'balanced', request)
  state.screenStreamLoading = true
  state.screenStreamError = ''
  state.screenStreamRetryAt = 0
}

// 统一同步可视节点的屏幕共享连接，筛选、滚动和模式切换都会调用此函数。
const syncScreenStreams = () => {
  Object.keys(monitorStates).forEach(id => ensureNodeScreenStream(id))
  if (!Object.keys(monitorStates).some(shouldStreamScreen)) screenSession.stop() // 全部离屏或切回截图时也关闭页面控制连接。
}

// 控制连接断开时立即失效图源；恢复成功再由当前可视节点重新创建，旧页面不会恢复。
const screenSession = createTeamScreenSession({
  createURL: abgiTeamScreenSessionURL,
  onReady: () => {
    if (isMonitoringActive()) syncScreenStreams()
    else screenSession.stop()
  },
  onStopped: () => Object.keys(monitorStates).forEach(stopNodeScreenStream)
})

// 首帧加载后清除连接提示，但不改变用户选择的屏幕共享模式。
const handleScreenMediaLoaded = (id, url) => {
  const state = monitorStates[id]
  if (isMonitoringActive() && state?.screenStreamUrl && state.screenStreamUrl === url) {
    state.screenStreamLoading = false
  }
}

// 屏幕共享断开时显示错误并等待重试，不自动切回截图，避免悄悄改变用户选择。
const handleScreenMediaError = (id, url) => {
  const state = monitorStates[id]
  if (!isMonitoringActive() || !state?.screenStreamUrl || state.screenStreamUrl !== url) return
  stopNodeScreenStream(id)
  state.screenStreamError = '屏幕共享连接失败，正在重试'
  state.screenStreamRetryAt = Date.now() + SCREEN_STREAM_RETRY_INTERVAL_MS
}
const pumpScreenshotQueue = () => {
  while (activeScreenshotRequests < MAX_SCREENSHOT_CONCURRENCY && screenshotQueue.length > 0) {
    const id = screenshotQueue.shift()
    screenshotQueued.delete(id)
    if (!shouldRefreshScreenshot(id) || monitorStates[id]?.screenshotLoading) continue
    activeScreenshotRequests += 1
    loadScreenshot(id).finally(() => {
      activeScreenshotRequests -= 1
      pumpScreenshotQueue()
    })
  }
}
const enqueueScreenshot = id => {
  if (!shouldRefreshScreenshot(id) || screenshotQueued.has(id) || monitorStates[id]?.screenshotLoading) return
  screenshotQueued.add(id)
  screenshotQueue.push(id)
  pumpScreenshotQueue()
}
const loadScreenshot = async id => {
  const state = ensureMonitorState(id)
  const sequence = ++state.screenshotSequence
  const controller = markRaw(new AbortController())
  state.screenshotAbort = controller
  state.screenshotLoading = true
  try {
    const blob = await apiMethods.getAbgiTeamScreenshot(id, { signal: controller.signal })
    if (sequence !== state.screenshotSequence || !connections.value.some(item => item.id === id)) return
    const nextURL = URL.createObjectURL(blob)
    try {
      await preloadImageURL(nextURL)
    } catch (error) {
      URL.revokeObjectURL(nextURL)
      throw error
    }
    if (sequence !== state.screenshotSequence || !connections.value.some(item => item.id === id)) {
      URL.revokeObjectURL(nextURL)
      return
    }
    const previousURL = state.screenshotUrl
    state.screenshotUrl = nextURL
    state.screenshotUpdatedAt = new Date().toISOString()
    state.screenshotError = ''
    state.screenshotStale = false
    if (previousURL) requestAnimationFrame(() => URL.revokeObjectURL(previousURL))
  } catch (error) {
    if (sequence === state.screenshotSequence && !isCancelled(error)) {
      state.screenshotError = errorText(error, '桌面截图读取失败')
      state.screenshotStale = Boolean(state.screenshotUrl)
    }
  } finally {
    if (sequence === state.screenshotSequence) {
      state.screenshotAbort = null
      state.screenshotLoading = false
    }
  }
}
const refreshNode = id => {
  if (!isConnectionEnabled(id)) return
  refreshRuntime(id)
  if (monitorStates[id]?.mediaMode === 'screen') ensureNodeScreenStream(id)
  else enqueueScreenshot(id)
}
const refreshNodeFromCard = id => {
  refreshNode(id)
  restartNodeLog(id)
}
const markStaleScreenshots = () => {
  const staleBefore = Date.now() - SCREENSHOT_STALE_AFTER_MS
  Object.values(monitorStates).forEach(state => {
    if (state.screenshotUrl && new Date(state.screenshotUpdatedAt).getTime() < staleBefore) state.screenshotStale = true
  })
}
const monitorRefreshQueue = pendingIds => buildMonitorRefreshQueue({
  connectionIds: displayConnections.value.filter(item => item.enabled !== false).map(item => item.id),
  visibleIds: visibleIds.value,
  focusedId: isConnectionEnabled(focusedId.value) ? focusedId.value : '',
  pendingIds
})
const runScreenshotCycle = () => {
  if (!isMonitoringActive()) return
  markStaleScreenshots()
  const pendingIds = Object.entries(monitorStates).filter(([, state]) => state.screenshotLoading).map(([id]) => id)
  monitorRefreshQueue(pendingIds).forEach(enqueueScreenshot)
}
// 定期重试断开的屏幕共享，正常连接不会重复替换图片地址。
const runScreenStreamCycle = () => {
  if (!isMonitoringActive()) return
  syncScreenStreams()
}
const runRuntimeCycle = () => {
  if (!isMonitoringActive()) return
  const pendingIds = Object.entries(monitorStates).filter(([, state]) => state.runtimeLoading).map(([id]) => id)
  monitorRefreshQueue(pendingIds).forEach(refreshRuntime)
}
const runMonitorCycle = () => {
  runScreenStreamCycle()
  runScreenshotCycle()
  runRuntimeCycle()
}

let cardObserver = null
// 函数 ref 在渲染过程中同步执行，只登记普通 Map，不能读写响应式监控状态。
const setCardInstance = (id, instance) => {
  if (componentDisposed) return
  // 同一实例反复渲染时不重复排队，也不重复观察其根元素。
  if (instance && cardControllers.get(id) === instance
    && (cardElements.has(id) || pendingCardRefUpdates.has(id))) return
  if (!instance && !cardControllers.has(id) && !cardElements.has(id)) return
  if (instance) cardControllers.set(id, instance)
  else cardControllers.delete(id)

  const update = {} // 非响应式标记覆盖此前任务，防止快速移除、重建时误清理新卡片。
  pendingCardRefUpdates.set(id, update)
  nextTick(() => {
    if (componentDisposed || pendingCardRefUpdates.get(id) !== update) return
    pendingCardRefUpdates.delete(id)
    const previous = cardElements.get(id)
    if (instance) {
      if (cardControllers.get(id) !== instance) return
      // 子组件的 DOM ref 在渲染后赋值；尚未就绪不代表卸载，不能触发断流和状态更新。
      const element = instance.rootElement
      if (!element || previous === element) return
      if (previous) cardObserver?.unobserve(previous)
      element.dataset.connectionId = id
      cardElements.set(id, element)
      if (isMonitoringActive()) cardObserver?.observe(element)
      return
    }

    // 只有收到空实例才清理，并在渲染结束后更新状态，避免递归更新把页面卡死。
    if (previous) cardObserver?.unobserve(previous)
    cardElements.delete(id)
    stopNodeScreenStream(id)
    cancelScreenshotRequest(id)
    disconnectNodeLog(id, 'offscreen')
    visibleIds.value = visibleIds.value.filter(value => value !== id)
    logVisibleIds.value = logVisibleIds.value.filter(value => value !== id)
  })
}
const observeAllCards = () => {
  if (isMonitoringActive()) cardElements.forEach(element => cardObserver?.observe(element))
}
const focusConnection = id => {
  if (connections.value.some(item => item.id === id)) focusedId.value = id
}
const collapseFocus = async () => {
  if (fullscreenId.value) await exitFullscreen()
  focusedId.value = ''
}
const toggleBatchConnection = (id, checked) => {
  if (!isConnectionEnabled(id)) return
  selectedIds.value = checked ? [...new Set([...selectedIds.value, id])] : selectedIds.value.filter(item => item !== id)
}
// 批量选择工具只作用于当前可见筛选结果，避免隐藏节点被意外下发。
const selectDisplayNodes = () => {
  selectedIds.value = [...new Set([...selectedIds.value, ...selectableDisplayIds.value])]
}
const selectOnlineNodes = () => {
  selectedIds.value = [...new Set([...selectedIds.value, ...onlineIds.value])]
}
const currentFullscreenElement = () => document.fullscreenElement || document.webkitFullscreenElement
const exitFullscreen = async () => {
  const exit = document.exitFullscreen || document.webkitExitFullscreen
  if (exit && currentFullscreenElement()) await exit.call(document)
}
const toggleNodeFullscreen = async id => {
  try {
    if (fullscreenId.value === id && currentFullscreenElement()) {
      await exitFullscreen()
      return
    }
    focusedId.value = id
    await nextTick()
    const element = cardElements.get(id)
    const request = element?.requestFullscreen || element?.webkitRequestFullscreen
    if (!request) throw new Error('fullscreen unavailable')
    await request.call(element)
  } catch (_) {
    message.error('浏览器无法切换全屏')
  }
}
const handleFullscreenChange = () => {
  const element = currentFullscreenElement()
  fullscreenId.value = [...cardElements.entries()].find(([, card]) => card === element)?.[0] || ''
  syncScreenStreams() // 全屏切换后立即同步当前屏幕共享连接。
}

const loadCatalogState = async (state, ids) => {
  const normalizedIds = [...new Set(ids.filter(Boolean))].filter(isConnectionEnabled)
  const targetKey = normalizedIds.join('|')
  const sequence = ++state.sequence
  Object.assign(state, { targetKey, catalogs: [], errors: [], oneLong: undefined, groups: [] })
  if (!normalizedIds.length) {
    state.loading = false
    return
  }
  state.loading = true
  const targets = normalizedIds.map(id => connections.value.find(item => item.id === id)).filter(Boolean)
  const settled = await Promise.allSettled(targets.map(async connection => {
    const response = await apiMethods.getAbgiTeamCatalog(connection.id)
    const payload = unwrap(response)
    return {
      id: connection.id, name: connection.displayName,
      oneLongs: Array.isArray(payload?.oneLongs) ? payload.oneLongs : [],
      scriptGroups: Array.isArray(payload?.scriptGroups) ? payload.scriptGroups : []
    }
  }))
  if (sequence !== state.sequence || state.targetKey !== targetKey) return
  state.catalogs = settled.filter(item => item.status === 'fulfilled').map(item => item.value)
  state.errors = settled.flatMap((item, index) => item.status === 'rejected'
    ? [{ id: targets[index]?.id, name: targets[index]?.displayName || '未知节点', error: errorText(item.reason, '目录读取失败') }]
    : [])
  state.loading = false
}
const isCatalogBlocked = (state, ids) => (
  state.loading || !state.catalogs.length || !ids.filter(Boolean).length || state.targetKey !== ids.filter(Boolean).join('|')
)
const canRunCatalog = (state, ids) => {
  if (isCatalogBlocked(state, ids)) return false
  if (state !== batchCatalog) return state.kind === 'one-long' ? Boolean(state.oneLong) : state.groups.length > 0
  return batchExecutableIds.value.length > 0
}
const targetNames = ids => ids.map(id => connections.value.find(item => item.id === id)?.displayName || id).join('、')

const resetHotKeyState = (targetKey = '') => {
  hotkeyState.sequence += 1
  Object.assign(hotkeyState, { targetKey, loading: false, error: '', system: [], custom: [] })
  hotkeyPressSequence += 1
  hotkeyPressing.value = ''
}

const loadHotKeys = async (id = focusedId.value) => {
  const targetKey = String(id || '')
  if (!targetKey || !isConnectionEnabled(targetKey)) {
    resetHotKeyState(targetKey)
    return
  }
  const sequence = hotkeyState.sequence + 1
  Object.assign(hotkeyState, { targetKey, sequence, loading: true, error: '', system: [], custom: [] })
  try {
    const response = await apiMethods.getAbgiTeamHotKeys(targetKey)
    if (!isHotKeyRequestCurrent(hotkeyState, targetKey, sequence)) return
    const payload = unwrap(response)
    const catalog = normalizeTeamHotKeyCatalog(payload)
    Object.assign(hotkeyState, { loading: false, system: catalog.system, custom: catalog.custom })
  } catch (error) {
    if (!isHotKeyRequestCurrent(hotkeyState, targetKey, sequence)) return
    Object.assign(hotkeyState, { loading: false, error: errorText(error, '读取节点快捷键失败'), system: [], custom: [] })
  }
}

const pressFocusedHotKey = async item => {
  const id = focusedId.value
  const key = String(item?.key || '').trim()
  if (!id || hotkeyState.targetKey !== id || !isConnectionEnabled(id) || !key || hotkeyPressing.value) return
  const name = String(item?.name || key).trim() || key
  const requestSequence = ++hotkeyPressSequence
  hotkeyPressing.value = name
  try {
    await apiMethods.pressAbgiTeamHotKey(id, key)
    if (requestSequence === hotkeyPressSequence) message.success(`${focusedConnectionName.value}：已按下“${name}”`)
  } catch (error) {
    if (requestSequence === hotkeyPressSequence) message.error(`${focusedConnectionName.value}：按键“${name}”失败：${errorText(error, '发送失败')}`)
  } finally {
    if (requestSequence === hotkeyPressSequence) hotkeyPressing.value = ''
  }
}
// 卡片提交锁带节点编号，旧卡片释放时不会清除其他节点的操作状态。
const setNodeActionBusy = (id, busy) => {
  if (!id) return
  if (busy) busyNodeIds.add(id)
  else busyNodeIds.delete(id)
}
const setBatchNodesBusy = (ids, busy) => {
  ids.filter(Boolean).forEach(id => {
    if (busy) batchBusyIds.add(id)
    else batchBusyIds.delete(id)
  })
}
const isNodeBusy = id => busyNodeIds.has(id) || batchBusyIds.has(id)
// 单卡片和批量操作共用逐节点结果面板及监控刷新。
const handleNodeActionResult = resultPayload => {
  actionResults.value = normalizeActionResults(resultPayload?.response || resultPayload, resultPayload?.retry)
  actionResults.value.forEach(result => { lastActionById[result.connectionId] = result })
  const summary = summarizeActionResults(actionResults.value)
  if (!actionResults.value.length) message.error('节点未返回执行结果，请检查节点状态')
  else if (summary.failed || summary.unknown || summary.busy) message.warning('下发完成，请查看节点执行结果')
  else message.success('节点已执行操作')
  runMonitorCycle()
}

const normalizeActionResults = (response, retry) => {
  const payload = unwrap(response)
  return (Array.isArray(payload?.results) ? payload.results : []).map(result => ({
    ...result,
    displayName: result.displayName || connections.value.find(item => item.id === result.connectionId)?.displayName || result.connectionId,
    // 保存动作快照，重试时继续使用目标节点自己的配置名称和动作类型。
    retry: retry ? { ...retry, connectionIds: [result.connectionId] } : null
  }))
}
const runCatalogAction = async (scope, ids, state) => {
  const targetIds = [...new Set(ids)].filter(isConnectionEnabled)
  if (!targetIds.length || targetIds.some(isNodeBusy)) return
  actionLoading.value = `${scope}-${state.kind}`
  setBatchNodesBusy(targetIds, true)
  const retry = {
    kind: state.kind,
    name: state.oneLong,
    groups: [...state.groups],
    connectionIds: targetIds
  }
  try {
    const response = state.kind === 'one-long'
      ? await apiMethods.startAbgiTeamOneLong(targetIds, state.oneLong)
      : await apiMethods.startAbgiTeamScriptGroups(targetIds, state.groups)
    actionResults.value = normalizeActionResults(response, retry)
    actionResults.value.forEach(result => { lastActionById[result.connectionId] = result })
    const summary = summarizeActionResults(actionResults.value)
    if (summary.failed || summary.unknown || summary.busy) message.warning('下发完成，部分节点需要处理')
    else message.success('全部节点启动成功')
    runMonitorCycle()
  } catch (error) {
    // 批量请求整体失败时也保留逐节点的重试入口，避免错误只显示在提示框中。
    actionResults.value = normalizeActionResults({
      data: {
        results: targetIds.map(connectionId => ({
          connectionId,
          status: 'failed',
          code: error?.code || 'ACTION_REQUEST_FAILED',
          message: errorText(error, '远程启动失败')
        }))
      }
    }, retry)
    actionResults.value.forEach(result => { lastActionById[result.connectionId] = result })
    message.error(errorText(error, '远程启动失败'))
  } finally {
    setBatchNodesBusy(targetIds, false)
    actionLoading.value = ''
  }
}
// 页面批量入口仍保留原有一条龙/配置组行为，单节点操作由所属卡片处理。
const confirmCatalogAction = scope => {
  const state = { ...batchCatalog, groups: [...batchCatalog.groups] }
  const ids = [...batchExecutableIds.value]
  const skippedIds = selectedIds.value.filter(id => !ids.includes(id))
  if (actionLoading.value || !canRunCatalog(batchCatalog, selectedIds.value)) return
  const commandName = state.kind === 'one-long' ? state.oneLong : state.groups.join('、')
  Modal.confirm({
    title: `启动「${commandName}」？`, content: `可执行节点：${targetNames(ids)}${skippedIds.length ? `。将跳过 ${targetNames(skippedIds)}` : ''}`,
    okText: '启动', cancelText: '取消', onOk: () => {
      // 批量确认期间若有卡片开始操作或目标已停用，拒绝交叉提交。
      if (actionLoading.value || ids.some(id => !isConnectionEnabled(id) || isNodeBusy(id))) { message.warning('节点忙碌或已停用，请重新确认'); return }
      return runCatalogAction(scope, ids, state)
    }
  })
}
const retryActionResult = result => retryActionResults([result])
const retryActionResults = async (results = retryableActionResults.value) => {
  const retryable = collectRetryableActionResults(results)
  const first = retryable.find(result => result.retry)
  if (!first?.retry) {
    message.warning('当前结果缺少可重试的动作参数，请重新下发')
    return
  }
  const ids = retryable.map(result => result.connectionId).filter(isConnectionEnabled)
  if (!ids.length || ids.some(isNodeBusy)) {
    message.warning('没有可重试的启用节点，或目标节点正在执行其他操作')
    return
  }
  retryLoading.value = true
  actionLoading.value = 'retry'
  setBatchNodesBusy(ids, true)
  const retry = { ...first.retry, connectionIds: ids }
  try {
    let response
    if (retry.kind === 'one-long') response = await apiMethods.startAbgiTeamOneLong(ids, retry.name)
    else if (['script-groups', 'script-groups-multiple'].includes(retry.kind)) response = await apiMethods.startAbgiTeamScriptGroups(ids, retry.groups)
    else response = await apiMethods.runAbgiTeamQuickAction(ids, retry.kind, retry.kind === 'script' ? retry.name : '')
    actionResults.value = normalizeActionResults(response, retry)
    actionResults.value.forEach(result => { lastActionById[result.connectionId] = result })
    const summary = summarizeActionResults(actionResults.value)
    if (summary.failed || summary.unknown || summary.busy) message.warning('重试完成，请查看节点执行结果')
    else message.success('重试成功')
    runMonitorCycle()
  } catch (error) {
    // 重试请求本身失败时继续保留失败状态，用户可以再次重试同一批节点。
    actionResults.value = normalizeActionResults({
      data: {
        results: ids.map(connectionId => ({
          connectionId,
          status: 'failed',
          code: error?.code || 'ACTION_REQUEST_FAILED',
          message: errorText(error, '重试失败')
        }))
      }
    }, retry)
    actionResults.value.forEach(result => { lastActionById[result.connectionId] = result })
    message.error(errorText(error, '重试失败'))
  } finally {
    setBatchNodesBusy(ids, false)
    actionLoading.value = ''
    retryLoading.value = false
  }
}
const isRetryableResult = result => Boolean(result?.retry && ['failed', 'unknown', 'busy'].includes(result.status))
const clearActionResults = () => {
  actionResults.value = []
  Object.keys(lastActionById).forEach(id => { delete lastActionById[id] })
}

const resetConnectionModal = () => {
  Object.assign(connectionModal, { id: '', displayName: '', address: '', apiKey: '', saving: false }) // 每次打开弹窗前重置名称和连接参数
  Object.assign(formErrors, { displayName: '', address: '', apiKey: '' }) // 清除上次保存产生的各项校验提示
}
const openCreateModal = () => {
  resetConnectionModal()
  managementDrawerOpen.value = false
  connectionModal.open = true
}
const openEditModal = connection => {
  resetConnectionModal()
  connectionModal.id = connection.id
  connectionModal.displayName = connection.displayName || '' // 编辑时回填当前节点名称供用户修改
  connectionModal.address = connection.address
  connectionModal.open = true
}
const validateConnectionForm = () => {
  formErrors.displayName = validateTeamDisplayName(connectionModal.displayName) // 校验必填名称的码点长度及控制字符
  formErrors.address = validateTeamAddress(connectionModal.address)
  formErrors.apiKey = validateTeamApiKey(connectionModal.apiKey, !connectionModal.id)
  return !formErrors.displayName && !formErrors.address && !formErrors.apiKey // 仅在名称、地址和密钥全部有效时允许保存
}
const saveConnection = async () => {
  if (!validateConnectionForm()) return
  connectionModal.saving = true
  try {
    const payload = { displayName: normalizeTeamDisplayName(connectionModal.displayName), address: connectionModal.address.trim(), apiKey: connectionModal.apiKey.trim() } // 按服务端相同的 Unicode 空白规则规范名称并提交连接参数
    const response = connectionModal.id
      ? await apiMethods.updateAbgiTeamConnection(connectionModal.id, payload)
      : await apiMethods.createAbgiTeamConnection(payload)
    const connection = extractConnection(response)
    if (connection) {
      replaceConnection(connection)
      focusedId.value = connection.id
    }
    connectionModal.open = false
    message.success('连接已保存')
    await refreshConnections()
    if (connection?.id) {
      refreshNode(connection.id)
      restartNodeLog(connection.id)
    }
  } catch (error) {
    message.error(errorText(error, '保存连接失败'))
  } finally {
    connectionModal.saving = false
  }
}
const confirmDeleteConnection = connection => {
  Modal.confirm({
    title: `删除「${connection.displayName}」？`, content: '删除后需要重新添加此节点连接。', okText: '删除', okType: 'danger', cancelText: '取消',
    onOk: async () => {
      try {
        if (connection.id === fullscreenId.value) await exitFullscreen()
        await apiMethods.deleteAbgiTeamConnection(connection.id)
        releaseMonitorState(connection.id)
        message.success('连接已删除')
        await refreshConnections()
      } catch (error) {
        message.error(errorText(error, '删除连接失败'))
        return Promise.reject(error)
      }
    }
  })
}
const selectConnectionFromDrawer = id => {
  focusedId.value = id
  managementDrawerOpen.value = false
  nextTick(() => cardElements.get(id)?.scrollIntoView({ behavior: 'smooth', block: 'center' }))
}
const refreshAll = async () => {
  await refreshConnections()
  runMonitorCycle()
}
let screenshotTimer = null
let screenStreamTimer = null
let runtimeTimer = null
// 页面不可见、缓存停用或离开路由时先禁止新请求，再同步取消现有连接和全部轮询。
const suspendMonitoring = () => {
  pageVisible.value = false
  logManagerStopped = true
  screenSession.stop() // 页面停止观看时关控制连接，后端同步取消本页面的全部远端图流。
  clearInterval(screenshotTimer)
  clearInterval(screenStreamTimer)
  clearInterval(runtimeTimer)
  screenshotTimer = null
  screenStreamTimer = null
  runtimeTimer = null
  cardObserver?.disconnect()
  screenshotQueue.splice(0)
  screenshotQueued.clear()
  Object.keys(monitorStates).forEach(id => {
    cancelNodeRequests(id)
    disconnectNodeLog(id, 'hidden')
  })
}

// 恢复时只启动当前页面的一组轮询；未完成初始化或已经卸载的页面不能恢复。
const resumeMonitoring = () => {
  if (componentDisposed || componentDeactivated || document.visibilityState !== 'visible') return
  pageVisible.value = true
  logManagerStopped = false
  if (!monitoringInitialized) return
  observeAllCards()
  runMonitorCycle()
  syncTeamLogConnections()
  if (screenshotTimer === null) screenshotTimer = setInterval(runScreenshotCycle, SCREENSHOT_REFRESH_INTERVAL_MS)
  if (screenStreamTimer === null) screenStreamTimer = setInterval(runScreenStreamCycle, SCREEN_STREAM_RETRY_INTERVAL_MS)
  if (runtimeTimer === null) runtimeTimer = setInterval(runRuntimeCycle, RUNTIME_REFRESH_INTERVAL_MS)
}
const handleVisibilityChange = () => {
  if (document.visibilityState === 'visible') resumeMonitoring()
  else suspendMonitoring()
}
const handlePageHide = () => suspendMonitoring()
// 浏览器前进后退缓存恢复不会重新挂载组件，需要主动恢复可见页面的监控。
const handlePageShow = () => resumeMonitoring()
watch(focusedId, id => {
  resetHotKeyState(id || '')
  const targetIds = id && isConnectionEnabled(id) ? [id] : []
  if (targetIds.length) {
    refreshNode(id)
    loadHotKeys(id)
  }
})
watch(() => selectedIds.value.join('|'), () => loadCatalogState(batchCatalog, selectedIds.value))
watch([nodeQuery, nodeStatusFilter, nodeSortKey], async () => {
  // 筛选后立即断开被隐藏节点的日志订阅，避免隐藏卡片继续占用连接。
  const displayIds = new Set(displayConnections.value.map(item => item.id))
  visibleIds.value = visibleIds.value.filter(id => displayIds.has(id))
  logVisibleIds.value = logVisibleIds.value.filter(id => displayIds.has(id))
  syncScreenStreams() // 在 DOM 移除前关闭筛选隐藏的共享流，聚焦节点也不能例外。
  await nextTick()
  if (componentDisposed) return
  observeAllCards()
  syncScreenStreams() // 筛选结果变化后释放隐藏节点的屏幕共享连接。
  syncTeamLogConnections()
  runMonitorCycle()
})

onMounted(async () => {
  cardObserver = new IntersectionObserver(entries => {
    if (!isMonitoringActive()) return // 忽略隐藏或卸载前已排队的视口回调。
    const visible = new Set(visibleIds.value)
    const logVisible = new Set(logVisibleIds.value)
    const enteredIds = []
    entries.forEach(entry => {
      const id = entry.target.dataset.connectionId
      if (!id || cardElements.get(id) !== entry.target) return
      if (entry.isIntersecting) {
        visible.add(id)
        logVisible.add(id)
        enteredIds.push(id)
      } else {
        logVisible.delete(id)
        visible.delete(id)
        cancelNodeRequests(id) // 聚焦卡片离开可视区域同样暂停，避免保留过期的可视标记。
      }
    })
    visibleIds.value = [...visible]
    logVisibleIds.value = [...logVisible]
    enteredIds.forEach(refreshNode) // 先更新可视集合，再决定是否建立当前节点的共享流。
    syncScreenStreams() // 卡片进入或离开视口时同步屏幕共享连接。
    syncTeamLogConnections()
  }, { rootMargin: '180px 0px', threshold: 0.01 })
  document.addEventListener('visibilitychange', handleVisibilityChange)
  window.addEventListener('pagehide', handlePageHide)
  window.addEventListener('pageshow', handlePageShow)
  document.addEventListener('fullscreenchange', handleFullscreenChange)
  document.addEventListener('webkitfullscreenchange', handleFullscreenChange)
  await refreshConnections()
  if (componentDisposed) return // 请求尚未返回就离开路由时，不能复活旧页面的轮询和连接。
  monitoringInitialized = true
  resumeMonitoring()
})

// 兼容路由使用 KeepAlive 缓存的情况，停用与销毁采用相同的连接释放策略。
onDeactivated(() => {
  componentDeactivated = true
  // KeepAlive 切换到其他页面时移除门户弹层主题，重新激活时再恢复。
  document.body.classList.remove('abgi-team-moongazer')
  suspendMonitoring()
})
onActivated(() => {
  componentDeactivated = false
  syncTeamThemeBodyClass()
  resumeMonitoring()
})

onBeforeUnmount(() => {
  componentDisposed = true // 最先失效页面，异步响应和图片事件都不得再发起连接。
  // 页面销毁后清除 body class，避免主题泄漏到其他路由的弹层。
  document.body.classList.remove('abgi-team-moongazer')
  suspendMonitoring()
  connectionsRefreshSequence += 1
  connectionsRefreshAbort?.abort()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  window.removeEventListener('pagehide', handlePageHide)
  window.removeEventListener('pageshow', handlePageShow)
  document.removeEventListener('fullscreenchange', handleFullscreenChange)
  document.removeEventListener('webkitfullscreenchange', handleFullscreenChange)
  cardObserver?.disconnect()
  screenshotQueue.splice(0)
  screenshotQueued.clear()
  Object.keys(monitorStates).forEach(releaseMonitorState)
  cardElements.clear()
  cardControllers.clear()
  pendingCardRefUpdates.clear() // 卸载后排队的引用任务不得恢复观察或清理新页面。
  busyNodeIds.clear()
  batchBusyIds.clear()
  resetHotKeyState()
})
</script>

<style scoped>
.team-page {
  --pink: #ff3385;
  --pink-soft: #ff66a3;
  --pink-dark: #d81b60;
  min-height: 100vh;
  padding: 14px clamp(12px, 2vw, 28px) 40px;
  color: #4d2939;
  background-color: #ffecf5;
  background-image: radial-gradient(rgba(255, 160, 202, 0.72) 1.5px, transparent 1.5px);
  background-size: 20px 20px;
  font-family: 'Comic Sans MS', 'Microsoft YaHei', sans-serif;
}

.glass-panel {
  border: 1px solid rgba(255, 255, 255, 0.88);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.74);
  box-shadow: 0 10px 32px rgba(216, 27, 96, 0.15);
  backdrop-filter: blur(15px);
}

.team-header {
  position: sticky;
  top: 10px;
  z-index: 30;
  display: grid;
  min-height: 72px;
  grid-template-columns: minmax(220px, 1fr) auto minmax(280px, 1fr);
  align-items: center;
  gap: 18px;
  padding: 10px 14px;
  border-color: rgba(255, 153, 204, 0.5);
}

.team-brand,
.header-actions,
.cluster-stats,
.console-heading,
.results-heading,
.drawer-toolbar {
  display: flex;
  align-items: center;
}

.team-brand { min-width: 0; gap: 9px; }
.brand-mark {
  display: grid;
  width: 40px;
  height: 40px;
  flex: 0 0 40px;
  place-items: center;
  border-radius: 8px;
  background: linear-gradient(135deg, #ff8cba, #ff3385);
  box-shadow: 0 6px 16px rgba(255, 51, 133, 0.28);
  color: #fff;
  font-size: 21px;
}
.brand-copy { min-width: 0; }
.brand-kicker,
.console-kicker {
  display: block;
  color: var(--pink-soft);
  font-size: 9px;
  font-weight: 900;
  letter-spacing: 0;
}
.brand-copy h1 {
  margin: 1px 0 0;
  color: var(--pink-dark);
  font-size: 24px;
  line-height: 1;
  letter-spacing: 0;
}

.cluster-stats { justify-content: center; gap: 7px; }
.cluster-stat {
  display: grid;
  min-width: 58px;
  min-height: 43px;
  place-items: center;
  padding: 4px 9px;
  border: 1px solid rgba(255, 102, 163, 0.2);
  border-radius: 7px;
  background: rgba(255, 248, 251, 0.8);
}
.cluster-stat span { color: #936579; font-size: 9px; }
.cluster-stat strong { color: #674052; font-size: 17px; line-height: 1; }
.cluster-stat.is-online strong { color: #11845d; }
.cluster-stat.is-running strong { color: #2676b8; }
.cluster-stat.is-alert strong { color: #c23e4f; }
.header-actions { min-width: 0; justify-content: flex-end; gap: 7px; }

.quick-action-panel {
  /* 快捷操作面板与节点批量控制保持一致的玻璃卡片外观。 */
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 18px;
  margin-top: 12px;
  padding: 10px 14px;
  border-color: rgba(255, 102, 163, 0.48);
}
.quick-action-heading {
  /* 快捷操作标题区固定宽度，避免控件变化造成布局跳动。 */
  min-width: 94px;
}
.quick-action-heading strong {
  /* 使用主题深粉色突出快捷操作名称。 */
  display: block;
  color: var(--pink-dark);
  font-size: 13px;
}
.quick-action-controls {
  /* 自适应排列节点操作控件，脚本选择器隐藏时执行按钮仍紧邻下拉框。 */
  display: flex;
  flex-wrap: wrap;
  min-width: 0;
  gap: 8px;
}
.quick-action-select,
.quick-action-script-select {
  /* 下拉框按内容宽度排列，窄屏可换行而不挤出执行按钮。 */
  width: min(100%, 300px);
  min-width: 0;
}
.quick-action-button {
  /* 保持执行按钮的最小宽度，避免文字变化影响布局。 */
  min-width: 88px;
}

.batch-console {
  position: sticky;
  top: 94px;
  z-index: 25;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 18px;
  margin-top: 12px;
  padding: 10px 14px;
  border-color: rgba(255, 102, 163, 0.48);
}
.console-heading { min-width: 0; justify-content: space-between; gap: 14px; }
.console-heading > div,
.results-heading > div { min-width: 0; }
.console-heading strong,
.results-heading strong {
  display: block;
  overflow: hidden;
  color: var(--pink-dark);
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.console-controls {
  display: grid;
  min-width: 0;
  grid-template-columns: auto minmax(220px, 1fr) auto;
  gap: 8px;
}
.console-errors {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: 6px;
  color: #ad5f00;
  font-size: 11px;
}

.team-main { margin-top: 14px; }
.empty-state { min-height: 50vh; padding-top: 18vh; }
.monitor-workspace { display: grid; gap: 12px; }
.node-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 9px 12px;
  border-color: rgba(255, 153, 204, 0.48);
}
.node-toolbar__search { width: min(100%, 320px); }
.node-toolbar__select { min-width: 118px; }
.node-toolbar__selection {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 2px;
  margin-left: auto;
  color: #906b7b;
  font-size: 11px;
}
.node-toolbar__selection span { margin-right: 5px; }
.filtered-empty { padding: 56px 16px; }
.batch-compatibility {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  grid-column: 1 / -1;
  color: #6f4b5c;
  font-size: 11px;
}
.batch-compatibility__summary { color: #087549; font-weight: 800; }
.batch-compatibility__hint { color: #906b7b; }
.monitor-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
  align-items: start;
  gap: 12px;
}
.matrix-cell { min-width: 0; animation: card-in 220ms ease both; }
.matrix-cell.is-focused { grid-column: span 2; }

.focused-details { display: block; }
.node-console { min-width: 0; }
.node-console__controls {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
  margin-top: 10px;
}
.catalog-alert { margin-top: 8px; }
.node-hotkeys {
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid rgba(255, 102, 163, 0.16);
}
.hotkey-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.hotkey-heading strong {
  display: block;
  color: #6d4055;
  font-size: 12px;
}
.hotkey-group { margin-top: 9px; }
.hotkey-group-title {
  display: block;
  margin-bottom: 6px;
  color: #956078;
  font-size: 10px;
  font-weight: 800;
}
.hotkey-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 6px;
}
.hotkey-button {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 9px;
  border: 1px solid rgba(255, 102, 163, 0.22);
  border-radius: 6px;
  background: rgba(255, 250, 252, 0.82);
  color: #704359;
  cursor: pointer;
  text-align: left;
  transition: transform 0.08s ease, background 0.12s ease, box-shadow 0.12s ease;
}
.hotkey-button:hover:not(:disabled) {
  background: #fff;
  box-shadow: 0 4px 12px rgba(216, 27, 96, 0.12);
}
.hotkey-button:active:not(:disabled) { transform: translateY(1px); }
.hotkey-button:disabled { cursor: wait; opacity: 0.52; }
.hotkey-button > span {
  min-width: 0;
  overflow: hidden;
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hotkey-button > strong {
  flex: 0 0 auto;
  padding: 2px 5px;
  border-radius: 4px;
  background: rgba(255, 102, 163, 0.12);
  color: var(--pink-dark);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 10px;
}
.hotkey-button.is-custom { border-color: rgba(99, 102, 241, 0.2); }
.hotkey-button.is-custom > strong { background: rgba(99, 102, 241, 0.1); color: #5045a5; }
.hotkey-alert { margin-top: 8px; }
.hotkey-state {
  margin-top: 8px;
  color: #906b7b;
  font-size: 11px;
}
.hotkey-state.is-pressing { color: #b14570; }

.action-results { margin-top: 14px; padding: 12px 14px; }
.results-heading { justify-content: space-between; gap: 16px; }
.results-heading__actions { display: flex; align-items: center; gap: 6px; }
.result-list { display: grid; gap: 5px; margin-top: 10px; }
.result-row {
  display: grid;
  min-height: 34px;
  grid-template-columns: minmax(120px, 0.5fr) auto minmax(180px, 1.5fr) auto;
  align-items: center;
  gap: 9px;
  padding: 5px 8px;
  border: 1px solid rgba(255, 102, 163, 0.14);
  border-radius: 6px;
  background: rgba(255, 250, 252, 0.72);
  font-size: 11px;
}
.result-row > strong {
  overflow: hidden;
  color: #65364b;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.result-message {
  overflow: hidden;
  color: #805c6b;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.result-state { padding: 2px 6px; border-radius: 5px; font-weight: 800; }
.result-state.is-success { color: #087549; background: #dff8ea; }
.result-state.is-failed { color: #b8293a; background: #ffe3e7; }
.result-state.is-unknown { color: #9d5c04; background: #fff0cf; }
.result-state.is-busy { color: #6c4eb6; background: #eee8ff; }
.drawer-toolbar { justify-content: space-between; gap: 12px; margin-bottom: 12px; color: #895a6f; font-size: 12px; }
.connection-form { padding-top: 10px; }

@keyframes card-in {
  from { opacity: 0; transform: translateY(5px); }
  to { opacity: 1; transform: translateY(0); }
}

@media (min-width: 1600px) {
  .monitor-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}

@media (max-width: 1120px) {
  .team-header { grid-template-columns: 1fr auto; }
  .cluster-stats { grid-row: 2; grid-column: 1 / -1; justify-content: stretch; }
  .cluster-stat { flex: 1; }
  .batch-console { top: 126px; grid-template-columns: 1fr; gap: 8px; }
  /* 中等屏幕将快捷操作标题和控件改为上下布局。 */
  .quick-action-panel { grid-template-columns: 1fr; gap: 8px; }
  /* 节点目标名称可能较长，允许换行以保持控件可见。 */
  .quick-action-heading { overflow-wrap: anywhere; }
}

@media (max-width: 760px) {
  .team-page { padding: 8px 8px 28px; }
  .team-header { position: relative; top: auto; grid-template-columns: 1fr; gap: 9px; }
  .header-actions { justify-content: flex-start; flex-wrap: wrap; }
  .cluster-stats { grid-row: auto; grid-column: auto; }
  .batch-console { position: relative; top: auto; }
  /* 手机屏幕按顺序堆叠快捷操作控件，保证按钮仍可点击。 */
  .quick-action-panel { grid-template-columns: 1fr; }
  .quick-action-controls { flex-direction: column; }
  /* 手机上选择器占满宽度，确保长脚本昵称可读。 */
  .quick-action-select, .quick-action-script-select { width: 100%; }
  .quick-action-button { width: 100%; }
  .console-controls { grid-template-columns: 1fr; }
  .node-toolbar__selection { width: 100%; margin-left: 0; }
  .monitor-grid { grid-template-columns: 1fr; }
  .matrix-cell.is-focused { grid-column: auto; }
}

@media (max-width: 480px) {
  .cluster-stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 4px; }
  .cluster-stat { min-width: 0; padding-inline: 4px; }
  .header-action-button { flex: 1; }
  .node-console__controls { grid-template-columns: 1fr; }
  .result-row { grid-template-columns: minmax(0, 1fr) auto; }
  .result-message { grid-column: 1 / -1; }
  .result-row > .ant-btn { grid-column: 2; }
}

@media (prefers-reduced-motion: reduce) {
  .matrix-cell { animation: none; }
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.team-page.team-page) {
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
html[data-theme="dark"] .team-page.team-page {
  --pink: var(--abgi-accent);
  --pink-soft: var(--abgi-accent-text);
  --pink-dark: var(--abgi-accent-text);
  color: var(--abgi-text);
  background: var(--abgi-bg-gradient);
}
html[data-theme="dark"] .team-page.team-page :is(.glass-panel, .cluster-stat, .hotkey-button, .result-row) { border-color: var(--abgi-border); background: var(--abgi-surface); backdrop-filter: blur(20px) saturate(180%); -webkit-backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow); color: var(--abgi-text); }
html[data-theme="dark"] .team-page.team-page :is(.brand-copy h1, .console-heading strong, .results-heading strong, .quick-action-heading strong, .cluster-stat strong, .hotkey-heading strong, .result-row > strong, .hotkey-button > strong) { color: var(--abgi-text); }
html[data-theme="dark"] .team-page.team-page :is(.brand-kicker, .console-kicker, .cluster-stat span, .node-toolbar__selection, .batch-compatibility, .batch-compatibility__hint, .hotkey-group-title, .hotkey-state, .result-message, .drawer-toolbar) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .ant-drawer:has(.connection-list) .drawer-toolbar { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .team-page.team-page .node-hotkeys { border-color: var(--abgi-separator); }
html[data-theme="dark"] .team-page.team-page :is(.hotkey-button > strong, .hotkey-button.is-custom > strong) { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); }
html[data-theme="dark"] .team-page.team-page .hotkey-button:hover:not(:disabled) { background: var(--abgi-surface-hover); border-color: var(--abgi-accent-text); box-shadow: var(--abgi-shadow); }

/* 操作结果保留语义色，背景统一为深灰，避免成功或失败状态出现浅色块。 */
html[data-theme="dark"] .team-page.team-page .result-state { background: var(--abgi-surface-2); }
html[data-theme="dark"] .team-page.team-page :is(.result-state.is-success, .batch-compatibility__summary, .cluster-stat.is-online strong) { color: #30d158; }
html[data-theme="dark"] .team-page.team-page :is(.result-state.is-failed, .cluster-stat.is-alert strong) { color: #ff6961; }
html[data-theme="dark"] .team-page.team-page :is(.result-state.is-unknown, .console-errors) { color: #ff9f0a; background: var(--abgi-surface-2); }
html[data-theme="dark"] .team-page.team-page .result-state.is-busy { color: #bf8cff; }
html[data-theme="dark"] .team-page.team-page :is(.cluster-stat.is-running strong, .hotkey-state.is-pressing) { color: var(--abgi-accent-text); }

/* 页面控件覆盖Apple 主题的深色字段与按钮，交互状态保留边框提示。 */
html[data-theme="dark"] .team-page.team-page :is(.ant-input-affix-wrapper, .ant-select-selector) { background: var(--abgi-field); border-color: var(--abgi-field-border); color: var(--abgi-text); }
html[data-theme="dark"] .team-page.team-page .ant-btn-default { background: var(--abgi-surface-2); border-color: var(--abgi-border); color: var(--abgi-text); }
html[data-theme="dark"] .team-page.team-page :is(.ant-input, .ant-input-affix-wrapper input, .ant-select-selection-item) { color: var(--abgi-text); }
html[data-theme="dark"] .team-page.team-page .ant-input::placeholder,
html[data-theme="dark"] .team-page.team-page :is(.ant-select-selection-placeholder, .ant-select-arrow, .ant-input-prefix) { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .team-page.team-page .header-actions > .ant-btn:hover { color: var(--abgi-accent-text); background: var(--abgi-surface-hover); }
</style>
