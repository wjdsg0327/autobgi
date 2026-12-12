// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { familyOptions, isUnknown } from "../../domain/customCharacter.js";
import { weaponFamilyOptions } from "../../domain/customWeapon.js";
import { materialData } from "../../domain/names.js";
import { SPECIALTY_GROUP, summaryGroup, WEEKLY_BOSS_GROUP, WORLD_BOSS_GROUP } from "../../domain/plan.js";
import { CHARACTER_EXP, WEAPON_EXP } from "../../domain/planner.js";
import { text } from "../../i18n.js";
const p = text.planner;
const r = text.resinPlan;
const SOURCES = [
    "worldBoss",
    "weeklyBoss",
    "exp",
    "mora",
    "specialty",
    "enemy",
    "weaponExp"
];
const GEMS = new Set(familyOptions("gem").flat());
const ENEMY = new Set([
    familyOptions("common"),
    weaponFamilyOptions("elite"),
    weaponFamilyOptions("common")
].flat(2));
function sourceOf(key) {
    if (key === CHARACTER_EXP) return "exp";
    if (key === WEAPON_EXP) return "weaponExp";
    if (key === "Mora") return "mora";
    const group = summaryGroup(key);
    if (group === WORLD_BOSS_GROUP || GEMS.has(key)) return "worldBoss";
    if (group === WEEKLY_BOSS_GROUP) return "weeklyBoss";
    if (group === SPECIALTY_GROUP) return "specialty";
    return ENEMY.has(key) ? "enemy" : undefined;
}
export function shortBySource(totals) {
    const short = Object.fromEntries(SOURCES.map((source)=>[
            source,
            []
        ]));
    for (const total of totals.values()){
        if (isUnknown(total.key) || total.have >= total.need) continue;
        const source = sourceOf(total.key);
        if (source) short[source].push(total);
    }
    return short;
}
export function blossomText(short) {
    const parts = [
        "exp",
        "mora"
    ].filter((source)=>short[source].length > 0);
    return parts.length > 0 ? parts.map((source)=>r.blossomParts[source]).join(p.listSeparator) : undefined;
}
export function freeText(short) {
    const parts = [
        "specialty",
        "enemy"
    ].flatMap((source)=>short[source].length > 0 ? [
            r.freeParts[source](short[source].length)
        ] : []);
    if (short.weaponExp.length > 0) parts.push(r.freeParts.weaponExp);
    return parts.length > 0 ? parts.join(p.listSeparator) : undefined;
}
export function tomorrowLine(totals) {
    return r.tomorrow(totals.map((total)=>materialData(total.key).name).join(p.listSeparator));
}
