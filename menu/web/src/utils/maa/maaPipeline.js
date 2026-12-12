/**
 * Maa Pipeline 的前端数据模型和序列化工具。
 *
 * 这个模块只处理数据，不依赖 Vue 或页面组件，便于快速向导和高级编辑器共用。
 */

export const ENTRY_KEYS = ['Startup', 'Start', 'Entry', 'Main']
export const ABGI_FOCUSED_CLICK_ACTION = 'ABGIFocusedClick'

const clone = (value) => {
  if (value === undefined) return undefined
  return JSON.parse(JSON.stringify(value))
}

export const deepClone = clone

const TARGET_FLOW_CONFIG = {
  next: { modelKey: 'next', rawKey: 'next', refsKey: 'nextRefs', shapeKey: 'nextShape' },
  onError: { modelKey: 'onError', rawKey: 'on_error', refsKey: 'onErrorRefs', shapeKey: 'onErrorShape' }
}

const hasOwn = (value, key) => Object.prototype.hasOwnProperty.call(value || {}, key)

const parseTargetReferenceText = (value) => {
  let name = String(value || '').trim()
  let jumpBack = false
  let anchor = false
  while (name) {
    const match = name.match(/^\[\s*(JumpBack|Anchor)\s*\]/i)
    if (!match) break
    if (match[1].toLowerCase() === 'jumpback') jumpBack = true
    else anchor = true
    name = name.slice(match[0].length).trim()
  }
  return { name, jumpBack, anchor }
}

/** 读取 Maa 跳转项的节点名和属性，兼容对象及 `[JumpBack]`、`[Anchor]` 前缀。 */
export const getTargetReferenceInfo = (value) => {
  if (typeof value === 'string') return parseTargetReferenceText(value)
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    const parsed = parseTargetReferenceText(value.name || value.node)
    return {
      name: parsed.name,
      jumpBack: parsed.jumpBack || value.jump_back === true,
      anchor: parsed.anchor || value.anchor === true
    }
  }
  return { name: '', jumpBack: false, anchor: false }
}

/** 读取 Maa 跳转项指向的节点，兼容字符串、name 对象和 node 对象。 */
export const getTargetReferenceName = (value) => getTargetReferenceInfo(value).name

/** 将跳转字段转换为有序引用列表，列表项本身不做扁平化。 */
export const normalizeTargetReferences = (value) => {
  if (value === undefined || value === null) return []
  return (Array.isArray(value) ? value : [value]).map((item) => clone(item))
}

const targetReferenceShape = (value) => {
  if (value === undefined || value === null) return 'missing'
  return Array.isArray(value) ? 'array' : 'scalar'
}

const targetReferencesToValue = (references, shape = 'array') => {
  const items = normalizeTargetReferences(references)
  if (!items.length) return shape === 'array' ? [] : undefined
  if (shape === 'scalar' && items.length === 1) return items[0]
  return items
}

const sameStringList = (left, right) => left.length === right.length && left.every((item, index) => item === right[index])

/**
 * 根据编辑后的目标名称重排引用；同名旧引用会连同 jump_back、anchor 和未知字段一起复用。
 */
const reconcileTargetReferences = (references, targetNames) => {
  const buckets = new Map()
  normalizeTargetReferences(references).forEach((reference) => {
    const name = getTargetReferenceName(reference)
    if (!name) return
    if (!buckets.has(name)) buckets.set(name, [])
    buckets.get(name).push(reference)
  })
  return targetNames.map((name) => {
    const candidates = buckets.get(name)
    return candidates?.length ? clone(candidates.shift()) : name
  })
}

const targetFlowConfig = (flow) => TARGET_FLOW_CONFIG[flow === 'on_error' ? 'onError' : flow] || TARGET_FLOW_CONFIG.next

/** 获取节点某条流向的无损引用及原始标量/数组形状。 */
export const getPipelineNodeReferences = (node, flow = 'next') => {
  const config = targetFlowConfig(flow)
  let references
  let shape = node?.[config.shapeKey]
  if (Array.isArray(node?.[config.refsKey])) {
    references = clone(node[config.refsKey])
  } else if (hasOwn(node?.params, config.rawKey)) {
    references = normalizeTargetReferences(node.params[config.rawKey])
    shape ||= targetReferenceShape(node.params[config.rawKey])
  } else if (hasOwn(node?.unknown, config.rawKey)) {
    references = normalizeTargetReferences(node.unknown[config.rawKey])
    shape ||= targetReferenceShape(node.unknown[config.rawKey])
  } else {
    references = normalizeTargetReferences(node?.[config.modelKey])
    shape ||= targetReferenceShape(node?.[config.modelKey])
  }

  const referenceNames = normalizeTargets(references)
  const desiredNames = hasOwn(node, config.modelKey) ? normalizeTargets(node[config.modelKey]) : referenceNames
  if (!sameStringList(desiredNames, referenceNames)) {
    references = reconcileTargetReferences(references, desiredNames)
  }
  return { references, shape: shape || 'missing' }
}

