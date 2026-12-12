// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
function known(snapshot, column) {
    const { summary } = snapshot;
    const lowStars = column === "artifacts4" || column === "artifacts3";
    if (lowStars && summary.artifacts4 === 0 && summary.artifacts3 === 0) return false;
    return summary[column] !== null;
}
export function monthOf(ms) {
    const date = new Date(ms);
    return date.getFullYear() * 12 + date.getMonth();
}
export function monthBounds(snapshots) {
    if (snapshots.length === 0) return null;
    const times = snapshots.map((s)=>s.takenAt);
    return {
        first: monthOf(Math.min(...times)),
        last: monthOf(Math.max(...times))
    };
}
function startOfDay(ms) {
    const date = new Date(ms);
    date.setHours(0, 0, 0, 0);
    return date.getTime();
}
export function monthRows(snapshots, month) {
    const days = new Map();
    for (const snapshot of [
        ...snapshots
    ].sort((a, b)=>a.takenAt - b.takenAt || a.id - b.id)){
        const day = startOfDay(snapshot.takenAt);
        const group = days.get(day);
        if (group) group.push(snapshot);
        else days.set(day, [
            snapshot
        ]);
    }
    const last = {};
    const cell = (group, column)=>{
        const value = group.findLast((s)=>known(s, column))?.summary[column] ?? null;
        if (value === null) return null;
        const before = last[column];
        last[column] = value;
        return {
            value,
            delta: before === undefined ? null : value - before
        };
    };
    const rows = [];
    for (const [day, group] of days){
        if (monthOf(day) > month) break;
        const row = {
            day,
            primogems: cell(group, "primogems"),
            mora: cell(group, "mora"),
            artifacts4: cell(group, "artifacts4"),
            artifacts3: cell(group, "artifacts3"),
            essence: cell(group, "essence")
        };
        if (monthOf(day) === month) rows.push(row);
    }
    return rows.reverse();
}
