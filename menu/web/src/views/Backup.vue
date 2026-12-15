<template>
  <div class="backup-page">
    <div class="ambient-orb orb-left" aria-hidden="true"></div>
    <div class="ambient-orb orb-right" aria-hidden="true"></div>

    <main class="backup-shell">
      <header class="backup-hero">
        <div class="hero-copy">
          <div class="hero-eyebrow"><span class="eyebrow-dot"></span> BACKUP CENTER</div>
          <h1><span class="hero-title-icon"><database-outlined /></span>备份管理</h1>
          <p>把 BGI 与 ABGI 的重要文件放进同一套可追踪、可保护的备份流程。</p>
          <div class="hero-meta">
            <span class="meta-pill"><folder-open-outlined /> {{ form.localPath || 'Users' }}</span>
            <span class="meta-pill"><safety-certificate-outlined /> 每类独立保留</span>
            <span class="meta-pill" :class="configDirty ? 'meta-warning' : 'meta-ok'"><check-circle-outlined /> {{ configDirty ? '待保存修改' : '配置已同步' }}</span>
          </div>
        </div>
        <div class="hero-visual" aria-hidden="true">
          <div class="hero-ring ring-one"></div>
          <div class="hero-ring ring-two"></div>
          <div class="file-tile tile-bgi"><folder-open-outlined /><strong>BGI</strong><small>User</small></div>
          <div class="file-tile tile-abgi"><database-outlined /><strong>ABGI</strong><small>配置</small></div>
        </div>
      </header>

      <a-alert class="info-banner" type="info" show-icon>
        <template #message><span class="banner-title"><info-circle-outlined /> 备份前检查</span></template>
        <template #description>先保存连接设置和备份目标。BGI 备份 User，ABGI 备份 main.json 和 archive.db；凯瑟琳值班表和 MCP 定时任务会沿用这里保存的目标。</template>
      </a-alert>

      <section class="overview-grid" aria-label="备份概览">
        <div class="overview-card overview-purple">
          <div class="overview-icon"><cloud-server-outlined /></div>
          <div><span>备份目标</span><strong>{{ selectedDestinations.length || 0 }}</strong><small>{{ selectedDestinations.length ? selectedDestinationLabels.join('、') : '请选择存储位置' }}</small></div>
        </div>
        <div class="overview-card overview-blue">
          <div class="overview-icon"><history-outlined /></div>
          <div><span>已有记录</span><strong>{{ bgiRecordCount }} / {{ abgiRecordCount }}</strong><small>BGI / ABGI 记录</small></div>
        </div>
        <div class="overview-card overview-pink">
          <div class="overview-icon"><safety-certificate-outlined /></div>
          <div><span>保留策略</span><strong>{{ form.maxBgiCount }} / {{ form.maxAbgiCount }}</strong><small>BGI / ABGI 最大份数</small></div>
        </div>
      </section>

      <a-card :bordered="false" class="section-card settings-card">
        <template #title>
          <div class="section-heading">
            <span class="section-icon icon-purple"><setting-outlined /></span>
            <div><strong>存储与保留设置</strong><span>先把存储位置和数量策略配置好</span></div>
          </div>
        </template>
        <template #extra><a-tag :color="configDirty ? 'orange' : 'green'">{{ configDirty ? '有未保存修改' : '已保存' }}</a-tag></template>

        <div class="setting-grid">
          <section class="setting-panel local-panel">
            <div class="panel-heading">
              <span class="panel-icon"><folder-open-outlined /></span>
              <div><strong>本地备份</strong><span>相对路径以 ABGI 当前运行目录为基准</span></div>
            </div>
            <a-form-item label="本地备份目录">
              <a-input v-model:value="form.localPath" class="backup-input" placeholder="例如 Users 或 D:\\ABGI-Backups">
                <template #prefix><folder-open-outlined /></template>
              </a-input>
              <div class="help-text">默认使用 Users；也支持填写绝对路径。</div>
            </a-form-item>
            <div class="limit-row">
              <div class="limit-item"><span>BGI 最大保留数</span><a-input-number v-model:value="form.maxBgiCount" :min="1" :max="100" class="backup-number" /></div>
              <div class="limit-item"><span>ABGI 最大保留数</span><a-input-number v-model:value="form.maxAbgiCount" :min="1" :max="100" class="backup-number" /></div>
            </div>
          </section>

          <section class="setting-panel target-panel">
            <div class="panel-heading">
              <span class="panel-icon"><cloud-upload-outlined /></span>
              <div><strong>备份目标</strong><span>保存后，凯瑟琳值班表和 MCP 定时任务会使用这里的目标</span></div>
            </div>
            <a-form-item label="选择存储位置">
              <a-checkbox-group v-model:value="selectedDestinations" :options="destinationOptions" class="destination-checks" />
            </a-form-item>
            <div class="target-hint"><link-outlined /> WebDAV 与坚果云需要先保存连接配置，再进行连接测试。</div>
            <div class="selected-targets">
              <span v-for="destination in selectedDestinations" :key="destination" class="target-chip"><check-circle-outlined />{{ destinationLabel(destination) }}</span>
              <span v-if="!selectedDestinations.length" class="target-chip empty-chip">尚未选择目标</span>
            </div>
            <a-form-item class="notification-item">
              <template #label><span class="notification-label"><bell-outlined />备份通知方式</span></template>
              <a-select v-model:value="form.notificationType" class="backup-input">
                <a-select-option value="System">跟随系统通知</a-select-option>
                <a-select-option value="None">不通知</a-select-option>
                <a-select-option value="Wechat">企业微信</a-select-option>
                <a-select-option value="TG">Telegram</a-select-option>
                <a-select-option value="FeiShu">飞书</a-select-option>
                <a-select-option value="OneBot">OneBot</a-select-option>
                <a-select-option value="QQBot">官方 QQ 机器人</a-select-option>
                <a-select-option value="DingTalk">钉钉</a-select-option>
              </a-select>
              <div class="help-text">备份成功、部分失败或全部失败时发送结果摘要。</div>
            </a-form-item>
          </section>
        </div>

        <a-divider class="soft-divider" />

        <div class="remote-grid">
          <section class="remote-panel webdav-panel">
            <div class="remote-heading"><span class="remote-icon"><cloud-server-outlined /></span><div><strong>WebDAV</strong><span>通用 WebDAV 远端存储</span></div><a-tag color="blue">REMOTE</a-tag></div>
            <a-row :gutter="16">
              <a-col :xs="24" :md="12"><a-form-item label="服务地址"><a-input v-model:value="form.webdav.url" class="backup-input" placeholder="https://dav.example.com/"><template #prefix><link-outlined /></template></a-input></a-form-item></a-col>
              <a-col :xs="24" :md="12"><a-form-item label="远端目录"><a-input v-model:value="form.webdav.remotePath" class="backup-input" placeholder="可留空使用根目录" /></a-form-item></a-col>
              <a-col :xs="24" :md="12"><a-form-item label="用户名"><a-input v-model:value="form.webdav.username" class="backup-input" autocomplete="username"><template #prefix><user-outlined /></template></a-input></a-form-item></a-col>
              <a-col :xs="24" :md="12"><a-form-item label="密码"><a-input-password v-model:value="form.webdav.password" class="backup-input" placeholder="不修改请留空" autocomplete="new-password"><template #prefix><lock-outlined /></template></a-input-password></a-form-item></a-col>
            </a-row>
            <a-button class="test-button" :loading="testing === 'webdav'" @click="testDestination('webdav')"><experiment-outlined />测试连接</a-button>
          </section>

          <section class="remote-panel nutstore-panel">
            <div class="remote-heading"><span class="remote-icon"><cloud-outlined /></span><div><strong>坚果云</strong><span>坚果云 WebDAV 存储</span></div><a-tag color="purple">NUTSTORE</a-tag></div>
            <a-row :gutter="16">
              <a-col :xs="24" :md="12"><a-form-item label="服务地址"><a-input v-model:value="form.nutstore.url" class="backup-input" placeholder="https://dav.jianguoyun.com/dav/"><template #prefix><link-outlined /></template></a-input></a-form-item></a-col>
              <a-col :xs="24" :md="12"><a-form-item label="远端目录"><a-input v-model:value="form.nutstore.remotePath" class="backup-input" placeholder="可留空使用根目录" /></a-form-item></a-col>
              <a-col :xs="24" :md="12"><a-form-item label="账号"><a-input v-model:value="form.nutstore.username" class="backup-input" autocomplete="username"><template #prefix><user-outlined /></template></a-input></a-form-item></a-col>
              <a-col :xs="24" :md="12"><a-form-item label="应用密码"><a-input-password v-model:value="form.nutstore.password" class="backup-input" placeholder="不修改请留空" autocomplete="new-password"><template #prefix><lock-outlined /></template></a-input-password></a-form-item></a-col>
            </a-row>
            <a-button class="test-button" :loading="testing === 'nutstore'" @click="testDestination('nutstore')"><experiment-outlined />测试连接</a-button>
          </section>
        </div>

        <div class="settings-footer">
          <span class="footer-note"><lock-outlined /> 密码留空表示沿用已保存密码，不会在页面回显。</span>
          <div class="footer-actions">
            <a-button :loading="testing === 'local'" @click="testDestination('local')"><experiment-outlined />测试本地目录</a-button>
            <a-button type="primary" :loading="saving" @click="saveConfig"><save-outlined />保存设置</a-button>
          </div>
        </div>
      </a-card>

      <section class="run-section">
        <div class="run-section-head">
          <div><div class="section-kicker">QUICK ACTIONS</div><h2>立即备份</h2><p>选择目标后，分别创建 BGI User 或 ABGI 配置快照。</p></div>
          <div class="run-selection"><span>备份目标</span><strong v-if="selectedDestinations.length">{{ selectedDestinationLabels.join('、') }}</strong><strong v-else class="muted-text">未选择</strong></div>
        </div>
        <div class="run-actions-grid">
          <a-button class="backup-action bgi-action" :loading="running === 'bgi'" :disabled="Boolean(running) || configDirty || !selectedDestinations.length" @click="runBackup('bgi')">
            <template #icon><upload-outlined /></template>
            <span class="action-copy"><strong>备份 BGI User</strong><small>保存 BetterGI User 目录</small></span>
            <span class="action-arrow">→</span>
          </a-button>
          <a-button class="backup-action abgi-action" :loading="running === 'abgi'" :disabled="Boolean(running) || configDirty || !selectedDestinations.length" @click="runBackup('abgi')">
            <template #icon><database-outlined /></template>
            <span class="action-copy"><strong>备份 ABGI 配置</strong><small>保存 main.json 与 archive.db</small></span>
            <span class="action-arrow">→</span>
          </a-button>
        </div>
        <div v-if="configDirty" class="unsaved-notice"><info-circle-outlined /> 设置有未保存修改，请先保存后再执行备份。</div>
      </section>

      <a-card :bordered="false" class="section-card records-card">
        <template #title>
          <div class="section-heading"><span class="section-icon icon-blue"><history-outlined /></span><div><strong>备份记录</strong><span>按存储位置和备份类型追踪历史快照</span></div></div>
        </template>
        <template #extra>
          <div class="records-extra">
            <span class="records-total"><history-outlined />{{ records.length }} 条</span>
            <a-button class="refresh-button" :loading="loadingRecords" @click="loadRecords"><reload-outlined />刷新记录</a-button>
          </div>
        </template>
        <a-alert v-if="recordWarning" type="warning" show-icon :message="recordWarning" class="record-warning" />
        <a-empty v-if="!loadingRecords && !records.length" description="暂无备份记录" />
        <a-table v-else :data-source="records" :columns="recordColumns" :loading="loadingRecords" row-key="recordKey" :pagination="{ pageSize: 10 }" :scroll="{ x: 942 }" class="backup-table">
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'destination'"><span class="table-badge destination-badge">{{ destinationLabel(record.destination) }}</span></template>
            <template v-else-if="column.key === 'kind'"><span class="table-badge" :class="record.kind === 'bgi' ? 'bgi-badge' : 'abgi-badge'">{{ kindLabel(record.kind) }}</span></template>
            <template v-else-if="column.key === 'createdAt'"><span class="time-cell"><clock-circle-outlined />{{ formatTime(record.createdAt) }}</span></template>
            <template v-else-if="column.key === 'bytes'"><span class="size-cell">{{ formatBytes(record.bytes) }}</span></template>
            <template v-else-if="column.key === 'name'"><span class="record-name">{{ record.name }}</span></template>
            <template v-else-if="column.key === 'actions'"><a-space class="record-actions" :size="2"><a-button v-if="record.kind === 'bgi'" class="record-action-button" size="small" type="link" title="恢复这份备份" @click="restoreRecord(record)"><rollback-outlined />恢复</a-button><a-button class="record-action-button record-delete-button" size="small" type="link" danger title="删除这份备份" @click="deleteRecord(record)"><delete-outlined />删除</a-button></a-space></template>
          </template>
        </a-table>
      </a-card>
    </main>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  BellOutlined,
  CheckCircleOutlined,
  CloudOutlined,
  CloudServerOutlined,
  CloudUploadOutlined,
  ClockCircleOutlined,
  DatabaseOutlined,
  DeleteOutlined,
  ExperimentOutlined,
  FolderOpenOutlined,
  HistoryOutlined,
  InfoCircleOutlined,
  LinkOutlined,
  LockOutlined,
  ReloadOutlined,
  RollbackOutlined,
  SafetyCertificateOutlined,
  SaveOutlined,
  SettingOutlined,
  UploadOutlined,
  UserOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

