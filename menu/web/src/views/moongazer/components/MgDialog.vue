<template>
  <Teleport :to="portalTarget()" :disabled="!mounted">
    <Transition name="mg-overlay">
      <div v-if="modelValue" class="mg-dialog-backdrop" @click.self="closeOnBackdrop && close()">
        <section ref="panel" class="mg-dialog" role="dialog" aria-modal="true" :aria-label="title || ariaLabel" :style="{ '--mg-dialog-width': typeof width === 'number' ? `${width}px` : width }" tabindex="-1" @keydown="onKeydown">
          <header class="mg-dialog-header"><slot name="header"><h2>{{ title }}</h2></slot><button type="button" class="mg-btn mg-icon-btn mg-btn-xs ghost" aria-label="关闭对话框" @click="close"><X aria-hidden="true" /></button></header>
          <slot />
          <footer v-if="$slots.footer" class="mg-dialog-footer"><slot name="footer" :close="close" /></footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { inject, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { X } from '@lucide/vue'

// 使用局部浮层根与受控开关，父级可在关闭事件中保存编辑内容。
const props = defineProps({ modelValue: Boolean, title: { type: String, default: '' }, ariaLabel: { type: String, default: '对话框' }, width: { type: [String, Number], default: 520 }, closeOnBackdrop: { type: Boolean, default: true }, closeOnEsc: { type: Boolean, default: true } })
const emit = defineEmits(['update:modelValue', 'close'])
const portalTarget = inject('mgPortalTarget', () => document.querySelector('#mg-portal-root') ?? document.body)
const panel = ref(null)
const mounted = ref(false)
let previousFocus
let releaseModal = () => {}
const focusable = () => [...(panel.value?.querySelectorAll('button:not(:disabled),a[href],input:not(:disabled),select:not(:disabled),textarea:not(:disabled),[tabindex]:not([tabindex="-1"])') ?? [])].filter(node => node.getClientRects().length && !node.closest('[inert]'))
function close() { emit('update:modelValue', false); emit('close') }

// 模态开启时锁定内容区，焦点始终留在最上层对话框内并在关闭后归还。
async function syncModal(open) {
  releaseModal()
  releaseModal = () => {}
  if (!open || !mounted.value) return
  previousFocus = document.activeElement
  await nextTick()
  if (!props.modelValue || !panel.value) return
  const content = document.querySelector('.mg')
  const wasInert = content?.inert
  if (content) content.inert = true
  const keepFocus = event => {
    const dialogs = document.querySelectorAll('#mg-portal-root [role=dialog]')
    if (dialogs[dialogs.length - 1] === panel.value && !panel.value.contains(event.target)) (focusable()[0] ?? panel.value).focus()
  }
  document.addEventListener('focusin', keepFocus)
  releaseModal = () => {
    document.removeEventListener('focusin', keepFocus)
    if (content) content.inert = wasInert
    if (previousFocus?.isConnected) previousFocus.focus()
  }
  ;(panel.value.querySelector('[autofocus]') ?? focusable()[0] ?? panel.value).focus()
}
function onKeydown(event) {
  if (event.key === 'Escape') { event.stopPropagation(); if (props.closeOnEsc) { event.preventDefault(); close() }; return }
  if (event.key !== 'Tab') return
  const nodes = focusable()
  const first = nodes[0] ?? panel.value
  const last = nodes[nodes.length - 1] ?? panel.value
  if (!nodes.length || (event.shiftKey && (document.activeElement === first || document.activeElement === panel.value)) || (!event.shiftKey && document.activeElement === last)) {
    event.preventDefault(); (event.shiftKey ? last : first).focus()
  }
}
watch(() => props.modelValue, syncModal)
onMounted(() => { mounted.value = true; syncModal(props.modelValue) })
onBeforeUnmount(() => releaseModal())
</script>
