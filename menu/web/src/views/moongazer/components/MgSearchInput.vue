<template>
  <div class="mg-search-input" :aria-disabled="disabled || undefined">
    <Search aria-hidden="true" />
    <input ref="input" v-bind="$attrs" type="search" :value="modelValue" :placeholder="placeholder" :aria-label="ariaLabel || placeholder" :disabled="disabled" @input="$emit('update:modelValue',$event.target.value)" @keydown.esc.stop.prevent="clear">
    <button v-if="modelValue" type="button" class="mg-btn mg-btn-xs mg-icon-btn ghost" :disabled="disabled" aria-label="清空搜索" @click="clear"><X aria-hidden="true" /></button>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { Search, X } from '@lucide/vue'

// 外部表单属性透传给输入框，清空后继续保持键盘输入焦点。
defineOptions({ inheritAttrs: false })
const props = defineProps({ modelValue: { type: String, default: '' }, placeholder: { type: String, default: '搜索' }, ariaLabel: { type: String, default: '' }, disabled: Boolean })
const emit = defineEmits(['update:modelValue', 'clear'])
const input = ref(null)
function clear() { if (!props.disabled) { emit('update:modelValue', ''); emit('clear'); input.value?.focus() } }
defineExpose({ focus: () => input.value?.focus() })
</script>
