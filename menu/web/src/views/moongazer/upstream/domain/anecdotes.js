// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { collection as data } from "./gameData.js";
import { text } from "../i18n.js";
import { lookup } from "./names.js";
const table = data;
const byId = new Map(table.anecdotes.map((a)=>[
        a.id,
        a
    ]));
export const ANECDOTE_RULES = table.anecdoteRules;
export const ANECDOTE_REWARD = table.anecdoteReward;
export const ANECDOTE_AREAS = Object.entries(table.anecdoteAreas).map(([id, name])=>({
        id: Number(id),
        name
    })).sort((a, b)=>a.id - b.id);
export const PER_DAY = 2;
export function anecdoteInfo(id) {
    return byId.get(id);
}
export function anecdoteName(id) {
    const info = byId.get(id);
    return info ? text.anecdotePage.named(characterName(info.character), info.title) : String(id);
}
export function characterName(key) {
    return /^[A-Za-z]/.test(key) ? lookup("characters", key).name : key;
}
function entriesByMain(entries) {
    const byMain = new Map();
    let newer = 0;
    for (const [id, entry] of entries){
        const main = table.anecdoteVariants[String(id)] ?? id;
        if (!byId.has(main)) newer++;
        else if (!byMain.has(main) || main === id) byMain.set(main, entry);
    }
    return {
        byMain,
        newer
    };
}
export function anecdoteView(account) {
    const anecdotes = account.anecdotes;
    if (!anecdotes) return undefined;
    const { daily, lauma } = table.anecdoteRules;
    const { byMain, newer } = entriesByMain(anecdotes.entries);
    const hasLauma = account.characters.some((c)=>c.key === lauma.character) || byMain.has(lauma.farewell);
    const waitDays = byMain.get(daily.id)?.finishCount ?? 0;
    const choiceDays = byMain.get(lauma.choice)?.finishCount ?? 0;
    const lateLauma = hasLauma && choiceDays >= lauma.days;
    const isRecorded = (id)=>{
        const entry = byMain.get(id);
        return entry !== undefined && (entry.state === 3 || entry.finishCount > 0);
    };
    const quests = account.collections?.quests;
    const owned = new Set(account.characters.map((c)=>c.key));
    const needsOf = (info)=>[
            ...(info.requires ?? []).map((id)=>({
                    kind: "anecdote",
                    id,
                    met: isRecorded(id)
                })),
            ...info.quest ? [
                {
                    kind: "quest",
                    name: info.quest.name,
                    met: quests?.has(info.quest.id)
                }
            ] : [],
            ...info.owns ? [
                {
                    kind: "character",
                    key: info.owns,
                    met: owned.has(info.owns)
                }
            ] : []
        ];
    const rows = table.anecdotes.map((info)=>{
        const entry = byMain.get(info.id);
        const recorded = isRecorded(info.id);
        const needs = needsOf(info);
        if (info.id === lauma.farewell && !hasLauma) {
            return {
                info,
                status: "absent",
                recorded: false,
                seals: lauma.seals,
                left: 0,
                needs
            };
        }
        const status = entry?.state === 2 ? "waiting" : recorded ? "recorded" : "unmet";
        const row = {
            info,
            status,
            recorded,
            left: recorded ? 0 : 1,
            needs
        };
        if (info.id === daily.id) return {
            ...row,
            days: waitDays
        };
        if (info.id === daily.last) return waitDays > 0 ? {
            ...row,
            seals: daily.total - waitDays
        } : row;
        if (info.id === lauma.farewell) {
            return {
                ...row,
                seals: lateLauma ? lauma.seals + 1 - lauma.days : lauma.seals
            };
        }
        if (info.id === lauma.choice && lateLauma) {
            return {
                ...row,
                days: choiceDays,
                seals: lauma.days
            };
        }
        if (info.id === lauma.choice && !hasLauma) {
            return {
                ...row,
                days: choiceDays,
                seals: lauma.days,
                left: Math.max(lauma.days - choiceDays, 0)
            };
        }
        return {
            ...row,
            seals: 1
        };
    });
    const counted = rows.filter((r)=>r.status !== "absent");
    const reward = anecdotes.reward;
    const target = reward && reward.target > 0 ? reward.target : table.anecdoteReward.seals;
    return {
        hasLauma,
        rows,
        total: counted.length,
        hidden: counted.filter((r)=>r.info.hidden).length,
        recorded: counted.filter((r)=>r.recorded).length,
        waiting: counted.filter((r)=>r.status === "waiting").length,
        unmet: counted.filter((r)=>r.status === "unmet").length,
        seals: {
            total: counted.reduce((sum, r)=>sum + sealsInTotal(r, hasLauma), 0),
            earned: reward && reward.index * target + reward.progress,
            reward: reward && {
                claimed: reward.index,
                progress: reward.progress,
                target,
                full: reward.progress >= target
            }
        },
        fastest: fastest(counted),
        unlockedAreas: anecdotes.unlockedAreas,
        newer
    };
}
function sealsInTotal(row, hasLauma) {
    const { daily, lauma } = table.anecdoteRules;
    if (row.info.id === daily.id) return 0;
    if (row.info.id === daily.last) return daily.total;
    if (row.info.id === lauma.farewell) return lauma.seals;
    if (row.info.id === lauma.choice && !hasLauma) return lauma.days;
    return 1;
}
export const ANECDOTE_TOTALS = (()=>{
    const all = table.anecdotes.map((info)=>({
            info
        }));
    const without = all.filter((r)=>r.info.id !== table.anecdoteRules.lauma.farewell);
    const seals = (rows, hasLauma)=>rows.reduce((sum, r)=>sum + sealsInTotal(r, hasLauma), 0);
    return {
        withLauma: {
            entries: all.length,
            seals: seals(all, true)
        },
        withoutLauma: {
            entries: without.length,
            seals: seals(without, false)
        },
        hidden: all.filter((r)=>r.info.hidden).length
    };
})();
function fastest(rows) {
    const left = new Map(rows.map((r)=>[
            r.info.id,
            r.left
        ]));
    let hidden = 0;
    let normal = 0;
    for (const row of rows){
        if (row.info.hidden) hidden += row.left > 0 ? 1 : 0;
        else normal += row.left;
    }
    let chain;
    for (const ids of table.anecdoteRules.chains){
        const open = ids.filter((id)=>(left.get(id) ?? 0) > 0);
        if (open.length === 0) continue;
        const days = Math.max(Math.min(open.length, 2), ...open.map((id)=>left.get(id) ?? 0));
        if (!chain || days > chain.days) chain = {
            ids,
            days
        };
    }
    return {
        days: Math.max(hidden, Math.ceil(normal / PER_DAY), chain?.days ?? 0),
        hidden,
        normal,
        chain
    };
}
export function isTodo(row) {
    return row.status === "waiting" || row.status === "unmet" || row.left > 0;
}
export function byCharacter(rows) {
    const groups = new Map();
    for (const row of rows){
        groups.set(row.info.character, [
            ...groups.get(row.info.character) ?? [],
            row
        ]);
    }
    const newest = (g)=>Math.max(...g.map((r)=>r.info.id));
    return [
        ...groups
    ].sort(([, a], [, b])=>newest(b) - newest(a)).map(([character, group])=>{
        const counted = group.filter((r)=>r.status !== "absent");
        return {
            character,
            rows: group,
            done: counted.filter((r)=>r.recorded).length,
            todo: counted.filter(isTodo).length
        };
    });
}
export function byCharacterIn(rows, area) {
    return byCharacter(area === null ? rows : rows.filter((r)=>r.info.area === area));
}
export function hasAnecdoteIn(rows, character, area) {
    return rows.some((r)=>r.info.character === character && r.info.area === area);
}
export function visibleRows(rows, filters) {
    const q = filters.query.trim().toLowerCase();
    return rows.filter((row)=>{
        const { info } = row;
        if (filters.onlyTodo && !isTodo(row)) return false;
        if (filters.onlyHidden && !info.hidden) return false;
        if (filters.area !== null && info.area !== filters.area) return false;
        if (filters.character !== null && info.character !== filters.character) return false;
        if (!q) return true;
        return [
            info.title,
            info.hint ?? "",
            row.recorded ? info.summary : "",
            characterName(info.character)
        ].some((s)=>s.toLowerCase().includes(q));
    });
}
// 只有没有额外地区、角色、隐藏和搜索限制的待办空列表，才表示全部旅闻已完成。
export function emptyMeansDone(filters) {
    return filters.onlyTodo && !filters.onlyHidden && filters.area === null && filters.character === null && !filters.query.trim();
}
