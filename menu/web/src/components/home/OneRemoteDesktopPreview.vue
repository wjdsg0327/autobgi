<template>
  <div :class="['remote-desktop-preview', { 'is-compact': compact }]" :style="{ '--ratio': ratio }">
    <OneRemoteDesktopSurface :profile-id="profileId" :canvas-style="canvasStyle" @ready="ready" />
  </div>
</template>

<script setup>
import { ref } from 'vue'
import OneRemoteDesktopSurface from '@/components/oneRemote/OneRemoteDesktopSurface.vue'

defineProps({
  profileId: { type: String, required: true },
  canvasStyle: { type: Object, default: () => ({}) },
  compact: Boolean
})
const emit = defineEmits(['ready'])
const ratio = ref('16 / 9')
function ready({ width, height }) {
  ratio.value = `${width} / ${height}`
  emit('ready')
}
</script>

<style scoped>
.remote-desktop-preview { position: relative; width: 100%; height: min(66vh, 720px); min-height: 320px; background: #050607; }
.remote-desktop-preview > * { position: absolute; inset: 0; }
@media (max-width: 576px) {
  .remote-desktop-preview { height: auto; min-height: 0; max-height: 52vh; aspect-ratio: var(--ratio); }
}
.remote-desktop-preview.is-compact { height: 100%; min-height: 0; max-height: none; aspect-ratio: auto; }
</style>

<style>
/* 望月暗黑：远程画布外层采用深色字段底，不改变远程内容和显示比例。 */
html[data-theme="dark"] .remote-desktop-preview { background: var(--abgi-field, rgba(15, 22, 40, 0.75)); }
</style>