// 页面配置只保存非敏感字段，密码留空时由后端沿用旧值。
const form = reactive({
  localPath: 'Users',
  maxBgiCount: 10,
  maxAbgiCount: 10,
  notificationType: 'System',
  webdav: { url: '', username: '', password: '', remotePath: '' },
  nutstore: { url: '', username: '', password: '', remotePath: '' }
})
const selectedDestinations = ref(['local'])
const saving = ref(false)
const running = ref(false)
const testing = ref('')
const loadingRecords = ref(false)
const records = ref([])
const recordWarning = ref('')
const savedSnapshot = ref('')

const destinationOptions = [
  { label: '本地', value: 'local' },
  { label: 'WebDAV', value: 'webdav' },
  { label: '坚果云', value: 'nutstore' }
]
const recordColumns = [
  { title: '存储位置', key: 'destination', width: 112 },
  { title: '类型', key: 'kind', width: 100 },
  { title: '备份时间', key: 'createdAt', width: 170 },
  { title: '大小', key: 'bytes', width: 100 },
  { title: '文件名', key: 'name', width: 280, ellipsis: true },
  { title: '操作', key: 'actions', width: 180, fixed: 'right' }
]

const selectedDestinationLabels = computed(() => selectedDestinations.value.map(destinationLabel))
const configDirty = computed(() => savedSnapshot.value !== snapshot())
const bgiRecordCount = computed(() => records.value.filter(item => item.kind === 'bgi').length)
const abgiRecordCount = computed(() => records.value.filter(item => item.kind === 'abgi').length)

