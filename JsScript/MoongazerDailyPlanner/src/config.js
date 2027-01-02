// 默认值与 BetterGI 配置界面保持一致，数字在这里使用实际数值类型。
const DEFAULT_CONFIG = Object.freeze({
    abgiBaseUrl: "http://127.0.0.1:8082",
    abgiApiKey: "",
    targetUid: "",
    enableResin: true,
    enableTalentDomains: true,
    enableWeaponDomains: true,
    enableWorldBosses: true,
    enableGather: true,
    enableFight: true,
    enableRepoFallback: true,
    skipLegendRoutes: false,
    miningPartyName: "",
    combatPartyName: "",
    preCombatFoods: "",
    gatherPartyName: "",
    combatStrategyPath: "",
    domainRoundNum: 0,
    bossRunCount: 1,
    fallbackMode: "skip",
    fallbackDomainName: "",
    leylineCountry: "蒙德",
    leylineType: "藏金之花",
    maxGatherRoutes: 10,
    maxFightRoutes: 10,
    maxRunMinutes: 60
});

// 文本统一去除首尾空白；缺省或空白恢复默认值，不把数组、对象转换成错误文本。
function readText(source, name) {
    const value = source[name];
    if (value === undefined || value === null) {
        return DEFAULT_CONFIG[name];
    }
    if (typeof value !== "string" && typeof value !== "number") {
        throw new Error(`配置 ${name} 必须是文本。`);
    }
    const text = String(value).trim();
    return text === "" ? DEFAULT_CONFIG[name] : text;
}

// 勾选框兼容布尔值、字符串和数字形式，避免把字符串 false 误判为启用。
function readBoolean(source, name) {
    const value = source[name];
    if (value === undefined || value === null) {
        return DEFAULT_CONFIG[name];
    }
    const normalized = typeof value === "string" ? value.trim().toLowerCase() : value;
    if (normalized === "") {
        return DEFAULT_CONFIG[name];
    }
    if (normalized === true || normalized === "true" || normalized === 1 || normalized === "1") {
        return true;
    }
    if (normalized === false || normalized === "false" || normalized === 0 || normalized === "0") {
        return false;
    }
    throw new Error(`配置 ${name} 必须是布尔值 true 或 false。`);
}

// 次数、路线数和分钟数只接受十进制整数，并限制在宿主的有符号 32 位整数范围内。
function readInteger(source, name, minimum) {
    const value = source[name];
    if (value === undefined || value === null || (typeof value === "string" && value.trim() === "")) {
        return DEFAULT_CONFIG[name];
    }
    if ((typeof value !== "string" && typeof value !== "number") ||
        (typeof value === "string" && !/^\d+$/.test(value.trim()))) {
        throw new Error(`配置 ${name} 必须是十进制整数。`);
    }
    const number = Number(value);
    if (!Number.isSafeInteger(number) || number < minimum || number > 2147483647) {
        throw new Error(`配置 ${name} 必须是 ${minimum} 至 2147483647 之间的整数。`);
    }
    return number;
}

// 路线上限统一将不限量选项转为 -1，其他值沿用非负整数校验，非法值恢复默认上限。
function readRouteLimit(source, name) {
    const value = source[name];
    const normalized = typeof value === "string" ? value.trim() : value;
    if (["不限制", "不限制（全部采集）", "不限制（全部讨伐）", "all", "-1", -1].includes(normalized)) {
        return -1;
    }
    try {
        return readInteger(source, name, 0);
    } catch (_) {
        return DEFAULT_CONFIG[name];
    }
}

// 自动估算保留内部标记，其余次数沿用数字字符串的整数校验。
function readRunCount(source, name, minimum) {
    const value = readText(source, name);
    return value === "按缺口自动估算" || value === "auto" ? "auto" : readInteger(source, name, minimum);
}

// 地址限定为清单已声明的本机 HTTP 服务，删除末尾斜杠并检查端口，避免拼接出双斜杠。
function readBaseUrl(source) {
    const value = readText(source, "abgiBaseUrl").replace(/\/+$/, "");
    const match = /^http:\/\/(127\.0\.0\.1|localhost):(\d{1,5})$/i.exec(value);
    if (!match || Number(match[2]) < 1 || Number(match[2]) > 65535) {
        throw new Error("配置 abgiBaseUrl 必须是 http://127.0.0.1:端口 或 http://localhost:端口，端口范围为 1 至 65535。");
    }
    return `http://${match[1].toLowerCase()}:${Number(match[2])}`;
}

