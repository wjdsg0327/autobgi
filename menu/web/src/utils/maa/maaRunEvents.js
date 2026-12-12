/** Maa 运行事件归并，避免同一次失败被 SDK、Tasker 和 HTTP 任务重复展示。 */

const eventType = (event) => String(event?.type || '')
const eventMessage = (event) => String(event?.message || '').trim()

export const isMaaFailureEvent = (event) => eventType(event).endsWith('.Failed')

/** 判断错误是否只是框架生成的泛化终态，不包含真正的失败原因。 */
export const isGenericMaaFailureMessage = (message, nodeId = '') => {
  const text = String(message || '').trim()
  if (!text) return true
  if (/^(步骤|识别|动作|任务)(执行)?失败$/.test(text)) return true
  if (text === 'Maa 任务执行失败') return true
  if (/^Maa 任务执行失败\s*[:：]\s*[^:：]+$/.test(text)) return true
  const id = String(nodeId || '').trim()
  return Boolean(id && (text === `步骤“${id}”执行失败` || text === `步骤「${id}」执行失败`))
}

const failureEventScore = (event, index) => {
  const type = eventType(event)
  const node = String(event?.node || '').trim()
  let score = index / 1000
  if (!isGenericMaaFailureMessage(eventMessage(event), node)) score += 100
  if (type === 'Tasker.Task.Failed') score += 10
  else if (type === 'Job.Failed') score += 20
  else if (type === 'Node.PipelineNode.Failed') score += 30
  else if (['Node.Recognition.Failed', 'Node.Action.Failed', 'Node.RecognitionNode.Failed', 'Node.ActionNode.Failed'].includes(type)) score += 50
  else score += 45
  if (node) score += 5
  return score
}

/**
 * 每次任务只保留一条最有价值的失败事件。
 * 详细的自定义动作错误优先，其次是识别/动作阶段，最后才是通用任务终态。
 */
export const selectMaaJobEvents = (events = []) => {
  const source = Array.isArray(events) ? events : []
  let selectedFailure = null
  let selectedScore = Number.NEGATIVE_INFINITY
  source.forEach((event, index) => {
    if (!isMaaFailureEvent(event)) return
    const score = failureEventScore(event, index)
    if (score >= selectedScore) {
      selectedFailure = event
      selectedScore = score
    }
  })
  if (!selectedFailure) return source
  return source.filter((event) => !isMaaFailureEvent(event) || event === selectedFailure)
}
