import {
  deepClone,
  getPipelineNodeReferences,
  getTargetReferenceInfo,
  getTargetReferenceName,
  resolveEntry,
  setPipelineNodeReferences
} from './maaPipeline.js'

export const MAA_LAYOUT_SCHEMA_VERSION = 2
export const MAA_ANCHOR_NODE_PREFIX = '__maa_anchor__:'

const hasOwn = (value, key) => Object.prototype.hasOwnProperty.call(value || {}, key)
const finiteNumber = (value, fallback) => value !== null && value !== '' && Number.isFinite(Number(value)) ? Number(value) : fallback
const plainObject = (value) => value && typeof value === 'object' && !Array.isArray(value)

const normalizeViewport = (value = {}) => ({
  x: finiteNumber(value?.x, 0),
  y: finiteNumber(value?.y, 0),
  zoom: Math.max(0.01, finiteNumber(value?.zoom, 1))
})

const normalizeNodePositions = (value = {}) => {
  if (!plainObject(value)) return {}
  const result = {}
  Object.entries(value).forEach(([nodeId, position]) => {
    const id = String(nodeId || '').trim()
    if (!id || !plainObject(position)) return
    const x = finiteNumber(position.x, null)
    const y = finiteNumber(position.y, null)
    if (x === null || y === null) return
    result[id] = { x, y }
  })
  return result
}

const legacyStepPositions = (steps) => {
  const result = {}
  if (!Array.isArray(steps)) return result
  steps.forEach((step) => {
    const nodeId = String(step?.nodeId || '').trim()
    const position = plainObject(step?.position) ? step.position : step
    const x = finiteNumber(position?.x, null)
    const y = finiteNumber(position?.y, null)
    if (nodeId && x !== null && y !== null) result[nodeId] = { x, y }
  })
  return result
}

/**
 * 将旧项目元数据纯函数迁移为布局 schema v2。
 * updatedAt 由调用方传入或沿用旧值，函数内部不读取系统时间。
 */
export const migrateMaaLayoutMetadata = (metadata = {}, defaults = {}) => {
  const source = plainObject(metadata) ? metadata : {}
  const legacyLayout = plainObject(source.layout) ? source.layout : {}
  const viewportSource = plainObject(source.viewport)
    ? source.viewport
    : (plainObject(legacyLayout.viewport) ? legacyLayout.viewport : defaults.viewport)
  const nodes = {
    ...normalizeNodePositions(defaults.nodes),
    ...legacyStepPositions(source.steps),
    ...normalizeNodePositions(legacyLayout.nodes),
    ...normalizeNodePositions(source.nodes)
  }
  return {
    schemaVersion: MAA_LAYOUT_SCHEMA_VERSION,
    file: String(source.file || defaults.file || '').trim(),
    entry: String(source.entry || defaults.entry || '').trim(),
    viewport: normalizeViewport(viewportSource),
    nodes,
    updatedAt: String(source.updatedAt || defaults.updatedAt || '')
  }
}

export const migratePipelineProjectMetadataV2 = migrateMaaLayoutMetadata
export const createMaaLayoutMetadata = (value = {}) => migrateMaaLayoutMetadata(value)

const edgeFlow = (edge) => {
  const value = String(edge?.data?.flow || edge?.flow || edge?.sourceHandle || 'next')
  return value === 'onError' || value === 'on_error' ? 'on_error' : 'next'
}

const edgeId = (source, flow, order, target) => [
  'maa',
  encodeURIComponent(source),
  flow,
  order,
  encodeURIComponent(target)
].join(':')

export const maaAnchorNodeId = (name) => `${MAA_ANCHOR_NODE_PREFIX}${encodeURIComponent(String(name || '').trim())}`

export const maaAnchorNameFromNodeId = (nodeId) => {
  const value = String(nodeId || '')
  if (!value.startsWith(MAA_ANCHOR_NODE_PREFIX)) return ''
  try {
    return decodeURIComponent(value.slice(MAA_ANCHOR_NODE_PREFIX.length))
  } catch {
    return value.slice(MAA_ANCHOR_NODE_PREFIX.length)
  }
}

