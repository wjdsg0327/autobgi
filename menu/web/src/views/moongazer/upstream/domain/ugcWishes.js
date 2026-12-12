// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月 v0.6.2 的千星奇域颂愿统计，来源与许可见本目录 LICENSE。
import { wishes as data } from './gameData.js'

// 旧版图鉴尚未包含千星奇域时，仍可按记录保存的名称和星级展示。
const ITEMS = data.ugcItems ?? {}
export const ugcItem = itemId => ITEMS[itemId]
export const ugcRanks = () => Object.fromEntries(Object.entries(ITEMS).map(([id, item]) => [id, item.rank]))

// 不同活动颂愿共用保底，常驻颂愿单独统计且最高为四星。
export const UGC_POOLS = ['event', 'standard']
export const ugcPoolOf = op => op === 1000 ? 'standard' : 'event'
export const UGC_PITY = 70
export const UGC_PITY4 = 10
const TOP = { event: 5, standard: 4 }

// 输入按记录编号从旧到新排列，游戏说明标注最高星级 70 抽内出现。
export function summarizeUgc(records) {
  return UGC_POOLS.map(key => {
    const top = TOP[key]
    const own = records.filter(record => ugcPoolOf(record.op) === key)
    const tops = []
    const seconds = []
    const counts = { 5: 0, 4: 0, 3: 0, 2: 0 }
    let pity = 0
    let pity2 = 0
    for (const record of own) {
      pity++
      pity2++
      counts[record.rank] = (counts[record.rank] ?? 0) + 1
      if (record.rank >= top) {
        tops.push({ ...record, pity })
        pity = 0
        pity2 = 0
      } else if (record.rank === top - 1) {
        // 活动颂愿同时保存距上一四星或五星、距上次五星的抽数。
        if (top === 5) seconds.push({ ...record, pity: pity2, run: pity })
        pity2 = 0
      }
    }
    return {
      key,
      top,
      total: own.length,
      first: own[0]?.time,
      last: own.at(-1)?.time,
      pity,
      pity2,
      tops: tops.reverse(),
      seconds: seconds.reverse(),
      counts,
    }
  })
}
