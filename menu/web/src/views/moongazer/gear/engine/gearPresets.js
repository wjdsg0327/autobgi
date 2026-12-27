// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：校验在线预设与更新时间。许可见 ../../upstream/LICENSE。
import { WEIGHTED } from "./artifactMark.js";
import { builds as data } from "./tables.js";
import { names } from "./tables.js";
import {
  BUNDLED_PRESETS,
  MAIN_OPTIONS,
  PRESET_TAGS
} from "./gear.js";
const isRecord = (value) => typeof value === "object" && value !== null && !Array.isArray(value);
const isNumber = (value) => typeof value === "number" && Number.isFinite(value);
function mainsOf(mains, slot) {
  const asked = mains[slot];
  if (!Array.isArray(asked))
    return void 0;
  const known = asked.filter((stat) => MAIN_OPTIONS[slot].includes(stat));
  return known.length === 0 && asked.length > 0 ? void 0 : known;
}
const isSet = (key) => typeof key === "string" && Object.hasOwn(names.artifactSets, key);
function wearOf(sets, pieces) {
  if (!Array.isArray(sets) || sets.length < 2 || new Set(sets).size < sets.length)
    return void 0;
  return sets.every(isSet) && (pieces === 2 || pieces === 4) ? { sets, pieces } : void 0;
}
function presetOf(item) {
  if (!isRecord(item) || !isRecord(item.mains) || !isRecord(item.weights))
    return [];
  const { id, set, sets, pieces, entry, erFloor, erFloorAt, role } = item;
  if (typeof id !== "string" || typeof set !== "string")
    return [];
  const many = sets !== void 0 || pieces !== void 0;
  const wear = many ? wearOf(sets, pieces) : {};
  if (!wear || !(many || isSet(set)))
    return [];
  const sands = mainsOf(item.mains, "sands");
  const goblet = mainsOf(item.mains, "goblet");
  const circlet = mainsOf(item.mains, "circlet");
  if (!sands || !goblet || !circlet)
    return [];
  const weights = {};
  for (const stat of WEIGHTED) {
    const weight = item.weights[stat];
    if (isNumber(weight))
      weights[stat] = weight;
  }
  const steps = (Array.isArray(erFloorAt) ? erFloorAt : []).flatMap(
    (step) => isRecord(step) && isNumber(step.constellation) ? [
      {
        constellation: step.constellation,
        ...isNumber(step.erFloor) && { erFloor: step.erFloor }
      }
    ] : []
  );
  const tags = (Array.isArray(item.tags) ? item.tags : []).filter((tag) => PRESET_TAGS.includes(tag));
  return [
    {
      id,
      set,
      ...wear,
      ...tags.length > 0 && { tags },
      mains: { sands, goblet, circlet },
      // 找不到对应伤害条目时回退该角色的默认条目。
      ...typeof entry === "string" && { entry },
      ...isNumber(erFloor) && { erFloor },
      ...steps.length > 0 && { erFloorAt: steps },
      weights,
      ...typeof role === "string" && { role }
    }
  ];
}
function presetsFrom(index) {
  const { version, updatedAt, presets } = index;
  if (version === BUNDLED_PRESETS.version)
    return BUNDLED_PRESETS;
  if (!(Date.parse(updatedAt) > Date.parse(BUNDLED_PRESETS.updatedAt)))
    return BUNDLED_PRESETS;
  const byCharacter = Object.entries(presets).flatMap(([key, list]) => {
    if (!Object.hasOwn(data.characterStats, key) || !Array.isArray(list))
      return [];
    const known = list.flatMap(presetOf);
    return known.length > 0 ? [[key, known]] : [];
  });
  if (byCharacter.length === 0)
    return BUNDLED_PRESETS;
  return { version, updatedAt, byCharacter: Object.fromEntries(byCharacter) };
}
export {
  presetsFrom
};
