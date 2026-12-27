<template>
  <!-- 两个按钮始终显示完整动作名称，当前可执行的动作由服务端的进程状态决定。 -->
  <div class="mg-process" role="group" aria-label="望月进程控制">
    <span class="mg-process-status" role="status" :class="{ running: running === true && !action }"><i aria-hidden="true"></i>{{ status }}</span>
    <button type="button" class="mg-btn mg-btn-sm" :disabled="saving || !!action || running !== false" @click="change('start')">启动望月</button>
    <button type="button" class="mg-btn mg-btn-sm" :disabled="saving || !!action || running !== true" @click="change('stop')">关闭望月</button>
  </div>
  <!-- 让具体错误换行显示在标题栏下方，目录再长也不会挤走操作按钮。 -->
  <div v-if="error" class="mg-process-error" role="alert">
    <span>{{ error }}</span><button type="button" class="mg-btn mg-btn-sm" :disabled="checking || !!action || saving" @click="refresh()">重查状态</button>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api } from '@/utils/api/client'

// 父页面按保存目录重新挂载本组件，用户尚未提交的输入不会改变进程目标。
const props = defineProps({ projectDir: { type: String, required: true }, saving: Boolean })
const emit = defineEmits(['refresh-data'])
const running = ref(null)
const action = ref('')
const checking = ref(false)
const error = ref('')
let pending
const status = computed(() => {
  if (action.value === 'start') return '正在启动…'
  if (action.value === 'stop') return '正在关闭…'
  if (running.value === null) return checking.value ? '正在查询…' : '状态未知'
  return running.value ? '运行中' : '未运行'
})

// 只接受当前目录的结果，绝不把另一个目录的进程状态用于此处的按钮。
function accept(result) {
  if (!result || typeof result.running !== 'boolean' || typeof result.projectDir !== 'string') throw Error('望月进程状态格式错误')
  if (result.projectDir !== props.projectDir) throw Error('望月项目目录已变更，请刷新数据。')
  running.value = result.running
}

// 使用页面已有的定时器查询。已知状态在慢查询期间继续展示，失败后仅锁定进程操作。
async function refresh({ keepError = false } = {}) {
  if (pending || props.saving || document.hidden) return
  const request = new AbortController()
  pending = request
  checking.value = true
  try {
    const result = await api.get('/api/moongazer/process', { signal: request.signal })
    if (request.signal.aborted) return
    accept(result)
    if (!keepError) error.value = ''
  } catch (cause) {
    if (!request.signal.aborted) {
      running.value = null
      if (!keepError) error.value = cause?.error || cause?.message || '无法读取望月运行状态'
    }
  } finally {
    if (pending === request) { pending = null; checking.value = false }
  }
}

// 操作优先于后台查询。请求失败时再确认实际运行状态，用户仍能看到失败原因并重试。
async function change(command) {
  const start = command === 'start'
  if (props.saving || action.value || running.value == null || running.value === start) return
  pending?.abort()
  const request = new AbortController()
  pending = request
  checking.value = false
  action.value = command
  error.value = ''
  let failed = false
  try {
    // 望月退出时会等待同步收尾，给关闭请求留出服务端等待和网络传输的时间。
    const options = { signal: request.signal }
    if (command === 'stop') options.timeout = 45000
    const result = await api.post(`/api/moongazer/process/${command}`, { projectDir: props.projectDir }, options)
    if (request.signal.aborted) return
    accept(result)
    emit('refresh-data')
  } catch (cause) {
    if (!request.signal.aborted) {
      running.value = null
      error.value = cause?.error || cause?.message || (start ? '启动望月失败' : '关闭望月失败')
      failed = true
    }
  } finally {
    if (pending === request) { pending = null; action.value = '' }
  }
  if (failed) refresh({ keepError: true })
}

// 使用真实进程初始化按钮，卸载时丢弃慢查询和已切走目录的操作响应。
onMounted(refresh)
onBeforeUnmount(() => pending?.abort())
defineExpose({ refresh })
</script>
