// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：抽样估计强化收益及联合替换。许可见 ../../upstream/LICENSE。
import { averagePiece, levelled, upgradesLeft } from "./artifactValue.js";
import { wearsSets } from "./gear.js";
import { plus, readPieces, setsOf } from "./gearJudge.js";
import { heldPins } from "./gearPins.js";
import { alone, basisOf } from "./gearSoloSearch.js";
import { changeBy, gearable, suggestedFive } from "./gearTeam.js";
import { SLOTS } from "../../upstream/domain/good.js";
const TRIES = 240;
const FIRST_TRIES = 60;
const MORE = 1.001;
const SAME_ROLLS = 1e-6;
const SOME_RECHARGE = 0.05;
function stronger(from, to) {
  if (to.outside > SAME_ROLLS)
    return false;
  if (from.outside > SAME_ROLLS)
    return true;
  if (Math.abs(to.short - from.short) > SAME_ROLLS)
    return to.short < from.short;
  return to.value > from.value * MORE;
}
function randomOf(text) {
  let state = 2166136261;
  for (let i = 0; i < text.length; i++) {
    state = Math.imul(state ^ text.charCodeAt(i), 16777619);
  }
  return () => {
    state = state + 1831565813 | 0;
    let mixed = Math.imul(state ^ state >>> 15, state | 1);
    mixed ^= mixed + Math.imul(mixed ^ mixed >>> 7, mixed | 61);
    return ((mixed ^ mixed >>> 14) >>> 0) / 4294967296;
  };
}
const randomFor = (characterKey, { guid, ...artifact }) => {
  const { setKey, slotKey, mainStatKey, level, substats } = artifact;
  const lines = substats.map(({ key, value }) => `${key}${value}`);
  return randomOf([characterKey, guid, setKey, slotKey, mainStatKey, level, ...lines].join());
};
function seedsOf(account, gear, characterKey) {
  const each = gearable(account, gear).find(({ character }) => character.key === characterKey);
  if (!each)
    return void 0;
  const held = heldPins(gear, account);
  const { pool, member } = alone(account, gear, held, each, { lend: false, expected: false });
  const basis = member && basisOf(account, gear, each, member, false);
  if (!basis)
    return void 0;
  const { judge, need } = basis;
  const five = suggestedFive(member);
  const none = { by: member.by, kind: member.now.kind, five, slots: [] };
  if (five.length < SLOTS.length)
    return none;
  const base = five.map(averagePiece);
  const from = readPieces(judge, base);
  const search = { characterKey, judge, need, base, from, erFloor: member.erFloor };
  const along = alongWith(five, search, () => {
    const levelledUp = alone(account, gear, held, each, { lend: false, expected: true }).member;
    return levelledUp ? suggestedFive(levelledUp) : [];
  });
  const slots = five.flatMap((current) => {
    const slot = current.slotKey;
    if (slot === "goblet" && member.unrated)
      return [];
    const mains = need.mains[slot] ?? [];
    const candidates = pool.filter(
      (artifact) => artifact !== current && artifact.slotKey === slot && artifact.rarity === 5 && upgradesLeft(artifact) > 0 && (mains.length === 0 || mains.includes(artifact.mainStatKey))
    );
    const seeds = candidates.map((artifact) => {
      const together = along.pieces.includes(artifact) ? along.gain : void 0;
      return { artifact, ...chanceOf(artifact, search), ...together && { together } };
    });
    return [{ slot, current, seeds }];
  });
  const inOrder = SLOTS.flatMap((slot) => slots.filter((each2) => each2.slot === slot));
  return { ...none, kind: from.kind, slots: inOrder };
}
function chanceOf(artifact, search) {
  const { characterKey, judge, need, base, from } = search;
  const others = base.filter(({ slotKey }) => slotKey !== artifact.slotKey);
  const pieces = [...others, artifact];
  if (breaksSets(base, pieces, need))
    return { chance: 0 };
  const sets = setsOf(pieces);
  const rest = others.reduce((sum, piece) => plus(sum, judge.sumOf(piece)), judge.start(sets));
  const random = randomFor(characterKey, artifact);
  let times = 0;
  let by = 0;
  let recharge = 0;
  for (let i = 0; i < TRIES; i++) {
    if (i === FIRST_TRIES && times === 0)
      return { chance: 0 };
    const sum = plus(rest, judge.sumOf(levelled(artifact, random)));
    const outside = judge.under(sum) + judge.over(sum);
    const rate = { outside, short: judge.short(sum), value: judge.value(sum, sets) };
    if (!stronger(from, rate))
      continue;
    const gain = gainOf(
      search,
      from.short > SAME_ROLLS ? judge.read(sum, sets) : { ...from, ...rate }
    );
    times += 1;
    by += gain.by;
    recharge += gain.recharge ?? 0;
  }
  if (times === 0)
    return { chance: 0 };
  return { chance: times / TRIES, gain: gainFrom(by / times, recharge / times) };
}
const breaksSets = (from, to, need) => wearsSets(from, need) && !wearsSets(to, need);
const gainFrom = (by, recharge) => ({
  by,
  ...recharge >= SOME_RECHARGE && { recharge }
});
function gainOf({ from, erFloor }, to) {
  const enough = (reading) => Math.min(reading.stats.enerRech_, erFloor ?? 0);
  return gainFrom(changeBy(from, to) ?? 0, from.short > SAME_ROLLS ? enough(to) - enough(from) : 0);
}
function alongWith(five, search, asLevelled) {
  const { judge, need, base, from } = search;
  const others = asLevelled();
  const changed = others.filter((artifact) => !five.includes(artifact));
  const pieces = changed.filter((artifact) => upgradesLeft(artifact) > 0);
  if (changed.length < 2 || pieces.length === 0)
    return { pieces: [] };
  const levelledUp = others.map(averagePiece);
  const to = readPieces(judge, levelledUp);
  if (breaksSets(base, levelledUp, need) || !stronger(from, to))
    return { pieces: [] };
  return { pieces, gain: gainOf(search, to) };
}
export {
  seedsOf,
  stronger
};
