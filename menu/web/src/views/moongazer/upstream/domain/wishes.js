// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { wishes as data } from "./gameData.js";
export const POOLS = [
    "character",
    "weapon",
    "chronicled",
    "standard",
    "novice"
];
const POOL_OF = {
    301: "character",
    400: "character",
    302: "weapon",
    500: "chronicled",
    200: "standard",
    100: "novice"
};
export const HARD_PITY = {
    character: 90,
    weapon: 80,
    chronicled: 90,
    standard: 90,
    novice: 20
};
export const RADIANCE_FROM = Date.UTC(2024, 7, 27, 22);
export const RADIANCE_LIMIT = 3;
export const RADIANCE_START = 1;
export const WAITING_STALE = 7 * 86400000;
export const WAITING_LAST_CALL = 150 * 86400000;
export const HISTORY_KEPT = 180 * 86400000;

// 5.0 起的明光计数为 1，触发后回到 1；小保底输赢分别加减一次。
export function nextRadiance(count, tag) {
    if (tag === "radiance") return RADIANCE_START;
    if (tag === "won") return Math.max(0, count - 1);
    if (tag === "lost") return Math.min(RADIANCE_LIMIT, count + 1);
    return count;
}
export const BANNERS = data.banners;
const STANDARD = new Set(data.standard);
const ITEMS = data.items;
export const ITEM_IDS = Object.keys(ITEMS).map(Number);
export function itemOf(itemId) {
    const item = ITEMS[itemId];
    if (item === undefined) return undefined;
    return {
        kind: item.startsWith("c:") ? "characters" : "weapons",
        key: item.slice(2)
    };
}
export const isStandard = (itemId)=>STANDARD.has(itemId);
// GOOD 键与祈愿物品编号互查，未收录的物品保持未定义。
export function itemIdOf(kind, key) {
    const item = `${kind === "characters" ? "c" : "w"}:${key}`;
    return ITEM_IDS.find(id => ITEMS[id] === item);
}
export function compareIds(a, b) {
    return a.length - b.length || (a < b ? -1 : a > b ? 1 : 0);
}
export function poolOf(gachaType) {
    return POOL_OF[gachaType];
}
export function bannerOf(record) {
    const at = BANNERS.filter((banner)=>banner.from <= record.time && record.time <= banner.to);
    const own = at.find((banner)=>banner.type === record.gachaType);
    if (poolOf(record.gachaType) !== "character" || record.rank !== 5) return own;
    if (own?.up5.includes(record.itemId)) return own;
    const other = at.find((banner)=>poolOf(banner.type) === "character" && banner.up5.includes(record.itemId));
    return other ?? own;
}
export function misfiledIds(records) {
    const times = new Set(records.filter((r)=>r.gachaType === 301 && r.rank === 5 && bannerOf(r)?.type === 400).map((r)=>r.time));
    return records.filter((r)=>r.gachaType === 301 && times.has(r.time)).map((r)=>r.id);
}
export function pullsByPool(records) {
    const pulls = {
        character: [],
        weapon: [],
        chronicled: [],
        standard: [],
        novice: []
    };
    const since = {
        character: {
            4: 0,
            5: 0
        },
        weapon: {
            4: 0,
            5: 0
        },
        chronicled: {
            4: 0,
            5: 0
        },
        standard: {
            4: 0,
            5: 0
        },
        novice: {
            4: 0,
            5: 0
        }
    };
    const guaranteed = {
        character: false,
        weapon: false,
        chronicled: false,
        standard: false,
        novice: false
    };
    let radiance = RADIANCE_START;
    for (const record of records){
        const pool = poolOf(record.gachaType);
        if (pool === undefined) continue;
        const count = since[pool];
        count[4]++;
        count[5]++;
        const pull = {
            ...record,
            pool,
            pity: 0
        };
        if (record.rank === 4) {
            pull.pity = count[4];
            pull.run = count[5];
            count[4] = 0;
        } else if (record.rank === 5) {
            pull.pity = count[5];
            count[5] = 0;
            if (pool === "character" || pool === "weapon") {
                // 非常驻五星视为 UP，兼容导入文件补填的统一时间与卡池实际时间不符。
                const up = !isStandard(record.itemId) || !!bannerOf(record)?.up5.includes(record.itemId);
                const counted = pool === "character" && record.time >= RADIANCE_FROM;
                // 游戏明确返回的明光标记优先于本地推算。
                if (record.radiance === true) {
                    pull.tag = "radiance";
                    guaranteed[pool] = false;
                    if (counted) radiance = nextRadiance(radiance, pull.tag);
                } else if (guaranteed[pool]) {
                    pull.tag = "guaranteed";
                    guaranteed[pool] = !up;
                } else if (up) {
                    pull.tag = counted && radiance >= RADIANCE_LIMIT ? "radiance" : "won";
                    if (counted) radiance = nextRadiance(radiance, pull.tag);
                } else {
                    pull.tag = "lost";
                    guaranteed[pool] = true;
                    if (counted) radiance = nextRadiance(radiance, pull.tag);
                }
            }
        }
        pulls[pool].push(pull);
    }
    return pulls;
}
export function summarize(key, pulls) {
    let pity = 0;
    let pity4 = 0;
    for (const pull of pulls){
        pity = pull.rank === 5 ? 0 : pity + 1;
        pity4 = pull.rank >= 4 ? 0 : pity4 + 1;
    }
    if (key === "novice") pity = pulls.length;
    const fives = pulls.filter((pull)=>pull.rank === 5);
    const ups = fives.filter((pull)=>pull.tag !== "lost");
    const lastUp = pulls.findLastIndex((pull)=>pull.rank === 5 && pull.tag !== "lost");
    const last5 = fives.at(-1);
    // 汇总与单条标记共用明光计数，5.0 之前的记录不参与。
    let radiance = key === "character" ? RADIANCE_START : 0;
    if (key === "character") {
        for (const pull of fives){
            if (pull.time >= RADIANCE_FROM) radiance = nextRadiance(radiance, pull.tag);
        }
    }
    return {
        key,
        total: pulls.length,
        first: pulls[0]?.time,
        last: pulls.at(-1)?.time,
        pity,
        pity4,
        guaranteed: last5?.tag === "lost",
        radiance,
        fives: fives.toReversed(),
        fours: pulls.filter((pull)=>pull.rank === 4).toReversed(),
        average: fives.length > 0 ? fives.reduce((sum, pull)=>sum + pull.pity, 0) / fives.length : undefined,
        averageUp: (key === "character" || key === "weapon") && ups.length > 0 ? (lastUp + 1) / ups.length : undefined
    };
}
export function summarizeAll(records) {
    const pulls = pullsByPool(records);
    return POOLS.map((key)=>summarize(key, pulls[key]));
}
export function luckOf(pity, of) {
    const share = pity / of;
    return share <= 0.67 ? "good" : share <= 0.84 ? "fair" : "bad";
}
export function bannerPulls(records) {
    const pulls = pullsByPool(records);
    return BANNERS.map((banner)=>{
        const pool = poolOf(banner.type);
        const mine = (pool ? pulls[pool] : []).filter((pull)=>pull.gachaType === banner.type && banner.from <= pull.time && pull.time <= banner.to);
        const fives = mine.filter((pull)=>pull.rank === 5);
        let carried = 0;
        const lastPull = mine.at(-1);
        if (lastPull && pool) {
            const all = pulls[pool];
            const end = all.indexOf(lastPull);
            for(let i = end; i >= 0 && all[i]?.rank !== 5; i--)carried++;
        }
        return {
            banner,
            pulls: mine.length,
            fours: mine.filter((pull)=>pull.rank === 4).length,
            // 集录四星不标记 UP，避免整组物品都出现强调边框。
            fourItems: fourItems(mine, pool === "chronicled" ? [] : banner.up4),
            fives: fives.toReversed(),
            carried,
            gotUp: fives.some((pull)=>banner.up5.includes(pull.itemId))
        };
    }).toReversed();
}
// 每期四星按 UP、数量、最近出货顺序排列，同一物品合并计数。
function fourItems(pulls, up4) {
    const items = new Map();
    for (const [index, pull] of pulls.entries()) {
        if (pull.rank !== 4) continue;
        const previous = items.get(pull.itemId);
        if (previous) {
            previous.count++;
            previous.last = index;
        } else {
            items.set(pull.itemId, { itemId: pull.itemId, name: pull.name, count: 1, up: up4.includes(pull.itemId), last: index });
        }
    }
    return [...items.values()]
        .sort((a, b) => Number(b.up) - Number(a.up) || b.count - a.count || b.last - a.last)
        .map(({ itemId, name, count, up }) => ({ itemId, name, count, up }));
}
export const VERSIONS = [
    ...new Set(BANNERS.map((banner)=>banner.version))
];
export function latestVersion() {
    const version = VERSIONS.at(-1) ?? "";
    const second = BANNERS.some((banner)=>banner.version === version && banner.phase >= 2);
    return {
        version,
        second
    };
}
// 最近 UP 排除集录祈愿，上下半编号与卡池历史保持一致。
export function lastFeatured(itemId) {
    const banner = BANNERS.findLast(b => b.type !== 500 && (b.up5.includes(itemId) || b.up4.includes(itemId)));
    return banner && { version: banner.version, half: banner.phase >= 2 ? 1 : 0 };
}

