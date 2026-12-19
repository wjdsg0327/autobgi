<template>
  <article
    ref="rootElement"
    class="monitor-card"
    :class="{
      'is-focused': focused,
      'is-selected': selected,
      'is-fullscreen': fullscreen,
      'is-disabled': connection.enabled === false
    }"
    tabindex="0"
    :aria-label="`${displayName} 节点监控`"
    @click="emit('focus')"
    @keydown.enter.self="emit('focus')"
    @keydown.space.prevent.self="emit('focus')"
  >
    <header class="card-header">
      <div class="node-selection" @click.stop>
        <a-checkbox
          :checked="selected"
          :aria-label="`批量选择 ${displayName}`"
          @change="handleSelectedChange"
        />
      </div>

      <span
        class="connection-dot"
        :class="`is-${connectionStatus}`"
        aria-hidden="true"
      ></span>

      <div class="node-identity">
        <div class="node-title-row">
          <strong class="node-name" :title="displayName">{{ displayName }}</strong>
          <span class="status-label" :class="`is-${connectionStatus}`">
            {{ connectionStatusMeta.label }}
          </span>
          <span
            v-if="actionResult"
            class="result-badge"
            :class="`is-${actionResultMeta.key}`"
            :title="actionResult.message || actionResult.error || actionResult.code || ''"
          >
            {{ actionResultMeta.label }}
          </span>
        </div>
      </div>

      <div class="header-actions" @click.stop>
        <a-tooltip title="刷新监控">
          <a-button
            class="icon-button"
            type="text"
            size="small"
            shape="circle"
            :aria-label="`刷新 ${displayName}`"
            @click="emit('refresh', connection.id)"
          >
            <template #icon><ReloadOutlined /></template>
          </a-button>
        </a-tooltip>
        <a-tooltip title="检测连接">
          <a-button
            class="icon-button"
            type="text"
            size="small"
            shape="circle"
            :loading="testing"
            :aria-label="`检测 ${displayName}`"
            @click="emit('test', connection.id)"
          >
            <template #icon><ApiOutlined /></template>
          </a-button>
        </a-tooltip>
        <a-tooltip :title="connection.enabled === false ? '启用节点' : '停用节点'">
          <a-button
            class="icon-button"
            type="text"
            size="small"
            shape="circle"
            :loading="enabledLoading"
            :aria-label="connection.enabled === false ? `启用 ${displayName}` : `停用 ${displayName}`"
            @click="emit('toggle-enabled', connection.id, connection.enabled === false)"
          >
            <template #icon>
              <CheckCircleOutlined v-if="connection.enabled === false" />
              <PoweroffOutlined v-else />
            </template>
          </a-button>
        </a-tooltip>
        <a-tooltip title="编辑连接">
          <a-button
            class="icon-button"
            type="text"
            size="small"
            shape="circle"
            :aria-label="`编辑 ${displayName}`"
            @click="emit('edit', connection)"
          >
            <template #icon><EditOutlined /></template>
          </a-button>
        </a-tooltip>
        <a-tooltip title="删除连接">
          <a-button
            class="icon-button is-danger"
            type="text"
            size="small"
            shape="circle"
            danger
            :aria-label="`删除 ${displayName}`"
            @click="emit('delete', connection)"
          >
            <template #icon><DeleteOutlined /></template>
          </a-button>
        </a-tooltip>
        <a-tooltip :title="fullscreen ? '退出全屏' : '全屏监控'">
          <a-button
            class="icon-button"
            type="text"
            size="small"
            shape="circle"
            :aria-label="fullscreen ? `退出 ${displayName} 全屏` : `全屏查看 ${displayName}`"
            @click="emit('fullscreen', connection.id)"
          >
            <template #icon>
              <FullscreenExitOutlined v-if="fullscreen" />
              <FullscreenOutlined v-else />
            </template>
          </a-button>
        </a-tooltip>
        <a-tooltip v-if="focused" title="收起详情">
          <a-button
            class="icon-button"
            type="text"
            size="small"
            shape="circle"
            :aria-label="`收起 ${displayName} 详情`"
            @click="emit('collapse')"
          >
            <template #icon><UpOutlined /></template>
          </a-button>
        </a-tooltip>
      </div>
    </header>

    <div class="card-primary">
      <section class="media-stage" aria-label="节点桌面画面">
        <img
          ref="mediaImageRef"
          v-if="mediaUrl && mediaActive"
          :key="mediaGeneration"
          :data-media-generation="mediaGeneration"
          :src="mediaUrl"
          class="media-image"
          :alt="`${displayName} ${mediaMode === 'screen' ? '屏幕共享' : '桌面截图'}`"
          draggable="false"
          @load="handleMediaLoad"
          @error="handleMediaError"
        />
        <div v-else class="media-placeholder">
          <DesktopOutlined />
          <span>{{ primaryMediaError || '等待桌面画面' }}</span>
        </div>

        <div
          v-if="mediaLoading"
          class="media-overlay is-loading"
          role="status"
          aria-live="polite"
        >
          <a-spin size="small" />
          <span>{{ mediaMode === 'screen' ? '正在连接屏幕共享' : '正在刷新截图' }}</span>
        </div>

        <div v-if="primaryMediaError && hasMedia" class="media-overlay is-error" role="status">
          <WarningOutlined />
          <span>{{ primaryMediaError }}</span>
        </div>

        <div v-if="mediaMode === 'screenshot' && monitor.screenshotStale" class="stale-banner">
          <WarningOutlined />
          <span>画面已过期{{ screenshotUpdatedLabel ? ` · ${screenshotUpdatedLabel}` : '' }}</span>
        </div>

        <div class="media-status">
          {{ mediaStatusText }}
        </div>
        <div class="media-mode-control" @click.stop @keydown.stop>
          <a-segmented
            size="small"
            :value="mediaMode"
            :options="mediaModeOptions"
            aria-label="选择画面来源"
            @change="value => emit('media-mode-change', value)"
          />
        </div>
      </section>

      <section class="runtime-panel">
        <div class="runtime-heading">
          <div>
            <span class="runtime-kicker">执行状态</span>
            <strong>{{ runtimeTitle }}</strong>
          </div>
          <div class="runtime-heading-meta">
            <span class="runtime-state" :class="`is-${runtimeStateMeta.key}`">
              <span class="runtime-state-dot" aria-hidden="true"></span>
              {{ runtimeStateMeta.label }}
            </span>
            <span class="sample-time">{{ sampledAtLabel }}</span>
          </div>
        </div>

        <div v-if="monitor.runtimeError" class="runtime-error" role="status">
          <WarningOutlined />
          <span>{{ monitor.runtimeError }}</span>
        </div>

        <div class="runtime-grid">
          <div class="runtime-item">
            <span>配置组</span>
            <strong :title="runtimeValue('group')">{{ runtimeValue('group') }}</strong>
          </div>
          <div class="runtime-item">
            <span>路线</span>
            <strong :title="runtimeValue('line')">{{ runtimeValue('line') }}</strong>
          </div>
          <div class="runtime-item is-wide">
            <span>脚本</span>
            <strong :title="runtimeValue('scriptName')">{{ runtimeValue('scriptName') }}</strong>
          </div>
        </div>

        <div class="progress-head">
          <span>{{ progressLabel || monitor.runtime?.progress || monitor.runtime?.jsProgress || '暂无进度' }}</span>
          <strong>{{ normalizedProgress }}%</strong>
        </div>
        <div class="chunk-progress" :aria-label="`运行进度 ${normalizedProgress}%`">
          <span
            v-for="index in 20"
            :key="index"
            class="progress-chunk"
            :class="{ 'is-active': index <= activeProgressChunks }"
          ></span>
        </div>

        <div class="runtime-log" @click.stop>
          <div class="runtime-log__heading">
            <span class="runtime-log__file" :title="logState.fileName || '实时日志'">
              {{ logState.fileName || '实时日志' }}
            </span>
            <span class="runtime-log__state" :class="`is-${logStatusMeta.key}`" :title="logState.error || logStatusMeta.label">
              <i aria-hidden="true"></i>{{ logStatusMeta.label }}
            </span>
          </div>
          <div
            ref="logViewport"
            class="runtime-log__viewport"
            role="log"
            :aria-label="`${displayName} 实时日志`"
            @scroll="handleLogScroll"
          >
            <pre v-if="logState.text" class="runtime-log__text">{{ logState.text }}</pre>
            <div v-else class="runtime-log__empty" :class="{ 'is-error': logState.error }">
              {{ logEmptyText }}
            </div>
          </div>
        </div>
      </section>
    </div>

    <!-- 统一操作插槽始终可见，不必先展开卡片；阻止事件冒泡改变节点焦点。 -->
    <section v-if="$slots.actions" class="card-actions" @click.stop @keydown.stop>
      <slot name="actions" />
    </section>
    <section v-if="focused" class="expanded-area" @click.stop>
      <slot name="expanded" />
    </section>
  </article>
