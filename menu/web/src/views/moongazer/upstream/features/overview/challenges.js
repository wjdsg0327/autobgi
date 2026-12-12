// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { text } from "../../i18n.js";
const HOUR = 3_600_000;
const DAY = 24 * HOUR;
const MAX_ACTS = 10;
export function timeLeft(end, now) {
    if (end === undefined) return text.challenges.unknownEnd;
    const left = end - now;
    if (left <= 0) return text.challenges.ended;
    if (left < DAY) return text.challenges.hoursLeft(Math.max(1, Math.floor(left / HOUR)));
    return text.challenges.daysLeft(Math.floor(left / DAY));
}
export function currentAbyssPeriod(periods, start, opened) {
    return periods?.find((period)=>opened(period.season) === start);
}
export function theaterActs(record) {
    const starred = record.starredActs;
    if (!starred || record.maxStars === 0) return undefined;
    return Array.from({
        length: Math.min(record.maxStars, MAX_ACTS)
    }, (_, i)=>starred.includes(i + 1) ? "starred" : i < record.acts ? "passed" : "ahead");
}
export function fightTime(seconds) {
    const s = Math.round(seconds);
    return s < 60 ? text.challenges.seconds(s) : text.challenges.minutesSeconds(Math.floor(s / 60), s % 60);
}
export function stygianSummary(record) {
    const won = record.fights.filter((fight)=>fight.done);
    return {
        done: won.length,
        total: record.fights.length,
        fastest: won.length > 0 ? Math.min(...won.map((fight)=>fight.time)) : undefined,
        totalTime: won.length > 0 ? won.reduce((sum, fight)=>sum + fight.time, 0) : undefined,
        team: [
            ...new Set(record.fights.flatMap((fight)=>fight.team))
        ]
    };
}
