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
