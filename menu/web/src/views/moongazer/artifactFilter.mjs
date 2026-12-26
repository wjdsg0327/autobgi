// 圣遗物筛选保持为无框架纯模块，便于页面和 Node 校验复用同一套规则。
export const ARTIFACT_SUBSTAT_OPTIONS = [
  { key: 'critRate_', label: '暴击率', percent: true, presets: [2.7, 3.1, 3.5, 3.9] },
  { key: 'critDMG_', label: '暴击伤害', percent: true, presets: [5.4, 6.2, 7.0, 7.8] },
  { key: 'atk_', label: '攻击力%', percent: true, presets: [4.1, 4.7, 5.3, 5.8] },
  { key: 'hp_', label: '生命值%', percent: true, presets: [4.1, 4.7, 5.3, 5.8] },
  { key: 'def_', label: '防御力%', percent: true, presets: [5.1, 5.8, 6.6, 7.3] },
  { key: 'enerRech_', label: '元素充能效率', percent: true, presets: [4.5, 5.2, 5.8, 6.5] },
  { key: 'eleMas', label: '元素精通', percent: false, presets: [16, 19, 21, 23] },
  { key: 'atk', label: '攻击力', percent: false, presets: [] },
  { key: 'hp', label: '生命值', percent: false, presets: [] },
  { key: 'def', label: '防御力', percent: false, presets: [] },
]

export const ARTIFACT_RARITY_OPTIONS = [
  { value: null, label: '全部星级' }, { value: '5', label: '5★' },
  { value: '4', label: '4★' }, { value: '3-', label: '3★及以下' },
]
export const ARTIFACT_LEVEL_OPTIONS = [
  { value: null, label: '全部等级' }, { value: '0', label: '+0 未强化' },
  { value: '1-19', label: '1~19 强化中' }, { value: '20', label: '+20 满级' },
]
export const ARTIFACT_SORT_OPTIONS = [
  { value: 'default', label: '默认排序' }, { value: 'acquired', label: '最新获取' },
  { value: 'critValue', label: '双暴分' }, { value: 'rolls', label: '总强化次数' },
]
export const ARTIFACT_SORT_VALUES = ARTIFACT_SORT_OPTIONS.map(option => option.value)

// 上游中文表把百分比主副词条与整数词条使用了同一个基础名称。
export function formatFilterStatLabel(key, labelOf) {
  const base = labelOf ? labelOf(key) : key
  const fallback = base == null || base === '' ? key : String(base)
  if (key === 'hp_' || key === 'atk_' || key === 'def_') {
    const name = { hp_: '生命值', atk_: '攻击力', def_: '防御力' }[key]
    return fallback.endsWith('%') ? fallback : `${name}%`
  }
  if (key === 'hp' || key === 'atk' || key === 'def') {
    return { hp: '生命值', atk: '攻击力', def: '防御力' }[key]
  }
  return fallback
}

// GUID 只能按十进制字符串比较，避免 64 位游戏编号丢失精度。
export function compareGuidDesc(a, b) {
  const normalize = value => {
    const text = value == null ? '' : String(value)
    if (!/^\d+$/.test(text)) return null
    return text.replace(/^0+(?=\d)/, '')
  }
  const left = normalize(a)
  const right = normalize(b)
  if (left === null || right === null) return left === null && right === null ? 0 : left === null ? 1 : -1
  return left.length !== right.length ? right.length - left.length : right.localeCompare(left)
}

function artifactOf(row) { return row?.artifact ?? row ?? {} }
function mergedSubstats(artifact, includeUnactivated) {
  const values = new Map()
  const add = list => (Array.isArray(list) ? list : []).forEach(item => {
    if (!item?.key) return
    const value = Number(item.value)
    if (Number.isFinite(value) && (!values.has(item.key) || value > values.get(item.key))) values.set(item.key, value)
  })
  add(artifact?.substats)
  if (includeUnactivated) add(artifact?.unactivatedSubstats)
  return values
}

