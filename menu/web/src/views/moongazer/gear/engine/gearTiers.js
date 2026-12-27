// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：操作五档角色优先级。许可见 ../../upstream/LICENSE。
import { elementOf } from "./builds.js";
import { ELEMENTS } from "../../upstream/domain/elements.js";
import { TIER_COUNT } from "./gear.js";
const COLUMNS = [...ELEMENTS, null];
function columnOf(characterKey) {
  return elementOf(characterKey) ?? null;
}
function tierOf(tiers, characterKey) {
  return tiers.findIndex((tier) => tier.includes(characterKey));
}
function byColumn(tier) {
  return COLUMNS.flatMap((column) => tier.filter((key) => columnOf(key) === column));
}
function pickOrder(tiers) {
  return tiers.flatMap(byColumn);
}
function placeInTier(tiers, characterKey, tier, before) {
  return Array.from({ length: TIER_COUNT }, (_, index) => {
    const rest = (tiers[index] ?? []).filter((key) => key !== characterKey);
    if (index !== tier)
      return rest;
    const at = before === void 0 ? -1 : rest.indexOf(before);
    return at < 0 ? [...rest, characterKey] : rest.toSpliced(at, 0, characterKey);
  });
}
function cellOf(tiers, tier, characterKey) {
  const column = columnOf(characterKey);
  return (tiers[tier] ?? []).filter((key) => columnOf(key) === column);
}
function dropInTier(tiers, characterKey, tier, over) {
  const cell = cellOf(tiers, tier, characterKey);
  const at = over === null ? -1 : cell.indexOf(over);
  if (at < 0)
    return placeInTier(tiers, characterKey, tier);
  const from = cell.indexOf(characterKey);
  return placeInTier(tiers, characterKey, tier, from >= 0 && from < at ? cell[at + 1] : cell[at]);
}
function stepInTier(tiers, characterKey, step, shown = () => true) {
  const tier = tierOf(tiers, characterKey);
  const cell = cellOf(tiers, tier, characterKey).filter(shown);
  const at = cell.indexOf(characterKey);
  const other = cell[at + step];
  if (other === void 0)
    return tiers.map((each) => [...each]);
  return placeInTier(tiers, characterKey, tier, step < 0 ? other : cell[at + 2]);
}
export {
  COLUMNS,
  columnOf,
  dropInTier,
  pickOrder,
  placeInTier,
  stepInTier,
  tierOf
};
