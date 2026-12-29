import { maskRoleMessage, maskRoleUID } from '../../utils/mysPrivacy.js'
import { formatCount, formatLedgerAmount, formatShare, formatSignedLedgerAmount } from './moraleFormatters.js'

const WIDTH = 760
const SCALE = 2
const MARGIN = 34
const CARD = WIDTH - MARGIN * 2
const GAP = 16
const FONT = 'Outfit, system-ui, "Microsoft YaHei", sans-serif'

// 海报直接绘制玻璃高光与主题底色，不读取页面截图或 CSS。
const palettes = {
  light: {
    background: ['#fff8f5', '#f9e3eb'], glow: '#f5b5c77a', card: '#ffffffa8', border: '#e9c9d6', highlight: '#ffffff',
    ink: '#37243c', muted: '#695067', accent: '#a33861', soft: '#f8dce8', bar: '#c95c85', gold: '#a3671b', peak: '#dca449',
    track: '#ead7e1', up: '#236843', down: '#a13253'
  },
  dark: {
    background: ['#090f1b', '#0f1724'], glow: '#244476aa', card: '#25394f77', border: '#42607e', highlight: '#7996ad',
    ink: '#f1f5ff', muted: '#aec0d8', accent: '#96c7ff', soft: '#293f5a', bar: '#568fda', gold: '#ffd68a', peak: '#eeb35e',
    track: '#354961', up: '#95e1b5', down: '#ffa7b5'
  }
}

// 用传统路径支持没有 Canvas roundRect 的浏览器。
function rounded(ctx, x, y, w, h, radius) {
  const r = Math.min(radius, w / 2, h / 2)
  ctx.beginPath()
  ctx.moveTo(x + r, y)
  ctx.arcTo(x + w, y, x + w, y + h, r)
  ctx.arcTo(x + w, y + h, x, y + h, r)
  ctx.arcTo(x, y + h, x, y, r)
  ctx.arcTo(x, y, x + w, y, r)
  ctx.closePath()
}

function fillRound(ctx, color, x, y, w, h, radius) {
  if (w <= 0 || h <= 0) return
  rounded(ctx, x, y, w, h, radius)
  ctx.fillStyle = color
  ctx.fill()
}

function card(ctx, color, x, y, w, h) {
  fillRound(ctx, color.card, x, y, w, h, 22)
  ctx.strokeStyle = color.border
  ctx.lineWidth = 1
  ctx.stroke()
  ctx.beginPath()
  ctx.moveTo(x + 24, y + 1)
  ctx.lineTo(x + w - 24, y + 1)
  ctx.strokeStyle = color.highlight
  ctx.stroke()
}

// 文字在固定列宽内按实际字宽截断，中文、长数字和来源名称共用同一规则。
function text(ctx, value, x, y, { color, size = 17, weight = 500, max = CARD - 48, align = 'left', outline = '' }) {
  ctx.font = `${weight} ${size}px ${FONT}`
  ctx.textAlign = align
  ctx.textBaseline = 'middle'
  let visible = String(value ?? '')
  if (ctx.measureText(visible).width > max) {
    const characters = Array.from(visible)
    while (characters.length && ctx.measureText(`${characters.join('')}…`).width > max) characters.pop()
    visible = `${characters.join('')}…`
  }
  // 只有柱顶数字启用卡片底色描边，截断后的描边和填充始终使用同一文本。
  if (outline) {
    ctx.save()
    ctx.strokeStyle = outline
    ctx.lineWidth = 3
    ctx.lineJoin = 'round'
    ctx.strokeText(visible, x, y)
    ctx.restore()
  }
  ctx.fillStyle = color
  ctx.fillText(visible, x, y)
}