// 记录表格需要稳定的行键，远端和本地可以同时存在同名文件。
const normalizeRecords = (items) => (Array.isArray(items) ? items : []).map(item => ({
  ...item,
  recordKey: `${item.destination || ''}:${item.kind || ''}:${item.name || ''}`
}))

// 将接口数据转换为页面表单结构。
const applyConfig = (payload) => {
  const data = payload?.data || payload || {}
  form.localPath = data.localPath || 'Users'
  form.maxBgiCount = Number(data.maxBgiCount) || 10
  form.maxAbgiCount = Number(data.maxAbgiCount) || 10
  form.notificationType = data.notificationType || 'System'
  selectedDestinations.value = Array.isArray(data.destinations) ? [...data.destinations] : ['local']
  form.webdav.url = data.webdav?.url || ''
  form.webdav.username = data.webdav?.username || ''
  form.webdav.remotePath = data.webdav?.remotePath || ''
  form.webdav.password = ''
  form.nutstore.url = data.nutstore?.url || ''
  form.nutstore.username = data.nutstore?.username || ''
  form.nutstore.remotePath = data.nutstore?.remotePath || ''
  form.nutstore.password = ''
  savedSnapshot.value = snapshot()
}

// 对配置做稳定序列化，用于阻止未保存配置直接执行备份。
const snapshot = () => JSON.stringify({
  localPath: String(form.localPath || '').trim(),
  maxBgiCount: Number(form.maxBgiCount),
  maxAbgiCount: Number(form.maxAbgiCount),
  destinations: [...selectedDestinations.value],
  notificationType: form.notificationType,
  webdav: form.webdav,
  nutstore: form.nutstore
})

// 读取设置和记录，页面打开即可看到已有备份。
const loadPage = async () => {
  try {
    const [configResponse] = await Promise.all([apiMethods.getBackupConfig(), loadRecords()])
    applyConfig(configResponse)
  } catch (error) {
    message.error(`加载备份设置失败：${errorMessage(error)}`)
  }
}

// 读取所有存储位置的记录。
const loadRecords = async () => {
  loadingRecords.value = true
  recordWarning.value = ''
  try {
    const response = await apiMethods.listBackupRecords()
    // 中文注释：Axios 已经返回后端响应体，同时保留顶层 warnings 以提示远端目标不可用。
    const payload = response || {}
    const nested = Array.isArray(payload) ? payload : payload.data
    const items = Array.isArray(nested) ? nested : (nested?.data || nested?.records || payload.records || [])
    records.value = normalizeRecords(items)
    const warnings = Array.isArray(payload) ? [] : (payload.warnings || nested?.warnings || [])
    recordWarning.value = Array.isArray(warnings) ? warnings.join('；') : String(warnings || '')
  } catch (error) {
    recordWarning.value = errorMessage(error)
  } finally {
    loadingRecords.value = false
  }
}

