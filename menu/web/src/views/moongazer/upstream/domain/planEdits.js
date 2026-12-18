// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 批量操作保持选中项与未选中项各自的原始顺序。
export function moveGoals(plan, ids, to) {
  const picked = plan.goals.filter(goal => ids.has(goal.id));
  const rest = plan.goals.filter(goal => !ids.has(goal.id));
  return { ...plan, goals: to === 'first' ? [...picked, ...rest] : [...rest, ...picked] };
}
// 启用时移除停用标记，与望月设置文件兼容。
export function setGoalsOff(plan, ids, off) {
  return { ...plan, goals: plan.goals.map(goal => ids.has(goal.id) ? { ...goal, off: off || undefined } : goal) };
}
// 删除只影响明确选中的目标。
export function removeGoals(plan, ids) {
  return { ...plan, goals: plan.goals.filter(goal => !ids.has(goal.id)) };
}
// 普通拖动与键盘排序共用边界校验。
export function moveGoal(plan, from, to) {
  if (!plan.goals[from] || from === to || to < 0 || to >= plan.goals.length) return plan;
  const goals = [...plan.goals];
  const [goal] = goals.splice(from, 1);
  goals.splice(to, 0, goal);
  return { ...plan, goals };
}

// 显示索引映射回原规划，只移动指定目标，隐藏的已完成目标保持相对次序。
export function moveShownGoal(plan, shown, from, to) {
  if (!Number.isInteger(from) || !Number.isInteger(to) || from < 0 || to < 0 || from >= shown.length || to >= shown.length) return plan;
  const at = index => plan.goals.findIndex(goal => goal.id === shown[index]);
  return moveGoal(plan, at(from), at(to));
}

// 确认弹窗开启后快照仍可能更新，仅删除确认集合中此刻依旧完成的目标。
export function removeDone(plan, cards, asked) {
  const ids = new Set(cards.filter(card => card.done && asked.has(card.goal.id)).map(card => card.goal.id));
  return removeGoals(plan, ids);
}