export function mainStatOptions(rows, { slot = null, set = null, onlyFree = false, rarity = null, level = null } = {}, labelOf) {
  const counts = new Map()
  for (const row of rows ?? []) {
    const artifact = artifactOf(row)
    if (slot !== null && artifact.slotKey !== slot || set !== null && artifact.setKey !== set || onlyFree && artifact.location !== '') continue
    if (rarity === '5' && artifact.rarity !== 5 || rarity === '4' && artifact.rarity !== 4 || rarity === '3-' && artifact.rarity > 3) continue
    if (level === '0' && artifact.level !== 0 || level === '1-19' && (artifact.level < 1 || artifact.level > 19) || level === '20' && artifact.level !== 20) continue
    const key = artifact.mainStatKey
    if (key) counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  const collator = new Intl.Collator('zh-CN')
  return [...counts].map(([value, count]) => ({ value, label: formatFilterStatLabel(value, labelOf), count }))
    .sort((a, b) => b.count - a.count || collator.compare(a.label, b.label))
}

export function artifactCritValue(artifact, includeUnactivated = true) {
  const values = mergedSubstats(artifact, includeUnactivated)
  return (values.get('critRate_') ?? 0) * 2 + (values.get('critDMG_') ?? 0)
}

export function matchesSubstats(artifact, { substats = [], mode = 'all', minMatch = 1, includeUnactivated = true } = {}) {
  if (!substats.length) return true
  const values = mergedSubstats(artifact, includeUnactivated)
  const matched = substats.filter(item => {
    if (!item?.key || !values.has(item.key)) return false
    if (item.minValue === null || item.minValue === undefined || item.minValue === '') return true
    const minimum = Number(item.minValue)
    return !Number.isFinite(minimum) || values.get(item.key) + 0.05 >= minimum
  }).length
  if (mode === 'atLeast') return matched >= Math.min(Math.max(1, Math.floor(Number(minMatch)) || 1), substats.length)
  return matched === substats.length
}

function matchesRange(artifact, rarity, level) {
  return (rarity === null || rarity === undefined || rarity === '' || rarity === '5' && artifact.rarity === 5 || rarity === '4' && artifact.rarity === 4 || rarity === '3-' && artifact.rarity <= 3)
    && (level === null || level === undefined || level === '' || level === '0' && artifact.level === 0 || level === '1-19' && artifact.level >= 1 && artifact.level <= 19 || level === '20' && artifact.level === 20)
}

export function filterAndSortArtifacts(rows, filters = {}) {
  const includeUnactivated = filters.includeUnactivated !== false
  const indexed = (rows ?? []).map((row, index) => ({ row, index }))
  const filtered = indexed.filter(({ row }) => {
    const artifact = artifactOf(row)
    const query = String(filters.query ?? '').trim().toLowerCase()
    return (filters.slot == null || artifact.slotKey === filters.slot)
      && (filters.set == null || artifact.setKey === filters.set)
      && (!filters.onlyFree || artifact.location === '')
      && (!query || String(row.setName ?? '').toLowerCase().includes(query))
      && matchesRange(artifact, filters.rarity ?? null, filters.level ?? null)
      && (filters.mainStat == null || artifact.mainStatKey === filters.mainStat)
      && matchesSubstats(artifact, filters)
  })
  const sort = filters.sort ?? 'default'
  if (sort !== 'default') filtered.sort((left, right) => {
    const a = artifactOf(left.row), b = artifactOf(right.row)
    let result = 0
    if (sort === 'acquired') result = compareGuidDesc(a.guid, b.guid)
    else if (sort === 'critValue') result = artifactCritValue(b, includeUnactivated) - artifactCritValue(a, includeUnactivated)
    else if (sort === 'rolls') result = (b.totalRolls == null ? -1 : b.totalRolls) - (a.totalRolls == null ? -1 : a.totalRolls)
    return result || left.index - right.index
  })
  return filtered.map(entry => entry.row)
}
