/** 简易编辑器只投影和重排原生 Pipeline；应用参数始终来自真实获取窗口节点。 */
import { ABGI_FOCUSED_CLICK_ACTION, createQuickStep, deepClone, getPipelineNodeReferences, getTargetReferenceInfo, setPipelineNodeReferences } from './maaPipeline.js'

// 统一读取 Maa v1/v2 参数，避免简易模式改变已存在的节点格式。
const text = (value) => String(value ?? '').trim()
const object = (value) => value && typeof value === 'object' && !Array.isArray(value)
const flatParams = (node) => ({ ...node?.params, ...(node?.params?.recognition?.param || {}), ...(node?.params?.action?.param || {}) })
const actionParams = (node) => object(node?.params?.action) ? (node.params.action.param ||= {}) : node.params
const nodeType = (node, key) => text(node?.[key] || node?.params?.[key]?.type || node?.params?.[key])
const marker = (node) => node?.params?.attach?.abgi?.simple || {}
const generatedKinds = new Set(['acquire', 'switch'])
const preparationKeys = new Set(['recognition', 'action', 'custom_action', 'custom_action_param', 'next', 'on_error', 'attach', 'label', 'kind'])

/** 根据真实动作识别简易步骤，不能信任展示 kind 覆盖高级动作的实际含义。 */
export const simpleMaaNodeKind = (node) => {
  const flat = flatParams(node)
  const recognition = nodeType(node, 'recognition') || 'DirectHit'
  const action = nodeType(node, 'action') || 'DoNothing'
  if (recognition === 'OCR' && action === 'Click') return 'text-click'
  if (recognition === 'TemplateMatch' && action === 'Click') return 'image-click'
  if (recognition !== 'DirectHit') return ''
  if (action === 'Custom' && flat.custom_action === ABGI_FOCUSED_CLICK_ACTION) return 'coordinate-click'
  if (action === 'Custom' && flat.custom_action === 'ABGIHotkey') return 'key'
  if (action === 'ClickKey') return 'key'
  if (action === 'InputText') return 'input-text'
  if (action === 'DoNothing') return 'wait'
  return ''
}

/** 生成稳定且不与已有节点冲突的技术标识。 */
export const uniqueSimpleMaaId = (requested, names = []) => {
  const used = new Set(names)
  const cleaned = text(requested).replace(/[^A-Za-z0-9_-]/g, '_').replace(/^_+|_+$/g, '') || 'step'
  const base = /^[A-Za-z_]/.test(cleaned) ? cleaned : `step_${cleaned}`
  let result = base
  for (let index = 2; used.has(result); index += 1) result = `${base}_${index}`
  return result
}

/** 标记自动窗口节点；保留既有 attach 和第三方扩展字段。 */
const markPreparation = (node, generated, ownerStepId, label = '') => {
  node.params.attach ||= {}
  node.params.attach.abgi ||= {}
  node.params.attach.abgi.simple = { ...marker(node), generated, ownerStepId, ...(label ? { applicationLabel: label } : {}) }
}

