// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { text } from "../i18n.js";
import { isHead } from "../lib/backend.js";
import { formatDateTime } from "../lib/format.js";
export function groupAccounts(snapshots, before) {
    const oldestFirst = [
        ...snapshots
    ].reverse();
    const sessions = new Map();
    for (const s of oldestFirst){
        if (s.session !== null && s.uid !== null && !sessions.has(s.session)) {
            sessions.set(s.session, s.uid);
        }
    }
    const uidOf = (s)=>(s.session === null ? undefined : sessions.get(s.session)) ?? s.uid;
    let carry = oldestFirst.map(uidOf).find((uid)=>uid !== null) ?? null;
    const groups = new Map();
    for (const s of oldestFirst){
        const own = uidOf(s);
        if (own !== null) carry = own;
        const uid = own ?? carry;
        let group = groups.get(uid);
        if (!group) {
            group = {
                uid,
                token: Number.POSITIVE_INFINITY,
                snapshots: []
            };
            groups.set(uid, group);
        }
        group.snapshots.push(s);
        if (s.id > 0 && s.uid === uid) group.token = Math.min(group.token, s.id);
    }
    return [
        ...groups.values()
    ].map((group)=>{
        group.snapshots.reverse();
        const old = before.find((g)=>g.token === group.token && g.uid === group.uid);
        const same = old?.snapshots.length === group.snapshots.length && old.snapshots.every((s, i)=>s === group.snapshots[i]);
        return same ? old : group;
    }).sort((a, b)=>a.token - b.token);
}
export function newestAccount(accounts, snapshots) {
    return accounts.find((group)=>group.snapshots[0] === snapshots[0]);
}
export function latestKept(group) {
    return group.snapshots.find((s)=>s.hasRaw);
}
export function isNewest(snapshot, list, selectedId) {
    if (selectedId === null) return true;
    if (!list.some((s)=>s.id === selectedId) && snapshot.id === selectedId) return false;
    const index = list.findIndex((s)=>s.id === snapshot.id);
    const newer = index >= 0 ? list.slice(0, index) : list.filter((s)=>s.takenAt > snapshot.takenAt);
    return !newer.some((s)=>s.hasRaw);
}
export function liveUid(status) {
    return status?.phase === "connected" && status.settled ? status.account?.uid ?? null : null;
}
export function timeLabel(snapshot, live = false) {
    if (live) return text.snapshot.live;
    const at = formatDateTime(snapshot.takenAt);
    if (!isHead(snapshot)) return at;
    return snapshot.live ? text.snapshot.live : text.snapshot.lastSync(at);
}
