// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：归一化游戏队伍和自定义队伍。许可见 ../../upstream/LICENSE。
import { wielderKey } from "./builds.js";
import { ANY, buildsOf, CURRENT, PARTY_SIZE } from "./gear.js";
import { gearable } from "./gearTeam.js";
import { pickOrder } from "./gearTiers.js";
const LEAST_MEMBERS = 2;
const isThere = (gear, key, by) => by === CURRENT || by === ANY || buildsOf(gear, key).some(({ id }) => id === by);
function partiesOf(account, gear) {
  const keyOf = new Map(gearable(account, gear).map((each) => [each.wielder, each.character.key]));
  const order = pickOrder(gear.tiers);
  const show = (party) => {
    const found = party.members.flatMap((key) => {
      const shown = keyOf.get(wielderKey(key));
      return shown === void 0 ? [] : [{ key, shown }];
    });
    const members = found.map(({ shown }) => shown);
    const [first] = members;
    if (first === void 0)
      return [];
    const main = found.find(({ key }) => key === party.main)?.shown ?? order.find((key) => members.includes(key)) ?? first;
    const builds = Object.fromEntries(
      found.flatMap(({ key, shown }) => {
        const by = Object.hasOwn(party.builds, key) ? party.builds[key] : void 0;
        return by !== void 0 && isThere(gear, shown, by) ? [[shown, by]] : [];
      })
    );
    return [{ ...party, members, main, builds }];
  };
  const game = (account.parties ?? []).flatMap(
    ({ slot, name, characters }) => show({ id: `game:${slot}`, name, members: unique(characters), builds: {} }).filter(({ members }) => members.length >= LEAST_MEMBERS).map((party) => ({ ...party, slot, current: slot === account.currentParty }))
  );
  const inUse = game.find(({ current }) => current);
  const saved = gear.parties.flatMap(show).map((party) => ({
    ...party,
    current: inUse !== void 0 && isSameParty(party, inUse)
  }));
  return {
    saved,
    game: game.filter((party) => !saved.some((other) => isSameParty(party, other)))
  };
}
const unique = (keys) => [...new Set(keys)].slice(0, PARTY_SIZE);
const isSameParty = (a, b) => a.members.length === b.members.length && a.members.every((key) => b.members.includes(key));
function gearInParty(gear, { builds }) {
  const picked = { ...gear.picked };
  for (const [key, by] of Object.entries(builds)) {
    if (by === buildsOf(gear, key)[0]?.id)
      delete picked[key];
    else
      picked[key] = by;
  }
  return { ...gear, picked };
}
export {
  gearInParty,
  partiesOf
};