// 单物品记录沿用卡池保底标记，时间相同时按原始长编号倒序。
export function itemPulls(records, itemId) {
    return Object.values(pullsByPool(records)).flat().filter(pull => pull.itemId === itemId)
        .sort((a, b) => b.time - a.time || compareIds(b.id, a.id));
}

// 把后端的实时抽取转换为普通记录模型；实时记录没有可用于导出的正式编号。
export function liveWishes(rows = [], radianceIds = []) {
    const marked = new Set((radianceIds || []).map(String));
    return rows.map(([gachaType, itemId, time, place, radiance]) => ({
        id: `live:${gachaType}:${time}:${place}`,
        gachaType: Number(gachaType),
        itemId: Number(itemId),
        rank: 0,
        time: Number(time),
        place: Number(place),
        live: true,
        radiance: Boolean(radiance),
    }));
}

// 记录按时间合并，时间相同时正式记录先后及实时 place 保持十连顺序。
export function mergeWishRecords(records, live = []) {
    const formal = [...records].sort((a, b) => compareIds(a.id, b.id));
    const waiting = [...live].sort((a, b) => a.time - b.time || a.place - b.place);
    const merged = [...formal, ...waiting];
    return merged.sort((a, b) => a.time - b.time || Number(a.live) - Number(b.live) || (a.live ? a.place - b.place : compareIds(a.id, b.id)));
}

