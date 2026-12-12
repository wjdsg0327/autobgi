// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import { planner as data, wishes } from "./gameData.js";
import { gameDay, gameDayStart, gameWeekday, nextDailyReset } from "./gameTime.js";
const TALENTS = ["auto", "skill", "burst"];
const CHARACTER_EXP = "exp:character";
const WEAPON_EXP = "exp:weapon";
const MORA_PER_EXP = { [CHARACTER_EXP]: 0.2, [WEAPON_EXP]: 0.1 };
const table = data;
// 只接受当前资料中存在培养成本的角色和武器。
function isPlannable(kind, key) {
  return key in (kind === "character" ? table.characters : table.weapons);
}
// 列出当前版本允许添加到规划的全部目标。
function plannableKeys(kind) {
  return Object.keys(kind === "character" ? table.characters : table.weapons);
}
// 使用角色培养重要度，缺少资料时采用默认天赋顺序。
function defaultOrder(key) {
  const order = table.characters[key]?.order ?? [];
  return order.length === 3 ? order : [...TALENTS];
}
// 读取当前版本各突破阶段的角色等级上限。
function characterCaps() {
  return table.characterCaps;
}
// 按武器星级取得等级上限，兼容缺少该星级资料的情况。
function weaponCaps(rarity) {
  return table.weaponCaps[rarity] ?? table.characterCaps;
}
// 根据当前突破阶段计算允许提升的最高天赋等级。
function talentCap(phase) {
  return table.talentAscension.findLastIndex((need) => need <= phase) + 1;
}
// 读取指定天赋等级需要的最低突破阶段。
function talentPhase(level) {
  return table.talentAscension[level - 1] ?? 0;
}
// 列出可选择的等级节点，同时保留突破前后的同级节点。
function stages(caps) {
  const out = [{ level: 1, phase: 0 }];
  caps.forEach((cap, phase) => {
    out.push({ level: cap, phase });
    if (phase < caps.length - 1)
      out.push({ level: cap, phase: phase + 1 });
  });
  return out;
}
// 先比较突破阶段，再比较阶段内等级。
function compareStages(a, b) {
  return a.phase - b.phase || a.level - b.level;
}
// 识别已经突破但还未继续升级的等级节点。
function waitsToLevel(stage, caps) {
  return stage.phase > 0 && stage.level === caps[stage.phase - 1];
}
// 计算指定突破阶段的最低等级节点。
function stageAt(phase, caps) {
  return { level: phase === 0 ? 1 : caps[phase - 1] ?? 1, phase };
}
// 累加材料成本，允许成本表中省略未消耗的材料。
function add(need, cost) {
  for (const [key, count = 0] of Object.entries(cost ?? {})) {
    need.set(key, (need.get(key) ?? 0) + count);
  }
}
// 经验需求同时增加对应升级摩拉，摩拉消耗向上取整。
function addExp(need, key, exp) {
  if (exp <= 0)
    return;
  need.set(key, (need.get(key) ?? 0) + exp);
  need.set("Mora", (need.get("Mora") ?? 0) + Math.ceil(exp * MORA_PER_EXP[key]));
}
// 累计起始等级到目标等级之间所需经验。
function expBetween(list, from, to) {
  let sum = 0;
  for (let level = from; level < to; level++)
    sum += list[level - 1] ?? 0;
  return sum;
}
// 累计各次突破与升级经验，并应用活动经验倍率。
function stageNeed(need, ascension, exp, expKey, from, to, boost = 1) {
  if (compareStages(from, to) >= 0)
    return;
  for (let phase = from.phase + 1; phase <= to.phase; phase++)
    add(need, ascension?.[phase - 1]);
  addExp(need, expKey, Math.ceil(expBetween(exp, from.level, to.level) / boost));
}
// 按基础天赋等级逐级累计升级材料。
function talentNeed(need, list, from, to) {
  for (let level = from + 1; level <= to; level++)
    add(need, list?.[level - 2]);
}
// 合并角色等级突破和三项天赋的全部培养需求。
function raiseNeed(ascension, talents, from, to) {
  const need = /* @__PURE__ */ new Map();
  stageNeed(need, ascension, table.characterExp, CHARACTER_EXP, from.stage, to.stage);
  TALENTS.forEach((talent, i) => {
    talentNeed(need, talents[i], from.talents[talent], to.talents[talent]);
  });
  return need;
}
// 根据角色索引读取对应的突破和天赋成本表。
function characterNeed(key, from, to) {
  const entry = table.characters[key];
  if (!entry)
    return /* @__PURE__ */ new Map();
  const talents = entry.talents.map((at) => table.costs[at]);
  return raiseNeed(table.costs[entry.ascension], talents, from, to);
}
// 读取实际武器突破成本，并按星级计算升级经验。
function weaponNeed(key, rarity, from, to, terms = {}) {
  const entry = table.weapons[key];
  return entry ? raiseWeaponNeed(table.costs[entry.ascension], rarity, from, to, terms) : /* @__PURE__ */ new Map();
}
// 固有天赋只减免武器突破摩拉，其他材料保持原成本。
function halveMora(cost) {
  return cost.Mora === void 0 ? cost : { ...cost, Mora: Math.ceil(cost.Mora / 2) };
}
// 为实际武器和自定义武器统一计算培养需求。
function raiseWeaponNeed(ascension, rarity, from, to, terms = {}) {
  const need = /* @__PURE__ */ new Map();
  const costs = terms.halfMora ? ascension?.map(halveMora) : ascension;
  const exp = table.weaponExp[rarity] ?? [];
  stageNeed(need, costs, exp, WEAPON_EXP, from, to, terms.expBoost ? 1.5 : 1);
  return need;
}
// 将等级目标拆成下一次升级或突破操作。
function stageStep(from, to, caps) {
  if (compareStages(from, to) >= 0)
    return void 0;
  if (from.level >= (caps[from.phase] ?? 0)) {
    return { kind: "ascend", to: { level: from.level, phase: from.phase + 1 } };
  }
  const level = to.phase === from.phase ? to.level : caps[from.phase] ?? from.level;
  return { kind: "level", to: { level, phase: from.phase } };
}
// 将经验折算成最高档经验书或矿石供界面展示。
function expUnit(key) {
  const items = key === CHARACTER_EXP ? table.characterExpItems : table.weaponExpItems;
  if (key !== CHARACTER_EXP && key !== WEAPON_EXP)
    return void 0;
  const [item, exp] = Object.entries(items).toSorted(([, a], [, b]) => b - a)[0] ?? [];
  return item === void 0 || exp === void 0 ? void 0 : { item, exp };
}
// 识别规划内部汇总的角色与武器经验材料。
function isExp(key) {
  return key === CHARACTER_EXP || key === WEAPON_EXP;
}
// 按合成链深度确定材料阶数。
function tierOf(key) {
  return depth(key);
}
// 汇总各种经验书和矿石的经验值，其他材料保持原数量。
function plannerBag(materials) {
  const bag = new Map(materials);
  const pool = (items) => Object.entries(items).reduce((sum, [key, exp]) => sum + (materials.get(key) ?? 0) * exp, 0);
  bag.set(CHARACTER_EXP, pool(table.characterExpItems));
  bag.set(WEAPON_EXP, pool(table.weaponExpItems));
  return bag;
}
// 查询可以合成当前材料的低一阶素材。
function lowerTier(key) {
  return table.combine[key];
}
// 沿合成链递归计算材料所处阶数。
function depth(key) {
  const lower = table.combine[key];
  return lower === void 0 ? 0 : depth(lower) + 1;
}
// 计算剩余低阶材料递归合成后最多可得的数量。
function makeable(key, left) {
  const lower = table.combine[key];
  if (lower === void 0)
    return 0;
  return Math.floor(((left.get(lower) ?? 0) + makeable(lower, left)) / 3);
}
// 计算合成所占用的低阶材料及每一阶消耗的摩拉。
function combining(key, count, left) {
  const used = /* @__PURE__ */ new Map();
  let mora = 0;
  for (let item = key, n = count; n > 0; ) {
    const lower = table.combine[item];
    if (lower === void 0)
      break;
    mora += n * (table.combineMora[item] ?? 0);
    const taken = Math.min(left.get(lower) ?? 0, n * 3);
    if (taken > 0)
      used.set(lower, taken);
    n = n * 3 - taken;
    item = lower;
  }
  return { used, mora };
}
// 根据实际合成步骤重新汇总该材料行的合成摩拉。
function combiningMora(line) {
  return combineSteps(line).reduce(
    (sum, step) => sum + step.made * (table.combineMora[step.to] ?? 0),
    0
  );
}
// 将材料合成结果还原为低阶到高阶的操作步骤。
function combineSteps(line) {
  const steps = [];
  for (let item = line.key, n = line.made; n > 0; ) {
    const lower = table.combine[item];
    if (lower === void 0)
      break;
    steps.push({ from: lower, count: n * 3, to: item, made: n });
    n = n * 3 - (line.used.get(lower) ?? 0);
    item = lower;
  }
  return steps.reverse();
}
// 按目标顺序分配材料，缺口尝试合成并累计实际合成摩拉。
function allocate(needs, bag) {
  const left = new Map(bag);
  return needs.map((need) => {
    const lines = [...need].map(([key, count]) => {
      const held = left.get(key) ?? 0;
      const have = Math.min(count, held);
      left.set(key, held - have);
      return { key, need: count, have, made: 0, bag: held, used: /* @__PURE__ */ new Map() };
    });
    for (const line of lines.toSorted((a, b) => depth(a.key) - depth(b.key))) {
      const made = Math.min(line.need - line.have, makeable(line.key, left));
      if (made <= 0)
        continue;
      const { used, mora } = combining(line.key, made, left);
      for (const [key, count] of used)
        left.set(key, (left.get(key) ?? 0) - count);
      line.have += made;
      line.made = made;
      line.used = used;
      let moraLine = lines.find((l) => l.key === "Mora");
      if (!moraLine) {
        moraLine = {
          key: "Mora",
          need: 0,
          have: 0,
          made: 0,
          bag: left.get("Mora") ?? 0,
          used: /* @__PURE__ */ new Map()
        };
        lines.push(moraLine);
      }
      const paid = Math.min(mora, left.get("Mora") ?? 0);
      left.set("Mora", (left.get("Mora") ?? 0) - paid);
      moraLine.need += mora;
      moraLine.have += paid;
    }
    return lines;
  });
}
// 判断已分配材料能否覆盖一次培养操作。
function covers(lines, cost) {
  return [...cost].every(([key, count]) => (lines.find((l) => l.key === key)?.have ?? 0) >= count);
}
// 查询培养秘境对应的周内开放分组。
function openGroup(key) {
  return table.openDays[key];
}
// 查询素材对应地区，供今日材料和分区显示使用。
function regionOf(key) {
  return table.regions[key];
}
const PHASES = [...new Set(wishes.banners.filter((b) => b.type === 301).map((b) => b.from))].toSorted(
  (a, b) => a - b
);
// 按游戏日计算今日开放规则，祈愿开启首周保留全天开放状态。
function domainDay(at) {
  const opened = PHASES.findLast((from) => from <= at);
  const until = opened === void 0 ? void 0 : gameDayStart(gameDay(opened) + 7);
  return {
    weekday: gameWeekday(at),
    allOpen: until !== void 0 && at < until ? until : void 0
  };
}
// 按下一次游戏重置后的时间计算明日材料开放规则。
function tomorrowDay(now) {
  return domainDay(nextDailyReset(nextDailyReset(now)) - 1);
}
// 周日、祈愿首周或对应周内分组满足时开放该素材。
function openOn(group, { weekday, allOpen }) {
  return allOpen !== void 0 || weekday === 6 || weekday % 3 === group;
}
const START = {
  stage: { level: 1, phase: 0 },
  talents: { auto: 1, skill: 1, burst: 1 }
};
export {
  CHARACTER_EXP,
  START,
  TALENTS,
  WEAPON_EXP,
  allocate,
  characterCaps,
  characterNeed,
  combineSteps,
  combiningMora,
  compareStages,
  covers,
  defaultOrder,
  domainDay,
  expUnit,
  isExp,
  isPlannable,
  lowerTier,
  openGroup,
  openOn,
  plannableKeys,
  plannerBag,
  raiseNeed,
  raiseWeaponNeed,
  regionOf,
  stageAt,
  stageStep,
  stages,
  talentCap,
  talentPhase,
  tierOf,
  tomorrowDay,
  waitsToLevel,
  weaponCaps,
  weaponNeed
};
