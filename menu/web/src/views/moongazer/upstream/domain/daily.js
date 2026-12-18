// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { dailyResetsBetween, lastDailyReset, lastWeeklyReset } from "./gameTime.js";
import { realmRate } from "./overviewData.js";
import { text } from "../i18n.js";
const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const RESIN_EVERY = 8 * MINUTE;
export const RESIN_CAP = 200;
// 周本每周最多三次减半，导出文件中的挑战次数不能扩大优惠上限。
export const WEEKLY_DISCOUNTS = 3;
export function ratio(part, whole) {
    return whole > 0 ? part / whole : 0;
}
export function formatDuration(ms) {
    return ms >= HOUR ? text.daily.duration.hours(Math.round(ms / HOUR)) : text.daily.duration.minutes(Math.max(1, Math.ceil(ms / MINUTE)));
}
export function projectResin(resin, now) {
    const { value, nextAt } = resin;
    if (nextAt === undefined || value >= RESIN_CAP) return {
        value,
        fullAt: undefined
    };
    const gained = now >= nextAt ? 1 + Math.floor((now - nextAt) / RESIN_EVERY) : 0;
    return {
        value: Math.min(RESIN_CAP, value + gained),
        fullAt: resinReachesAt(resin, RESIN_CAP)
    };
}
export function resinReachesAt({ value, nextAt }, amount) {
    const target = Math.min(amount, RESIN_CAP);
    if (nextAt === undefined || value >= target) return undefined;
    return nextAt + (target - value - 1) * RESIN_EVERY;
}
export function projectRealm(realm, takenAt, now) {
    const { value, limit, comfort } = realm;
    const perHour = comfort === undefined ? undefined : realmRate(comfort);
    if (perHour === undefined || value >= limit) return {
        value,
        fullAt: undefined,
        perHour
    };
    const hours = Math.max(0, Math.floor((now - takenAt) / HOUR));
    return {
        value: Math.min(limit, value + hours * perHour),
        fullAt: realmReachesAt(realm, takenAt, limit),
        perHour
    };
}
export function realmReachesAt({ value, limit, comfort }, takenAt, amount) {
    const target = Math.min(amount, limit);
    const perHour = comfort === undefined ? undefined : realmRate(comfort);
    if (perHour === undefined || value >= target) return undefined;
    return takenAt + Math.ceil((target - value) / perHour) * HOUR;
}
export function realmFullNote(ms) {
    const t = text.daily;
    if (ms < HOUR) return t.realmFullWithinHour;
    const hours = Math.round(ms / HOUR);
    return t.realmFullIn(hours >= 24 ? t.duration.days(Math.floor(hours / 24), hours % 24) : t.duration.hours(hours));
}
export function currentCommissions(commissions, takenAt, now) {
    const reset = lastDailyReset(now) > takenAt;
    return reset ? {
        ...commissions,
        finished: 0,
        claimed: false,
        reset
    } : {
        ...commissions,
        reset
    };
}
export function currentBosses({ left, limit }, takenAt, now) {
    const reset = lastWeeklyReset(now) > takenAt;
    const savedLimit = limit;
    limit = Math.min(WEEKLY_DISCOUNTS, Math.max(0, limit));
    // 异常大上限表示本周优惠已用尽；跨周按校正后的上限恢复。
    const remaining = reset ? limit : savedLimit > WEEKLY_DISCOUNTS ? 0 : Math.min(limit, Math.max(0, left));
    return {
        left: remaining,
        limit,
        used: Math.max(0, limit - remaining),
        reset
    };
}
export function transformerState({ usedAt, readyAt }, now) {
    const ready = readyAt <= now;
    return {
        ready,
        progress: ready ? 1 : Math.max(0, ratio(now - usedAt, readyAt - usedAt))
    };
}
export function currentWelkin(days, takenAt, now) {
    const left = Math.max(0, days - dailyResetsBetween(takenAt, now));
    return {
        days: left,
        endsAt: lastDailyReset(takenAt) + days * DAY,
        claimedToday: left > 0 && takenAt >= lastDailyReset(now)
    };
}
