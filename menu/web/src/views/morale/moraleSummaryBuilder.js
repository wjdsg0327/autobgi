import {
  ELITE_MONSTER_MORALE_VALUES,
  ELITE_MONSTER_MORALES,
  INCOME_CATEGORY_META,
  MONSTER_MORALE_TIER_UPPER_LIMIT
} from './moraleConstants.js'
import { formatDateKey, nextDateKey, normalizeMoraleSourceText } from './moraleFormatters.js'

const asList = value => Array.isArray(value) ? value : []
const number = value => Number.isFinite(Number(value)) ? Number(value) : 0
const sum = (rows, key) => rows.reduce((total, row) => total + row[key], 0)
const pad = value => String(value).padStart(2, '0')
const monthKey = (year, month) => `${String(year).padStart(4, '0')}-${pad(month)}`
const percent = (part, total) => total > 0 ? Math.max(0, Math.min(100, 100 * part / total)) : 0
const placeholder = /^(?:日|月)(?:度|间)?[汇彙]总$|^(?:日|月)度总结$/

// 使用本地日历的正午作为计算基准，跨月时不依赖 UTC 或一天的毫秒数。
function localDate(year, month, day) {
  const date = new Date(2000, 0, 1, 12)
  date.setFullYear(year, month - 1, day)
  return date
}

export function getPreviousPeriodDate(scope, targetDate) {
  const [year, month] = targetDate.split('-').map(Number)
  if (scope === 'year') return String(year - 1).padStart(4, '0')
  return formatDateKey(localDate(year, month - 1, 1)).slice(0, 7)
}

// 按文档给出的优先级固定旅行者称号；占比均以百分数传入。
export function resolveTravelerPersona(metrics) {
  const { scope, totalMorale, eliteShare, eliteCount, maxStreakDays, activeDays, elapsedDays, chestShare, monsterShare, taskShare } = metrics
  if (totalMorale <= 0) return { title: '静候启程的旅行者', tag: '暂无记录', commentary: '本周期尚未记录到摩拉收益，同步旅行札记后再来开启总结吧。' }
  if (eliteShare >= 40 || eliteCount >= (scope === 'year' ? 5000 : 600)) return { title: '提瓦特精英猎手', tag: '高能讨伐', commentary: '精英怪讨伐贡献了主力摩拉，路线效率拉满。' }
  if (maxStreakDays >= (scope === 'year' ? 60 : 20) || activeDays / Math.max(1, elapsedDays) >= 0.85) return { title: '全勤冒险家', tag: '持之以恒', commentary: '几乎每天都在提瓦特留下足迹，稳定的积累最见功力。' }
  if (chestShare >= 20) return { title: '尘世寻宝专家', tag: '探索达人', commentary: '大量宝箱收获点亮了本期账本，提瓦特的角落藏不住秘密。' }
  if (monsterShare >= 50) return { title: '勤劳锄地官', tag: '讨伐主力', commentary: '击杀怪物撑起了半壁江山，每一次战斗都在稳步增收。' }
  if (taskShare >= 35) return { title: '凯瑟琳的得力助手', tag: '委托达人', commentary: '任务与委托收益占比突出，向着星辰与深渊稳步前行。' }
  return { title: '提瓦特理财家', tag: '均衡发展', commentary: '多途径收益结构均衡，每一份收获都稳稳入账。' }
}

// 兼容接口的字符串备注、较早的空备注以及调用方已解析的备注。
function readMark(mark) {
  if (mark && typeof mark === 'object') return mark
  try { return JSON.parse(mark) || {} } catch { return {} }
}

// 保持旧台账的怪物动作识别和 BBOSS 排除规则，与固定档位常量配合使用。
function monsterType(action) {
  if (action === '小怪') return 'small'
  return /^(?:普通|中级|高级)?精英怪$/.test(action) ? 'elite' : ''
}

function isMonsterAction(action, id = 0) {
  return !/BBOSS/i.test(action) && (Number(id) === 37 || Boolean(monsterType(action)) || /击杀|杀怪|怪物|讨伐|敌人|锄地/.test(action))
}

function actionName(value) {
  return normalizeMoraleSourceText(value).trim() || '未知来源'
}

// 单次来源、按金额归档明细与旧动作聚合统一成相同结构。
function reward(row, kind) {
  const count = number(row?.count ?? row?.detail_count) || 1
  const declared = number(row?.morale ?? row?.num)
  const morale = kind === 'source' ? declared * count : number(row?.morale ?? row?.num ?? number(row?.single_morale) * count)
  const single = number(row?.single_morale ?? (kind === 'source' ? declared : kind === 'record' ? morale : Math.round(morale / count)))
  return { action: actionName(row?.action), id: row?.action_id ?? row?.actionID, count, morale, single, kind }
}

