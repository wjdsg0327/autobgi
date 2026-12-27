// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：按伤害和属性区间评估组合。许可见 ../../upstream/LICENSE。
import { pieceScorer } from "./artifactMark.js";
import { averagePiece, expectedScore } from "./artifactValue.js";
import { elementOf, mainStatValue } from "./builds.js";
import { battleOf, entryNamed } from "./damage.js";
import { builds as data } from "./tables.js";
import { BY_WEIGHTS, LIMIT_STATS, ROLL_POINTS } from "./gear.js";
import { exactSubstats } from "../../upstream/domain/rolls.js";
import { characterStats } from "./stats.js";
const PANEL_STATS = [
  "hp_",
  "hp",
  "atk_",
  "atk",
  "def_",
  "def",
  "eleMas",
  "critRate_",
  "critDMG_",
  "enerRech_",
  "heal_",
  "elemental",
  "physical_dmg_"
];
const AT = Object.fromEntries(PANEL_STATS.map((stat, i) => [stat, i]));
const SCORE = PANEL_STATS.length;
const POINTS = SCORE + 1;
const CRIT_POINTS = SCORE + 2;
const ER_POINTS = SCORE + 3;
const LENGTH = SCORE + 4;
const ROLLS = [5, 254, 5, 16.5, 6.2, 20, 20, 3.3, 6.6, 5.5, 3.8, 5, 6.2];
const SAME_ROLLS = 1e-6;
const roll = (at) => ROLLS[at] ?? 1;
const isBase = (stat) => stat === "hp" || stat === "atk" || stat === "def";
const setBonuses = data.setBonuses;
function entryFor(battle, goal) {
  for (const title of [goal.entry, goal.fallback]) {
    if (title === BY_WEIGHTS)
      return BY_WEIGHTS;
    const entry = battle && title !== void 0 && entryNamed(battle.entries, title);
    if (entry)
      return entry.title;
  }
  return battle?.usual?.title ?? BY_WEIGHTS;
}
function judgeOf(bearer, goal) {
  const { character, weapon, worn, weights, expected, gains } = bearer;
  const scorer = pieceScorer(character, weapon, worn, weights);
  const bare = characterStats(character, weapon, [], gains);
  if (!scorer || !bare)
    return void 0;
  const element = elementOf(character.key);
  const placeOf = (key) => element && key === `${element}_dmg_` ? AT.elemental : AT[key];
  const wanted = entryFor(battleOf(character, weapon, []), goal);
  const plain = wanted === BY_WEIGHTS;
  const own = weights ?? goal.weights;
  const points = (own ? pieceScorer(character, weapon, worn, own) : scorer) ?? scorer;
  const sums = /* @__PURE__ */ new Map();
  const sumOf = (artifact) => {
    const known = sums.get(artifact);
    if (known)
      return known;
    const piece = expected ? averagePiece(artifact) : artifact;
    const sum = new Float64Array(LENGTH);
    const add = (key, value2, share) => {
      const at = placeOf(key);
      if (at !== void 0)
        sum[at] = (sum[at] ?? 0) + value2;
      const worth = points.points(key) * value2 * share;
      sum[POINTS] = (sum[POINTS] ?? 0) + worth;
      if (at === AT.critRate_)
        sum[CRIT_POINTS] = (sum[CRIT_POINTS] ?? 0) + worth;
      if (at === AT.enerRech_)
        sum[ER_POINTS] = (sum[ER_POINTS] ?? 0) + worth;
    };
    add(piece.mainStatKey, mainStatValue(piece.rarity, piece.mainStatKey, piece.level) ?? 0, 0.25);
    const substats = piece === artifact ? exactSubstats(artifact) : piece.substats;
    for (const { key, value: value2 } of substats)
      add(key, value2, 1);
    sum[SCORE] = expected ? expectedScore(scorer, artifact) : scorer.score(artifact);
    sums.set(artifact, sum);
    return sum;
  };
  const percent = ({ base, total }) => base > 0 ? (total / base - 1) * 100 : 0;
  const [hp, atk, def] = [percent(bare.hp), percent(bare.atk), percent(bare.def)];
  const barePlain = (stat) => stat === "elemental" ? element ? bare[`${element}_dmg_`] : 0 : bare[stat];
  const start = (sets) => {
    const sum = new Float64Array(LENGTH);
    const set = (stat, value2) => {
      sum[AT[stat]] = value2;
    };
    set("hp_", hp);
    set("atk_", atk);
    set("def_", def);
    for (const stat of LIMIT_STATS)
      if (!isBase(stat))
        set(stat, barePlain(stat));
    for (const [setKey, count] of sets) {
      if (count < 2 || !Object.hasOwn(setBonuses, setKey))
        continue;
      for (const [key, value2] of Object.entries(setBonuses[setKey] ?? {})) {
        const at = placeOf(key);
        if (at !== void 0)
          sum[at] = (sum[at] ?? 0) + value2;
      }
    }
    return sum;
  };
  const get = (sum, at) => sum[at] ?? 0;
  const amount = (sum, stat) => {
    if (!isBase(stat))
      return get(sum, AT[stat]);
    return bare[stat].base * (1 + get(sum, AT[`${stat}_`]) / 100) + get(sum, AT[stat]);
  };
  const panelOf = (sum) => {
    const base = (stat) => ({
      base: bare[stat].base,
      percent: get(sum, AT[`${stat}_`]),
      total: amount(sum, stat)
    });
    return {
      hp: base("hp"),
      atk: base("atk"),
      def: base("def"),
      mastery: get(sum, AT.eleMas),
      recharge: get(sum, AT.enerRech_),
      critRate: get(sum, AT.critRate_),
      critDamage: get(sum, AT.critDMG_),
      heal: get(sum, AT.heal_),
      dmg: get(sum, AT.elemental),
      physical: get(sum, AT.physical_dmg_)
    };
  };
  const battles = /* @__PURE__ */ new Map();
  const battleWith = (sets) => {
    const id = sets.map(([key, count]) => `${key}${count >= 4 ? 4 : 2}`).join();
    if (battles.has(id))
      return battles.get(id);
    const battle = battleOf(character, weapon, sets);
    const entry = battle && (entryNamed(battle.entries, wanted) ?? battle.usual);
    const found = battle && { battle, entry };
    battles.set(id, found);
    return found;
  };
  const rollOf = (stat) => isBase(stat) ? bare[stat].base * roll(AT[`${stat}_`]) / 100 : roll(AT[stat]);
  const { limits = {}, erFloor } = goal;
  const least = LIMIT_STATS.flatMap((stat) => {
    const min = limits[stat]?.min;
    return min ? [{ stat, limit: min }] : [];
  });
  const most = LIMIT_STATS.flatMap((stat) => {
    const max = limits[stat]?.max;
    return max === void 0 ? [] : [{ stat, limit: max }];
  });
  const usual = erFloor ? [{ stat: "enerRech_", limit: erFloor }] : [];
  const past = (sum, { stat, limit }, sign) => {
    const rolls = sign * (amount(sum, stat) - limit) / rollOf(stat);
    return rolls > SAME_ROLLS ? rolls : 0;
  };
  const under = (sum) => least.reduce((total, bound) => total + past(sum, bound, -1), 0);
  const over = (sum) => most.reduce((total, bound) => total + past(sum, bound, 1), 0);
  const short = (sum) => usual.reduce((total, bound) => total + past(sum, bound, -1), 0);
  const rollsOf = (stat) => {
    const rolls = new Float64Array(LENGTH);
    if (isBase(stat))
      rolls[AT[`${stat}_`]] = 1 / roll(AT[`${stat}_`]);
    rolls[AT[stat]] = 1 / rollOf(stat);
    return rolls;
  };
  const bareSum = start([]);
  const floors = [...least, ...usual].filter((bound) => past(bareSum, bound, -1) > 0).map((bound) => rollsOf(bound.stat));
  const caps = most.map((bound) => rollsOf(bound.stat));
  const wasted = (rate, extra) => Math.max(0, rate + extra - 100);
  const weigh = (sum, over2) => {
    const given = get(sum, AT.critRate_) - bare.critRate_;
    const enough = limits.enerRech_?.min ?? erFloor;
    const spare = enough ? get(sum, AT.enerRech_) - enough : 0;
    const recharge = get(sum, AT.enerRech_) - bare.enerRech_;
    const lost = (part, of) => of > 0 ? Math.min(Math.max(part, 0) / of, 1) : 0;
    return get(sum, POINTS) - get(sum, CRIT_POINTS) * lost(over2, given) - get(sum, ER_POINTS) * lost(spare, recharge);
  };
  const extraRate = (sum, sets) => {
    const panel = panelOf(sum);
    return (battleWith(sets)?.battle.critRate(panel) ?? panel.critRate) - panel.critRate;
  };
  const extras = /* @__PURE__ */ new Map();
  const value = (sum, sets) => {
    if (plain) {
      const extra = extras.get(sets) ?? extraRate(sum, sets);
      extras.set(sets, extra);
      return weigh(sum, wasted(get(sum, AT.critRate_), extra));
    }
    const fight = battleWith(sets);
    if (!fight?.entry)
      return 0;
    const { value: value2 } = fight.battle.outcome(fight.entry, panelOf(sum));
    return Number.isNaN(value2) ? 0 : value2;
  };
  const read = (sum, sets) => {
    const rate = get(sum, AT.critRate_);
    const shared = {
      outside: under(sum) + over(sum),
      short: short(sum),
      score: get(sum, SCORE),
      stats: Object.fromEntries(
        LIMIT_STATS.map((stat) => [stat, amount(sum, stat)])
      ),
      entry: wanted
    };
    if (plain) {
      const extra2 = extraRate(sum, sets);
      return {
        ...shared,
        value: weigh(sum, wasted(rate, extra2)),
        critRate: rate + extra2,
        autoCap: Math.max(0, 100 - extra2),
        kind: BY_WEIGHTS
      };
    }
    const fight = battleWith(sets);
    const panel = panelOf(sum);
    const outcome = fight?.entry && fight.battle.outcome(fight.entry, panel);
    if (!outcome)
      return { ...shared, value: 0, kind: "other" };
    const { critRate, kind, title, fought } = outcome;
    const extra = critRate === void 0 ? void 0 : critRate - panel.critRate;
    return {
      ...shared,
      value: value(sum, sets),
      kind,
      title,
      fought: fought?.(),
      ...extra !== void 0 && { critRate: rate + extra, autoCap: Math.max(0, 100 - extra) }
    };
  };
  const ranged = least.length + most.length > 0;
  return { scorer, sumOf, start, read, value, ranged, short, under, over, floors, caps };
}
function slopes(judge, sum, sets) {
  const now = judge.value(sum, sets);
  const slope = new Float64Array(LENGTH);
  for (const [at, roll2] of ROLLS.entries()) {
    const more2 = Float64Array.from(sum);
    more2[at] = (more2[at] ?? 0) + roll2;
    slope[at] = (judge.value(more2, sets) - now) / roll2;
  }
  const more = Float64Array.from(sum);
  more[POINTS] = (more[POINTS] ?? 0) + 1;
  slope[POINTS] = judge.value(more, sets) - now;
  slope[SCORE] = Math.abs(now) * 1e-7 + 1e-9;
  const best = Math.max(
    ...ROLLS.map((roll2, at) => (slope[at] ?? 0) * roll2),
    (slope[POINTS] ?? 0) * ROLL_POINTS,
    Math.abs(now) * 1e-3,
    1e-3
  );
  return { slope, best };
}
function plus(a, b) {
  const sum = new Float64Array(LENGTH);
  for (let i = 0; i < LENGTH; i++)
    sum[i] = (a[i] ?? 0) + (b[i] ?? 0);
  return sum;
}
function covers(a, b) {
  for (let i = 0; i < LENGTH; i++)
    if ((a[i] ?? 0) < (b[i] ?? 0))
      return false;
  return true;
}
function setsOf(pieces) {
  const counts = /* @__PURE__ */ new Map();
  for (const { setKey } of pieces)
    counts.set(setKey, (counts.get(setKey) ?? 0) + 1);
  return [...counts].flatMap(([key, count]) => count >= 2 ? [[key, count >= 4 ? 4 : 2]] : []).sort(([a], [b]) => a < b ? -1 : 1);
}
function readPieces(judge, pieces) {
  const sets = setsOf(pieces);
  return judge.read(sumWith(judge, pieces, sets), sets);
}
const sumWith = (judge, pieces, sets) => pieces.reduce((sum, piece) => plus(sum, judge.sumOf(piece)), judge.start(sets));
function usefulStats(judge, pieces, { limits = {}, erFloor }) {
  const sets = setsOf(pieces);
  const sum = sumWith(judge, pieces, sets);
  const { slope } = slopes(judge, sum, sets);
  const least = Math.abs(judge.value(sum, sets)) * 1e-7;
  const moves = (stat) => Math.abs(slope[AT[stat]] ?? 0) > least;
  return LIMIT_STATS.filter(
    (stat) => moves(stat) || isBase(stat) && moves(`${stat}_`) || stat === "critRate_" && moves("critDMG_") || stat === "enerRech_" && !!erFloor || limits[stat] !== void 0
  );
}
const SAME = 1e-9;
function better(a, b) {
  if (Math.abs(a.outside - b.outside) > SAME_ROLLS)
    return a.outside < b.outside;
  if (Math.abs(a.short - b.short) > SAME_ROLLS)
    return a.short < b.short;
  if (Math.abs(a.value - b.value) > SAME * Math.max(Math.abs(a.value), Math.abs(b.value))) {
    return a.value > b.value;
  }
  return a.score > b.score + 1e-6;
}
export {
  LENGTH,
  SCORE,
  better,
  covers,
  judgeOf,
  plus,
  readPieces,
  setsOf,
  slopes,
  usefulStats
};
