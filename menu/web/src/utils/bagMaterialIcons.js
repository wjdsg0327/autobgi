import { materials, materialTypes } from '@/views/moongazer/data/names.json'
import { parseBagScanMaterialName, isTeyvatNotebookSource, teyvatNotebookMaterialNames } from './bagFormatters'

// 复用客户端图鉴的实际资源名，包括料理、图纸等不使用数字文件名的材料。
const byName = new Map()
const byIcon = new Map()
for (const item of Object.values(materials)) {
  if (!item.icon) continue
  const candidates = byName.get(item.name) || []
  candidates.push(item)
  byName.set(item.name, candidates)
  if (!byIcon.has(item.icon)) byIcon.set(item.icon, item)
}

// 记事本将两种圣遗物强化材料称为大小经验瓶，另有三项纯统计数值。
const aliases = new Map([['小经验瓶', '祝圣油膏'], ['大经验瓶', '祝圣精华'], ['摩拉数值', '摩拉']])
const metrics = new Set(['可用抽数', '抽卡资源总价值', '圣遗物总经验'])

// 按具体分类区分同名物品。未提供分类时，优先使用普通背包材料的图标。
function chooseByName(candidates, category) {
  if (candidates.length < 2) return candidates[0]
  const groups = new Set(String(category || '').split(/[、，,]/).map(value => value.trim()))
  const exact = candidates.find(item => groups.has(materialTypes[item.type]?.name))
  const preferredTab = [...groups].some(group => group.includes('任务')) ? 'other' : 'material'
  return exact || candidates.find(item => materialTypes[item.type]?.tab === preferredTab) || candidates[0]
}

// 溢出记录带物品 ID，旧统计来自中文材料名；图标解析不改变原统计键或显示文案。
export function resolveBagMaterialIcon(name, itemId, category, source) {
  const parsed = parseBagScanMaterialName(name)
  let normalized = parsed.materialName
  // 记事本用“账号首字-材料名”作为键，历史记录也有完整脚本前缀。无来源时只认已知统计项。
  if (!parsed.category && !byName.has(normalized)) {
    const accountKey = normalized.match(/^(?:.|提瓦特记事本)-(.+)$/u)
    if (accountKey && (isTeyvatNotebookSource(source) || (!source && teyvatNotebookMaterialNames.includes(accountKey[1])))) {
      normalized = accountKey[1]
    }
  }
  const canonical = aliases.get(normalized) || normalized
  const candidates = byName.get(canonical) || []
  const idIcon = 'UI_ItemIcon_' + itemId
  if (itemId && byIcon.has(idIcon)) {
    return candidates.find(item => item.icon === idIcon) || byIcon.get(idIcon)
  }
  return chooseByName(candidates, category || parsed.category) || { name: canonical, metric: metrics.has(canonical) }
}
