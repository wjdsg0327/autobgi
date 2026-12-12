// 库存记录使用无时区的本地日历时间；用 UTC 数值运算避免浏览器解析差异及夏令时偏移。
const DAY_MILLISECONDS = 24 * 60 * 60 * 1000
const compareNames = (left, right) => left.localeCompare(right, 'zh-CN')
const pad = value => String(value).padStart(2, '0')

// 显式解析年月日并回查各字段，拒绝不存在的日期，而不是让 Date 自动进位。
function parseDate(value) {
  if (typeof value !== 'string') return null
  const match = /^(\d{4})([-/])(\d{1,2})\2(\d{1,2})$/.exec(value.trim())
  if (!match) return null
  const year = Number(match[1])
  const month = Number(match[3])
  const day = Number(match[4])
  const date = new Date(0)
  date.setUTCFullYear(year, month - 1, day)
  if (year < 1 || date.getUTCFullYear() !== year || date.getUTCMonth() !== month - 1 || date.getUTCDate() !== day) return null
  return { key: `${String(year).padStart(4, '0')}-${pad(month)}-${pad(day)}`, timestamp: date.getTime() }
}

// 兼容旧接口保留的“时间:”前缀、斜线日期及省略秒数的记录，禁止模糊日期解析。
function parseRecordTime(value) {
  if (typeof value !== 'string') return null
  const rawTime = value.trim().replace(/^时间\s*[:：]\s*/, '')
  const match = /^(\d{4}[-/]\d{1,2}[-/]\d{1,2})[T\s]+(\d{1,2}):(\d{2})(?::(\d{2}))?$/.exec(rawTime)
  if (!match) return null
  const date = parseDate(match[1])
  const hour = Number(match[2])
  const minute = Number(match[3])
  const second = Number(match[4] || 0)
  if (!date || hour > 23 || minute > 59 || second > 59) return null
  return {
    date: date.key,
    time: `${date.key} ${pad(hour)}:${pad(minute)}:${pad(second)}`,
    timestamp: date.timestamp + ((hour * 60 + minute) * 60 + second) * 1000
  }
}

// 只接收非负安全整数库存；空值、布尔值或损坏的数字不能被静默视作零库存。
function parseCount(value) {
  if (typeof value !== 'number' && (typeof value !== 'string' || !/^\d+$/.test(value.trim()))) return null
  const count = Number(value)
  return Number.isSafeInteger(count) && count >= 0 ? count : null
}

// 为单个账号构建独立的每日统计，输入记录和其他账号的计算结果均不会被修改。
export function buildEatStatistics(payload) {
  const days = {}
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) return { dates: [], days }
  const grouped = new Map()
  const sourceOffsets = new Map()

  // 校验日期桶与记录所属日期一致，并保留原始行号，供同一秒的记录恢复写入顺序。
  Object.entries(payload).forEach(([rawDate, records]) => {
    const date = parseDate(rawDate)
    if (!date || !Array.isArray(records)) return
    const offset = sourceOffsets.get(date.key) || 0
    sourceOffsets.set(date.key, offset + records.length)
    records.forEach((record, index) => {
      if (!record || typeof record !== 'object' || Array.isArray(record)) return
      const time = parseRecordTime(record.Time)
      const count = parseCount(record.Count)
      const name = typeof record.Name === 'string' ? record.Name.trim() : ''
      if (!time || time.date !== date.key || count === null || !name) return
      if (!grouped.has(date.key)) grouped.set(date.key, [])
      grouped.get(date.key).push({ Name: name, Time: time.time, Count: count, timestamp: time.timestamp, sourceIndex: offset + index })
    })
  })

  // 每日重新建立每种药品的基线；下降和上升分别累计，补充不会抵销消耗。
  grouped.forEach((records, date) => {
    const items = new Map()
    let consumed = 0
    let replenished = 0
    records.sort((left, right) => left.timestamp - right.timestamp || right.sourceIndex - left.sourceIndex)
    const details = records.map(record => {
      const previous = items.get(record.Name)
      const diff = previous ? record.Count - previous.latestCount : null
      const item = previous || { name: record.Name, consumed: 0, replenished: 0, latestCount: record.Count }
      if (diff < 0) {
        // 库存下降记作正数消耗，便于与补充并列比较。
        item.consumed -= diff
        consumed -= diff
      } else if (diff > 0) {
        // 库存上升独立记为补充，不尝试推测两次快照之间未记录的操作。
        item.replenished += diff
        replenished += diff
      }
      item.latestCount = record.Count
      items.set(record.Name, item)
      return { ...record, diff }
    })
    days[date] = {
      items: Array.from(items.values()).sort((left, right) => compareNames(left.name, right.name)),
      records: details.reverse(),
      consumed,
      replenished
    }
  })
  return { dates: Object.keys(days).sort().reverse(), days }
}

// 生成截至所选日期的连续七个自然日；无该药记录用 null 表示断点，有基线记录才允许显示零。
export function buildEatTrend(days, date, metric = 'consumed') {
  const endDate = parseDate(date)
  if (!endDate) return { dates: [], names: [], series: [] }
  const field = metric === 'replenished' ? 'replenished' : 'consumed'
  const dates = Array.from({ length: 7 }, (_, index) => new Date(endDate.timestamp - (6 - index) * DAY_MILLISECONDS).toISOString().slice(0, 10))
  const dailyItems = dates.map(key => new Map((days?.[key]?.items || []).map(item => [item.name, item])))
  const names = Array.from(new Set(dailyItems.flatMap(items => Array.from(items.keys())))).sort(compareNames)
  const series = names.map(name => ({
    name,
    data: dailyItems.map(items => items.has(name) ? items.get(name)[field] : null)
  }))
  return { dates, names, series }
}
