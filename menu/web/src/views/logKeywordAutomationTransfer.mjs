import { validateKeyboardAutomationData } from '../utils/keyboardAutomation.mjs'
import { aiMonitorPublicConfigError } from '../utils/aiMonitorCron.mjs'
import {
  MOONGAZER_ARTIFACT_BEHAVIOR,
  MOONGAZER_ARTIFACT_TASK,
  sanitizeMoongazerArtifactForExport,
  validateMoongazerArtifactJson
} from '../utils/moongazerArtifactCron.mjs'

// 日志行为标识独立于值班表任务名称。
export const AI_MONITOR_BEHAVIOR = 'run_ai_monitor'

// 望月启停只使用 ABGI 保存的项目目录，编辑和迁移规则共用这组无参数行为。
export const MOONGAZER_BEHAVIORS = new Set(['start_moongazer', 'stop_moongazer'])

// 列表和迁移文件只读取三个公开字段，忽略节点 ID、密钥及其保存状态。
export function readAiMonitorActionConfig(data) {
  let config = data
  if (typeof data === 'string') {
    try {
      config = JSON.parse(data)
    } catch {
      config = null
    }
  }
  return {
    baseUrl: typeof config?.baseUrl === 'string' ? config.baseUrl.trim() : '',
    model: typeof config?.model === 'string' ? config.model.trim() : '',
    thinkingMode: typeof config?.thinkingMode === 'string' ? config.thinkingMode : 'default'
  }
}

// 读写迁移文件前校验公开配置，拒绝透过 API 地址夹带凭据或动态日志参数。
function transferAiMonitorConfig(data) {
  const config = readAiMonitorActionConfig(data)
  const error = aiMonitorPublicConfigError(config)
  if (error) throw new Error(`AI 监控配置无效，${error}`)
  if (/\{\{(?:line|keyword|time|group|route)\}\}/.test(config.baseUrl + config.model)) {
    throw new Error('AI 监控的 API 地址和模型名称不支持日志模板')
  }
  return config
}

export const LOG_AUTOMATION_EXPORT_FORMAT = 'abgi-log-keyword-automation'
export const LOG_AUTOMATION_EXPORT_VERSION = 2
export const LOG_AUTOMATION_IMPORT_MAX_BYTES = 10 * 1024 * 1024
export const LOG_AUTOMATION_IMPORT_MAX_RULES = 1000
export const LOG_AUTOMATION_IMPORT_MAX_KEYWORDS_PER_RULE = 100
export const LOG_AUTOMATION_IMPORT_MAX_ACTIONS_PER_RULE = 100
export const LOG_AUTOMATION_IMPORT_MAX_TOTAL_KEYWORDS = 5000
export const LOG_AUTOMATION_IMPORT_MAX_TOTAL_ACTIONS = 5000
export const LOG_AUTOMATION_IMPORT_MAX_DATA_LENGTH = 256 * 1024

// 关键词对象统一使用文本和匹配模式，旧字符串默认按包含匹配处理。
const normalizeKeyword = (item) => {
  if (typeof item === 'string') {
    return { keyword: item, matchMode: 'contains' }
  }
  return {
    keyword: typeof item?.keyword === 'string' ? item.keyword : '',
    matchMode: item?.matchMode === 'regex' ? 'regex' : 'contains'
  }
}

// 读取关键词文本，供冲突检查和提示文字使用。
const getKeywordText = (item) => normalizeKeyword(item).keyword

const cleanKeywords = (rule) => {
  const seen = new Set()
  return (Array.isArray(rule?.keywords) ? rule.keywords : [])
    .map(normalizeKeyword)
    .map((item) => ({ ...item, keyword: item.keyword.trim() }))
    .filter((item) => {
      if (!item.keyword || seen.has(item.keyword)) return false
      seen.add(item.keyword)
      return true
    })
}

const normalizeActionData = (data, behavior) => {
  // 导出时丢弃旧节点上的望月路径或其他参数，导入到另一台电脑时使用当地配置。
  if (MOONGAZER_BEHAVIORS.has(behavior)) return ''
  if (typeof data === 'string' || data === undefined || data === null) return data || ''
  try {
    return JSON.stringify(data)
  } catch (error) {
    return String(data)
  }
}

// 仅识别望月一次性任务，其他任务继续走通用迁移逻辑。
function readOnceArtifact(behavior, data) {
  if (behavior !== 'create_once_task_cron') return null
  try {
    const config = JSON.parse(data)
    return String(config?.name || '').trim() === MOONGAZER_ARTIFACT_TASK ? config : null
  } catch {
    if (data.includes(MOONGAZER_ARTIFACT_TASK)) throw new Error('一次性望月任务参数不是有效 JSON')
    return null
  }
}

