<template>
  <div class="macro-page">
    <div class="main-container">
      <a-typography-title :level="2" class="page-title">
        <span>✨ 桌面宏录制 ✨</span>
      </a-typography-title>

      <header class="macro-topbar pink-card">
        <div>
          <span class="eyebrow">ABGI Macro</span>
          <h1>桌面宏录制</h1>
          <p>{{ statusLine }}</p>
        </div>
        <div class="topbar-actions">
          <a-tag :color="stateColor">{{ stateText }}</a-tag>
          <a-button class="pink-btn ghost-btn" :loading="loading.status" @click="refreshAll">
            <template #icon><ReloadOutlined /></template>
            刷新
          </a-button>
          <a-button class="pink-btn text-btn" @click="router.push('/')">返回首页</a-button>
        </div>
      </header>

      <main class="macro-shell">
        <section class="control-panel pink-card hover-effect">
          <div class="panel-title">
            <h2><VideoCameraOutlined /> 录制控制</h2>
            <a-tag>{{ form.stopHotkey || 'ctrl+alt+f12' }}</a-tag>
          </div>

          <a-form layout="vertical">
            <a-form-item label="宏名称" required>
              <a-input v-model:value="form.name" :disabled="isBusy" maxlength="80" class="pink-input" />
            </a-form-item>
            <a-form-item label="说明">
              <a-textarea v-model:value="form.description" :disabled="isBusy" :rows="3" maxlength="600" class="pink-input" />
            </a-form-item>
            <div class="form-grid">
              <a-form-item label="停止热键">
                <a-input v-model:value="form.stopHotkey" :disabled="isBusy" class="pink-input" />
              </a-form-item>
              <a-form-item label="坐标模式">
                <a-select v-model:value="form.coordinateMode" :disabled="isBusy" class="pink-input">
                  <a-select-option value="absolute">物理屏幕坐标</a-select-option>
                </a-select>
              </a-form-item>
            </div>
          </a-form>

          <div class="record-actions">
            <a-button type="primary" size="large" class="pink-btn submit-btn" :disabled="isBusy" :loading="loading.start" @click="startRecord">
              <template #icon><VideoCameraOutlined /></template>
              开始录制
            </a-button>
            <a-button danger size="large" class="pink-btn ghost-btn" :disabled="status.state !== 'recording'" :loading="loading.stopRecord" @click="stopRecord">
              <template #icon><StopOutlined /></template>
              停止并保存
            </a-button>
            <a-button size="large" class="pink-btn text-btn" :disabled="status.state !== 'playing'" :loading="loading.stopPlay" @click="stopPlay">
              <template #icon><PauseCircleOutlined /></template>
              停止回放
            </a-button>
          </div>

          <div class="telemetry-grid">
            <div>
              <span>事件数</span>
              <strong>{{ status.eventCount || 0 }}</strong>
            </div>
            <div>
              <span>运行时间</span>
              <strong>{{ formatMs(status.elapsedMs) }}</strong>
            </div>
            <div>
              <span>急停</span>
              <strong>{{ status.panicHotkey || status.stopHotkey || 'esc' }}</strong>
            </div>
          </div>

          <a-alert
            v-if="status.lastError"
            type="error"
            show-icon
            :message="status.lastError"
          />

          <div class="import-box">
            <a-upload
              :show-upload-list="false"
              :before-upload="beforeImport"
              accept=".zip,.abgimacro.zip"
            >
              <a-button class="pink-btn ghost-btn" :loading="loading.import">
                <template #icon><UploadOutlined /></template>
                导入宏包
              </a-button>
            </a-upload>
            <span>导入后不会自动运行。</span>
          </div>
        </section>

        <section class="library-panel pink-card">
          <div class="panel-title">
            <h2><DesktopOutlined /> 宏库</h2>
            <a-input-search
              v-model:value="keyword"
              placeholder="搜索宏"
              class="macro-search pink-input"
            />
          </div>

          <a-empty v-if="!filteredMacros.length && !loading.list" description="还没有宏，录一段试试" />
          <div v-else class="macro-list">
            <article
              v-for="item in filteredMacros"
              :key="item.id"
              class="macro-row"
              :class="{ selected: selected?.id === item.id }"
              @click="selectMacro(item)"
            >
              <div class="macro-thumb">
                <img v-if="previewUrls[item.id]" :src="previewUrls[item.id]" alt="" />
                <DesktopOutlined v-else />
              </div>
              <div class="macro-main">
                <div class="macro-name">{{ item.name }}</div>
                <div class="macro-desc">{{ item.description || '无说明' }}</div>
                <div class="macro-meta">
                  <span>{{ item.eventCount }} 个事件</span>
                  <span>{{ formatMs(item.durationMs) }}</span>
                  <span>{{ item.screen?.width || '-' }}×{{ item.screen?.height || '-' }}</span>
                </div>
              </div>
              <div class="macro-actions" @click.stop>
                <a-tooltip title="回放">
                  <a-button shape="circle" :disabled="isBusy" :loading="playingId === item.id" @click="play(item)">
                    <template #icon><PlayCircleOutlined /></template>
                  </a-button>
                </a-tooltip>
                <a-tooltip title="导出">
                  <a-button shape="circle" :loading="exportingId === item.id" @click="exportMacro(item)">
                    <template #icon><DownloadOutlined /></template>
                  </a-button>
                </a-tooltip>
                <a-popconfirm title="删除这个宏？" @confirm="deleteMacro(item)">
                  <a-button shape="circle" danger :disabled="isBusy">
                    <template #icon><DeleteOutlined /></template>
                  </a-button>
                </a-popconfirm>
              </div>
            </article>
          </div>
        </section>

        <aside class="detail-panel pink-card hover-effect">
          <div class="panel-title">
            <h2><PlayCircleOutlined /> 详情和回放</h2>
            <a-switch v-model:checked="playOptions.scaleCoordinates" checked-children="缩放" un-checked-children="原坐标" />
          </div>

          <template v-if="selected">
            <a-form layout="vertical" class="meta-form">
              <a-form-item label="宏名称">
                <a-input v-model:value="editForm.name" :disabled="isBusy" maxlength="80" class="pink-input" />
              </a-form-item>
              <a-form-item label="说明">
                <a-textarea v-model:value="editForm.description" :disabled="isBusy" :rows="3" maxlength="600" class="pink-input" />
              </a-form-item>
              <a-button block class="pink-btn ghost-btn" :disabled="isBusy || !isMetadataDirty" :loading="loading.save" @click="saveMetadata">
                保存名称和说明
              </a-button>
            </a-form>
            <div class="detail-stats">
              <div><span>录制时间</span><strong>{{ formatDate(selected.createdAt) }}</strong></div>
              <div><span>ABGI版本</span><strong>{{ selected.sourceAppVersion || '-' }}</strong></div>
              <div><span>坐标模式</span><strong>{{ selected.coordinateMode || 'absolute' }}</strong></div>
            </div>
            <a-form layout="vertical" class="play-form">
              <a-form-item label="回放速度">
                <a-slider v-model:value="playOptions.speed" :min="0.25" :max="5" :step="0.25" />
              </a-form-item>
              <a-form-item label="聚焦窗口标题">
                <a-input v-model:value="playOptions.focusWindowTitle" placeholder="可选，留空不切换窗口" class="pink-input" />
              </a-form-item>
            </a-form>
            <a-button block type="primary" class="pink-btn submit-btn" :disabled="isBusy" @click="play(selected)">
              <template #icon><PlayCircleOutlined /></template>
              回放选中宏
            </a-button>
          </template>
          <a-empty v-else description="选择一个宏查看详情" />
        </aside>
      </main>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import {
  DeleteOutlined,
  DesktopOutlined,
  DownloadOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  StopOutlined,
  UploadOutlined,
  VideoCameraOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

const router = useRouter()

const macros = ref([])
const selected = ref(null)
const keyword = ref('')
const playingId = ref('')
const exportingId = ref('')
const pollTimer = ref(null)
const previewUrls = ref({})

const form = reactive({
  name: `桌面宏-${new Date().toLocaleString('zh-CN', { hour12: false })}`,
  description: '',
  stopHotkey: 'ctrl+alt+f12',
  coordinateMode: 'absolute'
})

const playOptions = reactive({
  speed: 1,
  scaleCoordinates: true,
  focusWindowTitle: ''
})

const loading = reactive({
  list: false,
  status: false,
  start: false,
  stopRecord: false,
  stopPlay: false,
  save: false,
  import: false
})

const status = ref({
  state: 'idle',
  eventCount: 0,
  elapsedMs: 0
})

const isBusy = computed(() => status.value.state === 'recording' || status.value.state === 'playing')

const editForm = reactive({
  name: '',
  description: ''
})

const isMetadataDirty = computed(() => {
  if (!selected.value) return false
  return editForm.name !== (selected.value.name || '') || editForm.description !== (selected.value.description || '')
})

const stateText = computed(() => {
  if (status.value.state === 'recording') return '录制中'
  if (status.value.state === 'playing') return '回放中'
  return '空闲'
})

const stateColor = computed(() => {
  if (status.value.state === 'recording') return 'red'
  if (status.value.state === 'playing') return 'blue'
  return 'green'
})

const statusLine = computed(() => {
  if (status.value.state === 'recording') return `正在记录全局输入，${form.stopHotkey || 'ctrl+alt+f12'} 停止`
  if (status.value.state === 'playing') return `正在回放「${status.value.macroName || ''}」，Esc 可急停`
  return '录制鼠标与键盘操作，导出后可给其他 ABGI 直接导入'
})

const filteredMacros = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return macros.value
  return macros.value.filter((item) => `${item.name}\n${item.description}`.toLowerCase().includes(q))
})

