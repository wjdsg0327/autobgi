// 固定四种执行方式，表单不接受自定义行为后缀。
export const versionUpdateModes = [
  { label: '仅关闭软件', value: '' },
  { label: '关闭软件并关机', value: '关机' },
  { label: '更新原神后关机', value: '更新 关机' },
  { label: '更新原神', value: '更新' }
]

// 旧任务的布尔关机参数只在读取时归一化，不增加表单选项。
const normalizeVersionUpdateMode = mode => {
  const value = String(mode || '').trim().toLowerCase()
  if (['是', 'true', '1', 'yes', 'y'].includes(value)) return '关机'
  if (['不关机', '否', 'false', '0', 'no', 'n'].includes(value)) return ''
  return value
}

// 同时校验真实日期和完整后缀，避免保存后端无法执行的任务。
export const versionUpdateDataError = data => {
  const fields = String(data || '').trim().split(/\s+/)
  const date = fields[0]
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return '请选择版本更新日期'
  const [year, month, day] = date.split('-').map(Number)
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0)
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]
  if (year < 1 || month < 1 || month > 12 || day < 1 || day > days[month - 1]) {
    return '版本更新日期无效，请选择真实日期'
  }
  const mode = normalizeVersionUpdateMode(fields.slice(1).join(' '))
  if (!versionUpdateModes.some(item => item.value === mode)) {
    return '版本更新模式无效，请重新选择执行模式'
  }
  return ''
}

// 编辑旧任务时回填固定选项，兼容历史关机写法。
export const parseVersionUpdateData = data => {
  const raw = String(data || '').trim()
  if (!raw) return { date: '', mode: '', error: '' }
  const [date, ...fields] = raw.split(/\s+/)
  const mode = normalizeVersionUpdateMode(fields.join(' '))
  return { date, mode, error: versionUpdateDataError(raw) }
}

// 新增、编辑和立即执行共用同一参数格式。
export const serializeVersionUpdateData = ({ date, mode }) => {
  return [String(date || '').trim(), String(mode || '').trim()].filter(Boolean).join(' ')
}
