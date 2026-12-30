// BetterGI 条件的递归下降解析器；只解析文本，不使用 eval 或执行游戏操作。
// 唯一条件函数元数据源；保留旧集合导出供调用方兼容。
export const CONDITION_FUNCTION_SPECS = {
  'low-hp': { range: [0, 0], roles: [], returnType: 'boolean', signature: 'low-hp()', example: 'low-hp()', desc: '仅检测当前在场角色低血量，不支持传入角色名或血量阈值' },
  onfield: { range: [0, 0], roles: [], returnType: 'boolean', signature: 'onfield()', example: 'onfield()', desc: '检测动作所属角色是否当前在场' },
  t: { range: [0, 0], roles: [], returnType: 'number', signature: 't', example: 't > 5', desc: '当前战斗经过的秒数' },
  'last-check': { range: [0, 0], roles: [], returnType: 'number', signature: 'last-check()', example: 'last-check() > 3', desc: '距离上次战斗结束检测经过的秒数' },
  'q-ready': { range: [0, 1], roles: ['character'], returnType: 'boolean', signature: 'q-ready([角色名])', example: 'q-ready()', desc: '检测动作所属角色或指定角色的元素爆发是否就绪' },
  'e-ready': { range: [0, 1], roles: ['character'], returnType: 'boolean', signature: 'e-ready([角色名])', example: 'e-ready()', desc: '检测动作所属角色或指定角色的元素战技是否就绪' },
  'e-cd': { range: [0, 1], roles: ['character'], returnType: 'number', signature: 'e-cd([角色名])', example: 'e-cd() < 1', desc: '元素战技剩余冷却秒数' },
  'in-party': { range: [1, 1], roles: ['character'], returnType: 'boolean', signature: 'in-party(角色名)', example: 'in-party(钟离)', desc: '检测队伍中是否存在指定角色' },
  since: { range: [0, 1], roles: ['target'], returnType: 'number', signature: 'since([动作名或Index])', example: 'since() > 5', desc: '距离目标动作上次执行经过的秒数' },
  count: { range: [0, 3], roles: ['target', 'number', 'number'], returnType: 'number', signature: 'count([动作名或Index], [起始秒], [结束秒])', example: 'count(动作名) = 0', desc: '目标动作在时间范围内的执行次数' },
  'last-exec': { range: [1, 3], roles: ['number', 'boolean', 'target'], returnType: 'boolean', signature: 'last-exec(秒数, [布尔], [动作名或Index])', example: 'last-exec(15)', desc: '判断目标动作最近一次执行是否满足指定秒数和方向' },
  'battle-time': { range: [1, 2], roles: ['number', 'boolean'], returnType: 'boolean', signature: 'battle-time(秒数, [布尔])', example: 'battle-time(5)', desc: '判断战斗时间是否达到指定秒数' },
  min: { range: [2, 2], roles: ['number', 'number'], returnType: 'number', signature: 'min(数值1, 数值2)', example: 'min(since(A), since(B))', desc: '返回两个数值中的较小值' },
  max: { range: [2, 2], roles: ['number', 'number'], returnType: 'number', signature: 'max(数值1, 数值2)', example: 'max(since(A), since(B))', desc: '返回两个数值中的较大值' },
};
const functions = new Set(Object.keys(CONDITION_FUNCTION_SPECS));
export const CONDITION_FUNCTION_NAMES = functions;
const characterFunctions = new Set(['q-ready', 'e-ready', 'e-cd', 'in-party']);

