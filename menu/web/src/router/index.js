import { createRouter, createWebHistory } from 'vue-router'
import { message } from 'ant-design-vue'
import { markDesktopEntry } from '../utils/openRemoteDesktop'

const routerHistory = createWebHistory()
// 路由配置
const routes = [
  { path: '/login', component: () => import('../views/Login.vue'), meta: { requiresAuth: false } },
  { path: '/', component: () => import('../views/Home.vue'), meta: { requiresAuth: true } },
  { path: '/Config', component: () => import('../views/Config.vue'), meta: { requiresAuth: true } },
  { path: '/Backup', component: () => import('../views/Backup.vue'), meta: { requiresAuth: true } },
  { path: '/AiChat', component: () => import('../views/AiChat.vue'), meta: { requiresAuth: true } },
  { path: '/log', component: () => import('../views/Log.vue'), meta: { requiresAuth: true } },
  { path: '/logAnalysis', component: () => import('../views/LogAnalysis.vue'), meta: { requiresAuth: true } },
  { path: '/autoLog', component: () => import('../views/AutoLog.vue'), meta: { requiresAuth: true } },
  { path: '/archive', component: () => import('../views/Archive.vue'), meta: { requiresAuth: true } },
  { path: '/other', component: () => import('../views/Other.vue'), meta: { requiresAuth: true } },
  { path: '/newJsNames', component: () => import('../views/NewJsNames.vue'), meta: { requiresAuth: true } },
  { path: '/Pathing', component: () => import('../views/Pathing.vue'), meta: { requiresAuth: true } },
  { path: '/listGroups', component: () => import('../views/ListGroups.vue'), meta: { requiresAuth: true } },
  { path: '/getAutoArtifactsPro', component: () => import('../views/AutoArtifactsPro.vue'), meta: { requiresAuth: true } },
  { path: '/getAutoArtifactsPro2', component: () => import('../views/AutoArtifactsPro2.vue'), meta: { requiresAuth: true } },
  { path: '/harvest', component: () => import('../views/Harvest.vue'), meta: { requiresAuth: true } },
  { path: '/bg', component: () => import('../views/Bg.vue'), meta: { requiresAuth: true } },
  { path: '/error', component: () => import('../views/Error.vue'), meta: { requiresAuth: true } },
  { path: '/CalculateTaskEnabledList', component: () => import('../views/CalculateTaskEnabledList.vue'), meta: { requiresAuth: true } },
  { path: '/BagStatistics', component: () => import('../views/BagStatistics.vue'), meta: { requiresAuth: true } },
  // 通过鉴权后按需加载望月账号数据和中文图鉴。
  { path: '/Moongazer', component: () => import('../views/Moongazer.vue'), meta: { requiresAuth: true } },
  // 我的关注总览独立页面复用背包统计的登录保护和扫描账户上下文。
  { path: '/BagStatisticsOverview', component: () => import('../views/BagStatisticsOverview.vue'), meta: { requiresAuth: true } },
  // 料理进度与背包统计采用相同登录保护，独立页面保留扫描账户上下文。
  { path: '/CookingProgress', component: () => import('../views/CookingProgress.vue'), meta: { requiresAuth: true } },
  { path: '/MyBag', component: () => import('../views/MyBag.vue'), meta: { requiresAuth: true } },
  { path: '/MaterialTrend', component: () => import('../views/MaterialTrend.vue'), meta: { requiresAuth: true } },
  { path: '/Gitlog', component: () => import('../views/Gitlog.vue'), meta: { requiresAuth: true } },
  { path: '/Online', component: () => import('../views/online.vue'), meta: { requiresAuth: true } },
  { path: '/CDAwareAutoGather', component: () => import('../views/CDAwareAutoGather.vue'), meta: { requiresAuth: true } },
  { path: '/screen', component: () => import('../views/screen.vue'), meta: { requiresAuth: true } },
  { path: '/obsVideo', component: () => import('../views/obsVideo.vue'), meta: { requiresAuth: true } },
  { path: '/TaskCron', component: () => import('../views/TaskCron.vue'), meta: { requiresAuth: true } },
  { path: '/ZzzOneDragon', component: () => import('../views/ZzzOneDragon.vue'), meta: { requiresAuth: true } }, // 为绝区零一条龙控制台添加登录保护路由。
  { path: '/LogKeywordAutomation', component: () => import('../views/LogKeywordAutomation.vue'), meta: { requiresAuth: true } },
  // 自动化管理页面负责条件组合、动作编排和运行记录。
  { path: '/AutomationManagement', component: () => import('../views/AutomationManagement.vue'), meta: { requiresAuth: true } },
  { path: '/OneLongPlan', component: () => import('../views/OneLongPlan.vue'), meta: { requiresAuth: true } },
  { path: '/CharacterPlan', component: () => import('../views/CharacterPlan.vue'), meta: { requiresAuth: true } },
  { path: '/BgiConfig', component: () => import('../views/BgiConfig.vue'), meta: { requiresAuth: true } },
  // 编排画布与原配置页共享一条龙草稿、全局任务参数以及保存逻辑。
  { path: '/BgiFlow', component: () => import('../views/BgiFlow.vue'), meta: { requiresAuth: true } },
  { path: '/Update', component: () => import('../views/Update.vue'), meta: { requiresAuth: true } },
  { path: '/CollectionManagement', component: () => import('../views/CollectionManagement.vue'), meta: { requiresAuth: true } },
  { path: '/logDetail', component: () => import('../views/LogDetail.vue'), meta: { requiresAuth: true } },
  { path: '/Morale', component: () => import('../views/Morale.vue'), meta: { requiresAuth: true } },
  { path: '/HotKey', component: () => import('../views/HotKey.vue'), meta: { requiresAuth: true } },
  { path: '/MacroRecorder', component: () => import('../views/MacroRecorder.vue'), meta: { requiresAuth: true } },
  { path: '/OneRemote', component: () => import('../views/OneRemote.vue'), meta: { requiresAuth: true } },
  { path: '/OneRemote/Wall', alias: '/OneRemote/Console', component: () => import('../views/OneRemoteWall.vue'), meta: { requiresAuth: true, requiresRDP: true } },
  { path: '/SessionActions', component: () => import('../views/SessionActions.vue'), meta: { requiresAuth: true } },
  { path: '/OneRemote/Desktop/:profileId', component: () => import('../views/OneRemoteDesktop.vue'),
    beforeEnter: (to, from) => markDesktopEntry(to, from, routerHistory), meta: { requiresAuth: true, requiresRDP: true } },
  { path: '/MysTool', component: () => import('../views/MysTool.vue'), meta: { requiresAuth: true } },
  { path: '/MysAccounts', component: () => import('../views/MysSignIn.vue'), meta: { requiresAuth: true } },
  { path: '/MysSignIn', component: () => import('../views/MysSignIn.vue'), meta: { requiresAuth: true } },
  { path: '/GachaLog', component: () => import('../views/GachaLog.vue'), meta: { requiresAuth: true } },
  { path: '/StoredReport', component: () => import('../views/StoredReport.vue'), meta: { requiresAuth: true } },
  { path: '/Skills', component: () => import('../views/Skills.vue'), meta: { requiresAuth: true } },
  { path: '/Maa', component: () => import('../views/Maa.vue'), meta: { requiresAuth: true } },
  { path: '/abundantOre', component: () => import('../views/AbundantOre.vue'), meta: { requiresAuth: true } },
  { path: '/autoFishingTeyvat', component: () => import('../views/AutoFishingTeyvat.vue'), meta: { requiresAuth: true } }, // 为提瓦特自动钓鱼看板和配置编辑添加登录保护。
  { path: '/autoHoeingOneDragon', component: () => import('../views/AutoHoeingOneDragon.vue'), meta: { requiresAuth: true } }, // 为锄地一条龙数据看板添加登录保护。
  { path: '/RedBloodStats', component: () => import('../views/RedBloodStats.vue'), meta: { requiresAuth: true } },
  { path: '/Repository', component: () => import('../views/Repository.vue'), meta: { requiresAuth: true } },
  { path: '/AbgiTeam', component: () => import('../views/AbgiTeam.vue'), meta: { requiresAuth: true } },
  { path: '/ScriptManagement', component: () => import('../views/ScriptManagement.vue'), meta: { requiresAuth: true, title: '凯瑟琳工坊' } } // 路由标题使用凯瑟琳工坊，保留原路径与登录保护。
]

