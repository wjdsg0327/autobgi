<script setup>
import { computed, onBeforeUnmount, ref, useId } from 'vue'
import { formatDate, formatTimeWithSeconds } from './upstream/lib/format'

const props = defineProps({ name: String, time: Number, description: String, anchor: Object })
const tipId = useId()
const position = ref(null)
const tooltip = computed(() => props.anchor ?? position.value)

// 提示浮在卡片滚动范围之外，视口底部空间不足时翻到触发点上方。
const style = computed(() => {
  const { x, top, bottom } = tooltip.value
  const above = bottom + 100 > window.innerHeight
  return {
    left: `${Math.max(8, Math.min(x, window.innerWidth - 208))}px`,
    top: `${above ? top - 6 : bottom + 6}px`,
    transform: above ? 'translateY(-100%)' : undefined,
  }
})

// 普通头像同时支持鼠标、键盘和触摸，滚动时关闭旧位置的提示。
function close() {
  position.value = null
  window.removeEventListener('scroll', close, true)
  window.removeEventListener('resize', close)
}
function open(event) {
  const { left, top, bottom } = event.currentTarget.getBoundingClientRect()
  position.value = { x: left, top, bottom }
  window.addEventListener('scroll', close, true)
  window.addEventListener('resize', close)
}
onBeforeUnmount(close)
</script>

<template>
  <!-- 序列由外层轨道传入坐标，网格与往期卡池使用内置触发按钮。 -->
  <button v-if="$slots.default" type="button" class="wish-tip-anchor" data-no-deck-drag :aria-label="name"
    :aria-describedby="tooltip ? tipId : undefined" @pointerenter="open" @pointerleave="close" @focus="open" @blur="close"
    @click="open" @keydown.esc.stop="close"><slot /></button>
  <Teleport v-if="tooltip" to="body">
    <div :id="tipId" role="tooltip" class="mg-wish-tip" :style="style">
      <b>{{ name }}</b>
      <small v-if="description">{{ description }}</small>
      <small v-if="time">{{ formatDate(time) }} {{ formatTimeWithSeconds(time) }}</small>
    </div>
  </Teleport>
</template>
