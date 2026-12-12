// 创建完整的空状态，保证 OBS 离线或旧接口缺字段时模板仍可安全渲染。
export const emptyOBSStatus = () => ({
  connected: false,
  lastError: '',
  obsVersion: '',
  webSocketVersion: '',
  protocolVersion: '',
  recordDirectory: '',
  configuredSavePath: '',
  directoryMismatch: false,
  currentScene: '',
  capabilities: {},
  recording: { active: false, paused: false, bytes: 0, durationMs: 0, timecode: '' },
  replayBuffer: { active: false },
  stream: { active: false, reconnecting: false, congestion: 0, bytes: 0, durationMs: 0, skippedFrames: 0, totalFrames: 0, timecode: '' },
  health: { fps: 0, cpuPercent: 0, memoryMb: 0, availableDiskSpaceMb: 0, outputSkippedFrames: 0, outputTotalFrames: 0 }
})

// 逐层合并嵌套状态，避免服务端只返回部分字段时覆盖默认结构。
export function normalizeOBSStatus(value) {
  const fallback = emptyOBSStatus()
  const source = value && typeof value === 'object' ? value : {}
  return {
    ...fallback,
    ...source,
    capabilities: { ...fallback.capabilities, ...(source.capabilities || {}) },
    recording: { ...fallback.recording, ...(source.recording || {}) },
    replayBuffer: { ...fallback.replayBuffer, ...(source.replayBuffer || {}) },
    stream: { ...fallback.stream, ...(source.stream || {}) },
    health: { ...fallback.health, ...(source.health || {}) }
  }
}

export function canUseCapability(status, capability) {
  return Boolean(status?.connected && status?.capabilities?.[capability])
}

// 媒体列表始终按最新时间排序，并在客户端执行轻量名称过滤。
export function sortVideos(videos, query = '') {
  const search = String(query || '').trim().toLowerCase()
  return [...(Array.isArray(videos) ? videos : [])]
    .filter((item) => !search || String(item?.name || '').toLowerCase().includes(search))
    .sort((left, right) => String(right?.modifiedTime || '').localeCompare(String(left?.modifiedTime || '')))
}

export function mediaKey(video) {
  return video?.relativePath || video?.path || video?.name || ''
}

export function formatBytes(value) {
  const bytes = Number(value) || 0
  if (bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  return `${(bytes / Math.pow(1024, index)).toFixed(index > 1 ? 1 : 0)} ${units[index]}`
}

export function formatDuration(milliseconds, fallback = '') {
  const value = Number(milliseconds) || 0
  if (value <= 0) return fallback || '00:00:00'
  const seconds = Math.floor(value / 1000)
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const rest = seconds % 60
  return [hours, minutes, rest].map((item) => String(item).padStart(2, '0')).join(':')
}

export function skippedFrameRate(skipped, total) {
  const denominator = Number(total) || 0
  return denominator > 0 ? ((Number(skipped) || 0) / denominator) * 100 : 0
}

// 页面隐藏时停止轮询，恢复可见后立即刷新一次再重启定时器。
// 定时器函数通过参数注入，便于在不依赖浏览器的测试中验证清理行为。
export function createPollingController({ tick, delay = 2000, isHidden, setIntervalFn, clearIntervalFn }) {
  let timer = 0
  const stop = () => {
    if (timer) clearIntervalFn(timer)
    timer = 0
  }
  const start = () => {
    stop()
    if (!isHidden()) timer = setIntervalFn(tick, delay)
  }
  const visibilityChanged = () => {
    if (isHidden()) {
      stop()
      return
    }
    tick()
    start()
  }
  return { start, stop, visibilityChanged, isRunning: () => Boolean(timer) }
}
