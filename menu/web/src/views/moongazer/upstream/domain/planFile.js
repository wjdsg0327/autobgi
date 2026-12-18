// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 标准规划文件只携带培养目标与设置，不泄漏原账号的武器实例编号。
import { claimWeapons, findWeapon, freeCopies, plannedWeapons, weaponPick } from './plan.js';
import { parseGoal, parsePlan } from './savedPlan.js';
import { isRecord } from '../lib/backend/shared.js';

// 非安全上下文也能创建独立的本地目标编号。
const newId = () => globalThis.crypto?.randomUUID?.() || `plan-${Date.now()}-${Math.random().toString(36).slice(2)}`;
const wielderOf = (account, goal) => findWeapon(account, goal)?.location ?? goal.wielder;

// 导出前临时认领武器，以保留当前装备者；标准设置包含树脂来源，不写回账号绑定。
export function planFileText(plan, account, app = 'ABGI', at = new Date()) {
  const { focus, defaults, convert = [], resinSkips = [] } = plan;
  return JSON.stringify({
    format: 'moongazer-plan', version: 1, app, exportedAt: at.toISOString(),
    settings: { focus, defaults, convert, resinSkips },
    goals: claimWeapons(plan.goals, account).map(goal => goal.kind === 'weapon'
      ? { ...goal, id: undefined, guid: undefined, copy: undefined, wielder: wielderOf(account, goal) }
      : { ...goal, id: undefined }),
  }, null, 2);
}

// 读取阶段只校验和生成新编号，预览确认之前不会改变现有规划。
export function readPlanText(text) {
  let value;
  try { value = JSON.parse(text); } catch { return 'damaged'; }
  if (!isRecord(value) || value.format !== 'moongazer-plan') return 'notPlan';
  if (typeof value.version !== 'number') return 'damaged';
  if (value.version > 1) return 'newer';
  if (value.version !== 1 || !Array.isArray(value.goals)) return 'damaged';
  const goals = [];
  const characters = new Set();
  for (const item of value.goals) {
    const goal = isRecord(item) ? parseGoal({ ...item, id: newId(), guid: undefined, copy: undefined }) : undefined;
    if (!goal || (goal.kind === 'character' && characters.has(goal.key))) continue;
    if (goal.kind === 'character') characters.add(goal.key);
    goals.push(goal);
  }
  // 设置统一交由持久化模型读取，包含树脂来源和历史键名兼容。
  const { focus, defaults, convert, resinSkips } = parsePlan(value.settings);
  return { goals, skipped: value.goals.length - goals.length,
    settings: isRecord(value.settings) ? { focus, defaults, convert, resinSkips } : undefined };
}

// 先全局匹配装备者，再分配等级最高的空余副本，每个实例和旧目标最多使用一次。
export function matchGoals(plan, account, goals) {
  const taken = new Set();
  const current = claimWeapons(plan.goals, account);
  const used = plannedWeapons(current, account);
  const planned = same => {
    const id = current.find(goal => !taken.has(goal.id) && same(goal))?.id;
    if (id !== undefined) taken.add(id);
    return id;
  };
  const own = (goal, weapon) => {
    used.add(weapon);
    return { goal: { ...goal, ...weaponPick(account, weapon) } };
  };
  const plannedWith = (goal, wielder) => planned(g => g.kind === 'weapon' && g.key === goal.key && wielderOf(account, g) === wielder);
  const free = goal => freeCopies(account, goal.key, used);
  const exact = goals.map(goal => {
    if (goal.kind === 'character') return { goal, planned: planned(g => g.kind === 'character' && g.key === goal.key) };
    if (goal.kind !== 'weapon') return { goal, planned: planned(g => g.kind === goal.kind && g.name === goal.name) };
    const id = plannedWith(goal, goal.wielder);
    if (id !== undefined) return { goal, planned: id };
    const held = goal.wielder ? free(goal).find(w => w.location === goal.wielder) : undefined;
    return held && own(goal, held);
  });
  return goals.map((goal, i) => {
    if (exact[i] || goal.kind !== 'weapon') return exact[i] ?? { goal };
    const [best] = free(goal);
    return best ? own(goal, best) : { goal: { ...goal, wielder: undefined }, planned: plannedWith(goal, undefined) };
  });
}

// 覆盖只修改培养目标；已规划的武器继续使用原实例。
export function importPlan(plan, account, file, { overwrite = false, settings = false } = {}) {
  const matches = matchGoals(plan, account, file.goals);
  const targets = new Map(overwrite ? matches.map(m => [m.planned, m.goal]) : []);
  const goals = plan.goals.map(goal => {
    const from = targets.get(goal.id);
    if (!from) return goal;
    if (goal.kind !== 'weapon' || from.kind !== 'weapon') return { ...from, id: goal.id };
    const { id, guid, wielder, copy } = goal;
    return { ...from, id, guid, wielder, copy };
  });
  return { ...plan, ...(settings ? file.settings : undefined),
    goals: [...goals, ...matches.flatMap(m => m.planned === undefined ? [m.goal] : [])] };
}