// 头图保留总额、准确值、对比胶囊和已脱敏的角色标识。
function drawHero(ctx, c, summary, role, y) {
  card(ctx, c, MARGIN, y, CARD, 244)
  const x = MARGIN + 24
  fillRound(ctx, c.soft, x, y + 20, 96, 28, 14)
  text(ctx, summary.persona.tag, x + 48, y + 34, { color: c.accent, size: 14, weight: 700, max: 84, align: 'center' })
  text(ctx, role, WIDTH - x, y + 34, { color: c.muted, size: 14, align: 'right', max: 310 })
  text(ctx, summary.persona.title, x, y + 76, { color: c.ink, size: 36, weight: 800 })
  text(ctx, summary.persona.commentary, x, y + 112, { color: c.muted, size: 17 })
  text(ctx, formatSignedLedgerAmount(summary.totalMorale), x, y + 171, { color: c.gold, size: 57, weight: 800, max: 414 })
  text(ctx, `精确收益  ${formatCount(summary.totalMorale)} 摩拉`, x, y + 218, { color: c.muted, size: 15 })
  const change = summary.changePercent
  const delta = change == null ? '暂无对比' : `${change > 0 ? '+' : ''}${formatShare(change)}`
  fillRound(ctx, c.soft, WIDTH - x - 184, y + 150, 184, 39, 19)
  text(ctx, `${summary.previousLabel} ${delta}`, WIDTH - x - 92, y + 170, {
    color: change == null || change === 0 ? c.muted : change > 0 ? c.up : c.down, align: 'center', size: 16, weight: 700, max: 166
  })
}

// 里程碑卡保持等宽；仅有月度汇总的历史归档不推算日度指标。
function drawMilestones(ctx, c, s, y) {
  const peakDay = s.peakDay ? `${s.peakDay.label} · ${formatLedgerAmount(s.peakDay.morale)}` : ''
  const missingDaily = !s.hasDailyGranularity && s.activeDays === 0
  const missingDailyNote = '历史归档未保留逐日记录'
  // 混合归档的日均只按有逐日记录的月份计算，旧月不并入分母。
  const partialDaily = s.missingDailyMonths > 0 && s.activeDays > 0
  const coverageNote = '按有逐日记录的月份计算'
  const missingMonthsNote = `缺${s.missingDailyMonths}个旧归档月`
  const facts = [
    ['活跃日均', `${formatLedgerAmount(s.avgPerActiveDay)} 摩拉`, partialDaily
      ? [coverageNote, missingMonthsNote] : '基于逐日收益记录'],
    ['巅峰纪录', s.peakMonth ? `${s.peakMonth.label} · ${formatLedgerAmount(s.peakMonth.morale)}` : peakDay || '—',
      s.peakMonth && peakDay ? `巅峰单日 ${peakDay}` : missingDaily ? missingDailyNote : s.peakMonth ? '黄金月份' : '巅峰单日'],
    ['战斗讨伐', `${formatCount(s.monsterCount)} 只`, `精英 ${formatCount(s.eliteCount)} · 小怪 ${formatCount(s.smallCount)}`],
    ['探索与任务', `宝箱 ${formatCount(s.chestCount)} 次`, `任务 ${formatCount(s.taskCount)} 次`]
  ]
  if (missingDaily) {
    facts[0].splice(1, 2, '—', missingDailyNote)
  }
  const w = (CARD - GAP) / 2
  facts.forEach(([label, value, note], index) => {
    const x = MARGIN + (index % 2) * (w + GAP)
    const top = y + Math.floor(index / 2) * (104 + GAP)
    card(ctx, c, x, top, w, 104)
    text(ctx, label, x + 16, top + 23, { color: c.muted, size: 14, max: w - 32 })
    text(ctx, value, x + 16, top + 52, { color: c.ink, size: 23, weight: 750, max: w - 32 })
    // 覆盖说明独占两行，避免长副文案截断缺失月份和统计分母。
    if (Array.isArray(note)) {
      note.forEach((line, lineIndex) => {
        text(ctx, line, x + 16, top + 75 + lineIndex * 15, { color: c.muted, size: 11, max: w - 32 })
      })
    } else {
      text(ctx, note, x + 16, top + 81, { color: c.muted, size: 13, max: w - 32 })
    }
  })
}

