import test from 'node:test'
import assert from 'node:assert/strict'

import {
  formatArchiveDate,
  groupArchiveRecords
} from './archiveRecords.helpers.mjs'

test('groupArchiveRecords groups records by title and keeps newest record first', () => {
  const groups = groupArchiveRecords([
    { id: 1, title: 'A', execute_time: '10m0s', created_at: '2026-06-01T08:00:00Z' },
    { id: 2, title: 'A', execute_time: '20m0s', created_at: '2026-06-02T08:00:00Z' },
    { id: 3, title: 'B', execute_time: '5m0s', created_at: '2026-06-01T08:00:00Z' }
  ])

  assert.equal(groups.length, 2)
  assert.equal(groups[0].title, 'A')
  assert.deepEqual(groups[0].records.map((record) => record.id), [2, 1])
  assert.equal(groups[0].recordCount, 2)
  assert.equal(groups[0].averageExecuteTime, '15m0s')
  assert.equal(groups[0].averageDurationMs, 15 * 60 * 1000)
})

test('groupArchiveRecords drops one max and one min when averaging three or more records', () => {
  const groups = groupArchiveRecords([
    { id: 1, title: 'A', execute_time: '10m0s', created_at: '2026-06-01T08:00:00Z' },
    { id: 2, title: 'A', execute_time: '20m0s', created_at: '2026-06-02T08:00:00Z' },
    { id: 3, title: 'A', execute_time: '40m0s', created_at: '2026-06-03T08:00:00Z' }
  ])

  assert.equal(groups[0].averageExecuteTime, '20m0s')
})

test('formatArchiveDate returns a compact local date and time', () => {
  assert.match(formatArchiveDate('2026-06-02T08:09:10Z'), /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/)
  assert.equal(formatArchiveDate(''), '-')
})
