// 培养页面共用纯函数，保持目标、突破范围与后端采用同一组边界。
export const ascensionBounds = (level) => {
  let stage = 0
  for (const boundary of [20, 40, 50, 60, 70, 80]) {
    if (Number(level) === boundary) return [stage, stage + 1]
    if (Number(level) > boundary) stage++
  }
  return [stage, stage]
}

// 满级满天赋继续作为旧功能默认目标，新增计划可以逐角色调整。
export const defaultCultivationTarget = (name, currentLevel = 1, currentAscension) => ({
  name,
  level: 90,
  ascension: 6,
  talents: [10, 10, 10],
  currentAscension: currentAscension ?? ascensionBounds(currentLevel)[0]
})

// URL 传入目标和本地旧记录都做结构校验，异常内容由页面提示，避免模板读取数组时崩溃。
export const isValidCultivationTarget = (target) => {
  if (!target || !Number.isInteger(target.level) || target.level < 1 || target.level > 90 || !Number.isInteger(target.ascension)) return false
  const [minimum, maximum] = ascensionBounds(target.level)
  const caps = [1, 1, 2, 4, 6, 8, 10]
  return target.ascension >= minimum && target.ascension <= maximum &&
    Array.isArray(target.talents) && target.talents.length === 3 &&
    target.talents.every((value) => Number.isInteger(value) && value >= 1 && value <= caps[target.ascension]) &&
    (target.currentAscension == null || Number.isInteger(target.currentAscension) && target.currentAscension >= 0 && target.currentAscension <= 6)
}

// 把目标转为单角色材料接口参数，显式保留零突破与根目录扫描账户。
export const cultivationTargetParams = (target) => ({
  targetLevel: target.level,
  targetAscension: target.ascension,
  targetA: target.talents[0],
  targetE: target.talents[1],
  targetQ: target.talents[2],
  ...(target.currentAscension == null ? {} : { currentAscension: target.currentAscension })
})

// 旧计划未保存独立目标时补齐默认值，解析失败保留错误供页面明确提示。
export const readPlanTargets = (plan, characters = []) => {
  const stored = plan.targetsJson ? JSON.parse(plan.targetsJson) : []
  const names = Array.isArray(plan.characterNames) ? plan.characterNames : String(plan.characterName || '').split(',').filter(Boolean)
  return names.map((name) => {
    const current = characters.find((item) => item.name === name)
    const target = {
      ...defaultCultivationTarget(name, current?.level, current?.ascension),
      ...stored.find((item) => item.name === name)
    }
    // 刷新后的角色等级或明确突破信息优先，避免旧手动确认阻碍已成长角色重新同步。
    if (current) {
      const [minimum, maximum] = ascensionBounds(current.level)
      target.currentAscension = current.ascension ?? Math.max(minimum, Math.min(maximum, target.currentAscension ?? minimum))
    }
    if (!isValidCultivationTarget(target)) throw new Error(`${name} 的培养目标数据异常`)
    return target
  })
}

// 错误对象兼容共享 Axios 客户端和原生异常，避免把后端中文原因丢掉。
export const cultivationErrorText = (error, fallback = '操作失败') => error?.message || error?.error || fallback

// 时间解析失败时保留原文，让无时区的背包扫描时间也能展示。
export const formatCultivationTime = (value) => {
  if (!value) return '未知'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString('zh-CN', { hour12: false })
}

// 目标摘要不混合材料数量，展示实际等级、突破与三项天赋。
export const cultivationTargetText = (target) =>
  `Lv.${target.level} · 突破${target.ascension} · ${target.talents.join('/')}`

// 账号选择只保存标识和手动关联的扫描账户，不保存角色面板或登录凭据。
const selectionKey = 'autobgi-cultivation-selection-v1'
export const readCultivationSelection = () => {
  try {
    const saved = JSON.parse(localStorage.getItem(selectionKey) || '{}')
    return { panel: typeof saved.panel === 'string' ? saved.panel : '', bags: saved.bags && typeof saved.bags === 'object' ? saved.bags : {} }
  } catch {
    return { panel: '', bags: {} }
  }
}
export const rememberCultivationSelection = (uid, region, account) => {
  try {
    const saved = readCultivationSelection()
    saved.panel = JSON.stringify([uid, region])
    if (account != null) saved.bags[saved.panel] = account
    localStorage.setItem(selectionKey, JSON.stringify(saved))
  } catch {
    // 浏览器禁用存储时，本次会话仍然可以正常选择账号。
  }
}
