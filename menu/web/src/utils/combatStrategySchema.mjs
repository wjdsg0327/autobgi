// 条件解析和分支排序共用纯函数，避免编辑、预览和 AI 返回的语义漂移。
import { validateCombatConditionAst, combatConditionConstant, normalizeConditionExpression, CONDITION_FUNCTION_NAMES } from "./combatStrategyConditions.mjs";
import { sortCombatStrategyActions } from "./combatStrategyBranches.mjs";
// BetterGI JSON 战斗策略的指令/条件元数据与客户端校验。
// 校验规则与后端 abgiAi/CombatStrategyAgent.go 保持一致，对齐 BetterGI JSON 解析器。

export const BUILTIN_CONDITION_NAMES = CONDITION_FUNCTION_NAMES;

export const MODERN_CONDITION_NAMES = new Set(["onfield", "min", "max", "last-check"]);
export const MODERN_CONDITION_VERSION = "0.63.1";

export const PSEUDO_CHARACTER_NAMES = new Set([
  "*",
  "通用",
  "万能",
  "当前",
  "当前角色",
  "任意",
  "任意角色",
  "任意队员",
  "全部",
  "全员",
  "所有角色",
  "全角色",
  "current",
  "currentcharacter",
  "any",
  "all",
]);

export const ACTION_NAME_PATTERN = /^[\p{L}][\p{L}\p{N}-]*$/u;
export const CONDITION_ALLOWED_PATTERN = /^[\p{L}\p{N}\s_.,()!+\-*/<>=&|]*$/u;
export const KEY_NAME_PATTERN = /^[A-Za-z0-9_]+$/;
export const COMMAND_PATTERN = /^([A-Za-z]+)(?:\(([^()]*)\))?$/;

export const COMMAND_NAMES = new Set([
  "skill", "e", "burst", "q", "attack",
  "charge", "wait", "after", "ready", "dash", "jump",
  "j", "walk", "w", "a", "s", "d",
  "check", "mousedown", "mouseup", "click",
  "moveby", "scroll", "verticalscroll", "keydown", "keyup", "keypress",
]);

// 条件函数元数据：用于条件构造器按钮和帮助抽屉。
export const CONDITION_FUNCTIONS = [
  {
    name: "q-ready()",
    label: "Q 就绪",
    args: "可选 1 个角色名",
    version: "0.62.2",
    description: "动作所属角色（或指定角色）的元素爆发是否就绪",
    example: "q-ready()",
  },
  {
    name: "e-ready()",
    label: "E 就绪",
    args: "可选 1 个角色名",
    version: "0.62.2",
    description: "动作所属角色（或指定角色）的元素战技是否就绪",
    example: "e-ready()",
  },
  {
    name: "e-cd()",
    label: "E 冷却",
    args: "可选 1 个角色名",
    version: "0.62.2",
    description: "元素战技的剩余冷却秒数，常与比较符连用",
    example: "e-cd() < 1",
  },
  {
    name: "low-hp()",
    label: "低血量",
    args: "无参数",
    version: "0.62.2",
    description: "参数：无；返回：布尔值。观测当前在场角色的低血量状态，不检查后台角色，也不接受阈值或角色名。正例 low-hp()；反例 low-hp(1)、low-hp(钟离)。",
    example: "low-hp()",
  },
  {
    name: "battle-time()",
    label: "开战计时",
    args: "1 个秒数",
    version: "0.62.2",
    description: "参数：第 1 位为秒数（数值，必填），第 2 位为 true/false（布尔值，选填）；返回：布尔值。观测战斗计时是否达到给定秒数。正例 battle-time(5)、battle-time(5, false)；反例 battle-time(true)。读取秒数请用 t。",
    example: "battle-time(5)",
  },
  {
    name: "in-party()",
    label: "队伍存在",
    args: "1 个角色名（必填）",
    version: "0.62.2",
    description: "队伍中存在指定角色",
    example: "in-party(钟离)",
  },
  {
    name: "onfield()",
    label: "当前在场",
    args: "无参数",
    version: "0.63.1",
    description: "动作所属角色当前在场；不接收角色参数",
    example: "onfield()",
  },
  {
    name: "since()",
    label: "间隔秒数",
    args: "可选 1 个动作名或优先级",
    version: "0.62.2",
    description: "距离目标动作上次执行经过的秒数；无参数时为当前动作",
    example: "since() > 5",
  },
  {
    name: "count()",
    label: "执行次数",
    args: "可选 动作名/优先级, 起始, 结束",
    version: "0.62.2",
    description: "目标动作的执行次数统计，常用于“本轮尚未执行”的顺序控制",
    example: "count(动作名) = 0",
  },
  {
    name: "last-exec",
    label: "上次动作",
    args: "最多 3 个参数",
    version: "0.62.2",
    description: "参数：第 1 位为秒数（数值，必填），第 2 位为 true/false（布尔值，选填），第 3 位为动作名或 Index（选填）；返回：布尔值。观测目标动作最近一次执行时间。正例 last-exec(15)、last-exec(15, false, 动作名)；反例 last-exec(true)。",
    example: "last-exec(15)",
  },
  {
    name: "t",
    label: "战斗时间",
    args: "内置时间值",
    version: "0.62.2",
    description: "参数：无；返回：数值（秒）。观测当前战斗经过时间，可直接比较。正例 t > 5；反例 t(5)。",
    example: "t > 5",
  },
  {
    name: "min()",
    label: "取小值",
    args: "2 个数值",
    version: "0.63.1",
    description: "参数：第 1、2 位均为数值；返回：数值，取较小值。正例 min(1, 2)、min(since(A), since(B))；反例 min(true, 2)、min(1)。",
    example: "min(since(a), since(b)) > 3",
  },
  {
    name: "max()",
    label: "取大值",
    args: "2 个数值",
    version: "0.63.1",
    description: "参数：第 1、2 位均为数值；返回：数值，取较大值。正例 max(1, 2)、max(since(A), since(B))；反例 max(false, 2)、max(1)。",
    example: "max(since(a), since(b)) > 3",
  },
  {
    name: "last-check()",
    label: "上次检测",
    args: "无参数",
    version: "0.63.1",
    description: "距离上次战斗结束检测经过的秒数",
    example: "last-check() > 3",
  },
];

