// 解析后端约定的可选通知和关机参数，拒绝未知选项避免静默误执行。
export const parseGenshinUpdateData = data => {
  const fields = String(data || '').trim().split(/\s+/).filter(Boolean)
  const unknown = fields.filter(field => !['通知', '关机'].includes(field))
  if (unknown.length) return { notify: false, shutdown: false, error: `更新原神参数包含未知选项：${unknown.join('、')}` }
  return {
    notify: fields.includes('通知'),
    shutdown: fields.includes('关机'),
    error: fields.filter((field, index) => fields.indexOf(field) !== index).length ? '更新原神参数包含重复选项，请重新编辑' : ''
  }
}

// 以固定顺序序列化开关，空选项对应后端允许的空字符串。
export const serializeGenshinUpdateData = ({ notify, shutdown }) =>
  [notify && '通知', shutdown && '关机'].filter(Boolean).join(' ')

// 将参数转换为任务列表中易读的中文说明。
export const formatGenshinUpdateDescription = data => {
  const parsed = parseGenshinUpdateData(data)
  if (parsed.error) return '参数无效，请编辑任务'
  const options = [parsed.notify && '通知', parsed.shutdown && '关机'].filter(Boolean)
  return options.length ? `更新原神（${options.join('、')}）` : '仅更新原神'
}
