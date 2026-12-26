// BetterGI 条件的递归下降解析器；只解析文本，不使用 eval 或执行游戏操作。
const functions = new Set(['last-exec', 'q-ready', 'e-ready', 'e-cd', 'low-hp', 'battle-time', 'in-party', 'onfield', 't', 'since', 'count', 'min', 'max', 'last-check']);
const characterFunctions = new Set(['q-ready', 'e-ready', 'e-cd', 'in-party']);

// 词法按已声明的动作名合并连字符，保留 t-5 等算术表达式中的减号。
export function parseCombatCondition(expression, options = {}) {
  const source = String(expression ?? '').trim();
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
    const range = { 'q-ready': [0, 1], 'e-ready': [0, 1], 'e-cd': [0, 1], 'in-party': [1, 1], since: [0, 1], count: [0, 3], 'last-exec': [1, 3], 'battle-time': [1, 2], 'low-hp': [0, 0], onfield: [0, 0], t: [0, 0], 'last-check': [0, 0] }[name];
    if (range && (node.args.length < range[0] || node.args.length > range[1])) {
      if (name === 'battle-time') errors.push('条件函数 battle-time 需要 1 至 2 个参数（如 battle-time(5) 或 battle-time(5, false)），获取开战秒数请使用 t');
      else if (range[0] === range[1]) errors.push(`条件函数 ${name} 需要 ${range[0]} 个参数，当前传入 ${node.args.length} 个`);
      else errors.push(`条件函数 ${name} 需要 ${range[0]} 至 ${range[1]} 个参数，当前传入 ${node.args.length} 个`);
    }
    node.args.forEach((arg, index) => {
      if (['last-exec', 'battle-time'].includes(name) && index === 1 && (arg.type !== 'literal' || typeof arg.value !== 'boolean')) errors.push(`${name} 的第二个参数必须为 true 或 false`);
      const role = characterFunctions.has(name) && index === 0 ? 'character' : ((name === 'since' || name === 'count') && index === 0) || (name === 'last-exec' && index === 2) ? 'target' : 'value';
      visit(arg, role);
    });
  }
  visit(ast);
  return [...new Set(errors)];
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
