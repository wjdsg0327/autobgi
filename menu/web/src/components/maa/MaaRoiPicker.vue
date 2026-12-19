<template>
  <a-modal
    :open="open"
    width="min(980px, calc(100vw - 28px))"
    :title="title"
    :confirm-loading="saving"
    :ok-button-props="{ disabled: !canApply }"
    ok-text="写入当前步骤"
    cancel-text="取消"
    @ok="applySelection"
    @cancel="close"
  >
    <div class="picker-toolbar">
      <a-segmented v-model:value="pickerMode" :options="modeOptions" />
      <span>{{ instruction }}</span>
      <a-button :loading="loading" @click="loadScreenshot"><ReloadOutlined /> 重新截图</a-button>
    </div>

    <a-alert v-if="error" type="error" show-icon :message="error" />
    <div v-if="loading" class="picker-loading"><a-spin tip="正在获取当前目标截图" /></div>
    <div v-else-if="!dataUrl" class="picker-empty">
      <a-empty :description="emptyDescription" />
      <div class="picker-empty-actions">
        <a-button type="primary" :disabled="runtime?.initialized" @click="emit('connect-target')"><DesktopOutlined /> 连接窗口</a-button>
        <a-button @click="loadScreenshot"><ReloadOutlined /> 重新截图</a-button>
      </div>
    </div>
    <div v-else-if="dataUrl"
      ref="stageRef"
      class="capture-stage"
      @pointerdown="startPointer"
      @pointermove="movePointer"
      @pointerup="finishPointer"
      @pointercancel="finishPointer"
    >
      <div class="capture-content">
        <img ref="imageRef" :src="dataUrl" alt="当前 Maa 目标截图" draggable="false" />
        <div v-if="selectionStyle" class="roi-selection" :style="selectionStyle">
          <span>{{ roiText }}</span>
        </div>
        <div v-if="pointStyle" class="point-selection" :style="pointStyle"><AimOutlined /></div>
      </div>
    </div>

    <div class="picker-footer">
      <span>{{ resultText }}</span>
      <a-input
        v-if="pickerMode === 'image'"
        v-model:value="imageName"
        class="image-name"
        placeholder="图片资源名称，例如 login-button.png"
      />
      <a-button @click="resetSelection">清除选择</a-button>
    </div>
  </a-modal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { AimOutlined, DesktopOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { apiMethods } from '@/utils/api'

const props = defineProps({
  open: { type: Boolean, default: false },
  mode: { type: String, default: 'roi' },
  initialValue: { type: Array, default: () => [] },
  // 简易模式传入获取窗口参数，截图服务会用临时 Controller 准备该目标。
  target: { type: Object, default: null },
  runtime: { type: Object, default: null }})

const emit = defineEmits(['update:open', 'apply', 'resource-saved', 'connect-target'])
const imageRef = ref(null)
const stageRef = ref(null)
const pickerMode = ref('roi')
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const dataUrl = ref('')
const imageName = ref('maa-capture.png')
const imageSize = reactive({ width: 0, height: 0 })
const pointer = reactive({ dragging: false, startX: 0, startY: 0, endX: 0, endY: 0, pointX: 0, pointY: 0, hasRect: false, hasPoint: false })

const modeOptions = [
  { label: '框选 ROI', value: 'roi' },
  { label: '点选坐标', value: 'point' },
  { label: '裁剪图片', value: 'image' }
]

const title = computed(() => ({ roi: '框选窗口识别范围', point: '点选窗口坐标', image: '裁剪并保存图片资源' })[pickerMode.value])
const instruction = computed(() => pickerMode.value === 'point' ? '在截图上点击目标位置' : '在截图上按住并拖动鼠标')
const emptyDescription = computed(() => props.runtime?.initialized ? '目标已连接，但暂时没有可用截图' : '请先连接目标，再获取截图')

const rect = computed(() => {
  if (!pointer.hasRect) return null
  const x = Math.round(Math.min(pointer.startX, pointer.endX))
  const y = Math.round(Math.min(pointer.startY, pointer.endY))
  const width = Math.round(Math.abs(pointer.endX - pointer.startX))
  const height = Math.round(Math.abs(pointer.endY - pointer.startY))
  return width > 1 && height > 1 ? [x, y, width, height] : null
})

const point = computed(() => pointer.hasPoint ? [Math.round(pointer.pointX), Math.round(pointer.pointY)] : null)
const selectionStyle = computed(() => {
  if (!rect.value || !imageSize.width || !imageSize.height) return null
  return {
    left: `${rect.value[0] / imageSize.width * 100}%`,
    top: `${rect.value[1] / imageSize.height * 100}%`,
    width: `${rect.value[2] / imageSize.width * 100}%`,
    height: `${rect.value[3] / imageSize.height * 100}%`
  }
})
const pointStyle = computed(() => {
  if (!point.value || !imageSize.width || !imageSize.height) return null
  return { left: `${point.value[0] / imageSize.width * 100}%`, top: `${point.value[1] / imageSize.height * 100}%` }
})
const roiText = computed(() => rect.value ? rect.value.join(', ') : '')
const resultText = computed(() => pickerMode.value === 'point'
  ? (point.value ? `点击坐标：${point.value.join(', ')}` : '尚未选择坐标')
  : (rect.value ? `区域：${rect.value.join(', ')}` : '尚未框选区域'))
const canApply = computed(() => pickerMode.value === 'point' ? Boolean(point.value) : Boolean(rect.value) && (pickerMode.value !== 'image' || Boolean(imageName.value.trim())))

const resetSelection = () => Object.assign(pointer, { dragging: false, startX: 0, startY: 0, endX: 0, endY: 0, pointX: 0, pointY: 0, hasRect: false, hasPoint: false })

const restoreInitialValue = () => {
  resetSelection()
  const value = props.initialValue.map(Number)
  if (pickerMode.value === 'point' && value.length >= 2 && value.every(Number.isFinite)) {
    pointer.hasPoint = true
    ;[pointer.pointX, pointer.pointY] = value
  } else if (value.length === 4 && value.every(Number.isFinite)) {
    pointer.hasRect = true
    pointer.startX = value[0]
    pointer.startY = value[1]
    pointer.endX = value[0] + value[2]
    pointer.endY = value[1] + value[3]
  }
}

const loadScreenshot = async () => {
  loading.value = true
  error.value = ''
  try {
    const response = props.target ? await apiMethods.maaPreviewTarget(props.target) : await apiMethods.maaScreenshot()
    const data = response?.data?.data || response?.data || {}
    dataUrl.value = data.dataUrl || data.image || ''
    imageSize.width = Number(data.width) || 0
    imageSize.height = Number(data.height) || 0
    if (!dataUrl.value) throw new Error('截图为空，请确认目标窗口当前可用')
    restoreInitialValue()
  } catch (cause) {
    dataUrl.value = ''
    const messageText = cause?.message || cause?.error || '获取截图失败，请先连接目标窗口或 ADB 设备'
    error.value = /托盘|可恢复窗口|窗口不可用/i.test(messageText)
      ? `${messageText}；打开后点击“重新截图”即可继续。`
      : messageText
  } finally {
    loading.value = false
  }
}

const imagePoint = (event) => {
  const image = imageRef.value
  if (!image) return { x: 0, y: 0 }
  const bounds = image.getBoundingClientRect()
  const maxX = pickerMode.value === 'point' ? Math.max(0, imageSize.width - 1) : imageSize.width
  const maxY = pickerMode.value === 'point' ? Math.max(0, imageSize.height - 1) : imageSize.height
  return {
    x: Math.max(0, Math.min(maxX, (event.clientX - bounds.left) / bounds.width * imageSize.width)),
    y: Math.max(0, Math.min(maxY, (event.clientY - bounds.top) / bounds.height * imageSize.height))
  }
}

const startPointer = (event) => {
  const current = imagePoint(event)
  if (pickerMode.value === 'point') {
    pointer.hasPoint = true
    pointer.pointX = current.x
    pointer.pointY = current.y
    return
  }
  pointer.dragging = true
  pointer.hasRect = true
  pointer.startX = current.x
  pointer.startY = current.y
  pointer.endX = current.x
  pointer.endY = current.y
  event.currentTarget?.setPointerCapture?.(event.pointerId)
}

const movePointer = (event) => {
  if (!pointer.dragging) return
  const current = imagePoint(event)
  pointer.endX = current.x
  pointer.endY = current.y
}

const finishPointer = (event) => {
  if (!pointer.dragging) return
  movePointer(event)
  pointer.dragging = false
  event.currentTarget?.releasePointerCapture?.(event.pointerId)
}

const cropImage = async (cropRect) => {
  const source = new Image()
  source.src = dataUrl.value
  await new Promise((resolve, reject) => { source.onload = resolve; source.onerror = reject })
  const canvas = document.createElement('canvas')
  canvas.width = cropRect[2]
  canvas.height = cropRect[3]
  canvas.getContext('2d').drawImage(source, cropRect[0], cropRect[1], cropRect[2], cropRect[3], 0, 0, cropRect[2], cropRect[3])
  return canvas.toDataURL('image/png')
}

const applySelection = async () => {
  if (!canApply.value) return
  saving.value = true
  try {
    if (pickerMode.value === 'image') {
      const imageData = await cropImage(rect.value)
      const response = await apiMethods.maaUploadImage({ name: imageName.value.trim(), dataUrl: imageData })
      const name = response?.data?.name || imageName.value.trim()
      emit('resource-saved', name)
      emit('apply', { mode: 'image', value: name, rect: rect.value })
      message.success('图片资源已保存并写入当前步骤')
    } else {
      emit('apply', { mode: pickerMode.value, value: pickerMode.value === 'point' ? point.value : rect.value })
    }
    close()
  } catch (cause) {
    message.error(cause?.message || cause?.error || '保存截图资源失败')
  } finally {
    saving.value = false
  }
}

const close = () => emit('update:open', false)

watch(() => props.open, (value) => {
  if (!value) return
  pickerMode.value = ['roi', 'point', 'image'].includes(props.mode) ? props.mode : 'roi'
  loadScreenshot()
})

watch(() => props.runtime?.initialized, (initialized, previous) => {
  if (props.open && initialized && !previous) loadScreenshot()
})

watch(pickerMode, restoreInitialValue)
</script>

<style scoped>
.picker-toolbar,
.picker-footer {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
}

.picker-toolbar { margin-bottom: 12px; }
.picker-toolbar > span { flex: 1; color: #64748b; font-size: 12px; }
.picker-loading { display: grid; min-height: 360px; place-items: center; }
.picker-empty { display: grid; min-height: 360px; place-items: center; gap: 10px; }
.picker-empty-actions { display: flex; justify-content: center; gap: 8px; }

.capture-stage {
  max-height: 62vh;
  overflow: auto;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  background: #0f172a;
  cursor: crosshair;
  touch-action: none;
  user-select: none;
}

.capture-content { position: relative; width: 100%; }
.capture-content img { display: block; width: 100%; height: auto; pointer-events: none; }

.roi-selection {
  position: absolute;
  border: 2px solid #2563eb;
  background: rgba(37, 99, 235, 0.14);
  box-shadow: 0 0 0 9999px rgba(15, 23, 42, 0.25);
  pointer-events: none;
}

.roi-selection span {
  position: absolute;
  top: 4px;
  left: 4px;
  padding: 2px 5px;
  border-radius: 3px;
  color: #fff;
  background: #1d4ed8;
  font-size: 10px;
  white-space: nowrap;
}

.point-selection {
  position: absolute;
  display: grid;
  width: 28px;
  height: 28px;
  place-items: center;
  transform: translate(-50%, -50%);
  border: 2px solid #fff;
  border-radius: 50%;
  color: #fff;
  background: #dc2626;
  box-shadow: 0 2px 8px rgba(15, 23, 42, 0.45);
  pointer-events: none;
}

.picker-footer { margin-top: 12px; }
.picker-footer > span { flex: 1; color: #475569; font-size: 12px; }
.image-name { width: min(330px, 45vw); }

@media (max-width: 640px) {
  .picker-toolbar,
  .picker-footer { align-items: stretch; flex-direction: column; }
  .image-name { width: 100%; }
}
</style>

<style>
html[data-theme="dark"] .capture-stage {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface-solid: #111c2c;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-accent: #3b82f6;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-danger: #fca5a5;
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] :is(.picker-toolbar > span, .picker-footer > span) { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .capture-stage { border-color: var(--abgi-border); background: var(--abgi-surface-solid); }
html[data-theme="dark"] .roi-selection { border-color: var(--abgi-accent); background: var(--abgi-accent-soft); box-shadow: 0 0 0 9999px rgba(9, 15, 27, 0.62); }
html[data-theme="dark"] .roi-selection span { color: var(--abgi-text); background: var(--abgi-surface-2); }
html[data-theme="dark"] .point-selection { color: var(--abgi-text); border-color: var(--abgi-text); background: var(--abgi-danger); }
</style>