/** 同步写入展示名称、原始引用和 params/unknown，供图编辑和引用修复共同使用。 */
export const setPipelineNodeReferences = (node, flow, value, options = {}) => {
  if (!node || typeof node !== 'object') return node
  const config = targetFlowConfig(flow)
  const references = normalizeTargetReferences(value)
  const shape = options.shape || targetReferenceShape(value)
  const serialized = targetReferencesToValue(references, shape)
  node[config.modelKey] = normalizeTargets(references)
  node[config.refsKey] = clone(references)
  node[config.shapeKey] = shape === 'array'
    ? 'array'
    : references.length && shape === 'scalar'
      ? 'scalar'
      : 'missing'

  ;['params', 'unknown'].forEach((key) => {
    if (!node[key] || typeof node[key] !== 'object' || Array.isArray(node[key])) return
    if (serialized === undefined) delete node[key][config.rawKey]
    else node[key][config.rawKey] = clone(serialized)
  })
  return node
}

export const normalizeTargets = (value) => {
  if (!value) return []
  const values = Array.isArray(value) ? value : [value]
  return values.map(getTargetReferenceName).filter(Boolean)
}

/** 统一 OCR 候选文字格式，兼容旧 Pipeline 的单字符串写法。 */
export const normalizeOcrExpected = (value) => {
  const values = Array.isArray(value) ? value : [value]
  const seen = new Set()
  return values.map((item) => String(item ?? '').trim()).filter((item) => {
    if (!item || seen.has(item)) return false
    seen.add(item)
    return true
  })
}

const readType = (value, fallback = '') => {
  if (typeof value === 'string' && value.trim()) return value.trim()
  if (value && typeof value === 'object') return String(value.type || value.name || fallback)
  return fallback
}

export const detectPipelineVersion = (content) => {
  const nodes = content && typeof content === 'object' ? content : {}
  for (const node of Object.values(nodes)) {
    if (node && (node.recognition && typeof node.recognition === 'object' || node.action && typeof node.action === 'object')) return 2
  }
  return 1
}

/** 统一入口优先级，避免页面和运行时各自选择不同入口。 */
export const resolveEntry = (content, requestedEntry = '') => {
  const nodes = content && typeof content === 'object' ? content : {}
  const names = Object.keys(nodes)
  const requested = String(requestedEntry || '').trim()
  if (requested && nodes[requested]) return requested
  for (const key of ENTRY_KEYS) {
    if (nodes[key]) return key
  }
  return names[0] || ''
}

/** 按快速向导保存的项目元数据恢复节点展示顺序和入口，未记录的新节点追加到末尾。 */
export const restorePipelineProjectMetadata = (content, metadata = {}) => {
  const source = content && typeof content === 'object' && !Array.isArray(content) ? content : {}
  const ordered = {}
  const added = new Set()
  const steps = Array.isArray(metadata?.steps) ? metadata.steps : []

  steps.forEach((step) => {
    const nodeId = String(step?.nodeId || '').trim()
    if (!nodeId || added.has(nodeId) || !Object.prototype.hasOwnProperty.call(source, nodeId)) return
    ordered[nodeId] = source[nodeId]
    added.add(nodeId)
  })
  Object.entries(source).forEach(([nodeId, node]) => {
    if (added.has(nodeId)) return
    ordered[nodeId] = node
    added.add(nodeId)
  })

  return {
    content: ordered,
    entry: resolveEntry(ordered, metadata?.entry)
  }
}

/** 将项目元数据中的编辑信息恢复到模型，不把这些字段写入 Maa 原生 Pipeline。 */
export const applyPipelineProjectMetadata = (model, metadata = {}) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const steps = Array.isArray(metadata?.steps) ? metadata.steps : []
  const nodeMap = new Map(nodes.map((node) => [String(node?.nodeId || node?.id || '').trim(), node]))
  const stepMap = new Map()
  const ordered = []
  const added = new Set()

  steps.forEach((step) => {
    const nodeId = String(step?.nodeId || '').trim()
    if (!nodeId || stepMap.has(nodeId)) return
    stepMap.set(nodeId, step)
    const node = nodeMap.get(nodeId)
    if (!node || added.has(nodeId)) return
    ordered.push(node)
    added.add(nodeId)
  })
  nodes.forEach((node) => {
    const nodeId = String(node?.nodeId || node?.id || '').trim()
    if (!nodeId || added.has(nodeId)) return
    ordered.push(node)
    added.add(nodeId)
  })

  ordered.forEach((node) => {
    const nodeId = String(node?.nodeId || node?.id || '').trim()
    const step = stepMap.get(nodeId)
    if (!step) return
    const label = String(step.label || '').trim()
    const kind = String(step.kind || '').trim()
    const id = String(step.id || '').trim()
    if (label) {
      node.label = label
      node.presentationExplicit = { ...(node.presentationExplicit || {}), label: true }
    }
    if (kind) {
      node.kind = kind
      node.presentationExplicit = { ...(node.presentationExplicit || {}), kind: true }
    }
    if (id) node.id = id
  })

  model.nodes = ordered
  const entry = String(metadata?.entry || '').trim()
  if (entry && nodeMap.has(entry)) model.entry = entry
  return model
}

