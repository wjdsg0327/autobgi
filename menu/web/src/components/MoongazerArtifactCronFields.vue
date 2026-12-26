<template>
  <!-- 望月今日胚子检测的专用参数表单。 -->
  <div class="moongazer-artifact-fields">
    <!-- 账号接口失败时仍保留全部账号选项，并给出不阻断编辑的提示。 -->
    <div class="maa-cron-field">
      <span class="maa-field-label">检测账号</span>
      <div class="moongazer-field-with-action">
        <a-select
          :value="normalizedUid"
          :options="accountOptions"
          :loading="accountsLoading"
          class="pink-input"
          placeholder="选择检测账号"
          @change="handleUidChange"
        />
        <a-button
          class="moongazer-refresh-button"
          :loading="accountsLoading"
          title="刷新望月账号"
          aria-label="刷新望月账号"
          @click="fetchAccounts(false)"
        >
          刷新
        </a-button>
      </div>
      <span class="maa-field-help">选择“全部账号”会检查望月已配置的所有账号。</span>
    </div>

    <!-- 每个副词条只允许选择契约中规定的四档最低值。 -->
    <div class="moongazer-substats-field">
      <div class="moongazer-substats-head">
        <span class="maa-field-label">最低副词条</span>
        <span class="maa-field-help">需同时满足所有已勾选副词条（AND）</span>
      </div>
      <div class="moongazer-substat-list">
        <div v-for="substat in substatDefinitions" :key="substat.key" class="moongazer-substat-row">
          <a-checkbox :checked="isSelected(substat.key)" @change="event => toggleSubstat(substat, event.target.checked)">
            {{ substat.label }}
          </a-checkbox>
          <a-select
            :value="getSubstat(substat.key)?.minValue"
            :options="getValueOptions(substat)"
            :disabled="!isSelected(substat.key)"
            class="pink-input moongazer-value-select"
            :placeholder="isSelected(substat.key) ? '选择最低档位' : '请先勾选'"
            @change="value => updateSubstatValue(substat.key, value)"
          />
        </div>
      </div>
      <a-alert v-if="!selectedSubstats.length" type="warning" show-icon message="至少选择 1 个副词条" />
    </div>

    <!-- 日志独立行为允许附加备注；值班表调用保持默认隐藏。 -->
    <div v-if="showMark" class="maa-cron-field">
      <span class="maa-field-label">备注</span>
      <a-input v-model:value="props.draft.mark" placeholder="可选，如：出极品了、有极品" allow-clear />
    </div>

    <!-- 账号服务未配置时允许继续编辑全部账号任务，避免影响其他定时配置。 -->
    <a-alert
      v-if="accountsError"
      type="warning"
      show-icon
      message="望月账号读取失败"
      :description="accountsError"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '@/utils/api'
import { maskRoleUID } from '@/utils/mysPrivacy'
import { MOONGAZER_ARTIFACT_SUBSTATS } from '@/utils/moongazerArtifactCron.mjs'

// 与迁移校验、日志摘要共用同一份契约定义。
const substatDefinitions = MOONGAZER_ARTIFACT_SUBSTATS

// 父页面持有任务草稿，组件只通过嵌套字段更新当前表单。
const props = defineProps({
  draft: { type: Object, required: true },
  showMark: { type: Boolean, default: false }
})

// 保持值班表原有的嵌套写入方式，日志节点同步接收每次变更。
const emit = defineEmits(['change'])
watch(() => props.draft, () => emit('change'), { deep: true, flush: 'sync' })

// 账号列表由望月接口提供，初始化失败时保留全部账号选项。
const accounts = ref([])
const accountsLoading = ref(false)
const accountsError = ref('')

// 下拉框始终将全部账号放在首项，接口返回的 UID 从第二项开始展示。
const accountOptions = computed(() => [
  { value: 0, label: '全部账号' },
  // 目录未加载或账号已移除时，避免选择框回退显示完整 UID。
  ...(normalizedUid.value && !accounts.value.some(account => account.uid === normalizedUid.value)
    ? [{ value: normalizedUid.value, label: `UID ${maskRoleUID(normalizedUid.value)}` }] : []),
  ...accounts.value.map(account => ({
    value: Number(account.uid),
    label: account.nickname
      ? `${account.nickname} · UID ${maskRoleUID(account.uid)}`
      : `UID ${maskRoleUID(account.uid)}`
  }))
])

