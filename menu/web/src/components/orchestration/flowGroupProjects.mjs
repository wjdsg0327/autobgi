// 画布只比较开放编辑的字段，其他项目属性由服务端按原数组位置原样保留。
const projectFields = ['type', 'name', 'folderName', 'status', 'runNum', 'schedule', 'allowJsNotification']
const same = (left, right) => JSON.stringify(left) === JSON.stringify(right)

// 同一个脚本可以出现在组中多次，每个节点只提交自己改动过的参数。
export function buildProjectSequence(nodes, originals) {
  return nodes.map(({ sourceIndex, project }) => {
    const original = originals[sourceIndex] || {}
    const changes = Object.fromEntries(projectFields.filter(key => !same(original[key], project[key])).map(key => [key, project[key]]))
    const previousSettings = original.folderName === project.folderName ? original.jsScriptSettingsObject || {} : {}
    const settings = Object.entries(project.jsScriptSettingsObject || {}).filter(([key, value]) =>
      !Object.hasOwn(previousSettings, key) || !same(previousSettings[key], value))
    if (settings.length) changes.jsScriptSettingsObject = Object.fromEntries(settings)
    return sourceIndex === null ? { changes } : { sourceIndex, changes }
  })
}

// 原生新节点只接收脚本明确声明的默认值，已编辑的 false、空串和空数组由调用方覆盖。
export function declaredDefaults(schema) {
  const values = new Map()
  for (const item of schema) {
    if (!item?.name || item.type === 'separator' || item.default == null) continue
    let value = item.default
    if (item.type === 'checkbox') value = String(value).toLowerCase() === 'true'
    if (item.type === 'input-text' || item.type === 'select' || item.type === 'cascade-select') value = String(value)
    values.set(item.name, value)
  }
  return Object.fromEntries(values)
}

// 用原始数组位置识别拖动和删除，避免重复的 BetterGI index 让另一个项目被覆盖。
export function hasProjectChanges(sequence, originals) {
  return sequence.length !== originals.length || sequence.some((item, index) =>
    item.sourceIndex !== index || Object.keys(item.changes).length > 0)
}

// 集中构造三类节点的原生格式，Shell 直接将命令保存在 name 中。
export function createGroupProject(type, resource) {
  const common = { type, status: 'Enabled', schedule: 'Daily', runNum: 1 }
  if (type === 'Javascript') return { ...common, name: resource.title, folderName: resource.value, allowJsNotification: true }
  if (type === 'Pathing') return { ...common, name: resource.name, folderName: resource.folderName }
  return { ...common, name: '', folderName: '' }
}

// 检查新建或已编辑的属性，允许老版本留下的其他项目继续随组保存。
export function validateProjectSequence(nodes, sequence) {
  for (const [index, node] of nodes.entries()) {
    const { changes } = sequence[index]
    if (Object.hasOwn(changes, 'name') && !String(node.project.name || '').trim()) {
      return { node, message: node.project.type === 'Shell' ? '请填写 Shell 命令。' : '请填写项目名称。' }
    }
    if (Object.hasOwn(changes, 'runNum') && (!Number.isSafeInteger(changes.runNum) || changes.runNum < 1)) {
      return { node, message: '执行次数必须是正整数。' }
    }
    if (Object.hasOwn(changes, 'schedule') && !String(changes.schedule || '').trim()) {
      return { node, message: '请选择执行周期或填写 Cron 表达式。' }
    }
  }
  return null
}