const unwrapPipeline = (input) => {
  if (!input || typeof input !== 'object' || Array.isArray(input)) return { content: {}, extra: {} }
  if (input.content && typeof input.content === 'object' && !Array.isArray(input.content)) {
    const extra = { ...input }
    delete extra.content
    return { content: clone(input.content), extra }
  }
  return { content: clone(input), extra: {} }
}

const readNodePresentation = (source, name) => {
  const attach = source?.attach && typeof source.attach === 'object' && !Array.isArray(source.attach) ? source.attach : {}
  const abgi = attach.abgi && typeof attach.abgi === 'object' && !Array.isArray(attach.abgi) ? attach.abgi : {}
  const label = String(abgi.label || source?.label || '').trim()
  const kind = String(abgi.kind || source?.kind || '').trim()
  return {
    label: label || name,
    kind: kind || inferPipelinePresentationKind(source),
    labelExplicit: Boolean(label),
    kindExplicit: Boolean(kind)
  }
}

const inferPipelinePresentationKind = (source = {}) => {
  const recognition = readType(source.recognition, 'DirectHit')
  const action = readType(source.action, 'DoNothing')
  const actionParam = source.action && typeof source.action === 'object' && !Array.isArray(source.action)
    ? source.action.param
    : source
  const flat = actionParam && typeof actionParam === 'object' && !Array.isArray(actionParam)
    ? { ...source, ...actionParam }
    : source
  const customAction = String(flat.custom_action || '').trim()
  if (customAction === 'ABGIStartProcess') return 'launch-program'
  if (customAction === 'ABGIAcquireWindow') return 'acquire-window'
  if (customAction === 'ABGISwitchWindow') return 'switch-window'
  if (customAction === ABGI_FOCUSED_CLICK_ACTION || (action === 'Click' && Array.isArray(flat.target))) return 'coordinate-click'
  if (action === 'StartApp') return 'launch-app'
  if (action === 'StopApp') return 'stop-app'
  if (recognition === 'OCR' && action === 'Click') return 'text-click'
  if (recognition === 'TemplateMatch' && action === 'Click') return 'image-click'
  if (action === 'InputText') return 'input-text'
  if (action === 'ClickKey') return 'key'
  if (Number(flat.repeat) > 1) return 'loop'
  if (action === 'DoNothing' && Number(flat.post_delay) > 0) return 'wait'
  return 'custom'
}

const pipelinePresentationLabels = {
  'launch-program': '启动 Windows 程序',
  'acquire-window': '获取窗口',
  'switch-window': '切换窗口',
  'launch-app': '启动 ADB 应用',
  'stop-app': '关闭 ADB 应用',
  'text-click': '识别文字并点击',
  'image-click': '识别图片并点击',
  'coordinate-click': '点击固定坐标',
  'input-text': '输入文本',
  key: '按键',
  wait: '等待',
  loop: '重复执行',
  custom: '自定义节点'
}

const presentationLabelForKind = (kind, fallback) => pipelinePresentationLabels[kind] || fallback


// Maa 会先把 Custom Action 的 target 和 target_offset 解析到 arg.Box，嵌套参数只保留点击按键等扩展值。
const normalizeFocusedClickActionParam = (source = {}) => {
  const result = { ...source }
  const custom = result.custom_action_param && typeof result.custom_action_param === 'object' && !Array.isArray(result.custom_action_param)
    ? clone(result.custom_action_param)
    : {}
  if (!hasOwn(result, 'target') && hasOwn(custom, 'target')) result.target = clone(custom.target)
  if (!hasOwn(result, 'target_offset') && hasOwn(custom, 'target_offset')) result.target_offset = clone(custom.target_offset)
  const contact = Number.isInteger(result.contact) ? result.contact : custom.contact
  if (Number.isInteger(contact)) custom.contact = contact
  else delete custom.contact
  delete custom.target
  delete custom.target_offset
  delete result.contact
  result.custom_action_param = custom
  return result
}

