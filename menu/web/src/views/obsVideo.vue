<template>
  <div class="obs-console">
    <div class="sky-bg" aria-hidden="true">
      <span class="cloud cloud-1"></span>
      <span class="cloud cloud-2"></span>
      <span class="sakura sakura-1"></span>
      <span class="sakura sakura-2"></span>
      <span class="sakura sakura-3"></span>
    </div>

    <header class="console-header">
      <div class="console-title-block">
        <div class="product-mark"><VideoCameraOutlined /></div>
        <div>
          <p class="eyebrow">SAKURA OBS STUDIO</p>
          <h1>OBS 录制小屋</h1>
          <p class="version-line">
            OBS {{ status.obsVersion || '--' }} · WebSocket {{ status.webSocketVersion || '--' }}
          </p>
        </div>
      </div>
      <div class="header-actions">
        <a-tag :color="status.connected ? 'success' : 'error'" class="connection-tag">
          <WifiOutlined v-if="status.connected" />
          <DisconnectOutlined v-else />
          {{ status.connected ? '已连接' : '未连接' }}
        </a-tag>
        <a-tooltip title="刷新状态和资源">
          <a-button :loading="loading.status || loading.inventory" @click="refreshAll" aria-label="刷新">
            <ReloadOutlined />
          </a-button>
        </a-tooltip>
        <a-tooltip title="返回首页">
          <a-button @click="goHome" aria-label="返回首页"><HomeOutlined /></a-button>
        </a-tooltip>
      </div>
    </header>

    <section class="output-rail" aria-label="OBS 输出状态">
      <div class="output-lane" :class="{ active: status.recording.active, paused: status.recording.paused }">
        <span class="lane-signal record-signal"></span>
        <div class="lane-copy">
          <span>录制</span>
          <strong>{{ status.recording.paused ? '已暂停' : status.recording.active ? '运行中' : '待机' }}</strong>
        </div>
        <code>{{ formatDuration(status.recording.durationMs, status.recording.timecode) }}</code>
      </div>
      <div class="output-lane" :class="{ active: status.replayBuffer.active }">
        <span class="lane-signal replay-signal"></span>
        <div class="lane-copy"><span>回放缓冲</span><strong>{{ status.replayBuffer.active ? '运行中' : '待机' }}</strong></div>
        <code>{{ status.replayBuffer.active ? 'READY' : '--' }}</code>
      </div>
      <div class="output-lane" :class="{ active: status.stream.active, warning: status.stream.reconnecting }">
        <span class="lane-signal stream-signal"></span>
        <div class="lane-copy">
          <span>推流</span>
          <strong>{{ status.stream.reconnecting ? '重连中' : status.stream.active ? '运行中' : '待机' }}</strong>
        </div>
        <code>{{ formatDuration(status.stream.durationMs, status.stream.timecode) }}</code>
      </div>
      <div class="health-strip">
        <div><span>FPS</span><strong>{{ Number(status.health.fps || 0).toFixed(1) }}</strong></div>
        <div><span>CPU</span><strong>{{ Number(status.health.cpuPercent || 0).toFixed(1) }}%</strong></div>
        <div><span>内存</span><strong>{{ Number(status.health.memoryMb || 0).toFixed(0) }} MB</strong></div>
        <div :class="{ danger: status.health.availableDiskSpaceMb > 0 && status.health.availableDiskSpaceMb < 10240 }">
          <span>可用磁盘</span><strong>{{ formatDisk(status.health.availableDiskSpaceMb) }}</strong>
        </div>
        <div :class="{ danger: outputDropRate > 1 }"><span>输出丢帧</span><strong>{{ outputDropRate.toFixed(2) }}%</strong></div>
      </div>
    </section>

    <a-alert
      v-if="!status.connected || status.lastError"
      class="connection-alert"
      :type="status.connected ? 'warning' : 'error'"
      show-icon
      :message="status.connected ? 'OBS 最近一次请求异常' : '无法连接 OBS'"
      :description="status.lastError || '确认 OBS 已运行、WebSocket 已开启，并检查地址和密码。'"
    >
      <template #action><a-button size="small" @click="refreshAll">重试</a-button></template>
    </a-alert>
    <a-alert
      v-if="status.directoryMismatch"
      class="connection-alert"
      type="warning"
      show-icon
      message="录制目录不一致"
      :description="`OBS: ${status.recordDirectory}；ABGI: ${status.configuredSavePath}`"
    />

    <main class="workbench">
      <aside class="control-panel panel-surface">
        <section class="control-section">
          <div class="section-heading"><span>录制</span><small>{{ formatBytes(status.recording.bytes) }}</small></div>
          <div class="primary-actions">
            <a-button
              type="primary"
              danger
              size="large"
              :disabled="!status.connected || status.recording.active"
              :loading="isBusy('record-start')"
              @click="startRecording"
            ><PlayCircleOutlined />开始</a-button>
            <a-button
              size="large"
              :disabled="!status.connected"
              :loading="isBusy('record-stop')"
              @click="stopRecording"
            ><StopOutlined />停止</a-button>
          </div>
          <a-input v-model:value="recordingName" placeholder="停止后保存名称（可选）" :maxlength="80" />
          <div class="tool-grid">
            <a-tooltip :title="capabilityTitle('pauseRecording', '暂停当前录制')">
              <a-button
                :disabled="!can('pauseRecording') || !status.recording.active || status.recording.paused"
                :loading="isBusy('record-pause')"
                @click="runCommand('record-pause', apiMethods.PauseRecording, '录制已暂停')"
              ><PauseOutlined />暂停</a-button>
            </a-tooltip>
            <a-tooltip :title="capabilityTitle('resumeRecording', '恢复当前录制')">
              <a-button
                :disabled="!can('resumeRecording') || !status.recording.paused"
                :loading="isBusy('record-resume')"
                @click="runCommand('record-resume', apiMethods.ResumeRecording, '录制已恢复')"
              ><StepForwardOutlined />恢复</a-button>
            </a-tooltip>
            <a-tooltip :title="capabilityTitle('splitRecording', '开始新的录制文件')">
              <a-button
                :disabled="!can('splitRecording') || !status.recording.active"
                :loading="isBusy('record-split')"
                @click="runCommand('record-split', apiMethods.SplitRecording, '已开始新的录制分段')"
              ><ScissorOutlined />分段</a-button>
            </a-tooltip>
          </div>
          <div class="inline-command">
            <a-input v-model:value="chapterName" placeholder="章节名称" :disabled="!can('recordChapter') || !status.recording.active" @pressEnter="createChapter" />
            <a-tooltip :title="capabilityTitle('recordChapter', 'Hybrid MP4 章节标记')">
              <a-button :disabled="!chapterName.trim() || !can('recordChapter') || !status.recording.active" :loading="isBusy('record-chapter')" @click="createChapter" aria-label="添加章节">
                <TagsOutlined />
              </a-button>
            </a-tooltip>
          </div>
        </section>

        <section class="control-section">
          <div class="section-heading">
            <span>回放缓冲</span>
            <small>{{ !replayBufferAvailable && status.connected ? 'OBS 未启用' : status.replayBuffer.active ? '可保存' : '未启动' }}</small>
          </div>
          <div class="tool-grid">
            <a-button :disabled="!replayBufferAvailable || status.replayBuffer.active" :loading="isBusy('replay-start')" @click="runCommand('replay-start', apiMethods.StartReplayBuffer, '回放缓冲已启动')"><PlayCircleOutlined />启动</a-button>
            <a-button :disabled="!replayBufferAvailable" :loading="isBusy('replay-stop')" @click="runCommand('replay-stop', apiMethods.StopReplayBuffer, '回放缓冲已停止')"><StopOutlined />停止</a-button>
          </div>
          <a-input v-model:value="replayName" placeholder="回放保存名称（可选）" :maxlength="80" :disabled="!replayBufferAvailable" />
          <a-button block type="primary" class="replay-save" :disabled="!replayBufferAvailable || !status.replayBuffer.active" :loading="isBusy('replay-save')" @click="saveReplay"><SaveOutlined />保存回放片段</a-button>
          <a-alert
            v-if="status.connected && !replayBufferAvailable"
            class="feature-hint"
            type="info"
            show-icon
            message="OBS 未启用回放缓存"
            description="请在 OBS“设置 -> 输出”中启用“回放缓存（Replay Buffer）”。"
          />
        </section>

        <section class="control-section">
          <div class="section-heading"><span>推流</span><small>{{ streamQuality }}</small></div>
          <div class="primary-actions">
            <a-button type="primary" :disabled="!can('streamControl') || status.stream.active" :loading="isBusy('stream-start')" @click="startStream"><CloudUploadOutlined />开始推流</a-button>
            <a-button :disabled="!can('streamControl')" :loading="isBusy('stream-stop')" @click="stopStream"><StopOutlined />停止</a-button>
          </div>
          <a-alert
            v-if="streamError"
            class="stream-alert"
            type="error"
            show-icon
            closable
            message="推流未启动"
            :description="streamError"
            @close="streamError = ''"
          />
        </section>
      </aside>

      <section class="preview-panel panel-surface">
        <div class="panel-heading">
          <div><p class="eyebrow">PLAYBACK</p><h2>{{ currentVideo?.name || '录制预览' }}</h2></div>
          <a-button v-if="currentVideo" size="small" @click="closePlayer">关闭</a-button>
        </div>
        <div class="video-stage">
          <video v-if="currentVideo" ref="videoRef" controls autoplay :src="videoURL" @ratechange="syncPlaybackRate">当前浏览器无法播放此视频。</video>
          <div v-else class="empty-stage">
            <VideoCameraOutlined />
            <strong>从媒体列表选择录制</strong>
            <span>播放器支持浏览器可解码的 OBS 输出格式</span>
          </div>
        </div>
        <div class="preview-toolbar">
          <span>播放速度</span>
          <a-segmented v-model:value="playbackRate" :options="playbackRates" @change="applyPlaybackRate" />
          <span class="current-scene">当前场景：<strong>{{ status.currentScene || '--' }}</strong></span>
        </div>
      </section>

      <aside class="resource-panel panel-surface">
        <a-tabs v-model:activeKey="activeResourceTab" size="small">
          <a-tab-pane key="media" tab="媒体">
            <div class="resource-tools">
              <a-input-search v-model:value="videoSearch" placeholder="搜索录制文件" allow-clear />
              <a-tooltip title="清空所有视频">
                <a-button danger :disabled="!videos.length" :loading="isBusy('media-clear')" @click="confirmDeleteAll" aria-label="清空所有视频"><DeleteOutlined /></a-button>
              </a-tooltip>
            </div>
            <div class="resource-list media-list">
              <button v-for="video in filteredVideos" :key="mediaKey(video)" type="button" class="media-row" :class="{ selected: mediaKey(currentVideo) === mediaKey(video) }" @click="playVideo(video)">
                <span class="file-type">{{ String(video.extension || '').replace('.', '').toUpperCase() || 'VIDEO' }}</span>
                <span class="media-copy"><strong>{{ video.name }}</strong><small>{{ formatBytes(video.sizeBytes) }} · {{ video.modifiedTime }}</small></span>
                <a-button danger type="text" size="small" @click.stop="confirmDeleteVideo(video)" aria-label="删除视频"><DeleteOutlined /></a-button>
              </button>
              <a-empty v-if="!loading.videos && !filteredVideos.length" description="没有找到录制文件" />
              <a-spin v-if="loading.videos" class="list-spinner" />
            </div>
          </a-tab-pane>

          <a-tab-pane key="scenes" tab="场景">
            <div class="resource-list scene-list">
              <section v-for="scene in inventory.scenes" :key="scene.uuid || scene.name" class="scene-group">
                <button type="button" class="scene-row" :class="{ current: scene.current }" :disabled="!can('sceneControl')" @click="switchScene(scene)">
                  <span class="scene-indicator"></span><strong>{{ scene.name }}</strong><small>{{ scene.current ? '节目场景' : `${scene.items.length} 个来源` }}</small>
                </button>
                <div v-if="scene.current" class="source-list">
                  <div v-for="item in scene.items" :key="item.id" class="source-row">
                    <div><strong>{{ item.sourceName }}</strong><small>{{ item.inputKind || item.sourceType }}</small></div>
                    <div class="source-actions">
                      <a-tooltip title="保存来源截图">
                        <a-button type="text" size="small" :disabled="!can('sourceScreenshot')" :loading="isBusy(`shot-${item.id}`)" @click="takeScreenshot(item)" aria-label="保存来源截图"><CameraOutlined /></a-button>
                      </a-tooltip>
                      <a-switch :checked="item.enabled" :disabled="!can('sceneItemControl')" @change="(value) => setSceneItem(scene, item, value)">
                        <template #checkedChildren><EyeOutlined /></template>
                        <template #unCheckedChildren><EyeInvisibleOutlined /></template>
                      </a-switch>
                    </div>
                  </div>
                </div>
              </section>
              <a-empty v-if="!loading.inventory && !inventory.scenes.length" description="未读取到场景" />
            </div>
          </a-tab-pane>

          <a-tab-pane key="audio" tab="音频">
            <div class="resource-list audio-list">
              <div v-for="input in inventory.inputs" :key="input.uuid || input.name" class="audio-row">
                <div class="audio-title"><strong>{{ input.name }}</strong><small>{{ Math.round(input.volumePercent) }}%</small></div>
                <div class="audio-controls">
                  <a-slider :value="input.volumePercent" :min="0" :max="100" :disabled="!can('inputVolumeControl')" @afterChange="(value) => setInputVolume(input, value)" />
                  <a-tooltip :title="input.muted ? '取消静音' : '静音'">
                    <a-button :danger="input.muted" :disabled="!can('inputMuteControl')" :loading="isBusy(`mute-${input.uuid || input.name}`)" @click="setInputMute(input, !input.muted)" :aria-label="input.muted ? '取消静音' : '静音'">
                      <AudioMutedOutlined v-if="input.muted" /><AudioOutlined v-else />
                    </a-button>
                  </a-tooltip>
                </div>
              </div>
              <a-empty v-if="!loading.inventory && !inventory.inputs.length" description="未读取到音频输入" />
            </div>
          </a-tab-pane>
        </a-tabs>
      </aside>
    </main>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { Modal, message, notification } from 'ant-design-vue'
