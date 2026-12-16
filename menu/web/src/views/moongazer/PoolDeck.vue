<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import PoolCard from './PoolCard.vue'
import { wishes as labels } from './upstream/i18n/zh/wishes'
import './wishDeck.css'

const props = defineProps({ cards: { type: Array, required: true }, path: String })
const emit = defineEmits(['full'])
const stage = ref(null)
const width = ref(0)
const active = ref(0)
const dragX = ref(null)
let observer
let pointer
let suppressClick = false

// 卡片随可用宽度并排显示，窄屏保留一张卡和两侧的翻页空间。
const CARD = 440
const STEP = 30
const GAP = 16
const room = computed(() => width.value || CARD + 116)
const space = computed(() => Math.min(116, Math.max(36, room.value - 284)))
const cardWidth = computed(() => Math.min(CARD, Math.max(1, room.value - space.value)))
const shown = computed(() => Math.max(1, Math.min(props.cards.length, Math.floor((room.value - (props.cards.length > 1 ? space.value / 2 : 0) + GAP) / (cardWidth.value + GAP)))))
const last = computed(() => Math.max(0, props.cards.length - shown.value))
const left = computed(() => Math.round((room.value - shown.value * cardWidth.value - (shown.value - 1) * GAP) / 2))
const pitch = computed(() => cardWidth.value + GAP)
const at = computed(() => Math.min(active.value, last.value))
watch(last, value => { active.value = Math.min(active.value, value) })

// ResizeObserver 同步侧栏收起、窗口变化等造成的尺寸变化。
onMounted(() => {
  const measure = () => { width.value = stage.value?.clientWidth ?? 0 }
  measure()
  if (window.ResizeObserver) {
    observer = new ResizeObserver(measure)
    observer.observe(stage.value)
  }
  window.addEventListener('resize', measure)
  cleanupResize = () => window.removeEventListener('resize', measure)
})
let cleanupResize
onBeforeUnmount(() => { observer?.disconnect(); cleanupResize?.() })

// 点击池名或后方边缘时，只移动到足以把该牌带到前排的位置。
function go(index) { active.value = Math.max(0, Math.min(last.value, index)) }
function inView(index) { return index >= at.value && index < at.value + shown.value }
function reveal(index) {
  if (index < at.value) go(index)
  else if (!inView(index)) go(index - shown.value + 1)
}
const position = computed(() => {
  const offset = at.value - (dragX.value ?? 0) / pitch.value
  if (offset < 0) return Math.max(-0.35, offset * 0.3)
  if (offset > last.value) return last.value + Math.min(0.35, (offset - last.value) * 0.3)
  return offset
})

// 拖动中在相邻卡位间插值，边缘卡逐步缩小、变暗。
function placement(slot) {
  const end = shown.value - 1
  const distance = slot < 0 ? -slot : Math.max(0, slot - end)
  const scale = Math.max(0.85, 1 - distance * 0.05)
  const step = Math.min(STEP, space.value / 4) * Math.min(distance, 3)
  const shift = step + (1 - scale) * cardWidth.value / 2
  const x = slot < 0 ? left.value - shift : slot > end ? left.value + end * pitch.value + shift : left.value + slot * pitch.value
  return { distance, scale, x }
}
const slots = computed(() => props.cards.map((card, index) => {
  const positionIndex = index - position.value
  const from = Math.floor(positionIndex)
  const share = positionIndex - from
  const start = placement(from)
  const end = placement(from + 1)
  const mix = key => start[key] + (end[key] - start[key]) * share
  const distance = mix('distance')
  return {
    card, index, front: inView(index),
    style: {
      width: `${cardWidth.value}px`,
      transform: `translateX(${Math.round(mix('x'))}px) scale(${mix('scale')})`,
      zIndex: 100 - Math.round(distance * 20),
      visibility: distance >= 3 ? 'hidden' : 'visible',
      opacity: Math.min(1, Math.max(0, 3 - distance)),
      '--wish-dim': distance <= 1 ? distance * 0.5 : Math.min(0.7, 0.5 + (distance - 1) * 0.2),
    },
  }
}))

