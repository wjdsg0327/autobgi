// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { builds as data, names } from "./gameData.js";
import { text } from "../i18n.js";
const TALENT_KEYS = [
    "auto",
    "skill",
    "burst"
];
const table = data;
const LEVEL_CAPS = [
    20,
    40,
    50,
    60,
    70,
    80,
    90
];
export function levelCap(ascension) {
    return LEVEL_CAPS[Math.min(Math.max(ascension, 0), LEVEL_CAPS.length - 1)] ?? 90;
}
export function talentBoosts(key) {
    const boosts = table.talentBoosts[key] ?? [];
    return TALENT_KEYS.filter((talent)=>boosts.includes(talent)).sort((a, b)=>boosts.indexOf(a) - boosts.indexOf(b));
}
export function talentLevels(character) {
    const [third, fifth] = talentBoosts(character.key);
    const boosted = (talent)=>third === talent && character.constellation >= 3 || fifth === talent && character.constellation >= 5;
    const level = (talent)=>{
        const base = character.talent[talent];
        const up = boosted(talent);
        return {
            base,
            total: up ? base + 3 : base,
            boosted: up
        };
    };
    return {
        auto: level("auto"),
        skill: level("skill"),
        burst: level("burst")
    };
}
export function mainStatValue(rarity, key, level) {
    return table.mainStats[String(rarity)]?.[key]?.[level];
}
export function statName(key) {
    return text.game.stats[key] ?? key;
}
export function formatStat(key, value) {
    return key.endsWith("_") ? `${value.toFixed(1)}%` : Math.round(value).toLocaleString("en-US");
}
const SLOT_ICONS = {
    flower: 4,
    plume: 2,
    sands: 5,
    goblet: 1,
    circlet: 3
};
const sets = names.artifactSets;
export function artifactIcon(setKey, slot) {
    const id = (Object.hasOwn(sets, setKey) ? sets[setKey]?.icon : undefined)?.match(/^UI_RelicIcon_(\d+)_\d$/)?.[1];
    return id === undefined ? undefined : `UI_RelicIcon_${id}_${SLOT_ICONS[slot]}`;
}
export function wielderKey(characterKey) {
    return characterKey.startsWith("Traveler") ? "Traveler" : characterKey;
}
