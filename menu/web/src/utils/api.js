// API 聚合入口：页面继续从原路径导入，业务接口按领域维护在独立模块中。
import { api, repositoryApi, repositoryFileURL, abgiTeamLogWebSocketURL, abgiTeamScreenStreamURL, abgiTeamScreenSessionURL } from './api/client'
import { createAuthApi } from './api/auth'
import { createRepositoryApi } from './api/repository'
import { createCoreApi } from './api/core'
import { createMaaApi } from './api/maa'
import { createTeamApi } from './api/team'
import { createMihoyoApi } from './api/mihoyo'
import { createRuntimeApi } from './api/runtime'
import { createLogsApi } from './api/logs'
import { createScriptGroupApi } from './api/scriptGroup'
import { createPlansApi } from './api/plans'
import { createOnlineObsApi } from './api/onlineObs'
import { createAutomationApi } from './api/automation'
import { createSkillsApi } from './api/skills'
import { createGenshinUpdateApi } from './api/genshinUpdate'
import { createBackupApi } from './api/backup'
import { createAiApi } from './api/ai'

// 通过 Object.assign 保持 apiMethods 的单对象导出和原有方法名不变。
export const apiMethods = Object.assign(
  {},
  createAuthApi(api),
  createRepositoryApi(repositoryApi, repositoryFileURL),
  createCoreApi(api),
  createMaaApi(api),
  createTeamApi(api),
  createMihoyoApi(api),
  createRuntimeApi(api),
  createLogsApi(api),
  createScriptGroupApi(api),
  createPlansApi(api),
  createOnlineObsApi(api),
  createAutomationApi(api),
  createSkillsApi(api),
  createGenshinUpdateApi(api),
  createBackupApi(api),
  createAiApi(api)
)

// 保留旧的工具函数命名，避免已有页面和外部脚本改变导入路径。
export { api, repositoryFileURL, abgiTeamLogWebSocketURL, abgiTeamScreenStreamURL, abgiTeamScreenSessionURL }
export default api