// 统一处理历史数据或控件传入的 UID，保证提交值是契约要求的非负整数。
const normalizedUid = computed(() => {
  const uid = Number(props.draft.uid)
  return Number.isInteger(uid) && uid >= 0 ? uid : 0
})

// 只读取合法的副词条记录，防止损坏的历史参数影响表单显示。
const selectedSubstats = computed(() => Array.isArray(props.draft.substats)
  ? props.draft.substats.filter(item => substatDefinitions.some(definition => definition.key === item?.key))
  : [])

// 读取指定 key 的当前草稿记录。
const getSubstat = key => selectedSubstats.value.find(item => item.key === key)

// 将契约数值转换为带单位的选择项显示文本。
const getValueOptions = definition => definition.values.map(value => ({
  value,
  label: `${value}${definition.percent ? '%' : ''}`
}))

// 更新 UID，并让父页面的深度监听同步 JSON 参数。
const handleUidChange = value => {
  props.draft.uid = Number(value) || 0
}

// 判断副词条是否已经勾选。
const isSelected = key => Boolean(getSubstat(key))

// 勾选时默认使用最低一档，取消时移除整条副词条记录。
const toggleSubstat = (definition, checked) => {
  const current = Array.isArray(props.draft.substats) ? [...props.draft.substats] : []
  const index = current.findIndex(item => item?.key === definition.key)
  if (checked && index < 0) {
    current.push({ key: definition.key, minValue: definition.values[0] })
  } else if (!checked && index >= 0) {
    current.splice(index, 1)
  }
  props.draft.substats = current
}

// 修改档位时只更新对应副词条，保持其他已选条件不变。
const updateSubstatValue = (key, value) => {
  const definition = substatDefinitions.find(item => item.key === key)
  const minValue = Number(value)
  if (!definition || !definition.values.includes(minValue)) return
  props.draft.substats = (Array.isArray(props.draft.substats) ? props.draft.substats : []).map(item => (
    item?.key === key ? { ...item, minValue } : item
  ))
}

// 读取望月账号目录；失败时清空目录并保持全部账号可用。
const fetchAccounts = async (silent = true) => {
  if (accountsLoading.value) return
  accountsLoading.value = true
  accountsError.value = ''
  try {
    const response = await api.get('/api/moongazer/accounts')
    const list = Array.isArray(response?.accounts) ? response.accounts : []
    accounts.value = list
      .map(account => ({ uid: Number(account?.uid), nickname: String(account?.nickname || '').trim() }))
      .filter(account => Number.isInteger(account.uid) && account.uid > 0)
  } catch (error) {
    accounts.value = []
    accountsError.value = error?.message || error?.error || '无法读取望月账号，已降级为全部账号'
    if (!silent) accountsError.value = `${accountsError.value}，请确认望月已配置并重试`
  } finally {
    accountsLoading.value = false
  }
}

// 进入望月任务表单时静默尝试读取账号，避免未配置望月影响页面加载。
onMounted(() => fetchAccounts(true))
</script>

<style scoped>
/* 保持与 TaskCron 其他专用参数表单一致的纵向布局。 */
.moongazer-artifact-fields {
  display: grid;
  gap: 14px;
  width: 100%;
}

/* 账号选择和刷新按钮在窄屏下也保持可用。 */
.moongazer-field-with-action {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
  align-items: center;
}

.moongazer-field-with-action :deep(.ant-select) {
  width: 100%;
  min-width: 0;
}

.moongazer-refresh-button {
  color: #ad1457;
  border-color: #ffd6e7;
}

/* 副词条按行排列，复选框和档位选择器保持稳定的视觉对齐。 */
.moongazer-substats-field {
  display: grid;
  gap: 8px;
}

.moongazer-substats-head {
  display: grid;
  gap: 4px;
}

.moongazer-substat-list {
  display: grid;
  gap: 8px;
}

.moongazer-substat-row {
  display: grid;
  grid-template-columns: minmax(118px, 1fr) minmax(112px, 0.9fr);
  gap: 8px;
  align-items: center;
}

.moongazer-value-select {
  width: 100%;
}

@media (max-width: 420px) {
  /* 极窄窗口改为上下排列，避免副词条名称和档位互相挤压。 */
  .moongazer-substat-row {
    grid-template-columns: 1fr;
  }
}
</style>