// 内层必须是字符串，外层备注也不能使用日志模板。
function checkOnceArtifact(config) {
  if (typeof config.data !== 'string') throw new Error('望月任务内层 data 必须是 JSON 字符串')
  if (config.mark !== undefined && typeof config.mark !== 'string') throw new Error('一次性任务备注无效')
  if (/\{\{[^{}]*\}\}/.test(config.mark)) throw new Error('望月检测备注不允许使用日志模板')
  const delay = config.delay_seconds ?? config.delaySeconds
  if (!Number.isInteger(delay) || delay < 1 || delay > 31536000) throw new Error('一次性任务延迟秒数无效')
}

// 仅拆分预检可跳过已清空的损坏参数；实际导入始终严格校验。
const splitPreflight = Symbol('拆分预检')

// 单条和批量导出均在此清洗账号，每个节点只生成一次重置提示。
const cleanActions = (rule, behaviorMap, onWarning, ruleIndex) =>
  (Array.isArray(rule?.actions) ? rule.actions : []).map((action, actionIndex) => {
    const behavior = String(action?.behavior || '').trim()
    const behaviorLabel = behaviorMap.get(behavior)?.label || behavior
    const data = normalizeActionData(action?.data, behavior)
    const position = `第 ${ruleIndex + 1} 条规则的第 ${actionIndex + 1} 个${MOONGAZER_ARTIFACT_TASK}行为`
    try {
      const once = readOnceArtifact(behavior, data)
      if (once || behavior === MOONGAZER_ARTIFACT_BEHAVIOR) {
        if (once) checkOnceArtifact(once)
        const sanitized = sanitizeMoongazerArtifactForExport(once ? once.data : data, { includeMark: !once })
        if (sanitized.resetUid) onWarning(`${position}已将指定 UID 重置为全部账号`)
        const cleaned = once ? JSON.stringify({
          name: MOONGAZER_ARTIFACT_TASK, data: sanitized.data,
          delay_seconds: once.delay_seconds ?? once.delaySeconds, mark: once.mark?.trim()
        }) : sanitized.data
        return { behavior, behaviorLabel, data: cleaned }
      }
    } catch (error) {
      // 不回退到含原始账号的历史参数，保留节点并阻止错误配置直接回导。
      onWarning(`${position}参数无效，已清空检测参数：${error.message}`)
      return { behavior, behaviorLabel, data: behavior === MOONGAZER_ARTIFACT_BEHAVIOR ? '' : JSON.stringify({ name: MOONGAZER_ARTIFACT_TASK, data: '' }) }
    }
    return {
      behavior,
      behaviorLabel,
      // AI 节点每次都重新构造公开参数，明文和密文均不进入导出文件。
      data: behavior === AI_MONITOR_BEHAVIOR
        ? JSON.stringify(transferAiMonitorConfig(action.data))
        : data
    }
  })

const normalizeExportRule = (rule, behaviorMap = new Map(), onWarning = () => {}, ruleIndex = 0) => ({
  keywords: cleanKeywords(rule),
  enabled: typeof rule?.enabled === 'boolean' ? rule.enabled : false,
  actions: cleanActions(rule, behaviorMap, onWarning, ruleIndex)
})

const normalizeBehaviorCatalog = (behaviorOptions) => (Array.isArray(behaviorOptions) ? behaviorOptions : [])
  .map((item) => ({
    value: String(item?.value || '').trim(),
    label: String(item?.label || '').trim(),
    description: String(item?.description || '').trim(),
    dataPlaceholder: String(item?.dataPlaceholder || '').trim(),
    // 导出键盘行为的键目录，保证导入时可以复用后端当前支持的键名。
    keyOptions: Array.isArray(item?.keyOptions)
      ? item.keyOptions.map((option) => {
        if (typeof option === 'string') return option
        if (!option || typeof option !== 'object') return ''
        return {
          value: String(option.value ?? option.key ?? option.name ?? '').trim(),
          label: String(option.label ?? option.title ?? option.name ?? '').trim()
        }
      }).filter((option) => typeof option === 'string' ? option : option.value)
      : []
  }))
  .filter((item) => item.value)

const getUtf8ByteLength = (value) => {
  if (typeof TextEncoder !== 'undefined') {
    return new TextEncoder().encode(value).byteLength
  }
  return encodeURIComponent(value).replace(/%[0-9A-F]{2}/gi, 'x').length
}

