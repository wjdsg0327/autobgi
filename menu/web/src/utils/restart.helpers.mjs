// 判断网络中断是否可能由服务退出造成，HTTP 业务错误不能再次下发重启。
export const isRestartDisconnect = (error) => ['NETWORK_ERROR', 'NETWORK_TIMEOUT'].includes(error?.error_code) || ['ERR_NETWORK', 'ECONNABORTED', 'ETIMEDOUT'].includes(error?.code) // 兼容 API 拦截器与 Axios 原始错误。

// 同时确认目标版本与实例变化，避免把仍在退出的旧服务视为重启成功。
export const isRestartReady = (health, oldInstance, targetVersion, oldVersion = '') => { // 兼容旧版本未返回实例字段的更新。
  const version = String(health?.version ?? '').trim() // 清理版本空白。
  const target = String(targetVersion ?? '').trim() // 清理预期版本。
  const versionReady = version !== '' && (target ? version === target : version !== String(oldVersion).trim()) // 回滚到旧版本不能算更新成功。
  return versionReady && (!oldInstance || (Boolean(health?.instanceId) && health.instanceId !== oldInstance)) // 已知实例时必须获得新实例确认。
} // 结束健康结果判断。

export const RESTART_TIMEOUT_MS = 10 * 60 * 1000 // 覆盖助手等待、四次启动及回滚的最长正常流程。
