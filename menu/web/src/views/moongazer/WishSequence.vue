<script setup>
// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 将望月的抽卡序列适配到 ABGI 牌组，沿用统一的抽数刻度和星级标记。
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useId, watch } from 'vue'
import { Clock } from '@lucide/vue'
import MoongazerIcon from './MoongazerIcon.vue'
import PullTip from './PullTip.vue'
import { wishMark, wishMarkLabel, wishRuns } from './wishCards'
import { luckOf } from './upstream/domain/wishes'
import { wishes as labels } from './upstream/i18n/zh/wishes'
import { formatDateTime, formatNumber } from './upstream/lib/format'

const props = defineProps({ card: { type: Object, required: true }, path: String })
const a = labels.archive
const padding = 7
const helpId = useId()
const axis = ref(null)
const width = ref(0)
const peek = shallowRef(null)
let observer

// 根据轨道可用宽度减少刻度数，保留首尾刻度和超出标称保底的历史区段。
const sequence = computed(() => wishRuns(props.card.pulls, props.card.top, props.card.of))
const scale = computed(() => Math.max(1, sequence.value.scale))
const step = computed(() => scale.value > 1 ? Math.max(0, width.value - 2 * padding) / (scale.value - 1) : 0)
const xAt = index => padding + index * step.value
const ticks = computed(() => {
  if (width.value <= 2 * padding) return []
  const last = scale.value
  const stride = Math.max(5, Math.ceil(last / Math.max(2, Math.floor(width.value / 56)) / 5) * 5)
  const result = [{ value: 1, edge: 'is-first', style: { left: '0' } }]
  for (let value = stride; value < last - stride / 2; value += stride) {
    result.push({ value, style: { left: `${xAt(value - 1)}px` } })
  }
  if (last > 1) result.push({ value: last, edge: 'is-last', style: { right: '0' } })
  return result
})

// 每个区段只生成六条星级路径，大档案也保持固定数量的图形节点。
const lanes = computed(() => sequence.value.runs.map(({ start, end, terminal }) => {
  const length = end - start
  const key = terminal?.id ?? 'current'
  const marks = { three: '', tick3: '', four: '', unknown: '', star4: '', five: '' }
  const top = props.card.top
  if (width.value > 2 * padding) {
    for (let index = 0; index < length; index++) {
      const rank = props.card.pulls[start + index]?.rank
      const x = Number(xAt(index).toFixed(2))
      if (!rank) marks.unknown += `M${x} 8v6`
      else if (rank >= top) {
        marks[rank >= 5 ? 'five' : 'star4'] += `M${x} 4l1.8 5.2 4.8 1.8-4.8 1.8-1.8 5.2-1.8-5.2L${x - 6.6} 11l4.8-1.8z`
      } else if (rank === top - 1) marks[rank === 4 ? 'four' : 'tick3'] += `M${x} 7v8`
      else marks.three += `M${x} 10.4v1.2`
    }
  }
  const endX = xAt(Math.max(0, length - 1))
  return {
    key, start, length, terminal, marks, endX,
    gradient: `${helpId}-${key}`,
    tail: terminal ? Math.min(endX - padding, width.value * 0.08) : 0,
    name: terminal?.name ?? a.inProgress,
  }
}))

// 鼠标、触屏和键盘共用当前抽取位置，日期与星级交给通用提示组件展示。
const selected = computed(() => peek.value ? props.card.pulls[peek.value.pullIndex] : null)
const description = computed(() => selected.value
  ? `${a.position(peek.value.index + 1)} · ${selected.value.rank ? labels.full.star(selected.value.rank) : a.unknown}` : '')
function close() { peek.value = null }
function show(lane, track, index, rect = track.getBoundingClientRect()) {
  if (index < 0 || index >= lane.length || width.value <= 2 * padding) {
    close()
    return
  }
  if (peek.value?.track === track && peek.value.index === index) return
  peek.value = {
    track, index, key: lane.key, pullIndex: lane.start + index,
    anchor: { x: rect.left + xAt(index) - 12, top: rect.top, bottom: rect.bottom },
  }
}
function point(lane, event) {
  const track = event.currentTarget
  const rect = track.getBoundingClientRect()
  const offset = event.clientX - rect.left - padding
  // 单抽区段也留出可点按的星标范围，避免窄屏上难以点中。
  const end = Math.max(0, lane.length - 1)
  if (offset < -padding || offset > end * step.value + padding) {
    close()
    return
  }
  show(lane, track, step.value ? Math.min(end, Math.max(0, Math.round(offset / step.value))) : 0, rect)
}
function keydown(lane, event) {
  const track = event.currentTarget
  const index = peek.value?.track === track ? peek.value.index : 0
  let next
  switch (event.key) {
    case 'Escape':
      if (peek.value) event.stopPropagation()
      close()
      return
    case 'ArrowLeft': next = Math.max(0, index - 1); break
    case 'ArrowRight': next = Math.min(lane.length - 1, index + 1); break
    case 'Home': next = 0; break
    case 'End': next = lane.length - 1; break
    default: return
  }
  event.preventDefault()
  event.stopPropagation()
  show(lane, track, next)
}

