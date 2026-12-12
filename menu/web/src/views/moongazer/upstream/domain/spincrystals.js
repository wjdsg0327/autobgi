// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { collection as data } from "./gameData.js";
const table = data;
export const SPINCRYSTALS = table.spincrystals;
export const SPINCRYSTAL_AREAS = Object.entries(table.spincrystalAreas).map(([id, name])=>({
        id: Number(id),
        name
    }));
export function spincrystalView(account) {
    const placed = account.collections?.spincrystals;
    const rows = SPINCRYSTALS.map((info)=>({
            info,
            status: placed?.has(info.id) ? "placed" : (account.materials.get(info.key) ?? 0) > 0 ? "bag" : "none"
        }));
    return {
        rows,
        placed: rows.filter((r)=>r.status === "placed").length,
        bag: rows.filter((r)=>r.status === "bag").length,
        realmRead: placed !== undefined
    };
}
