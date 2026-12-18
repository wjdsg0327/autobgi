// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
const STYGIAN_DONE = 5;
export function allStars(stars, maxStars) {
    return maxStars > 0 && stars >= maxStars;
}
// 游戏活动提供实际区间；未知期次只选编号最大的一期，避免混入旧记录。
import { activity } from "./activities.js";
export function currentStygian(records, seasons, at, events = []) {
    const event = events.find((e)=>e.start <= at && at < e.end && activity(e.id).type === "LEY_LINE_CHALLENGE");
    const within = event ? (event.start + event.end) / 2 : at;
    let running;
    for (const season of seasons){
        if (season.next > within && (!running || season.next < running.next)) running = season;
    }
    // 排期前和两期间隙不带上一期成绩，下期素材未知时仍保留开放时间。
    if (!event && running && (at < running.begin || running.end <= at)) {
        const opens = at < running.begin ? running.begin : running.next;
        const season = seasons.find((s)=>s.begin === opens);
        return { opens, season, enemies: season?.enemies ?? [], record: undefined, cleared: false };
    }
    const known = new Set(seasons.map((s)=>s.season));
    const id = running?.season ?? Math.max(...(records ?? []).map((r)=>r.season).filter((id)=>!known.has(id)));
    const played = (records ?? []).filter((r)=>r.season === id);
    return {
        begin: running?.begin ?? event?.start ?? seasons.at(-1)?.next,
        end: event?.end ?? running?.end,
        season: running,
        enemies: running?.enemies ?? [],
        record: [...played].sort(byBest)[0],
        cleared: played.some(stygianDone)
    };
}
// 最佳记录依次比较全通、难度、通过场数、成功场总耗时和记录时间，不修改原数组。
function byBest(a, b) {
    const rank = (r)=>{
        const won = r.fights.filter((f)=>f.done);
        return [Number(r.fights.length > 0 && won.length === r.fights.length), r.difficulty,
            won.length, -won.reduce((sum, f)=>sum + f.time, 0), r.at];
    };
    const left = rank(a);
    return rank(b).map((value, i)=>value - left[i]).find((gap)=>gap !== 0) ?? 0;
}
function stygianDone(record) {
    return record.difficulty >= STYGIAN_DONE && record.fights.length > 0 && record.fights.every((fight)=>fight.done);
}
