// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { text } from "../../i18n.js";
import { formatNumber } from "../../lib/format.js";
const shown = (n)=>n === undefined ? text.number.missing : formatNumber(n);
export function accountStats(account) {
    const { player } = account;
    const stars = account.tasks?.abyss?.stars;
    const birthday = player?.birthday;
    return {
        ar: shown(player?.ar),
        wl: shown(player?.wl),
        achievements: shown(account.achievements?.done.size),
        maxFriendship: shown(account.maxFriendship),
        abyss: stars === undefined ? text.number.missing : text.account.abyssStars(stars),
        birthday: birthday ? text.account.birthdayValue(birthday.month, birthday.day) : text.number.missing
    };
}