// 条件构造器的运算符与常量 token。
export const CONDITION_OPERATOR_TOKENS = ["(", ")", "&&", "||", "!", ">", "<", "=", "+", "-", "*", "/"];

export const normalizePseudoCharacterName = (name) =>
  String(name || "").trim().replaceAll(" ", "").toLowerCase();

export const isValidActionName = (name) => {
  const value = String(name || "").trim();
  if (!value) return false;
  if (/^(true|false)$/i.test(value) || /^\d+(\.\d+)?$/.test(value)) return false;
  if (BUILTIN_CONDITION_NAMES.has(value.toLowerCase())) return false;
  return ACTION_NAME_PATTERN.test(value);
};

// 宽容拆分：用于 chips 展示，尽量还原用户输入，不做报错。
export const splitActionCommands = (value) => {
  const result = [];
  let current = "";
  let depth = 0;
  for (const char of String(value || "")) {
    if (char === "(") depth += 1;
    if (char === ")") depth = Math.max(0, depth - 1);
    if (char === "," && depth === 0) {
      if (current.trim()) result.push(current.trim());
      current = "";
      continue;
    }
    current += char;
  }
  if (current.trim()) result.push(current.trim());
  return result;
};

// 严格拆分：与 BetterGI 解析一致，返回首个结构性错误。
export const splitActionCommandsStrict = (value) => {
  const text = String(value ?? "").trim();
  const commands = [];
  let current = "";
  let depth = 0;
  for (const char of text) {
    if (char === "(") {
      depth += 1;
      if (depth > 1) return { error: "动作指令不支持嵌套括号" };
    }
    if (char === ")") {
      depth -= 1;
      if (depth < 0) return { error: "动作指令括号不匹配" };
    }
    if (char === "," && depth === 0) {
      const command = current.trim();
      if (!command) return { error: "动作指令之间不能出现空项" };
      commands.push(command);
      current = "";
      continue;
    }
    current += char;
  }
  if (depth !== 0) return { error: "动作指令括号不匹配" };
  const command = current.trim();
  if (!command) {
    if (text) return { error: "动作指令末尾不能使用逗号" };
  } else {
    commands.push(command);
  }
  return { commands };
};

