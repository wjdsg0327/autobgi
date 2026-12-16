// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 旅行者跨元素保留的任务永久加成，不计仅在战斗中生效的被动。
const QUEST_GAINS = [
    // 第三章第一幕「近在咫尺的目标」：知识罐装。
    { quest: 3006, base: { atk: 3 } },
    // 丝柯克传说任务「特别训练」：三项训练的永久奖励。
    { quest: 15035, base: { atk: 7, hp: 50 }, eleMas: 15 },
];

// 暴露任务编号，方便任务状态提示复用。
export const GAIN_QUESTS = QUEST_GAINS.map(gain => gain.quest);

/** 从账户已完成任务集合提取加成；未读取任务时各项加成为零。 */
export function travelerGains({ collections }) {
    const done = QUEST_GAINS.filter(({ quest }) => collections?.quests?.has(quest));
    const base = key => done.reduce((sum, gain) => sum + (gain.base[key] ?? 0), 0);
    return {
        base: { hp: base("hp"), atk: base("atk") },
        stats: { eleMas: done.reduce((sum, gain) => sum + (gain.eleMas ?? 0), 0) },
    };
}