import {
  AudioMutedOutlined,
  AudioOutlined,
  CameraOutlined,
  CloudUploadOutlined,
  DeleteOutlined,
  DisconnectOutlined,
  EyeInvisibleOutlined,
  EyeOutlined,
  HomeOutlined,
  PauseOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  SaveOutlined,
  ScissorOutlined,
  StepForwardOutlined,
  StopOutlined,
  TagsOutlined,
  VideoCameraOutlined,
  WifiOutlined
} from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'
import {
  canUseCapability,
  createPollingController,
  emptyOBSStatus,
  formatBytes,
  formatDuration,
  mediaKey,
  normalizeOBSStatus,
  skippedFrameRate,
  sortVideos
} from './obsVideo.helpers.mjs'

// 聚合状态高频刷新，资源清单和媒体列表只在进入页面或执行相关操作后刷新。
const status = reactive(emptyOBSStatus())
const inventory = reactive({ scenes: [], inputs: [] })
const videos = ref([])
const currentVideo = ref(null)
const videoRef = ref(null)
const videoSearch = ref('')
const recordingName = ref('')
const replayName = ref('')
const chapterName = ref('')
const streamError = ref('')
const activeResourceTab = ref('media')
const playbackRate = ref(1)
const playbackRates = [1, 2, 5, 8].map((value) => ({ label: `${value}x`, value }))
const busyKeys = ref(new Set())
const loading = reactive({ status: false, inventory: false, videos: false })