// actions 往往是 details 的汇总，只留下按来源扣减后仍未覆盖的旧记录。
function readRewards(mark) {
  const details = asList(mark.details).map(row => reward(row, 'detail'))
  const actions = asList(mark.actions).map(row => reward(row, 'action'))
  for (const detail of details) {
    let remaining = detail.count
    for (const action of actions) {
      const left = monsterType(action.action)
      const right = monsterType(detail.action)
      const matches = action.action === detail.action || (left && right ? left === right : !left && isMonsterAction(action.action) && isMonsterAction(detail.action))
      if (!matches || remaining <= 0 || action.count <= 0) continue
      const count = Math.min(remaining, action.count)
      action.count -= count
      action.morale -= Math.min(Math.max(0, action.morale), Math.max(0, Math.trunc(detail.morale * count / detail.count)))
      remaining -= count
    }
  }
  if (details.length || actions.length) {
    return details.concat(actions.filter(row => row.count > 0 && (!details.length || row.morale > 0))
      .map(row => ({ ...row, single: Math.round(row.morale / row.count) })))
  }
  return asList(mark.sources).map(row => reward(row, 'source'))
}

function fromRecord(record, mark, isDetail = false) {
  const rewards = readRewards(mark)
  if (!rewards.length && isDetail) rewards.push(reward(record, 'record'))
  // 没有来源明细的日/月归档本身也是未细分汇总，金额只在最终采纳的周期中统计一次。
  const morale = number(record.morale ?? record.num ?? record.total_morale ?? mark.total_morale ?? sum(rewards, 'morale'))
  const legacyArchiveMorale = rewards.length
    ? sum(rewards.filter(row => placeholder.test(row.action)), 'morale')
    : !isDetail ? morale : 0
  return {
    morale,
    count: Math.max(number(record.detail_count ?? record.total_count ?? mark.total_count), sum(rewards, 'count')),
    rewards, legacyArchiveMorale
  }
}

// 先建立归档覆盖范围，再接纳未被归档覆盖的原始明细。
function collectPeriods(items, calendar) {
  const dayKeys = new Set(calendar)
  const months = new Set(calendar.map(date => date.slice(0, 7)))
  const dailyMap = new Map()
  const monthlyMap = new Map()
  const monthRewards = new Map()
  const archivedDays = new Set()
  const rawDetails = []
  for (const record of asList(items)) {
    const type = record?.record_type || 'detail'
    const key = String(record?.period || record?.Time || record?.time || '').slice(0, type === 'month' ? 7 : 10)
    if (type !== 'month' && !dayKeys.has(key)) continue
    if (type === 'month' && !months.has(key)) continue
    const mark = readMark(record.mark)
    if (type === 'month') {
      const days = asList(mark.days).filter(day => dayKeys.has(day?.period) && day.period.slice(0, 7) === key)
      const month = fromRecord(record, mark)
      if (days.length) {
        monthlyMap.delete(key)
        const segment = days.map(day => [day.period, fromRecord(day, day)])
        for (const [date, entry] of segment) {
          if (!archivedDays.has(date)) dailyMap.set(date, entry)
          archivedDays.add(date)
        }
        // 仅月级保留来源时使用月级构成，并让逐日金额继续来自 days。
        if (!segment.some(([, entry]) => entry.rewards.length) && month.rewards.length) monthRewards.set(key, month)
      } else if (!monthlyMap.has(key) && !monthRewards.has(key) && ![...archivedDays].some(date => date.startsWith(key)) && (month.morale !== 0 || month.count > 0)) {
        monthlyMap.set(key, month)
      }
    } else if (type === 'day') {
      if (!dailyMap.has(key)) dailyMap.set(key, fromRecord(record, mark))
    } else {
      rawDetails.push([key, fromRecord(record, mark, true)])
    }
  }
  const summarizedDays = new Set(dailyMap.keys())
  for (const [date, detail] of rawDetails) {
    if (summarizedDays.has(date) || monthlyMap.has(date.slice(0, 7))) continue
    const entry = dailyMap.get(date) || { morale: 0, count: 0, rewards: [], legacyArchiveMorale: 0 }
    entry.morale += detail.morale
    entry.count += detail.count
    entry.rewards.push(...detail.rewards)
    // 同一天的原始占位记录合并时同步累计其未细分金额。
    entry.legacyArchiveMorale += detail.legacyArchiveMorale
    dailyMap.set(date, entry)
  }
  const totals = [...monthlyMap.values(), ...monthRewards.values()]
  for (const [date, entry] of dailyMap) {
    if (!monthlyMap.has(date.slice(0, 7)) && !monthRewards.has(date.slice(0, 7))) totals.push(entry)
  }
  return { dailyMap, monthlyMap, totals }
}

