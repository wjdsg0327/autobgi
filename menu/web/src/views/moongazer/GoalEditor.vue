<script setup>
import { computed, ref, toRaw, watch } from 'vue'
import MoongazerIcon from './MoongazerIcon.vue'
import { isCustomGoal } from './customGoal'
import { SLOTS, familyOptions } from './upstream/domain/customCharacter'
import { CUSTOM_WEAPON_RARITIES, WEAPON_SLOTS, weaponFamilyOptions } from './upstream/domain/customWeapon'
import { WEAPON_TYPES, WEAPON_TYPE_ICONS } from './upstream/domain/elements'
import { materialData, materialTypeName, weaponData } from './upstream/domain/names'
import { goalName, isWeaponGoal, planCards, summaryGroup, talentOrder, MORA_EXP_GROUP, SPECIALTY_GROUP, WEEKLY_BOSS_GROUP, WORLD_BOSS_GROUP } from './upstream/domain/plan'
import { compareStages, expUnit, plannerBag, stages, TALENTS, talentCap, talentPhase, weaponCaps } from './upstream/domain/planner'
import { estimateResin, resinBreakdown, resinEstimateLabel, resinTerms, sourceGroup } from './upstream/domain/resinEstimate'
import { text } from './upstream/i18n'
import { planner as labels } from './upstream/i18n/zh/planner'

// 编辑器只修改当前卡片的副本，点击完成后由父页面一次性写入望月数据库。
const props = defineProps({ card: Object, account: Object, plan: Object, takenAt: Number, now: Number, path: String, saving: Boolean, adding: Boolean, error: String })
const emit = defineEmits(['close', 'save', 'replace'])
const nameError = ref('')
const activeSlot = ref('')
const draft = ref(null)
const dragging = ref(-1)

