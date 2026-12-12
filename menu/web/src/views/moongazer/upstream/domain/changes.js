// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { lookup } from "./names.js";
import { text } from "../i18n.js";
import { isRecord } from "../lib/backend/shared.js";
import { formatNumber, formatTimeWithSeconds, movedTo, wayOf } from "../lib/format.js";
const c = text.sync.change;
const detail = text.characterDetail;
const FIELDS = {
    level: detail.level,
    ascension: detail.ascension,
    constellation: detail.constellation
};
const WEAPON_FIELDS = {
    level: detail.level,
    ascension: detail.ascension,
    refinement: detail.refinement
};
const TALENTS = [
    "auto",
    "skill",
    "burst"
];
const CURRENCIES = [
    "Primogem",
    "Mora"
];
const SECOND = 1000;
const ITEM = 2;
const numberOf = (value)=>typeof value === "number" ? value : undefined;
const keyOf = (item)=>isRecord(item) && typeof item.key === "string" ? item.key : undefined;
const isTalent = (value)=>TALENTS.some((talent)=>talent === value);
const same = (a, b)=>JSON.stringify(a) === JSON.stringify(b);
const plain = (label)=>({
        label,
        change: null
    });
function count(counts, key) {
    counts.set(key, (counts.get(key) ?? 0) + 1);
}
function addedIds(before, after) {
    if (!Array.isArray(after)) return 0;
    const had = new Set(Array.isArray(before) ? before : []);
    return after.filter((id)=>!had.has(id)).length;
}
function moved(name, label, from, to) {
    const now = numberOf(to);
    if (now === undefined || from === to) return [];
    const was = numberOf(from);
    if (was === undefined) return [
        {
            label: c.named(name, label),
            change: movedTo(0, now)
        }
    ];
    return [
        {
            label: c.named(name, detail.changedFrom(label, was)),
            change: movedTo(was, now)
        }
    ];
}
function characterLines(key, path, before, after) {
    const name = lookup("characters", key).name;
    const [, , field, talent] = path;
    if (field === undefined) {
        if (before === null) return after === null ? [] : [
            plain(c.gained(name, 1))
        ];
        if (!isRecord(before) || !isRecord(after)) return [];
        const was = isRecord(before.talent) ? before.talent : {};
        const now = isRecord(after.talent) ? after.talent : {};
        return [
            ...Object.entries(FIELDS).flatMap(([at, label])=>moved(name, label, before[at], after[at])),
            ...TALENTS.flatMap((at)=>moved(name, text.game.talents[at], was[at], now[at]))
        ];
    }
    if (field === "talent") {
        return talent !== undefined && isTalent(talent) ? moved(name, text.game.talents[talent], before, after) : [];
    }
    const label = FIELDS[field];
    return label === undefined ? [] : moved(name, label, before, after);
}
export function changeLines(changes) {
    const currencies = new Map();
    const materials = [];
    const characters = [];
    const weapons = [];
    const artifacts = [];
    const weaponsGained = new Map();
    const weaponsUsed = new Map();
    let artifactsGained = 0;
    let artifactsUsed = 0;
    let achievements = 0;
    for (const change of changes){
        const { path, before, after } = change;
        const [section, key, field] = path;
        if (section === "gi_achievements" && key === undefined) {
            achievements += addedIds(before, after);
            continue;
        }
        if (key === undefined) continue;
        const whole = field === undefined;
        switch(section){
            case "materials":
                {
                    const delta = (numberOf(after) ?? 0) - (numberOf(before) ?? 0);
                    if (!whole || delta === 0) break;
                    const sign = delta > 0 ? "+" : "-";
                    const line = {
                        label: lookup("materials", key).name,
                        change: {
                            text: sign + formatNumber(Math.abs(delta)),
                            way: wayOf(delta)
                        }
                    };
                    if (CURRENCIES.includes(key)) currencies.set(key, line);
                    else materials.push(line);
                    break;
                }
            case "characters":
                characters.push(...characterLines(key, path, before, after));
                break;
            case "weapons":
                {
                    const gained = before === null ? keyOf(after) : undefined;
                    const used = after === null ? keyOf(before) : undefined;
                    const label = whole ? undefined : WEAPON_FIELDS[field];
                    if (whole && gained !== undefined) count(weaponsGained, gained);
                    else if (whole && used !== undefined) count(weaponsUsed, used);
                    else if (label !== undefined && change.key !== null) {
                        weapons.push(...moved(lookup("weapons", change.key).name, label, before, after));
                    }
                    break;
                }
            case "artifacts":
                if (whole && before === null && after !== null) artifactsGained++;
                else if (whole && after === null && before !== null) artifactsUsed++;
                else if (field === "level" && change.key !== null) {
                    const set = lookup("artifactSets", change.key).name;
                    artifacts.push(...moved(set, c.artifactLevel, before, after));
                }
                break;
        }
    }
    const named = (counts, line)=>[
            ...counts
        ].map(([key, n])=>plain(line(lookup("weapons", key).name, n)));
    const counted = (n, line)=>n > 0 ? [
            plain(line(n))
        ] : [];
    return [
        ...CURRENCIES.flatMap((key)=>currencies.get(key) ?? []),
        ...characters,
        ...named(weaponsGained, c.gained),
        ...named(weaponsUsed, c.used),
        ...weapons,
        ...counted(artifactsGained, c.artifactsGained),
        ...counted(artifactsUsed, c.artifactsUsed),
        ...artifacts,
        ...counted(achievements, c.achievements),
        ...materials
    ];
}
function withField(value, at, to) {
    const [field, ...rest] = at;
    if (field === undefined) return to;
    if (!isRecord(value)) return value;
    return {
        ...value,
        [field]: withField(value[field], rest, to)
    };
}
export function mergeChanges(batches) {
    const byPath = new Map();
    const fields = new Map();
    for (const batch of batches){
        for (const change of batch.changes){
            const key = JSON.stringify(change.path);
            const itemKey = JSON.stringify(change.path.slice(0, ITEM));
            const isField = change.path.length > ITEM;
            const item = byPath.get(itemKey);
            const first = byPath.get(key);
            if (isField && item && isRecord(item.after)) {
                const after = withField(item.after, change.path.slice(ITEM), change.after);
                byPath.set(itemKey, {
                    ...item,
                    after
                });
            } else if (first) {
                byPath.set(key, {
                    ...first,
                    after: change.after
                });
            } else if (isField) {
                byPath.set(key, change);
                fields.set(itemKey, [
                    ...fields.get(itemKey) ?? [],
                    key
                ]);
            } else {
                let before = change.before;
                for (const field of fields.get(key) ?? []){
                    const earlier = byPath.get(field);
                    if (earlier) before = withField(before, earlier.path.slice(ITEM), earlier.before);
                    byPath.delete(field);
                }
                fields.delete(key);
                byPath.set(key, {
                    ...change,
                    before
                });
            }
        }
    }
    return [
        ...byPath.values()
    ].filter((change)=>!same(change.before, change.after));
}
export function changeRows(batches) {
    const seconds = new Map();
    for (const batch of batches){
        const second = Math.floor(batch.at / SECOND);
        seconds.set(second, [
            ...seconds.get(second) ?? [],
            batch
        ]);
    }
    return [
        ...seconds
    ].map(([second, group])=>({
            second,
            time: formatTimeWithSeconds(second * SECOND),
            lines: changeLines(mergeChanges(group))
        })).filter((row)=>row.lines.length > 0).reverse();
}
