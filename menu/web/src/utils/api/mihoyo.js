// 米游社与战斗策略业务接口模块，统一复用共享 Axios 客户端。
export const createMihoyoApi = (api) => ({
  getImages: () => api.get('/api/images'),

  // 发送桌面截图
  sendImage: () => api.post('/api/sendImage'),

  //查看桌面图片
  viewImage: () => api.get('/api/aBgiJt?t=' + new Date().getTime()),

  // 米游社手动签到
  mysSignIn: () => api.post('/api/mysSignIn', null, { timeout: 5 * 60 * 1000 }),
  readCK: () => api.get('/api/ReadCk'),
  getMysQrcode: (params = {}) => api.post('/api/Qrcode', null, { params }),
  checkMysQrcode: (params = {}) => api.get('/api/Check', { params, timeout: 60000 }),
  fillMysLoginConfig: (loginResult) => api.post('/api/MysConfig/FillLogin', { login_result: loginResult }),
  fillMysCookieConfig: (loginResult) => api.post('/api/MysConfig/FillCookie', { login_result: loginResult }),
  fillMysCheckinConfig: (checkinList = [2]) => api.post('/api/MysConfig/FillCheckin', { checkin_list: checkinList }),
  fillBetterGICookieConfig: (loginResult) => api.post('/api/MysConfig/FillBetterGICookie', { login_result: loginResult }),
  // 米游社多账号签到管理
  getMysSignAccounts: () => api.get('/api/mys-sign/accounts'),
  createMysSignAccount: (payload) => api.post('/api/mys-sign/accounts', payload),
  updateMysSignAccount: (id, payload) => api.patch(`/api/mys-sign/accounts/${encodeURIComponent(id)}`, payload),
  updateMysSignCredentials: (id, loginResult) => api.put(`/api/mys-sign/accounts/${encodeURIComponent(id)}/credentials`, { loginResult }),
  deleteMysSignAccount: (id) => api.delete(`/api/mys-sign/accounts/${encodeURIComponent(id)}`),
  getMysSignLogs: (id) => api.get(`/api/mys-sign/accounts/${encodeURIComponent(id)}/logs`),
  startMysSignRun: (accountIds) => api.post('/api/mys-sign/runs', Array.isArray(accountIds) ? { accountIds } : {}),
  getMysSignRun: (batchId) => api.get(`/api/mys-sign/runs/${encodeURIComponent(batchId)}`),
  // 新账户中心使用统一路径，旧签到接口继续由历史页面调用。
  // 默认身份独立于浏览器当前选择，只有账户管理显式设置时才改变。
  getMysDefaultAccount: () => api.get('/api/mys/default-account'),
  setMysDefaultAccount: (selection) => api.put('/api/mys/default-account', selection),
  clearMysDefaultAccount: () => api.delete('/api/mys/default-account'),
  getMysAccounts: () => api.get('/api/mys/accounts'),
  // 摩拉状态查询不触发联网采集，也不依赖角色缓存是否可读。
  getMysMoraleStatuses: () => api.get('/api/mys/morale-status'),
  createMysAccount: (payload) => api.post('/api/mys/accounts', payload),
  updateMysAccount: (id, payload) => api.patch(`/api/mys/accounts/${encodeURIComponent(id)}`, payload),
  updateMysAccountCredentials: (id, credentials) => api.put(`/api/mys/accounts/${encodeURIComponent(id)}/credentials`, typeof credentials === 'string' ? { loginResult: credentials } : credentials),
  deleteMysAccount: (id) => api.delete(`/api/mys/accounts/${encodeURIComponent(id)}`),
  getMysAccountLogs: (id) => api.get(`/api/mys/accounts/${encodeURIComponent(id)}/logs`),
  startMysRun: (accountIds) => api.post('/api/mys/runs', Array.isArray(accountIds) ? { accountIds } : {}),
  getMysRun: (batchId) => api.get(`/api/mys/runs/${encodeURIComponent(batchId)}`),
  getMysAccountRoles: (id) => api.get(`/api/mys/accounts/${encodeURIComponent(id)}/roles`),
  refreshMysAccountRoles: (id) => api.post(`/api/mys/accounts/${encodeURIComponent(id)}/roles`),
  syncMysAccountBetterGI: (id) => api.post(`/api/mys/accounts/${encodeURIComponent(id)}/sync-bettergi`),
  getMysLegacyImportPreview: () => api.get('/api/mys/legacy-import'),
  importMysLegacyAccounts: (sources) => api.post('/api/mys/legacy-import', { sources }),
  // 显式传递 UID 与区服，页面切换账号不会借用全局当前面板。
  getMysCharacterInfo: (params = {}) => api.get('/api/MysCharacterInfo', { params }),
  refreshMysCharacterInfo: (params = {}) => api.post('/api/MysCharacterInfo/Refresh', null, { params, timeout: 180000 }),
  getAutoFightStrategyCharacters: () => api.get('/api/autoFightStrategy/characters'),
  getAutoFightStrategyCandidates: (name) => api.get('/api/autoFightStrategy/candidates', { params: { name } }),
  // 统一战斗策略工作台读取 BetterGI 本机 AutoFight 目录中的 TXT 与 JSON 文件。
  getAllAutoFightFiles: () => api.get('/api/autoFightStrategy/files'),
  getAutoFightFileContent: (path) => api.get('/api/autoFightStrategy/file', { params: { path } }),
  // 策略工作台读取望月最新角色快照，UID 为空时由服务端返回可选账号列表。
  getMoongazerStrategyPanel: (uid) => api.get('/api/autoFightStrategy/moongazer-panel', { params: uid ? { uid } : {} }),
  // TXT 工作区的文件和主机收藏接口与旧生成接口隔离。
  getTxtStrategyCatalog: () => api.get('/api/autoFightStrategy/txt/catalog'),
  getTxtStrategyFiles: () => api.get('/api/autoFightStrategy/txt/files'),
  getTxtStrategyFile: (path) => api.get('/api/autoFightStrategy/txt/file', { params: { path } }),
  validateTxtStrategy: (content) => api.post('/api/autoFightStrategy/txt/validate', { content }),
  saveTxtStrategy: (payload) => api.post('/api/autoFightStrategy/txt/save', payload),
  getTxtSnippets: () => api.get('/api/autoFightStrategy/txt/snippets'),
  createTxtSnippet: (payload) => api.post('/api/autoFightStrategy/txt/snippets', payload),
  updateTxtSnippet: (id, payload) => api.put(`/api/autoFightStrategy/txt/snippets/${encodeURIComponent(id)}`, payload),
  deleteTxtSnippet: (id, version) => api.delete(`/api/autoFightStrategy/txt/snippets/${encodeURIComponent(id)}`, { data: { version } }),
  getGeneratedAutoFightStrategy: (format = 'txt', fileName = '') => api.get('/api/autoFightStrategy/generated', { params: { format, fileName } }),
  // 获取覆盖全部内置角色的特性感知万能 JSON 战斗策略
  getUniversalAutoFightStrategy: () => api.get('/api/autoFightStrategy/universal-json'),
  generateAutoFightStrategy: (payload) => api.post('/api/autoFightStrategy/generate', payload),
  // AI 战斗策略请求支持外部取消，避免关闭抽屉或主动停止后旧响应继续回写页面。
  // AI 策略只读反馈聊天接口。
  chatAboutCombatStrategy: (payload, signal) => api.post('/api/ai/combat-strategy/chat', payload, { timeout: 95000, signal }),
  generateAutoFightStrategyWithAI: (payload, signal) => api.post('/api/ai/combat-strategy', payload, { timeout: 330000, signal }), // 为完整面板分析和服务端自动修复预留时间。
  generateCombatStrategyFromLog: (payload, signal) => api.post('/api/ai/combat-strategy/from-log', payload, { timeout: 180000, signal }), // 分析执行日志生成策略，并允许调用方取消耗时请求
  // 按日志名称匹配 Info.Name 并返回真实 fileName 和扫描警告；分析可取消，覆盖仅提交用户确认后的凭证。
  locateCombatLogStrategies: (payload, signal) => api.post('/api/ai/combat-strategy/log-optimization/candidates', payload, { signal }),
  analyzeCombatLogOptimization: (payload, signal) => api.post('/api/ai/combat-strategy/log-optimization/analyze', payload, { timeout: 310000, signal }),
  applyCombatLogOptimization: (token) => api.post('/api/ai/combat-strategy/log-optimization/apply', { token, confirmed: true }),
})
