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

// 将路线结果写入本轮共享集合，使采集和打怪阶段不会重复执行相同路线。
function mergeAttemptedPaths(coolingSet, stats) {
    if (!stats || !Array.isArray(stats.attemptedPaths)) return;
    for (const path of stats.attemptedPaths) coolingSet.add(String(path));
}

// 将今日三类规划整理为适合 BetterGI 通知展示的简洁文案。
function formatPlanNotification(plan) {
    const resinItems = (plan.resinQueue || []).map(item => {
        const tag = item.kind === "worldBoss" ? "Boss" : "秘境";
        return `${tag}:${item.name}(${item.materialName}×${item.missing})`;
    });
    const gatherItems = (plan.gatherTargets || []).map(item => `${item.materialName}(缺${item.missing})`);
    const fightItems = (plan.fightTargets || []).map(item => `${item.materialName}(缺${item.missing})`);
    const joinList = (arr, limit = 5) => {
        if (arr.length === 0) return "无";
        return arr.length > limit ? `${arr.slice(0, limit).join("、")} 等${arr.length}项` : arr.join("、");
    };
    return [
        plan.summaryText || "ABGI每日规划已生成",
        `体力：${joinList(resinItems)}`,
        `采集：${joinList(gatherItems)}`,
        `打怪：${joinList(fightItems)}`
    ].join("\n");
}

// 收益条目使用材料名称与库存增量展示，没有新增库存时明确显示无。
function formatYieldItems(items) {
    if (!Array.isArray(items) || items.length === 0) return "无";
    return items.map(item => item.name + "×" + item.count).join("、");
}

// 可升级角色逐项列出已满足材料条件的项目，避免只展示角色名称。
function formatReadyUpgrades(readyUpgrades) {
    if (!Array.isArray(readyUpgrades) || readyUpgrades.length === 0) return "无";
    return readyUpgrades.map(item => item.characterName + "：" + item.actions.join("、")).join("；");
}

// 将执行结果、三类收益及可升级项目合并为日志与通知共用的总结。
function formatCompletionNotification(plan, resin, gather, fight, yields, readyUpgrades, usedCachedExport) {
    return [
        "ABGI每日规划完成",
        plan.summaryText || "未提供规划摘要",
        "执行结果：",
        "树脂任务：" + countText(resin),
        "采集路线：" + countText(gather),
        "打怪路线：" + countText(fight),
        "收益（库存净增长）：",
        "摩拉：" + yields.mora,
        "天赋书：" + formatYieldItems(yields.talentBooks),
        "材料：" + formatYieldItems(yields.materials),
        "可升级角色及项目：" + formatReadyUpgrades(readyUpgrades),
        ...(usedCachedExport ? ["最新导出读取失败，收益与可升级项目使用最近缓存计算"] : [])
    ].join("\n");
}

// 使用同一截止时间串联树脂、采集和打怪，停止按钮会在各调度器内部被检查。
export async function runDailyPlanner() {
    const config = loadConfig() || {};
    const ct = dispatcher.getLinkedCancellationToken();
    const deadlineMs = Date.now() + readRunMinutes(config) * 60 * 1000;
    // 将本地持久化冷却与远端冷却合并，后续阶段继续共享同一集合。
    const cooldownStore = loadRouteCooldownStore();
    const coolingSet = new Set(cooldownStore.toSet());
    try {
        if (typeof RealtimeTimer === "function" && typeof dispatcher.addTimer === "function") {
            dispatcher.addTimer(new RealtimeTimer("AutoPick"));
        }
    } catch (error) {
        log.warn("注册实时自动拾取触发器失败，将依赖宿主配置：{reason}", String(error && error.message || error));
    }
    notification.send("ABGI每日规划开始");
    log.info("ABGI每日规划开始，截止时间 {deadline}", new Date(deadlineMs).toISOString());

    try {
        const client = createAbgiClient(config);

        const snapshots = await client.fetchSnapshots();
        if (ct.isCancellationRequested || Date.now() >= deadlineMs) {
            return { cancelled: ct.isCancellationRequested, timedOut: Date.now() >= deadlineMs };
        }
        const snapshot = client.pickSnapshot(snapshots, config.targetUid);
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

        // 每项任务完成后同步最新导出与规划；请求失败时保留已取得的缓存。
        async function refreshDailyPlan() {
            try {
                const refreshedExport = await fetchLatestExport();
                latestPlannerDoc = await client.fetchPlanner(snapshot.uid);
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
        const planMessage = formatPlanNotification(plan);
        log.info("ABGI每日规划内容：\n{plan}", planMessage);
        notification.send(planMessage);
        const localFiles = await client.fetchLocalPathingFiles();
        const remoteCooling = await client.fetchCooldownRoutes();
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
            ? await runPathingTasks(plan.gatherTargets || [], "gather", localFiles, coolingSet, config, ct, deadlineMs, repoFallback, refreshDailyPlan, cooldownStore)
            : null;
        mergeAttemptedPaths(coolingSet, gather);
        const fight = config.enableFight !== false
            ? await runPathingTasks(plan.fightTargets || [], "fight", localFiles, coolingSet, config, ct, deadlineMs, repoFallback, refreshDailyPlan, cooldownStore)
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
        const yields = summarizeYields(initialExport, finalExport);
        const readyUpgrades = findReadyUpgrades(finalExport, latestPlannerDoc);
        const summaryMessage = formatCompletionNotification(plan, resin, gather, fight, yields, readyUpgrades, usedCachedExport);
        log.info("ABGI每日规划总结：\n{summary}", summaryMessage);
        notification.send(summaryMessage);
        return { plan, resin, gather, fight, coolingSet };
    } catch (error) {
        const message = String(error && error.message || error);
        log.error("ABGI每日规划失败：{message}", message);
        notification.error("ABGI每日规划失败，请查看日志");
        throw error;
    }
}