/** 将 Pipeline 的两类流向转换为有序图 edge。 */
export const pipelineModelToGraphEdges = (model) => {
  const edges = []
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  nodes.forEach((node) => {
    const source = String(node?.nodeId || node?.id || '').trim()
    if (!source) return
    ;[
      ['next', 'next'],
      ['onError', 'on_error']
    ].forEach(([modelFlow, graphFlow]) => {
      const state = getPipelineNodeReferences(node, modelFlow)
      state.references.forEach((reference, order) => {
        const referenceInfo = getTargetReferenceInfo(reference)
        const targetName = referenceInfo.name
        if (!targetName) return
        const dynamicAnchor = referenceInfo.anchor
        const target = dynamicAnchor ? maaAnchorNodeId(targetName) : targetName
        const data = {
          flow: graphFlow,
          order,
          targetName,
          reference: deepClone(reference)
        }
        if (plainObject(reference) && hasOwn(reference, 'jump_back')) data.jumpBack = deepClone(reference.jump_back)
        else if (referenceInfo.jumpBack) data.jumpBack = true
        if (plainObject(reference) && hasOwn(reference, 'anchor')) data.anchor = deepClone(reference.anchor)
        else if (referenceInfo.anchor) data.anchor = true
        edges.push({
          id: edgeId(source, graphFlow, order, target),
          source,
          target,
          sourceHandle: graphFlow,
          data
        })
      })
    })
  })
  return edges
}

const collectAnchorTargets = (nodes, known) => {
  const targets = new Map()
  const add = (anchorName, targetId) => {
    const name = String(anchorName || '').trim()
    const target = String(targetId || '').trim()
    if (!name || !known.has(target)) return
    if (!targets.has(name)) targets.set(name, new Set())
    targets.get(name).add(target)
  }
  nodes.forEach((node) => {
    const nodeId = String(node?.nodeId || node?.id || '').trim()
    const params = plainObject(node?.params) ? node.params : {}
    const unknown = plainObject(node?.unknown) ? node.unknown : {}
    const value = hasOwn(params, 'anchor') ? params.anchor : hasOwn(unknown, 'anchor') ? unknown.anchor : node?.anchor
    if (typeof value === 'string') add(value, nodeId)
    else if (Array.isArray(value)) value.forEach((name) => add(name, nodeId))
    else if (plainObject(value)) Object.entries(value).forEach(([name, target]) => add(name, target))
  })
  return targets
}

