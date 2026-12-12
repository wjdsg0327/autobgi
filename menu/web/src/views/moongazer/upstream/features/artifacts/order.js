// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { SLOTS } from "../../domain/good.js";
import { lookup } from "../../domain/names.js";
import { lang } from "../../i18n.js";
const byName = new Intl.Collator(lang).compare;
export function artifactRows(artifacts) {
    return artifacts.map((artifact, id)=>({
            id,
            artifact,
            setName: lookup("artifactSets", artifact.setKey).name,
            wielder: artifact.location ? lookup("characters", artifact.location).name : undefined
        })).sort((a, b)=>b.artifact.level - a.artifact.level || b.artifact.rarity - a.artifact.rarity || byName(a.setName, b.setName) || SLOTS.indexOf(a.artifact.slotKey) - SLOTS.indexOf(b.artifact.slotKey) || a.id - b.id);
}
export function artifactCounts(rows) {
    return {
        total: rows.length,
        maxed: rows.filter((row)=>row.artifact.level === 20).length,
        equipped: rows.filter((row)=>row.artifact.location !== "").length
    };
}
export function setOptions(rows) {
    const sets = new Map();
    for (const { artifact, setName } of rows){
        const set = sets.get(artifact.setKey);
        if (set) set.count++;
        else sets.set(artifact.setKey, {
            value: artifact.setKey,
            label: setName,
            count: 1
        });
    }
    return [
        ...sets.values()
    ].sort((a, b)=>byName(a.label, b.label));
}
export function visibleArtifacts(rows, { slot, set, onlyFree }) {
    return rows.filter(({ artifact })=>(slot === null || artifact.slotKey === slot) && (set === null || artifact.setKey === set) && (!onlyFree || artifact.location === ""));
}
