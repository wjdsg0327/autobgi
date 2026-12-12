<script setup>
import { computed, ref, toRaw, watch } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import { WEAPON_TYPE_ICONS } from './upstream/domain/elements'
import { weaponData } from './upstream/domain/names'
import { goalName, isWeaponGoal, talentOrder } from './upstream/domain/plan'
import { compareStages, stages, TALENTS, talentCap, talentPhase } from './upstream/domain/planner'
import { text } from './upstream/i18n'
import { planner as labels } from './upstream/i18n/zh/planner'

// 编辑器只修改当前卡片的副本，点击完成后由父页面一次性写入望月数据库。
const props = defineProps({ card: Object, path: String, saving: Boolean, cancellable: Boolean, error: String })
const emit = defineEmits(['close', 'save', 'cancel'])
const draft = ref(null)
const dragging = ref(-1)

// 无感刷新只更新实时材料和当前等级，不重置用户正在编辑的目标。
watch(() => props.card?.goal.id, () => {
  const card = props.card
  if (!card) {
    draft.value = null
    return
  }
  const goal = structuredClone(toRaw(card.goal))
  draft.value = goal
  dragging.value = -1
}, { immediate: true })

const weapon = computed(() => draft.value && isWeaponGoal(draft.value))
// 编辑时显示当前武器的类型，自定义武器读取目标内已保存的类型。
const weaponType = computed(() => {
  if (!weapon.value) return undefined
  const goal = draft.value
  return goal.kind === 'customWeapon' ? goal.type : weaponData(goal.key).type
})
const currentStage = computed(() => props.card?.from?.stage ?? { level: 1, phase: 0 })
const caps = computed(() => props.card?.caps ?? [])
const stageChoices = computed(() => {
  const rows = []
  for (const stage of stages(caps.value)) {
    const row = rows.at(-1)
    if (row?.[0]?.level === stage.level) row.push(stage)
    else rows.push([stage])
  }
  return rows
})
// 目标未保存自定义顺序时，直接显示望月为角色定义的默认顺序。
const talentOrderDraft = computed(() => draft.value && !isWeaponGoal(draft.value) ? talentOrder(draft.value) : [])
const talentBonus = computed(() => props.card?.bonus ?? {})
// 自定义角色没有显式顺序时，望月显示默认顺序但不显示重要度编号。
const rankedTalentOrder = computed(() => Boolean(draft.value && (draft.value.kind !== 'custom' || draft.value.order)))

function stageLabel(stage) {
  return stage.phase > 0 && stage.level === caps.value[stage.phase - 1] ? `${stage.level}★` : String(stage.level)
}

// 等级降低时同步压低天赋目标，避免保存望月无法执行的目标。
function chooseStage(stage) {
  if (!draft.value || compareStages(stage, currentStage.value) < 0) return
  if (isWeaponGoal(draft.value)) {
    draft.value = { ...draft.value, to: stage }
    return
  }
  const cap = talentCap(stage.phase)
  const talents = Object.fromEntries(TALENTS.map(talent => [talent, Math.min(draft.value.to.talents[talent], cap)]))
  draft.value = { ...draft.value, to: { ...draft.value.to, stage, talents } }
}

function chooseTalent(talent, level) {
  if (!draft.value || isWeaponGoal(draft.value)) return
  const now = props.card.from.talents[talent]
  const phase = draft.value.to.stage.phase
  if (level !== 0 && (level < now || talentPhase(level) > phase)) return
  // 望月把当前等级作为“不升”的选项，保存时用 0 表示不再提高该天赋。
  const target = level === now ? 0 : level
  draft.value = { ...draft.value, to: { ...draft.value.to, talents: { ...draft.value.to.talents, [talent]: target } } }
}

function moveTalent(index, offset) {
  if (!draft.value || isWeaponGoal(draft.value)) return
  const order = [...talentOrderDraft.value]
  const target = index + offset
  if (target < 0 || target >= order.length) return
  const [item] = order.splice(index, 1)
  order.splice(target, 0, item)
  draft.value = { ...draft.value, order }
}

function dragStart(index) {
  dragging.value = index
}

function dropTalent(index) {
  if (dragging.value < 0) return
  if (dragging.value === index) {
    dragging.value = -1
    return
  }
  const order = [...talentOrderDraft.value]
  const [item] = order.splice(dragging.value, 1)
  order.splice(index, 0, item)
  draft.value = { ...draft.value, order }
  dragging.value = -1
}

function resetOrder() {
  if (!draft.value || isWeaponGoal(draft.value)) return
  const { order, ...withoutOrder } = draft.value
  draft.value = withoutOrder
}

// 新增目标关闭时撤回本次添加，已保存目标关闭时只退出编辑。
function close() {
  if (props.saving) return
  emit(props.cancellable ? 'cancel' : 'close')
}

