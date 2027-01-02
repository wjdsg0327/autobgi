<template>
  <div class="elegant-bg">
    <div class="glass-card animate-fade-in">
      <div class="card-header">
        <div class="header-left">
          <button class="back-btn" type="button" title="返回首页" @click="goHome">
            <span aria-hidden="true">←</span>
            <span>返回首页</span>
          </button>
          <div class="sponsor-tag">
            <span class="heart pulse">❤</span>
<!--            <span>感谢 <strong class="name">思姐</strong> 赞助</span>-->
          </div>
        </div>
        <div class="version-chip">v{{ currentVersion }} ➔ v{{ latestVersion }}</div>
      </div>

      <div class="title-group">
        <h2 class="main-title">系统版本管理</h2>
        <p class="sub-title">保持程序与 BetterGI 为最新版以获得最佳体验（别怂，更新就完事了）</p>
      </div>

      <div class="module-block">
        <div class="module-header">
          <div class="mod-title">
            <span class="mod-icon pink-glow">🌸</span>
            <span class="mod-text">ABGI 在线更新</span>
          </div>
          <button class="circle-btn" @click="refresh" :disabled="checking || loading || restarting" title="刷新状态">
            <span class="icon-spin" :class="{ 'is-spinning': checking }">↻</span>
          </button>
        </div>

        <div class="version-display">
          <div class="v-card">
            <span class="v-label">当前版本</span>
            <span class="v-val" :title="currentVersion">{{ currentVersion }}</span>
          </div>
          <div class="v-arrow">
            <div class="arrow-line"></div>
            <span class="arrow-head">➔</span>
          </div>
          <div class="v-card highlight">
            <span class="v-label">最新版本</span>
            <span class="v-val" :title="latestVersion">{{ latestVersion }}</span>
          </div>
        </div>

        <div class="action-row">
          <!-- 正在更新、等待恢复或检测超时后只允许重新检测，避免重复下发更新。 -->
          <button class="btn-primary" @click="doUpdate" :disabled="!canStartAbgiUpdate">
            <span v-if="loading" class="btn-loader"></span>
            <span>{{ loading ? '更新中...' : (isDifferent ? '立即更新 (Update)' : '已是最新版') }}</span>
          </button>
          <!-- 更新过程中复用下载进度布局，未知总大小时保留已下载量。 -->
          <div v-if="loading && abgiProgress && !restarting" class="dl-progress-wrapper animate-slide-down">
            <div class="dl-track" role="progressbar" aria-label="ABGI 更新进度" :aria-valuenow="abgiPercent">
              <div class="dl-bar stripes abgi-bar" :style="{ width: abgiPercent + '%' }"></div>
            </div>
            <div class="dl-stage">
              <span class="dl-phase">{{ abgiPhaseLabels[abgiProgress.phase] || '更新中' }} · {{ abgiPercent }}%</span>
              <span v-if="abgiProgress.message" class="dl-info">{{ abgiProgress.message }}</span>
              <span v-if="abgiProgress.phase === 'downloading' || abgiProgress.current > 0 || abgiProgress.total > 0" class="dl-info">
                已下载 {{ formatAbgiSize(abgiProgress.current) }} / {{ abgiProgress.total > 0 ? formatAbgiSize(abgiProgress.total) : '未知大小' }}
                · {{ formatAbgiSize(abgiProgress.speed) }}/s
              </span>
            </div>
          </div>
          <div class="warning-text animate-slide-down" v-if="isDifferent && !loading && !restarting">
            <span class="warn-icon">⚠️</span> 更新成功后 ABGI 将自动重启并刷新页面
          </div>
          <!-- 中文注释：显示 ABGI 重启检测状态，避免用户误以为更新请求失败。 -->
          <div v-if="restarting" class="restart-status animate-slide-down">
            <!-- 中文注释：提示后端可能正在退出或启动，前端会持续检测服务。 -->
            <span class="restart-spinner icon-spin is-spinning">↻</span>
            <span>正在等待 ABGI 重新启动（{{ restartElapsed }} 秒）...</span>
          </div>
          <!-- 中文注释：轮询超时后提供手动重新检测入口。 -->
          <div v-if="restartTimedOut" class="restart-retry animate-slide-down">
            <!-- 中文注释：说明服务尚未恢复并引导用户再次检查。 -->
            <span>暂未检测到新版本服务，可能仍在启动中。</span>
            <!-- 中文注释：允许用户在不重复下载的情况下重新发起健康检查。 -->
            <button class="btn-outline retry-btn" @click="retryRestartCheck">重新检测</button>
          </div>
        </div>
      </div>

      <div class="elegant-divider"></div>

      <div class="module-block">
        <div class="module-header">
          <div class="mod-title">
            <span class="mod-icon blue-glow">🎀</span>
            <span class="mod-text">BGI 在线更新</span>
          </div>
          <div class="mod-actions">
            <button class="circle-btn" @click="openBgiHistory" :disabled="bgiControlsBusy" title="历史版本">🕰️</button>
            <button class="circle-btn" @click="openDisclaimer" title="免责声明">?</button>
            <button class="circle-btn" @click="refreshBgiRepositoryState" :disabled="bgiControlsBusy" title="刷新状态">
              <span class="icon-spin" :class="{ 'is-spinning': bgiRepositoryLoading || bgiVersionChecking }">↻</span>
            </button>
          </div>
        </div>

        <!-- 中文注释：更新仓库由服务端记忆，切换后只查询版本，安装仍由下方按钮触发。 -->
        <div class="repository-picker">
          <label class="repository-label" for="bgi-update-repository">更新仓库</label>
          <div class="repository-picker-row">
            <select id="bgi-update-repository" class="repository-select" :value="bgiSelectedRepositoryId" :disabled="bgiControlsBusy || !bgiRepositoriesReady" @change="switchBgiRepository($event.target.value)">
              <option v-if="!bgiRepositoriesReady" value="">{{ bgiRepositoryLoading ? '正在读取仓库...' : '仓库加载失败，请刷新' }}</option>
              <option v-for="repository in bgiRepositories" :key="repository.id" :value="repository.id">{{ repository.name }}{{ repository.builtIn ? '（内置）' : '' }}</option>
            </select>
            <button class="btn-outline repository-manage-btn" :disabled="bgiControlsBusy || !bgiRepositoriesReady" @click="openBgiRepositories">管理仓库</button>
          </div>
