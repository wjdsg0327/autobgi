<template>
  <a-modal :open="open" :title="`${profile?.name || 'RDP'} · ${bgiOnly ? '运行 BGI' : '预定程序'}`" :footer="null"
    :get-container="modalContainer" @cancel="close">
    <div class="program-panel">
      <p class="program-account"><DesktopOutlined /> {{ account }}</p>
      <p>选择要运行的程序。需要时会先连接此账户，再执行所选程序。</p>
      <a-spin v-if="loading" />
      <a-alert v-else-if="notice" :message="notice" type="warning" show-icon />
      <template v-else>
        <label for="rdp-program-choice">预定程序</label>
        <a-select id="rdp-program-choice" v-model:value="actionId" :options="options" :get-popup-container="modalContainer"
          option-filter-prop="label" show-search placeholder="选择程序" :disabled="running || reauthOpen" />
        <span v-if="selected?.description" class="program-detail">{{ selected.description }}</span>
        <BGIRunDialog v-if="isBGIProgram(selected)" :key="selected.id" ref="bgiTarget" :program="selected"
          :editable="boundIds.has(selected.id)" :disabled="running || reauthOpen" />
        <a-alert v-if="submitted" :message="submitted" type="success" show-icon />
        <a-button type="primary" aria-label="运行所选程序" :disabled="!selected || reauthOpen" :loading="running" @click="launch">
          <template #icon><PlayCircleOutlined /></template>
          运行所选程序
        </a-button>
      </template>
      <a-button type="link" @click="openManager">管理程序与查看运行记录</a-button>
    </div>
  </a-modal>
  <a-modal :open="reauthOpen" title="验证管理员身份" ok-text="验证并运行" cancel-text="取消"
    :get-container="modalContainer" :confirm-loading="reauthBusy" @ok="reauthenticate" @cancel="cancelAuth">
    <a-form :model="credentials" layout="vertical" @finish="reauthenticate">
      <a-form-item name="username" label="ABGI 管理员账号" required>
        <a-input v-model:value="credentials.username" aria-label="ABGI 管理员账号" autocomplete="username" />
      </a-form-item>
      <a-form-item name="password" label="管理员密码" required>
        <a-input-password v-model:value="credentials.password" aria-label="管理员密码" autocomplete="current-password" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

