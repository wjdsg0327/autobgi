// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { wielderKey } from "../../domain/builds.js";
import { SLOTS } from "../../domain/good.js";
import { lookup } from "../../domain/names.js";
import { text } from "../../i18n.js";
import { movedTo } from "../../lib/format.js";
const t = text.characterDetail;
const TALENTS = [
    "auto",
    "skill",
    "burst"
];
const plain = (label)=>({
        label,
        change: null
    });
export function characterChanges(current, previous, key) {
    const now = current.characters.find((c)=>c.key === key);
    if (!now) return [];
    const at = wielderKey(key);
    const before = previous.characters.find((c)=>c.key === key) ?? previous.characters.find((c)=>wielderKey(c.key) === at);
    if (!before) return [
        plain(t.joinedNow)
    ];
    const lines = [];
    const compare = (label, from, to)=>{
        if (from !== to) lines.push({
            label: t.changedFrom(label, from),
            change: movedTo(from, to)
        });
    };
    compare(t.level, before.level, now.level);
    compare(t.ascension, before.ascension, now.ascension);
    if (before.key === key) {
        compare(t.constellation, before.constellation, now.constellation);
        for (const talent of TALENTS){
            compare(text.game.talents[talent], before.talent[talent], now.talent[talent]);
        }
    }
    const was = previous.characterInfo.get(key)?.friendship;
    const is = current.characterInfo.get(key)?.friendship;
    if (was !== undefined && is !== undefined) compare(t.friendship, was, is);
    const weaponBefore = weaponOf(previous, key);
    const weaponNow = weaponOf(current, key);
    if (weaponBefore && weaponNow && weaponBefore.key === weaponNow.key) {
        compare(t.weaponLevel, weaponBefore.level, weaponNow.level);
        compare(t.refinement, weaponBefore.refinement, weaponNow.refinement);
    } else if (weaponNow) {
        const name = lookup("weapons", weaponNow.key).name;
        lines.push(plain(weaponBefore ? t.weaponSwapped(name) : t.equipped(name)));
    } else if (weaponBefore) {
        lines.push(plain(t.weaponRemoved));
    }
    for (const slot of SLOTS){
        const line = artifactChange(slot, artifactOf(previous, key, slot), artifactOf(current, key, slot));
        if (line) lines.push(plain(line));
    }
    return lines;
}
function weaponOf(account, key) {
    const at = wielderKey(key);
    return account.weapons.reduce((best, weapon)=>weapon.location === at && (!best || weapon.level > best.level) ? weapon : best, undefined);
}
function artifactOf(account, key, slot) {
    const at = wielderKey(key);
    return account.artifacts.find((a)=>a.location === at && a.slotKey === slot);
}
function sameStats(a, b) {
    return a.length === b.length && a.every((s, i)=>s.key === b[i]?.key && s.value === b[i]?.value);
}
function artifactChange(slot, before, now) {
    const name = text.game.slots[slot];
    if (!before) return now && t.equipped(name);
    if (!now) return t.unequipped(name);
    const kept = before.setKey === now.setKey && before.mainStatKey === now.mainStatKey && before.rarity === now.rarity;
    if (kept && now.level > before.level) return t.upgraded(name, now.level);
    const same = kept && now.level === before.level && sameStats(before.substats, now.substats) && sameStats(before.unactivatedSubstats, now.unactivatedSubstats);
    return same ? undefined : t.replaced(name);
}
