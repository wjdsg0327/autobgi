// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：跨快照匹配固定的圣遗物。许可见 ../../upstream/LICENSE。
import { wielderKey } from "./builds.js";
import { SLOTS } from "../../upstream/domain/good.js";
import { list, num, record, str } from "../../upstream/domain/json.js";
const pinsOf = (pins, wielder) => Object.hasOwn(pins, wielder) ? pins[wielder] ?? {} : {};
function findPinned({ guid, ...pin }, slot, wielder, artifacts) {
  if (guid !== void 0 && artifacts.some((each) => each.guid !== void 0)) {
    return artifacts.find((each) => each.guid === guid);
  }
  const [closest] = artifacts.filter(
    (each) => each.slotKey === slot && each.setKey === pin.setKey && each.rarity === pin.rarity && each.mainStatKey === pin.mainStatKey && each.level >= pin.level && pin.substats.every(
      ({ key, value }) => substatsOf(each).some((own) => own.key === key && own.value >= value - 1e-6)
    )
  ).sort(
    (a, b) => a.level - b.level || Number(b.location === wielder) - Number(a.location === wielder)
  );
  return closest;
}
const substatsOf = ({ substats, unactivatedSubstats }) => [
  ...substats,
  ...unactivatedSubstats
];
function resolvePins(pins, artifacts) {
  let left = artifacts;
  const found = /* @__PURE__ */ new Map();
  for (const wielder of Object.keys(pins)) {
    const own = {};
    for (const slot of SLOTS) {
      const pin = pinsOf(pins, wielder)[slot];
      const piece = pin && findPinned(pin, slot, wielder, left);
      if (!piece)
        continue;
      own[slot] = piece;
      left = left.filter((each) => each !== piece);
    }
    found.set(wielder, own);
  }
  return found;
}
function keepingOf(kept, characters) {
  const first = /* @__PURE__ */ new Map();
  for (const { key } of characters) {
    const wielder = wielderKey(key);
    if (!first.has(wielder))
      first.set(wielder, key);
  }
  return new Set([...first].flatMap(([wielder, key]) => kept.includes(key) ? [wielder] : []));
}
function heldPins({ pins, kept }, { characters, artifacts }) {
  const held = /* @__PURE__ */ new Map();
  const wielders = new Set(characters.map(({ key }) => wielderKey(key)));
  const keeping = keepingOf(kept, characters);
  for (const [wielder, own] of resolvePins(pins, artifacts)) {
    if (!wielders.has(wielder))
      continue;
    for (const slot of SLOTS) {
      const piece = own[slot];
      if (!piece)
        continue;
      const { location } = piece;
      const isOthers = location !== "" && location !== wielder;
      if (isOthers && (keeping.has(location) || keeping.has(wielder)))
        continue;
      held.set(wielder, [...held.get(wielder) ?? [], piece]);
    }
  }
  return held;
}
function idlePins(saved, { characters, artifacts }, characterKey) {
  const wielder = wielderKey(characterKey);
  const keeping = keepingOf(saved.kept, characters);
  const pins = pinsOf(saved.pins, wielder);
  const found = resolvePins(saved.pins, artifacts).get(wielder);
  return SLOTS.flatMap((slot) => {
    if (!pins[slot])
      return [];
    const piece = found?.[slot];
    if (!piece)
      return [{ slot }];
    if (piece.location === wielder)
      return [];
    const keptBy = keeping.has(wielder) ? wielder : piece.location;
    return keeping.has(keptBy) ? [{ slot, keptBy }] : [];
  });
}
function pinnedPiece(pins, characterKey, slot, artifacts) {
  return resolvePins(pins, artifacts).get(wielderKey(characterKey))?.[slot];
}
function withPin(pins, artifacts, characterKey, piece) {
  const { guid, setKey, rarity, mainStatKey, level, slotKey } = piece;
  const wielder = wielderKey(characterKey);
  let next = pins;
  for (const [other, own] of resolvePins(pins, artifacts)) {
    if (own[slotKey] === piece)
      next = withoutPin(next, other, slotKey);
  }
  const pin = { guid, setKey, rarity, mainStatKey, level, substats: substatsOf(piece) };
  return { ...next, [wielder]: { ...pinsOf(next, wielder), [slotKey]: pin } };
}
function withoutPin(pins, characterKey, slot) {
  const wielder = wielderKey(characterKey);
  const { [wielder]: own = {}, ...rest } = pins;
  if (slot === void 0)
    return rest;
  const { [slot]: _, ...left } = own;
  return Object.keys(left).length > 0 ? { ...rest, [wielder]: left } : rest;
}
function parsePins(saved) {
  const pins = {};
  for (const [wielder, slots] of Object.entries(record(saved) ?? {})) {
    const own = {};
    for (const slot of SLOTS) {
      const pin = parsePin(record(slots)?.[slot]);
      if (pin)
        own[slot] = pin;
    }
    if (Object.keys(own).length > 0)
      pins[wielder] = own;
  }
  return pins;
}
function parsePin(saved) {
  const raw = record(saved);
  const setKey = str(raw?.setKey);
  const mainStatKey = str(raw?.mainStatKey);
  const rarity = num(raw?.rarity);
  const level = num(raw?.level);
  if (setKey === void 0 || mainStatKey === void 0)
    return void 0;
  if (rarity === void 0 || level === void 0)
    return void 0;
  const substats = (list(raw?.substats) ?? []).flatMap((each) => {
    const key = str(record(each)?.key);
    const value = num(record(each)?.value);
    return key === void 0 || value === void 0 ? [] : [{ key, value }];
  });
  const guid = str(raw?.guid);
  return { ...guid !== void 0 && { guid }, setKey, rarity, mainStatKey, level, substats };
}
export {
  heldPins,
  idlePins,
  parsePins,
  pinnedPiece,
  withPin,
  withoutPin
};
