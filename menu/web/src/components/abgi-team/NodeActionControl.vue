<!-- 节点卡片统一操作入口：目录、选择和提交状态均属于当前卡片。 -->
<template>
  <section class="node-actions" :aria-label="`${connection.displayName} 节点操作`" @click.stop @keydown.stop>
    <!-- 全屏时把同一个弹层容器移回卡片，普通模式下挂在页面上，避免菜单被卡片边缘裁切。 -->
    <Teleport to="body" :disabled="fullscreen">
      <div ref="popupContainer"></div>
    </Teleport>
    <!-- 标明作用范围并提供独立的目录重试入口。 -->
    <div class="node-actions__heading">
      <strong>节点操作</strong>
      <a-button type="text" size="small" :loading="loading" :disabled="connection.enabled === false || busy" @click="loadOptions">刷新选项</a-button>
    </div>
    <!-- 首次展开时保持选择框可用，让异步读取的目录直接显示在当前列表中。 -->
    <div class="node-actions__controls">
      <a-select
        v-model:value="selectedValue"
        :options="options"
        :loading="loading"
        :disabled="!available || busy"
        :get-popup-container="getPopupContainer"
        show-search
        allow-clear
        option-filter-prop="label"
        placeholder="选择一条龙、配置组或节点操作"
        :aria-label="`${connection.displayName} 操作选择`"
        @dropdown-visible-change="openOptions"
      />
      <a-button type="primary" :loading="submitting" :disabled="!canExecute" @click="confirmAction">执行</a-button>
    </div>
    <!-- 仅多配置组动作展开原有的有序多选控件，其余动作使用同一个下拉框。 -->
    <a-select
      v-if="selectedAction?.kind === 'script-groups-multiple'"
      v-model:value="selectedGroups"
      class="node-actions__groups"
      mode="multiple"
      :get-popup-container="getPopupContainer"
      :options="groups.map(name => ({ label: name, value: name }))"
      :disabled="!available || busy || loading"
      :max-tag-count="3"
      placeholder="按执行顺序选择配置组"
      aria-label="配置组执行顺序"
    />
    <!-- 数据目录分别报错，工坊不可用时仍允许执行已有一条龙和系统操作。 -->
    <div v-if="!available" class="node-actions__hint" role="status">{{ connection.enabled === false ? '节点已停用' : '节点离线或鉴权失败，请刷新监控或检测连接' }}</div>
    <div v-else-if="!loaded && !loading" class="node-actions__hint">展开下拉框读取此节点的一条龙配置与工坊脚本。</div>
    <div v-if="catalogError || scriptsError" class="node-actions__error" role="alert">{{ [catalogError, scriptsError].filter(Boolean).join('；') }}</div>
    <div v-if="loaded && !loading && !catalogError && !scriptsError && !oneLongs.length && !groups.length && !scripts.length" class="node-actions__hint">此节点暂无一条龙配置、配置组或工坊脚本，可执行联机及关闭操作。</div>
  </section>
</template>

<script setup>
// 统一操作组件使用独立状态，避免卡片焦点和批量勾选改变执行目标。
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'

