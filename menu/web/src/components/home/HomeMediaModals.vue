<template>
  <a-modal
    v-model:open="screenshotModal.visible"
    title="🖥️ 桌面实时监控"
    :footer="null"
    :width="isMobile ? '98vw' : '80vw'"
    @cancel="closeScreenshot"
    centered
    class="anime-modal"
  >
    <div v-if="screenshotModal.visible" class="desktop-source-bar">
      <div class="desktop-source-control">
        <span class="desktop-source-label">画面来源</span>
        <a-select
          :value="screenshotModal.source"
          :loading="screenshotModal.sourcesLoading"
          class="desktop-source-select"
          @change="changeDesktopSource"
        >
          <a-select-option value="local">本机主桌面</a-select-option>
          <a-select-opt-group v-if="screenshotModal.remoteProfiles.length" label="OneRemote RDP">
            <a-select-option
              v-for="profile in screenshotModal.remoteProfiles"
              :key="profile.id"
              :value="profile.id"
            >
              {{ profile.name }} · {{ formatRemoteAccount(profile) }}
            </a-select-option>
          </a-select-opt-group>
          <!-- 团酱来源使用独立前缀，避免与本机和 RDP 档案编号冲突。 -->
          <a-select-opt-group v-if="screenshotModal.teamConnections.length" label="团酱">
            <a-select-option
              v-for="connection in screenshotModal.teamConnections"
              :key="`team-${connection.id}`"
              :value="`team:${connection.id}`"
            >
              {{ connection.displayName || connection.systemName || connection.id }}
            </a-select-option>
          </a-select-opt-group>
        </a-select>
        <a-tag v-if="selectedRemoteProfile" :color="remoteStateColor" class="remote-state-tag">
          {{ remoteStateLabel }}
        </a-tag>
        <!-- 团酱截图没有 RDP 会话状态，显示来源标识即可避免误解为本机画面。 -->
        <a-tag v-else-if="selectedTeamConnection" color="blue" class="remote-state-tag">
          团酱截图
        </a-tag>
        <a-tooltip v-if="selectedRemoteProfile && (!remoteNative || screenshotModal.localWindowActions)" :title="remoteNative ? '打开本机小窗' : '打开完整远程桌面'">
          <a-button
            type="text"
            shape="circle"
            :aria-label="remoteNative ? '打开本机小窗' : '打开完整远程桌面'"
            @click="openSelectedRemoteDesktop"
          >
            <template #icon><ExportOutlined /></template>
          </a-button>
        </a-tooltip>
      </div>
      <span v-if="screenshotModal.sourcesMessage" class="desktop-source-message">
        {{ screenshotModal.sourcesMessage }}
      </span>
    </div>

    <div :class="['screenshot-view', { 'is-remote': !isLocalDesktopSource }]">
      <div
        v-if="isLocalDesktopSource && screenshotModal.url"
        class="image-wrapper"
        @mousedown="startDrag"
        @mousemove="doDrag"
        @mouseup="stopDrag"
        @mouseleave="stopDrag"
        @wheel="handleWheel"
        @touchstart="handleTouchStart"
        @touchmove="handleTouchMove"
        @touchend="handleTouchEnd"
        :style="{ cursor: isZoomed ? (isDragging ? 'grabbing' : 'grab') : 'default' }"
      >
        <img
          :src="screenshotModal.url"
          :style="{
            transform: `scale(${zoomScale}) translate(${imagePosition.x}px, ${imagePosition.y}px)`,
            transformOrigin: 'center center'
          }"
          @load="onScreenshotLoad"
          class="live-img"
        />
      </div>
      <!-- 团酱截图沿用本机图片的缩放和拖动容器，不创建额外的远程画布连接。 -->
      <div
        v-else-if="isTeamScreenshotSource && selectedTeamConnection"
        class="image-wrapper"
        @mousedown="startDrag"
        @mousemove="doDrag"
        @mouseup="stopDrag"
        @mouseleave="stopDrag"
        @wheel="handleWheel"
        @touchstart="handleTouchStart"
        @touchmove="handleTouchMove"
        @touchend="handleTouchEnd"
        :style="{ cursor: isZoomed ? (isDragging ? 'grabbing' : 'grab') : 'default' }"
      >
        <img
          v-if="teamCanPreview"
          :src="teamScreenshotUrl"
          :style="{
            transform: `scale(${zoomScale}) translate(${imagePosition.x}px, ${imagePosition.y}px)`,
            transformOrigin: 'center center'
          }"
          @load="onScreenshotLoad"
          class="live-img"
          :alt="`${selectedTeamConnection.displayName || selectedTeamConnection.systemName || '团酱节点'} 桌面截图`"
        />
        <div v-else class="remote-empty-state">
          <a-spin v-if="teamScreenshotLoading" size="large" />
          <DesktopOutlined v-else class="remote-empty-icon" />
          <strong>团酱画面</strong>
          <span>{{ teamStatusMessage }}</span>
          <a-button
            v-if="!teamScreenshotLoading"
            type="primary"
            @click.stop="refreshTeamScreenshot"
          >
            <template #icon><ReloadOutlined /></template>
            重新获取
          </a-button>
        </div>
      </div>
      <div
        v-else-if="selectedRemoteProfile"
        class="image-wrapper"
        @mousedown="startDrag"
        @mousemove="doDrag"
        @mouseup="stopDrag"
        @mouseleave="stopDrag"
        @wheel="handleWheel"
        @touchstart="handleTouchStart"
        @touchmove="handleTouchMove"
        @touchend="handleTouchEnd"
        :style="{ cursor: isZoomed ? (isDragging ? 'grabbing' : 'grab') : 'default' }"
      >
        <OneRemoteDesktopPreview
          v-if="screenshotModal.visible && remoteCanPreview"
          :key="`${selectedRemoteProfile.id}:${screenshotModal.remoteViewerKey}`"
          :profile-id="selectedRemoteProfile.id"
          :canvas-style="remoteCanvasStyle"
          @ready="onScreenshotLoad"
        />
        <div v-else class="remote-empty-state">
          <a-spin v-if="remoteIsWaiting" size="large" />
          <DesktopOutlined v-else class="remote-empty-icon" />
          <strong>{{ remoteEmptyTitle }}</strong>
          <span>{{ remoteEmptyMessage }}</span>
          <a-button
            v-if="!remoteIsWaiting && !remoteNative"
            type="primary"
            :loading="screenshotModal.remoteStartLoading"
            @click.stop="startSelectedRemoteDesktop"
          >
            <template #icon><PlayCircleOutlined /></template>
            {{ selectedRemoteStatus?.state === 'failed' ? '重新启动并查看' : '启动并查看' }}
          </a-button>
        </div>
      </div>
      <div v-else class="loading-placeholder">Waiting for signal...</div>
    </div>
    <div
      v-if="isLocalDesktopSource || remoteCanPreview || (isTeamScreenshotSource && selectedTeamConnection)"
      class="modal-tools"
      role="toolbar"
      aria-label="桌面图片控制"
    >
      <button
        v-if="isLocalDesktopSource"
        class="modal-tool modal-tool-refresh"
        type="button"
        :aria-label="autoRefreshButtonText"
        @click="toggleAutoRefresh"
      >
        <span class="modal-tool-icon" aria-hidden="true">{{ isAutoRefresh ? 'Ⅱ' : '▶' }}</span>
        <span class="modal-tool-copy">
          <span class="modal-tool-label">{{ isAutoRefresh ? '暂停刷新' : '继续刷新' }}</span>
          <span class="modal-tool-hint">{{ isAutoRefresh ? '自动更新中' : '已暂停' }}</span>
        </span>
      </button>
      <button
        v-else-if="isTeamScreenshotSource"
        class="modal-tool modal-tool-refresh"
        type="button"
        :aria-label="isAutoRefresh ? '暂停团酱截图自动刷新' : '继续团酱截图自动刷新'"
        @click="toggleAutoRefresh"
      >
        <span class="modal-tool-icon" aria-hidden="true">{{ isAutoRefresh ? 'Ⅱ' : '▶' }}</span>
        <span class="modal-tool-copy">
          <span class="modal-tool-label">{{ isAutoRefresh ? '暂停刷新' : '继续刷新' }}</span>
          <span class="modal-tool-hint">{{ isAutoRefresh ? '团酱截图更新中' : '已暂停' }}</span>
        </span>
      </button>
      <button
        v-else
        class="modal-tool modal-tool-refresh"
        type="button"
        aria-label="重新连接远程画面"
        @click="refreshSelectedRemotePreview"
      >
        <span class="modal-tool-icon" aria-hidden="true"><ReloadOutlined /></span>
        <span class="modal-tool-copy">
          <span class="modal-tool-label">重新连接</span>
          <span class="modal-tool-hint">OneRemote 实时画面</span>
        </span>
      </button>
      <button class="modal-tool modal-tool-compact" type="button" aria-label="缩小图片" @click="zoomOut">
        <span class="modal-tool-icon" aria-hidden="true">−</span>
        <span class="modal-tool-label">缩小</span>
      </button>
      <button class="modal-tool modal-tool-compact" type="button" aria-label="放大图片" @click="zoomIn">
        <span class="modal-tool-icon" aria-hidden="true">＋</span>
        <span class="modal-tool-label">放大</span>
      </button>
      <button class="modal-tool modal-tool-compact" type="button" aria-label="适应图片" @click="fitImage">
        <span class="modal-tool-icon modal-tool-fit-icon" aria-hidden="true">⤢</span>
        <span class="modal-tool-label">适应</span>
      </button>
    </div>
  </a-modal>

  <a-modal
    v-model:open="uploadBgiModal.visible"
    title="📦 上传 BGI 更新包"
    :confirm-loading="uploadBgiModal.loading"
    @ok="handleUploadBgiOk"
    @cancel="handleUploadBgiCancel"
    ok-text="开始上传"
    cancel-text="取消"
    class="anime-modal"
  >
    <div class="upload-area">
      <input
        ref="fileInputRef"
        type="file"
        accept=".zip,.7z"
        @change="handleBgiFileSelect"
        style="display: none"
      />
      <a-button size="large" @click="openFilePicker">
        📂 选择压缩包 (.zip / .7z)
      </a-button>
      <div v-if="uploadBgiModal.selectedFile" class="file-info">
        <p>已选: {{ uploadBgiModal.selectedFile.name }}</p>
        <p>大小: {{ (uploadBgiModal.selectedFile.size / 1024 / 1024).toFixed(2) }} MB</p>
      </div>
      <div v-if="uploadBgiModal.uploadProgress > 0" class="progress-bar">
        <div class="progress-fill" :style="{ width: `${uploadBgiModal.uploadProgress}%` }">
          {{ uploadBgiModal.uploadProgress }}%
        </div>
      </div>
    </div>
  </a-modal>
