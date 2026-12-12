// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 同步望月 v0.6.2 的展示和计算规则，来源与许可见上级 LICENSE。
import {
  ACTIVITY_GROUPS,
  activity
} from "./activities.js";
import { gameDay, gameDayStart } from "./gameTime.js";
import { num, record, str } from "./json.js";
import { LONGEST, noticeFor, shownNotices } from "./notices.js";
import {
  STANDING_TASKS,
  standing
} from "./standingTasks.js";
import { text } from "../i18n.js";
const REPEATS = ["daily", "weekly", "days"];
const ANCHORS = ["start", "done"];
const MAX_REPEAT_DAYS = 365;
const EMPTY_TASKS = { version: 1, custom: [], checks: [], manual: [] };
function repeatDays(task) {
  return task.repeat === "daily" ? 1 : task.repeat === "weekly" ? 7 : task.days;
}
function taskRows(account, doc, now, notices = []) {
  const listed = shownNotices(notices, now).filter((n) => !n.wish && n.start <= now);
  const manual = doc.manual;
  const tick = (row) => {
    const judged = (row.auto === "done" || row.auto === "notDone") && !manual.includes(row.id);
    if (judged)
      return { ...row, judged, done: row.auto === "done" };
    const check = doc.checks.find(
      (c) => c.taskId === row.id && (c.until === void 0 ? c.period === row.periodKey : now < c.until)
    );
    return { ...row, judged, done: check?.done ?? false };
  };
  // 待办和活动时间线采用相同的活动时长上限，避免将长期开放内容列入限时待办。
  const events = (account.events ?? [])
    .filter(({ start, end }) => start <= now && now < end && end - start <= LONGEST)
    .map(({ id, start, end, counters }) => {
      const { name, group, tag } = activity(id);
      const progress = counters?.length ? { claimed: counters.filter((c) => c.claimed).length, total: counters.length } : void 0;
      return tick({
        kind: "event",
        id: `event:${id}`,
        periodKey: String(gameDay(start)),
        // 有阶梯奖励的活动需领取全部奖励，其他活动需手动勾选。
        auto: progress ? progress.claimed >= progress.total ? "done" : "notDone" : "manual",
        activityId: id,
        name,
        group,
        tag,
        progress,
        endsAt: end,
        notice: name === null ? void 0 : noticeFor(name, listed)
      });
    });
  const matched = new Set(events.map((e) => e.notice?.id));
  const noticed = listed.filter((n) => !matched.has(n.id)).map(
    (n) => tick({
      kind: "event",
      id: `notice:${n.id}`,
      periodKey: String(gameDay(n.start)),
      auto: "manual",
      activityId: null,
      name: n.label,
      group: "notice",
      endsAt: n.end,
      notice: n
    })
  );
  const sorted = [...events, ...noticed].sort(
    (a, b) => ACTIVITY_GROUPS.indexOf(a.group) - ACTIVITY_GROUPS.indexOf(b.group) || a.endsAt - b.endsAt || (a.activityId ?? 0) - (b.activityId ?? 0)
  );
  const standings = STANDING_TASKS.map((task) => {
    const { start, key, ...rest } = standing(task, account, now);
    return tick({
      kind: "standing",
      id: task,
      periodKey: key ?? String(gameDay(start)),
      task,
      ...rest
    });
  });
  const custom = doc.custom.map((task) => tick(customRow(task, doc.checks, now)));
  return [...sorted, ...standings, ...custom];
}
function customRow(task, checks, now) {
  const id = `custom:${task.id}`;
  const row = { kind: "custom", id, auto: "manual", custom: task };
  const today = gameDay(now);
  const every = repeatDays(task);
  if (today < task.startDay) {
    return { ...row, periodKey: String(task.startDay), startsAt: gameDayStart(task.startDay) };
  }
  if (task.anchor === "start") {
    const from = task.startDay + Math.floor((today - task.startDay) / every) * every;
    return { ...row, periodKey: String(from), endsAt: gameDayStart(from + every) };
  }
  let last;
  for (const check of checks) {
    const day = Number(check.period);
    if (check.taskId === id && check.done && Number.isInteger(day) && (last ?? day) <= day) {
      last = day;
    }
  }
  if (last !== void 0 && today < last + every) {
    return { ...row, periodKey: String(last), endsAt: gameDayStart(last + every) };
  }
  return { ...row, periodKey: String(today) };
}
function isPending(row) {
  return !row.done && !(row.kind === "custom" && row.startsAt !== void 0);
}
function toggleCheck(doc, rows, row, now) {
  if (row.judged)
    return doc;
  const checks = doc.checks.filter(
    (check) => check.taskId !== row.id && (check.until === void 0 ? rows.some((r) => r.id === check.taskId && r.periodKey === check.period) : now < check.until)
  );
  if (!row.done)
    checks.push(tickOf(row));
  return { ...doc, checks };
}
function toggleJudging(doc, row) {
  const checks = doc.checks.filter((check) => check.taskId !== row.id);
  if (doc.manual.includes(row.id)) {
    return { ...doc, manual: doc.manual.filter((id) => id !== row.id), checks };
  }
  if (row.auto === "done")
    checks.push(tickOf(row));
  return { ...doc, manual: [...doc.manual, row.id], checks };
}
function tickOf(row) {
  const check = { taskId: row.id, period: row.periodKey, done: true };
  return row.kind === "event" ? { ...check, until: row.endsAt } : check;
}
function saveCustomTask(doc, task) {
  const at = doc.custom.findIndex((t) => t.id === task.id);
  return { ...doc, custom: at < 0 ? [...doc.custom, task] : doc.custom.with(at, task) };
}
function removeCustomTask(doc, id) {
  return {
    ...doc,
    custom: doc.custom.filter((task) => task.id !== id),
    checks: doc.checks.filter((check) => check.taskId !== `custom:${id}`)
  };
}
function isValidCustomTask(task) {
  return parseCustomTask(task) !== void 0;
}
const isDays = (value) => Number.isInteger(value) && Number(value) >= 1 && Number(value) <= MAX_REPEAT_DAYS;
function parseCustomTask(value) {
  const raw = record(value) ?? {};
  const id = str(raw.id);
  const name = str(raw.name)?.trim();
  const repeat = REPEATS.find((r) => r === raw.repeat);
  const anchor = ANCHORS.find((a) => a === raw.anchor);
  const { startDay, days } = raw;
  if (!id || !name || !repeat || !anchor || !Number.isInteger(startDay))
    return void 0;
  if (repeat === "days" && !isDays(days))
    return void 0;
  return {
    id,
    name,
    repeat,
    days: isDays(days) ? days : 1,
    startDay: Number(startDay),
    anchor,
    note: str(raw.note) ?? ""
  };
}
function parseTasksDoc(text2) {
  if (text2 === null)
    return EMPTY_TASKS;
  let value;
  try {
    value = JSON.parse(text2);
  } catch {
    return EMPTY_TASKS;
  }
  const raw = record(value) ?? {};
  const custom = [];
  for (const item of Array.isArray(raw.custom) ? raw.custom : []) {
    const task = parseCustomTask(item);
    if (task && !custom.some((t) => t.id === task.id))
      custom.push(task);
  }
  const checks = (Array.isArray(raw.checks) ? raw.checks : []).flatMap((item) => {
    const check = record(item);
    const taskId = str(check?.taskId);
    const period = str(check?.period);
    const done = check?.done;
    if (!taskId || !period || typeof done !== "boolean")
      return [];
    const until = num(check?.until);
    return [until === void 0 ? { taskId, period, done } : { taskId, period, done, until }];
  });
  const listed = Array.isArray(raw.manual) ? raw.manual : [];
  const manual = [
    ...STANDING_TASKS.filter((task) => listed.includes(task)),
    ...new Set(listed.filter((id) => typeof id === "string" && /^event:\d+$/.test(id)))
  ];
  return { version: 1, custom, checks, manual };
}
const STYGIAN = "LEY_LINE_CHALLENGE";
function onTodo(row) {
  return row.kind !== "event" || row.activityId === null || activity(row.activityId).type !== STYGIAN;
}
function rowName(row) {
  switch (row.kind) {
    case "standing":
      return text.tasks.standing[row.task];
    case "event":
      return row.name ?? text.tasks.eventUnnamed(row.activityId ?? 0);
    case "custom":
      return row.custom.name;
  }
}
function rowCountdown(row) {
  if (row.kind === "custom")
    return row.startsAt === void 0 ? row.endsAt : void 0;
  return row.endsAt;
}
export {
  ANCHORS,
  EMPTY_TASKS,
  MAX_REPEAT_DAYS,
  REPEATS,
  isPending,
  isValidCustomTask,
  onTodo,
  parseTasksDoc,
  removeCustomTask,
  repeatDays,
  rowCountdown,
  rowName,
  saveCustomTask,
  taskRows,
  toggleCheck,
  toggleJudging
};
