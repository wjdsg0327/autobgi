// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { builds as data } from "./gameData.js";
import { mainStatValue } from "./builds.js";
const table = data;
export const BASE_STATS = [
    "hp",
    "atk",
    "def"
];
export const OTHER_STATS = [
    "eleMas",
    "critRate_",
    "critDMG_",
    "enerRech_",
    "heal_",
    "pyro_dmg_",
    "hydro_dmg_",
    "anemo_dmg_",
    "electro_dmg_",
    "dendro_dmg_",
    "cryo_dmg_",
    "geo_dmg_",
    "physical_dmg_"
];
const STARTING = {
    eleMas: 0,
    critRate_: 5,
    critDMG_: 50,
    enerRech_: 100,
    heal_: 0,
    pyro_dmg_: 0,
    hydro_dmg_: 0,
    anemo_dmg_: 0,
    electro_dmg_: 0,
    dendro_dmg_: 0,
    cryo_dmg_: 0,
    geo_dmg_: 0,
    physical_dmg_: 0
};
function clamp(value, low, high) {
    return Math.min(Math.max(value, low), high);
}
function grown(grow, curves, level, ascension) {
    const curve = curves[String(grow.curve)] ?? [];
    const phases = grow.ascension ?? [];
    const factor = curve[clamp(level, 1, curve.length) - 1] ?? 0;
    return grow.base * factor + (phases[clamp(ascension, 0, phases.length - 1)] ?? 0);
}
export function weaponStats(weapon) {
    const entry = Object.hasOwn(table.weaponStats, weapon.key) ? table.weaponStats[weapon.key] : undefined;
    if (!entry) return undefined;
    const { level, ascension } = weapon;
    const sub = entry.sub;
    return {
        atk: grown(entry.atk, table.weaponCurves, level, ascension),
        sub: sub && {
            key: sub.key,
            value: grown(sub, table.weaponCurves, level, ascension)
        }
    };
}
export function characterStats(character, weapon, artifacts) {
    const own = Object.hasOwn(table.characterStats, character.key) ? table.characterStats[character.key] : undefined;
    if (!own) return undefined;
    const sums = new Map();
    const add = (key, value)=>sums.set(key, (sums.get(key) ?? 0) + value);
    const sum = (key)=>sums.get(key) ?? 0;
    const { level, ascension } = character;
    const phases = own.stat.ascension;
    add(own.stat.key, phases[clamp(ascension, 0, phases.length - 1)] ?? 0);
    const gear = weapon && weaponStats(weapon);
    if (gear?.sub) add(gear.sub.key, gear.sub.value);
    const pieces = new Map();
    for (const artifact of artifacts){
        const { mainStatKey, rarity } = artifact;
        add(mainStatKey, mainStatValue(rarity, mainStatKey, artifact.level) ?? 0);
        for (const substat of artifact.substats)add(substat.key, substat.value);
        pieces.set(artifact.setKey, (pieces.get(artifact.setKey) ?? 0) + 1);
    }
    for (const [setKey, count] of pieces){
        const bonus = Object.hasOwn(table.setBonuses, setKey) ? table.setBonuses[setKey] : undefined;
        if (count >= 2) for (const [key, value] of Object.entries(bonus ?? {}))add(key, value);
    }
    const split = (key, base)=>({
            base,
            total: base * (1 + sum(`${key}_`) / 100) + sum(key)
        });
    const curves = table.characterCurves;
    const other = {
        ...STARTING
    };
    for (const key of OTHER_STATS)other[key] += sum(key);
    return {
        hp: split("hp", grown(own.hp, curves, level, ascension)),
        atk: split("atk", grown(own.atk, curves, level, ascension) + (gear?.atk ?? 0)),
        def: split("def", grown(own.def, curves, level, ascension)),
        ...other
    };
}