</template>

<script setup>
import { computed, ref } from 'vue'
import {
  DesktopOutlined,
  ExportOutlined,
  PlayCircleOutlined,
  ReloadOutlined
} from '@ant-design/icons-vue'
import OneRemoteDesktopPreview from './OneRemoteDesktopPreview.vue'
import { usesNativeDesktop } from '@/utils/openRemoteDesktop'

const props = defineProps({
  screenshotModal: { type: Object, required: true },
  uploadBgiModal: { type: Object, required: true },
  isMobile: { type: Boolean, default: false },
  isAutoRefresh: { type: Boolean, default: true },
  isZoomed: { type: Boolean, default: false },
  isDragging: { type: Boolean, default: false },
  zoomScale: { type: Number, default: 1 },
  imagePosition: { type: Object, required: true },
  autoRefreshButtonText: { type: String, default: '' },
  closeScreenshot: { type: Function, required: true },
  startDrag: { type: Function, required: true },
  doDrag: { type: Function, required: true },
  stopDrag: { type: Function, required: true },
  handleWheel: { type: Function, required: true },
  handleTouchStart: { type: Function, required: true },
  handleTouchMove: { type: Function, required: true },
  handleTouchEnd: { type: Function, required: true },
  onScreenshotLoad: { type: Function, required: true },
  toggleAutoRefresh: { type: Function, required: true },
  zoomOut: { type: Function, required: true },
  zoomIn: { type: Function, required: true },
  fitImage: { type: Function, required: true },
  changeDesktopSource: { type: Function, required: true },
  startSelectedRemoteDesktop: { type: Function, required: true },
  openSelectedRemoteDesktop: { type: Function, required: true },
  refreshSelectedRemotePreview: { type: Function, required: true },
  refreshTeamScreenshot: { type: Function, required: true },
  handleUploadBgiOk: { type: Function, required: true },
  handleUploadBgiCancel: { type: Function, required: true },
  handleBgiFileSelect: { type: Function, required: true }
})

