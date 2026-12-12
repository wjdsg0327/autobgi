import { computed, nextTick, reactive, ref, watch } from 'vue'
import dagre from '@dagrejs/dagre'
import { message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'
import {
  ABGI_FOCUSED_CLICK_ACTION,
  applyPipelineProjectMetadata,
  appendQuickStep,
  createQuickStep,
  deepClone,
  deserializePipeline,
  getPipelineNodeReferences,
  normalizeOcrExpected,
  removePipelineNode,
  renamePipelineNode,
  resolveEntry,
  serializePipeline,
  setPipelineNodeReferences
} from '@/utils/maa/maaPipeline.js'
import { validatePipeline as validatePipelineClient } from '@/utils/maa/maaPipelineValidator.js'
import { getMaaPipelineRunRequirements } from '@/utils/maa/maaCronConfig.mjs'
import {
  analyzeMaaIncomingPaths,
  analyzeMaaWindowContexts,
  applyGraphEdges,
  graphToMaaLayoutMetadata,
  maaNodeRequiresController,
  maaStepTestDependencyIds,
  migrateMaaLayoutMetadata,
  planMaaStepTestPaths,
  pipelineModelToGraph
} from '@/utils/maa/maaGraphAdapter.js'
import {
  analyzeSimpleMaaPipeline,
  buildSimpleMaaStepTest,
  createSimpleMaaApplication,
  createSimpleMaaStep,
  rebuildSimpleMaaPipeline,
  uniqueSimpleMaaId
} from '@/utils/maa/maaSimplePipeline.js'
import { useMaaRuntime } from './useMaaRuntime.js'

const clone = (value) => deepClone(value)
const text = (value) => String(value ?? '').trim()
const isObject = (value) => value && typeof value === 'object' && !Array.isArray(value)
const V2_RECOGNITION_PARAM_KEYS = new Set(['expected', 'template', 'threshold', 'roi', 'model'])
const V2_ACTION_PARAM_KEYS = new Set(['target', 'target_offset', 'contact', 'input_text', 'key', 'package', 'custom_action', 'custom_action_param'])
const responseList = (response, key) => {
  const data = response?.data ?? response ?? []
  if (Array.isArray(data)) return data
  return Array.isArray(data?.[key]) ? data[key] : []
}

const normalizePipelineFileName = (value, fallback = 'visual_pipeline.json') => {
  let result = text(value) || fallback
  if (/[\\/]/.test(result) || result === '.' || result === '..') return ''
  if (!result.toLowerCase().endsWith('.json')) result += '.json'
  return result
}

const NODE_ID_PREFIX = {
  'launch-program': 'launch_program',
  'acquire-window': 'acquire_window',
  'switch-window': 'switch_window',
  'launch-app': 'launch_app',
  'stop-app': 'stop_app',
  'text-click': 'text_click',
  'image-click': 'image_click',
  'coordinate-click': 'click_point',
  'input-text': 'input_text',
  key: 'press_key',
  wait: 'wait',
  loop: 'loop',
  custom: 'custom_step'
}

export const MAA_NODE_KINDS = [
  { kind: 'launch-program', label: '启动 Windows 程序', description: '运行 exe 或 com 程序', group: '程序与窗口', tone: 'window' },
  { kind: 'acquire-window', label: '获取窗口', description: '查找窗口并绑定为当前目标', group: '程序与窗口', tone: 'window' },
  { kind: 'switch-window', label: '切换窗口', description: '切换到已获取的窗口别名', group: '程序与窗口', tone: 'window' },
  { kind: 'launch-app', label: '启动 ADB 应用', description: '按包名启动移动应用', group: '程序与窗口', tone: 'window' },
  { kind: 'stop-app', label: '关闭 ADB 应用', description: '按包名关闭移动应用', group: '程序与窗口', tone: 'window' },
  { kind: 'text-click', label: '识别文字并点击', description: '支持多个候选文字和 ROI', group: '识别', tone: 'recognition' },
  { kind: 'image-click', label: '识别图片并点击', description: '匹配图片资源后点击', group: '识别', tone: 'recognition' },
  { kind: 'coordinate-click', label: '点击坐标', description: '在窗口截图中点选位置', group: '鼠标键盘', tone: 'input' },
  { kind: 'input-text', label: '输入文本', description: '向当前窗口输入内容', group: '鼠标键盘', tone: 'input' },
  { kind: 'key', label: '按键', description: '发送键盘按键', group: '鼠标键盘', tone: 'input' },
  { kind: 'wait', label: '等待', description: '暂停指定时间后继续', group: '流程控制', tone: 'flow' },
  { kind: 'loop', label: '循环', description: '按次数重复执行', group: '流程控制', tone: 'flow' },
  { kind: 'custom', label: 'Maa 自定义节点', description: '配置完整识别与动作参数', group: '高级扩展', tone: 'advanced' }
]

const kindDefinition = (kind) => MAA_NODE_KINDS.find((item) => item.kind === kind) || MAA_NODE_KINDS.at(-1)

const flattenParams = (params = {}) => ({
  ...params,
  ...(isObject(params.recognition?.param) ? params.recognition.param : {}),
  ...(isObject(params.action?.param) ? params.action.param : {})
})

export const inferMaaNodeKind = (node) => {
  const explicit = text(node?.kind)
  if (explicit && explicit !== 'custom') return explicit
  const params = node?.params || {}
  const flat = flattenParams(params)
  const recognition = text(node?.recognition || params.recognition?.type || params.recognition)
  const action = text(node?.action || params.action?.type || params.action)
  if (action === 'Custom' && flat.custom_action === 'ABGIStartProcess') return 'launch-program'
  if (action === 'Custom' && flat.custom_action === 'ABGIAcquireWindow') return 'acquire-window'
  if (action === 'Custom' && flat.custom_action === 'ABGISwitchWindow') return 'switch-window'
  if (action === 'Custom' && flat.custom_action === ABGI_FOCUSED_CLICK_ACTION) return 'coordinate-click'
  if (action === 'StartApp') return 'launch-app'
  if (action === 'StopApp') return 'stop-app'
  if (recognition === 'OCR' && action === 'Click') return 'text-click'
  if (recognition === 'TemplateMatch' && action === 'Click') return 'image-click'
  if (action === 'InputText') return 'input-text'
  if (action === 'ClickKey') return 'key'
  if (action === 'Click' && Array.isArray(flat.target)) return 'coordinate-click'
  if (Number(flat.repeat) > 1) return 'loop'
  if (action === 'DoNothing' && Number(flat.post_delay) > 0) return 'wait'
  return 'custom'
}

const defaultWindowParam = (kind) => kind === 'acquire-window'
  ? {
      alias: 'window_auto',
      selector: { source: 'foreground', launchStepId: '', processName: '', windowName: '', className: '' },
      includeChildProcesses: true,
      startIfMissing: true,
      timeoutMs: 30000,
      pollIntervalMs: 500,
      stabilityMs: 1000,
      restore: true
    }
  : { alias: 'main', restore: true, activate: true }

const createWorkbenchNode = (kind, values = {}) => {
  if (kind !== 'acquire-window' && kind !== 'switch-window' && kind !== 'custom') {
    const node = createQuickStep(kind, values)
    node.kind = kind
    return node
  }
  const definition = kindDefinition(kind)
  const actionName = kind === 'acquire-window' ? 'ABGIAcquireWindow' : kind === 'switch-window' ? 'ABGISwitchWindow' : ''
  const params = {
    recognition: 'DirectHit',
    action: actionName ? 'Custom' : 'DoNothing',
    ...(actionName ? { custom_action: actionName, custom_action_param: defaultWindowParam(kind) } : {})
  }
  return {
    id: '',
    nodeId: '',
    label: values.label || definition.label,
    kind,
    recognition: 'DirectHit',
    action: actionName ? 'Custom' : 'DoNothing',
    next: [],
    onError: [],
    nextRefs: [],
    nextShape: 'missing',
    onErrorRefs: [],
    onErrorShape: 'missing',
    params,
    unknown: clone(params)
  }
}

const uniqueNodeId = (model, requested, reserved = []) => {
  const names = new Set([
    ...(model.nodes || []).map((node) => text(node.nodeId)),
    ...(reserved || []).map((name) => text(name))
  ])
  const base = text(requested).replace(/[^a-zA-Z0-9_\-]/g, '_').replace(/^_+|_+$/g, '') || 'step'
  if (!names.has(base)) return base
  let index = 2
  while (names.has(`${base}_${index}`)) index += 1
  return `${base}_${index}`
}

const setByPath = (target, path, value) => {
  const keys = String(path || '').split('.').filter(Boolean)
  if (!keys.length) return
  let cursor = target
  keys.slice(0, -1).forEach((key) => {
    if (!isObject(cursor[key])) cursor[key] = {}
    cursor = cursor[key]
  })
  const key = keys.at(-1)
  if (value === undefined) delete cursor[key]
  else cursor[key] = clone(value)
}

const writeNodePresentationParam = (node, key, value) => {
  if (!isObject(node.params)) node.params = {}
  if (!isObject(node.params.attach)) node.params.attach = {}
  if (!isObject(node.params.attach.abgi)) node.params.attach.abgi = {}
  node.params.attach.abgi[key] = value
  node.presentationExplicit = { ...(node.presentationExplicit || {}), [key]: true }
}

const writeNodeTypeParam = (node, key, value) => {
  if (!isObject(node.params)) node.params = {}
  const current = node.params?.[key]
  if (isObject(current)) current.type = value
  else node.params[key] = value
}

const editableParamPath = (node, path) => {
  const root = String(path || '').split('.')[0]
  if (isObject(node?.params?.recognition) && V2_RECOGNITION_PARAM_KEYS.has(root)) return `recognition.param.${path}`
  if (isObject(node?.params?.action) && V2_ACTION_PARAM_KEYS.has(root)) return `action.param.${path}`
  return path
}

/** Maa 单一流程工作台状态。Pipeline 业务字段和画布布局分别持久化。 */
export const useMaaWorkbench = () => {
  const model = reactive(deserializePipeline({}))
  const graphNodes = ref([])
  const graphEdges = ref([])
  const viewport = reactive({ x: 0, y: 0, zoom: 1 })
  const metadata = ref(migrateMaaLayoutMetadata({}))
  const file = ref('visual_pipeline.json')
  const pipelineFiles = ref([])
  const selectedNodeIds = ref([])
  const loading = reactive({ initial: true, file: false, save: false, validate: false, resources: false })
  const validation = reactive({ valid: true, errors: [], missingImages: [], missingModels: [] })
  const images = ref([])
  const models = ref([])
  const globalNodeIds = ref(new Set())
  const history = ref([])
  const future = ref([])
  const layoutDirty = ref(false)
  const copiedNodes = ref([])
  let draftTimer = null
  let draftGeneration = 0
  let draftWrite = Promise.resolve()
  let restoring = false

  const selectedNode = computed(() => model.nodes.find((node) => node.nodeId === selectedNodeIds.value[0]) || null)
  // 简易模式始终从当前原生模型实时推导，避免维护第二份可执行数据。
  const simpleState = computed(() => analyzeSimpleMaaPipeline(model))
  const dirty = computed(() => Boolean(model.dirty || layoutDirty.value))
  const canUndo = computed(() => history.value.length > 0)
  const canRedo = computed(() => future.value.length > 0)
  const nodeOptions = computed(() => model.nodes.map((node) => ({
    label: node.label || node.nodeId,
    value: node.nodeId,
    kind: inferMaaNodeKind(node)
  })))
  const entry = computed({
    get: () => model.entry,
    set: (value) => {
      if (value === model.entry) return
      remember()
      model.entry = value
      markDirty()
      const dependency = analyzeMaaIncomingPaths(model, value, { fromGraphRoots: true })
      const dependencyPaths = dependency.paths.filter((path) =>
        path.every((item) => item.incomingChannel !== 'onError') &&
        !dependency.dynamicEntryNodeIds.has(path[0]?.nodeId)
      )
      const skipsWindowSetup = dependencyPaths.some((path) => path.slice(0, -1).some((item) => {
        const node = model.nodes.find((candidate) => candidate.nodeId === item.nodeId)
        return ['acquire-window', 'switch-window'].includes(inferMaaNodeKind(node))
      }))
      if (skipsWindowSetup) message.warning('该入口会跳过上游获取窗口步骤；运行整条流程时请把入口设为窗口获取链之前的节点')
    }
  })

  const getNodeLabel = (nodeId) => model.nodes.find((node) => node.nodeId === nodeId)?.label || nodeId
  const runtime = useMaaRuntime({ getNodeLabel })

  const windowContexts = computed(() => {
    return analyzeMaaWindowContexts(model, graphEdges.value, { inferKind: inferMaaNodeKind })
  })
  const rootWindowContexts = computed(() => {
    return analyzeMaaWindowContexts(model, graphEdges.value, { inferKind: inferMaaNodeKind, fromGraphRoots: true })
  })

  const runRequirements = computed(() => {
    const content = serializePipeline(model, { wrapper: false })
    return getMaaPipelineRunRequirements(content, model.entry)
  })
  const externalTargetRequired = computed(() => runRequirements.value.targetMode === 'external')

  const enrichGraphNodes = (nodes) => nodes.map((graphNode) => {
    const node = model.nodes.find((item) => item.nodeId === graphNode.id)
    const kind = inferMaaNodeKind(node)
    const contexts = windowContexts.value.contexts.get(graphNode.id) || new Set()
    const aliases = [...contexts]
    const rootAliases = [...(rootWindowContexts.value.contexts.get(graphNode.id) || [])]
    const reachable = windowContexts.value.reachable?.has(graphNode.id) === true
    const requiresController = maaNodeRequiresController(node)
    const issues = validation.errors.filter((item) => item.stepId === graphNode.id)
    const isCurrent = runtime.run.currentNode === graphNode.id && runtime.running.value
    const completed = runtime.run.completedNodes.includes(graphNode.id)
    return {
      ...graphNode,
      type: graphNode.data?.virtual ? 'maaAnchor' : 'maaFlow',
      data: {
        ...graphNode.data,
        label: node?.label || graphNode.id,
        kind,
        kindLabel: kindDefinition(kind).label,
        tone: kindDefinition(kind).tone,
        windowAlias: reachable && contexts.size === 1 ? (aliases[0] || '') : reachable && contexts.size > 1 ? '多个窗口' : '',
        windowHint: !reachable
          ? '当前入口不可达'
          : aliases.some(Boolean)
            ? ''
            : requiresController
              ? (rootAliases.some(Boolean) ? '入口前未获取窗口' : '使用外部目标')
              : '无需窗口',
        issueCount: issues.length,
        issueLevel: issues.some((item) => item.level === 'error') ? 'error' : issues.length ? 'warning' : '',
        runStatus: isCurrent ? 'running' : runtime.run.status === 'failed' && runtime.run.currentNode === graphNode.id ? 'failed' : completed ? 'success' : ''
      }
    }
  })

  const withVirtualAnchors = (nodes, edges) => {
    const known = new Set(nodes.map((node) => node.id))
    const virtual = []
    edges.forEach((edge, index) => {
      if (known.has(edge.target) || !edge.data?.anchor) return
      known.add(edge.target)
      virtual.push({
        id: edge.target,
        type: 'maaAnchor',
        position: { x: 620, y: index * 96 },
        selectable: false,
        draggable: false,
        connectable: false,
        data: { label: edge.data?.targetName || edge.target, kind: 'anchor', virtual: true }
      })
    })
    return [...nodes, ...virtual]
  }

  const decorateEdges = (edges) => edges.map((edge) => {
    const error = edge.data?.flow === 'on_error'
    const jumpBack = Boolean(edge.data?.jumpBack)
    const color = jumpBack ? '#0f766e' : error ? '#dc2626' : '#2563eb'
    return {
      ...edge,
      type: 'smoothstep',
      label: jumpBack
        ? `回跳 ${Number(edge.data?.order || 0) + 1}`
        : error ? `失败 ${Number(edge.data?.order || 0) + 1}` : `${Number(edge.data?.order || 0) + 1}`,
      labelStyle: { fill: color, fontWeight: 700, fontSize: 11 },
      labelBgStyle: { fill: '#ffffff', fillOpacity: 0.94 },
      style: { stroke: color, strokeWidth: 2, strokeDasharray: !jumpBack && error ? '7 5' : undefined },
      markerEnd: { type: 'arrowclosed', color }
    }
  })

  const syncGraphFromModel = ({ preservePositions = true } = {}) => {
    const positions = new Map(preservePositions ? graphNodes.value.filter((node) => !node.data?.virtual).map((node) => [node.id, clone(node.position)]) : [])
    const graph = pipelineModelToGraph(model, metadata.value)
    graph.nodes.forEach((node) => {
      if (positions.has(node.id)) node.position = positions.get(node.id)
    })
    graphEdges.value = decorateEdges(graph.edges)
    graphNodes.value = enrichGraphNodes(withVirtualAnchors(graph.nodes, graphEdges.value))
    Object.assign(viewport, graph.viewport || { x: 0, y: 0, zoom: 1 })
  }

  const refreshNodeDecorations = () => {
    graphNodes.value = enrichGraphNodes(graphNodes.value)
    graphEdges.value = decorateEdges(graphEdges.value)
  }

  watch(
    [() => runtime.run.currentNode, () => runtime.run.status, () => runtime.run.loading, () => runtime.run.completedNodes.join('|')],
    refreshNodeDecorations,
    { flush: 'sync' }
  )

  const snapshot = () => ({
    model: clone(model),
    positions: Object.fromEntries(graphNodes.value.filter((node) => !node.data?.virtual).map((node) => [node.id, clone(node.position)])),
    viewport: clone(viewport),
    selected: clone(selectedNodeIds.value),
    layoutDirty: layoutDirty.value
  })

  const remember = () => {
    if (restoring) return
    history.value.push(snapshot())
    if (history.value.length > 50) history.value.shift()
    future.value = []
  }

  // 保存后旧快照都与磁盘基线不同；恢复这些快照时必须重新进入未保存状态。
  const rebaseUndoHistory = () => {
    const markUnsaved = (value) => ({
      ...value,
      model: { ...clone(value.model), dirty: true },
      layoutDirty: true
    })
    history.value = history.value.map(markUnsaved)
    future.value = future.value.map(markUnsaved)
  }

  const restoreSnapshot = (value) => {
    restoring = true
    Object.keys(model).forEach((key) => delete model[key])
    Object.assign(model, clone(value.model))
    metadata.value = migrateMaaLayoutMetadata({
      file: file.value,
      entry: model.entry,
      viewport: value.viewport,
      nodes: value.positions
    })
    selectedNodeIds.value = clone(value.selected || [])
    layoutDirty.value = Boolean(value.layoutDirty)
    syncGraphFromModel({ preservePositions: false })
    restoring = false
  }

  const undo = () => {
    if (!history.value.length || runtime.running.value) return
    future.value.push(snapshot())
    restoreSnapshot(history.value.pop())
    scheduleDraft()
  }

  const redo = () => {
    if (!future.value.length || runtime.running.value) return
    history.value.push(snapshot())
    restoreSnapshot(future.value.pop())
    scheduleDraft()
  }

  const markDirty = ({ layout = false } = {}) => {
    if (layout) layoutDirty.value = true
    else model.dirty = true
    scheduleDraft()
    refreshNodeDecorations()
  }

  const createDefaultSkeleton = () => {
    // 新建流程默认从空的简易步骤开始，应用与操作由用户逐步添加。
    Object.keys(model).forEach((key) => delete model[key])
    Object.assign(model, deserializePipeline({}))
    selectedNodeIds.value = []
    metadata.value = migrateMaaLayoutMetadata({ file: file.value, entry: '' })
    syncGraphFromModel({ preservePositions: false })
    model.dirty = true
    layoutDirty.value = false
  }

  const autoLayout = ({ rememberChange = true, markChange = true } = {}) => {
    if (!graphNodes.value.length || runtime.running.value) return
    if (rememberChange) remember()
    const layoutGraph = new dagre.graphlib.Graph()
    layoutGraph.setDefaultEdgeLabel(() => ({}))
    layoutGraph.setGraph({ rankdir: 'TB', ranksep: 58, nodesep: 38, marginx: 32, marginy: 32 })
    graphNodes.value.forEach((node) => layoutGraph.setNode(node.id, { width: node.data?.virtual ? 170 : 228, height: node.data?.virtual ? 56 : 108 }))
    graphEdges.value.forEach((edge) => layoutGraph.setEdge(edge.source, edge.target))
    dagre.layout(layoutGraph)
    graphNodes.value = graphNodes.value.map((node) => {
      const point = layoutGraph.node(node.id)
      const width = node.data?.virtual ? 170 : 228
      const height = node.data?.virtual ? 56 : 108
      return point ? { ...node, position: { x: point.x - width / 2, y: point.y - height / 2 } } : node
    })
    if (markChange) markDirty({ layout: true })
  }

  const addNode = (kind, position = null) => {
    if (runtime.running.value) return null
    remember()
    const node = createWorkbenchNode(kind)
    const nodeId = uniqueNodeId(model, NODE_ID_PREFIX[kind] || kind, [...globalNodeIds.value].filter((id) => !model.nodes.some((item) => item.nodeId === id)))
    if (kind === 'acquire-window') {
      node.params.custom_action_param.alias = `window_${nodeId}`
      node.params.custom_action_param.selector.source = 'foreground'
    }
    node.nodeId = nodeId
    node.id = nodeId
    globalNodeIds.value.add(nodeId)
    appendQuickStep(model, node, { connect: false })
    const fallback = position || { x: 320 + (model.nodes.length % 3) * 38, y: 100 + model.nodes.length * 126 }
    metadata.value.nodes[nodeId] = clone(fallback)
    selectedNodeIds.value = [nodeId]
    syncGraphFromModel({ preservePositions: true })
    const graphNode = graphNodes.value.find((item) => item.id === nodeId)
    if (graphNode) graphNode.position = clone(fallback)
    markDirty()
    return node
  }

  const updateNodeField = (nodeId, path, value) => {
    const node = model.nodes.find((item) => item.nodeId === nodeId)
    if (!node || runtime.running.value) return false
    const paramPath = editableParamPath(node, path)
    const previous = path === 'label' || path === 'kind' || path === 'recognition' || path === 'action'
      ? node[path]
      : paramPath.split('.').reduce((cursor, key) => cursor?.[key], node.params)
    if (JSON.stringify(previous) === JSON.stringify(value)) return false
    remember()
    if (path === 'label' || path === 'kind') {
      node[path] = value
      writeNodePresentationParam(node, path, value)
    } else if (path === 'recognition' || path === 'action') {
      node[path] = value
      writeNodeTypeParam(node, path, value)
    } else {
      setByPath(node.params, paramPath, value)
    }
    markDirty()
    return true
  }

  const replaceNodeParams = (nodeId, params) => {
    const node = model.nodes.find((item) => item.nodeId === nodeId)
    if (!node || !isObject(params) || runtime.running.value) return false
    remember()
    const nextReferences = clone(params.next)
    const onErrorReferences = clone(params.on_error)
    node.params = clone(params)
    node.unknown = clone(params)
    // 完整参数中的候选对象必须同步到边模型，确保 jump_back、anchor 和未知字段真正生效。
    setPipelineNodeReferences(node, 'next', nextReferences)
    setPipelineNodeReferences(node, 'onError', onErrorReferences)
    node.recognition = text(params.recognition?.type || params.recognition) || 'DirectHit'
    node.action = text(params.action?.type || params.action) || 'DoNothing'
    const presentation = isObject(params.attach?.abgi) ? params.attach.abgi : {}
    const legacyLabel = text(params.label)
    const legacyKind = text(params.kind)
    node.label = text(presentation.label) || legacyLabel || node.label || node.nodeId
    node.kind = text(presentation.kind) || legacyKind || node.kind || inferMaaNodeKind({ ...node, kind: 'custom' })
    node.presentationExplicit = {
      label: Boolean(text(presentation.label) || legacyLabel),
      kind: Boolean(text(presentation.kind) || legacyKind)
    }
    syncGraphFromModel({ preservePositions: true })
    markDirty()
    return true
  }

  const renameNode = (oldId, requestedId) => {
    const newId = text(requestedId)
    if (!newId || oldId === newId) return oldId === newId
    if (!/^[A-Za-z_][A-Za-z0-9_-]*$/.test(newId)) {
      message.warning('技术节点 ID 只能使用字母、数字、下划线和短横线，且不能以数字开头')
      return false
    }
    if (model.nodes.some((node) => node.nodeId === newId)) {
      message.warning('技术节点 ID 已存在')
      return false
    }
    if (globalNodeIds.value.has(newId) && !model.nodes.some((node) => node.nodeId === newId)) {
      message.warning('技术节点 ID 已被其它 Pipeline 使用，请换一个名称')
      return false
    }
    remember()
    if (!renamePipelineNode(model, oldId, newId)) return false
    if (metadata.value.nodes[oldId]) {
      metadata.value.nodes[newId] = metadata.value.nodes[oldId]
      delete metadata.value.nodes[oldId]
    }
    selectedNodeIds.value = selectedNodeIds.value.map((id) => id === oldId ? newId : id)
    syncGraphFromModel({ preservePositions: false })
    markDirty()
    return true
  }

  const setNodeFlow = (nodeId, channel, targets) => {
    const node = model.nodes.find((item) => item.nodeId === nodeId)
    if (!node || runtime.running.value) return
    remember()
    const flow = channel === 'on_error' || channel === 'onError' ? 'onError' : 'next'
    const current = getPipelineNodeReferences(node, flow)
    const references = (targets || []).map(clone)
    setPipelineNodeReferences(node, flow, references, { shape: references.length === 1 && current.shape === 'scalar' ? 'scalar' : 'array' })
    syncGraphFromModel({ preservePositions: true })
    markDirty()
  }

  const connectNodes = ({ source, target, sourceHandle }) => {
    if (!source || !target || source === target || runtime.running.value) return
    const channel = sourceHandle === 'on_error' ? 'on_error' : 'next'
    const node = model.nodes.find((item) => item.nodeId === source)
    if (!node) return
    const flow = channel === 'on_error' ? 'onError' : 'next'
    const current = getPipelineNodeReferences(node, flow)
    const names = current.references.map((reference) => typeof reference === 'string' ? reference : text(reference?.name || reference?.node))
    if (names.includes(target)) return
    setNodeFlow(source, channel, [...current.references, target])
    if (channel === 'next' && inferMaaNodeKind(node) === 'launch-program') {
      const targetNode = model.nodes.find((item) => item.nodeId === target)
      const targetActionParam = isObject(targetNode?.params?.action?.param) ? targetNode.params.action.param : targetNode?.params
      const selector = targetActionParam?.custom_action_param?.selector
      if (inferMaaNodeKind(targetNode) === 'acquire-window' && selector && !text(selector.launchStepId || selector.launch_step_id)) {
        // 成功边已经表达了启动依赖，自动写入关联并锁定进程树匹配。
        selector.launchStepId = source
        selector.source = 'launchstep'
        markDirty()
      }
    }
  }

  const removeEdges = (edgeIds) => {
    const ids = new Set(edgeIds || [])
    if (!ids.size || runtime.running.value) return
    remember()
    const remaining = graphEdges.value.filter((edge) => !ids.has(edge.id))
    const next = applyGraphEdges(model, remaining)
    Object.keys(model).forEach((key) => delete model[key])
    Object.assign(model, next)
    syncGraphFromModel({ preservePositions: true })
    markDirty()
  }

  const deleteSelected = () => {
    const ids = selectedNodeIds.value.filter((id) => model.nodes.some((node) => node.nodeId === id))
    if (!ids.length || runtime.running.value) return
    remember()
    ids.forEach((id) => {
      removePipelineNode(model, id)
      delete metadata.value.nodes[id]
    })
    selectedNodeIds.value = model.nodes[0] ? [model.nodes[0].nodeId] : []
    syncGraphFromModel({ preservePositions: true })
    markDirty()
  }

  const copySelected = () => {
    copiedNodes.value = selectedNodeIds.value.map((id) => model.nodes.find((node) => node.nodeId === id)).filter(Boolean).map(clone)
  }

  const pasteCopied = () => {
    if (!copiedNodes.value.length || runtime.running.value) return
    remember()
    const created = []
    copiedNodes.value.forEach((source, index) => {
      const node = clone(source)
      const nodeId = uniqueNodeId(model, `${source.nodeId}_copy`)
      node.id = nodeId
      node.nodeId = nodeId
      node.label = `${source.label || source.nodeId} 副本`
      setPipelineNodeReferences(node, 'next', [], { shape: 'missing' })
      setPipelineNodeReferences(node, 'onError', [], { shape: 'missing' })
      appendQuickStep(model, node, { connect: false })
      const original = graphNodes.value.find((item) => item.id === source.nodeId)?.position || { x: 320, y: 120 }
      metadata.value.nodes[nodeId] = { x: original.x + 36 + index * 18, y: original.y + 36 + index * 18 }
      created.push(nodeId)
    })
    selectedNodeIds.value = created
    syncGraphFromModel({ preservePositions: true })
    markDirty()
  }

  const updateNodePosition = (nodeId, position, { rememberChange = false } = {}) => {
    if (runtime.running.value) return
    if (rememberChange) remember()
    const node = graphNodes.value.find((item) => item.id === nodeId)
    if (node) node.position = clone(position)
    metadata.value.nodes[nodeId] = clone(position)
    markDirty({ layout: true })
  }

  const updateViewport = (value) => {
    Object.assign(viewport, value || {})
    metadata.value.viewport = clone(viewport)
    layoutDirty.value = true
    scheduleDraft()
  }

  const clientValidation = () => {
    const result = validatePipelineClient(model, {
      images: images.value,
      models: models.value,
      requireOcrExpected: true,
      requireOcrModel: true
    })
    result.errors = [...result.errors, ...windowContexts.value.conflicts]
    result.valid = !result.errors.some((item) => item.level === 'error')
    Object.assign(validation, result)
    refreshNodeDecorations()
    return result
  }

  const validate = async ({ remote = true, focus = true } = {}) => {
    loading.validate = true
    const local = clientValidation()
    try {
      if (remote) {
        const content = serializePipeline(model, { wrapper: false })
        const response = await apiMethods.maaValidatePipeline({ file: file.value, entry: model.entry, content })
        const server = response?.data || {}
        if (Array.isArray(server.errors)) {
          const keys = new Set(local.errors.map((item) => `${item.stepId}|${item.path}|${item.code}`))
          server.errors.forEach((item) => {
            const normalized = { level: 'error', ...item }
            const key = `${normalized.stepId}|${normalized.path}|${normalized.code}`
            if (!keys.has(key)) local.errors.push(normalized)
          })
          local.missingImages = [...new Set([...(local.missingImages || []), ...(server.missingImages || [])])]
          local.missingModels = [...new Set([...(local.missingModels || []), ...(server.missingModels || [])])]
          local.valid = server.valid !== false && !local.errors.some((item) => item.level === 'error')
          Object.assign(validation, local)
          refreshNodeDecorations()
        }
      }
    } catch (error) {
      message.warning(error?.message || error?.error || '后端预检不可用，已显示本地检查结果')
    } finally {
      loading.validate = false
    }
    if (focus && validation.errors.length) selectedNodeIds.value = validation.errors[0].stepId ? [validation.errors[0].stepId] : selectedNodeIds.value
    return validation
  }

  const buildMetadata = (pipelineFile = file.value) => graphToMaaLayoutMetadata({
    entry: model.entry,
    viewport,
    nodes: graphNodes.value.filter((node) => !node.data?.virtual)
  }, {
    file: pipelineFile,
    entry: model.entry,
    updatedAt: new Date().toISOString()
  })

  const persistMetadata = async (value = buildMetadata(), pipelineFile = file.value) => {
    try {
      const response = await apiMethods.maaSaveProject({ file: pipelineFile, metadata: value })
      if (file.value === pipelineFile) metadata.value = migrateMaaLayoutMetadata(response?.data || value)
    } catch {
      localStorage.setItem(`maa.flow.metadata.${pipelineFile}`, JSON.stringify(value))
      if (file.value === pipelineFile) metadata.value = value
    }
  }

  const save = async ({ silent = false } = {}) => {
    if (runtime.running.value || loading.save) return false
    let nextFile = text(file.value) || 'visual_pipeline.json'
    if (!nextFile.toLowerCase().endsWith('.json')) nextFile += '.json'
    file.value = nextFile
    const savedFile = nextFile
    loading.save = true
    try {
      await cancelDraftWrite()
      const saveGeneration = draftGeneration
      const content = serializePipeline(model, { wrapper: false })
      const project = buildMetadata(savedFile)
      await apiMethods.maaSavePipeline({ file: savedFile, content })
      await persistMetadata(project, savedFile)
      const savedCurrentState = draftGeneration === saveGeneration && file.value === savedFile
      if (savedCurrentState) {
        try { await apiMethods.maaDeleteDraft(savedFile) } catch {
          // 草稿清理失败不会影响正式保存结果。
        }
        localStorage.removeItem(`maa.flow.draft.layout.${savedFile}`)
        model.dirty = false
        layoutDirty.value = false
        rebaseUndoHistory()
      }
      if (!pipelineFiles.value.includes(savedFile)) pipelineFiles.value.push(savedFile)
      if (!silent) message.success(savedCurrentState ? '流程已保存' : '流程已保存，保存期间的新修改仍待保存')
      return true
    } catch (error) {
      message.error(error?.message || error?.error || '保存 Maa 流程失败')
      return false
    } finally {
      loading.save = false
    }
  }

  const cancelDraftWrite = async () => {
    if (draftTimer) clearTimeout(draftTimer)
    draftTimer = null
    draftGeneration += 1
    try { await draftWrite } catch {
      // 自动草稿失败由正式保存流程兜底。
    }
  }

  const scheduleDraft = () => {
    if (restoring || !file.value || !dirty.value) return
    if (draftTimer) clearTimeout(draftTimer)
    const generation = ++draftGeneration
    const draftFile = file.value
    draftTimer = setTimeout(() => {
      draftTimer = null
      if (generation !== draftGeneration || file.value !== draftFile) return
      const content = serializePipeline(model, { wrapper: false })
      const layout = buildMetadata()
      localStorage.setItem(`maa.flow.draft.layout.${draftFile}`, JSON.stringify(layout))
      draftWrite = draftWrite.catch(() => {}).then(async () => {
        if (generation !== draftGeneration || file.value !== draftFile) return
        try {
          await apiMethods.maaSaveDraft({ file: draftFile, content })
        } catch {
          // 自动草稿失败不阻断编辑，正式保存仍会反馈错误。
        }
      })
    }, 900)
  }

  const loadProjectMetadata = async (pipelineFile) => {
    let remote = null
    try { remote = (await apiMethods.maaProject(pipelineFile))?.data || null } catch {
      // 旧后端没有元数据接口时使用浏览器兼容副本。
    }
    let local = null
    try { local = JSON.parse(localStorage.getItem(`maa.flow.metadata.${pipelineFile}`) || 'null') } catch {
      local = null
    }
    const source = remote || local || {}
    return {
      source,
      layout: migrateMaaLayoutMetadata(source, { file: pipelineFile })
    }
  }

  const restoreDraft = async (pipelineFile) => {
    try {
      const response = await apiMethods.maaDraft(pipelineFile)
      const draft = response?.data
      if (!draft?.content || !window.confirm(`发现 ${draft.updatedAt || '上次'} 的未保存草稿，是否恢复？`)) return false
      const restored = deserializePipeline({ content: draft.content, entry: model.entry })
      Object.keys(model).forEach((key) => delete model[key])
      Object.assign(model, restored)
      model.dirty = true
      try {
        const localLayout = JSON.parse(localStorage.getItem(`maa.flow.draft.layout.${pipelineFile}`) || 'null')
        if (localLayout) metadata.value = migrateMaaLayoutMetadata(localLayout, { file: pipelineFile, entry: model.entry })
      } catch {
        // 草稿布局损坏时继续使用最新正式布局。
      }
      syncGraphFromModel({ preservePositions: false })
      selectedNodeIds.value = model.nodes[0] ? [model.nodes[0].nodeId] : []
      return true
    } catch {
      return false
    }
  }

  const loadPipeline = async (pipelineFile, { skipDirtyConfirm = false } = {}) => {
    const nextFile = text(pipelineFile)
    if (!nextFile) return false
    if (!skipDirtyConfirm && dirty.value && !window.confirm('当前流程还没有保存，确定切换脚本吗？')) return false
    await cancelDraftWrite()
    loading.file = true
    try {
      const [response, projectState] = await Promise.all([
        apiMethods.maaReadPipeline(nextFile),
        loadProjectMetadata(nextFile)
      ])
      const data = response?.data || {}
      const project = projectState.layout
      const next = deserializePipeline({ content: data.content || {}, entry: project.entry || data.entry })
      if (Number(projectState.source?.schemaVersion || 0) < 2 && Array.isArray(projectState.source?.steps)) {
        applyPipelineProjectMetadata(next, projectState.source)
        next.dirty = true
      }
      Object.keys(model).forEach((key) => delete model[key])
      Object.assign(model, next)
      file.value = nextFile
      metadata.value = project
      selectedNodeIds.value = model.nodes[0] ? [model.nodes[0].nodeId] : []
      history.value = []
      future.value = []
      layoutDirty.value = false
      syncGraphFromModel({ preservePositions: false })
      if (!Object.keys(project.nodes || {}).length && model.nodes.length) autoLayout({ rememberChange: false, markChange: false })
      await restoreDraft(nextFile)
      clientValidation()
      return true
    } catch (error) {
      message.error(error?.message || error?.error || '读取 Maa 流程失败')
      return false
    } finally {
      loading.file = false
    }
  }

  const newPipeline = async (requestedFile = '') => {
    const nextFile = normalizePipelineFileName(requestedFile)
    if (!nextFile) return false
    await cancelDraftWrite()
    file.value = nextFile
    history.value = []
    future.value = []
    createDefaultSkeleton()
    clientValidation()
    return true
  }

  const copyPipeline = async (requestedFile = '') => {
    if (runtime.running.value || !file.value) return false
    if (dirty.value && !await save({ silent: true })) return false
    const targetFile = normalizePipelineFileName(requestedFile, file.value.replace(/\.json$/i, '-copy.json'))
    if (!targetFile) {
      message.warning('脚本文件名不能包含目录路径')
      return false
    }
    if (targetFile.toLowerCase() === file.value.toLowerCase()) {
      message.warning('副本文件名不能与当前脚本相同')
      return false
    }
    try {
      const response = await apiMethods.maaCopyPipeline({ file: file.value, target: targetFile })
      const copiedFile = normalizePipelineFileName(response?.data?.file || targetFile, targetFile)
      const copiedMetadata = { ...buildMetadata(), file: copiedFile, updatedAt: new Date().toISOString() }
      try {
        await apiMethods.maaSaveProject({ file: copiedFile, metadata: copiedMetadata })
      } catch {
        localStorage.setItem(`maa.flow.metadata.${copiedFile}`, JSON.stringify(copiedMetadata))
      }
      if (!pipelineFiles.value.includes(copiedFile)) pipelineFiles.value.push(copiedFile)
      await loadPipeline(copiedFile, { skipDirtyConfirm: true })
      message.success('脚本已复制，当前已切换到副本')
      return true
    } catch (error) {
      message.error(error?.message || error?.error || '复制脚本失败')
      return false
    }
  }

  const deletePipeline = async () => {
    if (runtime.running.value || !file.value) return false
    const deletedFile = file.value
    try {
      await cancelDraftWrite()
      await apiMethods.maaDeletePipeline(deletedFile)
      localStorage.removeItem(`maa.flow.metadata.${deletedFile}`)
      localStorage.removeItem(`maa.flow.draft.layout.${deletedFile}`)
      pipelineFiles.value = pipelineFiles.value.filter((item) => item !== deletedFile)
      history.value = []
      future.value = []
      if (pipelineFiles.value.length) {
        await loadPipeline(pipelineFiles.value[0], { skipDirtyConfirm: true })
      } else {
        file.value = 'visual_pipeline.json'
        createDefaultSkeleton()
        clientValidation()
      }
      message.success('脚本已删除')
      return true
    } catch (error) {
      message.error(error?.message || error?.error || '删除脚本失败')
      return false
    }
  }

  const importPipelineFile = async (sourceFile) => {
    if (runtime.running.value || !sourceFile) return false
    if (dirty.value && !window.confirm('当前流程还没有保存，确定用导入内容替换吗？')) return false
    try {
      await cancelDraftWrite()
      const parsed = JSON.parse(await sourceFile.text())
      const content = isObject(parsed?.content) ? parsed.content : parsed
      if (!isObject(content)) throw new Error('JSON 顶层必须是节点对象')
      const importedFile = normalizePipelineFileName(sourceFile.name, 'imported_pipeline.json')
      const next = deserializePipeline({ content, entry: parsed?.entry })
      Object.keys(model).forEach((key) => delete model[key])
      Object.assign(model, next)
      file.value = importedFile || 'imported_pipeline.json'
      metadata.value = migrateMaaLayoutMetadata({ file: file.value, entry: model.entry })
      selectedNodeIds.value = model.nodes[0] ? [model.nodes[0].nodeId] : []
      history.value = []
      future.value = []
      syncGraphFromModel({ preservePositions: false })
      autoLayout({ rememberChange: false, markChange: false })
      model.dirty = true
      layoutDirty.value = true
      clientValidation()
      scheduleDraft()
      message.success('Pipeline 已导入，请确认后保存')
      return true
    } catch (error) {
      message.error(error?.message || error?.error || '导入 JSON 失败')
      return false
    }
  }

  const exportPipeline = () => {
    const content = JSON.stringify(serializePipeline(model, { wrapper: false }), null, 2)
    const blob = new Blob([`${content}\n`], { type: 'application/json;charset=utf-8' })
    const href = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = href
    link.download = normalizePipelineFileName(file.value) || 'visual_pipeline.json'
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(href), 0)
  }

  const applyRawJson = (value) => {
    const content = value?.content && isObject(value.content) ? value.content : value
    if (!isObject(content)) throw new Error('Pipeline JSON 顶层必须是对象')
    remember()
    const next = deserializePipeline({ content, entry: value?.entry || model.entry })
    Object.keys(model).forEach((key) => delete model[key])
    Object.assign(model, next)
    model.dirty = true
    selectedNodeIds.value = model.nodes[0] ? [model.nodes[0].nodeId] : []
    syncGraphFromModel({ preservePositions: true })
    autoLayout({ rememberChange: false })
    clientValidation()
  }

  const rawJson = computed(() => JSON.stringify(serializePipeline(model, { wrapper: false }), null, 2))

  const buildCurrentStepTest = (nodeId) => {
    const plan = planMaaStepTestPaths(model, nodeId)
    const errors = {
      'failure-only': '当前步骤只位于失败分支，无法通过成功依赖链单独复现，请测试整个流程',
      'dynamic-anchor': '当前步骤依赖运行时动态 Anchor，无法静态补齐窗口上下文，请测试整个流程',
      'path-limit': '当前步骤的依赖路径过多，已停止单步规划，请测试整个流程',
      unreachable: '当前步骤无法从入口到达，请先连接流程'
    }
    if (plan.code) return { error: errors[plan.code] || errors.unreachable }
    const paths = plan.paths
    const candidates = []
    const known = new Set()
    paths.forEach((path) => {
      const ids = maaStepTestDependencyIds(model, path, nodeId)
      const signature = ids.join('|')
      if (!known.has(signature)) {
        known.add(signature)
        candidates.push(ids)
      }
    })
    let ids = candidates[0]
    if (candidates.length > 1) {
      const descriptions = candidates.map((path, index) => `${index + 1}. ${path.map(getNodeLabel).join(' -> ')}`).join('\n')
      const selected = window.prompt(`当前步骤存在多条窗口依赖路径，请输入要测试的序号：\n${descriptions}`, '1')
      if (selected === null) return { cancelled: true }
      const index = Number(selected) - 1
      if (!Number.isInteger(index) || !candidates[index]) return { error: '测试路径序号无效，请重新测试并选择列表中的序号' }
      ids = candidates[index]
    }
    const nodes = ids.map((id) => clone(model.nodes.find((node) => node.nodeId === id))).filter(Boolean)
    nodes.forEach((node, index) => {
      setPipelineNodeReferences(node, 'next', nodes[index + 1] ? [nodes[index + 1].nodeId] : [], { shape: 'array' })
      setPipelineNodeReferences(node, 'onError', [], { shape: 'missing' })
    })
    const content = serializePipeline({ version: model.version, format: model.format, entry: nodes[0]?.nodeId, nodes, extra: {} }, { wrapper: false })
    return {
      entry: nodes[0]?.nodeId || nodeId,
      content,
      runRequirements: getMaaPipelineRunRequirements(content, nodes[0]?.nodeId || nodeId),
      nodeCount: nodes.length,
      dependencyIds: ids
    }
  }

  const runAll = async () => {
    const result = await validate({ remote: true })
    if (!result.valid) {
      message.warning(`预检发现 ${result.errors.filter((item) => item.level === 'error').length} 个问题，请先处理`)
      return false
    }
    if (!runtime.setup.enabled || !runtime.setup.ready) {
      message.warning('Maa 环境尚未就绪，请先检查设置')
      return false
    }
    if (externalTargetRequired.value && !runtime.runtime.initialized) {
      message.warning('当前流程需要外部目标，请先连接 Windows 窗口或 ADB 设备')
      return false
    }
    if (!await save({ silent: true })) return false
    const content = serializePipeline(model, { wrapper: false })
    return runtime.execute({ content, entry: resolveEntry(content, model.entry), nodeCount: model.nodes.length })
  }

  const testCurrent = async () => {
    const node = selectedNode.value
    if (!node) return message.warning('请先选择一个步骤')
    const local = clientValidation()
    const nodeErrors = local.errors.filter((item) => item.level === 'error' && item.stepId === node.nodeId)
    if (nodeErrors.length) return message.warning('当前步骤参数不完整，请先处理标红字段')
    const test = buildCurrentStepTest(node.nodeId)
    if (test.cancelled) return false
    if (test.error) return message.warning(test.error)
    const dependencyErrors = local.errors.filter((item) => item.level === 'error' && test.dependencyIds.includes(item.stepId))
    if (dependencyErrors.length) {
      const first = dependencyErrors[0]
      return message.warning(`依赖步骤“${getNodeLabel(first.stepId)}”参数不完整：${first.message}`)
    }
    if (!runtime.setup.enabled || !runtime.setup.ready) {
      return message.warning('Maa 环境尚未就绪，请先检查设置')
    }
    if (test.runRequirements.targetMode === 'external' && !runtime.runtime.initialized) {
      return message.warning('当前步骤需要外部目标，请先连接 Windows 窗口或 ADB 设备')
    }
    return runtime.execute({ ...test, test: true })
  }

  // 将简易投影写回原生模型，并统一维护画布、选择和脏状态。
  const applySimpleModel = (next, selected = []) => {
    Object.keys(model).forEach((key) => delete model[key])
    Object.assign(model, next)
    model.nodes.forEach((node) => {
      if (inferMaaNodeKind(node) !== 'acquire-window') return
      const actionParam = isObject(node.params?.action?.param) ? node.params.action.param : node.params
      const selector = actionParam?.custom_action_param?.selector
      if (!selector) return
      const launchStepId = text(selector.launchStepId || selector.launch_step_id)
      if (launchStepId && !model.nodes.some((candidate) => candidate.nodeId === launchStepId && inferMaaNodeKind(candidate) === 'launch-program')) {
        delete selector.launchStepId
        delete selector.launch_step_id
        selector.source = 'foreground'
      }
    })
    metadata.value = migrateMaaLayoutMetadata({ file: file.value, entry: model.entry })
    selectedNodeIds.value = selected.filter((id) => model.nodes.some((node) => node.nodeId === id))
    if (!selectedNodeIds.value.length && model.nodes.length) selectedNodeIds.value = [model.nodes[0].nodeId]
    syncGraphFromModel({ preservePositions: false })
    autoLayout({ rememberChange: false, markChange: false })
    markDirty()
  }

  // 读取应用目标，支持传入已有别名或刚创建的临时应用描述。
  const resolveSimpleApplication = (target, applications = []) => {
    if (!target) return null
    if (typeof target === 'string') return applications.find((app) => app.alias === target) || null
    if (!isObject(target)) return null
    return target.alias ? clone(target) : createSimpleMaaApplication(target.param || target, target.label, applications)
  }

  // 创建尚未绑定步骤的临时应用；调用 assignSimpleStepApplication 后才会进入 Pipeline。
  const createSimpleApplication = (param = {}, label = '') => createSimpleMaaApplication(param, label, simpleState.value.applications)

  // 在顺序链末尾新增一个业务步骤，可同时绑定已有或临时应用。
  const addSimpleStep = (kind, application = '') => {
    if (!simpleState.value.eligible || runtime.running.value) return null
    const state = simpleState.value
    const app = resolveSimpleApplication(application, state.applications)
    const apps = [...state.applications]
    if (app && !apps.some((item) => item.alias === app.alias)) apps.push(app)
    const node = createSimpleMaaStep(kind, model, [...globalNodeIds.value])
    const alias = app?.alias || (kind === 'wait' ? '' : apps[0]?.alias || '')
    if (kind !== 'wait' && !alias) return null
    remember()
    const steps = [...state.steps, { node, nodeId: node.nodeId, alias, kind }]
    applySimpleModel(rebuildSimpleMaaPipeline(model, steps, apps, [...globalNodeIds.value]), [node.nodeId])
    return node
  }

  // 原子更新应用配置并重建其所有获取/切换节点，保证同一 alias 始终使用同一参数。
  const updateSimpleApplication = (alias, param = {}, label = '') => {
    if (!simpleState.value.eligible || runtime.running.value) return false
    const state = simpleState.value
    const index = state.applications.findIndex((app) => app.alias === alias)
    if (index < 0) return false
    const previousParam = state.applications[index].param || {}
    const nextApp = createSimpleMaaApplication({
      ...deepClone(previousParam),
      ...deepClone(param),
      alias,
      selector: { ...(previousParam.selector || {}), ...(param.selector || {}) },
      launch: { ...(previousParam.launch || {}), ...(param.launch || {}) }
    }, label || state.applications[index].label, state.applications)
    nextApp.alias = alias
    const apps = state.applications.map((app, appIndex) => appIndex === index ? { ...nextApp, nodeId: app.nodeId } : app)
    remember()
    applySimpleModel(rebuildSimpleMaaPipeline(model, state.steps, apps, [...globalNodeIds.value]), selectedNodeIds.value)
    return true
  }

  const removeSimpleApplication = (alias) => {
    if (!simpleState.value.eligible || runtime.running.value) return false
    const state = simpleState.value
    if (!state.applications.some((app) => app.alias === alias)) return false
    if (state.steps.some((step) => step.alias === alias)) return false
    const apps = state.applications.filter((app) => app.alias !== alias)
    remember()
    applySimpleModel(rebuildSimpleMaaPipeline(model, state.steps, apps, [...globalNodeIds.value]), selectedNodeIds.value)
    return true
  }

  // 给指定步骤绑定已有或临时应用；未引用的临时应用不会写入 Pipeline。
  const assignSimpleStepApplication = (nodeId, target) => {
    if (!simpleState.value.eligible || runtime.running.value) return false
    const state = simpleState.value
    const step = state.steps.find((item) => item.nodeId === nodeId)
    if (!step) return false
    const app = resolveSimpleApplication(target, state.applications)
    if (!app) return false
    const apps = [...state.applications]
    if (!apps.some((item) => item.alias === app.alias)) apps.push(app)
    const steps = state.steps.map((item) => item.nodeId === nodeId ? { ...item, alias: app.alias } : item)
    remember()
    applySimpleModel(rebuildSimpleMaaPipeline(model, steps, apps, [...globalNodeIds.value]), [nodeId])
    return true
  }

  // 复制业务节点而不复制窗口准备节点，重建时由 alias 重新决定获取或切换。
  const duplicateSimpleStep = (nodeId) => {
    if (!simpleState.value.eligible || runtime.running.value) return null
    const state = simpleState.value
    const source = state.steps.find((item) => item.nodeId === nodeId)
    if (!source) return null
    const node = clone(source.node)
    const newId = uniqueSimpleMaaId(`${source.nodeId}_copy`, [...model.nodes.map((item) => item.nodeId), ...globalNodeIds.value])
    node.nodeId = newId
    node.id = newId
    const index = state.steps.findIndex((item) => item.nodeId === nodeId)
    const steps = [...state.steps]
    steps.splice(index + 1, 0, { node, nodeId: newId, alias: source.alias, kind: source.kind })
    remember()
    applySimpleModel(rebuildSimpleMaaPipeline(model, steps, state.applications, [...globalNodeIds.value]), [newId])
    return node
  }

  // 删除业务节点并同步清理不再使用的窗口准备节点。
  const deleteSimpleStep = (nodeId) => {
    if (!simpleState.value.eligible || runtime.running.value) return false
    const state = simpleState.value
    if (!state.steps.some((item) => item.nodeId === nodeId)) return false
    const steps = state.steps.filter((item) => item.nodeId !== nodeId)
    remember()
    applySimpleModel(rebuildSimpleMaaPipeline(model, steps, state.applications, [...globalNodeIds.value]), steps[0] ? [steps[0].nodeId] : [])
    return true
  }

  // 移动业务步骤只改变顺序，窗口 alias 保持不变并重新计算首次获取位置。
  const moveSimpleStep = (nodeId, index) => {
    if (!simpleState.value.eligible || runtime.running.value) return false
    const state = simpleState.value
    const from = state.steps.findIndex((item) => item.nodeId === nodeId)
    const to = Math.max(0, Math.min(state.steps.length - 1, Number(index)))
    if (from < 0 || !Number.isInteger(to) || from === to) return false
    const steps = [...state.steps]
    const [moved] = steps.splice(from, 1)
    steps.splice(to, 0, moved)
    remember()
    applySimpleModel(rebuildSimpleMaaPipeline(model, steps, state.applications, [...globalNodeIds.value]), [nodeId])
    return true
  }

  // 简易单步只准备当前步骤所需应用，不执行同一流程上的其他应用。
  const testSimpleStep = async (nodeId) => {
    if (runtime.running.value) return false
    let testModel
    try { testModel = buildSimpleMaaStepTest(model, nodeId) } catch (error) { message.warning(error?.message || '当前步骤无法测试'); return false }
    const content = serializePipeline(testModel, { wrapper: false })
    const requirements = getMaaPipelineRunRequirements(content, testModel.entry)
    if (!runtime.setup.enabled || !runtime.setup.ready) { message.warning('Maa 环境尚未就绪，请先检查设置'); return false }
    if (requirements.targetMode === 'external' && !runtime.runtime.initialized) { message.warning('当前步骤需要外部目标，请先连接窗口'); return false }
    return runtime.execute({ content, entry: testModel.entry, nodeCount: testModel.nodes.length, test: true })
  }
  const loadResources = async () => {
    loading.resources = true
    try {
      const [imageResponse, modelResponse] = await Promise.all([apiMethods.maaImages(), apiMethods.maaModels()])
      images.value = responseList(imageResponse, 'images')
      models.value = responseList(modelResponse, 'models')
    } catch {
      images.value = []
      models.value = []
    } finally {
      loading.resources = false
    }
  }

  const initialize = async () => {
    loading.initial = true
    await Promise.all([runtime.refreshSetup({ silent: true }), loadResources()])
    try {
      const response = await apiMethods.maaPipelines()
      pipelineFiles.value = responseList(response, 'pipelines').map(text).filter(Boolean)
      const pipelineNodeIds = new Set()
      await Promise.all(pipelineFiles.value.map(async (pipelineFile) => {
        try {
          const pipelineResponse = await apiMethods.maaReadPipeline(pipelineFile)
          const content = pipelineResponse?.data?.content || {}
          Object.keys(content).forEach((nodeId) => pipelineNodeIds.add(nodeId))
        } catch {
          // 单个旧文件读取失败不阻止其它流程进入工作台。
        }
      }))
      globalNodeIds.value = pipelineNodeIds
      if (pipelineFiles.value.length) await loadPipeline(pipelineFiles.value[0], { skipDirtyConfirm: true })
      else {
        createDefaultSkeleton()
        clientValidation()
      }
    } catch {
      createDefaultSkeleton()
      clientValidation()
    } finally {
      loading.initial = false
    }
  }

  const dispose = () => {
    if (draftTimer) clearTimeout(draftTimer)
    draftTimer = null
    draftGeneration += 1
    runtime.dispose()
  }

  return {
    model,
    graphNodes,
    graphEdges,
    viewport,
    metadata,
    file,
    pipelineFiles,
    selectedNodeIds,
    selectedNode,
    simpleState,
    nodeOptions,
    entry,
    loading,
    validation,
    images,
    models,
    dirty,
    history,
    future,
    canUndo,
    canRedo,
    windowContexts,
    runRequirements,
    externalTargetRequired,
    runtime,
    initialize,
    loadPipeline,
    newPipeline,
    copyPipeline,
    deletePipeline,
    importPipelineFile,
    exportPipeline,
    save,
    validate,
    runAll,
    testCurrent,
    addSimpleStep,
    updateSimpleApplication,
    removeSimpleApplication,
    assignSimpleStepApplication,
    duplicateSimpleStep,
    deleteSimpleStep,
    moveSimpleStep,
    testSimpleStep,
    createSimpleApplication,
    stop: runtime.stop,
    addNode,
    updateNodeField,
    replaceNodeParams,
    renameNode,
    setNodeFlow,
    connectNodes,
    removeEdges,
    deleteSelected,
    copySelected,
    pasteCopied,
    updateNodePosition,
    updateViewport,
    autoLayout,
    remember,
    undo,
    redo,
    applyRawJson,
    rawJson,
    getNodeLabel,
    inferNodeKind: inferMaaNodeKind,
    flattenParams,
    refreshNodeDecorations,
    dispose
  }
}

export default useMaaWorkbench