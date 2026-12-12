// 仅映射任务类型显示名称；历史名称仍用于接口参数、任务匹配和持久化。
export const getTaskDisplayName = (name) => name === '启动脚本队列' ? '运行工坊队列' : name
