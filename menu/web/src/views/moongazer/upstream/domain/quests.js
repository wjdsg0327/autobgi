// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 移植望月 v0.6.6 的任务图鉴、快照进度与分组规则。
import { collection } from './gameData.js'

export const QUEST_KINDS = ['archon', 'story', 'world', 'hangout']
export const QUESTS = collection.quests.filter(q => QUEST_KINDS.includes(q.kind))

// 互斥分支按整组状态筛选和计数，明细仍保留各分支自己的状态。
const statusOf = row => row.chosen ?? row.status

export function questView(account) {
  const finished = account.collections?.quests
  if (!finished) return undefined
  const { activeQuests, hangoutEndings, hangouts } = account.collections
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
    const missed = info.missedAfter !== undefined && finished.has(info.missedAfter) && (info.missedActive || !accepted)
    return { info, status: done === total ? 'done' : missed ? 'missed' : done > 0 || accepted ? 'progress' : 'todo', done, total }
  })

  // 完成任一分支即可完成整组，优先级高于进行中的分支。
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
      : states.every(state => state === 'missed') ? 'missed' : 'todo'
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
      (city === 'all' || String(info.city ?? 'other') === city) &&
      (status === 'all' || (statusOf(row) ?? 'unread') === status) &&
      (!q || [info.series, info.act, info.title, summaryKnown(row) ? info.desc : undefined].some(value => value?.toLowerCase().includes(q)))
  })
}

// 同名系列按类型区分，互斥组优先于系列。
function groupKey({ choice, series, kind }) {
  if (choice) return `choice-${choice}`
  if (series) return `${kind}:${series}`
}

export function questItems(view, filters) {
  // 分组进度和共同地区始终来自完整图鉴，筛选仅影响显示的子项。
  const members = new Map()
  for (const row of view.rows) {
    const key = groupKey(row.info)
    if (!key) continue
    if (!members.has(key)) members.set(key, [])
    members.get(key).push(row)
  }
  const items = new Map()
  for (const row of listedQuests(view, filters)) {
    const { info, status, done, total } = row
    const { kind, city, series } = info
    const key = groupKey(info) ?? `${kind}-${info.hangout ?? info.quests[0]}`
    const all = members.get(key)
    if (!all) {
      items.set(key, { key, kind, rows: [row], city, status, done, total })
      continue
    }
    // 保持首个命中条目的顺序，后续命中追加到同一组。
    const item = items.get(key)
    if (item) {
      item.rows.push(row)
      continue
    }
    const group = { key, kind, rows: [row] }
    if (all.every(m => m.info.city === city)) group.city = city
    if (info.choice) {
      items.set(key, { ...group, choice: true, status: row.chosen, done: 0, total: 0 })
      continue
    }
    // 系列按已完成的章节数统计，任一章节未读取则整组状态未知。
    const available = all.filter(m => m.status !== 'missed')
    const completed = available.filter(m => m.status === 'done').length
    // 系列分母同样排除错过项；全部错过时保留独立状态供排序与展示。
    const state = !available.length ? 'missed' : available.some(m => !m.status) ? undefined : completed === available.length ? 'done'
      : available.some(m => m.status === 'progress' || m.status === 'done') ? 'progress' : 'todo'
    items.set(key, { ...group, series, status: state, done: completed, total: available.length })
  }
  // 默认顺序保持稳定，错过组及组内错过条目均置后。
  return [...items.values()].map(item => ({ ...item, rows: [...item.rows].sort((a, b) => Number(a.status === 'missed') - Number(b.status === 'missed')) }))
    .sort((a, b) => Number(a.status === 'missed') - Number(b.status === 'missed'))
}
