// 脚本组与采集管理业务接口模块，统一复用共享 Axios 客户端。
export const createScriptGroupApi = (api) => ({
  getListGroups: () => api.get('/api/scriptGroup/listGroups'),
  getScriptGroupWorkspace: () => api.get('/api/scriptGroup/workspace'),
  saveScriptGroupPreference: (payload) => api.put('/api/scriptGroup/workspace/groupPreference', payload),
  reorderScriptGroups: (groupNames) => api.post('/api/scriptGroup/workspace/groupOrder', { groupNames }),
  updateScriptGroupCategories: (payload) => api.put('/api/scriptGroup/workspace/groupCategories', payload),
  createScriptGroupCollection: (payload) => api.post('/api/scriptGroup/workspace/collections', payload),
  updateScriptGroupCollection: (id, payload) => api.put(`/api/scriptGroup/workspace/collections/${id}`, payload),
  deleteScriptGroupCollection: (id) => api.delete(`/api/scriptGroup/workspace/collections/${id}`),
  reorderScriptGroupCollections: (kind, ids) => api.post('/api/scriptGroup/workspace/collections/reorder', { kind, ids }),
  saveScriptGroupWorkspaceSettings: (payload) => api.put('/api/scriptGroup/workspace/settings', payload),
  migrateScriptGroupWorkspace: (payload) => api.post('/api/scriptGroup/workspace/migrate', payload),
  createScriptGroup: (name) => api.post('/api/scriptGroup/createGroup', { name }),
  getLocalJsScripts: () => api.get('/api/scriptGroup/localJsScripts'),
  getLocalPathingFiles: () => api.get('/api/scriptGroup/localPathingFiles'),
  getLocalKeyMouseScripts: () => api.get('/api/scriptGroup/localKeyMouseScripts'),
  // 读取配置组所有的地图追踪
  listPathingUpdatePaths: () => api.get('/api/scriptGroup/listPathingUpdatePaths'),
  //查询配置组项目详情
  getGroupDetail: (groupName) => api.post('/api/scriptGroup/groupDetail', { groupName }),
  // 编排画布提交有序项目及设置增量，携带文件版本以检测 BetterGI 的并发修改。
  saveGroupFlow: (payload) => api.post('/api/scriptGroup/saveProjectSettings', payload),
  deleteGroupFlow: (groupName, revision) => api.delete('/api/scriptGroup/group', { params: { groupName, revision } }),
  // 使用脚本清单声明的表单读取参数，尚未保存到配置组的脚本也能立即编辑。
  getFlowScriptParameters: (key) => api.get('/api/bgiFlow/resources/settings', { params: { key } }),
  getGroupConfigOptions: () => api.get('/api/scriptGroup/configOptions'), // 获取配置组可用的本地战斗策略选项。
  saveProjectSettings: (groupName, projects, config, revision) => api.post('/api/scriptGroup/saveProjectSettings', { groupName, projects, ...(config === undefined ? {} : { config }), ...(revision === undefined ? {} : { revision }) }), // 统一保存项目和组设置补丁，省略新增参数时兼容原有调用。
  getAutoArtifactsPro: () => api.get('/api/getAutoArtifactsPro'),
  getAutoArtifactsPro2: () => api.get('/api/getAutoArtifactsPro2'),
  getHarvest: () => api.get('/harvest'),
  getBg: () => api.get('/bg'),
  getOneLong: () => api.get('/onelong'),
  getError: () => api.get('/error'),
  getCalculateTaskEnabledList: () => api.get('/CalculateTaskEnabledList'),
  // 旅行者札记只切换本地背包扫描账户，米游社实时背包使用独立的 getBagInfo 接口。
  getBagStatistics: (bagAccount) => api.get('/api/BagStatistics', { params: { bagAccount } }),
  getBagScanAccounts: () => api.get('/api/BagStatistics/accounts'),
  // 弹窗先读取各角色缓存，自动更新只同步需要补齐的角色，手动刷新会重新获取库存。
  getBagOverflow: (signal) => api.get('/api/BagStatistics/overflow', { signal }),
  // 每个角色由后端控制远端请求超时，多角色合计可能超过客户端默认时限；关闭弹窗可取消。
  refreshBagOverflow: (force, signal) => api.post('/api/BagStatistics/overflow/refresh', { force }, { signal, timeout: 0 }),
  getBagStatisticsPreference: () => api.get('/api/BagStatistics/preference'),
  saveBagStatisticsPreference: (payload) => api.put('/api/BagStatistics/preference', payload),
  addBagStatistics: (name) => api.post(`/api/BagStatistics/ADD?name=${encodeURIComponent(name)}`),
  deleteBagStatistics: (name) => api.delete(`/api/BagStatistics/DELETE?name=${encodeURIComponent(name)}`),
  getAutoMondayRecords: () => api.get('/api/autoMonday/records'),
  // 读取 ActivitySwitchNotice 最近一次识别快照，页面按分段状态展示未知值。
  getActivitySwitchNoticeRecords: () => api.get('/api/activitySwitchNotice/records'),
  getCDAwareAutoGather: (status = '3') => api.get('/api/CD-Aware-AutoGather/ReadInfo', { params: { status } }),
  hotKeyQuery: () => api.get('/api/HotKeyConfig/HotKeyQuery'),
  pressHotKey: (key) => api.post('/api/HotKeyConfig/PressKey?key=' + encodeURIComponent(key), null),
  getUserHotKeyShortcuts: () => api.get('/api/HotKeyConfig/UserHotKeys'),
  saveUserHotKeyShortcut: (payload) => api.post('/api/HotKeyConfig/UserHotKeys', payload),
  deleteUserHotKeyShortcut: (id) => api.delete('/api/HotKeyConfig/UserHotKeys', { params: { id } }),
  // 采集管理
  getCollectionManagement: (name) => api.get('/api/CDCollectionManagement/list', { params: { name } }),
  getAllUserFiles: () => api.get('/api/CDCollectionManagement/AllUserFile'),
  getPickupHistory: (name) => api.get('/api/CDCollectionManagement/ReadPickup', { params: { name } }),
  getBackpackMaterial: (folderName) => api.get('/api/CDCollectionManagement/backpackMaterial', { params: { folderName } }),
  getCollectionMaterialRoutes: (name, material, options = {}) => api.get('/api/CDCollectionManagement/materialRoutes', {
    params: {
      name,
      material,
      exact: Boolean(options.exact),
      latestOnly: options.latestOnly !== false
    }
  }),
  getCookingRecipes: () => api.get('/api/CDCollectionManagement/cookingRecipes'),
  addCookingRoutes: (payload) => api.post('/api/CDCollectionManagement/addCookingRoutes', payload, {
    timeout: 660000
  }),
  getCollectionScriptCatalog: () => api.get('/api/scriptGroup/listAllGroups'),
  createCollectionFolder: (payload) => api.post('/api/CDCollectionManagement/createFolder', payload),
  // 修改采集管理文件夹名称，并由后端返回新的目录路径。
  renameCollectionFolder: (payload) => api.post('/api/CDCollectionManagement/renameFolder', payload),
  createCollectionScript: (payload) => api.post('/api/CDCollectionManagement/createScript', payload),
  deleteCollectionNode: (payload) => api.post('/api/CDCollectionManagement/deleteNode', payload),
  // 批量删除已选中的采集路线。
  deleteCollectionRoutes: (payload) => api.post('/api/CDCollectionManagement/deleteRoutes', payload),
  // 批量切换采集路线的启用状态。
  toggleCollectionRoutes: (payload) => api.post('/api/CDCollectionManagement/toggleRoutes', payload),
  resetCollectionCooldown: (payload) => api.post('/api/CDCollectionManagement/resetCooldown', payload), // 重置指定账户下所选路线的采集冷却。
  getCollectionBlacklists: (name) => api.get('/api/CDCollectionManagement/blacklists', { params: { name } }),
  createCollectionBlacklistItem: (payload) => api.post('/api/CDCollectionManagement/blacklists', payload),
  updateCollectionBlacklistItem: (payload) => api.put('/api/CDCollectionManagement/blacklists', payload),
  deleteCollectionBlacklistItem: (payload) => api.delete('/api/CDCollectionManagement/blacklists', { data: payload }),
  exportCollectionRoutes: (payload) => api.post('/api/CDCollectionManagement/exportRoutes', payload, {
    responseType: 'blob',
    timeout: 120000
  }),
  importCollectionRoutes: (file, targetPath) => {
    const formData = new FormData()
    formData.append('file', file)
    formData.append('targetPath', targetPath)
    return api.post('/api/CDCollectionManagement/importRoutes', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000
    })
  },
  // 更新是否加入背包统计
  CDAllMaterial : () => api.post('/api/CD-Aware-AutoGather/CDAllMaterial'),
  // 一键更新全部材料
  UpdateAllCD : () => api.post('/api/CD-Aware-AutoGather/UpdateAllCD'),
  
})
