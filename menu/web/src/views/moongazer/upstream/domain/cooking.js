// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { collection as data } from "./gameData.js";
import { lookup } from "./names.js";
import { fitsPicks } from '../lib/picks.js'
export const RECIPE_TYPES = [
    "heal",
    "attack",
    "defense",
    "adventure"
];
const QUEST_TYPES = [
    "archon",
    "world",
    "legend",
    "commission",
    "event"
];
const table = data;
function source(raw) {
    const { kind, text, city, level, quest } = raw;
    if (kind === "note" && text !== undefined) return [
        {
            kind,
            text
        }
    ];
    if (kind === "reputation" && city !== undefined && level !== undefined) {
        return [
            {
                kind,
                city,
                level
            }
        ];
    }
    const type = QUEST_TYPES.find((t)=>t === raw.type);
    if (kind === "quest" && type && quest !== undefined) return [
        {
            kind,
            type,
            quest
        }
    ];
    return [];
}
export const RECIPES = table.recipes.flatMap((raw)=>{
    const type = RECIPE_TYPES.find((t)=>t === raw.type);
    return type ? [
        {
            ...raw,
            type,
            sources: raw.sources.flatMap(source)
        }
    ] : [];
});
export const SPECIAL_DISHES = RECIPES.filter((r)=>r.special).length;
export function cookingView(account) {
    const levels = account.collections?.recipeLevels;
    if (!levels) return undefined;
    const codex = account.collections?.codex;
    const owned = new Set(account.characters.map((c)=>c.key));
    const rows = RECIPES.map((info)=>{
        const level = levels.get(info.id);
        const special = info.special;
        return {
            info,
            level,
            status: level === undefined ? "unlearned" : level >= info.most ? "mastered" : "learning",
            specialHad: special && codex ? codex.has(special.codex) : undefined,
            specialOwned: special ? owned.has(special.character) : undefined
        };
    });
    return {
        rows,
        learned: rows.filter((r)=>r.status !== "unlearned").length,
        mastered: rows.filter((r)=>r.status === "mastered").length,
        specialsHad: codex && rows.filter((r)=>r.specialHad).length
    };
}
// 食谱按料理名搜索，开启特色料理时才把对应特色料理名加入搜索范围。
export function listedRecipes(view, type, filter, query = "", specials = true) {
    const q = query.trim().toLowerCase();
    return view.rows.filter(({ info, status })=>(type === null || info.type === type) &&
        fitsPicks(Array.isArray(filter) ? filter : filter === 'all' ? [] : [filter], value => status === value) &&
        (q === "" || info.name.toLowerCase().includes(q) ||
            (specials && info.special !== undefined && lookup("materials", info.special.dish).name.toLowerCase().includes(q))));
}
