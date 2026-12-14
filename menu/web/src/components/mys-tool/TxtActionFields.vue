<template>
  <!-- 参数始终显示在动作列表里，所有变化直接同步正文，错误也能在原位置修正。 -->
  <div class="txt-action-fields" @pointerdown.stop="emit('select')" @click.stop="emit('select')" @dragstart.stop.prevent>
    <div class="txt-action-heading">
      <a-select size="small" :value="definition.method" :options="methodOptions" :aria-label="`${label}动作类型`" @change="changeMethod" />
      <a-tooltip :title="definition.description"><span class="txt-action-help" tabindex="0" :aria-label="definition.description">说明</span></a-tooltip>
    </div>
    <code>{{ action.text }}</code>

    <!-- 常用动作使用语义明确的控件，无参数动作不展示空表单。 -->
    <div v-if="definition.kind === 'skill'" class="txt-action-parameters">
      <a-checkbox-group :value="action.args" :options="skillOptions" :aria-label="`${label}战技选项`" @change="values => update(values.filter(value => skillOptions.some(option => option.value === value)))" />
    </div>
    <div v-else-if="['seconds', 'positiveSeconds'].includes(definition.kind)" class="txt-action-parameters">
      <span>时长（秒）</span>
      <a-input-number size="small" string-mode :value="action.args[0] ?? null" :min="0" :max="2147483.647" :step="0.1" :placeholder="definition.min ? '必填' : '默认时长'" :status="error ? 'error' : undefined" :aria-label="`${label}时长（秒）`" @change="value => update(value == null || value === '' ? (definition.min ? [''] : []) : [String(value)])" />
    </div>
    <div v-else-if="definition.kind === 'walk'" class="txt-action-parameters">
      <a-select size="small" :value="action.args[0]" :options="directionOptions" :aria-label="`${label}行走方向`" @change="value => updateArgument(0, value)" />
      <span>秒</span><a-input-number size="small" string-mode :value="action.args[1] ?? null" :min="0" :max="2147483.647" :step="0.1" placeholder="必填" :status="error ? 'error' : undefined" :aria-label="`${label}行走时长（秒）`" @change="value => updateArgument(1, value)" />
    </div>
    <div v-else-if="definition.kind === 'mouse'" class="txt-action-parameters">
      <span>鼠标键</span><a-select size="small" :value="action.args[0] || undefined" :options="mouseOptions" allow-clear placeholder="默认左键" :aria-label="`${label}鼠标键`" @change="value => update(value ? [value] : [])" />
    </div>
    <div v-else-if="definition.kind === 'integers'" class="txt-action-parameters">
      <label v-for="(_, index) in definition.max" :key="index"><span>{{ definition.max === 2 ? (index ? 'Y' : 'X') : '格数' }}</span><a-input-number size="small" string-mode :value="action.args[index] ?? null" :min="-2147483648" :max="2147483647" :precision="0" :step="1" placeholder="必填" :status="error ? 'error' : undefined" :aria-label="`${label}${definition.max === 2 ? (index ? 'Y' : 'X') : '滚动格数'}`" @change="value => updateArgument(index, value)" /></label>
    </div>
    <div v-else-if="definition.kind === 'key'" class="txt-action-parameters">
      <span>按键</span><a-select size="small" :value="action.args[0] || undefined" :options="keyOptions" show-search allow-clear placeholder="选择按键" :status="error ? 'error' : undefined" :aria-label="`${label}键盘按键`" @change="value => update([value || ''])" />
    </div>
    <span v-else class="txt-action-no-parameters">无需参数</span>
    <p v-if="error" class="txt-action-error" role="status">{{ error }}</p>
  </div>
</template>