const validateActionData = (behavior, data, actionPosition, behaviorMeta = null) => {
  const value = data.trim()
  const hasTemplate = /\{\{(?:line|keyword|time|group|route)\}\}/.test(value)
  const templateUnsafeBehaviors = new Set([
    'run_bat',
    'run_vbs',
    'delay',
    'set_volume',
    'mouse_operation',
    'keyboard_operation',
    'play_macro',
    'control_task_cron',
    'create_once_task_cron',
    'run_maa_pipeline',
    'start_multi_user',
    'logoff_multi_user',
    'restart_multi_user',
    'start_group',
    'start_oneLong',
    'AI-ask',
    'run_session_action'
  ])
  if (hasTemplate && templateUnsafeBehaviors.has(behavior)) {
    throw new Error(`${actionPosition}不允许在副作用行为中使用日志模板`)
  }
  if (hasTemplate && behavior === 'send_qq_group_at_notice') {
    const recipient = value.split('|', 1)[0].trim()
    if (!/^\d+$/.test(recipient)) {
      throw new Error(`${actionPosition}的 QQ 接收人不能使用日志模板`)
    }
  }
  if (hasTemplate) return
  if (['run_bat', 'run_vbs', 'keyboard_operation', 'play_macro', 'run_maa_pipeline', 'start_multi_user', 'logoff_multi_user', 'restart_multi_user', 'start_group', 'start_oneLong']
    .includes(behavior) && !value) {
    throw new Error(`${actionPosition}的参数不能为空`)
  }
  if (behavior === 'keyboard_operation') {
    // 键盘行为的旧字符串继续兼容，结构化 JSON 交给统一校验器检查。
    try {
      validateKeyboardAutomationData(value, behaviorMeta?.keyOptions || [])
    } catch (error) {
      throw new Error(`${actionPosition}${error?.message || '键盘编排参数无效'}`)
    }
  }
  if (behavior === 'run_maa_pipeline') {
    if (value.startsWith('{')) {
      let config
      try {
        config = JSON.parse(value)
      } catch (error) {
        throw new Error(`${actionPosition}的 Maa Pipeline 参数不是有效 JSON`)
      }
      if (!config || typeof config !== 'object' || Array.isArray(config)) {
        throw new Error(`${actionPosition}的 Maa Pipeline 参数必须是对象`)
      }
      const controller = String(config.controller || config.targetType || (config.adbAddress ? 'adb' : 'win32')).trim().toLowerCase()
      if (!['win32', 'adb'].includes(controller)) {
        throw new Error(`${actionPosition}的 Maa 控制方式无效`)
      }
      if (!String(config.pipeline || config.file || '').trim()) {
        throw new Error(`${actionPosition}需要选择 Maa Pipeline 文件`)
      }
    } else {
      const normalized = value.replaceAll('，', ',')
      const parts = (normalized.includes('|')
        ? normalized.split('|')
        : normalized.includes(',')
          ? normalized.split(',')
          : normalized.split(/\s+/))
        .map(item => item.trim())
        .filter(Boolean)
      if (parts.length < 2 || parts.length > 3) {
        throw new Error(`${actionPosition}的旧版 Maa 参数应为“窗口标题|Pipeline文件|Entry”`)
      }
    }
  }
  if (behavior === 'run_session_action') {
    if (!value) {
      throw new Error(`${actionPosition}的会话程序参数不能为空`)
    }
    let config
    try {
      config = JSON.parse(value)
    } catch (error) {
      throw new Error(`${actionPosition}的会话程序参数不是有效 JSON`)
    }
    if (!config || typeof config !== 'object' || Array.isArray(config)) {
      throw new Error(`${actionPosition}的会话程序参数必须是对象`)
    }
    const unknownKeys = Object.keys(config).filter((key) => !['profileId', 'actionId'].includes(key))
    if (unknownKeys.length) {
      throw new Error(`${actionPosition}的会话程序参数包含未知字段`)
    }
    if (!String(config.profileId || '').trim() || !String(config.actionId || '').trim()) {
      throw new Error(`${actionPosition}需要选择 RDP 档案和动作模板`)
    }
  }
  if (['run_bat', 'run_vbs'].includes(behavior)) {
    const extension = behavior === 'run_bat' ? /\.bat$/i : /\.vbs$/i
    const localPath = /^(?:[A-Za-z]:[\\/]|\\\\).+/.test(value)
    if (!localPath || !extension.test(value) || /[\0\r\n&|<>^]/.test(value)) {
      throw new Error(`${actionPosition}必须是不含命令控制字符的 ${behavior === 'run_bat' ? '.bat' : '.vbs'} 文件路径`)
    }
  }
  if (behavior === 'delay' && (!/^[1-9]\d*$/.test(value) || Number(value) > 86400)) {
    throw new Error(`${actionPosition}的延迟秒数应为 1-86400 的整数`)
  }
  if (behavior === 'set_volume' && (!/^\d+$/.test(value) || Number(value) > 100)) {
    throw new Error(`${actionPosition}的音量值应为 0-100 的整数`)
  }
  if (behavior === 'mouse_operation') {
    const parts = value.split('-')
    const valid = parts.length === 4 && /^-?\d+$/.test(parts[0]) && /^-?\d+$/.test(parts[1]) &&
      ['左', '右'].includes(parts[2]) && ['单击', '双击'].includes(parts[3])
    if (!valid) {
      throw new Error(`${actionPosition}的鼠标参数应为“x-y-左/右-单击/双击”`)
    }
  }
}

