// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：计算角色适配分与评级。许可见 ../../upstream/LICENSE。
import { builds as data } from "./tables.js";
import { characterWeights } from "./artifactMarkCharacters.js";
import { elementOf, mainStatValue } from "./builds.js";
import { characterStats, weaponStats } from "./stats.js";
const table = data.markRules;
const BASIC = 3.885;
const ROLL = {
  atk: BASIC * 1.5,
  atkPlus: BASIC * 5,
  def: BASIC * 1.875,
  defPlus: BASIC * 6,
  hp: BASIC * 1.5,
  hpPlus: BASIC * 1.875 * 41,
  cpct: BASIC,
  cdmg: BASIC * 2,
  mastery: BASIC * 6,
  recharge: BASIC / 0.6,
  dmg: BASIC * 1.5,
  phy: BASIC * 1.875,
  heal: BASIC * 1.5 / 1.3
};
const FLAT = [
  ["hpPlus", "hp"],
  ["atkPlus", "atk"],
  ["defPlus", "def"]
];
const WEIGHTED = [
  "hp",
  "atk",
  "def",
  "cpct",
  "cdmg",
  "mastery",
  "recharge",
  "dmg",
  "phy",
  "heal"
];
const SUBSTATS = [
  "atk",
  "atkPlus",
  "def",
  "defPlus",
  "hp",
  "hpPlus",
  "mastery",
  "recharge",
  "cpct",
  "cdmg"
];
const MAIN_STATS = {
  sands: ["atk", "def", "hp", "mastery", "recharge"],
  goblet: ["atk", "def", "hp", "mastery", "dmg", "phy"],
  circlet: ["atk", "def", "hp", "mastery", "heal", "cpct", "cdmg"]
};
const FIXED_MAIN = { flower: "hpPlus", plume: "atkPlus" };
const DEFAULT_WEIGHTS = {
  atk: 75,
  cpct: 100,
  cdmg: 100,
  dmg: 100,
  phy: 100
};
const DEFAULT_BASE = { hp: 14e3, atk: 230, def: 700 };
const PIECE_BEST = 66;
const PIECE_CAP = 70;
const GRADES = [
  ["D", 7],
  ["C", 14],
  ["B", 21],
  ["A", 28],
  ["S", 35],
  ["SS", 42],
  ["SSS", 49],
  ["ACE", 56]
];
const WEAPON_BOOSTS = {
  PrimordialJadeCutter: { stat: "hp", low: 15, high: 30 },
  HuntersPath: { stat: "mastery", low: 10, high: 20 },
  EngulfingLightning: { stat: "recharge", low: 10, high: 20 },
  StaffOfHoma: { stat: "hp", low: 10, high: 18 }
};
const FAVONIUS = /^Favonius(Sword|Greatsword|Lance|Warbow|Codex)$/;
const EMBLEM = "EmblemOfSeveredFate";
function markRules(character, weapon, artifacts, custom) {
  if (custom)
    return { weights: custom, applied: [], generic: false, custom: true };
  const rule = Object.hasOwn(table, character.key) ? table[character.key] : void 0;
  const own = rule?.weights ?? DEFAULT_WEIGHTS;
  const generic = !rule?.weights;
  const stats = characterStats(character, weapon, artifacts);
  const counts = /* @__PURE__ */ new Map();
  for (const { setKey } of artifacts)
    counts.set(setKey, (counts.get(setKey) ?? 0) + 1);
  const fours = new Set([...counts].filter(([, count]) => count >= 4).map(([key]) => key));
  const change = stats ? characterWeights(character.key, own, {
    constellation: character.constellation,
    stats,
    weapon: weapon?.key,
    weaponStat: weapon && weaponStats(weapon)?.sub?.key,
    fours,
    mains: Object.fromEntries(artifacts.map((a) => [a.slotKey, a.mainStatKey]))
  }) : { weights: own, causes: [] };
  if (change.fixed)
    return { weights: change.weights, applied: change.causes, generic };
  const weights = { ...change.weights };
  const applied = [...change.causes];
  const refinement = weapon?.refinement ?? 1;
  const boost = weapon && WEAPON_BOOSTS[weapon.key];
  if (boost && (weights.atk ?? 0) > 0 && (weights[boost.stat] ?? 0) !== 100) {
    const plus = boost.low + (boost.high - boost.low) * (refinement - 1) / 4;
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
function artifactMarks(character, weapon, artifacts, custom) {
  const scorer = pieceScorer(character, weapon, artifacts, custom);
  if (!scorer)
    return void 0;
  const pieces = artifacts.map(scorer.mark);
  const total = pieces.reduce((sum, piece) => sum + piece.score, 0);
  return { rules: scorer.rules, pieces, total, grade: gradeOf(total / 5) };
}
function pieceScorer(character, weapon, artifacts, custom) {
  const { key: characterKey } = character;
  if (characterKey.startsWith("Manekin"))
    return void 0;
  const rules = markRules(character, weapon, artifacts, custom);
  const base = (Object.hasOwn(table, characterKey) ? table[characterKey]?.base : void 0) ?? DEFAULT_BASE;
  const element = elementOf(characterKey);
  const valued = /* @__PURE__ */ new Map();
  for (const stat of WEIGHTED) {
    const weight = rules.weights[stat];
    if (weight)
      valued.set(stat, { points: weight / ROLL[stat], weight });
  }
  for (const [flat, of] of FLAT) {
    const weight = rules.weights[of];
    if (!weight)
      continue;
    const baseStat = base[of] + (of === "atk" ? 520 : 0);
    valued.set(flat, {
      points: weight / ROLL[of] / baseStat * 100,
      weight: weight * ROLL[flat] / ROLL[of] / baseStat * 100
    });
  }
  const weightOf = (stat) => stat && valued.get(stat)?.weight || 0;
  const statOf = (key) => goodToStat(key, element, characterKey);
  const scales = /* @__PURE__ */ new Map();
  const scaleOf = (slotKey, main) => {
    const ofSlot = scales.get(slotKey) ?? /* @__PURE__ */ new Map();
    scales.set(slotKey, ofSlot);
    const scale = ofSlot.get(main) ?? slotScale(slotKey, main, valued, weightOf);
    ofSlot.set(main, scale);
    return scale;
  };
  const pointsOf = (stat) => stat && valued.get(stat)?.points || 0;
  return {
    rules,
    mark: (artifact) => pieceMark(artifact, statOf, pointsOf, scaleOf),
    score: (artifact) => {
      const main = statOf(artifact.mainStatKey);
      let points = mainPoints(artifact, pointsOf(main));
      for (const { key, value } of artifact.substats)
        points += pointsOf(statOf(key)) * value;
      return scoreOf(points, scaleOf(artifact.slotKey, main));
    },
    perUnit: (slotKey, mainStatKey, substatKey) => {
      const { fit, best } = scaleOf(slotKey, statOf(mainStatKey));
      const points = pointsOf(statOf(substatKey));
      return best > 0 ? points * (1 + fit) / 2 / best * PIECE_BEST : 0;
    },
    points: (key) => pointsOf(statOf(key))
  };
}
function mainPoints({ slotKey, rarity, mainStatKey, level }, points) {
  if (!MAIN_STATS[slotKey])
    return 0;
  return points * ((mainStatValue(rarity, mainStatKey, level) ?? 0) / 4);
}
function scoreOf(points, { fit, best }) {
  return best > 0 ? Math.min(points * (1 + fit) / 2 / best * PIECE_BEST, PIECE_CAP) : 0;
}
function pieceMark(artifact, statOf, pointsOf, scaleOf) {
  const { slotKey, mainStatKey } = artifact;
  const main = statOf(mainStatKey);
  const scale = scaleOf(slotKey, main);
  const { mainFits, weightOf } = scale;
  let points = mainPoints(artifact, pointsOf(main));
  const substats = artifact.substats.map(({ key, value }) => {
    const stat = statOf(key);
    const subPoints = pointsOf(stat) * value;
    points += subPoints;
    return {
      key,
      weight: weightOf(stat),
      points: subPoints,
      rolls: stat ? value / ROLL[stat] / 0.85 : 0,
      effective: subPoints / 85
    };
  });
  const score = scoreOf(points, scale);
  return { slotKey, score, grade: gradeOf(score), substats, mainFits };
}
function slotScale(slotKey, main, valued, weightOf) {
  const options = MAIN_STATS[slotKey];
  let fit = 1;
  let mainFits = true;
  let best = bestPiece(slotKey, valued, weightOf);
  if (options) {
    const top = Math.max(0, ...options.map(weightOf));
    mainFits = weightOf(main) * 3 >= top * 2;
    if (main !== "recharge" && top > 0) {
      fit = Math.max(0, Math.min(1, weightOf(main) / top));
      if ((main === "atk" || main === "hp" || main === "def") && weightOf(main) >= 75)
        fit = 1;
    }
    best = Math.max(best, mainBest(main, valued, weightOf));
  }
  return { fit, best, mainFits, weightOf };
}
function bestPiece(slotKey, valued, weightOf) {
  const options = MAIN_STATS[slotKey];
  if (!options)
    return bestSubstats(valued, FIXED_MAIN[slotKey]);
  const main = [...options].reverse().filter((stat) => valued.has(stat)).sort((a, b) => weightOf(b) - weightOf(a))[0];
  return (main ? weightOf(main) * 2 : 0) + bestSubstats(valued, main ?? options[0]);
}
function mainBest(main, valued, weightOf) {
  return weightOf(main) * 2 + bestSubstats(valued, main);
}
function bestSubstats(valued, main) {
  return SUBSTATS.filter((stat) => stat !== main && valued.has(stat)).map((stat) => valued.get(stat)?.weight ?? 0).sort((a, b) => b - a).slice(0, 4).reduce((sum, weight, index) => sum + weight * (index === 0 ? 6 : 1), 0);
}
const GOOD_STATS = {
  hp_: "hp",
  hp: "hpPlus",
  atk_: "atk",
  atk: "atkPlus",
  def_: "def",
  def: "defPlus",
  critRate_: "cpct",
  critDMG_: "cdmg",
  eleMas: "mastery",
  enerRech_: "recharge",
  physical_dmg_: "phy",
  heal_: "heal"
};
function goodToStat(key, element, characterKey) {
  if (element && key === `${element}_dmg_`)
    return "dmg";
  if (characterKey === "Varka" && key.endsWith("_dmg_") && key !== "physical_dmg_")
    return "dmg";
  return GOOD_STATS[key];
}
function gradeOf(score) {
  return GRADES.find(([, below]) => score < below)?.[0] ?? "MAX";
}
const GRADE_NAMES = ["MAX", ...GRADES.map(([grade]) => grade).reverse()];
const gradeFloor = (grade) => [0, ...GRADES.map(([, below]) => below)].reverse()[GRADE_NAMES.indexOf(grade)] ?? 0;
function weightKey(stat, characterKey) {
  return stat === "dmg" ? elementDmg(characterKey) : STAT_KEYS[stat];
}
function elementDmg(characterKey) {
  const element = elementOf(characterKey);
  return element && `${element}_dmg_`;
}
function weightedStats(rules, characterKey) {
  return WEIGHTED.flatMap((stat) => {
    const weight = rules.weights[stat];
    const key = weightKey(stat, characterKey);
    return weight && key ? [{ key, weight }] : [];
  }).sort((a, b) => b.weight - a.weight);
}
const STAT_KEYS = Object.fromEntries(
  Object.entries(GOOD_STATS).map(([key, stat]) => [stat, key])
);
export {
  GRADE_NAMES,
  PIECE_CAP,
  WEIGHTED,
  artifactMarks,
  gradeFloor,
  gradeOf,
  markRules,
  pieceScorer,
  weightKey,
  weightedStats
};