const validateSecondsArgument = (command, value, allowZero) => {
  const seconds = Number(value);
  if (value === "" || Number.isNaN(seconds) || !Number.isFinite(seconds)) {
    return `${command} 的持续时间必须是有限数字`;
  }
  if (allowZero && seconds < 0) return `${command} 的持续时间不能小于 0`;
  if (!allowZero && seconds <= 0) return `${command} 的持续时间必须大于 0`;
  return null;
};

const isInt32 = (value) => /^-?\d+$/.test(value) && Number(value) >= -2147483648 && Number(value) <= 2147483647;

// 校验单条指令；返回错误信息或 null。
export const validateSingleCommand = (command) => {
  const match = COMMAND_PATTERN.exec(String(command || "").trim());
  if (!match) return `无法识别指令 ${JSON.stringify(command)}`;
  const rawName = match[1];
  const name = rawName.toLowerCase();
  if (rawName !== name) return `指令名区分大小写，请将 ${JSON.stringify(rawName)} 改为 ${JSON.stringify(name)}`;
  if (!COMMAND_NAMES.has(name)) return `不支持的指令 ${JSON.stringify(command)}`;
  const hasParens = String(command).includes("(");
  if (hasParens && !String(match[2] ?? "").trim()) return `指令 ${command} 不能使用空括号`;

  let args = [];
  if (match[2] !== undefined && String(match[2]).trim() !== "") {
    args = String(match[2]).split(",").map((arg) => arg.trim());
    if (args.some((arg) => !arg)) return `指令 ${command} 的参数不能为空`;
  }

  switch (name) {
    case "skill":
    case "e": {
      if (args.length > 2) return `${command} 最多只能填写两个参数`;
      const seen = new Set();
      for (const argument of args) {
        if (argument !== "hold" && argument !== "wait" && argument !== "fast") {
          return `${command} 不支持参数 ${JSON.stringify(argument)}`;
        }
        if (seen.has(argument)) return `${command} 的参数 ${argument} 不能重复`;
        seen.add(argument);
      }
      if (seen.has("fast") && seen.has("wait")) {
        return `${command} 中 fast 会忽略 wait，二者不能同时使用`;
      }
      return null;
    }
    case "burst":
    case "q":
    case "ready":
    case "check":
    case "jump":
    case "j":
      return args.length ? `${command} 不接收参数` : null;
    case "attack":
    case "charge":
    case "dash":
      if (args.length > 1) return `${command} 最多只能填写一个持续时间`;
      if (args.length === 1) return validateSecondsArgument(command, args[0], true);
      return null;
    case "wait":
    case "after":
      if (args.length !== 1) return `${command} 必须填写一个等待秒数`;
      return validateSecondsArgument(command, args[0], true);
    case "walk":
      if (args.length !== 2) return `${command} 必须填写方向和持续秒数两个参数`;
      if (args[0] !== "w" && args[0] !== "a" && args[0] !== "s" && args[0] !== "d") {
        return `${command} 的方向只能是 w、a、s、d`;
      }
      return validateSecondsArgument(command, args[1], false);
    case "w":
    case "a":
    case "s":
    case "d":
      if (args.length !== 1) return `${command} 必须填写一个持续秒数`;
      return validateSecondsArgument(command, args[0], false);
    case "mousedown":
    case "mouseup":
    case "click":
      if (args.length > 1) return `${command} 最多只能填写一个鼠标按键`;
      if (args.length === 1 && args[0] !== "left" && args[0] !== "right" && args[0] !== "middle") {
        return `${command} 的鼠标按键只能是 left、right、middle`;
      }
      return null;
    case "moveby":
      if (args.length !== 2) return `${command} 必须填写 x、y 两个整数`;
      if (!isInt32(args[0])) return `${command} 的 x 坐标必须是 32 位整数`;
      if (!isInt32(args[1])) return `${command} 的 y 坐标必须是 32 位整数`;
      return null;
    case "scroll":
    case "verticalscroll":
      if (args.length !== 1) return `${command} 必须填写一个滚动格数`;
      return isInt32(args[0]) ? null : `${command} 的滚动格数必须是 32 位整数`;
    case "keydown":
    case "keyup":
    case "keypress":
      if (args.length !== 1) return `${command} 必须填写一个按键名`;
      return KEY_NAME_PATTERN.test(args[0]) ? null : `${command} 的按键名只能包含英文字母、数字和下划线`;
    default:
      return null;
  }
};