// 轮询控制器负责页面可见性切换和卸载清理，避免后台标签页持续请求 OBS。
const polling = createPollingController({
  tick: () => fetchStatus({ quiet: true }),
  delay: 2000,
  isHidden: () => document.hidden,
  setIntervalFn: (callback, delay) => window.setInterval(callback, delay),
  clearIntervalFn: timer => window.clearInterval(timer)
})

// 派生状态只负责展示，不在计算属性中发起请求或修改服务端状态。
const filteredVideos = computed(() => sortVideos(videos.value, videoSearch.value))
const videoURL = computed(() => currentVideo.value ? getVideoStreamURL(mediaKey(currentVideo.value)) : '')
const outputDropRate = computed(() => skippedFrameRate(status.health.outputSkippedFrames, status.health.outputTotalFrames))
const replayBufferAvailable = computed(() => canUseCapability(status, 'replayBufferControl'))
const streamQuality = computed(() => {
  if (status.stream.reconnecting) return '正在重连'
  if (!status.stream.active) return '待机'
  const congestion = Number(status.stream.congestion || 0)
  return congestion > 0.8 ? '拥塞' : congestion > 0.4 ? '波动' : '稳定'
})

function replaceReactive(target, source) {
  Object.keys(target).forEach((key) => delete target[key])
  Object.assign(target, source)
}

