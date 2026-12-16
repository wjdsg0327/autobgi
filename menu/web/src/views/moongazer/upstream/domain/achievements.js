// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.2 的成就展示规则，来源与许可见上级 LICENSE。
import { collection as data } from "./gameData.js";
const table = data;
export const ACHIEVEMENT_GOALS = table.achievementGoals;
// 版本按数字语义倒序去重，避免把 7.10 排在 7.9 后面。
export function newestFirst(versions) {
    return [...new Set(versions)].sort((a, b) => b.localeCompare(a, 'en', { numeric: true }));
}
export const ACHIEVEMENT_VERSIONS = newestFirst(table.achievements.flatMap(a => a.version ?? []));
const SERIES = (()=>{
    const byId = new Map(table.achievements.map((a)=>[
            a.id,
            a
        ]));
    const next = new Map();
    for (const a of table.achievements)if (a.previous !== undefined) next.set(a.previous, a);
    const series = [];
    for (const a of table.achievements){
        if (a.previous !== undefined && byId.has(a.previous)) continue;
        const tiers = [
            a
        ];
        for(let tier = next.get(a.id); tier; tier = next.get(tier.id))tiers.push(tier);
        series.push(tiers);
    }
    return series;
})();
const scale = (info, n)=>info.count === "thousandths" ? Math.floor(n / 1000) : n;
export function achievementView(state) {
    const done = state?.done ?? new Map();
    const progress = state?.progress ?? null;
    const counts = state?.counts;
    const known = new Set(table.achievements.map((a)=>a.id));
    const inSnapshot = (id)=>!progress || done.has(id) || progress.has(id);
    const series = [];
    const goals = new Map();
    let finished = 0;
    let total = 0;
    let earned = 0;
    let primogems = 0;
    for (const tiers of SERIES){
        const listed = tiers.filter((t)=>inSnapshot(t.id));
        const [first] = listed;
        if (!first) continue;
        // 系列各档共用一份进度，在首个未完成档或全部完成后的末档显示一次。
        const pending = listed.findIndex((info)=>!done.has(info.id));
        const counted = pending === -1 ? listed.length - 1 : pending;
        const rows = listed.map((info, i)=>{
            const isDone = done.has(info.id);
            const count = isDone ? counts?.get(info.id) : progress?.get(info.id)?.current;
            const shows = info.count !== "none" && info.target > 1;
            return {
                info,
                done: isDone,
                at: done.get(info.id),
                current: shows && i === counted && count !== undefined ? scale(info, count) : undefined,
                shownTarget: shows ? scale(info, info.target) : undefined
            };
        });
        series.push({
            goal: first.goal,
            rows
        });
        const goal = goals.get(first.goal) ?? {
            done: 0,
            total: 0
        };
        for (const row of rows){
            goal.total++;
            total++;
            primogems += row.info.primogems;
            if (row.done) {
                goal.done++;
                finished++;
                earned += row.info.primogems;
            }
        }
        goals.set(first.goal, goal);
    }
    let newer = 0;
    for (const id of [
        ...done.keys(),
        ...progress?.keys() ?? []
    ])if (!known.has(id)) newer++;
    return {
        series,
        goals,
        done: finished,
        total,
        primogems: {
            earned,
            total: primogems
        },
        newer
    };
}
// 未完成的隐藏成就默认收起，主动搜索时仍应能够找到其标题和描述。
export function visibleSeries(view, { goal, filter, version = null, query, hiddenShown, sort }) {
    const q = query.trim().toLowerCase();
    const matches = (row)=>row.info.title.toLowerCase().includes(q) || row.info.desc.toLowerCase().includes(q);
    const shown = view.series.flatMap((s)=>{
        if (goal !== null && s.goal !== goal) return [];
        if (q && !s.rows.some(matches)) return [];
        // 每档使用自己的加入版本，不能以系列首档代替后续档位。
        const rows = s.rows.filter((r)=>(filter === "all" || r.done === (filter === "done")) && (version === null || r.info.version === version) && (hiddenShown || q !== "" || !r.info.hidden || r.done));
        return rows.length > 0 ? [
            {
                goal: s.goal,
                rows
            }
        ] : [];
    });
    if (sort === "game") return shown;
    const latest = new Map(shown.map((s)=>[
            s,
            Math.max(-1, ...s.rows.map((r)=>r.at ?? -1))
        ]));
    return shown.sort((a, b)=>(latest.get(b) ?? -1) - (latest.get(a) ?? -1));
}
// 账号或快照切换后，原分类失效或被筛空时直接展示仍有结果的全部分类。
export function listedSeries(view, options) {
    const matched = visibleSeries(view, { ...options, goal: null });
    const hits = new Set(matched.map((series)=>series.goal));
    const goal = options.goal !== null && view.goals.has(options.goal) && hits.has(options.goal) ? options.goal : null;
    return {
        series: goal === null ? matched : matched.filter((series)=>series.goal === goal),
        goal,
        hits
    };
}
export function filterCounts(view, goal) {
    const counts = goal === null ? {
        done: view.done,
        total: view.total
    } : view.goals.get(goal);
    const done = counts?.done ?? 0;
    const all = counts?.total ?? 0;
    return {
        all,
        done,
        todo: all - done
    };
}
