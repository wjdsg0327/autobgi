// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
export function record(value) {
    return typeof value === "object" && value !== null && !Array.isArray(value) ? value : undefined;
}
export function num(value) {
    return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}
export function count(value) {
    return num(value) ?? 0;
}
export function ms(value) {
    const seconds = num(value);
    return seconds === undefined ? undefined : seconds * 1000;
}
export function str(value) {
    return typeof value === "string" ? value : undefined;
}
export function list(value) {
    return Array.isArray(value) ? value : undefined;
}
export function size(value) {
    const object = record(value);
    return list(value)?.length ?? (object ? Object.keys(object).length : undefined);
}
export function idMap(value) {
    const map = new Map();
    for (const [key, entry] of Object.entries(record(value) ?? {})){
        const id = Number(key);
        const n = num(entry);
        if (Number.isInteger(id) && n !== undefined) map.set(id, n);
    }
    return map;
}
