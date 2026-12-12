// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { lastDailyReset, lastMonthlyReset, lastWeeklyReset } from "./gameTime.js";
function logins(snapshots, now) {
    const spans = new Map();
    for (const { session, takenAt, live } of snapshots){
        if (session === null) continue;
        const end = live ? Math.max(now, takenAt) : takenAt;
        const span = spans.get(session);
        if (!span) spans.set(session, {
            start: takenAt,
            end
        });
        else {
            span.start = Math.min(span.start, takenAt);
            span.end = Math.max(span.end, end);
        }
    }
    return [
        ...spans.values()
    ];
}
export function usage(snapshots, now) {
    const spans = logins(snapshots, now);
    const after = (from)=>spans.reduce((sum, { start, end })=>sum + Math.max(0, end - Math.max(start, from)), 0);
    return {
        today: after(lastDailyReset(now)),
        week: after(lastWeeklyReset(now)),
        month: after(lastMonthlyReset(now)),
        total: after(Number.NEGATIVE_INFINITY),
        logins: spans.length,
        since: spans.length > 0 ? Math.min(...spans.map((span)=>span.start)) : undefined
    };
}