// 全局忙碌状态由页面传入，用于与批量操作共用前端提交锁。
const props = defineProps({
  connection: { type: Object, required: true },
  busy: { type: Boolean, default: false },
  fullscreen: { type: Boolean, default: false }
})
const emit = defineEmits(['busy', 'result'])
// 两个选择框和执行确认框共用容器，切换全屏时已经创建的弹层也会随之移动。
const popupContainer = ref(null)
const getPopupContainer = () => popupContainer.value
// 每张卡片保存自己的目录及表单状态，目录刷新按请求代次隔离。
const oneLongs = ref([])
const groups = ref([])
const scripts = ref([])
const selectedValue = ref(undefined)
const selectedGroups = ref([])
const loading = ref(false)
const loaded = ref(false)
const submitting = ref(false)
const catalogError = ref('')
const scriptsError = ref('')
let sequence = 0
let disposed = false
let confirmation = null
// 已知离线或鉴权失败时禁止发送操作，但仍可刷新只读目录。
const available = computed(() => props.connection.enabled !== false && !['offline', 'auth_failed'].includes(props.connection.connectionStatus))
const unwrap = response => response?.data ?? response
const errorText = error => error?.error || error?.message || '读取失败'
// 类型与名称共同构成选择键，禁止通过字符串前缀猜测操作或混用节点脚本编号。
const choice = (kind, name, label = name) => ({ value: JSON.stringify([kind, name]), label, kind, name })
const systemOptions = [
  choice('online', '', '联机上线'), choice('offline', '', '联机下线'),
  choice('close-yuanshen', '', '关闭原神'), choice('close-bgi', '', '关闭bgi')
]
// 空目录显示禁用提示项，保持分组位置稳定且不产生可执行的假配置。
const groupOptions = (label, entries, emptyText) => ({
  label, options: entries.length ? entries : [{ label: emptyText, value: `empty:${label}`, disabled: true }]
})
const options = computed(() => [
  groupOptions('一条龙配置', oneLongs.value.map(name => choice('one-long', name)), catalogError.value ? '读取失败，请刷新选项' : '暂无一条龙配置'),
  groupOptions('配置组', groups.value.length ? [
    ...groups.value.map(name => choice('script-groups', name)), choice('script-groups-multiple', '', '选择多个配置组…')
  ] : [], catalogError.value ? '读取失败，请刷新选项' : '暂无配置组'),
  { label: '节点操作', options: systemOptions },
  groupOptions('凯瑟琳工坊的脚本', scripts.value.map(name => choice('script', name)), scriptsError.value ? '读取失败，请刷新选项' : '暂无工坊脚本')
])
const selectedAction = computed(() => options.value.flatMap(group => group.options).find(item => item.value === selectedValue.value && !item.disabled))
// 配置组保留用户选择顺序，空选择和已经失效的配置均禁止提交。
const canExecute = computed(() => Boolean(available.value && !props.busy && !submitting.value && !loading.value && selectedAction.value &&
  (selectedAction.value.kind !== 'script-groups-multiple' || (selectedGroups.value.length && selectedGroups.value.every(name => groups.value.includes(name))))))

// 规范远端目录，避免重复配置名称产生重复选择键。
const names = values => [...new Set((Array.isArray(values) ? values : []).filter(name => typeof name === 'string' && name.trim()))]
const loadOptions = async () => {
  if (props.connection.enabled === false || props.busy) return
  const generation = ++sequence
  const id = props.connection.id
  selectedValue.value = undefined
  selectedGroups.value = []
  oneLongs.value = []; groups.value = []; scripts.value = []
  catalogError.value = ''; scriptsError.value = ''
  loading.value = true
  // 两种目录并行读取且独立处理失败，不因旧节点缺少工坊接口而屏蔽一条龙。
  const results = await Promise.allSettled([apiMethods.getAbgiTeamCatalog(id), apiMethods.getAbgiTeamManagedScripts(id)])
  if (disposed || generation !== sequence || id !== props.connection.id) return
  const [catalog, workshop] = results
  if (catalog.status === 'fulfilled') {
    const payload = unwrap(catalog.value)
    if (Array.isArray(payload?.oneLongs) && Array.isArray(payload?.scriptGroups)) {
      oneLongs.value = names(payload.oneLongs)
      groups.value = names(payload.scriptGroups)
    } else catalogError.value = '一条龙/配置组：响应格式错误'
  } else catalogError.value = `一条龙/配置组：${errorText(catalog.reason)}`
  if (workshop.status === 'fulfilled') {
    const payload = unwrap(workshop.value)
    if (Array.isArray(payload)) scripts.value = names(payload.map(item => item.nickname))
    else scriptsError.value = '凯瑟琳工坊：响应格式错误'
  } else scriptsError.value = `凯瑟琳工坊：${errorText(workshop.reason)}`
  loaded.value = true
  loading.value = false
}
// 首次展开时按需加载目录，避免页面显示多个节点时立即产生大量请求。
const openOptions = open => { if (open && !loaded.value && !loading.value) loadOptions() }
// 切换动作时清理多配置组选择，避免隐藏参数继续生效。
watch(selectedValue, () => { selectedGroups.value = [] })

