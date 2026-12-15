// Axios 已解包 HTTP response.data，此处只保留服务端业务响应。
export const createGenshinUpdateApi = (api) => {
  // 保留原有 signal 首参，任务编号用于防止误停接替运行的新任务。
  const stopGenshinUpdate = (signal, taskId) => api.post('/api/genshinUpdate/stop',
    taskId == null || taskId === '' ? {} : { taskId }, { signal })

  return {
    checkGenshinUpdate: (installPath = '', signal) => api.get('/api/genshinUpdate/check', {
      params: installPath.trim() ? { installPath: installPath.trim() } : {}, signal
    }),
    // 正式更新沿用旧请求体，仅预下载显式指定操作类型。
    startGenshinUpdate: (installPath = '', signal) => api.post('/api/genshinUpdate/start',
      installPath.trim() ? { installPath: installPath.trim() } : {}, { signal }),
    startGenshinPreload: (installPath = '', signal) => api.post('/api/genshinUpdate/start',
      { installPath: installPath.trim(), action: 'preload' }, { signal }),
    getGenshinUpdateStatus: (signal) => api.get('/api/genshinUpdate/status', { signal }),
    stopGenshinUpdate,
    cancelGenshinUpdate: stopGenshinUpdate
  }
}