const fileInputRef = ref(null)

const isLocalDesktopSource = computed(() => props.screenshotModal.source === 'local')
// 团酱来源使用 team: 前缀，便于与 OneRemote 档案 ID 区分。
const isTeamScreenshotSource = computed(() => String(props.screenshotModal.source || '').startsWith('team:'))
const selectedRemoteProfile = computed(() => (
  props.screenshotModal.remoteProfiles.find((profile) => profile.id === props.screenshotModal.source) || null
))
// 根据当前来源前缀读取对应的团酱节点。
const selectedTeamConnection = computed(() => {
  if (!isTeamScreenshotSource.value) return null
  const id = String(props.screenshotModal.source).slice('team:'.length)
  return props.screenshotModal.teamConnections.find((connection) => String(connection.id) === id) || null
})
// 团酱截图状态统一由加载、错误和空图三种情况组成。
const teamScreenshotUrl = computed(() => props.screenshotModal.teamScreenshotUrl || '')
const teamScreenshotLoading = computed(() => props.screenshotModal.teamScreenshotLoading === true)
const teamStatusMessage = computed(() => {
  if (teamScreenshotLoading.value) return '正在读取团酱画面'
  if (props.screenshotModal.teamScreenshotError) return props.screenshotModal.teamScreenshotError
  return '暂无团酱截图'
})
const teamCanPreview = computed(() => Boolean(teamScreenshotUrl.value))
const selectedRemoteStatus = computed(() => (
  props.screenshotModal.remoteStatuses.find((status) => status.profileId === selectedRemoteProfile.value?.id) || null
))
const remoteNative = computed(() => usesNativeDesktop(selectedRemoteProfile.value?.id, selectedRemoteStatus.value, props.screenshotModal.nativeProfiles))
const remoteCanPreview = computed(() => !remoteNative.value && (
  selectedRemoteStatus.value?.desired === true &&
  ['connected', 'reconnecting'].includes(selectedRemoteStatus.value?.state)
))
const remoteIsStarting = computed(() => selectedRemoteStatus.value?.state === 'starting')
const remoteStatusIsLoading = computed(() => (
  (props.screenshotModal.sourcesLoading || props.screenshotModal.remoteStatusLoading) &&
  !selectedRemoteStatus.value
))
const remoteIsWaiting = computed(() => remoteIsStarting.value || remoteStatusIsLoading.value)
const remoteCanvasStyle = computed(() => ({
  transform: `scale(${props.zoomScale}) translate(${props.imagePosition.x}px, ${props.imagePosition.y}px)`,
  transformOrigin: 'center center'
}))