/** 将旧版固定坐标 Click 节点升级为点击前强制聚焦的兼容动作。 */
const migrateCoordinateClickAction = (source, recognition, action, presentation) => {
  const actionParam = source?.action && typeof source.action === 'object' && !Array.isArray(source.action)
    ? source.action.param
    : null
  const flatAction = actionParam && typeof actionParam === 'object' ? actionParam : source
  const target = flatAction?.target
  const isFocusedClick = action === 'Custom' && flatAction?.custom_action === ABGI_FOCUSED_CLICK_ACTION
  const isCoordinateClick = presentation.kind === 'coordinate-click' ||
    isFocusedClick ||
    (recognition === 'DirectHit' && action === 'Click' && target !== undefined)
  if (!isCoordinateClick) return { source, action, presentation }

  const nextPresentation = { ...presentation, kind: 'coordinate-click' }
  if (action !== 'Click' && !isFocusedClick) return { source, action, presentation: nextPresentation }

  const migrated = clone(source)
  if (migrated.action && typeof migrated.action === 'object' && !Array.isArray(migrated.action)) {
    const param = migrated.action.param || {}
    migrated.action = {
      ...migrated.action,
      type: 'Custom',
      param: normalizeFocusedClickActionParam({
        ...param,
        custom_action: ABGI_FOCUSED_CLICK_ACTION
      })
    }
  } else {
    Object.assign(migrated, normalizeFocusedClickActionParam({
      ...migrated,
      action: 'Custom',
      custom_action: ABGI_FOCUSED_CLICK_ACTION
    }))
    delete migrated.contact
  }
  return { source: migrated, action: 'Custom', presentation: nextPresentation }
}

const nodeFlatActionParam = (node) => {
  const params = node?.params || {}
  return params.action && typeof params.action === 'object' && !Array.isArray(params.action)
    ? (params.action.param || {})
    : params
}

/** 旧流程若只有一条“启动程序 -> 获取窗口”成功边，自动补齐进程关联。 */
const inferAcquireWindowLaunchSteps = (nodes) => {
  const launches = new Set(nodes.filter((node) => {
    const actionParam = nodeFlatActionParam(node)
    return actionParam.custom_action === 'ABGIStartProcess'
  }).map((node) => node.nodeId))

  nodes.forEach((node) => {
    const actionParam = nodeFlatActionParam(node)
    if (actionParam.custom_action !== 'ABGIAcquireWindow') return
    const custom = actionParam.custom_action_param
    const selector = custom && typeof custom === 'object' && custom.selector && typeof custom.selector === 'object'
      ? custom.selector
      : null
    if (!selector || String(selector.source || '').trim().toLowerCase() !== 'launchstep' || String(selector.launchStepId || selector.launch_step_id || '').trim()) return
    const predecessors = nodes.filter((candidate) => {
      if (!launches.has(candidate.nodeId)) return false
      return normalizeTargetReferences(candidate.params?.next).some((reference) => getTargetReferenceName(reference) === node.nodeId)
    })
    if (predecessors.length === 1) selector.launchStepId = predecessors[0].nodeId
  })
}

/** 将后端数据转换为稳定的编辑模型，同时保留顶层和节点未知字段。 */
export const deserializePipeline = (input, options = {}) => {
  const { content, extra } = unwrapPipeline(input)
  const format = options.version || options.format || detectPipelineVersion(content)
  const requestedEntry = options.entry || input?.entry || input?.Entry
  const nodes = Object.entries(content).map(([name, raw]) => {
    let source = raw && typeof raw === 'object' ? clone(raw) : {}
    const recognition = readType(source.recognition, 'DirectHit')
    let action = readType(source.action, 'DoNothing')
    const presentation = readNodePresentation(source, name)
    let migratedPresentation = presentation
    ;({ source, action, presentation: migratedPresentation } = migrateCoordinateClickAction(source, recognition, action, presentation))
    const nodeKind = migratedPresentation.kind || inferPipelinePresentationKind(source)
    const nodeLabel = migratedPresentation.labelExplicit
      ? migratedPresentation.label
      : presentationLabelForKind(nodeKind, migratedPresentation.label || name)
    return {
      id: name,
      nodeId: name,
      label: nodeLabel,
      kind: nodeKind,
      recognition,
      action,
      next: normalizeTargets(source.next),
      onError: normalizeTargets(source.on_error),
      nextRefs: normalizeTargetReferences(source.next),
      nextShape: targetReferenceShape(source.next),
      onErrorRefs: normalizeTargetReferences(source.on_error),
      onErrorShape: targetReferenceShape(source.on_error),
      params: clone(source),
      unknown: clone(source),
      presentationExplicit: { label: migratedPresentation.labelExplicit, kind: migratedPresentation.kindExplicit }
    }
  })
  inferAcquireWindowLaunchSteps(nodes)
  return {
    version: Number(format) === 2 ? 2 : 1,
    format: Number(format) === 2 ? 2 : 1,
    entry: resolveEntry(content, requestedEntry),
    nodes,
    content,
    extra,
    dirty: false
  }
}

// 这些别名用于快速向导，保持业务层不需要记住“序列化/反序列化”术语。
export const normalizePipeline = deserializePipeline
export const getPipelineEntry = resolveEntry

