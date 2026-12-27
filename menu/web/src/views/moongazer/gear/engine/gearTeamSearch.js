// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：按优先级搜索无冲突配装。许可见 ../../upstream/LICENSE。
import { battleOf } from "./damage.js";
import {
  BY_WEIGHTS,
  buildNeed,
  buildsOf,
  CURRENT,
  goalOf,
  LIMIT_STATS,
  wornWay
} from "./gear.js";
import { giveBack } from "./gearGiveBack.js";
import { judgeOf, usefulStats } from "./gearJudge.js";
import { gearFor, goalBuild, suggestGear } from "./gearSearch.js";
import {
  bearerOf,
  gearable,
  groupOf,
  lineUp,
  losesPieces,
  pickedOf,
  scoredPieces
} from "./gearTeam.js";
function teamGear(account, gear, options, promised = /* @__PURE__ */ new Map()) {
  const line = lineUp(account, gear, options);
  const listed = { ...line, pinnedTo: new Map([...promised, ...line.pinnedTo]) };
  const held = /* @__PURE__ */ new Set();
  while (true) {
    const team = pickInTurn(account, gear, options, listed, held);
    const taken = new Map([...team.givenTo].filter(([piece]) => !listed.pinnedTo.has(piece)));
    const robbed = team.members.filter(
      (member) => !member.kept && groupOf(member) === "choose" && losesPieces(member, taken)
    );
    if (robbed.length === 0)
      return giveBack(account, gear, options, listed.members, team);
    for (const { character } of robbed)
      held.add(character.key);
  }
}
function pickInTurn(account, gear, options, { members: listed, bench, pinnedTo }, held) {
  const givenTo = new Map(pinnedTo);
  const give = (pieces, key) => {
    for (const artifact of pieces)
      givenTo.set(artifact, key);
  };
  for (const { character, worn, kept } of listed)
    if (kept)
      give(worn, character.key);
  const holding = new Set(
    listed.flatMap(({ character, worn }) => held.has(character.key) ? worn : [])
  );
  const members = listed.flatMap((each) => {
    const { character, wielder, worn, kept, pins } = each;
    const { key } = character;
    const isOpen = (artifact) => (givenTo.get(artifact) ?? key) === key;
    const others = kept ? [] : account.artifacts.filter(
      (artifact) => artifact.location !== wielder && isOpen(artifact) && (pins.includes(artifact) || !holding.has(artifact) && (options.fromOthers || artifact.location === ""))
    );
    const pool = [...worn.filter((artifact) => kept || isOpen(artifact)), ...others];
    const by = kept ? CURRENT : pickedOf(gear, key);
    const member = gearOne(account, gear, each, { pool, pins }, by, options);
    if (!member)
      return [];
    if (kept)
      return [member];
    for (const artifact of worn)
      holding.delete(artifact);
    const group = groupOf(member);
    const stays = member.unadvised || (options.fromOthers ? group === "choose" : group === "stay" && worn.every(isOpen));
    const picks = (member.picks ?? []).map((pick) => pick.artifact);
    give(stays ? worn.filter(isOpen) : picks, key);
    return [member];
  });
  return { members, bench, givenTo };
}
function gearOne(account, gear, each, { pool, pins }, by, { expected }) {
  const { character, weapon, worn, weights } = each;
  const { key } = character;
  const bearer = bearerOf(account, each, expected);
  const builds = buildsOf(gear, key);
  const found = gearFor({ ...bearer, pool, pins }, builds, by);
  if (!found)
    return void 0;
  const { nearest: _, ...geared } = found;
  const goal = goalOf(character, goalBuild(builds, by, geared.by));
  const judge = geared.now.kind === BY_WEIGHTS ? void 0 : judgeOf(bearer, goal);
  const scored = (pieces) => scoredPieces(character, weapon, pieces, weights, expected);
  return {
    ...geared,
    character,
    kept: gear.kept.includes(key),
    pins: pins.map(({ slotKey }) => slotKey),
    worn: scored(worn),
    picks: geared.picks && scored(geared.picks),
    useful: judge ? usefulStats(judge, geared.picks ?? worn, goal) : [...LIMIT_STATS]
  };
}
const FROZEN_CRIT = 40;
const freezes = (need, picks) => ((picks && wornWay(picks, need)) ?? need.ways[0])?.some(
  ({ key, count }) => key === "BlizzardStrayer" && count === 4
) ?? false;
function frozenCapOf(bearer, goal) {
  const judge = judgeOf(bearer, goal);
  const capWith = (sets) => judge?.read(judge.start(sets), sets).autoCap;
  const bare = capWith([]);
  const usual = capWith([["BlizzardStrayer", 4]]);
  if (bare === void 0 || usual === void 0)
    return void 0;
  const cap = Math.max(0, Math.round(bare) - FROZEN_CRIT);
  return cap < Math.round(usual) ? cap || void 0 : void 0;
}
function buildGoals(account, gear, characterKey, { expected }) {
  const each = gearable(account, gear).find(({ character: character2 }) => character2.key === characterKey);
  if (!each)
    return { entries: [], builds: {} };
  const { character, weapon, wielder } = each;
  const pool = account.artifacts.filter(({ location }) => location === "" || location === wielder);
  const wanted = { ...bearerOf(account, each, expected), pool };
  const builds = buildsOf(gear, characterKey).flatMap((build) => {
    const goal = goalOf(character, build);
    const need = buildNeed(build);
    const found = suggestGear(wanted, need, goal, true);
    const reading = found?.closest ?? found?.next ?? found?.now;
    if (!reading)
      return [];
    const { entry, autoCap } = reading;
    const read = found?.nearest ?? found?.picks;
    const frozenCap = freezes(need, read) ? frozenCapOf(wanted, goal) : void 0;
    return [[build.id, { entry, autoCap, frozenCap }]];
  });
  const entries = battleOf(character, weapon, [])?.entries ?? [];
  return { entries: entries.map(({ title }) => title), builds: Object.fromEntries(builds) };
}
export {
  buildGoals,
  gearOne,
  teamGear
};
