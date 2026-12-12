import assert from 'node:assert/strict'
import test from 'node:test'

import {
  appendBoundedTeamLog,
  buildMonitorRefreshQueue,
  eligibleTeamLogIds,
  intersectionCatalogs,
  isHotKeyRequestCurrent,
  isTeamLogEventCurrent,
  monitorProgressLabel,
  monitorProgressPercent,
  normalizeMonitorStatus,
  normalizeTeamHotKeyCatalog,
  summarizeActionResults,
  teamLogReconnectDelay,
  validateTeamAddress,
  validateTeamApiKey
} from './abgiTeam.helpers.mjs'

test('intersectionCatalogs preserves the first catalog order', () => {
  const catalogs = [
    { oneLongs: ['每日', '锄地', '每日'] },
    { oneLongs: ['锄地', '每日'] },
    { oneLongs: ['每日', '其他', '锄地'] }
  ]
  assert.deepEqual(intersectionCatalogs(catalogs, 'oneLongs'), ['每日', '锄地'])
})

test('summarizeActionResults groups known states and treats invalid states as failed', () => {
  assert.deepEqual(summarizeActionResults([
    { status: 'success' }, { status: 'failed' }, { status: 'unknown' },
    { status: 'busy' }, { status: 'unexpected' }
  ]), { success: 1, failed: 2, unknown: 1, busy: 1 })
})

test('team key requires a letter and number while allowing safe symbols', () => {
  assert.equal(validateTeamApiKey('abc123-456789!'), '')
  assert.equal(validateTeamApiKey(' abc123456789 '), '')
  assert.match(validateTeamApiKey('abcdefghijkl'), /数字/)
  assert.match(validateTeamApiKey('123456789012'), /字母/)
  assert.match(validateTeamApiKey('abc123 456789'), /空白/)
  assert.equal(validateTeamApiKey('', false), '')
})

test('team address accepts only an HTTP origin', () => {
  assert.equal(validateTeamAddress('https://abgi.example:8083/'), '')
  assert.match(validateTeamAddress('ftp://abgi.example'), /HTTP/)
  assert.match(validateTeamAddress('https://user:pass@abgi.example'), /无效/)
  assert.match(validateTeamAddress('https://abgi.example/base'), /协议、主机和端口/)
})

test('monitor status is normalized and progress accepts fractions or percentages', () => {
  const status = normalizeMonitorStatus({
    runtime: { group: '每日 [2/8]', ExpectedToEnd: '明日', progress: '3 / 12', running: true },
    sampledAt: '2026-09-03T12:00:00Z'
  })
  assert.equal(status.group, '每日 [2/8]')
  assert.equal(Object.hasOwn(status, 'expectedToEnd'), false)
  assert.equal(status.running, true)
  assert.equal(status.sampledAt, '2026-09-03T12:00:00Z')
  assert.equal(monitorProgressPercent(status), 25)
  assert.equal(monitorProgressLabel(status), '[3/12]')
  assert.equal(monitorProgressPercent({ progress: '42.4%' }), 42)
  assert.equal(monitorProgressPercent({ group: '任务==(已经结束)' }), 100)
})

test('monitor refresh queue prioritizes focus and skips hidden or pending nodes', () => {
  assert.deepEqual(buildMonitorRefreshQueue({
    connectionIds: ['a', 'b', 'c', 'd'],
    visibleIds: ['a', 'c'],
    focusedId: 'd',
    pendingIds: ['c']
  }), ['d', 'a'])
})

test('team log eligibility uses visible enabled nodes only while the page is visible', () => {
  const connections = [{ id: 'a', enabled: true }, { id: 'b', enabled: false }, { id: 'c' }]
  assert.deepEqual(eligibleTeamLogIds({ connections, visibleIds: ['a', 'b'], pageVisible: true }), ['a'])
  assert.deepEqual(eligibleTeamLogIds({ connections, visibleIds: ['a', 'c'], pageVisible: false }), [])
})

test('team log helpers bound retained content and guard stale socket events', () => {
  assert.equal(teamLogReconnectDelay(0), 1000)
  assert.equal(teamLogReconnectDelay(3), 8000)
  assert.equal(teamLogReconnectDelay(99), 15000)
  assert.equal(appendBoundedTeamLog('1\n2\n', '3\n4\n', 3, 100), '2\n3\n4\n')
  assert.ok(appendBoundedTeamLog('', 'abcdefghij', 10, 5).length <= 5)
  assert.ok(new TextEncoder().encode(appendBoundedTeamLog('', '甲乙丙丁', 10, 7)).length <= 7)
  assert.equal(isTeamLogEventCurrent({ generation: 4 }, 4), true)
  assert.equal(isTeamLogEventCurrent({ generation: 4 }, 3), false)
})

test('team hot keys are normalized, filtered and sorted with system actions first', () => {
  assert.deepEqual(normalizeTeamHotKeyCatalog({
    system: [
      { name: '未来动作', key: ' F9 ' },
      { name: '游戏截图', key: 'F11' },
      { name: '启动停止BetterGI', key: 'F8' },
      { name: '暂停当前脚本/独立任务', key: 'F10' },
      { name: '日志与状态窗口展示开关', key: 'F7' },
      { name: '未配置', key: ' ' }
    ],
    custom: [
      { id: 7, name: '跳跃', key: ' space ' },
      { id: 8, name: '', key: 'K' },
      { id: 0, name: '无效', key: 'L' }
    ]
  }), {
    system: [
      { name: '启动停止BetterGI', key: 'F8' },
      { name: '日志与状态窗口展示开关', key: 'F7' },
      { name: '暂停当前脚本/独立任务', key: 'F10' },
      { name: '游戏截图', key: 'F11' },
      { name: '未来动作', key: 'F9' }
    ],
    custom: [{ id: 7, name: '跳跃', key: 'space' }]
  })
})

test('hot key request guard rejects responses from a previous focused node', () => {
  const state = { targetKey: 'node-b', sequence: 4 }
  assert.equal(isHotKeyRequestCurrent(state, 'node-b', 4), true)
  assert.equal(isHotKeyRequestCurrent(state, 'node-a', 4), false)
  assert.equal(isHotKeyRequestCurrent(state, 'node-b', 3), false)
})
