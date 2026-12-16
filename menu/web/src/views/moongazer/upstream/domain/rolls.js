// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 移植上游 v0.6.8：按游戏真实档位恢复副词条精度。
import { builds as data } from "./gameData.js";

const table = data.substatRolls;

/** 每两位表示副词条索引与 1～4 档；初始词条等级为 0，之后每四级强化一次。 */
export function rollHistory(artifact) {
    const { rolls, substats, level, rarity } = artifact;
    if (!rolls || !/^(\d[1-4])+$/.test(rolls)) return undefined;
    const pairs = rolls.match(/\d\d/g) ?? [];
    const start = pairs.length - Math.floor(level / 4);
    const history = substats.map(() => []);
    for (const [i, pair] of pairs.entries()) {
        const index = Number(pair[0]);
        const tier = Number(pair[1]);
        const substat = substats[index];
        const list = history[index];
        if (!substat || !list) return undefined;
        list.push({ tier, level: i < start ? 0 : (i - start + 1) * 4,
            value: table[rarity]?.[substat.key]?.[tier - 1] });
    }
    return history;
}

/** 百分比误差不超过 0.06、固定值误差不超过 0.6 时才采用档位总和。 */
export function exactSubstats(artifact) {
    const history = rollHistory(artifact);
    return artifact.substats.map((substat, i) => {
        const sum = history?.[i]?.reduce((total, roll) => total + (roll.value ?? Number.NaN), 0);
        const slack = substat.key.endsWith("_") ? 0.06 : 0.6;
        return sum !== undefined && Math.abs(sum - substat.value) <= slack
            ? { ...substat, value: sum } : substat;
    });
}
