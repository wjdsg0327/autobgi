// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的展示和计算规则，来源与许可见上级 LICENSE。
import { collection as data } from "./gameData.js";
const table = data;
// 全量图鉴与套装共用同一份摆设资料，并统一使用数字编号。
const FURNISHINGS = new Map(Object.entries(table.furnishings).map(([id, info]) => [Number(id), info]));
const FURNISHING_SETS = table.furnishingSets;
const COMPANION_PRIMOGEMS = table.companionPrimogems;
const COMPANION_TOTAL = FURNISHING_SETS.reduce((sum, s) => sum + s.companions.length, 0);
function furnishingInfo(id) {
  return FURNISHINGS.get(id);
}
// 部分摆设虽有配方却没有真实图纸，只能购买或通过其他途径获得。
function hasBlueprint(info) {
  return info.recipe !== undefined && !info.untaught;
}
function furnishingView(account) {
  const c = account.collections;
  const learnedSets = c?.furnishingSets ?? /* @__PURE__ */ new Set();
  const blueprints = c?.blueprintIds ?? /* @__PURE__ */ new Set();
  const collected = c?.companionRewards ?? /* @__PURE__ */ new Set();
  const owned = new Set(account.characters.map((ch) => ch.key));
  const bag = account.furnishings;
  const rows = FURNISHING_SETS.map((info) => {
    const units = info.units.flatMap(([id = 0, need = 0]) => {
      const unit = furnishingInfo(id);
      if (!unit)
        return [];
      const getting = !hasBlueprint(unit) ? "buy" : blueprints.has(id) ? "craft" : "blueprint";
      if (!bag)
        return [{ id, info: unit, need, getting }];
      const have = bag.get(id) ?? 0;
      return [{ id, info: unit, need, getting, have, short: Math.max(0, need - have) }];
    });
    const lacking = units.filter((u) => (u.short ?? u.need) > 0);
    const companions = info.companions.map(({ character, event }) => ({
      character,
      event,
      status: collected.has(event) ? "claimed" : owned.has(character) ? "claimable" : "notOwned"
    }));
    return {
      info,
      learned: learnedSets.has(info.id),
      units,
      short: bag && {
        kinds: lacking.length,
        pieces: lacking.reduce((sum, u) => sum + (u.short ?? 0), 0),
        buy: lacking.filter((u) => u.getting === "buy").length,
        blueprint: lacking.filter((u) => u.getting === "blueprint").length
      },
      companions,
      claimable: companions.filter((x) => x.status === "claimable").length,
      materials: makingCost(lacking, account.materials),
      coins: realmCost(lacking, learnedSets.has(info.id) ? [] : [info])
    };
  });
  return {
    rows,
    learned: rows.filter((r) => r.learned).length,
    whole: bag && rows.filter((r) => r.short?.kinds === 0).length,
    craftable: bag && rows.filter((r) => r.short && r.short.kinds > 0 && lackingCraftable(r)).length,
    claimed: rows.reduce(
      (sum, r) => sum + r.companions.filter((x) => x.status === "claimed").length,
      0
    ),
    claimable: rows.reduce((sum, r) => sum + r.claimable, 0),
    bag: bag !== void 0,
    ...account.tasks?.realm ? { coins: account.tasks.realm.value } : {}
  };
}
function realmCost(units, sets) {
  let cost = 0;
  let other = 0;
  for (const set of sets) {
    if (set.price === void 0)
      other += 1;
    else
      cost += set.price;
  }
  for (const unit of units) {
    const price = unit.getting === "blueprint" ? unit.info.blueprintPrice : unit.info.price;
    if (unit.getting === "craft")
      continue;
    if (price === void 0)
      other += 1;
    else
      cost += unit.getting === "buy" ? price * (unit.short ?? unit.need) : price;
  }
  return { cost, other };
}
function lackingCraftable(row) {
  return row.short?.buy === 0 && row.short.blueprint === 0;
}
function makingCost(units, bag) {
  const need = /* @__PURE__ */ new Map();
  for (const unit of units) {
    if (unit.getting !== "craft" || !unit.info.recipe)
      continue;
    const pieces = unit.short ?? unit.need;
    for (const [key, count] of Object.entries(unit.info.recipe)) {
      need.set(key, (need.get(key) ?? 0) + count * pieces);
    }
  }
  return [...need].map(([key, count]) => ({ key, need: count, have: bag.get(key) ?? 0 }));
}
function claimNeed(view, materials) {
  const need = /* @__PURE__ */ new Map();
  for (const row of view.rows) {
    if (row.claimable === 0)
      continue;
    for (const unit of row.units) {
      const held = need.get(unit.id);
      const most = Math.max(held?.need ?? 0, unit.need);
      need.set(unit.id, {
        ...unit,
        need: most,
        ...unit.have === void 0 ? {} : { short: Math.max(0, most - unit.have) },
        sets: [...held?.sets ?? [], row.info.name]
      });
    }
  }
  const items = [...need.values()].sort((a, b) => (b.short ?? 0) - (a.short ?? 0) || a.id - b.id);
  const sets = view.rows.filter((r) => r.claimable > 0 && !r.learned).map((r) => r.info);
  return {
    items,
    coins: realmCost(
      items.filter((u) => (u.short ?? u.need) > 0),
      sets
    ),
    lacking: view.bag ? items.filter((u) => (u.short ?? 0) > 0).length : void 0,
    materials: makingCost(
      items.filter((u) => (u.short ?? u.need) > 0),
      materials
    ).sort((a, b) => b.need - b.have - (a.need - a.have))
  };
}
function byCharacter(rows) {
  const characters = /* @__PURE__ */ new Map();
  for (const set of rows) {
    for (const companion of set.companions) {
      if (companion.status !== "claimable")
        continue;
      characters.set(companion.character, [...characters.get(companion.character) ?? [], set]);
    }
  }
  return [...characters].map(([character, sets]) => ({ character, sets })).sort((a, b) => b.sets.length - a.sets.length);
}
export {
  COMPANION_PRIMOGEMS,
  COMPANION_TOTAL,
  FURNISHING_SETS,
  FURNISHINGS,
  byCharacter,
  claimNeed,
  furnishingInfo,
  furnishingView,
  hasBlueprint
};