</template>

<script setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import {
  ApiOutlined,
  CheckCircleOutlined,
  DeleteOutlined,
  DesktopOutlined,
  EditOutlined,
  FullscreenExitOutlined,
  FullscreenOutlined,
  PoweroffOutlined,
  ReloadOutlined,
  UpOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'

const props = defineProps({
  connection: { type: Object, required: true },
  monitor: { type: Object, default: () => ({}) },
  focused: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  fullscreen: { type: Boolean, default: false },
  testing: { type: Boolean, default: false },
  enabledLoading: { type: Boolean, default: false },
  progressPercent: { type: Number, default: 0 },
  progressLabel: { type: String, default: '' },
  // 刷新间隔由页面统一传入，避免卡片文案与实际轮询周期不一致。
  screenshotIntervalMs: { type: Number, default: 15000 },
  mediaMode: { type: String, default: 'screenshot' },
  actionResult: { type: Object, default: null }
})

const mediaModeOptions = [
  { label: '截图', value: 'screenshot' },
  { label: '共享', value: 'screen' }
]

const emit = defineEmits([
  'focus',
  'toggle-selected',
  'toggle-enabled',
  'fullscreen',
  'collapse',
  'refresh',
  'test',
  'edit',
  'delete',
  'media-mode-change',
  'media-loaded',
  'media-error'
])

const rootElement = ref(null)
const mediaImageRef = ref(null)
const logViewport = ref(null)
const logAutoScroll = ref(true)
// 每次换图都使用新代次，透明占位图和已卸载图片的事件不能恢复旧连接。
const mediaGeneration = ref(0)
const mediaActive = ref(false)
let mediaDisposed = false
let mediaDeactivated = false
const stoppedStreamImage = 'data:image/gif;base64,R0lGODlhAQABAAD/ACwAAAAAAQABAAACADs='
// 不依赖父组件引用或 Vue 的异步 DOM 移除，卡片自身同步中止真实图片请求。
const stopMediaStream = () => {
  mediaActive.value = false
  mediaGeneration.value += 1
  if (mediaImageRef.value) mediaImageRef.value.src = stoppedStreamImage
}
defineExpose({ rootElement, stopMediaStream })

const displayName = computed(() => (
  props.connection.displayName ||
  props.connection.systemName ||
  '未命名节点'
))

const connectionStatus = computed(() => {
  if (props.connection.enabled === false) return 'disabled'
  const status = String(props.connection.connectionStatus || 'unknown')
  return ['online', 'offline', 'auth_failed', 'disabled'].includes(status) ? status : 'unknown'
})

const connectionStatusMeta = computed(() => ({
  online: { label: '连接正常' },
  offline: { label: '连接中断' },
  auth_failed: { label: '鉴权失败' },
  disabled: { label: '已停用' },
  unknown: { label: '待检测' }
}[connectionStatus.value]))

const runtimeRunning = computed(() => props.monitor.runtime?.running === true)
const runtimeTitle = computed(() => (
  props.connection.enabled === false
    ? '节点已停用'
    : (
  props.monitor.runtime?.title || (
    !props.monitor.runtime?.sampledAt
      ? '等待状态'
      : (runtimeRunning.value ? '任务执行中' : '当前空闲')
  )
    )
))
const runtimeStateMeta = computed(() => {
  if (props.connection.enabled === false) return { key: 'disabled', label: '已停用' }
  if (props.monitor.runtimeError) return { key: 'error', label: '异常' }
  if (!props.monitor.runtime?.sampledAt) return { key: 'pending', label: '待采样' }
  return runtimeRunning.value
    ? { key: 'running', label: '运行中' }
    : { key: 'idle', label: '空闲' }
})

const normalizedProgress = computed(() => {
  const value = Number(props.progressPercent)
  if (!Number.isFinite(value)) return 0
  return Math.min(100, Math.max(0, Math.round(value)))
})
const activeProgressChunks = computed(() => Math.ceil(normalizedProgress.value / 5))

const mediaMode = computed(() => props.mediaMode === 'screen' ? 'screen' : 'screenshot')
const mediaUrl = computed(() => mediaMode.value === 'screen' ? props.monitor.screenStreamUrl : props.monitor.screenshotUrl)
const hasMedia = computed(() => Boolean(mediaUrl.value))
// multipart 屏幕共享的 img.load 事件并不稳定，画面模式下不使用连接中遮罩覆盖已经显示的帧。
const mediaLoading = computed(() => Boolean(mediaMode.value === 'screenshot'
  && props.monitor.screenshotLoading && !props.monitor.screenshotUrl))
const primaryMediaError = computed(() => mediaMode.value === 'screen' ? props.monitor.screenStreamError : props.monitor.screenshotError)

// 同步取消上一个来源，防止截图和共享模式快速切换时留下旧 multipart 请求。
watch([mediaMode, mediaUrl], () => {
  stopMediaStream()
  mediaActive.value = Boolean(mediaUrl.value) && !mediaDisposed && !mediaDeactivated
}, { immediate: true, flush: 'sync' })

// 同时检查节点、地址和代次，主动取消产生的 load/error 不得触发父页面重连。
const isCurrentMediaEvent = event => {
  const image = event?.currentTarget
  return !mediaDisposed && !mediaDeactivated && mediaActive.value && image === mediaImageRef.value
    && Number(image?.dataset.mediaGeneration) === mediaGeneration.value
    && image?.getAttribute('src') === mediaUrl.value
}
const handleMediaLoad = event => {
  if (isCurrentMediaEvent(event)) emit('media-loaded', props.connection.id, mediaUrl.value)
}
const handleMediaError = event => {
  if (isCurrentMediaEvent(event)) emit('media-error', props.connection.id, mediaUrl.value)
}

// 过滤移除卡片、离开路由和缓存页面停用都必须执行本地断流。
onBeforeUnmount(() => {
  mediaDisposed = true
  stopMediaStream()
})
onDeactivated(() => {
  mediaDeactivated = true
  stopMediaStream()
})
onActivated(() => {
  mediaDeactivated = false
  if (!mediaDisposed) mediaActive.value = Boolean(mediaUrl.value)
})

const actionResultMeta = computed(() => {
  const key = ['success', 'failed', 'unknown', 'busy'].includes(props.actionResult?.status)
    ? props.actionResult.status
    : 'unknown'
  return {
    key,
    label: {
      success: '下发成功',
      failed: '下发失败',
      unknown: '结果未知',
      busy: '节点忙碌'
    }[key]
  }
})

const runtimeValue = (key) => {
  const value = props.monitor.runtime?.[key]
  return value === null || value === undefined || String(value).trim() === '' ? '-' : String(value)
}

const formatTime = (value, includeDate = false) => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return String(value)
  return new Intl.DateTimeFormat('zh-CN', {
    ...(includeDate ? { month: '2-digit', day: '2-digit' } : {}),
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  }).format(date)
}

