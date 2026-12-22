// 统一斜杠用于路线去重和冷却匹配，执行时仍保留接口提供的原始相对路径。
function normalizePath(path) {
    return path.replace(/\\/g, "/");
}

// 精确目录前缀、文件名或末级目录命中时优先，其他上级目录命中时保留为后续候选。
function matchPriority(path, keywords) {
    const parts = path.split("/");
    const fileName = parts[parts.length - 1];
    const directoryName = parts.length > 1 ? parts[parts.length - 2] : "";
    if (keywords.some(keyword => (keyword.includes("/") && path.includes(keyword))
        || fileName.includes(keyword) || directoryName.includes(keyword))) {
        return 0;
    }
    return keywords.some(keyword => path.includes(keyword)) ? 1 : -1;
}

// 安全读取路线标签；仓库路线尚未安装或宿主不支持读取时按无标签处理。
function readRouteTags(relPath, cache) {
    const normalizedPath = normalizePath(relPath);
    if (cache.has(normalizedPath)) return cache.get(normalizedPath);
    let tags = [];
    try {
        const text = pathingScript.readTextSync?.(relPath);
        const parsed = typeof text === "string" && text.trim() ? JSON.parse(text) : null;
        if (Array.isArray(parsed?.info?.tags)) tags = parsed.info.tags.filter(tag => typeof tag === "string");
    } catch (_) {
        tags = [];
    }
    cache.set(normalizedPath, tags);
    return tags;
}

// 位置读取失败或宿主版本不支持时返回 null，兼容旧版环境。
function readPositionSafely() {
    try {
        if (typeof genshin?.getPositionFromMap !== "function") return null;
        const position = genshin.getPositionFromMap();
        const x = Number(position?.x);
        const y = Number(position?.y);
        return Number.isFinite(x) && Number.isFinite(y) ? { x, y } : null;
    } catch (_) {
        return null;
    }
}

