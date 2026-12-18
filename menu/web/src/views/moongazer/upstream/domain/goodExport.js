// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 按上游 good_file.rs 的 GOOD v3 白名单复制，防止 UID、昵称及未来私有扩展泄漏。
const CHARACTER = ['key', 'level', 'constellation', 'ascension', 'talent'];
const WEAPON = ['key', 'level', 'ascension', 'refinement', 'location', 'lock'];
const ARTIFACT = ['setKey', 'slotKey', 'level', 'rarity', 'mainStatKey', 'location', 'lock',
    'substats', 'totalRolls', 'astralMark', 'elixirCrafted', 'unactivatedSubstats'];
const pick = (item, fields)=>Object.fromEntries(fields.filter((key)=>Object.hasOwn(item ?? {}, key)).map((key)=>[key, item[key]]));

// 字符串原文与接口返回对象均可导出；缺少的列表保持缺少，不伪造空快照。
export function goodFile(exportData, source = 'Moongazer') {
    const raw = typeof exportData === 'string' ? JSON.parse(exportData) : exportData;
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw new Error('快照原文格式错误');
    const file = { format: 'GOOD', version: 3, source };
    const counts = { characters: 0, weapons: 0, artifacts: 0 };
    for (const [key, fields] of [['characters', CHARACTER], ['weapons', WEAPON], ['artifacts', ARTIFACT]]) {
        if (!Array.isArray(raw[key])) continue;
        file[key] = raw[key].map((item)=>{
            const result = pick(item, fields);
            if (key === 'characters' && Object.hasOwn(result, 'talent')) result.talent = pick(result.talent, ['auto', 'skill', 'burst']);
            if (key === 'artifacts') {
                if (!Object.hasOwn(result, 'elixirCrafted') && Object.hasOwn(item ?? {}, 'elixerCrafted')) result.elixirCrafted = item.elixerCrafted;
                for (const field of ['substats', 'unactivatedSubstats']) {
                    if (Array.isArray(result[field])) result[field] = result[field].map((stat)=>pick(stat, ['key', 'value', 'initialValue']));
                }
            }
            return result;
        });
        counts[key] = file[key].length;
    }
    // 材料只允许标准的数值映射，不把嵌套私有信息带出。
    if (raw.materials && typeof raw.materials === 'object' && !Array.isArray(raw.materials)) {
        file.materials = Object.fromEntries(Object.entries(raw.materials).filter(([, value])=>typeof value === 'number' && Number.isFinite(value)));
    }
    return { json: JSON.stringify(file), ...counts };
}
