// 静态养成数据仅在首次生成每日计划时从脚本目录读取并缓存。
let cachedData;
let cachedRouteMaps;

function getData() {
    if (cachedData === undefined) {
        cachedData = JSON.parse(file.readTextSync("data/moongazer-data.json"));
    }
    return cachedData;
}

function readOptionalJson(path) {
    try {
        const text = file.readTextSync(path);
        return text ? JSON.parse(text) : {};
    } catch (_) {
        return {};
    }
}

function getRouteMaps() {
    if (cachedRouteMaps === undefined) {
        cachedRouteMaps = {
            specialty: readOptionalJson("data/specialty-route-map.json"),
            monster: readOptionalJson("data/monster-route-map.json")
        };
    }
    return cachedRouteMaps;
}

function mergeAliases(...lists) {
    const out = [];
    const seen = new Set();
    for (const list of lists) {
        if (!Array.isArray(list)) continue;
        for (const item of list) {
            if (typeof item !== "string") continue;
            const trimmed = item.trim();
            if (trimmed && !seen.has(trimmed)) {
                seen.add(trimmed);
                out.push(trimmed);
            }
        }
    }
    return out;
}

// 按北京时间（UTC+8）凌晨 04:00 换日偏移计算游戏内星期（0=周日 .. 6=周六）。
function computeGameWeekday(nowMs) {
    const shifted = new Date(nowMs - 4 * 3600 * 1000 + 8 * 3600 * 1000);
    return shifted.getUTCDay();
}

// 判断秘境材料分组在指定游戏日是否开放（周日全开放，否则按 3 天轮换）。
function isOpenOnDay(group, weekday) {
    if (group === undefined || group === null) {
        return false;
    }
    if (weekday === 0) {
        return true;
    }
    return ((weekday - 1) % 3) === group;
}

// 解析 GOOD 导出的材料库存，过滤无效或负数条目。
function buildBagMap(goodExport) {
    const bag = new Map();
    const materials = goodExport && typeof goodExport.materials === "object" && !Array.isArray(goodExport.materials)
        ? goodExport.materials
        : {};
    for (const [key, value] of Object.entries(materials)) {
        const count = Number(value);
        if (Number.isFinite(count) && count > 0) {
            bag.set(key, Math.floor(count));
        }
    }
    return bag;
}

// 解析 GOOD 导出的角色与武器列表，用于匹配目标当前的突破与天赋进度。
function indexAccountItems(goodExport) {
    const charMap = new Map();
    const chars = Array.isArray(goodExport && goodExport.characters) ? goodExport.characters : [];
    for (const item of chars) {
        if (!item || typeof item.key !== "string") {
            continue;
        }
        const talent = item.talent && typeof item.talent === "object" ? item.talent : {};
        charMap.set(item.key, {
            level: Number(item.level) || 1,
            phase: Number(item.ascension) || 0,
            talents: {
                auto: Number(talent.auto) || 1,
                skill: Number(talent.skill) || 1,
                burst: Number(talent.burst) || 1
            }
        });
    }

    const weapons = [];
    const rawWeapons = Array.isArray(goodExport && goodExport.weapons) ? goodExport.weapons : [];
    for (const item of rawWeapons) {
        if (!item || typeof item.key !== "string") {
            continue;
        }
        weapons.push({
            key: item.key,
            level: Number(item.level) || 1,
            rarity: Number(item.rarity) || 0,
            phase: Number(item.ascension) || 0,
            location: item.location || "",
            guid: typeof item.gi_guid === "string" ? item.gi_guid : (typeof item.guid === "string" ? item.guid : "")
        });
    }
    return { charMap, weapons };
}

// 匹配武器快照：优先按 gi_guid，其次按 key + wielder + copy 序号。
function findWeaponSnapshot(weapons, goal) {
    if (goal.guid) {
        const byGuid = weapons.find(w => w.guid && w.guid === goal.guid);
        if (byGuid) {
            return byGuid;
        }
    }
    const sameKey = weapons.filter(w => w.key === goal.key);
    if (sameKey.length === 0) {
        return null;
    }
    if (goal.wielder) {
        const byWielder = sameKey.filter(w => w.location === goal.wielder);
        if (byWielder.length > 0) {
            const idx = Number.isInteger(goal.copy) ? goal.copy : 0;
            return byWielder[idx] || byWielder[0];
        }
    }
    const idx = Number.isInteger(goal.copy) ? goal.copy : 0;
    return sameKey[idx] || sameKey[0];
}

