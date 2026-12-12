// AI 助手接口模块：统一复用鉴权客户端，避免页面直接拼接请求细节。
export const createAiApi = (api) => ({
  // 读取模型配置摘要、能力列表和服务端上下文统计。
  getAiStatus: () => api.get('/api/ai/status'),
  // 清空服务端上下文，配合前端“新建对话”使用。
  clearAiMemory: () => api.post('/api/ai/memory/clear')
})