<!--          <p class="repository-address" :title="selectedBgiRepository?.url">{{ selectedBgiRepository?.url || '支持 CNB、GitHub 仓库地址' }}</p>-->
          <p class="repository-hint" role="status">{{ bgiRepositorySaving ? '正在保存仓库选择...' : '哪有退缩的道理！更新！' }}</p>
        </div>

        <div class="version-display">
          <div class="v-card">
            <span class="v-label">当前版本</span>
            <span class="v-val" :title="bgiCurrentVersion">{{ bgiCurrentVersion }}</span>
          </div>
          <div class="v-arrow">
            <div class="arrow-line"></div>
            <span class="arrow-head">➔</span>
          </div>
          <div class="v-card highlight">
            <span class="v-label">最新版本</span>
            <span class="v-val" :title="bgiLatestVersion">{{ bgiLatestVersion }}</span>
          </div>
        </div>

        <div class="action-row">
          <button class="btn-secondary" @click="downloadByUrl" :disabled="!bgiCanUpdate || bgiControlsBusy || !bgiRepositoriesReady" title="在线下载并覆盖当前 BGI">
            <div class="btn-bg-progress" v-if="downloading" :style="{ width: downloadPercent + '%' }"></div>
            <!-- 中文注释：更新进入备份、校验、覆盖等阶段时，按钮继续显示后端返回的阶段。 -->
            <span class="btn-content" v-if="downloading">{{ bgiDownloadButtonText }}</span>
            <span class="btn-content" v-else>{{ bgiVersionChecking ? '正在查询版本...' : (bgiLatestVersion === '获取失败' ? '版本获取失败，请刷新' : (bgiCanUpdate ? '在线更新 (Download)' : '无需更新')) }}</span>
          </button>

          <div v-if="downloading" class="dl-progress-wrapper animate-slide-down">
            <div class="dl-track">
              <div class="dl-bar stripes" :style="{ width: downloadPercent + '%' }"></div>
            </div>
            <!-- 中文注释：同时展示阶段和后端诊断信息，避免只看到“下载中”而误判流程卡住。 -->
            <div class="dl-stage">
              <span class="dl-phase">{{ bgiDownloadPhaseLabel }}</span>
              <span class="dl-info">{{ bgiDownloadProgressMessage }}</span>
            </div>
          </div>
        </div>
      </div>

      <div v-if="note" class="error-alert animate-pop-in">
        <span class="err-icon">!</span> {{ note }}
      </div>

      <!-- 中文注释：弹窗挂到 body，避免玻璃卡的动画 transform 限制遮罩范围和移动端可见区域。 -->
      <Teleport to="body">
      <div v-if="showBgiRepositories" class="modal-backdrop" @click.self="closeBgiRepositories">
        <div class="modal-panel repository-modal animate-pop-in" role="dialog" aria-modal="true" aria-labelledby="bgi-repositories-title">
          <div class="modal-header">
            <h3 id="bgi-repositories-title">管理 BGI 更新仓库</h3>
            <button class="close-btn" :disabled="bgiRepositorySaving" @click="closeBgiRepositories" aria-label="关闭仓库管理">✕</button>
          </div>
          <div class="modal-body">
            <div class="repository-list">
              <div v-for="repository in bgiRepositories" :key="repository.id" class="repository-item">
                <div class="repository-item-content">
                  <div class="repository-item-heading">
                    <strong>{{ repository.name }}</strong>
                    <span class="repository-badge">{{ repository.builtIn ? '内置' : '自定义' }}</span>
                    <span v-if="repository.id === bgiSelectedRepositoryId" class="repository-badge is-selected">当前选择</span>
                  </div>
                  <p class="repository-address">{{ repository.url }}</p>
                </div>
                <div v-if="!repository.builtIn" class="repository-item-actions">
                  <button type="button" :disabled="bgiControlsBusy" @click="editBgiRepository(repository)">编辑</button>
                  <button type="button" class="repository-delete" :disabled="bgiControlsBusy" @click="deleteBgiRepository(repository)">删除</button>
                </div>
              </div>
            </div>
            <!-- 中文注释：仅收集仓库名称和公开地址，仓库类型与下载信息由服务端校验。 -->
            <form class="repository-form" @submit.prevent="saveBgiRepository">
              <h4>{{ bgiEditingRepositoryId ? '编辑自定义仓库' : '添加自定义仓库' }}</h4>
              <label for="bgi-repository-name">仓库名称</label>
              <input id="bgi-repository-name" v-model="bgiRepositoryName" :disabled="bgiControlsBusy" maxlength="60" placeholder="例如：我的 BetterGI 仓库" required />
              <label for="bgi-repository-url">仓库地址</label>
              <input id="bgi-repository-url" v-model="bgiRepositoryUrl" :disabled="bgiControlsBusy" type="url" placeholder="https://github.com/作者/仓库" required />
              <p class="repository-hint">支持 CNB、GitHub 的 HTTPS 仓库首页、发布列表或 .git 地址，仓库需提供 BetterGI 完整 .7z 更新包。添加后会选中该仓库。</p>
              <p v-if="bgiRepositoryFormError" class="repository-form-error" role="alert">{{ bgiRepositoryFormError }}</p>
              <div class="repository-form-actions">
                <button v-if="bgiEditingRepositoryId" class="btn-outline" type="button" :disabled="bgiControlsBusy" @click="resetBgiRepositoryForm">取消编辑</button>
                <button class="btn-primary mini" type="submit" :disabled="bgiControlsBusy || !bgiRepositoryName.trim() || !bgiRepositoryUrl.trim()">{{ bgiRepositorySaving ? '保存中...' : (bgiEditingRepositoryId ? '保存修改' : '添加并选择') }}</button>
              </div>
            </form>
          </div>
          <div class="modal-footer">
            <button class="btn-outline" :disabled="bgiRepositorySaving" @click="closeBgiRepositories">关闭</button>
          </div>
        </div>
      </div>
      </Teleport>

      <div v-if="showBgiHistory" class="modal-backdrop" @click.self="closeBgiHistory">
        <div class="modal-panel animate-pop-in">
          <div class="modal-header">
            <h3>🕰️ BGI 历史版本</h3>
            <button class="close-btn" :disabled="bgiRollingBack" @click="closeBgiHistory">✕</button>
          </div>
          <div class="modal-body">
            <div v-if="bgiHistoryLoading" class="loading-state">
              <span class="icon-spin is-spinning">↻</span> 加载中...
            </div>
            <div v-else-if="bgiHistoryVersions.length === 0" class="empty-state">
              暂无历史版本
            </div>
            <div v-else class="radio-list">
              <label v-for="ver in bgiHistoryVersions" :key="ver" class="radio-item" :class="{'is-active': bgiSelectedVersion === ver}">
                <input type="radio" name="bgiHistoryVer" :value="ver" v-model="bgiSelectedVersion" :disabled="bgiRollingBack" />
                <span class="ver-text">{{ ver }}</span>
                <span class="check-circle"></span>
              </label>
            </div>
          </div>
          <div class="modal-footer">
            <button class="btn-outline" :disabled="bgiRollingBack" @click="closeBgiHistory">关闭</button>
            <button class="btn-primary mini" :disabled="!bgiSelectedVersion || bgiControlsBusy" @click="doBgiRollback">
              <span v-if="bgiRollingBack" class="btn-loader"></span>
              <span>{{ bgiRollingBack ? '回滚中...' : '确认回滚' }}</span>
            </button>
          </div>
        </div>
      </div>

      <div v-if="showDisclaimer" class="modal-backdrop" @click.self="closeDisclaimer">
        <div class="modal-panel animate-pop-in">
          <div class="modal-header">
            <h3>📝 免责声明</h3>
            <button class="close-btn" @click="closeDisclaimer">✕</button>
          </div>
          <div class="modal-body text-content">
            <div class="notice-box">
              <span class="notice-icon">💡</span>
              <p>请确保 BGI 的文件夹是默认名字：<strong>BetterGI</strong></p>
            </div>
            <p class="desc-text">本工具提供“BGI 在线更新”功能仅为方便用户获取更新，开发者和供应方不对因更新引起的任何直接或间接损失承担责任。</p>
            <p class="desc-text">更新前会备份当前 BetterGI 目录中的 <strong>User</strong>。安装新版本时跳过更新包中的 <strong>User</strong> 和 <strong>log</strong>，保留现有数据；其余新版本文件会直接覆盖到原目录，原目录中没有出现在新包里的旧文件也会保留。</p>
            <p class="path-text">📂 备份位置：备份文件保存在 ABGI 配置的历史备份目录中，具体位置由程序目录自动确定。</p>
          </div>
          <div class="modal-footer center">
            <button class="btn-primary full" @click="closeDisclaimer">我已知晓</button>
          </div>
        </div>
      </div>

    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { message } from 'ant-design-vue'
import { useRouter } from 'vue-router'
import { apiMethods } from '@/utils/api'
import { isRestartDisconnect, isRestartReady, RESTART_TIMEOUT_MS } from '@/utils/restart.helpers.mjs' // 统一实例与目标版本检测。

const router = useRouter()

// --- State Definitions ---
const currentVersion = ref('加载中...')
const latestVersion = ref('加载中...')
const loading = ref(false)
// 保留最近一次完整状态，短暂断线时仍可查看进度。
const abgiProgress = ref(null)
const abgiPhaseLabels = {
  checking: '检查版本', preparing: '准备重启助手', downloading: '下载更新包',
  verifying: '校验文件', applying: '替换程序'
}
// 兼容带百分号的字符串和数值，限制进度条宽度。
const abgiPercent = computed(() => {
  const value = Number.parseFloat(abgiProgress.value?.percent)
  return Number.isFinite(value) ? Math.max(0, Math.min(100, value)) : 0
})
// 大小和速度均按字节换算，速度由模板追加每秒单位。
const formatAbgiSize = (bytes) => {
  const kb = Math.max(0, Number(bytes) || 0) / 1024
  return kb >= 1024 ? `${(kb / 1024).toFixed(2)} MB` : `${kb.toFixed(1)} KB`
}
const checking = ref(false)
const note = ref('')
const downloading = ref(false)
const downloadPercent = ref(0) // 新增：下载进度百分比
// 中文注释：记录自动重启检测状态，覆盖请求成功和网络断开两种情况。
const restarting = ref(false)
// 中文注释：记录重启检测是否已超时，用于展示手动重试按钮。
const restartTimedOut = ref(false)
// 中文注释：记录重启检测已持续秒数，向用户反馈当前进度。
const restartElapsed = ref(0)
// 中文注释：保存上一次更新的版本信息，支持超时后重新检测。
const restartPreviousVersion = ref('')
// 中文注释：保存后端返回的目标版本，优先用精确版本判断启动成功。
const restartTargetVersion = ref('')
const currentInstanceID = ref('') // 保存当前版本接口对应的服务实例。
const restartPreviousInstanceID = ref('') // 保留更新前实例，重新检测时继续使用。
// 中文注释：保存重启检测计时器和取消令牌，组件卸载时及时清理。
let restartTimerId = null
let restartPollToken = 0

// BGI State
const bgiCurrentVersion = ref('加载中...')
const bgiLatestVersion = ref('加载中...')
const bgiCanUpdate = ref(false)
const showBgiHistory = ref(false)
const bgiHistoryLoading = ref(false)
const bgiRollingBack = ref(false)
const bgiHistoryVersions = ref([])
const bgiSelectedVersion = ref('')
// 中文注释：保存 BGI 更新事务的阶段和后端说明，兼容旧接口没有这两个字段的情况。
const bgiDownloadPhase = ref('idle')
const bgiDownloadMessage = ref('')
const bgiDownloadStatus = ref('idle')
// BGI 状态轮询在网络波动时保留更新锁，并在原进度说明区展示重试提示。
const bgiPollingRetryMessage = ref('')
const bgiPollingLastSyncAt = ref('')
// 中文注释：独立保存仓库加载、提交和版本查询状态，避免切换时沿用旧仓库的更新按钮。
const bgiRepositories = ref([])
// 中文注释：管理仓库时携带服务端配置版本，避免旧页面覆盖其他页面刚保存的列表。
const bgiRepositoriesRevision = ref('')
const bgiSelectedRepositoryId = ref('')
const bgiRepositoriesReady = ref(false)
const bgiRepositoryLoading = ref(true)
const bgiRepositorySaving = ref(false)
const bgiVersionChecking = ref(false)
const bgiInitializing = ref(true)
const showBgiRepositories = ref(false)
const bgiEditingRepositoryId = ref('')
const bgiRepositoryName = ref('')
const bgiRepositoryUrl = ref('')
const bgiRepositoryFormError = ref('')
// 中文注释：请求序号和卸载标记共同拦截迟到响应，仓库身份同时校验 ID 与规范地址。
let bgiVersionRequestId = 0
let bgiPageDisposed = false

