// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：评估队内分配顺序与让步损失。许可见 ../../upstream/LICENSE。
import { ANY, CURRENT } from "./gear.js";
import { heldPins } from "./gearPins.js";
import {
  gearable,
  groupOf,
  losesPieces
} from "./gearTeam.js";
import { teamGear } from "./gearTeamSearch.js";
const COUNTS_ONCE = /* @__PURE__ */ new Set([
  "DeepwoodMemories",
  "NoblesseOblige",
  "TenacityOfTheMillelith",
  "Instructor",
  "ScrollOfTheHeroOfCinderCity",
  "CelestialGift",
  "HeartOfTheFurnace",
  "SilkenMoonsSerenade",
  "SongOfDaysPast",
  "OceanHuedClam"
]);
const MOST_FOR_OTHERS = 3;
const SAME = 1e-6;
const costOf = ({ by = 0, rolls }) => by + rolls;
const lossesOf = ({ losses }, main) => Object.entries(losses).flatMap(([key, loss]) => key === main ? [] : [loss]);
const sum = (values) => values.reduce((total, value) => total + value, 0);
function cheapest(tried, main) {
  const costs = tried.map((each) => {
    const own = each.losses[main];
    return [
      Object.values(each.losses).filter(({ broken }) => broken).length,
      sum(lossesOf(each, main).map(costOf)),
      own ? costOf(own) : 0
    ];
  });
  let best = 0;
  for (const [at, cost] of costs.entries()) {
    const differs = cost.map((value, i) => value - (costs[best]?.[i] ?? 0));
    if ((differs.find((value) => Math.abs(value) > SAME) ?? 0) < 0)
      best = at;
  }
  return tried[best];
}
function pickedOrder(tried, main) {
  const mainFirst = cheapest(
    tried.filter(({ order }) => order[0] === main),
    main
  );
  const allowed = tried.filter(({ losses }) => {
    const { by = 0, rolls = 0, broken = false } = losses[main] ?? {};
    return !broken && rolls <= SAME && by <= MOST_FOR_OTHERS;
  });
  return { picked: cheapest(allowed, main) ?? mainFirst, mainFirst };
}
function ordersOf(keys) {
  if (keys.length < 2)
    return [[...keys]];
  return keys.flatMap((key, at) => ordersOf(keys.toSpliced(at, 1)).map((rest) => [key, ...rest]));
}
function outcomeOf(member, { givenTo }) {
  const { kept, now, next, worn, picks } = member;
  const stays = kept || groupOf(member, losesPieces(member, givenTo)) === "stay";
  return { reading: stays ? now : next ?? now, five: stays ? worn : picks ?? worn };
}
const makesBuild = ({ short, by }) => !short || by !== ANY && by !== CURRENT;
function lossOf(alone, member, team) {
  const { reading } = outcomeOf(member, team);
  const from = alone.reading;
  const isSame = reading.entry === from.entry;
  const rolls = Math.max(0, reading.short - from.short);
  const isShort = rolls > SAME;
  return {
    ...isSame && {
      by: from.value > 0 ? Math.max(0, (1 - reading.value / from.value) * 100) : 0
    },
    rolls: isShort ? rolls : 0,
    recharge: isShort ? from.stats.enerRech_ - reading.stats.enerRech_ : 0,
    broken: !isSame || makesBuild(alone.member) && !makesBuild(member) || !!member.closest && !alone.member.closest
  };
}
function partyGear(account, gear, { members, main }, { expected }) {
  const all = gearable(account, gear);
  const own = all.filter(({ character }) => members.includes(character.key));
  const wielders = new Set(own.map(({ wielder }) => wielder));
  const keyOf = new Map(all.map(({ wielder, character }) => [wielder, character.key]));
  const promised = /* @__PURE__ */ new Map();
  for (const [wielder, pieces] of heldPins(gear, account)) {
    const key = keyOf.get(wielder);
    if (key !== void 0)
      for (const piece of pieces)
        promised.set(piece, key);
  }
  for (const { character, worn } of own) {
    if (gear.kept.includes(character.key))
      for (const piece of worn)
        promised.set(piece, character.key);
  }
  const artifacts = account.artifacts.filter(
    (piece) => piece.location === "" || wielders.has(piece.location) || members.includes(promised.get(piece) ?? "")
  );
  const wielderOf = new Map(own.map(({ wielder, character }) => [character.key, wielder]));
  const go = (order) => {
    const theirs = order.map((key) => wielderOf.get(key));
    const isLeft = (piece) => order.includes(promised.get(piece) ?? "") || theirs.includes(piece.location);
    return teamGear(
      {
        ...account,
        artifacts: artifacts.filter((piece) => !promised.has(piece) || isLeft(piece)),
        characters: account.characters.filter(({ key }) => order.includes(key))
      },
      { ...gear, tiers: order.map((key) => [key]) },
      { fromOthers: true, expected },
      promised
    );
  };
  const alone = new Map(
    own.flatMap(({ character }) => {
      const team = go([character.key]);
      const [member] = team.members;
      return member ? [[character.key, { member, ...outcomeOf(member, team) }]] : [];
    })
  );
  if (alone.size < 2)
    return void 0;
  const inTurn = [main, ...members.filter((key) => key !== main)].filter((key) => alone.has(key));
  const lead = inTurn[0] ?? main;
  const tried = ordersOf(inTurn).map((order) => {
    const team = go(order);
    const losses = Object.fromEntries(
      team.members.flatMap((member) => {
        const before = alone.get(member.character.key);
        return before ? [[member.character.key, lossOf(before, member, team)]] : [];
      })
    );
    return { order, team, losses };
  });
  const { picked, mainFirst } = pickedOrder(tried, lead);
  if (!picked || !mainFirst)
    return void 0;
  const restOf = (each) => sum(lossesOf(each, lead).map(({ by = 0 }) => by));
  return {
    members,
    team: picked.team,
    losses: picked.losses,
    rest: restOf(picked),
    restBehindMain: restOf(mainFirst),
    doubled: doubledIn(picked.team)
  };
}
function doubledIn(team) {
  const wearing = /* @__PURE__ */ new Map();
  for (const member of team.members) {
    const { five } = outcomeOf(member, team);
    const counts = /* @__PURE__ */ new Map();
    for (const { artifact } of five) {
      counts.set(artifact.setKey, (counts.get(artifact.setKey) ?? 0) + 1);
    }
    for (const [set, count] of counts) {
      if (count < 4 || !COUNTS_ONCE.has(set))
        continue;
      wearing.set(set, [...wearing.get(set) ?? [], member.character.key]);
    }
  }
  return [...wearing].flatMap(
    ([set, characterKeys]) => characterKeys.length > 1 ? [{ set, characterKeys }] : []
  );
}
export {
  partyGear,
  pickedOrder
};