/** 分析目标节点的静态前置路径，并标记运行时 Anchor 造成的不确定入口。 */
export const analyzeMaaIncomingPaths = (model, targetId, options = {}) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const nodeIds = nodes.map((node) => String(node?.nodeId || node?.id || '').trim()).filter(Boolean)
  const known = new Set(nodeIds)
  const outgoing = new Map(nodeIds.map((nodeId) => [nodeId, []]))
  const incomingCount = new Map(nodeIds.map((nodeId) => [nodeId, 0]))
  const dynamicEdges = []
  const edgeKeys = new Set()
  pipelineModelToGraphEdges(model).forEach((edge) => {
    const source = String(edge?.source || '').trim()
    const target = String(edge?.target || '').trim()
    if (!known.has(source)) return
    if (edge?.data?.anchor === true) {
      dynamicEdges.push({ source, anchorName: String(edge?.data?.targetName || '').trim() })
      return
    }
    if (!known.has(target)) return
    const channel = edgeFlow(edge) === 'on_error' ? 'onError' : 'next'
    const key = `${source}\u0000${target}\u0000${channel}`
    if (edgeKeys.has(key)) return
    edgeKeys.add(key)
    outgoing.get(source).push({ target, channel })
    incomingCount.set(target, incomingCount.get(target) + 1)
  })

  const content = Object.fromEntries(nodes.map((node) => [node.nodeId || node.id, node.params || {}]))
  const entry = resolveEntry(content, model?.entry)
  let starts = entry ? [entry] : []
  if (options.fromGraphRoots) {
    const roots = nodeIds.filter((nodeId) => incomingCount.get(nodeId) === 0)
    if (roots.length) starts = roots
  }

  const target = String(targetId || '').trim()
  const limit = Math.max(1, Number(options.limit) || 30)
  const maxExpansions = Math.max(limit, Number(options.maxExpansions) || 5000)
  const search = (startIds) => {
    const paths = []
    let expansions = 0
    let truncated = false
    const visit = (nodeId, path, incomingChannel = 'entry') => {
      if (paths.length >= limit || path.some((item) => item.nodeId === nodeId)) return
      if (expansions >= maxExpansions) {
        truncated = true
        return
      }
      expansions += 1
      const nextPath = [...path, { nodeId, incomingChannel }]
      if (nodeId === target) {
        paths.push(nextPath)
        return
      }
      ;(outgoing.get(nodeId) || []).forEach((edge) => visit(edge.target, nextPath, edge.channel))
    }
    ;[...new Set(startIds)].forEach((nodeId) => visit(nodeId, []))
    return { paths, truncated }
  }

  let result = search(starts)
  if (options.fromGraphRoots && !result.paths.length && entry && !starts.includes(entry)) {
    const fallback = search([entry])
    result = { paths: fallback.paths, truncated: result.truncated || fallback.truncated }
  }

  const anchorTargets = collectAnchorTargets(nodes, known)
  const dynamicEntryNodeIds = new Set()
  const unresolvedAnchorNames = new Set()
  dynamicEdges.forEach((edge) => {
    const targets = anchorTargets.get(edge.anchorName)
    if (!targets?.size) unresolvedAnchorNames.add(edge.anchorName)
    else targets.forEach((nodeId) => dynamicEntryNodeIds.add(nodeId))
  })
  return {
    paths: result.paths,
    truncated: result.truncated,
    hasDynamicReferences: dynamicEdges.length > 0,
    dynamicEntryNodeIds,
    unresolvedAnchorNames
  }
}

/** 从当前入口或所有图根查找到目标节点的有序路径。 */
export const findMaaIncomingPaths = (model, targetId, options = {}) => analyzeMaaIncomingPaths(model, targetId, options).paths

const referenceForEdge = (edge) => {
  const dynamicAnchor = edge?.data?.anchor === true
  const target = String(dynamicAnchor
    ? edge?.data?.targetName || maaAnchorNameFromNodeId(edge?.target)
    : edge?.target || '').trim()
  const source = edge?.data?.reference
  if (plainObject(source)) {
    const reference = deepClone(source)
    if (hasOwn(reference, 'name')) reference.name = target
    else if (hasOwn(reference, 'node')) reference.node = target
    else reference.name = target
    if (hasOwn(edge?.data, 'jumpBack')) reference.jump_back = deepClone(edge.data.jumpBack)
    if (hasOwn(edge?.data, 'anchor')) reference.anchor = deepClone(edge.data.anchor)
    return reference
  }
  if (typeof source === 'string' && getTargetReferenceName(source) === target) {
    const info = getTargetReferenceInfo(source)
    const jumpBack = edge?.data?.jumpBack === true
    const anchor = edge?.data?.anchor === true
    if (info.jumpBack === jumpBack && info.anchor === anchor) return source
  }
  if (hasOwn(edge?.data, 'jumpBack') || hasOwn(edge?.data, 'anchor')) {
    const reference = { name: target }
    if (hasOwn(edge.data, 'jumpBack')) reference.jump_back = deepClone(edge.data.jumpBack)
    if (hasOwn(edge.data, 'anchor')) reference.anchor = deepClone(edge.data.anchor)
    return reference
  }
  return target
}

