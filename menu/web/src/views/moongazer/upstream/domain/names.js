// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { names } from "./gameData.js";
import { text } from "../i18n.js";
import { isElement, isWeaponType } from "./elements.js";
export const NAME_KINDS = [
    "characters",
    "weapons",
    "artifactSets",
    "materials"
];
const tables = names;
export function unnamed(kind, keys) {
    return keys.filter((key)=>!Object.hasOwn(tables[kind], key));
}
const TWIN_ICONS = new Map([
    [
        10000005,
        "UI_AvatarIcon_PlayerBoy"
    ],
    [
        10000007,
        "UI_AvatarIcon_PlayerGirl"
    ]
]);
let travelerIcon;
export function setTraveler(twin) {
    travelerIcon = twin === undefined ? undefined : TWIN_ICONS.get(twin);
}
export function lookup(kind, key) {
    if (kind === "characters" && key === "Traveler") {
        return {
            name: text.names.traveler,
            icon: travelerIcon
        };
    }
    const entry = Object.hasOwn(tables[kind], key) ? tables[kind][key] ?? {
        name: key
    } : {
        name: text.names.unknown(key)
    };
    return kind === "characters" && key.startsWith("Traveler") && travelerIcon ? {
        ...entry,
        icon: travelerIcon
    } : entry;
}
const characters = names.characters;
export function characterProfile(key) {
    return Object.hasOwn(characters, key) ? characters[key]?.profile : undefined;
}
export function characterData(key) {
    const entry = Object.hasOwn(characters, key) ? characters[key] : undefined;
    return {
        ...lookup("characters", key),
        rarity: entry?.rarity,
        element: isElement(entry?.element) ? entry.element : undefined,
        weapon: isWeaponType(entry?.weapon) ? entry.weapon : undefined
    };
}
export function constellations(key) {
    return Object.hasOwn(characters, key) ? characters[key]?.constellations ?? [] : [];
}
export function characterTalents(key) {
    const entry = Object.hasOwn(characters, key) ? characters[key] : undefined;
    return {
        talents: entry?.talents,
        passives: entry?.passives ?? []
    };
}
const weapons = names.weapons;
export function weaponData(key) {
    const entry = Object.hasOwn(weapons, key) ? weapons[key] : undefined;
    return {
        ...lookup("weapons", key),
        rarity: entry?.rarity,
        type: isWeaponType(entry?.type) ? entry.type : undefined,
        flavor: entry?.flavor
    };
}
export function weaponPassive(key, refinement) {
    const passive = Object.hasOwn(weapons, key) ? weapons[key]?.passive : undefined;
    if (!passive) return undefined;
    const at = Math.min(Math.max(refinement, 1), passive.values.length) - 1;
    const values = passive.values[at] ?? [];
    const shared = passive.parts.length === 1;
    const segments = (passive.parts[at] ?? passive.parts[0] ?? []).flatMap((part, i)=>{
        const all = shared ? passive.values.map((row)=>row[i] ?? "") : [];
        const differ = all.some((value)=>value !== all[0]);
        const value = {
            text: values[i] ?? "",
            highlight: true
        };
        if (differ) value.byRefinement = {
            values: all,
            current: at
        };
        return [
            {
                text: part,
                highlight: false
            },
            value
        ];
    });
    return {
        name: passive.name,
        segments: segments.filter((segment)=>segment.text !== "")
    };
}
const artifactSets = names.artifactSets;
export function setEffects(key) {
    return Object.hasOwn(artifactSets, key) ? artifactSets[key]?.effects ?? [] : [];
}
export const MATERIAL_TABS = [
    "develop",
    "currency",
    "specialty",
    "food",
    "material",
    "item",
    "other"
];
function isMaterialTab(value) {
    return MATERIAL_TABS.some((tab)=>tab === value);
}
const materials = names.materials;
// 最新图鉴为养成素材提供掉落怪物名称和图标，旧数据缺失时保持为空。
const drops = names.drops ?? {};
const materialTypes = names.materialTypes;
const typeNames = new Map(materialTypes.map((type)=>[
        type.id,
        type.name
    ]));
export function materialTypeName(id) {
    return typeNames.get(id) ?? id;
}
export function materialData(key) {
    const entry = Object.hasOwn(materials, key) ? materials[key] : undefined;
    const type = entry?.type === undefined ? undefined : materialTypes[entry.type];
    return {
        ...lookup("materials", key),
        rarity: entry?.rarity,
        type: type?.name,
        typeId: type?.id,
        typeOrder: type ? entry?.type : undefined,
        tab: isMaterialTab(type?.tab) ? type.tab : "other",
        drops: Object.hasOwn(drops, key) ? drops[key] : undefined
    };
}