async function loadMacros() {
  loading.list = true
  try {
    const res = await apiMethods.getMacros()
    macros.value = Array.isArray(res?.data) ? res.data : []
    syncPreviewUrls(macros.value)
    if (selected.value) {
      const next = macros.value.find((item) => item.id === selected.value.id) || null
      if (next) {
        const wasDirty = isMetadataDirty.value
        selected.value = next
        if (!wasDirty) {
          editForm.name = next.name || ''
          editForm.description = next.description || ''
        }
      } else {
        selected.value = null
        editForm.name = ''
        editForm.description = ''
      }
    }
  } catch (e) {
    message.error('宏列表加载失败')
  } finally {
    loading.list = false
  }
}

function syncPreviewUrls(items) {
  const keep = new Set(items.map((item) => item.id))
  Object.keys(previewUrls.value).forEach((id) => {
    if (!keep.has(id)) {
      window.URL.revokeObjectURL(previewUrls.value[id])
      delete previewUrls.value[id]
    }
  })
  items.forEach((item) => {
    if (item.hasPreview && !previewUrls.value[item.id]) {
      loadPreview(item.id)
    }
  })
}

async function loadPreview(id) {
  try {
    const blob = await apiMethods.getMacroPreview(id)
    if (previewUrls.value[id]) {
      window.URL.revokeObjectURL(previewUrls.value[id])
    }
    previewUrls.value[id] = window.URL.createObjectURL(blob)
  } catch (e) {
    delete previewUrls.value[id]
  }
}

