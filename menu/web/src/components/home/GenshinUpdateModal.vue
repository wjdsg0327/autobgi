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
    <!-- 预下载任务的目标版本只用于预下载详情。 -->
    <a-descriptions v-if="check || task?.installPath || preloadVersion" :column="1" size="small" class="update-details">
      <a-descriptions-item label="安装目录"><span class="update-path">{{ task?.running ? task.installPath : check?.installPath || task?.installPath }}</span></a-descriptions-item>
      <a-descriptions-item label="当前版本">{{ check?.currentVersion || task?.currentVersion || '—' }}</a-descriptions-item>
      <a-descriptions-item v-if="!isPreload || check?.targetVersion" label="目标版本">{{ check?.targetVersion || task?.targetVersion || '—' }}</a-descriptions-item>
      <a-descriptions-item v-if="preloadVersion" label="预下载版本">{{ preloadVersion }}</a-descriptions-item>
      <!-- 资源准备完成后隐藏下载量和空间估算。 -->
      <a-descriptions-item v-if="!showPreloadCompleted && check?.preDownloadBytes > 0" label="预下载资源总量上限">
        <span>{{ formatUpdateBytes(check.preDownloadBytes) }}，实际下载量将优先复用本地文件与缓存。</span>
      </a-descriptions-item>
      <a-descriptions-item v-if="!showPreloadCompleted && check?.preDownloadRequiredBytes > 0" label="预下载所需空间">
        {{ formatUpdateBytes(check.preDownloadRequiredBytes) }}
      </a-descriptions-item>
      <a-descriptions-item v-if="check?.audioLanguages?.length" label="语音包">{{ check.audioLanguages.join('、') }}</a-descriptions-item>
    </a-descriptions>
    <!-- 完成提示优先于检查接口的通用下载引导。 -->
    <a-alert v-if="showPreloadCompleted" class="update-alert" type="success" show-icon
      :message="`预下载已完成（${check.preDownloadVersion}），待正式版上线后可直接更新`" />
    <a-alert v-else-if="check && !active" class="update-alert" show-icon
      :type="check.engineReady === false ? 'warning' : 'info'"
      :message="check.message || (check.engineReady !== true ? '更新服务暂不可用，请稍后重新检查。' : check.canUpdate ? '有可用更新' : '当前无需更新')" />

    <!-- 预下载检查异常只作提示，正式更新仍按检查结果开放。 -->
    <a-alert v-if="!showPreloadCompleted && check?.preDownloadError" class="update-alert" type="info" show-icon
      message="暂时无法确认预下载资源" :description="check.preDownloadError" />

    <!-- 检查已确认完成时，隐藏上次预下载任务的重试提示。 -->
    <section v-if="task && task.state !== 'idle' && !(showPreloadCompleted && isPreload && retryable)" class="update-task" aria-live="polite">
      <div class="update-status"><strong>{{ stateLabel }}</strong><span v-if="task.phase">{{ task.phase }}</span></div>
      <a-progress class="update-progress" :percent="progress" :status="progressStatus" />
      <p v-if="task.message">{{ task.message }}</p>
      <div v-if="task.totalBytes > 0 || task.downloadedBytes > 0" class="update-transfer">
        <span>{{ formatUpdateBytes(task.downloadedBytes) }} / {{ formatUpdateBytes(task.totalBytes) }}</span>
        <span v-if="active && task.speedBytesPerSecond > 0">{{ formatUpdateBytes(task.speedBytesPerSecond) }}/s</span>
      </div>
      <a-alert v-if="['failed', 'interrupted'].includes(task.state)" class="update-alert" type="error" show-icon
        :message="task.error || task.message || `${actionName}未完成，请检查原因后重试。`" />
      <a-alert v-if="task.state === 'cancelled'" class="update-alert" type="warning" show-icon :message="`${actionName}已取消，可重新检查后重试。`" />
    </section>

    <!-- 两项操作同时可选时分别说明对正在运行程序的影响。 -->
    <a-alert v-if="active ? isPreload : !preDownloadCompleted && check?.preDownloadAvailable" class="update-alert" type="info" show-icon
      message="预下载仅下载并校验资源到缓存目录，不会关闭 BGI 和原神" />
    <a-alert v-if="active ? !isPreload : (!preDownloadCompleted && !check?.preDownloadAvailable) || check?.canUpdate" class="update-alert" type="warning" show-icon message="开始更新会关闭 BGI 和原神"
      description="请先保存当前进度。确认后将下载、安装并校验客户端文件。" />
    <div class="update-actions">
      <a-button :loading="refreshing" :disabled="submitting || stopping" @click="refresh">刷新状态</a-button>
      <a-button v-if="active" danger :loading="stopping" :disabled="!connected || refreshing || submitting" @click="stop">停止{{ actionName }}</a-button>
      <template v-else>
        <!-- 已完成时保留禁用按钮，避免误以为预下载入口消失。 -->
        <a-button v-if="preDownloadCompleted" disabled>已完成预下载</a-button>
        <a-button v-else-if="canPreload || submittingAction === 'preload'" :loading="submittingAction === 'preload'" :disabled="!canPreload" @click="preload">
          {{ retryable && isPreload ? '重试预下载' : '开始预下载' }}
        </a-button>
        <a-button type="primary" :loading="submittingAction === 'update'" :disabled="!canStart" @click="start">
          {{ retryable && !isPreload ? '重试更新' : '开始更新' }}
        </a-button>
      </template>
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
  submittingAction, stopping, connected, active, isPreload, preDownloadCompleted, canStart, canPreload, inspect, refresh, start, preload, stop } = updater

// 任务运行期间优先展示实时进度。
const showPreloadCompleted = computed(() => preDownloadCompleted.value && !active.value)
// 重新打开弹窗时可能只有任务状态，使用预下载任务的目标版本补齐详情。
const preloadVersion = computed(() => check.value?.preDownloadVersion || (isPreload.value && task.value?.targetVersion))
const actionName = computed(() => isPreload.value ? '预下载' : '更新')
const retryable = computed(() => ['failed', 'cancelled', 'interrupted'].includes(task.value?.state))
// 下载、校验等通用阶段沿用原有文案，终态标明所属操作。
const preloadStates = { preparing: '准备预下载', completed: '预下载完成', failed: '预下载失败', cancelled: '预下载已取消', interrupted: '预下载中断' }
const stateLabel = computed(() => {
  const state = task.value?.state
  return (isPreload.value && preloadStates[state]) || GENSHIN_UPDATE_STATES[state] || '状态未知'
})
const progress = computed(() => updateProgress(task.value))
const progressStatus = computed(() => {
  if (!connected.value || retryable.value) return 'exception'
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
/* 深色玻璃：更新弹窗使用不透明深色表面，说明和传输信息使用次级文字。 */
html[data-theme="dark"] .ant-modal:has(.update-intro) :is(.ant-modal-content, .ant-modal-header) {
  background: var(--abgi-surface-solid, #1c1c1e);
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14));
  color: var(--abgi-text, #f5f5f7);
}
html[data-theme="dark"] .ant-modal:has(.update-intro) .ant-modal-content { box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(255, 255, 255, 0.18), 0 12px 32px rgba(0, 0, 0, 0.45)); }
html[data-theme="dark"] .ant-modal:has(.update-intro) :is(.update-intro, .update-transfer) { color: var(--abgi-text-secondary, #a1a1a6); }
html[data-theme="dark"] .ant-modal:has(.update-intro) :is(.update-task, .update-details, .update-path) { color: var(--abgi-text, #f5f5f7); }
</style>
