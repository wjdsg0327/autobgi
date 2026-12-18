// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 移植上游树脂估算：来源内先累计小数次数，周本按每个首领逐周计价。
import { familyOptions } from './customCharacter.js'
import { weaponFamilyOptions } from './customWeapon.js'
import { currentBosses, projectResin, WEEKLY_DISCOUNTS } from './daily.js'
import { planner as data } from './gameData.js'
import { lastWeeklyReset } from './gameTime.js'
import { MORA_EXP_GROUP, summaryGroup, WEEKLY_BOSS_GROUP, WORLD_BOSS_GROUP } from './plan.js'
import { CHARACTER_EXP, tierOf } from './planner.js'
import { lookup, materialData } from './names.js'
import { planner as labels } from '../i18n/zh/planner.js'
import { resinPlan } from '../i18n/zh/tasks.js'

// 与上游相同：每天自然恢复 180；浓缩、脆弱、须臾的估算折算值为 60。
const DAY = 86_400_000
const RESIN_A_DAY = 180
const RESIN_AN_ITEM = 60
const MORA_A_RESIN = 50
const WEEKLY_PRICE = { half: 30, full: 60 }
const PRICES = { book: 20, weapon: 20, worldBoss: 40, weeklyBoss: 60, exp: 20, mora: 20 }
const SOURCES = Object.keys(PRICES)

// 秘境按最低阶素材折算，周本掉落为该首领三种素材合计，低世界等级统一用五级表。
export const DROPS = {
  5: {
    mora: 52000, exp: 102500, book: 7.8, weapon: 16.708, worldBoss: 2.2, weeklyBoss: 1,
    extraMora: { book: 2050, weapon: 2200, worldBoss: 4450, weeklyBoss: 7600 },
  },
  6: {
    mora: 60000, exp: 122500, book: 10.12, weapon: 16.708, worldBoss: 2.2, weeklyBoss: 1.55,
    extraMora: { book: 2375, weapon: 2200, worldBoss: 4725, weeklyBoss: 8000 },
  },
  7: {
    mora: 60000, exp: 122500, book: 10.12, weapon: 16.708, worldBoss: 2.56, weeklyBoss: 2.1,
    extraMora: { book: 2375, weapon: 2200, worldBoss: 5200, weeklyBoss: 8100 },
  },
  8: {
    mora: 60000, exp: 122500, book: 10.12, weapon: 16.708, worldBoss: 2.56, weeklyBoss: 2.4,
    extraMora: { book: 2375, weapon: 2200, worldBoss: 6000, weeklyBoss: 8100 },
  },
  9: {
    mora: 60000, exp: 122500, book: 10.12, weapon: 16.708, worldBoss: 3, weeklyBoss: 2.4,
    extraMora: { book: 2375, weapon: 2200, worldBoss: 6000, weeklyBoss: 8100 },
  },
}

// 材料归类来自现有资料，转换组直接对应同一周本的三种掉落。
const BOOKS = new Set(familyOptions('book').flat())
const WEAPON_MATERIALS = new Set(weaponFamilyOptions('weapon').flat())
const WORLD_BOSS = new Set(familyOptions('boss').flat())
const WEEKLY_BOSS = new Map(data.convert.weekly.flatMap((boss, i) => boss.members.map(key => [key, i])))
export const RESIN_OPTIONS = ['mora', 'exp', 'worldBoss', 'domain']
const COVERS = { mora: ['mora'], exp: ['exp'], worldBoss: ['worldBoss'], domain: ['book', 'weapon'] }
const GROUPS = {
  book: summaryGroup([...BOOKS][0] ?? ''), weapon: summaryGroup([...WEAPON_MATERIALS][0] ?? ''),
  worldBoss: WORLD_BOSS_GROUP, weeklyBoss: WEEKLY_BOSS_GROUP, exp: MORA_EXP_GROUP, mora: MORA_EXP_GROUP,
}

// 设置兼容层供受限范围内的页面使用，同时兼容旧的单数键名。
export function parseResinSkips(value) {
  const saved = Array.isArray(value) ? value : []
  return RESIN_OPTIONS.filter(option => saved.includes(option))
}

