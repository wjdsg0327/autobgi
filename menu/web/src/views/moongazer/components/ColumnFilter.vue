<template>
  <span ref="root" class="column-filter">
    <button ref="trigger" type="button" class="mg-chip column-filter-trigger" :class="{ active: picks.length }" :aria-label="picks.length ? `筛选 ${label}，已选择 ${picks.length} 项` : `筛选 ${label}`" aria-haspopup="menu" :aria-expanded="open" @click="toggle">
      <Funnel :fill="picks.length ? 'currentColor' : 'none'" :stroke-width="1.8" />
    </button>
    <div v-if="open" class="column-filter-popover" role="menu" :aria-label="`筛选 ${label}`" @keydown="onKeydown">
      <button v-for="(option, index) in menuOptions" :key="String(option.value)" :ref="el => setItem(el, index)" type="button" role="menuitemcheckbox" class="column-filter-item" :aria-checked="isSelected(option)" @click="select(option)">
        <span>{{ option.label }}</span><Check v-if="isSelected(option)" aria-hidden="true" />
      </button>
    </div>
  </span>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch, nextTick } from 'vue'
import { Check, Funnel } from '@lucide/vue'
import { togglePick } from '../upstream/lib/picks'

// 表头筛选通过受控 picks 更新状态，空集合始终代表全部选项。
const props = defineProps({ label: String, picks: { type: Array, default: () => [] }, options: { type: Array, default: () => [] }, allLabel: { type: String, default: '全部' } })
const emit = defineEmits(['update:picks', 'pick'])
const root = ref(null)
const trigger = ref(null)
const open = ref(false)
const items = ref([])
const menuOptions = computed(() => [{ value: null, label: props.allLabel }, ...props.options])
// 当前索引只用于键盘移动焦点，不影响外部筛选状态。
function setItem(el, index) { if (el) items.value[index] = el }
function isSelected(option) { return option.value === null ? props.picks.length === 0 : props.picks.includes(option.value) }
// 菜单使用固定定位并限制在视口内，避免表格容器裁切弹层。
function toggle() {
  open.value = !open.value
  if (open.value) nextTick(() => {
    const popover = root.value?.querySelector('.column-filter-popover')
    if (!popover) return
    const rect = trigger.value.getBoundingClientRect()
    const bounds = popover.getBoundingClientRect()
    popover.style.left = `${Math.max(8, Math.min(rect.left, window.innerWidth - bounds.width - 8))}px`
    popover.style.top = `${Math.max(8, Math.min(rect.bottom + 6, window.innerHeight - bounds.height - 8))}px`
  })
}
function select(option) {
  const next = option.value === null ? [] : togglePick(props.options.map(item => item.value), props.picks, option.value)
  emit('update:picks', next)
  emit('pick', next)
  if (option.value === null) open.value = false
}
// 点击外部关闭弹层，并在 Escape 关闭后将焦点交还触发按钮。
function outside(event) { if (!root.value?.contains(event.target)) open.value = false }
function onKeydown(event) {
  if (event.key === 'Escape') { event.preventDefault(); open.value = false; nextTick(() => trigger.value?.focus()); return }
  const current = items.value.indexOf(document.activeElement)
  let target = current
  if (event.key === 'ArrowDown') target = Math.min(items.value.length - 1, current + 1)
  else if (event.key === 'ArrowUp') target = Math.max(0, current < 0 ? 0 : current - 1)
  else if (event.key === 'Home') target = 0
  else if (event.key === 'End') target = items.value.length - 1
  else return
  event.preventDefault(); items.value[target]?.focus()
}
watch(open, value => {
  if (value) { items.value = []; window.addEventListener('pointerdown', outside); nextTick(() => items.value[0]?.focus()) }
  else window.removeEventListener('pointerdown', outside)
})
onBeforeUnmount(() => window.removeEventListener('pointerdown', outside))
</script>

<style scoped>
/* 筛选按钮复用液态玻璃胶囊，弹层采用单层内凹表面并脱离表格裁切。 */
.column-filter { display:inline-flex; vertical-align:middle }
.column-filter-trigger { --mg-button-height:28px; min-height:28px; padding:3px 8px; color:var(--mg-muted) }
.column-filter-trigger.active { color:var(--mg-accent) }
.column-filter-trigger svg { width:15px; height:15px }
.column-filter-popover { position:fixed; z-index:2400; display:grid; min-width:160px; max-width:calc(100vw - 16px); max-height:calc(100dvh - 16px); overflow:auto; padding:5px; border:1px solid var(--mg-inset-line); border-radius:12px; background:var(--mg-inset-bg); box-shadow:var(--mg-inset-shadow); backdrop-filter:none; -webkit-backdrop-filter:none }
.column-filter-item { display:flex; align-items:center; justify-content:space-between; gap:12px; min-height:34px; padding:6px 9px; border:0; border-radius:8px; background:transparent; color:var(--mg-text); text-align:left; cursor:pointer }
.column-filter-item:hover,.column-filter-item:focus-visible { background:var(--mg-control-hover) }
.column-filter-item svg { width:15px; height:15px; color:var(--mg-accent) }
</style>
