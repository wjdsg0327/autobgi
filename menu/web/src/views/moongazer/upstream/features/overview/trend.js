// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
import { formatMonthDay, formatTime } from "../../lib/format.js";
const HOUR = 3_600_000;
const DAY = 24 * HOUR;
const HOURS = 7 * 24;
export const PLOT_WIDTH = 600;
export const PLOT_HEIGHT = 150;
function floor(ms, mode) {
    const date = new Date(ms);
    if (mode === "hour") date.setMinutes(0, 0, 0);
    else date.setHours(0, 0, 0, 0);
    if (mode === "month" || mode === "year") date.setDate(1);
    if (mode === "year") date.setMonth(0);
    return date.getTime();
}
function shift(start, mode, n) {
    if (mode === "hour") return start + n * HOUR;
    const date = new Date(start);
    if (mode === "day") date.setDate(date.getDate() + n);
    else if (mode === "month") date.setMonth(date.getMonth() + n);
    else date.setFullYear(date.getFullYear() + n);
    return date.getTime();
}
export function buildBuckets(snapshots, currency, mode, range, now) {
    const points = snapshots.flatMap((s)=>{
        const value = s.summary[currency];
        return value === null ? [] : [
            {
                at: s.takenAt,
                id: s.id,
                value
            }
        ];
    }).sort((a, b)=>a.at - b.at || a.id - b.id).filter((point, i, sorted)=>sorted[i + 1]?.at !== point.at);
    const first = points[0];
    const last = points.at(-1);
    if (!first || !last) return [];
    if (mode === "snapshot") {
        const from = range === "all" ? -Infinity : now - range * DAY;
        return points.flatMap((point, i)=>{
            const before = points[i - 1];
            if (point.at < from) return [];
            return [
                {
                    at: point.at,
                    value: point.value,
                    delta: before ? point.value - before.value : 0
                }
            ];
        });
    }
    const end = floor(Math.max(now, last.at), mode);
    let start = floor(first.at, mode);
    if (mode === "hour") start = Math.max(start, shift(end, mode, 1 - HOURS));
    if (mode === "day" && range !== "all") start = Math.max(start, shift(end, mode, 1 - range));
    let cursor = points.findIndex((p)=>p.at >= start);
    if (cursor === -1) cursor = points.length;
    let value = points[cursor - 1]?.value;
    const buckets = [];
    for(let at = start; at <= end; at = shift(at, mode, 1)){
        const until = shift(at, mode, 1);
        const before = value;
        for(let p = points[cursor]; p && p.at < until; p = points[cursor]){
            value = p.value;
            cursor += 1;
        }
        if (value !== undefined) {
            buckets.push({
                at,
                value,
                delta: before === undefined ? 0 : value - before
            });
        }
    }
    return buckets;
}
const pad = (n)=>String(n).padStart(2, "0");
export function bucketLabel(at, mode) {
    const date = new Date(at);
    if (mode === "year") return String(date.getFullYear());
    if (mode === "month") return `${date.getFullYear()}-${pad(date.getMonth() + 1)}`;
    if (mode === "day") return formatMonthDay(at);
    if (mode === "hour") return `${formatMonthDay(at)} ${pad(date.getHours())}:00`;
    return `${formatMonthDay(at)} ${formatTime(at)}`;
}
export function labelBuckets(buckets) {
    const last = buckets.length - 1;
    return [
        ...new Set([
            0,
            Math.round(last / 2),
            last
        ])
    ].flatMap((i)=>buckets[i] ?? []);
}
const round = (n)=>Math.round(n * 10) / 10;
export function plotSeries(buckets) {
    const values = buckets.map((b)=>b.value);
    const min = Math.min(...values);
    const max = Math.max(...values);
    const padding = (max - min) * 0.1 || Math.max(max * 0.05, 1);
    const low = Math.max(0, min - padding);
    const high = max + padding;
    const n = buckets.length;
    const x = (i)=>n === 1 ? PLOT_WIDTH / 2 : i / (n - 1) * PLOT_WIDTH;
    const y = (v)=>PLOT_HEIGHT - (v - low) / (high - low) * PLOT_HEIGHT;
    const steps = values.slice(1).map((v, i)=>` H${round(x(i + 1))} V${round(y(v))}`);
    const start = `M0 ${round(y(values[0] ?? low))}`;
    const line = n === 1 ? `${start} H${PLOT_WIDTH}` : start + steps.join("");
    return {
        line,
        area: `${line} V${PLOT_HEIGHT} H0 Z`,
        ticks: [
            0,
            1,
            2,
            3
        ].map((k)=>high - (high - low) * k / 3),
        point: (i)=>({
                x: x(i) / PLOT_WIDTH,
                y: y(values[i] ?? low) / PLOT_HEIGHT
            })
    };
}
const GAIN_SHARE = 2 / 3;
export function changeBars(buckets) {
    const gain = Math.max(0, ...buckets.map((b)=>b.delta));
    const loss = Math.max(0, ...buckets.map((b)=>-b.delta));
    const zero = loss === 0 ? 1 : Math.max(gain / (gain + loss), GAIN_SHARE);
    const bars = buckets.map(({ at, delta })=>{
        if (delta < 0) return {
            at,
            top: zero,
            height: -delta / loss * (1 - zero),
            loss: true
        };
        const height = gain === 0 ? 0 : delta / gain * zero;
        return {
            at,
            top: zero - height,
            height,
            loss: false
        };
    });
    return {
        zero,
        gain,
        bars
    };
}
