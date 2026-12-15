import { computed, ref } from 'vue'

export const GENSHIN_UPDATE_STATES = {
  idle: '尚未开始', checking: '检查中', preparing: '准备更新', downloading: '下载中',
  installing: '安装中', verifying: '校验中', completed: '更新完成', failed: '更新失败',
  cancelled: '已取消', interrupted: '更新中断'
}

export function updateResponse(response) {
  // 客户端拦截器已返回 HTTP body，这里仅解包 handoff 规定的业务 data。
  if (response?.status !== 'success' || !response.data || typeof response.data !== 'object') {
    throw new Error(response?.message || response?.error || '更新接口返回了无效响应')
  }
  return response.data
}

export function updateTask(response) {
  const task = updateResponse(response)
  if (typeof task.running !== 'boolean' || !Object.hasOwn(GENSHIN_UPDATE_STATES, task.state)) {
    throw new Error('更新状态格式异常，请刷新状态重试')
  }
  if (task.running && ['idle', 'completed', 'failed', 'cancelled', 'interrupted'].includes(task.state)) {
    throw new Error('更新状态不一致，请刷新状态重试')
  }
  return task
}

export const updateErrorText = (reason) => reason?.message || reason?.error || '无法连接更新服务，请刷新重试'
export const updateProgress = (task) => {
  const value = Number(task?.progress)
  if (!Number.isFinite(value)) return 0
  // 保留一位小数且不向上越过实际进度，避免长小数撑出弹框。
  return Math.floor(Math.max(0, Math.min(100, value)) * 10) / 10
}
export function formatUpdateBytes(value) {
  const bytes = Number(value)
  if (!Number.isFinite(bytes) || bytes < 0) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(Math.max(1, bytes)) / Math.log(1024)), units.length - 1)
  return `${(bytes / 1024 ** index).toFixed(index ? 1 : 0)} ${units[index]}`
}

// 与 UI 分开，允许用离线 API 验证网络故障、终态及重试，不调用真实更新。
export function useGenshinUpdate(api, { schedule = setTimeout, unschedule = clearTimeout } = {}) {
  const installPath = ref('')
  const checkedPath = ref('')
  const check = ref(null)
  const task = ref(null)
  const checkError = ref('')
  const statusError = ref('')
  const actionError = ref('')
  const checking = ref(false)
  const refreshing = ref(false)
  // 两种操作共享提交锁，按钮只显示各自的提交状态。
  const submittingAction = ref('')
  const submitting = computed(() => submittingAction.value !== '')
  const stopping = ref(false)
  const connected = ref(false)
  const active = computed(() => task.value?.running === true)
  // 旧后端缺少 action 时按正式更新处理，预下载须由检查结果明确开放。
  const isPreload = computed(() => task.value?.action === 'preload')
  const ready = computed(() => connected.value && !active.value && !checking.value && !refreshing.value &&
    !submitting.value && !stopping.value && check.value?.engineReady === true &&
    Boolean(check.value?.installPath) && installPath.value.trim() === checkedPath.value)
  const canStart = computed(() => ready.value && check.value?.canUpdate === true)
  // 旧后端缺少完成标记时沿用原有逻辑，已完成的版本禁止重复预下载。
  const preDownloadCompleted = computed(() => check.value?.preDownloadCompleted === true)
  const canPreload = computed(() => ready.value && !preDownloadCompleted.value && check.value?.preDownloadAvailable === true)
  let timer = null
  let disposed = false
  const controller = new AbortController()
  const signal = controller.signal
  const clearTimer = () => { if (timer !== null) unschedule(timer); timer = null }
  const poll = () => {
    clearTimer()
    if (!disposed && (active.value || !connected.value)) timer = schedule(refresh, 2000)
  }

  async function inspect() {
    if (disposed || checking.value || active.value || submitting.value || stopping.value) return
    checking.value = true
    checkError.value = ''
    check.value = null
    const path = installPath.value.trim()
    try {
      const result = updateResponse(await api.checkGenshinUpdate(path, signal))
      if (disposed || path !== installPath.value.trim()) return
      check.value = result
      installPath.value = result.installPath || path
      checkedPath.value = installPath.value.trim()
    } catch (reason) {
      if (!disposed) checkError.value = updateErrorText(reason)
    } finally {
      if (!disposed) checking.value = false
    }
  }

  async function refresh() {
    if (disposed || refreshing.value) return
    clearTimer()
    refreshing.value = true
    try {
      const result = updateTask(await api.getGenshinUpdateStatus(signal))
      if (disposed) return
      const wasActive = active.value
      task.value = result
      connected.value = true
      statusError.value = ''
      if (result.running && result.installPath) installPath.value = result.installPath
      // 成功后重新检查版本，避免保留旧 canUpdate 允许再次更新。
      if (wasActive && !result.running) {
        check.value = null
        await inspect()
      }
    } catch (reason) {
      if (!disposed) { connected.value = false; statusError.value = updateErrorText(reason) }
    } finally {
      if (!disposed) { refreshing.value = false; poll() }
    }
  }

  // 固定入口操作，避免将按钮点击事件当作操作类型传入。
  const start = () => submit('update')
  const preload = () => submit('preload')
  async function submit(action) {
    const preloading = action === 'preload'
    if (disposed || !(preloading ? canPreload.value : canStart.value)) return
    submittingAction.value = action
    actionError.value = ''
    clearTimer()
    try {
      const response = preloading
        ? await api.startGenshinPreload(checkedPath.value, signal)
        : await api.startGenshinUpdate(checkedPath.value, signal)
      const result = updateTask(response)
      if (disposed) return
      task.value = result
      connected.value = true
      statusError.value = ''
      check.value = null
    } catch (reason) {
      if (!disposed) actionError.value = updateErrorText(reason)
    } finally {
      if (!disposed) {
        submittingAction.value = ''
        // POST 断线也可能已创建任务，先查询再允许下一次启动。
        connected.value = false
        await refresh()
        if (!active.value && !check.value) await inspect()
      }
    }
  }

  async function stop() {
    if (disposed || !connected.value || !active.value || refreshing.value || stopping.value || submitting.value) return
    stopping.value = true
    actionError.value = ''
    clearTimer()
    try {
      // 绑定点击时的任务，预下载让位后由服务端核对编号。
      const result = updateTask(await api.stopGenshinUpdate(signal, task.value?.id))
      if (!disposed) task.value = result
    } catch (reason) {
      if (!disposed) actionError.value = updateErrorText(reason)
    } finally {
      if (!disposed) {
        stopping.value = false
        await refresh()
        // 停止接口直接返回终态时，刷新不会再观察到运行态切换。
        if (connected.value && !active.value && !check.value && !checkError.value) await inspect()
      }
    }
  }

  async function initialize() {
    await refresh()
    if (!disposed && connected.value && !active.value) await inspect()
  }
  function dispose() {
    disposed = true
    clearTimer()
    controller.abort()
  }

  return { installPath, check, task, checkError, statusError, actionError, checking, refreshing, submitting,
    submittingAction, stopping, connected, active, isPreload, preDownloadCompleted, canStart, canPreload, inspect, refresh,
    start, preload, stop, initialize, dispose }
}
