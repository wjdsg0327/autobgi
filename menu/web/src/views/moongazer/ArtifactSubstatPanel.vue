<template>
  <section class="mg-panel mg-substat-panel" aria-labelledby="mg-substat-title">
    <div class="mg-substat-rule">
      <strong id="mg-substat-title">副词条筛选</strong>
      <div class="mg-substat-modes" role="group" aria-label="副词条匹配模式">
        <button type="button" class="mg-chip" :aria-pressed="mode === 'all'" @click="emit('update:mode', 'all')">全部包含（AND）</button>
        <button type="button" class="mg-chip" :aria-pressed="mode === 'atLeast'" @click="emit('update:mode', 'atLeast')">至少命中</button>
        <input v-if="mode === 'atLeast'" :value="minMatch" type="number" min="1" :max="matchLimit" aria-label="至少命中数量" @input="setMinMatch($event.target.value)">
        <span v-if="mode === 'atLeast'">条</span>
      </div>
      <label class="mg-substat-toggle"><input type="checkbox" :checked="includeUnactivated" @change="emit('update:includeUnactivated', $event.target.checked)">含待激活隐藏词条<small>会影响双暴分排序</small></label>
      <button type="button" class="mg-btn" :disabled="!substats.length" @click="emit('clear')">清空副词条</button>
    </div>
    <div class="mg-substat-grid">
      <div v-for="option in options" :key="option.key" class="mg-substat-item">
        <label class="mg-substat-name"><input type="checkbox" :checked="selected(option.key)" @change="toggle(option.key, $event.target.checked)">{{ option.label }}</label>
        <div v-if="selected(option.key)" class="mg-substat-threshold">
          <input :value="valueOf(option.key)" type="number" min="0" :step="option.percent ? 0.1 : 1" placeholder="不限" :aria-label="option.label + '最低数值'" @input="setValue(option.key, $event.target.value)">
          <span v-if="option.percent">%</span>
          <button v-if="valueOf(option.key) !== ''" type="button" class="mg-btn mg-btn-sm" :aria-label="'清除' + option.label + '阈值'" @click="setValue(option.key, '')">×</button>
        </div>
        <div v-if="selected(option.key) && option.presets.length" class="mg-substat-presets">
          <button v-for="preset in option.presets" :key="preset" type="button" class="mg-chip" :aria-pressed="valueOf(option.key) === String(preset)" @click="setPreset(option.key, preset)">{{ preset }}{{ option.percent ? '%' : '' }}</button>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { ARTIFACT_SUBSTAT_OPTIONS } from './artifactFilter.mjs'

// 全部包含、至少命中、隐藏词条、数值阈值和预设沿用原有过滤协议。
const props = defineProps({
  substats: { type: Array, default: () => [] }, mode: { type: String, default: 'all' },
  minMatch: { type: Number, default: 1 }, includeUnactivated: { type: Boolean, default: true },
})
const emit = defineEmits(['update:substats', 'update:mode', 'update:minMatch', 'update:includeUnactivated', 'clear'])
const options = ARTIFACT_SUBSTAT_OPTIONS
const matchLimit = computed(() => Math.max(1, props.substats.length))
function selected(key) { return props.substats.some(item => item.key === key) }
function itemOf(key) { return props.substats.find(item => item.key === key) }
function valueOf(key) { const value = itemOf(key)?.minValue; return value === null || value === undefined ? '' : String(value) }
function update(key, minValue) { emit('update:substats', props.substats.map(item => item.key === key ? { ...item, minValue } : item)) }
function toggle(key, checked) {
  if (checked) emit('update:substats', [...props.substats, { key, minValue: '' }])
  else emit('update:substats', props.substats.filter(item => item.key !== key))
}
function setValue(key, value) { update(key, value) }
function setPreset(key, preset) { setValue(key, valueOf(key) === String(preset) ? '' : String(preset)) }
function setMinMatch(value) { emit('update:minMatch', Math.min(matchLimit.value, Math.max(1, Math.floor(Number(value)) || 1))) }
</script>

<style scoped>
/* 副词条面板沿用望月面板、胶囊和主题变量，网格在手机上收为单列。 */
.mg-substat-panel { display:grid; gap:14px; padding:14px 16px; background:var(--mg-inset-bg); border:1px solid var(--mg-inset-line); box-shadow:var(--mg-inset-shadow); backdrop-filter:none }
.mg-substat-rule { display:flex; flex-wrap:wrap; align-items:center; gap:10px 14px }
.mg-substat-rule > strong { margin-right:auto }
.mg-substat-modes,.mg-substat-toggle { display:flex; align-items:center; flex-wrap:wrap; gap:6px }
.mg-substat-modes .mg-chip { min-height:30px; padding-inline:10px }
.mg-substat-modes input { width:62px; min-height:30px }
.mg-substat-toggle { color:var(--mg-muted); font-size:13px }
.mg-substat-toggle small { color:var(--mg-muted) }
.mg-substat-grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,250px),1fr)); gap:10px }
.mg-substat-item { min-width:0; padding:12px; border:1px solid var(--mg-inset-line); border-radius:12px; background:var(--mg-inset-bg); box-shadow:var(--mg-inset-shadow) }
.mg-substat-name { display:flex; align-items:center; gap:7px; font-weight:500 }
.mg-substat-threshold { display:flex; align-items:center; gap:5px; margin-top:8px }
.mg-substat-threshold input { width:120px; min-width:0; font-variant-numeric:tabular-nums }
.mg-substat-threshold .mg-btn { min-width:30px; padding-inline:7px }
.mg-substat-presets { display:flex; flex-wrap:wrap; gap:5px; margin-top:8px }
.mg-substat-presets .mg-chip { min-height:27px; padding:3px 8px; font-size:12px }
.mg-substat-toggle { padding:6px 10px; border:1px solid var(--mg-inset-line); border-radius:10px; background:var(--mg-inset-bg) }
@media (max-width:550px) { .mg-substat-rule > strong { flex-basis:100% } .mg-substat-grid { grid-template-columns:1fr } }
</style>
