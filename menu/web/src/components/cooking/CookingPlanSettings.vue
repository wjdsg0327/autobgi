<template>
  <!-- 设置使用独立草稿，关闭、切账户或刷新前由父页面判断是否需要保留修改。 -->
  <a-modal :open="open" title="料理计划设置" :width="1080" :mask-closable="false" :closable="!saving" :keyboard="!saving" :footer="null" @cancel="$emit('close')">
    <div v-if="draft" class="cooking-settings">
      <a-alert v-if="error" type="error" show-icon :message="error" class="settings-alert" />
      <a-tabs v-model:active-key="activeTab">
        <a-tab-pane key="targets" tab="收集目标">
          <div class="settings-default"><label for="cooking-default-target">统一默认目标</label><a-input-number id="cooking-default-target" v-model:value="draft.defaultTarget" :min="1" :max="1000000" :precision="0" /><span>份 / 项；空计划默认启用美味、特色料理和药剂，已单独设置的目标不会被覆盖。</span></div>
          <div class="settings-toolbar"><a-input v-model:value="targetSearch" allow-clear placeholder="搜索料理、品质或角色" aria-label="搜索目标设置" /><a-select v-model:value="targetKind" :options="kindOptions" aria-label="筛选目标类型" /></div>
          <div class="settings-scroll"><table class="settings-table"><thead><tr><th>品项</th><th>启用</th><th>目标来源</th><th>目标数量</th></tr></thead><tbody>
            <tr v-for="item in pagedTargets" :key="item.key"><td><strong>{{ item.name }}</strong><small>{{ qualityLabels[item.quality] }}{{ item.character ? ` · ${item.character}` : '' }}</small></td><td><a-switch :checked="setting(item.key).enabled !== false" @change="value => updateTarget(item.key, 'enabled', value)" /></td><td><a-checkbox :checked="setting(item.key).target == null" @change="event => setInherited(item.key, event.target.checked)">继承默认</a-checkbox></td><td><a-input-number :value="setting(item.key).target ?? draft.defaultTarget" :disabled="setting(item.key).target == null" :min="1" :max="1000000" :precision="0" :aria-label="`${item.name} ${qualityLabels[item.quality]}目标`" @change="value => updateTarget(item.key, 'target', value)" /></td></tr>
          </tbody></table></div>
          <a-pagination v-model:current="targetPage" :page-size="15" :total="filteredTargets.length" :show-size-changer="false" size="small" class="settings-pagination" />
        </a-tab-pane>
        <a-tab-pane key="materials" tab="材料参考参数">
          <p class="settings-note">单价和日获取量仅用于估算。空白表示未配置，0 单价表示无需购买成本，0 日获取量表示当前不能补齐。</p>
          <a-input v-model:value="materialSearch" allow-clear placeholder="搜索食材" aria-label="搜索材料参数" class="settings-search" />
          <div class="settings-scroll"><table class="settings-table"><thead><tr><th>食材 / 来源</th><th>单价（摩拉）</th><th>每天获取量</th><th>获取方式</th><th>区域</th></tr></thead><tbody>
            <tr v-for="name in pagedMaterials" :key="name"><td><strong>{{ name }}</strong><small>{{ draft.materials[name].source || '用户填写' }}</small></td><td><a-input-number v-model:value="draft.materials[name].price" :min="0" :max="1000000000" :precision="2" :aria-label="`${name}单价`" placeholder="未配置" /></td><td><a-input-number v-model:value="draft.materials[name].daily" :min="0" :max="1000000000" :precision="6" :aria-label="`${name}每天获取量`" placeholder="未配置" /></td><td><a-input v-model:value="draft.materials[name].method" :aria-label="`${name}获取方式`" /></td><td><a-input v-model:value="draft.materials[name].region" :aria-label="`${name}区域`" /></td></tr>
          </tbody></table></div>
          <a-pagination v-model:current="materialPage" :page-size="12" :total="materialNames.length" :show-size-changer="false" size="small" class="settings-pagination" />
        </a-tab-pane>
        <a-tab-pane key="processing" tab="加工规则">
          <p class="settings-note">待核验规则保留直接缺口，停止向下折算。确认配方和产量后可选择“用户确认”；累计加工分钟不代表实际完工时间。</p>
          <a-select v-model:value="selectedRule" :options="ruleOptions" show-search option-filter-prop="label" placeholder="选择加工品" aria-label="选择加工规则" class="settings-search" />
          <div v-if="currentRule" class="rule-form">
            <div class="rule-grid"><label>规则状态<a-select v-model:value="currentRule.status" :options="statusOptions" aria-label="加工规则状态" /></label><label>每次产出<a-input-number v-model:value="currentRule.outputAmount" :min="1" :max="1000000" :precision="0" aria-label="加工每次产出" /></label><label>每次加工分钟<a-input-number v-model:value="currentRule.minutes" :min="0" :max="1000000000" :precision="2" placeholder="未配置" aria-label="每次加工分钟" /></label></div>
            <p class="settings-note">来源：{{ currentRule.source || '用户填写' }}</p>
            <div v-for="(part, index) in currentRule.ingredients" :key="index" class="ingredient-row"><a-select v-model:value="part.name" :options="ingredientOptions" show-search option-filter-prop="label" placeholder="原料名称" :aria-label="`第${index + 1}项加工原料`" /><a-input-number v-model:value="part.amount" :min="1" :max="1000000" :precision="0" :aria-label="`第${index + 1}项原料用量`" /><a-button :disabled="currentRule.ingredients.length <= 1" danger @click="currentRule.ingredients.splice(index, 1)">移除</a-button></div>
            <a-button @click="currentRule.ingredients.push({ name: '', amount: 1 })">添加原料</a-button>
            <label class="rule-note">说明<a-textarea v-model:value="currentRule.note" :rows="2" aria-label="加工规则说明" /></label>
          </div>
          <a-empty v-else description="暂无加工规则" />
        </a-tab-pane>
      </a-tabs>
      <div class="settings-footer"><span>保存后统一重新计算当前账户的计划。</span><a-button :disabled="saving" @click="$emit('close')">取消</a-button><a-button type="primary" :loading="saving" @click="submit">保存并重新计算</a-button></div>
    </div>
  </a-modal>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { message } from 'ant-design-vue'

