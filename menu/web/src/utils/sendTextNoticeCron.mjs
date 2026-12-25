export const SEND_TEXT_NOTICE_TASK = '发送文本消息'

export const SEND_TEXT_NOTICE_CHANNEL_OPTIONS = [
  { value: '', label: '跟随全局通知渠道' },
  { value: 'FeiShu', label: '飞书' },
  { value: 'DingTalk', label: '钉钉' },
  { value: 'Wechat', label: '企业微信' },
  { value: 'TG', label: 'Telegram' },
  { value: 'OneBot', label: 'OneBot' },
  { value: 'QQBot', label: '官方 QQ 机器人' }
]

const channelLabelMap = Object.fromEntries(
  SEND_TEXT_NOTICE_CHANNEL_OPTIONS.map(option => [option.value, option.label])
)

const allowedChannels = new Set(SEND_TEXT_NOTICE_CHANNEL_OPTIONS.map(option => option.value))

export function normalizeSendTextNoticeChannel(channel) {
  const value = String(channel || '').trim()
  if (value === 'default') return ''
  return value
}

export function parseSendTextNoticeData(raw) {
  const textRaw = String(raw ?? '')
  const trimmed = textRaw.trim()
  if (!trimmed) {
    return { channel: '', text: '', error: '' }
  }
  if (!trimmed.startsWith('{')) {
    return { channel: '', text: textRaw, error: '' }
  }
  try {
    const parsed = JSON.parse(trimmed)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { channel: '', text: '', error: '消息参数必须是 JSON 对象' }
    }
    const channel = normalizeSendTextNoticeChannel(parsed.channel)
    if (!allowedChannels.has(channel)) {
      return { channel: '', text: String(parsed.text ?? ''), error: `不支持的消息渠道: ${channel}` }
    }
    return {
      channel,
      text: String(parsed.text ?? ''),
      error: ''
    }
  } catch {
    return { channel: '', text: '', error: '发送文本消息参数格式错误' }
  }
}

export function serializeSendTextNoticeData({ channel, text }) {
  const normalizedChannel = normalizeSendTextNoticeChannel(channel)
  return JSON.stringify({
    channel: normalizedChannel,
    text: String(text ?? '')
  })
}

export function formatSendTextNoticeDescription(raw) {
  const parsed = parseSendTextNoticeData(raw)
  if (parsed.error) return '参数无效，请编辑任务'
  const content = parsed.text.trim()
  if (!content) return '未填写消息内容'
  const channelLabel = channelLabelMap[parsed.channel] || parsed.channel || '跟随全局通知渠道'
  const shortChannel = parsed.channel ? channelLabel : '跟随全局'
  return `[${shortChannel}] ${content}`
}