export const createLogAutomationExport = (rules, behaviorOptions, now = new Date(), options = {}) => {
  const behaviorCatalog = normalizeBehaviorCatalog(behaviorOptions)
  const behaviorMap = new Map(behaviorCatalog.map((item) => [item.value, item]))
  const warnings = []
  let warningCount = 0
  const addWarning = (warning) => {
    warningCount += 1
    if (warnings.length < 20) warnings.push(warning)
  }
  if (!behaviorCatalog.length && (Array.isArray(rules) ? rules : []).length) {
    addWarning('行为目录未加载，导入前需要重新校验行为标识')
  }
  // 复用已清洗的规则，避免重复解析与重复警告。
  const exportedRules = (Array.isArray(rules) ? rules : []).map((rule, index) => {
    const rawKeywords = Array.isArray(rule?.keywords) ? rule.keywords.map(getKeywordText) : []
    const normalized = normalizeExportRule(rule, behaviorMap, addWarning, index)
    const { keywords, actions } = normalized
    if (!keywords.length) {
      addWarning(`第 ${index + 1} 条规则没有可导出的关键词`)
    }
    if (!actions.length) {
      addWarning(`第 ${index + 1} 条规则没有可导出的行为节点`)
    }
    if (typeof rule?.enabled !== 'boolean') {
      addWarning(`第 ${index + 1} 条规则的启用状态不是布尔值，已按停用导出`)
    }
    if (actions.some((action) => !action.behavior)) {
      addWarning(`第 ${index + 1} 条规则包含空行为节点`)
    }
    if (rawKeywords.length !== keywords.length || rawKeywords.some((keyword) => keyword !== keyword.trim())) {
      addWarning(`第 ${index + 1} 条规则存在重复或空白关键词，已在导出时规范化`)
    }
    if (keywords.length > LOG_AUTOMATION_IMPORT_MAX_KEYWORDS_PER_RULE) {
      addWarning(`第 ${index + 1} 条规则包含 ${keywords.length} 个关键词，超过普通导入上限 ${LOG_AUTOMATION_IMPORT_MAX_KEYWORDS_PER_RULE}；仅版本化导出文件可在文件大小允许时回导`)
    }
    if (actions.length > LOG_AUTOMATION_IMPORT_MAX_ACTIONS_PER_RULE) {
      addWarning(`第 ${index + 1} 条规则包含 ${actions.length} 个行为节点，超过普通导入上限 ${LOG_AUTOMATION_IMPORT_MAX_ACTIONS_PER_RULE}；仅版本化导出文件可在文件大小允许时回导`)
    }
    ;(Array.isArray(rule?.actions) ? rule.actions : []).forEach((action, actionIndex) => {
      // 望月动作的历史参数会在导出文件中清空，提示中也无需展示其原值。
      if (MOONGAZER_BEHAVIORS.has(actions[actionIndex].behavior)) {
        if (action?.data != null && action.data !== '') addWarning(`第 ${index + 1} 条规则的第 ${actionIndex + 1} 个望月行为已忽略旧参数`)
        return
      }
      if (action?.data !== undefined && action?.data !== null && typeof action.data !== 'string') {
        addWarning(`第 ${index + 1} 条规则第 ${actionIndex + 1} 个参数不是字符串，已转为 JSON 文本`)
      }
      const data = normalizeActionData(action?.data)
      if (getUtf8ByteLength(data) > LOG_AUTOMATION_IMPORT_MAX_DATA_LENGTH) {
        addWarning(`第 ${index + 1} 条规则第 ${actionIndex + 1} 个参数超过普通导入上限 256 KB；仅版本化导出文件可在文件大小允许时回导`)
      }
    })
    return normalized
  })

  if (exportedRules.length > LOG_AUTOMATION_IMPORT_MAX_RULES) {
    addWarning(`规则数量超过单次导入上限 ${LOG_AUTOMATION_IMPORT_MAX_RULES}，请分批导入`)
  }
  const totalKeywords = exportedRules.reduce((total, rule) => total + rule.keywords.length, 0)
  const totalActions = exportedRules.reduce((total, rule) => total + rule.actions.length, 0)
  if (totalKeywords > LOG_AUTOMATION_IMPORT_MAX_TOTAL_KEYWORDS) {
    addWarning(`关键词数量超过单次导入上限 ${LOG_AUTOMATION_IMPORT_MAX_TOTAL_KEYWORDS}，请分批导入`)
  }
  if (totalActions > LOG_AUTOMATION_IMPORT_MAX_TOTAL_ACTIONS) {
    addWarning(`行为节点数量超过单次导入上限 ${LOG_AUTOMATION_IMPORT_MAX_TOTAL_ACTIONS}，请分批导入`)
  }
  if (options.validate !== false) {
    exportedRules.forEach((rule, index) => {
      try {
        parseLogAutomationImport(JSON.stringify({
          format: LOG_AUTOMATION_EXPORT_FORMAT,
          version: LOG_AUTOMATION_EXPORT_VERSION,
          rules: [rule]
        }), behaviorOptions, { enforceLimits: false })
      } catch (error) {
        addWarning(`第 ${index + 1} 条规则无法直接导入：${error.message}`)
      }
    })
    try {
      parseLogAutomationImport(JSON.stringify({
        format: LOG_AUTOMATION_EXPORT_FORMAT,
        version: LOG_AUTOMATION_EXPORT_VERSION,
        rules: exportedRules
      }), behaviorOptions, { enforceLimits: false })
    } catch (error) {
      if (error.message.includes('同时出现在')) {
        addWarning(`导出文件存在跨规则重复关键词：${error.message}`)
      }
    }
  }

  const behaviorCountMap = new Map()
  exportedRules.forEach((rule) => {
    rule.actions.forEach((action) => {
      behaviorCountMap.set(action.behavior, (behaviorCountMap.get(action.behavior) || 0) + 1)
    })
  })

  return {
    format: LOG_AUTOMATION_EXPORT_FORMAT,
    version: LOG_AUTOMATION_EXPORT_VERSION,
    exportedAt: new Date(now).toISOString(),
    summary: {
      ruleCount: exportedRules.length,
      enabledRuleCount: exportedRules.filter((rule) => rule.enabled).length,
      keywordCount: exportedRules.reduce((total, rule) => total + rule.keywords.length, 0),
      actionCount: exportedRules.reduce((total, rule) => total + rule.actions.length, 0),
      behaviorCounts: [...behaviorCountMap.entries()].map(([behavior, count]) => ({
        behavior,
        label: behaviorMap.get(behavior)?.label || behavior,
        count
      }))
    },
    behaviorCatalog,
    warnings,
    warningCount,
    warningsTruncated: warningCount > warnings.length,
    rules: exportedRules
  }
}

