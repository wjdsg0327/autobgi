// 所有格式化函数仅依赖传入值或本地日历，不执行网络与状态读写。

// 将金额和数量归一为当前台账沿用的千分位显示格式。
export function formatMorale(value) {
  const number = Number(value || 0)
  const prefix = number > 0 ? '+' : ''
  return `${prefix}${number.toLocaleString('en-US')}`
}

export function formatCount(value) {
  return Number(value || 0).toLocaleString('en-US')
}

// 大额收益依次按亿与万缩写，正值缩写由独立函数添加正号。
export function formatLedgerAmount(value) {
  const number = Number(value || 0)
  const absolute = Math.abs(number)
  if (absolute >= 100000000) {
    return `${(number / 100000000).toFixed(1).replace(/\.0$/, '')}e`
  }
  if (absolute >= 10000) {
    return `${(number / 10000).toFixed(1).replace(/\.0$/, '')}w`
  }
  return number.toLocaleString('en-US')
}

export function formatSignedLedgerAmount(value) {
  const number = Number(value || 0)
  const prefix = number > 0 ? '+' : ''
  return `${prefix}${formatLedgerAmount(number)}`
}

// 图表轴使用万为单位，最多保留两位小数并去除末尾零。
export function formatWanAmount(value) {
  const number = Number(value || 0)
  if (number === 0) return '0w'
  return `${(number / 10000).toFixed(2).replace(/\.?0+$/, '')}w`
}

export function formatShare(value) {
  return `${Number(value || 0).toFixed(2)}%`
}

export function shareWidth(value) {
  const number = Math.max(0, Math.min(100, Number(value || 0)))
  if (number > 0 && number < 3) return '3%'
  return `${number}%`
}

export function getAmountSizeClass(formattedText) {
  const length = String(formattedText ?? '').length
  if (length >= 10) return 'is-micro'
  if (length >= 8) return 'is-dense'
  if (length >= 6) return 'is-long'
  return 'is-regular'
}

// 日期键始终通过本地年月日构造，避免 UTC 转换造成跨日偏移。
export function formatDateKey(date) {
  if (!(date instanceof Date) || Number.isNaN(date.getTime())) return ''
  const year = String(date.getFullYear()).padStart(4, '0')
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

export function getTodayDate() {
  return formatDateKey(new Date())
}

export function getCurrentMonth() {
  const now = new Date()
  return `${String(now.getFullYear()).padStart(4, '0')}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

export function getCurrentYear() {
  return String(new Date().getFullYear()).padStart(4, '0')
}

export function getQueryTodayDate(refreshHour = 4) {
  const now = new Date()
  if (refreshHour === 4 && now.getHours() < 4) {
    now.setDate(now.getDate() - 1)
  }
  return formatDateKey(now)
}

// 解析日期键时仅接受明确的本地日历格式，非法键沿用现有筛选值。
function parseDateKey(dateKey) {
  const value = String(dateKey ?? '')
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!match) return null
  const year = Number(match[1])
  const month = Number(match[2])
  const day = Number(match[3])
  const date = new Date(year, month - 1, day)
  if (date.getFullYear() !== year || date.getMonth() !== month - 1 || date.getDate() !== day) return null
  return date
}

export function nextDateKey(dateKey) {
  const date = parseDateKey(dateKey)
  if (!date) return dateKey
  date.setDate(date.getDate() + 1)
  return formatDateKey(date)
}

export function previousDateKey(dateKey) {
  const date = parseDateKey(dateKey)
  if (!date) return dateKey
  date.setDate(date.getDate() - 1)
  return formatDateKey(date)
}

export function stepFilterDate(type, currentDate, delta) {
  if (type === 'today') {
    const date = parseDateKey(currentDate)
    if (!date) return currentDate
    date.setDate(date.getDate() + Number(delta || 0))
    return formatDateKey(date)
  }
  if (type === 'month') {
    const match = /^(\d{4})-(\d{2})$/.exec(String(currentDate ?? ''))
    if (!match) return currentDate
    const month = Number(match[2])
    if (month < 1 || month > 12) return currentDate
    const date = new Date(Number(match[1]), month - 1 + Number(delta || 0), 1)
    return `${String(date.getFullYear()).padStart(4, '0')}-${String(date.getMonth() + 1).padStart(2, '0')}`
  }
  if (type === 'year') {
    const currentYear = Number(currentDate)
    if (!Number.isInteger(currentYear)) return currentDate
    const year = currentYear + Number(delta || 0)
    const boundedYear = Math.max(2020, Math.min(new Date().getFullYear() + 1, year))
    return String(boundedYear)
  }
  return currentDate
}

export function getYearOptions() {
  const latestYear = new Date().getFullYear() + 1
  return Array.from({ length: Math.max(0, latestYear - 2020 + 1) }, (_, index) => String(latestYear - index))
}

export function getRecentDateKeys(days = 7) {
  const count = Math.max(0, Math.trunc(Number(days) || 0))
  const today = new Date()
  today.setHours(12, 0, 0, 0)
  return Array.from({ length: count }, (_, index) => {
    const date = new Date(today.getFullYear(), today.getMonth(), today.getDate() - (count - index - 1))
    return formatDateKey(date)
  })
}

// 旅行札记动作名兼容繁体文本，统一转换为界面使用的简体字。
const TRADITIONAL_TO_SIMPLIFIED = {
  寶: '宝',
  任: '任',
  務: '务',
  委: '委',
  託: '托',
  邀: '邀',
  約: '约',
  傳: '传',
  說: '说',
  探: '探',
  索: '索',
  派: '派',
  遣: '遣',
  冒: '冒',
  險: '险',
  聲: '声',
  望: '望'
}

export function normalizeMoraleSourceText(value) {
  return String(value ?? '').replace(/[寶任務委託邀約傳說探索派遣冒險聲望]/g, (character) => (
    TRADITIONAL_TO_SIMPLIFIED[character] || character
  ))
}

// 台账时间与粒度标签保留原页面展示语义。
export function formatTime(timeStr) {
  if (!timeStr) return '-'
  return timeStr.replace('T', ' ').substring(0, 19)
}

export function formatRecordTime(record) {
  if (!record) return '-'
  if (record.record_type === 'month') {
    return record.period || formatTime(record.Time).substring(0, 7)
  }
  if (record.record_type === 'day') {
    return record.period || formatTime(record.Time).substring(0, 10)
  }
  return formatTime(record.Time)
}

export function recordTypeText(record) {
  if (record?.is_summary_detail) return '汇总构成'
  const type = record?.record_type || 'detail'
  if (type === 'month') return '月汇总'
  if (type === 'day') return '日汇总'
  return '明细'
}

export function recordTypeColor(record) {
  if (record?.is_summary_detail) return 'blue'
  const type = record?.record_type || 'detail'
  if (type === 'month') return 'purple'
  if (type === 'day') return 'gold'
  return 'green'
}
