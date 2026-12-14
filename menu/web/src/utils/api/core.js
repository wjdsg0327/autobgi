// 核心状态与宏录制业务接口模块，统一复用共享 Axios 客户端。
export const createCoreApi = (api) => ({
  getStatus: () => api.get('/api/index'),
  setWebTheme: (webTheme) => api.post('/api/setWebTheme', { WebTheme: webTheme }),
  indexSX: (instanceId) => api.post('/api/indexSX', { instanceId }), // 绑定旧实例的 POST 避免断线重放导致新进程再次重启。
  updateABgi: () => api.post('/api/updateABgi'),
  getHomeFavoriteMenus: () => api.get('/api/homeMenu/favorites'),
  saveHomeFavoriteMenu: (payload) => api.post('/api/homeMenu/favorites', payload),
  reorderHomeFavoriteMenus: (menuKeys) => api.post('/api/homeMenu/favorites/reorder', { menuKeys }),
  deleteHomeFavoriteMenu: (menuKey) => api.delete('/api/homeMenu/favorites', { params: { menuKey } }),

  // 桌面宏录制
  getMacros: () => api.get('/api/macro/list'),
  getMacroDetail: (id) => api.get(`/api/macro/detail/${encodeURIComponent(id)}`),
  startMacroRecord: (payload) => api.post('/api/macro/startRecord', payload),
  stopMacroRecord: () => api.post('/api/macro/stopRecord'),
  getMacroStatus: () => api.get('/api/macro/status'),
  playMacro: (id, payload) => api.post(`/api/macro/play/${encodeURIComponent(id)}`, payload),
  stopMacroPlay: () => api.post('/api/macro/stopPlay'),
  deleteMacro: (id) => api.delete(`/api/macro/${encodeURIComponent(id)}`),
  updateMacro: (id, payload) => api.put(`/api/macro/${encodeURIComponent(id)}`, payload),
  exportMacro: (id) => api.get(`/api/macro/export/${encodeURIComponent(id)}`, { responseType: 'blob', timeout: 120000 }),
  getMacroPreview: (id) => api.get(`/api/macro/preview/${encodeURIComponent(id)}`, { responseType: 'blob', timeout: 120000 }),
  importMacro: (file) => {
    const formData = new FormData()
    formData.append('file', file)
    return api.post('/api/macro/import', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000
    })
  },

  // MaaFramework 相关接口。
  // Maa 快速搭建工作台接口。旧接口继续保留，便于已有页面和脚本兼容。
})
