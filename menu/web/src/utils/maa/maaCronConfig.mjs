import { getTargetReferenceInfo } from './maaPipeline.js'

const CONTROLLERS = new Set(['win32', 'adb'])

const KNOWN_KEYS = new Set([
  'controller',
  'targetType',
  'target',
  'window',
  'windowName',
  'pipeline',
  'file',
  'entry',
  'adbAddress',
  'adbPath',
  'agentPath'
])

const text = value => String(value ?? '').trim()

const firstText = (...values) => {
  for (const value of values) {
    const result = text(value)
    if (result) return result
  }
  return ''
}

export const normalizeMaaCronController = (value, fallback = 'win32') => {
  const controller = text(value).toLowerCase()
  return CONTROLLERS.has(controller) ? controller : fallback
}

const splitLegacyConfig = value => {
  if (value.includes('|')) return value.split('|')
  if (value.includes(',')) return value.split(',')
  return value.split(/\s+/)
}

/** 读取结构化参数和旧版“窗口|Pipeline|Entry”参数。 */
export const parseMaaCronConfig = value => {
  const source = text(value)
  if (!source) {
    return {
      controller: 'win32',
      target: '',
      pipeline: '',
      entry: '',
      adbPath: '',
      agentPath: '',
      extra: {}
    }
  }

  if (source.startsWith('{')) {
    try {
      const raw = JSON.parse(source)
      if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw new Error('参数不是对象')
      const inferred = text(raw.controller || raw.targetType) || (text(raw.adbAddress) ? 'adb' : 'win32')
      const controller = normalizeMaaCronController(inferred)
      const target = controller === 'adb'
        ? firstText(raw.adbAddress, raw.target)
        : firstText(raw.windowName, raw.window, raw.target)
      const extra = Object.fromEntries(Object.entries(raw).filter(([key]) => !KNOWN_KEYS.has(key)))
      return {
        controller,
        target,
        pipeline: firstText(raw.pipeline, raw.file),
        entry: text(raw.entry),
        adbPath: text(raw.adbPath),
        agentPath: text(raw.agentPath),
        extra
      }
    } catch {
      // JSON 损坏时保留在目标字段中，页面校验会提示用户重新选择。
      return { controller: 'win32', target: source, pipeline: '', entry: '', adbPath: '', agentPath: '', extra: {} }
    }
  }

  const [target = '', pipeline = '', entry = ''] = splitLegacyConfig(source).map(text)
  return {
    controller: 'win32',
    target,
    pipeline,
    entry,
    adbPath: '',
    agentPath: '',
    extra: {}
  }
}

/** 将页面选择结果写回 TaskCron 现有 data 字段。 */
export const serializeMaaCronConfig = config => {
  const controller = normalizeMaaCronController(config?.controller)
  const target = text(config?.target)
  const payload = {
    ...(config?.extra && typeof config.extra === 'object' ? config.extra : {}),
    controller,
    target,
    pipeline: text(config?.pipeline),
    entry: text(config?.entry)
  }
  if (controller === 'adb') {
    payload.adbAddress = target
    const adbPath = text(config?.adbPath)
    const agentPath = text(config?.agentPath)
    if (adbPath) payload.adbPath = adbPath
    if (agentPath) payload.agentPath = agentPath
  } else {
    payload.windowName = target
  }
  return JSON.stringify(payload)
}

export const getMaaCronEntryNames = content => {
  if (!content || typeof content !== 'object' || Array.isArray(content)) return []
  return Object.keys(content).filter(Boolean)
}

const readNodeType = value => {
  if (typeof value === 'string') return text(value)
  if (value && typeof value === 'object') return firstText(value.type, value.name)
  return ''
}

const readNodeTargets = value => {
  const values = Array.isArray(value) ? value : value ? [value] : []
  return values.map(item => {
    const reference = getTargetReferenceInfo(item)
    return reference.anchor ? '' : reference.name
  }).filter(Boolean)
}

const getNodeRuntimeShape = node => {
  const source = node && typeof node === 'object' && !Array.isArray(node) ? node : {}
  const recognitionParam = source.recognition && typeof source.recognition === 'object' &&
    source.recognition.param && typeof source.recognition.param === 'object'
    ? source.recognition.param
    : {}
  const actionParam = source.action && typeof source.action === 'object' &&
    source.action.param && typeof source.action.param === 'object'
    ? source.action.param
    : {}
  return {
    recognition: readNodeType(source.recognition) || 'DirectHit',
    action: readNodeType(source.action) || 'DoNothing',
    customAction: firstText(actionParam.custom_action, source.custom_action),
    next: readNodeTargets(source.next),
    onError: readNodeTargets(source.on_error)
  }
}

