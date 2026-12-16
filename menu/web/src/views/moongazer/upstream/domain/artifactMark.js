// SPDX-License-Identifier: MIT
// Copyright (c) 2023 Yoimiya
// Changes copyright (c) 2026 Capybara_sea
// Modified from models/artis/ArtisMark.js, models/artis/ArtisMarkCfg.js and
// resources/meta-gs/artifact/extra.js of https://github.com/yoimiya-kokomi/miao-plugin at
// af93a8fe6d1aa1c1b74efa7ee94c6832068d8178. See THIRD_PARTY_NOTICES.md.
// 移植上游 v0.6.8：角色权重、专属规则和公共规则共同决定圣遗物评分。
import { builds as data } from "./gameData.js";
import { characterWeights } from "./artifactMarkCharacters.js";
import { mainStatValue } from "./builds.js";
import { characterData } from "./names.js";
import { characterStats, weaponStats } from "./stats.js";

// 满档副词条及同标度主词条，单位与 GOOD 一致。
const table = data.markRules;
const BASIC = 3.885;
const ROLL = {
    atk: BASIC * 1.5, atkPlus: BASIC * 5, def: BASIC * 1.875, defPlus: BASIC * 6,
    hp: BASIC * 1.5, hpPlus: BASIC * 1.875 * 41, cpct: BASIC, cdmg: BASIC * 2,
    mastery: BASIC * 6, recharge: BASIC / 0.6, dmg: BASIC * 1.5,
    phy: BASIC * 1.875, heal: (BASIC * 1.5) / 1.3,
};
const FLAT = [["hpPlus", "hp"], ["atkPlus", "atk"], ["defPlus", "def"]];
const WEIGHTED = ["hp", "atk", "def", "cpct", "cdmg", "mastery", "recharge", "dmg", "phy", "heal"];
const SUBSTATS = ["atk", "atkPlus", "def", "defPlus", "hp", "hpPlus", "mastery", "recharge", "cpct", "cdmg"];

// 各部位可选主词条；花和羽的固定主词条不能同时作为副词条。
const MAIN_STATS = {
    sands: ["atk", "def", "hp", "mastery", "recharge"],
    goblet: ["atk", "def", "hp", "mastery", "dmg", "phy"],
    circlet: ["atk", "def", "hp", "mastery", "heal", "cpct", "cdmg"],
};
const FIXED_MAIN = { flower: "hpPlus", plume: "atkPlus" };
const DEFAULT_WEIGHTS = { atk: 75, cpct: 100, cdmg: 100, dmg: 100, phy: 100 };
const DEFAULT_BASE = { hp: 14000, atk: 230, def: 700 };
const PIECE_BEST = 66;
const PIECE_CAP = 70;
const GRADES = [["D", 7], ["C", 14], ["B", 21], ["A", 28], ["S", 35], ["SS", 42], ["SSS", 49], ["ACE", 56]];

// 公共武器加权按精炼 1～5 线性插值，西风单独保证暴击权重为 100。
const WEAPON_BOOSTS = {
    PrimordialJadeCutter: { stat: "hp", low: 15, high: 30 },
    HuntersPath: { stat: "mastery", low: 10, high: 20 },
    EngulfingLightning: { stat: "recharge", low: 10, high: 20 },
    StaffOfHoma: { stat: "hp", low: 10, high: 18 },
};
const FAVONIUS = /^Favonius(Sword|Greatsword|Lance|Warbow|Codex)$/;
const EMBLEM = "EmblemOfSeveredFate";

