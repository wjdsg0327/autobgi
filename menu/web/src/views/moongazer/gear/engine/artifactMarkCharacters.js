// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：按角色调整词条权重。许可见 ../../upstream/LICENSE。
const critValue = ({ critRate_, critDMG_ }) => critRate_ * 2 + critDMG_;
function forDamage(weights, least = 240) {
  return (own, { stats }) => critValue(stats) >= least ? { weights: { ...own, ...weights }, causes: ["crit"] } : void 0;
}
function fromConstellation(least, weights) {
  return (own, { constellation }) => constellation >= least ? { weights: { ...own, ...weights }, causes: ["constellation"] } : void 0;
}
function withWeapon(weapon, weights) {
  return (own, worn) => worn.weapon === weapon ? { weights: { ...own, ...weights }, causes: [{ weapon }] } : void 0;
}
function withSet(set, weights) {
  return (own, { fours }) => fours.has(set) ? { weights: { ...own, ...weights }, causes: [{ set }] } : void 0;
}
const MASTERY = { stat: "eleMas" };
function withMastery(enough, weights) {
  return (own, { stats }) => enough(stats.eleMas) ? { weights: { ...own, ...weights }, causes: [MASTERY] } : void 0;
}
const noMastery = withMastery((mastery) => mastery < 50, { atk: 85, mastery: 0 });
function all(...rules2) {
  return (own, worn) => {
    const change = { weights: own, causes: [] };
    for (const rule of rules2) {
      const next = rule(change.weights, worn);
      if (!next)
        continue;
      change.weights = next.weights;
      change.causes.push(...next.causes);
    }
    return change.causes.length > 0 ? change : void 0;
  };
}
const DAMAGE = { cpct: 100, cdmg: 100, dmg: 100 };
const SUPERCONDUCT = "DisenchantmentInDeepShadow";
const rules = {
  Aino: forDamage({ ...DAMAGE, atk: 75, mastery: 75, recharge: 40 }),
  Alyosha: forDamage(DAMAGE),
  Arlecchino: noMastery,
  Baizhu: fromConstellation(6, { ...DAMAGE, atk: 75, recharge: 35 }),
  Barbara: (own, worn) => {
    const weights = { ...DAMAGE, hp: 50, atk: 75, mastery: 75, recharge: 30, heal: 50 };
    const change = forDamage(weights)(own, worn);
    return change && { ...change, fixed: true };
  },
  Beidou: forDamage({ ...DAMAGE, hp: 0, atk: 75, mastery: 45 }),
  Bennett: forDamage({ ...DAMAGE, atk: 100, recharge: 75 }),
  Candace: forDamage({ ...DAMAGE, atk: 75, mastery: 75, recharge: 75 }),
  Charlotte: forDamage({ ...DAMAGE, atk: 85 }),
  Chevreuse: forDamage({ ...DAMAGE, atk: 75 }),
  Citlali: all(fromConstellation(4, { recharge: 75 }), forDamage({ ...DAMAGE, atk: 80 })),
  Collei: forDamage({ ...DAMAGE, atk: 75, mastery: 75, recharge: 75 }),
  Columbina: (own, worn) => {
    const weapon = worn.weapon === "NocturnesCurtainCall";
    const constellation = worn.constellation >= 4;
    if (!weapon && !constellation)
      return void 0;
    const less = (weapon ? 15 : 0) + (constellation ? 15 : 0);
    return {
      weights: { ...own, recharge: (own.recharge ?? 0) - less },
      causes: [
        ...weapon ? [{ weapon: "NocturnesCurtainCall" }] : [],
        ...constellation ? ["constellation"] : []
      ]
    };
  },
  Cyno: all(
    withSet(SUPERCONDUCT, { mastery: 100, dmg: 0, recharge: 40 }),
    (own, worn) => worn.fours.has(SUPERCONDUCT) ? withWeapon("StaffOfTheScarletSands", { atk: 50 })(own, worn) : void 0
  ),
  Danica: all(
    fromConstellation(1, { recharge: 50 }),
    forDamage({ cpct: 100, cdmg: 100, mastery: 60 })
  ),
  Dahlia: forDamage({ ...DAMAGE, atk: 75 }),
  Dehya: (_, { stats, mains }) => {
    const hp = [mains.sands, mains.goblet, mains.circlet].every((main) => main === "hp_");
    return hp && stats.hp.total > 4e4 && critValue(stats) < 100 ? {
      weights: { hp: 100, atk: 30, cpct: 41, cdmg: 41, recharge: 30 },
      causes: [{ stat: "hp" }],
      fixed: true
    } : { weights: { ...DAMAGE, hp: 75, atk: 75, recharge: 75 }, causes: [] };
  },
  Diona: forDamage({ ...DAMAGE, atk: 75, mastery: 85, recharge: 90 }),
  Dori: forDamage({ ...DAMAGE, atk: 75, mastery: 75, recharge: 75 }),
  Durin: (own, { constellation, mains }) => constellation >= 1 && mains.goblet === "atk_" ? {
    weights: { ...own, atk: 100, mastery: 30, dmg: 80 },
    causes: ["constellation", "mains"]
  } : void 0,
  Escoffier: (own, { constellation, stats, weaponStat }) => {
    if (stats.enerRech_ < (weaponStat === "enerRech_" ? 220 : 200))
      return void 0;
    const more = constellation >= 2;
    return {
      weights: { ...own, atk: more ? 100 : 75, cpct: 0, cdmg: 0, dmg: 0, recharge: 100 },
      causes: [{ stat: "enerRech_" }, ...more ? ["constellation"] : []]
    };
  },
  Flins: (own, worn) => withWeapon("BloodsoakedRuins", { recharge: (own.recharge ?? 0) - 5 })(own, worn),
  Furina: (own, { constellation, stats, weapon }) => {
    const support = weapon && Object.hasOwn(FURINA_SUPPORT, weapon) && FURINA_SUPPORT[weapon];
    if (support && stats.enerRech_ >= support.recharge) {
      const none = { hp: 0, mastery: 0, cpct: 0, cdmg: 0, dmg: 0, recharge: 100 };
      return {
        weights: { ...own, ...none, ...support.weights },
        causes: [{ weapon }, { stat: "enerRech_" }]
      };
    }
    if (constellation < 4)
      return void 0;
    const weights = { ...own, recharge: 75, ...constellation >= 6 && { mastery: 45 } };
    return { weights, causes: ["constellation"] };
  },
  Ganyu: withSet("BlizzardStrayer", { mastery: 0, recharge: 55 }),
  Gorou: all(
    (own, { constellation, mains }) => constellation >= 4 && mains.circlet === "heal_" ? { weights: { ...own, heal: 100 }, causes: ["constellation", "mains"] } : void 0,
    forDamage({ ...DAMAGE, atk: 75, def: 100, recharge: 55 })
  ),
  Iansan: forDamage(DAMAGE),
  Ifa: forDamage(DAMAGE),
  Jahoda: forDamage({ ...DAMAGE, mastery: 75 }),
  Jean: forDamage({ ...DAMAGE, recharge: 75 }),
  KaedeharaKazuha: fromConstellation(6, { ...DAMAGE, atk: 75, recharge: 55 }),
  Kaeya: forDamage({ ...DAMAGE, atk: 75, mastery: 75, recharge: 30 }),
  KamisatoAyaka: withMastery((mastery) => mastery > 120, { mastery: 75 }),
  KamisatoAyato: (_, { stats }) => stats.eleMas > 120 ? {
    weights: { ...DAMAGE, hp: 45, atk: 60, mastery: 60, recharge: 30 },
    causes: [MASTERY],
    fixed: true
  } : void 0,
  Keqing: withMastery((mastery) => mastery >= 80, { mastery: 75 }),
  Kinich: (own, { constellation }) => constellation >= 1 ? {
    weights: { ...own, atk: 100, ...constellation >= 4 && { recharge: 35 } },
    causes: ["constellation"]
  } : void 0,
  Kirara: forDamage({ ...DAMAGE, hp: 50, atk: 75, recharge: 30 }),
  Klee: noMastery,
  KukiShinobu: forDamage({ ...DAMAGE, atk: 75 }),
  LanYan: forDamage({ ...DAMAGE, mastery: 80 }),
  Lauma: forDamage({ atk: 50, cpct: 100, cdmg: 100 }),
  Layla: forDamage({ ...DAMAGE, atk: 75, recharge: 35 }),
  Lisa: forDamage({ ...DAMAGE, atk: 75, mastery: 30, recharge: 75 }),
  Lynette: forDamage({ ...DAMAGE, atk: 75, recharge: 75 }),
  Mavuika: noMastery,
  Mika: forDamage({ ...DAMAGE, atk: 75, phy: 100, recharge: 55 }),
  Mitya: fromConstellation(1, { recharge: 40 }),
  Mona: all(
    withWeapon("FavoniusCodex", { atk: 0, mastery: 0, cpct: 100, cdmg: 0, recharge: 100, dmg: 0 }),
    withWeapon("ThrillingTalesOfDragonSlayers", {
      atk: 0,
      mastery: 0,
      cpct: 0,
      cdmg: 0,
      recharge: 100,
      dmg: 0
    })
  ),
  Mualani: fromConstellation(4, { recharge: 30 }),
  Navia: (own, { constellation }) => constellation >= 1 ? {
    weights: {
      ...own,
      recharge: (own.recharge ?? 0) - 10,
      ...constellation >= 6 && { atk: 100 }
    },
    causes: ["constellation"]
  } : void 0,
  Neuvillette: withWeapon("TomeOfTheEternalFlow", { recharge: 40 }),
  Nilou: fromConstellation(6, DAMAGE),
  Noelle: (own, worn) => {
    const change = forDamage({ ...DAMAGE, atk: 50, recharge: 70 })(own, worn);
    const elemental = worn.mains.goblet?.endsWith("_dmg_") && worn.mains.goblet !== "physical_dmg_";
    if (!change || elemental || worn.stats.eleMas <= 80)
      return change;
    return {
      weights: { ...change.weights, atk: 30, dmg: 0, mastery: 100 },
      causes: ["crit", MASTERY]
    };
  },
  Odette: fromConstellation(4, { recharge: 50 }),
  Prune: forDamage(DAMAGE),
  Qiqi: forDamage({ ...DAMAGE, phy: 95 }),
  RaidenShogun: withMastery((mastery) => mastery > 500, {
    atk: 50,
    cpct: 50,
    cdmg: 50,
    mastery: 100,
    dmg: 50,
    recharge: 50
  }),
  Rosaria: forDamage({ atk: 75, cdmg: 100, dmg: 100, phy: 80, recharge: 30 }, 255),
  Sandrone: fromConstellation(2, { atk: 100 }),
  SangonomiyaKokomi: all(
    withMastery((mastery) => mastery < 50, { mastery: 0 }),
    (own, { mains }) => [mains.sands, mains.goblet, mains.circlet].includes("eleMas") ? { weights: { ...own, mastery: 100 }, causes: ["mains"] } : void 0
  ),
  Sayu: forDamage({ ...DAMAGE, atk: 75, mastery: 100, recharge: 55 }),
  Shenhe: all(forDamage(DAMAGE), fromConstellation(1, { recharge: 75 })),
  Sigewinne: fromConstellation(6, { dmg: 100, recharge: 100, heal: 90 }),
  Sucrose: forDamage({ ...DAMAGE, atk: 75, recharge: 75 }),
  Thoma: forDamage({ ...DAMAGE, atk: 75, mastery: 75, recharge: 75 }),
  Varesa: fromConstellation(6, { recharge: 0 }),
  Wriothesley: withSet(SUPERCONDUCT, { atk: 100, mastery: 100, dmg: 0 }),
  Xianyun: (own, worn) => {
    const weapon = worn.weapon === "CranesEchoingCall";
    const constellation = worn.constellation >= 1;
    if (!weapon && !constellation)
      return void 0;
    const less = (weapon ? 30 : 0) + (constellation ? 30 : 0);
    return {
      weights: {
        ...own,
        recharge: (own.recharge ?? 0) - less,
        ...worn.constellation >= 6 && { ...DAMAGE, heal: 95 }
      },
      causes: [
        ...weapon ? [{ weapon: "CranesEchoingCall" }] : [],
        ...constellation ? ["constellation"] : []
      ]
    };
  },
  Xilonen: forDamage({ ...DAMAGE, recharge: 55, heal: 70 }),
  Xingqiu: withMastery((mastery) => mastery > 120, { mastery: 75 }),
  YaeMiko: withSet(SUPERCONDUCT, { atk: 100, mastery: 100, dmg: 0 }),
  Yaoyao: forDamage({ ...DAMAGE, atk: 75, recharge: 75 }),
  Yelan: all(
    (own, worn) => worn.fours.has("EmblemOfSeveredFate") ? void 0 : fromConstellation(1, { recharge: 55 })(own, worn),
    withMastery((mastery) => mastery > 80, { mastery: 75 }),
    withWeapon("AquaSimulacra", { hp: 100 })
  ),
  Yoimiya: noMastery,
  YumemizukiMizuki: all(
    (own, worn) => {
      const weights = { cpct: 100, cdmg: 100, recharge: 50 };
      return withSet("ScarletProof", weights)(own, worn) ?? forDamage(weights, 200)(own, worn);
    },
    fromConstellation(4, { recharge: 30 })
  ),
  YunJin: (own, worn) => {
    const { circlet } = worn.mains;
    if (circlet !== "critRate_" && circlet !== "critDMG_" && circlet !== "def_")
      return void 0;
    return forDamage({ ...DAMAGE, atk: 75, def: 100, recharge: 75 })(own, worn);
  },
  Zhongli: (own, worn) => {
    const damage = critValue(worn.stats) > 240;
    const mastery = damage && worn.stats.eleMas > 100;
    const favonius = worn.weapon === "FavoniusLance";
    if (!damage && !favonius)
      return void 0;
    return {
      weights: {
        ...own,
        cpct: 100,
        ...damage && { ...DAMAGE, hp: 80, atk: 75, recharge: 30 },
        ...mastery && { mastery: 100 }
      },
      causes: [
        ...favonius ? [{ weapon: "FavoniusLance" }] : [],
        ...damage ? ["crit"] : [],
        ...mastery ? [MASTERY] : []
      ],
      fixed: true
    };
  },
  Zibai: withWeapon("FluteOfEzpitzal", { def: 75 })
};
const FURINA_SUPPORT = {
  FavoniusSword: { recharge: 250, weights: { cpct: 100 } },
  FreedomSworn: { recharge: 220, weights: {} },
  KeyOfKhajNisut: { recharge: 220, weights: { hp: 100 } },
  PeakPatrolSong: { recharge: 220, weights: { def: 100 } }
};
const TRAVELER = { ...DAMAGE, atk: 75, mastery: 75, recharge: 55 };
const TRAVELERS = {
  TravelerGeo: { ...TRAVELER, mastery: 0 },
  TravelerElectro: { ...TRAVELER, recharge: 75 },
  TravelerHydro: { ...TRAVELER, hp: 75 },
  TravelerCryo: { ...TRAVELER, dmg: 0 }
};
function characterWeights(characterKey, own, worn) {
  if (characterKey.startsWith("Traveler")) {
    const weights = Object.hasOwn(TRAVELERS, characterKey) ? TRAVELERS[characterKey] : void 0;
    return { weights: weights ?? TRAVELER, causes: [], fixed: true };
  }
  const rule = Object.hasOwn(rules, characterKey) ? rules[characterKey] : void 0;
  return rule?.(own, worn) ?? { weights: own, causes: [] };
}
export {
  characterWeights
};