/**
 * 将图 edge 无损写回模型。函数返回副本，不修改传入模型；同序号 edge 按输入顺序稳定排序。
 */
export const applyGraphEdges = (model, edges = []) => {
  const result = deepClone(model || {})
  const nodes = Array.isArray(result.nodes) ? result.nodes : []
  const groups = new Map()
  ;(Array.isArray(edges) ? edges : []).forEach((edge, inputOrder) => {
    const source = String(edge?.source || '').trim()
    const target = String(edge?.target || '').trim()
    if (!source || !target) return
    const flow = edgeFlow(edge)
    const key = `${source}\u0000${flow}`
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key).push({ edge, inputOrder })
  })

  nodes.forEach((node) => {
    const source = String(node?.nodeId || node?.id || '').trim()
    ;[
      ['next', 'next'],
      ['onError', 'on_error']
    ].forEach(([modelFlow, graphFlow]) => {
      const current = getPipelineNodeReferences(node, modelFlow)
      const items = groups.get(`${source}\u0000${graphFlow}`) || []
      items.sort((left, right) => {
        const leftOrder = finiteNumber(left.edge?.data?.order, left.inputOrder)
        const rightOrder = finiteNumber(right.edge?.data?.order, right.inputOrder)
        return leftOrder - rightOrder || left.inputOrder - right.inputOrder
      })
      const references = items.map(({ edge }) => referenceForEdge(edge))
      const shape = references.length === 0
        ? (current.shape === 'array' ? 'array' : 'missing')
        : (current.shape === 'scalar' && references.length === 1 ? 'scalar' : 'array')
      setPipelineNodeReferences(node, modelFlow, references, { shape })
    })
  })
  result.dirty = true
  return result
}

const fallbackPosition = (index) => ({ x: (index % 4) * 280, y: Math.floor(index / 4) * 160 })

/** 生成不依赖具体图组件的 nodes/edges/viewport 数据。 */
export const pipelineModelToGraph = (model, metadata = {}) => {
  const layout = migrateMaaLayoutMetadata(metadata, { entry: model?.entry })
  const nodes = (Array.isArray(model?.nodes) ? model.nodes : []).map((node, index) => {
    const id = String(node?.nodeId || node?.id || '').trim()
    return {
      id,
      position: deepClone(layout.nodes[id] || fallbackPosition(index)),
      data: {
        label: String(node?.label || id),
        kind: String(node?.kind || 'custom')
      }
    }
  })
  return {
    entry: String(model?.entry || ''),
    viewport: deepClone(layout.viewport),
    nodes,
    edges: pipelineModelToGraphEdges(model)
  }
}

/** 从图视图生成严格的布局 schema v2，不持久化节点业务数据。 */
export const graphToMaaLayoutMetadata = (graph = {}, context = {}) => {
  const positions = {}
  ;(Array.isArray(graph?.nodes) ? graph.nodes : []).forEach((node) => {
    const id = String(node?.id || '').trim()
    const position = normalizeNodePositions({ [id]: node?.position })[id]
    if (id && position) positions[id] = position
  })
  return migrateMaaLayoutMetadata({
    schemaVersion: MAA_LAYOUT_SCHEMA_VERSION,
    file: context.file,
    entry: context.entry || graph?.entry,
    viewport: graph?.viewport,
    nodes: positions,
    updatedAt: context.updatedAt
  })
}

export const graphEdgesToPipelineModel = applyGraphEdges

const flattenedNodeParams = (node) => {
  const params = plainObject(node?.params) ? node.params : {}
  const recognitionParam = plainObject(params.recognition?.param) ? params.recognition.param : {}
  const actionParam = plainObject(params.action?.param) ? params.action.param : {}
  return { ...params, ...recognitionParam, ...actionParam }
}

