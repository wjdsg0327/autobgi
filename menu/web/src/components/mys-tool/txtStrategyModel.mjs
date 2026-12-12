// TXT 原文是唯一事实来源；所有可视化节点保存 UTF-16 区间，不整篇重新序列化。
export const normalizeNewlines = (text) => String(text || '').replace(/^\uFEFF/u, '').replace(/\r\n?/gu, '\n')

// 只在括号外拆分，保留每一块的原始位置和空白。
export function splitRanges(text, separator, offset = 0) {
  const parts = []
  let start = 0, depth = 0
  for (let index = 0; index < text.length; index++) {
    const char = text[index]
    if (char === '(' || char === '（') depth++
    if (char === ')' || char === '）') depth--
    if ((char === separator || separator === ',' && char === '，') && depth <= 0) {
      parts.push({ text: text.slice(start, index), from: offset + start, to: offset + index })
      start = index + 1
    }
  }
  parts.push({ text: text.slice(start), from: offset + start, to: offset + text.length })
  return parts
}

// 去除节点边缘空白时仍保持其在原文中的真实范围。
const trimRange = (range) => {
  const leading = range.text.length - range.text.trimStart().length
  const text = range.text.trim()
  return { text, from: range.from + leading, to: range.from + leading + text.length }
}
export function commandInfo(text, actions = []) {
  const match = text.replaceAll('（', '(').replaceAll('，', ',').match(/^([\p{L}]+)(?:\(([^()]*)\))?$/u)
  if (!match) return null
  const definition = actions.find((action) => action.method === match[1] || action.aliases.includes(match[1]))
  return { method: match[1], args: text.includes('(') || text.includes('（') ? match[2].split(',').map((part) => part.trim()) : [], definition }
}

// 参数规则来自服务端目录，浏览器只实现规则种类，保存时仍由服务端独立复核。
export function argumentError(info, keys = []) {
  const { definition: action, args } = info
  if (!action) return `未知指令「${info.method}」（指令区分大小写）`
  if (args.length < action.min || args.length > action.max) return `需要 ${action.min}～${action.max} 个参数`
  if (args.some((arg) => !arg)) return '参数不能为空；无参数指令无需填写括号'
  const seconds = (value, positive = false) => /^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/iu.test(value) && Number.isFinite(Number(value)) && Number(value) >= 0 && (!positive || Number(value) > 0) && Number(value) <= 2147483.647
  if (action.kind === 'skill' && (args.some((arg) => !['hold', 'wait', 'fast'].includes(arg)) || new Set(args).size !== args.length)) return '仅支持不重复的 hold、wait、fast'
  if (action.kind === 'skill' && args.includes('wait') && args.includes('fast')) return 'wait 和 fast 不能同时使用'
  if (['seconds', 'positiveSeconds'].includes(action.kind) && args.length && !seconds(args[0], action.kind === 'positiveSeconds')) return '时间必须为有效秒数，行走时间必须大于零'
  if (action.kind === 'walk' && (!['w', 'a', 's', 'd'].includes(args[0]) || !seconds(args[1], true))) return '方向为 w/a/s/d，时间为大于零的秒数'
  if (action.kind === 'mouse' && args.length && !['left', 'right', 'middle'].includes(args[0])) return '鼠标键为 left、right 或 middle'
  if (action.kind === 'integers' && args.some((arg) => !/^[+-]?\d+$/u.test(arg) || Number(arg) < -2147483648 || Number(arg) > 2147483647)) return '请输入 32 位有符号整数'
  if (action.kind === 'key' && !/^(?:VK_)?[A-Za-z0-9_]+$/u.test(args[0])) return '请输入虚拟按键名称，如 W、SPACE、VK_LSHIFT'
  if (action.kind === 'key' && keys.length && !keys.includes(args[0].toUpperCase().replace(/^VK_/u, ''))) return '未知虚拟按键，请使用 W、SPACE、VK_LSHIFT 等名称'
  return ''
}

// 轮次保持区间形式，预览只测试指定轮次是否命中，不展开无界数组。
export function roundsError(value) {
  if (!value.trim()) return 'round 需要轮次，如 round(1,3-5)'
  for (const item of value.split(',')) {
    if (!/^\d+(?:\s*-\s*\d+)?$/u.test(item.trim())) return '轮次必须为正整数或递增范围，如 1,3-5'
    const [start, end = start] = item.split('-').map(Number)
    if (start <= 0 || end < start || end > 2147483647) return '轮次范围必须从小到大，且不超过 32 位正整数'
  }
  return ''
}
export const matchesRound = (rounds, round) => !rounds || !roundsError(rounds) && rounds.split(',').some((item) => { const [start, end = start] = item.split('-').map(Number); return round >= start && round <= end })

