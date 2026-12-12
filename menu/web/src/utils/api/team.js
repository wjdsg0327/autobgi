// 团队协同业务接口模块，统一复用共享 Axios 客户端。
export const createTeamApi = (api) => ({
  abgiScreenStatus: (params = {}) => api.get('/api/abgiScreen/status', { params }), // 查询指定画质档位状态，空参数兼容已有调用。

  // 团酱 ABGI 集群
  // 允许页面取消过期的节点列表请求，避免旧响应覆盖最新筛选状态。
  getAbgiTeamConnections: (options = {}) => api.get('/api/abgiTeam/connections', options),
  createAbgiTeamConnection: (payload) => api.post('/api/abgiTeam/connections', payload),
  updateAbgiTeamConnection: (id, payload) => api.put(`/api/abgiTeam/connections/${encodeURIComponent(id)}`, payload),
  setAbgiTeamConnectionEnabled: (id, enabled) => api.patch(`/api/abgiTeam/connections/${encodeURIComponent(id)}/enabled`, { enabled }),
  deleteAbgiTeamConnection: (id) => api.delete(`/api/abgiTeam/connections/${encodeURIComponent(id)}`),
  testAbgiTeamConnection: (id) => api.post(`/api/abgiTeam/connections/${encodeURIComponent(id)}/test`),
  getAbgiTeamStatus: (id, options = {}) => api.get(`/api/abgiTeam/connections/${encodeURIComponent(id)}/status`, options),
  // 读取指定节点的凯瑟琳工坊脚本，不读取当前服务器的脚本记录。
  getAbgiTeamManagedScripts: (id) => api.get(`/api/abgiTeam/connections/${encodeURIComponent(id)}/managed-scripts`),
  // 快捷操作携带明确的目标节点编号，密钥和远端接口转发均由后端处理。
  runAbgiTeamQuickAction: (connectionIds, action, nickname = '') => api.post('/api/abgiTeam/actions/quick', {
    connectionIds, action, nickname
  }, { timeout: 5 * 60 * 1000 + 15000 }),
  getAbgiTeamCatalog: (id) => api.get(`/api/abgiTeam/connections/${encodeURIComponent(id)}/catalog`),
  getAbgiTeamHotKeys: (id, options = {}) => api.get(`/api/abgiTeam/connections/${encodeURIComponent(id)}/hotkeys`, options),
  pressAbgiTeamHotKey: (id, key, options = {}) => api.post(`/api/abgiTeam/connections/${encodeURIComponent(id)}/hotkeys/press`, { key }, options),
  startAbgiTeamOneLong: (connectionIds, name) => api.post('/api/abgiTeam/actions/one-long/start', {
    connectionIds,
    name
  }, { timeout: 5 * 60 * 1000 + 15000 }),
  startAbgiTeamScriptGroups: (connectionIds, names) => api.post('/api/abgiTeam/actions/script-groups/start', {
    connectionIds,
    names
  }, { timeout: 5 * 60 * 1000 + 15000 }),
  getAbgiTeamScreenshot: (id, options = {}) => api.get(
    `/api/abgiTeam/connections/${encodeURIComponent(id)}/screenshot?_=${Date.now()}`,
    {
      responseType: 'blob',
      timeout: 30000,
      ...options
    }
  ),

})
