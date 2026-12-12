// 统一后端响应形状，并过滤空名称和重复配置组。
export const normalizeOneDragonGroupProgress = payload => {
  const data = payload?.data && !Array.isArray(payload.data) ? payload.data : payload || {}
  const seen = new Set()
  const groups = []

  for (const item of Array.isArray(data.groups) ? data.groups : []) {
    const name = String(item?.name || '').trim()
    if (!name || seen.has(name)) continue
    seen.add(name)
    groups.push({ name, completed: item?.completed === true })
  }

  return {
    configName: String(data.configName || ''),
    runFound: data.runFound === true,
    runCompleted: data.runCompleted === true,
    logFile: String(data.logFile || ''),
    groups
  }
}

// 首次展示时默认选择所有尚未执行结束的配置组。
export const getDefaultContinueGroupNames = groups => (
  (Array.isArray(groups) ? groups : [])
    .filter(group => group?.completed !== true && String(group?.name || '').trim())
    .map(group => String(group.name).trim())
)

// 汇总数字仅用于界面展示，不参与实际启动判断。
export const summarizeOneDragonGroupProgress = groups => {
  const list = Array.isArray(groups) ? groups : []
  const completed = list.filter(group => group?.completed === true).length
  return {
    total: list.length,
    completed,
    pending: list.length - completed
  }
}

// 按钮文案始终显示本次将启动的配置组数量。
export const formatContinueGroupActionLabel = (selectedCount, continuing = false) => {
  if (continuing) return '继续启动中...'
  return `继续跑（${Math.max(0, Number(selectedCount) || 0)}）`
}

// 同时校验请求序号和配置名，避免快速切换时旧请求覆盖新结果。
export const isCurrentOneDragonProgressRequest = (requestId, latestRequestId, requestedName, selectedName) => (
  requestId === latestRequestId && String(requestedName || '') === String(selectedName || '')
)
