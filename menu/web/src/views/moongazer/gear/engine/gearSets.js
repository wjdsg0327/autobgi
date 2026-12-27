// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：按两件套效果分组。许可见 ../../upstream/LICENSE。
const lang = "zh-CN";
import { ELEMENTS } from "../../upstream/domain/elements.js";
import { builds as data } from "./tables.js";
import { names } from "./tables.js";
const bonuses = data.setBonuses;
const named = names.artifactSets;
const byName = new Intl.Collator(lang).compare;
const ELEMENTAL_STATS = ELEMENTS.map((element) => `${element}_dmg_`);
const FIRST = [
  "atk_",
  "eleMas",
  "enerRech_",
  "hp_",
  "def_",
  "heal_",
  "critRate_",
  "physical_dmg_",
  ...ELEMENTAL_STATS
];
function place({ stat }) {
  if (stat === void 0)
    return FIRST.length + 1;
  const at = FIRST.indexOf(stat);
  return at < 0 ? FIRST.length : at;
}
function setGroups(more = []) {
  const nameOf = (key) => (Object.hasOwn(named, key) ? named[key]?.name : void 0) ?? key;
  const keys = [.../* @__PURE__ */ new Set([...Object.keys(named), ...more])].sort(
    (a, b) => byName(nameOf(a), nameOf(b))
  );
  const groups = /* @__PURE__ */ new Map();
  for (const key of keys) {
    const [[stat, value] = [], other] = Object.entries(
      Object.hasOwn(bonuses, key) ? bonuses[key] ?? {} : {}
    );
    const group = other ? {} : { stat, value };
    const id = `${group.stat ?? ""}:${group.value ?? ""}`;
    groups.set(id, { ...group, sets: [...groups.get(id)?.sets ?? [], key] });
  }
  return [...groups.values()].sort((a, b) => place(a) - place(b));
}
const ELEMENTAL = "elemental";
const REST = "rest";
function setKinds(groups) {
  const kinds = /* @__PURE__ */ new Map();
  for (const group of groups) {
    const { stat, value, sets } = group;
    const id = stat === void 0 ? REST : ELEMENTAL_STATS.includes(stat) ? ELEMENTAL : sets.length > 1 ? `${stat}:${value}` : REST;
    kinds.set(id, [...kinds.get(id) ?? [], group]);
  }
  const rest = kinds.get(REST);
  kinds.delete(REST);
  if (rest)
    kinds.set(REST, rest);
  return [...kinds].map(([id, groups2]) => ({ id, groups: groups2 }));
}
export {
  ELEMENTAL,
  REST,
  setGroups,
  setKinds
};
