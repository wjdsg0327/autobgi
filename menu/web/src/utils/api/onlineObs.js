// 联机与 OBS业务接口模块，统一复用共享 Axios 客户端。
export const createOnlineObsApi = (api) => ({
  // 狗粮联机
  StartOnline: (typeKey,runDebug) => api.post('/api/abgiSSE/connect/'+typeKey+"?runDebug="+runDebug),
  offline:() => api.post('/api/abgiSSE/disconnect'),
  // 联机空房检测策略由后台持久化和计时，页面关闭后仍然生效。
  getOnlineFallbackConfig: () => api.get('/api/abgiSSE/onlineFallback'),
  // 只更新检测间隔、目标房间和脚本，避免覆盖其他系统配置。
  updateOnlineFallbackConfig: (payload) => api.put('/api/abgiSSE/onlineFallback', payload),
  DogFooddisconnect: () => api.post('/api/abgiSSE/disconnect'),
  // 查询指定房间的当日日志，远端 UID 和密钥由本地 Go 代理处理。
  getRoomLogs: (groupName) => api.get('/api/abgiSSE/getRoomLogs', { params: { group_name: groupName } }),
  reportBomb: (payload) => api.post('/api/abgiSSE/reportBomb', payload),
  getStoredReports: () => api.get('/api/abgiSSE/respList'),
  // 查询上线次数
  getNumberOfLaunches: () => api.get('/api/NumberOfLaunches'),
  // 清零上线次数
  clearNumberOfLaunches: () => api.post('/api/abgiSSE/clearNumberOfLaunches'),
  
  // 黑名单相关
  getBlackList: () => api.get('/api/betterGi/blackList'),
  addBlackList: (blackList) => api.post('/api/betterGi/addBlackList', blackList),
  deleteBlackList: (blackName) => api.post('/api/betterGi/deleteBlackList', blackName),

 //获取录制状态
  IsRecording: () => api.get('/api/abgiObs/IsRecording'),
  GetOBSStatus: () => api.get('/api/abgiObs/Status'),
  GetOBSInventory: () => api.get('/api/abgiObs/Inventory'),
  TestOBSConnection: (payload) => api.post('/api/abgiObs/TestConnection', payload),
  // 开始录制
  StartRecording: () => api.post('/api/abgiObs/StartRecording'),
  // 停止录制
  StopRecording: (name = '') => api.post('/api/abgiObs/StopRecording', { name }),
  PauseRecording: () => api.post('/api/abgiObs/PauseRecording'),
  ResumeRecording: () => api.post('/api/abgiObs/ResumeRecording'),
  SplitRecording: () => api.post('/api/abgiObs/SplitRecording'),
  CreateRecordChapter: (name) => api.post('/api/abgiObs/CreateRecordChapter', { name }),
  // 获取回放缓冲区状态
  GetReplayBufferStatus: () => api.get('/api/abgiObs/GetReplayBufferStatus'),
  // 启动回放缓冲区
  StartReplayBuffer: () => api.post('/api/abgiObs/StartReplayBuffer'),
  // 停止回放缓冲区
  StopReplayBuffer: () => api.post('/api/abgiObs/StopReplayBuffer'),
  // 保存回放缓冲区
  SaveReplayBuffer: (name = '') => api.post('/api/abgiObs/SaveReplayBuffer', { name }),
  StartStream: () => api.post('/api/abgiObs/StartStream'),
  StopStream: () => api.post('/api/abgiObs/StopStream'),
  GetStreamStatus: () => api.get('/api/abgiObs/GetStreamStatus'),
  SetProgramScene: (sceneName) => api.post('/api/abgiObs/SetProgramScene', { sceneName }),
  SetSceneItemEnabled: (payload) => api.post('/api/abgiObs/SetSceneItemEnabled', payload),
  SetInputMute: (payload) => api.post('/api/abgiObs/SetInputMute', payload),
  SetInputVolume: (payload) => api.post('/api/abgiObs/SetInputVolume', payload),
  SaveSourceScreenshot: (payload) => api.post('/api/abgiObs/SaveSourceScreenshot', payload),
  // 获取视频信息
  GetVideoInfo: () => api.get('/api/abgiObs/GetVideoInfo'),
  //删除视频
  DeleteVideo: (filePath) => api.post('/api/abgiObs/DeleteVideo', { name: filePath }),
  // 删除所有视频
  DeleteAllVideo: () => api.post('/api/abgiObs/DeleteAllVideo'),

})
