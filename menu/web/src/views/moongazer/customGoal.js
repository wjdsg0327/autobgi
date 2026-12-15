import { CUSTOM_WEAPON_RARITIES } from './upstream/domain/customWeapon'
import { isWeaponType } from './upstream/domain/elements'
import { characterFrom, findWeapon } from './upstream/domain/plan'
import { weaponTarget } from './upstream/domain/planDefaults'
import { characterCaps, START, stages, TALENTS, talentCap, weaponCaps } from './upstream/domain/planner'
import { parsePlan } from './upstream/domain/savedPlan'

// 仅自定义目标允许跨账号传递，旧版缺少类型的武器沿用创建时的默认类型。
export const isCustomGoal = goal => goal?.kind === 'custom' || goal?.kind === 'customWeapon'

export function customGoalText({ kind, name, rarity, slots, to, type, order, expBoost }) {
  const extra = kind === 'custom' ? { order } : { type: type ?? 'sword', expBoost }
  return JSON.stringify({ kind, name, rarity, slots, to, ...extra })
}

// 先校验剪贴板中不允许静默降级的字段，再交给上游过滤过期系列与多余字段。
function importedGoal(value, index) {
  const fail = reason => { throw new Error(`第 ${index + 1} 项：${reason}`) }
  if (!isCustomGoal(value)) fail('仅支持自定义角色或自定义武器')
  const { kind, name, rarity, slots, type, to, order, expBoost } = value
  const weapon = kind === 'customWeapon'
  if (typeof name !== 'string' || !name.trim()) fail('名称不能为空')
  if (!(weapon ? CUSTOM_WEAPON_RARITIES : [5, 4]).includes(rarity)) fail('星级无效')
  if (weapon ? !isWeaponType(type) : type !== undefined) fail('武器类型无效')
  if (!slots || typeof slots !== 'object' || Array.isArray(slots)) fail('材料槽位必须是对象')
  if (expBoost !== undefined && (!weapon || typeof expBoost !== 'boolean')) fail('武器经验加成必须是布尔值且仅适用于武器')
  if (order !== undefined && (weapon || !Array.isArray(order) || order.length !== TALENTS.length || !TALENTS.every(t => order.includes(t)))) {
    fail('角色重要度必须包含普攻、战技和爆发各一次')
  }

  // 同级突破前后是不同节点，天赋的 0 表示不升。
  const stage = weapon ? to : to?.stage
  const caps = weapon ? weaponCaps(rarity) : characterCaps()
  if (!stages(caps).some(s => s.level === stage?.level && s.phase === stage.phase)) fail('目标等级或突破阶段无效')
  if (!weapon && TALENTS.some(t => {
    const level = to.talents?.[t]
    return !Number.isInteger(level) || level < 0 || level > talentCap(stage.phase)
  })) fail(`三项天赋必须是 0 至 ${talentCap(stage.phase)} 的整数`)
  const [goal] = parsePlan({ goals: [{ id: '', kind, name, rarity, slots, type, to, order, expBoost }] }).goals
  if (!goal) fail('目标格式与当前版本不兼容')
  return goal
}

// 整批通过校验后才由页面分配新编号并一次写入。
export function parseCustomGoals(source) {
  let data
  try { data = JSON.parse(source) } catch { throw new Error('请粘贴有效的自定义目标 JSON 文本') }
  const items = Array.isArray(data) ? data : [data]
  if (!items.length) throw new Error('目标数组不能为空')
  return items.map(importedGoal)
}

// 沿用上游等级上下界规则，保留原位置、启停状态和实际武器实例信息。
export function replaceCustomGoal(account, draft, option) {
  const base = { id: draft.id, key: option.key, ...(draft.off ? { off: true } : {}) }
  if (draft.kind === 'customWeapon') {
    const { guid, wielder, copy, rarity } = option
    const goal = { ...base, kind: 'weapon', guid, wielder, copy }
    // 上游 weaponFrom 未导出，按同一实例匹配规则取得当前突破阶段。
    const own = findWeapon(account, goal)
    const from = own ? { level: own.level, phase: own.ascension } : START.stage
    goal.to = weaponTarget({ weapon: draft.to }, from, weaponCaps(rarity))
    if (draft.expBoost) goal.expBoost = true
    return goal
  }

  // 角色使用基础天赋，命座加成不参与目标计算。
  const [from] = characterFrom(account, option.key)
  const stage = weaponTarget({ weapon: draft.to.stage }, from.stage, characterCaps())
  const talents = Object.fromEntries(TALENTS.map(t => [t, Math.min(talentCap(stage.phase), Math.max(from.talents[t], draft.to.talents[t]))]))
  return { ...base, kind: 'character', to: { stage, talents }, order: draft.order }
}
