<template>
  <div class="mys-sign-page">
    <header class="page-header">
      <div>
        <span class="eyebrow">ABGI · MYS ACCOUNT CENTER</span>
        <h1>米游社账户管理</h1>
        <!-- 国际服与国服共用角色面板、摩拉收益和原神每日签到入口。 -->
        <p>扫码添加账户，签到、角色和摩拉收益在这里统一管理。</p>
      </div>
      <div class="header-actions">
        <!-- 返回首页保持直接可见，常用导航无需展开更多菜单。 -->
        <a-button @click="router.push('/')"><HomeOutlined />返回首页</a-button>
        <a-button type="primary" @click="openAdd"><PlusOutlined />添加账户</a-button>
        <a-button type="primary" :loading="batchRunning || runStarting" :disabled="batchRunning || runStarting || !enabledAccounts.length" @click="startRun()">
          <PlayCircleOutlined />全部签到
        </a-button>
        <a-button :loading="loading" @click="loadAccounts"><ReloadOutlined />刷新</a-button>
        <!-- 次要页面操作集中到菜单，手机同样使用点击展开。 -->
        <a-dropdown :trigger="['click']">
          <a-button>更多<DownOutlined /></a-button>
          <template #overlay>
            <a-menu>
              <a-menu-item key="import" :disabled="legacyImporting" @click="openLegacyImport">导入旧配置</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
      </div>
    </header>

    <!-- 安全说明按需展开，凭据保存位置和同步边界仍可随时查看。 -->
    <details class="security-notice">
      <summary>账户安全说明</summary>
      <p>登录凭据保存在运行 ABGI 的设备上，由后端用于账户功能，账户卡片不展示凭据。手动同步 BetterGI 时，会将对应凭据写入其配置。</p>
      <p>请保护 ABGI 登录密码与配置文件，不要分享凭据或将管理页面直接暴露到公网。怀疑凭据泄露时，请更新米游社登录凭据，再通过“重新登录”保存。</p>
    </details>

    <a-alert
      v-if="batch"
      class="batch-panel"
      :type="batchAlertType"
      show-icon
      :message="batchTitle"
      :description="batch.summary || batchProgressText"
      :closable="!batchRunning"
      @close="clearFinishedBatch"
    >
      <template #action>
        <a-button size="small" @click="pollBatch">刷新状态</a-button>
      </template>
    </a-alert>

    <a-spin :spinning="loading">
      <a-empty v-if="!accounts.length && !loading" class="empty-state" description="还没有米游社账户">
        <a-button type="primary" @click="openAdd">添加第一个账号</a-button>
      </a-empty>

      <div v-else class="account-grid">
        <article v-for="account in accounts" :key="account.id" class="account-card" :class="{ disabled: !account.enabled && account.moraleEnabled === false }">
          <div class="account-head">
            <div class="account-avatar"><UserOutlined /></div>
            <div class="account-title">
              <h2>{{ account.name }}</h2>
              <!-- 账户平台与游戏区服分别展示，未标记平台的旧账户归入国服。 -->
              <a-tag>{{ isOverseas(account) ? '国际服 · HoYoLAB' : '国服 · 米游社' }}</a-tag>
              <span>账户 UID {{ account.uidMasked || '-' }}</span>
            </div>
            <a-tag :color="account.enabled ? 'green' : 'default'">{{ account.enabled ? '参与签到' : '不参与全部 / 定时签到' }}</a-tag>
          </div>

          <!-- 国际服固定为原神每日签到，国服按社区和游戏设置统计。 -->
          <div class="setting-summary">
            <div v-if="!isOverseas(account)">
              <span>社区任务</span>
              <strong>{{ account.settings.community.enabled ? `${account.settings.community.forumIds.length} 个讨论区` : '关闭' }}</strong>
            </div>
            <div>
              <span>游戏签到</span>
              <strong v-if="isOverseas(account)">原神每日签到</strong>
              <strong v-else>{{ account.settings.games.cnEnabled ? `${enabledGameCount(account)} 项` : '关闭' }}</strong>
            </div>
          </div>

          <!-- 每张账户卡片独立保存摩拉更新，开关覆盖该账户全部原神角色。 -->
          <div class="switch-row morale-switch-row">
            <a-tooltip title="控制此账户全部原神角色的定时和手动摩拉更新，开启后每 3 小时逐个更新。">
              <span>摩拉更新</span>
            </a-tooltip>
            <a-switch
              :checked="account.moraleEnabled !== false"
              :loading="moraleSaving[account.id]"
              :aria-label="`${account.name}的摩拉更新`"
              @change="setMoraleEnabled(account, $event)"
            />
          </div>

          <!-- 常态只展示摘要，异常和活动任务不藏在折叠区域内。 -->
          <div class="account-overview">
            <span>{{ rolesLoading[account.id] ? '正在读取角色…' : `${account.roles?.length || 0} 个原神角色` }}</span>
            <span>{{ moraleSummary(account.id) }}</span>
          </div>
          <div v-if="accountIssue(account)" class="account-issue" role="status">
            <span>{{ accountIssue(account) }}</span>
            <a-button v-if="roleRefreshErrors[account.id] || account.rolesError" type="link" size="small" :loading="rolesLoading[account.id]" @click="refreshRoles(account)">重试读取角色</a-button>
          </div>
          <details class="account-details">
            <summary>角色与同步详情</summary>
            <div class="role-summary">
              <span>原神角色</span>
              <small v-if="defaultAccount.selection?.accountId === account.id">后台角色：{{ maskRoleUID(defaultAccount.selection.uid) }} · {{ defaultAccount.identity?.role?.regionName || defaultAccount.selection.region }}（{{ defaultAccount.valid ? '系统已选定' : '暂不可用' }}）</small>
              <small v-if="!defaultAccount.valid">{{ maskRoleMessage(defaultAccount.message, defaultAccount.selection?.uid) || '系统将在角色读取成功后自动准备后台账户，无需手动设置。' }}</small>
              <template v-if="account.roles?.length">
                <a-tag v-for="role in account.roles" :key="`${role.uid}-${role.region}`">{{ role.nickname || '未命名角色' }} · {{ maskRoleUID(role.uid) }} · {{ role.regionName || role.region }}</a-tag>
              </template>
              <span v-else>暂无角色缓存</span>
              <small v-if="account.rolesUpdatedAt">刷新于 {{ formatTime(account.rolesUpdatedAt) }}</small>
              <a-alert v-if="account.rolesError" type="warning" show-icon :message="account.rolesError" />
            </div>

            <!-- 每个角色独立展示状态，失败原因和最近成功时间同时保留。 -->
            <div class="morale-status-list">
              <span class="morale-status-title">摩拉同步状态</span>
              <span v-if="moraleStatusError" class="morale-status-error">{{ moraleStatusError }}</span>
              <div v-for="job in moraleStatuses[account.id] || []" :key="`${job.uid}-${job.region}`" class="morale-status-item">
                <span>{{ job.uid ? `${maskRoleUID(job.uid)} · ${job.region}` : '账户角色刷新' }}</span>
                <a-tag :color="moraleStatusColor(job.result.status)">{{ moraleStatusText(job.result.status) }}</a-tag>
                <small v-if="job.uid">最近成功：{{ job.lastSuccessAt || '暂无成功记录' }}</small>
                <small v-if="job.result.status === 'running'">已读取 {{ job.result.remote_pages }} 页，新增 {{ job.result.inserted_records }} 条</small>
                <small v-if="job.result.message">{{ maskRoleMessage(job.result.message, job.uid) }}</small>
              </div>
              <small v-if="!moraleStatuses[account.id]?.length">暂无同步记录</small>
            </div>
          </details>

          <div class="last-run">
            <span>最近签到</span>
            <template v-if="account.lastRun">
              <a-tag :color="statusColor(account.lastRun.status)">{{ statusText(account.lastRun.status) }}</a-tag>
              <time>{{ formatTime(account.lastRun.finishedAt || account.lastRun.createdAt) }}</time>
            </template>
            <span v-else>暂无记录</span>
          </div>

          <div v-if="batchAccount(account.id)" class="current-run">
            <span>本次签到</span>
            <a-tag :color="statusColor(batchAccount(account.id).status)">{{ statusText(batchAccount(account.id).status) }}</a-tag>
            <span>{{ batchAccount(account.id).summary || '等待执行结果' }}</span>
          </div>

          <div class="card-actions">
            <a-button
              type="primary"
              :loading="isAccountRunning(account.id)"
              :disabled="account.credentialStatus !== 'ready' || batchRunning || runStarting"
              @click="startRun([account.id])"
            >签到</a-button>
            <a-button :disabled="isAccountRunning(account.id)" @click="openEdit(account)">设置</a-button>
            <a-dropdown :trigger="['click']">
              <a-button>更多<DownOutlined /></a-button>
              <template #overlay>
                <a-menu>
                  <a-menu-item key="login" :disabled="isAccountRunning(account.id)" @click="openCredentials(account)">重新登录</a-menu-item>
                  <a-menu-item key="logs" @click="openLogs(account)">签到日志</a-menu-item>
                  <a-menu-item key="roles" :disabled="rolesLoading[account.id]" @click="refreshRoles(account)">{{ rolesLoading[account.id] ? '正在读取角色…' : '刷新角色' }}</a-menu-item>
                  <a-menu-item v-if="!isOverseas(account)" key="bettergi" :disabled="betterGISaving[account.id]" @click="syncBetterGI(account)">同步 BetterGI</a-menu-item>
                  <a-menu-divider />
                  <a-menu-item key="delete" danger :disabled="isAccountRunning(account.id)" @click="confirmDelete(account)">删除账户</a-menu-item>
                </a-menu>
              </template>
            </a-dropdown>
          </div>
        </article>
      </div>
    </a-spin>

    <!-- 保存期间固定平台和目标；关闭后立即卸载扫码组件，停止旧会话。 -->
    <a-modal v-model:open="addOpen" title="添加账户" width="640px" :footer="null" :closable="!captureBusy" :mask-closable="!captureBusy" :keyboard="!captureBusy" destroy-on-close>
      <!-- 明确选择凭据所属平台，切换时重新创建输入组件并停止旧扫码轮询。 -->
      <div class="field-row">
        <label id="account-platform-label">账户平台</label>
        <a-radio-group v-model:value="newAccountPlatform" :disabled="captureBusy" aria-labelledby="account-platform-label">
          <a-radio-button value="cn">国服 · 米游社</a-radio-button>
          <a-radio-button value="os">国际服 · HoYoLAB</a-radio-button>
        </a-radio-group>
      </div>
      <details class="account-name-field">
        <summary>设置账户名称（可选）</summary>
        <a-input v-model:value="newAccountName" :disabled="captureBusy" aria-label="账户名称" maxlength="64" placeholder="留空自动命名，也可稍后修改" />
      </details>
      <MysCredentialCapture
        v-if="addOpen"
        :key="`${addCaptureKey}-${newAccountPlatform}`"
        :international="newAccountPlatform === 'os'"
        :save-credentials="createWithCredentials"
        submit-label="创建账户"
        allow-cookie-only
        temporary-qr
        @busy-change="captureBusy = $event"
      />
    </a-modal>

    <a-modal v-model:open="credentialOpen" :title="`重新登录 · ${credentialAccount?.name || ''}`" width="640px" :footer="null" :closable="!captureBusy" :mask-closable="!captureBusy" :keyboard="!captureBusy" destroy-on-close>
      <MysCredentialCapture
        v-if="credentialOpen && credentialAccount"
        :key="credentialCaptureKey"
        :international="isOverseas(credentialAccount)"
        :save-credentials="replaceCredentials"
        submit-label="保存登录信息"
        allow-cookie-only
        temporary-qr
        @busy-change="captureBusy = $event"
      />
    </a-modal>

    <a-modal v-model:open="editOpen" :title="`账户设置 · ${editingAccount?.name || ''}`" width="760px" @ok="saveSettings" :confirm-loading="saving" :closable="!saving" :mask-closable="!saving" :keyboard="!saving" :cancel-button-props="{ disabled: saving }">
      <div v-if="editForm" class="settings-form">
        <div class="field-row">
          <label>账号名称</label>
          <a-input v-model:value="editForm.name" maxlength="64" />
        </div>
        <!-- 国际服的签到内容固定，参与开关同样适用于全部和定时签到。 -->
        <div class="switch-row"><span>参与全部 / 定时签到</span><a-switch v-model:checked="editForm.enabled" /></div>
        <p class="settings-hint">关闭后仍可在账户卡片单独签到，摩拉更新由卡片上的开关独立控制。</p>

        <!-- 高级项仅折叠展示，打开和保存均不重置已有任务配置。 -->
        <details v-if="!isOverseas(editingAccount)" :key="editSession" :open="advancedOpen" class="advanced-settings" @toggle="advancedOpen = $event.target.open">
          <summary>高级设置 · 社区任务与游戏签到</summary>
          <section class="setting-section">
            <h3>米游社社区任务</h3>
            <div class="switch-grid">
              <label>总开关 <a-switch v-model:checked="editForm.community.enabled" /></label>
              <label>讨论区签到 <a-switch v-model:checked="editForm.community.checkin" /></label>
              <label>看帖 <a-switch v-model:checked="editForm.community.read" /></label>
              <label>点赞 <a-switch v-model:checked="editForm.community.like" /></label>
              <label>取消点赞 <a-switch v-model:checked="editForm.community.cancelLike" /></label>
              <label>分享 <a-switch v-model:checked="editForm.community.share" /></label>
            </div>
            <a-checkbox-group v-model:value="editForm.community.forumIds" class="option-grid">
              <a-checkbox v-for="option in forumOptions" :key="option.value" :value="option.value">{{ option.label }}</a-checkbox>
            </a-checkbox-group>
          </section>

          <section class="setting-section">
            <div class="section-title"><h3>游戏每日签到</h3><a-switch v-model:checked="editForm.games.cnEnabled" /></div>
            <div class="switch-grid games">
              <label v-for="option in gameOptions" :key="option.key">
                {{ option.label }} <a-switch v-model:checked="editForm.games[option.key]" />
              </label>
            </div>
          </section>
        </details>
      </div>
    </a-modal>

    <!-- 日志抽屉随手机视口收缩，避免固定桌面宽度裁切内容。 -->
    <a-drawer v-model:open="logsOpen" :title="`签到日志 · ${selectedAccount?.name || ''}`" width="min(720px, 100vw)">
      <a-spin :spinning="logsLoading">
        <a-empty v-if="!logs.length && !logsLoading" description="暂无签到日志" />
        <a-collapse v-else class="mys-account-log-list" accordion>
          <a-collapse-panel v-for="log in logs" :key="log.id">
            <template #header>
              <div class="log-heading">
                <a-tag :color="statusColor(log.status)">{{ statusText(log.status) }}</a-tag>
                <span>{{ formatTime(log.finishedAt || log.createdAt) }}</span>
                <span>{{ log.summary || '无摘要' }}</span>
              </div>
            </template>
            <pre>{{ log.output || log.summary || '没有输出' }}</pre>
          </a-collapse-panel>
        </a-collapse>
      </a-spin>
    </a-drawer>

    <a-modal v-model:open="legacyImportOpen" title="导入旧配置" :confirm-loading="legacyImporting" :closable="!legacyImporting" :mask-closable="!legacyImporting" :keyboard="!legacyImporting" :cancel-button-props="{ disabled: legacyImporting }" @ok="importLegacyAccounts">
      <a-spin :spinning="legacyImportLoading">
        <a-checkbox-group v-model:value="legacySources" class="import-options">
          <a-checkbox v-for="source in legacyPreview" :key="source.source" :value="source.source" :disabled="!source.available || source.alreadyExists">
            {{ source.label }} · {{ source.available ? (source.alreadyExists ? '已有同 UID 账户' : source.uidMasked) : source.message }}
          </a-checkbox>
        </a-checkbox-group>
      </a-spin>
      <p class="import-tip">导入只读取固定来源并按米游社 UID 去重，原文件不会被覆盖。</p>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { DownOutlined, HomeOutlined, PlayCircleOutlined, PlusOutlined, ReloadOutlined, UserOutlined } from '@ant-design/icons-vue'