<script setup>
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import { DesktopOutlined, PlayCircleOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

import BGIRunDialog from './BGIRunDialog.vue'
import { isBGIProgram, programLabel, programReasons, readProgramCatalog } from '@/composables/useSessionPrograms'

const props = defineProps({ open: Boolean, profile: { type: Object, default: null }, bgiOnly: Boolean })
const bgiTarget = ref(null)
const boundIds = computed(() => new Set(props.profile?.sessionActionIds || []))
const emit = defineEmits(['update:open', 'started'])
const router = useRouter()
const loading = ref(false)
const running = ref(false)
const notice = ref('')
const submitted = ref('')
const catalog = ref([])
const actionId = ref('')
const reauthOpen = ref(false)
const reauthBusy = ref(false)
const credentials = reactive({ username: '', password: '' })
const account = computed(() => props.profile?.domain
  ? `${props.profile.domain}\\${props.profile.username}` : props.profile?.username || '')
const choices = computed(() => catalog.value.filter(action => props.bgiOnly
  ? boundIds.value.has(action.id) && isBGIProgram(action)
  : !boundIds.value.size || boundIds.value.has(action.id)))
const selected = computed(() => choices.value.find(action => action.id === actionId.value))
const options = computed(() => choices.value.map(action => ({ value: action.id, label: programLabel(action) })))
let generation = 0
let pending = null
const modalContainer = () => document.fullscreenElement || document.body
const errorCode = error => error?.errorCode || error?.error_code || error?.code
const errorText = (error, fallback) => errorCode(error) === 'ACTION_ALREADY_RUNNING'
  ? '这个程序正在此账户中运行，请在运行记录中查看。'
  : programReasons[errorCode(error)] || error?.error || error?.message || fallback
const unwrap = response => response?.data ?? response

function cancelAuth() {
  pending = null
  reauthOpen.value = false
  credentials.password = ''
}
function close() {
  cancelAuth()
  emit('update:open', false)
}
function openManager() {
  const id = props.profile?.id
  close()
  router.push({ path: '/SessionActions', query: id ? { profileId: id } : {} })
}
watch([() => props.open, () => props.profile?.id, () => props.bgiOnly], async ([visible, id]) => {
  const request = ++generation
  cancelAuth()
  actionId.value = ''
  catalog.value = []
  notice.value = ''
  submitted.value = ''
  running.value = false
  loading.value = false
  if (!visible) return
  if (!id) { notice.value = '此账户档案已不存在，请关闭后重新选择。'; return }
  loading.value = true
  try {
    const result = await readProgramCatalog()
    if (request !== generation) return
    catalog.value = result.items
    notice.value = result.notice
    if (!choices.value.length && !notice.value) notice.value = props.bgiOnly
      ? '此档案没有已启用的 BGI 任务。请先创建 BGI 模板，并在档案中绑定。'
      : '暂无可运行的预定程序，请检查绑定或在程序管理中启用模板。'
    actionId.value = choices.value[0]?.id || ''
  } catch (error) {
    if (request === generation) notice.value = errorText(error, '读取预定程序失败')
  } finally {
    if (request === generation) loading.value = false
  }
}, { immediate: true })

async function submit(payload, request) {
  running.value = true
  try {
    const result = unwrap(await apiMethods.sessionActionsRun(payload))
    if (request !== generation) return
    submitted.value = '启动请求已提交，执行结果可在运行记录中查看。'
    emit('started', result)
  } catch (error) {
    if (request !== generation) return
    if (['RECENT_AUTH_REQUIRED', 'REAUTH_REQUIRED'].includes(errorCode(error))) {
      pending = { payload, request }
      credentials.password = ''
      reauthOpen.value = true
    } else message.error(errorText(error, '程序启动失败'))
  } finally {
    if (request === generation) running.value = false
  }
}
function launch() {
  if (running.value || !props.open || !props.profile?.id || !selected.value) return
  submitted.value = ''
  try {
    const overrides = bgiTarget.value?.runOverrides() || {}
    submit({ profileId: props.profile.id, actionId: actionId.value, ...overrides }, generation)
  } catch (error) {
    message.warning(error.message)
  }
}
async function reauthenticate() {
  if (reauthBusy.value || !pending) return
  if (!credentials.username.trim() || !credentials.password) {
    message.warning('请输入 ABGI 管理员账号和密码')
    return
  }
  const operation = pending
  reauthBusy.value = true
  try {
    const response = await apiMethods.login(credentials.username.trim(), credentials.password)
    if (operation !== pending || operation.request !== generation || !props.open) return
    if (!response?.aBgiToken) throw response
    localStorage.setItem('aBgiToken', response.aBgiToken)
    cancelAuth()
    await submit(operation.payload, operation.request)
  } catch (error) {
    if (operation.request === generation && props.open) message.error(errorText(error, '管理员身份验证失败'))
  } finally {
    credentials.password = ''
    reauthBusy.value = false
  }
}
onBeforeUnmount(() => {
  generation++
  cancelAuth()
})
</script>

<style scoped>
.program-panel { display: grid; gap: 14px; padding-top: 8px; color: #465468; }
.program-panel p { margin: 0; }
.program-account { display: flex; align-items: center; gap: 9px; font-weight: 600; color: #24354c; }
.program-detail { color: #708097; font-size: 13px; }
.program-panel > .ant-btn-link { justify-self: start; padding: 0; }
</style>

<style>
/* 预定程序弹窗沿用望月文字与次级提示底，外壳使用全局实色浮层。 */
html[data-theme="dark"] .program-panel,
html[data-theme="dark"] .program-panel .program-account {
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .program-panel .program-detail {
  color: var(--abgi-text-secondary, #93a2c3);
}
html[data-theme="dark"] .program-panel .ant-alert {
  background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72));
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
}
html[data-theme="dark"] .program-panel :is(.ant-alert-message, .ant-select-selection-item) {
  color: var(--abgi-text, #e3e9f6);
}
</style>
