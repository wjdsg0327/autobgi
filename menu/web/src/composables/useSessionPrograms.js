import { computed, ref } from 'vue'
import { apiMethods } from '@/utils/api'

export const taskTypes = [
  { value: 'custom', label: '自定义程序' },
  { value: 'bgiOneDragon', label: 'BGI 一条龙' },
  { value: 'bgiOneDragonContinue', label: '继续 BGI 一条龙' },
  { value: 'bgiGroups', label: 'BGI 配置组' }
]
const typeLabels = new Map(taskTypes.map(({ value, label }) => [value, label]))
export const isBGIProgram = (program) => program?.kind !== 'custom' && typeLabels.has(program?.kind)
export const programType = (program) => typeLabels.get(program?.kind) || '自定义程序'
export const programLabel = (program) => isBGIProgram(program) ? `${program.name}（${programType(program)}）` : program.name
export const programTarget = (program) => program?.kind === 'bgiGroups' ? program.groupNames?.join('、') : program?.oneDragonName

export const programReasons = {
  SESSION_ACTIONS_DISABLED: '请在 abgiUser.yaml 中启用 session_actions_enabled',
  RDP_FEATURE_DISABLED: '内置 RDP 未启用',
  EMBEDDED_MODE_REQUIRED: '需要使用内置 RDP 模式',
  STRONG_CREDENTIALS_REQUIRED: '请先配置至少 12 个字符的非默认管理员密码',
  TASK_SCHEDULER_UNAVAILABLE: 'Windows 任务计划程序当前不可用'
}
export async function readProgramCatalog() {
  const reply = await apiMethods.sessionActionsStatus()
  const status = reply?.data ?? reply
  if (!status?.enabled) {
    return { items: [], notice: (status?.reasons || []).map(key => programReasons[key] || key).join('；') || '预定程序暂不可用。' }
  }
  const response = await apiMethods.sessionActionsCatalog()
  const items = response?.data ?? response
  return { items: Array.isArray(items) ? items : [], notice: '' }
}

// Desktop status is polled frequently. Share one catalog request across all cards
// and let an explicit refresh pick up template edits immediately.
export function useSessionPrograms() {
  const catalog = ref([])
  const loading = ref(false)
  const notice = ref('')
  const bgiIds = computed(() => new Set(catalog.value.filter(isBGIProgram).map(item => item.id)))
  let lastRead = 0
  async function load(force = false) {
    if (loading.value || (!force && Date.now() - lastRead < 60000)) return
    loading.value = true
    try {
      const result = await readProgramCatalog()
      catalog.value = result.items
      notice.value = result.notice || (result.items.length ? '' : '暂无已启用的预定程序。可在 ABGI 主机上新建模板。')
    } catch {
      catalog.value = []
      notice.value = '暂时无法读取预定程序，可刷新重试。已绑定的程序仍会保留。'
    } finally {
      loading.value = false
      lastRead = Date.now()
    }
  }
  const hasBoundBGI = profile => Boolean(profile?.sessionActionIds?.some(id => bgiIds.value.has(id)))
  return { catalog, notice, loading, load, hasBoundBGI }
}
