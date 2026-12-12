<script setup>
import { computed, ref, useId } from 'vue'
import { Sparkles, X } from '@lucide/vue'
import { RADIANCE_LIMIT } from './upstream/domain/wishes'
import { wishes as labels } from './upstream/i18n/zh/wishes'

const props = defineProps({ value: { type: Object, required: true } })
const trigger = ref(null)
const popover = ref(null)
const id = useId()
const open = ref(false)
const style = ref({})
const a = labels.archive
// 无记录时明光状态待确认，避免把模型起始值当作账号的实测值。
const count = computed(() => props.value.counter === undefined ? undefined : `${props.value.counter}/${RADIANCE_LIMIT}`)
const rows = computed(() => [
  [a.counter, count.value ?? a.unknown],
  [a.guarantee, props.value.guaranteed === undefined ? a.unknown : props.value.guaranteed ? a.guaranteeYes : a.guaranteeNo],
  [a.nextFive, props.value.chance === undefined ? a.unknown : `${props.value.chance * 100}%`],
])

// 原生弹出层避开牌组的裁剪区域，支持 Esc、点击外部和焦点返回。
function show() {
  const rect = trigger.value.getBoundingClientRect()
  const width = Math.min(304, window.innerWidth - 24)
  style.value = {
    width: `${width}px`,
    left: `${Math.max(12, Math.min(rect.right - width, window.innerWidth - width - 12))}px`,
    top: `${Math.max(8, Math.min(rect.bottom + 6, window.innerHeight - 150))}px`,
  }
  popover.value.togglePopover()
}
</script>

<template>
  <!-- 徽章只显示计数，展开后可同时查看大保底与下次五星的 UP 概率。 -->
  <button ref="trigger" type="button" class="wish-head-tag" data-tone="gold" data-no-deck-drag
    :aria-expanded="open" :aria-controls="id" @click="show">
    <Sparkles :size="13" aria-hidden="true" />{{ labels.tags.radiance }} <b>{{ count ?? a.pending }}</b>
  </button>
  <div :id="id" ref="popover" popover="auto" class="wish-radiance-pop" role="dialog" :aria-label="labels.tags.radiance"
    :style="style" @toggle="open = $event.newState === 'open'">
    <header><strong>{{ labels.tags.radiance }}</strong><button type="button" class="wish-icon-button" :aria-label="labels.full.close"
      @click="popover.hidePopover(); trigger.focus()"><X :size="15" aria-hidden="true" /></button></header>
    <dl><div v-for="[label, content] in rows" :key="label"><dt>{{ label }}</dt><dd>{{ content }}</dd></div></dl>
    <small>{{ a.estimateNote }}</small>
  </div>
</template>
