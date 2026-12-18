// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { achievementPage, anecdotePage, arcanaPage, collection, cookingPage, furnishingPage, questPage, spincrystalPage } from "./collection.js";
// 家具图鉴由并行任务补齐，命名空间读取兼容暂未导出的阶段。
import * as collectionI18n from "./collection.js";
import { faq } from "./faq.js";
import { planner } from "./planner.js";
import { reminders } from "./reminders.js";
import { resinPlan, tasks, upgrade } from "./tasks.js";
import { welcome } from "./welcome.js";
import { wishes } from "./wishes.js";
const stats = {
    hp: "生命值",
    hp_: "生命值",
    atk: "攻击力",
    atk_: "攻击力",
    def: "防御力",
    def_: "防御力",
    eleMas: "元素精通",
    enerRech_: "元素充能效率",
    critRate_: "暴击率",
    critDMG_: "暴击伤害",
    heal_: "治疗加成",
    physical_dmg_: "物理伤害加成",
    pyro_dmg_: "火元素伤害加成",
    hydro_dmg_: "水元素伤害加成",
    anemo_dmg_: "风元素伤害加成",
    electro_dmg_: "雷元素伤害加成",
    dendro_dmg_: "草元素伤害加成",
    cryo_dmg_: "冰元素伤害加成",
    geo_dmg_: "岩元素伤害加成"
};
const importHint = "在“总览”点击“导入文件”，选择 Leyline 文件（可多选）";
const licenseGroups = {
    crates: "Rust 库",
    components: "其他组件",
    adapted: "改编的上游代码",
    frontend: "前端包",
    fonts: "字体",
    data: "数据和密钥"
};
export const zh = {
    appName: "望月",
    appNameLatin: "Moongazer",
    devBuild: "开发版",
    testBuild: "测试版",
    nav: {
        label: "主菜单",
        home: "首页",
        accountGroup: "账号数据",
        overview: "总览",
        characters: "角色",
        weapons: "武器",
        artifacts: "圣遗物",
        materials: "背包",
        collection: "收集",
        growGroup: "养成",
        planner: "规划",
        settings: "设置",
        about: "关于"
    },
    theme: {
        light: "明亮模式",
        dark: "暗黑模式",
        system: "跟随系统"
    },
    home: {
        title: "欢迎使用望月",
        startSync: "开始同步",
        syncStage: (stage)=>`自动同步 · ${stage}`,
        firstSnapshot: "进入提瓦特后将自动保存第一份快照",
        openSync: "查看自动同步",
        or: "或",
        importFile: "导入 Leyline 文件",
        latest: "最新快照",
        openOverview: "查看总览",
        date: (month, day, weekday)=>`今天 · ${month} 月 ${day} 日 周${planner.weekdays[weekday] ?? ""}`,
        dailyReset: "每日刷新还有",
        weeklyReset: "每周刷新还有",
        versionUpdate: "版本更新还有",
        versionTip: (when)=>`预计 ${when} 开始维护（按每 42 天一个版本推算）`,
        tasksLeft: (n)=>`待办剩余 ${n} 项`,
        tasksDone: "待办均已完成",
        calendar: {
            title: "活动日历",
            version: (from, to)=>`当前版本 ${from} 至 ${to}（预计）`,
            estimate: "按每 42 天一个版本推算，以游戏公告为准",
            starts: (date)=>`${date} 开始`,
            burst: "紊乱爆发期"
        },
        usage: {
            title: "游戏时长",
            note: "按自动同步记录的每次登录计算：从登录到最后一次读取到变化。未开启自动同步的时段不计入，实际时长可能更长。",
            none: "开启自动同步后，将按每次登录记录游戏时长。",
            spans: {
                today: "今日",
                week: "本周",
                month: "本月",
                total: "累计"
            },
            logins: (n, since)=>`自 ${since} 起共登录 ${n} 次`
        }
    },
    overview: {
        title: "账号总览",
        source: (label, count)=>`来源：${label} · 已存 ${count} 份快照`,
        imported: "文件导入",
        importFile: "导入文件",
        // 浏览器端 GOOD 导出只包含标准字段，不携带账号私有信息。
        fileMenu: "文件操作",
        exportGood: "导出 GOOD 文件",
        exportHint: "导出当前快照，可导入 Genshin Optimizer 等工具",
        exportNoSnapshot: "暂无快照，无法导出 GOOD 文件",
        exportSummaryOnly: "此快照仅保留摘要，无法导出 GOOD 文件",
        exporting: "正在导出…",
        exportFailed: "导出 GOOD 文件失败",
        exportSuccess: (characters, weapons, artifacts)=>`已导出 ${characters} 个角色、${weapons} 把武器、${artifacts} 件圣遗物`,
        importing: (done, total)=>`正在导入 ${done}/${total}…`,
        emptyTitle: "暂无快照",
        emptyBody: (syncOn)=>syncOn ? `自动同步已开启，进入提瓦特后将自动保存第一份快照。也可${importHint}。` : `在首页点击“开始同步”，登录游戏时将自动读取账号数据并保存快照；也可${importHint}。`,
        loadFailed: "读取快照失败",
        recent: "最近快照",
        latestOnly: "待办和体力规划仅在查看最新快照时显示。",
        showLatest: "查看最新快照",
        showAll: "全部",
        showLess: "收起",
        unchanged: "总数未变",
        first: "第一份快照",
        autoSync: "自动同步",
        live: "进行中",
        span: (from, to)=>`${from}–${to}`,
        timelineLoading: "正在读取此次登录的变化…",
        timelineFailed: "读取变化失败",
        timelineEmpty: "此次登录未记录到变化",
        timelineUnnamed: "此次登录仅有未逐条列出的变化，如更换装备、锁定、调整队伍",
        change: {
            mora: "摩拉",
            primogems: "原石",
            characters: "角色",
            weapons: "武器",
            artifacts: "圣遗物"
        }
    },
    views: {
        label: "显示方式",
        cards: "卡片",
        list: "列表",
        table: "表格"
    },
    pager: {
        label: "分页",
        previous: "上一页",
        next: "下一页",
        page: (n)=>`第 ${n} 页`,
        position: (page, pages)=>`第 ${page} / ${pages} 页`
    },
    setEffects: {
        title: "套装效果",
        equipped: (n)=>`已装备 ${n} 件`,
        pieces: (n)=>`${n}件套`
    },
    names: {
        traveler: "旅行者",
        unknown: (key)=>`数据未更新（${key}）`
    },
    snapshot: {
        label: "快照",
        pick: "选择快照",
        summaryOnly: "此快照仅保留摘要（时间、数量、摩拉和原石），无法查看明细。",
        loadFailed: "读取快照明细失败",
        notRead: "未读取到",
        live: "实时",
        lastSync: (at)=>`最后同步 ${at}`
    },
    account: {
        label: "账号信息",
        uid: "UID",
        showUid: "显示 UID",
        hideUid: "隐藏 UID",
        ar: "冒险等阶",
        wl: "世界等级",
        achievements: "成就总数",
        maxFriendship: "好感满级的角色",
        abyss: "深境螺旋",
        abyssStars: (stars)=>`${stars}★`,
        birthday: "生日",
        birthdayValue: (month, day)=>`${month}月${day}日`
    },
    accounts: {
        title: "账号",
        pick: "选择账号",
        panel: "账号和自动同步",
        syncing: "同步中",
        unnamed: (n)=>`账号 ${n}`,
        uid: (uid)=>`UID ${uid}`,
        meta: (uid, at)=>`UID ${uid} · ${at}`,
        follows: "游戏登录时自动切换账号",
        none: "无账号",
        noneHint: (syncOn)=>syncOn ? "等待首次同步" : "请先导入或同步",
        deleteLabel: (name)=>`删除账号「${name}」`,
        deleteSyncing: "正在同步此账号，停止同步后才能删除",
        deleteTitle: "删除此账号？",
        deleteBody: (name, uid, snapshots)=>`将删除「${name}」（UID ${uid}）的全部 ${snapshots.toLocaleString("en-US")} 份快照、同步时间线（含引起变化的游戏消息）、祈愿记录，以及此账号的规划、待办和提醒设置。删除后无法恢复。`,
        deleteFailed: "删除失败"
    },
    tiles: {
        label: "数量",
        mora: "摩拉",
        primogems: "原石",
        characters: "角色",
        weapons: "武器",
        artifacts: "圣遗物",
        lowArtifacts: "4★ / 3★ 圣遗物",
        pair: (a, b)=>`${a} / ${b}`,
        sincePrevious: "较上一份",
        borrowed: (when)=>`沿用 ${when} 的快照`,
        first: "第一份快照",
        notIncluded: "导出未包含",
        notIncludedHint: "此导出不含任何 4★、3★ 圣遗物，可能是导出时按星级过滤所致，请检查导出工具的设置。"
    },
    daily: {
        title: "日常",
        asOf: (when)=>`截至快照 ${when}`,
        resin: "原粹树脂",
        resinFullIn: (duration)=>`约 ${duration}后回满`,
        resinFull: "已回满",
        commissions: "每日委托",
        commissionsLeft: (n)=>`剩余 ${n} 个`,
        commissionsClaimable: "可领奖励",
        commissionsClaimed: "已领奖励",
        commissionsNotRead: "返回标题界面重新进入即可读取。",
        realm: "洞天宝钱",
        realmRoom: (n)=>`可再存 ${n}`,
        realmFull: "已存满",
        realmFullIn: (duration)=>`约 ${duration}后存满`,
        realmFullWithinHour: "1 小时内存满",
        realmRateTip: (comfort, perHour)=>`按洞天仙力 ${comfort} 估算，每小时 ${perHour} 个`,
        bosses: "周本减半",
        bossesUsed: (n)=>`本周已用 ${n} 次`,
        bossesLeft: (left, limit)=>`剩余 ${left} / ${limit}`,
        expeditions: "探索派遣",
        expeditionDone: "已完成",
        expeditionsDone: (done, total)=>`${done} / ${total} 完成`,
        noExpeditions: "暂无派遣",
        transformer: "参量质变仪",
        transformerReady: "可用",
        transformerCooling: "冷却中",
        transformerReadyAt: (when)=>`${when} 可用`,
        transformerReadySince: "冷却已结束",
        welkin: "空月祝福",
        welkinDays: (n)=>`${n} 天`,
        welkinUntil: (date)=>`${date} 到期（按剩余天数推算）`,
        welkinNone: "未生效",
        welkinClaimed: "今日已领",
        welkinUnclaimed: "今日未领",
        welkinGuess: (reset)=>`按快照时间推算：每日 ${reset} 刷新后首次登录时发放`,
        reset: "快照之后已过重置时间",
        duration: {
            minutes: (n)=>`${n} 分钟`,
            hours: (n)=>`${n} 小时`,
            days: (days, hours)=>hours > 0 ? `${days} 天 ${hours} 小时` : `${days} 天`
        }
    },
    challenges: {
        title: "当前挑战",
        abyss: "深境螺旋",
        theater: "幻想真境剧诗",
        stygian: "幽境危战",
        // 空档提示与结束倒计时分开，避免误报本期未挑战。
        notOpen: "未开放",
        nextSeason: (name)=>`下一期 · ${name}`,
        opensAt: (date)=>`${date} 开放`,
        opensInDays: (n)=>`${n} 天后开放`,
        opensInHours: (n)=>`${n} 小时后开放`,
        daysLeft: (n)=>`剩余 ${n} 天`,
        hoursLeft: (n)=>`剩余 ${n} 小时`,
        ended: "本期已结束",
        unknownEnd: "结束时间未知",
        stars: (stars, max)=>`${stars} / ${max} 星`,
        theaterAct: (n)=>`第 ${n} 幕`,
        stygianNote: (done, total)=>done === total ? `${total} 场全部通过` : `通过 ${done} / ${total} 场`,
        stygianDifficulty: (n)=>`难度 ${n}`,
        // 战绩回顾会触发读取本期战绩，单独进入危战菜单不会刷新此数据。
        stygianMissing: "需先在游戏中打开幽境危战的「战绩回顾」",
        notStarted: "本期未挑战",
        done: "已完成",
        blessing: "本期月相",
        elements: "元素",
        guests: "特邀",
        openers: "开幕",
        best: "最佳记录",
        deepest: "最深抵达",
        fastest: "最快",
        totalTime: "总耗时",
        floorChamber: (floor, chamber)=>`${floor}-${chamber}`,
        seconds: (n)=>`${n} 秒`,
        minutesSeconds: (minutes, seconds)=>`${minutes} 分 ${seconds} 秒`,
        endsAt: (date)=>`${date} 结束`,
        actStates: {
            starred: (n)=>`第 ${n} 幕，已获得星章`,
            passed: (n)=>`第 ${n} 幕，未获得星章`,
            ahead: (n)=>`第 ${n} 幕，未通过`
        }
    },
    regions: {
        title: "地区探索",
        hint: "百分比按各区域探索点数估算，可能与游戏内显示略有出入。",
        statue: (level)=>`神像 Lv.${level}`,
        reputation: (level)=>`声望 Lv.${level}`,
        offering: (name, level)=>`${name} Lv.${level}`,
        noOffering: "无供奉",
        unknownPercent: "—"
    },
    anecdotes: {
        title: "游逸旅闻",
        open: "查看详情",
        recorded: "已记录逸闻",
        detail: (waiting)=>waiting > 0 ? `还有 ${waiting} 条待完成` : "暂无待完成",
        seals: "逸闻印签",
        sealsDetail: (left, claimed, primogems)=>left > 0 ? `再记录 ${left} 条可领取原石 ×${primogems} · 已领取 ${claimed} 次` : `可领取原石 ×${primogems}，不领不刷新新旅闻 · 已领取 ${claimed} 次`,
        claimable: "可领取",
        lastWish: "上次许愿",
        lastWishNote: "快照时的记录",
        never: "尚未许愿"
    },
    collection,
    achievementPage,
    anecdotePage,
    furnishingPage,
    furnishingCodexPage: collectionI18n.furnishingCodexPage,
    spincrystalPage,
    cookingPage,
    arcanaPage,
    questPage,
    fishingPage: collectionI18n.fishingPage,
    planner,
    tasks,
    reminders,
    resinPlan,
    upgrade,
    welcome,
    wishes,
    faq,
    collections: {
        title: "收集",
        outfits: "衣装",
        gliders: "风之翼",
        tcgCards: "七圣召唤卡牌",
        recipes: "食谱",
        blueprints: "摆设图纸",
        hangouts: "邀约结局",
        livingBeings: "生物志"
    },
    trend: {
        title: "摩拉与原石",
        granularity: "时间粒度",
        modes: {
            snapshot: "快照",
            hour: "小时",
            day: "日",
            month: "月",
            year: "年"
        },
        range: "范围",
        ranges: {
            7: "7 天",
            30: "30 天",
            90: "90 天",
            all: "全部"
        },
        latest: "最新",
        inRange: "区间",
        change: {
            snapshot: "每份快照变化",
            hour: "每小时变化",
            day: "每日变化",
            month: "每月变化",
            year: "每年变化"
        },
        max: (delta)=>`最高 ${delta}`,
        empty: "暂无摩拉和原石记录。",
        emptyRange: "该时间段内无快照。"
    },
    month: {
        title: "月度分析",
        previous: "上个月",
        next: "下个月",
        label: (year, month)=>`${year} 年 ${month} 月`,
        date: "日期",
        primogems: "原石",
        mora: "摩拉",
        lowArtifacts: "4★ / 3★ 圣遗物",
        lowArtifactsValue: (four, three)=>`${four}×4★ · ${three}×3★`,
        essence: "祝圣精华",
        empty: "该月无快照。",
        none: "—"
    },
    game: {
        elements: {
            pyro: "火",
            hydro: "水",
            anemo: "风",
            electro: "雷",
            dendro: "草",
            cryo: "冰",
            geo: "岩"
        },
        elementLong: (element)=>`${element}元素`,
        weaponTypes: {
            sword: "单手剑",
            claymore: "双手剑",
            polearm: "长柄武器",
            bow: "弓",
            catalyst: "法器"
        },
        talents: {
            auto: "普通攻击",
            skill: "元素战技",
            burst: "元素爆发"
        },
        slots: {
            flower: "生之花",
            plume: "死之羽",
            sands: "时之沙",
            goblet: "空之杯",
            circlet: "理之冠"
        },
        stats,
        rarity: (stars)=>`${stars}★`
    },
    characters: {
        title: "角色",
        summary: (total, five, four)=>`共 ${total} 个 · 5★ ${five} · 4★ ${four}`,
        snapshotAt: (when)=>`快照 ${when}`,
        openHint: "点击卡片查看详情",
        byElement: "按元素筛选",
        all: "全部",
        search: "搜索角色",
        sort: "排序",
        sorts: {
            level: "等级",
            rarity: "星级",
            constellation: "命座",
            mark: "圣遗物评分"
        },
        shown: (shown, total)=>`显示 ${shown} / ${total}`,
        none: "无符合条件的角色",
        empty: "此快照不含角色数据。",
        list: "角色列表",
        character: "角色",
        level: "等级",
        constellation: "命座",
        friendship: "好感",
        talents: "天赋",
        weapon: "武器",
        artifacts: "圣遗物",
        constellationValue: (n)=>`${n}命`,
        refinement: (n)=>`精${n}`,
        pieces: (n)=>`×${n}`,
        noWeapon: "未装备武器",
        noArtifacts: "未装备圣遗物"
    },
    weapons: {
        title: "武器",
        summary: (total, five, four, equipped)=>`共 ${total} 把 · 5★ ${five} · 4★ ${four} · 已装备 ${equipped}`,
        byType: "按类型筛选",
        all: "全部",
        onlyFree: "仅显示未装备",
        sort: "排序",
        sorts: {
            rarity: "星级",
            level: "等级",
            refinement: "精炼"
        },
        shown: (shown, total)=>`显示 ${shown} / ${total}`,
        list: "武器列表",
        cards: "武器卡片",
        columns: {
            name: "名称",
            type: "类型",
            rarity: "星级",
            level: "等级",
            refinement: "精炼",
            wielder: "装备于",
            lock: "锁定"
        },
        levelCap: (cap)=>` / ${cap}`,
        unequipped: "未装备",
        locked: "已锁定",
        none: "无符合条件的武器",
        empty: "此快照不含武器数据。"
    },
    artifacts: {
        title: "圣遗物",
        summary: (total, maxed, equipped)=>`共 ${total} 件 · +20 的 ${maxed} 件 · 已装备 ${equipped}`,
        bySlot: "按部位筛选",
        all: "全部",
        set: "套装",
        allSets: "全部",
        onlyFree: "仅显示未装备",
        shown: (shown, total)=>`显示 ${shown} / ${total}`,
        list: "圣遗物列表",
        level: (n)=>`+${n}`,
        astralMark: "星标",
        locked: "已锁定",
        pending: "（待激活）",
        wielder: (name)=>`装备于 ${name}`,
        unequipped: "未装备",
        elixir: "祝圣之霜定制",
        rolls: (n)=>`词条 ${n} 次`,
        none: "无符合条件的圣遗物",
        empty: "此快照不含圣遗物数据。"
    },
    materials: {
        title: "背包",
        summary: (total)=>`共 ${total} 种`,
        compared: "对比上一份快照",
        notCompared: "暂无可对比的快照",
        onlyChanged: "仅显示有变化",
        search: "搜索物品",
        byTab: "物品分类",
        tabs: {
            develop: "养成",
            currency: "货币",
            specialty: "区域特产",
            food: "食物",
            material: "素材",
            item: "道具",
            other: "任务与其他"
        },
        kinds: (n)=>`${n} 种`,
        noType: "其他",
        none: "无符合条件的物品",
        empty: "此快照不含背包数据。"
    },
    characterDetail: {
        where: "位置",
        back: "角色",
        position: (at, total)=>`第 ${at} / ${total} 个`,
        previous: "上一个",
        next: "下一个",
        switcher: "切换角色",
        info: "基本信息",
        joined: (date)=>`${date} 加入`,
        level: "等级",
        levelCap: (cap)=>` / ${cap}`,
        ascension: "突破",
        ascended: (n)=>`已突破（${n} / 6）`,
        constellation: "命座",
        friendship: "好感",
        constellations: "命之座",
        vision: (name, element)=>`${name} · ${element}`,
        visionDefault: "神之眼",
        constellationName: (name)=>`命之座 · ${name}`,
        activated: (n)=>`已激活 ${n} / 6`,
        constellationLevel: (n)=>`第 ${n} 层`,
        constellationActive: "已激活",
        constellationInactive: "未激活",
        talentName: (name)=>` · ${name}`,
        passives: "固有天赋",
        unlockAt: (phase)=>`${phase} 阶突破解锁`,
        unlockDefault: "默认解锁",
        passiveLocked: "未解锁",
        stats: "属性",
        statsHint: "按游戏数据推算，不含战斗中才生效的加成",
        noStats: "暂无该角色的属性数据",
        statBonus: (value)=>`+${value}`,
        talents: "天赋",
        maxed: "满级",
        boosted: "命座 +3",
        talentLevel: (n)=>`Lv.${n}`,
        weapon: "武器",
        weaponLine: (level, cap, ascension, refinement)=>`Lv.${level} / ${cap} · 突破 ${ascension} · 精炼 ${refinement}`,
        locked: "已锁定",
        artifacts: "圣遗物",
        artifactLevel: (n)=>`+${n}`,
        artifactPlace: (slot, set)=>`${slot} · ${set}`,
        pieces: (n)=>`×${n}`,
        pending: "（待激活）",
        astralMark: "星标",
        // 角色详情双页签、评分和规划入口沿用 v0.6.8 的文案与计分口径。
        viewLabel: "角色详情视图",
        views: { overview: "概览", artifacts: "圣遗物" },
        mark: "评分",
        markTitle: "圣遗物评分",
        markAverage: (score)=>`平均每件 ${score} 分`,
        markSource: "按喵喵（miao-plugin）的圣遗物评分算法与权重计算。",
        markGeneric: "暂无该角色的专用权重，按攻击和双暴的通用权重计算。",
        markApplied: (names)=>`已按 ${names.join("、")} 调整权重。`,
        markCauses: { crit: "双暴比例", constellation: "命座", mains: "主属性" },
        markOff: "主属性不适配",
        markNone: "不计分",
        markRolls: (n)=>`约 ${n} 次`,
        rollStart: "初始",
        rollsTitle: "词条统计",
        rollsStat: "属性",
        rollsWeight: "权重",
        rollsCount: "词条数",
        rollsEffective: "有效词条",
        rollsMainOnly: "仅主属性",
        rollsTotal: "合计",
        rollsNote: "权重为 0–100，100 表示对该角色最有用，0 表示不计分。词条数按强化记录统计，没有记录时按数值估算（≈）；有效词条为按均值折算的次数乘以权重。",
        addToPlan: "加入养成规划",
        inPlan: "已在养成规划中",
        inPlanHint: "点击前往养成规划",
        wishTitle: "祈愿记录",
        wishMore: (n)=>`查看全部 ${n} 条记录`,
        lastFeatured: (version, half)=>`最近 UP · ${version} ${half ? '下半' : '上半'}`,
        close: "关闭",
        changes: "与上一份快照相比",
        noChanges: "无变化",
        noPrevious: "暂无可对比的快照",
        joinedNow: "本次新加入",
        changedFrom: (label, from)=>`${label} ${from}`,
        weaponLevel: "武器等级",
        refinement: "精炼",
        weaponSwapped: (name)=>`更换武器：${name}`,
        equipped: (name)=>`装备${name}`,
        unequipped: (name)=>`卸下${name}`,
        weaponRemoved: "卸下武器",
        upgraded: (slot, level)=>`${slot}强化至 +${level}`,
        replaced: (slot)=>`更换${slot}`,
        notFound: (key)=>`此快照不含该角色（${key}）。`
    },
    importResult: {
        title: "导入结果",
        close: "关闭",
        saved: "已保存",
        duplicate: (when)=>`已存在（${when} 的快照）`,
        skipped: "已跳过",
        unknownTitle: "数据未更新",
        unknownHint: "望月内置的游戏数据中尚无这些条目，界面暂以英文键名显示。更新望月后将显示中文名称。",
        kinds: {
            characters: "角色",
            weapons: "武器",
            artifactSets: "圣遗物套装",
            materials: "物品"
        },
        errors: {
            invalid: "文件内容有误",
            notGood: "非 Leyline 文件",
            notLeyline: "不支持 GOOD 文件",
            notLeylineDetail: "仅支持 Leyline 文件，GOOD 文件的数据不完整。",
            unsupportedVersion: (version)=>`不支持此文件版本（${version}）`,
            storage: "保存失败",
            read: "读取文件失败",
            unknown: "导入失败"
        }
    },
    confirm: {
        title: "数量少于上一份快照",
        body: (file)=>`${file} 与该账号上一份快照相比：`,
        fewer: {
            characters: (before, after)=>`角色从 ${before} 个变为 ${after} 个`,
            weapons: (before, after)=>`武器从 ${before} 件变为 ${after} 件`,
            artifacts: (before, after)=>`圣遗物从 ${before} 件变为 ${after} 件`
        },
        hint: "读取出错时可能出现此情况。请在游戏背包中核对武器和圣遗物的数量，一致后再保存。",
        save: "仍然保存",
        skip: "跳过此文件",
        newTitle: "是否添加新账号？",
        newBody: (file)=>`${file} 来自尚未保存的账号。保存后可在侧边栏左下角切换账号查看。`,
        newSave: "保存"
    },
    review: {
        badge: "待确认",
        body: (when)=>`自动同步于 ${when} 保存了此快照，与上一份快照相比：`,
        hint: "读取出错时可能出现此情况。若与游戏背包中武器、圣遗物的数量一致，请保留，否则请删除。",
        noReason: "与上一份快照相比已无明显减少，可直接保留。",
        keep: "保留",
        delete: "删除",
        failed: "操作失败",
        confirmTitle: "删除此快照？",
        confirmBody: (when)=>`将删除自动同步于 ${when} 保存的快照，删除后无法恢复。`,
        takesSession: "此次登录记录的变化也将一并删除。",
        takesLatest: "此次登录在上一份快照之后记录的变化也将一并删除。"
    },
    confirmDelete: {
        cancel: "取消",
        delete: "删除",
        deleteIn: (seconds)=>`删除（${seconds}）`
    },
    sync: {
        title: "自动同步",
        panel: "连接状态",
        phases: {
            off: "未开启",
            starting: "正在开启",
            waitingGame: "等待游戏",
            waitingLogin: "等待登录",
            connected: "已连接",
            interrupted: "连接中断"
        },
        askAutoStart: {
            title: "打开望月时自动开启同步？",
            body: "开启后无需每次手动开启。未授权时，每次打开望月系统都会弹出管理员权限确认。",
            later: "之后可在设置中更改。",
            no: "暂不开启",
            yes: "自动开启"
        },
        panelLabel: (name, phase)=>phase ? `${name}，自动同步${phase}。切换账号或查看自动同步` : `${name}。切换账号`,
        loadFailed: "读取失败",
        card: {
            off: [
                "自动同步未开启",
                "点击开启"
            ],
            declined: [
                "未获得管理员权限",
                "点击重新开启"
            ],
            failed: [
                "同步助手启动失败",
                "点击查看"
            ],
            updateFailed: [
                "更新安装失败",
                "点击重新开启"
            ],
            loadFailed: [
                "无法读取自动同步状态",
                "前往设置查看"
            ],
            starting: [
                "正在启动同步助手",
                "如系统弹出确认窗口，请点击“是”"
            ],
            helperStarting: [
                "同步助手正在启动",
                "等待游戏启动"
            ],
            waitingGame: [
                "同步助手已就绪",
                "等待游戏启动"
            ],
            retrying: [
                "无法读取网络数据",
                "正在重试"
            ],
            waitingLogin: [
                "游戏已启动",
                "等待进入提瓦特"
            ],
            relogin: [
                "未读取到本次登录",
                "返回标题界面重新进入"
            ],
            outdated: [
                "还没读到这次登录",
                "点这里查看原因"
            ],
            look: "点击查看",
            entered: "已进入提瓦特",
            reading: "正在读取账号数据",
            synced: "账号已同步",
            updated: (when, n)=>`${when}同步 · +${n} 项`,
            syncingOther: (name)=>`正在同步 ${name}`
        },
        servers: {
            china: "国服",
            global: "国际服"
        },
        summary: {
            off: "开启后，望月将在后台读取游戏的网络数据，登录游戏时自动同步账号。",
            starting: "正在开启同步助手，如系统弹出确认窗口，请点击“是”。",
            helperStarting: "同步助手正在启动。",
            retrying: "同步助手无法读取网络数据，正在自动重试。",
            waitingGame: "同步助手已就绪，等待游戏启动。",
            waitingLogin: "游戏已启动，进入提瓦特后开始同步。如已在游戏中，请返回标题界面重新进入。",
            entering: "游戏已启动，进入提瓦特后开始同步。",
            gameRunning: "游戏已启动。",
            connected: "正在实时同步，游戏中的变化将自动记录。",
            interrupted: (cause, at)=>at ? `${cause}，${at} 之后的变化未同步。` : `${cause}。`
        },
        causes: {
            helperExited: "同步助手意外退出",
            decoderStopped: "读取数据时出错",
            captureFailed: "同步助手无法读取网络数据",
            silent: "长时间未收到游戏数据"
        },
        notes: {
            declined: "未获得管理员权限，自动同步未开启。",
            launchFailed: "同步助手启动失败。请重试，如仍失败请查看日志。",
            packUnavailable: "此版本缺少自动同步所需的数据，请重新下载并安装望月后再试。",
            captureFailed: "同步助手无法读取网络数据，正在自动重试。",
            alreadyInGame: "开启自动同步时已在游戏中，未读取到本次登录。请返回标题界面重新进入。",
            keyLost: "未读取到本次登录。请返回标题界面重新进入。",
            packOutdated: "还没读到这次登录。如果只是在标题界面停了很久、还没进入提瓦特，进入后就会开始同步，不用管这条；如果已经进入提瓦特还是这样，可能是望月还不支持这个版本的游戏，请更新望月。",
            dataOutdated: (list)=>list ? `游戏已更新，部分新内容望月暂无法识别，快照中缺少这些内容（${list}）。请更新望月。` : "游戏已更新，部分新内容望月暂无法识别，快照中缺少这些内容。请更新望月。",
            switchedToCompatible: "同步助手已切换读取方式，未读取到本次登录。请返回标题界面重新进入。",
            updateFailed: "更新安装失败，自动同步已停止，可重新开启。"
        },
        leftOut: {
            characters: (n)=>`角色 ${n} 个`,
            weapons: (n)=>`武器 ${n} 件`,
            artifacts: (n)=>`圣遗物 ${n} 件`,
            materials: (n)=>`物品 ${n} 种`,
            affixes: (n)=>`圣遗物副词条 ${n} 条`,
            mainStats: (n)=>`圣遗物主词条 ${n} 条`,
            characterData: (n)=>`角色数据 ${n} 项`,
            weaponLevels: (n)=>`武器等级 ${n} 项`,
            artifactLevels: (n)=>`圣遗物等级 ${n} 项`,
            currencies: (n)=>`货币数量 ${n} 项`,
            other: (n)=>`其他 ${n} 项`
        },
        leftOutList: (parts)=>parts.join("、"),
        steps: {
            helper: "同步进程",
            game: "原神启动",
            login: "进入提瓦特",
            live: "实时同步"
        },
        detail: {
            none: "—",
            running: "运行中",
            starting: "正在启动",
            retrying: "正在重试",
            exited: "意外退出",
            waitGame: "等待游戏启动",
            waitLogin: "等待进入提瓦特",
            entered: "已进入",
            reading: "正在读取",
            syncing: "同步中",
            stopped: "已中断",
            stoppedAt: (at)=>`已中断 · 停在 ${at}`
        },
        adventureRank: (n)=>`冒险等阶 ${n}`,
        duration: "连接时长",
        loggedInAt: (at)=>`${at} 登录`,
        lostAt: (at)=>`${at} 中断`,
        changes: "刚同步的变化",
        lastSaved: (at)=>`上次保存快照 ${at}`,
        noChanges: "暂无变化",
        moreRows: (n)=>`还有 ${n} 条更早的变化`,
        change: {
            gained: (name, n)=>n > 1 ? `获得 ${name} × ${n}` : `获得 ${name}`,
            used: (name, n)=>n > 1 ? `消耗 ${name} × ${n}` : `消耗 ${name}`,
            named: (name, change)=>`${name} · ${change}`,
            artifactLevel: "圣遗物等级",
            artifactsGained: (n)=>`获得圣遗物 ${n} 件`,
            artifactsUsed: (n)=>`消耗圣遗物 ${n} 件`,
            achievements: (n)=>`达成成就 ${n} 个`
        },
        start: "开启自动同步",
        stop: "停止自动同步",
        restart: "重新开启自动同步",
        saveNow: "立即保存快照",
        openLog: "查看日志",
        settings: "相关设置",
        startNote: "未授权时系统将弹出管理员权限确认，确认一次后不再询问（可在设置中更改）。仅望月单独启动的同步进程（同步助手）需要管理员权限，它只接收网络数据，不解析内容。",
        failed: "操作失败"
    },
    settings: {
        title: "设置",
        sync: "自动同步",
        autoStart: "打开望月时自动开启",
        autoStartHint: "仅望月单独启动的同步进程（同步助手）需要管理员权限，它只接收网络数据，不解析内容。未授权时，每次开启系统都会弹出管理员权限确认。",
        grant: "开启时不再确认管理员权限",
        grantHint: "开启自动同步时确认一次后，望月会将自身复制一份到 Program Files（仅管理员可修改），并添加一个以最高权限运行同步助手的计划任务，之后开启不再询问；更新望月后需再确认一次。授权后，以当前账户运行的其他程序也能不经确认启动同步助手并收到游戏的网络数据。关闭此项将删除该计划任务和副本，需确认一次管理员权限。",
        grantStates: {
            missing: "尚未授权，下次开启自动同步时确认一次即可。",
            outdated: "望月已更新，下次开启自动同步时需再确认一次。",
            ready: "已授权。"
        },
        grantUnavailable: "当前 Windows 账户无法使用此功能，需为开启了用户账户控制的管理员账户。",
        grantSyncOn: "请先停止自动同步。",
        grantDeclined: "未获得管理员权限，授权未删除。",
        grantFailed: "删除授权失败",
        status: "连接状态",
        statusHint: "也可点击侧边栏左下角的账号打开。",
        view: "查看",
        viewStatus: "查看连接状态",
        syncLoadFailed: "读取自动同步的状态和设置失败",
        syncNote: "每次登录后自动保存一份快照，关闭游戏或停止同步时如有变化将再保存一份；每个账号最近 100 份保留完整数据。数量明显少于该账号上一份的快照仍会保存，但会加以标记，可自行选择保留或删除。",
        saveFailed: "保存设置失败",
        maskUid: "默认隐藏 UID",
        maskUidHint: "截图或共享屏幕时隐藏 UID，需要时点击眼睛图标显示。",
        notifications: "通知",
        notify: "在后台时发系统通知",
        notifyHint: "望月运行时，若窗口已最小化、收起到托盘或被游戏遮挡，提醒和自动同步连接中断等消息也会以 Windows 通知发送；点击屏幕上弹出的通知可返回望月。",
        updateRoute: "更新线路",
        updateRouteHint: "检查和下载新版本的来源。自动：同时检测两条线路，跳过不可用的一条，两条均有新版本时从下载较快的一条下载。",
        updateRoutes: {
            auto: "自动",
            github: "GitHub",
            cnb: "国内镜像"
        },
        probe: "检查连接",
        probeHint: "分别读取两条线路的最新版本，并下载安装包的前 1 MB 估算速度。",
        probeButton: "检查",
        probing: "检查中…",
        probeOk: (name, version, ms, speed)=>`${name}：可访问，最新版本 ${version}，响应 ${ms} 毫秒，下载约 ${speed}`,
        probeNoDownload: (name, version, error)=>`${name}：可读取最新版本 ${version}，但下载失败：${error}`,
        probeFailed: (name, error)=>`${name}：未能读取最新版本：${error}`,
        probeError: "检查连接失败",
        data: "数据",
        dataDir: "数据位置",
        dataDirHint: "快照、日志、图标缓存和界面设置均保存在此处。安装版默认位于当前用户的 AppData 中，可更改；便携版固定为程序所在目录下的 app-data 文件夹。",
        openDir: "打开文件夹",
        openFailed: "打开文件夹失败",
        changeDir: "更改",
        resetDir: "恢复默认",
        moveTitle: "更改数据位置",
        resetTitle: "恢复默认数据位置",
        moveTo: (dir)=>`数据将迁移到：${dir}`,
        switchTo: (dir)=>`此文件夹中已有望月的数据，将改用该数据：${dir}。当前数据保留在原位置，不会合并。`,
        moveNote: "重启望月后生效。迁移到其他磁盘时需复制数据，启动会稍慢。",
        moveFailed: "更改数据位置失败",
        locationErrors: new Map([
            [
                "notMovable",
                "便携版的数据固定在程序所在目录，无法更改。"
            ],
            [
                "same",
                "此位置即为当前数据位置。"
            ],
            [
                "nested",
                "新位置不能位于当前数据文件夹内，也不能包含该文件夹。"
            ],
            [
                "notEmpty",
                "此文件夹不为空，且不含望月的数据。请选择空文件夹。"
            ],
            [
                "unwritable",
                "无法写入此文件夹，请选择其他文件夹。"
            ]
        ]),
        snapshots: "快照",
        snapshotsHint: "每次导入和自动同步都会保存快照。每个账号最近 100 份保留完整数据；更早的仅保留时间、数量、摩拉和原石，不会自动删除。",
        icons: "提前下载图标",
        iconsHint: "在后台下载全部游戏图标（约 120 MB），打开各页面时无需等待图标加载。关闭后，图标在首次显示时下载。",
        iconsProgress: (done, total)=>`正在下载：${done} / ${total}`,
        iconsPartial: (done, total)=>`已下载 ${done} / ${total}，其余将在下次启动时重试。`,
        iconsDone: (total)=>`全部 ${total} 张图标均已下载。`,
        iconsFailed: "无法开始下载图标",
        ui: "界面",
        language: "语言",
        theme: "主题",
        numbers: "大数字写法",
        numberStyles: {
            kmb: "K · M · B",
            wan: "万 · 亿"
        },
        numbersEnglish: "英文界面固定使用 K、M、B",
        closeWindow: "关闭窗口时",
        closeActions: {
            tray: "收起到托盘",
            quit: "退出望月"
        },
        glass: "玻璃效果",
        glassHint: "卡片、侧边栏和面板半透明，带背景模糊。关闭可优化性能。",
        motion: "动效",
        motionHint: "页面切换、卡片浮现、主题切换时的过渡动画。关闭可优化性能；Windows 关闭“动画效果”时也会自动停用。"
    },
    restart: {
        cancel: "取消",
        now: "立即重启",
        syncAutoStart: "自动同步正在进行，重启将中断同步。重启后同步将自动开启，在游戏中返回标题界面并重新进入即可继续同步。",
        syncManual: "自动同步正在进行，重启将中断同步。如需在重启后继续同步，请先开启自动同步，再在游戏中返回标题界面并重新进入。",
        updateTitle: "重启更新",
        updateBody: "望月将关闭，并在新版本安装完成后自动重新启动。"
    },
    time: {
        justNow: "刚刚",
        minutesAgo: (n)=>`${n} 分钟前`,
        hoursAgo: (n)=>`${n} 小时前`,
        yesterday: "昨天",
        dayBefore: "前天",
        hoursMinutes: (hours, minutes)=>`${hours} 小时 ${minutes} 分`,
        minutes: (n)=>`${n} 分`
    },
    number: {
        units: {
            tenThousand: "万",
            hundredMillion: "亿"
        },
        unit: (n, unit)=>`${n}${unit}`,
        missing: "—",
        movedTo: (to)=>`→ ${to}`
    },
    about: {
        tagline: "查看自己的原神账号数据。在本机运行，账号数据只存在这台电脑上。",
        version: "版本",
        mode: "运行方式",
        installed: "安装版",
        portable: "便携版",
        license: "许可证",
        licenseValue: "MIT",
        disclaimer: "非官方工具，与 HoYoverse、米哈游均无关联。",
        help: "帮助与反馈",
        log: "日志",
        logHint: "遇到问题时，请将日志文件夹中最新的文件发送给开发者。日志不记录 UID。",
        openLog: "打开日志文件夹",
        openLogFailed: "打开日志文件夹失败",
        homepage: "项目主页",
        homepageHint: "源码、问题反馈和下载页。",
        openHomepage: "打开网页",
        openHomepageFailed: "打开网页失败",
        groupChat: "交流群",
        groupChatJoin: "欢迎加入 QQ 群",
        groupNumber: "90376195",
        groupChatRest: "，反馈意见建议、bug 等，也可以交流游戏内容。",
        copyGroupNumber: "复制群号",
        groupNumberCopied: "已复制群号",
        joinGroupChat: "加入群聊",
        showGroupQr: "显示交流群二维码",
        groupQrAlt: "QQ 群 90376195 的二维码",
        groupQrHint: "QQ 群 90376195，用手机 QQ 扫一扫加入。",
        closeGroupQr: "关闭",
        // QQ 频道入口与二维码说明沿用上游频道信息。
        // channel: "QQ 频道",
        // channelName: "频道“望月”，频道号",
        // channelNumber: "pd68494360",
        // channelRest: "，可查看公告和更新进度，反馈问题和建议。",
        // copyChannelNumber: "复制频道号",
        // channelNumberCopied: "已复制频道号",
        // channelCopyFailed: "复制失败，请手动复制频道号 pd68494360",
        // openChannel: "进入频道",
        // showChannelQr: "显示频道二维码",
        // channelQrAlt: "QQ 频道“望月”的二维码",
        // channelQrHint: "频道“望月”，频道号 pd68494360，用手机 QQ 扫一扫加入。",
        // credits: "致谢与许可",
        thirdParty: "第三方许可",
        where: "位置",
        back: "关于",
        creditList: [
            {
                name: "Teyvat.me Capture",
                what: "Leyline 格式，以及自动同步背后的解码。"
            },
            {
                name: "DimbreathBot/AnimeGameData",
                what: "游戏数据。"
            },
            {
                name: "Snap.Metadata",
                what: "游戏数据。"
            },
            {
                name: "Genshin Optimizer",
                what: "GOOD 格式。"
            },
            {
                name: "Enka.Network、Project Amber",
                what: "游戏图标。"
            },
            {
                name: "更纱黑体 Sarasa Gothic",
                what: "界面字体。"
            }
        ],
        letter: [
            "星海广阔无垠，我们并不孤单",
            "是星海与命运的引力，将你我连接在一起",
            "愿我们有天能在星空下再见"
        ]
    },
    changelog: {
        title: "更新日志",
        current: "当前版本",
        updated: (version)=>`望月已更新到 ${version}`,
        viewAll: "查看全部更新日志",
        done: "知道了"
    },
    licenses: {
        title: "第三方许可",
        own: "望月的许可",
        ownBody: "望月的代码以 MIT 许可证发布。logo 和应用图标保留所有权利，不在 MIT 许可证范围内。",
        groups: licenseGroups,
        count: (n)=>`${n} 项`,
        noLicense: "无许可证",
        declared: (expression)=>`包声明的许可：${expression}`,
        frontendDev: "开发模式下无前端包清单，仅打包后的程序中提供。",
        frontendLoading: "正在读取前端包清单…",
        frontendFailed: "读取前端包清单失败"
    },
    update: {
        title: "更新",
        hint: "发现新版本时将在后台下载，点击“重启更新”即可完成更新。便携版位于不可写入的文件夹时，仅提示新版本并打开下载页面。",
        check: "检查更新",
        checking: "正在检查…",
        upToDate: "已是最新版本",
        available: (version)=>`发现新版本 ${version}`,
        downloading: (version)=>`正在下载新版本 ${version}`,
        ready: (version)=>`新版本 ${version} 已下载完成，点击“重启更新”即可安装`,
        restarting: "正在重启…",
        restart: "重启更新",
        openPage: "打开下载页面",
        disabled: "此版本未启用自动更新，请手动下载新版本。",
        failed: "更新失败",
        checkFailed: "检查更新失败，可能是网络问题",
        downloadFailed: "新版本下载失败",
        loadFailed: "读取程序信息失败",
        autoCheck: "启动时自动检查更新",
        autoCheckHint: "启动时及之后每小时联网检查一次新版本。关闭后仅在点击“检查更新”时检查。",
        readyTitle: "新版本已准备好",
        readyToast: (version)=>`${version} 已在后台下载完成，点击“重启更新”即可安装。`,
        portableToast: "望月所在的文件夹不可写入，无法自动替换。请手动下载新版本并替换当前程序。",
        openPageShort: "打开下载页",
        failedToast: "可能是网络问题，下次检查更新时将重试。",
        retry: "重试",
        later: "稍后"
    },
    messages: {
        title: "消息",
        bell: "消息中心",
        bellUnread: "消息中心，有新消息",
        clear: "清空",
        empty: "暂无消息",
        fresh: "新",
        today: "今天",
        yesterday: "昨天",
        earlier: "更早",
        ofAccount: (name)=>` · ${name}`,
        syncInterrupted: "自动同步连接中断",
        syncRelogin: "需要重新登录游戏",
        syncOutdated: "望月需要更新",
        syncNoLogin: "还没读到这次登录",
        syncReview: "有一份快照待确认",
        syncReviewBody: (when)=>`自动同步于 ${when} 保存的快照数量少于上一份，请在总览中选择保留或删除。`,
        stillRunning: "望月仍在后台运行",
        stillRunningBody: "关闭窗口不会退出望月。如需退出，请右键点击托盘图标并选择“退出望月”，也可在设置中改为关闭窗口时退出。"
    }
};