function getErrorMessage(error) {
  // Axios 拦截器可能直接抛出后端响应包，也可能保留原始 response，两个形态都要兼容。
  return error?.msg || error?.response?.data?.msg || error?.error || error?.message || '请求失败'
}

function getToken() {
  return localStorage.getItem('aBgiToken') || ''
}

function getVideoStreamURL(path) {
  const token = getToken()
  return `/api/abgiObs/PlayVideoStream?path=${encodeURIComponent(path)}&tk=${encodeURIComponent(token)}`
}

function isBusy(key) {
  return busyKeys.value.has(key)
}

function setBusy(key, value) {
  // 替换 Set 实例以触发 Vue 响应式更新，同时允许不同控制命令并行显示加载状态。
  const next = new Set(busyKeys.value)
  value ? next.add(key) : next.delete(key)
  busyKeys.value = next
}

function can(capability) {
  return canUseCapability(status, capability)
}

function capabilityTitle(capability, title) {
  return can(capability) ? title : '当前 OBS 版本不支持此操作'
}

function formatDisk(megabytes) {
  const value = Number(megabytes) || 0
  return value >= 1024 ? `${(value / 1024).toFixed(1)} GB` : `${value.toFixed(0)} MB`
}

// fetchStatus 是唯一的聚合状态入口，离线时也用完整默认结构覆盖旧快照。
async function fetchStatus({ quiet = false } = {}) {
  if (!quiet) loading.status = true
  try {
    const response = await apiMethods.GetOBSStatus()
    replaceReactive(status, normalizeOBSStatus(response?.msg))
  } catch (error) {
    replaceReactive(status, normalizeOBSStatus({ connected: false, lastError: getErrorMessage(error) }))
  } finally {
    if (!quiet) loading.status = false
  }
}

// Inventory 查询相对昂贵，不参与两秒状态轮询。
async function fetchInventory({ quiet = false } = {}) {
  if (!quiet) loading.inventory = true
  try {
    const response = await apiMethods.GetOBSInventory()
    inventory.scenes = Array.isArray(response?.msg?.scenes) ? response.msg.scenes : []
    inventory.inputs = Array.isArray(response?.msg?.inputs) ? response.msg.inputs : []
  } catch (error) {
    if (!quiet && status.connected) message.warning(getErrorMessage(error))
    inventory.scenes = []
    inventory.inputs = []
  } finally {
    if (!quiet) loading.inventory = false
  }
}

// 媒体列表按操作结果刷新，不参与高频状态轮询。
async function fetchVideos() {
  loading.videos = true
  try {
    const response = await apiMethods.GetVideoInfo()
    videos.value = Array.isArray(response?.msg) ? response.msg : []
  } catch (error) {
    message.error(getErrorMessage(error))
  } finally {
    loading.videos = false
  }
}

// refreshAll 用于首次进入和手动刷新，资源请求可并行执行。
async function refreshAll() {
  await fetchStatus()
  await Promise.all([fetchInventory(), fetchVideos()])
}

async function runCommand(key, command, successText, options = {}) {
  // 所有控制命令共用加载、错误提示和按需刷新流程，避免各按钮产生不同状态语义。
  if (isBusy(key)) return null
  setBusy(key, true)
  try {
    const response = await command()
    if (successText) message.success(successText)
    await fetchStatus({ quiet: true })
    if (options.inventory) await fetchInventory({ quiet: true })
    if (options.videos) await fetchVideos()
    return response
  } catch (error) {
    const errorMessage = getErrorMessage(error)
    // 控制命令可能已在 OBS 执行但响应处理失败，出错后也读取一次真实状态。
    await fetchStatus({ quiet: true })
    message.error(errorMessage)
    if (typeof options.onError === 'function') options.onError(errorMessage)
    return null
  } finally {
    setBusy(key, false)
  }
}

async function startRecording() {
  await runCommand('record-start', apiMethods.StartRecording, '录制已开始')
}

async function startStream() {
  streamError.value = ''
  const response = await runCommand('stream-start', apiMethods.StartStream, '推流已启动', {
    onError: errorMessage => { streamError.value = errorMessage }
  })
  if (response) streamError.value = ''
}

async function stopStream() {
  const response = await runCommand('stream-stop', apiMethods.StopStream, '推流已停止', {
    onError: errorMessage => { streamError.value = errorMessage }
  })
  if (response) streamError.value = ''
}

async function stopRecording() {
  const response = await runCommand('record-stop', () => apiMethods.StopRecording(recordingName.value.trim()), '录制已停止', { videos: true })
  if (response?.msg?.warning) notification.warning({ message: '文件保留原名', description: response.msg.warning })
  if (response) recordingName.value = ''
}

async function createChapter() {
  const name = chapterName.value.trim()
  if (!name) return
  const response = await runCommand('record-chapter', () => apiMethods.CreateRecordChapter(name), '章节标记已添加')
  if (response) chapterName.value = ''
}

