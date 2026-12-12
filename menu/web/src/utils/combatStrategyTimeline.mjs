// 与编辑器共用 BetterGI 分支展开规则。
import { sortCombatStrategyActions } from "./combatStrategyBranches.mjs";
export { sortCombatStrategyActions, expandCombatStrategyBranches } from "./combatStrategyBranches.mjs";
// BetterGI JSON 战斗策略时间线构建工具。
// 该模块只做确定性的近似计算，不会修改原始策略对象，也不会执行真实按键。
import { splitActionCommands } from "./combatStrategySchema.mjs";

// 重新导出宽容拆分器，预览组件可直接复用与编辑器相同的括号解析规则。
export { splitActionCommands };

// 换人时间和技能冷却仅用于动画参考，实际数值仍由 BetterGI 运行时决定。
export const DEFAULT_SWITCH_DURATION = 0.4;
export const DEFAULT_SKILL_COOLDOWN = 10;
export const DEFAULT_BURST_COOLDOWN = 15;

// 各类指令的基础时长，数值用于保持时间线可读，而不是复刻角色动作帧。
const DEFAULT_COMMAND_DURATIONS = Object.freeze({
  skill: 0.2,
  e: 0.2,
  burst: 1.7,
  q: 1.7,
  attack: 1,
  charge: 1,
  wait: 0.5,
  after: 0.5,
  ready: 0.08,
  check: 0.08,
  dash: 0.3,
  jump: 0.25,
  j: 0.25,
  w: 0.25,
  a: 0.25,
  s: 0.25,
  d: 0.25,
  walk: 0.25,
  mousedown: 0.08,
  mouseup: 0.08,
  click: 0.08,
  moveby: 0.1,
  scroll: 0.1,
  verticalscroll: 0.1,
  keydown: 0.08,
  keyup: 0.08,
  keypress: 0.08,
});

// 解析单条动作指令，故意保持宽容，便于用户在编辑中暂存非法输入。
export const parseCombatCommand = (value) => {
  const raw = String(value ?? "").trim();
  if (!raw) {
    return { raw, name: "", args: [], valid: false, warning: "动作指令为空" };
  }
  const match = /^([A-Za-z]+)(?:\((.*)\))?$/u.exec(raw);
  if (!match) {
    return { raw, name: raw.toLowerCase(), args: [], valid: false, warning: `无法解析动作指令“${raw}”` };
  }
  const sourceName = match[1];
  const name = sourceName.toLowerCase();
  const args = match[2] === undefined
    ? []
    : String(match[2]).split(",").map((item) => item.trim()).filter((item) => item !== "");
  const warning = sourceName !== name ? `指令“${raw}”包含大写字母，演示按小写处理` : "";
  return { raw, name, args, valid: true, warning };
};

// 将参数转换为非负秒数；无效参数返回默认值并附带中文提示。
const readSeconds = (raw, fallback, label) => {
  const value = Number(raw);
  if (raw !== undefined && Number.isFinite(value) && value >= 0) {
    return { value, warning: "" };
  }
  const warning = raw === undefined
    ? ""
    : `${label}参数“${String(raw)}”无效，使用约 ${fallback} 秒`;
  return { value: fallback, warning };
};