// 卡片切换、滚动或窗口变动后清除旧锚点，组件卸载时释放监听。
function measure() { width.value = axis.value?.clientWidth ?? 0 }
function dismissOutside(event) {
  if (peek.value && !peek.value.track.contains(event.target)) close()
}
watch([width, sequence], close)
onMounted(() => {
  measure()
  if (window.ResizeObserver) {
    observer = new ResizeObserver(measure)
    observer.observe(axis.value)
  }
  window.addEventListener('resize', measure)
  window.addEventListener('resize', close)
  window.addEventListener('scroll', close, true)
  window.addEventListener('pointerdown', dismissOutside, true)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  window.removeEventListener('resize', measure)
  window.removeEventListener('resize', close)
  window.removeEventListener('scroll', close, true)
  window.removeEventListener('pointerdown', dismissOutside, true)
})
</script>

<template>
  <section class="wish-sequence" :data-rank="card.top" :aria-label="a.sequence">
    <!-- 每个区段沿同一横轴左对齐，本轮进度总是位于第一行。 -->
    <div ref="axis" class="wish-seq-axis" aria-hidden="true">
      <span v-for="tick in ticks" :key="tick.value" :class="tick.edge" :style="tick.style">{{ formatNumber(tick.value) }}</span>
    </div>
    <ol class="wish-seq-lanes" :aria-label="a.newestFirst">
      <li v-for="lane in lanes" :key="lane.key" class="wish-seq-lane">
        <div class="wish-seq-heading">
          <MoongazerIcon v-if="lane.terminal" :name="lane.terminal.icon" :alt="lane.name" :path="path" :rarity="lane.terminal.rank" />
          <Clock v-else :size="16" class="wish-seq-clock" aria-hidden="true" />
          <span class="wish-seq-name" :class="{ 'mg-muted': !lane.terminal }" :title="lane.name">{{ lane.name }}</span>
          <small v-if="lane.start === 0" class="wish-seq-edge">{{ a.archiveEdge }}</small>
            <small v-if="wishMark(lane.terminal?.tag)" class="wish-head-tag" :data-tone="wishMark(lane.terminal?.tag)">{{ wishMarkLabel(lane.terminal?.tag) }}</small>
          <span class="wish-seq-count" :data-luck="lane.terminal ? luckOf(lane.length, card.of) : undefined">{{ formatNumber(lane.length) }} <small>{{ labels.row.pulls }}</small></span>
        </div>
        <!-- 零抽的区段仅显示基线，非空轨道可聚焦和逐抽查看。 -->
        <component :is="lane.length ? 'button' : 'div'" :type="lane.length ? 'button' : undefined" class="wish-seq-track"
          data-no-deck-drag :aria-hidden="!lane.length || undefined" :aria-label="lane.length ? `${lane.name} · ${labels.calc.pulls(lane.length)}` : undefined"
          :aria-describedby="lane.length ? helpId : undefined" @focus="show(lane, $event.currentTarget, 0)" @blur="close"
          @keydown="keydown(lane, $event)" @click="!$event.detail && show(lane, $event.currentTarget, peek?.key === lane.key ? peek.index : 0)"
          @pointermove="$event.pointerType === 'mouse' && point(lane, $event)"
          @pointerup="$event.pointerType !== 'mouse' && point(lane, $event)"
          @pointerleave="$event.pointerType === 'mouse' && close()">
          <svg v-if="width > 2 * padding" :width="width" height="22" :viewBox="`0 0 ${width} 22`" aria-hidden="true" focusable="false">
            <line class="wish-track-base" :x1="padding" y1="11" :x2="width - padding" y2="11" />
            <line v-if="lane.length > 1" class="wish-track-run" :x1="padding" y1="11" :x2="lane.endX" y2="11" />
            <template v-if="lane.tail > 0">
              <defs><linearGradient :id="lane.gradient">
                <stop offset="0" stop-opacity="0" />
                <stop offset="1" :stop-opacity="lane.terminal?.tag === 'lost' ? 0.3 : 0.55" />
              </linearGradient></defs>
              <rect :x="lane.endX - lane.tail" y="10" :width="lane.tail" height="2" :fill="`url(#${lane.gradient})`" />
            </template>
            <path v-for="(mark, kind) in lane.marks" :key="kind" :class="[`wish-mark-${kind}`, { 'is-lost': lane.terminal?.tag === 'lost' }]" :d="mark" />
          </svg>
          <i v-if="peek?.key === lane.key" aria-hidden="true" :style="{ left: `${xAt(peek.index)}px` }" />
        </component>
      </li>
    </ol>
    <span :id="helpId" class="wish-seq-sr-only">{{ a.keys }}</span>
    <span class="wish-seq-sr-only" aria-live="polite">{{ selected ? `${selected.name} · ${description} · ${formatDateTime(selected.time)}` : '' }}</span>
    <PullTip v-if="selected" :name="selected.name" :time="selected.time" :description="description" :anchor="peek.anchor" />
  </section>
