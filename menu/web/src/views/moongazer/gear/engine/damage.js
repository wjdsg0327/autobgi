// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：应用伤害规则并评估战斗面板。许可见 ../../upstream/LICENSE。
import * as rules from "../../data/damageRules.js";
import { talentLevels } from "./builds.js";
import {
  BY_TITLE,
  byLevel,
  isReaction,
  REACTION_BASE,
  REACTIONS,
  SHIELD_BASE
} from "./damageReactions.js";
import { builds as data } from "./tables.js";
const BASE = ["hp", "atk", "def"];
class Item {
  base;
  plus;
  pct = 0;
  inc;
  constructor(base = 0, plus = 0, inc = 0) {
    this.base = base;
    this.plus = plus;
    this.inc = inc;
  }
  valueOf() {
    return this.base + this.plus + this.base * this.pct / 100;
  }
}
const TALENTS = ["a", "a2", "a3", "e", "q", "nightsoul", "stellar"];
const TALENT_STATS = ["pct", "multi", "plus", "dmg", "cpct", "cdmg", "def", "ignore"];
const ITEMS = [
  "mastery",
  "recharge",
  "cpct",
  "cdmg",
  "heal",
  "dmg",
  "phy",
  "coloringDmg",
  "shield"
];
const SUMS = ["elevated", "kx", "fykx", "fyplus", "fypct", "multi"];
const num = (value) => value === void 0 || value === null ? 0 : Number(value) || 0;
const calc = (item) => item instanceof Item ? item.valueOf() : typeof item === "number" ? item : 0;
const isObject = (value) => typeof value === "object" && value !== null;
const asFunction = (value) => typeof value === "function" ? value : void 0;
const settled = (value, meta) => asFunction(value)?.(meta) ?? value;
const TALENT_KEY = /^(a|a2|a3|e|q|nightsoul|stellar)(Def|Ignore|Dmg|Plus|Pct|Cpct|Cdmg|Multi)$/;
const ITEM_KEY = /^(mastery|cpct|cdmg|heal|recharge|dmg|phy|coloringDmg|shield)(Plus|Pct|Inc)?$/;
const BASE_KEY = /^(hp|def|atk)(Base|Plus|Pct|Inc)?$/;
function applier(key) {
  const talent = TALENT_KEY.exec(key);
  if (talent) {
    const of = talent[1];
    const stat = talent[2]?.toLowerCase();
    return (attr, value) => {
      attr[of][stat] += value;
    };
  }
  const item = ITEM_KEY.exec(key);
  if (item) {
    const of = item[1];
    const field = item[2]?.toLowerCase() ?? "plus";
    return (attr, value) => {
      attr[of][field] += value;
    };
  }
  const base = BASE_KEY.exec(key);
  if (base) {
    const of = base[1];
    const field = base[2]?.toLowerCase() ?? "plus";
    if (field !== "base") {
      return (attr, value) => {
        attr[of][field] += value;
      };
    }
    return (attr, value, panel) => {
      attr[of].base += value;
      attr[of].plus += value * panel[of].percent / 100;
    };
  }
  if (key === "enemyDef") {
    return (attr, value) => {
      attr.enemy.def += value;
    };
  }
  if (key === "ignore" || key === "enemyIgnore") {
    return (attr, value) => {
      attr.enemy.ignore += value;
    };
  }
  if (isReaction(key) || SUMS.includes(key)) {
    const of = key;
    return (attr, value) => {
      attr[of] += value;
    };
  }
  return void 0;
}
const steps = (start, step = start / 4) => Array.from({ length: 5 }, (_, refine) => start + step * refine);
const staticSteps = (key, start, step) => ({
  isStatic: true,
  refine: { [key]: steps(start, step) }
});
const ON_PANEL = {
  hpPct: "hp_",
  atkPct: "atk_",
  defPct: "def_",
  cpct: "critRate_",
  cdmg: "critDMG_",
  mastery: "eleMas",
  recharge: "enerRech_",
  heal: "heal_"
};
const panelBonuses = data.weaponBonuses;
const weaponRules = Object.assign(
  {},
  ...rules.weapons.map((file) => asFunction(file)?.(steps, staticSteps))
);
const setRules = isObject(rules.artifactSets) ? rules.artifactSets : {};
function setBuffs(setKey, count) {
  const name = rules.setNames[setKey];
  if (name === void 0)
    return [];
  const entry = setRules[name];
  return [2, 4].flatMap((need) => {
    const buffs = isObject(entry) && entry[need] || setRules[`${name}${need}`];
    return count >= need ? [buffs].flat().map((buff) => always(buff, (key) => key === "shield")) : [];
  });
}
function always(buff, counts) {
  if (!isObject(buff) || !buff.isStatic || !isObject(buff.data))
    return buff;
  const added = Object.entries(buff.data).filter(([key]) => counts(key));
  return { ...buff, isStatic: added.length === 0, data: Object.fromEntries(added) };
}
function weaponBuffs(weaponKey, refine) {
  const shown = Object.hasOwn(panelBonuses, weaponKey) ? panelBonuses[weaponKey] : void 0;
  const missing = (key) => shown?.[ON_PANEL[key] ?? ""] === void 0;
  return [weaponRules[rules.weaponNames[weaponKey] ?? ""]].flat().map((each) => {
    const buff = settled(each, {});
    if (!isObject(buff) || !isObject(buff.refine))
      return always(buff, missing);
    const values = Object.entries(buff.refine).map(([key, list]) => [
      key,
      num(Array.isArray(list) ? list[refine] : 0) * (num(buff.buffCount) || 1)
    ]);
    const data2 = { ...isObject(buff.data) ? buff.data : {}, ...Object.fromEntries(values) };
    return always({ ...buff, data: data2 }, missing);
  });
}
const loose = (title) => title.replace(/[\d\u53c4\u8086]+/g, "#");
function entryNamed(entries, title) {
  const wanted = loose(title);
  return entries.find((entry) => entry.title === title) ?? entries.find((entry) => loose(entry.title) === wanted) ?? entries.find((entry) => loose(entry.title).includes(wanted));
}
const CHINESE = {
  pyro: "火",
  hydro: "水",
  anemo: "风",
  electro: "雷",
  dendro: "草",
  cryo: "冰",
  geo: "岩"
};
const WEAPON_TYPES = {
  sword: "单手剑",
  claymore: "双手剑",
  polearm: "长柄武器",
  bow: "弓",
  catalyst: "法器"
};
const ENEMY_LEVEL = 103;
const MELT = /\u878d\u5316/;
const frozenCrit = (sets) => ({
  check: ({ frozen }) => frozen,
  data: { cpct: sets.some(([key, count]) => key === "BlizzardStrayer" && count >= 4) ? 35 : 15 }
});
function battleOf(character, weapon, sets) {
  const rule = Object.hasOwn(rules.characters, character.key) ? rules.characters[character.key] : void 0;
  if (!isObject(rule) || !Array.isArray(rule.details))
    return void 0;
  const levels = talentLevels(character);
  const tables = isObject(rule.talents) ? rule.talents : {};
  const talent = Object.fromEntries(
    [
      ["a", levels.auto],
      ["e", levels.skill],
      ["q", levels.burst]
    ].map(([key2, level2]) => [
      key2,
      Object.fromEntries(
        Object.entries(isObject(tables[key2]) ? tables[key2] : {}).map(([name, values]) => [
          name,
          Array.isArray(values) ? values[Math.max(level2.total, 1) - 1] : void 0
        ])
      )
    ])
  );
  const refine = Math.min(Math.max(weapon?.refinement ?? 1, 1), 5) - 1;
  const element = CHINESE[String(rule.element)] ?? "";
  const { level, constellation: cons } = character;
  const meta = {
    characterName: rule.name,
    level,
    cons,
    talent,
    trees: {},
    weapon: { name: rules.weaponNames[weapon?.key ?? ""] ?? "", affix: refine + 1 },
    refine,
    weaponTypeName: WEAPON_TYPES[String(rule.weaponType)] ?? "",
    element,
    calc
  };
  const worn = [...sets];
  const freezes = character.key === "Ganyu";
  const raw = [
    ...[settled(rule.buffs, meta)].flat(),
    ...weaponBuffs(weapon?.key ?? "", refine),
    ...worn.flatMap(([key2, count]) => setBuffs(key2, count)),
    ...freezes ? [frozenCrit(worn)] : []
  ];
  meta.mastery = raw.find((buff) => typeof buff === "string");
  const buffs = raw.filter((buff) => isObject(buff)).filter(
    (buff) => !buff.isStatic && isObject(buff.data) && (buff.cons === void 0 || cons >= num(buff.cons)) && (buff.maxCons === void 0 || cons <= num(buff.maxCons))
  ).sort((a, b) => num(a.sort ?? 1) - num(b.sort ?? 1)).map(
    (buff) => ({
      check: asFunction(buff.check),
      adds: Object.entries(buff.data).flatMap(([key2, value]) => {
        const apply = applier(key2);
        return apply ? [{ apply, value }] : [];
      })
    })
  );
  const defaults = settled(rule.defParams, meta);
  const params = isObject(defaults) ? defaults : {};
  const contextOf = (panel, own, currentTalent, frozen = false) => {
    const attr = attrOf(panel, String(rule.name));
    const context = { ...meta, attr, params: own, currentTalent, frozen };
    if (frozen)
      context.mastery = void 0;
    for (const { check, adds } of buffs) {
      if (check && !check(context))
        continue;
      for (const { apply, value } of adds) {
        apply(attr, num(typeof value === "function" ? value(context) : value), panel);
      }
    }
    return context;
  };
  const work = ({ title, run, raw: raw2 }, panel) => {
    const extra = settled(raw2.params, meta);
    const own = isObject(extra) ? { ...params, ...extra } : params;
    const frozen = freezes && !MELT.test(String(raw2.title));
    const context = contextOf(panel, own, String(raw2.talent ?? ""), frozen);
    const check = asFunction(raw2.check);
    if (check && !check(context))
      return void 0;
    const { hit, seen, fought } = hitter(context.attr, panel, level, element);
    const result = run(context, hit);
    if (!isObject(result) || typeof result.avg !== "number")
      return void 0;
    return { value: result.avg, title: String(settled(title, context)), ...seen, fought };
  };
  const outcome = (entry, panel) => {
    for (const way of entry.ways) {
      if (rule.stateful)
        for (const before of ways.slice(0, ways.indexOf(way)))
          before && work(before, panel);
      const found = work(way, panel);
      if (found)
        return found;
    }
    return { value: Number.NaN, title: entry.title, kind: "other" };
  };
  const bare = contextOf(EMPTY, params, "");
  const ways = rule.details.map((detail) => {
    const raw2 = asFunction(detail)?.(bare) ?? detail;
    if (!isObject(raw2) || raw2.isStatic || cons < num(raw2.cons))
      return void 0;
    const run = asFunction(raw2.dmg);
    return run && { title: raw2.title, run, raw: raw2 };
  });
  const details = ways.map((way) => {
    if (!way)
      return void 0;
    const others = ways.filter(
      (other) => other && other !== way && way.raw.dmgKey && other.raw.dmgKey === way.raw.dmgKey
    );
    const entry = { title: "", ways: [way, ...others].filter((each) => each !== void 0) };
    const { value, title } = outcome(entry, EMPTY);
    return Number.isNaN(value) ? void 0 : { ...entry, title };
  });
  const entries = details.filter((entry) => entry !== void 0);
  const key = settled(rule.defDmgKey, meta);
  const at = key ? rule.details.findIndex((detail) => isObject(detail) && detail.dmgKey === key) : num(settled(rule.defDmgIdx, meta));
  return {
    entries: entries.filter(({ title }, i) => entries.findIndex((e) => e.title === title) === i),
    usual: details[Math.max(at, 0)] ?? entries[0],
    outcome,
    critRate: (panel) => contextOf(panel, params, "").attr.cpct.valueOf()
  };
}
const NOTHING = { base: 1, total: 1, percent: 0 };
const EMPTY = {
  hp: NOTHING,
  atk: NOTHING,
  def: NOTHING,
  mastery: 0,
  recharge: 100,
  critRate: 5,
  critDamage: 50,
  heal: 0,
  dmg: 0,
  physical: 0
};
function attrOf(panel, characterName) {
  const stats = () => ({
    pct: 0,
    multi: 0,
    plus: 0,
    dmg: 0,
    cpct: 0,
    cdmg: 0,
    def: 0,
    ignore: 0
  });
  const base = (key) => new Item(panel[key].base, panel[key].total - panel[key].base);
  return {
    hp: base("hp"),
    atk: base("atk"),
    def: base("def"),
    mastery: new Item(panel.mastery),
    recharge: new Item(panel.recharge),
    cpct: new Item(panel.critRate),
    cdmg: new Item(panel.critDamage),
    heal: new Item(panel.heal),
    dmg: new Item(panel.dmg),
    phy: new Item(panel.physical),
    coloringDmg: new Item(),
    shield: new Item(100, 0, 100),
    a: stats(),
    a2: stats(),
    a3: stats(),
    e: stats(),
    q: stats(),
    nightsoul: stats(),
    stellar: stats(),
    elevated: 0,
    kx: 0,
    fykx: 0,
    fyplus: 0,
    fypct: 0,
    multi: 0,
    vaporize: 0,
    melt: 0,
    crystallize: 0,
    burning: 0,
    superConduct: 0,
    swirl: 0,
    electroCharged: 0,
    shatter: 0,
    overloaded: 0,
    bloom: 0,
    burgeon: 0,
    hyperBloom: 0,
    aggravate: 0,
    spread: 0,
    lunarBloom: 0,
    lunarCharged: 0,
    lunarCrystallize: 0,
    stellarConduct: 0,
    stellarSwirl: 0,
    stellarVortex: 0,
    enemy: { def: 0, ignore: 0 },
    characterName
  };
}
function hitter(attr, panel, level, element) {
  const seen = { kind: "other" };
  const used = {};
  const most = (known, value) => Math.max(known ?? value, value);
  const both = (avg) => ({ avg, dmg: avg });
  const strike = (percent, talent, named, flat, basic, dynamic, params) => {
    let ele = named ? BY_TITLE.get(named) ?? named : "";
    const { dynamicDmg = 0, dynamicPhy = 0, dynamicCpct = 0, dynamicCdmg = 0 } = dynamic || {};
    let bonus = 1 + (attr.dmg.base + attr.dmg.plus + dynamicDmg) / 100;
    if (ele === "phy")
      bonus = 1 + (attr.phy.base + attr.phy.plus + dynamicPhy) / 100;
    const scene = ele.split(",").includes("scene");
    if (ele === "coloringDmg" || scene) {
      if (panel.dmg > 0)
        bonus = Math.max(bonus - panel.dmg / 100, 1);
    }
    if (ele === "coloringDmg")
      bonus += (attr.coloringDmg.base + attr.coloringDmg.plus) / 100;
    if (scene && ele !== "scene")
      ele = ele.replace(/(,)?scene(,)?/g, "");
    let critRate = attr.cpct.base + attr.cpct.plus + dynamicCpct;
    let critDamage = attr.cdmg.base + attr.cdmg.plus + dynamicCdmg;
    let { def, ignore } = attr.enemy;
    let multi = attr.multi;
    let plus = 0;
    let rate = percent;
    for (const each of talent ? talent.split(",") : []) {
      const stats = TALENTS.includes(each) ? attr[each] : void 0;
      if (!stats)
        continue;
      rate += stats.pct;
      bonus += stats.dmg / 100;
      critRate += stats.cpct;
      critDamage += stats.cdmg;
      def += stats.def;
      ignore += stats.ignore;
      multi += stats.multi;
      plus += stats.plus;
    }
    const share = (bonus - 1) * 100;
    if (ele === "phy")
      used.physical = most(used.physical, share);
    else
      used.dmg = most(used.dmg, share);
    const resisted = resistance(
      10 - (ele === "swirl" ? attr.fykx : ele === "coloringDmg" ? attr.kx + attr.fykx : attr.kx)
    );
    const defense = (level + 100) / (level + 100 + (ENEMY_LEVEL + 100) * (1 - def / 100) * (1 - ignore / 100));
    const reaction = isReaction(ele) ? REACTIONS[ele] : void 0;
    let boost = 1;
    let base = 1;
    if (reaction && isReaction(ele)) {
      const [factor, half] = reaction.mastery;
      const mastery = attr.mastery.valueOf();
      boost = 1 + attr[ele] / 100 + factor * mastery / (mastery + half);
      base = reaction.base({ element, talent: talent || "", params: params || {} });
    }
    const scaled = basic ? flat : attr.atk.valueOf() * rate / 100;
    const dealt = scaled * (1 + multi / 100) + plus;
    const crit = () => {
      seen.critRate = Math.max(seen.critRate ?? 0, critRate);
      used.critDamage = most(used.critDamage, critDamage);
      return 1 + Math.max(0, Math.min(critRate, 100)) / 100 * (critDamage / 100);
    };
    if (ele !== "crystallize")
      seen.kind = "damage";
    switch (ele) {
      case "vaporize":
      case "melt":
        return both(dealt * bonus * crit() * defense * resisted * boost * base);
      case "burning":
      case "superConduct":
      case "swirl":
      case "electroCharged":
      case "shatter":
      case "overloaded":
      case "bloom":
      case "burgeon":
      case "hyperBloom": {
        const scaling = byLevel(REACTION_BASE, level) * (1 + attr.fypct / 100);
        return both((scaling * boost * base + attr.fyplus) * resisted);
      }
      case "lunarBloom":
      case "lunarCharged":
      case "lunarCrystallize":
      case "stellarConduct":
      case "stellarSwirl": {
        const scaling = (dealt || byLevel(REACTION_BASE, level)) * (1 + attr.fypct / 100);
        const elevated = 1 + attr.elevated / 100;
        return both((scaling * boost * base + attr.fyplus) * elevated * resisted * crit());
      }
      case "crystallize":
        return shield(boost * byLevel(SHIELD_BASE, level));
      case "aggravate":
      case "spread": {
        const added = byLevel(REACTION_BASE, level) * boost * base;
        return both((dealt + added) * bonus * crit() * defense * resisted);
      }
      default:
        return both(dealt * bonus * crit() * defense * resisted);
    }
  };
  const heal = (amount) => {
    if (seen.kind === "other")
      seen.kind = "heal";
    return both(amount * (1 + (attr.heal.valueOf() + attr.heal.inc) / 100));
  };
  const shield = (amount) => {
    if (seen.kind === "other")
      seen.kind = "shield";
    return both(amount * attr.shield.valueOf() / 100 * attr.shield.inc / 100);
  };
  const hit = (percent = 0, talent = false, ele = false, flat = 0, mode = "talent", dynamic = false, params = false) => strike(percent, talent, ele, flat, mode === "basic", dynamic, params);
  Object.assign(hit, {
    basic: (flat = 0, talent = false, ele = false, dynamic = false, params = false) => strike(0, talent, ele, flat, true, dynamic, params),
    reaction: (ele = false, params = false, talent = "fy") => strike(0, talent, ele, 0, true, false, params),
    dynamic: (percent = 0, talent = false, dynamic = false, ele = false, params = false) => strike(percent, talent, ele, 0, false, dynamic, params),
    swirl: () => strike(0, "fy", "swirl", 0, false, false, false),
    heal,
    shield
  });
  const fought = () => ({
    hp: attr.hp.valueOf(),
    atk: attr.atk.valueOf(),
    def: attr.def.valueOf(),
    eleMas: attr.mastery.valueOf(),
    critRate_: seen.critRate ?? attr.cpct.valueOf(),
    critDMG_: used.critDamage ?? attr.cdmg.valueOf(),
    enerRech_: attr.recharge.valueOf(),
    heal_: attr.heal.valueOf(),
    elemental: used.dmg ?? attr.dmg.valueOf(),
    physical_dmg_: used.physical ?? attr.phy.valueOf()
  });
  return { hit, seen, fought };
}
function resistance(left) {
  if (left >= 75)
    return 1 / (1 + 4 * left / 100);
  return left >= 0 ? (100 - left) / 100 : 1 - left / 200;
}
export {
  battleOf,
  entryNamed,
  resistance
};
