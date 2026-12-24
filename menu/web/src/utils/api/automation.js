import { AI_MONITOR_TASK } from '../aiMonitorCron.mjs' // 监控任务按记录编号运行。

// 定时任务与更新业务接口模块，统一复用共享 Axios 客户端。
export const createAutomationApi = (api) => ({
  getTaskCronList: () => api.get('/api/taskCron/list'),
  getAvailableTaskCronNames: () => api.get('/api/taskCron/getTasks'),
  // 获取脚本管理中已经保存的队列供定时任务选择。
  getTaskCronScriptQueues: () => api.get('/api/taskCron/scriptQueues'),
  addTaskCron: (payload) => api.post('/api/taskCron/add', payload),
  updateTaskCron: (payload) => api.post('/api/taskCron/update', payload),
  pauseTaskCron: (id) => api.post(`/api/taskCron/pause?id=${id}`),
  
  resumeTaskCron: (id) => api.post(`/api/taskCron/resume?id=${id}`),
  // 删除定时任务
  removeTaskCron: (id, entryID) => api.post(`/api/taskCron/remove?id=${id}&EntryID=${encodeURIComponent(entryID || '')}`),
  // 监控只传记录编号；其他任务传 data，有记录编号时一并传给后端以读取备注。
  AtOnceRunTaskCron: (type, data, id) => {
    const url = `/api/taskCron/AtOnceRun?type=${encodeURIComponent(type)}`
    if (type === AI_MONITOR_TASK) return api.post(`${url}&id=${encodeURIComponent(id)}`)

    const idParam = id !== undefined && id !== null && id !== '' ? `&id=${encodeURIComponent(id)}` : ''
    return api.post(`${url}&data=${encodeURIComponent(data || '')}${idParam}`)
  },

  // 脚本管理：读取脚本列表。
  getScriptManagementList: () => api.get('/api/scriptManagement/list'),
  // 脚本管理：读取脚本详情。
  getScriptManagementDetail: (id) => api.get('/api/scriptManagement/detail', { params: { id } }),
  // 脚本管理：新增脚本记录。
  createScriptManagement: (payload) => api.post('/api/scriptManagement/create', payload),
  // 脚本管理：更新脚本记录。
  updateScriptManagement: (payload) => api.post('/api/scriptManagement/update', payload),
  // 脚本管理：删除脚本记录。
  deleteScriptManagement: (id) => api.delete('/api/scriptManagement/delete', { params: { id } }),
  // 脚本管理：启动脚本记录。
  runScriptManagement: (payload) => api.post('/api/scriptManagement/run', payload),
  // 脚本管理：按选择顺序创建串行脚本队列。
  queueScriptManagement: (payload) => api.post('/api/scriptManagement/queue', payload),
  // 脚本管理：查询串行脚本队列状态。
  getScriptManagementQueueStatus: (id) => api.get('/api/scriptManagement/queue/status', { params: { id } }),
  // 脚本管理：查询已保存的脚本队列。
  getScriptManagementQueues: () => api.get('/api/scriptManagement/queues'),
  // 脚本管理：查询指定脚本队列详情。
  getScriptManagementQueueDetail: (id) => api.get('/api/scriptManagement/queue/detail', { params: { id } }),
  // 脚本管理：新增脚本队列。
  createScriptManagementQueue: (payload) => api.post('/api/scriptManagement/queue/create', payload),
  // 脚本管理：更新脚本队列名称和脚本顺序。
  updateScriptManagementQueue: (payload) => api.post('/api/scriptManagement/queue/update', payload),
  // 脚本管理：删除脚本队列。
  deleteScriptManagementQueue: (id) => api.delete('/api/scriptManagement/queue/delete', { params: { id } }),
  // 脚本管理：运行已保存的脚本队列。
  runScriptManagementQueue: (id) => api.post('/api/scriptManagement/queue/run', { id }),
  // 脚本管理：中止正在运行的脚本队列。
  abortScriptManagementQueue: (id) => api.post('/api/scriptManagement/queue/abort', { id }),


  // 日志自动化行为编排
  getLogAutomationBehaviors: () => api.get('/api/logKeyword/behaviors'),
  getLogAutomationRules: () => api.get('/api/logKeyword/rules'),
  createLogAutomationRule: (payload) => api.post('/api/logKeyword/rules', payload),
  updateLogAutomationRule: (payload) => api.put('/api/logKeyword/rules', payload),
  deleteLogAutomationRule: (id) => api.delete('/api/logKeyword/rules', { params: { id } }),

  // 自动化管理：读取条件、动作和资源目录，账号与材料选项由服务端生成。
  getAutomationCatalog: () => api.get('/api/automation/catalog', { params: { includeMaterials: false } }),
  // 按当前账号或记录读取材料和数量；切换身份时可以取消旧请求。
  getAutomationInventoryMaterials: (params, signal) => api.get('/api/automation/materials', { params, signal }),
  // 自动化管理：读取已保存的自动化规则。
  getAutomationRules: () => api.get('/api/automation/rules'),
  // 自动化管理：新增自动化规则。
  createAutomationRule: (payload) => api.post('/api/automation/rules', payload),
  // 自动化管理：更新指定自动化规则。
  updateAutomationRule: (id, payload) => api.put(`/api/automation/rules/${encodeURIComponent(id)}`, payload),
  // 自动化管理：删除指定自动化规则。
  deleteAutomationRule: (id) => api.delete(`/api/automation/rules/${encodeURIComponent(id)}`),
  // 自动化管理：校验规则并返回可读错误列表。
  validateAutomationRule: (id, payload) => api.post(`/api/automation/rules/${encodeURIComponent(id)}/validate`, payload),
  // 自动化管理：生成规则命中和动作执行的预览。
  previewAutomationRule: (id, payload) => api.post(`/api/automation/rules/${encodeURIComponent(id)}/preview`, payload),
  // 自动化管理：立即执行一条规则，启动 BetterGI 可能需要等待就绪检测完成。
  runAutomationRule: (id, payload) => api.post(`/api/automation/rules/${encodeURIComponent(id)}/run`, payload, { timeout: 10 * 60 * 1000 }),
  // 自动化管理：读取规则执行记录。
  getAutomationRuns: (params = {}) => api.get('/api/automation/runs', { params }),
  // 自动化管理：读取单条执行记录并重试其中失败动作。
  getAutomationRun: (id) => api.get(`/api/automation/runs/${encodeURIComponent(id)}`),
  // 自动化管理：重试失败动作也可能包含一条龙启动，使用同样的长超时。
  retryAutomationRun: (id) => api.post(`/api/automation/runs/${encodeURIComponent(id)}/retry`, {}, { timeout: 10 * 60 * 1000 }),

  GetAppInfo: () => api.get('/api/appInfo'),

  // 更新说明
  getUpdateNotes: () => api.get('/api/updateNotes'),

  // BGI更新
  uploadBgi: (file) => {
    const formData = new FormData()
    formData.append('file', file)
    return api.post('/api/uploadBgi', formData, {
      headers: {
        'Content-Type': 'multipart/form-data'
      },
      timeout: 10 * 60 * 1000 // 10 分钟
    })
  }
  ,
  // 版本检查相关
  aBgiGetCurrentVersion: (config = {}) => api.get('/api/aBgiUpdate/version', config),
  aBgiGetLastVersion: () => api.post('/api/aBgiUpdate/GetLastVersion'),
  // 新的合并接口：获取当前和最新版本并返回 canUpdate
  aBgiGetVersions: () => api.get('/api/aBgiUpdate/GetBgiVersion'),
  // 更新请求只负责启动后台任务，后续进度由状态接口提供。
  aBgiUpdate: () => api.post('/api/aBgiUpdate/Update', {}, { timeout: 30 * 1000 }),
  aBgiUpdateStatus: () => api.get('/api/aBgiUpdate/Status'),
  // 中文注释：仓库配置保存在服务端，所有浏览器和更新入口共用当前选择。
  getBgiUpdateRepositories: () => api.get('/api/UpdateBgi/Repositories'),
  saveBgiUpdateRepositories: (payload) => api.put('/api/UpdateBgi/Repositories', payload),
  // 中文注释：携带页面确认过的仓库身份，防止其他页面切源后下载错误的更新包。
  downloadBgi: (payload = {}) =>
    api.post(
      '/api/UpdateBgi/Download',
      payload,
      {
        timeout: 10 * 60 * 1000 // 10 分钟
      }
    ),
  getBgiDownloadStatus: () => api.get('/api/UpdateBgi/DownloadStatus'),

  // 技能管理
})
