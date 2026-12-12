// 键盘行为编排使用统一的版本化数据结构，避免编辑器与导入校验各自实现一套规则。
export const KEYBOARD_AUTOMATION_VERSION = 1
export const KEYBOARD_AUTOMATION_MAX_STEPS = 100
export const KEYBOARD_AUTOMATION_MAX_KEYS_PER_STEP = 16
export const KEYBOARD_AUTOMATION_MAX_DELAY_MS = 600000

// 后端未返回键目录时使用这份兼容目录，覆盖常用修饰键、功能键和基础字符键。
const FALLBACK_KEY_OPTIONS = [
  ['ctrl', 'Ctrl'], ['lctrl', 'Left Ctrl'], ['rctrl', 'Right Ctrl'],
  ['shift', 'Shift'], ['lshift', 'Left Shift'], ['rshift', 'Right Shift'],
  ['alt', 'Alt'], ['lalt', 'Left Alt'], ['ralt', 'Right Alt'],
  ['cmd', 'Cmd'], ['lcmd', 'Left Cmd'], ['rcmd', 'Right Cmd'], ['win', 'Win'],
  ['enter', 'Enter'], ['esc', 'Esc'], ['tab', 'Tab'], ['space', 'Space'],
  ['backspace', 'Backspace'], ['delete', 'Delete'], ['insert', 'Insert'],
  ['home', 'Home'], ['end', 'End'], ['pageup', 'Page Up'], ['pagedown', 'Page Down'],
  ['up', 'Up'], ['down', 'Down'], ['left', 'Left'], ['right', 'Right'],
  ['printscreen', 'Print Screen'], ['pause', 'Pause'], ['capslock', 'Caps Lock'],
  ['numlock', 'Num Lock'], ['num_lock', 'Num Lock'], ['scrolllock', 'Scroll Lock'],
  ['menu', 'Menu'], ['`', '`'], ['-', '-'], ['=', '='], ['[', '['], [']', ']'],
  ['\\', '\\'], [';', ';'], ["'", "'"], [',', ','], ['.', '.'], ['/', '/'],
  ['num.', 'Num .'], ['num+', 'Num +'], ['num-', 'Num -'], ['num*', 'Num *'],
  ['num/', 'Num /'], ['num_clear', 'Num Clear'], ['num_enter', 'Num Enter'],
  ['num_equal', 'Num =']
].concat(
  Array.from({ length: 26 }, (_, index) => {
    const value = String.fromCharCode(97 + index)
    return [value, value.toUpperCase()]
  }),
  Array.from({ length: 10 }, (_, index) => [String(index), String(index)]),
  Array.from({ length: 24 }, (_, index) => [`f${index + 1}`, `F${index + 1}`]),
  Array.from({ length: 10 }, (_, index) => [`num${index}`, `Num ${index}`])
)

const MODIFIER_ORDER = [
  'ctrl', 'lctrl', 'rctrl',
  'shift', 'lshift', 'rshift',
  'alt', 'lalt', 'ralt',
  'cmd', 'lcmd', 'rcmd', 'win'
]

const readOptionValue = (item) => {
  if (typeof item === 'string') return item
  if (!item || typeof item !== 'object') return ''
  return item.value ?? item.key ?? item.name ?? ''
}

const readOptionLabel = (item, value) => {
  if (item && typeof item === 'object') {
    const label = item.label ?? item.title ?? item.name
    if (label !== undefined && String(label).trim()) return String(label).trim()
  }
  const fallback = FALLBACK_KEY_OPTIONS.find(([candidate]) => candidate === value)
  return fallback?.[1] || (value.length === 1 ? value.toUpperCase() : value)
}

