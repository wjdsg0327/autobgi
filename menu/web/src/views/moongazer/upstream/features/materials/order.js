// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { MATERIAL_TABS, materialData } from "../../domain/names.js";
import { lang, text } from "../../i18n.js";
export function materialRows(now, previous) {
    if (now.materials.size === 0) return [];
    const keys = new Set(now.materials.keys());
    if (previous) for (const key of previous.materials.keys())keys.add(key);
    const rows = [];
    for (const key of keys){
        const count = now.materials.get(key) ?? 0;
        const change = previous ? count - (previous.materials.get(key) ?? 0) : undefined;
        if (count > 0 || change !== undefined && change !== 0) {
            rows.push({
                key,
                ...materialData(key),
                count,
                change
            });
        }
    }
    return rows;
}
const collator = new Intl.Collator(lang);
const NO_TYPE = Number.MAX_SAFE_INTEGER;
export function visibleRows(rows, options) {
    const query = options.query.trim().toLowerCase();
    return rows.filter((row)=>(query === "" || row.name.toLowerCase().includes(query)) && (!options.onlyChanged || Boolean(row.change)));
}
export function tabCounts(rows) {
    const counts = new Map(MATERIAL_TABS.map((tab)=>[
            tab,
            0
        ]));
    for (const row of rows)counts.set(row.tab, (counts.get(row.tab) ?? 0) + 1);
    return counts;
}
export function tabGroups(rows, tab) {
    const byType = new Map();
    for (const row of rows){
        if (row.tab !== tab) continue;
        const order = row.typeOrder ?? NO_TYPE;
        const group = byType.get(row.type);
        if (group) {
            group.rows.push(row);
            group.order = Math.min(group.order, order);
        } else byType.set(row.type, {
            order,
            rows: [
                row
            ]
        });
    }
    const groups = [
        ...byType.values()
    ].sort((a, b)=>a.order - b.order).map(({ rows })=>rows.sort((a, b)=>(b.rarity ?? 0) - (a.rarity ?? 0) || collator.compare(a.name, b.name)));
    if (tab === "currency") return groups.length > 0 ? [
        {
            rows: groups.flat()
        }
    ] : [];
    return groups.map((rows)=>({
            title: rows[0]?.type ?? text.materials.noType,
            rows
        }));
}
export function takeRows(groups, count) {
    const taken = [];
    let left = count;
    for (const group of groups){
        if (left <= 0) break;
        taken.push({
            group,
            rows: group.rows.slice(0, left)
        });
        left -= group.rows.length;
    }
    return taken;
}