// 无感刷新只更新实时材料和当前等级，不重置用户正在编辑的目标。
watch(() => props.card?.goal.id, () => {
  const card = props.card
  nameError.value = ''
  activeSlot.value = ''
  if (!card) {
    draft.value = null
    return
  }
  const goal = structuredClone(toRaw(card.goal))
  if (goal.kind === 'customWeapon') goal.type ??= 'sword'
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
const custom = computed(() => isCustomGoal(draft.value))
const caps = computed(() => draft.value?.kind === 'customWeapon' ? weaponCaps(draft.value.rarity) : props.card?.caps ?? [])

// 按新星级重新计算可选阶段，超出上限时退回最高节点。
function setRarity(rarity) {
  draft.value.rarity = rarity
  if (!weapon.value) return
  const top = stages(caps.value).at(-1)
  if (compareStages(draft.value.to, top) > 0) draft.value.to = top
}

// 只展开一个槽位，以系列最高阶材料作为展示与存储键。
const slotNames = computed(() => weapon.value ? labels.weaponSlots : labels.slots)
const families = computed(() => {
  if (!activeSlot.value) return []
  const options = weapon.value ? weaponFamilyOptions : familyOptions
  return options(activeSlot.value).map(family => family.at(-1))
})
function selectFamily(key) {
  if (key) draft.value.slots[activeSlot.value] = key
  else delete draft.value.slots[activeSlot.value]
  activeSlot.value = ''
}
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

// 按当前草稿重算材料，旧目标沿用原顺序，新目标放在末尾，避免编辑时抢走前序库存。
const previewCard = computed(() => {
  if (!draft.value || !props.account || !props.plan) return props.card
  const exists = props.plan.goals.some(goal => goal.id === draft.value.id)
  const goals = exists ? props.plan.goals.map(goal => goal.id === draft.value.id ? draft.value : goal) : [...props.plan.goals, draft.value]
  return planCards({ ...props.plan, goals }, props.account, plannerBag(props.account.materials)).find(card => card.goal.id === draft.value.id)
})
const estimateNow = computed(() => props.now ?? Date.now())
const estimate = computed(() => estimateResin(previewCard.value?.lines ?? [], props.account
  ? resinTerms(props.account, props.plan ?? {}, props.takenAt ?? estimateNow.value, estimateNow.value) : {}))
const estimateGroups = computed(() => {
  const groups = new Map()
  for (const line of previewCard.value?.lines ?? []) {
    const id = summaryGroup(line.key)
    if (!groups.has(id)) groups.set(id, [])
    groups.get(id).push(line)
  }
  const names = { [MORA_EXP_GROUP]: labels.moraExp, [SPECIALTY_GROUP]: labels.specialties, [WORLD_BOSS_GROUP]: labels.worldBoss, [WEEKLY_BOSS_GROUP]: labels.weeklyBoss }
  return [...groups].map(([id, lines]) => {
    const rows = estimate.value.rows.filter(row => sourceGroup(row.source) === id)
    return { id, name: names[id] ?? (materialTypeName(id) || '其他材料'), lines, estimate: {
      rows, resin: rows.reduce((sum, row) => sum + row.resin, 0), weeks: id === WEEKLY_BOSS_GROUP ? estimate.value.weeks : 0,
    } }
  })
})

// 单卡预览保持未抵扣当前树脂的口径，变化会随着等级、天赋和自定义材料即时更新。
function estimateText(value) {
  return resinEstimateLabel(value, estimateNow.value)
}
function materialCaption(line) {
  const unit = expUnit(line.key)
  return `${materialData(unit?.item ?? line.key).name} · ${Math.floor(line.have / (unit?.exp ?? 1))} / ${Math.ceil(line.need / (unit?.exp ?? 1))}`
}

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

// 所有关闭入口仅丢弃草稿，新增目标从未提前保存。
function close() {
  if (props.saving) return
  emit('close')
}

function finish() {
  if (!draft.value || props.saving) return
  const goal = { ...draft.value }
  // 名称只在提交时去除首尾空白，空名称保留草稿供继续编辑。
  if (custom.value) {
    goal.name = goal.name.trim()
    if (!goal.name) {
      nameError.value = '名称不能为空'
      return
    }
  }
  // 望月只保存启用状态，避免把取消勾选写成无效的 false 字段。
  if (isWeaponGoal(goal) && !goal.expBoost) delete goal.expBoost
  emit('save', goal)
}
</script>

<template>
  <div v-if="draft && card" class="goal-editor-backdrop" role="presentation" @click.self="close">
    <section class="goal-editor mg-panel" :class="{ 'weapon-editor': weapon && !custom }" role="dialog" aria-modal="true" aria-labelledby="goal-editor-title" @keydown.esc="close">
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
        <button type="button" class="goal-editor-close" :disabled="saving" @click="close">{{ adding ? '取消' : '关闭' }}</button>
      </header>
      <p v-if="error || nameError" class="goal-editor-error" role="alert">{{ nameError || error }}</p>
      <!-- 自定义信息与材料系列共用当前草稿，关闭编辑时一起丢弃。 -->
      <section v-if="custom" class="custom-fields">
        <div class="mg-chips">
          <label>{{ labels.name }} <input v-model="draft.name" @input="nameError = ''"></label>
          {{ labels.rarity }}
          <button v-for="r in (weapon ? [...CUSTOM_WEAPON_RARITIES].reverse() : [5,4])" :key="r" type="button" class="mg-chip" :aria-pressed="draft.rarity === r" @click="setRarity(r)">{{ r }} 星</button>
        </div>
        <div v-if="weapon" class="mg-chips" role="group" :aria-label="labels.weaponType">
          <button v-for="type in WEAPON_TYPES" :key="type" type="button" class="mg-chip" :aria-pressed="draft.type === type" @click="draft.type = type">
            <MoongazerIcon class="mg-type-glyph" :name="WEAPON_TYPE_ICONS[type]" :path="path" glyph />{{ text.game.weaponTypes[type] }}
          </button>
        </div>
        <div class="slot-grid">
          <button v-for="slot in (weapon ? WEAPON_SLOTS : SLOTS)" :key="slot" type="button" :aria-expanded="activeSlot === slot" @click="activeSlot = activeSlot === slot ? '' : slot">
            <!-- 未选择的自定义槽位沿用未知材料的游戏问号图标，保持与已选槽位相同的图标占位。 -->
            <MoongazerIcon :name="draft.slots[slot] ? materialData(draft.slots[slot]).icon : 'UI_ItemIcon_None'" :path="path" />
            <span><small>{{ slotNames[slot] }}</small>{{ draft.slots[slot] ? materialData(draft.slots[slot]).name : labels.unknown }}</span>
          </button>
        </div>
        <!-- 未知选项会彻底清除该槽位，交由望月计算未知需求。 -->
        <div v-if="activeSlot" :key="activeSlot" class="slot-grid family-list" role="group" :aria-label="slotNames[activeSlot]">
          <button type="button" :aria-pressed="!draft.slots[activeSlot]" @click="selectFamily()"><MoongazerIcon name="UI_ItemIcon_None" :path="path" />{{ labels.unknown }}（清空）</button>
          <button v-for="key in families" :key="key" type="button" :aria-pressed="draft.slots[activeSlot] === key" @click="selectFamily(key)">
            <MoongazerIcon :name="materialData(key).icon" :path="path" />{{ materialData(key).name }}
          </button>
        </div>
      </section>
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
      <!-- 草稿材料汇总顶部和各来源标题显示树脂估算，说明支持悬浮与点击。 -->
      <section v-if="account" class="editor-estimate">
        <details class="editor-resin"><summary :title="resinBreakdown(estimate, estimateNow).join('\n')"><strong>{{ estimateText(estimate) }} ⓘ</strong></summary><p v-for="line in resinBreakdown(estimate, estimateNow)" :key="line">{{ line }}</p></details>
        <section v-for="group in estimateGroups" :key="group.id" class="editor-material-group">
          <header><h3>{{ group.name }}</h3><details v-if="group.estimate.rows.length" class="editor-resin"><summary :title="resinBreakdown(group.estimate, estimateNow).join('\n')">{{ estimateText(group.estimate) }} ⓘ</summary><p v-for="line in resinBreakdown(group.estimate, estimateNow)" :key="line">{{ line }}</p></details></header>
          <div class="editor-material-lines"><span v-for="line in group.lines" :key="line.key">{{ materialCaption(line) }}</span></div>
        </section>
      </section>
      <!-- 详情页与规划页均可在草稿下附加随同装备武器的选项。 -->
      <div class="goal-editor-extra"><slot /></div>
      <footer class="goal-editor-foot">
        <button v-if="custom && !adding" type="button" class="client-goal secondary" :disabled="saving" @click="emit('replace', draft)">{{ weapon ? labels.replace.weapon : labels.replace.character }}</button>
        <button v-if="adding" type="button" class="client-goal secondary" :disabled="saving" @click="close">取消</button>
        <button type="button" class="client-goal primary" :disabled="saving" @click="finish">{{ adding ? labels.add : labels.done }}</button>
      </footer>
    </section>
  </div>
</template>

<style scoped>
/* 草稿估算保持与编辑器一致的边距，来源说明随折叠自然扩展。 */
.editor-estimate { display:grid; gap:12px; padding:16px 20px; border-top:1px solid var(--mg-line); font-size:12px }.editor-resin { color:var(--mg-muted); min-width:0 }.editor-resin summary { cursor:pointer; list-style:none; overflow-wrap:anywhere }.editor-resin summary::-webkit-details-marker { display:none }.editor-resin summary:focus-visible { outline:2px solid var(--mg-accent); outline-offset:3px }.editor-resin p { margin:6px 0; line-height:1.6 }.editor-material-group { display:grid; gap:6px }.editor-material-group header { display:flex; justify-content:space-between; flex-wrap:wrap; gap:6px }.editor-material-group h3 { margin:0; font-size:12px }.editor-material-lines { display:flex; flex-wrap:wrap; gap:4px 12px; color:var(--mg-muted) }
/* 附加选项与主设置采用一致的左右内边距。 */
.goal-editor-extra { padding:0 20px 12px }.goal-editor-extra:empty { display:none }
/* 槽位按可用宽度换行，长系列列表在编辑器内独立滚动。 */
.custom-fields { display:grid; gap:10px; padding:16px 20px 0; font-size:13px }
.custom-fields input,.slot-grid button { border:1px solid var(--mg-inset-line); border-radius:10px; background:var(--mg-control-bg); color:var(--mg-text); padding:6px 8px; box-shadow:var(--mg-inset-shadow) }
.custom-fields input { width:min(180px,45vw) }.goal-editor-head h2 { overflow-wrap:anywhere }
.slot-grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(172px,100%),1fr)); gap:6px }
.slot-grid button { display:flex; align-items:center; gap:6px; text-align:left; font-size:12px; cursor:pointer }
.slot-grid small { display:block; color:var(--mg-muted) }.slot-grid .mg-item-icon { width:32px; height:32px; flex:none }
.slot-grid button:is(:hover,[aria-expanded=true],[aria-pressed=true]) { border-color:var(--mg-accent); color:var(--mg-accent) }
.family-list { max-height:220px; overflow:auto; overscroll-behavior:contain }
/* 编辑器模仿望月的左右分栏和蓝色选中状态，低等级目标保持不可选。 */
.goal-editor-backdrop { position:fixed; inset:0; z-index:30; display:grid; place-items:center; padding:12px; background:rgba(15,12,25,.48) }
.goal-editor { width:min(720px,100%); max-height:calc(100vh - 24px); overflow:auto; border:1px solid var(--mg-rim-side); border-radius:18px; background:var(--mg-glass-overlay); color:var(--mg-text); box-shadow:var(--mg-glass-pop-shadow); backdrop-filter:var(--mg-glass-blur); -webkit-backdrop-filter:var(--mg-glass-blur) }
.goal-editor.weapon-editor { width:min(320px,100%) }
.goal-editor-head,.goal-editor-foot { display:flex; align-items:center; justify-content:space-between; gap:12px; padding:16px 20px }
.goal-editor-head { border-bottom:1px solid var(--mg-line) }.goal-editor-head h2 { margin:0; font-size:18px; line-height:1.3 }.goal-editor-head small,.goal-editor h3 small { color:var(--mg-muted); font-size:11px; font-weight:400 }
/* 武器类型名称与小图标垂直对齐。 */
.goal-weapon-type { display:inline-flex; align-items:center; gap:4px; margin-top:4px }
.goal-editor-close { min-height:32px; padding:4px 12px; border:1px solid var(--mg-inset-line); border-radius:9px; background:var(--mg-control-bg); color:var(--mg-muted); cursor:pointer }.goal-editor-close:hover,.goal-editor-close:focus-visible { color:var(--mg-accent); border-color:var(--mg-control-focus) }
.goal-editor-error { margin:12px 20px 0; color:var(--mg-err,#ac5248); font-size:12px }
.goal-editor-body { display:grid; grid-template-columns:200px minmax(0,1fr); gap:20px; padding:16px 20px 4px }
.weapon-editor .goal-editor-body { display:block }.stage-picker h3,.talent-editor h3,.order-editor h3 { margin:0 0 8px; font-size:13px; font-weight:600 }
.stage-rows { display:grid; gap:6px }.stage-row { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:6px }.stage-row:not(.double) { grid-template-columns:1fr }
.stage-choice,.talent-choices button,.order-chip,.reset-order { min-height:32px; border:1px solid var(--mg-inset-line); border-radius:9px; padding:4px 8px; background:var(--mg-control-bg); color:var(--mg-text); box-shadow:inset 0 1px 0 var(--mg-rim-top); cursor:pointer; font:inherit; font-size:12px }
.stage-choice:hover,.stage-choice:focus-visible,.talent-choices button:hover,.talent-choices button:focus-visible,.order-chip:hover,.order-chip:focus-visible,.reset-order:hover,.reset-order:focus-visible { border-color:var(--mg-accent) }
.stage-choice.selected,.talent-choices button.selected { border-color:var(--mg-accent); background:var(--mg-accent); color:var(--mg-panel) }
.stage-choice:disabled,.talent-choices button:disabled { cursor:not-allowed; opacity:.42 }
.editor-side { min-width:0 }.talent-editor { display:grid; gap:8px }.talent-row { display:grid; grid-template-columns:58px 52px minmax(0,1fr); align-items:center; gap:6px; min-width:0 }.talent-row > strong { display:flex; align-items:center; gap:3px; min-width:0; font-size:12px; font-weight:500 }.rank-badge { display:inline-grid; width:17px; height:17px; place-items:center; border-radius:5px; background:var(--mg-accent-soft,#dbe9ff); color:var(--mg-accent); font-size:10px }.talent-current { color:var(--mg-muted); font-size:11px; white-space:nowrap }.talent-choices { display:flex; flex-wrap:wrap; gap:4px; min-width:0 }.talent-choices button { min-width:28px; min-height:28px; padding:2px 5px; font-size:11px }
.order-editor { margin-top:18px }.order-list { display:flex; flex-wrap:wrap; align-items:center; gap:6px }.order-chip { display:inline-flex; align-items:center; gap:4px; min-height:30px; padding:3px 7px; cursor:grab }.order-chip:active { cursor:grabbing }.order-chip span { color:var(--mg-muted); font-size:14px }.order-chip i { display:inline-grid; width:16px; height:16px; place-items:center; border-radius:5px; background:var(--mg-accent-soft,#dbe9ff); color:var(--mg-accent); font-size:10px; font-style:normal }.reset-order { min-height:30px; font-size:11px }.boost-choice { display:flex; align-items:center; gap:8px; font-size:13px; cursor:pointer }
.goal-editor-foot { justify-content:flex-end; border-top:1px solid var(--mg-line); margin-top:12px }.goal-editor-foot .client-goal { min-height:34px; border:1px solid #285cc0; border-radius:999px; padding:5px 18px; background:var(--mg-control-primary); color:#fff; cursor:pointer; font-weight:600; box-shadow:inset 0 1px 0 rgb(255 255 255 / .28),0 3px 9px rgb(26 76 172 / .2) }.goal-editor-foot .client-goal:disabled { cursor:wait; opacity:.6 }
.goal-editor-foot .client-goal.secondary { border-color:var(--mg-inset-line); background:var(--mg-control-bg); color:var(--mg-text); box-shadow:inset 0 1px 0 var(--mg-rim-top) }
@media(max-width:620px) { .goal-editor-body { grid-template-columns:1fr; gap:18px }.stage-rows { grid-template-columns:repeat(2,minmax(0,1fr)) }.stage-row { display:contents }.talent-row { grid-template-columns:58px 52px minmax(0,1fr) } }
</style>
