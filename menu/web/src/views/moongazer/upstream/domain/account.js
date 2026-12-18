// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { parseEvents, parseTasks } from "./accountTasks.js";
import { artifacts, characterInfo, characters, materials, weapons } from "./good.js";
import { count, idMap, list, ms, num, record, size, str } from "./json.js";
function player(value) {
    const raw = record(value);
    if (!raw) return undefined;
    const picture = record(raw.profilePicture);
    const birthday = record(raw.birthday);
    const month = num(birthday?.month);
    const day = num(birthday?.day);
    return {
        uid: num(raw.uid),
        ar: num(raw.ar),
        wl: count(raw.wl),
        nickname: str(raw.nickname),
        signature: str(raw.signature),
        profilePicture: num(picture?.id),
        profileFrame: num(picture?.frameId),
        nameCard: num(raw.nameCard),
        birthday: month !== undefined && day !== undefined ? {
            month,
            day
        } : undefined
    };
}
function bestComfort(value) {
    let best;
    for (const layout of Object.values(record(record(value)?.comfort) ?? {})){
        const raw = record(layout);
        if (!raw) continue;
        const blocks = list(raw.blocks) ?? [];
        const total = blocks.reduce((sum, block)=>sum + count(block), count(raw.mansion));
        best = Math.max(best ?? 0, total);
    }
    return best;
}
function anecdotes(value) {
    const raw = record(value);
    if (!raw) return undefined;
    const entries = new Map();
    for (const [key, entry] of Object.entries(record(raw.anecdotes) ?? {})){
        const id = Number(key);
        const fields = record(entry);
        if (!Number.isInteger(id) || !fields) continue;
        entries.set(id, {
            state: count(fields.state),
            finishCount: count(fields.finishCount)
        });
    }
    const unlocked = (list(raw.unlockedAreas) ?? []).map(num);
    const reward = record(raw.reward);
    return {
        entries,
        unlockedAreas: new Set(unlocked.filter((id)=>id !== undefined)),
        reward: reward && {
            index: count(reward.index),
            progress: count(reward.progress),
            target: count(reward.target)
        },
        lastWish: ms(record(raw.wish)?.lastWishTime)
    };
}
function achievements(raw) {
    const ids = list(raw.gi_achievements);
    if (!ids) return undefined;
    const times = record(raw.gi_achievement_times);
    const done = new Map();
    for (const id of ids){
        if (typeof id === "number") done.set(id, ms(times?.[String(id)]));
    }
    const counts = record(raw.gi_achievement_progress);
    let progress = null;
    if (counts) {
        progress = new Map();
        for (const [key, entry] of Object.entries(counts)){
            const id = Number(key);
            const fields = record(entry);
            if (!Number.isInteger(id) || !fields) continue;
            progress.set(id, {
                current: count(fields.progress),
                total: count(fields.total)
            });
        }
    }
    return {
        done,
        progress,
        // 已完成成就的游戏记录计数与未完成档位进度分别读取。
        counts: idMap(raw.gi_achievement_counts)
    };
}
function exploration(value) {
    const raw = record(value);
    if (!raw) return undefined;
    const statues = new Map();
    for (const [key, entry] of Object.entries(record(raw.statues) ?? {})){
        const level = num(record(entry)?.level);
        if (level !== undefined) statues.set(Number(key), level);
    }
    return {
        statues,
        reputation: idMap(raw.reputation),
        offerings: idMap(raw.offerings),
        explore: record(raw.explore) ? idMap(raw.explore) : undefined
    };
}
function strings(value) {
    return list(value)?.filter((item)=>typeof item === "string") ?? [];
}
function endgame(value) {
    const raw = record(value);
    if (!raw) return undefined;
    const theater = record(raw.theater);
    const season = num(theater?.season);
    return {
        theater: theater && season !== undefined ? {
            season,
            level: num(theater.level),
            acts: count(theater.acts),
            stars: count(theater.stars),
            maxStars: count(theater.maxStars),
            starredActs: list(theater.starredActs)?.flatMap((act)=>num(act) ?? []),
            // 缺少字段表示未读取，空对象表示已读取且没有圣牌。
            arcana: record(theater.arcana) ? idMap(theater.arcana) : undefined
        } : undefined,
        stygian: list(record(raw.stygian)?.records)?.flatMap((item)=>{
            const entry = record(item);
            const season = num(entry?.season);
            const at = ms(entry?.at);
            if (!entry || season === undefined || at === undefined) return [];
            const fights = (list(entry.fights) ?? []).map((fight)=>({
                    time: count(record(fight)?.time),
                    done: record(fight)?.done === true,
                    team: strings(record(fight)?.team)
                }));
            return [
                {
                    season,
                    difficulty: count(entry.difficulty),
                    at,
                    fights
                }
            ];
        }),
        abyss: list(record(raw.abyss)?.periods)?.flatMap((item)=>{
            const entry = record(item);
            const season = num(entry?.season);
            if (!entry || season === undefined) return [];
            const picked = (list(entry.picked) ?? []).flatMap((pick)=>str(record(pick)?.key) ?? []);
            return [
                {
                    season,
                    floor: count(entry.floor),
                    chamber: count(entry.chamber),
                    picked
                }
            ];
        })
    };
}
function collections(raw) {
    const items = record(raw.gi_collections);
    const wardrobe = record(raw.gi_wardrobe);
    if (!items && !wardrobe) return undefined;
    let hangouts;
    // 保留各章结局进度，同时累计概览使用的邀约总数。
    const hangoutEndings = new Map();
    for (const [id, chapter] of Object.entries(record(items?.hangouts) ?? {})){
        hangouts ??= {
            claimed: 0,
            total: 0
        };
        const endings = { claimed: 0, total: 0 };
        for (const ending of Object.values(record(record(chapter)?.endings) ?? {})){
            endings.total++;
            if (ending === "claimed") endings.claimed++;
        }
        hangouts.total += endings.total;
        hangouts.claimed += endings.claimed;
        if (/^\d+$/.test(id)) hangoutEndings.set(Number(id), endings);
    }
    // 已完成列表缺失时，保留任务未读取的状态。
    const quests = record(items?.quests);
    const finished = list(quests?.finished);
    return {
        blueprintIds: ids(items?.blueprints),
        formulas: ids(record(items?.crafting)?.crafting),
        furnishingSets: ids(items?.furnishingSets),
        companionRewards: ids(items?.companionRewards),
        spincrystals: ids(items?.spincrystals),
        outfits: size(record(wardrobe?.outfits)?.owned),
        gliders: size(record(wardrobe?.gliders)?.owned),
        tcgCards: size(record(items?.tcg)?.cards),
        recipes: size(items?.recipes),
        blueprints: size(items?.blueprints),
        hangouts,
        hangoutEndings: hangouts && hangoutEndings,
        livingBeings: size(record(items?.archive)?.livingBeings),
        quests: finished && ids(finished),
        activeQuests: finished && (ids(quests?.active) ?? new Set()),
        recipeLevels: levels(items?.recipes),
        codex: ids(record(items?.archive)?.materials)
    };
}
function levels(value) {
    const items = record(value);
    if (!items) return undefined;
    const found = new Map();
    for (const [key, level] of Object.entries(items)){
        if (typeof level === "number" && /^\d+$/.test(key)) found.set(Number(key), level);
    }
    return found;
}
function ids(value) {
    const items = list(value);
    return items && new Set(items.filter((id)=>typeof id === "number"));
}
export function parseAccount(value) {
    const raw = record(value) ?? {};
    const info = characterInfo(raw.gi_characters);
    return {
        player: player(raw.gi_player),
        maxFriendship: record(raw.gi_characters) ? [
            ...info.values()
        ].filter((c)=>c.friendship === 10).length : undefined,
        achievements: achievements(raw),
        anecdotes: anecdotes(raw.gi_anecdotes),
        tasks: parseTasks(raw.gi_tasks, num(record(raw.gi_player)?.resin), bestComfort(raw.gi_teapot)),
        events: parseEvents(raw.gi_events),
        exploration: exploration(raw.gi_exploration),
        endgame: endgame(raw.gi_endgame),
        collections: collections(raw),
        characters: characters(raw.characters),
        weapons: weapons(raw.weapons),
        artifacts: artifacts(raw.artifacts),
        materials: materials(raw.materials),
        characterInfo: info,
        traveler: num(raw.mg_traveler),
        furnishings: record(raw.mg_furnishings) && idMap(raw.mg_furnishings)
    };
}