import { useRouter } from 'vue-router'
import { apiMethods } from '@/utils/api'
import MysCredentialCapture from '@/components/mys-tool/MysCredentialCapture.vue'
import { notifyMysAccountsChanged, mysAccountsChangedKey } from '@/utils/mysAccountSelection'
import { maskRoleUID, maskRoleMessage } from '@/utils/mysPrivacy'

const router = useRouter()
const storageKey = 'mysSignActiveBatch'
const terminalStatuses = new Set(['success', 'partial', 'captcha', 'failed', 'interrupted'])
const accounts = ref([])
const loading = ref(false)
// 后台身份仅供详情展示，由服务端自动准备，浏览选择不会改变它。
const defaultAccount = ref({ valid: false, selection: {} })
// 登录、设置和日志各自固定目标，避免异步保存被另一弹窗的选择干扰。
const credentialAccount = ref(null)
const editingAccount = ref(null)
const editSession = ref(0)
const advancedOpen = ref(false)
const captureBusy = ref(false)
const runStarting = ref(false)
const roleRefreshErrors = reactive({})
const pendingRoleRefreshes = new Map() // 重新登录撞上旧角色请求时，排队再读取一次新凭据。
const betterGISaving = reactive({})
const saving = ref(false)
const addOpen = ref(false)
const editOpen = ref(false)
const credentialOpen = ref(false)
const logsOpen = ref(false)
const legacyImportOpen = ref(false)
const legacyImportLoading = ref(false)
const legacyImporting = ref(false)
const legacyPreview = ref([])
const legacySources = ref([])
const logsLoading = ref(false)
const logs = ref([])
const selectedAccount = ref(null)
const editForm = ref(null)
const newAccountName = ref('')
// 每次添加从国服开始，替换凭据使用账户原有平台。
const newAccountPlatform = ref('cn')
const isOverseas = account => account?.platform === 'os'
const addCaptureKey = ref(0)
const credentialCaptureKey = ref(0)
const batch = ref(null)
const rolesLoading = reactive({})
// 按账户记录保存状态，快速操作不同账户时各自展示加载状态和最终值。
const moraleSaving = reactive({})
// 独立轮询状态，避免高频重载账户列表干扰开关保存和编辑。
const moraleStatuses = ref({})
const moraleStatusError = ref('')
let moraleStatusTimer = null
let moraleStatusSequence = 0
const moraleStatusText = status => ({ queued: '排队中', running: '更新中', success: '成功', failed: '失败', limited: '限流', disabled: '已关闭', interrupted: '已中断', skipped: '已跳过' }[status] || '未知')
const moraleStatusColor = status => ({ queued: 'blue', running: 'processing', success: 'green', failed: 'red', limited: 'orange', interrupted: 'orange' }[status] || 'default')
const pollMoraleStatuses = async () => {
  const request = ++moraleStatusSequence
  try {
    const response = await apiMethods.getMysMoraleStatuses()
    if (disposed || request !== moraleStatusSequence) return
    moraleStatuses.value = response?.accounts || {}
    moraleStatusError.value = ''
  } catch {
    if (!disposed && request === moraleStatusSequence) moraleStatusError.value = '状态读取失败，正在重试；已有信息可能尚未更新'
  } finally {
    if (!disposed && request === moraleStatusSequence) moraleStatusTimer = setTimeout(pollMoraleStatuses, 3000)
  }
}
let pollTimer = null
let logsSequence = 0 // 快速打开不同账户日志时只接受最后一次响应。
let disposed = false

