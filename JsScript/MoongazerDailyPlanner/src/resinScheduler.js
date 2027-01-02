import { ensurePreCombatFoods } from "./foodBuff.js";

// 将宿主返回值分为明确成功、明确失败和未知，原生任务无返回值时不推断材料收益。
function readTaskResult(value) {
    if (value === true || (value && value.success === true)) {
        return { status: "succeeded", message: "宿主报告执行成功" };
    }
    if (value === false || (value && value.success === false)) {
        return { status: "failed", message: String(value && value.message || "宿主报告执行失败") };
    }
    return { status: "unknown", message: "任务调用已返回，宿主未提供明确结果" };
}

// 次数只接受有限非负整数；零表示禁用，避免把配置错误转换成无限刷取。
function readCount(value, fallback) {
    const count = Number(value === undefined || value === null || value === "" ? fallback : value);
    if (!Number.isSafeInteger(count) || count < 0) {
        throw new Error("任务次数必须是非负整数");
    }
    return count;
}

// 每个排队任务单独保留结果，汇总数量表示调度任务数，不代表材料数量或消耗树脂。
function recordTask(stats, detail) {
    stats[detail.status] += 1;
    stats.details.push(detail);
    if (detail.status === "failed") {
        log.error("体力任务 {name}：{message}", detail.name, detail.message);
    } else {
        log.info("体力任务 {name}：{message}", detail.name, detail.message);
    }
}

// 把计划材料及归属复制到体力结果，兜底任务没有对应养成材料时保留原结果结构。
function attachPlannedMaterial(detail, plannedEntry) {
    if (!plannedEntry || plannedEntry.fallback === true) return detail;
    if (plannedEntry.materialKey !== undefined) detail.materialKey = plannedEntry.materialKey;
    if (plannedEntry.materialName !== undefined) detail.materialName = plannedEntry.materialName;
    detail.owners = Array.isArray(plannedEntry.owners) ? plannedEntry.owners.slice() : [];
    return detail;
}

// 中止发生在任务开始前时也保留当前计划材料，供最终报告区分未执行与未知结果。
function recordInterruptedTask(stats, detail) {
    stats.details.push(detail);
    log.info("体力任务 {name}：{message}", detail.name, detail.message);
}

// 检查与停止按钮联动的取消令牌和全局绝对截止时间，只在可继续时发起下一次宿主操作。
function canContinue(ct, deadlineMs, stats) {
    stats.cancelled = !!ct.isCancellationRequested;
    stats.timedOut = Date.now() >= deadlineMs;
    return !stats.cancelled && !stats.timedOut;
}

// 策略路径不区分 .txt 与 .json；保留完整路径，为文件名及相对子目录补齐战斗策略目录。
function normalizeCombatStrategyPath(rawPath) {
    const trimmed = String(rawPath || "").trim();
    if (!trimmed) return "";
    const relativePath = trimmed.replace(/\\/g, "/").replace(/^(?:\.\/)+/, "");
    if (/^User\/AutoFight\//i.test(relativePath) || /^[\\/]/.test(trimmed) || trimmed.includes(":")) {
        return trimmed;
    }
    return "User/AutoFight/" + relativePath;
}

