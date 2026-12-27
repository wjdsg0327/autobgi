// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：强化候选筛选与结果封装。许可见 ../../upstream/LICENSE。
import { placesOf } from "./gearTeam.js";
const CHANCES = [0.02, 0.05, 0.1, 0.2];
const STOPPED = 2;
const isSeed = ({ chance, together }, least) => chance >= least || !!together;
function bySeed(a, b) {
  const worth = (seed, of) => seed.chance * (seed.gain?.[of] ?? 0);
  return worth(b, "recharge") - worth(a, "recharge") || worth(b, "by") - worth(a, "by");
}
function seedList({ seeds }, least) {
  const likely = seeds.filter((seed) => seed.chance >= least).sort(bySeed);
  const along = seeds.filter((seed) => seed.chance < least && seed.together);
  const stopped = seeds.filter((seed) => !isSeed(seed, least) && seed.artifact.level > 0 && !seed.artifact.elixirCrafted).sort((a, b) => b.artifact.level - a.artifact.level).slice(0, STOPPED);
  return {
    seeds: [...likely, ...along],
    stopped,
    below: seeds.length - likely.length - along.length
  };
}
const seedCount = ({ slots }, least) => slots.reduce((count, { seeds }) => count + seeds.filter((seed) => isSeed(seed, least)).length, 0);
function packSeeds(found, artifacts) {
  const { place } = placesOf(artifacts);
  return {
    ...found,
    five: found.five.map(place),
    slots: found.slots.map((slot) => ({
      ...slot,
      current: place(slot.current),
      seeds: slot.seeds.map((seed) => ({ ...seed, artifact: place(seed.artifact) }))
    }))
  };
}
function unpackSeeds(packed, artifacts) {
  return {
    ...packed,
    five: packed.five.flatMap((place) => artifacts[place] ?? []),
    slots: packed.slots.flatMap((slot) => {
      const current = artifacts[slot.current];
      const seeds = slot.seeds.flatMap((seed) => {
        const artifact = artifacts[seed.artifact];
        return artifact ? [{ ...seed, artifact }] : [];
      });
      return current ? [{ ...slot, current, seeds }] : [];
    })
  };
}
export {
  CHANCES,
  isSeed,
  packSeeds,
  seedCount,
  seedList,
  unpackSeeds
};