// 横拖超过阈值才捕获指针，纵向滚动和出货明细的点击保持原有交互。
function startDrag(event) {
  if (event.button !== 0 || event.target.closest('[data-no-deck-drag], input, select, summary')) return
  pointer = { x: event.clientX, y: event.clientY, id: event.pointerId, dragging: false }
  suppressClick = false
}
function moveDrag(event) {
  if (pointer?.id !== event.pointerId) return
  const dx = event.clientX - pointer.x
  if (!pointer.dragging) {
    if (Math.abs(event.clientY - pointer.y) > Math.abs(dx) && Math.abs(event.clientY - pointer.y) > 6) {
      pointer = undefined
      return
    }
    if (Math.abs(dx) < 6) return
    pointer.dragging = true
    stage.value.setPointerCapture(event.pointerId)
  }
  dragX.value = dx
}
function endDrag(event) {
  if (pointer?.id !== event.pointerId) return
  const dragging = pointer.dragging
  const dx = event.type === 'pointercancel' ? 0 : event.clientX - pointer.x
  pointer = undefined
  dragX.value = null
  if (!dragging) return
  suppressClick = true
  setTimeout(() => { suppressClick = false }, 0)
  const turn = Math.round(-dx / pitch.value) || (Math.abs(dx) > 60 ? -Math.sign(dx) : 0)
  go(at.value + turn)
}
function leaveStage() {
  if (pointer && !pointer.dragging) pointer = undefined
}
</script>

<template>
  <div class="mg-wish-deck">
    <!-- 卡池按所属模式分组，工具与当前位置始终在牌组上方。 -->
    <div class="wish-deck-toolbar">
      <div role="group" :aria-label="labels.deck.label" class="wish-deck-pools">
        <template v-for="(card, index) in cards" :key="card.key">
          <small v-if="cards[index - 1]?.group !== card.group" class="wish-deck-group">
            {{ card.group === 'genshin' ? labels.deck.genshin : labels.ugc.heading }}
          </small>
          <button type="button" class="mg-chip" :aria-pressed="inView(index)" @click="reveal(index)">{{ card.name }}</button>
        </template>
      </div>
      <small v-if="cards.length" class="wish-deck-count">{{ labels.deck.count(at + 1, at + shown, cards.length) }}</small>
      <slot name="tools" />
    </div>

    <!-- 后方卡片只接受翻牌点击，屏幕阅读器与键盘均只进入前排。 -->
    <section
      ref="stage"
      class="wish-deck-stage"
      :class="{ 'is-dragging': dragX !== null, 'is-empty': !cards.length }"
      :tabindex="cards.length ? 0 : undefined"
      :aria-label="labels.deck.label"
      :aria-roledescription="labels.deck.carousel"
      @keydown.left.self.prevent="go(at - 1)"
      @keydown.right.self.prevent="go(at + 1)"
      @pointerdown="startDrag"
      @pointermove="moveDrag"
      @pointerup="endDrag"
      @pointercancel="endDrag"
      @pointerleave="leaveStage"
    >
      <!-- 箭头使用独立进场层，按钮自身的居中变换不参与进场动画。 -->
      <div class="wish-deck-arrows">
      <button v-if="at > 0" type="button" class="wish-deck-arrow is-prev" data-no-deck-drag :aria-label="labels.deck.prev" @click="go(at - 1)"><ChevronLeft :size="20" aria-hidden="true" /></button>
      <button v-if="at < last" type="button" class="wish-deck-arrow is-next" data-no-deck-drag :aria-label="labels.deck.next" @click="go(at + 1)"><ChevronRight :size="20" aria-hidden="true" /></button>
      </div>
      <div
        v-for="{ card, index, front, style } in slots"
        :key="card.key"
        class="wish-deck-slot"
        :class="{ 'is-side': !front }"
        :aria-hidden="!front"
        :style="style"
        @click="!front && !suppressClick && reveal(index)"
      >
        <div class="wish-deck-slot-content" :inert="!front ? '' : null">
          <PoolCard :card="card" :path="path" :active="front" @full="emit('full', card.key)" />
        </div>
      </div>
      <p v-if="!cards.length" class="mg-notice">当前显示设置隐藏了所有卡池。</p>
    </section>
  </div>
</template>