// 按目标类型解析材料归属，武器优先使用账号快照中实际装备者。
function resolveGoalOwnerName(goal, data, indexed) {
    // 自定义目标直接使用规划中填写的名称。
    if (goal.kind === "custom") {
        return (goal.name && String(goal.name).trim()) || "自定义角色";
    }
    if (goal.kind === "customWeapon") {
        return (goal.name && String(goal.name).trim()) || "自定义武器";
    }
    if (goal.kind === "character") {
        return data.characterNames?.[goal.key] || goal.key;
    }
    if (goal.kind === "weapon") {
        const location = findWeaponSnapshot(indexed.weapons, goal)?.location || "";
        if (location) {
            return (data.characterNames?.[location] || location) + "的武器";
        }
        return "武器:" + goal.key;
    }
    return goal.key || "未知目标";
}

// 用系列末项匹配所选槽位，保留摩拉、智识之冕等固定材料和未确定的占位符。
function mapCustomCosts(goal, data, costs) {
    const weapon = goal.kind === "customWeapon";
    const families = weapon ? data.weaponFamilies : data.families;
    const slots = weapon ? ["weapon", "elite", "common"] : ["common", "specialty", "boss", "gem", "book", "weekly"];
    const selected = {};
    for (const slot of slots) {
        const key = goal.slots?.[slot];
        if (key) selected[slot] = families?.[slot]?.find(family => family[family.length - 1] === key);
    }

    // 同一系列按成本表中的阶数取材，缺失时沿用望月的未知标记。
    return (costs || []).map(cost => Object.fromEntries(Object.entries(cost).map(([token, count]) => {
        const [slot, tier] = token.split(":");
        if (!slots.includes(slot)) return [token, count];
        const material = selected[slot]?.[Number(tier)] ?? (weapon ? `?w-${token}` : `?${token}`);
        return [material, count];
    })));
}

// 缺口和升级检查共用角色起点与成本表，自定义角色始终从初始状态起算。
function resolveCharacterPlan(goal, data, indexed) {
    const start = { level: 1, phase: 0, talents: { auto: 1, skill: 1, burst: 1 } };
    if (goal.kind === "custom") {
        const talent = mapCustomCosts(goal, data, data.customCosts?.talent);
        return {
            current: start,
            ascTable: mapCustomCosts(goal, data, data.customCosts?.ascension),
            talentTables: [talent, talent, talent]
        };
    }

    // 已收录角色按账号进度及各自的天赋表计算。
    const meta = data.characters?.[goal.key];
    if (!meta) return null;
    return {
        current: indexed.charMap.get(goal.key) || start,
        ascTable: data.costs?.[meta.ascension],
        talentTables: (meta.talents || []).map(key => data.costs?.[key])
    };
}

// 未选槽位不生成每日材料缺口。
function addNeed(needMap, costObj) {
    if (!costObj || typeof costObj !== "object") {
        return;
    }
    for (const [key, rawCount] of Object.entries(costObj)) {
        if (key.startsWith("?")) continue;
        const count = Number(rawCount) || 0;
        if (count > 0) {
            needMap.set(key, (needMap.get(key) || 0) + count);
        }
    }
}

// 累计等级区间的经验及升级摩拉，经验以虚拟材料记录，不混入采集目标。
function addLevelNeed(needMap, expTable, fromLevel, toLevel, kind) {
    const from = Math.max(1, Number(fromLevel) || 1);
    const to = Math.min(Number(toLevel) || 1, (expTable || []).length + 1);
    let exp = 0;
    for (let level = from; level < to; level++) {
        exp += Number(expTable[level - 1]) || 0;
    }
    if (exp > 0) {
        addNeed(needMap, { ["exp:" + kind]: exp, Mora: Math.ceil(exp * (kind === "character" ? 0.2 : 0.1)) });
    }
}

