<template>
  <!-- 配置组页面统一由工作区面板承载列表与编辑交互。 -->
  <div class="list-groups-page">
    <GroupWorkspacePanel />
  </div>
</template>

<script setup>
// 页面仅注册工作区面板，状态和操作由面板内部管理。
import GroupWorkspacePanel from '@/components/list-groups/GroupWorkspacePanel.vue'
</script>

<style scoped>
/* 保留页面的最小高度，具体布局与主题由工作区面板负责。 */
.list-groups-page { min-height: 100vh; }
</style>
