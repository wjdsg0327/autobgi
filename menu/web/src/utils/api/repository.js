// 仓库业务接口集中处理文件、订阅和管理员操作。
export const createRepositoryApi = (repositoryApi, repositoryFileURL) => {
  // 管理员文件路径由同一个模块统一编码，避免不同页面拼接规则不一致。
  const repositoryAdminFileURL = (category, path) => {
    const categorySegment = encodeURIComponent(String(category || '').trim())
    const pathSegments = String(path || '').split('/').filter(Boolean).map((segment) => encodeURIComponent(segment))
    return `/api/abgiRepos/admin/files/${categorySegment}/${pathSegments.join('/')}`
  }

  // 保持旧方法名与旧参数顺序，确保调用方无需迁移。
  const methods = {
  // ABGI 轻量仓库
  getRepositoryCategories: () => repositoryApi.get('/api/abgiRepos/categories'),
  getRepositoryTree: () => repositoryApi.get('/api/abgiRepos/tree'),
  // 下载仓库文件时透传进度回调，便于界面反馈大文件下载状态。
  downloadRepositoryFile: (path, onDownloadProgress) => repositoryApi.get(repositoryFileURL(path), {
    responseType: 'blob',
    timeout: 120000,
    onDownloadProgress
  }),
  // 目录订阅需要下载并校验完整脚本目录，允许较大的脚本仓库使用最长十分钟完成请求。
  subscribeRepositoryFile: (payload) => repositoryApi.post('/api/abgiRepos/subscribe', payload, {
    timeout: 10 * 60 * 1000
  }),
  // 本机订阅检查、批量更新和取消订阅共用仓库中转服务。
  getRepositorySubscriptions: (checkUpdate = true) => repositoryApi.get('/api/abgiRepos/subscriptions', {
    params: { checkUpdate: checkUpdate ? '1' : '0' }
  }),
  updateAllRepositorySubscriptions: () => repositoryApi.post('/api/abgiRepos/subscriptions/update-all', {}, { timeout: 10 * 60 * 1000 }),
  unsubscribeRepositoryItem: ({ category, path, deleteLocal = false }) => repositoryApi.delete('/api/abgiRepos/subscriptions', {
    data: { category, path, deleteLocal }
  }),
  // 上传清单可指定目标路径，原有直接传 File 的调用仍然可用。
  uploadRepositoryFiles: (files, category, code, onUploadProgress) => {
    const formData = new FormData()
    const selectedFiles = Array.from(files || [])
    selectedFiles.forEach((entry) => {
      const file = entry.file || entry
      formData.append('file', file, file.name)
      formData.append('path', entry.file ? entry.path : file.webkitRelativePath || file.name)
    })
    formData.append('category', category)
    return repositoryApi.post('/api/abgiRepos/upload', formData, {
      headers: {
        'Content-Type': 'multipart/form-data',
        'X-Repository-Code': code
      },
      timeout: 120000,
      onUploadProgress
    })
  },
  // 保留单文件调用入口，兼容仍按单个文件上传的旧页面。
  uploadRepositoryFile: (file, category, code) => methods.uploadRepositoryFiles([file], category, code),
  repositoryAdminLogin: (username, password) => repositoryApi.post('/api/abgiRepos/admin/login', { username, password }),
  // 第三个参数用于创建永久授权码；保留旧 ttlMinutes 参数以兼容已有调用方。
  repositoryCreateCode: (ttlMinutes, token, permanent = false, note = '') => repositoryApi.post('/api/abgiRepos/admin/codes', { ttlMinutes, permanent, note }, {
    headers: { 'X-Repository-Admin-Token': token }
  }),
  repositoryListCodes: (token) => repositoryApi.get('/api/abgiRepos/admin/codes', {
    headers: { 'X-Repository-Admin-Token': token }
  }),
  // 管理员可以撤销已经生成的限时或永久授权码，永久码删除后立即失效。
  repositoryAdminDeleteCode: (id, token) => repositoryApi.delete(`/api/abgiRepos/admin/codes/${encodeURIComponent(String(id || '').trim())}`, {
    headers: { 'X-Repository-Admin-Token': token }
  }),
  // 管理员移动和批量删除使用分类内的相对路径。
  repositoryAdminRenamePath: ({ category, fromPath, toPath }, token) => repositoryApi.post('/api/abgiRepos/admin/files/rename', { category, fromPath, toPath }, {
    headers: { 'X-Repository-Admin-Token': token }
  }),
  repositoryAdminBatchDelete: (items, token) => repositoryApi.post('/api/abgiRepos/admin/files/batch-delete', { items }, {
    headers: { 'X-Repository-Admin-Token': token }
  }),
  // 管理员可通过同一路由删除文件或目录，目录由仓库服务递归处理。
  repositoryAdminDeletePath: (category, path, token) => repositoryApi.delete(repositoryAdminFileURL(category, path), {
    headers: { 'X-Repository-Admin-Token': token }
  }),
  // 保留旧方法名，兼容其他仍按文件删除调用的页面。
  repositoryAdminDeleteFile: (category, path, token) => methods.repositoryAdminDeletePath(category, path, token),
  
  }
  return methods
}
