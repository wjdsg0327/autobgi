import { characters, weapons, artifacts } from '../../upstream/domain/good.js'
import { travelerGains } from '../../upstream/domain/travelerGains.js'
import { parseGear } from './gear.js'

// 复用 GOOD 校验，补回本地解析器已经重命名的字段，避免传入 Vue 代理和整份快照。
const list = value => Array.isArray(value) ? value : []
function original(items) {
  return list(items).filter(Boolean).map(item => ({ ...item,
    gi_guid: item.guid == null && item.gi_guid == null ? undefined : String(item.guid ?? item.gi_guid),
    gi_rolls: item.rolls ?? item.gi_rolls,
    unactivatedSubstats: list(item.unactivatedSubstats),
    elixirCrafted: item.elixirCrafted === true || item.elixerCrafted === true,
  }))
}
export function sourceOf(account = {}) {
  return {
    characters: characters(account?.characters), weapons: weapons(original(account?.weapons)),
    artifacts: artifacts(original(account?.artifacts)),
    travelerGains: account?.travelerGains ? JSON.parse(JSON.stringify(account.travelerGains))
      : travelerGains(account?.collections?.quests instanceof Set ? account : {}),
  }
}

// 兼容按槽位存储的衣装数据，以及已经解析成数组的游戏队伍。
export function partiesFrom(...sources) {
  for (const data of sources) {
    const wardrobe = data?.gi_wardrobe ?? data?.wardrobe
    const teams = wardrobe?.teams ?? data?.parties ?? data?.teams
    if (!teams || typeof teams !== 'object') continue
    return { currentParty: wardrobe?.currentTeam ?? data.currentParty,
      parties: Object.entries(teams).map(([slot, team]) => ({
        slot: Number(team?.slot ?? slot), name: String(team?.name ?? '').trim(),
        characters: list(team?.characters ?? team?.members ?? team).filter(k => typeof k === 'string'),
      })) }
  }
}

// 旧字段仅用于缺省读取，写回时保留原文中的扩展属性。
export function documentOf(raw) {
  const priority = list(raw.priority)
  return parseGear({ ...raw, picked: raw.picked ?? raw.choices,
    tiers: raw.tiers ?? (typeof priority[0] === 'string' ? [priority] : priority) })
}