// 精简资料未携带武器星级时，以整套突破摩拉费用匹配对应星级成本表。
function resolveWeaponRarity(goal, data, current, ascTable) {
    const rarity = goal.rarity || current?.rarity;
    if (data.weaponExp?.[rarity]) return rarity;
    return Object.keys(data.customWeaponCosts || {}).find(key => {
        const costs = data.customWeaponCosts[key];
        return ascTable?.length === costs.length
            && costs.every((cost, index) => (cost.Mora || 0) === (ascTable[index]?.Mora || 0));
    });
}

// 计算单个生效目标的材料、摩拉与角色或武器经验总需求。
function computeGoalNeed(goal, data, indexed) {
    const needMap = new Map();
    if (!goal || typeof goal !== "object" || goal.off === true) {
        return needMap;
    }

    if (goal.kind === "character" || goal.kind === "custom") {
        const plan = resolveCharacterPlan(goal, data, indexed);
        if (!plan || !goal.to?.stage) {
            return needMap;
        }
        const { current, ascTable, talentTables } = plan;
        // 角色升级按账号当前等级起算，自定义角色从一级起算。
        addLevelNeed(needMap, data.characterExp, current.level, goal.to.stage.level, "character");
        const toPhase = Number(goal.to.stage.phase) || 0;
        for (let phase = current.phase + 1; phase <= toPhase; phase++) {
            addNeed(needMap, ascTable && ascTable[phase - 1]);
        }

        const toTalents = goal.to.talents || {};
        const talentKeys = ["auto", "skill", "burst"];
        talentKeys.forEach((tKey, idx) => {
            const targetLv = Number(toTalents[tKey]) || 0;
            const curLv = current.talents[tKey] || 1;
            const tTable = talentTables[idx];
            for (let lv = curLv + 1; lv <= targetLv; lv++) {
                addNeed(needMap, tTable && tTable[lv - 2]);
            }
        });
        return needMap;
    }

    // 自定义武器按星级选表，从阶段零累计到目标阶段。
    if (goal.kind === "customWeapon") {
        const ascTable = mapCustomCosts(goal, data, data.customWeaponCosts?.[goal.rarity]);
        // 自定义武器按所选星级累计升级经验与摩拉。
        addLevelNeed(needMap, data.weaponExp?.[goal.rarity], 1, goal.to?.level, "weapon");
        const toPhase = Number(goal.to?.phase) || 0;
        for (const cost of ascTable.slice(0, Math.max(0, toPhase))) {
            addNeed(needMap, cost);
        }
        return needMap;
    }

    if (goal.kind === "weapon") {
        const meta = data.weapons && data.weapons[goal.key];
        if (!meta || !goal.to) {
            return needMap;
        }
        const current = findWeaponSnapshot(indexed.weapons, goal) || { phase: 0 };
        const ascTable = data.costs && data.costs[meta.ascension];
        // 实际武器沿用已匹配副本的等级，按星级选择经验曲线。
        const rarity = resolveWeaponRarity(goal, data, current, ascTable);
        addLevelNeed(needMap, data.weaponExp?.[rarity], current.level, goal.to.level, "weapon");
        const toPhase = Number(goal.to.phase) || 0;
        for (let phase = current.phase + 1; phase <= toPhase; phase++) {
            addNeed(needMap, ascTable && ascTable[phase - 1]);
        }
        return needMap;
    }

    return needMap;
}

// 递归消耗低阶库存按 3:1 向上合成，返回最终仍缺少的本阶数量。
function consumeWithCombine(key, needed, bag, combineMap) {
    let remaining = needed;
    const direct = bag.get(key) || 0;
    if (direct > 0) {
        const used = Math.min(direct, remaining);
        bag.set(key, direct - used);
        remaining -= used;
    }
    if (remaining <= 0) {
        return 0;
    }

    const lowerKey = combineMap && combineMap[key];
    if (!lowerKey) {
        return remaining;
    }

    // 尽量用下级材料 3 合 1 满足剩余缺口；先把当前可用低阶合成出来再递归。
    const needLower = remaining * 3;
    const lowerMissing = consumeWithCombine(lowerKey, needLower, bag, combineMap);
    const lowerObtained = needLower - lowerMissing;
    const crafted = Math.floor(lowerObtained / 3);
    const remainderLower = lowerObtained % 3;
    if (remainderLower > 0) {
        bag.set(lowerKey, (bag.get(lowerKey) || 0) + remainderLower);
    }
    return remaining - crafted;
}

