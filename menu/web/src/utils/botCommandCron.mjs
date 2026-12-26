export const BOT_COMMAND_TASK = '执行 Bot 指令'

export const BOT_COMMAND_CHANNEL_OPTIONS = [
  { value: '', label: '跟随全局通知渠道' },
  { value: 'FeiShu', label: '飞书' },
  { value: 'DingTalk', label: '钉钉' },
  { value: 'Wechat', label: '企业微信' },
  { value: 'TG', label: 'Telegram' },
  { value: 'OneBot', label: 'OneBot' },
  { value: 'QQBot', label: '官方 QQ 机器人' },
  { value: 'none', label: '仅执行，不发送回执' }
]

const channelLabelMap = Object.fromEntries(
  BOT_COMMAND_CHANNEL_OPTIONS.map(option => [option.value, option.label])
)

const allowedChannels = new Set(BOT_COMMAND_CHANNEL_OPTIONS.map(option => option.value))

export function normalizeBotCommandChannel(channel) {
  const value = String(channel || '').trim()
  if (value === 'default') return ''
  return value
}

export function parseBotCommandCronData(raw) {
  const textRaw = String(raw ?? '')
  const trimmed = textRaw.trim()
  if (!trimmed) {
    return { channel: '', command: '', error: '' }
  }
  if (!trimmed.startsWith('{')) {
    return { channel: '', command: trimmed, error: '' }
  }
  try {
    const parsed = JSON.parse(trimmed)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { channel: '', command: '', error: 'Bot 指令参数必须是 JSON 对象' }
    }
    const channel = normalizeBotCommandChannel(parsed.channel)
    if (!allowedChannels.has(channel)) {
      return { channel: '', command: String(parsed.command ?? ''), error: `不支持的消息渠道: ${channel}` }
    }
    return {
      channel,
      command: String(parsed.command ?? ''),
      error: ''
    }
  } catch {
    return { channel: '', command: '', error: 'Bot 指令参数格式错误' }
  }
}

export function serializeBotCommandCronData({ channel, command }) {
  const normalizedChannel = normalizeBotCommandChannel(channel)
  return JSON.stringify({
    channel: normalizedChannel,
    command: String(command ?? '').trim()
  })
}

export function formatBotCommandDescription(raw) {
  const parsed = parseBotCommandCronData(raw)
  if (parsed.error) return '参数无效，请编辑任务'
  const cmd = parsed.command.trim()
  if (!cmd) return '未填写 Bot 指令'
  const shortChannel = parsed.channel === 'none'
    ? '不发送回执'
    : (parsed.channel ? (channelLabelMap[parsed.channel] || parsed.channel) : '跟随全局')
  return `[${shortChannel}] ${cmd}`
}