// 词法按已声明的动作名合并连字符，保留 t-5 等算术表达式中的减号。
export function parseCombatCondition(expression, options = {}) {
  const source = String(expression ?? '').trim();
  if (source.includes('_')) throw new Error('条件标识符不支持下划线（_）');
  if (source.length > 4000) throw new Error('条件表达式过长');
  if (!source) return { type: 'literal', value: true };
  const known = new Set([...functions, ...Array.from(options.actionNames ?? [], (name) => String(name).toLowerCase())]);
  const tokens = [];
  let i = 0;
  while (i < source.length) {
    const char = source[i];
    if (/\s/u.test(char)) { i++; continue; }
    const pair = source.slice(i, i + 2);
    if (['&&', '||'].includes(pair)) { tokens.push({ value: pair }); i += 2; continue; }
    if ('()+-*/<>=!,'.includes(char)) { tokens.push({ value: char }); i++; continue; }
    if (/[\d.]/u.test(char)) {
      const start = i++;
      while (i < source.length && /[\d.]/u.test(source[i])) i++;
      const number = source.slice(start, i);
      if (!/^(?:\d+(?:\.\d*)?|\.\d+)$/u.test(number) || !Number.isFinite(Number(number))) throw new Error(`无效数字 ${number}`);
      tokens.push({ type: 'literal', value: Number(number) });
      continue;
    }
    if (/\p{L}/u.test(char)) {
      const start = i++;
      while (i < source.length && /[\p{L}\p{N}]/u.test(source[i])) i++;
      if (source[i] === '-') {
        let end = i + 1;
        while (end < source.length && /[\p{L}\p{N}-]/u.test(source[end])) end++;
        while (end > i && !known.has(source.slice(start, end).toLowerCase())) end--;
        i = Math.max(i, end);
      }
      const word = source.slice(start, i);
      tokens.push(word === 'true' || word === 'false' ? { type: 'literal', value: word === 'true' } : { type: 'identifier', value: word });
      continue;
    }
    throw new Error(`条件表达式包含无法识别的字符：${char}`);
  }
  tokens.push({ type: 'end', value: '' });
  let cursor = 0;
  let depth = 0;
  const peek = () => tokens[cursor] ?? tokens[tokens.length - 1];
  const take = (value) => peek().value === value && peek().type !== 'end' ? (cursor++, true) : false;
  const requireToken = (value) => { if (!take(value)) throw new Error(value === ')' ? '条件表达式括号不匹配' : `缺少 ${value}`); };
  // 数值、函数和一元运算都产生 AST，参数的语义由独立遍历校验。
  function primary() {
    if (++depth > 64) throw new Error('条件表达式嵌套过深');
    try {
      if (take('!')) return { type: 'unary', operator: '!', operand: primary() };
      if (take('-')) return { type: 'unary', operator: '-', operand: primary() };
      if (take('(')) { const node = binary(0); requireToken(')'); return node; }
      const token = peek();
      if (token.type === 'literal') { cursor++; return token; }
      if (token.type !== 'identifier') throw new Error(`条件表达式缺少操作数：${token.value || '末尾'}`);
      cursor++;
      const node = { type: 'call', name: token.value, args: [], called: false };
      if (take('(')) {
        node.called = true;
        if (!take(')')) {
          do { node.args.push(binary(0)); } while (take(','));
          requireToken(')');
        }
      }
      return node;
    } finally { depth--; }
  }
  const precedence = { '||': 1, '&&': 2, '>': 3, '<': 3, '=': 3, '+': 4, '-': 4, '*': 5, '/': 5 };
  function binary(minimum) {
    let left = primary();
    while ((precedence[peek().value] ?? 0) > minimum) {
      const operator = tokens[cursor++].value;
      left = { type: 'binary', operator, left, right: binary(precedence[operator]) };
    }
    return left;
  }
  const ast = binary(0);
  if (peek().type !== 'end') throw new Error(`条件表达式存在多余内容：${peek().value}`);
  return ast;
}

// 角色名和动作名只在对应参数位置作为引用；其他裸名称必须是内置函数。
export function validateCombatConditionAst(expression, options = {}) {
  const errors = [];
  const names = new Set(Array.from(options.actionNames ?? [], (name) => String(name).toLowerCase()));
  let ast;
  try { ast = parseCombatCondition(expression, options); } catch (error) { return [error.message]; }
  function visit(node, role = 'value') {
    if (node.type === 'literal') {
      if (role === 'character' || (role === 'target' && typeof node.value !== 'number')) errors.push('角色或动作参数类型无效');
      return;
    }
    if (role === 'character') {
      if (node.type !== 'call' || node.called || node.args.length) errors.push('角色参数必须是未加引号的具体角色名');
      return;
    }
    if (role === 'target' && node.type === 'call' && !node.called) {
      if (options.strictReferences && !names.has(node.name.toLowerCase())) errors.push(`引用的动作「${node.name}」不存在`);
      return;
    }
    if (node.type === 'unary') { visit(node.operand); return; }
    if (node.type === 'binary') { visit(node.left); visit(node.right); return; }
    const name = node.name.toLowerCase();
    if (!functions.has(name)) { errors.push(`未知条件函数 ${node.name}`); return; }
    if (name === 'last-exec' && !node.args.length) {
      errors.push('last-exec 是时间条件函数；动作衔接请使用 count(目标动作) > 0 && since(目标动作) < since()');
      return;
    }
    const spec = CONDITION_FUNCTION_SPECS[name];
    const range = spec?.range;
    if (range && (node.args.length < range[0] || node.args.length > range[1])) {
      const count = range[0] === range[1] ? `${range[0]} 个` : `${range[0]} 至 ${range[1]} 个`;
      errors.push(`条件函数 ${name} 需要 ${count}参数，当前传入 ${node.args.length} 个；正确签名 ${spec.signature}，示例 ${spec.example}${spec.desc ? `，${spec.desc}` : ''}`);
    }
    node.args.forEach((arg, index) => {
      const argRole = spec.roles[index] ?? 'value';
      if (argRole === 'boolean' && inferReturnType(arg) !== 'boolean') errors.push(`${name} 的第二个参数必须为布尔表达式；正确签名 ${spec.signature}`);
      if (argRole === 'number' && inferReturnType(arg) !== 'number') errors.push(`${name} 的第 ${index + 1} 个参数必须是数值，不能是布尔值；正确签名 ${spec.signature}`);
      if (argRole === 'target' && inferReturnType(arg) === 'boolean') errors.push(`${name} 的动作目标不能是布尔表达式；正确签名 ${spec.signature}`);
      const role = argRole === 'character' ? 'character' : argRole === 'target' ? 'target' : 'value';
      visit(arg, role);
    });
  }
  visit(ast);
  return [...new Set(errors)];
}

