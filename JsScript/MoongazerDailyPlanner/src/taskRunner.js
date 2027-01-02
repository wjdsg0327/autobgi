// 入口编排只依赖配置、ABGI 只读客户端和养成规划器，各阶段复用同一取消令牌。
import { loadConfig } from "./config.js";
import { createAbgiClient } from "./abgiClient.js";
import { buildDailyPlan, extractResinStatus, summarizeYields, findReadyUpgrades } from "./moongazerPlanner.js";
import { loadRouteCooldownStore } from "./routeCooldown.js";
import { runResinTasks } from "./resinScheduler.js";
import { runPathingTasks } from "./pathingScheduler.js";

// 运行时限采用有限分钟数；未提供设置时仍有默认上限，防止遗漏配置后无限运行。
function readRunMinutes(config) {
    const minutes = Number(config.maxRunMinutes === undefined ? 90 : config.maxRunMinutes);
    if (!Number.isFinite(minutes) || minutes <= 0 || minutes > 1440) {
        throw new Error("maxRunMinutes 必须大于 0 且不超过 1440 分钟");
    }
    return minutes;
}

// 将不同接口的返回值归一化为可读摘要，避免把空值当成执行成功。
function countText(stats) {
    if (!stats) return "未启用";
    if (typeof stats.attempted === "number") {
        return "尝试 " + stats.attempted + "，成功 " + stats.succeeded
            + "，失败 " + stats.failed + "，未确认 " + stats.unknown + "，跳过 " + stats.skipped;
    }
    return "成功 " + (stats.executed || 0) + "，失败 " + (stats.failed || 0)
        + "，未确认 " + (stats.unconfirmed || 0) + "，冷却跳过 " + (stats.skippedCooling || 0)
        + (stats.installedFromRepo ? "，仓库安装 " + stats.installedFromRepo : "")
        + "，无路线 " + (stats.unmatched || 0);
}

// 将今日三类规划整理为适合 BetterGI 通知展示的简洁文案。
// 按总树脂开关及秘境、世界首领子开关判断队列条目是否启用。
function isResinEntryEnabled(item, config) {
    if (config?.enableResin === false) return false;
    if (item?.resinCategory === "talentDomain") return config?.enableTalentDomains !== false;
    if (item?.resinCategory === "weaponDomain") return config?.enableWeaponDomains !== false;
    if (item?.kind === "worldBoss" || item?.resinCategory === "worldBoss") return config?.enableWorldBosses !== false;
    return true;
}

function formatPlanNotification(plan, config) {
    // 计划通知按秘境、Boss、采集和讨伐拆列，并在每项后标注养成归属。
    const joinList = (arr, limit = 5) => {
        if (arr.length === 0) return "无";
        return arr.length > limit ? `${arr.slice(0, limit).join("、")} 等${arr.length}项` : arr.join("、");
    };
    const talentItems = (plan.resinQueue || []).filter(item => item.resinCategory === "talentDomain");
    const weaponItems = (plan.resinQueue || []).filter(item => item.resinCategory === "weaponDomain");
    const closedLabel = (items, category) => {
        const closed = config?.enableResin === false
            || (category === "talentDomain" && config?.enableTalentDomains === false)
            || (category === "weaponDomain" && config?.enableWeaponDomains === false)
            || (category === "worldBoss" && config?.enableWorldBosses === false);
        return closed ? `已关闭${items.length ? `（有缺口${items.length}项）` : ""}` : null;
    };
    const formatDomains = (items, category) => closedLabel(items, category) || joinList(items.map(item => `${item.name}${formatOwnerParen(item.owners)}×${item.missing}`));
    const bossItems = (plan.resinQueue || [])
        .filter(item => item.kind === "worldBoss")
        .map(item => `${item.name}${formatOwnerParen(item.owners)}×${item.missing}`);
    const gatherItems = (plan.gatherTargets || [])
        .map(item => `${item.materialName}${formatOwnerParen(item.owners)}缺${item.missing}`);
    const fightItems = (plan.fightTargets || [])
        .map(item => `${item.materialName}${formatOwnerParen(item.owners)}缺${item.missing}`);
    return [
        plan.summaryText || "ABGI每日规划已生成",
        `天赋秘境：${formatDomains(talentItems, "talentDomain")}`,
        `武器秘境：${formatDomains(weaponItems, "weaponDomain")}`,
        `世界首领：${closedLabel((plan.resinQueue || []).filter(item => item.kind === "worldBoss"), "worldBoss") || joinList(bossItems)}`,
        `采集：${joinList(gatherItems)}`,
        `讨伐：${joinList(fightItems)}`
    ].join("\n");
}