// 分类不依赖台账组件实例，收入账本的总额、分类与动作统计优先。
function buildIncome(totals, book, totalMorale) {
  const buckets = new Map(INCOME_CATEGORY_META.map(({ key }) => [key, { count: 0, morale: 0 }]))
  const eliteBreakdown = ELITE_MONSTER_MORALE_VALUES.map(morale => ({ morale, count: 0 }))
  const groups = { elite: { count: 0, morale: 0 }, small: { count: 0, morale: 0 } }
  const actions = new Map()
  for (const entry of totals) {
    buckets.get('other').morale += entry.morale - sum(entry.rewards, 'morale')
    for (const { action, id, count, morale, single, kind } of entry.rewards) {
      const monster = isMonsterAction(action, id)
      const key = monster ? 'monster' : Number(id) === 39 || /宝箱/.test(action) ? 'chest'
        : /任务|委托|邀约|魔神|传说/.test(action) ? 'task' : /探索|派遣|冒险|声望/.test(action) ? 'exploration' : 'other'
      const bucket = buckets.get(key)
      bucket.count += count
      bucket.morale += morale
      if (monster && single > 0 && single <= MONSTER_MORALE_TIER_UPPER_LIMIT) {
        const group = (kind === 'action' && monsterType(action)) || (ELITE_MONSTER_MORALES.has(single) ? 'elite' : 'small')
        groups[group].count += count
        groups[group].morale += morale
        if (group === 'elite' && ELITE_MONSTER_MORALES.has(single)) eliteBreakdown.find(row => row.morale === single).count += count
      }
      if (placeholder.test(action)) continue
      const previous = actions.get(action) || { action, count: 0, morale: 0 }
      previous.count += count
      previous.morale += morale
      actions.set(action, previous)
    }
  }
  const categories = INCOME_CATEGORY_META.map(meta => {
    const row = asList(book?.categories).find(category => category?.key === meta.key)
    const fallback = buckets.get(meta.key)
    const count = number(row?.count ?? fallback.count)
    const morale = number(row?.morale ?? fallback.morale)
    return { ...meta, count, morale, share: row?.share == null ? percent(morale, totalMorale) : percent(number(row.share), 100) }
  })
  const stats = {}
  for (const key of ['monster', 'elite', 'small', 'chest', 'task', 'other']) {
    const matching = categories.filter(row => row.key === key || (key === 'other' && row.key === 'exploration'))
    stats[`${key}Count`] = number(book?.[`${key}_count`] ?? groups[key]?.count ?? sum(matching, 'count'))
    stats[`${key}Morale`] = number(book?.[`${key}_morale`] ?? groups[key]?.morale ?? sum(matching, 'morale'))
  }
  const ranked = asList(book?.actions).length ? book.actions : [...actions.values()]
  const topActions = ranked.filter(row => row && number(row.morale) > 0 && !placeholder.test(actionName(row.action)))
    .map(row => ({ action: actionName(row.action), count: number(row.count), morale: number(row.morale), share: percent(number(row.morale), totalMorale) }))
    .sort((a, b) => b.morale - a.morale || a.action.localeCompare(b.action, 'zh-CN')).slice(0, 6)
  return { ...stats, categories, eliteBreakdown, topActions }
}

// 逐日日期已升序排列；并列的峰值和连肝记录均保留最早一段。
function getDailyMetrics(active) {
  let peakDay = null
  let maxStreakDays = 0
  let maxStreakRange = ''
  let streak = 0
  let last = ''
  let start = ''
  for (const { date, morale } of active) {
    if (!peakDay || morale > peakDay.morale) peakDay = { date, label: date.slice(5), morale }
    if (!last || nextDateKey(last) !== date) {
      start = date
      streak = 0
    }
    streak += 1
    if (streak > maxStreakDays) {
      maxStreakDays = streak
      maxStreakRange = `${start.slice(5)} ~ ${date.slice(5)}`
    }
    last = date
  }
  return { peakDay, maxStreakDays, maxStreakRange }
}

// 按固定月序、季度序生成图表与排行；旧归档的月总额单独保留。
function buildYear(year, dailySeries, monthlyMap, totalMorale) {
  const monthlySeries = Array.from({ length: 12 }, (_, index) => {
    const monthNum = index + 1
    const month = monthKey(year, monthNum)
    const days = dailySeries.filter(day => day.date.slice(0, 7) === month)
    return { month, monthNum, label: `${monthNum}月`, morale: monthlyMap.get(month)?.morale ?? sum(days, 'morale'), activeDays: days.filter(day => day.morale > 0).length }
  })
  const rank = rows => rows.filter(row => row.morale > 0).sort((a, b) => b.morale - a.morale || a.monthNum - b.monthNum)
  const quarters = ['一', '二', '三', '四'].map((name, index) => {
    const start = index * 3
    const months = monthlySeries.slice(start, start + 3)
    const morale = sum(months, 'morale')
    return { key: `Q${index + 1}`, label: `第${name}季度 (${start + 1}-${start + 3}月)`, morale, share: percent(morale, totalMorale), peakMonthLabel: rank(months)[0]?.label || '' }
  })
  const topMonths = rank(monthlySeries).slice(0, 3).map(({ month, label, morale }) => ({ month, label, morale, share: percent(morale, totalMorale) }))
  const peak = topMonths[0]
  return { monthlySeries, quarters, topMonths, peakMonth: peak ? { month: peak.month, label: peak.label, morale: peak.morale } : null }
}

