import { api } from '@/utils/api/client'
import { onMounted, onBeforeUnmount, ref, shallowRef, toValue, watch } from 'vue'

// 复用 ABGI 的登录拦截器，数据源始终由运行 ABGI 的电脑解析。
export async function getData(endpoint, params = {}, signal) {
  const response = await api.get('/api/moongazer/' + endpoint.replace(/^\/+/, ''), { params, signal })
  return response.data
}

// 规划沿用望月客户端的 settings 文档格式，由服务端按 UID 原子保存。
export function savePlanner(uid, path, data, config = {}) {
  return api.put('/api/moongazer/planner', { uid, path, data }, config)
}

// 账号扩展文档保持与规划相同的目录校验和原子保存协议。
export function saveGear(uid, path, data, config = {}) {
  return api.put('/api/moongazer/gear', { uid, path, data }, config)
}
export function saveMaterials(uid, path, data, config = {}) {
  return api.put('/api/moongazer/materials', { uid, path, data }, config)
}
export function saveWishRadiance(payload, config = {}) {
  return api.put('/api/moongazer/wishes/radiance', payload, config)
}

// 公开索引共享请求与成功缓存；每位调用者独立取消，避免详情卸载中断其他页面。
const publicCache = new Map()
const publicPending = new Map()
export async function getPublicData(dataset, { signal, force } = {}) {
  if (signal?.aborted || !['spincrystals', 'characters', 'gear'].includes(dataset)) return null
  if (!force && publicCache.has(dataset)) return publicCache.get(dataset)
  let pending = publicPending.get(dataset)
  if (!pending) {
    pending = api.get('/api/moongazer/public-data/' + dataset)
      .then(envelope => {
        if (envelope && typeof envelope === 'object') publicCache.set(dataset, envelope)
        return envelope ?? null
      })
      .catch(() => publicCache.get(dataset) ?? null)
      .finally(() => publicPending.delete(dataset))
    publicPending.set(dataset, pending)
  }
  if (!signal) return pending
  return new Promise(resolve => {
    const cancel = () => { signal.removeEventListener('abort', cancel); resolve(null) }
    signal.addEventListener('abort', cancel, { once: true })
    pending.then(data => { signal.removeEventListener('abort', cancel); resolve(signal.aborted ? null : data) })
  })
}

// 账号文档与会话批次可以独立于快照更新，页面用同一次轮询信号重读当前打开的内容。
export function useMoongazerData(props, endpoint, getId, {
  param = 'uid', initial = null, parse = value => value, formatError = message => message,
} = {}) {
  const data = shallowRef(initial)
  const loading = ref(false)
  const error = ref('')
  let readCurrent

  // 目录、资源或归属改变时清空上一个结果并撤销它的请求，卸载时同样会执行清理。
  watch([() => toValue(endpoint), () => props.path, getId], ([name, path, id], _, cleanup) => {
    data.value = initial
    error.value = ''
    loading.value = Boolean(name && path && id)
    if (!loading.value) return
    const controller = new AbortController()
    let pending = false
    let refreshAfterPending = false
    let received = false
    let lastJSON
    cleanup(() => {
      controller.abort()
      // 资源切换后丢弃旧请求排队的刷新，避免旧请求结束时触发新资源读取。
      refreshAfterPending = false
      readCurrent = null
    })

    // 同一资源一次只读一遍。后台失败保留上次成功结果，下一次轮询即可重试。
    readCurrent = async () => {
      if (pending) {
        // 保存完成时若旧轮询仍在路上，排队一次读取，避免保存结果要等下一个周期才显示。
        refreshAfterPending = true
        return
      }
      pending = true
      try {
        const raw = await getData(name, { path, [param]: id }, controller.signal)
        if (controller.signal.aborted) return
        // 祈愿和时间线可能有大量记录，相同的响应沿用原对象，避免重新计算整页统计。
        const json = JSON.stringify(raw)
        if (!received || json !== lastJSON) {
          data.value = parse(raw)
          lastJSON = json
        }
        received = true
        error.value = ''
      } catch (cause) {
        if (!controller.signal.aborted && !received) error.value = formatError(cause?.error || cause?.message || '读取望月数据失败')
      } finally {
        pending = false
        if (!controller.signal.aborted) loading.value = false
        if (refreshAfterPending && !controller.signal.aborted && readCurrent) {
          refreshAfterPending = false
          readCurrent()
        }
      }
    }
    readCurrent()
  }, { immediate: true })

  // 手动重试、打开提醒和后台轮询共享正在进行的读取，慢请求可以正常结束。
  const refresh = () => readCurrent?.()
  watch(() => props.revision, refresh)
  return { data, loading, error, refresh }
}

// 背包和抽卡记录每次打开页面只读取一次共享目录，未配置时各自使用原有的缺图显示。
export function useMoongazerIconDirectory() {
  const directory = ref(null)
  const request = new AbortController()
  onMounted(async () => {
    try {
      const config = await api.get('/api/moongazer/config', { signal: request.signal })
      if (!request.signal.aborted) directory.value = config.projectDir || ''
    } catch {
      if (!request.signal.aborted) directory.value = ''
    }
  })
  onBeforeUnmount(() => request.abort())
  return directory
}

// 主题保留为浏览器偏好；旧版路径仅供首次设置预填，正式目录从服务端读取。
export function preference(key, fallback = '') {
  try { return localStorage.getItem('abgi.moongazer.' + key) ?? fallback }
  catch { return fallback }
}

export function savePreference(key, value) {
  try { localStorage.setItem('abgi.moongazer.' + key, value) }
  catch { /* 浏览器关闭本地存储时，本次查看仍可正常进行。 */ }
}
