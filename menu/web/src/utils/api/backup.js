// 备份管理接口：页面只提交目标和记录标识，敏感凭据由服务端保存。
export const createBackupApi = (api) => ({
  getBackupConfig: () => api.get('/api/backups/config'),
  updateBackupConfig: (payload) => api.put('/api/backups/config', payload),
  listBackupRecords: () => api.get('/api/backups/records', { timeout: 120000 }),
  // 中文注释：备份类型由独立按钮明确传递，避免一次操作同时生成两类归档。
  runBackups: (kind, destinations) => api.post('/api/backups/run', { kind, destinations }, { timeout: 30 * 60 * 1000 }),
  testBackupDestination: (destination) => api.post(`/api/backups/test/${encodeURIComponent(destination)}`, null, { timeout: 120000 }),
  deleteBackupRecord: (record) => api.delete('/api/backups/records', { data: record, timeout: 120000 }),
  restoreBackupRecord: (record) => api.post('/api/backups/restore', record, { timeout: 30 * 60 * 1000 })
})