export const createLogAutomationRuleExport = (rule, behaviorOptions, now = new Date()) =>
  createLogAutomationExport([rule], behaviorOptions, now)

export const splitLogAutomationExports = (rules, behaviorOptions, now = new Date()) => {
  const sourceRules = Array.isArray(rules) ? rules : []
  if (!sourceRules.length) return [createLogAutomationExport(sourceRules, behaviorOptions, now)]

  const behaviorCatalog = normalizeBehaviorCatalog(behaviorOptions)
  const behaviorMap = new Map(behaviorCatalog.map((item) => [item.value, item]))
  const normalizedRules = sourceRules.map((rule) => normalizeExportRule(rule, behaviorMap))

  // A duplicate keyword cannot be made safe by putting the rules in different
  // files: importing those files one by one would bypass the per-file check.
  const keywordOwners = new Map()
  normalizedRules.forEach((rule, ruleIndex) => {
    rule.keywords.forEach((keywordItem) => {
      const keyword = getKeywordText(keywordItem)
      if (keywordOwners.has(keyword)) {
        throw new Error(
          `无法拆分导出：关键词“${keyword}”同时出现在第 ${keywordOwners.get(keyword)} 条和第 ${ruleIndex + 1} 条规则中，请先合并或删除重复关键词`
        )
      }
      keywordOwners.set(keyword, ruleIndex + 1)
    })
  })

  // Validate each rule independently before splitting. Otherwise a single
  // oversized/invalid rule could become a part that the importer rejects.
  normalizedRules.forEach((rule, ruleIndex) => {
    try {
      parseLogAutomationImport(JSON.stringify({
        format: LOG_AUTOMATION_EXPORT_FORMAT,
        version: LOG_AUTOMATION_EXPORT_VERSION,
        rules: [rule]
      }), behaviorOptions, { enforceLimits: false, strictActionData: false, [splitPreflight]: true })
    } catch (error) {
      throw new Error(`第 ${ruleIndex + 1} 条规则无法拆分导出：${error.message}`)
    }
  })

  const chunks = []
  let currentRules = []
  let currentKeywordCount = 0
  let currentActionCount = 0
  let currentEstimatedBytes = 0
  // Keep a generous margin for envelope metadata and warning text. Each
  // finalized chunk is checked against the exact serialized byte length below.
  const estimatedBaseBytes = getUtf8ByteLength(JSON.stringify(
    createLogAutomationExport([], behaviorOptions, now, { validate: false })
  )) + 64 * 1024

  const flush = () => {
    if (!currentRules.length) return
    chunks.push(currentRules)
    currentRules = []
    currentKeywordCount = 0
    currentActionCount = 0
    currentEstimatedBytes = 0
  }

  normalizedRules.forEach((normalizedRule, index) => {
    const keywordCount = normalizedRule.keywords.length
    const actionCount = normalizedRule.actions.length
    const ruleBytes = getUtf8ByteLength(JSON.stringify(normalizedRule)) + 2
    const exceedsCounts = currentRules.length > 0 && (
      currentRules.length + 1 > LOG_AUTOMATION_IMPORT_MAX_RULES ||
      currentKeywordCount + keywordCount > LOG_AUTOMATION_IMPORT_MAX_TOTAL_KEYWORDS ||
      currentActionCount + actionCount > LOG_AUTOMATION_IMPORT_MAX_TOTAL_ACTIONS
    )
    const exceedsBytes = currentRules.length > 0 &&
      estimatedBaseBytes + currentEstimatedBytes + ruleBytes > LOG_AUTOMATION_IMPORT_MAX_BYTES * 0.8
    if (exceedsCounts || exceedsBytes) {
      flush()
    }
    currentRules.push(sourceRules[index])
    currentKeywordCount += keywordCount
    currentActionCount += actionCount
    currentEstimatedBytes += ruleBytes
  })
  flush()

  const getParts = () => chunks.map((chunk, index) => {
    const exported = createLogAutomationExport(chunk, behaviorOptions, now)
    return {
      ...exported,
      part: {
        index: index + 1,
        total: chunks.length
      }
    }
  })

  // The estimate above avoids serializing every candidate while filling a
  // chunk. Correct any unexpected envelope overhead by moving trailing rules
  // into the next chunk, then verify the exact final size.
  let parts = getParts()
  for (let index = 0; index < chunks.length; index += 1) {
    const size = getUtf8ByteLength(JSON.stringify(parts[index], null, 2))
    if (size <= LOG_AUTOMATION_IMPORT_MAX_BYTES) continue
    if (chunks[index].length === 1) {
      throw new Error(
        `第 ${sourceRules.indexOf(chunks[index][0]) + 1} 条规则导出文件超过 ${Math.floor(LOG_AUTOMATION_IMPORT_MAX_BYTES / 1024 / 1024)} MB，无法拆分`
      )
    }
    const movedRule = chunks[index].pop()
    if (!chunks[index + 1]) chunks.splice(index + 1, 0, [])
    chunks[index + 1].unshift(movedRule)
    parts = getParts()
    index -= 1
  }

  parts.forEach((part, index) => {
    const size = getUtf8ByteLength(JSON.stringify(part, null, 2))
    if (size > LOG_AUTOMATION_IMPORT_MAX_BYTES) {
      throw new Error(`第 ${index + 1} 个导出文件超过 ${Math.floor(LOG_AUTOMATION_IMPORT_MAX_BYTES / 1024 / 1024)} MB`)
    }
  })
  return parts
}

