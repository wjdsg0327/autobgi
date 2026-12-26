import { maskRoleUID } from './mysPrivacy.js'

// 望月今日胚子检测在值班表与日志编排之间共用任务名和行为标识。
export const MOONGAZER_ARTIFACT_TASK = '望月今日胚子检测'
export const MOONGAZER_ARTIFACT_BEHAVIOR = 'moongazer_today_artifacts'

// 统一提供允许选择的五星副词条和四档最低值。
export const MOONGAZER_ARTIFACT_SUBSTATS = [
  { key: 'hp_', label: '生命值%', values: [4.1, 4.7, 5.3, 5.8], percent: true },
  { key: 'atk_', label: '攻击力%', values: [4.1, 4.7, 5.3, 5.8], percent: true },
  { key: 'def_', label: '防御力%', values: [5.1, 5.8, 6.6, 7.3], percent: true },
  { key: 'eleMas', label: '元素精通', values: [16, 19, 21, 23], percent: false },
  { key: 'enerRech_', label: '元素充能效率', values: [4.5, 5.2, 5.8, 6.5], percent: true },
  { key: 'critRate_', label: '暴击率', values: [2.7, 3.1, 3.5, 3.9], percent: true },
  { key: 'critDMG_', label: '暴击伤害', values: [5.4, 6.2, 7.0, 7.8], percent: true }
]

// 对象输入和 JSON 解码后的备注也要检查模板。
const hasTemplate = text => /\{\{[^{}]*\}\}/.test(text)

// 创建默认草稿，同时只复制契约允许的字段。
export const createMoongazerArtifactDraft = (options = {}) => ({
  uid: options?.uid ?? 0,
  substats: Array.isArray(options?.substats)
    ? options.substats.map(item => ({ key: item?.key, minValue: item?.minValue }))
    : [],
  mark: typeof options?.mark === 'string' ? options.mark : ''
})

// 解析并严格校验 JSON 对象、字段、日志模板和副词条档位。
export const parseMoongazerArtifactConfig = (raw, { allowMark = false } = {}) => {
  let config = raw
  if (typeof raw === 'string') {
    if (hasTemplate(raw)) return { draft: createMoongazerArtifactDraft(), error: '望月胚子参数不允许使用日志模板' }
    try {
      config = JSON.parse(raw)
    } catch {
      return { draft: createMoongazerArtifactDraft(), error: '望月胚子参数不是有效 JSON' }
    }
  }
  if (!config || typeof config !== 'object' || Array.isArray(config)) {
    return { draft: createMoongazerArtifactDraft(), error: '望月胚子参数必须是对象' }
  }
  const allowed = allowMark ? ['uid', 'substats', 'mark'] : ['uid', 'substats']
  if (Object.keys(config).some(key => !allowed.includes(key))) {
    return { draft: createMoongazerArtifactDraft(), error: '望月胚子参数包含未知字段' }
  }
  if (!Number.isSafeInteger(config.uid) || config.uid < 0) {
    return { draft: createMoongazerArtifactDraft(), error: '望月胚子 UID 必须是非负整数' }
  }
  if (!Array.isArray(config.substats) || !config.substats.length) {
    return { draft: createMoongazerArtifactDraft({ uid: config.uid }), error: '至少选择 1 个副词条' }
  }
  const seen = new Set()
  for (const item of config.substats) {
    if (!item || typeof item !== 'object' || Array.isArray(item) || Object.keys(item).some(key => !['key', 'minValue'].includes(key))) {
      return { draft: createMoongazerArtifactDraft({ uid: config.uid }), error: '副词条参数格式无效' }
    }
    const definition = MOONGAZER_ARTIFACT_SUBSTATS.find(entry => entry.key === item.key)
    if (!definition) return { draft: createMoongazerArtifactDraft({ uid: config.uid }), error: '包含不支持的副词条' }
    if (seen.has(item.key)) return { draft: createMoongazerArtifactDraft({ uid: config.uid }), error: '副词条不能重复' }
    if (!definition.values.includes(item.minValue)) return { draft: createMoongazerArtifactDraft({ uid: config.uid }), error: `${definition.label}最低档位无效` }
    seen.add(item.key)
  }
  if ('mark' in config && (!allowMark || typeof config.mark !== 'string')) {
    return { draft: createMoongazerArtifactDraft({ uid: config.uid }), error: '备注字段无效' }
  }
  if (hasTemplate(config.mark)) return { draft: createMoongazerArtifactDraft(), error: '望月胚子参数不允许使用日志模板' }
  return {
    draft: createMoongazerArtifactDraft({ uid: config.uid, substats: config.substats, mark: allowMark ? config.mark?.trim() || '' : '' }),
    error: ''
  }
}

// 校验表单草稿，避免序列化任何非法或不完整条件。
export const validateMoongazerArtifactDraft = draft => parseMoongazerArtifactConfig(draft, { allowMark: true }).error

// 校验调用方提供的 JSON 参数并返回可直接展示的错误文案。
export const validateMoongazerArtifactJson = (raw, options = {}) => parseMoongazerArtifactConfig(raw, options).error

// 序列化为稳定字段顺序的标准 JSON 字符串。
export const serializeMoongazerArtifactConfig = (draft, { includeMark = false } = {}) => {
  const value = { uid: draft?.uid ?? 0, substats: Array.isArray(draft?.substats) ? draft.substats.map(item => ({ key: item.key, minValue: item.minValue })) : [] }
  if (includeMark && typeof draft?.mark === 'string' && draft.mark.trim()) value.mark = draft.mark.trim()
  return JSON.stringify(value)
}

// 将配置转为脱敏且便于阅读的条件摘要。
export const formatMoongazerArtifactSummary = (raw, { includeMark = false } = {}) => {
  const { draft, error } = parseMoongazerArtifactConfig(raw, { allowMark: includeMark })
  if (error) return `望月胚子参数无效：${error}`
  const uid = draft.uid === 0 ? '全部账号' : `UID ${maskRoleUID(draft.uid)}`
  const conditions = draft.substats.map(item => {
    const definition = MOONGAZER_ARTIFACT_SUBSTATS.find(entry => entry.key === item.key)
    return `${definition.label} ≥ ${item.minValue}${definition.percent ? '%' : ''}`
  })
  const mark = includeMark && draft.mark ? ` · 备注：${draft.mark}` : ''
  return `${uid} · ${conditions.join(' 且 ')}${mark}`
}

// 导出迁移文件时抹除机器专属账号 UID，保留检测条件和允许的备注。
export const sanitizeMoongazerArtifactForExport = (raw, { includeMark = false } = {}) => {
  const { draft, error } = parseMoongazerArtifactConfig(raw, { allowMark: includeMark })
  if (error) throw new Error(error)
  const originalUid = draft.uid
  return {
    data: serializeMoongazerArtifactConfig({ ...draft, uid: 0 }, { includeMark }),
    resetUid: originalUid !== 0,
    originalUid
  }
}
