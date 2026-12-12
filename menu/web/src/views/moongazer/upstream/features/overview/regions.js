// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { CITIES, cityExploration } from "../../domain/overviewData.js";
import { text } from "../../i18n.js";
export function formatExploration(fraction) {
    if (fraction === null) return text.regions.unknownPercent;
    if (fraction >= 1) return "100%";
    return `${(Math.floor(fraction * 1000) / 10).toFixed(1)}%`;
}
export function offeringsLine(city, levels) {
    const parts = city.offerings.flatMap((offering)=>{
        const level = levels.get(offering.id) ?? 0;
        return level > 0 ? [
            text.regions.offering(offering.name, level)
        ] : [];
    });
    return parts.length > 0 ? parts.join(" · ") : text.regions.noOffering;
}
export function regionTiles(exploration) {
    return CITIES.flatMap((city)=>{
        const statue = exploration.statues.get(city.id) ?? 0;
        const reputation = exploration.reputation.get(city.id) ?? 0;
        const fraction = exploration.explore ? cityExploration(city.id, exploration.explore) : null;
        if (statue === 0 && reputation === 0 && !fraction) return [];
        const levels = [
            text.regions.statue(statue)
        ];
        if (reputation > 0) levels.push(text.regions.reputation(reputation));
        return [
            {
                id: city.id,
                name: city.name,
                fraction,
                levels: levels.join(" · "),
                offerings: offeringsLine(city, exploration.offerings)
            }
        ];
    });
}