// 汇总按自然日补齐，过往期算完整周期、当前期含今天、未来期无已过天数。
export function buildMoralePeriodSummary({ scope, targetDate, items, incomeBook, previousTotalMorale, now = new Date() }) {
  const isYear = scope === 'year'
  const [year, month = 1] = targetDate.split('-').map(Number)
  const end = formatDateKey(localDate(year, month + (isYear ? 12 : 1), 1))
  const calendar = []
  for (const date = localDate(year, month, 1); formatDateKey(date) < end; date.setDate(date.getDate() + 1)) calendar.push(formatDateKey(date))
  const { dailyMap, monthlyMap, totals } = collectPeriods(items, calendar)
  const hasDailyGranularity = monthlyMap.size === 0
  const totalMorale = number(incomeBook?.total_morale ?? sum(totals, 'morale'))
  const previous = previousTotalMorale == null ? null : number(previousTotalMorale)
  const dailySeries = calendar.map(date => {
    const dayNum = Number(date.slice(-2))
    return { date, dayNum, label: isYear ? date.slice(5) : `${dayNum}日`, morale: dailyMap.get(date)?.morale ?? 0, level: 0 }
  })
  // 无逐日粒度的旧月不参与活跃统计，避免与同月遗留逐日记录混用口径。
  const active = dailySeries.filter(day => day.morale > 0 && !monthlyMap.has(day.date.slice(0, 7)))
  const { peakDay, maxStreakDays, maxStreakRange } = getDailyMetrics(active)
  for (const day of active) {
    const ratio = day.morale / peakDay.morale
    day.level = ratio <= 0.25 ? 1 : ratio <= 0.55 ? 2 : ratio <= 0.85 ? 3 : 4
  }
  const activeDays = active.length
  const today = formatDateKey(now)
  const elapsedDays = calendar.filter(date => date <= today).length
  // 混合归档仅统计已过且有逐日粒度的日期，完整逐日周期继续沿用全部日历天数。
  const missingDailyMonths = monthlyMap.size
  const dailyCoveredDays = missingDailyMonths > 0
    ? calendar.filter(date => date <= today && !monthlyMap.has(date.slice(0, 7))).length
    : calendar.length
  const dailyCoveredMorale = sum(active, 'morale')
  const legacyArchiveMorale = sum(totals, 'legacyArchiveMorale')
  const income = buildIncome(totals, incomeBook, totalMorale)
  const yearly = isYear ? buildYear(year, dailySeries, monthlyMap, totalMorale) : { monthlySeries: [], quarters: [], topMonths: [], peakMonth: null }
  const totalSourceCount = number(incomeBook?.total_count ?? sum(totals, 'count'))
  return {
    scope, targetDate, periodTitle: isYear ? `${year} 年度总结` : `${year} 年 ${month} 月总结`,
    previousLabel: isYear ? '较上年' : '较上月', hasData: totalMorale !== 0 || totalSourceCount > 0 || activeDays > 0, hasDailyGranularity,
    totalMorale, previousTotalMorale: previous, changePercent: previous ? (totalMorale - previous) / previous * 100 : null, totalSourceCount,
    calendarDays: calendar.length, elapsedDays, activeDays, dailyCoveredDays, dailyCoveredMorale, missingDailyMonths, legacyArchiveMorale,
    activeRate: percent(activeDays, missingDailyMonths > 0 && activeDays > 0 ? dailyCoveredDays : calendar.length),
    avgPerActiveDay: activeDays > 0 ? Math.round(dailyCoveredMorale / activeDays) : 0,
    avgPerNaturalDay: Math.round(totalMorale / Math.max(1, elapsedDays)), maxStreakDays, maxStreakRange,
    peakDay: isYear || hasDailyGranularity ? peakDay : null, dailySeries, ...yearly, ...income,
    persona: resolveTravelerPersona({ scope, totalMorale, activeDays, elapsedDays, maxStreakDays, eliteCount: income.eliteCount,
      eliteShare: percent(income.eliteMorale, totalMorale), chestShare: percent(income.chestMorale, totalMorale),
      monsterShare: percent(income.monsterMorale, totalMorale), taskShare: percent(income.taskMorale, totalMorale) })
  }
}