/** 根据稳定节点 ID 获取用户设置的步骤名称，找不到时回退到节点 ID。 */
export const getPipelineNodeLabel = (model, nodeId, metadata = {}) => {
  const id = String(nodeId || '').trim()
  if (!id) return ''
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const node = nodes.find((item) => String(item?.nodeId || item?.id || '').trim() === id)
  const nodeLabel = String(node?.label || '').trim()
  if (nodeLabel && nodeLabel !== id) return nodeLabel
  const steps = Array.isArray(metadata?.steps) ? metadata.steps : []
  const step = steps.find((item) => String(item?.nodeId || '').trim() === id)
  const metadataLabel = String(step?.label || '').trim()
  return metadataLabel || nodeLabel || id
}

const applyNodeType = (node, key, type, version, previous) => {
  if (previous && typeof previous === 'object' && !Array.isArray(previous)) {
    const structured = previous && typeof previous === 'object' ? clone(previous) : {}
    structured.type = type
    if (Object.prototype.hasOwnProperty.call(previous, 'param')) {
      structured.param = previous.param && typeof previous.param === 'object' && !Array.isArray(previous.param)
        ? clone(previous.param)
        : previous.param
    }
    node[key] = structured
  } else if (typeof previous === 'string') {
    // 混合格式 Pipeline 按节点保留原始字符串形状，不能因其他节点是 v2 就整体升级。
    node[key] = type
  } else if (version === 2) {
    node[key] = { type, param: {} }
  } else {
    node[key] = type
  }
}

const V2_RECOGNITION_PARAM_KEYS = ['expected', 'template', 'threshold', 'roi', 'model']
const V2_ACTION_PARAM_KEYS = ['target', 'target_offset', 'contact', 'input_text', 'key', 'package', 'custom_action', 'custom_action_param']

// 快速步骤最初按 v1 扁平字段创建；保存 v2 时把动作和识别参数归入对应 param。
const moveV2Params = (source, key, paramKeys) => {
  const section = source[key]
  if (!section || typeof section !== 'object' || !section.param || typeof section.param !== 'object') return
  paramKeys.forEach((paramKey) => {
    if (Object.prototype.hasOwnProperty.call(source, paramKey)) {
      // 编辑器把业务字段暂存在节点顶层；保存 v2 时必须覆盖旧 param，否则界面修改会被旧值吞掉。
      section.param[paramKey] = source[paramKey]
      delete source[paramKey]
    }
  })
}

const writeNodePresentation = (source, node, nodeId) => {
  const existingAttach = source.attach && typeof source.attach === 'object' && !Array.isArray(source.attach)
    ? clone(source.attach)
    : null
  const existingAbgi = existingAttach?.abgi && typeof existingAttach.abgi === 'object' && !Array.isArray(existingAttach.abgi)
    ? clone(existingAttach.abgi)
    : null
  const hasNodeLabel = hasOwn(node, 'label')
  const hasNodeKind = hasOwn(node, 'kind')
  const hasLegacyLabel = hasOwn(source, 'label')
  const hasLegacyKind = hasOwn(source, 'kind')
  const label = String(hasNodeLabel ? node.label : source.label || '').trim()
  const kind = String(hasNodeKind ? node.kind : source.kind || '').trim()
  const shouldWriteLabel = Boolean(node?.presentationExplicit?.label) || hasLegacyLabel || (hasNodeLabel && (Boolean(existingAbgi && hasOwn(existingAbgi, 'label')) || Boolean(label && label !== nodeId)))
  const shouldWriteKind = Boolean(node?.presentationExplicit?.kind) || hasLegacyKind || (hasNodeKind && (Boolean(existingAbgi && hasOwn(existingAbgi, 'kind')) || Boolean(kind && kind !== 'custom')))

  delete source.label
  delete source.kind
  if (!shouldWriteLabel && !shouldWriteKind) return

  const attach = existingAttach || {}
  const abgi = existingAbgi || {}
  if (shouldWriteLabel) abgi.label = label || nodeId
  if (shouldWriteKind) abgi.kind = kind || 'custom'
  attach.abgi = abgi
  source.attach = attach
}

const nodeToRaw = (node, version) => {
  let source = clone(node?.params || node?.unknown || {}) || {}
  const nodeId = String(node?.nodeId || node?.id || '').trim()
  const nextState = getPipelineNodeReferences(node, 'next')
  const onErrorState = getPipelineNodeReferences(node, 'onError')
  delete source.id
  delete source.nodeId
  delete source.recognition
  delete source.action
  delete source.next
  delete source.onError
  delete source.on_error
  delete source.nextRefs
  delete source.nextShape
  delete source.onErrorRefs
  delete source.onErrorShape
  delete source.presentationExplicit
  writeNodePresentation(source, node, nodeId)
  const recognitionSource = node?.params?.recognition || node?.unknown?.recognition
  const actionSource = node?.params?.action || node?.unknown?.action
  if (node?.recognition) applyNodeType(source, 'recognition', node.recognition, version, recognitionSource)
  if (node?.action) applyNodeType(source, 'action', node.action, version, actionSource)
  if (version === 2) {
    moveV2Params(source, 'recognition', V2_RECOGNITION_PARAM_KEYS)
    moveV2Params(source, 'action', V2_ACTION_PARAM_KEYS)
  }
  const serializedActionParam = source.action && typeof source.action === 'object' && !Array.isArray(source.action)
    ? source.action.param
    : source
  if (serializedActionParam?.custom_action === ABGI_FOCUSED_CLICK_ACTION) {
    const normalized = normalizeFocusedClickActionParam(serializedActionParam)
    if (source.action && typeof source.action === 'object' && !Array.isArray(source.action)) source.action.param = normalized
    else source = normalized
  }
  const next = targetReferencesToValue(nextState.references, nextState.shape)
  const onError = targetReferencesToValue(onErrorState.references, onErrorState.shape)
  if (next !== undefined) source.next = next
  if (onError !== undefined) source.on_error = onError
  return source
}