// 收益条目使用材料名称与库存增量展示，超出通知上限时折叠其余种类。
function formatYieldItems(items, maxItems = 0) {
    if (!Array.isArray(items) || items.length === 0) return "无";
    const visibleItems = maxItems > 0 ? items.slice(0, maxItems) : items;
    const formattedItems = visibleItems.map(item => item.name + "×" + item.count);
    if (maxItems > 0 && items.length > maxItems) {
        formattedItems.push("等" + (items.length - maxItems) + "种");
    }
    return formattedItems.join("、");
}

// 可升级角色逐项列出已满足材料条件的项目，避免只展示角色名称。
function formatReadyUpgrades(readyUpgrades) {
    if (!Array.isArray(readyUpgrades) || readyUpgrades.length === 0) return "无";
    return readyUpgrades.map(item => item.characterName + "：" + item.actions.join("、")).join("；");
}

// 最多展示两个归属名称，额外归属用数量概括以控制通知长度。
function formatOwnerLabel(owners) {
    if (!Array.isArray(owners) || owners.length === 0) return "";
    const visibleOwners = owners.slice(0, 2);
    const extraCount = owners.length - visibleOwners.length;
    return visibleOwners.join("、") + (extraCount > 0 ? "等" + extraCount + "位" : "");
}

// 有归属时使用中文括号附加角色或武器名称，没有归属时不添加空括号。
function formatOwnerParen(owners) {
    const ownerLabel = formatOwnerLabel(owners);
    return ownerLabel ? "（" + ownerLabel + "）" : "";
}

// 统一判断树脂明细所属类型，兼容调度器使用的 domain、boss 和 worldBoss 值。
function isResinType(item, type) {
    if (type === "domain") return item?.type === "domain";
    if (type === "boss") return item?.type === "boss" || item?.type === "worldBoss";
    return false;
}

// 按秘境或 Boss 展示执行与跳过明细，跳过项使用调度器提供的具体原因。
function formatResinDetailsByType(resin, type, maxItems = 0) {
    const details = (resin?.details || []).filter(item =>
        isResinType(item, type)
        && ["succeeded", "failed", "unknown", "interrupted", "skipped"].includes(item.status)
        && !(item.status === "skipped" && item.name === "空队列"));
    if (details.length === 0) return "无";
    const statusNames = { succeeded: "成功", failed: "失败", unknown: "未确认", interrupted: "中断" };
    const formatted = details.slice(0, maxItems > 0 ? maxItems : details.length).map(item => {
        const taskName = item.name || "未知任务";
        const result = item.status === "skipped" ? (item.message || "已跳过") : statusNames[item.status];
        return taskName + formatOwnerParen(item.owners) + "：" + result;
    });
    if (maxItems > 0 && details.length > maxItems) formatted.push("等" + (details.length - maxItems) + "项");
    return formatted.join("、");
}

// 体力跳过与失败明细单独展示，不折叠日志中的完整清单。
function formatSkippedResin(resin) {
    const details = (resin?.details || [])
        .filter(item => (item.status === "skipped" || item.status === "failed")
            && !(item.status === "skipped" && item.name === "空队列"));
    if (details.length === 0) return "无";
    return details.map(item => (item.name || "未知任务") + formatOwnerParen(item.owners)
        + "：" + (item.message || item.status)).join("、");
}

