// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
const n = (value)=>value.toLocaleString("en-US");
const WEEKDAYS = [
    "一",
    "二",
    "三",
    "四",
    "五",
    "六",
    "日"
];
const GROUP_DAYS = [
    "周一/周四",
    "周二/周五",
    "周三/周六"
];
export const planner = {
    title: "规划",
    subtitle: (time, goals, off)=>`背包 ${time} · ${n(goals)} 个目标${off > 0 ? `（${n(off)} 个已停用）` : ""} · 规划按账号分别保存`,
    live: "实时",
    settings: "设定",
    settingsLabel: "规划设定",
    focusLabel: "优先顺序",
    focus: {
        important: "按重要度",
        ready: "按材料够"
    },
    focusDetail: [
        "等级到了目标，才会推荐升天赋。",
        "按重要度：只推荐 ① 号天赋，① 到了目标再轮到 ②；材料不够就先等着。",
        "按材料够：哪个天赋下一级的材料够了就推荐哪个，按 ①②③ 排。"
    ],
    newCharacter: "新增角色",
    newWeapon: "新增武器",
    defaultTalents: "天赋（按重要度）",
    talentsRaiseLevel: "天赋所需突破次数超过等级时，等级将自动提高。例如天赋 9 需突破 6 次，等级将提高至 80★。",
    lowWeaponCap: "1★、2★ 武器最高 70 级",
    convertTitle: "材料转换",
    convert: {
        gem: "元素宝石",
        weekly: "周本素材"
    },
    convertLabel: (name)=>`转换${name}`,
    convertDetail: {
        gem: "合成后仍不足时，用其他元素多余的同档宝石转换补足，消耗嬗变之尘。",
        weekly: "不足时，用同一周本多余的其他素材转换补足，消耗异梦溶媒。"
    },
    defaultsHint: "仅对之后新增的目标生效，不影响已有目标。",
    addCharacter: "添加角色",
    addWeapon: "添加武器",
    noAccount: "请先导入或同步账号数据",
    noAccountDetail: "规划按账号分别保存，需先读取该账号的数据。",
    noUid: "此快照不含 UID",
    noUidDetail: "规划按 UID 分别保存，导出文件不含 UID 时无法使用规划。",
    loadFailed: "读取规划失败",
    saveFailed: "保存规划失败，最近的更改尚未保存",
    empty: "暂无目标",
    emptyDetail: "点击上方的“添加角色”或“添加武器”。",
    tags: {
        unowned: "未拥有",
        otherElement: "其他元素",
        missing: "背包中未找到",
        custom: "自定义"
    },
    otherElementTip: "导出数据仅含旅行者当前元素的天赋，其他元素的天赋按 1 级计算",
    off: "停用",
    offLabel: (name)=>`停用 ${name}`,
    remove: "删除目标",
    removeLabel: (name)=>`删除目标：${name}`,
    removeAsk: "删除此目标？删除后无法恢复。",
    removeYes: "删除",
    cancel: "取消",
    expBoost: "活动武器经验 ×1.5",
    expBoostTag: "经验×1.5",
    expBoostTip: "活动期间该武器获得的经验 ×1.5：所需矿石按 ÷1.5 计算，升级所需摩拉相应减少",
    moraHalved: (name)=>`突破摩拉已按${name}的固有天赋减半`,
    priorityHint: "背包材料按卡片顺序分配，靠前的优先使用。拖动卡片可调整顺序。",
    dragHint: "拖动排序，也可用方向键移动",
    dragLabel: (name)=>`${name}：拖动排序，也可用方向键移动`,
    level: "等级",
    talents: {
        auto: "普攻",
        skill: "战技",
        burst: "爆发"
    },
    rankLabel: (n)=>`重要度 ${n}`,
    rankedName: (name, n)=>`${name}，重要度 ${n}`,
    rows: {
        ascension: "突破",
        talents: "天赋"
    },
    stageTitle: (from, to, ascensions)=>ascensions > 0 ? `等级 ${from} → ${to}，还需突破 ${ascensions} 次` : `等级 ${from} → ${to}`,
    talentTitle: (name, from, to)=>`${name} ${from} → ${to}`,
    recipeKinds: {
        combine: "合成",
        convert: "转换"
    },
    times: (count)=>`×${count}`,
    combineMark: "合",
    convertMark: "换",
    convertSpend: (count)=>`转换消耗 ${count}`,
    expEquivalent: {
        character: "数量为所有经验书的等效数量",
        weapon: "数量为所有精锻矿的等效数量"
    },
    inBag: (bag, mora = false)=>mora ? `背包共有 ${bag}` : `背包共有 ${bag} 个`,
    sharedBag: (bag, taken, mora = false)=>mora ? `背包共有 ${bag}，排在前面的目标已分走 ${taken}` : `背包共有 ${bag} 个，排在前面的目标已分走 ${taken} 个`,
    afterRecipes: (by, left)=>left === undefined ? `${by}后已足够` : `${by}后还需 ${left} 个`,
    besideName: (amount)=>`（${amount}）`,
    short: (count)=>`缺${count}`,
    neededBy: (names, total)=>`用于：${names.join("、")}${total > names.length ? ` 等 ${n(total)} 个` : ""}`,
    moraExp: "摩拉与经验",
    specialties: "区域特产",
    worldBoss: "世界 Boss 素材",
    weeklyBoss: "周常 Boss 素材",
    status: {
        off: "已停用",
        done: "已达成",
        complete: "材料已齐",
        ascend: "可突破",
        level: "可升级",
        talent: "可升天赋",
        short: (kinds)=>`缺 ${n(kinds)} 种`
    },
    openToday: (what)=>`${what} 今天开放`,
    openOn: (what, group)=>`${what} ${GROUP_DAYS[group] ?? ""}`,
    books: "天赋书",
    daysUnknown: (what)=>`${what} 未知`,
    unknownKinds: (kinds)=>`${n(kinds)} 种未知`,
    weaponMaterials: "武器素材",
    abundance: "「盛材移涌」期间所有秘境都开放，以游戏为准",
    today: (weekday)=>`今天 · 周${WEEKDAYS[weekday] ?? ""}`,
    weekdays: WEEKDAYS,
    todayHint: "今天开放的秘境中不足的材料",
    todayNone: "今天开放的秘境中无不足的材料",
    sunday: "周日所有秘境都开放",
    firstWeek: (until)=>`祈愿开启首周，已解锁的天赋和武器秘境全天开放，至 ${until}`,
    listSeparator: "、",
    clauseSeparator: "，",
    summary: "汇总",
    onlyShort: "仅显示不足",
    summaryEmpty: "材料已齐",
    editLevel: "等级",
    editTalents: "天赋",
    editOrder: "重要度",
    editOrderHint: "拖动调整顺序",
    resetOrder: "恢复默认",
    talentNeeds: (phase)=>`需突破 ${phase} 次`,
    keep: "不升",
    done: "完成",
    addTitle: {
        character: "添加角色",
        weapon: "添加武器"
    },
    addCustom: {
        character: "自定义角色",
        weapon: "自定义武器"
    },
    customName: {
        character: "新角色",
        weapon: "新武器"
    },
    replace: {
        character: "替换为真角色",
        weapon: "替换为真武器"
    },
    name: "名称",
    rarity: "星级",
    weaponType: "武器类型",
    slots: {
        common: "通用素材",
        specialty: "地域特产",
        boss: "Boss 素材",
        gem: "元素宝石",
        book: "天赋书",
        weekly: "周本素材"
    },
    weaponSlots: {
        weapon: "武器突破素材",
        elite: "精英怪掉落",
        common: "普通怪掉落"
    },
    unknown: "未知",
    unknownSlot: (slot)=>`${slot}（未知）`,
    search: "搜索名称",
    filters: {
        element: "按元素筛选",
        rarity: "按星级筛选",
        weapon: "按武器类型筛选"
    },
    all: "全部",
    owned: "已拥有",
    unowned: "未拥有",
    wielder: (name)=>`${name} 装备中`,
    unequipped: "未装备",
    noMatch: "无匹配结果",
    close: "关闭"
};