/** 将编辑模型写回 Maa 原生 Pipeline；未改动的未知字段来自 params 原样保留。 */
export const serializePipeline = (model, options = {}) => {
  const source = model || {}
  const version = Number(options.version || source.version || source.format) === 2 ? 2 : 1
  const content = {}
  const nodes = Array.isArray(source.nodes)
    ? source.nodes
    : deserializePipeline({ content: source.content || {} }, { version }).nodes
  nodes.forEach((node) => {
    const name = String(node.nodeId || node.id || '').trim()
    if (name) content[name] = nodeToRaw(node, version)
  })
  const result = { ...(clone(source.extra) || {}) }
  result.content = content
  result.entry = resolveEntry(content, source.entry)
  if (options.wrapper === false) return content
  return result
}

const slugify = (value) => String(value || '步骤').trim().toLowerCase()
  .replace(/[^\w\u4e00-\u9fa5]+/g, '_').replace(/^_+|_+$/g, '') || 'step'

const uniqueName = (base, content) => {
  const names = new Set(Object.keys(content || {}))
  if (!names.has(base)) return base
  let index = 2
  while (names.has(`${base}_${index}`)) index += 1
  return `${base}_${index}`
}

/** 将多行参数保留为独立 argv 项，参数内部空格不会被拆分。 */
const normalizeProgramArguments = (value) => {
  if (Array.isArray(value)) return value.map((item) => String(item)).filter((item) => item.trim())
  return String(value || '').split(/\r?\n/).filter((item) => item.trim())
}

/** 创建无需理解 Pipeline 字段的快速步骤。 */
export const createQuickStep = (kind, values = {}) => {
  const definitions = {
    'launch-app': ['启动应用', 'DirectHit', 'StartApp'],
    'launch-program': ['启动 Windows 程序', 'DirectHit', 'Custom'],
    'stop-app': ['关闭应用', 'DirectHit', 'StopApp'],
    'text-click': ['识别文字并点击', 'OCR', 'Click'],
    'image-click': ['识别图片并点击', 'TemplateMatch', 'Click'],
    'coordinate-click': ['点击固定坐标', 'DirectHit', 'Custom'],
    'input-text': ['输入文本', 'DirectHit', 'InputText'],
    key: ['按键', 'DirectHit', 'ClickKey'],
    wait: ['等待', 'DirectHit', 'DoNothing'],
    loop: ['重复执行', 'DirectHit', 'DoNothing']
  }
  const [defaultLabel, recognition, action] = definitions[kind] || ['自定义步骤', 'DirectHit', 'DoNothing']
  // 先保留未知扩展字段，再覆盖快速模式管理的字段，避免编辑步骤时旧值反向覆盖新值。
  const ocrModel = String(values.model ?? values.ocrModel ?? '').trim()
  const ocrExpected = normalizeOcrExpected(values.expected)
  const nextRefs = normalizeTargetReferences(values.next)
  const onErrorRefs = normalizeTargetReferences(values.onError ?? values.on_error)
  const node = {
    ...(values.node ? clone(values.node) : {}),
    recognition,
    action,
    ...(kind === 'launch-app' || kind === 'stop-app' ? { package: values.package || '' } : {}),
    // Windows 程序启动使用后端约定的自定义动作，字段保持在 Pipeline 顶层以便 v1/v2 共用。
    ...(kind === 'launch-program' ? {
      custom_action: 'ABGIStartProcess',
      custom_action_param: {
        executable: values.executable ?? values.exePath ?? values.exe_path ?? '',
        arguments: normalizeProgramArguments(values.arguments ?? values.programArguments),
        workingDirectory: values.workingDirectory ?? values.working_directory ?? '',
        wait: values.wait ?? values.waitForStart ?? values.wait_for_start ?? false,
        startDelay: values.startDelay ?? values.post_delay ?? 1500,
        waitTimeoutMs: values.waitTimeoutMs ?? values.wait_timeout_ms ?? 600000
      }
    } : {}),
    ...(kind === 'text-click' ? { expected: ocrExpected, ...(ocrModel ? { model: ocrModel } : {}), threshold: values.threshold ?? 0.3 } : {}),
    ...(kind === 'image-click' ? { template: values.template || '', threshold: values.threshold ?? 0.7 } : {}),
    ...(kind === 'coordinate-click' ? {
      target: values.target || [0, 0],
      custom_action: ABGI_FOCUSED_CLICK_ACTION,
      custom_action_param: {}
    } : {}),
    ...(kind === 'input-text' ? { input_text: values.inputText ?? values.input_text ?? '' } : {}),
    ...(kind === 'key' ? { key: values.key ?? 13 } : {}),
    ...(kind === 'wait' ? { post_delay: values.duration ?? 1000 } : {}),
    ...(kind === 'loop' ? { repeat: values.repeat ?? 2, repeat_delay: values.repeatDelay ?? 500 } : {})
  }
  return {
    id: values.id || '',
    nodeId: values.nodeId || values.id || '',
    label: values.label || defaultLabel,
    kind,
    recognition,
    action,
    next: normalizeTargets(nextRefs),
    onError: normalizeTargets(onErrorRefs),
    nextRefs,
    nextShape: targetReferenceShape(values.next),
    onErrorRefs,
    onErrorShape: targetReferenceShape(values.onError ?? values.on_error),
    params: node,
    unknown: clone(node)
  }
}

