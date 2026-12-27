// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：将低收益占用让给后续角色。许可见 ../../upstream/LICENSE。
import {
  ANY,
  BY_WEIGHTS,
  buildNeed,
  buildsOf,
  CURRENT,
  goalOf,
  NO_NEED,
  ROLL_POINTS,
  wearsSets,
  wornNeed
} from "./gear.js";
import { better, judgeOf, readPieces, usefulStats } from "./gearJudge.js";
import { goalBuild } from "./gearSearch.js";
import {
  bearerOf,
  groupOf,
  losesPieces,
  pickedOf,
  scoredPieces,
  withPiece
} from "./gearTeam.js";
import { SLOTS } from "../../upstream/domain/good.js";
const MOST_LOST = { share: 5e-3, rolls: 0.05 };
const LEAST_GAINED = { share: 0.02, rolls: 0.5 };
const above = (more, less, by) => more.value > less.value && (more.kind === BY_WEIGHTS ? more.value - less.value >= by.rolls * ROLL_POINTS : more.value >= less.value * (1 + by.share));
const isTaken = ({ location }, { wielder }) => location !== "" && location !== wielder;
const inSlot = (pieces, slot) => pieces.find(({ slotKey }) => slotKey === slot);
function giveBack(account, gear, options, listed, team) {
  const givenTo = new Map(team.givenTo);
  const seats = seatsOf(account, gear, options, listed, team.members, givenTo);
  const changed = /* @__PURE__ */ new Set();
  const mayHave = ({ each }, { location }) => location === "" || location === each.wielder || options.fromOthers;
  const tryOn = (seat, piece) => {
    const { need, five, at } = seat;
    const mains = need.mains[piece.slotKey] ?? [];
    const old = inSlot(five, piece.slotKey);
    const fits = (each) => mains.length === 0 || mains.includes(each.mainStatKey);
    if (!mayHave(seat, piece) || !fits(piece) && !(old && !fits(old)))
      return void 0;
    const next = withPiece(five, piece);
    if (wearsSets(five, need) && !wearsSets(next, need))
      return void 0;
    const reading = seat.read(next);
    const worse = reading.outside > at.outside + 1e-6 || reading.short > at.short + 1e-6;
    return worse ? void 0 : { five: next, at: reading };
  };
  const free = SLOTS.map((slot) => account.artifacts.filter(({ slotKey }) => slotKey === slot));
  const without = (seat, slot, to) => {
    const old = inSlot(to.five, slot);
    const all = (free[SLOTS.indexOf(slot)] ?? []).filter((each) => !givenTo.has(each));
    let top;
    for (const piece of !old ? all : isTaken(old, to.each) ? [old] : [old, ...all]) {
      const found = tryOn(seat, piece);
      if (found && (!top || better(found.at, top.at)))
        top = found;
    }
    if (!top || above(seat.best, top.at, MOST_LOST))
      return void 0;
    return groupOf(withFive(seat, top)) === "change" ? top : void 0;
  };
  const isOpen = ({ each, member }, slot) => !each.pins.some(({ slotKey }) => slotKey === slot) && !(slot === "goblet" && member.unrated);
  const backTo = (seat, before) => {
    const offers = SLOTS.filter((slot) => isOpen(seat, slot)).flatMap(
      (slot) => before.flatMap((from) => {
        const piece = isOpen(from, slot) ? inSlot(from.five, slot) : void 0;
        if (!piece || from.each.worn.includes(piece))
          return [];
        const found = tryOn(seat, piece);
        const isWorth = found && above(found.at, seat.at, LEAST_GAINED) && groupOf(withFive(seat, found)) === "change";
        return isWorth ? [{ from, piece, slot, found }] : [];
      })
    );
    offers.sort((a, b) => b.found.at.value - a.found.at.value);
    for (const { from, piece, slot, found } of offers) {
      const left = without(from, slot, seat);
      if (!left)
        continue;
      const old = inSlot(seat.five, slot);
      if (old)
        givenTo.delete(old);
      const other = inSlot(left.five, slot);
      if (other)
        givenTo.set(other, from.each.character.key);
      givenTo.set(piece, seat.each.character.key);
      Object.assign(from, left);
      Object.assign(seat, found, { best: found.at });
      changed.add(from).add(seat);
      return true;
    }
    return false;
  };
  for (const [index, seat] of seats.entries()) {
    const before = seats.slice(0, index);
    while (backTo(seat, before))
      ;
  }
  if (changed.size === 0)
    return team;
  const members = new Map(
    [...changed].map((seat) => {
      const { character, weapon, weights } = seat.each;
      const picks = scoredPieces(character, weapon, seat.five, weights, options.expected);
      const useful = seat.useful(seat.five);
      return [character.key, { ...seat.member, picks, next: seat.at, useful }];
    })
  );
  return {
    ...team,
    members: team.members.map((member) => members.get(member.character.key) ?? member),
    givenTo
  };
}
const withFive = ({ member }, { five, at }) => ({
  ...member,
  picks: five.map((artifact) => ({ artifact, score: 0 })),
  next: at
});
function seatsOf(account, gear, { expected }, listed, members, givenTo) {
  const byKey = new Map(listed.map((each) => [each.character.key, each]));
  return members.flatMap((member) => {
    const { character, by, now, next, kept, picks } = member;
    const each = byKey.get(character.key);
    if (!each || !next || !picks || kept)
      return [];
    const group = groupOf(member, losesPieces(member, givenTo));
    if (group === "choose")
      return [];
    const builds = buildsOf(gear, character.key);
    const build = goalBuild(builds, pickedOf(gear, character.key), by);
    const goal = goalOf(character, build);
    const judge = judgeOf(bearerOf(account, each, expected), goal);
    if (!judge)
      return [];
    const need = by === CURRENT ? wornNeed(each.worn) : by === ANY || !build ? NO_NEED : buildNeed(build);
    const stays = group === "stay";
    const five = (stays ? member.worn : picks).map(({ artifact }) => artifact);
    if (stays) {
      for (const { artifact } of picks) {
        if (givenTo.get(artifact) === character.key && !isTaken(artifact, each)) {
          givenTo.delete(artifact);
        }
      }
      for (const artifact of five)
        givenTo.set(artifact, character.key);
    }
    const at = stays ? now : next;
    const read = (pieces) => readPieces(judge, pieces);
    const useful = (pieces) => usefulStats(judge, pieces, goal);
    return [{ each, member, five, at, best: at, need, read, useful }];
  });
}
export {
  giveBack
};