const sampledAtLabel = computed(() => {
  const value = props.monitor.runtime?.sampledAt || props.monitor.screenshotUpdatedAt
  const formatted = formatTime(value)
  return formatted ? `更新 ${formatted}` : '尚未采样'
})
const screenshotUpdatedLabel = computed(() => formatTime(props.monitor.screenshotUpdatedAt, true))
const screenshotRefreshTime = computed(() => formatTime(props.monitor.screenshotUpdatedAt))
const screenshotIntervalLabel = computed(() => {
  const seconds = Math.max(1, Math.round(Number(props.screenshotIntervalMs || 0) / 1000))
  return seconds >= 60 ? `${Math.round(seconds / 60)} 分钟` : `${seconds} 秒`
})
const mediaStatusText = computed(() => {
  if (mediaMode.value === 'screen') return '屏幕共享 · 直接画面'
  return `截图约每 ${screenshotIntervalLabel.value}${screenshotRefreshTime.value ? ` · ${screenshotRefreshTime.value}` : ''}`
})
const logState = computed(() => props.monitor.log || {})
const logStatusMeta = computed(() => ({
  connecting: { key: 'connecting', label: '连接中' },
  reconnecting: { key: 'reconnecting', label: '重连中' },
  live: { key: 'live', label: '实时' },
  error: { key: 'error', label: '连接失败' },
  disabled: { key: 'disabled', label: '已停用' },
  hidden: { key: 'hidden', label: '页面隐藏' },
  offscreen: { key: 'offscreen', label: '离屏暂停' }
}[logState.value.status] || { key: 'offscreen', label: '等待连接' }))
const logEmptyText = computed(() => {
  if (logState.value.error) return logState.value.error
  return {
    connecting: '正在连接节点实时日志…',
    reconnecting: '连接已断开，正在重试…',
    live: '已连接，等待新日志…',
    disabled: '节点已停用，实时日志不可用',
    hidden: '页面隐藏时已暂停实时日志',
    offscreen: '卡片进入可视区域后连接实时日志'
  }[logState.value.status] || '等待实时日志连接…'
})

