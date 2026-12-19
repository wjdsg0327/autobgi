<template>
  <!-- 当前值与目标值并排填写，突破只在临界等级出现，不展示内部阶段编号。 -->
  <article class="script-character-target">
    <div class="character-target-title">
      <strong>{{ modelValue.name }}</strong>
      <a-select :value="undefined" :options="presets" placeholder="常用目标" :aria-label="`${modelValue.name}常用目标`" @change="applyPreset" />
      <a-button type="text" danger @click="$emit('remove')">移除</a-button>
    </div>
    <div v-for="current in [true, false]" :key="String(current)" class="character-target-line">
      <span>{{ current ? (currentReadonly ? '面板' : '当前') : '目标' }}</span>
      <label>等级<a-input-number :value="current ? modelValue.currentLevel : modelValue.level" :disabled="current && currentReadonly" :min="1" :max="90" :precision="0" :aria-label="`${modelValue.name}${current ? '当前' : '目标'}等级`" @change="changeLevel(current, $event)" /></label>
      <label v-for="(label, index) in ['普攻', '战技', '爆发']" :key="label">{{ label }}<a-input-number :value="(current ? modelValue.currentTalents : modelValue.talents)[index]" :disabled="current && currentReadonly" :min="1" :max="talentCap(current)" :precision="0" :aria-label="`${modelValue.name}${current ? '当前' : '目标'}${label}`" @change="changeTalent(current, index, $event)" /></label>
      <label v-if="isBoundary(current)" class="character-breakthrough"><a-checkbox :checked="isAscended(current)" :disabled="current && currentReadonly && ascensionReadonly" @change="changeAscension(current, $event.target.checked)">已突破</a-checkbox><small>{{ current && currentReadonly && !ascensionReadonly ? '面板未提供，请确认' : '例如 80/90 勾选' }}</small></label>
    </div>
  </article>
</template>

<script setup>
import { ascensionBounds } from '@/utils/cultivation.mjs'

// 所有更新整体返回，弹窗取消不会改变主表单中已生成的角色和材料。
// 面板当前等级与天赋只读，突破信息缺失时仍允许用户补充临界状态。
const props = defineProps({ modelValue: { type: Object, required: true }, currentReadonly: Boolean, ascensionReadonly: Boolean })
const emit = defineEmits(['update:modelValue', 'remove'])
const caps = [1, 1, 2, 4, 6, 8, 10]
const presets = [{ value: '80', label: '80级 · 8/8/8' }, { value: '99', label: '90级 · 9/9/9' }, { value: '100', label: '90级 · 10/10/10' }]
const fields = (current) => current ? ['currentLevel', 'currentAscension', 'currentTalents'] : ['level', 'ascension', 'talents']
const talentCap = (current) => caps[props.modelValue[fields(current)[1]]] || 1
const isBoundary = (current) => { const [low, high] = ascensionBounds(props.modelValue[fields(current)[0]]); return low !== high }
const isAscended = (current) => props.modelValue[fields(current)[1]] === ascensionBounds(props.modelValue[fields(current)[0]])[1]
const patch = (value) => emit('update:modelValue', { ...props.modelValue, ...value })

// 等级和突破变化时同时限制天赋上限，防止产生脚本无法计算的状态组合。
const changeLevel = (current, value) => {
  const [levelKey, ascensionKey, talentsKey] = fields(current)
  const level = Math.max(1, Math.min(90, Number(value) || 1))
  const [low, high] = ascensionBounds(level)
  const ascension = Math.max(low, Math.min(high, props.modelValue[ascensionKey]))
  patch({ [levelKey]: level, [ascensionKey]: ascension, [talentsKey]: props.modelValue[talentsKey].map((item) => Math.min(item, caps[ascension])) })
}
const changeAscension = (current, checked) => {
  const [levelKey, ascensionKey, talentsKey] = fields(current)
  const bounds = ascensionBounds(props.modelValue[levelKey])
  const ascension = bounds[checked ? 1 : 0]
  // 手动确认突破不能改写已从面板读取的天赋，矛盾状态由计算校验提示。
  patch({ [ascensionKey]: ascension, ...(!current || !props.currentReadonly ? { [talentsKey]: props.modelValue[talentsKey].map((item) => Math.min(item, caps[ascension])) } : {}) })
}
const changeTalent = (current, index, value) => {
  const key = fields(current)[2]
  const talents = [...props.modelValue[key]]
  talents[index] = Math.max(1, Math.min(talentCap(current), Number(value) || 1))
  patch({ [key]: talents })
}
const applyPreset = (value) => patch(value === '80'
  ? { level: 80, ascension: 5, talents: [8, 8, 8] }
  : { level: 90, ascension: 6, talents: value === '99' ? [9, 9, 9] : [10, 10, 10] })
</script>

<style scoped>
/* 沿用原页面的浅粉背景与白色圆角，手机每行允许自然换行。 */
.script-character-target{padding:16px;border:1px solid var(--cult-line);border-radius:14px;background:#fffafb}
.character-target-title{display:flex;align-items:center;gap:10px;margin-bottom:14px}
.character-target-title strong{margin-right:auto;font-size:15px}
.character-target-title .ant-select{width:172px}
.character-target-line{display:grid;grid-template-columns:36px repeat(4,minmax(66px,1fr)) minmax(105px,1.1fr);align-items:end;gap:10px;margin-top:12px}
.character-target-line>span{align-self:center;font-size:12px;color:var(--cult-muted)}
.character-target-line>label{display:grid;gap:5px;font-size:11px;color:var(--cult-muted)}
.character-target-line .ant-input-number{width:100%}
.character-target-line .character-breakthrough{align-self:center;gap:2px}
.character-breakthrough small{font-size:10px;color:var(--cult-muted)}
@media(max-width:600px){.character-target-title{flex-wrap:wrap}.character-target-title .ant-select{width:160px}.character-target-line{grid-template-columns:28px repeat(2,minmax(0,1fr))}.character-target-line>span{grid-row:span 2}.character-breakthrough{grid-column:2/-1}}
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .script-character-target{
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  background:var(--abgi-surface, rgba(15, 23, 36, 0.88));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));color:var(--abgi-text, #f1f5f9);backdrop-filter:blur(20px) saturate(180%);box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30))
}
html[data-theme="dark"] .script-character-target :is(.character-target-line>span,.character-target-line>label,.character-breakthrough small){color:var(--abgi-text-secondary, #94a3b8)}

</style>
