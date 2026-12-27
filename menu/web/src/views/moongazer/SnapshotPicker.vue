<template>
  <!-- 保留客户端的时间标签，原生下拉框同时支持键盘与触屏选择。 -->
  <label class="mg-snapshot" :class="{ 'mg-snapshot-compact': compact }">
    <History aria-hidden="true" /><span>快照</span>
    <select v-model="selection" aria-label="选择快照">
      <option :value="null">跟随最新{{ latest ? ' · ' + timeLabel(latest) : '' }}</option>
      <option v-for="row in history" :key="row.id" :value="row.id">{{ timeLabel(row) }}{{ row.hasRaw ? '' : ' · 仅摘要' }}</option>
    </select>
  </label>
</template>

<script setup>
import { History } from '@lucide/vue'
import { computed } from 'vue'
import { timeLabel } from './upstream/domain/accounts'

// null 表示跟随最新快照，选择历史记录则保留该记录的数据库编号。
const props = defineProps({ modelValue: Number, rows: { type: Array, required: true }, latest: Object, compact: Boolean })
const emit = defineEmits(['update:modelValue'])
// 被固定的历史记录成为最新时仍保留该选项，直到用户主动选择跟随最新。
const history = computed(() => props.rows.filter(row => row.id !== props.latest?.id || row.id === props.modelValue))
const selection = computed({ get: () => props.modelValue, set: id => emit('update:modelValue', id) })
</script>

<style scoped>
/* 快照下拉遵循统一输入控件，限制窄屏宽度并保持标签与图标对齐。 */
.mg-snapshot { display:inline-flex; flex-wrap:wrap; align-items:center; gap:8px; min-width:0; max-width:100%; color:var(--mg-muted); font-size:13px }
.mg-snapshot > svg { width:16px; height:16px; flex:none }
.mg-snapshot select { width:auto; max-width:min(330px,70vw) }
.mg-snapshot-compact > span { display:none }
</style>
