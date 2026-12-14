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

// 按材料及别名调度本地路线，本地缺失时可按需从 ABGI 仓库检索并安装路线。
export async function runPathingTasks(targets, mode, localFiles, coolingSet, config, ct, deadlineMs, repoFallback, refreshPlan, cooldownStore) {
    const stats = { executed: 0, skippedCooling: 0, unmatched: 0, failed: 0, unconfirmed: 0, installedFromRepo: 0, attemptedPaths: [], details: [] };
    const maxRoutes = Number(mode === "gather" ? config.maxGatherRoutes : config.maxFightRoutes);
    if (!Array.isArray(targets) || targets.length === 0 || maxRoutes === 0) {
        return stats;
    }

    // 采集和战斗使用各自配置的队伍，切换后等待宿主完成界面和角色状态更新。
    const party = mode === "gather" ? config.gatherPartyName : config.combatPartyName;
    if (party) {
        await genshin.switchParty(party);
        await sleep(1000);
    }
    const executedPaths = new Set();
    const files = Array.isArray(localFiles) ? localFiles : [];
    let repoFilesCache = null;
    let latestTargetsMap = null;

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
            if (executedPaths.has(normalizedPath)) {
                continue;
            }
            const priority = matchPriority(normalizedPath, keywords);
            if (priority >= 0) {
                list.push({ relPath, normalizedPath, priority });
            }
        }
        list.sort((left, right) => left.priority - right.priority || left.normalizedPath.localeCompare(right.normalizedPath, "zh-CN", { numeric: true }));
        return list;
    }

    // 每个目标重新筛选尚未调用的路线，空关键词不能匹配所有文件。
    for (const target of targets) {
        let currentTarget = target;
        if (latestTargetsMap !== null) {
            if (latestTargetsMap.size === 0) {
                return stats;
            }
            const refreshed = target.materialKey != null ? latestTargetsMap.get(String(target.materialKey)) : null;
            if (!refreshed) {
                const totalNeed = Number(target.need) || 0;
                if (totalNeed > 0) {
                    log.info("当前进度：{name}（{have}/{need}），已满足需求，跳过", target.materialName, totalNeed, totalNeed);
                } else {
                    log.info("材料 {name} 已满足需求，跳过", target.materialName);
                }
                continue;
            }
            currentTarget = refreshed;
        }
        if (Number(currentTarget.need) > 0) {
            log.info("当前进度：{name}（{have}/{need}）", currentTarget.materialName, Number(currentTarget.have) || 0, Number(currentTarget.need));
        }

        // 每个目标独立累计路线结果，最终只记录实际运行过路线或没有匹配路线的目标。
        const detail = {
            materialKey: currentTarget.materialKey,
            materialName: currentTarget.materialName,
            owners: Array.isArray(currentTarget.owners) ? currentTarget.owners.slice() : [],
            ranRoutes: 0,
            succeeded: 0,
            failed: 0,
            unconfirmed: 0,
            skippedCooling: 0,
            unmatched: 0
        };
        function recordTargetDetail() {
            if (detail.ranRoutes > 0 || detail.unmatched > 0) {
                stats.details.push(detail);
            }
        }

        const keywords = [currentTarget.materialName, ...(currentTarget.aliases || [])]
            .filter(keyword => typeof keyword === "string" && keyword.trim() !== "");
        let candidates = collectCandidates(files, keywords);
        let fromRepo = false;

        if (candidates.length === 0 && repoFallback && repoFallback.enabled) {
            const repoPool = await getRepoFiles();
            candidates = collectCandidates(repoPool, keywords);
            fromRepo = candidates.length > 0;
        }

        if (candidates.length === 0) {
            stats.unmatched += 1;
            detail.unmatched += 1;
            log.warn("未找到材料 {materialName} 对应的本地或仓库路线", currentTarget.materialName);
            recordTargetDetail();
            continue;
        }

        // 配额按实际调用次数计算；每条路线前检查取消、截止时间及跨目标去重。
        for (const { relPath, normalizedPath } of candidates) {
            if (ct?.isCancellationRequested || !(Date.now() < deadlineMs)
                || (maxRoutes > 0 && stats.executed + stats.failed + stats.unconfirmed >= maxRoutes)) {
                recordTargetDetail();
                return stats;
            }
            if (executedPaths.has(normalizedPath)) {
                continue;
            }

            // 冷却同时兼容原始路径、正斜杠路径和文件名，跳过的路线不占调用配额。
            const fileName = normalizedPath.slice(normalizedPath.lastIndexOf("/") + 1);
            if (coolingSet?.has(relPath) || coolingSet?.has(normalizedPath) || coolingSet?.has(fileName)
                || cooldownStore?.isOnCooldown(normalizedPath, mode)) {
                stats.skippedCooling += 1;
                detail.skippedCooling += 1;
                continue;
            }

            if (fromRepo) {
                if (typeof repoFallback.subscribeRepoFile !== "function") {
                    continue;
                }
                const installed = await repoFallback.subscribeRepoFile(relPath);
                if (!installed) {
                    continue;
                }
                stats.installedFromRepo += 1;
                files.push(relPath);
            }

            // 调用前登记路径，明确的布尔结果才计成功或失败，其他返回值均记未确认。
            executedPaths.add(normalizedPath);
            stats.attemptedPaths.push(normalizedPath);
            let res;
            try {
                res = await pathingScript.runFileFromUser(relPath);
            } catch (error) {
                res = false;
                log.warn("路线 {path} 执行异常，按失败记录：{reason}", relPath, String(error && error.message || error));
            }
            detail.ranRoutes += 1;
            // 明确失败的路线不写入长期冷却，保留后续重试机会。
            if (!(res === false || res?.success === false)) {
                cooldownStore?.markExecuted(normalizedPath, mode);
            }
            if (res === true || res?.success === true) {
                stats.executed += 1;
                detail.succeeded += 1;
            } else if (res === false || res?.success === false) {
                stats.failed += 1;
                detail.failed += 1;
            } else {
                stats.unconfirmed += 1;
                detail.unconfirmed += 1;
            }
            await sleep(300);

            // 每条路线结束后核对当前材料；已满足时立即停止当前材料，无后续目标则直接结束。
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
                        currentTarget = updated;
                        log.info("当前进度：{name}（{have}/{need}）", currentTarget.materialName, Number(updated.have) || 0, Number(updated.need) || 0);
                    } else {
                        const totalNeed = Number(currentTarget.need) || 0;
                        if (totalNeed > 0) {
                            log.info("当前进度：{name}（{have}/{need}），已满足需求", currentTarget.materialName, totalNeed, totalNeed);
                        } else {
                            log.info("材料 {name} 已满足需求", currentTarget.materialName);
                        }
                        if (latestTargetsMap.size === 0) {
                            recordTargetDetail();
                            return stats;
                        }
                        break;
                    }
                }
            }
        }
        recordTargetDetail();
    }
    return stats;
}
