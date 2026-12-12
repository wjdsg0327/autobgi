// 主条件和额外优先级共享这份分支结构；稳定次序与 BetterGI 的展开顺序一致。
export function expandCombatStrategyBranches(actions) {
  const branches = [];
  (Array.isArray(actions) ? actions : []).forEach((action, sourceOrder) => {
    const index = Number(action.Index ?? action.index ?? 0);
    const condition = action.Condition ?? action.condition ?? {};
    branches.push({ action, sourceOrder, index, priority: index, condition: String(condition.Expression ?? condition.expression ?? ''), branchType: 'main', branchIndex: -1 });
    (action.MorePriorities ?? action.morePriorities ?? []).forEach((item, branchIndex) => {
      branches.push({ action, sourceOrder, index, priority: Number(item.Priority ?? item.priority ?? 0), condition: String(item.Expression ?? item.expression ?? ''), branchType: 'more-priority', branchIndex });
    });
  });
  return branches;
}

// 数值相同保持主条件在前、额外优先级在后以及动作声明顺序。
export function sortCombatStrategyActions(actions) {
  return expandCombatStrategyBranches(actions).sort((a, b) => a.priority - b.priority || a.sourceOrder - b.sourceOrder || a.branchIndex - b.branchIndex);
}