</template>

<style scoped>
/* 星级标记随主题调整颜色，常驻出货使用空心星。 */
.wish-sequence { --wish-seq-purple: #824cb0; --wish-seq-top: var(--mg-gold); min-width: 0; padding-top: 8px; user-select: none }
.mg-dark .wish-sequence { --wish-seq-purple: #bda1ee }
.wish-sequence[data-rank="4"] { --wish-seq-top: var(--wish-seq-purple) }
.wish-seq-axis { position: relative; height: 14px; margin: 0 16px; color: var(--mg-muted); font-size: 10px; font-variant-numeric: tabular-nums }
.wish-seq-axis span { position: absolute; transform: translateX(-50%); white-space: nowrap }
.wish-seq-axis :is(.is-first, .is-last) { transform: none }
.wish-seq-lanes { list-style: none; margin: 0; padding: 6px 0 }
.wish-seq-lane { padding: 8px 16px; display: grid; gap: 6px; min-width: 0 }
.wish-seq-lane + .wish-seq-lane { border-top: 1px solid var(--mg-separator) }
.wish-seq-heading { display: flex; align-items: center; gap: 8px; min-height: 26px; font-size: 13px }
.wish-seq-heading .mg-item-icon { width: 26px; height: 26px; font-size: 10px; border-radius: 7px; flex: none }
.wish-seq-clock, .wish-seq-edge { color: var(--mg-muted); flex: none }
.wish-seq-name { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis }
.wish-seq-heading .wish-seq-lost { color: var(--mg-negative); border-radius: 10px; padding: 0 5px; background: var(--mg-soft); flex: none }
.wish-seq-count { flex: none; margin-left: auto; font-size: 14px; font-weight: 600; font-variant-numeric: tabular-nums }
.wish-seq-count small { font-size: 11px; font-weight: 400 }
.wish-seq-count[data-luck="good"] { color: var(--mg-positive) }
.wish-seq-count[data-luck="fair"] { color: var(--mg-gold) }
.wish-seq-count[data-luck="bad"] { color: var(--mg-negative) }
.wish-seq-track { position: relative; width: 100%; height: 22px; padding: 0; border: 0; background: transparent; border-radius: 4px }
button.wish-seq-track { cursor: crosshair; touch-action: pan-x pan-y }
.wish-seq-track svg { display: block; width: 100%; pointer-events: none }
.wish-seq-track i { position: absolute; top: 1px; bottom: 1px; width: 1px; background: var(--mg-text); pointer-events: none }
.wish-seq-track stop { stop-color: var(--wish-seq-top) }
.wish-track-base { stroke: var(--mg-line) }
.wish-track-run { stroke: var(--mg-muted); opacity: .55 }
.wish-seq-track :is(.wish-mark-three, .wish-mark-four, .wish-mark-tick3, .wish-mark-unknown) { fill: none; stroke-linecap: round }
.wish-mark-three { stroke: var(--mg-accent); stroke-width: 1.8 }
.wish-mark-tick3 { stroke: var(--mg-accent); stroke-width: 2.3 }
.wish-mark-four { stroke: var(--wish-seq-purple); stroke-width: 2.3 }
.wish-mark-unknown { stroke: var(--mg-muted); stroke-width: 1.5; stroke-dasharray: 1 2 }
.wish-mark-five { color: var(--mg-gold) }
.wish-mark-star4 { color: var(--wish-seq-purple) }
:is(.wish-mark-star4, .wish-mark-five) { fill: currentColor; filter: drop-shadow(0 0 3px color-mix(in srgb, currentColor 75%, transparent)) }
:is(.wish-mark-star4, .wish-mark-five).is-lost { opacity: .85; fill: var(--mg-bg); stroke: currentColor; stroke-width: 1.4; stroke-linejoin: round; filter: none }
.wish-seq-sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap }
</style>
