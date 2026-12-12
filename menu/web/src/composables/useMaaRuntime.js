import { computed, onBeforeUnmount, reactive, watch } from 'vue'
import { message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'
import { selectMaaJobEvents } from '@/utils/maa/maaRunEvents.js'

const sleep = (duration) => new Promise((resolve) => setTimeout(resolve, duration))
const text = (value) => String(value ?? '').trim()
const httpStatus = (error) => Number(error?.response?.status || error?.statusCode || error?.status)
const legacyEndpointUnavailable = (error) => [404, 405, 501].includes(httpStatus(error))

const fuzzyTextMatch = (value, keyword) => {
  const tokens = text(keyword).toLocaleLowerCase().split(/\s+/).filter(Boolean)
  const source = text(value).toLocaleLowerCase()
  return tokens.every((token) => source.includes(token))
}

const fuzzyProcessMatch = (value, keyword) => {
  const normalize = (name) => text(name).toLocaleLowerCase().replace(/^.*[\\/]/, '').replace(/\.exe$/i, '')
  const rawKeyword = text(keyword)
  if (!rawKeyword) return true
  const normalizedKeyword = normalize(rawKeyword)
  if (!normalizedKeyword) return false
  return fuzzyTextMatch(normalize(value), normalizedKeyword)
}

/** 生成连接与默认目标共用的窗口筛选条件，未填写时只派生一项稳定元数据。 */
export const resolveMaaWindowSelectors = (target = {}) => {
  let windowName = text(target.windowName)
  let className = text(target.windowClassName)
  let processName = text(target.processName)
  if (!windowName && !className && !processName) {
    processName = text(target.selectedWindow?.processName)
    if (!processName) className = text(target.selectedWindow?.className)
    if (!processName && !className) windowName = text(target.selectedWindow?.windowName)
  }
  return { windowName, className, processName }
}

const windowIdentity = (item) => {
  const handle = text(item?.handle)
  if (handle) return `handle:${handle}`
  return `pid:${Number(item?.pid) || 0}|title:${text(item?.windowName)}|class:${text(item?.className)}`
}

const windowMatchesSelectors = (item, target) => fuzzyTextMatch(item?.windowName, target.windowName) &&
  fuzzyTextMatch(item?.className, target.windowClassName) &&
  fuzzyProcessMatch(item?.processName, target.processName)

const responseList = (response, key) => {
  const data = response?.data ?? response ?? []
  if (Array.isArray(data)) return data
  return Array.isArray(data?.[key]) ? data[key] : []
}

const logLevel = (value) => {
  const level = text(value).toLowerCase()
  if (level.includes('error') || level.includes('fail')) return 'error'
  if (level.includes('warn')) return 'warn'
  if (level.includes('success')) return 'success'
  return 'info'
}

const logTime = (value) => {
  const date = value ? new Date(value) : new Date()
  if (Number.isNaN(date.getTime())) return text(value)
  return date.toLocaleTimeString('zh-CN', { hour12: false })
}

/** 统一管理 Maa 环境、目标连接和异步运行状态。 */
export const useMaaRuntime = (options = {}) => {
  const setup = reactive({
    loaded: false,
    loading: false,
    enabled: true,
    ready: false,
    framework: false,
    resource: false,
    pipeline: false,
    user: false,
    version: '',
    dllVersion: '',
    dynamicControllerRebind: false,
    libDir: '',
    resourceDir: '',
    pipelineDir: '',
    userDir: '',
    logDir: ''
  })

  const target = reactive({
    controller: 'win32',
    windowName: '',
    windowClassName: '',
    processName: '',
    adbPath: '',
    adbAddress: '',
    agentPath: '',
    persist: false,
    selectedWindow: null,
    windows: [],
    devices: [],
    scanning: false,
    connecting: false,
    activating: false,
    testingScreenshot: false,
    shuttingDown: false,
    scanned: false
  })

  const runtime = reactive({
    initialized: false,
    version: '',
    windowTitle: '',
    controller: '',
    activated: false,
    activationError: '',
    screenshotDataUrl: '',
    screenshotWidth: 0,
    screenshotHeight: 0,
    lastError: ''
  })

  let targetScanGeneration = 0
  watch(
    () => [target.controller, target.windowName, target.windowClassName, target.processName],
    () => {
      // 筛选条件变化后旧 HWND 不再代表当前结果，必须重新扫描并选择。
      targetScanGeneration += 1
      target.scanning = false
      target.selectedWindow = null
      target.windows = []
      target.devices = []
      target.scanned = false
    },
    { flush: 'sync' }
  )

  const run = reactive({
    status: 'idle',
    loading: false,
    stopping: false,
    syncing: false,
    percent: 0,
    jobId: '',
    currentNode: '',
    currentNodeLabel: '',
    currentWindowAlias: '',
    failedPath: '',
    completedNodes: [],
    error: '',
    result: null,
    logs: []
  })

  let pollGeneration = 0
  let activeStreamController = null
  let activeStopRequest = null
  const running = computed(() => run.status === 'running' || run.loading || run.stopping)

  const nodeLabel = (nodeId, provided = '') => {
    const supplied = text(provided)
    if (supplied) return supplied
    return text(options.getNodeLabel?.(nodeId)) || text(nodeId)
  }

  const appendLog = (item = {}) => {
    const nodeId = text(item.nodeId || item.node || item.currentNode || item.current_node)
    const timestamp = item.at || item.timestamp || item.time || new Date().toISOString()
    const detail = text(item.message || item.msg || item.text)
    if (!detail) return
    const normalized = {
      id: text(item.id) || `${timestamp}-${nodeId}-${item.type || item.stage || ''}-${detail}`,
      time: logTime(timestamp),
      level: logLevel(item.level || item.type || item.status),
      nodeId,
      nodeLabel: nodeLabel(nodeId, item.nodeLabel || item.node_label),
      windowAlias: text(item.windowAlias || item.window_alias),
      stage: text(item.stage || item.phase || item.status || item.type?.split?.('.').pop()),
      failureEvent: Boolean(item.failureEvent),
      message: detail
    }
    if (!run.logs.some((entry) => entry.id === normalized.id)) run.logs.push(normalized)
  }

  const clearLogs = () => { run.logs = [] }

  const refreshSetup = async ({ silent = false } = {}) => {
    setup.loading = true
    const hydrateTarget = !setup.loaded
    try {
      const [setupResponse, statusResponse] = await Promise.all([
        apiMethods.maaSetup(),
        apiMethods.maaStatus().catch(() => ({ data: {} }))
      ])
      const statusData = statusResponse?.data || {}
      Object.assign(setup, setupResponse?.data || {})
      Object.assign(runtime, statusData)
      // 后端状态恢复正常后，清理上一次手动激活失败留下的提示。
      if (!runtime.initialized || runtime.controller !== 'win32' || runtime.activated !== false) runtime.activationError = ''
      if (hydrateTarget) {
        const config = statusData.config || {}
        target.controller = text(config.Controller || config.controller).toLowerCase() === 'adb' ? 'adb' : 'win32'
        target.windowName = text(config.WindowName || config.windowName)
        target.windowClassName = text(config.WindowClassName || config.windowClassName)
        target.processName = text(config.ProcessName || config.processName)
        target.adbPath = text(config.AdbPath || config.adbPath)
        target.adbAddress = text(config.AdbAddress || config.adbAddress)
        target.agentPath = text(config.AgentPath || config.agentPath)
      }
      setup.loaded = true
    } catch (error) {
      setup.loaded = true
      setup.ready = false
      if (!silent) message.warning(error?.message || error?.error || '读取 Maa 环境失败')
    } finally {
      setup.loading = false
    }
  }

  const scanTargets = async ({ silent = false } = {}) => {
    const generation = ++targetScanGeneration
    target.scanning = true
    target.scanned = false
    const controller = target.controller === 'adb' ? 'adb' : 'win32'
    const filters = {
      windowName: text(target.windowName),
      windowClassName: text(target.windowClassName),
      processName: text(target.processName)
    }
    if (controller === 'adb') target.devices = []
    else target.windows = []
    const payload = {
      Controller: controller,
      controller,
      WindowName: filters.windowName,
      windowName: filters.windowName,
      WindowClassName: filters.windowClassName,
      windowClassName: filters.windowClassName,
      ProcessName: filters.processName,
      processName: filters.processName,
      AdbPath: target.adbPath,
      adbPath: target.adbPath,
      AdbAddress: target.adbAddress,
      adbAddress: target.adbAddress,
      AgentPath: target.agentPath,
      agentPath: target.agentPath
    }
    try {
      let response
      try {
        response = await apiMethods.maaScanTargets(payload)
      } catch (error) {
        if (!legacyEndpointUnavailable(error)) throw error
        response = controller === 'adb' ? await apiMethods.maaAdbDevices() : await apiMethods.maaWindows()
      }
      let list = responseList(response, controller === 'adb' ? 'devices' : 'windows')
      if (controller === 'win32') {
        // 旧后端扫描接口不接收过滤条件，回退时在浏览器中保持同样的模糊匹配语义。
        list = list.filter((item) => fuzzyTextMatch(item?.windowName, filters.windowName) &&
          fuzzyTextMatch(item?.className, filters.windowClassName) &&
          fuzzyProcessMatch(item?.processName, filters.processName))
        if (generation !== targetScanGeneration) return []
        const selectedIdentity = target.selectedWindow ? windowIdentity(target.selectedWindow) : ''
        target.selectedWindow = selectedIdentity
          ? list.find((item) => windowIdentity(item) === selectedIdentity) || null
          : null
      }
      if (generation !== targetScanGeneration) return []
      if (controller === 'adb') target.devices = list
      else target.windows = list
      target.scanned = true
      const available = controller === 'adb' ? list : list.filter((item) => item?.available !== false)
      if (available.length === 1 && (controller === 'adb' || !target.selectedWindow)) selectTarget(available[0])
      if (!silent) message.success(`扫描完成，共找到 ${list.length} 个目标`)
      return list
    } catch (error) {
      if (generation === targetScanGeneration && !silent) message.error(error?.message || error?.error || '扫描 Maa 目标失败')
      return []
    } finally {
      if (generation === targetScanGeneration) target.scanning = false
    }
  }

  const selectTarget = (item) => {
    if (target.controller === 'adb') {
      target.adbAddress = text(item?.address)
      target.adbPath = text(item?.adbPath) || target.adbPath
      return Boolean(target.adbAddress)
    }
    if (item?.available === false) {
      message.warning('该窗口当前不可连接，请恢复或重新打开窗口后扫描')
      return false
    }
    target.selectedWindow = { ...item }
    return Boolean(target.selectedWindow.windowName)
  }

  const connectTarget = async () => {
    const controller = target.controller === 'adb' ? 'adb' : 'win32'
    if (running.value) {
      message.warning('请先停止正在运行的 Maa 任务')
      return false
    }
    if (controller === 'adb' && !text(target.adbAddress)) {
      message.warning('请先扫描并选择 ADB 设备')
      return false
    }
    const selectedWindow = target.selectedWindow
    if (controller === 'win32' && (!selectedWindow || selectedWindow.available === false || !windowMatchesSelectors(selectedWindow, target))) {
      target.selectedWindow = null
      message.warning('筛选条件已变化，请重新扫描并选择 Windows 窗口')
      return false
    }
    const selectors = resolveMaaWindowSelectors(target)
    const selectorWindowName = selectors.windowName
    const selectorClassName = selectors.className
    const selectorProcessName = selectors.processName
    target.connecting = true
    const payload = {
      Controller: controller,
      controller,
      WindowName: controller === 'win32' ? selectorWindowName : '',
      windowName: controller === 'win32' ? selectorWindowName : '',
      WindowClassName: controller === 'win32' ? selectorClassName : '',
      windowClassName: controller === 'win32' ? selectorClassName : '',
      ProcessName: controller === 'win32' ? selectorProcessName : '',
      processName: controller === 'win32' ? selectorProcessName : '',
      WindowPID: controller === 'win32' ? Number(selectedWindow?.pid) || 0 : 0,
      windowPid: controller === 'win32' ? Number(selectedWindow?.pid) || 0 : 0,
      WindowHandle: controller === 'win32' ? text(selectedWindow?.handle) : '',
      windowHandle: controller === 'win32' ? text(selectedWindow?.handle) : '',
      AdbPath: target.adbPath,
      adbPath: target.adbPath,
      AdbAddress: target.adbAddress,
      adbAddress: target.adbAddress,
      AgentPath: target.agentPath,
      agentPath: target.agentPath,
      restore: true,
      activate: true,
      persist: target.persist
    }
    try {
      let response
      try {
        response = await apiMethods.maaConnection(payload)
      } catch (error) {
        if (!legacyEndpointUnavailable(error)) throw error
        response = await apiMethods.maaInit(payload)
      }
      const data = response?.data || {}
      Object.assign(runtime, data)
      runtime.initialized = data.initialized !== false
      runtime.controller = controller
      runtime.windowTitle = text(data.windowTitle) || (controller === 'adb' ? target.adbAddress : text(selectedWindow?.windowName))
      runtime.activated = controller !== 'win32' || data.activated !== false
      runtime.activationError = text(data.activationError)
      runtime.screenshotDataUrl = ''
      runtime.screenshotWidth = 0
      runtime.screenshotHeight = 0
      runtime.lastError = ''
      if (runtime.activationError) message.warning(`目标已连接，但窗口激活失败：${runtime.activationError}`)
      else if (controller === 'win32' && runtime.activated === false) message.warning('目标已连接，但窗口未保持前台状态')
      else message.success(controller === 'win32' ? 'Maa 目标已连接并激活' : 'Maa 目标已连接')
      return true
    } catch (error) {
      runtime.lastError = error?.message || error?.error || '连接 Maa 目标失败'
      message.error(runtime.lastError)
      return false
    } finally {
      target.connecting = false
    }
  }

  const activateTarget = async () => {
    if (!runtime.initialized || runtime.controller !== 'win32') {
      message.warning('请先连接 Windows 窗口')
      return false
    }
    if (running.value) {
      message.warning('Maa 任务运行中，不能单独激活窗口')
      return false
    }
    target.activating = true
    try {
      const response = await apiMethods.maaActivateTarget()
      Object.assign(runtime, response?.data || {})
      runtime.activated = true
      runtime.activationError = ''
      message.success('目标窗口已激活')
      return true
    } catch (error) {
      runtime.activated = false
      runtime.activationError = error?.message || error?.error || '激活目标窗口失败'
      message.error(runtime.activationError)
      return false
    } finally {
      target.activating = false
    }
  }

  const testScreenshot = async () => {
    if (!runtime.initialized) {
      message.warning('请先连接调试目标')
      return false
    }
    if (running.value) {
      message.warning('Maa 任务运行中，不能单独测试截图')
      return false
    }
    target.testingScreenshot = true
    try {
      const response = await apiMethods.maaScreenshot()
      const data = response?.data || {}
      const dataUrl = text(data.dataUrl)
      if (!dataUrl) throw new Error('Maa 返回的截图为空')
      runtime.screenshotDataUrl = dataUrl
      runtime.screenshotWidth = Number(data.width) || 0
      runtime.screenshotHeight = Number(data.height) || 0
      message.success(`截图成功${runtime.screenshotWidth && runtime.screenshotHeight ? `：${runtime.screenshotWidth} × ${runtime.screenshotHeight}` : ''}`)
      return true
    } catch (error) {
      runtime.lastError = error?.message || error?.error || '测试 Maa 截图失败'
      message.error(runtime.lastError)
      return false
    } finally {
      target.testingScreenshot = false
    }
  }

  const shutdown = async () => {
    if (running.value) {
      message.warning('请先停止正在运行的 Maa 任务')
      return false
    }
    target.shuttingDown = true
    try {
      const response = await apiMethods.maaShutdown()
      Object.assign(runtime, response?.data || {}, {
        initialized: false,
        controller: '',
        windowTitle: '',
        activated: false,
        activationError: '',
        screenshotDataUrl: '',
        screenshotWidth: 0,
        screenshotHeight: 0,
        lastError: ''
      })
      message.success('Maa 运行时已释放')
      return true
    } catch (error) {
      message.error(error?.message || error?.error || '释放 Maa 运行时失败')
      return false
    } finally {
      target.shuttingDown = false
    }
  }

  const appendJobEvents = (job = {}) => {
    const selectedEvents = selectMaaJobEvents(Array.isArray(job.events) ? job.events : [])
    const selectedFailureIds = new Set(selectedEvents.filter((event) => text(event.type).endsWith('.Failed')).map((event) => {
      const nodeId = text(event.nodeId || event.node || job.currentNode || job.current_node)
      return `${event.at || ''}-${text(event.type)}-${nodeId}-${event.taskId || ''}`
    }))
    if (selectedFailureIds.size) {
      run.logs = run.logs.filter((entry) => !entry.failureEvent || selectedFailureIds.has(entry.id))
    }
    selectedEvents.forEach((event) => {
      const type = text(event.type)
      const failed = type.endsWith('.Failed')
      const succeeded = type.endsWith('.Succeeded')
      const starting = type.endsWith('.Starting')
      const nodeId = text(event.nodeId || event.node || (failed ? job.currentNode || job.current_node : ''))
      const label = nodeLabel(nodeId, event.nodeLabel || event.node_label)
      if (type === 'Node.PipelineNode.Succeeded' && nodeId && !run.completedNodes.includes(nodeId)) {
        run.completedNodes.push(nodeId)
      }
      const fallback = failed
        ? `步骤“${label || nodeId}”执行失败`
        : succeeded
          ? `步骤“${label || nodeId}”执行成功`
          : starting
            ? `开始执行步骤“${label || nodeId}”`
            : `${label || '任务'}状态已更新`
      appendLog({
        ...event,
        id: `${event.at || ''}-${type}-${nodeId}-${event.taskId || ''}`,
        nodeId,
        nodeLabel: label,
        level: failed ? 'error' : succeeded ? 'success' : event.level,
        failureEvent: failed,
        message: event.message || fallback
      })
    })
  }

  const sameStopRequest = (request) => activeStopRequest === request &&
    request.generation === pollGeneration &&
    (!request.jobId || text(run.jobId) === request.jobId)

  const finishStopRequest = (request) => {
    if (!sameStopRequest(request) || !request.httpDone || !request.terminal) return
    activeStopRequest = null
    run.stopping = false
  }

  const markStopTerminal = (generation, jobId = '') => {
    const request = activeStopRequest
    if (!request || request.generation !== generation || (request.jobId && request.jobId !== jobId)) return
    request.terminal = true
    // 提交任务失败或旧接口直接返回结果时没有可发送的停止请求。
    if (!request.sent) request.httpDone = true
    finishStopRequest(request)
  }

  const applyJobSnapshot = (job = {}, nodeCount = 1, generation = pollGeneration, jobId = text(run.jobId)) => {
    run.syncing = false
    const snapshotNode = text(job.nodeId || job.currentNode || job.current_node)
    if (snapshotNode) {
      run.currentNode = snapshotNode
      run.currentNodeLabel = nodeLabel(snapshotNode, job.nodeLabel || job.node_label)
    }
    run.currentWindowAlias = text(job.windowAlias || job.window_alias)
    run.failedPath = text(job.failedPath || job.failed_path || job.path)
    appendJobEvents(job)
    if (Number.isFinite(Number(job.progress))) run.percent = Math.min(99, Math.max(1, Number(job.progress)))
    else {
      const completed = (job.events || []).filter((event) => text(event.type) === 'Node.PipelineNode.Succeeded').length
      run.percent = Math.min(99, Math.max(3, Math.round(completed / Math.max(1, nodeCount) * 100)))
    }
    if (!['success', 'failed', 'stopped'].includes(job.status)) return false
    run.status = job.status === 'success' ? 'success' : job.status
    run.percent = 100
    run.result = job.result || null
    run.error = job.status === 'success' || job.status === 'stopped' ? '' : text(job.error) || 'Maa 任务执行失败'
    if (job.status === 'success') {
      // on_error 已恢复的中间失败仍保留诊断信息，但不能继续显示为最终错误。
      run.failedPath = ''
      run.logs = run.logs.map((entry) => entry.failureEvent ? { ...entry, level: 'warn', stage: '已恢复' } : entry)
    }
    if (run.error && !run.logs.some((entry) => entry.level === 'error')) {
      appendLog({ level: 'error', nodeId: run.currentNode, stage: '失败', message: run.error })
    }
    markStopTerminal(generation, jobId)
    return true
  }

  const streamJob = async (jobId, generation, nodeCount = 1) => {
    if (typeof window.fetch !== 'function' || typeof window.AbortController !== 'function') {
      throw new Error('当前浏览器不支持任务事件流')
    }
    activeStreamController?.abort()
    const controller = new window.AbortController()
    activeStreamController = controller
    const token = localStorage.getItem('aBgiToken')
    let response
    try {
      response = await window.fetch(`/api/maa/events?jobId=${encodeURIComponent(jobId)}`, {
        headers: {
          Accept: 'text/event-stream',
          ...(token ? { Authorization: token } : {})
        },
        cache: 'no-store',
        signal: controller.signal
      })
    } catch (error) {
      if (activeStreamController === controller) activeStreamController = null
      throw error
    }
    if (!response.ok || !String(response.headers.get('content-type') || '').includes('text/event-stream') || !response.body) {
      controller.abort()
      if (activeStreamController === controller) activeStreamController = null
      throw new Error(`任务事件流不可用: HTTP ${response.status}`)
    }
    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    try {
      while (generation === pollGeneration) {
        const { value, done } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        // 网络分片可能正好切在 CR 与 LF 之间，拼接后再统一换行才能稳定识别 SSE 事件边界。
        buffer = buffer.replace(/\r\n/g, '\n')
        let boundary = buffer.indexOf('\n\n')
        while (boundary >= 0) {
          const block = buffer.slice(0, boundary)
          buffer = buffer.slice(boundary + 2)
          const data = block.split('\n')
            .filter((line) => line.startsWith('data:'))
            .map((line) => line.slice(5).trimStart())
            .join('\n')
          if (data) {
            const payload = JSON.parse(data)
            const job = payload?.data || payload
            if (applyJobSnapshot(job, nodeCount, generation, jobId)) return job
          }
          boundary = buffer.indexOf('\n\n')
        }
      }
    } finally {
      reader.releaseLock()
      if (activeStreamController === controller) activeStreamController = null
    }
    if (generation === pollGeneration) throw new Error('任务事件流已断开')
    return null
  }

  const pollJob = async (jobId, generation, nodeCount = 1) => {
    let consecutiveFailures = 0
    for (let index = 0; index < 1200 && generation === pollGeneration; index += 1) {
      await sleep(700)
      if (generation !== pollGeneration) return null
      try {
        const response = await apiMethods.maaJob(jobId)
        const job = response?.data || {}
        consecutiveFailures = 0
        if (applyJobSnapshot(job, nodeCount, generation, jobId)) return job
      } catch (error) {
        consecutiveFailures += 1
        run.syncing = true
        if (consecutiveFailures >= 8) throw new Error(error?.message || error?.error || '无法同步 Maa 任务状态')
      }
    }
    if (generation === pollGeneration) throw new Error('任务运行时间过长，请查看 Maa 日志')
    return null
  }

  const execute = async ({ content, entry, nodeCount = 1, test = false } = {}) => {
    if (running.value) return false
    pollGeneration += 1
    const generation = pollGeneration
    activeStopRequest = null
    Object.assign(run, {
      status: 'running',
      loading: true,
      stopping: false,
      syncing: false,
      percent: 3,
      jobId: '',
      currentNode: text(entry),
      currentNodeLabel: nodeLabel(entry),
      currentWindowAlias: '',
      failedPath: '',
      completedNodes: [],
      error: '',
      result: null,
      logs: []
    })
    appendLog({ nodeId: entry, stage: test ? '步骤测试' : '提交运行', message: test ? '正在准备并测试当前步骤' : '正在提交整个流程' })
    try {
      const response = await apiMethods.maaRun({ entry, override: content, async: true })
      const data = response?.data || {}
      run.jobId = text(data.jobId || data.id)
      if (run.jobId) {
        appendLog({ stage: '任务已创建', message: `任务 ID：${run.jobId}` })
        const pendingStop = activeStopRequest
        if (pendingStop?.generation === generation) {
          pendingStop.jobId = run.jobId
          await sendStopRequest(pendingStop)
        }
        try {
          await streamJob(run.jobId, generation, nodeCount)
        } catch (streamError) {
          if (generation !== pollGeneration) return false
          run.syncing = true
          appendLog({ level: 'warn', stage: '状态同步', message: '事件流已断开，正在切换到状态轮询' })
          await pollJob(run.jobId, generation, nodeCount)
        }
      } else {
        run.status = data.success === false ? 'failed' : 'success'
        run.percent = 100
        run.result = data
        run.error = run.status === 'success' ? '' : text(data.message) || 'Maa 任务执行失败'
        appendLog({ level: run.status, nodeId: entry, stage: run.status, message: data.message || (run.status === 'success' ? '任务执行成功' : run.error) })
        markStopTerminal(generation)
      }
      if (run.status === 'success') message.success(test ? '当前步骤测试完成' : '流程运行完成')
      else if (run.error) message.error(run.error)
      return run.status === 'success'
    } catch (error) {
      if (generation !== pollGeneration) return false
      run.status = 'failed'
      run.error = error?.message || error?.error || 'Maa 任务执行失败'
      appendLog({ level: 'error', nodeId: run.currentNode, stage: '失败', message: run.error })
      if (!run.jobId) markStopTerminal(generation)
      message.error(run.error)
      return false
    } finally {
      if (generation === pollGeneration) {
        run.loading = false
      }
    }
  }

  const sendStopRequest = (request) => {
    if (request.promise) return request.promise
    request.sent = true
    request.promise = (async () => {
      try {
        await apiMethods.maaStop(request.jobId)
        // 停止接口只表示请求已受理，继续等待 SSE 或轮询返回后端的真实终态。
        if (sameStopRequest(request) && run.status === 'running') {
          appendLog({ level: 'warn', nodeId: run.currentNode, stage: '停止中', message: '已发送停止请求，正在等待任务结束' })
        }
      } catch (error) {
        // 请求失败时允许用户重试；迟到错误不能覆盖已经到达的真实终态或后续任务。
        if (sameStopRequest(request) && !request.terminal) {
          activeStopRequest = null
          run.stopping = false
          message.error(error?.message || error?.error || '停止 Maa 任务失败')
        }
      } finally {
        request.httpDone = true
        finishStopRequest(request)
      }
    })()
    return request.promise
  }

  const stop = async () => {
    if (run.status !== 'running' || run.stopping) return
    const generation = pollGeneration
    run.stopping = true
    const jobId = text(run.jobId)
    const request = {
      generation,
      jobId,
      sent: false,
      httpDone: false,
      terminal: false,
      promise: null
    }
    activeStopRequest = request
    if (!jobId) {
      // 异步任务编号返回后 execute 会立即补发定向停止请求。
      appendLog({ level: 'warn', nodeId: run.currentNode, stage: '停止中', message: '正在等待任务创建后停止' })
      return
    }
    await sendStopRequest(request)
  }

  const dispose = () => {
    activeStreamController?.abort()
    activeStreamController = null
    activeStopRequest = null
    pollGeneration += 1
  }
  onBeforeUnmount(dispose)

  return {
    setup,
    target,
    runtime,
    run,
    running,
    refreshSetup,
    scanTargets,
    selectTarget,
    connectTarget,
    activateTarget,
    testScreenshot,
    shutdown,
    execute,
    stop,
    appendLog,
    clearLogs,
    dispose
  }
}

export default useMaaRuntime
