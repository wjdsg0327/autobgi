<template>
  <section class="combat-empty-guide" aria-labelledby="combat-empty-guide-title">
    <h2 id="combat-empty-guide-title">快速起稿</h2>
    <form class="combat-guide-form" @submit.prevent="generate">
      <a-input v-model:value="instruction" aria-label="策略描述" :maxlength="6000" placeholder="例如：为当前队伍编排一轮短循环，优先使用战技" />
      <a-button type="primary" html-type="submit" :disabled="!instruction.trim()">立即生成</a-button>
    </form>
    <div class="combat-guide-links">
      <a-button type="link" size="small" @click="$emit('new-json')">新建空白 JSON</a-button>
      <a-button type="link" size="small" @click="$emit('new-txt')">新建 TXT</a-button>
      <a-button type="link" size="small" @click="$emit('import-file')">导入文件</a-button>
    </div>
  </section>
</template>

<script setup>
// 快速起稿只收集一句描述，文件切换和 AI 请求由工作台处理。
import { ref } from 'vue'
const emit = defineEmits(['generate', 'new-json', 'new-txt', 'import-file'])
const instruction = ref('')
function generate() { if (instruction.value.trim()) emit('generate', instruction.value.trim()) }
</script>

<style scoped>
/* 主输入与轻量文件入口保持清晰的层级。 */
.combat-empty-guide { max-width: 700px; margin: clamp(36px, 8vh, 105px) auto; padding: 0 clamp(16px, 4vw, 36px); }
.combat-empty-guide h2 { margin: 0 0 14px; color: inherit; font-size: 22px; }
.combat-guide-form, .combat-guide-links { display: flex; align-items: center; gap: 8px; }
.combat-guide-form :deep(.ant-input) { min-width: 0; }
.combat-guide-links { margin-top: 10px; flex-wrap: wrap; }
.combat-guide-links :deep(.ant-btn) { padding-inline: 5px; }
</style>

<style>
html[data-theme="dark"] .combat-empty-guide h2 { color: #e2e8f0 !important; }
html[data-theme="dark"] .combat-guide-links .ant-btn-link { color: #93c5fd !important; }
html[data-theme="dark"] .combat-guide-links .ant-btn-link:hover { color: #bfdbfe !important; }
</style>
