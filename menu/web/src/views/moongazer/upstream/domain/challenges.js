// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
const STYGIAN_DONE = 5;
export function allStars(stars, maxStars) {
    return maxStars > 0 && stars >= maxStars;
}
export function currentStygian(records, seasons, at) {
    let running;
    for (const season of seasons){
        if (season.end > at && (!running || season.end < running.end)) running = season;
    }
    const known = new Set(seasons.map((s)=>s.season));
    let record;
    let cleared = false;
    for (const r of records ?? []){
        const ofRunning = running ? r.season === running.season : !known.has(r.season);
        if (!ofRunning) continue;
        if (!record || r.at > record.at) record = r;
        if (stygianDone(r)) cleared = true;
    }
    return {
        end: running?.end,
        record,
        cleared
    };
}
function stygianDone(record) {
    return record.difficulty >= STYGIAN_DONE && record.fights.length > 0 && record.fights.every((fight)=>fight.done);
}
