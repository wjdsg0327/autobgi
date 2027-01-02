// 共享 Axios 客户端和仓库鉴权实例集中在此，业务模块只复用客户端。
import axios from 'axios'
import router from '../../router'

// 隐私模式或受限 WebView 可能禁止访问本地存储。
export function safeGetToken() {
  try {
    return localStorage.getItem('aBgiToken')
  } catch (_) {
    return null
  }
}

export function safeRemoveToken() {
  try {
    localStorage.removeItem('aBgiToken')
  } catch (_) {
    // 存储不可用时仍可跳转登录。
  }
}

const isCanceled = (error) => axios.isCancel(error) || error?.code === 'ERR_CANCELED' || error?.name === 'CanceledError'
let redirectingToLogin = false

// 两个客户端共用跳转锁，并保留会话过期时所在的完整路由。
function redirectToLogin() {
  if (redirectingToLogin) return
  const { path, fullPath } = router.currentRoute.value
  if (/^\/login\/?$/i.test(path)) return

  redirectingToLogin = true
  safeRemoveToken()
  console.warn('认证已过期，请重新登录')
  router.push({
    path: '/login',
    query: fullPath && fullPath !== '/' ? { redirect: fullPath } : undefined
  }).catch((error) => {
    console.warn('跳转登录页失败', error)
  }).finally(() => {
    redirectingToLogin = false
  })
}

// 创建axios实例
export const api = axios.create({
  baseURL: '', // 使用相对路径，让Vite代理处理
  timeout: 35000,
  headers: {
    'Content-Type': 'application/json'
  }
})

// 仓库请求始终通过 ABGI 自身的同源中转层，浏览器不会接触独立仓库服务地址。
export const repositoryApi = axios.create({
  baseURL: '',
  timeout: 35000,
  headers: { 'Content-Type': 'application/json' }
})

// 仓库路由挂载在 ABGI 的鉴权 /api 组下，第二个 Axios 实例也要携带 ABGI 令牌；管理员令牌由具体方法单独传递。
repositoryApi.interceptors.request.use(
  config => {
    const token = safeGetToken()
    if (token) {
      config.headers = config.headers || {}
      config.headers.Authorization = token
    }
    return config
  },
  error => Promise.reject(error)
)

repositoryApi.interceptors.response.use(
  response => response.data,
  error => {
    if (isCanceled(error)) return Promise.reject(error)
    if (error.response?.status === 401) {
      // 仓库管理员授权独立于 ABGI 会话；保留中转层原有的业务错误。
      const data = error.response.data
      const isRepositoryAdminError = error.config?.url?.startsWith('/api/abgiRepos/admin/') &&
        data?.status === 'error' && data?.code === 401 && !data.errorCode
      if (!isRepositoryAdminError) redirectToLogin()
    }
    return Promise.reject(error.response?.data || {
      error: '无法连接 ABGI 仓库中转服务，请确认 ABGI 服务已启动',
      statusCode: 0
    })
  }
)

export const repositoryFileURL = (path) => {
  const segments = String(path || '').split('/').filter(Boolean).map((segment) => encodeURIComponent(segment))
  return `/api/abgiRepos/files/${segments.join('/')}`
}

export const abgiTeamLogWebSocketURL = (id) => {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const token = safeGetToken() || ''
  const path = `/api/abgiTeam/connections/${encodeURIComponent(id)}/logs/ws`
  return `${protocol}//${window.location.host}${path}?token=${encodeURIComponent(token)}`
}

// 生成团酱远端屏幕共享地址，浏览器只携带团酱令牌，不直接暴露目标节点 API Key。
export const abgiTeamScreenStreamURL = (id, profile = 'balanced', request = {}) => {
  const token = safeGetToken() || ''
  const params = new URLSearchParams({
    token,
    profile: profile || 'balanced',
    session: request.sessionId || '', // 图流绑定当前观看页面，页面退出后后端能主动关闭。
    sequence: String(request.sequence || 0),
    _: `${Date.now()}-${Math.random().toString(36).slice(2)}`
  })
  return `/api/abgiTeam/connections/${encodeURIComponent(id)}/screen/stream?${params.toString()}`
}