const readImportRules = (data) => {
  if (Array.isArray(data)) return data
  if (!data || typeof data !== 'object') {
    throw new Error('导入文件的根节点必须是对象或规则数组')
  }
  if (data.format !== undefined && data.format !== LOG_AUTOMATION_EXPORT_FORMAT) {
    throw new Error('不是日志编排导出文件')
  }
  if (data.format === LOG_AUTOMATION_EXPORT_FORMAT && ![1, LOG_AUTOMATION_EXPORT_VERSION].includes(data.version)) {
    throw new Error(`暂不支持版本 ${String(data.version ?? '未知')} 的日志编排文件`)
  }
  if (Array.isArray(data.rules)) return data.rules
  if (Array.isArray(data.keywords) && Array.isArray(data.actions)) return [data]
  throw new Error('导入文件中缺少 rules 数组')
}

export const parseLogAutomationImport = (text, supportedBehaviors = [], options = {}) => {
  const enforceLimits = options.enforceLimits !== false
  const strictActionData = options.strictActionData !== false
  const reportActionWarning = (warning) => {
    if (typeof options.onWarning === 'function') {
      options.onWarning(warning)
    }
  }
  let data
  try {
    data = JSON.parse(String(text || '').replace(/^\uFEFF/, ''))
  } catch (error) {
    throw new Error('文件不是有效的 JSON')
  }

  const rawRules = readImportRules(data)
  const isVersionedExport = !Array.isArray(data) &&
    data?.format === LOG_AUTOMATION_EXPORT_FORMAT &&
    [1, LOG_AUTOMATION_EXPORT_VERSION].includes(data?.version)
  const allowOversizedExport = options.allowOversizedExport === true && isVersionedExport
  const enforceRuleLimits = enforceLimits && !allowOversizedExport
  const enforceDataLimit = enforceLimits && !allowOversizedExport
  if (!rawRules.length) {
    throw new Error('导入文件中没有规则')
  }
  if (enforceLimits && rawRules.length > LOG_AUTOMATION_IMPORT_MAX_RULES) {
    throw new Error(`单次最多导入 ${LOG_AUTOMATION_IMPORT_MAX_RULES} 条规则`)
  }
  const supportedCatalog = Array.isArray(supportedBehaviors) ? supportedBehaviors : []
  const supportedSet = new Set(
    supportedCatalog
      .map((item) => typeof item === 'string' ? item : item?.value)
      .map((value) => String(value || '').trim())
      .filter(Boolean)
  )
  const behaviorMap = new Map(
    supportedCatalog
      .filter((item) => item && typeof item === 'object' && !Array.isArray(item))
      .map((item) => [String(item.value || '').trim(), item])
      .filter(([value]) => value)
  )
  const allKeywords = new Map()
  let totalKeywords = 0
  let totalActions = 0

  return rawRules.map((rule, ruleIndex) => {
    const position = `第 ${ruleIndex + 1} 条规则`
    if (!rule || typeof rule !== 'object' || Array.isArray(rule)) {
      throw new Error(`${position}格式无效`)
    }
    if (typeof rule.enabled !== 'boolean') {
      throw new Error(`${position}的 enabled 必须是布尔值`)
    }
    if (!Array.isArray(rule.keywords) || !rule.keywords.length) {
      throw new Error(`${position}至少需要一个关键词`)
    }
    if (rule.keywords.length > LOG_AUTOMATION_IMPORT_MAX_KEYWORDS_PER_RULE) {
      const warning = `${position}包含 ${rule.keywords.length} 个关键词，超过普通导入上限 ${LOG_AUTOMATION_IMPORT_MAX_KEYWORDS_PER_RULE}`
      if (enforceRuleLimits) throw new Error(`${position}最多支持 ${LOG_AUTOMATION_IMPORT_MAX_KEYWORDS_PER_RULE} 个关键词`)
      reportActionWarning(warning)
    }
    if (!Array.isArray(rule.actions) || !rule.actions.length) {
      throw new Error(`${position}至少需要一个行为节点`)
    }
    if (rule.actions.length > LOG_AUTOMATION_IMPORT_MAX_ACTIONS_PER_RULE) {
      const warning = `${position}包含 ${rule.actions.length} 个行为节点，超过普通导入上限 ${LOG_AUTOMATION_IMPORT_MAX_ACTIONS_PER_RULE}`
      if (enforceRuleLimits) throw new Error(`${position}最多支持 ${LOG_AUTOMATION_IMPORT_MAX_ACTIONS_PER_RULE} 个行为节点`)
      reportActionWarning(warning)
    }

    const localKeywords = new Set()
    const keywords = rule.keywords.map((item, keywordIndex) => {
      const normalizedKeyword = normalizeKeyword(item)
      const keyword = normalizedKeyword.keyword.trim()
      const rawMode = typeof item === 'object' && item !== null && item.matchMode !== undefined
        ? String(item.matchMode).trim().toLowerCase()
        : 'contains'
      if (!keyword) {
        throw new Error(`${position}的第 ${keywordIndex + 1} 个关键词为空`)
      }
      if ([...keyword].length > 255) {
        throw new Error(`${position}的关键词“${keyword.slice(0, 20)}...”超过 255 个字符`)
      }
      if (!['contains', 'regex'].includes(rawMode)) {
        throw new Error(`${position}的第 ${keywordIndex + 1} 个关键词匹配模式无效`)
      }
      if (localKeywords.has(keyword)) {
        throw new Error(`${position}包含重复关键词“${keyword}”`)
      }
      if (allKeywords.has(keyword)) {
        throw new Error(`关键词“${keyword}”同时出现在第 ${allKeywords.get(keyword)} 条和第 ${ruleIndex + 1} 条规则中`)
      }
      localKeywords.add(keyword)
      allKeywords.set(keyword, ruleIndex + 1)
      return {
        keyword,
        matchMode: rawMode
      }
    })

    const actions = rule.actions.map((action, actionIndex) => {
      const actionPosition = `${position}的第 ${actionIndex + 1} 个行为`
      if (!action || typeof action !== 'object' || Array.isArray(action)) {
        throw new Error(`${actionPosition}格式无效`)
      }
      if (typeof action.behavior !== 'string' || !action.behavior.trim()) {
        throw new Error(`${actionPosition}缺少 behavior`)
      }
      const behavior = action.behavior.trim()
      if (behavior.length > 64) {
        throw new Error(`${actionPosition}的 behavior 超过 64 个字符`)
      }
      if (supportedSet.size && !supportedSet.has(behavior)) {
        throw new Error(`${actionPosition}“${behavior}”在当前版本中不可用`)
      }
      if (action.data !== undefined && action.data !== null && typeof action.data !== 'string') {
        throw new Error(`${actionPosition}的 data 必须是字符串`)
      }
      const data = action.data || ''
      if (getUtf8ByteLength(data) > LOG_AUTOMATION_IMPORT_MAX_DATA_LENGTH) {
        const warning = `${actionPosition}的 data 超过普通导入上限 256 KB`
        if (enforceDataLimit) throw new Error(`${actionPosition}的 data 不能超过 256 KB`)
        reportActionWarning(warning)
      }
      // 旧文件可能包含另一台机器的目录；导入预览给出提示，保存时仅提交动作本身。
      if (MOONGAZER_BEHAVIORS.has(behavior)) {
        if (data) reportActionWarning(`${actionPosition}使用本机保存的望月项目目录，已忽略文件中的参数`)
        return { behavior, data: '' }
      }
      // 胚子检测行为使用独立 JSON 契约，阻止未知字段和日志模板进入规则。
      if (!options[splitPreflight] && behavior === MOONGAZER_ARTIFACT_BEHAVIOR) {
        const error = validateMoongazerArtifactJson(data, { allowMark: true })
        if (error) throw new Error(`${actionPosition}${error}`)
        return { behavior, data }
      }
      // 一次性胚子任务的内层 data 不允许包含备注字段。
      if (!options[splitPreflight] && behavior === 'create_once_task_cron') {
        const onceConfig = readOnceArtifact(behavior, data)
        if (onceConfig) {
          checkOnceArtifact(onceConfig)
          const error = validateMoongazerArtifactJson(onceConfig.data, { allowMark: false })
          if (error) throw new Error(`${actionPosition}${error}`)
        }
      }
      // 导入仅向后端提交公开配置，即使文件附带其他字段也不会成为节点凭据。
      if (behavior === AI_MONITOR_BEHAVIOR) {
        return { behavior, aiMonitor: transferAiMonitorConfig(data) }
      }
      try {
        validateActionData(behavior, data, actionPosition, behaviorMap.get(behavior))
        if (behavior === 'control_task_cron') {
          const parts = data.split('|').map((part) => part.trim())
          const operation = parts[parts.length - 1]
          const parsedId = Number(parts[0])
          const currentFormat = parts.length === 2 && /^\d+$/.test(parts[0]) &&
            Number.isSafeInteger(parsedId) && parsedId > 0
          const legacyFormat = parts.length === 3 && Boolean(parts[0])
          const validOperation = ['启动', '开启', '恢复', '关闭', '暂停', '停止'].includes(operation)
          if (!validOperation || (!currentFormat && !legacyFormat)) {
            throw new Error(`${actionPosition}的定时任务参数应为“任务 ID|启动/关闭”`)
          }
        }
      } catch (error) {
        if (strictActionData) throw error
        reportActionWarning(error?.message || `${actionPosition}的参数需要复核`)
      }
      return {
        behavior,
        data
      }
    })

    totalKeywords += keywords.length
    totalActions += actions.length
    if (enforceLimits && totalKeywords > LOG_AUTOMATION_IMPORT_MAX_TOTAL_KEYWORDS) {
      throw new Error(`单次最多导入 ${LOG_AUTOMATION_IMPORT_MAX_TOTAL_KEYWORDS} 个关键词`)
    }
    if (enforceLimits && totalActions > LOG_AUTOMATION_IMPORT_MAX_TOTAL_ACTIONS) {
      throw new Error(`单次最多导入 ${LOG_AUTOMATION_IMPORT_MAX_TOTAL_ACTIONS} 个行为节点`)
    }

    return {
      keywords,
      // 导入文件没有本机凭据，包含 AI 监控的规则须在编辑器补全 Key 后启用。
      enabled: rule.enabled && !actions.some(action => action.behavior === AI_MONITOR_BEHAVIOR),
      actions
    }
  })
}

