import { ref } from 'vue'
import { updateErrorText, updateTask } from './useGenshinUpdate.mjs'

const DISMISSED_KEY = 'genshin-schedule-update-dismissed'

function defaultStorage() {
  try {
    return typeof window !== 'undefined' ? window.localStorage : null
  } catch {
    return null
  }
}

export function useScheduledGenshinUpdate(
  api,
  { storage = defaultStorage(), schedule = setTimeout, unschedule = clearTimeout } = {}
) {
  const open = ref(false)
  const task = ref(null)
  const statusError = ref('')
  let dismissedId = ''
  try {
    dismissedId = storage?.getItem?.(DISMISSED_KEY) || ''
  } catch {
    dismissedId = ''
  }
  let baselineSeen = false
  let baselineId = ''
  let lastSeenId = ''
  let explicitOpen = false
  let timer = null
  let disposed = false
  let controller = new AbortController()

  const clearTimer = () => {
    if (timer !== null) {
      unschedule(timer)
      timer = null
    }
  }

  const scheduleNext = (delay) => {
    clearTimer()
    if (!disposed) {
      timer = schedule(refresh, delay)
    }
  }

  const persistDismissed = (id) => {
    dismissedId = id
    try {
      storage?.setItem?.(DISMISSED_KEY, id)
    } catch {
      // 忽略本地存储写入异常，保留内存状态。
    }
  }

  async function refresh() {
    if (disposed) return
    clearTimer()
    const requestController = controller
    try {
      const result = updateTask(await api.getGenshinUpdateStatus(requestController.signal))
      if (disposed || requestController.signal.aborted) return
      statusError.value = ''

      if (result.source !== 'schedule' || result.state === 'idle') {
        task.value = null
        open.value = false
        explicitOpen = false
        baselineSeen = true
        scheduleNext(5000)
        return
      }

      const id = result.id || ''
      if (!baselineSeen) {
        baselineSeen = true
        baselineId = id
        lastSeenId = id
        if (!result.running) {
          if (id && id === dismissedId) {
            // 已手动关闭的终态任务保留快照，允许用户重新打开查看结果。
            task.value = result
            open.value = false
          } else {
            // 首次进入页面时已存在的旧终态任务不自动打扰。
            task.value = null
            open.value = false
          }
          scheduleNext(5000)
          return
        }
      }

      if (id && id !== lastSeenId) {
        lastSeenId = id
        explicitOpen = false
      }

      task.value = result
      if (explicitOpen) {
        open.value = true
      } else if (id && id === dismissedId) {
        open.value = false
      } else if (!result.running && id === baselineId && !open.value) {
        open.value = false
      } else {
        open.value = true
      }

      scheduleNext(result.running ? 2000 : 5000)
    } catch (reason) {
      if (disposed) return
      const status = reason?.response?.status ?? reason?.status
      if (status === 401) {
        task.value = null
        open.value = false
        explicitOpen = false
        dispose()
        return
      }
      statusError.value = updateErrorText(reason)
      scheduleNext(5000)
    }
  }

  function close() {
    open.value = false
    explicitOpen = false
    const id = task.value?.id || lastSeenId
    if (id) {
      persistDismissed(id)
    }
  }

  function reopen() {
    if (!task.value) return
    explicitOpen = true
    open.value = true
  }

  function dispose() {
    if (disposed) return
    disposed = true
    clearTimer()
    controller.abort()
  }

  return { open, task, statusError, refresh, close, reopen, dispose }
}
