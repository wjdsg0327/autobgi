<template>
  <!-- 预算只显示同一面板和扫描账户的共享库存，明确区分独立满足与同时满足。 -->
  <section class="cult-budget">
    <div class="budget-heading">
      <div><strong>共享材料预算</strong><p>按优先级分配库存；数字越小越优先，同优先级按计划创建顺序分配。</p></div>
      <a-button v-if="loading" @click="$emit('cancel')">取消计算</a-button>
      <a-button v-else :disabled="disabled" @click="$emit('calculate')">{{ data ? '重新计算' : '计算材料预算' }}</a-button>
    </div>
    <a-alert v-if="error" type="error" show-icon :message="error" />
    <a-alert v-if="stale && data" type="warning" show-icon message="计划、目标或账号已变化，以下为上次预算，请重新计算。" />
    <div v-if="loading" class="budget-loading"><a-spin /><span>正在读取培养需求并分配库存，首次获取资料可能较慢…</span></div>
    <template v-if="data">
      <div class="budget-source">
        <span>面板 {{ data.uid }} · {{ data.region }}</span>
        <span>面板更新 {{ formatCultivationTime(data.panelUpdatedAt) }}</span>
        <span>扫描账户 {{ data.bagAccount || '未命名账户（根目录）' }}</span>
        <span>扫描时间 {{ data.bagUpdatedAt || '未知' }}</span>
      </div>
      <a-alert v-if="!data.complete" type="warning" show-icon message="部分需求读取失败，预算尚不完整，不能据此判断全部材料已齐。">
        <template #description><div v-for="item in data.errors" :key="item">{{ item }}</div></template>
      </a-alert>
      <div class="budget-summary">
        <strong>材料齐备 {{ completeTypes }} / {{ data.materials.length }} 类</strong>
        <span>{{ data.complete ? data.simultaneouslyReady ? '所选计划可同时满足' : '所选计划仍有材料缺口' : '需要重试失败项目' }}</span>
        <label><a-checkbox v-model:checked="missingOnly" /> 只看缺少材料</label>
        <a-select v-model:value="category" aria-label="筛选材料类别" :options="categoryOptions" />
      </div>
      <div class="budget-materials">
        <article v-for="material in filteredMaterials" :key="material.id" class="budget-material">
          <div class="material-name">
            <img v-if="material.icon" :src="material.icon" :alt="material.name" loading="lazy" @error="$event.target.style.display = 'none'" />
            <div><strong>{{ material.name }}</strong><small>{{ material.category }}</small></div>
          </div>
          <div><span>需要</span><strong>{{ amount(material.required) }}</strong></div>
          <div><span>库存</span><strong>{{ amount(material.owned) }}</strong></div>
          <div><span>已分配</span><strong>{{ amount(material.allocated) }}</strong></div>
          <div :class="{ 'material-missing': material.missing > 0 }"><span>缺少</span><strong>{{ amount(material.missing) }}</strong></div>
          <details>
            <summary>分配去向 · {{ material.consumers.length }}</summary>
            <div v-for="(consumer, index) in material.consumers" :key="index" class="consumer-row">
              <span>{{ consumer.planName }} / {{ consumer.character }}</span>
              <span>需要 {{ amount(consumer.required) }} · 分配 {{ amount(consumer.allocated) }} · 缺 {{ amount(consumer.missing) }}</span>
            </div>
          </details>
        </article>
      </div>
      <a-empty v-if="!filteredMaterials.length" :description="!data.complete ? '需求尚未完整读取，请重试计算' : data.materials.length ? '当前筛选没有材料' : data.plans.length ? '所选计划已达到目标，暂无材料需求' : '当前账号与扫描账户下没有活动计划'" />
      <div class="budget-plans">
        <details v-for="plan in data.plans" :key="plan.id">
          <summary>{{ plan.name }} · 优先级 {{ plan.priority }} · {{ plan.allocatedReady ? '分配后可满足' : '分配后仍有缺口' }}</summary>
          <div v-for="character in plan.characters" :key="character.name" class="character-budget">
            <strong>{{ character.name }}</strong><span>{{ cultivationTargetText(character.target) }}</span>
            <span>{{ character.reached ? '目标已达成' : character.standaloneReady ? '单独培养材料足够' : '单独培养仍有缺口' }}</span>
            <span>{{ character.reached ? '无需继续准备' : character.allocatedReady ? '共享分配后材料足够' : '共享分配后仍缺材料' }}</span>
          </div>
        </details>
      </div>
    </template>
    <p v-else-if="!loading" class="budget-empty">选择扫描账户后，可计算勾选计划；未勾选时计算当前账号全部活动计划。编辑中的草稿会替换原计划一起计算。</p>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { cultivationTargetText, formatCultivationTime } from '@/utils/cultivation.mjs'