export const createQuickNode = createQuickStep

/** 将快速步骤加入 Pipeline，并自动把前一步串到当前步骤。 */
export const appendQuickStep = (model, stepInput, options = {}) => {
  const target = model || deserializePipeline({})
  if (!Array.isArray(target.nodes)) target.nodes = []
  const rawStep = typeof stepInput === 'string'
    ? createQuickStep(stepInput)
    : (stepInput?.kind && !stepInput?.recognition && !stepInput?.action
        ? createQuickStep(stepInput.kind, stepInput)
        : clone(stepInput))
  const base = slugify(rawStep.nodeId || rawStep.id || rawStep.label || rawStep.kind)
  const content = Object.fromEntries(target.nodes.map((item) => [item.nodeId || item.id, item.params || {}]))
  const nodeId = uniqueName(base, content)
  rawStep.id = rawStep.id || `step-${target.nodes.length + 1}`
  rawStep.nodeId = nodeId
  const rawNext = getPipelineNodeReferences(rawStep, 'next')
  const rawOnError = getPipelineNodeReferences(rawStep, 'onError')
  setPipelineNodeReferences(rawStep, 'next', rawNext.references, { shape: rawNext.shape })
  setPipelineNodeReferences(rawStep, 'onError', rawOnError.references, { shape: rawOnError.shape })
  if (target.nodes.length && options.connect !== false) {
    const previous = target.nodes[target.nodes.length - 1]
    if (!normalizeTargets(previous.next).length) setPipelineNodeReferences(previous, 'next', [nodeId], { shape: 'array' })
  }
  target.nodes.push(rawStep)
  target.entry = resolveEntry(Object.fromEntries(target.nodes.map((item) => [item.nodeId, item.params || {}])), target.entry || options.entry)
  if (!target.entry) target.entry = nodeId
  target.dirty = true
  return rawStep
}

export const pipelineToQuickSteps = (input, options = {}) => deserializePipeline(input, options).nodes

export const quickStepsToPipeline = (steps, options = {}) => {
  const nodes = (steps || []).map((step) => {
    const normalized = step?.kind && !step?.recognition && !step?.action
      ? createQuickStep(step.kind, step)
      : clone(step)
    return { ...normalized, next: normalizeTargets(normalized.next) }
  })
  if (options.connect !== false) {
    nodes.forEach((node, index) => {
      if (index < nodes.length - 1 && !node.next.length) node.next = [nodes[index + 1].nodeId || nodes[index + 1].id]
    })
  }
  return serializePipeline({ version: options.version || 1, entry: options.entry, nodes, extra: options.extra }, options)
}

/** 快速向导保存接口需要直接传 Pipeline 节点对象，而不是带 content 包装的响应对象。 */
export const serializeQuickSteps = (steps, options = {}) => quickStepsToPipeline(steps, { ...options, wrapper: false })

const renameTargetReference = (reference, oldName, newName) => {
  if (typeof reference === 'string') return reference.trim() === oldName ? newName : reference
  if (!reference || typeof reference !== 'object' || Array.isArray(reference)) return clone(reference)
  const result = clone(reference)
  if (typeof result.name === 'string' && result.name.trim() === oldName) result.name = newName
  if (typeof result.node === 'string' && result.node.trim() === oldName) result.node = newName
  return result
}

const renameNodeFlowReferences = (node, flow, oldName, newName) => {
  const state = getPipelineNodeReferences(node, flow)
  const references = state.references.map((reference) => renameTargetReference(reference, oldName, newName))
  setPipelineNodeReferences(node, flow, references, { shape: state.shape })
}

