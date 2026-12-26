// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { count, list, ms, num, record, str } from "./json.js";
export const SLOTS = [
    "flower",
    "plume",
    "sands",
    "goblet",
    "circlet"
];
// 圣遗物五个部位使用游戏背包筛选界面的图标。
export const SLOT_ICONS = {
    flower: "UI_BtnIcon_RelicType1",
    plume: "UI_BtnIcon_RelicType2",
    sands: "UI_BtnIcon_RelicType3",
    goblet: "UI_BtnIcon_RelicType4",
    circlet: "UI_BtnIcon_RelicType5"
};
function isSlot(value) {
    return SLOTS.some((slot)=>slot === value);
}
function substats(value) {
    return (list(value) ?? []).flatMap((item)=>{
        const key = str(record(item)?.key);
        const amount = num(record(item)?.value);
        return key && amount !== undefined ? [
            {
                key,
                value: amount
            }
        ] : [];
    });
}
export function characters(value) {
    return (list(value) ?? []).flatMap((item)=>{
        const raw = record(item);
        const key = str(raw?.key);
        if (!raw || !key) return [];
        const talent = record(raw.talent);
        return [
            {
                key,
                level: count(raw.level),
                ascension: count(raw.ascension),
                constellation: count(raw.constellation),
                talent: {
                    auto: count(talent?.auto),
                    skill: count(talent?.skill),
                    burst: count(talent?.burst)
                }
            }
        ];
    });
}
export function weapons(value) {
    return (list(value) ?? []).flatMap((item)=>{
        const raw = record(item);
        const key = str(raw?.key);
        if (!raw || !key) return [];
        return [
            {
                key,
                level: count(raw.level),
                ascension: count(raw.ascension),
                refinement: count(raw.refinement),
                location: str(raw.location) ?? "",
                lock: raw.lock === true,
                guid: str(raw.gi_guid)
            }
        ];
    });
}
export function artifacts(value) {
    return (list(value) ?? []).flatMap((item)=>{
        const raw = record(item);
        const setKey = str(raw?.setKey);
        const mainStatKey = str(raw?.mainStatKey);
        if (!raw || !setKey || !mainStatKey || !isSlot(raw.slotKey)) return [];
        return [
            {
                setKey,
                slotKey: raw.slotKey,
                level: count(raw.level),
                rarity: count(raw.rarity),
                mainStatKey,
                location: str(raw.location) ?? "",
                lock: raw.lock === true,
                guid: str(raw.gi_guid),
                substats: substats(raw.substats),
                unactivatedSubstats: substats(raw.unactivatedSubstats),
                totalRolls: num(raw.totalRolls),
                // Leyline 按副词条索引和强化档位记录每次出现及强化，各占一位数字。
                rolls: str(raw.gi_rolls),
                astralMark: raw.astralMark === true,
                elixirCrafted: raw.elixirCrafted === true || raw.elixerCrafted === true
            }
        ];
    });
}
export function materials(value) {
    const counts = new Map();
    for (const [key, entry] of Object.entries(record(value) ?? {})){
        const n = num(entry);
        if (n !== undefined) counts.set(key, n);
    }
    return counts;
}
export function characterInfo(value) {
    const info = new Map();
    for (const [key, entry] of Object.entries(record(value) ?? {})){
        const raw = record(entry);
        if (raw) info.set(key, {
            friendship: num(raw.friendship),
            obtainedAt: ms(raw.obtainedAt)
        });
    }
    return info;
}
