// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { RESIN_CAP, WEEKLY_DISCOUNTS } from "./daily.js";
import { count, list, ms, num, record, str } from "./json.js";
function weeklyBosses(raw) {
    const limit = count(raw.limit);
    // 新导出可能记录全部挑战次数，超过三次时本周减半已经用尽。
    if (limit > WEEKLY_DISCOUNTS) return { left: 0, limit: WEEKLY_DISCOUNTS };
    const left = num(raw.used) === undefined ? limit - count(raw.left) : count(raw.left);
    return {
        left: Math.max(0, left),
        limit
    };
}
function resinSpent(value) {
    const raw = record(value);
    const at = ms(raw?.at);
    return at === undefined ? undefined : {
        value: count(raw?.value),
        at
    };
}
function bargains(value) {
    const raw = record(value);
    const at = ms(raw?.at);
    if (at === undefined) return undefined;
    const fates = (list(raw?.fates) ?? []).flatMap((item)=>{
        const fate = record(item);
        const name = str(fate?.item);
        if (!fate || name === undefined) return [];
        const limit = num(fate.limit);
        return [
            {
                item: name,
                currency: str(fate.currency) ?? "",
                bought: count(fate.bought),
                limit
            }
        ];
    });
    return {
        at,
        fates
    };
}
function wishPath(value) {
    const raw = record(value);
    const weapon = str(raw?.weapon);
    return weapon === undefined ? undefined : {
        weapon,
        points: count(raw?.points)
    };
}
export function parseTasks(value, heldResin, comfort) {
    const raw = record(value);
    if (!raw) return undefined;
    const resin = record(raw.resin);
    const commissions = record(raw.commissions);
    const realm = record(raw.realm);
    const bosses = record(raw.weeklyBosses);
    const transformer = record(raw.transformer);
    const welkin = record(raw.welkin);
    const abyss = record(raw.abyss);
    const usedAt = ms(transformer?.usedAt);
    const readyAt = ms(transformer?.readyAt);
    const start = ms(abyss?.start);
    const end = ms(abyss?.end);
    return {
        resin: resin ? {
            value: count(resin.value),
            nextAt: ms(resin.nextAt)
        } : heldResin !== undefined && heldResin >= RESIN_CAP ? {
            value: heldResin
        } : undefined,
        commissions: commissions && {
            finished: count(commissions.finished),
            total: count(commissions.total),
            claimed: commissions.claimed === true
        },
        realm: realm && {
            value: count(realm.value),
            limit: count(realm.limit),
            comfort
        },
        weeklyBosses: bosses && weeklyBosses(bosses),
        expeditions: list(raw.expeditions)?.flatMap((item)=>{
            const doneAt = ms(record(item)?.doneAt);
            return doneAt === undefined ? [] : [
                {
                    character: str(record(item)?.character),
                    doneAt
                }
            ];
        }),
        transformer: usedAt !== undefined && readyAt !== undefined ? {
            usedAt,
            readyAt
        } : undefined,
        welkin: welkin && {
            days: count(welkin.days)
        },
        abyss: start !== undefined && end !== undefined ? {
            start,
            end,
            stars: count(abyss?.stars),
            maxStars: count(abyss?.maxStars)
        } : undefined,
        arRewards: list(raw.arRewards)?.flatMap((rank)=>num(rank) ?? []),
        bargains: bargains(raw.bargains),
        resinSpent: resinSpent(raw.resinSpent),
        wishPath: wishPath(raw.wishPath)
    };
}
export function parseEvents(value) {
    const raw = record(value);
    if (!raw) return undefined;
    return Object.entries(raw).flatMap(([key, item])=>{
        const id = Number(key);
        const entry = record(item);
        const start = ms(entry?.start);
        const end = ms(entry?.end);
        if (!Number.isInteger(id) || start === undefined || end === undefined) return [];
        const progress = record(entry?.progress);
        const counters = progress ? Object.values(progress).flatMap((counter)=>{
            const fields = record(counter);
            if (!fields) return [];
            return [
                {
                    progress: count(fields.progress),
                    total: count(fields.total),
                    claimed: fields.claimed === true
                }
            ];
        }) : undefined;
        return [
            {
                id,
                start,
                end,
                counters
            }
        ];
    });
}