// 按材料及别名调度本地路线，本地缺失时可按需从 ABGI 仓库检索并安装路线。
export async function runPathingTasks(targets, mode, localFiles, coolingSet, config, ct, deadlineMs, repoFallback, refreshPlan, cooldownStore, sessionAttemptedPaths = new Set()) {
    const stats = { executed: 0, skippedCooling: 0, unmatched: 0, failed: 0, unconfirmed: 0, installedFromRepo: 0, attemptedPaths: [], details: [] };
    const maxRoutes = Number(mode === "gather" ? config.maxGatherRoutes : config.maxFightRoutes);
    if (!Array.isArray(targets) || targets.length === 0 || maxRoutes === 0) {
        return stats;
    }

    // 采集和战斗使用各自配置的队伍，切换后等待宿主完成界面和角色状态更新。
    const party = mode === "gather" ? config.gatherPartyName : config.combatPartyName;
    let activeParty = party;
    if (party) {
        await genshin.switchParty(party);
        await sleep(1000);
    }
    // 各材料及采集、打怪阶段共用本轮尝试集合，失败路线也不重复执行。
    const executedPaths = sessionAttemptedPaths;
    const files = Array.isArray(localFiles) ? localFiles : [];
    let repoFilesCache = null;
    let latestTargetsMap = null;
    const routeTagsCache = new Map();

    function buildTargetsMap(plan) {
        const list = mode === "gather" ? plan?.gatherTargets : plan?.fightTargets;
        const map = new Map();
        if (Array.isArray(list)) {
            for (const item of list) {
                if (item && item.materialKey != null && Number(item.missing) > 0) {
                    map.set(String(item.materialKey), item);
                }
            }
        }
        return map;
    }

    async function getRepoFiles() {
        if (repoFilesCache !== null) {
            return repoFilesCache;
        }
        if (!repoFallback || !repoFallback.enabled || typeof repoFallback.fetchRepoFiles !== "function") {
            repoFilesCache = [];
            return repoFilesCache;
        }
        repoFilesCache = await repoFallback.fetchRepoFiles();
        return Array.isArray(repoFilesCache) ? repoFilesCache : [];
    }

    function collectCandidates(pool, keywords) {
        const list = [];
        for (const relPath of pool) {
            if (typeof relPath !== "string" || relPath.trim() === "") {
                continue;
            }
            const normalizedPath = normalizePath(relPath);
            const tags = readRouteTags(relPath, routeTagsCache);
            if (mode === "fight" && config.skipLegendRoutes === true && tags.includes("传奇")) continue;
            if (executedPaths.has(normalizedPath)) {
                continue;
            }
            const priority = matchPriority(normalizedPath, keywords);
            if (priority >= 0) {
                const hasSpecialDependency = tags.includes("传奇") || tags.includes("纳西妲")
                    || (!String(config.miningPartyName || "").trim() && tags.includes("大剑"));
                list.push({ relPath, normalizedPath, priority, tags, preference: hasSpecialDependency ? 1 : 0 });
            }
        }
        list.sort((left, right) => left.priority - right.priority || left.preference - right.preference || left.normalizedPath.localeCompare(right.normalizedPath, "zh-CN", { numeric: true }));
        return list;
    }

    // 调用方按模式传入冷却集合，持久记录只查询当前模式。
    function isCooling({ relPath, normalizedPath }) {
        const fileName = normalizedPath.slice(normalizedPath.lastIndexOf("/") + 1);
        return coolingSet?.has(relPath) || coolingSet?.has(normalizedPath) || coolingSet?.has(fileName)
            || cooldownStore?.isOnCooldown(normalizedPath, mode);
    }

    // 每个目标独立保存路线游标，按轮次公平分配实际执行配额。
    const targetStates = targets.map(target => ({
        currentTarget: target,
        detail: null,
        initialized: false,
        candidates: [],
        cursor: 0,
        done: false
    }));
    // 多材料包括不限量模式每轮最多执行三条，单目标不限批次，直至路线耗尽、需求满足或超时取消。
    const batchLimit = targets.length > 1 ? 3 : Infinity;
    let active = true;
    while (active) {
        active = false;
        for (const state of targetStates) {
            if (state.done) continue;
            active = true;
            let { currentTarget } = state;
            if (latestTargetsMap !== null) {
                const refreshed = currentTarget.materialKey != null ? latestTargetsMap.get(String(currentTarget.materialKey)) : null;
                if (!refreshed) {
                    const totalNeed = Number(currentTarget.need) || 0;
                    if (totalNeed > 0) {
                        log.info("当前进度：{name}（{have}/{need}），已满足需求，跳过", currentTarget.materialName, totalNeed, totalNeed);
                    } else {
                        log.info("材料 {name} 已满足需求，跳过", currentTarget.materialName);
                    }
                    state.done = true;
                    continue;
                }
                currentTarget = refreshed;
                state.currentTarget = refreshed;
            }
            if (!state.initialized) {
                if (Number(currentTarget.need) > 0) {
                    log.info("当前进度：{name}（{have}/{need}）", currentTarget.materialName, Number(currentTarget.have) || 0, Number(currentTarget.need));
                }
                state.detail = { materialKey: currentTarget.materialKey, materialName: currentTarget.materialName, owners: Array.isArray(currentTarget.owners) ? currentTarget.owners.slice() : [], ranRoutes: 0, succeeded: 0, failed: 0, unconfirmed: 0, skippedCooling: 0, unmatched: 0 };
                const keywords = [currentTarget.materialName, ...(currentTarget.aliases || [])].filter(keyword => typeof keyword === "string" && keyword.trim() !== "");
                const localCandidates = collectCandidates(files, keywords);
                state.candidates = localCandidates;
                // 本地无可用路线（包括全部冷却）时，补充尚未列入候选的仓库路线。
                if (!localCandidates.some(candidate => !isCooling(candidate)) && repoFallback && repoFallback.enabled) {
                    const candidatePaths = new Set(localCandidates.map(candidate => candidate.normalizedPath));
                    for (const candidate of collectCandidates(await getRepoFiles(), keywords)) {
                        if (candidatePaths.has(candidate.normalizedPath)) continue;
                        candidatePaths.add(candidate.normalizedPath);
                        state.candidates.push({ ...candidate, fromRepo: true });
                    }
                }
                state.initialized = true;
                if (state.candidates.length === 0) {
                    stats.unmatched += 1;
                    state.detail.unmatched += 1;
                    log.warn("未找到材料 {materialName} 对应的本地或仓库路线", currentTarget.materialName);
                    state.done = true;
                    continue;
                }
                const coolingCount = state.candidates.filter(candidate => isCooling(candidate)).length;
                const runnableCount = state.candidates.length - coolingCount;
                if (coolingCount > 0) {
                    const modeLabel = mode === "gather" ? "采集" : "打怪";
                    log.info("{mode}材料 {name}：cd路线 {cd} 条，可跑 {runnable} 条", modeLabel, currentTarget.materialName, coolingCount, runnableCount);
                }
            }
            let ranThisRound = 0;
            while (state.cursor < state.candidates.length && ranThisRound < batchLimit) {
                if (ct?.isCancellationRequested || !(Date.now() < deadlineMs)) {
                    for (const item of targetStates) item.done = true;
                    active = false;
                    break;
                }
                // 仅正数上限限制当前材料，负数不限量时继续轮转所有未冷却路线。
                if (maxRoutes > 0 && state.detail.ranRoutes >= maxRoutes) {
                    state.done = true;
                    break;
                }
                const candidate = state.candidates[state.cursor++];
                const { relPath, normalizedPath } = candidate;
                if (executedPaths.has(normalizedPath)) continue;
                if (isCooling(candidate)) {
                    stats.skippedCooling += 1;
                    state.detail.skippedCooling += 1;
                    continue;
                }
                if (candidate.fromRepo && !files.some(path => normalizePath(path) === normalizedPath)) {
                    if (typeof repoFallback.subscribeRepoFile !== "function") continue;
                    const installed = await repoFallback.subscribeRepoFile(relPath);
                    if (!installed) continue;
                    stats.installedFromRepo += 1;
                    files.push(relPath);
                    // 安装完成后重新读取本地 JSON，避免仓库候选先前的空标签缓存影响排序与切队。
                    routeTagsCache.delete(normalizedPath);
                    candidate.tags = readRouteTags(relPath, routeTagsCache);
                }
                // 大剑标签路线使用挖矿队；执行其他采集路线前恢复普通采集队。
                if (mode === "gather" && String(config.miningPartyName || "").trim()) {
                    const targetParty = candidate.tags?.includes("大剑") ? config.miningPartyName : config.gatherPartyName;
                    if (targetParty && targetParty !== activeParty) {
                        await genshin.switchParty(targetParty);
                        await sleep(700);
                        activeParty = targetParty;
                    }
                }
                executedPaths.add(normalizedPath);
                stats.attemptedPaths.push(normalizedPath);
                const positionBefore = readPositionSafely();
                let res;
                try {
                    res = await pathingScript.runFileFromUser(relPath);
                } catch (error) {
                    res = false;
                    log.warn("路线 {path} 执行异常，按失败记录：{reason}", relPath, String(error && error.message || error));
                }
                const positionAfter = readPositionSafely();
                state.detail.ranRoutes += 1;
                ranThisRound += 1;
                if (res === true || res?.success === true) {
                    stats.executed += 1;
                    state.detail.succeeded += 1;
                } else if (res === false || res?.success === false) {
                    stats.failed += 1;
                    state.detail.failed += 1;
                } else {
                    stats.unconfirmed += 1;
                    state.detail.unconfirmed += 1;
                }
                await sleep(300);
                if (typeof refreshPlan === "function" && currentTarget.materialKey != null) {
                    let latest = null;
                    try {
                        latest = await refreshPlan();
                    } catch (error) {
                        log.warn("刷新路线材料需求失败，将继续当前目标路线：{reason}", String(error && error.message || error));
                    }
                    if (latest) {
                        latestTargetsMap = buildTargetsMap(latest);
                        const updated = latestTargetsMap.get(String(currentTarget.materialKey));
                        if (updated) {
                            state.currentTarget = updated;
                            log.info("当前进度：{name}（{have}/{need}）", updated.materialName, Number(updated.have) || 0, Number(updated.need) || 0);
                        } else {
                            const totalNeed = Number(currentTarget.need) || 0;
                            if (totalNeed > 0) log.info("当前进度：{name}（{have}/{need}），已满足需求", currentTarget.materialName, totalNeed, totalNeed);
                            else log.info("材料 {name} 已满足需求", currentTarget.materialName);
                            state.done = true;
                            state.cursor = state.candidates.length;
                        }
                    }
                }
                // 成功写常规冷却，明确失败不写；未确认仅在原地且刷新后材料无增长时缩短冷却。
                if (res === true || res?.success === true) {
                    cooldownStore?.markExecuted(normalizedPath, mode);
                } else if (!(res === false || res?.success === false)) {
                    const positionStill = positionBefore && positionAfter
                        && Math.hypot(positionAfter.x - positionBefore.x, positionAfter.y - positionBefore.y) < 2;
                    const beforeHave = Number(currentTarget.have);
                    const afterTarget = latestTargetsMap?.get(String(currentTarget.materialKey));
                    const materialSatisfied = Boolean(latestTargetsMap) && !afterTarget;
                    const noMaterialGrowth = !materialSatisfied
                        && (!afterTarget || Number(afterTarget.have) <= beforeHave);
                    if (positionStill && noMaterialGrowth) {
                        cooldownStore?.markExecuted(normalizedPath, mode, Date.now(), 2 * 60 * 60 * 1000);
                        state.detail.shortCooldown = (state.detail.shortCooldown || 0) + 1;
                        log.warn("路线 {path} 结果未确认，执行前后位置几乎未变且材料未增长，仅写入 2 小时短冷却", relPath);
                    } else {
                        cooldownStore?.markExecuted(normalizedPath, mode);
                    }
                }
            }
            if (state.cursor >= state.candidates.length
                || (maxRoutes > 0 && state.detail.ranRoutes >= maxRoutes)) state.done = true;
            if (!active) break;
        }
    }
    // 按原目标顺序统一收集明细，确保每个目标只出现一次。
    for (const state of targetStates) {
        if (state.detail && (state.detail.ranRoutes > 0 || state.detail.unmatched > 0 || state.detail.skippedCooling > 0)) stats.details.push(state.detail);
    }
    return stats;
}