/** 从入口读取完整单链；复杂图保持高级编辑，不将分支或隐藏语义压平成顺序列表。 */
export const analyzeSimpleMaaPipeline = (model) => {
  const nodes = Array.isArray(model?.nodes) ? model.nodes : []
  const rejected = (reason) => ({ eligible: false, reason, steps: [], applications: [] })
  if (!nodes.length) return { eligible: true, reason: '', steps: [], applications: [] }
  const nodeMap = new Map(nodes.map((node) => [node.nodeId, node]))
  if (nodeMap.size !== nodes.length || nodes.some((node) => !text(node.nodeId))) return rejected('节点标识重复或缺失，请使用高级画布')
  let currentId = text(model.entry) || nodes[0].nodeId
  const visited = new Set()
  const steps = []
  const applications = []
  const appMap = new Map()
  let alias = ''
  let pendingPreparation = false
  while (currentId) {
    const node = nodeMap.get(currentId)
    if (!node || visited.has(currentId)) return rejected('流程包含循环或失效连接，请使用高级画布')
    visited.add(currentId)
    const next = getPipelineNodeReferences(node, 'next').references
    const errors = getPipelineNodeReferences(node, 'onError').references
    if (errors.length || next.length > 1 || next.some((ref) => {
      const info = getTargetReferenceInfo(ref)
      return typeof ref !== 'string' || info.anchor || info.jumpBack || !info.name
    })) return rejected('流程包含分支、回跳或动态引用，请使用高级画布')
    const flat = flatParams(node)
    if (Number(flat.repeat || 1) !== 1 || flat.anchor !== undefined || flat.interrupt !== undefined || flat.is_sub !== undefined || flat.enabled === false) {
      return rejected('流程包含循环或高级执行设置，请使用高级画布')
    }
    const action = nodeType(node, 'action')
    const customAction = action === 'Custom' ? text(flat.custom_action) : ''
    const isAcquire = customAction === 'ABGIAcquireWindow'
    const isSwitch = customAction === 'ABGISwitchWindow'
    if (isAcquire || isSwitch) {
      const custom = object(flat.custom_action_param) ? flat.custom_action_param : {}
      const selector = object(custom.selector) ? custom.selector : {}
      const nextAlias = text(custom.alias)
      if (nodeType(node, 'recognition') !== 'DirectHit' || !nextAlias || pendingPreparation ||
        Object.keys(node.params || {}).some((key) => !preparationKeys.has(key)) ||
        text(selector.launchStepId || selector.launch_step_id || custom.launchStepId || custom.launch_step_id)) {
        return rejected('窗口准备节点包含高级依赖或额外行为，请使用高级画布')
      }
      if (isAcquire) {
        if (appMap.has(nextAlias)) return rejected('同一窗口别名被多次获取，请使用高级画布')
        const app = {
          alias: nextAlias,
          label: text(marker(node).applicationLabel) || text(node.label) || nextAlias,
          param: deepClone(custom),
          nodeId: node.nodeId
        }
        appMap.set(nextAlias, app)
        applications.push(app)
      } else if (!appMap.has(nextAlias) || nextAlias === alias) return rejected('窗口切换缺少唯一获取步骤，请使用高级画布')
      alias = nextAlias
      pendingPreparation = true
    } else {
      const kind = simpleMaaNodeKind(node)
      if (!kind || generatedKinds.has(marker(node).generated) || typeof flat.target === 'string') {
        return rejected('流程包含简易模式不支持的动作，请使用高级画布')
      }
      steps.push({ node, nodeId: node.nodeId, alias, kind })
      pendingPreparation = false
    }
    currentId = next.length ? text(next[0]) : ''
  }
  if (visited.size !== nodes.length) return rejected('流程包含未连接或入口不可达的节点，请使用高级画布')
  if (pendingPreparation) return rejected('窗口准备后没有业务步骤，请使用高级画布')
  return { eligible: true, reason: '', steps, applications }
}

/** 应用未引用时仅返回临时描述；真正绑定步骤后才写入原生获取窗口节点。 */
export const createSimpleMaaApplication = (param = {}, label = '', applications = []) => {
  const alias = uniqueSimpleMaaId(text(param.alias) || 'app', applications.map((app) => app.alias))
  const source = deepClone(param) || {}
  const launch = object(source.launch) ? source.launch : {}
  const hasExecutable = Boolean(text(launch.executable))
  const selector = object(source.selector) ? source.selector : {}
  const sourceMode = text(selector.source) || (hasExecutable ? 'launchExecutable' : 'foreground')
  return {
    alias,
    label: text(label) || text(selector.processName || selector.windowName) || '当前窗口',
    param: {
      selector: { source: sourceMode, ...(selector || {}) },
      includeChildProcesses: true,
      timeoutMs: 30000,
      pollIntervalMs: 500,
      stabilityMs: 1000,
      restore: true,
      activate: true,
      startIfMissing: Boolean(text(launch.executable)),
      matchPolicy: 'unique',
      ...source,
      alias
    }
  }
}

