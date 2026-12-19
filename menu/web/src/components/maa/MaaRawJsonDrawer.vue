<template>
  <a-drawer
    :open="open"
    title="Pipeline 原始 JSON"
    placement="right"
    width="min(720px, calc(100vw - 24px))"
    :destroy-on-close="true"
    @close="$emit('update:open', false)"
  >
    <div class="raw-json-editor">
      <a-alert
        type="info"
        show-icon
        message="这里直接编辑 Maa 原生 Pipeline。步骤名称保存在 attach.abgi 中，未知字段会原样保留。"
      />
      <a-textarea v-model:value="content" :disabled="locked" :rows="28" spellcheck="false" @input="error = ''" />
      <a-alert v-if="error" type="error" show-icon :message="error" />
    </div>
    <template #extra>
      <a-space>
        <a-button @click="formatJson"><FormatPainterOutlined /> 格式化</a-button>
        <a-button type="primary" :disabled="locked" @click="apply"><CheckOutlined /> 写入流程</a-button>
      </a-space>
    </template>
  </a-drawer>
</template>

<script setup>
import { ref, watch } from 'vue'
import { CheckOutlined, FormatPainterOutlined } from '@ant-design/icons-vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  json: { type: String, default: '{}' },
  locked: { type: Boolean, default: false }
})
const emit = defineEmits(['update:open', 'apply'])
const content = ref('{}')
const error = ref('')

const parse = () => {
  const value = JSON.parse(content.value)
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('Pipeline JSON 顶层必须是对象')
  return value
}
const formatJson = () => {
  try {
    content.value = JSON.stringify(parse(), null, 2)
    error.value = ''
  } catch (cause) {
    error.value = cause?.message || 'JSON 格式无效'
  }
}
const apply = () => {
  try {
    const value = parse()
    error.value = ''
    emit('apply', value)
    emit('update:open', false)
  } catch (cause) {
    error.value = cause?.message || 'JSON 格式无效'
  }
}

watch(() => props.open, (value) => {
  if (!value) return
  content.value = props.json || '{}'
  error.value = ''
})
</script>

<style scoped>
.raw-json-editor { display: grid; gap: 12px; }
.raw-json-editor :deep(textarea) { font-family: Consolas, monospace; font-size: 12px; line-height: 1.55; tab-size: 2; }
</style>

<style>
html[data-theme="dark"] .raw-json-editor {
  /* 暗色工作台变量与 AiTeamRecommend.vue 保持一致。 */
  --abgi-surface-solid: #111c2c;
  --abgi-field: rgba(15, 23, 42, 0.76);
  --abgi-field-border: rgba(148, 163, 184, 0.22);
  --abgi-text: #f1f5f9;
  --abgi-text-muted: #64748b;
}
/* 深色玻璃面板和蓝色高亮仅在 Apple 主题下生效。 */
html[data-theme="dark"] .raw-json-editor { color: var(--abgi-text); background: var(--abgi-surface-solid); }
html[data-theme="dark"] .raw-json-editor textarea { color: var(--abgi-text); border-color: var(--abgi-field-border); background: var(--abgi-field); }
html[data-theme="dark"] .raw-json-editor textarea::placeholder { color: var(--abgi-text-muted); }
</style>
