<template>
  <!-- 两页复用同一目标编辑器，临界等级显式显示当前突破选择。 -->
  <section class="cultivation-target-editor">
    <div class="target-editor-head">
      <strong>{{ modelValue.name }}</strong>
      <span>当前 Lv.{{ currentLevel }} · {{ currentTalents.join('/') }}</span>
      <a-select aria-label="应用培养目标预设" placeholder="目标预设" :value="undefined" :options="presets" @change="applyPreset" />
    </div>
    <div class="target-editor-fields">
      <label>目标等级<a-input-number :value="modelValue.level" :min="1" :max="90" @change="changeLevel" /></label>
      <label>目标突破<a-select :value="modelValue.ascension" :options="targetAscensions" @change="changeAscension" /></label>
      <label v-for="(label, index) in ['普攻 A', '战技 E', '爆发 Q']" :key="label">
        {{ label }}<a-input-number :value="modelValue.talents[index]" :min="1" :max="talentCap" @change="changeTalent(index, $event)" />
      </label>
      <label>当前突破<a-select :value="modelValue.currentAscension" :options="currentAscensions" @change="patch({ currentAscension: $event })" /></label>
    </div>
    <small v-if="currentAscensions.length > 1">当前处于突破临界等级，请确认“当前突破”：例如 80/80 为阶段 5，80/90 为阶段 6。</small>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { ascensionBounds } from '@/utils/cultivation.mjs'

// 编辑器通过整体替换目标对象发出修改，避免直接修改父组件或兄弟角色的数据。
const props = defineProps({
  modelValue: { type: Object, required: true },
  currentLevel: { type: Number, default: 1 },
  currentTalents: { type: Array, default: () => [1, 1, 1] }
})
const emit = defineEmits(['update:modelValue'])
const caps = [1, 1, 2, 4, 6, 8, 10]
const presets = [
  { value: '70', label: '70级 · 1/6/6' },
  { value: '80', label: '80级 · 1/8/8' },
  { value: '80+', label: '80突破 · 1/9/9' },
  { value: '90', label: '90级 · 10/10/10' }
]
const stageOptions = (level) => {
  const [minimum, maximum] = ascensionBounds(level)
  return Array.from({ length: maximum - minimum + 1 }, (_, index) => ({ value: minimum + index, label: `阶段 ${minimum + index}` }))
}
const targetAscensions = computed(() => stageOptions(props.modelValue.level))
const currentAscensions = computed(() => stageOptions(props.currentLevel))
const talentCap = computed(() => caps[props.modelValue.ascension] || 1)
const patch = (value) => emit('update:modelValue', { ...props.modelValue, ...value })

// 降低突破阶段时同步收紧天赋上限，避免产生无法保存的目标组合。
const changeAscension = (ascension) => patch({ ascension, talents: props.modelValue.talents.map((value) => Math.min(value, caps[ascension])) })
const changeLevel = (value) => {
  const level = Number(value) || 1
  const [minimum, maximum] = ascensionBounds(level)
  const ascension = Math.max(minimum, Math.min(maximum, props.modelValue.ascension))
  patch({ level, ascension, talents: props.modelValue.talents.map((talent) => Math.min(talent, caps[ascension])) })
}
const changeTalent = (index, value) => {
  const talents = [...props.modelValue.talents]
  talents[index] = Number(value) || 1
  patch({ talents })
}
const applyPreset = (value) => {
  const preset = value === '70' ? { level: 70, ascension: 4, talents: [1, 6, 6] }
    : value === '80' ? { level: 80, ascension: 5, talents: [1, 8, 8] }
      : value === '80+' ? { level: 80, ascension: 6, talents: [1, 9, 9] }
        : { level: 90, ascension: 6, talents: [10, 10, 10] }
  patch(preset)
}
</script>

<style scoped>
/* 目标编辑沿用原有浅粉卡片与圆角，手机端字段自然换行。 */
.cultivation-target-editor{min-width:0;border:1px solid var(--cult-line,#f0dbe3);border-radius:14px;padding:14px;background:#fffafb;color:var(--cult-text,#5f3d4c)}
.target-editor-head{display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin-bottom:12px}
.target-editor-head>strong{color:var(--cult-text,#5f3d4c)}
.target-editor-head>span,small{color:var(--cult-muted,#8a6a78);font-size:12px}
.target-editor-head>.ant-select{margin-left:auto;width:180px}
.target-editor-fields{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:12px}
label{display:flex;min-width:0;flex-direction:column;gap:6px;color:#7d5b69;font-size:12px}
label>.ant-input-number,label>.ant-select{width:100%}
small{display:block;margin-top:10px;line-height:1.6}
@media(max-width:680px){.target-editor-fields{grid-template-columns:repeat(3,minmax(0,1fr))}.target-editor-head>.ant-select{margin-left:0;width:100%}}
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .cultivation-target-editor{
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  background:var(--abgi-surface, rgba(15, 23, 36, 0.88));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));color:var(--abgi-text, #f1f5f9);backdrop-filter:blur(20px) saturate(180%);box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30))
}
html[data-theme="dark"] .cultivation-target-editor .target-editor-head>strong{color:var(--abgi-text, #f1f5f9)}
html[data-theme="dark"] .cultivation-target-editor :is(.target-editor-head>span,small,label){color:var(--abgi-text-secondary, #94a3b8)}

</style>
