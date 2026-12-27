// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：背包排序和标记资格判定。许可见 ../../upstream/LICENSE。
function byGuidDown(a, b) {
  const [x, y] = [BigInt(a), BigInt(b)];
  return x > y ? -1 : x < y ? 1 : 0;
}
function lockable(artifact) {
  return artifact.rarity === 5 && artifact.guid !== void 0 && /^\d+$/.test(artifact.guid);
}
function bagOrder(artifacts) {
  return artifacts.filter(lockable).map((artifact) => artifact.guid).sort(byGuidDown);
}
function lockTargets(artifacts, picked, lock) {
  return artifacts.filter((artifact) => lockable(artifact) && picked.has(artifact.guid) && artifact.lock !== lock).map((artifact) => ({ guid: artifact.guid, lock }));
}
function starsLost(artifacts, targets) {
  const unlocked = new Set(targets.flatMap(({ guid, lock }) => lock === false ? [guid] : []));
  return artifacts.filter(({ guid, astralMark }) => astralMark && guid && unlocked.has(guid));
}
export {
  bagOrder,
  byGuidDown,
  lockTargets,
  lockable,
  starsLost
};
