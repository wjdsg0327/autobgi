// 分享图的布局、列表和 Canvas 绘制集中在此文件，避免污染页面主题样式。
import { wishMark, wishMarkLabel } from './wishCards'

export const RECENT = 12
export const PADDING = 24
export const CARD_GAP = 16
export const CARD_WIDTH = 390

// 从卡片模型提取分享图顶部需要的统计事实。
export function cardFacts(card) {
  const fives = card.tops || []
  return {
    total: card.total || 0,
    pity: card.pity || 0,
    average: card.average == null ? '—' : card.average.toFixed(2),
    best: fives.length ? Math.min(...fives.map(row => row.pity)) : '—',
    worst: fives.length ? Math.max(...fives.map(row => row.pity)) : '—',
  }
}

// 生成抽卡序列的星标路径数据，调用方可以按视图复用。
export function laneMarks(pulls, top) {
  return pulls.map(pull => ({ rank: pull.rank, top, pity: pull.pity, name: pull.name }))
}

// 将卡片按列表、网格和条形视图转换为统一的绘制条目。
export function shareList(card, view = 'list', recent = false) {
  const source = view === 'grid' ? card.tops : card.pulls
  const items = recent ? source.slice(-RECENT).reverse() : [...source].reverse()
  return { view, items, notes: items.length ? [] : ['暂无记录'] }
}

// 横向排列卡池，并根据超大图限制自动缩放 Canvas。
export function shareLayout(lists, { nickname, uid, logo } = {}) {
  const owner = nickname || uid ? 34 : 0
  const width = Math.max(1, lists.length) * (CARD_WIDTH + CARD_GAP) - CARD_GAP + PADDING * 2
  const height = Math.max(360, ...lists.map(list => 210 + list.items.length * (list.view === 'grid' ? 76 : 34))) + owner + (logo ? 40 : 0) + PADDING
  const scale = Math.min(2, 16384 / Math.max(width, height))
  return { width, height, scale, ownerY: owner ? PADDING : undefined, logoY: logo ? height - 28 : undefined,
    cards: lists.map((list, index) => ({ x: PADDING + index * (CARD_WIDTH + CARD_GAP), y: PADDING + owner, width: CARD_WIDTH, height: height - owner - PADDING })) }
}

// 读取隐藏牌组的 CSS 变量，Canvas 绘制不依赖固定的深浅主题颜色。
function colors(theme) {
  const host = document.createElement('div')
  host.className = 'pool-deck'
  host.style.cssText = `position:fixed;left:-10000px;top:-10000px;visibility:hidden;${theme === 'dark' ? 'color-scheme:dark' : 'color-scheme:light'}`
  document.body.appendChild(host)
  const css = getComputedStyle(host)
  const value = name => css.getPropertyValue(name).trim() || getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  const result = { background: value('--mg-bg') || (theme === 'dark' ? '#18233e' : '#f4f7fd'), panel: value('--mg-panel') || (theme === 'dark' ? '#223154' : '#ffffff'), text: value('--mg-text') || '#18233e', muted: value('--mg-muted') || '#71809b', line: value('--mg-line') || '#d8deea', accent: value('--mg-accent') || '#6888d8', gold: value('--mg-gold') || '#c08a36' }
  host.remove()
  return result
}

// 绘制分享图；宽图保留完整尺寸，预览容器负责滚动和拖动。
export function shareImage(canvas, cards, options = {}) {
  const lists = cards.map(card => shareList(card, options.views?.[card.key] || 'list', options.recent))
  const layout = shareLayout(lists, options)
  canvas.width = Math.round(layout.width * layout.scale)
  canvas.height = Math.round(layout.height * layout.scale)
  const ctx = canvas.getContext('2d')
  if (!ctx) return layout
  ctx.scale(layout.scale, layout.scale)
  const c = colors(options.theme || 'light')
  ctx.fillStyle = c.background; ctx.fillRect(0, 0, layout.width, layout.height)
  ctx.font = '14px system-ui, sans-serif'; ctx.textBaseline = 'middle'
  if (layout.ownerY !== undefined) { ctx.fillStyle = c.text; ctx.font = '600 18px system-ui, sans-serif'; ctx.fillText(options.nickname || '', PADDING, layout.ownerY + 12); ctx.fillStyle = c.muted; ctx.font = '13px system-ui, sans-serif'; if (options.uid) ctx.fillText(`UID ${options.uid}`, PADDING + 180, layout.ownerY + 12) }
  cards.forEach((card, index) => drawCard(ctx, card, lists[index], layout.cards[index], c))
  if (layout.logoY !== undefined) { ctx.fillStyle = c.muted; ctx.font = '600 13px system-ui, sans-serif'; ctx.textAlign = 'center'; ctx.fillText('望月 Moongazer', layout.width / 2, layout.logoY + 10); ctx.textAlign = 'left' }
  return layout
}

// 绘制单张卡池及其列表内容，保持三种视图的基本信息层级。
function drawCard(ctx, card, list, place, c) {
  if (!place) return
  ctx.fillStyle = c.panel; ctx.strokeStyle = c.line; ctx.lineWidth = 1; ctx.fillRect(place.x, place.y, place.width, place.height); ctx.strokeRect(place.x, place.y, place.width, place.height)
  ctx.fillStyle = c.text; ctx.font = '600 16px system-ui, sans-serif'; ctx.fillText(card.name, place.x + 17, place.y + 24)
  const facts = cardFacts(card); ctx.fillStyle = c.muted; ctx.font = '12px system-ui, sans-serif'; ctx.fillText(`${facts.total} 抽 · 当前 ${facts.pity} · 平均 ${facts.average}`, place.x + 17, place.y + 50)
  const start = place.y + 76
  list.items.forEach((item, index) => {
    // 三种分享视图均在五星记录旁绘制与页面一致的 UP 或捕获明光。
    const x = place.x + 17 + (list.view === 'grid' ? (index % 5) * 70 : 0)
    const y = start + (list.view === 'grid' ? Math.floor(index / 5) * 76 : index * 34)
    ctx.fillStyle = item.rank === 5 ? c.gold : c.text
    ctx.font = '13px system-ui, sans-serif'
    const text = `${item.name || '未知'} · ${item.pity || ''}`
    ctx.fillText(text, x, y)
    const mark = wishMark(item.tag)
    if (mark) {
      // 分享图没有页面标签组件，使用实色小标签保证浅色和深色主题都清晰。
      const label = wishMarkLabel(item.tag)
      ctx.font = '600 10px system-ui, sans-serif'
      const markWidth = ctx.measureText(label).width + 10
      const markX = list.view === 'grid' ? x + 36 : Math.min(place.x + place.width - markWidth - 17, x + ctx.measureText(text).width + 8)
      ctx.fillStyle = mark === 'radiance' ? c.gold : c.accent
      ctx.fillRect(markX, y - 8, markWidth, 16)
      ctx.fillStyle = mark === 'radiance' ? '#1b1b1b' : '#ffffff'
      ctx.textAlign = 'center'
      ctx.fillText(label, markX + markWidth / 2, y)
      ctx.textAlign = 'left'
    }
    if (list.view === 'bar') {
      ctx.fillStyle = c.line; ctx.fillRect(x, y + 10, 340, 5)
      ctx.fillStyle = c.accent; ctx.fillRect(x, y + 10, Math.min(340, (item.pity || 0) / (card.of || 90) * 340), 5)
    }
  })
}
