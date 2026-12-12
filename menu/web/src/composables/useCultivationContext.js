import { computed, onBeforeUnmount, ref } from 'vue'
import { apiMethods } from '@/utils/api'
import { maskRoleUID } from '@/utils/mysPrivacy'
import { cultivationErrorText, readCultivationSelection, rememberCultivationSelection } from '@/utils/cultivation.mjs'

// 两页共享账号上下文读取规则，迟到响应不会覆盖最新选择。
export const useCultivationContext = () => {
  const context = ref({ panels: [], bagAccounts: [], characters: [], bagTimes: {}, bagErrors: {} })
  const uid = ref('')
  const region = ref('')
  const bagAccount = ref(null)
  const loading = ref(false)
  const error = ref('')
  const notice = ref('')
  let sequence = 0
  let disposed = false
  const panelKey = computed(() => uid.value && region.value ? JSON.stringify([uid.value, region.value]) : undefined)
  const panelOptions = computed(() => context.value.panels.map((panel) => ({
    value: JSON.stringify([panel.uid, panel.region]),
    label: `${panel.nickname || '面板账号'} · ${maskRoleUID(panel.uid)} · ${panel.region}`
  })))
  const bagOptions = computed(() => context.value.bagAccounts.map((account) => ({ value: account.account, label: account.label })))
  const selectedPanel = computed(() => context.value.panels.find((panel) => panel.uid === uid.value && panel.region === region.value))

  // 显式身份优先；无显式身份时恢复记忆，失效身份回到服务端的明确默认规则。
  const load = async (selection = {}) => {
    const request = ++sequence
    loading.value = true
    error.value = ''
    try {
      let desired = selection
      if (!desired.uid && !desired.region && !uid.value) {
        const remembered = readCultivationSelection().panel
        if (remembered) {
          try {
            const [savedUid, savedRegion] = JSON.parse(remembered)
            desired = { ...selection, uid: savedUid, region: savedRegion }
          } catch {
            notice.value = '已忽略失效的账号记忆，请重新选择。'
          }
        }
      }
      const params = desired.uid ? { uid: desired.uid, region: desired.region } : uid.value ? { uid: uid.value, region: region.value } : {}
      const response = await apiMethods.getCharacterPlanContext(params)
      if (disposed || request !== sequence) return false
      if (response?.status !== 'success') throw new Error(response?.message || '读取培养上下文失败')
      const payload = response.data
      context.value = payload
      uid.value = payload.uid || ''
      region.value = payload.region || ''
      error.value = payload.panelError || payload.bagError || ''
      const rememberedBag = readCultivationSelection().bags[JSON.stringify([uid.value, region.value])]
      const desiredBag = Object.prototype.hasOwnProperty.call(selection, 'bagAccount') ? selection.bagAccount : rememberedBag
      if (payload.bagAccounts.some((account) => account.account === desiredBag)) {
        bagAccount.value = desiredBag
      } else if (payload.bagAccounts.length === 1) {
        bagAccount.value = payload.bagAccounts[0].account
        notice.value = '已选择唯一的扫描账户，请核对它与面板账号是否对应。'
      } else {
        bagAccount.value = null
        if (desiredBag != null) notice.value = '原扫描账户已不存在，请重新选择。'
      }
      if (uid.value && region.value) rememberCultivationSelection(uid.value, region.value, bagAccount.value)
      return true
    } catch (cause) {
      if (!disposed && request === sequence) error.value = cultivationErrorText(cause, '读取培养上下文失败')
      return false
    } finally {
      if (!disposed && request === sequence) loading.value = false
    }
  }

  // 切换面板立即清除旧角色，防止加载期间从其他账号误选角色。
  const selectPanel = async (value) => {
    const [nextUid, nextRegion] = JSON.parse(value)
    context.value = { ...context.value, characters: [] }
    uid.value = nextUid
    region.value = nextRegion
    bagAccount.value = null
    return load({ uid: nextUid, region: nextRegion })
  }
  const selectBag = (value) => {
    bagAccount.value = value
    rememberCultivationSelection(uid.value, region.value, value)
  }
  onBeforeUnmount(() => { disposed = true; sequence++ })
  return { context, uid, region, bagAccount, loading, error, notice, panelKey, panelOptions, bagOptions, selectedPanel, load, selectPanel, selectBag }
}
