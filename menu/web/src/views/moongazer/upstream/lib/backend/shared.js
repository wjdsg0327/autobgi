// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 校验望月计划与变化记录使用的 JSON 字段。
export const isRecord = value => value !== null && typeof value === "object" && !Array.isArray(value)
export const isOneOf = (list, value) => list.includes(value)
