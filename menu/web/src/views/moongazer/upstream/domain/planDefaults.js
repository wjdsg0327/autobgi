// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import {
  compareStages,
  stageAt,
  stages,
  TALENTS,
  talentPhase
} from "./planner.js";
const DEFAULTS = {
  character: { stage: { level: 90, phase: 6 }, talents: [9, 9, 6] },
  weapon: { level: 90, phase: 6 }
};
// 天赋所需突破阶段更高时自动提高默认等级目标。
function raiseForTalents(stage, phase, caps) {
  const lowest = stageAt(phase, caps);
  return compareStages(lowest, stage) > 0 ? lowest : stage;
}
const higher = (a, b) => compareStages(a, b) >= 0 ? a : b;
// 已达到的天赋不重复提升，等级目标保留当前培养进度。
function characterTarget(defaults, from, order, caps) {
  const talents = { auto: 0, skill: 0, burst: 0 };
  let phase = 0;
  for (const talent of TALENTS) {
    const level = defaults.character.talents[order.indexOf(talent)] ?? 0;
    if (level <= from.talents[talent])
      continue;
    talents[talent] = level;
    phase = Math.max(phase, talentPhase(level));
  }
  const stage = higher(from.stage, defaults.character.stage);
  return { stage: raiseForTalents(stage, phase, caps), talents };
}
// 武器目标既不能低于当前等级，也不能超出该星级上限。
function weaponTarget(defaults, from, caps) {
  const top = stages(caps).at(-1) ?? from;
  return higher(from, compareStages(defaults.weapon, top) > 0 ? top : defaults.weapon);
}
export {
  DEFAULTS,
  characterTarget,
  raiseForTalents,
  weaponTarget
};
