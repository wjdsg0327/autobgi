<template>
  <section class="bgi-target" aria-label="本次 BGI 任务">
    <div class="target-row">
      <div><span class="caption">{{ programType(program) }} · 默认任务</span><strong>{{ programTarget(program) }}</strong></div>
      <a-button v-if="editable" type="link" size="small" :disabled="disabled" :aria-expanded="editing"
        @click="editing = !editing">{{ editing ? '使用默认任务' : '仅本次更改' }}</a-button>
    </div>
    <a-form v-if="editing" :model="target" layout="vertical">
      <BGITargetFields :kind="program.kind" v-model:one-dragon-name="target.oneDragonName"
        v-model:group-names="target.groupNames" :disabled="disabled" />
    </a-form>
  </section>
</template>

<script setup>
import { reactive, ref, watch } from 'vue'
import BGITargetFields from './BGITargetFields.vue'
import { programTarget, programType } from '@/composables/useSessionPrograms'
const props = defineProps({ program: { type: Object, required: true }, editable: Boolean, disabled: Boolean })
const editing = ref(false)
const target = reactive({ oneDragonName: '', groupNames: [] })
watch(() => props.program, program => {
  editing.value = false
  target.oneDragonName = program.oneDragonName || ''
  target.groupNames = [...(program.groupNames || [])]
}, { immediate: true })
function runOverrides() {
  if (!props.editable || !editing.value) return {}
  if (props.program.kind === 'bgiGroups') {
    const groups = target.groupNames.map(name => name.trim()).filter(Boolean)
    if (!groups.length) throw new Error('请至少选择一个配置组')
    return { overrideGroupNames: groups }
  }
  const name = target.oneDragonName.trim()
  if (!name) throw new Error('请选择或输入一条龙名称')
  return { overrideTargetName: name }
}
defineExpose({ runOverrides })
</script>

<style scoped>
.bgi-target { border-left: 3px solid #3564df; padding: 4px 0 4px 12px; }
.target-row { display: flex; justify-content: space-between; gap: 8px; align-items: center; flex-wrap: wrap; }
.caption, strong { display: block; }
.caption { color: #637188; font-size: 12px; }
strong { color: #24354c; overflow-wrap: anywhere; }
.bgi-target .ant-form { margin-top: 12px; }
.bgi-target :deep(.ant-form-item) { margin: 0; }
</style>

<style>
/* 任务摘要沿用望月冷蓝边框与文字，不改变编辑入口与字段排列。 */
html[data-theme="dark"] .bgi-target {
  color: var(--abgi-text, #e3e9f6);
  border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14));
}
html[data-theme="dark"] .bgi-target .caption {
  color: var(--abgi-text-secondary, #93a2c3);
}
html[data-theme="dark"] .bgi-target strong {
  color: var(--abgi-text, #e3e9f6);
}
</style>