// 保存页面设置并刷新服务端脱敏结果。
const saveConfig = async () => {
  if (!String(form.localPath || '').trim()) {
    message.warning('请填写本地备份目录')
    return
  }
  saving.value = true
  try {
    const response = await apiMethods.updateBackupConfig({
      localPath: String(form.localPath).trim(),
      maxBgiCount: Number(form.maxBgiCount),
      maxAbgiCount: Number(form.maxAbgiCount),
      destinations: [...selectedDestinations.value],
      notificationType: form.notificationType,
      webdav: { URL: form.webdav.url, Username: form.webdav.username, Password: form.webdav.password, RemotePath: form.webdav.remotePath },
      nutstore: { URL: form.nutstore.url, Username: form.nutstore.username, Password: form.nutstore.password, RemotePath: form.nutstore.remotePath }
    })
    applyConfig(response)
    message.success('备份设置已保存')
  } catch (error) {
    message.error(`保存备份设置失败：${errorMessage(error)}`)
  } finally {
    saving.value = false
  }
}

// 测试某个目标，测试前要求当前页面配置已经保存。
const testDestination = async (destination) => {
  if (configDirty.value) {
    message.warning('请先保存备份设置')
    return
  }
  testing.value = destination
  try {
    await apiMethods.testBackupDestination(destination)
    message.success(`${destinationLabel(destination)}连接测试成功`)
  } catch (error) {
    message.error(`${destinationLabel(destination)}连接测试失败：${errorMessage(error)}`)
  } finally {
    testing.value = ''
  }
}

// 执行指定类型备份，并刷新记录列表。
const runBackup = async (kind) => {
  if (configDirty.value || !selectedDestinations.value.length) return
  running.value = kind
  try {
    const response = await apiMethods.runBackups(kind, selectedDestinations.value)
    const payload = response?.data || response || {}
    const errors = payload.errors || []
    if (errors.length) {
      message.warning(`备份部分完成：${errors.map(item => item.message).join('；')}`)
    } else {
      message.success(`${kindLabel(kind)}备份完成`)
    }
    await loadRecords()
  } catch (error) {
    message.error(`备份失败：${errorMessage(error)}`)
  } finally {
    running.value = false
  }
}

// 删除记录前要求用户明确确认，避免误删远端历史。
const deleteRecord = (record) => {
  Modal.confirm({
    title: '删除备份记录？',
    content: `${destinationLabel(record.destination)}的${kindLabel(record.kind)}备份将被删除。`,
    okText: '删除',
    cancelText: '取消',
    okType: 'danger',
    onOk: async () => {
      try {
        await apiMethods.deleteBackupRecord({ destination: record.destination, kind: record.kind, name: record.name })
        message.success('备份记录已删除')
        await loadRecords()
      } catch (error) {
        message.error(`删除失败：${errorMessage(error)}`)
      }
    }
  })
}

// 恢复操作会覆盖当前内容，服务端会先生成安全快照。
const restoreRecord = (record) => {
  if (record.kind === 'abgi') {
    message.info('ABGI 备份按规定不支持恢复')
    return
  }
  Modal.confirm({
    title: `确认恢复${kindLabel(record.kind)}？`,
    content: '恢复前请关闭 BetterGI，当前 User 会先生成安全快照。',
    okText: '确认恢复',
    cancelText: '取消',
    okType: 'danger',
    onOk: async () => {
      try {
        await apiMethods.restoreBackupRecord({ destination: record.destination, kind: record.kind, name: record.name })
        message.success('BGI User 备份恢复成功')
        await loadRecords()
      } catch (error) {
        message.error(`恢复失败：${errorMessage(error)}`)
      }
    }
  })
}

// 表格显示辅助函数。
const destinationLabel = destination => ({ local: '本地', webdav: 'WebDAV', nutstore: '坚果云' }[destination] || destination)
const kindLabel = kind => kind === 'bgi' ? 'BGI User' : kind === 'abgi' ? 'ABGI 配置' : kind
const formatTime = value => {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString('zh-CN', { hour12: false })
}
const formatBytes = value => {
  const bytes = Number(value) || 0
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}
const errorMessage = error => error?.message || error?.error || error?.error_message || '未知错误'

onMounted(loadPage)
</script>

