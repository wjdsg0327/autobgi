// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 移植望月 9d045d1：全量摆设分类、图纸进度与背包数量，来源与许可见上级 LICENSE。
import { collection as data } from './gameData.js'
import { FURNISHINGS, hasBlueprint } from './furnishing.js'

// 类型名称去重，主类型决定分类，允许同一摆设同时用于室内与室外。
const types = data.furnishingTypes
export const CODEX = [...FURNISHINGS].flatMap(([id, info]) => {
  const of = info.types.flatMap(type => types[type] ?? [])
  const [main] = of
  if (!main) return []
  return [{
    id, info,
    types: [...new Set(of.map(type => type.name))],
    category: main.category,
    indoor: of.some(type => !type.outdoor),
    outdoor: of.some(type => type.outdoor),
    origin: hasBlueprint(info) ? 'craft' : info.price === undefined ? 'other' : 'tubby',
  }]
})

// 进度只统计真实存在图纸的摆设，不能学习的配方不进入分母。
export const BLUEPRINT_TOTAL = CODEX.filter(entry => entry.origin === 'craft').length
export const CODEX_CATEGORIES = (() => {
  const found = new Map()
  for (const { category, indoor, origin } of CODEX) {
    const held = found.get(category) ?? { outdoor: !indoor, blueprints: 0 }
    if (origin === 'craft') held.blueprints += 1
    found.set(category, held)
  }
  return [...found]
    .sort(([, a], [, b]) => Number(a.outdoor) - Number(b.outdoor))
    .map(([name, { blueprints }]) => ({ name, blueprints }))
})()

// 未读取保留 undefined；已读取的空集合或空背包才表示零。
export function codexView(account) {
  const blueprints = account.collections?.blueprintIds
  const bag = account.furnishings
  if (!blueprints && !bag) return undefined
  const rows = CODEX.map(entry => ({
    ...entry,
    blueprint: entry.origin !== 'craft' ? 'none'
      : !blueprints ? 'notRead' : blueprints.has(entry.id) ? 'learned' : 'notLearned',
    have: bag && (bag.get(entry.id) ?? 0),
  }))
  const learnedIn = new Map()
  for (const { blueprint, category } of rows) {
    if (blueprint === 'learned') learnedIn.set(category, (learnedIn.get(category) ?? 0) + 1)
  }
  return {
    rows,
    learned: blueprints && [...learnedIn.values()].reduce((sum, count) => sum + count, 0),
    learnedIn,
    held: bag && rows.filter(row => (row.have ?? 0) > 0).length,
  }
}

// 所有条件取交集；搜索仅匹配名称，双场景摆设同时出现在两种位置中。
export function listedCodex(view, filters) {
  const { category, place, rarity, origin, blueprint } = filters
  const query = filters.query.trim().toLowerCase()
  return view.rows.filter(row =>
    (category === null || row.category === category) &&
    (place === 'all' || row[place]) &&
    (rarity === 0 || row.info.rarity === rarity) &&
    (origin === 'all' || row.origin === origin) &&
    (blueprint === 'all' || row.blueprint === blueprint) &&
    (query === '' || row.info.name.toLowerCase().includes(query)),
  )
}
