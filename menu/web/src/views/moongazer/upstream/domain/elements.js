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
    pyro: "UI_Buff_Element_Fire",
    hydro: "UI_Buff_Element_Water",
    anemo: "UI_Buff_Element_Wind",
    electro: "UI_Buff_Element_Electric",
    dendro: "UI_Buff_Element_Grass",
    cryo: "UI_Buff_Element_Ice",
    geo: "UI_Buff_Element_Rock"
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