// 返回动作指令的近似时长，供时间线和外部预览组件复用。
export const describeCommandDuration = (command, options = {}) => {
  const parsed = typeof command === "object" && command !== null
    ? command
    : parseCombatCommand(command);
  const customDurations = options.commandDurations && typeof options.commandDurations === "object"
    ? options.commandDurations
    : {};
  const defaults = { ...DEFAULT_COMMAND_DURATIONS, ...customDurations };
  const base = Number.isFinite(Number(defaults[parsed.name]))
    ? Number(defaults[parsed.name])
    : 0.2;
  const warnings = [];
  if (parsed.warning) warnings.push(parsed.warning);
  if (!parsed.valid || !parsed.name) {
    warnings.push(parsed.warning || "动作指令为空，使用约 0.2 秒占位");
    return { ...parsed, duration: 0.2, warnings };
  }

  // 技能参数只影响演示节奏，实际施法时间由游戏和角色动作决定。
  if (parsed.name === "skill" || parsed.name === "e") {
    let duration = base;
    if (parsed.args.includes("hold")) duration += 0.45;
    if (parsed.args.includes("wait")) duration += 0.25;
    if (parsed.args.includes("fast")) duration = Math.min(duration, 0.12);
    return { ...parsed, duration, warnings };
  }

  // 普攻、蓄力、移动及等待类指令优先读取用户写入的秒数参数。
  if (["attack", "charge", "wait", "after", "dash"].includes(parsed.name)) {
    const result = readSeconds(parsed.args[0], base, parsed.name);
    if (result.warning) warnings.push(result.warning);
    return { ...parsed, duration: result.value, warnings };
  }
  if (["w", "a", "s", "d"].includes(parsed.name)) {
    const result = readSeconds(parsed.args[0], base, parsed.name);
    if (result.warning) warnings.push(result.warning);
    return { ...parsed, duration: result.value, warnings };
  }
  if (parsed.name === "walk") {
    const result = readSeconds(parsed.args[1], base, parsed.name);
    if (result.warning) warnings.push(result.warning);
    return { ...parsed, duration: result.value, warnings };
  }

  // 未知指令仍生成短事件，避免单个拼写错误让整条动画消失。
  if (!(parsed.name in defaults)) {
    warnings.push(`暂不识别指令“${parsed.raw}”，使用约 0.2 秒占位`);
    return { ...parsed, duration: 0.2, warnings };
  }
  return { ...parsed, duration: base, warnings };
};

// 只返回数字的便捷接口，适合模板中直接显示动作估算时长。
export const estimateCommandDuration = (command, options = {}) =>
  describeCommandDuration(command, options).duration;

// 读取动作或优先级节点里的条件表达式，兼容字符串和对象两种 JSON 形态。
export const getConditionExpression = (source) => {
  if (typeof source === "string") return source.trim();
  if (!source || typeof source !== "object") return "";
  return String(source.Expression ?? source.expression ?? "").trim();
};

// 将条件函数翻译为动画中的简短提示，无法识别的复杂表达式仍会原样保留。
export const extractConditionHints = (expression) => {
  const text = String(expression ?? "").trim();
  if (!text) return [];
  const hints = [];
  const add = (value) => {
    if (value && !hints.includes(value)) hints.push(value);
  };
  if (/^false$/iu.test(text) || /(?:^|[\s(])false(?:$|[\s)])/iu.test(text)) {
    add("条件为 false，本动作不会执行");
  }
  if (/\bq-ready\s*\(/iu.test(text)) add("等待 Q 就绪");
  if (/\be-ready\s*\(/iu.test(text)) add("等待 E 就绪");
  const eCdCall = /\be-cd\s*\(\s*[^)]*\s*\)/iu.test(text);
  const eCd = /\be-cd\s*\(\s*[^)]*\s*\)\s*(<=|>=|=|<|>)?\s*([0-9]+(?:\.[0-9]+)?)/iu.exec(text);
  if (eCd) add(`E 冷却${eCd[1] ? ` ${eCd[1]} ${eCd[2]} 秒` : "条件"}`);
  else if (eCdCall) add("检查 E 冷却");
  const since = /\bsince\s*\(\s*([^)]*)\s*\)\s*(<=|>=|=|<|>)?\s*([0-9]+(?:\.[0-9]+)?)/iu.exec(text);
  if (since) {
    const target = since[1].trim() || "当前动作";
    add(`距「${target}」执行间隔${since[2] ? ` ${since[2]} ${since[3]} 秒` : "条件"}`);
  }
  const count = /\bcount\s*\(\s*([^)]*)\s*\)/iu.exec(text);
  if (count) add(`执行次数：${count[1].trim() || "当前动作"}`);
  if (!hints.length) add(`条件：${text}`);
  return hints;
};

