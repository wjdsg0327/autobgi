import { shallowRef, watch } from 'vue'

// 同键只保留一个线程；搜索是同步密集计算，直接终止才能立即取消。
export function createQueue() {
  const pending = new Map()
  const cancel = key => pending.get(key)?.()
  function ask(key, payload) {
    cancel(key)
    return new Promise((resolve, reject) => {
      const worker = new Worker(new URL('./gearWorker.js', import.meta.url), { type: 'module' })
      const stop = () => finish(reject, new DOMException('已取消', 'AbortError'))
      function finish(done, value) {
        if (pending.get(key) !== stop) return
        pending.delete(key)
        worker.terminate()
        done(value)
      }
      pending.set(key, stop)
      worker.onmessage = ({ data }) => 'error' in data ? finish(reject, Error(data.error || '配装计算失败')) : finish(resolve, data.answer)
      worker.onerror = e => finish(reject, Error(e.message || '计算线程加载失败'))
      worker.onmessageerror = () => finish(reject, Error('无法读取计算结果'))
      try { worker.postMessage(payload) } catch (e) { finish(reject, e) }
    })
  }
  return { ask, cancel, clear: () => [...pending.keys()].forEach(cancel) }
}

// 合并输入，卸载、换号或切换角色后旧结果不得更新界面。
export function useJob(store, key, request) {
  const result = shallowRef(null), busy = shallowRef(false), error = shallowRef('')
  watch(() => {
    const params = request()
    return store.ready && params && [store.source, store.presets, store.calculation, JSON.stringify(params)]
  }, (task, _, cleanup) => {
    result.value = null
    busy.value = !!task
    error.value = ''
    if (!task) return
    let active = true
    const timer = setTimeout(async () => {
      const [account, presets, gear, params] = task
      try {
        const answer = await store.queue.ask(key, { account, presets, gear, ...JSON.parse(params) })
        if (active) result.value = answer
      } catch (e) {
        if (active && e.name !== 'AbortError') error.value = e.message
      } finally { if (active) busy.value = false }
    }, 140)
    cleanup(() => { active = false; clearTimeout(timer); store.queue.cancel(key) })
  }, { immediate: true })
  return { result, busy, error }
}