async function saveReplay() {
  const response = await runCommand('replay-save', () => apiMethods.SaveReplayBuffer(replayName.value.trim()), '回放片段已保存', { videos: true })
  if (response?.msg?.warning) notification.warning({ message: '文件保留原名', description: response.msg.warning })
  if (response) replayName.value = ''
}

async function switchScene(scene) {
  if (scene.current) return
  await runCommand(`scene-${scene.uuid || scene.name}`, () => apiMethods.SetProgramScene(scene.name), `已切换到「${scene.name}」`, { inventory: true })
}

async function setSceneItem(scene, item, enabled) {
  const response = await runCommand(`source-${scene.uuid || scene.name}-${item.id}`, () => apiMethods.SetSceneItemEnabled({ sceneName: scene.name, sceneItemId: item.id, enabled }), '', { inventory: true })
  if (response) item.enabled = enabled
}

async function takeScreenshot(item) {
  const response = await runCommand(`shot-${item.id}`, () => apiMethods.SaveSourceScreenshot({ sourceName: item.sourceName }), '来源截图已保存')
  if (response?.msg?.path) notification.success({ message: '截图路径', description: response.msg.path })
}

async function setInputMute(input, muted) {
  const response = await runCommand(`mute-${input.uuid || input.name}`, () => apiMethods.SetInputMute({ inputName: input.name, muted }), '', { inventory: true })
  if (response) input.muted = muted
}

async function setInputVolume(input, value) {
  const volumePercent = Number(value)
  const response = await runCommand(`volume-${input.uuid || input.name}`, () => apiMethods.SetInputVolume({ inputName: input.name, volumePercent }), '', { inventory: true })
  if (response) input.volumePercent = volumePercent
}

function playVideo(video) {
  // 等待 DOM 更新出 video 元素后再加载，避免切换文件时继续播放旧资源。
  currentVideo.value = video
  playbackRate.value = 1
  requestAnimationFrame(() => {
    if (videoRef.value) {
      videoRef.value.load()
      videoRef.value.play().catch(() => {})
    }
  })
}

function closePlayer() {
  if (videoRef.value) videoRef.value.pause()
  currentVideo.value = null
}

function applyPlaybackRate(value) {
  if (videoRef.value) videoRef.value.playbackRate = Number(value)
}

function syncPlaybackRate(event) {
  playbackRate.value = event.target?.playbackRate || 1
}

function confirmDeleteVideo(video) {
  // 后端只接受录制根目录内的相对路径，前端不提交绝对文件路径。
  Modal.confirm({
    title: `删除「${video.name}」？`,
    content: '删除后无法恢复。',
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      const key = `delete-${mediaKey(video)}`
      const response = await runCommand(key, () => apiMethods.DeleteVideo(mediaKey(video)), '视频已删除', { videos: true })
      if (response && mediaKey(currentVideo.value) === mediaKey(video)) closePlayer()
    }
  })
}

function confirmDeleteAll() {
  Modal.confirm({
    title: '清空所有录制视频？',
    content: '只会删除配置录制目录内支持的视频文件，此操作无法恢复。',
    okText: '清空视频',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      const response = await runCommand('media-clear', apiMethods.DeleteAllVideo, '录制视频已清空', { videos: true })
      if (response) closePlayer()
    }
  })
}

function startPolling() {
  polling.start()
}

function stopPolling() {
  polling.stop()
}

function handleVisibilityChange() {
  polling.visibilityChanged()
}

function goHome() {
  window.location.href = '/'
}

onMounted(async () => {
  document.addEventListener('visibilitychange', handleVisibilityChange)
  await refreshAll()
  startPolling()
})

