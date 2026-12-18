// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
export const ELEMENTS = [
    "pyro",
    "hydro",
    "anemo",
    "electro",
    "dendro",
    "cryo",
    "geo"
];
export const ELEMENT_ICONS = {
    pyro: "UI_Icon_Element_Fire",
    hydro: "UI_Icon_Element_Water",
    anemo: "UI_Icon_Element_Wind",
    electro: "UI_Icon_Element_Electric",
    dendro: "UI_Icon_Element_Grass",
    cryo: "UI_Icon_Element_Ice",
    geo: "UI_Icon_Element_Rock"
};
// 元素字形的缩放与偏移校准，令游戏原图在方形图标框内视觉居中。
export const ELEMENT_FIT = {
    pyro: { scale: 1.125, x: -0.008, y: 0 }, hydro: { scale: 1.172, x: 0, y: 0 },
    anemo: { scale: 1.164, x: 0, y: -0.02 }, electro: { scale: 1.172, x: 0, y: 0 },
    dendro: { scale: 1.102, x: 0, y: 0.016 }, cryo: { scale: 1.094, x: -0.008, y: 0 }, geo: { scale: 1.18, x: 0, y: 0 }
};
export function isElement(value) {
    return ELEMENTS.some((element)=>element === value);
}
export const WEAPON_TYPES = [
    "sword",
    "claymore",
    "polearm",
    "bow",
    "catalyst"
];
// 武器类型使用游戏祈愿界面的白色图标。
export const WEAPON_TYPE_ICONS = {
    sword: "UI_GachaTypeIcon_Sword",
    claymore: "UI_GachaTypeIcon_Claymore",
    polearm: "UI_GachaTypeIcon_Pole",
    bow: "UI_GachaTypeIcon_Bow",
    catalyst: "UI_GachaTypeIcon_Catalyst"
};
export function isWeaponType(value) {
    return WEAPON_TYPES.some((type)=>type === value);
}
