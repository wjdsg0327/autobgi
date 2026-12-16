// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 依据望月月谕圣牌数据模型整理持有量、成就阶梯和 Box 交换码。
import collection from '../../data/collection.json'

export const ARCANA = collection.arcana
export const ARCANA_BACK = 'UI_RoleCombat_Tarot_Back'
export const ARCANA_BACKGROUND = 'UI_Bg_RoleCombat_Tarot_01'
export const ARCANA_TIERS = [1, 12, 22]
// 交换站通过片段接收 Box 码与可选 UID，保留望月来源标记。
export const ARCANA_SWAP_URL = 'https://lunar.bettergi.com/'
const BOX_CAP = 9
const BOX_KEEP = 1
const BOX_ALPHABET = '23456789ABCDEFGHJKLMNPQRSTUVWXYZ'

// 没有 Box 码时只访问首页；未知 UID 不生成空参数。
export function arcanaSwapUrl(code, uid) {
  if (!code) return ARCANA_SWAP_URL
  const account = uid == null || uid === '' ? '' : `&uid=${encodeURIComponent(uid)}`
  return `${ARCANA_SWAP_URL}#import=${encodeURIComponent(code)}${account}&from=moongazer`
}

// 图鉴按固定编号排列，旧快照未记录圣牌时不生成零持有列表。
export function arcanaView(account) {
  const held = account?.endgame?.theater?.arcana
  if (!held) return undefined
  const rows = ARCANA.map(info => ({ info, count: Math.max(0, Math.trunc(held.get(info.id) ?? 0)) }))
  return {
    rows,
    kinds: rows.filter(row => row.count > 0).length,
    copies: rows.reduce((sum, row) => sum + row.count, 0),
    capped: rows.filter(row => row.count > BOX_CAP).length,
  }
}

// 筛选只影响页面列表，导出仍覆盖完整图鉴。
export function listedArcana(view, filter) {
  if (filter === 'held') return view.rows.filter(row => row.count > 0)
  if (filter === 'missing') return view.rows.filter(row => row.count === 0)
  if (filter === 'duplicate') return view.rows.filter(row => row.count > 1)
  return view.rows
}

// 每段进度条覆盖自己的范围，达到上一档后再填充下一档。
export function tierFills(kinds) {
  return ARCANA_TIERS.map((tier, index) => {
    const start = ARCANA_TIERS[index - 1] ?? 0
    return Math.min(1, Math.max(0, (kinds - start) / (tier - start)))
  })
}

// 圣牌只有 1–22 号，按牌面使用罗马数字。
export function roman(id) {
  const units = ['', 'I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX']
  return 'X'.repeat(Math.floor(id / 10)) + units[id % 10]
}

// Box v0 记录 22 种圣牌的持有量和每种保留 1 张的设置，不携带 UID。
export function boxCode(counts) {
  const capped = ARCANA.map((_, index) => Math.min(BOX_CAP, Math.max(0, Math.trunc(counts[index]) || 0)))
  const max = Math.max(0, ...capped)
  const width = max === 0 ? 0 : max.toString(2).length
  // 版本位、快捷交换位、不求牌标记位和模式位均为 0，表示完整 Box。
  let bits = `00000${bin(BOX_KEEP, 2)}${bin(width, 3)}`
  if (width > 0) bits += capped.map(count => bin(count, width)).join('')
  bits += bin(crc10(bits), 10)
  // 加前导 1 保留原始开头的零位，再将五位一组编码为字符。
  const marked = `1${bits}`
  const padded = marked.padStart(Math.ceil(marked.length / 5) * 5, '0')
  let code = ''
  for (let at = 0; at < padded.length; at += 5) {
    code += BOX_ALPHABET[Number.parseInt(padded.slice(at, at + 5), 2)]
  }
  return code
}

// 固定宽度的二进制字段写法，供 Box 头部与计数共用。
function bin(value, width) {
  return value.toString(2).padStart(width, '0')
}

// CRC-10 初值为 0x3FF，逐位应用多项式 0x233。
function crc10(bits) {
  let crc = 0x3ff
  for (const bit of bits) {
    const top = (crc >> 9) ^ Number(bit)
    crc = (crc << 1) & 0x3ff
    if (top) crc ^= 0x233
  }
  return crc
}