// --- Helpers ---
const normalize = (v) => (v == null ? '' : String(v).trim())

// 进度提示使用本地时钟，便于用户判断最近一次成功同步时间。
const formatBgiPollingClock = (value = Date.now()) => new Date(value).toLocaleTimeString('zh-CN', {
  hour12: false,
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit'
})

// 中文注释：把后端阶段转换成用户能直接理解的中文文案。
const bgiPhaseLabels = Object.freeze({
  idle: '等待更新',
  backup: '备份 User',
  downloading: '下载更新包',
  validating: '校验更新包',
  replacing: '覆盖 BGI 文件',
  starting: '启动 BetterGI',
  done: '更新完成',
  error: '更新失败'
})

// 中文注释：这些状态表示更新事务仍在执行，页面需要继续轮询。
const bgiActiveStatuses = new Set(['downloading', 'updating', 'backup', 'validating', 'replacing', 'starting'])

// --- Computed ---
const isDifferent = computed(() => {
  return normalize(currentVersion.value) !== normalize(latestVersion.value) && latestVersion.value !== ''
})

// 版本和任务状态确认后才允许提交，避免重复更新或打断 BGI 维护。
const canStartAbgiUpdate = computed(() => isDifferent.value && !checking.value && !loading.value && !restarting.value && !restartTimedOut.value && !downloading.value && !bgiRollingBack.value && !bgiRepositorySaving.value)

// 中文注释：版本和下载始终绑定当前选中的完整仓库记录。
const selectedBgiRepository = computed(() => bgiRepositories.value.find(repository => repository.id === bgiSelectedRepositoryId.value))
const bgiControlsBusy = computed(() => bgiInitializing.value || bgiRepositoryLoading.value || bgiRepositorySaving.value || bgiVersionChecking.value || downloading.value || bgiRollingBack.value || bgiHistoryLoading.value || loading.value || restarting.value)

// 中文注释：优先使用后端 message，旧后端没有 message 时根据阶段提供兼容提示。
const bgiDownloadProgressMessage = computed(() => {
  if (bgiPollingRetryMessage.value) return bgiPollingRetryMessage.value
  if (normalize(bgiDownloadMessage.value)) return bgiDownloadMessage.value
  const fallbackMessages = {
    backup: '正在备份当前 User，备份完成后才会覆盖文件。',
    downloading: '正在从服务器获取更新包...',
    validating: '正在校验更新包和 BetterGI.exe...',
    replacing: '正在覆盖 BGI 文件，旧文件会保留，User 和 log 不会被覆盖。',
    starting: '文件覆盖完成，正在启动 BetterGI...',
    done: 'BGI 更新完成，User 已备份，User 和 log 已保留。',
    error: 'BGI 更新失败，请查看错误详情。'
  }
  return fallbackMessages[bgiDownloadPhase.value] || '正在准备 BGI 更新...'
})

// 中文注释：按钮文案保留百分比，同时显示当前事务阶段。
const bgiDownloadButtonText = computed(() => {
  const percent = Math.round(Number(downloadPercent.value) || 0)
  const stage = bgiPhaseLabels[bgiDownloadPhase.value] || '更新中'
  return `${stage} ${percent}%`
})

// 中文注释：阶段名称未知时保留原始字符串，便于后端增加阶段而不让页面显示空白。
const bgiDownloadPhaseLabel = computed(() => {
  const phase = normalize(bgiDownloadPhase.value).toLowerCase()
  return bgiPhaseLabels[phase] || (phase ? phase : '更新中')
})

// --- Methods ---

const goHome = () => router.push('/')

// 并行查询本地和远端版本，状态接管无需等待远端版本返回。
const refreshVersions = async () => {
  try {
    const [cur, last] = await Promise.all([apiMethods.aBgiGetCurrentVersion(), apiMethods.aBgiGetLastVersion()])
    if (bgiPageDisposed) return
    currentInstanceID.value = cur?.instanceId || cur?.data?.instanceId || ''
    currentVersion.value = cur?.version ?? cur?.data?.version ?? (typeof cur === 'string' ? cur : JSON.stringify(cur))
    latestVersion.value = last?.version ?? last?.data?.version ?? (typeof last === 'string' ? last : JSON.stringify(last))
  } catch (err) {
    if (bgiPageDisposed || loading.value || restarting.value) return
    message.error('获取版本信息失败')
    note.value = err?.message || String(err)
  }
}

// 首次打开和手动刷新共用状态检查，接管后由独立的更新流程持续跟踪。
const refresh = async () => {
  if (checking.value || loading.value || restarting.value) return
  checking.value = true
  note.value = ''
  try {
    await Promise.all([refreshVersions(), resumeAbgiUpdate()])
  } finally {
    checking.value = false
  }
}

// 状态轮询和重启检测串行执行，卸载时清除等待并唤醒循环退出。
let cancelAbgiDelay = null
const sleep = (milliseconds) => new Promise((resolve) => {
  const timer = setTimeout(resolve, milliseconds)
  cancelAbgiDelay = () => {
    clearTimeout(timer)
    resolve()
  }
})

// 中文注释：等待新版服务恢复，网络错误仅表示服务正在切换，不立即判定更新失败。
const waitForABgiRestart = async (previousVersion, targetVersion = '') => {
  // 中文注释：卸载后的迟到调用不得创建新的计时器或健康检测任务。
  if (bgiPageDisposed) return
  // 中文注释：重复触发检测时复用当前任务，避免并发请求造成状态错乱。
  if (restarting.value) return
  // 中文注释：保存检测参数，便于超时后手动重新检测。
  restartPreviousVersion.value = previousVersion
  restartTargetVersion.value = normalize(targetVersion)
  restartTimedOut.value = false
  restarting.value = true
  restartElapsed.value = 0
  const token = ++restartPollToken
  const startedAt = Date.now()
  // 中文注释：每秒刷新等待时长，让用户知道页面仍在工作。
  restartTimerId = setInterval(() => {
    restartElapsed.value = Math.floor((Date.now() - startedAt) / 1000)
  }, 1000)
  const deadline = Date.now() + RESTART_TIMEOUT_MS // 等待预算覆盖助手重试和回滚流程。
  try {
    while (Date.now() < deadline && token === restartPollToken) {
      await sleep(1500)
      if (token !== restartPollToken) return
      try {
        const result = await apiMethods.aBgiGetCurrentVersion({
          timeout: 3000,
          params: { restartCheck: Date.now() }
        })
        if (token !== restartPollToken) return // 页面卸载后丢弃迟到响应。
        const health = result?.data ?? result // 兼容两种健康响应形态。
        if (isRestartReady(health, restartPreviousInstanceID.value, restartTargetVersion.value, previousVersion)) { // 同时确认新实例与目标版本。
          // 中文注释：版本接口恢复且版本匹配后才刷新页面，避免过早跳转。
          message.success('ABGI 已更新并重新启动')
          window.location.replace(`/?updated=${Date.now()}`)
          return
        }
      } catch {
        // 中文注释：重启期间连接失败属于正常现象，继续等待新进程恢复服务。
      }
    }
  } finally {
    // 中文注释：无论成功、超时或卸载，都清理计时器避免内存泄漏。
    if (restartTimerId) {
      clearInterval(restartTimerId)
      restartTimerId = null
    }
    restarting.value = false
  }
  if (bgiPageDisposed) return
  // 中文注释：超时后保留手动重试状态，不强制用户重新下载更新包。
  restartTimedOut.value = true
  // 中文注释：使用专用错误码区分轮询超时，避免 doUpdate 再次误判为网络断开。
  if (token !== restartPollToken) return // 已取消检测不能再显示超时错误。
  const timeoutError = new Error('暂未确认目标版本启动成功，请查看 restart_auto-bgi.log；重新检测不会再次更新或重启') // 不把未知结果描述成更新成功。
  timeoutError.code = 'ABGI_RESTART_TIMEOUT'
  throw timeoutError
}

// 中文注释：超时后重新执行健康检查，沿用上次更新的版本目标。
const retryRestartCheck = async () => {
  if (!restartPreviousVersion.value || restarting.value) return
  note.value = ''
  try {
    await waitForABgiRestart(restartPreviousVersion.value, restartTargetVersion.value)
  } catch (err) {
    note.value = err?.message || String(err)
  }
}

// 统一消费状态快照，使用字节计量并保留实例身份以供重启健康检查。
const applyAbgiStatus = (response) => {
  const status = response?.data && typeof response.data === 'object' ? response.data : response
  if (!status || typeof status !== 'object') return null
  abgiProgress.value = { ...status, phase: normalize(status.phase).toLowerCase(), current: Number(status.current) || 0, total: Number(status.total) || 0, speed: Number(status.speed) || 0 }
  if (status.instanceId) restartPreviousInstanceID.value = status.instanceId
  return status
}

