// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 从望月 v0.4.7 复用账号提醒的默认值、显示顺序与越界回退规则。
import { record } from "./json.js";
var AMOUNT_REMINDERS = ["resin", "realm"];
var LEAD_REMINDERS = [
  "commissions",
  "bosses",
  "welkin",
  "abyss",
  "theater",
  "stygian",
  "battlePass",
  "reputation",
  "shop",
  "events",
  "custom"
];
var PLAIN_REMINDERS = ["transformer"];
var CARD_REMINDERS = {
  daily: ["resin", "commissions", "realm", "bosses", "expeditions", "transformer", "welkin"],
  challenges: ["abyss", "theater", "stygian"],
  todo: ["battlePass", "reputation", "shop", "events", "custom"]
};
var LEAD_UNITS = ["hours", "days"];
var MAX_LEAD = 99;
var AMOUNT_MAX = { resin: 200, realm: 2400 };
var hours = (n) => ({ n, unit: "hours" });
var days = (n) => ({ n, unit: "days" });
var DEFAULT_REMINDERS = {
  resin: { on: true, amount: 160 },
  realm: { on: false, amount: 1600 },
  commissions: { on: true, lead: hours(4) },
  bosses: { on: true, lead: days(1) },
  expeditions: { on: false, each: false },
  transformer: { on: true },
  welkin: { on: true, lead: days(3) },
  abyss: { on: true, lead: days(2) },
  theater: { on: true, lead: days(2) },
  stygian: { on: true, lead: days(2) },
  battlePass: { on: false, lead: days(1) },
  reputation: { on: false, lead: days(1) },
  shop: { on: false, lead: days(3) },
  events: { on: false, lead: days(1) },
  custom: { on: false, lead: hours(4) }
};
var isAmount = (value, key) => Number.isInteger(value) && Number(value) >= 1 && Number(value) <= AMOUNT_MAX[key];
var isLeadCount = (value) => Number.isInteger(value) && Number(value) >= 1 && Number(value) <= MAX_LEAD;
// 无效的提前量保留此项默认值。
function parseLead(value, fallback) {
  const raw = record(value);
  const unit = LEAD_UNITS.find((u) => u === raw?.unit);
  const n = raw?.n;
  return unit && isLeadCount(n) ? { n, unit } : fallback;
}
// 逐项解析账号已保存的字段，允许读取仅覆盖部分开关的旧设置。
function parseReminderSettings(text) {
  let value;
  try {
    value = text === null ? {} : JSON.parse(text);
  } catch {
    value = {};
  }
  const raw = record(value) ?? {};
  const out = { ...DEFAULT_REMINDERS };
  const on = (key) => {
    const saved = record(raw[key])?.on;
    return typeof saved === "boolean" ? saved : DEFAULT_REMINDERS[key].on;
  };
  for (const key of AMOUNT_REMINDERS) {
    const amount = record(raw[key])?.amount;
    out[key] = {
      on: on(key),
      amount: isAmount(amount, key) ? amount : DEFAULT_REMINDERS[key].amount
    };
  }
  for (const key of LEAD_REMINDERS) {
    out[key] = { on: on(key), lead: parseLead(record(raw[key])?.lead, DEFAULT_REMINDERS[key].lead) };
  }
  for (const key of PLAIN_REMINDERS)
    out[key] = { on: on(key) };
  out.expeditions = { on: on("expeditions"), each: record(raw.expeditions)?.each === true };
  return out;
}
export {
  CARD_REMINDERS,
  parseReminderSettings
};
