export const intersectionCatalogs = (catalogs, field) => {
  if (!Array.isArray(catalogs) || catalogs.length === 0) return []
  const first = Array.isArray(catalogs[0]?.[field]) ? catalogs[0][field] : []
  const remaining = catalogs.slice(1).map((catalog) => new Set(
    Array.isArray(catalog?.[field]) ? catalog[field] : []
  ))
  return first.filter((name, index) => (
    first.indexOf(name) === index && remaining.every((items) => items.has(name))
  ))
}

const systemHotKeyOrder = [
  '启动停止BetterGI',
  '启动停止一条龙',
  '日志与状态窗口展示开关',
  '暂停当前脚本/ 独立任务',
  '停止当前脚本/ 独立任务',
  '游戏截图'
]

const normalizeHotKeyAction = (value) => String(value || '').trim().replace(/\s+/g, '').replace(/／/g, '/')
const systemHotKeyRanks = new Map(systemHotKeyOrder.map((name, index) => [normalizeHotKeyAction(name), index]))

const normalizeHotKeyItems = (items, includeId = false) => {
  if (!Array.isArray(items)) return []
  return items.map((item) => ({
    ...(includeId ? { id: item?.id ?? item?.ID } : {}),
    name: String(item?.name || '').trim(),
    key: String(item?.key || item?.KeyValue || '').trim()
  })).filter((item) => item.name && item.key && (!includeId || item.id))
}

export const normalizeTeamHotKeyCatalog = (value) => {
  const source = value && typeof value === 'object' ? value : {}
  const system = normalizeHotKeyItems(source.system).sort((left, right) => {
    const leftRank = systemHotKeyRanks.get(normalizeHotKeyAction(left.name)) ?? Number.MAX_SAFE_INTEGER
    const rightRank = systemHotKeyRanks.get(normalizeHotKeyAction(right.name)) ?? Number.MAX_SAFE_INTEGER
    return leftRank - rightRank || left.name.localeCompare(right.name, 'zh-Hans-CN')
  })
  return { system, custom: normalizeHotKeyItems(source.custom, true) }
}

export const isHotKeyRequestCurrent = (state, targetKey, sequence) => (
  Boolean(state) && state.targetKey === targetKey && state.sequence === sequence
)

export const summarizeActionResults = (results) => {
  const summary = { success: 0, failed: 0, unknown: 0, busy: 0 }
  for (const result of Array.isArray(results) ? results : []) {
    const status = String(result?.status || 'failed')
    if (Object.hasOwn(summary, status)) summary[status] += 1
    else summary.failed += 1
  }
  return summary
}

// 汇总选中节点的目录兼容性，供批量指挥台展示可执行与需跳过的节点。
export const summarizeCatalogCompatibility = (catalogs, field, requestedNames = []) => {
  // 统一待检查的配置名称，兼容单个名称和多选配置组两种输入。
  const names = [...new Set((Array.isArray(requestedNames) ? requestedNames : [requestedNames])
    .map(name => String(name || '').trim()).filter(Boolean))]
  // 规范目录项并标记目录是否可读取，避免异常响应被误判为空目录。
  const entries = (Array.isArray(catalogs) ? catalogs : []).map((catalog, index) => {
    const values = Array.isArray(catalog?.[field])
      ? [...new Set(catalog[field].map(name => String(name || '').trim()).filter(Boolean))]
      : null
    const missing = values ? names.filter(name => !values.includes(name)) : [...names]
    return {
      id: String(catalog?.id || '').trim(),
      name: String(catalog?.name || catalog?.displayName || catalog?.id || `节点 ${index + 1}`).trim(),
      readable: Array.isArray(values),
      names: values || [],
      missing,
      compatible: Array.isArray(values) && missing.length === 0
    }
  })
  // 计算全部可读目录的并集与交集，用于下拉选项和兼容性摘要。
  const readableEntries = entries.filter(entry => entry.readable)
  const allNames = [...new Set(readableEntries.flatMap(entry => entry.names))]
  const commonNames = allNames.filter(name => readableEntries.length > 0 && readableEntries.every(entry => entry.names.includes(name)))
  // 返回稳定的节点编号列表，调用方可直接将兼容节点作为批量请求目标。
  const compatibleIds = entries.filter(entry => entry.compatible && entry.id).map(entry => entry.id)
  return {
    requestedNames: names,
    total: entries.length,
    compatibleCount: entries.filter(entry => entry.compatible).length,
    incompatibleCount: entries.filter(entry => !entry.compatible).length,
    readableCount: readableEntries.length,
    compatibleIds,
    allNames,
    commonNames,
    entries
  }
}

// 判断单条批量操作结果是否适合再次提交，成功结果必须避免重复执行。
export const isRetryableActionResult = (result) => ['failed', 'unknown', 'busy'].includes(String(result?.status || '').trim())

// 提取可重试结果并去重节点编号，供失败和未知节点重试按钮复用。
export const collectRetryableActionResults = (results) => {
  const seen = new Set()
  return (Array.isArray(results) ? results : []).filter(result => {
    const id = String(result?.connectionId || '').trim()
    if (!id || seen.has(id) || !isRetryableActionResult(result)) return false
    seen.add(id)
    return true
  })
}

export const normalizeMonitorStatus = (value) => {
  const source = value && typeof value === 'object' ? value : {}
  const runtime = source.runtime && typeof source.runtime === 'object' ? source.runtime : source
  return {
    group: String(runtime.group || ''),
    line: String(runtime.line || ''),
    scriptName: String(runtime.scriptName || ''),
    progress: String(runtime.progress || ''),
    running: runtime.running === true,
    jsProgress: String(runtime.jsProgress || ''),
    title: String(runtime.title || ''),
    isAdmin: typeof runtime.isAdmin === 'boolean' ? runtime.isAdmin : null,
    sampledAt: source.sampledAt || runtime.sampledAt || ''
  }
}

