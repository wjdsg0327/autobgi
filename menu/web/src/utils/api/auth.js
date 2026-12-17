// 认证与抽卡业务接口模块，统一复用共享 Axios 客户端。
export const createAuthApi = (api) => ({
  // 原神抽卡记录
  syncGacha: (payload) => api.post('/api/gacha/sync', payload, { timeout: 10 * 60 * 1000 }),
  syncMysAllGacha: () => api.post('/api/gacha/sync-mys-all', null, { timeout: 5 * 60 * 1000 }),
  getGachaAccounts: () => api.get('/api/gacha/accounts'),
  getGachaSummary: (params) => api.get('/api/gacha/summary', { params }),
  getGachaRecords: (params) => api.get('/api/gacha/records', { params }),
  // 认证相关
  login: (username, password) => api.post('/api/auth/login', { username, password }),
  getSystemConfig: () => api.get('/api/auth/getSystemConfig'),
})
