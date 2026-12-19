<script setup lang="ts">
import { computed } from "vue";

// 中文注释：保留 LeiBox 原组件的三档语义，但用项目原生 Vue 控件避免引入 React 运行时。
type ReasoningSliderValue = "simple" | "medium" | "deep";
interface ReasoningEffortSliderOptions {
  value?: ReasoningSliderValue;
  disabled?: boolean;
  onValueChange?: (value: ReasoningSliderValue) => void;
}

const props = withDefaults(defineProps<{ options?: ReasoningEffortSliderOptions }>(), {
  options: () => ({}),
});

// 中文注释：标签和 range 数值保持稳定，外层组件负责把 simple、medium、deep 映射为业务等级。
const levels: Array<{ value: ReasoningSliderValue; label: string }> = [
  { value: "simple", label: "低" },
  { value: "medium", label: "中" },
  { value: "deep", label: "高" },
];
const activeValue = computed(() => props.options.value || "simple");
const activeIndex = computed(() => Math.max(0, levels.findIndex((item) => item.value === activeValue.value)));

// 中文注释：滑块变更通过 LeiBox 兼容回调返回，保持原有宿主接入方式不变。
const updateValue = (index: number) => {
  const next = levels[Math.min(levels.length - 1, Math.max(0, Math.round(index)))];
  if (next && !props.options.disabled) props.options.onValueChange?.(next.value);
};
</script>

<template>
  <!-- 中文注释：使用原生 range 提供键盘、触摸和无障碍支持，外观保持工作台的 Slate 灰蓝色阶。 -->
  <div class="leibox-reasoning-slider" :class="{ 'is-disabled': options.disabled }">
    <input
      class="leibox-reasoning-slider__input"
      type="range"
      min="0"
      max="2"
      step="1"
      :value="activeIndex"
      :disabled="options.disabled"
      aria-label="AI 思考等级"
      @input="updateValue(Number($event.target.value))"
    />
    <div class="leibox-reasoning-slider__labels" aria-hidden="true">
      <span v-for="(level, index) in levels" :key="level.value" :class="{ active: index === activeIndex }">{{ level.label }}</span>
    </div>
  </div>
</template>

<style scoped>
/* 中文注释：滑块只占一行，标签和轨道共享宽度，窄抽屉中不会产生横向溢出。 */
.leibox-reasoning-slider { display: grid; min-width: 0; width: 100%; gap: 3px; }
.leibox-reasoning-slider__input { width: 100%; min-width: 0; accent-color: #7aa2f7; cursor: pointer; }
.leibox-reasoning-slider__labels { display: flex; justify-content: space-between; color: #b8c0d4; font-size: 10px; line-height: 1.2; }
.leibox-reasoning-slider__labels .active { color: #edf1f7; font-weight: 800; }
.leibox-reasoning-slider.is-disabled { opacity: .58; }
</style>
