<!-- 复用绝区零账号与运行结束选项。 -->
<template> <!-- 声明可复用运行选项模板。 -->
  <div class="zzz-options"> <!-- 组合账号和关闭游戏控件。 -->
    <div class="zzz-option-field"> <!-- 展示可选的多账号配置。 -->
      <label>运行账号</label> <!-- 提供清晰的账号字段名称。 -->
      <a-select mode="multiple" :value="modelValue.instanceIds" :options="accountOptions" :disabled="disabled" :loading="loading" placeholder="留空：沿用官方一条龙账号配置" option-filter-prop="label" show-search allow-clear aria-label="运行账号" @update:value="updateIds" /> <!-- 通过实例编号选择多个账号。 -->
      <span class="zzz-help">留空时由官方配置决定运行账号；账号与任务请在官方程序中管理。</span> <!-- 解释留空行为及账号配置入口。 -->
    </div> <!-- 结束账号配置。 -->
    <div class="zzz-option-switch"> <!-- 将开关和说明放在同一行。 -->
      <a-switch :checked="modelValue.closeGame" :disabled="disabled" aria-label="流程结束后关闭游戏" @update:checked="updateCloseGame" /> <!-- 显式设置官方关闭游戏启动参数。 -->
      <span>流程结束后关闭游戏</span> <!-- 说明开关用途。 -->
    </div> <!-- 结束关闭游戏配置。 -->
  </div> <!-- 结束可复用运行选项。 -->
</template> <!-- 结束可复用运行选项模板。 -->
<!-- 使用受控模型避免异步刷新覆盖用户选择。 -->
<script setup> // 声明受控运行选项逻辑。
import { computed } from 'vue' // 根据账号列表计算选择项。
const props = defineProps({ modelValue: { type: Object, required: true }, instances: { type: Array, default: () => [] }, disabled: Boolean, loading: Boolean }) // 定义页面和定时任务共用的输入。
const emit = defineEmits(['update:modelValue']) // 仅通过模型更新事件写入父组件。
const accountOptions = computed(() => { // 为缺失账号保留明确的提示。
  const result = props.instances.map(instance => ({ value: instance.id, label: `${instance.name || `账号 ${instance.id}`}（${instance.id}）${instance.activeInOd ? ' · 官方已启用' : ''}` })) // 展示实例编号以区分同名账号。
  for (const id of props.modelValue.instanceIds) { // 遍历当前已经选中的账号。
    if (!result.some(item => item.value === id)) result.push({ value: id, label: `账号 ${id}（当前未检测到）`, disabled: true }) // 保留失效选择供用户删除。
  } // 结束失效账号检查。
  return result // 返回完整的账号选项。
}) // 结束账号列表计算。
const updateIds = value => emit('update:modelValue', { ...props.modelValue, instanceIds: value || [] }) // 保持关闭游戏选项不变。
const updateCloseGame = value => emit('update:modelValue', { ...props.modelValue, closeGame: value }) // 保持账号选择不变。
</script> <!-- 结束受控运行选项逻辑。 -->
<!-- 让运行选项在独立页及定时任务中保持一致。 -->
<style scoped> /* 声明运行选项局部样式。 */
.zzz-options { display: grid; gap: 18px; } /* 保持不同选项之间的距离。 */
.zzz-option-field { display: grid; gap: 8px; min-width: 0; } /* 让多账号选择器适应窄屏。 */
.zzz-option-field label { font-weight: 600; color: #3b3441; } /* 强调字段名称。 */
.zzz-help { color: #807581; font-size: 12px; line-height: 1.65; } /* 将辅助说明与主要选项区分。 */
.zzz-option-switch { display: flex; align-items: center; gap: 10px; color: #514855; } /* 对齐关闭游戏开关和文字。 */
</style> <!-- 结束运行选项局部样式。 -->

<style>
/* 深色玻璃运行选项统一使用蓝色文字与深色控件底色。 */
html[data-theme="dark"] .zzz-options,
html[data-theme="dark"] .zzz-options .zzz-option-field label,
html[data-theme="dark"] .zzz-options .zzz-option-switch {
  color: var(--abgi-text, #f5f5f7);
}
html[data-theme="dark"] .zzz-options .zzz-help {
  color: var(--abgi-text-secondary, #a1a1a6);
}
html[data-theme="dark"] .zzz-options .ant-select-selector {
  background: var(--abgi-field, rgba(44, 44, 46, 0.72)) !important;
  border-color: var(--abgi-field-border, rgba(255, 255, 255, 0.16)) !important;
  color: var(--abgi-text, #f5f5f7) !important;
}
/* 多选账号标签作为次级块显示，选中开关使用蓝色强调。 */
html[data-theme="dark"] .zzz-options .ant-select-selection-item {
  background: var(--abgi-surface-2, rgba(44, 44, 46, 0.78)) !important;
  border-color: var(--abgi-border, rgba(255, 255, 255, 0.14)) !important;
  color: var(--abgi-text, #f5f5f7) !important;
}
html[data-theme="dark"] .zzz-options .ant-switch-checked {
  background: var(--abgi-accent, #0a84ff);
}
html[data-theme="dark"] .zzz-options .ant-select-focused .ant-select-selector {
  border-color: var(--abgi-accent, #0a84ff) !important;
}
html[data-theme="dark"] .zzz-options :is(.ant-select-selection-placeholder, .ant-select-selection-item-remove, .ant-select-arrow) {
  color: var(--abgi-text-muted, #6e6e73) !important;
}
html[data-theme="dark"] .zzz-options .ant-select-clear {
  background: var(--abgi-field, rgba(44, 44, 46, 0.72));
  color: var(--abgi-text-secondary, #a1a1a6);
}
</style>