const router = createRouter({
  history: routerHistory,
  routes
})

const isRDPFeatureEnabled = async () => {
  try {
    const response = await fetch('/api/auth/getSystemConfig', { cache: 'no-store' })
    if (!response.ok) return false
    const config = await response.json()
    return config?.rdpEnabled === true
  } catch (error) {
    return false
  }
}

// 路由守卫 - 检查认证状态和功能开关
router.beforeEach(async (to, from, next) => {
  let token = null
  try {
    token = localStorage.getItem('aBgiToken')
  } catch (_) {
    // 存储不可用时按未登录处理。
  }
  const requiresAuth = to.meta.requiresAuth

  // 如果路由需要认证但没有token，重定向到登录页
  if (requiresAuth && !token) {
    next({ path: '/login', query: to.fullPath && to.fullPath !== '/' && to.path !== '/login' ? { redirect: to.fullPath } : undefined })
  }
  // 如果已登录且尝试访问登录页，重定向到首页
  else if (to.path === '/login' && token) {
    next('/')
  }
  else if (to.meta.requiresRDP && !(await isRDPFeatureEnabled())) {
    message.warning('内置 RDP 远控未启用，请先在 ABGI 设置中开启')
    next('/')
  }
  // 其他情况正常导航
  else {
    next()
  }
})

export default router