// 确认前冻结卡片编号、配置名称及配置组顺序，执行绝不引用页面焦点或批量选择。
const confirmAction = () => {
  if (!canExecute.value) return
  const id = props.connection.id
  const action = { ...selectedAction.value }
  const groupNames = action.kind === 'script-groups-multiple' ? [...selectedGroups.value] : [action.name]
  submitting.value = true
  emit('busy', true)
  const finish = () => { submitting.value = false; emit('busy', false); confirmation = null }
  confirmation = Modal.confirm({
    getContainer: getPopupContainer,
    title: `执行「${action.kind === 'script-groups-multiple' ? groupNames.join('、') : action.label}」？`,
    content: `目标节点：${props.connection.displayName}。${action.kind === 'close-bgi' ? '沿用现有接口，会同时关闭 BGI 和原神。' : '仅操作此卡片所属节点。'}`,
    okText: '执行', cancelText: '取消', onCancel: finish,
    onOk: async () => {
      // 确认期间节点可能被停用、删除或断线，重新检查后再提交快照参数。
      if (disposed || id !== props.connection.id || !available.value) { message.warning('目标节点不可用，请重新确认'); finish(); return }
      try {
        let response
        if (action.kind === 'one-long') response = await apiMethods.startAbgiTeamOneLong([id], action.name)
        else if (['script-groups', 'script-groups-multiple'].includes(action.kind)) response = await apiMethods.startAbgiTeamScriptGroups([id], groupNames)
        else response = await apiMethods.runAbgiTeamQuickAction([id], action.kind, action.kind === 'script' ? action.name : '')
        // 将可重试的动作参数随结果交给页面，失败或未知时可以只重试当前节点。
        if (!disposed) emit('result', {
          response,
          retry: {
            kind: action.kind,
            name: action.name,
            groups: [...groupNames],
            connectionIds: [id]
          }
        })
      } catch (error) {
        if (!disposed) {
          // 网络或网关直接失败时补充一条可重试结果，避免错误只存在于短暂提示中。
          emit('result', {
            response: {
              data: {
                results: [{
                  connectionId: id,
                  displayName: props.connection.displayName,
                  status: 'failed',
                  code: error?.code || 'ACTION_REQUEST_FAILED',
                  message: errorText(error)
                }]
              }
            },
            retry: {
              kind: action.kind,
              name: action.name,
              groups: [...groupNames],
              connectionIds: [id]
            }
          })
          message.error(`${props.connection.displayName}：${errorText(error)}`)
        }
      } finally { finish() }
    }
  })
}
// 连接身份或启停发生变化时作废缓存和在途目录，避免保留原地址的配置。
watch(() => [props.connection.id, props.connection.address, props.connection.enabled], () => {
  sequence += 1
  loaded.value = false; loading.value = false
  oneLongs.value = []; groups.value = []; scripts.value = []
  selectedValue.value = undefined; selectedGroups.value = []
  catalogError.value = ''; scriptsError.value = ''
})
// 卡片移除后销毁确认框并释放前端忙碌状态；不会重试或重新发送命令。
onBeforeUnmount(() => {
  disposed = true
  sequence += 1
  confirmation?.destroy()
  if (submitting.value) emit('busy', false)
})
</script>

<style scoped>
/* 卡片操作区随卡片宽度变化，保持下拉框和执行按钮相邻。 */
.node-actions { min-width: 0; }
.node-actions__heading { display: flex; align-items: center; justify-content: space-between; color: var(--team-brand-dark, #d81b60); font-size: 12px; margin-bottom: 6px; }
.node-actions__controls { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 8px; }
/* 配置组多选与错误提示只在需要时占用额外高度。 */
.node-actions__groups { width: 100%; margin-top: 8px; }
.node-actions__hint, .node-actions__error { margin-top: 7px; font-size: 11px; overflow-wrap: anywhere; }
.node-actions__hint { color: var(--team-muted, #906b7b); }
.node-actions__error { color: #b8293a; }
</style>

<style>
/* 卡片操作文字在深色玻璃背景下保持清晰，错误提示使用高对比红色。 */
html[data-theme="dark"] .node-actions.node-actions .node-actions__heading { color: var(--abgi-accent-text, #409cff); }
html[data-theme="dark"] .node-actions.node-actions .node-actions__hint { color: var(--abgi-text-secondary, #a1a1a6); }
html[data-theme="dark"] .node-actions.node-actions .node-actions__error { color: var(--abgi-danger, #ff453a); }
</style>
