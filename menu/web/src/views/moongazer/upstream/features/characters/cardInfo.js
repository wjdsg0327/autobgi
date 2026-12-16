// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { talentLevels, wielderKey } from "../../domain/builds.js";
import { artifactMarks } from "../../domain/artifactMark.js";
import { lookup, weaponData } from "../../domain/names.js";
import { lang, text } from "../../i18n.js";
const TALENTS = [
    "auto",
    "skill",
    "burst"
];
export function traits({ weapon }) {
    return weapon ? text.game.weaponTypes[weapon] : "";
}
export function cardInfos({ characters, weapons, artifacts, characterInfo }) {
    const weaponOf = new Map();
    for (const weapon of weapons){
        if (weapon.location && !weaponOf.has(weapon.location)) weaponOf.set(weapon.location, weapon);
    }
    const piecesOf = new Map();
    for (const artifact of artifacts){
        if (!artifact.location) continue;
        const pieces = piecesOf.get(artifact.location) ?? [];
        pieces.push(artifact);
        piecesOf.set(artifact.location, pieces);
    }
    return new Map(characters.map((character)=>{
        const wielder = wielderKey(character.key);
        const weapon = weaponOf.get(wielder);
        // 复用装备分组计算评分；没有装备或奇偶人偶时不提供评分。
        const pieces = piecesOf.get(wielder);
        const levels = talentLevels(character);
        return [
            character.key,
            {
                talents: TALENTS.map((key)=>({
                        key,
                        ...levels[key]
                    })),
                friendship: characterInfo.get(character.key)?.friendship,
                weapon: weapon && weaponInfo(weapon),
                sets: equippedSets(pieces),
                mark: pieces && artifactMarks(character, weapon, pieces)
            }
        ];
    }));
}
function weaponInfo(weapon) {
    const { name, icon, rarity } = weaponData(weapon.key);
    return {
        key: weapon.key,
        name,
        icon,
        rarity,
        refinement: weapon.refinement
    };
}
function equippedSets(pieces) {
    if (!pieces) return undefined;
    const sets = new Map();
    for (const { setKey, rarity } of pieces){
        const set = sets.get(setKey);
        if (set) {
            set.count += 1;
            set.rarity = Math.max(set.rarity, rarity);
        } else {
            const { name, icon } = lookup("artifactSets", setKey);
            sets.set(setKey, {
                key: setKey,
                name,
                icon,
                rarity,
                count: 1
            });
        }
    }
    return [
        ...sets.values()
    ].filter((set)=>set.count >= 2).sort((a, b)=>b.count - a.count || a.name.localeCompare(b.name, lang));
}