const remoteStateLabel = computed(() => ({
  starting: '连接中',
  connected: '已连接',
  reconnecting: '重连中',
  failed: '连接失败',
  stopped: '未启动'
}[selectedRemoteStatus.value?.state] || '未启动'))

const remoteStateColor = computed(() => ({
  starting: 'processing',
  connected: 'success',
  reconnecting: 'warning',
  failed: 'error'
}[selectedRemoteStatus.value?.state] || 'default'))

const remoteEmptyTitle = computed(() => {
  if (remoteNative.value) return '本机小窗'
  if (remoteStatusIsLoading.value) return '正在读取 RDP 状态'
  if (remoteIsStarting.value) return 'RDP 正在启动'
  return selectedRemoteStatus.value?.state === 'failed' ? 'RDP 连接失败' : 'RDP 档案未启动'
})

const remoteEmptyMessage = computed(() => {
  if (selectedRemoteStatus.value?.lastError) return selectedRemoteStatus.value.lastError
  if (remoteNative.value) return '此账号的画面在 ABGI 主机上显示'
  if (remoteStatusIsLoading.value) return '正在确认当前档案的连接状态'
  if (remoteIsStarting.value) return '正在登录 Windows 会话，请稍候'
  return `${selectedRemoteProfile.value?.name || '当前档案'} 尚未建立托管连接`
})

const formatRemoteAccount = (profile) => (
  profile.domain ? `${profile.domain}\\${profile.username}` : profile.username
)

const openFilePicker = () => {
  fileInputRef.value?.click()
}
</script>

<style scoped>
.anime-modal :deep(.ant-modal-content) {
  border-radius: 20px;
  border: 3px solid #ffcce6;
  background: #fff0f5;
}