// 下拉框的默认提示值统一转换为内部空值，避免被当作实际账号、队伍或策略。
const SENTINEL_AUTO_UID = "自动选择最新快照";
const SENTINEL_CURRENT_PARTY = "使用当前队伍";
const SENTINEL_DEFAULT_STRATEGY = "使用 BetterGI 默认策略";
const SENTINEL_NO_DOMAIN = "不使用";

const FALLBACK_MODE_MAP = Object.freeze({
    "跳过": "skip",
    "skip": "skip",
    "指定秘境": "domain",
    "domain": "domain",
    "地脉": "leyline",
    "leyline": "leyline"
});

// 仅从 BetterGI 注入的全局设置读取配置，每次调用重新转换，不依赖其他运行环境的接口。
export function loadConfig() {
    const source = typeof settings === "undefined" || settings === null ? {} : settings;
    if (typeof source !== "object" || Array.isArray(source)) {
        throw new Error("BetterGI 全局 settings 必须是配置对象。");
    }

    const rawUid = readText(source, "targetUid");
    const targetUid = rawUid === SENTINEL_AUTO_UID ? "" : rawUid;
    // 使用当前队伍时不向调度器传递队名，已选择的实际队伍名称保持原值。
    const rawCombatParty = readText(source, "combatPartyName");
    const combatPartyName = rawCombatParty === SENTINEL_CURRENT_PARTY ? "" : rawCombatParty;
    const rawGatherParty = readText(source, "gatherPartyName");
    const gatherPartyName = rawGatherParty === SENTINEL_CURRENT_PARTY ? "" : rawGatherParty;
    const rawStrategy = readText(source, "combatStrategyPath");
    const combatStrategyPath = rawStrategy === SENTINEL_DEFAULT_STRATEGY ? "" : rawStrategy;
    const rawFallbackMode = readText(source, "fallbackMode");
    const fallbackMode = FALLBACK_MODE_MAP[rawFallbackMode] || "";
    const rawFallbackDomain = readText(source, "fallbackDomainName");
    const fallbackDomainName = rawFallbackDomain === SENTINEL_NO_DOMAIN ? "" : rawFallbackDomain;
    // 智能地脉使用内部自动标记，具体花种由当日计划推荐。
    const rawLeylineType = readText(source, "leylineType");
    const leylineType = rawLeylineType === "智能选择" ? "auto" : rawLeylineType;

    // 返回字段与配置界面一一对应，UID 保留为字符串，避免数字转换丢失账号标识。
    const config = {
        abgiBaseUrl: readBaseUrl(source),
        abgiApiKey: readText(source, "abgiApiKey"),
        targetUid,
        enableResin: readBoolean(source, "enableResin"),
        enableTalentDomains: readBoolean(source, "enableTalentDomains"),
        enableWeaponDomains: readBoolean(source, "enableWeaponDomains"),
        enableWorldBosses: readBoolean(source, "enableWorldBosses"),
        enableGather: readBoolean(source, "enableGather"),
        enableFight: readBoolean(source, "enableFight"),
        enableRepoFallback: readBoolean(source, "enableRepoFallback"),
        skipLegendRoutes: readBoolean(source, "skipLegendRoutes"),
        miningPartyName: source.miningPartyName == null ? "" : String(source.miningPartyName).trim(),
        combatPartyName,
        // 食物配置允许空字符串表示不执行战斗前食用。
        gatherPartyName,
        combatStrategyPath,
        preCombatFoods: readText(source, "preCombatFoods"),
        domainRoundNum: readRunCount(source, "domainRoundNum", 0),
        bossRunCount: readRunCount(source, "bossRunCount", 1),
        fallbackMode,
        fallbackDomainName,
        leylineCountry: readText(source, "leylineCountry"),
        leylineType,
        maxGatherRoutes: readRouteLimit(source, "maxGatherRoutes"),
        maxFightRoutes: readRouteLimit(source, "maxFightRoutes"),
        maxRunMinutes: readInteger(source, "maxRunMinutes", 1)
    };

    // 提前报告账号、兜底模式和地脉类型错误，避免任务执行后才发现无效目标。
    if (config.targetUid !== "" && !/^\d+$/.test(config.targetUid)) {
        throw new Error("配置 targetUid 只能填写数字，或选择自动选择最新快照。");
    }
    if (!["skip", "domain", "leyline"].includes(config.fallbackMode)) {
        throw new Error("配置 fallbackMode 只能是 跳过、指定秘境 或 地脉。");
    }
    if (config.fallbackMode === "domain" && config.fallbackDomainName === "") {
        throw new Error("选择“指定秘境”兜底模式时必须选择兜底秘境名称。");
    }
    if (!["藏金之花", "启示之花", "auto"].includes(config.leylineType)) {
        throw new Error("配置 leylineType 只能是藏金之花、启示之花或智能选择。");
    }
    return config;
}
