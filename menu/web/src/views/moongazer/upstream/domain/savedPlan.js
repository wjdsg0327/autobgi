// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import { CONVERT_KINDS } from "./convert.js";
import { familyOptions, SLOTS } from "./customCharacter.js";
import { CUSTOM_WEAPON_RARITIES, WEAPON_SLOTS, weaponFamilyOptions } from "./customWeapon.js";
import { isWeaponType } from "./elements.js";
import { names } from "./gameData.js";
import {
  EMPTY_PLAN as BASE_EMPTY_PLAN,
  FOCUSES,
  MORA_EXP_GROUP,
  SPECIALTY_GROUP,
  WEEKLY_BOSS_GROUP,
  WORLD_BOSS_GROUP
} from "./plan.js";
import { DEFAULTS } from "./planDefaults.js";
import { parseResinSkips } from "./resinEstimate.js";
import {
  characterCaps,
  compareStages,
  isPlannable,
  stages,
  TALENTS,
  weaponCaps
} from "./planner.js";
import { isOneOf, isRecord } from "../lib/backend/shared.js";
// 在持久化模型中补齐树脂默认设置，不修改通用规划模块的共享对象。
const EMPTY_PLAN = { ...BASE_EMPTY_PLAN, resinSkips: [] };
const isLevel = (value, max) => typeof value === "number" && Number.isInteger(value) && value >= 1 && value <= max;
const isTalentGoal = (value) => value === 0 || isLevel(value, 10);
const isPhase = (value) => typeof value === "number" && Number.isInteger(value) && value >= 0 && value <= 6;
const isCopy = (value) => typeof value === "number" && Number.isInteger(value) && value >= 0;
// 读取有效等级和突破阶段，忽略格式不兼容的字段。
function parseStage(value) {
  if (!isRecord(value) || !isLevel(value.level, 90) || !isPhase(value.phase))
    return void 0;
  return { level: value.level, phase: value.phase };
}
// 校验角色目标中的等级与三项基础天赋。
function parseTarget(value) {
  const to = isRecord(value) ? value : {};
  const stage = parseStage(to.stage);
  const { auto, skill, burst } = isRecord(to.talents) ? to.talents : {};
  if (!stage || !isTalentGoal(auto) || !isTalentGoal(skill) || !isTalentGoal(burst)) {
    return void 0;
  }
  return { stage, talents: { auto, skill, burst } };
}
// 只保留三项天赋各出现一次的完整重要度顺序。
function parseOrder(value) {
  const order = Array.isArray(value) ? value.filter((t) => isOneOf(TALENTS, t)) : [];
  return order.length === 3 && new Set(order).size === 3 ? order : void 0;
}
// 仅保留当前版本资料中仍存在的自定义材料系列。
function parseSlots(value, slots, families) {
  const saved = isRecord(value) ? value : {};
  const known = {};
  for (const slot of slots) {
    const top = saved[slot];
    if (typeof top !== "string")
      continue;
    if (families(slot).some((family) => family.at(-1) === top))
      known[slot] = top;
  }
  return known;
}
const flag = (value) => value === true || void 0;
// 恢复自定义角色和武器的名称、材料、目标及可选设置。
function parseCustom(id, value) {
  const name = typeof value.name === "string" ? value.name.trim() : "";
  if (!name)
    return void 0;
  if (value.kind === "customWeapon") {
    const rarity2 = CUSTOM_WEAPON_RARITIES.find((r) => r === value.rarity);
    const to2 = parseStage(value.to);
    if (rarity2 === void 0 || !to2)
      return void 0;
    const slots2 = parseSlots(value.slots, WEAPON_SLOTS, weaponFamilyOptions);
    const type = isWeaponType(value.type) ? value.type : void 0;
    const expBoost = flag(value.expBoost);
    return { id, kind: "customWeapon", name, rarity: rarity2, type, slots: slots2, to: to2, expBoost };
  }
  const rarity = value.rarity === 4 || value.rarity === 5 ? value.rarity : void 0;
  const to = parseTarget(value.to);
  if (!rarity || !to)
    return void 0;
  const slots = parseSlots(value.slots, SLOTS, familyOptions);
  return { id, kind: "custom", name, rarity, slots, to, order: parseOrder(value.order) };
}
// 恢复目标并保留显式停用标记。
function parseGoal(value) {
  if (!isRecord(value))
    return void 0;
  const goal = parseKind(value);
  return goal && flag(value.off) ? { ...goal, off: true } : goal;
}
// 按目标类型读取真实角色、武器及武器实例识别字段。
function parseKind(value) {
  if (typeof value.id !== "string")
    return void 0;
  const { id } = value;
  if (value.kind === "custom" || value.kind === "customWeapon")
    return parseCustom(id, value);
  if (typeof value.key !== "string")
    return void 0;
  const { key } = value;
  if (value.kind === "weapon") {
    const to2 = parseStage(value.to);
    if (!to2 || !isPlannable("weapon", key))
      return void 0;
    return {
      id,
      kind: "weapon",
      key,
      to: to2,
      guid: typeof value.guid === "string" ? value.guid : void 0,
      wielder: typeof value.wielder === "string" ? value.wielder : void 0,
      copy: isCopy(value.copy) ? value.copy : void 0,
      expBoost: flag(value.expBoost)
    };
  }
  if (value.kind !== "character" || !isPlannable("character", key))
    return void 0;
  const to = parseTarget(value.to);
  if (!to)
    return void 0;
  return { id, kind: "character", key, to, order: parseOrder(value.order) };
}
// 默认目标只能使用客户端可选的等级节点。
function parseStageOf(value, caps) {
  const stage = parseStage(value);
  if (!stage || !stages(caps).some((s) => compareStages(s, stage) === 0))
    return void 0;
  return stage;
}
// 无效或缺失的默认设置回退到客户端默认值。
function parseDefaults(value) {
  const saved = isRecord(value) ? value : {};
  const character = isRecord(saved.character) ? saved.character : {};
  const talents = Array.isArray(character.talents) ? character.talents : [];
  const rank = (i) => {
    const level = talents[i];
    return isLevel(level, 10) ? level : DEFAULTS.character.talents[i];
  };
  return {
    character: {
      stage: parseStageOf(character.stage, characterCaps()) ?? DEFAULTS.character.stage,
      talents: [rank(0), rank(1), rank(2)]
    },
    weapon: parseStageOf(saved.weapon, weaponCaps(5)) ?? DEFAULTS.weapon
  };
}
const GROUPS = /* @__PURE__ */ new Set([
  MORA_EXP_GROUP,
  SPECIALTY_GROUP,
  WEEKLY_BOSS_GROUP,
  WORLD_BOSS_GROUP,
  ...names.materialTypes.filter((t) => t.tab !== "specialty").map((t) => t.id)
]);
// 去除已不存在的汇总分组，并保留用户选择的顺序。
function parseSummaryOrder(value) {
  if (!Array.isArray(value))
    return void 0;
  const ids = new Set(value.filter((id) => typeof id === "string" && GROUPS.has(id)));
  return ids.size > 0 ? [...ids] : void 0;
}
// 只保留当前支持的材料转换类别。
function parseConvert(value) {
  const kinds = Array.isArray(value) ? CONVERT_KINDS.filter((kind) => value.includes(kind)) : [];
  return kinds.length > 0 ? kinds : void 0;
}
// 兼容读取持久化规划，忽略单个无效目标并保留有效设置。
function parsePlan(value) {
  if (!isRecord(value))
    return EMPTY_PLAN;
  const goals = Array.isArray(value.goals) ? value.goals.flatMap((g) => parseGoal(g) ?? []) : [];
  const focus = isOneOf(FOCUSES, value.focus) ? value.focus : EMPTY_PLAN.focus;
  const summaryOrder = parseSummaryOrder(value.summaryOrder);
  const convert = parseConvert(value.convert);
  // 统一校验、去重并排序树脂来源；复数键优先，兼容历史单数键。
  const resinSkips = parseResinSkips(value.resinSkips ?? value.resinSkip);
  return { goals, focus, defaults: parseDefaults(value.defaults), summaryOrder, convert, resinSkips };
}
export {
  parseGoal,
  parsePlan
};