/** 返回最终权重 weights、触发原因 applied 和是否使用通用模板 generic。 */
export function markRules(character, weapon, artifacts) {
    const rule = Object.hasOwn(table, character.key) ? table[character.key] : undefined;
    const own = rule?.weights ?? DEFAULT_WEIGHTS;
    const generic = !rule?.weights;
    const stats = characterStats(character, weapon, artifacts);
    const counts = new Map();
    for (const { setKey } of artifacts) counts.set(setKey, (counts.get(setKey) ?? 0) + 1);
    const fours = new Set([...counts].filter(([, count]) => count >= 4).map(([key]) => key));
    const change = stats ? characterWeights(character.key, own, {
        constellation: character.constellation, stats, weapon: weapon?.key,
        weaponStat: weapon && weaponStats(weapon)?.sub?.key, fours,
        mains: Object.fromEntries(artifacts.map(a => [a.slotKey, a.mainStatKey])),
    }) : { weights: own, causes: [] };
    if (change.fixed) return { weights: change.weights, applied: change.causes, generic };
    const weights = { ...change.weights };
    const applied = [...change.causes];
    const refinement = weapon?.refinement ?? 1;
    const boost = weapon && WEAPON_BOOSTS[weapon.key];
    if (boost && (weights.atk ?? 0) > 0 && (weights[boost.stat] ?? 0) !== 100) {
        const plus = boost.low + ((boost.high - boost.low) * (refinement - 1)) / 4;
        weights[boost.stat] = Math.min(Math.round((weights[boost.stat] ?? 0) + plus), 100);
        applied.push({ weapon: weapon.key });
    }
    const top = Math.max(weights.atk ?? 0, weights.hp ?? 0, weights.def ?? 0, weights.mastery ?? 0);
    if (fours.has(EMBLEM) && (weights.recharge ?? 0) < top) {
        weights.recharge = Math.min(Math.round((weights.recharge ?? 0) + 75), top);
        applied.push({ set: EMBLEM });
    }
    if (weapon && FAVONIUS.test(weapon.key) && (weights.cpct ?? 0) < 100) {
        weights.cpct = 100;
        applied.push({ weapon: weapon.key });
    }
    return { weights, applied, generic };
}

/** 返回各部位评分与总评分；奇偶人偶没有评分。总评级始终按五件平均分计算。 */
export function artifactMarks(character, weapon, artifacts) {
    const { key: characterKey } = character;
    if (characterKey.startsWith("Manekin")) return undefined;
    const rules = markRules(character, weapon, artifacts);
    const base = (Object.hasOwn(table, characterKey) ? table[characterKey]?.base : undefined) ?? DEFAULT_BASE;
    const element = characterData(characterKey).element;
    const valued = new Map();
    for (const stat of WEIGHTED) {
        const weight = rules.weights[stat];
        if (weight) valued.set(stat, { points: weight / ROLL[stat], weight });
    }
    // 固定值折算为基础属性的百分比，攻击额外使用 520 点武器白值参考。
    for (const [flat, of] of FLAT) {
        const weight = rules.weights[of];
        if (!weight) continue;
        const baseStat = base[of] + (of === "atk" ? 520 : 0);
        valued.set(flat, {
            points: (weight / ROLL[of] / baseStat) * 100,
            weight: ((weight * ROLL[flat]) / ROLL[of] / baseStat) * 100,
        });
    }
    const weightOf = stat => (stat && valued.get(stat)?.weight) || 0;
    const pieces = artifacts.map(artifact =>
        pieceMark(artifact, stat => goodToStat(stat, element, characterKey), valued, weightOf));
    const total = pieces.reduce((sum, piece) => sum + piece.score, 0);
    return { rules, pieces, total, grade: gradeOf(total / 5) };
}