const runtimeReferenceSections = (raw) => {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return []
  const sections = [raw]
  if (raw.action && typeof raw.action === 'object' && !Array.isArray(raw.action) && raw.action.param && typeof raw.action.param === 'object' && !Array.isArray(raw.action.param)) {
    sections.push(raw.action.param)
  }
  return sections
}

/** 修复动作参数中指向技术节点 ID 的引用，不触碰第三方扩展里的同名普通字段。 */
const updateRuntimeNodeReferences = (node, oldName, newName = '') => {
  ;['params', 'unknown'].forEach((sourceKey) => {
    const raw = node?.[sourceKey]
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return
    const action = readType(raw.action, node.action || '')
    runtimeReferenceSections(raw).forEach((section) => {
      if (action === 'Click' && typeof section.target === 'string' && section.target.trim() === oldName) {
        if (newName) section.target = newName
        else delete section.target
      }
      if (String(section.custom_action || '').trim() !== 'ABGIAcquireWindow') return
      const custom = section.custom_action_param
      if (!custom || typeof custom !== 'object' || Array.isArray(custom)) return
      ;[custom, custom.selector].forEach((selector) => {
        if (!selector || typeof selector !== 'object' || Array.isArray(selector)) return
        ;['launchStepId', 'launch_step_id'].forEach((key) => {
          if (typeof selector[key] !== 'string' || selector[key].trim() !== oldName) return
          if (newName) selector[key] = newName
          else delete selector[key]
        })
      })
    })
  })
}

/** 重命名节点并同步所有流向引用。 */
export const renamePipelineNode = (model, oldName, newName) => {
  const nextName = String(newName || '').trim()
  if (!nextName || !model?.nodes?.length) return false
  if (model.nodes.some((node) => node.nodeId === nextName && node.nodeId !== oldName)) return false
  const node = model.nodes.find((item) => item.nodeId === oldName)
  if (!node) return false
  node.nodeId = nextName
  node.id = nextName
  if (String(node.label || '') === oldName) node.label = nextName
  model.nodes.forEach((item) => {
    renameNodeFlowReferences(item, 'next', oldName, nextName)
    renameNodeFlowReferences(item, 'onError', oldName, nextName)
    updateRuntimeNodeReferences(item, oldName, nextName)
  })
  if (model.entry === oldName) model.entry = nextName
  model.dirty = true
  return true
}

/** 删除节点并移除失效引用；删除入口后自动选择新的入口。 */
export const removePipelineNode = (model, nodeName) => {
  if (!model?.nodes?.length) return false
  const before = model.nodes.length
  model.nodes = model.nodes.filter((node) => node.nodeId !== nodeName)
  if (before === model.nodes.length) return false
  model.nodes.forEach((item) => {
    ;['next', 'onError'].forEach((flow) => {
      const state = getPipelineNodeReferences(item, flow)
      const references = state.references.filter((reference) => getTargetReferenceName(reference) !== nodeName)
      setPipelineNodeReferences(item, flow, references, { shape: state.shape })
    })
    updateRuntimeNodeReferences(item, nodeName)
  })
  const content = Object.fromEntries(model.nodes.map((item) => [item.nodeId, item.params || {}]))
  model.entry = resolveEntry(content, model.entry === nodeName ? '' : model.entry)
  model.dirty = true
  return true
}

/** 快速模式只对顺序链执行拖拽，避免静默破坏分支、跳转或循环。 */
export const isQuickPipelineOrderSortable = (model) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  return nodes.every((node, index) => {
    const state = getPipelineNodeReferences(node, 'next')
    if (state.references.some((reference) => typeof reference !== 'string')) return false
    const targets = normalizeTargets(state.references)
    if (targets.length > 1) return false
    const nextNode = nodes[index + 1]
    if (!nextNode) return targets.length === 0
    if (!targets.length) return true
    return targets[0] === String(nextNode.nodeId || nextNode.id || '').trim()
  })
}

/** 调整快速步骤顺序，并同步入口和相邻步骤的 next 引用。 */
export const reorderPipelineNode = (model, fromIndex, toIndex) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const from = Number(fromIndex)
  const to = Number(toIndex)
  if (!Number.isInteger(from) || !Number.isInteger(to) || from === to || from < 0 || to < 0 || from >= nodes.length || to >= nodes.length) {
    return false
  }
  if (!isQuickPipelineOrderSortable(model)) return false

  const [moved] = nodes.splice(from, 1)
  nodes.splice(to, 0, moved)
  nodes.forEach((node, index) => {
    const nextNode = nodes[index + 1]
    const nextName = nextNode ? String(nextNode.nodeId || nextNode.id || '').trim() : ''
    const targets = nextName ? [nextName] : []
    setPipelineNodeReferences(node, 'next', targets, { shape: 'array' })
  })
  model.entry = String(nodes[0]?.nodeId || nodes[0]?.id || '').trim()
  model.dirty = true
  return true
}