// 柱图与峰值用矢量绘制；旧月缺失日记录时保留简短说明卡。
function drawChart(ctx, c, s, y, height) {
  card(ctx, c, MARGIN, y, CARD, height)
  const annual = s.scope === 'year'
  const left = MARGIN + 24
  const right = WIDTH - left
  text(ctx, annual ? '全年收益走势' : '逐日收益走势', left, y + 29, { color: c.ink, size: 21, weight: 750 })
  if (!annual && !s.hasDailyGranularity) {
    text(ctx, '历史月归档未保留逐日记录', left, y + 66, { color: c.muted, size: 15 })
    return
  }
  const peak = annual ? s.peakMonth : s.peakDay
  const rows = annual ? s.monthlySeries : s.dailySeries
  const average = annual ? Math.round(s.totalMorale / 12) : s.avgPerActiveDay
  const max = Math.max(1, average, ...rows.map(row => row.morale))
  const top = y + 78
  const baseline = y + height - 46
  const column = (right - left) / Math.max(1, rows.length)
  const barWidth = column * (annual ? 0.6 : 0.68)
  if (peak) text(ctx, `◆ 峰值 ${peak.label} · ${formatCount(peak.morale)}`, right, y + 29, { color: c.gold, size: 14, align: 'right', max: 340 })
  for (const fraction of [0, 0.5, 1]) {
    const gridY = baseline - fraction * (baseline - top)
    ctx.beginPath()
    ctx.moveTo(left, gridY)
    ctx.lineTo(right, gridY)
    ctx.strokeStyle = c.track
    ctx.stroke()
  }
  rows.forEach((row, i) => {
    const mid = left + column * (i + 0.5)
    const barHeight = Math.max(0, row.morale / max * (baseline - top))
    const featured = annual ? peak?.month === row.month : peak?.date === row.date
    fillRound(ctx, featured ? c.peak : c.bar, mid - barWidth / 2, baseline - barHeight, barWidth, barHeight, 4)
    if (annual || i % 5 === 0 || i === rows.length - 1) {
      text(ctx, annual ? row.label : `${row.dayNum}`, mid, baseline + 21, { color: c.muted, size: 13, align: 'center', max: 38 })
    }
  })
  const occupied = []
  if (average > 0) {
    const avgY = baseline - average / max * (baseline - top)
    ctx.beginPath()
    ctx.setLineDash([5, 5])
    ctx.moveTo(left, avgY)
    ctx.lineTo(right, avgY)
    ctx.strokeStyle = c.accent
    ctx.stroke()
    ctx.setLineDash([])

    // 均值胶囊先登记碰撞范围，月度柱顶标签会避开它。
    const averageLabel = `${annual ? '月均' : '日均'} ${formatLedgerAmount(average)}`
    ctx.font = `700 11px ${FONT}`
    const averageTextWidth = ctx.measureText(averageLabel).width
    const averageLabelWidth = averageTextWidth + 12
    const averageLabelY = Math.max(top - 10, avgY - 12)
    const averageLabelLeft = right - averageLabelWidth
    fillRound(ctx, c.card, averageLabelLeft, averageLabelY - 9, averageLabelWidth, 18, 8)
    ctx.strokeStyle = c.border
    ctx.lineWidth = 1
    ctx.stroke()
    text(ctx, averageLabel, right - 6, averageLabelY, {
      color: c.accent, size: 11, weight: 700, align: 'right', max: 340
    })
    occupied.push([averageLabelLeft, right, averageLabelY - 9, averageLabelY + 9])
  }

  // 年度柱标签全量绘制，月度柱按峰值优先并使用包围盒避让。
  if (annual) {
    rows.forEach((row, i) => {
      if (row.morale <= 0) return
      const mid = left + column * (i + 0.5)
      const barHeight = row.morale / max * (baseline - top)
      const barTop = baseline - barHeight
      const featured = peak?.month === row.month
      text(ctx, formatLedgerAmount(row.morale), mid, Math.max(top - 10, barTop - 9), {
        color: featured ? c.gold : c.ink,
        size: 11,
        weight: featured ? 800 : 650,
        align: 'center',
        max: column + 8,
        outline: c.card
      })
    })
  } else {
    const activeRows = rows
      .map((row, index) => ({ row, index }))
      .filter(({ row }) => row.morale > 0)
      .sort((a, b) => {
        const aPeak = peak?.date === a.row.date
        const bPeak = peak?.date === b.row.date
        if (aPeak !== bPeak) return aPeak ? -1 : 1
        return b.row.morale - a.row.morale
      })

    for (const { row, index } of activeRows) {
      const mid = left + column * (index + 0.5)
      const barHeight = row.morale / max * (baseline - top)
      const barTop = baseline - barHeight
      const featured = peak?.date === row.date
      const label = formatLedgerAmount(row.morale)
      const size = featured ? 11 : 10
      const weight = featured ? 800 : 650
      const labelY = Math.max(top - 10, barTop - 9)
      ctx.font = `${weight} ${size}px ${FONT}`
      const halfWidth = ctx.measureText(label).width / 2
      const bounds = [mid - halfWidth - 3, mid + halfWidth + 3, labelY - 7, labelY + 7]
      const collides = occupied.some(([x1, x2, y1, y2]) =>
        bounds[0] < x2 && bounds[1] > x1 && bounds[2] < y2 && bounds[3] > y1
      )
      if (collides) continue
      ctx.fillStyle = featured ? c.gold : c.muted
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      ctx.fillText(label, mid, labelY)
      occupied.push(bounds)
    }
  }
}