// 主词条适配度修正原始得分，按最佳圣遗物归一到 66，单件最多 70 分。
function pieceMark(artifact, statOf, valued, weightOf) {
    const { slotKey, mainStatKey } = artifact;
    const main = statOf(mainStatKey);
    const options = MAIN_STATS[slotKey];
    let points = 0;
    let fit = 1;
    let mainFits = true;
    let best = bestPiece(slotKey, valued, weightOf);
    if (options) {
        const top = Math.max(0, ...options.map(weightOf));
        mainFits = weightOf(main) * 3 >= top * 2;
        if (main !== "recharge" && top > 0) {
            fit = Math.max(0, Math.min(1, weightOf(main) / top));
            if ((main === "atk" || main === "hp" || main === "def") && weightOf(main) >= 75) fit = 1;
        }
        const value = mainStatValue(artifact.rarity, mainStatKey, artifact.level) ?? 0;
        points += ((main && valued.get(main)?.points) || 0) * (value / 4);
        best = Math.max(best, mainBest(main, valued, weightOf));
    }
    // 评分沿用导出副词条值，与上游一致；属性面板才使用强化记录恢复精度。
    const substats = artifact.substats.map(({ key, value }) => {
        const stat = statOf(key);
        const subPoints = ((stat && valued.get(stat)?.points) || 0) * value;
        points += subPoints;
        return { key, weight: weightOf(stat), points: subPoints,
            rolls: stat ? value / ROLL[stat] / 0.85 : 0, effective: subPoints / 85 };
    });
    const score = best > 0 ? Math.min(((points * (1 + fit)) / 2 / best) * PIECE_BEST, PIECE_CAP) : 0;
    return { slotKey, score, grade: gradeOf(score), substats, mainFits };
}

// 同权主词条优先选候选表最后一个，匹配喵喵评分的顺序。
function bestPiece(slotKey, valued, weightOf) {
    const options = MAIN_STATS[slotKey];
    if (!options) return bestSubstats(valued, FIXED_MAIN[slotKey]);
    const main = [...options].reverse().filter(stat => valued.has(stat))
        .sort((a, b) => weightOf(b) - weightOf(a))[0];
    return (main ? weightOf(main) * 2 : 0) + bestSubstats(valued, main ?? options[0]);
}

// 当前主词条可能释放更好的副词条，因此也计算对应的理论上限。
function mainBest(main, valued, weightOf) {
    return weightOf(main) * 2 + bestSubstats(valued, main);
}

// 取除主词条外最优的四条副词条，第一条获得全部五次强化，共六档。
function bestSubstats(valued, main) {
    return SUBSTATS.filter(stat => stat !== main && valued.has(stat))
        .map(stat => valued.get(stat)?.weight ?? 0).sort((a, b) => b - a).slice(0, 4)
        .reduce((sum, weight, index) => sum + weight * (index === 0 ? 6 : 1), 0);
}

// GOOD 属性与喵喵权重属性的对应关系。
const GOOD_STATS = {
    hp_: "hp", hp: "hpPlus", atk_: "atk", atk: "atkPlus", def_: "def", def: "defPlus",
    critRate_: "cpct", critDMG_: "cdmg", eleMas: "mastery", enerRech_: "recharge",
    physical_dmg_: "phy", heal_: "heal",
};
function goodToStat(key, element, characterKey) {
    if (element && key === `${element}_dmg_`) return "dmg";
    if (characterKey === "Varka" && key.endsWith("_dmg_") && key !== "physical_dmg_") return "dmg";
    return GOOD_STATS[key];
}

/** 按严格小于阈值评级，达到 56 分即为 MAX。 */
export function gradeOf(score) {
    return GRADES.find(([, below]) => score < below)?.[0] ?? "MAX";
}

/** 转回 GOOD 属性键并按权重从高到低排列，供界面展示有效词条。 */
export function weightedStats(rules, characterKey) {
    const element = characterData(characterKey).element;
    return WEIGHTED.flatMap(stat => {
        const weight = rules.weights[stat];
        const key = stat === "dmg" ? element && `${element}_dmg_` : STAT_KEYS[stat];
        return weight && key ? [{ key, weight }] : [];
    }).sort((a, b) => b.weight - a.weight);
}
const STAT_KEYS = Object.fromEntries(Object.entries(GOOD_STATS).map(([key, stat]) => [stat, key]));
