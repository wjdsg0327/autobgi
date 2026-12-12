// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { lastMonthlyReset } from "./gameTime.js";
import { characterData } from "./names.js";
const PRIMOGEMS_PER_WISH = 160;
const STARGLITTER_PER_FATE = 5;
const STARDUST_PER_FATE = 75;
const STARDUST_FATES_A_MONTH = 5;
export function wishBudget(account, now) {
    const has = (key)=>account?.materials.get(key) ?? 0;
    const shop = account?.tasks?.bargains;
    const thisMonth = shop !== undefined && shop.at >= lastMonthlyReset(now);
    const dust = shop?.fates.find((fate)=>fate.item === "IntertwinedFate" && fate.currency === "MasterlessStardust");
    const limit = dust?.limit ?? STARDUST_FATES_A_MONTH;
    const bought = dust && thisMonth ? dust.bought : 0;
    const fours = (account?.characters ?? []).filter((c)=>characterData(c.key).rarity === 4);
    return {
        fates: has("IntertwinedFate"),
        primogems: has("Primogem"),
        genesis: has("GenesisCrystal"),
        starglitter: has("MasterlessStarglitter"),
        stardust: has("MasterlessStardust"),
        acquaint: has("AcquaintFate"),
        stardustLeft: Math.max(0, limit - bought),
        stardustRead: dust !== undefined,
        fourStars: fours.length,
        maxed: fours.filter((c)=>c.constellation >= 6).length
    };
}
export function budgetWishes(budget, genesis) {
    const primogems = Math.floor(budget.primogems / PRIMOGEMS_PER_WISH);
    const withGenesis = Math.floor((budget.primogems + budget.genesis) / PRIMOGEMS_PER_WISH);
    const parts = {
        fates: budget.fates,
        primogems,
        genesis: genesis ? withGenesis - primogems : 0,
        starglitter: Math.floor(budget.starglitter / STARGLITTER_PER_FATE),
        stardust: Math.min(Math.floor(budget.stardust / STARDUST_PER_FATE), budget.stardustLeft)
    };
    return {
        ...parts,
        total: Object.values(parts).reduce((sum, n)=>sum + n, 0)
    };
}
