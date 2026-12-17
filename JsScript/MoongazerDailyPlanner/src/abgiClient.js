// 兼容 ABGI 的 data 包装与直接返回的数据，保留 null 供调用方判断空结果。
function unwrapData(payload) {
    return payload !== null && typeof payload === "object"
        && Object.prototype.hasOwnProperty.call(payload, "data")
        ? payload.data
        : payload;
}

// 统一提取宿主异常信息，确保请求失败时仍能给出中文业务提示。
function errorMessage(error) {
    return error && error.message ? String(error.message) : String(error);
}

// 创建仅依赖 BetterGI 宿主 HTTP 与日志对象的 ABGI 只读客户端。
export function createAbgiClient(config) {
    const baseUrl = String(config.abgiBaseUrl || "").trim().replace(/\/+$/, "");
    const headers = { Accept: "application/json" };
    if (config.abgiApiKey != null && String(config.abgiApiKey).trim() !== "") {
        headers.apiKey = config.abgiApiKey;
    }

    // 所有请求共用宿主签名、严格 HTTP 状态检查和 JSON 解析错误提示。
    async function requestJson(path, description, allowEmpty = false) {
        if (baseUrl === "") {
            throw new Error("请先配置 ABGI 服务地址（abgiBaseUrl）");
        }

        // GET 不发送业务请求体；请求头必须序列化后交给 BetterGI 宿主。
        let response;
        try {
            response = await http.request("GET", baseUrl + path, null, JSON.stringify(headers));
        } catch (error) {
            throw new Error(description + "失败：" + errorMessage(error));
        }
        if (!response || response.status_code !== 200) {
            throw new Error(description + "失败：HTTP " + (response ? response.status_code : "无响应"));
        }

        // 只有允许空结果的接口可将空响应视为 null，其他接口必须返回 JSON。
        const body = response.body == null ? "" : String(response.body).trim();
        if (body === "") {
            if (allowEmpty) {
                return null;
            }
            throw new Error(description + "失败：接口返回空内容");
        }
        try {
            return JSON.parse(body);
        } catch (error) {
            throw new Error(description + "失败：接口返回的 JSON 无法解析（" + errorMessage(error) + "）");
        }
    }

    async function postJson(path, payload, description) {
        if (baseUrl === "") {
            throw new Error("请先配置 ABGI 服务地址（abgiBaseUrl）");
        }
        const postHeaders = Object.assign({}, headers, { "Content-Type": "application/json" });
        let response;
        try {
            response = await http.request("POST", baseUrl + path, JSON.stringify(payload), JSON.stringify(postHeaders));
        } catch (error) {
            throw new Error(description + "失败：" + errorMessage(error));
        }
        if (!response || (response.status_code !== 200 && response.status_code !== 201)) {
            throw new Error(description + "失败：HTTP " + (response ? response.status_code : "无响应"));
        }
        const body = response.body == null ? "" : String(response.body).trim();
        if (body === "") {
            return {};
        }
        try {
            return JSON.parse(body);
        } catch (error) {
            throw new Error(description + "失败：接口返回的 JSON 无法解析（" + errorMessage(error) + "）");
        }
    }

    // 读取完整快照列表，兼容当前 ABGI 的 { data: [...] } 返回结构。
    async function fetchSnapshots() {
        const snapshots = unwrapData(await requestJson("/api/moongazer/snapshots", "读取望月快照"));
        if (!Array.isArray(snapshots)) {
            throw new Error("读取望月快照失败：接口未返回快照数组");
        }
        return snapshots;
    }

    // 指定 UID 时只选择该账号，避免误用其他账号的库存；未指定时选最新有效账号。
    function pickSnapshot(snapshots, targetUid) {
        if (!Array.isArray(snapshots)) {
            throw new Error("选择望月快照失败：快照列表必须是数组");
        }
        const hasTargetUid = targetUid != null && String(targetUid).trim() !== "";
        const candidates = snapshots.filter(snapshot => snapshot && snapshot.hasRaw
            && (hasTargetUid ? String(snapshot.uid) === String(targetUid) : snapshot.uid > 0));

        // 后端按采集毫秒时间、ID 倒序；在副本上排序也兼容调用方传入的乱序列表。
        candidates.sort((left, right) => {
            const leftTime = Number(left.takenAt) || 0;
            const rightTime = Number(right.takenAt) || 0;
            return rightTime - leftTime || (Number(right.id) || 0) - (Number(left.id) || 0);
        });
        if (candidates.length === 0) {
            throw new Error(hasTargetUid
                ? "未找到 UID " + String(targetUid) + " 的完整望月快照，请先在望月同步该账号"
                : "未找到带有有效 UID 的完整望月快照，请先在望月同步账号数据");
        }
        return candidates[0];
    }

    // 导出快照的 GOOD 对象，保留负数快照 ID 以支持望月最新增量状态。
    async function fetchAccountExport(snapshotId) {
        const account = unwrapData(await requestJson(
            "/api/moongazer/export?id=" + encodeURIComponent(String(snapshotId)), "读取望月账号数据"
        ));
        if (account === null || typeof account !== "object" || Array.isArray(account)) {
            throw new Error("读取望月账号数据失败：接口未返回 GOOD JSON 对象");
        }
        return account;
    }

    // 未保存规划时服务端返回 data: null；空响应及空对象也统一为无目标的规划。
    async function fetchPlanner(uid) {
        const planner = unwrapData(await requestJson(
            "/api/moongazer/planner?uid=" + encodeURIComponent(String(uid)), "读取望月养成规划", true
        ));
        if (planner == null || (typeof planner === "string" && planner.trim() === "")) {
            return { goals: [] };
        }
        if (typeof planner !== "object" || Array.isArray(planner)) {
            throw new Error("读取望月养成规划失败：接口未返回规划对象");
        }
        return Object.keys(planner).length === 0 ? { goals: [] } : planner;
    }

    // 冷却查询是可选能力；未安装采集脚本、网络错误或响应异常均不阻塞主流程。
    async function fetchCooldownRoutes(uid) {
        try {
            const accounts = unwrapData(await requestJson(
                "/api/CD-Aware-AutoGather/ReadInfo?status=2", "读取采集路线冷却"
            ));
            if (!Array.isArray(accounts)) {
                throw new Error("冷却接口未启用、无法读取记录或未返回账号数组");
            }
            const routes = new Set();
            // 指定账号后严格匹配 UID，兼容后端不同版本的账号字段。
            const targetUid = uid == null ? "" : String(uid).trim();

            // 实际结构为账号、记录文件、路线明细；CDExpired 为 false 表示尚未到期。
            for (const account of accounts) {
                const accountUid = account?.uid ?? account?.UID ?? account?.id;
                if (targetUid !== "" && String(accountUid ?? "").trim() !== targetUid) {
                    continue;
                }
                const groups = Array.isArray(account?.CDAwareAutoGather) ? account.CDAwareAutoGather : [];
                for (const group of groups) {
                    const details = Array.isArray(group?.Detail) ? group.Detail : [];
                    for (const detail of details) {
                        if (detail?.CDExpired === false && typeof detail.FileName === "string"
                            && detail.FileName.trim() !== "") {
                            routes.add(detail.FileName);
                        }
                    }
                }
            }
            return routes;
        } catch (error) {
            log.warn("读取采集路线冷却失败，继续使用空冷却列表：{reason}", errorMessage(error));
            return new Set();
        }
    }

    // 本地地图列表同样允许降级，返回相对 User/AutoPathing 的原始路径字符串。
    async function fetchLocalPathingFiles() {
        try {
            const files = unwrapData(await requestJson(
                "/api/scriptGroup/localPathingFiles", "读取本地地图路线"
            ));
            if (!Array.isArray(files)) {
                throw new Error("本地地图接口未返回路线数组");
            }

            // 兼容字符串数组以及当前接口的 { name, folderName, relativePath } 对象数组。
            return files.map(item => typeof item === "string" ? item : item?.relativePath)
                .filter(path => typeof path === "string" && path.trim() !== "");
        } catch (error) {
            log.warn("读取本地地图路线失败，继续使用空路线列表：{reason}", errorMessage(error));
            return [];
        }
    }

    const repoSourceMap = new Map();

    // 合并 BetterGI 本地官方仓库(bettergi-scripts-list-git)与 ABGI 远端仓库的路线列表。
    async function fetchRepoPathingFiles() {
        const results = [];
        const seen = new Set();
        const addPath = (relPath, source) => {
            const normalized = String(relPath || "").replace(/\\/g, "/").replace(/^\/+/, "");
            if (!normalized || !normalized.toLowerCase().endsWith(".json") || seen.has(normalized)) {
                return;
            }
            seen.add(normalized);
            repoSourceMap.set(normalized, source);
            results.push(normalized);
        };

        let localRepoCount = 0;
        try {
            const localFiles = unwrapData(await requestJson(
                "/api/moongazer/pathing-repo/files", "读取本地官方路线仓库"
            ));
            if (Array.isArray(localFiles)) {
                for (const item of localFiles) {
                    if (typeof item === "string") {
                        addPath(item, "localRepo");
                        localRepoCount += 1;
                    }
                }
            }
        } catch (error) {
            log.warn("读取本地官方路线仓库失败：{reason}", errorMessage(error));
        }

        let bridgeCount = 0;
        try {
            const payload = await requestJson("/api/abgiRepos/tree", "读取 ABGI 仓库目录");
            const tree = Array.isArray(payload?.tree) ? payload.tree : [];

            function walk(node, inPathing) {
                if (!node || typeof node !== "object") return;
                const rawPath = String(node.path || "").replace(/\\/g, "/").replace(/^\/+/, "");
                const nodeName = String(node.name || "").toLowerCase();
                const isPathingRoot = rawPath === "pathing" || (rawPath === "" && nodeName === "pathing");
                const underPathing = inPathing || isPathingRoot || rawPath.startsWith("pathing/");
                const children = Array.isArray(node.children) ? node.children : [];

                if (underPathing && children.length === 0 && rawPath.toLowerCase().endsWith(".json")) {
                    const relPath = rawPath.startsWith("pathing/") ? rawPath.slice("pathing/".length) : rawPath;
                    if (relPath) {
                        addPath(relPath, "abgiRepos");
                        bridgeCount += 1;
                    }
                    return;
                }
                for (const child of children) {
                    walk(child, underPathing);
                }
            }

            for (const rootNode of tree) {
                walk(rootNode, false);
            }
        } catch (error) {
            log.warn("读取 ABGI 仓库路线树失败：{reason}", errorMessage(error));
        }

        log.info("仓库路线索引加载完成：官方本地库 {local} 条，ABGI 仓库 {bridge} 条", localRepoCount, bridgeCount);
        return results;
    }

    // 优先从本地官方仓库安装，其次从 ABGI 远端仓库订阅安装到 User/AutoPathing。
    async function subscribeRepoPathing(relPath) {
        const normalized = String(relPath || "").replace(/\\/g, "/").replace(/^\/+/, "");
        const source = repoSourceMap.get(normalized);
        try {
            if (source === "localRepo") {
                const res = await postJson(
                    "/api/moongazer/pathing-repo/install",
                    { path: normalized },
                    "安装官方仓库路线 " + normalized
                );
                return res?.installed === true;
            }
            const res = await postJson(
                "/api/abgiRepos/subscribe",
                { category: "pathing", path: normalized, directory: false },
                "下载仓库路线 " + normalized
            );
            return res?.downloaded !== false;
        } catch (error) {
            log.warn("安装仓库路线 {path} 失败：{reason}", normalized, errorMessage(error));
            return false;
        }
    }

    // 对外只暴露规划器所需的读取、仓库检索及订阅方法。
    return {
        fetchSnapshots,
        pickSnapshot,
        fetchAccountExport,
        fetchPlanner,
        fetchCooldownRoutes,
        fetchLocalPathingFiles,
        fetchRepoPathingFiles,
        subscribeRepoPathing,
    };
}