// 统一获取策略动作数组，允许直接传 Actions 数组或带 Actions 字段的策略对象。
const getStrategyActions = (strategyOrActions) => {
  if (Array.isArray(strategyOrActions)) return strategyOrActions;
  if (strategyOrActions && Array.isArray(strategyOrActions.Actions)) return strategyOrActions.Actions;
  if (strategyOrActions && Array.isArray(strategyOrActions.actions)) return strategyOrActions.actions;
  return [];
};

// 为 E/Q 技能选择参考冷却，并允许调用方按需要覆写近似值。
const getReferenceCooldown = (commandName, options) => {
  const value = commandName === "q" || commandName === "burst"
    ? options.burstCooldown ?? options.qCooldown ?? DEFAULT_BURST_COOLDOWN
    : options.skillCooldown ?? options.eCooldown ?? DEFAULT_SKILL_COOLDOWN;
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? number : (commandName === "q" || commandName === "burst" ? DEFAULT_BURST_COOLDOWN : DEFAULT_SKILL_COOLDOWN);
};

// 为单个动作生成动作事件，保留来源、条件和解析警告供 Vue 组件展示。
const buildActionEvents = (entry, options) => {
  const action = entry.action || {};
  const actionName = String(action.Name ?? action.name ?? "").trim();
  const character = String(action.Character ?? action.character ?? "").trim() || "当前角色";
  const condition = entry.condition ?? getConditionExpression(action.Condition ?? action.condition);
  const priorityConditions = Array.isArray(action.MorePriorities)
    ? action.MorePriorities.map((item) => getConditionExpression(item)).filter(Boolean)
    : [];
  const conditionHints = [...new Set([
    ...extractConditionHints(condition),
    ...priorityConditions.flatMap((item) => extractConditionHints(item)),
  ])];
  const rawCommands = splitActionCommands(action.Action ?? action.action ?? "");
  const commands = rawCommands.length ? rawCommands : [""];
  const events = [];
  let localTime = 0;
  const actionWarnings = [];

  // 空动作保留一个占位事件，确保编辑器里的半成品仍可以预览。
  if (!rawCommands.length) actionWarnings.push("动作没有可执行指令");
  commands.forEach((command, commandIndex) => {
    const detail = describeCommandDuration(command, options);
    const start = localTime;
    const end = start + detail.duration;
    const event = {
      type: "action",
      character,
      actionName: actionName || `动作-${entry.displayOrder}`,
      command: detail.raw || "(空动作)",
      commandName: detail.name || "unknown",
      commandIndex,
      start,
      end,
      duration: detail.duration,
      index: entry.index,
      priority: entry.priority,
      branchType: entry.branchType,
      branchIndex: entry.branchIndex,
      branchLabel: entry.branchType === "more-priority" ? `额外优先级 ${entry.branchIndex + 1}` : "主条件",
      sourceOrder: entry.sourceOrder,
      sourceAction: action,
      condition,
      priorityConditions: [...priorityConditions],
      conditionHints: [...conditionHints],
      warnings: [...detail.warnings],
      estimated: true,
    };
    if (["skill", "e", "burst", "q"].includes(detail.name)) {
      const kind = detail.name === "q" || detail.name === "burst" ? "q" : "e";
      const cooldownSeconds = getReferenceCooldown(detail.name, options);
      event.cooldown = {
        type: kind,
        label: kind.toUpperCase(),
        seconds: cooldownSeconds,
        estimated: true,
        start,
        end: start + cooldownSeconds,
      };
      event.conditionHints = [...event.conditionHints, `${kind.toUpperCase()} 冷却参考 ${cooldownSeconds} 秒（估算）`];
    }
    events.push(event);
    localTime = end;
    actionWarnings.push(...detail.warnings);
  });

  // 将动作级警告去重后挂到首个事件，便于组件以一张卡片显示提示。
  const uniqueWarnings = [...new Set(actionWarnings.filter(Boolean))];
  if (events[0]) events[0].warnings = [...new Set([...events[0].warnings, ...uniqueWarnings])];
  return {
    ...entry,
    character,
    actionName,
    branchLabel: entry.branchType === "more-priority" ? `额外优先级 ${entry.branchIndex + 1}` : "主条件",
    condition,
    priorityConditions,
    conditionHints,
    duration: localTime,
    events,
    warnings: uniqueWarnings,
  };
};

