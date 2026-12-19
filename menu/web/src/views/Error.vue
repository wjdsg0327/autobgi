<template>
  <div class="error-container">
    <a-card class="error-card">
      <a-result
        status="error"
        title="出现了一些问题"
        sub-title="抱歉，页面遇到了错误。请稍后再试或联系管理员。"
      >
        <template #extra>
          <a-space>
            <a-button type="primary" @click="goHome">
              返回首页
            </a-button>
            <a-button @click="refreshPage">
              刷新页面
            </a-button>
          </a-space>
        </template>
      </a-result>

      <a-divider />

      <a-collapse v-if="errorDetails">
        <a-collapse-panel key="1" header="错误详情">
          <pre class="error-details">{{ errorDetails }}</pre>
        </a-collapse-panel>
      </a-collapse>
    </a-card>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'

const router = useRouter()
const route = useRoute()
const errorDetails = ref('')

const goHome = () => {
  router.push('/')
}

const refreshPage = () => {
  window.location.reload()
}

onMounted(() => {
  // 从路由参数获取错误详情
  if (route.query.error) {
    errorDetails.value = decodeURIComponent(route.query.error)
  }
})
</script>

<style scoped>
.error-container {
  padding: 20px;
  background: #ffeaf4;
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
}

.error-card {
  max-width: 600px;
  width: 100%;
  border-radius: 16px !important;
  box-shadow: 0 4px 12px rgba(255, 105, 180, 0.1) !important;
}

.error-details {
  background: #f8f9fa;
  padding: 12px;
  border-radius: 8px;
  font-size: 12px;
  white-space: pre-wrap;
  word-wrap: break-word;
}

:deep(.ant-result-title) {
  color: #ff5599;
}

:deep(.ant-btn-primary) {
  background: #ff99cc;
  border-color: #ff99cc;
}

:deep(.ant-btn-primary:hover) {
  background: #ff6699 !important;
  border-color: #ff6699 !important;
}
</style>

<style>
/* Apple 深色 Liquid Glass：页面挂载期间同步根背景与传送浮层。 */
html[data-theme="dark"]:has(.error-container) {
  color-scheme: dark;
  --abgi-bg: #090f1b;
  --abgi-bg-gradient: linear-gradient(145deg, rgba(15, 23, 36, 0.94), rgba(11, 18, 30, 0.86));
  --abgi-surface: rgba(15, 23, 36, 0.88);
  --abgi-surface-solid: #0f1724;
  --abgi-surface-2: rgba(15, 23, 42, 0.72);
  --abgi-surface-hover: rgba(37, 99, 235, 0.14);
  --abgi-field: rgba(15, 23, 42, 0.76);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-border: rgba(148, 163, 184, 0.16);
  --abgi-border-strong: rgba(148, 163, 184, 0.25);
  --abgi-separator: rgba(148, 163, 184, 0.16);
  --abgi-text: #f1f5f9;
  --abgi-text-secondary: #94a3b8;
  --abgi-text-muted: #64748b;
  --abgi-accent: #3b82f6;
  --abgi-accent-text: #60a5fa;
  --abgi-accent-soft: rgba(37, 99, 235, 0.14);
  --abgi-success: #4ade80;
  --abgi-warning: #fbbf24;
  --abgi-danger: #f87171;
  --abgi-glass-highlight: inset 0 1px 0 rgba(148, 163, 184, 0.08);
  --abgi-shadow: 0 12px 30px rgba(2, 8, 23, 0.18);
  --abgi-shadow-elevated: 0 20px 60px rgba(2, 8, 23, 0.30);
}
html[data-theme="dark"] .error-container { background: var(--abgi-bg-gradient); color: var(--abgi-text); }
html[data-theme="dark"] .error-container .error-card {
  background: var(--abgi-surface) !important;
  border-color: var(--abgi-border) !important;
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .error-container .error-details { background: var(--abgi-surface-2); color: var(--abgi-text); }
html[data-theme="dark"] .error-container :is(.ant-result-title, .ant-collapse-header, .ant-collapse-content) { color: var(--abgi-text); }
html[data-theme="dark"] .error-container .ant-result-subtitle { color: var(--abgi-text-secondary); }
html[data-theme="dark"] .error-container :is(.ant-collapse, .ant-collapse-content, .ant-collapse-item) { background: var(--abgi-surface-2); border-color: var(--abgi-separator); }
/* 返回按钮使用系统蓝强调，悬停保持可辨识的冷蓝边缘。 */
html[data-theme="dark"] .error-container .ant-btn-primary { color: var(--abgi-text); background: var(--abgi-accent) !important; border-color: var(--abgi-accent) !important; }
html[data-theme="dark"] .error-container .ant-btn-primary:hover { background: var(--abgi-accent) !important; border-color: var(--abgi-accent-text) !important; box-shadow: 0 0 0 2px var(--abgi-accent-soft); }
</style>