const forumOptions = [
  { label: '崩坏3', value: 1 }, { label: '原神', value: 2 },
  { label: '崩坏学园2', value: 3 }, { label: '未定事件簿', value: 4 },
  { label: '大别野', value: 5 }, { label: '崩坏：星穹铁道', value: 6 },
  { label: '绝区零', value: 8 }
]
const gameOptions = [
  { label: '原神', key: 'genshin' }, { label: '崩坏学园2', key: 'honkai2' },
  { label: '崩坏3', key: 'honkai3rd' }, { label: '未定事件簿', key: 'tearsOfThemis' },
  { label: '崩坏：星穹铁道', key: 'honkaiStarRail' }, { label: '绝区零', key: 'zenlessZoneZero' }
]

// 凭据就绪由后端按平台判定，国服与国际服共用批次状态。
const enabledAccounts = computed(() => accounts.value.filter((item) => item.enabled && item.credentialStatus === 'ready'))
const batchRunning = computed(() => Boolean(batch.value && !terminalStatuses.has(batch.value.status))) // 按钮状态始终为布尔值。
const activeAccountIDs = computed(() => new Set((batch.value?.accounts || [])
  .filter((item) => item.status === 'queued' || item.status === 'running')
  .map((item) => item.accountId)))
const batchAlertType = computed(() => ({ success: 'success', failed: 'error', partial: 'warning', captcha: 'warning', interrupted: 'warning' }[batch.value?.status] || 'info'))
const batchTitle = computed(() => batchRunning.value ? '签到批次正在执行' : `签到批次${statusText(batch.value?.status)}`)
const batchProgressText = computed(() => {
  const done = (batch.value?.accounts || []).filter((item) => terminalStatuses.has(item.status)).length
  return `已完成 ${done} / ${batch.value?.accountCount || 0} 个账号`
})

