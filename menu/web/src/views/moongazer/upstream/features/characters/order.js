// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { characterData } from "../../domain/names.js";
import { lang } from "../../i18n.js";
export function visibleCharacters(characters, options) {
    const query = options.query.trim().toLowerCase();
    const rows = characters.map((character)=>({
            character,
            data: characterData(character.key)
        })).filter(({ data })=>options.element === null || data.element === options.element)
        // 未传星级的既有调用仍展示全部角色，星级可与元素和名称同时使用。
        .filter(({ data })=>options.rarity == null || data.rarity === options.rarity)
        .filter(({ data })=>query === "" || data.name.toLowerCase().includes(query));
    const rarity = (row)=>row.data.rarity ?? 0;
    const by = {
        level: (a, b)=>b.character.level - a.character.level || rarity(b) - rarity(a),
        rarity: (a, b)=>rarity(b) - rarity(a) || b.character.level - a.character.level,
        constellation: (a, b)=>b.character.constellation - a.character.constellation || rarity(b) - rarity(a),
        // 未评分角色排在末尾，零分仍作为有效分数参与排序。
        mark: (a, b)=>(options.marks?.get(b.character.key)?.total ?? -1) - (options.marks?.get(a.character.key)?.total ?? -1)
    };
    return rows.sort((a, b)=>(by[options.sort] ?? by.level)(a, b) || a.data.name.localeCompare(b.data.name, lang)).map((row)=>row.character);
}
