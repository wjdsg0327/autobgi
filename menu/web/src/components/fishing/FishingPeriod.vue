<template> <!-- 将秒级倒计时更新限制在单个昼夜记录中。 -->
  <div :class="['period-cell', { 'period-inline': inline }]"> <!-- 表格与历史记录复用同一状态呈现。 -->
    <div class="period-status"><span class="chip" :class="'chip-' + status">{{ label ? `${label} · ${meta.label}` : meta.label }}</span><strong v-if="status === 'cooling'" class="countdown cooling">{{ countdown }}</strong></div> <!-- 只有状态和倒计时依赖秒针。 -->
    <small>记录：{{ recordedAt }}</small><small>恢复：{{ readyAt }}</small> <!-- 静态时间使用缓存格式化结果。 -->
  </div> <!-- 当前时段结束。 -->
</template> <!-- 时段模板结束。 -->
<script setup> // 将共享时钟的响应式依赖保留在轻量子组件内。
import { computed, inject } from 'vue'; // 读取单一共享时钟并缓存静态显示值。
import { fishingCountdown, fishingSlotStatus, fishingStatusMeta, fishingTimestamp } from '../../views/autoFishingTeyvat.helpers.mjs'; // 复用后端时间口径与现有状态定义。
const props = defineProps({ slot: { type: Object, required: true }, timezone: { type: String, default: 'UTC' }, label: { type: String, default: '' }, inline: { type: Boolean, default: false } }); // 输入仅在点位或存档变化时更新。
const clock = inject('autoFishingClock'); // 所有时段共享页面唯一的秒级时钟，不重复创建定时器。
const status = computed(() => fishingSlotStatus(props.slot, props.slot.status === 'cooling' ? clock.value : 0)); // 非冷却时段不订阅秒针以避免无意义更新。
const meta = computed(() => fishingStatusMeta[status.value] || fishingStatusMeta.invalid); // 状态颜色与既有页面一致。
const countdown = computed(() => fishingCountdown(props.slot, clock.value)); // 只有模板实际显示倒计时时才订阅秒级变化。
const recordedAt = computed(() => fishingTimestamp(props.slot.lastRecordedAt, props.timezone)); // 上次记录只在记录或时区变更时重新格式化。
const readyAt = computed(() => fishingTimestamp(props.slot.readyAt, props.timezone)); // 预计恢复时间不随倒计时每秒重算。
</script> <!-- 时段行为结束。 -->
<style scoped> /* 沿用当前粉色表格与昼夜状态样式。 */
.period-cell { display: flex; flex-direction: column; align-items: flex-start; gap: 5px; } /* 表格时段按状态和两行时间排列。 */
.period-status { display: flex; align-items: center; gap: 8px; } /* 倒计时和状态保持同行。 */
.period-cell small { color: #b19aa6; font-size: 11px; white-space: nowrap; } /* 完整时间保持现有字号和颜色。 */
.period-inline { flex-direction: row; align-items: center; flex-wrap: wrap; gap: 8px; margin-top: 6px; } /* 历史记录在空间不足时自然换行。 */
.chip { display: inline-block; padding: 3px 10px; border-radius: 20px; font-size: 12px; font-weight: 600; white-space: nowrap; } /* 状态药丸保持原有大小。 */
.chip-ready { background: #f0fbf7; color: #1f8f6f; border: 1px solid #b5e8d8; } /* 已刷新状态使用绿色。 */
.chip-cooling { background: #fff7e8; color: #c07f1f; border: 1px solid #ffdca3; } /* 冷却状态使用暖色。 */
.chip-unrecorded { background: #f4f6fb; color: #7d8aa3; border: 1px solid #d9e0ec; } /* 无记录状态使用灰色。 */
.chip-invalid { background: #fdeef1; color: #c05a72; border: 1px solid #f6c3ce; } /* 异常状态单独标识。 */
.countdown { font-size: 13px; color: #c07f1f; font-variant-numeric: tabular-nums; } /* 等宽数字让倒计时变化时无需重新分配列宽。 */
</style> <!-- 时段样式结束。 -->

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .period-cell { color: var(--abgi-text, #f5f5f7); }
html[data-theme="dark"] .period-cell small { color: var(--abgi-text-secondary, #a1a1a6); }
html[data-theme="dark"] .period-cell .chip { background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78)); border-color: var(--abgi-border, rgba(255, 255, 255, 0.14)); color: var(--abgi-text, #f5f5f7); }
html[data-theme="dark"] .period-cell .chip-ready { color: var(--abgi-success, #30d158); }
html[data-theme="dark"] .period-cell :is(.chip-cooling, .countdown) { color: var(--abgi-warning, #ff9f0a); }
html[data-theme="dark"] .period-cell .chip-unrecorded { color: var(--abgi-text-secondary, #a1a1a6); }
html[data-theme="dark"] .period-cell .chip-invalid { color: #ff375f; }

/* 状态标签保留语义文字色，边框统一使用蓝色细线。 */
html[data-theme="dark"] .period-cell .chip { border-color: var(--abgi-border, rgba(255, 255, 255, 0.14)); }
</style>