/** 新业务节点复用已有 Maa 参数默认值；组合键采用独立后端动作。 */
export const createSimpleMaaStep = (kind, model, reservedNames = []) => {
  const node = createQuickStep(kind)
  const names = [
    ...(model?.nodes || []).map((item) => item.nodeId),
    ...(reservedNames || [])
  ]
  const nodeId = uniqueSimpleMaaId(kind.replace(/-/g, '_'), names)
  node.nodeId = nodeId
  node.id = nodeId
  node.kind = kind
  if (kind === 'key') {
    node.action = 'Custom'
    node.params.action = 'Custom'
    node.params.custom_action = 'ABGIHotkey'
    node.params.custom_action_param = { keys: [13] }
    delete node.params.key
    node.unknown = deepClone(node.params)
  }
  return node
}

/** 创建或复用真实准备节点；保留 v2 格式、稳定 ID 和未知参数。 */
const preparationNode = (model, app, step, generated, names) => {
  const previous = generated === 'acquire'
    ? model.nodes.find((node) => node.nodeId === app.nodeId)
    : model.nodes.find((node) => marker(node).generated === 'switch' && marker(node).ownerStepId === step.nodeId)
  const node = previous ? deepClone(previous) : {
    id: '', nodeId: '', label: '', kind: generated === 'acquire' ? 'acquire-window' : 'switch-window',
    recognition: 'DirectHit', action: 'Custom',
    params: { recognition: 'DirectHit', action: 'Custom' }, unknown: {}
  }
  if (!previous) {
    node.nodeId = uniqueSimpleMaaId(`${generated === 'acquire' ? 'acquire' : 'switch'}_${generated === 'acquire' ? app.alias : step.nodeId}`, names)
    node.id = node.nodeId
  }
  names.add(node.nodeId)
  node.label = generated === 'acquire' ? `连接 ${app.label}` : `切换到 ${app.label}`
  const param = actionParams(node)
  param.custom_action = generated === 'acquire' ? 'ABGIAcquireWindow' : 'ABGISwitchWindow'
  param.custom_action_param = generated === 'acquire'
    ? { ...deepClone(app.param), alias: app.alias }
    : { ...(object(param.custom_action_param) ? param.custom_action_param : {}), alias: app.alias, restore: true, activate: true }
  markPreparation(node, generated, step.nodeId, generated === 'acquire' ? app.label : '')
  return node
}

/** 按业务步骤目标重建必要的获取/切换链；不重复保存步骤到另一套执行数据。 */
export const rebuildSimpleMaaPipeline = (model, steps, applications, reservedNames = []) => {
  const result = deepClone(model)
  const appMap = new Map(applications.map((app) => [app.alias, app]))
  const acquired = new Set()
  const names = new Set([...(model.nodes || []).map((node) => node.nodeId), ...(reservedNames || [])])
  steps.forEach((step) => names.add(step.nodeId))
  let currentAlias = ''
  const nodes = []
  for (const step of steps) {
    const alias = text(step.alias)
    if (alias && alias !== currentAlias) {
      const app = appMap.get(alias)
      if (!app) throw new Error('步骤使用的应用配置不存在，请重新选择应用')
      const generated = acquired.has(alias) ? 'switch' : 'acquire'
      nodes.push(preparationNode(model, app, step, generated, names))
      acquired.add(alias)
      currentAlias = alias
    }
    if (!alias && currentAlias && step.kind !== 'wait') throw new Error('此步骤尚未选择应用，请先绑定操作窗口')
    nodes.push(deepClone(step.node))
  }
  nodes.forEach((node, index) => {
    setPipelineNodeReferences(node, 'next', nodes[index + 1] ? [nodes[index + 1].nodeId] : [], { shape: 'array' })
    setPipelineNodeReferences(node, 'onError', [], { shape: 'missing' })
  })
  result.nodes = nodes
  result.entry = nodes[0]?.nodeId || ''
  result.dirty = true
  return result
}

/** 单步只获取当前步骤对应应用，不启动同一路径上的其他应用。 */
export const buildSimpleMaaStepTest = (model, nodeId) => {
  const state = analyzeSimpleMaaPipeline(model)
  if (!state.eligible) throw new Error(state.reason)
  const step = state.steps.find((item) => item.nodeId === nodeId)
  if (!step) throw new Error('请选择一个业务步骤')
  if (!step.alias && step.kind !== 'wait') throw new Error('请先为当前步骤选择应用窗口')
  return rebuildSimpleMaaPipeline(model, [step], state.applications)
}