.anime-modal :deep(.ant-modal-header) {
  background: transparent;
  border-bottom: 2px dashed #ffb6c1;
}

.anime-modal :deep(.ant-modal-title) {
  color: #ff3385;
  text-align: center;
}

.desktop-source-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 42px;
  margin-bottom: 10px;
}

.desktop-source-control {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1;
}

.desktop-source-label {
  flex: 0 0 auto;
  color: #8f2555;
  font-size: 13px;
  font-weight: 800;
}

.desktop-source-select {
  width: min(420px, 100%);
  min-width: 180px;
}

.remote-state-tag {
  flex: 0 0 auto;
  margin-inline-end: 0;
}

.desktop-source-message {
  color: #a34a72;
  font-size: 12px;
  text-align: right;
}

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

.screenshot-view.is-remote {
  min-height: 320px;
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

.remote-empty-state {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 10px;
  width: 100%;
  min-height: 320px;
  padding: 28px;
  color: #d8dfe6;
  text-align: center;
  background: #090b0d;
}

.remote-empty-state > span:not(.anticon) {
  max-width: 560px;
  color: #aeb8c2;
  word-break: break-word;
}

.remote-empty-icon {
  font-size: 34px;
}

.modal-tools {
  display: flex;
  gap: 10px;
  justify-content: stretch;
  align-items: center;
  padding: 10px;
  border: 1px solid rgba(255, 157, 195, 0.48);
  border-radius: 18px;
  background: linear-gradient(135deg, rgba(255, 250, 253, 0.92), rgba(255, 237, 246, 0.74));
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.9), 0 8px 20px rgba(173, 48, 102, 0.08);
}

.modal-tool {
  display: flex;
  align-items: center;
  min-height: 58px;
  padding: 8px 12px;
  border: 1px solid rgba(214, 107, 150, 0.36);
  border-radius: 14px;
  color: #8f2555;
  background: rgba(255, 255, 255, 0.86);
  box-shadow: 0 4px 10px rgba(164, 46, 94, 0.08);
  text-shadow: none;
  transition: transform 0.2s ease, border-color 0.2s ease, box-shadow 0.2s ease, background 0.2s ease;
}

.modal-tool:hover {
  color: #8f2555;
  border-color: rgba(214, 71, 131, 0.68);
  background: #fff;
  box-shadow: 0 7px 16px rgba(164, 46, 94, 0.14);
  transform: translateY(-1px);
}

.modal-tool:focus-visible {
  outline: 3px solid rgba(255, 102, 163, 0.3);
  outline-offset: 2px;
}

.modal-tool:active {
  transform: translateY(1px) scale(0.98);
}

.modal-tool-refresh {
  flex: 1.8;
  justify-content: flex-start;
  gap: 10px;
  padding-inline: 16px;
  color: #fff;
  background: linear-gradient(135deg, #c72d70 0%, #f35b9c 100%);
  border-color: transparent;
  box-shadow: 0 8px 16px rgba(190, 42, 103, 0.24);
}

.modal-tool-refresh:hover {
  color: #fff;
  background: linear-gradient(135deg, #b92363 0%, #ed4e92 100%);
}

.modal-tool-compact {
  flex: 0.72;
  flex-direction: column;
  gap: 1px;
  line-height: 1.1;
}

.modal-tool-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  flex: 0 0 30px;
  border-radius: 10px;
  color: #a72a60;
  background: rgba(255, 221, 235, 0.9);
  font-size: 22px;
  font-weight: 800;
  line-height: 1;
}

.modal-tool-refresh .modal-tool-icon {
  color: #a3265b;
  background: rgba(255, 255, 255, 0.92);
}

.modal-tool-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  align-items: flex-start;
}

.modal-tool-label {
  font-size: 15px;
  font-weight: 800;
  letter-spacing: 0.02em;
}

.modal-tool-hint {
  margin-top: 3px;
  color: rgba(255, 255, 255, 0.78);
  font-size: 11px;
  font-weight: 600;
}

.modal-tool-compact .modal-tool-label {
  color: #8f2555;
  font-size: 13px;
}

.modal-tool-fit-icon {
  font-size: 20px;
}

.loading-placeholder {
  color: #ff66a3;
}

