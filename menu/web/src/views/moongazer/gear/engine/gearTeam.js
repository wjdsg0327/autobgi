// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：多人配装队列与结果封装。许可见 ../../upstream/LICENSE。
import { pieceScorer } from "./artifactMark.js";
import { expectedScore } from "./artifactValue.js";
import { wielderKey } from "./builds.js";
import {
  BY_WEIGHTS,
  ROLL_POINTS,
  weightsOf
} from "./gear.js";
import { heldPins } from "./gearPins.js";
import { pickOrder } from "./gearTiers.js";
import { SLOTS } from "../../upstream/domain/good.js";
function gearable(account, gear) {
  const weaponOf = /* @__PURE__ */ new Map();
  for (const weapon of account.weapons) {
    if (weapon.location && !weaponOf.has(weapon.location))
      weaponOf.set(weapon.location, weapon);
  }
  const wornBy = /* @__PURE__ */ new Map();
  for (const artifact of account.artifacts) {
    if (!artifact.location)
      continue;
    wornBy.set(artifact.location, [...wornBy.get(artifact.location) ?? [], artifact]);
  }
  const seen = /* @__PURE__ */ new Set();
  return account.characters.flatMap((character) => {
    const wielder = wielderKey(character.key);
    if (seen.has(wielder))
      return [];
    seen.add(wielder);
    const weapon = weaponOf.get(wielder);
    const worn = wornBy.get(wielder) ?? [];
    const weights = weightsOf(gear, character.key);
    const scorer = pieceScorer(character, weapon, worn, weights);
    return scorer ? [{ character, wielder, weapon, worn, weights, scorer }] : [];
  });
}
function bearerOf(account, { character, weapon, weights, worn, wielder }, expected) {
  const gains = wielder === "Traveler" ? account.travelerGains : void 0;
  return { character, weapon, weights, worn, expected, gains };
}
const pickedOf = (gear, key) => Object.hasOwn(gear.picked, key) ? gear.picked[key] : void 0;
function scoredPieces(character, weapon, pieces, weights, expected) {
  const scorer = pieceScorer(character, weapon, pieces, weights);
  if (!scorer)
    return [];
  return SLOTS.flatMap((slot) => pieces.filter((artifact) => artifact.slotKey === slot)).map(
    (artifact) => ({
      artifact,
      score: expected ? expectedScore(scorer, artifact) : scorer.score(artifact)
    })
  );
}
function lineUp(account, gear, { expected }) {
  const order = pickOrder(gear.tiers);
  const held = heldPins(gear, account);
  const pinnedTo = /* @__PURE__ */ new Map();
  const bench = [];
  const members = gearable(account, gear).flatMap((each) => {
    const { character, weapon, weights } = each;
    const found = order.indexOf(character.key);
    const kept = gear.kept.includes(character.key);
    const own = held.get(each.wielder) ?? [];
    for (const piece of own)
      pinnedTo.set(piece, character.key);
    const pins = kept ? [] : own;
    if (each.worn.length === 0 && pins.length === 0 && found < 0) {
      bench.push(character);
      return [];
    }
    const rank = found < 0 ? Number.POSITIVE_INFINITY : found;
    const scored = scoredPieces(character, weapon, each.worn, weights, expected);
    return [{ ...each, rank, kept, pins, scored, now: total(scored) }];
  });
  members.sort(
    (a, b) => (
      // 未指定档位的角色视为同级，避免无穷大相减。
      (a.rank === b.rank ? 0 : a.rank - b.rank) || b.now - a.now || b.character.level - a.character.level
    )
  );
  return { members, bench, pinnedTo };
}
const SOME_MORE = 1.005;
const SOME_ROLLS = 0.05;
function improves(member) {
  const { now, next, closest, unadvised } = member;
  if (!next || closest || unadvised)
    return false;
  if (now.outside > 0)
    return true;
  if (next.short > now.short + 1e-6)
    return false;
  if (now.short > 1e-6 && next.short <= 1e-6)
    return true;
  if (next.kind === BY_WEIGHTS)
    return rollsBy(now, next) >= SOME_ROLLS;
  return next.value > 0 && next.value >= now.value * SOME_MORE;
}
function lowers({ now, next }) {
  return !!next && next.value < now.value * (1 - 1e-9);
}
const rollsBy = (now, next) => (next.value - now.value) / ROLL_POINTS;
const mendsRecharge = (now, next) => now.short > 1e-6 && next.short <= 1e-6;
function changeBy(now, next) {
  if (next.kind === BY_WEIGHTS)
    return rollsBy(now, next);
  return now.value > 0 ? (next.value / now.value - 1) * 100 : void 0;
}
function groupOf(member, loses = false) {
  const { now, next, closest, unadvised } = member;
  if (closest || unadvised)
    return "choose";
  const changed = swaps(member);
  if (!next || changed.length === 0)
    return "stay";
  if (member.pins.some((slot) => changed.includes(slot)))
    return "change";
  const lower = lowers(member);
  if (lower && now.outside <= 0 && mendsRecharge(now, next))
    return "choose";
  return lower || loses || improves(member) ? "change" : "stay";
}
const suggestedFive = (member) => (groupOf(member) === "stay" ? member.worn : member.picks ?? member.worn).map(
  ({ artifact }) => artifact
);
const withPiece = (pieces, piece) => [
  ...pieces.filter(({ slotKey }) => slotKey !== piece.slotKey),
  piece
];
const losesPieces = ({ character, worn }, givenTo) => worn.some(({ artifact }) => (givenTo.get(artifact) ?? character.key) !== character.key);
// 共同分配时，存在取舍且保留原装备的成员不能重复展示别人的候选件。
export function keepsWorn(member, givenTo) {
  const group = groupOf(member, !!givenTo && losesPieces(member, givenTo))
  return group === 'stay' || !!givenTo && (member.kept || group === 'choose')
}
const total = (picks) => picks.reduce((sum, pick) => sum + pick.score, 0);
function swaps({ worn, picks }) {
  if (!picks)
    return [];
  const at = (list, slot) => list.find((pick) => pick.artifact.slotKey === slot)?.artifact;
  return SLOTS.filter((slot) => at(worn, slot) !== at(picks, slot));
}
function placesOf(artifacts) {
  const places = new Map(artifacts.map((artifact, place2) => [artifact, place2]));
  const place = (artifact) => places.get(artifact) ?? -1;
  return {
    place,
    pack: (picks) => picks.map(({ artifact, score }) => [place(artifact), score])
  };
}
const unpackPicks = (picks, artifacts) => picks.flatMap(([place, score]) => {
  const artifact = artifacts[place];
  return artifact ? [{ artifact, score }] : [];
});
function packTeam({ members, bench, givenTo }, artifacts) {
  const { place, pack } = placesOf(artifacts);
  return {
    members: members.map((member) => ({
      ...member,
      worn: pack(member.worn),
      picks: member.picks && pack(member.picks)
    })),
    bench,
    givenTo: [...givenTo].map(([artifact, key]) => [place(artifact), key])
  };
}
function unpackTeam(packed, artifacts) {
  const unpack = (picks) => unpackPicks(picks, artifacts);
  return {
    members: packed.members.map((member) => ({
      ...member,
      worn: unpack(member.worn),
      picks: member.picks && unpack(member.picks)
    })),
    bench: packed.bench,
    givenTo: new Map(
      packed.givenTo.flatMap(([place, key]) => {
        const artifact = artifacts[place];
        return artifact ? [[artifact, key]] : [];
      })
    )
  };
}
export {
  bearerOf,
  changeBy,
  gearable,
  groupOf,
  improves,
  lineUp,
  losesPieces,
  lowers,
  mendsRecharge,
  packTeam,
  pickedOf,
  placesOf,
  scoredPieces,
  suggestedFive,
  swaps,
  total,
  unpackPicks,
  unpackTeam,
  withPiece
};