<style scoped>
.backup-page {
  --ink: #2c2340;
  --muted: #786f8d;
  --line: #ebe6f4;
  --purple: #7051b7;
  --pink: #e86f9f;
  min-height: 100vh;
  position: relative;
  overflow: hidden;
  color: var(--ink);
  background: #f8f7fc;
}
.ambient-orb { position: absolute; pointer-events: none; border-radius: 50%; filter: blur(2px); opacity: .65; }
.orb-left { width: 420px; height: 420px; top: 180px; left: -230px; background: radial-gradient(circle, rgba(232, 111, 159, .18), rgba(232, 111, 159, 0) 70%); }
.orb-right { width: 520px; height: 520px; top: 760px; right: -300px; background: radial-gradient(circle, rgba(112, 81, 183, .16), rgba(112, 81, 183, 0) 70%); }
.backup-shell { position: relative; z-index: 1; max-width: 1320px; margin: 0 auto; padding: 30px 30px 68px; }
.backup-hero { display: flex; align-items: center; justify-content: space-between; min-height: 240px; gap: 30px; padding: 34px 42px; overflow: hidden; border: 1px solid rgba(255, 255, 255, .25); border-radius: 30px; color: #fff; background: linear-gradient(122deg, #30244e 0%, #4d397d 54%, #86538a 100%); box-shadow: 0 24px 55px rgba(62, 40, 103, .22); }
.hero-copy { max-width: 720px; }
.hero-eyebrow, .section-kicker { display: flex; align-items: center; gap: 8px; color: rgba(255, 255, 255, .68); font-size: 11px; font-weight: 800; letter-spacing: .18em; }
.eyebrow-dot { width: 7px; height: 7px; border-radius: 50%; background: #ffb5d0; box-shadow: 0 0 0 5px rgba(255, 181, 208, .15); }
.backup-hero h1 { display: flex; align-items: center; gap: 14px; margin: 12px 0 10px; color: #fff; font-size: clamp(32px, 4vw, 48px); line-height: 1.08; letter-spacing: -.04em; }
.hero-title-icon { display: inline-flex; align-items: center; justify-content: center; width: 52px; height: 52px; border: 1px solid rgba(255, 255, 255, .24); border-radius: 16px; color: #ffd3e4; background: rgba(255, 255, 255, .11); font-size: 26px; }
.backup-hero p { max-width: 610px; margin: 0; color: rgba(255, 255, 255, .74); font-size: 15px; line-height: 1.7; }
.hero-meta { display: flex; flex-wrap: wrap; gap: 9px; margin-top: 24px; }
.meta-pill { display: inline-flex; align-items: center; gap: 6px; max-width: 270px; overflow: hidden; padding: 7px 11px; border: 1px solid rgba(255, 255, 255, .17); border-radius: 999px; color: rgba(255, 255, 255, .82); background: rgba(255, 255, 255, .09); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.meta-pill.meta-ok { color: #caffdf; }
.meta-pill.meta-warning { color: #ffe5ad; }
.hero-visual { position: relative; width: 260px; height: 180px; flex: 0 0 260px; }
.hero-ring { position: absolute; border: 1px solid rgba(255, 255, 255, .18); border-radius: 50%; transform: rotate(-20deg); }
.ring-one { width: 180px; height: 180px; top: 0; left: 36px; }
.ring-two { width: 230px; height: 112px; top: 34px; left: 12px; border-color: rgba(255, 211, 228, .34); }
.file-tile { position: absolute; display: flex; flex-direction: column; align-items: center; justify-content: center; width: 94px; height: 108px; border: 1px solid rgba(255, 255, 255, .28); border-radius: 20px; box-shadow: 0 18px 28px rgba(20, 12, 47, .2); backdrop-filter: blur(8px); font-size: 26px; }
.file-tile strong { margin-top: 8px; font-size: 14px; letter-spacing: .06em; }
.file-tile small { margin-top: 2px; color: rgba(255, 255, 255, .66); font-size: 11px; }
.tile-bgi { top: 32px; left: 16px; color: #ffe0eb; background: rgba(235, 113, 159, .24); transform: rotate(-8deg); }
.tile-abgi { right: 10px; bottom: 14px; color: #ded4ff; background: rgba(129, 104, 217, .32); transform: rotate(9deg); }
.info-banner { margin: 18px 0 20px; border: 1px solid #dfe5fb !important; border-radius: 18px !important; background: rgba(255, 255, 255, .78) !important; box-shadow: 0 10px 28px rgba(64, 56, 110, .06); }
.banner-title { display: inline-flex; align-items: center; gap: 7px; color: #4d4380; font-weight: 800; }
.overview-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 16px; margin-bottom: 20px; }
.overview-card { display: flex; align-items: center; gap: 14px; min-height: 104px; padding: 18px 20px; border: 1px solid rgba(255, 255, 255, .9); border-radius: 20px; background: rgba(255, 255, 255, .82); box-shadow: 0 12px 30px rgba(69, 54, 106, .08); }
.overview-icon { display: inline-flex; align-items: center; justify-content: center; width: 44px; height: 44px; flex: 0 0 44px; border-radius: 14px; font-size: 21px; }
.overview-card span, .overview-card small { display: block; color: var(--muted); font-size: 12px; }
.overview-card strong { display: block; margin: 2px 0 1px; color: var(--ink); font-size: 23px; line-height: 1.1; }
.overview-purple .overview-icon { color: #7152b9; background: #eee9ff; }
.overview-blue .overview-icon { color: #4d86c7; background: #e7f2ff; }
.overview-pink .overview-icon { color: #dc6a9a; background: #ffe9f2; }
.section-card { margin-bottom: 20px; border: 1px solid rgba(255, 255, 255, .95) !important; border-radius: 24px !important; background: rgba(255, 255, 255, .84) !important; box-shadow: 0 14px 38px rgba(69, 54, 106, .09) !important; }
.section-card :deep(.ant-card-head) { min-height: 76px; padding: 0 26px; border-bottom: 1px solid #f0edf6; }
.section-card :deep(.ant-card-body) { padding: 26px; }
.section-heading { display: flex; align-items: center; gap: 12px; }
.section-heading > div { display: flex; flex-direction: column; gap: 3px; }
.section-heading strong { color: var(--ink); font-size: 16px; }
.section-heading span:not(.section-icon) { color: var(--muted); font-size: 12px; font-weight: 400; }
.section-icon { display: inline-flex; align-items: center; justify-content: center; width: 38px; height: 38px; border-radius: 13px; font-size: 18px; }
.icon-purple { color: #7051b7; background: #eee9ff; }
.icon-blue { color: #4d86c7; background: #e7f2ff; }
.setting-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 18px; }
.setting-panel, .remote-panel { padding: 21px; border: 1px solid var(--line); border-radius: 19px; background: #fcfbff; }
.panel-heading, .remote-heading { display: flex; align-items: center; gap: 10px; margin-bottom: 20px; }
.panel-heading > div, .remote-heading > div { display: flex; flex: 1; flex-direction: column; gap: 3px; }
.panel-heading strong, .remote-heading strong { color: var(--ink); font-size: 14px; }
.panel-heading span, .remote-heading span { color: var(--muted); font-size: 12px; }
.panel-icon, .remote-icon { display: inline-flex; align-items: center; justify-content: center; width: 36px; height: 36px; border-radius: 12px; color: var(--purple); background: #f0ebff; font-size: 17px; }
.remote-icon { color: #4b83c5; background: #eaf3ff; }
.target-panel .panel-icon { color: #d66897; background: #ffedf4; }
.limit-row { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; margin-top: 2px; }
.limit-item { display: flex; flex-direction: column; gap: 7px; color: var(--muted); font-size: 12px; }
.backup-input, .backup-number { width: 100%; }
.backup-input { border-radius: 11px !important; }
.backup-number { border-radius: 11px; }
.destination-checks { display: flex; flex-wrap: wrap; gap: 10px; }
.destination-checks :deep(.ant-checkbox-wrapper) { padding: 9px 13px; border: 1px solid #e5ddf1; border-radius: 11px; color: #625777; background: #fff; transition: .2s ease; }
.destination-checks :deep(.ant-checkbox-wrapper-checked) { border-color: #b6a0e2; color: #5f439a; background: #f6f1ff; }
.target-hint, .help-text, .footer-note { color: var(--muted); font-size: 12px; line-height: 1.6; }
.target-hint { display: flex; align-items: flex-start; gap: 6px; margin: -2px 0 14px; }
.selected-targets { display: flex; flex-wrap: wrap; gap: 7px; }
.target-chip { display: inline-flex; align-items: center; gap: 5px; padding: 5px 9px; border-radius: 999px; color: #537b6e; background: #eaf8f1; font-size: 12px; }
.empty-chip { color: #9b91a8; background: #f2eff5; }
.notification-item { margin-top: 18px; margin-bottom: 0 !important; }
.notification-label { display: inline-flex; align-items: center; gap: 5px; }
.soft-divider { margin: 24px 0; border-color: #eeeaf5; }
.remote-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 18px; }
.remote-panel { position: relative; }
.remote-heading { margin-bottom: 16px; }
.remote-heading :deep(.ant-tag) { margin-inline-end: 0; border: 0; border-radius: 999px; font-size: 10px; letter-spacing: .06em; }
.remote-panel :deep(.ant-form-item) { margin-bottom: 14px; }
.test-button { border: 0; padding: 0; color: #6d57a4; background: transparent; box-shadow: none; }
.test-button:hover { color: #4f3b86; background: transparent; }
.settings-footer { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin-top: 22px; padding-top: 20px; border-top: 1px solid #f0edf6; }
.footer-note { display: inline-flex; align-items: center; gap: 6px; }
.footer-actions { display: flex; flex-wrap: wrap; gap: 10px; }
.footer-actions .ant-btn { border-radius: 10px; }
.run-section { margin-bottom: 20px; padding: 28px; border-radius: 24px; color: #fff; background: linear-gradient(120deg, #3a2d5d, #684a9f); box-shadow: 0 18px 40px rgba(62, 40, 103, .18); }
.run-section-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 20px; margin-bottom: 20px; }
.section-kicker { color: rgba(255, 255, 255, .58); }
.run-section h2 { margin: 6px 0 4px; color: #fff; font-size: 24px; }
.run-section p { margin: 0; color: rgba(255, 255, 255, .68); font-size: 13px; }
.run-selection { min-width: 180px; padding: 12px 15px; border: 1px solid rgba(255, 255, 255, .18); border-radius: 13px; background: rgba(255, 255, 255, .1); }
.run-selection span, .run-selection strong { display: block; }
.run-selection span { color: rgba(255, 255, 255, .56); font-size: 11px; }
.run-selection strong { margin-top: 4px; color: #fff; font-size: 13px; }
.run-actions-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.backup-action { display: flex; align-items: center; justify-content: flex-start; gap: 12px; min-height: 82px; padding: 15px 18px; border: 1px solid rgba(255, 255, 255, .24) !important; border-radius: 16px !important; color: #fff !important; text-align: left; background: rgba(255, 255, 255, .11) !important; box-shadow: none !important; }
.backup-action:hover:not(:disabled) { border-color: rgba(255, 255, 255, .55) !important; background: rgba(255, 255, 255, .18) !important; transform: translateY(-2px); }
.backup-action :deep(.anticon) { display: inline-flex; align-items: center; justify-content: center; width: 42px; height: 42px; flex: 0 0 42px; border-radius: 13px; color: #fff; background: rgba(255, 255, 255, .16); font-size: 20px; }
.bgi-action :deep(.anticon) { background: rgba(255, 181, 208, .25); }
.abgi-action :deep(.anticon) { background: rgba(179, 166, 255, .25); }
.action-copy { display: flex; flex: 1; flex-direction: column; gap: 3px; }
.action-copy strong { font-size: 14px; }
.action-copy small { color: rgba(255, 255, 255, .64); font-size: 12px; }
.action-arrow { color: rgba(255, 255, 255, .7); font-size: 20px; }
.unsaved-notice { display: flex; align-items: center; gap: 7px; margin-top: 14px; color: #ffe3ae; font-size: 12px; }
.records-extra { display: flex; align-items: center; gap: 10px; }
.records-total { display: inline-flex; align-items: center; gap: 5px; padding: 5px 9px; border-radius: 999px; color: #6d5d8d; background: #f4f0fc; font-size: 11px; white-space: nowrap; }
.refresh-button { display: inline-flex; align-items: center; gap: 6px; border-radius: 9px; }
.record-warning { margin-bottom: 16px; }
/* 备份表单独覆盖 App.vue 的全局表格主题，避免被蓝色表头和绿色隔行背景污染。 */
.backup-table :deep(.ant-table) { overflow: hidden; border: 1px solid #f0edf6 !important; border-radius: 14px !important; background: #fff !important; }
.backup-table :deep(.ant-table-container) { border-radius: 14px; }
.backup-table :deep(.ant-table-thead > tr > th) { color: #786d8c !important; background: #faf9fd !important; border-bottom: 1px solid #eeeaf5 !important; font-size: 12px; }
.backup-table :deep(.ant-table-tbody > tr) { background: #fff !important; }
.backup-table :deep(.ant-table-tbody > tr:nth-child(2n)) { background: #fcfbff !important; }
.backup-table :deep(.ant-table-tbody > tr > td) { color: #4e445f !important; background: #fff !important; border-bottom: 1px solid #f0edf6 !important; font-size: 12px; }
.backup-table :deep(.ant-table-tbody > tr:nth-child(2n) > td) { background: #fcfbff !important; }
.backup-table :deep(.ant-table-tbody > tr:hover > td) { background: #f8f5ff !important; }
.backup-table :deep(.ant-table-tbody > tr:last-child > td) { border-bottom: none !important; }
.backup-table :deep(.ant-table-thead > tr > th), .backup-table :deep(.ant-table-tbody > tr > td) { padding: 11px 13px !important; }
.backup-table :deep(.ant-table-tbody > tr > td:last-child) { white-space: nowrap; }
.backup-table :deep(.ant-table-tbody > tr > .ant-table-cell-fix-right) { background: #fff !important; }
.backup-table :deep(.ant-table-tbody > tr:nth-child(2n) > .ant-table-cell-fix-right) { background: #fcfbff !important; }
.backup-table :deep(.ant-table-tbody > tr:hover > .ant-table-cell-fix-right) { background: #f8f5ff !important; }
.record-actions { white-space: nowrap; }
.backup-table :deep(.record-actions) { display: inline-flex; align-items: center; }
.backup-table :deep(.record-action-button) { padding-inline: 5px; white-space: nowrap; }
.backup-table :deep(.record-delete-button) { color: #d9577e; }
.backup-table :deep(.record-delete-button:hover) { color: #b83d62; }
.table-badge { display: inline-flex; align-items: center; padding: 4px 8px; border-radius: 999px; font-size: 11px; white-space: nowrap; }
.destination-badge { color: #5c5372; background: #f0edf5; }
.bgi-badge { color: #b4547c; background: #ffedf4; }
.abgi-badge { color: #6550a1; background: #eee9ff; }
.time-cell { display: inline-flex; align-items: center; gap: 5px; color: #746a84; white-space: nowrap; }
.size-cell { color: #655b76; font-variant-numeric: tabular-nums; }
.record-name { display: block; max-width: 320px; overflow: hidden; color: #625777; text-overflow: ellipsis; white-space: nowrap; }
.muted-text { color: rgba(255, 255, 255, .55) !important; }
.section-card :deep(.ant-form-item-label > label) { color: #655b76; font-size: 12px; }
.section-card :deep(.ant-form-item) { margin-bottom: 16px; }
.section-card :deep(.ant-input), .section-card :deep(.ant-input-number), .section-card :deep(.ant-input-affix-wrapper), .section-card :deep(.ant-select-selector) { border-color: #e5e0ee; background: #fff; }
.section-card :deep(.ant-input:focus), .section-card :deep(.ant-input-affix-wrapper-focused), .section-card :deep(.ant-input-number-focused) { border-color: #aa95d8; box-shadow: 0 0 0 3px rgba(112, 81, 183, .1); }
@media (max-width: 960px) {
  .backup-shell { padding: 20px 18px 50px; }
  .backup-hero { padding: 28px; }
  .hero-visual { width: 220px; flex-basis: 220px; transform: scale(.9); transform-origin: right center; }
}
@media (max-width: 760px) {
  .backup-shell { padding: 14px 10px 40px; }
  .backup-hero { align-items: flex-start; min-height: 0; padding: 24px 22px; border-radius: 22px; }
  .hero-visual { display: none; }
  .backup-hero h1 { font-size: 34px; }
  .hero-meta { flex-direction: column; align-items: flex-start; }
  .meta-pill { max-width: 100%; }
  .overview-grid, .setting-grid, .remote-grid, .run-actions-grid { grid-template-columns: 1fr; }
  .overview-card { min-height: 88px; }
  .section-card :deep(.ant-card-head) { padding: 0 18px; }
  .section-card :deep(.ant-card-body) { padding: 18px; }
  .settings-footer, .run-section-head { align-items: flex-start; flex-direction: column; }
  .records-extra { width: 100%; justify-content: space-between; }
  .footer-actions { width: 100%; }
  .footer-actions .ant-btn { flex: 1; }
  .run-section { padding: 22px 18px; border-radius: 20px; }
  .run-selection { width: 100%; }
  .backup-action { width: 100%; }
}
@media (max-width: 430px) {
  .limit-row { grid-template-columns: 1fr; }
  .footer-actions { flex-direction: column; }
  .footer-actions .ant-btn { width: 100%; }
  .destination-checks { flex-direction: column; }
  .destination-checks :deep(.ant-checkbox-wrapper) { width: 100%; }
}
</style>


<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.backup-page) {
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
html[data-theme="dark"] .backup-page {
  --ink: var(--abgi-text) !important;
  --muted: var(--abgi-text-secondary) !important;
  --line: var(--abgi-border) !important;
  --purple: var(--abgi-accent-text) !important;
  --pink: var(--abgi-accent-text) !important;
  color: var(--abgi-text) !important;
  background: var(--abgi-bg-gradient) !important;
}

html[data-theme="dark"] .backup-page .orb-left,
html[data-theme="dark"] .backup-page .orb-right,
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr,
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr:nth-child(2n),
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr:nth-child(2n) > td,
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr > .ant-table-cell-fix-right,
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr:nth-child(2n) > .ant-table-cell-fix-right {
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .backup-page .backup-hero,
html[data-theme="dark"] .backup-page .backup-action {
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
  background: var(--abgi-surface) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] .backup-page .hero-eyebrow,
html[data-theme="dark"] .backup-page .section-kicker,
html[data-theme="dark"] .backup-page .backup-hero p,
html[data-theme="dark"] .backup-page .file-tile small,
html[data-theme="dark"] .backup-page .overview-card span,
html[data-theme="dark"] .backup-page .overview-card small,
html[data-theme="dark"] .backup-page .section-heading span:not(.section-icon),
html[data-theme="dark"] .backup-page .panel-heading span,
html[data-theme="dark"] .backup-page .remote-heading span,
html[data-theme="dark"] .backup-page .target-hint,
html[data-theme="dark"] .backup-page .help-text,
html[data-theme="dark"] .backup-page .footer-note,
html[data-theme="dark"] .backup-page .run-section p,
html[data-theme="dark"] .backup-page .run-selection span,
html[data-theme="dark"] .backup-page .action-copy small,
html[data-theme="dark"] .backup-page .action-arrow,
html[data-theme="dark"] .backup-page .time-cell,
html[data-theme="dark"] .backup-page .size-cell,
html[data-theme="dark"] .backup-page .record-name,
html[data-theme="dark"] .backup-page .muted-text {
  color: var(--abgi-text-secondary) !important;
}

html[data-theme="dark"] .backup-page .eyebrow-dot {
  background: var(--abgi-surface-2) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .backup-page .backup-hero h1,
html[data-theme="dark"] .backup-page .meta-pill.meta-ok,
html[data-theme="dark"] .backup-page .meta-pill.meta-warning,
html[data-theme="dark"] .backup-page .banner-title,
html[data-theme="dark"] .backup-page .overview-card strong,
html[data-theme="dark"] .backup-page .section-heading strong,
html[data-theme="dark"] .backup-page .panel-heading strong,
html[data-theme="dark"] .backup-page .remote-heading strong,
html[data-theme="dark"] .backup-page .limit-item,
html[data-theme="dark"] .backup-page .run-section h2,
html[data-theme="dark"] .backup-page .run-selection strong,
html[data-theme="dark"] .backup-page .unsaved-notice,
html[data-theme="dark"] .backup-page .backup-table .record-delete-button,
html[data-theme="dark"] .backup-page .backup-table .record-delete-button:hover,
html[data-theme="dark"] .backup-page .section-card .ant-form-item-label > label {
  color: var(--abgi-text) !important;
}

html[data-theme="dark"] .backup-page .hero-title-icon,
html[data-theme="dark"] .backup-page .meta-pill {
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .backup-page .hero-ring,
html[data-theme="dark"] .backup-page .ring-two,
html[data-theme="dark"] .backup-page .soft-divider {
  border-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .backup-page .file-tile {
  border-color: var(--abgi-border) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .backup-page .tile-bgi,
html[data-theme="dark"] .backup-page .tile-abgi,
html[data-theme="dark"] .backup-page .records-total {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .backup-page .info-banner,
html[data-theme="dark"] .backup-page .overview-card,
html[data-theme="dark"] .backup-page .section-card {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] .backup-page .overview-purple .overview-icon,
html[data-theme="dark"] .backup-page .overview-blue .overview-icon,
html[data-theme="dark"] .backup-page .overview-pink .overview-icon,
html[data-theme="dark"] .backup-page .icon-purple,
html[data-theme="dark"] .backup-page .icon-blue,
html[data-theme="dark"] .backup-page .panel-icon,
html[data-theme="dark"] .backup-page .remote-icon,
html[data-theme="dark"] .backup-page .target-panel .panel-icon,
html[data-theme="dark"] .backup-page .target-chip,
html[data-theme="dark"] .backup-page .empty-chip,
html[data-theme="dark"] .backup-page .backup-action .anticon,
html[data-theme="dark"] .backup-page .destination-badge,
html[data-theme="dark"] .backup-page .bgi-badge,
html[data-theme="dark"] .backup-page .abgi-badge {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}

html[data-theme="dark"] .backup-page .section-card .ant-card-head {
  border-bottom-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .backup-page .setting-panel,
html[data-theme="dark"] .backup-page .remote-panel,
html[data-theme="dark"] .backup-page .run-selection,
html[data-theme="dark"] .backup-page .backup-table .ant-table {
  border-color: var(--abgi-border) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .backup-page .destination-checks .ant-checkbox-wrapper {
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
}

html[data-theme="dark"] .backup-page .destination-checks .ant-checkbox-wrapper-checked {
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
  background: var(--abgi-accent-soft) !important;
}

html[data-theme="dark"] .backup-page .test-button {
  color: var(--abgi-text) !important;
  background: transparent !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .backup-page .test-button:hover {
  color: var(--abgi-text) !important;
  background: transparent !important;
}

html[data-theme="dark"] .backup-page .settings-footer {
  border-top-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .backup-page .run-section {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
}

html[data-theme="dark"] .backup-page .backup-action:hover:not(:disabled) {
  border-color: var(--abgi-border-strong) !important;
  background: var(--abgi-surface-hover) !important;
}

html[data-theme="dark"] .backup-page .bgi-action .anticon,
html[data-theme="dark"] .backup-page .abgi-action .anticon,
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr:hover > td,
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr:hover > .ant-table-cell-fix-right {
  background: var(--abgi-surface-hover) !important;
}

html[data-theme="dark"] .backup-page .backup-table .ant-table-thead > tr > th,
html[data-theme="dark"] .backup-page .backup-table .ant-table-tbody > tr > td {
  color: var(--abgi-text) !important;
  background: var(--abgi-surface-2) !important;
  border-bottom-color: var(--abgi-separator) !important;
}

html[data-theme="dark"] .backup-page .section-card .ant-input,
html[data-theme="dark"] .backup-page .section-card .ant-input-number,
html[data-theme="dark"] .backup-page .section-card .ant-input-affix-wrapper,
html[data-theme="dark"] .backup-page .section-card .ant-select-selector {
  border-color: var(--abgi-field-border) !important;
  background: var(--abgi-field) !important;
}

html[data-theme="dark"] .backup-page .section-card .ant-input:focus,
html[data-theme="dark"] .backup-page .section-card .ant-input-affix-wrapper-focused,
html[data-theme="dark"] .backup-page .section-card .ant-input-number-focused {
  border-color: var(--abgi-accent) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft) !important;
}

/* Apple 主题：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] .backup-page {
  color: var(--abgi-text);
  color-scheme: dark;
}
html[data-theme="dark"] .backup-page :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] .backup-page :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .backup-page :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] .backup-page :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .backup-page :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .backup-page :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .backup-page :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-border-strong) !important;
  color: var(--abgi-text) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .backup-page :is(.ant-btn, button):disabled,
html[data-theme="dark"] .backup-page :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text-muted) !important;
}
html[data-theme="dark"] .backup-page :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text);
}

/* Apple 主题：移除环境光的亮底，让冷灰渐变自然透出。 */
html[data-theme="dark"] .backup-page .ambient-orb {
  background: transparent !important;
  box-shadow: none !important;
}

/* Apple 主题：伪元素独立匹配，确保标签页分隔线使用深灰边框。 */
html[data-theme="dark"] .backup-page .ant-tabs-nav::before {
  border-color: var(--abgi-separator) !important;
}

/* Apple 主题：玻璃卡片保持通透层次，主按钮与已选状态使用系统蓝高亮。 */
html[data-theme="dark"] .backup-page .ant-card {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%) !important;
  -webkit-backdrop-filter: blur(20px) saturate(180%) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .backup-page .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .backup-page :is(.ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .backup-page .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  background: var(--abgi-surface-hover) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}

/* Apple 主题：备份图标和目标选中标记采用统一冷蓝强调。 */
html[data-theme="dark"] .backup-page :is(.hero-title-icon, .overview-icon, .panel-icon, .remote-icon, .target-chip, .destination-badge, .bgi-badge, .abgi-badge) {
  background: var(--abgi-accent-soft) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .backup-page .destination-checks .ant-checkbox-wrapper-checked {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .backup-page .eyebrow-dot {
  background: var(--abgi-accent) !important;
}
html[data-theme="dark"] .backup-page .backup-action:not(:disabled):hover {
  background: var(--abgi-accent-soft) !important;
  border-color: var(--abgi-accent) !important;
}
</style>
