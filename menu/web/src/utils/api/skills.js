// 技能与看板业务接口模块，统一复用共享 Axios 客户端。
export const createSkillsApi = (api) => ({
  getSkillList: (params) => api.get('/api/skill/list', { params }),
  getSkillDetail: (id) => api.get('/api/skill/detail', { params: { id } }),
  createSkill: (data) => api.post('/api/skill/create', data),
  updateSkill: (data) => api.post('/api/skill/update', data),
  deleteSkill: (id) => api.delete('/api/skill/delete', { params: { id } }),
  toggleSkill: (id) => api.post('/api/skill/toggle', null, { params: { id } }),
  runSkill: (data) => api.post('/api/skill/run', data, { timeout: 120000 }),
  runSkillStream: (data) => api.post('/api/skill/runStream', data, { timeout: 120000 }),
  getSkillRunLogs: (skillId) => api.get('/api/skill/runLogs', { params: { skillId } }),
  clearSkillRunLogs: (skillId) => api.delete('/api/skill/clearLogs', { params: { skillId } }),
  exportSkill: (id) => api.get('/api/skill/export', { params: { id } }),
  exportAllSkills: () => api.get('/api/skill/exportAll'),
  importSkills: (data) => api.post('/api/skill/import', data),

  // 矿产看板
  getOreDashboard: (profile) => api.get('/api/abundantOre/dashboard', { params: { profile } }),
  // 读取锄地一条龙路线、冷却、收益和运行历史看板。
  getAutoHoeingOneDragonDashboard: (profile) => api.get('/api/autoHoeingOneDragon/dashboard', { params: { profile } }),
  // 立即保存指定账户的锄地脚本黑名单。
  saveAutoHoeingBlacklist: (payload) => api.put('/api/autoHoeingOneDragon/blacklist', payload),
  // 读取锄地脚本源拾取模板和保留模板。
  getAutoHoeingPickupItems: () => api.get('/api/autoHoeingOneDragon/pickupItems'),
  // 将源拾取模板复制到保留目录。
  addAutoHoeingPickupItem: (path) => api.post('/api/autoHoeingOneDragon/pickupItems', { path }),
  // 删除保留目录中的拾取模板。
  deleteAutoHoeingPickupItem: (path) => api.delete('/api/autoHoeingOneDragon/pickupItems', { data: { path } }),
  // 读取 ABGI 原生调试路线生成器的配置组和手动字段。
  getAutoHoeingGeneratorOptions: () => api.get('/api/autoHoeingOneDragon/generator/options'),
  // 根据配置组或手动参数生成调试路线目录。
  generateAutoHoeingDebugRoutes: (payload) => api.post('/api/autoHoeingOneDragon/generator/generate', payload, { timeout: 120000 }),
  getFishingDashboard: (profile) => api.get('/api/autoFishingTeyvat/dashboard', { params: { profile } }), // 读取指定记录标识的钓鱼点和昼夜冷却状态。
  backupFishingArchive: () => api.post('/api/autoFishingTeyvat/archive/backup'), // 手动备份当前钓鱼冷却记录。
  resetFishingArchive: (payload) => api.post('/api/autoFishingTeyvat/archive/reset', payload), // 清理指定点位时段或整条记录标识。
  getFishingConfigurations: () => api.get('/api/autoFishingTeyvat/configurations'), // 列出已有配置组中的钓鱼脚本实例。
  getFishingSettings: (groupName, arrayPosition) => api.get('/api/autoFishingTeyvat/settings', { params: { groupName, arrayPosition } }), // 读取选中钓鱼实例的字段定义和当前配置。
  saveFishingSettings: (payload) => api.put('/api/autoFishingTeyvat/settings', payload), // 携带版本标识保存当前实例实际修改的设置。

  // 发现营养袋脚本的账号文件，刷新时同时更新可选账号。
  getEatStatisticsAccounts: () => api.get('/api/EatStatistics/accounts'),
  // 按账号读取独立库存快照，省略账号时保持旧版默认账户行为。
  getEatStatistics: (account) => api.get('/api/EatStatistics', { params: { account } }),
  // 红血/复活统计
  getRedBloodStats: (days = 7, source = '') => api.get('/api/redBlood/stats', { params: { days, source } })
})