// 构建材料及其合成链所有低阶中文名列表，用于路线匹配。
function buildAliases(key, data) {
    const aliases = [];
    const seen = new Set();
    let cur = key;
    while (cur && !seen.has(cur)) {
        seen.add(cur);
        const info = data.materials && data.materials[cur];
        if (info && info.name) {
            aliases.push(info.name);
        }
        cur = data.combine && data.combine[cur];
    }
    return aliases;
}

function isGemKey(key, data) {
    if (data.convert && Array.isArray(data.convert.gem)) {
        for (const group of data.convert.gem) {
            if (Array.isArray(group.members) && group.members.includes(key)) {
                return true;
            }
        }
    }
    return /(Sliver|Fragment|Chunk|Gemstone)$/.test(key);
}

function isWeeklyBossKey(key, data) {
    if (data.convert && Array.isArray(data.convert.weekly)) {
        for (const group of data.convert.weekly) {
            if (Array.isArray(group.members) && group.members.includes(key)) {
                return true;
            }
        }
    }
    return false;
}

function isInCombineChain(key, combineMap) {
    if (!combineMap) {
        return false;
    }
    if (Object.prototype.hasOwnProperty.call(combineMap, key)) {
        return true;
    }
    return Object.values(combineMap).includes(key);
}

// 按材料 key 精确识别武器突破与天赋秘境材料，其他秘境材料兼容归入天赋秘境。
function classifyDomainMaterial(key, data) {
    const weaponKeys = new Set((data.weaponFamilies?.weapon || []).flat());
    const talentKeys = new Set((data.families?.book || []).flat());
    if (weaponKeys.has(key)) return "weaponDomain";
    if (talentKeys.has(key) || /^(TeachingsOf|GuideTo|PhilosophiesOf)/.test(key)) return "talentDomain";
    return "talentDomain";
}

// 将同一目标的材料明细聚合，自动轮数使用累计缺口并保留各材料独立库存数。
function mergeResinEntry(queue, entry, dedupeKey) {
    const existing = queue.find(item => item._dedupeKey === dedupeKey);
    const material = { materialKey: entry.materialKey, materialName: entry.materialName, have: entry.have, need: entry.need,
        missing: entry.missing, owners: entry.owners.slice() };
    if (!existing) {
        queue.push({ ...entry, _dedupeKey: dedupeKey, materialKeys: [entry.materialKey], materials: [material] });
        return;
    }
    existing.missing += entry.missing;
    if (!existing.materialKeys.includes(entry.materialKey)) existing.materialKeys.push(entry.materialKey);
    existing.materials.push(material);
    for (const owner of entry.owners) if (!existing.owners.includes(owner)) existing.owners.push(owner);
}

/**
 * 依据望月账号快照与养成规划计算今日秘境、世界 Boss、采集与打怪计划。
 */
