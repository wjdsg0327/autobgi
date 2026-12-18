// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
export const reminders = {
    titles: {
        daily: "日常提醒",
        challenges: "挑战提醒",
        todo: "待办提醒"
    },
    hint: "按此账号最新的快照推算。到达提醒时间后记入消息中心，望月在后台运行时另发系统通知。",
    noUid: "此快照不含 UID，无法设置提醒。",
    loading: "读取中…",
    loadFailed: (error)=>`提醒设置读取失败：${error}`,
    saveFailed: (error)=>`提醒设置保存失败：${error}`,
    events: "活动",
    custom: "自定义任务",
    reach: "达到",
    reachAfter: "时",
    ready: {
        transformer: "冷却完毕时"
    },
    expeditionModes: {
        all: "全部完成时",
        each: "每个完成时"
    },
    expeditionModesLabel: "探索派遣：何时提醒",
    before: {
        commissions: "刷新前",
        bosses: "刷新前",
        welkin: "到期前",
        abyss: "结束前",
        theater: "结束前",
        stygian: "结束前",
        battlePass: "刷新前",
        reputation: "刷新前",
        shop: "刷新前",
        events: "结束前",
        custom: "到期前"
    },
    after: {
        commissions: "",
        bosses: "",
        welkin: "",
        abyss: "",
        theater: "",
        stygian: "",
        battlePass: "",
        reputation: "",
        shop: "",
        events: "",
        custom: ""
    },
    conditions: {
        resin: "",
        expeditions: "",
        transformer: "",
        welkin: "",
        realm: "超过上限时按存满计算",
        commissions: "未完成或奖励未领取时提醒",
        bosses: "仍有剩余次数时提醒",
        abyss: "未满星时提醒",
        theater: "未满星时提醒",
        // 两期空档没有结束提醒，旧快照不会被视为本期未挑战。
        stygian: "本期已开放且未以难度 5 及以上全部通过时提醒",
        battlePass: "未完成时提醒",
        reputation: "未完成时提醒",
        shop: "未完成时提醒",
        events: "未完成时提醒，“显示的任务”中关闭的活动除外",
        custom: "未完成时提醒，仅限按开始日计算的任务"
    },
    units: {
        hours: "小时",
        days: "天"
    },
    amountLabel: (name)=>`${name}：提醒的数量`,
    leadLabel: (name)=>`${name}：提前多久提醒`,
    unitLabel: (name)=>`${name}：时间单位`,
    messages: {
        resinReached: (n)=>`原粹树脂已达到 ${n}`,
        resinReachedBody: (full)=>`约 ${full}后回满。`,
        resinFull: "原粹树脂已回满",
        resinFullBody: (cap)=>`${cap}/${cap}，已达上限，不再恢复。`,
        realmReached: (n)=>`洞天宝钱已达到 ${n}`,
        realmFull: "洞天宝钱已存满",
        realmBody: (value, limit)=>`约 ${value}/${limit}，按洞天仙力估算。`,
        commissionsLeft: "每日委托尚未完成",
        commissionsUnclaimed: "每日委托奖励尚未领取",
        commissionsBody: (finished, total, reset)=>`${finished}/${total} 已完成，${reset} 刷新。`,
        bossesLeft: (n)=>`周本减半剩余 ${n} 次`,
        bossesBody: (reset)=>`${reset} 刷新。`,
        expeditionsDone: "探索派遣已全部完成",
        expeditionsDoneBody: (n)=>`${n} 个派遣可领取奖励。`,
        expeditionDone: "探索派遣已完成",
        expeditionDoneBody: (names)=>`${names}的派遣可领取奖励。`,
        nameSeparator: "、",
        transformerReady: "参量质变仪冷却完毕",
        transformerReadyBody: "现在可以再次使用。",
        welkinEnding: "空月祝福即将到期",
        welkinEndingBody: (days, date)=>`剩余 ${days} 天，${date} 到期。`,
        abyssEnding: "深境螺旋即将重置",
        theaterEnding: "幻想真境剧诗即将重置",
        stygianEnding: "幽境危战即将结束",
        notStartedBody: (at)=>`本期尚未挑战，${at} 重置。`,
        starsBody: (stars, max, at)=>`本期 ${stars}/${max} 星，${at} 重置。`,
        notReadBody: (at)=>`尚未读取到本期记录，${at} 重置。`,
        stygianBody: (at)=>`尚未完成，${at} 结束。`,
        standingEnding: (name)=>`${name}即将刷新`,
        standingBody: (at)=>`尚未完成，${at} 刷新。`,
        eventEnding: (name)=>`「${name}」即将结束`,
        eventBody: (at)=>`尚未完成，${at} 结束。`,
        customEnding: (name)=>`「${name}」即将到期`,
        customBody: (at)=>`尚未完成，${at} 到期。`
    }
};