async function refreshStatus() {
  loading.status = true
  try {
    const res = await apiMethods.getMacroStatus()
    status.value = res?.data || { state: 'idle' }
    if (status.value.state !== 'playing') playingId.value = ''
    if (status.value.state === 'idle') await loadMacros()
  } catch (e) {
    message.error('状态读取失败')
  } finally {
    loading.status = false
  }
}

async function refreshAll() {
  await Promise.all([loadMacros(), refreshStatus()])
}

async function startRecord() {
  if (!form.name.trim()) {
    message.warning('请先填写宏名称')
    return
  }
  loading.start = true
  try {
    const res = await apiMethods.startMacroRecord({ ...form })
    status.value = res?.data || status.value
    message.success('录制已开始')
  } catch (e) {
    message.error(e?.message || '启动录制失败')
  } finally {
    loading.start = false
  }
}

async function stopRecord() {
  loading.stopRecord = true
  try {
    const res = await apiMethods.stopMacroRecord()
    message.success(`已保存：${res?.data?.name || '宏'}`)
    await refreshAll()
  } catch (e) {
    message.error(e?.message || '停止录制失败')
  } finally {
    loading.stopRecord = false
  }
}

async function play(item) {
  playingId.value = item.id
  try {
    const res = await apiMethods.playMacro(item.id, { ...playOptions })
    status.value = res?.data || status.value
    selectMacro(item)
    message.success(`开始回放：${item.name}`)
  } catch (e) {
    message.error(e?.message || '回放失败')
    playingId.value = ''
  }
}