// 从计划条目读取实际宿主参数；仅空队列生成兜底任务，不会用兜底替换失败任务。
function describeTask(task, config, plan) {
    if (!task || typeof task !== "object") {
        throw new Error("体力计划条目必须是对象");
    }
    const rawType = String(task.kind || task.type || "").trim().toLowerCase();
    const type = rawType === "worldboss" ? "boss" : rawType;
    if (type === "domain") {
        const name = String(task.domainName || task.name || "").trim();
        if (!name) {
            throw new Error("秘境任务缺少 domainName");
        }
        // 自动轮数按每轮两个材料估算，无缺口的兜底秘境沿用零轮（刷至树脂耗尽）。
        const defaultRounds = config.domainRoundNum === "auto"
            ? (task.missing == null ? 0 : Math.max(1, Math.ceil(Number(task.missing) / 2)))
            : (config.domainRoundNum !== undefined ? config.domainRoundNum : (config.domainRounds !== undefined ? config.domainRounds : 1));
        const partyName = String(task.partyName === undefined ? (config.combatPartyName || config.domainParty || "") : task.partyName).trim();
        const rawStrategy = normalizeCombatStrategyPath(task.combatStrategyPath || config.combatStrategyPath || "");
        const combatStrategyPath = partyName ? rawStrategy : "";
        return {
            type,
            name,
            count: readCount(task.rounds === undefined ? task.count : task.rounds, defaultRounds),
            partyName,
            combatStrategyPath,
            ignoredStrategy: !partyName && rawStrategy ? rawStrategy : ""
        };
    }
    if (type === "boss") {
        const name = String(task.bossName || task.name || "").trim();
        if (!name) {
            throw new Error("Boss 任务缺少 bossName");
        }
        // 世界首领按每次保底两个材料估算，无缺口信息时保留单次回退。
        const defaultRuns = config.bossRunCount === "auto"
            ? (task.missing == null ? 1 : Math.max(1, Math.ceil(Number(task.missing) / 2)))
            : (config.bossRunCount !== undefined ? config.bossRunCount : (config.bossRuns !== undefined ? config.bossRuns : 1));
        const partyName = String(task.partyName === undefined ? (config.combatPartyName || config.bossParty || "") : task.partyName).trim();
        const rawStrategy = normalizeCombatStrategyPath(task.combatStrategyPath || config.combatStrategyPath || "");
        const combatStrategyPath = partyName ? rawStrategy : "";
        return {
            type,
            name,
            count: readCount(task.count === undefined ? task.rounds : task.count, defaultRuns),
            partyName,
            combatStrategyPath,
            ignoredStrategy: !partyName && rawStrategy ? rawStrategy : ""
        };
    }
    if (type === "leyline" && task.fallback === true) {
        // 智能选择优先采纳养成计划推荐，旧计划缺少推荐时默认藏金之花。
        const leylineType = config.leylineType === "auto" ? (plan.recommendedLeyline || "藏金之花") : config.leylineType;
        return {
            type,
            name: String(leylineType || "藏金之花").trim(),
            count: readCount(config.leylineCount, 1),
            country: String(config.leylineCountry || "蒙德").trim(),
            partyName: String(config.leylineParty || config.combatPartyName || config.domainParty || "").trim()
        };
    }
    throw new Error("不支持的体力任务类型：" + (type || "未填写"));
}

// 队伍名称留空时沿用当前队伍；切换失败立即阻止该任务，避免在错误队伍下进入战斗。
async function prepareParty(partyName, ct, deadlineMs, stats) {
    if (!canContinue(ct, deadlineMs, stats)) {
        return false;
    }
    if (!partyName) {
        return true;
    }
    const switched = await genshin.switchParty(partyName);
    if (!canContinue(ct, deadlineMs, stats)) {
        return false;
    }
    await sleep(1000);
    if (!canContinue(ct, deadlineMs, stats)) {
        return false;
    }
    if (switched === false) {
        throw new Error("切换队伍失败：" + partyName);
    }
    return true;
}

// 只使用 BetterGI 原生任务执行秘境、世界 Boss 和地脉，次数始终显式有限。
async function dispatchResinTask(task) {
    if (task.type === "domain") {
        const param = new AutoDomainParam(task.count, task.combatStrategyPath);
        param.domainName = task.name;
        if (task.partyName) {
            param.partyName = task.partyName;
        }
        return await dispatcher.runAutoDomainTask(param);
    }
    if (task.type === "boss") {
        // 无参构造沿用宿主默认策略，首领名称通过独立属性设置。
        const param = new AutoBossParam();
        param.bossName = task.name;
        param.specifyRunCount = true;
        param.runCount = task.count;
        if (task.partyName) {
            param.teamName = task.partyName;
        }
        if (task.combatStrategyPath) {
            param.combatStrategyPath = task.combatStrategyPath;
        }
        return await dispatcher.runAutoBossTask(param);
    }
    const param = new AutoLeyLineOutcropParam(task.count, task.country, task.name);
    param.useFragileResin = false;
    return await dispatcher.runAutoLeyLineOutcropTask(param);
}

