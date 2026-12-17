// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的展示和计算规则，来源与许可见上级 LICENSE。
import { BANNERS } from "./wishes.js";
const DAY = 864e5;
const LONGEST = 120 * DAY;
const WISH_ORDER = [301, 400, 302, 500];
// 未知账号默认国服，与上游提取 uidRegion 后的公告区服回退行为一致。
function regionOf(uid) {
  if (uid == null || !Number.isSafeInteger(uid) || uid <= 0)
    return "cn_gf01";
  switch (Math.floor(uid / 1e8)) {
    case 6:
      return "os_usa";
    case 7:
      return "os_euro";
    case 8:
      return "os_asia";
    case 18:
      return "os_asia";
    case 9:
      return "os_cht";
    default:
      return "cn_gf01";
  }
}
const unwrap = (name) => name.match(/^\u300c([^\u300c\u300d]*)\u300d(\u7948\u613f)?$/)?.[1] ?? name;
function detailOf(notice) {
  const rest = notice.title.startsWith(notice.name) ? notice.title.slice(notice.name.length) : notice.title;
  return rest.replace(/^\s*(\u6d3b\u52a8)?[\uff1a:]\s*/, "").trim();
}
function bannerOf(notice) {
  const name = notice.name.match(/\u300c([^\u300c\u300d]+)\u300d/)?.[1];
  if (!name)
    return void 0;
  return BANNERS.find((b) => b.name === name && b.from < notice.end && b.to > notice.start);
}
function arGate(notice) {
  for (const section of notice.sections ?? []) {
    for (const line of section.lines ?? []) {
      const match = line.match(/\u5192\u9669\u7b49\u9636\s*(?:\u2265|>=)\s*(\d+)/) ?? line.match(/Adventure Rank\s*(?:\u2265|>=|of)?\s*(\d+)/i);
      if (match)
        return Number(match[1]) > 1 ? Number(match[1]) : void 0;
    }
  }
  return void 0;
}
const key = (name) => name.toLowerCase().replace(/[\s"'\u300c\u300d\u300e\u300f\u201c\u201d\u2018\u2019]/g, "");
function parts(name) {
  const own = name.match(/^\u300c[^\u300d]+\u300d(.+)$/)?.[1] ?? name;
  return own.split(/[\s\u00b7\u30fb:\uff1a]+/).map(key).filter((part) => part.length >= 3 && /[\u4e00-\u9fff]/.test(part));
}
function sameEvent(a, b) {
  const [ka, kb] = [key(a), key(b)];
  if (ka === kb)
    return true;
  if (Math.min(ka.length, kb.length) >= 4 && (ka.includes(kb) || kb.includes(ka)))
    return true;
  const pb = parts(b);
  return parts(a).some((part) => pb.includes(part));
}
function noticeFor(name, notices) {
  const events = notices.filter((n) => !n.wish);
  return events.find((n) => key(n.name) === key(name)) ?? events.find((n) => sameEvent(name, n.name));
}
function shownNotices(notices, now) {
  const rank = (n) => {
    const order = n.banner ? WISH_ORDER.indexOf(n.banner.type) : -1;
    return order === -1 ? WISH_ORDER.length : order;
  };
  return notices.filter((n) => n.end > now && n.end - n.start <= LONGEST).map((n) => ({
    ...n,
    banner: n.wish ? bannerOf(n) : void 0,
    label: unwrap(n.name),
    detail: detailOf(n)
  })).toSorted(
    (a, b) => Number(a.start > now) - Number(b.start > now) || Number(b.wish) - Number(a.wish) || (a.wish ? rank(a) - rank(b) : 0) || a.end - b.end || a.start - b.start || a.id - b.id
  );
}
const UTC8 = 8 * 36e5;
const ROOM = 3 * DAY;
const FOLLOWS = 3 * 36e5;
const serverMidnight = (ms) => Math.floor((ms + UTC8) / DAY) * DAY - UTC8;
function timelineRows(notices) {
  const rows = [];
  for (const wish of [true, false]) {
    const own = [];
    for (const notice of notices.filter((n) => n.wish === wish).toSorted((a, b) => a.start - b.start)) {
      const row = own.find((r) => {
        const gap = notice.start - (r.at(-1)?.end ?? 0);
        return gap >= ROOM || Math.abs(gap) < FOLLOWS;
      });
      if (row)
        row.push(notice);
      else
        own.push([notice]);
    }
    rows.push(...own);
  }
  return rows;
}
const followedBy = (notice, next) => next !== void 0 && Math.abs(next.start - notice.end) < FOLLOWS;
// 同行前一活动的剩余时间优先占用空隙，两句倒计时需要至少六天；紧接时都隐藏。
const startFits = (notice, prev, now) => prev === void 0 ||
  (!followedBy(prev, notice) && (prev.start > now || notice.start - prev.end >= 2 * ROOM));
function timelineDays(notices, now) {
  const from = serverMidnight(Math.min(now, ...notices.map((n) => n.start))) - DAY;
  const to = serverMidnight(Math.max(now, ...notices.map((n) => n.end))) + 3 * DAY;
  return { from, days: Math.round((to - from) / DAY) };
}
export {
  LONGEST,
  arGate,
  bannerOf,
  detailOf,
  followedBy,
  noticeFor,
  regionOf,
  sameEvent,
  serverMidnight,
  shownNotices,
  startFits,
  timelineDays,
  timelineRows
};