// 来源与汇总分组使用相同标识，便于标题显示同一份总估算的分项。
export function sourceGroup(source) {
  return GROUPS[source]
}

// 防止浮点误差把整数次数多进位一次。
const whole = runs => Math.ceil(runs - 1e-9)

// 本周使用剩余优惠，后续每周恢复三次；每个首领每周至多领取一次。
function weeklyResin(runs, half) {
  let resin = 0
  const limit = Math.min(WEEKLY_DISCOUNTS, Math.max(0, half?.limit ?? WEEKLY_DISCOUNTS))
  for (let week = 1; week <= Math.max(0, ...runs); week++) {
    const claims = runs.filter(count => count >= week).length
    const cheap = Math.min(claims, week === 1 ? Math.min(limit, Math.max(0, half?.left ?? limit)) : limit)
    resin += cheap * WEEKLY_PRICE.half + (claims - cheap) * WEEKLY_PRICE.full
  }
  return resin
}

// 仅计仍不足且可由树脂获得的材料；合成、异梦溶媒转换后的库存由规划材料行提供。
export function estimateResin(lines, { worldLevel, convertWeekly = false, halfPriced, skips = [] } = {}) {
  const drops = DROPS[Math.min(9, Math.max(5, worldLevel ?? 9))] ?? DROPS[9]
  const runs = { book: 0, weapon: 0, worldBoss: 0, weeklyBoss: 0, exp: 0, mora: 0 }
  const bosses = new Map()
  let mora = 0
  for (const { key, need, have } of lines) {
    const short = need - have
    if (short <= 0) continue
    const boss = WEEKLY_BOSS.get(key)
    if (key === 'Mora') mora = short
    else if (key === CHARACTER_EXP) runs.exp += short / drops.exp
    else if (BOOKS.has(key)) runs.book += short * 3 ** tierOf(key) / drops.book
    else if (WEAPON_MATERIALS.has(key)) runs.weapon += short * 3 ** tierOf(key) / drops.weapon
    else if (WORLD_BOSS.has(key)) runs.worldBoss += short / drops.worldBoss
    else if (boss !== undefined) bosses.set(boss, [...(bosses.get(boss) ?? []), short])
  }
  // 允许转换时累计三种缺口，否则按需求最多的素材占三分之一掉落计算。
  const weekly = [...bosses.values()].map(shorts => whole(
    (convertWeekly ? shorts.reduce((sum, n) => sum + n, 0) : Math.max(...shorts) * 3) / drops.weeklyBoss,
  ))
  runs.weeklyBoss = weekly.reduce((sum, n) => sum + n, 0)
  for (const source of parseResinSkips(skips).flatMap(option => COVERS[option])) runs[source] = 0
  if (skips.includes('mora')) mora = 0
  // 所有副本的附带摩拉与每点树脂的摩拉奖励均抵扣，周本始终按全价奖励计。
  for (const source of SOURCES) {
    mora -= runs[source] * ((drops.extraMora[source] ?? 0) + PRICES[source] * MORA_A_RESIN)
  }
  runs.mora = Math.max(0, mora) / (drops.mora + PRICES.mora * MORA_A_RESIN)
  const rows = SOURCES.map(source => ({
    source, runs: whole(runs[source]),
    resin: source === 'weeklyBoss' ? weeklyResin(weekly, halfPriced) : whole(runs[source]) * PRICES[source],
  })).filter(row => row.runs > 0)
  return { rows, resin: rows.reduce((sum, row) => sum + row.resin, 0), weeks: Math.max(0, ...weekly) }
}

// 总天数取恢复所需时间与最后一周周本开放时间中较晚的一个。
export function resinDays({ resin, weeks }, now, stock = 0) {
  const byResin = Math.max(0, (resin - stock) / RESIN_A_DAY)
  const byWeeks = weeks > 1 ? (lastWeeklyReset(now) - now) / DAY + (weeks - 1) * 7 : 0
  return byWeeks > byResin ? { days: Math.ceil(byWeeks), weeks } : { days: Math.ceil(byResin) }
}