const defaultWindowNodeKind = (node) => {
  const explicit = String(node?.kind || '').trim()
  if (explicit === 'acquire-window' || explicit === 'switch-window') return explicit
  const params = plainObject(node?.params) ? node.params : {}
  const flat = flattenedNodeParams(node)
  const action = typeof params.action === 'string' ? params.action : params.action?.type
  if (action !== 'Custom') return explicit || 'custom'
  if (flat.custom_action === 'ABGIStartProcess') return 'launch-program'
  if (flat.custom_action === 'ABGIAcquireWindow') return 'acquire-window'
  if (flat.custom_action === 'ABGISwitchWindow') return 'switch-window'
  return explicit || 'custom'
}

/** 与后端运行要求保持一致，判断节点执行前是否必须已有 Controller。 */
export const maaNodeRequiresController = (node) => {
  const params = plainObject(node?.params) ? node.params : {}
  const flat = flattenedNodeParams(node)
  const recognition = String(node?.recognition || params.recognition?.type || params.recognition || 'DirectHit').trim()
  const action = String(node?.action || params.action?.type || params.action || 'DoNothing').trim()
  if (recognition !== 'DirectHit') return true
  if (action === 'DoNothing' || action === 'StopTask') return false
  if (action !== 'Custom') return true
  return !['ABGIStartProcess', 'ABGIAcquireWindow', 'ABGISwitchWindow'].includes(String(flat.custom_action || '').trim())
}

// 判断切换窗口节点是否保存了扫描得到的直接窗口选择器。
const hasDirectWindowSelector = (node) => {
  const flat = flattenedNodeParams(node)
  const custom = plainObject(flat.custom_action_param) ? flat.custom_action_param : {}
  const selector = plainObject(custom.selector) ? custom.selector : {}
  return Boolean(
    String(custom.windowHandle || custom.window_handle || '').trim() ||
    Number(custom.windowPID || custom.windowPid || custom.window_pid) ||
    String(selector.handle || selector.windowHandle || '').trim() ||
    Number(selector.pid || selector.windowPID || selector.windowPid) ||
    String(selector.title || selector.windowName || selector.window_name || '').trim() ||
    String(selector.class || selector.className || selector.class_name || '').trim() ||
    String(selector.process || selector.processName || selector.process_name || '').trim()
  )
}

// 与后端保持一致，为省略别名的直接选择器生成稳定的窗口别名。
const windowAliasForNode = (node) => {
  const flat = flattenedNodeParams(node)
  const custom = plainObject(flat.custom_action_param) ? flat.custom_action_param : {}
  const alias = String(custom.alias || '').trim()
  if (alias) return alias
  const selector = plainObject(custom.selector) ? custom.selector : {}
  const seed = String(custom.windowHandle || custom.window_handle || selector.handle || selector.windowHandle || custom.windowPID || selector.pid || '').trim()
  if (!seed) return 'main'
  return `window_${seed.replace(/[ .\/\\]/g, '_')}`
}

/** 判断有序成功路径能否在目标节点执行前建立所需的动态窗口上下文。 */
export const maaPathProvidesWindowContext = (model, path, targetId) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const acquired = new Set()
  let current = ''
  for (const item of path || []) {
    const node = nodes.find((candidate) => String(candidate?.nodeId || candidate?.id || '').trim() === item.nodeId)
    if (!node) continue
    const kind = defaultWindowNodeKind(node)
    if (item.nodeId === targetId) {
      if (kind === 'switch-window') return hasDirectWindowSelector(node) || acquired.has(windowAliasForNode(node))
      return !maaNodeRequiresController(node) || Boolean(current)
    }
    if (kind === 'acquire-window') {
      current = windowAliasForNode(node)
      acquired.add(current)
    } else if (kind === 'switch-window') {
      const alias = windowAliasForNode(node)
      if (!hasDirectWindowSelector(node) && !acquired.has(alias)) return false
      current = alias
      if (hasDirectWindowSelector(node)) acquired.add(alias)
    }
  }
  return false
}

