import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { oneRemoteDesktopWebSocketURL, readDesktopRectangle, validDesktopSize } from '@/utils/oneRemoteDesktop'

const timeoutMs = 15000
const maxPendingFrames = 16
const maxRetries = 5
const stableWindowMs = 60000

export function useDesktopStream(props, canvasRef, releaseInput, onReady, onRefreshConsumed) {
  const state = ref(props.active && props.profileId && !document.hidden ? 'connecting' : 'paused')
  const message = ref('')
  const refreshState = ref('')
  const nextRetryInMs = ref(0)
  const retryCount = ref(0)
  const failureInfo = ref(null)
  let mounted = false
  let current = null
  let activeProfileId = ''
  let consumedRequest = 0
  let retryTimer
  let feedbackTimer
  let attempts = 0
  let retryDeadline = 0
  let retryTick
  let retryStopped = false

  // 清除自动重连计时并保留后端结构化失败详情。
  function stopRetry(info = failureInfo.value) {
    clearTimeout(retryTimer)
    clearInterval(retryTick)
    nextRetryInMs.value = 0
    failureInfo.value = info
    retryStopped = true
    if (current) {
      close()
      setState(info ? 'failed' : 'paused', info?.error || '已停止自动重连')
    }
  }

  function visibleProfileId() {
    return mounted && props.active && !document.hidden ? props.profileId : ''
  }

  function isCurrent(session) {
    return current === session && session.profileId === visibleProfileId()
  }

  function setState(next, detail = '') {
    if (state.value === 'connected' && next !== 'connected') {
      releaseInput()
      if (refreshState.value === 'done') {
        clearTimeout(feedbackTimer)
        refreshState.value = ''
      }
    }
    message.value = detail
    state.value = next
  }

  function send(payload) {
    const socket = current?.socket
    if (socket?.readyState !== WebSocket.OPEN) return false
    socket.send(JSON.stringify(payload))
    return true
  }

  function close() {
    clearTimeout(retryTimer)
    clearInterval(retryTick)
    nextRetryInMs.value = 0
    clearTimeout(feedbackTimer)
    refreshState.value = ''
    const session = current
    if (!session) return
    releaseInput()
    current = null
    session.controller.abort()
    clearInterval(session.watchdog)
    session.frames.length = 0
    if (session.socket) {
      session.socket.onmessage = session.socket.onclose = session.socket.onerror = null
      session.socket.close()
    }
    if (canvasRef.value) {
      canvasRef.value.width = 0
      canvasRef.value.height = 0
    }
  }

  function retry(session, detail) {
    if (!isCurrent(session)) return
    const error = refreshState.value === 'pending' ? `刷新画面失败，${detail}` : detail
    close()
    if (attempts >= maxRetries) {
      setState('failed', `${error}，请手动重试`)
      return
    }
    const delay = Math.min(1000 * 2 ** attempts, 8000)
    attempts++
    retryCount.value = attempts
    setState('disconnected', `${error}，正在进行第 ${attempts} 次重连`)
    retryDeadline = Date.now() + delay
    nextRetryInMs.value = delay
    retryTick = setInterval(() => { nextRetryInMs.value = Math.max(0, retryDeadline - Date.now()) }, 100)
    retryTimer = setTimeout(() => { clearInterval(retryTick); nextRetryInMs.value = 0; connect('retry') }, delay)
  }

  function showConnectedFrame(session) {
    if (!isCurrent(session) || session.sequence === null || session.remoteState !== 'connected') return
    setState('connected')
    if (refreshState.value === 'pending') {
      refreshState.value = 'done'
      feedbackTimer = setTimeout(() => { refreshState.value = '' }, 3000)
    }
  }

  async function drawQueuedFrames(session) {
    session.decoding = true
    try {
      while (isCurrent(session) && session.frames.length) {
        const buffer = session.frames.shift()
        const canvas = canvasRef.value
        const rect = readDesktopRectangle(buffer, canvas)
        if (rect.sequence === session.sequence) continue
        const fullFrame = rect.x === 0 && rect.y === 0 &&
          rect.width === canvas.width && rect.height === canvas.height
        if (session.sequence === null && !fullFrame) continue
        // 跳帧后继续绘制增量帧，并以收到的序号作为新的同步基准。
        session.decodeStarted = Date.now()
        const image = await createImageBitmap(new Blob([new Uint8Array(buffer, 16)], { type: 'image/jpeg' }))
        try {
          if (!isCurrent(session) || canvas !== canvasRef.value || canvas.isConnected === false) return
          if (image.width !== rect.width || image.height !== rect.height) throw new Error('画面尺寸不符')
          const context = canvas.getContext('2d', { alpha: false })
          if (!context || context.isContextLost?.()) throw new Error('画布不可用')
          context.drawImage(image, rect.x, rect.y)
        } finally {
          image.close()
        }
        session.sequence = rect.sequence
        session.decodeStarted = 0
        if (Date.now() - session.connectedSince >= stableWindowMs) attempts = 0
        showConnectedFrame(session)
      }
    } catch {
      retry(session, '画面解码失败，需要重新同步')
    } finally {
      session.decoding = false
    }
  }

  function receive(session, data) {
    if (!isCurrent(session)) return
    if (typeof data !== 'string') {
      if (!session.ready || !(data instanceof ArrayBuffer)) throw new Error('画面协议无效')
      // 队列积压时优先清除旧帧，遇到新全帧则清掉其前面的全部待处理帧。
      const canvas = canvasRef.value
      const rect = readDesktopRectangle(data, canvas)
      const isFullFrame = rect.x === 0 && rect.y === 0 && rect.width === canvas.width && rect.height === canvas.height
      if (isFullFrame) {
        session.frames.length = 0
      } else if (session.frames.length >= maxPendingFrames) {
        const oldFrameIndex = session.frames.findIndex((frame) => {
          const oldRect = readDesktopRectangle(frame, canvas)
          return !(oldRect.x === 0 && oldRect.y === 0 && oldRect.width === canvas.width && oldRect.height === canvas.height)
        })
        session.frames.splice(oldFrameIndex >= 0 ? oldFrameIndex : 0, 1)
      }
      session.lastMessage = Date.now()
      session.frames.push(data)
      if (!session.decoding) void drawQueuedFrames(session)
      return
    }

    const payload = JSON.parse(data)
    if (payload.type === 'ready') {
      if (session.ready || !validDesktopSize(payload.width, payload.height)) throw new Error('远程桌面尺寸无效')
      canvasRef.value.width = payload.width
      canvasRef.value.height = payload.height
      session.ready = true
      onReady(payload.width, payload.height)
    } else if (payload.type !== 'status' || !session.ready) return

    session.lastMessage = Date.now()
    const remoteState = payload.state
    if (remoteState === 'connected' && session.remoteState !== 'connected') session.connectedSince = Date.now()
    session.remoteState = remoteState
    // 已连接心跳中的 retryable 不代表失败，仅真正终态或熔断才停止连接。
    if (remoteState === 'connected') {
      failureInfo.value = null
      showConnectedFrame(session)
    } else if ((remoteState === 'starting' || remoteState === 'reconnecting') && !payload.circuitOpen) {
      setState('connecting', payload.error || '正在连接 Windows 会话')
    } else if (remoteState === 'failed' || remoteState === 'stopped' || payload.circuitOpen === true) {
      failureInfo.value = {
        failureClass: payload.failureClass || '',
        actionRequired: payload.actionRequired || '',
        // 仅正数表示可清理的断开会话，零值及无效值统一视为无会话。
        disconnectedSessionId: Number(payload.disconnectedSessionId) > 0 ? Number(payload.disconnectedSessionId) : null,
        error: payload.error || (remoteState === 'stopped' ? 'RDP 会话已停止' : 'RDP 连接失败')
      }
      stopRetry(failureInfo.value)
      close()
      setState(remoteState === 'stopped' ? 'stopped' : 'failed', failureInfo.value.error)
    }
  }

  function checkProgress(session) {
    if (!isCurrent(session)) return
    const now = Date.now()
    if (!session.ready && now - session.subscribedAt >= timeoutMs) {
      retry(session, '画面握手超时')
    } else if (refreshState.value === 'pending' && now - session.subscribedAt >= timeoutMs) {
      retry(session, '等待完整画面超时')
    } else if (session.remoteState === 'connected' && now - session.lastMessage >= timeoutMs) {
      retry(session, '画面连接无响应')
    } else if (session.decodeStarted && now - session.decodeStarted >= timeoutMs) {
      retry(session, '画面解码超时')
    } else if (session.remoteState === 'connected' && session.sequence === null && now - session.connectedSince >= timeoutMs) {
      retry(session, '等待首帧超时')
    }
  }

  async function connect(reason) {
    close()
    if (reason !== 'retry') { failureInfo.value = null; retryCount.value = 0; retryStopped = false }
    if (reason === 'retry' && retryStopped) return
    const profileId = visibleProfileId()
    if (!profileId) {
      setState('paused', '画面已暂停')
      return
    }
    const session = {
      profileId, controller: new AbortController(), socket: null, frames: [], decoding: false,
      decodeStarted: 0, sequence: null, ready: false, remoteState: '', connectedSince: 0
    }
    current = session
    refreshState.value = reason === 'refresh' ? 'pending' : ''
    setState('connecting', reason === 'start' ? '正在启动 RDP 连接' : '正在连接远程桌面')
    try {
      if (props.beforeConnect) {
        const terminal = await props.beforeConnect(profileId, reason, session.controller.signal)
        if (!isCurrent(session)) return
        if (terminal) {
          close()
          setState(terminal.state, terminal.message)
          return
        }
      }
      const socket = new WebSocket(oneRemoteDesktopWebSocketURL(profileId))
      session.socket = socket
      session.subscribedAt = session.lastMessage = Date.now()
      session.watchdog = setInterval(() => checkProgress(session), 1000)
      socket.binaryType = 'arraybuffer'
      socket.onmessage = ({ data }) => {
        try {
          receive(session, data)
        } catch (error) {
          retry(session, error.message || '画面协议无效')
        }
      }
      socket.onerror = socket.onclose = () => retry(session, '画面连接中断')
    } catch (error) {
      retry(session, error?.error || error?.message || '无法连接远程桌面')
    }
  }

  function refreshPicture() {
    if (!visibleProfileId() || (current?.profileId === props.profileId && refreshState.value === 'pending')) return
    attempts = 0
    return connect('refresh')
  }

  function startSession() {
    if (!visibleProfileId() || state.value !== 'stopped') return
    attempts = 0
    return connect('start')
  }

  function syncActivity(reason = 'resume') {
    const id = visibleProfileId()
    const changed = id !== activeProfileId
    activeProfileId = id
    const request = props.refreshRequest
    if (request && request !== consumedRequest && (id || changed || document.hidden)) {
      consumedRequest = request
      onRefreshConsumed(request)
      if (id) {
        refreshPicture()
        return
      }
    }
    if (!id) {
      close()
      setState('paused', '画面已暂停')
    } else if (changed) {
      retryStopped = false
      attempts = 0
      void connect(reason)
    }
  }

  const visibilityChanged = () => syncActivity()
  watch(() => [props.profileId, props.active, props.refreshRequest], () => {
    if (mounted) syncActivity()
  })
  onMounted(() => {
    mounted = true
    document.addEventListener('visibilitychange', visibilityChanged)
    syncActivity('initial')
  })
  onBeforeUnmount(() => {
    mounted = false
    document.removeEventListener('visibilitychange', visibilityChanged)
    close()
  })
  return { state, message, refreshState, nextRetryInMs, retryCount, failureInfo, stopRetry, refreshPicture, startSession, send }
}
