// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：推算强化分布、期望与概率。许可见 ../../upstream/LICENSE。
import { PIECE_CAP, pieceScorer } from "./artifactMark.js";
import { wielderKey } from "./builds.js";
import { builds as data } from "./tables.js";
const rolls = data.substatRolls;
const TOP_LEVEL = { 1: 4, 2: 4, 3: 12, 4: 16, 5: 20 };
const DRAW_WEIGHTS = {
  hp: 6,
  atk: 6,
  def: 6,
  hp_: 4,
  atk_: 4,
  def_: 4,
  enerRech_: 4,
  eleMas: 4,
  critRate_: 3,
  critDMG_: 3
};
const DRAWN = Object.keys(DRAW_WEIGHTS);
const STEP = 0.02;
function upgradesLeft({ rarity, level }) {
  return Math.max(0, Math.floor(((TOP_LEVEL[rarity] ?? 0) - level + 3) / 4));
}
const EXP = data.artifactExp;
function expLeft({ rarity, level }) {
  return sum((EXP[rarity] ?? []).slice(level, TOP_LEVEL[rarity]));
}
const plans = /* @__PURE__ */ new WeakMap();
function planOf(artifact) {
  const upgrades = upgradesLeft(artifact);
  if (upgrades === 0)
    return void 0;
  const known = plans.get(artifact);
  if (known)
    return known;
  const { rarity, mainStatKey, substats, unactivatedSubstats } = artifact;
  const shown = [
    ...substats,
    ...unactivatedSubstats.slice(0, Math.min(upgrades, 4 - substats.length))
  ];
  const left = upgrades - (shown.length - substats.length);
  const unknown = Math.max(0, Math.min(left, 4 - shown.length));
  const chances = /* @__PURE__ */ new Map();
  const draw = (chance, taken, added) => {
    if (added.length === unknown) {
      const keys = [...added].sort().join(" ");
      chances.set(keys, (chances.get(keys) ?? 0) + chance);
      return;
    }
    const options = DRAWN.filter((key) => !taken.includes(key));
    const total = options.reduce((sum2, key) => sum2 + (DRAW_WEIGHTS[key] ?? 0), 0);
    for (const key of options) {
      draw(chance * (DRAW_WEIGHTS[key] ?? 0) / total, [...taken, key], [...added, key]);
    }
  };
  draw(1, [mainStatKey, ...shown.map((substat) => substat.key)], []);
  const draws = [...chances].map(([keys, chance]) => ({
    chance,
    keys: keys ? keys.split(" ") : []
  }));
  const shares = /* @__PURE__ */ new Map();
  for (const { chance, keys } of draws) {
    for (const key of keys)
      shares.set(key, (shares.get(key) ?? 0) + chance);
  }
  const plan = {
    piece: { ...artifact, level: TOP_LEVEL[rarity] ?? artifact.level, substats: shown },
    draws,
    shares: [...shares],
    rolls: left - unknown
  };
  plans.set(artifact, plan);
  return plan;
}
const sum = (list) => list.reduce((total, value) => total + value, 0);
const mean = (list) => list.length ? sum(list) / list.length : 0;
const lowest = (list) => list.length ? Math.min(...list) : 0;
const highest = (list) => list.length ? Math.max(...list) : 0;
const rollMeans = /* @__PURE__ */ new Map();
function rollMean(rarity, key) {
  const ofRarity = rollMeans.get(rarity) ?? /* @__PURE__ */ new Map();
  rollMeans.set(rarity, ofRarity);
  const known = ofRarity.get(key);
  if (known !== void 0)
    return known;
  const value = mean(rolls[rarity]?.[key] ?? []);
  ofRarity.set(key, value);
  return value;
}
function expected(scorer, { piece, draws, shares, rolls: count }) {
  const { rarity, slotKey, mainStatKey, substats } = piece;
  const gain = (key) => scorer.perUnit(slotKey, mainStatKey, key) * rollMean(rarity, key);
  let lines = 0;
  for (const { key } of substats)
    lines += gain(key);
  let added = 0;
  for (const [key, share] of shares)
    added += share * gain(key);
  const length = substats.length + (draws[0]?.keys.length ?? 0);
  const raised = length > 0 ? count * (lines + added) / length : 0;
  return Math.min(scorer.score(piece) + added + raised, PIECE_CAP);
}
function expectedScore(scorer, artifact) {
  const plan = planOf(artifact);
  return plan ? expected(scorer, plan) : scorer.score(artifact);
}
function averagePiece(artifact) {
  const plan = planOf(artifact);
  if (!plan)
    return artifact;
  const { piece, draws, shares, rolls: count } = plan;
  const length = piece.substats.length + (draws[0]?.keys.length ?? 0);
  const raised = length > 0 ? count / length : 0;
  const mean2 = (key) => rollMean(piece.rarity, key);
  return {
    ...piece,
    substats: [
      ...piece.substats.map(({ key, value }) => ({ key, value: value + raised * mean2(key) })),
      ...shares.map(([key, share]) => ({ key, value: share * (1 + raised) * mean2(key) }))
    ]
  };
}
function levelled(artifact, random) {
  const plan = planOf(artifact);
  if (!plan)
    return artifact;
  const { piece, draws, rolls: count } = plan;
  const { rarity } = piece;
  const oneOf = (list) => list[Math.floor(random() * list.length)];
  const roll = (key) => oneOf(rolls[rarity]?.[key] ?? []) ?? 0;
  let left = random();
  const drawn = draws.find(({ chance }) => {
    left -= chance;
    return left < 0;
  });
  const added = (drawn ?? draws[0])?.keys ?? [];
  const substats = [
    ...piece.substats.map((substat) => ({ ...substat })),
    ...added.map((key) => ({ key, value: roll(key) }))
  ];
  for (let i = 0; i < count; i++) {
    const raised = oneOf(substats);
    if (raised)
      raised.value += roll(raised.key);
  }
  return { ...piece, rolls: void 0, substats };
}
function outcomes(scorer, { piece, draws }) {
  const { rarity, slotKey, mainStatKey, substats } = piece;
  const tiers = /* @__PURE__ */ new Map();
  const tiersOf = (key) => {
    const known = tiers.get(key);
    if (known)
      return known;
    const perUnit = scorer.perUnit(slotKey, mainStatKey, key);
    const made = (rolls[rarity]?.[key] ?? []).map((value) => value * perUnit);
    tiers.set(key, made);
    return made;
  };
  const first = substats.map((substat) => tiersOf(substat.key));
  return draws.map(({ chance, keys }) => {
    const added = keys.map(tiersOf);
    return { chance, added, lines: [...first, ...added] };
  });
}
function pieceValue(scorer, artifact) {
  const plan = planOf(artifact);
  if (!plan) {
    const score = scorer.score(artifact);
    return { score, low: score, high: score };
  }
  const base = scorer.score(plan.piece);
  let low = Number.POSITIVE_INFINITY;
  let high = 0;
  for (const { added, lines } of outcomes(scorer, plan)) {
    low = Math.min(low, sum(added.map(lowest)) + plan.rolls * lowest(lines.map(lowest)));
    high = Math.max(high, sum(added.map(highest)) + plan.rolls * highest(lines.map(highest)));
  }
  return {
    score: expected(scorer, plan),
    low: Math.min(base + low, PIECE_CAP),
    high: Math.min(base + high, PIECE_CAP)
  };
}
function chanceAbove(scorer, artifact, score) {
  const plan = planOf(artifact);
  if (!plan)
    return scorer.score(artifact) > score ? 1 : 0;
  if (score >= PIECE_CAP)
    return 0;
  const need = (score - scorer.score(plan.piece)) / STEP;
  if (need < 0)
    return 1;
  let chance = 0;
  for (const { chance: share, added, lines } of outcomes(scorer, plan)) {
    let spread = [1];
    for (const tiers of added)
      spread = spreadBy(spread, tiers);
    const roll = lines.flat();
    for (let i = 0; i < plan.rolls; i++)
      spread = spreadBy(spread, roll);
    let above = 0;
    for (let bin = Math.floor(need) + 1; bin < spread.length; bin++)
      above += spread[bin] ?? 0;
    chance += share * above;
  }
  return Math.min(1, chance);
}
function spreadBy(spread, gains) {
  if (gains.length === 0)
    return spread;
  const steps = gains.map((gain) => Math.round(gain / STEP));
  const next = new Array(spread.length + Math.max(...steps)).fill(0);
  for (const [bin, share] of spread.entries()) {
    if (share === 0)
      continue;
    for (const step of steps)
      next[bin + step] = (next[bin + step] ?? 0) + share / steps.length;
  }
  return next;
}
function wearers({ characters, weapons, artifacts }, weights = {}) {
  const weaponOf = /* @__PURE__ */ new Map();
  for (const weapon of weapons) {
    if (weapon.location && !weaponOf.has(weapon.location))
      weaponOf.set(weapon.location, weapon);
  }
  const piecesOf = /* @__PURE__ */ new Map();
  for (const artifact of artifacts) {
    if (!artifact.location)
      continue;
    piecesOf.set(artifact.location, [...piecesOf.get(artifact.location) ?? [], artifact]);
  }
  return characters.flatMap((character) => {
    const wielder = wielderKey(character.key);
    const pieces = piecesOf.get(wielder) ?? [];
    const own = Object.hasOwn(weights, character.key) ? weights[character.key] : void 0;
    const scorer = pieceScorer(character, weaponOf.get(wielder), pieces, own);
    if (!scorer)
      return [];
    const worn = {};
    for (const piece of pieces)
      worn[piece.slotKey] = expectedScore(scorer, piece);
    return [{ character, scorer, worn }];
  });
}
export {
  averagePiece,
  chanceAbove,
  expLeft,
  expectedScore,
  levelled,
  pieceValue,
  upgradesLeft,
  wearers
};