export const parseLogAutomationRuleImport = (text, supportedBehaviors = [], options = {}) => {
  const rules = parseLogAutomationImport(text, supportedBehaviors, options)
  if (rules.length !== 1) {
    throw new Error('单条规则导入文件必须且只能包含 1 条规则')
  }
  return rules
}

export const planLogAutomationImport = (importRules, existingRules) => {
  const existingKeywordOwners = new Map()
  ;(Array.isArray(existingRules) ? existingRules : []).forEach((rule, index) => {
    const owner = {
      id: Number(rule?.id) || 0,
      index,
      enabled: Boolean(rule?.enabled),
      keywords: cleanKeywords(rule)
    }
    owner.keywords.forEach((keywordItem) => {
      const keyword = getKeywordText(keywordItem)
      const owners = existingKeywordOwners.get(keyword) || []
      owners.push(owner)
      existingKeywordOwners.set(keyword, owners)
    })
  })
  const createRules = []
  const skippedRules = []

  ;(Array.isArray(importRules) ? importRules : []).forEach((rule, index) => {
    const conflicts = cleanKeywords(rule).filter((keywordItem) => existingKeywordOwners.has(getKeywordText(keywordItem)))
    if (conflicts.length) {
      const matchedRuleMap = new Map()
      conflicts.forEach((keywordItem) => {
        const keyword = getKeywordText(keywordItem)
        ;(existingKeywordOwners.get(keyword) || []).forEach((owner) => {
          const match = matchedRuleMap.get(owner.index) || {
            ...owner,
            conflictingKeywords: []
          }
          match.conflictingKeywords.push(keywordItem)
          matchedRuleMap.set(owner.index, match)
        })
      })
      skippedRules.push({
        index,
        rule,
        conflicts,
        existingRules: [...matchedRuleMap.values()]
      })
      return
    }
    createRules.push(rule)
  })

  return { createRules, skippedRules }
}

export const createLogAutomationFileStamp = (date = new Date()) => {
  const value = new Date(date)
  const pad = (part) => String(part).padStart(2, '0')
  return [
    value.getFullYear(),
    pad(value.getMonth() + 1),
    pad(value.getDate()),
    '-',
    pad(value.getHours()),
    pad(value.getMinutes()),
    pad(value.getSeconds())
  ].join('')
}
