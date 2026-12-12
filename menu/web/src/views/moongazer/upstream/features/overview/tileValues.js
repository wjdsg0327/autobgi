// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { text } from "../../i18n.js";
import { formatAmount, formatMonthDay, formatNumber, formatTime, signedDelta } from "../../lib/format.js";
const { tiles } = text;
const noted = (note)=>({
        deltas: [],
        note
    });
const FIRST = noted(tiles.first);
function since(deltas) {
    return {
        deltas: deltas.map(signedDelta),
        note: tiles.sincePrevious
    };
}
export function countTiles(snapshot, older) {
    const now = snapshot.summary;
    const before = older[0]?.summary;
    function currency(label, key) {
        const format = key === "mora" ? formatAmount : formatNumber;
        const known = older.find((s)=>s.summary[key] !== null);
        const last = known?.summary[key] ?? null;
        const value = now[key];
        if (value === null) {
            if (!known || last === null) return {
                label,
                value: text.number.missing,
                change: null
            };
            const when = `${formatMonthDay(known.takenAt)} ${formatTime(known.takenAt)}`;
            return {
                label,
                value: format(last),
                change: noted(tiles.borrowed(when))
            };
        }
        const change = older.length === 0 ? FIRST : last === null ? null : since([
            value - last
        ]);
        return {
            label,
            value: format(value),
            change
        };
    }
    function count(label, key) {
        const value = now[key];
        return {
            label,
            value: formatNumber(value),
            change: before ? since([
                value - before[key]
            ]) : FIRST
        };
    }
    function lowArtifacts() {
        const label = tiles.lowArtifacts;
        const four = now.artifacts4;
        const three = now.artifacts3;
        if (four === null || three === null) return {
            label,
            value: text.number.missing,
            change: null
        };
        if (four === 0 && three === 0) {
            return {
                label,
                value: tiles.notIncluded,
                hint: tiles.notIncludedHint,
                change: null
            };
        }
        const value = tiles.pair(formatNumber(four), formatNumber(three));
        if (!before) return {
            label,
            value,
            change: FIRST
        };
        const { artifacts4: fourBefore, artifacts3: threeBefore } = before;
        const known = fourBefore !== null && threeBefore !== null && fourBefore + threeBefore > 0;
        const change = known ? since([
            four - fourBefore,
            three - threeBefore
        ]) : null;
        return {
            label,
            value,
            change
        };
    }
    return [
        currency(tiles.mora, "mora"),
        currency(tiles.primogems, "primogems"),
        {
            ...count(tiles.characters, "characters"),
            page: "characters"
        },
        {
            ...count(tiles.weapons, "weapons"),
            page: "weapons"
        },
        {
            ...count(tiles.artifacts, "artifacts"),
            page: "artifacts"
        },
        {
            ...lowArtifacts(),
            page: "artifacts"
        }
    ];
}
