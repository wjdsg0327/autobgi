// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { nextRadiance, RADIANCE_LIMIT, RADIANCE_START } from "./wishes.js";
const DONE = 1e-10;
function characterRate(wish) {
    return Math.min(1, wish <= 73 ? 0.006 : 0.006 + 0.06 * (wish - 73));
}
function weaponRate(wish) {
    return Math.min(1, wish <= 62 ? 0.007 : 0.007 + 0.07 * (wish - 62));
}
export const LOSE = 0.5;
function arrivals(copies, states, start, step) {
    const pmf = Array.from({
        length: copies
    }, ()=>[
            0
        ]);
    if (copies > 0) {
        let now = new Float64Array(states * copies);
        now[start] = 1;
        let left = 1;
        for(let wish = 1; left > DONE; wish++){
            const next = new Float64Array(states * copies);
            for(let got = 0; got < copies; got++){
                for(let state = 0; state < states; state++){
                    const mass = now[got * states + state] ?? 0;
                    if (mass === 0) continue;
                    step(state, mass, (to, m)=>{
                        next[got * states + to] = (next[got * states + to] ?? 0) + m;
                    }, (to, m)=>{
                        const list = pmf[got];
                        if (list) list[wish] = (list[wish] ?? 0) + m;
                        if (got + 1 < copies) {
                            next[(got + 1) * states + to] = (next[(got + 1) * states + to] ?? 0) + m;
                        } else {
                            left -= m;
                        }
                    });
                }
            }
            now = next;
        }
    }
    const dense = pmf.map((list)=>Float64Array.from(list, (value)=>value ?? 0));
    return {
        pmf: dense,
        cdf: dense.map((list)=>{
            const cdf = new Float64Array(list.length);
            let sum = 0;
            list.forEach((value, t)=>{
                sum += value;
                cdf[t] = sum;
            });
            return cdf;
        }),
        mean: dense.map((list)=>list.reduce((sum, value, t)=>sum + value * t, 0))
    };
}
const CHARACTER_PITY = 90;
const WEAPON_PITY = 80;
export function characterArrivals(state, copies) {
    const index = (pity, guaranteed, count)=>(pity * 2 + guaranteed) * (RADIANCE_LIMIT + 1) + count;
    const start = index(Math.min(Math.max(0, state.pity), CHARACTER_PITY - 1), state.guaranteed ? 1 : 0, Math.min(Math.max(0, state.radiance ?? RADIANCE_START), RADIANCE_LIMIT));
    return arrivals(copies, CHARACTER_PITY * 2 * (RADIANCE_LIMIT + 1), start, (s, m, stay, arrive)=>{
        const count = s % (RADIANCE_LIMIT + 1);
        const guaranteed = Math.floor(s / (RADIANCE_LIMIT + 1)) % 2;
        const pity = Math.floor(s / (2 * (RADIANCE_LIMIT + 1)));
        const rate = characterRate(pity + 1);
        if (rate < 1) stay(index(pity + 1, guaranteed, count), m * (1 - rate));
        const hit = m * rate;
        // 与记录标签共用明光状态转移，大保底维持原计数。
        if (guaranteed) arrive(index(0, 0, count), hit);
        else if (count >= RADIANCE_LIMIT) arrive(index(0, 0, nextRadiance(count, "radiance")), hit);
        else {
            arrive(index(0, 0, nextRadiance(count, "won")), hit * (1 - LOSE));
            stay(index(0, 1, nextRadiance(count, "lost")), hit * LOSE);
        }
    });
}
export function weaponArrivals(state, copies) {
    const index = (pity, guaranteed, fate)=>(pity * 2 + guaranteed) * 2 + fate;
    const start = index(Math.min(Math.max(0, state.pity), WEAPON_PITY - 1), state.guaranteed ? 1 : 0, state.fate > 0 ? 1 : 0);
    return arrivals(copies, WEAPON_PITY * 4, start, (s, m, stay, arrive)=>{
        const fate = s % 2;
        const guaranteed = Math.floor(s / 2) % 2;
        const pity = Math.floor(s / 4);
        const rate = weaponRate(pity + 1);
        if (rate < 1) stay(index(pity + 1, guaranteed, fate), m * (1 - rate));
        const hit = m * rate;
        if (fate) arrive(index(0, 0, 0), hit);
        else if (guaranteed) {
            arrive(index(0, 0, 0), hit / 2);
            stay(index(0, 0, 1), hit / 2);
        } else {
            arrive(index(0, 0, 0), hit * 0.375);
            stay(index(0, 0, 1), hit * 0.375);
            stay(index(0, 1, 1), hit * 0.25);
        }
    });
}
const at = (list, t)=>list === undefined ? 1 : t >= list.length ? 1 : t < 0 ? 0 : list[t] ?? 0;
export function chanceWithin(character, characters, weapon, weapons, budget) {
    const w = weapons > 0 ? weapon.cdf[weapons - 1] : undefined;
    if (characters === 0) return at(w, budget);
    const c = character.pmf[characters - 1];
    if (!c) return 0;
    let chance = 0;
    for(let t = 1; t < c.length && t <= budget; t++)chance += (c[t] ?? 0) * at(w, budget - t);
    return Math.min(1, chance);
}
export function meanWishes(character, characters, weapon, weapons) {
    return (characters > 0 ? character.mean[characters - 1] ?? 0 : 0) + (weapons > 0 ? weapon.mean[weapons - 1] ?? 0 : 0);
}
export const STRATEGIES = [
    "weapon",
    0,
    1,
    2,
    3,
    4,
    5,
    6
];
export function strategySteps(strategy) {
    const steps = [];
    if (strategy === "weapon") {
        steps.push({
            characters: 0,
            weapons: 1
        });
        for(let c = 1; c <= 7; c++)steps.push({
            characters: c,
            weapons: 1
        });
    } else {
        for(let c = 1; c <= strategy + 1; c++)steps.push({
            characters: c,
            weapons: 0
        });
        steps.push({
            characters: strategy + 1,
            weapons: 1
        });
        for(let c = strategy + 2; c <= 7; c++)steps.push({
            characters: c,
            weapons: 1
        });
    }
    for(let w = 2; w <= 5; w++)steps.push({
        characters: 7,
        weapons: w
    });
    return steps;
}
export function refundPerWish(maxed) {
    const four = 0.284 * 2 + 0.716 * (maxed * 5 + (1 - maxed) * 2);
    const won = 1 / (1 + LOSE + LOSE ** 2 + LOSE ** 3);
    const standard = (1 - won) / (2 - won);
    const starglitter = 0.13 * four + 0.016 * standard * 10;
    return {
        starglitter,
        fates: starglitter / 5
    };
}
