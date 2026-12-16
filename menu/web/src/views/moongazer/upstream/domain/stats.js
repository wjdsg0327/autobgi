// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { builds as data } from "./gameData.js";
import { mainStatValue } from "./builds.js";
import { exactSubstats } from "./rolls.js";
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
/** 向属性 Map 累加一组 GOOD 属性，供武器、固有加成及永久奖励共用。 */
export function addProps(sums, props = {}) {
    for (const [key, value] of Object.entries(props)) {
        sums.set(key, (sums.get(key) ?? 0) + value);
    }
    return sums;
}

/** 面板数值保持未舍入精度，永久基础加成在百分比乘算之前加入。 */
export function characterStats(character, weapon, artifacts, gains = {}) {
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
    // 仅计入上游数据中无战斗条件的武器精炼与角色突破、命座固有加成。
    if (weapon && Object.hasOwn(table.weaponBonuses, weapon.key)) {
        for (const [key, values] of Object.entries(table.weaponBonuses[weapon.key] ?? {})) {
            add(key, values[clamp(weapon.refinement, 1, values.length) - 1] ?? 0);
        }
    }
    const bonuses = Object.hasOwn(table.characterBonuses, character.key)
        ? table.characterBonuses[character.key] : undefined;
    for (const { stats, ascension: phase = 0, constellation = 0 } of bonuses ?? []) {
        if (ascension < phase || character.constellation < constellation) continue;
        addProps(sums, stats);
    }
    addProps(sums, gains.stats);
    const pieces = new Map();
    for (const artifact of artifacts){
        const { mainStatKey, rarity } = artifact;
        add(mainStatKey, mainStatValue(rarity, mainStatKey, artifact.level) ?? 0);
        for (const substat of exactSubstats(artifact))add(substat.key, substat.value);
        pieces.set(artifact.setKey, (pieces.get(artifact.setKey) ?? 0) + 1);
    }
    for (const [setKey, count] of pieces){
        const bonus = Object.hasOwn(table.setBonuses, setKey) ? table.setBonuses[setKey] : undefined;
        if (count >= 2) for (const [key, value] of Object.entries(bonus ?? {}))add(key, value);
    }
    // 任务增加的是白值，因此同样参与生命、攻击、防御百分比加成。
    const split = (key, grownBase)=> {
        const base = grownBase + (gains.base?.[key] ?? 0);
        return { base, total: base * (1 + sum(`${key}_`) / 100) + sum(key) };
    };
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
