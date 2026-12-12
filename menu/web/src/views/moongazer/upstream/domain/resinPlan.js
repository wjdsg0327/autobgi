// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { gameDay, gameDayStart } from "./gameTime.js";
import { STYGIAN_SEASONS } from "./overviewData.js";
const BURST_DAYS = 10;
const BURST_AR = 45;
const TRAINING_EVENT = 5294;
const TRAINING_GOAL = 120;
const RESIN_ITEMS = [
    "CondensedResin",
    "FragileResin",
    "TransientResin"
];
export const BURST_MODES = [
    "all",
    "prestige"
];
export function burstOf({ season, begin }) {
    return begin === undefined ? undefined : {
        season,
        start: begin,
        end: gameDayStart(gameDay(begin) + BURST_DAYS)
    };
}
const BURSTS = STYGIAN_SEASONS.flatMap((season)=>burstOf(season) ?? []).sort((a, b)=>a.start - b.start);
export function currentBurst(now, bursts = BURSTS) {
    return bursts.find((burst)=>burst.start <= now && now < burst.end);
}
export function burstFor(account, now) {
    const ar = account.player?.ar;
    return ar !== undefined && ar >= BURST_AR ? currentBurst(now) : undefined;
}
export function resinState(account, now) {
    const { tasks, events, materials } = account;
    const items = RESIN_ITEMS.flatMap((key)=>{
        const count = materials.get(key) ?? 0;
        return count > 0 ? [
            {
                key,
                count
            }
        ] : [];
    });
    const running = events?.some((e)=>e.id === TRAINING_EVENT && e.start <= now && now < e.end);
    const spent = tasks?.resinSpent;
    const today = spent && gameDay(spent.at) === gameDay(now) ? spent.value : 0;
    return {
        items,
        training: running && spent ? {
            spent: today,
            goal: TRAINING_GOAL
        } : undefined
    };
}