// 递归推断表达式结果类型；裸动作引用保持 unknown，允许作为 target 参数。
function inferReturnType(node) {
  if (node?.type === 'literal') return typeof node.value === 'boolean' ? 'boolean' : 'number';
  if (node?.type === 'call') return CONDITION_FUNCTION_SPECS[node.name.toLowerCase()]?.returnType || 'unknown';
  if (node?.type === 'unary') {
    const operand = inferReturnType(node.operand);
    if (node.operator === '!') return 'boolean';
    return operand === 'number' ? 'number' : 'unknown';
  }
  if (node?.type === 'binary') {
    if (['>', '<', '=', '&&', '||'].includes(node.operator)) return 'boolean';
    return inferReturnType(node.left) === 'number' && inferReturnType(node.right) === 'number' ? 'number' : 'unknown';
  }
  return 'unknown';
}

// AST 解析成功后才规范化已知调用，避免文本替换改变有参调用或参数内容。
export function normalizeConditionExpression(expression, { actionCharacter, actionNames } = {}) {
  const source = String(expression ?? '');
  const warnings = [];
  try { parseCombatCondition(source, { actionNames }); } catch { return { expression: source, warnings }; }
  let result = source;
  result = result.replace(/(^|[^\p{L}\p{N}_-])([\p{L}-]+)(\s*)\(\s*\)/gu, (match, prefix, rawName) => {
    const name = rawName.toLowerCase();
    if (!functions.has(name)) return match;
    if (rawName !== name) warnings.push(`条件函数名已规范为 ${name}`);
    if (name === 'battle-time') { warnings.push('无参 battle-time 已规范为 t'); return `${prefix}t`; }
    return `${prefix}${name}()`;
  });
  result = result.replace(/(^|[^\p{L}\p{N}_-])([\p{L}-]+)(?=\s*\()/gu, (match, prefix, rawName) => {
    const name = rawName.toLowerCase();
    if (!functions.has(name) || rawName === name) return match;
    warnings.push(`条件函数名已规范为 ${name}`);
    return `${prefix}${name}`;
  });
  if (actionCharacter) {
    const escaped = String(actionCharacter).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    const pattern = new RegExp(`(^|[^\\p{L}\\p{N}_-])low-hp\\s*\\(\\s*(${escaped})\\s*\\)`, 'giu');
    result = result.replace(pattern, (_match, prefix) => { warnings.push('low-hp(当前动作角色) 已规范为 low-hp()'); return `${prefix}low-hp()`; });
  }
  return { expression: result, warnings: [...new Set(warnings)] };
}

// 常量求值保持 BetterGI 的数值布尔转换及运算符优先级，未知状态不推断为确定结果。
export function combatConditionConstant(expression) {
  const unknown = { known: false, value: false };
  const truth = (value) => typeof value === 'boolean' ? value : value > 0;
  function evaluate(node) {
    if (node.type === 'literal') return { known: true, value: node.value };
    if (node.type === 'call') return unknown;
    if (node.type === 'unary') {
      const operand = evaluate(node.operand);
      return operand.known ? { known: true, value: node.operator === '!' ? !truth(operand.value) : -Number(operand.value) } : unknown;
    }
    const left = evaluate(node.left);
    const right = evaluate(node.right);
    const op = node.operator;
    if (op === '&&' && ((left.known && !truth(left.value)) || (right.known && !truth(right.value)))) return { known: true, value: false };
    if (op === '||' && ((left.known && truth(left.value)) || (right.known && truth(right.value)))) return { known: true, value: true };
    if (!left.known || !right.known) return unknown;
    const a = Number(left.value), b = Number(right.value);
    const values = { '&&': truth(left.value) && truth(right.value), '||': truth(left.value) || truth(right.value), '>': a > b, '<': a < b, '=': Math.abs(a - b) < 0.0001, '+': a + b, '-': a - b, '*': a * b, '/': b === 0 ? 0 : a / b };
    return { known: true, value: values[op] };
  }
  try {
    const result = evaluate(parseCombatCondition(expression));
    return result.known ? { known: true, value: truth(result.value) } : unknown;
  } catch { return unknown; }
}
