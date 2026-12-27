// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：裁剪搜索空间并比较可行组合。许可见 ../../upstream/LICENSE。
import {
  ANY,
  BY_WEIGHTS,
  buildNeed,
  CURRENT,
  goalOf,
  NO_NEED,
  unratedGoblet,
  wearsSets,
  wornNeed
} from "./gear.js";
import {
  better,
  covers,
  judgeOf,
  LENGTH,
  plus,
  readPieces,
  SCORE,
  slopes
} from "./gearJudge.js";
import { improves, lowers, withPiece } from "./gearTeam.js";
import { SLOTS } from "../../upstream/domain/good.js";
const WIDTH = 8;
const CLIMBED = 15;
const EAGERNESS = [0, 1, 3, 1e3];
const RESTRAINT = [0, 0.5, 1, 2, 1e3];
const EMPTY = { sum: new Float64Array(LENGTH) };
const NOWHERE = { outside: 0, short: 0, value: 0, score: 0 };
function bestGear(judge, pieces, need, held = []) {
  const slots = SLOTS.map((slot) => {
    const all = pieces.filter((artifact) => artifact.slotKey === slot);
    const mains = need.mains[slot] ?? [];
    const fitting = all.filter((artifact) => mains.includes(artifact.mainStatKey));
    const allowed = fitting.length > 0 ? all.filter((a) => fitting.includes(a) || held.includes(a)) : all;
    return allowed.map((artifact) => ({ artifact, sum: judge.sumOf(artifact) }));
  });
  const search = (capped) => {
    const climbed = ({ lists, sets, loose }, quick = false) => climb(judge, lists, sets, capped, loose, quick);
    let tries = triesOf(judge, slots, need, capped);
    if (need.ways.length > 1 && tries.length > CLIMBED) {
      tries = tries.map((each, order) => ({ each, order, at: climbed(each, true).at })).sort((a, b) => better(a.at, b.at) ? -1 : better(b.at, a.at) ? 1 : a.order - b.order).slice(0, CLIMBED).sort((a, b) => a.order - b.order).map(({ each }) => each);
    }
    let top;
    for (const each of tries) {
      const found2 = climbed(each);
      if (!top || better(found2.at, top.at))
        top = found2;
    }
    return top;
  };
  const found = search(false);
  if (!found || judge.caps.length === 0 || found.over === 0)
    return found?.pieces;
  return search(true)?.pieces;
}
function triesOf(judge, slots, need, capped) {
  const fronts = /* @__PURE__ */ new Map();
  const listed = (loose, key) => {
    const name = `${loose ? "+" : "-"}${key ?? ""}`;
    const known = fronts.get(name);
    if (known)
      return known;
    const kept = (items) => front(items, capped ? judge.caps : [], loose);
    const lists = key === void 0 ? slots.map((items) => items.length > 0 ? kept(items) : [EMPTY]) : slots.map((items) => kept(items.filter(({ artifact }) => artifact?.setKey === key)));
    fronts.set(name, lists);
    return lists;
  };
  return need.ways.flatMap((way) => {
    const free = SLOTS.length - way.reduce((sum, { count }) => sum + count, 0);
    const loose = free >= 2 && judge.ranged;
    const sets = way.map(({ key, count }) => [key, count]);
    return patterns(way.map((set) => set.count)).flatMap((pattern) => {
      const lists = pattern.map((set, slot) => listed(loose, way[set]?.key)[slot] ?? []);
      return lists.every((list) => list.length > 0) ? [{ lists, sets, loose }] : [];
    });
  });
}
function patterns(counts) {
  const all = [];
  const walk = (pattern, left) => {
    const slots = SLOTS.length - pattern.length;
    const missing = left.reduce((sum, count) => sum + count, 0);
    if (missing > slots)
      return;
    if (slots === 0) {
      all.push(pattern);
      return;
    }
    for (const [set, count] of left.entries()) {
      if (count > 0)
        walk([...pattern, set], left.with(set, count - 1));
    }
    walk([...pattern, -1], left);
  };
  walk([], counts);
  return all;
}
const size = (sum) => sum.reduce((total, value) => total + value, 0);
function front(items, caps, bySet) {
  const capped = Array.from({ length: LENGTH }, (_, i) => i).filter((i) => caps.some((cap) => cap[i]));
  const standsFor = (a, b) => covers(a.sum, b.sum) && capped.every((i) => a.sum[i] === b.sum[i]) && (!bySet || a.artifact?.setKey === b.artifact?.setKey);
  const kept = [];
  const sized = items.map((item) => ({ item, size: size(item.sum) }));
  for (const { item } of sized.sort((a, b) => b.size - a.size)) {
    if (!kept.some((each) => standsFor(each, item)))
      kept.push(item);
  }
  return kept;
}
function eagernesses(floors) {
  if (floors === 0)
    return [[]];
  const all = EAGERNESS.map((eagerness) => Array.from({ length: floors }, () => eagerness));
  if (floors === 1)
    return all;
  const each = Array.from(
    { length: floors },
    (_, own) => [
      [1e3, 3],
      [3, 1]
    ].map(
      ([mine = 0, others = 0]) => Array.from({ length: floors }, (_2, i) => i === own ? mine : others)
    )
  );
  return [...all, ...each.flat()];
}
function climb(judge, lists, sets, capped, loose, quick = false) {
  const start = judge.start(sets);
  const add = (items2) => items2.reduce((sum, item) => item ? plus(sum, item.sum) : sum, start);
  const other = loose ? otherSets(judge, sets) : void 0;
  const panel = (sum, items2) => other?.(sum, items2) ?? sum;
  const beats = (sum, items2, than) => {
    const all = panel(sum, items2);
    const at2 = {
      outside: judge.under(all) + (capped ? judge.over(all) : 0),
      short: judge.short(sum),
      // 用可达的最佳数值作为上界。
      value: Number.MAX_VALUE,
      score: sum[SCORE] ?? 0
    };
    if (than && !better(at2, than))
      return void 0;
    at2.value = judge.value(sum, sets);
    return !than || better(at2, than) ? at2 : void 0;
  };
  const rate = (items2) => beats(add(items2), items2) ?? NOWHERE;
  const ranked = (items2, eagerness, restraint) => {
    const { slope, best } = slopes(judge, add(items2), sets);
    const worths = slope.map((worth2, i) => {
      const pull = judge.floors.reduce((sum, of, k) => sum + (eagerness[k] ?? 0) * (of[i] ?? 0), 0);
      const push = capped ? judge.caps.reduce((sum, of) => sum + restraint * (of[i] ?? 0), 0) : 0;
      return worth2 + best * (pull - push);
    });
    const worth = ({ sum }) => {
      let total = 0;
      for (let i = 0; i < LENGTH; i++)
        total += (worths[i] ?? 0) * (sum[i] ?? 0);
      return total;
    };
    return lists.map(
      (list) => list.map((item) => ({ item, worth: worth(item) })).sort((a, b) => b.worth - a.worth).slice(0, WIDTH).map(({ item }) => item)
    );
  };
  const guess = (eagerness, restraint) => {
    let items2 = lists.map((list) => list[0] ?? EMPTY);
    let at2 = rate(items2);
    for (let round = 0; round < 4; round++) {
      const next = ranked(items2, eagerness, restraint).map((list) => list[0] ?? EMPTY);
      const nextAt = rate(next);
      if (round > 0 && !better(nextAt, at2))
        break;
      items2 = next;
      at2 = nextAt;
    }
    return { items: items2, at: at2 };
  };
  const step = (state, near) => {
    const { items: items2 } = state;
    let best = state;
    for (let i = 0; i < items2.length; i++) {
      for (let j = i; j < (quick ? i + 1 : items2.length); j++) {
        const rest = add(items2.map((item, k) => k === i || k === j ? void 0 : item));
        for (const first of near[i] ?? []) {
          const partly = plus(rest, first.sum);
          const changed = items2.with(i, first);
          for (const second of i === j ? [void 0] : near[j] ?? []) {
            const sum = second ? plus(partly, second.sum) : partly;
            const next = second && loose ? changed.with(j, second) : changed;
            const at2 = beats(sum, next, best.at);
            if (!at2)
              continue;
            best = { items: second ? changed.with(j, second) : changed, at: at2 };
          }
        }
      }
    }
    return best;
  };
  let top;
  for (const eagerness of eagernesses(judge.floors.length)) {
    for (const restraint of capped ? RESTRAINT : [0]) {
      let state = guess(eagerness, restraint);
      const near = ranked(state.items, eagerness, restraint);
      for (let next = step(state, near); next !== state; next = step(state, near))
        state = next;
      if (!top || better(state.at, top.at))
        top = state;
    }
  }
  const { items, at } = top ?? guess([], 0);
  return {
    pieces: items.flatMap(({ artifact }) => artifact ?? []),
    at,
    over: judge.over(panel(add(items), items))
  };
}
function otherSets(judge, sets) {
  const none = judge.start([]);
  const bonuses = /* @__PURE__ */ new Map();
  const bonusOf = (key) => {
    const known = bonuses.get(key);
    if (known)
      return known;
    const bonus = judge.start([[key, 2]]).map((value, i) => value - (none[i] ?? 0));
    bonuses.set(key, bonus);
    return bonus;
  };
  return (sum, items) => {
    let all = sum;
    for (const [i, { artifact }] of items.entries()) {
      const key = artifact?.setKey;
      if (key === void 0 || sets.some(([own]) => own === key))
        continue;
      const before = items.slice(0, i).filter((item) => item.artifact?.setKey === key).length;
      if (before === 1)
        all = plus(all, bonusOf(key));
    }
    return all;
  };
}
function suggestGear(wanted, need, goal, lenient = false) {
  const { worn, pool } = wanted;
  const judge = judgeOf(wanted, goal);
  if (!judge)
    return void 0;
  const base = withPins(wanted);
  const before = {
    now: readPieces(judge, worn),
    ...base.some((each) => !worn.includes(each)) && { pinned: readPieces(judge, base) }
  };
  const held = lenient ? base : [];
  let asked = need;
  let picks = bestGear(judge, pool, need, held);
  if (!picks) {
    asked = { ...need, mains: {} };
    picks = bestGear(judge, pool, asked, held);
  }
  if (!picks)
    return before;
  let next = readPieces(judge, picks);
  const kept = staying(judge, base, pool, asked);
  if (kept && meets(kept, asked, pool, held)) {
    const stays = readPieces(judge, kept);
    const changes = before.pinned ? improves({ now: stays, next, unadvised: false }) : better(next, stays);
    if (!changes) {
      picks = kept;
      next = stays;
    }
  }
  if (next.outside > 0) {
    const left = inSlotOrder(base.filter((artifact) => pool.includes(artifact)));
    return {
      ...before,
      picks: left,
      next: readPieces(judge, left),
      closest: next,
      nearest: picks
    };
  }
  return { ...before, picks, next };
}
const withPins = ({ worn, pins = [] }) => pins.reduce(withPiece, worn);
function staying(judge, worn, pool, { mains }) {
  if (worn.length === 0 || !worn.every((artifact) => pool.includes(artifact)))
    return void 0;
  const fillers = pool.filter((each) => !worn.some((piece) => piece.slotKey === each.slotKey));
  if (fillers.length === 0)
    return inSlotOrder(worn);
  return bestGear(judge, [...worn, ...fillers], { ...wornNeed(worn), mains }, worn);
}
function meets(worn, need, pieces, held) {
  return wearsSets(worn, need) && SLOTS.every((slot) => {
    const mains = need.mains[slot] ?? [];
    const fits = (artifact) => artifact.slotKey === slot && mains.includes(artifact.mainStatKey);
    const piece = worn.find((artifact) => artifact.slotKey === slot);
    if (!piece)
      return !pieces.some((artifact) => artifact.slotKey === slot);
    return mains.length === 0 || fits(piece) || held.includes(piece) || !pieces.some(fits);
  });
}
const fitsMains = (pieces, { mains }) => pieces.every(({ slotKey, mainStatKey }) => {
  const asked = mains[slotKey] ?? [];
  return asked.length === 0 || asked.includes(mainStatKey);
});
const madeUp = ({ picks, closest }) => !!picks && !closest;
const sameWeights = (one = {}, other = {}) => [...Object.keys(one), ...Object.keys(other)].every(
  (stat) => (one[stat] ?? 0) === (other[stat] ?? 0)
);
const inSlotOrder = (pieces) => SLOTS.flatMap((slot) => pieces.filter((artifact) => artifact.slotKey === slot));
function buildFor(builds, picked) {
  const own = builds.slice(1).find((each) => each.id === picked);
  return { own, build: own ?? builds[0] };
}
const goalBuild = (builds, picked, by) => builds.find(({ id }) => id === by) ?? buildFor(builds, picked).build;
function gearFor(wanted, builds, picked) {
  const { pins = [], ...free } = wanted;
  if (pins.length === 0)
    return gearBy(free, builds, picked);
  const pool = wanted.pool.filter(
    (each) => pins.includes(each) || !pins.some(({ slotKey }) => slotKey === each.slotKey)
  );
  const geared = gearBy({ ...wanted, pool }, builds, picked);
  if (!geared || !(geared.short || geared.closest))
    return geared;
  const without = gearBy(free, builds, picked);
  return { ...geared, blocked: !!without && !without.short && !without.closest };
}
function gearBy(wanted, builds, picked) {
  const { worn, pool, pins = [] } = wanted;
  const base = withPins(wanted);
  const { own, build } = buildFor(builds, picked);
  const chosen = own !== void 0 || picked === CURRENT || picked === ANY;
  const free = base.length > 0 && base.every((each) => pool.includes(each));
  const asked = under(wanted, build);
  const loses = ({ now, pinned = now, next }) => free && !chosen && pinned.outside <= 0 && lowers({ now: pinned, next });
  const result = ({ goal, goblet }, found, id, short) => {
    if (!found)
      return void 0;
    const unadvised = loses(found);
    const { limits, erFloor } = goal;
    const unrated = goblet !== void 0 && (found.picks ?? base).includes(goblet);
    const geared = { ...found, by: id, short, limits, erFloor, unadvised, unrated };
    return unadvised ? { ...geared, keeping: keepingSets(asked, worn, found) } : geared;
  };
  const any = (short) => result(asked, asked.suggest(NO_NEED), ANY, short);
  if (picked === ANY || !build && picked !== CURRENT)
    return any(false);
  const first = picked === CURRENT || !build ? result(asked, asked.suggest(wornNeed(worn)), CURRENT, false) : result(asked, asked.suggest(buildNeed(build), !own), build.id, false);
  if (!first || first.picks)
    return first;
  if (!chosen) {
    for (const other of builds.slice(1)) {
      const instead = under(wanted, other);
      if (!asked.goal.purpose || instead.goal.purpose !== asked.goal.purpose)
        continue;
      const need = buildNeed(other);
      const fits = (found2) => madeUp(found2) && fitsMains(found2.picks?.filter((each) => !pins.includes(each)) ?? [], need);
      const found = instead.suggest(need, false, fits);
      if (!found || !fits(found) || loses(found) || found.now.entry !== first.now.entry)
        continue;
      const { weights } = asked.goal;
      const weighed = found.now.kind === BY_WEIGHTS && !wanted.weights;
      if (weighed && !sameWeights(weights, instead.goal.weights))
        continue;
      return result(instead, found, other.id, true);
    }
  }
  if (first.now.kind === BY_WEIGHTS && free) {
    const empty = pool.filter((each) => !base.some((piece) => piece.slotKey === each.slotKey));
    const filled = suggestGear({ ...wanted, pool: [...base, ...empty] }, NO_NEED, asked.goal);
    if (!filled?.closest)
      return result(asked, filled, CURRENT, true);
  }
  return any(true);
}
function under(wanted, build) {
  const { character, pool } = wanted;
  const goal = goalOf(character, build);
  const goblet = unratedGoblet(character.key, withPins(wanted), build);
  const suggest = (need, lenient = false, fits = madeUp) => {
    if (goblet && pool.includes(goblet)) {
      const rest = pool.filter((each) => each === goblet || each.slotKey !== "goblet");
      const found = suggestGear({ ...wanted, pool: rest }, need, goal, lenient);
      if (found && fits(found))
        return found;
    }
    return suggestGear(wanted, need, goal, lenient);
  };
  return { goal, goblet, suggest };
}
function keepingSets({ suggest }, worn, { picks: other = [], pinned }) {
  const need = wornNeed(worn);
  if (!pinned && need.ways.every((way) => way.length === 0))
    return void 0;
  const found = suggest(need);
  if (!found?.next || found.closest)
    return void 0;
  if (!pinned && !improves({ ...found, unadvised: false }))
    return void 0;
  const { now, next, picks = [] } = found;
  if (picks.every((each) => other.includes(each)))
    return void 0;
  return { now, next, swaps: picks.filter((each) => !worn.includes(each)).length };
}
export {
  bestGear,
  buildFor,
  gearFor,
  goalBuild,
  suggestGear
};
