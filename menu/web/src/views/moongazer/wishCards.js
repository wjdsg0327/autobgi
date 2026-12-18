import { lookup } from './upstream/domain/names'
import { UGC_PITY, UGC_PITY4, ugcItem, ugcPoolOf } from './upstream/domain/ugcWishes'
import { bannerOf, HARD_PITY, itemOf, RADIANCE_LIMIT } from './upstream/domain/wishes'
import { LOSE } from './upstream/domain/wishOdds'
import { wishes as labels } from './upstream/i18n/zh/wishes'

// 五星记录统一只显示 UP 或捕获明光，歪的五星保留空心星但不显示文字。
export function wishMark(tag) {
  if (!tag || tag === 'lost') return undefined
  return tag === 'radiance' ? 'radiance' : 'up'
}

// 标签文字与页面其它祈愿视图共用同一套映射。
export function wishMarkLabel(tag) {
  const mark = wishMark(tag)
  return mark === 'radiance' ? '捕获明光' : mark === 'up' ? 'UP' : undefined
}

// 普通祈愿与颂愿分别查询图鉴，缺少图鉴时保留记录原名。
export function wishItem(id, fallback = '') {
  const entry = itemOf(id)
  return entry ? lookup(entry.kind, entry.key) : { name: fallback || String(id) }
}

// 所有牌卡使用统一物品、保底、统计模型，颂愿不关联原神卡池版本。
function makePull(record, ugc) {
  const display = ugc ? ugcItem(record.itemId) : wishItem(record.itemId, record.name)
  return {
    ...record,
    name: display?.name || record.name || String(record.itemId),
    icon: display?.icon,
    version: !ugc && record.rank >= 4 ? bannerOf(record)?.version : undefined,
  }
}

// 将摘要的出货记录映射到同一份卡片明细，颂愿的序列与条形使用各自的间隔。
function cardPulls(records, tops, seconds, ugc = false) {
  const byId = new Map(records.map(record => [record.id, makePull(record, ugc)]))
  const ranked = rows => rows.map(row => ({ ...byId.get(row.id), pity: row.pity }))
  return { pulls: [...byId.values()], tops: ranked(tops), seconds: ranked(seconds) }
}

// 明光徽章在没有记录时显示待确认，预测仍采用游戏版本起始计数。
function radianceOf(pool) {
  const counter = pool.total ? pool.radiance : undefined
  const guaranteed = pool.total ? pool.guaranteed : undefined
  const chance = counter === undefined ? undefined : guaranteed || counter >= RADIANCE_LIMIT ? 1 : 1 - LOSE
  return { counter, guaranteed, chance }
}

// 原神按星级精确统计，星级未知的记录单独计入比例。
function poolCard(pool, records) {
  const novice = pool.key === 'novice'
  const event = pool.key === 'character' || pool.key === 'weapon'
  const chips = []
  if (event && pool.guaranteed) chips.push({
    label: labels.row.guaranteed,
    tip: pool.key === 'weapon' ? labels.row.guaranteedWeaponTip : labels.row.guaranteedTip,
    tone: 'accent',
  })
  if (pool.key === 'chronicled' && pool.total && !pool.fives.length) chips.push({ label: labels.row.noFive })
  if (novice && pool.pity >= HARD_PITY.novice) chips.push({ label: labels.row.noviceDone })
  const counts = [5, 4, 3, 0].map(rank => ({ rank, count: records.filter(record => (record.rank || 0) === rank).length }))
  return {
    ...pool,
    ...cardPulls(records, pool.fives, pool.fours),
    name: labels.pools[pool.key],
    group: 'genshin',
    top: 5,
    of: HARD_PITY[pool.key],
    second: { rank: 4, pity: pool.pity4, of: 10 },
    counts: counts.filter(row => row.rank || row.count),
    radiance: pool.key === 'character' ? radianceOf(pool) : undefined,
    novice,
    event,
    chips,
  }
}

// 千星奇域最高星级依颂愿而定，常驻的三星没有标明保底上限。
function ugcCard(pool, records) {
  const counts = [5, 4, 3, 2, 0].filter(rank => rank <= pool.top && (rank || pool.counts[0]))
    .map(rank => ({ rank, count: pool.counts[rank] ?? 0 }))
  return {
    ...pool,
    ...cardPulls(records, pool.tops, pool.seconds, true),
    key: `ugc-${pool.key}`,
    name: labels.ugcPools[pool.key],
    group: 'ugc',
    of: UGC_PITY,
    second: { rank: pool.top - 1, pity: pool.pity2, of: pool.top === 5 ? UGC_PITY4 : undefined },
    average: pool.tops.length ? pool.tops.reduce((sum, row) => sum + row.pity, 0) / pool.tops.length : undefined,
    counts,
    chips: [],
  }
}

// 两组卡池共用牌组，显示设置同时适用没有记录的颂愿。
export function buildWishCards(pools, byPool, ugcRecords, ugcPools, { hideEmpty, hideNovice }) {
  const genshin = pools.filter(pool => (!hideEmpty || pool.total) && (!hideNovice || pool.key !== 'novice'))
    .map(pool => poolCard(pool, byPool[pool.key]))
  const odes = ugcRecords.length ? ugcPools
    .filter(pool => !hideEmpty || pool.total)
    .map(pool => ugcCard(pool, ugcRecords.filter(record => ugcPoolOf(record.op) === pool.key))) : []
  return [...genshin, ...odes]
}

// 没有任何颂愿记录时不引入颂愿组，空卡池清单与牌组显示范围一致。
export function emptyPoolNames(pools, ugcRecords, ugcPools) {
  return [
    ...pools.filter(pool => !pool.total).map(pool => labels.pools[pool.key]),
    ...(ugcRecords.length ? ugcPools.filter(pool => !pool.total).map(pool => labels.ugcPools[pool.key]) : []),
  ]
}

// 序列按最高星级出货分段，未结束的一轮始终排在最上方。
export function wishRuns(pulls, rank, nominal) {
  const runs = []
  let start = 0
  let scale = nominal
  for (const [index, pull] of pulls.entries()) {
    if (pull.rank < rank || !pull.rank) continue
    const end = index + 1
    runs.push({ start, end, terminal: pull })
    scale = Math.max(scale, end - start)
    start = end
  }
  runs.push({ start, end: pulls.length })
  return { runs: runs.reverse(), scale: Math.max(scale, pulls.length - start) }
}

// 原神条形图按同星级间隔，颂愿四星则按四星及以上的间隔。
export function rankedWishRows(card, rank) {
  if (rank === card.top) return { rows: card.tops, current: card.pity, nominal: card.of }
  const exact = card.pulls.length - 1 - card.pulls.findLastIndex(pull => pull.rank === rank)
  return { rows: card.seconds, current: card.group === 'ugc' ? card.second.pity : exact, nominal: card.second.of ?? 10 }
}
