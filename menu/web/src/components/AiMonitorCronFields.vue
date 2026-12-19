<template>
  <!-- 每条监控任务独立填写模型配置，通知使用系统中已配置的渠道。 -->
  <div class="monitor-fields">
    <label>API 地址
      <a-input v-model:value="draft.baseUrl" placeholder="https://example.com/v1" />
    </label>
    <label>视觉模型
      <a-input v-model:value="draft.model" placeholder="输入支持图片识别的模型名称" />
    </label>
    <label>思考模式
      <a-select v-model:value="draft.thinkingMode" :options="aiMonitorThinkingOptions" aria-label="思考模式" />
    </label>
    <!-- 使用普通密码输入框，避免出现明文查看按钮。 -->
    <label>API Key
      <a-input v-model:value="draft.apiKey" type="password" autocomplete="new-password"
        :placeholder="canKeepAiMonitorKey(draft, saved) ? '已配置，留空保留原密钥' : '请输入此 API 地址的密钥'" />
    </label>
    <small>发现异常时先发送原神窗口截图，复查确认恢复后再发送一张。正常巡检发送一张当前游戏截图。原神未运行时只发送一张主屏桌面截图。适龄提示的“确认”和启动门的“点击进入”每轮各最多点击一次。</small>
    <!-- 说明任务备注会传给视觉模型，同时明确字数与安全边界。 -->
    <small>任务下方的「备注」会作为 AI 监控的补充嘱托传给视觉模型（最多 500 字）；填写备注后允许按备注执行额外点击或按键，但仍会拦截充值、付费、消耗原石等高风险操作，且仅识别原神游戏窗口内的画面。</small>
  </div>
</template>

<script setup>
import { canKeepAiMonitorKey, aiMonitorThinkingOptions } from '@/utils/aiMonitorCron.mjs'

// 草稿由值班表统一保存和清理，已保存的配置只包含公开信息。
defineProps({
  draft: { type: Object, required: true },
  saved: Object
})
</script>

<style scoped>
/* 与值班表其他专用配置表单保持相同的纵向间距。 */
.monitor-fields, label { display: grid; gap: 6px; }
.monitor-fields { gap: 12px; }
small { color: #8c6a79; line-height: 1.5; }
</style>

<style>
/* 深色玻璃表单使用蓝色文字与深色输入底，保留原有字段布局。 */
html[data-theme="dark"] .monitor-fields {
  color: var(--abgi-text, #f1f5f9);
  color-scheme: dark;
}
html[data-theme="dark"] .monitor-fields small {
  color: var(--abgi-text-secondary, #94a3b8);
}
html[data-theme="dark"] .monitor-fields :is(.ant-input, .ant-input-affix-wrapper, .ant-select-selector) {
  background: var(--abgi-field, rgba(15, 23, 42, 0.72)) !important;
  border-color: var(--abgi-field-border, rgba(255, 255, 255, 0.16)) !important;
  color: var(--abgi-text, #f1f5f9) !important;
}
html[data-theme="dark"] .monitor-fields :is(.ant-select-selection-item, .ant-select-arrow) {
  color: var(--abgi-text, #f1f5f9);
}
html[data-theme="dark"] .monitor-fields input::placeholder,
html[data-theme="dark"] .monitor-fields .ant-select-selection-placeholder {
  color: var(--abgi-text-muted, #64748b) !important;
}
/* 蓝色焦点沿用控件交互，仅更新输入区域的强调色。 */
html[data-theme="dark"] .monitor-fields :is(.ant-input:hover, .ant-input:focus, .ant-input-affix-wrapper-focused, .ant-select-focused .ant-select-selector) {
  border-color: var(--abgi-accent, #3b82f6) !important;
}
</style>