const isControllerFreeNode = shape => {
  if (shape.recognition !== 'DirectHit') return false
  if (['DoNothing', 'StopTask'].includes(shape.action)) return true
  if (shape.action !== 'Custom') return false
  return ['ABGIStartProcess', 'ABGIAcquireWindow', 'ABGISwitchWindow'].includes(shape.customAction)
}

/**
 * 从入口保守分析所有可达路径的目标需求。
 * pipeline 表示流程会自行获取/切换窗口，external 表示运行前必须连接目标，none 表示全程不需要目标。
 */
export const getMaaPipelineRunRequirements = (content, requestedEntry = '') => {
  const nodes = content && typeof content === 'object' && !Array.isArray(content) ? content : {}
  const requested = text(requestedEntry)
  const entry = (requested && nodes[requested] ? requested : '') ||
    ['Startup', 'Start', 'Entry', 'Main'].find(name => nodes[name]) || Object.keys(nodes)[0] || ''
  if (!entry || !nodes[entry]) {
    return { targetMode: 'none', entry: '', reachable: [], hasPipelineTarget: false }
  }

  const queue = [{ nodeId: entry, pipelineTargetReady: false }]
  const visited = new Set()
  const reachable = new Set()
  let hasPipelineTarget = false
  let requiresExternalTarget = false

  while (queue.length) {
    const current = queue.shift()
    const stateKey = `${current.nodeId}:${current.pipelineTargetReady ? 1 : 0}`
    if (visited.has(stateKey)) continue
    visited.add(stateKey)

    const node = nodes[current.nodeId]
    if (!node || typeof node !== 'object' || Array.isArray(node)) continue
    reachable.add(current.nodeId)
    const shape = getNodeRuntimeShape(node)
    const acquiresTarget = shape.action === 'Custom' && shape.customAction === 'ABGIAcquireWindow'
    const switchesTarget = shape.action === 'Custom' && shape.customAction === 'ABGISwitchWindow'
    const pipelineTargetReady = current.pipelineTargetReady || acquiresTarget
    if (acquiresTarget || switchesTarget) hasPipelineTarget = true
    if (!pipelineTargetReady && !isControllerFreeNode(shape)) requiresExternalTarget = true

    const rawReferences = [node.next, node.on_error].flatMap(value => Array.isArray(value) ? value : value ? [value] : [])
    if (!pipelineTargetReady && rawReferences.some(reference => getTargetReferenceInfo(reference).anchor)) {
      requiresExternalTarget = true
    }

    shape.next.forEach(nodeId => {
      if (nodes[nodeId]) queue.push({ nodeId, pipelineTargetReady })
    })
    shape.onError.forEach(nodeId => {
      if (nodes[nodeId]) queue.push({ nodeId, pipelineTargetReady: current.pipelineTargetReady })
    })
  }

  return {
    targetMode: requiresExternalTarget ? 'external' : hasPipelineTarget ? 'pipeline' : 'none',
    entry,
    reachable: [...reachable],
    hasPipelineTarget
  }
}

/** 判断入口是否为无需预先连接目标的 Windows 程序启动步骤。 */
export const getMaaCronLaunchPlan = (content, entry) => {
  const nodes = content && typeof content === 'object' && !Array.isArray(content) ? content : {}
  const node = nodes[text(entry)]
  if (!node || typeof node !== 'object' || Array.isArray(node)) {
    return { isLaunchProgram: false, next: [], targetRequired: true }
  }
  const action = readNodeType(node.action)
  const actionParam = node.action && typeof node.action === 'object' && node.action.param && typeof node.action.param === 'object'
    ? node.action.param
    : {}
  const customAction = firstText(actionParam.custom_action, node.custom_action)
  const isLaunchProgram = action.toLowerCase() === 'custom' && customAction === 'ABGIStartProcess'
  const next = readNodeTargets(node.next)
  return {
    isLaunchProgram,
    next,
    targetRequired: !isLaunchProgram || next.length > 0
  }
}
