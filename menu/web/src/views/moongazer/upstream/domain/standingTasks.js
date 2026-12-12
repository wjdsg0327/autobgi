// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { lastDailyReset, lastMonthlyReset, lastWeeklyReset, nextMonthlyReset, nextWeeklyReset } from "./gameTime.js";
export const STANDING_TASKS = [
    "battlePass",
    "reputation",
    "shop",
    "arRewards"
];
const PERIODS = {
    battlePass: "weekly",
    reputation: "weekly",
    shop: "monthly",
    arRewards: "none"
};
const MAX_AR = 60;
const NOT_READ = {
    auto: "notRead"
};
const judged = (done, detail)=>({
        auto: done ? "done" : "notDone",
        detail
    });
export function standing(task, account, now) {
    const period = PERIODS[task];
    const span = spanOf(period, now);
    const ar = account.player?.ar;
    const key = task === "arRewards" && ar !== undefined ? `ar${ar}` : undefined;
    return {
        period,
        ...span,
        key,
        ...judge(task, account, span.start)
    };
}
function spanOf(period, now) {
    switch(period){
        case "weekly":
            return {
                start: lastWeeklyReset(now),
                endsAt: nextWeeklyReset(now)
            };
        case "monthly":
            return {
                start: lastMonthlyReset(now),
                endsAt: nextMonthlyReset(now)
            };
        case "none":
            return {
                start: lastDailyReset(now)
            };
    }
}
function judge(task, account, start) {
    const tasks = account.tasks;
    switch(task){
        case "battlePass":
        case "reputation":
            return {
                auto: "manual"
            };
        case "shop":
            {
                const shop = tasks?.bargains;
                const fates = shop?.fates.flatMap(({ item, bought, limit })=>limit ? [
                        {
                            item,
                            bought: shop.at >= start ? bought : 0,
                            limit
                        }
                    ] : []);
                if (!fates?.length) return NOT_READ;
                return judged(fates.every((fate)=>fate.bought >= fate.limit), {
                    task,
                    fates
                });
            }
        case "arRewards":
            {
                const claimed = tasks?.arRewards;
                const ar = account.player?.ar;
                if (!claimed || ar === undefined) return NOT_READ;
                const taken = new Set(claimed);
                let claimable = 0;
                for(let rank = 2; rank <= Math.min(ar, MAX_AR); rank++)if (!taken.has(rank)) claimable++;
                return judged(claimable === 0, {
                    task,
                    claimable
                });
            }
    }
}
