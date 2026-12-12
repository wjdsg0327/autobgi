export const tokenizeWorkspaceSearch = value => String(value || '')
  .trim()
  .toLocaleLowerCase('zh-CN')
  .split(/\s+/)
  .filter(Boolean)

export const workspaceDateTimestamp = value => {
  const timestamp = value ? Date.parse(value) : 0
  return Number.isFinite(timestamp) ? timestamp : 0
}

export const normalizeWorkspaceDate = value => {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) || date.getUTCFullYear() < 2000 ? '' : date.toISOString()
}

export const normalizeWorkspaceMember = member => {
  if (typeof member === 'string') return { groupName: member, sort: 0, exists: true }
  return {
    groupName: String(member?.groupName || member?.groupKey || member?.name || ''),
    sort: Number(member?.sort) || 0,
    exists: member?.exists !== false
  }
}

export const normalizeWorkspaceCollection = (collection, fallbackColor = '#d94c8c') => {
  const members = (Array.isArray(collection?.members) ? collection.members : [])
    .map(normalizeWorkspaceMember)
    .filter(member => member.groupName)
    .sort((a, b) => a.sort - b.sort)
  const validCount = members.filter(member => member.exists).length
  return {
    id: Number(collection?.id) || 0,
    kind: collection?.kind || '',
    name: String(collection?.name || ''),
    color: collection?.color || fallbackColor,
    sort: Number(collection?.sort) || 0,
    members,
    validCount,
    missingCount: members.length - validCount
  }
}

export const normalizeWorkspaceGroup = group => ({
  name: String(group?.name || group?.groupName || group?.groupKey || ''),
  projectCount: Number(group?.projectCount) || 0,
  enabledProjectCount: Number(group?.enabledProjectCount) || 0,
  disabledProjectCount: Number(group?.disabledProjectCount) || 0,
  updatedAt: normalizeWorkspaceDate(group?.updatedAt),
  lastStartedAt: normalizeWorkspaceDate(group?.lastStartedAt),
  favorite: Boolean(group?.favorite),
  customSort: Number(group?.customSort ?? group?.sort) || 0,
  categoryIds: Array.isArray(group?.categoryIds) ? group.categoryIds.map(Number).filter(Boolean) : [],
  readError: String(group?.readError || '')
})

export const unwrapWorkspaceResponse = response => {
  const outer = response?.data ?? response ?? {}
  return outer?.data ?? outer
}

export const moveWorkspaceItem = (items, fromIndex, toIndex) => {
  if (fromIndex < 0 || toIndex < 0 || fromIndex >= items.length || toIndex >= items.length || fromIndex === toIndex) return [...items]
  const next = [...items]
  const [item] = next.splice(fromIndex, 1)
  next.splice(toIndex, 0, item)
  return next
}

export const buildLegacyWorkspaceMigration = ({ quickSets, lastStartTimes } = {}) => {
  const normalizedQuickSets = (Array.isArray(quickSets) ? quickSets : [])
    .map(item => ({
      name: String(item?.name || '').trim(),
      members: Array.isArray(item?.members) ? item.members.map(String).filter(Boolean) : []
    }))
    .filter(item => item.name)
  const normalizedLastStartTimes = lastStartTimes && typeof lastStartTimes === 'object' && !Array.isArray(lastStartTimes)
    ? lastStartTimes
    : {}
  return { quickSets: normalizedQuickSets, lastStartTimes: normalizedLastStartTimes }
}