// 完整校验一个动作的指令串，返回结构化错误列表。
export const validateActionCommands = (value, options = {}) => {
  const text = String(value ?? "").trim();
  if (!text) {
    // BetterGI 允许空 Action 作为只参与条件和计数的状态节点；默认仍保留严格校验行为。
    if (options.allowEmpty) return { commands: [], errors: [] };
    return { commands: [], errors: [{ command: "", message: "动作指令不能为空" }] };
  }
  const { commands, error } = splitActionCommandsStrict(text);
  if (error) {
    return { commands: [], errors: [{ command: "", message: error }] };
  }
  if (commands.length > 80) {
    return { commands, errors: [{ command: "", message: "单个动作不能超过 80 条指令" }] };
  }
  const errors = [];
  for (const command of commands) {
    const message = validateSingleCommand(command);
    if (message) errors.push({ command, message });
  }
  return { commands, errors };
};

// 从括号外提取条件函数调用（含嵌套参数内的调用）。
export const findConditionFunctionCalls = (expression) => {
  const runes = [...String(expression ?? "")];
  const calls = [];
  let index = 0;
  while (index < runes.length) {
    if (!/\p{L}/u.test(runes[index])) {
      index += 1;
      continue;
    }
    const nameStart = index;
    index += 1;
    while (index < runes.length && (/[\p{L}\p{N}]/u.test(runes[index]) || runes[index] === "-")) {
      index += 1;
    }
    const name = runes.slice(nameStart, index).join("");
    let openIndex = index;
    while (openIndex < runes.length && /\s/u.test(runes[openIndex])) {
      openIndex += 1;
    }
    if (openIndex >= runes.length || runes[openIndex] !== "(") {
      continue;
    }
    let depth = 1;
    let closeIndex = openIndex + 1;
    for (; closeIndex < runes.length; closeIndex += 1) {
      if (runes[closeIndex] === "(") depth += 1;
      if (runes[closeIndex] === ")") {
        depth -= 1;
        if (depth === 0) break;
      }
    }
    if (closeIndex < runes.length) {
      calls.push({
        name,
        arguments: runes.slice(openIndex + 1, closeIndex).join(""),
      });
      index = openIndex + 1;
    } else {
      index = openIndex + 1;
    }
  }
  return calls;
};

export const extractConditionFunctionNames = (expression) => {
  const names = new Set();
  for (const call of findConditionFunctionCalls(expression)) {
    names.add(call.name.toLowerCase());
  }
  return names;
};

// 拆分函数参数；空参数项返回 null 表示错误。
export const splitConditionArguments = (argumentsText) => {
  if (!String(argumentsText ?? "").trim()) return [];
  const result = [];
  let current = "";
  let depth = 0;
  for (const char of String(argumentsText)) {
    if (char === "(") depth += 1;
    if (char === ")") depth -= 1;
    if (char === "," && depth === 0) {
      const value = current.trim();
      if (!value) return null;
      result.push(value);
      current = "";
      continue;
    }
    current += char;
  }
  const value = current.trim();
  if (!value) return null;
  result.push(value);
  return result;
};

const sequenceTargetIsValid = (target, actionNames) => {
  const value = String(target ?? "").trim();
  if (!value) return false;
  if (actionNames?.has(value.toLowerCase())) return true;
  if (/^-?\d+(\.\d+)?$/.test(value)) return true;
  if (/[+\-*/()]/.test(value)) return true;
  return false;
};

