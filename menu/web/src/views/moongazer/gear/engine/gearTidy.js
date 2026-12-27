// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：整理判定与评分达标概率。许可见 ../../upstream/LICENSE。
import { GRADE_NAMES, gradeFloor, gradeOf } from "./artifactMark.js";
import { chanceAbove, upgradesLeft, wearers } from "./artifactValue.js";
import { isSeed } from "./gearSeeds.js";
const KEEP_GRADES = ["ACE", "SSS", "SS", "S", "A"];
const KEEP_CHANCES = [0.05, 0.1, 0.2, 0.3];
function idsOf(artifacts) {
  const places = new Map(artifacts.map((artifact, place) => [artifact, `#${place}`]));
  return (artifact) => artifact.guid ?? places.get(artifact);
}
function verdictOf({ artifact, mark, used = [], hope, reach, value, by }, { grade, chance }) {
  const kept = (reason) => ({ keep: true, reason });
  if (mark === "keep")
    return kept({ kind: "kept" });
  if (mark === "drop")
    return { keep: false, reason: { kind: "dropped" } };
  if (artifact.location !== "")
    return kept({ kind: "worn", by: artifact.location });
  if (artifact.astralMark)
    return kept({ kind: "star" });
  if (artifact.elixirCrafted)
    return kept({ kind: "elixir" });
  if (used.length > 0)
    return kept({ kind: "used", by: used });
  if (hope)
    return kept({ kind: "seed", ...hope });
  if (upgradesLeft(artifact) === 0) {
    const own = gradeOf(value);
    return {
      keep: GRADE_NAMES.indexOf(own) <= GRADE_NAMES.indexOf(grade),
      reason: { kind: "grade", grade: own, by }
    };
  }
  const odds = reach?.chance ?? 0;
  return { keep: odds >= chance, reason: { kind: "reach", chance: odds, by: reach?.by ?? by } };
}
const TIDY_GROUPS = ["lock", "unlock", "drop", "feed", "all"];
function lockChange({ artifact, keep }) {
  const { lock, location, astralMark } = artifact;
  if (keep)
    return lock ? void 0 : "lock";
  return lock && location === "" && !astralMark ? "unlock" : void 0;
}
function isInGroup(group, judged) {
  const { artifact, mark, keep } = judged;
  if (group === "all")
    return true;
  if (group === "drop")
    return mark === "drop";
  if (group === "feed")
    return !keep && !artifact.lock && artifact.location === "";
  return lockChange(judged) === group;
}
function openedOf(rows, visible, picked, listed) {
  const among = picked?.listed === listed ? rows : visible;
  return among.find(({ id }) => id === picked?.id) ?? visible[0];
}
function hopesOf(found, least) {
  const hopes = /* @__PURE__ */ new Map();
  for (const { character, slots } of found) {
    for (const seed of slots.flatMap(({ seeds }) => seeds)) {
      const { artifact, chance } = seed;
      if (!isSeed(seed, least))
        continue;
      const hope = { by: character, chance, together: chance < least };
      const best = hopes.get(artifact);
      if (!best || hope.chance > best.chance)
        hopes.set(artifact, hope);
    }
  }
  return hopes;
}
function reachOf(account, weights, characterKeys, grade) {
  const floor = gradeFloor(grade) - 1e-6;
  const counted = wearers(account, weights).filter(
    ({ character }) => characterKeys.includes(character.key)
  );
  return account.artifacts.flatMap((artifact, place) => {
    if (artifact.rarity !== 5 || upgradesLeft(artifact) === 0)
      return [];
    let best;
    for (const { character, scorer } of counted) {
      const chance = chanceAbove(scorer, artifact, floor);
      if (chance > (best?.chance ?? 0))
        best = { by: character.key, chance };
    }
    return best ? [[place, best]] : [];
  });
}
export {
  KEEP_CHANCES,
  KEEP_GRADES,
  TIDY_GROUPS,
  hopesOf,
  idsOf,
  isInGroup,
  lockChange,
  openedOf,
  reachOf,
  verdictOf
};
