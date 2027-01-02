<template>
  <a-config-provider :theme="antdThemeConfig" :locale="zhCN">
    <div class="abgi-root-container">
      <router-view />
      <QuickJumpModal />
      <!-- 仅为 Apple 主题提供背景位移贴图，不占布局空间。 -->
      <svg v-if="isDark" width="0" height="0" aria-hidden="true" focusable="false" style="position:fixed;width:0;height:0;overflow:hidden;pointer-events:none">
        <defs>
          <filter id="abgi-liquid-glass" x="-10%" y="-10%" width="120%" height="120%" color-interpolation-filters="sRGB">
            <feTurbulence type="fractalNoise" baseFrequency="0.012" numOctaves="2" seed="3" result="noise" />
            <feGaussianBlur in="noise" stdDeviation="2" result="lens" />
            <feDisplacementMap in="SourceGraphic" in2="lens" scale="10" xChannelSelector="R" yChannelSelector="G" />
          </filter>
        </defs>
      </svg>
    </div>
  </a-config-provider>
</template>

<script>
import { onMounted, onUnmounted } from 'vue'
import zhCN from 'ant-design-vue/es/locale/zh_CN'
import './styles/dark-theme.css'
import QuickJumpModal from '@/components/QuickJumpModal.vue'
import { unmountPointerTracker, useTheme } from '@/composables/useTheme'

export default {
  name: 'App',
  components: { QuickJumpModal },
  setup() {
    const { isDark, antdThemeConfig, initTheme } = useTheme()
    // 主题初始化时按需启用高光，根组件卸载时释放监听。
    onMounted(initTheme)
    onUnmounted(unmountPointerTracker)
    return {
      isDark,
      antdThemeConfig,
      zhCN
    }
  }
}
</script>

<style>
html, body {
  margin: 0;
  padding: 0;
  height: 100%;
  font-family: 'Comic Sans MS', 'PingFang SC', 'Microsoft YaHei UI', 'Segoe UI', sans-serif;
  background-color: #ffecf5;
  color: #ff6699;
  overflow-x: hidden;
  overflow-y: auto;
  background-image: url('data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 100 100"><circle cx="50" cy="50" r="5" fill="%23ffcce6" opacity="0.5"/></svg>');
}

.abgi-root-container {
  min-height: 100vh;
}

/* =========================== */
/* 日期选择器全局修复 - 最高优先级 */
/* =========================== */
.ant-picker-dropdown {
  z-index: 99999 !important;
}

.ant-picker-dropdown .ant-picker-panel-container {
  width: 280px !important;
  min-width: 280px !important;
}

.ant-picker-dropdown table {
  width: 100% !important;
  min-width: 100% !important;
  table-layout: fixed !important;
  border-collapse: separate !important;
  border-spacing: 0 !important;
}

.ant-picker-dropdown thead,
.ant-picker-dropdown tbody {
  width: 100% !important;
  display: table-row-group !important;
}

.ant-picker-dropdown tr {
  width: 100% !important;
  display: table-row !important;
}

.ant-picker-dropdown th,
.ant-picker-dropdown td {
  width: 14.285714% !important;
  min-width: 14.285714% !important;
  max-width: 14.285714% !important;
  display: table-cell !important;
  border: none !important;
  padding: 4px !important;
  margin: 0 !important;
  text-align: center !important;
  box-sizing: border-box !important;
}

.ant-picker-dropdown th {
  background-color: transparent !important;
}

.ant-picker-dropdown tr:nth-child(2n) {
  background-color: transparent !important;
}

/* =========================== */
/* Ant Design 表格修复 - 覆盖 markdown.css，深色配色交由 dark-theme.css */
/* =========================== */
.ant-table-wrapper table {
  border-collapse: separate !important;
  border-spacing: 0 !important;
}

.ant-table-wrapper th {
  border: none !important;
  padding: 12px 16px !important;
}

.ant-table-wrapper td {
  border: none !important;
  padding: 12px 16px !important;
}

.ant-table-wrapper tr {
  border: none !important;
}

:where(html:not([data-theme="dark"]) .ant-table-wrapper table) {
  border: 1px solid #f5c2d7 !important;
  border-radius: 10px !important;
  overflow: hidden !important;
}

:where(html:not([data-theme="dark"]) .ant-table-wrapper th) {
  border-bottom: 2px solid #f5bfd6 !important;
  background: linear-gradient(180deg, #ffe6f1 0%, #ffd9ea 100%) !important;
  color: #7a3652 !important;
  font-weight: 600 !important;
}

:where(html:not([data-theme="dark"]) .ant-table-wrapper td) {
  border-bottom: 1px solid #fae1ec !important;
  background: rgba(255, 255, 255, 0.9) !important;
  color: #4a2c3a !important;
}

:where(html:not([data-theme="dark"]) .ant-table-wrapper tbody tr:nth-child(2n) td) {
  background: rgba(255, 245, 250, 0.92) !important;
}

:where(html:not([data-theme="dark"]) .ant-table-wrapper tbody tr:hover td) {
  background: #ffeef6 !important;
}

</style>
