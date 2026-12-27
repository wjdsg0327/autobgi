// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：解析方案、属性限制和桌面文档。许可见 ../../upstream/LICENSE。
import { WEIGHTED } from "./artifactMark.js";
import { elementOf, wielderKey } from "./builds.js";
import { builds as data } from "./tables.js";
import { parseMarks } from "./gearMarks.js";
import { parsePins } from "./gearPins.js";
const MAIN_SLOTS = ["sands", "goblet", "circlet"];
const BY_WEIGHTS = "weights";
const ROLL_POINTS = 100;
const LIMIT_STATS = [
  "hp",
  "atk",
  "def",
  "eleMas",
  "critRate_",
  "critDMG_",
  "enerRech_",
  "heal_",
  "elemental",
  "physical_dmg_"
];
const limitTop = (stat) => stat === "hp" ? 99999 : stat === "critRate_" ? 100 : stat.endsWith("_") || stat === "elemental" ? 999 : 9999;
const PRESET_TAGS = ["damage", "support", "on-field", "off-field"];
const BUNDLED_PRESETS = {
  ...data.gearPresetsSource,
  byCharacter: data.gearPresets
};
let presets = BUNDLED_PRESETS;
let byId = presetsById(presets);
const currentPresets = () => presets;
function setPresets(next) {
  if (next.version === presets.version)
    return;
  presets = next;
  byId = presetsById(next);
}
function presetsById({ byCharacter }) {
  return new Map(
    Object.values(byCharacter).flatMap((list) => list.map((preset) => [preset.id, preset]))
  );
}
const ELEMENT_DMG = [
  "pyro_dmg_",
  "hydro_dmg_",
  "anemo_dmg_",
  "electro_dmg_",
  "dendro_dmg_",
  "cryo_dmg_",
  "geo_dmg_",
  "physical_dmg_"
];
const MAIN_OPTIONS = {
  sands: ["atk_", "hp_", "def_", "eleMas", "enerRech_"],
  goblet: ["atk_", "hp_", "def_", "eleMas", ...ELEMENT_DMG],
  circlet: ["critRate_", "critDMG_", "atk_", "hp_", "def_", "eleMas", "heal_"]
};
const CURRENT = "current";
const ANY = "any";
const TIER_COUNT = 5;
const PARTY_SIZE = 4;
const EMPTY_GEAR = {
  builds: {},
  picked: {},
  weights: {},
  tiers: [],
  kept: [],
  pins: {},
  parties: [],
  marks: {}
};
function presetBuilds(characterKey) {
  return presetsOf(characterKey).map((preset) => {
    const { id, mains } = preset;
    return { id, name: "", ...wearOf(preset), mains };
  });
}
const piecesOf = ({ sets, pieces }) => pieces ?? (new Set(sets).size > 1 ? 2 : 4);
const wearOf = ({ set, sets, pieces }) => sets ? { sets, pieces: pieces === 2 ? 2 : 4 } : { sets: [set], pieces: 4 };
const sameWear = (one, other) => piecesOf(one) === piecesOf(other) && [...new Set(one.sets)].sort().join() === [...new Set(other.sets)].sort().join();
const presetsOf = (characterKey) => Object.hasOwn(presets.byCharacter, characterKey) ? presets.byCharacter[characterKey] ?? [] : [];
function presetRole(build) {
  const preset = byId.get(build.id);
  return preset && sameWear(build, wearOf(preset)) ? preset.role : void 0;
}
function goalOf({ key, constellation }, build) {
  if (!build)
    return {};
  const alike = presetsOf(key).filter(
    (each) => wearOf(each).sets.some((set) => build.sets.includes(set))
  );
  const preset = alike.find((each) => each.id === build.id) ?? alike.find((each) => wearOf(each).pieces === piecesOf(build)) ?? alike[0];
  const reached = preset?.erFloorAt?.findLast((each) => each.constellation <= constellation);
  const erFloor = defaultFloor(build.limits?.enerRech_, (reached ?? preset)?.erFloor);
  return {
    entry: build.entry ?? preset?.entry,
    fallback: preset?.entry,
    limits: build.limits,
    erFloor,
    floorFrom: erFloor === void 0 ? void 0 : reached?.constellation,
    weights: preset?.weights,
    purpose: preset?.tags?.find((tag) => tag === "damage" || tag === "support")
  };
}
function defaultFloor({ min, max } = {}, erFloor) {
  if (min !== void 0 || max !== void 0 && erFloor !== void 0 && max < erFloor)
    return;
  return erFloor;
}
function rangesOf({ limits = {}, erFloor }) {
  return erFloor === void 0 ? limits : { ...limits, enerRech_: { ...limits.enerRech_, min: erFloor } };
}
const isRange = ({ min, max }) => !min || max === void 0 || min <= max;
function buildsOf(gear, characterKey) {
  return Object.hasOwn(gear.builds, characterKey) ? gear.builds[characterKey] ?? [] : presetBuilds(characterKey);
}
function weightsOf(gear, characterKey) {
  return Object.hasOwn(gear.weights, characterKey) ? gear.weights[characterKey] : void 0;
}
const NO_NEED = { ways: [[]], mains: {} };
function buildNeed(build) {
  const { mains } = build;
  const keys = [...new Set(build.sets)].sort();
  if (keys.length === 0)
    return { ways: [[]], mains };
  if (piecesOf(build) === 4)
    return { ways: keys.map((key) => [{ key, count: 4 }]), mains };
  const two = (key) => ({ key, count: 2 });
  const pairs = keys.flatMap(
    (first, at) => keys.slice(at + 1).map((second) => [two(first), two(second)])
  );
  return { ways: pairs.length > 0 ? pairs : [keys.map(two)], mains };
}
function unratedGoblet(characterKey, worn, build) {
  return worn.find(
    ({ slotKey, mainStatKey: main }) => slotKey === "goblet" && main.endsWith("_dmg_") && main !== "physical_dmg_" && main !== `${elementOf(characterKey)}_dmg_` && build?.mains.goblet.includes(main)
  );
}
function wornNeed(worn) {
  const counts = /* @__PURE__ */ new Map();
  for (const { setKey } of worn)
    counts.set(setKey, (counts.get(setKey) ?? 0) + 1);
  const sets = [...counts].flatMap(
    ([key, count]) => count >= 2 ? [{ key, count: count >= 4 ? 4 : 2 }] : []
  );
  return { ways: [sets], mains: {} };
}
function wornWay(worn, need) {
  return need.ways.find(
    (way) => way.every(({ key, count }) => worn.filter((artifact) => artifact.setKey === key).length >= count)
  );
}
const wearsSets = (worn, need) => wornWay(worn, need) !== void 0;
const isRecord = (value) => typeof value === "object" && value !== null && !Array.isArray(value);
const strings = (value) => Array.isArray(value) ? value.filter((item) => typeof item === "string") : [];
function parsePicked(saved) {
  const picked = {};
  for (const [key, value] of Object.entries(isRecord(saved) ? saved : {})) {
    if (typeof value === "string")
      picked[key] = value;
  }
  return picked;
}
function parseParties(saved) {
  const ids = /* @__PURE__ */ new Set();
  return (Array.isArray(saved) ? saved : []).flatMap((item) => {
    if (!isRecord(item) || typeof item.id !== "string" || ids.has(item.id))
      return [];
    const members = strings(item.members).filter(
      (key, at, all) => all.findIndex((other) => wielderKey(other) === wielderKey(key)) === at
    ).slice(0, PARTY_SIZE);
    if (members.length === 0)
      return [];
    ids.add(item.id);
    return [
      {
        id: item.id,
        name: typeof item.name === "string" ? item.name : "",
        members,
        ...typeof item.main === "string" && members.includes(item.main) && { main: item.main },
        builds: parsePicked(item.builds)
      }
    ];
  });
}
function parseLimits(saved) {
  const limits = {};
  for (const stat of LIMIT_STATS) {
    const limit = saved[stat];
    if (!isRecord(limit))
      continue;
    const fits = (value) => typeof value === "number" && value > 0 && value <= limitTop(stat);
    const { min, max } = limit;
    const own = { ...(min === null || fits(min)) && { min }, ...fits(max) && { max } };
    if (isRange(own))
      limits[stat] = own;
  }
  return limits;
}
function parseWear({ sets: saved, pieces }) {
  const said = pieces === 4 || pieces === 2 ? pieces : void 0;
  const sets = [...new Set(said ? strings(saved) : strings(saved).slice(0, 2))];
  return sets.length === 0 ? { sets } : { sets, pieces: said ?? piecesOf({ sets }) };
}
function parseGear(saved) {
  if (!isRecord(saved))
    return EMPTY_GEAR;
  const builds = {};
  for (const [key, list] of Object.entries(isRecord(saved.builds) ? saved.builds : {})) {
    if (!Array.isArray(list))
      continue;
    builds[key] = list.flatMap((item) => {
      if (!isRecord(item) || typeof item.id !== "string")
        return [];
      const mains = isRecord(item.mains) ? item.mains : {};
      return [
        {
          id: item.id,
          name: typeof item.name === "string" ? item.name : "",
          ...parseWear(item),
          mains: {
            sands: strings(mains.sands),
            goblet: strings(mains.goblet),
            circlet: strings(mains.circlet)
          },
          ...typeof item.entry === "string" && item.entry !== "" && { entry: item.entry },
          ...isRecord(item.limits) && { limits: parseLimits(item.limits) }
        }
      ];
    });
  }
  const weights = {};
  for (const [key, value] of Object.entries(isRecord(saved.weights) ? saved.weights : {})) {
    if (!isRecord(value))
      continue;
    const own = {};
    for (const stat of WEIGHTED) {
      const weight = value[stat];
      if (typeof weight === "number" && weight > 0)
        own[stat] = Math.min(Math.round(weight), 100);
    }
    weights[key] = own;
  }
  const ranked = /* @__PURE__ */ new Set();
  const tiers = (Array.isArray(saved.tiers) ? saved.tiers : []).slice(0, TIER_COUNT).map(
    (tier) => strings(tier).filter((key) => {
      if (ranked.has(key))
        return false;
      ranked.add(key);
      return true;
    })
  );
  return {
    builds,
    picked: parsePicked(saved.picked),
    weights,
    tiers,
    kept: strings(saved.kept),
    pins: parsePins(saved.pins),
    parties: parseParties(saved.parties),
    marks: parseMarks(saved.marks)
  };
}
export {
  ANY,
  BUNDLED_PRESETS,
  BY_WEIGHTS,
  CURRENT,
  EMPTY_GEAR,
  LIMIT_STATS,
  MAIN_OPTIONS,
  MAIN_SLOTS,
  NO_NEED,
  PARTY_SIZE,
  PRESET_TAGS,
  ROLL_POINTS,
  TIER_COUNT,
  buildNeed,
  buildsOf,
  currentPresets,
  goalOf,
  isRange,
  limitTop,
  parseGear,
  piecesOf,
  presetBuilds,
  presetRole,
  rangesOf,
  setPresets,
  unratedGoblet,
  wearsSets,
  weightsOf,
  wornNeed,
  wornWay
};
