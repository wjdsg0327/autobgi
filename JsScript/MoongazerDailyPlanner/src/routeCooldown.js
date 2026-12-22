// 冷却文件由清单的 saved_files 保留，时间计算统一使用毫秒。
const STORE_PATH = "local/route-cd.json";
const HOUR_MS = 3600 * 1000;
const DAY_MS = 24 * HOUR_MS;
const BEIJING_OFFSET_MS = 8 * HOUR_MS;

// JSON 根对象、模式分组和记录都必须是普通对象结构，排除空值与数组。
function isObject(value) {
    return value !== null && typeof value === "object" && !Array.isArray(value);
}

// 路线统一使用正斜杠，保证 Windows 路径与接口路径能够互相匹配。
function normalizePath(relPath) {
    return relPath.replace(/\\/g, "/");
}

// 按模式恢复有效记录；文件缺失、读取失败或 JSON 损坏时安全使用空对象。
function readStore(storePath) {
    const store = Object.create(null);
    try {
        const parsed = JSON.parse(file.readTextSync(storePath));
        if (!isObject(parsed)) {
            return store;
        }
        for (const mode of ["gather", "fight"]) {
            if (!isObject(parsed[mode])) {
                continue;
            }
            const records = Object.create(null);
            for (const [relPath, record] of Object.entries(parsed[mode])) {
                if (!isObject(record) || !Number.isFinite(record.expireAt)) {
                    continue;
                }
                // 同一路径存在不同斜杠形式时，保留较晚的冷却截止时间。
                const path = normalizePath(relPath);
                if (!records[path] || records[path].expireAt < record.expireAt) {
                    records[path] = { expireAt: record.expireAt };
                }
            }
            store[mode] = records;
        }
    } catch (_) {
        return Object.create(null);
    }
    return store;
}

// 通过固定 UTC+8 偏移计算下一个北京时间 04:00，不依赖机器本地时区。
function nextFightReset(nowMs) {
    const beijingDayStart = Math.floor((nowMs + BEIJING_OFFSET_MS) / DAY_MS) * DAY_MS;
    const resetAt = beijingDayStart + 4 * HOUR_MS - BEIJING_OFFSET_MS;
    return resetAt > nowMs ? resetAt : resetAt + DAY_MS;
}

// 每次加载创建独立存储实例，同一路径的采集与讨伐冷却分别保存。
export function loadRouteCooldownStore(uid) {
    // UID 仅保留文件名安全字符；未指定账号时兼容旧版共享文件。
    const safeUid = uid == null ? "" : String(uid).trim().replace(/[^a-zA-Z0-9_-]/g, "");
    const storePath = safeUid ? "local/route-cd-" + safeUid + ".json" : STORE_PATH;
    const store = readStore(storePath);
    return {
        // 截止时刻等于当前时间即视为过期，仅查询指定模式下的记录。
        isOnCooldown(relPath, mode, nowMs = Date.now()) {
            const record = store[mode]?.[normalizePath(relPath)];
            return record !== undefined && record.expireAt > nowMs;
        },

        // 采集冷却 48 小时，讨伐冷却到下一个北京时间 04:00。
        markExecuted(relPath, mode, nowMs = Date.now(), durationMs = null) {
            if (mode !== "gather" && mode !== "fight") {
                throw new Error("路线冷却模式只支持 gather 或 fight。");
            }
            const path = normalizePath(relPath);
            // 自定义时长用于未确认路线短冷却，默认仍沿用原有模式周期。
            const expireAt = Number.isFinite(durationMs) && durationMs > 0
                ? nowMs + durationMs
                : (mode === "gather" ? nowMs + 48 * HOUR_MS : nextFightReset(nowMs));

            // 每次执行后清理所有模式的过期记录，避免持久化文件持续增长。
            for (const savedMode of Object.keys(store)) {
                for (const [savedPath, record] of Object.entries(store[savedMode])) {
                    if (record.expireAt <= nowMs) {
                        delete store[savedMode][savedPath];
                    }
                }
                if (Object.keys(store[savedMode]).length === 0) {
                    delete store[savedMode];
                }
            }
            if (!store[mode]) {
                store[mode] = Object.create(null);
            }
            store[mode][path] = { expireAt };
            file.writeTextSync(storePath, JSON.stringify(store, null, 2));
        },

        // 指定模式时仅导出该组冷却，省略模式才合并全部记录。
        toSet(mode, nowMs = Date.now()) {
            const paths = new Set();
            const groups = mode === undefined ? Object.values(store) : [store[mode] || {}];
            for (const records of groups) {
                for (const [relPath, record] of Object.entries(records)) {
                    if (record.expireAt > nowMs) {
                        paths.add(relPath);
                    }
                }
            }
            return paths;
        }
    };
}