/** 提取单步测试必须串行执行的启动、获取、切换窗口和目标节点。 */
export const maaStepTestDependencyIds = (model, path, targetId) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const nodeMap = new Map(nodes.map((node) => [String(node?.nodeId || node?.id || '').trim(), node]))
  const pathIds = (path || []).map((item) => item.nodeId).filter((nodeId) => {
    const kind = defaultWindowNodeKind(nodeMap.get(nodeId))
    return ['launch-program', 'acquire-window', 'switch-window'].includes(kind) || nodeId === targetId
  })
  const result = []
  pathIds.forEach((nodeId) => {
    const node = nodeMap.get(nodeId)
    if (defaultWindowNodeKind(node) === 'acquire-window') {
      const flat = flattenedNodeParams(node)
      const custom = plainObject(flat.custom_action_param) ? flat.custom_action_param : {}
      const selector = plainObject(custom.selector) ? custom.selector : {}
      const launchStepId = String(selector.launchStepId || selector.launch_step_id || custom.launchStepId || custom.launch_step_id || '').trim()
      if (defaultWindowNodeKind(nodeMap.get(launchStepId)) === 'launch-program' && !result.includes(launchStepId)) result.push(launchStepId)
    }
    if (!result.includes(nodeId)) result.push(nodeId)
  })
  return result
}

/** 为单步测试选择可复现窗口上下文的成功路径，并返回不能安全规划的原因。 */
export const planMaaStepTestPaths = (model, targetId) => {
  const successful = (analysis) => analysis.paths.filter((path) => path.every((item) => item.incomingChannel !== 'onError'))
  const currentAnalysis = analyzeMaaIncomingPaths(model, targetId)
  const currentPaths = successful(currentAnalysis)
  let rootAnalysis = null
  let paths = currentPaths.filter((path) => maaPathProvidesWindowContext(model, path, targetId))

  if (!paths.length) {
    rootAnalysis = analyzeMaaIncomingPaths(model, targetId, { fromGraphRoots: true })
    const rootPaths = successful(rootAnalysis).filter((path) => !rootAnalysis.dynamicEntryNodeIds.has(path[0]?.nodeId))
    const readyRootPaths = rootPaths.filter((path) => maaPathProvidesWindowContext(model, path, targetId))
    if (readyRootPaths.length) paths = readyRootPaths
    else if (currentPaths.length) paths = currentPaths
    else if (!rootAnalysis.hasDynamicReferences) paths = rootPaths
  }

  const observedPaths = [...currentAnalysis.paths, ...(rootAnalysis?.paths || [])]
  if (observedPaths.length && !observedPaths.some((path) => path.every((item) => item.incomingChannel !== 'onError'))) {
    return { paths: [], code: 'failure-only' }
  }
  if (!paths.length && rootAnalysis?.hasDynamicReferences) return { paths: [], code: 'dynamic-anchor' }
  if (!paths.length && (currentAnalysis.truncated || rootAnalysis?.truncated)) return { paths: [], code: 'path-limit' }
  if (!paths.length) return { paths: [], code: 'unreachable' }
  return { paths, code: '' }
}

/**
 * 分析每个节点执行前的窗口上下文。获取/切换仅在成功出口更新别名，失败出口沿用动作前上下文。
 */
