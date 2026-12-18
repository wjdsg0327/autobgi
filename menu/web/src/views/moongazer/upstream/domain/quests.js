// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 移植望月 v0.6.6 的任务图鉴、快照进度与分组规则。
import { collection } from './gameData.js'
import { fitsPicks } from '../lib/picks.js'
import { achievementView } from './achievements.js'

export const QUEST_KINDS = ['archon', 'story', 'world', 'hangout']
export const QUESTS = collection.quests.filter(q => QUEST_KINDS.includes(q.kind))

// 互斥分支按整组状态筛选和计数，明细仍保留各分支自己的状态。
const statusOf = row => row.chosen ?? row.status

export function questView(account) {
  const finished = account.collections?.quests
  if (!finished) return undefined
  const { activeQuests, hangoutEndings, hangouts } = account.collections
  const achievementState = account.achievements && achievementView(account.achievements)
  const rows = QUESTS.map(info => {
    // 邀约按已领取结局统计，缺少整份邀约数据时状态未知。
    if (info.kind === 'hangout') {
      if (!hangoutEndings) return { info, done: 0, total: 0 }
      const { claimed, total } = hangoutEndings.get(info.hangout ?? 0) ?? { claimed: 0, total: 0 }
      const status = total > 0 && claimed === total ? 'done' : claimed > 0 ? 'progress' : 'todo'
      return { info, status, done: claimed, total }
    }
    // 章节中有已接取或已完成的主任务即视为开始。
    const done = info.quests.filter(id => finished.has(id)).length
    const total = info.quests.length
    const accepted = info.quests.some(id => activeQuests?.has(id))
    // 截止任务完成后，已接取任务仅在明确会被移除时判为错过；完成状态始终优先。
    const passed = (info.missedAfter !== undefined && finished.has(info.missedAfter)) || (info.missedWith && account.weapons.some(weapon => weapon.key === info.missedWith))
    const missed = passed && (info.missedActive || !accepted)
    const parts = info.parts?.map((name, index) => ({ id: info.quests[index] ?? 0, name, status: finished.has(info.quests[index]) ? 'done' : activeQuests?.has(info.quests[index]) ? 'progress' : 'todo' }))
    const levels = new Map(account.characters.map(character => [character.key, character.level]))
    const needsMet = info.needs?.characters && levels.size ? (info.needs.any ? info.needs.characters.some(key => (levels.get(key) ?? 0) >= (info.needs.level ?? 1)) : info.needs.characters.every(key => (levels.get(key) ?? 0) >= (info.needs.level ?? 1))) : undefined
    const achievements = info.achievements?.flatMap(id => { const found = achievementState?.series.flatMap(series => series.rows).find(item => item.info.id === id); return found ? [{ info: found.info, done: found.done }] : [] })
    return { info, status: done === total ? 'done' : missed ? 'missed' : done > 0 || accepted ? 'progress' : 'todo', done, total, parts, needsMet, achievements: achievements?.length ? achievements : undefined }
  })

  // 完成任一分支即可完成整组，进行中其次；其他分支统一为待办，避免组徽章与明细冲突。
  const choices = new Map()
  for (const row of rows) {
    const id = row.info.choice
    if (!id) continue
    if (!choices.has(id)) choices.set(id, [])
    choices.get(id).push(row)
  }
  for (const members of choices.values()) {
    const states = members.map(row => row.status)
    const chosen = states.includes('done') ? 'done' : states.includes('progress') ? 'progress'
    : 'todo'
    for (const row of members) row.chosen = chosen
  }

  // 仅以互斥组首条任务计数，未采集邀约时不计入分母。
  const kinds = {}
  for (const kind of QUEST_KINDS) {
    if (kind === 'hangout' && !hangoutEndings) continue
    const counted = rows.filter(row => row.info.kind === kind && statusOf(row) !== 'missed' &&
      (!row.info.choice || row.info.choice === row.info.quests[0]))
    kinds[kind] = { done: counted.filter(row => statusOf(row) === 'done').length, total: counted.length }
  }
  return { rows, kinds, endings: hangouts }
}

// 简介仅在任务自身已开始或完成时公开，互斥组完成不会解锁未选分支的简介。
export const summaryKnown = row => row.status === 'done' || row.status === 'progress'

// 搜索覆盖系列、章节、标题和已公开的描述，允许单独查看未读取的邀约。
export function listedQuests(view, { kind, city, status, query }) {
  const q = query.trim().toLowerCase()
  return view.rows.filter(row => {
    const { info } = row
    return (kind === 'all' || info.kind === kind) &&
      fitsPicks(Array.isArray(city) ? city : city === 'all' ? [] : [city], value => String(info.city ?? 'other') === value) &&
      fitsPicks(Array.isArray(status) ? status : status === 'all' ? [] : [status], value => (statusOf(row) ?? 'unread') === value) &&
      (!q || [info.series, info.act, info.title, ...(info.parts ?? []), summaryKnown(row) ? info.desc : undefined].some(value => value?.toLowerCase().includes(q)))
  })
}

// 同名系列按类型区分，互斥组优先于系列。
function groupKey({ choice, series, kind }) {
  if (choice) return `choice-${choice}`
  if (series) return `${kind}:${series}`
}

export function questItems(view, filters) {
  // 系列进度和共同地区始终来自完整图鉴，筛选仅影响显示的子项；互斥组沿用上游的独立聚合。
  const members = new Map()
  for (const row of view.rows) {
    if (!row.info.series) continue
    const key = `${row.info.kind}:${row.info.series}`
    if (!members.has(key)) members.set(key, [])
    members.get(key).push(row)
  }
  const items = new Map()
  for (const row of listedQuests(view, filters)) {
    const { info } = row
    if (info.choice) {
      const key = `choice-${info.choice}`
      const item = items.get(key)
      if (item) item.rows.push(row)
      else {
        const all = view.rows.filter(member => member.info.choice === info.choice)
        const cities = new Set(all.map(member => member.info.city))
        items.set(key, { key, kind: info.kind, choice: true, rows: [row], ...(cities.size === 1 ? { city: info.city } : {}), status: row.chosen, done: 0, total: 0 })
      }
      continue
    }
    const key = info.series ? `${info.kind}:${info.series}` : `${info.kind}-${info.hangout ?? info.quests[0]}`
    const all = info.series ? members.get(key) : undefined
    if (!all) {
      items.set(key, { key, kind: info.kind, rows: [row], city: info.city, status: row.status, done: row.done, total: row.total })
      continue
    }
    const item = items.get(key)
    if (item) {
      item.rows.push(row)
      continue
    }
    const cities = new Set(all.map(member => member.info.city))
    // 系列按已完成的章节数统计，任一章节未读取则整组状态未知。
    const counted = all.filter(member => member.status !== 'missed')
    const completed = counted.filter(member => member.status === 'done').length
    // 系列分母同样排除错过项；全部错过时保留独立状态供排序与展示。
    const state = counted.some(member => !member.status) ? undefined : counted.length === 0 ? 'missed'
      : completed === counted.length ? 'done' : counted.some(member => member.status !== 'todo') ? 'progress' : 'todo'
    items.set(key, { key, kind: info.kind, series: info.series, rows: [row], ...(cities.size === 1 ? { city: all[0]?.info.city } : {}), status: state, done: completed, total: counted.length })
  }
  // 保持上游图鉴顺序，组内任务按原顺序展示。
  return [...items.values()]
}