// 校验条件表达式，返回 errors / warnings / usedFunctions。
export const validateConditionExpression = (expression, options = {}) => {
  const errors = [];
  const warnings = [];
  const usedFunctions = [];
  const text = String(expression ?? "").trim();
  const fail = (message) => errors.push(message);

  if (!text) {
    fail("条件表达式不能为空");
    return { errors, warnings, usedFunctions };
  }
  if (text.includes("_")) fail("条件标识符不支持下划线（_）");
  if ([...text].length > 1000) fail("条件表达式过长（超过 1000 字符）");
  if (!CONDITION_ALLOWED_PATTERN.test(text)) fail("条件表达式包含 BetterGI 不支持的字符");
  if (/==|!=|>=|<=/u.test(text)) fail("比较只支持 >、<、=，不支持 ==、!=、>=、<=");
  const logicalRemainder = text.replaceAll("&&", "").replaceAll("||", "");
  if (/[&|]/u.test(logicalRemainder)) fail("逻辑运算必须使用 && 或 ||");
  let depth = 0;
  for (const char of text) {
    if (char === "(") depth += 1;
    if (char === ")") {
      depth -= 1;
      if (depth < 0) {
        fail("条件表达式括号不匹配");
        break;
      }
    }
  }
  if (depth > 0 && !errors.includes("条件表达式括号不匹配")) fail("条件表达式括号不匹配");

  for (const call of findConditionFunctionCalls(text)) {
    const lowerName = call.name.toLowerCase();
    usedFunctions.push(call.name);
    if (!BUILTIN_CONDITION_NAMES.has(lowerName)) {
      if (options.actionNames?.has(lowerName)) {
        fail(`动作名 ${call.name} 只能作为 since/count/last-exec 的参数，不能直接调用`);
      } else {
        fail(`未知条件函数 ${call.name}`);
      }
      continue;
    }
    if (call.name !== lowerName) {
      fail(`条件函数名区分大小写，请使用 ${lowerName}`);
      continue;
    }
    // BetterGI 0.62+ / 最新版已原生支持 onfield/min/max/last-check，不再给出版本阻断告警。
    const args = splitConditionArguments(call.arguments);
    if (args === null) {
      fail(`条件函数 ${call.name} 的参数不能为空项`);
      continue;
    }
    if (lowerName === "q-ready" || lowerName === "e-ready" || lowerName === "e-cd") {
      if (args.length > 1) fail(`条件函数 ${call.name} 最多只能填写一个角色参数`);
      else if (args.length === 1) {
        validateConditionCharacter(call.name, args[0], options, errors, warnings);
      }
    } else if (lowerName === "onfield") {
      if (args.length !== 0) fail("onfield 不接收角色参数，它只检查当前动作的 Character");
    } else if (lowerName === "in-party") {
      if (args.length !== 1) fail("in-party 必须填写一个具体角色名");
      else validateConditionCharacter(call.name, args[0], options, errors, warnings);
    } else if (lowerName === "since") {
      if (args.length > 1) fail(`条件函数 ${call.name} 最多只能填写一个目标动作`);
      else if (args.length === 1 && options.actionNames && !sequenceTargetIsValid(args[0], options.actionNames)) {
        warnings.push(`${call.name} 引用的动作「${args[0]}」不存在`);
      }
    } else if (lowerName === "count") {
      if (args.length > 3) fail(`条件函数 ${call.name} 最多只能填写目标、起始和结束三个参数`);
      else if (args.length > 0 && options.actionNames && !sequenceTargetIsValid(args[0], options.actionNames)) {
        warnings.push(`${call.name} 引用的动作「${args[0]}」不存在`);
      }
    } else if (lowerName === "last-exec") {
      if (args.length > 3) fail(`条件函数 ${call.name} 最多只能填写三个参数`);
      else if (args.length === 3 && options.actionNames && !sequenceTargetIsValid(args[2], options.actionNames)) {
        warnings.push(`${call.name} 引用的动作「${args[2]}」不存在`);
      }
    }
  }
  // 规则扫描没有发现基础错误时，再执行 AST 校验，避免同一处语法问题重复报错。
  if (!errors.length) errors.push(...validateCombatConditionAst(text, options));
  return { errors, warnings, usedFunctions };
};

// 校验一条 PreActions 字符串，支持“角色名 指令串”和仅指令串两种格式。
export const validatePreAction = (value) => {
  const text = String(value ?? "").trim();
  if (!text) return "战前动作不能为空";
  const firstSpace = text.search(/\s/u);
  const commandText = firstSpace > 0 ? text.slice(firstSpace + 1).trim() : text;
  const result = validateActionCommands(commandText);
  return result.errors[0]?.message || "";
};

