const numberFormatter = new Intl.NumberFormat('zh-CN')
const wanNumberFormatter = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2 })

export function formatNumber(value, useWan = false) {
  const num = Number(value) || 0
  if (useWan && Math.abs(num) >= 10000) {
    return `${wanNumberFormatter.format(num / 10000)}w`
  }
  return numberFormatter.format(num)
}

export function formatDelta(value, useWan = false) {
  if (value === null || value === undefined) return '--'
  const num = Number(value) || 0
  const formatted = formatNumber(Math.abs(num), useWan)
  if (num > 0) return `+${formatted}`
  if (num < 0) return `-${formatted}`
  return '0'
}

export function deltaClass(value) {
  const num = Number(value) || 0
  return { up: num > 0, down: num < 0, flat: num === 0 }
}

export const teyvatNotebookMaterialNames = [
  '抽卡资源总价值',
  '圣遗物总经验',
  '小经验瓶',
  '大经验瓶',
  '纠缠之缘',
  '可用抽数',
  '原石',
  '摩拉'
]

// 外部脚本通过后端 Source 字段标识数据来源，集中定义名称避免页面各处写出不同字符串。
export const teyvatNotebookSource = 'TeyvatNotebook'
export const bagScanSource = 'BagScan'
export const bagScanMaterialPrefix = 'bagscan-'
// 元素宝石二级分类按基础材料名称匹配，块、断片和碎屑共用同一分类。
export const elementalGemSubcategoryNames = [
  '涤净青金',
  '最胜紫晶',
  '坚牢黄玉',
  '自在松石',
  '哀叙冰玉',
  '生长碧翡',
  "燃愿玛瑙"
]

// 天赋书分组标题按脚本记录中的系列名称排列，系列下包含哲学、指引和教导三种材料。
export const talentBookSubcategoryNames = [
  '自由',
  '抗争',
  '诗文',
  '繁荣',
  '勤劳',
  '黄金',
  '浮世',
  '风雅',
  '天光',
  '诤言',
  '巧思',
  '笃行',
  '公平',
  '正义',
  '秩序',
  '角逐',
  '焚燔',
  '纷争',
  '月光',
  '乐园',
  '浪迹',
  '慈爱',
  '坚忍',
  '荣光'
]

// 解析背包扫描写入的“脚本-页签-材料”键，保留原始键供筛选和趋势查询使用。
export function parseBagScanMaterialName(name) {
  const rawName = String(name || '').trim()
  if (!rawName.toLowerCase().startsWith(bagScanMaterialPrefix)) {
    return { category: '', materialName: rawName }
  }

  const payload = rawName.slice(bagScanMaterialPrefix.length)
  const separator = payload.indexOf('-')
  if (separator <= 0 || separator === payload.length - 1) {
    return { category: '', materialName: rawName }
  }

  return {
    category: payload.slice(0, separator),
    materialName: payload.slice(separator + 1)
  }
}

// 为筛选框和趋势选择器提供不带内部前缀的可读名称，并保留脚本分类。
export function formatBagScanMaterialName(name) {
  const parsed = parseBagScanMaterialName(name)
  if (!parsed.category) return parsed.materialName
  return `${parsed.materialName}（${parsed.category}）`
}

// 从材料名称中解析元素宝石二级分类，兼容旧版带前缀的材料键。
export function resolveElementalGemSubcategory(name) {
  const materialName = parseBagScanMaterialName(name).materialName
  return elementalGemSubcategoryNames.find(item => materialName.includes(item)) || ''
}

// 从材料名称的中文书名号中解析天赋书系列，兼容带脚本前缀和未来新增书系。
export function resolveTalentBookSubcategory(name) {
  const materialName = parseBagScanMaterialName(name).materialName
  const quotedMatch = materialName.match(/「([^」]+)」/)
  if (quotedMatch) return quotedMatch[1]
  return talentBookSubcategoryNames.find(item => materialName.includes(item)) || ''
}

export function resolveMaterialName(name) {
  const parsed = parseBagScanMaterialName(name)
  const materialName = parsed.materialName
  return teyvatNotebookMaterialNames.find(m => materialName === m || materialName.endsWith(m)) || materialName
}

export function isTeyvatNotebookName(name) {
  // 背包扫描键虽然也带有前缀，但不能被识别为提瓦特记事本名称。
  if (parseBagScanMaterialName(name).category) return false
  const materialName = resolveMaterialName(name)
  return materialName !== name && name.endsWith(materialName)
}

// 兼容后端历史记录中的大小写或空白差异，避免来源筛选退化为游戏背包。
export function isTeyvatNotebookSource(source) {
  return String(source || '').trim().toLowerCase() === teyvatNotebookSource.toLowerCase()
}

// 背包扫描脚本的记录不允许被归入游戏背包来源。
export function isBagScanSource(source) {
  return String(source || '').trim().toLowerCase() === bagScanSource.toLowerCase()
}

// 两类脚本记录都使用万为单位的紧凑显示，并且不允许直接删除单条材料记录。
export function isExternalScriptSource(source) {
  return isTeyvatNotebookSource(source) || isBagScanSource(source)
}
