export const buildCharacterOptionLabel = (item = {}) => {
  const talents = Array.isArray(item.talents) ? item.talents : [0, 0, 0]
  return `${item.name || '未知角色'} · Lv.${item.level || 0} · ${talents.join('/')}`
}

const splitCharacterNames = (value = '') =>
  String(value || '')
    .replace(/[，、；;|\n]/g, ',')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)

const uniqueCharacterNames = (names = []) => {
  const result = []
  const seen = new Set()
  names.forEach((name) => {
    const trimmed = String(name || '').trim()
    if (trimmed && !seen.has(trimmed)) {
      seen.add(trimmed)
      result.push(trimmed)
    }
  })
  return result
}

export const getPlanCharacterNames = (plan = {}) => {
  if (Array.isArray(plan.characterNames)) {
    return uniqueCharacterNames(plan.characterNames)
  }
  return uniqueCharacterNames(splitCharacterNames(plan.characterName))
}

export const normalizeCharacterPlanPayload = (form = {}) => ({
  id: Number(form.id || 0),
  characterName: uniqueCharacterNames(
    Array.isArray(form.characterNames) ? form.characterNames : splitCharacterNames(form.characterName)
  ).join(','),
  oneLong: String(form.oneLong || '').trim(),
  rankedGroup: String(form.rankedGroup || '').trim(),
  isRanked: form.isRanked !== false,
  isTalent: form.isTalent !== false
})

const parseCounts = (value = '', size = 3) => {
  const result = Array.from({ length: size }, () => 0)
  String(value || '').split('-').forEach((part, index) => {
    if (index < size) {
      result[index] = Number.parseInt(part, 10) || 0
    }
  })
  return result
}

const formatCounts = (counts = []) => counts.join('-')

export const buildScriptSlotPreview = (plans = [], characterMap = {}) => {
  const talentOrder = []
  const talentCounts = {}
  const bossOrder = []
  const bossCounts = {}

  plans.forEach((plan) => {
    getPlanCharacterNames(plan).forEach((characterName) => {
      const development = characterMap[characterName]?.development || {}
      const talentName = String(development.talentBookName || '').trim()
      if (plan.isTalent !== false && talentName && talentName !== '无') {
        const counts = parseCounts(development.talentBookRequireCounts)
        if (counts.some((item) => item > 0)) {
          if (!talentCounts[talentName]) {
            talentOrder.push(talentName)
            talentCounts[talentName] = [0, 0, 0]
          }
          counts.forEach((count, index) => {
            talentCounts[talentName][index] += count
          })
        }
      }

      const bossName = String(development.bossName || '').trim()
      const bossCount = Number.parseInt(development.bossRequireCounts, 10) || 0
      if (plan.isRanked !== false && bossName && bossName !== '无' && bossCount > 0) {
        if (!bossCounts[bossName]) {
          bossOrder.push(bossName)
          bossCounts[bossName] = 0
        }
        bossCounts[bossName] += bossCount
      }
    })
  })

  return {
    talents: talentOrder.map((name, index) => ({
      label: `天赋书${index}`,
      name,
      count: formatCounts(talentCounts[name])
    })),
    bosses: bossOrder.map((name, index) => ({
      label: `BOSS${index}`,
      name,
      count: String(bossCounts[name])
    }))
  }
}

export const buildExecutionSummary = (data = {}) => {
  const reasons = Array.isArray(data.reasons) ? data.reasons.filter(Boolean) : []
  const suffix = reasons.length ? `；${reasons.join('；')}` : ''
  return `${data.name || '角色'}脚本配置已写入：已按当前面板自动填写角色养成一条龙配置${suffix}`
}
