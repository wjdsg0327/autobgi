// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import { planner as data } from "./gameData.js";
import { tierOf } from "./planner.js";
const CONVERT_KINDS = ["gem", "weekly"];
const groups = /* @__PURE__ */ new Map();
const paidFor = /* @__PURE__ */ new Map();
for (const kind of CONVERT_KINDS) {
  for (const group of data.convert[kind]) {
    for (const member of group.members)
      groups.set(member, { ...group, kind });
    // 转换道具固定归属首个系列，避免新周本未被角色使用时落入其他分组。
    if (group.members[0] !== void 0 && !paidFor.has(group.cost))
      paidFor.set(group.cost, group.members[0]);
  }
}
// 识别嬗变之尘、异梦溶媒等转换消耗道具。
function isConvertCost(key) {
  return paidFor.has(key);
}
// 根据转换消耗道具找到对应的材料分组。
function convertedBy(key) {
  return paidFor.get(key);
}
// 先扣除已直接使用和已合成的材料，转换只使用剩余库存。
function leftOver(cards, bag) {
  const left = new Map(bag);
  const take = (key, count) => left.set(key, (left.get(key) ?? 0) - count);
  for (const line of cards.flat()) {
    take(line.key, line.have - line.made);
    for (const [key, count] of line.used)
      take(key, count);
  }
  return left;
}
const elements = /* @__PURE__ */ new Map();
for (const group of data.convert.gem) {
  for (const member of group.members) {
    const element = member.replace(/(Sliver|Fragment|Chunk|Gemstone)$/, "");
    const tiers = elements.get(element) ?? [];
    tiers.push({ key: member, worth: group.count });
    elements.set(element, tiers);
  }
}
// 同一元素的宝石按价值折算，供转换来源排序使用。
function total(key, bag) {
  const tiers = elements.get(key.replace(/(Sliver|Fragment|Chunk|Gemstone)$/, ""));
  if (!tiers)
    return bag.get(key) ?? 0;
  return tiers.reduce((sum, tier) => sum + (bag.get(tier.key) ?? 0) * tier.worth, 0);
}
// 优先使用同组中库存价值较高的其他素材。
function donors(group, key, bag) {
  return group.members.filter((member) => member !== key).toSorted((a, b) => total(b, bag) - total(a, bag));
}
// 对合成后仍不足的材料执行已启用转换，累计来源和道具消耗。
function convertShort(cards, bag, kinds) {
  if (kinds.length === 0)
    return cards;
  const left = leftOver(cards, bag);
  return cards.map((card) => {
    const lines = card.map((line) => ({ ...line }));
    const paid = /* @__PURE__ */ new Map();
    for (const line of lines.toSorted((a, b) => tierOf(a.key) - tierOf(b.key))) {
      const group = groups.get(line.key);
      if (!group || !kinds.includes(group.kind) || line.have >= line.need)
        continue;
      const stock = left.get(group.cost) ?? 0;
      let wanted = Math.min(line.need - line.have, Math.floor(stock / group.count));
      const from = /* @__PURE__ */ new Map();
      for (const donor of donors(group, line.key, bag)) {
        const take = Math.min(wanted, left.get(donor) ?? 0);
        if (take <= 0)
          continue;
        from.set(donor, take);
        left.set(donor, (left.get(donor) ?? 0) - take);
        wanted -= take;
      }
      const count = [...from.values()].reduce((sum, n) => sum + n, 0);
      if (count === 0)
        continue;
      const cost = count * group.count;
      left.set(group.cost, stock - cost);
      line.have += count;
      line.converted = { count, from, cost: group.cost, paid: cost };
      const spent = paid.get(group.cost) ?? {
        key: group.cost,
        need: 0,
        have: 0,
        made: 0,
        used: /* @__PURE__ */ new Map(),
        bag: stock
      };
      spent.need += cost;
      spent.have += cost;
      paid.set(group.cost, spent);
    }
    return [...lines, ...paid.values()];
  });
}
export {
  CONVERT_KINDS,
  convertShort,
  convertedBy,
  isConvertCost
};
