<template>
  <div class="session-actions-page">
    <header class="page-header">
      <div class="header-main">
        <a-tooltip title="返回 1Remote">
          <a-button class="icon-button" type="text" shape="circle" aria-label="返回 1Remote" @click="router.push('/OneRemote')">
            <template #icon><ArrowLeftOutlined /></template>
          </a-button>
        </a-tooltip>
        <div>
          <h1>预定程序</h1>
          <div class="header-meta">
            <a-tag :color="statusTagColor">{{ statusLabel }}</a-tag>
          </div>
        </div>
      </div>
      <a-tooltip title="刷新">
        <a-button class="icon-button" shape="circle" aria-label="刷新预定程序数据" :loading="loading" @click="loadAll">
          <template #icon><ReloadOutlined /></template>
        </a-button>
      </a-tooltip>
    </header>

    <a-alert
      v-if="statusLoaded && !status.enabled"
      type="warning"
      show-icon
      class="feature-alert"
      message="预定程序功能当前不可用"
      :description="status.reason || '请启用 session_actions_enabled，并确认内置 RDP 与管理员认证配置满足要求。'"
    />

    <section class="launch-band">
      <div class="section-heading">
        <div>
          <h2>启动程序</h2>
          <span>{{ selectedProfileAccount }}</span>
        </div>
      </div>
      <div class="launch-controls">
        <div class="control-group">
          <label class="control-label" for="session-action-profile">RDP 档案</label>
          <a-select
            id="session-action-profile"
            v-model:value="launchForm.profileId"
            class="control-field"
            show-search
            option-filter-prop="label"
            aria-label="RDP 档案"
            placeholder="选择 RDP 档案"
            :options="profileOptions"
            :disabled="!status.enabled"
            :not-found-content="status.enabled ? '暂无可用档案' : '功能未启用'"
          />
        </div>
        <div class="control-group">
          <label class="control-label" for="session-action-template">预定程序</label>
          <a-select
            id="session-action-template"
            v-model:value="launchForm.actionId"
            class="control-field"
            show-search
            option-filter-prop="label"
            aria-label="预定程序"
            placeholder="选择预定程序"
            :options="actionOptions"
            :disabled="!status.enabled"
            :not-found-content="status.enabled ? '暂无已启用的程序' : '功能未启用'"
          />
        </div>
        <a-button class="launch-button" type="primary" :loading="launching" :disabled="!canLaunch" @click="launchAction">
          <template #icon><PlayCircleOutlined /></template>
          启动
        </a-button>
      </div>
      <p v-if="selectedActionDescription" class="action-description">{{ selectedActionDescription }}</p>
      <div v-if="activeRun" class="launch-result" role="status" aria-live="polite">
        <a-tag :color="runColor(activeRun.status)">{{ runLabel(activeRun.status) }}</a-tag>
        <span>{{ activeRun.actionName }} · {{ activeRun.profileName }}</span>
        <span v-if="activeRun.sessionId">Session {{ activeRun.sessionId }}</span>
        <span v-if="activeRun.errorCode" class="error-text">{{ runErrorText(activeRun) }}</span>
      </div>
    </section>

    <a-tabs v-model:activeKey="activeTab" class="workspace-tabs">
      <a-tab-pane key="runs" tab="运行记录">
        <section class="workspace-section">
          <a-table
            :columns="runColumns"
            :data-source="runs"
            :row-key="(record) => record.id"
            :loading="runsLoading"
            :pagination="runPagination"
            :locale="runTableLocale"
            :scroll="{ x: 980 }"
            size="middle"
            @change="onRunTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'target'">
                <div class="primary-cell">{{ record.actionName }}</div>
                <div class="secondary-cell">{{ record.profileName }} · {{ record.targetAccount }}</div>
              </template>
              <template v-else-if="column.key === 'status'">
                <a-tooltip :title="runErrorText(record)">
                  <a-tag :color="runColor(record.status)">{{ runLabel(record.status) }}</a-tag>
                </a-tooltip>
              </template>
              <template v-else-if="column.key === 'session'">
                {{ record.sessionId || '-' }}
              </template>
              <template v-else-if="column.key === 'time'">
                {{ formatTime(record.createdAt) }}
              </template>
            </template>
          </a-table>
        </section>
      </a-tab-pane>

      <a-tab-pane v-if="status.canManageTemplates" key="templates" tab="程序模板">
        <section class="workspace-section">
          <div class="section-heading template-heading">
            <div>
              <h2>本机模板</h2>
              <span>模板只能从当前电脑创建和修改</span>
            </div>
            <a-button type="primary" @click="openCreateTemplate">
              <template #icon><PlusOutlined /></template>
              新建模板
            </a-button>
          </div>
          <a-table
            :columns="templateColumns"
            :data-source="templates"
            :row-key="(record) => record.id"
            :loading="templatesLoading"
            :pagination="false"
            :locale="templateTableLocale"
            :scroll="{ x: 900 }"
            size="middle"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'name'">
                <div class="primary-cell">{{ record.name }}</div>
                <div class="secondary-cell">{{ programType(record) }}<template v-if="programTarget(record)">：{{ programTarget(record) }}</template></div>
                <div v-if="record.description" class="secondary-cell">{{ record.description }}</div>
              </template>
              <template v-else-if="column.key === 'path'">
                <a-tooltip :title="record.executablePath">
                  <span class="path-cell">{{ record.executablePath }}</span>
                </a-tooltip>
              </template>
              <template v-else-if="column.key === 'enabled'">
                <a-tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</a-tag>
              </template>
              <template v-else-if="column.key === 'actions'">
                <div class="row-actions">
                  <a-tooltip title="编辑">
                    <a-button class="table-icon-button" type="text" shape="circle" :aria-label="`编辑模板 ${record.name}`" @click="openEditTemplate(record)">
                      <template #icon><EditOutlined /></template>
                    </a-button>
                  </a-tooltip>
                  <a-tooltip title="删除">
                    <a-button class="table-icon-button" type="text" shape="circle" danger :aria-label="`删除模板 ${record.name}`" @click="confirmDeleteTemplate(record)">
                      <template #icon><DeleteOutlined /></template>
                    </a-button>
                  </a-tooltip>
                </div>
              </template>
            </template>
          </a-table>
        </section>
      </a-tab-pane>
    </a-tabs>

    <a-modal
      v-model:open="templateModalOpen"
      :title="editingTemplateId ? '编辑程序模板' : '新建程序模板'"
      :confirm-loading="templateSaving"
      width="680px"
      @ok="saveTemplate"
    >
      <a-form ref="templateFormRef" :model="templateForm" :rules="templateRules" layout="vertical">
        <div class="form-grid">
          <a-form-item label="名称" name="name"><a-input v-model:value="templateForm.name" :maxlength="128" /></a-form-item>
          <a-form-item label="状态"><a-switch v-model:checked="templateForm.enabled" aria-label="模板状态" checked-children="启用" un-checked-children="停用" /></a-form-item>
        </div>
        <a-form-item label="描述" name="description"><a-textarea v-model:value="templateForm.description" :maxlength="512" :rows="2" /></a-form-item>
        <a-form-item label="任务类型" name="kind">
          <a-select v-model:value="templateForm.kind" :options="taskTypes" aria-label="任务类型" />
        </a-form-item>
        <a-form-item :label="isBGIProgram(templateForm) ? 'BetterGI.exe 路径' : '程序路径'" name="executablePath">
          <a-input v-model:value="templateForm.executablePath" :placeholder="isBGIProgram(templateForm) ? '例如 C:\\BetterGI\\BetterGI.exe' : '填写 ABGI 或其他程序的 .exe 完整路径'" />
        </a-form-item>
        <BGITargetFields v-if="isBGIProgram(templateForm)" :kind="templateForm.kind" validated
          v-model:one-dragon-name="templateForm.oneDragonName" v-model:group-names="templateForm.groupNames" />
        <a-form-item label="工作目录" name="workingDirectory"><a-input v-model:value="templateForm.workingDirectory" placeholder="留空时使用程序所在目录" /></a-form-item>
        <a-form-item v-if="templateForm.kind === 'custom'" label="参数">
          <div class="argument-list">
            <div v-for="(_, index) in templateForm.arguments" :key="index" class="argument-row">
              <a-input v-model:value="templateForm.arguments[index]" :aria-label="`参数 ${index + 1}`" />
              <a-tooltip title="删除参数">
                <a-button class="argument-delete-button" type="text" shape="circle" danger :aria-label="`删除参数 ${index + 1}`" @click="templateForm.arguments.splice(index, 1)">
                  <template #icon><MinusCircleOutlined /></template>
                </a-button>
              </a-tooltip>
            </div>
            <a-button type="dashed" block @click="templateForm.arguments.push('')">
              <template #icon><PlusOutlined /></template>
              添加参数
            </a-button>
          </div>
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="reauthOpen"
      title="重新验证管理员身份"
      ok-text="验证并继续"
      cancel-text="取消"
      :confirm-loading="reauthLoading"
      @ok="reauthenticate"
      @cancel="cancelReauthentication"
    >
      <a-form :model="reauthForm" layout="vertical" @finish="reauthenticate">
        <a-form-item label="账号" name="username" required><a-input v-model:value="reauthForm.username" autocomplete="username" /></a-form-item>
        <a-form-item label="密码" name="password" required><a-input-password v-model:value="reauthForm.password" autocomplete="current-password" /></a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { message, Modal } from 'ant-design-vue'