const clone = (value) => JSON.parse(JSON.stringify(value))
const formatTime = (value) => value ? new Date(value).toLocaleString() : '-'
const statusText = (status) => ({ queued: '排队中', running: '执行中', success: '成功', partial: '部分失败', captcha: '验证码', failed: '失败', interrupted: '已中断' }[status] || '未知')
const statusColor = (status) => ({ queued: 'blue', running: 'processing', success: 'green', partial: 'orange', captcha: 'gold', failed: 'red', interrupted: 'default' }[status] || 'default')
const enabledGameCount = (account) => gameOptions.filter((option) => account.settings.games[option.key]).length
const batchAccount = (id) => (batch.value?.accounts || []).find((item) => item.accountId === id)
const isAccountRunning = (id) => activeAccountIDs.value.has(id) || accounts.value.find((item) => item.id === id)?.running
const errorText = (error, fallback) => error?.message || error?.error || fallback

// 折叠详情之外保留活动进度与异常摘要，正常账户不堆叠逐角色记录。
const moraleSummary = (id) => {
  const jobs = moraleStatuses.value[id] || []
  const running = jobs.filter(job => ['queued', 'running'].includes(job.result.status))
  if (running.length) {
    const pages = running.reduce((total, job) => total + (job.result.remote_pages || 0), 0)
    return `摩拉更新中 · ${running.length} 项${pages ? ` · 已读取 ${pages} 页` : ''}`
  }
  if (!jobs.length) return '摩拉暂无同步记录'
  const failed = jobs.filter(job => ['failed', 'interrupted', 'limited'].includes(job.result.status)).length
  return failed ? `摩拉同步 ${failed} 项需关注` : `摩拉同步 · ${jobs.length} 项记录`
}
const accountIssue = (account) => {
  const issues = []
  if (roleRefreshErrors[account.id] || account.rolesError) issues.push(`角色读取未完成：${roleRefreshErrors[account.id] || account.rolesError}`)
  if (account.credentialStatus !== 'ready') issues.push(isOverseas(account) ? '签到信息不可用，请重新登录。' : '签到信息不完整，可重新登录或补充 SK。')
  const failed = (moraleStatuses.value[account.id] || []).find(job => ['failed', 'interrupted', 'limited'].includes(job.result.status))
  if (failed) issues.push(maskRoleMessage(failed.result.message || `摩拉同步${moraleStatusText(failed.result.status)}`, failed.uid))
  if (moraleStatusError.value) issues.push(moraleStatusError.value)
  const selection = defaultAccount.value.selection
  if (!defaultAccount.value.valid && defaultAccount.value.message && (selection?.accountId === account.id || (!selection?.accountId && accounts.value[0]?.id === account.id && account.roles?.length))) {
    issues.push(maskRoleMessage(defaultAccount.value.message, selection?.uid))
  }
  return issues.join('；')
}

// 列表请求与保存操作共用版本，旧 GET 不能覆盖刚成功保存的账户状态。
let accountsSequence = 0
const loadAccounts = async () => {
  const request = ++accountsSequence
  loading.value = true
  try {
    // 后台身份异常不能挡住账户列表，两个结果分别处理。
    const [accountResult, defaultResult] = await Promise.allSettled([apiMethods.getMysAccounts(), apiMethods.getMysDefaultAccount()])
    if (disposed || request !== accountsSequence) return
    if (accountResult.status === 'fulfilled') accounts.value = accountResult.value?.accounts || []
    else message.error(errorText(accountResult.reason, '读取账户失败'))
    defaultAccount.value = defaultResult.status === 'fulfilled'
      ? defaultResult.value || { valid: false, selection: {} }
      : { ...defaultAccount.value, valid: false, message: '后台账户状态暂时无法读取，请稍后刷新。' }
  } catch (error) {
    if (!disposed && request === accountsSequence) message.error(errorText(error, '读取账号失败'))
  } finally {
    if (!disposed && request === accountsSequence) loading.value = false
  }
}