// 只有动作的全部可达分支都被先前恒真分支挡住时，才判定动作被完全遮蔽。
export const findBlockedCombatActions = (actions) => {
  const branches = sortCombatStrategyActions(actions).filter((branch) => !conditionAlwaysFalse(branch.condition));
  const seen = new Set();
  const blocked = [];
  let blocker = null;
  branches.forEach((branch) => {
    if (!seen.has(branch.sourceOrder)) {
      seen.add(branch.sourceOrder);
      if (blocker) blocked.push({ branch, blocker });
    }
    const constant = conditionConstantValue(branch.condition);
    if (!blocker && constant.known && constant.value) blocker = branch;
  });
  return blocked;
};

// 提示真正被完全遮蔽的动作；正常兜底、同动作其他分支和有提前分支的技能不误报。
export const analyzeCombatStrategy = (strategyOrActions) => {
  const actions = Array.isArray(strategyOrActions) ? strategyOrActions : strategyOrActions?.Actions ?? [];
  const diagnostics = findBlockedCombatActions(actions).map(({ branch, blocker }) =>
    '动作「' + (branch.action.Name || '动作 ' + (branch.sourceOrder + 1)) + '」的所有可达分支都被「' + (blocker.action.Name || '动作 ' + (blocker.sourceOrder + 1)) + '」的恒真分支遮蔽（两者均在队时）');
  actions.forEach((action) => {
    // 按动作独立检查按键，不能假设调度器会顺序执行另一个动作中的释放指令。
    const held = new Set();
    splitActionCommands(action.Action).forEach((command) => {
      const match = /^([a-z]+)(?:\(([^)]*)\))?$/iu.exec(command.trim());
      if (!match) return;
      const method = match[1].toLowerCase();
      const argument = String(match[2] || (method.startsWith('mouse') ? 'left' : '')).trim().toLowerCase();
      if (method === 'keydown' || method === 'mousedown') held.add(method + ':' + argument);
      if (method === 'keyup' || method === 'mouseup') held.delete((method === 'keyup' ? 'keydown' : 'mousedown') + ':' + argument);
      if (method === 'check' && held.size) diagnostics.push('动作「' + (action.Name || '未命名') + '」在 check 前仍有按键未释放');
    });
    if (held.size) diagnostics.push('动作「' + (action.Name || '未命名') + '」存在未配对的按键，建议在检测或结束前显式释放：' + [...held].join('、'));
  });
  return [...new Set(diagnostics)];
};

const validateConditionCharacter = (functionName, character, options, errors, warnings) => {
  const value = String(character ?? "").trim();
  if (!ACTION_NAME_PATTERN.test(value)) {
    errors.push(`条件函数 ${functionName} 的角色参数必须是未加引号的官方角色名`);
    return;
  }
  if (PSEUDO_CHARACTER_NAMES.has(normalizePseudoCharacterName(value))) {
    errors.push(`条件函数 ${functionName} 不能使用伪角色名「${value}」`);
    return;
  }
  if (options.knownCharacters && options.knownCharacters.size && !options.knownCharacters.has(value)) {
    warnings.push(`条件函数 ${functionName} 的角色「${value}」不在角色目录中，请确认名称`);
  }
};

// Character 为空时，无角色参数的 E/Q/在场条件无法定位目标角色。
export const conditionUsesImplicitCharacter = (expression) => {
  const runes = [...String(expression || "")];
  let index = 0;
  while (index < runes.length) {
    if (!/\p{L}/u.test(runes[index])) {
      index += 1;
      continue;
    }
    const nameStart = index;
    index += 1;
    while (index < runes.length && (/[\p{L}\p{N}]/u.test(runes[index]) || runes[index] === "-")) {
      index += 1;
    }
    const name = runes.slice(nameStart, index).join("").toLowerCase();
    if (name !== "q-ready" && name !== "e-ready" && name !== "e-cd" && name !== "onfield") {
      continue;
    }
    let nextIndex = index;
    while (nextIndex < runes.length && /\s/u.test(runes[nextIndex])) {
      nextIndex += 1;
    }
    if (nextIndex >= runes.length || runes[nextIndex] !== "(") return true;
    let depth = 1;
    let closeIndex = nextIndex + 1;
    for (; closeIndex < runes.length; closeIndex += 1) {
      if (runes[closeIndex] === "(") depth += 1;
      if (runes[closeIndex] === ")") {
        depth -= 1;
        if (depth === 0) break;
      }
    }
    if (name === "onfield" || closeIndex >= runes.length || !runes.slice(nextIndex + 1, closeIndex).join("").trim()) {
      return true;
    }
  }
  return false;
};