// 根据后端状态轮询；连接断开仅在可能即将退出的阶段转入重启检测。
const pollAbgiUpdate = async (previousVersion, initialTargetVersion = '') => {
  let targetVersion = normalize(initialTargetVersion)
  let disconnectRetries = 0
  while (!bgiPageDisposed) {
    try {
      const response = await apiMethods.aBgiUpdateStatus()
      if (bgiPageDisposed) return
      const status = applyAbgiStatus(response)
      if (!status) throw new Error('ABGI 更新状态响应无效')
      disconnectRetries = 0
      targetVersion = normalize(status.targetVersion) || targetVersion
      const state = normalize(status.status).toLowerCase()
      if (state === 'error') throw Object.assign(new Error(status.error || status.message || 'ABGI 更新失败'), { abgiStatusError: true })
      if (state === 'restarting' || state === 'done' || status.restartScheduled === true) {
        if (state === 'done') abgiProgress.value = { ...abgiProgress.value, percent: 100 }
        message.info('更新已完成，等待 ABGI 自动重启...')
        await waitForABgiRestart(previousVersion, targetVersion)
        return
      }
      if (state === 'idle') throw new Error('ABGI 更新任务已停止，未收到完成状态')
    } catch (err) {
      if (bgiPageDisposed) return
      if (err?.abgiStatusError || !isRestartDisconnect(err)) throw err
      const phase = normalize(abgiProgress.value?.phase).toLowerCase()
      if (['verifying', 'applying', 'restarting'].includes(phase) || abgiProgress.value?.restartScheduled === true) {
        message.info('更新已完成，等待 ABGI 自动重启...')
        await waitForABgiRestart(previousVersion, targetVersion)
        return
      }
      disconnectRetries += 1
      if (disconnectRetries >= 5) throw new Error('连接 ABGI 更新状态失败，请检查网络后刷新页面重试')
      note.value = `更新状态连接异常，正在重试（${disconnectRetries}/5）...`
    }
    await sleep(1000)
    if (bgiPageDisposed) return
  }
}

// 页面打开时接管后端已有的更新任务或重启检测。
const resumeAbgiUpdate = async () => {
  try {
    const response = await apiMethods.aBgiUpdateStatus()
    if (bgiPageDisposed) return
    const status = applyAbgiStatus(response)
    if (bgiPageDisposed || !status) return
    const state = normalize(status.status).toLowerCase()
    if (!['running', 'restarting'].includes(state) && status.restartScheduled !== true) return
    const previousVersion = currentVersion.value === '加载中...' ? '' : currentVersion.value
    restartPreviousInstanceID.value = currentInstanceID.value || status.instanceId || ''
    loading.value = true
    const target = normalize(status.targetVersion)
    if (state === 'restarting' || status.restartScheduled === true) {
      message.info('更新已完成，等待 ABGI 自动重启...')
      try { await waitForABgiRestart(previousVersion, target) } finally { if (!bgiPageDisposed) loading.value = false }
    } else {
      void pollAbgiUpdate(previousVersion, target).catch(err => {
        if (!bgiPageDisposed) { note.value = err?.message || String(err); message.error(note.value) }
      }).finally(() => { if (!bgiPageDisposed) loading.value = false })
    }
  } catch (err) {
    if (bgiPageDisposed) return
    if (!isRestartDisconnect(err)) console.warn('检查 ABGI 更新状态失败', err)
  }
}

const doUpdate = async () => {
  if (!canStartAbgiUpdate.value) return
  loading.value = true
  note.value = ''
  abgiProgress.value = { status: 'running', phase: 'checking', percent: 0, current: 0, total: 0, speed: 0, message: '正在启动 ABGI 更新...' }
  // 中文注释：在请求开始前记录旧版本，用于断线后的版本变化判断。
  const previousVersion = currentVersion.value
  restartPreviousInstanceID.value = currentInstanceID.value // 断线之前保存旧实例。
  let targetVersion = normalize(latestVersion.value) // 请求断线时仍有期望版本可供检测。
  try {
    const result = await apiMethods.aBgiUpdate()
    if (bgiPageDisposed) return
    restartPreviousInstanceID.value = result?.instanceId || restartPreviousInstanceID.value // 以服务返回的旧实例为准。
    if (result?.success !== true || result?.started !== true) throw new Error(result?.msg || '后端未能启动更新')
    // 中文注释：兼容后端返回 targetVersion、version 或 data.version 多种字段形态。
    targetVersion = result?.targetVersion ?? result?.version ?? result?.data?.targetVersion ?? targetVersion // 保留请求前获取的目标版本。
    if (result?.alreadyRunning) message.info(result?.msg || 'ABGI 更新已在进行，正在接管进度...')
    await pollAbgiUpdate(previousVersion, targetVersion)
  } catch (err) {
    if (bgiPageDisposed) return
    const errorMessage = err?.message || err?.msg || err?.error || String(err)
    abgiProgress.value = null
    note.value = errorMessage
    message.error(errorMessage)
  } finally {
    if (!bgiPageDisposed) loading.value = false
  }
}

// 中文注释：统一展开接口响应，并保留服务端给出的具体业务错误。
const bgiPayload = (response) => response?.data && typeof response.data === 'object' ? response.data : response
const bgiErrorMessage = (error, fallback) => error?.message || error?.error || error?.msg || fallback

// 中文注释：仓库变化时使所有旧版本查询失效，禁止使用旧附件信息启动更新。
const invalidateBgiVersions = () => {
  bgiVersionRequestId += 1
  bgiVersionChecking.value = false
  bgiCanUpdate.value = false
  bgiLatestVersion.value = '加载中...'
}

// 中文注释：以服务端返回的规范地址和内置标记为准，不把用户输入直接用作下载地址。
const applyBgiRepositories = (response) => {
  const payload = bgiPayload(response)
  if (!Array.isArray(payload?.repositories) || !payload.repositories.some(repository => repository.id === payload.selectedId)) {
    throw new Error('服务端未返回有效的更新仓库')
  }
  invalidateBgiVersions()
  bgiRepositories.value = payload.repositories
  bgiRepositoriesRevision.value = normalize(payload.revision)
  bgiSelectedRepositoryId.value = payload.selectedId
  bgiRepositoriesReady.value = true
}

// 中文注释：从服务器读取共享选择，初始化和冲突恢复均通过同一入口同步。
const loadBgiRepositories = async () => {
  bgiRepositoryLoading.value = true
  try {
    const response = await apiMethods.getBgiUpdateRepositories()
    if (bgiPageDisposed) return false
    applyBgiRepositories(response)
    return true
  } catch (err) {
    if (bgiPageDisposed) return false
    bgiRepositoriesReady.value = false
    bgiCanUpdate.value = false
    bgiLatestVersion.value = '获取失败'
    note.value = bgiErrorMessage(err, '获取 BGI 更新仓库失败')
    message.error(note.value)
    return false
  } finally {
    bgiRepositoryLoading.value = false
  }
}

// 中文注释：响应必须同时命中请求序号、仓库 ID 和地址，防止 A 仓库慢响应覆盖 B 仓库。
const refreshBgiVersions = async (syncOnMismatch = true) => {
  const expectedRepository = selectedBgiRepository.value
  if (!bgiRepositoriesReady.value || !expectedRepository || bgiPageDisposed) return
  const requestId = ++bgiVersionRequestId
  const isCurrentRequest = () => !bgiPageDisposed && requestId === bgiVersionRequestId && selectedBgiRepository.value?.id === expectedRepository.id && selectedBgiRepository.value?.url === expectedRepository.url
  bgiVersionChecking.value = true
  bgiLatestVersion.value = '加载中...'
  bgiCanUpdate.value = false
  try {
    const payload = bgiPayload(await apiMethods.aBgiGetVersions())
    if (!isCurrentRequest()) return
    bgiCurrentVersion.value = payload?.currentVersion ?? payload?.current ?? bgiCurrentVersion.value
    // 中文注释：其他浏览器切换仓库后重新同步一次，持续变化时保留失败提示以避免无限重试。
    if (payload?.repository?.id !== expectedRepository.id || payload?.repository?.url !== expectedRepository.url) {
      if (syncOnMismatch && await loadBgiRepositories()) {
        await refreshBgiVersions(false)
        return
      }
      throw new Error('更新仓库已发生变化，请刷新后重试')
    }
    const latest = payload?.lastVersion ?? payload?.latest
    if (!normalize(latest)) {
      throw new Error(payload?.msg || '未获取到仓库最新版本')
    }
    bgiLatestVersion.value = latest
    bgiCanUpdate.value = payload.canUpdate === true
  } catch (err) {
    if (!isCurrentRequest()) return
    // 中文注释：首次查询失败时结束当前版本占位，已有本地版本信息则继续保留供用户判断。
    if (bgiCurrentVersion.value === '加载中...') bgiCurrentVersion.value = '获取失败'
    bgiLatestVersion.value = '获取失败'
    bgiCanUpdate.value = false
    note.value = bgiErrorMessage(err, '获取 BGI 版本失败')
    message.error(note.value)
  } finally {
    if (requestId === bgiVersionRequestId) bgiVersionChecking.value = false
  }
}

// 中文注释：仓库列表只向服务端提交自定义项目，内置仓库保持后端固定定义。
const customBgiRepositories = () => bgiRepositories.value.filter(repository => !repository.builtIn).map(({ id, name, url }) => ({ id, name, url }))

// 中文注释：切换和增删改统一提交，失败恢复原选择，成功后才查询新仓库的目标版本。
const persistBgiRepositories = async (selectedId, customRepositories) => {
  if (bgiControlsBusy.value || !bgiRepositoriesReady.value) return false
  const previousRepositories = bgiRepositories.value
  const previousSelectedId = bgiSelectedRepositoryId.value
  bgiRepositorySaving.value = true
  bgiSelectedRepositoryId.value = selectedId
  bgiRepositoryFormError.value = ''
  note.value = ''
  invalidateBgiVersions()
  let saved = false
  let conflict = false
  try {
    // 中文注释：切换只提交选择；完整列表增删改才校验版本，避免旧列表删除或复活其他页面的仓库。
    const payload = { selectedId }
    if (customRepositories !== undefined) {
      payload.customRepositories = customRepositories
      payload.expectedRevision = bgiRepositoriesRevision.value
    }
    const response = await apiMethods.saveBgiUpdateRepositories(payload)
    if (bgiPageDisposed) return false
    applyBgiRepositories(response)
    saved = true
  } catch (err) {
    if (bgiPageDisposed) return false
    bgiRepositories.value = previousRepositories
    bgiSelectedRepositoryId.value = previousSelectedId
    bgiRepositoryFormError.value = bgiErrorMessage(err, '保存 BGI 更新仓库失败')
    note.value = bgiRepositoryFormError.value
    message.error(note.value)
    conflict = err?.statusCode === 409
  } finally {
    bgiRepositorySaving.value = false
  }
  // 中文注释：配置过期或维护冲突后恢复服务端状态，管理表单保留草稿和错误以便确认后重试。
  if (conflict) {
    await Promise.all([loadBgiRepositories(), resumeBgiDownloadIfNeeded()])
  }
  if (!bgiPageDisposed && bgiRepositoriesReady.value) await refreshBgiVersions()
  return saved
}