function finish() {
  if (!draft.value || props.saving) return
  const goal = { ...draft.value }
  // 望月只保存启用状态，避免把取消勾选写成无效的 false 字段。
  if (isWeaponGoal(goal) && !goal.expBoost) delete goal.expBoost
  emit('save', goal)
}
</script>

<template>
  <div v-if="draft && card" class="goal-editor-backdrop" role="presentation" @click.self="!cancellable && close()">
    <section class="goal-editor mg-panel" :class="{ 'weapon-editor': weapon }" role="dialog" aria-modal="true" aria-labelledby="goal-editor-title" @keydown.esc="close">
      <header class="goal-editor-head">
        <div>
          <h2 id="goal-editor-title">{{ goalName(draft) }}</h2>
          <!-- 类型标记沿用目标筛选所用的游戏图标。 -->
          <small v-if="weaponType" class="goal-weapon-type">
            <MoongazerIcon class="mg-type-glyph" :name="WEAPON_TYPE_ICONS[weaponType]" :path="path" glyph />
            {{ text.game.weaponTypes[weaponType] }}
          </small>
          <small v-else-if="!weapon">编辑培养目标</small>
        </div>
        <button type="button" class="goal-editor-close" :disabled="saving" @click="close">{{ cancellable ? '取消' : '关闭' }}</button>
      </header>
      <p v-if="error" class="goal-editor-error" role="alert">{{ error }}</p>
      <div class="goal-editor-body">
        <section class="stage-picker"><h3>等级</h3><div class="stage-rows">
          <div v-for="row in stageChoices" :key="row[0].level" class="stage-row" :class="{ double: row.length === 2 }">
            <button v-for="stage in row" :key="stage.phase" type="button" class="stage-choice" :class="{ selected: compareStages(stage, weapon ? draft.to : draft.to.stage) === 0 }" :disabled="compareStages(stage, currentStage) < 0" @click="chooseStage(stage)">{{ stageLabel(stage) }}</button>
          </div>
        </div></section>
        <section v-if="weapon" class="editor-side weapon-editor-side"><label class="boost-choice"><input v-model="draft.expBoost" type="checkbox"> 活动武器经验 ×1.5</label></section>
        <section v-else class="editor-side">
          <div class="talent-editor"><h3>天赋</h3><div v-for="talent in TALENTS" :key="talent" class="talent-row">
            <strong><span v-if="rankedTalentOrder && talentOrderDraft.includes(talent)" class="rank-badge">{{ talentOrderDraft.indexOf(talent) + 1 }}</span>{{ labels.talents[talent] }}</strong>
            <span class="talent-current">{{ card.from.talents[talent] + (talentBonus[talent] || 0) }}<template v-if="draft.to.talents[talent] > card.from.talents[talent]"> → {{ draft.to.talents[talent] + (talentBonus[talent] || 0) }}</template></span>
            <div class="talent-choices"><button v-for="level in 10" :key="level" type="button" :title="level === card.from.talents[talent] ? labels.keep : undefined" :class="{ selected: draft.to.talents[talent] === level || (level === card.from.talents[talent] && draft.to.talents[talent] <= card.from.talents[talent]) }" :disabled="level < card.from.talents[talent] || talentPhase(level) > draft.to.stage.phase" @click="chooseTalent(talent, level === card.from.talents[talent] ? 0 : level)">{{ level + (talentBonus[talent] || 0) }}</button></div>
          </div></div>
          <div class="order-editor"><h3>重要度 <small>拖动调整顺序</small></h3><div class="order-list">
            <button v-for="(talent, index) in talentOrderDraft" :key="talent" type="button" class="order-chip" draggable="true" @dragstart="dragStart(index)" @dragend="dragging = -1" @dragover.prevent @drop="dropTalent(index)" @keydown.left.prevent="moveTalent(index, -1)" @keydown.right.prevent="moveTalent(index, 1)"><span aria-hidden="true">⠿</span><i>{{ index + 1 }}</i>{{ labels.talents[talent] }}</button>
            <button v-if="draft.order" type="button" class="reset-order" @click="resetOrder">恢复默认</button>
          </div></div>
        </section>
      </div>
      <footer class="goal-editor-foot"><button v-if="cancellable" type="button" class="client-goal secondary" :disabled="saving" @click="close">取消</button><button type="button" class="client-goal primary" :disabled="saving" @click="finish">完成</button></footer>
    </section>
  </div>
</template>

