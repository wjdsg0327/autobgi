// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的展示和计算规则，来源与许可见上级 LICENSE。
import { activities as data } from "./gameData.js";
const ACTIVITY_GROUPS = [
  "limited",
  "gcg",
  "challenge",
  "quest",
  "trial",
  "banner",
  "notice"
];
const table = data.activities;
const CHALLENGES = /* @__PURE__ */ new Set(["LEY_LINE_CHALLENGE", "SAVE_TEYVAT", "WEEK_ACTIVE"]);
const QUESTS = {
  MAIN_LINE_BANNER: "quest",
  QUICK_LAUNCH_BANNER: "quest",
  TRIBAL_PERSONAL_LINE_BANNER: "quest",
  LIMITED_TIME_REWARD_AREA_BANNER: "exploration",
  SANDY_LAND_BANNER: "exploration"
};
function activityGroup(type) {
  if (type === null)
    return { group: "limited" };
  const tag = QUESTS[type];
  if (tag)
    return { group: "quest", tag };
  if (type === "TRIAL_AVATAR")
    return { group: "trial" };
  if (type.startsWith("GCG_"))
    return { group: "gcg" };
  if (CHALLENGES.has(type))
    return { group: "challenge" };
  if (type.includes("BANNER"))
    return { group: "banner" };
  return { group: "limited" };
}
function activity(id) {
  const entry = Object.hasOwn(table, String(id)) ? table[String(id)] : void 0;
  const type = entry?.type ?? null;
  return { name: entry?.name || null, type, ...activityGroup(type) };
}
export {
  ACTIVITY_GROUPS,
  activity,
  activityGroup
};