// 构成和来源长名称共享截断逻辑，金额、占比和进度条保留独立列宽。
function drawBreakdown(ctx, c, s, categories, y, height, safe) {
  card(ctx, c, MARGIN, y, CARD, height)
  const x = MARGIN + 24
  const right = WIDTH - x
  text(ctx, '收益构成与精英档位', x, y + 29, { color: c.ink, size: 21, weight: 750 })
  if (!categories.length) text(ctx, '暂无收益构成', x, y + 64, { color: c.muted, size: 15 })
  // 历史未细分金额归属其他收益，单独留一行说明且不挤占进度条。
  let archiveNoteHeight = 0
  categories.forEach((row, i) => {
    const top = y + 58 + i * 44 + archiveNoteHeight
    const showArchiveNote = row.key === 'other' && s.legacyArchiveMorale > 0
    text(ctx, safe(row.label), x, top, { color: c.ink, size: 15, max: 270 })
    text(ctx, `${formatCount(row.morale)} · ${formatShare(row.share)}`, right, top, { color: c.muted, size: 15, align: 'right', max: 260 })
    if (showArchiveNote) {
      text(ctx, `含历史旧归档未细分 ${formatLedgerAmount(s.legacyArchiveMorale)}`, x, top + 17,
        { color: c.muted, size: 12, max: right - x })
      archiveNoteHeight += 18
    }
    const trackY = top + 12 + (showArchiveNote ? 18 : 0)
    fillRound(ctx, c.track, x, trackY, right - x, 6, 3)
    fillRound(ctx, row.color || c.bar, x, trackY, (right - x) * Math.max(0, Math.min(1, row.share / 100)), 6, 3)
  })
  const eliteTop = y + 70 + Math.max(1, categories.length) * 44 + archiveNoteHeight
  const slot = (right - x - 5 * 8) / 6
  s.eliteBreakdown.forEach(({ morale, count }, i) => {
    const mid = x + i * (slot + 8) + slot / 2
    fillRound(ctx, c.soft, mid - slot / 2, eliteTop, slot, 52, 12)
    text(ctx, formatCount(morale), mid, eliteTop + 15, { color: c.gold, size: 14, weight: 700, align: 'center', max: slot - 10 })
    text(ctx, `${formatCount(count)} 只`, mid, eliteTop + 36, { color: c.ink, size: 14, align: 'center', max: slot - 10 })
  })
}

function drawActions(ctx, c, rows, y, height, safe) {
  card(ctx, c, MARGIN, y, CARD, height)
  const x = MARGIN + 24
  const right = WIDTH - x
  text(ctx, 'Top 收益来源', x, y + 29, { color: c.ink, size: 21, weight: 750 })
  rows.forEach((row, i) => {
    const yy = y + 65 + i * 35
    text(ctx, String(i + 1).padStart(2, '0'), x, yy, { color: c.accent, size: 14, weight: 700 })
    text(ctx, safe(row.action), x + 34, yy, { color: c.ink, size: 15, max: 300 })
    text(ctx, `${formatCount(row.count)} 次`, right - 166, yy, { color: c.muted, size: 14, align: 'right', max: 114 })
    text(ctx, `${formatCount(row.morale)} · ${formatShare(row.share)}`, right, yy, { color: c.ink, size: 14, align: 'right', max: 155 })
  })
}