import dayjs from 'dayjs'
import {
  ArrowLeftOutlined,
  DeleteOutlined,
  EditOutlined,
  MinusCircleOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  ReloadOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import BGITargetFields from '@/components/oneRemote/BGITargetFields.vue'
import { isBGIProgram, programLabel, programTarget, programType, taskTypes } from '@/composables/useSessionPrograms'

const route = useRoute()
const router = useRouter()
const status = reactive({ enabled: false, canManageTemplates: false, reason: '' })
const statusLoaded = ref(false)
const profiles = ref([])
const catalog = ref([])
const templates = ref([])
const runs = ref([])
const runTotal = ref(0)
const runPage = ref(1)
const runPageSize = ref(20)
const loading = ref(false)
const runsLoading = ref(false)
const templatesLoading = ref(false)
const launching = ref(false)
const activeTab = ref(route.query.tab === 'templates' ? 'templates' : 'runs')
const activeRun = ref(null)
const launchForm = reactive({ profileId: '', actionId: '' })
let pollTimer

const templateModalOpen = ref(false)
const templateSaving = ref(false)
const templateFormRef = ref()
const editingTemplateId = ref('')
const newTemplate = () => ({ name: '', description: '', kind: 'custom', executablePath: '', workingDirectory: '', arguments: [], oneDragonName: '', groupNames: [], enabled: true })
const templateForm = reactive(newTemplate())
const templateRules = {
  name: [{ required: true, message: '请输入模板名称' }],
  executablePath: [{ required: true, message: '请输入本机 .exe 绝对路径' }]
}

const reauthOpen = ref(false)
const reauthLoading = ref(false)
const reauthForm = reactive({ username: '', password: '' })
let pendingOperation

const profileOptions = computed(() => profiles.value.map((profile) => ({
  value: profile.id,
  label: `${profile.name} · ${profile.domain ? `${profile.domain}\\` : ''}${profile.username}`
})))
const actionOptions = computed(() => catalog.value.map((action) => ({ value: action.id, label: programLabel(action) })))
const canLaunch = computed(() => status.enabled && launchForm.profileId && launchForm.actionId && !launching.value)
const selectedProfileAccount = computed(() => profileOptions.value.find((item) => item.value === launchForm.profileId)?.label || '尚未选择档案')
const selectedActionDescription = computed(() => catalog.value.find((item) => item.id === launchForm.actionId)?.description || '')
const statusLabel = computed(() => statusLoaded.value ? (status.enabled ? '已启用' : '未启用') : '检查中')
const statusTagColor = computed(() => statusLoaded.value ? (status.enabled ? 'green' : 'default') : 'processing')
const runPagination = computed(() => ({ current: runPage.value, pageSize: runPageSize.value, total: runTotal.value, showSizeChanger: true }))
const runTableLocale = { emptyText: '暂无运行记录' }
const templateTableLocale = { emptyText: '暂无程序模板' }

const runColumns = [
  { title: '程序 / 账户', key: 'target', width: 320 },
  { title: '状态', key: 'status', width: 140 },
  { title: 'Session', key: 'session', width: 100 },
  { title: '操作者', dataIndex: 'operator', key: 'operator', width: 130 },
  { title: '请求时间', key: 'time', width: 180 }
]
const templateColumns = [
  { title: '模板', key: 'name', width: 260 },
  { title: '程序路径', key: 'path', width: 420 },
  { title: '状态', key: 'enabled', width: 100 },
  { title: '操作', key: 'actions', width: 110, fixed: 'right' }
]

const errorCode = (error) => error?.errorCode || error?.error_code || ''
const errorLabels = {
  ACTION_NOT_FOUND: '程序模板不存在或已停用',
  ACTION_ALREADY_RUNNING: '相同档案和程序已有启动流程',
  AMBIGUOUS_RDP_SESSION: '该账户存在多个可用 RDP 会话，无法确定目标',
  CONSOLE_SESSION_REJECTED: '目标账户正在控制台会话中使用，不能投递到 RDP',
  INVALID_ACTION_TEMPLATE: '程序模板无效，请检查程序路径、工作目录和参数',
  INVALID_REQUEST: '请求内容无效，请刷新页面后重试',
  LAUNCH_FAILED: '程序启动失败，请检查目标账户权限和任务计划程序状态',
  LAUNCH_UNCONFIRMED: '任务已提交，但无法确认程序是否启动',
  LOOPBACK_REQUIRED: '程序模板只能在 ABGI 所在电脑上管理',
  ORIGIN_MISMATCH: '当前页面来源与 ABGI 服务地址不一致',
  PROFILE_NOT_FOUND: 'RDP 档案不存在或已被删除',
  RATE_LIMITED: '启动过于频繁，请稍后再试',
  PROCESS_RESTARTED: 'ABGI 在启动流程完成前重新启动',
  SESSION_ACTIONS_DISABLED: '预定程序功能当前未启用',
  SESSION_CHANGED: '目标 RDP 会话已消失或切换了账户',
  SESSION_NOT_FOUND: '未找到目标账户的可用 RDP 会话',
  SESSION_START_TIMEOUT: '等待目标 RDP 会话超时',
  STRONG_CREDENTIALS_REQUIRED: '请先配置至少 12 个字符的非默认管理员密码',
  STATE_PERSISTENCE_FAILED: '无法安全保存启动状态，本次操作已中止',
  TASK_SCHEDULER_UNAVAILABLE: 'Windows 任务计划程序当前不可用'
}
const unwrap = (response) => response?.data ?? response ?? {}
const errorText = (error, fallback) => (errorCode(error) === 'INVALID_ACTION_TEMPLATE' && error?.error?.replace(/^invalid session action template: /, '')) || errorLabels[errorCode(error)] || error?.error || error?.message || fallback
const runErrorText = (run) => errorLabels[run?.errorCode] || run?.error || ''
const needsRecentAuth = (error) => ['RECENT_AUTH_REQUIRED', 'REAUTH_REQUIRED'].includes(errorCode(error))
const formatTime = (value) => value ? dayjs(value).format('YYYY-MM-DD HH:mm:ss') : '-'
const runLabel = (value) => ({
  queued: '已排队', starting_profile: '连接档案', waiting_for_session: '等待会话', registering: '注册任务',
  launching: '确认启动', launched: '已启动', launch_unconfirmed: '无法确认', failed: '失败'
}[value] || value || '未知')
const runColor = (value) => ({
  queued: 'default', starting_profile: 'processing', waiting_for_session: 'processing', registering: 'processing',
  launching: 'processing', launched: 'success', launch_unconfirmed: 'warning', failed: 'error'
}[value] || 'default')
const isTerminal = (value) => ['launched', 'launch_unconfirmed', 'failed'].includes(value)

const loadStatus = async () => {
  statusLoaded.value = false
  status.enabled = false
  status.canManageTemplates = false
  status.reason = ''
  try {
    const data = unwrap(await apiMethods.sessionActionsStatus())
    status.enabled = Boolean(data.enabled)
    status.canManageTemplates = Boolean(data.canManageTemplates)
    const reasonLabels = {
      SESSION_ACTIONS_DISABLED: '预定程序开关未启用',
      RDP_FEATURE_DISABLED: '内置 RDP 未启用',
      EMBEDDED_MODE_REQUIRED: '1Remote 当前不是内置模式',
      STRONG_CREDENTIALS_REQUIRED: '管理员密码必须至少 12 个字符，且不能使用默认值',
      TASK_SCHEDULER_UNAVAILABLE: 'Windows 任务计划程序当前不可用'
    }
    status.reason = (data.reasons || []).map((item) => reasonLabels[item] || item).join('；') || data.reason || data.blockReason || ''
  } finally {
    statusLoaded.value = true
  }
}
const loadProfiles = async () => { profiles.value = unwrap(await apiMethods.oneRemoteGetProfiles()) || [] }
const loadCatalog = async () => { catalog.value = unwrap(await apiMethods.sessionActionsCatalog()) || [] }
const loadRuns = async () => {
  runsLoading.value = true
  try {
    const data = unwrap(await apiMethods.sessionActionsRuns({ page: runPage.value, pageSize: runPageSize.value }))
    runs.value = data.items || data.list || (Array.isArray(data) ? data : [])
    runTotal.value = Number(data.total ?? runs.value.length)
  } finally { runsLoading.value = false }
}
const loadTemplates = async () => {
  if (!status.canManageTemplates) return
  templatesLoading.value = true
  try {
    await withRecentAuth(async () => {
      templates.value = unwrap(await apiMethods.sessionActionsTemplates()) || []
    })
  } finally { templatesLoading.value = false }
}
const loadAll = async () => {
  loading.value = true
  try {
    await loadStatus()
    if (status.enabled) {
      await Promise.all([loadProfiles(), loadCatalog(), loadRuns()])
    } else {
      profiles.value = []
      catalog.value = []
      runs.value = []
      runTotal.value = 0
      launchForm.profileId = ''
      launchForm.actionId = ''
    }
    if (!status.canManageTemplates) {
      templates.value = []
      if (activeTab.value === 'templates') activeTab.value = 'runs'
    }
    await loadTemplates()
    if (status.enabled) {
      if (launchForm.profileId && !profiles.value.some((profile) => profile.id === launchForm.profileId)) launchForm.profileId = ''
      if (launchForm.actionId && !catalog.value.some((action) => action.id === launchForm.actionId)) launchForm.actionId = ''
      const requestedProfileID = String(route.query.profileId || '')
      if (!launchForm.profileId && profiles.value.some((profile) => profile.id === requestedProfileID)) {
        launchForm.profileId = requestedProfileID
      }
    }
  } catch (error) {
    message.error(errorText(error, '加载预定程序失败'))
  } finally { loading.value = false }
}

const withRecentAuth = async (operation, onRetryError) => {
  try { return await operation() } catch (error) {
    if (!needsRecentAuth(error)) throw error
    pendingOperation = { run: operation, onError: onRetryError }
    reauthForm.password = ''
    reauthOpen.value = true
    return null
  }
}
const cancelReauthentication = () => {
  pendingOperation = undefined
  reauthForm.password = ''
}
const reauthenticate = async () => {
  if (reauthLoading.value) return
  if (!reauthForm.username.trim() || !reauthForm.password) {
    message.warning('请输入账号和密码')
    return
  }
  reauthLoading.value = true
  try {
    const response = await apiMethods.login(reauthForm.username.trim(), reauthForm.password)
    if (!response?.aBgiToken) throw response
    localStorage.setItem('aBgiToken', response.aBgiToken)
    reauthOpen.value = false
  } catch (error) {
    message.error(errorText(error, '身份验证失败'))
    return
  } finally {
    reauthLoading.value = false
  }

  const operation = pendingOperation
  pendingOperation = undefined
  reauthForm.password = ''
  if (operation) {
    try {
      await operation.run()
    } catch (error) {
      if (operation.onError) operation.onError(error)
      else message.error(errorText(error, '验证成功，但原操作执行失败'))
    }
  }
}

let pollGeneration = 0
const stopPolling = () => {
  pollGeneration += 1
  clearTimeout(pollTimer)
  pollTimer = undefined
}
const finishRun = async (run) => {
  launching.value = false
  try { await loadRuns() } catch (error) { message.error(errorText(error, '运行记录刷新失败')) }
  if (run.status === 'launched') {
    message.success('程序已在目标会话中启动')
  } else if (run.status === 'failed') {
    message.error(runErrorText(run) || '程序启动失败')
  } else {
    message.warning(runErrorText(run) || '无法确认程序是否已启动')
  }
}
const startPolling = (runID) => {
  stopPolling()
  const generation = pollGeneration
  const poll = async () => {
    try {
      const run = unwrap(await apiMethods.sessionActionsRunDetail(runID))
      if (generation !== pollGeneration) return
      activeRun.value = run
      if (isTerminal(run.status)) {
        await finishRun(run)
        return
      }
      pollTimer = setTimeout(poll, 1000)
    } catch (error) {
      if (generation !== pollGeneration) return
      launching.value = false
      message.error(errorText(error, '启动状态更新中断，请在运行记录中确认结果'))
      try { await loadRuns() } catch { /* The primary polling error is already visible. */ }
    }
  }
  void poll()
}
const handleLaunchError = (error) => {
  launching.value = false
  if (errorCode(error) === 'ACTION_ALREADY_RUNNING' && error.data?.id) {
    activeRun.value = error.data
    launching.value = true
    startPolling(error.data.id)
    message.warning('相同档案和程序正在启动，已切换到现有记录')
    return
  }
  message.error(errorText(error, '启动失败'))
}
const launchAction = async () => {
  const operation = async () => {
    launching.value = true
    try {
      const run = unwrap(await apiMethods.sessionActionsRun({ profileId: launchForm.profileId, actionId: launchForm.actionId }))
      activeRun.value = run
      startPolling(run.id)
      return run
    } catch (error) {
      launching.value = false
      throw error
    }
  }
  try {
    await withRecentAuth(operation, handleLaunchError)
  } catch (error) {
    handleLaunchError(error)
  }
}

const resetTemplateForm = () => Object.assign(templateForm, newTemplate())
const openCreateTemplate = () => {
  editingTemplateId.value = ''
  resetTemplateForm()
  templateFormRef.value?.clearValidate()
  templateModalOpen.value = true
}
const openEditTemplate = (record) => {
  editingTemplateId.value = record.id
  Object.assign(templateForm, newTemplate(), record, { kind: record.kind || 'custom', arguments: [...(record.arguments || [])], groupNames: [...(record.groupNames || [])] })
  templateFormRef.value?.clearValidate()
  templateModalOpen.value = true
}
const templatePayload = () => ({
  name: templateForm.name.trim(), description: templateForm.description.trim(), executablePath: templateForm.executablePath.trim(),
  workingDirectory: templateForm.workingDirectory.trim(), kind: templateForm.kind, enabled: templateForm.enabled,
  ...(templateForm.kind === 'custom' ? { arguments: [...templateForm.arguments] }
    : templateForm.kind === 'bgiGroups' ? { groupNames: [...templateForm.groupNames] }
    : { oneDragonName: templateForm.oneDragonName.trim() })
})
const handleTemplateSaveError = (error) => message.error(errorText(error, '保存模板失败'))
const saveTemplate = async () => {
  try { await templateFormRef.value?.validate() } catch { return }
  const operation = async () => {
    templateSaving.value = true
    try {
      if (editingTemplateId.value) await apiMethods.sessionActionsUpdateTemplate(editingTemplateId.value, templatePayload())
      else await apiMethods.sessionActionsCreateTemplate(templatePayload())
      templateModalOpen.value = false
      await Promise.all([loadTemplates(), loadCatalog()])
      message.success('模板已保存')
    } finally { templateSaving.value = false }
  }
  try { await withRecentAuth(operation, handleTemplateSaveError) } catch (error) { handleTemplateSaveError(error) }
}
const confirmDeleteTemplate = (record) => Modal.confirm({
  title: `删除模板“${record.name}”？`,
  content: '已启动的程序不会被停止。',
  okText: '删除', okType: 'danger', cancelText: '取消',
  onOk: async () => {
    const handleDeleteError = (error) => message.error(errorText(error, '删除模板失败'))
    try {
      await withRecentAuth(async () => {
        await apiMethods.sessionActionsDeleteTemplate(record.id)
        await Promise.all([loadTemplates(), loadCatalog()])
        message.success('模板已删除')
      }, handleDeleteError)
    } catch (error) { handleDeleteError(error) }
  }
})
const onRunTableChange = (pagination) => {
  runPage.value = pagination.current || 1
  runPageSize.value = pagination.pageSize || 20
  loadRuns()
}

onMounted(loadAll)
onBeforeUnmount(stopPolling)
</script>

<style scoped>
.session-actions-page { min-height: 100vh; min-height: 100dvh; background: #f4f6f8; color: #17212b; }
.page-header { min-height: 76px; padding: 14px clamp(16px, 3vw, 36px); display: flex; align-items: center; justify-content: space-between; gap: 16px; background: #fff; border-bottom: 1px solid #dfe4e8; }
.header-main { display: flex; align-items: center; gap: 12px; min-width: 0; }
.header-main > div { min-width: 0; }
.icon-button { flex: 0 0 auto; width: 40px; height: 40px; }
h1, h2 { margin: 0; letter-spacing: 0; }
h1 { font-size: 22px; line-height: 1.25; }
h2 { font-size: 16px; line-height: 1.4; }
.header-meta { display: flex; align-items: center; gap: 8px; margin-top: 4px; color: #66727d; font-size: 13px; flex-wrap: wrap; }
.feature-alert { margin: 16px clamp(16px, 3vw, 36px) 0; }
.launch-band, .workspace-section { padding: 22px clamp(16px, 3vw, 36px); background: #fff; border-bottom: 1px solid #dfe4e8; }
.launch-band { margin-top: 16px; border-top: 1px solid #dfe4e8; }
.section-heading { display: flex; justify-content: space-between; align-items: center; gap: 16px; margin-bottom: 14px; }
.section-heading span { display: block; margin-top: 3px; color: #66727d; font-size: 13px; }
.launch-controls { display: grid; grid-template-columns: minmax(220px, 1fr) minmax(220px, 1fr) auto; align-items: end; gap: 12px; max-width: 900px; }
.control-group { display: grid; gap: 6px; min-width: 0; }
.control-label { color: #34404b; font-size: 13px; font-weight: 600; }
.control-field { width: 100%; }
.control-field :deep(.ant-select-selector), .launch-button { min-height: 40px; }
.control-field :deep(.ant-select-selector) { align-items: center; }
.launch-button { min-width: 92px; }
.action-description { max-width: 900px; margin: 9px 0 0; color: #66727d; font-size: 13px; line-height: 1.5; overflow-wrap: anywhere; }
.launch-result { min-height: 32px; margin-top: 14px; display: flex; align-items: center; gap: 10px; flex-wrap: wrap; color: #4c5964; }
.workspace-tabs { background: #fff; }
.workspace-tabs :deep(.ant-tabs-nav) { margin: 0; padding: 0 clamp(16px, 3vw, 36px); }
.workspace-tabs :deep(.ant-tabs-content-holder) { background: #f4f6f8; }
.workspace-section { border-top: 0; }
.template-heading { margin-bottom: 16px; }
.primary-cell { color: #17212b; font-weight: 600; }
.secondary-cell { margin-top: 3px; color: #74808b; font-size: 12px; }
.path-cell { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: Consolas, monospace; font-size: 12px; }
.row-actions { display: flex; align-items: center; gap: 2px; }
.table-icon-button { width: 40px; height: 40px; }
.error-text { color: #b42318; overflow-wrap: anywhere; }
.form-grid { display: grid; grid-template-columns: minmax(0, 1fr) 120px; gap: 16px; }
.argument-list { display: grid; gap: 8px; }
.argument-row { display: grid; grid-template-columns: minmax(0, 1fr) 40px; gap: 8px; align-items: center; }
.argument-delete-button { width: 40px; height: 40px; }
@media (max-width: 720px) {
  .page-header { align-items: flex-start; }
  .launch-controls { grid-template-columns: 1fr; }
  .launch-controls .ant-btn { width: 100%; min-height: 44px; }
  .control-field :deep(.ant-select-selector) { min-height: 44px; }
  .icon-button, .table-icon-button, .argument-delete-button { width: 44px; height: 44px; }
  .argument-row { grid-template-columns: minmax(0, 1fr) 44px; }
  .form-grid { grid-template-columns: 1fr; gap: 0; }
}
@media (max-width: 480px) {
  .template-heading { align-items: stretch; flex-direction: column; }
  .template-heading .ant-btn { width: 100%; min-height: 44px; }
}
</style>

<style>
/* 液态玻璃会话动作：页面透出深色渐变，工作区保持原有表单、页签和表格结构。 */
html[data-theme="dark"] .session-actions-page {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-danger: #ff6961;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .session-actions-page { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .session-actions-page .workspace-tabs .ant-tabs-content-holder { background: transparent; color: var(--abgi-text); }
html[data-theme="dark"] .session-actions-page :is(.page-header, .launch-band, .workspace-section, .workspace-tabs) {
  background: var(--abgi-surface); border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%); box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .session-actions-page :is(h1, h2, .control-label, .primary-cell) { color: var(--abgi-text); }
html[data-theme="dark"] .session-actions-page :is(.header-meta, .section-heading span, .action-description, .launch-result, .secondary-cell) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .session-actions-page .error-text { color: var(--abgi-danger); }
/* 字段与选中页签采用系统蓝边框和系统蓝强调，动作逻辑保持原样。 */
html[data-theme="dark"] .session-actions-page :is(.ant-select-selector, .ant-input, .ant-input-affix-wrapper) { background: var(--abgi-field); border-color: var(--abgi-field-border); color: var(--abgi-text); }
html[data-theme="dark"] .session-actions-page .ant-tabs-tab { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .session-actions-page .ant-tabs-tab-active .ant-tabs-tab-btn { color: var(--abgi-accent-text); }
html[data-theme="dark"] .session-actions-page .ant-tabs-ink-bar { background: var(--abgi-accent); }
html[data-theme="dark"] .session-actions-page .ant-btn-primary { background: var(--abgi-accent); border-color: var(--abgi-accent); color: var(--abgi-text); }
</style>
