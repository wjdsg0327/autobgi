<template>
  <Teleport :to="portalTarget()" :disabled="!mounted">
    <Transition name="mg-menu">
      <div v-if="modelValue" ref="menu" class="mg-context-menu" role="menu" :aria-label="ariaLabel" tabindex="-1" :style="{ left: `${position.x}px`, top: `${position.y}px` }" @keydown="onKeydown">
        <template v-for="(item,index) in items" :key="item.id ?? index">
          <div v-if="item.separator || item.type === 'separator'" class="mg-menu-separator" role="separator"></div>
          <button v-else type="button" role="menuitem" class="mg-menu-item" :class="{ danger: item.danger }" :disabled="item.disabled" @click="choose(item)"><component v-if="item.icon" :is="item.icon" aria-hidden="true" /><span>{{ item.label }}</span></button>
        </template>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { inject, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

// 坐标使用视口 clientX/clientY，测量菜单后约束四边，兼容触屏与窗口缩放。
const props = defineProps({ modelValue: Boolean, x: { type: Number, default: 0 }, y: { type: Number, default: 0 }, items: { type: Array, default: () => [] }, ariaLabel: { type: String, default: '操作菜单' } })
const emit = defineEmits(['update:modelValue', 'select', 'close'])
const portalTarget = inject('mgPortalTarget', () => document.querySelector('#mg-portal-root') ?? document.body)
const mounted = ref(false)
const menu = ref(null)
const position = ref({ x: 8, y: 8 })
let previousFocus
function close(restoreFocus = false) {
  emit('update:modelValue', false); emit('close')
  if (restoreFocus && previousFocus?.isConnected) previousFocus.focus()
}
function choose(item) { if (!item.disabled) { emit('select', item); close(true); item.onSelect?.(item) } }
function fit() {
  if (!menu.value) return
  const bounds = menu.value.getBoundingClientRect()
  position.value = { x: Math.max(8, Math.min(props.x, window.innerWidth - bounds.width - 8)), y: Math.max(8, Math.min(props.y, window.innerHeight - bounds.height - 8)) }
}
function outside(event) { if (props.modelValue && !menu.value?.contains(event.target)) close() }
function escape(event) { if (props.modelValue && event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close(true) } }

// 上下方向键循环访问可用菜单项，Home/End 可直接定位首尾。
function onKeydown(event) {
  if (event.key === 'Tab') { close(); return }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const nodes = [...menu.value.querySelectorAll('button:not(:disabled)')]
  const index = nodes.indexOf(document.activeElement)
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? nodes.length - 1 : (index + (event.key === 'ArrowDown' ? 1 : -1) + nodes.length) % nodes.length
  nodes[next]?.focus()
}
watch([() => props.modelValue, () => props.x, () => props.y, () => props.items], async ([open], [wasOpen]) => {
  if (!open || !mounted.value) return
  if (!wasOpen) previousFocus = document.activeElement
  await nextTick(); fit()
  if (!wasOpen) (menu.value?.querySelector('button:not(:disabled)') ?? menu.value)?.focus()
})
onMounted(async () => {
  mounted.value = true
  document.addEventListener('pointerdown', outside, true)
  document.addEventListener('keydown', escape)
  window.addEventListener('resize', fit)
  if (props.modelValue) { previousFocus = document.activeElement; await nextTick(); fit(); (menu.value?.querySelector('button:not(:disabled)') ?? menu.value)?.focus() }
})
onBeforeUnmount(() => { document.removeEventListener('pointerdown', outside, true); document.removeEventListener('keydown', escape); window.removeEventListener('resize', fit) })
</script>