// 按计划原有顺序调度体力任务，截止时间为 Unix 毫秒时间戳；宿主任务返回后再次检查停止状态。
export async function runResinTasks(plan, config, ct, deadlineMs, refreshPlan, fetchResinStatus) {
    config = config || {};
    ct = ct || dispatcher.getLinkedCancellationToken();
    deadlineMs = deadlineMs === undefined ? Date.now() + 30 * 60 * 1000 : Number(deadlineMs);
    if (!Number.isFinite(deadlineMs)) {
        throw new Error("体力调度截止时间必须是有限毫秒时间戳");
    }
    if (!plan || !Array.isArray(plan.resinQueue)) {
        throw new Error("体力计划缺少有效的 resinQueue，已停止调度");
    }
    const stats = {
        attempted: 0,
        succeeded: 0,
        failed: 0,
        unknown: 0,
        skipped: 0,
        cancelled: false,
        timedOut: false,
        fallback: false,
        details: []
    };
    let queue = filterResinQueue(plan.resinQueue, config);
    const satisfiedMaterialKeys = new Set();
    // 仅在本次树脂调度内按名称记录使用时间。
    const foodUsedAt = new Map();

    // 仅在真实计划任务后刷新当前材料；ABGI 暂不可用时不影响剩余调度。
    async function refreshMaterialNeed(entry, task) {
        const plannedKeys = getMaterialKeys(entry);
        if (typeof refreshPlan !== "function" || stats.fallback || !entry
            || entry.fallback === true || plannedKeys.length === 0) {
            return;
        }
        try {
            const latest = await refreshPlan();
            if (!latest || !Array.isArray(latest.resinQueue)) {
                return;
            }
            const stillMissing = new Set();
            for (const item of latest.resinQueue) {
                if (Number(item?.missing) <= 0) continue;
                for (const key of getMaterialKeys(item)) stillMissing.add(key);
            }
            for (const materialKey of plannedKeys) {
                if (!stillMissing.has(materialKey)) {
                    satisfiedMaterialKeys.add(materialKey);
                    log.info("材料 {name} 已满足需求，跳过后续同材料体力任务", materialKey);
                }
            }
        } catch (error) {
            log.warn("刷新体力材料需求失败，将继续使用当前队列：{reason}", String(error && error.message || error));
        }
    }

    // 队列为空时才使用配置的兜底方式；未知模式直接报错，不默认消耗树脂。
    if (queue.length === 0 && canContinue(ct, deadlineMs, stats)) {
        const fallbackMode = String(config.fallbackMode || "skip").trim().toLowerCase();
        if (fallbackMode === "skip") {
            recordTask(stats, { type: "fallback", name: "空队列", status: "skipped", message: "体力队列为空，已按配置跳过" });
            return stats;
        }
        stats.fallback = true;
        if (fallbackMode === "domain") {
            queue = [{ type: "domain", domainName: config.fallbackDomainName || config.fallbackDomain, fallback: true }];
        } else if (fallbackMode === "leyline") {
            queue = [{ type: "leyline", fallback: true }];
        } else {
            recordTask(stats, { type: "fallback", name: fallbackMode, status: "failed", message: "未知的体力兜底方式" });
            return stats;
        }
    }

    // 双重检查取消和截止时间，避免停止后继续切队或发起下一项原生战斗任务。
    for (let index = 0; index < queue.length && !ct.isCancellationRequested && Date.now() < deadlineMs; index += 1) {
        const plannedEntry = queue[index];
        const materialKeys = getMaterialKeys(plannedEntry);
        if (!stats.fallback && plannedEntry && plannedEntry.fallback !== true
            && materialKeys.length > 0 && materialKeys.every(key => satisfiedMaterialKeys.has(key))) {
            recordTask(stats, attachPlannedMaterial({
                type: String(plannedEntry.kind || plannedEntry.type || "resin"),
                name: String(plannedEntry.materialName || plannedEntry.name || (index + 1) + " 项"),
                status: "skipped",
                message: "同材料需求已满足，跳过后续任务"
            }, plannedEntry));
            continue;
        }
        let task;
        try {
            task = describeTask(plannedEntry, config, plan);
        } catch (error) {
            recordTask(stats, attachPlannedMaterial({
                type: String(queue[index] && queue[index].type || "invalid"),
                name: "第 " + (index + 1) + " 项",
                status: "skipped",
                message: "配置无效，已跳过：" + String(error && error.message || error)
            }, plannedEntry));
            continue;
        }
        if (task.count === 0 && task.type !== "domain") {
            recordTask(stats, attachPlannedMaterial({ type: task.type, name: task.name, status: "skipped", message: "次数配置为零，已跳过" }, plannedEntry));
            continue;
        }
        try {
            // 每次发起战斗前查询望月最新树脂；查询失败时保留默认调度流程。
            if (typeof fetchResinStatus === "function") {
                let resinStatus;
                try {
                    resinStatus = await fetchResinStatus();
                } catch (error) {
                    log.warn("读取望月树脂状态失败，将按默认流程继续：{reason}", String(error && error.message || error));
                    resinStatus = { known: false };
                }
                if (!canContinue(ct, deadlineMs, stats)) {
                    recordInterruptedTask(stats, attachPlannedMaterial({
                        type: task.type,
                        name: task.name,
                        status: "interrupted",
                        message: stats.cancelled ? "任务已取消，未开始执行" : "已到截止时间，未开始执行"
                    }, plannedEntry));
                    break;
                }
                if (resinStatus && resinStatus.known === true) {
                    const isDomainOrLeyline = task.type === "domain" || task.type === "leyline";
                    const resinInsufficient = isDomainOrLeyline
                        && resinStatus.originalResin < 20 && resinStatus.condensedResin < 1;
                    const bossResinInsufficient = task.type === "boss" && resinStatus.originalResin < 40;
                    if (resinInsufficient || bossResinInsufficient) {
                        const message = bossResinInsufficient ? "原粹树脂不足 40，已跳过" : "树脂不足，已跳过";
                        recordTask(stats, attachPlannedMaterial({ type: task.type, name: task.name, count: task.count, status: "skipped", message }, plannedEntry));
                        continue;
                    }
                } else if (resinStatus && resinStatus.known === false) {
                    log.info("未获取到望月树脂数值，按默认流程继续");
                }
            }
            // 仅在树脂检查通过且即将执行秘境或 Boss 战斗时处理配置食物。
            if (task.type === "domain" || task.type === "boss") {
                await ensurePreCombatFoods(config, ct, foodUsedAt);
            }
            if (!await prepareParty(task.partyName, ct, deadlineMs, stats)) {
                recordInterruptedTask(stats, attachPlannedMaterial({
                    type: task.type,
                    name: task.name,
                    status: "interrupted",
                    message: stats.cancelled ? "任务已取消，未开始执行" : "已到截止时间，未开始执行"
                }, plannedEntry));
                break;
            }
            if (!canContinue(ct, deadlineMs, stats)) {
                recordInterruptedTask(stats, attachPlannedMaterial({
                    type: task.type,
                    name: task.name,
                    status: "interrupted",
                    message: stats.cancelled ? "任务已取消，未开始执行" : "已到截止时间，未开始执行"
                }, plannedEntry));
                break;
            }
            if (task.ignoredStrategy) {
                log.info("未填写脚本战斗队伍，{name} 将交由 BetterGI 自动匹配队伍与策略（忽略脚本策略 {strategy}）", task.name, task.ignoredStrategy);
            }
            stats.attempted += 1;
            log.info("开始体力任务 {name}，计划次数 {count}", task.name, task.count);
            const value = await dispatchResinTask(task);
            const result = readTaskResult(value);
            recordTask(stats, attachPlannedMaterial({ type: task.type, name: task.name, count: task.count, status: result.status, message: result.message }, plannedEntry));
            await refreshMaterialNeed(plannedEntry, task);
            if (!canContinue(ct, deadlineMs, stats)) {
                break;
            }
        } catch (error) {
            if (!canContinue(ct, deadlineMs, stats)) {
                recordInterruptedTask(stats, attachPlannedMaterial({
                    type: task.type,
                    name: task.name,
                    status: "interrupted",
                    message: stats.cancelled ? "任务已取消，结果未确认" : "已到截止时间，结果未确认"
                }, plannedEntry));
                break;
            }
            recordTask(stats, attachPlannedMaterial({ type: task.type, name: task.name, status: "failed", message: String(error && error.message || error) }, plannedEntry));
        }
    }
    canContinue(ct, deadlineMs, stats);
    return stats;
}

// 统一读取合并队列或旧版单材料条目的 key 列表。
function getMaterialKeys(entry) {
    if (!entry) return [];
    const keys = Array.isArray(entry.materialKeys) ? entry.materialKeys : [entry.materialKey];
    return [...new Set(keys.filter(key => key !== undefined && key !== null).map(String))];
}

// 按总开关和三类子开关筛选树脂队列，供空队列兜底逻辑使用。
export function filterResinQueue(queue, config) {
    return (Array.isArray(queue) ? queue : []).filter(item => {
        if (item?.resinCategory === "talentDomain") return config?.enableTalentDomains !== false;
        if (item?.resinCategory === "weaponDomain") return config?.enableWeaponDomains !== false;
        if (item?.kind === "worldBoss" || item?.resinCategory === "worldBoss") return config?.enableWorldBosses !== false;
        return true;
    });
}
