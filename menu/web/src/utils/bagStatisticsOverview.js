// 背包统计总览只处理前端展示需要的纯数据转换，不负责请求或修改服务端数据。
import {
  isBagScanSource,
  isTeyvatNotebookName,
  isTeyvatNotebookSource,
  parseBagScanMaterialName,
  resolveMaterialName
} from '@/utils/bagFormatters'

// 将接口中的大小写字段和字符串数量统一为页面内部使用的记录结构。
export function normalizeOverviewRecord(record = {}) {
  const date = String(record.Data ?? record.date ?? '').trim()
  const name = String(record.Cl ?? record.cl ?? '').trim()
  const rawNumber = String(record.Num ?? record.num ?? '0').replace(/[^\d.-]/g, '')
  const timestamp = date ? new Date(date.replace(/-/g, '/')).getTime() : 0
  return {
    date,
    cl: name,
    source: String(record.Source ?? record.source ?? '').trim(),
    category: String(record.Category ?? record.category ?? '').trim(),
    num: Number(rawNumber) || 0,
    timestamp: Number.isFinite(timestamp) ? timestamp : 0
  }
}

// 用与背包统计页相同的来源判定规则生成稳定的关注键。
export function getOverviewSourceType(record) {
  if (isTeyvatNotebookSource(record.source) || isTeyvatNotebookName(record.cl)) return 'notebook'
  if (isBagScanSource(record.source) || parseBagScanMaterialName(record.cl).category) return 'bagscan'
  return 'legacy'
}

// 将记录按来源和材料名分组，并补齐偏好中没有当前记录的关注项。
export function buildOverviewRows(rawRecords, followedKeys = []) {
  const records = (Array.isArray(rawRecords) ? rawRecords : [])
    .map(normalizeOverviewRecord)
    .filter(record => record.cl && record.date)
  const groups = new Map()

  records.forEach(record => {
    const sourceType = getOverviewSourceType(record)
    const orderKey = `${sourceType}:${record.cl}`
    if (!groups.has(orderKey)) groups.set(orderKey, { sourceType, records: [] })
    groups.get(orderKey).records.push(record)
  })

  const keys = [...new Set((Array.isArray(followedKeys) ? followedKeys : []).map(String).map(item => item.trim()).filter(Boolean))]
  return keys.map(orderKey => {
    const separator = orderKey.indexOf(':')
    const sourceType = separator > 0 ? orderKey.slice(0, separator) : 'legacy'
    const name = separator > 0 ? orderKey.slice(separator + 1) : orderKey
    const group = groups.get(orderKey)
    const orderedRecords = group?.records.slice().sort((a, b) => a.timestamp - b.timestamp) || []
    const latest = orderedRecords.at(-1) || null
    const previous = orderedRecords.at(-2) || null
    const parsed = parseBagScanMaterialName(name)
    const materialName = resolveMaterialName(name)
    const displayBaseName = parsed.category ? parsed.materialName : materialName
    const pulls = materialName === '原石' && latest ? Math.floor(latest.num / 160) : 0
    // 只有存在上一条记录时才计算最近变化，单条记录避免误显示为零变化。
    const latestChange = latest && previous ? latest.num - previous.num : null

    return {
      orderKey,
      sourceType,
      name,
      displayName: pulls > 0 ? `${displayBaseName}（${pulls} 抽）` : displayBaseName,
      isExternalScript: sourceType === 'notebook' || sourceType === 'bagscan',
      latest,
      latestChange
    }
  })
}

