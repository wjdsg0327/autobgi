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
  --abgi-bg: #0b0c10;
  --abgi-bg-gradient: radial-gradient(ellipse at 12% 0%, rgba(10, 132, 255, 0.12), transparent 60%),
    linear-gradient(160deg, #12141b, #0b0c10 72%);
  --abgi-surface: rgba(28, 28, 30, 0.72);
  --abgi-surface-solid: #1c1c1e;
  --abgi-surface-2: rgba(44, 44, 46, 0.8);
  --abgi-surface-hover: rgba(255, 255, 255, 0.09);
  --abgi-field: rgba(18, 18, 20, 0.78);
  --abgi-field-border: rgba(255, 255, 255, 0.2);
  --abgi-border: rgba(255, 255, 255, 0.14);
  --abgi-border-strong: rgba(255, 255, 255, 0.26);
  --abgi-separator: rgba(255, 255, 255, 0.1);
  --abgi-text: #f5f5f7;
  --abgi-text-secondary: #a1a1a6;
  --abgi-text-muted: #8e8e93;
  --abgi-accent: #0a84ff;
  --abgi-accent-text: #64b5ff;
  --abgi-accent-soft: rgba(10, 132, 255, 0.18);
  --abgi-success: #30d158;
  --abgi-warning: #ff9f0a;
  --abgi-danger: #ff453a;
  --abgi-glass-highlight: inset 0 1px 0 rgba(255, 255, 255, 0.1);
  --abgi-shadow: var(--abgi-glass-highlight), 0 10px 30px rgba(0, 0, 0, 0.32);
  --abgi-shadow-elevated: var(--abgi-glass-highlight), 0 20px 50px rgba(0, 0, 0, 0.48);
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
