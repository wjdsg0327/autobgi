// AI 候选先经过确定性修复与校验，失败时保留编辑器当前内容，不把错误交给用户手工处理。
import { isValidActionName, validateActionCommands, validateConditionExpression, validatePreAction, conditionUsesImplicitCharacter, findBlockedCombatActions, conditionConstantValue, strategyHasExecutableCheck } from './combatStrategySchema.mjs';
import { sortCombatStrategyActions } from './combatStrategyBranches.mjs';

// 仅转换旧 AI 提示词产出的动作衔接形式和无参 battle-time，保持与后端修复器一致。
function repairLegacyCondition(expression, action, names) {
  let result = String(expression ?? '').replace(/(^|[^\p{L}\p{N}_-])battle-time(\s*\(\s*\))?(?=$|[^\p{L}\p{N}_(-])/giu, '$1t');
  result = result.replace(/(^|[^\p{L}\p{N}-])last-exec\s*=\s*([\p{L}][\p{L}\p{N}-]*|-?\d+)(?=\s*(?:&&|\|\||\)|$))/giu, (match, prefix, target) => {
    const resolved = names.get(target.toLowerCase());
    // 没有可信目标时不猜测名称，保留原式交给校验和服务端自动修复。
    if (!resolved || resolved === action) return match;
    return `${prefix}(count(${target}) > 0 && (count() = 0 || since(${target}) < since()))`;
  });
  return result;
}

// 只有纯普攻/重击兜底可以下移；技能或状态标记不进行改变玩法的自动调整。
function isAttackFallback(action) {
  const { commands, errors } = validateActionCommands(action.Action);
  const names = commands.map((command) => command.split('(')[0].trim());
  return !errors.length && names.some((name) => ['attack', 'charge'].includes(name))
    && names.every((name) => ['attack', 'charge', 'wait', 'after', 'ready', 'check', 'dash', 'jump', 'j'].includes(name));
}

// 返回经过复制、修复和完整校验的文档；从不修改调用者的原始候选。
export function prepareGeneratedCombatStrategy(document, options = {}) {
  const strategy = JSON.parse(JSON.stringify(document));
  if (!strategy || !strategy.Info || !Array.isArray(strategy.Actions) || !strategy.Actions.length) throw new Error('AI 未返回完整策略');
  const warnings = [];
  const names = new Map();
  strategy.Actions.forEach((action) => {
    if (action?.Name) names.set(String(action.Name).toLowerCase(), action);
    names.set(String(action?.Index), action);
  });
  strategy.Actions.forEach((action) => {
    if (!action || !action.Condition || !Array.isArray(action.MorePriorities)) return;
    [action.Condition, ...action.MorePriorities].forEach((branch) => {
      const repaired = repairLegacyCondition(branch.Expression, action, names);
      if (repaired !== branch.Expression) {
        if (/battle-time/i.test(branch.Expression) && !/battle-time/i.test(repaired)) {
          warnings.push(`已将「${action.Name}」中的无参 battle-time 自动修正为 t`);
        }
        if (/last-exec\s*=/i.test(branch.Expression) && !/last-exec\s*=/i.test(repaired)) {
          warnings.push(`已将「${action.Name}」的旧式动作衔接条件改为目标动作执行后仅衔接一次`);
        }
        branch.Expression = repaired;
      }
    });
  });
  // 保持动作 Index 不变，避免破坏数字形式的 count/since 引用。
  const blockers = new Set(findBlockedCombatActions(strategy.Actions).map(({ branch, blocker }) => {
    if (isAttackFallback(blocker.action)) return blocker.action;
    if (isAttackFallback(branch.action)) return branch.action;
    return null;
  }).filter(Boolean));
  const maxPriority = Math.max(...sortCombatStrategyActions(strategy.Actions).map((branch) => branch.priority));
  let tail = maxPriority;
  blockers.forEach((action) => {
    if (!isAttackFallback(action) || tail >= 2147483637) return;
    tail += 10;
    const main = conditionConstantValue(action.Condition.Expression);
    if (main.known && main.value) {
      action.Condition.Expression = 'false';
      action.MorePriorities.push({ Expression: 'true', Priority: tail });
    }
    action.MorePriorities.forEach((branch) => {
      const constant = conditionConstantValue(branch.Expression);
      if (constant.known && constant.value) branch.Priority = tail;
    });
    warnings.push(`已将「${action.Name}」的无条件攻击兜底移至技能分支之后`);
  });
  const errors = validateGeneratedCombatStrategy(strategy, options);
  if (errors.length) throw new Error(`AI 策略未通过执行校验：${errors.join('；')}`);
  return { strategy, warnings: [...new Set(warnings)] };
}

// AI 新建、微调和局部应用都使用同一个返回前校验，不依赖文件名或页面输入状态。
export function validateGeneratedCombatStrategy(strategy, options = {}) {
  if (!strategy?.Info || !Array.isArray(strategy.Actions) || !strategy.Actions.length) return ['缺少 Info 或 Actions'];
  const errors = [];
  const actionNames = new Set();
  if (strategy.Actions.length > 512) errors.push('动作数不能超过 512');
  strategy.Actions.forEach((action, index) => {
    const name = String(action?.Name ?? '').trim();
    if (!isValidActionName(name)) errors.push(`动作 ${index + 1} 的名称无效`);
    if (actionNames.has(name.toLowerCase())) errors.push(`动作名重复：${name}`);
    actionNames.add(name.toLowerCase());
  });
  const expressionOptions = { actionNames, knownCharacters: options.knownCharacters, strictReferences: true };
  strategy.Actions.forEach((action, index) => {
    const label = action?.Name || `动作 ${index + 1}`;
    if (!Number.isInteger(action?.Index) || action.Index < -2147483648 || action.Index > 2147483647) errors.push(`${label}：Index 必须是 32 位整数`);
    validateActionCommands(action?.Action, { allowEmpty: true }).errors.forEach((error) => errors.push(`${label}：${error.message}`));
    if (!action?.Condition || !Array.isArray(action?.MorePriorities)) { errors.push(`${label}：Condition 或 MorePriorities 类型错误`); return; }
    if (action.MorePriorities.length > 20) errors.push(`${label}：MorePriorities 不能超过 20 条`);
    [action.Condition, ...action.MorePriorities].forEach((branch, branchIndex) => {
      if (branchIndex > 0 && (!Number.isInteger(branch?.Priority) || branch.Priority < -2147483648 || branch.Priority > 2147483647)) errors.push(`${label}：额外优先级必须是 32 位整数`);
      validateConditionExpression(branch?.Expression, expressionOptions).errors.forEach((error) => errors.push(`${label}：${error}`));
      if (!action.Character && conditionUsesImplicitCharacter(branch?.Expression)) errors.push(`${label}：无角色条件必须指定角色`);
    });
  });
  if (!Array.isArray(strategy.Info.PreActions)) errors.push('PreActions 必须是数组');
  else strategy.Info.PreActions.forEach((preAction, index) => { const error = validatePreAction(preAction); if (error) errors.push(`战前动作 ${index + 1}：${error}`); });
  findBlockedCombatActions(strategy.Actions).forEach(({ branch, blocker }) => errors.push(`「${branch.action.Name}」的所有分支被「${blocker.action.Name}」遮蔽`));
  return [...new Set(errors)];
}
