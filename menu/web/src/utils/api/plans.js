// 计划与脚本屋业务接口模块，统一复用共享 Axios 客户端。
export const createPlansApi = (api) => ({
  // 启动配置组
  startGroups: (names) => {
    const payload = Array.isArray(names) ? names : [names]
    return api.post('/api/startGroups', payload, { timeout: 5 * 60 * 1000 })
  },

  getOneLongPlanList: () => api.get('/api/oneLongPlan/list'),
  getOneLongPlanDetail: (id) => api.get('/api/oneLongPlan/detail', { params: { id } }),
  addOneLongPlan: (payload) => api.post('/api/oneLongPlan/add', payload),
  updateOneLongPlan: (payload) => api.post('/api/oneLongPlan/update', payload),
  deleteOneLongPlan: (id) => api.delete('/api/oneLongPlan/delete', { params: { id } }),
  runOneLongPlan: (id) => api.post('/api/oneLongPlan/run', null, { params: { id } }),

  getCharacterPlanList: () => api.get('/api/characterPlan/list'),
  getCharacterPlanDetail: (id) => api.get('/api/characterPlan/detail', { params: { id } }),
  // 脚本表单以配置组为中心，一次保存并自动备份，角色计算无需背包账户。
  getCultivationScript: (group = '') => api.get('/api/characterPlan/script/editor', { params: { group } }),
  getCultivationScriptCharacters: (params = {}) => api.get('/api/characterPlan/script/characters', { params }),
  calculateCultivationScript: (characters, signal) => api.post('/api/characterPlan/script/calculate', { characters }, { timeout: 120000, signal }),
  saveCultivationScript: (payload) => api.post('/api/characterPlan/script/save', payload),
  restoreCultivationScript: (payload) => api.post('/api/characterPlan/script/restore', payload),
  getCharacterPlanCharacters: (params = {}) => api.get('/api/characterPlan/characters', { params }),
  // 工作台以服务端预览为写入依据，预算计算预留远程资料首次缓存的时间。
  getCharacterPlanContext: (params = {}) => api.get('/api/characterPlan/context', { params }),
  previewCharacterPlan: (payload) => api.post('/api/characterPlan/preview', payload, { timeout: 120000 }),
  calculateCharacterPlanBudget: (payload, signal) => api.post('/api/characterPlan/budget', payload, { timeout: 300000, signal }),
  syncCharacterPlan: (payload) => api.post('/api/characterPlan/sync', payload, { timeout: 120000 }),
  // 已全部删空的计划也可按历史组重新计算，修正外部程序写回的旧材料目标。
  recalculateCharacterPlanGroups: (payload) => api.post('/api/characterPlan/recalculate', payload, { timeout: 120000 }),
  bindCharacterPlans: (payload) => api.post('/api/characterPlan/bind', payload, { timeout: 120000 }), // 旧计划整组绑定后一起同步。
  getCharacterPlanHistory: () => api.get('/api/characterPlan/history'),
  // 需要恢复的记录须经用户确认备份丢失后再删除，同步中的记录由后端拒绝。
  deleteCharacterPlanHistory: (id, confirmRecoveryLoss = false) => api.delete('/api/characterPlan/history', { params: { id, confirmRecoveryLoss } }),
  restoreCharacterPlan: (payload) => api.post('/api/characterPlan/restore', payload, { timeout: 120000 }),
  // 面板身份和背包库存独立传递，空字符串账号明确表示根目录中的兼容数据。
  getCharacterPlanInfo: (name, options = {}) => api.get('/api/characterPlan/info', { params: { name, ...options }, timeout: 120000 }),
  addCharacterPlan: (payload) => api.post('/api/characterPlan/add', payload),
  updateCharacterPlan: (payload) => api.post('/api/characterPlan/update', payload),
  deleteCharacterPlan: (id, payload = {}) => api.delete('/api/characterPlan/delete', { params: { id }, data: payload }),
  runCharacterPlan: (id) => api.post('/api/characterPlan/run', null, { params: { id } }),

  // BetterGI 历史版本查询仍由更新页面使用，不属于脚本屋旧接口。
  queryHistoryVersion: (jsName) => api.get('/api/js/QueryHistoryVersion', { params: { jsName } }),
  bgiRollbackHistoryVersion: (payload) => api.post('/api/js/BgiRollbackHistoryVersion', payload),

  // 脚本屋统一通过仓库压缩包完成查询、安装、更新、删除和历史回滚。
  getNewScriptHouseNames: () => api.get('/api/newScriptHouse/jsNames', { timeout: 5 * 60 * 1000 }),
  getNewScriptHouseScripts: (search) => api.get('/api/newScriptHouse/scripts?search=' + encodeURIComponent(search || '')),
  // 更新详情只读取最近两条提交，弹窗关闭时可取消请求。
  getNewScriptHouseChanges: (jsName, signal, limit = 2) => api.get('/api/newScriptHouse/changes', { params: { jsName, limit }, timeout: 2 * 60 * 1000, signal }),
  updateNewScriptHouseJs: (name) => api.post(`/api/newScriptHouse/update/${encodeURIComponent(name)}`, null, { timeout: 5 * 60 * 1000 }),
  batchUpdateNewScriptHouse: () => api.post('/api/newScriptHouse/batchUpdate', null, { timeout: 10 * 60 * 1000 }),
  subscribeNewScriptHouseScript: (scriptName) => api.post(
    '/api/newScriptHouse/subscribe?ScriptName=' + encodeURIComponent(scriptName),
    null,
    { timeout: 10 * 60 * 1000 }
  ),
  deleteNewScriptHouseScript: (name) => api.post('/api/newScriptHouse/delete', { name }),
  getNewScriptHouseHistory: (jsName) => api.get('/api/newScriptHouse/history', { params: { jsName } }),
  rollbackNewScriptHouseHistory: (payload) => api.post('/api/newScriptHouse/rollback', payload),
})