// 中文注释：切换仅保存偏好和刷新版本，版本相同时仍由后端判定无需安装。
const switchBgiRepository = async (selectedId) => {
  if (selectedId === bgiSelectedRepositoryId.value) return
  await persistBgiRepositories(selectedId)
}

// 中文注释：弹窗表单可独立复用，关闭或完成一次编辑后清空草稿。
const resetBgiRepositoryForm = () => {
  bgiEditingRepositoryId.value = ''
  bgiRepositoryName.value = ''
  bgiRepositoryUrl.value = ''
  bgiRepositoryFormError.value = ''
}
const openBgiRepositories = () => {
  if (bgiControlsBusy.value || !bgiRepositoriesReady.value) return
  resetBgiRepositoryForm()
  showBgiRepositories.value = true
}
const closeBgiRepositories = () => {
  if (bgiRepositorySaving.value) return
  showBgiRepositories.value = false
  resetBgiRepositoryForm()
}

// 中文注释：内置项不进入编辑流程，自定义仓库保留稳定 ID 以维持已保存的选择。
const editBgiRepository = (repository) => {
  if (repository.builtIn || bgiControlsBusy.value) return
  bgiEditingRepositoryId.value = repository.id
  bgiRepositoryName.value = repository.name
  bgiRepositoryUrl.value = repository.url
  bgiRepositoryFormError.value = ''
}
const saveBgiRepository = async () => {
  if (bgiControlsBusy.value) return
  const name = normalize(bgiRepositoryName.value)
  const url = normalize(bgiRepositoryUrl.value)
  if (!name || !url) return
  // 中文注释：非安全局域网环境可能没有 randomUUID，保留兼容的本地唯一标识回退。
  const id = bgiEditingRepositoryId.value || (globalThis.crypto?.randomUUID?.() ?? `custom-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`)
  const repositories = customBgiRepositories()
  const index = repositories.findIndex(repository => repository.id === id)
  if (index >= 0) repositories[index] = { id, name, url }
  else repositories.push({ id, name, url })
  const selectedId = bgiEditingRepositoryId.value ? bgiSelectedRepositoryId.value : id
  if (await persistBgiRepositories(selectedId, repositories)) {
    resetBgiRepositoryForm()
    message.success(index >= 0 ? '仓库已保存' : '仓库已添加并选中')
  }
}

// 中文注释：删除当前自定义仓库时回到公版，其他仓库删除不影响当前选择。
const deleteBgiRepository = async (repository) => {
  if (repository.builtIn || bgiControlsBusy.value) return
  const repositories = customBgiRepositories().filter(item => item.id !== repository.id)
  const selectedId = bgiSelectedRepositoryId.value === repository.id ? 'public' : bgiSelectedRepositoryId.value
  if (await persistBgiRepositories(selectedId, repositories)) {
    if (bgiEditingRepositoryId.value === repository.id) resetBgiRepositoryForm()
    message.success('仓库已删除')
  }
}

// 中文注释：先恢复服务端配置和已有事务，再查询目标版本，避免加载时短暂使用错误仓库。
const refreshBgiRepositoryState = async () => {
  if (bgiControlsBusy.value) return
  bgiInitializing.value = true
  note.value = ''
  try {
    const [loaded] = await Promise.all([loadBgiRepositories(), resumeBgiDownloadIfNeeded()])
    if (loaded && !bgiPageDisposed) await refreshBgiVersions()
  } finally {
    bgiInitializing.value = false
  }
}

const openBgiHistory = async () => {
  if (bgiControlsBusy.value) return
  showBgiHistory.value = true
  bgiHistoryLoading.value = true
  bgiSelectedVersion.value = ''
  bgiHistoryVersions.value = []
  try {
    const res = await apiMethods.queryHistoryVersion('BetterGI')
    if (!res || res.success !== true) {
      throw new Error(res?.message || '获取历史版本失败')
    }
    bgiHistoryVersions.value = Array.isArray(res.versions) ? res.versions : []
    if (bgiHistoryVersions.value.length > 0) {
      bgiSelectedVersion.value = bgiHistoryVersions.value[0]
    }
  } catch (err) {
    message.error(err?.message || String(err))
  } finally {
    bgiHistoryLoading.value = false
  }
}

const closeBgiHistory = () => {
  // 中文注释：回滚期间保持事务占用，关闭弹窗不能提前解锁仓库和更新按钮。
  if (bgiRollingBack.value) return
  showBgiHistory.value = false
  setTimeout(() => {
    bgiHistoryVersions.value = []
    bgiSelectedVersion.value = ''
    bgiHistoryLoading.value = false
  }, 200)
}

const doBgiRollback = async () => {
  if (!bgiSelectedVersion.value || bgiControlsBusy.value) return
  bgiRollingBack.value = true
  try {
    const res = await apiMethods.bgiRollbackHistoryVersion({
      version: bgiSelectedVersion.value,
      jsName: 'BetterGI.7z'
    })
    if (!res || res.success !== true) {
      throw new Error(res?.message || '回滚失败')
    }
    message.success(res.message || '更新并还原成功')
    showBgiHistory.value = false
    await refreshBgiVersions()
  } catch (err) {
    message.error(err?.message || String(err))
  } finally {
    bgiRollingBack.value = false
  }
}
let bgiTimerId = null
// 轮询代次和失败次数保证请求单飞，并按 1、2、4、8 秒退避。
let bgiPollGeneration = 0
let bgiPollFailureCount = 0

// 中文注释：统一解析更新状态，支持新接口的 phase/message 和旧接口的 status/error。
const applyBgiDownloadStatus = (rawStatus) => {
  const status = rawStatus?.data && typeof rawStatus.data === 'object' ? rawStatus.data : rawStatus
  if (!status || typeof status !== 'object') return null

  const normalizedStatus = normalize(status.status).toLowerCase()
  const normalizedPhase = normalize(status.phase).toLowerCase()
  bgiDownloadStatus.value = normalizedStatus || 'idle'
  bgiDownloadPhase.value = normalizedPhase || normalizedStatus || 'idle'
  bgiDownloadMessage.value = normalize(status.message)

  if (typeof status.percent !== 'undefined') {
    const percent = Number.parseFloat(status.percent)
    downloadPercent.value = Number.isFinite(percent) ? Math.min(100, Math.max(0, percent)) : 0
  }
  return status
}

// 中文注释：判断状态是否仍属于更新事务，兼容后端把阶段写入 status 的实现。
const isBgiDownloadActive = (status) => {
  if (!status) return false
  const statusName = normalize(status.status).toLowerCase()
  const phaseName = normalize(status.phase).toLowerCase()
  return bgiActiveStatuses.has(statusName) || bgiActiveStatuses.has(phaseName)
}

// 中文注释：停止状态轮询并推进代次，迟到响应不能重新创建旧轮询。
const stopBgiPolling = () => {
  bgiPollGeneration += 1
  if (bgiTimerId) {
    clearTimeout(bgiTimerId)
    bgiTimerId = null
  }
}

// 中文注释：每次响应完成后才安排下一次请求，确保同一时刻只有一个状态查询。
const scheduleBgiPolling = (generation, delay) => {
  if (bgiPageDisposed || generation !== bgiPollGeneration) return
  if (bgiTimerId) clearTimeout(bgiTimerId)
  bgiTimerId = setTimeout(() => pollBgiDownloadStatus(generation), delay)
}

// 中文注释：串行查询 BGI 状态，失败时保留更新锁并使用指数退避自动重试。
const pollBgiDownloadStatus = async (generation) => {
  if (bgiPageDisposed || generation !== bgiPollGeneration) return
  bgiTimerId = null
  try {
    const response = await apiMethods.getBgiDownloadStatus()
    if (bgiPageDisposed || generation !== bgiPollGeneration) return
    const status = applyBgiDownloadStatus(response)
    if (!status) throw new Error('BGI 更新状态响应无效')
    bgiPollFailureCount = 0
    bgiPollingLastSyncAt.value = formatBgiPollingClock()
    bgiPollingRetryMessage.value = ''

    // 中文注释：使用标准化后的状态值，兼容后端返回大小写不同的状态字符串。
    if (bgiDownloadStatus.value === 'done') {
      downloading.value = false
      downloadPercent.value = 100
      bgiDownloadPhase.value = 'done'
      stopBgiPolling()
      await refreshBgiVersions()
      // 中文注释：done 表示整个覆盖事务完成，不再把成功提示写成“仅下载完成”。
      message.success(status.message || 'BGI 更新完成，User 已备份，User 和 log 已保留')
      return
    }

    if (bgiDownloadStatus.value === 'error') {
      downloading.value = false
      bgiDownloadPhase.value = normalize(status.phase).toLowerCase() || 'error'
      stopBgiPolling()
      // 中文注释：优先展示后端阶段说明，让路径或备份失败原因可直接定位。
      note.value = status.message || status.error || `${bgiDownloadPhaseLabel.value}，请查看后端日志`
      message.error(note.value)
      return
    }
    scheduleBgiPolling(generation, 1000)
  } catch (err) {
    if (bgiPageDisposed || generation !== bgiPollGeneration) return
    bgiPollFailureCount = Math.min(bgiPollFailureCount + 1, 4)
    const retryDelay = Math.min(1000 * (2 ** (bgiPollFailureCount - 1)), 8000)
    const lastSync = bgiPollingLastSyncAt.value || formatBgiPollingClock()
    bgiPollingRetryMessage.value = `状态同步连接波动，正在自动重试（上次同步于 ${lastSync}）`
    scheduleBgiPolling(generation, retryDelay)
  }
}