// 将后端键目录转换成下拉组件可直接使用的 value/label 结构。
export const normalizeKeyboardKeyOptions = (keyOptions) => {
  const source = Array.isArray(keyOptions) && keyOptions.length
    ? keyOptions
    : FALLBACK_KEY_OPTIONS.map(([value, label]) => ({ value, label }))
  const seen = new Set()
  return source
    .map((item) => {
      const value = String(readOptionValue(item) || '').trim().toLowerCase()
      if (!value || seen.has(value)) return null
      seen.add(value)
      return { value, label: readOptionLabel(item, value) }
    })
    .filter(Boolean)
}

const normalizeKeyValues = (keys) => {
  const seen = new Set()
  const values = (Array.isArray(keys) ? keys : [keys])
    .map((key) => String(key ?? '').trim().toLowerCase())
    .filter((key) => {
      if (!key || seen.has(key)) return false
      seen.add(key)
      return true
    })
  return [
    ...MODIFIER_ORDER.filter((modifier) => values.includes(modifier)),
    ...values.filter((value) => !MODIFIER_ORDER.includes(value))
  ]
}

// 创建一个空的步骤，供新建行为和新增行复用。
export const createKeyboardStep = () => ({ keys: [], delayMs: 0 })

const normalizeStep = (step, keyOptions) => {
  if (!step || typeof step !== 'object' || Array.isArray(step)) {
    throw new Error('键盘步骤格式无效')
  }
  if (!Array.isArray(step.keys)) {
    throw new Error('键盘步骤的 keys 必须是数组')
  }
  if (step.keys.some((key) => typeof key !== 'string')) {
    throw new Error('键盘步骤的 keys 必须全部是字符串')
  }
  const rawKeys = step.keys.map((key) => key.trim().toLowerCase())
  const uniqueRawKeys = new Set(rawKeys)
  if (rawKeys.some((key) => !key)) throw new Error('键盘步骤至少需要一个有效按键')
  if (uniqueRawKeys.size !== rawKeys.length) throw new Error('键盘步骤不能包含重复按键')
  const keys = normalizeKeyValues(rawKeys)
  if (!keys.length) throw new Error('键盘步骤至少需要一个键')
  if (keys.length > KEYBOARD_AUTOMATION_MAX_KEYS_PER_STEP) {
    throw new Error(`单个键盘步骤最多支持 ${KEYBOARD_AUTOMATION_MAX_KEYS_PER_STEP} 个键`)
  }
  const options = normalizeKeyboardKeyOptions(keyOptions)
  const optionSet = new Set(options.map((option) => option.value))
  const unknownKey = keys.find((key) => !optionSet.has(key))
  if (unknownKey) throw new Error(`键盘步骤包含未知按键“${unknownKey}”`)
  const delayMs = step.delayMs
  if (typeof delayMs !== 'number' || !Number.isInteger(delayMs) || delayMs < 0 || delayMs > KEYBOARD_AUTOMATION_MAX_DELAY_MS) {
    throw new Error(`键盘步骤延迟必须是 0-${KEYBOARD_AUTOMATION_MAX_DELAY_MS} 的整数毫秒`)
  }
  return { keys, delayMs }
}

// 只有对象形式属于新配置，单字符 { 或 [ 仍按旧版按键文本兼容。
const isStructuredData = (value) => {
  const trimmed = value.trim()
  return trimmed.length > 1 && trimmed.startsWith('{')
}

// 复刻 robotgo 的常见移位符号映射，用于把旧版符号展示成可编辑的组合键。
const LEGACY_SHIFTED_KEYS = {
  '~': '`',
  '!': '1',
  '@': '2',
  '#': '3',
  '$': '4',
  '%': '5',
  '^': '6',
  '&': '7',
  '*': '8',
  '(': '9',
  ')': '0',
  '_': '-',
  '+': '=',
  '{': '[',
  '}': ']',
  '|': '\\',
  ':': ';',
  '"': "'",
  '<': ',',
  '>': '.',
  '?': '/'
}