// 只做展示与筛选，库存分配由服务端统一完成。
const props = defineProps({
  data: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  stale: { type: Boolean, default: false },
  error: { type: String, default: '' }
})
defineEmits(['calculate', 'cancel'])
const missingOnly = ref(false)
const category = ref('全部')
const amount = (value) => Number(value || 0).toLocaleString('zh-CN')
const categoryOptions = computed(() => ['全部', ...new Set((props.data?.materials || []).map((item) => item.category))].map((value) => ({ value, label: value })))
const filteredMaterials = computed(() => (props.data?.materials || []).filter((material) => (!missingOnly.value || material.missing > 0) && (category.value === '全部' || material.category === category.value)))
const completeTypes = computed(() => (props.data?.materials || []).filter((material) => material.missing <= 0).length)
</script>

<style scoped>
/* 共享预算延续原页的粉白卡片，材料数值仍保持清晰的逐项对照。 */
.cult-budget{min-width:0;border:1px solid var(--cult-line,#f0dbe3);border-radius:14px;padding:16px;display:grid;gap:14px;background:#fffdfd;color:var(--cult-text,#5f3d4c)}
.budget-heading{display:flex;align-items:center;justify-content:space-between;gap:16px}
.budget-heading p,.budget-empty{margin:5px 0 0;color:var(--cult-muted,#8a6a78);font-size:12px;line-height:1.7}
.budget-loading,.budget-source,.budget-summary{display:flex;align-items:center;gap:14px;flex-wrap:wrap}
.budget-loading{padding:16px 0}
.budget-source{font-size:12px;color:var(--cult-muted,#8a6a78);overflow-wrap:anywhere}
.budget-summary{padding:12px;border:1px solid var(--cult-line,#f0dbe3);border-radius:10px;background:#fffafb}
.budget-summary>.ant-select{width:150px;margin-left:auto}
.budget-materials{display:grid;gap:10px}
.budget-material{display:grid;grid-template-columns:minmax(180px,2fr) repeat(4,minmax(60px,1fr));gap:12px;border:1px solid #f2e3e9;border-radius:12px;background:#fff;padding:13px 12px;font-size:13px}
.budget-material>div:not(.material-name){display:flex;flex-direction:column;gap:5px}
.budget-material span,.material-name small{color:var(--cult-muted,#8a6a78);font-size:12px}
.material-name{display:flex;align-items:center;gap:10px}
.material-name img{width:38px;height:38px;border:1px solid #f2e3e9;border-radius:10px;background:#fff8fb;object-fit:contain}
.material-name>div{display:grid;gap:5px}
.budget-material>.material-missing strong{color:var(--cult-danger,#d65c93)}
details{grid-column:1/-1;font-size:12px}
summary{cursor:pointer;line-height:1.8}
.consumer-row,.character-budget{display:flex;justify-content:space-between;flex-wrap:wrap;gap:8px;padding:8px 0 3px}
.budget-plans{display:grid;gap:10px}
.budget-plans>details{border:1px solid var(--cult-line,#f0dbe3);border-radius:10px;background:#fffafb;padding:10px 12px}
.character-budget{font-size:12px;border-top:1px solid var(--cult-line,#f0dbe3)}
/* 手机端将材料名称单独成行，避免数量字段挤出卡片边界。 */
@media(max-width:640px){.cult-budget{padding:12px}.budget-heading{align-items:flex-start;flex-wrap:wrap}.budget-heading>.ant-btn{flex-shrink:0}.budget-material{grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}.material-name{grid-column:1/-1}.budget-summary>.ant-select{margin-left:0}.consumer-row{display:grid}}
</style>

<style>
/* 深色玻璃主题使用全局表面、文字和强调色。 */
html[data-theme="dark"] .cult-budget{
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  backdrop-filter: blur(20px) saturate(180%);
  background:var(--abgi-surface, rgba(15, 23, 36, 0.88));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16));color:var(--abgi-text, #f1f5f9);backdrop-filter:blur(20px) saturate(180%);box-shadow:var(--abgi-shadow, inset 0 1px 0 rgba(148, 163, 184, 0.16), 0 12px 32px rgba(2, 8, 23, 0.30))
}
html[data-theme="dark"] .cult-budget :is(.budget-summary,.budget-material,.material-name img,.budget-plans>details){background:var(--abgi-surface-2, rgba(15, 23, 42, 0.72));border-color:var(--abgi-border, rgba(148, 163, 184, 0.16))}
html[data-theme="dark"] .cult-budget :is(.budget-heading p,.budget-empty,.budget-source,.budget-material span,.material-name small){color:var(--abgi-text-secondary, #94a3b8)}
html[data-theme="dark"] .cult-budget .budget-material>.material-missing strong{color:var(--abgi-danger, #f87171)}

html[data-theme="dark"] .cult-budget .character-budget{border-color:var(--abgi-separator, rgba(148, 163, 184, 0.16))}

</style>
