// 页面控制连接只负责开启和停止图流，JPEG 内容继续由 img 原样显示。
export const createTeamScreenSession = ({ createURL, onReady, onStopped }) => {
  let socket = null
  let sessionId = ''
  let sequence = 0
  let heartbeat = null
  let readyTimer = null

  // 先使旧回调失效，再关闭套接字；关闭事件不得把已离开的页面重新连接起来。
  const stop = () => {
    const previous = socket
    socket = null
    sessionId = ''
    clearInterval(heartbeat)
    clearTimeout(readyTimer)
    heartbeat = null
    readyTimer = null
    if (previous) {
      previous.onmessage = null
      previous.onclose = null
      previous.onerror = null
      // 连接尚在握手阶段时也确保迟到的 open 事件只会关闭旧连接。
      previous.onopen = () => previous.close()
      try { previous.close(1000, 'screen page stopped') } catch (_) {}
      onStopped()
    }
  }

  // 一个页面只建立一条控制连接；失败后的重试由页面已有的巡检周期安排。
  const start = () => {
    if (socket) return
    let current
    try {
      current = new WebSocket(createURL())
    } catch (_) {
      return
    }
    socket = current
    const isCurrent = () => socket === current
    readyTimer = setTimeout(() => { if (isCurrent() && !sessionId) stop() }, 10000)
    current.onmessage = event => {
      if (!isCurrent()) return
      let message
      try { message = JSON.parse(String(event.data)) } catch (_) { stop(); return }
      if (!message || message.type !== 'ready' || !/^[a-f0-9]{32}$/.test(message.sessionId || '') || sessionId) {
        stop()
        return
      }
      sessionId = message.sessionId
      clearTimeout(readyTimer)
      readyTimer = null
      heartbeat = setInterval(() => {
        if (!isCurrent()) return
        try { current.send(JSON.stringify({ type: 'ping' })) } catch (_) { stop() }
      }, 5000)
      onReady()
    }
    current.onclose = () => { if (isCurrent()) stop() }
    current.onerror = () => { if (isCurrent()) stop() }
  }

  // 每张新图片持有唯一代次，旧图片或旧停止命令都不能覆盖新的图流。
  const nextRequest = () => sessionId ? { sessionId, sequence: ++sequence } : null
  const stopStream = (connectionId, request) => {
    if (!socket || !request || request.sessionId !== sessionId) return
    try {
      socket.send(JSON.stringify({ type: 'stop', connectionId, sequence: request.sequence }))
    } catch (_) {
      stop()
    }
  }
  return { start, stop, nextRequest, stopStream }
}