onBeforeUnmount(() => {
  stopPolling()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
@import '../assets/css2.css';

.obs-console {
  --canvas: #fff0f5;
  --surface: rgba(255, 255, 255, 0.86);
  --surface-strong: rgba(255, 255, 255, 0.96);
  --ink: #5d4d68;
  --muted: #8b7d96;
  --line: rgba(255, 183, 197, 0.58);
  --control: #b477c8;
  --record: #ff5f8e;
  --replay: #45aa91;
  --rose: #ff69b4;
  --pink-light: #fff0f5;
  --pink-primary: #ff9fbd;
  --lavender: #b19cd9;
  position: relative;
  min-height: 100vh;
  padding: 20px;
  overflow-x: hidden;
  background: linear-gradient(135deg, #fff0f5 0%, #f1edff 52%, #e5fbfb 100%);
  color: var(--ink);
  font-family: 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif;
  letter-spacing: 0;
}

/* 云层和花瓣延续旧页面的视觉语言，仅位于内容层之后。 */
.sky-bg { position: fixed; inset: 0; z-index: 0; overflow: hidden; pointer-events: none; }
.cloud { position: absolute; display: block; border-radius: 999px; background: rgba(255, 255, 255, 0.76); filter: blur(4px); }
.cloud::before, .cloud::after { position: absolute; content: ''; border-radius: 50%; background: inherit; }
.cloud::before { width: 42%; height: 130%; left: 18%; bottom: 8%; }
.cloud::after { width: 34%; height: 100%; right: 14%; bottom: 5%; }
.cloud-1 { width: 190px; height: 54px; top: 12%; left: -220px; animation: cloud-float 36s linear infinite; }
.cloud-2 { width: 130px; height: 38px; top: 31%; left: -170px; opacity: .7; animation: cloud-float 29s linear 6s infinite; }
.sakura { position: absolute; top: -20px; display: block; border-radius: 100% 0 100% 0; background: #ff9fbd; box-shadow: 5px 5px 0 rgba(255, 255, 255, .32); animation: sakura-fall linear infinite; }
.sakura-1 { width: 12px; height: 12px; left: 18%; animation-duration: 11s; }
.sakura-2 { width: 9px; height: 9px; left: 69%; animation-duration: 15s; animation-delay: 2s; }
.sakura-3 { width: 15px; height: 15px; left: 42%; animation-duration: 13s; animation-delay: 5s; }

.console-header,
.output-rail,
.workbench {
  position: relative;
  z-index: 1;
  width: min(1720px, 100%);
  margin: 0 auto;
}

.console-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 4px 0 16px;
}

.console-title-block,
.header-actions,
.primary-actions,
.tool-grid,
.inline-command,
.preview-toolbar,
.resource-tools,
.audio-controls,
.source-actions {
  display: flex;
  align-items: center;
}

.console-title-block { gap: 12px; min-width: 0; }
.product-mark {
  display: grid;
  width: 42px;
  height: 42px;
  place-items: center;
  border: 2px solid rgba(255, 255, 255, .92);
  border-radius: 14px;
  background: linear-gradient(135deg, #ff9aaf, #c9a6e3);
  box-shadow: 0 7px 20px rgba(255, 105, 180, .22);
  color: #fff;
  font-size: 21px;
}

.eyebrow { margin: 0 0 2px; color: var(--rose); font: 700 10px/1.2 'M PLUS Rounded 1c', sans-serif; }
h1, h2 { margin: 0; color: var(--ink); font-family: 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif; letter-spacing: 0; }
h1 { font-size: 25px; line-height: 1.1; }
h2 { font-size: 17px; line-height: 1.3; }
.version-line { margin: 4px 0 0; color: var(--muted); font-size: 12px; }
.header-actions { justify-content: flex-end; gap: 8px; }
.connection-tag { display: inline-flex; align-items: center; gap: 5px; height: 30px; margin: 0; }

.output-rail {
  display: grid;
  grid-template-columns: repeat(3, minmax(170px, 0.72fr)) minmax(460px, 2fr);
  overflow: hidden;
  border: 2px solid rgba(255, 255, 255, .9);
  border-radius: 20px;
  background: var(--surface);
  box-shadow: 0 10px 30px rgba(177, 156, 217, .16);
  backdrop-filter: blur(14px);
  -webkit-backdrop-filter: blur(14px);
}

.output-lane {
  display: grid;
  grid-template-columns: 9px 1fr auto;
  align-items: center;
  min-width: 0;
  padding: 12px 14px;
  border-right: 1px dashed var(--line);
}
.lane-signal { width: 8px; height: 30px; border-radius: 999px; background: #ddd4e3; }
.output-lane.active .record-signal { background: var(--record); }
.output-lane.active .replay-signal { background: var(--replay); }
.output-lane.active .stream-signal { background: var(--control); }
.output-lane.paused .record-signal, .output-lane.warning .stream-signal { background: #d89614; }
.output-lane.active { background: rgba(255, 240, 245, .64); }
.lane-copy { min-width: 0; padding: 0 10px; }
.lane-copy span, .health-strip span { display: block; color: var(--muted); font-size: 11px; }
.lane-copy strong { display: block; margin-top: 2px; font-size: 13px; }
.output-lane code { color: var(--ink); font: 600 12px/1 Consolas, monospace; }

.health-strip { display: grid; grid-template-columns: repeat(5, minmax(64px, 1fr)); align-items: center; }
.health-strip div { min-width: 0; padding: 9px 12px; border-right: 1px dashed var(--line); }
.health-strip div:last-child { border-right: 0; }
.health-strip strong { display: block; margin-top: 3px; overflow: hidden; font: 600 13px/1.2 Consolas, monospace; text-overflow: ellipsis; white-space: nowrap; }
.health-strip .danger strong { color: var(--record); }

.connection-alert { position: relative; z-index: 1; width: min(1720px, 100%); margin: 12px auto 0; border-radius: 14px; }
.workbench { display: grid; grid-template-columns: 310px minmax(390px, 1fr) 390px; gap: 16px; margin-top: 16px; align-items: start; }
.panel-surface {
  min-width: 0;
  border: 2px solid rgba(255, 255, 255, .92);
  border-radius: 22px;
  background: var(--surface);
  box-shadow: 0 12px 34px rgba(255, 143, 177, .17);
  backdrop-filter: blur(14px);
  -webkit-backdrop-filter: blur(14px);
}

.control-panel { overflow: hidden; }
.control-section { padding: 16px; border-bottom: 2px dashed var(--line); }
.control-section:last-child { border-bottom: 0; }
.section-heading { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; margin-bottom: 12px; }
.section-heading span { color: var(--rose); font: 700 15px/1.2 'M PLUS Rounded 1c', 'Microsoft YaHei', sans-serif; }
.section-heading small { color: var(--muted); font-size: 11px; }
.primary-actions, .tool-grid { gap: 8px; }
.primary-actions > *, .tool-grid > * { flex: 1; min-width: 0; }
.control-section :deep(.ant-input) { margin-top: 9px; }
.control-section :deep(.ant-btn) { border-radius: 999px; letter-spacing: 0; }
.control-section :deep(.ant-btn-primary) { border-color: #ff8fb1; background: #ff8fb1; box-shadow: 0 5px 14px rgba(255, 105, 180, .22); }
.control-section :deep(.ant-btn-primary:not(:disabled):hover) { border-color: #ff69a1; background: #ff69a1; }
.control-section :deep(.ant-input) { border-color: #efd5e5; border-radius: 12px; background: rgba(255, 255, 255, .78); }
.inline-command { gap: 6px; margin-top: 9px; }
.inline-command :deep(.ant-input) { margin-top: 0; }
.replay-save { margin-top: 9px; background: var(--replay) !important; border-color: var(--replay) !important; }
.feature-hint,
.stream-alert { margin-top: 10px; border-radius: 12px; }

.preview-panel { overflow: hidden; }
.panel-heading { display: flex; align-items: center; justify-content: space-between; min-height: 64px; padding: 12px 16px; border-bottom: 2px dashed var(--line); background: rgba(255, 255, 255, .28); }
.video-stage { display: grid; width: 100%; aspect-ratio: 16 / 9; place-items: center; background: #211c27; }
.video-stage video { width: 100%; height: 100%; object-fit: contain; }
.empty-stage { display: flex; flex-direction: column; align-items: center; gap: 8px; color: #a8b0bf; text-align: center; }
.empty-stage > :first-child { font-size: 38px; color: var(--pink-primary); }
.empty-stage strong { color: #e4e8ef; font-size: 15px; }
.empty-stage span { font-size: 12px; }
.preview-toolbar { min-height: 55px; gap: 12px; padding: 10px 14px; border-top: 2px dashed var(--line); color: var(--muted); font-size: 12px; }
.current-scene { min-width: 0; margin-left: auto; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.current-scene strong { color: var(--ink); }

.resource-panel { min-height: 590px; overflow: hidden; }
.resource-panel :deep(.ant-tabs-nav) { margin: 0; padding: 0 14px; }
.resource-panel :deep(.ant-tabs-content-holder) { padding: 12px 14px 14px; }
.resource-panel :deep(.ant-tabs-ink-bar) { background: var(--rose); }
.resource-panel :deep(.ant-tabs-tab-active .ant-tabs-tab-btn) { color: var(--rose); }
.resource-tools { gap: 8px; margin-bottom: 10px; }
.resource-tools :deep(.ant-input-search) { flex: 1; }
.resource-list { overflow-y: auto; max-height: 510px; scrollbar-width: thin; }
.media-row, .scene-row {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 10px;
  border: 0;
  border-bottom: 1px dashed var(--line);
  background: transparent;
  color: var(--ink);
  text-align: left;
  cursor: pointer;
}
.media-row { min-height: 62px; padding: 8px 2px; }
.media-row:hover, .media-row.selected { border-radius: 12px; background: rgba(255, 240, 245, .88); }
.file-type { width: 45px; flex: 0 0 45px; color: var(--rose); font: 700 10px/1 'M PLUS Rounded 1c', sans-serif; }
.media-copy { min-width: 0; flex: 1; }
.media-copy strong, .source-row strong, .audio-title strong { display: block; overflow: hidden; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.media-copy small, .source-row small, .audio-title small { display: block; margin-top: 4px; color: var(--muted); font-size: 10px; }
.list-spinner { display: block; margin: 40px auto; }

.scene-group { border-bottom: 1px dashed var(--line); }
.scene-row { min-height: 48px; padding: 8px 4px; }
.scene-row:disabled { cursor: not-allowed; opacity: .6; }
.scene-row.current { color: var(--rose); }
.scene-indicator { width: 7px; height: 7px; flex: 0 0 7px; border-radius: 50%; background: #c8ced8; }
.scene-row.current .scene-indicator { background: var(--rose); box-shadow: 0 0 0 4px #ffe2ed; }
.scene-row strong { min-width: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.scene-row small { color: var(--muted); font-size: 10px; }
.source-list { margin: 0 0 8px 16px; border-left: 2px solid #f4d9e8; }
.source-row { display: flex; min-height: 48px; align-items: center; justify-content: space-between; gap: 8px; padding: 7px 2px 7px 12px; }
.source-row > div:first-child { min-width: 0; }
.source-actions { flex: 0 0 auto; gap: 4px; }

.audio-row { padding: 12px 2px; border-bottom: 1px dashed var(--line); }
.audio-title { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.audio-controls { gap: 10px; margin-top: 7px; }
.audio-controls :deep(.ant-slider) { flex: 1; margin: 8px 5px; }

@keyframes cloud-float {
  from { transform: translateX(0); }
  to { transform: translateX(calc(100vw + 420px)); }
}

@keyframes sakura-fall {
  from { transform: translate3d(0, -30px, 0) rotate(0deg); }
  to { transform: translate3d(80px, calc(100vh + 50px), 0) rotate(420deg); }
}

@media (max-width: 1320px) {
  .output-rail { grid-template-columns: repeat(3, minmax(160px, 1fr)); }
  .health-strip { grid-column: 1 / -1; border-top: 1px solid var(--line); }
  .workbench { grid-template-columns: 290px minmax(380px, 1fr); }
  .resource-panel { grid-column: 1 / -1; min-height: 0; }
  .resource-list { max-height: 420px; }
}

@media (max-width: 820px) {
  .obs-console { padding: 12px; }
  .sky-bg { display: none; }
  .console-header { align-items: flex-start; }
  .product-mark { width: 36px; height: 36px; }
  h1 { font-size: 21px; }
  .version-line { max-width: 210px; }
  .connection-tag { display: none; }
  .output-rail { grid-template-columns: 1fr; }
  .output-lane { border-right: 0; border-bottom: 1px solid var(--line); }
  .health-strip { grid-template-columns: repeat(2, 1fr); }
  .health-strip div:nth-child(5) { grid-column: 1 / -1; }
  .workbench { grid-template-columns: 1fr; }
  .control-panel, .preview-panel, .resource-panel { grid-column: 1; }
  .panel-surface, .output-rail { border-radius: 16px; }
  .resource-panel { min-height: 520px; }
  .preview-toolbar { flex-wrap: wrap; }
  .current-scene { width: 100%; margin-left: 0; }
}

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { scroll-behavior: auto !important; transition: none !important; }
  .cloud, .sakura { animation: none !important; }
}
</style>

<style>
/* 液态玻璃统一深色工作台变量，面板与视频保留原有布局。 */
html[data-theme="dark"] .obs-console {
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 15% 0%, rgba(10, 132, 255, 0.08), transparent 60%), var(--abgi-bg);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.78);
  --abgi-field: var(--abgi-surface-2);
  --abgi-surface-hover: rgba(10, 132, 255, 0.14);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-field-border: var(--abgi-border);
  --abgi-separator: var(--abgi-border);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #6e6e73;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #409cff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.2);
  --abgi-success: #30d158;
  --abgi-danger: #ff6961;
  --abgi-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45);
  color-scheme: dark;
}
html[data-theme="dark"] .obs-console {
  --canvas: var(--abgi-bg-gradient);
  --surface: var(--abgi-surface);
  --surface-strong: var(--abgi-surface-solid);
  --ink: var(--abgi-text);
  --muted: var(--abgi-text-secondary);
  --line: var(--abgi-border);
  --control: var(--abgi-accent);
  --record: var(--abgi-danger);
  --replay: var(--abgi-success);
  --rose: var(--abgi-accent-text);
  --pink-light: var(--abgi-surface-2);
  --pink-primary: var(--abgi-accent-text);
  --lavender: var(--abgi-accent-text);
  background: var(--abgi-bg-gradient);
  color: var(--abgi-text);
}
/* 装饰以系统蓝光点呼应玻璃面板，模糊仅应用在面板背景。 */
html[data-theme="dark"] .obs-console :is(.cloud, .sakura) { background: var(--abgi-accent-soft); box-shadow: none; }
html[data-theme="dark"] .obs-console :is(.product-mark, .output-rail, .panel-surface) {
  background: var(--abgi-surface);
  color: var(--abgi-text);
  border-color: var(--abgi-border);
  backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow);
}
html[data-theme="dark"] .obs-console .panel-heading { background: var(--abgi-surface-2); }
html[data-theme="dark"] .obs-console :is(.output-lane.active, .media-row.selected) { background: var(--abgi-accent-soft); }
html[data-theme="dark"] .obs-console .media-row:hover { background: var(--abgi-surface-hover); }
html[data-theme="dark"] .obs-console .video-stage { background: var(--abgi-surface-solid); }
html[data-theme="dark"] .obs-console .empty-stage { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .obs-console .empty-stage strong { color: var(--abgi-text); }
html[data-theme="dark"] .obs-console .lane-signal { background: var(--abgi-border); }
html[data-theme="dark"] .obs-console .scene-indicator { background: var(--abgi-text-muted); }
html[data-theme="dark"] .obs-console .scene-row.current .scene-indicator { background: var(--abgi-accent-text); box-shadow: 0 0 0 4px var(--abgi-accent-soft); }
html[data-theme="dark"] .obs-console .source-list { border-color: var(--abgi-separator); }
/* 操作按钮、搜索框和状态提示覆盖组件内原有浅底及强制粉色规则。 */
html[data-theme="dark"] .obs-console :is(.ant-btn, .ant-btn-primary, .replay-save, .ant-input, .ant-input-affix-wrapper, .ant-input-group-addon, .ant-select-selector, .ant-tag, .ant-alert) {
  background: var(--abgi-surface-2) !important;
  color: var(--abgi-text) !important;
  border-color: var(--abgi-field-border) !important;
  box-shadow: none;
}
html[data-theme="dark"] .obs-console .ant-btn:not(:disabled):hover { border-color: var(--abgi-accent) !important; background: var(--abgi-surface-hover) !important; }
html[data-theme="dark"] .obs-console :is(.ant-btn:disabled, .ant-select-arrow, .ant-input-clear-icon, .ant-empty-description, .ant-select-selection-placeholder) { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .obs-console .ant-input::placeholder { color: var(--abgi-text-muted); }
html[data-theme="dark"] .obs-console :is(.ant-alert-message, .ant-alert-description, .ant-tabs-tab-btn) { color: var(--abgi-text); }
html[data-theme="dark"] .obs-console .ant-tabs-nav::before { border-color: var(--abgi-border); }
html[data-theme="dark"] .obs-console .ant-slider-rail { background: var(--abgi-border); }
html[data-theme="dark"] .obs-console .ant-slider-track,
html[data-theme="dark"] .obs-console .ant-slider-handle::after { background: var(--abgi-accent); box-shadow: none; }
/* 输入框使用深色字段底，主操作与当前标签使用系统蓝强调。 */
html[data-theme="dark"] .obs-console :is(.ant-input, .ant-input-affix-wrapper, .ant-input-group-addon, .ant-select-selector) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
}
html[data-theme="dark"] .obs-console :is(.ant-input, .ant-input-affix-wrapper, .ant-select-selector):is(:focus, :focus-within, :hover) {
  border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .obs-console :is(.ant-btn-primary, .replay-save):not(:disabled),
html[data-theme="dark"] .obs-console :is(.ant-btn-primary, .replay-save):not(:disabled):hover {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .obs-console .ant-tabs-tab-active .ant-tabs-tab-btn {
  color: var(--abgi-accent-text);
}
html[data-theme="dark"] .obs-console .ant-tabs-ink-bar {
  background: var(--abgi-accent);
}
</style>
