// Axios 已解包 HTTP response.data，此处只保留服务端业务响应。
export const createGenshinUpdateApi = (api) => ({
  checkGenshinUpdate: (installPath = '', signal) => api.get('/api/genshinUpdate/check', {
    params: installPath.trim() ? { installPath: installPath.trim() } : {}, signal
  }),
  startGenshinUpdate: (installPath = '', signal) => api.post('/api/genshinUpdate/start',
    installPath.trim() ? { installPath: installPath.trim() } : {}, { signal }),
  getGenshinUpdateStatus: (signal) => api.get('/api/genshinUpdate/status', { signal }),
  stopGenshinUpdate: (signal) => api.post('/api/genshinUpdate/stop', {}, { signal })
})
