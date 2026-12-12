import { averageArchiveDurationMs } from './homeArchiveTiming.helpers.mjs'

const parseDateMs = (value) => {
  const time = new Date(value || '').getTime()
  return Number.isNaN(time) ? 0 : time
}

const formatDurationMs = (durationMs) => {
  const totalMs = Math.max(0, Math.round(Number(durationMs) || 0))
  const hours = Math.floor(totalMs / 3600000)
  const minutes = Math.floor((totalMs % 3600000) / 60000)
  const seconds = Math.floor((totalMs % 60000) / 1000)
  const milliseconds = totalMs % 1000

  let text = ''
  if (hours > 0) text += `${hours}h`
  if (minutes > 0) text += `${minutes}m`
  if (seconds > 0 || milliseconds === 0) text += `${seconds}s`
  if (milliseconds > 0) text += `${milliseconds}ms`
  return text
}

export const formatArchiveDate = (value) => {
  const date = new Date(value || '')
  if (Number.isNaN(date.getTime())) return '-'

  const pad = (num) => String(num).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export const groupArchiveRecords = (records) => {
  const grouped = new Map()

  for (const record of Array.isArray(records) ? records : []) {
    const title = String(record?.title || '').trim()
    if (!title) continue
    if (!grouped.has(title)) grouped.set(title, [])
    grouped.get(title).push(record)
  }

  return [...grouped.entries()]
    .map(([title, groupRecords]) => {
      const sortedRecords = [...groupRecords].sort((a, b) => {
        const timeDiff = parseDateMs(b.created_at) - parseDateMs(a.created_at)
        if (timeDiff !== 0) return timeDiff
        return Number(b.id || 0) - Number(a.id || 0)
      })
      const durationTexts = sortedRecords.map((record) => record.execute_time)
      const averageDurationMs = averageArchiveDurationMs(durationTexts)

      return {
        title,
        records: sortedRecords,
        recordCount: sortedRecords.length,
        averageDurationMs,
        averageExecuteTime: formatDurationMs(averageDurationMs),
        latestCreatedAt: sortedRecords[0]?.created_at || '',
        latestCreatedAtText: formatArchiveDate(sortedRecords[0]?.created_at),
        averageRule: sortedRecords.length >= 3 ? '修剪均值' : '平均'
      }
    })
    .sort((a, b) => {
      const timeDiff = parseDateMs(b.latestCreatedAt) - parseDateMs(a.latestCreatedAt)
      if (timeDiff !== 0) return timeDiff
      return a.title.localeCompare(b.title)
    })
}