// 道具仅在说明中展示折合天数，不自动消耗玩家保留的脆弱、须臾树脂。
export function itemDays(count) {
  return count * RESIN_AN_ITEM / RESIN_A_DAY
}

// 估算条件使用快照的世界等级和周本状态，并按当前时间跨周刷新。
export function resinTerms(account, plan, takenAt, now) {
  const bosses = account.tasks?.weeklyBosses
  return {
    worldLevel: account.player?.wl,
    convertWeekly: plan.convert?.includes('weekly') ?? false,
    halfPriced: bosses && currentBosses(bosses, takenAt, now),
    skips: parseResinSkips(plan.resinSkips ?? plan.resinSkip),
  }
}

// 库存只在整体估算扣一次，单卡和分组估算均保留未抵扣的数值。
export function resinStock(account, now) {
  const resin = account.tasks?.resin
  return (resin ? projectResin(resin, now).value : 0) + (account.materials.get('CondensedResin') ?? 0) * RESIN_AN_ITEM
}

// 页面与编辑器共享分项说明，避免同一种来源在不同入口显示不同口径。
export const RESIN_SOURCE_NAMES = {
  book: labels.books, weapon: labels.weaponMaterials, worldBoss: resinPlan.places.worldBoss,
  weeklyBoss: resinPlan.places.weekly, exp: resinPlan.blossomParts.exp, mora: resinPlan.blossomParts.mora,
}
export const RESIN_OPTION_NAMES = {
  mora: RESIN_SOURCE_NAMES.mora, exp: RESIN_SOURCE_NAMES.exp,
  worldBoss: RESIN_SOURCE_NAMES.worldBoss, domain: labels.resin.domain,
}
export function resinBreakdown(estimate, now) {
  return [...estimate.rows.map(row => {
    const { days, weeks } = resinDays({ resin: row.resin, weeks: row.source === 'weeklyBoss' ? estimate.weeks : 0 }, now)
    return `${RESIN_SOURCE_NAMES[row.source]} · ${labels.resin.runs(row.runs)} · ${row.resin} ${labels.resin.unit} · ${labels.resin.days(days, weeks)}`
  }), labels.resin.cardNote]
}

// 总计说明补充世界等级、排除来源以及背包中尚未计入的树脂道具。
export function resinHowLines(account, plan) {
  const { how } = labels.resin
  const lines = [how.drops(account.player?.wl), how.days, how.excluded, how.cards]
  const skips = parseResinSkips(plan.resinSkips ?? plan.resinSkip)
  if (skips.length) lines.push(how.skipped(skips.map(option => RESIN_OPTION_NAMES[option]).join(labels.listSeparator)))
  const kept = ['FragileResin', 'TransientResin'].map(key => ({ key, count: account.materials.get(key) ?? 0 })).filter(item => item.count > 0)
  if (kept.length) lines.push(how.items(
    kept.map(item => resinPlan.item(materialData(item.key).name, item.count)).join(labels.listSeparator),
    String(Math.round(itemDays(kept.reduce((sum, item) => sum + item.count, 0)) * 10) / 10),
  ))
  return lines
}

// 规划卡与草稿编辑器共用数值格式，分项说明使用同一估算口径。
export function resinEstimateLabel(value, now) {
  const { days, weeks } = resinDays(value, now)
  return `${value.resin.toLocaleString('en-US')} ${labels.resin.unit} · ${labels.resin.days(days, weeks)}`
}

// 树脂来源图标沿用材料图鉴中可用的游戏图标。
export function resinSourceIcon(source) {
  const key = source === 'book' ? [...BOOKS][0] : source === 'weapon' ? [...WEAPON_MATERIALS][0]
    : source === 'worldBoss' ? [...WORLD_BOSS][0] : source === 'weeklyBoss' ? data.convert.weekly[0]?.members[0]
      : source === 'exp' ? CHARACTER_EXP : 'Mora'
  return key ? materialData(key).icon : lookup('materials', 'Mora').icon
}