// 解析失败的段仍保留 text 和区间，界面只禁止该段可视化修改，不丢弃原文。
export function parseTXT(source, catalog = { actions: [], characters: [] }) {
  const segments = [], diagnostics = [], held = new Map()
  const known = new Set(catalog.characters.flatMap((character) => [character.name, ...(character.aliases || [])]))
  let active = 0
  const add = (severity, message, from, to = from) => {
    const prefix = source.slice(0, from)
    diagnostics.push({ severity, message, from, to, line: prefix.split('\n').length, column: from - prefix.lastIndexOf('\n') })
  }
  if (new TextEncoder().encode(source).length > (catalog.maxBytes || 131072)) add('error', '正文不能超过 128 KiB', 0)
  let offset = 0
  for (const raw of source.split('\n')) {
    let line = raw
    if (!line.trim() || /^\s*(?:\/\/|#)/u.test(line)) { offset += raw.length + 1; continue }
    const comment = line.indexOf('//')
    if (comment >= 0) { add('error', '请把行尾注释移到独立的 // 注释行', offset + comment, offset + line.length); line = line.slice(0, comment) }
    for (const rawStatement of splitRanges(line, ';', offset)) {
      const statement = trimRange(rawStatement)
      if (!statement.text) continue
      const separator = statement.text.indexOf(' ')
      if (separator <= 0) { add('error', '请使用「角色名 空格 动作」格式', statement.from, statement.to); continue }
      const character = statement.text.slice(0, separator)
      if (known.size && !known.has(character)) add('warning', `角色目录中未找到「${character}」，请核对官方名称或别名`, statement.from, statement.from + character.length)
      const actionStart = statement.from + separator + 1
      for (const rawSegment of splitRanges(statement.text.slice(separator + 1), '|', actionStart)) {
        const segment = { ...trimRange(rawSegment), character, statementFrom: statement.from, statementTo: statement.to, characterTo: statement.from + character.length, actions: [], rounds: '', roundToken: null, valid: true }
        const before = diagnostics.length
        if (!segment.text) add('error', '动作段不能为空', segment.from, segment.to)
        for (const [index, rawToken] of splitRanges(segment.text, ',', segment.from).entries()) {
          const token = { ...trimRange(rawToken) }
          const info = commandInfo(token.text, catalog.actions)
          if (!info) { add('error', '无法解析动作，请检查括号、英文逗号及指令名称', token.from, token.to); segment.actions.push(token); continue }
          Object.assign(token, info)
          if (info.method === 'round') {
            const rounds = info.args.join(',')
            if (index !== 0) add('error', 'round 必须位于动作段开头，请用 | 分隔', token.from, token.to)
            const error = roundsError(rounds)
            if (error) add('error', error, token.from, token.to)
            segment.rounds = rounds; segment.roundToken = token
            continue
          }
          segment.actions.push(token)
          const error = argumentError(info, catalog.keys)
          if (error) { add('error', `${info.definition?.label || ''}${info.definition ? '：' : ''}${error}`, token.from, token.to); continue }
          active++
          const method = info.definition.method
          if (method === 'attack' && Number(info.args[0]) > 5) add('warning', '连续普攻超过 5 秒，可考虑分段插入 check', token.from, token.to)
          const key = `${method.startsWith('mouse') ? '鼠标' : '键盘'} ${String(info.args[0] || 'left').toUpperCase().replace(/^VK_/u, '')}`
          if (['keydown', 'mousedown'].includes(method)) held.set(key, token.from)
          if (['keyup', 'mouseup'].includes(method)) held.delete(key)
        }
        if (segment.roundToken && !segment.actions.length) add('error', 'round 后需要实际动作', segment.from, segment.to)
        segment.valid = !diagnostics.slice(before).some((item) => item.severity === 'error') && comment < 0
        segments.push(segment)
      }
    }
    offset += raw.length + 1
  }
  if (!active) add('error', '策略至少需要一个可执行动作', 0)
  for (const [key, from] of held) add('warning', `显式按住的输入尚未释放：${key}`, from)
  return { segments, diagnostics }
}

// 所有编辑操作返回最小变更，由 CodeMirror 事务统一承担撤销历史。
export const applyChange = (source, change) => source.slice(0, change.from) + change.insert + source.slice(change.to)

// 新角色紧跟当前出场段；拆开 | 时补回后续段的角色名，其他原文不重新生成。
export function insertSegment(source, segment, character, actions) {
  if (!segment) return { from: source.length, to: source.length, insert: `${source && !source.endsWith('\n') ? '\n' : ''}${character} ${actions}` }
  if (!segment.valid) {
    const end = source.indexOf('\n', segment.statementTo)
    const at = end < 0 ? source.length : end
    return { from: at, to: at, insert: `\n${character} ${actions}` }
  }
  const pipe = source.indexOf('|', segment.to)
  if (pipe >= 0 && pipe < segment.statementTo) return { from: pipe, to: pipe + 1, insert: `;\n${character} ${actions};\n${segment.character} ` }
  return { from: segment.statementTo, to: segment.statementTo, insert: `;\n${character} ${actions}` }
}
export function insertActions(segment, index, text) {
  const action = segment.actions[index]
  if (action) return { from: action.to, to: action.to, insert: `,${text}` }
  const at = segment.roundToken?.to ?? segment.to
  return { from: at, to: at, insert: `${segment.roundToken || segment.actions.length ? ',' : ''}${text}` }
}
export function removeAction(segment, index) {
  const action = segment.actions[index], previous = segment.actions[index - 1], next = segment.actions[index + 1]
  if (!action) return null
  if (next) return { from: action.from, to: next.from, insert: '' }
  if (previous) return { from: previous.to, to: action.to, insert: '' }
  return { from: action.from, to: action.to, insert: '' }
}

// 删除最后一个动作时移除对应段，不留下只能手工修复的空动作段。
export function removeSegment(source, segment, segments) {
  const siblings = segments.filter((item) => item.statementFrom === segment.statementFrom)
  const index = siblings.indexOf(segment)
  if (siblings.length > 1) return index === 0
    ? { from: segment.from, to: siblings[1].from, insert: '' }
    : { from: siblings[index - 1].to, to: segment.to, insert: '' }
  const lineStart = source.lastIndexOf('\n', segment.statementFrom - 1) + 1
  const lineEnd = source.indexOf('\n', segment.statementTo)
  const end = lineEnd < 0 ? source.length : lineEnd
  const nextSemi = source.indexOf(';', segment.statementTo)
  if (nextSemi >= 0 && nextSemi < end) return { from: segment.statementFrom, to: nextSemi + 1, insert: '' }
  const previousSemi = source.lastIndexOf(';', segment.statementFrom - 1)
  return { from: previousSemi >= lineStart ? previousSemi : segment.statementFrom, to: segment.statementTo, insert: '' }
}
export function moveAction(source, segment, from, to) {
  if (from === to || !segment.actions[from] || !segment.actions[to]) return null
  const first = Math.min(from, to), last = Math.max(from, to)
  const selected = segment.actions.slice(first, last + 1)
  const texts = selected.map((item) => source.slice(item.from, item.to))
  const [moving] = texts.splice(from - first, 1); texts.splice(to - first, 0, moving)
  const insert = selected.map((item, index) => texts[index] + (index < selected.length - 1 ? source.slice(item.to, selected[index + 1].from) : '')).join('')
  return { from: selected[0].from, to: selected.at(-1).to, insert }
}
export function setRounds(segment, rounds) {
  if (segment.roundToken) return { from: segment.roundToken.from, to: rounds ? segment.roundToken.to : segment.actions[0]?.from ?? segment.roundToken.to, insert: rounds ? `round(${rounds})` : '' }
  return { from: segment.from, to: segment.from, insert: rounds ? `round(${rounds}),` : '' }
}
export function fixInlineComment(source, from) {
  const start = source.lastIndexOf('\n', from - 1) + 1
  const end = source.indexOf('\n', from)
  const to = end < 0 ? source.length : end
  return { from: start, to, insert: `${source.slice(from, to)}\n${source.slice(start, from).trimEnd()}` }
}

// 文本光标插入根据左右动作边界补分隔符，选区内的原文由用户主动替换。
export function cursorInsertion(source, selection, text, character) {
  const { from, to } = selection
  const start = Math.max(source.lastIndexOf('\n', from - 1), source.lastIndexOf(';', from - 1)) + 1
  const left = source.slice(start, from)
  const lineEnd = source.indexOf('\n', to)
  const right = source.slice(to, lineEnd < 0 ? source.length : lineEnd)
  if (!left.trim() && !right.trim()) return { from, to, insert: `${character} ${text}` }
  if (/^\s*(?:\/\/|#)/u.test(left)) return { from, to, insert: text }
  const prefix = left.trimEnd()
  const needsComma = prefix.includes(' ') && !/[,，|;]$/u.test(prefix) && !/^[^ ]+\s*$/u.test(left)
  return { from, to, insert: `${needsComma ? ',' : ''}${text}${right.trim() && !/^[\s]*[,，|;]/u.test(right) ? ',' : ''}` }
}