// 总结按星级、数量排列，仅汇总可映射到对应图鉴的物品。
export function wishInventory(records, kind) {
    const counts = new Map();
    for (const record of records) {
        if (itemOf(record.itemId)?.kind !== kind) continue;
        const entry = counts.get(record.itemId);
        if (entry) entry.count++;
        else counts.set(record.itemId, { record, count: 1 });
    }
    return [...counts.values()].sort((a, b) => b.record.rank - a.record.rank || b.count - a.count || a.record.itemId - b.record.itemId);
}
export function featuredHistory() {
    const byItem = new Map();
    for (const banner of BANNERS){
        // 集录的五星计入复刻历史，四星仅统计活动祈愿。
        const chronicled = banner.type === 500;
        const version = VERSIONS.indexOf(banner.version);
        const half = banner.phase >= 2 ? 1 : 0;
        for (const [rank, list] of [
            [
                5,
                banner.up5
            ],
            [
                4,
                chronicled ? [] : banner.up4
            ]
        ]){
            for (const itemId of list){
                const item = itemOf(itemId);
                if (!item) continue;
                let entry = byItem.get(itemId);
                if (!entry) {
                    entry = {
                        itemId,
                        kind: item.kind,
                        rank,
                        times: [],
                        standard: isStandard(itemId)
                    };
                    byItem.set(itemId, entry);
                }
                if (!entry.times.some((t)=>t.version === version && t.half === half && t.chronicled === chronicled)) {
                    entry.times.push({
                        version,
                        half,
                        chronicled
                    });
                }
            }
        }
    }
    return [
        ...byItem.values()
    ];
}
