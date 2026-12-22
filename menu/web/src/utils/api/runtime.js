// 系统运行与配置业务接口模块，统一复用共享 Axios 客户端。
export const createRuntimeApi = (api) => ({
  // 系统操作
  startOneLong: (data) => api.post('/api/oneLong/startOneLong', data, { timeout: 5 * 60 * 1000 }),
  closeBgi: () => api.post('/api/closeBgi'),
  closeYuanShen: () => api.post('/closeYuanShen'),
  backup: () => api.post('/api/backup'),
  autoUpdateJsAndPathing: () => api.post('/autoUpdateJsAndPathing'),
  
  // 配置相关
  getConfig: () => api.get('/api/config'),
  updateConfig: (data) => api.post('/api/saveConfig', data),
  // 通知模板：读取当前运行上下文，供编辑器变量预览使用。
  getNoticeTemplateContext: () => api.get('/api/notice/template/context'),
  // 通知模板：上传背景图并返回服务端保存路径。
  uploadNoticeTemplateBackground: (file) => {
    const formData = new FormData()
    formData.append('file', file)
    return api.post('/api/notice/template/background', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000
    })
  },
  // 通知模板：请求服务端生成图片模板预览。
  previewNoticeTemplate: (payload, signal) => api.post('/api/notice/template/preview', payload, {
    responseType: 'blob',
    timeout: 120000,
    signal
  }),
  // WebDAV User 备份与恢复。上传/下载可能需要压缩和传输较大的 User 目录，使用独立长超时。
  webdavTest: () => api.post('/api/webdav/test', null, { timeout: 120000 }),
  webdavUpload: () => api.post('/api/webdav/upload', null, { timeout: 30 * 60 * 1000 }),
  webdavDownload: () => api.post('/api/webdav/download', null, { timeout: 30 * 60 * 1000 }),
  getOneLongAllName: () => api.get('/api/oneLong/oneLongAllName'),
  getOneLongGroupProgress: (name) => api.get('/api/oneLong/groupProgress', { params: { name } }),
  // BGI 配置相关
  getBgiConfigAll: () => api.get('/api/bgiConfig/allConfig'),
  findBgiConfig: (configName) => api.get('/api/bgiConfig/findConfig', { params: { configName } }),
  saveBgiConfig: (data) => api.post('/api/bgiConfig/saveConfig', data),
  // 独立任务全局设置：读写 BetterGI User/config.json 的任务节点。
  getBgiTaskSettings: () => api.get('/api/bgiConfig/taskSettings'),
  saveBgiTaskSettings: (payload) => api.put('/api/bgiConfig/taskSettings', payload),
  // 流程画布按需请求组内计数，普通设置页沿用原有的轻量选项。
  getBgiConfigOptions: (includeGroupCounts = false) => api.get('/api/bgiConfig/options', {
    params: includeGroupCounts ? { includeGroupCounts: true } : undefined
  }),
  getBgiConfigGroups: (configName) => api.get('/api/bgiConfig/groups', { params: { configName } }),
  createBgiConfig: (data) => api.post('/api/bgiConfig/createConfig', data),
  renameBgiConfig: (data) => api.post('/api/bgiConfig/renameConfig', data),
  deleteBgiConfig: (data) => api.post('/api/bgiConfig/deleteConfig', data),
  // 自动拾取名单：读取 BetterGI 当前生效的 TXT 名单与拾取模式设置。
  getBgiAutoPick: () => api.get('/api/bgiConfig/autoPick'),
  // 自动拾取名单：保存五份 TXT 名单及自动拾取设置。
  saveBgiAutoPick: (payload) => api.put('/api/bgiConfig/autoPick', payload),

  oneRemoteGetSessions: () => api.get('/api/oneRemote/sessions'),
  oneRemoteStart: (launcher) => api.post('/api/oneRemote/start', null, { params: { launcher } }),
  oneRemoteLogoff: (params) => api.post('/api/oneRemote/logoff', null, { params }),
  oneRemotePerformance: () => api.get('/api/oneRemote/performance'),
  oneRemoteGetProfiles: () => api.get('/api/oneRemote/profiles'),
  oneRemoteCreateProfile: (payload) => api.post('/api/oneRemote/profiles', payload),
  oneRemoteUpdateProfile: (id, payload) => api.put(`/api/oneRemote/profiles/${encodeURIComponent(id)}`, payload),
  oneRemoteDeleteProfile: (id) => api.delete(`/api/oneRemote/profiles/${encodeURIComponent(id)}`),
  oneRemoteGetStatus: () => api.get('/api/oneRemote/status'),
  oneRemoteSetWindowPreference: (id, backend) => api.put(`/api/oneRemote/profiles/${encodeURIComponent(id)}/window-preference`, { backend }),
  oneRemoteGetPasswordPolicy: (id) => api.get(`/api/oneRemote/profiles/${encodeURIComponent(id)}/password-policy`),
  oneRemoteSetPasswordNeverExpires: (id, neverExpires) => api.post(`/api/oneRemote/profiles/${encodeURIComponent(id)}/password-never-expires`, { neverExpires }),
  oneRemoteOpenWindow: (id) => api.post(`/api/oneRemote/profiles/${encodeURIComponent(id)}/window`, null, { timeout: 35000 }),
  oneRemoteOpenNativeWall: (profileId) => api.post('/api/oneRemote/wall/window', profileId ? { profileId } : {}, { timeout: 35000 }),
  oneRemoteStartProfile: (profileId) => api.post('/api/oneRemote/start', { profileId }, { timeout: 35000 }),
  oneRemoteStopProfile: (profileId) => api.post('/api/oneRemote/stop', { profileId }),
  oneRemoteLogoffProfile: (profileId) => api.post('/api/oneRemote/logoff', { profileId }),
  // 清理指定档案用户的断开会话，并按需重新连接。
  oneRemoteCleanupDisconnected: (id, reconnect = true) => api.post(`/api/oneRemote/profiles/${encodeURIComponent(id)}/cleanup-disconnected`, { reconnect }, { timeout: 45000 }),

  // 指定 RDP 会话启动预定义程序。该子系统只接受 Bearer JWT。
  sessionActionsStatus: () => api.get('/api/session-actions/status', { sessionActionsAuth: true }),
  sessionActionsCatalog: () => api.get('/api/session-actions/catalog', { sessionActionsAuth: true }),
  sessionActionsCreateProfile: (profile) => api.post('/api/session-actions/profiles', profile, { sessionActionsAuth: true }),
  sessionActionsUpdateProfile: (id, profile) => api.put(`/api/session-actions/profiles/${encodeURIComponent(id)}`, profile, { sessionActionsAuth: true }),
  sessionActionsRuns: (params) => api.get('/api/session-actions/runs', { params, sessionActionsAuth: true }),
  sessionActionsRun: (payload) => api.post('/api/session-actions/runs', payload, { sessionActionsAuth: true }),
  sessionActionsRunDetail: (id) => api.get(`/api/session-actions/runs/${encodeURIComponent(id)}`, { sessionActionsAuth: true }),
  sessionActionsTemplates: () => api.get('/api/session-actions/templates', { sessionActionsAuth: true }),
  sessionActionsCreateTemplate: (payload) => api.post('/api/session-actions/templates', payload, { sessionActionsAuth: true }),
  sessionActionsUpdateTemplate: (id, payload) => api.put(`/api/session-actions/templates/${encodeURIComponent(id)}`, payload, { sessionActionsAuth: true }),
  sessionActionsDeleteTemplate: (id) => api.delete(`/api/session-actions/templates/${encodeURIComponent(id)}`, { sessionActionsAuth: true }),
})
