// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：单人最优配装与逐槽试穿。许可见 ../../upstream/LICENSE。
import { wielderKey } from "./builds.js";
import {
  ANY,
  BY_WEIGHTS,
  buildNeed,
  buildsOf,
  CURRENT,
  goalOf,
  NO_NEED,
  wearsSets,
  wornNeed
} from "./gear.js";
import { better, judgeOf, readPieces } from "./gearJudge.js";
import { heldPins } from "./gearPins.js";
import { goalBuild } from "./gearSearch.js";
import {
  bearerOf,
  changeBy,
  gearable,
  groupOf,
  improves,
  pickedOf,
  scoredPieces,
  suggestedFive,
  withPiece
} from "./gearTeam.js";
import { gearOne } from "./gearTeamSearch.js";
import { SLOTS } from "../../upstream/domain/good.js";
const FITTING = 5;
const OTHERS = 2;
const NOTABLE = 1.001;
const WORTH_LENDING = 0.5;
function alone(account, gear, held, each, { lend, expected }) {
  const { character, wielder, worn } = each;
  const kept = new Set(gear.kept.map(wielderKey));
  const pins = kept.has(wielder) ? [] : held.get(wielder) ?? [];
  const pinned = new Set([...held.values()].flat());
  const others = account.artifacts.filter((artifact) => {
    const { location } = artifact;
    if (location === wielder)
      return false;
    if (pinned.has(artifact))
      return pins.includes(artifact);
    return location === "" || lend && !kept.has(location);
  });
  const pool = [...worn, ...others];
  const by = pickedOf(gear, character.key);
  return { pool, member: gearOne(account, gear, each, { pool, pins }, by, { expected }) };
}
function basisOf(account, gear, each, { by }, expected) {
  const { character, worn } = each;
  const build = goalBuild(buildsOf(gear, character.key), pickedOf(gear, character.key), by);
  const judge = judgeOf(bearerOf(account, each, expected), goalOf(character, build));
  const need = by === CURRENT ? wornNeed(worn) : by === ANY || !build ? NO_NEED : buildNeed(build);
  return judge && { judge, need };
}
function soloGear(account, gear, characterKey, options, tries = []) {
  const each = gearable(account, gear).find(({ character: character2 }) => character2.key === characterKey);
  if (!each)
    return void 0;
  const held = heldPins(gear, account);
  const { pool, member } = alone(account, gear, held, each, options);
  if (!member)
    return void 0;
  const { character, weapon, weights, worn } = each;
  const basis = basisOf(account, gear, each, member, options.expected);
  if (!basis)
    return void 0;
  const { judge, need } = basis;
  const read = (pieces) => readPieces(judge, pieces);
  const stays = groupOf(member) === "stay";
  const suggested = suggestedFive(member);
  const five = tries.reduce(withPiece, suggested);
  const search = { judge, pool, need, read, worn, suggested, five };
  return {
    member,
    ...tries.length > 0 && {
      tried: {
        picks: scoredPieces(character, weapon, five, weights, options.expected),
        next: read(five)
      }
    },
    // 当前目标不能评价元素杯时跳过该部位。
    slots: SLOTS.filter((slot) => slot !== "goblet" || !member.unrated).map(
      (slot) => slotOf(slot, search)
    ),
    ...stays && !options.lend && { lent: lentTo(account, gear, held, each, options) }
  };
}
function slotOf(slot, search) {
  const { judge, pool, need, read, worn, suggested, five } = search;
  const at = (pieces) => pieces.find(({ slotKey }) => slotKey === slot);
  const own = at(worn);
  const best = at(suggested);
  const all = pool.filter(({ slotKey }) => slotKey === slot);
  const mains = need.mains[slot] ?? [];
  const asked = all.some(({ mainStatKey }) => mains.includes(mainStatKey));
  const base = best ? withPiece(five, best) : five.filter(({ slotKey }) => slotKey !== slot);
  const makesSets = wearsSets(base, need);
  const from = readPieces(judge, base);
  const rated = all.map((artifact) => {
    const pieces = withPiece(base, artifact);
    const reading = readPieces(judge, pieces);
    const offSet = makesSets && !wearsSets(pieces, need);
    const offMain = asked && !mains.includes(artifact.mainStatKey);
    const inside = reading.outside <= from.outside + 1e-6;
    return { artifact, reading, offSet, offMain, fits: !offSet && !offMain && inside };
  }).sort((a, b) => better(a.reading, b.reading) ? -1 : better(b.reading, a.reading) ? 1 : 0);
  const fitting = rated.filter(({ fits }) => fits).slice(0, FITTING);
  const more = rated.filter(({ fits, reading }) => !fits && reading.value > from.value * NOTABLE).sort((a, b) => b.reading.value - a.reading.value).slice(0, OTHERS);
  const listed = rated.filter(
    (each) => fitting.includes(each) || more.includes(each) || each.artifact === best || each.artifact === own
  );
  const candidates = [...listed.filter(({ fits }) => fits), ...listed.filter(({ fits }) => !fits)];
  const back = own && at(five) !== own && read(withPiece(five, own));
  return {
    slot,
    ...back && { back },
    candidates: candidates.map((each) => ({
      ...each,
      reading: read(withPiece(base, each.artifact))
    }))
  };
}
function lentTo(account, gear, held, each, options) {
  const { member } = alone(account, gear, held, each, { ...options, lend: true });
  if (!member?.next || groupOf(member) !== "change")
    return void 0;
  const by = changeBy(member.now, member.next);
  const least = member.next.kind === BY_WEIGHTS ? 0 : WORTH_LENDING;
  return by !== void 0 && by >= least ? by : void 0;
}
const markOf = (member) => {
  const { now, next = now } = member;
  const { value, short, kind, entry } = next;
  return {
    group: groupOf(member),
    by: changeBy(now, next),
    next: { value, short, kind, entry },
    improves: improves(member)
  };
};
function soloMarks(account, gear, characterKeys, options) {
  const held = heldPins(gear, account);
  const marks = gearable(account, gear).filter(({ character }) => characterKeys.includes(character.key)).flatMap((each) => {
    const { member } = alone(account, gear, held, each, options);
    return member ? [[each.character.key, markOf(member)]] : [];
  });
  return Object.fromEntries(marks);
}
export {
  alone,
  basisOf,
  soloGear,
  soloMarks
};
