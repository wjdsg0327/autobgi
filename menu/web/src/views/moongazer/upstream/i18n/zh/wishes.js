// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
const n = (value)=>value.toLocaleString("en-US");
const pct = (share)=>`${(share * 100).toFixed(2)}%`;
export const wishes = {
    nav: "祈愿",
    list: (items)=>items.join("、"),
    subtitle: (name, count, from, to)=>`${name} · ${n(count)} 条 · ${from} 至 ${to}`,
    views: {
        records: "祈愿记录",
        summary: "祈愿总结",
        banners: "往期卡池",
        history: "卡池历史",
        predict: "祈愿预测"
    },
    // 总结按图鉴类别及星级展示账号实际抽到的物品。
    summary: {
        subtitle: "祈愿记录中的角色与武器及获取次数",
        kinds: { characters: "角色", weapons: "武器" },
        group: (count, total)=>`${n(count)} 种 · 共 ${n(total)} 件`,
        total: (count)=>`共抽到 ${n(count)} 次`,
        empty: "祈愿记录中暂无此类物品。"
    },
    viewLabel: "祈愿",
    noAccount: "请先导入或同步账号数据。祈愿记录按账号保存，望月需要先识别此账号。",
    noUid: "此快照中没有 UID，无法保存祈愿记录。",
    loadFailed: "读取祈愿记录失败",
    pools: {
        character: "角色活动",
        weapon: "武器活动",
        chronicled: "集录",
        standard: "常驻",
        novice: "新手"
    },
    // 千星奇域的保底按游戏中的颂愿说明展示。
    ugcPools: { standard: "常驻颂愿", event: "活动颂愿" },
    ugc: {
        heading: "千星奇域"
    },
    importButton: "导入",
    importFile: "导入 UIGF 文件",
    exportButton: "导出",
    exportFile: "导出 UIGF 文件…",
    exportLine: (name, count)=>`${name} · 全部卡池 · ${n(count)} 条`,
    aboutUigf: "关于 UIGF 格式",
    exportName: (name, date)=>`UIGF_${name}_${date}.json`,
    itemTypes: {
        characters: "角色",
        weapons: "武器"
    },
    uigfLang: "zh-cn",
    autoRead: {
        on: "自动读取",
        off: "自动读取未开启",
        hint: "自动同步运行时，在游戏中打开「祈愿 → 历史记录」即可读取新记录",
        last: (when)=>`上次读取 ${when}`,
        settings: "设置 ›",
        reading: "正在读取祈愿记录",
        waiting: "等待",
        pending: "读取中…",
        bannerAdded: (count)=>`新增 ${n(count)} 条`
    },
    notice: {
        close: "关闭提示",
        readDone: (added, parts)=>added > 0 ? `读取完成：新增 ${n(added)} 条（${parts}）` : "读取完成，暂无新记录",
        readSaved: (added, parts)=>`已保存新增 ${n(added)} 条（${parts}）`,
        readPart: (pool, count)=>`${pool} ${n(count)}`,
        readErrors: {
            expired: "祈愿历史的临时密钥已失效，请在游戏中重新打开历史记录",
            busy: "官方接口繁忙，请稍后在游戏中重新打开历史记录",
            failed: "读取失败，请稍后在游戏中重新打开历史记录",
            otherAccount: "读取到的记录不属于当前登录的账号，已停止读取",
            stopped: "读取已中断"
        },
        imported: (added, known)=>`已导入：新增 ${n(added)} 条，已有 ${n(known)} 条`,
        importedOther: (uid, added)=>`UID ${uid}：新增 ${n(added)} 条`,
        unknownItems: (count)=>`${n(count)} 条记录的物品暂无数据，按原名显示`,
        skipped: (count)=>`已跳过 ${n(count)} 条其他卡池（如千星奇域）或无法读取的记录`,
        gap: "导入的记录与已有记录没有重叠，中间可能缺少一段",
        notUigf: "此文件不是 UIGF 文件",
        oldVersion: (version)=>`暂不支持 UIGF ${version}，仅支持 v2 至 v4`,
        noGenshin: "文件中没有原神的祈愿记录",
        noMatch: "文件中的账号在望月中均不存在，未导入",
        importFailed: "导入失败",
        misfiled: (count)=>`其中 ${n(count)} 条记录应属于「角色活动祈愿-2」，文件中记为「角色活动祈愿」`,
        fix: "修复",
        refiled: (count)=>`已将 ${n(count)} 条记录改回「角色活动祈愿-2」`,
        refileFailed: "修复失败",
        exported: (count, file)=>`已导出 ${n(count)} 条（UIGF v4）：${file}`,
        exportFailed: "导出失败",
        reveal: "打开所在文件夹"
    },
    importDialog: {
        title: "选择要导入的账号",
        line: (uid, count)=>`UID ${uid} · ${n(count)} 条`,
        unknown: "望月中没有此账号，将跳过",
        confirm: "导入",
        cancel: "取消"
    },
    display: {
        button: "卡池显示设置",
        title: "卡池显示",
        hideEmpty: "隐藏没有记录的卡池",
        hideEmptyNote: (names)=>names ? `当前没有记录的：${names}` : "所有卡池均有记录",
        hideNovice: "隐藏新手祈愿",
        hideNoviceNote: "新手祈愿 20 抽抽完后不会再变化",
        note: "显示设置保存在当前浏览器。",
        hidden: (count, names)=>`已隐藏 ${count} 个卡池：${names} · 显示设置 ›`,
        emptyMark: "（暂无记录）"
    },
    row: {
        pulls: "抽",
        pity: "已垫",
        made: "已抽",
        guaranteed: "大保底",
        guaranteedTip: "下一个五星必定是 UP",
        guaranteedWeaponTip: "下一个五星必定是 UP 武器",
        small: "小保底",
        smallTip: "下一个五星有 50% 的概率为 UP",
        smallWeaponTip: "下一个五星有 75% 的概率为 UP 武器",
        radiance: (count)=>`捕获明光 ${count} / 3`,
        radianceTip: "按记录推算，5.0 起为 1。小保底歪了加 1、没歪减 1，计数达到 3 后下次小保底必定触发，触发后回到 1。",
        fate: (points)=>`定轨 ${points} / 1`,
        fateRead: (when)=>`按 ${when} 打开祈愿界面时读取到的`,
        fateGuess: "未读取到定轨，按记录推算",
        noFive: "暂未出过五星",
        noviceDone: "已抽完",
        five: "五星",
        four: "四星",
        average: "平均",
        averageUp: (value)=>`UP ${value}`,
        rate: pct,
        rarityLabel: (pool)=>`${pool}星级`,
        strip: (pool)=>`${pool}出货，新的在左`,
        all: "全部记录 ›",
        range: (from, to)=>from === to ? from : `${from} — ${to}`,
        empty: "暂无记录",
        none5: "暂无五星",
        none4: "暂无四星",
        current: "已垫",
        currentTip: (count)=>`当前已垫 ${count} 抽`
    },
    // 牌组导航、各显示方式及每一抽的提示文案。
    deck: {
        label: "卡池",
        carousel: "轮播",
        genshin: "原神",
        prev: "上一个卡池",
        next: "下一个卡池",
        count: (from, to, total)=>from === to ? `${from} / ${total}` : `${from}–${to} / ${total}`
    },
    card: {
        rank: (rank)=>["未知星级", "一星", "二星", "三星", "四星", "五星"][rank] ?? "未知星级",
        since: (rank)=>`距上个${rank}`,
        afterLast: (rank)=>`上次${rank}之后`,
        views: { list: "列表", grid: "格子", bar: "条形" },
        viewLabel: (pool)=>`${pool}的显示方式`,
        stats: "统计",
        ratio: "比例",
        statLabel: (pool)=>`${pool}的统计`,
        average: (rank)=>`${rank}平均`,
        averageUp: "UP 平均",
        worst: "最非",
        best: "最欧",
        none: (rank)=>`暂无${rank}记录`,
        listLabel: (pool, rank)=>`${pool}的${rank}，从新到旧`,
        full: "完整记录"
    },
    archive: {
        sequence: "抽卡序列",
        intervals: "同星级出货间隔",
        currentInterval: "本轮已抽",
        barScale: (max)=>`刻度 0–${n(max)} 抽`,
        barVersion: (version)=>`${version} 版本`,
        unknownVersion: "版本未知",
        newestFirst: "出货记录，最新在上",
        intervalEdge: "≥ 表示从记录起点数起，实际抽数可能更多。",
        archiveEdge: "记录起点",
        inProgress: "当前进度",
        keys: "用左右方向键、Home 或 End 查看每一抽，Esc 关闭详情。",
        position: (index)=>`第 ${index} 抽`,
        unknown: "未知",
        nextFive: "下个五星 UP 率",
        counter: "明光计数",
        guarantee: "大保底",
        guaranteeYes: "是",
        guaranteeNo: "否",
        pending: "待确认",
        estimateNote: "根据当前已有数据计算，可能存在误差。"
    },
    tags: {
        won: "小保底",
        guaranteed: "大保底",
        lost: "歪",
        radiance: "捕获明光"
    },
    share: {
        button: "分享",
        title: "分享祈愿记录",
        preview: "祈愿记录分享图预览",
        pools: "卡池与视图",
        nickname: "显示昵称",
        uid: "显示 UID",
        logo: "显示望月标志",
        recent: (count)=>`仅显示最近 ${count} 个五星`,
        light: "浅色",
        dark: "深色",
        save: "保存图片",
        cancel: "取消",
        loading: "正在生成预览…",
        none: "请至少选择一个卡池",
        fileName: (date)=>`祈愿记录_${date}.png`,
        staleTitle: (count, days)=>`有 ${n(count)} 条实时记录已等待 ${n(days)} 天`,
        staleDetail: "请开启自动读取，并在游戏中打开祈愿历史记录以同步正式记录。",
        staleLastCall: "部分实时记录即将超过游戏可读取期限，请尽快打开游戏祈愿历史记录。"
    },
    tagNotes: {
        won: "小保底未歪",
        guaranteed: "歪了之后必出的 UP",
        lost: "出了常驻",
        radiance: "计数为 3 时必中（推算）"
    },
    legendNumber: "数字 = 第几抽出",
    luck: {
        good: "≤ 60",
        fair: "61–75",
        bad: "> 75"
    },
    full: {
        title: "完整记录",
        sub: (name, scope, count)=>`${name} · ${scope} · 共 ${n(count)} 条`,
        allPools: "全部",
        allScope: "全部卡池",
        star: (rank)=>["", "一星", "二星", "三星", "四星", "五星"][rank] ?? "未知星级",
        // 完整记录也包含千星奇域的颂愿物品。
        search: "搜索物品名称",
        columns: {
            time: "时间",
            item: "物品",
            pity: "第几抽",
            banner: "卡池"
        },
        foot: (count)=>`共 ${n(count)} 条 · 每页 50 条`,
        none: "没有符合条件的记录",
        close: "关闭"
    },
    empty: {
        autoTitle: "自动读取（推荐）",
        steps: [
            "开启下方的“自动读取祈愿记录”",
            "开启望月的自动同步并进入游戏",
            "在游戏中打开「祈愿 → 历史记录」"
        ],
        autoNote: "读取时用游戏发来的临时密钥联网访问官方的祈愿记录接口。密钥只保存在内存中，不写入文件和日志，约一天后失效。",
        importTitle: "导入文件",
        importBody: "支持 UIGF v2 至 v4 的文件，例如 Teyvat.me Capture 的“保存记录…”导出的文件。可以补上游戏中已查不到的早期记录。",
        footnote: "游戏只能查到最近约 6 个月的记录；读取或导入后，望月会一直保留。"
    },
    autoReadSwitch: "自动读取祈愿记录",
    calc: {
        title: "祈愿预测",
        sub: (when)=>`按 ${when} 的背包 · 三个活动卡池共用`,
        noBag: "暂无背包数据，资源按 0 计算",
        total: "活动祈愿共可抽",
        unit: "抽",
        parts: {
            have: "现有",
            refund: "返还",
            extra: "再加"
        },
        acquaint: (count)=>`常驻另有相遇之缘 ${n(count)} 抽`,
        pulls: (count)=>`${n(count)} 抽`,
        stardust: (count)=>`本月可换 ${n(count)} 抽`,
        stardustGuess: "未读取到本月已兑换的次数，按 0 次计算",
        counted: (count)=>`已算上 +${n(count)}`,
        count: "算上",
        genesisLabel: "把创世结晶算进去",
        refund: "抽卡返还",
        refundNote: (starglitter, maxed, total)=>`抽出来的星辉也换成纠缠之缘：平均每抽返还 ${starglitter} 个（四星角色 ${maxed} / ${total} 已满命）`,
        refundLabel: "把抽卡返还的星辉算进去",
        extra: "再加几抽",
        extraHint: "例如到卡池结束前还能获得的",
        extraDec: "减 10 抽",
        extraInc: "加 10 抽",
        pityTitle: "保底状态",
        pityHint: "按记录自动带入，可以修改",
        pityReset: "恢复按记录",
        fields: {
            pity: "已垫",
            guarantee: "保底",
            radiance: "捕获明光",
            fate: "定轨"
        },
        guaranteed: "大保底",
        small: "小保底",
        modes: {
            simple: "简易",
            multi: "多目标"
        },
        modeLabel: "计算方式",
        strategy: "策略",
        strategyLabel: (key)=>key === "weapon" ? "先抽专武" : `优先 ${key} 命`,
        strategyNote: (key)=>key === "weapon" ? "先把专武抽到精 1，再抽角色" : `先把角色抽到 ${key} 命，再抽专武到精 1，之后先抽满命座`,
        target: "目标",
        chance: (budget)=>`用 ${n(budget)} 抽抽到的概率`,
        mean: "平均要几抽",
        cons: (count)=>`${count} 命`,
        refine: (count)=>`精 ${count}`,
        multiHint: "从上往下按顺序抽，拖动左侧手柄调整顺序；每行是抽到这一项为止的概率和累计抽数",
        addCharacter: "＋ 角色",
        addWeapon: "＋ 武器",
        pickCharacter: "添加角色",
        addCustom: "自定义角色",
        customName: "新角色",
        customNameLabel: "角色名",
        pickWeapon: "添加武器",
        pickSearch: "搜索",
        close: "关闭",
        remove: (name)=>`移除${name}`,
        drag: (name)=>`拖动调整${name}的顺序`,
        character: "角色",
        weapon: "武器",
        have: (label)=>`现在 ${label}`,
        notOwned: "未拥有",
        cumulative: (count)=>`累计平均 ${n(count)} 抽`,
        noTargets: "暂无目标，请在下方添加",
        stepLabel: (label)=>`目标 ${label}`,
        model: "按公开的概率模型估计：角色 74 抽、武器 63 抽起出金概率逐抽上升，90 / 80 抽必出。角色小保底 50%，捕获明光按计数器模型（歪了加 1、没歪减 1，到 3 时下次必中），武器按定轨。抽卡返还的星辉按平均值折成抽数。",
        percent: (share)=>share >= 0.9995 ? "100%" : share < 0.001 ? "< 0.1%" : `${(share * 100).toFixed(1)}%`
    },
    banners: {
        subtitle: "各期卡池的 UP 内容及当期祈愿结果",
        filters: {
            all: "全部",
            character: "角色活动",
            weapon: "武器活动",
            chronicled: "集录"
        },
        filterLabel: "卡池类型",
        onlyPulled: "仅显示抽过的",
        sum: (pulls, fives, ups)=>`抽了 ${n(pulls)} · 五星 ${fives} · UP ${ups}`,
        phase: (second, from, to)=>`${second ? "下半" : "上半"} · ${from} — ${to}`,
        result: {
            got: "已出 UP",
            missed: "未出 UP",
            none: "未抽"
        },
        pulls: (count)=>`${n(count)}`,
        fours: (count)=>`四星 ${count}`,
        // 四星聚合提示同时说明数量和当期 UP 身份。
        four: (name, count, up)=>`${name} × ${n(count)}${up ? "（当期 UP）" : ""}`,
        featured: (fives, fours)=>`UP 五星 ${fives} · UP 四星 ${fours}`,
        carried: (count)=>`已垫 ${count} 带到下期`,
        noFive: "未出五星",
        notPulled: "本期未抽",
        up5: (name)=>`${name}（UP 五星）`,
        up4: (name)=>`${name}（UP 四星）`,
        more: (from, to)=>`显示更早的版本（${from} … ${to}）`,
        empty: "所选范围内没有抽过的卡池",
        version: (version)=>`${version} 版本`
    },
    history: {
        subtitle: "各角色与武器的历次 UP 版本及未复刻时长",
        kinds: {
            characters: "角色",
            weapons: "武器"
        },
        kindLabel: "类别",
        stars: {
            5: "五星",
            4: "四星"
        },
        starLabel: "星级",
        sortLabel: "排序",
        sorts: {
            gap: "最久未 UP",
            recent: "最近 UP",
            count: "UP 次数"
        },
        head: (kind, count)=>`${kind} · ${count}`,
        count: "次数",
        gap: "已隔",
        standard: "已进常驻",
        current: "当期",
        versions: (count)=>`${count} 个版本`,
        currentVersion: (version)=>`${version}（当前版本）`,
        // 集录与活动池分别保留提示，以便识别同版本不同来源的复刻。
        cell: (version, first, second, unknown, firstChronicled, secondChronicled)=>[
                version,
                ...first ? [
                    "上半 UP"
                ] : [],
                ...second ? [
                    "下半 UP"
                ] : [],
                ...firstChronicled ? [
                    "上半集录祈愿"
                ] : [],
                ...secondChronicled ? [
                    "下半集录祈愿"
                ] : [],
                ...unknown ? [
                    "下半尚未公布"
                ] : []
            ].join(" · "),
        owned: "账号中已有",
        caption: (star, kind)=>`${star}${kind}的 UP 历史，新版本在左`,
        legend: {
            first: "上半 UP",
            second: "下半 UP",
            chronicled: "集录祈愿",
            unknown: "尚未公布",
            owned: "账号中已有（命座）",
            note: "“已隔”= 距上次 UP 隔了几个版本，集录祈愿也算；已进常驻的排在最后"
        },
        table: "卡池历史表"
    },
    settings: {
        title: "祈愿",
        autoRead: "自动读取祈愿记录",
        autoReadHint: "自动同步运行时，在游戏中打开祈愿历史记录后，用游戏发来的临时密钥联网读取官方接口。密钥只保存在内存中，不写入文件和日志。",
        hideEmptyHint: "没有记录的卡池不在祈愿页显示",
        hideNoviceHint: "新手祈愿不在祈愿页显示",
        saveFailed: "保存失败"
    }
};
