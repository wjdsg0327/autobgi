// 钓鱼协会兑换项目及账号快照状态，遵循望月上游兑换判断规则。
import { collection as data } from './gameData.js'
import { materialData, weaponData } from './names.js'
import { furnishingInfo } from './furnishing.js'
import { fitsPicks } from '../lib/picks.js'
import { CITIES } from './overviewData.js'

// 数据表未包含钓鱼兑换字段时返回空列表，页面会提示未读取。
export const FISHING_GOODS = data.fishingGoods ?? []
// 仅展示存在钓鱼协会兑换项目的地区。
export const FISHING_REGIONS = CITIES.filter(city => FISHING_GOODS.some(good => good.city === city.id))

// 根据兑换物剩余数量或专属记录判断兑换次数，无法判定时返回 undefined。
function exchanged(good, account, bag) {
  const held = bag?.get(good.key)
  if (good.kind === 'weapon') {
    if (!account.weapons?.length) return undefined
    return account.weapons.some(weapon => weapon.key === good.key) ? 1 : 0
  }
  if (good.kind === 'refiner') {
    if (held === undefined || !account.weapons?.length) return undefined
    const refinement = Math.max(1, ...account.weapons.filter(weapon => weapon.key === good.weapon).map(weapon => weapon.refinement))
    return Math.min(good.limit, refinement - 1 + held)
  }
  if (good.kind === 'formula' || good.kind === 'blueprint') {
    const learned = good.kind === 'formula' ? account.collections?.formulas : account.collections?.blueprintIds
    if (learned?.has(good.id) || held) return 1
    return learned && bag ? 0 : undefined
  }
  return held === undefined ? undefined : Math.min(good.limit, held)
}

// 兑换物按原始资料类型显示图标、稀有度和材料类别。
function shownAs(good) {
  if (good.kind === 'weapon') return { ...weaponData(good.key), type: undefined }
  const item = materialData(good.key)
  return { ...item, icon: good.kind === 'blueprint' && good.id !== undefined ? furnishingInfo(good.id)?.icon ?? item.icon : item.icon }
}

// 生成兑换状态及尚需鱼类汇总；兑换记录不完整时不推断为未兑换。
export function fishingView(account) {
  if (!FISHING_GOODS.length) return undefined
  const bag = account.materials?.size ? account.materials : undefined
  const rows = FISHING_GOODS.map(good => {
    const had = exchanged(good, account, bag)
    const fish = good.cost.map(({ key, count }) => ({ key, ...materialData(key), need: count, ...(bag && { have: bag.get(key) ?? 0 }) }))
    const status = had !== undefined && had >= good.limit ? 'done' : had === undefined || !bag ? 'notRead' : fish.every(item => item.have >= item.need) ? 'ready' : 'short'
    return { good, ...shownAs(good), status, had, fish }
  })
  const count = status => rows.filter(row => row.status === status).length
  if (count('notRead') === rows.length) return undefined
  const need = new Map()
  for (const { good, had = 0, status } of rows) {
    if (status !== 'ready' && status !== 'short') continue
    for (const item of good.cost) need.set(item.key, (need.get(item.key) ?? 0) + item.count * (good.limit - had))
  }
  return { rows, done: count('done'), ready: count('ready'), notRead: count('notRead'), fish: [...need].map(([key, needed]) => ({ key, ...materialData(key), need: needed, have: bag?.get(key) ?? 0 })).filter(item => item.need > item.have).sort((a, b) => (b.need - b.have) - (a.need - a.have)) }
}

// 任一所选状态匹配即可；空数组表示全部。
export function listedFishing(view, region, filters, search) {
  const query = search.trim().toLowerCase()
  const kept = { todo: ['ready', 'short'], ready: ['ready'], done: ['done'] }
  return view.rows.filter(({ good, name, fish, status }) => (region === null || (good.city ?? 'any') === region) && fitsPicks(filters, filter => kept[filter].includes(status)) && (!query || [name, ...fish.map(item => item.name)].some(value => value.toLowerCase().includes(query))))
}