<script setup>
// 此组件不另存参数草稿，直接展示解析出的当前动作，撤销和文本修改会自然回显。
import { computed } from 'vue'
import { argumentError, commandInfo } from './txtStrategyModel.mjs'
const props = defineProps({ action: { type: Object, required: true }, catalog: { type: Object, required: true }, label: { type: String, required: true } })
const emit = defineEmits(['change', 'select'])
const definition = computed(() => props.action.definition)
const error = computed(() => argumentError(props.action, props.catalog.keys))
const methodOptions = computed(() => props.catalog.actions.map(item => ({ value: item.method, label: item.label })))
const keyOptions = computed(() => [...new Set([...(props.catalog.keys || []), props.action.args[0]].filter(Boolean))].map(value => ({ value, label: value })))
const skillOptions = [{ label: '长按 E', value: 'hold' }, { label: '等待冷却', value: 'wait' }, { label: '未就绪跳过', value: 'fast' }]
const directionOptions = [{ value: 'w', label: '向前 W' }, { value: 'a', label: '向左 A' }, { value: 's', label: '向后 S' }, { value: 'd', label: '向右 D' }]
const mouseOptions = [{ value: 'left', label: '左键' }, { value: 'right', label: '右键' }, { value: 'middle', label: '中键' }]

// 参数修改保留原指令别名；必填值清空后仍写入占位参数，便于诊断并阻止误保存。
function update(args) { emit('change', { method: props.action.method, args }) }
function updateArgument(index, value) {
  const args = Array.from({ length: definition.value.max }, (_, at) => props.action.args[at] ?? '')
  args[index] = value == null ? '' : String(value)
  update(args)
}
function changeMethod(method) {
  if (method === definition.value.method) return
  const action = props.catalog.actions.find(item => item.method === method)
  const info = commandInfo(action.example, props.catalog.actions)
  emit('change', { method: info.method, args: info.args })
}
</script>

<style scoped>
/* 控件在窄列及手机上自动换行，行内错误不遮挡后续动作。 */
.txt-action-fields { min-width: 0; display: grid; gap: 6px; flex: 1; }
.txt-action-heading, .txt-action-parameters, .txt-action-parameters label { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.txt-action-heading > .ant-select { flex: 1; min-width: 130px; max-width: 210px; }
.txt-action-help, .txt-action-no-parameters { color: #9a8aa5; font-size: 11px; }
.txt-action-help { cursor: help; }
.txt-action-fields code { font-size: 11px; color: #9a7f9e; overflow-wrap: anywhere; }
.txt-action-parameters { font-size: 11px; color: #8c7897; }
.txt-action-parameters .ant-input-number { width: 112px; max-width: 100%; }
.txt-action-parameters .ant-select { min-width: 108px; max-width: 100%; }
.txt-action-parameters :deep(.ant-checkbox-group) { display: flex; flex-wrap: wrap; gap: 4px 8px; }
.txt-action-parameters :deep(.ant-checkbox-wrapper) { margin: 0; font-size: 11px; }
.txt-action-error { margin: 0; font-size: 11px; line-height: 1.5; color: #c35f69; }
</style>

<style>

/* 望月暗黑主题：动作说明采用蓝灰文字，保留错误提示的语义颜色。 */
html[data-theme="dark"] .txt-action-fields {
  color: var(--abgi-text, #e3e9f6);
}
html[data-theme="dark"] .txt-action-fields .txt-action-help,
html[data-theme="dark"] .txt-action-fields .txt-action-no-parameters,
html[data-theme="dark"] .txt-action-fields .txt-action-parameters {
  color: var(--abgi-text-secondary, #93a2c3) !important;
}
html[data-theme="dark"] .txt-action-fields code {
  color: var(--abgi-text, #e3e9f6) !important;
}
html[data-theme="dark"] .txt-action-fields .txt-action-error {
  color: #ff7875 !important;
}
/* 动作参数字段沿用统一的暗色输入层次。 */
html[data-theme="dark"] .txt-action-fields :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector) {
  background: var(--abgi-field, rgba(15, 22, 40, 0.75)) !important;
  border-color: var(--abgi-field-border, #3a4f7e) !important;
  color: var(--abgi-text, #e3e9f6) !important;
}
</style>
