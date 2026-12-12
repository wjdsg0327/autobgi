// 值班表、手动执行和日志联动共用后端注册的任务类型。
export const AI_MONITOR_TASK = 'AI监控'

// 供用户连同游戏截图发给外部聊天 AI，只生成针对当前截图的增量嘱托。
export const aiMonitorNotePromptTemplate = `请查看我提供的原神游戏截图，根据我补充的要求，生成可直接粘贴到「AI 监控」任务「备注」中的增量嘱托。

系统已经内置状态判定、动作白名单和安全拦截规则，请不要复述这些通用规则，也不要输出 JSON、代码块或解释。只针对截图里可见的具体画面、弹窗或按钮，输出 1～3 句中文纯文本，150 字以内；没有明确特殊要求时请直接说明应人工处理。

按我的要求说明将该画面忽略为 normal、提醒为 error / uncertain、重试为 recoverable_error，或写清需要点击的具体目标按钮。

我的补充要求：【请填写希望忽略、提醒或处理的具体画面】`

// 默认交由服务端模型决定。其余选项对应兼容接口的 reasoning_effort 值。
export const aiMonitorThinkingOptions = [
  { value: 'default', label: '模型默认' },
  { value: 'none', label: '关闭思考' },
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' }
]

// 只从公开字段恢复草稿；新密钥仅在用户主动输入的这次编辑中存在。
export function aiMonitorDraft(saved) {
  return {
    baseUrl: saved?.baseUrl || '',
    model: saved?.model || '',
    thinkingMode: saved?.thinkingMode || 'default',
    apiKey: ''
  }
}

// 编辑时忽略无意义的末尾斜杠，其他地址变更都必须同时替换密钥。
const normalizeBaseUrl = value => String(value || '').trim().replace(/\/+$/, '')

export function canKeepAiMonitorKey(draft, saved) {
  return Boolean(saved?.hasApiKey && normalizeBaseUrl(draft.baseUrl) === normalizeBaseUrl(saved.baseUrl))
}

// 值班表、日志节点和规则导入共用公开字段校验，导入时无需密钥。
export function aiMonitorPublicConfigError(draft) {
  const baseUrl = normalizeBaseUrl(draft.baseUrl)
  try {
    const url = new URL(baseUrl)
    if (!['http:', 'https:'].includes(url.protocol) || !url.hostname || url.username || url.password || /[?#]/.test(baseUrl)) {
      return '请填写不含凭据、查询参数和片段的 HTTP 或 HTTPS API 地址'
    }
  } catch {
    return '请输入完整的模型 API 地址，例如 https://example.com/v1'
  }
  if (!draft.model.trim() || /[\r\n]/.test(draft.model.trim())) return '请填写单行的视觉模型名称'
  if (!aiMonitorThinkingOptions.some(option => option.value === draft.thinkingMode)) return '请选择思考模式'
  return ''
}

// 提交时校验本次输入的密钥，只有原地址可沿用已保存的凭据。
export function aiMonitorDraftError(draft, saved) {
  const configError = aiMonitorPublicConfigError(draft)
  if (configError) return configError
  if (!draft.apiKey.trim() && !canKeepAiMonitorKey(draft, saved)) {
    return saved?.hasApiKey ? '修改 API 地址时请重新填写 API Key' : '请输入 API Key'
  }
  return ''
}

// 空白密钥省略，更新任务的其他字段时由服务端保留原值。
export function aiMonitorPayload(draft) {
  const config = {
    baseUrl: normalizeBaseUrl(draft.baseUrl),
    model: draft.model.trim(),
    thinkingMode: draft.thinkingMode
  }
  const apiKey = draft.apiKey.trim()
  if (apiKey) config.apiKey = apiKey
  return config
}

// 任务卡片展示公开配置和密钥是否已保存，避免 JSON 参数进入标题或悬浮提示。
export function aiMonitorSummary(saved) {
  if (!saved?.model) return '模型未配置，请编辑任务'
  const mode = aiMonitorThinkingOptions.find(option => option.value === saved.thinkingMode)
  return `${saved.model} · ${saved.baseUrl} · 思考模式：${mode?.label || '模型默认'} · ${saved.hasApiKey ? 'Key 已配置' : 'Key 未配置'}`
}
