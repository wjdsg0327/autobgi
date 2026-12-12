const parseDurationSec = (value) => {
  const duration = Number(value)
  return Number.isFinite(duration) ? duration : 0
}

export const calculateAverageDurationSec = (history) => {
  if (!Array.isArray(history) || history.length === 0) return 0

  const total = history.reduce((sum, record) => sum + parseDurationSec(record?.DurationSec), 0)
  return Math.round(total / history.length)
}

export const formatDurationSec = (durationSec) => {
  const totalSeconds = Math.max(0, Math.round(parseDurationSec(durationSec)))
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60

  if (hours > 0) return `${hours}时${minutes}分${seconds}秒`
  if (minutes > 0) return `${minutes}分${seconds}秒`
  return `${seconds}秒`
}

export const attachCollectionTimingStats = (node) => {
  if (!node || typeof node !== 'object') {
    return {
      averageDurationSec: 0,
      remainingDurationSec: 0,
      totalAverageDurationSec: 0,
      runDurationSec: 0
    }
  }

  if (!node.is_dir) {
    const averageDurationSec = calculateAverageDurationSec(node.record?.History)
    // 禁用路线保留耗时历史，但不计入当前可运行的剩余耗时。
    const remainingDurationSec = node.record?.Status === '可采集' && !node.disabled ? averageDurationSec : 0
    const stats = {
      averageDurationSec,
      remainingDurationSec,
      totalAverageDurationSec: averageDurationSec,
      runDurationSec: Math.max(0, averageDurationSec - remainingDurationSec)
    }
    node.timingStats = stats
    return stats
  }

  const totalAverageDurationSec = Array.isArray(node.children)
    ? node.children.reduce((sum, child) => sum + attachCollectionTimingStats(child).totalAverageDurationSec, 0)
    : 0
  const remainingDurationSec = Array.isArray(node.children)
    ? node.children.reduce((sum, child) => sum + (child.timingStats?.remainingDurationSec || 0), 0)
    : 0

  const stats = {
    averageDurationSec: 0,
    remainingDurationSec,
    totalAverageDurationSec,
    runDurationSec: Math.max(0, totalAverageDurationSec - remainingDurationSec)
  }
  node.timingStats = stats
  return stats
}