// 构建可直接供 Vue 渲染的一轮近似时间线。
export const buildCombatStrategyTimeline = (strategyOrActions, options = {}) => {
  const config = options && typeof options === "object" ? options : {};
  const switchDuration = Number.isFinite(Number(config.switchDuration)) && Number(config.switchDuration) >= 0
    ? Number(config.switchDuration)
    : DEFAULT_SWITCH_DURATION;
  const sorted = sortCombatStrategyActions(getStrategyActions(strategyOrActions));
  const actionEntries = sorted.map((entry, index) => buildActionEvents({ ...entry, displayOrder: index + 1 }, config));
  const events = [];
  const characters = [];
  const warnings = [];
  let currentCharacter = "";
  let elapsed = 0;

  // 在相邻动作角色变化处插入换人事件，并将动作的局部时间平移到全局时间。
  actionEntries.forEach((entry) => {
    const character = entry.character || "当前角色";
    if (currentCharacter && currentCharacter !== character) {
      const switchEvent = {
        type: "switch",
        character,
        fromCharacter: currentCharacter,
        toCharacter: character,
        actionName: "换人",
        command: "switch",
        commandName: "switch",
        start: elapsed,
        end: elapsed + switchDuration,
        duration: switchDuration,
        estimated: true,
        warnings: switchDuration === DEFAULT_SWITCH_DURATION ? [] : ["换人时间为自定义估算"],
        conditionHints: [],
      };
      events.push(switchEvent);
      elapsed = switchEvent.end;
    }
    if (!characters.includes(character)) characters.push(character);
    entry.events.forEach((event) => {
      const shifted = {
        ...event,
        start: event.start + elapsed,
        end: event.end + elapsed,
        cooldown: event.cooldown
          ? { ...event.cooldown, start: event.cooldown.start + elapsed, end: event.cooldown.end + elapsed }
          : undefined,
      };
      events.push(shifted);
    });
    elapsed += entry.duration;
    currentCharacter = character;
    warnings.push(...entry.warnings);
  });

  // 对根级警告和动作级提示去重，避免相同非法命令反复占据界面。
  const uniqueWarnings = [...new Set(warnings.filter(Boolean))];
  const cooldowns = events.filter((event) => event.cooldown).map((event) => ({
    ...event.cooldown,
    character: event.character,
    actionName: event.actionName,
    command: event.command,
  }));
  return {
    events,
    actions: actionEntries,
    characters,
    cooldowns,
    warnings: uniqueWarnings,
    totalDuration: elapsed,
    switchDuration,
    estimated: true,
  };
};

// 提供简短别名，方便组件按“时间线”语义引入。
export const createCombatStrategyTimeline = buildCombatStrategyTimeline;

// 兼容组件中更简短的命名习惯，保持所有别名指向同一个纯函数实现。
export const buildTimeline = buildCombatStrategyTimeline;
export const buildStrategyTimeline = buildCombatStrategyTimeline;

// 导出默认参数，便于组件在提示中展示当前估算依据。
export const combatStrategyTimelineDefaults = Object.freeze({
  switchDuration: DEFAULT_SWITCH_DURATION,
  skillCooldown: DEFAULT_SKILL_COOLDOWN,
  burstCooldown: DEFAULT_BURST_COOLDOWN,
});