export function buildDailyPlan(goodExport, plannerDoc, nowMs = Date.now()) {
    const data = getData();
    const routeMaps = getRouteMaps();
    const weekday = computeGameWeekday(nowMs);
    const bag = buildBagMap(goodExport);
    const indexed = indexAccountItems(goodExport);
    const goals = Array.isArray(plannerDoc && plannerDoc.goals) ? plannerDoc.goals : [];

    // 按目标优先级顺序分配库存并记录每种缺口材料的累计缺口与去重归属。
    const missingMap = new Map();
    const totalNeedMap = new Map();
    // 资源需求独立累计，避免被材料库存分配与合成过程影响。
    const resourceNeed = new Map();
    goals.forEach((goal, priority) => {
        if (!goal || goal.off === true) {
            return;
        }
        const needMap = computeGoalNeed(goal, data, indexed);
        // 先扣减本阶直接库存，再按低阶合成链向上折算，避免低阶被高阶提前抢光。
        const afterDirect = [];
        for (const [key, amount] of needMap.entries()) {
            if (key === "Mora" || key.startsWith("exp:")) {
                resourceNeed.set(key, (resourceNeed.get(key) || 0) + amount);
                continue;
            }
            totalNeedMap.set(key, (totalNeedMap.get(key) || 0) + amount);
            const direct = bag.get(key) || 0;
            const used = Math.min(direct, amount);
            bag.set(key, direct - used);
            const rest = amount - used;
            if (rest > 0) {
                afterDirect.push([key, rest]);
            }
        }
        for (const [key, rest] of afterDirect) {
            const missing = consumeWithCombine(key, rest, bag, data.combine);
            if (missing > 0) {
                const ownerName = resolveGoalOwnerName(goal, data, indexed);
                const prev = missingMap.get(key);
                if (prev) {
                    prev.missing += missing;
                    if (!prev.owners.includes(ownerName)) {
                        prev.owners.push(ownerName);
                    }
                } else {
                    missingMap.set(key, { key, missing, priority, owners: [ownerName] });
                }
            }
        }
    });

    const resinQueue = [];
    const gatherTargets = [];
    const fightTargets = [];
    const unmappedBosses = [];

    const sortedMissing = Array.from(missingMap.values()).sort((a, b) => a.priority - b.priority);
    for (const entry of sortedMissing) {
        const key = entry.key;
        const matInfo = data.materials && data.materials[key];
        const materialName = (matInfo && matInfo.name) || key;
        const need = totalNeedMap.get(key) || entry.missing;
        const have = Math.max(0, need - entry.missing);

        if (key === "CrownOfInsight" || isGemKey(key, data) || isWeeklyBossKey(key, data)) {
            continue;
        }

        // 1. 秘境材料（天赋书 / 武器突破素材）：仅今日开放时入队，未开放不转入采集或打怪。
        const domainName = data.domainByMaterial && data.domainByMaterial[materialName];
        if (domainName || Object.prototype.hasOwnProperty.call(data.openDays || {}, key)) {
            const openGroup = data.openDays ? data.openDays[key] : undefined;
            if (domainName && isOpenOnDay(openGroup, weekday)) {
                const resinCategory = classifyDomainMaterial(key, data);
                const dedupeKey = "domain:" + domainName + ":" + resinCategory;
                    mergeResinEntry(resinQueue, {
                        kind: "domain",
                        resinCategory,
                        name: domainName,
                        materialKey: key,
                        materialName,
                        have,
                        need,
                        missing: entry.missing,
                        owners: entry.owners,
                        priority: entry.priority
                    }, dedupeKey);
            }
            continue;
        }

        // 2. 世界 Boss 材料：映射存在且非空串时加入树脂队列。
        if (data.bossByMaterial && Object.prototype.hasOwnProperty.call(data.bossByMaterial, materialName)) {
            const bossName = data.bossByMaterial[materialName];
            if (typeof bossName === "string" && bossName.trim() !== "") {
                const dedupeKey = "worldBoss:" + bossName;
                    mergeResinEntry(resinQueue, {
                        kind: "worldBoss",
                        resinCategory: "worldBoss",
                        name: bossName,
                        materialKey: key,
                        materialName,
                        have,
                        need,
                        missing: entry.missing,
                        owners: entry.owners,
                        priority: entry.priority
                    }, dedupeKey);
            } else {
                unmappedBosses.push(materialName);
            }
            continue;
        }

        // 3. 怪物掉落材料（属于 3 合 1 合成链）vs 地区特产。
        if (isInCombineChain(key, data.combine)) {
            const mapped = routeMaps.monster && routeMaps.monster[materialName];
            fightTargets.push({
                materialKey: key,
                materialName,
                have,
                need,
                missing: entry.missing,
                owners: entry.owners,
                priority: entry.priority,
                aliases: mergeAliases([materialName], buildAliases(key, data), mapped && mapped.keywords)
            });
        } else {
            const mapped = routeMaps.specialty && routeMaps.specialty[materialName];
            gatherTargets.push({
                materialKey: key,
                materialName,
                have,
                need,
                missing: entry.missing,
                owners: entry.owners,
                priority: entry.priority,
                aliases: mergeAliases([materialName], mapped && mapped.keywords)
            });
        }
    }

    // 周一至周六优先刷取当日开放秘境；同类任务和周日仍沿用养成目标优先级。
    if (weekday !== 0) {
        resinQueue.sort((a, b) => Number(a.kind === "worldBoss") - Number(b.kind === "worldBoss"));
    }

    // 经验书和矿石分别折算，两个经验池不可互用；扣除库存后比较资源总缺口。
    const characterExp = (bag.get("HerosWit") || 0) * 20000
        + (bag.get("AdventurersExperience") || 0) * 5000 + (bag.get("WanderersAdvice") || 0) * 1000;
    const weaponExp = (bag.get("MysticEnhancementOre") || 0) * 10000
        + (bag.get("FineEnhancementOre") || 0) * 2000 + (bag.get("EnhancementOre") || 0) * 400;
    const moraMissing = Math.max(0, (resourceNeed.get("Mora") || 0) - (bag.get("Mora") || 0));
    const expMissing = Math.max(0, (resourceNeed.get("exp:character") || 0) - characterExp)
        + Math.max(0, (resourceNeed.get("exp:weapon") || 0) - weaponExp);
    const recommendedLeyline = expMissing > moraMissing ? "启示之花" : "藏金之花";

    const dayLabels = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
    const parts = [
        `${dayLabels[weekday]}规划：体力任务 ${resinQueue.length} 项`,
        `采集目标 ${gatherTargets.length} 项`,
        `打怪目标 ${fightTargets.length} 项`
    ];
    if (unmappedBosses.length > 0) {
        parts.push(`未映射Boss(${unmappedBosses.join("、")})`);
    }

    return {
        weekday,
        recommendedLeyline,
        resinQueue,
        gatherTargets,
        fightTargets,
        summaryText: parts.join("，")
    };
}

