// 日志与归档业务接口模块，统一复用共享 Axios 客户端。
export const createLogsApi = (api) => ({
  // 日志相关
  getLog: () => api.get('/api/gitLog'),
  getGitCommits: (days = 7, repo = 'script') => api.get('/api/gitCommits', { params: { days, repo } }),
  getLogFiles: () => api.get('/api/logFiles'),
  getLogAnalysis: (file) => api.get('/api/logAnalysis', { params: { file } }),
  queryAutoLogs: (keyword = '') => {
    const params = {}
    if (keyword && keyword.trim()) {
      params.data = keyword.trim()
    }
    return api.get('/api/autoLog', { params })
  },
  
  // 归档
  getArchive: (params) => api.get('/archive', { params }),
  getArchiveList: () => api.get('/api/archiveList'),
  deleteArchive: (id) => api.delete(`/api/archive?id=${id}`),
  deleteAllArchive: () => api.delete(`/api/allArchives`),
  
  // 其他功能
  getOther: () => api.get('/other'),
})