const startBgiPolling = () => {
  // 中文注释：异步请求返回时页面可能已离开，不能重新创建后台轮询。
  if (bgiPageDisposed) return
  stopBgiPolling()
  const generation = bgiPollGeneration
  bgiPollFailureCount = 0
  bgiPollingRetryMessage.value = ''
  bgiPollingLastSyncAt.value = formatBgiPollingClock()
  scheduleBgiPolling(generation, 0)
}

// 中文注释：开始安装时附带刚刚查询过的仓库身份，冲突后同步服务端选择和活动任务。
const downloadByUrl = async () => {
  const repository = selectedBgiRepository.value
  if (!bgiCanUpdate.value || bgiControlsBusy.value || !bgiRepositoriesReady.value || !repository) return
  downloading.value = true
  downloadPercent.value = 0
  bgiDownloadStatus.value = 'downloading'
  bgiDownloadPhase.value = 'backup'
  bgiDownloadMessage.value = '正在准备更新，并备份当前 User...'
  bgiPollingRetryMessage.value = ''
  bgiPollingLastSyncAt.value = formatBgiPollingClock()
  note.value = ''
  try {
    const result = bgiPayload(await apiMethods.downloadBgi({ repositoryId: repository.id, repositoryUrl: repository.url }))
    if (bgiPageDisposed) return
    // 中文注释：下载前的再次检查可能发现版本已相同，此时无需轮询一个未启动的任务。
    if (result?.message === '当前版本已经是最新版本') {
      downloading.value = false
      bgiDownloadStatus.value = 'idle'
      bgiDownloadPhase.value = 'idle'
      bgiPollingRetryMessage.value = ''
      await refreshBgiVersions()
      message.info(result.message)
      return
    }
    startBgiPolling()
  } catch (err) {
    if (bgiPageDisposed) return
    downloading.value = false
    bgiDownloadStatus.value = 'error'
    bgiDownloadPhase.value = 'error'
    bgiDownloadMessage.value = bgiErrorMessage(err, '启动 BGI 更新失败')
    note.value = bgiDownloadMessage.value
    message.error(note.value)
    if (err?.statusCode === 409) {
      const [loaded] = await Promise.all([loadBgiRepositories(), resumeBgiDownloadIfNeeded()])
      if (loaded) await refreshBgiVersions()
    }
  }
}

const resumeBgiDownloadIfNeeded = async () => {
  try {
    const response = await apiMethods.getBgiDownloadStatus()
    if (bgiPageDisposed) return
    const status = applyBgiDownloadStatus(response)
    if (!status) return
    if (isBgiDownloadActive(status)) {
      downloading.value = true
      startBgiPolling()
    }
  } catch (err) {
    console.warn('检查 BGI 下载状态失败', err)
  }
}

onMounted(async () => {
  refresh()
  // 中文注释：仓库与已有任务均恢复完成后再查版本，整个初始化过程保持控件禁用。
  try {
    const [loaded] = await Promise.all([loadBgiRepositories(), resumeBgiDownloadIfNeeded()])
    if (loaded && !bgiPageDisposed) await refreshBgiVersions()
  } finally {
    bgiInitializing.value = false
  }
})

onUnmounted(() => {
  // 中文注释：卸载时让未完成的仓库版本响应失效，禁止离开页面后重新开启轮询。
  bgiPageDisposed = true
  bgiVersionRequestId += 1
  // 中文注释：组件销毁时停止重启计时器并使正在进行的轮询失效。
  restartPollToken += 1
  if (restartTimerId) {
    clearInterval(restartTimerId)
    restartTimerId = null
  }
  if (cancelAbgiDelay) {
    cancelAbgiDelay()
    cancelAbgiDelay = null
  }
  // 中文注释：无论当前是否已经排下 timeout，都推进代次以拦截在途状态响应。
  stopBgiPolling()
})

// --- Disclaimer modal state & handlers ---
const showDisclaimer = ref(false)

const openDisclaimer = () => {
  showDisclaimer.value = true
}

const closeDisclaimer = () => {
  showDisclaimer.value = false
}

const _onKeydown = (e) => {
  if (e && e.key === 'Escape') {
    showDisclaimer.value = false
    // 中文注释：保存中保持弹窗，避免误关后看不到保存结果和校验错误。
    if (showBgiRepositories.value) closeBgiRepositories()
  }
}