// 只接受有限的非负资源数值，保留零值并将缺失或异常字段标记为未知。
function readResourceCount(value) {
    if ((typeof value !== "number" && typeof value !== "string")
        || (typeof value === "string" && value.trim() === "")) {
        return undefined;
    }
    const count = Number(value);
    return Number.isFinite(count) && count >= 0 ? count : undefined;
}

// 优先使用任务快照推算原粹树脂，并在缺少任务数值时回退到角色快照。
export function extractResinStatus(goodExport, nowMs = Date.now()) {
    const taskResin = goodExport?.gi_tasks?.resin;
    const taskValue = readResourceCount(taskResin?.value);
    const playerValue = readResourceCount(goodExport?.gi_player?.resin);
    const condensedResin = readResourceCount(goodExport?.materials?.CondensedResin) ?? 0;
    let originalResin = taskValue ?? playerValue;

    // 原始 GOOD 时间戳以秒计；同时兼容已转换的毫秒时间戳和毫秒测试时钟。
    const rawNextAt = taskResin?.nextAt;
    const nextAt = typeof rawNextAt === "number" || (typeof rawNextAt === "string" && rawNextAt.trim() !== "")
        ? Number(rawNextAt) : NaN;
    if (taskValue !== undefined && taskValue < 200 && Number.isFinite(nextAt) && Number.isFinite(nowMs)) {
        const nextAtMs = nowMs >= 1e12 && nextAt > 0 && nextAt < 1e11 ? nextAt * 1000 : nextAt;
        const gained = nowMs >= nextAtMs ? 1 + Math.floor((nowMs - nextAtMs) / 480000) : 0;
        originalResin = Math.min(200, taskValue + gained);
    }

    return { known: originalResin !== undefined, originalResin: originalResin ?? 0, condensedResin };
}

