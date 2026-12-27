<template>
  <div class="mg-segmented" role="radiogroup" :aria-label="ariaLabel" @keydown="onKeydown">
    <button v-for="(option,index) in normalized" :key="option.value" type="button" role="radio" :aria-checked="modelValue === option.value" :disabled="disabled || option.disabled" :tabindex="index === focusIndex ? 0 : -1" @click="choose(option)"><component v-if="option.icon" :is="option.icon" aria-hidden="true" />{{ option.label }}</button>
  </div>
</template>

<script setup>
import { computed } from 'vue'

// 对象或字符串选项均可使用；原生按钮提供点击、Space 与 Enter 行为。
const props = defineProps({ modelValue: { type: [String, Number, Boolean], default: '' }, options: { type: Array, default: () => [] }, disabled: Boolean, ariaLabel: { type: String, default: '切换视图' } })
const emit = defineEmits(['update:modelValue', 'change'])
const normalized = computed(() => props.options.map(option => typeof option === 'object' ? option : { value: option, label: String(option) }))
const focusIndex = computed(() => {
  const selected = normalized.value.findIndex(option => option.value === props.modelValue && !option.disabled)
  return selected >= 0 ? selected : normalized.value.findIndex(option => !option.disabled)
})
function choose(option) { if (!props.disabled && !option.disabled) { emit('update:modelValue', option.value); emit('change', option.value) } }
function onKeydown(event) {
  if (props.disabled || !['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const buttons = [...event.currentTarget.querySelectorAll('button:not(:disabled)')]
  const index = buttons.indexOf(document.activeElement)
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1 : (index + (['ArrowLeft', 'ArrowUp'].includes(event.key) ? -1 : 1) + buttons.length) % buttons.length
  buttons[next]?.focus(); buttons[next]?.click()
}
</script>