// 列出调用过路线或因冷却跳过路线的目标，并省略为零的结果项。
function formatPathingDetails(stats, maxItems = 0) {
    const details = (stats?.details || []).filter(item =>
        Number(item.ranRoutes) > 0 || Number(item.skippedCooling) > 0);
    if (details.length === 0) return "无";
    const formatted = details.slice(0, maxItems > 0 ? maxItems : details.length).map(item => {
        const materialName = item.materialName || item.materialKey || "未知材料";
        const ownerTag = formatOwnerParen(item.owners);
        const ranRoutes = Number(item.ranRoutes) || 0;
        const skippedCooling = Number(item.skippedCooling) || 0;
        if (ranRoutes === 0 && skippedCooling > 0) {
            return materialName + ownerTag + "：冷却跳过" + skippedCooling + "条";
        }
        const resultParts = [];
        if (Number(item.succeeded) > 0) resultParts.push("成" + item.succeeded);
        if (Number(item.failed) > 0) resultParts.push("失" + item.failed);
        if (Number(item.unconfirmed) > 0) resultParts.push("未确认" + item.unconfirmed);
        if (skippedCooling > 0) resultParts.push("冷却跳过" + skippedCooling);
        if (Number(item.unmatched) > 0) resultParts.push("无匹配" + item.unmatched);
        return materialName + ownerTag
            + "：跑" + ranRoutes + "条"
            + (resultParts.length > 0 ? "(" + resultParts.join("/") + ")" : "");
    });
    if (maxItems > 0 && details.length > maxItems) formatted.push("等" + (details.length - maxItems) + "项");
    return formatted.join("、");
}

// 汇总最终计划中仍有缺口的体力、采集和打怪目标进度。
function formatRemainingTargets(plan, maxItems = 0, config) {
    const targets = [
        ...(plan.resinQueue || []),
        ...(plan.gatherTargets || []),
        ...(plan.fightTargets || [])
    ].filter(item => Number(item.missing) > 0);
    if (targets.length === 0) return "无";
    const allEntries = targets.flatMap(item => {
        const closed = item.kind === "domain" || item.kind === "worldBoss"
            ? !isResinEntryEnabled(item, config) : false;
        const suffix = closed ? " [已关闭]" : "";
        if (Array.isArray(item.materials) && item.materials.length > 0) {
            return item.materials.map(material => `${material.materialName}${formatOwnerParen(material.owners)}：${material.have ?? 0}/${material.need ?? 0}，缺${material.missing ?? 0}${suffix}`);
        }
        const name = item.materialName || item.name || item.materialKey || "未知材料";
        return [name + formatOwnerParen(item.owners)
            + "：" + (item.have ?? 0) + "/" + (item.need ?? 0) + "，缺" + (item.missing ?? 0) + suffix];
    });
    const visible = maxItems > 0 ? allEntries.slice(0, maxItems) : allEntries;
    if (maxItems > 0 && allEntries.length > maxItems) visible.push("等" + (allEntries.length - maxItems) + "项");
    const formattedTargets = visible;
    return formattedTargets.join("、");
}

// 将执行状态、剩余体力、未完成目标、树脂跳过项与收益整理为总结。
function formatCompletionNotification(plan, resin, gather, fight, yields, readyUpgrades, usedCachedExport, endStatus, elapsedText, resinStatus, isNotification, config) {
    const remainingResin = resinStatus && resinStatus.known
        ? "原粹 " + resinStatus.originalResin + " / 浓缩 " + resinStatus.condensedResin
        : "未知";
    const itemLimit = isNotification ? 5 : 0;
    if (isNotification) {
        // 推送通知保持紧凑并规避敏感/冗长字段，完整明细保留在 log.info 中。
        return [
            "ABGI每日规划结束：" + endStatus + "（耗时 " + elapsedText + "）",
            "剩余体力：" + remainingResin,
            "秘境：" + formatResinDetailsByType(resin, "domain", 4),
            "Boss：" + formatResinDetailsByType(resin, "boss", 4),
            "采集：" + formatPathingDetails(gather, 4),
            "讨伐：" + formatPathingDetails(fight, 4),
            "未满额：" + formatRemainingTargets(plan, 4, config),
            "收获：摩拉 " + yields.mora
                + (yields.talentBooks?.length ? "；天赋书 " + formatYieldItems(yields.talentBooks, itemLimit) : "")
                + (yields.materials?.length ? "；材料 " + formatYieldItems(yields.materials, itemLimit) : ""),
            ...(readyUpgrades?.length ? ["可升级：" + formatReadyUpgrades(readyUpgrades)] : []),
            ...(usedCachedExport ? ["（部分统计使用最近缓存计算）"] : [])
        ].join("\n");
    }
    return [
        "ABGI每日规划结束：" + endStatus,
        "耗时：" + elapsedText,
        "剩余体力：" + remainingResin,
        plan.summaryText || "未提供规划摘要",
        "执行结果：",
        "树脂任务：" + countText(resin),
        "秘境执行：" + formatResinDetailsByType(resin, "domain", 0),
        "Boss执行：" + formatResinDetailsByType(resin, "boss", 0),
        "采集路线：" + countText(gather),
        "采集执行：" + formatPathingDetails(gather, 0),
        "打怪路线：" + countText(fight),
        "讨伐执行：" + formatPathingDetails(fight, 0),
        "仍未满额目标：" + formatRemainingTargets(plan, 0, config),
        "体力跳过/失败：" + formatSkippedResin(resin),
        "收益（库存净增长）：",
        "摩拉：" + yields.mora,
        "天赋书：" + formatYieldItems(yields.talentBooks, 0),
        "材料：" + formatYieldItems(yields.materials, 0),
        "可升级角色及项目：" + formatReadyUpgrades(readyUpgrades),
        ...(usedCachedExport ? ["最新导出读取失败，收益与可升级项目使用最近缓存计算"] : [])
    ].join("\n");
}