// 按两次库存快照的净增长汇总摩拉、天赋书及其余材料，名称优先使用中文目录。
export function summarizeYields(initialExport, finalExport) {
    const data = getData();
    const initialMaterials = initialExport?.materials || {};
    const finalMaterials = finalExport?.materials || {};
    let mora = 0;
    const talentBooks = [];
    const materials = [];
    for (const [key, rawCount] of Object.entries(finalMaterials)) {
        const delta = (readResourceCount(rawCount) ?? 0) - (readResourceCount(initialMaterials[key]) ?? 0);
        if (delta <= 0) continue;
        if (key === "Mora") {
            mora = delta;
            continue;
        }
        const name = data.materials?.[key]?.name || key;
        const inDomain = Boolean(data.domainByMaterial?.[name] || data.domainByMaterial?.[key]);
        const list = inDomain && classifyDomainMaterial(key, data) === "talentDomain" ? talentBooks : materials;
        list.push({ name, count: delta });
    }

    talentBooks.sort((a, b) => b.count - a.count);
    materials.sort((a, b) => b.count - a.count);
    return { mora, talentBooks, materials };
}

// 在库存副本中先预留全部直接材料，再做三合一折算；材料不足时不消耗原库存。
function reserveUpgradeCost(cost, bag, combineMap) {
    if (!cost || typeof cost !== "object" || Array.isArray(cost)) return null;
    const reserved = new Map(bag);
    const afterDirect = [];
    for (const [key, rawCount] of Object.entries(cost)) {
        // 本步包含未知材料时不能确认库存充足。
        if (key.startsWith("?")) return null;
        const count = readResourceCount(rawCount);
        if (count === undefined) return null;
        const direct = reserved.get(key) || 0;
        const used = Math.min(direct, count);
        reserved.set(key, direct - used);
        if (count > used) afterDirect.push([key, count - used]);
    }
    for (const [key, rest] of afterDirect) {
        if (consumeWithCombine(key, rest, reserved, combineMap) > 0) return null;
    }
    return reserved;
}

// 按规划顺序分配可用库存，只报告当前突破条件与全部费用均满足的下一步动作。
export function findReadyUpgrades(goodExport, plannerDoc) {
    const data = getData();
    const indexed = indexAccountItems(goodExport);
    const goals = Array.isArray(plannerDoc?.goals) ? plannerDoc.goals : [];
    const talentKeys = ["auto", "skill", "burst"];
    const talentNames = ["普攻", "战技", "爆发"];
    const upgrades = [];
    let bag = buildBagMap({ materials: goodExport?.materials || {} });

    for (const goal of goals) {
        if (!goal || goal.off === true || (goal.kind !== "character" && goal.kind !== "custom")) continue;
        const plan = resolveCharacterPlan(goal, data, indexed);
        const target = goal.to;
        if (!plan || !target) continue;
        const { current, ascTable, talentTables } = plan;
        const actions = [];

        // 突破只检查紧邻的下一阶段，费用包含摩拉，成功后才提交库存分配。
        if (current.phase < (Number(target.stage?.phase) || 0)) {
            const cost = ascTable?.[current.phase];
            const reserved = reserveUpgradeCost(cost, bag, data.combine);
            if (reserved) {
                bag = reserved;
                actions.push(`可突破 阶段${current.phase}→${current.phase + 1}`);
            }
        }

        // 天赋依次检查普攻、战技和爆发，不将尚未执行的突破当作已达成条件。
        talentKeys.forEach((talent, index) => {
            const currentLv = current.talents[talent];
            const nextLv = currentLv + 1;
            if (currentLv >= (Number(target.talents?.[talent]) || 0)
                || current.phase < (data.talentAscension?.[nextLv - 1] ?? 0)) return;
            const cost = talentTables[index]?.[nextLv - 2];
            const reserved = reserveUpgradeCost(cost, bag, data.combine);
            if (reserved) {
                bag = reserved;
                actions.push(`${talentNames[index]} Lv.${currentLv}→${nextLv}`);
            }
        });

        if (actions.length > 0) {
            upgrades.push({ characterKey: goal.key, characterName: resolveGoalOwnerName(goal, data, indexed), actions });
        }
    }
    return upgrades;
}
