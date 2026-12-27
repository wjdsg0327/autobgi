// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：解析保留和废弃标记。许可见 ../../upstream/LICENSE。
import { byGuidDown, lockable } from "./ingame.js";
import { record } from "../../upstream/domain/json.js";
const markOf = (marks, { guid }) => guid !== void 0 && Object.hasOwn(marks, guid) ? marks[guid] : void 0;
function toggleMark(marks, artifacts, artifact, mark) {
  if (!lockable(artifact))
    return marks;
  const had = new Set(artifacts.filter(lockable).map(({ guid }) => guid));
  const [newest = artifact.guid] = [...had].sort(byGuidDown);
  const { [artifact.guid]: before, ...others } = marks;
  const left = Object.entries(others).filter(
    ([guid]) => had.has(guid) || byGuidDown(guid, newest) < 0
  );
  return { ...Object.fromEntries(left), ...before !== mark && { [artifact.guid]: mark } };
}
function withoutDropped(found, marks) {
  const isDropped = (artifact) => markOf(marks, artifact) === "drop";
  const all = found.slots.flatMap(({ seeds }) => seeds);
  if (!all.some(({ artifact }) => isDropped(artifact)))
    return found;
  const broken = all.some(({ artifact, together }) => together && isDropped(artifact));
  return {
    ...found,
    slots: found.slots.map((slot) => ({
      ...slot,
      seeds: slot.seeds.filter(({ artifact }) => !isDropped(artifact)).map(({ together, ...seed }) => ({ ...seed, ...!broken && together && { together } }))
    }))
  };
}
function parseMarks(saved) {
  const marks = Object.entries(record(saved) ?? {}).flatMap(
    ([guid, mark]) => /^\d+$/.test(guid) && (mark === "keep" || mark === "drop") ? [[guid, mark]] : []
  );
  return Object.fromEntries(marks);
}
export {
  markOf,
  parseMarks,
  toggleMark,
  withoutDropped
};
