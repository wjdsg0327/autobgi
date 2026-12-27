// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：单人配装结果封装。许可见 ../../upstream/LICENSE。
import { BY_WEIGHTS } from "./gear.js";
import {
  placesOf,
  unpackPicks
} from "./gearTeam.js";
const NOTABLE = 0.5;
function aheadAlone(member, alone, stays) {
  const { now, next = now, kept, closest } = member;
  const among = stays ? now : next;
  if (kept || closest || among.kind === BY_WEIGHTS || alone.next.entry !== among.entry)
    return;
  if (among.short > alone.next.short + 1e-6 || among.value <= 0)
    return;
  const by = (alone.next.value / among.value - 1) * 100;
  return by >= NOTABLE ? by : void 0;
}
function packSolo(solo, artifacts) {
  const { member, tried, slots } = solo;
  const { place, pack } = placesOf(artifacts);
  return {
    ...solo,
    member: { ...member, worn: pack(member.worn), picks: member.picks && pack(member.picks) },
    tried: tried && { ...tried, picks: pack(tried.picks) },
    slots: slots.map((slot) => ({
      ...slot,
      candidates: slot.candidates.map((each) => ({ ...each, artifact: place(each.artifact) }))
    }))
  };
}
function unpackSolo(packed, artifacts) {
  const { member, tried, slots } = packed;
  const unpack = (picks) => unpackPicks(picks, artifacts);
  return {
    ...packed,
    member: { ...member, worn: unpack(member.worn), picks: member.picks && unpack(member.picks) },
    tried: tried && { ...tried, picks: unpack(tried.picks) },
    slots: slots.map((slot) => ({
      ...slot,
      candidates: slot.candidates.flatMap((each) => {
        const artifact = artifacts[each.artifact];
        return artifact ? [{ ...each, artifact }] : [];
      })
    }))
  };
}
export {
  aheadAlone,
  packSolo,
  unpackSolo
};
