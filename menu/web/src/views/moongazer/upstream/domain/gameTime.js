// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.1 的展示和计算规则，来源与许可见上级 LICENSE。
const HOUR = 36e5;
const DAY = 24 * HOUR;
const WEEK = 7 * DAY;
const WEEKLY_ANCHOR = 3 * DAY + 20 * HOUR;
const DAILY_ANCHOR = 20 * HOUR;
const DAY_SHIFT = 4 * HOUR;
const UTC8 = 8 * HOUR;
function last(now, anchor, period) {
  return Math.floor((now - anchor) / period) * period + anchor;
}
function lastDailyReset(now) {
  return last(now, DAILY_ANCHOR, DAY);
}
function lastWeeklyReset(now) {
  return last(now, WEEKLY_ANCHOR, WEEK);
}
function nextDailyReset(now) {
  return lastDailyReset(now) + DAY;
}
function nextWeeklyReset(now) {
  return lastWeeklyReset(now) + WEEK;
}
function monthDay(now, months, on) {
  const local = new Date(now + UTC8);
  return Date.UTC(local.getUTCFullYear(), local.getUTCMonth() + months, on, 4) - UTC8;
}
function lastMonthlyReset(now, on = 1) {
  const reset = monthDay(now, 0, on);
  return reset <= now ? reset : monthDay(now, -1, on);
}
function nextMonthlyReset(now, on = 1) {
  const reset = monthDay(now, 0, on);
  return reset > now ? reset : monthDay(now, 1, on);
}
function gameDay(now) {
  return Math.floor((now + DAY_SHIFT) / DAY);
}
function gameDayStart(day) {
  return day * DAY - DAY_SHIFT;
}
function gameDayOf(year, month, day) {
  return Date.UTC(year, month - 1, day) / DAY;
}
function gameDate(now) {
  const date = new Date(gameDay(now) * DAY);
  return {
    year: date.getUTCFullYear(),
    month: date.getUTCMonth() + 1,
    day: date.getUTCDate(),
    weekday: gameWeekday(now)
  };
}
function serverDate(ms) {
  const date = new Date(ms + UTC8);
  return { year: date.getUTCFullYear(), month: date.getUTCMonth() + 1, day: date.getUTCDate() };
}
const pad = (n) => String(n).padStart(2, "0");
function serverMonthDay(ms) {
  const { month, day } = serverDate(ms);
  return `${pad(month)}-${pad(day)}`;
}
function serverDay(ms) {
  return `${serverDate(ms).year}-${serverMonthDay(ms)}`;
}
function gameWeekday(now) {
  return Math.round((lastDailyReset(now) - WEEKLY_ANCHOR) / DAY) % 7;
}
function dailyResetsBetween(from, to) {
  return Math.max(0, Math.round((lastDailyReset(to) - lastDailyReset(from)) / DAY));
}
export {
  dailyResetsBetween,
  gameDate,
  gameDay,
  gameDayOf,
  gameDayStart,
  gameWeekday,
  lastDailyReset,
  lastMonthlyReset,
  lastWeeklyReset,
  nextDailyReset,
  nextMonthlyReset,
  nextWeeklyReset,
  serverDate,
  serverDay,
  serverMonthDay
};
