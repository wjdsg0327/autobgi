// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的规划规则，保留上游目标、材料与摩拉分摊计算。
import { materialData } from "./names.js";
import { stepCost } from "./plan.js";
import {
  combineSteps,
  openGroup,
  openOn,
  tierOf
} from "./planner.js";
// 只显示今日开放且分配后仍有缺口的秘境材料。
function farmToday(totals, day) {
  const rank = (key) => materialData(key).typeOrder ?? 999;
  return [...totals.values()].filter((total) => {
    const group = openGroup(total.key);
    return group !== void 0 && total.have < total.need && openOn(group, day);
  }).toSorted((a, b) => rank(a.key) - rank(b.key) || tierOf(a.key) - tierOf(b.key));
}
const UPGRADE_ROWS = 5;
// 按目标顺序展示最多五项可执行的下一步培养。
function upgradeRows(cards) {
  return cards.filter((card) => card.steps.length > 0).slice(0, UPGRADE_ROWS).flatMap((card) => card.steps.slice(0, 1).map((step) => rowOf(card, step)));
}
// 把下一步培养整理为界面可读的等级目标及前置合成转换操作。
function rowOf(card, step) {
  const combined = [];
  const converted = [];
  for (const [key, count] of stepCost(card, step)) {
    const line = card.lines.find((l) => l.key === key);
    if (!line)
      continue;
    const conversion = line.converted;
    const rest = count - (line.have - line.made - (conversion?.count ?? 0));
    const made = Math.min(rest, line.made);
    for (const s of made > 0 ? combineSteps({ key, made, used: line.used }) : []) {
      combined.push({ kind: "combine", inputs: [[s.from, s.count]], output: [s.to, s.made] });
    }
    if (rest > made && conversion)
      converted.push(convertRecipe(key, conversion, rest - made));
  }
  const { stage } = card.from;
  const levelOf = ({ level, phase }) => ({ level, cap: card.caps[phase] ?? level });
  const target = step.kind === "talent" ? { kind: "talent", talent: step.talent, from: card.from.talents[step.talent], to: step.to } : { kind: step.kind, from: levelOf(stage), to: levelOf(step.to) };
  return { card, target, recipes: [...combined, ...converted] };
}
// 按本次培养所需数量截取转换来源和道具消耗。
function convertRecipe(key, conversion, count) {
  const inputs = [];
  let left = count;
  for (const [from, n] of conversion.from) {
    if (left <= 0)
      break;
    const take = Math.min(n, left);
    inputs.push([from, take]);
    left -= take;
  }
  const paid = Math.ceil(conversion.paid * count / conversion.count);
  return { kind: "convert", inputs: [...inputs, [conversion.cost, paid]], output: [key, count] };
}
export {
  farmToday,
  upgradeRows
};
