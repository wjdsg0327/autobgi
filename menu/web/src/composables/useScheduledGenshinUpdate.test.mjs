import { test } from 'node:test'
import assert from 'node:assert/strict'
import { useScheduledGenshinUpdate } from './useScheduledGenshinUpdate.mjs'

function fixture(savedId = '') {
  let result = { id: 'schedule-1', source: 'schedule', state: 'downloading', running: true, progress: 8 }
  let error = null
  let signal
  let delay
  let cancelled = 0
  const storage = new Map([['genshin-schedule-update-dismissed', savedId]])
  const monitor = useScheduledGenshinUpdate({
    async getGenshinUpdateStatus(requestSignal) {
      signal = requestSignal
      if (error) throw error
      return { status: 'success', data: { ...result } }
    }
  }, {
    storage: { getItem: key => storage.get(key), setItem: (key, value) => storage.set(key, value) },
    schedule: (_, ms) => { delay = ms; return 1 },
    unschedule: () => { cancelled++ }
  })
  return { monitor, storage, set: patch => { Object.assign(result, patch) }, fail: value => { error = value },
    get signal() { return signal }, get delay() { return delay }, get cancelled() { return cancelled } }
}

test('same ID stays hidden; explicit reopen survives polling and completion', async () => {
  const { monitor: m } = fixture()
  await m.refresh()
  assert.equal(m.open.value, true)
  m.close()
  await m.refresh()
  await m.refresh()
  assert.equal(m.open.value, false)
  m.reopen()
  await m.refresh()
  assert.equal(m.open.value, true)
  m.close()
  await m.refresh()
  assert.equal(m.open.value, false)
  m.dispose()
})

test('dismissal survives remount; hidden terminal result can be reopened', async () => {
  const f = fixture('schedule-1')
  f.set({ state: 'completed', running: false, progress: 100 })
  await f.monitor.refresh()
  assert.equal(f.monitor.open.value, false)
  assert.equal(f.monitor.task.value.state, 'completed')
  f.monitor.reopen()
  await f.monitor.refresh()
  assert.equal(f.monitor.open.value, true)
  f.monitor.dispose()
})

test('new scheduled task auto opens after a dismissed task', async () => {
  const f = fixture('schedule-1')
  await f.monitor.refresh()
  f.set({ id: 'schedule-2' })
  await f.monitor.refresh()
  assert.equal(f.monitor.open.value, true)
  assert.equal(f.monitor.task.value.id, 'schedule-2')
  f.monitor.dispose()
})

test('completion stays hidden until explicitly reopened', async () => {
  const f = fixture()
  await f.monitor.refresh()
  f.monitor.close()
  f.set({ state: 'failed', running: false, error: '下载失败' })
  await f.monitor.refresh()
  assert.equal(f.monitor.open.value, false)
  f.monitor.reopen()
  await f.monitor.refresh()
  assert.equal(f.monitor.open.value, true)
  assert.equal(f.monitor.task.value.error, '下载失败')
  f.monitor.dispose()
})

test('manual and idle tasks clear stale scheduled progress', async () => {
  for (const replacement of [
    { source: 'manual', id: 'manual-1' },
    { state: 'idle', running: false, id: '' }
  ]) {
    const f = fixture()
    await f.monitor.refresh()
    f.set(replacement)
    await f.monitor.refresh()
    assert.equal(f.monitor.task.value, null)
    assert.equal(f.monitor.open.value, false)
    f.monitor.reopen()
    assert.equal(f.monitor.open.value, false)
    f.monitor.dispose()
  }
})

test('connection errors preserve progress and reopen choice; dispose aborts polling', async () => {
  const f = fixture()
  await f.monitor.refresh()
  f.monitor.close()
  f.fail(new Error('offline'))
  await f.monitor.refresh()
  assert.equal(f.monitor.task.value.progress, 8)
  assert.equal(f.monitor.statusError.value, 'offline')
  assert.equal(f.delay, 5000)
  f.monitor.reopen()
  f.fail(null)
  await f.monitor.refresh()
  assert.equal(f.monitor.statusError.value, '')
  assert.equal(f.monitor.open.value, true)
  assert.equal(f.delay, 2000)
  f.monitor.dispose()
  assert.equal(f.signal.aborted, true)
  assert.ok(f.cancelled > 0)
})

test('old terminal tasks stay quiet; new terminal tasks after a baseline are shown', async () => {
  for (const state of ['completed', 'failed', 'cancelled', 'interrupted']) {
    const f = fixture()
    f.set({ state, running: false })
    await f.monitor.refresh()
    assert.equal(f.monitor.open.value, false)
    assert.equal(f.monitor.task.value, null)
    f.set({ id: 'schedule-2' })
    await f.monitor.refresh()
    assert.equal(f.monitor.open.value, true)
    assert.equal(f.monitor.task.value.state, state)
    f.monitor.close()
    await f.monitor.refresh()
    assert.equal(f.monitor.open.value, false)
    f.monitor.dispose()
  }
})

test('401 removes task details and stops further polling', async () => {
  const f = fixture()
  await f.monitor.refresh()
  f.fail({ response: { status: 401 } })
  await f.monitor.refresh()
  assert.equal(f.monitor.task.value, null)
  assert.equal(f.monitor.open.value, false)
  assert.equal(f.signal.aborted, true)
  f.fail(null)
  f.monitor.reopen()
  await f.monitor.refresh()
  assert.equal(f.monitor.task.value, null)
  f.monitor.dispose()
})

test('late response after disposal cannot open a dialog or schedule polling', async () => {
  let resolve
  let scheduled = false
  const m = useScheduledGenshinUpdate({ getGenshinUpdateStatus: () => new Promise(done => { resolve = done }) }, {
    storage: null, schedule: () => { scheduled = true }
  })
  const pending = m.refresh()
  m.dispose()
  resolve({ status: 'success', data: { id: 'late', source: 'schedule', running: true, state: 'downloading' } })
  await pending
  assert.equal(m.task.value, null)
  assert.equal(m.open.value, false)
  assert.equal(scheduled, false)
})