.upload-area {
  display: flex;
  flex-direction: column;
  gap: 14px;
  align-items: center;
  padding: 12px 0;
}

.file-info {
  text-align: center;
  color: #d95d93;
}

.progress-bar {
  width: 100%;
  max-width: 320px;
  background: rgba(255, 204, 230, 0.5);
  border-radius: 999px;
  overflow: hidden;
}

.progress-fill {
  min-height: 28px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-weight: 700;
  background: linear-gradient(135deg, #ff99cc 0%, #ff66a3 100%);
}

@media (max-width: 576px) {
  .desktop-source-bar,
  .desktop-source-control {
    align-items: stretch;
    flex-direction: column;
  }

  .desktop-source-bar {
    gap: 6px;
  }

  .desktop-source-control {
    position: relative;
    padding-right: 38px;
  }

  .desktop-source-control > :deep(.ant-btn) {
    position: absolute;
    right: 0;
    bottom: 0;
  }

  .desktop-source-select {
    width: 100%;
  }

  .remote-state-tag {
    align-self: flex-start;
  }

  .desktop-source-message {
    text-align: left;
  }

  .screenshot-view.is-remote,
  .remote-empty-state {
    min-height: 240px;
  }

  .modal-tools {
    gap: 7px;
    padding: 8px;
  }

  .modal-tool {
    min-height: 54px;
    padding: 7px 8px;
    border-radius: 12px;
  }

  .modal-tool-refresh {
    flex: 1.45;
    gap: 7px;
    padding-inline: 10px;
  }

  .modal-tool-compact {
    flex: 0.68;
  }

  .modal-tool-icon {
    width: 26px;
    height: 26px;
    flex-basis: 26px;
    border-radius: 8px;
    font-size: 19px;
  }

  .modal-tool-label {
    font-size: 13px;
  }

  .modal-tool-compact .modal-tool-label {
    font-size: 12px;
  }

  .modal-tool-hint {
    font-size: 10px;
  }
}
</style>

<style>
/* 深色玻璃：截图和上传弹窗使用不透明浮层，远程内容周边保留深色衬底。 */
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .ant-modal-content {
  background: var(--abgi-surface-solid, #1c1c1e);
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f5f5f7);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .ant-modal-header { background: var(--abgi-surface-solid, #1c1c1e); border-bottom-color: var(--abgi-separator, rgba(255, 255, 255, 0.1)); }
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .ant-modal-title { color: var(--abgi-text, #f5f5f7); }
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) :is(.screenshot-view, .remote-empty-state) { background: var(--abgi-field, rgba(44, 44, 46, 0.72)); color: var(--abgi-text, #f5f5f7); }
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) :is(.desktop-source-label, .modal-tool-label) { color: var(--abgi-text, #f5f5f7); }
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) :is(.desktop-source-message, .remote-empty-state > span:not(.anticon), .modal-tool-hint, .file-info, .loading-placeholder) { color: var(--abgi-text-secondary, #a1a1a6); }
/* 深色玻璃：工具栏使用玻璃面板，按钮悬停与焦点通过蓝色边框突出。 */
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools {
  background: var(--abgi-surface, rgba(28, 28, 30, 0.72));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45));
}
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool,
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool-refresh {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78));
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f5f5f7);
  box-shadow: none;
}
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool:hover,
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool-refresh:hover {
  background: var(--abgi-surface-hover, rgba(10, 132, 255, 0.16));
  border-color: var(--abgi-accent, #0a84ff);
  color: var(--abgi-accent-text, #409cff);
  box-shadow: none;
}
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool:focus-visible { outline-color: var(--abgi-accent-text, #409cff); }
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool-icon,
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool-refresh .modal-tool-icon { background: var(--abgi-accent-soft, rgba(10, 132, 255, 0.2)); color: var(--abgi-accent-text, #409cff); }
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .modal-tools .modal-tool-compact .modal-tool-label { color: var(--abgi-text, #f5f5f7); }
/* 深色玻璃：上传轨道使用次级底色，进度填充统一蓝色。 */
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .upload-area .progress-bar { background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78)); }
html[data-theme="dark"] .anime-modal:has(:is(.screenshot-view, .upload-area)) .upload-area .progress-fill { background: var(--abgi-accent, #0a84ff); color: #ffffff; }
</style>