<style scoped>
/* 编辑器模仿望月的左右分栏和蓝色选中状态，低等级目标保持不可选。 */
.goal-editor-backdrop { position:fixed; inset:0; z-index:30; display:grid; place-items:center; padding:12px; background:rgba(15,12,25,.48) }
.goal-editor { width:min(720px,100%); max-height:calc(100vh - 24px); overflow:auto; border-radius:18px; background:var(--mg-panel); box-shadow:0 18px 60px rgba(20,10,30,.24) }
.goal-editor.weapon-editor { width:min(320px,100%) }
.goal-editor-head,.goal-editor-foot { display:flex; align-items:center; justify-content:space-between; gap:12px; padding:16px 20px }
.goal-editor-head { border-bottom:1px solid var(--mg-line) }.goal-editor-head h2 { margin:0; font-size:18px; line-height:1.3 }.goal-editor-head small,.goal-editor h3 small { color:var(--mg-muted); font-size:11px; font-weight:400 }
/* 武器类型名称与小图标垂直对齐。 */
.goal-weapon-type { display:inline-flex; align-items:center; gap:4px; margin-top:4px }
.goal-editor-close { border:0; background:transparent; color:var(--mg-muted); cursor:pointer }.goal-editor-close:hover,.goal-editor-close:focus-visible { color:var(--mg-accent) }
.goal-editor-error { margin:12px 20px 0; color:var(--mg-err,#ac5248); font-size:12px }
.goal-editor-body { display:grid; grid-template-columns:200px minmax(0,1fr); gap:20px; padding:16px 20px 4px }
.weapon-editor .goal-editor-body { display:block }.stage-picker h3,.talent-editor h3,.order-editor h3 { margin:0 0 8px; font-size:13px; font-weight:600 }
.stage-rows { display:grid; gap:6px }.stage-row { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:6px }.stage-row:not(.double) { grid-template-columns:1fr }
.stage-choice,.talent-choices button,.order-chip,.reset-order { min-height:32px; border:1px solid var(--mg-line); border-radius:8px; padding:4px 8px; background:var(--mg-soft); color:inherit; cursor:pointer; font:inherit; font-size:12px }
.stage-choice:hover,.stage-choice:focus-visible,.talent-choices button:hover,.talent-choices button:focus-visible,.order-chip:hover,.order-chip:focus-visible,.reset-order:hover,.reset-order:focus-visible { border-color:var(--mg-accent) }
.stage-choice.selected,.talent-choices button.selected { border-color:var(--mg-accent); background:var(--mg-accent); color:var(--mg-panel) }
.stage-choice:disabled,.talent-choices button:disabled { cursor:not-allowed; opacity:.42 }
.editor-side { min-width:0 }.talent-editor { display:grid; gap:8px }.talent-row { display:grid; grid-template-columns:58px 52px minmax(0,1fr); align-items:center; gap:6px; min-width:0 }.talent-row > strong { display:flex; align-items:center; gap:3px; min-width:0; font-size:12px; font-weight:500 }.rank-badge { display:inline-grid; width:17px; height:17px; place-items:center; border-radius:5px; background:var(--mg-accent-soft,#dbe9ff); color:var(--mg-accent); font-size:10px }.talent-current { color:var(--mg-muted); font-size:11px; white-space:nowrap }.talent-choices { display:flex; flex-wrap:wrap; gap:4px; min-width:0 }.talent-choices button { min-width:28px; min-height:28px; padding:2px 5px; font-size:11px }
.order-editor { margin-top:18px }.order-list { display:flex; flex-wrap:wrap; align-items:center; gap:6px }.order-chip { display:inline-flex; align-items:center; gap:4px; min-height:30px; padding:3px 7px; cursor:grab }.order-chip:active { cursor:grabbing }.order-chip span { color:var(--mg-muted); font-size:14px }.order-chip i { display:inline-grid; width:16px; height:16px; place-items:center; border-radius:5px; background:var(--mg-accent-soft,#dbe9ff); color:var(--mg-accent); font-size:10px; font-style:normal }.reset-order { min-height:30px; font-size:11px }.boost-choice { display:flex; align-items:center; gap:8px; font-size:13px; cursor:pointer }
.goal-editor-foot { justify-content:flex-end; border-top:1px solid var(--mg-line); margin-top:12px }.goal-editor-foot .client-goal { min-height:34px; border:1px solid var(--mg-accent); border-radius:18px; padding:5px 18px; background:var(--mg-accent); color:var(--mg-panel); cursor:pointer }.goal-editor-foot .client-goal:disabled { cursor:wait; opacity:.6 }
.goal-editor-foot .client-goal.secondary { border-color:var(--mg-line); background:var(--mg-soft); color:inherit }
@media(max-width:620px) { .goal-editor-body { grid-template-columns:1fr; gap:18px }.stage-rows { grid-template-columns:repeat(2,minmax(0,1fr)) }.stage-row { display:contents }.talent-row { grid-template-columns:58px 52px minmax(0,1fr) } }
</style>