const scrollLogToBottom = () => {
  const viewport = logViewport.value
  if (viewport) viewport.scrollTop = viewport.scrollHeight
}
const handleLogScroll = () => {
  const viewport = logViewport.value
  if (!viewport) return
  logAutoScroll.value = viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight <= 12
}
watch(() => logState.value.fileName, () => {
  logAutoScroll.value = true
  nextTick(scrollLogToBottom)
})
watch(() => logState.value.text, () => {
  if (logAutoScroll.value) nextTick(scrollLogToBottom)
})

const handleSelectedChange = (event) => {
  emit('toggle-selected', props.connection.id, Boolean(event?.target?.checked))
}
</script>

<style scoped>
.monitor-card {
  /* 卡片颜色从团酱页面继承，保留原粉色作为默认回退。 */
  --brand: var(--team-brand, #ff3385);
  --brand-soft: var(--team-brand-soft, #ff66a3);
  --brand-dark: var(--team-brand-dark, #d81b60);
  --panel-border: var(--team-panel-border, rgba(255, 102, 163, 0.42));
  --muted: var(--team-card-muted, var(--team-muted, #8d6375));
  position: relative;
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--panel-border);
  border-radius: 8px;
  outline: none;
  background: var(--team-card-bg, rgba(255, 255, 255, 0.84));
  box-shadow: var(--team-card-shadow, 0 10px 28px rgba(216, 27, 96, 0.13), inset 0 1px 0 rgba(255, 255, 255, 0.9));
  color: var(--team-text, #452b36);
  cursor: pointer;
  transition: border-color 180ms ease, box-shadow 180ms ease, transform 180ms ease;
  backdrop-filter: blur(16px);
}

.monitor-card:hover {
  border-color: var(--team-brand, rgba(255, 51, 133, 0.74));
  box-shadow: var(--team-card-hover-shadow, 0 13px 34px rgba(216, 27, 96, 0.2), inset 0 1px 0 #fff);
  transform: translateY(-1px);
}

.monitor-card:focus-visible {
  box-shadow: var(--team-card-focus-shadow, 0 0 0 3px rgba(255, 51, 133, 0.24), 0 13px 34px rgba(216, 27, 96, 0.2));
}

.monitor-card.is-selected {
  border-color: var(--brand-soft);
}

.monitor-card.is-focused {
  border-color: var(--brand);
  box-shadow: var(--team-card-selected-shadow, 0 0 0 2px rgba(255, 51, 133, 0.13), 0 18px 44px rgba(216, 27, 96, 0.23));
}

.card-header {
  display: grid;
  min-height: 54px;
  grid-template-columns: auto auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
  padding: 7px 8px;
  border-bottom: 1px solid var(--team-line, rgba(255, 102, 163, 0.2));
  background: var(--team-card-header-bg, linear-gradient(90deg, rgba(255, 236, 245, 0.92), rgba(255, 255, 255, 0.72)));
}

.node-selection {
  display: inline-flex;
  align-items: center;
}

.connection-dot {
  width: 9px;
  height: 9px;
  flex: 0 0 9px;
  border-radius: 50%;
  background: #9aa0a9;
}

.connection-dot.is-online {
  background: #15956a;
  box-shadow: 0 0 0 3px rgba(21, 149, 106, 0.15);
}

.connection-dot.is-offline { background: #d14d5b; }
.connection-dot.is-auth_failed { background: #c47a16; }
.connection-dot.is-disabled { background: #a4aab3; box-shadow: 0 0 0 3px rgba(164, 170, 179, 0.14); }

.node-identity { min-width: 0; }

.node-title-row {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 5px;
}

.node-name {
  overflow: hidden;
  min-width: 32px;
  color: var(--brand-dark);
  font-family: var(--team-font, "Comic Sans MS", "Microsoft YaHei", sans-serif);
  font-size: 14px;
  font-weight: 900;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status-label,
.result-badge {
  flex: 0 0 auto;
  padding: 1px 5px;
  border: 1px solid transparent;
  border-radius: 7px;
  font-size: 10px;
  font-weight: 800;
  line-height: 17px;
  white-space: nowrap;
}

.status-label { color: #68707b; background: #eef0f3; }
.status-label.is-online { color: #087549; background: #dff8ea; }
.status-label.is-offline { color: #b8293a; background: #ffe3e7; }
.status-label.is-auth_failed { color: #9d5c04; background: #fff0cf; }
.status-label.is-disabled { color: #68707b; background: #eef0f3; }
.result-badge.is-success { color: #087549; background: #dff8ea; }
.result-badge.is-failed { color: #b8293a; background: #ffe3e7; }
.result-badge.is-unknown { color: #9d5c04; background: #fff0cf; }
.result-badge.is-busy { color: #6c4eb6; background: #eee8ff; }

.header-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 1px;
}

.icon-button {
  color: var(--team-icon, #a33b6c);
}

.icon-button:hover,
.icon-button:focus-visible {
  color: var(--brand-dark);
  background: var(--team-tint, rgba(255, 102, 163, 0.12));
}

.icon-button.is-danger:hover,
.icon-button.is-danger:focus-visible {
  background: rgba(209, 77, 91, 0.1);
}

.card-primary {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
}

.monitor-card.is-focused .card-primary {
  grid-template-columns: minmax(0, 1.45fr) minmax(210px, 0.85fr);
}

.media-stage {
  position: relative;
  display: flex;
  aspect-ratio: 16 / 9;
  min-width: 0;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  background: #100c0e;
}

.media-image {
  width: 100%;
  height: 100%;
  object-fit: contain;
  user-select: none;
}

.media-placeholder {
  display: flex;
  max-width: 78%;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  color: #d7a5bb;
  font-size: 12px;
  text-align: center;
}

.media-placeholder > :first-child { font-size: 24px; }

.media-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 16px;
  background: var(--team-media-overlay, rgba(16, 12, 14, 0.72));
  color: #fff;
  font-size: 12px;
  text-align: center;
}

.media-overlay.is-error { color: #ffd8e4; }

.stale-banner {
  position: absolute;
  top: 8px;
  left: 8px;
  display: flex;
  max-width: calc(100% - 16px);
  align-items: center;
  gap: 5px;
  padding: 4px 7px;
  border: 1px solid rgba(255, 199, 91, 0.45);
  border-radius: 6px;
  background: rgba(89, 52, 0, 0.86);
  color: #ffe6ad;
  font-size: 10px;
  font-weight: 700;
}

.media-status {
  position: absolute;
  right: 7px;
  bottom: 7px;
  padding: 3px 6px;
  border-radius: 5px;
  background: rgba(16, 12, 14, 0.72);
  color: #e7d7de;
  font-size: 9px;
  font-weight: 700;
}

.media-mode-control {
  position: absolute;
  top: 7px;
  right: 7px;
  z-index: 2;
}

.media-mode-control :deep(.ant-segmented) {
  background: var(--team-media-overlay, rgba(16, 12, 14, 0.72));
}

.media-mode-control :deep(.ant-segmented-item) {
  color: #f6e8ee;
  font-size: 10px;
}

.runtime-panel {
  display: flex;
  min-width: 0;
  flex-direction: column;
  padding: 10px;
  border-top: 1px solid var(--team-line, rgba(255, 102, 163, 0.2));
  background: var(--team-panel-soft, rgba(255, 248, 251, 0.74));
}

.monitor-card.is-focused .runtime-panel {
  border-top: 0;
  border-left: 1px solid var(--team-line, rgba(255, 102, 163, 0.2));
}

.monitor-card:not(.is-focused) .card-header {
  grid-template-columns: auto auto minmax(0, 1fr);
}

.monitor-card:not(.is-focused) .header-actions {
  grid-column: 1 / -1;
  padding-top: 4px;
  border-top: 1px solid var(--team-separator, rgba(255, 102, 163, 0.13));
}

.runtime-heading,
.progress-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.runtime-heading > div { min-width: 0; }

.runtime-heading-meta {
  display: flex;
  min-width: 0;
  flex: 0 0 auto;
  align-items: flex-end;
  gap: 7px;
}

.runtime-kicker {
  display: block;
  color: var(--brand-soft);
  font-size: 9px;
  font-weight: 900;
  text-transform: uppercase;
}

.runtime-heading strong {
  display: block;
  overflow: hidden;
  margin-top: 1px;
  color: var(--brand-dark);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sample-time {
  flex: 0 0 auto;
  color: var(--muted);
  font-size: 9px;
}

.runtime-state {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  border: 1px solid transparent;
  border-radius: 6px;
  font-size: 9px;
  font-weight: 800;
  white-space: nowrap;
}

.runtime-state-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.runtime-state.is-running { color: #087549; border-color: rgba(21, 149, 106, 0.2); background: #e5f9ed; }
.runtime-state.is-idle { color: #68707b; border-color: rgba(104, 112, 123, 0.14); background: #eef0f3; }
.runtime-state.is-pending { color: #8d6375; border-color: rgba(141, 99, 117, 0.16); background: #f8eef3; }
.runtime-state.is-error { color: #b8293a; border-color: rgba(184, 41, 58, 0.16); background: #ffe3e7; }
.runtime-state.is-disabled { color: #68707b; border-color: rgba(104, 112, 123, 0.14); background: #eef0f3; }

.runtime-error {
  display: flex;
  align-items: center;
  gap: 5px;
  overflow: hidden;
  margin-top: 7px;
  padding: 5px 7px;
  border-radius: 5px;
  background: #ffe3e7;
  color: #b8293a;
  font-size: 10px;
}

.runtime-error span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.runtime-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 5px;
  margin-top: 8px;
}

.runtime-item {
  min-width: 0;
  padding: 5px 6px;
  border: 1px solid var(--team-separator, rgba(255, 102, 163, 0.17));
  border-radius: 5px;
  background: var(--team-panel, rgba(255, 255, 255, 0.74));
}

.runtime-item.is-wide { grid-column: 1 / -1; }

.runtime-item span {
  display: block;
  color: var(--muted);
  font-size: 9px;
}

.runtime-item strong {
  display: block;
  overflow: hidden;
  margin-top: 1px;
  color: var(--team-text, #603447);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.progress-head {
  margin-top: 8px;
  color: var(--team-muted-strong, #8c526c);
  font-size: 9px;
}

.progress-head span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.progress-head strong { color: var(--brand-dark); font-size: 11px; }

.chunk-progress {
  display: grid;
  height: 9px;
  grid-template-columns: repeat(20, minmax(0, 1fr));
  gap: 2px;
  margin-top: 4px;
}

.progress-chunk {
  border-radius: 2px;
  background: var(--team-progress-track, rgba(216, 27, 96, 0.12));
}

.progress-chunk.is-active {
  background: linear-gradient(180deg, var(--team-brand-highlight, #ff8cba), var(--brand));
  box-shadow: var(--team-progress-shadow, 0 0 5px rgba(255, 51, 133, 0.22));
}

.runtime-log {
  display: flex;
  min-width: 0;
  min-height: 84px;
  flex: 1 1 84px;
  flex-direction: column;
  margin-top: 7px;
  overflow: hidden;
  border: 1px solid var(--team-line, rgba(255, 102, 163, 0.2));
  border-radius: 5px;
  background: var(--team-panel, rgba(255, 255, 255, 0.68));
  cursor: text;
}

.runtime-log__heading {
  display: flex;
  min-width: 0;
  flex: 0 0 auto;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 6px;
  border-bottom: 1px solid var(--team-separator, rgba(255, 102, 163, 0.14));
  background: var(--team-panel-soft, rgba(255, 240, 247, 0.72));
}

.runtime-log__file {
  overflow: hidden;
  min-width: 0;
  color: var(--team-muted-strong, #8c526c);
  font-size: 9px;
  font-weight: 800;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.runtime-log__state {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 4px;
  color: var(--muted);
  font-size: 8px;
  font-weight: 800;
  white-space: nowrap;
}

.runtime-log__state i {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: currentColor;
}

.runtime-log__state.is-live { color: #087549; }
.runtime-log__state.is-connecting,
.runtime-log__state.is-reconnecting { color: #9d5c04; }
.runtime-log__state.is-error { color: #b8293a; }
.runtime-log__state.is-disabled,
.runtime-log__state.is-hidden,
.runtime-log__state.is-offscreen { color: #7e7780; }

.runtime-log__viewport {
  min-height: 0;
  flex: 1 1 auto;
  overflow: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: var(--team-scrollbar, rgba(216, 27, 96, 0.3)) transparent;
}

.monitor-card:not(.is-focused) .runtime-log__viewport {
  height: 64px;
  flex: 0 0 64px;
}

.runtime-log__text {
  margin: 0;
  padding: 5px 6px;
  color: var(--team-text, #684354);
  font-family: Consolas, "Cascadia Mono", monospace;
  font-size: 8px;
  line-height: 1.45;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.runtime-log__empty {
  display: flex;
  min-height: 100%;
  align-items: center;
  justify-content: center;
  padding: 8px;
  color: var(--muted);
  font-size: 9px;
  text-align: center;
}

.runtime-log__empty.is-error { color: #b8293a; }

.runtime-log__viewport::-webkit-scrollbar { width: 5px; height: 5px; }
.runtime-log__viewport::-webkit-scrollbar-thumb { border-radius: 4px; background: var(--team-scrollbar, rgba(216, 27, 96, 0.3)); }
.runtime-log__viewport::-webkit-scrollbar-track { background: transparent; }

.monitor-card.is-fullscreen .runtime-log,
.monitor-card:fullscreen .runtime-log {
  min-height: 180px;
}

/* 卡片统一操作区域在折叠和全屏时都保留入口。 */
.card-actions { flex: 0 0 auto; padding: 10px; border-top: 1px solid var(--team-line, rgba(255, 102, 163, 0.26)); background: var(--team-panel, rgba(255, 252, 253, 0.88)); cursor: default; }

.expanded-area {
  padding: 12px;
  border-top: 1px solid var(--team-line, rgba(255, 102, 163, 0.26));
  background: var(--team-panel, rgba(255, 252, 253, 0.88));
  cursor: default;
}

.monitor-card.is-fullscreen,
.monitor-card:fullscreen {
  display: flex;
  width: 100vw;
  height: 100vh;
  border: 0;
  border-radius: 0;
  flex-direction: column;
  background: var(--team-bg, #ffecf5);
  cursor: default;
}

.monitor-card.is-fullscreen .card-primary,
.monitor-card:fullscreen .card-primary {
  min-height: 0;
  flex: 1 1 auto;
  grid-template-columns: minmax(0, 1fr) minmax(260px, 340px);
}

.monitor-card.is-fullscreen .media-stage,
.monitor-card:fullscreen .media-stage {
  height: 100%;
  aspect-ratio: auto;
}

.monitor-card.is-fullscreen .runtime-panel,
.monitor-card:fullscreen .runtime-panel {
  overflow-y: auto;
  padding: 18px;
}

.monitor-card.is-fullscreen .expanded-area,
.monitor-card:fullscreen .expanded-area {
  max-height: 38vh;
  flex: 0 0 auto;
  overflow: auto;
}

@media (max-width: 860px) {
  .card-header {
    grid-template-columns: auto auto minmax(0, 1fr);
  }

  .header-actions {
    grid-column: 1 / -1;
    justify-content: flex-end;
    border-top: 1px solid var(--team-separator, rgba(255, 102, 163, 0.13));
    padding-top: 4px;
  }

  .card-primary { grid-template-columns: 1fr; }

  .runtime-panel {
    border-top: 1px solid var(--team-line, rgba(255, 102, 163, 0.2));
    border-left: 0;
  }

  .monitor-card.is-focused .runtime-panel {
    border-top: 1px solid var(--team-line, rgba(255, 102, 163, 0.2));
    border-left: 0;
  }

  .monitor-card.is-fullscreen .card-primary,
  .monitor-card:fullscreen .card-primary {
    display: flex;
    flex-direction: column;
    overflow: auto;
  }

  .monitor-card.is-fullscreen .media-stage,
  .monitor-card:fullscreen .media-stage {
    height: auto;
    aspect-ratio: 16 / 9;
    flex: 0 0 auto;
  }
}

@media (max-width: 520px) {
  .node-title-row { flex-wrap: wrap; }
  .node-name { flex: 1 1 calc(100% - 10px); }
  .header-actions { justify-content: space-between; }
  .runtime-grid { grid-template-columns: 1fr; }
  .runtime-item.is-wide { grid-column: auto; }
  .chunk-progress { gap: 1px; }
}

@media (prefers-reduced-motion: reduce) {
  .monitor-card { transition: none; }
  .monitor-card:hover { transform: none; }
}
</style>

<style>
/* 深色玻璃节点卡片使用玻璃表面，全屏时使用深色背景。 */
html[data-theme="dark"] .monitor-card.monitor-card {
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  --brand: var(--abgi-accent, #3b82f6);
  --brand-soft: var(--abgi-accent-text, #60a5fa);
  --brand-dark: var(--abgi-accent-text, #60a5fa);
  --panel-border: var(--abgi-border, rgba(148, 163, 184, 0.16));
  --muted: var(--abgi-text-secondary, #94a3b8);
  background: var(--abgi-surface, rgba(15, 23, 36, 0.88));
  backdrop-filter: blur(20px) saturate(180%);
  border-color: var(--abgi-border, rgba(148, 163, 184, 0.16));
  color: var(--abgi-text, #f1f5f9);
  box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30));
}
html[data-theme="dark"] .monitor-card.monitor-card:is(.is-fullscreen, :fullscreen) { background: var(--abgi-bg-gradient, #090f1b); }
html[data-theme="dark"] .monitor-card.monitor-card:hover { border-color: var(--abgi-accent-text, #60a5fa); box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30)); }
html[data-theme="dark"] .monitor-card.monitor-card:is(.is-selected, .is-focused) { border-color: var(--abgi-accent, #3b82f6); box-shadow: 0 0 0 2px var(--abgi-accent-soft, rgba(37, 99, 235, 0.14)), var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30)); }
html[data-theme="dark"] .monitor-card.monitor-card:focus-visible { box-shadow: 0 0 0 2px var(--abgi-accent-text, #60a5fa); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.card-header, .runtime-panel, .runtime-item, .runtime-log, .runtime-log__heading, .card-actions, .expanded-area) { background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); border-color: var(--abgi-separator, rgba(148, 163, 184, 0.16)); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.card-header, .runtime-log__heading) { background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.node-name, .runtime-heading strong, .runtime-item strong, .progress-head strong, .runtime-log__text) { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.icon-button, .runtime-kicker, .sample-time, .runtime-item span, .progress-head, .runtime-log__file, .runtime-log__state, .runtime-log__empty) { color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .monitor-card.monitor-card .icon-button:is(:hover, :focus-visible) { color: var(--abgi-accent-text, #60a5fa); background: var(--abgi-surface-hover, rgba(37, 99, 235, 0.14)); }
html[data-theme="dark"] .monitor-card.monitor-card .header-actions { border-color: var(--abgi-separator, rgba(148, 163, 184, 0.16)); }

/* 状态徽标保留语义色，提高深色背景上的文字对比度。 */
html[data-theme="dark"] .monitor-card.monitor-card :is(.status-label, .result-badge, .runtime-state, .runtime-error) { background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)); color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.status-label.is-online, .result-badge.is-success, .runtime-state.is-running, .runtime-log__state.is-live) { color: var(--abgi-success, #4ade80); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.status-label.is-offline, .result-badge.is-failed, .runtime-state.is-error, .runtime-error, .runtime-log__state.is-error, .runtime-log__empty.is-error) { color: var(--abgi-danger, #f87171); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.status-label.is-auth_failed, .result-badge.is-unknown, .runtime-log__state.is-connecting, .runtime-log__state.is-reconnecting) { color: var(--abgi-warning, #fbbf24); }
html[data-theme="dark"] .monitor-card.monitor-card .result-badge.is-busy { color: #bf5af2; }
html[data-theme="dark"] .monitor-card.monitor-card :is(.runtime-state.is-idle, .runtime-state.is-pending, .runtime-state.is-disabled, .status-label.is-disabled) { color: var(--abgi-text-secondary, #94a3b8); background: var(--abgi-surface-2, rgba(15, 23, 42, 0.72)); border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)); }

/* 媒体底色与悬浮控制分层显示，选中控件和进度块使用蓝色高亮。 */
html[data-theme="dark"] .monitor-card.monitor-card .media-stage { background: var(--abgi-field, rgba(15, 23, 42, 0.76)); }
html[data-theme="dark"] .monitor-card.monitor-card .media-placeholder { color: var(--abgi-text-secondary, #94a3b8); }
html[data-theme="dark"] .monitor-card.monitor-card :is(.media-overlay, .media-status, .media-mode-control .ant-segmented) { background: var(--abgi-surface-solid, #0f1724); color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .monitor-card.monitor-card .media-overlay.is-error { color: var(--abgi-danger, #f87171); }
html[data-theme="dark"] .monitor-card.monitor-card .media-mode-control :is(.ant-segmented-item, .ant-segmented-item-selected) { color: var(--abgi-text, #f1f5f9); }
html[data-theme="dark"] .monitor-card.monitor-card .media-mode-control :is(.ant-segmented-item-selected, .ant-segmented-thumb) { background: var(--abgi-accent-soft, rgba(37, 99, 235, 0.14)); color: var(--abgi-accent-text, #60a5fa); box-shadow: var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30)); }
html[data-theme="dark"] .monitor-card.monitor-card .stale-banner { background: var(--abgi-surface-solid, #0f1724); border-color: var(--abgi-border, rgba(148, 163, 184, 0.16)); color: var(--abgi-warning, #fbbf24); }
html[data-theme="dark"] .monitor-card.monitor-card .progress-chunk { background: var(--abgi-separator, rgba(148, 163, 184, 0.16)); }
html[data-theme="dark"] .monitor-card.monitor-card .progress-chunk.is-active { background: var(--abgi-accent, #3b82f6); box-shadow: none; }
html[data-theme="dark"] .monitor-card.monitor-card .runtime-log__viewport { scrollbar-color: var(--abgi-field-border, rgba(148, 163, 184, 0.22)) transparent; }
html[data-theme="dark"] .monitor-card.monitor-card .runtime-log__viewport::-webkit-scrollbar-thumb { background: var(--abgi-field-border, rgba(148, 163, 184, 0.22)); }
</style>
