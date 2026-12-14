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
/* 望月错误页：玻璃卡片与深海背景仅在暗黑模式生效。 */
html[data-theme="dark"] .error-container { background: var(--abgi-bg-gradient, #141c30); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .error-container .error-card {
  background: var(--abgi-surface, rgba(34, 48, 82, 0.52)) !important;
  border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)) !important;
  backdrop-filter: blur(12px);
  box-shadow: var(--abgi-shadow) !important;
}
html[data-theme="dark"] .error-container .error-details { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .error-container :is(.ant-result-title, .ant-collapse-header, .ant-collapse-content) { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .error-container .ant-result-subtitle { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .error-container :is(.ant-collapse, .ant-collapse-content, .ant-collapse-item) { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
/* 返回按钮使用星海蓝强调，悬停保持可辨识的冷蓝边缘。 */
html[data-theme="dark"] .error-container .ant-btn-primary { color: var(--abgi-text, #e3e9f6); background: var(--abgi-accent, #1668dc) !important; border-color: var(--abgi-accent, #1668dc) !important; }
html[data-theme="dark"] .error-container .ant-btn-primary:hover { background: var(--abgi-accent, #1668dc) !important; border-color: var(--abgi-accent-text, #7fb2ff) !important; box-shadow: 0 0 0 2px var(--abgi-accent-soft, rgba(22, 104, 220, 0.22)); }
</style>
