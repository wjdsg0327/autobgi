// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：换算天赋、主属性与角色元素。许可见 ../../upstream/LICENSE。
import { isElement } from "../../upstream/domain/elements.js";
import { builds as data } from "./tables.js";
const TALENT_KEYS = ["auto", "skill", "burst"];
const table = data;
const LEVEL_CAPS = [20, 40, 50, 60, 70, 80, 90];
function levelCap(ascension, level = 0) {
  if (level > 95)
    return 100;
  if (level > 90)
    return 95;
  return LEVEL_CAPS[Math.min(Math.max(ascension, 0), LEVEL_CAPS.length - 1)] ?? 90;
}
function talentBoosts(key) {
  const boosts = table.talentBoosts[key] ?? [];
  return TALENT_KEYS.filter((talent) => boosts.includes(talent)).sort(
    (a, b) => boosts.indexOf(a) - boosts.indexOf(b)
  );
}
function talentLevels(character) {
  const [third, fifth] = talentBoosts(character.key);
  const boosted = (talent) => third === talent && character.constellation >= 3 || fifth === talent && character.constellation >= 5;
  const level = (talent) => {
    const base = character.talent[talent];
    const up = boosted(talent);
    return { base, total: up ? base + 3 : base, boosted: up };
  };
  return { auto: level("auto"), skill: level("skill"), burst: level("burst") };
}
function mainStatValue(rarity, key, level) {
  return table.mainStats[String(rarity)]?.[key]?.[level];
}
function formatStat(key, value) {
  return key.endsWith("_") ? `${value.toFixed(1)}%` : Math.round(value).toLocaleString("en-US");
}
function elementOf(characterKey) {
  const element = Object.hasOwn(table.elements, characterKey) ? table.elements[characterKey] : void 0;
  return isElement(element) ? element : void 0;
}
function wielderKey(characterKey) {
  return characterKey.startsWith("Traveler") ? "Traveler" : characterKey;
}
export {
  elementOf,
  formatStat,
  levelCap,
  mainStatValue,
  talentBoosts,
  talentLevels,
  wielderKey
};