const teamLogReconnectDelays = [1000, 2000, 4000, 8000, 15000]

export const teamLogReconnectDelay = (attempt) => {
  const index = Math.floor(Math.max(0, Math.min(teamLogReconnectDelays.length - 1, Number(attempt) || 0)))
  return teamLogReconnectDelays[index]
}

export const eligibleTeamLogIds = ({ connections, visibleIds, pageVisible } = {}) => {
  if (!pageVisible) return []
  const visible = new Set(Array.isArray(visibleIds) ? visibleIds : [])
  return (Array.isArray(connections) ? connections : [])
    .filter(item => item?.id && item.enabled !== false && visible.has(item.id))
    .map(item => item.id)
}

export const isTeamLogEventCurrent = (state, generation) => (
  Boolean(state) && state.generation === generation
)

export const appendBoundedTeamLog = (current, incoming, maxLines = 300, maxChars = 64 * 1024) => {
  const lineLimit = Math.max(1, Number(maxLines) || 1)
  const charLimit = Math.max(1, Number(maxChars) || 1)
  const chunks = `${String(current || '')}${String(incoming || '')}`.match(/.*?(?:\r?\n|$)/gs) || []
  let value = chunks.filter(Boolean).slice(-lineLimit).join('')
  const encoder = new TextEncoder()
  if (encoder.encode(value).length <= charLimit) return value
  let low = 0
  let high = value.length
  while (low < high) {
    const middle = Math.floor((low + high) / 2)
    if (encoder.encode(value.slice(middle)).length > charLimit) low = middle + 1
    else high = middle
  }
  value = value.slice(low)
  const firstNewline = value.indexOf('\n')
  return firstNewline >= 0 && firstNewline < value.length - 1 ? value.slice(firstNewline + 1) : value
}

const progressFromText = (value) => {
  const text = String(value || '').trim()
  const percent = text.match(/(\d+(?:\.\d+)?)\s*%/)
  if (percent) return Number(percent[1])
  const fraction = text.match(/(\d+)\s*\/\s*(\d+)/)
  if (fraction && Number(fraction[2]) > 0) return (Number(fraction[1]) / Number(fraction[2])) * 100
  return null
}

export const monitorProgressPercent = (runtime) => {
  const status = normalizeMonitorStatus(runtime)
  if (status.progress === '已经结束' || status.group.includes('==(已经结束)')) return 100
  const percent = progressFromText(status.progress) ?? progressFromText(status.jsProgress) ?? 0
  return Math.max(0, Math.min(100, Math.round(percent)))
}

export const monitorProgressLabel = (runtime) => {
  const status = normalizeMonitorStatus(runtime)
  const value = status.progress || status.jsProgress
  const fraction = value.match(/(\d+)\s*\/\s*(\d+)/)
  if (fraction) return `[${fraction[1]}/${fraction[2]}]`
  return value || '[--/--]'
}

export const buildMonitorRefreshQueue = ({ connectionIds, visibleIds, focusedId, pendingIds } = {}) => {
  const visible = new Set(Array.isArray(visibleIds) ? visibleIds : [])
  const pending = new Set(Array.isArray(pendingIds) ? pendingIds : [])
  const ordered = []
  if (focusedId) ordered.push(focusedId)
  for (const id of Array.isArray(connectionIds) ? connectionIds : []) {
    if (visible.has(id)) ordered.push(id)
  }
  return [...new Set(ordered)].filter(id => id && !pending.has(id))
}

export const normalizeTeamDisplayName = value => String(value ?? '').replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '') // 使用 Unicode 空白字符集与服务端保持相同的名称裁剪规则

export const validateTeamDisplayName = (value) => { // 校验用户输入的必填自定义节点名称
  const name = normalizeTeamDisplayName(value) // 去除首尾 Unicode 空白后再执行与服务端一致的名称校验
  if (!name) return '请输入节点名称' // 拒绝空名称和仅包含空白的名称
  if ([...name].length > 128) return '节点名称长度必须为 1 到 128 个字符' // 按 Unicode 码点计数以正确支持中文和表情字符
  if (/[\u0000-\u001f\u007f-\u009f]/.test(name)) return '节点名称不能包含控制字符' // 拒绝名称中的 C0 和 C1 控制字符
  return '' // 返回空字符串表示名称校验通过
} // 结束自定义节点名称校验

export const validateTeamApiKey = (value, required = true) => {
  const key = String(value || '').trim()
  if (!key) return required ? '请输入密钥' : ''
  if (key.length < 12 || key.length > 256) return '密钥长度必须为 12 到 256 位'
  if (/\s|[\u0000-\u001f\u007f]/.test(key)) return '密钥不能包含空白或控制字符'
  if (!/[A-Za-z]/.test(key) || !/[0-9]/.test(key)) return '密钥必须同时包含字母和数字'
  return ''
}

export const validateTeamAddress = (value) => {
  const address = String(value || '').trim()
  if (!address) return '请输入 ABGI 地址'
  try {
    const parsed = new URL(address)
    if (!['http:', 'https:'].includes(parsed.protocol)) return '地址必须使用 HTTP 或 HTTPS'
    if (!parsed.hostname || parsed.username || parsed.password) return '地址格式无效'
    if ((parsed.pathname && parsed.pathname !== '/') || parsed.search || parsed.hash) {
      return '地址只能包含协议、主机和端口'
    }
  } catch (_) {
    return '地址格式无效'
  }
  return ''
}
