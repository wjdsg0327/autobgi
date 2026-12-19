<template>
  <!-- 在控件重置草稿前捕获原始输入，兼容手机键盘只收起或失焦、不发送标准回车的情况。 -->
  <div
    class="task-schedule-picker"
    @input.capture="rememberInput"
    @blur.capture="commitInput"
    @keydown.capture="handleKeydown"
    @compositionstart.capture="composing = true"
    @compositionend.capture="finishComposition"
  >
    <DatePicker
      v-bind="$attrs"
      :picker="picker"
      :value="value"
      :format="format"
      :value-format="valueFormat"
      :show-time="showTime"
      @change="handleChange"
      @select="discardInput"
      @open-change="handleOpenChange"
    >
      <!-- 日期选择器的 time 模式支持多种输入格式，同时保留独立时间控件的时钟图标。 -->
      <template #suffixIcon>
        <ClockCircleOutlined v-if="picker === 'time'" />
        <CalendarOutlined v-else />
      </template>
    </DatePicker>
  </div>
</template>

<script setup>
import { watch } from 'vue'
import { DatePicker } from 'ant-design-vue'
import { CalendarOutlined, ClockCircleOutlined } from '@ant-design/icons-vue'
import dayjs from 'dayjs'
import customParseFormat from 'dayjs/plugin/customParseFormat'

// 严格解析已有的候选格式，不把超范围时间或不存在的日期自动进位成另一个时间。
dayjs.extend(customParseFormat)
defineOptions({ inheritAttrs: false })
const props = defineProps({
  value: String,
  picker: { type: String, default: 'date' },
  format: { type: [String, Array], required: true },
  valueFormat: { type: String, required: true },
  showTime: { type: [Boolean, Object], default: undefined }
})
const emit = defineEmits(['update:value', 'change', 'openChange'])

// 草稿不驱动控件重绘，避免逐字输入时自动补零造成光标跳动或覆盖未完成的输入。
let pendingText
let composing = false
const rememberInput = event => {
  if (event.target?.tagName === 'INPUT') pendingText = event.target.value
}

// 清空或面板选择已由控件处理，不允许之前手输的草稿覆盖新的选择。
const discardInput = () => { pendingText = undefined }
// 切换编辑对象或重置表单时丢弃上一条草稿，避免新任务被旧输入覆盖。
watch(() => props.value, discardInput)
const handleChange = (value, text) => {
  discardInput()
  emit('update:value', value)
  emit('change', value, text)
}

// 失焦和关闭面板都会经过此入口；读取提前缓存的文本，避免点击外部时控件先恢复旧值。
const commitInput = () => {
  if (pendingText === undefined) return
  const text = pendingText.trim()
  discardInput()
  let value = ''
  if (text) {
    const formats = Array.isArray(props.format) ? props.format : [props.format]
    const parsed = formats.map(format => dayjs(text, format, true)).find(date => date.isValid())
    if (!parsed) return
    value = parsed.format(props.valueFormat)
  }
  // 仅提交合法或主动清空的输入，已有表单校验继续负责必填和一次性任务的未来时间限制。
  if (value !== (props.value || '')) {
    emit('update:value', value)
    emit('change', value, value)
  }
}

// 关闭面板可能早于 blur 发生，因此两条路径都提交同一份草稿，提交后立即清空防止重复。
const handleOpenChange = open => {
  if (!open) commitInput()
  emit('openChange', open)
}

// 使用现代键名兼容手机键盘；输入法确认不提前提交，Esc 则保留原控件的取消语义。
const handleKeydown = event => {
  if (event.key === 'Escape') discardInput()
  if (event.key === 'Enter' && !event.isComposing && !composing) commitInput()
}
const finishComposition = event => {
  composing = false
  rememberInput(event)
}
</script>

<style scoped>
/* 包装层保持原控件的宽度，适配固定间隔、日历任务和手机端的表单布局。 */
.task-schedule-picker,
.task-schedule-picker :deep(.ant-picker) {
  width: 100%;
  min-width: 0;
}
</style>

<style>
/* 深色玻璃日期输入使用深色底与蓝色边框，保留日期选择和键盘提交行为。 */
html[data-theme="dark"] .task-schedule-picker .ant-picker {
  background: var(--abgi-field, rgba(15, 23, 42, 0.72)) !important;
  border-color: var(--abgi-field-border, rgba(255, 255, 255, 0.16)) !important;
  color: var(--abgi-text, #f1f5f9) !important;
  color-scheme: dark;
}
html[data-theme="dark"] .task-schedule-picker .ant-picker-input > input {
  background: transparent !important;
  color: var(--abgi-text, #f1f5f9) !important;
}
html[data-theme="dark"] .task-schedule-picker :is(.ant-picker-suffix, .ant-picker-clear),
html[data-theme="dark"] .task-schedule-picker .ant-picker-input > input::placeholder {
  color: var(--abgi-text-muted, #64748b) !important;
}
html[data-theme="dark"] .task-schedule-picker .ant-picker-clear {
  background: var(--abgi-field, rgba(15, 23, 42, 0.72));
}
html[data-theme="dark"] .task-schedule-picker :is(.ant-picker:hover, .ant-picker-focused) {
  border-color: var(--abgi-accent, #3b82f6) !important;
  box-shadow: 0 0 0 2px var(--abgi-accent-soft, rgba(10, 132, 255, 0.2));
}
html[data-theme="dark"] .task-schedule-picker .ant-picker-disabled {
  background: var(--abgi-surface-2, rgba(15, 23, 42, 0.76)) !important;
}
</style>
