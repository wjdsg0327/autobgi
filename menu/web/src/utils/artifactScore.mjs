const roundScore = (value) => Math.round((Number(value) || 0) * 100) / 100
const roundOne = (value) => Math.round((Number(value) || 0) * 10) / 10

// 圣遗物分数由 Go 后端执行本地喵喵规则计算；前端只负责兼容字段名并展示。
export const getBackendArtifactMark = (avatar) => {
  return avatar?.artisMark || avatar?.artis_mark || avatar?.build?.artisMark || avatar?.build?.artis_mark || null
}

export const normalizeBackendArtifactScore = (avatar) => {
  const mark = getBackendArtifactMark(avatar)
  const pieces = Array.isArray(mark?.artis) ? mark.artis : []

  // 统一成页面需要的轻量结构，避免 MysTool.vue 关心后端历史字段差异。
  return {
    totalScore: roundScore(mark?._mark ?? mark?.rawMark ?? mark?.mark ?? 0),
    pieceCount: pieces.length,
    markClass: mark?.markClass || '',
    classTitle: mark?.classTitle || '',
    // 规则来源独立于面板更新时间；缺少元数据的历史响应保留原有结构。
    ...(mark?.version || mark?.source ? {
      version: mark?.version || '',
      source: mark?.source || '',
      updatedAt: mark?.updatedAt || ''
    } : {}),
    charWeight: mark?.charWeight || {},
    pieces: pieces.map((piece, index) => ({
      id: piece?.id ?? null,
      index,
      name: piece?.name || piece?.set || '未知圣遗物',
      level: piece?.level || 0,
      score: roundScore(piece?._mark ?? piece?.rawMark ?? piece?.mark ?? 0),
      markClass: piece?.markClass || '',
      main: piece?.main || null,
      attrs: Array.isArray(piece?.attrs) ? piece.attrs : []
    }))
  }
}

export const artifactScoreLabel = (score) => {
  const value = Number(score || 0)
  if (value >= 200) {
    return '顶级'
  }
  if (value >= 180) {
    return '大毕业'
  }
  if (value >= 170) {
    return '小毕业'
  }
  if (value >= 160) {
    return '平民成型'
  }
  return '未成型'
}

export const artifactPieceScoreLabel = (score) => {
  const value = Number(score || 0)
  if (value < 7) {
    return 'D'
  }
  if (value < 14) {
    return 'C'
  }
  if (value < 21) {
    return 'B'
  }
  if (value < 28) {
    return 'A'
  }
  if (value < 35) {
    return 'S'
  }
  if (value < 42) {
    return 'SS'
  }
  if (value < 49) {
    return 'SSS'
  }
  if (value < 56) {
    return 'ACE'
  }
  return 'MAX'
}

const panelStatMeta = [
  ['hp', '生命值', false],
  ['atk', '攻击力', false],
  ['def', '防御力', false],
  ['mastery', '元素精通', false],
  ['cpct', '暴击率', true],
  ['cdmg', '暴击伤害', true],
  ['recharge', '元素充能', true],
  ['dmg', '伤害加成', true],
  ['phy', '物理伤害', true],
  ['heal', '治疗加成', true]
]

const formatPanelStat = (value, isPercent) => {
  if (value == null || value === '') {
    return '-'
  }
  if (typeof value === 'string') {
    return isPercent && !value.includes('%') && value !== '-' ? `${value}%` : value
  }
  const text = Number.isInteger(value) ? `${value}` : `${roundOne(value)}`
  return isPercent ? `${text}%` : text
}

export const normalizePanelStats = (avatar) => {
  const raw = Array.isArray(avatar?.panelStats)
    ? avatar.panelStats
    : Array.isArray(avatar?.panel_stats)
      ? avatar.panel_stats
      : []
  if (raw.length) {
    return raw.map((stat) => ({
      key: stat?.key || '',
      name: stat?.name || stat?.key || '-',
      value: stat?.value || formatPanelStat(stat?.rawValue ?? stat?.raw_value, Boolean(stat?.isPercent ?? stat?.is_percent)),
      base: stat?.base || '',
      add: stat?.add || '',
      isPercent: Boolean(stat?.isPercent ?? stat?.is_percent)
    })).filter((stat) => stat.key && stat.value !== '-')
  }

  const stats = avatar?.stats || {}
  return panelStatMeta
    .filter(([key]) => stats[key] != null)
    .map(([key, name, isPercent]) => ({
      key,
      name,
      value: formatPanelStat(stats[key], isPercent),
      base: '',
      add: '',
      isPercent
    }))
}

const parseDisplayNumber = (value) => {
  const text = String(value ?? '').replace(/,/g, '').replace('%', '').trim()
  const parsed = Number.parseFloat(text)
  return Number.isFinite(parsed) ? parsed : null
}

const formatGroupedArtifactValue = (value, hasPercent) => {
  if (value == null) {
    return '-'
  }
  const text = Number.isInteger(value) ? `${value}` : `${roundOne(value)}`
  return hasPercent ? `${text}%` : text
}

export const summarizeArtifactAttributes = (score, maxItems = 9) => {
  const pieces = Array.isArray(score?.pieces) ? score.pieces : []
  const grouped = new Map()
  pieces.forEach((piece) => {
    const attrs = Array.isArray(piece?.attrs) ? piece.attrs : []
    attrs.forEach((attr) => {
      const key = attr?.key || attr?.name || ''
      if (!key) {
        return
      }
      const value = parseDisplayNumber(attr?.value)
      const mark = Number(attr?._mark ?? attr?.rawMark ?? attr?.mark ?? 0) || 0
      const prev = grouped.get(key) || { key, value: 0, mark: 0, hasValue: false, hasPercent: String(attr?.value || '').includes('%') }
      if (value != null) {
        prev.value += value
        prev.hasValue = true
      }
      prev.mark += mark
      prev.hasPercent = prev.hasPercent || String(attr?.value || '').includes('%')
      grouped.set(key, prev)
    })
  })

  return [...grouped.values()]
    .sort((left, right) => right.mark - left.mark)
    .slice(0, maxItems)
    .map((item) => ({
      key: item.key,
      value: item.hasValue ? formatGroupedArtifactValue(item.value, item.hasPercent) : '-',
      mark: roundScore(item.mark)
    }))
}

export const normalizeAvatarDamageCalc = (avatar) => {
  const calc = avatar?.dmgCalc || avatar?.dmg_calc || null
  const rows = Array.isArray(calc?.rows) ? calc.rows : []
  return {
    rows: rows.map((row) => ({
      title: row?.title || '-',
      dmg: row?.dmg || '',
      avg: row?.avg || '-',
      unit: row?.unit || ''
    })),
    enemyLevel: calc?.enemyLevel ?? calc?.enemy_level ?? 103,
    enemyName: calc?.enemyName || calc?.enemy_name || '小宝',
    createdBy: calc?.createdBy || calc?.created_by || '',
    message: calc?.message || (rows.length ? '' : '暂无伤害计算规则')
  }
}