// 所有编辑只发生在深拷贝草稿中，父页面的最后一次服务端结果保持不变。
const props = defineProps({ open: Boolean, plan: Object, items: { type: Array, default: () => [] }, saving: Boolean, error: String })
const emit = defineEmits(['close', 'save', 'dirty'])
const draft = ref(null)
const original = ref('')
const activeTab = ref('targets')
const targetSearch = ref('')
const targetKind = ref('all')
const targetPage = ref(1)
const materialSearch = ref('')
const materialPage = ref(1)
const selectedRule = ref('')
const qualityLabels = { strange: '奇怪', normal: '普通', delicious: '美味', special: '角色特色', potion: '精油 / 药剂' }
const kindOptions = [{ value: 'all', label: '全部品项' }, { value: 'normal', label: '普通料理' }, { value: 'special', label: '角色特色' }, { value: 'potion', label: '精油 / 药剂' }]
const statusOptions = [{ value: 'pending', label: '待核验（不折算）' }, { value: 'reference', label: '参考规则' }, { value: 'custom', label: '用户确认' }]

// 切换设置页时初始化草稿及分页，不能沿用上一账户的编辑内容。
watch(() => props.open, value => {
  if (!value || !props.plan) { emit('dirty', false); return }
  draft.value = JSON.parse(JSON.stringify(props.plan))
  original.value = JSON.stringify(draft.value)
  targetPage.value = 1
  materialPage.value = 1
  selectedRule.value = Object.keys(draft.value.processing || {})[0] || ''
})
watch(draft, value => emit('dirty', props.open && JSON.stringify(value) !== original.value), { deep: true })
watch([targetSearch, targetKind], () => { targetPage.value = 1 })
watch(materialSearch, () => { materialPage.value = 1 })

// 目标与参考参数分别分页，编辑约千项品质目标时不一次渲染全部控件。
const filteredTargets = computed(() => props.items.filter(item => (targetKind.value === 'all' || item.kind === targetKind.value) && `${item.name} ${item.character} ${qualityLabels[item.quality]}`.includes(targetSearch.value.trim())))
const pagedTargets = computed(() => filteredTargets.value.slice((targetPage.value - 1) * 15, targetPage.value * 15))
const materialNames = computed(() => Object.keys(draft.value?.materials || {}).filter(name => name.includes(materialSearch.value.trim())).sort((a, b) => a.localeCompare(b, 'zh-CN')))
const pagedMaterials = computed(() => materialNames.value.slice((materialPage.value - 1) * 12, materialPage.value * 12))
const ruleOptions = computed(() => Object.keys(draft.value?.processing || {}).map(name => ({ value: name, label: name })))
const currentRule = computed(() => draft.value?.processing?.[selectedRule.value] || null)
const ingredientOptions = computed(() => Object.keys(draft.value?.materials || {}).map(name => ({ value: name, label: name })))
// 未保存的品质开关读取服务端计算结果，确保默认关闭项在设置页仍显示为关闭。
const setting = key => {
  const configured = draft.value.targets[key]
  if (configured) return configured
  const item = props.items.find(row => row.key === key)
  return { target: null, enabled: item?.enabled ?? true }
}
const updateTarget = (key, field, value) => { draft.value.targets[key] = { ...setting(key), [field]: value } }
const setInherited = (key, checked) => updateTarget(key, 'target', checked ? null : draft.value.defaultTarget)

