// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import { planner as data } from "./gameData.js";
import {
  raiseWeaponNeed
} from "./planner.js";
import { isOneOf } from "../lib/backend/shared.js";
const WEAPON_SLOTS = ["weapon", "elite", "common"];
const CUSTOM_WEAPON_RARITIES = [3, 4, 5];
const table = data;
// 列出自定义武器各材料槽位可选择的系列。
function weaponFamilyOptions(slot) {
  return table.weaponFamilies[slot];
}
// 将武器成本模板的槽位映射为实际材料或未知标记。
function material(slots, token) {
  const [slot, tier] = token.split(":");
  if (!isOneOf(WEAPON_SLOTS, slot))
    return token;
  const family = table.weaponFamilies[slot].find((f) => f.at(-1) === slots[slot]);
  return family?.[Number(tier)] ?? `?w-${token}`;
}
// 按自定义武器星级和所选材料系列计算培养需求。
function customWeaponNeed(rarity, slots, from, to, terms = {}) {
  const costs = (table.customWeaponCosts[rarity] ?? []).map(
    (cost) => Object.fromEntries(
      Object.entries(cost).map(([token, count]) => [material(slots, token), count])
    )
  );
  return raiseWeaponNeed(costs, rarity, from, to, terms);
}
export {
  CUSTOM_WEAPON_RARITIES,
  WEAPON_SLOTS,
  customWeaponNeed,
  weaponFamilyOptions
};
