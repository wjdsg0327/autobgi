export const parseOptionalGoDurationMs = (value) => {
  const text = String(value || '').trim()
  if (!text) return null

  const durationMatch = [...text.matchAll(/(\d+(?:\.\d+)?)(ms|h|m|s)/g)]
  if (!durationMatch.length) return null

  return durationMatch.reduce((total, match) => {
    const amount = Number(match[1])
    const unit = match[2]
    if (unit === 'h') return total + amount * 60 * 60 * 1000
    if (unit === 'm') return total + amount * 60 * 1000
    if (unit === 's') return total + amount * 1000
    if (unit === 'ms') return total + amount
    return total
  }, 0)
}

export const parseGoDurationMs = (value) => parseOptionalGoDurationMs(value) ?? 0

export const formatGoDuration = (value) => {
  const durationMs = parseGoDurationMs(value)
  if (durationMs <= 0) return String(value || '').trim()

  const totalSeconds = Math.round(durationMs / 1000)
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60

  const parts = []
  if (hours > 0) parts.push(`${hours}h`)
  if (minutes > 0 || hours > 0) parts.push(`${minutes}m`)
  parts.push(`${seconds}s`)
  return parts.join('')
}

export const averageArchiveDurationMs = (durationTexts) => {
  if (!Array.isArray(durationTexts) || durationTexts.length === 0) return 0

  const durations = durationTexts
    .map(parseGoDurationMs)
    .filter((duration) => duration > 0)
    .sort((a, b) => a - b)

  if (durations.length === 0) return 0
  const averagedDurations = durations.length >= 3 ? durations.slice(1, -1) : durations
  const total = averagedDurations.reduce((sum, duration) => sum + duration, 0)
  return Math.round(total / averagedDurations.length / 1000) * 1000
}

export const hasRuntimeCompleted = ({ group, progress } = {}) => (
  String(progress || '').trim() === '已经结束' ||
  String(group || '').includes('==(已经结束)')
)

const toFiniteNumber = (value) => {
  if (value === null || value === undefined || value === '') return null
  const number = Number(value)
  return Number.isFinite(number) ? number : null
}

export const calculateRuntimeProgressPercent = ({
  totalDurationMs,
  alreadyRunMs,
  expectedEndMs,
  startMs,
  sampledAtMs,
  nowMs,
  isRunning,
  isCompleted,
  fallbackPercent = 0
}) => {
  if (isCompleted) return 100

  const totalDuration = toFiniteNumber(totalDurationMs)
  if (totalDuration !== null && totalDuration > 0) {
    const normalizedNow = toFiniteNumber(nowMs)
    const normalizedSampledAt = toFiniteNumber(sampledAtMs)
    const currentTime = normalizedNow ?? normalizedSampledAt ?? 0
    const sampledAt = normalizedSampledAt ?? currentTime
    const calculationTime = isRunning ? currentTime : sampledAt
    const elapsedCandidates = []

    const snapshotElapsed = toFiniteNumber(alreadyRunMs)
    const expectedEnd = toFiniteNumber(expectedEndMs)
    const startedAt = toFiniteNumber(startMs)

    if (snapshotElapsed !== null) {
      const snapshotElapsedMs = Math.max(0, snapshotElapsed)
      const elapsedSinceSampleMs = Math.max(0, calculationTime - sampledAt)
      elapsedCandidates.push(snapshotElapsedMs + elapsedSinceSampleMs)
    }
    if (expectedEnd !== null) {
      elapsedCandidates.push(totalDuration - (expectedEnd - calculationTime))
    }
    if (startedAt !== null) {
      elapsedCandidates.push(calculationTime - startedAt)
    }

    const effectiveElapsedMs = elapsedCandidates.length > 0
      ? Math.max(...elapsedCandidates)
      : null

    if (effectiveElapsedMs !== null && Number.isFinite(effectiveElapsedMs)) {
      return Math.max(0, Math.round((effectiveElapsedMs / totalDuration) * 100))
    }
  }

  const fallback = toFiniteNumber(fallbackPercent)
  if (fallback === null) return 0
  return Math.max(0, Math.min(100, Math.round(fallback)))
}

export const getActiveProgressChunks = (percent, totalChunks = 20) => {
  const chunks = Math.max(0, Math.round(Number(totalChunks) || 0))
  if (chunks === 0) return 0

  const progress = toFiniteNumber(percent) ?? 0
  return Math.max(0, Math.min(chunks, Math.round(progress / (100 / chunks))))
}