onMounted(() => {
  window.addEventListener('keydown', _onKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', _onKeydown)
})
</script>

<style scoped>
/* ================= 全局 & 背景 ================= */
.elegant-bg {
  min-height: 100vh;
  width: 100%;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding: 50px 20px;
  box-sizing: border-box;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
  background: linear-gradient(135deg, #fdfbfb 0%, #ebedee 100%);
  background-size: 400% 400%;
  animation: bgPan 15s ease infinite;
}

/* ================= 核心卡片 ================= */
.glass-card {
  width: 100%;
  max-width: 760px;
  background: rgba(255, 255, 255, 0.85);
  backdrop-filter: blur(20px);
  -webkit-backdrop-filter: blur(20px);
  border-radius: 24px;
  padding: 36px;
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.05), 0 1px 3px rgba(0, 0, 0, 0.02);
  border: 1px solid rgba(255, 255, 255, 0.8);
}

/* ================= 头部区域 ================= */
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 24px;
}
.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.back-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 7px 12px;
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.8);
  color: #64748b;
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  transition: all 0.2s ease;
}
.back-btn:hover {
  border-color: #fda4af;
  background: #fff1f2;
  color: #e11d48;
  transform: translateX(-1px);
}
.sponsor-tag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  background: linear-gradient(120deg, #fff0f5, #ffe4e1);
  color: #d81b60;
  padding: 6px 14px;
  border-radius: 20px;
  font-size: 13px;
  font-weight: 600;
  box-shadow: 0 2px 10px rgba(216, 27, 96, 0.1);
}
.sponsor-tag .name { color: #c2185b; font-weight: 800; }
.version-chip {
  font-size: 13px;
  color: #64748b;
  background: #f1f5f9;
  padding: 6px 12px;
  border-radius: 12px;
  font-weight: 600;
  letter-spacing: 0.5px;
}

.title-group { text-align: center; margin-bottom: 32px; }
.main-title {
  font-size: 26px;
  color: #1e293b;
  margin: 0 0 8px 0;
  font-weight: 800;
  letter-spacing: 1px;
}
.sub-title { color: #64748b; font-size: 14px; margin: 0; }

/* ================= 模块区块 ================= */
.module-block {
  background: #ffffff;
  border-radius: 18px;
  padding: 24px;
  border: 1px solid #e2e8f0;
  box-shadow: 0 4px 20px rgba(0,0,0,0.02);
  transition: transform 0.3s ease, box-shadow 0.3s ease;
}
.module-block:hover {
  transform: translateY(-2px);
  box-shadow: 0 8px 30px rgba(0,0,0,0.04);
}

.module-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}
.mod-title { display: flex; align-items: center; gap: 12px; }
.mod-icon {
  width: 38px;
  height: 38px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 12px;
  font-size: 18px;
}
.pink-glow { background: #fff1f2; color: #f43f5e; }
.blue-glow { background: #f0f9ff; color: #0ea5e9; }
.mod-text { font-size: 17px; font-weight: 800; color: #334155; }
.mod-actions { display: flex; gap: 8px; }

.circle-btn {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  background: #f8fafc;
  color: #64748b;
  cursor: pointer;
  transition: all 0.2s ease;
}
.circle-btn:hover:not(:disabled) {
  background: #e2e8f0;
  color: #0f172a;
  transform: scale(1.05);
}
.circle-btn:disabled { opacity: 0.5; cursor: not-allowed; }

/* 中文注释：仓库选择与版本卡片保持一致的圆角，长名称由下拉框截断而不撑宽页面。 */
.repository-picker { padding: 16px; margin-bottom: 16px; background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 16px; }
.repository-label { display: block; margin-bottom: 8px; color: #475569; font-size: 13px; font-weight: 700; }
.repository-picker-row { display: flex; align-items: center; gap: 10px; }
.repository-select { min-width: 0; flex: 1; width: 100%; padding: 10px 12px; border: 1px solid #cbd5e1; border-radius: 10px; background: #fff; color: #334155; font: inherit; font-size: 14px; text-overflow: ellipsis; }
.repository-select:disabled { color: #64748b; background: #f1f5f9; cursor: not-allowed; }
.repository-manage-btn { flex-shrink: 0; padding: 10px 14px; font-size: 13px; }
.repository-address { margin: 8px 0 0; color: #64748b; font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; word-break: break-word; }
.repository-hint { margin: 7px 0 0; color: #5456ea; font-size: 12px; line-height: 1.6; }
.repository-select:focus-visible, .repository-form input:focus-visible { outline: 2px solid #38bdf8; outline-offset: 2px; }

/* ================= 版本展示对比 ================= */
.version-display {
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: #f8fafc;
  padding: 16px 20px;
  border-radius: 16px;
  margin-bottom: 20px;
  gap: 12px;
  flex-wrap: wrap;
}
.v-card {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  min-width: 100px;
}
.v-label { font-size: 12px; color: #94a3b8; font-weight: 600; text-transform: uppercase; }
.v-val {
  font-size: 18px;
  font-weight: 800;
  color: #334155;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  word-break: break-all;
  text-align: center;
  padding: 2px;
  line-height: 1.4;
  position: relative;
  cursor: help;
}
.v-val[title]:hover {
  background-color: rgba(244, 63, 94, 0.05);
  border-radius: 4px;
  padding: 4px;
}
.v-card.highlight .v-val {
  color: #f43f5e;
  font-size: 20px;
}

.v-arrow {
  display: flex;
  align-items: center;
  color: #cbd5e1;
  padding: 0 8px;
  flex-shrink: 0;
}
.arrow-line { width: 20px; height: 2px; background: #cbd5e1; border-radius: 2px; }
.arrow-head { margin-left: -3px; font-size: 16px; }

/* ================= 按钮 & 进度条 ================= */
.action-row { display: flex; flex-direction: column; gap: 12px; }

.btn-primary, .btn-secondary, .btn-outline {
  position: relative;
  width: 100%;
  padding: 14px 20px;
  border-radius: 14px;
  font-size: 15px;
  font-weight: 800;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  transition: all 0.3s cubic-bezier(0.4, 0, 0.2, 1);
  overflow: hidden;
  border: none;
}

.btn-primary {
  background: linear-gradient(135deg, #f43f5e, #fb7185);
  color: white;
  box-shadow: 0 8px 20px rgba(244, 63, 94, 0.25);
}
.btn-primary:hover:not(:disabled) { box-shadow: 0 10px 25px rgba(244, 63, 94, 0.35); transform: translateY(-1px); }
.btn-primary:active:not(:disabled) { transform: translateY(1px); box-shadow: 0 4px 10px rgba(244, 63, 94, 0.2); }
.btn-primary:disabled { background: #cbd5e1; box-shadow: none; color: #f1f5f9; cursor: not-allowed; }

.btn-secondary {
  background: #ffffff;
  color: #f43f5e;
  border: 2px solid #ffe4e6;
}
.btn-secondary:hover:not(:disabled) { border-color: #fda4af; background: #fff1f2; }
.btn-secondary:disabled { border-color: #e2e8f0; color: #94a3b8; cursor: not-allowed; }

.btn-bg-progress {
  position: absolute;
  top: 0; left: 0; height: 100%;
  background: #fff1f2;
  transition: width 0.3s ease;
  z-index: 0;
}
.btn-content { position: relative; z-index: 1; }

.warning-text { font-size: 13px; color: #d97706; text-align: center; font-weight: 600; }
.warn-icon { margin-right: 4px; }
/* 中文注释：重启检测状态采用柔和颜色，区别于真正的错误提示。 */
.restart-status { display: flex; align-items: center; justify-content: center; gap: 8px; color: #2563eb; font-size: 13px; font-weight: 600; }
/* 中文注释：超时提示允许换行，保证窄屏下按钮仍可点击。 */
.restart-retry { display: flex; align-items: center; justify-content: center; gap: 10px; color: #b45309; font-size: 13px; font-weight: 600; flex-wrap: wrap; }
/* 中文注释：重试按钮使用紧凑尺寸，避免占满整行。 */
.retry-btn { padding: 6px 14px; font-size: 12px; }

.dl-progress-wrapper { background: #f8fafc; padding: 16px; border-radius: 12px; }
.dl-track { width: 100%; height: 8px; background: #e2e8f0; border-radius: 4px; overflow: hidden; margin-bottom: 8px; }
.dl-bar {
  height: 100%;
  background: linear-gradient(90deg, #38bdf8, #818cf8);
  border-radius: 4px;
  transition: width 0.4s ease-out;
}
.dl-bar.stripes {
  background-image: linear-gradient(45deg, rgba(255,255,255,0.15) 25%, transparent 25%, transparent 50%, rgba(255,255,255,0.15) 50%, rgba(255,255,255,0.15) 75%, transparent 75%, transparent);
  background-size: 1rem 1rem;
  animation: progressStripes 1s linear infinite;
}
/* 中文注释：阶段标签和说明分开排版，长错误信息在窄屏下也能完整换行。 */
.dl-stage { display: flex; flex-direction: column; align-items: center; gap: 5px; }
.dl-phase { font-size: 12px; color: #334155; font-weight: 800; }
.dl-info { font-size: 12px; color: #64748b; text-align: center; line-height: 1.5; word-break: break-word; }

.elegant-divider {
  height: 1px;
  background: linear-gradient(90deg, transparent, #e2e8f0, transparent);
  margin: 24px 0;
}

.error-alert {
  margin-top: 20px;
  padding: 14px;
  background: #fef2f2;
  border-left: 4px solid #ef4444;
  border-radius: 8px;
  color: #b91c1c;
  font-size: 14px;
  font-weight: 600;
  display: flex;
  align-items: center;
  gap: 10px;
}
.err-icon {
  background: #ef4444; color: white; width: 20px; height: 20px;
  display: inline-flex; align-items: center; justify-content: center;
  border-radius: 50%; font-size: 12px;
}

/* ================= 弹窗样式 ================= */
.modal-backdrop {
  position: fixed; top: 0; left: 0; right: 0; bottom: 0;
  background: rgba(15, 23, 42, 0.4);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
  display: flex; align-items: center; justify-content: center;
  z-index: 9999;
  padding: 20px;
}
.modal-panel {
  background: #ffffff;
  width: 100%;
  max-width: 480px;
  border-radius: 20px;
  box-shadow: 0 25px 50px -12px rgba(0, 0, 0, 0.25);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.modal-header {
  padding: 20px 24px;
  border-bottom: 1px solid #f1f5f9;
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: #f8fafc;
}
.modal-header h3 { margin: 0; font-size: 18px; color: #1e293b; font-weight: 800; }
.close-btn { background: none; border: none; font-size: 20px; color: #94a3b8; cursor: pointer; transition: color 0.2s; }
.close-btn:hover { color: #f43f5e; }

.modal-body { padding: 24px; max-height: 60vh; overflow-y: auto; }
.modal-body.text-content p { margin: 0 0 12px 0; line-height: 1.6; color: #475569; font-size: 14px; }
.notice-box {
  background: #fffbeb; padding: 12px 16px; border-radius: 12px;
  display: flex; gap: 10px; margin-bottom: 16px; align-items: flex-start;
}
.notice-box p { margin: 0 !important; color: #b45309; }
.path-text { background: #f1f5f9; padding: 12px; border-radius: 8px; font-family: monospace; font-size: 13px !important; }

.radio-list { display: flex; flex-direction: column; gap: 10px; }
.radio-item {
  display: flex; align-items: center; justify-content: space-between;
  padding: 14px 16px; border: 2px solid #e2e8f0; border-radius: 12px;
  cursor: pointer; transition: all 0.2s;
}
.radio-item:hover { border-color: #cbd5e1; background: #f8fafc; }
.radio-item.is-active { border-color: #f43f5e; background: #fff1f2; }
.radio-item input { display: none; }
.ver-text { font-weight: 700; color: #334155; font-size: 15px; }
.check-circle {
  width: 20px; height: 20px; border-radius: 50%; border: 2px solid #cbd5e1;
  position: relative; transition: all 0.2s;
}
.radio-item.is-active .check-circle {
  border-color: #f43f5e; background: #f43f5e;
}
.radio-item.is-active .check-circle::after {
  content: ""; position: absolute; top: 4px; left: 4px; width: 8px; height: 8px;
  background: white; border-radius: 50%;
}

.modal-footer {
  padding: 16px 24px;
  border-top: 1px solid #f1f5f9;
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  background: #f8fafc;
}
.modal-footer.center { justify-content: center; }
.btn-primary.mini { width: auto; padding: 10px 24px; font-size: 14px; }
.btn-primary.full { width: 100%; }
.btn-outline {
  width: auto; padding: 10px 24px; border-radius: 14px; background: white;
  border: 1px solid #cbd5e1; color: #475569; font-weight: 700; cursor: pointer; transition: 0.2s;
}
.btn-outline:hover { background: #f1f5f9; color: #0f172a; }

/* 中文注释：管理弹窗提供可换行的仓库列表和清晰表单，固定区分内置项与用户自定义项。 */
.repository-modal { max-width: 580px; max-height: calc(100dvh - 40px); }
/* 中文注释：头尾保持可见，仓库较多或窄屏时仅滚动正文，关闭和保存入口始终可达。 */
.repository-modal .modal-body { min-height: 0; overflow-y: auto; }
.repository-modal .modal-header, .repository-modal .modal-footer { flex-shrink: 0; }
.repository-list { display: flex; flex-direction: column; gap: 10px; }
.repository-item { display: flex; align-items: flex-start; gap: 12px; padding: 12px; border: 1px solid #e2e8f0; border-radius: 12px; }
.repository-item-content { flex: 1; min-width: 0; }
.repository-item-heading { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.repository-item-heading strong { color: #334155; font-size: 14px; overflow-wrap: anywhere; }
.repository-badge { background: #f1f5f9; color: #64748b; padding: 2px 6px; border-radius: 5px; font-size: 11px; white-space: nowrap; }
.repository-badge.is-selected { background: #e0f2fe; color: #0369a1; }
.repository-item-actions { display: flex; gap: 8px; flex-shrink: 0; }
.repository-item-actions button { border: none; background: #f8fafc; color: #2563eb; padding: 6px 8px; border-radius: 6px; cursor: pointer; font-size: 12px; }
.repository-item-actions .repository-delete { color: #dc2626; }
.repository-form { display: flex; flex-direction: column; gap: 8px; margin-top: 20px; padding-top: 16px; border-top: 1px solid #e2e8f0; }
.repository-form h4 { margin: 0 0 4px; color: #334155; font-size: 15px; }
.repository-form label { color: #475569; font-size: 13px; font-weight: 600; }
.repository-form input { min-width: 0; width: 100%; box-sizing: border-box; padding: 10px 12px; border: 1px solid #cbd5e1; border-radius: 10px; color: #334155; background: #fff; font: inherit; font-size: 14px; }
.repository-form input:disabled { background: #f1f5f9; }
.repository-form .repository-hint { margin-top: 0; }
.repository-form-error { margin: 0; font-size: 13px; color: #dc2626; line-height: 1.5; overflow-wrap: anywhere; }
.repository-form-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 6px; }
.repository-modal button:disabled, .repository-manage-btn:disabled { opacity: 0.5; cursor: not-allowed; }
/* 中文注释：禁用的提交按钮保留清晰对比度，避免淡色背景和透明度叠加后文字不可读。 */
.repository-form-actions .btn-primary:disabled { background: #cbd5e1; color: #475569; opacity: 1; box-shadow: none; }

/* ================= 动画与微交互 ================= */
.icon-spin { display: inline-block; }
.icon-spin.is-spinning { animation: spin 1s linear infinite; }
.pulse { animation: pulse 1.5s infinite; }

.btn-loader {
  width: 16px; height: 16px; border: 2px solid rgba(255,255,255,0.4);
  border-top-color: white; border-radius: 50%; animation: spin 0.8s linear infinite;
}

@keyframes spin { to { transform: rotate(360deg); } }
@keyframes pulse {
  0% { transform: scale(1); }
  50% { transform: scale(1.15); }
  100% { transform: scale(1); }
}
@keyframes bgPan {
  0% { background-position: 0% 50%; }
  50% { background-position: 100% 50%; }
  100% { background-position: 0% 50%; }
}
@keyframes progressStripes {
  from { background-position: 1rem 0; }
  to { background-position: 0 0; }
}

.animate-fade-in { animation: fadeIn 0.6s cubic-bezier(0.16, 1, 0.3, 1) forwards; }
.animate-pop-in { animation: popIn 0.4s cubic-bezier(0.16, 1, 0.3, 1) forwards; }
.animate-slide-down { animation: slideDown 0.3s ease-out forwards; }

@keyframes fadeIn {
  from { opacity: 0; transform: translateY(20px); }
  to { opacity: 1; transform: translateY(0); }
}
@keyframes popIn {
  from { opacity: 0; transform: scale(0.95) translateY(10px); }
  to { opacity: 1; transform: scale(1) translateY(0); }
}
@keyframes slideDown {
  from { opacity: 0; transform: translateY(-10px); }
  to { opacity: 1; transform: translateY(0); }
}

/* 响应式调整 */
@media (max-width: 600px) {
  /* 中文注释：窄屏把仓库管理按钮和列表操作换行，保证长地址与操作入口均可使用。 */
  .repository-picker-row { flex-wrap: wrap; }
  .repository-select { flex-basis: 100%; }
  .repository-manage-btn { width: 100%; }
  .repository-item { flex-wrap: wrap; }
  .repository-item-actions { width: 100%; justify-content: flex-end; }
  .repository-modal .modal-header, .repository-modal .modal-body, .repository-modal .modal-footer { padding: 16px; }
  .repository-form-actions { flex-wrap: wrap; }
  .repository-form-actions button { flex: 1; }
  .elegant-bg { padding: 20px 10px; }
  .glass-card { padding: 20px; }
  .card-header {
    align-items: flex-start;
    flex-wrap: wrap;
    gap: 12px;
  }
  .header-left {
    flex-wrap: wrap;
  }
  .version-chip {
    margin-left: auto;
  }
  .version-display {
    padding: 12px 10px;
    flex-direction: column;
    gap: 10px;
  }
  .v-card {
    width: 100%;
    min-width: auto;
  }
  .v-val {
    font-size: 14px;
    max-height: 2.8em;
    line-height: 1.4;
    word-break: break-word;
    white-space: normal;
  }
  .v-card.highlight .v-val {
    font-size: 16px;
  }
  .v-arrow {
    transform: rotate(90deg);
    padding: 4px 0;
  }
  .arrow-line { width: 15px; }
  .mod-text { font-size: 15px; }
  .action-row { gap: 8px; }
}
</style>

<style>
/* 液态玻璃更新页：深色背景与玻璃卡片保留版本、仓库和下载控件的原有排布。 */
html[data-theme="dark"] .elegant-bg,
html[data-theme="dark"] .repository-modal {
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: var(--abgi-bg);
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(59, 130, 246, 0.14);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.12);
  --abgi-warning: #fbbf24;
  --abgi-danger: #f87171;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .elegant-bg { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .elegant-bg :is(.glass-card, .module-block) {
  background: var(--abgi-surface); color: var(--abgi-text); border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow);
}

/* 条纹叠加在 ABGI 主题色上，保证进度与轨道有明显对比。 */
.dl-bar.abgi-bar { background-color: #f43f5e; }
/* 自绘浮层使用实体深色面板，传送到 body 的仓库弹窗沿用专属类。 */
html[data-theme="dark"] .elegant-bg .modal-panel,
html[data-theme="dark"] .repository-modal { background: var(--abgi-surface-solid); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.back-btn, .sponsor-tag, .version-chip, .mod-icon, .circle-btn, .repository-picker, .version-display, .v-card.highlight, .btn-secondary, .btn-bg-progress, .dl-progress-wrapper, .modal-header, .modal-footer, .notice-box, .path-text, .radio-item, .btn-outline, .repository-item, .repository-badge, .repository-item-actions button) {
  background: var(--abgi-surface-2); color: var(--abgi-text); border-color: var(--abgi-border); box-shadow: none;
}
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.repository-select, .repository-form input) { background: var(--abgi-field); color: var(--abgi-text); border-color: var(--abgi-field-border); }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.back-btn:hover, .circle-btn:hover, .btn-secondary:hover:not(:disabled), .radio-item:hover, .btn-outline:hover, .repository-item-actions button:hover) {
  background: var(--abgi-surface-hover); color: var(--abgi-accent-text); border-color: var(--abgi-field-border);
}
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.radio-item.is-active, .repository-badge.is-selected, .v-card.highlight, .mod-icon, .version-chip) { background: var(--abgi-accent-soft); color: var(--abgi-accent-text); border-color: var(--abgi-accent); }
/* 文字按主次层级呈现，错误和警告继续保留原有业务语义。 */
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.main-title, .mod-text, .v-val, .sponsor-tag .name, .repository-label, .modal-header h3, .modal-body.text-content p, .notice-box p, .ver-text, .dl-phase, .repository-item-heading strong, .repository-form h4, .repository-form label) { color: var(--abgi-text); }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.sub-title, .v-label, .v-arrow, .repository-address, .repository-hint, .dl-info, .close-btn) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .elegant-bg :is(.warning-text, .restart-retry) { color: var(--abgi-warning); }
html[data-theme="dark"] .elegant-bg .restart-status,
html[data-theme="dark"] .repository-modal .repository-item-actions button:not(.repository-delete) { color: var(--abgi-accent-text); }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.error-alert, .repository-form-error, .repository-delete) { color: var(--abgi-danger); }
html[data-theme="dark"] .elegant-bg .error-alert { background: var(--abgi-surface-2); border-left-color: var(--abgi-danger); }
/* 主操作和进度条使用系统蓝，禁用状态使用弱文字与次级面板。 */
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) .btn-primary { background: var(--abgi-accent); color: var(--abgi-text); box-shadow: none; }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) .btn-primary:hover:not(:disabled),
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) .btn-primary:active:not(:disabled) { background: var(--abgi-accent); box-shadow: 0 0 0 2px var(--abgi-accent-soft), var(--abgi-shadow); }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.btn-primary:disabled, .btn-secondary:disabled, .repository-select:disabled, .repository-form input:disabled, .repository-form-actions .btn-primary:disabled) { background: var(--abgi-surface-2); color: var(--abgi-text-muted); border-color: var(--abgi-separator); box-shadow: none; }
html[data-theme="dark"] .elegant-bg :is(.arrow-line, .dl-track, .elegant-divider) { background: var(--abgi-separator); }
html[data-theme="dark"] .elegant-bg .dl-bar { background: var(--abgi-accent); }
html[data-theme="dark"] .elegant-bg .stripes { background-image: none; }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(.modal-header, .modal-footer, .repository-form) { border-color: var(--abgi-separator); }
html[data-theme="dark"] .elegant-bg .check-circle { border-color: var(--abgi-field-border); }
html[data-theme="dark"] .elegant-bg .radio-item.is-active .check-circle { background: var(--abgi-accent); border-color: var(--abgi-accent); }
html[data-theme="dark"] .elegant-bg .radio-item.is-active .check-circle::after { background: var(--abgi-surface-solid); }
/* 遮罩只调整为深色，字段焦点继续使用现有交互。 */
html[data-theme="dark"] .elegant-bg .modal-backdrop,
html[data-theme="dark"] .modal-backdrop:has(> .repository-modal) { background: rgba(0, 0, 0, 0.55); }
html[data-theme="dark"] :is(.elegant-bg, .repository-modal) :is(input, select):focus-visible { outline-color: var(--abgi-accent); border-color: var(--abgi-accent); }
</style>