// 使用同一截止时间串联树脂、采集和打怪，停止按钮会在各调度器内部被检查。
export async function runDailyPlanner() {
    const startMs = Date.now();
    const config = loadConfig() || {};
    const ct = dispatcher.getLinkedCancellationToken();
    const deadlineMs = Date.now() + readRunMinutes(config) * 60 * 1000;
    try {
        if (typeof RealtimeTimer === "function" && typeof dispatcher.addTimer === "function") {
            dispatcher.addTimer(new RealtimeTimer("AutoPick"));
        }
    } catch (error) {
        log.warn("注册实时自动拾取触发器失败，将依赖宿主配置：{reason}", String(error && error.message || error));
    }

    log.info("ABGI每日规划开始，截止时间 {deadline}", new Date(deadlineMs).toISOString());

    try {
        const client = createAbgiClient(config);

        const snapshots = await client.fetchSnapshots();
        if (ct.isCancellationRequested || Date.now() >= deadlineMs) {
            return { cancelled: ct.isCancellationRequested, timedOut: Date.now() >= deadlineMs };
        }
        const snapshot = client.pickSnapshot(snapshots, config.targetUid);
        // 确定快照账号后再读取独立冷却文件，本轮尝试路径由两个阶段共享。
        const cooldownStore = loadRouteCooldownStore(snapshot.uid);
        const sessionAttemptedPaths = new Set();
        const goodExport = await client.fetchAccountExport(snapshot.id);
        const plannerDoc = await client.fetchPlanner(snapshot.uid);
        // 初始导出只用于收益基线，刷新缓存始终保存同一账号的最新导出与规划。
        const initialExport = goodExport;
        let latestExport = initialExport;
        let latestPlannerDoc = plannerDoc;

        // 每次重新查询快照后再导出，固定初始 UID 以免其他账号更新影响库存比较。
        async function fetchLatestExport() {
            const latestSnapshots = await client.fetchSnapshots();
            const latestSnapshot = client.pickSnapshot(latestSnapshots, snapshot.uid);
            latestExport = await client.fetchAccountExport(latestSnapshot.id);
            return latestExport;
        }

        // 每项任务完成后只刷新导出，复用已缓存的规划文档。
        async function refreshDailyPlan() {
            try {
                const refreshedExport = await fetchLatestExport();
                return buildDailyPlan(refreshedExport, latestPlannerDoc);
            } catch (error) {
                log.warn("ABGI每日规划刷新失败，将继续使用当前计划：{reason}", String(error && error.message || error));
                return null;
            }
        }

        // 战斗前单独读取树脂状态，请求失败时交由调度器按未知状态继续。
        async function fetchResinStatus() {
            try {
                return extractResinStatus(await fetchLatestExport());
            } catch (error) {
                log.warn("读取望月最新树脂失败，将按默认流程继续：{reason}", String(error && error.message || error));
                return { known: false, originalResin: 0, condensedResin: 0 };
            }
        }

        const plan = buildDailyPlan(goodExport, plannerDoc);
        const planMessage = formatPlanNotification(plan, config);
        log.info("ABGI每日规划内容：\n{plan}", planMessage);
        notification.send("ABGI每日规划开始\n" + planMessage);
        const localFiles = await client.fetchLocalPathingFiles();
        // 远端接口仅提供采集冷却，与当前账号的本地采集记录合并。
        const coolingSet = cooldownStore.toSet("gather");
        const remoteCooling = await client.fetchCooldownRoutes(snapshot.uid);
        if (remoteCooling && typeof remoteCooling.forEach === "function") {
            remoteCooling.forEach(path => coolingSet.add(String(path)));
        }

        const repoFallback = {
            enabled: config.enableRepoFallback !== false,
            fetchRepoFiles: () => client.fetchRepoPathingFiles(),
            subscribeRepoFile: relPath => client.subscribeRepoPathing(relPath)
        };
        const resin = config.enableResin !== false
            ? await runResinTasks(plan, config, ct, deadlineMs, refreshDailyPlan, fetchResinStatus)
            : null;
        const gather = config.enableGather !== false
            ? await runPathingTasks(plan.gatherTargets || [], "gather", localFiles, coolingSet, config, ct, deadlineMs, repoFallback, refreshDailyPlan, cooldownStore, sessionAttemptedPaths)
            : null;
        // 打怪仅合并本模式持久冷却与本轮尝试路径，避免受历史采集冷却影响。
        const fightCoolingSet = new Set([...cooldownStore.toSet("fight"), ...sessionAttemptedPaths]);
        const fight = config.enableFight !== false
            ? await runPathingTasks(plan.fightTargets || [], "fight", localFiles, fightCoolingSet, config, ct, deadlineMs, repoFallback, refreshDailyPlan, cooldownStore, sessionAttemptedPaths)
            : null;
        // 完成后重新导出同一账号；临时取数失败时回退到最近缓存或初始基线。
        let finalExport;
        let usedCachedExport = false;
        try {
            finalExport = await fetchLatestExport();
        } catch (error) {
            finalExport = latestExport || initialExport;
            usedCachedExport = true;
            log.warn("读取最终望月导出失败，将使用最近缓存生成总结：{reason}", String(error && error.message || error));
        }
        const finalPlan = buildDailyPlan(finalExport, latestPlannerDoc);
        const resinStatus = extractResinStatus(finalExport);
        const yields = summarizeYields(initialExport, finalExport);
        const readyUpgrades = findReadyUpgrades(finalExport, latestPlannerDoc);
        const finishedAtMs = Date.now();
        // 停止与超时优先；正常结束再汇总各阶段失败和未确认项目。
        const endStatus = ct.isCancellationRequested
            ? "已手动停止"
            : (finishedAtMs >= deadlineMs || resin?.timedOut
                ? "达到时限结束"
                : ((resin?.failed || 0) + (gather?.failed || 0) + (fight?.failed || 0) > 0
                    ? "部分完成（含失败项）"
                    : ((resin?.unknown || 0) + (gather?.unconfirmed || 0) + (fight?.unconfirmed || 0) > 0
                        ? "完成（含未确认项）"
                        : "正常完成")));
        const elapsedSeconds = Math.max(0, Math.floor((finishedAtMs - startMs) / 1000));
        const elapsedText = elapsedSeconds >= 60
            ? Math.floor(elapsedSeconds / 60) + "分" + (elapsedSeconds % 60) + "秒"
            : elapsedSeconds + "秒";
        const summaryMessage = formatCompletionNotification(finalPlan, resin, gather, fight, yields, readyUpgrades, usedCachedExport, endStatus, elapsedText, resinStatus, false, config);
        const notificationMessage = formatCompletionNotification(finalPlan, resin, gather, fight, yields, readyUpgrades, usedCachedExport, endStatus, elapsedText, resinStatus, true, config);
        log.info("ABGI每日规划总结：\n{summary}", summaryMessage);
        notification.send(notificationMessage);
        return { plan, resin, gather, fight, coolingSet };
    } catch (error) {
        const message = String(error && error.message || error);
        log.error("ABGI每日规划失败：{message}", message);
        notification.error("ABGI每日规划失败，请查看日志");
        throw error;
    }
}