// 只提交本账户的摩拉开关，等待成功后更新卡片，失败时保留服务端原值。
const setMoraleEnabled = async (account, enabled) => {
  if (moraleSaving[account.id]) return
  accountsSequence++
  loading.value = false
  moraleSaving[account.id] = true
  try {
    const response = await apiMethods.updateMysAccount(account.id, { moraleEnabled: enabled })
    if (disposed) return
    accountsSequence++ // 同时作废保存期间发出的、仍可能读到旧值的列表请求。
    loading.value = false
    const current = accounts.value.find(item => item.id === account.id)
    if (current) current.moraleEnabled = response?.account?.moraleEnabled ?? enabled
    notifyMysAccountsChanged()
    message.success(`${account.name}的摩拉更新已${enabled ? '开启' : '关闭'}`)
  } catch (error) {
    if (!disposed) message.error(errorText(error, '保存摩拉更新开关失败'))
  } finally {
    delete moraleSaving[account.id]
  }
}

const openAdd = () => {
  if (captureBusy.value) return
  captureBusy.value = false
  newAccountName.value = ''
  newAccountPlatform.value = 'cn'
  addCaptureKey.value += 1
  addOpen.value = true
}

// 保存成功先显示账户，再独立刷新角色；刷新失败不会重放已消费的登录票据。
const showSavedAccount = (account) => {
  accountsSequence++
  loading.value = false
  const index = accounts.value.findIndex(item => item.id === account.id)
  if (index < 0) accounts.value.push(account)
  else accounts.value[index] = { ...accounts.value[index], ...account }
  notifyMysAccountsChanged()
}
const createWithCredentials = async (loginResult) => {
  const session = addCaptureKey.value
  const platform = newAccountPlatform.value
  const response = await apiMethods.createMysAccount({
    name: newAccountName.value.trim(), platform,
    ...(typeof loginResult === 'string' ? { loginResult } : loginResult)
  })
  if (disposed || session !== addCaptureKey.value || platform !== newAccountPlatform.value) return
  addOpen.value = false
  captureBusy.value = false
  const account = response?.account
  if (account?.id) {
    showSavedAccount(account)
    message.success('账户已添加，正在读取角色')
    void refreshRoles(account, true)
  } else {
    // 保存已成功但响应缺少公开账户信息时，只重新读取列表，不再次创建。
    message.success('账户已保存，请刷新列表查看')
    notifyMysAccountsChanged()
  }
}

// 打开旧配置导入预览，只展示脱敏身份和可用状态。
const openLegacyImport = async () => {
  if (legacyImporting.value) return
  legacyImportOpen.value = true
  legacyImportLoading.value = true
  try {
    const response = await apiMethods.getMysLegacyImportPreview()
    if (disposed || !legacyImportOpen.value) return
    legacyPreview.value = response?.sources || []
    legacySources.value = legacyPreview.value.filter((item) => item.available && !item.alreadyExists).map((item) => item.source)
  } catch (error) {
    if (!disposed) message.error(errorText(error, '读取旧配置失败'))
  } finally {
    legacyImportLoading.value = false
  }
}

// 只导入用户勾选的来源，并刷新账户卡片中的角色缓存状态。
const importLegacyAccounts = async () => {
  if (legacyImporting.value) return
  if (!legacySources.value.length) {
    message.warning('请选择至少一个可用来源')
    return
  }
  legacyImporting.value = true
  try {
    const response = await apiMethods.importMysLegacyAccounts([...legacySources.value])
    if (disposed) return
    notifyMysAccountsChanged()
    legacyImportOpen.value = false
    await loadAccounts()
    if (disposed) return
    const skipped = response?.skipped || []
    message.success(skipped.length ? `已导入 ${response?.accounts?.length || 0} 个账户；${skipped.join('；')}` : '旧配置导入完成')
    // 按返回列表逐个刷新，复用账户级错误提示，避免导入成功后被角色错误误报。
    for (const account of response?.accounts || []) {
      if (disposed) break
      await refreshRoles(account, true)
    }
  } catch (error) {
    if (!disposed) message.error(errorText(error, '导入旧配置失败'))
  } finally {
    legacyImporting.value = false
  }
}

// 重新登录固定原平台与账户，保存期间禁止重复打开或切换目标。
const openCredentials = (account) => {
  if (captureBusy.value || isAccountRunning(account.id)) return
  credentialAccount.value = account
  credentialCaptureKey.value += 1
  captureBusy.value = false
  credentialOpen.value = true
}

const replaceCredentials = async (loginResult) => {
  const account = credentialAccount.value
  const session = credentialCaptureKey.value
  const response = await apiMethods.updateMysAccountCredentials(account.id, loginResult)
  if (disposed || session !== credentialCaptureKey.value) return
  credentialOpen.value = false
  captureBusy.value = false
  const savedAccount = response?.account || account
  showSavedAccount(savedAccount)
  message.success('登录信息已更新，正在读取角色')
  void refreshRoles(savedAccount, true)
}

// 角色读取与凭据保存独立，失败提示保留在卡片上且不会清空已有角色。
const refreshRoles = async (account, automatic = false) => {
  if (disposed) return
  if (rolesLoading[account.id]) {
    if (automatic) pendingRoleRefreshes.set(account.id, account)
    return
  }
  rolesLoading[account.id] = true
  delete roleRefreshErrors[account.id]
  try {
    const response = await apiMethods.refreshMysAccountRoles(account.id)
    if (disposed) return
    accountsSequence++
    loading.value = false
    const current = accounts.value.find(item => item.id === account.id)
    if (current) {
      current.roles = response?.roles || []
      current.rolesUpdatedAt = response?.updatedAt
      current.rolesError = ''
    }
    notifyMysAccountsChanged()
    if (!automatic) message.success(`已刷新“${account.name}”的原神角色`)
  } catch (error) {
    if (disposed || pendingRoleRefreshes.has(account.id)) return
    roleRefreshErrors[account.id] = (account.roles || []).reduce((text, role) => maskRoleMessage(text, role.uid), errorText(error, '角色读取失败'))
    if (!automatic) message.error(roleRefreshErrors[account.id])
  } finally {
    delete rolesLoading[account.id]
    const pending = pendingRoleRefreshes.get(account.id)
    pendingRoleRefreshes.delete(account.id)
    if (pending && !disposed) void refreshRoles(pending, true)
  }
}

