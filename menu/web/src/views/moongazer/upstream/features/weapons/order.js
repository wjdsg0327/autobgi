// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { lookup, weaponData } from "../../domain/names.js";
import { lang } from "../../i18n.js";
export function weaponRows(weapons) {
    return weapons.map((weapon, id)=>({
            id,
            weapon,
            ...weaponData(weapon.key),
            wielder: weapon.location ? lookup("characters", weapon.location) : undefined
        }));
}
export function weaponCounts(rows) {
    const count = (test)=>rows.filter(test).length;
    return {
        total: rows.length,
        five: count((row)=>row.rarity === 5),
        four: count((row)=>row.rarity === 4),
        equipped: count((row)=>row.weapon.location !== "")
    };
}
export const WEAPON_SORTS = [
    "rarity",
    "level",
    "refinement"
];
const VALUES = {
    rarity: (row)=>row.rarity ?? 0,
    level: (row)=>row.weapon.level,
    refinement: (row)=>row.weapon.refinement
};
export function visibleWeapons(rows, options) {
    const sorts = [
        options.sort,
        ...WEAPON_SORTS.filter((sort)=>sort !== options.sort)
    ];
    return rows.filter((row)=>options.type === null || row.type === options.type).filter((row)=>!options.onlyFree || row.weapon.location === "").sort((a, b)=>sorts.reduce((order, sort)=>order || VALUES[sort](b) - VALUES[sort](a), 0) || a.name.localeCompare(b.name, lang) || a.weapon.key.localeCompare(b.weapon.key));
}
