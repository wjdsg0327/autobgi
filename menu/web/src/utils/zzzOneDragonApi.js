import api from './api' // 复用现有同源请求和登录鉴权。

const base = '/api/zzz-one-dragon' // 集中维护绝区零模块接口前缀。
export const zzzOneDragonApi = { // 为页面和定时任务提供相同的接口封装。
  config: (options = {}) => api.get(`${base}/config`, options), // 读取安装路径及默认运行选项。
  saveConfig: (payload, options = {}) => api.post(`${base}/config`, payload, options), // 保存模块配置。
  detect: (payload, options = {}) => api.post(`${base}/detect`, payload, options), // 检测指定目录中的启动器和账号。
  instances: (options = {}) => api.get(`${base}/instances`, options), // 读取已保存安装目录中的账号。
  start: (payload, options = {}) => api.post(`${base}/start`, payload, options), // 提交本次启动选项并立即返回运行记录。
  stop: (runId, options = {}) => api.post(`${base}/stop`, { runId }, options), // 按运行编号停止受管进程。
  status: (options = {}) => api.get(`${base}/status`, options), // 获取当前配置状态及最近运行记录。
  logs: (params, options = {}) => api.get(`${base}/logs`, { ...options, params }), // 按运行编号和游标读取新增日志。
} // 结束接口定义。

export const zzzErrorMessage = (error, fallback = '操作失败，请稍后重试') => error?.response?.data?.error || error?.error || error?.message || fallback // 提取后端结构化错误。
export const zzzDefaultOptions = (config = {}) => ({ instanceIds: [...(config.instanceIds || [])], closeGame: config.closeGame === true }) // 复制运行选项，防止页面误改默认配置。
export const zzzOptionsError = (options, instances) => options.instanceIds.some(id => !instances.some(instance => instance.id === id)) ? '所选账号已不存在，请重新选择账号' : '' // 校验已删除或已变更的实例。