// BetterGI 同步仍需显式操作，同一账户提交期间不重复写入。
const syncBetterGI = async (account) => {
  if (betterGISaving[account.id]) return
  betterGISaving[account.id] = true
  try {
    await apiMethods.syncMysAccountBetterGI(account.id)
    if (!disposed) message.success(`已同步“${account.name}”的登录信息到 BetterGI`)
  } catch (error) {
    if (!disposed) message.error(errorText(error, '同步 BetterGI 失败'))
  } finally {
    delete betterGISaving[account.id]
  }
}

const openEdit = (account) => {
  if (saving.value || isAccountRunning(account.id)) return
  editingAccount.value = account
  editSession.value++
  advancedOpen.value = false
  // HoYoLAB 使用原神每日签到，表单只装载该平台可以修改的字段。
  editForm.value = { name: account.name, enabled: account.enabled }
  if (!isOverseas(account)) Object.assign(editForm.value, clone(account.settings))
  editOpen.value = true
}

const saveSettings = async () => {
  if (saving.value || !editForm.value || !editingAccount.value) return
  const account = editingAccount.value
  if (!editForm.value.name.trim()) {
    message.warning('请输入账号名称')
    return
  }
  const domestic = !isOverseas(account)
  if (domestic && editForm.value.community.enabled && editForm.value.community.checkin && !editForm.value.community.forumIds.length) {
    advancedOpen.value = true
    message.warning('请展开高级设置，为讨论区签到至少选择一个讨论区')
    return
  }
  saving.value = true
  try {
    // 国际服仅提交名称和参与开关，国服另外提交社区任务与游戏选择。
    const changes = { name: editForm.value.name.trim(), enabled: editForm.value.enabled }
    if (domestic) Object.assign(changes, { community: editForm.value.community, games: editForm.value.games })
    await apiMethods.updateMysAccount(account.id, clone(changes))
    if (disposed) return
    notifyMysAccountsChanged()
    editOpen.value = false
    await loadAccounts()
    if (!disposed) message.success('账号设置已保存')
  } catch (error) {
    if (!disposed) message.error(errorText(error, '保存失败'))
  } finally {
    saving.value = false
  }
}

const confirmDelete = (account) => Modal.confirm({
  title: `删除账号“${account.name}”？`,
  content: '将删除账户登录信息、角色映射和签到日志，原神面板缓存与摩拉历史保留。若后台正在使用此账户，删除成功后会自动选取其他可用账户。',
  okText: '删除', okType: 'danger', cancelText: '取消',
  onOk: async () => {
    try {
      await apiMethods.deleteMysAccount(account.id)
      notifyMysAccountsChanged()
      await loadAccounts()
      message.success('账号已删除')
    } catch (error) {
      message.error(errorText(error, '删除账号失败'))
      throw error
    }
  }
})

const schedulePoll = () => {
  if (disposed) return // 页面已离开时不再恢复旧签到批次轮询。
  if (pollTimer) clearTimeout(pollTimer)
  if (batchRunning.value) pollTimer = setTimeout(pollBatch, 2000)
}

const pollBatch = async () => {
  if (disposed) return
  const id = batch.value?.id || localStorage.getItem(storageKey)
  if (!id) return
  try {
    const response = await apiMethods.getMysRun(id)
    if (disposed) return
    batch.value = response?.batch || null
    if (batchRunning.value) {
      schedulePoll()
    } else {
      localStorage.removeItem(storageKey)
      await loadAccounts()
    }
  } catch (error) {
    if (disposed) return
    if (!error?.statusCode) {
      batch.value ||= { id, status: 'running', accounts: [] }
      schedulePoll()
      return
    }
    localStorage.removeItem(storageKey)
    batch.value = null
    message.error(errorText(error, '读取签到批次失败'))
  }
}

// 提交阶段也锁住入口，防止批次编号返回前重复点击。
const startRun = async (accountIds) => {
  if (runStarting.value || batchRunning.value) return
  runStarting.value = true
  try {
    const response = await apiMethods.startMysRun(accountIds)
    const targetIDs = accountIds?.length ? accountIds : enabledAccounts.value.map((item) => item.id)
    localStorage.setItem(storageKey, response.batchId)
    if (disposed) return
    batch.value = {
      id: response.batchId,
      status: response.status,
      accounts: targetIDs.map((accountId) => ({ accountId, status: 'queued', summary: '' })),
      accountCount: targetIDs.length
    }
    await pollBatch()
    if (!disposed) message.success('签到任务已启动')
  } catch (error) {
    if (error?.activeBatchId) {
      localStorage.setItem(storageKey, error.activeBatchId)
      if (disposed) return
      batch.value = { id: error.activeBatchId, status: 'running', accounts: [] }
      await pollBatch()
    }
    if (!disposed) message.error(errorText(error, '签到任务启动失败'))
  } finally {
    runStarting.value = false
  }
}

const openLogs = async (account) => {
  const request = ++logsSequence
  selectedAccount.value = account
  logs.value = []
  logsOpen.value = true
  logsLoading.value = true
  try {
    const response = await apiMethods.getMysAccountLogs(account.id)
    if (disposed || request !== logsSequence) return
    logs.value = response?.logs || []
  } catch (error) {
    if (disposed || request !== logsSequence) return
    message.error(errorText(error, '读取日志失败'))
  } finally {
    if (!disposed && request === logsSequence) logsLoading.value = false
  }
}

const clearFinishedBatch = () => {
  if (!batchRunning.value) batch.value = null
}

// 其他标签页的增删改和开关保存都重新读取服务端，当前页也接收同名事件。
const handleAccountStorage = event => {
  if (event.key === mysAccountsChangedKey || event.key === null) loadAccounts()
}
onMounted(async () => {
  window.addEventListener('storage', handleAccountStorage)
  window.addEventListener(mysAccountsChangedKey, loadAccounts)
  pollMoraleStatuses()
  await loadAccounts()
  if (localStorage.getItem(storageKey)) await pollBatch()
})

onBeforeUnmount(() => {
  disposed = true
  pendingRoleRefreshes.clear()
  accountsSequence++
  moraleStatusSequence++
  if (moraleStatusTimer) clearTimeout(moraleStatusTimer)
  window.removeEventListener('storage', handleAccountStorage)
  window.removeEventListener(mysAccountsChangedKey, loadAccounts)
  logsSequence++
  if (pollTimer) clearTimeout(pollTimer)
})
</script>