// 复用 AST 常量求值，避免 ! 与 &&/|| 的优先级误判。
export const conditionConstantValue = combatConditionConstant;

export const conditionAlwaysFalse = (expression) => {
  const constant = conditionConstantValue(expression);
  return constant.known && !constant.value;
};

// 判断一组动作中是否存在“可调度”的 check 指令。
export const strategyHasExecutableCheck = (actions) => {
  if (!Array.isArray(actions)) return false;
  return actions.some((action) => {
    const { commands } = validateActionCommands(action?.Action);
    if (!commands.includes("check")) return false;
    if (!conditionAlwaysFalse(action?.Condition?.Expression)) return true;
    return (action?.MorePriorities ?? []).some((priority) => !conditionAlwaysFalse(priority?.Expression));
  });
};

// 动作节点模板：build(character) 返回动作片段数组。
export const STRATEGY_TEMPLATES = [
  {
    key: "rotation",
    label: "主C 输出轮转",
    description: "E→平A→Q→ready 三段轮转，每段带 check",
    requiresCharacter: true,
    build: (character) => [
      {
        Name: `${character}-元素战技`,
        Character: character,
        Action: "e,attack(2),check",
        Condition: "e-ready()",
        Index: 100,
        EnsureCast: true,
      },
      {
        Name: `${character}-元素爆发`,
        Character: character,
        Action: "q,wait(0.3),ready,check",
        Condition: "q-ready()",
        Index: 110,
      },
      {
        Name: `${character}-空闲攻击`,
        Character: character,
        Action: "attack(2),check",
        Condition: "true",
        Index: 190,
      },
    ],
  },
  {
    key: "support",
    label: "后台辅助 EQ",
    description: "E、Q 就绪即放，适合副C/辅助",
    requiresCharacter: true,
    build: (character) => [
      {
        Name: `${character}-元素战技`,
        Character: character,
        Action: "e,check",
        Condition: "e-ready()",
        Index: 100,
        EnsureCast: true,
      },
      {
        Name: `${character}-元素爆发`,
        Character: character,
        Action: "q,wait(0.2),ready,check",
        Condition: "q-ready()",
        Index: 110,
      },
    ],
  },
  {
    key: "shield",
    label: "盾辅长按 E",
    description: "长按 E 建盾后短暂走位确认施放",
    requiresCharacter: true,
    build: (character) => [
      {
        Name: `${character}-开场护盾`,
        Character: character,
        Action: "e(hold),wait(0.3),w(0.2),check",
        Condition: "e-ready()",
        Index: 100,
        EnsureCast: true,
      },
    ],
  },
  {
    key: "healer",
    label: "治疗位",
    description: "E 治疗并确认施放",
    requiresCharacter: true,
    build: (character) => [
      {
        Name: `${character}-收尾治疗`,
        Character: character,
        Action: "e,check",
        Condition: "e-ready()",
        Index: 120,
        EnsureCast: true,
      },
    ],
  },
  {
    key: "first-cast",
    label: "首次施放兜底",
    description: "count 兜底：OCR 误判冷却时开场仍会尝试放一次 E",
    requiresCharacter: true,
    build: (character) => [
      {
        Name: `${character}-元素战技`,
        Character: character,
        Action: "e,check",
        Condition: `count(${character}-元素战技) = 0 || e-ready()`,
        Index: 90,
        EnsureCast: true,
      },
    ],
  },
  {
    key: "nahida",
    label: "长按 E 环扫",
    description: "纳西妲等长按 E 角色：按住 E 环扫后再检测",
    requiresCharacter: true,
    build: (character) => [
      {
        Name: `${character}-长按战技`,
        Character: character,
        Action: "e(hold),wait(0.6),check",
        Condition: "e-ready()",
        Index: 100,
        EnsureCast: true,
      },
    ],
  },
  {
    key: "check",
    label: "结束检测节点",
    description: "低优先级兜底 check，保证主循环能触发战斗结束检测",
    requiresCharacter: false,
    build: () => [
      {
        Name: "战斗结束检测",
        Character: "",
        Action: "check",
        Condition: "true",
        Index: 900000,
      },
    ],
  },
];