// 使用内容驱动的高度，返回实际 PNG 像素尺寸。
export function renderMoraleSummaryPoster(summary, { isDark = false, uid, region } = {}) {
  const c = isDark ? palettes.dark : palettes.light
  const safe = value => String(maskRoleMessage(value, uid) || '')
  const categories = summary.categories.filter(row => row.count || row.morale)
  const chartHeight = summary.scope === 'month' && !summary.hasDailyGranularity ? 94 : 304
  // 分类提示出现时同步增加海报高度，后续排行和页脚继续按内容向下排列。
  const archiveNoteHeight = summary.legacyArchiveMorale > 0 && categories.some(row => row.key === 'other') ? 18 : 0
  const breakdownHeight = 142 + Math.max(1, categories.length) * 44 + archiveNoteHeight
  const actionHeight = summary.topActions.length ? 61 + summary.topActions.length * 35 : 0
  const heroY = 76
  const milestonesY = heroY + 244 + GAP
  const chartY = milestonesY + 224 + GAP
  const breakdownY = chartY + chartHeight + GAP
  const actionsY = breakdownY + breakdownHeight + GAP
  const height = actionsY + (actionHeight ? actionHeight + GAP : 0) + 56
  const canvas = document.createElement('canvas')
  canvas.width = WIDTH * SCALE
  canvas.height = height * SCALE
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('浏览器无法创建海报画布')
  ctx.scale(SCALE, SCALE)
  const background = ctx.createLinearGradient(0, 0, WIDTH, height)
  background.addColorStop(0, c.background[0])
  background.addColorStop(1, c.background[1])
  ctx.fillStyle = background
  ctx.fillRect(0, 0, WIDTH, height)
  const glow = ctx.createRadialGradient(WIDTH - 120, 110, 0, WIDTH - 120, 110, 480)
  glow.addColorStop(0, c.glow)
  glow.addColorStop(1, '#00000000')
  ctx.fillStyle = glow
  ctx.fillRect(0, 0, WIDTH, height)

  text(ctx, summary.periodTitle, MARGIN, 43, { color: c.ink, size: 24, weight: 750 })
  text(ctx, '提瓦特 · 摩拉账本', WIDTH - MARGIN, 43, { color: c.accent, size: 15, weight: 700, align: 'right', max: 200 })
  const role = [safe(region), uid ? `UID ${maskRoleUID(uid)}` : ''].filter(Boolean).join(' · ')
  drawHero(ctx, c, summary, role, heroY)
  drawMilestones(ctx, c, summary, milestonesY)
  drawChart(ctx, c, summary, chartY, chartHeight)
  drawBreakdown(ctx, c, summary, categories, breakdownY, breakdownHeight, safe)
  if (actionHeight) drawActions(ctx, c, summary.topActions, actionsY, actionHeight, safe)
  text(ctx, 'AutoBGI · 提瓦特冒险账本', MARGIN, height - 31, { color: c.ink, size: 15, weight: 700 })
  text(ctx, `生成于 ${new Date().toLocaleString('zh-CN', { hour12: false })}`, WIDTH - MARGIN, height - 31,
    { color: c.muted, size: 14, align: 'right', max: 320 })
  return { canvas, width: canvas.width, height: canvas.height }
}

// 下载仅使用脱敏文件名；链接立即移除，Blob URL 保留到浏览器接管下载。
export async function downloadMoraleSummaryPoster(summary, options = {}) {
  const { canvas } = renderMoraleSummaryPoster(summary, options)
  const prefix = summary.scope === 'year' ? '摩拉年总结' : '摩拉月总结'
  const safeUid = maskRoleUID(options.uid).replace(/[\\/:?"<>|\u0000-\u001f]/g, '_')
  const filename = `${prefix}_${safeUid}_${summary.targetDate}.png`
  const link = document.createElement('a')
  const blob = typeof canvas.toBlob === 'function'
    ? await new Promise(resolve => canvas.toBlob(resolve, 'image/png')) : null
  const objectURL = blob ? URL.createObjectURL(blob) : ''
  link.href = objectURL || canvas.toDataURL('image/png')
  link.download = filename
  try {
    document.body.appendChild(link)
    link.click()
  } finally {
    link.remove()
    if (objectURL) setTimeout(() => URL.revokeObjectURL(objectURL), 1000)
  }
  return filename
}
