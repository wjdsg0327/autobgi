// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { overview as data } from "./gameData.js";
import { text } from "../i18n.js";
import { isElement } from "./elements.js";
const table = data;
const toMs = (seconds)=>seconds === undefined ? undefined : seconds * 1000;
export function profilePictureIcon(id) {
    return table.profilePictures[String(id)];
}
export function profileFrameIcon(id) {
    return table.profileFrames[String(id)];
}
export function nameCardPicture(id) {
    return table.nameCards[String(id)];
}
export function theaterEnd(season) {
    return toMs(table.theater[String(season)]);
}
export function theaterCast(season) {
    const cast = table.theaterCasts[String(season)];
    return cast && {
        ...cast,
        elements: cast.elements.filter(isElement)
    };
}
export function abyssBlessing(start) {
    const period = Object.keys(table.abyss).find((season)=>abyssStart(Number(season)) === start);
    return period === undefined ? undefined : table.abyssBlessings[period];
}
// 新表的结束秒是下期开启前一秒；旧数字表按固定的 42 天周期兜底，不再依赖旧开始表。
export const STYGIAN_SEASONS = Object.entries(table.stygian).map(([season, raw])=>{
    const data = typeof raw === "number" ? { begin: raw + 1 - 42 * 86400, end: raw } : raw;
    const next = (data.end + 1) * 1000;
    return { season: Number(season), name: data.name, begin: data.begin * 1000,
        end: next - 198 * 3600 * 1000 - 1000, next, enemies: data.enemies ?? [] };
}).sort((a, b)=>a.begin - b.begin);
// 当前期严格限制开放区间，空档查询下期时仍能取得名称和敌人。
export function stygianSeasonAt(at) {
    return STYGIAN_SEASONS.find((season)=>season.begin <= at && at < season.end);
}
export function nextStygianSeason(at) {
    return STYGIAN_SEASONS.find((season)=>season.begin > at);
}
export function abyssStart(season) {
    return toMs(table.abyss[String(season)]);
}
const ABYSS_STARTS = Object.values(table.abyss).map((start)=>start * 1000).sort((a, b)=>a - b);
export function abyssPeriodAt(at) {
    const i = ABYSS_STARTS.findLastIndex((start)=>start <= at);
    const start = ABYSS_STARTS[i];
    const end = ABYSS_STARTS[i + 1];
    return start === undefined || end === undefined ? undefined : {
        start,
        end
    };
}
export function realmRate(comfort) {
    return table.realmRates.findLast((level)=>comfort >= level.comfort)?.perHour;
}
export function theaterLevelName(level) {
    return table.theaterLevels[String(level)];
}
export const CITIES = Object.entries(table.cities).map(([id, city])=>({
        id: Number(id),
        name: city.name,
        offerings: city.offerings.map((offering)=>({
                id: offering,
                name: table.offerings[String(offering)] ?? text.names.unknown(String(offering))
            }))
    })).sort((a, b)=>a.id - b.id);
export function cityExploration(city, explore) {
    let done = 0;
    let total = 0;
    let seen = false;
    for (const [id, area] of Object.entries(table.areas)){
        if (area.city !== city) continue;
        const points = explore.get(Number(id));
        if (points !== undefined) seen = true;
        done += Math.min(points ?? 0, area.total);
        total += area.total;
    }
    return seen && total > 0 ? done / total : null;
}
