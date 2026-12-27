<template>
  <!-- 原生按钮自动支持 Space/Enter，避免键盘监听与合成 click 导致重复切换。 -->
  <button type="button" class="mg-switch" role="switch" :aria-checked="modelValue" :aria-label="ariaLabel || label" :disabled="disabled" @click="toggle"><span class="mg-switch-knob" aria-hidden="true"></span></button>
</template>

<script setup>
// 可访问名称由 label/ariaLabel 提供，也允许通过原生 aria-labelledby 关联外部文案。
const props = defineProps({ modelValue: Boolean, disabled: Boolean, label: { type: String, default: '开关' }, ariaLabel: { type: String, default: '' } })
const emit = defineEmits(['update:modelValue', 'change'])
function toggle() { if (!props.disabled) { emit('update:modelValue', !props.modelValue); emit('change', !props.modelValue) } }
</script>
