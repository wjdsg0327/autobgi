/** Maa Pipeline 的快速预检，返回可直接展示给用户的结构化诊断。 */

import { ABGI_FOCUSED_CLICK_ACTION, getPipelineNodeReferences, getTargetReferenceInfo, normalizeOcrExpected, normalizeTargets, resolveEntry } from './maaPipeline.js'

const error = (path, stepId, code, message) => ({ path, stepId, code, level: 'error', message })
const warning = (path, stepId, code, message) => ({ path, stepId, code, level: 'warning', message })

const integer = (value) => typeof value === 'number' && Number.isInteger(value)
const validRect = (value) => Array.isArray(value) && value.length === 4 && value.every(integer) && value[2] > 0 && value[3] > 0
const validPoint = (value) => Array.isArray(value) && value.length === 2 && integer(value[0]) && integer(value[1])
const validOffset = (value) => Array.isArray(value) && value.length === 4 && value.every(integer)

/**
 * 检查节点引用、识别资源和动作必填参数。
 * options.images/models 可传入当前运行时可用资源名称数组。
 */
export const validatePipeline = (input, options = {}) => {
  const model = input?.nodes ? input : { nodes: Object.entries(input?.content || input || {}).map(([nodeId, params]) => ({ nodeId, params })) }
  const nodes = Array.isArray(model.nodes) ? model.nodes : []
  const names = new Set(nodes.map((node) => String(node.nodeId || node.id || '').trim()).filter(Boolean))
  const errors = []
  const missingImages = []
  const missingModels = []
  const images = new Set((options.images || []).map((item) => typeof item === 'string' ? item : item?.value || item?.name || item?.path).filter(Boolean))
  const models = new Set((options.models || []).map((item) => typeof item === 'string' ? item : item?.value || item?.name || item?.path).filter(Boolean))

  nodes.forEach((node, index) => {
    const id = String(node.nodeId || node.id || '').trim()
    const path = `nodes[${index}]`
    const params = node.params || node.unknown || {}
    const recognitionParam = params.recognition && typeof params.recognition === 'object' && params.recognition.param && typeof params.recognition.param === 'object' ? params.recognition.param : {}
    const actionParam = params.action && typeof params.action === 'object' && params.action.param && typeof params.action.param === 'object' ? params.action.param : {}
    const flat = { ...params, ...recognitionParam, ...actionParam }
    const recognition = node.recognition || params.recognition?.type || params.recognition || 'DirectHit'
    const action = node.action || params.action?.type || params.action || 'DoNothing'
    const nextReferences = getPipelineNodeReferences(node, 'next').references
    const onErrorReferences = getPipelineNodeReferences(node, 'onError').references
    if (!id) errors.push(error(`${path}.nodeId`, id, 'missing-node-id', '步骤名称不能为空'))
    const validateReferences = (references, field, label) => {
      references.forEach((reference) => {
        // Anchor 会在运行时解析为最近登记的节点，不应按固定节点 ID 校验。
        const referenceInfo = getTargetReferenceInfo(reference)
        if (referenceInfo.anchor) return
        const target = referenceInfo.name
        if (target && !names.has(target)) errors.push(error(`${path}.${field}`, id, 'broken-reference', `${label}“${target}”不存在`))
      })
    }
    validateReferences(nextReferences, 'next', '下一步')
    validateReferences(onErrorReferences, 'onError', '失败分支')
    if (recognition === 'TemplateMatch') {
      const template = flat.template
      if (!String(template || '').trim()) errors.push(error(`${path}.template`, id, 'missing-image', '图片识别需要选择图片'))
      else if (images.size && !images.has(template)) { missingImages.push(template); errors.push(error(`${path}.template`, id, 'missing-image', `找不到图片资源“${template}”`)) }
    }
    if (recognition === 'OCR') {
      if (options.requireOcrExpected === true && !normalizeOcrExpected(flat.expected).length) errors.push(error(`${path}.expected`, id, 'missing-expected', 'OCR 识别需要填写至少一个候选文字'))
      const modelName = String(flat.model || '').trim()
      if (!modelName && options.requireOcrModel === true) errors.push(error(`${path}.model`, id, 'missing-model', 'OCR 识别需要选择模型'))
      else if (modelName && models.size && !models.has(modelName)) { missingModels.push(modelName); errors.push(error(`${path}.model`, id, 'missing-model', `找不到 OCR 模型“${modelName}”`)) }
    }
    if (flat.roi !== undefined && !validRect(flat.roi)) errors.push(error(`${path}.roi`, id, 'invalid-roi', '识别范围必须是 [x, y, 宽, 高] 且宽高大于 0'))
    if (action === 'Custom' && flat.custom_action === ABGI_FOCUSED_CLICK_ACTION) {
      const target = flat.target
      if (!validPoint(target) && !validRect(target)) errors.push(error(`${path}.target`, id, 'invalid-target', '固定坐标必须是 [x, y] 或 [x, y, 宽, 高]，且宽高大于 0'))
      if (flat.target_offset !== undefined && !validOffset(flat.target_offset)) errors.push(error(`${path}.target_offset`, id, 'invalid-target-offset', '固定坐标偏移必须是整数 [x, y, 宽, 高]'))
    } else if (action === 'Click') {
      const target = flat.target
      if (target !== undefined && typeof target !== 'string' && !validPoint(target) && !validRect(target)) errors.push(error(`${path}.target`, id, 'invalid-target', '点击位置格式无效'))
    }
    if (action === 'ClickKey' && (flat.key === undefined || flat.key === null || flat.key === '')) errors.push(error(`${path}.key`, id, 'missing-key', '按键步骤需要选择按键'))
    if (action === 'InputText' && !String(flat.input_text ?? '').trim()) errors.push(error(`${path}.input_text`, id, 'missing-input', '输入文本步骤需要填写内容'))
    if ((action === 'StartApp' || action === 'StopApp') && !String(flat.package || '').trim()) errors.push(error(`${path}.package`, id, 'missing-package', '应用步骤需要填写包名'))
    if (action === 'Custom' && flat.custom_action === 'ABGIHotkey') {
      const keys = flat.custom_action_param?.keys
      if (!Array.isArray(keys) || keys.length < 1 || keys.length > 8 || keys.some((key) => !integer(key) || key < 1 || key > 255)) {
        errors.push(error(`${path}.custom_action_param.keys`, id, 'invalid-hotkey', '快捷键需要 1 到 8 个 1-255 的虚拟键码'))
      }
    }
    if (action === 'Custom' && flat.custom_action === 'ABGIStartProcess') {
      const executable = String(flat.custom_action_param?.executable || '').trim()
      if (!executable) errors.push(error(`${path}.custom_action_param.executable`, id, 'missing-executable', '启动 Windows 程序需要填写 exe 路径'))
      else if (!/\.(exe|com)$/i.test(executable)) errors.push(error(`${path}.custom_action_param.executable`, id, 'invalid-executable-extension', '启动 Windows 程序只支持 .exe 或 .com 文件'))
    }
    if (action === 'Custom' && flat.custom_action === 'ABGIAcquireWindow') {
      const custom = flat.custom_action_param || {}
      const selector = custom.selector || {}
      const alias = String(custom.alias || '').trim()
      const launchStepId = String(selector.launchStepId || selector.launch_step_id || custom.launchStepId || '').trim()
      const source = String(selector.source || custom.source || '').trim().toLowerCase()
      const automatic = source === 'foreground' || source === 'launchstep' || source === 'launchexecutable'
      const hasSelector = [launchStepId, selector.processName, selector.process_name, selector.windowName, selector.window_name, selector.className, selector.class_name]
        .some((value) => String(value || '').trim())
      if (!alias) errors.push(error(`${path}.custom_action_param.alias`, id, 'missing-window-alias', '获取窗口需要填写窗口别名'))
      if (!hasSelector && !automatic) errors.push(error(`${path}.custom_action_param.selector`, id, 'missing-window-selector', '获取窗口至少需要关联启动步骤、进程名、窗口标题或类名；也可以选择当前前台窗口自动获取'))
      if (launchStepId && !names.has(launchStepId)) errors.push(error(`${path}.custom_action_param.selector.launchStepId`, id, 'broken-reference', `关联的启动步骤“${launchStepId}”不存在`))
    }
    if (action === 'Custom' && flat.custom_action === 'ABGISwitchWindow') {
      const custom = flat.custom_action_param && typeof flat.custom_action_param === 'object' ? flat.custom_action_param : {}
      const selector = custom.selector && typeof custom.selector === 'object' ? custom.selector : {}
      // 直接选择窗口时允许省略别名，后端会按句柄或 PID 生成稳定别名。
      const hasDirectSelector = [
        custom.windowHandle, custom.windowPID, custom.windowPid,
        selector.handle, selector.windowHandle, selector.pid, selector.windowPID, selector.windowPid,
        selector.title, selector.windowName, selector.window_name,
        selector.class, selector.className, selector.class_name,
        selector.process, selector.processName, selector.process_name
      ].some((value) => String(value ?? '').trim())
      if (!String(custom.alias || '').trim() && !hasDirectSelector) {
        errors.push(error(`${path}.custom_action_param`, id, 'missing-window-target', '切换窗口需要填写窗口别名或选择当前窗口'))
      }
    }
    if (recognition === 'DirectHit' && action === 'DoNothing' && !normalizeTargets(nextReferences).length && index < nodes.length - 1) errors.push(warning(`${path}.next`, id, 'unconnected-step', '该步骤没有连接下一步'))
  })
  const content = Object.fromEntries(nodes.map((node) => [node.nodeId || node.id, node.params || {}]))
  const entry = resolveEntry(content, model.entry)
  if (!entry) errors.push(error('entry', '', 'missing-entry', 'Pipeline 至少需要一个步骤'))
  return { valid: !errors.some((item) => item.level === 'error'), errors, missingImages: [...new Set(missingImages)], missingModels: [...new Set(missingModels)], entry }
}

export const validateMaaPipeline = validatePipeline