async function stopPlay() {
  loading.stopPlay = true
  try {
    await apiMethods.stopMacroPlay()
    message.success('已发送停止回放')
    await refreshStatus()
  } catch (e) {
    message.error(e?.message || '停止回放失败')
  } finally {
    loading.stopPlay = false
  }
}

async function deleteMacro(item) {
  try {
    await apiMethods.deleteMacro(item.id)
    message.success('已删除')
    if (selected.value?.id === item.id) {
      selected.value = null
      editForm.name = ''
      editForm.description = ''
    }
    await loadMacros()
  } catch (e) {
    message.error(e?.message || '删除失败')
  }
}

async function exportMacro(item) {
  exportingId.value = item.id
  try {
    const blob = await apiMethods.exportMacro(item.id)
    const url = window.URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${safeFileName(item.name || item.id)}.abgimacro.zip`
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.URL.revokeObjectURL(url)
  } catch (e) {
    message.error(e?.message || '导出失败')
  } finally {
    exportingId.value = ''
  }
}

async function beforeImport(file) {
  loading.import = true
  try {
    const res = await apiMethods.importMacro(file)
    message.success(`已导入：${res?.data?.name || file.name}`)
    await loadMacros()
  } catch (e) {
    message.error(e?.message || '导入失败')
  } finally {
    loading.import = false
  }
  return false
}

function selectMacro(item) {
  selected.value = item
  editForm.name = item.name || ''
  editForm.description = item.description || ''
}

function safeFileName(value) {
  return String(value || 'macro')
    .replace(/[\\/:*?"<>|]/g, '_')
    .replace(/^\.+|\.+$/g, '')
    .trim() || 'macro'
}

async function saveMetadata() {
  if (!selected.value) return
  if (!editForm.name.trim()) {
    message.warning('宏名称不能为空')
    return
  }
  loading.save = true
  try {
    const res = await apiMethods.updateMacro(selected.value.id, {
      name: editForm.name,
      description: editForm.description
    })
    const updated = res?.data
    message.success('已保存')
    await loadMacros()
    if (updated?.id) {
      const next = macros.value.find((item) => item.id === updated.id)
      if (next) selectMacro(next)
    }
  } catch (e) {
    message.error(e?.message || '保存失败')
  } finally {
    loading.save = false
  }
}

function formatMs(value) {
  const ms = Number(value || 0)
  if (ms < 1000) return `${ms}ms`
  const seconds = ms / 1000
  if (seconds < 60) return `${seconds.toFixed(1)}s`
  const minutes = Math.floor(seconds / 60)
  return `${minutes}m ${Math.round(seconds % 60)}s`
}

function formatDate(value) {
  if (!value) return '-'
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

onMounted(() => {
  refreshAll()
  pollTimer.value = window.setInterval(refreshStatus, 2000)
})

onBeforeUnmount(() => {
  if (pollTimer.value) window.clearInterval(pollTimer.value)
  Object.values(previewUrls.value).forEach((url) => window.URL.revokeObjectURL(url))
})
</script>

<style scoped>
.macro-page {
  position: relative;
  min-height: 100vh;
  padding: 24px;
  background-color: #fff0f6;
  background-image:
    radial-gradient(#ffcce6 1.6px, transparent 1.6px),
    linear-gradient(135deg, rgba(255, 240, 246, 0.96) 0%, rgba(245, 251, 255, 0.86) 100%);
  background-size: 22px 22px, auto;
  color: #333;
  overflow-x: hidden;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
}

.main-container {
  position: relative;
  z-index: 1;
  max-width: 1600px;
  margin: 0 auto;
}

.page-title {
  color: #eb2f96 !important;
  text-align: center;
  margin-bottom: 24px;
  font-weight: 700;
  text-shadow: 2px 2px 0 #fff;
  letter-spacing: 2px;
}

.pink-card {
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.92);
  border: 1px solid rgba(255, 214, 231, 0.9);
  box-shadow: 0 10px 28px rgba(235, 47, 150, 0.1);
  backdrop-filter: blur(14px);
}

.hover-effect {
  transition: transform 0.25s ease, box-shadow 0.25s ease;
}

.hover-effect:hover {
  transform: translateY(-3px);
  box-shadow: 0 14px 32px rgba(235, 47, 150, 0.15);
}

.macro-topbar {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 18px;
  padding: 24px 28px;
  margin-bottom: 24px;
}

.eyebrow {
  display: block;
  margin-bottom: 6px;
  color: #ff85c0;
  font-size: 12px;
  text-transform: uppercase;
  letter-spacing: 1.5px;
  font-weight: 800;
}

.macro-topbar h1 {
  margin: 0;
  color: #c6286d;
  font-size: 30px;
  line-height: 1.1;
  font-weight: 800;
}

.macro-topbar p {
  margin: 8px 0 0;
  color: #8d4a66;
  font-size: 15px;
}

.topbar-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  flex-wrap: wrap;
}

.macro-shell {
  display: grid;
  grid-template-columns: minmax(300px, 390px) minmax(420px, 1fr) minmax(300px, 360px);
  gap: 24px;
  align-items: start;
}

.control-panel,
.library-panel,
.detail-panel {
  padding: 20px;
}

.panel-title {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 14px;
}

.panel-title h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  color: #ff4d8d;
  font-size: 18px;
  font-weight: 700;
}

:deep(.ant-form-item-label > label) {
  color: #555;
  font-weight: 600;
}

.pink-input :deep(.ant-input),
.pink-input :deep(.ant-select-selector),
.pink-input :deep(.ant-input-affix-wrapper) {
  border-radius: 8px;
  border-color: #ffd6e7;
  background: #fff;
}

.pink-input :deep(.ant-input):focus,
.pink-input :deep(.ant-input-focused),
.pink-input :deep(.ant-select-focused .ant-select-selector),
.pink-input :deep(.ant-input-affix-wrapper-focused) {
  border-color: #ffadd2;
  box-shadow: 0 0 0 2px rgba(255, 173, 210, 0.22);
}

.pink-btn {
  border-radius: 20px;
  font-weight: 600;
}

.submit-btn {
  border: none;
  background: linear-gradient(135deg, #ff85c0 0%, #ff4d8d 100%);
  box-shadow: 0 6px 14px rgba(255, 77, 141, 0.28);
}

.submit-btn:hover {
  background: linear-gradient(135deg, #ffadd2 0%, #ff6fa2 100%);
}

.ghost-btn {
  border-color: #ffadd2;
  color: #eb2f96;
  background: #fffafd;
}

.text-btn {
  color: #999;
  background: transparent;
  border-color: transparent;
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.record-actions {
  display: grid;
  gap: 10px;
  margin: 6px 0 16px;
}

.telemetry-grid,
.detail-stats {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
  margin-bottom: 14px;
}

.telemetry-grid div,
.detail-stats div {
  padding: 10px 12px;
  background: linear-gradient(180deg, #fffafd 0%, #f4fbff 100%);
  border: 1px solid #ffd6e7;
  border-radius: 10px;
}

.telemetry-grid span,
.detail-stats span {
  display: block;
  color: #b05a7d;
  font-size: 12px;
}

.telemetry-grid strong,
.detail-stats strong {
  display: block;
  margin-top: 4px;
  color: #333;
  font-size: 14px;
  word-break: break-all;
}

.import-box {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 14px;
  color: #8d4a66;
  font-size: 13px;
}

.macro-search {
  width: 220px;
}

.macro-list {
  display: grid;
  gap: 10px;
  max-height: calc(100vh - 225px);
  overflow: auto;
  padding-right: 4px;
}

.macro-row {
  display: grid;
  grid-template-columns: 82px minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
  padding: 12px;
  border: 1px solid #ffd6e7;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.94);
  cursor: pointer;
  transition: border-color 0.15s ease, transform 0.15s ease, box-shadow 0.15s ease;
}

.macro-row:hover,
.macro-row.selected {
  border-color: #ff85c0;
  box-shadow: 0 12px 26px rgba(235, 47, 150, 0.13);
}

.macro-row:hover {
  transform: translateY(-1px);
}

.macro-thumb {
  width: 82px;
  aspect-ratio: 16 / 10;
  border-radius: 10px;
  overflow: hidden;
  background: linear-gradient(135deg, #fff0f6 0%, #e6f7ff 100%);
  display: grid;
  place-items: center;
  color: #ff85c0;
  font-size: 22px;
}

.macro-thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.macro-main {
  min-width: 0;
}

.macro-name {
  color: #333;
  font-weight: 800;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.macro-desc {
  margin-top: 3px;
  color: #8d4a66;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.macro-meta {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 7px;
  color: #eb2f96;
  font-size: 12px;
}

.macro-actions {
  display: flex;
  gap: 8px;
}

.detail-stats {
  grid-template-columns: 1fr;
  margin-top: 16px;
}

.play-form {
  margin-top: 12px;
}

@media (max-width: 1180px) {
  .macro-shell {
    grid-template-columns: 1fr 1fr;
  }
  .detail-panel {
    grid-column: 1 / -1;
  }
}

@media (max-width: 760px) {
  .macro-page {
    padding: 16px;
  }
  .macro-topbar,
  .macro-shell {
    display: block;
  }
  .macro-topbar {
    margin-bottom: 12px;
  }
  .topbar-actions {
    justify-content: flex-start;
    margin-top: 12px;
  }
  .control-panel,
  .library-panel,
  .detail-panel {
    margin-bottom: 12px;
  }
  .form-grid,
  .telemetry-grid {
    grid-template-columns: 1fr;
  }
  .macro-row {
    grid-template-columns: 64px minmax(0, 1fr);
  }
  .macro-actions {
    grid-column: 1 / -1;
    justify-content: flex-end;
  }
  .macro-thumb {
    width: 64px;
  }
}
</style>

<style>
/* 暗夜主题：望月深海靛蓝玻璃配色，仅覆盖当前页面及弹窗的暗色样式。 */
html[data-theme="dark"] .macro-page {
  background: var(--abgi-bg-gradient, #141c30) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .macro-page .page-title {
  color: var(--abgi-text, #e3e9f6) !important;
  text-shadow: none !important;
}

html[data-theme="dark"] .macro-page .pink-card {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  box-shadow: var(--abgi-shadow) !important;
  backdrop-filter: blur(12px) !important;
}

html[data-theme="dark"] .macro-page .hover-effect:hover {
  box-shadow: none !important;
}

html[data-theme="dark"] .macro-page .eyebrow,
html[data-theme="dark"] .macro-page .macro-topbar p,
html[data-theme="dark"] .macro-page .telemetry-grid span,
html[data-theme="dark"] .macro-page .detail-stats span,
html[data-theme="dark"] .macro-page .import-box,
html[data-theme="dark"] .macro-page .macro-desc,
html[data-theme="dark"] .macro-page .macro-meta {
  color: var(--abgi-text-secondary, #93a2c3) !important;
}

html[data-theme="dark"] .macro-page .macro-topbar h1,
html[data-theme="dark"] .macro-page .panel-title h2,
html[data-theme="dark"] .macro-page .ant-form-item-label > label,
html[data-theme="dark"] .macro-page .telemetry-grid strong,
html[data-theme="dark"] .macro-page .detail-stats strong,
html[data-theme="dark"] .macro-page .macro-name {
  color: var(--abgi-text, #e3e9f6) !important;
}

html[data-theme="dark"] .macro-page .pink-input .ant-input,
html[data-theme="dark"] .macro-page .pink-input .ant-select-selector,
html[data-theme="dark"] .macro-page .pink-input .ant-input-affix-wrapper {
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
}

html[data-theme="dark"] .macro-page .pink-input .ant-input:focus,
html[data-theme="dark"] .macro-page .pink-input .ant-input-focused,
html[data-theme="dark"] .macro-page .pink-input .ant-select-focused .ant-select-selector,
html[data-theme="dark"] .macro-page .pink-input .ant-input-affix-wrapper-focused,
html[data-theme="dark"] .macro-page .macro-row:hover,
html[data-theme="dark"] .macro-page .macro-row.selected {
  border-color: var(--abgi-accent, #1668dc) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
}

html[data-theme="dark"] .macro-page .submit-btn {
  background: var(--abgi-accent, #1668dc) !important;
  box-shadow: none !important;
}

html[data-theme="dark"] .macro-page .submit-btn:hover {
  background: var(--abgi-accent, #1668dc) !important;
}

html[data-theme="dark"] .macro-page .ghost-btn {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}

html[data-theme="dark"] .macro-page .text-btn {
  color: var(--abgi-text, #e3e9f6) !important;
  background: transparent !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
}

html[data-theme="dark"] .macro-page .telemetry-grid div,
html[data-theme="dark"] .macro-page .detail-stats div {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
}

html[data-theme="dark"] .macro-page .macro-row {
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
}

html[data-theme="dark"] .macro-page .macro-thumb {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}

/* 暗夜主题：补齐组件内部文字、输入控件和禁用状态，覆盖原有内联颜色。 */
html[data-theme="dark"] .macro-page {
  color: var(--abgi-text, #e3e9f6);
  color-scheme: dark;
}
html[data-theme="dark"] .macro-page :is(h1, h2, h3, h4, .ant-card-head-title, .ant-typography, .ant-form-item-label > label, .ant-statistic-content, .ant-statistic-content-value) {
  color: var(--abgi-text, #e3e9f6) !important;
  text-shadow: none !important;
}
html[data-theme="dark"] .macro-page :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-input-number-input, .ant-select-selector, .ant-picker, .ant-picker-input > input) {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .macro-page :is(input, textarea)::placeholder {
  color: var(--abgi-text-muted, #6f81a8) !important;
}
html[data-theme="dark"] .macro-page :is(.ant-card, .ant-alert, .ant-collapse, .ant-collapse-content, .ant-upload-drag, .ant-tabs-tab, .ant-radio-button-wrapper, .ant-tag:where(:not([class*="ant-tag-"]):not([style*="background"]):not([style*="color"]))) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .macro-page :is(.ant-card-head, .ant-divider, .ant-list-item) {
  border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}
html[data-theme="dark"] .macro-page :is(.ant-alert-message, .ant-alert-description, .ant-checkbox-wrapper, .ant-radio-wrapper, .ant-select-selection-item, .ant-select-arrow, .ant-collapse-header, .ant-empty-description, .ant-tabs-tab-btn) {
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .macro-page :is(.ant-btn, .ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-border-strong, rgba(160, 185, 235, 0.34)) !important;
  color: var(--abgi-text, #e3e9f6) !important;
  box-shadow: none !important;
}
html[data-theme="dark"] .macro-page :is(.ant-btn, button):disabled,
html[data-theme="dark"] .macro-page :is(.ant-input-disabled, .ant-select-disabled .ant-select-selector) {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text-muted, #6f81a8) !important;
}
html[data-theme="dark"] .macro-page :is(button, input, textarea, select):focus-visible {
  outline-color: var(--abgi-accent-text, #7fb2ff);
}

/* 暗夜主题：伪元素独立匹配，确保标签页分隔线使用深色边框。 */
html[data-theme="dark"] .macro-page .ant-tabs-nav::before {
  border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)) !important;
}

/* 望月暗色：玻璃卡片保持通透层次，主按钮与已选状态使用星海蓝高亮。 */
html[data-theme="dark"] .macro-page .ant-card {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  backdrop-filter: blur(12px) !important;
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .macro-page .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent, #1668dc) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .macro-page :is(.ant-radio-button-wrapper-checked, .ant-tabs-tab-active) {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}
html[data-theme="dark"] .macro-page .ant-btn:not(.ant-btn-primary):not(:disabled):hover {
  background: var(--abgi-surface-hover, rgba(170, 195, 245, 0.12)) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}

/* 望月暗色：录制主操作和当前宏记录使用冷蓝强调，缩略图沿用同一色系。 */
html[data-theme="dark"] .macro-page .submit-btn:not(:disabled) {
  background: var(--abgi-accent, #1668dc) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .macro-page .macro-row.selected {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
  border-color: var(--abgi-accent, #1668dc) !important;
}
html[data-theme="dark"] .macro-page .macro-thumb {
  background: var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)) !important;
  color: var(--abgi-accent-text, #7fb2ff) !important;
}
</style>
