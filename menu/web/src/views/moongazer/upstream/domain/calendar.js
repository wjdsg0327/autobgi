// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { activity } from "./activities.js";
import { gameDayOf, gameDayStart, lastMonthlyReset, nextMonthlyReset } from "./gameTime.js";
import { STYGIAN_SEASONS } from "./overviewData.js";
import { burstOf } from "./resinPlan.js";
const HOUR = 3_600_000;
const VERSION_DAYS = 42;
const ANCHOR_DAY = gameDayOf(2026, 11, 4);
const MAINTENANCE = 2 * HOUR;
const ABYSS_DAY = 16;
const STYGIAN = "LEY_LINE_CHALLENGE";
export function versionSpan(now) {
    const update = (n)=>gameDayStart(ANCHOR_DAY + n * VERSION_DAYS) + MAINTENANCE;
    let n = Math.floor((now - update(0)) / (VERSION_DAYS * 24 * HOUR));
    while(update(n) > now)n--;
    while(update(n + 1) <= now)n++;
    return {
        start: update(n),
        end: update(n + 1)
    };
}
export function calendar(account, now) {
    const version = versionSpan(now);
    const items = [];
    const abyss = account?.tasks?.abyss;
    items.push({
        key: "abyss",
        kind: "abyss",
        ...abyss && abyss.start <= now && now < abyss.end ? {
            start: abyss.start,
            end: abyss.end
        } : {
            start: lastMonthlyReset(now, ABYSS_DAY),
            end: nextMonthlyReset(now, ABYSS_DAY)
        }
    });
    items.push({
        key: "theater",
        kind: "theater",
        start: lastMonthlyReset(now),
        end: nextMonthlyReset(now)
    });
    const events = (account?.events ?? []).filter((event)=>event.end > now && event.start < version.end);
    const season = STYGIAN_SEASONS.find((s)=>s.begin !== undefined && s.begin <= now && now < s.end);
    const stygian = events.find((event)=>activity(event.id).type === STYGIAN);
    if (season?.begin !== undefined) {
        const burst = burstOf(season);
        items.push({
            key: "stygian",
            kind: "stygian",
            start: season.begin,
            end: season.end,
            burst
        });
    } else if (stygian) {
        items.push({
            key: "stygian",
            kind: "stygian",
            start: stygian.start,
            end: stygian.end
        });
    }
    const others = events.filter((event)=>event !== stygian).toSorted((a, b)=>a.start - b.start || a.end - b.end || a.id - b.id);
    for (const event of others){
        items.push({
            key: `event:${event.id}`,
            kind: "event",
            activityId: event.id,
            start: event.start,
            end: event.end
        });
    }
    return {
        version,
        items
    };
}
