// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import { WEAPON_SLOTS } from "./customWeapon.js";
import { planner as data } from "./gameData.js";
import { raiseNeed } from "./planner.js";
import { isOneOf } from "../lib/backend/shared.js";
const SLOTS = ["common", "specialty", "boss", "gem", "book", "weekly"];
const table = data;
// 列出自定义角色各材料槽位可选择的系列。
function familyOptions(slot) {
  return table.families[slot];
}
// 将材料槽位占位符映射为选中的实际材料，缺失时保留未知标记。
function material(slots, token) {
  const [slot, tier] = token.split(":");
  if (!isOneOf(SLOTS, slot))
    return token;
  const family = table.families[slot].find((f) => f.at(-1) === slots[slot]);
  return family?.[Number(tier)] ?? `?${token}`;
}
// 把通用成本模板替换为自定义角色的材料系列。
function fill(slots, costs) {
  return costs.map(
    (cost) => Object.fromEntries(
      Object.entries(cost).map(([token, count]) => [material(slots, token), count])
    )
  );
}
// 按通用五星角色成本计算自定义角色的等级和天赋需求。
function customNeed(slots, from, to) {
  const talent = fill(slots, table.customCosts.talent);
  return raiseNeed(fill(slots, table.customCosts.ascension), [talent, talent, talent], from, to);
}
// 未知材料使用问号前缀，便于界面标记和筛选。
function isUnknown(key) {
  return key.startsWith("?");
}
// 解析角色与武器未知材料标记，返回槽位与阶数。
function unknownSlot(key) {
  const [, weapon, slot, tier] = /^\?(w-)?(\w+):(\d+)$/.exec(key) ?? [];
  if (weapon) {
    return isOneOf(WEAPON_SLOTS, slot) ? { of: "weapon", slot, tier: Number(tier) } : void 0;
  }
  return isOneOf(SLOTS, slot) ? { of: "character", slot, tier: Number(tier) } : void 0;
}
export {
  SLOTS,
  customNeed,
  familyOptions,
  isUnknown,
  unknownSlot
};