export const analyzeMaaWindowContexts = (model, edges = pipelineModelToGraphEdges(model), options = {}) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const nodeMap = new Map(nodes.map((node) => [String(node?.nodeId || node?.id || '').trim(), node]))
  const content = Object.fromEntries(nodes.map((node) => [node.nodeId || node.id, node.params || {}]))
  const entry = resolveEntry(content, model?.entry)
  const inferKind = typeof options.inferKind === 'function' ? options.inferKind : defaultWindowNodeKind
  const outgoing = new Map(nodes.map((node) => [String(node?.nodeId || node?.id || '').trim(), []]))
  const incomingCount = new Map(nodes.map((node) => [String(node?.nodeId || node?.id || '').trim(), 0]))

  ;(Array.isArray(edges) ? edges : []).forEach((edge) => {
    const source = String(edge?.source || '').trim()
    const target = String(edge?.target || '').trim()
    if (!outgoing.has(source) || !nodeMap.has(target)) return
    outgoing.get(source).push({ target, flow: edgeFlow(edge) })
    incomingCount.set(target, incomingCount.get(target) + 1)
  })

  const states = new Map(nodes.map((node) => [String(node?.nodeId || node?.id || '').trim(), new Map()]))
  const queue = []
  const stateKey = (state) => `${state.current}|${[...state.acquired].sort().join(',')}`
  const enqueue = (nodeId, state) => {
    const target = states.get(nodeId)
    if (!target) return
    const key = stateKey(state)
    if (target.has(key)) return
    const snapshot = { current: state.current, acquired: new Set(state.acquired) }
    target.set(key, snapshot)
    queue.push({ nodeId, state: snapshot })
  }

  let starts = entry && nodeMap.has(entry) ? [entry] : []
  if (options.fromGraphRoots) {
    const roots = [...nodeMap.keys()].filter((nodeId) => incomingCount.get(nodeId) === 0)
    if (roots.length) starts = roots
  }
  starts.forEach((nodeId) => enqueue(nodeId, { current: '', acquired: new Set() }))
  const unavailableSwitches = new Map()
  while (queue.length) {
    const { nodeId, state } = queue.shift()
    const node = nodeMap.get(nodeId)
    const kind = inferKind(node)
    const flat = flattenedNodeParams(node)
    const alias = windowAliasForNode(node)
    let successState = state
    let successAvailable = true
    if (kind === 'acquire-window') {
      successState = { current: alias, acquired: new Set([...state.acquired, alias]) }
    } else if (kind === 'switch-window') {
      const directSelector = hasDirectWindowSelector(node)
      successAvailable = directSelector || state.acquired.has(alias)
      if (successAvailable) {
        const acquired = new Set(state.acquired)
        if (directSelector) acquired.add(alias)
        successState = { current: alias, acquired }
      }
      else unavailableSwitches.set(nodeId, alias)
    }
    ;(outgoing.get(nodeId) || []).forEach((edge) => {
      if (edge.flow === 'on_error') enqueue(edge.target, state)
      else if (successAvailable) enqueue(edge.target, successState)
    })
  }

  const contexts = new Map()
  const reachable = new Set()
  const conflicts = []
  nodes.forEach((node) => {
    const nodeId = String(node?.nodeId || node?.id || '').trim()
    const kind = inferKind(node)
    const flat = flattenedNodeParams(node)
    const nodeStates = states.get(nodeId)
    const before = new Set([...nodeStates.values()].map((state) => state.current))
    if (nodeStates.size) reachable.add(nodeId)
    const alias = windowAliasForNode(node)
    const visible = nodeStates.size && (kind === 'acquire-window' || kind === 'switch-window') ? new Set([alias]) : before
    contexts.set(nodeId, visible)
    if (unavailableSwitches.has(nodeId) && !hasDirectWindowSelector(node)) {
      conflicts.push({
        path: `nodes.${nodeId}.custom_action_param.alias`,
        stepId: nodeId,
        code: 'window-alias-not-acquired',
        level: 'error',
        message: `窗口别名“${unavailableSwitches.get(nodeId)}”尚未在所有到达路径中获取，请先加入“获取窗口”节点`
      })
    }
    if (['acquire-window', 'switch-window', 'launch-program'].includes(kind) || before.size <= 1) return
    const names = [...before].map((item) => item || '未绑定')
    conflicts.push({
      path: `nodes.${nodeId}.window`,
      stepId: nodeId,
      code: 'ambiguous-window-context',
      level: 'error',
      message: `步骤存在多个窗口来源（${names.join('、')}），请在前面显式加入“切换窗口”节点`
    })
  })

  return { entry, contexts, conflicts, reachable }
}