// 与图流分离的页面生命周期连接，避免浏览器残留 img 请求让远端持续抓屏。
export const abgiTeamScreenSessionURL = () => {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const token = safeGetToken() || ''
  return `${protocol}//${window.location.host}/api/abgiTeam/screen/session?token=${encodeURIComponent(token)}`
}

const repositoryAdminFileURL = (category, path) => {
  const categorySegment = encodeURIComponent(String(category || '').trim())
  const pathSegments = String(path || '').split('/').filter(Boolean).map((segment) => encodeURIComponent(segment))
  return `/api/abgiRepos/admin/files/${categorySegment}/${pathSegments.join('/')}`
}

// 请求拦截器
api.interceptors.request.use(
  config => {
    if (process.env.NODE_ENV !== 'production') {
      console.log('API请求:', config.method?.toUpperCase(), config.url)
    }
    
    // 从 localStorage 获取 token 并添加到 Authorization 头
    const token = safeGetToken()
    if (config.sessionActionsAuth) {
      if (token) config.headers.Authorization = `Bearer ${token}`
      else delete config.headers.Authorization
    } else if (token) {
      config.headers.Authorization = token
    }
    
    return config
  },
  error => {
    return Promise.reject(error)
  }
)

// 响应拦截器
api.interceptors.response.use(
  response => {
    if (process.env.NODE_ENV !== 'production') {
      console.log('API响应:', response.status, response.config.url)
    }
    return response.data
  },
  error => {
    if (isCanceled(error)) return Promise.reject(error)

    // 1. 处理 401 未授权错误
    if (error.response && error.response.status === 401) {
      const requestUrl = error.config?.url || ''
      const isLoginApi = requestUrl.includes('/api/auth/login')

      if (isLoginApi) {
        return error.response.data || { code: 401, error: '用户名或密码错误' }
      }

      redirectToLogin()
      return Promise.reject(error)
    }

    // 兼容旧版后端：888 表示更新成功并已安排重启。
    if (error.response && error.response.status === 888) {
      console.warn('等待重启中，请稍后...')
      return {
        ...(error.response.data || {}),
        success: true,
        restartScheduled: true
      }
    }
  


    // 2. 只有完全没有收到 HTTP 响应时，才属于网络/连接错误。
    // Axios 的 ERR_BAD_RESPONSE 也可能代表后端真实返回了 502，不能覆盖后端中文错误。
    if (!error.response) {
      console.error('连接失败：后端未启动、网络异常或请求超时', error.message)
      const timeout = error.code === 'ECONNABORTED' || error.code === 'ETIMEDOUT'
      return Promise.reject({
        error_code: timeout ? 'NETWORK_TIMEOUT' : 'NETWORK_ERROR',
        error: timeout ? '请求超时，请稍后重试。' : '无法连接到后端服务，请确认服务已启动且网络正常。',
        cause: error
      })
    }

    // 3. 保留 HTTP 状态码，调用方才能区分业务错误与旧接口不存在。
    const responseData = error.response?.data
    if (typeof Blob !== 'undefined' && responseData instanceof Blob) {
      return responseData.text().then(text => {
        let payload = null
        try {
          payload = JSON.parse(text)
        } catch (_) {
          payload = null
        }
        return Promise.reject({
          ...(payload && typeof payload === 'object' ? payload : {}),
          error: payload?.error || payload?.message || '请求失败',
          statusCode: error.response.status
        })
      })
    }
    if (responseData && typeof responseData === 'object' && !Array.isArray(responseData)) {
      return Promise.reject({
        ...responseData,
        statusCode: error.response.status
      })
    }
    error.statusCode = error.response.status
    return Promise.reject(error)
  }
)
