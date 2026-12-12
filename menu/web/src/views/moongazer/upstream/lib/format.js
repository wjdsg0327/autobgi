// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { text } from "../i18n.js";
const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
export function startOfDay(ms) {
    const date = new Date(ms);
    date.setHours(0, 0, 0, 0);
    return date.getTime();
}
const pad = (n)=>String(n).padStart(2, "0");
export function formatWhen(ms, now = Date.now()) {
    const ago = now - ms;
    if (ago >= 0 && ago < MINUTE) return text.time.justNow;
    if (ago >= 0 && ago < HOUR) return text.time.minutesAgo(Math.floor(ago / MINUTE));
    if (ago >= 0 && ago < DAY) return text.time.hoursAgo(Math.floor(ago / HOUR));
    const days = Math.round((startOfDay(now) - startOfDay(ms)) / DAY);
    if (days === 1) return text.time.yesterday;
    if (days === 2) return text.time.dayBefore;
    const date = new Date(ms);
    const monthDay = `${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
    return date.getFullYear() === new Date(now).getFullYear() ? monthDay : `${date.getFullYear()}-${monthDay}`;
}
export function formatDateTime(ms) {
    const d = new Date(ms);
    return `${d.getFullYear()}-${formatMonthDay(ms)} ${formatTime(ms)}`;
}
export function formatDate(ms) {
    return `${new Date(ms).getFullYear()}-${formatMonthDay(ms)}`;
}
export function formatMonthDay(ms) {
    const d = new Date(ms);
    return `${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}
export function formatTime(ms) {
    const d = new Date(ms);
    return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
export function formatTimeWithSeconds(ms) {
    return `${formatTime(ms)}:${pad(new Date(ms).getSeconds())}`;
}
const grouped = new Intl.NumberFormat("en-US", {
    maximumFractionDigits: 0
});
const groupedDecimals = new Intl.NumberFormat("en-US", {
    maximumFractionDigits: 4
});
export function formatNumber(n) {
    return grouped.format(n);
}
let numberStyle = "wan";
export function setNumberStyle(style) {
    numberStyle = style;
}
const UNITS = {
    kmb: [
        [
            1e9,
            "B"
        ],
        [
            1e6,
            "M"
        ],
        [
            1e3,
            "K"
        ]
    ],
    wan: [
        [
            1e8,
            text.number.units.hundredMillion
        ],
        [
            1e4,
            text.number.units.tenThousand
        ]
    ]
};
const ROUND = {
    nearest: Math.round,
    up: Math.ceil,
    down: Math.floor
};
export function formatAmount(n, rounding = "nearest") {
    return amount(n, ROUND[rounding], 0);
}
export function formatAmounts(values) {
    let written = values.map((n)=>amount(n, Math.round, 0));
    for(let more = 1; more <= 3 && new Set(written).size < written.length; more++){
        written = values.map((n)=>amount(n, Math.round, more));
    }
    return written;
}
function amount(n, round, more) {
    if (Math.abs(n) < 10_000) return formatNumber(round(n));
    const units = UNITS[numberStyle];
    const at = units.findIndex(([size])=>Math.abs(n) >= size);
    const written = inUnit(n, units[at] ?? [
        1,
        ""
    ], round, more);
    const next = units[at - 1];
    return next && written.size >= next[0] ? inUnit(n, next, round, more).label : written.label;
}
function inUnit(n, [size, name], round, more) {
    const digits = (Math.abs(n / size) < 100 ? 1 : 0) + more;
    const value = round(n * 10 ** digits / size) / 10 ** digits;
    return {
        size: Math.abs(value) * size,
        label: text.number.unit(groupedDecimals.format(value), name)
    };
}
export function formatDelta(n) {
    const sign = n > 0 ? "+" : n < 0 ? "-" : "";
    return sign + formatAmount(Math.abs(n));
}
export const wayOf = (n)=>n > 0 ? "gain" : n < 0 ? "loss" : "same";
export const signedDelta = (n)=>({
        text: formatDelta(n),
        way: wayOf(n)
    });
export const movedTo = (from, to)=>({
        text: text.number.movedTo(to),
        way: wayOf(to - from)
    });
export function formatDuration(ms) {
    const minutes = Math.max(0, Math.floor(ms / MINUTE));
    const hours = Math.floor(minutes / 60);
    return hours > 0 ? text.time.hoursMinutes(hours, pad(minutes % 60)) : text.time.minutes(minutes);
}
export function maskUid(uid) {
    const digits = String(uid);
    return digits.charAt(0) + "•".repeat(digits.length - 1);
}