// 页面先检查基础输入，循环配方和并发版本冲突仍由服务端统一校验。
function submit() {
  if (!Number.isInteger(draft.value.defaultTarget) || draft.value.defaultTarget < 1) { message.warning('默认目标必须是正整数'); return }
  for (const [name, rule] of Object.entries(draft.value.processing || {})) {
    if (!Number.isInteger(rule.outputAmount) || rule.outputAmount < 1 || !rule.ingredients?.length || rule.ingredients.some(part => !part.name || !Number.isInteger(part.amount) || part.amount < 1)) { message.warning(`请检查 ${name} 的产量和原料用量`); return }
  }
  emit('save', JSON.parse(JSON.stringify(draft.value)))
}
</script>

<style scoped>
/* 设置弹窗与主表共用克制的表格配色，窄屏保留横向滚动。 */
.cooking-settings { color: #463743; }
.settings-alert { margin-bottom: 12px; }
.settings-default { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; padding: 14px; background: #faf5f8; border-radius: 10px; margin-bottom: 16px; }
.settings-default > span, .settings-note, .settings-footer > span { color: #8a7784; font-size: 12px; line-height: 1.8; }
.settings-toolbar { display: flex; gap: 12px; margin-bottom: 14px; }
.settings-toolbar .ant-input-affix-wrapper { max-width: 420px; }
.settings-toolbar .ant-select { width: 160px; }
.settings-search { width: 330px; max-width: 100%; margin-bottom: 14px; }
.settings-scroll { overflow-x: auto; max-height: 52vh; }
.settings-table { width: 100%; border-collapse: collapse; min-width: 700px; border: 0; color: #463743; }
.settings-table th { font-size: 12px; text-align: left; padding: 10px; background: #f9f4f7; border: 0; color: #8a7784; }
.settings-table td { padding: 10px; border: 0; border-bottom: 1px solid #eee5eb; background: white; }
.settings-table small { display: block; font-size: 11px; color: #8a7784; max-width: 220px; }
.settings-table strong { font-size: 13px; font-weight: 500; }
.settings-table .ant-input-number { width: 120px; }
.settings-table .ant-input { min-width: 100px; }
.settings-pagination { margin-top: 14px; text-align: right; }
.settings-footer { display: flex; align-items: center; gap: 10px; border-top: 1px solid #eee5eb; padding-top: 16px; margin-top: 18px; }
.settings-footer > span { flex: 1; }
.rule-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 18px; }
.rule-grid label { display: flex; flex-direction: column; gap: 8px; }
.rule-grid .ant-select, .rule-grid .ant-input-number { width: 100%; }
.ingredient-row { display: flex; gap: 10px; margin: 10px 0; align-items: center; }
.ingredient-row .ant-select { flex: 1; max-width: 360px; }
.rule-note { display: block; margin-top: 16px; }
.rule-note .ant-input { margin-top: 8px; }
@media (max-width: 600px) { .rule-grid { grid-template-columns: 1fr; } .settings-footer { flex-wrap: wrap; } .settings-footer > span { flex-basis: 100%; } }
</style>

<style>
/* 望月暗黑主题采用深海靛蓝配色，仅覆盖暗色模式。 */
html[data-theme="dark"] .cooking-settings,
html[data-theme="dark"] .cooking-settings .settings-table { color: var(--abgi-text, #e3e9f6); }
html[data-theme="dark"] .cooking-settings :is(.settings-default, .settings-table th) { background: var(--abgi-surface-2, rgba(24, 35, 62, 0.72)); }
html[data-theme="dark"] .cooking-settings .settings-table td { background: var(--abgi-surface, rgba(34, 48, 82, 0.52)); border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }
html[data-theme="dark"] .cooking-settings :is(.settings-default > span, .settings-note, .settings-footer > span, .settings-table th, .settings-table small) { color: var(--abgi-text-secondary, #93a2c3); }
html[data-theme="dark"] .cooking-settings .settings-footer { border-color: var(--abgi-border, rgba(160, 185, 235, 0.22)); }

/* 设置表随弹窗采用不透明深蓝表面，分隔线使用轻量冷蓝色。 */
html[data-theme="dark"] .cooking-settings .settings-table td { background: var(--abgi-surface-solid, #1b2540); border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
html[data-theme="dark"] .cooking-settings .settings-footer { border-color: var(--abgi-separator, rgba(160, 185, 235, 0.14)); }
</style>
