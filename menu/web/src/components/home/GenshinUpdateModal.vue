<template>
  <a-modal :open="open" title="更新原神客户端" :footer="null" :mask-closable="false" @cancel="$emit('close')">
    <p class="update-intro">先检查安装目录和版本，再开始更新。关闭窗口后任务会继续运行，重新打开可查看进度。</p>
    <a-alert v-if="statusError" class="update-alert" type="error" show-icon
      message="更新状态暂时无法确认" :description="`${statusError} 正在重新连接，请勿重复启动更新。`" />
    <a-alert v-if="actionError" class="update-alert" type="error" show-icon :message="actionError" />

    <a-form layout="vertical" @submit.prevent>
      <a-form-item label="原神安装目录" help="留空时从现有配置自动查找；查找失败时可手动输入服务端电脑上的游戏目录。">
        <a-input v-model:value="installPath" placeholder="自动查找原神安装目录" :disabled="active || submitting || stopping || checking"
          @press-enter="inspect" />
      </a-form-item>
      <a-button :loading="checking" :disabled="active || submitting || stopping" @click="inspect">检查版本</a-button>
    </a-form>

    <a-alert v-if="task?.recoveryRequired || check?.recoveryRequired" class="update-alert" type="warning" show-icon
      message="游戏文件提交尚未完成，已阻止自动启动"
      description="请等待当前提交结束。若任务失败或被中断，请重新运行更新恢复，恢复完成前不要手动启动游戏。" />
    <a-alert v-if="checkError" class="update-alert" type="error" show-icon :message="checkError" />
    <a-descriptions v-if="check || task?.installPath" :column="1" size="small" class="update-details">
      <a-descriptions-item label="安装目录"><span class="update-path">{{ task?.running ? task.installPath : check?.installPath || task?.installPath }}</span></a-descriptions-item>
      <a-descriptions-item label="当前版本">{{ check?.currentVersion || task?.currentVersion || '—' }}</a-descriptions-item>
      <a-descriptions-item label="目标版本">{{ check?.targetVersion || task?.targetVersion || '—' }}</a-descriptions-item>
      <a-descriptions-item v-if="check?.audioLanguages?.length" label="语音包">{{ check.audioLanguages.join('、') }}</a-descriptions-item>
    </a-descriptions>
    <a-alert v-if="check && !active" class="update-alert" show-icon
      :type="check.engineReady === false ? 'warning' : 'info'"
      :message="check.message || (check.engineReady !== true ? '更新服务暂不可用，请稍后重新检查。' : check.canUpdate ? '有可用更新' : '当前无需更新')" />

    <section v-if="task && task.state !== 'idle'" class="update-task" aria-live="polite">
      <div class="update-status"><strong>{{ stateLabel }}</strong><span v-if="task.phase">{{ task.phase }}</span></div>
      <a-progress class="update-progress" :percent="progress" :status="progressStatus" />
      <p v-if="task.message">{{ task.message }}</p>
      <div v-if="task.totalBytes > 0 || task.downloadedBytes > 0" class="update-transfer">
        <span>{{ formatUpdateBytes(task.downloadedBytes) }} / {{ formatUpdateBytes(task.totalBytes) }}</span>
        <span v-if="active && task.speedBytesPerSecond > 0">{{ formatUpdateBytes(task.speedBytesPerSecond) }}/s</span>
      </div>
      <a-alert v-if="['failed', 'interrupted'].includes(task.state)" class="update-alert" type="error" show-icon
        :message="task.error || task.message || '更新未完成，请检查原因后重试。'" />
      <a-alert v-if="task.state === 'cancelled'" class="update-alert" type="warning" show-icon message="更新已取消，可重新检查后重试。" />
    </section>

    <a-alert class="update-alert" type="warning" show-icon message="开始更新会关闭 BGI 和原神"
      description="请先保存当前进度。确认后将下载、安装并校验客户端文件。" />
    <div class="update-actions">
      <a-button :loading="refreshing" :disabled="submitting || stopping" @click="refresh">刷新状态</a-button>
      <a-button v-if="active" danger :loading="stopping" :disabled="!connected || refreshing || submitting" @click="stop">停止更新</a-button>
      <a-button v-else type="primary" :loading="submitting" :disabled="!canStart" @click="start">
        {{ ['failed', 'cancelled', 'interrupted'].includes(task?.state) ? '重试更新' : '开始更新' }}
      </a-button>
    </div>
  </a-modal>
</template>

<script setup>
import { computed, onBeforeUnmount, watch } from 'vue'
import { apiMethods } from '@/utils/api'
import { GENSHIN_UPDATE_STATES, formatUpdateBytes, updateProgress, useGenshinUpdate } from '@/composables/useGenshinUpdate.mjs'

const props = defineProps({ open: Boolean })
defineEmits(['close'])
const updater = useGenshinUpdate(apiMethods)
const { installPath, check, task, checkError, statusError, actionError, checking, refreshing, submitting,
  stopping, connected, active, canStart, inspect, refresh, start, stop } = updater
const stateLabel = computed(() => GENSHIN_UPDATE_STATES[task.value?.state] || '状态未知')
const progress = computed(() => updateProgress(task.value))
const progressStatus = computed(() => {
  if (!connected.value || ['failed', 'interrupted', 'cancelled'].includes(task.value?.state)) return 'exception'
  if (task.value?.state === 'completed' && task.value?.running === false) return 'success'
  return active.value ? 'active' : 'normal'
})
watch(() => props.open, (open) => { if (open) updater.initialize() }, { immediate: true })
onBeforeUnmount(updater.dispose)
</script>

<style scoped>
.update-intro { color: #666; }
.update-alert { margin: 16px 0; }
.update-details { margin-top: 16px; }
.update-path { overflow-wrap: anywhere; }
.update-status, .update-transfer { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 8px; }
.update-task { margin-top: 20px; min-width: 0; max-width: 100%; }
.update-status > * { min-width: 0; max-width: 100%; overflow-wrap: anywhere; }
.update-progress { display: flex; align-items: center; gap: 8px; width: 100%; max-width: 100%; }
.update-progress :deep(.ant-progress-outer) { flex: 1; min-width: 0; width: auto; margin: 0; padding: 0; }
.update-progress :deep(.ant-progress-text) { flex: 0 0 6ch; width: 6ch; margin: 0; text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
.update-task p { overflow-wrap: anywhere; }
.update-transfer { color: #666; font-size: 13px; }
.update-actions { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 8px; margin-top: 20px; }
</style>

<style>
/* 望月暗黑：更新弹窗使用不透明靛蓝表面，说明和传输信息使用次级文字。 */
html[data-theme="dark"] .ant-modal:has(.update-intro) :is(.ant-modal-content, .ant-modal-header) {
  background: var(--abgi-surface-solid, #1b2540);
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22));
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .ant-modal:has(.update-intro) .ant-modal-content { box-shadow: var(--abgi-shadow); }
html[data-theme="dark"] .ant-modal:has(.update-intro) :is(.update-intro, .update-transfer) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .ant-modal:has(.update-intro) :is(.update-task, .update-details, .update-path) { color: var(--abgi-text, #e3e9f6); }
</style>