<style scoped>
.mys-sign-page { min-height: 100vh; padding: 28px; color: #403747; background: radial-gradient(circle at top left, #fff7fb 0, #f5ecff 42%, #edf6ff 100%); }
.page-header { display: flex; justify-content: space-between; gap: 24px; align-items: flex-end; max-width: 1480px; margin: 0 auto 22px; padding: 26px; border: 1px solid rgba(255,255,255,.8); border-radius: 24px; background: rgba(255,255,255,.72); box-shadow: 0 18px 50px rgba(83,61,112,.12); backdrop-filter: blur(18px); }
.eyebrow { color: #a64d79; font-size: 12px; font-weight: 800; letter-spacing: .16em; }
h1 { margin: 6px 0; font-size: clamp(28px, 4vw, 44px); }
.page-header p { margin: 0; color: #776b7d; }
.header-actions, .card-actions { display: flex; gap: 9px; flex-wrap: wrap; }
.batch-panel { max-width: 1480px; margin: 0 auto 20px; border-radius: 16px; }
/* 安全说明与账户卡片区域对齐，长文在手机端自然换行。 */
.security-notice { max-width: 1480px; margin: 0 auto 20px; padding: 12px 18px; border-radius: 16px; color: #776b7d; background: rgba(255,255,255,.6); font-size: 13px; }
.security-notice p { margin: 0; line-height: 1.7; overflow-wrap: anywhere; }
.security-notice p + p { margin-top: 6px; }
/* 原生折叠支持键盘操作，展开后与正文留出间距。 */
summary { cursor: pointer; font-weight: 600; line-height: 1.7; }
details[open] > summary { margin-bottom: 12px; }
summary:focus-visible { outline: 2px solid #8d70e8; outline-offset: 4px; border-radius: 4px; }
.account-overview { display: flex; flex-wrap: wrap; gap: 6px 14px; margin-top: 18px; color: #807483; font-size: 13px; }
.account-details { margin-top: 12px; padding: 10px 12px; border-radius: 12px; background: #f8f6fb; font-size: 13px; color: #776b7d; }
.account-issue { display: grid; gap: 4px; margin-top: 10px; padding: 10px 12px; border-radius: 12px; background: #fff7e6; color: #8c601d; font-size: 13px; line-height: 1.65; overflow-wrap: anywhere; }
.account-issue > .ant-btn { justify-self: start; height: auto; padding: 0; white-space: normal; text-align: left; }
.account-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(360px, 1fr)); gap: 18px; max-width: 1480px; margin: 0 auto; }
/* 账户卡允许缩到网格列宽，角色标签的长文本不能撑开整张手机页面。 */
.account-card { min-width: 0; padding: 22px; border: 1px solid rgba(255,255,255,.9); border-radius: 22px; background: rgba(255,255,255,.86); box-shadow: 0 14px 38px rgba(76,55,98,.1); }
.account-card.disabled { opacity: .72; }
.account-head { display: flex; align-items: center; gap: 13px; }
.account-avatar { width: 46px; height: 46px; display: grid; place-items: center; border-radius: 15px; color: white; font-size: 21px; background: linear-gradient(135deg, #e76eaa, #8d70e8); }
.account-title { min-width: 0; flex: 1; }
.account-title h2 { margin: 0 0 3px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 19px; }
.account-title span, .last-run, .setting-summary span { color: #807483; font-size: 13px; }
/* 凭据展示行移除后，由功能区域自身保留与账户标题的间距。 */
.setting-summary { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin-top: 20px; }
.setting-summary div { display: grid; gap: 4px; padding: 12px; border-radius: 12px; background: #f5f3fb; }
.role-summary { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-top: 14px; color: #807483; font-size: 13px; }
.role-summary small { width: 100%; color: #9b8da0; }
.role-summary :deep(.ant-tag) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
.last-run { min-height: 32px; display: flex; align-items: center; gap: 9px; margin: 14px 0; }
.current-run { display: flex; align-items: center; gap: 9px; margin: -4px 0 14px; padding: 10px 12px; border-radius: 12px; color: #6e6075; background: #f1f7ff; font-size: 13px; }
.current-run span:last-child { min-width: 0; overflow-wrap: anywhere; }
.card-actions { padding-top: 14px; border-top: 1px solid #eee7f0; }
.empty-state { max-width: 800px; margin: 80px auto; padding: 70px; border-radius: 24px; background: rgba(255,255,255,.8); }
.account-name-field, .field-row { display: grid; gap: 8px; margin-bottom: 18px; }
.account-name-field label, .field-row label { font-weight: 700; }
.account-name-field { color: #807483; font-size: 13px; }
.settings-form { display: grid; gap: 17px; }
.settings-hint { margin: -6px 0 0; color: #807483; line-height: 1.7; font-size: 13px; }
.advanced-settings > summary { color: #776b7d; }
.advanced-settings .setting-section + .setting-section { margin-top: 16px; }
.switch-row, .section-title { display: flex; align-items: center; justify-content: space-between; }
/* 账户开关沿用卡片的横向布局，手机端也保留完整标签和操作区域。 */
.morale-switch-row { gap: 12px; margin-top: 14px; }
/* 角色状态在窄屏换行，错误原因完整展示，不扩大卡片宽度。 */
.morale-status-list { display: grid; gap: 8px; margin-top: 14px; font-size: 13px; color: #807483; }
.morale-status-title { font-weight: 700; }
.morale-status-item { display: flex; gap: 6px; flex-wrap: wrap; padding: 9px; background: #f7f5fb; border-radius: 10px; overflow-wrap: anywhere; }
.morale-status-item small { width: 100%; }
.morale-status-error { color: #ad6800; }
.setting-section { padding: 18px; border-radius: 16px; background: #faf7fc; }
.setting-section h3 { margin: 0 0 15px; }
.switch-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 14px; }
.switch-grid label { display: flex; justify-content: space-between; align-items: center; gap: 10px; }
.option-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; margin-top: 18px; }
.log-heading { display: flex; align-items: center; gap: 10px; min-width: 0; }
/* 折叠标题的长摘要在可用空间内省略，完整原因仍可展开读取。 */
.mys-account-log-list :deep(.ant-collapse-header-text) { min-width: 0; overflow: hidden; }
.log-heading span:last-child { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.log-heading > span:nth-last-child(2) { flex-shrink: 0; white-space: nowrap; }
.import-options { display: grid; gap: 14px; }
.import-tip { margin: 18px 0 0; color: #807483; }
pre { max-height: 440px; overflow: auto; white-space: pre-wrap; word-break: break-word; padding: 16px; border-radius: 12px; color: #eedeef; background: #2c2630; font: 12px/1.7 Consolas, monospace; }
@media (max-width: 900px) {
  .page-header { align-items: flex-start; flex-direction: column; }
  .switch-grid, .option-grid { grid-template-columns: repeat(2, 1fr); }
}
@media (max-width: 600px) {
  .mys-sign-page { padding: 14px; }
  .account-grid { grid-template-columns: minmax(0, 1fr); }
  .account-card { padding: 17px; }
  /* 手机操作区和摘要自然换行，不依赖固定弹窗宽度隐藏内容。 */
  .page-header { padding: 18px; gap: 18px; }
  .header-actions { width: 100%; }
  .header-actions > .ant-btn { flex: 1 1 auto; }
  .last-run, .current-run { flex-wrap: wrap; }
  .empty-state { padding: 40px 18px; margin: 30px auto; }
  /* 手机把参与签到标记放到名称下方，保留完整名称和操作入口。 */
  .account-head { display: grid; grid-template-columns: 46px minmax(0, 1fr); }
  .account-head > .ant-tag { grid-column: 2; justify-self: start; white-space: normal; }
  .setting-summary, .switch-grid, .option-grid { grid-template-columns: 1fr; }
}
</style>

<style>
/* 液态玻璃：页面采用深色渐变，账户卡采用半透明玻璃面板。 */
html[data-theme="dark"] .mys-sign-page,
html[data-theme="dark"] .ant-modal:has(.account-name-field, .settings-form, .import-options),
html[data-theme="dark"] .ant-drawer:has(.mys-account-log-list) {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .mys-sign-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .mys-sign-page :is(.page-header, .account-card, .security-notice, .empty-state) {
  background: var(--abgi-surface) !important;
  color: var(--abgi-text);
  border-color: var(--abgi-border) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
}
html[data-theme="dark"] .mys-sign-page :is(.account-avatar, .account-details, .account-issue, .setting-summary div, .current-run, .morale-status-item) { background: var(--abgi-surface-2); color: var(--abgi-text); }
html[data-theme="dark"] .mys-sign-page .card-actions { border-color: var(--abgi-border); }
html[data-theme="dark"] .mys-sign-page :is(.eyebrow, .page-header p, .account-overview, .account-title span, .last-run, .setting-summary span, .role-summary, .role-summary small, .morale-status-list, .morale-status-error) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .mys-sign-page :is(h1, h2, strong, summary) { color: var(--abgi-text); }
html[data-theme="dark"] .mys-sign-page summary:focus-visible { outline-color: var(--abgi-text); }
/* 通过现有表单内容识别传送到页面外的签到弹窗，不影响其他页面弹层。 */
html[data-theme="dark"] .ant-modal:has(.account-name-field, .settings-form, .import-options) :is(.account-name-field, .settings-hint, .advanced-settings > summary, .import-tip) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .ant-modal:has(.settings-form) :is(.settings-form, .setting-section h3, .switch-grid label) { color: var(--abgi-text); }
html[data-theme="dark"] .ant-modal:has(.settings-form) .setting-section { background: var(--abgi-surface-2); }
/* 签到日志抽屉中的折叠面板、日志正文与空状态使用深色表面。 */
html[data-theme="dark"] .ant-drawer:has(.mys-account-log-list) :is(.ant-collapse, .ant-collapse-item, .ant-collapse-content, .ant-collapse-header, pre) {
  background: var(--abgi-surface-2);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
}
html[data-theme="dark"] .mys-account-log-list pre { background: var(--abgi-surface-2); color: var(--abgi-text); }
/* 签到区域及其专属弹窗的控件覆盖默认浅底，保留禁用状态的可辨识度。 */
html[data-theme="dark"] :is(.mys-sign-page, .ant-modal:has(.account-name-field, .settings-form, .import-options), .ant-drawer:has(.mys-account-log-list)) :is(.ant-btn, .ant-input, .ant-input-affix-wrapper, .ant-select-selector, .ant-tag, .ant-alert) {
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
  border-color: var(--abgi-field-border) !important;
  box-shadow: none;
}
html[data-theme="dark"] :is(.mys-sign-page, .ant-modal:has(.account-name-field, .settings-form, .import-options), .ant-drawer:has(.mys-account-log-list)) :is(.ant-btn:hover, .ant-btn:focus-visible) { border-color: var(--abgi-accent-text) !important; }
html[data-theme="dark"] :is(.mys-sign-page, .ant-modal:has(.account-name-field, .settings-form, .import-options), .ant-drawer:has(.mys-account-log-list)) :is(.ant-btn:disabled, .ant-empty-description, .ant-select-selection-placeholder) { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] :is(.mys-sign-page, .ant-modal:has(.account-name-field, .settings-form, .import-options), .ant-drawer:has(.mys-account-log-list)) :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-form-item-label > label) { color: var(--abgi-text); }
/* 签到控件使用深色输入底，浮层采用实色背景保证正文清晰。 */
html[data-theme="dark"] :is(.mys-sign-page, .ant-modal:has(.account-name-field, .settings-form, .import-options)) :is(.ant-input, .ant-input-affix-wrapper, .ant-select-selector) { background: var(--abgi-field) !important; border-color: var(--abgi-field-border) !important; color: var(--abgi-text) !important; }
/* 主操作使用系统蓝强调，悬停保留清晰的系统蓝边线。 */
html[data-theme="dark"] :is(.mys-sign-page, .ant-modal:has(.account-name-field, .settings-form, .import-options)) .ant-btn-primary:not(:disabled) { background: var(--abgi-accent) !important; border-color: var(--abgi-accent) !important; color: var(--abgi-text) !important; }
/* 仅覆盖签到专属弹窗与日志抽屉的深色实体表面背景。 */
html[data-theme="dark"] .ant-modal:has(.account-name-field, .settings-form, .import-options) :is(.ant-modal-content, .ant-modal-header), html[data-theme="dark"] .ant-drawer:has(.mys-account-log-list) :is(.ant-drawer-content, .ant-drawer-header) { background: var(--abgi-surface-solid) !important; border-color: var(--abgi-border) !important; color: var(--abgi-text) !important; }
</style>