// 将旧版单键文本转换成编辑器步骤，但不改变旧文本实际保存值。
export const legacyKeyboardToSteps = (data) => {
  const raw = String(data ?? '').trim()
  if (!raw) return []
  const normalized = raw.toLowerCase()
  if (LEGACY_SHIFTED_KEYS[raw]) {
    return [{ keys: ['shift', LEGACY_SHIFTED_KEYS[raw]], delayMs: 0 }]
  }
  if (/^[A-Z]$/.test(raw) || /^F(?:[1-9]|1[0-9]|2[0-4])$/.test(raw)) {
    return [{ keys: ['shift', normalized], delayMs: 0 }]
  }
  return [{ keys: [normalized], delayMs: 0 }]
}

// 解析旧版字符串或版本化 JSON，返回供前端编辑器使用的统一结果。
export const parseKeyboardAutomationData = (data, keyOptions = []) => {
  const raw = String(data ?? '')
  const trimmed = raw.trim()
  if (!trimmed) {
    return { mode: 'legacy', raw, steps: [], dirty: false }
  }
  if (!isStructuredData(trimmed)) {
    return { mode: 'legacy', raw, steps: legacyKeyboardToSteps(trimmed), dirty: false }
  }
  let parsed
  try {
    parsed = JSON.parse(trimmed)
  } catch (error) {
    throw new Error('键盘编排参数不是有效 JSON')
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('键盘编排参数必须是对象')
  }
  if (parsed.version !== KEYBOARD_AUTOMATION_VERSION) {
    throw new Error(`暂不支持键盘编排版本 ${String(parsed.version ?? '未知')}`)
  }
  if (!Array.isArray(parsed.steps) || !parsed.steps.length) {
    throw new Error('键盘编排至少需要一个步骤')
  }
  if (parsed.steps.length > KEYBOARD_AUTOMATION_MAX_STEPS) {
    throw new Error(`键盘编排最多支持 ${KEYBOARD_AUTOMATION_MAX_STEPS} 个步骤`)
  }
  const steps = parsed.steps.map((step) => normalizeStep(step, keyOptions))
  return { mode: 'structured', raw, steps, dirty: false }
}

// 校验导入数据或保存数据；旧版非空字符串保留原兼容行为。
export const validateKeyboardAutomationData = (data, keyOptions = []) => {
  const value = String(data ?? '').trim()
  if (!value) throw new Error('键盘操作参数不能为空')
  if (!isStructuredData(value)) return true
  parseKeyboardAutomationData(value, keyOptions)
  return true
}

// 将编辑器步骤规范化并序列化为后端保存格式。
export const serializeKeyboardAutomationSteps = (steps, keyOptions = []) => {
  if (!Array.isArray(steps) || !steps.length) throw new Error('键盘编排至少需要一个步骤')
  if (steps.length > KEYBOARD_AUTOMATION_MAX_STEPS) {
    throw new Error(`键盘编排最多支持 ${KEYBOARD_AUTOMATION_MAX_STEPS} 个步骤`)
  }
  const normalized = steps.map((step) => normalizeStep(step, keyOptions))
  return JSON.stringify({ version: KEYBOARD_AUTOMATION_VERSION, steps: normalized })
}

// 将键值转换为对用户友好的显示文本。
export const formatKeyboardKeys = (keys, keyOptions = []) => {
  const options = new Map(normalizeKeyboardKeyOptions(keyOptions).map((item) => [item.value, item.label]))
  return normalizeKeyValues(keys).map((key) => options.get(key) || (key.length === 1 ? key.toUpperCase() : key)).join(' + ')
}

// 生成键盘步骤预览，帮助用户确认组合键和释放后的等待时间。
export const formatKeyboardAutomationSteps = (steps, keyOptions = []) => {
  if (!Array.isArray(steps) || !steps.length) return '未配置键盘步骤'
  return steps.map((step, index) => {
    const keys = formatKeyboardKeys(step.keys, keyOptions)
    const delay = Number(step.delayMs) || 0
    return `${index + 1}. ${keys || '未选择按键'}（释放后等待 ${delay} ms）`
  }).join('；')
}

