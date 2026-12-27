// 好感经验表与估算规则对齐望月 v0.8.4；历史至少间隔一天且确有增长才给出天数。
const NEEDS = [1000, 1550, 2050, 2600, 3175, 3750, 4350, 4975, 5650]
const DAY = 86400000
const total = (level, exp) => NEEDS.slice(0, level - 1).reduce((sum, value) => sum + value, 0) + exp
export function friendshipOf(info, at, history = []) {
  const level = info?.friendship
  if (!Number.isInteger(level) || level < 1 || level > 10) return null
  if (level === 10) return { level, percent: 100, label: '好感已满级' }
  const exp = info.friendshipExp
  if (!Number.isFinite(exp) || exp < 0) return { level, label: '缺少好感经验，暂无估算' }
  const into = Math.min(exp, NEEDS[level - 1])
  const current = total(level, into)
  const left = total(10, 0) - current
  const percent = Math.floor(into / NEEDS[level - 1] * 100)
  const base = history.filter(point => point.at <= at - DAY && Number.isFinite(point.exp) && point.level >= 1 && point.level <= 10)
    .sort((a, b) => a.at - b.at)[0]
  const gained = base ? current - total(base.level, base.exp) : 0
  const days = gained > 0 ? Math.max(1, Math.ceil(left / (gained / ((at - base.at) / DAY)))) : undefined
  const label = days === undefined ? '历史不足或经验未增长，暂无估算' : days > 30 ? '预计满级还需超过 30 天' : `预计 ${days} 天满级`
  return { level, percent, left, days, label }
}
