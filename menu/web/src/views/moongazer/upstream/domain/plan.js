// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import { talentLevels } from "./builds.js";
import { convertedBy, convertShort } from "./convert.js";
import { customNeed, familyOptions, unknownSlot } from "./customCharacter.js";
import {
  customWeaponNeed,
  weaponFamilyOptions
} from "./customWeapon.js";
import { lookup, materialData, weaponData } from "./names.js";
import { DEFAULTS } from "./planDefaults.js";
import {
  allocate,
  characterCaps,
  characterNeed,
  combineSteps,
  combiningMora,
  compareStages,
  covers,
  defaultOrder,
  isExp,
  lowerTier,
  START,
  stageStep,
  TALENTS,
  weaponCaps,
  weaponNeed
} from "./planner.js";
const FOCUSES = ["important", "ready"];
const EMPTY_PLAN = { goals: [], focus: "important", defaults: DEFAULTS };
// 实际武器和自定义武器共用武器规划规则。
function isWeaponGoal(goal) {
  return goal.kind === "weapon" || goal.kind === "customWeapon";
}
const MORA_PASSIVES = [
  { key: "RaidenShogun", types: ["sword", "polearm"] },
  { key: "Wanderer", types: ["bow", "catalyst"] }
];
// 优先按 guid 识别武器，旧导出文件按装备者和副本序号匹配。
function findWeapon(account, goal) {
  if (goal.guid && account.weapons.some((w) => w.guid)) {
    return account.weapons.find((w) => w.guid === goal.guid);
  }
  if (goal.wielder === void 0)
    return void 0;
  const copies = account.weapons.filter((w) => w.key === goal.key && w.location === goal.wielder);
  return copies[goal.copy ?? 0];
}
// 区分武器的具体实例，避免重复添加已规划的同一把武器。
function weaponPlanned(plan, account, pick) {
  const goals = claimWeapons(plan.goals, account).filter((goal) => goal.kind === "weapon");
  if (pick.guid === void 0 && pick.wielder === void 0) {
    return goals.some((g) => g.key === pick.key && !g.guid && g.wielder === void 0);
  }
  const own = findWeapon(account, pick);
  return own !== void 0 && goals.some((g) => findWeapon(account, g) === own);
}
// 用游戏实例编号或旧快照的装备者、副本序号描述同一把武器。
function weaponPick(account, weapon) {
  const copies = account.weapons.filter(w => w.key === weapon.key && w.location === weapon.location);
  return { key: weapon.key, guid: weapon.guid, wielder: weapon.location, copy: copies.indexOf(weapon) };
}
// 已绑定的目标优先占用实物，包含停用目标，防止同一把武器被再次认领。
function plannedWeapons(goals, account) {
  return new Set(goals.flatMap(g => (g.kind === "weapon" && findWeapon(account, g)) || []));
}
// 空余副本先按等级、再按突破降序排列；排序不改变账号原始数据。
function freeCopies(account, key, used) {
  return account.weapons.filter(w => w.key === key && !used.has(w))
    .sort((a, b) => b.level - a.level || b.ascension - a.ascension);
}
// 没有实例标识的目标临时对应空余副本，历史快照也可据此正确显示。
function claimWeapons(goals, account) {
  const unclaimed = g => g.kind === "weapon" && g.guid === undefined && g.wielder === undefined;
  if (!goals.some(unclaimed)) return goals;
  const used = plannedWeapons(goals, account);
  return goals.map(goal => {
    const [weapon] = unclaimed(goal) ? freeCopies(account, goal.key, used) : [];
    if (!weapon) return goal;
    used.add(weapon);
    return { ...goal, ...weaponPick(account, weapon) };
  });
}
// 仅持久化有 guid 的新认领；调用方还必须确认当前为最新有效快照。
function withClaims(plan, account) {
  const claimed = claimWeapons(plan.goals, account);
  const goals = plan.goals.map((goal, i) => claimed[i]?.kind === "weapon" && claimed[i].guid ? claimed[i] : goal);
  return goals.some((goal, i) => goal !== plan.goals[i]) ? { ...plan, goals } : plan;
}
// 把账号等级字段转换为规划使用的等级与突破阶段。
function stageOf(item) {
  return { level: item.level, phase: item.ascension };
}
// 旅行者各元素共用等级，未导出的元素天赋按初始等级处理。
function characterFrom(account, key) {
  const own = account.characters.find((c) => c.key === key);
  if (own)
    return [{ stage: stageOf(own), talents: { ...own.talent } }, "owned"];
  const traveler = key.startsWith("Traveler") ? account.characters.find((c) => c.key.startsWith("Traveler")) : void 0;
  return traveler ? [{ ...START, stage: stageOf(traveler) }, "otherElement"] : [START, "unowned"];
}
// 从命座加成计算显示天赋，材料需求仍按基础天赋等级计算。
function talentBonus(account, goal) {
  const own = goal.kind === "character" && account.characters.find((c) => c.key === goal.key);
  const levels = own ? talentLevels(own) : void 0;
  const bonus = (talent) => levels ? levels[talent].total - levels[talent].base : 0;
  return { auto: bonus("auto"), skill: bonus("skill"), burst: bonus("burst") };
}
// 已丢失的拥有武器保留缺失状态，未拥有目标从初始等级计算。
function weaponFrom(account, goal) {
  const own = findWeapon(account, goal);
  if (own)
    return [stageOf(own), "owned", own.location];
  const owned = goal.guid !== void 0 || goal.wielder !== void 0;
  return [START.stage, owned ? "missing" : "unowned"];
}
// 为四类目标统一提供当前培养进度和拥有状态。
function startOf(account, goal) {
  if (goal.kind === "custom" || goal.kind === "customWeapon")
    return [START, "custom"];
  if (goal.kind === "character")
    return characterFrom(account, goal.key);
  const [stage, standing, wielder] = weaponFrom(account, goal);
  return [{ ...START, stage }, standing, wielder];
}
// 武器只包含等级目标，角色同时保留各项天赋目标。
function targetOf(goal, from) {
  return isWeaponGoal(goal) ? { ...from, stage: goal.to } : goal.to;
}
// 根据目标种类和武器星级选择实际等级上限。
function capsOf(goal) {
  if (goal.kind === "weapon")
    return weaponCaps(rarityOf(goal.key));
  return goal.kind === "customWeapon" ? weaponCaps(goal.rarity) : characterCaps();
}
// 拥有对应角色时应用武器突破摩拉减半的固有天赋。
function moraDiscountOf(goal, account) {
  const type = goal.kind === "weapon" ? weaponData(goal.key).type : goal.kind === "customWeapon" ? goal.type : void 0;
  const passive = MORA_PASSIVES.find((p) => p.types.some((t) => t === type));
  return passive && account.characters.some((c) => c.key === passive.key) ? passive.key : void 0;
}
// 按目标类型汇总培养材料，并应用武器经验活动和摩拉优惠。
function needOf(goal, from, to, discount) {
  if (isWeaponGoal(goal)) {
    const terms = { halfMora: discount !== void 0, expBoost: goal.expBoost };
    if (goal.kind === "weapon") {
      return weaponNeed(goal.key, rarityOf(goal.key), from.stage, to.stage, terms);
    }
    return customWeaponNeed(goal.rarity, goal.slots, from.stage, to.stage, terms);
  }
  if (goal.kind === "custom")
    return customNeed(goal.slots, from, to);
  return characterNeed(goal.key, from, to);
}
// 缺少自定义重要度时使用角色默认顺序。
function talentOrder(goal) {
  return goal.order ?? (goal.kind === "custom" ? [...TALENTS] : defaultOrder(goal.key));
}
// 只计算下一次升级、突破或天赋提升的材料。
function stepCost(card, step) {
  const { goal, from, moraDiscount } = card;
  const to = step.kind === "talent" ? { ...from, talents: { ...from.talents, [step.talent]: step.to } } : { ...from, stage: step.to };
  return needOf(goal, from, to, moraDiscount);
}
// 先完成等级目标，再按重要度或材料充足规则推荐天赋。
function nextSteps(card, base, focus) {
  const { goal, from, caps, lines } = card;
  const covered = (step2) => covers(lines, stepCost(card, step2));
  const step = stageStep(from.stage, targetOf(goal, from).stage, caps);
  if (step && compareStages(from.stage, base) < 0)
    return [];
  if (step)
    return covered(step) ? [step] : [];
  if (isWeaponGoal(goal))
    return [];
  const open = talentOrder(goal).filter((t) => from.talents[t] < goal.to.talents[t]);
  const candidates = focus === "important" ? open.slice(0, 1) : open;
  return candidates.map((talent) => ({ kind: "talent", talent, to: from.talents[talent] + 1 })).filter(covered);
}
// 按卡片顺序分配背包材料，旅行者重复目标只计算一次共享等级。
function planCards(plan, account, bag) {
  let traveler;
  const partial = claimWeapons(plan.goals, account).map((goal) => {
    const [from, standing, wielder] = startOf(account, goal);
    const to = targetOf(goal, from);
    const caps = capsOf(goal);
    const off = goal.off === true;
    const shared = goal.kind === "character" && goal.key.startsWith("Traveler");
    const base = shared && traveler && compareStages(traveler, from.stage) > 0 ? { ...from, stage: traveler } : from;
    if (shared && !off && compareStages(to.stage, base.stage) > 0)
      traveler = to.stage;
    const moraDiscount = moraDiscountOf(goal, account);
    const stageOnly = needOf(goal, base, { ...base, stage: to.stage }, moraDiscount);
    const need = needOf(goal, base, to, moraDiscount);
    const stageKeys = new Set(stageOnly.keys());
    const stageMora = stageOnly.get("Mora") ?? 0;
    const bonus = talentBonus(account, goal);
    const card = {
      ...{ goal, standing, from, caps, need, stageKeys, stageMora },
      ...{ wielder, moraDiscount, bonus, off }
    };
    return { card, base: base.stage, reached: compareStages(from.stage, to.stage) >= 0 };
  });
  const allLines = convertShort(
    allocate(
      partial.map(({ card }) => card.off ? /* @__PURE__ */ new Map() : card.need),
      bag
    ),
    bag,
    plan.convert ?? []
  );
  return partial.map(({ card, base, reached }, i) => {
    const lines = allLines[i] ?? [];
    const stageKeys = new Set(card.stageKeys);
    for (const { key, converted } of lines) {
      if (converted && stageKeys.has(key))
        stageKeys.add(converted.cost);
    }
    const done = !card.off && reached && card.need.size === 0;
    const worked = { ...card, stageKeys, lines, done };
    const steps = worked.done || card.off ? [] : nextSteps(worked, base, plan.focus);
    return { ...worked, steps };
  });
}
// 将升级与合成消耗的摩拉分别归入突破和天赋材料。
function splitMora(card) {
  const mora = card.lines.find((l) => l.key === "Mora");
  if (!mora)
    return { ascension: void 0, talents: void 0 };
  const combined = card.lines.filter((l) => card.stageKeys.has(l.key)).reduce((sum, l) => sum + combiningMora(l), 0);
  const need = Math.min(mora.need, card.stageMora + combined);
  const have = Math.min(mora.have, need);
  const part = (need2, have2) => need2 > 0 ? { ...mora, need: need2, have: have2, made: 0, used: /* @__PURE__ */ new Map() } : void 0;
  return { ascension: part(need, have), talents: part(mora.need - need, mora.have - have) };
}
// 自定义目标保留名称，真实角色和武器使用本地图鉴名称。
function goalName(goal) {
  if (goal.kind === "custom" || goal.kind === "customWeapon")
    return goal.name;
  return lookup(goal.kind === "weapon" ? "weapons" : "characters", goal.key).name;
}
// 合并多目标的同一条合成链并保留从低阶到高阶的顺序。
function addSteps(key, steps, more) {
  const byTarget = new Map(steps.map((step) => [step.to, { ...step }]));
  for (const step of more) {
    const same = byTarget.get(step.to);
    if (same) {
      same.count += step.count;
      same.made += step.made;
    } else
      byTarget.set(step.to, { ...step });
  }
  const chain = [];
  for (let item = key; item !== void 0; item = lowerTier(item)) {
    const step = byTarget.get(item);
    if (step)
      chain.push(step);
  }
  return chain.reverse();
}
// 累计转换数量、来源材料和转换道具消耗。
function addConversion(conversion, more) {
  if (!conversion)
    return { ...more, from: new Map(more.from) };
  const from = new Map(conversion.from);
  for (const [key, count] of more.from)
    from.set(key, (from.get(key) ?? 0) + count);
  return {
    count: conversion.count + more.count,
    from,
    cost: conversion.cost,
    paid: conversion.paid + more.paid
  };
}
// 汇总所有目标的材料，同时保留对应目标和其他用途的占用数量。
function materialTotals(cards) {
  const totals = /* @__PURE__ */ new Map();
  for (const card of cards) {
    for (const line of card.lines) {
      const total = totals.get(line.key) ?? {
        key: line.key,
        need: 0,
        have: 0,
        made: 0,
        converted: 0,
        spentElsewhere: 0,
        goals: []
      };
      total.need += line.need;
      total.have += line.have;
      total.made += line.made;
      total.converted += line.converted?.count ?? 0;
      total.goals.push(card.goal);
      const steps = combineSteps(line);
      if (steps.length > 0)
        total.steps = addSteps(line.key, total.steps ?? [], steps);
      if (line.converted)
        total.conversion = addConversion(total.conversion, line.converted);
      totals.set(line.key, total);
    }
  }
  for (const card of cards) {
    for (const { used, converted } of card.lines) {
      for (const [key, count] of [...used, ...converted?.from ?? []]) {
        const total = totals.get(key);
        if (total)
          total.spentElsewhere += count;
      }
    }
  }
  return totals;
}
const MORA_EXP_GROUP = "moraExp";
const SPECIALTY_GROUP = "specialty";
const WORLD_BOSS_GROUP = "worldBoss";
const WEEKLY_BOSS_GROUP = "weeklyBoss";
const WORLD_BOSS = new Set(familyOptions("boss").flat());
const WEEKLY_BOSS = new Set(familyOptions("weekly").flat());
// 未知材料按同类首个系列确定汇总分组。
function knownLike(key) {
  const unknown = unknownSlot(key);
  if (!unknown)
    return key;
  const families = unknown.of === "weapon" ? weaponFamilyOptions(unknown.slot) : familyOptions(unknown.slot);
  return families[0]?.[unknown.tier] ?? families[0]?.at(-1) ?? key;
}
// 将材料归入摩拉经验、特产、首领或普通素材分组。
function summaryGroup(key) {
  const known = convertedBy(key) ?? knownLike(key);
  if (known === "Mora" || isExp(known))
    return MORA_EXP_GROUP;
  if (WORLD_BOSS.has(known))
    return WORLD_BOSS_GROUP;
  if (WEEKLY_BOSS.has(known))
    return WEEKLY_BOSS_GROUP;
  const data = materialData(known);
  if (data.tab === "specialty")
    return SPECIALTY_GROUP;
  return data.typeId ?? "";
}
// 恢复已保存的分组顺序，新出现的分组保持默认位置。
function orderGroups(ids, saved = []) {
  const moved = saved.filter((id) => ids.includes(id));
  let next = 0;
  return ids.map((id) => saved.includes(id) ? moved[next++] ?? id : id);
}
// 未知武器默认按五星计算等级与经验需求。
function rarityOf(key) {
  return weaponData(key).rarity ?? 5;
}
export {
  EMPTY_PLAN,
  FOCUSES,
  MORA_EXP_GROUP,
  SPECIALTY_GROUP,
  WEEKLY_BOSS_GROUP,
  WORLD_BOSS_GROUP,
  characterFrom,
  claimWeapons,
  findWeapon,
  freeCopies,
  goalName,
  isWeaponGoal,
  knownLike,
  materialTotals,
  orderGroups,
  planCards,
  plannedWeapons,
  splitMora,
  stepCost,
  summaryGroup,
  talentOrder,
  weaponPick,
  weaponPlanned,
  withClaims
};
